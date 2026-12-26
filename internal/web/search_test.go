package web

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

var cardIDPattern = regexp.MustCompile(`id="card-([^"]*)"`)

func cardIDs(body string) []string {
	var ids []string
	for _, match := range cardIDPattern.FindAllStringSubmatch(body, -1) {
		ids = append(ids, match[1])
	}
	return ids
}

// orderedRepository answers each search with results.
type orderedRepository struct {
	repository.Repository
	results []domain.IssueSummary
	total   int
}

func (o *orderedRepository) Search(context.Context, domain.SearchIssuesQuery) (domain.SearchResultPage, error) {
	page := domain.SearchResultPage{Metadata: domain.SearchResultMetadata{Total: o.total}}
	for _, issue := range o.results {
		page.Results = append(page.Results, domain.SearchResult{Issue: issue})
	}
	return page, nil
}

// newOrderedHarness is a harness whose recorder, h.repo, stands over repo.
func newOrderedHarness(t *testing.T, repo *orderedRepository, edit ...func(*Options)) *harness {
	t.Helper()
	h := newHarness(t, t.TempDir(), edit...)
	repo.Repository = h.repo.Memory
	h.repo.ErrorInjectingRepository = fakes.NewErrorInjecting(repo)
	return h
}

func TestTheSearchFindsAWordOfADescription(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.repo.Memory.Seed(memoryrepo.Issue{ID: "demo-1", Title: "Fix the parser", Status: "open", Type: "task", Description: "The tokenizer fails."})
	h.repo.Memory.Seed(memoryrepo.Issue{ID: "demo-2", Title: "Old tokenizer", Status: "closed", Type: "task"})
	h.seed("demo-3", "Write the guide", "open")

	body := h.get("/search?q=tokenizer").Body.String()
	assertHas(t, body, "<title>Search · demo</title>", `<a href="/issues/demo-1">Fix the parser</a>`, `Results <span class="count">1</span>`, `value="tokenizer"`)
	if got := cardIDs(body); !reflect.DeepEqual(got, []string{"demo-1"}) {
		t.Errorf("found %v, want the open issue alone", got)
	}
	body = h.get("/search?q=tokenizer&all=1").Body.String()
	assertHas(t, body, "Old <mark>tokenizer</mark>", `<span class="status">closed</span>`, " checked ")
	if got := cardIDs(body); len(got) != 2 {
		t.Errorf("found %v with the closed issues, want two", got)
	}
	assertHas(t, h.get("/search?q=nothing").Body.String(), "No open issue matches")
	assertHas(t, h.get("/search?q=nothing&all=1").Body.String(), "No issue matches")
}

// The order is the one of the store: no field of these issues sorts them so.
func TestTheResultsKeepTheOrderOfTheRepository(t *testing.T) {
	t.Parallel()

	repo := &orderedRepository{total: 240, results: []domain.IssueSummary{
		{ID: "demo-2", Title: "b parser", Priority: 3, Status: "open"},
		{ID: "demo-4", Title: "d", Priority: 1, Status: "closed"},
		{ID: "demo-1", Title: "c parser", Priority: 4, Status: "open"},
		{ID: "demo-3", Title: "a", Priority: 2, Status: "blocked"},
	}}
	h := newOrderedHarness(t, repo)
	for name, w := range map[string]*httptest.ResponseRecorder{"page": h.get("/search?q=parser&all=1"), "region": h.region("/search?q=parser&all=1")} {
		if got, want := cardIDs(w.Body.String()), []string{"demo-2", "demo-4", "demo-1", "demo-3"}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the results are %v, want %v", name, got, want)
		}
		assertHas(t, w.Body.String(), `<span class="count">4 of 240</span>`)
	}
}

// A newer search replaces the one in flight. Each control that searches names
// one shared queue for that, so htmx ends the older request; and the server
// answers a request that its browser ended with nothing, however late its read
// comes back.
func TestASlowAnswerToAnOldTextReplacesNothing(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir(), func(o *Options) {
		o.Services.Repo = fakes.NewDelayingSearchRepository(o.Services.Repo)
	})
	h.seed("demo-1", "Fix the parser", "open")
	h.seed("demo-2", "Write the guide", "open")
	delayed := h.opts.Services.Repo.(*fakes.DelayingRepository)

	ctx, replaced := context.WithCancel(t.Context())
	old := make(chan *httptest.ResponseRecorder, 1)
	go func() { old <- h.do(h.request(http.MethodGet, "/search?q=parser").WithContext(ctx)) }()
	awaitRead(t, delayed)
	replaced()
	if w := <-old; w.Body.Len() != 0 {
		t.Errorf("the search that was replaced answered %q", w.Body.String())
	}
	delayed.ReleaseAll()
	body := h.get("/search?q=guide").Body.String()
	if got := cardIDs(body); !reflect.DeepEqual(got, []string{"demo-2"}) {
		t.Errorf("the newer search shows %v, want its own result", got)
	}

	controls := regexp.MustCompile(`<(form|input)[^>]*hx-get="/search"[^>]*>`).FindAllStringSubmatch(body, -1)
	if len(controls) != 2 {
		t.Fatalf("found the controls %q, want the field and the switch", controls)
	}
	for _, control := range controls {
		if want := `hx-sync="#region:replace"`; !strings.Contains(control[0], want) {
			t.Errorf("%s does not end the search or the refresh before it with %s", control[0], want)
		}
	}
	assertHas(t, controls[0][0], `id="search"`)
	assertHas(t, h.get("/docs").Body.String(), `hx-replace-url="true" hx-sync="#region:replace"`)
}

// The field in the head asks for the whole page with hx-select. A failure is a
// notice over the old rows.
func TestTheFieldInTheHeadSearchesFromEveryPage(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seed("demo-1", "Fix the parser", "open")
	search := func(from string) *httptest.ResponseRecorder {
		r := h.request(http.MethodGet, "/search?q=parser")
		r.Header.Set("HX-Request", "true")
		r.Header.Set("HX-Request-Type", "full")
		r.Header.Set("HX-Current-URL", h.origin()+from)
		return h.do(r)
	}
	for from, history := range map[string]string{"/board?q=x": "HX-Push-Url", "/search?q=pars": "HX-Replace-Url"} {
		w := search(from)
		assertHas(t, w.Body.String(), "<html", "<main>", `id="pages"`, `id="stores-link"`, `id="settings-link"`, `id="help-link"`)
		for _, name := range []string{"HX-Push-Url", "HX-Replace-Url"} {
			if got := w.Header().Get(name) == "true"; got != (name == history) {
				t.Errorf("from %s: %s is %q", from, name, w.Header().Get(name))
			}
		}
	}

	// Back, Forward and a page load have their entry in the history already.
	for name, header := range map[string]string{"a history restore": "HX-History-Restore-Request", "a page load": ""} {
		r := h.request(http.MethodGet, "/search?q=parser")
		if header != "" {
			r.Header.Set(header, "true")
			r.Header.Set("HX-Request-Type", "full")
		}
		w := h.do(r)
		assertHas(t, w.Body.String(), "<html", "Fix the")
		if push, replace := w.Header().Get("HX-Push-Url"), w.Header().Get("HX-Replace-Url"); push+replace != "" {
			t.Errorf("%s changes the history: push %q, replace %q", name, push, replace)
		}
	}

	// A refresh can answer after its page was left.
	if header := h.region("/search?q=parser").Header(); header.Get("HX-Push-Url")+header.Get("HX-Replace-Url") != "" {
		t.Errorf("a refresh of the results changes the history: %v", header)
	}

	h.repo.SetError(fakes.MethodSearch, errors.New("the disk is gone"))
	if w := search("/board"); w.Code != http.StatusInternalServerError || w.Body.Len() != 0 {
		t.Errorf("a failed search: %d with %q, want 500 and the reason in a notice", w.Code, w.Body.String())
	}
	if got := h.noticeTexts(); len(got) != 1 || !strings.Contains(got[0], "the disk is gone") {
		t.Errorf("a failed search leaves the notices %q", got)
	}
	assertHas(t, h.get("/search").Body.String(), "<html", "The search failed")
}

// A start from a query link prints the address of its search, which carries
// the whole filter to the store and into the next search.
func TestTheAddressOfAQueryLinkSearchesWithItsFilter(t *testing.T) {
	t.Parallel()

	const expression = `type == "bug" && title ~ "<b>"`
	link := domain.SearchIssuesQuery{Expr: expression, IncludeClosed: true, Sort: "updated", Reverse: true, Limit: 5}
	repo := &orderedRepository{total: 1, results: []domain.IssueSummary{{ID: "demo-1", Title: "A bug", Status: "open"}}}
	h := newOrderedHarness(t, repo, func(o *Options) { o.Startup = core.Startup{OpenQuery: &link} })

	path, found := strings.CutPrefix(h.URL(), h.origin())
	if !found || !strings.HasPrefix(path, "/search?") {
		t.Fatalf("the address is %s", h.URL())
	}
	r := h.request(http.MethodGet, path)
	r.Header.Del("Cookie")
	target, found := strings.CutPrefix(h.do(r).Header().Get("Location"), h.origin())
	if !found || strings.Contains(target, "token") {
		t.Fatalf("the login leads to %q", target)
	}

	body := h.get(target).Body.String()
	want := link
	want.Text = ""
	if calls := h.repo.CallsFor(fakes.MethodSearch); len(calls) != 1 || !reflect.DeepEqual(calls[0].Args, want) {
		t.Errorf("searched for %+v, want %+v", calls, want)
	}
	assertHas(t, body, "A bug", "<code>"+html.EscapeString(expression)+"</code>", " checked ")
	next := url.Values{}
	for _, field := range regexp.MustCompile(`<input type="hidden" name="([^"]*)" value="([^"]*)" form="search">`).FindAllStringSubmatch(body, -1) {
		next.Set(field[1], html.UnescapeString(field[2]))
	}
	if got := linkOf(next); got.Expr != expression || got.Sort != "updated" || !got.Reverse || got.Limit != 5 {
		t.Errorf("the next search has the filter %+v", got)
	}

	body = h.get("/search?q=a&all=1&" + next.Encode()).Body.String()
	assertHas(t, body, `<a href="/search?all=1&amp;q=a">Remove</a>`)
	if body := h.get("/search?q=a&all=1").Body.String(); strings.Contains(body, "Remove") || strings.Contains(body, "hidden\" name") {
		t.Errorf("a search without the link still has its filter:\n%s", body)
	}

	h.offer("other")
	assertLeadsToTheBoard(t, h.post("/stores/open", named("other")))
	if got, want := h.URL(), h.origin()+"/?token="; !strings.HasPrefix(got, want) {
		t.Errorf("after a store switch the address is %s, want the board", got)
	}
}

// A longer text would stay in the field, and the server searches its start
// alone (core.Query.Set).
func TestTheSearchFieldsTakeNoMoreThanAQueryHolds(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	field := regexp.MustCompile(`<input type="search"[^>]*>`)
	want := fmt.Sprintf(`maxlength="%d"`, core.QueryLimit)
	for target, count := range map[string]int{"/board": 2, "/docs": 2, "/agents": 2, "/search": 1} {
		fields := field.FindAllString(h.get(target).Body.String(), -1)
		if len(fields) != count {
			t.Errorf("%s: %d search fields, want %d", target, len(fields), count)
		}
		for _, found := range fields {
			if !strings.Contains(found, want) {
				t.Errorf("%s: %s has no %s", target, found, want)
			}
		}
	}
}

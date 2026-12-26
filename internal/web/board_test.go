package web

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/dashboard"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/repository/nostore"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

func assertHas(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("the page does not have %q:\n%s", want, body)
		}
	}
}

func TestTheBoardShowsTheFourColumns(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seed("demo-1", "Fix the parser", "open")
	h.seed("demo-2", "Write the guide", "in_progress")
	h.seed("demo-3", "Wait for the guide", "blocked")
	h.seed("demo-4", "Ship it", "closed")
	h.repo.Memory.SeedClosed("demo-4", time.Now(), "Done.")

	w := h.get("/board")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("got %d, %s", w.Code, w.Header().Get("Content-Type"))
	}
	body := w.Body.String()
	last := -1
	for _, title := range []string{"Not Ready", "Ready", "In Progress", "Done"} {
		at := strings.Index(body, ">"+title+" <span class=\"count\">1</span>")
		if at <= last {
			t.Errorf("the column %s with one issue is not in its place", title)
		}
		last = at
	}
	assertHas(t, body, "Fix the parser", "P2", ">task<", "demo-4", `id="card-demo-1"`, "<title>Board · demo</title>")
	// Only a status that the column does not say is on the card.
	if got := regexp.MustCompile(`<span class="status">([^<]*)</span>`).FindAllStringSubmatch(body, -1); len(got) != 1 || got[0][1] != "blocked" {
		t.Errorf("the statuses on the cards are %v, want the blocked one alone", got)
	}
}

func TestTheFilterLeavesAndMarksTheMatches(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seed("demo-1", "Fix the Parser", "open")
	h.seed("demo-2", "Write the guide", "open")

	body := h.get("/board?q=parser").Body.String()
	assertHas(t, body, "Fix the <mark>Parser</mark>", "1 of 2", "0 of 0", `value="parser"`)
	if strings.Contains(body, "Write the guide") {
		t.Error("a card that does not match is on the board")
	}
	assertHas(t, h.get("/board?q=demo-2").Body.String(), "<mark>demo-2</mark>")
}

// htmx gets the region alone, with no text field in it, so a refresh cannot
// take typed text away.
func TestTheRegionComesAlone(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seed("demo-1", "Fix the parser", "open")
	body := h.region("/board?q=fix").Body.String()
	if !strings.HasPrefix(body, `<div id="region"`) {
		t.Errorf("the answer does not start with the region:\n%s", body)
	}
	for _, field := range []string{"<html", "<input", "<textarea", "<form"} {
		if strings.Contains(body, field) {
			t.Errorf("the region holds %s", field)
		}
	}
	if !strings.Contains(h.get("/board?q=fix").Body.String(), strings.TrimSpace(body)) {
		t.Error("the page and the region draw the board in two ways")
	}
}

func TestIssueTextIsShownAsText(t *testing.T) {
	t.Parallel()

	const attack = "<script>alert(1)</script>"
	h := newHarness(t, t.TempDir())
	h.seed("demo-1", attack, "open")
	h.repo.Memory.Seed(memoryrepo.Issue{ID: "demo-2", Title: "a \u202e b", Status: "open", Type: attack})
	h.seed("demo-3", " ", "open")
	for _, target := range []string{"/board", "/board?q=script", "/board?q=" + "%22%3E%3Cscript%3Ealert(1)%3C/script%3E"} {
		body := h.get(target).Body.String()
		if strings.Contains(body, "<script>") || strings.Contains(body, "\u202e") {
			t.Errorf("%s: the page runs or bends the text of an issue:\n%s", target, body)
		}
	}
	assertHas(t, h.get("/board").Body.String(), "&lt;script&gt;alert(1)&lt;/script&gt;", "(untitled)")
}

func TestDoneSaysHowManyIssuesAreNotLoaded(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seedClosed(core.ClosedPageSize + 3)
	assertHas(t, h.get("/board").Body.String(), "Done <span class=\"count\">53</span>", "3 older not shown")
}

func (h *harness) seedClosed(count int) {
	for i := range count {
		id := "demo-c" + strconv.Itoa(i)
		h.seed(id, "Closed "+id, "closed")
		h.repo.Memory.SeedClosed(id, time.Now(), "Done.")
	}
}

// The end of Done asks for a larger depth. Under a filter only a click does,
// and the filter keeps the depth.
func TestTheEndOfDoneLoadsMore(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seedClosed(120)
	for _, tc := range []struct {
		target string
		cards  int
		wants  []string
	}{
		{"/board", 50, []string{`hx-get="/board?closed=100"`, `hx-trigger="click, intersect"`}},
		{"/board?closed=x", 50, []string{`hx-get="/board?closed=100"`}},
		{"/board?closed=-1", 50, []string{`hx-get="/board?closed=100"`}},
		{"/board?closed=100", 100, []string{`hx-get="/board?closed=150"`, `name="closed" value="100" form="filter"`}},
		{"/board?closed=150", 120, nil},
		{"/board?closed=100&q=closed", 100, []string{`hx-get="/board?closed=150&amp;q=closed"`, `hx-trigger="click"`}},
	} {
		body := h.region(tc.target).Body.String()
		if got := strings.Count(body, `class="card"`); got != tc.cards {
			t.Errorf("%s: %d cards, want %d", tc.target, got, tc.cards)
		}
		assertHas(t, body, tc.wants...)
		if tc.cards == 120 && strings.Contains(body, `id="more"`) {
			t.Errorf("%s: every issue is there, and the page offers more", tc.target)
		}
	}
}

func TestDividersPartTheCardsByAge(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 9, 11, 12, 0, 0, 0, time.UTC)
	rows := []domain.IssueSummary{
		{ID: "demo-1", UpdatedAt: now.Add(-time.Hour)},
		{ID: "demo-2", UpdatedAt: now.Add(-48 * time.Hour)},
		{ID: "demo-3", UpdatedAt: now.Add(-30 * 24 * time.Hour)},
	}
	view := newBoardView(core.NewBoard(dashboard.Inputs{Ready: rows, Closed: rows}), core.Query{}, core.ClosedPageSize, now)
	var got []string
	for _, column := range view.Columns {
		for _, card := range column.Cards {
			for _, divider := range card.Dividers {
				got = append(got, column.Title+" "+card.ID+" "+divider.Text)
			}
		}
	}
	want := []string{"Ready demo-2 older than 1 day · 2", "Ready demo-3 older than 1 week · 1"}
	if !slices.Equal(got, want) {
		t.Errorf("got the dividers %q, want %q", got, want)
	}
}

func TestAPageWithNoStoreSaysWhy(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		start core.Startup
		wants []string
	}{
		"no store":                  {core.Startup{UnresolvedStore: "No task-manager store for /tmp/x"}, []string{"No store is open", "No task-manager store for /tmp/x", "--store-name"}},
		"a link that does not open": {core.Startup{LinkError: "invalid taskmgr link <b>"}, []string{"Cannot open the link", "invalid taskmgr link &lt;b&gt;"}},
	} {
		h := newHarness(t, t.TempDir(), func(o *Options) { o.Startup = tc.start })
		w := h.get("/board")
		if w.Code != http.StatusOK {
			t.Errorf("%s: status %d", name, w.Code)
		}
		assertHas(t, w.Body.String(), tc.wants...)
		h.assertNothingRan(t, name)
	}
}

func TestAFailedReadSaysWhy(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.repo.SetError(fakes.MethodDashboard, errors.New("the disk is gone"))
	w := h.get("/board")
	if w.Code != http.StatusInternalServerError {
		t.Errorf("status %d, want 500", w.Code)
	}
	assertHas(t, w.Body.String(), "The board could not be read", "the disk is gone", "<html")

	// htmx keeps the old rows of the page, and a notice has the reason.
	w = h.region("/board")
	if w.Code != http.StatusInternalServerError {
		t.Errorf("the region: %d, want 500", w.Code)
	}
	if w.Body.Len() != 0 {
		t.Errorf("the region answers with %q, and the reason is in a notice", w.Body.String())
	}
	assertHas(t, h.get("/notices").Body.String(), "The board could not be read. ", "the disk is gone")

	// Back in the browser asks for the whole page and keeps the old rows too.
	restore := h.request(http.MethodGet, "/board?q=parser")
	restore.Header.Set("HX-History-Restore-Request", "true")
	w = h.do(restore)
	if w.Code != http.StatusInternalServerError || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("a history restore: %d, %s", w.Code, w.Header().Get("Content-Type"))
	}
	assertHas(t, w.Body.String(), "the disk is gone")
	h.repo.SetError(fakes.MethodDashboard, nil)
	assertHas(t, h.do(restore).Body.String(), "<html", `value="parser"`)

	h.repo.SetError(fakes.MethodDashboard, nostore.New().HealthCheck(t.Context()))
	assertHas(t, h.get("/board").Body.String(), "No task-manager store here")
}

// A read that the stop cuts short is no success: htmx would draw the empty
// answer over the board.
func TestAReadThatTheStopCutsShortIsNoSuccess(t *testing.T) {
	t.Parallel()

	for name, headers := range map[string]map[string]string{
		"a page": nil, "a region": {"HX-Request": "true"},
	} {
		h := newHarness(t, t.TempDir(), func(o *Options) {
			o.Services.Repo = fakes.NewDelayingDashboardRepository(o.Services.Repo)
		})
		blocked := h.opts.Services.Repo.(*fakes.DelayingRepository)
		// http.Server gives each request this context (BaseContext).
		r := h.request(http.MethodGet, "/board").WithContext(h.http.BaseContext(nil))
		for key, value := range headers {
			r.Header.Set(key, value)
		}
		answers := make(chan *httptest.ResponseRecorder, 1)
		go func() { answers <- h.do(r) }()
		awaitRead(t, blocked)
		h.Shutdown(func(string) {})
		if w := <-answers; w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "taskmgr-ui is stopping") {
			t.Errorf("%s: %d with %q, want 503 with the reason", name, w.Code, w.Body.String())
		}
	}
}

// stopOnErr is the context of a request that a stop ends just before the
// handler looks at it, once the read is over.
type stopOnErr struct {
	context.Context
	stop     func()
	readOver atomic.Bool
}

func (c *stopOnErr) Err() error {
	if c.readOver.Load() {
		c.stop()
	}
	return c.Context.Err()
}

type notingRepository struct {
	repository.Repository
	readOver func()
}

func (n notingRepository) Dashboard(ctx context.Context, opts repository.DashboardOptions) (repository.DashboardData, error) {
	defer n.readOver()
	return n.Repository.Dashboard(ctx, opts)
}

func TestAStopRightAfterTheReadIsNoSuccess(t *testing.T) {
	t.Parallel()

	ctx := &stopOnErr{}
	h := newHarness(t, t.TempDir(), func(o *Options) {
		o.Services.Repo = notingRepository{o.Services.Repo, func() { ctx.readOver.Store(true) }}
	})
	ctx.Context, ctx.stop = h.http.BaseContext(nil), h.stop
	w := h.do(h.request(http.MethodGet, "/board").WithContext(ctx))
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "taskmgr-ui is stopping") {
		t.Errorf("%d with %q, want 503 with the reason", w.Code, w.Body.String())
	}
}

func TestABrowserThatLeftGetsNoAnswer(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir(), func(o *Options) {
		o.Services.Repo = fakes.NewDelayingDashboardRepository(o.Services.Repo)
	})
	ctx, leave := context.WithCancel(t.Context())
	answers := make(chan *httptest.ResponseRecorder, 1)
	go func() { answers <- h.do(h.request(http.MethodGet, "/board").WithContext(ctx)) }()
	awaitRead(t, h.opts.Services.Repo.(*fakes.DelayingRepository))
	leave()
	if w := <-answers; w.Body.Len() != 0 {
		t.Errorf("wrote %q", w.Body.String())
	}
	if got := len(h.logged.records(t, "the board was not read")); got != 0 {
		t.Errorf("%d records of a failed read, want none", got)
	}
}

func awaitRead(t *testing.T, repo *fakes.DelayingRepository) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); repo.InFlight() == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the board was never read")
		}
	}
}

func TestTheRootLeadsToTheBoard(t *testing.T) {
	t.Parallel()

	if w := newHarness(t, t.TempDir()).get("/"); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/board" {
		t.Errorf("got %d to %q, want 303 to the board", w.Code, w.Header().Get("Location"))
	}
}

var controlPattern = regexp.MustCompile(`(href|src|action|hx-get|hx-post)="([^"]*)"`)

// Every link, file and form of a page leads to a route.
func TestNoControlOfAPageIsDead(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seed("demo-1", "Fix the parser", "open")
	h.repo.Memory.Seed(memoryrepo.Issue{ID: "demo-2", Title: "Write the guide", DependsOn: []string{"demo-1"}})
	h.repo.Memory.Seed(memoryrepo.Issue{ID: "demo-3", Title: "The design", Type: "doc"})
	h.seedClosed(core.ClosedPageSize + 1)
	for page, least := range map[string]int{"/board": 11, "/issues/demo-2": 7, "/docs?doc=demo-3": 8, "/search?q=parser": 7} {
		h.notify("Not saved", false)
		body := h.get(page).Body.String()
		controls := controlPattern.FindAllStringSubmatch(body, -1)
		if len(controls) < least {
			t.Fatalf("%s: found only the controls %v", page, controls)
		}
		for _, control := range controls {
			target := html.UnescapeString(control[2])
			if anchor, inPage := strings.CutPrefix(target, "#"); inPage {
				assertHas(t, body, `id="`+anchor+`"`)
				continue
			}
			w := h.get(target)
			if control[1] == "hx-post" {
				w = h.do(h.request(http.MethodPost, target))
			}
			if w.Code != http.StatusOK && w.Code != http.StatusNoContent {
				t.Errorf("%s: %s leads to a %d", page, target, w.Code)
			}
		}
	}
}

func TestCardStatusWords(t *testing.T) {
	t.Parallel()

	card := newCardView(domain.IssueSummary{ID: "demo-1", Status: "in_progress"}, "open", core.Query{})
	if !card.ShowStatus || card.Status != "in progress" {
		t.Errorf("got %+v, want the words in progress", card)
	}
}

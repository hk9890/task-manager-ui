package web

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

const twoLines = "first line\n\n  second line\n"

// seedForm holds demo-1, an open issue with every field set.
func (h *harness) seedForm() {
	h.repo.Memory.Seed(memoryrepo.Issue{
		ID: "demo-1", Title: "Fix the parser", Status: "open", Type: "bug", Priority: 1, Assignee: "ann",
		Labels: []string{"backend", "agent-session:s-1"}, Description: twoLines,
	})
}

func (h *harness) stored(t *testing.T, id string) domain.IssueDetail {
	t.Helper()
	issue, err := h.repo.Memory.Issue(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return issue
}

// writes is the write calls the store got.
func (h *harness) writes() []fakes.Method {
	var writes []fakes.Method
	for _, call := range h.repo.Calls() {
		if !slices.Contains([]fakes.Method{fakes.MethodIssue, fakes.MethodCatalogs, fakes.MethodDashboard}, call.Method) {
			writes = append(writes, call.Method)
		}
	}
	return writes
}

var (
	inputPattern    = regexp.MustCompile(`<input type="(?:hidden|text)" name="([^"]+)" value="([^"]*)"`)
	selectPattern   = regexp.MustCompile(`(?s)<select name="([^"]+)">(.*?)</select>`)
	selectedPattern = regexp.MustCompile(`<option value="([^"]*)" selected>`)
	textPattern     = regexp.MustCompile(`(?s)<textarea name="([^"]+)"[^>]*>(.*?)</textarea>`)
)

// formFields is the fields of the form in body as a browser sends them: it
// drops the first line break of a textarea and ends each of its lines with
// CRLF. The hidden fields keep the LF of the page, which a browser may do.
func formFields(t *testing.T, body string) url.Values {
	t.Helper()
	_, form, found := strings.Cut(body, "<fieldset>")
	if !found {
		t.Fatalf("no form in:\n%s", body)
	}
	fields := url.Values{}
	for _, input := range inputPattern.FindAllStringSubmatch(form, -1) {
		fields.Set(input[1], html.UnescapeString(input[2]))
	}
	for _, choice := range selectPattern.FindAllStringSubmatch(form, -1) {
		chosen := selectedPattern.FindAllStringSubmatch(choice[2], -1)
		if len(chosen) != 1 {
			t.Fatalf("%s has %d chosen values, want 1: %s", choice[1], len(chosen), choice[2])
		}
		fields.Set(choice[1], html.UnescapeString(chosen[0][1]))
	}
	for _, area := range textPattern.FindAllStringSubmatch(form, -1) {
		text := strings.TrimPrefix(html.UnescapeString(area[2]), "\n")
		fields.Set(area[1], strings.ReplaceAll(text, "\n", "\r\n"))
	}
	return fields
}

func (h *harness) openForm(t *testing.T, target string) url.Values {
	t.Helper()
	w := h.get(target)
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status %d", target, w.Code)
	}
	return formFields(t, w.Body.String())
}

func assertLeadsTo(t *testing.T, w *httptest.ResponseRecorder, address string) {
	t.Helper()
	if w.Code != http.StatusOK || w.Header().Get("HX-Redirect") != address {
		t.Errorf("got %d to %q, want 200 to %s:\n%s", w.Code, w.Header().Get("HX-Redirect"), address, w.Body.String())
	}
}

func TestTheFormOpensWithTheFieldsOfTheIssue(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seedForm()
	body := h.get("/issues/demo-1/edit").Body.String()
	fields := formFields(t, body)
	for name, want := range map[string]string{
		"title": "Fix the parser", "status": "open", "type": "bug", "priority": "1", "assignee": "ann", "labels": "backend",
		"text": twoLines,
	} {
		if core.LineFeeds(fields.Get(name)) != want || fields.Get("was-"+name) != want {
			t.Errorf("%s shows %q and opened with %q, want %q", name, fields.Get(name), fields.Get("was-"+name), want)
		}
	}
	assertHas(t, body, "<h1 class=\"form-title\">Edit demo-1</h1>", `<option value="deferred">`)
	if created := h.get("/issues/new").Body.String(); strings.Contains(created, `name="status"`) || strings.Contains(created, `name="reason"`) {
		t.Error("the form of a new issue has a status or a reason")
	}
}

func TestACloseOpensTheFormOnTheReasonAndWritesNothing(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seedForm()
	assertHas(t, h.get("/issues/demo-1").Body.String(), `href="/issues/demo-1/edit?close=1"`)
	body := h.get("/issues/demo-1/edit?close=1").Body.String()
	assertHas(t, body, `<input type="text" name="reason" value="" autofocus>`, "Close demo-1")
	fields := formFields(t, body)
	if fields.Get("status") != domain.StatusClosed || fields.Get("was-status") != "open" || len(h.writes()) != 0 {
		t.Fatalf("the form shows %q and opened with %q, and the store got %v", fields.Get("status"), fields.Get("was-status"), h.writes())
	}

	fields.Set("reason", "Shipped.")
	assertLeadsTo(t, h.post("/issues/demo-1", fields), "/issues/demo-1")
	if issue := h.stored(t, "demo-1"); issue.Summary.Status != domain.StatusClosed || issue.CloseReason != "Shipped." {
		t.Errorf("the store holds %q with the reason %q", issue.Summary.Status, issue.CloseReason)
	}
	assertHas(t, strings.Join(h.noticeTexts(), "\n"), "Closed issue demo-1")

	// The page of the closed issue offers no close, and its address none either.
	assertHas(t, h.get("/issues/demo-1").Body.String(), `<button type="button" disabled>Close</button>`, "The issue is closed.")
	if w := h.get("/issues/demo-1/edit?close=1"); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "Issue demo-1 is closed") {
		t.Errorf("a close of the closed issue: %d", w.Code)
	}
}

func TestAnotherStatusReopensAClosedIssue(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seedForm()
	if err := h.repo.Memory.CloseIssue(context.Background(), "demo-1", domain.CloseIssueInput{Reason: "Shipped."}); err != nil {
		t.Fatal(err)
	}
	body := h.get("/issues/demo-1/edit").Body.String()
	assertHas(t, body, `<div class="reason">Reason <p>Shipped.</p></div>`)
	fields := formFields(t, body)
	if fields.Has("reason") {
		t.Error("the reason of an issue closed before is a field")
	}
	fields.Set("status", "deferred")
	assertLeadsTo(t, h.post("/issues/demo-1", fields), "/issues/demo-1")
	if got := h.stored(t, "demo-1").Summary.Status; got != "deferred" {
		t.Errorf("the status is %q, want deferred", got)
	}
}

// A browser sends CRLF, and cuts the line breaks out of a field of one line.
func TestASaveWithoutAChangeWritesNothing(t *testing.T) {
	t.Parallel()

	for name, text := range map[string]string{
		"several lines": twoLines, "an empty first line": "\n\nafter two empty lines", "CRLF in the store": "a\r\nb\r\n",
	} {
		h := newHarness(t, t.TempDir())
		h.repo.Memory.Seed(memoryrepo.Issue{ID: "demo-1", Title: "Fix\nthe parser", Status: "open", Type: "", Description: text})
		fields := h.openForm(t, "/issues/demo-1/edit")
		fields.Set("title", strings.ReplaceAll(fields.Get("title"), "\n", ""))
		assertLeadsTo(t, h.post("/issues/demo-1", fields), "/issues/demo-1")
		if writes := h.writes(); len(writes) != 0 {
			t.Errorf("%s: the store got %v", name, writes)
		}
		assertHas(t, strings.Join(h.noticeTexts(), "\n"), "No changes saved for issue demo-1")
	}
}

func TestAnUntouchedFieldKeepsANewerValue(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seedForm()
	fields := h.openForm(t, "/issues/demo-1/edit")
	newer, body := "ben", "a newer text"
	if err := h.repo.Memory.UpdateIssue(context.Background(), "demo-1", domain.UpdateIssueInput{Assignee: &newer, Description: &body, AddLabels: []string{"late"}}); err != nil {
		t.Fatal(err)
	}
	fields.Set("title", "Renamed")
	fields.Set("priority", "3")
	fields.Set("labels", "backend, api")
	assertLeadsTo(t, h.post("/issues/demo-1", fields), "/issues/demo-1")
	issue := h.stored(t, "demo-1")
	labels := slices.Sorted(slices.Values(issue.Summary.Labels))
	if issue.Summary.Title != "Renamed" || issue.Summary.Priority != 3 || issue.Summary.Assignee != "ben" || issue.Description != body ||
		!slices.Equal(labels, []string{"agent-session:s-1", "api", "backend", "late"}) {
		t.Errorf("the store holds %+v with the text %q", issue.Summary, issue.Description)
	}
}

func TestARefusedCloseSaysThatTheOtherChangesAreSaved(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seedForm()
	fields := h.openForm(t, "/issues/demo-1/edit?close=1")
	fields.Set("title", "Renamed")
	fields.Set("reason", "Shipped.")
	h.repo.SetError(fakes.MethodCloseIssue, domain.RepositoryError{Code: domain.ErrorCodeHookDenied, Operation: "close issue", Message: "no open children allowed"})

	w := h.post("/issues/demo-1", fields)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d, want 422", w.Code)
	}
	body := w.Body.String()
	assertHas(t, body, "no open children allowed\nThe other changes are saved.", "data-changed")
	if strings.Contains(body, "<html") {
		t.Error("the refusal is a whole page, want the form")
	}
	if got := len(h.logged.records(t, "issue write failed")); got != 1 {
		t.Errorf("%d records of the refusal, want 1", got)
	}
	again := formFields(t, body)
	if again.Get("was-title") != "Renamed" || again.Get("was-status") != "open" || again.Get("status") != "closed" || again.Get("reason") != "Shipped." {
		t.Errorf("the form holds %v", again)
	}

	h.repo.SetError(fakes.MethodCloseIssue, nil)
	mark := len(h.writes())
	assertLeadsTo(t, h.post("/issues/demo-1", again), "/issues/demo-1")
	if got := h.writes()[mark:]; !slices.Equal(got, []fakes.Method{fakes.MethodCloseIssue}) {
		t.Errorf("the second save wrote %v, want the close alone", got)
	}
}

func TestAnIssueClosedSinceTheFormOpenedStaysClosed(t *testing.T) {
	t.Parallel()

	for status, want := range map[string]string{"blocked": "was closed after this form opened", domain.StatusClosed: "closed already"} {
		h := newHarness(t, t.TempDir())
		h.seedForm()
		fields := h.openForm(t, "/issues/demo-1/edit")
		if err := h.repo.Memory.CloseIssue(context.Background(), "demo-1", domain.CloseIssueInput{Reason: "Theirs."}); err != nil {
			t.Fatal(err)
		}
		fields.Set("status", status)
		fields.Set("reason", "Mine.")
		w := h.post("/issues/demo-1", fields)
		if w.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d, want 422", status, w.Code)
		}
		assertHas(t, w.Body.String(), want, `value="Mine."`)
		if issue := h.stored(t, "demo-1"); issue.Summary.Status != domain.StatusClosed || issue.CloseReason != "Theirs." || len(h.writes()) != 0 {
			t.Errorf("%s: the store holds %q with the reason %q after %v", status, issue.Summary.Status, issue.CloseReason, h.writes())
		}
	}
}

func TestANewIssueIsCreatedOrComesBackAsTyped(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	fields := h.openForm(t, "/issues/new")
	fields.Set("type", "feature")
	fields.Set("priority", "0")
	fields.Set("labels", "ui, docs")
	fields.Set("text", "\r\n</textarea><script>alert(1)</script>\r\n")

	w := h.post("/issues", fields)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("an empty title: status %d, want 422", w.Code)
	}
	assertHas(t, w.Body.String(), `role="alert"`, "title")
	again := formFields(t, w.Body.String())
	for name := range fields {
		if again.Get(name) != fields.Get(name) {
			t.Errorf("%s came back as %q, want %q", name, again.Get(name), fields.Get(name))
		}
	}
	// The typed text comes back also when the choices cannot be read.
	h.repo.SetError(fakes.MethodCatalogs, errors.New("the disk is gone"))
	if got := formFields(t, h.post("/issues", fields).Body.String()); got.Get("type") != "feature" || got.Get("text") != fields.Get("text") {
		t.Errorf("without the choices the form holds %v", got)
	}

	again.Set("title", " New ")
	created := h.post("/issues", again)
	id := strings.TrimPrefix(created.Header().Get("HX-Redirect"), "/issues/")
	issue := h.stored(t, id)
	if issue.Summary.Title != "New" || issue.Summary.Type != "feature" || issue.Summary.Priority != 0 ||
		issue.Description != "\n</textarea><script>alert(1)</script>\n" || len(issue.Summary.Labels) != 2 {
		t.Errorf("the store holds %+v with the text %q", issue.Summary, issue.Description)
	}
	assertHas(t, strings.Join(h.noticeTexts(), "\n"), "Created issue "+id)
}

func TestAPostThatNoFormSentWritesNothing(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seedForm()
	fields := h.openForm(t, "/issues/demo-1/edit")
	missing := url.Values{"title": {"x"}, "priority": {"1"}}
	large := url.Values{"text": {strings.Repeat("x", maxBodyBytes)}}
	for name, tc := range map[string]struct {
		target string
		fields url.Values
		want   int
	}{
		"no opened values": {"/issues/demo-1", missing, 400}, "no priority": {"/issues", url.Values{"title": {"x"}}, 400},
		"too long": {"/issues", large, 413}, "a long comment": {"/issues/demo-1/comments", large, 413},
	} {
		if w := h.post(tc.target, tc.fields); w.Code != tc.want {
			t.Errorf("%s: status %d, want %d", name, w.Code, tc.want)
		}
	}
	old := h.request(http.MethodPost, "/issues/demo-1")
	old.Body = http.NoBody
	old.Header.Set(storeHeader, "OLD-1")
	if w := h.do(old); w.Code != http.StatusConflict {
		t.Errorf("an old store number: status %d, want 409", w.Code)
	}
	if writes := h.writes(); len(writes) != 0 || fields.Get("title") == "" {
		t.Errorf("the store got %v", writes)
	}
}

// slowRepository holds an update and a new comment until goOn, as a busy store does.
type slowRepository struct {
	repository.Repository
	goOn chan struct{}
}

func (r slowRepository) UpdateIssue(ctx context.Context, id string, input domain.UpdateIssueInput) error {
	<-r.goOn
	if err := ctx.Err(); err != nil {
		return err
	}
	return r.Repository.UpdateIssue(ctx, id, input)
}

func (r slowRepository) AddComment(ctx context.Context, id string, input domain.AddCommentInput) error {
	<-r.goOn
	return r.Repository.AddComment(ctx, id, input)
}

// Neither a closed tab nor a stop cuts a write, and the stop waits for it.
func TestAWriteOutlivesTheTabAndTheStop(t *testing.T) {
	t.Parallel()

	var goOn chan struct{}
	inBubble(t, func(t *testing.T, h *harness) {
		h.seedForm()
		fields := h.openForm(t, "/issues/demo-1/edit")
		fields.Set("title", "Renamed")
		ctx, leave := context.WithCancel(h.http.BaseContext(nil))
		r := httptest.NewRequest(http.MethodPost, h.origin()+"/issues/demo-1", strings.NewReader(fields.Encode())).WithContext(ctx)
		r.Header = h.request(http.MethodPost, "/issues/demo-1").Header
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		go h.do(r)
		synctest.Wait()
		leave()
		h.stop()
		if h.idleWithin(0) {
			t.Error("a stop does not wait for the write")
		}
		close(goOn)
		synctest.Wait()
		if got := h.stored(t, "demo-1").Summary.Title; got != "Renamed" {
			t.Errorf("the title is %q, want Renamed", got)
		}
	}, func(o *Options) {
		goOn = make(chan struct{})
		o.Services.Repo = slowRepository{o.Services.Repo, goOn}
	})
}

// A write that ends after a store switch is in its own store, and its answer says
// so. The page then leads to no issue of the new store.
func TestAWriteAcrossASwitchStaysInItsStore(t *testing.T) {
	t.Parallel()

	for target, want := range map[string]struct {
		outcome, leadsTo string
		status           int
	}{
		"/issues/demo-1":          {"Updated issue demo-1", "/board", http.StatusOK},
		"/issues/demo-1/comments": {"Added comment to demo-1", "", http.StatusNoContent},
	} {
		var goOn chan struct{}
		inBubble(t, func(t *testing.T, h *harness) {
			h.seedForm()
			other := h.offer("other")
			fields := h.openForm(t, "/issues/demo-1/edit")
			fields.Set("title", "Renamed")
			answers := make(chan *httptest.ResponseRecorder, 1)
			go func() { answers <- h.post(target, fields) }()
			synctest.Wait()
			assertLeadsToTheBoard(t, h.post("/stores/open", named("other")))
			page := h.open(h.load(t), nil)
			close(goOn)

			if w := <-answers; w.Code != want.status || w.Header().Get("HX-Redirect") != want.leadsTo {
				t.Errorf("%s: got %d to %q, want %d to %q", target, w.Code, w.Header().Get("HX-Redirect"), want.status, want.leadsTo)
			}
			if !slices.Contains(h.noticeTexts(), want.outcome) {
				t.Errorf("%s: the notices are %q, want %q", target, h.noticeTexts(), want.outcome)
			}
			if writes := h.writes(); len(writes) != 1 {
				t.Errorf("%s: the store of before got %v, want one write", target, writes)
			}
			if calls := other.CallsFor(fakes.MethodUpdateIssue); len(calls) != 0 {
				t.Errorf("%s: the new store got %v", target, calls)
			}
			synctest.Wait()
			if slices.Contains(page.topics(), "issues") {
				t.Errorf("%s: a page of the new store reads its issues again", target)
			}
			page.leave()
		}, func(o *Options) {
			goOn = make(chan struct{})
			o.NoAutoRefresh = true
			o.Services.Repo = slowRepository{o.Services.Repo, goOn}
		})
	}
}

// The watch of a store reports the writes of this server too. Without one, the
// server does.
func TestAWriteReachesThePagesOnce(t *testing.T) {
	t.Parallel()

	for name, watched := range map[string]bool{"a watched store": true, "a store with no watch": false} {
		var changes chan struct{}
		inBubble(t, func(t *testing.T, h *harness) {
			defer close(changes)
			h.seedForm()
			h.follow()
			page := h.open(h.load(t), nil)
			h.post("/issues/demo-1/comments", url.Values{"text": {"Seen"}})
			synctest.Wait()
			want := []string{"issues", "notices"}
			if watched {
				want = []string{"notices"}
			}
			got := slices.Sorted(slices.Values(page.topics()))
			if !slices.Equal(got, want) {
				t.Errorf("%s: the stream sent %q, want %q", name, got, want)
			}
		}, func(o *Options) {
			o.NoAutoRefresh = !watched
			changes = make(chan struct{})
			if watched {
				o.Services.Repo = watchedRepository{o.Services.Repo, changes, nil}
			}
		})
	}
}

// app.js measures the marked parts, so the notices stand over the buttons and
// the focus never goes behind a part that stays in view.
func TestPagesMarkThePartsThatStayInView(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seedForm()
	assertHas(t, h.get("/issues/demo-1").Body.String(), "<header data-head>", " data-foot>", " data-notices>")
	for _, target := range []string{"/issues/new", "/issues/demo-1/edit"} {
		assertHas(t, h.get(target).Body.String(), `<div class="actions" data-foot>`)
	}
}

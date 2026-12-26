package web

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hk9890/task-manager-ui/internal/core"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

func TestTheIssuePageShowsTheWholeIssue(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	h := newHarness(t, t.TempDir())
	h.seed("demo-2", "Write the guide", "open")
	h.seed("demo-3", "The release", "in_progress")
	h.repo.Memory.Seed(memoryrepo.Issue{
		ID: "demo-1", Title: "Fix the parser", Status: "in_progress", Type: "bug", Priority: 1, Assignee: "ann",
		Labels:      []string{"backend", "agent-session:s-1"},
		Description: "It *fails*.", Notes: "Seen twice.", DependsOn: []string{"demo-2"}, ParentID: "demo-3", Created: at,
	})
	h.repo.Memory.SeedComments("demo-1",
		memoryrepo.Comment{ID: "c1", Author: "ann", Body: "the older one", CreatedAt: at},
		memoryrepo.Comment{ID: "c2", Author: "ben", Body: "the newer one", CreatedAt: at.Add(time.Hour)})

	w := h.get("/issues/demo-1")
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	body := w.Body.String()
	assertHas(t, body, "<title>demo-1 Fix the parser · demo</title>", "<h1>Fix the parser</h1>", ">bug<", ">P1<", ">in progress<",
		"<dt>Assignee</dt><dd>ann</dd>", "<dt>Created</dt><dd>2026-01-02 04:04</dd>", `<span class="label">backend</span>`,
		"<p>It <em>fails</em>.</p>", "<p>Seen twice.</p>", "ben · 2026-01-02 05:04",
		"Blocked by", `<a href="/issues/demo-2">Write the guide</a>`, "Parent", `<a href="/issues/demo-3">The release</a>`)
	if strings.Contains(body, "agent-session") || strings.Contains(body, "s-1") {
		t.Error("the page shows a link label")
	}
	if strings.Index(body, "the newer one") > strings.Index(body, "the older one") {
		t.Error("the comments are not the newest first")
	}

	region := h.region("/issues/demo-1").Body.String()
	if !strings.HasPrefix(region, `<article id="region"`) || !strings.Contains(body, strings.TrimSpace(region)) {
		t.Errorf("the region is not the part of the page:\n%s", region)
	}
	assertHas(t, h.get("/board").Body.String(), `<a href="/issues/demo-1" draggable="false">Fix the parser</a>`)
}

func TestTheIssuePageShowsLocalTimes(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seed("demo-1", "Fix the parser", "open")
	h.repo.Memory.SeedComments("demo-1",
		memoryrepo.Comment{ID: "c1", Author: "ann", Body: "In the morning", CreatedAt: time.Date(2026, 12, 26, 7, 44, 0, 0, time.UTC)},
		memoryrepo.Comment{ID: "c2", Author: "ben", Body: "Around midnight", CreatedAt: time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)})

	assertHas(t, h.get("/issues/demo-1").Body.String(), "ann · 2026-12-26 08:44", "ben · 2027-01-01 00:30")
}

func TestTheIssuePageShowsHowLongAClosedIssueWasOpen(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	h := newHarness(t, t.TempDir())
	h.repo.Memory.Seed(memoryrepo.Issue{ID: "demo-1", Title: "Fix the parser", Status: "closed", Created: at})
	h.repo.Memory.SeedClosed("demo-1", at.Add(26*time.Hour), "Fixed.")

	assertHas(t, h.get("/issues/demo-1").Body.String(), "<dt>Duration</dt><dd>1d 2h</dd>",
		"<dt>Closed</dt><dd>2026-01-03 06:04</dd>", "<dt>Close reason</dt><dd>Fixed.</dd>")
}

func TestTheIssuePageShowsTextOfAnIssueAsText(t *testing.T) {
	t.Parallel()

	const attack = "<script>alert(1)</script>"
	h := newHarness(t, t.TempDir())
	h.repo.Memory.Seed(memoryrepo.Issue{ID: "demo-2", Title: attack, Type: attack, Status: "open"})
	h.repo.Memory.Seed(memoryrepo.Issue{
		ID: "demo-1", Title: attack, Type: attack, Status: "open", Assignee: attack, Labels: []string{attack},
		Description: attack, Notes: attack, DependsOn: []string{"demo-2"},
	})
	h.repo.Memory.SeedComments("demo-1", memoryrepo.Comment{ID: "c1", Author: attack, Body: attack})

	body := h.get("/issues/demo-1").Body.String()
	if strings.Contains(body, "<script>") {
		t.Errorf("the page runs the text of an issue:\n%s", body)
	}
	const shown = "&lt;script&gt;alert(1)&lt;/script&gt;"
	assertHas(t, body, "<h1>"+shown+"</h1>", `<span class="label">`+shown, `<p class="by">`+shown, "<dd>"+shown, `<pre class="source">`+shown)
}

func TestAnUnknownIssueIsA404ThatNamesTheStore(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	w := h.get("/issues/demo-9%3Cb%3E")
	if w.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404", w.Code)
	}
	assertHas(t, w.Body.String(), "<html", "No such issue", "The store demo has no issue demo-9&lt;b&gt;.")
	if w := h.region("/issues/demo-9"); w.Code != http.StatusNotFound || w.Body.Len() > 0 {
		t.Errorf("the region: %d with %q, want 404 with no text", w.Code, w.Body.String())
	}
	assertHas(t, h.get("/notices").Body.String(), "No such issue. The store demo has no issue demo-9.")
}

func TestAnIssueThatIsNotReadSaysWhy(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.repo.SetError(fakes.MethodIssue, errors.New("the disk is gone"))
	w := h.get("/issues/demo-1")
	if w.Code != http.StatusInternalServerError {
		t.Errorf("status %d, want 500", w.Code)
	}
	assertHas(t, w.Body.String(), "The issue could not be read", "the disk is gone")
	if got := len(h.logged.records(t, "an issue was not read")); got != 1 {
		t.Errorf("%d records, want 1", got)
	}
}

// A start from an issue link prints the address of that issue, which logs in
// as the one of the board does.
func TestTheAddressOfAnIssueLinkOpensTheIssue(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir(), func(o *Options) { o.Startup = core.Startup{OpenIssue: "demo-1"} })
	h.seed("demo-1", "Fix the parser", "open")
	path, found := strings.CutPrefix(h.URL(), h.origin())
	if !found || !regexp.MustCompile(`^/issues/demo-1\?token=[A-Z2-7]+$`).MatchString(path) {
		t.Fatalf("the address is %s", h.URL())
	}
	r := h.request(http.MethodGet, path)
	r.Header.Del("Cookie")
	w := h.do(r)
	if want := h.origin() + "/issues/demo-1"; w.Code != http.StatusSeeOther || w.Header().Get("Location") != want {
		t.Errorf("got %d to %q, want 303 to %s", w.Code, w.Header().Get("Location"), want)
	}
}

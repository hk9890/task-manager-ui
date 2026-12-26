package web

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

func seedDocs(h *harness) {
	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	h.repo.Memory.Seed(memoryrepo.Issue{ID: "demo-1", Title: "Design of the parser", Type: "doc", Status: "open", Description: "It *reads* tokens.", Notes: "Seen by ann.", Updated: now.Add(-time.Hour)})
	h.repo.Memory.Seed(memoryrepo.Issue{ID: "demo-2", Title: "The release guide", Type: "doc", Status: "closed", Updated: now})
	h.repo.Memory.Seed(memoryrepo.Issue{ID: "demo-3", Title: "Fix the parser", Type: "task", Status: "open", Updated: now})
}

func TestTheDocsPageListsEveryDoc(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	seedDocs(h)
	w := h.get("/docs")
	body := w.Body.String()
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	assertHas(t, body, "<title>Docs · demo</title>", `<a href="/docs" aria-current="page">Docs</a>`, `Docs <span class="count">2</span>`,
		`<span class="status">closed</span>`, "Select a doc to read it here.")
	if strings.Contains(body, "Fix the parser") {
		t.Error("a task is in the list of docs")
	}
	if strings.Index(body, "The release guide") > strings.Index(body, "Design of the parser") {
		t.Error("the last changed doc is not the first")
	}

	body = h.get("/docs?q=parser").Body.String()
	assertHas(t, body, "Design of the <mark>parser</mark>", `<span class="count">1 of 2</span>`, `value="parser"`)
	if strings.Contains(body, "The release guide") {
		t.Error("a doc that does not match is in the list")
	}
	assertHas(t, h.get("/docs?q=nothing").Body.String(), "No doc matches")
	assertHas(t, newHarness(t, t.TempDir()).get("/docs").Body.String(), "No docs")
}

func TestTheAddressOfADocShowsItsPreview(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	seedDocs(h)
	body := h.get("/docs?q=parser&doc=demo-1").Body.String()
	assertHas(t, body, "<p>It <em>reads</em> tokens.</p>", "<p>Seen by ann.</p>", `<a href="/issues/demo-1">Open the issue</a>`,
		`<a href="/docs?doc=demo-1&amp;q=parser" hx-get="/docs?doc=demo-1" aria-current="true">`,
		`<input type="hidden" name="doc" value="demo-1" form="docs-filter">`)

	region := h.region("/docs?q=parser&doc=demo-1").Body.String()
	if !strings.HasPrefix(region, `<div id="region"`) || !strings.Contains(body, strings.TrimSpace(region)) {
		t.Errorf("the region is not the part of the page:\n%s", region)
	}
	if found := regexp.MustCompile(`<textarea|<input type="(?:search|text)"`).FindString(region); found != "" {
		t.Errorf("the region holds the text field %s", found)
	}

	// A task is no doc, and its text is not shown as one.
	for _, id := range []string{"demo-3", "demo-9%3Cb%3E"} {
		body := h.get("/docs?doc=" + id).Body.String()
		assertHas(t, body, "The store has no doc demo-", "The release guide")
		if strings.Contains(body, "<b>") || strings.Contains(body, "Open the issue") {
			t.Errorf("%s: the page shows a preview:\n%s", id, body)
		}
	}
}

func TestADocsReadThatFailsSaysWhy(t *testing.T) {
	t.Parallel()

	for method, wants := range map[fakes.Method][]string{
		fakes.MethodSearch: {"The docs could not be read", "the docs were not read"},
		fakes.MethodIssue:  {"The doc could not be read", "a doc was not read"},
	} {
		h := newHarness(t, t.TempDir())
		seedDocs(h)
		h.repo.SetError(method, errors.New("the disk is gone"))
		w := h.get("/docs?doc=demo-1")
		if w.Code != http.StatusInternalServerError {
			t.Errorf("%s: status %d, want 500", method, w.Code)
		}
		assertHas(t, w.Body.String(), wants[0], "the disk is gone")
		if got := len(h.logged.records(t, wants[1])); got != 1 {
			t.Errorf("%s: %d records, want 1", method, got)
		}
	}
}

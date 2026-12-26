package web

import (
	"html"
	"net/http"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/core"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
)

// The pages are the GET routes that answer with the layout, so a new page
// without a line in the help fails.
func TestTheHelpNamesEveryPage(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seed("demo-1", "Fix the parser", "open")
	h.repo.Memory.SeedComments("demo-1", memoryrepo.Comment{ID: "c1", Author: "ann", Body: "Seen"})
	help := h.get("/help").Body.String()

	fill := strings.NewReplacer("{$}", "", "{id}", "demo-1", "{comment}", "c1", "{n}", "none", "{file}", "app.css")
	pages := 0
	for _, r := range h.routeTable() {
		// The event stream does not end.
		if r.method != http.MethodGet || r.pattern == "/events" {
			continue
		}
		if !strings.Contains(h.get(fill.Replace(r.pattern)).Body.String(), "<main>") {
			continue
		}
		pages++
		assertHas(t, help, "<code>"+r.pattern+"</code>")
	}
	if pages != len(helpPages) {
		t.Errorf("the help names %d pages, and the interface has %d", len(helpPages), pages)
	}
}

func TestTheHelpNamesEveryExemptAction(t *testing.T) {
	t.Parallel()

	_, exempt, _ := strings.Cut(newHarness(t, t.TempDir()).get("/help").Body.String(), `<section id="exempt"`)
	for _, exemption := range core.WebExempt {
		assertHas(t, exempt, "<dt>"+html.EscapeString(exemption.Action)+"</dt><dd>"+html.EscapeString(exemption.Reason)+"</dd>")
	}
}

func TestTheHelpNeedsNoStore(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir(), func(o *Options) { o.Startup = core.Startup{UnresolvedStore: "No task-manager store for /src"} })
	if w := h.get("/help"); w.Code != http.StatusOK {
		t.Errorf("got %d, want 200", w.Code)
	}
}

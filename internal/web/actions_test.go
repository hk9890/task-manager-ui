package web

import (
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/core"
)

// actionGaps names what keeps the web interface and the list of actions apart.
func actionGaps(actions []string, routes []route, marked, pending []string, exempt map[string]string) []string {
	var gaps []string
	routed := slices.Clone(marked)
	for _, r := range routes {
		routed = append(routed, r.actions...)
	}
	for _, id := range actions {
		_, exempted := exempt[id]
		places := 0
		for _, has := range []bool{slices.Contains(routed, id), slices.Contains(pending, id), exempted} {
			if has {
				places++
			}
		}
		switch {
		case places == 0:
			gaps = append(gaps, id+" has no route, no marker, no pending entry and no exemption")
		case places > 1:
			gaps = append(gaps, id+" is in two of the routes, the pending entries and the exemptions")
		}
	}
	for _, id := range slices.Concat(routed, pending, slices.Collect(maps.Keys(exempt))) {
		if !slices.Contains(actions, id) {
			gaps = append(gaps, id+" is no action")
		}
	}
	for id, reason := range exempt {
		if reason == "" {
			gaps = append(gaps, id+" is exempt with no reason")
		}
	}
	return gaps
}

// markedActions is the actions that app.js does without a request of its own, by
// their marker in the templates.
func markedActions(t *testing.T) []string {
	t.Helper()
	files, err := fs.Glob(templateFiles, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	script := readAsset(t, "app.js")
	var marked []string
	for _, file := range files {
		data, err := templateFiles.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, found := range regexp.MustCompile(`data-does="([^"]*)"`).FindAllStringSubmatch(string(data), -1) {
			if !strings.Contains(script, `"`+found[1]+`"`) {
				t.Errorf("%s marks %s, and app.js does not know it", file, found[1])
			}
			marked = append(marked, found[1])
		}
	}
	return marked
}

// Every operator action has a route or a marker, or a list says why it has none.
func TestEveryActionHasARoute(t *testing.T) {
	t.Parallel()

	routes, marked := newHarness(t, t.TempDir()).routeTable(), markedActions(t)
	for _, gap := range actionGaps(core.Actions, routes, marked, core.WebPending, core.WebExempt) {
		t.Error(gap)
	}

	added := append(slices.Clone(core.Actions), "issue.archive")
	if gaps := actionGaps(added, routes, marked, core.WebPending, core.WebExempt); !slices.Contains(gaps, "issue.archive has no route, no marker, no pending entry and no exemption") {
		t.Errorf("a new action with no route was not found: %q", gaps)
	}
}

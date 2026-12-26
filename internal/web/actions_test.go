package web

import (
	"maps"
	"slices"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/core"
)

// actionGaps names what keeps the web interface and the list of actions apart.
func actionGaps(actions []string, routes []route, pending []string, exempt map[string]string) []string {
	var gaps, routed []string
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
			gaps = append(gaps, id+" has no route, no pending entry and no exemption")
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

// Every operator action has a route, or a list says why it has none.
func TestEveryActionHasARoute(t *testing.T) {
	t.Parallel()

	routes := newHarness(t, t.TempDir()).routeTable()
	for _, gap := range actionGaps(core.Actions, routes, core.WebPending, core.WebExempt) {
		t.Error(gap)
	}

	added := append(slices.Clone(core.Actions), "issue.archive")
	if gaps := actionGaps(added, routes, core.WebPending, core.WebExempt); !slices.Contains(gaps, "issue.archive has no route, no pending entry and no exemption") {
		t.Errorf("a new action with no route was not found: %q", gaps)
	}
}

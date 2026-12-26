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
func actionGaps(actions []string, routes []route, marked []string, exempt map[string]core.Exemption) []string {
	var gaps []string
	routed := slices.Clone(marked)
	for _, r := range routes {
		routed = append(routed, r.actions...)
	}
	for _, id := range actions {
		_, exempted := exempt[id]
		switch has := slices.Contains(routed, id); {
		case !has && !exempted:
			gaps = append(gaps, id+" has no route, no marker and no exemption")
		case has && exempted:
			gaps = append(gaps, id+" is exempt and has a route or a marker")
		}
	}
	for _, id := range slices.Concat(routed, slices.Collect(maps.Keys(exempt))) {
		if !slices.Contains(actions, id) {
			gaps = append(gaps, id+" is no action")
		}
	}
	for id, exemption := range exempt {
		if exemption.Action == "" || exemption.Reason == "" {
			gaps = append(gaps, id+" is exempt with no name or no reason")
		}
	}
	return gaps
}

// templateTexts is the text of each template, by its file.
func templateTexts(t *testing.T) map[string]string {
	t.Helper()
	files, err := fs.Glob(templateFiles, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{}
	for _, file := range files {
		data, err := templateFiles.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		texts[file] = string(data)
	}
	return texts
}

// markedActions is the actions that app.js does without a request of its own, by
// their marker in the templates.
func markedActions(t *testing.T) []string {
	t.Helper()
	script := readAsset(t, "app.js")
	var marked []string
	for file, text := range templateTexts(t) {
		for _, found := range regexp.MustCompile(`data-does="([^"]*)"`).FindAllStringSubmatch(text, -1) {
			if !strings.Contains(script, `"`+found[1]+`"`) {
				t.Errorf("%s marks %s, and app.js does not know it", file, found[1])
			}
			marked = append(marked, found[1])
		}
	}
	return marked
}

// Every operator action has a route or a marker, or an exemption says why it has
// none.
func TestEveryActionHasARoute(t *testing.T) {
	t.Parallel()

	routes, marked := newHarness(t, t.TempDir()).routeTable(), markedActions(t)
	for _, gap := range actionGaps(core.Actions, routes, marked, core.WebExempt) {
		t.Error(gap)
	}

	added := append(slices.Clone(core.Actions), "issue.archive")
	if gaps := actionGaps(added, routes, marked, core.WebExempt); !slices.Contains(gaps, "issue.archive has no route, no marker and no exemption") {
		t.Errorf("a new action with no route was not found: %q", gaps)
	}
}

// unmarkedButtons is why a button needs no marker, by an attribute that only
// such buttons have.
var unmarkedButtons = map[string]string{
	`aria-label="Menu of {{.ID}}"`: "opens a menu, which is no action",
	`data-intent="{{.Name}}"`:      "types the command of an intent into the prompt; the send is the action conversation.intent",
	`id="selection-quote"`:         "app.js sends its request, and the route names selection.quote",
	`type="button" disabled`:       "is always off",
}

var (
	buttonTag     = regexp.MustCompile(`<button(?:\{\{.*?\}\}|[^>])*>`)
	namedInMarkup = regexp.MustCompile(`\s(?:hx-(?:get|post|put|patch|delete)=|type="submit"|data-does=")`)
)

// buttonGaps names each button that can do an action of app.js that no marker
// names, and each exception that no button needs.
func buttonGaps(templates, exceptions map[string]string) []string {
	var gaps []string
	needed := map[string]bool{}
	for file, text := range templates {
		for _, button := range buttonTag.FindAllString(text, -1) {
			if namedInMarkup.MatchString(button) {
				continue
			}
			excepted := false
			for attribute := range exceptions {
				if strings.Contains(button, attribute) {
					excepted, needed[attribute] = true, true
				}
			}
			if !excepted {
				gaps = append(gaps, file+": "+button+" sends no request, submits no form and has no data-does")
			}
		}
	}
	for attribute, reason := range exceptions {
		if reason == "" {
			gaps = append(gaps, attribute+" is an exception with no reason")
		}
		if !needed[attribute] {
			gaps = append(gaps, attribute+" is an exception that no button needs")
		}
	}
	return gaps
}

// Every button names its action: in its route, in the form it submits or in a
// marker.
func TestEveryButtonOfTheScriptHasAMarker(t *testing.T) {
	t.Parallel()

	templates := templateTexts(t)
	for _, gap := range buttonGaps(templates, unmarkedButtons) {
		t.Error(gap)
	}

	const added = `<button type="button" data-archive="{{.ID}}" hx-swap="none">`
	templates["templates/added.html"] = added + "Archive</button>"
	if gaps := buttonGaps(templates, unmarkedButtons); !slices.Contains(gaps, "templates/added.html: "+added+" sends no request, submits no form and has no data-does") {
		t.Errorf("a new button with no marker was not found: %q", gaps)
	}
}

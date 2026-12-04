package board

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/domain"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/issuerow"
)

func openRows(n int) []domain.IssueSummary {
	rows := make([]domain.IssueSummary, n)
	for i := range rows {
		rows[i] = domain.IssueSummary{ID: fmt.Sprintf("tm-%02d", i), Title: "Issue", Status: "open", Type: "task"}
	}
	return rows
}

// A refresh keeps the rows outside the window counted on the bottom border:
// the note would otherwise blink off and on with every reload.
func TestARefreshKeepsTheBottomNote(t *testing.T) {
	col := Column{Title: "Ready", Rows: openRows(30), Total: 30, TotalIsExact: true}
	state := State{Columns: []Column{col}, Width: 40, Height: 14}
	atRest := testui.AnsiEscapePattern.ReplaceAllString(Render(state), "")
	if !strings.Contains(atRest, " more ─╯") {
		t.Fatalf("setup: the column at rest has no note:\n%s", atRest)
	}

	state.Columns[0].Loading = true
	refreshing := testui.AnsiEscapePattern.ReplaceAllString(Render(state), "")
	if refreshing != atRest {
		t.Fatalf("a refresh changes the column:\nat rest:\n%s\nrefreshing:\n%s", atRest, refreshing)
	}
}

// A column on its first load counts nothing yet: its header is the skeleton
// glyph, not a 0 that reads as an empty column.
func TestAColdStartHeaderIsTheSkeletonGlyph(t *testing.T) {
	state := State{Columns: []Column{{Title: "Ready", Loading: true}}, Width: 40, Height: 14}
	view := testui.AnsiEscapePattern.ReplaceAllString(Render(state), "")
	if !strings.Contains(view, "─ "+issuerow.SkeletonGlyph+" ─╮") || strings.Contains(view, "─ 0 ─╮") {
		t.Fatalf("the cold-start header is not the skeleton glyph:\n%s", view)
	}
}

// The store search loads one page: a header over a page the store holds more
// matches than reads the page against them, and the bottom border counts only
// the rows of the page, which the keys reach.
func TestASearchPageCountsItselfAgainstTheStore(t *testing.T) {
	col := Column{Title: "Search", Rows: openRows(20), Total: 25, TotalIsExact: false}
	view := testui.AnsiEscapePattern.ReplaceAllString(Render(State{Columns: []Column{col}, Width: 40, Height: 14, Search: true, Query: "issue"}), "")
	if !strings.Contains(view, "─ 20 of 25 ─╮") {
		t.Fatalf("the search header does not count the page against the store:\n%s", view)
	}
	if !strings.Contains(view, "─ 15 more ─╯") {
		t.Fatalf("the bottom border does not count the rest of the page alone:\n%s", view)
	}
}

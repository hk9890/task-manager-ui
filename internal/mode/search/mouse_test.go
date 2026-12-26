package search

import (
	"testing"

	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	uiboard "github.com/hk9890/task-manager-ui/internal/ui/board"
)

func mouseSearch(t *testing.T) *Model {
	t.Helper()
	gw := fakes.NewTracked()
	seedStore(gw)
	return openedModel(t, gw)
}

// TestHitTestReportsTheResultTheRendererDrewThere asks the renderer where it
// drew each result and the hit test what is there, on both lines of the row.
func TestHitTestReportsTheResultTheRendererDrewThere(t *testing.T) {
	t.Parallel()

	m := mouseSearch(t)
	view := m.View(0)
	for row, issue := range m.issues {
		x, y := testui.FindCell(t, view, issue.Title)
		for line := 0; line < 2; line++ {
			hit, ok := uiboard.HitTest(m.viewState(0), x, y+line)
			if !ok || hit.Row != row {
				t.Errorf("line %d of %q: the hit test reports row %d (ok %v), want %d", line, issue.Title, hit.Row, ok, row)
			}
		}
	}

	// The query line is no result.
	x, y := testui.FindCell(t, view, "search the store")
	if hit, ok := uiboard.HitTest(m.viewState(0), x, y); ok {
		t.Errorf("the query line reports a hit: %#v", hit)
	}
}

func TestMouseSelectsOpensAndScrollsTheResults(t *testing.T) {
	t.Parallel()

	m := mouseSearch(t)

	cmd := m.Update(testui.MouseAt(t, m.View(0), mode.MouseClick, "Session notes", 0))
	if m.list.SelectedRow != 2 || cmd == nil || testui.OpenedIssueID(cmd, mode.Search) != "" {
		t.Fatalf("first click: selected row %d, cmd %v; want row 2 selected and Detail not opened", m.list.SelectedRow, cmd != nil)
	}
	if got := testui.OpenedIssueID(m.Update(testui.MouseAt(t, m.View(0), mode.MouseClick, "Session notes", 200)), mode.Search); got != "tm-3" {
		t.Fatalf("a second click on the same result opened %q, want Detail of tm-3", got)
	}

	m.Update(testui.MouseAt(t, m.View(0), mode.MouseWheelUp, "Session notes", 1000))
	if m.list.SelectedRow != 1 {
		t.Fatalf("a wheel notch up left row %d selected, want 1", m.list.SelectedRow)
	}
	m.Update(testui.MouseAt(t, m.View(0), mode.MouseWheelDown, "Session notes", 1100))
	if m.list.SelectedRow != 2 {
		t.Fatalf("a wheel notch down left row %d selected, want 2", m.list.SelectedRow)
	}
}

func TestPointerMarksTheResultUnderItUntilItLeaves(t *testing.T) {
	t.Parallel()

	m := mouseSearch(t)
	m.Update(testui.MouseAt(t, m.View(0), mode.MouseMove, "Triage inbox", 0))
	state := m.viewState(0)
	if hover := m.list.Hover(state); hover == nil || hover.Row != 1 {
		t.Fatalf("the pointer on the second result marks %#v", hover)
	}

	m.Update(mode.MouseMsg{Kind: mode.MouseLeave})
	if hover := m.list.Hover(m.viewState(0)); hover != nil {
		t.Fatalf("the pointer left and %#v is still marked", hover)
	}
}

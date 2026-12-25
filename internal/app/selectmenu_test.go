package app

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/selectmenu"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
	"github.com/hk9890/task-manager-ui/internal/ui/toaster"
)

// selectTwoTitles drags from the first in-progress title to the second and
// releases, so the menu is up over a box that holds both.
func selectTwoTitles(t *testing.T) (Model, *[]string) {
	t.Helper()
	m, copied := newSelectingShell(t)
	return dragTwoTitles(t, m), copied
}

// dragTwoTitles is the drag and release of selectTwoTitles on m.
func dragTwoTitles(t *testing.T, m Model) Model {
	t.Helper()
	m = send(t, m, testui.Press("right"))
	x, y := testui.FindCell(t, testui.View(m), "progress-first")
	m = send(t, m, testui.Click(x, y, tea.MouseLeft))
	endX, endY := testui.FindCell(t, testui.View(m), "progress-second")
	endX += len("progress-second") - 1
	m = send(t, m, testui.Drag(endX, endY))
	m = send(t, m, testui.Release(endX, endY))
	if m.selMenu == nil {
		t.Fatal("the release of a selection opened no menu")
	}
	return m
}

// TestReleaseCopiesAndOpensTheMenuBesideThePointer: the copy does not wait
// for the menu, and the menu stands below and right of the release cell.
func TestReleaseCopiesAndOpensTheMenuBesideThePointer(t *testing.T) {
	m, copied := selectTwoTitles(t)
	if len(*copied) != 1 {
		t.Fatalf("release copied %d times, want once before any entry is chosen", len(*copied))
	}
	view := testui.View(m)
	_, endY := testui.FindCell(t, view, "progress-second")
	_, titleY := testui.FindCell(t, view, "Sent ")
	if titleY != endY+2 {
		t.Fatalf("the menu title is on row %d, want %d: the top border, one blank row under the release", titleY, endY+2)
	}
	if !strings.Contains(view, "\x1b[0;7m") {
		t.Fatalf("the box left the screen when the menu opened:\n%s", view)
	}
}

// TestTheMenuStandsInABlankRing: the row above the menu is blank from one
// cell left of it to one cell right of it.
func TestTheMenuStandsInABlankRing(t *testing.T) {
	m, _ := selectTwoTitles(t)
	view := testui.View(m)
	left, top := testui.FindCell(t, view, "╭─ Sent ")
	width, _ := selectmenu.Size(m.selMenu.state())
	above := ansi.Strip(ansi.Cut(strings.Split(view, "\n")[top-1], left-1, left+width+1))
	if strings.TrimSpace(above) != "" || len(above) != width+2 {
		t.Fatalf("the row above the menu is %q, want %d blank cells:\n%s", above, width+2, view)
	}
}

func TestQuoteInACommentOpensTheCommentEditorWithTheTextQuoted(t *testing.T) {
	m, _ := selectTwoTitles(t)
	x, y := testui.FindCell(t, testui.View(m), "Quote in a comment on tm-4")
	m = send(t, m, testui.Click(x, y, tea.MouseLeft))
	if m.selMenu != nil || m.active != mode.IssueEdit || m.editorTarget.issueID != "tm-4" {
		t.Fatalf("menu %v, active %v on %q: want the comment editor on tm-4", m.selMenu != nil, m.active, m.editorTarget.issueID)
	}
	view := testui.AnsiEscapePattern.ReplaceAllString(testui.View(m), "")
	if !strings.Contains(view, "> progress-first") || !strings.Contains(view, "> progress-second") {
		t.Fatalf("the comment does not quote the selection:\n%s", view)
	}
}

// TestTheQuoteGoesToTheIssueItsLabelNames: a refresh that moves the selection
// under the menu does not move the quote to another issue.
func TestTheQuoteGoesToTheIssueItsLabelNames(t *testing.T) {
	m, _ := selectTwoTitles(t)
	m = send(t, m, mode.SelectionChangedMsg{Mode: mode.Board, Selection: &mode.Selection{Issue: domain.IssueSummary{ID: "tm-2"}}})
	x, y := testui.FindCell(t, testui.View(m), "Quote in a comment on tm-4")
	m = send(t, m, testui.Click(x, y, tea.MouseLeft))
	if m.active != mode.IssueEdit || m.editorTarget.issueID != "tm-4" {
		t.Fatalf("active %v on %q: want the comment editor on tm-4, the issue the label names", m.active, m.editorTarget.issueID)
	}
}

// TestTheStartupErrorIsDrawnOverTheMenu: with the startup error up the shell
// takes no key and no click but quit, so a menu over it could not be closed.
func TestTheStartupErrorIsDrawnOverTheMenu(t *testing.T) {
	m, _ := selectTwoTitles(t)
	m.fatalErrTitle = "No task-manager store here"
	if view := testui.View(m); !strings.Contains(view, "No task-manager store here") {
		t.Fatalf("the menu hides the startup error:\n%s", view)
	}
}

// TestSearchTheStoreSearchesOnceForTheTextOnOneLine: the first open of the
// store search runs one search, and it is for the selected text.
func TestSearchTheStoreSearchesOnceForTheTextOnOneLine(t *testing.T) {
	m, gw := newMouseShellOn(t)
	var copied []string
	m.copyText = func(text string) tea.Cmd {
		copied = append(copied, text)
		return nil
	}
	m = dragTwoTitles(t, m)
	before := len(gw.CallsFor(fakes.MethodSearch))
	m = pressKey(t, m, "enter")
	if m.selMenu != nil || m.active != mode.Search {
		t.Fatalf("active %v: want the store search", m.active)
	}
	want := strings.Join(strings.Fields(copied[0]), " ")
	calls := gw.CallsFor(fakes.MethodSearch)[before:]
	if len(calls) != 1 || calls[0].Args.(domain.SearchIssuesQuery).Text != want {
		t.Fatalf("searched %#v, want one search for %q", calls, want)
	}
}

// TestAQuoteSavedAsItIsKeepsNoTrailingLines: the quote opens with an empty
// line under it for the cursor, and a save with nothing typed drops it.
func TestAQuoteSavedAsItIsKeepsNoTrailingLines(t *testing.T) {
	m, gw := newMouseShellOn(t)
	m.copyText = func(string) tea.Cmd { return nil }
	m = dragTwoTitles(t, m)
	x, y := testui.FindCell(t, testui.View(m), "Quote in a comment on tm-4")
	m = send(t, m, testui.Click(x, y, tea.MouseLeft))
	m = pressKey(t, m, "ctrl+s")
	calls := gw.CallsFor(fakes.MethodAddComment)
	if len(calls) != 1 {
		t.Fatalf("AddComment calls = %#v", calls)
	}
	if body := calls[0].Args.(domain.AddCommentInput).Body; !strings.HasPrefix(body, "> progress-first") || strings.HasSuffix(body, "\n") {
		t.Fatalf("the saved quote is %q: want the quote, with no line break at its end", body)
	}
}

// TestAToastIsDrawnOverTheMenu:the toast's timer runs while the menu is up,
// so the toast must be seen there.
func TestAToastIsDrawnOverTheMenu(t *testing.T) {
	m, _ := selectTwoTitles(t)
	_ = m.showToast("Launch failed: no such tool", toaster.StyleError)
	if view := testui.View(m); !strings.Contains(view, "Launch failed") {
		t.Fatalf("the toast is hidden under the menu:\n%s", view)
	}
}

// TestAResizeEndsADragWithoutACopy: the box stands over a screen of the old
// size, so a resize drops it and the release copies nothing.
func TestAResizeEndsADragWithoutACopy(t *testing.T) {
	m, copied := newSelectingShell(t)
	m = send(t, m, testui.Press("right"))
	x, y := testui.FindCell(t, testui.View(m), "progress-first")
	m = send(t, m, testui.Click(x, y, tea.MouseLeft))
	m = send(t, m, testui.Drag(x+10, y+2))
	m = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 30})
	if m.sel.active || m.press != nil {
		t.Fatal("the drag survived the resize")
	}
	if m = send(t, m, testui.Release(x+10, y+2)); len(*copied) != 0 || m.selMenu != nil {
		t.Fatalf("the release after a resize copied %q and opened a menu: %v", *copied, m.selMenu != nil)
	}
}

func TestQuotableDropsTheScreenChromeAndKeepsTheIndent(t *testing.T) {
	cases := []struct {
		name, box string
		want      []string
	}{
		{
			name: "pane border, gutter and padding",
			box:  "│▌ first line   │\n│▌   indented   │\n│▌ last         │",
			want: []string{"first line", "  indented", "last"},
		},
		{
			name: "border rows above and below",
			box:  "╭──────╮\n│ text │\n╰──────╯",
			want: []string{"text"},
		},
		{
			name: "text with no chrome",
			box:  "plain",
			want: []string{"plain"},
		},
		{
			name: "a tree drawn in the text keeps its glyphs",
			box:  "│  ├── app/   │\n│  └── ui/    │",
			want: []string{"├── app/", "└── ui/"},
		},
	}
	for _, tc := range cases {
		if got := quotable(tc.box); strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("%s: quotable gives %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestTheMenuHoldsTheScreenUntilItCloses: a key the board takes is dropped,
// Escape closes the menu, and a click outside closes it without selecting
// the row under the click.
func TestTheMenuHoldsTheScreenUntilItCloses(t *testing.T) {
	m, _ := selectTwoTitles(t)
	selected := m.currentSelection().Issue.ID
	// left would focus the column of ready-first and select it.
	if m = pressKey(t, m, "left"); m.selMenu == nil || m.currentSelection().Issue.ID != selected {
		t.Fatal("a key reached the board under the menu")
	}
	if m = pressKey(t, m, "esc"); m.selMenu != nil {
		t.Fatal("escape did not close the menu")
	}

	m, _ = selectTwoTitles(t)
	x, y := testui.FindCell(t, testui.View(m), "ready-first")
	if m = send(t, m, testui.Click(x, y, tea.MouseLeft)); m.selMenu != nil {
		t.Fatal("a click outside did not close the menu")
	}
	if got := m.currentSelection().Issue.ID; got != selected {
		t.Fatalf("the click that closed the menu selected %q, want %q kept", got, selected)
	}
}

// TestTheStartupErrorIsDrawnOverADrag: with the startup error up the shell
// takes no mouse event, so a drag drawn over it could never end.
func TestTheStartupErrorIsDrawnOverADrag(t *testing.T) {
	m, _ := newSelectingShell(t)
	x, y := testui.FindCell(t, testui.View(m), "progress-first")
	m = send(t, m, testui.Click(x, y, tea.MouseLeft))
	m = send(t, m, testui.Drag(x+10, y+2))
	if !m.sel.active {
		t.Fatal("the drag did not begin")
	}
	m.fatalErrTitle = "No task-manager store here"
	if view := testui.View(m); !strings.Contains(view, "No task-manager store here") {
		t.Fatalf("the drag hides the startup error:\n%s", view)
	}
}

// TestASizeThatLeavesTheScreenAsItIsKeepsTheMenu: a terminal can send the
// size it already has, and a change the margin takes up moves no cell.
func TestASizeThatLeavesTheScreenAsItIsKeepsTheMenu(t *testing.T) {
	m, _ := selectTwoTitles(t)
	if m = send(t, m, tea.WindowSizeMsg{Width: 160, Height: 30}); m.selMenu == nil {
		t.Fatal("the same size closed the menu")
	}
	if m = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 30}); m.selMenu != nil {
		t.Fatal("a resize left the menu over a screen of the old size")
	}
}

// TestABoxOfBordersAloneLeavesQuoteAndSearchOff: a drag down a column border
// sends the border, but leaves the quote and the search no text.
func TestABoxOfBordersAloneLeavesQuoteAndSearchOff(t *testing.T) {
	m, copied := newSelectingShell(t)
	// The empty column draws its placeholder right of its left border and
	// the 2-cell gutter.
	x, y := testui.FindCell(t, testui.View(m), "No issues")
	x -= 3
	m = send(t, m, testui.Click(x, y, tea.MouseLeft))
	m = send(t, m, testui.Drag(x, y+2))
	m = send(t, m, testui.Release(x, y+2))
	if m.selMenu == nil || len(*copied) != 1 || strings.Trim((*copied)[0], "│\n") != "" {
		t.Fatalf("copied %q, menu %v: want the border sent and the menu open", *copied, m.selMenu != nil)
	}
	for _, action := range m.selMenu.entries[:2] {
		if !action.entry.Disabled {
			t.Errorf("%q is on for a box of borders alone", action.entry.Label)
		}
	}
	if label := m.selMenu.entries[m.selMenu.cursor].entry.Label; label != "Close" {
		t.Errorf("the cursor is on %q, want Close", label)
	}
}

// TestTheMenuActsOnlyOnASelectionWithText: a drag over the selection bar alone
// leaves no text to ask about, search for or quote.
func TestTheMenuActsOnlyOnASelectionWithText(t *testing.T) {
	m, _, _, _ := agentShell(t)
	for text, disabled := range map[string]bool{
		"▌":         true,
		"▌\n▌":      true,
		"│▌ \n│▌ ":  true,
		"▌ a title": false,
	} {
		for _, action := range m.selectionActions(text)[:3] {
			if action.entry.Disabled != disabled {
				t.Errorf("selection %q: %q is off = %v, want %v", text, action.entry.Label, action.entry.Disabled, disabled)
			}
		}
	}
}

// The menu offers Ask first, then the search, then the quote, and closes last;
// each entry stands behind its icon from the glyph set.
func TestTheSelectionMenuOrdersItsEntriesWithIcons(t *testing.T) {
	m, _ := newMouseShellOn(t)
	var got []string
	for _, action := range m.selectionActions("some text") {
		got = append(got, action.entry.Icon+" "+strings.SplitN(action.entry.Label, " ", 2)[0])
	}
	want := []string{
		styles.Glyphs.MenuAsk + " Ask", styles.Glyphs.MenuSearch + " Search",
		styles.Glyphs.MenuQuote + " Quote", styles.Glyphs.MenuClose + " Close",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %q, want %q", got, want)
	}
}

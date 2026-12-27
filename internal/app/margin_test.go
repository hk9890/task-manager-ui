package app

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/mode"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/toaster"
)

// marginSurfaces is every screen the app draws, each reached from the mouse
// shell the way an operator reaches it.
var marginSurfaces = map[string]func(*testing.T, Model) Model{
	"board":        func(_ *testing.T, m Model) Model { return m },
	"docs":         func(t *testing.T, m Model) Model { return pressKey(t, m, "tab") },
	"store search": func(t *testing.T, m Model) Model { return pressKey(t, m, "alt+f") },
	"detail":       func(t *testing.T, m Model) Model { return pressKey(t, m, "enter") },
	"store picker": func(t *testing.T, m Model) Model { return pressKey(t, m, "alt+s") },
	"config":       func(t *testing.T, m Model) Model { return pressKey(t, m, "alt+c") },
	"issue editor": func(t *testing.T, m Model) Model { return pressKey(t, m, "alt+u") },
	"help":         func(t *testing.T, m Model) Model { return pressKey(t, m, "alt+h") },
	"startup error": func(_ *testing.T, m Model) Model {
		m.fatalErrTitle = "No task-manager store here"
		m.fatalErrBody = strings.Repeat("No task-manager store resolved for this directory. ", 8)
		return m
	},
	"toast": func(_ *testing.T, m Model) Model {
		m.showToast(strings.Repeat("a toast wider than the terminal ", 8), toaster.StyleInfo)
		return m
	},
	// Opened without its Init: a drain would follow the cursor blink of the
	// input for good.
	"modal": func(_ *testing.T, m Model) Model {
		m.openStoreForm(core.LocalStore, "/work/project")
		return m
	},
}

// fullScreenSurfaces are the ones that draw on the first and the last row of
// the screen: the rest centre a box or stand over one of these.
var fullScreenSurfaces = []string{"board", "docs", "store search", "detail", "store picker", "config", "issue editor"}

// terminalRows is a frame as the terminal shows it, without colour: one string
// a row, each padded to the terminal's width.
func terminalRows(t *testing.T, name, view string, width, height int) []string {
	t.Helper()

	rows := strings.Split(testui.Plain(view), "\n")
	if len(rows) != height {
		t.Fatalf("%s: the frame is %d rows in a terminal of %d:\n%s", name, len(rows), height, view)
	}
	for idx, row := range rows {
		if got := lipgloss.Width(row); got > width {
			t.Fatalf("%s: row %d is %d cells wide in a terminal of %d:\n%s", name, idx, got, width, row)
		}
		rows[idx] = row + strings.Repeat(" ", width-lipgloss.Width(row))
	}
	return rows
}

func blank(cells string) bool {
	return strings.TrimSpace(cells) == ""
}

// assertSideMargin holds the first two and the last two columns of every row
// blank.
func assertSideMargin(t *testing.T, name string, rows []string, width int) {
	t.Helper()

	for idx, row := range rows {
		if left, right := ansi.Cut(row, 0, 2), ansi.Cut(row, width-2, width); !blank(left) || !blank(right) {
			t.Errorf("%s: row %d draws %q and %q in the side margin:\n%s", name, idx, left, right, row)
		}
	}
}

func TestEverySurfaceIsDrawnInsideTheMargin(t *testing.T) {
	const width, height = 120, 30

	for name, reach := range marginSurfaces {
		m := reach(t, send(t, newMouseShell(t), tea.WindowSizeMsg{Width: width, Height: height}))
		rows := terminalRows(t, name, testui.View(m), width, height)

		assertSideMargin(t, name, rows, width)
		if !blank(rows[0]) || !blank(rows[height-1]) {
			t.Errorf("%s: the first row is %q and the last %q, want both blank", name, rows[0], rows[height-1])
		}
		if blank(strings.Join(rows, "")) {
			t.Errorf("%s: the frame is blank", name)
		}
	}

	// A surface that fills the screen starts on the first cell inside the
	// margin and ends on the last row inside it, so the margin is two columns
	// and one row and not more.
	for _, name := range fullScreenSurfaces {
		m := marginSurfaces[name](t, send(t, newMouseShell(t), tea.WindowSizeMsg{Width: width, Height: height}))
		rows := terminalRows(t, name, testui.View(m), width, height)
		if blank(rows[1]) || blank(rows[height-2]) {
			t.Errorf("%s: the first row of the screen is %q and the last %q, want both drawn", name, rows[1], rows[height-2])
		}
	}

	m := send(t, newMouseShell(t), tea.WindowSizeMsg{Width: width, Height: height})
	rows := terminalRows(t, "board", testui.View(m), width, height)
	if rule := strings.TrimRight(rows[2], " "); rule != "   "+strings.Repeat("─", width-5) {
		t.Errorf("the rule under the menu bar does not run from the bar's first label to the margin: %q", rule)
	}
	if !strings.HasPrefix(rows[1], "   stores ") || !strings.HasSuffix(rows[1], "dev  ") {
		t.Errorf("the menu bar does not run from margin to margin: %q", rows[1])
	}
}

// TestTheBoardFitsATerminalNarrowerThanAColumn: below the width of a readable
// column the tab line and the board are cut to the screen, not drawn past it.
func TestTheBoardFitsATerminalNarrowerThanAColumn(t *testing.T) {
	const height = 12

	for width := 1; width <= 30; width++ {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			m := send(t, newMouseShell(t), tea.WindowSizeMsg{Width: width, Height: height})
			terminalRows(t, "board", testui.View(m), width, height)
		})
	}
}

// TestToastAndModalSitInsideTheMargin: both are placed on the screen, so
// neither is centred on the terminal nor reaches into its last row.
func TestToastAndModalSitInsideTheMargin(t *testing.T) {
	const width, height = 120, 30
	base := send(t, newMouseShell(t), tea.WindowSizeMsg{Width: width, Height: height})

	toast := marginSurfaces["toast"](t, base)
	if !strings.Contains(testui.View(toast), "a toast wider than the terminal") {
		t.Fatalf("fixture: no toast on screen:\n%s", testui.View(toast))
	}
	modal := marginSurfaces["modal"](t, base)
	if !modal.showActionModal {
		t.Fatal("fixture: the dialog did not open")
	}

	for name, m := range map[string]Model{"toast": toast, "modal": modal} {
		over := terminalRows(t, name, testui.View(m), width, height)
		under := terminalRows(t, name, testui.View(base), width, height)

		left, right, top, bottom := changedBox(over, under, width)
		if left < 2 || right > width-3 || top < 1 || bottom > height-2 {
			t.Errorf("%s: the box covers columns %d-%d and rows %d-%d, outside the screen", name, left, right, top, bottom)
		}
		// Centred on the screen is centred on the terminal: the margin is the
		// same on both sides.
		if spare := (left - 2) - (width - 3 - right); spare < -1 || spare > 1 {
			t.Errorf("%s: the box covers columns %d-%d, not centred between the margins", name, left, right)
		}
	}
}

// changedBox is the box an overlay drew: the cells of over that differ from
// under and are not blank. The blank cells an overlay leaves around its frame
// are not the box.
func changedBox(over, under []string, width int) (left, right, top, bottom int) {
	left, right, top, bottom = width, -1, len(over), -1
	for y := range over {
		for x := 0; x < width; x++ {
			cell := ansi.Cut(over[y], x, x+1)
			if cell != ansi.Cut(under[y], x, x+1) && testui.Plain(cell) != " " {
				left, right, top, bottom = min(left, x), max(right, x), min(top, y), max(bottom, y)
			}
		}
	}
	return left, right, top, bottom
}

// TestAResizeKeepsAnOpenDialogCentredInsideTheMargin: the shell sizes the
// dialog to the screen, and the dialog reads no terminal size by itself.
func TestAResizeKeepsAnOpenDialogCentredInsideTheMargin(t *testing.T) {
	const width, height = 140, 40
	opened := marginSurfaces["modal"](t, send(t, newMouseShell(t), tea.WindowSizeMsg{Width: 120, Height: 30}))
	if !opened.showActionModal {
		t.Fatal("fixture: the dialog did not open")
	}

	resized := send(t, opened, tea.WindowSizeMsg{Width: width, Height: height})
	under := resized
	under.showActionModal = false

	left, right, top, bottom := changedBox(
		terminalRows(t, "dialog", testui.View(resized), width, height),
		terminalRows(t, "board", testui.View(under), width, height),
		width,
	)
	if left < 2 || right > width-3 || top < 1 || bottom > height-2 {
		t.Fatalf("the box covers columns %d-%d and rows %d-%d, outside the screen", left, right, top, bottom)
	}
	if spare := (left - 2) - (width - 3 - right); spare < -1 || spare > 1 {
		t.Errorf("the box covers columns %d-%d, not centred between the margins", left, right)
	}
	if spare := (top - 1) - (height - 2 - bottom); spare < -1 || spare > 1 {
		t.Errorf("the box covers rows %d-%d, not centred between the margins", top, bottom)
	}
}

func TestATerminalUnderAHundredColumnsKeepsTheRowMarginAlone(t *testing.T) {
	const width, height = 99, 30

	for _, name := range fullScreenSurfaces {
		m := marginSurfaces[name](t, send(t, newMouseShell(t), tea.WindowSizeMsg{Width: width, Height: height}))
		rows := terminalRows(t, name, testui.View(m), width, height)
		if !blank(rows[0]) || !blank(rows[height-1]) || blank(rows[1]) || blank(rows[height-2]) {
			t.Errorf("%s: the screen is not drawn on rows 1 to %d alone", name, height-2)
		}
	}

	m := send(t, newMouseShell(t), tea.WindowSizeMsg{Width: width, Height: height})
	rows := terminalRows(t, "board", testui.View(m), width, height)
	if !strings.HasPrefix(rows[1+headerMenuRow], " stores ") {
		t.Errorf("the menu bar does not start on the terminal's first cell: %q", rows[1+headerMenuRow])
	}
	if rule := rows[2]; rule != " "+strings.Repeat("─", width-1) {
		t.Errorf("the rule does not run from the bar's first label to the terminal's edge: %q", rule)
	}

	// A click lands where it is drawn there too.
	x, y := testui.FindCell(t, testui.View(m), " Docs ")
	if m = send(t, m, testui.Click(x, y, tea.MouseLeft)); y != 1+headerTabsRow || m.active != mode.Docs {
		t.Errorf("a click on the Docs tab, drawn on row %d, left the shell on %q", y, m.active)
	}
}

func TestATerminalUnderTwentyFourRowsKeepsTheSideMarginAlone(t *testing.T) {
	const width, height = 120, 23

	for _, name := range fullScreenSurfaces {
		m := marginSurfaces[name](t, send(t, newMouseShell(t), tea.WindowSizeMsg{Width: width, Height: height}))
		rows := terminalRows(t, name, testui.View(m), width, height)

		assertSideMargin(t, name, rows, width)
		if blank(rows[0]) || blank(rows[height-1]) {
			t.Errorf("%s: the first row is %q and the last %q, want both drawn", name, rows[0], rows[height-1])
		}
	}

	m := send(t, newMouseShell(t), tea.WindowSizeMsg{Width: width, Height: height})
	x, y := testui.FindCell(t, testui.View(m), " Agents ")
	if m = send(t, m, testui.Click(x, y, tea.MouseLeft)); y != headerTabsRow || x != 2+headerTabsEnd()-len(" Agents ") || m.active != mode.Agents {
		t.Errorf("a click on the Agents tab, drawn at column %d of row %d, left the shell on %q", x, y, m.active)
	}
}

// TestTheMouseLandsOnWhatIsDrawnInsideTheMargin finds each thing in the frame
// the terminal shows and sends the event to that cell: the shell must take the
// margin off before it asks what is drawn there.
func TestTheMouseLandsOnWhatIsDrawnInsideTheMargin(t *testing.T) {
	base := newMouseShell(t)
	view := testui.View(base)

	tabX, tabY := testui.FindCell(t, view, " Agents ")
	if tabY != 1+headerTabsRow || tabX != 2+headerTabsEnd()-len(" Agents ") {
		t.Fatalf("fixture: the Agents tab is drawn at column %d of row %d, not inside a margin", tabX, tabY)
	}
	// Both padding cells of the tab, and the cell on either side of it.
	for _, x := range []int{tabX, tabX + len(" Agents ") - 1} {
		if m := send(t, base, testui.Move(x, tabY)); m.hoverTab != mode.Agents {
			t.Errorf("the pointer on column %d of the Agents tab lights %q", x, m.hoverTab)
		}
		if m := send(t, base, testui.Click(x, tabY, tea.MouseLeft)); m.active != mode.Agents {
			t.Errorf("a click on column %d of the Agents tab left the shell on %q", x, m.active)
		}
	}
	for _, cell := range [][2]int{{tabX - 1, tabY}, {tabX + len(" Agents "), tabY}, {tabX, tabY - 1}, {tabX, tabY + 1}} {
		if m := send(t, base, testui.Click(cell[0], cell[1], tea.MouseLeft)); m.active != mode.Board || m.hoverTab != "" {
			t.Errorf("a click beside the Agents tab, on column %d of row %d, reached it (surface %q, hover %q)", cell[0], cell[1], m.active, m.hoverTab)
		}
	}

	helpX, barY := testui.FindCell(t, view, "help alt+h")
	if barY != 1+headerMenuRow {
		t.Fatalf("fixture: the menu bar is drawn on row %d, not under a blank row", barY)
	}
	// The button is a space wider than its words on each side.
	for _, x := range []int{helpX - 1, helpX, helpX + len("help alt+h")} {
		if m := send(t, base, testui.Move(x, barY)); litButton(m) != "help" {
			t.Errorf("the pointer on column %d of the help button lights %q", x, litButton(m))
		}
		if m := send(t, base, testui.Click(x, barY, tea.MouseLeft)); !m.showHelp {
			t.Errorf("a click on column %d of the help button did not open help", x)
		}
	}
	for _, cell := range [][2]int{{helpX - 2, barY}, {helpX + len("help alt+h") + 1, barY}, {helpX, barY - 1}, {helpX, barY + 1}} {
		if m := send(t, base, testui.Click(cell[0], cell[1], tea.MouseLeft)); m.showHelp || litButton(m) != "" {
			t.Errorf("a click beside the help button, on column %d of row %d, reached it", cell[0], cell[1])
		}
	}
	// The first button's leading space is the first cell of the screen.
	if m := send(t, base, testui.Click(2, barY, tea.MouseLeft)); m.active != mode.StorePicker {
		t.Errorf("a click on the first cell inside the margin left the shell on %q, want the store picker", m.active)
	}

	rowX, rowY := testui.FindCell(t, view, "progress-second")
	hovered := send(t, base, testui.Move(rowX, rowY))
	if testui.RowBand(t, testui.View(hovered), "progress-second") == "" || testui.RowBand(t, testui.View(hovered), "progress-first") != "" {
		t.Error("the pointer on a row does not light that row and it alone")
	}
	if m := send(t, base, testui.Click(rowX, rowY, tea.MouseLeft)); firstSelectionID(m, mode.Board) != "tm-2" {
		t.Errorf("a click on the row of tm-2 selected %q", firstSelectionID(m, mode.Board))
	}
	if m := send(t, base, testui.Wheel(rowX, rowY, tea.MouseWheelDown)); firstSelectionID(m, mode.Board) != "tm-2" {
		t.Errorf("a wheel notch over the column of tm-4 and tm-2 selected %q, want tm-2", firstSelectionID(m, mode.Board))
	}
}

// TestTheMarginTakesNoMouseEvent: nothing is drawn there, so nothing is under
// the pointer, and a surface that had it lets it go.
func TestTheMarginTakesNoMouseEvent(t *testing.T) {
	base := newMouseShell(t)
	// The board and the picker are each one model under every copy of the
	// shell, so a frame to compare with is kept as a string.
	rest := testui.View(base)
	rowX, rowY := testui.FindCell(t, rest, "progress-second")
	_, barY := testui.FindCell(t, rest, "help alt+h")

	margin := map[string][2]int{
		"left of a row":       {1, rowY},
		"right of a row":      {158, rowY},
		"left of the bar":     {1, barY},
		"right of the bar":    {159, barY},
		"above the bar":       {rowX, 0},
		"under the legend":    {rowX, 29},
		"the top left corner": {0, 0},
	}
	for name, cell := range margin {
		lit := send(t, base, testui.Move(rowX, rowY))
		if testui.View(lit) == rest {
			t.Fatalf("fixture: the pointer on a row lights nothing")
		}
		if left := send(t, lit, testui.Move(cell[0], cell[1])); testui.View(left) != rest {
			t.Errorf("%s: the row stayed lit after the pointer moved into the margin", name)
		}
		for _, event := range []tea.MouseMsg{testui.Click(cell[0], cell[1], tea.MouseLeft), testui.Click(cell[0], cell[1], tea.MouseLeft), testui.Wheel(cell[0], cell[1], tea.MouseWheelDown)} {
			m := send(t, base, event)
			if m.active != mode.Board || firstSelectionID(m, mode.Board) != "tm-1" || litButton(m) != "" || m.hoverTab != "" {
				t.Errorf("%s: an event in the margin reached the shell (surface %q, selection %q, hover %q/%q)",
					name, m.active, firstSelectionID(m, mode.Board), m.hoverTab, litButton(m))
			}
		}
	}

	// Detail and the picker are inside the margin as well.
	for name, key := range map[string]string{"detail": "enter", "the picker": "alt+s"} {
		under := pressKey(t, base, key)
		before := testui.View(under)
		for where, cell := range margin {
			if m := send(t, send(t, under, testui.Click(cell[0], cell[1], tea.MouseLeft)), testui.Click(cell[0], cell[1], tea.MouseLeft)); testui.View(m) != before {
				t.Errorf("%s: a click %s, in the margin, changed the screen", name, where)
			}
		}
	}
}

// TestTheWheelInTheMarginMovesNothing: the picker moves its selection and help
// scrolls on a wheel notch wherever the pointer is on them. Neither asks a hit
// test, so the shell keeps the margin from them.
func TestTheWheelInTheMarginMovesNothing(t *testing.T) {
	surfaces := map[string]func() Model{
		"the store picker": func() Model {
			return press(t, send(t, newTwoStores(t).m, tea.WindowSizeMsg{Width: 160, Height: 30}), "alt+s")
		},
		"help": func() Model { return newHelpShell(t, config.Default(), 30) },
	}

	for name, open := range surfaces {
		m := open()
		if m.marginLeft != screenMarginCols || m.marginTop != screenMarginRows {
			t.Fatalf("fixture: %s is drawn without the whole margin", name)
		}
		// The picker is one model under every copy of the shell, so the frame
		// at rest is kept as a string.
		rest := testui.View(m)

		right, bottom := m.width+2*screenMarginCols-1, m.height+2*screenMarginRows-1
		for where, cell := range map[string][2]int{
			"left of the screen":  {1, 5},
			"right of the screen": {right, 5},
			"above the screen":    {10, 0},
			"under the screen":    {10, bottom},
		} {
			if got := send(t, m, testui.Wheel(cell[0], cell[1], tea.MouseWheelDown)); testui.View(got) != rest {
				t.Errorf("%s: a wheel notch %s, in the margin, changed the screen", name, where)
			}
		}

		inside := send(t, m, testui.Wheel(10, 5, tea.MouseWheelDown))
		if testui.Plain(testui.View(inside)) == testui.Plain(rest) {
			t.Fatalf("fixture: a wheel notch on %s moved nothing", name)
		}
	}
}

// TestDragCopiesTheTextUnderTheBoxInsideTheMargin drags over one title as the
// terminal shows it: the box is drawn on those cells and the copy is that text.
func TestDragCopiesTheTextUnderTheBoxInsideTheMargin(t *testing.T) {
	const title = "progress-second"
	m, copied := newSelectingShell(t)

	// Select the row with the keys first, so the press of the drag, which is a
	// click on it, moves nothing.
	m = send(t, send(t, m, testui.Press("right")), testui.Press("down"))
	if got := firstSelectionID(m, mode.Board); got != "tm-2" {
		t.Fatalf("fixture: the keys selected %q, want tm-2", got)
	}
	x, y := testui.FindCell(t, testui.View(m), title)
	m = send(t, m, testui.Click(x, y, tea.MouseLeft))
	frozen := testui.View(m)
	if againX, againY := testui.FindCell(t, frozen, title); againX != x || againY != y {
		t.Fatalf("fixture: the press moved the row from %d,%d to %d,%d", x, y, againX, againY)
	}

	m = send(t, m, testui.Drag(x+len(title)-1, y))
	line := strings.Split(testui.View(m), "\n")[y]
	before, box, found := strings.Cut(line, "\x1b[0;7m")
	if !found || lipgloss.Width(before) != x || !strings.HasPrefix(box, title+"\x1b[0m") {
		t.Fatalf("the box is not drawn over the title at column %d:\n%q", x, line)
	}
	if got, want := testui.Plain(testui.View(m)), testui.Plain(frozen); got != want {
		t.Fatalf("drawing the box moved text on the screen:\n%s", got)
	}

	send(t, m, testui.Release(x+len(title)-1, y))
	if len(*copied) != 1 || (*copied)[0] != title {
		t.Fatalf("copied %q, want %q", *copied, title)
	}

	// A drag that runs on into the margin stops at the edge of the screen:
	// the margin stays blank and the copy is the line to its end.
	// On a shell of its own: a second press on the cell would open the row.
	m, copied = newSelectingShell(t)
	m = send(t, send(t, m, testui.Press("right")), testui.Press("down"))
	m = send(t, m, testui.Click(x, y, tea.MouseLeft))
	m = send(t, m, testui.Drag(159, 29))
	rows := terminalRows(t, "drag into the margin", testui.View(m), 160, 30)
	assertSideMargin(t, "drag into the margin", rows, 160)
	boxed := 0
	for _, line := range strings.Split(testui.View(m), "\n") {
		before, box, found := strings.Cut(line, "\x1b[0;7m")
		if !found {
			continue
		}
		boxed++
		box, _, _ = strings.Cut(box, "\x1b[0m")
		if end := lipgloss.Width(before) + lipgloss.Width(box); end != 158 {
			t.Fatalf("the box ends at column %d, want the screen's edge at 158:\n%q", end, line)
		}
	}
	if boxed != 29-y {
		t.Fatalf("the box covers %d rows, want the %d from the title's row to the last row of the screen", boxed, 29-y)
	}
	send(t, m, testui.Release(159, 29))
	if len(*copied) != 1 || !strings.HasPrefix((*copied)[0], title) {
		t.Fatalf("copied %q, want the text from the title to the corner of the screen", *copied)
	}
	wantLines := 29 - y
	if got := strings.Count((*copied)[0], "\n") + 1; got != wantLines {
		t.Errorf("the copy is %d lines, want the %d from the title's row to the last row of the screen", got, wantLines)
	}

	// And one that begins in the margin begins at the screen's first cell.
	m, copied = newSelectingShell(t)
	storeX, barY := testui.FindCell(t, testui.View(m), "stores alt+s")
	m = send(t, m, testui.Click(0, 0, tea.MouseLeft))
	m = send(t, m, testui.Drag(storeX+len("stores alt+s")-1, barY))
	send(t, m, testui.Release(storeX+len("stores alt+s")-1, barY))
	if len(*copied) != 1 || (*copied)[0] != " stores alt+s" {
		t.Fatalf("copied %q, want the bar from its first cell to the end of the store button", *copied)
	}
}

// TestTheMarginFillsOneCellAtATime: above marginMinWidth the margin takes the
// new columns, the left one first, and above marginMinHeight the new rows, the
// top one first, until it is whole. The screen keeps its size meanwhile.
func TestTheMarginFillsOneCellAtATime(t *testing.T) {
	for _, tc := range []struct {
		width, height             int
		left, top, bottom         int
		screenWidth, screenHeight int
	}{
		{99, 30, 0, 1, 1, 99, 28},
		{100, 30, 0, 1, 1, 100, 28},
		{99, 24, 0, 0, 0, 99, 24},
		{101, 30, 1, 1, 1, 100, 28},
		{102, 30, 1, 1, 1, 100, 28},
		{103, 30, 2, 1, 1, 100, 28},
		{104, 30, 2, 1, 1, 100, 28},
		{105, 30, 2, 1, 1, 101, 28},
		{120, 23, 2, 0, 0, 116, 23},
		{120, 24, 2, 0, 0, 116, 24},
		{120, 25, 2, 1, 0, 116, 24},
		{120, 26, 2, 1, 1, 116, 24},
		{120, 27, 2, 1, 1, 116, 25},
	} {
		m := send(t, newMouseShell(t), tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
		if m.marginLeft != tc.left || m.marginTop != tc.top || m.marginBottom != tc.bottom || m.width != tc.screenWidth || m.height != tc.screenHeight {
			t.Errorf("%dx%d: margin left %d, top %d, bottom %d around a screen of %dx%d; want %d, %d, %d around %dx%d",
				tc.width, tc.height, m.marginLeft, m.marginTop, m.marginBottom, m.width, m.height,
				tc.left, tc.top, tc.bottom, tc.screenWidth, tc.screenHeight)
		}

		// The frame is the terminal's size, and the board starts and ends on
		// the cells the margin leaves.
		rows := terminalRows(t, "board", testui.View(m), tc.width, tc.height)
		first, last := rows[tc.top], rows[tc.height-1-tc.bottom]
		if blank(first) || blank(last) || !blank(strings.Join(rows[:tc.top], "")) || !blank(strings.Join(rows[tc.height-tc.bottom:], "")) {
			t.Errorf("%dx%d: the screen is not drawn on rows %d to %d alone", tc.width, tc.height, tc.top, tc.height-1-tc.bottom)
		}
		if !strings.HasPrefix(first, strings.Repeat(" ", tc.left)+" stores ") {
			t.Errorf("%dx%d: the menu bar does not start on column %d: %q", tc.width, tc.height, tc.left, first)
		}
		if end := lipgloss.Width(strings.TrimRight(rows[tc.top+1], " ")); end != tc.left+tc.screenWidth {
			t.Errorf("%dx%d: the rule under the bar ends at column %d, want the screen's edge at %d", tc.width, tc.height, end, tc.left+tc.screenWidth)
		}

		// A click lands on what is drawn, whatever part of the margin is there.
		x, y := testui.FindCell(t, testui.View(m), " Docs ")
		if m = send(t, m, testui.Click(x, y, tea.MouseLeft)); m.active != mode.Docs {
			t.Errorf("%dx%d: a click on the Docs tab, drawn at column %d of row %d, left the shell on %q", tc.width, tc.height, x, y, m.active)
		}
	}
}

// TestTheScreenNeverShrinksWhenTheTerminalGrows: a wider terminal never draws
// a narrower screen and a taller one never a shorter screen, so nothing drops
// off the menu bar when the window grows. The frame fits the terminal at every
// width and at every height; to draw it at every pair of them takes seconds.
func TestTheScreenNeverShrinksWhenTheTerminalGrows(t *testing.T) {
	m := newMouseShell(t)
	screen := func(width, height int) (int, int) {
		sized := m
		sized.setTerminalSize(tea.WindowSizeMsg{Width: width, Height: height})
		return sized.width, sized.height
	}

	for width := 60; width <= 140; width++ {
		for height := 10; height <= 50; height++ {
			gotColumns, gotRows := screen(width, height)
			// Each direction is held against both: a column more must not
			// cost a row either.
			if columns, rows := screen(width-1, height); gotColumns < columns || gotRows < rows {
				t.Errorf("%dx%d: the screen is %dx%d, and %dx%d on a terminal a column narrower", width, height, gotColumns, gotRows, columns, rows)
			}
			if columns, rows := screen(width, height-1); gotColumns < columns || gotRows < rows {
				t.Errorf("%dx%d: the screen is %dx%d, and %dx%d on a terminal a row shorter", width, height, gotColumns, gotRows, columns, rows)
			}
		}
	}

	draw := func(width, height int) {
		m = send(t, m, tea.WindowSizeMsg{Width: width, Height: height})
		terminalRows(t, "board", testui.View(m), width, height)
	}
	for width := 60; width <= 140; width++ {
		draw(width, 10+(width-60)%41)
	}
	// Where the margin begins and where it is whole.
	for _, width := range []int{100, 101, 104} {
		for _, height := range []int{24, 25, 26} {
			draw(width, height)
		}
	}
}

package selectmenu

import (
	"image/color"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

func sampleState(width int) State {
	return State{
		Title:   "Sent 12 characters to the clipboard",
		Hint:    "shift+drag if not copied",
		Width:   width,
		Entries: []Entry{{Label: "Quote"}, {Label: "Search", Disabled: true}, {Label: "Close", Key: "esc"}},
		Hover:   -1,
	}
}

func TestPlaceKeepsTheMenuOnTheScreen(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name         string
		fromX, fromY int
		x, y         int
		wantX, wantY int
	}{
		{name: "a drag down and right: below and right", x: 10, y: 5, wantX: 12, wantY: 7},
		{name: "right edge puts it left of the cell", x: 75, y: 5, wantX: 54, wantY: 7},
		{name: "bottom edge puts it above the cell", x: 10, y: 22, wantX: 12, wantY: 13},
		{name: "a corner does both", x: 79, y: 23, wantX: 58, wantY: 14},
		{name: "a drag up and left: above and left, clear of the box", fromX: 40, fromY: 20, x: 30, y: 15, wantX: 9, wantY: 6},
		{name: "up and left with no room there: below and right", fromX: 10, fromY: 10, x: 2, y: 3, wantX: 4, wantY: 5},
	}
	for _, tc := range cases {
		left, top := Place(tc.fromX, tc.fromY, tc.x, tc.y, 20, 8, 80, 24)
		if left != tc.wantX || top != tc.wantY {
			t.Errorf("%s: placed at %d,%d, want %d,%d", tc.name, left, top, tc.wantX, tc.wantY)
		}
	}
	if left, top := Place(0, 0, 5, 5, 20, 8, 10, 4); left != 0 || top != 0 {
		t.Errorf("a screen smaller than the menu placed it at %d,%d, want 0,0", left, top)
	}
}

func TestHitTestReportsTheEntryRenderDrewThere(t *testing.T) {
	t.Parallel()

	state := sampleState(80)
	view := Render(state)
	for i, label := range []string{"Quote", "Search", "Close"} {
		x, y := testui.FindCell(t, view, label)
		if entry, inside := HitTest(state, x, y); !inside || entry != i {
			t.Errorf("%s drawn at %d,%d: HitTest reports entry %d, inside %v", label, x, y, entry, inside)
		}
	}
	width, height := Size(state)
	x, y := testui.FindCell(t, view, "Sent")
	if y != 0 {
		t.Errorf("the title is on line %d, want the top border", y)
	}
	if entry, inside := HitTest(state, x, y); !inside || entry != -1 {
		t.Errorf("the title is entry %d, inside %v: want no entry, on the menu", entry, inside)
	}
	if _, y := testui.FindCell(t, view, "shift+drag"); y != height-1 {
		t.Errorf("the hint is on line %d, want the bottom border, %d", y, height-1)
	}
	if _, inside := HitTest(state, width, height-1); inside {
		t.Error("the cell right of the menu is on it")
	}
}

// TestRenderIsCutToTheScreen: a screen narrower than the menu's text gets a
// menu no wider than itself, every line of it.
func TestRenderIsCutToTheScreen(t *testing.T) {
	t.Parallel()

	state := sampleState(24)
	width, _ := Size(state)
	if width != 24 {
		t.Fatalf("Size reports %d columns on a 24-column screen", width)
	}
	for i, line := range strings.Split(Render(state), "\n") {
		if got := lipgloss.Width(line); got != width {
			t.Errorf("line %d is %d wide, want %d: %q", i, got, width, line)
		}
	}
}

// TestRenderCutsTheHintOnANarrowScreen: a screen too narrow for the hint
// keeps its start in the bottom border, cut with "…", and one dash on each
// side of it.
func TestRenderCutsTheHintOnANarrowScreen(t *testing.T) {
	t.Parallel()

	lines := strings.Split(testui.Downsample(Render(sampleState(20))), "\n")
	bottom := lines[len(lines)-1]
	if want := "╰─ shift+drag if… ─╯"; bottom != want {
		t.Errorf("bottom border = %q, want %q", bottom, want)
	}
}

// background is the escape sequence Lip Gloss starts a band of a colour role
// with.
func background(role color.Color) string {
	on, _, _ := strings.Cut(lipgloss.NewStyle().Background(role).Render("x"), "x")
	return on
}

// TestRenderBandsTheCursorAndTheHoverAndMutesADisabledEntry: the cursor
// entry has the selection band, the hovered one the quieter hover band, and a
// disabled entry is drawn muted and lit by neither. Not parallel: the colour
// profile is process-wide.
func TestRenderBandsTheCursorAndTheHoverAndMutesADisabledEntry(t *testing.T) {
	testui.ForceTrueColor(t)

	selected, hover := background(styles.RowSelectedBgColor), background(styles.RowHoverBgColor)
	state := sampleState(80)
	line := func(text string) string {
		view := Render(state)
		_, y := testui.FindCell(t, view, text)
		return strings.Split(view, "\n")[y]
	}

	state.Cursor, state.Hover = 0, 2
	if quote := line("Quote"); !strings.Contains(quote, selected) {
		t.Errorf("the cursor entry has no selection band: %q", quote)
	}
	if closeLine := line("Close"); !strings.Contains(closeLine, hover) || strings.Contains(closeLine, selected) {
		t.Errorf("the hovered entry has no hover band, or the selection's: %q", closeLine)
	}

	state.Hover = 1
	search := line("Search")
	if !strings.Contains(search, lipgloss.NewStyle().Foreground(styles.TextMutedColor).Render("Search")) {
		t.Errorf("the disabled entry is not muted: %q", search)
	}
	if strings.Contains(search, hover) || strings.Contains(search, selected) {
		t.Errorf("the pointer lit a disabled entry: %q", search)
	}
}

// A heading is a list divider: its text stands after the gutter, in the
// column of the entries, a rule follows it, and it takes no cursor.
func TestAHeadingIsAListDividerAndTakesNoCursor(t *testing.T) {
	t.Parallel()

	state := State{
		Title:   "Agents on tm-1",
		Width:   80,
		Entries: []Entry{{Label: "Start new", Heading: true}, {Label: "implement"}, {Label: "Close", Key: "esc"}},
		Cursor:  0,
		Hover:   -1,
	}
	if state.Entries[0].On() {
		t.Error("a heading is on")
	}
	view := Render(state)
	headingX, headingY := testui.FindCell(t, view, "Start new")
	entryX, _ := testui.FindCell(t, view, "implement")
	if headingX != 1+gutterCells || entryX != 1+gutterCells {
		t.Errorf("the heading starts in column %d and the entry in %d, want both in %d", headingX, entryX, 1+gutterCells)
	}
	if heading := testui.Downsample(strings.Split(view, "\n")[headingY]); !strings.Contains(heading, "Start new ─") {
		t.Errorf("the heading has no rule: %q", heading)
	}
	if plain := testui.Downsample(view); strings.Contains(plain, styles.Glyphs.Cursor) {
		t.Errorf("a heading under the cursor draws the cursor:\n%s", plain)
	}
}

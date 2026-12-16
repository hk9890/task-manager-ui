// Package selectmenu draws the menu a finished drag selection opens beside
// the release cell: what the release sent to the clipboard, and what else can
// be done with the selected text.
package selectmenu

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// Entry is one line of the menu: its icon, when it has one, then its label.
// A disabled entry is drawn muted and takes no cursor and no click. A heading
// names the entries below it: it is a list divider, and takes no cursor and no
// click either.
type Entry struct {
	Icon     string
	Label    string
	Key      string
	Disabled bool
	Heading  bool
}

// text is what the entry draws before its key: the icon and a space, then
// the label.
func (e Entry) text() string {
	if e.Icon == "" {
		return e.Label
	}
	return e.Icon + " " + e.Label
}

// On reports whether the entry takes the cursor and a click.
func (e Entry) On() bool {
	return !e.Disabled && !e.Heading
}

// State is what Render and HitTest both read. Width is the screen's: the menu
// is cut to it. Cursor and Hover are entry indexes; Hover is -1 when the
// pointer is on no entry.
type State struct {
	Title   string
	Hint    string
	Width   int
	Entries []Entry
	Cursor  int
	Hover   int
}

// headerRows is the top border, which holds the title: the first entry is
// drawn on the row after it. The hint is in the bottom border.
const headerRows = 1

// gutterCells is the selection gutter in front of an entry.
const gutterCells = 2

// innerWidth is the width between the side borders: what the text asks for,
// and no more than the screen leaves. The title and the hint stand in a
// border, with a dash and a space on each side of them.
func innerWidth(s State) int {
	width := max(lipgloss.Width(s.Title), lipgloss.Width(s.Hint)) + 4
	for _, entry := range s.Entries {
		if entry.Heading {
			width = max(width, gutterCells+lipgloss.Width(entry.Label)+3)
			continue
		}
		width = max(width, gutterCells+lipgloss.Width(entry.text())+2+lipgloss.Width(entry.Key)+1)
	}
	return min(width, max(s.Width-2, 0))
}

// Size is the width and the height Render draws, borders included.
func Size(s State) (width, height int) {
	return innerWidth(s) + 2, headerRows + len(s.Entries) + 1
}

// Render draws the menu in the overlay frame: the title in its top border,
// the hint in its bottom border.
func Render(s State) string {
	inner := innerWidth(s)
	lines := make([]string, 0, len(s.Entries))
	for i, entry := range s.Entries {
		if entry.Heading {
			lines = append(lines, renderHeading(entry, inner))
			continue
		}
		lines = append(lines, renderEntry(entry, inner, i == s.Cursor && entry.On(), i == s.Hover && entry.On()))
	}
	return styles.OverlayFrame(styles.OverlayFrameConfig{Title: s.Title, Note: s.Hint, Content: lines, Width: inner + 2})
}

func renderHeading(entry Entry, width int) string {
	return textutil.PadToWidth(styles.ListDivider(width, entry.Label), width)
}

func renderEntry(entry Entry, width int, selected, hovered bool) string {
	_, gutter := styles.SelectionPrefix(selected, true)
	labelStyle := lipgloss.NewStyle().Foreground(styles.TextPrimaryColor)
	if entry.Disabled {
		labelStyle = lipgloss.NewStyle().Foreground(styles.TextMutedColor)
	}
	text := textutil.TruncateString(entry.text(), width-gutterCells-lipgloss.Width(entry.Key)-2)
	label := labelStyle.Render(text)
	key := lipgloss.NewStyle().Foreground(styles.ShellFooterHelpColor).Render(entry.Key)
	gap := width - gutterCells - lipgloss.Width(text) - lipgloss.Width(entry.Key) - 1
	row := textutil.PadToWidth(gutter+label+strings.Repeat(" ", max(gap, 1))+key+" ", width)
	return styles.RowHighlight(row, width, selected, hovered)
}

// HitTest reports the entry drawn at the cell x, y, counted from the menu's
// top left, and whether the cell is on the menu at all. entry is -1 on the
// border.
func HitTest(s State, x, y int) (entry int, inside bool) {
	width, height := Size(s)
	if x < 0 || y < 0 || x >= width || y >= height {
		return -1, false
	}
	row := y - headerRows
	if x == 0 || x == width-1 || row < 0 || row >= len(s.Entries) {
		return -1, true
	}
	return row, true
}

// Place puts a menu of the given size beside the cell x, y where a drag from
// fromX, fromY ended: one cell clear of it, so the blank ring around the menu
// does not cover it; on the side of the cell away from the drag, so the menu
// leaves the box clear; and on the other side where it would leave the
// screen. A screen smaller than the menu gets it at its top left.
func Place(fromX, fromY, x, y, width, height, screenWidth, screenHeight int) (left, top int) {
	left = beside(x, fromX, width, screenWidth)
	top = beside(y, fromY, height, screenHeight)
	return textutil.Clamp(left, 0, max(screenWidth-width, 0)), textutil.Clamp(top, 0, max(screenHeight-height, 0))
}

// beside is where a span of size starts one cell clear of the cell at, along
// one axis: after it when the drag went that way from from, else before it,
// and on the other side where that side has no room.
func beside(at, from, size, screen int) int {
	after, before := at+2, at-size-1
	if at < from {
		after, before = before, after
	}
	if after < 0 || after+size > screen {
		return before
	}
	return after
}

// Package agentwindow draws the agent window: a conversation with one coding
// agent over the screen, the context it gets as chips, the transcript, the
// button row, a shell-like prompt line and the list of the slash commands.
package agentwindow

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/ui/overlay"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// The roles of a transcript line.
const (
	RoleYou   = "you"
	RoleAgent = "agent"
	RoleNote  = "note"
)

// ReadingText stands for what the session file is still read for: the
// conversation, or the Sessions list.
const ReadingText = "reading…"

// Line is one turn of the transcript.
type Line struct {
	Role string
	Text string
}

// Command is one entry of the slash-command list.
type Command struct {
	Name string
	Help string
}

// Button is one button of the button row: its label, the key that does the
// same, and whether the pointer is on it.
type Button struct {
	Label string
	Key   string
	Lit   bool
}

// State is what Render reads. Width and Height are the screen's; the window
// takes what Size gives. Scroll is the transcript rows scrolled up from its
// end. The command list shows while Commands holds entries.
type State struct {
	Width, Height int
	Title         string
	// Loading is true until the conversation is known: the window then draws no
	// status word, and ReadingText as the transcript.
	Loading       bool
	Status        agent.Status
	Chips         []string
	Lines         []Line
	Hint          string
	Scroll        int
	Input         string
	MayChange     bool
	Commands      []Command
	CommandCursor int
	// ListTitle heads the list: "commands" when empty.
	ListTitle string
	Buttons   []Button
}

// note is the bottom border: the keys of the window, the arrows in the
// applied glyph set.
func note() string {
	return "enter send · / intents · tab complete · " + styles.LegendPair("up", "down") +
		" history · alt+e mode · alt+d drop context · esc hide"
}

const (
	maxWidth  = 132
	minHeight = 8
	labelCols = 8
)

// Size is the width and height of the window on a screen of width × height:
// the screen less a ring of one cell, and at most maxWidth wide.
func Size(width, height int) (w, h int) {
	return max(min(width-2, maxWidth), 20), max(height-2, minHeight)
}

// chromeRows is the rows of the window around the transcript: the two
// borders, the context row, two rules, the button row and the prompt line.
const chromeRows = 7

// TranscriptRows is how many rows of the transcript the window shows.
func TranscriptRows(height int) int {
	_, h := Size(0, height)
	return max(h-chromeRows, 1)
}

// HitTest is the index of the button at the cell x, y of the screen of s, or
// -1 off every button. The window stands centred on the screen, as
// Model.withAgentWindow places it.
func HitTest(s State, x, y int) int {
	w, _ := Size(s.Width, s.Height)
	h := TranscriptRows(s.Height) + chromeRows
	left, top := overlay.Origin(overlay.Config{Width: s.Width, Height: s.Height, Position: overlay.Center}, w, h)
	// The button row is the third row from the bottom of the window, and its
	// first button starts after the side border and one blank cell.
	if y != top+h-3 {
		return -1
	}
	for i, c := range buttonCells(s.Buttons, w-2) {
		if x >= left+1+c.x0 && x < left+1+c.x1 {
			return i
		}
	}
	return -1
}

// cells is the columns of the window's content a button covers, from x0 up
// to x1 and not x1 itself.
type cells struct{ x0, x1 int }

// buttonCells is where the button row puts each button that fits whole in
// width, after one blank cell; a button that does not fit is not drawn.
func buttonCells(buttons []Button, width int) []cells {
	var placed []cells
	at := 1
	for _, b := range buttons {
		end := at + lipgloss.Width(button(b))
		if end > width {
			break
		}
		placed = append(placed, cells{at, end})
		at = end + lipgloss.Width(styles.PaneButtonSeparator)
	}
	return placed
}

// Render draws the window in the overlay frame.
func Render(s State) string {
	w, _ := Size(s.Width, s.Height)
	inner := w - 2
	rows := TranscriptRows(s.Height)

	content := []string{contextLine(s, inner), styles.Rule(inner)}
	body := transcript(s, inner)
	end := max(len(body)-s.Scroll, 0)
	start := max(end-rows, 0)
	body = body[start:end]
	for len(body) < rows {
		body = append(body, "")
	}
	if list := commandList(s, inner, rows); len(list) > 0 {
		cut := max(len(body)-len(list), 0)
		body = append(body[:cut], list...)
	}
	content = append(content, body...)
	content = append(content, styles.Rule(inner), buttonRow(s, inner), promptLine(s, inner))
	return styles.OverlayFrame(styles.OverlayFrameConfig{Title: s.Title, Note: note(), Content: content, Width: w})
}

func contextLine(s State, width int) string {
	muted := lipgloss.NewStyle().Foreground(styles.TextMutedColor)
	chip := lipgloss.NewStyle().Foreground(styles.TextSecondaryColor).Background(styles.RowSelectedBgColor)
	status := ""
	if !s.Loading {
		status = styles.AgentStatusStyle(s.Status).Render(statusWord(s.Status))
	}
	line := " " + muted.Render("context ")
	if len(s.Chips) == 0 {
		line += muted.Render("none")
	}
	// The room keeps two cells for the " …" a chip that does not fit leaves.
	room := width - lipgloss.Width(status) - 4
	for _, c := range s.Chips {
		next := chip.Render(" " + c + " ")
		if lipgloss.Width(line)+lipgloss.Width(next)+1 > room {
			line += muted.Render(" …")
			break
		}
		line += next + " "
	}
	gap := width - lipgloss.Width(line) - lipgloss.Width(status) - 1
	return line + strings.Repeat(" ", max(gap, 1)) + status
}

func statusWord(status agent.Status) string {
	if status == "" {
		return "new"
	}
	return agent.StatusWord(status)
}

func transcript(s State, width int) []string {
	muted := lipgloss.NewStyle().Foreground(styles.TextMutedColor)
	if s.Loading {
		return []string{" " + muted.Render(ReadingText)}
	}
	if len(s.Lines) == 0 {
		var out []string
		for _, l := range textutil.WrapAtSpaces(s.Hint, width-2) {
			out = append(out, " "+muted.Render(l))
		}
		return out
	}
	you := lipgloss.NewStyle().Bold(true).Foreground(styles.QueryAccentColor)
	said := lipgloss.NewStyle().Bold(true).Foreground(styles.TextSecondaryColor)
	textWidth := max(width-labelCols-2, 10)
	var out []string
	for i, l := range s.Lines {
		if i > 0 {
			out = append(out, "")
		}
		if l.Role == RoleNote {
			for _, row := range textutil.WrapAtSpaces(l.Text, width-2) {
				out = append(out, " "+muted.Render(row))
			}
			continue
		}
		label := you.Render("you:")
		if l.Role == RoleAgent {
			label = said.Render("agent:")
		}
		for j, row := range textutil.WrapAtSpaces(l.Text, textWidth) {
			head := strings.Repeat(" ", labelCols)
			if j == 0 {
				head = label + strings.Repeat(" ", max(labelCols-lipgloss.Width(label), 1))
			}
			out = append(out, " "+head+row)
		}
	}
	return out
}

// TranscriptLines is how many rows the transcript of s takes, wrapped.
func TranscriptLines(s State) int {
	w, _ := Size(s.Width, s.Height)
	return len(transcript(s, w-2))
}

// commandList is the list's title and as many entries as rows leave, scrolled
// so the cursor's entry is drawn.
func commandList(s State, width, rows int) []string {
	if len(s.Commands) == 0 {
		return nil
	}
	title := s.ListTitle
	if title == "" {
		title = "commands"
	}
	lines := []string{styles.ListDivider(width, title)}
	help := lipgloss.NewStyle().Foreground(styles.TextMutedColor)
	room := max(rows-1, 1)
	first := min(max(s.CommandCursor-room+1, 0), max(len(s.Commands)-room, 0))
	for i, c := range s.Commands {
		if i < first || i >= first+room {
			continue
		}
		selected := i == s.CommandCursor
		_, gutter := styles.SelectionPrefix(selected, true)
		row := gutter + c.Name + strings.Repeat(" ", max(14-lipgloss.Width(c.Name), 1)) + help.Render(c.Help)
		row = textutil.TruncateString(row, width)
		lines = append(lines, styles.RowHighlight(textutil.PadToWidth(row, width), width, selected, false))
	}
	return lines
}

// button draws b as a button in a pane is drawn.
func button(b Button) string {
	return styles.PaneButton(b.Label, b.Key, b.Lit)
}

func buttonRow(s State, width int) string {
	separator := lipgloss.NewStyle().Foreground(styles.ShellFooterHelpColor).Render(styles.PaneButtonSeparator)
	placed := buttonCells(s.Buttons, width)
	parts := make([]string, 0, len(placed))
	for _, b := range s.Buttons[:len(placed)] {
		parts = append(parts, button(b))
	}
	return " " + strings.Join(parts, separator)
}

func promptLine(s State, width int) string {
	accent := lipgloss.NewStyle().Bold(true).Foreground(styles.QueryAccentColor)
	mode := lipgloss.NewStyle().Foreground(styles.TextMutedColor).Render("answers only")
	if s.MayChange {
		mode = lipgloss.NewStyle().Foreground(styles.TextPrimaryColor).Bold(true).Render("may change the issues")
	}
	cursor := lipgloss.NewStyle().Reverse(true).Render(" ")
	room := width - lipgloss.Width(mode) - 6
	input := s.Input
	if lipgloss.Width(input) > room {
		input = textutil.TruncateStringFront(input, room)
	}
	line := " " + accent.Render(styles.Glyphs.Prompt) + " " + input + cursor
	gap := width - lipgloss.Width(line) - lipgloss.Width(mode) - 1
	return line + strings.Repeat(" ", max(gap, 1)) + mode
}

package app

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/ui/overlay"
	"github.com/hk9890/task-manager-ui/internal/ui/selectmenu"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// selectionMenu is the menu a finished drag opens beside the release cell.
// The release has already sent the text to the clipboard; the menu offers
// what else to do with it. It stands over the screen the drag froze, box
// included, and holds every key and mouse event until it closes: each would
// change the screen it stands over.
type selectionMenu struct {
	title    string
	hint     string
	backdrop string
	at       screenCell
	// screenWidth is the width the menu is cut to.
	screenWidth int
	entries     []selectionAction
	cursor      int
	pointer     *screenCell
}

type selectionAction struct {
	entry selectmenu.Entry
	run   func(m *Model) tea.Cmd
}

// openSelectionMenu opens the menu for a selection the release just sent.
func (m *Model) openSelectionMenu(selected textSelection, text string, release screenCell) {
	menu := &selectionMenu{
		title:    fmt.Sprintf("Sent %d characters to the clipboard", sentCount(text)),
		hint:     "shift+drag if not copied",
		backdrop: selected.view(),
		entries:  m.selectionActions(text),
	}
	menu.cursorToFirst()
	menu.screenWidth = m.width
	width, height := selectmenu.Size(menu.state())
	menu.at.x, menu.at.y = selectmenu.Place(selected.from.x, selected.from.y, release.x, release.y, width, height, m.width, m.height)
	m.selMenu = menu
}

// selectionActions are the menu's entries for text. Quoting, asking an agent
// and searching leave the surface on screen, so they are off where that would
// drop work in progress or where there is no store to act on. Asking is off
// too without an agent host. They are off too for a box
// that holds only the screen's chrome: it leaves them no text.
//
// The quote goes to the issue its label names: a refresh under the menu can
// move the selection before the entry is chosen. The ask reads the screen's
// context when it runs.
//
// While the agent window reads, each entry that acts is off: it would act before
// the prompt that waits for the read, and hide or open the window under it.
func (m *Model) selectionActions(text string) []selectionAction {
	canAct := quotableLine(text) != "" && !m.agentWin.Reading() && !m.showHelp && !m.showActionModal && m.storeOpen && m.openScreen() == nil
	quote := "Quote in a comment"
	var issue domain.IssueSummary
	selection := m.currentSelection()
	canQuote := canAct && selection != nil && selection.Issue.ID != ""
	if canQuote {
		issue = selection.Issue
		quote = "Quote in a comment on " + displaytext.OneLine(issue.ID)
	}
	ask := "Ask the agent about it"
	// Ask opens the window, which starts the agent: off where no agent can
	// start, and while the last poll says the host fails.
	canAsk := canAct && m.agentsOff() == "" && m.agentState.PollErr() == nil
	// Ask first, then search, then quote: the way out of the menu is last.
	// Quote and search leave for a surface that takes the keys: the agent
	// window, which takes every key while it is up, hides first.
	return []selectionAction{
		{entry: selectmenu.Entry{Icon: styles.Glyphs.MenuAsk, Label: ask, Disabled: !canAsk}, run: func(m *Model) tea.Cmd {
			return m.openAgentWindow(text)
		}},
		{entry: selectmenu.Entry{Icon: styles.Glyphs.MenuSearch, Label: "Search the store", Disabled: !canAct}, run: func(m *Model) tea.Cmd {
			m.agentWin.Hide()
			return m.searchSelection(text)
		}},
		{entry: selectmenu.Entry{Icon: styles.Glyphs.MenuQuote, Label: quote, Disabled: !canQuote}, run: func(m *Model) tea.Cmd {
			m.agentWin.Hide()
			m.quoteInComment(issue, text)
			return nil
		}},
		m.closeMenuAction("Close"),
	}
}

// issueClosed reports whether issue is closed, as Detail shows it when Detail
// shows that issue: a close made there reaches the browse selection later.
func (m *Model) issueClosed(issue domain.IssueSummary) bool {
	if m.active == mode.Detail && m.detail.Detail.Summary.ID == issue.ID {
		return m.detail.Detail.Summary.Status == domain.StatusClosed
	}
	return issue.Status == domain.StatusClosed
}

// closeMenuAction is the last entry of a menu: it closes the menu and does
// nothing else.
func (m *Model) closeMenuAction(label string) selectionAction {
	return selectionAction{
		entry: selectmenu.Entry{Icon: styles.Glyphs.MenuClose, Label: label, Key: m.keys.DisplayPrimary(config.ShellContext, config.ShellActionEscape)},
		run:   func(*Model) tea.Cmd { return nil },
	}
}

func (s *selectionMenu) state() selectmenu.State {
	state := selectmenu.State{
		Title:  s.title,
		Hint:   s.hint,
		Width:  s.screenWidth,
		Cursor: s.cursor,
		Hover:  -1,
	}
	for _, action := range s.entries {
		state.Entries = append(state.Entries, action.entry)
	}
	if s.pointer != nil {
		if entry, _ := selectmenu.HitTest(state, s.pointer.x-s.at.x, s.pointer.y-s.at.y); entry >= 0 {
			state.Hover = entry
		}
	}
	return state
}

// view draws the menu over under: the frozen screen, with what the shell
// draws live over it.
func (s *selectionMenu) view(width, height int, under string) string {
	menu := selectmenu.Render(s.state())
	return overlay.Place(overlay.Config{Width: width, Height: height, Position: overlay.At, X: s.at.x, Y: s.at.y, Halo: true}, menu, under)
}

// selectionMenuKey works the menu by key: up and down move the cursor over
// the entries that are on, enter runs the one under it, Escape closes the
// menu and quit quits. Every other key is dropped.
func (m Model) selectionMenuKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case m.keys.Match(config.ShellContext, config.ShellActionQuit, msg):
		return m, tea.Quit
	case m.keys.Match(config.ShellContext, config.ShellActionEscape, msg):
		m.selMenu = nil
		return m, nil
	}
	switch {
	case mode.PlainKey(msg, tea.KeyUp):
		m.selMenu.move(-1)
	case mode.PlainKey(msg, tea.KeyDown):
		m.selMenu.move(1)
	case mode.PlainKey(msg, tea.KeyEnter):
		return m.runSelectionAction(m.selMenu.cursor)
	}
	return m, nil
}

// cursorToFirst puts the cursor on the first entry that is on.
func (s *selectionMenu) cursorToFirst() {
	s.cursor = -1
	s.move(1)
}

func (s *selectionMenu) move(step int) {
	for next := s.cursor + step; next >= 0 && next < len(s.entries); next += step {
		if s.entries[next].entry.On() {
			s.cursor = next
			return
		}
	}
}

// selectionMenuMouse lights the entry under the pointer and runs the one a
// left click lands on. A click outside the menu closes it and does nothing
// else, so the row under it is not selected by surprise.
func (m Model) selectionMenuMouse(msg pointer) (tea.Model, tea.Cmd) {
	menu := m.selMenu
	at := screenCell{x: msg.X, y: msg.Y}
	switch {
	case msg.act == pointerMotion:
		menu.pointer = &at
	case msg.act == pointerPress && msg.Button == tea.MouseLeft:
		entry, inside := selectmenu.HitTest(menu.state(), at.x-menu.at.x, at.y-menu.at.y)
		switch {
		case !inside:
			m.selMenu = nil
		case entry >= 0:
			return m.runSelectionAction(entry)
		}
	}
	return m, nil
}

func (m Model) runSelectionAction(entry int) (tea.Model, tea.Cmd) {
	action := m.selMenu.entries[entry]
	if !action.entry.On() {
		return m, nil
	}
	m.selMenu = nil
	// The run is a statement of its own: Go leaves unspecified whether m in
	// the return is read before or after a call that changes it.
	cmd := action.run(&m)
	return m, cmd
}

// quoteInComment opens a new comment on issue with the text in it as a
// Markdown quote, and the cursor on the line after it.
func (m *Model) quoteInComment(issue domain.IssueSummary, text string) {
	m.openCommentOn(issue, core.Quote(strings.Join(quotable(text), "\n")))
}

// quotable is the text of a selection without the screen's chrome around it:
// the border rows and empty lines at the top and the bottom, the columns at
// the start that hold a side border, the selection gutter or a space on every
// line, and the side borders and spaces at the end of each line. A line keeps
// the indent it has over the others, and a tree or a table drawn in the text
// keeps its glyphs. The clipboard gets the box as it is drawn.
func quotable(text string) []string {
	lines := strings.Split(text, "\n")
	for len(lines) > 0 && isBorderRow(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && isBorderRow(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	cells := make([][]rune, len(lines))
	for i, line := range lines {
		cells[i] = []rune(strings.TrimRightFunc(line, isSideBorder))
	}
	left := 0
	for chromeColumn(cells, left) {
		left++
	}
	out := make([]string, len(cells))
	for i, line := range cells {
		out[i] = string(line[min(left, len(line)):])
	}
	return out
}

// quotableLine is quotable on one line, each run of spaces one space.
func quotableLine(text string) string {
	return strings.Join(strings.Fields(strings.Join(quotable(text), " ")), " ")
}

// isBorderRow reports a line of box-drawing glyphs and spaces alone: the top
// or the bottom border of a pane, a rule, or an empty line.
func isBorderRow(line string) bool {
	return strings.IndexFunc(line, func(r rune) bool { return r != ' ' && (r < '─' || r > '╿') }) < 0
}

// chromeColumn reports whether column col is chrome on every line that
// reaches it, and some line does. Each cell before col is chrome, one cell
// wide, so col counts runes and cells alike.
func chromeColumn(lines [][]rune, col int) bool {
	reached := false
	for _, line := range lines {
		if col >= len(line) {
			continue
		}
		if !isSideBorder(line[col]) && string(line[col]) != styles.Glyphs.Cursor {
			return false
		}
		reached = true
	}
	return reached
}

// isSideBorder reports a space, the side border of a pane, or the selection
// bar.
func isSideBorder(r rune) bool {
	return r == ' ' || r == '│' || r == '▌'
}

// searchSelection opens the store search with the text as its query, on one
// line. The query is set before the search opens, so the one search it runs
// is for the text: the first open's Init and the open's auto refresh both
// leave a search in flight alone.
func (m *Model) searchSelection(text string) tea.Cmd {
	search := m.scoped(m.search.SetQuery(quotableLine(text)))
	return batchCmds(search, m.openSearch())
}

// sentCount is the characters of a selection, its line breaks not counted.
func sentCount(text string) int {
	return len([]rune(strings.ReplaceAll(text, "\n", "")))
}

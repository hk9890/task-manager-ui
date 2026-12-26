// Package agentwindow is the agent-window controller: the window over the
// screen where the operator talks to one agent. It holds the conversation on
// screen, the prompt line with its history, the lists and the buttons.
//
// It is neither a browse tab nor a full screen. It is an overlay, so it has no
// mode.ID, and while it is up it takes every key that the shell does not keep
// for itself (docs/DESIGN-GUIDE.md).
package agentwindow

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/mode"
	uiagentwindow "github.com/hk9890/task-manager-ui/internal/ui/agentwindow"
)

// StepMsg asks the shell for what a prompt or a button leads to: each needs the
// agent host. Conv is the conversation that the operator acted on.
type StepMsg struct {
	Conv *core.Conversation
	Step core.ChatStep
}

// SessionsOpenedMsg tells the shell that the Sessions list is open. It lists the
// rows of the Agents tab, which can be still unread, and then the conversations
// that the session file holds now.
type SessionsOpenedMsg struct{}

// SessionShownMsg tells the shell that the operator put the window on a session
// of the Sessions list, so that the shell reads what Conv does not hold. Kept is
// false for an agent with no kept conversation.
type SessionShownMsg struct {
	Conv *core.Conversation
	Kept bool
}

// ShellState is what the window works with that is the shell's: the services of
// the open store, and its agents and conversations. The shell passes it with
// each key, mouse event and draw, so the window holds no copy that a poll makes
// old.
type ShellState struct {
	Services      core.Services
	Agents        *core.AgentState
	Conversations *core.Conversations
	// Rows is the rows of the Agents tab.
	Rows []core.AgentRow
}

// The keys of the window's buttons; Close agent is the close_agent key.
const (
	keyNew      = "alt+n"
	keySessions = "alt+s"
	keyTerminal = "alt+t"
)

// button is one of the window's buttons, in the order the row draws them.
type button int

const (
	buttonNew button = iota
	buttonSessions
	buttonTerminal
	buttonCloseAgent
)

// wheelLines is the rows of the transcript that one wheel notch scrolls.
const wheelLines = 3

// Model is the agent-window controller.
type Model struct {
	keys config.ResolvedKeyBindings

	width  int
	height int

	visible bool
	chat    core.Chat
	input   string
	history []string
	histPos int
	// recalled is true while the input is a line up or down brought back
	// from the history: up and down then keep walking it.
	recalled  bool
	scroll    int
	cmdCursor int
	// sessions is true while the Sessions list is open, and sessionKey the
	// key of the entry its cursor is on, "" for the first row.
	sessions   bool
	sessionKey string
	// hover is the button under the pointer, counted from 1; 0 for none.
	hover int

	// reading is true while the shell reads the session file for the window
	// (BeginRead). opening is the context that the window opens on after it, nil
	// while the window has a conversation. held is the keys, the pastes and the
	// clicks that wait for it, in order.
	reading bool
	opening *core.AgentContext
	held    []tea.Msg
}

// NewModel builds the agent-window controller, hidden and on no conversation.
func NewModel(keys config.ResolvedKeyBindings) *Model {
	return &Model{keys: keys}
}

// SetSize gives the window the size of the screen it stands over.
func (m *Model) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// Visible reports whether the window is up.
func (m *Model) Visible() bool { return m.visible }

// Chat is the conversation of the window with its context. It holds none until
// the window opens.
func (m *Model) Chat() *core.Chat { return &m.chat }

// Show puts the hidden window back on the conversation it hid.
func (m *Model) Show() { m.visible, m.sessions, m.opening = true, false, nil }

// Hide takes the window off the screen. It keeps the conversation, and drops what
// waits for a read.
func (m *Model) Hide() {
	m.visible, m.reading, m.opening, m.held = false, false, nil, nil
}

// Open puts the window up on the context x. EndRead gives it the conversation: the
// session file can hold it. A window hidden before its read ended has no
// conversation yet: opened again on the same context, it keeps the line typed.
func (m *Model) Open(x core.AgentContext) {
	m.Show()
	if m.chat.Conv != nil || !m.chat.Carries(x) {
		m.input = ""
	}
	m.scroll, m.cmdCursor = 0, 0
	m.chat = core.Chat{Chips: x.Chips()}
	m.opening = &x
}

// BeginRead tells the window that the shell reads the session file for it. Until
// EndRead the prompt line takes what is typed, and what acts on a conversation
// waits (waits).
func (m *Model) BeginRead() { m.reading = true }

// Reading reports whether the window waits for EndRead.
func (m *Model) Reading() bool { return m.reading }

// EndRead ends the read. A window that opens gets the conversation of its context
// out of conversations, which hold what the file does (core.Chat.Open). It returns
// the input that waited, for the shell to hand over again in this order.
func (m *Model) EndRead(conversations *core.Conversations) []tea.Msg {
	if m.opening != nil {
		m.chat.Open(conversations, *m.opening)
	}
	held := m.held
	m.reading, m.opening, m.held = false, nil, nil
	return held
}

// OpenKept puts the window on conv with the context it was kept with
// (core.Chat.ShowKept).
func (m *Model) OpenKept(conv *core.Conversation) {
	m.Show()
	m.scroll, m.input = 0, ""
	m.chat.ShowKept(conv)
}

// HandleKey handles one key press while the window is up, and returns the message
// that asks the shell for the rest, or nil. The shell acts on it before the next
// key: that key belongs to the question a close asks, not to the surface under
// the window. A key the window has no use for does nothing.
func (m *Model) HandleKey(msg tea.KeyPressMsg, shell ShellState) tea.Msg {
	if m.waits(msg) {
		m.held = append(m.held, msg)
		return nil
	}
	switch msg.Keystroke() {
	case keyNew:
		return m.press(buttonNew, shell)
	case keySessions:
		return m.press(buttonSessions, shell)
	case keyTerminal:
		return m.press(buttonTerminal, shell)
	}
	if m.sessions {
		return m.sessionsKey(msg, shell)
	}
	matches := m.matchingCommands(shell)
	switch msg.Keystroke() {
	case "esc":
		m.Hide()
		return nil
	case "enter":
		// With the list up, Enter runs the command under the cursor, once a
		// letter of it is typed: a lone "/" runs nothing.
		if len(matches) > 0 && m.input != "/" {
			m.input = matches[min(m.cmdCursor, len(matches)-1)].Name
		}
		return m.submit(shell)
	case "tab":
		if len(matches) > 0 {
			m.input = matches[min(m.cmdCursor, len(matches)-1)].Name + " "
			m.cmdCursor = 0
		}
		return nil
	case "up":
		if len(matches) > 0 {
			m.cmdCursor = max(m.cmdCursor-1, 0)
		} else if m.histPos > 0 {
			m.histPos--
			m.input, m.recalled = m.history[m.histPos], true
		}
		return nil
	case "down":
		if len(matches) > 0 {
			m.cmdCursor = min(m.cmdCursor+1, len(matches)-1)
		} else if m.histPos < len(m.history) {
			m.histPos++
			m.input, m.recalled = "", false
			if m.histPos < len(m.history) {
				m.input, m.recalled = m.history[m.histPos], true
			}
		}
		return nil
	case "pgup":
		m.scrollTranscript(uiagentwindow.TranscriptRows(m.height)/2, shell)
		return nil
	case "pgdown":
		m.scrollTranscript(-uiagentwindow.TranscriptRows(m.height)/2, shell)
		return nil
	case "alt+e":
		m.chat.MayChange = !m.chat.MayChange
		return nil
	case "alt+d":
		if chips := m.chat.Chips; len(chips) > 0 {
			m.chat.Chips = chips[:len(chips)-1]
		}
		return nil
	case "backspace":
		if r := []rune(m.input); len(r) > 0 {
			m.input = string(r[:len(r)-1])
		}
	case "ctrl+u":
		m.input = ""
	case "ctrl+w":
		trimmed := strings.TrimRight(m.input, " ")
		m.input = trimmed[:strings.LastIndex(trimmed, " ")+1]
	default:
		// The close_agent key may be rebound: the window's own keys come first.
		if m.keys.Match(config.BoardContext, config.BoardActionCloseAgent, msg) {
			return m.press(buttonCloseAgent, shell)
		}
		if !typesText(msg) {
			return nil
		}
		m.input += msg.Text
	}
	// An edit makes the line the operator's own again.
	m.cmdCursor, m.recalled = 0, false
	return nil
}

// waits reports whether msg waits for the read of the session file: the read can
// change the conversation or the list entry that it acts on. Escape and the keys
// that edit the prompt line need no read, but behind a key that waits each key
// does.
func (m *Model) waits(msg tea.KeyPressMsg) bool {
	switch {
	case !m.reading:
		return false
	case len(m.held) > 0:
		return true
	}
	switch msg.Keystroke() {
	case "esc":
		return false
	case "backspace", "ctrl+u", "ctrl+w":
		return m.sessions
	}
	return m.sessions || !typesText(msg)
}

func typesText(msg tea.KeyPressMsg) bool {
	return msg.Text != "" && !msg.Mod.Contains(tea.ModAlt)
}

// HandlePaste types a paste into the prompt, on one line. Behind a key that waits
// for a read it waits too.
func (m *Model) HandlePaste(msg tea.PasteMsg) {
	if len(m.held) > 0 {
		m.held = append(m.held, msg)
		return
	}
	if !m.sessions {
		m.input += strings.Join(strings.Fields(msg.Content), " ")
	}
}

// HandleMouse handles one pointer event, in the coordinates of the screen the
// window stands over. The wheel scrolls the transcript, as pgup and pgdown do;
// the button under the pointer is lit, and a click runs it. It returns what
// HandleKey returns.
func (m *Model) HandleMouse(msg mode.MouseMsg, shell ShellState) tea.Msg {
	switch msg.Kind {
	case mode.MouseWheelUp:
		m.scrollTranscript(wheelLines, shell)
		return nil
	case mode.MouseWheelDown:
		m.scrollTranscript(-wheelLines, shell)
		return nil
	}
	hit := uiagentwindow.HitTest(m.viewState(shell), msg.X, msg.Y)
	m.hover = hit + 1
	if hit < 0 || msg.Kind != mode.MouseClick {
		return nil
	}
	if m.reading {
		m.held = append(m.held, msg)
		return nil
	}
	return m.press(button(hit), shell)
}

// scrollTranscript moves the transcript by rows, up for a positive count,
// and stops at its first and its last row.
func (m *Model) scrollTranscript(rows int, shell ShellState) {
	top := max(uiagentwindow.TranscriptLines(m.viewState(shell))-uiagentwindow.TranscriptRows(m.height), 0)
	m.scroll = min(max(m.scroll+rows, 0), top)
}

// matchingCommands is the slash commands, the intents of the config, that the
// input starts, while it is one word that begins with a slash.
func (m *Model) matchingCommands(shell ShellState) []uiagentwindow.Command {
	if m.recalled || !strings.HasPrefix(m.input, "/") || strings.ContainsRune(m.input, ' ') {
		return nil
	}
	var out []uiagentwindow.Command
	for _, intent := range shell.Services.Config.Agent.Intents {
		c := uiagentwindow.Command{Name: "/" + intent.Name, Help: displaytext.OneLine(intent.Prompt)}
		switch {
		case c.Name == m.input:
			// The name typed in full is the one under the cursor.
			out = append([]uiagentwindow.Command{c}, out...)
		case strings.HasPrefix(c.Name, m.input):
			out = append(out, c)
		}
	}
	return out
}

// submit runs the prompt line: a slash command, or a prompt to the agent of the
// conversation.
func (m *Model) submit(shell ShellState) tea.Msg {
	text := strings.TrimSpace(m.input)
	if text == "" {
		return nil
	}
	m.input, m.cmdCursor, m.scroll, m.recalled = "", 0, 0, false
	m.history = append(m.history, text)
	m.histPos = len(m.history)
	request, ok := m.chat.Prompt(shell.Services, text)
	if !ok {
		return nil
	}
	return m.request(core.ChatStep{Kind: core.ChatPrompts, Prompt: request})
}

// request asks the shell for step on the conversation on screen, or returns nil
// for a step that leaves the shell nothing to do.
func (m *Model) request(step core.ChatStep) tea.Msg {
	if step.Kind == core.ChatStays || step.Kind == core.ChatDrops {
		return nil
	}
	return StepMsg{Conv: m.chat.Conv, Step: step}
}

// press runs a button of the window, as its key does.
func (m *Model) press(b button, shell ShellState) tea.Msg {
	switch b {
	case buttonNew:
		m.chat.New()
		m.sessions, m.scroll = false, 0
	case buttonSessions:
		return m.toggleSessions()
	case buttonTerminal:
		if m.sessions {
			return m.sessionToTerminal(shell)
		}
		return m.toTerminal(shell)
	case buttonCloseAgent:
		if m.sessions {
			return m.closeSession(shell)
		}
		return m.closeAgent(shell)
	}
	return nil
}

// toTerminal continues the conversation in the agent's tab. Before the first
// prompt there is no agent: it starts one on the context and the line typed,
// and brings its tab to the front.
func (m *Model) toTerminal(shell ShellState) tea.Msg {
	step := m.chat.Terminal(shell.Services, shell.Agents, m.input)
	if step.Kind == core.ChatPrompts {
		m.input = ""
	}
	return m.request(step)
}

// closeAgent closes the agent of the conversation, as close_agent does on the
// Agents tab, and unlinks a gone one. Before the first prompt there is no
// agent: the new conversation is dropped.
func (m *Model) closeAgent(shell ShellState) tea.Msg {
	step := m.chat.Close(shell.Agents)
	if step.Kind != core.ChatStays {
		// A refusal stays on screen as a note.
		m.Hide()
	}
	return m.request(step)
}

// sessionEntries is the Sessions list, on the rows of the Agents tab.
func sessionEntries(shell ShellState) []core.SessionEntry {
	return shell.Conversations.SessionEntries(shell.Rows)
}

// sessionCursor is the row of the entry the cursor is on: the first row
// until the cursor moved. ok is false when that entry left the list.
func (m *Model) sessionCursor(entries []core.SessionEntry) (row int, ok bool) {
	if m.sessionKey == "" {
		return 0, len(entries) > 0
	}
	row = slices.IndexFunc(entries, func(e core.SessionEntry) bool { return e.Key() == m.sessionKey })
	return row, row >= 0
}

// selectedSession is the entry under the cursor of the Sessions list. An
// entry that left the list since the cursor moved to it is no entry: a note
// says so, and nothing acts on another one.
func (m *Model) selectedSession(shell ShellState) (core.SessionEntry, bool) {
	entries := sessionEntries(shell)
	row, ok := m.sessionCursor(entries)
	if !ok {
		if m.sessionKey != "" {
			m.chat.Conv.Note("The selected session left the list.")
		}
		return core.SessionEntry{}, false
	}
	return entries[row], true
}

// moveSession moves the cursor of the Sessions list by delta rows.
func (m *Model) moveSession(delta int, shell ShellState) {
	entries := sessionEntries(shell)
	if len(entries) == 0 {
		return
	}
	row, _ := m.sessionCursor(entries)
	m.sessionKey = entries[min(max(row+delta, 0), len(entries)-1)].Key()
}

// toggleSessions opens the Sessions list, or closes it while it is open.
func (m *Model) toggleSessions() tea.Msg {
	m.sessionKey = ""
	if m.sessions {
		m.sessions = false
		return nil
	}
	m.sessions = true
	return SessionsOpenedMsg{}
}

// sessionsKey moves in the Sessions list, and Enter puts the window on the
// entry under the cursor.
func (m *Model) sessionsKey(msg tea.KeyPressMsg, shell ShellState) tea.Msg {
	switch msg.Keystroke() {
	case "esc":
		m.sessions, m.sessionKey = false, ""
	case "up":
		m.moveSession(-1, shell)
	case "down":
		m.moveSession(1, shell)
	case "enter":
		entry, ok := m.selectedSession(shell)
		m.sessions, m.scroll, m.sessionKey = false, 0, ""
		if !ok {
			return nil
		}
		m.chat.ShowSession(shell.Conversations, entry)
		return SessionShownMsg{Conv: m.chat.Conv, Kept: entry.Conv != nil}
	default:
		if m.keys.Match(config.BoardContext, config.BoardActionCloseAgent, msg) {
			return m.press(buttonCloseAgent, shell)
		}
	}
	return nil
}

// sessionToTerminal continues the entry under the cursor in its tab.
func (m *Model) sessionToTerminal(shell ShellState) tea.Msg {
	entry, ok := m.selectedSession(shell)
	if !ok {
		return nil
	}
	return m.request(m.chat.SessionTerminal(shell.Agents, entry))
}

// closeSession closes the live agent of the entry under the cursor, or
// unlinks a gone one from the issues that carry its label.
func (m *Model) closeSession(shell ShellState) tea.Msg {
	entry, ok := m.selectedSession(shell)
	if !ok {
		return nil
	}
	m.sessions = false
	step := m.chat.CloseSession(shell.Agents, entry)
	if step.Kind == core.ChatCloses {
		m.Hide()
	}
	return m.request(step)
}

// View renders the window.
func (m *Model) View(shell ShellState) string {
	return uiagentwindow.Render(m.viewState(shell))
}

func (m *Model) viewState(shell ShellState) uiagentwindow.State {
	s := uiagentwindow.State{
		Width: m.width, Height: m.height,
		Input: displaytext.OneLine(m.input), MayChange: m.chat.MayChange, Scroll: m.scroll,
		Hint: "Ask anything, or type / for an intent. The agent gets the context above. Answers only, unless alt+e lets it change the issues. " +
			keyTerminal + " continues in a terminal tab.",
		Buttons: m.buttons(),
	}
	c := m.chat.Conv
	if c == nil {
		c = &core.Conversation{}
	}
	s.Title = "Agent · new conversation"
	if m.opening != nil {
		s.Title, s.Loading = "Agent", true
	}
	if c.Started() {
		s.Title = "Agent · " + displaytext.OneLine(c.Title())
	}
	s.Status = shell.Agents.StatusOf(c)
	for _, chip := range m.chat.Chips {
		s.Chips = append(s.Chips, chip.Label)
	}
	for _, t := range c.Kept.Turns {
		s.Lines = append(s.Lines, uiagentwindow.Line{Role: t.Role, Text: displaytext.Lines(t.Text)})
	}
	if m.sessions {
		if m.reading {
			s.Commands = []uiagentwindow.Command{{Name: uiagentwindow.ReadingText}}
		} else {
			entries := sessionEntries(shell)
			s.Commands = sessionRows(entries, shell.Agents)
			s.CommandCursor, _ = m.sessionCursor(entries)
		}
		s.ListTitle = "sessions of this project · enter open · " + keyTerminal + " terminal · " +
			m.keys.DisplayPrimary(config.BoardContext, config.BoardActionCloseAgent) + " close or unlink · esc back"
		return s
	}
	s.Commands = m.matchingCommands(shell)
	s.CommandCursor = m.cmdCursor
	return s
}

// buttons is the button row.
func (m *Model) buttons() []uiagentwindow.Button {
	buttons := []uiagentwindow.Button{
		{Label: "New", Key: keyNew},
		{Label: "Sessions", Key: keySessions},
		{Label: "Terminal", Key: keyTerminal},
		{Label: "Close agent", Key: m.keys.DisplayPrimary(config.BoardContext, config.BoardActionCloseAgent)},
	}
	if h := m.hover - 1; h >= 0 && h < len(buttons) {
		buttons[h].Lit = true
	}
	return buttons
}

// sessionRows draws the Sessions list: the status word, then the title and
// the issues. The list says so while it is empty.
func sessionRows(entries []core.SessionEntry, agents *core.AgentState) []uiagentwindow.Command {
	if len(entries) == 0 {
		return []uiagentwindow.Command{{Name: "none", Help: "no session in this project yet"}}
	}
	rows := make([]uiagentwindow.Command, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, uiagentwindow.Command{Name: agent.StatusWord(agents.StatusOfEntry(e)), Help: displaytext.OneLine(e.Label())})
	}
	return rows
}

package app

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/ui/agentwindow"
)

// The agent window's buttons — New, Sessions, Terminal and Close agent — and
// the Sessions list: the sessions of the store's project, which the window can
// show and continue in their terminal tab.

// The keys of the window's buttons; Close agent is the close_agent key.
const (
	windowKeyNew      = "alt+n"
	windowKeySessions = "alt+s"
	windowKeyTerminal = "alt+t"
)

// windowButton is one of the window's buttons, in the order the row draws them.
type windowButton int

const (
	buttonNew windowButton = iota
	buttonSessions
	buttonTerminal
	buttonCloseAgent
)

// windowButtons is the button row.
func (m *Model) windowButtons() []agentwindow.Button {
	buttons := []agentwindow.Button{
		{Label: "New", Key: windowKeyNew},
		{Label: "Sessions", Key: windowKeySessions},
		{Label: "Terminal", Key: windowKeyTerminal},
		{Label: "Close agent", Key: m.keys.DisplayPrimary(config.BoardContext, config.BoardActionCloseAgent)},
	}
	if h := m.agentWin.hover - 1; h >= 0 && h < len(buttons) {
		buttons[h].Lit = true
	}
	return buttons
}

// pressButton runs a button of the window, as its key does.
func (m *Model) pressButton(b windowButton) tea.Cmd {
	w := &m.agentWin
	switch b {
	case buttonNew:
		w.chat.New()
		w.sessions, w.scroll = false, 0
		return nil
	case buttonSessions:
		return m.toggleSessions()
	case buttonTerminal:
		if w.sessions {
			return m.sessionToTerminal()
		}
		return m.toTerminal()
	case buttonCloseAgent:
		if w.sessions {
			return m.closeSession()
		}
		return m.closeConversationAgent()
	}
	return nil
}

// sessionEntries is the Sessions list, on the rows of the Agents tab.
func (m *Model) sessionEntries() []core.SessionEntry {
	return m.agentConvs.SessionEntries(m.agents.AllRows())
}

// sessionCursor is the row of the entry the cursor is on: the first row
// until the cursor moved. ok is false when that entry left the list.
func (m *Model) sessionCursor(entries []core.SessionEntry) (row int, ok bool) {
	if m.agentWin.sessionKey == "" {
		return 0, len(entries) > 0
	}
	row = slices.IndexFunc(entries, func(e core.SessionEntry) bool { return e.Key() == m.agentWin.sessionKey })
	return row, row >= 0
}

// selectedSession is the entry under the cursor of the Sessions list. An
// entry that left the list since the cursor moved to it is no entry: a note
// says so, and nothing acts on another one.
func (m *Model) selectedSession() (core.SessionEntry, bool) {
	entries := m.sessionEntries()
	row, ok := m.sessionCursor(entries)
	if !ok {
		if m.agentWin.sessionKey != "" {
			m.note("The selected session left the list.")
		}
		return core.SessionEntry{}, false
	}
	return entries[row], true
}

// moveSession moves the cursor of the Sessions list by delta rows.
func (m *Model) moveSession(delta int) {
	entries := m.sessionEntries()
	if len(entries) == 0 {
		return
	}
	row, _ := m.sessionCursor(entries)
	m.agentWin.sessionKey = entries[min(max(row+delta, 0), len(entries)-1)].Key()
}

// toggleSessions opens the Sessions list, or closes it while it is open. It
// starts the Agents tab's first read: its rows are the list's first part.
func (m *Model) toggleSessions() tea.Cmd {
	w := &m.agentWin
	w.sessionKey = ""
	if w.sessions {
		w.sessions = false
		return nil
	}
	m.agentConvs.Take(m.logger(), m.services.ReadConversations())
	w.sessions = true
	if m.initDone[mode.Agents] {
		return nil
	}
	if m.initDone == nil {
		m.initDone = make(map[mode.ID]bool, len(mode.BrowseModes))
	}
	m.initDone[mode.Agents] = true
	m.markSurfaceRefreshed(mode.Agents)
	return m.scoped(m.agents.Init())
}

// sessionsKey moves in the Sessions list, and Enter puts the window on the
// entry under the cursor.
func (m Model) sessionsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	w := &m.agentWin
	switch msg.Keystroke() {
	case "esc":
		w.sessions, w.sessionKey = false, ""
	case "up":
		m.moveSession(-1)
	case "down":
		m.moveSession(1)
	case "enter":
		entry, ok := m.selectedSession()
		w.sessions, w.scroll, w.sessionKey = false, 0, ""
		if !ok {
			return m, nil
		}
		cmd := m.showSession(entry)
		return m, cmd
	default:
		if m.keys.Match(config.BoardContext, config.BoardActionCloseAgent, msg) {
			cmd := m.pressButton(buttonCloseAgent)
			return m, cmd
		}
	}
	return m, nil
}

// showSession puts the window on the session of entry.
func (m *Model) showSession(entry core.SessionEntry) tea.Cmd {
	chat := &m.agentWin.chat
	chat.ShowSession(&m.agentConvs, entry)
	if entry.Conv == nil {
		return m.join(chat.Conv)
	}
	return batchCmds(m.readSavedIssues(entry.Conv), m.catchUp(entry.Conv))
}

// sessionToTerminal continues the entry under the cursor in its tab.
func (m *Model) sessionToTerminal() tea.Cmd {
	entry, ok := m.selectedSession()
	if !ok {
		return nil
	}
	return m.runChatStep(m.agentWin.chat.SessionTerminal(&m.agentState, entry))
}

// closeSession closes the live agent of the entry under the cursor, or
// unlinks a gone one from the issues that carry its label.
func (m *Model) closeSession() tea.Cmd {
	entry, ok := m.selectedSession()
	if !ok {
		return nil
	}
	w := &m.agentWin
	w.sessions = false
	step := w.chat.CloseSession(&m.agentState, entry)
	if step.Kind == core.ChatCloses {
		w.visible = false
	}
	return m.runChatStep(step)
}

// runChatStep does what a control of the window leads to.
func (m *Model) runChatStep(step core.ChatStep) tea.Cmd {
	switch step.Kind {
	case core.ChatPrompts:
		m.agentWin.input = ""
		return m.sendPrompt(step.Prompt, true)
	case core.ChatFocuses:
		return m.focusOneAgent(step.Agent)
	case core.ChatResumes:
		return m.resumeAgent(step.Agent)
	case core.ChatCloses:
		return m.requestAgentClose(step.Agent)
	case core.ChatUnlinks:
		return m.unlinkGoneAgent(step.Agent)
	}
	return nil
}

// toTerminal continues the window's conversation in the agent's tab. Before
// the first prompt there is no agent: it starts one on the context and the
// line typed, and brings its tab to the front.
func (m *Model) toTerminal() tea.Cmd {
	w := &m.agentWin
	return m.runChatStep(w.chat.Terminal(m.services, &m.agentState, w.input))
}

// closeConversationAgent closes the agent of the window's conversation, as
// close_agent does on the Agents tab, and unlinks a gone one. Before the
// first prompt there is no agent: the new conversation is dropped.
func (m *Model) closeConversationAgent() tea.Cmd {
	step := m.agentWin.chat.Close(&m.agentState)
	if step.Kind != core.ChatStays {
		// A refusal stays on screen as a note.
		m.agentWin.visible = false
	}
	return m.runChatStep(step)
}

package app

import (
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/domain"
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
		w.conv, w.mayChange, w.sessions, w.scroll = &conversation{}, false, false, 0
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

// sessionEntry is one row of the Sessions list: an agent of the project,
// with the conversation kept on it, or a kept conversation of no listed agent.
type sessionEntry struct {
	agent agent.Agent
	issue *domain.IssueSummary
	conv  *conversation
}

func (e sessionEntry) session() string {
	if e.agent.Session != "" || e.conv == nil {
		return e.agent.Session
	}
	return e.conv.kept.Session
}

// sessionEntries is the Sessions list: the rows of the Agents tab, then the
// kept conversations of no such agent, the last changed first.
func (m *Model) sessionEntries() []sessionEntry {
	var entries []sessionEntry
	seen := make(map[string]bool)
	for _, row := range m.agents.AllRows() {
		entry := sessionEntry{agent: row.Agent, issue: row.Issue}
		for _, c := range m.agentConvs {
			if row.Agent.Session != "" && c.kept.Session == row.Agent.Session {
				entry.conv = c
			}
		}
		seen[row.Agent.Key()] = true
		entries = append(entries, entry)
	}
	kept := slices.Clone(m.agentConvs)
	slices.SortStableFunc(kept, func(a, b *conversation) int { return b.kept.Updated.Compare(a.kept.Updated) })
	for _, c := range kept {
		if c.kept.Session != "" && seen[c.kept.Session] {
			continue
		}
		entries = append(entries, sessionEntry{conv: c})
	}
	return entries
}

// key tells the entry from the others of the list, whatever its row: a poll
// sorts the agents again, and an answer the kept conversations.
func (e sessionEntry) key() string {
	if key := e.agent.Key(); key != "" {
		return key
	}
	if e.conv.kept.Session != "" {
		return e.conv.kept.Session
	}
	return "kept " + e.conv.kept.Created.String()
}

// sessionCursor is the row of the entry the cursor is on: the first row
// until the cursor moved. ok is false when that entry left the list.
func (m *Model) sessionCursor(entries []sessionEntry) (row int, ok bool) {
	if m.agentWin.sessionKey == "" {
		return 0, len(entries) > 0
	}
	row = slices.IndexFunc(entries, func(e sessionEntry) bool { return e.key() == m.agentWin.sessionKey })
	return row, row >= 0
}

// selectedSession is the entry under the cursor of the Sessions list. An
// entry that left the list since the cursor moved to it is no entry: a note
// says so, and nothing acts on another one.
func (m *Model) selectedSession() (sessionEntry, bool) {
	entries := m.sessionEntries()
	row, ok := m.sessionCursor(entries)
	if !ok {
		if m.agentWin.sessionKey != "" {
			m.note("The selected session left the list.")
		}
		return sessionEntry{}, false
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
	m.agentWin.sessionKey = entries[min(max(row+delta, 0), len(entries)-1)].key()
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
func (m *Model) showSession(entry sessionEntry) tea.Cmd {
	w := &m.agentWin
	if entry.conv != nil {
		read := m.showSaved(entry.conv)
		if entry.agent.Ref != "" {
			entry.conv.agent = entry.agent
		}
		return batchCmds(read, m.catchUp(entry.conv))
	}
	w.conv, w.chips, w.primary, w.mayChange, w.wholeBoard = m.conversationOfAgent(entry.agent), nil, nil, false, false
	if entry.issue != nil {
		w.chips = []contextChip{issueChip(*entry.issue)}
		w.primary = &domain.IssueDetail{Summary: *entry.issue}
		w.conv.kept.IssueIDs = []string{entry.issue.ID}
	}
	return m.join(w.conv)
}

// sessionToTerminal continues the entry under the cursor in its tab.
func (m *Model) sessionToTerminal() tea.Cmd {
	entry, ok := m.selectedSession()
	if !ok {
		return nil
	}
	if entry.conv != nil && entry.agent.Ref == "" {
		if live, isLive := m.liveAgentOf(entry.conv); isLive {
			return m.focusOneAgent(live)
		}
	}
	return m.terminalOf(entry.agent, entry.session())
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
	if entry.agent.Ref != "" {
		w.visible = false
		return m.requestAgentClose(entry.agent)
	}
	if entry.conv != nil {
		if live, isLive := m.liveAgentOf(entry.conv); isLive {
			w.visible = false
			return m.requestAgentClose(live)
		}
	}
	return m.unlinkSession(entry.session())
}

// unlinkSession unlinks the gone agent of session. Until a poll answered, an
// agent not seen may still run: an unlink would take the labels of a live
// agent.
func (m *Model) unlinkSession(session string) tea.Cmd {
	switch {
	case session == "":
		m.note("This conversation has no agent to close or unlink.")
		return nil
	case m.agentState.Resuming(session):
		// The resume opens a tab on the session: an unlink now would leave
		// that agent running and linked to no issue.
		m.note("Not closed: the agent is being resumed. Try again once it is up.")
		return nil
	case !m.agentState.Known():
		m.note("Not unlinked: the agents of the project are not known yet. Try again in a few seconds.")
		return nil
	}
	return m.unlinkGoneAgent(agent.GoneAgent(session))
}

// terminalOf continues the session in the agent's tab: it brings a live
// agent to the front, and resumes a gone session first.
func (m *Model) terminalOf(a agent.Agent, session string) tea.Cmd {
	switch {
	case a.Ref != "" && a.Status != agent.Gone:
		return m.focusOneAgent(a)
	case session == "":
		m.note("This conversation has no agent yet.")
		return nil
	case !m.agentState.Known():
		// Until a poll answered, a session not seen may still be open: a
		// resume would open a second tab on it.
		m.note("Not opened: the agents of the project are not known yet. Try again in a few seconds.")
		return nil
	}
	gone := agent.GoneAgent(session)
	if a.Title() != "" {
		gone.Label, gone.Name = a.Label, a.Name
	}
	return m.resumeAgent(gone)
}

// toTerminal continues the window's conversation in the agent's tab. Before
// the first prompt there is no agent: it starts one on the context and the
// line typed, and brings its tab to the front.
func (m *Model) toTerminal() tea.Cmd {
	w := &m.agentWin
	c := w.conv
	if live, ok := m.liveAgentOf(c); ok {
		return m.focusOneAgent(live)
	}
	// The agent is not live: a session is resumed; a start whose harness
	// named no session has nothing to resume.
	if c.kept.Session != "" || c.agent.Ref != "" {
		return m.terminalOf(agent.Agent{Label: c.agent.Label, Name: c.agent.Name}, c.kept.Session)
	}
	if c.busy {
		m.note("The agent is starting. Wait for it.")
		return nil
	}
	request := strings.TrimSpace(w.input)
	shown, mayChange := request, w.mayChange
	switch {
	case request == "":
		request = "Read the context, then wait for the operator's instructions in this terminal."
		shown = "Continue in the terminal."
	case strings.HasPrefix(request, "/"):
		prompt, ok := m.intentPrompt(request)
		if !ok {
			return nil
		}
		request, mayChange = prompt, true
	}
	w.input = ""
	return m.startPrompt(shown, request, mayChange, true)
}

// closeConversationAgent closes the agent of the window's conversation, as
// close_agent does on the Agents tab, and unlinks a gone one. Before the
// first prompt there is no agent: the new conversation is dropped.
func (m *Model) closeConversationAgent() tea.Cmd {
	w := &m.agentWin
	c := w.conv
	if live, ok := m.liveAgentOf(c); ok {
		w.visible = false
		return m.requestAgentClose(live)
	}
	if c.kept.Session != "" {
		// The window hides when the unlink goes ahead; a refusal stays on
		// screen as a note.
		w.visible = !m.agentState.Known() || m.agentState.Resuming(c.kept.Session)
		return m.unlinkSession(c.kept.Session)
	}
	if c.busy {
		m.note("The agent is starting. Wait for it.")
		return nil
	}
	w.conv, w.chips, w.primary, w.visible = nil, nil, nil, false
	return nil
}

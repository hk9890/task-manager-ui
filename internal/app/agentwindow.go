package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/launcher"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/repository"
	"github.com/hk9890/task-manager-ui/internal/ui/agentwindow"
	"github.com/hk9890/task-manager-ui/internal/ui/overlay"
	"github.com/hk9890/task-manager-ui/internal/ui/toaster"
)

// boardContextLimit is the most issues of the board's query the agent gets.
const boardContextLimit = 20

// contextChip is one part of what the agent gets from the screen: an issue,
// the issues a query leaves, or a selected text.
type contextChip struct {
	label    string
	issueIDs []string
	text     string
	// issue marks the chip of the selected issue, and closed that it is
	// closed: the store takes no link label on it.
	issue  bool
	closed bool
	// sent marks a selected text a prompt carried already.
	sent bool
	// agent is the key of the agent of an agent chip: two agents may share
	// a title.
	agent string
}

// conversation is one agent conversation: what is kept of it, and the live
// agent that holds it, zero until its first prompt started one.
type conversation struct {
	kept  agentsession.Session
	agent agent.Agent
	busy  bool
}

// agentWindow is the window over the screen where the operator talks to one
// agent.
type agentWindow struct {
	visible bool
	conv    *conversation
	chips   []contextChip
	primary *domain.IssueDetail
	input   string
	history []string
	histPos int
	// recalled is true while the input is a line up or down brought back
	// from the history: up and down then keep walking it.
	recalled  bool
	scroll    int
	cmdCursor int
	mayChange bool
	// wholeBoard is true while the context is the Board with no filter: the
	// agent is told it shows every open issue.
	wholeBoard bool
	// sessions is true while the Sessions list is open, and sessionKey the
	// key of the entry its cursor is on, "" for the first row.
	sessions   bool
	sessionKey string
	// hover is the button under the pointer, counted from 1; 0 for none.
	hover int
	// unread is the conversation whose answer a toast announced: the next
	// alt+i shows it.
	unread *conversation
}

// openAgentWindow opens the agent window on what the screen shows: the
// selected issue, the issues the board's query leaves, the selected agent of
// the Agents tab, and the selected text when one is given.
func (m *Model) openAgentWindow(selected string) tea.Cmd {
	if off := m.agentsOff(); off != "" {
		return m.showToast(off, toaster.StyleWarn)
	}
	if m.services.AgentSessions != "" && !m.agentConvsLoaded {
		m.loadConversations()
	}
	w := &m.agentWin
	// Text selected in the window, in an answer, goes to the conversation
	// on screen: the next prompt asks about it.
	if w.visible && w.conv != nil && selected != "" {
		w.chips = append(w.chips, selectionChips(selected)...)
		return nil
	}
	// An answer a toast announced comes first: the toast points to this key.
	if selected == "" && w.unread != nil {
		read := m.showSaved(w.unread)
		w.visible, w.sessions, w.unread, w.scroll, w.input = true, false, nil, 0, ""
		return batchCmds(read, m.catchUp(w.conv))
	}
	chips, primary := m.screenContext(selected)
	// The window hidden on the same context shows the same conversation again.
	if w.conv != nil && selected == "" && sameChips(w.chips, chips) {
		w.visible, w.sessions = true, false
		return m.catchUp(w.conv)
	}
	w.visible, w.scroll, w.sessions, w.input, w.cmdCursor = true, 0, false, "", 0
	w.chips, w.primary = chips, primary
	w.wholeBoard = m.active == mode.Board && !m.board.HasQuery()
	w.conv = m.conversationFor(w.chips, primary, selected != "")
	if m.active == mode.Agents {
		if row, ok := m.agents.SelectedRow(); ok {
			w.conv = m.conversationOfAgent(row.Agent)
		}
	}
	w.mayChange = w.conv.kept.MayChange
	return batchCmds(m.catchUp(w.conv), m.join(w.conv))
}

// join fills in what a conversation the window did not drive holds: on a
// live agent, one scoped read of its last answer; and a note that the
// earlier history is in its terminal tab. A conversation with a turn of its
// own gets nothing.
func (m *Model) join(c *conversation) tea.Cmd {
	if len(c.kept.Turns) > 0 || c.kept.Session == "" {
		return nil
	}
	live, ok := m.liveAgentOf(c)
	if !ok {
		m.noteOn(c, m.historyNote())
		return nil
	}
	ctx, host := m.ctx, m.services.Agents
	return m.scoped(func() tea.Msg {
		reply, err := host.Read(ctx, live)
		return joinedMsg{conv: c, reply: reply, err: err}
	})
}

// joinedMsg carries the last answer of an agent the window joined.
type joinedMsg struct {
	conv  *conversation
	reply string
	err   error
}

func (m *Model) handleJoined(msg joinedMsg) {
	c := msg.conv
	if len(c.kept.Turns) > 0 {
		return
	}
	if text := withoutStatusLine(msg.reply); msg.err == nil && text != "" {
		c.kept.Turns = append(c.kept.Turns, agentsession.Turn{Role: agentsession.RoleAgent, Text: text, At: time.Now()})
	}
	m.noteOn(c, m.historyNote())
}

// historyNote says where the history of a joined conversation is.
func (m *Model) historyNote() string {
	return "The earlier history of this conversation is in its terminal tab: " + windowKeyTerminal + " opens it."
}

// catchUp reads the answer a conversation missed: its last turn is a prompt
// with no answer, no wait runs for it, and its agent is idle — a store switch
// ended the wait. One scoped read fills the answer in.
//
// Only a prompt the agent took counts: a prompt that never reached it has no
// answer, and a read would show the one before. An agent still at work on
// the prompt is waited for.
func (m *Model) catchUp(c *conversation) tea.Cmd {
	turns := c.kept.Turns
	if c.busy || len(turns) == 0 {
		return nil
	}
	if last := turns[len(turns)-1]; last.Role != agentsession.RoleYou || !last.Sent {
		return nil
	}
	live, ok := m.liveAgentOf(c)
	switch {
	case !ok:
		return nil
	case live.Status == agent.Running:
		c.busy = true
		return m.waitForConversation(c, live)
	case live.Status != agent.Idle:
		return nil
	}
	c.busy = true
	ctx, host := m.ctx, m.services.Agents
	return m.scoped(func() tea.Msg {
		reply, err := host.Read(ctx, live)
		return conversationAnsweredMsg{conv: c, agent: live, stoppedOn: agent.Idle, reply: reply, err: err}
	})
}

func sameChips(a, b []contextChip) bool {
	return slices.EqualFunc(a, b, func(x, y contextChip) bool {
		return x.label == y.label && x.agent == y.agent && slices.Equal(x.issueIDs, y.issueIDs)
	})
}

// screenContext is what the screen shows, as chips: the selected agent of
// the Agents tab, the open issues the board's query leaves, the selected
// issue, and the selected text when one is given; and the selected issue.
func (m *Model) screenContext(selected string) (chips []contextChip, primary *domain.IssueDetail) {
	if m.active == mode.Agents {
		if row, ok := m.agents.SelectedRow(); ok {
			chips = append(chips, contextChip{label: "agent " + displaytext.OneLine(row.Agent.Title()), agent: row.Agent.Key()})
			if row.Issue != nil {
				primary = &domain.IssueDetail{Summary: *row.Issue}
				chips = append(chips, issueChip(*row.Issue))
			}
			return append(chips, selectionChips(selected)...), primary
		}
	}
	if m.active == mode.Board && m.board.HasQuery() {
		issues, total := m.board.ShownOpen(boardContextLimit)
		if len(issues) > 0 {
			ids := make([]string, 0, len(issues))
			for _, issue := range issues {
				ids = append(ids, issue.ID)
			}
			count := fmt.Sprintf("%d open issues", total)
			if total == 1 {
				count = "1 open issue"
			}
			if total > len(issues) {
				count = fmt.Sprintf("%d of %d open issues", len(issues), total)
			}
			chips = append(chips, contextChip{label: "query " + displaytext.OneLine(m.board.QueryText()) + " · " + count, issueIDs: ids})
		}
	}
	if issue, ok := m.selectedIssueContext(); ok {
		if m.issueClosed(issue.Summary) {
			issue.Summary.Status = domain.StatusClosed
		}
		primary = &issue
		chips = append(chips, issueChip(issue.Summary))
	}
	return append(chips, selectionChips(selected)...), primary
}

func issueChip(issue domain.IssueSummary) contextChip {
	return contextChip{label: "issue " + displaytext.OneLine(issue.ID), issueIDs: []string{issue.ID},
		issue: true, closed: issue.Status == domain.StatusClosed}
}

func selectionChips(selected string) []contextChip {
	text := strings.Join(strings.Fields(strings.Join(quotable(selected), " ")), " ")
	if text == "" {
		return nil
	}
	return []contextChip{{label: fmt.Sprintf("selection · %d chars", utf8.RuneCountInString(text)), text: text}}
}

// primaryOf is the selected issue while its chip is still in the context.
func (w *agentWindow) primaryOf() *domain.IssueDetail {
	for _, chip := range w.chips {
		if chip.issue && w.primary != nil && chip.issueIDs[0] == w.primary.Summary.ID {
			return w.primary
		}
	}
	return nil
}

// openAgentWindowFromBar is the tab line's agent button: the window on what
// the screen shows, as the key opens it.
func (m *Model) openAgentWindowFromBar() tea.Cmd {
	return m.openAgentWindow("")
}

// conversationFor is the conversation the window opens on, when the context
// is one issue: the one of the live agent linked to it; else the last one
// kept on the issue; else one on the gone agent a link label names, so the
// next prompt resumes it; else a new one. Detail knows the links of its
// issue, comment sessions too; elsewhere the issue's link labels name them.
func (m *Model) conversationFor(chips []contextChip, primary *domain.IssueDetail, fresh bool) *conversation {
	if fresh || len(chips) != 1 || len(chips[0].issueIDs) != 1 {
		return &conversation{}
	}
	id := chips[0].issueIDs[0]
	linked := m.linkedAgentsOf(id, primary)
	for _, a := range linked {
		if a.Status != agent.Gone && a.Session != "" {
			c := m.conversationOfAgent(a)
			if len(c.kept.IssueIDs) == 0 {
				c.kept.IssueIDs = []string{id}
			}
			return c
		}
	}
	for _, c := range m.agentConvs {
		if len(c.kept.IssueIDs) == 1 && c.kept.IssueIDs[0] == id {
			return c
		}
	}
	for _, a := range linked {
		if a.Session != "" {
			return &conversation{kept: agentsession.Session{Session: a.Session, Title: a.Title(), IssueIDs: []string{id}}}
		}
	}
	return &conversation{}
}

// linkedAgentsOf is the agents linked to the issue id, live first.
func (m *Model) linkedAgentsOf(id string, primary *domain.IssueDetail) []agent.Agent {
	var linked []agent.Agent
	// Detail reads its issue again only while it is on screen: elsewhere the
	// surface's own selection is the newer copy, and primary may be Detail's
	// (selectedIssueContext).
	var issue *domain.IssueSummary
	if selection := m.currentSelection(); selection != nil && selection.Issue.ID == id {
		issue = &selection.Issue
	} else if primary != nil && primary.Summary.ID == id {
		issue = &primary.Summary
	}
	switch {
	case m.active == mode.Detail && m.detail.Detail.Summary.ID == id:
		linked = m.detail.LinkedAgents()
	case issue != nil:
		linked = agent.Linked(m.liveAgentsBySession(), m.liveAgentsPolledAt,
			agent.IssueLinks{Labels: issue.Labels, Closed: issue.Status == domain.StatusClosed, UpdatedAt: issue.UpdatedAt})
	}
	return slices.SortedStableFunc(slices.Values(linked), func(a, b agent.Agent) int {
		return agent.Rank(a.Status) - agent.Rank(b.Status)
	})
}

// liveAgentsBySession is the live agents of the last poll by session, nil
// while they are not known.
func (m *Model) liveAgentsBySession() map[string]agent.Agent {
	if !m.liveAgentsKnown {
		return nil
	}
	live := make(map[string]agent.Agent, len(m.liveAgents))
	for _, a := range m.liveAgents {
		if a.Session != "" {
			live[a.Session] = a
		}
	}
	return live
}

// conversationOfAgent is the conversation the agent holds, or a new one on
// it, so a follow-up goes to that agent.
func (m *Model) conversationOfAgent(a agent.Agent) *conversation {
	for _, c := range m.agentConvs {
		if a.Session != "" && c.kept.Session == a.Session {
			c.agent = a
			return c
		}
	}
	return &conversation{agent: a, kept: agentsession.Session{Session: a.Session, Title: a.Title()}}
}

func (m *Model) loadConversations() {
	m.agentConvsLoaded = true
	sessions, err := agentsession.Load(m.services.AgentSessions, m.services.ActiveStorePath, time.Now())
	if err != nil {
		// A file that does not read is not overwritten: it may hold
		// conversations a save would lose.
		m.agentConvsUnreadable = true
		m.logger().Warn("agent sessions not loaded", "error", err)
		return
	}
	slices.SortFunc(sessions, func(a, b agentsession.Session) int { return b.Updated.Compare(a.Updated) })
	m.agentConvs = nil
	for _, s := range sessions {
		m.agentConvs = append(m.agentConvs, &conversation{kept: s})
	}
}

// saveConversations writes the conversations of the store in the background.
// Saves run one at a time, and an older snapshot is never written over a
// newer one (agentsession.Saver).
func (m *Model) saveConversations() tea.Cmd {
	dir, store := m.services.AgentSessions, m.services.ActiveStorePath
	if dir == "" || store == "" || m.agentConvsUnreadable {
		return nil
	}
	m.agentSaveGen++
	gen := m.agentSaveGen
	sessions := make([]agentsession.Session, 0, len(m.agentConvs))
	for _, c := range m.agentConvs {
		s := c.kept
		s.Turns = slices.Clone(s.Turns)
		sessions = append(sessions, s)
	}
	logger, saver := m.logger(), m.agentSaver
	return func() tea.Msg {
		if err := saver.SaveNewest(dir, store, gen, sessions); err != nil {
			logger.Warn("agent sessions not saved", "error", err)
		}
		return nil
	}
}

// commands is the slash commands: the intents of the config.
func (m *Model) commands() []agentwindow.Command {
	var out []agentwindow.Command
	for _, intent := range m.services.Config.Agent.Intents {
		out = append(out, agentwindow.Command{Name: "/" + intent.Name, Help: displaytext.OneLine(intent.Prompt)})
	}
	return out
}

// matchingCommands is the commands the input starts, while it is one word
// that begins with a slash.
func (m *Model) matchingCommands() []agentwindow.Command {
	in := m.agentWin.input
	if m.agentWin.recalled || !strings.HasPrefix(in, "/") || strings.ContainsRune(in, ' ') {
		return nil
	}
	var out []agentwindow.Command
	for _, c := range m.commands() {
		switch {
		case c.Name == in:
			// The name typed in full is the one under the cursor.
			out = append([]agentwindow.Command{c}, out...)
		case strings.HasPrefix(c.Name, in):
			out = append(out, c)
		}
	}
	return out
}

// agentWindowKey takes every key while the window is up. Quit still quits.
func (m Model) agentWindowKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	w := &m.agentWin
	if m.keys.Match(config.ShellContext, config.ShellActionQuit, msg) {
		cmd := m.quit()
		return m, cmd
	}
	// Help opens over the window, as from any surface; Escape there returns
	// to the window.
	if m.keys.Match(config.ShellContext, config.ShellActionHelp, msg) {
		cmd := m.openHelp()
		return m, cmd
	}
	// The answer toast names this key while the window shows another
	// conversation too.
	if m.keys.Match(config.ShellContext, config.ShellActionLaunchAgent, msg) && w.unread != nil {
		cmd := m.openAgentWindow("")
		return m, cmd
	}
	switch {
	case msg.Keystroke() == windowKeyNew:
		cmd := m.pressButton(buttonNew)
		return m, cmd
	case msg.Keystroke() == windowKeySessions:
		cmd := m.pressButton(buttonSessions)
		return m, cmd
	case msg.Keystroke() == windowKeyTerminal:
		cmd := m.pressButton(buttonTerminal)
		return m, cmd
	}
	if w.sessions {
		return m.sessionsKey(msg)
	}
	matches := m.matchingCommands()
	switch msg.Keystroke() {
	case "esc":
		w.visible = false
		return m, nil
	case "enter":
		// With the list up, Enter runs the command under the cursor, once a
		// letter of it is typed: a lone "/" runs nothing.
		if len(matches) > 0 && w.input != "/" {
			w.input = matches[min(w.cmdCursor, len(matches)-1)].Name
		}
		cmd := m.submitAgentInput()
		return m, cmd
	case "tab":
		if len(matches) > 0 {
			w.input = matches[min(w.cmdCursor, len(matches)-1)].Name + " "
			w.cmdCursor = 0
		}
		return m, nil
	case "up":
		if len(matches) > 0 {
			w.cmdCursor = max(w.cmdCursor-1, 0)
		} else if w.histPos > 0 {
			w.histPos--
			w.input, w.recalled = w.history[w.histPos], true
		}
		return m, nil
	case "down":
		if len(matches) > 0 {
			w.cmdCursor = min(w.cmdCursor+1, len(matches)-1)
		} else if w.histPos < len(w.history) {
			w.histPos++
			w.input, w.recalled = "", false
			if w.histPos < len(w.history) {
				w.input, w.recalled = w.history[w.histPos], true
			}
		}
		return m, nil
	case "pgup":
		m.scrollTranscript(agentwindow.TranscriptRows(m.height) / 2)
		return m, nil
	case "pgdown":
		m.scrollTranscript(-agentwindow.TranscriptRows(m.height) / 2)
		return m, nil
	case "alt+e":
		w.mayChange = !w.mayChange
		return m, nil
	case "alt+d":
		if len(w.chips) > 0 {
			w.chips = w.chips[:len(w.chips)-1]
		}
		return m, nil
	case "backspace":
		if r := []rune(w.input); len(r) > 0 {
			w.input = string(r[:len(r)-1])
		}
	case "ctrl+u":
		w.input = ""
	case "ctrl+w":
		trimmed := strings.TrimRight(w.input, " ")
		w.input = trimmed[:strings.LastIndex(trimmed, " ")+1]
	default:
		// The close_agent key may be rebound: the window's own keys come first.
		if m.keys.Match(config.BoardContext, config.BoardActionCloseAgent, msg) {
			cmd := m.pressButton(buttonCloseAgent)
			return m, cmd
		}
		if msg.Text == "" || msg.Mod.Contains(tea.ModAlt) {
			return m, nil
		}
		w.input += msg.Text
	}
	// An edit makes the line the operator's own again.
	w.cmdCursor, w.recalled = 0, false
	return m, nil
}

// agentWindowMouse scrolls the transcript with the wheel, as pgup and pgdown
// do.
func (m Model) agentWindowMouse(msg tea.MouseMsg) Model {
	wheel, ok := msg.(tea.MouseWheelMsg)
	if !ok {
		return m
	}
	switch wheel.Button {
	case tea.MouseWheelUp:
		m.scrollTranscript(3)
	case tea.MouseWheelDown:
		m.scrollTranscript(-3)
	}
	return m
}

// agentWindowPointer lights the button under the pointer, and a press of the
// left button runs it. at is in the screen's coordinates.
func (m *Model) agentWindowPointer(at pointer) tea.Cmd {
	hit := agentwindow.HitTest(m.agentWindowState(), at.X, at.Y)
	m.agentWin.hover = hit + 1
	if hit < 0 || at.act != pointerPress || at.Button != tea.MouseLeft {
		return nil
	}
	return m.pressButton(windowButton(hit))
}

// scrollTranscript moves the transcript by rows, up for a positive count,
// and stops at its first and its last row.
func (m *Model) scrollTranscript(rows int) {
	top := max(agentwindow.TranscriptLines(m.agentWindowState())-agentwindow.TranscriptRows(m.height), 0)
	m.agentWin.scroll = min(max(m.agentWin.scroll+rows, 0), top)
}

// agentWindowPaste types a paste into the prompt, on one line.
func (m *Model) agentWindowPaste(msg tea.PasteMsg) {
	if !m.agentWin.sessions {
		m.agentWin.input += strings.Join(strings.Fields(msg.Content), " ")
	}
}

// showSaved puts the conversation c on screen with the context it was kept
// with: a conversation on one issue has that issue as its selected one, so an
// intent fills its placeholders.
// The issues are read again, scoped, so a closed one takes no link and no
// intent, as on screen (savedIssuesMsg).
func (m *Model) showSaved(c *conversation) tea.Cmd {
	w := &m.agentWin
	w.conv, w.chips, w.primary, w.mayChange, w.wholeBoard = c, nil, nil, c.kept.MayChange, false
	for _, id := range c.kept.IssueIDs {
		w.chips = append(w.chips, contextChip{label: "saved · issue " + displaytext.OneLine(id), issueIDs: []string{id}})
	}
	if len(c.kept.IssueIDs) == 1 {
		w.chips[0].issue = true
		w.primary = &domain.IssueDetail{Summary: domain.IssueSummary{ID: c.kept.IssueIDs[0]}}
	}
	if len(c.kept.IssueIDs) == 0 {
		return nil
	}
	ctx, repo, ids := m.ctx, m.services.Repo, slices.Clone(c.kept.IssueIDs)
	return m.scoped(func() tea.Msg {
		msg := savedIssuesMsg{conv: c, issues: map[string]domain.IssueDetail{}}
		for _, id := range ids {
			if issue, err := repo.Issue(ctx, id); err == nil {
				msg.issues[id] = issue
			}
		}
		return msg
	})
}

// savedIssuesMsg carries the issues of a kept conversation as the store holds
// them now.
type savedIssuesMsg struct {
	conv   *conversation
	issues map[string]domain.IssueDetail
}

// handleSavedIssues marks the closed issues of the conversation on screen,
// and takes the selected one whole, so an intent fills every placeholder.
func (m *Model) handleSavedIssues(msg savedIssuesMsg) {
	w := &m.agentWin
	if w.conv != msg.conv {
		return
	}
	for i := range w.chips {
		if len(w.chips[i].issueIDs) != 1 {
			continue
		}
		if issue, ok := msg.issues[w.chips[i].issueIDs[0]]; ok && issue.Summary.Status == domain.StatusClosed {
			w.chips[i].closed = true
		}
	}
	if w.primary == nil {
		return
	}
	if issue, ok := msg.issues[w.primary.Summary.ID]; ok {
		w.primary = &issue
	}
}

// submitAgentInput runs the prompt line: a slash command, or a prompt to the
// agent of the conversation.
func (m *Model) submitAgentInput() tea.Cmd {
	w := &m.agentWin
	text := strings.TrimSpace(w.input)
	if text == "" {
		return nil
	}
	w.input, w.cmdCursor, w.scroll, w.recalled = "", 0, 0, false
	w.history = append(w.history, text)
	w.histPos = len(w.history)
	if !strings.HasPrefix(text, "/") {
		return m.sendPrompt(text, text, w.mayChange)
	}
	prompt, ok := m.intentPrompt(text)
	if !ok {
		return nil
	}
	return m.sendPrompt(text, prompt, true)
}

// intentPrompt is the prompt of the intent the command line names, its
// placeholders filled from the selected issue and the rest of the line added.
// An intent may change the issues. It adds a note, and reports false, for a
// name no intent has and on a closed issue.
func (m *Model) intentPrompt(line string) (string, bool) {
	name, rest, _ := strings.Cut(strings.TrimPrefix(line, "/"), " ")
	for _, intent := range m.services.Config.Agent.Intents {
		if intent.Name != name {
			continue
		}
		primary := m.agentWin.primaryOf()
		if primary != nil && primary.Summary.Status == domain.StatusClosed {
			m.note("/" + name + " is off: " + displaytext.OneLine(primary.Summary.ID) + " is closed. Ask a question instead.")
			return "", false
		}
		prompt := intent.Prompt
		if primary != nil {
			prompt = launcher.Interpolate(prompt, *primary, m.services.ProjectRoot)
		}
		if rest = strings.TrimSpace(rest); rest != "" {
			prompt += " " + rest
		}
		return prompt, true
	}
	m.note("No command /" + name + ".")
	return "", false
}

// note adds a line of the window to the transcript of the conversation.
func (m *Model) note(text string) {
	m.noteOn(m.agentWin.conv, text)
}

// liveAgentOf is the live agent that holds the conversation, from the last
// poll.
func (m *Model) liveAgentOf(c *conversation) (agent.Agent, bool) {
	for _, a := range m.liveAgents {
		if c.kept.Session != "" && a.Session == c.kept.Session {
			return a, true
		}
		// An agent whose harness has not named its session yet is known by
		// its handle alone.
		if c.kept.Session == "" && c.agent.Ref != "" && a.Ref == c.agent.Ref {
			return a, true
		}
	}
	if c.agent.Ref != "" && !m.liveAgentsKnown {
		return c.agent, true
	}
	return agent.Agent{}, false
}

// The messages of a conversation's work in the background. A start and a
// prompt are unscoped, as every agent start is, and carry the epoch of the
// store they began on; the wait for the answer is scoped.
type (
	conversationStartedMsg struct {
		conv    *conversation
		agent   agent.Agent
		err     error
		linkErr error
		sent    sentPrompt
	}
	conversationPromptedMsg struct {
		conv      *conversation
		agent     agent.Agent
		err       error
		linkErr   error
		stillIdle bool
		sent      sentPrompt
		// resumed is the session the prompt resumed first, or "".
		resumed string
	}
	conversationAnsweredMsg struct {
		conv      *conversation
		agent     agent.Agent
		stoppedOn agent.Status
		reply     string
		err       error
	}
)

// sentPrompt is what a prompt in flight carries back: the store it began on,
// where its conversation is kept, and the selected texts it carried. Only a
// prompt the agent took marks its turn sent, its context delivered and its
// texts carried; one of a store the app left is marked in that store's file.
type sentPrompt struct {
	epoch   int
	dir     string
	store   string
	created time.Time
	texts   []string
	// focus brings the tab of a new agent to the front.
	focus bool
}

// sendPrompt sends prompt to the agent of the window's conversation, shown in
// the transcript as shown: it starts an agent on the first prompt, and sends a
// follow-up to the same agent after that. A busy agent gets nothing.
func (m *Model) sendPrompt(shown, prompt string, mayChange bool) tea.Cmd {
	return m.startPrompt(shown, prompt, mayChange, false)
}

// startPrompt is sendPrompt; with focus, the start of a new agent brings its
// tab to the front.
func (m *Model) startPrompt(shown, prompt string, mayChange, focus bool) tea.Cmd {
	w := &m.agentWin
	c := w.conv
	if c.busy {
		m.note("The agent is still on the last prompt. Wait for its answer.")
		return nil
	}
	live, isLive := m.liveAgentOf(c)
	switch {
	case isLive && (live.Status == agent.Running || live.Status == agent.NeedsYou):
		m.note("Not sent: the agent is " + agent.StatusWord(live.Status) + ". " + windowKeyTerminal + " brings it to the front.")
		return nil
	case !isLive && c.kept.Session != "" && !m.liveAgentsKnown:
		// Until a poll answered, a session not seen may still be open: a
		// resume would open a second tab on it.
		m.note("Not sent: the agents of the project are not known yet. Try again in a few seconds.")
		return nil
	case !isLive && c.kept.Session != "" && m.agentResumes[c.kept.Session]:
		m.note("Not sent: the agent is being resumed.")
		return nil
	}
	now := time.Now()
	c.kept.Turns = append(c.kept.Turns, agentsession.Turn{Role: agentsession.RoleYou, Text: shown, At: now})
	// The switch is kept, not an intent's own permission: the conversation
	// opens again as the operator set it.
	c.kept.MayChange = w.mayChange
	if c.kept.Created.IsZero() {
		c.kept.Created = now
		c.kept.Title = shown
		c.kept.IssueIDs = chipIssueIDs(w.chips)
	}
	c.kept.Updated = now
	c.kept.Revise()
	if !slices.Contains(m.agentConvs, c) {
		m.agentConvs = slices.Insert(m.agentConvs, 0, c)
	}
	host, repo, root := m.services.Agents, m.services.Repo, m.services.ProjectRoot
	full := conversationPrompt(w.chips, prompt, mayChange, !c.kept.ContextSent, w.wholeBoard)
	sent := sentPrompt{epoch: m.storeEpoch, dir: m.services.AgentSessions, store: m.services.ActiveStorePath, created: c.kept.Created, focus: focus}
	for _, chip := range w.chips {
		if chip.text != "" && !chip.sent {
			sent.texts = append(sent.texts, chip.text)
		}
	}
	c.busy = true
	m.agentStarts++
	save := m.saveConversations()

	links := linkTargets(w.chips, mayChange)
	if isLive {
		return batchCmds(save, func() tea.Msg { return promptAgent(host, repo, c, live, full, links, sent) })
	}
	if c.kept.Session != "" {
		session := c.kept.Session
		if m.agentResumes == nil {
			m.agentResumes = make(map[string]bool)
		}
		m.agentResumes[session] = true
		return batchCmds(save, func() tea.Msg {
			resumed, err := host.Resume(context.Background(), root, session)
			if err != nil {
				return conversationPromptedMsg{conv: c, err: fmt.Errorf("resume: %w", err), sent: sent, resumed: session}
			}
			msg := promptAgent(host, repo, c, resumed, full, links, sent)
			msg.resumed = session
			return msg
		})
	}
	return batchCmds(save, func() tea.Msg {
		started, err := host.Start(context.Background(), agent.Spec{Root: root, Prompt: full})
		msg := conversationStartedMsg{conv: c, agent: started, err: err, sent: sent}
		if started.Session != "" {
			msg.linkErr = linkIssues(repo, started.Session, links)
		}
		return msg
	})
}

// delivered marks what the agent took: the context, the last prompt, and the
// selected texts it carried, also in the window when it shows c.
func (m *Model) delivered(c *conversation, sent sentPrompt) {
	markSent(&c.kept)
	c.kept.Revise()
	if m.agentWin.conv != c {
		return
	}
	for i := range m.agentWin.chips {
		if slices.Contains(sent.texts, m.agentWin.chips[i].text) {
			m.agentWin.chips[i].sent = true
		}
	}
}

// markSent marks a kept conversation's context delivered and its last prompt
// sent.
func markSent(s *agentsession.Session) {
	s.ContextSent = true
	for i := len(s.Turns) - 1; i >= 0; i-- {
		if s.Turns[i].Role == agentsession.RoleYou {
			s.Turns[i].Sent = true
			return
		}
	}
}

// keepInLeftStore writes what a start or a prompt of a store the app left
// brought into that store's file: the agent's session, and that the agent
// took the prompt. Back in that store, the conversation goes on with this
// agent, and the window reads the answer it missed.
func keepInLeftStore(sent sentPrompt, session string, took bool, logger *slog.Logger) tea.Cmd {
	if sent.dir == "" || sent.store == "" {
		return nil
	}
	return func() tea.Msg {
		err := agentsession.Amend(sent.dir, sent.store, sent.created, func(s *agentsession.Session) {
			if session != "" {
				s.Session = session
			}
			if took {
				markSent(s)
			}
		})
		if err != nil {
			logger.Warn("agent sessions not saved", "error", err)
		}
		return nil
	}
}

// reportUnseen reports how a prompt's delivery failed in the transcript, and in
// a toast too when the window does not show the conversation: the toast names
// the key that opens it.
func (m *Model) reportUnseen(c *conversation, note, report string, style toaster.Style) tea.Cmd {
	m.noteOn(c, note)
	c.kept.Revise()
	if m.agentWin.visible && m.agentWin.conv == c {
		return nil
	}
	m.agentWin.unread = c
	key := m.keys.DisplayPrimary(config.ShellContext, config.ShellActionLaunchAgent)
	return m.showReport(key+" to read · "+report, style)
}

// chipIssueIDs is the issues of the chips, each once, in chip order.
func chipIssueIDs(chips []contextChip) []string {
	var ids []string
	for _, chip := range chips {
		for _, id := range chip.issueIDs {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// linkTargets is the issues a new agent is linked to: the selected issue for
// a question, every issue in the context for a prompt that may change them.
func linkTargets(chips []contextChip, mayChange bool) []string {
	var ids []string
	for _, chip := range chips {
		if (mayChange || chip.issue) && !chip.closed {
			ids = append(ids, chip.issueIDs...)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

func linkIssues(repo repository.Repository, session string, ids []string) error {
	label, err := agent.LinkLabel(session)
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		if err := repo.UpdateIssue(context.Background(), id, domain.UpdateIssueInput{AddLabels: []string{label}}); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

// promptAgent sends a follow-up, on no store's context, as a start does, and
// links the agent to the issues a prompt that may change them is about.
func promptAgent(host agent.Host, repo repository.Repository, c *conversation, a agent.Agent, prompt string, links []string, sent sentPrompt) conversationPromptedMsg {
	err := host.Prompt(context.Background(), a, prompt)
	msg := conversationPromptedMsg{conv: c, agent: a, err: err, stillIdle: errors.Is(err, agent.ErrStillIdle), sent: sent}
	if err == nil && a.Session != "" && len(links) > 0 {
		msg.linkErr = linkIssues(repo, a.Session, links)
	}
	return msg
}

func waitAndRead(ctx context.Context, host agent.Host, c *conversation, a agent.Agent) tea.Msg {
	stoppedOn, err := host.Wait(ctx, a)
	if err != nil || stoppedOn == agent.NeedsYou {
		return conversationAnsweredMsg{conv: c, agent: a, stoppedOn: stoppedOn, err: err}
	}
	reply, err := host.Read(ctx, a)
	return conversationAnsweredMsg{conv: c, agent: a, stoppedOn: stoppedOn, reply: reply, err: err}
}

// conversationPrompt is the one line the agent gets: the context on the first
// prompt, a selected text no prompt carried yet, what it may do, the request,
// and the status line to end with. The context names the issue selected on
// screen apart from the other issues of the context; wholeBoard says the
// Board shows every open issue, with no filter to list them by.
func conversationPrompt(chips []contextChip, request string, mayChange, first, wholeBoard bool) string {
	var b strings.Builder
	if first {
		b.WriteString("You are asked from taskmgr-ui, the terminal UI of the taskmgr tracker of this project.")
		selected, others := contextIssues(chips)
		if len(selected) > 0 {
			fmt.Fprintf(&b, " The issue selected on screen is taskmgr issue %s.", strings.Join(selected, ", "))
		}
		if len(others) > 0 {
			fmt.Fprintf(&b, " The other issues of the context are %s.", strings.Join(others, ", "))
		}
		if wholeBoard {
			b.WriteString(" The board shows every open issue of the store: taskmgr ready and taskmgr list list them.")
		}
		if len(selected)+len(others) > 0 || wholeBoard {
			b.WriteString(" Read an issue with taskmgr show <id>.")
		}
	}
	for _, chip := range chips {
		if chip.text != "" && !chip.sent {
			fmt.Fprintf(&b, " The operator selected this text on screen: %q.", chip.text)
		}
	}
	if mayChange {
		b.WriteString(" You may change the taskmgr issues and the code to do this.")
	} else {
		b.WriteString(" Answer only: change no issue, no file and no code.")
	}
	fmt.Fprintf(&b, " Request: %s", request)
	b.WriteString(` End your reply with exactly one line of JSON: {"status":"done"|"failed"|"question","summary":"<one sentence>"}.`)
	return strings.TrimSpace(b.String())
}

// contextIssues is the issues of the chips: the selected ones, and the others,
// each once, in chip order.
func contextIssues(chips []contextChip) (selected, others []string) {
	for _, chip := range chips {
		if chip.issue {
			selected = append(selected, chip.issueIDs...)
		}
	}
	for _, id := range chipIssueIDs(chips) {
		if !slices.Contains(selected, id) {
			others = append(others, id)
		}
	}
	return selected, others
}

// handleConversationStarted records the agent a first prompt started, and
// waits for its answer.
// A start or a prompt of the store the operator left is not followed: its
// conversation belongs to that store, and no wait runs on it.
func (m *Model) handleConversationStarted(msg conversationStartedMsg) tea.Cmd {
	m.agentStarts = max(m.agentStarts-1, 0)
	c := msg.conv
	if msg.sent.epoch != m.storeEpoch {
		keep := keepInLeftStore(msg.sent, msg.agent.Session, msg.err == nil && msg.agent.Session != "", m.logger())
		return batchCmds(keep, m.reportLeftStore("start", msg.agent, msg.err, msg.linkErr))
	}
	label := displaytext.OneLine(msg.agent.Title())
	if msg.agent.Session == "" {
		c.busy = false
		err := msg.err
		if err == nil {
			err = errors.New("the agent host reported no session")
		}
		if msg.agent.Ref != "" {
			c.agent = msg.agent
		}
		report := m.reportUnseen(c, fmt.Sprintf("Could not start an agent: %v", err), fmt.Sprintf("Could not start an agent: %v", err), toaster.StyleError)
		return batchCmds(report, m.saveConversations())
	}
	c.agent, c.kept.Session = msg.agent, msg.agent.Session
	c.kept.Revise()
	if msg.linkErr != nil {
		m.logWriteFailure("", msg.linkErr)
		m.noteOn(c, fmt.Sprintf("Not linked to every issue: %v", msg.linkErr))
	}
	added := m.addStartedAgent(msg.agent)
	reload := m.reloadAfterLink(c.kept.IssueIDs...)
	if msg.err != nil {
		c.busy = false
		report := m.reportUnseen(c, fmt.Sprintf("Started %s, but the prompt failed: %v", label, msg.err),
			fmt.Sprintf("%s started, but the prompt failed: %v", label, msg.err), toaster.StyleError)
		return batchCmds(added, reload, report, m.saveConversations())
	}
	m.delivered(c, msg.sent)
	var focus tea.Cmd
	if msg.sent.focus {
		focus = m.focusOneAgent(msg.agent)
	}
	return batchCmds(added, reload, focus, m.saveConversations(), m.waitForConversation(c, msg.agent))
}

// reportLeftStore reports a start or a prompt of a conversation of the store
// the operator left: a store switch drops no report of a start (CODING.md,
// Switching stores). Its answer is not waited for.
func (m *Model) reportLeftStore(what string, a agent.Agent, err, linkErr error) tea.Cmd {
	label := displaytext.OneLine(a.Title())
	if err != nil {
		return m.showToast(fmt.Sprintf("The agent %s in the store you left failed: %v", what, err), toaster.StyleError)
	}
	if linkErr != nil {
		m.logWriteFailure("", linkErr)
		return m.showToast(fmt.Sprintf("%s works in the store you left, but is not linked to every issue: %v", label, linkErr), toaster.StyleError)
	}
	return m.showToast(fmt.Sprintf("%s works in the store you left; its answer is not reported", label), toaster.StyleInfo)
}

// handleConversationPrompted waits for the answer to a follow-up the agent
// took. An agent that took the text and did not start on it has no turn to
// wait for.
func (m *Model) handleConversationPrompted(msg conversationPromptedMsg) tea.Cmd {
	m.agentStarts = max(m.agentStarts-1, 0)
	if msg.resumed != "" {
		delete(m.agentResumes, msg.resumed)
	}
	c := msg.conv
	if msg.sent.epoch != m.storeEpoch {
		keep := keepInLeftStore(msg.sent, "", msg.err == nil, m.logger())
		return batchCmds(keep, m.reportLeftStore("prompt", msg.agent, msg.err, msg.linkErr))
	}
	var added tea.Cmd
	if msg.agent.Ref != "" {
		c.agent = msg.agent
		if msg.resumed != "" {
			added = m.addStartedAgent(msg.agent)
		}
	}
	if msg.linkErr != nil {
		m.logWriteFailure("", msg.linkErr)
		m.noteOn(c, fmt.Sprintf("Not linked to every issue: %v", msg.linkErr))
	}
	label := displaytext.OneLine(c.agent.Title())
	switch {
	case msg.stillIdle:
		c.busy = false
		report := m.reportUnseen(c, "The agent took the text but did not start on it: check its tab ("+windowKeyTerminal+").",
			label+" did not start on the prompt", toaster.StyleWarn)
		return batchCmds(added, report, m.saveConversations())
	case msg.err != nil:
		c.busy = false
		report := m.reportUnseen(c, fmt.Sprintf("Not sent: %v", msg.err), fmt.Sprintf("Not sent to %s: %v", label, msg.err), toaster.StyleError)
		return batchCmds(added, report, m.saveConversations())
	}
	m.delivered(c, msg.sent)
	return batchCmds(added, m.saveConversations(), m.reloadAfterLink(c.kept.IssueIDs...), m.waitForConversation(c, msg.agent))
}

// waitForConversation waits for the agent's turn and reads its answer, on the
// store's context and scoped: a store switch ends the wait and drops the
// answer.
func (m *Model) waitForConversation(c *conversation, a agent.Agent) tea.Cmd {
	ctx, host := m.ctx, m.services.Agents
	return m.scoped(func() tea.Msg { return waitAndRead(ctx, host, c, a) })
}

// handleConversationAnswered puts the answer in the transcript, and reports it
// in a toast when the window does not show the conversation.
func (m *Model) handleConversationAnswered(msg conversationAnsweredMsg) tea.Cmd {
	c := msg.conv
	c.busy = false
	if msg.agent.Ref != "" {
		c.agent = msg.agent
	}
	// The turn ended: the agent is no longer running, though the last poll,
	// or the start, said so.
	if msg.err == nil && msg.stoppedOn != "" {
		c.agent.Status = msg.stoppedOn
		for i := range m.liveAgents {
			if m.liveAgents[i].Session != "" && m.liveAgents[i].Session == c.agent.Session {
				m.liveAgents[i].Status = msg.stoppedOn
			}
		}
	}
	label := displaytext.OneLine(c.agent.Title())
	report, style := label+" answered", toaster.StyleSuccess
	switch {
	case msg.err != nil:
		m.noteOn(c, fmt.Sprintf("No answer: %v", msg.err))
		report, style = fmt.Sprintf("%s did not answer: %v", label, msg.err), toaster.StyleError
	case msg.stoppedOn == agent.NeedsYou:
		m.noteOn(c, "The agent waits for you in its tab: "+windowKeyTerminal+" brings it to the front.")
		report, style = label+" waits for you", toaster.StyleWarn
	default:
		parsed, _ := parseStatusReport(msg.reply)
		c.kept.Turns = append(c.kept.Turns, agentsession.Turn{Role: agentsession.RoleAgent, Text: withoutStatusLine(msg.reply), At: time.Now()})
		report = withSummary(report, parsed.Summary)
		switch parsed.Status {
		case reportFailed:
			style = toaster.StyleError
		case reportQuestion:
			style = toaster.StyleWarn
		}
	}
	c.kept.Updated = time.Now()
	c.kept.Revise()
	cmds := []tea.Cmd{m.saveConversations(), m.pollAgentsAgain(), m.reloadAfterLink(c.kept.IssueIDs...)}
	if !m.agentWin.visible || m.agentWin.conv != c {
		m.agentWin.unread = c
		// The key comes first: a report too long for the box is cut at its
		// end, never the key to read it.
		key := m.keys.DisplayPrimary(config.ShellContext, config.ShellActionLaunchAgent)
		cmds = append(cmds, m.showReport(key+" to read · "+report, style))
	}
	return batchCmds(cmds...)
}

// noteOn adds a note to the transcript of c. It does not revise c: a note
// alone does not make an older copy the newer one (agentsession.Session.Revise).
func (m *Model) noteOn(c *conversation, text string) {
	c.kept.Turns = append(c.kept.Turns, agentsession.Turn{Role: agentsession.RoleNote, Text: text, At: time.Now()})
}

// withoutStatusLine is reply without the JSON status line it ends with, as
// the operator reads it.
func withoutStatusLine(reply string) string {
	lines := strings.Split(strings.TrimRight(displaytext.Lines(reply), "\n "), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if _, ok := parseStatusReport(lines[i]); ok {
			lines = append(lines[:i], lines[i+1:]...)
			break
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// agentWindowState is what the window draws.
func (m Model) agentWindowState() agentwindow.State {
	w := m.agentWin
	s := agentwindow.State{
		Width: m.width, Height: m.height,
		Input: displaytext.OneLine(w.input), MayChange: w.mayChange, Scroll: w.scroll,
		Hint: "Ask anything, or type / for an intent. The agent gets the context above. Answers only, unless alt+e lets it change the issues. " +
			windowKeyTerminal + " continues in a terminal tab.",
		Buttons: m.windowButtons(),
	}
	c := w.conv
	if c == nil {
		c = &conversation{}
	}
	s.Title = "Agent · new conversation"
	if c.kept.Session != "" || c.agent.Ref != "" {
		s.Title = "Agent · " + displaytext.OneLine(c.agent.Title())
		if c.agent.Title() == "" {
			s.Title = "Agent · " + displaytext.OneLine(c.kept.Title)
		}
		switch live, ok := m.liveAgentOf(c); {
		case ok:
			s.Status = live.Status
		case m.liveAgentsKnown:
			s.Status = agent.Gone
		}
	}
	if c.busy {
		s.Status = agent.Running
	}
	for _, chip := range w.chips {
		s.Chips = append(s.Chips, chip.label)
	}
	for _, t := range c.kept.Turns {
		s.Lines = append(s.Lines, agentwindow.Line{Role: t.Role, Text: displaytext.Lines(t.Text)})
	}
	if w.sessions {
		s.Commands = m.sessionRows()
		s.CommandCursor, _ = m.sessionCursor(m.sessionEntries())
		s.ListTitle = "sessions of this project · enter open · " + windowKeyTerminal + " terminal · " +
			m.keys.DisplayPrimary(config.BoardContext, config.BoardActionCloseAgent) + " close or unlink · esc back"
		return s
	}
	s.Commands = m.matchingCommands()
	s.CommandCursor = w.cmdCursor
	return s
}

// sessionRows draws the Sessions list: the status word, then the title and
// the issues. The list says so while it is empty.
func (m Model) sessionRows() []agentwindow.Command {
	entries := m.sessionEntries()
	if len(entries) == 0 {
		return []agentwindow.Command{{Name: "none", Help: "no session in this project yet"}}
	}
	rows := make([]agentwindow.Command, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, agentwindow.Command{Name: agent.StatusWord(m.sessionStatus(e)), Help: displaytext.OneLine(sessionLabel(e))})
	}
	return rows
}

// sessionStatus is the status of an entry of the Sessions list: its agent's,
// or for a kept conversation its live agent's, gone, or no agent at all.
func (m *Model) sessionStatus(e sessionEntry) agent.Status {
	switch {
	case e.agent.Status != "" || e.conv == nil:
		return e.agent.Status
	case e.conv.kept.Session == "" && e.conv.agent.Ref == "":
		return "no agent"
	}
	if live, ok := m.liveAgentOf(e.conv); ok {
		return live.Status
	}
	return agent.Gone
}

// sessionLabel is the title and the issues of an entry of the Sessions list.
func sessionLabel(e sessionEntry) string {
	title, issues := e.agent.Title(), ""
	if e.conv != nil && e.conv.kept.Title != "" {
		title = e.conv.kept.Title
	}
	switch {
	case e.issue != nil:
		issues = e.issue.ID
	case e.conv != nil:
		issues = strings.Join(e.conv.kept.IssueIDs, " ")
	}
	return strings.TrimSpace(title + "  " + issues)
}

// withAgentWindow draws the window over view, in the middle of the screen.
func (m Model) withAgentWindow(view string) string {
	if !m.agentWin.visible || m.showHelp {
		return view
	}
	return overlay.Place(overlay.Config{Width: m.width, Height: m.height, Position: overlay.Center, Halo: true},
		agentwindow.Render(m.agentWindowState()), view)
}

// reloadAfterLink reloads the browse surfaces, and Detail when it shows an
// issue a link label was written to or removed from, on a store that is not
// watched: on a watched one the watch reloads after a write.
func (m *Model) reloadAfterLink(issueIDs ...string) tea.Cmd {
	if m.storeWatched() {
		return nil
	}
	m.markBrowseSurfacesDirty()
	reload := m.maybeAutoRefreshActiveSurfaceCmd()
	if issueID := m.detail.Detail.Summary.ID; slices.Contains(issueIDs, issueID) {
		reload = batchCmds(reload, m.reloadDetailAfterMutationCmd(issueID))
	}
	return reload
}

// The statuses an agent reports on the last line of its answer.
const (
	reportDone     = "done"
	reportFailed   = "failed"
	reportQuestion = "question"
)

// statusReport is the JSON line an agent ends its answer with.
type statusReport struct {
	Status  string `json:"status"`
	Summary string `json:"summary"`
}

func withSummary(head, summary string) string {
	if summary = strings.TrimSpace(summary); summary == "" {
		return head
	}
	return head + ": " + summary
}

// parseStatusReport reads the status line of an answer: the last line that
// is a JSON object with a known status. A fence or backticks around it are
// allowed.
func parseStatusReport(reply string) (statusReport, bool) {
	lines := strings.Split(reply, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.Trim(strings.TrimSpace(lines[i]), "`")
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var report statusReport
		if json.Unmarshal([]byte(line), &report) != nil {
			continue
		}
		switch report.Status {
		case reportDone, reportFailed, reportQuestion:
			return report, true
		}
	}
	return statusReport{}, false
}

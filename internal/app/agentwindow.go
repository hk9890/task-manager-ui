package app

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/ui/agentwindow"
	"github.com/hk9890/task-manager-ui/internal/ui/overlay"
	"github.com/hk9890/task-manager-ui/internal/ui/toaster"
)

// agentWindow is the window over the screen where the operator talks to one
// agent.
type agentWindow struct {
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
	// unread is the conversation whose answer a toast announced: the next
	// alt+i shows it.
	unread *core.Conversation
}

// openAgentWindow opens the agent window on what the screen shows: the
// selected issue, the issues the board's query leaves, the selected agent of
// the Agents tab, and the selected text when one is given.
func (m *Model) openAgentWindow(selected string) tea.Cmd {
	if off := m.agentsOff(); off != "" {
		return m.showToast(off, toaster.StyleWarn)
	}
	m.agentConvs.Take(m.logger(), m.services.ReadConversations())
	w := &m.agentWin
	// Text selected in the window, in an answer, goes to the conversation
	// on screen: the next prompt asks about it.
	if w.visible && w.chat.Conv != nil && selected != "" {
		w.chat.AddText(quotableLine(selected))
		return nil
	}
	// An answer a toast announced comes first: the toast points to this key.
	if selected == "" && w.unread != nil {
		read := m.showSaved(w.unread)
		w.visible, w.sessions, w.unread, w.scroll, w.input = true, false, nil, 0, ""
		return batchCmds(read, m.catchUp(w.chat.Conv))
	}
	shown := m.screenContext(selected)
	// The window hidden on the same context shows the same conversation again.
	if selected == "" && w.chat.Shows(shown) {
		w.visible, w.sessions = true, false
		return m.catchUp(w.chat.Conv)
	}
	w.visible, w.scroll, w.sessions, w.input, w.cmdCursor = true, 0, false, "", 0
	w.chat.Open(&m.agentConvs, shown)
	return batchCmds(m.catchUp(w.chat.Conv), m.join(w.chat.Conv))
}

// catchUp gets the answer c missed, scoped (core.CatchUp).
func (m *Model) catchUp(c *core.Conversation) tea.Cmd {
	return m.awaitAnswer(core.CatchUp(&m.agentState, m.services.Agents, c))
}

// join reads the last answer of the agent of a conversation the window did
// not drive, scoped (core.Join).
func (m *Model) join(c *core.Conversation) tea.Cmd {
	read := core.Join(&m.agentState, m.services.Agents, c)
	if read == nil {
		return nil
	}
	ctx := m.ctx
	return m.scoped(func() tea.Msg { return joinedMsg(read(ctx)) })
}

// screenContext is what the screen shows: on the Agents tab the selected
// agent and its issue; elsewhere the open issues the board's query leaves and
// the selected issue; and the selected text when one is given.
func (m *Model) screenContext(selected string) core.AgentContext {
	shown := core.AgentContext{SelectedText: quotableLine(selected)}
	if m.active == mode.Agents {
		if row, ok := m.agents.SelectedRow(); ok {
			shown.Agent = &row.Agent
			if row.Issue != nil {
				shown.Issue = &domain.IssueDetail{Summary: *row.Issue}
			}
			return shown
		}
	}
	shown.WholeBoard = m.active == mode.Board && !m.board.HasQuery()
	if m.active == mode.Board && m.board.HasQuery() {
		shown.Query = m.board.QueryText()
		shown.QueryIssues, shown.QueryTotal = m.board.ShownOpen(core.ContextIssueLimit)
	}
	if issue, ok := m.selectedIssueContext(); ok {
		shown.LinkedAgents = m.linkedAgentsOf(m.currentSelection().Issue)
		if m.issueClosed(issue.Summary) {
			issue.Summary.Status = domain.StatusClosed
		}
		shown.Issue = &issue
	}
	return shown
}

// linkedAgentsOf is the agents linked to the selected issue. Detail knows the
// links of its issue, comment sessions too. It reads that issue again only
// while it is on screen: elsewhere the link labels name the agents, and issue
// is the copy of the surface's own selection.
func (m *Model) linkedAgentsOf(issue domain.IssueSummary) []agent.Agent {
	if m.active == mode.Detail && m.detail.Detail.Summary.ID == issue.ID {
		return m.detail.LinkedAgents()
	}
	return agent.Linked(m.agentState.BySession(), m.agentState.PolledAt(),
		agent.IssueLinks{Labels: issue.Labels, Closed: issue.Status == domain.StatusClosed, UpdatedAt: issue.UpdatedAt})
}

// openAgentWindowFromBar is the tab line's agent button: the window on what
// the screen shows, as the key opens it.
func (m *Model) openAgentWindowFromBar() tea.Cmd {
	return m.openAgentWindow("")
}

// saveConversations writes the conversations of the store in the background.
func (m *Model) saveConversations() tea.Cmd {
	return inBackground(m.agentConvs.Save(m.logger(), m.services.AgentSessions, m.services.ActiveStorePath))
}

// inBackground is the command that runs write, nil for no write.
func inBackground(write func()) tea.Cmd {
	if write == nil {
		return nil
	}
	return func() tea.Msg {
		write()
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
		w.chat.MayChange = !w.chat.MayChange
		return m, nil
	case "alt+d":
		if chips := w.chat.Chips; len(chips) > 0 {
			w.chat.Chips = chips[:len(chips)-1]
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
// with (core.Chat.ShowKept).
func (m *Model) showSaved(c *core.Conversation) tea.Cmd {
	m.agentWin.chat.ShowKept(c)
	return m.readSavedIssues(c)
}

// readSavedIssues reads the issues of the kept conversation c again, scoped, so
// a closed one takes no link and no intent, as on screen (savedIssuesMsg).
func (m *Model) readSavedIssues(c *core.Conversation) tea.Cmd {
	if len(c.Kept.IssueIDs) == 0 {
		return nil
	}
	ctx, repo, ids := m.ctx, m.services.Repo, slices.Clone(c.Kept.IssueIDs)
	return m.scoped(func() tea.Msg { return savedIssuesMsg{conv: c, issues: core.ReadIssues(ctx, repo, ids)} })
}

// savedIssuesMsg carries the issues of a kept conversation as the store holds
// them now.
type savedIssuesMsg struct {
	conv   *core.Conversation
	issues map[string]domain.IssueDetail
}

// handleSavedIssues gives the issues to the conversation on screen.
func (m *Model) handleSavedIssues(msg savedIssuesMsg) {
	if m.agentWin.chat.Conv == msg.conv {
		m.agentWin.chat.TakeIssues(msg.issues)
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
	request, ok := w.chat.Prompt(m.services, text)
	if !ok {
		return nil
	}
	return m.sendPrompt(request, false)
}

// note adds a line of the window to the transcript of the conversation.
func (m *Model) note(text string) {
	m.agentWin.chat.Conv.Note(text)
}

// The messages of a conversation's work in the background. A prompt is
// unscoped, as every agent start is, and carries the epoch of the store it
// began on; the wait for the answer and the read of a joined agent are scoped.
type (
	promptDeliveredMsg struct {
		delivery core.PromptDelivery
		epoch    int
		// focus brings the tab of a new agent to the front.
		focus bool
	}
	conversationAnsweredMsg core.Answer
	joinedMsg               core.Joined
)

// sendPrompt sends request to the agent of the window's conversation
// (core.Services.PreparePrompt). With focus, the start of a new agent brings its
// tab to the front.
//
// As an agent start, it is unscoped and runs on no store's context: a store
// switch must not stop it half done.
func (m *Model) sendPrompt(request core.PromptRequest, focus bool) tea.Cmd {
	work, ok := m.services.PreparePrompt(m.logger(), &m.agentState, &m.agentConvs, m.agentWin.chat.Conv, request)
	if !ok {
		return nil
	}
	epoch := m.storeEpoch
	return batchCmds(inBackground(work.Save), func() tea.Msg {
		return promptDeliveredMsg{delivery: work.Run(context.Background()), epoch: epoch, focus: focus}
	})
}

// reportUnseen reports how a prompt ended in a toast when the window does not
// show its conversation: the transcript says it already. The toast names the
// key that opens the conversation, first: a report too long for the box is cut
// at its end, never the key to read it.
func (m *Model) reportUnseen(c *core.Conversation, report string, style toaster.Style) tea.Cmd {
	if m.agentWin.visible && m.agentWin.chat.Conv == c {
		return nil
	}
	m.agentWin.unread = c
	key := m.keys.DisplayPrimary(config.ShellContext, config.ShellActionLaunchAgent)
	return m.showReport(key+" to read · "+report, style)
}

// handlePromptDelivered records how a prompt ended, and waits for the answer
// to one the agent took.
// A prompt of the store the operator left is not followed: its conversation
// belongs to that store, and no wait runs on it. Back in that store, it is.
func (m *Model) handlePromptDelivered(msg promptDeliveredMsg) tea.Cmd {
	d := msg.delivery
	if msg.epoch != m.storeEpoch && !m.agentConvs.Rejoin(m.logger(), m.services.ReadConversations(), d) {
		keep := core.ApplyLeftDelivery(m.logger(), &m.agentState, d)
		return batchCmds(inBackground(keep), m.reportLeftStore(d))
	}
	result := core.ApplyDelivery(&m.agentState, d, &m.agentWin.chat)
	if d.LinkErr != nil {
		core.LogWriteFailure(m.logger(), "", d.LinkErr)
	}
	c := d.Conv
	var added, reload tea.Cmd
	if result.Opened {
		added = m.addStartedAgent(d.Agent)
	}
	// A start links its agent also when the prompt failed.
	if result.Outcome == core.PromptTaken || result.Outcome == core.FirstPromptFailed {
		reload = m.reloadAfterLink(c.Kept.IssueIDs...)
	}
	if result.Outcome != core.PromptTaken {
		return batchCmds(added, reload, m.reportFailedDelivery(c, result), m.saveConversations())
	}
	var focus tea.Cmd
	if msg.focus {
		focus = m.focusOneAgent(d.Agent)
	}
	host := m.services.Agents
	wait := m.awaitAnswer(func(ctx context.Context) core.Answer { return core.WaitForAnswer(ctx, host, c, d.Agent) })
	return batchCmds(added, reload, focus, m.saveConversations(), wait)
}

// reportFailedDelivery is reportUnseen for a prompt that has no turn to wait
// for.
func (m *Model) reportFailedDelivery(c *core.Conversation, result core.DeliveryResult) tea.Cmd {
	style := toaster.StyleError
	if result.Outcome == core.PromptNotStartedOn {
		style = toaster.StyleWarn
	}
	return m.reportUnseen(c, result.Report(c), style)
}

// reportLeftStore reports a start or a prompt of a conversation of the store
// the operator left: a store switch drops no report of a start (CODING.md,
// Switching stores).
func (m *Model) reportLeftStore(d core.PromptDelivery) tea.Cmd {
	report, failed := d.ReportLeft()
	style := toaster.StyleInfo
	if failed {
		style = toaster.StyleError
	}
	if d.Err == nil && d.LinkErr != nil {
		core.LogWriteFailure(m.logger(), "", d.LinkErr)
	}
	return m.showToast(report, style)
}

// awaitAnswer runs work, which gets an answer, on the store's context and
// scoped: a store switch ends the wait and drops the answer.
func (m *Model) awaitAnswer(work func(context.Context) core.Answer) tea.Cmd {
	if work == nil {
		return nil
	}
	ctx := m.ctx
	return m.scoped(func() tea.Msg { return conversationAnsweredMsg(work(ctx)) })
}

// handleConversationAnswered puts the answer in the transcript, and reports it
// in a toast when the window does not show the conversation.
func (m *Model) handleConversationAnswered(msg conversationAnsweredMsg) tea.Cmd {
	c := msg.Conv
	parsed := core.ApplyAnswer(&m.agentState, core.Answer(msg))
	style := toaster.StyleSuccess
	switch {
	case msg.Err != nil || parsed.Status == core.ReportFailed:
		style = toaster.StyleError
	case msg.StoppedOn == agent.NeedsYou || parsed.Status == core.ReportQuestion:
		style = toaster.StyleWarn
	}
	return batchCmds(m.saveConversations(), m.pollAgentsAgain(), m.reloadAfterLink(c.Kept.IssueIDs...), m.reportUnseen(c, core.Answer(msg).Report(parsed), style))
}

// agentWindowState is what the window draws.
func (m Model) agentWindowState() agentwindow.State {
	w := m.agentWin
	s := agentwindow.State{
		Width: m.width, Height: m.height,
		Input: displaytext.OneLine(w.input), MayChange: w.chat.MayChange, Scroll: w.scroll,
		Hint: "Ask anything, or type / for an intent. The agent gets the context above. Answers only, unless alt+e lets it change the issues. " +
			windowKeyTerminal + " continues in a terminal tab.",
		Buttons: m.windowButtons(),
	}
	c := w.chat.Conv
	if c == nil {
		c = &core.Conversation{}
	}
	s.Title = "Agent · new conversation"
	if c.Started() {
		s.Title = "Agent · " + displaytext.OneLine(c.Title())
	}
	s.Status = m.agentState.StatusOf(c)
	for _, chip := range w.chat.Chips {
		s.Chips = append(s.Chips, chip.Label)
	}
	for _, t := range c.Kept.Turns {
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
		rows = append(rows, agentwindow.Command{Name: agent.StatusWord(m.agentState.StatusOfEntry(e)), Help: displaytext.OneLine(e.Label())})
	}
	return rows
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

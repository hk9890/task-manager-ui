package app

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	agentwindowmode "github.com/hk9890/task-manager-ui/internal/mode/agentwindow"
	"github.com/hk9890/task-manager-ui/internal/ui/overlay"
	"github.com/hk9890/task-manager-ui/internal/ui/toaster"
)

// openAgentWindow opens the agent window on what the screen shows: the
// selected issue, the issues the board's query leaves, the selected agent of
// the Agents tab, and the selected text when one is given. The window is up at
// once, and the read of the session file brings it what the file holds
// (handleConversationsRead).
func (m *Model) openAgentWindow(selected string) tea.Cmd {
	if off := m.agentsOff(); off != "" {
		return m.showToast(off, toaster.StyleWarn)
	}
	issues := m.putUpAgentWindow(selected)
	return batchCmds(issues, m.readConversations())
}

// putUpAgentWindow puts the window up for openAgentWindow, on a conversation that
// the app holds or on the context of one that the session file can hold. It
// returns the read of the issues of a kept conversation.
func (m *Model) putUpAgentWindow(selected string) tea.Cmd {
	chat := m.agentWin.Chat()
	// Text selected in the window, in an answer, goes to the conversation
	// on screen: the next prompt asks about it.
	if m.agentWin.Visible() && chat.Conv != nil && selected != "" {
		chat.AddText(quotableLine(selected))
		return nil
	}
	// An answer a toast announced comes first: the toast points to this key.
	if unread := m.unreadAnswer; selected == "" && unread != nil {
		m.unreadAnswer = nil
		m.agentWin.OpenKept(unread)
		return m.readSavedIssues(unread)
	}
	shown := m.screenContext(selected)
	// The window hidden on the same context shows the same conversation again.
	if selected == "" && chat.Shows(shown) {
		m.agentWin.Show()
		return nil
	}
	m.agentWin.Open(shown)
	return nil
}

// conversationsReadMsg carries what the session file of the store holds. read
// numbers the reads.
type conversationsReadMsg struct {
	read int
	kept core.KeptConversations
}

// readConversations reads the session file for the window, or for its Sessions
// list, scoped.
func (m *Model) readConversations() tea.Cmd {
	m.agentWin.BeginRead()
	m.conversationReads++
	read, services := m.conversationReads, m.services
	return m.scoped(func() tea.Msg { return conversationsReadMsg{read: read, kept: services.ReadConversations()} })
}

// handleConversationsRead joins what the session file holds to the
// conversations. The window that waited for it gets its conversation, the answer
// that one missed, and then the input that waited. A result with a later read
// behind it is dropped: that one holds what this one does.
func (m *Model) handleConversationsRead(msg conversationsReadMsg) tea.Cmd {
	if msg.read != m.conversationReads {
		return nil
	}
	m.agentConvs.Take(m.logger(), msg.kept)
	if !m.agentWin.Visible() {
		return nil
	}
	held := m.agentWin.EndRead(&m.agentConvs)
	conv := m.agentWin.Chat().Conv
	if m.unreadAnswer == conv {
		// It answered while the window opened on it.
		m.unreadAnswer = nil
	}
	return batchCmds(m.catchUp(conv), m.join(conv), m.replayInput(held))
}

// replayInput hands the window the input that waited for a read, until one of it
// hides the window: the rest was typed at the window, not at the question or the
// surface that is on screen then.
func (m *Model) replayInput(held []tea.Msg) tea.Cmd {
	var cmds []tea.Cmd
	for _, input := range held {
		if !m.agentWin.Visible() {
			break
		}
		switch input := input.(type) {
		case tea.KeyPressMsg:
			cmds = append(cmds, m.agentWindowKey(input))
		case tea.PasteMsg:
			m.agentWin.HandlePaste(input)
		case mode.MouseMsg:
			cmds = append(cmds, m.runWindowRequest(m.agentWin.HandleMouse(input, m.agentWindowShell())))
		}
	}
	return batchCmds(cmds...)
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

// agentWindowShell is what the window works with that is the shell's.
func (m *Model) agentWindowShell() agentwindowmode.ShellState {
	return agentwindowmode.ShellState{
		Services:      m.services,
		Agents:        &m.agentState,
		Conversations: &m.agentConvs,
		Rows:          m.agents.AllRows(),
	}
}

// agentWindowKey takes every key while the window is up. Quit still quits, help
// opens over the window and Escape there returns to it, and launch_agent opens
// the answer a toast announced: the toast names that key. While the window reads,
// that key waits as each other one does, but only for an answer that is there when
// it is pressed: a later one must not take the prompt typed behind the key. The
// window takes every other key.
func (m *Model) agentWindowKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case m.keys.Match(config.ShellContext, config.ShellActionQuit, msg):
		return m.quit()
	case m.keys.Match(config.ShellContext, config.ShellActionHelp, msg):
		return m.openHelp()
	case m.keys.Match(config.ShellContext, config.ShellActionLaunchAgent, msg):
		if m.unreadAnswer != nil && !m.agentWin.Reading() {
			return m.openAgentWindow("")
		}
		if m.unreadAnswer == nil && m.agentWin.Reading() {
			return nil
		}
	}
	return m.runWindowRequest(m.agentWin.HandleKey(msg, m.agentWindowShell()))
}

// agentWindowMouse hands the window a pointer event, in the screen's
// coordinates.
func (m *Model) agentWindowMouse(at pointer) tea.Cmd {
	kind, ok := mouseKind(at)
	if !ok {
		return nil
	}
	event := mode.MouseMsg{Kind: kind, X: at.X, Y: at.Y, At: modelNow()}
	return m.runWindowRequest(m.agentWin.HandleMouse(event, m.agentWindowShell()))
}

// runWindowRequest does what the window asks for with a key or a click.
func (m *Model) runWindowRequest(request tea.Msg) tea.Cmd {
	switch request := request.(type) {
	case agentwindowmode.StepMsg:
		return m.runChatStep(request)
	case agentwindowmode.SessionsOpenedMsg:
		return batchCmds(m.readSessionRows(), m.readConversations())
	case agentwindowmode.SessionShownMsg:
		return m.fillShownSession(request)
	}
	return nil
}

// runChatStep does what a prompt or a button of the window leads to.
func (m *Model) runChatStep(msg agentwindowmode.StepMsg) tea.Cmd {
	switch msg.Step.Kind {
	case core.ChatPrompts:
		return m.sendPrompt(msg.Conv, msg.Step.Prompt)
	case core.ChatFocuses:
		return m.focusOneAgent(msg.Step.Agent)
	case core.ChatResumes:
		return m.resumeAgent(msg.Step.Agent)
	case core.ChatCloses:
		return m.requestAgentClose(msg.Step.Agent)
	case core.ChatUnlinks:
		return m.unlinkGoneAgent(msg.Step.Agent)
	}
	return nil
}

// readSessionRows starts the Agents tab's first read: its rows are the first
// part of the Sessions list.
func (m *Model) readSessionRows() tea.Cmd {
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

// fillShownSession reads what the conversation of a session the operator chose
// in the Sessions list does not hold.
func (m *Model) fillShownSession(msg agentwindowmode.SessionShownMsg) tea.Cmd {
	if !msg.Kept {
		return m.join(msg.Conv)
	}
	return batchCmds(m.readSavedIssues(msg.Conv), m.catchUp(msg.Conv))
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
	if chat := m.agentWin.Chat(); chat.Conv == msg.conv {
		chat.TakeIssues(msg.issues)
	}
}

// The messages of a conversation's work in the background. A prompt is
// unscoped, as every agent start is, and carries the epoch of the store it
// began on; the wait for the answer and the read of a joined agent are scoped.
type (
	promptDeliveredMsg struct {
		delivery core.PromptDelivery
		epoch    int
	}
	conversationAnsweredMsg core.Answer
	joinedMsg               core.Joined
)

// sendPrompt sends request to the agent of conv (core.Services.PreparePrompt).
//
// As an agent start, it is unscoped and runs on no store's context: a store
// switch must not stop it half done.
func (m *Model) sendPrompt(conv *core.Conversation, request core.PromptRequest) tea.Cmd {
	work, ok := m.services.PreparePrompt(m.logger(), &m.agentState, &m.agentConvs, conv, request)
	if !ok {
		return nil
	}
	if work.Save != nil {
		work.Save = m.saves.add(work.Save)
	}
	epoch := m.storeEpoch
	return func() tea.Msg {
		return promptDeliveredMsg{delivery: work.Run(context.Background()), epoch: epoch}
	}
}

// outcomeStyles is the toast of each outcome.
var outcomeStyles = map[core.Outcome]toaster.Style{
	core.OutcomeDone:     toaster.StyleSuccess,
	core.OutcomeGoesOn:   toaster.StyleInfo,
	core.OutcomeNeedsYou: toaster.StyleWarn,
	core.OutcomeFailed:   toaster.StyleError,
}

// report shows a core.FollowUpReport in a toast. One about a conversation shows
// only while the window does not show that conversation: the transcript says it
// already. The toast names the key that opens the conversation, first: a report
// too long for the box is cut at its end, never the key to read it. It wraps, so
// the lines of an error are joined there; the other toast draws each of them.
func (m *Model) report(r core.FollowUp) tea.Cmd {
	style := outcomeStyles[r.Outcome]
	if r.Conv == nil {
		return m.showToast(r.Report, style)
	}
	if m.agentWin.Visible() && m.agentWin.Chat().Conv == r.Conv {
		return nil
	}
	m.unreadAnswer = r.Conv
	key := m.keys.DisplayPrimary(config.ShellContext, config.ShellActionLaunchAgent)
	return m.showReport(key+" to read · "+displaytext.OneLine(r.Report), style)
}

// handlePromptDelivered records how a prompt ended. A prompt of the store the
// operator left is not followed: its conversation belongs to that store, and no
// wait runs on it. Back in that store, it is.
func (m *Model) handlePromptDelivered(msg promptDeliveredMsg) tea.Cmd {
	d := msg.delivery
	if msg.epoch != m.storeEpoch && !m.agentConvs.Rejoin(m.services.ActiveStorePath, d) {
		return m.follow(core.ApplyLeftDelivery(m.logger(), &m.agentState, d))
	}
	return m.follow(m.services.ApplyDelivery(m.logger(), &m.agentState, &m.agentConvs, d, m.agentWin.Chat()))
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

// withAgentWindow draws the window over view, in the middle of the screen.
func (m Model) withAgentWindow(view string) string {
	if !m.agentWin.Visible() || m.showHelp {
		return view
	}
	return overlay.Place(overlay.Config{Width: m.width, Height: m.height, Position: overlay.Center, Halo: true},
		m.agentWin.View(m.agentWindowShell()), view)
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

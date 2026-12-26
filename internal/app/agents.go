package app

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/ui/modal"
	"github.com/hk9890/task-manager-ui/internal/ui/toaster"
)

// armAgentPoll starts the agent poll timer, or returns nil when there is no
// agent host or no background work is wanted. The timer is not scoped: it
// re-arms only from its own handler, so a dropped tick would stop the chain
// for the rest of the session.
func (m Model) armAgentPoll() tea.Cmd {
	if m.services.Agents == nil || m.runtime.DisableAutoRefresh {
		return nil
	}
	return m.scheduleAgentPoll()
}

// pollAgentsCmd asks the agent host for the live agents of the store's
// project. It starts nothing with no store open, without a host or a project
// path to ask about, and while core.AgentState.BeginPoll holds the poll back.
func (m *Model) pollAgentsCmd() tea.Cmd {
	if !m.storeOpen || m.services.AgentsAbsent(m.projectRootMissing, nil) != "" || !m.agentState.BeginPoll(modelNow()) {
		return nil
	}
	ctx, host, root := m.ctx, m.services.Agents, m.services.ProjectRoot
	return m.scoped(func() tea.Msg {
		agents, err := host.List(ctx, root)
		return agentsListedMsg{agents: agents, err: err}
	})
}

// pollAgentsNow is the reload of the Agents tab: it asks the host at once,
// also when the host said a minute ago that the root is no project of its
// own.
func (m *Model) pollAgentsNow() tea.Cmd {
	m.agentState.EndLookupWait()
	return m.pollAgentsCmd()
}

// pollAgentsAgain lists the agents after the app started or closed one: at
// once, or after the poll in flight, whose result is dropped
// (core.AgentState.OutdatePoll).
func (m *Model) pollAgentsAgain() tea.Cmd {
	if m.agentState.OutdatePoll() {
		return nil
	}
	return m.pollAgentsCmd()
}

// applyAgentList takes the listed agents as the live ones, or polls again
// when the list was outdated before it came (core.AgentState.EndPoll). The
// agents can be unknown when the agent window opens, so each poll gets the
// answer its conversation missed.
func (m *Model) applyAgentList(msg agentsListedMsg) tea.Cmd {
	if !m.agentState.EndPoll(m.logger(), m.services.ProjectRoot, msg.agents, msg.err) {
		return m.pollAgentsCmd()
	}
	published := m.publishAgents()
	if !m.agentWin.visible {
		return published
	}
	return batchCmds(published, m.catchUp(m.agentWin.chat.Conv))
}

// publishAgents hands the live agents to Detail and the Agents tab, and their
// statuses to the board, keyed by session. The Agents tab takes the board's
// comment links with them.
func (m *Model) publishAgents() tea.Cmd {
	m.detail.SetLiveAgents(m.agentState.BySession(), m.agentState.PolledAt())
	m.board.SetLiveAgents(m.agentState.StatusBySession())
	return m.scoped(m.agents.SetAgents(m.agentState.Live(), m.agentState.Known(), m.agentState.PolledAt(),
		m.services.AgentsAbsent(m.projectRootMissing, m.agentState.PollErr()), m.board.CommentLinks()))
}

// addStartedAgent puts an agent the app started among the live agents at
// once, and lists them again (core.AgentState.Add).
func (m *Model) addStartedAgent(started agent.Agent) tea.Cmd {
	var publish tea.Cmd
	if m.agentState.Add(started) {
		publish = m.publishAgents()
	}
	return batchCmds(publish, m.pollAgentsAgain())
}

// follow runs the work that follows a change of the agents or of a conversation.
func (m *Model) follow(work []core.FollowUp) tea.Cmd {
	cmds := make([]tea.Cmd, len(work))
	for i, next := range work {
		cmds[i] = m.followUp(next)
	}
	return batchCmds(cmds...)
}

func (m *Model) followUp(next core.FollowUp) tea.Cmd {
	switch next.Kind {
	case core.FollowUpShowAgents:
		return m.publishAgents()
	case core.FollowUpPoll:
		return m.pollAgentsCmd()
	case core.FollowUpReload:
		return m.reloadAfterLink(next.IssueIDs...)
	case core.FollowUpSave:
		return func() tea.Msg {
			next.Save()
			return nil
		}
	case core.FollowUpFocus:
		return m.focusOneAgent(next.Agent)
	case core.FollowUpWait:
		return m.awaitAnswer(next.Wait)
	case core.FollowUpReport:
		return m.report(next)
	}
	return nil
}

// agentsOff says why no agent can start in the store's project, "" when one
// can. It checks the project path again, as launchCmd does.
func (m *Model) agentsOff() string {
	m.projectRootMissing = core.ProjectRootMissing(m.services.ProjectRoot)
	return m.services.AgentsOff(m.projectRootMissing)
}

// selectAgent switches to the Agents tab with the agent of session selected.
// The click on its row in the Details pane asks for it.
func (m *Model) selectAgent(session string) tea.Cmd {
	switchCmd := m.switchToTab(mode.Agents)
	return batchCmds(switchCmd, m.scoped(m.agents.Select(session)))
}

func (m *Model) focusOneAgent(a agent.Agent) tea.Cmd {
	ctx, host := m.ctx, m.services.Agents
	return func() tea.Msg {
		return agentFocusedMsg{err: host.Focus(ctx, a)}
	}
}

// openAgent brings a to the front: a live one at once, a gone one after its
// resume. Enter on its row of the Agents tab asks for it.
func (m *Model) openAgent(a agent.Agent) tea.Cmd {
	if m.services.Agents == nil {
		return m.showToast("No agent host: agents are off", toaster.StyleWarn)
	}
	if a.Status == agent.Gone {
		return m.resumeAgent(a)
	}
	return m.focusOneAgent(a)
}

// resumeAgent reopens the conversation of a gone agent in the store's
// project and brings it to the front. The harness of the new tab takes
// seconds to come up, so an info toast says the resume started, and a second
// resume of the session while one is in flight starts nothing. As a start, it
// is unscoped and runs on no store's context: a store switch must not stop it
// half done, and the host then closes the tab it opened. The host bounds every
// call itself.
func (m *Model) resumeAgent(gone agent.Agent) tea.Cmd {
	label := displaytext.OneLine(gone.Title())
	if !m.agentState.BeginResume(gone.Session) {
		return m.showToast("Already resuming "+label+"…", toaster.StyleInfo)
	}
	host, root, epoch := m.services.Agents, m.services.ProjectRoot, m.storeEpoch
	resume := func() tea.Msg {
		resumed, err := core.ResumeAgent(context.Background(), host, root, gone.Session)
		return agentResumedMsg{epoch: epoch, agent: gone, resumed: resumed, err: err}
	}
	return batchCmds(m.showToast("Resuming "+label+"…", toaster.StyleInfo), resume)
}

// requestAgentClose closes a, asks first, or unlinks it, as
// core.AgentState.CloseStep says.
func (m *Model) requestAgentClose(a agent.Agent) tea.Cmd {
	if m.services.Agents == nil {
		return m.showToast("No agent host: agents are off", toaster.StyleWarn)
	}
	switch m.agentState.CloseStep(a) {
	case core.CloseAgentWaits:
		return m.showToast("Not closed: the agent is being resumed. Try again once it is up.", toaster.StyleWarn)
	case core.CloseAgentUnlinks:
		return m.unlinkGoneAgent(a)
	case core.CloseAgentNow:
		return m.closeAgent(a, false)
	}
	m.agentClose = &a
	return m.openActionModal(modal.Config{
		Title:          "Close agent",
		Message:        displaytext.OneLine(core.CloseAgentQuestion(a)),
		ConfirmText:    "Close",
		ConfirmVariant: modal.ButtonDanger,
	})
}

// openActionModal puts a question in the action modal, sized to the screen.
func (m *Model) openActionModal(config modal.Config) tea.Cmd {
	m.actionModal = modal.NewWithKeys(config, modal.BindingsFromConfig(m.keys))
	m.actionModal.SetSize(m.width, m.height)
	m.showActionModal = true
	return m.actionModal.Init()
}

// confirmAgentClose closes the close question and force-closes the agent it
// was about.
func (m *Model) confirmAgentClose() tea.Cmd {
	a := *m.agentClose
	m.showActionModal = false
	m.agentClose = nil
	return m.closeAgent(a, true)
}

// closeAgent closes a, and then unlinks it (core.CloseAgent).
//
// As a start, it is unscoped and runs on no store's context: a store switch
// between the close and the unlink must not lose the unlink nor the report
// of either. It unlinks in repo, the store the close began on.
func (m *Model) closeAgent(a agent.Agent, force bool) tea.Cmd {
	host, repo, epoch := m.services.Agents, m.services.Repo, m.storeEpoch
	return func() tea.Msg {
		unlinked, err, unlinkErr := core.CloseAgent(context.Background(), host, repo, a, force)
		return agentClosedMsg{epoch: epoch, agent: a, err: err, unlinked: unlinked, unlinkErr: unlinkErr}
	}
}

// unlinkGoneAgent removes the link label of a gone agent from the open
// issues that carry it, so it is no gone row afterwards. As a close, it is
// unscoped and runs on no store's context: a store switch must not leave the
// label on some of them, nor lose the report.
func (m *Model) unlinkGoneAgent(a agent.Agent) tea.Cmd {
	repo, epoch := m.services.Repo, m.storeEpoch
	return func() tea.Msg {
		unlinked, err := core.UnlinkAgent(context.Background(), repo, a.Session)
		return agentUnlinkedMsg{epoch: epoch, agent: a, unlinked: unlinked, err: err}
	}
}

// handleAgentUnlinked reports an unlink of a gone agent. After a store switch
// the surfaces are left alone, as handleAgentClosed leaves them.
func (m *Model) handleAgentUnlinked(msg agentUnlinkedMsg) tea.Cmd {
	active := msg.epoch == m.storeEpoch
	var reload tea.Cmd
	if active && len(msg.unlinked) > 0 {
		reload = m.reloadAfterLink(msg.unlinked...)
	}
	label := displaytext.OneLine(msg.agent.Title())
	if msg.err != nil {
		core.LogWriteFailure(m.logger(), "", msg.err)
		return batchCmds(reload, m.showToast(fmt.Sprintf("Could not unlink %s: %s", label, displaytext.OneLine(msg.err.Error())), toaster.StyleError))
	}
	report := m.showToast("Unlinked "+label, toaster.StyleSuccess)
	if !active {
		return report
	}
	return batchCmds(reload, m.dropAgent(msg.agent), report)
}

// dropAgent takes an agent the app closed and unlinked off the Details pane
// and the Agents tab at once: until the reload lands, its link label would
// draw it gone, and Enter on that row would resume it.
func (m *Model) dropAgent(a agent.Agent) tea.Cmd {
	m.agentState.Drop(a)
	m.detail.DropAgent(a)
	return m.scoped(m.agents.DropAgent(a))
}

// handleAgentClosed reports a close. An agent closed but not unlinked is
// reported as an error: its issue shows it gone. After a store switch the
// close is reported and the surfaces are left alone: they show another
// store.
func (m *Model) handleAgentClosed(msg agentClosedMsg) tea.Cmd {
	active := msg.epoch == m.storeEpoch
	var reload tea.Cmd
	if active && len(msg.unlinked) > 0 {
		reload = m.reloadAfterLink(msg.unlinked...)
	}
	if msg.unlinkErr != nil {
		core.LogWriteFailure(m.logger(), "", msg.unlinkErr)
		var poll tea.Cmd
		if active {
			poll = m.pollAgentsAgain()
		}
		return batchCmds(reload, poll, m.showToast(fmt.Sprintf("Closed %s, but could not unlink it from %s", displaytext.OneLine(msg.agent.Title()), displaytext.OneLine(msg.unlinkErr.Error())), toaster.StyleError))
	}
	if msg.err != nil || !active {
		return batchCmds(reload, m.reportAgentAction("close", "Closed", msg.agent, msg.epoch, msg.err))
	}
	return batchCmds(reload, m.dropAgent(msg.agent), m.reportAgentAction("close", "Closed", msg.agent, msg.epoch, nil))
}

// reportAgentAction reports a resume or a close of a, begun on the store of
// epoch. On success it polls at once when that store is the active one, so
// the Agents group shows the change before the next tick.
func (m *Model) reportAgentAction(verb, past string, a agent.Agent, epoch int, err error) tea.Cmd {
	label := displaytext.OneLine(a.Title())
	if err != nil {
		return m.showToast(fmt.Sprintf("Could not %s %s: %v", verb, label, err), toaster.StyleError)
	}
	report := m.showToast(past+" "+label, toaster.StyleSuccess)
	if epoch != m.storeEpoch {
		return report
	}
	return batchCmds(report, m.pollAgentsAgain())
}

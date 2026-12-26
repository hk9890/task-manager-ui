package app

// The turn of an agent the agent window prompted: the wait for it, the read
// of its answer, what reaches the transcript when either fails, the reload of
// the issue after it, and an answer with no status line.

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

// updateOnly hands m one message and drops the commands it returns.
func updateOnly(m Model, msg tea.Msg) Model {
	next, _ := m.Update(msg)
	return next.(Model)
}

// An agent whose turn stopped to wait for the operator is not read: it has
// not finished. The transcript points to Terminal (alt+t).
func TestAnAgentThatWaitsForYouIsNotRead(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	client.StoppedOn = agent.NeedsYou
	client.Said = `{"status":"done","summary":"stale"}`

	m = pressKey(t, m, "alt+i")
	m = command(t, m, "make the title shorter")

	if got := hostCalls(client, "Read"); len(got) != 0 {
		t.Fatalf("Read calls = %+v, want none", got)
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "The agent waits for you in its tab: Terminal brings it to the front.")
}

// A wait that fails is reported in the transcript, and nothing is read.
func TestAWaitThatFailsIsReported(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	client.WaitErr = errors.New("the turn timed out")

	m = pressKey(t, m, "alt+i")
	m = command(t, m, "make the title shorter")

	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "No answer: the turn timed out")
	if got := hostCalls(client, "Read"); len(got) != 0 {
		t.Errorf("Read calls = %+v, want none", got)
	}
}

// An agent that started but was not linked is reported, and still waited
// on: it works on the issue.
func TestAnAgentThatIsNotLinkedIsReportedAndWaitedOn(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	failing := fakes.NewErrorInjecting(m.services.Repo)
	failing.SetError(fakes.MethodUpdateIssue, errors.New("store locked"))
	m.services.Repo = failing

	m = pressKey(t, m, "alt+i")
	m = command(t, m, "make the title shorter")

	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "Not linked to every issue: tm-1: store locked")
	if got := hostCalls(client, "Wait"); len(got) != 1 {
		t.Errorf("Wait calls = %+v, want one", got)
	}
}

// A follow-up the agent takes but does not start on has no turn: nothing is
// waited on, and the transcript says so.
func TestAFollowUpTheAgentDidNotStartOnIsNotWaitedOn(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	m = pressKey(t, m, "alt+i")
	m = command(t, m, "first")
	client.PromptErr = agent.ErrStillIdle
	before := len(hostCalls(client, "Wait"))

	m = command(t, m, "and then?")

	if got := len(hostCalls(client, "Wait")) - before; got != 0 {
		t.Errorf("the follow-up waited %d times, want none", got)
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "The agent took the text but did not start on it: check its tab (Terminal).")
}

// A follow-up to a running agent is not sent: the transcript points to
// Terminal (alt+t).
func TestAFollowUpToARunningAgentIsNotSent(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	m = pressKey(t, m, "alt+i")
	m = command(t, m, "first")
	running := startedOnTab9()
	running.Status = agent.Running
	m.services.ApplyPoll(m.logger(), &m.agentState, []agent.Agent{running}, nil)

	m = command(t, m, "and then?")

	if got := hostCalls(client, "Prompt"); len(got) != 0 {
		t.Errorf("Prompt calls = %+v, want none to a running agent", got)
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "Not sent: the agent is running. Terminal brings it to the front.")
}

// writingHost is a host whose agent renames tm-1 during its turn.
type writingHost struct {
	*fakes.FakeAgentHost
	repo interface {
		UpdateIssue(context.Context, string, domain.UpdateIssueInput) error
	}
}

func (h writingHost) Wait(ctx context.Context, a agent.Agent) (agent.Status, error) {
	title := "Renamed by the agent"
	if err := h.repo.UpdateIssue(ctx, "tm-1", domain.UpdateIssueInput{Title: &title}); err != nil {
		return "", err
	}
	return h.FakeAgentHost.Wait(ctx, a)
}

// The end of the turn reloads Detail at once, so it shows what the agent
// wrote.
func TestTheEndOfTheTurnReloadsTheIssue(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	m.services.Agents = writingHost{FakeAgentHost: client, repo: m.services.Repo}

	m = pressKey(t, m, "alt+i")
	m = command(t, m, "rename it")
	m = pressKey(t, m, "esc")

	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "Renamed by the agent")
}

// The end of the turn is the agent's status on screen at once: the poll that says
// so is still to come.
func TestTheEndOfTheTurnShowsTheAgentIdleBeforeThePoll(t *testing.T) {
	m, _, _, _ := agentShell(t, runningOnTab3())
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "running  Tab 3")

	conv := &core.Conversation{Kept: agentsession.Session{Session: "s-1"}, Busy: true}
	m = updateOnly(m, m.scoped(func() tea.Msg {
		return conversationAnsweredMsg{Conv: conv, Agent: runningOnTab3(), StoppedOn: agent.Idle, Reply: "Done."}
	})())

	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "idle  Tab 3")
}

// A reply with no status line lands in the transcript whole.
func TestAReplyWithoutAStatusLineLandsWhole(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	client.Said = `Done. {"status": maybe}`

	m = pressKey(t, m, "alt+i")
	m = command(t, m, "go")

	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), `Done. {"status": maybe}`)
}

// On a closed issue the selection menu still offers Ask: a question needs no
// link label.
func TestAskIsOnOnAClosedIssue(t *testing.T) {
	m, _, _, _ := agentShell(t)
	m.detail.Detail.Summary.Status = domain.StatusClosed
	m.copyText = func(string) tea.Cmd { return nil }
	x, y := testui.FindCell(t, testui.View(m), "Ready first")
	m = send(t, m, testui.Click(x, y, tea.MouseLeft))
	m = send(t, m, testui.Drag(x+4, y))
	m = send(t, m, testui.Release(x+4, y))

	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "Ask the agent about it")
	if ask := m.selMenu.entries[1].entry; ask.Disabled {
		t.Errorf("the ask entry %q is off for a closed issue", ask.Label)
	}
}

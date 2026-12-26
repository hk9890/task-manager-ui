package app

// The agents of the agent window: a prompt starts one and links it to the
// issues of the context, Sessions (alt+s) resumes, closes or unlinks the agent of a
// kept conversation, Terminal and Close agent act on the agent on screen, and the
// agent button of the Detail ID line opens the window.

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

// withLinkLabel writes the link label of session on tm-1 and reads Detail
// again, as a start on a store that is not watched does.
func withLinkLabel(t *testing.T, m Model, session string) Model {
	t.Helper()
	if err := m.services.Repo.UpdateIssue(m.ctx, "tm-1", domain.UpdateIssueInput{AddLabels: []string{"agent-session:" + session}}); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	return pressKey(t, m, "alt+r")
}

// withKept keeps sessions as the conversations of the store: the next alt+i
// reads them.
func withKept(t *testing.T, m Model, sessions ...agentsession.Session) Model {
	t.Helper()
	dir := t.TempDir()
	m.services.AgentSessions, m.services.ActiveStorePath = dir, "/stores/demo"
	now := time.Now()
	for i := range sessions {
		sessions[i].Created, sessions[i].Updated = now, now
	}
	if err := agentsession.Save(dir, "/stores/demo", sessions); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	m.agentConvs.LeaveStore()
	return m
}

// keptOn is a kept conversation of session on the issues ids.
func keptOn(session string, ids ...string) agentsession.Session {
	return agentsession.Session{Session: session, Title: "kept " + session, IssueIDs: ids}
}

// command types a line into the agent window and sends it.
func command(t *testing.T, m Model, line string) Model {
	t.Helper()
	m = typeInto(t, m, line)
	return pressKey(t, m, "enter")
}

// submitPrompt presses Enter in the agent window. The work of the prompt, which
// it returns, has not run.
func submitPrompt(t *testing.T, m Model) (Model, tea.Cmd) {
	t.Helper()
	next, work := m.Update(testui.Press("enter"))
	return next.(Model), work
}

// sessionEntries is the Sessions list of the agent window.
func sessionEntries(m Model) []core.SessionEntry {
	return m.agentConvs.SessionEntries(m.agents.AllRows())
}

func hostCalls(client *fakes.FakeAgentHost, methods ...string) []fakes.AgentHostCall {
	var calls []fakes.AgentHostCall
	for _, call := range client.Calls() {
		for _, method := range methods {
			if call.Method == method {
				calls = append(calls, call)
			}
		}
	}
	return calls
}

func startedOnTab9() agent.Agent {
	return agent.Agent{Ref: "demo:home:9", Session: "s-9", Label: "Tab 9", Status: agent.Idle}
}

func startCalls(client *fakes.FakeAgentHost) []agent.Spec {
	var specs []agent.Spec
	for _, call := range client.Calls() {
		if call.Method == "Start" {
			specs = append(specs, call.Spec)
		}
	}
	return specs
}

func labelsOf(t *testing.T, m Model, id string) []string {
	t.Helper()
	issue, err := m.services.Repo.Issue(m.ctx, id)
	if err != nil {
		t.Fatalf("Issue(%s): %v", id, err)
	}
	return issue.Summary.Labels
}

// The agent button of the Detail ID line opens the agent window on the
// issue, as alt+i does.
func TestTheDetailAgentButtonOpensTheAgentWindow(t *testing.T) {
	m, _, _, _ := agentShell(t, runningOnTab3())
	x, y := testui.FindCell(t, testui.Plain(testui.View(m)), "agent alt+i")
	if line := strings.Split(testui.Plain(testui.View(m)), "\n")[y]; !strings.Contains(line, "tm-1") {
		t.Fatalf("fixture: the agent button found on %q, want the ID line of tm-1", line)
	}
	m = send(t, m, testui.Click(x, y, tea.MouseLeft))
	if !m.agentWin.Visible() {
		t.Fatalf("the agent button opened no agent window:\n%s", testui.Plain(testui.View(m)))
	}
	// tm-1 has the agent on Tab 3 linked: the window opens its conversation.
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "Agent · Tab 3", "issue tm-1")
}

// On an issue with no kept conversation, alt+i opens one on the agent linked
// to it, so the next prompt goes to that agent and starts none.
func TestAltIOpensTheConversationOfTheLinkedAgent(t *testing.T) {
	idle := runningOnTab3()
	idle.Status = agent.Idle
	m, client, _, _ := agentShell(t, idle)
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "status?")
	pressKey(t, m, "enter")
	if got := startCalls(client); len(got) != 0 {
		t.Errorf("Start calls = %+v, want none", got)
	}
	if got := hostCalls(client, "Prompt"); len(got) != 1 || got[0].Arg != "demo:home:3" {
		t.Errorf("Prompt calls = %+v, want one to the linked agent on demo:home:3", got)
	}
}

// An agent a prompt starts is in the Agents group after the next poll,
// linked by its label alone: it wrote no comment. The label is not drawn.
func TestAStartedAgentShowsInTheAgentsGroupByItsLabel(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = agent.Agent{Ref: "demo:home:9", Session: "s-9", Label: "Tab 9", Status: agent.Running, Activity: "reading"}

	m = pressKey(t, m, "alt+i")
	m = command(t, m, "hello")
	m = pressKey(t, m, "esc")
	client.Agents = []agent.Agent{client.Started}
	m = send(t, m, agentPollTickMsg{})

	view := testui.Plain(testui.View(m))
	testui.AssertContainsAll(t, view, "Agents", "running  Tab 9")
	if strings.Contains(view, "agent-session:s-9") {
		t.Errorf("Detail draws the link label:\n%s", view)
	}
}

// Enter in Sessions shows a kept conversation; the next prompt resumes its
// gone agent first and then prompts it.
func TestSessionsResumesAGoneAgentOnTheNextPrompt(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Resumed = agent.Agent{Ref: "demo:home:5", Session: "s-gone-0123", Label: "Tab 5", Status: agent.Idle}
	client.Said = "Back again."
	m = withKept(t, m, keptOn("s-gone-0123"))

	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+s")
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "sessions of this project", "kept s-gone-0123")
	m = pressKey(t, m, "enter")
	m = command(t, m, "go on")

	calls := hostCalls(client, "Resume", "Prompt", "Start")
	if len(calls) != 2 || calls[0] != (fakes.AgentHostCall{Method: "Resume", Arg: "s-gone-0123"}) ||
		calls[1].Method != "Prompt" || calls[1].Arg != "demo:home:5" || !strings.Contains(calls[1].Spec.Prompt, "go on") {
		t.Fatalf("calls = %+v, want a resume of s-gone-0123 and then the prompt to demo:home:5", calls)
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "go on", "Back again.")
}

// The close_agent key in Sessions unlinks the conversation of a gone agent:
// its link label leaves the issue, and the host is not asked.
func TestSessionsUnlinksAGoneConversation(t *testing.T) {
	m, client, _, _ := agentShell(t)
	m = withLinkLabel(t, m, "s-gone-0123")
	m = withKept(t, m, keptOn("s-gone-0123", "tm-1"))

	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+s")
	m = pressKey(t, m, "alt+x")

	if got := hostCalls(client, "Close", "Resume"); len(got) != 0 {
		t.Fatalf("the unlink asked the host %+v", got)
	}
	if got := labelsOf(t, m, "tm-1"); len(got) != 0 {
		t.Errorf("labels of tm-1 = %v, want the link label removed", got)
	}
	if !strings.Contains(m.toast.View(), "Unlinked Session s-gone-0") {
		t.Errorf("toast = %q, want the unlink reported", m.toast.View())
	}
}

// The close_agent key in Sessions on a live running agent asks first: no
// closes nothing, yes closes it with force.
func TestSessionsAsksBeforeItClosesARunningAgent(t *testing.T) {
	m, client, _, _ := agentShell(t, runningOnTab3())
	m = withKept(t, m, keptOn("s-1", "tm-1"))

	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+s")
	m = pressKey(t, m, "alt+x")
	if !m.showActionModal || m.agentWin.Visible() {
		t.Fatalf("alt+x on a running agent: question %v, window %v; want the question alone", m.showActionModal, m.agentWin.Visible())
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "Close agent", "Tab 3 is running. Close it anyway?")
	m = pressKey(t, m, "n")
	if m.showActionModal || m.agentClose != nil || len(hostCalls(client, "Close")) != 0 {
		t.Fatalf("no: question up %v, calls %+v", m.showActionModal, client.Calls())
	}

	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+x")
	m = pressKey(t, m, "y")
	want := []fakes.AgentHostCall{{Method: "Close", Arg: "demo:home:3", Force: true}}
	if got := hostCalls(client, "Close"); !reflect.DeepEqual(got, want) {
		t.Fatalf("Close calls = %+v, want %+v", got, want)
	}
}

// Right behind a prompt the last poll still says idle. Each close asks first all
// the same: the host refuses an unforced close of an agent at work.
func TestACloseRightAfterAPromptAsks(t *testing.T) {
	for name, keys := range map[string][]string{
		"window":     {"alt+x"},
		"sessions":   {"alt+s", "alt+x"},
		"agents tab": {"esc", "esc", "shift+tab", "alt+x"},
	} {
		t.Run(name, func(t *testing.T) {
			idle := runningOnTab3()
			idle.Status = agent.Idle
			m, client, _, _ := agentShell(t, idle)
			m = pressKey(t, m, "alt+i")
			m = typeInto(t, m, "status?")
			m, _ = submitPrompt(t, m)

			for _, key := range keys {
				m = pressKey(t, m, key)
			}
			if !m.showActionModal {
				t.Fatalf("the close asked nothing; the host got %+v", hostCalls(client, "Close"))
			}
			testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "Tab 3 is running. Close it anyway?")

			pressKey(t, m, "y")
			want := []fakes.AgentHostCall{{Method: "Close", Arg: "demo:home:3", Force: true}}
			if got := hostCalls(client, "Close"); !reflect.DeepEqual(got, want) {
				t.Errorf("Close calls = %+v, want %+v", got, want)
			}
		})
	}
}

// A key typed right behind the close of a running agent, before any command of the
// close ran, goes to the question and not to the Board under the window.
func TestAKeyBehindCloseAgentAnswersTheQuestion(t *testing.T) {
	for _, key := range []string{"y", "alt+u"} {
		t.Run(key, func(t *testing.T) {
			m, client, _, _ := agentShell(t, runningOnTab3())
			m = withKept(t, m, keptOn("s-1", "tm-1"))
			m = pressKey(t, m, "esc")
			m = pressKey(t, m, "alt+i")
			if m.active != mode.Board || !m.agentWin.Visible() {
				t.Fatalf("fixture: window %v on %q, want it over the Board", m.agentWin.Visible(), m.active)
			}
			m = pressKey(t, m, "alt+s")

			m = updateOnly(m, testui.Press("alt+x"))
			next, answer := m.Update(testui.Press(key))
			m = next.(Model)

			if m.board.HasQuery() || m.pendingEditor != 0 {
				t.Errorf("the Board took the key: query %q, editor pending %v", m.board.QueryText(), m.pendingEditor != 0)
			}
			if key != "y" {
				if !m.showActionModal {
					t.Error("the question is not up")
				}
				return
			}
			applyMessages(t, m, runBatch(answer))
			want := []fakes.AgentHostCall{{Method: "Close", Arg: "demo:home:3", Force: true}}
			if got := hostCalls(client, "Close"); !reflect.DeepEqual(got, want) {
				t.Errorf("Close calls = %+v, want %+v", got, want)
			}
		})
	}
}

// Close agent on an idle agent closes it at once, without force.
func TestCloseClosesAnIdleAgentAtOnce(t *testing.T) {
	idle := agent.Agent{Ref: "demo:home:3", Label: "Tab 3", Status: agent.Idle, Session: "s-1"}
	m, client, _, _ := agentShell(t, idle)
	m = withKept(t, m, keptOn("s-1", "tm-1"))

	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+x")

	if m.showActionModal || m.agentWin.Visible() {
		t.Fatalf("closing an idle agent: question %v, window %v; want neither", m.showActionModal, m.agentWin.Visible())
	}
	want := []fakes.AgentHostCall{{Method: "Close", Arg: "demo:home:3"}}
	if got := hostCalls(client, "Close"); !reflect.DeepEqual(got, want) {
		t.Fatalf("Close calls = %+v, want %+v", got, want)
	}
	if !strings.Contains(m.toast.View(), "Closed Tab 3") {
		t.Errorf("toast = %q, want the close reported", m.toast.View())
	}
}

// Terminal continues the conversation in the agent's tab: it brings a live
// agent to the front, and a failure says so in a toast; it resumes a gone
// session first; and before the first prompt it starts the agent on the
// context and brings its tab to the front.
func TestTerminalContinuesTheConversationInItsTab(t *testing.T) {
	t.Run("live", func(t *testing.T) {
		m, client, _, _ := agentShell(t, runningOnTab3())
		m = withKept(t, m, keptOn("s-1", "tm-1"))
		m = pressKey(t, m, "alt+i")
		m = pressKey(t, m, "alt+t")
		if got := callsOf(client, "Focus"); !reflect.DeepEqual(got, []string{"demo:home:3"}) {
			t.Errorf("Focus calls = %v, want demo:home:3", got)
		}
		if m.toast.Visible() {
			t.Errorf("a focus that worked raised the toast %q", m.toast.View())
		}
	})

	t.Run("refused", func(t *testing.T) {
		m, client, _, _ := agentShell(t, runningOnTab3())
		client.FocusErr = errors.New("no agent at demo:home:3")
		m = withKept(t, m, keptOn("s-1", "tm-1"))
		m = pressKey(t, m, "alt+i")
		m = pressKey(t, m, "alt+t")
		if view := m.toast.View(); !strings.Contains(view, "no agent at demo:home:3") {
			t.Errorf("toast = %q, want the focus error", view)
		}
	})

	t.Run("gone", func(t *testing.T) {
		m, client, _, _ := agentShell(t)
		client.Resumed = agent.Agent{Ref: "demo:home:5", Session: "s-gone-0123", Label: "Tab 5", Status: agent.Idle}
		m = withKept(t, m, keptOn("s-gone-0123", "tm-1"))
		m = pressKey(t, m, "alt+i")
		pressKey(t, m, "alt+t")
		calls := hostCalls(client, "Resume", "Focus", "Start")
		if len(calls) != 2 || calls[0] != (fakes.AgentHostCall{Method: "Resume", Arg: "s-gone-0123"}) ||
			calls[1] != (fakes.AgentHostCall{Method: "Focus", Arg: "demo:home:5"}) {
			t.Errorf("calls = %+v, want a resume of s-gone-0123 and then the focus of demo:home:5", calls)
		}
	})

	t.Run("new", func(t *testing.T) {
		m, client, _, _ := agentShell(t)
		client.Started = startedOnTab9()
		m = pressKey(t, m, "alt+i")
		pressKey(t, m, "alt+t")
		specs := startCalls(client)
		if len(specs) != 1 || !strings.Contains(specs[0].Prompt, "tm-1") ||
			!strings.Contains(specs[0].Prompt, "wait for the operator's instructions") {
			t.Fatalf("starts = %+v, want one start on tm-1 that asks the agent to wait", specs)
		}
		if got := callsOf(client, "Focus"); !reflect.DeepEqual(got, []string{"demo:home:9"}) {
			t.Errorf("Focus calls = %v, want the new agent's tab, demo:home:9", got)
		}
	})
}

// Close agent before the first prompt drops the new conversation: no host
// call, no note, and the window hides.
func TestCloseAgentDropsANewConversation(t *testing.T) {
	m, client, _, _ := agentShell(t)
	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+x")
	if calls := hostCalls(client, "Close", "Start"); len(calls) != 0 {
		t.Errorf("calls = %+v, want none", calls)
	}
	if m.agentWin.Visible() {
		t.Error("the window is still up")
	}
	m = pressKey(t, m, "alt+i")
	if turns := m.agentWin.Chat().Conv.Kept.Turns; len(turns) != 0 {
		t.Errorf("the next window holds %+v, want a new conversation", turns)
	}
}

// On a closed issue the store refuses the link label, so the Details pane
// leaves out a gone agent, as the Agents tab does.
func TestTheDetailsPaneOfAClosedIssueShowsNoGoneAgent(t *testing.T) {
	m, _, _, _ := agentShell(t)
	m = withLinkLabel(t, m, "s-gone-0123")
	m.detail.Detail.Summary.Status = domain.StatusClosed
	if view := testui.Plain(testui.View(m)); strings.Contains(view, "Session s-gone-0") {
		t.Errorf("the Details pane of a closed issue shows the gone agent:\n%s", view)
	}
}

// After a failed poll the live agents are not known: a linked session is not
// drawn gone, and a prompt to a kept conversation resumes nothing: its agent
// may still be open.
func TestAFailedPollReportsNoLinkedAgentGone(t *testing.T) {
	m, client, _, _ := agentShell(t)
	m = withLinkLabel(t, m, "s-gone-0123")
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "gone  Session s-gone-0")
	client.ListErr = errors.New("revier is down")
	m = send(t, m, agentPollTickMsg{})

	if strings.Contains(testui.Plain(testui.View(m)), "gone") {
		t.Errorf("Detail draws a gone agent after a failed poll:\n%s", testui.Plain(testui.View(m)))
	}
	m = withKept(t, m, keptOn("s-gone-0123", "tm-1"))
	m = pressKey(t, m, "alt+i")
	m = command(t, m, "go on")
	if got := hostCalls(client, "Resume", "Prompt", "Start"); len(got) != 0 {
		t.Errorf("calls = %+v, want none while the agents are not known", got)
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "the agents of the project are not known yet")
}

// Close agent unlinks the agent: its link label leaves every open issue that
// carries it, and every other label stays. A closed issue keeps it: the
// store refuses every change to one.
func TestClosingAnAgentRemovesItsLinkLabelFromTheOpenIssues(t *testing.T) {
	idle := agent.Agent{Ref: "demo:home:3", Label: "Tab 3", Status: agent.Idle, Session: "s-3"}
	m, _, _, _ := agentShell(t, idle)
	gw := m.services.Repo.(*fakes.TrackedRepository)
	gw.Memory.Seed(memoryrepo.Issue{ID: "tm-2", Title: "Also linked", Labels: []string{"agent-session:s-3"}})
	gw.Memory.Seed(memoryrepo.Issue{ID: "tm-3", Title: "Done", Status: "closed", Labels: []string{"agent-session:s-3"}})
	if err := m.services.Repo.UpdateIssue(m.ctx, "tm-1", domain.UpdateIssueInput{AddLabels: []string{"backend", "agent-session:s-30"}}); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	m = withLinkLabel(t, m, "s-3")
	m = withKept(t, m, keptOn("s-3", "tm-1"))

	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+x")

	if got, want := labelsOf(t, m, "tm-1"), []string{"backend", "agent-session:s-30"}; !reflect.DeepEqual(got, want) {
		t.Errorf("labels of tm-1 = %v, want %v", got, want)
	}
	if got := labelsOf(t, m, "tm-2"); len(got) != 0 {
		t.Errorf("labels of tm-2 = %v, want none", got)
	}
	if got, want := labelsOf(t, m, "tm-3"), []string{"agent-session:s-3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("labels of the closed tm-3 = %v, want %v", got, want)
	}
	if !strings.Contains(m.toast.View(), "Closed Tab 3") {
		t.Errorf("toast = %q, want the close reported", m.toast.View())
	}
	if strings.Contains(testui.Plain(testui.View(m)), "idle  Tab 3") {
		t.Errorf("Detail still lists the unlinked agent:\n%s", testui.Plain(testui.View(m)))
	}
}

// A close that fails unlinks nothing; a removal that fails says the agent is
// closed but still linked.
func TestAFailedCloseOrUnlinkKeepsTheLinkLabel(t *testing.T) {
	idle := agent.Agent{Ref: "demo:home:3", Label: "Tab 3", Status: agent.Idle, Session: "s-3"}
	m, client, _, _ := agentShell(t, idle)
	m = withLinkLabel(t, m, "s-3")
	m = withKept(t, m, keptOn("s-3", "tm-1"))
	client.CloseErr = errors.New("revier is down")

	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+x")
	if got := labelsOf(t, m, "tm-1"); !reflect.DeepEqual(got, []string{"agent-session:s-3"}) {
		t.Errorf("labels after a failed close = %v, want the link label kept", got)
	}
	if !strings.Contains(m.toast.View(), "Could not close Tab 3") {
		t.Errorf("toast = %q, want the failed close reported", m.toast.View())
	}

	client.CloseErr = nil
	failing := fakes.NewErrorInjecting(m.services.Repo)
	failing.SetError(fakes.MethodUpdateIssue, errors.New("store is locked"))
	m.services.Repo = failing
	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+x")
	if !strings.Contains(m.toast.View(), "Closed Tab 3, but could not unlink it from tm-1: store is locked") {
		t.Errorf("toast = %q, want the failed unlink reported", m.toast.View())
	}
}

// The close question opens on Cancel: Enter alone closes no agent.
func TestEnterOnTheAgentCloseQuestionClosesNothing(t *testing.T) {
	m, client, _, _ := agentShell(t, runningOnTab3())
	m = withKept(t, m, keptOn("s-1", "tm-1"))

	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+x")
	m = pressKey(t, m, "enter")
	if m.showActionModal || m.agentClose != nil || len(hostCalls(client, "Close")) != 0 {
		t.Errorf("enter: question up %v, calls %+v; want it closed and no Close", m.showActionModal, client.Calls())
	}
}

// A click on the row of an agent in the Details pane switches to the Agents
// tab with that agent selected: Enter there brings a live one to the front,
// and resumes a gone one first.
func TestAClickOnAnAgentRowSelectsItOnTheAgentsTab(t *testing.T) {
	click := func(t *testing.T, m Model, text string) Model {
		t.Helper()
		x, y := testui.FindCell(t, testui.Plain(testui.View(m)), text)
		return send(t, m, testui.Click(x, y, tea.MouseLeft))
	}

	t.Run("live", func(t *testing.T) {
		m, client, _, _ := agentShell(t, runningOnTab3(), agent.Agent{Ref: "demo:home:4", Label: "Tab 4", Status: agent.Idle, Session: "s-4"})
		m = click(t, m, "running  Tab 3")
		if m.active != mode.Agents {
			t.Fatalf("the click left the shell on %q, want the Agents tab", m.active)
		}
		if got := hostCalls(client, "Focus", "Resume"); len(got) != 0 {
			t.Fatalf("the click asked the host %+v, want nothing", got)
		}
		m = pressKey(t, m, "enter")
		want := []fakes.AgentHostCall{{Method: "Focus", Arg: "demo:home:3"}}
		if got := hostCalls(client, "Focus", "Resume"); !reflect.DeepEqual(got, want) {
			t.Errorf("calls = %+v, want %+v", got, want)
		}
	})

	t.Run("gone", func(t *testing.T) {
		m, client, _, _ := agentShell(t, agent.Agent{Ref: "demo:home:4", Label: "Tab 4", Status: agent.Idle, Session: "s-4"})
		client.Resumed = agent.Agent{Ref: "demo:home:5", Session: "s-gone-0123", Label: "Tab 5", Status: agent.Idle}
		m = withLinkLabel(t, m, "s-gone-0123")
		m = click(t, m, "gone  Session s-gone-0")
		m = pressKey(t, m, "enter")
		want := []fakes.AgentHostCall{{Method: "Resume", Arg: "s-gone-0123"}, {Method: "Focus", Arg: "demo:home:5"}}
		if got := hostCalls(client, "Resume", "Focus"); !reflect.DeepEqual(got, want) {
			t.Errorf("calls = %+v, want %+v", got, want)
		}
		if !strings.Contains(m.toast.View(), "Resumed Session s-gone-0") {
			t.Errorf("toast = %q, want the resume reported", m.toast.View())
		}
	})
}

// An intent starts an agent without focus, prompted with the intent's prompt
// for the issue, and writes the label of its session on the issue.
func TestAnIntentStartsAnAgentWithoutFocusAndLinksItToTheIssue(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()

	m = pressKey(t, m, "alt+i")
	m = command(t, m, "/review")

	specs := startCalls(client)
	if len(specs) != 1 || specs[0].Root != m.services.ProjectRoot ||
		!strings.Contains(specs[0].Prompt, "Review the work done on taskmgr issue tm-1 and report what is missing.") {
		t.Fatalf("Start calls = %+v, want the review intent on tm-1 in the project", specs)
	}
	if got := hostCalls(client, "Focus"); len(got) != 0 {
		t.Errorf("Focus calls = %+v, want none", got)
	}
	if labels := labelsOf(t, m, "tm-1"); !reflect.DeepEqual(labels, []string{"agent-session:s-9"}) {
		t.Fatalf("labels of tm-1 = %v, want [agent-session:s-9]", labels)
	}
}

// A start that fails, and one that names no session, reach the transcript.
// Neither writes a label nor waits.
func TestAFailedStartIsShownInTheTranscript(t *testing.T) {
	t.Run("start", func(t *testing.T) {
		m, client, _, _ := agentShell(t)
		client.StartErr = errors.New("revier is not running")

		m = pressKey(t, m, "alt+i")
		m = command(t, m, "hello")

		testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "Could not start an agent: revier is not running")
		if labels := labelsOf(t, m, "tm-1"); len(labels) != 0 {
			t.Fatalf("labels of tm-1 = %v, want none", labels)
		}
		if got := hostCalls(client, "Wait", "Read"); len(got) != 0 {
			t.Errorf("calls = %+v, want no wait and no read", got)
		}
		if m.workInFlight() {
			t.Error("the spinner still turns after the start ended")
		}
	})

	t.Run("no session", func(t *testing.T) {
		m, client, _, _ := agentShell(t)
		client.Started = agent.Agent{Ref: "demo:home:9", Label: "Tab 9"}

		m = pressKey(t, m, "alt+i")
		m = command(t, m, "hello")

		testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "Could not start an agent: the agent host reported no session")
		if labels := labelsOf(t, m, "tm-1"); len(labels) != 0 {
			t.Fatalf("labels of tm-1 = %v, want none", labels)
		}
	})
}

// A session the store refuses in a label is not written: the transcript says
// why, and says the prompt failed too.
func TestASessionTheStoreRefusesIsReportedWithTheStartError(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = agent.Agent{Ref: "demo:home:9", Session: "Not A Label", Label: "Tab 9"}
	client.StartErr = errors.New("the focus was refused")

	m = pressKey(t, m, "alt+i")
	m = command(t, m, "hello")

	if labels := labelsOf(t, m, "tm-1"); len(labels) != 0 {
		t.Fatalf("labels of tm-1 = %v, want none", labels)
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "Not linked to every issue", "makes no valid issue label",
		"Started Tab 9, but the prompt failed: the focus was refused")
}

// A link written to an issue Detail does not show reloads the board, not
// Detail.
func TestALinkOnAnotherIssueDoesNotReloadDetail(t *testing.T) {
	m, _, _, _ := agentShell(t)
	c := &core.Conversation{Kept: agentsession.Session{IssueIDs: []string{"tm-other"}}}
	m.handlePromptDelivered(promptDeliveredMsg{epoch: m.storeEpoch, delivery: core.PromptDelivery{Conv: c, Agent: startedOnTab9(), Started: true}})
	if m.detail.IsLoading() {
		t.Fatal("a link on another issue reloaded Detail")
	}
}

// On a store that is not watched the link of a started agent reloads the
// issue at once, so the agent shows on it before its turn ends.
func TestTheLinkOfAStartedAgentReloadsTheIssue(t *testing.T) {
	m, _, _, _ := agentShell(t)
	if m.storeWatched() {
		t.Fatal("fixture store is watched")
	}
	c := &core.Conversation{Kept: agentsession.Session{IssueIDs: []string{"tm-1"}}}
	m.handlePromptDelivered(promptDeliveredMsg{epoch: m.storeEpoch, delivery: core.PromptDelivery{Conv: c, Agent: startedOnTab9(), Started: true}})
	if !m.detail.IsLoading() {
		t.Fatal("the link of a started agent did not reload the issue")
	}
}

func TestTheAgentWindowNeedsAnAgentHost(t *testing.T) {
	m, _, _, _ := agentShell(t)
	m.services.Agents = nil

	m = pressKey(t, m, "alt+i")
	if m.agentWin.Visible() {
		t.Fatal("the agent window opened with no agent host")
	}
	if view := m.toast.View(); !strings.Contains(view, "agents are off") {
		t.Fatalf("toast = %q, want the reason", view)
	}
}

// A start that fails after the agent opened with its session, at the prompt
// or the focus, still links the agent: it is open and may work on the issue.
// It took no prompt, so it is not waited on.
func TestAStartThatFailsAfterTheSessionIsKnownStillLinksTheAgent(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	client.StartErr = errors.New("the prompt was refused")

	m = pressKey(t, m, "alt+i")
	m = command(t, m, "hello")

	if labels := labelsOf(t, m, "tm-1"); !reflect.DeepEqual(labels, []string{"agent-session:s-9"}) {
		t.Fatalf("labels of tm-1 = %v, want [agent-session:s-9]", labels)
	}
	if got := hostCalls(client, "Wait", "Read"); len(got) != 0 {
		t.Fatalf("calls = %+v, want no wait and no read", got)
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "Started Tab 9, but the prompt failed: the prompt was refused")
}

// A started agent's row is idle at once, not gone until the next poll tick:
// the start lists the agents again after its link label is written.
func TestAStartedAgentIsNotDrawnGoneBeforeTheNextPoll(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()

	m = pressKey(t, m, "alt+i")
	m = command(t, m, "hello")
	m = pressKey(t, m, "esc")

	view := testui.Plain(testui.View(m))
	if strings.Contains(view, "gone  Session s-9") {
		t.Errorf("Detail draws the started agent gone:\n%s", view)
	}
	testui.AssertContainsAll(t, view, "idle  Tab 9")
}

// withMissedAnswer is a shell whose store keeps a conversation on tm-1 with no
// answer to its last prompt, and whose host has the answer of the idle agent.
func withMissedAnswer(t *testing.T) (Model, *fakes.FakeAgentHost) {
	t.Helper()
	idle := runningOnTab3()
	idle.Status = agent.Idle
	m, client, _, _ := agentShell(t, idle)
	client.Said = "The answer you missed."
	missed := keptOn("s-1", "tm-1")
	missed.Turns = []agentsession.Turn{{Role: agentsession.RoleYou, Text: "still there?", Sent: true}}
	return withKept(t, m, missed), client
}

func assertMissedAnswerRead(t *testing.T, m Model, client *fakes.FakeAgentHost) {
	t.Helper()
	if got := hostCalls(client, "Read"); len(got) != 1 || got[0].Arg != "demo:home:3" {
		t.Fatalf("Read calls = %+v, want one to demo:home:3", got)
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "still there?", "The answer you missed.")
}

// A conversation whose last prompt has no answer — a store switch ended its
// wait — gets the answer read when the window opens on it and its agent is
// idle.
func TestTheWindowReadsTheAnswerAConversationMissed(t *testing.T) {
	m, client := withMissedAnswer(t)

	m = pressKey(t, m, "alt+i")

	assertMissedAnswerRead(t, m, client)
}

// The window can open before a poll answered. The first poll that does brings
// the missed answer, and no later one reads it again.
func TestAPollBringsTheMissedAnswerToTheOpenWindow(t *testing.T) {
	for name, failedPolls := range map[string]int{"the first poll answers": 0, "the second poll answers": 1} {
		t.Run(name, func(t *testing.T) {
			m, client := withMissedAnswer(t)
			m.agentState.LeaveStore()
			m.publishAgents()
			m = pressKey(t, m, "alt+i")

			client.ListErr = errors.New("revier list: exit status 1")
			for range failedPolls {
				m = send(t, m, agentPollTickMsg{})
			}
			if got := hostCalls(client, "Read"); len(got) != 0 {
				t.Fatalf("Read calls = %+v while the agents are not known, want none", got)
			}

			client.ListErr = nil
			m = send(t, m, agentPollTickMsg{})
			assertMissedAnswerRead(t, m, client)
			m = send(t, m, agentPollTickMsg{})
			assertMissedAnswerRead(t, m, client)
		})
	}
}

// A hidden window reads nothing: the next open of it does.
func TestAPollBringsNoMissedAnswerToAHiddenWindow(t *testing.T) {
	m, client := withMissedAnswer(t)
	m.agentState.LeaveStore()
	m.publishAgents()
	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "esc")

	m = send(t, m, agentPollTickMsg{})
	if got := hostCalls(client, "Read"); len(got) != 0 {
		t.Fatalf("Read calls = %+v with the window hidden, want none", got)
	}
	m = pressKey(t, m, "alt+i")
	assertMissedAnswerRead(t, m, client)
}

// A conversation Sessions opens again knows which of its issues are closed:
// an intent on a closed one is refused, as on screen.
func TestAReopenedConversationRefusesAnIntentOnAClosedIssue(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	if err := m.services.Repo.CloseIssue(m.ctx, "tm-1", domain.CloseIssueInput{Reason: "done"}); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	m = withKept(t, m, keptOn("s-gone", "tm-1"))
	m = pressKey(t, m, "esc")
	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+n")
	m = pressKey(t, m, "alt+s")
	m = pressKey(t, m, "enter")
	m = command(t, m, "/implement")

	if got := startCalls(client); len(got) != 0 {
		t.Errorf("Start calls = %+v, want none on a closed issue", got)
	}
	if got := hostCalls(client, "Resume", "Prompt"); len(got) != 0 {
		t.Errorf("calls = %+v, want none on a closed issue", got)
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "is closed")
}

// The help key opens help over the window; Escape returns to the window.
func TestHelpOpensOverTheAgentWindow(t *testing.T) {
	m, _, _, _ := agentShell(t)
	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+h")
	if !m.showHelp || strings.Contains(testui.Plain(testui.View(m)), "Agent · ") {
		t.Fatalf("help %v, window drawn over help:\n%s", m.showHelp, testui.Plain(testui.View(m)))
	}
	m = pressKey(t, m, "esc")
	if m.showHelp || !m.agentWin.Visible() {
		t.Errorf("after esc: help %v, window %v; want the window back", m.showHelp, m.agentWin.Visible())
	}
}

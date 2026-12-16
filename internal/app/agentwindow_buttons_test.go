package app

// The agent window's buttons: Sessions lists the sessions of the project, the
// ones only an issue's link label knows included; a click runs a button as its
// key does; the window opens on the live agent linked to the issue, from the
// Board too; and an agent the window did not drive shows its last answer.

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

// Sessions lists the agents linked to an issue, a gone one that no kept
// conversation holds included, and Terminal on its row resumes it in a tab.
func TestSessionsListsTheSessionsLinkedToAnIssue(t *testing.T) {
	m, client, _, _ := agentShell(t, runningOnTab3())
	client.Resumed = agent.Agent{Ref: "demo:home:5", Session: "s-gone-0123", Label: "Tab 5", Status: agent.Idle}
	m = withLinkLabel(t, m, "s-1")
	m = withLinkLabel(t, m, "s-gone-0123")
	m = send(t, m, agentPollTickMsg{})

	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+s")
	testui.AssertContainsAll(t, plainShell(m), "sessions of this project", "running", "Tab 3", "gone", "Session s-gone-0")

	m = pressKey(t, m, "down")
	pressKey(t, m, "alt+t")
	want := []fakes.AgentHostCall{{Method: "Resume", Arg: "s-gone-0123"}, {Method: "Focus", Arg: "demo:home:5"}}
	if got := hostCalls(client, "Resume", "Focus"); !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %+v, want %+v", got, want)
	}
}

// A click on a button runs it as its key does: Sessions opens the list.
func TestAClickOnAButtonRunsIt(t *testing.T) {
	m, _, _, _ := agentShell(t)
	m = pressKey(t, m, "alt+i")
	x, y := testui.FindCell(t, testui.View(m), "Sessions alt+s")
	m = send(t, m, testui.Click(x+1, y, tea.MouseLeft))
	if !m.agentWin.sessions {
		t.Fatalf("a click on Sessions did not open the list:\n%s", plainShell(m))
	}
}

// On the Board, the window opens on the live agent linked to the selected
// issue, before an older conversation kept on it.
func TestTheBoardOpensTheWindowOnTheLiveLinkedAgent(t *testing.T) {
	m, _, _, _ := agentShell(t, runningOnTab3())
	m = withKept(t, m, keptOn("s-old", "tm-1"))
	m = withLinkLabel(t, m, "s-1")
	m = send(t, m, agentPollTickMsg{})
	m = pressKey(t, m, "esc")
	if m.active != mode.Board {
		t.Fatalf("fixture is on %q, want the Board", m.active)
	}

	m = pressKey(t, m, "alt+i")
	if got := m.agentWin.conv.kept.Session; got != "s-1" {
		t.Errorf("the window opened on session %q, want the live linked agent s-1", got)
	}
}

// An agent the window did not drive shows its last answer, read once, and a
// note that the earlier history is in its tab.
func TestTheWindowShowsTheLastAnswerOfAnAgentItDidNotDrive(t *testing.T) {
	m, client := agentsTab(t)
	client.Said = "I renamed the column.\n{\"status\":\"done\",\"summary\":\"renamed\"}"
	m = pressKey(t, m, "down")
	before := len(callsOf(client, "Read"))
	m = pressKey(t, m, "alt+i")

	if got := callsOf(client, "Read")[before:]; !reflect.DeepEqual(got, []string{"demo:home:4"}) {
		t.Errorf("the window read %v, want one read of demo:home:4", got)
	}
	testui.AssertContainsAll(t, plainShell(m), "I renamed the column.", "earlier history", "alt+t opens it")
}

// Ask the agent about it is off while the last poll says the host fails: the
// window could start no agent.
func TestAskIsOffWhileTheAgentHostFails(t *testing.T) {
	m, _, _, _ := agentShell(t)
	m.agentPollErr = errors.New("revier is not installed")
	for _, action := range m.selectionActions("some text") {
		if action.entry.Label == "Ask the agent about it" && !action.entry.Disabled {
			t.Error("Ask is on while the agent host fails")
		}
	}
}

// Enter in Sessions on a linked agent that no kept conversation holds puts the
// window on it, with its issue, and reads its last answer once.
func TestSessionsShowsALinkedAgentWithNoKeptConversation(t *testing.T) {
	m, client, _, _ := agentShell(t, runningOnTab3())
	client.Said = "The last answer."
	m = withLinkLabel(t, m, "s-1")
	m = send(t, m, agentPollTickMsg{})
	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+n")
	m = pressKey(t, m, "alt+s")
	before := len(callsOf(client, "Read"))
	m = pressKey(t, m, "enter")

	if got := m.agentWin.conv.kept.Session; got != "s-1" {
		t.Errorf("the window is on session %q, want s-1", got)
	}
	if got := callsOf(client, "Read")[before:]; !reflect.DeepEqual(got, []string{"demo:home:3"}) {
		t.Errorf("the window read %v, want one read of demo:home:3", got)
	}
	testui.AssertContainsAll(t, plainShell(m), "issue tm-1", "The last answer.")
}

// A live agent whose harness named no session yet is listed and continued in
// its tab by its handle: no panic, one focus.
func TestTerminalOnAnAgentWithNoSessionYetFocusesIt(t *testing.T) {
	m, client, _, _ := agentShell(t, agent.Agent{Ref: "demo:home:6", Label: "Tab 6", Status: agent.Idle})
	m = send(t, m, agentPollTickMsg{})
	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+s")
	testui.AssertContainsAll(t, plainShell(m), "Tab 6")
	pressKey(t, m, "alt+t")
	if got := callsOf(client, "Focus"); !reflect.DeepEqual(got, []string{"demo:home:6"}) {
		t.Errorf("Focus calls = %v, want demo:home:6", got)
	}
}

// Terminal on a conversation whose agent the last poll no longer lists
// resumes its session, never focuses the closed tab.
func TestTerminalResumesAConversationWhoseAgentEnded(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	client.Resumed = agent.Agent{Ref: "demo:home:5", Session: "s-9", Label: "Tab 5", Status: agent.Idle}
	m = pressKey(t, m, "alt+i")
	m = command(t, m, "why?")
	m = updateOnly(m, agentsListedMsg{})

	pressKey(t, m, "alt+t")
	want := []fakes.AgentHostCall{{Method: "Resume", Arg: "s-9"}, {Method: "Focus", Arg: "demo:home:5"}}
	if got := hostCalls(client, "Resume", "Focus"); !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %+v, want %+v", got, want)
	}
}

// Close agent on a gone conversation unlinks it: the label leaves the issue,
// the host is not asked, and the window hides.
func TestCloseAgentUnlinksAGoneConversation(t *testing.T) {
	m, client, _, _ := agentShell(t)
	m = withLinkLabel(t, m, "s-gone-0123")
	m = withKept(t, m, keptOn("s-gone-0123", "tm-1"))
	m = send(t, m, agentPollTickMsg{})
	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+x")

	if got := hostCalls(client, "Close", "Resume"); len(got) != 0 {
		t.Errorf("the unlink asked the host %+v", got)
	}
	if labels := labelsIn(t, m.services.Repo, "tm-1"); len(labels) != 0 {
		t.Errorf("labels = %v, want the link label gone", labels)
	}
	if m.agentWin.visible {
		t.Error("the window is still up")
	}
}

// Enter on an intent typed in full runs it, though a longer intent starts
// with its name and comes first in the config.
func TestEnterRunsTheIntentTypedInFull(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	m.services.Config.Agent.Intents = []config.Intent{
		{Name: "review-all", Prompt: "Review every issue."},
		{Name: "review", Prompt: "Review {{issue.id}} only."},
	}
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "/review")
	pressKey(t, m, "enter")
	specs := startCalls(client)
	if len(specs) != 1 || !strings.Contains(specs[0].Prompt, "Review tm-1 only.") {
		t.Fatalf("starts = %+v, want the review intent", specs)
	}
}

// Terminal before the first prompt follows the switch, answers only by
// default, and takes the line typed as the request.
func TestTerminalStartsUnderTheSwitchWithTheLineTyped(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "rename the column")
	pressKey(t, m, "alt+t")
	specs := startCalls(client)
	if len(specs) != 1 || !strings.Contains(specs[0].Prompt, "rename the column") ||
		!strings.Contains(specs[0].Prompt, "Answer only") || strings.Contains(specs[0].Prompt, "wait for the operator") {
		t.Fatalf("starts = %+v, want one answers-only start with the typed line", specs)
	}
}

// Until the agents of the project are known, Terminal resumes nothing: a
// session not seen may still be open in a tab.
func TestTerminalWaitsUntilTheAgentsAreKnown(t *testing.T) {
	m, client, _, _ := agentShell(t)
	m = withKept(t, m, keptOn("s-gone-0123", "tm-1"))
	m.liveAgentsKnown = false
	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+t")
	if got := hostCalls(client, "Resume", "Focus", "Start"); len(got) != 0 {
		t.Errorf("calls = %+v, want none while the agents are not known", got)
	}
	testui.AssertContainsAll(t, plainShell(m), "the agents of the project are not known yet")
}

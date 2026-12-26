package app

// The read of the session file runs as a command: the window and its Sessions list
// are up before it lands, what is typed meanwhile is not lost, and the poll, the
// delivery of a prompt and a store switch may each come before it.

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

// pressBeforeTheRead presses name, and returns the read of the session file that
// it starts, which has not landed.
func pressBeforeTheRead(t *testing.T, m Model, name string) (Model, tea.Msg) {
	t.Helper()
	next, cmd := m.Update(testui.Press(name))
	m = next.(Model)
	var read tea.Msg
	for _, msg := range runBatch(cmd) {
		if _, ok := unscoped(msg).(conversationsReadMsg); ok {
			read = msg
			continue
		}
		m = send(t, m, msg)
	}
	if read == nil {
		t.Fatalf("%q read no session file", name)
	}
	return m, read
}

// idleOnTab3 is the agent of the conversation that withIdleKept keeps.
func idleOnTab3() agent.Agent {
	idle := runningOnTab3()
	idle.Status = agent.Idle
	return idle
}

// withIdleKept is a shell in Detail on tm-1 whose store keeps a conversation on
// tm-1 with the idle agent on Tab 3.
func withIdleKept(t *testing.T) (Model, *fakes.FakeAgentHost) {
	t.Helper()
	m, client, _, _ := agentShell(t, idleOnTab3())
	kept := keptOn("s-1", "tm-1")
	kept.Turns = []agentsession.Turn{{Role: agentsession.RoleYou, Text: "asked before"}, {Role: agentsession.RoleAgent, Text: "answered before"}}
	return withKept(t, m, kept), client
}

// The window is up before the read lands, and says that it reads. A prompt typed
// and sent meanwhile goes to the kept conversation once, and the line typed behind
// it stays in the prompt line.
func TestAPromptTypedBeforeTheReadGoesToTheKeptConversation(t *testing.T) {
	m, client := withIdleKept(t)
	m, read := pressBeforeTheRead(t, m, "alt+i")
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "issue tm-1", "reading…")
	if !m.workInFlight() {
		t.Error("the spinner does not turn during the read")
	}

	m = typeInto(t, m, "typed at once")
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "typed at once")
	m = pressKey(t, m, "enter")
	m = typeInto(t, m, "the next line")
	if got := hostCalls(client, "Start", "Prompt"); len(got) != 0 {
		t.Fatalf("calls = %+v before the read, want none", got)
	}

	m = send(t, m, read)
	if got := hostCalls(client, "Start", "Prompt"); len(got) != 1 || got[0].Method != "Prompt" || got[0].Arg != "demo:home:3" || !strings.Contains(got[0].Spec.Prompt, "typed at once") {
		t.Fatalf("calls = %+v, want one prompt to the agent of the kept conversation", got)
	}
	view := testui.Plain(testui.View(m))
	testui.AssertContainsAll(t, view, "asked before", "typed at once", "the next line")
	testui.AssertNotContainsAny(t, view, "reading…")
	if m.workInFlight() {
		t.Error("the spinner turns after the read")
	}
	if kept := keptConversation(t, m); kept.Session != "s-1" || len(kept.Turns) != 4 {
		t.Errorf("kept = %+v, want the two turns of before, the prompt and its answer", kept)
	}
}

// The poll that makes the agents known can land before the read. The missed answer
// is read all the same, once.
func TestAPollBeforeTheReadLosesNoMissedAnswer(t *testing.T) {
	m, client := withMissedAnswer(t)
	m.agentState.LeaveStore()
	m.publishAgents()
	m, read := pressBeforeTheRead(t, m, "alt+i")

	m = send(t, m, agentPollTickMsg{})
	if got := hostCalls(client, "Read"); len(got) != 0 {
		t.Fatalf("Read calls = %+v before the conversation is known, want none", got)
	}
	m = send(t, m, read)
	assertMissedAnswerRead(t, m, client)
	m = send(t, m, agentPollTickMsg{})
	assertMissedAnswerRead(t, m, client)
}

// A read of the store that was left brings nothing into the store that is open.
func TestAReadOfAStoreLeftIsDropped(t *testing.T) {
	m, _ := withIdleKept(t)
	m, read := pressBeforeTheRead(t, m, "alt+i")
	switchToOtherStore(t, &m)

	m = send(t, m, read)
	if entries := sessionEntries(m); len(entries) != 0 || m.agentWin.Visible() {
		t.Errorf("the other store lists %+v, window up %v; want nothing", entries, m.agentWin.Visible())
	}
}

// Back in the store of a start, the window opens, and the start ends before the
// read lands: the window is on the conversation of the start, with its answer.
func TestAStartThatEndsBeforeTheReadIsInTheWindow(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started, client.Said = startedOnTab9(), "the answer"
	m = pressKey(t, withKept(t, m), "alt+i")
	demo := m.services
	m = typeInto(t, m, "hello")
	m, start := submitPrompt(t, m)
	started := runBatch(start)

	switchToOtherStore(t, &m)
	m.bindStore(demo)
	m = applyMessages(t, m, runBatch(m.board.Init()))
	m, read := pressBeforeTheRead(t, m, "alt+i")
	m = applyMessages(t, m, started)
	m = send(t, m, read)

	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "hello", "the answer")
	if entries := sessionEntries(m); len(entries) != 1 || entries[0].Conv != m.agentWin.Chat().Conv {
		t.Errorf("sessions = %+v, want the conversation of the window alone", entries)
	}
	if m.unreadAnswer != nil {
		t.Error("the answer that the window shows is still unread")
	}
	if kept := keptConversation(t, m); kept.Session != "s-9" || len(kept.Turns) != 2 {
		t.Errorf("kept = %+v, want the session, the prompt and its answer", kept)
	}
}

// The Sessions list is up before the read lands. The keys typed meanwhile act on
// the list with the kept conversations.
func TestTheSessionsListTakesTheKeysTypedBeforeTheRead(t *testing.T) {
	m, _ := withIdleKept(t)
	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+n")
	m, read := pressBeforeTheRead(t, m, "alt+s")
	view := testui.Plain(testui.View(m))
	testui.AssertContainsAll(t, view, "sessions of this project", "reading…")
	testui.AssertNotContainsAny(t, view, "kept s-1")

	m = pressKey(t, m, "enter")
	m = send(t, m, read)
	if got := m.agentWin.Chat().Conv.Kept.Session; got != "s-1" {
		t.Errorf("the window is on session %q, want s-1, the first of the list", got)
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "answered before")
}

// Escape needs no read. The window that opens again waits for its own read, and
// the older one changes nothing when it lands late.
func TestEscapeHidesTheWindowDuringTheRead(t *testing.T) {
	m, _ := withIdleKept(t)
	m, first := pressBeforeTheRead(t, m, "alt+i")
	if m = pressKey(t, m, "esc"); m.agentWin.Visible() || m.active != mode.Detail {
		t.Fatalf("Escape: window %v on %q, want it hidden on Detail", m.agentWin.Visible(), m.active)
	}

	m, second := pressBeforeTheRead(t, m, "alt+i")
	m = send(t, m, first)
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "reading…")
	m = send(t, m, second)
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "answered before")
}

// Escape behind a prompt waits for it: the prompt goes, and then the window hides.
func TestEscapeBehindAPromptLosesNoPrompt(t *testing.T) {
	m, client := withIdleKept(t)
	m, read := pressBeforeTheRead(t, m, "alt+i")
	m = command(t, m, "fire and forget")
	m = pressKey(t, m, "esc")
	m = send(t, m, read)

	if got := hostCalls(client, "Prompt"); len(got) != 1 {
		t.Errorf("Prompt calls = %+v, want one", got)
	}
	if m.agentWin.Visible() {
		t.Error("the window is up after Escape")
	}
}

// A yes typed before the question of a close is on screen does not answer it.
func TestAKeyTypedBeforeTheCloseQuestionDoesNotAnswerIt(t *testing.T) {
	m, client, _, _ := agentShell(t, runningOnTab3())
	m = withKept(t, m, keptOn("s-1", "tm-1"))
	m, read := pressBeforeTheRead(t, m, "alt+i")
	for _, key := range []string{"alt+x", "y"} {
		m = pressKey(t, m, key)
	}
	m = send(t, m, read)

	if !m.showActionModal || len(hostCalls(client, "Close")) != 0 {
		t.Errorf("question up %v, Close calls %+v; want the question without an answer", m.showActionModal, hostCalls(client, "Close"))
	}
}

// The key of an answer toast, typed behind a prompt that waits for the read, opens
// the conversation that answered after that prompt went to its own.
func TestTheKeyOfAnAnswerWaitsBehindAPrompt(t *testing.T) {
	m, client := withIdleKept(t)
	m, read := pressBeforeTheRead(t, m, "alt+i")
	m = command(t, m, "for the kept one")
	answered := m.agentConvs.OfAgent(startedOnTab9())
	m.unreadAnswer = answered
	m = pressKey(t, m, "alt+i")
	m = send(t, m, read)

	if got := callsOf(client, "Prompt"); !slices.Equal(got, []string{"demo:home:3"}) {
		t.Errorf("Prompt calls = %v, want one to demo:home:3", got)
	}
	if m.agentWin.Chat().Conv != answered {
		t.Errorf("the window is on %q, want the conversation that answered", m.agentWin.Chat().Conv.Title())
	}
}

// An entry of the selection menu does not overtake a prompt that waits for the
// read: the prompt goes to its conversation, and no entry hides the window first.
func TestTheSelectionMenuWaitsForTheRead(t *testing.T) {
	for _, entry := range []string{"Ask the agent", "Search the store", "Quote in a comment"} {
		t.Run(entry, func(t *testing.T) {
			m, client := withIdleKept(t)
			m.copyText = func(string) tea.Cmd { return nil }
			m, read := pressBeforeTheRead(t, m, "alt+i")
			m = command(t, m, "sent before the menu")

			const selected = "issue tm-1"
			x, y := testui.FindCell(t, testui.View(m), selected)
			end := x + len(selected) - 1
			m = send(t, m, testui.Click(x, y, tea.MouseLeft))
			m = send(t, m, testui.Drag(end, y))
			m = send(t, m, testui.Release(end, y))
			x, y = testui.FindCell(t, testui.View(m), entry)
			m = send(t, m, testui.Click(x, y, tea.MouseLeft))
			m = send(t, m, read)

			if got := callsOf(client, "Prompt"); !slices.Equal(got, []string{"demo:home:3"}) {
				t.Errorf("Prompt calls = %v, want one to demo:home:3", got)
			}
			if !m.agentWin.Visible() {
				t.Error("the entry hid the window during the read")
			}
		})
	}
}

// An answer of another conversation that lands during the read does not take the
// prompt typed behind an earlier launch_agent key.
func TestAnAnswerDuringTheReadDoesNotTakeThePrompt(t *testing.T) {
	m, client := withIdleKept(t)
	m, read := pressBeforeTheRead(t, m, "alt+i")
	m = pressKey(t, m, "alt+i")
	m = command(t, m, "for tm-1")
	m.unreadAnswer = m.agentConvs.OfAgent(startedOnTab9())
	m = send(t, m, read)

	if got := callsOf(client, "Prompt"); !slices.Equal(got, []string{"demo:home:3"}) {
		t.Errorf("Prompt calls = %v, want one to demo:home:3", got)
	}
}

// A line typed during the read is still there when the window opens again on the
// same issue, and not on another one.
func TestEscapeDuringTheReadKeepsTheLineOfItsIssue(t *testing.T) {
	m, _ := withIdleKept(t)
	m, _ = pressBeforeTheRead(t, m, "alt+i")
	m = typeInto(t, m, "a draft")
	m = pressKey(t, m, "esc")
	m, read := pressBeforeTheRead(t, m, "alt+i")
	m = send(t, m, read)
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "a draft", "answered before")

	m, _ = withIdleKept(t)
	m, _ = pressBeforeTheRead(t, m, "alt+i")
	m = typeInto(t, m, "a draft")
	m = pressKey(t, m, "esc")
	m.agentWin.Open(core.AgentContext{})
	testui.AssertNotContainsAny(t, testui.Plain(testui.View(m)), "a draft")
}

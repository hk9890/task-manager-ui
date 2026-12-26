package app

// The agent window: alt+i opens it on what the screen shows, a typed prompt
// starts an agent and its answer lands in the transcript, the next prompt goes
// to the same agent, and the conversations of a store are kept.

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agentsession"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

func TestAltIOpensTheAgentWindowOnTheIssueInDetail(t *testing.T) {
	m, _, _, _ := agentShell(t)
	m = pressKey(t, m, "alt+i")

	if !m.agentWin.visible {
		t.Fatal("alt+i opened no agent window")
	}
	testui.AssertContainsAll(t, plainShell(m), "Agent · new conversation", "issue tm-1", "answers only")
	m = pressKey(t, m, "esc")
	if m.agentWin.visible || m.active != mode.Detail {
		t.Errorf("esc: window %v on %q, want it hidden on Detail", m.agentWin.visible, m.active)
	}
}

func TestAQuestionStartsAnAgentThatAnswersInTheWindow(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	client.Said = "Partly true.\n" + `{"status":"done","summary":"Checked it."}`

	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "is this true?")
	m = pressKey(t, m, "enter")

	specs := startCalls(client)
	if len(specs) != 1 {
		t.Fatalf("Start calls = %+v, want one", specs)
	}
	for _, part := range []string{"tm-1", "Answer only", "is this true?", `{"status":"done"|"failed"|"question"`} {
		if !strings.Contains(specs[0].Prompt, part) {
			t.Errorf("prompt %q does not hold %q", specs[0].Prompt, part)
		}
	}
	view := plainShell(m)
	testui.AssertContainsAll(t, view, "you:", "is this true?", "agent:", "Partly true.")
	if strings.Contains(view, `"status"`) {
		t.Errorf("the transcript shows the status line:\n%s", view)
	}
	if labels := labelsIn(t, m.services.Repo, "tm-1"); !reflect.DeepEqual(labels, []string{"agent-session:s-9"}) {
		t.Errorf("labels of tm-1 = %v, want the link label", labels)
	}
}

func TestTheNextPromptGoesToTheSameAgent(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	client.Said = "First answer."

	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "first")
	m = pressKey(t, m, "enter")
	client.Said = "Second answer."
	m = typeInto(t, m, "and then?")
	m = pressKey(t, m, "enter")

	if got := len(startCalls(client)); got != 1 {
		t.Errorf("Start calls = %d, want 1", got)
	}
	prompts := hostCalls(client, "Prompt")
	if len(prompts) != 1 || prompts[0].Arg != "demo:home:9" || !strings.Contains(prompts[0].Spec.Prompt, "and then?") {
		t.Fatalf("Prompt calls = %+v, want one to demo:home:9 with the follow-up", prompts)
	}
	testui.AssertContainsAll(t, plainShell(m), "First answer.", "and then?", "Second answer.")
}

func TestSlashListsTheCommandsAndTabCompletesOne(t *testing.T) {
	m, _, _, _ := agentShell(t)
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "/")
	testui.AssertContainsAll(t, plainShell(m), "/implement", "/review", "/groom")
	for _, gone := range []string{"/new", "/sessions", "/focus", "/close"} {
		if strings.Contains(plainShell(m), gone) {
			t.Errorf("the list still offers %s, now a button", gone)
		}
	}

	m = typeInto(t, m, "re")
	m = pressKey(t, m, "tab")
	if m.agentWin.input != "/review " {
		t.Errorf("input after tab = %q, want %q", m.agentWin.input, "/review ")
	}
}

func TestAnIntentCommandMayChangeTheIssue(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "/implement keep it small")
	pressKey(t, m, "enter")

	specs := startCalls(client)
	if len(specs) != 1 || !strings.Contains(specs[0].Prompt, "Implement taskmgr issue tm-1") ||
		!strings.Contains(specs[0].Prompt, "keep it small") || !strings.Contains(specs[0].Prompt, "You may change") {
		t.Fatalf("Start calls = %+v, want the implement intent on tm-1 with the extra words", specs)
	}
}

func TestOnTheBoardTheContextIsTheQueryResult(t *testing.T) {
	m, _, _, _ := agentShell(t)
	m = pressKey(t, m, "esc")
	m = typeInto(t, m, "ready")
	m = pressKey(t, m, "alt+i")

	testui.AssertContainsAll(t, plainShell(m), "query ready · 1 open issue", "issue tm-1")
	m = pressKey(t, m, "alt+d")
	if len(m.agentWin.chat.Chips) != 1 {
		t.Errorf("chips after alt+d = %+v, want one", m.agentWin.chat.Chips)
	}
}

// A drag selects text in the window as anywhere (decision 0006), and Ask
// puts it into the conversation on screen: the next prompt carries it once.
func TestADragInTheWindowAsksAboutTheAnswer(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	client.Said = "The paint takes two seconds."
	m.copyText = func(string) tea.Cmd { return nil }
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "how slow?")
	m = pressKey(t, m, "enter")
	conv := m.agentWin.chat.Conv

	x, y := testui.FindCell(t, testui.View(m), "two seconds")
	end := x + len("two seconds") - 1
	m = send(t, m, testui.Click(x, y, tea.MouseLeft))
	m = send(t, m, testui.Drag(end, y))
	m = send(t, m, testui.Release(end, y))
	if m.selMenu == nil {
		t.Fatal("a drag in the window opened no selection menu")
	}
	m = pressKey(t, m, "enter")
	if m.agentWin.chat.Conv != conv || !strings.Contains(plainShell(m), "selection ·") {
		t.Fatalf("Ask left the conversation or added no selection chip:\n%s", plainShell(m))
	}

	m = typeInto(t, m, "why?")
	m = pressKey(t, m, "enter")
	prompts := hostCalls(client, "Prompt")
	if len(prompts) != 1 || !strings.Contains(prompts[0].Spec.Prompt, "two seconds") {
		t.Fatalf("Prompt calls = %+v, want the follow-up with the selected text", prompts)
	}
	m = typeInto(t, m, "and?")
	m = pressKey(t, m, "enter")
	if prompts = hostCalls(client, "Prompt"); len(prompts) != 2 || strings.Contains(prompts[1].Spec.Prompt, "selected this text") {
		t.Errorf("second follow-up = %+v, want it without the selection sent before", prompts)
	}
}

// New during a prompt in flight keeps the selected text for the new
// conversation: the delivery of the old prompt marks it sent in the old one
// only.
func TestNewDuringAPromptKeepsTheSelectionForTheNewAgent(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	m.copyText = func(string) tea.Cmd { return nil }
	m = pressKey(t, m, "alt+i")
	x, y := testui.FindCell(t, testui.View(m), "tm-1")
	end := x + len("tm-1") - 1
	m = send(t, m, testui.Click(x, y, tea.MouseLeft))
	m = send(t, m, testui.Drag(end, y))
	m = send(t, m, testui.Release(end, y))
	m = pressKey(t, m, "enter")
	old := m.agentWin.chat.Conv
	m = typeInto(t, m, "first")
	inFlight := m.submitAgentInput()

	m = pressKey(t, m, "alt+n")
	m = applyMessages(t, m, runBatch(inFlight))
	if m.agentWin.chat.Conv == old || !old.Kept.ContextSent {
		t.Fatalf("fixture: new conversation %v, old prompt delivered %v; want both", m.agentWin.chat.Conv != old, old.Kept.ContextSent)
	}
	m = typeInto(t, m, "second")
	pressKey(t, m, "enter")

	specs := startCalls(client)
	if len(specs) != 2 {
		t.Fatalf("Start calls = %+v, want one for each conversation", specs)
	}
	for _, spec := range specs {
		if !strings.Contains(spec.Prompt, "selected this text") {
			t.Errorf("Start prompt = %q, want it with the selected text", spec.Prompt)
		}
	}
}

// The toast of an answer names the key, and the key opens the conversation
// that answered, though the screen moved meanwhile.
func TestTheKeyOfTheAnswerToastOpensTheConversationThatAnswered(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	client.Said = "Answered while away."
	m = pressKey(t, m, "esc")
	m = typeInto(t, m, "ready")
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "which is easiest?")
	// The answer lands after esc hid the window: run the send by hand.
	cmd := m.submitAgentInput()
	m.agentWin.visible = false
	m = applyMessages(t, m, runBatch(cmd))
	if view := m.toast.View(); !strings.Contains(view, "alt+i to read") {
		t.Fatalf("toast = %q, want it to name the key", view)
	}
	m = pressKey(t, m, "esc")
	m = pressKey(t, m, "alt+i")
	testui.AssertContainsAll(t, plainShell(m), "which is easiest?", "Answered while away.")
}

// Enter runs the command under the cursor of the list: a part of its name is
// enough.
func TestEnterRunsTheCommandUnderTheCursor(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "/imp")
	pressKey(t, m, "enter")
	specs := startCalls(client)
	if len(specs) != 1 || !strings.Contains(specs[0].Prompt, "Implement taskmgr issue tm-1") {
		t.Fatalf("Start calls = %+v, want the implement intent", specs)
	}
}

// A lone slash and Enter run no command.
func TestASlashAloneRunsNothing(t *testing.T) {
	m, client, _, _ := agentShell(t)
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "/")
	m = pressKey(t, m, "enter")
	if got := startCalls(client); len(got) != 0 {
		t.Errorf("Start calls = %+v, want none", got)
	}
	testui.AssertContainsAll(t, plainShell(m), "No command /.")
}

// On a closed issue a question links nothing, and an intent starts nothing.
func TestAClosedIssueTakesQuestionsAndNoIntent(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	m.detail.Detail.Summary.Status = domain.StatusClosed

	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "/implement")
	m = pressKey(t, m, "enter")
	if got := startCalls(client); len(got) != 0 {
		t.Fatalf("Start calls = %+v, want none for an intent on a closed issue", got)
	}
	m = typeInto(t, m, "why was it closed?")
	m = pressKey(t, m, "enter")
	if got := startCalls(client); len(got) != 1 {
		t.Fatalf("Start calls = %+v, want the question started", got)
	}
	if labels := labelsIn(t, m.services.Repo, "tm-1"); len(labels) != 0 {
		t.Errorf("labels of tm-1 = %v, want none on a closed issue", labels)
	}
}

// alt+i on the same screen after esc shows the same conversation, as the
// toast of its answer says.
func TestAltIAfterEscShowsTheSameConversation(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	client.Said = "Kept in view."
	m = pressKey(t, m, "esc")
	m = typeInto(t, m, "ready")
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "which is easiest?")
	m = pressKey(t, m, "enter")
	m = pressKey(t, m, "esc")
	m = pressKey(t, m, "alt+i")
	testui.AssertContainsAll(t, plainShell(m), "which is easiest?", "Kept in view.")
}

// A session file that does not read is not written over.
func TestAnUnreadableSessionFileIsNotOverwritten(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	dir := t.TempDir()
	m.services.AgentSessions, m.services.ActiveStorePath = dir, "/stores/demo"
	if err := agentsession.Save(dir, "/stores/demo", nil); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) != 1 {
		t.Fatalf("fixture: files %v", files)
	}
	if err := os.WriteFile(files[0], []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "hello")
	m = pressKey(t, m, "enter")

	if data, _ := os.ReadFile(files[0]); string(data) != "{broken" {
		t.Errorf("the session file was overwritten: %q", data)
	}
}

// A start or a follow-up of the store the operator left is not followed: no
// wait runs, and nothing is added to the new store's agents.
func TestAConversationOfAStoreLeftIsNotFollowed(t *testing.T) {
	m, client, _, _ := agentShell(t)
	m = pressKey(t, m, "alt+i")
	c := m.agentWin.chat.Conv
	stale := m.storeEpoch - 1

	m = send(t, m, promptDeliveredMsg{epoch: stale, delivery: core.PromptDelivery{Conv: c, Agent: startedOnTab9(), Started: true}})
	m = send(t, m, promptDeliveredMsg{epoch: stale, delivery: core.PromptDelivery{Conv: c, Agent: startedOnTab9()}})

	if got := hostCalls(client, "Wait", "Read"); len(got) != 0 {
		t.Errorf("calls = %+v, want no wait and no read", got)
	}
	if c.Kept.Session != "" || len(m.agentState.Live()) != 0 {
		t.Errorf("session %q, live agents %+v; want none taken from the store left", c.Kept.Session, m.agentState.Live())
	}
}

func TestAConversationIsKeptAndListedBySessions(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	client.Said = "Kept."
	dir := t.TempDir()
	m.services.AgentSessions, m.services.ActiveStorePath = dir, "/stores/demo"

	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "remember me")
	m = pressKey(t, m, "enter")

	kept, err := agentsession.Load(dir, "/stores/demo", time.Now())
	if err != nil || len(kept) != 1 || kept[0].Session != "s-9" || len(kept[0].Turns) != 2 {
		t.Fatalf("kept = %+v, %v; want the conversation with its two turns", kept, err)
	}

	m = pressKey(t, m, "alt+s")
	if entries := m.sessionEntries(); len(entries) != 1 {
		t.Fatalf("the Sessions list has %d entries, want 1", len(entries))
	}
	m = pressKey(t, m, "enter")
	testui.AssertContainsAll(t, plainShell(m), "remember me")
}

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

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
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
	if len(m.agentWin.chips) != 1 {
		t.Errorf("chips after alt+d = %+v, want one", m.agentWin.chips)
	}
}

// The end of a turn is the agent's status until the next poll answers: a poll
// begun during the turn, or the start, said running, and a follow-up must not
// be refused for it.
func TestTheEndOfATurnReplacesARunningStatus(t *testing.T) {
	m, _, _, _ := agentShell(t)
	m = pressKey(t, m, "alt+i")
	running := startedOnTab9()
	running.Status = agent.Running
	c := m.agentWin.conv
	c.kept.Session, c.agent, c.busy = running.Session, running, true
	m.agentState.EndPoll(m.logger(), "", []agent.Agent{running}, nil)

	m = updateOnly(m, conversationAnsweredMsg{conv: c, agent: running, stoppedOn: agent.Idle, reply: "Done."})

	if live, ok := m.liveAgentOf(c); !ok || live.Status != agent.Idle {
		t.Errorf("liveAgentOf = %+v, %v; want the agent idle", live, ok)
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
	conv := m.agentWin.conv

	x, y := testui.FindCell(t, testui.View(m), "two seconds")
	end := x + len("two seconds") - 1
	m = send(t, m, testui.Click(x, y, tea.MouseLeft))
	m = send(t, m, testui.Drag(end, y))
	m = send(t, m, testui.Release(end, y))
	if m.selMenu == nil {
		t.Fatal("a drag in the window opened no selection menu")
	}
	m = pressKey(t, m, "enter")
	if m.agentWin.conv != conv || !strings.Contains(plainShell(m), "selection ·") {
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
	c := m.agentWin.conv
	stale := m.storeEpoch - 1

	m = send(t, m, conversationStartedMsg{conv: c, agent: startedOnTab9(), sent: sentPrompt{epoch: stale}})
	m = send(t, m, conversationPromptedMsg{conv: c, agent: startedOnTab9(), sent: sentPrompt{epoch: stale}})

	if got := hostCalls(client, "Wait", "Read"); len(got) != 0 {
		t.Errorf("calls = %+v, want no wait and no read", got)
	}
	if c.kept.Session != "" || len(m.agentState.Live()) != 0 {
		t.Errorf("session %q, live agents %+v; want none taken from the store left", c.kept.Session, m.agentState.Live())
	}
}

// The query result and the issue under the cursor overlap: the prompt and
// the kept conversation name each issue once.
func TestTheContextNamesEachIssueOnce(t *testing.T) {
	chips := []contextChip{
		{label: "query store · 2 open issues", issueIDs: []string{"tm-1", "tm-2"}},
		{label: "issue tm-1", issueIDs: []string{"tm-1"}},
	}
	if got := chipIssueIDs(chips); !reflect.DeepEqual(got, []string{"tm-1", "tm-2"}) {
		t.Errorf("chipIssueIDs = %v, want [tm-1 tm-2]", got)
	}
	if prompt := conversationPrompt(chips, "dupes?", false, true, false); strings.Count(prompt, "tm-1") != 1 {
		t.Errorf("prompt names tm-1 more than once: %q", prompt)
	}
}

// The prompt names the issue selected on screen apart from the other issues
// of the context; with no filter on the Board it says where the rest is.
func TestThePromptNamesTheSelectedIssueApart(t *testing.T) {
	chips := []contextChip{
		{label: "query store · 2 open issues", issueIDs: []string{"tm-1", "tm-2"}},
		issueChip(domain.IssueSummary{ID: "tm-1"}),
	}
	prompt := conversationPrompt(chips, "dupes?", false, true, false)
	for _, want := range []string{"The issue selected on screen is taskmgr issue tm-1.", "The other issues of the context are tm-2."} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q: %q", want, prompt)
		}
	}
	if strings.Contains(prompt, "every open issue") {
		t.Errorf("a filtered board is called the whole board: %q", prompt)
	}
	whole := conversationPrompt([]contextChip{issueChip(domain.IssueSummary{ID: "tm-1"})}, "dupes?", false, true, true)
	if !strings.Contains(whole, "The board shows every open issue of the store") || strings.Contains(whole, "other issues") {
		t.Errorf("the unfiltered board prompt = %q, want the hint and no other issues", whole)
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

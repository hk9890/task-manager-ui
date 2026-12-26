package app

// How a prompt ended, as the agent window shows and keeps it: an agent still at
// work is waited for, a failure behind the window is reported, and a start of
// a store the app left is kept in that store's file.

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
	"github.com/hk9890/task-manager-ui/internal/core"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

// An agent still at work on a sent prompt is waited for when the
// conversation opens again.
func TestAReopenedConversationWaitsForAnAgentAtWork(t *testing.T) {
	m, client, _, _ := agentShell(t, runningOnTab3())
	client.Said = "Done at last."
	working := keptOn("s-1", "tm-1")
	working.Turns = []agentsession.Turn{{Role: agentsession.RoleYou, Text: "go on", Sent: true}}
	m = withKept(t, m, working)

	m = pressKey(t, m, "alt+i")

	if got := hostCalls(client, "Wait"); len(got) != 1 {
		t.Fatalf("Wait calls = %+v, want one", got)
	}
	testui.AssertContainsAll(t, plainShell(m), "Done at last.")
}

// A start that fails while the window is hidden is reported in a toast that
// names the key, as an answer is.
func TestAFailedStartBehindTheWindowIsReported(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.StartErr = errors.New("revier is not installed")
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "hello")
	cmd := m.submitAgentInput()
	m.agentWin.visible = false
	m = applyMessages(t, m, runBatch(cmd))

	if view := m.toast.View(); !strings.Contains(view, "alt+i to read") || !strings.Contains(view, "revier is not installed") {
		t.Errorf("toast = %q, want the failure and the key to read it", view)
	}
}

// A start that lands after a store switch keeps its session in the file of
// the store it began on: back there, the conversation goes on with it.
func TestAStartOfAStoreLeftIsKeptInItsFile(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	m = pressKey(t, withKept(t, m), "alt+i")
	left := m
	m = typeInto(t, m, "hello")
	start := m.submitAgentInput()

	switchToOtherStore(t, &m)
	applyMessages(t, m, runBatch(start))

	if kept := keptConversation(t, left); kept.Session != "s-9" || !kept.ContextSent || !kept.Turns[0].Sent {
		t.Fatalf("kept = %+v, want the session and the prompt marked sent", kept)
	}
}

// secondInstance is another instance on the store of first, with the
// conversations its file holds now.
func secondInstance(t *testing.T, first Model, agents ...agent.Agent) Model {
	t.Helper()
	second, _, _, _ := agentShell(t, agents...)
	second.services.AgentSessions, second.services.ActiveStorePath = first.services.AgentSessions, first.services.ActiveStorePath
	second.agentConvs.Take(second.logger(), second.services.ReadConversations())
	if entries := second.sessionEntries(); len(entries) != 1 || entries[0].Conv == nil {
		t.Fatalf("fixture: the second instance holds %+v, want one conversation", entries)
	}
	return second
}

// saveCopy writes the copy that m holds of the conversations to their file.
func saveCopy(m Model) {
	m.agentConvs.Save(m.logger(), m.services.AgentSessions, m.services.ActiveStorePath)()
}

// keptConversation is the one conversation in the file of m's store.
func keptConversation(t *testing.T, m Model) agentsession.Session {
	t.Helper()
	kept, err := agentsession.Load(m.services.AgentSessions, m.services.ActiveStorePath, time.Now())
	if err != nil || len(kept) != 1 {
		t.Fatalf("kept = %+v, %v; want one conversation", kept, err)
	}
	return kept[0]
}

// A second instance that read the conversation before its agent was started
// keeps the session and the sent mark when it saves its own copy, also after
// a note of its own window.
func TestAnotherInstanceKeepsTheSessionOfAStartedAgent(t *testing.T) {
	for name, line := range map[string]string{"unchanged copy": "", "copy with a note": "/nope"} {
		t.Run(name, func(t *testing.T) {
			first, client, _, _ := agentShell(t)
			client.Started = startedOnTab9()
			first = pressKey(t, withKept(t, first), "alt+i")
			first = typeInto(t, first, "hello")
			started := runBatch(first.submitAgentInput())
			second := pressKey(t, secondInstance(t, first), "alt+i")

			// The start is recorded, and its answer is still to come.
			for _, msg := range started {
				_, record := first.Update(msg)
				runBatch(record)
			}
			if line != "" {
				second = command(t, second, line)
				testui.AssertContainsAll(t, plainShell(second), "No command /nope.")
			}
			saveCopy(second)

			if kept := keptConversation(t, first); kept.Session != "s-9" || !kept.Turns[0].Sent {
				t.Fatalf("kept = %+v, want the session and the prompt marked sent", kept)
			}
		})
	}
}

// A note in a window with an older copy does not write over the answer
// another instance saved.
func TestANoteOnAnOlderCopyKeepsTheAnswerOfAnotherInstance(t *testing.T) {
	first, client, _, _ := agentShell(t)
	client.Started, client.Said = startedOnTab9(), "the answer"
	first = pressKey(t, withKept(t, first), "alt+i")
	first = typeInto(t, first, "hello")
	started := runBatch(first.submitAgentInput())
	second := pressKey(t, secondInstance(t, first), "alt+i")
	first = applyMessages(t, first, started)

	second = command(t, second, "/nope")
	testui.AssertContainsAll(t, plainShell(second), "No command /nope.")
	saveCopy(second)

	kept := keptConversation(t, first)
	if kept.Session != "s-9" || len(kept.Turns) != 3 || kept.Turns[1].Text != "the answer" {
		t.Fatalf("kept = %+v, want the session, the prompt, its answer and the note", kept)
	}
}

// Opening the window fills in the issue of an older copy, and does not write
// over the sent mark another instance saved.
func TestOpeningAnOlderCopyKeepsTheSentMarkOfAnotherInstance(t *testing.T) {
	first, _, _, _ := agentShell(t)
	onNoIssue := keptOn("s-1")
	onNoIssue.Turns = []agentsession.Turn{{Role: agentsession.RoleYou, Text: "hello"}}
	first = withKept(t, first, onNoIssue)
	first.agentConvs.Take(first.logger(), first.services.ReadConversations())
	second := secondInstance(t, first, runningOnTab3())
	runBatch(first.follow(first.services.ApplyDelivery(first.logger(), &first.agentState, &first.agentConvs,
		core.PromptDelivery{Conv: first.sessionEntries()[0].Conv, Agent: runningOnTab3()})))

	second = pressKey(t, second, "alt+i")
	if ids := second.sessionEntries()[0].Conv.Kept.IssueIDs; len(ids) != 1 || ids[0] != "tm-1" {
		t.Fatalf("fixture: IssueIDs = %v, want the issue filled in", ids)
	}
	saveCopy(second)

	if kept := keptConversation(t, first); !kept.Turns[0].Sent {
		t.Fatalf("kept = %+v, want the prompt marked sent", kept)
	}
}

// The note of a failed delivery is kept when another instance saves its older
// copy.
func TestAnotherInstanceKeepsTheNoteOfAFailedStart(t *testing.T) {
	first, client, _, _ := agentShell(t)
	client.StartErr = errors.New("revier is not installed")
	first = pressKey(t, withKept(t, first), "alt+i")
	first = typeInto(t, first, "hello")
	started := runBatch(first.submitAgentInput())
	second := secondInstance(t, first)
	first = applyMessages(t, first, started)

	saveCopy(second)

	kept := keptConversation(t, first)
	if len(kept.Turns) != 2 || !strings.Contains(kept.Turns[1].Text, "revier is not installed") {
		t.Fatalf("kept = %+v, want the prompt and the note of its failure", kept)
	}
}

// Back in the store before the start ended, the start is followed as if the app
// never left: its answer is in the conversation, and the next prompt goes to it.
func TestAStartEndsInTheStoreThatIsOpenAgain(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started, client.Said = startedOnTab9(), "the answer"
	m = pressKey(t, withKept(t, m), "alt+i")
	demo := m.services
	m = typeInto(t, m, "hello")
	start := runBatch(m.submitAgentInput())

	switchToOtherStore(t, &m)
	m.bindStore(demo)
	m = applyMessages(t, m, start)

	if kept := keptConversation(t, m); kept.Session != "s-9" || len(kept.Turns) != 2 || kept.Turns[1].Text != "the answer" {
		t.Fatalf("kept = %+v, want the session, the prompt and its answer", kept)
	}
	if entries := m.sessionEntries(); len(entries) != 1 || entries[0].Conv == nil || entries[0].Conv.Agent.Session != "s-9" {
		t.Errorf("sessions = %+v, want the one conversation on its agent", entries)
	}
}

// The window opened again shows the turns that another interface added.
func TestTheWindowOpenedAgainShowsTheTurnsOfAnotherInterface(t *testing.T) {
	m, _, _, _ := agentShell(t, runningOnTab3())
	m = pressKey(t, withKept(t, m, keptOn("s-1", "tm-1")), "alt+i")
	m = pressKey(t, m, "esc")
	kept := keptConversation(t, m)
	if err := agentsession.Amend(m.services.AgentSessions, m.services.ActiveStorePath, kept.Created, func(s *agentsession.Session) {
		s.Updated = time.Now()
		s.Turns = append(s.Turns, agentsession.Turn{Role: agentsession.RoleYou, Text: "web asks", At: s.Updated, Sent: true},
			agentsession.Turn{Role: agentsession.RoleAgent, Text: "to the web", At: s.Updated})
	}); err != nil {
		t.Fatal(err)
	}

	testui.AssertContainsAll(t, plainShell(pressKey(t, m, "alt+i")), "web asks", "to the web")
}

// Until a poll answered, Sessions unlinks nothing: the agent may still run.
func TestSessionsUnlinksNothingWhileTheAgentsAreNotKnown(t *testing.T) {
	m, client, _, _ := agentShell(t)
	m = withLinkLabel(t, m, "s-gone")
	m = withKept(t, m, keptOn("s-gone", "tm-1"))
	m.agentState.LeaveStore()
	m = pressKey(t, m, "alt+i")
	m = pressKey(t, m, "alt+s")
	m = pressKey(t, m, "alt+x")

	if labels := labelsIn(t, m.services.Repo, "tm-1"); len(labels) != 1 {
		t.Errorf("labels of tm-1 = %v, want the link label kept", labels)
	}
	if got := hostCalls(client, "Close"); len(got) != 0 {
		t.Errorf("Close calls = %+v, want none", got)
	}
}

// An intent may change the issues for its own prompt only: the conversation
// keeps the switch as the operator set it.
func TestAnIntentLeavesTheSwitchAsItWas(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	m = pressKey(t, m, "alt+i")
	m = command(t, m, "/implement")

	if m.agentWin.chat.Conv.Kept.MayChange {
		t.Error("the conversation keeps may change after an intent, want answers only")
	}
}

// Up and down walk the history past a recalled slash command.
func TestHistoryWalksPastASlashCommand(t *testing.T) {
	m, _, _, _ := agentShell(t)
	m = pressKey(t, m, "alt+i")
	m.agentWin.history = []string{"why?", "/sessions"}
	m.agentWin.histPos = 2

	m = pressKey(t, m, "up")
	m = pressKey(t, m, "up")

	if m.agentWin.input != "why?" {
		t.Errorf("input = %q, want %q", m.agentWin.input, "why?")
	}
}

// A report too long for three lines is cut at its end and held until
// Escape: the key to read it, which leads, stays.
func TestALongAnswerReportIsHeldWithItsKey(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	client.Said = "Done.\n" + `{"status":"done","summary":"` + strings.Repeat("a long summary of the answer ", 20) + `"}`
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "long?")
	cmd := m.submitAgentInput()
	m.agentWin.visible = false
	m = applyMessages(t, m, runBatch(cmd))

	if !m.toast.Held() || !strings.Contains(m.toast.View(), "alt+i to read") {
		t.Fatalf("held %v, toast %q; want a held report that keeps the key", m.toast.Held(), m.toast.View())
	}
	m = pressKey(t, m, "esc")
	if m.toast.Visible() {
		t.Error("Escape left the held report on screen")
	}
}

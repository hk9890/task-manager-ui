package app

// An agent start outlives a store switch: its result is reported, its link
// label goes to the store it began on, nothing of it reaches the new store's
// surfaces, and its answer is not waited for. The end of a turn
// leaves the reload to the watch on a watched store.

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/repository"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

// switchToOtherStore binds m to a second store with the same agent host and
// returns that store's repository.
func switchToOtherStore(t *testing.T, m *Model) *fakes.TrackedRepository {
	t.Helper()
	other := fakes.NewTracked()
	seedReady(other, "tm-1", "Other store", "task", 1)
	services, err := core.NewServicesWithLauncher(other, config.Default(), &fakes.FakeLauncher{})
	if err != nil {
		t.Fatalf("NewServicesWithLauncher: %v", err)
	}
	services.Agents = m.services.Agents
	services.ProjectRoot = t.TempDir()
	m.bindStore(services)
	return other
}

func labelsIn(t *testing.T, repo repository.Repository, id string) []string {
	t.Helper()
	issue, err := repo.Issue(context.Background(), id)
	if err != nil {
		t.Fatalf("Issue(%s): %v", id, err)
	}
	return issue.Summary.Labels
}

// A start of the store left is reported, linked in that store, and not
// waited on: its conversation belongs to that store.
func TestAnAgentStartIsReportedAndNotWaitedOnAfterAStoreSwitch(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = startedOnTab9()
	m.services.Agents = contextHost{client}
	first := m.services.Repo
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "make the title shorter")
	next, start := m.Update(testui.Press("enter"))
	m = next.(Model)

	other := switchToOtherStore(t, &m)
	mark := other.CallCount()
	m = applyMessages(t, m, runBatch(start))

	if view := m.toast.View(); !strings.Contains(view, "Tab 9 works in the store you left; its answer is not reported") {
		t.Fatalf("toast = %q, want the start reported", view)
	}
	if got := hostCalls(client, "Wait", "Read"); len(got) != 0 {
		t.Errorf("calls = %+v, want no wait and no read", got)
	}
	for _, method := range []fakes.Method{fakes.MethodUpdateIssue, fakes.MethodDashboard, fakes.MethodIssue} {
		if got := other.CallCountSince(mark, method); got != 0 {
			t.Errorf("the start called %s %d times on the new store, want 0", method, got)
		}
	}
	if labels := labelsIn(t, first, "tm-1"); !reflect.DeepEqual(labels, []string{"agent-session:s-9"}) {
		t.Errorf("labels of tm-1 in the store the start began on = %v, want [agent-session:s-9]", labels)
	}
	if labels := labelsIn(t, other, "tm-1"); len(labels) != 0 {
		t.Errorf("labels of tm-1 in the new store = %v, want none", labels)
	}
}

// The wait for an answer ends with its store: the host call stops, and the
// answer reaches neither the transcript nor a toast.
func TestTheWaitForAnAnswerEndsWithItsStore(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started, client.Said = startedOnTab9(), "too late"
	m.services.Agents = contextHost{client}
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "hello")
	conv := m.agentWin.chat.Conv
	var waits []tea.Cmd
	for _, msg := range runBatch(m.submitAgentInput()) {
		next, wait := m.Update(msg)
		m = next.(Model)
		waits = append(waits, wait)
	}

	switchToOtherStore(t, &m)
	for _, wait := range waits {
		m = applyMessages(t, m, runBatch(wait))
	}

	if got := hostCalls(client, "Wait", "Read"); len(got) != 0 {
		t.Errorf("calls = %+v, want none on the context of the store left", got)
	}
	if turns := conv.Kept.Turns; len(turns) != 1 || !turns[0].Sent {
		t.Errorf("turns = %+v, want the prompt alone, marked sent", turns)
	}
	if view := m.toast.View(); strings.Contains(view, "answer") {
		t.Errorf("toast = %q, want no report of an answer", view)
	}
}

// A start of the store left that failed is reported as an error.
func TestAFailedStartOfTheStoreLeftIsReported(t *testing.T) {
	m, _, _, _ := agentShell(t)
	m = send(t, m, promptDeliveredMsg{epoch: m.storeEpoch - 1,
		delivery: core.PromptDelivery{Conv: &core.Conversation{}, Started: true, Err: errors.New("revier is down")}})
	if view := m.toast.View(); !strings.Contains(view, "The agent start in the store you left failed: revier is down") {
		t.Errorf("toast = %q, want the failed start reported", view)
	}
}

// On a watched store the watch reloads after the agent's writes: the end of
// the turn polls the agents and reads no issue itself.
func TestTheEndOfTheTurnLeavesTheReloadToTheWatch(t *testing.T) {
	repo := newWatchedRepository()
	m, _ := watchedModel(t, repo, RuntimeOptions{})
	m = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m = pressKey(t, m, "enter")
	if !m.storeWatched() || m.detail.Detail.Summary.ID != "tm-1" {
		t.Fatalf("fixture: watched %v, Detail on %q", m.storeWatched(), m.detail.Detail.Summary.ID)
	}
	client := &fakes.FakeAgentHost{}
	m.services.Agents = client

	mark := repo.CallCount()
	conv := &core.Conversation{Kept: agentsession.Session{Session: "s-9", IssueIDs: []string{"tm-1"}}, Busy: true}
	m = send(t, m, conversationAnsweredMsg{Conv: conv, Agent: startedOnTab9(), StoppedOn: agent.Idle, Reply: `{"status":"done","summary":"ok"}`})

	if got := storeReads(repo, mark); got != 0 {
		t.Errorf("the end of the turn read the store %d times on a watched store, want 0", got)
	}
	if got := hostCalls(client, "List"); len(got) != 1 {
		t.Errorf("List calls = %+v, want one poll", got)
	}
	if view := m.toast.View(); !strings.Contains(view, "Tab 9 answered: ok") {
		t.Errorf("toast = %q, want the summary", view)
	}
}

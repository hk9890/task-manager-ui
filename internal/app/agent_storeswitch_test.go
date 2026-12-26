package app

// An agent start outlives a store switch: its result is reported, its link
// label goes to the store it began on, nothing of it reaches the new store's
// surfaces, and its answer is not waited for. An unlink that a store switch
// overtakes removes every link label and is reported. The end of a turn
// leaves the reload to the watch on a watched store.

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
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
	m, start := submitPrompt(t, m)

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

// A prompt sent just before a store switch starts its agent in the project it
// was asked in, never in the one of the new store.
func TestAPromptBeforeAStoreSwitchStartsInItsOwnProject(t *testing.T) {
	m, client, _, _ := agentShell(t)
	asked := m.services.ProjectRoot
	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "make the title shorter")
	m, start := submitPrompt(t, m)

	switchToOtherStore(t, &m)
	applyMessages(t, m, runBatch(start))

	if got := startCalls(client); len(got) != 1 || got[0].Root != asked || asked == m.services.ProjectRoot {
		t.Errorf("Start calls = %+v, want one in %s, not in %s", got, asked, m.services.ProjectRoot)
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
	conv := m.agentWin.Chat().Conv
	m, start := submitPrompt(t, m)
	var waits []tea.Cmd
	for _, msg := range runBatch(start) {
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

// updateHookRepository calls updated after each issue update.
type updateHookRepository struct {
	repository.Repository
	updated func()
}

func (r updateHookRepository) UpdateIssue(ctx context.Context, id string, input domain.UpdateIssueInput) error {
	err := r.Repository.UpdateIssue(ctx, id, input)
	r.updated()
	return err
}

// A store switch between two issues of an unlink stops neither the write to the
// second one nor the report, and the new store is left alone.
func TestAnUnlinkOutlivesAStoreSwitch(t *testing.T) {
	const label = "agent-session:s-gone-0123"
	for name, tc := range map[string]struct {
		secondUpdate error
		toast        string
		kept         []string
		records      int
	}{
		"both issues are written": {toast: "Unlinked Session s-gone-0"},
		"the second write fails": {
			secondUpdate: domain.RepositoryError{Code: domain.ErrorCodeTimeout, Operation: "update issue", Message: "store busy"},
			toast:        "Could not unlink Session s-gone-0: tm-2: update issue: ",
			kept:         []string{label},
			records:      1,
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, _ := withGoneRow(t)
			first := m.services.Repo.(*fakes.TrackedRepository)
			seedReady(first, "tm-2", "Linked too", "task", 1, func(issue *memoryrepo.Issue) { issue.Labels = []string{label} })
			var other *fakes.TrackedRepository
			m.services.Repo = updateHookRepository{first, func() {
				if other == nil {
					other = switchToOtherStore(t, &m)
					first.SetError(fakes.MethodUpdateIssue, tc.secondUpdate)
				}
			}}

			unlinked := runBatch(m.unlinkGoneAgent(agent.GoneAgent("s-gone-0123")))
			if other == nil {
				t.Fatal("fixture: no store switch during the unlink")
			}
			log := &bytes.Buffer{}
			m.services.Logger = slog.New(slog.NewTextHandler(log, nil))
			mark := other.CallCount()
			m = applyMessages(t, m, unlinked)

			if view := m.toast.View(); !strings.Contains(view, tc.toast) {
				t.Errorf("toast = %q, want %q", view, tc.toast)
			}
			if got := strings.Count(log.String(), "issue write failed"); got != tc.records {
				t.Errorf("%d records of a failed write, want %d:\n%s", got, tc.records, log)
			}
			if labels := labelsIn(t, first, "tm-1"); !reflect.DeepEqual(labels, []string{"agent-session:s-1"}) {
				t.Errorf("labels of tm-1 = %v, want the unlink done", labels)
			}
			if labels := labelsIn(t, first, "tm-2"); len(labels) != len(tc.kept) {
				t.Errorf("labels of tm-2 = %v, want %v", labels, tc.kept)
			}
			if calls := other.Calls()[mark:]; len(calls) != 0 {
				t.Errorf("the unlink called %+v on the new store, want nothing", calls)
			}
		})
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

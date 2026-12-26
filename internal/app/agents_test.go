package app

// The live agents of the issue, through the shell: the poll that finds them,
// and the agents it draws. The agent window has its own tests
// (agentwindow_*_test.go); the linking itself is tested in internal/mode/detail.

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// agentShell is a shell in Detail on tm-1 at 100x60, over a fake launcher and
// a fake agent host. tm-1 is In Progress, and the session s-1 wrote a comment
// on it, so a live agent on s-1 is linked to it. The agents the
// fake lists are agents; log holds every record.
func agentShell(t *testing.T, agents ...agent.Agent) (Model, *fakes.FakeAgentHost, *fakes.FakeLauncher, *bytes.Buffer) {
	t.Helper()
	return agentShellAt(t, t.TempDir(), agents...)
}

// pollClockAt runs the shell's clock offset from the real one, which the
// store stamps its writes with. A poll begins at the shell's clock, and an
// issue updated in or after that second draws no agent gone (agent.Link).
func pollClockAt(t *testing.T, offset time.Duration) {
	t.Helper()
	original := modelNow
	modelNow = func() time.Time { return time.Now().Add(offset) }
	t.Cleanup(func() { modelNow = original })
}

// agentShellAt is agentShell with root as the project path of the store.
// Its polls begin two seconds after the real clock, so a test that writes a
// label and polls sees the poll begin after the write.
func agentShellAt(t *testing.T, root string, agents ...agent.Agent) (Model, *fakes.FakeAgentHost, *fakes.FakeLauncher, *bytes.Buffer) {
	t.Helper()
	pollClockAt(t, 2*time.Second)

	gw := fakes.NewTracked()
	seedInProgress(gw, "tm-1", "Ready first", "task", 1)
	gw.Memory.SeedComments("tm-1", memoryrepo.Comment{
		ID: "c-1", Author: "claude", Session: "s-1", Body: "hello",
		CreatedAt: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC),
	})

	launcher := &fakes.FakeLauncher{}
	services, err := core.NewServicesWithLauncher(gw, config.Default(), launcher)
	if err != nil {
		t.Fatalf("NewServicesWithLauncher returned error: %v", err)
	}
	client := &fakes.FakeAgentHost{Agents: agents}
	services.Agents = client
	services.ProjectRoot = root
	log := &bytes.Buffer{}
	services.Logger = slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))

	m := mustNewModel(t, services)
	m = applyMessages(t, m, runBatch(m.Init()))
	m = send(t, m, tea.WindowSizeMsg{Width: 100, Height: 60})
	m = pressKey(t, m, "enter")
	if m.active != mode.Detail {
		t.Fatalf("fixture is on %q, want Detail", m.active)
	}
	return m, client, launcher, log
}

func runningOnTab3() agent.Agent {
	return agent.Agent{Ref: "demo:home:3", Label: "Tab 3", Status: agent.Running, Session: "s-1"}
}

func callsOf(client *fakes.FakeAgentHost, method string) []string {
	var args []string
	for _, call := range client.Calls() {
		if call.Method == method {
			args = append(args, call.Arg)
		}
	}
	return args
}

// The first poll runs when the store is bound; a tick polls again, for the
// project root. An agent that comes up between two polls shows in the
// Details pane.
func TestAPollTickShowsTheAgentThatCommentedOnTheIssue(t *testing.T) {
	m, client, _, _ := agentShell(t)
	if view := testui.Plain(testui.View(m)); strings.Contains(view, "Agents") {
		t.Fatalf("Detail draws an agent while the host lists none:\n%s", view)
	}

	client.Agents = []agent.Agent{runningOnTab3(), {Ref: "demo:home:4", Label: "Tab 4", Status: agent.Idle, Session: "s-other"}}
	m = send(t, m, agentPollTickMsg{})

	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "agent alt+i", "edit alt+u", "Agents", "running  Tab 3")
	if strings.Contains(testui.Plain(testui.View(m)), "Tab 4") {
		t.Errorf("an agent that wrote no comment on the issue is listed:\n%s", testui.Plain(testui.View(m)))
	}
	root := m.services.ProjectRoot
	if got := callsOf(client, "List"); !reflect.DeepEqual(got, []string{root, root}) {
		t.Errorf("List calls = %v, want two for the project root", got)
	}
}

// A tick while a poll is in flight starts no second one, and every tick
// re-arms the timer.
func TestATickDuringAPollStartsNoSecondPoll(t *testing.T) {
	m, client, _, _ := agentShell(t)
	armed := 0
	m.scheduleAgentPoll = func() tea.Cmd {
		armed++
		return nil
	}

	next, first := m.Update(agentPollTickMsg{})
	next, second := next.(Model).Update(agentPollTickMsg{})
	m = applyMessages(t, next.(Model), append(runBatch(first), runBatch(second)...))

	if got := callsOf(client, "List"); len(got) != 2 {
		t.Errorf("List calls = %v, want the bind's poll and one more", got)
	}
	if armed != 2 {
		t.Errorf("two ticks armed the timer %d times", armed)
	}
	if !m.agentState.BeginPoll(modelNow()) {
		t.Error("a poll is still in flight after its result")
	}
}

// Each poll runs a revier process. A tick while the terminal is not focused
// polls nothing and still re-arms the timer, and the focus-in polls at once.
func TestNoTickPollsWhileTheTerminalIsNotFocused(t *testing.T) {
	m, client, _, _ := agentShell(t)
	armed := 0
	m.scheduleAgentPoll = func() tea.Cmd {
		armed++
		return nil
	}
	m = send(t, m, tea.BlurMsg{})

	m = send(t, m, agentPollTickMsg{})
	m = send(t, m, agentPollTickMsg{})
	if got := callsOf(client, "List"); len(got) != 1 {
		t.Errorf("List calls while blurred = %v, want the bind's poll only", got)
	}
	if armed != 2 {
		t.Errorf("two ticks while blurred armed the timer %d times, want 2", armed)
	}

	send(t, m, tea.FocusMsg{})
	if got := callsOf(client, "List"); len(got) != 2 {
		t.Errorf("List calls after the focus-in = %v, want one more", got)
	}
}

// A terminal that sends no focus events keeps the poll on every tick, and a
// focus-in with no blur before it asks nothing extra.
func TestATerminalWithoutFocusEventsPollsOnEveryTick(t *testing.T) {
	m, client, _, _ := agentShell(t)

	m = send(t, m, agentPollTickMsg{})
	m = send(t, m, tea.FocusMsg{})
	send(t, m, agentPollTickMsg{})

	if got := callsOf(client, "List"); len(got) != 3 {
		t.Errorf("List calls = %v, want the bind's poll and one per tick", got)
	}
}

// On a watched store the focus-in polls the skipped tick too: the watch
// reloads the surfaces, not the agents.
func TestAFocusInOnAWatchedStorePollsTheSkippedTick(t *testing.T) {
	m, client, _, _ := agentShell(t)
	m.storeChanges = make(chan struct{})

	m = send(t, m, tea.BlurMsg{})
	m = send(t, m, agentPollTickMsg{})
	send(t, m, tea.FocusMsg{})

	if got := callsOf(client, "List"); len(got) != 2 {
		t.Errorf("List calls = %v, want the bind's poll and the focus-in's", got)
	}
}

// A blur and a focus-in with no tick between them skipped no poll, so the
// focus-in runs none: a focus that changes every second must not poll every
// second.
func TestAFocusChangeWithNoSkippedTickPollsNothing(t *testing.T) {
	m, client, _, _ := agentShell(t)

	for range 3 {
		m = send(t, send(t, m, tea.BlurMsg{}), tea.FocusMsg{})
	}

	if got := callsOf(client, "List"); len(got) != 1 {
		t.Errorf("List calls = %v, want the bind's poll only", got)
	}
}

// A key while blurred proves the focus. A terminal that dropped the focus-in
// would otherwise keep the poll off while the operator works in the app.
func TestAKeyWhileBlurredTakesTheFocusBack(t *testing.T) {
	m, client, _, _ := agentShell(t)

	m = send(t, m, tea.BlurMsg{})
	m = send(t, m, agentPollTickMsg{})
	m = pressKey(t, m, "down")

	if m.terminalBlurred() {
		t.Error("the terminal is still blurred after a key")
	}
	if got := callsOf(client, "List"); len(got) != 2 {
		t.Errorf("List calls = %v, want the bind's poll and the key's", got)
	}
}

// The wait after a root that is no project counts down while the terminal
// is blurred too, so the focus-in after a long blur asks again at once.
func TestTheNoProjectWaitCountsDownWhileBlurred(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.ListErr = errNoProject
	m = send(t, m, agentPollTickMsg{})
	if !m.agentState.LookupWaits() {
		t.Fatal("fixture: the poll does not wait")
	}

	m = send(t, m, tea.BlurMsg{})
	for range core.AgentPollRetryTicks {
		m = send(t, m, agentPollTickMsg{})
	}
	send(t, m, tea.FocusMsg{})

	if got := callsOf(client, "List"); len(got) != 3 {
		t.Errorf("List calls = %v, want the bind's poll, the tick's and the focus-in's", got)
	}
}

// While the terminal is blurred the watch still reloads the issue, but no
// poll runs. A label written since then names an agent the last poll did
// not see: it is not drawn gone, so no Resume opens a second tab on a running
// conversation. The focus-in poll sees the agent.
func TestALabelWrittenWhileBlurredDrawsNoGoneAgent(t *testing.T) {
	m, client, _, _ := agentShell(t)
	m.storeChanges = make(chan struct{})
	// The last poll before the blur begins before the write below.
	pollClockAt(t, -2*time.Second)
	m = send(t, m, agentPollTickMsg{})
	m = send(t, m, tea.BlurMsg{})
	m = send(t, m, agentPollTickMsg{})

	if err := m.services.Repo.UpdateIssue(m.ctx, "tm-1", domain.UpdateIssueInput{AddLabels: []string{"agent-session:s-new"}}); err != nil {
		t.Fatalf("UpdateIssue: %v", err)
	}
	m = send(t, m, storeChangedMsg{})
	if !slices.Contains(m.detail.Detail.Summary.Labels, "agent-session:s-new") {
		t.Fatalf("fixture: the watch did not reload the label, labels %v", m.detail.Detail.Summary.Labels)
	}
	if got := m.detail.LinkedAgents(); len(got) != 0 {
		t.Errorf("Detail links %+v after a store change no poll followed, want none drawn gone", got)
	}

	client.Agents = []agent.Agent{{Ref: "demo:home:5", Label: "Tab 5", Status: agent.Running, Session: "s-new"}}
	m = send(t, m, tea.FocusMsg{})
	if got := m.detail.LinkedAgents(); len(got) != 1 || got[0].Status != agent.Running {
		t.Errorf("Detail links %+v after the focus-in poll, want s-new running", got)
	}
}

// A poll that began after the store change may report the agent gone.
func TestALabelNoPollAfterTheChangeHoldsIsGone(t *testing.T) {
	m, _, _, _ := agentShell(t)
	m.storeChanges = make(chan struct{})

	if err := m.services.Repo.UpdateIssue(m.ctx, "tm-1", domain.UpdateIssueInput{AddLabels: []string{"agent-session:s-old"}}); err != nil {
		t.Fatalf("UpdateIssue: %v", err)
	}
	m = send(t, m, storeChangedMsg{})
	m = send(t, m, agentPollTickMsg{})

	if got := m.detail.LinkedAgents(); len(got) != 1 || got[0].Status != agent.Gone {
		t.Errorf("Detail links %+v, want s-old gone", got)
	}
}

// A new store's poll does not see the previous store's agents.
func TestBindingAStoreClearsTheAgentsOfThePreviousOne(t *testing.T) {
	m, _, _, _ := agentShell(t, runningOnTab3())
	if len(m.detail.LinkedAgents()) != 1 {
		t.Fatalf("fixture: linked %v", m.detail.LinkedAgents())
	}
	m.bindStore(m.services)
	if polls := m.agentState.BeginPoll(modelNow()); !polls || len(m.detail.LinkedAgents()) != 0 {
		t.Errorf("after a bind: may poll %v, linked %v", polls, m.detail.LinkedAgents())
	}
}

// A failing poll takes the agents off the screen until one succeeds, and
// raises no toast.
func TestAFailingPollClearsTheAgents(t *testing.T) {
	m, client, _, _ := agentShell(t, runningOnTab3())

	client.ListErr = errors.New("revier list: exit status 1")
	m = send(t, m, agentPollTickMsg{})
	if len(m.detail.LinkedAgents()) != 0 || strings.Contains(testui.Plain(testui.View(m)), "running  Tab 3") {
		t.Errorf("a failed poll left the agents on screen:\n%s", testui.Plain(testui.View(m)))
	}
	if m.toast.Visible() {
		t.Errorf("a failed poll raised the toast %q", m.toast.View())
	}

	client.ListErr = nil
	m = send(t, m, agentPollTickMsg{})
	if len(m.detail.LinkedAgents()) != 1 {
		t.Errorf("a poll that succeeded again links %v", m.detail.LinkedAgents())
	}
}

// errNoProject is the error of a host asked about a root that is no project of
// its own.
var errNoProject = fmt.Errorf("not a revier project (%w)", agent.ErrNoProject)

// A poll hands the board the live agents: the In Progress card of an issue the
// agent commented on draws the agent mark, and a failed poll takes it away.
func TestAPollMarksTheInProgressCardOfTheLinkedAgent(t *testing.T) {
	gw := fakes.NewTracked()
	seedInProgress(gw, "tm-2", "Agent at work", "task", 1)
	gw.Memory.SeedComments("tm-2", memoryrepo.Comment{
		ID: "c-2", Author: "claude", Session: "s-2", Body: "hello",
		CreatedAt: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC),
	})
	services, err := core.NewServicesWithLauncher(gw, config.Default(), &fakes.FakeLauncher{})
	if err != nil {
		t.Fatalf("NewServicesWithLauncher returned error: %v", err)
	}
	client := &fakes.FakeAgentHost{Agents: []agent.Agent{{Ref: "demo:home:2", Label: "Tab 2", Status: agent.Running, Session: "s-2"}}}
	services.Agents = client
	services.ProjectRoot = t.TempDir()

	m := mustNewModel(t, services)
	m = applyMessages(t, m, runBatch(m.Init()))
	m = send(t, m, tea.WindowSizeMsg{Width: 160, Height: 30})

	marked := "P1 " + styles.Glyphs.Agent + " tm-2"
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), marked)

	client.ListErr = errors.New("revier list: exit status 1")
	m = send(t, m, agentPollTickMsg{})
	if strings.Contains(testui.Plain(testui.View(m)), marked) {
		t.Errorf("a failed poll left the agent mark on the board:\n%s", testui.Plain(testui.View(m)))
	}
}

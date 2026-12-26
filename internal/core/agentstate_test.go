package core

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
)

var (
	runningAgent = agent.Agent{Ref: "demo:home:3", Label: "Tab 3", Status: agent.Running, Session: "s-1"}
	idleAgent    = agent.Agent{Ref: "demo:home:4", Label: "Tab 4", Status: agent.Idle, Session: "s-4"}
)

// polled is a state whose last poll listed agents.
func polled(t *testing.T, agents ...agent.Agent) *AgentState {
	t.Helper()
	s := &AgentState{}
	if !s.BeginPoll(time.Now()) || !s.endPoll(slog.New(slog.DiscardHandler), "/project", agents, nil) {
		t.Fatal("fixture: the poll did not land")
	}
	return s
}

// A poll that began before a close still lists the closed agent: its result
// is dropped, another poll may run, and that one counts.
func TestAPollThatBeganBeforeACloseDoesNotPutTheAgentBack(t *testing.T) {
	t.Parallel()

	s := polled(t, runningAgent, idleAgent)
	logger := slog.New(slog.DiscardHandler)
	s.BeginPoll(time.Now())
	s.drop(runningAgent)

	if s.endPoll(logger, "/project", []agent.Agent{runningAgent, idleAgent}, nil) {
		t.Error("the poll that began before the close was taken")
	}
	if got := s.Live(); !reflect.DeepEqual(got, []agent.Agent{idleAgent}) {
		t.Errorf("live = %+v, want the closed agent gone", got)
	}
	if !s.BeginPoll(time.Now()) || !s.endPoll(logger, "/project", nil, nil) {
		t.Error("the poll after the dropped one was not taken")
	}
}

// A poll that began before a start does not know the agent: its result is
// dropped, and the started agent stays live.
func TestAPollThatBeganBeforeAStartDoesNotTakeTheAgentAway(t *testing.T) {
	t.Parallel()

	s := polled(t, idleAgent)
	s.BeginPoll(time.Now())
	if !s.add(runningAgent) || !s.outdatePoll() {
		t.Fatal("the started agent was not added, or no poll was in flight")
	}

	if s.endPoll(slog.New(slog.DiscardHandler), "/project", []agent.Agent{idleAgent}, nil) {
		t.Error("the poll that began before the start was taken")
	}
	if got := s.Live(); !reflect.DeepEqual(got, []agent.Agent{idleAgent, runningAgent}) {
		t.Errorf("live = %+v, want the started agent kept", got)
	}
}

// One poll runs at a time.
func TestNoPollBeginsWhileOneIsInFlight(t *testing.T) {
	t.Parallel()

	s := &AgentState{}
	if !s.BeginPoll(time.Now()) || s.BeginPoll(time.Now()) {
		t.Error("want the first poll to begin and the second one not to")
	}
}

// Outside a project of the host every poll fails. After such a failure the
// poll runs again only after AgentPollRetryTicks ticks, and at once after a
// store switch, so it does not run the host every tick for the whole session.
// Any other failure is tried again on the next tick.
func TestAPollOutsideAProjectWaitsBeforeItRunsAgain(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.DiscardHandler)
	noProject := fmt.Errorf("not a revier project (%w)", agent.ErrNoProject)
	s := &AgentState{}
	s.BeginPoll(time.Now())
	s.endPoll(logger, "/project", nil, noProject)
	for tick := range AgentPollRetryTicks {
		if s.BeginPoll(time.Now()) {
			t.Fatalf("tick %d after a poll outside a project began a poll", tick+1)
		}
	}
	if !s.BeginPoll(time.Now()) {
		t.Fatal("the tick after the wait began no poll")
	}
	s.endPoll(logger, "/project", nil, noProject)

	s.LeaveStore()
	if !s.BeginPoll(time.Now()) {
		t.Fatal("a tick after a store switch began no poll")
	}
	s.endPoll(logger, "/project", nil, errors.New("revier list: exit status 1"))
	if !s.BeginPoll(time.Now()) {
		t.Error("the tick after a listing failure began no poll")
	}
}

// A failing poll logs once, at WARN, until a poll succeeds; the next failure
// logs again. A project root that is no project of the host logs once at
// DEBUG.
func TestAFailingPollLogsOncePerFailure(t *testing.T) {
	t.Parallel()

	log := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	failed := errors.New("revier list: exit status 1")

	s := &AgentState{}
	s.endPoll(logger, "/project", nil, failed)
	s.endPoll(logger, "/project", nil, failed)
	if got := strings.Count(log.String(), "level=WARN msg=\"revier agent listing failed"); got != 1 {
		t.Errorf("two failed polls logged %d WARN records:\n%s", got, log)
	}
	if !strings.Contains(log.String(), "project_root=/project error=\"revier list: exit status 1\"") {
		t.Errorf("the record does not name the project root and the error:\n%s", log)
	}
	s.endPoll(logger, "/project", nil, nil)
	s.endPoll(logger, "/project", nil, failed)
	if got := strings.Count(log.String(), "level=WARN"); got != 2 {
		t.Errorf("a failure after a success logged %d WARN records in all, want 2", got)
	}

	log.Reset()
	s = &AgentState{}
	s.endPoll(logger, "/project", nil, agent.ErrNoProject)
	s.endPoll(logger, "/project", nil, agent.ErrNoProject)
	if got := strings.Count(log.String(), "level=DEBUG msg=\"project is not a revier project"); got != 1 || strings.Contains(log.String(), "level=WARN") {
		t.Errorf("two polls outside a revier project logged:\n%s", log)
	}
}

// A second resume of a session does not begin while the first is in flight,
// another session's does, and the session can be resumed again afterwards.
func TestASessionIsNotResumedTwiceAtOnce(t *testing.T) {
	t.Parallel()

	s := &AgentState{}
	if !s.BeginResume("s-1") || s.BeginResume("s-1") {
		t.Error("want the first resume to begin and the second one not to")
	}
	if !s.BeginResume("s-2") {
		t.Error("a resume of another session did not begin")
	}
	s.endResume("s-1")
	if !s.BeginResume("s-1") {
		t.Error("the session cannot be resumed again after its resume ended")
	}
}

// A resume and a prompt in flight outlive a store switch, and the live agents
// do not: coming back to the store does not resume the session a second time.
func TestAResumeInFlightSurvivesAStoreSwitch(t *testing.T) {
	t.Parallel()

	s := polled(t, idleAgent)
	s.BeginResume("s-gone")
	s.BeginPrompt()

	s.LeaveStore()

	if s.Known() || len(s.Live()) != 0 {
		t.Errorf("live = %+v, known %v; want the agents of the store left forgotten", s.Live(), s.Known())
	}
	if s.BeginResume("s-gone") {
		t.Error("a second resume of the session began after the store switch")
	}
	s.endResume("s-gone")
	if !s.Working() {
		t.Error("the prompt in flight was forgotten by the store switch")
	}
	s.EndPrompt()
	if s.Working() {
		t.Error("work is in flight after the resume and the prompt ended")
	}
}

func TestCloseStepFollowsTheStatusOfTheAgent(t *testing.T) {
	t.Parallel()

	s := &AgentState{}
	s.BeginResume("s-resuming")
	for name, tc := range map[string]struct {
		agent agent.Agent
		want  AgentCloseStep
	}{
		"idle":          {idleAgent, CloseAgentNow},
		"running":       {runningAgent, CloseAgentAsks},
		"needs you":     {agent.Agent{Session: "s-5", Status: agent.NeedsYou}, CloseAgentAsks},
		"gone":          {agent.GoneAgent("s-gone"), CloseAgentUnlinks},
		"being resumed": {agent.GoneAgent("s-resuming"), CloseAgentWaits},
	} {
		if got := s.CloseStep(&Conversations{}, tc.agent); got != tc.want {
			t.Errorf("%s: step %v, want %v", name, got, tc.want)
		}
	}
}

// A tick without a poll counts towards the wait after "not a project", and a
// refresh of the operator ends that wait.
func TestTheLookupWaitEndsWithSkippedTicksOrARefresh(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(*AgentState){
		"skipped ticks": func(s *AgentState) {
			for range AgentPollRetryTicks {
				s.SkipPoll()
			}
		},
		"refresh": (*AgentState).EndLookupWait,
	} {
		s := &AgentState{}
		s.BeginPoll(time.Now())
		s.endPoll(slog.New(slog.DiscardHandler), "/project", nil, agent.ErrNoProject)
		if !s.LookupWaits() {
			t.Fatalf("%s: no wait after a poll outside a project", name)
		}
		end(s)
		if s.LookupWaits() || !s.BeginPoll(time.Now()) {
			t.Errorf("%s: the wait did not end", name)
		}
	}
}

// The end of a turn changes the status of its agent only: one with no session
// is never the agent of a turn.
func TestTheEndOfATurnSetsTheStatusOfItsAgent(t *testing.T) {
	t.Parallel()

	noSession := agent.Agent{Ref: "demo:home:5", Status: agent.Running}
	s := polled(t, runningAgent, idleAgent, noSession)
	s.EndTurn(runningAgent.Session, agent.NeedsYou)
	s.EndTurn("", agent.Idle)

	stopped := runningAgent
	stopped.Status = agent.NeedsYou
	if got := s.Live(); !reflect.DeepEqual(got, []agent.Agent{stopped, idleAgent, noSession}) {
		t.Errorf("live = %+v, want the status of the turn's agent changed alone", got)
	}
	want := map[string]agent.Agent{stopped.Session: stopped, idleAgent.Session: idleAgent}
	if got := s.BySession(); !reflect.DeepEqual(got, want) {
		t.Errorf("by session = %+v, want %+v", got, want)
	}
}

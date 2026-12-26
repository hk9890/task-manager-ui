package core

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
)

const (
	// AgentPollInterval is how often an interface asks the host for the live
	// agents: an agent's status changes within seconds.
	AgentPollInterval = 3 * time.Second
	// AgentPollRetryTicks is the poll ticks a failed project lookup waits
	// before it runs again: about a minute.
	AgentPollRetryTicks = int(time.Minute / AgentPollInterval)
)

// AgentState is what an interface knows of the agents of the project, and
// the work on them it has in flight. The zero value is ready to use. The
// interface owns the poll timer and runs the listing between BeginPoll and
// Services.ApplyPoll.
type AgentState struct {
	// live is the agents of the last poll that answered, with each agent the
	// interface started since put in and each it closed taken out. known is
	// false before the first answer and after a failed poll, and pollErr is
	// the error of that poll. polledAt is when the poll that gave live began:
	// an issue updated since may carry a label that poll did not see
	// (agent.Link).
	live     []agent.Agent
	known    bool
	pollErr  error
	polledAt time.Time

	// polling is true while a poll runs, so ticks do not pile polls up behind
	// a slow host, and pollStartedAt is when it began. stale is set when an
	// agent was started or closed while a poll was in flight: that poll began
	// before the change, so its result is dropped and another poll runs.
	polling       bool
	pollStartedAt time.Time
	stale         bool
	// failing is true from a failed poll to the next one that succeeds: a
	// failure is logged once, not every tick.
	failing bool
	// lookupWait is the ticks left before a poll is tried again after the
	// host said the project root is no project of its own: outside one every
	// poll fails, and each one runs the host.
	lookupWait int

	// resumes is the sessions a resume is in flight for, and prompts the
	// count of prompts in flight, each a start or a prompt after an optional
	// resume. LeaveStore keeps both: the result of each still comes.
	resumes map[string]bool
	prompts int
}

// LeaveStore forgets the live agents, which belong to the project of the
// store the interface leaves. The resumes and prompts in flight stay.
func (s *AgentState) LeaveStore() {
	*s = AgentState{resumes: s.resumes, prompts: s.prompts}
}

// BeginPoll reports whether a poll may run now, and records that it began at
// at. None may while one is in flight, nor on the AgentPollRetryTicks ticks
// after the host said the root is no project of its own. EndLookupWait and
// LeaveStore end that wait early.
func (s *AgentState) BeginPoll(at time.Time) bool {
	if s.polling {
		return false
	}
	if s.lookupWait > 0 {
		s.lookupWait--
		return false
	}
	s.polling = true
	s.pollStartedAt = at
	return true
}

// SkipPoll counts a poll tick on which the interface does not poll.
func (s *AgentState) SkipPoll() {
	if s.lookupWait > 0 {
		s.lookupWait--
	}
}

// LookupWaits reports whether polls wait after the host said the root is no
// project of its own.
func (s *AgentState) LookupWaits() bool { return s.lookupWait > 0 }

// EndLookupWait lets the next poll run at once: the operator asked for it.
func (s *AgentState) EndLookupWait() { s.lookupWait = 0 }

// OutdatePoll drops the result of the poll in flight, because an agent was
// started or closed since it began: it would put a closed agent back or leave
// a started one out. It reports whether a poll was in flight.
func (s *AgentState) OutdatePoll() bool {
	if s.polling {
		s.stale = true
	}
	return s.polling
}

// endPoll takes the agents a poll listed as the live ones. A failed poll
// clears them, and is logged once until a poll succeeds again: the poll runs
// every few seconds. The result of a poll OutdatePoll dropped changes
// nothing: endPoll then returns false, and the caller polls again.
func (s *AgentState) endPoll(logger *slog.Logger, root string, agents []agent.Agent, err error) bool {
	s.polling = false
	if s.stale {
		s.stale = false
		return false
	}
	if err != nil {
		if errors.Is(err, agent.ErrNoProject) {
			s.lookupWait = AgentPollRetryTicks
		}
		if !s.failing {
			logAgentPollFailure(logger, root, err)
		}
		s.failing = true
		s.live, s.known, s.pollErr = nil, false, err
		return true
	}
	s.failing = false
	s.live, s.known, s.pollErr = agents, true, nil
	s.polledAt = s.pollStartedAt
	return true
}

// showsAs reports whether a screen shows the same agents for s as for before.
func (s *AgentState) showsAs(before AgentState) bool {
	return s.known == before.known && slices.Equal(s.live, before.live) && errorText(s.pollErr) == errorText(before.pollErr)
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func logAgentPollFailure(logger *slog.Logger, root string, err error) {
	if errors.Is(err, agent.ErrNoProject) {
		// Not a fault: most projects are not revier projects.
		logger.Debug("project is not a revier project; agent status not shown",
			"project_root", root, "error", err.Error())
		return
	}
	logger.Warn("revier agent listing failed; agent status not shown",
		"project_root", root, "error", err.Error())
}

// Live is the live agents, empty while they are not known.
func (s *AgentState) Live() []agent.Agent { return s.live }

// Known reports whether the last poll answered.
func (s *AgentState) Known() bool { return s.known }

// PollErr is the error of the last poll, nil when it answered.
func (s *AgentState) PollErr() error { return s.pollErr }

// PolledAt is when the poll that gave the live agents began.
func (s *AgentState) PolledAt() time.Time { return s.polledAt }

// BySession is the live agents by session, nil while they are not known.
func (s *AgentState) BySession() map[string]agent.Agent {
	if !s.known {
		return nil
	}
	live := make(map[string]agent.Agent, len(s.live))
	for _, a := range s.live {
		if a.Session != "" {
			live[a.Session] = a
		}
	}
	return live
}

// StatusBySession is the status of each live agent by its session, nil while
// they are not known: what AgentMarks takes.
func (s *AgentState) StatusBySession() map[string]agent.Status {
	if !s.known {
		return nil
	}
	statuses := make(map[string]agent.Status, len(s.live))
	for session, a := range s.BySession() {
		statuses[session] = a.Status
	}
	return statuses
}

// AgentOf is the live agent that holds conv, from the last poll.
func (s *AgentState) AgentOf(conv *Conversation) (agent.Agent, bool) {
	for _, a := range s.live {
		if conv.Kept.Session != "" && a.Session == conv.Kept.Session {
			return a, true
		}
		// An agent whose harness has not named its session yet is known by
		// its handle alone.
		if conv.Kept.Session == "" && conv.Agent.Ref != "" && a.Ref == conv.Agent.Ref {
			return a, true
		}
	}
	if conv.Agent.Ref != "" && !s.known {
		return conv.Agent, true
	}
	return agent.Agent{}, false
}

// StatusOf is the status of the agent of conv, "" before its first prompt and
// while it is not known. A prompt that waits for its answer runs.
func (s *AgentState) StatusOf(conv *Conversation) agent.Status {
	if conv.Busy {
		return agent.Running
	}
	if !conv.Started() {
		return ""
	}
	if live, ok := s.AgentOf(conv); ok {
		return live.Status
	}
	if s.known {
		return agent.Gone
	}
	return ""
}

// StatusOfEntry is the status of an entry of the Sessions list: its agent's,
// or for a kept conversation its live agent's, gone, or no agent at all.
func (s *AgentState) StatusOfEntry(e SessionEntry) agent.Status {
	switch {
	case e.Agent.Status != "" || e.Conv == nil:
		return e.Agent.Status
	case !e.Conv.Started():
		return "no agent"
	}
	if live, ok := s.AgentOf(e.Conv); ok {
		return live.Status
	}
	return agent.Gone
}

// Add puts an agent the interface started among the live agents, and reports
// whether it did: until a poll holds it, its link label would draw it gone.
// While the live agents are not known nothing is drawn gone, so it waits for
// the poll.
func (s *AgentState) Add(started agent.Agent) bool {
	isStarted := func(a agent.Agent) bool { return a.Key() == started.Key() }
	if !s.known || started.Session == "" || slices.ContainsFunc(s.live, isStarted) {
		return false
	}
	s.live = append(slices.Clone(s.live), started)
	return true
}

// Drop takes an agent the interface closed off the live agents. A poll in
// flight began before the close, so its result is dropped.
func (s *AgentState) Drop(a agent.Agent) {
	s.live = slices.DeleteFunc(slices.Clone(s.live), func(live agent.Agent) bool { return live.Key() == a.Key() })
	s.OutdatePoll()
}

// EndTurn records the status the turn of session ended on: the last poll, or
// the start, said the agent runs.
func (s *AgentState) EndTurn(session string, stoppedOn agent.Status) {
	for i := range s.live {
		if s.live[i].Session != "" && s.live[i].Session == session {
			s.live[i].Status = stoppedOn
		}
	}
}

// BeginResume records that a resume of session is in flight. It returns false
// when one is already: a second one would open a second tab on the same
// conversation.
func (s *AgentState) BeginResume(session string) bool {
	if s.resumes[session] {
		return false
	}
	if s.resumes == nil {
		s.resumes = make(map[string]bool)
	}
	s.resumes[session] = true
	return true
}

// EndResume records that the resume of session ended.
func (s *AgentState) EndResume(session string) { delete(s.resumes, session) }

// Resuming reports whether a resume of session is in flight.
func (s *AgentState) Resuming(session string) bool { return s.resumes[session] }

// BeginPrompt records that a prompt is in flight, a start included.
func (s *AgentState) BeginPrompt() { s.prompts++ }

// EndPrompt records that a prompt was delivered or failed.
func (s *AgentState) EndPrompt() { s.prompts = max(s.prompts-1, 0) }

// Working reports whether a start, a prompt or a resume is in flight. Each
// waits for the agent's harness, which takes seconds.
func (s *AgentState) Working() bool { return s.prompts > 0 || len(s.resumes) > 0 }

// AgentCloseStep is what a request to close an agent leads to.
type AgentCloseStep int

const (
	// CloseAgentNow closes the agent.
	CloseAgentNow AgentCloseStep = iota
	// CloseAgentAsks asks the operator first and then forces the close: the
	// host refuses an agent that runs or waits for the operator unless
	// forced, and the turn in it is lost.
	CloseAgentAsks
	// CloseAgentUnlinks unlinks a gone agent, which has nothing to close.
	CloseAgentUnlinks
	// CloseAgentWaits does nothing: a resume opens a tab on the session, and
	// an unlink now would leave that agent running and linked to no issue.
	CloseAgentWaits
)

// CloseStep is what a request to close a leads to.
func (s *AgentState) CloseStep(a agent.Agent) AgentCloseStep {
	switch {
	case a.Status == agent.Gone && s.Resuming(a.Session):
		return CloseAgentWaits
	case a.Status == agent.Gone:
		return CloseAgentUnlinks
	case a.Status == agent.Running || a.Status == agent.NeedsYou:
		return CloseAgentAsks
	}
	return CloseAgentNow
}

// CloseAgentQuestion is what CloseAgentAsks asks about a.
func CloseAgentQuestion(a agent.Agent) string {
	status := string(a.Status)
	if a.Status == agent.NeedsYou {
		status = "waiting for you"
	}
	return fmt.Sprintf("%s is %s. Close it anyway?", a.Title(), status)
}

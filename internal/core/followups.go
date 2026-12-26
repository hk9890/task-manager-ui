package core

import (
	"context"
	"log/slog"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
)

// FollowUpKind is what an interface does for one FollowUp.
type FollowUpKind int

const (
	// FollowUpShowAgents draws the live agents again, with their marks.
	FollowUpShowAgents FollowUpKind = iota
	// FollowUpPoll lists the live agents again (AgentState.BeginPoll).
	FollowUpPoll
	// FollowUpReload reads the issues again on a store that is not watched.
	// IssueIDs got or lost a link label, or the agent can have changed them.
	FollowUpReload
	// FollowUpSave runs Save, which blocks and needs no context.
	FollowUpSave
	// FollowUpFocus brings Agent to the front, on the context of the store.
	FollowUpFocus
	// FollowUpWait runs Wait on the context of the store and records the answer
	// with Services.ApplyAnswer. An answer that ends with that context is
	// dropped: a note in its place would keep CatchUp from the real one.
	FollowUpWait
	// FollowUpReport tells the operator Report. One about a conversation, Conv,
	// is told only while the operator does not see Conv: its transcript says it
	// already.
	FollowUpReport
)

// FollowUp is one piece of work that follows a change of the live agents or of a
// conversation. The function that records the change returns the list of them, in
// the order in which they begin. The interface runs each one by its Kind and adds
// none of its own, so both interfaces do the same after the same change.
type FollowUp struct {
	Kind     FollowUpKind
	Agent    agent.Agent
	IssueIDs []string
	Save     func()
	Wait     func(context.Context) Answer
	Conv     *Conversation
	// Report is one drawable line, and Outcome what it says of the work.
	Report  string
	Outcome Outcome
}

// Outcome is how a piece of work on an agent ended.
type Outcome int

const (
	OutcomeDone Outcome = iota
	// OutcomeGoesOn is work that goes on where the interface does not follow it.
	OutcomeGoesOn
	// OutcomeNeedsYou is work that waits for the operator.
	OutcomeNeedsYou
	OutcomeFailed
)

// reportOn is the report about conv, nil for none.
func reportOn(conv *Conversation, outcome Outcome, text string) FollowUp {
	return FollowUp{Kind: FollowUpReport, Conv: conv, Outcome: outcome, Report: displaytext.OneLine(text)}
}

// pollAgain lists the agents after a change that the poll in flight does not
// show: now, or after that poll, whose result is dropped (OutdatePoll).
func (s *AgentState) pollAgain() []FollowUp {
	if s.OutdatePoll() {
		return nil
	}
	return []FollowUp{{Kind: FollowUpPoll}}
}

// opened puts a, an agent that a start or a resume opened, among the live ones.
func (s *AgentState) opened(a agent.Agent) []FollowUp {
	var work []FollowUp
	if s.Add(a) {
		work = append(work, FollowUp{Kind: FollowUpShowAgents})
	}
	return append(work, s.pollAgain()...)
}

// saveConversations writes conversations to the session file of the store,
// nothing when none is kept.
func (s Services) saveConversations(logger *slog.Logger, conversations *Conversations) []FollowUp {
	save := conversations.Save(logger, s.AgentSessions, s.ActiveStorePath)
	if save == nil {
		return nil
	}
	return []FollowUp{{Kind: FollowUpSave, Save: save}}
}

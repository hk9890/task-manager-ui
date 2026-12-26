package core

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

// The flow of one prompt has five parts. Services.PreparePrompt changes the
// state and returns the work; PromptWork.Run sends the prompt;
// Services.ApplyDelivery records how that ended, or ApplyLeftDelivery when the
// interface left the store meanwhile; WaitForAnswer waits for the turn and reads
// the answer; and Services.ApplyAnswer records it. What an interface does after
// each record is the list of follow-ups that it returns (FollowUp). Run blocks on
// no store's context, so a store switch stops no start half done; WaitForAnswer
// blocks on the context of the store. CatchUp and Join enter at the wait.

// PromptRequest is one prompt of the operator to the agent of a conversation.
type PromptRequest struct {
	// Shown is what the transcript shows, and Text what the agent is asked.
	Shown, Text string
	// Chips is the context the prompt carries.
	Chips []ContextChip
	// MayChange lets this prompt change the issues. KeptMayChange is the
	// operator's switch, which the conversation keeps: an intent may change
	// the issues for its own prompt only.
	MayChange, KeptMayChange bool
	// WholeBoard says the context is the Board with no filter
	// (ConversationPrompt).
	WholeBoard bool
	// Focus brings the agent to the front once it took the prompt.
	Focus bool
}

// PromptWork is the blocking part of a prepared prompt.
type PromptWork struct {
	// Save writes the conversations to the session file, nil when none is kept. Run
	// calls it.
	Save func()
	// Asked is the time of the prompt's turn.
	Asked time.Time

	send func(context.Context) PromptDelivery
}

// Run saves the conversations, sends the prompt and links the agent to its issues.
// The save comes first, so that the end of the program during the send does not
// lose the prompt.
func (w PromptWork) Run(ctx context.Context) PromptDelivery {
	if w.Save != nil {
		w.Save()
	}
	return w.send(ctx)
}

// PromptDelivery is how a prompt ended: what ApplyDelivery or
// ApplyLeftDelivery records.
type PromptDelivery struct {
	Conv *Conversation
	// Agent is the agent that got the prompt, zero when none was opened.
	Agent agent.Agent
	Err   error
	// LinkErr is set when the agent is not linked to every issue.
	LinkErr error
	// Started marks the first prompt, which started the agent. Resumed is the
	// session a later prompt resumed first, or "".
	Started bool
	Resumed string

	// stillIdle marks a follow-up the agent took and did not start on.
	stillIdle bool
	// texts and issueIDs are the selected texts and the issues the prompt
	// carried.
	texts, issueIDs []string
	// dir and store name the session file the conversation is kept in, kept is
	// the conversation with the prompt, before it was sent, and asked the time of
	// the prompt's turn.
	dir, store string
	kept       agentsession.Session
	asked      time.Time
	focus      bool
}

// PreparePrompt puts req in the transcript of conv, marks conv busy and
// returns the work that sends it: a start on the first prompt, and after that
// a follow-up to the same agent, resumed first when it is gone. It returns
// false, with a note in the transcript, when the prompt may not go: a busy
// agent gets nothing.
func (s Services) PreparePrompt(logger *slog.Logger, agents *AgentState, conversations *Conversations, conv *Conversation, req PromptRequest) (PromptWork, bool) {
	if conv.Busy {
		conv.Note("The agent is still on the last prompt. Wait for its answer.")
		return PromptWork{}, false
	}
	live, isLive := agents.AgentOf(conv)
	switch {
	case isLive && (live.Status == agent.Running || live.Status == agent.NeedsYou):
		conv.Note("Not sent: the agent is " + agent.StatusWord(live.Status) + ". Terminal brings it to the front.")
		return PromptWork{}, false
	case !isLive && conv.Kept.Session != "" && !agents.Known():
		// Until a poll answered, a session not seen may still be open: a
		// resume would open a second tab on it.
		conv.Note("Not sent: the agents of the project are not known yet. Try again in a few seconds.")
		return PromptWork{}, false
	case !isLive && conv.Kept.Session != "" && agents.Resuming(conv.Kept.Session):
		conv.Note("Not sent: the agent is being resumed.")
		return PromptWork{}, false
	}
	now := time.Now()
	conv.Kept.Turns = append(conv.Kept.Turns, agentsession.Turn{Role: agentsession.RoleYou, Text: req.Shown, At: now})
	conv.Kept.MayChange = req.KeptMayChange
	if conv.Kept.Created.IsZero() {
		conv.Kept.Created = now
		conv.Kept.Title = req.Shown
		conv.Kept.IssueIDs = ChipIssueIDs(req.Chips)
	}
	conv.Kept.Updated = now
	conv.Kept.Revise()
	conversations.Add(conv)
	full := ConversationPrompt(req.Chips, req.Text, req.MayChange, !conv.Kept.ContextSent, req.WholeBoard)
	kept := conv.Kept
	kept.Turns, kept.NamedIssues = slices.Clone(kept.Turns), slices.Clone(kept.NamedIssues)
	sent := PromptDelivery{Conv: conv, issueIDs: ChipIssueIDs(req.Chips), dir: s.AgentSessions, store: s.ActiveStorePath, kept: kept, asked: now, focus: req.Focus}
	for _, chip := range req.Chips {
		if chip.Text != "" && !chip.Sent {
			sent.texts = append(sent.texts, chip.Text)
		}
	}
	conv.Busy, conv.sendingIn = true, s.ActiveStorePath
	agents.BeginPrompt()
	save := conversations.Save(logger, s.AgentSessions, s.ActiveStorePath)

	host, repo, root, links := s.Agents, s.Repo, s.ProjectRoot, LinkTargets(req.Chips, req.MayChange)
	session := conv.Kept.Session
	var send func(context.Context) PromptDelivery
	switch {
	case isLive:
		send = func(ctx context.Context) PromptDelivery {
			return promptAgent(ctx, host, repo, live, full, links, sent)
		}
	case session != "":
		agents.BeginResume(session)
		sent.Resumed = session
		send = func(ctx context.Context) PromptDelivery {
			resumed, err := host.Resume(ctx, root, session)
			if err != nil {
				sent.Err = fmt.Errorf("resume: %w", err)
				return sent
			}
			return promptAgent(ctx, host, repo, resumed, full, links, sent)
		}
	default:
		sent.Started = true
		send = func(ctx context.Context) PromptDelivery {
			sent.Agent, sent.Err = host.Start(ctx, agent.Spec{Root: root, Prompt: full})
			if sent.Agent.Session != "" {
				sent.LinkErr = LinkAgent(ctx, repo, sent.Agent.Session, links)
			}
			return sent
		}
	}
	return PromptWork{Save: save, Asked: now, send: send}, true
}

// promptAgent sends a follow-up, and links the agent to the issues a prompt
// that may change them is about.
func promptAgent(ctx context.Context, host agent.Host, repo repository.Repository, a agent.Agent, prompt string, links []string, sent PromptDelivery) PromptDelivery {
	sent.Agent, sent.Err = a, host.Prompt(ctx, a, prompt)
	sent.stillIdle = errors.Is(sent.Err, agent.ErrStillIdle)
	if sent.Err == nil && a.Session != "" && len(links) > 0 {
		sent.LinkErr = LinkAgent(ctx, repo, a.Session, links)
	}
	return sent
}

// ApplyDelivery records d in its conversation: the agent and its session,
// what the agent took, and a note of each failure. A conversation whose
// prompt was taken stays busy until ApplyAnswer, and one of the follow-ups waits
// for that answer. It is for a prompt of the store the interface shows, which it
// can have left meanwhile (Conversations.Rejoin); ApplyLeftDelivery is for one of
// a store it left. chats is every chat of the interface: the context the agent
// took is marked on each that shows the conversation.
func (s Services) ApplyDelivery(logger *slog.Logger, agents *AgentState, conversations *Conversations, d PromptDelivery, chats ...*Chat) []FollowUp {
	endDelivery(logger, agents, d)
	conv := d.Conv
	if d.Agent.Ref != "" {
		conv.Agent = d.Agent
	}
	if d.Started && d.Agent.Session == "" {
		err := d.Err
		if err == nil {
			err = errors.New("the agent host reported no session")
		}
		text := fmt.Sprintf("Could not start an agent: %v", err)
		conv.failDelivery(text)
		conv.Refused = d.asked
		return append(s.saveConversations(logger, conversations), reportOn(conv, OutcomeFailed, text))
	}
	if d.Started {
		conv.Kept.Session = d.Agent.Session
		conv.Kept.Revise()
	}
	if d.LinkErr != nil {
		conv.Note(fmt.Sprintf("Not linked to every issue: %v", d.LinkErr))
	}
	title := displaytext.OneLine(conv.Agent.Title())
	var failed FollowUp
	switch {
	case d.Err == nil:
		markSent(&conv.Kept, d)
		conv.Kept.Revise()
		for _, chat := range chats {
			chat.delivered(d)
		}
	case d.Started:
		conv.failDelivery(fmt.Sprintf("Started %s, but the prompt failed: %v", title, d.Err))
		if !errors.Is(d.Err, agent.ErrStillIdle) {
			conv.Refused = d.asked
		}
		failed = reportOn(conv, OutcomeFailed, fmt.Sprintf("%s started, but the prompt failed: %v", title, d.Err))
	case d.stillIdle:
		conv.failDelivery("The agent took the text but did not start on it: check its tab (Terminal).")
		failed = reportOn(conv, OutcomeNeedsYou, fmt.Sprintf("%s did not start on the prompt", title))
	default:
		conv.failDelivery(fmt.Sprintf("Not sent: %v", d.Err))
		conv.Refused = d.asked
		failed = reportOn(conv, OutcomeFailed, fmt.Sprintf("Not sent to %s: %v", title, d.Err))
	}

	var work []FollowUp
	if d.Started || d.Resumed != "" && d.Agent.Ref != "" {
		work = append(work, agents.opened(d.Agent)...)
	}
	// A start links its agent also when the prompt failed.
	if d.Started || d.Err == nil {
		work = append(work, conv.reload())
	}
	work = append(work, s.saveConversations(logger, conversations)...)
	if d.Err != nil {
		return append(work, failed)
	}
	if d.focus {
		work = append(work, FollowUp{Kind: FollowUpFocus, Agent: d.Agent})
	}
	host := s.Agents
	return append(work, FollowUp{Kind: FollowUpWait, Wait: func(ctx context.Context) Answer {
		return WaitForAnswer(ctx, host, conv, d.Agent)
	}})
}

// ApplyLeftDelivery is ApplyDelivery for a prompt of a store the interface
// left: it changes neither the conversation nor the live agents, and nothing
// waits for the answer. Its follow-ups are the write of the conversation, with the
// agent's session and, when the agent took the prompt, the sent marks, into the
// file of that store, and the report. Back in that store, the conversation goes on with this agent,
// and CatchUp reads the answer it missed.
func ApplyLeftDelivery(logger *slog.Logger, agents *AgentState, d PromptDelivery) []FollowUp {
	endDelivery(logger, agents, d)
	report := d.reportLeft()
	if d.dir == "" || d.store == "" {
		return []FollowUp{report}
	}
	took := d.Err == nil && (!d.Started || d.Agent.Session != "")
	keep := func() {
		err := agentsession.Amend(d.dir, d.store, d.kept, func(s *agentsession.Session) {
			if d.Started && d.Agent.Session != "" {
				s.Session = d.Agent.Session
			}
			if took {
				markSent(s, d)
			}
		})
		if err != nil {
			logger.Warn("agent sessions not saved", "error", err)
		}
	}
	return []FollowUp{{Kind: FollowUpSave, Save: keep}, report}
}

// reportLeft says how a prompt of a store the interface left ended.
func (d PromptDelivery) reportLeft() FollowUp {
	title, what := displaytext.OneLine(d.Agent.Title()), "prompt"
	if d.Started {
		what = "start"
	}
	switch {
	case d.Err != nil:
		return reportOn(nil, OutcomeFailed, fmt.Sprintf("The agent %s in the store you left failed: %v", what, d.Err))
	case d.LinkErr != nil:
		return reportOn(nil, OutcomeFailed, fmt.Sprintf("%s works in the store you left, but is not linked to every issue: %v", title, d.LinkErr))
	}
	return reportOn(nil, OutcomeGoesOn, fmt.Sprintf("%s works in the store you left; its answer is not reported", title))
}

// reload reads the issues of the conversation again: the ones of its first
// prompt, and each one that a prompt named since.
func (c *Conversation) reload() FollowUp {
	return FollowUp{Kind: FollowUpReload, IssueIDs: slices.Concat(c.Kept.IssueIDs, c.Kept.NamedIssues)}
}

// endDelivery ends the work PreparePrompt recorded as in flight, which
// outlives a store switch, and logs a link label the store refused.
func endDelivery(logger *slog.Logger, agents *AgentState, d PromptDelivery) {
	if d.LinkErr != nil {
		LogWriteFailure(logger, "", d.LinkErr)
	}
	d.Conv.sendingIn = ""
	agents.EndPrompt()
	if d.Resumed != "" {
		agents.endResume(d.Resumed)
	}
}

// failDelivery ends a prompt that has no turn to wait for, with a note why.
func (c *Conversation) failDelivery(note string) {
	c.Busy = false
	c.Note(note)
	c.Kept.Revise()
}

// markSent marks a kept conversation's context delivered, with the issues the
// prompt of d named, and that prompt sent.
func markSent(s *agentsession.Session, d PromptDelivery) {
	s.ContextSent = true
	if s.NamedIssues == nil {
		s.NamedIssues = []string{}
	}
	for _, id := range d.issueIDs {
		if !slices.Contains(s.NamedIssues, id) {
			s.NamedIssues = append(s.NamedIssues, id)
		}
	}
	// Another instance can have added a later prompt.
	for i, turn := range s.Turns {
		if turn.Role == agentsession.RoleYou && turn.At.Equal(d.asked) {
			s.Turns[i].Sent = true
		}
	}
}

// Note adds a note to the transcript. It does not revise the conversation: a
// note alone does not make an older copy the newer one
// (agentsession.Session.Revise).
func (c *Conversation) Note(text string) {
	c.Kept.Turns = append(c.Kept.Turns, agentsession.Turn{Role: agentsession.RoleNote, Text: text, At: time.Now()})
}

// Answer is how the turn of a prompt ended: what ApplyAnswer records.
type Answer struct {
	Conv      *Conversation
	Agent     agent.Agent
	StoppedOn agent.Status
	Reply     string
	Err       error
}

// WaitForAnswer waits for the turn of a, the agent of conv, and reads its
// answer. An agent that needs the operator has not finished, so it is not
// read.
func WaitForAnswer(ctx context.Context, host agent.Host, conv *Conversation, a agent.Agent) Answer {
	stoppedOn, err := host.Wait(ctx, a)
	if err != nil || stoppedOn == agent.NeedsYou {
		return Answer{Conv: conv, Agent: a, StoppedOn: stoppedOn, Err: err}
	}
	reply, err := host.Read(ctx, a)
	return Answer{Conv: conv, Agent: a, StoppedOn: stoppedOn, Reply: reply, Err: err}
}

// ApplyAnswer puts the answer in the transcript, or a note why there is none,
// and ends the turn. Another interface that waited for the same answer can have
// added it already: it is then there once. The agent can have changed its issues
// during the turn, so the follow-ups read them again.
func (s Services) ApplyAnswer(logger *slog.Logger, agents *AgentState, conversations *Conversations, a Answer) []FollowUp {
	conv := a.Conv
	conv.Busy = false
	if a.Agent.Ref != "" {
		conv.Agent = a.Agent
	}
	// The turn ended: the agent is no longer running, though the last poll,
	// or the start, said so.
	if a.Err == nil && a.StoppedOn != "" {
		conv.Agent.Status = a.StoppedOn
		agents.EndTurn(conv.Agent.Session, a.StoppedOn)
	}
	var status StatusReport
	turn := agentsession.Turn{Role: agentsession.RoleNote, At: time.Now(), Ends: true}
	switch {
	case a.Err != nil:
		turn.Text = fmt.Sprintf("%s%v", agentsession.NoAnswerPrefix, a.Err)
	case a.StoppedOn == agent.NeedsYou:
		turn.Text = agentsession.WaitsForYou
	default:
		status, _ = ParseStatusReport(a.Reply)
		turn = agentsession.Turn{Role: agentsession.RoleAgent, Text: WithoutStatusLine(a.Reply), At: turn.At}
	}
	conv.Kept.Answer(turn)
	conv.Kept.Updated = time.Now()
	conv.Kept.Revise()

	work := append([]FollowUp{{Kind: FollowUpShowAgents}}, agents.pollAgain()...)
	work = append(work, conv.reload())
	work = append(work, s.saveConversations(logger, conversations)...)
	return append(work, a.report(status))
}

// report says how the turn ended. status is what the agent reported, zero when
// it reported nothing.
func (a Answer) report(status StatusReport) FollowUp {
	title := displaytext.OneLine(a.Conv.Agent.Title())
	if a.Err != nil {
		return reportOn(a.Conv, OutcomeFailed, fmt.Sprintf("%s did not answer: %v", title, a.Err))
	}
	if a.StoppedOn == agent.NeedsYou {
		return reportOn(a.Conv, OutcomeNeedsYou, fmt.Sprintf("%s waits for you", title))
	}
	text := title + " answered"
	if summary := displaytext.OneLine(strings.TrimSpace(status.Summary)); summary != "" {
		text += ": " + summary
	}
	outcome := OutcomeDone
	switch status.Status {
	case ReportFailed:
		outcome = OutcomeFailed
	case ReportQuestion:
		outcome = OutcomeNeedsYou
	}
	return reportOn(a.Conv, outcome, text)
}

// CatchUp returns the work that gets the answer conv missed, nil when it
// missed none: its last turn is a prompt with no answer, no wait runs for it,
// and its agent is idle or at work — a store switch ended the wait, or another
// interface sent the prompt. conv is busy until ApplyAnswer. A note is no
// answer, such as the one of a second prompt that was refused, unless it stands
// in place of one (agentsession.Turn.Ends).
//
// It waits for an idle agent too: the last poll can be older than the prompt,
// and a read during the turn gives the answer before. The wait returns at once
// when the turn is over.
//
// Only a prompt the agent took counts: a prompt that never reached it has no
// answer, and a read would show the one before.
func CatchUp(agents *AgentState, host agent.Host, conv *Conversation) func(context.Context) Answer {
	turns := conv.Kept.Turns
	for len(turns) > 0 && turns[len(turns)-1].Role == agentsession.RoleNote && !turns[len(turns)-1].Ends {
		turns = turns[:len(turns)-1]
	}
	if conv.Busy || len(turns) == 0 {
		return nil
	}
	if last := turns[len(turns)-1]; last.Role != agentsession.RoleYou || !last.Sent {
		return nil
	}
	live, ok := agents.AgentOf(conv)
	if !ok || live.Status != agent.Running && live.Status != agent.Idle {
		return nil
	}
	conv.Busy = true
	return func(ctx context.Context) Answer { return WaitForAnswer(ctx, host, conv, live) }
}

// historyNote says where the history of a joined conversation is.
const historyNote = "The earlier history of this conversation is in its terminal tab: Terminal opens it."

// Joined is the last answer of an agent the interface joined: what
// ApplyJoined records.
type Joined struct {
	Conv  *Conversation
	Reply string
	Err   error
}

// Join fills in what a conversation the interface did not drive holds: on a
// live agent it returns the read of its last answer; else it adds the note
// that the earlier history is in its terminal tab, and returns nil. A
// conversation with a turn of its own gets nothing.
func Join(agents *AgentState, host agent.Host, conv *Conversation) func(context.Context) Joined {
	if len(conv.Kept.Turns) > 0 || conv.Kept.Session == "" {
		return nil
	}
	live, ok := agents.AgentOf(conv)
	if !ok {
		conv.Note(historyNote)
		return nil
	}
	return func(ctx context.Context) Joined {
		reply, err := host.Read(ctx, live)
		return Joined{Conv: conv, Reply: reply, Err: err}
	}
}

// ApplyJoined puts the answer Join read, and the note about the earlier
// history, in a transcript that is still empty.
func ApplyJoined(j Joined) {
	conv := j.Conv
	if len(conv.Kept.Turns) > 0 {
		return
	}
	if text := WithoutStatusLine(j.Reply); j.Err == nil && text != "" {
		conv.Kept.Turns = append(conv.Kept.Turns, agentsession.Turn{Role: agentsession.RoleAgent, Text: text, At: time.Now()})
	}
	conv.Note(historyNote)
}

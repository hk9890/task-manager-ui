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
// state and returns the work; PromptWork.Run sends the prompt; ApplyDelivery
// records how that ended, or ApplyLeftDelivery when the interface left the
// store meanwhile; WaitForAnswer waits for the turn and reads the answer; and
// ApplyAnswer records it. Run blocks on no store's context, so a store switch
// stops no start half done; WaitForAnswer blocks on the context of the store.
// CatchUp and Join enter at the wait.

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
}

// PromptWork is the two blocking halves of a prepared prompt. They may run on
// any goroutine, at the same time.
type PromptWork struct {
	// Save writes the conversations, nil when none are kept.
	Save func()
	// Run sends the prompt and links the agent to its issues.
	Run func(context.Context) PromptDelivery
	// Asked is the time of the prompt's turn.
	Asked time.Time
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
	// dir and store name the session file the conversation is kept in, created
	// the conversation there, and asked the time of the prompt's turn.
	dir, store     string
	created, asked time.Time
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
	sent := PromptDelivery{Conv: conv, issueIDs: ChipIssueIDs(req.Chips), dir: s.AgentSessions, store: s.ActiveStorePath, created: conv.Kept.Created, asked: now}
	for _, chip := range req.Chips {
		if chip.Text != "" && !chip.Sent {
			sent.texts = append(sent.texts, chip.Text)
		}
	}
	conv.Busy, conv.sendingIn = true, s.ActiveStorePath
	agents.BeginPrompt()
	work := PromptWork{Save: conversations.Save(logger, s.AgentSessions, s.ActiveStorePath), Asked: now}

	host, repo, root, links := s.Agents, s.Repo, s.ProjectRoot, LinkTargets(req.Chips, req.MayChange)
	session := conv.Kept.Session
	switch {
	case isLive:
		work.Run = func(ctx context.Context) PromptDelivery {
			return promptAgent(ctx, host, repo, live, full, links, sent)
		}
	case session != "":
		agents.BeginResume(session)
		sent.Resumed = session
		work.Run = func(ctx context.Context) PromptDelivery {
			resumed, err := host.Resume(ctx, root, session)
			if err != nil {
				sent.Err = fmt.Errorf("resume: %w", err)
				return sent
			}
			return promptAgent(ctx, host, repo, resumed, full, links, sent)
		}
	default:
		sent.Started = true
		work.Run = func(ctx context.Context) PromptDelivery {
			sent.Agent, sent.Err = host.Start(ctx, agent.Spec{Root: root, Prompt: full})
			if sent.Agent.Session != "" {
				sent.LinkErr = LinkAgent(ctx, repo, sent.Agent.Session, links)
			}
			return sent
		}
	}
	return work, true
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

// DeliveryOutcome is what became of a prompt.
type DeliveryOutcome int

const (
	// PromptTaken is a prompt the agent works on: WaitForAnswer waits for it.
	PromptTaken DeliveryOutcome = iota
	// NoAgentStarted is a first prompt with no agent, or none with a session.
	NoAgentStarted
	// FirstPromptFailed is an agent that started and did not get the prompt, or
	// did not start on it.
	FirstPromptFailed
	// PromptNotStartedOn is a follow-up the agent took and did not start on:
	// it has no turn to wait for.
	PromptNotStartedOn
	// PromptNotSent is a follow-up that did not arrive.
	PromptNotSent
)

// DeliveryResult is what an interface reports of a delivery.
type DeliveryResult struct {
	Outcome DeliveryOutcome
	// Err is why the prompt failed, nil for PromptTaken.
	Err error
	// Opened says the prompt opened the agent, by a start or a resume: the
	// interface puts it among the live ones (AgentState.Add).
	Opened bool
}

// ApplyDelivery records d in its conversation: the agent and its session,
// what the agent took, and a note of each failure. A conversation whose
// prompt was taken stays busy until ApplyAnswer. It is for a prompt of the
// store the interface shows, which it can have left meanwhile
// (Conversations.Rejoin); ApplyLeftDelivery is for one of a store it left.
// chats is every chat of the interface: the context the agent took is marked on
// each that shows the conversation.
func ApplyDelivery(agents *AgentState, d PromptDelivery, chats ...*Chat) DeliveryResult {
	endDelivery(agents, d)
	conv := d.Conv
	if d.Started && d.Agent.Session == "" {
		err := d.Err
		if err == nil {
			err = errors.New("the agent host reported no session")
		}
		if d.Agent.Ref != "" {
			conv.Agent = d.Agent
		}
		conv.failDelivery(fmt.Sprintf("Could not start an agent: %v", err))
		conv.Refused = d.asked
		return DeliveryResult{Outcome: NoAgentStarted, Err: err}
	}
	result := DeliveryResult{Err: d.Err}
	if d.Started {
		conv.Agent, conv.Kept.Session = d.Agent, d.Agent.Session
		conv.Kept.Revise()
		result.Opened = true
	} else if d.Agent.Ref != "" {
		conv.Agent = d.Agent
		result.Opened = d.Resumed != ""
	}
	if d.LinkErr != nil {
		conv.Note(fmt.Sprintf("Not linked to every issue: %v", d.LinkErr))
	}
	switch {
	case d.Started && d.Err != nil:
		conv.failDelivery(fmt.Sprintf("Started %s, but the prompt failed: %v", displaytext.OneLine(d.Agent.Title()), d.Err))
		if !errors.Is(d.Err, agent.ErrStillIdle) {
			conv.Refused = d.asked
		}
		result.Outcome = FirstPromptFailed
	case d.stillIdle:
		conv.failDelivery("The agent took the text but did not start on it: check its tab (Terminal).")
		result.Outcome = PromptNotStartedOn
	case d.Err != nil:
		conv.failDelivery(fmt.Sprintf("Not sent: %v", d.Err))
		conv.Refused = d.asked
		result.Outcome = PromptNotSent
	default:
		markSent(&conv.Kept, d)
		conv.Kept.Revise()
		for _, chat := range chats {
			chat.delivered(d)
		}
	}
	return result
}

// Report says why the prompt has no turn to wait for, for an interface that
// does not show conv.
func (r DeliveryResult) Report(conv *Conversation) string {
	title := displaytext.OneLine(conv.Agent.Title())
	switch r.Outcome {
	case NoAgentStarted:
		return fmt.Sprintf("Could not start an agent: %v", r.Err)
	case FirstPromptFailed:
		return fmt.Sprintf("%s started, but the prompt failed: %v", title, r.Err)
	case PromptNotStartedOn:
		return title + " did not start on the prompt"
	}
	return fmt.Sprintf("Not sent to %s: %v", title, r.Err)
}

// ReportLeft says how a prompt of a store the interface left ended, and
// whether it failed. Its answer is not waited for.
func (d PromptDelivery) ReportLeft() (report string, failed bool) {
	title, what := displaytext.OneLine(d.Agent.Title()), "prompt"
	if d.Started {
		what = "start"
	}
	switch {
	case d.Err != nil:
		return fmt.Sprintf("The agent %s in the store you left failed: %v", what, d.Err), true
	case d.LinkErr != nil:
		return fmt.Sprintf("%s works in the store you left, but is not linked to every issue: %v", title, d.LinkErr), true
	}
	return title + " works in the store you left; its answer is not reported", false
}

// ApplyLeftDelivery is ApplyDelivery for a prompt of a store the interface
// left: it changes neither the conversation nor the live agents. It returns
// the write of the agent's session, and of the sent marks when the agent took
// the prompt, into the file of that store, nil when none is kept there. Back
// in that store, the conversation goes on with this agent, and CatchUp reads
// the answer it missed.
func ApplyLeftDelivery(logger *slog.Logger, agents *AgentState, d PromptDelivery) func() {
	endDelivery(agents, d)
	if d.dir == "" || d.store == "" {
		return nil
	}
	took := d.Err == nil && (!d.Started || d.Agent.Session != "")
	return func() {
		err := agentsession.Amend(d.dir, d.store, d.created, func(s *agentsession.Session) {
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
}

// endDelivery ends the work PreparePrompt recorded as in flight, which
// outlives a store switch.
func endDelivery(agents *AgentState, d PromptDelivery) {
	d.Conv.sendingIn = ""
	agents.EndPrompt()
	if d.Resumed != "" {
		agents.EndResume(d.Resumed)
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
// added it already: it is then there once. It returns the status the agent reported, zero when it
// reported none.
func ApplyAnswer(agents *AgentState, a Answer) StatusReport {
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
	var report StatusReport
	turn := agentsession.Turn{Role: agentsession.RoleNote, At: time.Now(), Ends: true}
	switch {
	case a.Err != nil:
		turn.Text = fmt.Sprintf("%s%v", agentsession.NoAnswerPrefix, a.Err)
	case a.StoppedOn == agent.NeedsYou:
		turn.Text = agentsession.WaitsForYou
	default:
		report, _ = ParseStatusReport(a.Reply)
		turn = agentsession.Turn{Role: agentsession.RoleAgent, Text: WithoutStatusLine(a.Reply), At: turn.At}
	}
	conv.Kept.Answer(turn)
	conv.Kept.Updated = time.Now()
	conv.Kept.Revise()
	return report
}

// Report says how the turn ended, for an interface that does not show the
// conversation. status is what ApplyAnswer returned.
func (a Answer) Report(status StatusReport) string {
	title := displaytext.OneLine(a.Conv.Agent.Title())
	switch summary := strings.TrimSpace(status.Summary); {
	case a.Err != nil:
		return fmt.Sprintf("%s did not answer: %v", title, a.Err)
	case a.StoppedOn == agent.NeedsYou:
		return title + " waits for you"
	case summary != "":
		return title + " answered: " + summary
	}
	return title + " answered"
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

package core

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

// flow is an interface with one conversation on demo-1, on the store
// /stores/a, whose agents are known. The host starts and resumes idleAgent.
type flow struct {
	services      Services
	host          *fakes.FakeAgentHost
	repo          *fakes.TrackedRepository
	agents        *AgentState
	conversations *Conversations
	conv          *Conversation
	chat          *Chat
}

func newFlow(t *testing.T, live ...agent.Agent) *flow {
	t.Helper()
	repo := fakes.NewTracked()
	repo.Memory.Seed(memory.Issue{ID: "demo-1", Title: "Selected"})
	host := &fakes.FakeAgentHost{Started: idleAgent, Resumed: idleAgent}
	f := &flow{
		services: Services{Repo: repo, Agents: host, ProjectRoot: "/project", AgentSessions: t.TempDir(), ActiveStorePath: "/stores/a"},
		host:     host, repo: repo, agents: polled(t, live...), conversations: &Conversations{},
	}
	f.chat = &Chat{Conv: &Conversation{}, Chips: AgentContext{Issue: selectedIssue("demo-1", "open")}.Chips()}
	f.conv = f.chat.Conv
	f.conversations.Take(quiet, f.services.ReadConversations())
	return f
}

var quiet = slog.New(slog.DiscardHandler)

// prepare prepares the prompt text.
func (f *flow) prepare(t *testing.T, text string) PromptWork {
	t.Helper()
	work, ok := f.services.PreparePrompt(quiet, f.agents, f.conversations, f.conv, PromptRequest{Shown: text, Text: text, Chips: f.chat.Chips})
	if !ok {
		t.Fatalf("the prompt %q was refused: %+v", text, f.conv.Kept.Turns)
	}
	return work
}

// record records how a prompt ended, and returns the follow-ups.
func (f *flow) record(d PromptDelivery) []FollowUp {
	return f.services.ApplyDelivery(quiet, f.agents, f.conversations, d, f.chat)
}

// deliver sends the prompt text and records how it ended.
func (f *flow) deliver(t *testing.T, text string) []FollowUp {
	t.Helper()
	return f.record(f.prepare(t, text).Run(context.Background()))
}

// recordAnswer records the answer of a turn, and returns the follow-ups.
func (f *flow) recordAnswer(a Answer) []FollowUp {
	return f.services.ApplyAnswer(quiet, f.agents, f.conversations, a)
}

// answer waits for the turn of the last prompt and records its answer.
func (f *flow) answer() []FollowUp {
	return f.recordAnswer(WaitForAnswer(context.Background(), f.host, f.conv, f.conv.Agent))
}

// run runs work and what follows it to the end, as an interface does, and returns
// the reports.
func (f *flow) run(work []FollowUp) []string {
	ctx := context.Background()
	var reports []string
	for ; len(work) > 0; work = work[1:] {
		switch next := work[0]; next.Kind {
		case FollowUpPoll:
			if f.agents.BeginPoll(time.Now()) {
				listed, err := f.host.List(ctx, f.services.ProjectRoot)
				work = append(work, f.services.ApplyPoll(quiet, f.agents, listed, err, f.chat)...)
			}
		case FollowUpSave:
			next.Save()
		case FollowUpFocus:
			_ = f.host.Focus(ctx, next.Agent)
		case FollowUpWait:
			work = append(work, f.recordAnswer(next.Wait(ctx))...)
		case FollowUpReport:
			reports = append(reports, next.Report)
		}
	}
	return reports
}

// steps names each follow-up, in order.
func steps(work []FollowUp) []string {
	var names []string
	for _, next := range work {
		name := map[FollowUpKind]string{
			FollowUpShowAgents: "show agents",
			FollowUpPoll:       "poll",
			FollowUpReload:     "reload " + strings.Join(slices.Compact(slices.Clone(next.IssueIDs)), " "),
			FollowUpSave:       "save",
			FollowUpDropLinks:  "drop links " + next.Agent.Label,
			FollowUpFocus:      "focus " + next.Agent.Label,
			FollowUpWait:       "wait",
			FollowUpReport:     "report",
		}[next.Kind]
		names = append(names, name)
	}
	return names
}

func assertSteps(t *testing.T, name string, work []FollowUp, want ...string) {
	t.Helper()
	if got := steps(work); !slices.Equal(got, want) {
		t.Errorf("%s: the follow-ups are %q, want %q", name, got, want)
	}
}

// reported is the report of work, zero for none.
func reported(work []FollowUp) FollowUp {
	for _, next := range work {
		if next.Kind == FollowUpReport {
			return next
		}
	}
	return FollowUp{}
}

// save writes the conversations to the session file.
func (f *flow) save() {
	f.conversations.Save(quiet, f.services.AgentSessions, f.services.ActiveStorePath)()
}

// open reads the session file and opens the conversation on demo-1.
func (f *flow) open() {
	f.conversations.Take(quiet, f.services.ReadConversations())
	f.chat = &Chat{}
	f.chat.Open(f.conversations, AgentContext{Issue: selectedIssue("demo-1", "open")})
	f.conv = f.chat.Conv
}

// texts is the texts of the transcript.
func (f *flow) texts() []string {
	var texts []string
	for _, turn := range f.conv.Kept.Turns {
		texts = append(texts, turn.Text)
	}
	return texts
}

func (f *flow) lastTurn() agentsession.Turn { return f.conv.Kept.Turns[len(f.conv.Kept.Turns)-1] }

// calls is the methods the host was called with, in order.
func (f *flow) calls() []string {
	var methods []string
	for _, call := range f.host.Calls() {
		methods = append(methods, call.Method)
	}
	return methods
}

// lastPrompt is the text of the last start or follow-up.
func (f *flow) lastPrompt() string {
	calls := f.host.Calls()
	for _, call := range slices.Backward(calls) {
		if call.Method == "Start" || call.Method == "Prompt" {
			return call.Spec.Prompt
		}
	}
	return ""
}

func TestAPreparedPromptIsInTheTranscriptBeforeItIsSent(t *testing.T) {
	t.Parallel()
	f := newFlow(t)

	work, ok := f.services.PreparePrompt(quiet, f.agents, f.conversations, f.conv,
		PromptRequest{Shown: "/review", Text: "Review demo-1.", Chips: f.chat.Chips, MayChange: true})

	kept := f.conv.Kept
	if !ok || !f.conv.Busy || !f.agents.Working() || len(f.host.Calls()) != 0 {
		t.Fatalf("ok %v, busy %v, working %v, calls %v; want the prompt in flight and nothing sent", ok, f.conv.Busy, f.agents.Working(), f.calls())
	}
	if len(kept.Turns) != 1 || kept.Turns[0].Text != "/review" || kept.Turns[0].Sent || kept.Title != "/review" ||
		!reflect.DeepEqual(kept.IssueIDs, []string{"demo-1"}) || kept.Created.IsZero() {
		t.Errorf("kept = %+v, want the line of the operator, not sent, on demo-1", kept)
	}
	if kept.MayChange {
		t.Error("the conversation keeps the permission of an intent, want the switch of the operator")
	}
	if entries := f.conversations.SessionEntries(nil); len(entries) != 1 || entries[0].Conv != f.conv {
		t.Errorf("entries = %+v, want the conversation listed", entries)
	}
	work.Run(context.Background())
	if prompt := f.lastPrompt(); !strings.Contains(prompt, "Request: Review demo-1.") || !strings.Contains(prompt, "You may change") {
		t.Errorf("prompt = %q, want the text of the request with its permission", prompt)
	}
}

// startingHost calls starting when a start begins.
type startingHost struct {
	*fakes.FakeAgentHost
	starting func()
}

func (h startingHost) Start(ctx context.Context, spec agent.Spec) (agent.Agent, error) {
	h.starting()
	return h.FakeAgentHost.Start(ctx, spec)
}

// The program can end while the agent starts, so the file holds the prompt before.
func TestTheFileHoldsAPromptBeforeItIsSent(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	var kept []agentsession.Session
	f.services.Agents = startingHost{f.host, func() {
		kept, _ = agentsession.Load(f.services.AgentSessions, f.services.ActiveStorePath, time.Now())
	}}

	f.prepare(t, "hello").Run(context.Background())

	if len(kept) != 1 || len(kept[0].Turns) != 1 || kept[0].Turns[0].Text != "hello" {
		t.Errorf("the file held %+v at the start, want the prompt", kept)
	}
}

func TestAPromptThatMayNotGoLeavesANoteAlone(t *testing.T) {
	t.Parallel()
	needsYou := idleAgent
	needsYou.Status = agent.NeedsYou
	for name, tc := range map[string]struct {
		live    []agent.Agent
		session string
		change  func(*flow)
		note    string
	}{
		"last prompt waits": {change: func(f *flow) { f.conv.Busy = true }, note: "The agent is still on the last prompt. Wait for its answer."},
		"agent runs":        {live: []agent.Agent{runningAgent}, session: runningAgent.Session, note: "Not sent: the agent is running. Terminal brings it to the front."},
		"agent needs you":   {live: []agent.Agent{needsYou}, session: needsYou.Session, note: "Not sent: the agent is needs you. Terminal brings it to the front."},
		"agents not known": {session: "s-4", change: func(f *flow) { f.agents.LeaveStore() },
			note: "Not sent: the agents of the project are not known yet. Try again in a few seconds."},
		"agent is resumed": {session: "s-4", change: func(f *flow) { f.agents.BeginResume("s-4") }, note: "Not sent: the agent is being resumed."},
	} {
		f := newFlow(t, tc.live...)
		f.conv.Kept.Session = tc.session
		if tc.change != nil {
			tc.change(f)
		}
		busy, working := f.conv.Busy, f.agents.Working()

		_, ok := f.services.PreparePrompt(quiet, f.agents, f.conversations, f.conv, PromptRequest{Shown: "go", Text: "go"})

		if ok || len(f.conv.Kept.Turns) != 1 || f.lastTurn().Role != agentsession.RoleNote || f.lastTurn().Text != tc.note {
			t.Errorf("%s: ok %v, turns %+v; want the note %q alone", name, ok, f.conv.Kept.Turns, tc.note)
		}
		if f.conv.Busy != busy || f.agents.Working() != working || !f.conv.Kept.Revised.IsZero() {
			t.Errorf("%s: the refusal changed the state", name)
		}
	}
}

func TestAFirstPromptStartsAnAgentThatAnswers(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.host.Said = "Partly.\n" + `{"status":"question","summary":"Which part?"}`

	assertSteps(t, "delivery", f.deliver(t, "is this true?"), "show agents", "poll", "reload demo-1", "save", "wait")

	if !f.conv.Busy || f.agents.Working() {
		t.Fatalf("busy %v, working %v; want the prompt taken and its answer to come", f.conv.Busy, f.agents.Working())
	}
	if kept := f.conv.Kept; f.conv.Agent != idleAgent || kept.Session != idleAgent.Session || !kept.ContextSent || !kept.Turns[0].Sent {
		t.Errorf("conversation = %+v, want the agent, its session and the prompt marked sent", f.conv)
	}
	if labels := storedLabels(t, f.repo, "demo-1"); !reflect.DeepEqual(labels, []string{linkedTo(t, idleAgent.Session)}) {
		t.Errorf("labels = %v, want the link label", labels)
	}
	if strings.Contains(f.lastPrompt(), "\n") {
		t.Errorf("prompt = %q, want one line", f.lastPrompt())
	}

	work := f.answer()

	assertSteps(t, "answer", work, "show agents", "poll", "reload demo-1", "save", "report")
	if report := reported(work); report.Report != "Tab 4 answered: Which part?" || report.Outcome != OutcomeNeedsYou || report.Conv != f.conv || f.conv.Busy {
		t.Errorf("report %+v, busy %v; want the report of the agent and the turn ended", report, f.conv.Busy)
	}
	if turn := f.lastTurn(); turn.Role != agentsession.RoleAgent || turn.Text != "Partly." {
		t.Errorf("last turn = %+v, want the answer without its status line", turn)
	}
	if got := f.calls(); !reflect.DeepEqual(got, []string{"Start", "Wait", "Read"}) {
		t.Errorf("host calls = %v, want a start, a wait and a read", got)
	}
}

// An interface that only runs the follow-ups takes a prompt to its answer.
func TestTheFollowUpsLeadFromAPromptToItsAnswer(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.host.Started.Status = agent.Running
	f.host.Said = "Yes."

	reports := f.run(f.deliver(t, "is this true?"))

	if !slices.Equal(reports, []string{"Tab 4 answered"}) || !slices.Equal(f.texts(), []string{"is this true?", "Yes."}) {
		t.Errorf("reports %q, transcript %q; want the answer in both", reports, f.texts())
	}
	if got, want := f.calls(), []string{"Start", "List", "Wait", "Read", "List"}; !slices.Equal(got, want) {
		t.Errorf("host calls = %v, want %v", got, want)
	}
	kept, err := agentsession.Load(f.services.AgentSessions, f.services.ActiveStorePath, time.Now())
	if err != nil || len(kept) != 1 || len(kept[0].Turns) != 2 || kept[0].Session != idleAgent.Session {
		t.Errorf("kept = %+v, %v; want the agent and both turns", kept, err)
	}
}

// The agents can be unknown when a chat opens. The first poll that answers brings
// the missed answer, once, also to two chats on one conversation.
func TestAPollBringsTheAnswerThatAShownConversationMissed(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.agents.LeaveStore()
	f.conv.Kept.Session = idleAgent.Session
	f.conv.Kept.Turns = []agentsession.Turn{{Role: agentsession.RoleYou, Text: "go on", Sent: true}}
	poll := func(listed []agent.Agent, err error, shown ...*Chat) []FollowUp {
		f.agents.BeginPoll(time.Now())
		return f.services.ApplyPoll(quiet, f.agents, listed, err, shown...)
	}

	assertSteps(t, "failed poll", poll(nil, errors.New("revier list: exit status 1"), f.chat), "show agents")
	assertSteps(t, "no chat shown", poll([]agent.Agent{idleAgent}, nil), "show agents")
	missed := poll([]agent.Agent{idleAgent}, nil, f.chat, &Chat{Conv: f.conv})
	assertSteps(t, "chat shown", missed, "show agents", "wait")
	assertSteps(t, "a wait runs", poll([]agent.Agent{idleAgent}, nil, f.chat), "show agents")

	f.host.Said = "Done at last."
	f.run(missed[1:])
	if f.lastTurn().Text != "Done at last." {
		t.Errorf("last turn = %+v, want the missed answer", f.lastTurn())
	}
	assertSteps(t, "answered", poll([]agent.Agent{idleAgent}, nil, f.chat), "show agents")
}

// An interface need not draw the agents again after a poll that changed nothing a
// screen shows.
func TestAPollSaysWhetherItListedTheSame(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.agents = &AgentState{}
	down := errors.New("revier list: exit status 1")
	for _, tc := range []struct {
		name      string
		listed    []agent.Agent
		err       error
		unchanged bool
	}{
		{name: "first answer, no agent"},
		{name: "no agent again", unchanged: true},
		{name: "an agent", listed: []agent.Agent{idleAgent}},
		{name: "the agent again", listed: []agent.Agent{idleAgent}, unchanged: true},
		{name: "failure", err: down},
		{name: "the failure again", err: errors.New(down.Error()), unchanged: true},
		{name: "another failure", err: agent.ErrNoProject},
	} {
		f.agents.BeginPoll(time.Now())
		work := f.services.ApplyPoll(quiet, f.agents, tc.listed, tc.err)
		assertSteps(t, tc.name, work, "show agents")
		if work[0].Unchanged != tc.unchanged {
			t.Errorf("%s: unchanged = %v, want %v", tc.name, work[0].Unchanged, tc.unchanged)
		}
	}
}

// The agent that Terminal starts comes to the front, and only once it took the
// prompt.
func TestAnAgentStartedForItsTabComesToTheFront(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		startErr error
		steps    []string
	}{
		"started":       {steps: []string{"show agents", "poll", "reload demo-1", "save", "focus Tab 4", "wait"}},
		"prompt failed": {startErr: errors.New("timed out"), steps: []string{"show agents", "poll", "reload demo-1", "save", "report"}},
	} {
		f := newFlow(t)
		f.host.StartErr = tc.startErr
		step := f.chat.Terminal(f.services, f.agents, "")
		work, _ := f.services.PreparePrompt(quiet, f.agents, f.conversations, f.conv, step.Prompt)
		assertSteps(t, name, f.record(work.Run(context.Background())), tc.steps...)
	}
}

// A poll that began before the start or before the end of a turn does not show
// it. No second poll starts beside it: its result is dropped.
func TestADeliveryAndAnAnswerOutdateThePollInFlight(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.agents.BeginPoll(time.Now())

	assertSteps(t, "delivery", f.deliver(t, "go"), "show agents", "reload demo-1", "save", "wait")
	assertSteps(t, "poll from before the start", f.services.ApplyPoll(quiet, f.agents, nil, nil), "poll")
	if len(f.agents.Live()) != 1 {
		t.Errorf("live = %+v, want the started agent kept", f.agents.Live())
	}

	f.agents.BeginPoll(time.Now())
	assertSteps(t, "answer", f.answer(), "show agents", "reload demo-1", "save", "report")
	assertSteps(t, "poll from before the end of the turn", f.services.ApplyPoll(quiet, f.agents, []agent.Agent{runningAgent}, nil), "poll")
}

// A later prompt can carry another issue than the first one, link it and lead the
// agent to change it.
func TestTheIssuesOfALaterPromptAreReadAgain(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.repo.Memory.Seed(memory.Issue{ID: "demo-2", Title: "Other"})
	f.deliver(t, "one")
	f.answer()
	f.chat.Chips = AgentContext{Issue: selectedIssue("demo-2", "open")}.Chips()

	assertSteps(t, "delivery", f.deliver(t, "two"), "reload demo-1 demo-2", "save", "wait")
	assertSteps(t, "answer", f.answer(), "show agents", "poll", "reload demo-1 demo-2", "save", "report")
}

func TestTheReportOfAnAnswerSaysWhatTheAgentReported(t *testing.T) {
	t.Parallel()
	for reply, want := range map[string]FollowUp{
		"Done.": {Report: "Tab 4 answered", Outcome: OutcomeDone},
		`{"status":"done","summary":"Renamed it."}`:    {Report: "Tab 4 answered: Renamed it.", Outcome: OutcomeDone},
		`{"status":"failed","summary":"No\n access."}`: {Report: "Tab 4 answered: No  access.", Outcome: OutcomeFailed},
	} {
		f := newFlow(t)
		f.host.Said = reply
		f.deliver(t, "go")
		if got := reported(f.answer()); got.Report != want.Report || got.Outcome != want.Outcome {
			t.Errorf("%s: report = %+v, want %q with outcome %d", reply, got, want.Report, want.Outcome)
		}
	}
}

func TestAFollowUpGoesToTheSameAgent(t *testing.T) {
	t.Parallel()

	t.Run("live", func(t *testing.T) {
		f := newFlow(t, idleAgent)
		f.conv.Kept.Session = idleAgent.Session
		assertSteps(t, "no agent opened", f.deliver(t, "and then?"), "reload demo-1", "save", "wait")
		if got := f.calls(); !reflect.DeepEqual(got, []string{"Prompt"}) {
			t.Errorf("host calls = %v, want one prompt", got)
		}
	})

	t.Run("gone", func(t *testing.T) {
		f := newFlow(t)
		f.conv.Kept.Session = idleAgent.Session
		work := f.prepare(t, "and then?")
		if !f.agents.Resuming(idleAgent.Session) {
			t.Error("the resume is not in flight, so a second one could open a second tab")
		}
		assertSteps(t, "agent opened", f.record(work.Run(context.Background())), "show agents", "poll", "reload demo-1", "save", "wait")
		if f.agents.Working() || f.conv.Agent != idleAgent {
			t.Errorf("working %v, agent %+v; want the resumed agent at work on the prompt", f.agents.Working(), f.conv.Agent)
		}
		if got := f.calls(); !reflect.DeepEqual(got, []string{"Resume", "Prompt"}) {
			t.Errorf("host calls = %v, want a resume and then a prompt", got)
		}
	})
}

func TestAPromptThatFailedHasNoTurnToWaitFor(t *testing.T) {
	t.Parallel()
	down := errors.New("revier is down")
	noSession := agent.Agent{Ref: "demo:home:9", Label: "Tab 9"}
	for name, tc := range map[string]struct {
		live    []agent.Agent
		session string
		host    func(*fakes.FakeAgentHost)
		steps   []string
		report  string
		outcome Outcome
		note    string
	}{
		"start": {host: func(h *fakes.FakeAgentHost) { h.Started, h.StartErr = agent.Agent{}, down },
			steps: []string{"save", "report"}, outcome: OutcomeFailed,
			report: "Could not start an agent: revier is down", note: "Could not start an agent: revier is down"},
		"start with no session": {host: func(h *fakes.FakeAgentHost) { h.Started = noSession },
			steps: []string{"save", "report"}, outcome: OutcomeFailed,
			report: "Could not start an agent: the agent host reported no session", note: "Could not start an agent: the agent host reported no session"},
		"prompt of a start": {host: func(h *fakes.FakeAgentHost) { h.StartErr = down },
			steps: []string{"show agents", "poll", "reload demo-1", "save", "report"}, outcome: OutcomeFailed,
			report: "Tab 4 started, but the prompt failed: revier is down", note: "Started Tab 4, but the prompt failed: revier is down"},
		"follow-up": {live: []agent.Agent{idleAgent}, session: "s-4", host: func(h *fakes.FakeAgentHost) { h.PromptErr = down },
			steps: []string{"save", "report"}, outcome: OutcomeFailed,
			report: "Not sent to Tab 4: revier is down", note: "Not sent: revier is down"},
		"follow-up not started on": {live: []agent.Agent{idleAgent}, session: "s-4", host: func(h *fakes.FakeAgentHost) { h.PromptErr = agent.ErrStillIdle },
			steps: []string{"save", "report"}, outcome: OutcomeNeedsYou,
			report: "Tab 4 did not start on the prompt", note: "The agent took the text but did not start on it: check its tab (Terminal)."},
		"resume": {session: "s-4", host: func(h *fakes.FakeAgentHost) { h.ResumeErr = down },
			steps: []string{"save", "report"}, outcome: OutcomeFailed,
			report: "Not sent to Tab 4: resume: revier is down", note: "Not sent: resume: revier is down"},
		"follow-up of a resume": {session: "s-4", host: func(h *fakes.FakeAgentHost) { h.PromptErr = down },
			steps: []string{"show agents", "poll", "save", "report"}, outcome: OutcomeFailed,
			report: "Not sent to Tab 4: revier is down", note: "Not sent: revier is down"},
	} {
		f := newFlow(t, tc.live...)
		if tc.session != "" {
			f.conv.Agent, f.conv.Kept.Session = idleAgent, tc.session
		}
		tc.host(f.host)

		work := f.deliver(t, "go")

		assertSteps(t, name, work, tc.steps...)
		if report := reported(work); report.Report != tc.report || report.Outcome != tc.outcome || report.Conv != f.conv {
			t.Errorf("%s: report = %+v, want %q with outcome %d", name, report, tc.report, tc.outcome)
		}
		if f.conv.Busy || f.agents.Working() || f.conv.Kept.ContextSent || f.conv.Kept.Turns[0].Sent {
			t.Errorf("%s: conversation %+v, working %v; want the prompt ended and not sent", name, f.conv, f.agents.Working())
		}
		if turn := f.lastTurn(); turn.Role != agentsession.RoleNote || turn.Text != tc.note {
			t.Errorf("%s: last turn = %+v, want the note %q", name, turn, tc.note)
		}
	}
}

// An agent that is not linked works on the issue all the same.
func TestAnAgentThatIsNotLinkedIsWaitedFor(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.repo.SetError(fakes.MethodUpdateIssue, errors.New("store locked"))

	assertSteps(t, "not linked", f.deliver(t, "go"), "show agents", "poll", "reload demo-1", "save", "wait")
	if note := f.lastTurn().Text; note != "Not linked to every issue: demo-1: store locked" {
		t.Errorf("note = %q, want the issue that is not linked", note)
	}
}

// A first prompt the agent did not take leaves the context to go again with
// the next one.
func TestTheContextGoesAgainAfterAFailedFirstPrompt(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.host.StartErr = errors.New("the prompt timed out")
	f.deliver(t, "first")
	f.agents.add(idleAgent)

	f.deliver(t, "try again")

	if got := f.calls(); !reflect.DeepEqual(got, []string{"Start", "Prompt"}) || !strings.Contains(f.lastPrompt(), "taskmgr issue demo-1") {
		t.Errorf("calls %v, last prompt %q; want a follow-up with the context", got, f.lastPrompt())
	}
}

// A selected text goes with each prompt until the agent took one with it.
func TestASelectedTextGoesUntilTheAgentTookIt(t *testing.T) {
	t.Parallel()
	const selection = "selected this text on screen: \"two seconds\""
	f := newFlow(t, idleAgent)
	f.conv.Kept.Session = idleAgent.Session
	f.chat.Chips = AgentContext{SelectedText: "two seconds"}.Chips()

	f.host.PromptErr = errors.New("revier is down")
	f.deliver(t, "why?")
	f.host.PromptErr = nil
	f.deliver(t, "why?")
	if !strings.Contains(f.lastPrompt(), selection) {
		t.Fatalf("prompt after a failed one = %q, want the selected text again", f.lastPrompt())
	}
	f.answer()

	f.deliver(t, "and?")
	if strings.Contains(f.lastPrompt(), selection) {
		t.Errorf("second prompt = %q, want it without the text sent before", f.lastPrompt())
	}
}

// A delivery that lands after a store switch goes to the file of the store it
// began on, and into nothing of the store on screen.
func TestADeliveryAfterAStoreSwitchGoesToTheFileOfItsStore(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		session string
		live    []agent.Agent
		host    func(*fakes.FakeAgentHost)
		// want is the session in the file, and sent that the prompt is marked
		// sent there.
		want string
		sent bool
	}{
		"start":                   {want: "s-4", sent: true},
		"start, prompt failed":    {host: func(h *fakes.FakeAgentHost) { h.StartErr = errors.New("timed out") }, want: "s-4"},
		"start with no session":   {host: func(h *fakes.FakeAgentHost) { h.Started = agent.Agent{Ref: "demo:home:9"} }},
		"follow-up":               {session: "s-4", live: []agent.Agent{idleAgent}, want: "s-4", sent: true},
		"follow-up after resume":  {session: "s-4", want: "s-4", sent: true},
		"follow-up not delivered": {session: "s-4", host: func(h *fakes.FakeAgentHost) { h.PromptErr = errors.New("down") }, want: "s-4"},
	} {
		f := newFlow(t, tc.live...)
		f.conv.Kept.Session = tc.session
		if tc.host != nil {
			tc.host(f.host)
		}
		work := f.prepare(t, "hello")
		before := f.conv.Kept
		before.Turns = slices.Clone(before.Turns)
		dir := f.services.AgentSessions

		f.agents.LeaveStore()
		f.conversations.LeaveStore()
		f.conversations.Take(quiet, Services{AgentSessions: dir, ActiveStorePath: "/stores/b"}.ReadConversations())
		left := ApplyLeftDelivery(quiet, f.agents, work.Run(context.Background()))
		assertSteps(t, name, left, "save", "report")
		left[0].Save()

		kept, err := agentsession.Load(dir, "/stores/a", time.Now())
		if err != nil || len(kept) != 1 || kept[0].Session != tc.want || kept[0].ContextSent != tc.sent || kept[0].Turns[0].Sent != tc.sent {
			t.Errorf("%s: kept = %+v, %v; want session %q and sent %v in the store left", name, kept, err, tc.want, tc.sent)
		}
		if named := slices.Equal(kept[0].NamedIssues, []string{"demo-1"}); named != tc.sent {
			t.Errorf("%s: the prompts named %q, want demo-1: %v", name, kept[0].NamedIssues, tc.sent)
		}
		if !reflect.DeepEqual(f.conv.Kept, before) || f.agents.Live() != nil || f.agents.Working() {
			t.Errorf("%s: conversation %+v, live %+v, working %v; want none of it changed and nothing in flight",
				name, f.conv.Kept, f.agents.Live(), f.agents.Working())
		}
		if entries := f.conversations.SessionEntries(nil); len(entries) != 0 {
			t.Errorf("%s: entries of the store on screen = %+v, want none", name, entries)
		}
	}
}

// The write before the prompt can fail, on a lock that another process holds. The
// delivery to a store left then brings the conversation and the prompt with it.
func TestADeliveryOfAStoreLeftKeepsWhatTheFirstSaveLost(t *testing.T) {
	t.Parallel()
	for name, kept := range map[string]bool{"start": false, "follow-up": true} {
		f := newFlow(t, idleAgent)
		dir := f.services.AgentSessions
		if kept {
			f.run(f.deliver(t, "first"))
		}
		work := f.prepare(t, "hello")
		breakDir(t, dir)
		d := work.Run(context.Background())

		log := &bytes.Buffer{}
		save := ApplyLeftDelivery(slog.New(slog.NewTextHandler(log, nil)), f.agents, d)[0].Save
		save()
		if got := strings.Count(log.String(), "agent sessions not saved"); got != 1 {
			t.Errorf("%s: %d records of the failed write, want 1:\n%s", name, got, log)
		}

		mendDir(t, dir)
		save()
		sessions, err := agentsession.Load(dir, "/stores/a", time.Now())
		if err != nil || len(sessions) != 1 || sessions[0].Session != "s-4" {
			t.Errorf("%s: the file holds %+v, %v; want one conversation with the session s-4", name, sessions, err)
			continue
		}
		prompts := slices.DeleteFunc(sessions[0].Turns, func(turn agentsession.Turn) bool { return turn.Role != agentsession.RoleYou })
		if last := prompts[len(prompts)-1]; last.Text != "hello" || !last.Sent || !sessions[0].ContextSent {
			t.Errorf("%s: the file holds %+v, want the prompt marked sent", name, sessions[0])
		}
	}
}

// breakDir puts a file in the place of dir, so that nothing is written to it.
func breakDir(t *testing.T, dir string) {
	t.Helper()
	if err := errors.Join(os.Rename(dir, dir+".away"), os.WriteFile(dir, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
}

func mendDir(t *testing.T, dir string) {
	t.Helper()
	if err := errors.Join(os.Remove(dir), os.Rename(dir+".away", dir)); err != nil {
		t.Fatal(err)
	}
}

// The report names one failure, and the log has the link label that the store
// refused, whatever became of the prompt.
func TestALinkTheStoreRefusedIsLogged(t *testing.T) {
	t.Parallel()
	log := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(log, nil))
	d := PromptDelivery{Conv: &Conversation{}, Agent: idleAgent, Started: true, LinkErr: domain.RepositoryError{Code: domain.ErrorCodeTimeout, Operation: "update issue", Message: "store busy"}}
	for name, tc := range map[string]struct {
		err    error
		report string
	}{
		"prompt taken":  {report: "Tab 4 works in the store you left, but is not linked to every issue: update issue: store busy"},
		"prompt failed": {err: errors.New("timed out"), report: "The agent start in the store you left failed: timed out"},
	} {
		log.Reset()
		d.Err = tc.err
		report := reported(ApplyLeftDelivery(logger, &AgentState{}, d))
		if report.Report != tc.report || report.Outcome != OutcomeFailed || report.Conv != nil {
			t.Errorf("%s: report = %+v, want %q", name, report, tc.report)
		}
		if got := strings.Count(log.String(), "issue write failed"); got != 1 {
			t.Errorf("%s: %d records of the refused label, want 1:\n%s", name, got, log)
		}
	}
}

func TestADeliveryOfAStoreLeftThatKeepsNoFileWritesNothing(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.services.AgentSessions = ""
	work, _ := f.services.PreparePrompt(quiet, f.agents, f.conversations, f.conv, PromptRequest{Shown: "go", Text: "go"})
	assertSteps(t, "store left", ApplyLeftDelivery(quiet, f.agents, work.Run(context.Background())), "report")
}

// A turn that ended with no answer to read leaves a note. An agent that needs
// the operator has not finished, so it is not read.
func TestATurnWithNoAnswerLeavesANote(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		host    func(*fakes.FakeAgentHost)
		note    string
		report  string
		outcome Outcome
		status  agent.Status
		calls   []string
	}{
		"wait fails": {host: func(h *fakes.FakeAgentHost) { h.WaitErr = errors.New("timed out") },
			note: "No answer: timed out", report: "Tab 3 did not answer: timed out", outcome: OutcomeFailed, status: agent.Running, calls: []string{"Wait"}},
		"read fails": {host: func(h *fakes.FakeAgentHost) { h.ReadErr = errors.New("no message") },
			note: "No answer: no message", report: "Tab 3 did not answer: no message", outcome: OutcomeFailed, status: agent.Running, calls: []string{"Wait", "Read"}},
		"agent needs you": {host: func(h *fakes.FakeAgentHost) { h.StoppedOn = agent.NeedsYou },
			note: "The agent waits for you in its tab: Terminal brings it to the front.", report: "Tab 3 waits for you", outcome: OutcomeNeedsYou, status: agent.NeedsYou, calls: []string{"Wait"}},
	} {
		f := newFlow(t, runningAgent)
		f.conv.Agent, f.conv.Kept.Session, f.conv.Busy = runningAgent, runningAgent.Session, true
		tc.host(f.host)

		report := reported(f.answer())

		if report.Report != tc.report || report.Outcome != tc.outcome || report.Conv != f.conv {
			t.Errorf("%s: report = %+v, want %q with outcome %d", name, report, tc.report, tc.outcome)
		}
		if f.conv.Busy || f.lastTurn().Text != tc.note || f.conv.Kept.Updated.IsZero() {
			t.Errorf("%s: conversation %+v; want the turn ended with the note %q", name, f.conv, tc.note)
		}
		if live, _ := f.agents.AgentOf(f.conv); live.Status != tc.status {
			t.Errorf("%s: live agent = %+v, want it %s", name, live, tc.status)
		}
		if got := f.calls(); !reflect.DeepEqual(got, tc.calls) {
			t.Errorf("%s: host calls = %v, want %v", name, got, tc.calls)
		}
	}
}

// The end of a turn is the agent's status until the next poll answers: a poll
// begun during the turn, or the start, said running, and a follow-up must not
// be refused for it.
func TestTheEndOfATurnReplacesARunningStatus(t *testing.T) {
	t.Parallel()
	f := newFlow(t, runningAgent)
	f.conv.Agent, f.conv.Kept.Session, f.conv.Busy = runningAgent, runningAgent.Session, true

	f.answer()

	if live, ok := f.agents.AgentOf(f.conv); !ok || live.Status != agent.Idle {
		t.Errorf("AgentOf = %+v, %v; want the agent idle", live, ok)
	}
	f.prepare(t, "and then?")
}

// Only a prompt the agent took and nobody waits for has an answer to catch up
// on.
func TestCatchUpGetsTheAnswerOfASentPromptOnly(t *testing.T) {
	t.Parallel()
	sent := agentsession.Turn{Role: agentsession.RoleYou, Text: "go on", Sent: true}
	needsYou := runningAgent
	needsYou.Status = agent.NeedsYou
	idle := runningAgent
	idle.Status = agent.Idle
	for name, tc := range map[string]struct {
		live  []agent.Agent
		turns []agentsession.Turn
		busy  bool
		calls []string
	}{
		"idle agent":            {live: []agent.Agent{idle}, turns: []agentsession.Turn{sent}, calls: []string{"Wait", "Read"}},
		"agent at work":         {live: []agent.Agent{runningAgent}, turns: []agentsession.Turn{sent}, calls: []string{"Wait", "Read"}},
		"agent needs you":       {live: []agent.Agent{needsYou}, turns: []agentsession.Turn{sent}},
		"gone agent":            {turns: []agentsession.Turn{sent}},
		"a wait runs":           {live: []agent.Agent{idle}, turns: []agentsession.Turn{sent}, busy: true},
		"prompt never arrived":  {live: []agent.Agent{idle}, turns: []agentsession.Turn{{Role: agentsession.RoleYou, Text: "lost"}}},
		"prompt with an answer": {live: []agent.Agent{idle}, turns: []agentsession.Turn{sent, {Role: agentsession.RoleAgent, Text: "done"}}},
		"no turn":               {live: []agent.Agent{idle}},
		"a note after a prompt": {live: []agent.Agent{idle}, turns: []agentsession.Turn{sent, {Role: agentsession.RoleNote, Text: "Not sent."}}, calls: []string{"Wait", "Read"}},
		"a note for an answer":  {live: []agent.Agent{idle}, turns: []agentsession.Turn{sent, {Role: agentsession.RoleNote, Text: "No answer: down", Ends: true}, {Role: agentsession.RoleNote, Text: "Not sent."}}},
	} {
		f := newFlow(t, tc.live...)
		f.host.Said = "Done at last."
		f.conv.Kept.Session, f.conv.Kept.Turns, f.conv.Busy = runningAgent.Session, tc.turns, tc.busy

		work := CatchUp(f.agents, f.host, f.conv)

		if (work != nil) != (tc.calls != nil) || f.conv.Busy != (tc.busy || work != nil) {
			t.Errorf("%s: work %v, busy %v; want work %v", name, work != nil, f.conv.Busy, tc.calls != nil)
			continue
		}
		if work == nil {
			continue
		}
		f.recordAnswer(work(context.Background()))
		if got := f.calls(); !reflect.DeepEqual(got, tc.calls) || f.lastTurn().Text != "Done at last." || f.conv.Busy {
			t.Errorf("%s: calls %v, last turn %+v; want %v and the answer", name, got, f.lastTurn(), tc.calls)
		}
	}
}

func TestJoinFillsAnEmptyTranscript(t *testing.T) {
	t.Parallel()

	t.Run("live", func(t *testing.T) {
		f := newFlow(t, idleAgent)
		f.host.Said = "Renamed it.\n" + `{"status":"done","summary":"ok"}`
		f.conv.Kept.Session = idleAgent.Session
		ApplyJoined(Join(f.agents, f.host, f.conv)(context.Background()))
		if turns := f.conv.Kept.Turns; len(turns) != 2 || turns[0].Text != "Renamed it." || turns[1].Text != historyNote {
			t.Errorf("turns = %+v, want the last answer and the note", turns)
		}
	})

	t.Run("a prompt came first", func(t *testing.T) {
		f := newFlow(t, idleAgent)
		f.conv.Kept.Session = idleAgent.Session
		read := Join(f.agents, f.host, f.conv)
		f.prepare(t, "status?")
		ApplyJoined(read(context.Background()))
		if turns := f.conv.Kept.Turns; len(turns) != 1 {
			t.Errorf("turns = %+v, want the prompt alone", turns)
		}
	})

	t.Run("gone", func(t *testing.T) {
		f := newFlow(t)
		f.conv.Kept.Session = "s-gone"
		if read := Join(f.agents, f.host, f.conv); read != nil || f.lastTurn().Text != historyNote {
			t.Errorf("read %v, turns %+v; want the note alone", read != nil, f.conv.Kept.Turns)
		}
	})

	t.Run("new", func(t *testing.T) {
		f := newFlow(t)
		if read := Join(f.agents, f.host, f.conv); read != nil || len(f.conv.Kept.Turns) != 0 {
			t.Errorf("read %v, turns %+v; want nothing", read != nil, f.conv.Kept.Turns)
		}
	})
}

// A second prompt during the start is refused with a note. The answer to the
// first one is still there after the store was left and opened again.
func TestARefusedPromptDoesNotHideTheAnswerOfTheOneBefore(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.host.Said = "The answer."
	work := f.prepare(t, "why")
	if _, ok := f.services.PreparePrompt(quiet, f.agents, f.conversations, f.conv, PromptRequest{Shown: "hurry", Text: "hurry"}); ok {
		t.Fatal("fixture: the second prompt was taken")
	}
	f.record(work.Run(context.Background()))
	f.conversations.Save(quiet, f.services.AgentSessions, f.services.ActiveStorePath)()

	f.conversations.LeaveStore()
	f.conversations.Take(quiet, f.services.ReadConversations())
	f.conv = f.conversations.SessionEntries(nil)[0].Conv
	f.agents = polled(t, idleAgent)
	catchUp := CatchUp(f.agents, f.host, f.conv)
	if catchUp == nil {
		t.Fatalf("nothing to catch up on in %+v", f.conv.Kept.Turns)
	}
	f.recordAnswer(catchUp(context.Background()))
	if f.lastTurn().Text != "The answer." {
		t.Errorf("last turn = %+v, want the answer", f.lastTurn())
	}
}

// From a prompt to its answer a close of the agent asks first, though the last
// poll is from before the prompt. Another agent closes at once.
func TestACloseAsksWhileAPromptWaitsForItsAnswer(t *testing.T) {
	t.Parallel()
	f := newFlow(t, idleAgent)
	f.conv.Kept.Session = idleAgent.Session
	leads := func(when string, want AgentCloseStep) {
		t.Helper()
		if got := f.agents.CloseStep(f.conversations, idleAgent); got != want {
			t.Errorf("%s: step %v, want %v", when, got, want)
		}
		if got := f.agents.CloseStep(f.conversations, agent.Agent{Ref: "demo:home:8", Status: agent.Idle}); got != CloseAgentNow {
			t.Errorf("%s: another agent: step %v, want %v", when, got, CloseAgentNow)
		}
	}
	leads("before the prompt", CloseAgentNow)
	work := f.prepare(t, "why")
	leads("during the send", CloseAgentAsks)
	f.conversations.LeaveStore()
	leads("back in the store, before its file is read", CloseAgentAsks)
	f.conversations.Take(quiet, f.services.ReadConversations())
	f.record(work.Run(context.Background()))
	leads("during the turn", CloseAgentAsks)
	f.answer()
	leads("after the answer", CloseAgentNow)

	if got, want := CloseAgentQuestion(idleAgent), idleAgent.Title()+" is running. Close it anyway?"; got != want {
		t.Errorf("the question is %q, want %q", got, want)
	}
}

// A poll can list a new agent, idle, before its start returns. A close of it then
// asks too: nothing says yet that it is the agent of the start. An agent with a
// conversation of its own is not that one.
func TestACloseAsksWhileAnAgentStarts(t *testing.T) {
	t.Parallel()
	other := agent.Agent{Ref: "demo:home:8", Session: "s-8", Status: agent.Idle}
	f := newFlow(t, idleAgent, other)
	f.conversations.Add(&Conversation{Agent: other, Kept: agentsession.Session{Session: other.Session}})
	leads := func(when string, a agent.Agent, want AgentCloseStep) {
		t.Helper()
		if got := f.agents.CloseStep(f.conversations, a); got != want {
			t.Errorf("%s: a close of %s: step %v, want %v", when, a.Ref, got, want)
		}
	}
	leads("before the start", idleAgent, CloseAgentNow)
	work := f.prepare(t, "why")
	leads("during the start", idleAgent, CloseAgentAsks)
	leads("during the start", other, CloseAgentNow)
	f.record(work.Run(context.Background()))
	leads("during the turn", idleAgent, CloseAgentAsks)
	f.answer()
	leads("after the answer", idleAgent, CloseAgentNow)
}

// A start of a store left makes a close ask in the other store only until it ends.
func TestAStartOfAStoreLeftEndsWithItsDelivery(t *testing.T) {
	t.Parallel()
	for name, startErr := range map[string]error{"started": nil, "failed": errors.New("no slot")} {
		f := newFlow(t, idleAgent)
		f.host.StartErr = startErr
		work := f.prepare(t, "why")
		f.conversations.LeaveStore()
		unrelated := agent.Agent{Ref: "other:home:2", Session: "s-2", Status: agent.Idle}
		if got := f.agents.CloseStep(f.conversations, unrelated); got != CloseAgentAsks {
			t.Errorf("%s: during the start: step %v, want %v", name, got, CloseAgentAsks)
		}
		ApplyLeftDelivery(quiet, f.agents, work.Run(context.Background()))
		if got := f.agents.CloseStep(f.conversations, unrelated); got != CloseAgentNow {
			t.Errorf("%s: after the start: step %v, want %v", name, got, CloseAgentNow)
		}
	}
}

// Back in the store before the start ended, the conversation is the one that
// the start is for: it takes no second prompt, and then has the agent.
func TestAStartLandsInTheConversationOfAStoreOpenedAgain(t *testing.T) {
	t.Parallel()
	for name, keeps := range map[string]bool{"kept": true, "no session file": false} {
		f := newFlow(t)
		if !keeps {
			f.services.AgentSessions = ""
		}
		work, _ := f.services.PreparePrompt(quiet, f.agents, f.conversations, f.conv, PromptRequest{Shown: "first", Text: "first", Chips: f.chat.Chips})
		other := Services{AgentSessions: f.services.AgentSessions, ActiveStorePath: "/stores/b"}
		for _, s := range []Services{other, f.services, other, f.services} {
			f.conversations.LeaveStore()
			f.conversations.Take(quiet, s.ReadConversations())
			if entries := f.conversations.SessionEntries(nil); len(entries) != 0 && s.ActiveStorePath == "/stores/b" {
				t.Fatalf("%s: the other store lists %+v", name, entries)
			}
		}

		chat := &Chat{}
		chat.Open(f.conversations, AgentContext{Issue: selectedIssue("demo-1", "open")})
		if _, ok := f.services.PreparePrompt(quiet, f.agents, f.conversations, chat.Conv, PromptRequest{Shown: "second", Text: "second"}); ok {
			t.Errorf("%s: a second prompt went during the start", name)
		}
		d := work.Run(context.Background())
		if f.conversations.Rejoin(other.ActiveStorePath, d) {
			t.Errorf("%s: the delivery joined the other store", name)
		}
		if !f.conversations.Rejoin(f.services.ActiveStorePath, d) {
			t.Fatalf("%s: the delivery did not find its conversation", name)
		}
		followUps := f.services.ApplyDelivery(quiet, f.agents, f.conversations, d, chat)
		if !slices.Contains(steps(followUps), "wait") || chat.Conv.Kept.Session != idleAgent.Session || !chat.Conv.Kept.Turns[0].Sent {
			t.Errorf("%s: %q on %+v, want the agent and the prompt sent", name, steps(followUps), chat.Conv.Kept)
		}
	}
}

// Two interfaces hold one conversation. What each asked is in the file, and in
// the transcript of both once it is opened again.
func TestTwoInterfacesKeepTheTurnsOfOneConversation(t *testing.T) {
	t.Parallel()
	web := newFlow(t)
	web.deliver(t, "first")
	web.answer()
	web.save()
	tui := newFlow(t, idleAgent)
	tui.services.AgentSessions = web.services.AgentSessions
	tui.open()

	for _, ask := range []struct {
		by   *flow
		text string
	}{{web, "web asks"}, {tui, "tui asks"}} {
		ask.by.host.Said = "To " + ask.text
		ask.by.agents = polled(t, idleAgent)
		ask.by.deliver(t, ask.text)
		ask.by.answer()
		ask.by.save()
	}

	want := []string{"first", "", "web asks", "To web asks", "tui asks", "To tui asks"}
	for name, f := range map[string]*flow{"web": web, "tui": tui} {
		before := f.conv
		f.open()
		got := f.texts()
		if f.conv != before || !slices.Equal(got, want) {
			t.Errorf("%s: turns = %q in the same conversation: %v; want %q", name, got, f.conv == before, want)
		}
	}
}

// midTurn is a host whose agent is at work until the first Wait: a Read before
// it gives the answer of the turn before.
type midTurn struct {
	*fakes.FakeAgentHost
	answer string
}

func (h midTurn) Wait(ctx context.Context, a agent.Agent) (agent.Status, error) {
	h.Said = h.answer
	return h.FakeAgentHost.Wait(ctx, a)
}

// An interface that opens the conversation while the other one waits gets the
// answer to that prompt, also when its last poll, from before the prompt, says
// idle. The answer both waited for is there once, whichever records it first.
func TestAPromptOfTheOtherInterfaceGetsItsOwnAnswerOnce(t *testing.T) {
	t.Parallel()
	web := newFlow(t)
	web.host.Said = "To first"
	web.deliver(t, "first")
	web.answer()
	web.save()
	tui := newFlow(t, idleAgent)
	tui.services.AgentSessions = web.services.AgentSessions
	web.deliver(t, "web asks")
	web.save()

	tui.open()
	tui.host.Said = "To first"
	catchUp := CatchUp(tui.agents, midTurn{tui.host, "To web asks"}, tui.conv)
	if catchUp == nil {
		t.Fatalf("nothing to catch up on in %q", tui.texts())
	}
	missed := catchUp(context.Background())
	web.host.Said = "To web asks"
	web.answer()
	web.save()
	tui.conversations.Take(quiet, tui.services.ReadConversations())
	tui.recordAnswer(missed)
	tui.save()
	web.open()

	want := []string{"first", "To first", "web asks", "To web asks"}
	for name, f := range map[string]*flow{"web": web, "tui": tui} {
		if got := f.texts(); !slices.Equal(got, want) || f.conv.Busy {
			t.Errorf("%s: turns = %q, busy %v; want %q", name, got, f.conv.Busy, want)
		}
	}
}

// A conversation of a file that names no issue names it no second time.
func TestAConversationOfAnOldFileDoesNotNameItsIssueAgain(t *testing.T) {
	t.Parallel()
	f := newFlow(t, idleAgent)
	now := time.Now()
	if err := agentsession.Save(f.services.AgentSessions, "/stores/a", []agentsession.Session{{
		Session: idleAgent.Session, IssueIDs: []string{"demo-1"}, ContextSent: true, Created: now, Updated: now,
	}}); err != nil {
		t.Fatal(err)
	}
	f.open()
	f.deliver(t, "two")
	if strings.Contains(f.lastPrompt(), "taskmgr issue demo-1") {
		t.Errorf("prompt = %q, want the issue not named again", f.lastPrompt())
	}
}

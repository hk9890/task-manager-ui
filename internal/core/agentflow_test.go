package core

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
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

// prepare prepares the prompt text, and runs its save.
func (f *flow) prepare(t *testing.T, text string) PromptWork {
	t.Helper()
	work, ok := f.services.PreparePrompt(quiet, f.agents, f.conversations, f.conv, PromptRequest{Shown: text, Text: text, Chips: f.chat.Chips})
	if !ok {
		t.Fatalf("the prompt %q was refused: %+v", text, f.conv.Kept.Turns)
	}
	work.Save()
	return work
}

// deliver sends the prompt text and records how it ended.
func (f *flow) deliver(t *testing.T, text string) DeliveryResult {
	t.Helper()
	return ApplyDelivery(f.agents, f.prepare(t, text).Run(context.Background()), f.chat)
}

// answer waits for the turn of the last prompt and records its answer.
func (f *flow) answer() StatusReport {
	return ApplyAnswer(f.agents, WaitForAnswer(context.Background(), f.host, f.conv, f.conv.Agent))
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

	result := f.deliver(t, "is this true?")

	if result != (DeliveryResult{Outcome: PromptTaken, Opened: true}) || !f.conv.Busy || f.agents.Working() {
		t.Fatalf("result %+v, busy %v, working %v; want the prompt taken and its answer to come", result, f.conv.Busy, f.agents.Working())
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

	report := f.answer()

	if report != (StatusReport{Status: ReportQuestion, Summary: "Which part?"}) || f.conv.Busy {
		t.Errorf("report %+v, busy %v; want the report of the agent and the turn ended", report, f.conv.Busy)
	}
	if turn := f.lastTurn(); turn.Role != agentsession.RoleAgent || turn.Text != "Partly." {
		t.Errorf("last turn = %+v, want the answer without its status line", turn)
	}
	if got := f.calls(); !reflect.DeepEqual(got, []string{"Start", "Wait", "Read"}) {
		t.Errorf("host calls = %v, want a start, a wait and a read", got)
	}
}

func TestAFollowUpGoesToTheSameAgent(t *testing.T) {
	t.Parallel()

	t.Run("live", func(t *testing.T) {
		f := newFlow(t, idleAgent)
		f.conv.Kept.Session = idleAgent.Session
		if result := f.deliver(t, "and then?"); result != (DeliveryResult{Outcome: PromptTaken}) {
			t.Errorf("result = %+v, want the prompt taken and no agent opened", result)
		}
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
		result := ApplyDelivery(f.agents, work.Run(context.Background()))
		if result != (DeliveryResult{Outcome: PromptTaken, Opened: true}) || f.agents.Working() || f.conv.Agent != idleAgent {
			t.Errorf("result %+v, working %v, agent %+v; want the resumed agent at work on the prompt", result, f.agents.Working(), f.conv.Agent)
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
		want    DeliveryOutcome
		opened  bool
		note    string
	}{
		"start": {host: func(h *fakes.FakeAgentHost) { h.Started, h.StartErr = agent.Agent{}, down },
			want: NoAgentStarted, note: "Could not start an agent: revier is down"},
		"start with no session": {host: func(h *fakes.FakeAgentHost) { h.Started = noSession },
			want: NoAgentStarted, note: "Could not start an agent: the agent host reported no session"},
		"prompt of a start": {host: func(h *fakes.FakeAgentHost) { h.StartErr = down },
			want: FirstPromptFailed, opened: true, note: "Started Tab 4, but the prompt failed: revier is down"},
		"follow-up": {live: []agent.Agent{idleAgent}, session: "s-4", host: func(h *fakes.FakeAgentHost) { h.PromptErr = down },
			want: PromptNotSent, note: "Not sent: revier is down"},
		"follow-up not started on": {live: []agent.Agent{idleAgent}, session: "s-4", host: func(h *fakes.FakeAgentHost) { h.PromptErr = agent.ErrStillIdle },
			want: PromptNotStartedOn, note: "The agent took the text but did not start on it: check its tab (Terminal)."},
		"resume": {session: "s-4", host: func(h *fakes.FakeAgentHost) { h.ResumeErr = down },
			want: PromptNotSent, note: "Not sent: resume: revier is down"},
		"follow-up of a resume": {session: "s-4", host: func(h *fakes.FakeAgentHost) { h.PromptErr = down },
			want: PromptNotSent, opened: true, note: "Not sent: revier is down"},
	} {
		f := newFlow(t, tc.live...)
		f.conv.Kept.Session = tc.session
		tc.host(f.host)

		result := f.deliver(t, "go")

		if result.Outcome != tc.want || result.Opened != tc.opened || result.Err == nil {
			t.Errorf("%s: result = %+v, want outcome %d, opened %v and the error", name, result, tc.want, tc.opened)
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

	if result := f.deliver(t, "go"); result.Outcome != PromptTaken {
		t.Errorf("result = %+v, want the prompt taken", result)
	}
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
	f.agents.Add(idleAgent)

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
		if keep := ApplyLeftDelivery(quiet, f.agents, work.Run(context.Background())); keep != nil {
			keep()
		}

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

func TestADeliveryOfAStoreLeftThatKeepsNoFileWritesNothing(t *testing.T) {
	t.Parallel()
	f := newFlow(t)
	f.services.AgentSessions = ""
	work, _ := f.services.PreparePrompt(quiet, f.agents, f.conversations, f.conv, PromptRequest{Shown: "go", Text: "go"})
	if work.Save != nil || ApplyLeftDelivery(quiet, f.agents, work.Run(context.Background())) != nil {
		t.Error("a store with no session file returned a write, want none")
	}
}

// A turn that ended with no answer to read leaves a note. An agent that needs
// the operator has not finished, so it is not read.
func TestATurnWithNoAnswerLeavesANote(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		host   func(*fakes.FakeAgentHost)
		note   string
		status agent.Status
		calls  []string
	}{
		"wait fails": {host: func(h *fakes.FakeAgentHost) { h.WaitErr = errors.New("timed out") },
			note: "No answer: timed out", status: agent.Running, calls: []string{"Wait"}},
		"read fails": {host: func(h *fakes.FakeAgentHost) { h.ReadErr = errors.New("no message") },
			note: "No answer: no message", status: agent.Running, calls: []string{"Wait", "Read"}},
		"agent needs you": {host: func(h *fakes.FakeAgentHost) { h.StoppedOn = agent.NeedsYou },
			note: "The agent waits for you in its tab: Terminal brings it to the front.", status: agent.NeedsYou, calls: []string{"Wait"}},
	} {
		f := newFlow(t, runningAgent)
		f.conv.Agent, f.conv.Kept.Session, f.conv.Busy = runningAgent, runningAgent.Session, true
		tc.host(f.host)

		report := f.answer()

		if report != (StatusReport{}) || f.conv.Busy || f.lastTurn().Text != tc.note || f.conv.Kept.Updated.IsZero() {
			t.Errorf("%s: report %+v, conversation %+v; want the turn ended with the note %q", name, report, f.conv, tc.note)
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
		ApplyAnswer(f.agents, work(context.Background()))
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
	ApplyDelivery(f.agents, work.Run(context.Background()), f.chat)
	f.conversations.Save(quiet, f.services.AgentSessions, f.services.ActiveStorePath)()

	f.conversations.LeaveStore()
	f.conversations.Take(quiet, f.services.ReadConversations())
	f.conv = f.conversations.SessionEntries(nil)[0].Conv
	f.agents = polled(t, idleAgent)
	catchUp := CatchUp(f.agents, f.host, f.conv)
	if catchUp == nil {
		t.Fatalf("nothing to catch up on in %+v", f.conv.Kept.Turns)
	}
	ApplyAnswer(f.agents, catchUp(context.Background()))
	if f.lastTurn().Text != "The answer." {
		t.Errorf("last turn = %+v, want the answer", f.lastTurn())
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
		runs(work.Save)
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
		if f.conversations.Rejoin(quiet, other.ReadConversations(), d) {
			t.Errorf("%s: the delivery joined the other store", name)
		}
		if !f.conversations.Rejoin(quiet, f.services.ReadConversations(), d) {
			t.Fatalf("%s: the delivery did not find its conversation", name)
		}
		if result := ApplyDelivery(f.agents, d, chat); result.Outcome != PromptTaken || chat.Conv.Kept.Session != idleAgent.Session || !chat.Conv.Kept.Turns[0].Sent {
			t.Errorf("%s: %+v on %+v, want the agent and the prompt sent", name, result, chat.Conv.Kept)
		}
	}
}

func runs(save func()) {
	if save != nil {
		save()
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
	ApplyAnswer(tui.agents, missed)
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

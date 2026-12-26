package core

import (
	"context"
	"reflect"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository/memory"
)

// goneOn is the gone agent of session as a list with the title of its tab
// knows it.
func goneOn(session, label string) agent.Agent {
	gone := agent.GoneAgent(session)
	if label != "" {
		gone.Label = label
	}
	return gone
}

func TestAControlOfAChatLeadsToOneStep(t *testing.T) {
	t.Parallel()
	const unknown = "the agents of the project are not known yet. Try again in a few seconds."
	kept := func(session string) *Conversation {
		return &Conversation{Kept: agentsession.Session{Session: session}}
	}
	ended := &Conversation{Kept: agentsession.Session{Session: "s-9"}, Agent: agent.Agent{Ref: "demo:home:9", Session: "s-9", Label: "Tab 9"}}
	terminal := func(c *Chat, agents *AgentState) ChatStep { return c.Terminal(Services{}, agents, "") }
	closes := func(c *Chat, agents *AgentState) ChatStep { return c.Close(agents) }
	entryTerminal := func(entry SessionEntry) func(*Chat, *AgentState) ChatStep {
		return func(c *Chat, agents *AgentState) ChatStep { return c.SessionTerminal(agents, entry) }
	}
	entryCloses := func(entry SessionEntry) func(*Chat, *AgentState) ChatStep {
		return func(c *Chat, agents *AgentState) ChatStep { return c.CloseSession(agents, entry) }
	}
	for name, tc := range map[string]struct {
		conv    *Conversation
		press   func(*Chat, *AgentState) ChatStep
		change  func(*AgentState)
		want    ChatStepKind
		agent   agent.Agent
		note    string
		dropped bool
	}{
		"terminal, live":                     {conv: kept(idleAgent.Session), press: terminal, want: ChatFocuses, agent: idleAgent},
		"terminal, gone":                     {conv: kept("s-gone"), press: terminal, want: ChatResumes, agent: goneOn("s-gone", "")},
		"terminal, ended":                    {conv: ended, press: terminal, want: ChatResumes, agent: goneOn("s-9", "Tab 9")},
		"terminal, not known":                {conv: kept("s-gone"), press: terminal, change: (*AgentState).LeaveStore, note: "Not opened: " + unknown},
		"terminal, starting":                 {conv: &Conversation{Busy: true}, press: terminal, note: "The agent is starting. Wait for it."},
		"close, live":                        {conv: kept(idleAgent.Session), press: closes, want: ChatCloses, agent: idleAgent},
		"close, gone":                        {conv: kept("s-gone"), press: closes, want: ChatUnlinks, agent: goneOn("s-gone", "")},
		"close, not known":                   {conv: kept("s-gone"), press: closes, change: (*AgentState).LeaveStore, note: "Not unlinked: " + unknown},
		"close, resuming":                    {conv: kept("s-gone"), press: closes, change: func(s *AgentState) { s.BeginResume("s-gone") }, note: "Not closed: the agent is being resumed. Try again once it is up."},
		"close, starting":                    {conv: &Conversation{Busy: true}, press: closes, note: "The agent is starting. Wait for it."},
		"close, new":                         {conv: &Conversation{}, press: closes, want: ChatDrops, dropped: true},
		"terminal of a live entry":           {conv: &Conversation{}, press: entryTerminal(SessionEntry{Agent: idleAgent}), want: ChatFocuses, agent: idleAgent},
		"terminal of a kept entry":           {conv: &Conversation{}, press: entryTerminal(SessionEntry{Conv: kept(idleAgent.Session)}), want: ChatFocuses, agent: idleAgent},
		"terminal of a gone entry":           {conv: &Conversation{}, press: entryTerminal(SessionEntry{Agent: agent.GoneAgent("s-gone")}), want: ChatResumes, agent: goneOn("s-gone", "")},
		"terminal of an entry with no agent": {conv: &Conversation{}, press: entryTerminal(SessionEntry{Conv: kept("")}), note: "This conversation has no agent yet."},
		"close of a live entry":              {conv: &Conversation{}, press: entryCloses(SessionEntry{Agent: idleAgent}), want: ChatCloses, agent: idleAgent},
		"close of a kept entry":              {conv: &Conversation{}, press: entryCloses(SessionEntry{Conv: kept("s-gone")}), want: ChatUnlinks, agent: goneOn("s-gone", "")},
		"close of an entry with no agent":    {conv: &Conversation{}, press: entryCloses(SessionEntry{Conv: kept("")}), note: "This conversation has no agent to close or unlink."},
	} {
		agents := polled(t, idleAgent)
		if tc.change != nil {
			tc.change(agents)
		}
		chat := &Chat{Conv: tc.conv}
		got := tc.press(chat, agents)
		if got.Kind != tc.want || got.Agent != tc.agent {
			t.Errorf("%s: step %+v, want kind %d on %+v", name, got, tc.want, tc.agent)
		}
		if (chat.Conv == nil) != tc.dropped {
			t.Errorf("%s: the conversation is dropped: %v, want %v", name, chat.Conv == nil, tc.dropped)
		}
		note := ""
		if turns := tc.conv.Kept.Turns; len(turns) > 0 {
			note = turns[len(turns)-1].Text
		}
		if note != tc.note {
			t.Errorf("%s: the note is %q, want %q", name, note, tc.note)
		}
	}
}

func TestTerminalStartsAnAgentOnTheLineTyped(t *testing.T) {
	t.Parallel()
	services := Services{Config: config.Model{Agent: config.Agent{Intents: []config.Intent{{Name: "fix", Prompt: "Fix {{issue.id}}."}}}}}
	for _, tc := range []struct {
		text, shown, request string
		mayChange            bool
	}{
		{"", "Continue in the terminal.", "Read the context, then wait for the operator's instructions in this terminal.", false},
		{" rename\r\n\n it ", "rename it", "rename it", false},
		{"/fix now", "/fix now", "Fix tm-1. now", true},
	} {
		var chat Chat
		chat.Open(&Conversations{}, AgentContext{Issue: selectedIssue("tm-1", "open")})
		got := chat.Terminal(services, polled(t), tc.text)
		if got.Kind != ChatPrompts || got.Prompt.Shown != tc.shown || got.Prompt.Text != tc.request || got.Prompt.MayChange != tc.mayChange || got.Prompt.KeptMayChange {
			t.Errorf("%q: step %+v, want the request %q shown as %q", tc.text, got, tc.request, tc.shown)
		}
	}
}

// An intent needs the selected issue in the context, open.
func TestAnIntentFollowsTheContext(t *testing.T) {
	t.Parallel()
	repo := memory.New()
	repo.Seed(memory.Issue{ID: "tm-1", Title: "Parser", Status: domain.StatusClosed})
	services := Services{Config: config.Model{Agent: config.Agent{Intents: []config.Intent{{Name: "fix", Prompt: "Fix {{issue.title}}."}}}}}
	var chat Chat
	chat.ShowKept(&Conversation{Kept: agentsession.Session{IssueIDs: []string{"tm-1"}}})
	chat.TakeIssues(ReadIssues(context.Background(), repo, []string{"tm-1", "tm-none"}))
	if _, ok := chat.Prompt(services, "/fix"); ok || !chat.Chips[0].Closed {
		t.Errorf("the intent goes on a closed issue, chips %+v", chat.Chips)
	}
	chat.Chips = nil
	if request, ok := chat.Prompt(services, "/fix"); !ok || request.Text != "Fix {{issue.title}}." {
		t.Errorf("without the issue the request is %+v, %v", request, ok)
	}
	if _, ok := chat.Prompt(services, " \n "); ok {
		t.Error("no text is a prompt")
	}
}

func TestQuoteMarksEachLine(t *testing.T) {
	t.Parallel()
	if got, want := Quote("one\n\n  two"), "> one\n>\n>   two\n\n"; got != want {
		t.Errorf("Quote = %q, want %q", got, want)
	}
}

func TestASelectedTextIsOneLineOfTheContext(t *testing.T) {
	t.Parallel()
	want := []ContextChip{{Label: "selection · 7 chars", Text: "two one"}}
	if got := (AgentContext{SelectedText: " two\n\n one "}).Chips(); !reflect.DeepEqual(got, want) {
		t.Errorf("chips %+v, want %+v", got, want)
	}
	if got := (AgentContext{SelectedText: " \n"}).Chips(); got != nil {
		t.Errorf("chips of blanks %+v, want none", got)
	}
}

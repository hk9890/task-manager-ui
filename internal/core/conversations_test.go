package core

import (
	"log/slog"
	"testing"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
)

func keptOn(session string, ids ...string) *Conversation {
	return &Conversation{Kept: agentsession.Session{Session: session, Title: "kept " + session, IssueIDs: ids}}
}

func TestForChoosesTheConversationOfTheContext(t *testing.T) {
	t.Parallel()
	live := agent.Agent{Ref: "demo:home:1", Status: agent.Idle, Session: "s-live"}
	gone := agent.GoneAgent("s-gone")
	issue := selectedIssue("tm-1", "open")
	onIssue, onBoth := keptOn("s-kept", "tm-1"), keptOn("s-both", "tm-1", "tm-2")
	ofLive := keptOn("s-live")

	cases := map[string]struct {
		kept    []*Conversation
		context AgentContext
		// want is the conversation, nil for one that is not kept, and then
		// session is the one it is on, "" for a new conversation.
		want    *Conversation
		session string
	}{
		"kept one of the live linked agent":     {kept: []*Conversation{onIssue, ofLive}, context: AgentContext{Issue: issue, LinkedAgents: []agent.Agent{live}}, want: ofLive},
		"live linked agent that has none kept":  {kept: []*Conversation{onIssue}, context: AgentContext{Issue: issue, LinkedAgents: []agent.Agent{live, gone}}, session: "s-live"},
		"kept on the issue before a gone agent": {kept: []*Conversation{onBoth, onIssue}, context: AgentContext{Issue: issue, LinkedAgents: []agent.Agent{gone}}, want: onIssue},
		"gone agent a link label names":         {kept: []*Conversation{onBoth}, context: AgentContext{Issue: issue, LinkedAgents: []agent.Agent{gone}}, session: "s-gone"},
		"issue with no conversation":            {kept: []*Conversation{onBoth}, context: AgentContext{Issue: issue}},
		"selected text":                         {kept: []*Conversation{onIssue}, context: AgentContext{Issue: issue, SelectedText: "why?"}},
		"query and issue":                       {kept: []*Conversation{onIssue}, context: AgentContext{Query: "a", QueryIssues: issues(2), QueryTotal: 2, Issue: issue}},
		"selected agent, text and issue":        {kept: []*Conversation{onIssue, ofLive}, context: AgentContext{Agent: &live, Issue: issue, SelectedText: "why?"}, want: ofLive},
		"nothing":                               {kept: []*Conversation{onIssue}},
	}
	for name, tc := range cases {
		conversations := Conversations{list: tc.kept}
		got := conversations.For(tc.context)
		if tc.want != nil && got != tc.want {
			t.Errorf("%s: For = %+v, want %+v", name, got.Kept, tc.want.Kept)
		}
		if tc.want == nil && got.Kept.Session != tc.session {
			t.Errorf("%s: For is on session %q, want %q", name, got.Kept.Session, tc.session)
		}
	}
	if ofLive.Agent != live || len(ofLive.Kept.IssueIDs) != 1 || ofLive.Kept.IssueIDs[0] != "tm-1" {
		t.Errorf("the conversation of the live agent = %+v, want the agent and the issue filled in", ofLive)
	}
}

// An agent of the list takes its kept conversation with it; the others follow,
// the one that changed last first: a follow-up in an older one moves it up.
func TestSessionEntriesListsTheAgentsThenTheLastChanged(t *testing.T) {
	t.Parallel()
	now := time.Now()
	ofAgent, older, newer := keptOn("s-1"), keptOn("s-older"), keptOn("")
	older.Kept.Created, older.Kept.Updated = now.Add(-2*time.Hour), now
	newer.Kept.Created, newer.Kept.Updated = now.Add(-time.Hour), now.Add(-time.Hour)
	conversations := Conversations{list: []*Conversation{newer, older, ofAgent}}

	entries := conversations.SessionEntries([]AgentRow{
		{Agent: agent.Agent{Ref: "demo:home:1", Session: "s-1"}},
		{Agent: agent.Agent{Ref: "demo:home:2", Session: "s-2"}},
	})

	want := []struct {
		session string
		conv    *Conversation
	}{{"s-1", ofAgent}, {"s-2", nil}, {"s-older", older}, {"", newer}}
	if len(entries) != len(want) {
		t.Fatalf("entries = %+v, want %d", entries, len(want))
	}
	keys := make(map[string]bool)
	for i, entry := range entries {
		if entry.Session() != want[i].session || entry.Conv != want[i].conv {
			t.Errorf("entry %d is on %q with %+v, want %q with %+v", i, entry.Session(), entry.Conv, want[i].session, want[i].conv)
		}
		keys[entry.Key()] = true
	}
	if len(keys) != len(entries) {
		t.Errorf("keys = %v, want one per entry", keys)
	}
}

func TestConversationsAreTakenAndSavedForTheirStoreOnly(t *testing.T) {
	t.Parallel()
	dir, logger, now := t.TempDir(), slog.New(slog.DiscardHandler), time.Now()
	var conversations Conversations
	conversations.Take(logger, Services{AgentSessions: dir, ActiveStorePath: "/stores/a"}.ReadConversations())
	added := keptOn("s-1", "tm-1")
	added.Kept.Created, added.Kept.Updated = now, now
	conversations.Add(added)
	conversations.Add(added)
	conversations.Take(logger, Services{AgentSessions: dir, ActiveStorePath: "/stores/a"}.ReadConversations())
	if len(conversations.list) != 1 {
		t.Fatalf("list = %+v, want the one added", conversations.list)
	}
	conversations.Save(logger, dir, "/stores/a")()

	conversations.LeaveStore()
	conversations.Take(logger, Services{AgentSessions: dir, ActiveStorePath: "/stores/b"}.ReadConversations())
	if len(conversations.list) != 0 {
		t.Errorf("list of the other store = %+v, want none", conversations.list)
	}
	conversations.LeaveStore()
	conversations.Take(logger, Services{AgentSessions: dir, ActiveStorePath: "/stores/a"}.ReadConversations())
	if len(conversations.list) != 1 || conversations.list[0].Kept.Session != "s-1" {
		t.Errorf("list back in the store = %+v, want the one saved", conversations.list)
	}
	if save := conversations.Save(logger, "", "/stores/a"); save != nil {
		t.Error("Save with no directory returned a write, want none")
	}
}

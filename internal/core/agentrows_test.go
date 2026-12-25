package core

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository/memory"
)

func live(session, label string, status agent.Status) agent.Agent {
	return agent.Agent{Ref: "demo:home:" + label, Session: session, Label: "Tab " + label, Status: status}
}

// agentRowTitles is each row as its agent and the issue it is linked to.
func agentRowTitles(rows []AgentRow, _ bool) []string {
	var out []string
	for _, row := range rows {
		id := ""
		if row.Issue != nil {
			id = row.Issue.ID
		}
		out = append(out, row.Agent.Title()+"@"+id)
	}
	return out
}

// An agent is linked by a link label on any issue or by a comment on an In
// Progress issue, the label first; a label no live agent holds is gone on an
// open issue only, and only while the live agents are known. Every other live
// agent is not linked. Each group puts the agent that needs the operator most
// first.
func TestAgentRowsGroupsTheAgentsByTheirLink(t *testing.T) {
	t.Parallel()
	polled := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	agents := []agent.Agent{
		live("s-1", "1", agent.Idle),
		live("s-2", "2", agent.NeedsYou),
		live("s-3", "3", agent.Running),
		live("s-4", "4", agent.Idle),
		{Ref: "demo:home:9", Label: "Tab 9", Status: agent.Idle},
	}
	issues := []domain.IssueSummary{
		{ID: "tm-1", Status: "open", Labels: []string{"agent-session:s-1", "agent-session:s-gone", "backend"}},
		{ID: "tm-2", Status: "closed", Labels: []string{"agent-session:s-2", "agent-session:s-closed-gone"}},
		{ID: "tm-3", Status: "open", Labels: []string{"agent-session:s-1"}},
	}
	comments := []CommentLink{{Issue: domain.IssueSummary{ID: "tm-4"}, Sessions: []string{"s-3"}}, {Issue: domain.IssueSummary{ID: "tm-5"}, Sessions: []string{"s-1"}}}

	got := agentRowTitles(AgentRows(agents, true, polled, issues, comments))
	want := []string{"Tab 2@tm-2", "Tab 3@tm-4", "Tab 1@tm-1", "Session s-gone@tm-1", "Tab 4@", "Tab 9@"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %v\nwant %v", got, want)
	}

	if got := agentRowTitles(AgentRows(nil, false, polled, issues, comments)); len(got) != 0 {
		t.Errorf("rows without the live agents = %v, want none", got)
	}
}

// A gone agent the app closed or unlinked has no row while a read begun
// before the unlink still carries its label. A read without the label ends
// the drop: a later label of the session gives it a row again.
func TestADroppedAgentHasNoGoneRowUntilItsUnlinkLands(t *testing.T) {
	t.Parallel()
	polled := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	linked := []domain.IssueSummary{
		{ID: "tm-1", Status: "open", Labels: []string{"backend", "agent-session:s-1", "agent-session:s-2"}},
		{ID: "tm-2", Status: domain.StatusClosed, Labels: []string{"agent-session:s-1"}},
	}
	dropped := map[string]bool{"s-1": true}
	rows := func(issues []domain.IssueSummary) []string {
		return agentRowTitles(AgentRows(nil, true, polled, issues, nil))
	}

	stale := WithoutDropped(linked, dropped)
	if got, want := rows(stale), []string{"Session s-2@tm-1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("rows of a stale read = %v, want %v", got, want)
	}
	if !dropped["s-1"] {
		t.Error("a stale read ended the drop")
	}
	if got := len(linked[0].Labels); got != 3 {
		t.Errorf("the issue passed in has %d labels left, want its 3", got)
	}
	if got := stale[1].Labels; len(got) != 1 {
		t.Errorf("labels of the closed issue = %v, want its link label kept", got)
	}

	WithoutDropped(linked[1:], dropped)
	if len(dropped) != 0 {
		t.Fatalf("dropped after a read with no open link = %v, want none", dropped)
	}
	if got, want := rows(WithoutDropped(linked, dropped)), []string{"Session s-1@tm-1", "Session s-2@tm-1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("rows after the label came back = %v, want %v", got, want)
	}
}

func TestAgentLinkedIssuesReadsClosedIssuesToo(t *testing.T) {
	t.Parallel()
	repo := memory.New()
	repo.Seed(memory.Issue{ID: "tm-1", Title: "linked", Status: "open", Labels: []string{"agent-session:s-1"}})
	repo.Seed(memory.Issue{ID: "tm-2", Title: "plain", Status: "open"})
	repo.Seed(memory.Issue{ID: "tm-3", Title: "closed", Status: "closed", Labels: []string{"agent-session:s-3"}})
	issues, err := AgentLinkedIssues(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, issue := range issues {
		ids[issue.ID] = true
	}
	if want := map[string]bool{"tm-1": true, "tm-3": true}; !reflect.DeepEqual(ids, want) {
		t.Errorf("read %v, want %v", ids, want)
	}
}

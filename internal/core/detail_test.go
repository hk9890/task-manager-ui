package core

import (
	"slices"
	"testing"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/domain"
)

// TestCommentsOfOneSecondAreOrderedLastWrittenFirst: the store keeps a time to
// the second, so comments written in one second come in the reverse of the
// store's order, not by their random IDs.
func TestCommentsOfOneSecondAreOrderedLastWrittenFirst(t *testing.T) {
	t.Parallel()

	second := time.Date(2026, 12, 5, 14, 55, 58, 0, time.UTC)
	written := []domain.IssueComment{
		{ID: "xqymdk71", Body: "first", CreatedAt: second},
		{ID: "gyvy7nb2", Body: "second", CreatedAt: second},
		{ID: "odyghwpn", Body: "third", CreatedAt: second},
		{ID: "w9njnx29", Body: "fourth", CreatedAt: second},
	}

	var got []string
	for _, comment := range OrderedComments(written) {
		got = append(got, comment.Body)
	}
	if want := []string{"fourth", "third", "second", "first"}; !slices.Equal(got, want) {
		t.Errorf("OrderedComments = %v, want %v", got, want)
	}
}

// The groups come in one order, each by ID, and an issue with several
// relations is listed once, in the first of their groups.
func TestRelationGroupsListEachRelationOnce(t *testing.T) {
	t.Parallel()

	d := domain.IssueDetail{
		BlockedBy: []domain.IssueReference{{ID: "tm-1", Title: "Blocker"}},
		Related: []domain.IssueReference{
			{ID: "tm-3", Title: "Related unique"},
			{ID: "tm-1", Title: "Duplicate from blocked-by"},
			{ID: "tm-2", Title: "Related and parent"},
		},
		Children: []domain.IssueReference{{ID: "tm-5"}, {ID: "tm-4"}},
	}
	d.ParentGroupBrowser.Parent = domain.IssueReference{ID: "tm-2", Title: "Parent"}

	want := []struct {
		label string
		ids   []string
	}{
		{"Blocked by", []string{"tm-1"}},
		{"Blocks", nil},
		{"Related", []string{"tm-2", "tm-3"}},
		{"Children", []string{"tm-4", "tm-5"}},
		{"Parent", nil},
	}
	groups := RelationGroups(d)
	if len(groups) != len(want) {
		t.Fatalf("RelationGroups = %#v, want %d groups", groups, len(want))
	}
	for idx, group := range groups {
		var ids []string
		for _, ref := range group.Refs {
			ids = append(ids, ref.ID)
		}
		if group.Label != want[idx].label || !slices.Equal(ids, want[idx].ids) {
			t.Errorf("group %d = %s %v, want %s %v", idx, group.Label, ids, want[idx].label, want[idx].ids)
		}
	}
}

func labelsOf(agents []agent.Agent) []string {
	var labels []string
	for _, a := range agents {
		labels = append(labels, a.Label)
	}
	return labels
}

// The linked agents are the live agents whose session wrote a comment, each
// once, ordered attention, running, idle, then by panel. A live agent that
// wrote no comment and a session with no live agent are not linked.
func TestLinkedAgentsAreTheLiveAgentsThatCommentedInOrderOfNeed(t *testing.T) {
	t.Parallel()

	d := domain.IssueDetail{Summary: domain.IssueSummary{Status: domain.StatusInProgress}}
	for _, session := range []string{"s-idle", "s-run-b", "", "s-gone", "s-run-a", "s-attn", "s-idle"} {
		d.Comments = append(d.Comments, domain.IssueComment{Session: session})
	}
	linked := LinkedAgents(map[string]agent.Agent{
		"s-idle":   {Label: "Tab 1", Status: agent.Idle, Session: "s-idle"},
		"s-run-b":  {Label: "Tab 5", Status: agent.Running, Session: "s-run-b"},
		"s-run-a":  {Label: "Tab 4", Status: agent.Running, Session: "s-run-a"},
		"s-attn":   {Label: "Tab 9", Status: agent.NeedsYou, Session: "s-attn"},
		"s-silent": {Label: "Tab 2", Status: agent.NeedsYou, Session: "s-silent"},
	}, time.Now(), d)

	if got, want := labelsOf(linked), []string{"Tab 9", "Tab 4", "Tab 5", "Tab 1"}; !slices.Equal(got, want) {
		t.Errorf("linked labels = %v, want %v", got, want)
	}
}

// A comment links its agent on an In Progress issue only, as on the board
// and the Agents tab; a link label links it on an issue of any status.
func TestACommentLinksItsAgentOnAnInProgressIssueOnly(t *testing.T) {
	t.Parallel()

	live := map[string]agent.Agent{
		"s-1": {Label: "Tab 3", Status: agent.Running, Session: "s-1"},
		"s-2": {Label: "Tab 4", Status: agent.Idle, Session: "s-2"},
	}
	for _, status := range []string{"open", "blocked", domain.StatusClosed} {
		linked := LinkedAgents(live, time.Now(), domain.IssueDetail{
			Summary:  domain.IssueSummary{Status: status, Labels: []string{"agent-session:s-2"}},
			Comments: []domain.IssueComment{{Session: "s-1"}},
		})
		if got, want := labelsOf(linked), []string{"Tab 4"}; !slices.Equal(got, want) {
			t.Errorf("linked agents of a %s issue = %v, want %v", status, got, want)
		}
	}
}

func TestOpenDurationIsTheTimeFromCreatedToClosed(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	for want, open := range map[string]time.Duration{
		"0m":       59 * time.Second,
		"5m":       5 * time.Minute,
		"2h":       2 * time.Hour,
		"3d 1h 2m": 73*time.Hour + 2*time.Minute,
	} {
		d := domain.IssueDetail{Summary: domain.IssueSummary{CreatedAt: created}, ClosedAt: created.Add(open)}
		if got := OpenDuration(d); got != want {
			t.Errorf("OpenDuration after %v = %q, want %q", open, got, want)
		}
	}
	if got := OpenDuration(domain.IssueDetail{Summary: domain.IssueSummary{CreatedAt: created}}); got != "" {
		t.Errorf("OpenDuration of an open issue = %q, want none", got)
	}
}

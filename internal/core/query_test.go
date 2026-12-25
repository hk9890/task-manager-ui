package core

import (
	"testing"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/domain"
)

func TestQueryMatchesEveryWordInTitleOrID(t *testing.T) {
	t.Parallel()

	issue := domain.IssueSummary{ID: "TM-42x", Title: "Fix the Login prompt"}
	cases := []struct {
		query string
		want  bool
	}{
		{"", true},
		{"login", true},
		{"LOGIN", true},
		{"gin pro", true},       // substrings, in any order
		{"prompt fix", true},    // every word, order free
		{"tm-42", true},         // the ID, whatever the case
		{"login 42X", true},     // one word in the title, one in the ID
		{"login logout", false}, // every word must match
		{"fixthe", false},       // a word does not span a space
		{"bug", false},          // the type is not searched
	}
	for _, tc := range cases {
		var q Query
		q.Set(tc.query)
		if got := q.Matches(issue); got != tc.want {
			t.Errorf("query %q: Matches = %v, want %v", tc.query, got, tc.want)
		}
	}
}

func TestQueryFilterKeepsTheOrder(t *testing.T) {
	t.Parallel()

	issues := []domain.IssueSummary{
		{ID: "tm-3", Title: "Board filter"},
		{ID: "tm-1", Title: "Docs"},
		{ID: "tm-2", Title: "Filter docs"},
	}

	var q Query
	if got := q.Filter(issues); len(got) != len(issues) {
		t.Fatalf("an empty query kept %d of %d issues", len(got), len(issues))
	}

	q.Set("filter")
	got := q.Filter(issues)
	if len(got) != 2 || got[0].ID != "tm-3" || got[1].ID != "tm-2" {
		t.Fatalf("Filter = %v, want tm-3 then tm-2", got)
	}
}

// Set replaces the whole text and the words it matches, on one line, and says
// whether the text changed.
func TestQuerySetReplacesTheText(t *testing.T) {
	t.Parallel()

	var q Query
	steps := []struct {
		text    string
		want    string
		changed bool
	}{
		{"", "", false},
		{" fix\tthe\nlogin\x00", "fix the login", true},
		{"fix the login", "fix the login", false},
		{"board", "board", true},
	}
	for _, step := range steps {
		if changed := q.Set(step.text); changed != step.changed || q.Text() != step.want {
			t.Fatalf("Set(%q) = %v with text %q, want %v with %q", step.text, changed, q.Text(), step.changed, step.want)
		}
	}
	if !q.MatchesAny("The Board") || q.MatchesAny("login") {
		t.Error("after Set the query does not match by its new text alone")
	}
}

func TestQueryFilterAgentsMatchesTheAgentAndItsIssue(t *testing.T) {
	t.Parallel()

	rows := []AgentRow{
		{Agent: agent.Agent{Session: "s-1", Name: "fixer", Label: "Tab 1", Activity: "running tests"}, Issue: &domain.IssueSummary{ID: "tm-1", Title: "Login prompt"}},
		{Agent: agent.Agent{Session: "s-2", Label: "Tab 2"}},
	}
	for query, want := range map[string]int{
		"":              2,
		"tab":           2,
		"fixer":         1,
		"TESTS tm-1":    1,
		"login tab":     1,
		"login missing": 0,
	} {
		var q Query
		q.Set(query)
		got := q.FilterAgents(rows)
		if len(got) != want || (want == 1 && got[0].Agent.Session != "s-1") {
			t.Errorf("query %q keeps %+v, want %d rows", query, got, want)
		}
	}
}

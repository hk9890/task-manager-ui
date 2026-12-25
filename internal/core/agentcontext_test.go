package core

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/domain"
)

func issues(count int) []domain.IssueSummary {
	var out []domain.IssueSummary
	for i := range count {
		out = append(out, domain.IssueSummary{ID: fmt.Sprintf("tm-%d", i+1)})
	}
	return out
}

func selectedIssue(id, status string) *domain.IssueDetail {
	return &domain.IssueDetail{Summary: domain.IssueSummary{ID: id, Status: status}}
}

func TestChipsNameEachPartOfTheContext(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		context AgentContext
		want    []string
	}{
		"nothing": {},
		"agent and its issue": {
			context: AgentContext{Agent: &agent.Agent{Ref: "demo:home:1", Label: "Tab 1"}, Issue: selectedIssue("tm-1", "open")},
			want:    []string{"agent Tab 1", "issue tm-1"},
		},
		"query, issue and text": {
			context: AgentContext{Query: "store", QueryIssues: issues(2), QueryTotal: 2, Issue: selectedIssue("tm-1", "open"), SelectedText: "größer"},
			want:    []string{"query store · 2 open issues", "issue tm-1", "selection · 6 chars"},
		},
		"query on one issue":         {context: AgentContext{Query: "store", QueryIssues: issues(1), QueryTotal: 1}, want: []string{"query store · 1 open issue"}},
		"query on more than it gets": {context: AgentContext{Query: "store", QueryIssues: issues(20), QueryTotal: 31}, want: []string{"query store · 20 of 31 open issues"}},
		"query that leaves no issue": {context: AgentContext{Query: "store"}},
	}
	for name, tc := range cases {
		var got []string
		for _, chip := range tc.context.Chips() {
			got = append(got, chip.Label)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: chips %q, want %q", name, got, tc.want)
		}
	}
}

// A question links the selected issue, a prompt that may change the issues
// every one of the context. The store takes no link label on a closed issue.
func TestLinkTargetsLeavesOutAClosedIssue(t *testing.T) {
	t.Parallel()
	context := func(status string) []ContextChip {
		return AgentContext{Query: "store", QueryIssues: issues(2), QueryTotal: 2, Issue: selectedIssue("tm-3", status)}.Chips()
	}
	cases := map[string]struct {
		chips     []ContextChip
		mayChange bool
		want      []string
	}{
		"question":                      {chips: context("open"), want: []string{"tm-3"}},
		"may change":                    {chips: context("open"), mayChange: true, want: []string{"tm-1", "tm-2", "tm-3"}},
		"question on a closed issue":    {chips: context(domain.StatusClosed)},
		"may change with a closed one":  {chips: context(domain.StatusClosed), mayChange: true, want: []string{"tm-1", "tm-2"}},
		"issue in the query and chosen": {chips: AgentContext{QueryIssues: issues(2), QueryTotal: 2, Issue: selectedIssue("tm-1", "open")}.Chips(), mayChange: true, want: []string{"tm-1", "tm-2"}},
	}
	for name, tc := range cases {
		if got := LinkTargets(tc.chips, tc.mayChange); len(got) != len(tc.want) || (len(got) > 0 && !reflect.DeepEqual(got, tc.want)) {
			t.Errorf("%s: LinkTargets = %v, want %v", name, got, tc.want)
		}
	}
}

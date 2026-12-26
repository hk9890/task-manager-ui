package core

import (
	"reflect"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/dashboard"
	"github.com/hk9890/task-manager-ui/internal/domain"
)

// The four columns keep their order, title and implied status, and each holds
// the rows of its own group.
func TestNewBoardHasTheFourColumns(t *testing.T) {
	t.Parallel()

	board := NewBoard(dashboard.Inputs{
		Blocked:     []domain.BlockedIssueView{{Issue: domain.IssueSummary{ID: "a-1"}}},
		Ready:       []domain.IssueSummary{{ID: "a-2"}},
		InProgress:  []domain.IssueSummary{{ID: "a-3"}},
		Closed:      []domain.IssueSummary{{ID: "a-4"}},
		ClosedLimit: 1,
		ClosedTotal: 7,
	})

	want := []struct {
		title, status, id string
		total             int
		exact             bool
	}{
		{"Not Ready", "open", "a-1", 1, true},
		{"Ready", "open", "a-2", 1, true},
		{"In Progress", "in_progress", "a-3", 1, true},
		{"Done", "closed", "a-4", 7, false},
	}
	if len(board.Columns) != len(want) {
		t.Fatalf("got %d columns, want %d", len(board.Columns), len(want))
	}
	for i, w := range want {
		got := board.Columns[i]
		if got.Title != w.title || got.Status != w.status || got.Total != w.total || got.Exact != w.exact || got.AgeMarkers != (w.title != "Done") {
			t.Errorf("column %d: got %+v, want %+v", i, got, w)
		}
		if len(got.Issues) != 1 || got.Issues[0].ID != w.id {
			t.Errorf("column %s: got the rows %+v, want %s", w.title, got.Issues, w.id)
		}
	}
}

// A link label marks a card in any column, and a comment only one that is In
// Progress. The agent that needs the operator most gives the status.
func TestMarkAgentsMarksTheCardsWithALiveAgent(t *testing.T) {
	t.Parallel()

	board := NewBoard(dashboard.Inputs{
		Ready: []domain.IssueSummary{
			{ID: "a-1", Labels: []string{"backend", "agent-session:s-1", "agent-session:s-gone"}},
			{ID: "a-2"},
		},
		InProgress: []domain.IssueSummary{{ID: "a-3", Labels: []string{"agent-session:s-2"}}, {ID: "a-4"}},
	})
	board.MarkAgents(
		map[string]agent.Status{"s-1": agent.Running, "s-2": agent.Idle, "s-3": agent.NeedsYou},
		map[string][]string{"a-2": {"s-1"}, "a-3": {"s-3", "s-1"}, "a-4": {"s-gone"}})

	want := []map[string]agent.Status{nil, {"a-1": agent.Running}, {"a-3": agent.NeedsYou}, nil}
	for i, column := range board.Columns {
		if !reflect.DeepEqual(column.Agents, want[i]) {
			t.Errorf("%s: marks %v, want %v", column.Title, column.Agents, want[i])
		}
	}
}

func TestFirstOpenStopsAtTheLimitAndCountsAll(t *testing.T) {
	t.Parallel()
	got, total := FirstOpen([][]domain.IssueSummary{issues(2), nil, issues(3)}, 3)
	if len(got) != 3 || got[2].ID != "tm-1" || total != 5 {
		t.Errorf("FirstOpen = %+v of %d, want 3 of 5", got, total)
	}
}

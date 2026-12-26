package core

import (
	"testing"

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

package core

import (
	"testing"

	"github.com/hk9890/task-manager-ui/internal/domain"
)

// A drop between every pair of columns, of an issue as each column holds it.
func TestDropStatusForEveryPairOfColumns(t *testing.T) {
	t.Parallel()

	const waits = "a1 waits for b7 Parser rewrite, b9"
	blockers := []domain.IssueReference{
		{ID: "b7", Title: "Parser rewrite", Status: "open"}, {ID: "b8", Title: "Shipped", Status: "closed"}, {ID: "b9"},
	}
	for _, tc := range []struct {
		from, status string
		blockedBy    []domain.IssueReference
		to           string
		want         string
		refusal      string
	}{
		{"Not Ready", "open", blockers, "Not Ready", "", ""},
		{"Not Ready", "open", blockers, "Ready", "", waits},
		{"Not Ready", "open", blockers, "In Progress", "in_progress", ""},
		{"Not Ready", "open", blockers, "Done", "closed", ""},
		{"Not Ready", "deferred", nil, "Not Ready", "", ""},
		{"Not Ready", "blocked", nil, "Ready", "open", ""},
		{"Not Ready", "blocked", blockers, "Ready", "", waits},

		{"Ready", "open", blockers[1:2], "Not Ready", "blocked", ""},
		{"Ready", "open", blockers[1:2], "Ready", "", ""},
		{"Ready", "open", blockers[1:2], "In Progress", "in_progress", ""},
		{"Ready", "open", blockers[1:2], "Done", "closed", ""},

		{"In Progress", "in_progress", nil, "Not Ready", "blocked", ""},
		{"In Progress", "in_progress", nil, "Ready", "open", ""},
		{"In Progress", "in_progress", blockers, "Ready", "", waits},
		{"In Progress", "in_progress", nil, "In Progress", "", ""},
		{"In Progress", "in_progress", nil, "Done", "closed", ""},

		{"Done", "closed", nil, "Not Ready", "blocked", ""},
		{"Done", "closed", nil, "Ready", "open", ""},
		{"Done", "closed", blockers, "Ready", "", waits},
		{"Done", "closed", nil, "In Progress", "in_progress", ""},
		{"Done", "closed", nil, "Done", "", ""},

		{"Ready", "open", nil, "Archive", "", "The board has no column Archive"},
	} {
		issue := domain.IssueDetail{Summary: domain.IssueSummary{ID: "a1", Status: tc.status}, BlockedBy: tc.blockedBy}
		if status, refusal := DropStatus(issue, tc.from, tc.to); status != tc.want || refusal != tc.refusal {
			t.Errorf("%s (%s) to %s: got %q, %q, want %q, %q", tc.from, tc.status, tc.to, status, refusal, tc.want, tc.refusal)
		}
	}
}

func TestAnIssueClosedSinceThePageWasDrawnStaysClosed(t *testing.T) {
	t.Parallel()

	columns := []string{ColumnNotReady, ColumnReady, ColumnInProgress, ColumnDone}
	issue := domain.IssueDetail{Summary: domain.IssueSummary{ID: "a1", Status: "closed"}}
	for _, from := range columns[:3] {
		for _, to := range columns {
			want := "a1 was closed. Drag it from Done to reopen it"
			if from == to {
				want = ""
			}
			if status, refusal := DropStatus(issue, from, to); status != "" || refusal != want {
				t.Errorf("%s to %s: got %q, %q, want the refusal %q", from, to, status, refusal, want)
			}
		}
	}
}

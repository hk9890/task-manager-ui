package core

import (
	"strings"

	"github.com/hk9890/task-manager-ui/internal/domain"
)

// The titles of the board columns. A move names its columns by them.
const (
	ColumnNotReady   = "Not Ready"
	ColumnReady      = "Ready"
	ColumnInProgress = "In Progress"
	ColumnDone       = "Done"
)

// DropStatus is what a drop of issue on the column to writes: the status, or
// why it is refused. Both are empty for a drop on its own column, which writes
// nothing. from is the column that the page showed the issue in, and issue is
// as the store has it now. The caller asks for a reason before it writes
// domain.StatusClosed.
func DropStatus(issue domain.IssueDetail, from, to string) (status, refusal string) {
	if to == from {
		return "", ""
	}
	if issue.Summary.Status == domain.StatusClosed && from != ColumnDone {
		// Another status would delete a reason that the operator has not seen.
		return "", issue.Summary.ID + " was closed. Drag it from Done to reopen it"
	}
	switch to {
	case ColumnNotReady:
		return "blocked", ""
	case ColumnReady:
		// Ready is no status: the store computes it from the open blockers.
		if blockers := openBlockers(issue); len(blockers) > 0 {
			return "", issue.Summary.ID + " waits for " + strings.Join(blockers, ", ")
		}
		return "open", ""
	case ColumnInProgress:
		return domain.StatusInProgress, ""
	case ColumnDone:
		return domain.StatusClosed, ""
	}
	return "", "The board has no column " + to
}

func openBlockers(issue domain.IssueDetail) []string {
	var blockers []string
	for _, ref := range issue.BlockedBy {
		if ref.Status != domain.StatusClosed {
			blockers = append(blockers, strings.TrimSpace(ref.ID+" "+ref.Title))
		}
	}
	return blockers
}

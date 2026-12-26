package core

import (
	"github.com/hk9890/task-manager-ui/internal/dashboard"
	"github.com/hk9890/task-manager-ui/internal/domain"
)

// ClosedPageSize is how many closed issues Done loads at least when its end
// comes into view.
const ClosedPageSize = 50

// BoardColumn is one column of the board.
type BoardColumn struct {
	Title string
	// Status is the status the title says by itself: Not Ready and Ready hold
	// open issues, In Progress and Done their own status. A card leaves that
	// status out and shows only one that differs, such as a blocked one.
	Status string
	// Issues is the loaded rows and Total how many the column holds in the
	// store. Exact is false when Issues is not all of them.
	Issues []domain.IssueSummary
	Total  int
	Exact  bool
	// AgeMarkers says that Issues is in the order of the last change, so the
	// dividers of AgeMarkers stand between them. Done is in the order of the
	// close.
	AgeMarkers bool
}

// Board is the board as data: its columns from left to right, and what the
// composition warns of.
type Board struct {
	Columns  []BoardColumn
	Warnings []dashboard.CardinalityWarning
}

// NewBoard composes the board from in. The zero Inputs give the four columns
// with no rows.
func NewBoard(in dashboard.Inputs) Board {
	composed := dashboard.Compose(in)
	column := func(title, status string, data dashboard.ColumnData) BoardColumn {
		return BoardColumn{Title: title, Status: status, Issues: data.Issues, Total: data.Total, Exact: data.TotalIsExact, AgeMarkers: status != domain.StatusClosed}
	}
	return Board{
		Columns: []BoardColumn{
			column("Not Ready", "open", composed.NotReady),
			column("Ready", "open", composed.Ready),
			column("In Progress", domain.StatusInProgress, composed.InProgress),
			column("Done", domain.StatusClosed, composed.Done),
		},
		Warnings: composed.Warnings,
	}
}

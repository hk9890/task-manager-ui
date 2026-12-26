package core

import (
	"github.com/hk9890/task-manager-ui/internal/agent"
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
	// Agents is the agent mark of each card that has one (Board.MarkAgents).
	Agents map[string]agent.Status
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
			column(ColumnNotReady, "open", composed.NotReady),
			column(ColumnReady, "open", composed.Ready),
			column(ColumnInProgress, domain.StatusInProgress, composed.InProgress),
			column(ColumnDone, domain.StatusClosed, composed.Done),
		},
		Warnings: composed.Warnings,
	}
}

// FirstOpen is the first limit issues of columns, the open ones of the board as
// a filter leaves them, and how many they hold in all.
func FirstOpen(columns [][]domain.IssueSummary, limit int) (issues []domain.IssueSummary, total int) {
	for _, column := range columns {
		total += len(column)
		issues = append(issues, column[:min(len(column), limit-len(issues))]...)
	}
	return issues, total
}

// MarkAgents gives the cards of every column their agent marks (AgentMarks).
func (b Board) MarkAgents(live map[string]agent.Status, commentSessions map[string][]string) {
	for i, column := range b.Columns {
		b.Columns[i].Agents = AgentMarks(column.Status, column.Issues, live, commentSessions)
	}
}

// AgentMarks gives each of issues that links a live agent the status of the one
// that needs the operator most, by issue ID: the agents its link labels name,
// and in the In Progress column those that commented on it. columnStatus is
// BoardColumn.Status, live the status of each live agent by its session, and
// commentSessions the sessions that commented on each In Progress issue
// (repository.DashboardData.InProgressSessions).
func AgentMarks(columnStatus string, issues []domain.IssueSummary, live map[string]agent.Status, commentSessions map[string][]string) map[string]agent.Status {
	var statuses map[string]agent.Status
	for _, issue := range issues {
		sessions := agent.LinkSessions(issue.Labels)
		if columnStatus == domain.StatusInProgress {
			sessions = append(sessions, commentSessions[issue.ID]...)
		}
		for _, session := range sessions {
			status, isLive := live[session]
			if !isLive {
				continue
			}
			if current, linked := statuses[issue.ID]; linked && agent.Rank(current) <= agent.Rank(status) {
				continue
			}
			if statuses == nil {
				statuses = map[string]agent.Status{}
			}
			statuses[issue.ID] = status
		}
	}
	return statuses
}

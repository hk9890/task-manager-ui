package board

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/domain"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

const longError = "dashboard: parse tm-01 (copy).md: the file holds the id \"tm-01\", not its own name; correct the id line, or rename or remove the file"

func failedBoard(width, height, rows int) State {
	issues := make([]domain.IssueSummary, rows)
	for i := range issues {
		issues[i] = domain.IssueSummary{ID: fmt.Sprintf("tm-%02d", i), Title: fmt.Sprintf("Issue %02d", i), Type: "task"}
	}
	state := State{Width: width, Height: height}
	for _, title := range []string{"Not Ready", "Ready", "In Progress", "Done"} {
		state.Columns = append(state.Columns, Column{Title: title, Rows: issues, SelectedRow: -1, Error: longError, Total: rows, TotalIsExact: true})
	}
	return state
}

// columnText is what the first drawn column of view says, its lines joined.
func columnText(view string) string {
	var words []string
	for _, line := range strings.Split(testui.Plain(view), "\n") {
		if cells := strings.Split(line, "│"); len(cells) > 1 {
			words = append(words, strings.Fields(cells[1])...)
		}
	}
	return strings.Join(words, " ")
}

// A column with nothing else to draw says the whole reason, on every width the
// board draws columns at.
func TestAnEmptyFailedColumnSaysTheWholeError(t *testing.T) {
	t.Parallel()

	for _, width := range []int{80, 120, 121, 180, 200} {
		if got, want := columnText(Render(failedBoard(width, 24, 0))), "load failed: "+longError; got != want {
			t.Errorf("width %d: the column says %q, want %q", width, got, want)
		}
	}
}

// Rows of the last good load stay in half of the column, and the cut of the
// error is marked.
func TestTheErrorOfAColumnWithRowsLeavesHalfOfIt(t *testing.T) {
	t.Parallel()

	state := failedBoard(80, 12, 9) // eight content lines
	if got := ErrorRows(state, state.Columns[0]); got != 4 {
		t.Fatalf("the error takes %d lines, want 4", got)
	}
	text := columnText(Render(state))
	if !strings.HasPrefix(text, "load failed: dashboard: parse tm-01 (copy).md:") || !strings.Contains(text, "… T Issue 00") {
		t.Errorf("the column says %q, want the error cut with a mark and then the first issue", text)
	}
}

package board

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// drawnIn is text drawn in the foreground c, as Lip Gloss opens such a run.
func drawnIn(c color.Color, text string) string {
	on, _, _ := strings.Cut(lipgloss.NewStyle().Foreground(c).Render("x"), "x")
	return on + text
}

// The quiet rows of a column are muted and a failed column's row is in the
// error colour, each after the selection gutter.
func TestTheQuietRowsOfAColumnTakeTheirColours(t *testing.T) {
	testui.ForceTrueColor(t)

	for _, tc := range []struct {
		what  string
		col   Column
		query string
		want  string
	}{
		{what: "empty column", want: drawnIn(styles.TextMutedColor, "  "+noIssuesRow)},
		{what: "emptied by the filter", col: Column{Loaded: 3}, query: "login", want: drawnIn(styles.TextMutedColor, "  "+noMatchesRow)},
		{what: "column that names its rows", col: Column{Empty: "No docs"}, want: drawnIn(styles.TextMutedColor, "  No docs")},
		{what: "failed column", col: Column{Error: "timed out"}, want: drawnIn(styles.ErrorTextColor, "  load failed: timed out")},
	} {
		rows := renderColumnRows(tc.col, 40, 0, 0, time.Time{}, -1, tc.query, false).rows
		if len(rows) == 0 || !strings.HasPrefix(rows[0], tc.want) {
			t.Errorf("%s: want the row to open with %q, got %q", tc.what, tc.want, rows)
		}
	}
}

// The marker of the hidden columns is muted.
func TestTheHiddenColumnsMarkerIsMuted(t *testing.T) {
	testui.ForceTrueColor(t)

	columns := []Column{{Title: "Not Ready"}, {Title: "Ready"}, {Title: "In Progress"}, {Title: "Done"}}
	head := renderHead(State{Columns: columns, Width: 80, Placeholder: "filter issues"}, frame{start: 0, end: 2})
	marker := hiddenColumns(columns, 0, 2, 80-queryIndent)
	if marker == "" || !strings.Contains(head, drawnIn(styles.TextMutedColor, marker)) {
		t.Errorf("the marker %q is not drawn muted in %q", marker, head)
	}
}

// An age divider draws its label and count muted and its rule in the rule
// colour of the shell.
func TestAnAgeDividerIsAMutedLabelOverAQuietRule(t *testing.T) {
	testui.ForceTrueColor(t)

	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	rows := []domain.IssueSummary{
		{ID: "a", UpdatedAt: now.Add(-time.Hour)},
		{ID: "b", UpdatedAt: now.Add(-48 * time.Hour)},
	}
	line := renderAgeMarker(core.AgeMarkers(rows, now)[0], 40, true)
	if !strings.Contains(line, drawnIn(styles.TextMutedColor, "  older than 1 day · 1")) {
		t.Errorf("the label is not muted: %q", line)
	}
	if !strings.Contains(line, drawnIn(styles.ShellRuleColor, "─")) {
		t.Errorf("the rule is not in the shell rule colour: %q", line)
	}
}

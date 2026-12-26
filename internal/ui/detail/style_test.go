package detail

import (
	"image/color"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/domain"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// drawnIn is text drawn in the foreground c, as Lip Gloss opens such a run.
func drawnIn(c color.Color, text string) string {
	on, _, _ := strings.Cut(lipgloss.NewStyle().Foreground(c).Render("x"), "x")
	return on + text
}

// boldIn is text drawn bold in the foreground c.
func boldIn(c color.Color, text string) string {
	on, _, _ := strings.Cut(lipgloss.NewStyle().Bold(true).Foreground(c).Render("x"), "x")
	return on + text
}

// Every line of text in the Content pane starts after the 2-cell gutter, in the
// column of the pane title; only the rule runs from border to border. The
// title is bold text, the headings are group headings.
func TestTheContentPaneDrawsItsTextAfterTheGutter(t *testing.T) {
	testui.ForceTrueColor(t)

	pane := ContentPaneState{
		Detail: domain.IssueDetail{
			Summary:     domain.IssueSummary{ID: "tm-1", Title: "Expose the ledger", Type: "feature", Status: "open", Priority: 1},
			Description: "## Context\n\nThe service layer.",
			Notes:       "plain notes",
		},
		ButtonKeys: defaultButtonKeys(t),
	}
	content := renderContentPaneLines(pane, 78, 28)
	lines := content.lines
	plain := make([]string, len(lines))
	for idx, line := range lines {
		plain[idx] = textutil.StripANSI(line)
	}

	for idx, want := range []string{"  F P1 OPN tm-1", "  Expose the ledger", "──────", "  Description", "  ## Context", "", "  The service layer.", "", "  Notes", "  plain notes"} {
		if !strings.HasPrefix(plain[idx], want) || (want == "" && plain[idx] != "") {
			t.Errorf("line %d is %q, want it to start with %q", idx, plain[idx], want)
		}
	}
	for idx, want := range map[int]string{
		1: "  " + boldIn(styles.TextPrimaryColor, "Expose the ledger"),
		3: "  " + boldIn(styles.TextMutedColor, "Description"),
		8: "  " + boldIn(styles.TextMutedColor, "Notes"),
	} {
		if !strings.HasPrefix(lines[idx], want) {
			t.Errorf("line %d is %q, want it to open with %q", idx, lines[idx], want)
		}
	}
	heading := lines[content.heading]
	if want := "  " + boldIn(styles.TextMutedColor, "Comments (0)"); !strings.HasPrefix(heading, want) {
		t.Errorf("the Comments heading is %q, want it to open with %q", heading, want)
	}
}

// The load error of Detail is a quiet error row after the gutter.
func TestTheDetailLoadErrorIsAnErrorRowAfterTheGutter(t *testing.T) {
	testui.ForceTrueColor(t)

	view := Render(State{SelectionID: "demo-x", Error: "timed out", Width: 80, Height: 20})
	if want := "  " + drawnIn(styles.ErrorTextColor, "load failed: demo-x: timed out"); !strings.HasPrefix(view, want) {
		t.Errorf("the error is %q, want it to open with %q", view, want)
	}
}

// An issue with no relation says so on a quiet row after the gutter.
func TestNoDependenciesIsAQuietRow(t *testing.T) {
	testui.ForceTrueColor(t)

	lines := renderDependenciesPaneLines(domain.IssueDetail{}, "", 40, false, 0)
	if want := drawnIn(styles.TextMutedColor, "  "+noDependencies); len(lines) != 1 || !strings.HasPrefix(lines[0], want) {
		t.Errorf("the pane draws %q, want one row that opens with %q", lines, want)
	}
}

// A field of the Details pane is its label muted and its value in the text
// colour.
func TestADetailsFieldIsAMutedLabelAndAPrimaryValue(t *testing.T) {
	testui.ForceTrueColor(t)

	lines := renderMetadataRail(domain.IssueDetail{Summary: domain.IssueSummary{Type: "feature", Status: "open", Priority: 1}}, 40)
	typeLine := ""
	for _, line := range lines {
		if strings.Contains(line, "Type") {
			typeLine = line
		}
	}
	for _, want := range []string{drawnIn(styles.TextMutedColor, "Type    "), drawnIn(styles.TextPrimaryColor, "feature")} {
		if !strings.Contains(typeLine, want) {
			t.Errorf("the Type field is %q, want it to hold %q", typeLine, want)
		}
	}
}

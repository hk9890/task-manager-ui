package issuerow

import (
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/domain"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// A closed relation row recedes as a closed card does: its title in the
// secondary text colour and its priority muted, except while it is selected.
func TestRenderReferenceCompactClosedRowRecedesUnlessSelected(t *testing.T) {
	testui.ForceTrueColor(t)

	render := func(status string, selected bool) string {
		return RenderReferenceCompact(ReferenceRenderConfig{
			Issue:    domain.IssueReference{ID: "TM-9", Title: "Relation", Type: "task", Status: status, Priority: 1},
			Width:    60,
			Styled:   true,
			Selected: selected,
		})
	}
	recededTitle := testui.DrawnIn(styles.TextSecondaryColor, "Relation")
	mutedPriority := testui.DrawnIn(styles.TextMutedColor, "P1")

	if got := render("closed", false); !strings.Contains(got, recededTitle) || !strings.Contains(got, mutedPriority) {
		t.Errorf("a closed relation row does not recede: %q", got)
	}
	for _, tc := range []struct {
		status   string
		selected bool
	}{{"open", false}, {"closed", true}} {
		if got := render(tc.status, tc.selected); strings.Contains(got, recededTitle) || strings.Contains(got, mutedPriority) {
			t.Errorf("%s, selected %v: the row recedes: %q", tc.status, tc.selected, got)
		}
	}
}

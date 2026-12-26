package styles

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

// A full screen draws no hue of its own: the subtitle and a section heading
// are the grey of secondary text, so the one hue left is the focus colour.
func TestAFullScreenDrawsItsSubtitleAndHeadingsInSecondaryText(t *testing.T) {
	testui.ForceTrueColor(t)

	lines := strings.Split(Screen(ScreenConfig{Width: 40, Height: 10, Title: "Help", Subtitle: "Every key"}), "\n")
	if want := testui.DrawnIn(TextSecondaryColor, "Every key"); len(lines) < 3 || !strings.Contains(lines[2], want) {
		t.Errorf("the subtitle is not drawn in secondary text %q: %q", want, lines)
	}

	on, _, _ := strings.Cut(lipgloss.NewStyle().Bold(true).Foreground(TextSecondaryColor).Render("x"), "x")
	if got := SectionHeading("Theme", 30); !strings.HasPrefix(got, on+"Theme") {
		t.Errorf("the section heading does not open bold in secondary text %q: %q", on, got)
	}
}

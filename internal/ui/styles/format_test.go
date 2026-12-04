package styles

import (
	"image/color"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

func TestSelectionPrefix(t *testing.T) {
	t.Run("idle prefix", func(t *testing.T) {
		plain, rendered := SelectionPrefix(false, true)
		if plain != "  " || rendered != "  " {
			t.Fatalf("expected idle gutter prefixes to be two spaces, got plain=%q rendered=%q", plain, rendered)
		}
	})

	t.Run("selected unstyled", func(t *testing.T) {
		plain, rendered := SelectionPrefix(true, false)
		if plain != "▌ " || rendered != "▌ " {
			t.Fatalf("expected unstyled selected prefix, got plain=%q rendered=%q", plain, rendered)
		}
	})

	t.Run("selected styled", func(t *testing.T) {
		testui.ForceTrueColor(t)

		plain, rendered := SelectionPrefix(true, true)
		if plain != "▌ " {
			t.Fatalf("expected plain selected prefix to stay canonical, got %q", plain)
		}
		if !strings.Contains(rendered, "\x1b[") {
			t.Fatalf("expected styled selected prefix to include ANSI, got %q", rendered)
		}
		if lipgloss.Width(rendered) != 2 {
			t.Fatalf("expected styled selected prefix display width 2, got %d (%q)", lipgloss.Width(rendered), rendered)
		}
	})
}

// drawnIn is text drawn in the foreground c, as Lip Gloss opens such a run.
func drawnIn(c color.Color, text string) string {
	on, _, _ := strings.Cut(lipgloss.NewStyle().Foreground(c).Render("x"), "x")
	return on + text
}

// A list divider is the age divider of a board column: a muted label after
// the gutter and a quiet rule to one cell short of the edge. It takes the
// first form that leaves a rule, and the last form, cut, when none does.
func TestAListDividerIsAMutedLabelOverAQuietRule(t *testing.T) {
	testui.ForceTrueColor(t)

	wide := ListDivider(40, "Linked · 3", "Linked")
	if !strings.HasPrefix(wide, drawnIn(TextMutedColor, "  Linked · 3"+sgrReset+" ")) {
		t.Errorf("the label is not muted after the gutter: %q", wide)
	}
	if rule := drawnIn(ShellRuleColor, ruleGlyph); !strings.Contains(wide, rule) {
		t.Errorf("the rule is not drawn in the shell rule colour %q: %q", rule, wide)
	}
	if got := lipgloss.Width(wide); got != 39 {
		t.Errorf("the divider is %d cells wide, want 39", got)
	}

	if short := ListDivider(14, "Linked · 3", "Linked"); !strings.HasPrefix(short, drawnIn(TextMutedColor, "  Linked"+sgrReset+" ")) {
		t.Errorf("at width 14 the divider does not take the short form: %q", short)
	}

	if cut := ListDivider(8, "Linked · 3", "Linked"); cut != drawnIn(TextMutedColor, "  Linked"+sgrReset) {
		t.Errorf("at width 8 the divider is not the short form alone: %q", cut)
	}
}

func TestAGroupHeadingIsBoldAndMuted(t *testing.T) {
	testui.ForceTrueColor(t)

	on, _, _ := strings.Cut(lipgloss.NewStyle().Bold(true).Foreground(TextMutedColor).Render("x"), "x")
	if got := GroupHeading("Last message"); !strings.HasPrefix(got, on+"Last message") {
		t.Errorf("the heading does not open bold and muted %q: %q", on, got)
	}
}

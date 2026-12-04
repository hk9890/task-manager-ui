package styles

import (
	"image/color"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

// TestLegendKeyDrawsArrowKeysAsGlyphs: an arrow key is the glyph of the
// applied set, a rebound key is kept as written, and a pair joins two one-cell
// arrow glyphs and puts a slash between any other two, one-letter keys too.
func TestLegendKeyDrawsArrowKeysAsGlyphs(t *testing.T) {
	applied := Glyphs
	t.Cleanup(func() { Glyphs = applied })

	Glyphs = glyphSets["unicode"]
	for name, want := range map[string]string{"left": "←", "right": "→", "up": "↑", "down": "↓", "j": "j", "pgup": "pgup"} {
		if got := LegendKey(name); got != want {
			t.Errorf("unicode: LegendKey(%q) = %q, want %q", name, got, want)
		}
	}
	for _, tc := range []struct{ first, second, want string }{
		{"left", "right", "←→"},
		{"up", "down", "↑↓"},
		{"pgup", "pgdown", "pgup/pgdown"},
		{"up", "pgup", "↑/pgup"},
		{"j", "k", "j/k"},
	} {
		if got := LegendPair(tc.first, tc.second); got != tc.want {
			t.Errorf("unicode: LegendPair(%q, %q) = %q, want %q", tc.first, tc.second, got, tc.want)
		}
	}

	Glyphs = glyphSets["ascii"]
	if got := LegendPair("left", "right"); got != "left/right" {
		t.Errorf("ascii: LegendPair(left, right) = %q, want %q", got, "left/right")
	}
}

func TestKeyLegendDropsTrailingHintsThatDoNotFit(t *testing.T) {
	hints := []KeyHint{{Key: "q", Desc: "quit"}, {Key: "?", Desc: "help"}, {Desc: "read only"}, {Key: "enter", Desc: "open"}}
	const all = "q quit · ? help · read only · enter open"
	legend := func(width int) string { return testui.Downsample(KeyLegend(hints, width)) }

	if got := legend(0); got != all {
		t.Fatalf("width 0 draws every hint: got %q, want %q", got, all)
	}
	if got := legend(lipgloss.Width(all)); got != all {
		t.Fatalf("a legend that fits exactly was cut: %q", got)
	}

	for width := lipgloss.Width("q quit"); width < lipgloss.Width(all); width++ {
		got := legend(width)
		if lipgloss.Width(got) > width {
			t.Errorf("width %d: legend is %d cells wide: %q", width, lipgloss.Width(got), got)
		}
		// What is left is whole hints from the front, never a cut one, and the
		// mark of the drop where it fits.
		kept := strings.TrimSuffix(got, legendCut)
		if !strings.HasPrefix(all, kept) || !strings.HasPrefix(all[len(kept):], legendSeparator) {
			t.Errorf("width %d: legend %q is not a run of whole leading hints", width, got)
		}
		if marked := kept != got; marked != (lipgloss.Width(kept)+lipgloss.Width(legendCut) <= width) {
			t.Errorf("width %d: legend %q: the mark is drawn exactly where it fits", width, got)
		}
	}

	if got := legend(lipgloss.Width("q quit · ? help")); got != "q quit · ? help" {
		t.Errorf("expected the two hints that fit and no room for the mark, got %q", got)
	}
	if got := legend(lipgloss.Width("q quit · ? help …")); got != "q quit · ? help …" {
		t.Errorf("expected the two hints that fit and the mark, got %q", got)
	}
	// The first hint is cut rather than dropped: a legend is never empty.
	if got := legend(lipgloss.Width("q quit") - 1); got != "q qu…" {
		t.Errorf("expected the first hint cut to the width, got %q", got)
	}
}

// TestKeyLegendStyledKeepsToTheWidth: the escapes of a styled legend are not
// cells, so the fit is the same with colour on.
func TestKeyLegendStyledKeepsToTheWidth(t *testing.T) {
	testui.ForceTrueColor(t)

	hints := []KeyHint{{Key: "q", Desc: "quit"}, {Key: "?", Desc: "help"}}
	got := KeyLegend(hints, 10)
	if !strings.Contains(got, "\x1b[") {
		t.Fatalf("expected a styled legend, got %q", got)
	}
	if lipgloss.Width(got) != lipgloss.Width("q quit …") {
		t.Fatalf("expected the first hint and the mark at width 10, got %q", got)
	}
}

// TestKeyLegendMutesTheKeyAndNotWhatItDoes: the key is the muted run and the
// description a step brighter, in the secondary text colour; the separator is the rule's colour, and the
// mark of a drop is muted as a key is.
func TestKeyLegendMutesTheKeyAndNotWhatItDoes(t *testing.T) {
	testui.ForceTrueColor(t)

	run := func(role color.Color, text string) string {
		return lipgloss.NewStyle().Foreground(role).Render(text)
	}
	if ShellFooterHelpColor == TextSecondaryColor || TextSecondaryColor == TextPrimaryColor || ShellRuleColor == ShellFooterHelpColor {
		t.Fatal("fixture: the legend's roles share a colour")
	}

	hints := []KeyHint{{Key: "q", Desc: "quit"}, {Key: "?", Desc: "help"}, {Key: "enter", Desc: "open"}}
	want := run(ShellFooterHelpColor, "q") + " " + run(TextSecondaryColor, "quit") +
		run(ShellRuleColor, " · ") +
		run(ShellFooterHelpColor, "?") + " " + run(TextSecondaryColor, "help") +
		run(ShellFooterHelpColor, " …")
	if got := KeyLegend(hints, lipgloss.Width("q quit · ? help …")); got != want {
		t.Errorf("legend:\n got %q\nwant %q", got, want)
	}
}

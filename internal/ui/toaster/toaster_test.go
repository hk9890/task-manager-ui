package toaster

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/theme"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

func TestShowHide(t *testing.T) {
	m := New()
	if m.Visible() {
		t.Fatalf("new toaster should not be visible")
	}

	m = m.Show("done", StyleSuccess)
	if !m.Visible() {
		t.Fatalf("toaster should be visible after Show")
	}
	if !strings.Contains(m.View(), "done") {
		t.Fatalf("toast view should contain message")
	}

	m = m.Hide()
	if m.Visible() {
		t.Fatalf("toaster should not be visible after Hide")
	}
}

func TestOverlayReturnsBackgroundWhenHidden(t *testing.T) {
	bg := "background"
	m := New()
	if got := m.Overlay(bg, 20, 5); got != bg {
		t.Fatalf("expected background unchanged when hidden")
	}
}

func TestViewStylesAreDistinctAndContainContent(t *testing.T) {
	t.Parallel()

	message := "repository timeout"
	model := New()

	views := map[Style]string{
		StyleError:   model.Show(message, StyleError).View(),
		StyleWarn:    model.Show(message, StyleWarn).View(),
		StyleInfo:    model.Show(message, StyleInfo).View(),
		StyleSuccess: model.Show(message, StyleSuccess).View(),
	}

	for style, view := range views {
		if !strings.Contains(view, message) {
			t.Fatalf("style %v view should contain message %q, got %q", style, message, view)
		}
	}

	if views[StyleError] == views[StyleWarn] ||
		views[StyleError] == views[StyleInfo] ||
		views[StyleError] == views[StyleSuccess] ||
		views[StyleWarn] == views[StyleInfo] ||
		views[StyleWarn] == views[StyleSuccess] ||
		views[StyleInfo] == views[StyleSuccess] {
		t.Fatalf("expected all toast style views to be visually distinct")
	}
}

func TestShowBumpsSeqMonotonically(t *testing.T) {
	t.Parallel()

	if got := New().Seq(); got != 0 {
		t.Fatalf("new toaster Seq should be 0, got %d", got)
	}

	m1 := New().Show("a", StyleSuccess)
	m2 := m1.Show("b", StyleInfo)

	if m2.Seq() != m1.Seq()+1 {
		t.Fatalf("Show should bump Seq: m1.Seq()=%d, m2.Seq()=%d, want m2 == m1+1", m1.Seq(), m2.Seq())
	}
}

func TestScheduleDismissEmitsDismissMsgWithSeq(t *testing.T) {
	t.Parallel()

	const seq = 7
	cmd := ScheduleDismiss(time.Millisecond, seq)
	if cmd == nil {
		t.Fatalf("ScheduleDismiss should return a non-nil cmd")
	}

	// tea.Tick blocks for the duration when invoked, so keep it tiny.
	msg := cmd()
	dismiss, ok := msg.(DismissMsg)
	if !ok {
		t.Fatalf("expected DismissMsg, got %T", msg)
	}
	if dismiss.Seq != seq {
		t.Fatalf("DismissMsg.Seq = %d, want %d", dismiss.Seq, seq)
	}
}

func TestOverlayUsesProvidedTerminalWidth(t *testing.T) {
	t.Parallel()

	const width = 50
	const height = 5

	bgLine := strings.Repeat(".", width)
	bg := strings.Join([]string{bgLine, bgLine, bgLine, bgLine, bgLine}, "\n")

	m := New().Show("Saved", StyleSuccess)
	overlaid := m.Overlay(bg, width, height)

	if !strings.Contains(overlaid, "Saved") {
		t.Fatalf("expected overlaid toast to contain message, got %q", overlaid)
	}

	for i, line := range strings.Split(overlaid, "\n") {
		if lipgloss.Width(line) != width {
			t.Fatalf("line %d width mismatch: want %d, got %d", i, width, lipgloss.Width(line))
		}
	}
}

func TestToastGlyphWidthsAgreeWithWcwidth(t *testing.T) {
	// Apply writes package variables, so this test is not parallel.
	t.Cleanup(func() {
		if err := styles.Apply("catppuccin-mocha", "unicode", colorprofile.TrueColor); err != nil {
			t.Fatalf("restore the initial styles: %v", err)
		}
	})

	// The frame is sized with lipgloss.Width and drawn by a terminal following
	// wcwidth. A glyph the two measure differently makes overlay.Place splice
	// the line short, so the toast renders as a broken box with no message.
	for _, set := range theme.GlyphSets() {
		if err := styles.Apply("catppuccin-mocha", set, colorprofile.TrueColor); err != nil {
			t.Fatalf("Apply(%q): %v", set, err)
		}
		g := styles.Glyphs
		for _, glyph := range []string{g.ToastSuccess, g.ToastError, g.ToastInfo, g.ToastWarn} {
			if glyph == "" {
				t.Errorf("%s: a toast severity has no glyph", set)
			}
			if got, want := lipgloss.Width(glyph), ansi.StringWidthWc(glyph); got != want {
				t.Errorf("%s: glyph %q: lipgloss.Width = %d, ansi.StringWidthWc = %d", set, glyph, got, want)
			}
		}
	}
}

// TestTheToastClosesAboveTheBottomBorderWithABlankCellEachSide: on a
// 10-row screen the toast's bottom border is on row 7, so the bottom border
// of a column on row 8 stays whole, and a blank cell stands left and right
// of the box.
func TestTheToastClosesAboveTheBottomBorderWithABlankCellEachSide(t *testing.T) {
	t.Parallel()

	const width, height = 40, 10
	bg := rectOf(".", width, height)
	lines := strings.Split(testui.Plain(New().Show("Saved", StyleSuccess).Overlay(bg, width, height)), "\n")
	if !strings.Contains(lines[7], "╰") || strings.Contains(lines[8], "╰") {
		t.Errorf("the toast does not close on row 7:\n%s", strings.Join(lines, "\n"))
	}
	if !strings.Contains(lines[7], ". ╰") || !strings.Contains(lines[7], "╯ .") {
		t.Errorf("no blank cell stands beside the box: %q", lines[7])
	}
}

// TestTheToastGlyphIsDrawnInTheBorderRole: the severity glyph takes the
// colour of the toast's border. Not parallel: the colour profile is
// process-wide.
func TestTheToastGlyphIsDrawnInTheBorderRole(t *testing.T) {
	testui.ForceTrueColor(t)

	for _, tc := range []struct {
		style Style
		glyph string
		role  color.Color
	}{
		{StyleSuccess, styles.Glyphs.ToastSuccess, styles.ToastBorderSuccessColor},
		{StyleError, styles.Glyphs.ToastError, styles.ToastBorderErrorColor},
		{StyleInfo, styles.Glyphs.ToastInfo, styles.ToastBorderInfoColor},
		{StyleWarn, styles.Glyphs.ToastWarn, styles.ToastBorderWarnColor},
	} {
		want := lipgloss.NewStyle().Foreground(tc.role).Render(tc.glyph)
		if view := New().Show("Saved", tc.style).View(); !strings.Contains(view, want) {
			t.Errorf("style %v: the glyph %q is not in the border role: %q", tc.style, tc.glyph, view)
		}
	}
}

func rectOf(fill string, width, height int) string {
	return strings.TrimSuffix(strings.Repeat(strings.Repeat(fill, width)+"\n", height), "\n")
}

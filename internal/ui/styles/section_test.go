package styles

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

// TestFormSectionBottomNoteKeepsTheBoxWidth: a note on the bottom border
// leaves that border exactly as wide as the top one, and a note too long for
// it leaves the plain border.
func TestFormSectionBottomNoteKeepsTheBoxWidth(t *testing.T) {
	for _, note := range []string{"4 more", "3 earlier · 18 more", "a note far too long for this box"} {
		box := FormSection(FormSectionConfig{Width: 24, Height: 4, TopLeft: "Ready", TopRight: "12", BottomRight: note})
		lines := strings.Split(ansi.Strip(box), "\n")
		bottom := lines[len(lines)-1]
		if got := lipgloss.Width(bottom); got != 24 {
			t.Errorf("note %q: bottom border is %d cells, want 24: %q", note, got, bottom)
		}
		if fits := lipgloss.Width(note) <= 24-2-4; fits != strings.Contains(bottom, note) {
			t.Errorf("note %q: drawn %v, want %v: %q", note, strings.Contains(bottom, note), fits, bottom)
		}
	}
}

func TestFormSectionRendersBordersAndContent(t *testing.T) {
	got := FormSection(FormSectionConfig{
		Content:            []string{"Body"},
		Width:              20,
		TopLeft:            "Title",
		Focused:            true,
		FocusedBorderColor: BorderHighlightFocusColor,
	})

	for _, needle := range []string{"╭", "╮", "╰", "╯", "Title", "Body"} {
		if !strings.Contains(got, needle) {
			t.Fatalf("expected output to contain %q", needle)
		}
	}
}

func TestFormSectionReturnsTooNarrowLiteralBelowWidth6(t *testing.T) {
	for _, w := range []int{0, 1, 3, 5} {
		got := FormSection(FormSectionConfig{
			Content: []string{"Body"},
			Width:   w,
			TopLeft: "Title",
		})
		if got != "too narrow" {
			t.Fatalf("width=%d: expected literal \"too narrow\", got %q", w, got)
		}
	}
}

func TestFormSectionRendersNormallyAtWidth6(t *testing.T) {
	got := FormSection(FormSectionConfig{
		Content: []string{"x"},
		Width:   6,
	})
	if got == "too narrow" {
		t.Fatalf("width=6: expected normal render, got \"too narrow\"")
	}
	if !strings.Contains(got, "╭") {
		t.Fatalf("width=6: expected border characters, got %q", got)
	}
}

func TestFormSectionPadsToRequestedHeight(t *testing.T) {
	got := FormSection(FormSectionConfig{
		Content: []string{"Body"},
		Width:   20,
		Height:  6,
		TopLeft: "Title",
	})

	lines := strings.Split(got, "\n")
	if len(lines) != 6 {
		t.Fatalf("expected 6 lines, got %d:\n%s", len(lines), got)
	}
}

// TestOverlayFrameInlaysTheTitleAndTheNoteInItsRoles: the title is bold in
// OverlayTitleColor on the top border, the note muted on the bottom border,
// the border in OverlayBorderColor, and every line is the frame's width.
func TestOverlayFrameInlaysTheTitleAndTheNoteInItsRoles(t *testing.T) {
	testui.ForceTrueColor(t)

	frame := OverlayFrame(OverlayFrameConfig{Title: "Close agent", Note: "shift+drag", Content: []string{"body"}, Width: 30})
	lines := strings.Split(frame, "\n")
	title := lipgloss.NewStyle().Bold(true).Foreground(OverlayTitleColor).Render("Close agent")
	if !strings.Contains(lines[0], title) {
		t.Errorf("the top border has no bold title in OverlayTitleColor: %q", lines[0])
	}
	if !strings.HasPrefix(lines[0], drawnIn(OverlayBorderColor, "╭")) {
		t.Errorf("the border is not in OverlayBorderColor: %q", lines[0])
	}
	if last := lines[len(lines)-1]; !strings.Contains(last, drawnIn(TextMutedColor, "shift+drag")) {
		t.Errorf("the bottom border has no muted note: %q", last)
	}
	for i, line := range lines {
		if got := lipgloss.Width(line); got != 30 {
			t.Errorf("line %d is %d wide, want 30: %q", i, got, ansi.Strip(line))
		}
	}
}

// TestOverlayFrameCutsALongTitleAndKeepsADash: a title wider than the frame
// is cut, and one dash stays between it and the corner.
func TestOverlayFrameCutsALongTitleAndKeepsADash(t *testing.T) {
	top := strings.Split(ansi.Strip(OverlayFrame(OverlayFrameConfig{Title: strings.Repeat("x", 40), Width: 20})), "\n")[0]
	if got := lipgloss.Width(top); got != 20 {
		t.Errorf("the top border is %d wide, want 20: %q", got, top)
	}
	if !strings.HasSuffix(top, "… ─╮") {
		t.Errorf("the cut title leaves no dash before the corner: %q", top)
	}
}

// TestFormSectionTopBorderKeepsBothCornersWhenTheTitlesDoNotFit: a top border
// is the box's width with both corners at every width. The note goes first,
// then the title is cut with "…".
func TestFormSectionTopBorderKeepsBothCornersWhenTheTitlesDoNotFit(t *testing.T) {
	cases := []struct {
		width       int
		left, right string
		want        string
	}{
		{width: 22, left: "Dependencies", right: "0", want: "╭─ Dependencies ─ 0 ─╮"},
		{width: 21, left: "Dependencies", right: "0", want: "╭─ Dependencies ────╮"},
		{width: 13, left: "Details", want: "╭─ Details ─╮"},
		{width: 12, left: "Details", want: "╭─ Detai… ─╮"},
		{width: 6, left: "Details", right: "3", want: "╭────╮"},
		{width: 8, right: "1 comment", want: "╭──────╮"},
	}
	for _, c := range cases {
		box := FormSection(FormSectionConfig{Width: c.width, Height: 3, TopLeft: c.left, TopRight: c.right})
		if top := strings.Split(ansi.Strip(box), "\n")[0]; top != c.want {
			t.Errorf("width %d, %q and %q: top border %q, want %q", c.width, c.left, c.right, top, c.want)
		}
	}
}

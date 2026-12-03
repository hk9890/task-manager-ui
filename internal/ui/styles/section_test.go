package styles

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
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

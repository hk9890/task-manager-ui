package detail

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/domain"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

func previewOf(description string) PreviewState {
	return PreviewState{
		Detail: domain.IssueDetail{
			Summary:     domain.IssueSummary{ID: "tm-7", Title: "Auth redesign", Type: "doc", Status: "open"},
			Description: description,
		},
		Width:  60,
		Height: 12,
	}
}

func TestThePreviewDrawsTheHeaderAndTheBodyInItsBox(t *testing.T) {
	view := testui.Downsample(RenderPreview(previewOf("The body of the doc.")))

	testui.AssertContainsAll(t, view, "Preview", "tm-7", "Auth redesign", "The body of the doc.")
	testui.AssertNotContainsAny(t, view, "Description", "Comments", "edit")
	lines := strings.Split(view, "\n")
	if len(lines) != 12 {
		t.Fatalf("the pane is %d lines, want 12", len(lines))
	}
	for idx, line := range lines {
		if got := lipgloss.Width(line); got != 60 {
			t.Fatalf("line %d is %d cells, want 60:\n%s", idx, got, view)
		}
	}
}

// Every line of text in the Preview starts after the 2-cell gutter, in the
// column of the pane title; only the rule runs from border to border.
func TestThePreviewDrawsItsTextAfterTheGutter(t *testing.T) {
	testui.ForceTrueColor(t)

	state := previewOf("Session notes, plain.")
	state.Detail.Notes = "## Part"
	lines, _ := previewLines(state, 58, 10)
	for idx, want := range []string{"  D P0 OPN tm-7", "  Auth redesign", "──────", "  Session notes, plain.", "", "  Notes", "  ## Part"} {
		if got := textutil.StripANSI(lines[idx]); !strings.HasPrefix(got, want) || (want == "" && got != "") {
			t.Errorf("line %d is %q, want it to start with %q", idx, got, want)
		}
	}
	if want := "  " + boldIn(styles.TextPrimaryColor, "Auth redesign"); !strings.HasPrefix(lines[1], want) {
		t.Errorf("the title is %q, want it to open with %q", lines[1], want)
	}
	if want := "  " + boldIn(styles.TextMutedColor, "Notes"); !strings.HasPrefix(lines[5], want) {
		t.Errorf("the notes heading is %q, want it to open with %q", lines[5], want)
	}

	state.Error = "the store gave no reason"
	failed, _ := previewLines(state, 58, 10)
	if want := "  " + drawnIn(styles.ErrorTextColor, "load failed: the store gave no reason"); !strings.HasPrefix(failed[3], want) {
		t.Errorf("the error is %q, want it to open with %q", failed[3], want)
	}
	if strings.Contains(strings.Join(failed, "\n"), styles.Glyphs.ToastWarn) {
		t.Errorf("the error holds the toast glyph: %q", failed)
	}
}

// The header stays while the body scrolls under it, and the bottom border
// counts the body lines outside the window.
func TestThePreviewScrollsUnderItsHeaderAndCountsWhatItDoesNotShow(t *testing.T) {
	var paragraphs []string
	for i := 1; i <= 30; i++ {
		paragraphs = append(paragraphs, fmt.Sprintf("Line %02d.", i))
	}
	state := previewOf(strings.Join(paragraphs, "\n\n"))

	top := strings.Split(testui.Downsample(RenderPreview(state)), "\n")
	if !strings.Contains(top[4], "Line 01.") || !strings.HasSuffix(top[len(top)-1], " 52 more ─╯") {
		t.Fatalf("the top of the doc is not drawn with the rest counted:\n%s", strings.Join(top, "\n"))
	}

	state.ScrollOffset = PreviewMaxOffset(state)
	bottom := strings.Split(testui.Downsample(RenderPreview(state)), "\n")
	if !strings.Contains(bottom[1], "tm-7") || !strings.Contains(bottom[2], "Auth redesign") {
		t.Errorf("the header scrolled away:\n%s", strings.Join(bottom, "\n"))
	}
	if !strings.Contains(bottom[len(bottom)-2], "Line 30.") || !strings.HasSuffix(bottom[len(bottom)-1], " 52 earlier ─╯") {
		t.Errorf("the end of the doc is not drawn with the rest counted:\n%s", strings.Join(bottom, "\n"))
	}
	testui.AssertNotContainsAny(t, strings.Join(bottom, "\n"), "earlier)", "more)")
	if got := PreviewPageRows(state); got != 6 {
		t.Errorf("a page is %d lines, want the 7 body rows less one", got)
	}

	if short := previewOf("One line."); PreviewMaxOffset(short) != 0 {
		t.Fatalf("a doc that fits scrolls to %d", PreviewMaxOffset(short))
	}
}

func TestThePreviewStatesInPlaceOfTheBody(t *testing.T) {
	empty := previewOf("")
	empty.Empty = true
	testui.AssertContainsAll(t, testui.Downsample(RenderPreview(empty)), "Nothing selected")

	failed := previewOf("The body of the doc.")
	failed.Error = "store is gone"
	view := testui.Downsample(RenderPreview(failed))
	testui.AssertContainsAll(t, view, "Auth redesign", "load failed: store is gone")
	testui.AssertNotContainsAny(t, view, "The body of the doc.")

	loading := previewOf("The body of the doc.")
	loading.Skeleton = true
	view = testui.Downsample(RenderPreview(loading))
	testui.AssertContainsAll(t, view, "Auth redesign", "░")
	testui.AssertNotContainsAny(t, view, "The body of the doc.")

	testui.AssertContainsAll(t, testui.Downsample(RenderPreview(previewOf(""))), "(no description)")
}

package fatalerror_test

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/fatalerror"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// On a wide terminal the body keeps a measure a reader can follow: it is
// wrapped at 72 cells and the block is centred, over the legend "q quit".
func TestTheBodyKeepsAMeasureOnAWideScreen(t *testing.T) {
	t.Parallel()

	body := strings.Repeat("word ", 60)
	view := testui.AnsiEscapePattern.ReplaceAllString(fatalerror.Render(fatalerror.State{Title: "title", Body: body, Width: 200, Height: 30}), "")

	for _, line := range strings.Split(view, "\n") {
		if got := lipgloss.Width(strings.TrimSpace(line)); got > 72 {
			t.Errorf("a body line is %d cells wide, want at most 72: %q", got, strings.TrimSpace(line))
		}
	}
	if !strings.Contains(view, "q quit") || strings.Contains(view, "Press q") {
		t.Errorf("expected the legend %q and not the old hint:\n%s", "q quit", view)
	}
}

func TestTheTitleIsBoldInTheErrorTextColour(t *testing.T) {
	testui.ForceTrueColor(t)
	// ErrorTextColor shares its hue with ToastBorderErrorColor in every
	// theme, so the role takes a colour of its own here.
	previous := styles.ErrorTextColor
	styles.ErrorTextColor = styles.StoreActiveColor
	t.Cleanup(func() { styles.ErrorTextColor = previous })

	view := fatalerror.Render(fatalerror.State{Title: "No task-manager store here", Body: "body", Width: 80, Height: 24})

	on, _, _ := strings.Cut(lipgloss.NewStyle().Bold(true).Foreground(styles.ErrorTextColor).Render("x"), "x")
	if !strings.Contains(view, on+"No task-manager store here") {
		t.Errorf("the title is not bold in ErrorTextColor: %q", view)
	}
}

// TestBodyWrapsAtSpacesAndKeepsAFlagWhole: the body names the flags that open
// a store. A wrap that also breaks after a hyphen put "--" at the end of one
// line and "store-name" at the start of the next.
func TestBodyWrapsAtSpacesAndKeepsAFlagWhole(t *testing.T) {
	t.Parallel()

	const body = "No task-manager store resolved for this directory.\n\n" +
		"Run 'taskmgr init' to create one, use --cwd to point at a directory that has one, " +
		"or use --store-name to open a central store by name."

	for width := 30; width <= 140; width++ {
		view := fatalerror.Render(fatalerror.State{Title: "title", Body: body, Width: width, Height: 24})

		lines := strings.Split(view, "\n")
		for _, line := range lines {
			if got := lipgloss.Width(line); got > width {
				t.Fatalf("width %d: a line is %d cells wide: %q", width, got, line)
			}
			if text := strings.TrimSpace(line); strings.HasSuffix(text, "-") {
				t.Errorf("width %d: a line ends inside a hyphenated word: %q", width, text)
			}
		}
		for _, whole := range []string{"--cwd", "--store-name", "task-manager"} {
			if !strings.Contains(view, whole) {
				t.Errorf("width %d: %q is cut in two:\n%s", width, whole, view)
			}
		}
	}

	// A word wider than the screen is the one thing still broken, so that no
	// line runs through the margin.
	long := strings.Repeat("x", 50)
	for _, line := range strings.Split(fatalerror.Render(fatalerror.State{Title: "title", Body: "see " + long, Width: 30, Height: 24}), "\n") {
		if got := lipgloss.Width(line); got > 30 {
			t.Fatalf("a line with a word wider than the screen is %d cells wide: %q", got, line)
		}
	}
}

func TestViewContainsExpectedContent(t *testing.T) {
	t.Parallel()

	view := fatalerror.Render(fatalerror.State{
		Title:  "task manager is not available",
		Body:   "The task-manager backend could not be initialized.",
		Width:  80,
		Height: 24,
	})

	checks := []string{"task manager is not available", "task-manager", "q"}
	for _, want := range checks {
		if !strings.Contains(view, want) {
			t.Errorf("expected %q in Render(80,24), output:\n%s", want, view)
		}
	}
}

func TestViewNoDatabaseShowsTailoredContent(t *testing.T) {
	t.Parallel()

	view := fatalerror.Render(fatalerror.State{
		Title:  "No task-manager store here",
		Body:   "No .tasks store was found in this directory.",
		Width:  80,
		Height: 24,
	})

	if !strings.Contains(view, "No task-manager store here") {
		t.Errorf("expected title in no-database view, got:\n%s", view)
	}
	if !strings.Contains(view, "No .tasks store") {
		t.Errorf("expected body in no-database view, got:\n%s", view)
	}
}

func TestViewZeroDimensionsDoesNotPanic(t *testing.T) {
	t.Parallel()

	view := fatalerror.Render(fatalerror.State{Title: "title", Body: "body"})

	if !strings.Contains(view, "title") {
		t.Errorf("expected title in Render(0,0), output:\n%s", view)
	}
}

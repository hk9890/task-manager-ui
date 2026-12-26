package agentwindow

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// The window draws in neutral roles: a chip in the secondary text on the
// selection surface, your turns in the query accent, and the mode word in
// text colours, never in an agent's status colours.
func TestTheWindowDrawsInNeutralRoles(t *testing.T) {
	testui.ForceTrueColor(t)
	state := State{Width: 100, Height: 30, Chips: []string{"issue tm-1"}, Lines: []Line{{Role: RoleYou, Text: "why?"}}}

	view := Render(state)
	for name, want := range map[string]string{
		"chip":         lipgloss.NewStyle().Foreground(styles.TextSecondaryColor).Background(styles.RowSelectedBgColor).Render(" issue tm-1 "),
		"your turn":    lipgloss.NewStyle().Bold(true).Foreground(styles.QueryAccentColor).Render("you:"),
		"answers only": lipgloss.NewStyle().Foreground(styles.TextMutedColor).Render("answers only"),
	} {
		if !strings.Contains(view, want) {
			t.Errorf("the %s is not drawn in its role:\n%q", name, view)
		}
	}
	state.MayChange = true
	mayChange := lipgloss.NewStyle().Foreground(styles.TextPrimaryColor).Bold(true).Render("may change the issues")
	if !strings.Contains(Render(state), mayChange) {
		t.Error("may change the issues is not drawn bold in the primary text")
	}
}

// A list longer than the window keeps its title, and scrolls so the entry
// under the cursor is drawn.
func TestALongListKeepsItsTitleAndShowsTheCursor(t *testing.T) {
	var commands []Command
	for i := range 30 {
		commands = append(commands, Command{Name: fmt.Sprintf("entry-%02d", i)})
	}
	for _, cursor := range []int{0, 29} {
		view := testui.Plain(Render(State{Width: 80, Height: 24, Commands: commands, CommandCursor: cursor, ListTitle: "conversations"}))
		want := fmt.Sprintf("entry-%02d", cursor)
		if !strings.Contains(view, "conversations") || !strings.Contains(view, want) {
			t.Errorf("cursor %d: the view lacks the title or %s:\n%s", cursor, want, view)
		}
		if lines := strings.Count(view, "\n") + 1; lines != 22 {
			t.Errorf("cursor %d: the window is %d rows, want 22", cursor, lines)
		}
	}
}

// Until the conversation is known the window says that it reads: no status word,
// and no hint of a new conversation. The context is drawn already.
func TestALoadingWindowSaysThatItReads(t *testing.T) {
	state := State{Width: 100, Height: 30, Title: "Agent", Chips: []string{"issue tm-1"}, Hint: "Ask anything", Loading: true}
	view := testui.Plain(Render(state))
	testui.AssertContainsAll(t, view, "issue tm-1", ReadingText)
	testui.AssertNotContainsAny(t, view, "Ask anything", "new")

	state.Loading = false
	view = testui.Plain(Render(state))
	testui.AssertContainsAll(t, view, "Ask anything", "new")
	testui.AssertNotContainsAny(t, view, ReadingText)
}

// HitTest finds each button on the cells Render draws it on, with the window
// centred on the screen; a cell beside the row is on no button.
func TestHitTestFindsTheButtonsWhereTheyAreDrawn(t *testing.T) {
	state := State{Width: 100, Height: 30, Buttons: []Button{
		{Label: "New", Key: "alt+n"}, {Label: "Sessions", Key: "alt+s"},
		{Label: "Terminal", Key: "alt+t"}, {Label: "Close agent", Key: "alt+x"},
	}}
	view := Render(state)
	w, _ := Size(state.Width, state.Height)
	left, top := (state.Width-w)/2, (state.Height-lipgloss.Height(view))/2
	for i, b := range state.Buttons {
		x, y := testui.FindCell(t, view, " "+b.Label+" "+b.Key)
		for _, dx := range []int{0, lipgloss.Width(b.Label) + 1} {
			if got := HitTest(state, left+x+dx, top+y); got != i {
				t.Errorf("%s: HitTest at cell %d = %d, want %d", b.Label, dx, got, i)
			}
		}
		if got := HitTest(state, left+x, top+y-1); got != -1 {
			t.Errorf("%s: the row above is on button %d, want none", b.Label, got)
		}
	}
}

// The button under the pointer stands on the hover surface, bold; the others
// do not.
func TestALitButtonIsDrawnOnTheHoverSurface(t *testing.T) {
	testui.ForceTrueColor(t)
	state := State{Width: 100, Height: 30, Buttons: []Button{{Label: "New", Key: "alt+n"}, {Label: "Terminal", Key: "alt+t", Lit: true}}}
	view := Render(state)
	lit := lipgloss.NewStyle().Foreground(styles.ShellActionColor).Background(styles.ShellHoverBgColor).Bold(true)
	if !strings.Contains(view, lit.Render(" Terminal ")) {
		t.Error("the lit button is not on the hover surface")
	}
	if strings.Contains(view, lit.Render(" New ")) {
		t.Error("a button off the pointer is lit")
	}
}

// A window too narrow for every button draws the ones that fit whole, and a
// cell past them, the right border included, is on no button.
func TestANarrowWindowDrawsTheWholeButtonsOnly(t *testing.T) {
	state := State{Width: 40, Height: 20, Buttons: []Button{
		{Label: "New", Key: "alt+n"}, {Label: "Sessions", Key: "alt+s"},
		{Label: "Terminal", Key: "alt+t"}, {Label: "Close agent", Key: "alt+x"},
	}}
	view := testui.Plain(Render(state))
	if !strings.Contains(view, "Sessions alt+s") || strings.Contains(view, "Close") || strings.Contains(view, "Termina") {
		t.Fatalf("the row draws a cut button or misses a whole one:\n%s", view)
	}
	w, _ := Size(state.Width, state.Height)
	left, top := (state.Width-w)/2, (state.Height-lipgloss.Height(view))/2
	x0, y := testui.FindCell(t, view, "Sessions alt+s")
	for x := left + x0 + len("Sessions alt+s "); x < state.Width; x++ {
		if got := HitTest(state, x, top+y); got != -1 {
			t.Errorf("cell %d is on button %d, want none", x, got)
		}
	}
}

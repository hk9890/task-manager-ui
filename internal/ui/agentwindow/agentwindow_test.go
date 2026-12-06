package agentwindow

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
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
		"your turn":    lipgloss.NewStyle().Bold(true).Foreground(styles.QueryAccentColor).Render("you ›"),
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
		view := textutil.StripANSI(Render(State{Width: 80, Height: 24, Commands: commands, CommandCursor: cursor, ListTitle: "conversations"}))
		want := fmt.Sprintf("entry-%02d", cursor)
		if !strings.Contains(view, "conversations") || !strings.Contains(view, want) {
			t.Errorf("cursor %d: the view lacks the title or %s:\n%s", cursor, want, view)
		}
		if lines := strings.Count(view, "\n") + 1; lines != 22 {
			t.Errorf("cursor %d: the window is %d rows, want 22", cursor, lines)
		}
	}
}

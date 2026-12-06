package agentwindow

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
)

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

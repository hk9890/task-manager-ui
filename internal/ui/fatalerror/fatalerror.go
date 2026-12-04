// Package fatalerror provides a full-screen fatal error view for startup failures.
package fatalerror

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// maxMeasure is the widest the body is wrapped, so a wide terminal still
// draws lines a reader can follow.
const maxMeasure = 72

// State is the input to Render: the title/body to show and the size of the
// screen it is drawn on.
type State struct {
	Title  string
	Body   string
	Width  int
	Height int
}

// Render returns a centered full-screen error screen for the given State. It
// mirrors the stateless Render(State) entrypoint used by the other ui/* leaf
// renderers (board, search, details).
func Render(state State) string {
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(styles.ErrorTextColor)

	bodyStyle := lipgloss.NewStyle().
		Foreground(styles.TextPrimaryColor)

	width, height := state.Width, state.Height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	measure := max(1, min(width-4, maxMeasure))

	// The body is wrapped at its spaces, so a flag the body tells the
	// operator to type stays on one line.
	content := lipgloss.JoinVertical(lipgloss.Left,
		titleStyle.Render(state.Title),
		"",
		bodyStyle.Render(strings.Join(textutil.WrapAtSpaces(state.Body, measure), "\n")),
		"",
		styles.KeyLegend([]styles.KeyHint{{Key: "q", Desc: "quit"}}, measure),
	)

	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, content)
}

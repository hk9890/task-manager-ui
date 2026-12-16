// Package overlay provides ANSI-aware overlay placement helpers.
package overlay

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Position specifies where to place overlay content.
type Position int

const (
	// Center places foreground in the center.
	Center Position = iota
	// Bottom places foreground at the bottom center.
	Bottom
	// At places the foreground's top left on the cell X, Y.
	At
)

// Config controls overlay placement.
type Config struct {
	Width    int
	Height   int
	Position Position
	PadX     int
	PadY     int
	// X and Y are the cell At places the foreground on.
	X, Y int
	// Halo blanks a ring of one cell around the foreground, inside Width and
	// Height, so its border never touches the text under it.
	Halo bool
}

// Place renders foreground over background while preserving ANSI styles.
func Place(cfg Config, fg, bg string) string {
	fgLines := strings.Split(fg, "\n")
	bgLines := strings.Split(bg, "\n")

	for len(bgLines) < cfg.Height {
		bgLines = append(bgLines, strings.Repeat(" ", cfg.Width))
	}

	fgHeight := len(fgLines)
	fgWidth := lipgloss.Width(fg)
	startX, startY := Origin(cfg, fgWidth, fgHeight)

	if cfg.Halo {
		left, right := max(startX-1, 0), min(startX+fgWidth+1, cfg.Width)
		blank := strings.Repeat(" ", max(right-left, 0))
		for bgY := max(startY-1, 0); bgY <= startY+fgHeight && bgY < min(len(bgLines), cfg.Height); bgY++ {
			bgLines[bgY] = splice(bgLines[bgY], left, blank)
		}
	}

	for i, fgLine := range fgLines {
		bgY := startY + i
		if bgY >= len(bgLines) {
			break
		}
		bgLines[bgY] = splice(bgLines[bgY], startX, fgLine)
	}

	return strings.Join(bgLines, "\n")
}

// splice draws line over bgLine from the cell x on, keeping the cells of
// bgLine on both sides of it.
func splice(bgLine string, x int, line string) string {
	leftPart := ansi.Truncate(bgLine, x, "")
	leftWidth := ansi.StringWidth(leftPart)
	if leftWidth < x {
		leftPart += strings.Repeat(" ", x-leftWidth)
	}

	endX := x + ansi.StringWidth(line)
	rightPart := ""
	if endX < ansi.StringWidth(bgLine) {
		rightPart = ansi.TruncateLeft(bgLine, endX, "")
	}

	return leftPart + line + rightPart
}

// Origin is the cell where Place puts the top left of a foreground fgWidth
// cells wide and fgHeight rows high. A hit test reads it to find the overlay
// where Place drew it.
func Origin(cfg Config, fgWidth, fgHeight int) (x, y int) {
	switch cfg.Position {
	case At:
		x, y = cfg.X, cfg.Y
	case Bottom:
		x = (cfg.Width - fgWidth) / 2
		y = cfg.Height - fgHeight - cfg.PadY
	default:
		x = (cfg.Width - fgWidth) / 2
		y = (cfg.Height - fgHeight) / 2
	}

	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}

	return x, y
}

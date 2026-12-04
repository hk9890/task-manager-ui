package styles

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
)

// LegendKey is how a legend draws a key: an arrow key as the glyph of the
// applied set, any other key as its name.
func LegendKey(name string) string {
	switch name {
	case "left":
		return Glyphs.KeyLeft
	case "right":
		return Glyphs.KeyRight
	case "up":
		return Glyphs.KeyUp
	case "down":
		return Glyphs.KeyDown
	}
	return name
}

// LegendPair is how a legend draws two keys that do one thing in two
// directions: two arrow glyphs side by side, "←→", and any other two with a
// slash between them, "j/k".
func LegendPair(first, second string) string {
	firstGlyph, secondGlyph := LegendKey(first), LegendKey(second)
	if firstGlyph != first && secondGlyph != second &&
		lipgloss.Width(firstGlyph) == 1 && lipgloss.Width(secondGlyph) == 1 {
		return firstGlyph + secondGlyph
	}
	return firstGlyph + "/" + secondGlyph
}

// KeyHint is one entry of a key legend: a key and what it does. A hint with no
// key is a notice, drawn as its text alone.
type KeyHint struct {
	Key  string
	Desc string
}

const (
	legendSeparator = " · "
	// legendCut ends a legend that dropped hints.
	legendCut = " …"
)

// KeyLegend draws the key legend of a surface on one line: "key what · key
// what", the key muted and what it does a step brighter, below the text of
// the surface. A hint that does
// not fit in width is dropped with every hint after it, so the order of hints
// is their priority, and legendCut marks the drop where it fits. The first
// hint is cut instead, so a legend is never empty. width <= 0 draws them all.
func KeyLegend(hints []KeyHint, width int) string {
	key := lipgloss.NewStyle().Foreground(ShellFooterHelpColor)
	desc := lipgloss.NewStyle().Foreground(TextSecondaryColor)
	separator := lipgloss.NewStyle().Foreground(ShellRuleColor)

	var b strings.Builder
	used := 0
	for _, hint := range hints {
		plain := strings.TrimSpace(hint.Key + " " + hint.Desc)
		cells := lipgloss.Width(plain)
		if used > 0 {
			cells += lipgloss.Width(legendSeparator)
		}
		if width > 0 && used+cells > width {
			if used == 0 {
				return desc.Render(textutil.TruncateString(plain, width))
			}
			if used+lipgloss.Width(legendCut) <= width {
				b.WriteString(key.Render(legendCut))
			}
			break
		}
		if used > 0 {
			b.WriteString(separator.Render(legendSeparator))
		}
		if hint.Key != "" {
			b.WriteString(key.Render(hint.Key))
			b.WriteString(" ")
		}
		b.WriteString(desc.Render(hint.Desc))
		used += cells
	}
	return b.String()
}

package styles

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	borderTopLeft     = "╭"
	borderTopRight    = "╮"
	borderBottomLeft  = "╰"
	borderBottomRight = "╯"
	borderHorizontal  = "─"
	borderVertical    = "│"
)

// FormSectionConfig configures a bordered form section with auto-height.
type FormSectionConfig struct {
	Content []string
	Width   int
	Height  int

	TopLeft  string
	TopRight string
	// BottomRight is a note inlaid at the right end of the bottom border, such
	// as what a list holds beyond its window.
	BottomRight string

	Focused            bool
	FocusedBorderColor color.Color
}

// FormSection renders a rounded section box with optional titles.
// When cfg.Width < 6, returns the literal string "too narrow" with no styling.
func FormSection(cfg FormSectionConfig) string {
	if cfg.Width < 6 {
		return "too narrow"
	}

	borderColor := BorderDefaultColor
	titleColor := TextSecondaryColor
	if cfg.Focused && cfg.FocusedBorderColor != nil {
		borderColor = cfg.FocusedBorderColor
		titleColor = cfg.FocusedBorderColor
	}

	// The title is text, not border, so it stays readable on an unfocused
	// box. The notes on the right and on the bottom are quiet in both states:
	// only the border and the title carry the focus.
	borderStyle := lipgloss.NewStyle().Foreground(borderColor)
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(titleColor)
	noteStyle := lipgloss.NewStyle().Foreground(TextMutedColor)
	innerWidth := cfg.Width - 2
	if innerWidth < 1 {
		innerWidth = 1
	}

	top := buildFormTopBorder(cfg.TopLeft, cfg.TopRight, innerWidth, borderStyle, titleStyle, noteStyle)
	bottom := buildFormBottomBorder(cfg.BottomRight, innerWidth, borderStyle, noteStyle)

	content := cfg.Content
	if len(content) == 0 {
		content = []string{""}
	}
	if cfg.Height > 0 {
		innerHeight := cfg.Height - 2
		if innerHeight < 1 {
			innerHeight = 1
		}
		if len(content) > innerHeight {
			content = content[:innerHeight]
		}
		for len(content) < innerHeight {
			content = append(content, "")
		}
	}

	lines := make([]string, 0, len(content))
	for _, row := range content {
		lineWidth := lipgloss.Width(row)
		pad := ""
		if lineWidth < innerWidth {
			pad = strings.Repeat(" ", innerWidth-lineWidth)
		}
		lines = append(lines, borderStyle.Render(borderVertical)+row+pad+borderStyle.Render(borderVertical))
	}

	return top + "\n" + strings.Join(lines, "\n") + "\n" + bottom
}

func buildFormTopBorder(title, rightTitle string, innerWidth int, borderStyle, titleStyle, noteStyle lipgloss.Style) string {
	if title == "" && rightTitle == "" {
		return borderStyle.Render(borderTopLeft + strings.Repeat(borderHorizontal, innerWidth) + borderTopRight)
	}

	leftPart := ""
	leftWidth := 0
	if title != "" {
		leftPart = titleStyle.Render(title)
		leftWidth = lipgloss.Width(title)
	}

	rightPart := ""
	rightWidth := 0
	if rightTitle != "" {
		rightPart = noteStyle.Render(rightTitle)
		rightWidth = lipgloss.Width(rightTitle)
	}

	dashes := 1
	switch {
	case title != "" && rightTitle != "":
		dashes = innerWidth - leftWidth - rightWidth - 6
	case title != "":
		dashes = innerWidth - leftWidth - 3
	default:
		dashes = innerWidth - rightWidth - 3
	}
	if dashes < 1 {
		dashes = 1
	}

	var b strings.Builder
	b.WriteString(borderStyle.Render(borderTopLeft))
	if title != "" {
		b.WriteString(borderStyle.Render(borderHorizontal + " "))
		b.WriteString(leftPart)
		b.WriteString(borderStyle.Render(" "))
	}
	b.WriteString(borderStyle.Render(strings.Repeat(borderHorizontal, dashes)))
	if rightTitle != "" {
		b.WriteString(borderStyle.Render(" "))
		b.WriteString(rightPart)
		b.WriteString(borderStyle.Render(" " + borderHorizontal))
	}
	b.WriteString(borderStyle.Render(borderTopRight))

	return b.String()
}

// buildFormBottomBorder draws the bottom border, with note inlaid at its
// right end as TopRight is on the top border. A note that leaves no dash
// before it is left out.
func buildFormBottomBorder(note string, innerWidth int, borderStyle, noteStyle lipgloss.Style) string {
	dashes := innerWidth - lipgloss.Width(note) - 3
	if note == "" || dashes < 1 {
		return borderStyle.Render(borderBottomLeft + strings.Repeat(borderHorizontal, innerWidth) + borderBottomRight)
	}
	return borderStyle.Render(borderBottomLeft+strings.Repeat(borderHorizontal, dashes)+" ") +
		noteStyle.Render(note) + borderStyle.Render(" "+borderHorizontal+borderBottomRight)
}

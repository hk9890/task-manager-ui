package styles

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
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

// MinFormSectionWidth is the narrowest box FormSection draws.
const MinFormSectionWidth = 6

// FormSection renders a rounded section box with optional titles. A right
// title that does not fit beside the title is left out, then a title too wide
// for the top border is cut.
// When cfg.Width < MinFormSectionWidth, returns the literal string "too narrow" with no styling.
func FormSection(cfg FormSectionConfig) string {
	if cfg.Width < MinFormSectionWidth {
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

	return top + "\n" + strings.Join(framedLines(content, innerWidth, borderStyle), "\n") + "\n" + bottom
}

// OverlayFrameConfig is an overlay's frame: Title inlaid in the top border,
// Note at the right end of the bottom border.
type OverlayFrameConfig struct {
	Title   string
	Note    string
	Content []string
	Width   int
}

// OverlayFrame frames an overlay: the border in OverlayBorderColor, the title
// bold in OverlayTitleColor, the note in TextMutedColor. Each content line is
// padded to the inner width. A title and a note are each cut so that one dash
// stays on each side of them.
func OverlayFrame(cfg OverlayFrameConfig) string {
	innerWidth := max(cfg.Width-2, 1)
	borderStyle := lipgloss.NewStyle().Foreground(OverlayBorderColor)
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(OverlayTitleColor)
	noteStyle := lipgloss.NewStyle().Foreground(TextMutedColor)
	top := buildFormTopBorder(cfg.Title, "", innerWidth, borderStyle, titleStyle, noteStyle)
	note := textutil.TruncateString(cfg.Note, innerWidth-4)
	bottom := buildFormBottomBorder(note, innerWidth, borderStyle, noteStyle)
	return top + "\n" + strings.Join(framedLines(cfg.Content, innerWidth, borderStyle), "\n") + "\n" + bottom
}

// framedLines puts each line between two side borders, padded to innerWidth.
func framedLines(content []string, innerWidth int, borderStyle lipgloss.Style) []string {
	side := borderStyle.Render(borderVertical)
	lines := make([]string, 0, len(content))
	for _, row := range content {
		lines = append(lines, side+row+strings.Repeat(" ", max(innerWidth-lipgloss.Width(row), 0))+side)
	}
	return lines
}

// buildFormTopBorder draws the top border, innerWidth wide between its two
// corners. Where the title and the note do not both fit with a dash between
// them, the note is left out, and then the title is cut, so that one dash
// stays on each side of it.
func buildFormTopBorder(title, rightTitle string, innerWidth int, borderStyle, titleStyle, noteStyle lipgloss.Style) string {
	noteRoom := innerWidth - 4
	if title != "" {
		noteRoom -= lipgloss.Width(title) + 3
	}
	if lipgloss.Width(rightTitle) > noteRoom {
		rightTitle = ""
	}
	title = textutil.TruncateString(title, innerWidth-4)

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

	var dashes int
	switch {
	case title != "" && rightTitle != "":
		dashes = innerWidth - leftWidth - rightWidth - 6
	case title != "":
		dashes = innerWidth - leftWidth - 3
	default:
		dashes = innerWidth - rightWidth - 3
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

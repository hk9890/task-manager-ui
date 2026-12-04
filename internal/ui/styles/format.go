package styles

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
)

const selectionIdlePrefix = "  "

const ruleGlyph = "─"

// Rule is a thin line across width: under the menu bar, and above the query
// line of a list.
func Rule(width int) string {
	return lipgloss.NewStyle().Foreground(ShellRuleColor).Render(strings.Repeat(ruleGlyph, max(0, width)))
}

// ContentRule is the thin divider inside a pane, in the border colour: under
// the header of Detail's Content pane, between two comments, and under the
// head of the Agent pane.
func ContentRule(width int) string {
	return lipgloss.NewStyle().Foreground(BorderDefaultColor).Render(strings.Repeat(ruleGlyph, max(0, width)))
}

// InsetRule is the rule under the first line of the screen, the menu bar or a
// full screen's title. It starts one cell in, in the column that line's text
// starts in, and ends at width.
func InsetRule(width int) string {
	if width < 1 {
		return ""
	}
	return " " + Rule(width-1)
}

// ListDivider is a divider row inside a list: after the selection gutter, the
// first of forms that leaves a rule of at least one cell, in TextMutedColor, a
// space, and a Rule that ends one cell short of width. When no form leaves a
// rule, it is the gutter and the last form, cut to width, muted.
func ListDivider(width int, forms ...string) string {
	gutter, _ := SelectionPrefix(false, false)
	muted := lipgloss.NewStyle().Foreground(TextMutedColor)
	for _, form := range forms {
		if fill := width - lipgloss.Width(gutter+form) - 2; fill >= 1 {
			return muted.Render(gutter+form) + " " + Rule(fill)
		}
	}
	return muted.Render(textutil.TruncateString(gutter+forms[len(forms)-1], width))
}

// GroupHeading names a group of lines inside a pane of text: bold, in
// TextMutedColor, with no rule.
func GroupHeading(text string) string {
	return lipgloss.NewStyle().Bold(true).Foreground(TextMutedColor).Render(text)
}

// AfterGutter puts each line after the selection gutter, so text inside a pane
// starts in the column of the pane title. A line that draws nothing stays
// empty.
func AfterGutter(lines []string) []string {
	gutter, _ := SelectionPrefix(false, false)
	out := make([]string, len(lines))
	for idx, line := range lines {
		if strings.TrimSpace(textutil.StripANSI(line)) != "" {
			out[idx] = gutter + line
		}
	}
	return out
}

// SelectionPrefix returns the shared 2-character selection gutter prefix.
// The plain variant is unstyled and should be used for width math/truncation.
// The rendered variant applies app-wide selection styling when requested.
func SelectionPrefix(selected, styled bool) (plain string, rendered string) {
	if !selected {
		return selectionIdlePrefix, selectionIdlePrefix
	}

	plain = Glyphs.Cursor + " "
	if styled {
		return plain, SelectionIndicatorStyle.Render(Glyphs.Cursor) + " "
	}

	return plain, plain
}

// sgrReset is what Lip Gloss ends every styled run with.
const sgrReset = ansi.ResetStyle

// RowHighlight lays the selection's or the hover's background under a rendered
// row and pads it to width, so the band spans the row instead of ending at its
// last character. Two rows can be lit at once — the one the keys act on and
// the one the pointer is over — so the hover is a step quieter, and the
// selection wins on a row that is both.
//
// The row arrives as separately styled runs, each ending in a reset that would
// cut the band. The background is put back after every reset rather than
// threaded through each run's style, so a renderer stays unaware of it.
func RowHighlight(row string, width int, selected, hovered bool) string {
	color := RowHoverBgColor
	switch {
	case selected:
		color = RowSelectedBgColor
	case !hovered:
		return row
	}

	// A role with no colour, the hover on 16 colours, writes no sequence.
	on, _, _ := strings.Cut(lipgloss.NewStyle().Background(color).Render("x"), "x")
	if on == "" {
		return row
	}
	if gap := width - lipgloss.Width(row); gap > 0 {
		row += strings.Repeat(" ", gap)
	}
	return on + strings.ReplaceAll(row, sgrReset, sgrReset+on) + sgrReset
}

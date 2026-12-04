// Package issuerow renders one issue as a compact row. It is the shared row
// primitive behind the board columns and the search results, so both surfaces
// read identically.
package issuerow

import (
	"image/color"
	"slices"
	"strings"
	"unicode"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/renderhelpers"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

const (
	// Height is the number of lines RenderCompact and RenderCompactSkeleton
	// draw for one issue: the type and the title, then the priority, the
	// status and the ID under the title. A list that scrolls, counts or
	// hit-tests issue rows reads it instead of assuming a line.
	Height = 2

	minNarrowTitleWidth = 4
	minCompactIDWidth   = 7
	maxCompactIDWidth   = 12

	// SkeletonGlyph is the canonical placeholder character for the loading-bar
	// segments (id + title) of a skeleton row. It is U+2591 LIGHT SHADE — light
	// enough to read as a placeholder rather than uniform noise.
	// Test assertions reference this constant so no caller hard-codes the literal rune.
	SkeletonGlyph = "░"

	// skeletonIDWidth is the bar a skeleton row draws where the ID goes.
	skeletonIDWidth = 8
)

// skeletonTitleFractions is the normative table of title fill widths for
// RenderCompactSkeleton. Six values hand-picked so successive rows show visibly
// different bar lengths and the column does not read as a uniform block.
// Indexed by ((Seed % 6) + 6) % 6 to handle negative seeds safely.
var skeletonTitleFractions = [6]float64{0.70, 0.45, 0.85, 0.55, 0.80, 0.65}

// SkeletonOpts configures skeleton row rendering.
type SkeletonOpts struct {
	Width  int
	Seed   int  // selects title fill width from the normative table
	Phase  int  // styles.SkeletonShades index; modulo applied internally
	Styled bool // when true, apply lipgloss muted foreground colour
	// ImpliedStatus leaves the status slot out, as RenderCompact does in a
	// list whose every row has one status.
	ImpliedStatus bool
}

// skeletonSegment renders one fixed-width segment by repeating glyph.
// When styled is true it applies the given foreground color via lipgloss.
func skeletonSegment(glyph string, width int, styled bool, shade color.Color) string {
	block := strings.Repeat(glyph, width)
	if styled {
		return lipgloss.NewStyle().Foreground(shade).Render(block)
	}
	return block
}

// skeletonColor returns the shade for the given phase index.
// N = len(styles.SkeletonShades); safe-modulo handles any integer phase.
func skeletonColor(phase int) color.Color {
	n := len(styles.SkeletonShades)
	idx := ((phase % n) + n) % n
	return styles.SkeletonShades[idx]
}

// RenderCompactSkeleton renders a placeholder shaped like RenderCompact: Height
// lines, each opts.Width cells wide. Every slot is a SkeletonGlyph ("░") bar at
// the width of what it stands for; the title bar's width varies by Seed, so a
// column of rows does not read as a uniform block.
func RenderCompactSkeleton(opts SkeletonOpts) []string {
	width := opts.Width
	if width <= 0 {
		return make([]string, Height)
	}

	color := skeletonColor(opts.Phase)
	bar := func(n int) string {
		return skeletonSegment(SkeletonGlyph, n, opts.Styled, color)
	}

	// Both lines: the gutter, then the type slot and a space; the title starts
	// after them and the second line is indented to it.
	const indent = 4
	titleWidth := width - indent
	if titleWidth < 1 {
		return []string{bar(width), bar(width)}
	}

	idx := ((opts.Seed % 6) + 6) % 6
	fillWidth := max(1, int(float64(titleWidth)*skeletonTitleFractions[idx]))
	first := "  " + bar(1) + " " + bar(fillWidth) + strings.Repeat(" ", titleWidth-fillWidth)

	// The priority, then the status unless it is implied, one space after each.
	slots := []int{2, 3}
	if opts.ImpliedStatus {
		slots = slots[:1]
	}
	second := strings.Repeat(" ", indent)
	metaWidth := 0
	for _, slot := range slots {
		second += bar(slot) + " "
		metaWidth += slot + 1
	}
	idWidth := min(skeletonIDWidth, titleWidth-metaWidth)
	if idWidth < 1 {
		return []string{first, strings.Repeat(" ", indent) + bar(titleWidth)}
	}
	second += bar(idWidth) + strings.Repeat(" ", titleWidth-metaWidth-idWidth)

	return []string{first, second}
}

// RenderConfig configures compact issue row rendering.
type RenderConfig struct {
	// Issue uses domain.IssueSummary directly because compact rows need only
	// canonical summary fields (id/title/type/status/priority). This keeps board
	// and search on one data shape and removes adapter-only row structs.
	Issue    domain.IssueSummary
	Selected bool
	// Hovered marks the row under the pointer.
	Hovered bool
	Width   int
	Styled  bool
	// Match is the words of the query that chose this row. A styled row draws
	// every occurrence of one in its title and its ID as matched text.
	Match []string
	// Agent is the status of the live agent that works on the issue, "" for
	// none. A row with one draws the agent mark after the status.
	Agent agent.Status
	// ImpliedStatus is the status the list itself says, such as in_progress
	// for the In Progress column: a row with that status leaves its status
	// token out. "" draws every status.
	ImpliedStatus string
}

// ReferenceRenderConfig configures compact related-issue row rendering.
type ReferenceRenderConfig struct {
	Issue    domain.IssueReference
	Selected bool
	// Hovered marks the row under the pointer.
	Hovered bool
	Width   int
	Styled  bool
}

// RenderCompact renders one issue as Height lines: the type and the title,
// then the priority, the status unless the list implies it, the agent mark when
// there is an agent, and the ID under the title. A styled row that is selected
// or under the pointer carries its band across the whole width of both lines,
// and the selection bar runs down both. A closed row recedes: its title and
// its priority are drawn quieter, except while it is selected.
func RenderCompact(config RenderConfig) []string {
	prefixPlain, prefixStyled := styles.SelectionPrefix(config.Selected, config.Styled)
	textWidth := config.Width - lipgloss.Width(prefixPlain)

	title := strings.TrimSpace(displaytext.OneLine(config.Issue.Title))
	if title == "" {
		title = "(untitled)"
	}

	status := renderhelpers.NormalizeToken(config.Issue.Status)
	showStatus := config.ImpliedStatus == "" || status != renderhelpers.NormalizeToken(config.ImpliedStatus)

	typePlain := renderhelpers.CompactIssueType(config.Issue.Type)
	indent := strings.Repeat(" ", lipgloss.Width(typePlain)+1)
	metaWidth := textWidth - lipgloss.Width(indent)
	meta := []string{renderhelpers.CompactPriority(config.Issue.Priority)}
	if showStatus {
		meta = append(meta, renderhelpers.CompactIssueState(config.Issue.Status))
	}
	if config.Agent != "" {
		meta = append(meta, styles.Glyphs.Agent)
	}
	idWidth := metaWidth - lipgloss.Width(strings.Join(meta, " ")) - 1

	first := textutil.TruncateString(typePlain+" "+title, textWidth)
	second := textutil.TruncateString(indent+strings.Join(meta, " "), textWidth)
	if idWidth >= 1 {
		second = indent + strings.Join(append(meta, renderhelpers.CompactIssueID(config.Issue.ID, idWidth)), " ")
	}

	if config.Styled && textWidth > lipgloss.Width(indent) {
		recede := status == domain.StatusClosed && !config.Selected
		titleStyle := lipgloss.NewStyle()
		if recede {
			titleStyle = titleStyle.Foreground(styles.TextSecondaryColor)
		}
		first = renderhelpers.CompactIssueTypeStyled(config.Issue.Type) + " " +
			MarkMatches(textutil.TruncateString(title, metaWidth), config.Match, titleStyle)
		if idWidth >= 1 {
			metaStyled := []string{priorityStyle(config.Issue.Priority, config.Selected, recede).
				Render(renderhelpers.CompactPriority(config.Issue.Priority))}
			if showStatus {
				metaStyled = append(metaStyled, renderhelpers.CompactIssueStateStyled(config.Issue.Status))
			}
			if config.Agent != "" {
				metaStyled = append(metaStyled, styles.AgentStatusStyle(config.Agent).Render(styles.Glyphs.Agent))
			}
			second = indent + strings.Join(append(metaStyled,
				MarkMatches(renderhelpers.CompactIssueID(config.Issue.ID, idWidth), config.Match, styles.IssueIDMutedStyle)), " ")
		}
	}

	lines := []string{first, second}
	for i, content := range lines {
		lines[i] = prefixStyled + content
		if config.Styled {
			lines[i] = styles.RowHighlight(lines[i], config.Width, config.Selected, config.Hovered)
		}
	}
	return lines
}

// priorityStyle is the style of the priority token of a row. A receding row
// mutes every priority. On the selection band a priority that asks for no
// action takes the secondary text colour: its own grey is too faint there.
func priorityStyle(priority int, selected, recede bool) lipgloss.Style {
	switch {
	case recede:
		return lipgloss.NewStyle().Foreground(styles.TextMutedColor)
	case selected && priority >= 2:
		return lipgloss.NewStyle().Foreground(styles.TextSecondaryColor)
	}
	return styles.IssuePriorityStyle(priority)
}

// MarkMatches draws text in base, and every occurrence of a word in it as
// matched text, whatever the case. text is plain and already cut to its width:
// styling a run adds no cell, so the caller's width math holds. A word the cut
// went through is not marked.
func MarkMatches(text string, words []string, base lipgloss.Style) string {
	runes := []rune(text)
	folded := foldRunes(runes)
	matched := make([]bool, len(runes))
	for _, word := range words {
		needle := foldRunes([]rune(word))
		for start := 0; len(needle) > 0 && start+len(needle) <= len(folded); start++ {
			if slices.Equal(folded[start:start+len(needle)], needle) {
				for i := range needle {
					matched[start+i] = true
				}
			}
		}
	}

	var out strings.Builder
	for start := 0; start < len(runes); {
		end := start
		for end < len(runes) && matched[end] == matched[start] {
			end++
		}
		style := base
		if matched[start] {
			style = styles.MatchTextStyle
		}
		out.WriteString(style.Render(string(runes[start:end])))
		start = end
	}
	return out.String()
}

// foldRunes lower-cases rune by rune, so an index into the result is an index
// into runes. strings.ToLower can change the length of the text.
func foldRunes(runes []rune) []rune {
	folded := make([]rune, len(runes))
	for i, r := range runes {
		folded[i] = unicode.ToLower(r)
	}
	return folded
}

// RenderReferenceCompact renders a one-line compact row for related issues,
// with the same band as RenderCompact. The detail panes that list relations
// are a few rows tall, so a relation keeps to one line.
func RenderReferenceCompact(config ReferenceRenderConfig) string {
	row := renderReferenceCompact(config)
	if !config.Styled {
		return row
	}
	return styles.RowHighlight(row, config.Width, config.Selected, config.Hovered)
}

func renderReferenceCompact(config ReferenceRenderConfig) string {
	prefixPlain, prefixStyled := styles.SelectionPrefix(config.Selected, config.Styled)

	title := strings.TrimSpace(displaytext.OneLine(config.Issue.Title))
	if title == "" {
		title = "(untitled)"
	}

	idWidth := CompactIDWidth(config.Width)
	metaPlain := strings.Join([]string{
		renderhelpers.CompactIssueType(config.Issue.Type),
		renderhelpers.CompactPriority(config.Issue.Priority),
		renderhelpers.CompactIssueStateNarrow(config.Issue.Status),
		renderhelpers.CompactIssueID(config.Issue.ID, idWidth),
	}, " ")
	metaStyled := metaPlain
	titleStyle := lipgloss.NewStyle()
	if config.Styled {
		recede := renderhelpers.NormalizeToken(config.Issue.Status) == domain.StatusClosed && !config.Selected
		if recede {
			titleStyle = titleStyle.Foreground(styles.TextSecondaryColor)
		}
		metaStyled = strings.Join([]string{
			renderhelpers.CompactIssueTypeStyled(config.Issue.Type),
			priorityStyle(config.Issue.Priority, config.Selected, recede).Render(renderhelpers.CompactPriority(config.Issue.Priority)),
			renderhelpers.CompactIssueStateNarrowStyled(config.Issue.Status),
			styles.IssueIDMutedStyle.Render(renderhelpers.CompactIssueID(config.Issue.ID, idWidth)),
		}, " ")
	}

	titlePrefix := prefixPlain + metaPlain + " "
	titleWidth := config.Width - lipgloss.Width(titlePrefix)
	if titleWidth < minNarrowTitleWidth {
		return textutil.TruncateString(prefixPlain+metaPlain, config.Width)
	}

	return prefixStyled + metaStyled + " " + titleStyle.Render(textutil.TruncateString(title, titleWidth))
}

// CompactIDWidth returns the shared max width for compact issue IDs on a
// one-line row.
func CompactIDWidth(width int) int {
	return min(maxCompactIDWidth, max(minCompactIDWidth, width/5))
}

package detail

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/ui/scroll"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// previewTitle is the title in the top border of the Preview pane.
const previewTitle = "Preview"

// PreviewState is the state RenderPreview draws from: the text of one issue,
// read only. It has no button and no comment; Detail has those.
type PreviewState struct {
	// Detail is the issue to show. While Skeleton is set only its Summary is
	// read, so the header shows the row the operator selected; with no ID the
	// pane is skeleton rows alone.
	Detail       domain.IssueDetail
	Width        int
	Height       int
	ScrollOffset int
	// Skeleton draws placeholder rows in place of the body while it is read.
	Skeleton      bool
	SkeletonPhase int
	// Error is why the issue could not be read. It stands in place of the body.
	Error string
	// Empty says no issue is selected. The pane then says so and nothing else.
	Empty bool
}

// RenderPreview draws the Preview pane: the type, priority, status and ID of
// the issue, its title, a rule, and its description and notes as markdown.
// The body below the pane is reached with ScrollOffset while the header stays,
// and the bottom border counts the lines outside the window, as the Content
// pane does.
func RenderPreview(state PreviewState) string {
	innerWidth, innerHeight := state.Width-2, max(1, state.Height-2)
	lines, header := previewLines(state, innerWidth, innerHeight)
	body, earlier, more := scroll.Slice(lines[header:], state.ScrollOffset, innerHeight-header)
	return styles.FormSection(styles.FormSectionConfig{
		Width:       state.Width,
		Height:      state.Height,
		TopLeft:     previewTitle,
		BottomRight: styles.ExtentNote(earlier, more, noteRoom(state.Width)),
		Content:     append(lines[:header:header], body...),
	})
}

// PreviewMaxOffset is the largest ScrollOffset that leaves no blank row at the
// bottom of the pane.
func PreviewMaxOffset(state PreviewState) int {
	innerHeight := max(1, state.Height-2)
	lines, _ := previewLines(state, state.Width-2, innerHeight)
	return max(0, len(lines)-innerHeight)
}

// PreviewPageRows is the lines a page key scrolls the pane: the rows of the
// body less one, so a page keeps one line of the last one.
func PreviewPageRows(state PreviewState) int {
	innerHeight := max(1, state.Height-2)
	_, header := previewLines(state, state.Width-2, innerHeight)
	return max(1, innerHeight-header-1)
}

// previewLines is the lines of the pane, and how many of them at the top stay
// on screen while the rest scrolls: the meta row, the title and the rule, or
// none when the pane does not draw them or is too short.
func previewLines(state PreviewState, width, height int) (lines []string, header int) {
	gutter, _ := styles.SelectionPrefix(false, false)
	text := width - lipgloss.Width(gutter)
	if state.Empty {
		return []string{gutter + lipgloss.NewStyle().Foreground(styles.TextMutedColor).Render(textutil.TruncateString("Nothing selected", text))}, 0
	}

	summary := state.Detail.Summary
	if state.Skeleton && summary.ID == "" {
		return styles.AfterGutter(renderProseContentSkeleton(text, height, state.SkeletonPhase)), 0
	}
	lines = []string{
		gutter + contentHeaderMetaRow(summary, text),
		gutter + contentTitle(summary, text),
		contentHeaderRule(width),
	}

	switch {
	case strings.TrimSpace(state.Error) != "":
		lines = append(lines, errorLines(gutter, "load failed: "+displaytext.OneLine(state.Error), text)...)
	case state.Skeleton:
		lines = append(lines, styles.AfterGutter(renderProseContentSkeleton(text, max(1, height-len(lines)), state.SkeletonPhase))...)
	default:
		lines = append(lines, styles.AfterGutter(renderMarkdownMultiline(state.Detail.Description, "(no description)", text))...)
		if strings.TrimSpace(state.Detail.Notes) != "" {
			lines = append(lines, "", gutter+styles.GroupHeading("Notes"))
			lines = append(lines, styles.AfterGutter(renderMarkdownMultiline(state.Detail.Notes, "(no notes)", text))...)
		}
	}
	return lines, pinnedRows(height)
}

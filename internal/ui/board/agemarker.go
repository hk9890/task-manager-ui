package board

import (
	"strconv"
	"time"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/issuerow"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// rowLayout is where each issue of a column lands among the lines the
// renderer draws for it, dividers included and the pinned error row excluded.
// issueStart[i] is the first line of issue i once any divider drawn directly
// above it is included; issueRow[i] is the first of the issuerow.Height lines
// of the issue itself.
type rowLayout struct {
	markers    []core.AgeMarker
	issueStart []int
	issueRow   []int
}

func layoutRows(col Column, now time.Time) rowLayout {
	layout := rowLayout{
		issueStart: make([]int, len(col.Rows)),
		issueRow:   make([]int, len(col.Rows)),
	}
	if col.AgeMarkers {
		layout.markers = core.AgeMarkers(col.Rows, now)
	}
	line := 0
	pending := layout.markers
	for idx := range col.Rows {
		layout.issueStart[idx] = line
		for len(pending) > 0 && pending[0].Before == idx {
			line++
			pending = pending[1:]
		}
		layout.issueRow[idx] = line
		line += issuerow.Height
	}
	return layout
}

// lines is the number of lines the layout spans.
func (l rowLayout) lines() int {
	if len(l.issueRow) == 0 {
		return 0
	}
	return l.issueRow[len(l.issueRow)-1] + issuerow.Height
}

// window is the line range [start, end) Render draws for col from its scroll
// offset, given content rows for the issue area of total lines (the layout
// plus any trailing affordance such as the load-more skeleton). The window
// opens at the offset issue's first line, divider included, and slides down
// only as far as it must to keep every line of the selected issue drawn — which is
// how a divider that appeared since the offset was computed, or a section too
// short for the stacked dividers and an issue, still shows the selection bar.
func (l rowLayout) window(col Column, content, total int) (start, end int) {
	if content < 1 {
		content = 1
	}
	offset := textutil.Clamp(col.ScrollOffset, 0, len(col.Rows))
	start = l.lines()
	if offset < len(col.Rows) {
		start = l.issueStart[offset]
	}
	if sel := col.SelectedRow; sel >= 0 && sel < len(col.Rows) && l.issueRow[sel]+issuerow.Height > start+content {
		// A section shorter than one issue opens on the issue's first line: the
		// title says which issue it is, the line under it does not.
		start = min(l.issueRow[sel], l.issueRow[sel]+issuerow.Height-content)
	}
	end = min(start+content, total)
	return start, end
}

// EnsureVisible returns the scroll offset that keeps col.SelectedRow on a
// drawn line when the section holds capacity content rows. scroll.EnsureVisible
// counts issues; this counts the lines the renderer draws — the pinned error
// row and the age dividers between the offset and the selection — and slides
// the window as little as possible. Both mode models take their offset from
// here so the reservation and the drawing agree.
func EnsureVisible(col Column, capacity int, now time.Time) int {
	if len(col.Rows) == 0 {
		return 0
	}
	sel := textutil.Clamp(col.SelectedRow, 0, len(col.Rows)-1)
	offset := textutil.Clamp(col.ScrollOffset, 0, len(col.Rows)-1)
	if sel < offset {
		return sel
	}
	content := capacity - errorRows(col)
	if content < 1 {
		content = 1
	}
	layout := layoutRows(col, now)
	for offset < sel && layout.issueRow[sel]+issuerow.Height-layout.issueStart[offset] > content {
		offset++
	}
	return offset
}

// MaxOffset returns the largest scroll offset that leaves no blank line under
// the last issue of col when the section holds capacity content rows: the
// first issue from which every remaining line fits. A mode model pulls a
// stored offset back to it after the rows or the height changed, and counts
// lines the way EnsureVisible does.
func MaxOffset(col Column, capacity int, now time.Time) int {
	if len(col.Rows) == 0 {
		return 0
	}
	content := max(capacity-errorRows(col), 1)
	layout := layoutRows(col, now)
	offset := len(col.Rows) - 1
	for offset > 0 && layout.lines()-layout.issueStart[offset-1] <= content {
		offset--
	}
	return offset
}

// renderAgeMarker draws one divider row at width: after the selection gutter,
// the label and the count, then a rule to one cell short of the edge. The
// label falls back to its short form when the long one does not fit, and the
// count is dropped after that.
func renderAgeMarker(marker core.AgeMarker, width int, styled bool) string {
	count := strconv.Itoa(marker.Count)
	divider := styles.ListDivider(width,
		marker.Threshold.Label+" · "+count,
		marker.Threshold.Short+" · "+count,
		marker.Threshold.Short,
	)
	if !styled {
		return textutil.StripANSI(divider)
	}
	return divider
}

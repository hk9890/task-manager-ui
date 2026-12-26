package board

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/issuerow"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

const (
	defaultBoardWidth   = 100
	defaultBoardHeight  = 20
	columnGap           = styles.SplitGap
	minReadableColumn   = 32
	minReadableWideCol  = 40
	wideLayoutThreshold = 150
)

// Column is one board section column.
type Column struct {
	Title       string
	Rows        []domain.IssueSummary
	SelectedRow int
	// ScrollOffset is the index of the issue the visible window opens on. It
	// is an issue index, not a line: the renderer maps it through the column's
	// row layout, so a divider drawn directly above that issue opens the
	// window with it. Take it from EnsureVisible.
	ScrollOffset int
	// Error is a non-empty string when a repository call for this column failed.
	// The renderer shows an inline error row at the top of the column content.
	Error string
	// Loading is true while the column's data is being fetched. When Loading
	// is true and Rows is empty, the renderer shows skeleton placeholder rows.
	// When Loading is true and Rows is non-empty, stale rows are shown as-is
	// (the global header spinner signals the in-flight state).
	Loading bool
	// Total is the number of issues in this column as reported by the
	// repository; the header reads it. TotalIsExact is false when Rows holds
	// fewer of them than Total: the bottom border then counts the rest as
	// more on a board column, and the store search, which loads no second
	// page, reads "N of M" in the header.
	Total        int
	TotalIsExact bool
	// Loaded is the number of rows in memory that the query chose Rows from.
	// The header reads it only while State.Query filters them.
	Loaded int
	// AgeMarkers draws a divider row before the first issue whose last change
	// is older than each age threshold (see agemarker.go). Only meaningful for
	// a column ordered by UpdatedAt descending; the Done column, ordered by
	// close date, leaves it false.
	AgeMarkers bool
	// Agents maps the ID of an issue that a live agent works on to that
	// agent's status. The row of such an issue draws the agent mark.
	Agents map[string]agent.Status
	// Status is the status the column itself says, such as in_progress for
	// In Progress: a row with that status leaves its status token out, and
	// only a row with another status shows one. "" shows every status.
	Status string
	// Empty is what the column says when it has no row and no error; "" says
	// No issues, or No matches when a query emptied it.
	Empty string
}

// State is the full board renderer input.
type State struct {
	// Query is the filter text the query line above the columns shows, and
	// Placeholder what that line says while Query is empty. The rows in
	// Columns are already the ones Query chose; the renderer marks its words in
	// them and counts them in the headers.
	Query       string
	Placeholder string
	// Search says the rows are the store's answer to Query, not a choice among
	// loaded rows: the headers then count as they do without a query.
	Search        bool
	Columns       []Column
	FocusedColumn int
	// ColumnStart is the first column drawn when the width holds fewer than
	// all of them; see ColumnStart. Render clamps it to the columns there are.
	ColumnStart   int
	Width         int
	Height        int
	SkeletonPhase int // color-cycle index for skeleton row pulse; see loading.SkeletonPhase
	// Now is the instant the age markers measure against.
	Now time.Time
	// Hover is the cell under the pointer, as HitTest reported it; nil when the
	// pointer is elsewhere. Its row draws the hover band.
	Hover *Hit
	// Aside is a pane drawn to the right of the columns, under the list head,
	// AsideWidth cells wide and as tall as a column. The columns share what it
	// leaves. HitTest reports no column on it.
	Aside      string
	AsideWidth int
}

// Render renders a multi-column board dashboard using section borders.
func Render(state State) string {
	if len(state.Columns) == 0 {
		return "No board sections configured."
	}

	f := layoutFrame(state)
	start := f.start
	visible := state.Columns[start:f.end]
	columnWidths, columnHeight := f.widths, f.columnHeight
	renderedCols := make([]string, 0, len(visible))
	for idx, col := range visible {
		if columnWidths[idx] < styles.MinFormSectionWidth {
			// Too narrow for a frame: what FormSection says, cut to the width,
			// on a block as tall as a column, so the frame keeps its height.
			lines := make([]string, columnHeight)
			lines[0] = textutil.TruncateString("too narrow", columnWidths[idx])
			renderedCols = append(renderedCols, strings.Join(lines, "\n"))
			continue
		}
		view := f.viewColumn(state, idx)

		// The header counts the column: its total, or, while a filter is up,
		// the rows the filter chose of the rows it chose from. What the window
		// does not show is on the bottom border.
		topRight := fmt.Sprintf("%d", col.Total)
		switch {
		case col.Loading && len(col.Rows) == 0:
			topRight = issuerow.SkeletonGlyph
		case state.Query != "" && !state.Search:
			topRight = fmt.Sprintf("%d of %d", len(col.Rows), col.Loaded)
		case state.Search && !col.TotalIsExact:
			// The search returns one page and never loads another: the
			// header says the store holds more than the list does.
			topRight = fmt.Sprintf("%d of %d", len(col.Rows), col.Total)
		}

		above, below := view.extent(state, col)
		note := styles.ExtentNote(above, below, view.noteRoom)

		renderedCols = append(renderedCols, styles.FormSection(styles.FormSectionConfig{
			Width:              columnWidths[idx],
			Height:             columnHeight,
			TopLeft:            col.Title,
			TopRight:           topRight,
			BottomRight:        note,
			Content:            view.rows,
			Focused:            (start + idx) == state.FocusedColumn,
			FocusedBorderColor: styles.BorderHighlightFocusColor,
		}))
	}

	if state.AsideWidth > 0 {
		renderedCols = append(renderedCols, state.Aside)
	}
	columns := lipgloss.JoinHorizontal(lipgloss.Top, joinWithGap(renderedCols, strings.Repeat(" ", columnGap))...)
	return renderHead(state, f) + "\n" + columns
}

// renderHead is the lines above the columns: a rule that parts the list from
// the tab line, then the query line, and, when the width does not hold every
// column, the hidden ones at the right end of that line.
func renderHead(state State, f frame) string {
	width := state.Width
	if width <= 0 {
		width = defaultBoardWidth
	}
	indent := strings.Repeat(" ", min(queryIndent, width))
	room := width - queryIndent
	marker := hiddenColumns(state.Columns, f.start, f.end, room)
	line := RenderQueryLine(state.Query, state.Placeholder, room-lipgloss.Width(marker))
	if marker != "" {
		gap := room - lipgloss.Width(line) - lipgloss.Width(marker)
		line += strings.Repeat(" ", max(0, gap)) + lipgloss.NewStyle().Foreground(styles.TextMutedColor).Render(marker)
	}
	return styles.Rule(width) + "\n" + indent + line
}

// minQueryRoom is the room the query line keeps before the marker of the
// hidden columns gives up words.
const minQueryRoom = 16

// hiddenColumns is the marker of the columns the window does not draw: the
// ones on the left behind StepPrev, the ones on the right before StepNext. It
// names them while the query line keeps minQueryRoom cells, then counts them,
// then is the glyphs alone, and is empty where even those do not fit or every
// column is drawn. The marker carries its own leading gap.
func hiddenColumns(columns []Column, start, end, room int) string {
	if start == 0 && end == len(columns) {
		return ""
	}
	names := func(cols []Column) string {
		titles := make([]string, len(cols))
		for i, col := range cols {
			titles[i] = col.Title
		}
		return strings.Join(titles, " · ")
	}
	left, right := columns[:start], columns[end:]
	forms := []func([]Column, bool) string{
		func(cols []Column, prev bool) string {
			if prev {
				return styles.Glyphs.StepPrev + " " + names(cols)
			}
			return names(cols) + " " + styles.Glyphs.StepNext
		},
		func(cols []Column, prev bool) string {
			if prev {
				return styles.Glyphs.StepPrev + " " + fmt.Sprint(len(cols))
			}
			return fmt.Sprint(len(cols)) + " " + styles.Glyphs.StepNext
		},
		func(_ []Column, prev bool) string {
			if prev {
				return styles.Glyphs.StepPrev
			}
			return styles.Glyphs.StepNext
		},
	}
	for _, form := range forms {
		parts := make([]string, 0, 2)
		if len(left) > 0 {
			parts = append(parts, form(left, true))
		}
		if len(right) > 0 {
			parts = append(parts, form(right, false))
		}
		marker := "  " + strings.Join(parts, "   ")
		if room-lipgloss.Width(marker) >= minQueryRoom {
			return marker
		}
	}
	return ""
}

const (
	// headLines is the number of lines Render draws above the columns: the
	// rule and the query line.
	headLines = 2
	// queryIndent puts the prompt over the column titles and the type
	// letters of the rows: the left edge of the text under it.
	queryIndent = 3
)

// ColumnHeight is the height of a column, borders included, in a frame of
// height lines. The Aside pane is drawn at this height too.
func ColumnHeight(height int) int {
	if height <= 0 {
		height = defaultBoardHeight
	}
	return max(3, height-headLines)
}

// ContentRows is the number of content lines a column holds in a frame of
// height lines: what the head and the column's two borders leave.
func ContentRows(height int) int {
	return max(height-headLines-2, 1)
}

// frame is the geometry of one board frame: which columns are drawn and how
// wide each is. Render draws from it and HitTest
// reads a cell back through it, so the two cannot place a column differently.
type frame struct {
	start, end   int
	widths       []int
	columnHeight int
	// innerHeight is the number of content rows that fit inside the section
	// borders. FormSection reserves 2 lines for top and bottom borders.
	innerHeight int
}

func layoutFrame(state State) frame {
	width := state.Width
	if width <= 0 {
		width = defaultBoardWidth
	}
	height := state.Height
	if height <= 0 {
		height = defaultBoardHeight
	}

	if state.AsideWidth > 0 {
		width = max(width-state.AsideWidth-columnGap, 1)
	}

	var f frame
	f.start, f.end = visibleColumnRange(width, len(state.Columns), state.ColumnStart)
	count := f.end - f.start

	f.widths = distributeWidths(width-(columnGap*(count-1)), count)
	f.columnHeight = ColumnHeight(height)
	f.innerHeight = max(1, f.columnHeight-2)
	return f
}

// columnView is what one column draws inside its borders: the lines, and how
// many of its issues are among them.
type columnView struct {
	rows          []string
	visibleIssues int
	// first and last are the first and the last issue drawn in full, -1
	// when the column draws its rows outside the scroll window. A window too
	// short for a whole issue draws the first line of one: both are that one.
	first, last int
	// noteRoom is the cells the bottom border holds for a note.
	noteRoom int
}

// windowed reports whether col draws its rows through the scroll window: every
// column with rows does, a refresh and a load-more included. The skeleton of a
// cold start manages its own row count.
func windowed(col Column) bool {
	return len(col.Rows) > 0
}

// viewColumn builds the idx-th visible column of state.
func (f frame) viewColumn(state State, idx int) columnView {
	col := state.Columns[f.start+idx]
	innerWidth := max(1, f.widths[idx]-2)
	hover := -1
	if state.Hover != nil && state.Hover.Column == f.start+idx {
		hover = state.Hover.Row
	}

	rendered := renderColumnRows(col, f.errorLines(col), innerWidth, state.SkeletonPhase, f.start+idx, state.Now, hover, state.Query, state.Search)
	view := columnView{rows: rendered.rows, visibleIssues: len(col.Rows), first: -1, last: -1, noteRoom: innerWidth - 4}
	if !windowed(col) {
		return view
	}

	// The pinned error lines count against innerHeight; rowLayout.window says
	// which lines of the issue area are drawn.
	issueRows := rendered.rows[rendered.prefix:]
	startRow, endRow := rendered.layout.window(col, f.innerHeight-rendered.prefix, len(issueRows))
	view.rows = make([]string, 0, rendered.prefix+endRow-startRow)
	view.rows = append(view.rows, rendered.rows[:rendered.prefix]...)
	view.rows = append(view.rows, issueRows[startRow:endRow]...)

	// An issue counts as visible only with every one of its lines drawn.
	view.visibleIssues = 0
	for idx, row := range rendered.layout.issueRow {
		if row >= startRow && row+issuerow.Height <= endRow {
			view.visibleIssues++
			if view.first < 0 {
				view.first = idx
			}
			view.last = idx
		}
	}
	if view.first < 0 {
		for idx, row := range rendered.layout.issueRow {
			if row >= startRow && row < endRow {
				view.first, view.last = idx, idx
				break
			}
		}
	}
	return view
}

// extent is how many issues of col lie above and below the drawn ones. Below
// counts the issues a load-more can still fetch, on a board column whose
// total is not loaded yet; a filter sees the loaded rows only, and the search
// loads no second page. A column that draws no window, or loads a page, has
// no extent; a refresh keeps it.
func (v columnView) extent(state State, col Column) (above, below int) {
	if v.first < 0 || (col.Loading && col.ScrollOffset > 0) {
		return 0, 0
	}
	remaining := col.Total
	if col.TotalIsExact || state.Search || state.Query != "" {
		remaining = len(col.Rows)
	}
	return v.first, max(0, remaining-v.last-1)
}

// issueAt is the index of the issue col draws on content line line, or -1 when
// that line holds a divider, the error, or nothing. It reads the layout
// viewColumn windows its rows with and renders none of them: the pointer asks
// on every cell it crosses.
func (f frame) issueAt(col Column, now time.Time, line int) int {
	prefix := len(f.errorLines(col))
	if line < prefix || len(col.Rows) == 0 {
		return -1
	}

	layout := layoutRows(col, now)
	target := line - prefix
	if windowed(col) {
		start, _ := layout.window(col, f.innerHeight-prefix, layout.lines())
		target += start
	}
	for idx, row := range layout.issueRow {
		if target >= row && target < row+issuerow.Height {
			return idx
		}
	}
	return -1
}

// Hit is the board cell under a point: the column, and the issue drawn there.
// Row is -1 where the column draws no issue — its border, a divider, the error
// row, the space below the last row, or a column too narrow for a frame.
type Hit struct {
	Column int
	Row    int
}

// HitTest reports what Render(state) draws at cell (x, y), with (0, 0) the
// first cell of the frame. ok is false outside every column.
func HitTest(state State, x, y int) (hit Hit, ok bool) {
	if len(state.Columns) == 0 {
		return Hit{}, false
	}
	f := layoutFrame(state)
	line := y - headLines
	if x < 0 || line < 0 || line >= f.columnHeight {
		return Hit{}, false
	}

	left := 0
	for idx, width := range f.widths {
		if x >= left+width {
			left += width + columnGap
			continue
		}
		if x < left {
			return Hit{}, false
		}
		hit = Hit{Column: f.start + idx, Row: -1}
		content := line - 1
		if width < styles.MinFormSectionWidth || x == left || x == left+width-1 || content < 0 || content >= f.innerHeight {
			return hit, true
		}
		hit.Row = f.issueAt(state.Columns[hit.Column], state.Now, content)
		return hit, true
	}
	return Hit{}, false
}

// OverAside reports whether the cell x, y is on the Aside pane of state.
func OverAside(state State, x, y int) bool {
	if state.AsideWidth <= 0 || len(state.Columns) == 0 {
		return false
	}
	f := layoutFrame(state)
	left := (len(f.widths)) * columnGap
	for _, width := range f.widths {
		left += width
	}
	line := y - headLines
	return x >= left && x < left+state.AsideWidth && line >= 0 && line < f.columnHeight
}

// ColumnStart is where the window of drawn columns starts once the focus is on
// column focused: at start when that still draws the column, and otherwise
// moved only as far as it takes. The window stays under the pointer through a
// focus change, so a click or a wheel notch never slides another column there.
func ColumnStart(start, width, total, focused int) int {
	if total <= 0 {
		return 0
	}
	focused = textutil.Clamp(focused, 0, total-1)
	start, end := visibleColumnRange(width, total, start)
	switch {
	case focused < start:
		return focused
	case focused >= end:
		return start + focused - end + 1
	}
	return start
}

func visibleColumnRange(width, total, start int) (int, int) {
	if total <= 0 {
		return 0, 0
	}

	visible := min(maxVisibleColumns(width), total)
	start = textutil.Clamp(start, 0, total-visible)
	return start, start + visible
}

func maxVisibleColumns(width int) int {
	if width <= 0 {
		width = defaultBoardWidth
	}

	minReadable := minReadableColumn
	if width >= wideLayoutThreshold {
		minReadable = minReadableWideCol
	}

	max := (width + columnGap) / (minReadable + columnGap)
	if max < 1 {
		max = 1
	}

	return max
}

func distributeWidths(total, count int) []int {
	if count <= 0 {
		return nil
	}
	if total < count {
		total = count
	}

	base := total / count
	remainder := total % count
	widths := make([]int, count)
	for i := 0; i < count; i++ {
		widths[i] = base
		if i >= count-remainder {
			widths[i]++
		}
	}

	return widths
}

// skeletonRowCounts varies the number of skeleton rows per board column so the
// cold-start loading state does not render as a uniform grid of identical
// columns. Indexed by absolute column index; safe-modulo handles >4 columns.
var skeletonRowCounts = [...]int{3, 4, 2, 3}

// skeletonRows returns skeleton placeholder rows for a loading column. colIndex
// selects the row count from skeletonRowCounts so adjacent columns differ in
// length rather than forming an identical block.
func skeletonRows(maxWidth, phase, colIndex int, impliedStatus bool) []string {
	n := len(skeletonRowCounts)
	count := skeletonRowCounts[((colIndex%n)+n)%n]
	rows := make([]string, 0, count)
	for i := 0; i < count; i++ {
		rows = append(rows, issuerow.RenderCompactSkeleton(issuerow.SkeletonOpts{
			Width:         maxWidth,
			Seed:          i,
			Phase:         phase,
			Styled:        true,
			ImpliedStatus: impliedStatus,
		})...)
	}
	return rows
}

// columnRows is the rendered content of one column. rows holds every line in
// draw order. prefix is the number of pinned rows (the error lines) ahead
// of the issue rows, and layout is where each issue landed among rows[prefix:].
// layout is empty for the skeleton path, which draws no issues.
type columnRows struct {
	rows   []string
	prefix int
	layout rowLayout
}

// ErrorRows is the number of lines the error of col takes at the top of the
// column in Render(state). They leave that many fewer lines for its issues.
func ErrorRows(state State, col Column) int {
	if strings.TrimSpace(col.Error) == "" || len(state.Columns) == 0 {
		return 0
	}
	return len(layoutFrame(state).errorLines(col))
}

// errorLines is the error of col, wrapped at the width of the narrowest column
// drawn, so an error every column carries takes the same lines in each. It
// takes half of a column that still has rows, and a whole empty one.
func (f frame) errorLines(col Column) []string {
	if strings.TrimSpace(col.Error) == "" {
		return nil
	}
	limit := f.innerHeight
	if len(col.Rows) > 0 {
		limit = max(limit/2, 1)
	}
	gutter, _ := styles.SelectionPrefix(false, false)
	width := max(f.widths[0]-2-lipgloss.Width(gutter), 1)
	lines := textutil.WrapAtSpaces("load failed: "+displaytext.OneLine(col.Error), width)
	if len(lines) > limit {
		lines = lines[:limit]
		lines[limit-1] = textutil.MarkCut(lines[limit-1], width)
	}
	return lines
}

// noMatchesRow is what a column draws when the query left it no row, and
// noIssuesRow what it draws with none to show.
const (
	noMatchesRow = "No matches"
	noIssuesRow  = "No issues"
)

// emptyRow is what col says with no row to draw: its own Empty, or fallback.
func emptyRow(col Column, fallback string) string {
	if col.Empty != "" {
		return col.Empty
	}
	return fallback
}

// quietRow draws text as a line of a column: after the selection gutter, so
// it starts with the titles of the rows, in style, cut to width.
func quietRow(text string, width int, style lipgloss.Style) string {
	gutter, _ := styles.SelectionPrefix(false, false)
	return style.Render(textutil.TruncateString(gutter+text, width))
}

// renderColumnRows renders col under errLines, its error. hover is the index of
// the issue under the pointer, or -1, and query the filter text whose words the
// rows mark. search says the query chose the rows in the store, so an empty
// column is a miss.
func renderColumnRows(col Column, errLines []string, maxWidth, skeletonPhase, colIndex int, now time.Time, hover int, query string, search bool) columnRows {
	var out columnRows
	match := strings.Fields(query)
	muted := lipgloss.NewStyle().Foreground(styles.TextMutedColor)

	for _, line := range errLines {
		out.rows = append(out.rows, quietRow(line, maxWidth, lipgloss.NewStyle().Foreground(styles.ErrorTextColor)))
	}
	out.prefix = len(errLines)

	if col.Loading {
		if len(col.Rows) == 0 {
			if out.prefix > 0 {
				// The read is tried again behind the error.
				return out
			}
			if query != "" && !search && col.Loaded > 0 {
				// The filter left none of the loaded rows, and they reload
				// behind it: a skeleton here would pulse on every refresh.
				out.rows = append(out.rows, quietRow(emptyRow(col, noMatchesRow), maxWidth, muted))
				return out
			}
			// Cold-start: no data yet — show skeleton rows.
			out.rows = append(out.rows, skeletonRows(maxWidth, skeletonPhase, colIndex, col.Status != "")...)
			return out
		}
		if col.ScrollOffset > 0 {
			// Load-more in flight: the user has scrolled deep and a background page
			// fetch is in progress. Render rows normally (not dimmed) and append a
			// single skeleton row at the end as a load-in-flight affordance.
			out.appendIssueRows(col, maxWidth, now, hover, match)
			out.rows = append(out.rows, issuerow.RenderCompactSkeleton(issuerow.SkeletonOpts{
				Width:         maxWidth,
				Seed:          0,
				Phase:         skeletonPhase,
				Styled:        true,
				ImpliedStatus: col.Status != "",
			})...)
			return out
		}
		// Refresh: the stale rows stay as they are; the header spinner says
		// the reload is in flight.
		out.appendIssueRows(col, maxWidth, now, hover, match)
		return out
	}

	// Not loading — render normally.
	if out.prefix == 0 && len(col.Rows) == 0 {
		if query != "" && (search || col.Loaded > 0) {
			out.rows = append(out.rows, quietRow(emptyRow(col, noMatchesRow), maxWidth, muted))
			return out
		}
		out.rows = append(out.rows, quietRow(emptyRow(col, noIssuesRow), maxWidth, muted))
		return out
	}

	out.appendIssueRows(col, maxWidth, now, hover, match)
	return out
}

// appendIssueRows renders every issue of col in the order layoutRows placed
// them, drawing each age-marker divider ahead of the issue it precedes.
func (out *columnRows) appendIssueRows(col Column, maxWidth int, now time.Time, hover int, match []string) {
	out.layout = layoutRows(col, now)
	markers := out.layout.markers
	for idx, issue := range col.Rows {
		for len(markers) > 0 && markers[0].Before == idx {
			out.rows = append(out.rows, renderAgeMarker(markers[0], maxWidth, true))
			markers = markers[1:]
		}
		out.rows = append(out.rows, issuerow.RenderCompact(issuerow.RenderConfig{
			Issue:         issue,
			Selected:      idx == col.SelectedRow,
			Hovered:       idx == hover,
			Width:         maxWidth,
			Styled:        true,
			Match:         match,
			Agent:         col.Agents[issue.ID],
			ImpliedStatus: col.Status,
		})...)
	}
}

func joinWithGap(parts []string, gap string) []string {
	if len(parts) == 0 {
		return nil
	}

	out := make([]string, 0, len(parts)*2-1)
	for i, part := range parts {
		if i > 0 {
			out = append(out, gap)
		}
		out = append(out, part)
	}

	return out
}

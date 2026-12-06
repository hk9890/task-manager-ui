package board

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/dashboard"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/repository"
	uiboard "github.com/hk9890/task-manager-ui/internal/ui/board"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/issuerow"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
)

// Section titles for the fixed four-column layout.
const (
	sectionTitleNotReady   = "Not Ready"
	sectionTitleReady      = "Ready"
	sectionTitleInProgress = "In Progress"
	sectionTitleDone       = "Done"

	// queryPlaceholder is what the query line says while nothing is typed.
	queryPlaceholder = "filter issues"

	// inProgressColumnIndex and doneColumnIndex are the fixed indices of the
	// In Progress and the Done column in m.columns.
	inProgressColumnIndex = 2
	doneColumnIndex       = 3
)

// columnStatus is the status each column says by itself, by its title: Not
// Ready and Ready hold open issues, In Progress and Done their own status. A
// card leaves that token out and shows only a status that differs, such as a
// blocked one.
var columnStatus = map[string]string{
	sectionTitleNotReady:   "open",
	sectionTitleReady:      "open",
	sectionTitleInProgress: domain.StatusInProgress,
	sectionTitleDone:       domain.StatusClosed,
}

const (

	// loadMoreThreshold is the number of remaining loaded items below which
	// the model dispatches a background load-more when the cursor approaches
	// the end of the Done column.
	loadMoreThreshold = 5

	// anchorSearchPageLimit is the number of further Done pages an auto refresh
	// reads to find the selected issue again before it gives up.
	anchorSearchPageLimit = 3
)

// dashboardLoadedMsg carries the result of a Dashboard repository call.
type dashboardLoadedMsg struct {
	data repository.DashboardData
	err  error
}

// loadMoreClosedDoneMsg carries the result of a load-more Dashboard call for
// the Done column. On err != nil the handler clears doneLoadInFlight and
// surfaces the error on the Done column; on success it merges via
// dashboard.Compose with PriorClosed set to the current Done issues.
//
// reloadSeq and offset are what let the handler tell a current page from one a
// reload has superseded. reloadSeq is the Model.reloadSeq the page was
// dispatched under and offset the ClosedOffset it was requested at. Without
// them a page fetched at offset 200 merged onto a Done column a fresh Dashboard
// had just reset to rows 0-30, leaving a hole in the middle of the list. The
// offset alone does not tell: an auto refresh reads Done back to the depth it
// had, so a page from before it still starts where the column ends.
type loadMoreClosedDoneMsg struct {
	reloadSeq int
	offset    int
	data      repository.DashboardData
	err       error
}

// columnData holds the loaded data for one board column after composition.
type columnData struct {
	title string
	// issues is every loaded row; shown is the rows of it the query matches,
	// and is issues itself while the query is empty. Selection, scroll, hit
	// test, hover and View read shown. The Done paging reads issues.
	issues  []domain.IssueSummary
	shown   []domain.IssueSummary
	total   int
	exact   bool
	loading bool
	err     error
}

type refreshAnchor struct {
	focusedColumn   int
	focusedRow      int
	selectedIssueID string
}

// anchorSearch is an auto refresh still looking for the selected Done issue in
// the pages below the depth it read.
type anchorSearch struct {
	issueID string
	// fallbackRow is where the refresh left the cursor meanwhile. A cursor that
	// is no longer there was moved by the operator, and the search leaves it.
	fallbackRow int
	pagesLeft   int
}

// Model is the standalone board mode controller backed by repository calls.
type Model struct {
	ctx    context.Context
	repo   repository.Repository
	logger *slog.Logger
	keys   config.ResolvedKeyBindings
	width  int
	height int

	// now is the clock the age markers measure against. Tests replace it so a
	// golden pins which rows fall on which side of a divider.
	now func() time.Time

	// columns holds the four fixed board columns after composition.
	columns []columnData

	// inflight is true while a startReload is in progress (set at startReload entry,
	// cleared by compose when the dashboard result lands and composition runs).
	// It is distinct from IsLoading() (column loading state) to avoid Init/cold-start
	// ambiguity: initialLoadingColumns() sets column loading=true at construction, but
	// inflight is false until the first startReload call.
	inflight bool

	focusedColumn int
	// queryHome is the column the focus left because the query emptied it, or
	// -1. The focus returns there when the column has a match again, unless the
	// operator moved it meanwhile.
	queryHome int
	// columnStart is the first column drawn when the terminal is too narrow for
	// all of them. It moves only when the focus leaves the drawn columns.
	columnStart int
	selectedRow map[int]int
	// scrollOffset tracks the viewport top-row offset for each column so that
	// the selected row is always within the visible window.
	scrollOffset map[int]int

	refreshMode mode.RefreshMode

	// query is the filter over all four columns. It outlives a reload.
	query mode.Query

	// reloadSeq counts the reloads started. A load-more page carries the count
	// it was dispatched under, so a page from before a reload is never merged
	// onto the rows that reload read.
	reloadSeq int

	pointer *mode.Pointer
	clicks  mode.ClickTracker

	// --- Done column load-more state ---

	// doneLoadedCount is the number of closed issues currently in
	// Done.Issues after the last successful page (initial or load-more).
	// It is set to len(merged) after each composition that touches the Done
	// column, so it stays in sync even when the composer dedups on ID conflict.
	doneLoadedCount int

	// doneLoadInFlight is true while a loadMoreClosedCmd is outstanding.
	// It prevents parallel load-more dispatches.
	doneLoadInFlight bool

	// doneClosedTotal is the authoritative DB total from the last Dashboard
	// response. Used to decide whether there are more pages to fetch.
	doneClosedTotal int

	// anchorSearch is set while an auto refresh pages Done to find the issue
	// the cursor was on. Closes by another process push a loaded row down, so
	// the issue can be below the depth the refresh read. An auto refresh that
	// starts meanwhile looks for the same issue (captureRefreshAnchor).
	anchorSearch *anchorSearch

	// --- live agents ---

	// inProgressSessions is the comment sessions of each In Progress issue,
	// from the last dashboard that loaded. liveAgents is the status of each
	// live agent by its session, from the shell's last poll. With the link
	// labels of each card they give agentMarks: the agent mark of each card,
	// by column, worked out when one of them changes (markAgents).
	inProgressSessions map[string][]string
	liveAgents         map[string]agent.Status
	agentMarks         []map[string]agent.Status
}

// NewModel creates a board mode controller.
// ctx is stored on the model and used for repository calls; callers should
// pass the application lifecycle context so repository operations can be
// cancelled when the app exits.
// logger may be nil; a nil logger falls back to slog.Default().
func NewModel(ctx context.Context, repo repository.Repository, logger *slog.Logger, resolved ...config.ResolvedKeyBindings) *Model {
	if logger == nil {
		logger = slog.Default()
	}
	var keys config.ResolvedKeyBindings
	if len(resolved) > 0 {
		keys = resolved[0]
	} else {
		var err error
		keys, err = config.ResolveKeyBindings(config.DefaultKeyBindings())
		if err != nil {
			panic(fmt.Sprintf("invalid default board keybindings: %v", err))
		}
	}

	m := &Model{
		ctx:          ctx,
		repo:         repo,
		logger:       logger,
		keys:         keys,
		now:          time.Now,
		selectedRow:  map[int]int{},
		scrollOffset: map[int]int{},
		refreshMode:  mode.RefreshReload,
		queryHome:    -1,
	}
	m.columns = initialLoadingColumns()
	return m
}

// initialLoadingColumns returns the 4 fixed board columns in their cold-start
// loading state (loading=true, no issues, no error).
func initialLoadingColumns() []columnData {
	return []columnData{
		{title: sectionTitleNotReady, loading: true},
		{title: sectionTitleReady, loading: true},
		{title: sectionTitleInProgress, loading: true},
		{title: sectionTitleDone, loading: true},
	}
}

// Init loads board data from the repository via a single Dashboard call.
func (m *Model) Init() tea.Cmd {
	return m.startReload(mode.RefreshReload)
}

// Reload is the manual refresh: a full reset, dropped while one is in flight.
func (m *Model) Reload() tea.Cmd {
	if m.inflight {
		m.logger.Debug("manual board refresh suppressed; refresh already in flight",
			"trigger", "board-manual")
		return nil
	}
	cmd := m.startReload(mode.RefreshReload)
	m.keepFocusedColumnDrawn()
	return cmd
}

// Update processes board-specific messages and keybindings.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	defer m.keepFocusedColumnDrawn()

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)
		return nil

	case dashboardLoadedMsg:
		return m.compose(msg.data, msg.err)

	case loadMoreClosedDoneMsg:
		return m.applyLoadMoreClosed(msg)

	case mode.MouseMsg:
		return m.handleMouse(msg)

	case tea.PasteMsg:
		if !m.query.Paste(msg.Content) {
			return nil
		}
		return m.queryChanged()

	case tea.KeyPressMsg:
		if consumed, changed := m.query.HandleKey(msg); consumed {
			if !changed {
				return nil
			}
			return m.queryChanged()
		}
		switch {
		case m.keys.Match(config.BoardContext, config.BoardActionMoveLeft, msg):
			previous := m.focusedColumn
			m.queryHome = -1
			if m.focusedColumn > 0 {
				m.focusedColumn--
			}
			m.normalizeSelectionForFocusedColumn()
			if m.focusedColumn != previous {
				return m.selectionChangedCmd()
			}
			return nil
		case m.keys.Match(config.BoardContext, config.BoardActionMoveRight, msg):
			previous := m.focusedColumn
			m.queryHome = -1
			if m.focusedColumn < len(m.columns)-1 {
				m.focusedColumn++
			}
			m.normalizeSelectionForFocusedColumn()
			if m.focusedColumn != previous {
				return m.selectionChangedCmd()
			}
			return nil
		case m.keys.Match(config.BoardContext, config.BoardActionMoveUp, msg):
			return m.moveRowCmd(-1)
		case m.keys.Match(config.BoardContext, config.BoardActionMoveDown, msg):
			return m.moveRowCmd(1)
		case m.keys.Match(config.BoardContext, config.BoardActionPageUp, msg):
			return m.moveRowCmd(-m.pageRows())
		case m.keys.Match(config.BoardContext, config.BoardActionPageDown, msg):
			return m.moveRowCmd(m.pageRows())
		case m.keys.Match(config.BoardContext, config.BoardActionMoveHome, msg):
			return m.moveRowCmd(-len(m.columns[m.focusedColumn].shown))
		case m.keys.Match(config.BoardContext, config.BoardActionMoveEnd, msg):
			return m.moveRowCmd(len(m.columns[m.focusedColumn].shown))
		case m.keys.Match(config.BoardContext, config.BoardActionOpenDetail, msg):
			selection := m.currentSelection()
			if selection == nil {
				return nil
			}
			return mode.RequestOpenDetailCmd(mode.Board, selection)
		case m.keys.Match(config.BoardContext, config.BoardActionReload, msg):
			return m.Reload()
		}
	}

	return nil
}

// View renders the standalone board dashboard.
func (m *Model) View(skeletonPhase int) string {
	if len(m.columns) == 0 {
		return "No board sections available."
	}

	state := m.viewState(skeletonPhase)
	state.Hover = m.hover(state)
	return uiboard.Render(state)
}

// uiColumn is column colIdx as the renderer sees it, with selectedRow as its
// selection (-1 for none). View and the scroll helpers build the same value,
// so the offset a key press stores is computed against the rows View draws.
func (m *Model) uiColumn(colIdx, selectedRow int) uiboard.Column {
	col := m.columns[colIdx]
	errStr := ""
	if col.err != nil {
		errStr = col.err.Error()
	}
	return uiboard.Column{
		Title:        col.title,
		Rows:         col.shown,
		SelectedRow:  selectedRow,
		ScrollOffset: m.scrollOffset[colIdx],
		Total:        col.total,
		TotalIsExact: col.exact,
		Loaded:       len(col.issues),
		Loading:      col.loading,
		Error:        errStr,
		AgeMarkers:   colIdx != doneColumnIndex,
		Agents:       m.agentMarksOf(colIdx),
		Status:       columnStatus[col.title],
	}
}

// SetLiveAgents replaces the live agents of the store's project: the
// status of each, by the session it holds. A card whose issue links one of
// them draws the agent mark.
func (m *Model) SetLiveAgents(statusBySession map[string]agent.Status) {
	m.liveAgents = statusBySession
	m.markAgents()
}

// CommentLinks is the In Progress issues an agent commented on, in the
// order of the column, each with the sessions of those agents: the agents a
// card links without a link label.
func (m *Model) CommentLinks() []mode.CommentLink {
	var links []mode.CommentLink
	for _, issue := range m.columns[inProgressColumnIndex].issues {
		if sessions := m.inProgressSessions[issue.ID]; len(sessions) > 0 {
			links = append(links, mode.CommentLink{Issue: issue, Sessions: sessions})
		}
	}
	return links
}

func (m *Model) agentMarksOf(colIdx int) map[string]agent.Status {
	if colIdx >= len(m.agentMarks) {
		return nil
	}
	return m.agentMarks[colIdx]
}

// markAgents works out the agent mark of every loaded card, by column.
func (m *Model) markAgents() {
	m.agentMarks = nil
	if len(m.liveAgents) == 0 {
		return
	}
	m.agentMarks = make([]map[string]agent.Status, len(m.columns))
	for colIdx := range m.columns {
		m.agentMarks[colIdx] = m.columnAgents(colIdx)
	}
}

// columnAgents gives each card of column colIdx that links a live agent the
// status of the one that needs the operator most: the agents its link labels
// name, and in the In Progress column those that commented on it.
func (m *Model) columnAgents(colIdx int) map[string]agent.Status {
	var statuses map[string]agent.Status
	for _, issue := range m.columns[colIdx].issues {
		sessions := agent.LinkSessions(issue.Labels)
		if colIdx == inProgressColumnIndex {
			sessions = append(sessions, m.inProgressSessions[issue.ID]...)
		}
		for _, session := range sessions {
			status, live := m.liveAgents[session]
			if !live {
				continue
			}
			if current, linked := statuses[issue.ID]; linked && agent.Rank(current) <= agent.Rank(status) {
				continue
			}
			if statuses == nil {
				statuses = map[string]agent.Status{}
			}
			statuses[issue.ID] = status
		}
	}
	return statuses
}

// SetSize updates render dimensions.
//
// The scroll window is derived from the height, so a resize that shrinks the
// terminal shrinks the window under an offset that was valid for the old one:
// without the clamp the selected row and its selection bar sit below the last
// drawn row until the operator moves the selection.
func (m *Model) SetSize(width, height int) {
	m.width = width
	m.height = height
	m.clampScrollOffsets()
	m.keepFocusedColumnDrawn()
}

func (m *Model) keepFocusedColumnDrawn() {
	m.columnStart = uiboard.ColumnStart(m.columnStart, m.width, len(m.columns), m.focusedColumn)
}

// sectionItemCapacity returns the number of content lines a section holds at
// the current terminal height. An issue takes issuerow.Height of them; which
// lines are issues is uiboard.EnsureVisible's and uiboard.MaxOffset's business.
func (m *Model) sectionItemCapacity() int {
	if m.height == 0 {
		return 20 // safe default before first WindowSizeMsg
	}
	return uiboard.ContentRows(m.height)
}

// IsLoading reports whether any column is still in its loading state.
// This reflects the visual loading state of columns (true during cold-start and
// while a refresh is in flight, false once composition completes).
// For refresh-concurrency guards, use m.inflight directly — it is false at
// construction so Init()/cold-start is not ambiguous.
func (m *Model) IsLoading() bool {
	for _, col := range m.columns {
		if col.loading {
			return true
		}
	}
	return false
}

// AutoRefresh reloads board data while preserving user context when possible.
func (m *Model) AutoRefresh() tea.Cmd {
	if m.inflight {
		return nil
	}
	return m.startReload(mode.RefreshAuto)
}

// startReload marks all columns loading and dispatches a single Dashboard
// repository call. It is the single entry point for initial load, manual
// reload, and auto-refresh.
func (m *Model) startReload(rm mode.RefreshMode) tea.Cmd {
	// Defense-in-depth: guard against re-entrant calls from future callers that
	// may not check IsLoading() at the call site. The call-site guards in the
	// keyboard handler and AutoRefresh are the primary protection; this
	// guard is a second line of defense so the invariant is maintained regardless
	// of how startReload is called.
	if m.inflight {
		m.logger.Debug("startReload re-entry suppressed; refresh already in flight",
			"mode", rm)
		return nil
	}
	m.inflight = true

	// Mark all columns as loading, preserve existing issues for stale rendering.
	for i := range m.columns {
		m.columns[i].loading = true
		m.columns[i].err = nil
	}

	m.refreshMode = rm

	// An auto refresh reads Done as deep as the operator has paged it. Reading
	// one screen dropped the selected row from the column each time the store
	// changed, and the cursor moved to another issue. The reload key still
	// returns to page 1.
	closedLimit := m.sectionItemCapacity()
	if rm == mode.RefreshAuto {
		closedLimit = max(closedLimit, m.doneLoadedCount)
	}

	// Reset load-more state before any new full reload so the next compose
	// sets doneLoadedCount from scratch.
	//
	// A load-more this reload did not cancel may still be outstanding. The new
	// reloadSeq makes applyLoadMoreClosed drop its response rather than merge
	// it onto the reloaded list, which is what used to leave a hole in the
	// middle of the Done column. composeFailed restores doneLoadedCount when
	// the reload fails, because the old rows stay on screen.
	//
	// An anchor search stays set through an auto refresh: its page is dropped
	// with the others, and compose takes over the issue it was looking for.
	m.doneLoadedCount = 0
	m.doneLoadInFlight = false
	m.reloadSeq++

	if rm == mode.RefreshReload {
		// Full reset: move focus to col 0, clear selection and scroll maps, reset columns.
		m.focusedColumn = 0
		m.selectedRow = map[int]int{}
		m.scrollOffset = map[int]int{}
		m.columns = initialLoadingColumns()
		m.anchorSearch = nil
	}

	// Build opts before entering the Cmd closure so no model state is read
	// inside the closure (Bubble Tea runs Cmds outside the Update loop — per
	// grill Q4, reading model state there is a race smell).
	opts := repository.DashboardOptions{ClosedLimit: closedLimit}
	return loadDashboardCmd(m.ctx, m.repo, opts)
}

// compose runs dashboard.Compose from a single DashboardData result and
// settles the focus/selection. It is the single composition entry point for
// both successful and error dashboard loads.
func (m *Model) compose(data repository.DashboardData, loadErr error) tea.Cmd {
	if loadErr != nil {
		return m.composeFailed(loadErr)
	}

	cols := dashboard.Compose(dashboard.Inputs{
		Ready:         data.ReadyExplain.Ready,
		Blocked:       data.ReadyExplain.Blocked,
		StoredBlocked: data.Blocked,
		InProgress:    data.InProgress,
		Closed:        data.Closed,
		ClosedLimit:   m.sectionItemCapacity(),
		ClosedTotal:   data.ClosedTotal,
	})

	// Emit warnings to slog. Compose produces exactly one kind.
	for _, w := range cols.Warnings {
		m.logger.Warn("cardinality threshold exceeded",
			"group", w.Group,
			"count", w.Count,
			"threshold", w.Threshold,
		)
	}

	// The anchor is the selection as it is now, not as it was when the refresh
	// started. The rows stay on screen while a refresh is in flight, and an
	// anchor from its start moved the cursor back off the row the operator had
	// since gone to.
	var anchor *refreshAnchor
	if m.refreshMode == mode.RefreshAuto {
		anchor = m.captureRefreshAnchor()
	}
	m.anchorSearch = nil

	// Build the four fixed columns, clearing loading flags atomically.
	m.columns = []columnData{
		{title: sectionTitleNotReady, issues: cols.NotReady.Issues, total: cols.NotReady.Total, exact: cols.NotReady.TotalIsExact, loading: false},
		{title: sectionTitleReady, issues: cols.Ready.Issues, total: cols.Ready.Total, exact: cols.Ready.TotalIsExact, loading: false},
		{title: sectionTitleInProgress, issues: cols.InProgress.Issues, total: cols.InProgress.Total, exact: cols.InProgress.TotalIsExact, loading: false},
		{title: sectionTitleDone, issues: cols.Done.Issues, total: cols.Done.Total, exact: cols.Done.TotalIsExact, loading: false},
	}
	m.filterColumns()

	// Ensure selectedRow and scrollOffset maps have an entry for each column.
	for i := range m.columns {
		if _, ok := m.selectedRow[i]; !ok {
			m.selectedRow[i] = 0
		}
		if _, ok := m.scrollOffset[i]; !ok {
			m.scrollOffset[i] = 0
		}
	}

	// Initialize load-more counters from the initial Dashboard result.
	// doneLoadedCount = len of the Done issues slice produced by Compose
	// (authoritative after dedup); doneClosedTotal = DB count from response.
	m.doneLoadedCount = len(m.columns[doneColumnIndex].issues)
	m.doneClosedTotal = data.ClosedTotal
	m.inProgressSessions = data.InProgressSessions
	m.markAgents()

	m.settleAfterRefreshLoad(anchor)
	// Composition complete — clear the in-flight flag so future reload requests
	// (keyboard or auto-refresh) are permitted.
	m.inflight = false
	return tea.Batch(m.selectionChangedCmd(), m.startAnchorSearch(anchor))
}

// composeFailed keeps the rows, counts and selection the last successful load
// produced and shows the error over them.
//
// The Repository contract guarantees no partial result on error, so composing
// the zero DashboardData blanks all four columns: one transient auto-refresh
// failure — a concurrent taskmgr write, a cancelled lifecycle context — used to
// wipe the board behind an error row, reset doneClosedTotal to 0 (suppressing
// every later load-more until a reload succeeded) and clear the shell's
// selection because currentSelection() went nil. Docs mode keeps its stale rows
// for the same reason; startReload's own comment already says the columns are
// preserved "for stale rendering".
func (m *Model) composeFailed(loadErr error) tea.Cmd {
	if len(m.columns) == 0 {
		m.columns = initialLoadingColumns()
	}
	for i := range m.columns {
		m.columns[i].loading = false
		m.columns[i].err = loadErr
	}

	m.logger.Warn("dashboard refresh failed; keeping the last loaded columns", "err", loadErr)

	// startReload zeroed the load-more counter for the page-1 reset that never
	// happened. The rows it described are still on screen, so put it back.
	m.doneLoadedCount = len(m.columns[doneColumnIndex].issues)

	// A failed refresh restores nothing: the rows it keeps are the ones the
	// selection is already on. A search it superseded ends with it.
	m.anchorSearch = nil
	m.refreshMode = mode.RefreshReload
	m.clampScrollOffsets()
	m.inflight = false
	// Report the selection, exactly as the success path does. A manual reload
	// (mode.RefreshReload) cleared the columns and the selection maps before
	// the load, so on failure currentSelection() is nil; staying silent left
	// the shell holding the pre-reload issue, which the header still named and
	// which e, x, a and u still acted on. Docs mode reports for the same reason.
	return m.selectionChangedCmd()
}

// filterColumns derives the rows every column draws from its loaded rows. It
// runs after any change to the loaded rows or to the query.
func (m *Model) filterColumns() {
	for i := range m.columns {
		m.columns[i].shown = m.query.Filter(m.columns[i].issues)
	}
}

// HasQuery reports whether the query holds text.
func (m *Model) HasQuery() bool { return !m.query.Empty() }

// QueryText is the query as typed.
func (m *Model) QueryText() string { return m.query.Text() }

// ShownOpen is the open issues the query leaves, column by column up to In
// Progress, at most limit of them, and how many there are in all.
func (m *Model) ShownOpen(limit int) (issues []domain.IssueSummary, total int) {
	for i, col := range m.columns {
		if i > inProgressColumnIndex {
			break
		}
		total += len(col.shown)
		for _, issue := range col.shown {
			if len(issues) < limit {
				issues = append(issues, issue)
			}
		}
	}
	return issues, total
}

// ClearQuery empties the query, which the shell asks for on Escape. cleared is
// false when there was no text, and Escape is then the shell's.
func (m *Model) ClearQuery() (cleared bool, cmd tea.Cmd) {
	if !m.query.Clear() {
		return false, nil
	}
	cmd = m.queryChanged()
	m.keepFocusedColumnDrawn()
	return true, cmd
}

// TakesKey reports whether msg is a key of the query, which the board takes
// before any binding.
func (m *Model) TakesKey(msg tea.KeyPressMsg) bool {
	return mode.IsQueryKey(msg)
}

// queryChanged narrows every column to the new query. A column keeps its
// selection on the same issue when that issue still matches, and otherwise
// takes its first match. A focused column left with no match gives the focus
// to the first column that has one, and takes it back with its first match.
func (m *Model) queryChanged() tea.Cmd {
	previous := m.selectedIssueID()

	selected := make([]string, len(m.columns))
	for i, col := range m.columns {
		if row := m.selectedRow[i]; row >= 0 && row < len(col.shown) {
			selected[i] = col.shown[row].ID
		}
	}
	m.filterColumns()
	for i, col := range m.columns {
		m.selectedRow[i] = max(0, slices.IndexFunc(col.shown, func(issue domain.IssueSummary) bool {
			return issue.ID == selected[i]
		}))
	}
	switch {
	case m.queryHome >= 0 && len(m.columns[m.queryHome].shown) > 0:
		m.focusedColumn = m.queryHome
		m.queryHome = -1
	case len(m.columns[m.focusedColumn].shown) == 0:
		home := m.focusedColumn
		m.selectEarliestNonEmptyColumn()
		if m.queryHome < 0 && m.focusedColumn != home {
			m.queryHome = home
		}
	}
	m.clampScrollOffsets()

	if m.selectedIssueID() == previous {
		return nil
	}
	return m.selectionChangedCmd()
}

func (m *Model) currentSelection() *mode.Selection {
	if len(m.columns) == 0 || m.focusedColumn < 0 || m.focusedColumn >= len(m.columns) {
		return nil
	}

	issues := m.columns[m.focusedColumn].shown
	if len(issues) == 0 {
		return nil
	}

	row := m.selectedRow[m.focusedColumn]
	if row < 0 || row >= len(issues) {
		row = 0
	}

	selection := mode.Selection{Issue: issues[row]}
	return &selection
}

func (m *Model) normalizeFocus() {
	if len(m.columns) == 0 {
		m.focusedColumn = 0
		return
	}
	m.selectEarliestNonEmptyColumn()
	if m.focusedColumn < 0 {
		m.focusedColumn = 0
	}
	if m.focusedColumn >= len(m.columns) {
		m.focusedColumn = len(m.columns) - 1
	}
	m.normalizeSelectionForFocusedColumn()
}

func (m *Model) settleAfterRefreshLoad(anchor *refreshAnchor) {
	if m.refreshMode == mode.RefreshAuto {
		m.restoreFromAnchor(anchor)
	} else {
		m.normalizeFocus()
	}
	m.refreshMode = mode.RefreshReload
	m.clampScrollOffsets()
}

// clampScrollOffsets re-derives every column's scroll offset from its selected
// row, and must run after any change to the row sets.
//
// Only moveRow used to write scrollOffset, so a column that shrank under a
// scrolled offset kept the old one: the renderer clamps the offset to the row
// count, computes an empty window from it, and the column draws its border and
// its header count with no rows and no selection bar until the operator
// moves the selection. Docs mode calls EnsureVisible from its own clamp for the same
// reason.
func (m *Model) clampScrollOffsets() {
	capacity := m.sectionItemCapacity()
	for i := range m.columns {
		if len(m.columns[i].shown) == 0 {
			m.scrollOffset[i] = 0
			continue
		}

		row := m.selectedRow[i]
		if row < 0 || row >= len(m.columns[i].shown) {
			row = 0
		}

		// Pull the window back inside the list first. EnsureVisible only slides
		// far enough to reveal the selected row, so on its own it would leave a
		// shrunk column scrolled to its last row with the rows above it
		// unreachable until the operator pressed k. MaxOffset counts the lines
		// the renderer draws: a bound counted in issues against a capacity in
		// lines pulls back a window that is still full.
		m.scrollOffset[i] = min(m.scrollOffset[i], uiboard.MaxOffset(m.uiColumn(i, row), capacity, m.now()))
		m.scrollOffset[i] = uiboard.EnsureVisible(m.uiColumn(i, row), capacity, m.now())
	}
}

func (m *Model) captureRefreshAnchor() *refreshAnchor {
	anchor := &refreshAnchor{focusedColumn: m.focusedColumn, focusedRow: m.selectedRow[m.focusedColumn]}
	if selection := m.currentSelection(); selection != nil {
		anchor.selectedIssueID = selection.Issue.ID
	}
	// A refresh that superseded a search takes over its issue: the cursor waits
	// on the fallback row of that search, which holds another issue.
	if search := m.anchorSearch; search != nil && m.cursorOnFallbackRow(search) {
		anchor.selectedIssueID = search.issueID
	}
	return anchor
}

func (m *Model) cursorOnFallbackRow(search *anchorSearch) bool {
	return m.focusedColumn == doneColumnIndex && m.selectedRow[doneColumnIndex] == search.fallbackRow
}

func (m *Model) restoreFromAnchor(anchor *refreshAnchor) {
	if len(m.columns) == 0 {
		m.focusedColumn = 0
		return
	}

	if anchor == nil {
		m.normalizeFocus()
		return
	}

	if anchor.selectedIssueID != "" {
		if col, row, ok := m.findIssue(anchor.selectedIssueID); ok {
			m.focusedColumn = col
			m.selectedRow[col] = row
			m.normalizeSelectionForFocusedColumn()
			return
		}
	}

	m.focusedColumn = textutil.Clamp(anchor.focusedColumn, 0, len(m.columns)-1)
	if len(m.columns[m.focusedColumn].shown) > 0 {
		m.selectedRow[m.focusedColumn] = textutil.Clamp(anchor.focusedRow, 0, len(m.columns[m.focusedColumn].shown)-1)
		m.normalizeSelectionForFocusedColumn()
		return
	}

	m.selectEarliestNonEmptyColumn()
	m.normalizeSelectionForFocusedColumn()
}

// startAnchorSearch reads the next Done page when an auto refresh did not read
// the selected Done issue back and closed issues remain below the loaded rows.
// The cursor is on the fallback row of restoreFromAnchor until a page has the
// issue.
func (m *Model) startAnchorSearch(anchor *refreshAnchor) tea.Cmd {
	if anchor == nil || anchor.focusedColumn != doneColumnIndex || anchor.selectedIssueID == "" {
		return nil
	}
	if m.selectedIssueID() == anchor.selectedIssueID {
		return nil
	}
	page := m.dispatchLoadMoreClosed()
	if page == nil {
		return nil
	}
	m.anchorSearch = &anchorSearch{
		issueID:     anchor.selectedIssueID,
		fallbackRow: m.selectedRow[doneColumnIndex],
		pagesLeft:   anchorSearchPageLimit - 1,
	}
	return page
}

// continueAnchorSearch runs after a Done page is merged. It moves the cursor to
// the issue the search is for, or reads one more page, or ends the search and
// leaves the cursor on the fallback row.
func (m *Model) continueAnchorSearch() tea.Cmd {
	search := m.anchorSearch
	if search == nil {
		return nil
	}
	m.anchorSearch = nil

	if !m.cursorOnFallbackRow(search) {
		return nil
	}
	if col, row, found := m.findIssue(search.issueID); found {
		m.focusedColumn = col
		m.selectedRow[col] = row
		return nil
	}
	if search.pagesLeft == 0 {
		return nil
	}
	page := m.dispatchLoadMoreClosed()
	if page != nil {
		search.pagesLeft--
		m.anchorSearch = search
	}
	return page
}

// findIssue is where the board draws the issue: its column, and its row among
// the rows the query matches.
func (m *Model) findIssue(issueID string) (int, int, bool) {
	for colIdx, col := range m.columns {
		for rowIdx, issue := range col.shown {
			if issue.ID == issueID {
				return colIdx, rowIdx, true
			}
		}
	}
	return 0, 0, false
}

func (m *Model) selectEarliestNonEmptyColumn() {
	if len(m.columns) == 0 {
		return
	}

	for idx, col := range m.columns {
		if len(col.shown) > 0 {
			m.focusedColumn = idx
			m.normalizeSelectionForFocusedColumn()
			return
		}
	}
}

func (m *Model) normalizeSelectionForFocusedColumn() {
	if len(m.columns) == 0 || m.focusedColumn < 0 || m.focusedColumn >= len(m.columns) {
		return
	}
	issues := m.columns[m.focusedColumn].shown
	if len(issues) == 0 {
		m.selectedRow[m.focusedColumn] = 0
		return
	}

	idx := m.selectedRow[m.focusedColumn]
	if idx < 0 {
		idx = 0
	}
	if idx >= len(issues) {
		idx = len(issues) - 1
	}
	m.selectedRow[m.focusedColumn] = idx
}

func (m *Model) moveRow(delta int) {
	if len(m.columns) == 0 || m.focusedColumn < 0 || m.focusedColumn >= len(m.columns) {
		return
	}
	issues := m.columns[m.focusedColumn].shown
	if len(issues) == 0 {
		m.selectedRow[m.focusedColumn] = 0
		return
	}

	idx := m.selectedRow[m.focusedColumn] + delta
	if idx < 0 {
		idx = 0
	}
	if idx >= len(issues) {
		idx = len(issues) - 1
	}
	m.selectedRow[m.focusedColumn] = idx
	m.scrollOffset[m.focusedColumn] = uiboard.EnsureVisible(
		m.uiColumn(m.focusedColumn, idx),
		m.sectionItemCapacity(),
		m.now(),
	)
}

// moveRowCmd moves the selection of the focused column by delta rows, clamped
// to the column, and reports the new selection when it changed.
func (m *Model) moveRowCmd(delta int) tea.Cmd {
	previous := m.selectedRow[m.focusedColumn]
	m.moveRow(delta)
	if m.selectedRow[m.focusedColumn] == previous {
		return nil
	}
	return tea.Batch(m.selectionChangedCmd(), m.maybeLoadMoreClosed())
}

// pageRows is the number of issues a page key moves the selection by: the
// issues a column shows at the current height.
func (m *Model) pageRows() int {
	return max(1, m.sectionItemCapacity()/issuerow.Height)
}

func (m *Model) selectionChangedCmd() tea.Cmd {
	selection := m.currentSelection()
	return func() tea.Msg {
		return mode.SelectionChangedMsg{Mode: mode.Board, Selection: selection}
	}
}

// maybeLoadMoreClosed checks whether the cursor in the Done column is within
// loadMoreThreshold rows of the end of the rows it draws and, if so, dispatches
// a background load-more (see dispatchLoadMoreClosed). It is called after every
// move-row event when the focused column is Done.
//
// The count is of the rows the query matches: the filter covers the loaded
// rows only, so the end of the filtered list is where the next page can add a
// match.
//
// Returns nil (no cmd) when:
//   - focused column is not Done,
//   - a load is already in flight,
//   - all available closed issues are already loaded, or
//   - the cursor is not yet within the threshold window.
func (m *Model) maybeLoadMoreClosed() tea.Cmd {
	if m.focusedColumn != doneColumnIndex {
		return nil
	}
	selectedRow := m.selectedRow[m.focusedColumn]
	remaining := len(m.columns[doneColumnIndex].shown) - selectedRow
	if remaining >= loadMoreThreshold {
		return nil
	}
	return m.dispatchLoadMoreClosed()
}

// dispatchLoadMoreClosed sets doneLoadInFlight and returns a loadMoreClosedCmd
// if there are more pages to fetch. Returns nil if already in flight or all
// pages are loaded.
func (m *Model) dispatchLoadMoreClosed() tea.Cmd {
	// A reload in flight counts. It has zeroed doneLoadedCount, so a page
	// dispatched now is read at offset 0: landing first it is merged behind the
	// rows still on screen, and landing second it is dropped with the latch
	// held, which stops every later load-more until the next reload.
	if m.inflight || m.doneLoadInFlight {
		m.logger.Debug("load-more suppressed; already in flight")
		return nil
	}
	// Nothing (more) to load: loaded count has reached the DB total. This also
	// covers an empty Done column (total == 0, loaded == 0): the initial Dashboard
	// always sets doneClosedTotal, so 0 means "no closed issues", not "unknown".
	// The previous `&& doneClosedTotal > 0` clause let the empty case fall through
	// and dispatch a fresh backend fetch on every cursor move.
	if m.doneLoadedCount >= m.doneClosedTotal {
		m.logger.Debug("load-more suppressed; all closed issues loaded",
			"loaded", m.doneLoadedCount,
			"total", m.doneClosedTotal,
		)
		return nil
	}
	pageSize := m.closedPageSize()
	opts := repository.DashboardOptions{
		ClosedLimit:  pageSize,
		ClosedOffset: m.doneLoadedCount,
	}
	m.doneLoadInFlight = true
	m.logger.Debug("dispatching load-more for Done column",
		"offset", opts.ClosedOffset,
		"limit", opts.ClosedLimit,
	)
	return loadMoreClosedCmd(m.ctx, m.repo, opts, m.reloadSeq)
}

// applyLoadMoreClosed processes an incoming loadMoreClosedDoneMsg: clears the
// in-flight flag, surfaces errors on the Done column, and on success merges
// the new page into Done.Issues via dashboard.Compose with PriorClosed set.
func (m *Model) applyLoadMoreClosed(msg loadMoreClosedDoneMsg) tea.Cmd {
	// Drop a page a reload has superseded, before touching the latch. A page is
	// only mergeable under the reload it was dispatched after and at the offset
	// the Done column currently ends at; a reload that started while this one
	// was in flight read the column again, and merging anyway concatenates
	// rows 0-30 with rows 200-249 and leaves a hole no later load-more refills.
	//
	// The latch is not this response's to release either: startReload already
	// cleared it, and a dispatch made after that reload may be holding it. The
	// error path below is reached only by a response that is still current, so
	// it releases the latch it actually owns.
	if msg.reloadSeq != m.reloadSeq || msg.offset != m.doneLoadedCount {
		m.logger.Debug("stale load-more page dropped; a reload superseded it",
			"page_offset", msg.offset,
			"loaded", m.doneLoadedCount,
		)
		return nil
	}

	m.doneLoadInFlight = false

	if msg.err != nil {
		m.logger.Warn("load-more for Done column failed", "err", msg.err)
		m.anchorSearch = nil
		// Surface the error on the Done column so the user gets feedback.
		if len(m.columns) > doneColumnIndex {
			m.columns[doneColumnIndex].err = msg.err
		}
		return nil
	}

	// Capture current Done issues as PriorClosed so Compose can merge.
	var priorClosed []domain.IssueSummary
	if len(m.columns) > doneColumnIndex {
		priorClosed = m.columns[doneColumnIndex].issues
	}

	cols := dashboard.Compose(dashboard.Inputs{
		Closed:      msg.data.Closed,
		ClosedTotal: msg.data.ClosedTotal,
		PriorClosed: priorClosed,
	})

	// Update doneClosedTotal in case it changed (e.g. issues added/closed mid-session).
	m.doneClosedTotal = msg.data.ClosedTotal

	// doneLoadedCount is derived from the merged slice length (after dedup),
	// not blindly from len(msg.data.Closed), to stay in sync after ID conflicts.
	m.doneLoadedCount = len(cols.Done.Issues)

	// Replace the Done column in-place; all other columns are unchanged.
	if len(m.columns) > doneColumnIndex {
		m.columns[doneColumnIndex] = columnData{
			title:  sectionTitleDone,
			issues: cols.Done.Issues,
			total:  cols.Done.Total,
			exact:  cols.Done.TotalIsExact,
		}
		m.filterColumns()
		m.markAgents()
	}

	// The merged slice may have shifted the issue under the cursor (dedup/replace
	// on ID conflict, or a refreshed copy of the selected issue). Re-clamp the
	// selection and, when the Done column is focused (the only column load-more
	// touches), re-emit SelectionChangedMsg so the shell's stored selection,
	// header, and any open detail pane stay in sync with the highlighted row
	// rather than referencing a stale issue.
	m.normalizeSelectionForFocusedColumn()
	nextPage := m.continueAnchorSearch()
	m.clampScrollOffsets()
	if m.focusedColumn != doneColumnIndex {
		return nextPage
	}
	return tea.Batch(m.selectionChangedCmd(), nextPage)
}

// closedPageSize returns the number of closed issues to request per load-more
// page. It is 2× sectionItemCapacity (so the visible window is always full
// after a single page), with a floor of 50 to avoid excessive round-trips on
// large terminals.
func (m *Model) closedPageSize() int {
	cap := m.sectionItemCapacity()
	if cap < 1 {
		cap = 1
	}
	size := 2 * cap
	if size < 50 {
		size = 50
	}
	return size
}

// loadDashboardCmd fires the Dashboard repository call and wraps the result
// in a dashboardLoadedMsg. ctx is the model lifetime context (set at
// NewModel) and opts is the per-call options struct; both are captured at
// closure-construction time and read inside the closure when BubbleTea
// later runs the Cmd.
func loadDashboardCmd(ctx context.Context, repo repository.Repository, opts repository.DashboardOptions) tea.Cmd {
	return func() tea.Msg {
		data, err := repo.Dashboard(ctx, opts)
		return dashboardLoadedMsg{data: data, err: err}
	}
}

// loadMoreClosedCmd fires a Dashboard call scoped to the next closed page
// (offset=doneLoadedCount, limit=pageSize) and wraps the result in a
// loadMoreClosedDoneMsg.
func loadMoreClosedCmd(ctx context.Context, repo repository.Repository, opts repository.DashboardOptions, reloadSeq int) tea.Cmd {
	offset := opts.ClosedOffset
	return func() tea.Msg {
		data, err := repo.Dashboard(ctx, opts)
		return loadMoreClosedDoneMsg{reloadSeq: reloadSeq, offset: offset, data: data, err: err}
	}
}

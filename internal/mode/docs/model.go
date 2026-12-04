package docs

import (
	"context"
	"fmt"
	"log/slog"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/mode/rowlist"
	"github.com/hk9890/task-manager-ui/internal/repository"
	uiboard "github.com/hk9890/task-manager-ui/internal/ui/board"
	uidetail "github.com/hk9890/task-manager-ui/internal/ui/detail"
)

const (
	// docType is the task-manager issue type this mode lists.
	docType = "doc"

	// columnTitle is the title of the single docs column.
	columnTitle = "Docs"

	// queryPlaceholder is what the query line says while nothing is typed.
	queryPlaceholder = "filter docs"

	// openStatus is the status the column implies: only a closed doc draws its
	// status token.
	openStatus = "open"

	// noDocsRow is what the column says when it is empty and no query emptied
	// it.
	noDocsRow = "No docs"
)

// docsLoadedMsg carries the result of a docs Search repository call.
type docsLoadedMsg struct {
	page domain.SearchResultPage
	err  error
}

// Model is the standalone docs mode controller backed by repository calls.
type Model struct {
	ctx    context.Context
	repo   repository.Repository
	logger *slog.Logger
	keys   config.ResolvedKeyBindings
	width  int
	height int

	// issues is every loaded doc; shown is the docs of it the query matches,
	// and is issues itself while the query is empty. Selection, scroll, hit
	// test, hover and View read shown.
	issues []domain.IssueSummary
	shown  []domain.IssueSummary
	total  int
	err    error

	// query is the filter over the column. It outlives a reload.
	query mode.Query

	// loading is the column's visual loading state; inflight guards against
	// concurrent reloads. Both start false: docs mode is lazily initialised on
	// the first switch into the tab (like search), so reporting "loading"
	// before that would keep the shell spinner on for a surface nobody opened.
	loading  bool
	inflight bool

	// list is the selection, the scroll window and the pointer over shown.
	list rowlist.List

	// preview is the Preview pane beside the list, on a screen wide enough.
	preview preview

	// anchorIssueID is the issue selected when an auto-refresh started. The
	// load handler restores the cursor onto it when it survives the refresh.
	anchorIssueID string
}

// NewModel builds the docs mode controller. Keybindings default to the
// resolved defaults when no resolved set is supplied.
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
			panic(fmt.Sprintf("invalid default docs keybindings: %v", err))
		}
	}

	return &Model{
		ctx:    ctx,
		repo:   repo,
		logger: logger,
		keys:   keys,
	}
}

// Init loads the docs list from the repository.
func (m *Model) Init() tea.Cmd {
	return m.startReload(mode.RefreshReload)
}

// Reload is the manual refresh: a full reset, dropped while one is in flight.
func (m *Model) Reload() tea.Cmd {
	if m.inflight {
		m.logger.Debug("manual docs refresh suppressed; refresh already in flight",
			"trigger", "docs-manual")
		return nil
	}
	return m.startReload(mode.RefreshReload)
}

// Update processes docs-specific messages and keybindings. Row movement, open
// detail, and reload reuse the board keybinding context: the docs column is a
// board column, so the two surfaces must not drift apart.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.SetSize(msg.Width, msg.Height)
		return nil

	case docsLoadedMsg:
		return m.apply(msg)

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
		if m.previewKey(msg) {
			return nil
		}
		if moved, handled := m.list.MoveKey(m.keys, msg, m.viewState(0)); handled {
			return m.selectionMovedCmd(moved)
		}
		switch {
		case m.keys.Match(config.BoardContext, config.BoardActionOpenDetail, msg):
			selection := m.currentSelection()
			if selection == nil {
				return nil
			}
			return mode.RequestOpenDetailCmd(mode.Docs, selection)
		case m.keys.Match(config.BoardContext, config.BoardActionReload, msg):
			return m.Reload()
		}
	}

	return nil
}

// View renders the docs column and, on a screen wide enough, the Preview
// pane of the selected doc beside it.
func (m *Model) View(skeletonPhase int) string {
	state := m.viewState(skeletonPhase)
	state.Hover = m.list.Hover(state)
	if state.AsideWidth > 0 {
		state.Aside = uidetail.RenderPreview(m.previewState(skeletonPhase))
	}
	return uiboard.Render(state)
}

// uiColumn is the docs column as the renderer sees it. View and clampSelection
// build the same value, so the stored offset is computed against the rows
// View draws.
func (m *Model) uiColumn() uiboard.Column {
	errText := ""
	if m.err != nil {
		errText = m.err.Error()
	}
	empty := ""
	if m.query.Empty() || len(m.issues) == 0 {
		empty = noDocsRow
	}
	return uiboard.Column{
		Title:        columnTitle,
		Rows:         m.shown,
		SelectedRow:  m.list.SelectedRow,
		ScrollOffset: m.list.ScrollOffset,
		Total:        m.total,
		TotalIsExact: true,
		Loaded:       len(m.issues),
		Loading:      m.loading,
		Error:        errText,
		Status:       openStatus,
		Empty:        empty,
	}
}

// SetSize updates render dimensions. The clamp is what board's SetSize does and
// for the same reason: the capacity of the column is derived from the height,
// so a resize leaves an offset that was valid for the old window.
func (m *Model) SetSize(width, height int) {
	m.width = width
	m.height = height
	m.clampSelection()
	m.clampPreview()
}

// IsLoading reports whether the column is in its loading state.
func (m *Model) IsLoading() bool {
	return m.loading
}

// AutoRefresh reloads the docs list, preserving the selected issue when it
// survives the refresh.
func (m *Model) AutoRefresh() tea.Cmd {
	if m.inflight {
		return nil
	}
	return m.startReload(mode.RefreshAuto)
}

// startReload dispatches the docs Search call. reset clears the cursor (cold
// start and manual reload); otherwise the current issue is anchored so an
// auto-refresh does not move the selection under the user.
func (m *Model) startReload(rm mode.RefreshMode) tea.Cmd {
	if m.inflight {
		m.logger.Debug("startReload re-entry suppressed; docs refresh already in flight")
		return nil
	}
	m.inflight = true
	m.loading = true
	m.err = nil

	m.anchorIssueID = ""
	if rm == mode.RefreshReload {
		m.list.SelectedRow = 0
		m.list.ScrollOffset = 0
		m.followSelection()
	} else if selection := m.currentSelection(); selection != nil {
		m.anchorIssueID = selection.Issue.ID
	}

	// Limit 0 means "no limit" in both backends: the doc set is small and the
	// column scrolls, so paging it would add state with nothing to show for it.
	// Docs deliberately span the closed history: a doc is reference material, and
	// closing one archives it rather than finishing work. The Search default is
	// open-only (see domain.SearchIssuesQuery.IncludeClosed), so this opts in.
	query := domain.SearchIssuesQuery{Types: []string{docType}, IncludeClosed: true}
	return loadDocsCmd(m.ctx, m.repo, query)
}

// apply settles the model from a completed docs load.
func (m *Model) apply(msg docsLoadedMsg) tea.Cmd {
	m.loading = false
	m.inflight = false
	m.err = msg.err

	if msg.err != nil {
		// Keep the stale rows on screen; the inline error row explains why they
		// may be out of date.
		m.anchorIssueID = ""
		return m.selectionChangedCmd()
	}

	issues := make([]domain.IssueSummary, 0, len(msg.page.Results))
	for _, result := range msg.page.Results {
		issues = append(issues, result.Issue)
	}
	domain.SortByLastChange(issues)
	m.issues = issues
	m.shown = m.query.Filter(issues)
	m.total = len(issues)

	if anchor := m.anchorIssueID; anchor != "" {
		if idx, ok := m.findIssue(anchor); ok {
			m.list.SelectedRow = idx
		}
	}
	m.anchorIssueID = ""

	m.clampSelection()
	return m.selectionChangedCmd()
}

// findIssue is the row of the issue among the docs the query matches.
func (m *Model) findIssue(issueID string) (int, bool) {
	for idx, issue := range m.shown {
		if issue.ID == issueID {
			return idx, true
		}
	}
	return 0, false
}

// HasQuery reports whether the query holds text.
func (m *Model) HasQuery() bool { return !m.query.Empty() }

// ClearQuery empties the query, which the shell asks for on Escape. cleared is
// false when there was no text, and Escape is then the shell's.
func (m *Model) ClearQuery() (cleared bool, cmd tea.Cmd) {
	if !m.query.Clear() {
		return false, nil
	}
	return true, m.queryChanged()
}

// TakesKey reports whether msg is a key of the query, which the docs tab
// takes before any binding.
func (m *Model) TakesKey(msg tea.KeyPressMsg) bool {
	return mode.IsQueryKey(msg)
}

// queryChanged narrows the column to the new query. The selection stays on the
// same doc when that doc still matches, and otherwise takes the first match.
func (m *Model) queryChanged() tea.Cmd {
	previous := m.selectedIssueID()

	m.shown = m.query.Filter(m.issues)
	m.list.SelectedRow, _ = m.findIssue(previous)
	m.clampSelection()

	if m.selectedIssueID() == previous {
		return nil
	}
	return m.selectionChangedCmd()
}

func (m *Model) clampSelection() {
	m.list.Clamp(m.viewState(0))
}

func (m *Model) currentSelection() *mode.Selection {
	return m.list.Selection(m.shown)
}

func (m *Model) selectedIssueID() string {
	return m.list.SelectedID(m.shown)
}

// selectionMovedCmd announces the selection after a key or the mouse moved it.
func (m *Model) selectionMovedCmd(moved bool) tea.Cmd {
	if !moved {
		return nil
	}
	return m.selectionChangedCmd()
}

func (m *Model) selectionChangedCmd() tea.Cmd {
	m.followSelection()
	selection := m.currentSelection()
	return func() tea.Msg {
		return mode.SelectionChangedMsg{Mode: mode.Docs, Selection: selection}
	}
}

func loadDocsCmd(ctx context.Context, repo repository.Repository, query domain.SearchIssuesQuery) tea.Cmd {
	return func() tea.Msg {
		page, err := repo.Search(ctx, query)
		return docsLoadedMsg{page: page, err: err}
	}
}

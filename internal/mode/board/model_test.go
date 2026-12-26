package board

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/repository"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/issuerow"
)

func resolvedBoardKeys(t *testing.T) config.ResolvedKeyBindings {
	t.Helper()
	keys, err := config.ResolveKeyBindings(config.DefaultKeyBindings())
	if err != nil {
		t.Fatalf("ResolveKeyBindings returned error: %v", err)
	}
	return keys
}

// newBoardModel builds a test board model with a no-op logger.
func newBoardModel(repo repository.Repository, keys config.ResolvedKeyBindings) *Model {
	return NewModel(context.Background(), repo, slog.Default(), keys)
}

// feedDashboardData injects a dashboardLoadedMsg with the given data into the model.
func feedDashboardData(m *Model, data repository.DashboardData) {
	_ = m.Update(dashboardLoadedMsg{data: data, err: nil})
}

// feedDashboardErr injects a dashboardLoadedMsg with an error into the model.
func feedDashboardErr(m *Model, err error) {
	_ = m.Update(dashboardLoadedMsg{err: err})
}

// --- AC: exactly 1 repository call dispatched on Init ---

func TestBoardModeInitDispatchesSingleDashboardCall(t *testing.T) {
	t.Parallel()

	repo := fakes.NewErrorInjecting(memoryrepo.New(fakes.FrozenClock()))
	m := newBoardModel(repo, resolvedBoardKeys(t))

	cmd := m.Init()
	if cmd == nil {
		t.Fatalf("Init() must return a non-nil command")
	}
	// Execute the command — it calls repo.Dashboard().
	_ = cmd()

	calls := repo.Calls()
	if len(calls) != 1 {
		t.Fatalf("expected exactly 1 repository call on Init, got %d: %v", len(calls), calls)
	}
	if calls[0].Method != fakes.MethodDashboard {
		t.Errorf("expected Dashboard call, got %v", calls[0].Method)
	}
}

// --- AC: Init produces a single non-batch command (not a tea.Batch) ---

func TestBoardModeInitProducesNonBatchCmd(t *testing.T) {
	t.Parallel()

	repo := memoryrepo.New(fakes.FrozenClock())
	m := newBoardModel(repo, resolvedBoardKeys(t))

	cmd := m.Init()
	if cmd == nil {
		t.Fatalf("Init() must return a non-nil command")
	}
	// The command must NOT be a batch; it is a single loadDashboardCmd.
	msg := cmd()
	if _, ok := msg.(tea.BatchMsg); ok {
		t.Fatalf("Init() must not return a tea.Batch after the repo migration; got tea.BatchMsg")
	}
	if _, ok := msg.(dashboardLoadedMsg); !ok {
		t.Fatalf("Init() command must produce a dashboardLoadedMsg; got %T", msg)
	}
}

// --- AC: all-empty load ---

func TestBoardModeAllEmptyLoad(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	// Use a wide enough terminal so all 4 columns are visible.
	m.SetSize(200, 30)

	// Feed empty dashboard result.
	feedDashboardData(m, repository.DashboardData{})

	if m.IsLoading() {
		t.Fatal("expected IsLoading()=false after dashboard result arrived")
	}
	for _, col := range m.columns {
		if col.err != nil {
			t.Fatalf("expected no column errors, got col %q err: %v", col.title, col.err)
		}
	}
	if len(m.columns) != 4 {
		t.Fatalf("expected 4 columns after composition, got %d", len(m.columns))
	}

	view := m.View(0)
	// All 4 section titles must appear in a wide render.
	for _, title := range []string{sectionTitleNotReady, sectionTitleReady, sectionTitleInProgress, sectionTitleDone} {
		if !strings.Contains(view, title) {
			t.Errorf("expected column title %q in view, got: %s", title, view)
		}
	}
}

// --- AC: all 3 groups populated ---

func TestBoardModeAllGroupsPopulatedRendersGolden(t *testing.T) {
	t.Parallel()

	repo := memoryrepo.New(fakes.FrozenClock())
	repo.Seed(memoryrepo.Issue{ID: "tm-1", Title: "Ready first", Priority: 1, Status: "open", Type: "task"})
	repo.Seed(memoryrepo.Issue{ID: "tm-2", Title: "Ready second", Priority: 2, Status: "open", Type: "task"})
	repo.Seed(memoryrepo.Issue{ID: "tm-3", Title: "In progress", Priority: 2, Status: "in_progress", Type: "feature"})
	repo.Seed(memoryrepo.Issue{ID: "tm-4", Title: "Blocked now", Priority: 1, Status: "blocked", Type: "bug"})

	// Started at 120x30, never resized after: docs/TESTING.md, NewTestModelWithSize.
	tm := testui.NewTestModelWithSize(t, testui.ControllerAdapter{Controller: newBoardModel(repo, resolvedBoardKeys(t))}, 120, 30)

	// At width=120, 3 of 4 columns are visible (Not Ready, Ready, In Progress).
	// Done is offscreen; only check visible sections and known issue IDs.
	testui.WaitForOutputContainsAll(t, tm.Output(),
		sectionTitleNotReady, sectionTitleReady, sectionTitleInProgress,
		"tm-1", "tm-4",
	)

	if err := tm.Quit(); err != nil {
		t.Fatalf("failed to quit teatest model: %v", err)
	}

	final, ok := tm.FinalModel(t).(testui.ControllerAdapter)
	if !ok {
		t.Fatalf("expected final model adapter")
	}
	finalModel, ok := final.Controller.(*Model)
	if !ok {
		t.Fatalf("expected wrapped board model, got %T", final.Controller)
	}

	if sel := finalModel.currentSelection(); sel == nil || sel.Issue.ID != "tm-4" {
		t.Fatalf("expected initial selection tm-4 from Not Ready lane (earliest non-empty), got %#v", sel)
	}

	testui.AssertMatchesGoldenNormalized(t, []byte(finalModel.View(0)), "model_loaded_w120.golden")
}

// --- AC: load error path (single error on all columns) ---

func TestBoardModeLoadErrorAffectsAllColumns(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	m.SetSize(200, 30)

	loadErr := errors.New("network timeout")
	feedDashboardErr(m, loadErr)

	if m.IsLoading() {
		t.Fatal("expected IsLoading()=false after dashboard result arrived")
	}
	if len(m.columns) != 4 {
		t.Fatalf("expected 4 columns after composition, got %d", len(m.columns))
	}
	// All 4 columns must carry the error.
	for _, col := range m.columns {
		if col.err == nil || !strings.Contains(col.err.Error(), "network timeout") {
			t.Errorf("expected load error on column %q, got: %v", col.title, col.err)
		}
	}

	// View must render 4-column layout (never the old loading.View).
	view := m.View(0)
	for _, title := range []string{sectionTitleNotReady, sectionTitleReady, sectionTitleInProgress, sectionTitleDone} {
		if !strings.Contains(view, title) {
			t.Errorf("expected column title %q in view even on error, got: %s", title, view)
		}
	}
}

// TestBoardModeLoadErrorSingleErrorOnAllColumns verifies that a single load
// error applies to all 4 columns (consistent with repository.Dashboard atomicity).
func TestBoardModeLoadErrorSingleErrorOnAllColumns(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	m.SetSize(200, 30)

	loadErr := errors.New("taskmgr unavailable")
	feedDashboardErr(m, loadErr)

	if m.IsLoading() {
		t.Fatal("expected IsLoading()=false after dashboard result arrived")
	}
	if len(m.columns) != 4 {
		t.Fatalf("expected 4 columns after composition, got %d", len(m.columns))
	}
	// All 4 columns carry the same error.
	for _, col := range m.columns {
		if col.err == nil || !strings.Contains(col.err.Error(), "taskmgr unavailable") {
			t.Errorf("expected load error on all columns, column %q got: %v", col.title, col.err)
		}
	}
}

// --- Navigation tests ---

func TestBoardModeNavigationEmitsSelectionChangedAndActionRequest(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	m.columns = []columnData{
		{title: sectionTitleReady, status: "open", issues: []domain.IssueSummary{{ID: "tm-1", Title: "Ready first", Priority: 1, Status: "open", Type: "task"}}, total: 1, exact: true},
		{title: sectionTitleInProgress, status: domain.StatusInProgress, issues: []domain.IssueSummary{{ID: "tm-7", Title: "Progress one", Priority: 2, Status: "in_progress", Type: "task"}, {ID: "tm-8", Title: "Progress two", Priority: 1, Status: "in_progress", Type: "bug"}}, total: 2, exact: true},
	}
	m.filterColumns()
	m.focusedColumn = 0
	m.selectedRow[0] = 0
	m.selectedRow[1] = 0
	m.SetSize(100, 24)

	cmd := m.Update(testui.Press("right"))
	if cmd == nil {
		t.Fatalf("expected selection changed command after moving right")
	}
	msg := cmd()
	selChanged, ok := msg.(mode.SelectionChangedMsg)
	if !ok {
		t.Fatalf("expected SelectionChangedMsg, got %T", msg)
	}
	if selChanged.Selection == nil || selChanged.Selection.Issue.ID != "tm-7" {
		t.Fatalf("expected selection tm-7 after moving right, got %#v", selChanged.Selection)
	}

	cmd = m.Update(testui.Press("down"))
	if cmd == nil {
		t.Fatalf("expected selection changed command after moving down")
	}
	msg = cmd()
	selChanged, ok = msg.(mode.SelectionChangedMsg)
	if !ok {
		t.Fatalf("expected SelectionChangedMsg, got %T", msg)
	}
	if selChanged.Selection == nil || selChanged.Selection.Issue.ID != "tm-8" {
		t.Fatalf("expected selection tm-8 after moving down, got %#v", selChanged.Selection)
	}

	cmd = m.Update(testui.Press("enter"))
	if cmd == nil {
		t.Fatalf("expected action request command on enter")
	}
	msg = cmd()
	action, ok := msg.(mode.ActionRequestMsg)
	if !ok {
		t.Fatalf("expected ActionRequestMsg, got %T", msg)
	}
	if action.Action != mode.ActionOpenDetail {
		t.Fatalf("expected action %q got %q", mode.ActionOpenDetail, action.Action)
	}
	if action.Selection == nil || action.Selection.Issue.ID != "tm-8" {
		t.Fatalf("expected the request to carry the selected issue tm-8, got %#v", action.Selection)
	}

	testui.AssertMatchesGoldenNormalized(t, []byte(m.View(0)), "model_navigation.golden")
}

func TestBoardModeUsesConfiguredBindings(t *testing.T) {
	t.Parallel()

	keys, err := config.ResolveKeyBindings(config.MergeKeyBindings(config.DefaultKeyBindings(), &config.KeyBindingOverride{
		Board: map[string][]string{
			config.BoardActionMoveLeft:   {"alt+a"},
			config.BoardActionMoveRight:  {"alt+d"},
			config.BoardActionMoveUp:     {"alt+w"},
			config.BoardActionMoveDown:   {"alt+s"},
			config.BoardActionOpenDetail: {"f2"},
			config.BoardActionReload:     {"f5"},
		},
	}))
	if err != nil {
		t.Fatalf("ResolveKeyBindings returned error: %v", err)
	}

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), keys)
	m.columns = []columnData{
		{title: sectionTitleReady, status: "open", issues: []domain.IssueSummary{{ID: "tm-1", Title: "Ready first", Priority: 1, Status: "open", Type: "task"}}, total: 1, exact: true},
		{title: sectionTitleInProgress, status: domain.StatusInProgress, issues: []domain.IssueSummary{{ID: "tm-7", Title: "Progress one", Priority: 2, Status: "in_progress", Type: "task"}, {ID: "tm-8", Title: "Progress two", Priority: 1, Status: "in_progress", Type: "bug"}}, total: 2, exact: true},
	}
	m.filterColumns()
	m.focusedColumn = 0
	m.selectedRow[0] = 0
	m.selectedRow[1] = 0
	m.SetSize(100, 24)

	cmd := m.Update(testui.Press("alt+d"))
	if cmd == nil {
		t.Fatal("expected selection change after configured move-right key")
	}

	cmd = m.Update(testui.Press("alt+s"))
	if cmd == nil {
		t.Fatal("expected selection change after configured move-down key")
	}
	msg := cmd()
	selChanged, ok := msg.(mode.SelectionChangedMsg)
	if !ok || selChanged.Selection == nil || selChanged.Selection.Issue.ID != "tm-8" {
		t.Fatalf("expected configured move-down to select tm-8, got %#v", msg)
	}

	cmd = m.Update(testui.Press("f2"))
	if cmd == nil {
		t.Fatal("expected action request from configured open key")
	}
	if action, ok := cmd().(mode.ActionRequestMsg); !ok || action.Action != mode.ActionOpenDetail {
		t.Fatalf("expected open detail action request, got %#v", cmd())
	}

	cmd = m.Update(testui.Press("f5"))
	if cmd == nil || !m.IsLoading() {
		t.Fatal("expected configured reload key to trigger board reload")
	}
}

// --- Auto-refresh anchor tests ---

func populatedModel(repo repository.Repository, keys config.ResolvedKeyBindings) *Model {
	m := newBoardModel(repo, keys)
	m.columns = []columnData{
		{title: sectionTitleReady, status: "open", issues: []domain.IssueSummary{{ID: "tm-1", Title: "Ready one"}}, total: 1, exact: true},
		{title: sectionTitleInProgress, status: domain.StatusInProgress, issues: []domain.IssueSummary{{ID: "tm-2", Title: "Progress one"}, {ID: "tm-3", Title: "Progress two"}}, total: 2, exact: true},
	}
	m.filterColumns()
	m.focusedColumn = 1
	m.selectedRow[0] = 0
	m.selectedRow[1] = 1
	return m
}

func feedAllResults(m *Model, readyExplain domain.ReadyExplainResult, inProgress []domain.IssueSummary, closed []domain.IssueSummary) {
	feedDashboardData(m, repository.DashboardData{
		ReadyExplain: readyExplain,
		InProgress:   inProgress,
		Closed:       closed,
		ClosedTotal:  len(closed),
	})
}

func TestBoardModeAutoRefreshPreservesFocusedIssueSelectionWhenPresent(t *testing.T) {
	t.Parallel()

	m := populatedModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))

	cmd := m.AutoRefresh()
	if cmd == nil {
		t.Fatalf("expected auto-refresh command")
	}

	feedAllResults(m,
		domain.ReadyExplainResult{
			Ready: []domain.IssueSummary{{ID: "tm-9", Title: "Ready refreshed"}},
		},
		[]domain.IssueSummary{
			{ID: "tm-8", Title: "Progress refreshed one"},
			{ID: "tm-3", Title: "Progress two still here"},
			{ID: "tm-10", Title: "Progress refreshed three"},
		},
		nil,
	)

	// After refresh: columns are [NotReady(0), Ready(1), InProgress(2), Done(3)].
	// tm-3 is in InProgress = column 2.
	if m.focusedColumn != 2 {
		t.Fatalf("expected focused column 2 (InProgress) to be restored via anchor, got %d", m.focusedColumn)
	}

	sel := m.currentSelection()
	if sel == nil || sel.Issue.ID != "tm-3" {
		t.Fatalf("expected preserved selected issue tm-3, got %#v", sel)
	}
}

func TestBoardModeAutoRefreshDeterministicFallbackWhenSelectedIssueDisappears(t *testing.T) {
	t.Parallel()

	m := populatedModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))

	cmd := m.AutoRefresh()
	if cmd == nil {
		t.Fatalf("expected auto-refresh command")
	}

	feedAllResults(m,
		domain.ReadyExplainResult{
			Ready: []domain.IssueSummary{{ID: "tm-11", Title: "Ready refreshed"}},
		},
		[]domain.IssueSummary{
			{ID: "tm-12", Title: "Progress replacement"},
		},
		nil,
	)

	// After refresh: columns are [NotReady(0), Ready(1), InProgress(2), Done(3)].
	// tm-3 (anchor issue) is gone. The anchor's prior focusedColumn was 1 (InProgress
	// in the 2-column model). Column 1 in the new 4-column model is Ready (has tm-11).
	// restoreFromAnchor clamps the prior focusedColumn (1) and selects it.
	if m.focusedColumn != 1 {
		t.Fatalf("expected fallback to clamped prior focused column 1 (Ready), got %d", m.focusedColumn)
	}
	sel := m.currentSelection()
	if sel == nil || sel.Issue.ID != "tm-11" {
		t.Fatalf("expected deterministic row-clamp fallback selection tm-11, got %#v", sel)
	}
}

func TestBoardModeManualReloadRemainsFullResetBehavior(t *testing.T) {
	t.Parallel()

	m := populatedModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))

	cmd := m.Update(testui.Press("alt+r"))
	if cmd == nil {
		t.Fatalf("expected manual reload command")
	}

	feedAllResults(m,
		domain.ReadyExplainResult{
			Ready: []domain.IssueSummary{{ID: "tm-21", Title: "Ready refreshed"}},
		},
		[]domain.IssueSummary{
			{ID: "tm-22", Title: "Progress refreshed"},
		},
		nil,
	)

	// Manual reload: focus settles to first available non-empty column.
	// Columns: [NotReady(empty,0), Ready(tm-21,1), InProgress(tm-22,2), Done(empty,3)]
	// First non-empty is col 1 (Ready, has tm-21).
	if m.focusedColumn != 1 {
		t.Fatalf("expected manual reload to reset focus to first non-empty column (Ready, col 1), got %d", m.focusedColumn)
	}
	sel := m.currentSelection()
	if sel == nil || sel.Issue.ID != "tm-21" {
		t.Fatalf("expected manual reload selection to be tm-21 (first issue in first non-empty col), got %#v", sel)
	}
}

// --- Per-column loading state ---

func TestBoardModePerColumnLoadingState(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	m.SetSize(200, 30)

	// Phase 1: initial loading state — all 4 columns are loading.
	if !m.IsLoading() {
		t.Fatal("expected IsLoading()=true before any results")
	}
	for i, col := range m.columns {
		if !col.loading {
			t.Errorf("expected column %d (%q) loading=true in cold start", i, col.title)
		}
	}
	// View must render 4-column layout with skeleton rows, not a full-screen loading message.
	view := m.View(0)
	for _, title := range []string{sectionTitleNotReady, sectionTitleReady, sectionTitleInProgress, sectionTitleDone} {
		if !strings.Contains(view, title) {
			t.Errorf("expected column title %q during cold-start, got: %s", title, view)
		}
	}
	if !strings.Contains(view, issuerow.SkeletonGlyph) {
		t.Fatalf("expected skeleton glyph %q during cold-start loading, got: %s", issuerow.SkeletonGlyph, view)
	}

	// Phase 2: dashboard result arrives — loading clears.
	feedDashboardData(m, repository.DashboardData{})

	if m.IsLoading() {
		t.Fatal("expected IsLoading()=false after dashboard result arrived")
	}
	for i, col := range m.columns {
		if col.loading {
			t.Errorf("expected column %d (%q) loading=false after composition", i, col.title)
		}
	}
}

// --- New tests ---

// TestBoardModeColdStartAllColumnsLoading verifies that after NewModel,
// all 4 columns have loading=true and IsLoading() returns true.
func TestBoardModeColdStartAllColumnsLoading(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))

	if !m.IsLoading() {
		t.Fatal("expected IsLoading()=true immediately after NewModel")
	}
	if len(m.columns) != 4 {
		t.Fatalf("expected 4 columns in cold start, got %d", len(m.columns))
	}
	for i, col := range m.columns {
		if !col.loading {
			t.Errorf("expected column %d (%q) loading=true in cold start", i, col.title)
		}
		if col.err != nil {
			t.Errorf("expected column %d (%q) err=nil in cold start, got: %v", i, col.title, col.err)
		}
		if len(col.issues) != 0 {
			t.Errorf("expected column %d (%q) empty in cold start, got %d issues", i, col.title, len(col.issues))
		}
	}
}

// TestBoardModeAtomicSwapAllColumnsAfterDashboard verifies that after the
// dashboard result arrives, all 4 columns have loading=false.
func TestBoardModeAtomicSwapAllColumnsAfterDashboard(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))

	feedDashboardData(m, repository.DashboardData{
		ReadyExplain: domain.ReadyExplainResult{
			Ready: []domain.IssueSummary{{ID: "tm-1", Title: "Ready one", Status: "open", Type: "task", Priority: 1}},
		},
		InProgress: []domain.IssueSummary{{ID: "tm-2", Title: "IP one", Status: "in_progress", Type: "task", Priority: 1}},
	})

	if m.IsLoading() {
		t.Fatal("expected IsLoading()=false after dashboard result arrived")
	}
	if len(m.columns) != 4 {
		t.Fatalf("expected 4 columns after composition, got %d", len(m.columns))
	}
	for i, col := range m.columns {
		if col.loading {
			t.Errorf("expected column %d (%q) loading=false after atomic swap", i, col.title)
		}
	}
}

// TestBoardModeKeyboardNavigationNoopWhenAllColumnsEmpty verifies that
// keyboard navigation during full cold-start (all columns empty) is a no-op
// and does not panic.
func TestBoardModeKeyboardNavigationNoopWhenAllColumnsEmpty(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	m.SetSize(200, 30)

	// All columns are in cold-start loading state with no issues.
	// Navigation key presses must not panic.
	keyTests := []tea.Msg{
		testui.Press("left"),
		testui.Press("right"),
		testui.Press("up"),
		testui.Press("down"),
		testui.Press("enter"),
	}

	for _, k := range keyTests {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("keyboard navigation panicked during cold-start: %v", r)
				}
			}()
			_ = m.Update(k)
		}()
	}

	if m.currentSelection() != nil {
		t.Fatalf("expected nil selection when all columns empty, got: %#v", m.currentSelection())
	}
}

// TestBoardModeRefreshKeepsStaleIssuesVisible verifies that on auto-refresh,
// columns with existing issues keep them visible while loading=true.
func TestBoardModeRefreshKeepsStaleIssuesVisible(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))

	// Seed the model with loaded data as if a prior load already completed.
	m.columns = []columnData{
		{title: sectionTitleNotReady, status: "open", issues: nil, loading: false},
		{title: sectionTitleReady, status: "open", issues: []domain.IssueSummary{{ID: "tm-1", Title: "Ready one"}}, loading: false, total: 1, exact: true},
		{title: sectionTitleInProgress, status: domain.StatusInProgress, issues: []domain.IssueSummary{{ID: "tm-2", Title: "IP one"}}, loading: false, total: 1, exact: true},
		{title: sectionTitleDone, status: domain.StatusClosed, issues: nil, loading: false},
	}
	m.filterColumns()

	// Trigger auto-refresh (marks columns loading while preserving issues).
	_ = m.AutoRefresh()

	// All columns must now be loading.
	if !m.IsLoading() {
		t.Fatal("expected IsLoading()=true during auto-refresh")
	}
	// Columns with prior issues must still have them visible (stale rendering).
	if len(m.columns[1].issues) == 0 {
		t.Errorf("expected Ready column to retain stale issues during refresh, got empty")
	}
	if !m.columns[1].loading {
		t.Errorf("expected Ready column loading=true during auto-refresh")
	}
	if len(m.columns[2].issues) == 0 {
		t.Errorf("expected InProgress column to retain stale issues during refresh, got empty")
	}
}

// --- sectionItemCapacity ---

func TestSectionItemCapacity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		height int
		want   int
	}{
		{height: 0, want: 20},  // safe default before first WindowSizeMsg
		{height: 1, want: 1},   // clamp: 1-4=-3, clamped to 1
		{height: 4, want: 1},   // clamp: 4-4=0, clamped to 1
		{height: 5, want: 1},   // 5-4=1
		{height: 24, want: 20}, // 24-4=20
		{height: 30, want: 26}, // 30-4=26
		{height: 34, want: 30}, // 34-4=30
	}

	for _, tc := range tests {
		m := &Model{height: tc.height}
		got := m.sectionItemCapacity()
		if got != tc.want {
			t.Errorf("sectionItemCapacity() with height=%d: got %d, want %d", tc.height, got, tc.want)
		}
	}
}

// --- slog warning capture ---

func TestBoardModeComposerWarningsEmittedToSlog(t *testing.T) {
	t.Parallel()

	// Capture slog output by using a custom handler.
	var capturedMessages []string
	handler := &captureHandler{capture: &capturedMessages}
	logger := slog.New(handler)

	m := NewModel(context.Background(), memoryrepo.New(fakes.FrozenClock()), logger, resolvedBoardKeys(t))

	// Feed empty dashboard result. No warnings expected from empty inputs.
	feedDashboardData(m, repository.DashboardData{})

	// With empty inputs no cardinality warning is expected.
	if len(capturedMessages) != 0 {
		t.Fatalf("expected no slog warnings for empty inputs, got %v", capturedMessages)
	}
}

// TestBoardModeWarningLogNoDuplicateComponentKey asserts that warning records
// emitted via compose contain exactly one "component" JSON key.
func TestBoardModeWarningLogNoDuplicateComponentKey(t *testing.T) {
	t.Parallel()

	// Use a real JSON handler writing to a buffer so we can inspect raw output.
	var buf bytes.Buffer
	jsonHandler := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})
	// Simulate what main.go does: attach component=dashboard to the parent logger.
	logger := slog.New(jsonHandler).With("component", "dashboard")

	m := NewModel(context.Background(), memoryrepo.New(fakes.FrozenClock()), logger, resolvedBoardKeys(t))

	// Build 501 ready issues — enough to exceed the 500-item cardinality threshold
	// and trigger a "cardinality threshold exceeded" warning from dashboard.Compose.
	ready := make([]domain.IssueSummary, 501)
	for i := range ready {
		ready[i] = domain.IssueSummary{ID: fmt.Sprintf("tm-%d", i+1), Title: fmt.Sprintf("Issue %d", i+1)}
	}

	feedDashboardData(m, repository.DashboardData{
		ReadyExplain: domain.ReadyExplainResult{Ready: ready},
	})

	output := buf.String()
	if output == "" {
		t.Fatal("expected at least one slog warning record, got empty output")
	}

	// Count occurrences of `"component":` in each JSON line.
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		count := strings.Count(line, `"component":`)
		if count != 1 {
			t.Errorf("expected exactly 1 occurrence of \"component\": in log line, got %d\nline: %s", count, line)
		}
	}
}

// TestBoardModeLogCarriesComponentBoard asserts that warning records emitted by
// the board model carry component=board.
func TestBoardModeLogCarriesComponentBoard(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	jsonHandler := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})
	rootLogger := slog.New(jsonHandler)
	boardLogger := rootLogger.With("component", "board")

	m := NewModel(context.Background(), memoryrepo.New(fakes.FrozenClock()), boardLogger, resolvedBoardKeys(t))

	// 501 ready issues exceeds the 500-item cardinality threshold.
	ready := make([]domain.IssueSummary, 501)
	for i := range ready {
		ready[i] = domain.IssueSummary{ID: fmt.Sprintf("tm-%d", i+1), Title: fmt.Sprintf("Issue %d", i+1)}
	}

	feedDashboardData(m, repository.DashboardData{
		ReadyExplain: domain.ReadyExplainResult{Ready: ready},
	})

	output := buf.String()
	if output == "" {
		t.Fatal("expected at least one slog warning record, got empty output")
	}

	// Every emitted record must carry exactly one "component" key with value "board".
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		count := strings.Count(line, `"component":`)
		if count != 1 {
			t.Errorf("expected exactly 1 \"component\" key, got %d\nline: %s", count, line)
		}
		if !strings.Contains(line, `"component":"board"`) {
			t.Errorf("expected component=board in log line, got:\n%s", line)
		}
	}
}

// captureHandler is a minimal slog.Handler that captures log messages for assertions.
type captureHandler struct {
	capture *[]string
}

func (h *captureHandler) Enabled(_ context.Context, _ slog.Level) bool { return true }
func (h *captureHandler) Handle(_ context.Context, record slog.Record) error {
	*h.capture = append(*h.capture, record.Message)
	return nil
}
func (h *captureHandler) WithAttrs(_ []slog.Attr) slog.Handler { return h }
func (h *captureHandler) WithGroup(_ string) slog.Handler      { return h }

// --- layout goldens ---

func TestBoardModeDashboardLayoutGoldensAcrossWidths(t *testing.T) {
	t.Parallel()

	// Ages straddle both marker thresholds in Ready and In Progress, and only
	// the 1-week one in Not Ready. Done reuses the In Progress slice and must
	// draw no marker: its order is the backend's close date, not UpdatedAt.
	now := time.Date(2026, 9, 11, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	readyExplain := domain.ReadyExplainResult{
		Ready: []domain.IssueSummary{
			{ID: "tm-1", Title: "Ready fix login prompt", Priority: 1, Status: "open", Type: "task", UpdatedAt: ago(2 * time.Hour)},
			{ID: "tm-5", Title: "Ready improve docs outline", Priority: 2, Status: "open", Type: "task", UpdatedAt: ago(3 * 24 * time.Hour)},
			{ID: "tm-6", Title: "Ready triage inbox", Priority: 2, Status: "open", Type: "chore", UpdatedAt: ago(30 * 24 * time.Hour)},
		},
		Blocked: []domain.BlockedIssueView{
			{Issue: domain.IssueSummary{ID: "tm-3", Title: "Blocked: API contract pending", Priority: 0, Status: "blocked", Type: "bug", UpdatedAt: ago(10 * 24 * time.Hour)}},
			{Issue: domain.IssueSummary{ID: "tm-9", Title: "Blocked: migration sequencing", Priority: 1, Status: "blocked", Type: "task", UpdatedAt: ago(1 * time.Hour)}},
		},
	}
	inProgress := []domain.IssueSummary{
		{ID: "tm-2", Title: "Implement board keyboard shortcuts", Priority: 1, Status: "in_progress", Type: "feature", UpdatedAt: ago(5 * time.Hour)},
		{ID: "tm-7", Title: "Wire detail reload behavior", Priority: 1, Status: "in_progress", Type: "task", UpdatedAt: ago(26 * time.Hour)},
		{ID: "tm-8", Title: "Polish header help copy", Priority: 2, Status: "in_progress", Type: "docs", UpdatedAt: ago(20 * 24 * time.Hour)},
	}

	tests := []struct {
		name     string
		width    int
		height   int
		golden   string
		mustShow []string
		minMeta  int
	}{
		{name: "w80", width: 80, height: 28, golden: "model_layout_w80.golden", mustShow: []string{sectionTitleNotReady, sectionTitleReady, "tm-1"}, minMeta: 4},
		{name: "w120", width: 120, height: 30, golden: "model_layout_w120.golden", mustShow: []string{sectionTitleNotReady, sectionTitleInProgress, "tm-1", "tm-3"}, minMeta: 6},
		{name: "w180", width: 180, height: 34, golden: "model_layout_w180.golden", mustShow: []string{sectionTitleNotReady, sectionTitleDone, "tm-1", "tm-2", "tm-3"}, minMeta: 8},
	}

	data := repository.DashboardData{
		ReadyExplain: readyExplain,
		InProgress:   inProgress,
		Closed:       inProgress, // use same slice to match original golden
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
			m.now = func() time.Time { return now }
			m.SetSize(tc.width, tc.height)
			_ = m.Update(dashboardLoadedMsg{data: data})

			view := testui.Downsample(m.View(0))
			for _, snippet := range tc.mustShow {
				if !strings.Contains(view, snippet) {
					t.Fatalf("expected view to contain %q\nview:\n%s", snippet, view)
				}
			}
			testui.AssertMatchesGoldenNormalized(t, []byte(view), tc.golden)
			assertCompactIssueRows(t, view, tc.minMeta)
		})
	}
}

// TestBoardModeStoredBlockedNoDependencyVisibleInNotReadyColumn is the regression
// test for this scenario: an issue with status=blocked and no dependency
// blocker must appear in the Not Ready column.
func TestBoardModeStoredBlockedNoDependencyVisibleInNotReadyColumn(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	m.SetSize(200, 30)

	data := repository.DashboardData{
		ReadyExplain: domain.ReadyExplainResult{
			Ready: []domain.IssueSummary{
				{ID: "bwf-1", Title: "Seed fixture root task", Status: "open", Type: "task", Priority: 1},
			},
			Blocked: []domain.BlockedIssueView{
				// bwf-2 is dep-blocked (bwf-1 blocks bwf-2) — it should appear in Not Ready exactly once.
				{Issue: domain.IssueSummary{ID: "bwf-2", Title: "Blocked bug for fixture", Status: "blocked", Type: "bug", Priority: 0}},
			},
		},
		Blocked: []domain.IssueSummary{
			// bwf-5: stored-blocked with no dependency — must appear in Not Ready.
			{ID: "bwf-5", Title: "Stored-blocked task with no dependency", Status: "blocked", Type: "task", Priority: 2},
			// bwf-2: also in ReadyExplain.Blocked above — must appear only once after dedup.
			{ID: "bwf-2", Title: "Blocked bug for fixture", Status: "blocked", Type: "bug", Priority: 0},
		},
	}
	feedDashboardData(m, data)

	if m.IsLoading() {
		t.Fatal("expected IsLoading()=false after dashboard result")
	}
	if len(m.columns) != 4 {
		t.Fatalf("expected 4 columns, got %d", len(m.columns))
	}

	notReady := m.columns[0]
	if notReady.title != sectionTitleNotReady {
		t.Fatalf("expected column 0 to be Not Ready, got %q", notReady.title)
	}

	// AC 1: bwf-5 (stored-blocked, no dependency) must appear in Not Ready.
	bwf5Found := false
	for _, issue := range notReady.issues {
		if issue.ID == "bwf-5" {
			bwf5Found = true
			break
		}
	}
	if !bwf5Found {
		t.Errorf("bwf-5 (stored-blocked, no dep) not found in Not Ready column; got IDs: %v",
			issueIDs(notReady.issues))
	}

	// AC 2: bwf-2 appears exactly once (dedup between dep-blocked and stored-blocked).
	bwf2Count := 0
	for _, issue := range notReady.issues {
		if issue.ID == "bwf-2" {
			bwf2Count++
		}
	}
	if bwf2Count != 1 {
		t.Errorf("bwf-2 should appear exactly once in Not Ready (dedup), got %d; IDs: %v",
			bwf2Count, issueIDs(notReady.issues))
	}

	// AC 3: Not Ready total matches actual count (bwf-2 + bwf-5 = 2).
	wantTotal := 2
	if notReady.total != wantTotal {
		t.Errorf("Not Ready total = %d, want %d", notReady.total, wantTotal)
	}

	// AC 4: Ready column has bwf-1, In Progress / Done are empty.
	ready := m.columns[1]
	if len(ready.issues) != 1 || ready.issues[0].ID != "bwf-1" {
		t.Errorf("Ready column: expected [bwf-1], got %v", issueIDs(ready.issues))
	}
	if len(m.columns[2].issues) != 0 {
		t.Errorf("In Progress column: expected empty, got %v", issueIDs(m.columns[2].issues))
	}
	if len(m.columns[3].issues) != 0 {
		t.Errorf("Done column: expected empty, got %v", issueIDs(m.columns[3].issues))
	}
}

// issueIDs is a test helper that extracts IDs from a slice of IssueSummary.
func issueIDs(issues []domain.IssueSummary) []string {
	ids := make([]string, len(issues))
	for i, s := range issues {
		ids[i] = s.ID
	}
	return ids
}

func assertCompactIssueRows(t *testing.T, view string, minIssueMetaLines int) {
	t.Helper()

	lines := strings.Split(view, "\n")
	issueRows := 0
	for _, line := range lines {
		issueRows += strings.Count(line, " P0 ")
		issueRows += strings.Count(line, " P1 ")
		issueRows += strings.Count(line, " P2 ")
		issueRows += strings.Count(line, " P3 ")
	}

	if issueRows < minIssueMetaLines {
		t.Fatalf("expected at least %d rendered issue rows, got %d\nview:\n%s", minIssueMetaLines, issueRows, view)
	}

	for _, forbidden := range []string{"Title:", "Description:", "Assignee:", "Labels:"} {
		if strings.Contains(view, forbidden) {
			t.Fatalf("expected board layout to keep compact issue rows without detail-field chrome %q\nview:\n%s", forbidden, view)
		}
	}
}

// --- AC: reload and auto-refresh dispatch a Dashboard call with a ClosedLimit ---

// TestStartReload_PassesClosedLimit verifies that startReload builds
// DashboardOptions with a positive ClosedLimit (the section item capacity) and
// dispatches exactly one Dashboard call, for both the full-reset reload mode
// and the background auto mode.
func TestStartReload_PassesClosedLimit(t *testing.T) {
	t.Parallel()

	for _, mode := range []mode.RefreshMode{mode.RefreshReload, mode.RefreshAuto} {
		stub := newDashboardStub(repository.DashboardData{})
		m := newBoardModel(stub, resolvedBoardKeys(t))

		cmd := m.startReload(mode)
		if cmd == nil {
			t.Fatalf("startReload(%v) must return a non-nil command", mode)
		}
		// Execute the command so it calls stub.Dashboard.
		_ = cmd()

		opts := stub.capturedOpts()
		if len(opts) != 1 {
			t.Fatalf("startReload(%v): expected exactly 1 Dashboard call, got %d", mode, len(opts))
		}
		if opts[0].ClosedLimit <= 0 {
			t.Errorf("startReload(%v): expected positive ClosedLimit, got %d", mode, opts[0].ClosedLimit)
		}
	}
}

// --- Scroll-window tests ---

// TestBoardModeScrollWindowAdvancesWithSelection verifies that pressing j×30
// on a column with 80 rows (height=26, sectionItemCapacity=22 lines, eleven
// two-line issues) advances the selection to row 30 and moves ScrollOffset so
// the selection stays within the visible window.
func TestBoardModeScrollWindowAdvancesWithSelection(t *testing.T) {
	t.Parallel()

	keys := resolvedBoardKeys(t)
	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), keys)

	// Synthesize 80 Ready issues.
	const rowCount = 80
	issues := make([]domain.IssueSummary, rowCount)
	for i := range issues {
		issues[i] = domain.IssueSummary{
			ID:    fmt.Sprintf("tm-r%d", i),
			Title: fmt.Sprintf("Ready issue %d", i),
		}
	}
	m.columns = []columnData{
		{title: sectionTitleReady, status: "open", issues: issues, total: rowCount, exact: true},
	}
	m.filterColumns()
	m.focusedColumn = 0
	m.selectedRow[0] = 0
	m.scrollOffset[0] = 0
	m.SetSize(120, 26) // sectionItemCapacity = 26-4 = 22

	capacity := issueCapacity(m) // 11

	// Press j 30 times.
	const steps = 30
	for i := 0; i < steps; i++ {
		_ = m.Update(testui.Press("down"))
	}

	sel := m.selectedRow[0]
	if sel != steps {
		t.Errorf("expected selected row %d after %d j presses, got %d", steps, steps, sel)
	}

	offset := m.scrollOffset[0]
	// Selection must be within the visible window.
	if sel < offset || sel >= offset+capacity {
		t.Errorf("selection %d not in window [%d, %d)", sel, offset, offset+capacity)
	}

	// Offset must have advanced (it can't stay at 0 when sel=30 and window=11),
	// and only as far as it had to: the selection is the last issue drawn.
	if offset != sel-capacity+1 {
		t.Errorf("expected scroll offset %d with sel=%d window=%d, got %d", sel-capacity+1, sel, capacity, offset)
	}
	assertSelectionDrawn(t, m)
}

// TestBoardModeScrollWindowRendererSlicesRows verifies that the board renderer
// slices the row list to the scroll window: the header keeps the plain total
// and the bottom border counts the issues above and below the window.
func TestBoardModeScrollWindowRendererSlicesRows(t *testing.T) {
	t.Parallel()

	keys := resolvedBoardKeys(t)
	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), keys)

	const rowCount = 80
	issues := make([]domain.IssueSummary, rowCount)
	for i := range issues {
		issues[i] = domain.IssueSummary{
			ID:    fmt.Sprintf("tm-r%d", i),
			Title: fmt.Sprintf("Ready issue %d", i),
		}
	}
	m.columns = []columnData{
		{title: sectionTitleReady, status: "open", issues: issues, total: rowCount, exact: true},
	}
	m.filterColumns()
	m.focusedColumn = 0
	m.selectedRow[0] = 30
	m.scrollOffset[0] = 20 // window shows rows 20..30

	m.SetSize(120, 26) // capacity = 22 lines, eleven two-line issues

	view := m.View(0)
	plain := testui.Plain(view)

	// The header counts all 80; the 20 above and the 49 below the window
	// of rows 20..30 are on the bottom border.
	if !strings.Contains(plain, "─ 80 ─╮") || !strings.Contains(plain, "─ 20 earlier · 49 more ─╯") {
		t.Errorf("expected the total 80 in the header and '20 earlier · 49 more' on the bottom border, got:\n%s", plain)
	}

	// Row tm-r20 should be visible (start of window).
	if !strings.Contains(view, "r20") {
		t.Errorf("expected tm-r20 to be visible at scroll offset 20, got:\n%s", view)
	}

	// Row tm-r0 should NOT be visible (before window).
	if strings.Contains(plain, "Ready issue 0") {
		t.Errorf("expected row 0 to be hidden at scroll offset 20, got:\n%s", plain)
	}

	// Row tm-r31 should NOT be visible (after window).
	if strings.Contains(plain, "Ready issue 31") {
		t.Errorf("expected row 31 to be below the window, got:\n%s", plain)
	}
	assertSelectionDrawn(t, m)
}

// TestBoardModeScrollTeatestChevronVisible exercises the full EnsureVisible +
// renderer path end-to-end: Init triggers a real Dashboard load from an
// in-memory repo, then 30 j keypresses are applied synchronously via
// ApplyControllerKeySequence, and the final View output is asserted to draw
// both lines of the selected row behind the selection gutter — proving the
// selected row is in the visible window.
func TestBoardModeScrollTeatestChevronVisible(t *testing.T) {
	t.Parallel()

	// Seed the memory repo with 80 ready issues so Init loads them.
	repo := memoryrepo.New(fakes.FrozenClock())
	const rowCount = 80
	for i := 0; i < rowCount; i++ {
		repo.Seed(memoryrepo.Issue{
			ID:     fmt.Sprintf("tm-ready%02d", i),
			Title:  fmt.Sprintf("Ready issue %02d", i),
			Status: "open",
			Type:   "task",
		})
	}

	m := newBoardModel(repo, resolvedBoardKeys(t))
	m.SetSize(120, 26)

	// InitializeController runs Init and drains all resulting commands
	// synchronously. For the memory repo this resolves the Dashboard load
	// entirely before any keypress is applied.
	ctrl := testui.InitializeController(m)

	// Board must have loaded all 80 issues: IsLoading() must be false and at
	// least one Ready row visible.
	bm, ok := ctrl.(*Model)
	if !ok {
		t.Fatalf("expected *Model after InitializeController, got %T", ctrl)
	}
	if bm.IsLoading() {
		t.Fatal("board is still loading after InitializeController — memory repo must resolve synchronously")
	}

	// Apply a WindowSizeMsg so sectionItemCapacity is set.
	_ = bm.Update(tea.WindowSizeMsg{Width: 120, Height: 26})

	// Apply 30 j (down) keypresses synchronously.
	const steps = 30
	keys := make([]tea.KeyPressMsg, steps)
	for i := range keys {
		keys[i] = testui.Press("down")
	}
	final := testui.ApplyControllerKeySequence(bm, keys...)
	finalBoard, ok := final.(*Model)
	if !ok {
		t.Fatalf("expected *Model after ApplyControllerKeySequence, got %T", final)
	}

	// Selection index must equal exactly steps (board clamps at len-1, 30 < 80).
	sel := finalBoard.selectedRow[finalBoard.focusedColumn]
	if sel != steps {
		t.Errorf("expected selected row index %d after %d j presses, got %d", steps, steps, sel)
	}

	// Scroll offset must have advanced so the selection stays in the window.
	offset := finalBoard.scrollOffset[finalBoard.focusedColumn]
	capacity := issueCapacity(finalBoard)
	if sel < offset || sel >= offset+capacity {
		t.Errorf("selection %d not in visible window [%d, %d)", sel, offset, offset+capacity)
	}
	if offset == 0 {
		t.Errorf("expected scroll offset > 0 after selection moved past viewport, got 0")
	}

	// The rendered view must draw the selected row, gutter and both lines.
	assertSelectionDrawn(t, finalBoard)
}

// --- Done column load-more tests ---

// makeClosedIssues returns n synthesised closed IssueSummary values.
func makeClosedIssues(n int) []domain.IssueSummary {
	issues := make([]domain.IssueSummary, n)
	for i := range issues {
		issues[i] = domain.IssueSummary{
			ID:    fmt.Sprintf("closed-%d", i),
			Title: fmt.Sprintf("Closed issue %d", i),
		}
	}
	return issues
}

// TestDoneLoadMore_DispatchesOnThreshold verifies that pressing j while the
// cursor in the Done column is within loadMoreThreshold rows of the loaded
// end dispatches exactly one loadMoreClosedCmd with the correct ClosedOffset
// and ClosedLimit.
//
// Setup: doneClosedTotal=736, 35 issues loaded, cursor at row 31 → remaining=4 < 5.
func TestDoneLoadMore_DispatchesOnThreshold(t *testing.T) {
	t.Parallel()

	stub := newDashboardStub(repository.DashboardData{})
	m := newBoardModel(stub, resolvedBoardKeys(t))
	m.SetSize(120, 26) // sectionItemCapacity = 22; closedPageSize = max(44,50) = 50

	// Pre-populate the 4 fixed columns; Done has 35 loaded issues.
	const loaded = 35
	closedIssues := makeClosedIssues(loaded)
	m.columns = []columnData{
		{title: sectionTitleNotReady, status: "open"},
		{title: sectionTitleReady, status: "open"},
		{title: sectionTitleInProgress, status: domain.StatusInProgress},
		{title: sectionTitleDone, status: domain.StatusClosed, issues: closedIssues, total: 736, exact: false},
	}
	m.filterColumns()

	// Initialise load-more state as if compose() already ran.
	m.doneLoadedCount = loaded
	m.doneClosedTotal = 736

	// Focus Done column; place cursor at row 31 (remaining = 35-31 = 4 < 5).
	m.focusedColumn = doneColumnIndex
	m.selectedRow[doneColumnIndex] = 31

	// Press j: cursor moves to row 32 (remaining = 35-32 = 3 < 5 → still triggers).
	// The threshold check fires because remaining < loadMoreThreshold.
	cmd := m.Update(testui.Press("down"))
	if cmd == nil {
		t.Fatal("expected non-nil Cmd after j press near Done column end")
	}

	// Execute the cmd batch; exactly one Dashboard call must have been issued
	// (the load-more dispatch). The selectionChangedCmd returns a tea.Msg in
	// the same batch; only the Dashboard call touches the stub.
	//
	// Drain the cmd: if it is a BatchMsg, execute each sub-cmd.
	switch c := cmd().(type) {
	case tea.BatchMsg:
		for _, sub := range c {
			if sub != nil {
				_ = sub()
			}
		}
	default:
		// Single cmd already executed by cmd() above.
	}

	// After execution the in-flight guard must be set.
	if !m.doneLoadInFlight {
		t.Error("expected doneLoadInFlight=true after dispatching load-more")
	}

	opts := stub.capturedOpts()
	if len(opts) != 1 {
		t.Fatalf("expected exactly 1 Dashboard call from load-more dispatch, got %d: %v", len(opts), opts)
	}
	if opts[0].ClosedOffset != loaded {
		t.Errorf("expected ClosedOffset=%d, got %d", loaded, opts[0].ClosedOffset)
	}
	// Literal, not m.closedPageSize(): comparing the captured value against the
	// same call that produced it passes for any page size, including a broken
	// one. At SetSize(120, 26) the page size is max(2*22, 50) = 50.
	const wantLimit = 50
	if opts[0].ClosedLimit != wantLimit {
		t.Errorf("expected ClosedLimit=%d, got %d", wantLimit, opts[0].ClosedLimit)
	}
}

// TestDoneLoadMore_ThresholdBoundary pins the exact cursor distance at which
// background paging starts. The threshold is a tunable constant, and the tests
// around it exercise remaining=3 and the everything-loaded case, so it could
// drift either way undetected: down to 1, which stalls visibly at the end of
// the Done column, or up to 30, which pages the backend continuously.
//
// The distances below are literal on purpose. Deriving them from
// loadMoreThreshold would make the table move with the constant and assert
// nothing about its value — the same tautology that let the constant drift in
// the first place. Retuning the trigger is expected to fail this test: update
// the numbers deliberately.
func TestDoneLoadMore_ThresholdBoundary(t *testing.T) {
	t.Parallel()

	if loadMoreThreshold != 5 {
		t.Fatalf("loadMoreThreshold = %d, but this test's distances are written for 5", loadMoreThreshold)
	}

	// The rule is `remaining >= loadMoreThreshold` returns nil, so 5 is the
	// last distance that does not page and 4 is the first that does.
	cases := []struct {
		name         string
		remaining    int
		wantDispatch bool
	}{
		{"six rows from the end", 6, false},
		{"five rows from the end", 5, false},
		{"four rows from the end", 4, true},
		{"cursor on the last loaded row", 0, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			stub := newDashboardStub(repository.DashboardData{})
			m := newBoardModel(stub, resolvedBoardKeys(t))
			m.SetSize(120, 26)

			const loaded = 35
			m.columns = []columnData{
				{title: sectionTitleNotReady, status: "open"},
				{title: sectionTitleReady, status: "open"},
				{title: sectionTitleInProgress, status: domain.StatusInProgress},
				{title: sectionTitleDone, status: domain.StatusClosed, issues: makeClosedIssues(loaded), total: 736, exact: false},
			}
			m.filterColumns()
			m.doneLoadedCount = loaded
			m.doneClosedTotal = 736
			m.focusedColumn = doneColumnIndex
			m.selectedRow[doneColumnIndex] = loaded - tc.remaining

			cmd := m.maybeLoadMoreClosed()

			if tc.wantDispatch && cmd == nil {
				t.Fatalf("remaining=%d dispatched no load-more, want one", tc.remaining)
			}
			if !tc.wantDispatch && cmd != nil {
				t.Fatalf("remaining=%d dispatched a load-more, want none", tc.remaining)
			}
			if m.doneLoadInFlight != tc.wantDispatch {
				t.Fatalf("doneLoadInFlight = %v at remaining=%d, want %v", m.doneLoadInFlight, tc.remaining, tc.wantDispatch)
			}
		})
	}
}

// TestDoneLoadMore_NoDispatchAtSliceEnd verifies that no load-more is dispatched
// when doneLoadedCount==doneClosedTotal (all pages already loaded).
func TestDoneLoadMore_NoDispatchAtSliceEnd(t *testing.T) {
	t.Parallel()

	stub := newDashboardStub(repository.DashboardData{})
	m := newBoardModel(stub, resolvedBoardKeys(t))
	m.SetSize(120, 26)

	const total = 35
	closedIssues := makeClosedIssues(total)
	m.columns = []columnData{
		{title: sectionTitleNotReady, status: "open"},
		{title: sectionTitleReady, status: "open"},
		{title: sectionTitleInProgress, status: domain.StatusInProgress},
		{title: sectionTitleDone, status: domain.StatusClosed, issues: closedIssues, total: total, exact: true},
	}
	m.filterColumns()

	// All issues loaded: doneLoadedCount == doneClosedTotal.
	m.doneLoadedCount = total
	m.doneClosedTotal = total

	// Place cursor near the very end.
	m.focusedColumn = doneColumnIndex
	m.selectedRow[doneColumnIndex] = total - 2

	// Press j: cursor advances to total-1. No load-more should fire.
	cmd := m.Update(testui.Press("down"))

	// Execute any cmd to drain sub-commands.
	if cmd != nil {
		switch c := cmd().(type) {
		case tea.BatchMsg:
			for _, sub := range c {
				if sub != nil {
					_ = sub()
				}
			}
		}
	}

	opts := stub.capturedOpts()
	if len(opts) != 0 {
		t.Fatalf("expected 0 Dashboard calls when all issues loaded, got %d: %v", len(opts), opts)
	}
	if m.doneLoadInFlight {
		t.Error("expected doneLoadInFlight=false when all issues are loaded")
	}
}

// TestDoneLoadMore_MergesIncomingPage verifies that feeding a
// loadMoreClosedDoneMsg with 50 new issues into a model that already has 35
// Done issues produces a merged Done column with 85 issues, doneLoadedCount=85,
// and doneLoadInFlight=false.
func TestDoneLoadMore_MergesIncomingPage(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	m.SetSize(120, 26)

	const priorCount = 35
	const incomingCount = 50

	priorIssues := makeClosedIssues(priorCount)
	m.columns = []columnData{
		{title: sectionTitleNotReady, status: "open"},
		{title: sectionTitleReady, status: "open"},
		{title: sectionTitleInProgress, status: domain.StatusInProgress},
		{title: sectionTitleDone, status: domain.StatusClosed, issues: priorIssues, total: 736, exact: false},
	}
	m.filterColumns()
	m.doneLoadedCount = priorCount
	m.doneClosedTotal = 736
	m.doneLoadInFlight = true // simulates the in-flight state before response arrives

	// Build the incoming page with IDs that don't overlap the prior slice.
	incomingIssues := make([]domain.IssueSummary, incomingCount)
	for i := range incomingIssues {
		incomingIssues[i] = domain.IssueSummary{
			ID:    fmt.Sprintf("incoming-%d", i),
			Title: fmt.Sprintf("Incoming closed %d", i),
		}
	}

	// Feed the load-more response. offset is the ClosedOffset the page was
	// requested at; it has to match doneLoadedCount or the page is treated as
	// superseded by a reload and dropped.
	_ = m.Update(loadMoreClosedDoneMsg{
		offset: priorCount,
		data: repository.DashboardData{
			Closed:      incomingIssues,
			ClosedTotal: 736,
		},
	})

	// AC 1: Done column must have prior+incoming (no ID overlap → 35+50=85).
	wantCount := priorCount + incomingCount
	gotCount := len(m.columns[doneColumnIndex].issues)
	if gotCount != wantCount {
		t.Errorf("expected Done.Issues count=%d after merge, got %d", wantCount, gotCount)
	}

	// AC 2: doneLoadedCount must match the merged slice length.
	if m.doneLoadedCount != wantCount {
		t.Errorf("expected doneLoadedCount=%d, got %d", wantCount, m.doneLoadedCount)
	}

	// AC 3: in-flight guard must be cleared.
	if m.doneLoadInFlight {
		t.Error("expected doneLoadInFlight=false after load-more response processed")
	}
}

// --- Done column load-more reset tests ---

// TestDoneLoadMore_ManualReloadResetsToPage1 verifies that pressing r (manual
// reload) while doneLoadedCount=85 resets the state and dispatches a Dashboard
// call with ClosedOffset=0 and ClosedLimit=sectionItemCapacity(). After the
// resulting dashboard response arrives, doneLoadedCount reflects only the new
// page (not the stale 85).
//
// Audit note: the r key handler calls startReload(mode.RefreshReload) which
// already resets doneLoadedCount=0 and doneLoadInFlight=false. This test is
// the explicit regression guard for that path.
func TestDoneLoadMore_ManualReloadResetsToPage1(t *testing.T) {
	t.Parallel()

	// Return a fresh page of 20 closed issues on reload so we can verify
	// doneLoadedCount is set from the new page, not the stale 85.
	const freshPageSize = 20
	freshClosed := makeClosedIssues(freshPageSize)
	stub := newDashboardStub(repository.DashboardData{
		Closed:      freshClosed,
		ClosedTotal: 736,
	},
	)

	m := newBoardModel(stub, resolvedBoardKeys(t))
	// height=23 → sectionItemCapacity()=20.
	m.SetSize(120, 23)

	// Arrange: 85 Done issues loaded (as if two load-more pages have been fetched).
	const staleLoaded = 85
	staleClosed := makeClosedIssues(staleLoaded)
	m.columns = []columnData{
		{title: sectionTitleNotReady, status: "open"},
		{title: sectionTitleReady, status: "open"},
		{title: sectionTitleInProgress, status: domain.StatusInProgress},
		{title: sectionTitleDone, status: domain.StatusClosed, issues: staleClosed, total: 736, exact: false},
	}
	m.filterColumns()
	m.doneLoadedCount = staleLoaded
	m.doneClosedTotal = 736
	m.doneLoadInFlight = false
	m.focusedColumn = doneColumnIndex
	m.selectedRow[doneColumnIndex] = 50

	// AC: pressing r dispatches a reload command.
	cmd := m.Update(testui.Press("alt+r"))
	if cmd == nil {
		t.Fatal("expected non-nil Cmd after r press (manual reload)")
	}

	// AC: doneLoadedCount must be reset to 0 immediately after the key is handled
	// (startReload resets before the cmd runs).
	if m.doneLoadedCount != 0 {
		t.Errorf("expected doneLoadedCount=0 immediately after r press, got %d", m.doneLoadedCount)
	}
	if m.doneLoadInFlight {
		t.Error("expected doneLoadInFlight=false immediately after r press (reset by startReload)")
	}

	// Execute the command to call stub.Dashboard and capture opts.
	msg := cmd()

	// The reload cmd returns a dashboardLoadedMsg. Feed it back into the model.
	loaded, ok := msg.(dashboardLoadedMsg)
	if !ok {
		t.Fatalf("expected dashboardLoadedMsg from reload cmd, got %T", msg)
	}

	opts := stub.capturedOpts()
	if len(opts) != 1 {
		t.Fatalf("expected exactly 1 Dashboard call from manual reload, got %d: %v", len(opts), opts)
	}

	// AC: ClosedOffset=0 (page-1 reset).
	if opts[0].ClosedOffset != 0 {
		t.Errorf("expected ClosedOffset=0 on reload, got %d", opts[0].ClosedOffset)
	}
	// AC: ClosedLimit=sectionItemCapacity() (not the load-more page size).
	wantLimit := m.sectionItemCapacity()
	if opts[0].ClosedLimit != wantLimit {
		t.Errorf("expected ClosedLimit=%d on reload, got %d", wantLimit, opts[0].ClosedLimit)
	}

	// Feed the dashboard result back so compose() runs and sets doneLoadedCount.
	_ = m.Update(loaded)

	// AC: doneLoadedCount must equal the new page size (freshPageSize), not staleLoaded.
	if m.doneLoadedCount != freshPageSize {
		t.Errorf("expected doneLoadedCount=%d after reload response, got %d", freshPageSize, m.doneLoadedCount)
	}
}

// TestDoneLoadMore_AutoRefreshKeepsThePagedDepth pins that a refresh the
// operator did not ask for — the store changed, the tick fired, the terminal
// regained focus — reads Done as deep as it is paged and leaves the cursor on
// its issue. The reload key is the one that returns to page 1
// (TestDoneLoadMore_ManualReloadResetsToPage1).
//
// It drives board.AutoRefresh() directly: that is the method the app shell
// calls for all three triggers.
func TestDoneLoadMore_AutoRefreshKeepsThePagedDepth(t *testing.T) {
	t.Parallel()

	const loaded = 85
	closed := makeClosedIssues(loaded)
	stub := newDashboardStub(repository.DashboardData{
		Closed:      closed,
		ClosedTotal: 736,
	},
	)

	m := newBoardModel(stub, resolvedBoardKeys(t))
	// height=23 → sectionItemCapacity()=20.
	m.SetSize(120, 23)

	// Arrange: 85 Done issues loaded (deep into pagination), the cursor on row 50.
	m.columns = []columnData{
		{title: sectionTitleNotReady, status: "open"},
		{title: sectionTitleReady, status: "open"},
		{title: sectionTitleInProgress, status: domain.StatusInProgress},
		{title: sectionTitleDone, status: domain.StatusClosed, issues: closed, total: 736, exact: false},
	}
	m.filterColumns()
	m.doneLoadedCount = loaded
	m.doneClosedTotal = 736
	m.focusedColumn = doneColumnIndex
	m.selectedRow[doneColumnIndex] = 50
	selectedID := closed[50].ID

	cmd := m.AutoRefresh()
	if cmd == nil {
		t.Fatal("expected non-nil Cmd from AutoRefresh()")
	}
	msg := cmd()

	opts := stub.capturedOpts()
	if len(opts) != 1 {
		t.Fatalf("expected exactly 1 Dashboard call from AutoRefresh, got %d: %v", len(opts), opts)
	}
	if opts[0].ClosedOffset != 0 {
		t.Errorf("expected ClosedOffset=0 on auto refresh, got %d", opts[0].ClosedOffset)
	}
	if opts[0].ClosedLimit != loaded {
		t.Errorf("ClosedLimit = %d on auto refresh, want the %d rows already paged in", opts[0].ClosedLimit, loaded)
	}

	dashboard, ok := msg.(dashboardLoadedMsg)
	if !ok {
		t.Fatalf("expected dashboardLoadedMsg from AutoRefresh cmd, got %T", msg)
	}
	_ = m.Update(dashboard)

	if m.doneLoadedCount != loaded {
		t.Errorf("doneLoadedCount = %d after the refresh, want %d", m.doneLoadedCount, loaded)
	}
	row := m.selectedRow[doneColumnIndex]
	if got := m.columns[doneColumnIndex].issues[row].ID; got != selectedID {
		t.Errorf("the cursor is on %s (row %d) after the refresh, want %s where it was", got, row, selectedID)
	}
}

// TestDoneLoadMore_ReloadResetsState verifies that a manual reload (r key)
// resets doneLoadedCount and doneLoadInFlight to zero and dispatches with
// ClosedOffset=0 — the page-1 reload contract.
//
// This test is complementary to TestDoneLoadMore_ManualReloadResetsToPage1 and
// focuses specifically on the reset interaction rather than the post-compose
// doneLoadedCount value.
func TestDoneLoadMore_ReloadResetsState(t *testing.T) {
	t.Parallel()

	stub := newDashboardStub(repository.DashboardData{})
	m := newBoardModel(stub, resolvedBoardKeys(t))
	m.SetSize(120, 26) // sectionItemCapacity=22

	// Arrange: model has fetched two load-more pages and has a stale in-flight.
	m.doneLoadedCount = 120
	m.doneClosedTotal = 500
	m.doneLoadInFlight = true // leave stale in-flight to confirm reset

	// Trigger manual reload directly (same code path as r key handler).
	// We bypass the inflight guard by resetting it first — the r key handler
	// itself guards on m.inflight (not doneLoadInFlight), so this matches the
	// real code path where doneLoadInFlight is left over from a prior session.
	m.inflight = false
	cmd := m.startReload(mode.RefreshReload)
	if cmd == nil {
		t.Fatal("expected non-nil Cmd from startReload(mode.RefreshReload)")
	}

	// AC 1: doneLoadedCount reset to 0 synchronously.
	if m.doneLoadedCount != 0 {
		t.Errorf("expected doneLoadedCount=0 after startReload(Reload), got %d", m.doneLoadedCount)
	}

	// AC 2: doneLoadInFlight cleared (stale flag reset).
	if m.doneLoadInFlight {
		t.Error("expected doneLoadInFlight=false after startReload(Reload) reset")
	}

	// Execute cmd and capture opts.
	_ = cmd()

	opts := stub.capturedOpts()
	if len(opts) != 1 {
		t.Fatalf("expected exactly 1 Dashboard call, got %d: %v", len(opts), opts)
	}

	// AC 3: ClosedOffset=0 (no leftover offset from previous load-more pages).
	if opts[0].ClosedOffset != 0 {
		t.Errorf("expected ClosedOffset=0 (page-1 reset), got %d", opts[0].ClosedOffset)
	}
}

// TestDoneLoadMore_EmptyDoneColumnNoDispatch is the regression test for the
// empty-Done load-more guard (FIX #14). When the Done column is empty after a
// Dashboard load (ClosedTotal==0, no closed issues), triggering load-more while
// focused on Done must NOT dispatch a wasted backend Dashboard fetch.
//
// The previous all-loaded guard read `loaded >= total && total > 0`, so the
// empty case (loaded==0, total==0) failed the `total > 0` clause, fell through,
// and dispatched a fresh Dashboard call on every cursor move / load-more
// keypress. With that clause removed, `loaded(0) >= total(0)` short-circuits and
// returns nil. Reverting the fix makes this test fail: dispatchLoadMoreClosed
// would return a non-nil Cmd that calls repo.Dashboard.
func TestDoneLoadMore_EmptyDoneColumnNoDispatch(t *testing.T) {
	t.Parallel()

	stub := newDashboardStub(repository.DashboardData{})
	m := newBoardModel(stub, resolvedBoardKeys(t))
	m.SetSize(120, 26)

	// Simulate a completed Dashboard load with no closed issues. compose() sets
	// doneLoadedCount=0 and doneClosedTotal=0 from this empty result. Feeding the
	// dashboardLoadedMsg directly does not touch the repo stub, so capturedOpts
	// stays empty until (and unless) a load-more is dispatched.
	feedDashboardData(m, repository.DashboardData{})

	if m.doneClosedTotal != 0 {
		t.Fatalf("precondition: expected doneClosedTotal=0 for empty Done, got %d", m.doneClosedTotal)
	}
	if m.doneLoadedCount != 0 {
		t.Fatalf("precondition: expected doneLoadedCount=0 for empty Done, got %d", m.doneLoadedCount)
	}

	// Focus the (empty) Done column and run the load-more check a row move runs.
	m.focusedColumn = doneColumnIndex
	cmd := m.maybeLoadMoreClosed()

	// FIX #14: empty Done must short-circuit — no Cmd, no in-flight flag.
	if cmd != nil {
		// Drain in case the buggy code returned a Cmd (single or batch) so any
		// leaked Dashboard call is recorded before we assert on capturedOpts.
		if c, ok := cmd().(tea.BatchMsg); ok {
			for _, sub := range c {
				if sub != nil {
					_ = sub()
				}
			}
		}
		t.Error("expected nil Cmd for empty Done column load-more, got non-nil")
	}
	if m.doneLoadInFlight {
		t.Error("expected doneLoadInFlight=false for empty Done column (no dispatch)")
	}

	// No Dashboard fetch may have been dispatched for the wasted load-more.
	if opts := stub.capturedOpts(); len(opts) != 0 {
		t.Fatalf("expected 0 Dashboard calls for empty Done load-more, got %d: %v", len(opts), opts)
	}
}

// TestDoneLoadMore_MergeReSyncsSelectionWhenDoneFocused is the regression test
// for the post-merge selection re-sync (FIX #7). After a successful load-more
// replaces the Done column, applyLoadMoreClosed must re-emit a
// SelectionChangedMsg (when the Done column is focused) so the shell's stored
// selection, header, and any open detail pane stay in sync with the highlighted
// row rather than referencing a stale issue.
//
// Previously applyLoadMoreClosed returned nil after merging, desyncing the
// selection from the highlighted row. Reverting the fix makes this test fail at
// the non-nil Cmd assertion.
func TestDoneLoadMore_MergeReSyncsSelectionWhenDoneFocused(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	m.SetSize(120, 26)

	const priorCount = 35
	const incomingCount = 50
	priorIssues := makeClosedIssues(priorCount)
	m.columns = []columnData{
		{title: sectionTitleNotReady, status: "open"},
		{title: sectionTitleReady, status: "open"},
		{title: sectionTitleInProgress, status: domain.StatusInProgress},
		{title: sectionTitleDone, status: domain.StatusClosed, issues: priorIssues, total: 736, exact: false},
	}
	m.filterColumns()
	m.doneLoadedCount = priorCount
	m.doneClosedTotal = 736
	m.doneLoadInFlight = true // simulates the in-flight state before the response

	// Done column focused, cursor parked on a prior issue (row 5 → "closed-5").
	m.focusedColumn = doneColumnIndex
	m.selectedRow[doneColumnIndex] = 5

	// Incoming continuation page with non-overlapping IDs.
	incomingIssues := make([]domain.IssueSummary, incomingCount)
	for i := range incomingIssues {
		incomingIssues[i] = domain.IssueSummary{
			ID:    fmt.Sprintf("incoming-%d", i),
			Title: fmt.Sprintf("Incoming closed %d", i),
		}
	}

	cmd := m.Update(loadMoreClosedDoneMsg{
		offset: priorCount,
		data:   repository.DashboardData{Closed: incomingIssues, ClosedTotal: 736},
	})

	// FIX #7: a non-nil re-sync Cmd must be returned when Done is focused.
	if cmd == nil {
		t.Fatal("expected non-nil re-sync Cmd from applyLoadMoreClosed when Done is focused")
	}

	// The Cmd must produce a board SelectionChangedMsg reflecting the issue at
	// the highlighted row in the merged Done column.
	msg := cmd()
	selChanged, ok := msg.(mode.SelectionChangedMsg)
	if !ok {
		t.Fatalf("expected mode.SelectionChangedMsg from re-sync Cmd, got %T", msg)
	}
	if selChanged.Mode != mode.Board {
		t.Errorf("expected SelectionChangedMsg.Mode=%v, got %v", mode.Board, selChanged.Mode)
	}
	if selChanged.Selection == nil {
		t.Fatal("expected non-nil Selection in re-sync SelectionChangedMsg")
	}

	// The emitted selection must match the issue under the cursor in the merged
	// Done column — proving selection re-syncs to the highlighted row.
	row := m.selectedRow[doneColumnIndex]
	wantID := m.columns[doneColumnIndex].issues[row].ID
	if selChanged.Selection.Issue.ID != wantID {
		t.Errorf("re-sync selection ID = %q, want %q (issue at selected row %d)",
			selChanged.Selection.Issue.ID, wantID, row)
	}
	// Sanity: the merge preserves prior order, so row 5 is still "closed-5".
	if wantID != "closed-5" {
		t.Errorf("expected merged row 5 to be %q, got %q", "closed-5", wantID)
	}
}

// TestMoveRow_ErrorColumnReservesPrefixRowInScrollWindow is the model-side
// regression guard for FIX #6. When the focused column shows an inline error
// row, the renderer pins that row at the top and has one line fewer for the
// issues, so moveRow must reserve it in the scroll-window size
// (sectionItemCapacity()-1 lines). Without that reservation the second line of
// the selected bottom row lands on the line the renderer drops, and the row is
// cut in half.
func TestMoveRow_ErrorColumnReservesPrefixRowInScrollWindow(t *testing.T) {
	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	m.SetSize(40, 14) // sectionItemCapacity() == 14-4 == 10 lines, five issues

	const n = 20
	issues := make([]domain.IssueSummary, n)
	for i := range issues {
		issues[i] = domain.IssueSummary{ID: fmt.Sprintf("c%d", i), Title: fmt.Sprintf("closed %d", i), Status: "closed"}
	}
	// Focused Done column carrying an inline error alongside loaded rows
	// (the failed-load-more shape that keeps its issues).
	m.columns[doneColumnIndex] = columnData{title: sectionTitleDone, status: domain.StatusClosed, issues: issues, total: n, exact: true, err: errors.New("load failed")}
	m.filterColumns()
	m.focusedColumn = doneColumnIndex
	m.keepFocusedColumnDrawn()
	m.selectedRow[doneColumnIndex] = 0
	m.scrollOffset[doneColumnIndex] = 0

	for i := 0; i < n-1; i++ {
		m.moveRow(1)
	}

	idx := m.selectedRow[doneColumnIndex]
	off := m.scrollOffset[doneColumnIndex]
	// The error row leaves nine lines: four whole issues. The renderer's
	// visible issue window is [off, off+4); the selected row must fall inside
	// it, and without the reservation it is the fifth.
	window := (m.sectionItemCapacity() - 1) / issuerow.Height
	if idx-off > window-1 {
		t.Errorf("selected row clips below the error-reserved window: idx=%d offset=%d window=%d (idx-off=%d must be <= %d)",
			idx, off, window, idx-off, window-1)
	}
	assertSelectionDrawn(t, m)
	if idx != n-1 {
		t.Fatalf("expected selection at last row %d, got %d", n-1, idx)
	}
	if off == 0 {
		t.Fatalf("expected scroll offset to advance for a clipped column, got 0")
	}
}

// An error that wraps over several lines takes them all from the scroll window.
func TestMoveRowUnderAWrappedErrorKeepsTheSelectionDrawn(t *testing.T) {
	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	m.SetSize(40, 14)

	const n = 12
	issues := make([]domain.IssueSummary, n)
	for i := range issues {
		issues[i] = domain.IssueSummary{ID: fmt.Sprintf("c%d", i), Title: fmt.Sprintf("closed %d", i), Status: "closed"}
	}
	m.columns[doneColumnIndex] = columnData{title: sectionTitleDone, status: domain.StatusClosed, issues: issues, total: n, exact: true, err: errors.New(strings.Repeat("the store is not readable ", 10))}
	m.filterColumns()
	m.focusedColumn = doneColumnIndex
	m.keepFocusedColumnDrawn()

	for range n - 1 {
		m.moveRow(1)
		assertSelectionDrawn(t, m)
	}
	// Five of the ten lines are left: two whole issues.
	if got := m.scrollOffset[doneColumnIndex]; got != n-2 {
		t.Errorf("scroll offset at the last issue = %d, want %d", got, n-2)
	}
	if got := m.pageRows(); got != 2 {
		t.Errorf("a page is %d issues, want the 2 that are drawn", got)
	}
}

// While the store stays unreadable, an auto refresh leaves the error and the rows
// under it where they are; the reload key clears the error.
func TestAnAutoRefreshKeepsTheErrorUntilItsResult(t *testing.T) {
	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	m.SetSize(80, 20)
	feedDashboardErr(m, errors.New(strings.Repeat("the store is not readable ", 6)))
	body := func() string {
		// The header spinner may change; the lines in the columns may not.
		return strings.Join(strings.Split(testui.Plain(m.View(0)), "\n")[3:], "\n")
	}
	failed := body()

	if m.AutoRefresh() == nil {
		t.Fatal("the auto refresh read nothing")
	}
	if got := body(); got != failed {
		t.Errorf("the columns moved while the refresh ran:\n%s\nwant:\n%s", got, failed)
	}

	feedDashboardData(m, repository.DashboardData{})
	if got := body(); strings.Contains(got, "load failed") {
		t.Errorf("the error stayed after a good read:\n%s", got)
	}

	feedDashboardErr(m, errors.New("boom"))
	m.Reload()
	if got := body(); strings.Contains(got, "load failed") {
		t.Errorf("the error stayed after the reload key:\n%s", got)
	}
}

// TestClampScrollOffsetsKeepsTheSelectedRowInsideTheWindow pins the offset
// clampScrollOffsets writes. It runs on every compose, but only its side effect
// matters and nothing read it, so the anchor it scrolls to — and the argument
// order it passes to scroll.EnsureVisible — were free to change silently. The
// visible consequence is the board jumping the viewport away from the
// highlighted row after an auto-refresh or a load-more merge.
func TestClampScrollOffsetsKeepsTheSelectedRowInsideTheWindow(t *testing.T) {
	t.Parallel()

	// SetSize(120, 26) leaves 22 content lines: eleven two-line issues, so the
	// last full window of the 40 rows opens on row 29.
	const n = 40
	cases := []struct {
		name           string
		selected       int
		startingOffset int
		wantOffset     int
	}{
		{"selection far below a stale top offset", 30, 0, 20},
		{"selection above a stale bottom offset", 2, 25, 2},
		{"offset past the end of a shrunk column", 30, 9, 20},
		{"selection already visible keeps its offset", 12, 9, 9},
		// The clamp counts the window in issues. Counted in lines it took any
		// offset past row 18 for one past the end, and every refresh, resize
		// and load-more pulled a window the operator had scrolled there back
		// until the selection sat on its last row.
		{"selection inside a window scrolled near the end keeps its offset", 30, 25, 25},
		{"offset past the last full window is pulled back to it", 39, 38, 29},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
			m.SetSize(120, 26)
			m.columns[doneColumnIndex] = columnData{
				title:  sectionTitleDone,
				status: domain.StatusClosed,
				issues: makeClosedIssues(n),
				total:  n,
				exact:  true,
			}
			m.filterColumns()
			m.selectedRow[doneColumnIndex] = tc.selected
			m.scrollOffset[doneColumnIndex] = tc.startingOffset

			m.clampScrollOffsets()

			offset := m.scrollOffset[doneColumnIndex]
			window := issueCapacity(m)
			if offset != tc.wantOffset {
				t.Errorf("offset = %d, want %d", offset, tc.wantOffset)
			}
			if offset < 0 || offset > n-window {
				t.Fatalf("offset %d is outside [0, %d] for a %d-row column with a %d-row window",
					offset, n-window, n, window)
			}
			if tc.selected < offset || tc.selected >= offset+window {
				t.Fatalf("selected row %d is outside the window [%d, %d)",
					tc.selected, offset, offset+window)
			}
			m.focusedColumn = doneColumnIndex
			m.keepFocusedColumnDrawn()
			assertSelectionDrawn(t, m)
		})
	}
}

// makeOpenIssues returns n open issues with the given ID prefix.
func makeOpenIssues(prefix string, n int) []domain.IssueSummary {
	issues := make([]domain.IssueSummary, n)
	for i := range issues {
		issues[i] = domain.IssueSummary{
			ID:     fmt.Sprintf("%s-%d", prefix, i),
			Title:  fmt.Sprintf("%s issue %d", prefix, i),
			Status: "in_progress",
		}
	}
	return issues
}

// TestFailedRefreshKeepsLoadedColumns pins that a transient refresh failure
// leaves the board readable. The Repository contract guarantees no partial
// result on error, so composing the zero DashboardData blanked all four
// columns, reset the closed total (suppressing every later load-more) and
// dropped the shell's selection, all behind one error row.
func TestFailedRefreshKeepsLoadedColumns(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	m.SetSize(200, 30)

	feedDashboardData(m, repository.DashboardData{
		InProgress:  makeOpenIssues("wip", 4),
		Closed:      makeClosedIssues(20),
		ClosedTotal: 736,
	})

	inProgressBefore := len(m.columns[2].issues)
	doneBefore := len(m.columns[doneColumnIndex].issues)
	m.focusedColumn = 2
	m.selectedRow[2] = 3
	selectionBefore := m.currentSelection()
	if selectionBefore == nil {
		t.Fatal("test setup: expected a selection before the failed refresh")
	}

	_ = m.startReload(mode.RefreshAuto)
	feedDashboardErr(m, errors.New("taskmgr unavailable"))

	if got := len(m.columns[2].issues); got != inProgressBefore {
		t.Errorf("In Progress rows after a failed refresh = %d, want %d (stale rows must stay on screen)", got, inProgressBefore)
	}
	if got := len(m.columns[doneColumnIndex].issues); got != doneBefore {
		t.Errorf("Done rows after a failed refresh = %d, want %d", got, doneBefore)
	}
	if m.doneClosedTotal != 736 {
		t.Errorf("doneClosedTotal after a failed refresh = %d, want 736 — resetting it suppresses every later load-more", m.doneClosedTotal)
	}
	if m.doneLoadedCount != doneBefore {
		t.Errorf("doneLoadedCount after a failed refresh = %d, want %d", m.doneLoadedCount, doneBefore)
	}

	selectionAfter := m.currentSelection()
	if selectionAfter == nil {
		t.Fatal("selection lost after a failed refresh")
	}
	if selectionAfter.Issue.ID != selectionBefore.Issue.ID {
		t.Errorf("selection moved after a failed refresh: got %q, want %q", selectionAfter.Issue.ID, selectionBefore.Issue.ID)
	}

	for i := range m.columns {
		if m.columns[i].err == nil {
			t.Errorf("column %d carries no error after a failed refresh", i)
		}
		if m.columns[i].loading {
			t.Errorf("column %d is still loading after a failed refresh", i)
		}
	}
}

// TestRefreshReClampsScrollOffsetOfAShrunkColumn pins that a column whose rows
// were removed under a scrolled offset still renders them. Only moveRow used to
// write scrollOffset, so the stale offset survived the refresh, the renderer
// clamped it to the row count and computed an empty window, and the column drew
// its border and header count with no rows at all.
func TestRefreshReClampsScrollOffsetOfAShrunkColumn(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	m.SetSize(200, 14)

	feedDashboardData(m, repository.DashboardData{InProgress: makeOpenIssues("wip", 25)})

	m.focusedColumn = 2
	for range 24 {
		m.moveRow(1)
	}
	if m.scrollOffset[2] == 0 {
		t.Fatal("test setup: expected a scrolled offset after moving to the last row")
	}

	// The column shrinks to 5 rows while the offset still points past them.
	_ = m.startReload(mode.RefreshAuto)
	feedDashboardData(m, repository.DashboardData{InProgress: makeOpenIssues("wip", 5)})

	rows := len(m.columns[2].issues)
	if rows != 5 {
		t.Fatalf("In Progress rows = %d, want 5", rows)
	}
	if m.scrollOffset[2] >= rows {
		t.Fatalf("scrollOffset = %d for a %d-row column: the window renders no rows", m.scrollOffset[2], rows)
	}

	if !strings.Contains(m.View(0), "wip-0") {
		t.Error("the In Progress column rendered no issue rows after the refresh")
	}
}

// TestStaleLoadMorePageIsDroppedAfterAReload pins the load-more/reload race. A
// page fetched at offset 200 that lands after a reload has reset the Done
// column to rows 0-30 used to be merged anyway, producing rows 0-30 followed by
// rows 200-249 — a hole no later load-more refilled, because doneLoadedCount
// then pointed past it.
func TestStaleLoadMorePageIsDroppedAfterAReload(t *testing.T) {
	t.Parallel()

	m := newBoardModel(memoryrepo.New(fakes.FrozenClock()), resolvedBoardKeys(t))
	m.SetSize(200, 30)

	feedDashboardData(m, repository.DashboardData{Closed: makeClosedIssues(200), ClosedTotal: 736})
	m.doneLoadedCount = 200

	// A load-more for offset 200 is outstanding when the reload key lands. An
	// auto refresh reads the 200 rows back and is the case of
	// TestLoadMorePageFromBeforeAnAutoRefreshIsDropped.
	m.doneLoadInFlight = true
	_ = m.startReload(mode.RefreshReload)
	feedDashboardData(m, repository.DashboardData{Closed: makeClosedIssues(31), ClosedTotal: 736})

	if got := len(m.columns[doneColumnIndex].issues); got != 31 {
		t.Fatalf("Done rows after the reload = %d, want 31", got)
	}

	stale := make([]domain.IssueSummary, 50)
	for i := range stale {
		stale[i] = domain.IssueSummary{ID: fmt.Sprintf("closed-%d", 200+i), Title: "stale page"}
	}
	_ = m.Update(loadMoreClosedDoneMsg{offset: 200, data: repository.DashboardData{Closed: stale, ClosedTotal: 736}})

	if got := len(m.columns[doneColumnIndex].issues); got != 31 {
		t.Errorf("Done rows after the stale page = %d, want 31 — the page must be dropped, not merged", got)
	}
	if m.doneLoadedCount != 31 {
		t.Errorf("doneLoadedCount = %d, want 31", m.doneLoadedCount)
	}
	if m.doneLoadInFlight {
		// The reload cleared the latch; the dropped page must not have set it
		// again, and must not clear a latch a later dispatch is holding either
		// (TestStaleLoadMorePageDoesNotReleaseTheLatch pins that side).
		t.Error("doneLoadInFlight is set after a reload and a dropped page")
	}

	// The next load-more continues from the reloaded count, so no rows are skipped.
	m.focusedColumn = doneColumnIndex
	m.selectedRow[doneColumnIndex] = 30
	cmd := m.dispatchLoadMoreClosed()
	if cmd == nil {
		t.Fatal("expected a load-more dispatch after the stale page was dropped")
	}
	next, ok := cmd().(loadMoreClosedDoneMsg)
	if !ok {
		t.Fatalf("load-more cmd produced %T, want loadMoreClosedDoneMsg", cmd())
	}
	if next.offset != 31 {
		t.Errorf("next load-more offset = %d, want 31 — a gap in the Done column is never refilled", next.offset)
	}
}

// pagedDoneClosedAt is when the latest issue of newPagedDoneModel was closed.
var pagedDoneClosedAt = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

// seedClosed adds an issue to repo that was closed at closedAt.
func seedClosed(repo *memoryrepo.Repository, id string, closedAt time.Time) {
	repo.Seed(memoryrepo.Issue{ID: id, Title: "Closed " + id, Status: "closed"})
	repo.SeedClosed(id, closedAt, "done")
}

// newPagedDoneModel returns a settled board over a store of total closed
// issues, an hour apart, with Done focused and paged once past its first
// screen. The repository is the memory one: it honours ClosedLimit and
// ClosedOffset, which a canned response does not.
func newPagedDoneModel(t *testing.T, total int) (*Model, *memoryrepo.Repository) {
	t.Helper()

	repo := memoryrepo.New(fakes.FrozenClock())
	for i := range total {
		seedClosed(repo, fmt.Sprintf("closed-%03d", i), pagedDoneClosedAt.Add(-time.Duration(i)*time.Hour))
	}

	m := newSettledBoardModel(t, repo)
	m.focusedColumn = doneColumnIndex
	boardApplyMessages(t, m, testui.DrainCmd(m.dispatchLoadMoreClosed()))
	if m.doneLoadedCount <= m.sectionItemCapacity() || m.doneLoadedCount >= total {
		t.Fatalf("setup: Done holds %d of %d issues, want it paged past one screen and short of the end",
			m.doneLoadedCount, total)
	}
	return m, repo
}

// TestLoadMorePageFromBeforeAnAutoRefreshIsDropped pins the race the page
// offset cannot see. An auto refresh reads Done back to the depth it had, so a
// page dispatched before it still starts where the column ends. Merged, it
// continued a list the refresh had read again: with one issue closed in
// between, the row that close pushed past the read depth was in neither read.
func TestLoadMorePageFromBeforeAnAutoRefreshIsDropped(t *testing.T) {
	t.Parallel()

	m, repo := newPagedDoneModel(t, 150)
	loaded := m.doneLoadedCount

	// The next page is read, and its response is held back.
	page := m.dispatchLoadMoreClosed()
	if page == nil {
		t.Fatal("setup: expected a load-more dispatch")
	}
	held := page()

	// Another process closes an issue, and the refresh for it lands first.
	seedClosed(repo, "closed-new", pagedDoneClosedAt.Add(time.Hour))
	boardApplyMessages(t, m, testui.DrainCmd(m.AutoRefresh()))
	if m.doneLoadedCount != loaded {
		t.Fatalf("doneLoadedCount = %d after the refresh, want %d", m.doneLoadedCount, loaded)
	}

	_ = m.Update(held)

	want, err := repo.Dashboard(context.Background(), repository.DashboardOptions{ClosedLimit: loaded})
	if err != nil {
		t.Fatalf("Dashboard: %v", err)
	}
	got := m.columns[doneColumnIndex].issues
	if len(got) != loaded {
		t.Fatalf("Done rows after the held page = %d, want %d — a page from before the refresh must be dropped",
			len(got), loaded)
	}
	for i := range got {
		if got[i].ID != want.Closed[i].ID {
			t.Fatalf("Done row %d is %s, the store has %s there", i, got[i].ID, want.Closed[i].ID)
		}
	}
	if m.doneLoadedCount != loaded {
		t.Errorf("doneLoadedCount = %d after the held page, want %d", m.doneLoadedCount, loaded)
	}
}

// TestLoadMoreWaitsForAReloadInFlight pins that no page is dispatched while a
// reload is in flight. startReload has zeroed doneLoadedCount by then, so the
// page was read at offset 0. When the reload landed first the page was dropped
// with the latch still held, and no load-more ran until the next reload.
func TestLoadMoreWaitsForAReloadInFlight(t *testing.T) {
	t.Parallel()

	m, _ := newPagedDoneModel(t, 150)
	// Each move below ends inside the load-more threshold.
	m.selectedRow[doneColumnIndex] = m.doneLoadedCount - loadMoreThreshold

	refresh := m.AutoRefresh()
	_ = m.Update(testui.Press("down"))
	if m.doneLoadInFlight {
		t.Fatal("a move near the end of Done dispatched a load-more while the refresh was in flight")
	}

	boardApplyMessages(t, m, testui.DrainCmd(refresh))
	_ = m.Update(testui.Press("down"))
	if !m.doneLoadInFlight {
		t.Error("a move near the end of Done dispatched no load-more after the refresh landed")
	}
}

// TestAutoRefreshKeepsASelectionMadeWhileItWasInFlight pins where an auto
// refresh leaves the cursor: on the issue the operator is on when it lands.
// The rows stay on screen while it is in flight, and the anchor was taken when
// it started, so a move made in between was undone.
func TestAutoRefreshKeepsASelectionMadeWhileItWasInFlight(t *testing.T) {
	t.Parallel()

	m, _ := newPagedDoneModel(t, 150)
	m.selectedRow[doneColumnIndex] = 10

	refresh := m.AutoRefresh()
	_ = m.Update(testui.Press("down"))
	moved := m.currentSelection().Issue.ID

	boardApplyMessages(t, m, testui.DrainCmd(refresh))

	if got := m.currentSelection().Issue.ID; got != moved {
		t.Errorf("the cursor is on %s after the refresh, want %s where the operator moved it", got, moved)
	}
}

// newThreePageDoneModel returns a settled board over a store of 400 closed
// issues with Done focused and three pages loaded: the first screen and two
// load-more pages.
func newThreePageDoneModel(t *testing.T) (*Model, *fakes.TrackedRepository) {
	t.Helper()

	repo := fakes.NewTracked()
	for i := range 400 {
		seedClosed(repo.Memory, fmt.Sprintf("closed-%03d", i), pagedDoneClosedAt.Add(-time.Duration(i)*time.Hour))
	}

	m := newSettledBoardModel(t, repo)
	m.focusedColumn = doneColumnIndex
	firstPage := m.doneLoadedCount
	for range 2 {
		boardApplyMessages(t, m, testui.DrainCmd(m.dispatchLoadMoreClosed()))
	}
	if want := firstPage + 2*m.closedPageSize(); m.doneLoadedCount != want {
		t.Fatalf("setup: Done holds %d issues, want %d after three pages", m.doneLoadedCount, want)
	}
	return m, repo
}

// TestAutoRefreshFindsTheSelectedDoneIssuePastTheLoadedDepth pins the cursor
// when closes by another process push the selected Done row below the depth an
// auto refresh reads. The refresh read the same number of rows, did not find
// the issue, and left the cursor on the row index, which then held another
// issue.
func TestAutoRefreshFindsTheSelectedDoneIssuePastTheLoadedDepth(t *testing.T) {
	t.Parallel()

	m, repo := newThreePageDoneModel(t)
	m.selectedRow[doneColumnIndex] = m.doneLoadedCount - 3
	selected := m.currentSelection().Issue.ID

	for i := range 3 {
		seedClosed(repo.Memory, fmt.Sprintf("closed-new-%d", i), pagedDoneClosedAt.Add(time.Duration(i+1)*time.Hour))
	}
	boardApplyMessages(t, m, testui.DrainCmd(m.AutoRefresh()))

	if got := m.currentSelection().Issue.ID; got != selected {
		t.Errorf("the cursor is on %s after the refresh, want %s where it was", got, selected)
	}
	if m.anchorSearch != nil || m.doneLoadInFlight {
		t.Error("the search for the selected issue did not end")
	}
	assertSelectionDrawn(t, m)
}

// TestAutoRefreshStopsTheSearchForARemovedDoneIssue pins that an auto refresh
// does not read all of Done for an issue that is gone: it reads a fixed number
// of further pages and then leaves the cursor on the row index.
func TestAutoRefreshStopsTheSearchForARemovedDoneIssue(t *testing.T) {
	t.Parallel()

	m, repo := newThreePageDoneModel(t)
	row := m.doneLoadedCount - 3
	m.selectedRow[doneColumnIndex] = row
	selected := m.currentSelection().Issue.ID

	// A doc reaches no board column, so the issue is gone from the board.
	repo.Memory.Seed(memoryrepo.Issue{ID: selected, Title: "Removed", Type: "doc"})
	readsBefore := len(repo.CallsFor(fakes.MethodDashboard))
	boardApplyMessages(t, m, testui.DrainCmd(m.AutoRefresh()))

	pageReads := len(repo.CallsFor(fakes.MethodDashboard)) - readsBefore - 1
	if pageReads != anchorSearchPageLimit {
		t.Errorf("the refresh read %d further pages, want %d", pageReads, anchorSearchPageLimit)
	}
	if _, _, found := m.findIssue(selected); found {
		t.Fatalf("setup: %s is still on the board", selected)
	}
	if m.focusedColumn != doneColumnIndex || m.selectedRow[doneColumnIndex] != row {
		t.Errorf("the cursor is on column %d row %d, want column %d row %d",
			m.focusedColumn, m.selectedRow[doneColumnIndex], doneColumnIndex, row)
	}
	if m.anchorSearch != nil || m.doneLoadInFlight {
		t.Error("the search for the removed issue did not end")
	}
}

// TestAutoRefreshSearchLeavesACursorTheOperatorMoved pins that a page of the
// search does not take the cursor back from a row the operator went to while
// the page was read.
func TestAutoRefreshSearchLeavesACursorTheOperatorMoved(t *testing.T) {
	t.Parallel()

	m, repo := newThreePageDoneModel(t)
	m.selectedRow[doneColumnIndex] = m.doneLoadedCount - 3
	for i := range 3 {
		seedClosed(repo.Memory, fmt.Sprintf("closed-new-%d", i), pagedDoneClosedAt.Add(time.Duration(i+1)*time.Hour))
	}

	refreshed := m.Update(m.AutoRefresh()())
	_ = m.Update(testui.Press("up"))
	moved := m.currentSelection().Issue.ID
	boardApplyMessages(t, m, testui.DrainCmd(refreshed))

	if got := m.currentSelection().Issue.ID; got != moved {
		t.Errorf("the cursor is on %s after the search, want %s where the operator moved it", got, moved)
	}
}

// supersededSearchModel returns a board whose auto refresh started a search for
// the selected Done issue, with a second store change seeded behind it. The
// commands are the page of the search, not yet read, and the second refresh.
func supersededSearchModel(t *testing.T) (m *Model, selected string, searching, superseding tea.Cmd) {
	t.Helper()

	m, repo := newThreePageDoneModel(t)
	m.selectedRow[doneColumnIndex] = m.doneLoadedCount - 3
	selected = m.currentSelection().Issue.ID

	for i := range 3 {
		seedClosed(repo.Memory, fmt.Sprintf("closed-new-%d", i), pagedDoneClosedAt.Add(time.Duration(i+1)*time.Hour))
	}
	searching = m.Update(m.AutoRefresh()())
	if m.anchorSearch == nil {
		t.Fatal("setup: the refresh started no search")
	}

	for i := range 3 {
		seedClosed(repo.Memory, fmt.Sprintf("closed-newer-%d", i), pagedDoneClosedAt.Add(time.Duration(i+4)*time.Hour))
	}
	return m, selected, searching, m.AutoRefresh()
}

// TestAutoRefreshThatSupersedesTheSearchLooksForTheSameIssue pins the cursor
// when the store changes again before a page of the search lands. The second
// refresh drops that page, and took the issue on the fallback row as its anchor.
func TestAutoRefreshThatSupersedesTheSearchLooksForTheSameIssue(t *testing.T) {
	t.Parallel()

	m, selected, searching, superseding := supersededSearchModel(t)
	boardApplyMessages(t, m, testui.DrainCmd(searching))
	boardApplyMessages(t, m, testui.DrainCmd(superseding))

	if got := m.currentSelection().Issue.ID; got != selected {
		t.Errorf("the cursor is on %s after the second refresh, want %s where it was", got, selected)
	}
	if m.anchorSearch != nil || m.doneLoadInFlight {
		t.Error("the search for the selected issue did not end")
	}
	assertSelectionDrawn(t, m)
}

// TestAutoRefreshThatSupersedesTheSearchLeavesACursorTheOperatorMoved pins that
// the second refresh anchors on the row the operator went to meanwhile.
func TestAutoRefreshThatSupersedesTheSearchLeavesACursorTheOperatorMoved(t *testing.T) {
	t.Parallel()

	m, _, searching, superseding := supersededSearchModel(t)
	_ = m.Update(testui.Press("up"))
	moved := m.currentSelection().Issue.ID
	boardApplyMessages(t, m, testui.DrainCmd(searching))
	boardApplyMessages(t, m, testui.DrainCmd(superseding))

	if got := m.currentSelection().Issue.ID; got != moved {
		t.Errorf("the cursor is on %s after the second refresh, want %s where the operator moved it", got, moved)
	}
	if m.anchorSearch != nil || m.doneLoadInFlight {
		t.Error("the superseded search did not end")
	}
}

// TestBoardPageAndBoundKeysMoveTheSelection walks a column with the page, home
// and end keys: each moves the selection of the focused column, clamps at both
// ends and keeps the selected issue drawn.
func TestBoardPageAndBoundKeysMoveTheSelection(t *testing.T) {
	t.Parallel()

	m := newBoardModel(newDashboardStub(repository.DashboardData{}), resolvedBoardKeys(t))
	m.SetSize(120, 26)
	const rows = 30
	m.columns = []columnData{
		{title: sectionTitleNotReady, status: "open"},
		{title: sectionTitleReady, status: "open", issues: makeClosedIssues(rows), total: rows, exact: true},
		{title: sectionTitleInProgress, status: domain.StatusInProgress},
		{title: sectionTitleDone, status: domain.StatusClosed},
	}
	m.filterColumns()
	m.focusedColumn = 1
	page := m.pageRows()

	steps := []struct {
		key  tea.KeyPressMsg
		want int
	}{
		{testui.Press("pgdown"), page},
		{testui.Press("pgdown"), 2 * page},
		{testui.Press("pgup"), page},
		{testui.Press("end"), rows - 1},
		{testui.Press("pgdown"), rows - 1},
		{testui.Press("home"), 0},
		{testui.Press("pgup"), 0},
	}
	for _, step := range steps {
		before := m.selectedRow[1]
		cmd := m.Update(step.key)
		if got := m.selectedRow[1]; got != step.want {
			t.Fatalf("after %q: selected row %d, want %d", step.key.String(), got, step.want)
		}
		if moved := step.want != before; (cmd != nil) != moved {
			t.Fatalf("after %q: selection command %v, want %v", step.key.String(), cmd != nil, moved)
		}
		assertSelectionDrawn(t, m)
	}
}

// TestDoneLoadMore_EndKeyLoadsTheNextPage: the end key lands on the last loaded
// Done row, which is inside the load-more threshold, so the next page loads
// with no key of its own.
func TestDoneLoadMore_EndKeyLoadsTheNextPage(t *testing.T) {
	t.Parallel()

	stub := newDashboardStub(repository.DashboardData{})
	m := newBoardModel(stub, resolvedBoardKeys(t))
	m.SetSize(120, 26)

	const loaded = 35
	m.columns = []columnData{
		{title: sectionTitleNotReady, status: "open"},
		{title: sectionTitleReady, status: "open"},
		{title: sectionTitleInProgress, status: domain.StatusInProgress},
		{title: sectionTitleDone, status: domain.StatusClosed, issues: makeClosedIssues(loaded), total: 736, exact: false},
	}
	m.filterColumns()
	m.doneLoadedCount = loaded
	m.doneClosedTotal = 736
	m.focusedColumn = doneColumnIndex

	testui.DrainCmd(m.Update(testui.Press("end")))
	if got := m.selectedRow[doneColumnIndex]; got != loaded-1 {
		t.Fatalf("end selected row %d, want %d", got, loaded-1)
	}
	opts := stub.capturedOpts()
	if len(opts) != 1 || opts[0].ClosedOffset != loaded {
		t.Fatalf("Dashboard calls after end = %v, want one at offset %d", opts, loaded)
	}
}

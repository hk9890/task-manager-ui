package board

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/domain"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/issuerow"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// selectedGutter is the gutter the renderer draws down both lines of the
// selected issue.
var selectedGutter, _ = styles.SelectionPrefix(true, false)

func TestRenderColumnRowsStylesMetadataAndSelectionIndicator(t *testing.T) {
	testui.ForceTrueColor(t)

	lines := renderColumnRows(Column{
		Rows: []domain.IssueSummary{{
			ID:       "task-manager-ui-u5s",
			Title:    "Redesign board rows and metadata for compact scanability",
			Type:     "task",
			Status:   "open",
			Priority: 0,
		}},
		SelectedRow: 0,
	}, 72, 0, 0, time.Time{}, -1, "", false).rows

	if len(lines) != issuerow.Height {
		t.Fatalf("expected the %d lines of one issue, got %d: %q", issuerow.Height, len(lines), lines)
	}
	for _, line := range lines {
		if !strings.Contains(line, "\x1b[") {
			t.Fatalf("expected ANSI styling in rendered row, got: %q", line)
		}
		if !strings.HasPrefix(testui.AnsiEscapePattern.ReplaceAllString(line, ""), selectedGutter) {
			t.Fatalf("expected the selected-row indicator on every line of the row, got: %q", line)
		}
		if !strings.HasPrefix(line, "\x1b[48;") || lipgloss.Width(line) != 72 {
			t.Fatalf("expected the selection band across the whole 72-cell row, got: %q", line)
		}
	}

	title := testui.AnsiEscapePattern.ReplaceAllString(lines[0], "")
	if !strings.Contains(title, "T Redesign board rows and metadata for compact scanability") {
		t.Fatalf("expected the type token and the title on the first line, got: %q", title)
	}
	meta := testui.AnsiEscapePattern.ReplaceAllString(lines[1], "")
	if !strings.Contains(meta, "P0 OPN task-manager-ui-u5s") {
		t.Fatalf("expected compact metadata tokens on the second line, got: %q", meta)
	}
}

func TestRenderColumnRowsUsesSharedIssueRowRenderer(t *testing.T) {
	t.Parallel()

	issue := domain.IssueSummary{ID: "task-manager-ui-u5s", Title: "Shared renderer", Status: "open", Type: "task", Priority: 1}
	rows := renderColumnRows(Column{Rows: []domain.IssueSummary{issue}, SelectedRow: 0}, 60, 0, 0, time.Time{}, -1, "", false).rows
	want := issuerow.RenderCompact(issuerow.RenderConfig{Issue: issue, Selected: true, Width: 60, Styled: true})
	if !slices.Equal(rows, want) {
		t.Fatalf("expected board row to use shared renderer\nwant: %q\ngot:  %q", want, rows)
	}
}

func TestRenderBoardColumnsGolden(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		width  int
		height int
		golden string
	}{
		{name: "w80", width: 80, height: 24, golden: "board_columns_w80.golden"},
		{name: "w120", width: 120, height: 28, golden: "board_columns_w120.golden"},
		{name: "w180", width: 180, height: 30, golden: "board_columns_w180.golden"},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			state := State{
				Placeholder:   "filter issues",
				FocusedColumn: 0,
				Width:         tc.width,
				Height:        tc.height,
				Columns: []Column{
					{
						Title: "Ready",
						Rows: []domain.IssueSummary{
							{ID: "task-manager-ui-u5s", Title: "Redesign board rows and metadata for compact scanability", Type: "task", Status: "open", Priority: 0},
							{ID: "task-manager-ui-1ri", Title: "Dashboard UX runtime harness and width matrix assertions", Type: "feature", Status: "in_progress", Priority: 1},
							{ID: "task-manager-ui-y3x", Title: "Runtime bug: board rows hide readiness/type signals", Type: "bug", Status: "blocked", Priority: 0},
						},
						SelectedRow:  0,
						Total:        7,
						TotalIsExact: true,
					},
					{
						Title: "Blocked",
						Rows: []domain.IssueSummary{
							{ID: "task-manager-ui-9oo", Title: "Acceptance review board UX regressions and fixes", Type: "task", Status: "blocked", Priority: 0},
						},
						SelectedRow:  -1,
						Total:        3,
						TotalIsExact: true,
					},
					{
						Title: "Recent Work",
						Rows: []domain.IssueSummary{
							{ID: "task-manager-ui-j34", Title: "Remove large sidebar from board view", Type: "task", Status: "closed", Priority: 1},
						},
						SelectedRow:  -1,
						Total:        42,
						TotalIsExact: true,
					},
					{
						Title: "Assigned",
						Rows: []domain.IssueSummary{
							{ID: "task-manager-ui-7qz", Title: "Preserve four-column grouping in dashboard renderer", Type: "epic", Status: "in_progress", Priority: 1},
						},
						SelectedRow:  -1,
						Total:        5,
						TotalIsExact: true,
					},
				},
			}

			assertEqualColumnHeights(t, Render(state))
			testui.AssertMatchesGoldenStripANSI(t, []byte(Render(state)), tc.golden)
		})
	}
}

func TestRenderBoardResponsiveWideGolden(t *testing.T) {
	t.Parallel()

	state := State{
		Placeholder:   "filter issues",
		FocusedColumn: 2,
		Width:         120,
		Height:        24,
		Columns: []Column{
			{Title: "Ready", Rows: []domain.IssueSummary{{ID: "task-manager-ui-yze.4.2", Title: "Implement create update close and comment actions in the app", Type: "task", Status: "open", Priority: 1}}, SelectedRow: -1, Total: 4, TotalIsExact: true},
			{Title: "In Progress", Rows: []domain.IssueSummary{{ID: "task-manager-ui-yze.4.3", Title: "Implement launcher framework with issue-context interpolation", Type: "feature", Status: "in_progress", Priority: 1}}, SelectedRow: -1, Total: 1, TotalIsExact: true},
			{Title: "Blocked", Rows: []domain.IssueSummary{{ID: "task-manager-ui-yze.4.5", Title: "Add editor and launcher integration tests", Type: "bug", Status: "blocked", Priority: 1}}, SelectedRow: 0, Total: 2, TotalIsExact: true},
			{Title: "Recent Work", Rows: []domain.IssueSummary{{ID: "task-manager-ui-yze.4", Title: "Deliver editor and launcher flows", Type: "task", Status: "closed", Priority: 1}}, SelectedRow: -1, Total: 15, TotalIsExact: true},
			{Title: "Assigned", Rows: []domain.IssueSummary{{ID: "task-manager-ui-yze.1", Title: "Acceptance Review: Task Manager UI v1 standalone product", Type: "epic", Status: "open", Priority: 1}}, SelectedRow: -1, Total: 3, TotalIsExact: true},
		},
	}

	assertEqualColumnHeights(t, Render(state))
	testui.AssertMatchesGoldenStripANSI(t, []byte(Render(state)), "board_responsive_wide_w120.golden")
}

// An In Progress card whose issue a live agent works on draws the agent mark,
// in the colour of the agent's status, after its status token. A card with no
// agent draws none.
func TestRenderBoardDrawsTheAgentMarkOnAnInProgressCard(t *testing.T) {
	testui.ForceTrueColor(t)

	state := State{
		Placeholder:   "filter issues",
		FocusedColumn: 0,
		Width:         120,
		Height:        16,
		Columns: []Column{
			{Title: "Ready", Rows: []domain.IssueSummary{{ID: "TM-1", Title: "Write the release notes", Type: "task", Status: "open", Priority: 2}}, SelectedRow: 0, Total: 1, TotalIsExact: true},
			{
				Title: "In Progress",
				Rows: []domain.IssueSummary{
					{ID: "TM-2", Title: "Link comments to agent sessions", Type: "feature", Status: "in_progress", Priority: 1},
					{ID: "TM-3", Title: "Poll revier for live agents", Type: "task", Status: "in_progress", Priority: 1},
				},
				SelectedRow:  -1,
				Total:        2,
				TotalIsExact: true,
				Agents:       map[string]agent.Status{"TM-2": agent.NeedsYou},
			},
		},
	}

	rendered := Render(state)
	plain := testui.AnsiEscapePattern.ReplaceAllString(rendered, "")
	if got := strings.Count(plain, styles.Glyphs.Agent); got != 1 {
		t.Errorf("the board draws the agent mark %d times, want once:\n%s", got, plain)
	}
	testui.AssertContainsAll(t, plain, "P1 IP "+styles.Glyphs.Agent+" TM-2", "P1 IP TM-3")
	if mark := styles.AgentStatusStyle(agent.NeedsYou).Render(styles.Glyphs.Agent); !strings.Contains(rendered, mark) {
		t.Errorf("the mark is not drawn in the attention colour %q", mark)
	}
	assertEqualColumnHeights(t, rendered)
	testui.AssertMatchesGoldenNormalized(t, []byte(rendered), "board_agent_mark_w120.golden")
}

// TestRefreshBoardKeepsTheStaleRowsAsTheyAre verifies that a column whose
// rows reload draws them exactly as a column at rest: the header spinner says
// the reload is in flight, and a tint that pulsed on every refresh was noise.
func TestRefreshBoardKeepsTheStaleRowsAsTheyAre(t *testing.T) {
	testui.ForceTrueColor(t)

	col := Column{
		Rows: []domain.IssueSummary{
			{ID: "tm-1", Title: "Stale Board Issue", Status: "open", Type: "task", Priority: 1},
		},
		SelectedRow: -1,
	}
	atRest := renderColumnRows(col, 80, 1, 0, time.Time{}, -1, "", false).rows
	col.Loading = true
	refreshing := renderColumnRows(col, 80, 1, 0, time.Time{}, -1, "", false).rows

	if strings.Join(refreshing, "\n") != strings.Join(atRest, "\n") {
		t.Fatalf("a refreshing column draws its rows differently:\nrefreshing: %q\nat rest:    %q", refreshing, atRest)
	}
}

func TestSkeletonRows(t *testing.T) {
	testui.ForceTrueColor(t)

	const width = 60

	// Each column index draws its row count from skeletonRowCounts so adjacent
	// columns differ in length; the count is stable across animation phases.
	// A skeleton row is as tall as an issue row.
	for colIndex, count := range skeletonRowCounts {
		want := count * issuerow.Height
		for _, phase := range []int{0, 1, 2} {
			rows := skeletonRows(width, phase, colIndex, false)
			if len(rows) != want {
				t.Errorf("col=%d phase=%d: skeletonRows returned %d lines, want %d", colIndex, phase, len(rows), want)
			}
			for i, row := range rows {
				if row == "" {
					t.Errorf("col=%d phase=%d row[%d]: expected non-empty skeleton string", colIndex, phase, i)
				}
			}
		}
	}

	// colIndex wraps via safe-modulo for boards with more columns than the table.
	if got, want := len(skeletonRows(width, 0, len(skeletonRowCounts), false)), skeletonRowCounts[0]*issuerow.Height; got != want {
		t.Errorf("colIndex wrap: got %d lines, want %d", got, want)
	}
}

// TestDoneColumnHeaderBadge verifies that the Done column renders the correct
// header badge depending on whether the row list is truncated.
//
// The header always shows the column total; what the window does not show,
// clipped or not loaded yet, is on the bottom border. The invariants are:
//
//   - When all rows fit in the window: the total, no "+" and no note.
//   - When the window clips rows: the total, never "75+", and "N more" below.
//   - When rows are not loaded yet: the total, and they count as more below.
//
// This covers the fix for a bug where an exact closed-count
// was rendered as "75+" (lower-bound notation) because the row list was capped.
func TestDoneColumnHeaderBadge(t *testing.T) {
	t.Parallel()

	makeState := func(rows int, total int, exact bool, height int) State {
		issues := make([]domain.IssueSummary, rows)
		for i := range issues {
			issues[i] = domain.IssueSummary{
				ID:     fmt.Sprintf("tm-%d", i),
				Title:  "Closed issue",
				Status: "closed",
				Type:   "task",
			}
		}
		return State{
			Placeholder:   "filter issues",
			FocusedColumn: 0,
			Width:         100,
			Height:        height,
			Columns: []Column{{
				Title:        "Done",
				Rows:         issues,
				Total:        total,
				TotalIsExact: exact,
			}},
		}
	}

	t.Run("small exact column fits in window — plain number no plus no N of M", func(t *testing.T) {
		// 5 rows, total=5, exact=true, height=24 → 20 content lines — all 5
		// two-line rows fit.
		state := makeState(5, 5, true, 24)
		plain := testui.AnsiEscapePattern.ReplaceAllString(Render(state), "")

		if !strings.Contains(plain, "5") {
			t.Fatalf("expected total count 5 in header, got:\n%s", plain)
		}
		if strings.Contains(plain, "5+") {
			t.Fatalf("exact count must not render with lower-bound '+', got:\n%s", plain)
		}
		if strings.Contains(plain, "of") {
			t.Fatalf("exact count must not render 'N of M' when all rows fit, got:\n%s", plain)
		}
		assertExtentNote(t, plain, "")
	})

	t.Run("window clips rows — total in header, the rest below", func(t *testing.T) {
		// 75 rows, total=75, height=24 → 20 content lines → ten issues drawn,
		// the other 65 noted on the bottom border.
		state := makeState(75, 75, true, 24)
		plain := testui.AnsiEscapePattern.ReplaceAllString(Render(state), "")

		if !strings.Contains(plain, " 75 ─╮") {
			t.Fatalf("expected the total '75' in header when window clips rows, got:\n%s", plain)
		}
		assertExtentNote(t, plain, "65 more")
		if strings.Contains(plain, "75+") {
			t.Fatalf("clipped rows must not render lower-bound '75+', got:\n%s", plain)
		}
	})

	t.Run("truncated list shows the total and the unloaded rest below", func(t *testing.T) {
		// 50 loaded rows, 75 total, TotalIsExact=false, tall terminal → all 50 fit.
		// Content = height-4 = 100 lines, so all 50 two-line rows fit.
		// The header shows 75; the 25 not loaded yet are "25 more" below.
		state := makeState(50, 75, false, 104)
		plain := testui.AnsiEscapePattern.ReplaceAllString(Render(state), "")

		if !strings.Contains(plain, " 75 ─╮") {
			t.Fatalf("expected the total '75' in header, got:\n%s", plain)
		}
		assertExtentNote(t, plain, "25 more")
		if strings.Contains(plain, "75+") {
			t.Fatalf("truncated list must not render exact count as lower-bound '75+', got:\n%s", plain)
		}
	})
}

// TestRenderLargeColumnScrollWindowGolden verifies the board renderer with a
// large column + non-zero ScrollOffset. The header must show the total, the
// bottom border the issues outside the window, and the visible rows must match
// the scroll window (offset=20, four two-line rows and half a fifth).
func TestRenderLargeColumnScrollWindowGolden(t *testing.T) {
	t.Parallel()

	// 50 rows, ScrollOffset=20, height=13 → innerHeight=9 → window shows rows 20..23
	// and the title of row 24, which is not drawn whole.
	const rowCount = 50
	issues := make([]domain.IssueSummary, rowCount)
	for i := range issues {
		issues[i] = domain.IssueSummary{
			ID:    fmt.Sprintf("tm-%d", i),
			Title: fmt.Sprintf("Issue number %d", i),
			Type:  "task",
		}
	}

	state := State{
		Placeholder:   "filter issues",
		FocusedColumn: 0,
		Width:         80,
		Height:        13,
		Columns: []Column{{
			Title:        "Ready",
			Rows:         issues,
			SelectedRow:  20,
			ScrollOffset: 20,
			Total:        rowCount,
			TotalIsExact: true,
		}},
	}

	rendered := Render(state)
	plain := testui.AnsiEscapePattern.ReplaceAllString(rendered, "")

	// The header keeps the total; the bottom border counts the 20 issues above
	// the window and the 26 below it, the half-drawn row 24 among them.
	if !strings.Contains(plain, " 50 ─╮") {
		t.Errorf("expected the total '50' in header, got:\n%s", plain)
	}
	assertExtentNote(t, plain, "20 earlier · 26 more")

	// First row in window must be row 20.
	if !strings.Contains(plain, "number 20") {
		t.Errorf("expected row 20 to be first visible, got:\n%s", plain)
	}

	// Row 0 must NOT appear (before the window).
	if strings.Contains(plain, "number 0") {
		t.Errorf("expected row 0 to be hidden by scroll, got:\n%s", plain)
	}

	// Row 25 must NOT appear (after the window).
	if strings.Contains(plain, "number 25") {
		t.Errorf("expected row 25 to be below the window, got:\n%s", plain)
	}

	testui.AssertMatchesGoldenStripANSI(t, []byte(rendered), "large_column_window_w80.golden")
}

// TestRenderDoneLoadingMore verifies the "load more in flight" affordance: when
// col.Loading=true, ScrollOffset>0, and rows are present (60 of 736 loaded),
// the renderer shows real rows plus a skeleton row at the bottom of the visible
// window, the header reads the total "736", and the bottom border notes
// nothing while the page loads. The skeleton row is as tall as an
// issue row and follows the last issue, so the window is scrolled to the end of
// the loaded rows.
func TestRenderDoneLoadingMore(t *testing.T) {
	t.Parallel()

	const rowCount = 60
	issues := make([]domain.IssueSummary, rowCount)
	for i := range issues {
		issues[i] = domain.IssueSummary{
			ID:     fmt.Sprintf("tm-done-%d", i),
			Title:  fmt.Sprintf("Closed issue %d", i),
			Type:   "task",
			Status: "closed",
		}
	}

	state := State{
		Placeholder:   "filter issues",
		FocusedColumn: 0,
		Width:         80,
		Height:        24,
		Columns: []Column{{
			Title:        "Done",
			Rows:         issues,
			SelectedRow:  58,
			ScrollOffset: 51,
			Total:        736,
			TotalIsExact: false,
			Loading:      true,
		}},
	}

	rendered := Render(state)
	plain := testui.AnsiEscapePattern.ReplaceAllString(rendered, "")

	// The header shows the real total, not the loaded count, and the bottom
	// border has no note while the page loads.
	if !strings.Contains(plain, " 736 ─╮") || strings.Contains(plain, "60 of") {
		t.Errorf("expected the total '736' header badge, got:\n%s", plain)
	}
	assertExtentNote(t, plain, "")

	// Selected row 58 must be visible with the cursor indicator on both lines.
	testui.AssertContainsAll(t, plain, selectedGutter+"T Closed issue 58", selectedGutter+"  P0 CLS tm-done-58")

	// Skeleton row affordance must appear at the bottom of the visible window,
	// with every line of a row.
	skeletonLines := 0
	for _, line := range strings.Split(plain, "\n") {
		if strings.Contains(line, issuerow.SkeletonGlyph) {
			skeletonLines++
		}
	}
	if skeletonLines != issuerow.Height {
		t.Errorf("expected a %d-line skeleton row affordance in load-more state, got %d lines:\n%s", issuerow.Height, skeletonLines, plain)
	}

	// Rows before the scroll window must NOT be visible.
	if strings.Contains(plain, "Closed issue 0") {
		t.Errorf("expected row 0 to be hidden by scroll window, got:\n%s", plain)
	}

	testui.AssertMatchesGoldenStripANSI(t, []byte(rendered), "done_loading_more_w80.golden")
}

// TestRenderDoneDeepNavigation verifies the last-page loaded state: Done column
// with 60 of 60 issues loaded (TotalIsExact=true), Selected at the very end
// (row 58). The cursor must be visible and the header must read "60" — no "of M"
// suffix because TotalIsExact=true and all rows fit in the terminal.
func TestRenderDoneDeepNavigation(t *testing.T) {
	t.Parallel()

	const rowCount = 60
	issues := make([]domain.IssueSummary, rowCount)
	for i := range issues {
		issues[i] = domain.IssueSummary{
			ID:     fmt.Sprintf("tm-done-%d", i),
			Title:  fmt.Sprintf("Closed issue %d", i),
			Type:   "task",
			Status: "closed",
		}
	}

	// Use a tall terminal (height=124 → innerHeight=120) so all 60 two-line
	// rows fit in the window without clipping; this lets the header show the
	// exact count.
	state := State{
		Placeholder:   "filter issues",
		FocusedColumn: 0,
		Width:         80,
		Height:        124,
		Columns: []Column{{
			Title:        "Done",
			Rows:         issues,
			SelectedRow:  58,
			ScrollOffset: 0,
			Total:        60,
			TotalIsExact: true,
			Loading:      false,
		}},
	}

	rendered := Render(state)
	plain := testui.AnsiEscapePattern.ReplaceAllString(rendered, "")

	// Header must show exact count only — no "of M" suffix.
	if !strings.Contains(plain, "60") {
		t.Errorf("expected exact count '60' in header, got:\n%s", plain)
	}
	if strings.Contains(plain, "of 60") {
		t.Errorf("expected no 'of M' suffix when TotalIsExact and all rows visible, got:\n%s", plain)
	}

	// Cursor must be visible on both lines of the selected row, 58 (second
	// from last).
	testui.AssertContainsAll(t, plain, selectedGutter+"T Closed issue 58", selectedGutter+"  P0 CLS tm-done-58")

	testui.AssertMatchesGoldenStripANSI(t, []byte(rendered), "done_deep_navigation_w80.golden")
}

// TestRenderErrorRowPinnedAboveScrolledWindow locks in FIX #6: when a column
// has BOTH an inline error row AND a scrolled issue window (ScrollOffset > 0),
// the error row must stay pinned at the top and the scroll window must apply to
// the issue rows only (the error row counts against innerHeight).
//
// The pre-fix renderer treated ScrollOffset (an issue index) as a raw offset
// into the rendered-rows slice — which already includes the prepended error row
// — so the window shifted up by one: the error row was sliced off entirely and
// the issue immediately ABOVE the intended window top leaked in.
//
// Layout: Height=11 -> columnHeight=9 -> innerHeight=7. With the error row
// pinned, six lines are left: three two-line issues. ScrollOffset=13 puts
// issues 13..15 in the window; SelectedRow=15 is the last visible issue.
//
//   - Buggy:  the raw offset slices the error row off and shifts the window up.
//   - Fixed:  [load failed] + issues 13..15.
//
// Discriminating assertions (fail if the fix is reverted): the pinned error row
// is present (buggy slices it off) and off-window issue 12 is absent (buggy
// leaks it via the one-row shift). The selected issue 15 is asserted present to
// pin the intended bottom edge.
func TestRenderErrorRowPinnedAboveScrolledWindow(t *testing.T) {
	t.Parallel()

	const rowCount = 20
	issues := make([]domain.IssueSummary, rowCount)
	for i := range issues {
		issues[i] = domain.IssueSummary{
			ID:    fmt.Sprintf("tm-%02d", i),
			Title: fmt.Sprintf("Issue marker %02d", i),
			Type:  "task",
		}
	}

	state := State{
		Placeholder:   "filter issues",
		FocusedColumn: 0,
		Width:         80,
		Height:        11,
		Columns: []Column{{
			Title:        "Done",
			Rows:         issues,
			SelectedRow:  15,
			ScrollOffset: 13,
			Error:        "taskmgr query timed out",
			Total:        rowCount,
			TotalIsExact: true,
		}},
	}

	plain := testui.AnsiEscapePattern.ReplaceAllString(Render(state), "")

	// (a) The pinned error row must survive the scroll window. The pre-fix
	// renderer sliced it off the top whenever ScrollOffset > 0.
	if !strings.Contains(plain, "│  load failed: taskmgr query timed out") {
		t.Errorf("expected pinned error row 'load failed' alongside scrolled issues, got:\n%s", plain)
	}

	// (b) The selected issue (the last visible issue) must be present, with
	// both of its lines, and the bottom border counts the issues on either
	// side of the window: the error row is not one of them.
	testui.AssertContainsAll(t, plain, selectedGutter+"T Issue marker 15", selectedGutter+"  P0 --- tm-15")
	assertExtentNote(t, plain, "13 earlier · 4 more")

	// (c) Off-by-one leak: issue 12 sits one row above the intended window top.
	// The fix keeps it out of view; the buggy raw-offset slice pulled it in.
	if strings.Contains(plain, "marker 12") || strings.Contains(plain, "tm-12") {
		t.Errorf("issue 12 is above the scroll window and must not appear (one-row shift), got:\n%s", plain)
	}

	// Issue 16 is below the window and must never appear (bottom-edge sanity).
	if strings.Contains(plain, "marker 16") {
		t.Errorf("issue 16 is below the scroll window and must not appear, got:\n%s", plain)
	}
}

func assertEqualColumnHeights(t *testing.T, view string) {
	t.Helper()

	lines := strings.Split(strings.TrimSuffix(view, "\n"), "\n")
	if len(lines) <= headLines {
		t.Fatalf("expected multi-line board view, got:\n%s", view)
	}

	columnLines := lines[headLines:]
	maxPipes := 0
	for _, line := range columnLines {
		count := strings.Count(line, "│")
		if count > maxPipes {
			maxPipes = count
		}
	}
	if maxPipes < 2 {
		t.Fatalf("expected bordered columns in board view, got:\n%s", view)
	}

	for _, line := range columnLines {
		count := strings.Count(line, "│")
		if count != 0 && count != maxPipes {
			t.Fatalf("expected equal-height visible columns, inconsistent bordered row %q in view:\n%s", line, view)
		}
	}
}

// TestRenderFitsEveryWidth: a screen narrower than a readable column gets a
// board no wider than itself, the column frame closed on the right.
func TestRenderFitsEveryWidth(t *testing.T) {
	t.Parallel()

	rows := []domain.IssueSummary{
		{ID: "demo-087le", Title: "Ready work 15", Type: "task", Status: "open", Priority: 2},
		{ID: "demo-1x2y3", Title: "Ready work 16", Type: "task", Status: "open", Priority: 2},
		{ID: "demo-4z5w6", Title: "Ready work 17", Type: "task", Status: "open", Priority: 2},
	}
	for width := 1; width <= 40; width++ {
		plain := testui.AnsiEscapePattern.ReplaceAllString(Render(State{
			Placeholder: "filter issues",
			Width:       width,
			Height:      8,
			Columns:     []Column{{Title: "Not Ready", Rows: rows, Total: 3, TotalIsExact: true}},
		}), "")
		lines := strings.Split(plain, "\n")
		for i, line := range lines {
			if got := lipgloss.Width(line); got > width {
				t.Errorf("width %d: line %d is %d cells wide: %q", width, i, got, line)
			}
		}
		if width < styles.MinFormSectionWidth {
			continue
		}
		for _, line := range lines[headLines:] {
			if !strings.HasSuffix(line, "╮") && !strings.HasSuffix(line, "│") && !strings.HasSuffix(line, "╯") {
				t.Errorf("width %d: the column is not closed on the right: %q\n%s", width, line, plain)
			}
		}
	}
}

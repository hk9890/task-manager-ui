package detail

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/hk9890/task-manager-ui/internal/domain"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/issuerow"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

func TestRenderMinimalGolden(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-1",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:       "tm-1",
				Title:    "Minimal detail",
				Status:   "open",
				Type:     "task",
				Priority: 1,
			},
		},
		Width: 120,
	})

	testui.AssertMatchesGolden(t, []byte(view), "minimal_w120.golden")
}

func TestRenderFullGolden(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-22",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:        "tm-22",
				Title:     "Full detail sample",
				Status:    "in_progress",
				Type:      "feature",
				Priority:  2,
				Assignee:  "alice",
				Labels:    []string{"backend", "ui"},
				CreatedAt: mustTime(t, "2026-04-01T12:00:00Z"),
				UpdatedAt: mustTime(t, "2026-04-05T11:00:00Z"),
			},
			Creator:     "hans",
			Description: "Ship issue detail rendering for standalone mode.\nKeep shell-owned selection state.",
			Notes:       "Reference donor rendering patterns only.",
			ClosedAt:    mustTime(t, "2026-04-09T08:00:00Z"),
			CloseReason: "completed",
			Comments: []domain.IssueComment{
				{ID: "c-1", Author: "reviewer", Body: "Looks good to me", CreatedAt: mustTime(t, "2026-04-05T11:00:00Z")},
			},
			BlockedBy: []domain.IssueReference{{ID: "tm-10", Title: "Data model update"}},
			Blocks:    []domain.IssueReference{{ID: "tm-30", Title: "Integration checks"}},
			Related:   []domain.IssueReference{{ID: "tm-44", Title: "Renderer cleanup"}},
		},
		Width: 120,
	})

	testui.AssertMatchesGolden(t, []byte(view), "full_w120.golden")
}

func TestRenderCommentsGolden(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-77",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:       "tm-77",
				Title:    "Comments heavy issue",
				Status:   "open",
				Type:     "bug",
				Priority: 0,
			},
			Description: "Short description",
			Comments: []domain.IssueComment{
				{ID: "c-2", Author: "bob", Body: "Second chronologically", CreatedAt: mustTime(t, "2026-04-05T12:00:00Z")},
				{ID: "c-1", Author: "alice", Body: "First chronologically", CreatedAt: mustTime(t, "2026-04-05T10:00:00Z")},
				{ID: "c-3", Body: "", CreatedAt: time.Time{}},
			},
		},
		Width: 100,
	})

	testui.AssertMatchesGolden(t, []byte(view), "comments_w100.golden")
}

func TestRenderDependencyRichGolden(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-88",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:       "tm-88",
				Title:    "Dependency rich issue",
				Status:   "blocked",
				Type:     "task",
				Priority: 1,
			},
			Description: "Dependency context check",
			BlockedBy: []domain.IssueReference{
				{ID: "tm-5", Title: "Upstream gate"},
				{ID: "tm-1", Title: "Auth migration"},
			},
			Blocks: []domain.IssueReference{
				{ID: "tm-12", Title: "Release docs"},
				{ID: "tm-9", Title: "UI polish"},
			},
			Related: []domain.IssueReference{
				{ID: "tm-100", Title: "Planning umbrella"},
				{ID: "tm-42", Title: "Search sync"},
			},
		},
		Width: 100,
	})

	testui.AssertMatchesGolden(t, []byte(view), "dependency_rich_w100.golden")
}

func TestRenderDependencyRowsHighlightSelectedIssue(t *testing.T) {
	// Use TrueColor so the subject background style would emit ANSI escapes if present.
	testui.ForceTrueColor(t)

	view := Render(State{
		SelectionID: "tm-88",
		Detail: domain.IssueDetail{
			Summary:   domain.IssueSummary{ID: "tm-88", Title: "Dependency rich issue", Status: "blocked", Type: "task", Priority: 1},
			BlockedBy: []domain.IssueReference{{ID: "tm-1", Title: "Auth migration"}},
			Blocks:    []domain.IssueReference{{ID: "tm-9", Title: "UI polish"}},
			Related:   []domain.IssueReference{{ID: "tm-42", Title: "Search sync"}},
		},
		BrowserSelectedIssueID: "tm-9",
		FocusPane:              FocusPaneDependencies,
		Width:                  100,
	})

	// The movable cursor row uses the app-wide selection prefix.
	plain := testui.AnsiEscapePattern.ReplaceAllString(view, "")
	if !strings.Contains(plain, selectionGutter()) {
		t.Fatalf("expected cursor row to carry the %q selection prefix, got:\n%s", selectionGutter(), plain)
	}
	if !strings.Contains(plain, "tm-9") {
		t.Fatalf("expected cursor issue tm-9 to appear in deps pane, got:\n%s", plain)
	}
}

func TestRenderCompactGolden(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-22",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:       "tm-22",
				Title:    "Full detail sample",
				Status:   "in_progress",
				Type:     "feature",
				Priority: 2,
				Assignee: "alice",
				Labels:   []string{"backend", "ui"},
			},
			Description: "Ship issue detail rendering for standalone mode.\nKeep shell-owned selection state.",
			Comments:    []domain.IssueComment{{ID: "c-1", Author: "reviewer", Body: "Looks good to me", CreatedAt: mustTime(t, "2026-04-05T11:00:00Z")}},
			BlockedBy:   []domain.IssueReference{{ID: "tm-10", Title: "Data model update"}},
			Blocks:      []domain.IssueReference{{ID: "tm-30", Title: "Integration checks"}},
			Related:     []domain.IssueReference{{ID: "tm-44", Title: "Renderer cleanup"}},
		},
		Width:   56,
		Compact: true,
	})

	testui.AssertMatchesGolden(t, []byte(view), "compact_w56.golden")
}

func TestRenderCompactClosedDurationGolden(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-23",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:        "tm-23",
				Title:     "Closed compact duration sample",
				Status:    "closed",
				Type:      "bug",
				Priority:  1,
				Assignee:  "alice",
				CreatedAt: mustTime(t, "2026-04-01T12:00:00Z"),
			},
			Creator:     "hans",
			ClosedAt:    mustTime(t, "2026-04-03T14:30:00Z"),
			CloseReason: "completed",
			Description: "Closed issue includes duration in metadata rail.",
		},
		Width:   56,
		Compact: true,
	})

	testui.AssertMatchesGolden(t, []byte(view), "compact_closed_duration_w56.golden")
}

func TestRenderCompactWithChildrenGolden(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-epic-compact",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:       "tm-epic-compact",
				Title:    "Epic with children compact",
				Status:   "in_progress",
				Type:     "epic",
				Priority: 1,
				Assignee: "alice",
			},
			Description: "An epic summary for the compact surface.",
			BlockedBy:   []domain.IssueReference{{ID: "tm-10", Title: "Gate issue"}},
			Children: []domain.IssueReference{
				{ID: "tm-c1", Title: "Child one", Type: "task", Priority: 2, Status: "open"},
				{ID: "tm-c2", Title: "Child two", Type: "task", Priority: 2, Status: "in_progress"},
				{ID: "tm-c3", Title: "Child three", Type: "task", Priority: 3, Status: "open"},
			},
		},
		Width:   56,
		Compact: true,
	})

	testui.AssertMatchesGolden(t, []byte(view), "compact_with_children_w56.golden")
}

func TestRenderWideThreeColumnGolden(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-wide",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:       "tm-wide",
				Title:    "Wide layout sample",
				Status:   "in_progress",
				Type:     "feature",
				Priority: 1,
			},
			Description: "Three column layout should render related rail on wide terminals.",
			Notes:       "Inline related work section should be suppressed when rail is active.",
			ParentGroupBrowser: domain.ParentGroupBrowserContext{
				Parent: domain.IssueReference{ID: "tm-parent", Title: "Parent epic"},
			},
			BlockedBy: []domain.IssueReference{
				{ID: "tm-1", Title: "Auth migration", Type: "task", Priority: 1, Status: "blocked"},
			},
			Blocks: []domain.IssueReference{
				{ID: "tm-2", Title: "Docs update", Type: "docs", Priority: 2, Status: "open"},
			},
			Related: []domain.IssueReference{
				{ID: "tm-3", Title: "Renderer cleanup", Type: "chore", Priority: 3, Status: "open"},
			},
		},
		// The currently-viewed issue (tm-wide) is excluded from the browser panel;
		// the navigable list is the flattened dependency rows followed by the
		// parent row (no siblings). The cursor sits on the parent.
		BrowserItems: []domain.IssueReference{
			{ID: "tm-1", Title: "Auth migration"},
			{ID: "tm-2", Title: "Docs update"},
			{ID: "tm-3", Title: "Renderer cleanup"},
			{ID: "tm-parent", Title: "Parent epic"},
		},
		BrowserSelectedIssueID: "tm-parent",
		Width:                  InspectorThreeColumnMinWidth,
	})

	testui.AssertMatchesGolden(t, []byte(view), "wide_three_column_w3col.golden")
}

func TestRenderFallbackKeepsInlineRelatedWorkGolden(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-fallback",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:       "tm-fallback",
				Title:    "Fallback inline related work",
				Status:   "open",
				Type:     "task",
				Priority: 2,
			},
			Description: "Below wide breakpoint should keep inline related work section.",
			BlockedBy:   []domain.IssueReference{{ID: "tm-11", Title: "Dependency A"}},
			Blocks:      []domain.IssueReference{{ID: "tm-12", Title: "Dependency B"}},
			Related:     []domain.IssueReference{{ID: "tm-13", Title: "Dependency C"}},
		},
		Width: InspectorThreeColumnMinWidth - 1,
	})

	testui.AssertMatchesGolden(t, []byte(view), "fallback_inline_related_work_w3col_less1.golden")
}

func TestRenderUsesTwoColumnInspectorAtBreakpoint(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-22",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:       "tm-22",
				Title:    "Two column sample",
				Status:   "in_progress",
				Type:     "feature",
				Priority: 2,
				Assignee: "alice",
				Labels:   []string{"backend", "ui"},
			},
			Description: "Ship issue detail rendering for standalone mode.",
		},
		Width: InspectorTwoColumnMinWidth,
	})

	if !strings.Contains(view, "Dependencies") || !strings.Contains(view, "Content") || !strings.Contains(view, "Details") {
		t.Fatalf("expected three-pane layout headings at width %d, got:\n%s", InspectorTwoColumnMinWidth, view)
	}
}

func TestRenderResponsiveLayoutBelowLegacyBreakpoints(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-23",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:       "tm-23",
				Title:    "Single column sample",
				Status:   "open",
				Type:     "task",
				Priority: 1,
			},
			Description: "Description body",
		},
		Width: InspectorTwoColumnMinWidth - 1,
	})

	if !strings.Contains(view, "Dependencies") || !strings.Contains(view, "Content") || !strings.Contains(view, "Details") {
		t.Fatalf("expected responsive detail layout headings below breakpoint, got:\n%s", view)
	}
	if strings.Index(view, "╭─ Content") > strings.Index(view, "╭─ Dependencies") {
		t.Fatalf("expected content pane to render above bottom rails below breakpoint, got:\n%s", view)
	}
	if !strings.Contains(view, "Description") || !strings.Contains(view, "Description body") {
		t.Fatalf("expected readable content section below breakpoint, got:\n%s", view)
	}
}

func TestRenderTwoColumnUsesFixedMetadataRailWidth(t *testing.T) {
	t.Parallel()

	_, metadata := splitInspectorWidths(InspectorTwoColumnMinWidth)
	if metadata != 32 {
		t.Fatalf("expected fixed metadata rail width 32, got %d", metadata)
	}
}

func TestRenderThreeColumnRailWidthsStayInApprovedRange(t *testing.T) {
	t.Parallel()

	left, _, metadata := splitThreeColumnWidths(InspectorThreeColumnMinWidth)
	if left < leftRailMinWidth || left > leftRailMaxWidth {
		t.Fatalf("expected left rail in [%d,%d], got %d", leftRailMinWidth, leftRailMaxWidth, left)
	}
	if metadata != 32 {
		t.Fatalf("expected metadata rail width 32, got %d", metadata)
	}
}

func TestSplitThreePaneWidthsTargetsQuarterLeftRailAtCommonTerminalSizes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		total int
	}{
		{name: "120 columns", total: 120},
		{name: "160 columns", total: 160},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			left, _, metadata := splitThreePaneWidths(tc.total)
			available := tc.total - (detailColumnGap * 2)
			expected := textutil.Clamp(available/4, leftRailMinWidth, leftRailMaxWidth)
			if left != expected {
				t.Fatalf("expected left rail %d for total=%d, got %d", expected, tc.total, left)
			}
			if metadata != metadataRailWidth {
				t.Fatalf("expected metadata rail width %d for total=%d, got %d", metadataRailWidth, tc.total, metadata)
			}
		})
	}
}

func TestRenderWideLayoutWithoutBrowserFallsBackToPairedContentMetadata(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-rail",
		Detail: domain.IssueDetail{
			Summary:     domain.IssueSummary{ID: "tm-rail", Title: "Rail", Status: "open", Type: "task", Priority: 1},
			Description: "desc",
			BlockedBy:   []domain.IssueReference{{ID: "tm-1", Title: "A"}},
			Related:     []domain.IssueReference{{ID: "tm-2", Title: "B"}},
		},
		Width: InspectorThreeColumnMinWidth,
	})

	if strings.Contains(view, "Issue Browser") {
		t.Fatalf("expected no special left browser without parent-group context, got:\n%s", view)
	}
	if strings.Contains(view, "Issue Browser") {
		t.Fatalf("expected no special left browser without parent-group context, got:\n%s", view)
	}
	if !strings.Contains(view, "Details") {
		t.Fatalf("expected paired content/metadata layout without browser panel, got:\n%s", view)
	}
}

func TestRenderWideLayoutWithBrowserUsesLeftIssueBrowserPanel(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-child",
		Detail: domain.IssueDetail{
			Summary:     domain.IssueSummary{ID: "tm-child", Title: "Child", Status: "open", Type: "task", Priority: 1},
			Description: "desc",
			ParentGroupBrowser: domain.ParentGroupBrowserContext{
				Parent: domain.IssueReference{ID: "tm-parent", Title: "Parent"},
			},
		},
		// Parent-only: the navigable list contains just the parent row; the
		// cursor sits on it. Siblings/self are no longer surfaced.
		BrowserItems: []domain.IssueReference{
			{ID: "tm-parent", Title: "Parent"},
		},
		BrowserSelectedIssueID: "tm-parent",
		Width:                  InspectorThreeColumnMinWidth,
	})

	if !strings.Contains(view, "Dependencies") {
		t.Fatalf("expected left dependencies panel in wide layout, got:\n%s", view)
	}
	if !strings.Contains(view, "Parent · 1") {
		t.Fatalf("expected parent group (parent only, no siblings) in dependencies panel, got:\n%s", view)
	}
}

func TestRenderDependenciesOmitsParentGroupWhenNoParent(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-main",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{ID: "tm-main", Title: "Main", Status: "open", Type: "task", Priority: 1},
			BlockedBy: []domain.IssueReference{
				{ID: "tm-1", Title: "A"},
			},
			Blocks: []domain.IssueReference{
				{ID: "tm-2", Title: "B"},
			},
			Related: []domain.IssueReference{
				{ID: "tm-3", Title: "C"},
			},
		},
		BrowserItems: []domain.IssueReference{
			{ID: "tm-1", Title: "A"},
			{ID: "tm-2", Title: "B"},
			{ID: "tm-3", Title: "C"},
		},
		Width: InspectorThreeColumnMinWidth,
	})

	if strings.Contains(view, "Parent ·") {
		t.Fatalf("expected dependency-only view to omit the parent group, got:\n%s", view)
	}
}

func TestDependencyGroupsDeduplicateIssueIDsAcrossVisibleGroups(t *testing.T) {
	t.Parallel()

	groups := dependencyGroups(domain.IssueDetail{
		BlockedBy: []domain.IssueReference{{ID: "tm-1", Title: "Blocker"}},
		Blocks:    []domain.IssueReference{{ID: "tm-2", Title: "Blocked child"}},
		Related: []domain.IssueReference{
			{ID: "tm-1", Title: "Duplicate from blocked-by"},
			{ID: "tm-3", Title: "Related unique"},
		},
	}, nil)

	// Now 4 groups: Blocked by, Blocks, Related, Children (Children is empty here).
	if got := len(groups); got != 4 {
		t.Fatalf("expected 4 dependency groups, got %d", got)
	}
	if got := len(groups[0].Refs); got != 1 || groups[0].Refs[0].ID != "tm-1" {
		t.Fatalf("expected blocked-by to keep tm-1 once, got %#v", groups[0].Refs)
	}
	if got := len(groups[1].Refs); got != 1 || groups[1].Refs[0].ID != "tm-2" {
		t.Fatalf("expected blocks to keep tm-2 once, got %#v", groups[1].Refs)
	}
	if got := len(groups[2].Refs); got != 1 || groups[2].Refs[0].ID != "tm-3" {
		t.Fatalf("expected related to drop duplicate tm-1 and keep tm-3, got %#v", groups[2].Refs)
	}
	if got := len(groups[3].Refs); got != 0 {
		t.Fatalf("expected children to be empty (none provided), got %#v", groups[3].Refs)
	}
}

func TestRenderDependenciesPaneLinesDoNotRenderDuplicateIssueRowsAcrossGroups(t *testing.T) {
	t.Parallel()

	lines := renderDependenciesPaneLines(domain.IssueDetail{
		BlockedBy: []domain.IssueReference{{ID: "tm-1", Title: "Blocker"}},
		Blocks:    []domain.IssueReference{{ID: "tm-2", Title: "Blocked child"}},
		Related: []domain.IssueReference{
			{ID: "tm-1", Title: "Duplicate from blocked-by"},
			{ID: "tm-3", Title: "Related unique"},
		},
	}, nil, "tm-3", 80, false, 0)

	joined := strings.Join(lines, "\n")
	if got := strings.Count(joined, "tm-1"); got != 1 {
		t.Fatalf("expected duplicate dependency row tm-1 to render once, got %d occurrences in:\n%s", got, joined)
	}
	if !strings.Contains(joined, "Related · 1") {
		t.Fatalf("expected related group count to reflect de-duplicated rows, got:\n%s", joined)
	}
}

func TestRenderUsesMarkdownRendererForDescriptionAndNotes(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-90",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:       "tm-90",
				Title:    "Markdown check",
				Status:   "open",
				Type:     "task",
				Priority: 1,
			},
			Description: "# Ship markdown\n\n- first\n- second",
			Notes:       "## Follow up\n\n[link](https://example.com)",
		},
		Width:  90,
		Height: 40,
	})

	plain := testui.AnsiEscapePattern.ReplaceAllString(view, "")
	for _, want := range []string{"Ship markdown", "first", "Follow up", "link"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("expected %q in rendered markdown detail:\n%s", want, plain)
		}
	}
}

func TestRenderUsesMarkdownRendererForCommentBodies(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-91",
		Detail: domain.IssueDetail{
			Summary:     domain.IssueSummary{ID: "tm-91", Title: "Comment plain text", Status: "open", Type: "task", Priority: 1},
			Description: "Plain",
			Comments: []domain.IssueComment{
				{ID: "c-1", Author: "alice", Body: "- literal markdown-like bullet", CreatedAt: mustTime(t, "2026-04-05T10:00:00Z")},
			},
		},
		Width:  100,
		Height: 40,
	})

	plain := testui.AnsiEscapePattern.ReplaceAllString(view, "")
	if !strings.Contains(plain, "literal markdown-like bullet") {
		t.Fatalf("expected markdown-rendered comment text to be present, got:\n%s", plain)
	}
}

func TestRenderCommentsOrdersNewestFirst(t *testing.T) {
	t.Parallel()

	lines, _, _ := renderComments([]domain.IssueComment{
		{ID: "c-old", Author: "old", Body: "older", CreatedAt: mustTime(t, "2026-04-05T10:00:00Z")},
		{ID: "c-new", Author: "new", Body: "newer", CreatedAt: mustTime(t, "2026-04-05T11:00:00Z")},
	}, 80, -1)

	joined := strings.Join(lines, "\n")
	newIndex := strings.Index(joined, "new · 2026-04-05 11:00")
	oldIndex := strings.Index(joined, "old · 2026-04-05 10:00")
	if newIndex == -1 || oldIndex == -1 {
		t.Fatalf("expected both comment headers, got:\n%s", joined)
	}
	if newIndex >= oldIndex {
		t.Fatalf("expected newest comment header first, got:\n%s", joined)
	}
}

// TestRenderCommentsTieBreakByIDDescending pins the documented tie-break
// (docs/CODING.md "Comment ordering"): when two comments share a CreatedAt,
// they sort by ID descending. Input order is c-a then c-b; without the
// tie-break the stable sort would keep c-a first, so this fails if the
// tie-break is dropped or inverted.
func TestRenderCommentsTieBreakByIDDescending(t *testing.T) {
	t.Parallel()

	ts := mustTime(t, "2026-04-05T10:00:00Z")
	lines, _, _ := renderComments([]domain.IssueComment{
		{ID: "c-a", Author: "alpha", Body: "first added", CreatedAt: ts},
		{ID: "c-b", Author: "bravo", Body: "second added", CreatedAt: ts},
	}, 80, -1)

	joined := strings.Join(lines, "\n")
	bIndex := strings.Index(joined, "bravo · 2026-04-05 10:00")
	aIndex := strings.Index(joined, "alpha · 2026-04-05 10:00")
	if aIndex == -1 || bIndex == -1 {
		t.Fatalf("expected both comment headers, got:\n%s", joined)
	}
	if bIndex >= aIndex {
		t.Fatalf("expected higher-ID comment (c-b/bravo) first on CreatedAt tie, got:\n%s", joined)
	}
}

func TestRenderCommentsElidesVeryLongLogLikeBodiesWithMarker(t *testing.T) {
	t.Parallel()

	bodyLines := []string{"$ go test ./..."}
	for i := 0; i < 80; i++ {
		bodyLines = append(bodyLines, "FAIL\tgithub.com/hk9890/task-manager-ui/internal/ui/details\t0.123s")
	}
	body := strings.Join(bodyLines, "\n")

	lines, _, _ := renderComments([]domain.IssueComment{
		{ID: "c-1", Author: "alice", Body: body, CreatedAt: mustTime(t, "2026-04-05T11:00:00Z")},
	}, 96, -1)

	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "… (+") || !strings.Contains(joined, "lines elided)") {
		t.Fatalf("expected elision marker in long comment, got:\n%s", joined)
	}
	if !strings.Contains(joined, "├─ output") || !strings.Contains(joined, "│ ") {
		t.Fatalf("expected framed log-like comment presentation, got:\n%s", joined)
	}
}

func TestRenderCommentsExpandsTabsForReadableOutput(t *testing.T) {
	t.Parallel()

	lines, _, _ := renderComments([]domain.IssueComment{
		{ID: "c-1", Author: "alice", Body: "FAIL\tpackage/name\t0.01s", CreatedAt: mustTime(t, "2026-04-05T11:00:00Z")},
	}, 96, -1)

	joined := strings.Join(lines, "\n")
	if strings.Contains(joined, "\t") {
		t.Fatalf("expected tabs to be expanded, got:\n%s", joined)
	}
	if !strings.Contains(joined, "FAIL    package/name    0.01s") {
		t.Fatalf("expected expanded tab spacing in rendered output, got:\n%s", joined)
	}
}

func TestRenderCommentHeavyMarkdownStaysPaneBounded(t *testing.T) {
	t.Parallel()

	veryLong := strings.Repeat("0123456789", 30)
	body := strings.Join([]string{
		"```text",
		veryLong,
		veryLong,
		"```",
	}, "\n")

	state := State{
		SelectionID: "tm-ansi-overflow",
		Detail: domain.IssueDetail{
			Summary:     domain.IssueSummary{ID: "tm-ansi-overflow", Title: "ANSI bounded comments", Status: "open", Type: "bug", Priority: 1},
			Description: "Description",
			Comments: []domain.IssueComment{
				{ID: "c-1", Author: "alice", Body: body, CreatedAt: mustTime(t, "2026-04-05T10:00:00Z")},
			},
		},
		Width:  100,
		Height: 22,
	}

	view := Render(state)
	lines := strings.Split(view, "\n")
	for i, line := range lines {
		if got := lipgloss.Width(line); got > state.Width {
			t.Fatalf("line %d exceeds detail width (%d > %d): %q", i+1, got, state.Width, testui.AnsiEscapePattern.ReplaceAllString(line, ""))
		}
	}

	plain := testui.AnsiEscapePattern.ReplaceAllString(view, "")
	if !strings.Contains(plain, "Comments (1 · newest first)") {
		t.Fatalf("expected comments section to render, got:\n%s", plain)
	}
}

func TestRenderShowsTheConfiguredKeysOnTheContentButtons(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-keys",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{ID: "tm-keys", Title: "Configured keys", Status: "open", Type: "task", Priority: 1},
		},
		ButtonKeys: ButtonKeys{EditIssue: "ctrl+e", AddComment: "ctrl+a"},
		Width:      120,
	})

	plain := testui.AnsiEscapePattern.ReplaceAllString(view, "")
	for _, want := range []string{"edit ctrl+e", "add ctrl+a"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("expected the button %q in view:\n%s", want, plain)
		}
	}
}

func TestRenderReturnsFallbackBelowMinWidth(t *testing.T) {
	t.Parallel()

	state := State{
		SelectionID: "tm-narrow",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:     "tm-narrow",
				Title:  "Narrow terminal",
				Status: "open",
				Type:   "task",
			},
		},
		Width: 20,
	}

	got := Render(state)
	if got != "Terminal too narrow" {
		t.Fatalf("expected fallback message at width=20, got:\n%s", got)
	}
}

func TestRenderDoesNotPanicAtExactMinWidth(t *testing.T) {
	t.Parallel()

	state := State{
		SelectionID: "tm-minwidth",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:     "tm-minwidth",
				Title:  "Exact min width",
				Status: "open",
				Type:   "task",
			},
		},
		Width: 30,
	}

	// Must not panic; must not return the fallback message.
	got := Render(state)
	if got == "Terminal too narrow" {
		t.Fatalf("expected normal render at width=30, got fallback message")
	}
}

// TestColdStartSkeletonLayoutStabilityMatchesLoadedDetail verifies that the
// cold-start skeleton render has the same lipgloss.Width and lipgloss.Height
// as a fully-loaded detail render at the same dimensions.  This is the primary
// acceptance criterion for Part A: no layout jump when data arrives.
func TestColdStartSkeletonLayoutStabilityMatchesLoadedDetail(t *testing.T) {
	t.Parallel()

	loadedDetail := domain.IssueDetail{
		Summary: domain.IssueSummary{
			ID:       "tm-99",
			Title:    "Layout stability sample",
			Status:   "open",
			Type:     "task",
			Priority: 2,
		},
		Description: "Some description body.",
	}

	tests := []struct {
		name   string
		width  int
		height int
	}{
		{name: "narrow", width: InspectorTwoColumnMinWidth - 10, height: 24},
		{name: "wide", width: InspectorThreeColumnMinWidth + 20, height: 30},
		{name: "two-column-breakpoint", width: InspectorTwoColumnMinWidth, height: 24},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// Cold-start render: Loading=true, no prior detail (ID="").
			skeletonView := Render(State{
				SelectionID: "tm-99",
				TargetID:    "tm-99",
				Loading:     true,
				Width:       tc.width,
				Height:      tc.height,
			})

			// Loaded render: Loading=false, full detail present.
			loadedView := Render(State{
				SelectionID: "tm-99",
				Detail:      loadedDetail,
				Width:       tc.width,
				Height:      tc.height,
			})

			skeletonW := lipgloss.Width(skeletonView)
			skeletonH := lipgloss.Height(skeletonView)
			loadedW := lipgloss.Width(loadedView)
			loadedH := lipgloss.Height(loadedView)

			if skeletonW != loadedW {
				t.Errorf("width mismatch at %s (w=%d h=%d): skeleton=%d loaded=%d",
					tc.name, tc.width, tc.height, skeletonW, loadedW)
			}
			if skeletonH != loadedH {
				t.Errorf("height mismatch at %s (w=%d h=%d): skeleton=%d loaded=%d",
					tc.name, tc.width, tc.height, skeletonH, loadedH)
			}
		})
	}
}

// TestColdStartSkeletonContainsAllThreePaneSectionHeaders verifies that the
// cold-start skeleton render includes all three pane section header strings.
func TestColdStartSkeletonContainsAllThreePaneSectionHeaders(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		width int
	}{
		{name: "narrow (responsive layout)", width: InspectorTwoColumnMinWidth - 10},
		{name: "wide (three-pane layout)", width: InspectorThreeColumnMinWidth + 20},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			view := Render(State{
				SelectionID: "tm-99",
				TargetID:    "tm-99",
				Loading:     true,
				Width:       tc.width,
				Height:      24,
			})

			for _, header := range []string{"Dependencies", "Content", "Details"} {
				if !strings.Contains(view, header) {
					t.Errorf("expected pane header %q in cold-start skeleton at %s, got:\n%s",
						header, tc.name, view)
				}
			}
		})
	}
}

// TestRenderContentPaneLinesDrawsMetaRowAndRule verifies that an issue summary
// renders with the dashboard-style meta row and the thin rule.
func TestRenderContentPaneLinesDrawsMetaRowAndRule(t *testing.T) {
	t.Parallel()

	t.Run("real issue retains meta row and rule", func(t *testing.T) {
		t.Parallel()

		realDetail := domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:       "tm-test",
				Title:    "Real issue title",
				Status:   "open",
				Type:     "task",
				Priority: 2,
			},
			Description: "Real description.",
		}

		lines := renderContentPaneLines(ContentPaneState{Detail: realDetail}, 80, 20).lines
		joined := strings.Join(lines, "\n")

		// Must contain the thin rule (header separator).
		if !strings.Contains(joined, "─") {
			t.Fatalf("real issue content pane must contain the thin rule; got:\n%s", joined)
		}
		// Must contain the issue ID in the meta row.
		if !strings.Contains(joined, "tm-test") {
			t.Fatalf("real issue content pane must contain the issue ID; got:\n%s", joined)
		}
	})
}

func mustTime(t *testing.T, value string) time.Time {
	t.Helper()

	ts, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatalf("time.Parse(%q): %v", value, err)
	}

	return ts
}

// ---------------------------------------------------------------------------
// Table-driven tests for layout-math functions
// ---------------------------------------------------------------------------

func TestSplitResponsiveLayoutHeights(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		total       int
		wantContent int
		wantBottom  int
	}{
		{name: "zero triggers default", total: 0, wantContent: 14, wantBottom: 10},
		{name: "negative triggers default", total: -5, wantContent: 14, wantBottom: 10},
		{name: "total=1 (tiny)", total: 1, wantContent: 1, wantBottom: 0},
		{name: "total=3", total: 3, wantContent: 1, wantBottom: 2},
		{name: "total=6 (boundary)", total: 6, wantContent: 3, wantBottom: 3},
		{name: "total=7 (just above small branch)", total: 7, wantContent: 3, wantBottom: 4},
		{name: "total=10 (bottom shift needed)", total: 10, wantContent: 4, wantBottom: 6},
		{name: "total=14 (tight bottom)", total: 14, wantContent: 8, wantBottom: 6},
		{name: "total=24 (typical terminal)", total: 24, wantContent: 14, wantBottom: 10},
		{name: "total=80 (tall)", total: 80, wantContent: 48, wantBottom: 32},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			content, bottom := splitResponsiveLayoutHeights(tc.total)
			if content != tc.wantContent {
				t.Errorf("total=%d: content=%d, want %d", tc.total, content, tc.wantContent)
			}
			if bottom != tc.wantBottom {
				t.Errorf("total=%d: bottom=%d, want %d", tc.total, bottom, tc.wantBottom)
			}
		})
	}
}

func TestSplitThreePaneWidths(t *testing.T) {
	t.Parallel()

	// For very small totals, the pane-width floors deliberately exceed `available`
	// — overflow is acceptable; the test pins observed outputs.
	tests := []struct {
		name        string
		total       int
		wantLeft    int
		wantContent int
		wantMeta    int
	}{
		{name: "zero total", total: 0, wantLeft: 8, wantContent: 1, wantMeta: 8},
		{name: "total=1", total: 1, wantLeft: 8, wantContent: 1, wantMeta: 8},
		{name: "total=4 (barely above gap)", total: 4, wantLeft: 8, wantContent: 1, wantMeta: 8},
		{name: "total=40 (narrow, reduction fires)", total: 40, wantLeft: 8, wantContent: 20, wantMeta: 8},
		{name: "total=60 (content tight)", total: 60, wantLeft: 14, wantContent: 20, wantMeta: 22},
		{name: "two-column min width", total: InspectorTwoColumnMinWidth, wantLeft: 26, wantContent: 48, wantMeta: 32},
		{name: "three-column min width", total: InspectorThreeColumnMinWidth, wantLeft: 34, wantContent: 70, wantMeta: 32},
		{name: "total=220", total: 220, wantLeft: 44, wantContent: 140, wantMeta: 32},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			left, content, metadata := splitThreePaneWidths(tc.total)
			if left != tc.wantLeft {
				t.Errorf("total=%d: left=%d, want %d", tc.total, left, tc.wantLeft)
			}
			if content != tc.wantContent {
				t.Errorf("total=%d: content=%d, want %d", tc.total, content, tc.wantContent)
			}
			if metadata != tc.wantMeta {
				t.Errorf("total=%d: metadata=%d, want %d", tc.total, metadata, tc.wantMeta)
			}
		})
	}
}

func TestMaxScrollOffsets(t *testing.T) {
	t.Parallel()

	// A minimal IssueDetail with a short description.
	emptyDetail := domain.IssueDetail{
		Summary: domain.IssueSummary{
			ID:     "tm-scroll",
			Title:  "scroll test",
			Status: "open",
			Type:   "task",
		},
	}

	// A detail with a very long description — Content offset must be non-zero
	// when the pane height is small enough.
	longDesc := strings.Repeat("line of text for scroll test\n", 60)
	tallDetail := domain.IssueDetail{
		Summary: domain.IssueSummary{
			ID:     "tm-long",
			Title:  "long content",
			Status: "open",
			Type:   "task",
		},
		Description: longDesc,
	}

	tests := []struct {
		name             string
		state            State
		wantZeroDeps     bool // Dependencies offset == 0
		wantZeroContent  bool // Content offset == 0
		wantContentAbove int  // Content offset must be >= this
	}{
		{
			name:            "empty detail wide layout: no content scroll",
			state:           State{Detail: emptyDetail, Width: InspectorTwoColumnMinWidth, Height: 30},
			wantZeroDeps:    true,
			wantZeroContent: true,
		},
		{
			// An issue with no relation draws one line in the Dependencies pane.
			name:            "empty detail responsive layout: no content scroll",
			state:           State{Detail: emptyDetail, Width: InspectorTwoColumnMinWidth - 10, Height: 30},
			wantZeroDeps:    true,
			wantZeroContent: true,
		},
		{
			// zero width/height: defaults to defaultDetailWidth/defaultDetailHeight (80×24).
			// Width 80 < InspectorTwoColumnMinWidth, so responsive layout is used.
			// The small bottom pane means the empty detail deps may be > 0.
			name:            "zero width height uses defaults: no content scroll for empty detail",
			state:           State{Detail: emptyDetail, Width: 0, Height: 0},
			wantZeroContent: true,
		},
		{
			name:             "tall content wide layout: content must scroll",
			state:            State{Detail: tallDetail, Width: InspectorTwoColumnMinWidth, Height: 10},
			wantContentAbove: 1,
		},
		{
			name:             "tall content responsive layout: content must scroll",
			state:            State{Detail: tallDetail, Width: InspectorTwoColumnMinWidth - 10, Height: 10},
			wantContentAbove: 1,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := MaxScrollOffsets(tc.state)

			if tc.wantZeroDeps && got.Dependencies != 0 {
				t.Errorf("expected Dependencies=0, got %d", got.Dependencies)
			}
			if tc.wantZeroContent && got.Content != 0 {
				t.Errorf("expected Content=0, got %d", got.Content)
			}
			if got.Content < tc.wantContentAbove {
				t.Errorf("Content offset=%d, want >= %d", got.Content, tc.wantContentAbove)
			}
		})
	}
}

// A refresh draws the stale detail as it is: the spinner in the menu bar says
// a reload is in flight, and a tint on every refresh read as flicker.
func TestARefreshDrawsTheStaleDetailAsItIs(t *testing.T) {
	testui.ForceTrueColor(t)

	state := State{
		SelectionID:   "tm-9",
		SkeletonPhase: 2,
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:       "tm-9",
				Title:    "Stale Detail Title",
				Status:   "open",
				Type:     "task",
				Priority: 1,
			},
			Description: "Stale description body",
			BlockedBy:   []domain.IssueReference{{ID: "tm-1", Title: "Blocker"}},
		},
		Width:  120,
		Height: 24,
	}
	loaded := Render(state)
	state.Loading = true
	if refreshing := Render(state); refreshing != loaded {
		t.Errorf("a refresh draws the detail otherwise than the loaded one:\n%s\n---\n%s", refreshing, loaded)
	}
}

// TestSkeletonRenderDoesNotShowLiteralZeroOrNoneInCountsAndDeps is a regression
// test for the skeleton-counts regression: with state.Skeleton==true, no pane
// may render a "0" count or the "No dependencies" line — the skeleton draws
// placeholder glyphs instead.
func TestSkeletonRenderDoesNotShowLiteralZeroOrNoneInCountsAndDeps(t *testing.T) {
	t.Parallel()

	// Use the cold-start skeleton path: Loading=true, Skeleton=true, no prior detail.
	view := Render(State{
		SelectionID: "tm-sk",
		TargetID:    "tm-sk",
		Loading:     true,
		Skeleton:    true,
		Width:       180,
		Height:      30,
	})

	plain := testui.AnsiEscapePattern.ReplaceAllString(view, "")
	assertNoZeroCountOrEmptyState(t, plain)

	// Skeleton glyph must be present (confirms loading-state treatment is active).
	if !strings.Contains(plain, issuerow.SkeletonGlyph) {
		t.Errorf("expected skeleton glyph %q in skeleton render, got:\n%s", issuerow.SkeletonGlyph, plain)
	}
}

// TestSkeletonRenderAtTwoColumnWidthDoesNotShowLiteralZeroOrNone tests the same
// invariant at a width that uses the responsive (two-pane bottom) layout path.
func TestSkeletonRenderAtTwoColumnWidthDoesNotShowLiteralZeroOrNone(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-sk2",
		TargetID:    "tm-sk2",
		Loading:     true,
		Skeleton:    true,
		Width:       InspectorTwoColumnMinWidth,
		Height:      30,
	})

	assertNoZeroCountOrEmptyState(t, testui.AnsiEscapePattern.ReplaceAllString(view, ""))
}

// assertNoZeroCountOrEmptyState fails when a skeleton draws a count or an
// empty state as a loaded issue with nothing in it does: the count of a group
// divider, of a pane header or of the comments, or the empty Dependencies pane.
func assertNoZeroCountOrEmptyState(t *testing.T, plain string) {
	t.Helper()
	for _, forbidden := range []string{"· 0 ", "─ 0 ─", "0 comments", "Comments (0)", "No dependencies", "(none)"} {
		if strings.Contains(plain, forbidden) {
			t.Errorf("the skeleton draws %q:\n%s", forbidden, plain)
		}
	}
}

// TestSkeletonFalseStillShowsRealCountsAndDeps ensures the non-skeleton path
// continues to render real data correctly (regression guard for Skeleton=false).
func TestSkeletonFalseStillShowsRealCountsAndDeps(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-real",
		Skeleton:    false,
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:       "tm-real",
				Title:    "Real detail",
				Status:   "blocked",
				Type:     "task",
				Priority: 2,
			},
			Comments:  []domain.IssueComment{{ID: "c-1"}, {ID: "c-2"}},
			BlockedBy: []domain.IssueReference{{ID: "tm-dep", Title: "Dep"}},
		},
		Width:  180,
		Height: 30,
	})

	plain := testui.AnsiEscapePattern.ReplaceAllString(view, "")

	if !strings.Contains(plain, "2 comments") {
		t.Errorf("expected real comment count '2 comments' when skeleton=false, got:\n%s", plain)
	}
	if !strings.Contains(plain, "Blocked by · 1") {
		t.Errorf("expected real dep header 'Blocked by · 1' when skeleton=false, got:\n%s", plain)
	}
	if strings.Contains(plain, issuerow.SkeletonGlyph) {
		t.Errorf("expected no skeleton glyphs in non-skeleton render, but found in:\n%s", plain)
	}
}

// TestRenderLongDepsWindowGolden verifies that a deps pane with more rows than
// the inner window reads every relation in its header after a non-zero scroll
// offset, and counts the ones outside the window on its bottom border.
func TestRenderLongDepsWindowGolden(t *testing.T) {
	t.Parallel()

	// Build 30 dep refs: 10 BlockedBy + 10 Blocks + 10 Related.
	makeRefs := func(prefix string, n int) []domain.IssueReference {
		refs := make([]domain.IssueReference, n)
		for i := range refs {
			refs[i] = domain.IssueReference{
				ID:    fmt.Sprintf("tm-%s%02d", prefix, i),
				Title: fmt.Sprintf("%s issue %d", prefix, i),
			}
		}
		return refs
	}

	detail := domain.IssueDetail{
		Summary:   domain.IssueSummary{ID: "tm-main", Title: "Main issue", Status: "open", Type: "task", Priority: 1},
		BlockedBy: makeRefs("bb", 10),
		Blocks:    makeRefs("bl", 10),
		Related:   makeRefs("re", 10),
	}

	// Use three-pane width and small height so the deps pane is clipped.
	// At height=15, innerHeight=13; with 30 deps under 3 group dividers = 33
	// rendered lines, only 13 are visible.
	view := Render(State{
		SelectionID:              "tm-main",
		Detail:                   detail,
		BrowserItems:             append(append(detail.BlockedBy, detail.Blocks...), detail.Related...),
		BrowserSelectedIssueID:   "tm-bb00",
		DependenciesScrollOffset: 10,
		Width:                    InspectorThreeColumnMinWidth,
		Height:                   15,
	})

	plain := testui.AnsiEscapePattern.ReplaceAllString(view, "")

	// The header reads every relation; the bottom border counts the ones
	// outside the window, never lines.
	lines := strings.Split(plain, "\n")
	if !strings.Contains(lines[0], "─ 30 ─╮") || !strings.Contains(lines[len(lines)-1], " 9 earlier · 10 more ─╯") {
		t.Fatalf("the Dependencies pane does not count its relations:\n%s", plain)
	}

	testui.AssertMatchesGolden(t, []byte(view), "long_deps_window_w3col.golden")
}

// TestDependencyRefLineIndexChildrenConsistency asserts that BrowserSelectedIndex
// ↔ DependencyRefLineIndex returns the correct rendered-line position when a
// Children group is present. This is the key correctness risk from plan-review Q2:
// if DependencyRefLineIndex were not updated, arrow navigation onto a child would
// scroll to the wrong line.
//
// The test uses IDs that are not in input order to catch sort-mismatch bugs
// between orderedReferences (used by (a)/(c)) and sort.SliceStable (used by (b)).
func TestDependencyRefLineIndexChildrenConsistency(t *testing.T) {
	t.Parallel()

	detail := domain.IssueDetail{
		Summary: domain.IssueSummary{ID: "tm-parent", Title: "Parent epic", Status: "open", Type: "epic", Priority: 1},
		BlockedBy: []domain.IssueReference{
			{ID: "tm-z9", Title: "Blocker Z"},
		},
		Blocks: []domain.IssueReference{
			{ID: "tm-a1", Title: "Downstream A"},
		},
		Related: []domain.IssueReference{
			{ID: "tm-m5", Title: "Related M"},
		},
		// Children deliberately out of input order to expose sort-mismatch bugs.
		Children: []domain.IssueReference{
			{ID: "tm-c3", Title: "Child C (third)"},
			{ID: "tm-c1", Title: "Child C (first)"},
			{ID: "tm-c2", Title: "Child C (second)"},
		},
	}

	// browserItems is the flat list in group/sort order matching (b).
	// Order: BlockedBy asc, Blocks asc, Related asc, Children asc.
	// BlockedBy: tm-z9
	// Blocks: tm-a1
	// Related: tm-m5
	// Children sorted asc: tm-c1, tm-c2, tm-c3
	browserItems := []domain.IssueReference{
		{ID: "tm-z9", Title: "Blocker Z"},
		{ID: "tm-a1", Title: "Downstream A"},
		{ID: "tm-m5", Title: "Related M"},
		{ID: "tm-c1", Title: "Child C (first)"},
		{ID: "tm-c2", Title: "Child C (second)"},
		{ID: "tm-c3", Title: "Child C (third)"},
	}

	// Verify every BrowserSelectedIndex maps to a rendered-line that contains
	// the expected issue ID.
	lines := renderDependenciesPaneLines(detail, browserItems, "", 80, false, 0)
	joinedLines := strings.Join(lines, "\n")

	for i, ref := range browserItems {
		lineIdx := DependencyRefLineIndex(i, browserItems, detail)
		if lineIdx < 0 || lineIdx >= len(lines) {
			t.Errorf("browserItems[%d] (ID=%q): DependencyRefLineIndex=%d out of range [0,%d)",
				i, ref.ID, lineIdx, len(lines))
			continue
		}
		if !strings.Contains(lines[lineIdx], ref.ID) {
			t.Errorf("browserItems[%d] (ID=%q): DependencyRefLineIndex=%d points to line %q, expected to contain %q\nAll lines:\n%s",
				i, ref.ID, lineIdx, lines[lineIdx], ref.ID, joinedLines)
		}
	}

	// Verify the Children group header is present and correctly placed (before the Parent
	// group, which is absent here, per group order: Blocked by, Blocks, Related, Children, Parent).
	if !strings.Contains(joinedLines, "Children · 3") {
		t.Errorf("expected 'Children · 3' in rendered deps pane, got:\n%s", joinedLines)
	}

	// Children group must appear after Related group in the rendered output.
	relatedIdx := strings.Index(joinedLines, "Related ·")
	childrenIdx := strings.Index(joinedLines, "Children ·")
	if relatedIdx < 0 || childrenIdx < 0 {
		t.Errorf("expected both 'Related ·' and 'Children ·' in output:\n%s", joinedLines)
	} else if childrenIdx <= relatedIdx {
		t.Errorf("expected Children group after Related group, relatedIdx=%d childrenIdx=%d", relatedIdx, childrenIdx)
	}
}

// TestRenderChildrenGroupGolden verifies rendering of an epic with children
// in the Dependencies pane (placed per Q3 ordering: after Related, before Structure).
func TestRenderChildrenGroupGolden(t *testing.T) {
	t.Parallel()

	view := Render(State{
		SelectionID: "tm-epic",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{
				ID:       "tm-epic",
				Title:    "Epic with children",
				Status:   "in_progress",
				Type:     "epic",
				Priority: 1,
			},
			Description: "An epic that has child tasks.",
			BlockedBy:   []domain.IssueReference{{ID: "tm-blocker", Title: "Upstream dependency"}},
			Children: []domain.IssueReference{
				{ID: "tm-child1", Title: "First child task", Type: "task", Priority: 2, Status: "open"},
				{ID: "tm-child2", Title: "Second child task", Type: "task", Priority: 2, Status: "in_progress"},
			},
		},
		Width:  InspectorTwoColumnMinWidth,
		Height: 24,
	})

	testui.AssertMatchesGolden(t, []byte(view), "children_group_w2col.golden")
}

// --- Browser-panel cursor golden assertions ---
//
// The browser panel has exactly one marker: the movable cursor, rendered with the
// app-wide selection prefix (identical to board/search/metadata). The
// currently-viewed issue is excluded from the panel entirely (see the model's
// browserItemsFromDependencies), so there is no second "subject" marker.

// TestRenderCursorRowUsesSelectionPrefixGolden: when BrowserSelectedIssueID is set,
// the cursor row carries the app-wide selection prefix and idle rows carry the
// blank gutter.
func TestRenderCursorRowUsesSelectionPrefixGolden(t *testing.T) {
	// Render in true colour: the golden pins the colours of the cursor row.
	testui.ForceTrueColor(t)

	// Render a narrow detail (responsive layout) with cursor=tm-cursor.
	view := Render(State{
		SelectionID: "tm-main",
		Detail: domain.IssueDetail{
			Summary:   domain.IssueSummary{ID: "tm-main", Title: "Main issue", Status: "open", Type: "task", Priority: 1},
			BlockedBy: []domain.IssueReference{{ID: "tm-cursor", Title: "Cursor issue", Type: "task", Priority: 2, Status: "open"}},
			Blocks:    []domain.IssueReference{{ID: "tm-other", Title: "Other issue", Type: "task", Priority: 3, Status: "open"}},
		},
		BrowserItems: []domain.IssueReference{
			{ID: "tm-cursor", Title: "Cursor issue"},
			{ID: "tm-other", Title: "Other issue"},
		},
		BrowserSelectedIssueID: "tm-cursor", // cursor on this row
		FocusPane:              FocusPaneDependencies,
		Width:                  InspectorTwoColumnMinWidth,
		Height:                 18,
	})

	testui.AssertMatchesGolden(t, []byte(view), "cursor_row_selection_prefix_w2col.golden")

	// The cursor row, and only it, must carry the selection prefix.
	plain := testui.AnsiEscapePattern.ReplaceAllString(view, "")
	if got := strings.Count(plain, selectionGutter()+"T P2 O"); got != 1 {
		t.Errorf("expected the cursor row alone to carry the %q selection prefix, got %d:\n%s", selectionGutter(), got, plain)
	}
}

// TestRenderEpicChildrenCursorPrefixGolden: opening an epic renders its Children
// group; the cursor row carries the selection prefix, the epic itself appears only in the
// Content pane (never in the deps pane), and no second marker exists.
func TestRenderEpicChildrenCursorPrefixGolden(t *testing.T) {
	// Render in true colour: the golden pins the colours of the cursor row.
	testui.ForceTrueColor(t)

	view := Render(State{
		SelectionID: "tm-epic",
		Detail: domain.IssueDetail{
			Summary: domain.IssueSummary{ID: "tm-epic", Title: "Top-level epic", Status: "open", Type: "epic", Priority: 1},
			Children: []domain.IssueReference{
				{ID: "tm-child1", Title: "Child task one", Type: "task", Priority: 2, Status: "open"},
				{ID: "tm-child2", Title: "Child task two", Type: "task", Priority: 2, Status: "open"},
			},
		},
		BrowserItems: []domain.IssueReference{
			{ID: "tm-child1", Title: "Child task one"},
			{ID: "tm-child2", Title: "Child task two"},
		},
		BrowserSelectedIssueID: "tm-child1", // cursor on child1 → carries the prefix
		FocusPane:              FocusPaneDependencies,
		Width:                  InspectorThreeColumnMinWidth,
		Height:                 18,
	})

	testui.AssertMatchesGolden(t, []byte(view), "epic_children_cursor_w3col.golden")

	plain := testui.AnsiEscapePattern.ReplaceAllString(view, "")
	// The cursor row (tm-child1) must carry the selection prefix.
	if !strings.Contains(plain, selectionGutter()) {
		t.Errorf("expected cursor row (tm-child1) to carry the %q selection prefix, got:\n%s", selectionGutter(), plain)
	}
	// The epic ID must appear in the Content pane (title/summary line).
	if !strings.Contains(plain, "tm-epic") {
		t.Errorf("expected tm-epic to appear in Content pane, got:\n%s", plain)
	}
}

// TestContentBodySkeletonIsProseNotBoardRows verifies the AC for
// the Content body skeleton must NOT produce board
// issue-row shapes (issuerow.RenderCompactSkeleton output) and must include at
// least one blank-line gap separating prose blocks.
//
// Two sub-tests exercise representative widths so both narrow (responsive) and
// wide (three-pane) layout paths are covered.
func TestContentBodySkeletonIsProseNotBoardRows(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		width int
		n     int
	}{
		{"narrow", InspectorTwoColumnMinWidth - 10, 18},
		{"wide", InspectorThreeColumnMinWidth + 20, 24},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			const phase = 1 // representative mid-cycle phase

			proseLines := renderProseContentSkeleton(tc.width, tc.n, phase)

			// AC: total line count must equal n.
			if len(proseLines) != tc.n {
				t.Fatalf("want %d prose skeleton lines, got %d", tc.n, len(proseLines))
			}

			// AC: at least one blank line must exist to separate prose blocks.
			hasBlank := false
			for _, line := range proseLines {
				if line == "" {
					hasBlank = true
					break
				}
			}
			if !hasBlank {
				t.Errorf("prose skeleton has no blank lines — expected at least one blank-line gap between prose blocks; lines:\n%v", proseLines)
			}

			// AC: no prose skeleton line must equal a line of the corresponding
			// issuerow.RenderCompactSkeleton output (board-row shape).
			for i, line := range proseLines {
				boardRow := issuerow.RenderCompactSkeleton(issuerow.SkeletonOpts{
					Width:  tc.width,
					Seed:   i,
					Phase:  phase,
					Styled: true,
				})
				if slices.Contains(boardRow, line) {
					t.Errorf("prose skeleton line %d equals board-row skeleton shape — Content body must not look like board rows; line=%q", i, line)
				}
			}
		})
	}
}

// TestRelationSkeletonDrawsEveryGroup: the skeleton cannot know which group
// is empty, so it draws every group under its divider with one full-width
// placeholder line, and no line wider than the pane.
func TestRelationSkeletonDrawsEveryGroup(t *testing.T) {
	t.Parallel()

	const width = 30
	groups := []relationshipGroup{{Label: "Blocked by"}, {Label: "Blocks"}, {Label: "Related"}, {Label: "Children"}}

	skeleton := renderRelationshipGroups(groups, refMarks{}, width, true, 0)
	if len(skeleton) != 2*len(groups) {
		t.Fatalf("the skeleton is %d lines, want a divider and a placeholder for each of %d groups:\n%s", len(skeleton), len(groups), strings.Join(skeleton, "\n"))
	}
	for idx, line := range skeleton {
		if got := lipgloss.Width(line); got > width {
			t.Errorf("skeleton line %d is %d cells wide, want at most %d: %q", idx, got, width, line)
		}
		plain := textutil.StripANSI(line)
		if idx%2 == 0 {
			if want := "  " + groups[idx/2].Label + " · " + issuerow.SkeletonGlyph; !strings.HasPrefix(plain, want) {
				t.Errorf("skeleton line %d is %q, want the divider %q", idx, plain, want)
			}
			continue
		}
		if !strings.Contains(plain, issuerow.SkeletonGlyph) || lipgloss.Width(line) != width {
			t.Errorf("skeleton line %d is not a full-width placeholder: %q", idx, line)
		}
	}
}

// Only a group that holds a relation is drawn; an issue with none says so on
// one quiet line.
func TestTheDependenciesPaneDrawsOnlyTheGroupsThatHoldARelation(t *testing.T) {
	t.Parallel()

	lines := renderDependenciesPaneLines(domain.IssueDetail{
		Children: []domain.IssueReference{{ID: "tm-c1", Title: "Child"}},
	}, nil, "", 40, false, 0)
	plain := textutil.StripANSI(strings.Join(lines, "\n"))
	if want := "  Children · 1 ─"; !strings.HasPrefix(plain, want) {
		t.Errorf("the pane does not open with %q:\n%s", want, plain)
	}
	for _, empty := range []string{"Blocked by", "Blocks", "Related", "(none)"} {
		if strings.Contains(plain, empty) {
			t.Errorf("the pane draws %q for an empty group:\n%s", empty, plain)
		}
	}

	none := renderDependenciesPaneLines(domain.IssueDetail{}, nil, "", 40, false, 0)
	if len(none) != 1 || textutil.StripANSI(none[0]) != "  "+noDependencies {
		t.Errorf("an issue with no relation draws %q, want one line %q", none, "  "+noDependencies)
	}
}

// DependencyRefLineIndex names the line Render draws the relation on, for an
// epic with only Children.
func TestDependencyRefLineIndexIsTheLineRenderDrawsTheChildOn(t *testing.T) {
	t.Parallel()

	detail := domain.IssueDetail{
		Summary: domain.IssueSummary{ID: "tm-epic", Title: "Epic", Status: "open", Type: "epic", Priority: 1},
		Children: []domain.IssueReference{
			{ID: "tm-c1", Title: "First child", Type: "task", Priority: 2, Status: "open"},
			{ID: "tm-c2", Title: "Second child", Type: "task", Priority: 2, Status: "open"},
		},
	}
	items := detail.Children
	view := testui.Downsample(Render(State{SelectionID: "tm-epic", Detail: detail, BrowserItems: items, Width: InspectorThreeColumnMinWidth, Height: 24}))
	_, header := testui.FindCell(t, view, "Dependencies")
	for idx, ref := range items {
		_, y := testui.FindCell(t, view, ref.Title)
		if got := DependencyRefLineIndex(idx, items, detail); got != y-header-1 {
			t.Errorf("%s: DependencyRefLineIndex = %d, Render drew it on pane line %d:\n%s", ref.ID, got, y-header-1, view)
		}
	}
}

// The cursor of the Dependencies pane is drawn only while the pane has the
// focus.
func TestTheDependenciesCursorIsDrawnOnlyWithTheFocus(t *testing.T) {
	t.Parallel()

	state := State{
		SelectionID: "tm-epic",
		Detail: domain.IssueDetail{
			Summary:  domain.IssueSummary{ID: "tm-epic", Title: "Epic", Status: "open", Type: "epic", Priority: 1},
			Children: []domain.IssueReference{{ID: "tm-c1", Title: "First child", Type: "task", Priority: 2, Status: "open"}},
		},
		BrowserItems:           []domain.IssueReference{{ID: "tm-c1", Title: "First child"}},
		BrowserSelectedIssueID: "tm-c1",
		Width:                  InspectorThreeColumnMinWidth,
		Height:                 24,
	}
	for _, tc := range []struct {
		focus FocusPane
		want  bool
	}{
		{focus: FocusPaneContent, want: false},
		{focus: FocusPaneDependencies, want: true},
	} {
		state.FocusPane = tc.focus
		view := testui.Downsample(Render(state))
		if got := strings.Contains(view, selectionGutter()+"T P2"); got != tc.want {
			t.Errorf("focus %d: the cursor drawn = %v, want %v:\n%s", tc.focus, got, tc.want, view)
		}
	}
}

// selectionGutter is the gutter of a selected row, as the applied glyph set
// draws it.
func selectionGutter() string {
	plain, _ := styles.SelectionPrefix(true, false)
	return plain
}

// TestMaxScrollOffsetsReportsPaneInnerHeights pins the geometry the controller
// now consumes instead of re-deriving. mode/detail used to compute the
// responsive split itself, through two exported forwarders, so a change to the
// split here silently desynchronised scroll clamping there with nothing
// type-checking the agreement. These assertions are that check.
func TestMaxScrollOffsetsReportsPaneInnerHeights(t *testing.T) {
	t.Parallel()

	stateAt := func(width, height int) State {
		return State{
			Detail: domain.IssueDetail{
				Summary: domain.IssueSummary{ID: "tm-1", Title: "One", Status: "open", Type: "task"},
			},
			Width:  width,
			Height: height,
		}
	}

	t.Run("responsive layout splits the bottom section", func(t *testing.T) {
		t.Parallel()

		const width, height = InspectorTwoColumnMinWidth - 1, 40
		if !usesResponsiveDetailLayout(width) {
			t.Fatalf("width %d must select the responsive layout for this test to mean anything", width)
		}

		wantContent, bottom := splitResponsiveLayoutHeights(height)
		got := MaxScrollOffsets(stateAt(width, height))

		if got.ContentInnerHeight != wantContent-2-headerRows {
			t.Errorf("ContentInnerHeight = %d, want %d (content height minus 2 borders and the pinned header)", got.ContentInnerHeight, wantContent-2-headerRows)
		}
		if got.DependenciesInnerHeight != bottom-2 {
			t.Errorf("DependenciesInnerHeight = %d, want %d (bottom height minus 2 borders)", got.DependenciesInnerHeight, bottom-2)
		}
	})

	t.Run("three-pane layout gives both panes the full height", func(t *testing.T) {
		t.Parallel()

		const width, height = InspectorThreeColumnMinWidth, 40
		if usesResponsiveDetailLayout(width) {
			t.Fatalf("width %d must select the three-pane layout for this test to mean anything", width)
		}

		got := MaxScrollOffsets(stateAt(width, height))
		if got.DependenciesInnerHeight != height-2 {
			t.Errorf("DependenciesInnerHeight = %d, want %d (viewport height minus 2 borders)", got.DependenciesInnerHeight, height-2)
		}
		if got.ContentInnerHeight != height-2-headerRows {
			t.Errorf("ContentInnerHeight = %d, want %d (viewport height minus 2 borders and the pinned header)", got.ContentInnerHeight, height-2-headerRows)
		}
	})

	t.Run("degenerate heights stay at least one row", func(t *testing.T) {
		t.Parallel()

		for _, height := range []int{1, 2, 3} {
			got := MaxScrollOffsets(stateAt(InspectorTwoColumnMinWidth-1, height))
			if got.ContentInnerHeight < 1 || got.DependenciesInnerHeight < 1 {
				t.Errorf("height=%d produced a non-positive inner height: %+v", height, got)
			}
		}
	})
}

// A scrolled Content pane keeps the ID line and the title at its top and
// counts the body lines outside the window on its bottom border; no row of
// the pane is an indicator.
func TestTheScrolledContentPaneKeepsItsHeaderAndCountsOnTheBorder(t *testing.T) {
	t.Parallel()

	var paragraphs []string
	for i := 1; i <= 40; i++ {
		paragraphs = append(paragraphs, fmt.Sprintf("Line %02d.", i))
	}
	view := testui.Downsample(Render(State{
		SelectionID: "tm-1",
		Detail: domain.IssueDetail{
			Summary:     domain.IssueSummary{ID: "tm-1", Title: "Expose the ledger", Status: "open", Type: "feature", Priority: 1},
			Description: strings.Join(paragraphs, "\n\n"),
		},
		ContentScrollOffset: 5,
		Width:               80,
		Height:              24,
	}))
	lines := strings.Split(view, "\n")
	if !strings.Contains(lines[1], "tm-1") || !strings.Contains(lines[2], "Expose the ledger") {
		t.Errorf("the ID and the title are not on content lines 0 and 1:\n%s", view)
	}
	contentHeight, _ := splitResponsiveLayoutHeights(24)
	if border := lines[contentHeight-1]; !strings.Contains(border, " 5 earlier · ") || !strings.HasSuffix(strings.TrimRight(border, " "), " more ─╯") {
		t.Errorf("the bottom border is %q, want it to count 5 earlier and the rest", border)
	}
	testui.AssertNotContainsAny(t, view, "earlier)", "more)")
}

// The Dependencies header reads every relation it draws, the Parent included,
// at both layouts.
func TestTheDependenciesHeaderCountsEveryRelation(t *testing.T) {
	t.Parallel()

	detail := domain.IssueDetail{
		Summary:            domain.IssueSummary{ID: "tm-1", Title: "One", Status: "open", Type: "task"},
		BlockedBy:          []domain.IssueReference{{ID: "tm-2", Title: "Two"}},
		Blocks:             []domain.IssueReference{{ID: "tm-3", Title: "Three"}},
		ParentGroupBrowser: domain.ParentGroupBrowserContext{Parent: domain.IssueReference{ID: "tm-4", Title: "Four"}},
	}
	for _, width := range []int{80, 140} {
		view := testui.Downsample(Render(State{SelectionID: "tm-1", Detail: detail, Width: width, Height: 24}))
		var header string
		for _, line := range strings.Split(view, "\n") {
			if strings.Contains(line, "Dependencies") {
				header = line
			}
		}
		if !strings.Contains(header, "─ Dependencies ─") || !strings.Contains(header, "─ 3 ─╮") {
			t.Errorf("at width %d the Dependencies header is %q, want it to read 3", width, header)
		}
	}
}

// TestContentHeaderRuleTakesTheAppliedTheme: the rule under the content header
// is drawn in the border colour, so it follows the theme. A style built once
// at package init kept the colour of the theme the styles package starts on.
func TestContentHeaderRuleTakesTheAppliedTheme(t *testing.T) {
	// Apply and the colour profile are process-wide, so this test is not parallel.
	testui.ForceTrueColor(t)
	t.Cleanup(func() {
		if err := styles.Apply("catppuccin-mocha", "unicode", colorprofile.TrueColor); err != nil {
			t.Fatalf("restore the initial styles: %v", err)
		}
	})

	started := contentHeaderRule(3)
	if err := styles.Apply("catppuccin-latte", "unicode", colorprofile.TrueColor); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	applied := contentHeaderRule(3)

	if want := lipgloss.NewStyle().Foreground(styles.BorderDefaultColor).Render("───"); applied != want {
		t.Fatalf("the rule is %q under catppuccin-latte, want the border colour %q", applied, want)
	}
	if applied == started {
		t.Fatalf("the rule kept the colour of the theme the package starts on: %q", applied)
	}
}

// TestContentPaneCountsOneCommentInTheSingular: the Content pane's note reads
// "1 comment" for one comment and "N comments" for any other count.
func TestContentPaneCountsOneCommentInTheSingular(t *testing.T) {
	t.Parallel()

	for count, want := range map[int]string{0: "─ 0 comments ─", 1: "─ 1 comment ─", 2: "─ 2 comments ─"} {
		pane := RenderContentPane(ContentPaneState{
			Detail: domain.IssueDetail{
				Summary:  domain.IssueSummary{ID: "tm-count", Title: "Count", Status: "open", Type: "task", Priority: 2},
				Comments: make([]domain.IssueComment, count),
			},
			Width:  80,
			Height: 10,
		})
		top := strings.Split(testui.AnsiEscapePattern.ReplaceAllString(pane, ""), "\n")[0]
		if !strings.Contains(top, want) {
			t.Errorf("%d comments: top border %q, want it to hold %q", count, top, want)
		}
	}
}

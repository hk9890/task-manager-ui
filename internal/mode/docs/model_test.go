package docs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	uiboard "github.com/hk9890/task-manager-ui/internal/ui/board"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/issuerow"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// seedMixed seeds two docs and one task so every assertion also proves the
// type filter is doing its job.
func seedMixed(gw *fakes.TrackedRepository) {
	gw.Memory.Seed(memoryrepo.Issue{ID: "tm-1", Title: "Auth redesign", Status: "open", Type: "doc", Priority: 2})
	gw.Memory.Seed(memoryrepo.Issue{ID: "tm-2", Title: "Session notes", Status: "closed", Type: "doc", Priority: 2})
	gw.Memory.Seed(memoryrepo.Issue{ID: "tm-3", Title: "Wire the tab strip", Status: "open", Type: "task", Priority: 1})
}

func newModel(t *testing.T, gw *fakes.TrackedRepository) *Model {
	t.Helper()

	keys, err := config.ResolveKeyBindings(config.DefaultKeyBindings())
	if err != nil {
		t.Fatalf("ResolveKeyBindings returned error: %v", err)
	}
	m := NewModel(context.Background(), gw, nil, keys)
	m.SetSize(120, 30)
	return m
}

// resolve runs cmd and feeds the resulting message back into the model,
// returning whatever the handler dispatched next.
func resolve(t *testing.T, m *Model, cmd tea.Cmd) tea.Cmd {
	t.Helper()

	if cmd == nil {
		t.Fatal("expected a command to resolve, got nil")
	}
	return m.Update(cmd())
}

func loadedModel(t *testing.T, gw *fakes.TrackedRepository) *Model {
	t.Helper()

	m := newModel(t, gw)
	resolve(t, m, m.Init())
	return m
}

func TestDocsModeListsOnlyDocsIncludingOpenAndClosed(t *testing.T) {
	gw := fakes.NewTracked()
	seedMixed(gw)

	m := loadedModel(t, gw)

	if m.IsLoading() {
		t.Fatal("expected loading to clear once the page lands")
	}
	if len(m.issues) != 2 {
		t.Fatalf("expected 2 docs, got %d: %#v", len(m.issues), m.issues)
	}
	for _, issue := range m.issues {
		if issue.Type != "doc" {
			t.Fatalf("expected only doc-type issues, got %#v", issue)
		}
	}
	if m.total != 2 {
		t.Fatalf("expected total 2, got %d", m.total)
	}

	view := m.View(0)
	// An open doc is the case the board cannot show at all: assert it renders
	// here, next to the closed one.
	testui.AssertContainsAll(t, view, "Docs", "tm-1", "Auth redesign", "tm-2", "Session notes")
	testui.AssertNotContainsAny(t, view, "tm-3", "Wire the tab strip")
}

// The column implies open: an open doc leaves its status token out, and only
// a closed doc draws it.
func TestTheDocsColumnDrawsTheStatusOfAClosedDocOnly(t *testing.T) {
	gw := fakes.NewTracked()
	seedMixed(gw)

	view := testui.Plain(loadedModel(t, gw).View(0))

	testui.AssertContainsAll(t, view, "│▌   P2 tm-1 ", "│    P2 CLS tm-2 ")
	testui.AssertNotContainsAny(t, view, "│▌   P2 OPN tm-1")
}

func TestDocsModeQueriesTheRepositoryWithTheDocTypeFilter(t *testing.T) {
	repo := fakes.NewTracked()
	m := newModel(t, repo)

	resolve(t, m, m.Init())

	searches := repo.CallsFor(fakes.MethodSearch)
	if len(searches) != 1 {
		t.Fatalf("expected exactly one Search call, got %d", len(searches))
	}
	query, ok := searches[0].Args.(domain.SearchIssuesQuery)
	if !ok {
		t.Fatalf("expected a SearchIssuesQuery in Call.Args, got %T", searches[0].Args)
	}
	if len(query.Types) != 1 || query.Types[0] != "doc" {
		t.Fatalf("expected a doc type filter, got %#v", query.Types)
	}
	if query.Text != "" {
		t.Fatalf("expected no text filter, got %q", query.Text)
	}
	if query.Limit != 0 {
		t.Fatalf("expected an unlimited page (Limit 0), got %d", query.Limit)
	}
}

func TestDocsModeMovementEmitsSelectionAndEnterOpensDetail(t *testing.T) {
	gw := fakes.NewTracked()
	seedMixed(gw)

	m := loadedModel(t, gw)

	first := m.currentSelection()
	if first == nil || first.Issue.ID != "tm-1" {
		t.Fatalf("expected initial selection tm-1, got %#v", first)
	}

	cmd := m.Update(testui.Press("down"))
	if cmd == nil {
		t.Fatal("expected a selection-changed command after moving down")
	}
	selection, ok := cmd().(mode.SelectionChangedMsg)
	if !ok {
		t.Fatalf("expected SelectionChangedMsg, got %T", cmd())
	}
	if selection.Mode != mode.Docs {
		t.Fatalf("expected selection tagged with mode.Docs, got %s", selection.Mode)
	}
	if selection.Selection == nil || selection.Selection.Issue.ID != "tm-2" {
		t.Fatalf("expected selection tm-2 after moving down, got %#v", selection.Selection)
	}

	// The bottom row is the last row: moving down again is a no-op, so no
	// redundant selection message is emitted.
	if cmd := m.Update(testui.Press("down")); cmd != nil {
		t.Fatalf("expected no command when the cursor is already on the last row, got %#v", cmd())
	}

	cmd = m.Update(testui.Press("enter"))
	if cmd == nil {
		t.Fatal("expected an action-request command on enter")
	}
	request := cmd()
	testui.AssertActionRequest(t, request, mode.Docs, mode.ActionOpenDetail)
	if carried := request.(mode.ActionRequestMsg).Selection; carried == nil || carried.Issue.ID != "tm-2" {
		t.Fatalf("expected the request to carry the selected doc tm-2, got %#v", carried)
	}
}

func TestDocsModeAutoRefreshKeepsTheSelectedDocUnderTheCursor(t *testing.T) {
	gw := fakes.NewTracked()
	seedMixed(gw)

	m := loadedModel(t, gw)
	_ = m.Update(testui.Press("down"))
	if got := m.currentSelection(); got == nil || got.Issue.ID != "tm-2" {
		t.Fatalf("expected selection tm-2 before refresh, got %#v", got)
	}

	// A doc sorting ahead of the selected one arrives between refreshes: the
	// cursor must follow tm-2 rather than stay on row 1.
	gw.Memory.Seed(memoryrepo.Issue{ID: "tm-0", Title: "Handover", Status: "open", Type: "doc", Priority: 2})
	resolve(t, m, m.AutoRefresh())

	if len(m.issues) != 3 {
		t.Fatalf("expected 3 docs after refresh, got %d", len(m.issues))
	}
	if got := m.currentSelection(); got == nil || got.Issue.ID != "tm-2" {
		t.Fatalf("expected the cursor to stay on tm-2 across the refresh, got %#v", got)
	}
}

func TestDocsModeReloadKeyResetsTheCursorToTheTop(t *testing.T) {
	gw := fakes.NewTracked()
	seedMixed(gw)

	m := loadedModel(t, gw)
	_ = m.Update(testui.Press("down"))

	resolve(t, m, m.Update(testui.Press("alt+r")))
	if got := m.currentSelection(); got == nil || got.Issue.ID != "tm-1" {
		t.Fatalf("expected manual reload to reset the cursor to tm-1, got %#v", got)
	}
}

func TestDocsModeShowsTheRepositoryErrorAndKeepsStaleRows(t *testing.T) {
	gw := fakes.NewTracked()
	seedMixed(gw)

	m := loadedModel(t, gw)

	gw.SetError(fakes.MethodSearch, errors.New("search boom"))
	resolve(t, m, m.AutoRefresh())

	if m.err == nil {
		t.Fatal("expected the load error to be retained on the column")
	}
	view := m.View(0)
	if !strings.Contains(view, "search boom") {
		t.Fatalf("expected the error to render in the column, got:\n%s", view)
	}
	// Stale rows stay on screen so the surface does not blank out on a failed
	// background refresh.
	testui.AssertContainsAll(t, view, "tm-1", "Auth redesign")

	// The next auto refresh keeps the error until its result lands.
	next := m.AutoRefresh()
	testui.AssertContainsAll(t, m.View(0), "search boom")
	gw.SetError(fakes.MethodSearch, nil)
	resolve(t, m, next)
	testui.AssertNotContainsAny(t, m.View(0), "search boom")
}

func TestDocsModeEmptyStateHasNoSelection(t *testing.T) {
	gw := fakes.NewTracked()
	gw.Memory.Seed(memoryrepo.Issue{ID: "tm-3", Title: "Wire the tab strip", Status: "open", Type: "task", Priority: 1})

	m := loadedModel(t, gw)

	if got := m.currentSelection(); got != nil {
		t.Fatalf("expected no selection when there are no docs, got %#v", got)
	}
	if cmd := m.Update(testui.Press("enter")); cmd != nil {
		t.Fatalf("expected enter to be inert with no docs, got %#v", cmd())
	}

	cmd := m.Update(testui.Press("down"))
	if cmd != nil {
		t.Fatalf("expected movement to be inert with no docs, got %#v", cmd())
	}

	view := testui.Plain(m.View(0))
	testui.AssertContainsAll(t, view, "│  No docs ")
	testui.AssertNotContainsAny(t, view, "No issues")

	typeText(m, "auth")
	view = testui.Plain(m.View(0))
	testui.AssertContainsAll(t, view, "│  No docs ")
	testui.AssertNotContainsAny(t, view, "No issues", "No matches")
}

func TestDocsModeIsLazyUntilInit(t *testing.T) {
	gw := fakes.NewTracked()
	seedMixed(gw)

	m := newModel(t, gw)
	// Before Init the shell must not report the surface as loading: docs mode
	// is initialised on the first switch into the tab, like search.
	if m.IsLoading() {
		t.Fatal("expected a freshly constructed docs model not to report loading")
	}
	if len(gw.Calls()) != 0 {
		t.Fatalf("expected no repository calls before Init, got %#v", gw.Calls())
	}

	cmd := m.Init()
	if !m.IsLoading() {
		t.Fatal("expected Init to mark the surface loading")
	}
	resolve(t, m, cmd)
}

func TestDocsModeSelectionSurvivesADocDisappearing(t *testing.T) {
	gw := fakes.NewTracked()
	seedMixed(gw)

	m := loadedModel(t, gw)
	_ = m.Update(testui.Press("down"))

	// tm-2 stops being a doc, so it leaves this surface: the cursor must clamp
	// into range rather than point past the end of the slice.
	// tm-2 is closed, and a closed issue takes no update but a reopen.
	taskType, open := "task", "open"
	if err := gw.UpdateIssue(context.Background(), "tm-2", domain.UpdateIssueInput{Type: &taskType, Status: &open}); err != nil {
		t.Fatalf("UpdateIssue returned error: %v", err)
	}
	resolve(t, m, m.AutoRefresh())

	if got := m.currentSelection(); got == nil || got.Issue.ID != "tm-1" {
		t.Fatalf("expected the cursor to clamp onto tm-1, got %#v", got)
	}
}

// TestScrollOffsetReservesOneRowForAnInlineError: internal/ui/board pins an
// inline error row above the issue rows, so the offset the model stores must
// leave exactly one line for it while an error is shown — and only then.
// The capacity itself stays the section height; uiboard.EnsureVisible does
// the reserving so it matches what the renderer draws. A doc is two lines, so
// the line costs a doc only where the column had no spare one.
func TestScrollOffsetReservesOneRowForAnInlineError(t *testing.T) {
	t.Parallel()

	gw := fakes.NewTracked()
	for i := range 10 {
		gw.Memory.Seed(memoryrepo.Issue{ID: fmt.Sprintf("tm-%02d", i), Title: fmt.Sprintf("Doc %02d", i), Type: "doc"})
	}

	cases := []struct {
		name   string
		height int
		// wantWithoutErr is the offset that keeps the last row visible with no
		// error shown; with an error it must be exactly one larger where the
		// error takes a line a doc needed, until the floor of one row.
		wantWithoutErr int
		wantWithErr    int
	}{
		{"roomy column", 10, 7, 8},
		{"an odd column has a spare line for the error", 9, 8, 8},
		{"two docs leaves one for the error", 8, 8, 9},
		{"single row cannot reserve and keeps its row", 5, 9, 9},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := loadedModel(t, gw)
			m.SetSize(120, tc.height)
			m.list.SelectedRow = 9

			m.err = nil
			m.list.ScrollOffset = 0
			m.clampSelection()
			if m.list.ScrollOffset != tc.wantWithoutErr {
				t.Errorf("offset with no error = %d, want %d", m.list.ScrollOffset, tc.wantWithoutErr)
			}

			m.err = errors.New("load failed")
			m.list.ScrollOffset = 0
			m.clampSelection()
			if m.list.ScrollOffset != tc.wantWithErr {
				t.Errorf("offset with an inline error = %d, want %d", m.list.ScrollOffset, tc.wantWithErr)
			}
			if tc.height > 5 {
				assertSelectionDrawn(t, m)
			}
		})
	}
}

// TestDocsModePageAndBoundKeysMoveTheSelection: the docs column reads the page,
// home and end keys from the board context and clamps at both ends.
func TestDocsModePageAndBoundKeysMoveTheSelection(t *testing.T) {
	gw := fakes.NewTracked()
	const docs = 40
	for i := 0; i < docs; i++ {
		gw.Memory.Seed(memoryrepo.Issue{ID: fmt.Sprintf("tm-%02d", i), Title: fmt.Sprintf("Doc %02d", i), Status: "open", Type: "doc", Priority: 2})
	}
	m := loadedModel(t, gw)
	// One column: with the preview drawn the page keys scroll the preview.
	m.SetSize(styles.SplitMinWidth-1, 30)
	page := uiboard.ContentRows(m.height) / issuerow.Height

	steps := []struct {
		key  tea.KeyPressMsg
		want int
	}{
		{testui.Press("pgdown"), page},
		{testui.Press("pgdown"), 2 * page},
		{testui.Press("pgup"), page},
		{testui.Press("end"), docs - 1},
		{testui.Press("pgdown"), docs - 1},
		{testui.Press("home"), 0},
		{testui.Press("pgup"), 0},
	}
	for _, step := range steps {
		before := m.list.SelectedRow
		cmd := m.Update(step.key)
		if m.list.SelectedRow != step.want {
			t.Fatalf("after %q: selected row %d, want %d", step.key.String(), m.list.SelectedRow, step.want)
		}
		if moved := step.want != before; (cmd != nil) != moved {
			t.Fatalf("after %q: selection command %v, want %v", step.key.String(), cmd != nil, moved)
		}
		selected := m.issues[m.list.SelectedRow]
		if view := m.View(0); !strings.Contains(view, selected.ID) {
			t.Fatalf("after %q: the selected doc %s is not drawn:\n%s", step.key.String(), selected.ID, view)
		}
	}
}

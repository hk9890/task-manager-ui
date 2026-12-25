package search

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/repository"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

// seedStore seeds three open issues and one closed. "login" is in the title of
// tm-1 and tm-4 and only in the description of tm-3.
func seedStore(gw *fakes.TrackedRepository) {
	gw.Memory.Seed(memoryrepo.Issue{ID: "tm-1", Title: "Fix login prompt", Status: "open", Type: "bug", Priority: 1})
	gw.Memory.Seed(memoryrepo.Issue{ID: "tm-2", Title: "Triage inbox", Status: "open", Type: "task", Priority: 2})
	gw.Memory.Seed(memoryrepo.Issue{ID: "tm-3", Title: "Session notes", Description: "what the login audit found", Status: "open", Type: "doc", Priority: 2})
	gw.Memory.Seed(memoryrepo.Issue{ID: "tm-4", Title: "Old login page", Status: "closed", Type: "task", Priority: 3})
}

func newModel(t *testing.T, repo repository.Repository) *Model {
	t.Helper()

	keys, err := config.ResolveKeyBindings(config.DefaultKeyBindings())
	if err != nil {
		t.Fatalf("ResolveKeyBindings returned error: %v", err)
	}
	m := NewModel(context.Background(), repo, nil, keys)
	if m.pause != editPause {
		t.Fatalf("a new search waits %v after an edit, want %v", m.pause, editPause)
	}
	// The pause ends when its message arrives, which the test decides.
	m.pause = 0
	m.SetSize(100, 24)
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

func openedModel(t *testing.T, gw *fakes.TrackedRepository) *Model {
	t.Helper()

	m := newModel(t, gw)
	resolve(t, m, m.Init())
	return m
}

// edit sends a key or a paste that changes the query and lets its pause end.
// It returns the search for the text.
func edit(m *Model, msg tea.Msg) tea.Cmd {
	return m.Update(m.Update(msg)())
}

func typeText(m *Model, text string) tea.Cmd {
	return edit(m, testui.Runes(text))
}

func resultIDs(m *Model) string {
	ids := make([]string, len(m.issues))
	for i, issue := range m.issues {
		ids[i] = issue.ID
	}
	return strings.Join(ids, ",")
}

func plainView(m *Model) string {
	return testui.AnsiEscapePattern.ReplaceAllString(m.View(0), "")
}

// lastSearch is the query of the latest Search call the repository received.
func lastSearch(t *testing.T, gw *fakes.TrackedRepository) domain.SearchIssuesQuery {
	t.Helper()
	calls := gw.CallsFor(fakes.MethodSearch)
	if len(calls) == 0 {
		t.Fatal("the repository received no Search call")
	}
	return calls[len(calls)-1].Args.(domain.SearchIssuesQuery)
}

func selection(t *testing.T, cmd tea.Cmd) *mode.Selection {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a selection change, got no command")
	}
	msg, ok := cmd().(mode.SelectionChangedMsg)
	if !ok || msg.Mode != mode.Search {
		t.Fatalf("expected a search selection change, got %#v", msg)
	}
	return msg.Selection
}

func TestOpeningWithAnEmptyQueryListsTheOpenIssues(t *testing.T) {
	gw := fakes.NewTracked()
	seedStore(gw)

	m := newModel(t, gw)
	init := m.Init()
	if !m.IsLoading() {
		t.Fatal("the first search is not reported as loading")
	}
	if got := selection(t, resolve(t, m, init)); got == nil || got.Issue.ID != "tm-1" {
		t.Fatalf("the first result is not announced as the selection: %#v", got)
	}

	if m.IsLoading() {
		t.Fatal("loading did not clear once the page landed")
	}
	if got := lastSearch(t, gw); got.Text != "" || got.IncludeClosed || got.Limit != core.SearchLimit {
		t.Fatalf("the opening search asked for %#v", got)
	}
	if got := resultIDs(m); got != "tm-1,tm-2,tm-3" {
		t.Fatalf("the opening search lists %q, want the open issues", got)
	}
	view := plainView(m)
	for _, want := range []string{"❯ search the store", "─ Results · open ", " 3 ─", "Fix login prompt"} {
		if !strings.Contains(view, want) {
			t.Errorf("the surface does not draw %q:\n%s", want, view)
		}
	}
}

func TestEveryEditSearchesTheStoreForTheQuery(t *testing.T) {
	gw := fakes.NewTracked()
	seedStore(gw)
	m := openedModel(t, gw)

	before := len(gw.CallsFor(fakes.MethodSearch))
	resolve(t, m, typeText(m, "log"))
	resolve(t, m, typeText(m, "in"))
	if got := len(gw.CallsFor(fakes.MethodSearch)) - before; got != 2 {
		t.Fatalf("two edits ran %d searches", got)
	}
	if got := lastSearch(t, gw); got.Text != "login" || got.IncludeClosed || got.Limit != core.SearchLimit {
		t.Fatalf("the search asked for %#v, want the text login in open issues", got)
	}
	// tm-3 holds the word in its description only.
	if got := resultIDs(m); got != "tm-1,tm-3" {
		t.Fatalf("the results are %q, want tm-1,tm-3", got)
	}
	view := plainView(m)
	for _, want := range []string{"❯ login", " 2 ─", "Session notes"} {
		if !strings.Contains(view, want) {
			t.Errorf("the surface does not draw %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, " of ") {
		t.Errorf("a complete result is counted against something:\n%s", view)
	}

	resolve(t, m, edit(m, testui.Press("backspace")))
	if got := lastSearch(t, gw); got.Text != "logi" {
		t.Fatalf("backspace searched for %q, want logi", got.Text)
	}
	resolve(t, m, edit(m, testui.Press("ctrl+u")))
	if got := lastSearch(t, gw); got.Text != "" {
		t.Fatalf("ctrl+u searched for %q, want the empty query", got.Text)
	}

	// A key that leaves the text as it is searches nothing.
	before = len(gw.CallsFor(fakes.MethodSearch))
	if cmd := m.Update(testui.Press("backspace")); cmd != nil {
		t.Fatal("backspace on an empty query returned a command")
	}
	if got := len(gw.CallsFor(fakes.MethodSearch)); got != before {
		t.Fatal("backspace on an empty query ran a search")
	}
}

// TestAPasteSearchesAsTypedTextDoes: a paste is one edit, and a line break in
// it is a space.
func TestAPasteSearchesAsTypedTextDoes(t *testing.T) {
	gw := fakes.NewTracked()
	seedStore(gw)
	m := openedModel(t, gw)

	before := len(gw.CallsFor(fakes.MethodSearch))
	resolve(t, m, edit(m, testui.Paste("login\nprompt")))
	if got := len(gw.CallsFor(fakes.MethodSearch)) - before; got != 1 {
		t.Fatalf("one paste ran %d searches", got)
	}
	if got := lastSearch(t, gw); got.Text != "login prompt" {
		t.Fatalf("the paste searched for %q, want login prompt", got.Text)
	}
	if got := resultIDs(m); got != "tm-1" {
		t.Fatalf("the results are %q, want tm-1", got)
	}
	if view := plainView(m); !strings.Contains(view, "❯ login prompt") {
		t.Errorf("the query line does not draw the pasted text:\n%s", view)
	}

	// A paste that leaves the text as it is searches nothing.
	if cmd := m.Update(testui.Paste("\x07")); cmd != nil {
		t.Fatal("a paste of nothing printable returned a command")
	}
}

func TestMatchedWordsAreMarkedInTitleAndIDOnly(t *testing.T) {
	testui.ForceTrueColor(t)
	gw := fakes.NewTracked()
	seedStore(gw)
	m := openedModel(t, gw)
	resolve(t, m, typeText(m, "login"))

	lines := strings.Split(m.View(0), "\n")
	_, titleRow := testui.FindCell(t, m.View(0), "Fix login prompt")
	_, descriptionRow := testui.FindCell(t, m.View(0), "Session notes")
	// A marked word is drawn apart from the text around it.
	if strings.Contains(lines[titleRow], "Fix login prompt") {
		t.Errorf("the matched word is not marked in the title:\n%q", lines[titleRow])
	}
	if !strings.Contains(lines[descriptionRow], "Session notes") {
		t.Errorf("a row found through its description carries a mark:\n%q", lines[descriptionRow])
	}
}

func TestScopeKeyTogglesBetweenOpenAndAllAndSearchesAgain(t *testing.T) {
	gw := fakes.NewTracked()
	seedStore(gw)
	m := openedModel(t, gw)
	resolve(t, m, typeText(m, "login"))

	resolve(t, m, m.Update(testui.Press("ctrl+t")))
	if got := lastSearch(t, gw); got.Text != "login" || !got.IncludeClosed {
		t.Fatalf("ctrl+t searched for %#v, want login in all issues", got)
	}
	if got := resultIDs(m); got != "tm-1,tm-3,tm-4" {
		t.Fatalf("the results are %q, want the closed tm-4 too", got)
	}
	if view := plainView(m); !strings.Contains(view, "─ Results · all ") {
		t.Fatalf("the column title does not name the scope:\n%s", view)
	}

	resolve(t, m, m.Update(testui.Press("ctrl+t")))
	if got := lastSearch(t, gw); got.IncludeClosed {
		t.Fatal("a second ctrl+t did not return to open issues")
	}
	if view := plainView(m); !strings.Contains(view, "─ Results · open ") {
		t.Fatalf("the column title does not name the scope:\n%s", view)
	}
}

// The open scope did not search closed issues, so its miss says so; the all
// scope searched every issue and says No matches.
func TestAMissNamesTheScopeItSearched(t *testing.T) {
	gw := fakes.NewTracked()
	seedStore(gw)
	m := openedModel(t, gw)
	resolve(t, m, typeText(m, "zzz"))

	if view := plainView(m); !strings.Contains(view, "│  No open issue matches ") {
		t.Fatalf("the open scope does not name its miss:\n%s", view)
	}

	resolve(t, m, m.Update(testui.Press("ctrl+t")))
	view := plainView(m)
	if !strings.Contains(view, "│  No matches ") || strings.Contains(view, "No open issue matches") {
		t.Fatalf("the all scope does not say No matches:\n%s", view)
	}
}

// TestReservedKeysOfTheConfigAreTheKeysTheSurfacesTake pins the list config
// refuses a binding on against the code that takes those keys: every key that
// prints nothing and is the query's or the scope's is reserved, and nothing
// else is.
func TestReservedKeysOfTheConfigAreTheKeysTheSurfacesTake(t *testing.T) {
	reserved := config.ReservedKeys()
	var taken []string
	// A rune key and space are printable, which config refuses by rule, so
	// only the keys that print nothing are tried.
	for _, name := range testui.KeyNames() {
		msg := testui.Press(name)
		if !mode.IsQueryKey(msg) && !isScopeKey(msg) {
			if slices.Contains(reserved, msg.String()) {
				t.Errorf("config reserves %q, which no surface takes", msg.String())
			}
			continue
		}
		taken = append(taken, msg.String())
	}

	slices.Sort(taken)
	if !slices.Equal(taken, reserved) {
		t.Fatalf("the surfaces take %v before any binding, config reserves %v", taken, reserved)
	}
}

// The search loads one page and no other, so the header counts the page
// against every match the store holds, and the bottom border counts only the
// rows of the page below the window: the rest no key reaches.
func TestHeaderCountsThePageAgainstEveryMatchWhenTheStoreHoldsMore(t *testing.T) {
	gw := fakes.NewTracked()
	for i := 0; i < core.SearchLimit+5; i++ {
		gw.Memory.Seed(memoryrepo.Issue{ID: fmt.Sprintf("tm-%03d", i), Title: "Issue", Status: "open", Type: "task"})
	}
	m := openedModel(t, gw)

	if len(m.issues) != core.SearchLimit {
		t.Fatalf("the page holds %d results, want %d", len(m.issues), core.SearchLimit)
	}
	view := plainView(m)
	if !strings.Contains(view, fmt.Sprintf("─ %d of %d ─╮", core.SearchLimit, core.SearchLimit+5)) {
		t.Fatalf("the header does not count the page against every match:\n%s", view)
	}
	const drawn = 10
	if !strings.Contains(view, fmt.Sprintf("─ %d more ─╯", core.SearchLimit-drawn)) {
		t.Fatalf("the bottom border does not count the rows of the page past the window:\n%s", view)
	}
}

func TestMovementOpenDetailAndReloadReadTheBoardContext(t *testing.T) {
	gw := fakes.NewTracked()
	seedStore(gw)
	m := openedModel(t, gw)

	if got := selection(t, m.Update(testui.Press("down"))); got.Issue.ID != "tm-2" {
		t.Fatalf("down selected %q, want tm-2", got.Issue.ID)
	}
	if got := selection(t, m.Update(testui.Press("end"))); got.Issue.ID != "tm-3" {
		t.Fatalf("end selected %q, want tm-3", got.Issue.ID)
	}
	if cmd := m.Update(testui.Press("down")); cmd != nil {
		t.Fatal("down on the last result returned a command")
	}
	request := m.Update(testui.Press("enter"))()
	testui.AssertActionRequest(t, request, mode.Search, mode.ActionOpenDetail)
	if carried := request.(mode.ActionRequestMsg).Selection; carried == nil || carried.Issue.ID != "tm-3" {
		t.Fatalf("enter asked for the detail of %#v, want the selected result tm-3", carried)
	}

	// The reload key runs the query again and returns to the first result.
	before := len(gw.CallsFor(fakes.MethodSearch))
	reload := m.Update(testui.Press("alt+r"))
	if cmd := m.Reload(); cmd != nil {
		t.Fatal("a reload during a search in flight was not dropped")
	}
	if got := selection(t, resolve(t, m, reload)); got.Issue.ID != "tm-1" {
		t.Fatalf("reload left the selection on %q, want the first result", got.Issue.ID)
	}
	if got := len(gw.CallsFor(fakes.MethodSearch)) - before; got != 1 {
		t.Fatalf("reload ran %d searches, want 1", got)
	}
}

func TestEnterWithoutAResultOpensNothing(t *testing.T) {
	m := openedModel(t, fakes.NewTracked())
	if cmd := m.Update(testui.Press("enter")); cmd != nil {
		t.Fatal("enter on an empty result list returned a command")
	}
}

func TestAutoRefreshRunsTheQueryAgainAndKeepsTheSelectedIssue(t *testing.T) {
	gw := fakes.NewTracked()
	seedStore(gw)
	m := openedModel(t, gw)
	resolve(t, m, typeText(m, "login"))
	m.Update(testui.Press("down"))
	if got := m.selectedIssueID(); got != "tm-3" {
		t.Fatalf("setup: selected %q, want tm-3", got)
	}

	// A new match sorts ahead of the selected issue.
	gw.Memory.Seed(memoryrepo.Issue{ID: "tm-0", Title: "Login banner", Status: "open", Type: "task"})
	refresh := m.AutoRefresh()
	if m.AutoRefresh() != nil {
		t.Fatal("an auto refresh during a search in flight was not dropped")
	}
	resolve(t, m, refresh)

	if got := lastSearch(t, gw); got.Text != "login" {
		t.Fatalf("the refresh searched for %q, want the query login", got.Text)
	}
	if got := resultIDs(m); got != "tm-0,tm-1,tm-3" {
		t.Fatalf("the refreshed results are %q", got)
	}
	if got := m.selectedIssueID(); got != "tm-3" {
		t.Fatalf("the refresh moved the selection to %q, want tm-3", got)
	}
}

// TestAutoRefreshKeepsThePlaceInTheList: the operator did not ask for an auto
// refresh, so the list stays scrolled as it was, a move made while the search
// was in flight holds, and the selection stays on its row when its issue left
// the result.
func TestAutoRefreshKeepsThePlaceInTheList(t *testing.T) {
	gw := fakes.NewTracked()
	for i := 0; i < 60; i++ {
		gw.Memory.Seed(memoryrepo.Issue{ID: fmt.Sprintf("tm-%03d", i), Title: "Issue", Status: "open", Type: "task"})
	}
	m := openedModel(t, gw)

	// The selection stands above the last row of the window.
	m.Update(testui.Press("end"))
	for i := 0; i < 5; i++ {
		m.Update(testui.Press("up"))
	}
	row, offset := m.list.SelectedRow, m.list.ScrollOffset
	if row == offset || offset == 0 {
		t.Fatalf("setup: row %d at offset %d, want a row inside a scrolled window", row, offset)
	}

	resolve(t, m, m.AutoRefresh())
	if m.list.SelectedRow != row || m.list.ScrollOffset != offset {
		t.Fatalf("the refresh left row %d at offset %d, want row %d at offset %d", m.list.SelectedRow, m.list.ScrollOffset, row, offset)
	}

	refresh := m.AutoRefresh()
	m.Update(testui.Press("up"))
	moved := m.selectedIssueID()
	resolve(t, m, refresh)
	if got := m.selectedIssueID(); got != moved {
		t.Fatalf("the refresh took the selection to %q, want %q, where it moved meanwhile", got, moved)
	}

	row = m.list.SelectedRow
	if err := gw.Memory.CloseIssue(context.Background(), moved, domain.CloseIssueInput{}); err != nil {
		t.Fatalf("CloseIssue returned error: %v", err)
	}
	resolve(t, m, m.AutoRefresh())
	if got := m.selectedIssueID(); m.list.SelectedRow != row || got == moved {
		t.Fatalf("with its issue gone the selection is on row %d (%q), want row %d", m.list.SelectedRow, got, row)
	}
}

func TestClearQueryEmptiesTheQueryAndSearchesAgain(t *testing.T) {
	gw := fakes.NewTracked()
	seedStore(gw)
	m := openedModel(t, gw)

	if cleared, cmd := m.ClearQuery(); cleared || cmd != nil {
		t.Fatal("an empty query reported a clear")
	}

	resolve(t, m, typeText(m, "login"))
	cleared, cmd := m.ClearQuery()
	if !cleared {
		t.Fatal("a query with text did not report a clear")
	}
	resolve(t, m, cmd)
	if got := lastSearch(t, gw); got.Text != "" {
		t.Fatalf("the clear searched for %q, want the empty query", got.Text)
	}
	if got := resultIDs(m); got != "tm-1,tm-2,tm-3" {
		t.Fatalf("the cleared search lists %q, want the open issues", got)
	}
}

func TestFailedSearchKeepsTheRowsAndSaysSo(t *testing.T) {
	gw := fakes.NewTracked()
	seedStore(gw)
	m := openedModel(t, gw)

	gw.SetError(fakes.MethodSearch, errors.New("store unreadable"))
	resolve(t, m, typeText(m, "x"))

	if m.IsLoading() {
		t.Fatal("a failed search left the surface loading")
	}
	view := plainView(m)
	for _, want := range []string{"load failed: store unreadable", "Fix login prompt"} {
		if !strings.Contains(view, want) {
			t.Errorf("the surface does not draw %q:\n%s", want, view)
		}
	}
}

func TestSurfaceGolden(t *testing.T) {
	gw := fakes.NewTracked()
	seedStore(gw)
	m := openedModel(t, gw)
	resolve(t, m, typeText(m, "login"))
	resolve(t, m, m.Update(testui.Press("ctrl+t")))

	testui.AssertMatchesGoldenNormalized(t, []byte(m.View(0)), "model_results_all_w100.golden")
}

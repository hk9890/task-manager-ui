package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

// linkShell is the app started with runtime on a store of three issues, after
// its startup work ran.
func linkShell(t *testing.T, runtime RuntimeOptions) (Model, *fakes.TrackedRepository) {
	t.Helper()
	gw := fakes.NewTracked()
	seedReady(gw, "tm-1", "Fix login prompt", "task", 1)
	seedReady(gw, "tm-2", "Triage inbox", "task", 2)
	seedInProgress(gw, "tm-3", "Login audit", "task", 2)
	services, err := core.NewServices(gw, config.Default(), t.TempDir())
	if err != nil {
		t.Fatalf("NewServices: %v", err)
	}
	m := mustNewModelWithOptions(t, services, runtime)
	m = applyMessages(t, m, []tea.Msg{tea.WindowSizeMsg{Width: 160, Height: 30}})
	m = applyMessages(t, m, runBatch(m.Init()))
	return m, gw
}

func TestAnIssueLinkStartsOnDetailAndEscapeGoesToTheBoard(t *testing.T) {
	m, _ := linkShell(t, RuntimeOptions{Startup: core.Startup{OpenIssue: "tm-2"}})

	if m.active != mode.Detail {
		t.Fatalf("active: got %q, want Detail", m.active)
	}
	if got := m.detail.Detail.Summary.ID; got != "tm-2" {
		t.Errorf("Detail shows %q, want the issue of the link", got)
	}
	if id, _ := m.selectedIssueID(); id != "tm-2" {
		t.Errorf("selection: got %q, want the issue of the link", id)
	}
	testui.AssertContainsAll(t, testui.View(m), "Triage inbox")

	m = pressKey(t, m, "esc")
	if m.active != mode.Board {
		t.Errorf("Escape: on %q, want the board of the store", m.active)
	}
}

// An issue the store lacks fails as any detail read does: the pane says so,
// and the board is one Escape away.
func TestAnIssueLinkToAMissingIssueShowsTheFailedRead(t *testing.T) {
	m, _ := linkShell(t, RuntimeOptions{Startup: core.Startup{OpenIssue: "tm-404"}})

	if m.active != mode.Detail {
		t.Fatalf("active: got %q, want Detail", m.active)
	}
	testui.AssertContainsAll(t, testui.View(m), "tm-404", "not found")
	if m = pressKey(t, m, "esc"); m.active != mode.Board {
		t.Errorf("Escape: on %q, want the board", m.active)
	}
}

func TestAQueryLinkStartsOnTheSearchWithItsFilter(t *testing.T) {
	link := &domain.SearchIssuesQuery{Expr: `type == "bug"`, IncludeClosed: true, Sort: "updated", Reverse: true, Limit: 5}
	m, gw := linkShell(t, RuntimeOptions{Startup: core.Startup{OpenQuery: link}})

	if m.active != mode.Search || m.searchFrom != mode.Board {
		t.Fatalf("on %q from %q, want the search opened over the board", m.active, m.searchFrom)
	}
	got := lastStoreSearch(t, gw)
	if got.Expr != link.Expr || !got.IncludeClosed || got.Sort != "updated" || !got.Reverse || got.Limit != 5 {
		t.Errorf("search: got %+v, want the filter of the link", got)
	}
	testui.AssertContainsAll(t, testui.View(m), `Results · all · type == "bug"`)

	// Typed text narrows the link's result: the filter stays under it.
	m = typeInto(t, m, "login")
	if got := lastStoreSearch(t, gw); got.Text != "login" || got.Expr != link.Expr {
		t.Errorf("typed search: got %+v, want the text under the filter of the link", got)
	}

	// The link named the view the app started on. Closed and opened again,
	// the search runs without it, and draws none of the rows it found.
	m = pressKey(t, m, "esc")
	m = pressKey(t, m, "esc")
	if m.active != mode.Board {
		t.Fatalf("Escape twice: on %q, want the board", m.active)
	}
	assertSearchReopensWithoutTheLink(t, m, gw, "Triage inbox")
}

// Every way off the search drops the link, not only Escape: the tab keys and
// a tab click leave it too.
func TestLeavingTheSearchByTabDropsTheLink(t *testing.T) {
	link := &domain.SearchIssuesQuery{Expr: `type == "bug"`, IncludeClosed: true}
	m, gw := linkShell(t, RuntimeOptions{Startup: core.Startup{OpenQuery: link}})
	if m.active != mode.Search {
		t.Fatalf("active: got %q, want the search", m.active)
	}
	m = pressKey(t, m, "tab")
	if m.active == mode.Search {
		t.Fatal("tab: still on the search")
	}
	assertSearchReopensWithoutTheLink(t, m, gw, "Triage inbox")
}

func assertSearchReopensWithoutTheLink(t *testing.T, m Model, gw *fakes.TrackedRepository, wantRow string) {
	t.Helper()
	m = pressKey(t, m, "alt+f")
	if got := lastStoreSearch(t, gw); got.Expr != "" || got.Sort != "" || got.Reverse || got.IncludeClosed {
		t.Errorf("search opened again: got %+v, want neither the filter nor the scope of the link", got)
	}
	view := testui.View(m)
	testui.AssertContainsAll(t, view, "Results · open", wantRow)
	if strings.Contains(view, `type == "bug"`) {
		t.Error("the search opened again still names the expression of the link")
	}
}

// The store reads closed issues for an expression that names closed work,
// whatever the scope, so a link in the open scope does not title its result
// as open issues.
func TestAQueryLinkInTheOpenScopeClaimsNoScope(t *testing.T) {
	m, _ := linkShell(t, RuntimeOptions{Startup: core.Startup{OpenQuery: &domain.SearchIssuesQuery{Expr: `status == "closed"`}}})
	view := testui.View(m)
	testui.AssertContainsAll(t, view, `Results · status == "closed"`)
	if strings.Contains(view, "Results · open") {
		t.Error("the title claims the open scope for an expression that can select closed issues")
	}
}

// The operator may leave the Board before the health check answers. The link
// then opens nothing and stays off every later search.
func TestALinkOpensNothingOnceTheOperatorLeftTheBoard(t *testing.T) {
	gw := fakes.NewTracked()
	seedReady(gw, "tm-1", "Fix login prompt", "task", 1)
	services, err := core.NewServices(gw, config.Default(), t.TempDir())
	if err != nil {
		t.Fatalf("NewServices: %v", err)
	}
	m := mustNewModelWithOptions(t, services, RuntimeOptions{Startup: core.Startup{OpenQuery: &domain.SearchIssuesQuery{Expr: `type == "bug"`}}})
	m = applyMessages(t, m, []tea.Msg{tea.WindowSizeMsg{Width: 160, Height: 30}})
	check := m.Init()
	m = pressKey(t, m, "alt+c")
	if m.active != mode.Config {
		t.Fatalf("alt+c: on %q, want the configuration screen", m.active)
	}
	m = applyMessages(t, m, runBatch(check))
	if m.active != mode.Config {
		t.Errorf("after the health check: on %q, want the configuration screen still", m.active)
	}
	m = pressKey(t, m, "esc")
	assertSearchReopensWithoutTheLink(t, m, gw, "Fix login prompt")
}

// A link that opened no store starts on the startup-error screen: it reads
// nothing, draws the reason, and q quits.
func TestALinkErrorStartsOnTheErrorScreen(t *testing.T) {
	m, gw := linkShell(t, RuntimeOptions{Startup: core.Startup{LinkError: "invalid taskmgr link: \"taskmgr://x\x1b[31m\"\nsecond line"}})

	if got := len(gw.Calls()); got != 0 {
		t.Errorf("the error screen read the store %d times, want none", got)
	}
	view := testui.View(m)
	testui.AssertContainsAll(t, view, "Cannot open the link", "invalid taskmgr link", "second line", "q quit")
	if strings.Contains(m.View().Content, "\x1b[31m\"") {
		t.Error("the escape sequence of the link reached the terminal")
	}
	if _, cmd := m.Update(testui.Press("q")); !isQuitCmd(cmd) {
		t.Error("q: want quit on the error screen")
	}
}

// A search the operator opened and closed before the health check answered
// ran without the link. The link's search then runs as a new first search,
// with none of the typed text, so the title never names a filter the rows
// did not pass.
func TestAQueryLinkSearchesAgainAfterAnEarlierSearch(t *testing.T) {
	gw := fakes.NewTracked()
	seedReady(gw, "tm-1", "Fix login prompt", "task", 1)
	services, err := core.NewServices(gw, config.Default(), t.TempDir())
	if err != nil {
		t.Fatalf("NewServices: %v", err)
	}
	link := &domain.SearchIssuesQuery{Expr: `type == "bug"`}
	m := mustNewModelWithOptions(t, services, RuntimeOptions{Startup: core.Startup{OpenQuery: link}})
	m = applyMessages(t, m, []tea.Msg{tea.WindowSizeMsg{Width: 160, Height: 30}})
	check := m.Init()
	m = pressKey(t, m, "alt+f")
	m = typeInto(t, m, "login")
	m = pressKey(t, m, "esc")
	m = pressKey(t, m, "esc")
	if m.active != mode.Board {
		t.Fatalf("fixture: on %q, want the board", m.active)
	}
	m = applyMessages(t, m, runBatch(check))
	if m.active != mode.Search {
		t.Fatalf("after the health check: on %q, want the search", m.active)
	}
	if got := lastStoreSearch(t, gw); got.Expr != link.Expr || got.Text != "" {
		t.Errorf("search: got %+v, want the link's filter and no typed text", got)
	}
}

// Leaving a link's search forgets its selection: the row it names is gone, and
// a shell action must not reach it before the next search lands.
func TestLeavingALinkSearchForgetsItsSelection(t *testing.T) {
	m, _ := linkShell(t, RuntimeOptions{Startup: core.Startup{OpenQuery: &domain.SearchIssuesQuery{Expr: `type == "bug"`}}})
	m.selectedByMode[mode.Search] = &mode.Selection{Issue: domain.IssueSummary{ID: "tm-2"}}
	m = pressKey(t, m, "tab")
	if got := m.selectedByMode[mode.Search]; got != nil {
		t.Errorf("search selection after leaving: got %q, want none", got.Issue.ID)
	}
}

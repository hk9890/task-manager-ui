package app

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	detailmode "github.com/hk9890/task-manager-ui/internal/mode/detail"
	issueeditmode "github.com/hk9890/task-manager-ui/internal/mode/issueedit"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	uidetail "github.com/hk9890/task-manager-ui/internal/ui/detail"
)

// detailModelOnIssue returns a model in Detail with tm-1 loaded and settled.
func detailModelOnIssue(t *testing.T, gw *fakes.TrackedRepository) Model {
	t.Helper()

	seedReady(gw, "tm-1", "Ready first", "task", 1)
	seedIssueDetail(gw, domain.IssueDetail{
		Summary:     domain.IssueSummary{ID: "tm-1", Title: "Ready first", Status: "open", Type: "task", Priority: 1},
		Description: "detail body",
	})

	services, err := core.NewServices(gw, config.Default(), t.TempDir())
	if err != nil {
		t.Fatalf("NewServices: %v", err)
	}

	m := mustNewModel(t, services)
	m = applyMessages(t, m, runBatch(m.Init()))
	m = applyMessages(t, m, []tea.Msg{tea.WindowSizeMsg{Width: 160, Height: 40}})

	next, cmd := m.Update(testui.Press("enter"))
	m = next.(Model)
	m = applyMessages(t, m, runBatch(cmd))

	if m.active != mode.Detail {
		t.Fatalf("setup: expected Detail active, got %s", m.active)
	}
	return m
}

// TestPostMutationDetailReloadReportsItsLoad pins the pairing the load protocol
// requires: "BeginLoad must be what precedes every loadDetailCmd"
// (internal/mode/detail/model.go).
//
// The handler of a write result was the one site that issued a bare
// loadDetailCmd, so after an update, a close or a comment the header showed neither
// the spinner nor "Loading: detail" while the read ran, and a browse selection
// that moved in that window made the response fail the target-id guard and be
// thrown away.
func TestPostMutationDetailReloadReportsItsLoad(t *testing.T) {
	t.Parallel()

	for name, kind := range map[string]issueeditmode.Kind{
		"an issue": issueeditmode.KindEdit, "a new comment": issueeditmode.KindCommentAdd, "a comment": issueeditmode.KindCommentEdit,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			gw := fakes.NewTracked()
			m := withEditorOn(detailModelOnIssue(t, gw), kind, "tm-1")

			next, _ := m.Update(editorSavedMsg{wrote: true})
			m = next.(Model)

			if !m.detail.IsLoading() {
				t.Error("the post-mutation reload runs with detail.loading false: no spinner while it waits")
			}
			if m.detail.TargetID() != "tm-1" {
				t.Errorf("detail target after the mutation = %q, want tm-1; the response fails the target guard", m.detail.TargetID())
			}

			if !m.workInFlight() {
				t.Error("the shell reports no work in flight during the reload: the header draws no spinner")
			}
		})
	}
}

// TestRepeatedDetailRefreshIsSuppressedWhileOneIsInFlight pins the in-flight
// guard every browse tab has and Detail did not. Each repeat press issued
// another read against the store, and each extra ApplyLoadedDetail decremented
// the live drill-focus counter.
func TestRepeatedDetailRefreshIsSuppressedWhileOneIsInFlight(t *testing.T) {
	t.Parallel()

	gw := fakes.NewTracked()
	m := detailModelOnIssue(t, gw)

	reload := testui.Press("alt+r")

	mark := gw.CallCount()
	next, first := m.Update(reload)
	m = next.(Model)
	if first == nil {
		t.Fatal("the first reload issued no command")
	}

	// Press r again without letting the first response land.
	_, second := m.Update(reload)
	if second != nil {
		if msgs := runBatch(second); len(msgs) > 0 {
			t.Errorf("a second reload dispatched work while the first was in flight: %d messages", len(msgs))
		}
	}

	runBatch(first)
	if got := gw.CallCountSince(mark, fakes.MethodIssue); got != 1 {
		t.Errorf("holding r issued %d reads of the same issue, want 1", got)
	}
}

// TestGuardedSelectionPathStillAnchorsTheDetail pins the writes that moved into
// BeginLoad. ensureDetailForCurrentSelectionCmd skips BeginLoad on two paths —
// the target is already loading, or already loaded and not due for a refresh —
// and the selection id and the rail anchor were written nowhere else, so a
// re-fired selection for the row already on screen left the rail highlighting
// whichever dependency row the cursor was last moved to.
func TestGuardedSelectionPathStillAnchorsTheDetail(t *testing.T) {
	t.Parallel()

	gw := fakes.NewTracked()
	m := detailModelOnIssue(t, gw)

	if got := m.detail.SelectionID(); got != "tm-1" {
		t.Fatalf("setup: selection id = %q, want tm-1", got)
	}

	// Something clears the anchor while the same issue stays on screen — the
	// rail cursor moving off the issue is what does it in the app.
	m.detail.SelectBrowserIssue("")
	m.detail.AnchorSelection("tm-other")

	// The selection is re-reported for the row already loaded: both guards hit.
	m = applyMessages(t, m, []tea.Msg{mode.SelectionChangedMsg{
		Mode:      mode.Board,
		Selection: &mode.Selection{Issue: domain.IssueSummary{ID: "tm-1", Title: "Ready first"}},
	}})

	if got := m.detail.SelectionID(); got != "tm-1" {
		t.Errorf("selection id after a guarded re-selection = %q, want tm-1", got)
	}
}

// TestAResultForAnotherIssueChangesNothing: the read of an issue the operator
// left can land after the read of the next one began.
func TestAResultForAnotherIssueChangesNothing(t *testing.T) {
	t.Parallel()

	m := detailModelOnIssue(t, fakes.NewTracked())
	m.detail.BeginLoad("tm-1", detailmode.BeginLoadOptions{})

	m = applyMessages(t, m, []tea.Msg{detailLoadedMsg{issueID: "tm-9", detail: domain.IssueDetail{
		Summary:     domain.IssueSummary{ID: "tm-9", Title: "Left behind"},
		Description: "late body",
	}}})

	if !m.detail.IsLoading() {
		t.Error("the result for tm-9 ended the load of tm-1")
	}
	if got := m.detail.Detail; got.Summary.ID != "tm-1" || got.Description != "detail body" {
		t.Errorf("the detail is %q with the text %q, want tm-1 with its own text", got.Summary.ID, got.Description)
	}
}

// TestAShorterReloadClampsTheScroll: a reload keeps the scroll offset of the
// issue, which can be past the end of the new text.
func TestAShorterReloadClampsTheScroll(t *testing.T) {
	t.Parallel()

	m := detailModelOnIssue(t, fakes.NewTracked())
	reload := func(description string) {
		m.detail.BeginLoad("tm-1", detailmode.BeginLoadOptions{})
		m = applyMessages(t, m, []tea.Msg{detailLoadedMsg{issueID: "tm-1", detail: domain.IssueDetail{
			Summary:     domain.IssueSummary{ID: "tm-1", Title: "Ready first"},
			Description: description,
		}}})
	}

	reload(strings.Repeat("paragraph\n\n", 200))
	m.detail.FocusPane = uidetail.FocusPaneContent
	m = applyMessages(t, m, []tea.Msg{testui.Press("end")})
	if m.detail.ContentScrollOffset == 0 {
		t.Fatal("setup: end did not scroll the long text")
	}

	reload("short")
	if got := m.detail.ContentScrollOffset; got != 0 {
		t.Errorf("the scroll offset is %d after a reload to a text that fits the pane, want 0", got)
	}
}

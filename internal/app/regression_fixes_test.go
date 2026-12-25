package app

// regression_fixes_test.go locks in a batch of shell-level bug fixes so they
// cannot silently regress. Each Test below would fail against the pre-fix code:
//
//   - TestModeCycleKeepsSelectionAndAllowsEscape (lastBrowse invariant)
//   - TestToastStaleDismissDoesNotHideNewerToast (dismiss identity)

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/toaster"
)

// TestModeCycleKeepsSelectionAndAllowsEscape is the regression guard for
// applyModeCycle. The cycle now traverses the tab strip (Board, Docs, Search),
// so it no longer lands in Detail on its own — but applyModeCycle still has a
// Detail arm, and lastBrowse must stay a browse tab through both paths so the
// selection survives and Escape has somewhere to return to.
//
// Pre-fix cycling did `lastBrowse = active` unconditionally, leaving
// lastBrowse == Detail. That made currentSelection() return nil (blank Detail)
// and turned Escape (active = lastBrowse) into a no-op (stuck in Detail).
func TestModeCycleKeepsSelectionAndAllowsEscape(t *testing.T) {
	gw := fakes.NewTracked()
	seedReady(gw, "tm-1", "Ready first", "task", 1)
	seedInProgress(gw, "tm-2", "In progress", "task", 2)
	seedIssueDetail(gw, domain.IssueDetail{Summary: domain.IssueSummary{ID: "tm-1", Title: "Ready first", Status: "open", Priority: 1}, Description: "detail"})

	services, err := core.NewServices(gw, config.Default(), t.TempDir())
	if err != nil {
		t.Fatalf("NewServices: %v", err)
	}

	m := mustNewModel(t, services)
	m = applyMessages(t, m, runBatch(m.Init()))
	if m.active != mode.Board {
		t.Fatalf("expected board active after init, got %s", m.active)
	}
	if got := firstSelectionID(m, mode.Board); got != "tm-1" {
		t.Fatalf("expected board selection tm-1 after init, got %q", got)
	}

	// ModeCyclePrev (shift+tab / ctrl+pgup): prevMode(Board) == Agents, the
	// far end of the tab strip.
	next, cmd := m.Update(testui.Press("ctrl+pgup"))
	m = next.(Model)
	m = applyMessages(t, m, runBatch(cmd))
	if m.active != mode.Agents {
		t.Fatalf("expected ModeCyclePrev from Board to wrap to Agents, got %s", m.active)
	}
	if m.lastBrowse != mode.Agents {
		t.Fatalf("expected lastBrowse to follow the cycle to Agents, got %s", m.lastBrowse)
	}

	// Back to Board, then drill into Detail: lastBrowse must stay Board so the
	// board selection is what Detail loads.
	next, cmd = m.Update(testui.Press("ctrl+pgdown"))
	m = next.(Model)
	m = applyMessages(t, m, runBatch(cmd))
	if m.active != mode.Board {
		t.Fatalf("expected ModeCycleNext from Agents to wrap to Board, got %s", m.active)
	}

	next, cmd = m.Update(testui.Press("enter"))
	m = next.(Model)
	m = applyMessages(t, m, runBatch(cmd))
	if m.active != mode.Detail {
		t.Fatalf("expected enter to open Detail, got %s", m.active)
	}
	if m.lastBrowse != mode.Board {
		t.Fatalf("expected lastBrowse to stay Board while in Detail, got %s", m.lastBrowse)
	}
	sel := m.currentSelection()
	if sel == nil || sel.Issue.ID != "tm-1" {
		t.Fatalf("expected selection preserved as tm-1 in Detail, got %#v (regression: lastBrowse clobbered to Detail)", sel)
	}

	if m.detail.TargetID() != "tm-1" && m.detail.Detail.Summary.ID != "tm-1" {
		t.Fatalf("expected Detail to track tm-1 selection, target=%q detail=%q", m.detail.TargetID(), m.detail.Detail.Summary.ID)
	}

	// Escape must return to the tab we drilled in from, not stay stuck in Detail.
	next, cmd = m.Update(testui.Press("esc"))
	m = next.(Model)
	m = applyMessages(t, m, runBatch(cmd))
	if m.active != mode.Board {
		t.Fatalf("expected Escape from Detail to return to Board, got %s", m.active)
	}
}

// TestToastStaleDismissDoesNotHideNewerToast is the regression guard for the
// toaster.DismissMsg handler: it must hide the toast only when msg.Seq matches
// the currently shown toast. A stale timer from a superseded toast must be
// ignored. Pre-fix the handler hid unconditionally, so a stale dismiss would
// hide the newer toast early.
func TestToastStaleDismissDoesNotHideNewerToast(t *testing.T) {
	gw := fakes.NewTracked()
	services, err := core.NewServices(gw, config.Default(), t.TempDir())
	if err != nil {
		t.Fatalf("NewServices: %v", err)
	}

	m := mustNewModel(t, services)

	// Show a first toast, capture its identity, then a second toast that
	// supersedes it (seq advances).
	m.showToast("first toast", toaster.StyleInfo)
	firstSeq := m.toast.Seq()
	m.showToast("second toast", toaster.StyleInfo)
	currentSeq := m.toast.Seq()
	if currentSeq == firstSeq {
		t.Fatalf("expected toast seq to advance between Show calls, got %d twice", currentSeq)
	}

	// A stale dismiss from the first toast must NOT hide the current one.
	next, _ := m.Update(toaster.DismissMsg{Seq: firstSeq})
	m = next.(Model)
	if !m.toast.Visible() {
		t.Fatal("expected current toast to remain visible after a stale DismissMsg (regression: dismissed unconditionally)")
	}

	// The dismiss matching the current toast must hide it.
	next, _ = m.Update(toaster.DismissMsg{Seq: currentSeq})
	m = next.(Model)
	if m.toast.Visible() {
		t.Fatal("expected current toast to be hidden after a matching DismissMsg")
	}
}

// TestShowToastSchedulesDismissWithCurrentSeq pins the showToast→scheduler
// wiring: the auto-dismiss timer must be scheduled with the CURRENT toast
// identity (m.toast.Seq() after Show) and the standard 3s duration. If showToast
// passed a stale or wrong seq, the DismissMsg.Seq guard could never match and
// the toast would never auto-dismiss. The default test stub ignores its args,
// so this installs a capturing scheduler to assert the values.
func TestShowToastSchedulesDismissWithCurrentSeq(t *testing.T) {
	gw := fakes.NewTracked()
	services, err := core.NewServices(gw, config.Default(), t.TempDir())
	if err != nil {
		t.Fatalf("NewServices: %v", err)
	}
	m := mustNewModel(t, services)

	var gotDur time.Duration
	var gotSeq int
	var called bool
	m.scheduleToastDismiss = func(d time.Duration, seq int) tea.Cmd {
		gotDur, gotSeq, called = d, seq, true
		return nil
	}

	m.showToast("hello", toaster.StyleInfo)

	if !called {
		t.Fatal("showToast did not invoke the dismiss scheduler")
	}
	if gotSeq != m.toast.Seq() {
		t.Errorf("scheduled dismiss seq = %d, want current toast seq %d", gotSeq, m.toast.Seq())
	}
	if gotDur != 3*time.Second {
		t.Errorf("scheduled dismiss duration = %v, want 3s", gotDur)
	}
}

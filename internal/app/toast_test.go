package app

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	"github.com/hk9890/task-manager-ui/internal/ui/toaster"
)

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

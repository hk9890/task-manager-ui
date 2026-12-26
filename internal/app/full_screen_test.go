package app

// What the shell does for every full screen (mode.FullScreen), and where the
// store picker, the configuration screen and the issue editor differ.

import (
	"testing"

	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

func fullScreenShell(t *testing.T) Model {
	t.Helper()
	m := mustNewModel(t, pickerServices(t, &fakes.FakeStoreCatalog{Entries: registryEntries()}, "/stores/task-manager-ui"))
	return applyMessages(t, m, runBatch(m.Init()))
}

func openFullScreen(t *testing.T, key string, want mode.ID) Model {
	t.Helper()
	m := press(t, fullScreenShell(t), key)
	if m.active != want || m.screenReturn != mode.Board {
		t.Fatalf("%q opened %q returning to %q, want %q returning to the board", key, m.active, m.screenReturn, want)
	}
	return m
}

func TestTheTabKeysLeaveThePickerAndNoOtherFullScreen(t *testing.T) {
	for _, tc := range []struct {
		key    string
		screen mode.ID
		want   mode.ID
	}{
		{"alt+s", mode.StorePicker, mode.Docs},
		{"alt+c", mode.Config, mode.Config},
		{"alt+u", mode.IssueEdit, mode.IssueEdit},
	} {
		if m := press(t, openFullScreen(t, tc.key, tc.screen), "tab"); m.active != tc.want {
			t.Errorf("tab on %q landed on %q, want %q", tc.screen, m.active, tc.want)
		}
	}
}

// A selection that lands under a full screen starts no detail load. The
// configuration screen and the issue editor start it when they close; the
// store picker does not.
func TestASelectionUnderAFullScreenLoadsItsDetailWhenTheScreenCloses(t *testing.T) {
	for _, tc := range []struct {
		key    string
		screen mode.ID
		want   string
	}{
		{"alt+s", mode.StorePicker, "tm-1"},
		{"alt+c", mode.Config, "tm-2"},
		{"alt+u", mode.IssueEdit, "tm-2"},
	} {
		m := openFullScreen(t, tc.key, tc.screen)
		m = send(t, m, mode.SelectionChangedMsg{Mode: mode.Board, Selection: &mode.Selection{Issue: domain.IssueSummary{ID: "tm-2", Title: "In progress one", Status: "in_progress"}}})
		if got := m.detail.TargetID(); got != "tm-1" {
			t.Fatalf("under %q the detail target moved to %q, want tm-1", tc.screen, got)
		}

		m = press(t, m, "esc")
		if got := m.detail.TargetID(); m.active != mode.Board || got != tc.want {
			t.Errorf("after %q closed: on %q with the detail target %q, want the board with %q", tc.screen, m.active, got, tc.want)
		}
	}
}

// Enter on the active store asks for the picker to close. The request travels
// as a Cmd, so the operator can be on another surface when it arrives.
func TestAPickerRequestThatArrivesLateClosesNothing(t *testing.T) {
	m := openFullScreen(t, "alt+s", mode.StorePicker)
	next, request := m.Update(testui.Press("enter"))
	m = press(t, next.(Model), "esc", "tab", "alt+c")

	m = applyMessages(t, m, runBatch(request))
	if m.active != mode.Config || m.screenReturn != mode.Docs {
		t.Errorf("the late request left the operator on %q returning to %q, want the configuration screen returning to docs", m.active, m.screenReturn)
	}
}

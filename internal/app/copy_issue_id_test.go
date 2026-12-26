package app

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

// pressCopyID presses the copy key on m and returns what went to the clipboard.
func pressCopyID(t *testing.T, m Model) (Model, []string) {
	t.Helper()
	var copied []string
	m.copyText = func(text string) tea.Cmd {
		copied = append(copied, text)
		return nil
	}
	m = pressKey(t, m, "alt+y")
	return m, copied
}

func TestTheCopyKeySendsTheIDOfTheSelectedIssue(t *testing.T) {
	filtered := func(keys ...string) func(*testing.T) Model {
		return func(t *testing.T) Model {
			m, _ := filterShell(t)
			return press(t, m, keys...)
		}
	}
	for _, tc := range []struct {
		name   string
		shell  func(*testing.T) Model
		active mode.ID
		want   string
	}{
		{"Board", filtered(), mode.Board, "tm-1"},
		{"Docs", filtered("tab"), mode.Docs, "tm-8"},
		{"store search", filtered("alt+f", "down"), mode.Search, "tm-2"},
		{"Detail", filtered("down", "enter"), mode.Detail, "tm-2"},
		{"Detail of a related issue", func(t *testing.T) Model { return drilledIntoChild(t, fakes.NewTracked()) }, mode.Detail, "tm-child"},
		{"Agents", func(t *testing.T) Model { m, _ := agentsTab(t); return m }, mode.Agents, "tm-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, copied := pressCopyID(t, tc.shell(t))
			if !slices.Equal(copied, []string{tc.want}) {
				t.Errorf("sent %q to the clipboard, want %q once", copied, tc.want)
			}
			if toast := m.toast.View(); m.active != tc.active || !strings.Contains(toast, "Sent "+tc.want+" to the clipboard") {
				t.Errorf("on %q with toast %q, want %q and a toast that names %s", m.active, toast, tc.active, tc.want)
			}
		})
	}
}

func TestTheCopyKeyWithoutASelectedIssueCopiesNothingAndSaysSo(t *testing.T) {
	for name, shell := range map[string]func(*testing.T) Model{
		"empty Board": func(t *testing.T) Model {
			services, err := core.NewServices(fakes.NewTracked(), config.Default(), t.TempDir())
			if err != nil {
				t.Fatalf("NewServices returned error: %v", err)
			}
			m := mustNewModel(t, services)
			return applyMessages(t, m, runBatch(m.Init()))
		},
		"agent linked to no issue": func(t *testing.T) Model {
			m, _ := agentsTab(t)
			return pressKey(t, m, "down")
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, copied := pressCopyID(t, shell(t))
			if len(copied) != 0 || !strings.Contains(m.toast.View(), "No selected issue to copy the ID of") {
				t.Errorf("sent %q with toast %q, want nothing and the reason", copied, m.toast.View())
			}
		})
	}
}

// A surface that covers the selected row, or takes every key, neither copies
// nor types the key.
func TestTheCopyKeyDoesNothingOverTheSelectedIssue(t *testing.T) {
	for name, key := range map[string]string{
		"store picker":         "alt+s",
		"configuration screen": "alt+c",
		"issue editor":         "alt+u",
		"comment editor":       "alt+a",
		"help":                 "alt+h",
		"agent window":         "alt+i",
	} {
		t.Run(name, func(t *testing.T) {
			m, _, _, _ := agentShell(t, runningOnTab3())
			board := testui.View(m)
			m = pressKey(t, m, key)
			before := testui.View(m)
			if before == board {
				t.Fatalf("fixture: %s opened nothing", key)
			}
			m, copied := pressCopyID(t, m)
			if after := testui.View(m); len(copied) != 0 || after != before {
				t.Errorf("sent %q to the clipboard; the screen is\n%s\nwant\n%s", copied, after, before)
			}
		})
	}
}

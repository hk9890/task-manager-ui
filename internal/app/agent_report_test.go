package app

// How the shell names an agent and reports what it did: one name per agent
// in the window and in every toast.

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/core"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

// namedOnTab9 is an agent whose harness names it: its title is the name.
func namedOnTab9() agent.Agent {
	return agent.Agent{Ref: "demo:home:9", Session: "s-9", Label: "Tab 9", Name: "task-manager-ui-9", Status: agent.Idle}
}

// The window names a started agent by its title, as its row and the close
// toast do; so does the toast of its answer.
func TestTheWindowAndTheAnswerToastNameTheAgentByItsTitle(t *testing.T) {
	m, client, _, _ := agentShell(t)
	client.Started = namedOnTab9()
	client.Said = `{"status":"done","summary":"Shortened the title."}`

	m = pressKey(t, m, "alt+i")
	m = typeInto(t, m, "make the title shorter")
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "Agent · new conversation")
	m, cmd := submitPrompt(t, m)
	m.agentWin.Hide()
	m = applyMessages(t, m, runBatch(cmd))

	if view := m.toast.View(); !strings.Contains(view, "task-manager-ui-9 answered: Shortened the title.") {
		t.Errorf("toast = %q, want the answer reported by the agent's name", view)
	}
	m = pressKey(t, m, "alt+i")
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "Agent · task-manager-ui-9")
}

// The Detail legend leaves the agent key to the agent button, which stands
// on the ID line.
func TestTheDetailLegendLeavesTheAgentKeyToItsButton(t *testing.T) {
	m, _, _, _ := agentShell(t)
	footer := testui.Downsample(m.renderFooter())
	if !strings.Contains(footer, "panes") || strings.Contains(footer, "alt+i") {
		t.Errorf("legend = %q, want the Detail legend without alt+i", footer)
	}
}

// An error of the host can have several lines, and the reason is often in the
// last one. The toast cuts each line at the width of the screen, so it draws them
// one below the other.
func TestAReportOfAFailureDrawsEachLineOfTheError(t *testing.T) {
	failure := errors.New("revier: " + strings.Repeat("a long command line ", 6) + "\nthe reason: no such tab")
	gone := agent.GoneAgent("s-gone")
	for name, report := range map[string]func(m Model) tea.Msg{
		"close": func(m Model) tea.Msg {
			return agentClosedMsg{epoch: m.storeEpoch, closed: core.AgentClosed{Agent: namedOnTab9(), Err: failure}}
		},
		"resume": func(m Model) tea.Msg {
			return agentResumedMsg{epoch: m.storeEpoch, resumed: core.AgentResumed{Gone: gone, Err: failure}}
		},
		"start in the store left": func(m Model) tea.Msg {
			return promptDeliveredMsg{epoch: m.storeEpoch - 1,
				delivery: core.PromptDelivery{Conv: &core.Conversation{}, Started: true, Err: failure}}
		},
	} {
		m, _, _, _ := agentShell(t)
		m = send(t, m, report(m))
		if view := testui.Plain(testui.View(m)); !strings.Contains(view, "the reason: no such tab") {
			t.Errorf("%s: the toast does not draw the last line of the error:\n%s", name, view)
		}
	}
}

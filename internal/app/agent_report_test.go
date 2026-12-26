package app

// How the shell names an agent and reports what it did: one name per agent
// in the window and in every toast.

import (
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/agent"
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

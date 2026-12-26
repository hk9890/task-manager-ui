package agentwindow

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
)

const (
	screenWidth  = 120
	screenHeight = 24
)

// openWindow is a window on a new conversation about the open issue tm-1, with
// the default config and the live agents of rows.
func openWindow(t *testing.T, rows ...core.AgentRow) (*Model, ShellState) {
	t.Helper()
	defaults := config.Default()
	keys, err := config.ResolveKeyBindings(defaults.KeyBindings)
	if err != nil {
		t.Fatalf("ResolveKeyBindings returned error: %v", err)
	}
	shell := ShellState{
		Services:      core.Services{Config: defaults},
		Logger:        slog.New(slog.DiscardHandler),
		Agents:        &core.AgentState{},
		Conversations: &core.Conversations{},
		Rows:          rows,
	}
	live := make([]agent.Agent, 0, len(rows))
	for _, row := range rows {
		live = append(live, row.Agent)
	}
	shell.Services.ApplyPoll(shell.Logger, shell.Agents, live, nil)

	m := NewModel(keys)
	m.SetSize(screenWidth, screenHeight)
	m.Open(shell.Conversations, core.AgentContext{Issue: &domain.IssueDetail{
		Summary: domain.IssueSummary{ID: "tm-1", Title: "Ready first", Status: "open"},
	}})
	return m, shell
}

func rowOf(ref, session string) core.AgentRow {
	return core.AgentRow{Agent: agent.Agent{Ref: ref, Label: "Tab " + ref, Session: session, Status: agent.Idle}}
}

// press gives m the keys names and returns the requests it sends the shell.
func press(m *Model, shell ShellState, names ...string) []tea.Msg {
	var requests []tea.Msg
	for _, name := range names {
		requests = append(requests, testui.DrainCmd(m.HandleKey(testui.Press(name), shell))...)
	}
	return requests
}

func typeInto(m *Model, shell ShellState, text string) {
	m.HandleKey(testui.Runes(text), shell)
}

func plainView(m *Model, shell ShellState) string {
	return testui.AnsiEscapePattern.ReplaceAllString(m.View(shell), "")
}

// wantPrompt is the one prompt in requests.
func wantPrompt(t *testing.T, requests []tea.Msg) StepMsg {
	t.Helper()
	if len(requests) != 1 {
		t.Fatalf("requests = %+v, want one", requests)
	}
	step, ok := requests[0].(StepMsg)
	if !ok || step.Step.Kind != core.ChatPrompts {
		t.Fatalf("request = %+v, want a prompt", requests[0])
	}
	return step
}

func TestSlashListsTheCommandsAndTabCompletesOne(t *testing.T) {
	m, shell := openWindow(t)
	typeInto(m, shell, "/")
	testui.AssertContainsAll(t, plainView(m, shell), "/implement", "/review", "/groom")
	for _, gone := range []string{"/new", "/sessions", "/focus", "/close"} {
		if strings.Contains(plainView(m, shell), gone) {
			t.Errorf("the list still offers %s, now a button", gone)
		}
	}

	typeInto(m, shell, "re")
	press(m, shell, "tab")
	if m.input != "/review " {
		t.Errorf("input after tab = %q, want %q", m.input, "/review ")
	}
}

// Enter runs the command under the cursor of the list: a part of its name is
// enough.
func TestEnterRunsTheCommandUnderTheCursor(t *testing.T) {
	m, shell := openWindow(t)
	typeInto(m, shell, "/imp")
	prompt := wantPrompt(t, press(m, shell, "enter")).Step.Prompt
	if !strings.Contains(prompt.Text, "Implement taskmgr issue tm-1") {
		t.Fatalf("prompt = %+v, want the implement intent", prompt)
	}
}

// Enter on an intent typed in full runs it, though a longer intent starts
// with its name and comes first in the config.
func TestEnterRunsTheIntentTypedInFull(t *testing.T) {
	m, shell := openWindow(t)
	shell.Services.Config.Agent.Intents = []config.Intent{
		{Name: "review-all", Prompt: "Review every issue."},
		{Name: "review", Prompt: "Review {{issue.id}} only."},
	}
	typeInto(m, shell, "/review")
	prompt := wantPrompt(t, press(m, shell, "enter")).Step.Prompt
	if !strings.Contains(prompt.Text, "Review tm-1 only.") {
		t.Fatalf("prompt = %+v, want the review intent", prompt)
	}
}

// A lone slash and Enter run no command.
func TestASlashAloneRunsNothing(t *testing.T) {
	m, shell := openWindow(t)
	typeInto(m, shell, "/")
	if requests := press(m, shell, "enter"); len(requests) != 0 {
		t.Errorf("requests = %+v, want none", requests)
	}
	testui.AssertContainsAll(t, plainView(m, shell), "No command /.")
}

// Up and down walk the history past a recalled slash command.
func TestHistoryWalksPastASlashCommand(t *testing.T) {
	m, shell := openWindow(t)
	for _, line := range []string{"why?", "/sessions"} {
		typeInto(m, shell, line)
		press(m, shell, "enter")
	}

	press(m, shell, "up", "up")
	if m.input != "why?" {
		t.Errorf("input after two ups = %q, want %q", m.input, "why?")
	}
	press(m, shell, "down")
	if m.input != "/sessions" {
		t.Errorf("input after the down = %q, want %q", m.input, "/sessions")
	}
	press(m, shell, "down")
	if m.input != "" {
		t.Errorf("input past the last line = %q, want it empty", m.input)
	}
}

// A request names the conversation it was made on: New can put another one in
// the window before the shell has the request.
func TestARequestNamesTheConversationItWasMadeOn(t *testing.T) {
	m, shell := openWindow(t)
	asked := m.Chat().Conv
	typeInto(m, shell, "why?")
	prompt := wantPrompt(t, press(m, shell, "enter", "alt+n"))
	if prompt.Conv != asked || m.Chat().Conv == asked {
		t.Errorf("the request names %p and the window shows %p, want the first conversation %p and a new one", prompt.Conv, m.Chat().Conv, asked)
	}
}

// Enter on a session that left the list since the cursor moved to it opens no
// other one: the transcript says why.
func TestASessionThatLeftTheListIsNotOpened(t *testing.T) {
	first, second := rowOf("demo:home:3", "s-3"), rowOf("demo:home:4", "s-4")
	m, shell := openWindow(t, first, second)
	asked := m.Chat().Conv
	if requests := press(m, shell, "alt+s", "down"); !slices.Equal(requests, []tea.Msg{SessionsOpenedMsg{}}) {
		t.Fatalf("requests = %+v, want the Sessions list reported open", requests)
	}

	shell.Rows = []core.AgentRow{first}
	if requests := press(m, shell, "enter"); len(requests) != 0 || m.Chat().Conv != asked {
		t.Errorf("requests = %+v on session %q, want none on the conversation that was open", requests, m.Chat().Conv.Kept.Session)
	}
	testui.AssertContainsAll(t, plainView(m, shell), "The selected session left the list.")
}

// The keys and the wheel scroll the transcript, and stop at its first and at
// its last row.
func TestTheTranscriptStopsAtItsEnds(t *testing.T) {
	m, shell := openWindow(t)
	const last = screenHeight
	for line := range last + 1 {
		m.Chat().Conv.Note(fmt.Sprintf("note %d.", line))
	}
	wheel := func(kind mode.MouseKind) { m.HandleMouse(mode.MouseMsg{Kind: kind}, shell) }
	firstNote, lastNote := "note 0.", fmt.Sprintf("note %d.", last)

	atEnd := plainView(m, shell)
	testui.AssertContainsAll(t, atEnd, lastNote)
	wheel(mode.MouseWheelUp)
	testui.AssertNotContainsAny(t, plainView(m, shell), lastNote)
	wheel(mode.MouseWheelDown)
	wheel(mode.MouseWheelDown)
	if plainView(m, shell) != atEnd {
		t.Errorf("the wheel scrolled past the last row:\n%s", plainView(m, shell))
	}

	for range last {
		press(m, shell, "pgup")
	}
	atStart := plainView(m, shell)
	testui.AssertContainsAll(t, atStart, firstNote)
	wheel(mode.MouseWheelUp)
	if plainView(m, shell) != atStart {
		t.Errorf("the wheel scrolled past the first row:\n%s", plainView(m, shell))
	}
}

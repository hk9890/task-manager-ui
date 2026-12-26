package agentwindow

import (
	"fmt"
	"log/slog"
	"reflect"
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
	uiagentwindow "github.com/hk9890/task-manager-ui/internal/ui/agentwindow"
	"github.com/hk9890/task-manager-ui/internal/ui/overlay"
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
		Agents:        &core.AgentState{},
		Conversations: &core.Conversations{},
		Rows:          rows,
	}
	live := make([]agent.Agent, 0, len(rows))
	for _, row := range rows {
		live = append(live, row.Agent)
	}
	shell.Services.ApplyPoll(slog.New(slog.DiscardHandler), shell.Agents, live, nil)

	m := NewModel(keys)
	m.SetSize(screenWidth, screenHeight)
	m.Open(core.AgentContext{Issue: &domain.IssueDetail{
		Summary: domain.IssueSummary{ID: "tm-1", Title: "Ready first", Status: "open"},
	}})
	m.EndRead(shell.Conversations)
	return m, shell
}

func rowOf(ref, session string) core.AgentRow {
	return core.AgentRow{Agent: agent.Agent{Ref: ref, Label: "Tab " + ref, Session: session, Status: agent.Idle}}
}

// press gives m the keys names and returns the requests it sends the shell.
func press(m *Model, shell ShellState, names ...string) []tea.Msg {
	var requests []tea.Msg
	for _, name := range names {
		if request := m.HandleKey(testui.Press(name), shell); request != nil {
			requests = append(requests, request)
		}
	}
	return requests
}

func typeInto(m *Model, shell ShellState, text string) {
	m.HandleKey(testui.Runes(text), shell)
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
	testui.AssertContainsAll(t, testui.Plain(m.View(shell)), "/implement", "/review", "/groom")
	for _, gone := range []string{"/new", "/sessions", "/focus", "/close"} {
		if strings.Contains(testui.Plain(m.View(shell)), gone) {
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
	testui.AssertContainsAll(t, testui.Plain(m.View(shell)), "No command /.")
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

// A request names the conversation it was made on, also when New puts another
// one in the window after it.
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
	testui.AssertContainsAll(t, testui.Plain(m.View(shell)), "The selected session left the list.")
}

// During a read the prompt line takes what is typed. A key or a click that acts on
// the conversation waits, and so does all that is typed behind it, in order.
func TestTheInputBehindAKeyThatWaitsForTheReadWaitsToo(t *testing.T) {
	m, shell := openWindow(t)
	m.BeginRead()
	typeInto(m, shell, "firsty")
	press(m, shell, "backspace")
	m.HandlePaste(testui.Paste("-pasted"))
	if m.input != "first-pasted" {
		t.Errorf("the prompt line is %q during the read, want %q", m.input, "first-pasted")
	}

	x, y := testui.FindCell(t, testui.Plain(m.View(shell)), "Sessions alt+s")
	_, windowHeight := uiagentwindow.Size(screenWidth, screenHeight)
	left, top := overlay.Origin(overlay.Config{Width: screenWidth, Height: screenHeight, Position: overlay.Center}, screenWidth-2, windowHeight)
	enter, second, paste, click := testui.Press("enter"), testui.Runes("second"), testui.Paste("-too"), mode.MouseMsg{Kind: mode.MouseClick, X: left + x, Y: top + y}
	m.HandleKey(enter, shell)
	m.HandleKey(second, shell)
	m.HandlePaste(paste)
	m.HandleMouse(click, shell)
	if m.input != "first-pasted" || m.sessions {
		t.Errorf("during the read the prompt line is %q and Sessions is open %v, want neither changed", m.input, m.sessions)
	}

	if held, want := m.EndRead(shell.Conversations), []tea.Msg{enter, second, paste, click}; !reflect.DeepEqual(held, want) {
		t.Errorf("held = %+v, want %+v", held, want)
	}
	if prompt := wantPrompt(t, press(m, shell, "enter")).Step.Prompt; prompt.Shown != "first-pasted" {
		t.Errorf("after the read Enter sent %q, want %q", prompt.Shown, "first-pasted")
	}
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

	atEnd := testui.Plain(m.View(shell))
	testui.AssertContainsAll(t, atEnd, lastNote)
	wheel(mode.MouseWheelUp)
	testui.AssertNotContainsAny(t, testui.Plain(m.View(shell)), lastNote)
	wheel(mode.MouseWheelDown)
	wheel(mode.MouseWheelDown)
	if testui.Plain(m.View(shell)) != atEnd {
		t.Errorf("the wheel scrolled past the last row:\n%s", testui.Plain(m.View(shell)))
	}

	for range last {
		press(m, shell, "pgup")
	}
	atStart := testui.Plain(m.View(shell))
	testui.AssertContainsAll(t, atStart, firstNote)
	wheel(mode.MouseWheelUp)
	if testui.Plain(m.View(shell)) != atStart {
		t.Errorf("the wheel scrolled past the first row:\n%s", testui.Plain(m.View(shell)))
	}
}

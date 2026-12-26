package mode

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/domain"
)

// ID identifies a top-level workflow hosted by the root shell.
type ID string

const (
	Board ID = "board"
	Docs  ID = "docs"
	// Agents lists the agents of the store's project, linked to an issue or
	// not.
	Agents ID = "agents"
	// Search is the store search. It satisfies Browse and holds a selection,
	// but it is not a tab: it is absent from BrowseModes and is opened by a
	// shell action instead.
	Search ID = "search"
	Detail ID = "detail"
	// StorePicker lists the central task-manager stores on this machine. It is
	// neither a tab nor a drill-in: it sits above every browse surface and
	// renders instead of the shell.
	StorePicker ID = "store_picker"
	// Config is the configuration screen. Like StorePicker it sits above
	// every browse surface and renders instead of the shell.
	Config ID = "config"
	// IssueEdit is the issue editor: the full screen where an issue or a
	// comment is written. It sits above every browse surface too.
	IssueEdit ID = "issue_edit"
)

// BrowseModes lists the browse tabs in header order. Detail, StorePicker,
// Config and IssueEdit are not tabs: Detail is a drill-in reached from a
// browse mode and left with Escape, and the other three are full-screen
// surfaces above all of them.
var BrowseModes = []ID{Board, Docs, Agents}

// IsBrowse reports whether id is one of the browse tabs. The shell keeps
// lastBrowse pointing at one of these, so selection lookups always resolve.
func IsBrowse(id ID) bool {
	for _, browse := range BrowseModes {
		if browse == id {
			return true
		}
	}
	return false
}

// Browse is the contract every browse tab satisfies, and the store search with
// them. Board and Docs already had this exact method set; without an interface to hold them the
// shell hand-wrote the same dispatch once per tab at eight sites, and a missed
// site was silent behavioural drift rather than a build error.
//
// A new browse surface is an entry in BrowseModes, a registration in the
// shell's map, and one tab(...) call in the header (DESIGN-GUIDE.md).
type Browse interface {
	// Init starts the tab's first load. The shell calls it lazily, on first
	// entry, rather than at startup.
	Init() tea.Cmd

	// Update handles one message routed to this tab.
	Update(msg tea.Msg) tea.Cmd

	// View renders the tab. skeletonPhase drives the cold-start pulse.
	View(skeletonPhase int) string

	// SetSize gives the tab its workspace dimensions.
	SetSize(width, height int)

	// IsLoading reports whether work is in flight, which drives the header
	// spinner and suppresses a duplicate auto-refresh.
	IsLoading() bool

	// AutoRefresh returns the periodic reload command, or nil when the tab has
	// nothing to refresh.
	AutoRefresh() tea.Cmd

	// Reload is what the tab's reload key runs, which the shell's reload
	// button runs too. It returns nil while a load is already in flight.
	Reload() tea.Cmd

	// ClearQuery empties the tab's filter query. The shell calls it on Escape
	// before its own handling: cleared is false when the query was already
	// empty, and Escape then does what it does without a query.
	ClearQuery() (cleared bool, cmd tea.Cmd)

	// HasQuery reports whether the tab's filter query holds text: the
	// operator is typing into it.
	HasQuery() bool

	// TakesKey reports whether the tab takes this key for itself before any
	// binding. The shell asks the tab on screen, and runs no action on a key
	// it takes.
	TakesKey(msg tea.KeyPressMsg) bool
}

// FullScreen is the contract of every full screen: the store picker, the
// configuration screen and the issue editor. A full screen stands above every
// browse surface and renders instead of the shell. The shell opens one at a
// time and closes it to the surface it was opened from.
//
// A new full screen is an ID above and an entry in the shell's fullScreens.
type FullScreen interface {
	// HandleKey handles one key press before the shell does. A key that is not
	// consumed is the shell's, which lets only a few through: Escape, quit,
	// help and, where TabKeysLeave says so, the tab keys.
	HandleKey(msg tea.KeyPressMsg) (consumed bool, cmd tea.Cmd)

	// TabKeysLeave reports whether the tab keys leave the screen for a browse
	// tab.
	TabKeysLeave() bool

	// HandlePaste types pasted text. A screen with no text field drops it.
	HandlePaste(msg tea.PasteMsg)

	// HandleMouse handles one pointer event. While the screen is not up it
	// receives a MouseLeave alone.
	HandleMouse(msg MouseMsg) tea.Cmd

	// SetSize gives the screen the whole terminal inside the margin.
	SetSize(width, height int)

	// View renders the screen, its key legend included.
	View(shell ShellState) string

	// IsLoading reports whether the screen draws a spinner, which the shell
	// advances while the screen is up.
	IsLoading() bool
}

// ShellState is what a full screen draws that is the shell's.
type ShellState struct {
	SpinnerFrame int
	// Version is the build version.
	Version string
	// StoreOpen is false while the app has no store: nothing is below the
	// screen then, and Escape quits.
	StoreOpen bool
	// WebURL is the current address of the web interface that runs beside the
	// app, empty for none.
	WebURL string
}

// RefreshMode distinguishes the two reasons a browse tab reloads. It lives here
// rather than in one tab's package because every browse tab makes the same
// distinction, and a bare boolean at the call site — startReload(true) — says
// nothing about which of the two it means.
type RefreshMode int

const (
	// RefreshReload is a full reset of tab state: focus, selection, scroll and
	// content. It is the cold-start load and the operator's reload key.
	RefreshReload RefreshMode = iota

	// RefreshAuto is a background refresh that preserves the selection anchor
	// instead of resetting the tab.
	RefreshAuto
)

// Selection identifies the issue currently selected by a browse mode.
type Selection struct {
	Issue domain.IssueSummary
}

// SelectionChangedMsg is emitted by browse modes whenever the selected
// issue changes so the shell can update detail presentation state.
type SelectionChangedMsg struct {
	Mode      ID
	Selection *Selection
}

// ActionRequestMsg is emitted by browse modes for shell-owned actions.
type ActionRequestMsg struct {
	Mode   ID
	Action Action
	// Selection is the row an ActionOpenDetail opens: the selection the mode
	// held when it asked. The shell adopts it before it opens the detail, so
	// the request does not depend on a SelectionChangedMsg arriving first. The
	// editor actions leave it nil.
	Selection *Selection
	// Agent is the agent an ActionOpenAgent, an ActionCloseAgent or an
	// ActionSelectAgent acts on, as the mode drew it; the zero Agent for
	// every other action. An ActionSelectAgent names it by Session alone.
	Agent agent.Agent
}

// RequestActionCmd returns the Cmd that asks the shell for a shell-owned action
// on behalf of the mode with this id.
//
// It, RequestOpenDetailCmd and RequestAgentCmd are the constructors of the
// whole contract, so no mode builds the message inline.
func RequestActionCmd(id ID, action Action) tea.Cmd {
	return func() tea.Msg {
		return ActionRequestMsg{Mode: id, Action: action}
	}
}

// RequestOpenDetailCmd returns the Cmd that asks the shell to open the detail
// of selection, the row the mode with this id holds selected.
func RequestOpenDetailCmd(id ID, selection *Selection) tea.Cmd {
	return func() tea.Msg {
		return ActionRequestMsg{Mode: id, Action: ActionOpenDetail, Selection: selection}
	}
}

// RequestAgentCmd returns the Cmd that asks the shell for an action on the
// agent a — ActionOpenAgent, ActionCloseAgent or ActionSelectAgent — on
// behalf of the mode with this id.
func RequestAgentCmd(id ID, action Action, a agent.Agent) tea.Cmd {
	return func() tea.Msg {
		return ActionRequestMsg{Mode: id, Action: action, Agent: a}
	}
}

// Action identifies a shell-level action entry point.
type Action string

const (
	ActionOpenDetail Action = "open_detail"

	// ActionEditIssue and ActionAddComment are the edit button of the Content
	// pane and the add button of its Comments heading in Detail: each opens
	// what the shell key shown on it opens. The shell owns the editor, so a
	// mode asks for it through this contract rather than parking a flag for
	// the shell to poll after every key press.
	ActionEditIssue  Action = "open_issue_editor"
	ActionAddComment Action = "add_comment"

	// ActionEditComment opens the editor on the comment Detail has selected,
	// and ActionDeleteComment asks whether to delete it.
	ActionEditComment   Action = "edit_comment"
	ActionDeleteComment Action = "delete_comment"

	// ActionLaunchAgent is the agent button of the Content pane's ID line: it
	// opens the agent window on the issue.
	ActionLaunchAgent Action = "launch_agent"

	// ActionOpenAgent is Enter on a row of the Agents tab: the shell brings
	// that agent to the front, and resumes it first when it is gone.
	// ActionCloseAgent closes it, and asks first when it is busy.
	ActionOpenAgent  Action = "open_agent"
	ActionCloseAgent Action = "close_agent"

	// ActionSelectAgent is a click on the row of an agent in the Details
	// pane of Detail: the shell switches to the Agents tab with that agent
	// selected.
	ActionSelectAgent Action = "select_agent"

	// ActionPollAgents is the reload key of the Agents tab: the shell asks
	// the agent host for the live agents at once, as its poll does.
	ActionPollAgents Action = "poll_agents"
)

// MouseKind is what the pointer did.
type MouseKind int

const (
	// MouseMove is the pointer arriving on a cell, with no button involved.
	MouseMove MouseKind = iota
	// MouseLeave is the pointer leaving the surface: it carries no cell.
	MouseLeave
	// MouseClick is a press of the left button.
	MouseClick
	MouseWheelUp
	MouseWheelDown
)

// MouseMsg is one pointer event for a surface, in that surface's own
// coordinates: the shell subtracts its chrome, so (0, 0) is the first cell the
// surface draws. Only the surface on screen receives a cell; every other one
// receives a MouseLeave.
type MouseMsg struct {
	Kind MouseKind
	X, Y int
	// At is when the event arrived, which is what tells a double click from
	// two single ones.
	At time.Time
}

// Pointer is the cell the mouse is over, in a surface's own coordinates. A
// surface keeps the one its last MouseMsg left and derives its hover from it
// on every draw, so a row that scrolls or reloads under a still pointer is the
// one that lights up.
type Pointer struct {
	X, Y int
}

// Pointer is where msg leaves the pointer: on its cell, or nil once it has
// left the surface.
func (msg MouseMsg) Pointer() *Pointer {
	if msg.Kind == MouseLeave {
		return nil
	}
	return &Pointer{X: msg.X, Y: msg.Y}
}

// doubleClickWindow is how close two clicks on one target are to count as a
// double click. The desktop's own is between 400 and 500 ms.
const doubleClickWindow = 400 * time.Millisecond

// ClickTracker tells a double click from two single ones. A click selects and
// a second click on the same target opens it, so every surface with rows keeps
// one.
type ClickTracker struct {
	target string
	x, y   int
	at     time.Time
}

// Double records a click and reports whether it is the second of a double
// click. target names the row under the pointer, "" for none, and selected the
// row the surface holds selected as the click arrives.
//
// The second click counts when it lands on the row the first one selected, or
// on the same cell: selecting a row can scroll its list — a row drawn with
// only its first line is pulled into the window — and the operator
// double-clicking in place means the row they just selected, not the one that
// slid under the pointer. So on true the caller opens its current selection
// and selects nothing new. That is the row the first click selected only while
// nothing else moved the selection: a wheel notch, a key or a reload between
// the two clicks makes the second one a single click again. A double click is
// consumed, and a third click starts over.
func (t *ClickTracker) Double(target, selected string, msg MouseMsg) bool {
	last := *t
	*t = ClickTracker{target: target, x: msg.X, y: msg.Y, at: msg.At}
	sameCell := last.x == msg.X && last.y == msg.Y
	if last.target == "" || last.target != selected || (target != last.target && !sameCell) || msg.At.Sub(last.at) >= doubleClickWindow {
		return false
	}
	*t = ClickTracker{}
	return true
}

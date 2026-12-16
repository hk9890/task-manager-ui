package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/logging"
	"github.com/hk9890/task-manager-ui/internal/mode"
	agentsmode "github.com/hk9890/task-manager-ui/internal/mode/agents"
	boardmode "github.com/hk9890/task-manager-ui/internal/mode/board"
	configscreenmode "github.com/hk9890/task-manager-ui/internal/mode/configscreen"
	"github.com/hk9890/task-manager-ui/internal/mode/detail"
	docsmode "github.com/hk9890/task-manager-ui/internal/mode/docs"
	issueeditmode "github.com/hk9890/task-manager-ui/internal/mode/issueedit"
	searchmode "github.com/hk9890/task-manager-ui/internal/mode/search"
	storepickermode "github.com/hk9890/task-manager-ui/internal/mode/storepicker"
	"github.com/hk9890/task-manager-ui/internal/storecatalog"
	"github.com/hk9890/task-manager-ui/internal/ui/loading"
	"github.com/hk9890/task-manager-ui/internal/ui/modal"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
	"github.com/hk9890/task-manager-ui/internal/ui/toaster"
)

// Model is the root Bubble Tea shell for Task Manager UI.
//
// v1 detail presentation model keeps browse and full detail separated:
//   - Board prioritizes high-density triage browsing.
//   - Full issue inspection stays in dedicated detail mode.
type Model struct {
	services Services
	keys     config.ResolvedKeyBindings

	// appCtx is the application lifecycle context, cancelled when the process
	// is shutting down. Never nil — NewModelWithOptions defaults it to
	// context.Background().
	appCtx context.Context

	// ctx is the active store's context, derived from appCtx. Every repository
	// read issued by the shell or a browse mode uses it, so quitting abandons
	// them and so does switching stores: bindStore cancels it and derives a new
	// one.
	ctx         context.Context
	cancelStore context.CancelFunc

	// storeOpen is false only when the app started without a store to open. The
	// operator is held on the picker until one is opened: there is no board to
	// return to and no tab worth switching to.
	storeOpen bool

	// projectRootMissing is true when the active store's project path does not
	// stat. Launchers that run there are refused with the reason instead of
	// failing at exec time. Recomputed on every store bind.
	projectRootMissing bool

	// storeEpoch identifies the active store. Work issued against a store
	// carries it (see scoped), and a result that arrives after the store it was
	// issued against was switched away is dropped instead of rendered:
	// cancelling ctx stops a read, but a Bubble Tea command that has already
	// produced its message delivers it regardless.
	storeEpoch int

	// fatalErrTitle and fatalErrBody are set when a startup health check detects
	// that the app cannot run. When fatalErrTitle is non-empty, View() renders
	// the fatal error screen and Update() only handles quit keys and window resize.
	fatalErrTitle string
	fatalErrBody  string

	active mode.ID
	// lastBrowse is the browse tab the operator was last on. It is always a
	// tab (mode.IsBrowse), never Detail and never the store search: the tab
	// cycle steps from it, and Detail returns to it unless the search is up.
	lastBrowse mode.ID
	// searchFrom is the surface the store search was opened from — a browse
	// tab or Detail — and "" while the search is not up. The search is up from
	// openSearch until the operator leaves it for a tab or for that surface;
	// meanwhile it owns the selection, also under a Detail opened from it, and
	// is where that Detail returns to. It is what lets the search hold a
	// selection without lastBrowse ever naming something that is not a tab.
	searchFrom mode.ID
	// searchFromDrill is the drill-in of the Detail the store search was opened
	// from, or nil. The search takes the selection while it is up, so the
	// drill-in waits here until closeSearch returns to that Detail.
	searchFromDrill *mode.Selection

	// hoverTab is the header tab under the pointer, or "".
	hoverTab mode.ID
	// barPointer is the menu-bar column under the pointer, or nil. The bar
	// reads the lit button from it on every draw: the reload button is as wide
	// as the key of the surface on screen, so a key that changes the surface
	// moves the buttons after it under a pointer that sent no event.
	barPointer *int

	// press is where the left button went down, until it comes up; sel is the
	// box a drag from there selects (textselect.go). copyText puts a finished
	// selection on the clipboard with OSC 52, which reaches the clipboard of
	// the machine the terminal runs on, over ssh too; tests replace it.
	press    *screenCell
	sel      textSelection
	copyText func(string) tea.Cmd
	// selMenu is the menu a finished selection opens (selectmenu.go), or nil.
	selMenu *selectionMenu

	selectedByMode map[mode.ID]*mode.Selection

	// drillSelection is the issue Detail drilled into from its Dependencies
	// rail, or opened from the Agents tab. While it is set and Detail is active it IS the shell's selection:
	// the browse tab's row is not what the operator is looking at, so acting on
	// it would edit, close, comment on or launch against the wrong issue. It is
	// cleared whenever the shell leaves Detail or a browse tab moves its own
	// selection.
	drillSelection *mode.Selection

	board  *boardmode.Model
	docs   *docsmode.Model
	agents *agentsmode.Model
	search *searchmode.Model

	// storePicker is the full-screen store list. pickerReturn is the mode the
	// operator opened it from, so Escape puts them back exactly where they
	// were rather than on the home tab.
	storePicker  *storepickermode.Model
	pickerReturn mode.ID

	// configScreen is the full-screen configuration screen, and configReturn
	// the surface the operator opened it from, where Escape puts them back.
	configScreen *configscreenmode.Model
	configReturn mode.ID

	// editor is the full-screen issue editor, editorReturn the surface the
	// operator opened it from, where it closes to, and editorTarget what a
	// save writes to.
	editor       *issueeditmode.Model
	editorReturn mode.ID
	editorTarget editorTarget

	// pendingEditor is the request to open the editor that is still reading
	// what the editor opens with, and 0 for none; editorSeq numbers the
	// requests. Any key, click or wheel notch sets it to 0 at one choke point,
	// so the result that arrives later is dropped: the operator has moved on,
	// and Escape in particular cancels the open.
	editorSeq     int
	pendingEditor int

	detail detail.Model
	// detailLoadFailedID is the issue whose detail load failure the operator
	// was already told about.
	detailLoadFailedID string

	toast toaster.Model

	// showHelp puts the help screen in the surface's place, and helpOffset is
	// the first of its lines on screen.
	showHelp   bool
	helpOffset int

	// The action modal carries the store form, the comment delete question
	// or the agent close question. commentDelete is the comment the delete
	// question is about, and empty while another is open. agentClose is the
	// agent the close question is about, and nil while another is open.
	actionModal     modal.Model
	showActionModal bool
	storeForm       storeForm
	storeSubmits    int // the store form submits so far; numbers each one
	commentDelete   commentDelete
	agentClose      *agent.Agent

	// agentWin is the agent window, and agentConvs the agent conversations
	// of the store, the newest first, read from the session file once
	// (agentConvsLoaded).
	agentWin         agentWindow
	agentConvs       []*conversation
	agentConvsLoaded bool
	// agentConvsUnreadable is true when the session file did not read: the
	// window then saves nothing over it. agentSaveGen numbers the saves.
	agentConvsUnreadable bool
	agentSaveGen         int
	// agentButtonHover is true while the pointer is on the agent button of
	// the tab line.
	agentButtonHover bool

	focusKnown      bool
	terminalFocused bool

	// initDone records which browse tabs have had their first lazy Init()
	// fired. Docs is not pre-loaded at startup; the first switch to it triggers
	// Init() and marks it here so later entries do not reload.
	initDone map[mode.ID]bool

	refreshStateBySurface map[mode.ID]surfaceRefreshState

	// storeChanges carries the active store's change signals; nil when the
	// store is not watched. storeChangeSeq counts the signals received.
	storeChanges   <-chan struct{}
	storeChangeSeq int

	// agentPollInFlight is true while a poll runs, so ticks do not pile polls
	// up behind a slow agent host. agentPollFailing is true from a failed poll
	// to the next one that succeeds: a failure is logged once, not every
	// tick. projectLookupWait is the ticks left before a poll is tried again
	// after the host said the project root is no project of its own: outside
	// one every poll fails, and each one runs the host. agentPollOwed is set
	// when a tick skipped its poll because the terminal was not focused, so
	// the focus-in polls once and a quick focus change does not.
	agentPollInFlight bool
	agentPollFailing  bool
	projectLookupWait int
	agentPollOwed     bool
	// agentPollStartedAt is when the poll in flight began, and
	// liveAgentsPolledAt when the poll that gave liveAgents began: an issue
	// updated since may carry a label that poll did not see (agent.Link).
	agentPollStartedAt time.Time
	liveAgentsPolledAt time.Time

	// liveAgents is the agents of the last poll that answered, with each
	// agent the app started since put in and each it closed taken out.
	// liveAgentsKnown is false before the first answer and after a failed
	// poll, and agentPollErr is the error of that poll. agentPollStale is
	// set when the app started or closed an agent while a poll was in
	// flight: that poll began before the change, so its result is dropped
	// and another poll runs.
	liveAgents      []agent.Agent
	liveAgentsKnown bool
	agentPollErr    error
	agentPollStale  bool

	// agentStarts is the prompts of the agent window in flight, a start or a
	// prompt after an optional resume, and agentResumes the sessions a resume is in
	// flight for. A start or a resume waits for the agent's harness, which
	// takes seconds, so the header spinner turns while either is not empty.
	// Neither is cleared by a store switch: the result of each still comes.
	agentStarts  int
	agentResumes map[string]bool

	spinnerFrame int

	// spinnerTicking is true while a loading.TickMsg is scheduled. The tick used
	// to be armed at startup and re-armed unconditionally, so View() ran ten
	// times a second for the life of the process — every frame re-rendering the
	// issue markdown from scratch — and every frame after the first was
	// byte-identical and thrown away by Bubble Tea's diff. It is now armed only
	// while something is loading, and there is at most one chain at a time.
	spinnerTicking bool

	// width and height are the size every surface is drawn for: the terminal
	// less the screen margin. marginLeft and marginTop are the blank cells in
	// front of the screen's first cell and marginBottom the blank rows under
	// its last. The model does not keep the terminal's own size, so no surface
	// can be sized to it.
	width        int
	height       int
	marginLeft   int
	marginTop    int
	marginBottom int

	// sizeKnown is set to true once the first tea.WindowSizeMsg has been
	// processed. View() returns an empty string until sizeKnown is true so that
	// the first rendered frame always uses the actual terminal dimensions rather
	// than the defaultViewportWidth/defaultViewportHeight placeholders. This
	// prevents the "doubled column-top borders" artifact that occurred when
	// Bubble Tea rendered a short default-size frame immediately on startup and
	// then a taller post-resize frame that the terminal renderer could not fully
	// overwrite.
	sizeKnown bool

	runtime RuntimeOptions

	// scheduleRefreshTick, scheduleToastDismiss, scheduleSpinnerTick,
	// scheduleAgentPoll and awaitStoreChange are the per-Model scheduler
	// functions. Production code
	// initialises them to the default* functions; tests override them directly
	// on the Model instance without needing a global mutex.
	scheduleRefreshTick  func() tea.Cmd
	scheduleToastDismiss func(time.Duration, int) tea.Cmd
	scheduleSpinnerTick  func() tea.Cmd
	scheduleAgentPoll    func() tea.Cmd
	awaitStoreChange     func(<-chan struct{}) tea.Cmd
}

// NewModel builds the root shell model.
func NewModel(services Services) (Model, error) {
	return NewModelWithOptions(services, RuntimeOptions{})
}

// NewModelWithOptions builds the root shell model with runtime toggles.
// It returns an error if the keybindings in services.Config cannot be resolved,
// which can happen when callers construct Config directly (tests, programmatic
// embed) without going through config.Load.
func NewModelWithOptions(services Services, runtime RuntimeOptions) (Model, error) {
	keys, err := config.ResolveKeyBindings(services.Config.KeyBindings)
	if err != nil {
		return Model{}, fmt.Errorf("invalid keybindings in app model: %w", err)
	}

	ctx := runtime.Ctx
	if ctx == nil {
		ctx = context.Background()
	}

	m := Model{
		keys:   keys,
		appCtx: ctx,
		// The picker lists stores rather than reading one, so it lives on the
		// application's context and survives every store switch.
		storePicker: storepickermode.NewModel(ctx, services.StoreCatalog,
			logging.WithComponent(services.Logger, "storepicker"), keys),
		configScreen:         configscreenmode.NewModel(keys),
		editor:               issueeditmode.NewModel(keys),
		toast:                toaster.New(),
		width:                defaultViewportWidth,
		height:               defaultViewportHeight,
		runtime:              runtime,
		scheduleRefreshTick:  defaultScheduleRefreshTick,
		scheduleToastDismiss: defaultScheduleToastDismiss,
		scheduleSpinnerTick:  defaultScheduleSpinnerTick,
		scheduleAgentPoll:    defaultScheduleAgentPoll,
		awaitStoreChange:     defaultAwaitStoreChange,
		copyText:             tea.SetClipboard,
	}
	m.bindStore(services)
	m.storePicker.SetCreateTarget(runtime.StorelessDir)
	if runtime.LinkError != "" {
		m.fatalErrTitle = linkErrorTitle
		m.fatalErrBody = displaytext.Lines(runtime.LinkError)
	}
	if runtime.UnresolvedStore != "" {
		m.storeOpen = false
		m.active = mode.StorePicker
	}
	return m, nil
}

// bindStore makes services the active store. It cancels the previous store's
// context, derives a new one, and rebuilds every surface that reads a store —
// board, docs, agents, search, detail — with the state the shell keeps about
// them.
//
// It is the one construction path for those surfaces, at startup and on every
// switch, so a switch cannot keep a field that a per-mode Reset() forgot to
// clear.
func (m *Model) bindStore(services Services) {
	if m.cancelStore != nil {
		m.cancelStore()
	}
	m.ctx, m.cancelStore = context.WithCancel(m.appCtx)
	m.storeEpoch++
	m.services = services
	m.storeOpen = true
	m.projectRootMissing = projectRootMissing(services.ProjectRoot)
	// Before the first read of the store, or a change between the two is missed.
	m.storeChanges = m.watchStore(services.Repo)
	m.storeChangeSeq = 0

	m.board = boardmode.NewModel(m.ctx, services.Repo, logging.WithComponent(services.Logger, "board"), m.keys)
	m.docs = docsmode.NewModel(m.ctx, services.Repo, logging.WithComponent(services.Logger, "docs"), m.keys)
	m.search = searchmode.NewModel(m.ctx, services.Repo, logging.WithComponent(services.Logger, "search"), m.keys)
	var readAgent agentsmode.Read
	if services.Agents != nil {
		readAgent = services.Agents.Read
	}
	m.agents = agentsmode.NewModel(m.ctx, services.Repo, logging.WithComponent(services.Logger, "agents"), m.keys, readAgent)
	m.detail = detail.Model{Keys: m.keys}
	// The agents belong to the previous store's project. The poll a caller
	// starts after the bind resolves the new one.
	m.agentPollInFlight = false
	m.agentPollFailing = false
	m.projectLookupWait = 0
	m.agentPollOwed = false
	m.agentPollStartedAt, m.liveAgentsPolledAt = time.Time{}, time.Time{}
	m.liveAgents, m.liveAgentsKnown, m.agentPollErr, m.agentPollStale = nil, false, nil, false
	m.agentWin, m.agentConvs, m.agentConvsLoaded, m.agentConvsUnreadable = agentWindow{}, nil, false, false
	m.agents.SetAgents(nil, false, time.Time{}, m.agentsAbsent(nil), nil)
	m.applyWorkspaceSizeToBrowseModes()

	m.active = mode.Board
	m.lastBrowse = mode.Board
	m.searchFrom = ""
	m.searchFromDrill = nil
	m.pickerReturn = mode.Board
	m.selectedByMode = make(map[mode.ID]*mode.Selection)
	m.drillSelection = nil
	m.pendingEditor = 0
	m.detailLoadFailedID = ""
	m.showActionModal = false
	m.storeForm = storeForm{}
	m.commentDelete = commentDelete{}
	m.agentClose = nil
	m.fatalErrTitle, m.fatalErrBody = "", ""
	// Board is initialised eagerly — by Init at startup, by switchStore after a
	// switch — so it starts marked done and a later switch back to it does not
	// re-fire a load.
	m.initDone = map[mode.ID]bool{mode.Board: true}

	now := modelNow()
	m.refreshStateBySurface = map[mode.ID]surfaceRefreshState{
		mode.Board:  {lastRefresh: now},
		mode.Docs:   {lastRefresh: now},
		mode.Agents: {lastRefresh: now},
		mode.Search: {lastRefresh: now},
		mode.Detail: {},
	}

	m.storePicker.SetActiveStorePath(services.ActiveStorePath)
}

// switchStore makes an opened store the active one and loads its board.
func (m *Model) switchStore(opened storecatalog.Opened) tea.Cmd {
	services, err := m.services.ForStore(opened)
	if err != nil {
		m.logger().Error("failed to switch task-manager store", "store", opened.Name, "error", err.Error())
		return m.showToast(fmt.Sprintf("Failed to open store %s: %v", opened.Name, err), toaster.StyleError)
	}
	m.bindStore(services)
	// The startup resolution record names the store the app began on. After a
	// switch it no longer describes the store in use, so the switch says so.
	m.logger().Info("switched task-manager store",
		"store", opened.Name,
		"store_path", opened.StorePath,
		"project_path", opened.ProjectPath,
	)
	return batchCmds(
		m.scoped(m.board.Init()),
		m.waitForStoreChangeCmd(),
		m.pollAgentsCmd(),
		m.showToast(fmt.Sprintf("Opened store %s", opened.Name), toaster.StyleSuccess),
	)
}

// scopedMsg is a message produced by work issued against one store, tagged
// with that store's epoch.
type scopedMsg struct {
	epoch int
	msg   tea.Msg
}

// scoped tags every message cmd produces with the active store's epoch, so
// update drops it if the store has been switched by the time it arrives.
//
// Only store-bound work goes through it: browse-mode commands and the shell's
// repository reads. Timers stay unscoped — a refresh or spinner tick re-arms
// only from its own handler, so dropping one would stop the chain for good.
func (m Model) scoped(cmd tea.Cmd) tea.Cmd {
	return scopeCmd(m.storeEpoch, cmd)
}

func scopeCmd(epoch int, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		switch msg := cmd().(type) {
		case nil:
			return nil
		case tea.BatchMsg:
			// A batch is a list of commands the runtime runs, not a result, so
			// the tag goes on each of them rather than on the list.
			out := make(tea.BatchMsg, 0, len(msg))
			for _, inner := range msg {
				out = append(out, scopeCmd(epoch, inner))
			}
			return out
		default:
			// Bubble Tea's own messages — quit, exec, screen control — are
			// instructions to the runtime, which acts on them only if it can see
			// them. A tagged one would be delivered to update instead, and quit
			// would silently do nothing.
			if reflect.TypeOf(msg).PkgPath() == bubbleteaPkgPath {
				return msg
			}
			return scopedMsg{epoch: epoch, msg: msg}
		}
	}
}

// bubbleteaPkgPath is the import path of Bubble Tea's own message types.
var bubbleteaPkgPath = reflect.TypeOf(tea.QuitMsg{}).PkgPath()

// loadDetail loads one issue's detail from the active store.
func (m Model) loadDetail(issueID string) tea.Cmd {
	return m.scoped(loadDetailCmd(m.ctx, m.services, issueID))
}

// openStoreCmd opens a central store by registry name. It is not scoped: it is
// the work that decides which store is active, not work done inside one.
func openStoreCmd(ctx context.Context, catalog storecatalog.Catalog, name string) tea.Cmd {
	return func() tea.Msg {
		if catalog == nil {
			return storeOpenedMsg{name: name, err: errors.New("no store catalog is configured for this session")}
		}
		opened, err := catalog.Open(ctx, name)
		return storeOpenedMsg{name: name, opened: opened, err: err}
	}
}

// logger returns the injected runtime logger, which carries the session_id,
// project_root and build_version provenance and writes to the persistent JSON
// Lines log. Never write to slog.Default() from a runtime path: that is the
// stock stderr handler, and startInteractive suppresses stderr precisely
// because a stray write corrupts the alt-screen frame Bubble Tea owns.
func (m Model) logger() *slog.Logger {
	if m.services.Logger != nil {
		return m.services.Logger
	}
	return slog.Default()
}

// logWriteFailure records a write the store refused or could not take. The
// screen shows the refusal; the log also keeps its cause, which the screen
// leaves out — for a busy store, the store and the wait. An error that is no
// repository error is not a write failure, and is not recorded.
func (m Model) logWriteFailure(issueID string, err error) {
	var repoErr domain.RepositoryError
	if !errors.As(err, &repoErr) {
		return
	}
	attrs := []any{"error", err.Error()}
	if issueID != "" {
		attrs = append(attrs, "issue", issueID)
	}
	if repoErr.Cause != nil {
		attrs = append(attrs, "cause", repoErr.Cause.Error())
	}
	m.logger().Warn("issue write failed", attrs...)
}

// Init fires the startup health check and the spinner tick. Board loads are
// deferred until the health check passes (see startupHealthCheckMsg handler in
// Update). Docs is deferred further until the user first switches to it; see
// lazyInitActiveTabCmd.
func (m Model) Init() tea.Cmd {
	if m.fatalErrTitle != "" {
		return nil
	}
	if !m.storeOpen {
		// Nothing to health-check and no board to load: the app opens on the
		// picker and says why it is there. The refresh tick is still armed: it
		// re-arms only from its own handler, so a store opened from here would
		// otherwise never auto-refresh. While the picker is up it reads nothing.
		reason := m.runtime.UnresolvedStore
		cmds := []tea.Cmd{
			m.storePicker.Init(),
			func() tea.Msg { return unresolvedStoreMsg{reason: reason} },
		}
		if !m.runtime.DisableAutoRefresh {
			cmds = append(cmds, m.scheduleRefreshTick())
		}
		cmds = append(cmds, m.armAgentPoll())
		return tea.Batch(cmds...)
	}

	m.applyWorkspaceSizeToBrowseModes()
	healthCheckCmd := m.scoped(func() tea.Msg {
		err := m.services.Repo.HealthCheck(m.ctx)
		return startupHealthCheckMsg{err: err}
	})
	// The spinner tick is not armed here. Update arms it whenever something
	// starts loading and stops re-arming when nothing is, so an idle app draws
	// no frames; Init cannot set the armed flag anyway (value receiver).
	if m.runtime.DisableAutoRefresh {
		return healthCheckCmd
	}
	return batchCmds(healthCheckCmd, m.scheduleRefreshTick(), m.waitForStoreChangeCmd(), m.armAgentPoll())
}

// lazyInitActiveTabCmd fires the active browse surface's Init() exactly once —
// the first time that surface becomes active. Docs and the store search are
// not pre-loaded at startup, so the shell opens on Board with one repository
// read rather than three; the first switch pays for that surface and later
// switches reuse the already-loaded state until an explicit reload or the
// auto-refresh interval.
//
// Board is initialised eagerly by Init(), so it is absent from initDone and
// never re-fires here.
func (m *Model) lazyInitActiveTabCmd() tea.Cmd {
	if m.initDone[m.active] {
		return nil
	}
	tab := m.browseController(m.active)
	if tab == nil {
		return nil
	}
	if m.initDone == nil {
		m.initDone = make(map[mode.ID]bool, len(mode.BrowseModes))
	}
	m.initDone[m.active] = true
	m.markSurfaceRefreshed(m.active)
	return m.scoped(tab.Init())
}

// Update handles root-level shell messages.
//
// It wraps update so the spinner tick is armed at one choke point: whatever a
// handler did, the tick runs if and only if something is loading afterwards.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	focusCmd := m.focusFromInput(msg)
	next, cmd := m.update(msg)

	model, ok := next.(Model)
	if !ok {
		return next, cmd
	}
	refreshCmd := model.refreshAfterStoreChangeCmd()
	model.trackSurfaceLoads()
	// Whatever moved the screen, a tab switch or a resize, the Agents tab
	// learns here whether its pane is on screen to read for.
	var agentsCmd tea.Cmd
	if model.agents != nil {
		agentsCmd = model.scoped(model.agents.SetShown(model.active == mode.Agents))
	}
	return model, batchCmds(focusCmd, cmd, refreshCmd, agentsCmd, model.ensureSpinnerTickCmd())
}

// focusFromInput takes a key press or a click while the terminal is blurred
// as the focus-in: a terminal or a multiplexer that drops the focus-in would
// otherwise keep the agent poll off while the operator works in the app. A
// motion or a wheel event is no proof, as a terminal can send them to a
// window that is not focused.
func (m *Model) focusFromInput(msg tea.Msg) tea.Cmd {
	if !m.terminalBlurred() {
		return nil
	}
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseClickMsg:
		return m.regainFocus()
	}
	return nil
}

// regainFocus records that the terminal has the focus and catches up on what
// the blur held back: the agent poll a tick skipped, and on a store that is
// not watched, the refresh of the active surface.
func (m *Model) regainFocus() tea.Cmd {
	wasBlurred := m.terminalBlurred()
	m.focusKnown = true
	m.terminalFocused = true
	if !wasBlurred || m.runtime.DisableAutoRefresh {
		return nil
	}
	// While the wait after a root that is no project runs, the poll stays
	// owed: only a tick counts the wait down.
	var pollCmd tea.Cmd
	if m.agentPollOwed && m.projectLookupWait == 0 {
		m.agentPollOwed = false
		pollCmd = m.pollAgentsCmd()
	}
	// The watch reloads the surfaces also while the terminal is not focused,
	// so on a watched store only the agents are owed.
	if m.storeWatched() {
		return pollCmd
	}
	return batchCmds(pollCmd, m.maybeAutoRefreshActiveSurfaceCmdOnFocusRegain())
}

// ensureSpinnerTickCmd arms the spinner tick when work is in flight and no tick
// is already scheduled: long work renders the spinner (docs/DESIGN-GUIDE.md,
// Loading feedback), and nothing spins while nothing waits.
func (m *Model) ensureSpinnerTickCmd() tea.Cmd {
	if m.spinnerTicking || !m.workInFlight() {
		return nil
	}
	m.spinnerTicking = true
	return m.scheduleSpinnerTick()
}

func (m Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if scoped, ok := msg.(scopedMsg); ok {
		if scoped.epoch != m.storeEpoch {
			// Issued against a store that is no longer active. Rendering it
			// would put another project's issues on this store's surfaces.
			return m, nil
		}
		msg = scoped.msg
	}

	// The widgets and the query take a CR and an LF as one break or one space
	// each, so a pasted CRLF reaches every destination as one LF.
	if paste, ok := msg.(tea.PasteMsg); ok {
		paste.Content = strings.ReplaceAll(paste.Content, "\r\n", "\n")
		msg = paste
	}

	// Handle startup health check result before any other processing.
	if check, ok := msg.(startupHealthCheckMsg); ok {
		if check.err != nil {
			// Log every failure code, not only the one with a fatal screen. An
			// unreadable store directory or a corrupt store reached neither the
			// log docs/MONITORING.md points a diagnosing agent at nor a toast,
			// so the operator saw only whatever the following Dashboard call
			// happened to render.
			m.logger().Error("task-manager health check failed", "error", check.err)

			var gwErr domain.RepositoryError
			if errors.As(check.err, &gwErr) && gwErr.Code == domain.ErrorCodeNoDatabaseFound {
				m.fatalErrTitle = "No task-manager store here"
				m.fatalErrBody = "No task-manager store resolved for this directory: no local .tasks store, and no central store registered for it.\n\nRun 'taskmgr init' to create one, use --cwd to point at a directory that has one, or use --store-name to open a central store by name ('taskmgr store list' shows them)."
				return m, nil
			}
		}
		// Health check passed — fire board loads now. Calling m.board.Init()
		// here (from Update, which returns the model) correctly persists the
		// board mutation (pendingResults=4, inflight=true) unlike calling it
		// from Init() (value receiver, mutations discarded). The first agent
		// poll starts here for the same reason.
		return m, batchCmds(m.scoped(m.board.Init()), m.pollAgentsCmd(), m.openStartupLink())
	}

	// The program reports the terminal's colour profile when it starts, and
	// again when the terminal tells a better one. The hover roles depend on it.
	// The theme and the glyph set were applied at startup, so Apply cannot
	// refuse them here.
	if profile, ok := msg.(tea.ColorProfileMsg); ok {
		if profile.Profile != m.runtime.ColorProfile {
			m.runtime.ColorProfile = profile.Profile
			ui := m.services.Config.UI
			_ = styles.Apply(ui.Theme, ui.Glyphs, profile.Profile)
		}
		return m, nil
	}

	// When a fatal error is set, only handle window resize and quit.
	if m.fatalErrTitle != "" {
		switch msg := msg.(type) {
		case tea.WindowSizeMsg:
			m.setTerminalSize(msg)
		case tea.KeyPressMsg:
			if m.keys.Match(config.ShellContext, config.ShellActionQuit, msg) ||
				msg.String() == "q" || msg.String() == "ctrl+c" {
				return m, tea.Quit
			}
		}
		return m, nil
	}

	if mouse, ok := msg.(tea.MouseMsg); ok {
		// The one place a mouse event leaves the terminal's coordinates for
		// the screen's: everything after this counts from the cell the margin
		// puts the screen's first cell on.
		event := pointerOf(mouse)
		event.X -= m.marginLeft
		event.Y -= m.marginTop
		if m.selMenu != nil {
			return m.selectionMenuMouse(event)
		}
		// The window takes the mouse: the wheel scrolls its transcript, a
		// click runs a button, and a drag selects text, in it as anywhere
		// (decision 0006).
		if m.agentWin.visible && !m.overlayOpen() {
			if event.act == pointerWheel {
				return m.agentWindowMouse(mouse), nil
			}
			next, cmd, _ := m.mouseHeld(event)
			press := next.agentWindowPointer(event)
			return next, batchCmds(cmd, press)
		}
		next, cmd, handled := m.mouseHeld(event)
		if handled {
			return next, cmd
		}
		return next.handleMouse(event)
	}
	if size, ok := msg.(tea.WindowSizeMsg); ok && m.resizesScreen(size) {
		// A drag and the menu stand over a screen of the old size: the drag
		// ends without a copy, and the menu closes.
		m.press, m.sel, m.selMenu = nil, textSelection{}, nil
	}
	if m.selMenu != nil {
		switch msg := msg.(type) {
		case tea.KeyPressMsg:
			return m.selectionMenuKey(msg)
		case tea.PasteMsg:
			return m, nil
		}
	}
	if m.sel.active {
		switch msg := msg.(type) {
		case tea.KeyPressMsg:
			return m.selectingKey(msg)
		case tea.PasteMsg:
			// A paste would change the screen the selection stands over.
			return m, nil
		}
	}
	// The agent window takes every key and paste, under a question of the
	// action modal it opened (the close of its agent).
	if m.agentWin.visible && !m.overlayOpen() {
		switch msg := msg.(type) {
		case tea.KeyPressMsg:
			return m.agentWindowKey(msg)
		case tea.PasteMsg:
			m.agentWindowPaste(msg)
			return m, nil
		}
	}

	modeCmd := tea.Cmd(nil)
	if !m.shouldCaptureKeyForOverlay(msg) {
		modeCmd = m.forwardModeMessages(msg)
	}

	if m.overlayConsumes(msg) {
		return m.handleOverlayMessage(msg, modeCmd)
	}
	if m.showActionModal {
		// The focused input of the modal owns messages the shell cannot name:
		// its cursor blink and the result of a paste.
		nextModal, cmd := m.actionModal.Update(msg)
		m.actionModal = nextModal
		modeCmd = batchCmds(modeCmd, cmd)
	}

	switch msg := msg.(type) {
	case tea.FocusMsg:
		return m, batchCmds(modeCmd, m.regainFocus())
	case tea.BlurMsg:
		m.focusKnown = true
		m.terminalFocused = false
		return m, modeCmd
	case refreshTickMsg:
		if m.runtime.DisableAutoRefresh {
			return m, modeCmd
		}
		return m, batchCmds(modeCmd, m.scheduleRefreshTick(), m.maybeAutoRefreshActiveSurfaceCmd())
	case agentPollTickMsg:
		// Each poll runs a revier process, several percent of a core at
		// this rate, so no tick polls while the terminal is not focused; the
		// focus-in polls. The tick still re-arms: nothing else arms it, and
		// the wait after a root that is no project still counts down.
		if m.terminalBlurred() {
			m.agentPollOwed = true
			if m.projectLookupWait > 0 {
				m.projectLookupWait--
			}
			return m, batchCmds(modeCmd, m.scheduleAgentPoll())
		}
		return m, batchCmds(modeCmd, m.scheduleAgentPoll(), m.pollAgentsCmd())
	case agentsListedMsg:
		return m, batchCmds(modeCmd, m.applyAgentList(msg))
	case conversationStartedMsg:
		return m, batchCmds(modeCmd, m.handleConversationStarted(msg))
	case savedIssuesMsg:
		m.handleSavedIssues(msg)
		return m, modeCmd
	case joinedMsg:
		m.handleJoined(msg)
		return m, modeCmd
	case conversationPromptedMsg:
		return m, batchCmds(modeCmd, m.handleConversationPrompted(msg))
	case conversationAnsweredMsg:
		return m, batchCmds(modeCmd, m.handleConversationAnswered(msg))
	case agentResumedMsg:
		delete(m.agentResumes, msg.agent.Session)
		// Until a poll lists it, the resumed agent is live by the resume: a
		// second resume would open a second tab on its session, and a close
		// would unlink it instead.
		var added tea.Cmd
		if msg.epoch == m.storeEpoch && msg.resumed.Ref != "" {
			added = m.addStartedAgent(msg.resumed)
		}
		return m, batchCmds(modeCmd, added, m.reportAgentAction("resume", "Resumed", msg.agent, msg.epoch, msg.err))
	case agentClosedMsg:
		return m, batchCmds(modeCmd, m.handleAgentClosed(msg))
	case agentUnlinkedMsg:
		return m, batchCmds(modeCmd, m.handleAgentUnlinked(msg))
	case agentFocusedMsg:
		if msg.err != nil {
			return m, batchCmds(modeCmd, m.showToast(fmt.Sprintf("Could not bring the agent to the front: %v", msg.err), toaster.StyleError))
		}
		return m, modeCmd
	case storeChangedMsg:
		m.storeChangeSeq++
		return m, batchCmds(modeCmd, m.waitForStoreChangeCmd())
	case storeWatchEndedMsg:
		m.storeChanges = nil
		// A watch that ends in the burst of a write sends no signal for it, and
		// on a watched store no handler reloaded for that write. Count the end
		// as a change, so the write is read.
		m.storeChangeSeq++
		m.logger().Warn("store change watch ended; the refresh tick is the only trigger")
		return m, modeCmd
	case loading.TickMsg:
		m.spinnerFrame = loading.NextFrame(m.spinnerFrame)
		// This tick has fired; Update re-arms it only while work is in flight.
		m.spinnerTicking = false
		return m, modeCmd
	case tea.WindowSizeMsg:
		m.setTerminalSize(msg)
		m.applyWorkspaceSizeToBrowseModes()
		// The modal is sized here, open or not: an overlay does not consume a
		// resize.
		m.actionModal.SetSize(m.width, m.height)
		// The picker renders instead of the shell, so it takes the whole
		// screen rather than the workspace the browse tabs share.
		m.storePicker.SetSize(m.width, m.height)
		m.configScreen.SetSize(m.width, m.height)
		m.editor.SetSize(m.width, m.height)
		m.detail.ClampScroll(m.detailViewportWidth(), m.detailViewportHeight())
		return m, modeCmd
	case configscreenmode.ChangeMsg:
		return m, batchCmds(modeCmd, m.applyConfigChange(msg))
	case storepickermode.StoresLoadedMsg:
		return m, batchCmds(modeCmd, m.storePicker.Update(msg))
	case unresolvedStoreMsg:
		return m, batchCmds(modeCmd, m.showToast(msg.reason, toaster.StyleWarn))
	case storepickermode.OpenMsg:
		entry := msg.Entry
		if !entry.Health.Usable() {
			refusal := fmt.Sprintf("Store %s is %s and cannot be opened", entry.Name, entry.Health)
			// The reason takes a line of its own: the toast cuts each line at
			// the terminal width, and the cause is at the end of the reason.
			if entry.Detail != "" {
				refusal += "\n" + entry.Detail
			}
			return m, batchCmds(modeCmd, m.showToast(refusal, toaster.StyleWarn))
		}
		// Already the active store: leave the picker and touch nothing, rather
		// than rebuilding every surface to show what is already there.
		if entry.StorePath == m.services.ActiveStorePath {
			m.active = m.pickerReturn
			return m, modeCmd
		}
		return m, batchCmds(modeCmd, openStoreCmd(m.appCtx, m.services.StoreCatalog, entry.Name))
	case storepickermode.CreateMsg:
		// A store form rides the action-modal slot. Like the editor
		// requests below, it does not open over an overlay.
		if m.overlayOpen() {
			return m, modeCmd
		}
		return m, batchCmds(modeCmd, m.openStoreForm(msg.Kind, msg.Dir))
	case storeCreatedMsg:
		return m, batchCmds(modeCmd, m.handleStoreCreated(msg))
	case storeOpenedMsg:
		if msg.err != nil {
			m.logger().Error("failed to open task-manager store", "store", msg.name, "error", msg.err.Error())
			return m, batchCmds(modeCmd, m.showToast(fmt.Sprintf("Failed to open store %s: %v", msg.name, msg.err), toaster.StyleError))
		}
		return m, batchCmds(modeCmd, m.switchStore(msg.opened))
	case detailLoadedMsg:
		if msg.issueID != m.detail.TargetID() {
			return m, modeCmd
		}

		m.detail.FinishLoad(msg.err)
		m.markSurfaceRefreshed(mode.Detail)
		if msg.err != nil {
			// The Docs preview draws the selected doc from the shell's read:
			// the tab reads nothing itself.
			m.docs.ShowDocFailure(msg.issueID, msg.err.Error())
			// The store watch reloads a failed Detail on every change, so the
			// toast is shown for the first failure of an issue and not again.
			if msg.issueID == m.detailLoadFailedID {
				return m, modeCmd
			}
			m.detailLoadFailedID = msg.issueID
			return m, batchCmds(modeCmd, m.showToast("Failed to load selected issue details", toaster.StyleError))
		}
		m.detailLoadFailedID = ""
		m.docs.ShowDoc(msg.detail)

		if strings.TrimSpace(msg.issueID) == strings.TrimSpace(m.detail.SelectionID()) {
			m.detail.ApplyLoadedDetail(msg.issueID, msg.detail)
		} else {
			m.detail.ApplyPreviewDetail(msg.detail)
		}
		m.detail.ClampScroll(m.detailViewportWidth(), m.detailViewportHeight())
		return m, modeCmd
	case launchActionResultMsg:
		if msg.err != nil {
			return m, batchCmds(modeCmd, m.showToast(fmt.Sprintf("Launcher action %q failed: %v", msg.action, msg.err), toaster.StyleError))
		}
		return m, batchCmds(modeCmd, m.showToast(fmt.Sprintf("Launched %q in background (no return flow).", msg.action), toaster.StyleInfo))
	case editorLoadedMsg:
		return m, batchCmds(modeCmd, m.handleEditorLoaded(msg))
	case editorSavedMsg:
		return m, batchCmds(modeCmd, m.handleEditorSaved(msg))
	case commentDeletedMsg:
		return m, batchCmds(modeCmd, m.handleCommentDeleted(msg))
	case issueeditmode.SubmitMsg:
		// The request travels as a Cmd, so the editor can be gone when it
		// arrives.
		if m.active != mode.IssueEdit {
			return m, modeCmd
		}
		return m, batchCmds(modeCmd, m.submitEditor(msg))
	case issueeditmode.CancelMsg:
		if m.active != mode.IssueEdit {
			return m, modeCmd
		}
		return m, batchCmds(modeCmd, m.closeEditor())
	case mode.SelectionChangedMsg:
		if m.browseController(msg.Mode) == nil {
			return m, modeCmd
		}
		m.adoptSelection(msg.Mode, msg.Selection)
		// The picker is not a browse tab and shows no detail, so a selection
		// landing under it must not start a detail load: currentSelection() would
		// answer from lastBrowse, retargeting the Detail surface the operator
		// returns to and raising its failure toast over the store list. The
		// configuration screen and the issue editor are the same case, and a
		// Detail one was opened from may show a drilled-in issue that is not
		// that row.
		if m.active == mode.StorePicker || m.active == mode.Config || m.active == mode.IssueEdit {
			return m, modeCmd
		}
		return m, batchCmds(modeCmd, m.ensureDetailForCurrentSelectionCmd())
	case mode.ActionRequestMsg:
		// The request travels as a Cmd, so the operator can leave the
		// requesting mode before it arrives. Answering it then resolves the
		// target from a surface that is no longer on screen — and an ESC that
		// left the mode is what cancels the request.
		if msg.Mode != m.active {
			return m, modeCmd
		}
		// Only the detail opens under an overlay: the editor would take the
		// screen the overlay stands over.
		if m.overlayOpen() && msg.Action != mode.ActionOpenDetail {
			return m, modeCmd
		}
		switch msg.Action {
		case mode.ActionEditIssue:
			return m, batchCmds(modeCmd, m.openIssueEditor())
		case mode.ActionAddComment:
			return m, batchCmds(modeCmd, m.openCommentAdd())
		case mode.ActionEditComment:
			return m, batchCmds(modeCmd, m.openCommentEdit())
		case mode.ActionDeleteComment:
			return m, batchCmds(modeCmd, m.confirmCommentDelete())
		case mode.ActionLaunchAgent:
			return m, batchCmds(modeCmd, m.openAgentWindow(""))
		case mode.ActionOpenAgent:
			return m, batchCmds(modeCmd, m.openAgent(msg.Agent))
		case mode.ActionCloseAgent:
			return m, batchCmds(modeCmd, m.requestAgentClose(msg.Agent))
		case mode.ActionSelectAgent:
			return m, batchCmds(modeCmd, m.selectAgent(msg.Agent.Session))
		case mode.ActionPollAgents:
			return m, batchCmds(modeCmd, m.pollAgentsNow())
		}
		if msg.Action != mode.ActionOpenDetail {
			return m, modeCmd
		}
		if msg.Selection == nil {
			return m, batchCmds(modeCmd, m.showToast("No selected issue to open in detail mode", toaster.StyleWarn))
		}
		// The request carries the row it opens. The SelectionChangedMsg that
		// announces that row travels as a Cmd of its own and can arrive after
		// the request, so the stored selection may still be an older row.
		m.adoptSelection(msg.Mode, msg.Selection)
		if msg.Mode == mode.Agents {
			// Each poll can move or remove the rows of the Agents tab, so its
			// selection must not retarget the Detail opened from it.
			opened := *msg.Selection
			m.drillSelection = &opened
		}
		m.active = mode.Detail
		return m, batchCmds(modeCmd, m.ensureDetailForCurrentSelectionCmd())
	case detail.OpenRelatedIssueMsg:
		// The drill travels as a Cmd, as the request above does, so the
		// operator can leave Detail before it arrives.
		if m.active != mode.Detail {
			return m, modeCmd
		}
		return m, batchCmds(modeCmd, m.drillInto(msg.Ref))
	case toaster.DismissMsg:
		// Only dismiss when the timer belongs to the toast currently shown; a
		// stale timer from a superseded toast (two toasts within the dismiss
		// window) must not hide the newer one early.
		if msg.Seq == m.toast.Seq() {
			m.toast = m.toast.Hide()
		}
		return m, modeCmd
	case tea.KeyPressMsg:
		return m.handleShellKey(msg, modeCmd)
	case tea.PasteMsg:
		// A paste is typed text: it drops a pending editor open as a key does.
		// The active tab has it from forwardModeMessages and an open dialog
		// from handleOverlayMessage, so only the editor is left.
		m.pendingEditor = 0
		if m.active == mode.IssueEdit {
			_, editorCmd := m.editor.HandlePaste(msg)
			return m, batchCmds(modeCmd, editorCmd)
		}
		return m, modeCmd
	}

	return m, modeCmd
}

// showToast is the one way a toast reaches the screen. A toast often carries
// a path, a store name or an error text, so the message is cleaned here, line
// by line: the line feeds in it are the app's own.
func (m *Model) showToast(message string, style toaster.Style) tea.Cmd {
	m.toast = m.toast.Show(displaytext.Lines(message), style)
	// Tag the dismiss timer with this toast's identity so a stale timer from an
	// earlier toast cannot dismiss the one now on screen (see DismissMsg handler).
	return m.scheduleToastDismiss(3*time.Second, m.toast.Seq())
}

// showReport shows a report the operator reads to its end, over up to three
// lines. One that is cut to fit them stays until Escape or the next toast.
func (m *Model) showReport(message string, style toaster.Style) tea.Cmd {
	m.toast = m.toast.ShowReport(displaytext.Lines(message), style, m.width)
	if m.toast.Held() {
		return nil
	}
	return m.scheduleToastDismiss(3*time.Second, m.toast.Seq())
}

// issueScopedShellActions are the shell actions that act on the currently
// selected issue. A surface that has no issue selection swallows them rather
// than letting currentSelection() answer from a tab that is not on screen.
var issueScopedShellActions = []string{
	config.ShellActionCreateIssue,
	config.ShellActionUpdateIssue,
	config.ShellActionCloseIssue,
	config.ShellActionCommentIssue,
}

// The shell actions the menu bar also offers as buttons. The key switch and
// the bar both run them from here, so a button does what its key does.

func (m *Model) openHelp() tea.Cmd {
	m.showHelp = true
	m.helpOffset = 0
	return nil
}

func (m *Model) openStorePicker() tea.Cmd {
	if m.active == mode.StorePicker {
		return nil
	}
	m.pickerReturn = m.active
	m.active = mode.StorePicker
	m.storePicker.SetSize(m.width, m.height)
	m.storePicker.SetActiveStorePath(m.services.ActiveStorePath)
	// Re-listed on every open, not cached: a store registered from another
	// terminal since the last look must appear without a restart.
	return m.storePicker.Init()
}

// openConfig puts the configuration screen on screen, from a browse tab, the
// store search or Detail. It does not open over the store picker, as the
// search does not: with no store open the picker has nothing below it.
func (m *Model) openConfig() tea.Cmd {
	if m.active == mode.Config || m.active == mode.StorePicker {
		return nil
	}
	m.configReturn = m.active
	m.active = mode.Config
	m.configScreen.SetSize(m.width, m.height)
	ui := m.services.Config.UI
	m.configScreen.Open(shortHome(m.services.ConfigPath), ui.Theme, ui.Glyphs)
	return nil
}

// openSearch puts the store search on screen, from a browse tab or Detail. From
// a Detail that was opened from the search it is the way back to the results.
func (m *Model) openSearch() tea.Cmd {
	switch {
	case m.active == mode.Search, m.active == mode.StorePicker:
		return nil
	case m.searchFrom == "":
		m.searchFrom = m.active
		m.searchFromDrill = m.drillSelection
	}
	m.active = mode.Search
	m.clearDrillSelection()
	return batchCmds(m.lazyInitActiveTabCmd(), m.ensureDetailForCurrentSelectionCmd(), m.maybeAutoRefreshActiveSurfaceCmd())
}

// closeSearch returns to the surface the store search was opened from: a tab,
// or Detail on the issue it showed, a drilled-in one included.
func (m *Model) closeSearch() tea.Cmd {
	from, drill := m.searchFrom, m.searchFromDrill
	m.searchFromDrill = nil
	m.leaveSearch()
	if from == mode.Detail {
		m.active = mode.Detail
		m.drillSelection = drill
		return m.ensureDetailForCurrentSelectionCmd()
	}
	return m.switchToTab(from)
}

// leaveSearch takes the store search off the screen. The filter of a query
// link goes with it, and the next open searches again, as a first open does.
func (m *Model) leaveSearch() {
	m.searchFrom = ""
	if m.search.ClearLink() {
		m.initDone[mode.Search] = false
		// The selection names a row of the link's result, which is gone.
		delete(m.selectedByMode, mode.Search)
	}
}

func (m *Model) quit() tea.Cmd {
	return tea.Quit
}

// reloadActiveSurface does what the reload key of the surface on screen does.
func (m *Model) reloadActiveSurface() tea.Cmd {
	if m.active == mode.Detail {
		// The operator asked, so a load that fails again is told again.
		m.detailLoadFailedID = ""
		return m.reloadDetailCmd()
	}
	// Board is the shell's home tab, so an unknown active mode draws it
	// (renderBody) and the button reloads what is drawn.
	if m.active == mode.Agents {
		// The agents themselves come from the host, which the shell asks.
		return batchCmds(m.scoped(m.agents.Reload()), m.pollAgentsNow())
	}
	if tab := m.browseController(m.active); tab != nil {
		return m.scoped(tab.Reload())
	}
	return m.scoped(m.board.Reload())
}

// handleShellKey handles one key press for the shell: the pending-editor
// choke point, the mode-local capture and intent checks, and the shell
// keybinding switch. It is split out of update() so that message routing and
// key handling are readable separately; update() was 483 lines with a
// fifteen-case message switch and a nineteen-case key switch in one body.
//
// It takes the same modeCmd update() would have batched and returns the same
// (tea.Model, tea.Cmd) pair, so the branch is a move, not a rewrite.
func (m Model) handleShellKey(msg tea.KeyPressMsg, modeCmd tea.Cmd) (tea.Model, tea.Cmd) {
	// Single choke point: any key press drops a pending request to open the
	// editor, so the result that arrives later opens nothing. The state is
	// read first: Escape then cancels the open instead of leaving the mode.
	hadPendingEditor := m.pendingEditor != 0
	m.pendingEditor = 0

	// The picker gets first refusal on a key while it is up, then the shell
	// switch below still sees Escape, quit, help and the tab keys.
	if m.active == mode.StorePicker {
		if consumed, pickerCmd := m.storePicker.HandleKey(msg); consumed {
			return m, batchCmds(modeCmd, pickerCmd)
		}
		// Every action below acts on "the selected issue", which the picker does
		// not have: currentSelection() would answer with a browse row that is not
		// on screen, and the picker's help line names none of them. Editing,
		// closing or commenting on an issue the operator cannot see is the worst
		// available outcome, so the picker swallows them.
		for _, action := range issueScopedShellActions {
			if m.keys.Match(config.ShellContext, action, msg) {
				return m, modeCmd
			}
		}

		// With no store open there is nothing below the picker: no board to
		// return to and no tab to switch to. Escape leaves the app, quit and
		// help keep working, and every other key is inert.
		if !m.storeOpen {
			if m.keys.Match(config.ShellContext, config.ShellActionEscape, msg) {
				return m, batchCmds(modeCmd, tea.Quit)
			}
			if !m.keys.Match(config.ShellContext, config.ShellActionQuit, msg) &&
				!m.keys.Match(config.ShellContext, config.ShellActionHelp, msg) {
				return m, modeCmd
			}
		}
	}

	// The configuration screen takes its keys the same way. It has no issue
	// selection and no tab strip, and nothing below it is on screen, so of the
	// shell switch below it reaches only Escape, quit and help.
	if m.active == mode.Config {
		if consumed, configCmd := m.configScreen.HandleKey(msg); consumed {
			return m, batchCmds(modeCmd, configCmd)
		}
		if !m.keys.Match(config.ShellContext, config.ShellActionEscape, msg) &&
			!m.keys.Match(config.ShellContext, config.ShellActionQuit, msg) &&
			!m.keys.Match(config.ShellContext, config.ShellActionHelp, msg) {
			return m, modeCmd
		}
	}

	// The issue editor takes typed text, so it takes every key but quit, help
	// and Escape: nothing below it is drawn, and a rune is text there.
	if m.active == mode.IssueEdit {
		if consumed, editorCmd := m.editor.HandleKey(msg); consumed {
			return m, batchCmds(modeCmd, editorCmd)
		}
	}

	// A key the active tab takes for itself is that tab's alone. The tab
	// already has it from forwardModeMessages, so no shell action runs on it.
	if tab := m.browseController(m.active); tab != nil && tab.TakesKey(msg) {
		return m, modeCmd
	}

	if m.active == mode.Detail {
		m.detail.Keys = m.keys
		if consumed, detailCmd := m.detail.HandleKey(msg, m.detailViewportWidth(), m.detailViewportHeight()); consumed {
			return m, batchCmds(modeCmd, detailCmd)
		}
	}

	switch {
	case m.keys.Match(config.ShellContext, config.ShellActionQuit, msg):
		return m, batchCmds(modeCmd, m.quit())
	case m.keys.Match(config.ShellContext, config.ShellActionHelp, msg):
		return m, batchCmds(modeCmd, m.openHelp())
	case m.keys.Match(config.ShellContext, config.ShellActionStorePicker, msg):
		return m, batchCmds(modeCmd, m.openStorePicker())
	case m.keys.Match(config.ShellContext, config.ShellActionOpenSearch, msg):
		return m, batchCmds(modeCmd, m.openSearch())
	case m.keys.Match(config.ShellContext, config.ShellActionOpenConfig, msg):
		return m, batchCmds(modeCmd, m.openConfig())
	case m.keys.Match(config.ShellContext, config.ShellActionModeCycleNext, msg):
		m.applyModeCycle(nextMode(m.active, m.lastBrowse))
		return m, batchCmds(modeCmd, m.lazyInitActiveTabCmd(), m.ensureDetailForCurrentSelectionCmd(), m.maybeAutoRefreshActiveSurfaceCmd())
	case m.keys.Match(config.ShellContext, config.ShellActionModeCyclePrev, msg):
		m.applyModeCycle(prevMode(m.active, m.lastBrowse))
		return m, batchCmds(modeCmd, m.lazyInitActiveTabCmd(), m.ensureDetailForCurrentSelectionCmd(), m.maybeAutoRefreshActiveSurfaceCmd())
	case m.keys.Match(config.ShellContext, config.ShellActionEscape, msg):
		// An Escape that arrives while the editor is still opening cancels
		// that open and keeps the current mode: it does not pop Detail to the
		// Board while the load is in progress.
		if hadPendingEditor {
			return m, modeCmd
		}
		// A held toast stays until Escape, so it takes the first one.
		if m.toast.Held() {
			m.toast = m.toast.Hide()
			return m, modeCmd
		}
		// The picker is a surface above the shell, so leaving it restores the
		// mode it was opened from — including Detail — rather than popping to
		// the home tab. Nothing below it was touched, so its selection and
		// scroll position are still where the operator left them.
		if m.active == mode.StorePicker {
			m.active = m.pickerReturn
			return m, modeCmd
		}
		if m.active == mode.Config {
			// A selection that landed under the screen started no detail
			// load, so the surface below catches up here.
			m.active = m.configReturn
			return m, batchCmds(modeCmd, m.ensureDetailForCurrentSelectionCmd())
		}
		if m.active == mode.IssueEdit {
			// The typed text is discarded without a question.
			return m, batchCmds(modeCmd, m.closeEditor())
		}
		if m.active == mode.Detail {
			// Opened from the store search, Detail returns there: the query,
			// the results and the selection are as they were left.
			if m.searchFrom != "" {
				m.active = mode.Search
				m.clearDrillSelection()
				return m, modeCmd
			}
			// A drill-in left Detail on another issue: read the tab's
			// selection again, as a tab switch does, or the Docs preview
			// waits on a read nobody started.
			m.enterBrowseMode(m.lastBrowse)
			return m, batchCmds(modeCmd, m.ensureDetailForCurrentSelectionCmd())
		}
		// A tab with a query spends Escape on clearing it.
		if tab := m.browseController(m.active); tab != nil {
			if cleared, clearCmd := tab.ClearQuery(); cleared {
				return m, batchCmds(modeCmd, m.scoped(clearCmd))
			}
		}
		if m.active == mode.Search {
			return m, batchCmds(modeCmd, m.closeSearch())
		}
		// Board is the home tab: Escape from any other browse tab returns
		// there before it starts dismissing toasts.
		if mode.IsBrowse(m.active) && m.active != mode.Board {
			m.enterBrowseMode(mode.Board)
			return m, batchCmds(modeCmd, m.ensureDetailForCurrentSelectionCmd(), m.maybeAutoRefreshActiveSurfaceCmd())
		}
		m.toast = m.toast.Hide()
		return m, modeCmd
	case m.keys.Match(config.ShellContext, config.ShellActionReloadDetail, msg):
		if m.active != mode.Detail {
			return m, modeCmd
		}
		return m, batchCmds(modeCmd, m.reloadActiveSurface())
	case m.keys.Match(config.ShellContext, config.ShellActionCreateIssue, msg):
		return m, batchCmds(modeCmd, m.openNewIssue())
	case m.keys.Match(config.ShellContext, config.ShellActionUpdateIssue, msg):
		return m, batchCmds(modeCmd, m.openIssueEditor())
	case m.keys.Match(config.ShellContext, config.ShellActionCloseIssue, msg):
		return m, batchCmds(modeCmd, m.openIssueClose())
	case m.keys.Match(config.ShellContext, config.ShellActionCommentIssue, msg):
		return m, batchCmds(modeCmd, m.openCommentAdd())
	case m.keys.Match(config.ShellContext, config.ShellActionLaunchNvim, msg):
		if m.active != mode.Detail {
			return m, modeCmd
		}
		return m, batchCmds(modeCmd, m.launchCmd(LaunchActionNvim))
	case m.keys.Match(config.ShellContext, config.ShellActionLaunchOpencode, msg):
		if m.active != mode.Detail {
			return m, modeCmd
		}
		return m, batchCmds(modeCmd, m.launchCmd(LaunchActionOpencode))
	case m.keys.Match(config.ShellContext, config.ShellActionLaunchShell, msg):
		if m.active != mode.Detail {
			return m, modeCmd
		}
		return m, batchCmds(modeCmd, m.launchCmd(LaunchActionShellCommand))
	case m.keys.Match(config.ShellContext, config.ShellActionLaunchAgent, msg):
		if !m.storeOpen || m.active == mode.StorePicker || m.active == mode.Config || m.active == mode.IssueEdit {
			return m, modeCmd
		}
		return m, batchCmds(modeCmd, m.openAgentWindow(""))
	}

	return m, modeCmd
}

// overlayOpen reports whether the help screen or the action modal is on screen.
func (m Model) overlayOpen() bool {
	return m.showHelp || m.showActionModal
}

// overlayConsumes reports whether an open overlay takes msg from the shell: the
// keys and a paste, and the two messages a modal answers a key with. The
// mouse never arrives here; handleMouse takes it first.
//
// Every other message is the result of work the shell started, a tick or the
// store watch, and its handler in update() is the only thing that ends a
// loading state, re-arms a chain or reports an outcome. The rule was once the
// opposite, a list of the messages an overlay let through, and each message
// missing from that list stalled its chain for the rest of the session.
func (m Model) overlayConsumes(msg tea.Msg) bool {
	if !m.overlayOpen() {
		return false
	}
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg, modal.SubmitMsg, modal.CancelMsg:
		return true
	}
	return false
}

// handleOverlayMessage gives the open overlay a message it consumes
// (overlayConsumes).
func (m Model) handleOverlayMessage(msg tea.Msg, modeCmd tea.Cmd) (tea.Model, tea.Cmd) {
	if m.showActionModal {
		if _, ok := msg.(modal.CancelMsg); ok {
			m.showActionModal = false
			m.storeForm = storeForm{}
			m.commentDelete = commentDelete{}
			m.agentClose = nil
			return m, modeCmd
		}

		if submit, ok := msg.(modal.SubmitMsg); ok {
			switch {
			case m.agentClose != nil:
				return m, batchCmds(modeCmd, m.confirmAgentClose())
			}
			// No store form is open: the modal is the comment delete question.
			if m.storeForm.kind == 0 {
				return m, batchCmds(modeCmd, m.deleteComment())
			}
			return m, batchCmds(modeCmd, m.submitStoreForm(submit.Values))
		}

		nextModal, cmd := m.actionModal.Update(msg)
		m.actionModal = nextModal
		return m, batchCmds(modeCmd, cmd)
	}

	if k, ok := msg.(tea.KeyPressMsg); ok {
		m.helpKey(k)
	}
	return m, modeCmd
}

package app

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/mode"
)

// browseSurfaces lists every surface that satisfies mode.Browse: the tabs, and
// the store search, which is a browse surface in everything but the tab line.
var browseSurfaces = append(slices.Clone(mode.BrowseModes), mode.Search)

// browseTab pairs a browse surface with its controller.
type browseTab struct {
	ID  mode.ID
	Tab mode.Browse
}

// browseTabs returns the browse controllers in browseSurfaces order. Registering a
// tab is what wires it into forwarding, sizing, loading state and auto-refresh
// at once; before the mode.Browse interface existed the shell hand-wrote each of
// those once per tab, at eight sites in all.
//
// A tab the shell has not constructed yet is skipped rather than dereferenced.
func (m *Model) browseTabs() []browseTab {
	out := make([]browseTab, 0, len(browseSurfaces))
	for _, id := range browseSurfaces {
		if tab := m.browseController(id); tab != nil {
			out = append(out, browseTab{ID: id, Tab: tab})
		}
	}
	return out
}

// browseController returns the controller for id, or nil when there is none. The
// typed-nil check matters: a nil *board.Model stored in a mode.Browse is a
// non-nil interface, which would turn a skipped tab into a panic.
func (m *Model) browseController(id mode.ID) mode.Browse {
	switch id {
	case mode.Board:
		if m.board == nil {
			return nil
		}
		return m.board
	case mode.Docs:
		if m.docs == nil {
			return nil
		}
		return m.docs
	case mode.Agents:
		if m.agents == nil {
			return nil
		}
		return m.agents
	case mode.Search:
		if m.search == nil {
			return nil
		}
		return m.search
	}
	return nil
}

// fullScreens registers the full screens. An entry here is what wires one into
// the keys, the paste, the mouse, the sizing, the drawing, the spinner and
// Escape at once.
func (m *Model) fullScreens() map[mode.ID]mode.FullScreen {
	return map[mode.ID]mode.FullScreen{
		mode.StorePicker: m.storePicker,
		mode.Config:      m.configScreen,
		mode.IssueEdit:   m.editor,
	}
}

// openScreen is the full screen that stands over the shell, nil for none.
func (m *Model) openScreen() mode.FullScreen {
	return m.fullScreens()[m.active]
}

// showScreen puts the full screen with this id in the place of the surface on
// screen, which it closes to. The editor of an older request, still to load, must
// not take the place of this one: it would close to it, and drop what it holds.
func (m *Model) showScreen(id mode.ID) {
	m.pendingEditor = 0
	m.screenReturn = m.active
	m.active = id
	m.openScreen().SetSize(m.width, m.height)
}

// closeScreen returns to the surface the open full screen was opened from. A
// selection that landed under the screen started no detail load, so that
// surface catches up here. After the store picker it does not.
func (m *Model) closeScreen() tea.Cmd {
	fromPicker := m.active == mode.StorePicker
	m.active = m.screenReturn
	if fromPicker {
		return nil
	}
	return m.ensureDetailForCurrentSelectionCmd()
}

// runsUnderScreen reports whether a key the open full screen left runs its
// shell action: Escape, quit and help do, and the tab keys where the screen
// says so and there is a tab to go to. Every other action is inert. It would
// act on "the selected issue", which currentSelection() answers with a row that
// is not on screen, or put a surface over one that is itself above the shell.
func (m Model) runsUnderScreen(screen mode.FullScreen, msg tea.KeyPressMsg) bool {
	actions := []string{config.ShellActionEscape, config.ShellActionQuit, config.ShellActionHelp}
	if screen.TabKeysLeave() && m.storeOpen {
		actions = append(actions, config.ShellActionModeCycleNext, config.ShellActionModeCyclePrev)
	}
	return slices.ContainsFunc(actions, func(action string) bool {
		return m.keys.Match(config.ShellContext, action, msg)
	})
}

func (m *Model) forwardModeMessages(msg tea.Msg) tea.Cmd {
	tabs := m.browseTabs()
	cmds := make([]tea.Cmd, 0, len(tabs))
	for _, entry := range tabs {
		if !m.shouldForwardTo(entry.ID, msg) {
			continue
		}
		cmds = append(cmds, m.scoped(entry.Tab.Update(msg)))
	}
	return batchCmds(cmds...)
}

// shouldForwardTo reports whether msg goes to the tab with this id. A key and a
// paste belong to the active tab alone, and a resize to none: a tab is sized to
// the workspace by applyWorkspaceSizeToBrowseModes, not to the terminal.
// Everything else reaches all of them. The mouse never arrives here:
// handleMouse takes it first and gives the surface under the pointer a
// mode.MouseMsg in its own coordinates.
func (m Model) shouldForwardTo(id mode.ID, msg tea.Msg) bool {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg:
		return m.active == id
	case tea.WindowSizeMsg:
		return false
	}
	return true
}

func (m Model) shouldCaptureKeyForOverlay(msg tea.Msg) bool {
	if !m.overlayOpen() {
		return false
	}
	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg:
		return true
	}
	return false
}

// applyModeCycle switches the active mode to target while preserving the
// invariant that lastBrowse is always a browse mode (Board or Docs) —
// currentSelection() and the Escape handler rely on it. Entering a browse mode
// sets lastBrowse to it; entering Detail captures the browse mode we came from
// (mirroring the explicit Detail handler) and otherwise leaves lastBrowse
// untouched. The previous code did `lastBrowse = active` unconditionally, so
// cycling into Detail (e.g. prevMode(Board) == Detail) set lastBrowse = Detail,
// which made currentSelection() return nil (blank/stuck Detail view) and turned
// Escape (active = lastBrowse) into a no-op.
// Cycling also drops any drill-in: the tab strip returns the operator to a
// browse row, and that row is the selection every shell action then uses.
// The store search is not a tab, so it is never a target and never becomes
// lastBrowse; cycling to a tab leaves it (searchFrom).
func (m *Model) applyModeCycle(target mode.ID) {
	m.clearDrillSelection()
	switch {
	case mode.IsBrowse(target):
		m.active = target
		m.lastBrowse = target
		m.leaveSearch()
	case target == mode.Detail:
		if mode.IsBrowse(m.active) {
			m.lastBrowse = m.active
		}
		m.active = mode.Detail
	default:
		m.active = target
	}
}

// nextMode and prevMode cycle the header tab strip — Board, Docs — in
// mode.BrowseModes order. Detail is not a tab: it is a drill-in, so cycling
// from it steps off the tab lastBrowse points at rather than staying in Detail.
// The store search is not a tab either, and cycling from it does the same.
func nextMode(current mode.ID, lastBrowse mode.ID) mode.ID {
	return cycleBrowse(current, lastBrowse, 1)
}

func prevMode(current mode.ID, lastBrowse mode.ID) mode.ID {
	return cycleBrowse(current, lastBrowse, -1)
}

func cycleBrowse(current mode.ID, lastBrowse mode.ID, delta int) mode.ID {
	tabs := mode.BrowseModes

	from := current
	if !mode.IsBrowse(from) {
		from = lastBrowse
	}
	if !mode.IsBrowse(from) {
		from = mode.Board
	}

	idx := 0
	for i, tab := range tabs {
		if tab == from {
			idx = i
			break
		}
	}

	next := (idx + delta) % len(tabs)
	if next < 0 {
		next += len(tabs)
	}
	return tabs[next]
}

package app

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/mode"
	uiagents "github.com/hk9890/task-manager-ui/internal/ui/agents"
	uidetail "github.com/hk9890/task-manager-ui/internal/ui/detail"
	"github.com/hk9890/task-manager-ui/internal/ui/fatalerror"
	"github.com/hk9890/task-manager-ui/internal/ui/loading"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
	"github.com/hk9890/task-manager-ui/internal/version"
)

// The screen margin: the blank cells between the terminal's edge and
// everything the app draws, screenMarginCols on each side and screenMarginRows
// above and below. A terminal of marginMinWidth columns or fewer has none. A
// wider one gives the margin its next columns one at a time, the left one
// first, so the screen is never narrower than on a terminal a column smaller.
// The rows fill the same way from marginMinHeight, the top one first, at every
// width: rows that came with the first side column made the screen shorter on
// a terminal a column wider.
const (
	screenMarginRows = 1
	screenMarginCols = 2
	marginMinWidth   = 100
	marginMinHeight  = 24
)

// splitMargin takes size cells apart into the margin before the screen, the
// margin after it and the screen. The cells above floor go to the margin until
// it holds each on both sides, the one before the screen first.
func splitMargin(size, floor, each int) (before, after, screen int) {
	margin := textutil.Clamp(size-floor, 0, 2*each)
	return (margin + 1) / 2, margin / 2, size - margin
}

// setTerminalSize takes the terminal's size apart into the margin and the
// screen inside it. Nothing else acts on the terminal's size: shouldForwardTo
// keeps a resize from the tabs, and the shell sizes every other surface from
// the screen.
func (m *Model) setTerminalSize(msg tea.WindowSizeMsg) {
	m.sizeKnown = true
	m.marginLeft, _, m.width = splitMargin(msg.Width, marginMinWidth, screenMarginCols)
	m.marginTop, m.marginBottom, m.height = splitMargin(msg.Height, marginMinHeight, screenMarginRows)
}

// resizesScreen reports whether msg gives the screen inside the margin
// another size. A terminal can send the size it already has, and a change the
// margin takes up leaves every cell of the screen where it was.
func (m Model) resizesScreen(msg tea.WindowSizeMsg) bool {
	_, _, width := splitMargin(msg.Width, marginMinWidth, screenMarginCols)
	_, _, height := splitMargin(msg.Height, marginMinHeight, screenMarginRows)
	return width != m.width || height != m.height
}

// View is the frame and the terminal modes the program runs in. The modes are
// set on every frame, the empty one before the size is known included.
func (m Model) View() tea.View {
	view := tea.NewView(m.frame())
	view.AltScreen = true
	// Every motion, not only a drag: the pointer lights what it is over.
	view.MouseMode = tea.MouseModeAllMotion
	view.ReportFocus = true
	return view
}

// frame renders the screen inside the margin. It is the only place the margin
// is drawn: every surface, overlay and toast is on the screen, and so inside
// it.
func (m Model) frame() string {
	// Suppress the very first render until the terminal has sent us its real
	// dimensions via WindowSizeMsg. Without this guard the TUI emits a short
	// frame (defaultViewportHeight lines) immediately on startup; when
	// WindowSizeMsg then arrives the renderer produces a taller frame but only
	// partially overwrites the first one, leaving stale column-top border rows
	// visible above the correct render.
	if !m.sizeKnown {
		return ""
	}

	lines := strings.Split(m.screen(), "\n")
	left := strings.Repeat(" ", m.marginLeft)
	for idx := range lines {
		lines[idx] = left + lines[idx]
	}
	return strings.Repeat("\n", m.marginTop) + strings.Join(lines, "\n") + strings.Repeat("\n", m.marginBottom)
}

// screen renders the root shell at the size the margin leaves.
//
// A drag and the selection menu stand over the screen as it was when the drag
// began, and the toast is drawn live over that screen: its timer runs on, so a
// toast that came meanwhile would otherwise go unseen. The menu is drawn over
// the toast, so what a click lands on is what is drawn there.
func (m Model) screen() string {
	// The startup error comes first: with it up, update takes only a resize
	// and quit, so a drag or a menu drawn over it could never end.
	if m.fatalErrTitle != "" {
		return m.fatalScreen()
	}
	if m.sel.active {
		return m.withToast(m.sel.view())
	}
	if m.selMenu != nil {
		return m.selMenu.view(m.width, m.height, m.withToast(m.selMenu.backdrop))
	}

	view := m.withAgentWindow(m.renderSurface())

	// Every overlay is applied in one place, for whatever surface is underneath.
	// An overlay that renders for the shell and not for the picker is still live
	// and still holds the keyboard — invisible, and with no way out.
	// The toast stands under the modal, except where it carries the refusal
	// a screen too short has no room for in the modal (refuseStoreForm).
	if !m.showActionModal {
		return m.withToast(view)
	}
	if !m.actionModal.RefusalDrawn() {
		return m.withToast(m.actionModal.Overlay(view))
	}
	return m.actionModal.Overlay(m.withToast(view))
}

// frozenScreen is the screen a drag freezes: the screen without the toast,
// which screen draws live over the freeze. No drag begins while the startup
// error is up: update takes no mouse event then.
func (m Model) frozenScreen() string {
	view := m.withAgentWindow(m.renderSurface())
	if m.showActionModal {
		view = m.actionModal.Overlay(view)
	}
	return view
}

func (m Model) fatalScreen() string {
	return fatalerror.Render(fatalerror.State{
		Title:  m.fatalErrTitle,
		Body:   m.fatalErrBody,
		Width:  m.width,
		Height: m.height,
	})
}

func (m Model) withToast(view string) string {
	if !m.toast.Visible() {
		return view
	}
	return m.toast.Overlay(view, m.width, m.height)
}

// renderSurface renders whatever surface is active, without overlays.
//
// The picker is not a tab and not a drill-in: it renders instead of the shell,
// so the header and the legend are absent while it is up and it draws its own
// legend (docs/DESIGN-GUIDE.md). The configuration screen and the issue editor
// are the same, and so is the help screen, which stands in the place of whatever surface is active.
func (m Model) renderSurface() string {
	if m.showHelp {
		return firstLines(m.renderHelp(), m.height)
	}

	switch m.active {
	case mode.StorePicker:
		return firstLines(m.storePicker.View(m.spinnerFrame, styles.KeyLegend(storePickerHints(m.keys, m.storeOpen), styles.ScreenTextWidth(m.width))), m.height)
	case mode.Config:
		return firstLines(m.configScreen.View(version.Version, styles.KeyLegend(configScreenHints(m.keys), styles.ScreenTextWidth(m.width))), m.height)
	case mode.IssueEdit:
		return firstLines(m.editor.View(version.Version, styles.KeyLegend(editorHints(m.keys, m.editorTarget.kind), styles.ScreenTextWidth(m.width))), m.height)
	}

	// A renderer keeps a floor of rows however short the workspace is. The body
	// is cut to the workspace, so the header stays on the screen's row 0 and
	// the legend on the row handleMouse takes for it: Bubble Tea drops the top
	// of a frame taller than the terminal, and every click then lands a row
	// off.
	header, footer := m.renderHeader(), m.renderFooter()
	body := firstLines(m.renderBody(), m.workspaceHeight(header, footer))
	return firstLines(lipgloss.JoinVertical(lipgloss.Left, header, body, footer), m.height)
}

// firstLines cuts s to its first count lines.
func firstLines(s string, count int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= count {
		return s
	}
	return strings.Join(lines[:max(0, count)], "\n")
}

// The header's geometry. renderHeader draws from it, and tabAt and barCells
// read a column back through it, so a click lands on what is drawn there.
const (
	// The three header lines: the menu bar, the rule, the view tabs. Detail
	// draws the first two only.
	headerMenuRow = 0
	headerTabsRow = 2

	// browseHeaderRows and detailHeaderRows are the header's height over a
	// browse surface and over Detail. A surface is sized from its own, never
	// from the header on screen: a resize in Detail must not give the board
	// the row Detail has more.
	browseHeaderRows = 3
	detailHeaderRows = 2

	headerSpinnerCols = 2
	headerTabPadding  = 1
	headerTabGap      = 1
	// headerBarGap is the least space between the last button and the version.
	headerBarGap = 2
	// storeLabelMax is the widest a store name is drawn on the menu bar, and
	// storeLabelFloor the narrowest it is cut to before a button is dropped.
	storeLabelMax   = 24
	storeLabelFloor = 8
	// barSeparator stands between two buttons.
	barSeparator = " · "
)

// tabLabels names each browse tab on the tab line.
var tabLabels = map[mode.ID]string{
	mode.Board:  "Board",
	mode.Docs:   "Docs",
	mode.Agents: "Agents",
}

// barAction is one button on the menu bar: what the shell can do that is not
// about the row under the cursor. A button carries the key bound to its
// action — the bar is a second way to reach the same thing, never the only
// way.
type barAction struct {
	label func(Model) string
	key   func(Model) string
	run   func(*Model) tea.Cmd
	// name marks the label as the store's name: the one button that says
	// something about the session. It is drawn bold, and cut to the room the
	// bar has.
	name bool
	// surface is the surface the button opens. While that surface is up the
	// button is drawn as an active tab is.
	surface mode.ID
}

func barLabel(label string) func(Model) string {
	return func(Model) string { return label }
}

func shellKey(action string) func(Model) string {
	return func(m Model) string { return m.keys.DisplayPrimary(config.ShellContext, action) }
}

// The store button comes first: which store is on screen is the first thing
// the header must say, and the first button is the last one a narrow bar drops.
var barActions = []barAction{
	{label: Model.storeLabel, key: shellKey(config.ShellActionStorePicker), run: (*Model).openStorePicker, name: true},
	{label: barLabel("search"), key: shellKey(config.ShellActionOpenSearch), run: (*Model).openSearch, surface: mode.Search},
	{label: barLabel("reload"), key: Model.reloadKey, run: (*Model).reloadActiveSurface},
	{label: barLabel("config"), key: shellKey(config.ShellActionOpenConfig), run: (*Model).openConfig},
	{label: barLabel("help"), key: shellKey(config.ShellActionHelp), run: (*Model).openHelp},
	{label: barLabel("quit"), key: shellKey(config.ShellActionQuit), run: (*Model).quit},
}

// storeLabel is the store button's label: the name of the active store, so the
// button says which store is open and what a click on it changes.
func (m Model) storeLabel() string {
	name := strings.TrimSpace(m.services.StoreName)
	if name == "" {
		return "stores"
	}
	return textutil.TruncateString(name, storeLabelMax)
}

// reloadKey is the key that reloads the active surface: each surface binds its
// own.
func (m Model) reloadKey() string {
	if m.active == mode.Detail {
		return m.keys.DisplayPrimary(config.ShellContext, config.ShellActionReloadDetail)
	}
	return m.keys.DisplayPrimary(config.BoardContext, config.BoardActionReload)
}

// barCell is a button's place on the bar: its text, and the columns it covers,
// the space on each side of it included.
type barCell struct {
	action barAction
	label  string
	key    string
	x0, x1 int
}

// headerTabsStart is the column the first tab starts at.
func headerTabsStart() int {
	return headerSpinnerCols
}

// headerTabsEnd is the column after the last tab.
func headerTabsEnd() int {
	end := headerTabsStart()
	for idx, id := range mode.BrowseModes {
		if idx > 0 {
			end += headerTabGap
		}
		end += lipgloss.Width(tabLabels[id]) + 2*headerTabPadding
	}
	return end
}

// barCells places the buttons from the left edge: the first button's own
// leading space is the line's gutter. A bar that does not fit
// first cuts the store's name down to storeLabelFloor, then drops buttons, the
// rightmost first. The last button left gives up its floor too, so the bar
// names the store at any width that holds a cell of it.
func (m Model) barCells() []barCell {
	for count := len(barActions); count > 0; count-- {
		floor := storeLabelFloor
		if count == 1 {
			floor = 1
		}
		if cells, ok := m.placeBar(barActions[:count], floor); ok {
			return cells
		}
	}
	return nil
}

// placeBar places actions on the bar, with the name cut to the room the other
// text leaves. It reports false when the actions do not fit with the name cut
// to floor cells.
func (m Model) placeBar(actions []barAction, floor int) ([]barCell, bool) {
	cells := make([]barCell, 0, len(actions))
	used := (len(actions) - 1) * lipgloss.Width(barSeparator)
	for _, action := range actions {
		cell := barCell{action: action, label: action.label(m), key: action.key(m)}
		cells = append(cells, cell)
		used += lipgloss.Width(cell.text())
	}

	x := 0
	for idx := range cells {
		cell := &cells[idx]
		if cell.action.name {
			full := lipgloss.Width(cell.label)
			room := full + m.width - used
			if room < min(floor, full) {
				return nil, false
			}
			cell.label = textutil.TruncateString(cell.label, min(room, full))
			used += lipgloss.Width(cell.label) - full
		}
		cell.x0 = x
		cell.x1 = x + lipgloss.Width(cell.text())
		x = cell.x1 + lipgloss.Width(barSeparator)
	}
	return cells, used <= m.width
}

// runs is a button's two runs as they are drawn: the label, and the key after
// it where the action has one. A space stands on each side of the button, so
// the pointer lights, and a click takes, a cell wider than the words.
func (c barCell) runs() (label, key string) {
	if c.key == "" {
		return " " + c.label + " ", ""
	}
	return " " + c.label + " ", c.key + " "
}

func (c barCell) text() string {
	label, key := c.runs()
	return label + key
}

func (c barCell) covers(x int) bool {
	return x >= c.x0 && x < c.x1
}

// headerSpinnerCell returns a fixed 2-cell string: the current spinner glyph
// followed by a space when any surface is loading, or two literal spaces when
// idle. Using a fixed-width cell keeps the tabs where tabAt looks for them.
func (m Model) headerSpinnerCell() string {
	style := lipgloss.NewStyle().Foreground(styles.TextMutedColor)
	if m.workInFlight() {
		return style.Render(loading.Glyph(m.spinnerFrame) + " ")
	}
	return style.Render("  ")
}

// renderHeader draws the lines above the workspace: the menu bar, the rule
// under it, and the view tabs. Detail is not a tab and lights none, so the tab
// line is not drawn there and the body has its row.
func (m Model) renderHeader() string {
	header := m.renderMenuBar() + "\n" + m.renderRule()
	if m.active == mode.Detail {
		return header
	}
	return header + "\n" + m.renderTabs()
}

// renderMenuBar draws the buttons from the left and the version flush right.
// The version is the first to go when the two do not fit. The button under the
// pointer takes the hover background over its whole cell, a step below the
// selected row's, and a bold label. A button whose surface is up is drawn as
// an active tab is, and the pointer does not change it.
//
// In Detail the tab line is not drawn, so the spinner stands in the bar's
// first cell, the gutter in front of the store button's label: the column it
// has on the tab line.
func (m Model) renderMenuBar() string {
	label := lipgloss.NewStyle().Foreground(styles.ShellActionColor)
	muted := lipgloss.NewStyle().Foreground(styles.ShellFooterHelpColor)

	cells := m.barCells()
	bar := ""
	for idx, cell := range cells {
		if idx > 0 {
			bar += muted.Render(barSeparator)
		}
		// The store's name is the one bright word of the bar: the header names
		// the store nowhere else.
		labelStyle, keyStyle := label, muted
		surfaceUp := cell.action.surface != "" && cell.action.surface == m.active
		switch {
		case cell.action.name:
			labelStyle = label.Foreground(styles.TextPrimaryColor).Bold(true)
		case surfaceUp:
			labelStyle = label.Foreground(styles.ShellTabActiveTextColor).Background(styles.ShellTabActiveBgColor).Bold(true)
			keyStyle = muted.Background(styles.ShellTabActiveBgColor)
		}
		if !surfaceUp && m.barPointer != nil && cell.covers(*m.barPointer) {
			labelStyle = labelStyle.Background(styles.ShellHoverBgColor).Bold(true)
			keyStyle = muted.Background(styles.ShellHoverBgColor)
		}
		text, key := cell.runs()
		if idx == 0 && m.active == mode.Detail && m.workInFlight() {
			spinner := lipgloss.NewStyle().Foreground(styles.TextMutedColor).Background(labelStyle.GetBackground())
			bar += spinner.Render(loading.Glyph(m.spinnerFrame))
			text = strings.TrimPrefix(text, " ")
		}
		bar += labelStyle.Render(text)
		if key != "" {
			bar += keyStyle.Render(key)
		}
	}

	free := m.width - lipgloss.Width(bar) - lipgloss.Width(version.Version)
	if len(cells) == len(barActions) && free >= headerBarGap {
		bar += strings.Repeat(" ", free) + muted.Render(version.Version)
	}
	return bar
}

// renderRule is the line between the menu bar and the view tabs.
func (m Model) renderRule() string {
	return styles.InsetRule(m.width)
}

// renderTabs draws the view tabs. The menu bar names the store, the active tab
// the surface and the highlighted row the selection, so the line says nothing
// more. A screen narrower than the tabs cuts the line with an ellipsis.
func (m Model) renderTabs() string {
	tab := func(id mode.ID) string {
		base := lipgloss.NewStyle().Padding(0, headerTabPadding)
		switch {
		case m.active == id:
			base = base.Foreground(styles.ShellTabActiveTextColor).Background(styles.ShellTabActiveBgColor).Bold(true)
		case m.hoverTab == id:
			base = base.Foreground(styles.ShellTabHoverColor).Background(styles.ShellHoverBgColor)
		default:
			base = base.Foreground(styles.ShellTabInactiveColor)
		}
		return base.Render(tabLabels[id])
	}

	parts := []string{m.headerSpinnerCell()}
	for idx, id := range mode.BrowseModes {
		if idx > 0 {
			parts = append(parts, strings.Repeat(" ", headerTabGap))
		}
		parts = append(parts, tab(id))
	}
	line := lipgloss.JoinHorizontal(lipgloss.Top, parts...)
	if m.agentTabButtonFits() {
		button := m.agentTabButton()
		gap := m.width - lipgloss.Width(line) - lipgloss.Width(button) - 1
		line += strings.Repeat(" ", gap) + button
	}
	return textutil.TruncateString(line, m.width)
}

// agentTabButton is the agent button at the right end of the tab line: it
// opens the agent window, as launch_agent does.
func (m Model) agentTabButton() string {
	label := lipgloss.NewStyle().Foreground(styles.ShellActionColor)
	key := lipgloss.NewStyle().Foreground(styles.ShellFooterHelpColor)
	if m.agentButtonHover {
		label = label.Background(styles.ShellHoverBgColor).Bold(true)
		key = key.Background(styles.ShellHoverBgColor)
	}
	return label.Render(" agent ") + key.Render(m.keys.DisplayPrimary(config.ShellContext, config.ShellActionLaunchAgent)+" ")
}

// agentTabButtonFits reports whether the tab line has room for the agent
// button right of the tabs: it is drawn, and takes a click, only then.
func (m Model) agentTabButtonFits() bool {
	return m.width-headerTabsEnd() > lipgloss.Width(m.agentTabButton())+2
}

// agentTabButtonAt reports whether the cell x of the tab line is on the
// agent button.
func (m Model) agentTabButtonAt(x int) bool {
	if !m.agentTabButtonFits() {
		return false
	}
	width := lipgloss.Width(m.agentTabButton())
	right := m.width - 1
	return x >= right-width && x < right
}

// renderBody renders the active surface. Like every other renderer here it is
// pure: sizing runs from the WindowSizeMsg handler, not from View().
func (m Model) renderBody() string {
	skeletonPhase := loading.SkeletonPhase(m.spinnerFrame)

	if m.active == mode.Detail {
		return m.detail.View(m.detailViewportWidth(), m.detailViewportHeight(), false, skeletonPhase)
	}
	if tab := m.browseController(m.active); tab != nil {
		return tab.View(skeletonPhase)
	}
	// Board is the shell's home tab, so an unknown active mode renders it
	// rather than an empty frame.
	return m.board.View(skeletonPhase)
}

func (m Model) detailViewportHeight() int {
	return m.workspaceRows(detailHeaderRows)
}

func (m Model) detailViewportWidth() int {
	return max(1, m.width)
}

// workspaceSize is the size of the surface on screen, measured from the
// rendered chrome.
func (m Model) workspaceSize() (int, int) {
	return max(1, m.width), m.workspaceHeight(m.renderHeader(), m.renderFooter())
}

// workspaceRows is the rows a surface has under a header of headerRows lines.
func (m Model) workspaceRows(headerRows int) int {
	return max(1, m.height-headerRows-lipgloss.Height(m.renderFooter()))
}

// workspaceHeight is the rows the screen has left between a rendered header
// and footer.
func (m Model) workspaceHeight(header, footer string) int {
	return max(1, m.height-lipgloss.Height(header)-lipgloss.Height(footer))
}

func (m Model) applyWorkspaceSizeToBrowseModes() {
	workspaceHeight := m.workspaceRows(browseHeaderRows)
	for _, entry := range m.browseTabs() {
		entry.Tab.SetSize(max(1, m.width), workspaceHeight)
	}
}

// renderFooter draws the key legend, one cell in. It is one line whatever the
// width: the workspace height is computed from it, so a hint that does not fit
// is dropped rather than wrapped.
func (m Model) renderFooter() string {
	if !m.services.Config.UI.ShowModeSwitcherHelp {
		return ""
	}

	state := footerState{
		paneScrolls: m.paneScrolls(),
		searchQuery: m.active == mode.Search && m.search.HasQuery(),
	}
	if row, ok := m.agents.SelectedRow(); ok && m.active == mode.Agents {
		state.agentRow = &row
	}
	if m.active == mode.Detail {
		state.detailFocus = m.detail.FocusedPane()
		state.detailRelations = m.detail.HasRelations()
	}
	hints := footerHints(m.active, m.keys, state)
	// Detail is where the launch keys work, so it is where their being off is
	// said, before the operator presses one. It leads the legend so that it is
	// the last hint a narrow terminal drops.
	if m.active == mode.Detail && m.projectRootMissing {
		hints = append([]styles.KeyHint{{Desc: "launchers off: project path missing"}}, hints...)
	}
	// The legend starts under the label of the first button, as it does on a
	// full screen, so it stays in place when one opens.
	return textutil.TruncateString(" "+styles.KeyLegend(hints, max(1, styles.ScreenTextWidth(m.width))), m.width)
}

// workInFlight reports whether a browse surface or the detail is loading, on
// screen or not, the Agents tab waits for the first answer of the agent host,
// an agent start or resume is in flight, or the store picker is loading while
// it is up: it is what draws the header spinner and arms its tick, which also
// pulses the skeleton rows.
//
// With no store open the browse surfaces and the detail load nothing: the
// board starts in its loading state and keeps it until a store is bound, and
// counting it re-armed the tick ten times a second for the life of a process
// that never left the picker.
func (m Model) workInFlight() bool {
	if m.storeOpen {
		for _, entry := range m.browseTabs() {
			if entry.Tab.IsLoading() {
				return true
			}
		}
		if m.detail.IsLoading() || m.agents.WaitsForHost() {
			return true
		}
	}
	if m.agentStarts > 0 || len(m.agentResumes) > 0 {
		return true
	}
	// The picker draws its own spinner, and this is what arms the tick that
	// advances it. Reported only while the picker is on screen: a listing still
	// in flight after the operator switched to a browse tab would otherwise spin
	// that tab's header for a surface nobody is looking at.
	return m.active == mode.StorePicker && m.storePicker != nil && m.storePicker.IsLoading()
}

// storePickerHints is the picker's own legend. The shell footer is not
// rendered while the picker is up, so this line is the only place its keys are
// named on screen. With no store open, Escape quits rather than going back, so
// the quit key is not named a second time.
func storePickerHints(keys config.ResolvedKeyBindings, storeOpen bool) []styles.KeyHint {
	primary := keys.DisplayPrimary
	hints := []styles.KeyHint{
		{Key: styles.LegendPair(primary(config.BoardContext, config.BoardActionMoveUp), primary(config.BoardContext, config.BoardActionMoveDown)), Desc: "move"},
		{Key: primary(config.BoardContext, config.BoardActionOpenDetail), Desc: "open"},
		{Key: primary(config.BoardContext, config.BoardActionReload), Desc: "reload"},
	}
	if !storeOpen {
		return append(hints, styles.KeyHint{Key: primary(config.ShellContext, config.ShellActionEscape), Desc: "quit"})
	}
	return append(hints,
		styles.KeyHint{Key: primary(config.ShellContext, config.ShellActionEscape), Desc: "back"},
		styles.KeyHint{Key: primary(config.ShellContext, config.ShellActionQuit), Desc: "quit"},
	)
}

// configScreenHints is the configuration screen's own legend, for the reason
// the picker has one. Left, Right and Enter are built in there, so the legend
// names the keys themselves rather than a binding.
func configScreenHints(keys config.ResolvedKeyBindings) []styles.KeyHint {
	primary := keys.DisplayPrimary
	return []styles.KeyHint{
		{Key: styles.LegendPair(primary(config.BoardContext, config.BoardActionMoveUp), primary(config.BoardContext, config.BoardActionMoveDown)), Desc: "move"},
		{Key: styles.LegendPair("left", "right"), Desc: "change"},
		{Key: primary(config.ShellContext, config.ShellActionEscape), Desc: "back"},
		{Key: primary(config.ShellContext, config.ShellActionQuit), Desc: "quit"},
	}
}

// paneScrolls reports whether the active tab draws the pane beside its list,
// the Docs Preview or the Agent pane, which the page keys then scroll.
func (m Model) paneScrolls() bool {
	switch m.active {
	case mode.Docs:
		return m.docs.Previewing()
	case mode.Agents:
		return m.agents.PaneShown()
	}
	return false
}

// footerState is what the legend of the active surface depends on beyond its
// keys.
type footerState struct {
	// agentRow is the row selected on the Agents tab, nil without one: the keys
	// that act on a row are named only with one, and the issue key only with a
	// linked issue.
	agentRow *uiagents.Row
	// paneScrolls says the Docs or Agents tab draws the pane beside its list,
	// which the page keys then scroll.
	paneScrolls bool
	// searchQuery says the store search holds a query, which Escape clears.
	searchQuery bool
	// detailFocus is the pane of Detail the keys act on; its legend follows it.
	detailFocus uidetail.FocusPane
	// detailRelations says the Dependencies pane of Detail holds a relation:
	// without one its move keys and Enter do nothing, and the legend leaves
	// them out.
	detailRelations bool
}

// detailHints is the legend of Detail: what the keys do in the focused pane.
// The edit and agent keys stand on their buttons on the ID line, which stays
// on screen, so the legend leaves them out.
func detailHints(focus uidetail.FocusPane, relations bool, primary func(context, action string) string, pair func(context, first, second string) string, help, quit styles.KeyHint) []styles.KeyHint {
	moves := pair(config.DetailContext, config.DetailActionScrollUp, config.DetailActionScrollDown)
	hints := []styles.KeyHint{{Key: styles.LegendPair("left", "right"), Desc: "panes"}}
	switch focus {
	case uidetail.FocusPaneDependencies:
		if relations {
			hints = append(hints, styles.KeyHint{Key: moves, Desc: "issues"}, styles.KeyHint{Key: "enter", Desc: "open"})
		}
	case uidetail.FocusPaneComments:
		hints = append(hints,
			styles.KeyHint{Key: moves, Desc: "comments"},
			styles.KeyHint{Key: "enter", Desc: "edit"},
			styles.KeyHint{Key: primary(config.DetailContext, config.DetailActionDeleteComment), Desc: "delete"},
		)
	default:
		hints = append(hints,
			styles.KeyHint{Key: moves, Desc: "scroll"},
			styles.KeyHint{Key: pair(config.DetailContext, config.DetailActionPageUp, config.DetailActionPageDown), Desc: "page"},
		)
	}
	return append(hints,
		styles.KeyHint{Key: primary(config.ShellContext, config.ShellActionEscape), Desc: "back"},
		styles.KeyHint{Key: primary(config.ShellContext, config.ShellActionCommentIssue), Desc: "comment"},
		help, quit,
	)
}

// footerHints is the legend of the active surface, the keys an operator needs
// first leading: KeyLegend drops from the end. The tab keys come last: the tab
// strip names the tabs.
func footerHints(active mode.ID, keys config.ResolvedKeyBindings, state footerState) []styles.KeyHint {
	primary := func(context, action string) string {
		return styles.LegendKey(keys.DisplayPrimary(context, action))
	}
	pair := func(context, first, second string) string {
		return styles.LegendPair(keys.DisplayPrimary(context, first), keys.DisplayPrimary(context, second))
	}
	help := styles.KeyHint{Key: primary(config.ShellContext, config.ShellActionHelp), Desc: "help"}
	quit := styles.KeyHint{Key: primary(config.ShellContext, config.ShellActionQuit), Desc: "quit"}
	// Creating an issue has no button: the legend is where its key is named.
	create := styles.KeyHint{Key: primary(config.ShellContext, config.ShellActionCreateIssue), Desc: "new"}
	// No key enters the filter, so the legend names the typing itself.
	filter := styles.KeyHint{Key: "type", Desc: "filter"}
	clear := styles.KeyHint{Key: primary(config.ShellContext, config.ShellActionEscape), Desc: "clear"}
	// The page keys scroll the pane beside a list, on the Docs and Agents tabs alike.
	paneScroll := styles.KeyHint{Key: pair(config.BoardContext, config.BoardActionPageUp, config.BoardActionPageDown), Desc: "scroll"}
	tabs := styles.KeyHint{Key: pair(config.ShellContext, config.ShellActionModeCycleNext, config.ShellActionModeCyclePrev), Desc: "tabs"}

	switch active {
	case mode.Docs:
		hints := []styles.KeyHint{
			{Key: pair(config.BoardContext, config.BoardActionMoveUp, config.BoardActionMoveDown), Desc: "docs"},
			{Key: primary(config.BoardContext, config.BoardActionOpenDetail), Desc: "detail"},
		}
		// Without the preview the page keys page the list, as the move keys say.
		if state.paneScrolls {
			hints = append(hints, paneScroll)
		}
		return append(hints, filter, clear, create, help, quit, tabs)
	case mode.Agents:
		hints := []styles.KeyHint{{Key: pair(config.BoardContext, config.BoardActionMoveUp, config.BoardActionMoveDown), Desc: "agents"}}
		if state.agentRow != nil {
			// A gone agent is resumed, not focused, and unlinked, not closed.
			openDesc, closeDesc := "focus", "close"
			if state.agentRow.Agent.Status == agent.Gone {
				openDesc, closeDesc = "resume", "unlink"
			}
			hints = append(hints,
				styles.KeyHint{Key: primary(config.BoardContext, config.BoardActionOpenDetail), Desc: openDesc},
				styles.KeyHint{Key: primary(config.BoardContext, config.BoardActionCloseAgent), Desc: closeDesc},
			)
			if state.agentRow.Issue != nil {
				hints = append(hints, styles.KeyHint{Key: primary(config.BoardContext, config.BoardActionOpenIssue), Desc: "issue"})
			}
			// Only the count on the pane's bottom border would otherwise say it scrolls.
			if state.paneScrolls {
				hints = append(hints, paneScroll)
			}
		}
		return append(hints, filter, clear, help, quit, tabs)
	case mode.Search:
		// Escape clears a query, and leaves the search without one.
		escape := styles.KeyHint{Key: primary(config.ShellContext, config.ShellActionEscape), Desc: "back"}
		if state.searchQuery {
			escape = clear
		}
		return []styles.KeyHint{
			{Key: pair(config.BoardContext, config.BoardActionMoveUp, config.BoardActionMoveDown), Desc: "results"},
			{Key: primary(config.BoardContext, config.BoardActionOpenDetail), Desc: "detail"},
			{Key: "type", Desc: "search"},
			// The column title names the scope.
			{Key: "ctrl+t", Desc: "scope"},
			escape,
			create,
			help, quit, tabs,
		}
	case mode.Detail:
		return detailHints(state.detailFocus, state.detailRelations, primary, pair, help, quit)
	default:
		return []styles.KeyHint{
			{Key: pair(config.BoardContext, config.BoardActionMoveLeft, config.BoardActionMoveRight), Desc: "columns"},
			{Key: pair(config.BoardContext, config.BoardActionMoveUp, config.BoardActionMoveDown), Desc: "issues"},
			{Key: primary(config.BoardContext, config.BoardActionOpenDetail), Desc: "detail"},
			filter, clear,
			create,
			help, quit,
		}
	}
}

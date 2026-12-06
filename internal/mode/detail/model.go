package detail

import (
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/ui/detail"
	"github.com/hk9890/task-manager-ui/internal/ui/scroll"
	"github.com/hk9890/task-manager-ui/internal/ui/shared/textutil"
)

// Model is the shell-owned standalone detail presentation state.
type Model struct {
	// selectionID, targetID, loading and errText are the load protocol. They
	// are written together, in order, and only by BeginLoad and FinishLoad —
	// unexported so an incomplete fifth copy of that sequence fails to compile
	// rather than compiling and misbehaving. Read them through SelectionID(),
	// TargetID(), IsLoading() and Error().
	selectionID string
	targetID    string
	loading     bool
	errText     string

	Detail        domain.IssueDetail
	previewDetail domain.IssueDetail
	Keys          config.ResolvedKeyBindings
	FocusPane     detail.FocusPane
	// commentIndex is the selected comment, counted in detail.OrderedComments.
	// revealComment asks the next ClampScroll to scroll to it: the shell sets
	// the cursor before the reload that moves the comment arrives, and a
	// reload moves the cursor with the comment it is on.
	commentIndex  int
	revealComment bool

	browserGroupParentID string
	BrowserItems         []domain.IssueReference
	BrowserSelectedIndex int

	ContentScrollOffset      int
	DependenciesScrollOffset int

	// drillDepsFocusCalls counts remaining ApplyLoadedDetail calls that belong to a
	// drill-from-Dependencies sequence. Set to 2 (placeholder + real data) by
	// SetDrillFromDepsFocus when the user presses Enter on the Dependencies pane.
	// clearBrowserPanel does not flip focus while this counter is > 0.
	// The focus decision (Dependencies if rail non-empty, Content if empty) is applied
	// when the counter reaches 0 (the real data load). Reset to 0 by ClearDrillFocus.
	drillDepsFocusCalls int

	pointer *mode.Pointer
	clicks  mode.ClickTracker

	// liveAgents is the live agents of the store's revier project, by
	// session. The shell sets it from each poll; Reset keeps it, because it
	// belongs to the project and not to the issue on screen.
	// liveAgentsPolledAt is when that poll began (agent.Link).
	liveAgents         map[string]agent.Agent
	liveAgentsPolledAt time.Time
}

// OpenRelatedIssueMsg asks the shell to navigate detail mode to another issue.
// Ref.ID is the target; the rest of Ref is the already-known row data (title,
// type, status, priority) so the shell can paint an optimistic header
// immediately while the full detail loads.
type OpenRelatedIssueMsg struct {
	Ref domain.IssueReference
}

func openRelatedIssueCmd(ref domain.IssueReference) tea.Cmd {
	return func() tea.Msg {
		return OpenRelatedIssueMsg{Ref: ref}
	}
}

// BeginLoadOptions tunes one BeginLoad call.
type BeginLoadOptions struct {
	// Ref seeds an optimistic placeholder detail so the header and core
	// metadata render immediately instead of waiting for the repository. Nil
	// leaves whatever is on screen in place, which is what a refresh of the
	// issue already shown wants.
	Ref *domain.IssueReference

	// Drill marks a drill-in from the Dependencies rail. It keeps focus on that
	// rail across the placeholder and the real load, and always seeds the
	// placeholder, because the target is a different issue by definition.
	Drill bool
}

// BeginLoad starts a load of issueID and returns whether anything changed.
//
// It owns the whole protocol: the selection and target writes, the loading
// flag, the error clear, the browser-row sync, the drill-focus decision and the
// placeholder policy. The shell used to perform these five writes in the right
// order at four call sites, and the copies had already drifted.
//
// The Drill branch does not call SelectBrowserIssue: the rail it would anchor
// belongs to the issue being navigated away from. The placeholder
// ApplyLoadedDetail below rebuilds the rail from the target and anchors it.
//
// workInFlight() reads the loading flag to drive the header spinner, so
// BeginLoad must be what precedes every loadDetailCmd.
func (m *Model) BeginLoad(issueID string, opts BeginLoadOptions) {
	issueID = strings.TrimSpace(issueID)
	if issueID == "" {
		return
	}

	m.selectionID = issueID

	if opts.Drill {
		m.targetID = issueID
		m.loading = true
		m.errText = ""
		m.SetDrillFromDepsFocus()
		if opts.Ref != nil {
			m.ApplyLoadedDetail(issueID, PlaceholderDetail(issueID, *opts.Ref, true))
		}
		return
	}

	m.SelectBrowserIssue(issueID)

	// Seed the placeholder only when the target issue actually changes, so a
	// refresh of the issue already on screen keeps its content and scroll
	// offsets while the spinner runs.
	if opts.Ref != nil && strings.TrimSpace(m.Detail.Summary.ID) != issueID {
		// A browse selection change supersedes any pending drill-focus sequence.
		m.ClearDrillFocus()
		m.ApplyLoadedDetail(issueID, PlaceholderDetail(issueID, *opts.Ref, true))
	}

	m.loading = true
	m.errText = ""
	m.targetID = issueID
}

// FinishLoad closes the load BeginLoad opened. err non-nil records the failure
// and clears the stale detail; nil clears any previous error.
func (m *Model) FinishLoad(err error) {
	m.loading = false
	if err != nil {
		m.Detail = domain.IssueDetail{}
		m.errText = err.Error()
		// Clear any pending drill-focus counter so a later load is not treated
		// as the real-data leg of a drill sequence.
		m.ClearDrillFocus()
		return
	}
	m.errText = ""
}

// SelectionID is the issue the shell considers selected for detail.
func (m *Model) SelectionID() string { return m.selectionID }

// TargetID is the issue the in-flight load is for.
func (m *Model) TargetID() string { return m.targetID }

// IsLoading reports whether a detail load is in flight.
func (m *Model) IsLoading() bool { return m.loading }

// Error is the last load failure, or "" when the last load succeeded.
func (m *Model) Error() string { return m.errText }

// Reset returns the model to its zero state, dropping any in-flight load.
func (m *Model) Reset() {
	*m = Model{Keys: m.Keys, liveAgents: m.liveAgents, liveAgentsPolledAt: m.liveAgentsPolledAt}
}

// SetLiveAgents replaces the live agents of the store's project, keyed
// by the session each holds, and polledAt when their poll began. A nil map
// is a list not known (agent.Linked).
func (m *Model) SetLiveAgents(agents map[string]agent.Agent, polledAt time.Time) {
	m.liveAgents, m.liveAgentsPolledAt = agents, polledAt
}

// DropAgent takes the agent a off the issue at once, after the app closed or
// unlinked it: until the reload of the issue lands, its link label would
// draw it gone. The reload replaces the labels with the store's.
func (m *Model) DropAgent(a agent.Agent) {
	if a.Session == "" {
		return
	}
	m.Detail.Summary.Labels = slices.DeleteFunc(slices.Clone(m.Detail.Summary.Labels), func(label string) bool {
		return label == agent.LinkLabelPrefix+a.Session
	})
	if _, live := m.liveAgents[a.Session]; live {
		m.liveAgents = maps.Clone(m.liveAgents)
		delete(m.liveAgents, a.Session)
	}
}

// LinkedAgents is the agents linked to the issue open in Detail, by its link
// labels and, on an In Progress issue, its comment sessions (agent.Linked),
// as on the board and the Agents tab. The first is the one that needs the
// operator most; the gone ones are last. A closed issue has no gone agent, as
// on the Agents tab: the store refuses the unlink of its label.
func (m *Model) LinkedAgents() []agent.Agent {
	return linkedAgents(m.liveAgents, m.liveAgentsPolledAt, m.Detail)
}

func linkedAgents(live map[string]agent.Agent, polledAt time.Time, d domain.IssueDetail) []agent.Agent {
	issue := agent.IssueLinks{
		Labels:    d.Summary.Labels,
		Closed:    d.Summary.Status == domain.StatusClosed,
		UpdatedAt: d.Summary.UpdatedAt,
	}
	if d.Summary.Status == domain.StatusInProgress {
		for _, comment := range d.Comments {
			issue.CommentSessions = append(issue.CommentSessions, comment.Session)
		}
	}
	return agent.Linked(live, polledAt, issue)
}

// SetDrillFromDepsFocus prepares the model for a drill-from-Dependencies navigation
// so that:
//   - the placeholder call does not flip focus away from the Dependencies rail, and
//   - the real data load sets focus to Dependencies if the rail is non-empty, or to
//     Content if the drilled issue has no dependencies.
//
// BeginLoad calls this for a drill; callers go through BeginLoad rather than here.
func (m *Model) SetDrillFromDepsFocus() {
	m.drillDepsFocusCalls = 2
}

// ClearDrillFocus cancels any pending drill-from-dependencies focus management.
// Call this when a load error prevents the real ApplyLoadedDetail from firing,
// or when a new selection supersedes the pending drill.
func (m *Model) ClearDrillFocus() {
	m.drillDepsFocusCalls = 0
}

// ApplyLoadedDetail stores loaded detail and updates browser-panel state.
// If issueID differs from the previously loaded issue (or no issue was loaded),
// both scroll offsets are zeroed before ClampScroll runs.
//
// When a drill-from-Dependencies sequence is in progress (drillDepsFocusCalls > 0),
// the final call (real data) drives the focus decision: Dependencies if the rail is
// non-empty, Content if empty. Intermediate calls (the optimistic placeholder) do not
// flip focus.
func (m *Model) ApplyLoadedDetail(issueID string, d domain.IssueDetail) {
	previousID := strings.TrimSpace(m.Detail.Summary.ID)
	sameIssue := previousID != "" && previousID == strings.TrimSpace(issueID)
	selected, _ := m.SelectedComment()
	if !sameIssue {
		m.ContentScrollOffset = 0
		m.DependenciesScrollOffset = 0
		m.commentIndex = 0
	}
	m.Detail = d
	// A reload keeps the cursor on the comment it was on: a comment another
	// process wrote meanwhile moves that comment to another index. After
	// SelectComment the index is the shell's and stays.
	if sameIssue && selected.ID != "" && !m.revealComment {
		index := slices.IndexFunc(detail.OrderedComments(d.Comments), func(c domain.IssueComment) bool { return c.ID == selected.ID })
		if index >= 0 && index != m.commentIndex {
			m.commentIndex = index
			m.revealComment = true
		}
	}
	m.commentIndex = textutil.Clamp(m.commentIndex, 0, max(0, len(d.Comments)-1))
	if len(d.Comments) == 0 && m.FocusPane == detail.FocusPaneComments {
		m.FocusPane = detail.FocusPaneContent
	}
	m.previewDetail = domain.IssueDetail{}
	m.syncBrowserPanel(issueID)
	if m.drillDepsFocusCalls > 0 {
		m.drillDepsFocusCalls--
		if m.drillDepsFocusCalls == 0 {
			// Real data arrived: set focus from actual rail content.
			if len(m.BrowserItems) > 0 {
				m.FocusPane = detail.FocusPaneDependencies
			} else {
				m.FocusPane = detail.FocusPaneContent
			}
		}
	}
}

// SelectedComment is the comment the cursor is on.
func (m *Model) SelectedComment() (domain.IssueComment, bool) {
	comments := detail.OrderedComments(m.Detail.Comments)
	if m.commentIndex < 0 || m.commentIndex >= len(comments) {
		return domain.IssueComment{}, false
	}
	return comments[m.commentIndex], true
}

// SelectComment puts the comment cursor on index. The next ClampScroll scrolls
// to that comment when the comments have the focus.
func (m *Model) SelectComment(index int) {
	m.commentIndex = index
	m.revealComment = true
}

// ApplyPreviewDetail stores loaded preview detail without mutating browser-panel state.
func (m *Model) ApplyPreviewDetail(d domain.IssueDetail) {
	m.previewDetail = d
}

// SelectBrowserIssue updates the highlighted browser item for a target issue.
func (m *Model) SelectBrowserIssue(issueID string) {
	m.selectBrowserIssue(issueID)
}

// AnchorSelection records issueID as the shell's selected issue and re-anchors
// the dependency rail on it, without starting a load.
//
// BeginLoad does both as part of the load protocol. The shell calls this on the
// two paths where it skips the load — the target is already loading, or is
// already loaded and not due for a refresh — because the rail would otherwise
// stay on whatever row the operator last moved the cursor to, and
// isPreviewingTarget() decides preview-vs-full rendering by comparing targetID
// against this selection id.
func (m *Model) AnchorSelection(issueID string) {
	issueID = strings.TrimSpace(issueID)
	if issueID == "" {
		return
	}
	m.selectionID = issueID
	m.selectBrowserIssue(issueID)
}

// View renders the detail surface for pane and dedicated detail mode.
func (m *Model) View(maxWidth, viewportHeight int, compact bool, skeletonPhase int) string {
	state := m.viewState(maxWidth, viewportHeight, skeletonPhase)

	if compact || viewportHeight <= 0 {
		return detail.Render(detail.State{
			SelectionID:   state.SelectionID,
			TargetID:      state.TargetID,
			Detail:        state.Detail,
			ButtonKeys:    state.ButtonKeys,
			Loading:       state.Loading,
			Skeleton:      state.Skeleton,
			SkeletonPhase: skeletonPhase,
			Error:         state.Error,
			Width:         maxWidth,
			Compact:       compact,
		})
	}

	state.Hover = m.hover(state)
	return detail.Render(state)
}

// skeletonContent reports whether the panes draw skeleton rows. True in two
// cases:
//  1. preview path: target differs from selection and preview detail has not yet loaded.
//  2. direct-nav path: a load is in flight and only the placeholder summary is
//     present — no description, comments, or relations yet. Without this branch
//     the user sees "(no description)" / "(none)" fallbacks during the in-flight
//     window, which misrepresents loading state as empty content.
func (m *Model) skeletonContent() bool {
	previewSkeleton := m.isPreviewingTarget() && strings.TrimSpace(m.previewDetail.Summary.ID) == ""
	directNavSkeleton := m.loading && !m.isPreviewingTarget() &&
		strings.TrimSpace(m.Detail.Description) == "" &&
		len(m.Detail.Comments) == 0 &&
		len(m.Detail.BlockedBy) == 0 &&
		len(m.Detail.Blocks) == 0 &&
		len(m.Detail.Related) == 0
	return previewSkeleton || directNavSkeleton
}

// viewState is the three-pane detail as the renderer sees it. View and the hit
// test build the same value, so a click lands on the row that is drawn under
// it.
func (m *Model) viewState(maxWidth, viewportHeight, skeletonPhase int) detail.State {
	d := m.RenderDetail()
	blockingLoad := m.loading && !m.isPreviewingTarget() && strings.TrimSpace(m.Detail.Summary.ID) == ""
	return detail.State{
		SelectionID: m.selectionID,
		TargetID:    m.targetID,
		Detail:      d,
		ButtonKeys: detail.ButtonKeys{
			EditIssue:     m.Keys.DisplayLabel(config.ShellContext, config.ShellActionUpdateIssue),
			AddComment:    m.Keys.DisplayLabel(config.ShellContext, config.ShellActionCommentIssue),
			EditComment:   "enter",
			DeleteComment: m.Keys.DisplayLabel(config.DetailContext, config.DetailActionDeleteComment),
			LaunchAgent:   m.Keys.DisplayLabel(config.ShellContext, config.ShellActionLaunchAgent),
		},
		Agents: linkedAgents(m.liveAgents, m.liveAgentsPolledAt, d),
		BrowserItems: func() []domain.IssueReference {
			return append([]domain.IssueReference(nil), m.BrowserItems...)
		}(),
		BrowserSelectedIssueID:   m.browserSelectedIssueID(),
		Loading:                  blockingLoad,
		Skeleton:                 m.skeletonContent(),
		SkeletonPhase:            skeletonPhase,
		Error:                    m.errText,
		Width:                    maxWidth,
		Height:                   viewportHeight,
		Compact:                  false,
		FocusPane:                m.focusPane(),
		CommentIndex:             m.commentIndex,
		ContentScrollOffset:      m.ContentScrollOffset,
		DependenciesScrollOffset: m.DependenciesScrollOffset,
	}
}

// ClampScroll keeps both pane scroll offsets inside current content bounds.
func (m *Model) ClampScroll(maxWidth, viewportHeight int) {
	if viewportHeight <= 0 {
		return
	}
	bounds := m.paneGeometry(maxWidth, viewportHeight)
	if m.revealComment && m.focusPane() == detail.FocusPaneComments {
		m.scrollToComment(maxWidth, viewportHeight)
	}
	m.revealComment = false
	m.ContentScrollOffset = textutil.Clamp(m.ContentScrollOffset, 0, bounds.Content)
	m.DependenciesScrollOffset = textutil.Clamp(m.DependenciesScrollOffset, 0, bounds.Dependencies)
}

// HandleKey processes one key for detail mode. It reports whether the key was
// consumed, and an optional Cmd for the shell: an OpenRelatedIssueMsg for a
// drill-in, or a mode.ActionRequestMsg for a shell-owned action (the issue
// editor, the comment delete question); see internal/mode/contracts.go.
func (m *Model) HandleKey(msg tea.KeyPressMsg, maxWidth, viewportHeight int) (bool, tea.Cmd) {
	if viewportHeight <= 0 {
		return false, nil
	}
	m.normalizeRelatedSelection()
	if m.Keys.IsZero() {
		resolved, err := config.ResolveKeyBindings(config.DefaultKeyBindings())
		if err == nil {
			m.Keys = resolved
		}
	}

	switch {
	case mode.PlainKey(msg, tea.KeyLeft):
		m.moveFocus(-1, maxWidth, viewportHeight)
		return true, nil
	case mode.PlainKey(msg, tea.KeyRight):
		m.moveFocus(1, maxWidth, viewportHeight)
		return true, nil
	}

	// Enter on a comment is built in, as it is in the Dependencies pane below.
	if mode.PlainKey(msg, tea.KeyEnter) && m.focusPane() == detail.FocusPaneComments {
		return true, mode.RequestActionCmd(mode.Detail, mode.ActionEditComment)
	}
	if m.Keys.Match(config.DetailContext, config.DetailActionDeleteComment, msg) {
		if m.focusPane() != detail.FocusPaneComments {
			return false, nil
		}
		return true, mode.RequestActionCmd(mode.Detail, mode.ActionDeleteComment)
	}

	if mode.PlainKey(msg, tea.KeyEnter) && m.focusPane() == detail.FocusPaneDependencies {
		// Wire Enter to open the highlighted related/child issue. This is
		// hardcoded (NOT keymap-driven).
		if ref, ok := m.selectedRelatedIssue(); ok {
			return true, openRelatedIssueCmd(ref)
		}
		return true, nil
	}

	bounds := m.paneGeometry(maxWidth, viewportHeight)
	// A page is the rows of the pane's body less one, so a page keeps one line
	// of the last one. The Content pane's body is the rows under its pinned
	// header.
	pageRows := bounds.ContentInnerHeight
	if m.focusPane() == detail.FocusPaneDependencies {
		pageRows = bounds.DependenciesInnerHeight
	}
	page := max(1, pageRows-1)

	move := 0
	action := ""
	switch {
	case m.Keys.Match(config.DetailContext, config.DetailActionScrollUp, msg):
		action = config.DetailActionScrollUp
		move = -1
	case m.Keys.Match(config.DetailContext, config.DetailActionScrollDown, msg):
		action = config.DetailActionScrollDown
		move = 1
	case m.Keys.Match(config.DetailContext, config.DetailActionPageUp, msg):
		action = config.DetailActionPageUp
		move = -page
	case m.Keys.Match(config.DetailContext, config.DetailActionPageDown, msg):
		action = config.DetailActionPageDown
		move = page
	case m.Keys.Match(config.DetailContext, config.DetailActionHome, msg):
		action = config.DetailActionHome
	case m.Keys.Match(config.DetailContext, config.DetailActionEnd, msg):
		action = config.DetailActionEnd
	default:
		return false, nil
	}

	switch m.focusPane() {
	case detail.FocusPaneComments:
		// The cursor moves a comment at a time, as the row cursor of the
		// Dependencies pane does. The page keys scroll the pane, and the
		// cursor follows the window.
		last := len(m.Detail.Comments) - 1
		switch action {
		case config.DetailActionScrollUp, config.DetailActionScrollDown:
			m.commentIndex = textutil.Clamp(m.commentIndex+move, 0, last)
		case config.DetailActionHome:
			m.commentIndex = 0
		case config.DetailActionEnd:
			m.commentIndex = last
		default:
			m.ContentScrollOffset = applyScrollAction(m.ContentScrollOffset, bounds.Content, action, move)
			m.followCommentWindow(move > 0, maxWidth, viewportHeight)
			return true, nil
		}
		m.scrollToComment(maxWidth, viewportHeight)
		return true, nil
	case detail.FocusPaneDependencies:
		switch action {
		case config.DetailActionScrollUp, config.DetailActionScrollDown:
			// Only move the cursor highlight; do NOT emit OpenRelatedIssueMsg.
			// The full detail reloads only when the user presses Enter (Q5).
			m.moveRelatedSelection(move, maxWidth, viewportHeight)
			return true, nil
		}
		m.DependenciesScrollOffset = applyScrollAction(m.DependenciesScrollOffset, bounds.Dependencies, action, move)
		step := 0
		if !m.followDependenciesWindow(action, move > 0, bounds.DependenciesInnerHeight) {
			// The window draws a group divider and no relation, on a pane
			// of one row: the page key moves the cursor one relation, so it
			// is never a dead key.
			step = textutil.Clamp(move, -1, 1)
		}
		m.moveRelatedSelection(step, maxWidth, viewportHeight)
		return true, nil
	default:
		m.ContentScrollOffset = applyScrollAction(m.ContentScrollOffset, bounds.Content, action, move)
		return true, nil
	}
}

// followCommentWindow moves the comment cursor onto a comment the Content
// pane draws after a page key or the wheel scrolled it, so Enter and the
// delete key act on a comment the operator sees. A window that ends above the
// first comment draws only the description, which belongs to the Content
// pane: the focus moves there and the scroll stays, so the next page key
// scrolls on. A window on the gap between two comments selects the nearest
// comment in the direction of the move, and the pane scrolls on to its first
// line drawn.
func (m *Model) followCommentWindow(down bool, maxWidth, viewportHeight int) {
	owner := detail.CommentLines(m.viewState(maxWidth, viewportHeight, 0))
	geometry := m.paneGeometry(maxWidth, viewportHeight)
	rows := geometry.ContentInnerHeight
	if row := rowInWindow(owner, m.ContentScrollOffset, rows, m.commentIndex, down); row >= 0 {
		m.commentIndex = row
		return
	}
	first := slices.IndexFunc(owner, func(row int) bool { return row >= 0 })
	if first < 0 || m.ContentScrollOffset+rows <= first {
		m.FocusPane = detail.FocusPaneContent
		return
	}
	line := nearestCommentLine(owner, m.ContentScrollOffset, down)
	m.commentIndex = owner[line]
	offset := scroll.EnsureVisible(m.ContentScrollOffset, line, rows)
	m.ContentScrollOffset = textutil.Clamp(offset, 0, geometry.Content)
}

// nearestCommentLine is the line of a comment nearest to a window at offset
// that draws none: the first comment line below it on a move down, the last
// above it on a move up, and the other way when there is none that way.
func nearestCommentLine(owner []int, offset int, down bool) int {
	below := -1
	for line := offset; line < len(owner) && below < 0; line++ {
		if owner[line] >= 0 {
			below = line
		}
	}
	above := -1
	for line := min(offset, len(owner)) - 1; line >= 0 && above < 0; line-- {
		if owner[line] >= 0 {
			above = line
		}
	}
	if (down && below >= 0) || above < 0 {
		return below
	}
	return above
}

// followDependenciesWindow moves the relation cursor onto a row the
// Dependencies pane draws after a page key, home or end scrolled it, so Enter
// opens a relation the operator sees. It reports false when the window draws
// no relation, and keeps the cursor.
func (m *Model) followDependenciesWindow(action string, down bool, rows int) bool {
	refs := m.browserIssues()
	if len(refs) == 0 {
		return true
	}
	m.normalizeRelatedSelection()
	switch action {
	case config.DetailActionHome:
		m.BrowserSelectedIndex = 0
		return true
	case config.DetailActionEnd:
		m.BrowserSelectedIndex = len(refs) - 1
		return true
	}
	owner := detail.DependencyLineRelations(m.BrowserItems, m.Detail)
	row := rowInWindow(owner, m.DependenciesScrollOffset, rows, m.BrowserSelectedIndex, down)
	if row < 0 {
		return false
	}
	m.BrowserSelectedIndex = row
	return true
}

// rowInWindow is the row a selection moves to when a page key scrolls the
// window to the lines [offset, offset+rows): the selected row while the window
// draws a line of it, else the first row it draws on a move down and the last
// on a move up. It is -1 when the window draws no row. owner is the row each
// line draws, -1 for a line of none.
func rowInWindow(owner []int, offset, rows, selected int, down bool) int {
	window := owner[min(offset, len(owner)):min(offset+rows, len(owner))]
	if slices.Contains(window, selected) {
		return selected
	}
	drawn := slices.DeleteFunc(slices.Clone(window), func(row int) bool { return row < 0 })
	switch {
	case len(drawn) == 0:
		return -1
	case down:
		return drawn[0]
	default:
		return drawn[len(drawn)-1]
	}
}

// FocusedPane is the pane the keys act on, which the legend follows.
func (m *Model) FocusedPane() detail.FocusPane { return m.focusPane() }

// HasRelations reports whether the Dependencies pane holds a relation, which
// its move keys and Enter act on.
func (m *Model) HasRelations() bool { return len(m.BrowserItems) > 0 }

func (m *Model) focusPane() detail.FocusPane {
	switch m.FocusPane {
	case detail.FocusPaneDependencies, detail.FocusPaneContent:
		return m.FocusPane
	case detail.FocusPaneComments:
		if len(m.Detail.Comments) > 0 {
			return m.FocusPane
		}
	}
	return detail.FocusPaneContent
}

// focusStops is the panes left and right walk, in that order. The comments are
// a stop of their own while the issue has one. The Details pane is no stop:
// its agent rows take a click. Their keyboard path is the Agents tab, where
// launch_agent opens the agent's conversation in the agent window.
func (m *Model) focusStops() []detail.FocusPane {
	stops := []detail.FocusPane{detail.FocusPaneDependencies, detail.FocusPaneContent}
	if len(m.Detail.Comments) > 0 {
		stops = append(stops, detail.FocusPaneComments)
	}
	return stops
}

// moveFocus moves the focus one stop to the left or the right and stays at
// the ends.
func (m *Model) moveFocus(direction, maxWidth, viewportHeight int) {
	stops := m.focusStops()
	next := textutil.Clamp(slices.Index(stops, m.focusPane())+direction, 0, len(stops)-1)
	m.FocusPane = stops[next]
	if m.FocusPane == detail.FocusPaneComments {
		m.scrollToComment(maxWidth, viewportHeight)
	}
}

// scrollToComment scrolls the Content pane to the selected comment. A comment
// that fits is drawn whole, and a taller one starts at its header line.
func (m *Model) scrollToComment(maxWidth, viewportHeight int) {
	first, last := detail.CommentLineRange(m.viewState(maxWidth, viewportHeight, 0), m.commentIndex)
	if first < 0 {
		return
	}
	geometry := m.paneGeometry(maxWidth, viewportHeight)
	offset := scroll.EnsureVisible(m.ContentScrollOffset, last, geometry.ContentInnerHeight)
	offset = scroll.EnsureVisible(offset, first, geometry.ContentInnerHeight)
	m.ContentScrollOffset = textutil.Clamp(offset, 0, geometry.Content)
}

func (m *Model) moveRelatedSelection(delta, maxWidth, viewportHeight int) bool {
	refs := m.browserIssues()
	if len(refs) == 0 {
		m.BrowserSelectedIndex = -1
		return false
	}
	m.normalizeRelatedSelection()
	previous := m.BrowserSelectedIndex
	next := m.BrowserSelectedIndex + delta
	if next < 0 {
		next = 0
	}
	if next >= len(refs) {
		next = len(refs) - 1
	}
	m.BrowserSelectedIndex = next

	// Keep the selected ref's rendered line inside the visible window.
	if viewportHeight > 0 {
		lineIdx := detail.DependencyRefLineIndex(m.BrowserSelectedIndex, m.BrowserItems, m.Detail)
		if lineIdx >= 0 {
			geometry := m.paneGeometry(maxWidth, viewportHeight)
			offset := scroll.EnsureVisible(m.DependenciesScrollOffset, lineIdx, geometry.DependenciesInnerHeight)
			m.DependenciesScrollOffset = textutil.Clamp(offset, 0, geometry.Dependencies)
		}
	}

	return m.BrowserSelectedIndex != previous
}

// RenderDetail returns detail used for content/details panes while keeping
// dependency-browser context anchored to the selected issue.
func (m *Model) RenderDetail() domain.IssueDetail {
	content := m.Detail
	if targetID := strings.TrimSpace(m.targetID); targetID != "" && targetID != strings.TrimSpace(m.selectionID) {
		if strings.TrimSpace(m.previewDetail.Summary.ID) == targetID {
			content = m.previewDetail
		} else {
			ref, ok := m.browserReferenceByID(targetID)
			content = PlaceholderDetail(targetID, ref, ok)
		}
	}

	content.BlockedBy = append([]domain.IssueReference(nil), m.Detail.BlockedBy...)
	content.Blocks = append([]domain.IssueReference(nil), m.Detail.Blocks...)
	content.Related = append([]domain.IssueReference(nil), m.Detail.Related...)
	content.Children = append([]domain.IssueReference(nil), m.Detail.Children...)
	content.ParentGroupBrowser = m.Detail.ParentGroupBrowser
	return content
}

func (m *Model) isPreviewingTarget() bool {
	targetID := strings.TrimSpace(m.targetID)
	if targetID == "" {
		return false
	}
	return targetID != strings.TrimSpace(m.selectionID)
}

func (m *Model) browserReferenceByID(issueID string) (domain.IssueReference, bool) {
	issueID = strings.TrimSpace(issueID)
	if issueID == "" {
		return domain.IssueReference{}, false
	}
	for _, ref := range m.BrowserItems {
		if strings.TrimSpace(ref.ID) == issueID {
			return ref, true
		}
	}
	return domain.IssueReference{}, false
}

// PlaceholderDetail returns a lightweight IssueDetail suitable for display while
// the real repository response is in-flight.  Description is empty — the caller
// must set State.Skeleton=true so the Content pane renders ▓ rows via the
// Skeleton seam (bypassing markdown rendering).
// It is exported so the app layer can call it synchronously on selection-change
// (before the repository response arrives) to reset scroll offsets immediately.
func PlaceholderDetail(issueID string, ref domain.IssueReference, ok bool) domain.IssueDetail {
	summary := domain.IssueSummary{
		ID:       strings.TrimSpace(issueID),
		Type:     ref.Type,
		Priority: ref.Priority,
		Status:   ref.Status,
	}
	if ok {
		summary.Title = ref.Title
	}

	return domain.IssueDetail{
		Summary:     summary,
		Description: "",
	}
}

func (m *Model) selectedRelatedIssue() (domain.IssueReference, bool) {
	refs := m.browserIssues()
	if len(refs) == 0 {
		return domain.IssueReference{}, false
	}
	m.normalizeRelatedSelection()
	if m.BrowserSelectedIndex < 0 || m.BrowserSelectedIndex >= len(refs) {
		return domain.IssueReference{}, false
	}
	return refs[m.BrowserSelectedIndex], true
}

func (m *Model) normalizeRelatedSelection() {
	refs := m.browserIssues()
	if len(refs) == 0 {
		m.BrowserSelectedIndex = -1
		return
	}
	if m.BrowserSelectedIndex < 0 {
		m.BrowserSelectedIndex = 0
	}
	if m.BrowserSelectedIndex >= len(refs) {
		m.BrowserSelectedIndex = len(refs) - 1
	}
}

func (m *Model) browserIssues() []domain.IssueReference {
	return m.BrowserItems
}

func (m *Model) browserSelectedIssueID() string {
	if ref, ok := m.selectedRelatedIssue(); ok {
		return ref.ID
	}
	return ""
}

func (m *Model) syncBrowserPanel(issueID string) {
	parentID := strings.TrimSpace(m.Detail.ParentGroupBrowser.Parent.ID)
	m.browserGroupParentID = parentID
	m.BrowserItems = browserItemsFromDependencies(m.Detail)
	if len(m.BrowserItems) == 0 {
		m.clearBrowserPanel()
		return
	}

	m.selectBrowserIssue(issueID)
}

func (m *Model) clearBrowserPanel() {
	m.browserGroupParentID = ""
	m.BrowserItems = nil
	m.BrowserSelectedIndex = -1
	// Do not flip focus during an in-flight drill sequence: the placeholder has no
	// dependencies yet, but the real data load will decide focus from actual rail content.
	if m.FocusPane == detail.FocusPaneDependencies && m.drillDepsFocusCalls <= 0 {
		m.FocusPane = detail.FocusPaneContent
	}
}

func (m *Model) selectBrowserIssue(issueID string) {
	if len(m.BrowserItems) == 0 {
		m.BrowserSelectedIndex = -1
		return
	}
	for i, ref := range m.BrowserItems {
		if ref.ID == issueID {
			m.BrowserSelectedIndex = i
			return
		}
	}
	m.normalizeRelatedSelection()
}

func browserItemsFromDependencies(d domain.IssueDetail) []domain.IssueReference {
	// Group order: Blocked by, Blocks, Related, Children, Parent.
	groups := [][]domain.IssueReference{
		d.BlockedBy,
		d.Blocks,
		d.Related,
		d.Children,
	}
	// The Parent group surfaces only the parent itself (the last navigable
	// row drills up to the parent). Siblings are intentionally not listed.
	if strings.TrimSpace(d.ParentGroupBrowser.Parent.ID) != "" {
		groups = append(groups, []domain.IssueReference{d.ParentGroupBrowser.Parent})
	}

	// The currently-viewed issue is shown in the Content pane; it must never
	// appear in the browser panel itself.
	selfID := strings.TrimSpace(d.Summary.ID)

	seen := make(map[string]struct{}, len(d.BlockedBy)+len(d.Blocks)+len(d.Related)+len(d.Children)+1)
	out := make([]domain.IssueReference, 0, len(seen))
	for _, refs := range groups {
		ordered := append([]domain.IssueReference(nil), refs...)
		sort.SliceStable(ordered, func(i, j int) bool {
			return ordered[i].ID < ordered[j].ID
		})

		for _, ref := range ordered {
			refID := strings.TrimSpace(ref.ID)
			if refID == "" {
				continue
			}
			if refID == selfID {
				continue
			}
			if _, exists := seen[refID]; exists {
				continue
			}
			out = append(out, ref)
			seen[refID] = struct{}{}
		}
	}

	return out
}

// paneGeometry returns the renderer's scroll bounds and pane inner heights for
// the current detail at the given viewport. Every scroll calculation goes
// through here so the responsive split is computed once, by the package that
// draws the panes.
func (m *Model) paneGeometry(maxWidth, viewportHeight int) detail.ScrollOffsets {
	return detail.MaxScrollOffsets(detail.State{
		Detail:       m.Detail,
		BrowserItems: append([]domain.IssueReference(nil), m.BrowserItems...),
		Width:        maxWidth,
		Height:       viewportHeight,
	})
}

func applyScrollAction(current, maxOffset int, action string, move int) int {
	switch action {
	case config.DetailActionHome:
		return 0
	case config.DetailActionEnd:
		return maxOffset
	default:
		next := current + move
		if next < 0 {
			next = 0
		}
		if next > maxOffset {
			next = maxOffset
		}
		return next
	}
}

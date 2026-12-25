package app

// The geometry of the three header lines: what the menu bar and the tab line
// keep as the terminal narrows, and that no line reaches past it. What a click
// on the header does is in mouse_test.go.
//
// Direct assertions rather than goldens: the property holds at every width, and
// a snapshot shows three of them.

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/mode/detail"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/loading"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
	"github.com/hk9890/task-manager-ui/internal/version"
)

// newHeaderShell is a shell with one ready issue, a store name and no size yet:
// each test sets the width it measures.
func newHeaderShell(t *testing.T, cfg config.Model) Model {
	t.Helper()

	gw := fakes.NewTracked()
	seedReady(gw, "tm-1", "A ready issue with a reasonably long title", "task", 1)
	services, err := core.NewServices(gw, cfg, t.TempDir())
	if err != nil {
		t.Fatalf("NewServices returned error: %v", err)
	}
	services.StoreName = "task-manager-ui"
	m := mustNewModel(t, services)
	return applyMessages(t, m, runBatch(m.Init()))
}

// headerLines renders the header at width and returns its lines, without
// colour.
func headerLines(m Model, width int) []string {
	m.width = width
	return strings.Split(testui.AnsiEscapePattern.ReplaceAllString(m.renderHeader(), ""), "\n")
}

// drawnButtons is the labels of the buttons the menu bar draws, left to right,
// read back from the rendered line and not from barCells.
func drawnButtons(t *testing.T, m Model, bar string) []string {
	t.Helper()

	var labels []string
	last := -1
	for _, action := range barActions {
		text := action.label(m) + " " + action.key(m)
		if action.name {
			// The name is cut to the room the bar has; its key is not.
			text = " " + action.key(m)
		}
		if !strings.Contains(bar, text) {
			continue
		}
		x, _ := testui.FindCell(t, bar, text)
		if x <= last {
			t.Fatalf("button %q is drawn at column %d, left of the one before it:\n%s", text, x, bar)
		}
		last = x
		labels = append(labels, action.label(m))
	}
	return labels
}

// TestHeaderIsThreeLinesNoWiderThanTheTerminal renders the header across the
// widths a terminal is resized through. The workspace height is what is left
// under it, so a fourth line or a wrapped one pushes the footer off the screen.
func TestHeaderIsThreeLinesNoWiderThanTheTerminal(t *testing.T) {
	t.Parallel()

	m := newHeaderShell(t, config.Default())

	for _, active := range []mode.ID{mode.Board, mode.Docs, mode.Search} {
		m.active = active
		for width := 0; width <= 220; width++ {
			lines := headerLines(m, width)
			if len(lines) != 3 {
				t.Fatalf("%s at width %d: the header is %d lines:\n%s", active, width, len(lines), strings.Join(lines, "\n"))
			}
			// The rule starts under the first button's label, one cell in.
			if got := lipgloss.Width(lines[1]); got != width || strings.Trim(strings.TrimPrefix(lines[1], " "), "─") != "" {
				t.Fatalf("%s at width %d: the rule is %q", active, width, lines[1])
			}
			if got := lipgloss.Width(lines[headerMenuRow]); got > width {
				t.Fatalf("%s at width %d: the menu bar is %d cells wide:\n%s", active, width, got, lines[headerMenuRow])
			}

			// A screen narrower than the tab strip cuts the line at its
			// edge. From the strip's width up every tab is whole.
			tabs := lines[headerTabsRow]
			if got := lipgloss.Width(tabs); got > width {
				t.Fatalf("%s at width %d: the tab line is %d cells wide:\n%s", active, width, got, tabs)
			}
			if width < headerTabsEnd() {
				continue
			}
			for _, label := range []string{" Board ", " Docs "} {
				if !strings.Contains(tabs, label) {
					t.Fatalf("%s at width %d: the tab line lost the tab %q:\n%s", active, width, label, tabs)
				}
			}
		}
	}
}

// TestMenuBarDropsTheVersionThenTheRightmostButton narrows the terminal one
// column at a time. The version goes first, then quit, help, config, reload,
// search, each after the store's name is cut to its floor: the name is the last
// button standing.
func TestMenuBarDropsTheVersionThenTheRightmostButton(t *testing.T) {
	t.Parallel()

	m := newHeaderShell(t, config.Default())
	all := []string{"task-manager-ui", "search", "reload", "config", "help", "quit"}

	previous, hadVersion := 0, false
	for width := 0; width <= 220; width++ {
		bar := headerLines(m, width)[headerMenuRow]
		drawn := drawnButtons(t, m, bar)

		if want := all[:len(drawn)]; strings.Join(drawn, ",") != strings.Join(want, ",") {
			t.Fatalf("at width %d the bar draws %v, want the leftmost %d of %v:\n%s", width, drawn, len(drawn), all, bar)
		}
		if len(drawn) < previous || len(drawn) > previous+1 {
			t.Fatalf("at width %d the bar went from %d buttons to %d", width, previous, len(drawn))
		}

		// What barCells says is what is drawn, and a button that first fits
		// ends on the last column.
		m.width = width
		cells := m.barCells()
		if len(cells) != len(drawn) {
			t.Fatalf("at width %d barCells places %d buttons and the bar draws %d:\n%s", width, len(cells), len(drawn), bar)
		}
		for _, cell := range cells {
			if x, _ := testui.FindCell(t, bar, cell.text()); cell.x0 != x || cell.x1 != x+lipgloss.Width(cell.text()) {
				t.Fatalf("at width %d %q is drawn at column %d and placed at [%d, %d)", width, cell.text(), x, cell.x0, cell.x1)
			}
		}
		if len(drawn) > previous && cells[len(cells)-1].x1 != width {
			t.Fatalf("at width %d the bar gained %q, which ends at column %d", width, drawn[len(drawn)-1], cells[len(cells)-1].x1)
		}
		previous = len(drawn)

		// The version stands flush right, clear of the buttons, or not at all.
		buttonsEnd := 0
		if len(cells) > 0 {
			buttonsEnd = cells[len(cells)-1].x1
		}
		hasVersion := strings.HasSuffix(bar, version.Version) && lipgloss.Width(bar) == width
		fits := len(drawn) == len(all) && width-buttonsEnd-lipgloss.Width(version.Version) >= headerBarGap
		if hasVersion != fits {
			t.Fatalf("at width %d with %v the version is drawn %v, want %v:\n%s", width, drawn, hasVersion, fits, bar)
		}
		if hadVersion && !hasVersion {
			t.Fatalf("the bar lost the version as the terminal grew to %d", width)
		}
		hadVersion = hasVersion
	}

	if previous != len(all) || !hadVersion {
		t.Fatalf("at width 220 the bar draws %d buttons and the version %v, want all of it", previous, hadVersion)
	}
}

// TestMenuBarMeasuresAWideKeyName rebinds help to a key with a long display
// name. A button is placed by what it draws, so quit moves right by what the
// name added.
func TestMenuBarMeasuresAWideKeyName(t *testing.T) {
	t.Parallel()

	cfg := config.Default()
	cfg.KeyBindings = config.MergeKeyBindings(cfg.KeyBindings, &config.KeyBindingOverride{
		Shell: map[string][]string{config.ShellActionHelp: {"ctrl+alt+f12"}},
	})
	wide := newHeaderShell(t, cfg)
	narrow := newHeaderShell(t, config.Default())

	quit := "quit " + wide.keys.DisplayPrimary(config.ShellContext, config.ShellActionQuit)
	grew := lipgloss.Width(wide.keys.DisplayPrimary(config.ShellContext, config.ShellActionHelp)) -
		lipgloss.Width(narrow.keys.DisplayPrimary(config.ShellContext, config.ShellActionHelp))
	if grew <= 0 {
		t.Fatal("fixture: the rebound help key is no wider than the default")
	}

	wideX, _ := testui.FindCell(t, headerLines(wide, 220)[headerMenuRow], quit)
	narrowX, _ := testui.FindCell(t, headerLines(narrow, 220)[headerMenuRow], quit)
	if wideX-narrowX != grew {
		t.Fatalf("quit is drawn at column %d, and at %d with the default key; want it %d cells further right", wideX, narrowX, grew)
	}
}

// TestReloadButtonShowsTheKeyOfTheActiveSurface: each surface binds its own
// reload key, and the button names the one that works where the operator is.
func TestReloadButtonShowsTheKeyOfTheActiveSurface(t *testing.T) {
	t.Parallel()

	cfg := config.Default()
	cfg.KeyBindings = config.MergeKeyBindings(cfg.KeyBindings, &config.KeyBindingOverride{
		Shell: map[string][]string{config.ShellActionReloadDetail: {"f5"}},
		Board: map[string][]string{config.BoardActionReload: {"f6"}},
	})
	m := newHeaderShell(t, cfg)

	for active, want := range map[mode.ID]string{mode.Board: "reload f6", mode.Docs: "reload f6", mode.Detail: "reload f5"} {
		m.active = active
		if bar := headerLines(m, 120)[headerMenuRow]; !strings.Contains(bar, want+" ") {
			t.Errorf("on %s the bar does not draw %q:\n%s", active, want, bar)
		}
	}
}

// TestStoreButtonNamesTheActiveStore: the first button is the store's name
// with the key that opens the store list, and `stores` when no name is known.
// Its own leading space is the line's gutter.
func TestStoreButtonNamesTheActiveStore(t *testing.T) {
	t.Parallel()

	m := newHeaderShell(t, config.Default())
	key := m.keys.DisplayPrimary(config.ShellContext, config.ShellActionStorePicker)

	for name, want := range map[string]string{
		"task-manager-ui": "task-manager-ui",
		"":                "stores",
		"   ":             "stores",
	} {
		m.services.StoreName = name
		bar := headerLines(m, 120)[headerMenuRow]
		if !strings.HasPrefix(bar, " "+want+" "+key+" "+barSeparator) {
			t.Errorf("with the store name %q the bar does not start with %q and its key:\n%s", name, want, bar)
		}
	}
}

// TestStoreButtonCutsALongName: a store name is as long as its operator made
// it. The bar cuts it to the room it has: to storeLabelMax on a wide bar,
// further before a button drops, and to what is left when it stands alone.
func TestStoreButtonCutsALongName(t *testing.T) {
	t.Parallel()

	m := newHeaderShell(t, config.Default())
	m.services.StoreName = "a-store-with-a-name-far-longer-than-any-bar-has-room-for"

	for _, tc := range []struct {
		width, buttons, label int
	}{
		{width: 120, buttons: len(barActions), label: storeLabelMax},
		{width: 100, buttons: len(barActions)},
		{width: 20, buttons: 1},
	} {
		m.width = tc.width
		cells := m.barCells()
		if len(cells) != tc.buttons {
			t.Errorf("at width %d the bar places %d buttons, want %d", tc.width, len(cells), tc.buttons)
			continue
		}
		label := cells[0].label
		kept, cut := strings.CutSuffix(label, "…")
		if !cut || !strings.HasPrefix(m.services.StoreName, kept) || cells[len(cells)-1].x1 > tc.width {
			t.Errorf("at width %d the store label is %q and the bar ends at column %d", tc.width, label, cells[len(cells)-1].x1)
		}
		if tc.label != 0 && lipgloss.Width(label) != tc.label {
			t.Errorf("at width %d the store label %q is %d cells, want %d", tc.width, label, lipgloss.Width(label), tc.label)
		}
		if len(cells) > 1 && lipgloss.Width(label) < storeLabelFloor {
			t.Errorf("at width %d the store label %q is under the floor of %d cells beside other buttons", tc.width, label, storeLabelFloor)
		}
		if bar := headerLines(m, tc.width)[headerMenuRow]; !strings.Contains(bar, label+" ") {
			t.Errorf("at width %d the bar does not draw %q:\n%s", tc.width, label, bar)
		}
	}
}

// TestLongStoreNameGivesABarItsButtonsBackAtTheFloor widens the terminal one
// column at a time under a long name. A button comes back as soon as the name
// has storeLabelFloor cells beside it, and the name is never shorter beside
// another button. The store button alone starts at one cell.
func TestLongStoreNameGivesABarItsButtonsBackAtTheFloor(t *testing.T) {
	t.Parallel()

	m := newHeaderShell(t, config.Default())
	m.services.StoreName = "a-store-with-a-name-far-longer-than-any-bar-has-room-for"

	previous := 0
	for width := 0; width <= 120; width++ {
		m.width = width
		cells := m.barCells()
		if len(cells) == 0 {
			continue
		}
		got := lipgloss.Width(cells[0].label)

		want := storeLabelFloor
		if len(cells) == 1 {
			want = 1
		}
		switch {
		case len(cells) > previous && got != want:
			t.Errorf("at width %d the bar gained button %d with the store label at %d cells, want %d", width, len(cells), got, want)
		case got < want:
			t.Errorf("at width %d the store label is %d cells beside %d other buttons, want %d or more", width, got, len(cells)-1, want)
		}
		previous = len(cells)
	}

	if previous != len(barActions) {
		t.Fatalf("at width 120 the bar places %d of %d buttons", previous, len(barActions))
	}
}

// TestNarrowBarDropsAButtonBeforeTheNameGoesUnderItsFloor: a short name is
// never cut while a button can still be dropped.
func TestNarrowBarDropsAButtonBeforeTheNameGoesUnderItsFloor(t *testing.T) {
	t.Parallel()

	m := newHeaderShell(t, config.Default())
	m.services.StoreName = "demo"
	m.width = 120
	full := m.barCells()

	m.width = full[len(full)-1].x1 - 1
	cells := m.barCells()
	if len(cells) != len(barActions)-1 || cells[0].label != "demo" {
		t.Errorf("one column short, the bar places %d buttons with the store label %q; want %d and the whole name", len(cells), cells[0].label, len(barActions)-1)
	}
}

// hoverBackground is the escape sequence that turns the hover background on.
func hoverBackground() string {
	on, _, _ := strings.Cut(lipgloss.NewStyle().Background(styles.ShellHoverBgColor).Render("x"), "x")
	return on
}

// TestHoveredButtonTakesTheHoverBackgroundOverItsWholeCell: the pointer lights
// a button from its leading space to its trailing one — the label bold on the
// hover background, the key on the same background — and nothing else on the
// bar. The label keeps its foreground: ShellActionColor, a step below the text
// colour, and on the store's name the bold text colour, so on it the
// background is what the pointer adds.
func TestHoveredButtonTakesTheHoverBackgroundOverItsWholeCell(t *testing.T) {
	testui.ForceTrueColor(t)

	m := newHeaderShell(t, config.Default())
	m.width = 120
	rest := m.renderMenuBar()

	// A label rests in the action colour, a step below the text colour, and
	// the store's name in the bold text colour: the one bright word of the bar.
	if styles.ShellActionColor == styles.TextPrimaryColor {
		t.Fatalf("a button's label rests in the text colour %q, want a step below it", styles.TextPrimaryColor)
	}
	key := lipgloss.NewStyle().Foreground(styles.ShellFooterHelpColor)

	for idx, cell := range m.barCells() {
		label := lipgloss.NewStyle().Foreground(styles.ShellActionColor)
		if cell.action.name {
			label = lipgloss.NewStyle().Foreground(styles.TextPrimaryColor).Bold(true)
		}
		// The pointer adds the background and the weight and changes no
		// foreground.
		lit := label.Background(styles.ShellHoverBgColor).Bold(true)

		text, hint := cell.runs()
		if text != " "+cell.label+" " || hint != cell.key+" " {
			t.Fatalf("%s: the button's runs are %q and %q, want a space on each side", cell.label, text, hint)
		}
		if atRest := label.Render(text) + key.Render(hint); !strings.Contains(rest, atRest) {
			t.Errorf("%s: the bar at rest does not draw the button as %q:\n%q", cell.label, atRest, rest)
		}

		// One run holds the label and the space on each side of it, bold on
		// the hover background; the next holds the key and the space after it.
		background := strings.TrimPrefix(hoverBackground(), "\x1b[")
		labelOn, _, _ := strings.Cut(lit.Render(text), text)
		keyOn, _, _ := strings.Cut(key.Background(styles.ShellHoverBgColor).Render(hint), hint)
		if !strings.HasPrefix(labelOn, "\x1b[1;") || !strings.HasSuffix(labelOn, background) || !strings.HasSuffix(keyOn, background) {
			t.Fatalf("fixture: the hovered runs open with %q and %q, want bold and the hover background %q", labelOn, keyOn, background)
		}

		// The first and the last column of the cell are its two padding cells.
		for _, x := range []int{cell.x0, cell.x0 + 1, cell.x1 - 1} {
			m.barPointer = &x
			hovered := m.renderMenuBar()

			want := lit.Render(text) + key.Background(styles.ShellHoverBgColor).Render(hint)
			if !strings.Contains(hovered, want) {
				t.Errorf("%s, pointer at column %d: the button is not drawn as %q:\n%q", cell.label, x, want, hovered)
			}
			if got := strings.Replace(hovered, want, label.Render(text)+key.Render(hint), 1); got != rest {
				t.Errorf("%s, pointer at column %d: the hover changed more than button %d:\nrest    %q\nhovered %q", cell.label, x, idx, rest, hovered)
			}
			if lipgloss.Width(hovered) != lipgloss.Width(rest) || testui.AnsiEscapePattern.ReplaceAllString(hovered, "") != testui.AnsiEscapePattern.ReplaceAllString(rest, "") {
				t.Errorf("%s, pointer at column %d: the hover moved text on the bar:\nrest    %q\nhovered %q", cell.label, x, rest, hovered)
			}
		}
	}

	// On a separator, and right of the last button, nothing is lit.
	cells := m.barCells()
	for _, x := range []int{cells[0].x1, cells[1].x0 - 1, cells[len(cells)-1].x1} {
		m.barPointer = &x
		if hovered := m.renderMenuBar(); hovered != rest {
			t.Errorf("pointer at column %d, off every button: the bar is not as it is at rest:\n%q", x, hovered)
		}
	}
}

// TestTheSearchButtonIsLitWhileTheSearchIsUp: the store search lights no tab,
// so its button on the menu bar is drawn as an active tab is, and the pointer
// does not change it. On the Board it rests as every other button does.
func TestTheSearchButtonIsLitWhileTheSearchIsUp(t *testing.T) {
	testui.ForceTrueColor(t)

	m := newHeaderShell(t, config.Default())
	m.width = 120
	key := m.keys.DisplayPrimary(config.ShellContext, config.ShellActionOpenSearch)
	lit := lipgloss.NewStyle().Foreground(styles.ShellTabActiveTextColor).Background(styles.ShellTabActiveBgColor).Bold(true).Render(" search ") +
		lipgloss.NewStyle().Foreground(styles.ShellFooterHelpColor).Background(styles.ShellTabActiveBgColor).Render(key+" ")

	if bar := m.renderMenuBar(); strings.Contains(bar, lit) {
		t.Errorf("on the Board the search button is lit:\n%q", bar)
	}

	m.active = mode.Search
	bar := m.renderMenuBar()
	if !strings.Contains(bar, lit) {
		t.Fatalf("while the search is up the button is not drawn as %q:\n%q", lit, bar)
	}
	x, _ := testui.FindCell(t, testui.AnsiEscapePattern.ReplaceAllString(bar, ""), "search")
	m.barPointer = &x
	if hovered := m.renderMenuBar(); hovered != bar {
		t.Errorf("the pointer changed the lit search button:\nlit     %q\nhovered %q", bar, hovered)
	}
}

// TestHoveredTabTakesTheHoverBackgroundTheButtonsTake: tabs and buttons are
// one pair, so the pointer lights both with the same background, over the
// tab's padding too.
func TestHoveredTabTakesTheHoverBackgroundTheButtonsTake(t *testing.T) {
	testui.ForceTrueColor(t)

	m := newHeaderShell(t, config.Default())
	m.width = 120
	rest := m.renderTabs()

	m.hoverTab = mode.Docs
	hovered := m.renderTabs()

	want := lipgloss.NewStyle().Padding(0, headerTabPadding).Foreground(styles.ShellTabHoverColor).Background(styles.ShellHoverBgColor).Render("Docs")
	pad := hoverBackground() + " \x1b[m"
	if !strings.HasPrefix(want, pad) || !strings.HasSuffix(want, pad) || !strings.Contains(want, strings.TrimPrefix(hoverBackground(), "\x1b[")+"Docs") {
		t.Fatalf("fixture: the padding and the label of %q do not all carry the hover background", want)
	}
	if !strings.Contains(hovered, want) || strings.Contains(rest, want) {
		t.Errorf("the hovered tab is not drawn as %q:\nrest    %q\nhovered %q", want, rest, hovered)
	}
	if lipgloss.Width(hovered) != lipgloss.Width(rest) {
		t.Errorf("the hover changes the tab line's width from %d to %d", lipgloss.Width(rest), lipgloss.Width(hovered))
	}
}

// TestTabLineHoldsTheTabsAndTheAgentButton: the tab line holds the tabs, and
// the agent button at its right end where there is room for it.
func TestTabLineHoldsTheTabsAndTheAgentButton(t *testing.T) {
	t.Parallel()

	m := newHeaderShell(t, config.Default())

	for _, active := range []mode.ID{mode.Board, mode.Docs, mode.Search} {
		m.active = active
		for _, width := range []int{headerTabsEnd(), 80, 220} {
			line := headerLines(m, width)[headerTabsRow]
			rest, button := strings.CutSuffix(strings.TrimSpace(line), "agent alt+i")
			if strings.TrimSpace(rest) != "Board   Docs   Agents" || button != (width > headerTabsEnd()) {
				t.Errorf("%s at width %d: want the tabs and the agent button where it fits, got %q", active, width, line)
			}
		}
	}
}

// TestWorkspaceFillsTheTerminalUnderTheHeaderWithAndWithoutTheFooter holds the
// frame to the terminal's height. The workspace is what the three header lines
// and the footer leave, and a hidden footer still holds its line: the frame is
// joined from three parts whether or not the last one draws anything. A
// terminal with a margin gives a blank row above the screen and one below it.
func TestWorkspaceFillsTheTerminalUnderTheHeaderWithAndWithoutTheFooter(t *testing.T) {
	t.Parallel()

	for _, showFooter := range []bool{true, false} {
		cfg := config.Default()
		cfg.UI.ShowModeSwitcherHelp = showFooter
		m := newHeaderShell(t, cfg)

		for _, size := range []struct{ width, height, margin int }{{80, 24, 0}, {120, 34, 1}, {180, 50, 1}, {30, 12, 0}} {
			m = applyMessages(t, m, []tea.Msg{tea.WindowSizeMsg{Width: size.width, Height: size.height}})

			_, workspace := m.workspaceSize()
			if want := size.height - 2*size.margin - 4; workspace != want {
				t.Errorf("footer %v at %dx%d: the workspace is %d lines, want %d under a 3-line header and over the footer's line",
					showFooter, size.width, size.height, workspace, want)
			}
			if got := lipgloss.Height(m.renderBody()); got != workspace {
				t.Errorf("footer %v at %dx%d: the surface draws %d lines into a workspace of %d",
					showFooter, size.width, size.height, got, workspace)
			}
			lines := strings.Split(testui.View(m), "\n")
			if len(lines) != size.height {
				t.Errorf("footer %v at %dx%d: the frame is %d lines", showFooter, size.width, size.height, len(lines))
			}
			if last := strings.TrimSpace(lines[len(lines)-1-size.margin]); (last != "") != showFooter {
				t.Errorf("footer %v at %dx%d: the last line of the screen is %q", showFooter, size.width, size.height, last)
			}
		}
	}
}

// TestDetailDrawsNoTabLine: Detail is not a tab and lights none, so its header
// is the menu bar and the rule, and the body has the row of the tab line.
func TestDetailDrawsNoTabLine(t *testing.T) {
	t.Parallel()

	m := newHeaderShell(t, config.Default())
	m = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_, browseRows := m.workspaceSize()
	if m = pressKey(t, m, "enter"); m.active != mode.Detail {
		t.Fatalf("fixture did not reach Detail, on %q", m.active)
	}

	header := headerLines(m, 80)
	if len(header) != detailHeaderRows || strings.Trim(strings.TrimPrefix(header[1], " "), "─") != "" {
		t.Fatalf("the Detail header is not the menu bar and the rule:\n%s", strings.Join(header, "\n"))
	}
	lines := strings.Split(plainShell(m), "\n")
	if len(lines) != 24 || !strings.HasPrefix(lines[detailHeaderRows], "╭─ Content") {
		t.Fatalf("the Detail body does not start under the rule, in a frame of %d lines:\n%s", len(lines), plainShell(m))
	}
	for _, tab := range []string{" Board ", " Docs "} {
		if strings.Contains(plainShell(m), tab) {
			t.Errorf("Detail draws the tab %q:\n%s", tab, plainShell(m))
		}
	}
	if _, rows := m.workspaceSize(); rows != browseRows+1 || m.detailViewportHeight() != rows || lipgloss.Height(m.renderBody()) != rows {
		t.Errorf("the Detail body is %d lines in a workspace of %d and a viewport of %d, want the %d of a tab and one more",
			lipgloss.Height(m.renderBody()), rows, m.detailViewportHeight(), browseRows)
	}

	// The tab keys still leave Detail for a tab.
	if m = pressKey(t, m, "tab"); m.active != mode.Docs {
		t.Errorf("tab from Detail left the shell on %q, want docs", m.active)
	}
}

// TestDetailSpinnerStandsInTheFirstCellOfTheMenuBar: with no tab line the
// spinner takes the gutter in front of the store button's label, the column it
// has on the tab line, and moves no button.
func TestDetailSpinnerStandsInTheFirstCellOfTheMenuBar(t *testing.T) {
	t.Parallel()

	m := newHeaderShell(t, config.Default())
	m = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 30})
	m = pressKey(t, m, "enter")
	atRest := topBar(m)
	if !strings.HasPrefix(atRest, " task-manager-ui ") {
		t.Fatalf("fixture: the bar at rest is %q", atRest)
	}

	m.detail.BeginLoad("tm-1", detail.BeginLoadOptions{})
	m.spinnerFrame = 3
	loadingBar := topBar(m)
	glyph := loading.Glyph(3)
	if loadingBar != glyph+strings.TrimPrefix(atRest, " ") {
		t.Errorf("during a load the bar is\n%q\nwant the spinner in the first cell of\n%q", loadingBar, atRest)
	}
	if _, ok := m.buttonAt(0); !ok {
		t.Error("the first cell is no longer the store button's")
	}

	// A browse surface keeps the spinner on its tab line and the bar as it is.
	m = pressKey(t, m, "esc")
	m.detail.BeginLoad("tm-1", detail.BeginLoadOptions{})
	if bar := topBar(m); bar != atRest || !strings.HasPrefix(tabLine(m), glyph) {
		t.Errorf("on the board during a load: bar %q, tab line %q", bar, tabLine(m))
	}
}

// TestResizeInDetailLeavesTheBoardItsSize: the board is sized under its own
// header of three lines also while Detail, with a header of two, is on screen.
// Sized from the header on screen it had a row too many, and its bottom border
// was cut on return.
func TestResizeInDetailLeavesTheBoardItsSize(t *testing.T) {
	t.Parallel()

	m := newHeaderShell(t, config.Default())
	m = send(t, m, tea.WindowSizeMsg{Width: 120, Height: 30})
	m = pressKey(t, m, "enter")
	m = send(t, m, tea.WindowSizeMsg{Width: 110, Height: 40})
	if _, rows := m.workspaceSize(); lipgloss.Height(m.renderBody()) != rows {
		t.Fatalf("after the resize Detail draws %d lines into a workspace of %d", lipgloss.Height(m.renderBody()), rows)
	}

	m = pressKey(t, m, "esc")
	if m.active != mode.Board {
		t.Fatalf("Escape left the shell on %q", m.active)
	}
	_, rows := m.workspaceSize()
	body := strings.Split(testui.AnsiEscapePattern.ReplaceAllString(m.renderBody(), ""), "\n")
	if len(body) != rows || !strings.HasPrefix(body[len(body)-1], "╰") {
		t.Errorf("back on the board it draws %d lines into a workspace of %d, ending in %q", len(body), rows, body[len(body)-1])
	}
}

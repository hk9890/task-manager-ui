package app

// The configuration screen: what opens it, what it renders instead of, what
// leaving it restores, and what a change does.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

// configShell is filterShell with a config file of its own to write to. The
// file does not exist yet, as on a first start.
func configShell(t *testing.T) (Model, string) {
	t.Helper()

	m, _ := filterShell(t)
	path := filepath.Join(t.TempDir(), "taskmgr-ui", "config.yaml")
	m.services.ConfigPath = path
	return m, path
}

func openConfigScreen(t *testing.T, m Model) Model {
	t.Helper()

	m = press(t, m, "alt+c")
	if m.active != mode.Config {
		t.Fatalf("active mode after the config key: got %q, want %q", m.active, mode.Config)
	}
	return m
}

// restoreStyles is for a test that changes the theme or the glyph set: both
// are package variables of internal/ui/styles. Such a test is not parallel,
// and puts back what that package starts on.
func restoreStyles(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		if err := styles.Apply("catppuccin-mocha", "unicode", colorprofile.TrueColor); err != nil {
			t.Fatalf("restore the initial styles: %v", err)
		}
	})
}

func TestConfigScreenOpensOnItsKeyAndShowsWhatIsInUse(t *testing.T) {
	m, _ := configShell(t)
	m = openConfigScreen(t, m)

	if m.screenReturn != mode.Board {
		t.Errorf("the screen returns to %q, want the board it was opened from", m.screenReturn)
	}
	// The end of the path only: a temp directory can be longer than the line,
	// and the screen then cuts the path from its front.
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)),
		"Configuration", "taskmgr-ui/config.yaml as it changes",
		"Appearance", "▌ theme         ‹ catppuccin-mocha ›", "  glyphs        ‹ unicode ›",
		"↑↓ move · ←→ change · esc back · ctrl+c quit",
	)
}

// The screen renders instead of the shell, so the menu bar, the tab line and
// the shell footer are absent while it is up (docs/DESIGN-GUIDE.md). The rule
// under the bar is the one line the two share: the screen's title takes the
// bar's place over it.
func TestConfigScreenReplacesTheShellChrome(t *testing.T) {
	m, _ := configShell(t)

	chrome := strings.Split(testui.Plain(m.renderHeader()), "\n")
	footer := testui.Plain(m.renderFooter())
	before := testui.Plain(testui.View(m))
	for _, line := range append(chrome, footer) {
		if strings.TrimSpace(line) == "" || !strings.Contains(before, line) {
			t.Fatalf("fixture: the shell does not draw the chrome line %q:\n%s", line, before)
		}
	}

	m = openConfigScreen(t, m)
	view := testui.Plain(testui.View(m))
	for _, gone := range []string{chrome[headerMenuRow], chrome[headerTabsRow], footer, " Board ", " Docs ", "config alt+c", "Fix login prompt"} {
		if strings.Contains(view, gone) {
			t.Errorf("%q is still rendered under the configuration screen:\n%s", gone, view)
		}
	}
	screen := strings.Split(testui.Plain(m.screen()), "\n")
	if !strings.HasPrefix(screen[0], " Configuration") || !strings.HasSuffix(screen[0], "dev") {
		t.Errorf("the first line is not the title and the version: %q", screen[0])
	}
	if screen[1] != chrome[1] {
		t.Errorf("the second line is not the rule the shell draws under its bar: %q", screen[1])
	}
	// configShell is 30 rows: the screen fills what the margin leaves of them.
	if lines := strings.Split(m.screen(), "\n"); len(lines) != 28 || m.height != 28 {
		t.Errorf("the screen draws %d lines on a screen of %d, want 28", len(lines), m.height)
	}
}

// Escape puts the operator back on the surface the screen was opened from,
// drawn as it was: the selection, the query and the detail are untouched.
func TestConfigScreenEscapeReturnsToTheSurfaceItWasOpenedFrom(t *testing.T) {
	cases := []struct {
		name string
		from mode.ID
		// keys take filterShell from the Board to the surface; typed is the
		// query typed there.
		keys  []string
		typed string
	}{
		{name: "the board with a moved selection and a filter", from: mode.Board, keys: []string{"right"}, typed: "login"},
		{name: "the docs tab", from: mode.Docs, keys: []string{"tab", "down"}},
		{name: "the store search with a query", from: mode.Search, keys: []string{"alt+f"}, typed: "login"},
		{name: "detail", from: mode.Detail, keys: []string{"down", "enter"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := configShell(t)
			m = press(t, m, tc.keys...)
			if tc.typed != "" {
				m = typeInto(t, m, tc.typed)
			}
			if m.active != tc.from {
				t.Fatalf("fixture: on %q, want %q", m.active, tc.from)
			}
			before, selected, searchFrom := testui.Plain(testui.View(m)), m.currentSelection(), m.searchFrom
			if selected == nil {
				t.Fatal("fixture: the surface has no selection")
			}

			m = openConfigScreen(t, m)
			if m.screenReturn != tc.from {
				t.Fatalf("the screen returns to %q, want %q", m.screenReturn, tc.from)
			}
			m = press(t, m, "down", "up", "esc")

			if m.active != tc.from || m.searchFrom != searchFrom {
				t.Fatalf("Escape landed on %q (search from %q), want %q (search from %q)", m.active, m.searchFrom, tc.from, searchFrom)
			}
			if got := m.currentSelection(); got == nil || got.Issue.ID != selected.Issue.ID {
				t.Errorf("the selection is %v, want %q as before the screen", got, selected.Issue.ID)
			}
			if got := testui.Plain(testui.View(m)); got != before {
				t.Errorf("the surface is drawn differently after the round trip:\n%s\n--- before ---\n%s", got, before)
			}
		})
	}
}

// The screen is not a tab: it is not in the strip, and the tab keys do not
// leave it for one.
func TestConfigScreenIsNotInTheTabCycle(t *testing.T) {
	if mode.IsBrowse(mode.Config) {
		t.Fatalf("the browse tabs are %v, want no configuration screen", mode.BrowseModes)
	}

	m, _ := configShell(t)
	for i := 0; i < len(mode.BrowseModes)+2; i++ {
		if m = press(t, m, "tab"); m.active == mode.Config {
			t.Fatal("tab cycling reached the configuration screen; it is not a tab")
		}
	}

	m = openConfigScreen(t, m)
	if m = press(t, m, "tab", "shift+tab"); m.active != mode.Config {
		t.Errorf("a tab key left the configuration screen for %q", m.active)
	}
}

// Every shell action but Escape, quit and help is inert on the screen: the
// issue actions would act on a row that is not on screen, and the others
// would put a surface over one that is itself above the shell.
func TestShellActionsAreInertOnTheConfigScreen(t *testing.T) {
	for _, key := range []string{
		"alt+n", "alt+u", "delete", "alt+a", "ctrl+s",
		"alt+s", "alt+f", "alt+r", "alt+c", "alt+v", "alt+p", "alt+l",
	} {
		t.Run(key, func(t *testing.T) {
			m, _ := configShell(t)
			m = openConfigScreen(t, m)
			before := testui.Plain(testui.View(m))

			next, cmd := m.Update(testui.Press(key))
			if cmd != nil {
				t.Errorf("%q returned a command from the configuration screen", key)
			}
			m = next.(Model)

			if m.showActionModal || m.pendingEditor != 0 {
				t.Errorf("%q armed a dialog or the editor (modal %v, pending %d)", key, m.showActionModal, m.pendingEditor)
			}
			if m.active != mode.Config || m.screenReturn != mode.Board || m.searchFrom != "" {
				t.Errorf("%q moved the operator: on %q returning to %q, search from %q", key, m.active, m.screenReturn, m.searchFrom)
			}
			if got := testui.Plain(testui.View(m)); got != before {
				t.Errorf("%q changed the screen:\n%s", key, got)
			}
		})
	}
}

func TestQuitAndHelpWorkOnTheConfigScreen(t *testing.T) {
	m, _ := configShell(t)
	m = openConfigScreen(t, m)

	_, cmd := m.Update(testui.Press("ctrl+c"))
	if !isQuitCmd(cmd) {
		t.Error("the quit key does not quit from the configuration screen")
	}

	m = press(t, m, "alt+h")
	if !m.showHelp || !strings.Contains(testui.Plain(testui.View(m)), "Keyboard Help") {
		t.Fatalf("the help screen is not drawn in the place of the configuration screen (showHelp %v):\n%s", m.showHelp, testui.Plain(testui.View(m)))
	}
	if lines := screenLines(m); !strings.HasPrefix(lines[0], " Keyboard Help") || strings.Contains(strings.Join(lines, "\n"), "written to") {
		t.Errorf("the help screen does not stand in the place of the configuration screen:\n%s", testui.Plain(testui.View(m)))
	}
	// Help holds the keyboard: a step key under it changes nothing.
	if m = press(t, m, "right", "alt+h"); m.showHelp || m.active != mode.Config || m.services.Config.UI.Theme != "catppuccin-mocha" {
		t.Errorf("after help closed: help %v, on %q, theme %q", m.showHelp, m.active, m.services.Config.UI.Theme)
	}
}

// The screen does not open over the store picker, as the store search does
// not.
func TestConfigScreenDoesNotOpenFromThePicker(t *testing.T) {
	m := mustNewModel(t, pickerServices(t, &fakes.FakeStoreCatalog{Entries: registryEntries()}, ""))
	m = applyMessages(t, m, runBatch(m.Init()))
	m = openPicker(t, m)

	if m = press(t, m, "alt+c"); m.active != mode.StorePicker {
		t.Errorf("the config key left the picker for %q", m.active)
	}
}

// The screen ignores the mouse, and the header is not drawn under it: a click
// where a button or a tab was runs nothing and lights nothing.
func TestTheMouseIsDeadOnTheConfigScreen(t *testing.T) {
	base := newMouseShell(t)
	cells := map[string][2]int{}
	for label, action := range map[string]string{
		"stores": config.ShellActionStorePicker, "config": config.ShellActionOpenConfig,
		"help": config.ShellActionHelp, "quit": config.ShellActionQuit,
	} {
		x, _ := barButton(t, base, label, action)
		cells[label] = [2]int{x, headerMenuRow}
	}
	docsX, _ := testui.FindCell(t, tabLine(base), " Docs ")
	cells["the docs tab"] = [2]int{docsX + 1, headerTabsRow}
	cells["a row"] = [2]int{4, 5}

	m := pressKey(t, base, "alt+c")
	if m.active != mode.Config {
		t.Fatalf("fixture did not open the configuration screen, on %q", m.active)
	}
	before := testui.View(m)
	for name, cell := range cells {
		for _, event := range []tea.MouseMsg{onScreen(m, testui.Move(cell[0], cell[1])), onScreen(m, testui.Click(cell[0], cell[1], tea.MouseLeft)), onScreen(m, testui.Click(cell[0], cell[1], tea.MouseLeft))} {
			next, cmd := m.Update(event)
			m = next.(Model)
			if cmd != nil {
				t.Errorf("a mouse event on %s returned a command under the configuration screen", name)
			}
		}
		if m.active != mode.Config || m.showHelp || litButton(m) != "" || m.hoverTab != "" {
			t.Errorf("a click on %s ran under the configuration screen (surface %q, help %v, hover %q/%q)",
				name, m.active, m.showHelp, m.hoverTab, litButton(m))
		}
		if testui.View(m) != before {
			t.Errorf("a click on %s changed the configuration screen", name)
		}
	}

	// The wheel moves no cursor either.
	next, _ := m.Update(testui.Wheel(4, 5, tea.MouseWheelDown))
	if testui.View(next.(Model)) != before {
		t.Error("the wheel changed the configuration screen")
	}
}

// A browse tab's background load landing under the screen must not retarget
// the Detail surface, for the reason it must not under the picker.
func TestSelectionLandingUnderTheConfigScreenDoesNotLoadDetail(t *testing.T) {
	m, _ := configShell(t)
	m = press(t, m, "enter")
	if m.active != mode.Detail || m.detail.Detail.Summary.ID != "tm-1" {
		t.Fatalf("fixture: on %q showing %q, want detail on tm-1", m.active, m.detail.Detail.Summary.ID)
	}
	m = openConfigScreen(t, m)

	next, cmd := m.Update(mode.SelectionChangedMsg{
		Mode:      mode.Docs,
		Selection: &mode.Selection{Issue: domain.IssueSummary{ID: "tm-9", Title: "Session notes", Status: "open", Type: "doc"}},
	})
	m = applyMessages(t, next.(Model), runBatch(cmd))
	next, cmd = m.Update(mode.SelectionChangedMsg{
		Mode:      mode.Board,
		Selection: &mode.Selection{Issue: domain.IssueSummary{ID: "tm-2", Title: "Triage inbox", Status: "open", Type: "task"}},
	})
	if cmd != nil {
		t.Error("a selection landing under the configuration screen returned a command")
	}
	m = next.(Model)

	if m.detail.IsLoading() || strings.TrimSpace(m.detail.TargetID()) != "tm-1" {
		t.Errorf("the detail surface was retargeted under the screen: loading %v, target %q", m.detail.IsLoading(), m.detail.TargetID())
	}
	if got := firstSelectionID(m, mode.Board); got != "tm-2" {
		t.Errorf("board selection: got %q, want tm-2", got)
	}
}

// A selection that landed under the screen is the one the issue keys act on,
// so the Detail the operator returns to shows that issue, not the one it
// showed when the screen opened.
func TestEscapeFromTheConfigScreenShowsTheSelectionThatLandedUnderIt(t *testing.T) {
	m, _ := configShell(t)
	m = press(t, m, "enter")
	if m.active != mode.Detail || m.detail.Detail.Summary.ID != "tm-1" {
		t.Fatalf("fixture: on %q showing %q, want detail on tm-1", m.active, m.detail.Detail.Summary.ID)
	}
	m = openConfigScreen(t, m)
	next, _ := m.Update(mode.SelectionChangedMsg{
		Mode:      mode.Board,
		Selection: &mode.Selection{Issue: domain.IssueSummary{ID: "tm-2", Title: "Triage inbox", Status: "open", Type: "task"}},
	})

	m = press(t, next.(Model), "esc")

	if m.active != mode.Detail {
		t.Fatalf("Escape landed on %q, want %q", m.active, mode.Detail)
	}
	if shown, selected := m.detail.Detail.Summary.ID, m.currentSelection().Issue.ID; shown != "tm-2" || selected != "tm-2" {
		t.Errorf("detail shows %q while the selection is %q, want tm-2 for both", shown, selected)
	}
}

// A change is written to the config file, applied to what every surface draws
// with, and kept in the config the app holds. Not parallel: it changes the
// styles.
func TestAChangeIsWrittenAppliedAndKept(t *testing.T) {
	restoreStyles(t)
	m, path := configShell(t)
	m = openConfigScreen(t, m)
	textBefore, boardBefore := styles.TextPrimaryColor, m.board.View(0)

	// Right of the last theme is the first.
	m = press(t, m, "right")
	if got := m.services.Config.UI; got.Theme != "catppuccin-frappe" || got.Glyphs != "unicode" {
		t.Fatalf("after right on the theme row the app holds %+v, want catppuccin-frappe and unicode", got)
	}
	if styles.TextPrimaryColor == textBefore {
		t.Error("the theme was not applied: the text colour is the one of catppuccin-mocha")
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "▌ theme         ‹ catppuccin-frappe ›")

	// Left of unicode is nerd, and Enter steps as Right does: ascii, after a
	// wrap.
	m = press(t, m, "down", "left")
	if got := m.services.Config.UI.Glyphs; got != "nerd" {
		t.Fatalf("after left on the glyph row the app holds %q, want nerd", got)
	}
	m = press(t, m, "enter", "enter")
	if got := m.services.Config.UI; got.Theme != "catppuccin-frappe" || got.Glyphs != "ascii" {
		t.Fatalf("after two steps on the glyph row the app holds %+v, want catppuccin-frappe and ascii", got)
	}
	if styles.Glyphs.Cursor != ">" {
		t.Errorf("the glyph set was not applied: the cursor is %q", styles.Glyphs.Cursor)
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "  theme         < catppuccin-frappe >", "> glyphs        < ascii >")
	if m.toast.Visible() {
		t.Errorf("a change that was written raised a toast:\n%s", testui.Plain(testui.View(m)))
	}

	// What the file holds is what the next start loads.
	loaded, err := config.LoadWithOptions(config.LoadOptions{Path: path, RequireExplicit: true})
	if err != nil {
		t.Fatalf("load the written config: %v", err)
	}
	if got := loaded.Config.UI; got.Theme != "catppuccin-frappe" || got.Glyphs != "ascii" {
		t.Errorf("the config file holds %+v, want catppuccin-frappe and ascii", got)
	}

	// The surface below draws with the new set once the screen is left.
	m = press(t, m, "esc")
	if m.active != mode.Board || m.board.View(0) == boardBefore {
		t.Errorf("on %q; the board is drawn as before the change: %v", m.active, m.board.View(0) == boardBefore)
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "> filter issues", "> T Fix login prompt")
}

// A second key can be handled before the change of the first one is applied.
// The app and the file then hold both changes. Not parallel: it changes the
// styles.
func TestAChangeKeepsAnotherOneThatIsNotAppliedYet(t *testing.T) {
	restoreStyles(t)
	m, path := configShell(t)
	m = openConfigScreen(t, m)

	next, themeStep := m.Update(testui.Press("right"))
	next, _ = next.Update(testui.Press("down"))
	next, glyphStep := next.Update(testui.Press("right"))
	m = applyMessages(t, next.(Model), append(runBatch(themeStep), runBatch(glyphStep)...))

	if got := m.services.Config.UI; got.Theme != "catppuccin-frappe" || got.Glyphs != "ascii" {
		t.Errorf("the app holds %+v, want catppuccin-frappe and ascii", got)
	}
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "< catppuccin-frappe >", "< ascii >")
	loaded, err := config.LoadWithOptions(config.LoadOptions{Path: path, RequireExplicit: true})
	if err != nil {
		t.Fatalf("load the written config: %v", err)
	}
	if got := loaded.Config.UI; got.Theme != "catppuccin-frappe" || got.Glyphs != "ascii" {
		t.Errorf("the config file holds %+v, want catppuccin-frappe and ascii", got)
	}
}

// The screen names a path under the home directory from ~, and a path outside
// it as it is; the change is still written to the raw path. Not parallel: it
// sets HOME and changes the styles.
func TestTheConfigScreenNamesTheHomeDirectoryAsTilde(t *testing.T) {
	restoreStyles(t)
	home := t.TempDir()
	t.Setenv("HOME", home)

	m, _ := configShell(t)
	if strings.HasPrefix(m.services.ConfigPath, home) {
		t.Fatalf("fixture: the outside path %q is under HOME", m.services.ConfigPath)
	}
	outside := testui.Plain(testui.View(openConfigScreen(t, m)))
	if !strings.Contains(outside, "taskmgr-ui/config.yaml as it changes") || strings.Contains(outside, "~") {
		t.Errorf("a path outside HOME is not drawn as it is:\n%s", outside)
	}

	path := filepath.Join(home, ".config", "taskmgr-ui", "config.yaml")
	m.services.ConfigPath = path
	m = openConfigScreen(t, m)
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "written to ~/.config/taskmgr-ui/config.yaml as it changes")

	m = press(t, m, "right")
	loaded, err := config.LoadWithOptions(config.LoadOptions{Path: path, RequireExplicit: true})
	if err != nil {
		t.Fatalf("load the written config: %v", err)
	}
	if got := loaded.Config.UI.Theme; got != m.services.Config.UI.Theme || got == "catppuccin-mocha" {
		t.Errorf("the file under HOME holds the theme %q, want the stepped %q", got, m.services.Config.UI.Theme)
	}
}

// shortHome names a path under HOME from ~ also when HOME ends in a
// separator, and leaves a path outside HOME, or a sibling that only starts
// with its name, as it is. Not parallel: it sets HOME.
func TestShortHomeNamesAPathUnderHomeFromTilde(t *testing.T) {
	for _, tc := range []struct {
		home, path, want string
	}{
		{home: "/home/op", path: "/home/op/.config/taskmgr-ui/config.yaml", want: "~/.config/taskmgr-ui/config.yaml"},
		{home: "/home/op/", path: "/home/op/.config/taskmgr-ui/config.yaml", want: "~/.config/taskmgr-ui/config.yaml"},
		{home: "/home/op", path: "/home/operator/config.yaml", want: "/home/operator/config.yaml"},
		{home: "/home/op", path: "/etc/taskmgr-ui/config.yaml", want: "/etc/taskmgr-ui/config.yaml"},
	} {
		t.Setenv("HOME", tc.home)
		if got := shortHome(tc.path); got != tc.want {
			t.Errorf("HOME %q: shortHome(%q) = %q, want %q", tc.home, tc.path, got, tc.want)
		}
	}
}

// A change is applied on the colour profile the app was started with: on a
// 256-colour terminal the hover is a grey of the ramp, not the true-colour
// surface (docs/DESIGN-GUIDE.md). Not parallel: it changes the styles.
func TestAChangeIsAppliedOnTheProfileOfTheTerminal(t *testing.T) {
	restoreStyles(t)
	m, _ := configShell(t)
	m.runtime.ColorProfile = colorprofile.ANSI256
	m = openConfigScreen(t, m)

	m = press(t, m, "right")
	if got := m.services.Config.UI.Theme; got != "catppuccin-frappe" {
		t.Fatalf("fixture: right on the theme row gives %q, want catppuccin-frappe", got)
	}
	applied := styles.RowHoverBgColor

	if err := styles.Apply("catppuccin-frappe", "unicode", colorprofile.ANSI256); err != nil {
		t.Fatal(err)
	}
	onPalette := styles.RowHoverBgColor
	if err := styles.Apply("catppuccin-frappe", "unicode", colorprofile.TrueColor); err != nil {
		t.Fatal(err)
	}
	if applied != onPalette || applied == styles.RowHoverBgColor {
		t.Errorf("the screen applied the hover %q; want %q, the one of a 256-colour terminal, not the true-colour %q",
			applied, onPalette, styles.RowHoverBgColor)
	}
}

// The screen is opened again on what is in use, not on what it showed last.
func TestConfigScreenReopensOnTheValuesInUse(t *testing.T) {
	restoreStyles(t)
	m, _ := configShell(t)
	m = openConfigScreen(t, m)
	m = press(t, m, "down", "right", "esc")
	if m.active != mode.Board || m.services.Config.UI.Glyphs != "ascii" {
		t.Fatalf("fixture: on %q with the glyph set %q", m.active, m.services.Config.UI.Glyphs)
	}

	m = openConfigScreen(t, m)
	testui.AssertContainsAll(t, testui.Plain(testui.View(m)), "> theme         < catppuccin-mocha >", "  glyphs        < ascii >")
}

// A write that fails changes nothing: not the styles, not the config the app
// holds, not what the screen shows. The operator is told in a toast.
func TestAFailedWriteChangesNothingAndShowsAToast(t *testing.T) {
	restoreStyles(t)

	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, []byte("x"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	refused := filepath.Join(t.TempDir(), "config.yaml")
	flowStyle := "ui: {show_mode_switcher_help: true}\n"
	if err := os.WriteFile(refused, []byte(flowStyle), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	cases := []struct {
		name string
		path string
		want string
	}{
		{name: "a path that cannot be written", path: filepath.Join(notADir, "config.yaml"), want: "not a directory"},
		{name: "a file Set refuses to edit", path: refused, want: "change it by hand"},
		{name: "no config path", path: "", want: "no config file to write to"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := configShell(t)
			m.services.ConfigPath = tc.path
			m = openConfigScreen(t, m)
			textBefore, cursorBefore := styles.TextPrimaryColor, styles.Glyphs.Cursor

			for _, keys := range [][]string{{"right"}, {"down", "left"}} {
				m = press(t, m, keys...)

				if got := m.services.Config.UI; got.Theme != "catppuccin-mocha" || got.Glyphs != "unicode" {
					t.Errorf("after %v the app holds %+v, want what it started with", keys, got)
				}
				if styles.TextPrimaryColor != textBefore || styles.Glyphs.Cursor != cursorBefore {
					t.Errorf("after %v the styles changed: text %v, cursor %q", keys, styles.TextPrimaryColor, styles.Glyphs.Cursor)
				}
				view := testui.Plain(testui.View(m))
				// The toast wraps the reason, so it is read with the frame
				// and the line breaks taken out.
				told := strings.Join(strings.Fields(strings.ReplaceAll(view, "│", " ")), " ")
				if !m.toast.Visible() || !strings.Contains(told, "Config not changed:") || !strings.Contains(told, tc.want) {
					t.Errorf("after %v: toast visible %v, want one naming %q:\n%s", keys, m.toast.Visible(), tc.want, view)
				}
				testui.AssertContainsAll(t, view, "‹ catppuccin-mocha ›", "‹ unicode ›")
			}

			if tc.path == refused {
				if got, err := os.ReadFile(refused); err != nil || string(got) != flowStyle {
					t.Errorf("the refused file reads %q (%v), want it untouched", got, err)
				}
			}
		})
	}
}

// The reason names the config file, and a control character in that path has
// no width until the toast draws it as a space. The reason is cleaned before
// it is wrapped, so no line of the toast is wider than the terminal.
func TestAFailedWriteUnderAHostilePathKeepsTheToastInsideTheTerminal(t *testing.T) {
	restoreStyles(t)

	// A directory in the place of the config file: the read fails, and its
	// error names the path as it is.
	path := filepath.Join(t.TempDir(), "conf"+strings.Repeat("\x1b[2J", 40)+"ig", "config.yaml")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	m, _ := configShell(t)
	m.services.ConfigPath = path
	m = openConfigScreen(t, m)
	m = press(t, m, "right")

	if !m.toast.Visible() {
		t.Fatal("no toast after a write that failed")
	}
	for _, line := range strings.Split(m.toast.View(), "\n") {
		if got := lipgloss.Width(line); got > m.width {
			t.Errorf("a toast line is %d cells in a terminal of %d:\n%s", got, m.width, line)
		}
	}
}

// The screen reads the address of the web interface on every frame, so the
// next address stands there once the last one was used.
func TestConfigScreenShowsTheCurrentWebAddress(t *testing.T) {
	m, _ := configShell(t)
	m = openConfigScreen(t, m)
	if view := testui.View(m); strings.Contains(view, "Web interface") {
		t.Fatalf("the screen names a web interface that does not run:\n%s", view)
	}

	url := "http://name.localhost:8275/?token=FIRST"
	m.runtime.WebURL = func() string { return url }
	if view := testui.View(m); !strings.Contains(view, url) {
		t.Fatalf("the screen does not show %q:\n%s", url, view)
	}
	url = "http://name.localhost:8275/?token=SECOND"
	m = applyMessages(t, m, []tea.Msg{WebURLChangedMsg{}})
	if view := testui.View(m); !strings.Contains(view, url) || strings.Contains(view, "FIRST") {
		t.Errorf("the screen does not show the new address %q:\n%s", url, view)
	}
}

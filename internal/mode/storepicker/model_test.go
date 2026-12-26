package storepicker

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/mode"
	"github.com/hk9890/task-manager-ui/internal/storecatalog"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/styles"
)

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func entries(names ...string) []storecatalog.Entry {
	out := make([]storecatalog.Entry, 0, len(names))
	for _, name := range names {
		out = append(out, storecatalog.Entry{
			Name:        name,
			ProjectPath: "/home/user/dev/" + name,
			StorePath:   "/home/user/.taskmgr/stores/" + name,
			Health:      storecatalog.HealthOK,
		})
	}
	return out
}

func newModel(t *testing.T, catalog storecatalog.Catalog) *Model {
	t.Helper()

	keys, err := config.ResolveKeyBindings(config.DefaultKeyBindings())
	if err != nil {
		t.Fatalf("ResolveKeyBindings: %v", err)
	}
	return NewModel(context.Background(), catalog, nil, keys)
}

// run executes a Cmd and feeds the message back, which is what the shell does
// for real.
func run(t *testing.T, m *Model, cmd tea.Cmd) {
	t.Helper()

	if cmd == nil {
		t.Fatal("expected a Cmd")
	}
	m.Update(cmd())
}

// reloadKey is the default board reload key, which the picker reads.
var reloadKey = testui.Press("alt+r")

func TestInitListsTheCatalog(t *testing.T) {
	t.Parallel()

	catalog := &fakes.FakeStoreCatalog{Entries: entries("alpha", "bravo")}
	m := newModel(t, catalog)

	run(t, m, m.Init())

	if got := len(m.Entries()); got != 2 {
		t.Fatalf("listed %d entries, want 2", got)
	}
	if m.IsLoading() {
		t.Error("still loading after the listing arrived")
	}
	selected, ok := m.SelectedEntry()
	if !ok || selected.Name != "alpha" {
		t.Errorf("selection: got %+v (ok=%v), want the first entry", selected, ok)
	}
}

func TestListingIsInFlightUntilItArrives(t *testing.T) {
	t.Parallel()

	m := newModel(t, &fakes.FakeStoreCatalog{Entries: entries("alpha")})

	cmd := m.Init()
	if !m.IsLoading() {
		t.Error("expected the picker to report loading while the listing is in flight")
	}
	run(t, m, cmd)
	if m.IsLoading() {
		t.Error("expected loading to clear once the listing arrived")
	}
}

// A second reload while one is in flight must not fire a second read: the
// registry answer would be identical and the first result would settle the
// model twice.
func TestReloadIsSuppressedWhileOneIsInFlight(t *testing.T) {
	t.Parallel()

	catalog := &fakes.FakeStoreCatalog{Entries: entries("alpha")}
	m := newModel(t, catalog)

	first := m.Init()
	consumed, second := m.HandleKey(reloadKey)
	if !consumed {
		t.Fatal("expected the reload key to be consumed")
	}
	if second != nil {
		t.Error("expected no second listing while one is in flight")
	}

	run(t, m, first)
	if got := catalog.Calls(); got != 1 {
		t.Errorf("catalog read %d times, want 1", got)
	}
}

func TestReloadAfterTheListingSettlesReadsAgain(t *testing.T) {
	t.Parallel()

	catalog := &fakes.FakeStoreCatalog{Entries: entries("alpha")}
	m := newModel(t, catalog)
	run(t, m, m.Init())

	_, cmd := m.HandleKey(reloadKey)
	run(t, m, cmd)

	if got := catalog.Calls(); got != 2 {
		t.Errorf("catalog read %d times, want 2", got)
	}
}

func TestMovementClampsToTheList(t *testing.T) {
	t.Parallel()

	m := newModel(t, &fakes.FakeStoreCatalog{Entries: entries("alpha", "bravo", "charlie")})
	m.SetSize(100, 24)
	run(t, m, m.Init())

	for i := 0; i < 5; i++ {
		m.HandleKey(testui.Press("down"))
	}
	selected, _ := m.SelectedEntry()
	if selected.Name != "charlie" {
		t.Errorf("after moving past the end: got %q, want the last entry", selected.Name)
	}

	for i := 0; i < 5; i++ {
		m.HandleKey(testui.Press("up"))
	}
	selected, _ = m.SelectedEntry()
	if selected.Name != "alpha" {
		t.Errorf("after moving past the start: got %q, want the first entry", selected.Name)
	}
}

func TestPageAndBoundKeysMoveTheSelection(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, 30)
	for i := 0; i < 30; i++ {
		names = append(names, fmt.Sprintf("store-%02d", i))
	}
	m := newModel(t, &fakes.FakeStoreCatalog{Entries: entries(names...)})
	m.SetSize(100, 24)
	run(t, m, m.Init())
	page := m.itemCapacity()

	steps := []struct {
		key  tea.KeyPressMsg
		want int
	}{
		{testui.Press("pgdown"), page},
		{testui.Press("pgdown"), 2 * page},
		{testui.Press("pgup"), page},
		{testui.Press("end"), 29},
		{testui.Press("pgdown"), 29},
		{testui.Press("home"), 0},
		{testui.Press("pgup"), 0},
	}
	for _, step := range steps {
		if consumed, _ := m.HandleKey(step.key); !consumed {
			t.Fatalf("picker did not consume %q", step.key.String())
		}
		if m.selectedRow != step.want {
			t.Fatalf("after %q: selected row %d, want %d", step.key.String(), m.selectedRow, step.want)
		}
		if m.selectedRow < m.scrollOffset || m.selectedRow >= m.scrollOffset+page {
			t.Fatalf("after %q: row %d is outside the window [%d, %d)", step.key.String(), m.selectedRow, m.scrollOffset, m.scrollOffset+page)
		}
	}
}

func TestMovementOnAnEmptyListIsSafe(t *testing.T) {
	t.Parallel()

	m := newModel(t, &fakes.FakeStoreCatalog{})
	run(t, m, m.Init())

	m.HandleKey(testui.Press("down"))
	if _, ok := m.SelectedEntry(); ok {
		t.Error("an empty registry has no selected entry")
	}
}

// A failed listing keeps whatever was on screen: the operator can still read
// the stores listed a moment ago, and the inline error says why they may be
// stale.
func TestFailedReloadKeepsTheStaleRows(t *testing.T) {
	t.Parallel()

	catalog := &fakes.FakeStoreCatalog{Entries: entries("alpha", "bravo")}
	m := newModel(t, catalog)
	run(t, m, m.Init())

	catalog.Err = errors.New("registry is corrupt")
	_, cmd := m.HandleKey(reloadKey)
	run(t, m, cmd)

	if got := len(m.Entries()); got != 2 {
		t.Errorf("kept %d rows after a failed reload, want the 2 already listed", got)
	}
	if !strings.Contains(m.View(mode.ShellState{}), "registry is corrupt") {
		t.Error("expected the failure to be named on the picker")
	}
}

// A programmatic embed can build the shell without a catalog. That must reach
// the operator as an error on the picker rather than a panic.
func TestNilCatalogReportsRatherThanPanics(t *testing.T) {
	t.Parallel()

	m := newModel(t, nil)
	run(t, m, m.Init())

	if !strings.Contains(m.View(mode.ShellState{}), "no store catalog") {
		t.Errorf("expected the missing catalog to be named on the picker:\n%s", m.View(mode.ShellState{}))
	}
}

func TestActiveStoreIsMarkedOnTheRowThatMatchesTheStorePath(t *testing.T) {
	t.Parallel()

	m := newModel(t, &fakes.FakeStoreCatalog{Entries: entries("alpha", "bravo", "charlie")})
	m.SetSize(100, 24)
	m.SetActiveStorePath("/home/user/.taskmgr/stores/bravo")
	run(t, m, m.Init())

	// Line by line, so a marker on the wrong row fails rather than passing on a
	// count. This is the only coverage of the Services.ActiveStorePath ->
	// SetActiveStorePath -> Row.Active chain. The marker rides the row's first
	// line, beside the name; the project path is the line under it.
	lines := strings.Split(ansi.ReplaceAllString(m.View(mode.ShellState{}), ""), "\n")
	found := false
	for idx, plain := range lines {
		marked := strings.Contains(plain, "active")
		switch {
		case strings.Contains(plain, "bravo") && !strings.Contains(plain, "/bravo"):
			found = true
			if !marked {
				t.Errorf("the active store's row is not marked: %q", plain)
			}
			if !strings.Contains(lines[idx+1], "/home/user/dev/bravo") {
				t.Errorf("the line under the active store's name is not its path: %q", lines[idx+1])
			}
		case marked:
			t.Errorf("a line other than the active store's name is marked: %q", plain)
		}
	}
	if !found {
		t.Errorf("the active store's name line is not drawn:\n%s", m.View(mode.ShellState{}))
	}
}

// The active store is matched on the store directory, not the project path:
// two registry entries can name the same project, and only one of them is open.
func TestActiveStoreIsNotMarkedFromTheProjectPath(t *testing.T) {
	t.Parallel()

	m := newModel(t, &fakes.FakeStoreCatalog{Entries: entries("alpha", "bravo")})
	m.SetSize(100, 24)
	m.SetActiveStorePath("/home/user/dev/bravo") // the project path, not the store
	run(t, m, m.Init())

	if strings.Contains(ansi.ReplaceAllString(m.View(mode.ShellState{}), ""), "active") {
		t.Error("a project path matched the active store; only the store directory may")
	}
}

// An empty active path is the no-store start. Nothing is marked, and in
// particular an entry whose StorePath is empty must not match it.
func TestNoRowIsMarkedWithoutAnActiveStore(t *testing.T) {
	t.Parallel()

	m := newModel(t, &fakes.FakeStoreCatalog{Entries: []storecatalog.Entry{
		{Name: "alpha", ProjectPath: "/home/user/dev/alpha", Health: storecatalog.HealthOK},
	}})
	m.SetSize(100, 24)
	run(t, m, m.Init())

	if strings.Contains(ansi.ReplaceAllString(m.View(mode.ShellState{}), ""), "active") {
		t.Error("a row is marked active with no store open")
	}
}

// Opening the picker always lists again, including while a listing dispatched
// for an earlier open is still on its way. The shell states that guarantee at
// the picker key; without it a store registered in another terminal never
// appears until the app restarts.
func TestEveryOpenListsAgainEvenWithOneStillInFlight(t *testing.T) {
	t.Parallel()

	catalog := &fakes.FakeStoreCatalog{Entries: entries("alpha")}
	m := newModel(t, catalog)
	m.SetSize(100, 24)

	stale := m.Init() // first open; the result is deliberately not delivered yet

	catalog.Entries = entries("alpha", "registered-elsewhere")
	fresh := m.Init() // reopened
	if fresh == nil {
		t.Fatal("the second open dispatched no listing")
	}
	run(t, m, fresh)

	if got := len(m.Entries()); got != 2 {
		t.Fatalf("listed %d entries after reopening, want the 2 now registered", got)
	}

	// The first open's result arrives late and must not replace them.
	m.Update(stale())
	if got := len(m.Entries()); got != 2 {
		t.Errorf("a stale listing replaced the current one: %d entries, want 2", got)
	}
	if m.IsLoading() {
		t.Error("a stale listing put the picker back into a loading state")
	}
}

// A failed reload narrows the row window by one for the inline error line, so
// the offsets have to be re-clamped even though the rows did not change.
// docs/DESIGN-GUIDE.md: the chevron staying on a row that actually renders is a
// contract.
func TestFailedReloadKeepsTheChevronOnScreen(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, 30)
	for i := 0; i < 30; i++ {
		names = append(names, fmt.Sprintf("store-%02d", i))
	}
	catalog := &fakes.FakeStoreCatalog{Entries: entries(names...)}
	m := newModel(t, catalog)
	m.SetSize(100, 24)
	run(t, m, m.Init())

	for i := 0; i < 40; i++ {
		m.HandleKey(testui.Press("down"))
	}
	if m.scrollOffset == 0 {
		t.Fatal("expected a scrolled window; the fixture no longer exercises the clamp")
	}

	catalog.Err = errors.New("registry is corrupt")
	_, cmd := m.HandleKey(reloadKey)
	run(t, m, cmd)

	// The selection bar runs down both lines of the selected row; a window one
	// row too long would leave it on a row the frame cuts.
	gutter, _ := styles.SelectionPrefix(true, false)
	if got := strings.Count(ansi.ReplaceAllString(m.View(mode.ShellState{}), ""), "│"+gutter); got != 2 {
		t.Errorf("the selection bar is on %d lines after a failed reload, want both lines of the selected row:\n%s", got, m.View(mode.ShellState{}))
	}
}

// The scroll window is what the renderer actually draws. Every other controller
// test here fits inside one window, so this is the only path that exercises the
// arithmetic.
func TestScrollWindowFollowsTheSelectionThroughALongList(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, 50)
	for i := 0; i < 50; i++ {
		names = append(names, fmt.Sprintf("store-%02d", i))
	}
	m := newModel(t, &fakes.FakeStoreCatalog{Entries: entries(names...)})
	m.SetSize(100, 24)
	run(t, m, m.Init())

	capacity := m.itemCapacity()
	for i := 0; i < 49; i++ {
		m.HandleKey(testui.Press("down"))
		if m.selectedRow < m.scrollOffset || m.selectedRow >= m.scrollOffset+capacity {
			t.Fatalf("selection %d left the window [%d,%d) after %d moves", m.selectedRow, m.scrollOffset, m.scrollOffset+capacity, i+1)
		}
	}
	if m.scrollOffset != len(names)-capacity {
		t.Errorf("scrollOffset at the end: got %d, want %d", m.scrollOffset, len(names)-capacity)
	}

	for i := 0; i < 49; i++ {
		m.HandleKey(testui.Press("up"))
	}
	if m.scrollOffset != 0 {
		t.Errorf("scrollOffset back at the top: got %d, want 0", m.scrollOffset)
	}
}

// Before the first resize the picker has no height and the renderer draws at
// its own default. The window is the renderer's there too: a default of the
// controller's own, counted in one-line rows, left the selection below the last
// row drawn.
func TestSelectionStaysOnScreenBeforeTheFirstResize(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, 30)
	for i := 0; i < 30; i++ {
		names = append(names, fmt.Sprintf("store-%02d", i))
	}
	m := newModel(t, &fakes.FakeStoreCatalog{Entries: entries(names...)})
	run(t, m, m.Init())

	gutter, _ := styles.SelectionPrefix(true, false)
	for i := 0; i < 29; i++ {
		m.HandleKey(testui.Press("down"))
		view := ansi.ReplaceAllString(m.View(mode.ShellState{}), "")
		if got := strings.Count(view, "│"+gutter); got != 2 {
			t.Fatalf("after %d moves the selection bar is on %d lines, want both lines of the selected row:\n%s", i+1, got, view)
		}
	}
}

// A row is two lines, so a content height can leave one line spare. The window
// counts rows, not lines: at an odd and at an even content height the selected
// row is drawn whole — its name and its path — after every move.
func TestSelectedRowIsDrawnWholeAtEvenAndOddHeights(t *testing.T) {
	t.Parallel()

	names := make([]string, 0, 30)
	for i := 0; i < 30; i++ {
		names = append(names, fmt.Sprintf("store-%02d", i))
	}
	gutter, _ := styles.SelectionPrefix(true, false)

	for _, height := range []int{6, 7, 24, 25} {
		m := newModel(t, &fakes.FakeStoreCatalog{Entries: entries(names...)})
		m.SetSize(100, height)
		run(t, m, m.Init())

		for _, move := range []tea.KeyPressMsg{testui.Press("down"), testui.Press("up")} {
			for i := 0; i < len(names); i++ {
				m.HandleKey(move)
				view := ansi.ReplaceAllString(m.View(mode.ShellState{}), "")
				name := names[m.selectedRow]
				for _, want := range []string{"│" + gutter + name + " ", "│" + gutter + "/home/user/dev/" + name + " "} {
					if !strings.Contains(view, want) {
						t.Fatalf("height %d, row %d after %q: %q is not drawn:\n%s", height, m.selectedRow, move.String(), want, view)
					}
				}
			}
		}
	}
}

// The picker only claims movement and reload. Everything else falls through to
// the shell, which is what keeps Escape, quit and help working while it is up.
func TestUnclaimedKeysFallThroughToTheShell(t *testing.T) {
	t.Parallel()

	m := newModel(t, &fakes.FakeStoreCatalog{Entries: entries("alpha")})
	run(t, m, m.Init())

	for _, k := range []tea.KeyPressMsg{testui.Press("esc"), testui.Press("alt+h"), testui.Press("alt+s"), testui.Press("j"), testui.Press("tab")} {
		if consumed, _ := m.HandleKey(k); consumed {
			t.Errorf("picker consumed %q; it must reach the shell", k.String())
		}
	}
}

// The create rows sit above the stores. Enter on one asks to create that kind
// of store for the directory; it is not a store and must not open as one.
func TestCreateRowsAskToCreateAStore(t *testing.T) {
	t.Parallel()

	m := newModel(t, &fakes.FakeStoreCatalog{Entries: entries("alpha")})
	m.SetSize(100, 24)
	m.SetCreateTarget("/home/user/dev/widget")
	run(t, m, m.Init())

	view := ansi.ReplaceAllString(m.View(mode.ShellState{}), "")
	for _, want := range []string{"▌ Create a local store ", "  Create a central store ", "  /home/user/dev/widget "} {
		if !strings.Contains(view, want) {
			t.Errorf("expected %q on the picker:\n%s", want, view)
		}
	}

	for row, want := range []core.StoreKind{core.LocalStore, core.CentralStore} {
		m.selectedRow = row
		if _, ok := m.SelectedEntry(); ok {
			t.Errorf("row %d is a create row but reports a selected store", row)
		}
		consumed, cmd := m.HandleKey(testui.Press("enter"))
		if !consumed || cmd == nil {
			t.Fatalf("row %d: Enter was not handled", row)
		}
		create, ok := cmd().(CreateMsg)
		if !ok || create.Kind != want || create.Dir != "/home/user/dev/widget" {
			t.Errorf("row %d: got %+v, want a %v create for the directory", row, cmd(), want)
		}
	}

	// The first store is below the create rows, and still opens as a store.
	m.selectedRow = 2
	_, cmd := m.HandleKey(testui.Press("enter"))
	if open, ok := cmd().(OpenMsg); !ok || open.Entry.Name != "alpha" {
		t.Errorf("the first store below the create rows: got %+v, want it opened", cmd())
	}
}

// Withdrawing the offer — a store now exists for the directory — removes the
// rows, and a selection that sat on one lands back inside the list.
func TestWithdrawingTheCreateOfferKeepsTheSelectionOnARow(t *testing.T) {
	t.Parallel()

	m := newModel(t, &fakes.FakeStoreCatalog{Entries: entries("alpha")})
	m.SetSize(100, 24)
	m.SetCreateTarget("/home/user/dev/widget")
	run(t, m, m.Init())
	m.HandleKey(testui.Press("down"))
	m.HandleKey(testui.Press("down")) // on alpha, the third row

	m.SetCreateTarget("")

	if strings.Contains(ansi.ReplaceAllString(m.View(mode.ShellState{}), ""), "Create a") {
		t.Error("the create rows are still drawn after the offer was withdrawn")
	}
	if _, ok := m.SelectedEntry(); !ok {
		t.Error("the selection fell off the list when the create rows went away")
	}
}

package app

// Creating a store from the picker: when it is offered, what the form asks,
// and what happens when creation succeeds or fails.

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/config"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/mode"
	storepickermode "github.com/hk9890/task-manager-ui/internal/mode/storepicker"
	"github.com/hk9890/task-manager-ui/internal/repository/nostore"
	"github.com/hk9890/task-manager-ui/internal/storecatalog"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
	testui "github.com/hk9890/task-manager-ui/internal/testing/ui"
	"github.com/hk9890/task-manager-ui/internal/ui/modal"
	"github.com/hk9890/task-manager-ui/internal/ui/toaster"
)

const storelessDir = "/home/user/dev/widget"

type storelessStart struct {
	m       Model
	catalog *fakes.FakeStoreCatalog
}

// newStorelessStart is a start in a directory with no store, where the picker
// offers to create one. The catalog hands back a store with one issue for any
// create, so a successful create shows on the board.
func newStorelessStart(t *testing.T) storelessStart {
	t.Helper()

	created := fakes.NewTracked()
	seedReady(created, "wdg-1", "Widget store issue", "task", 1)
	catalog := &fakes.FakeStoreCatalog{
		Entries: []storecatalog.Entry{
			{Name: "bravo", ProjectPath: "/home/user/dev/bravo", StorePath: "/stores/bravo", Health: storecatalog.HealthOK},
		},
		Created: storecatalog.Opened{
			Repo: created, Name: "widget", ProjectPath: t.TempDir(), StorePath: storelessDir + "/.tasks",
		},
	}

	services, err := core.NewServices(nostore.New(), config.Default(), t.TempDir())
	if err != nil {
		t.Fatalf("NewServices: %v", err)
	}
	services.StoreCatalog = catalog

	m := mustNewModelWithOptions(t, services, RuntimeOptions{Startup: core.Startup{
		UnresolvedStore: "No task-manager store for " + storelessDir,
		StorelessDir:    storelessDir,
	}})
	m = applyMessages(t, m, runBatch(m.Init()))
	return storelessStart{m: m, catalog: catalog}
}

// openForm moves down rows and presses Enter on a create row, stepping the
// flow by hand: the form's modal schedules a repeating cursor tick, so draining
// its commands the way press does never returns (docs/TESTING.md).
func openForm(t *testing.T, m Model, rows int) Model {
	t.Helper()
	for i := 0; i < rows; i++ {
		m = press(t, m, "down")
	}
	next, cmd := m.Update(testui.Press("enter"))
	m = next.(Model)
	if cmd == nil {
		t.Fatal("Enter on a create row produced no command")
	}
	create, ok := cmd().(storepickermode.CreateMsg)
	if !ok {
		t.Fatal("Enter on a create row did not ask to create a store")
	}
	next, _ = m.Update(create) // the form's Init: the cursor tick, left unrun
	return next.(Model)
}

func submit(t *testing.T, m Model, values map[string]string) Model {
	t.Helper()
	next, cmd := m.Update(modal.SubmitMsg{Values: values})
	return applyMessages(t, next.(Model), runBatch(cmd))
}

func TestStorelessStartOffersToCreateAStoreThere(t *testing.T) {
	s := newStorelessStart(t)

	view := testui.Plain(testui.View(s.m))
	for _, want := range []string{"Create a local store", "Create a central store", storelessDir, "bravo"} {
		if !strings.Contains(view, want) {
			t.Errorf("expected %q on the picker:\n%s", want, view)
		}
	}
}

// With a store resolved there is nothing to create; with an unregistered
// --store-name the working directory may have a store of its own. Neither
// offers creation.
func TestCreationIsNotOfferedWithoutAStorelessDirectory(t *testing.T) {
	cases := map[string]RuntimeOptions{
		"store resolved":          {},
		"unregistered store name": {UnresolvedStore: `No central store is registered as "nope"`},
	}
	for name, runtime := range cases {
		t.Run(name, func(t *testing.T) {
			services, err := core.NewServices(fakes.NewTracked(), config.Default(), t.TempDir())
			if err != nil {
				t.Fatalf("NewServices: %v", err)
			}
			services.StoreCatalog = &fakes.FakeStoreCatalog{}

			m := mustNewModelWithOptions(t, services, runtime)
			m = applyMessages(t, m, runBatch(m.Init()))
			if m.active != mode.StorePicker {
				m = press(t, m, "alt+s")
			}

			if strings.Contains(testui.Plain(testui.View(m)), "Create a") {
				t.Errorf("creation offered where it must not be:\n%s", testui.Plain(testui.View(m)))
			}
		})
	}
}

func TestCreatingALocalStoreOpensIt(t *testing.T) {
	s := newStorelessStart(t)

	m := openForm(t, s.m, 0) // the first row: create a local store
	if !m.showActionModal {
		t.Fatal("Enter on the create row did not open the form")
	}
	form := testui.Plain(testui.View(m))
	if !strings.Contains(form, "Create Local Store") || !strings.Contains(form, "pfx") {
		t.Errorf("expected the local-store form with the derived prefix prefilled:\n%s", form)
	}

	m = submit(t, m, map[string]string{"prefix": "wdg"})

	creates := s.catalog.Creates()
	if len(creates) != 1 || creates[0].Central || creates[0].Dir != storelessDir || creates[0].Prefix != "wdg" {
		t.Fatalf("creates: got %+v, want one local store in %s with prefix wdg", creates, storelessDir)
	}
	if m.showActionModal {
		t.Error("the form is still open after the store was created")
	}
	if m.active != mode.Board {
		t.Fatalf("active mode after creating: got %q, want the new store's board", m.active)
	}
	if !strings.Contains(testui.Plain(testui.View(m)), "Widget store issue") {
		t.Errorf("the board does not show the created store:\n%s", testui.Plain(testui.View(m)))
	}

	// The directory has a store now; the picker stops offering to create one.
	m = press(t, m, "alt+s")
	if strings.Contains(testui.Plain(testui.View(m)), "Create a") {
		t.Errorf("creation is still offered after the store was created:\n%s", testui.Plain(testui.View(m)))
	}
}

// The request travels as a Cmd, so the help key can open the overlay before it
// arrives. A form under the help overlay takes every key the operator presses
// to close the overlay, Enter on its create button included.
func TestACreateRequestUnderTheHelpOverlayOpensNoForm(t *testing.T) {
	s := newStorelessStart(t)

	m := s.m
	m.showHelp = true
	next, _ := m.Update(storepickermode.CreateMsg{Kind: core.LocalStore, Dir: storelessDir})
	m = next.(Model)

	if m.showActionModal || m.storeForm.kind != 0 {
		t.Errorf("a store form opened under the help overlay (open = %v, kind = %v)", m.showActionModal, m.storeForm.kind)
	}
}

func TestCreatingACentralStoreSendsItsName(t *testing.T) {
	s := newStorelessStart(t)

	m := openForm(t, s.m, 1) // the second row: create a central store
	form := testui.Plain(testui.View(m))
	if !strings.Contains(form, "Create Central Store") || !strings.Contains(form, "widget") || !strings.Contains(form, "pfx") {
		t.Errorf("expected the central-store form with the directory name and derived prefix prefilled:\n%s", form)
	}

	submit(t, m, map[string]string{"name": "widget-tracker", "prefix": "wdg"})

	creates := s.catalog.Creates()
	if len(creates) != 1 || !creates[0].Central || creates[0].Name != "widget-tracker" || creates[0].Dir != storelessDir {
		t.Fatalf("creates: got %+v, want one central store widget-tracker for %s", creates, storelessDir)
	}
}

// A rejected create — a name already taken — keeps the form open with what was
// typed, and says why. Retyping a form to fix one field is the cost this avoids.
func TestAFailedCreateKeepsTheFormOpen(t *testing.T) {
	s := newStorelessStart(t)
	s.catalog.CreateErr = errors.New(`central store "widget" already exists`)

	m := openForm(t, s.m, 1)
	m = submit(t, m, map[string]string{"name": "widget", "prefix": "wdg"})

	if !m.showActionModal || m.storeForm.kind != core.CentralStore {
		t.Fatal("the form closed after a failed create")
	}
	if m.storeForm.submit != 0 {
		t.Error("the form is stuck in its creating state after the failure arrived")
	}
	if !strings.Contains(testui.Plain(testui.View(m)), "already exists") {
		t.Errorf("expected the form to name the collision:\n%s", testui.Plain(testui.View(m)))
	}
	if m.active != mode.StorePicker {
		t.Errorf("active mode: got %q, want the picker", m.active)
	}
	// The same form, with what it held, not a fresh one.
	if form := testui.Plain(testui.View(m)); !strings.Contains(form, "Create Central Store") || !strings.Contains(form, "widget") {
		t.Errorf("the form lost its inputs after the failure:\n%s", form)
	}
}

// A failed create that lands after its form was cancelled is a toast. It
// draws no refusal in a form opened since, and it does not end the submit of
// that form, which is still in flight.
func TestAFailedCreateAfterACancelIsAToast(t *testing.T) {
	for _, reopen := range []bool{false, true} {
		s := newStorelessStart(t)
		s.catalog.CreateErr = errors.New(`central store "widget" already exists`)

		m := openForm(t, s.m, 1)
		m.toast = m.toast.Hide() // the start's "no store" toast, not the one under test
		next, cmd := m.Update(modal.SubmitMsg{Values: map[string]string{"name": "widget", "prefix": "wdg"}})
		late := runBatch(cmd) // the create ran; its result has not landed yet
		next, _ = next.(Model).Update(modal.CancelMsg{})
		m = next.(Model)
		if reopen {
			m = openForm(t, m, 0)
			next, _ = m.Update(modal.SubmitMsg{Values: map[string]string{"name": "gadget", "prefix": "gdg"}}) // left in flight
			m = next.(Model)
		}

		m = applyMessages(t, m, late)

		if !m.toast.Visible() || !strings.Contains(m.toast.View(), "already exists") {
			t.Errorf("reopen=%v: the late failure is not a toast: %q", reopen, m.toast.View())
		}
		if !reopen {
			if m.showActionModal {
				t.Errorf("the late failure opened the action modal")
			}
			continue
		}
		if !m.showActionModal || m.storeForm.kind == 0 {
			t.Fatal("the late failure closed the form opened after the cancel")
		}
		if strings.Contains(m.actionModal.View(), "already exists") {
			t.Errorf("the late failure is drawn as a refusal of the form opened after the cancel:\n%s", m.actionModal.View())
		}
		if m.storeForm.submit == 0 {
			t.Error("the late failure ended the submit of the form opened after the cancel")
		}
	}
}

// A refusal is drawn in the form, wrapped, so its reason is read in full at
// 80 columns. Cut on one toast line, the reason was lost after the prefix.
func TestARefusedCreateShowsTheWholeReasonInTheForm(t *testing.T) {
	s := newStorelessStart(t)
	s.catalog.CreateErr = errors.New(`failed to create a local store: invalid prefix "BAD PREFIX!!": must match ^[a-z][a-z0-9]*$`)
	next, _ := s.m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	m := openForm(t, next.(Model), 0)
	m.toast = m.toast.Hide() // the start's "no store" toast, not the refusal under test
	m = submit(t, m, map[string]string{"prefix": "BAD PREFIX!!"})

	if m.toast.Visible() {
		t.Errorf("the refusal raised a toast, which cuts it at the box: %q", m.toast.View())
	}
	view := testui.Plain(testui.View(m))
	for _, want := range []string{`invalid prefix "BAD PREFIX!!":`, "^[a-z][a-z0-9]*$"} {
		if !strings.Contains(view, want) {
			t.Errorf("expected %q in the form:\n%s", want, view)
		}
	}
}

// The form over the picker, in both shapes. Width is fixed because it decides
// where the modal lands over the picker behind it.
func TestStoreFormGoldens(t *testing.T) {
	for _, tc := range []struct {
		rows   int
		golden string
	}{
		{0, "store_form_local_w100.golden"},
		{1, "store_form_central_w100.golden"},
	} {
		t.Run(tc.golden, func(t *testing.T) {
			s := newStorelessStart(t)
			next, _ := s.m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
			m := openForm(t, next.(Model), tc.rows)
			m.toast = m.toast.Hide() // the start's "no store" toast, not the form under test

			testui.AssertMatchesGoldenNormalized(t, []byte(testui.View(m)), tc.golden)
		})
	}
}

// A long refusal takes at most a few lines, and on a short screen only the
// lines the form leaves free: the Create and Cancel row stays drawn, and the
// form is not clipped. The refusal keeps a line down to the height where the
// form gives up its blank line and then its message for it. Below that the
// form cannot draw its buttons and the refusal beside them, and the refusal
// is a toast over the form.
func TestARefusalLeavesTheButtonsDrawn(t *testing.T) {
	long := errors.New(strings.Repeat("refused ", 80))
	for _, tc := range []struct {
		name      string
		rows      int
		values    map[string]string
		minInForm int
	}{
		{"local", 0, map[string]string{"prefix": "wdg"}, 13},
		{"central", 1, map[string]string{"name": "widget", "prefix": "wdg"}, 17},
	} {
		for height := 8; height <= 24; height++ {
			s := newStorelessStart(t)
			s.catalog.CreateErr = long
			next, _ := s.m.Update(tea.WindowSizeMsg{Width: 80, Height: height})
			m := openForm(t, next.(Model), tc.rows)
			m.toast = m.toast.Hide() // the start's "no store" toast, not the form under test
			m = submit(t, m, tc.values)

			view := testui.Plain(testui.View(m))
			refused := len(regexp.MustCompile(`(?m)^.*refused.*$`).FindAllString(view, -1))
			if height < tc.minInForm {
				if !m.toast.Visible() || refused == 0 {
					t.Errorf("%s form at 80x%d: too short for the refusal and the buttons, and the refusal is not a toast on the screen:\n%s", tc.name, height, view)
				}
				continue
			}
			if m.toast.Visible() {
				t.Errorf("%s form at 80x%d: the refusal raised a toast: %q", tc.name, height, m.toast.View())
			}
			if refused == 0 {
				t.Errorf("%s form at 80x%d: the refusal is not drawn:\n%s", tc.name, height, view)
			}
			if !regexp.MustCompile(`Create +Cancel`).MatchString(view) {
				t.Errorf("%s form at 80x%d: the buttons are not drawn:\n%s", tc.name, height, view)
			}
			if strings.Contains(view, "more lines") {
				t.Errorf("%s form at 80x%d: the form is clipped:\n%s", tc.name, height, view)
			}
			if refused > 4 {
				t.Errorf("%s form at 80x%d: the refusal takes %d lines, want 4 at most", tc.name, height, refused)
			}
		}
	}
}

func TestARefusalOnAShortScreenGolden(t *testing.T) {
	s := newStorelessStart(t)
	s.catalog.CreateErr = errors.New(strings.Repeat("refused ", 80))
	next, _ := s.m.Update(tea.WindowSizeMsg{Width: 80, Height: 16})
	m := openForm(t, next.(Model), 0)
	m.toast = m.toast.Hide() // the start's "no store" toast, not the form under test
	m = submit(t, m, map[string]string{"prefix": "wdg"})

	testui.AssertMatchesGoldenNormalized(t, []byte(testui.View(m)), "store_form_local_refused_w80_h16.golden")
}

// A submit clears the last refusal, so a reason the next check no longer
// gives does not stand in the form beside the one it does give.
func TestASubmitClearsTheLastRefusal(t *testing.T) {
	s := newStorelessStart(t)
	s.catalog.CreateErr = errors.New(`failed to create a local store: invalid prefix "BAD PREFIX!!"`)

	m := openForm(t, s.m, 0)
	m = submit(t, m, map[string]string{"prefix": "BAD PREFIX!!"})
	if !strings.Contains(testui.Plain(testui.View(m)), "invalid prefix") {
		t.Fatalf("fixture: the refusal is not drawn:\n%s", testui.Plain(testui.View(m)))
	}

	m = submit(t, m, map[string]string{"prefix": ""})
	view := testui.Plain(testui.View(m))
	if strings.Contains(view, "invalid prefix") {
		t.Errorf("the refusal of the last submit is still drawn:\n%s", view)
	}
	if !strings.Contains(view, "Enter an ID prefix") {
		t.Errorf("expected the form to ask for a prefix:\n%s", view)
	}
}

// Every refusal of the form is drawn in the form: a toast under a tall form is
// hidden by it.
func TestAnEmptyPrefixIsRejectedBeforeCreating(t *testing.T) {
	s := newStorelessStart(t)

	m := openForm(t, s.m, 0)
	m.toast = m.toast.Hide() // the start's "no store" toast, not the refusal under test
	m = submit(t, m, map[string]string{"prefix": "   "})

	if got := s.catalog.Creates(); len(got) != 0 {
		t.Errorf("an empty prefix reached the catalog: %+v", got)
	}
	if !m.showActionModal {
		t.Error("the form closed on a rejected prefix")
	}
	if m.toast.Visible() {
		t.Errorf("the refusal raised a toast: %q", m.toast.View())
	}
	if !strings.Contains(testui.Plain(testui.View(m)), "Enter an ID prefix for the new store") {
		t.Errorf("expected the form to ask for a prefix:\n%s", testui.Plain(testui.View(m)))
	}
}

// A toast's dismiss timer fires while the form's overlay is up. Swallowed
// there, the toast stays on screen after the form is closed, with no key left
// to clear it.
func TestAToastUnderTheFormStillDismisses(t *testing.T) {
	s := newStorelessStart(t)

	m := openForm(t, s.m, 0)
	if !m.toast.Visible() {
		t.Fatal("fixture: the start raised no toast")
	}

	next, _ := m.Update(toaster.DismissMsg{Seq: m.toast.Seq()})
	m = next.(Model)
	if m.toast.Visible() {
		t.Errorf("the form's overlay swallowed the toast's dismiss timer; still showing %q", m.toast.View())
	}
	if !m.showActionModal {
		t.Error("the dismiss timer closed the form")
	}
}

func TestAnEmptyCentralNameIsRejectedBeforeCreating(t *testing.T) {
	s := newStorelessStart(t)

	m := openForm(t, s.m, 1)
	m.toast = m.toast.Hide() // the start's "no store" toast, not the refusal under test
	m = submit(t, m, map[string]string{"name": "", "prefix": "wdg"})

	if got := s.catalog.Creates(); len(got) != 0 {
		t.Errorf("an empty name reached the catalog: %+v", got)
	}
	if !m.showActionModal {
		t.Error("the form closed on a rejected name")
	}
	if m.toast.Visible() {
		t.Errorf("the refusal raised a toast: %q", m.toast.View())
	}
	if !strings.Contains(testui.Plain(testui.View(m)), "Enter a name for the central store") {
		t.Errorf("expected the form to ask for a name:\n%s", testui.Plain(testui.View(m)))
	}
}

// A second submit while the first create is still running must not start a
// second one: it could only fail on the store the first just made.
func TestASecondSubmitWhileCreatingIsIgnored(t *testing.T) {
	s := newStorelessStart(t)

	m := openForm(t, s.m, 0)
	next, first := m.Update(modal.SubmitMsg{Values: map[string]string{"prefix": "wdg"}})
	m = next.(Model)
	_, second := m.Update(modal.SubmitMsg{Values: map[string]string{"prefix": "wdg"}})

	if second != nil {
		runBatch(second)
	}
	runBatch(first)
	if got := s.catalog.Creates(); len(got) != 1 {
		t.Errorf("the catalog was asked to create %d stores, want 1", len(got))
	}
}

// The created store arrives while its form is still open. An open overlay
// swallows messages that are not the shell's own, so this one must be exempt.
func TestTheCreatedStoreIsNotSwallowedByItsOwnForm(t *testing.T) {
	s := newStorelessStart(t)

	m := openForm(t, s.m, 0)
	next, cmd := m.Update(modal.SubmitMsg{Values: map[string]string{"prefix": "wdg"}})
	m = next.(Model)
	if !m.showActionModal {
		t.Fatal("fixture: the form must still be open while the store is created")
	}

	var created tea.Msg
	for _, msg := range runBatch(cmd) {
		if _, ok := msg.(storeCreatedMsg); ok {
			created = msg
		}
	}
	if created == nil {
		t.Fatal("submitting the form produced no storeCreatedMsg")
	}

	next, _ = m.Update(created)
	if next.(Model).showActionModal {
		t.Error("the form's overlay swallowed the created store")
	}
}

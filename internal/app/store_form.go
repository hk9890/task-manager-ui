package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/displaytext"
	storepickermode "github.com/hk9890/task-manager-ui/internal/mode/storepicker"
	"github.com/hk9890/task-manager-ui/internal/storecatalog"
	"github.com/hk9890/task-manager-ui/internal/ui/modal"
	"github.com/hk9890/task-manager-ui/internal/ui/toaster"
)

// storeForm is the create-a-store form while it is open. It rides the shell's
// action-modal slot, so it inherits that overlay's rendering, key capture and
// refresh suppression; kind is what tells a submit apart from the comment
// delete question's.
type storeForm struct {
	kind storepickermode.StoreKind // zero when no store form is open
	dir  string

	// submit is the submit whose store is being created, zero while none
	// is. The form stays open until creation succeeds, so a rejected name or
	// prefix is corrected in place instead of retyped, and a second submit
	// meanwhile is ignored. A form opened after a cancel starts at zero, so
	// the result of the cancelled submit is told apart from its own.
	submit int
}

func (m *Model) openStoreForm(kind storepickermode.StoreKind, dir string) tea.Cmd {
	prefix := ""
	if m.services.StoreCatalog != nil {
		prefix = m.services.StoreCatalog.DerivePrefix(dir)
	}

	// The form draws the directory and prefills the name from it; storeForm.dir
	// keeps the raw path the store is created in.
	shown := displaytext.OneLine(dir)

	cfg := modal.Config{ConfirmText: "Create", MinWidth: 72}
	switch kind {
	case storepickermode.LocalStore:
		cfg.Title = "Create Local Store"
		cfg.Message = "Creates a .tasks store in\n" + shown
		cfg.Inputs = []modal.InputConfig{
			{Key: "prefix", Label: "ID prefix", Value: prefix},
		}
	case storepickermode.CentralStore:
		cfg.Title = "Create Central Store"
		cfg.Message = "Registers a central store for\n" + shown
		cfg.Inputs = []modal.InputConfig{
			{Key: "name", Label: "Name", Value: displaytext.OneLine(filepath.Base(dir))},
			{Key: "prefix", Label: "ID prefix", Value: prefix},
		}
	}

	m.storeForm = storeForm{kind: kind, dir: dir}
	m.actionModal = modal.NewWithKeys(cfg, modal.BindingsFromConfig(m.keys))
	m.actionModal.SetSize(m.width, m.height)
	m.showActionModal = true
	return m.actionModal.Init()
}

// submitStoreForm validates the form and starts creating the store. The form
// stays open either way; storeCreatedMsg closes it on success. Every refusal
// is drawn in the form, and a submit clears the last one, so a stale reason
// never stands beside the next.
func (m *Model) submitStoreForm(values map[string]string) tea.Cmd {
	if m.storeForm.submit != 0 {
		return nil
	}
	m.actionModal.SetRefusal("")

	name := strings.TrimSpace(values["name"])
	prefix := strings.TrimSpace(values["prefix"])
	if m.storeForm.kind == storepickermode.CentralStore && name == "" {
		return m.refuseStoreForm("Enter a name for the central store", toaster.StyleWarn)
	}
	if prefix == "" {
		return m.refuseStoreForm("Enter an ID prefix for the new store", toaster.StyleWarn)
	}

	m.storeSubmits++
	m.storeForm.submit = m.storeSubmits
	return createStoreCmd(m.appCtx, m.services.StoreCatalog, m.storeForm.submit, m.storeForm.kind, m.storeForm.dir, name, prefix)
}

// refuseStoreForm draws a refusal in the form. A screen too short for the
// refusal beside the Create and Cancel row shows it as a toast instead, drawn
// over the form.
func (m *Model) refuseStoreForm(text string, style toaster.Style) tea.Cmd {
	m.actionModal.SetRefusal(text)
	if m.actionModal.RefusalDrawn() {
		return nil
	}
	return m.showToast(text, style)
}

// createStoreCmd creates a store. Like openStoreCmd it is not scoped: it
// decides which store is active rather than working inside one.
func createStoreCmd(ctx context.Context, catalog storecatalog.Catalog, submit int, kind storepickermode.StoreKind, dir, name, prefix string) tea.Cmd {
	return func() tea.Msg {
		if catalog == nil {
			return storeCreatedMsg{submit: submit, dir: dir, err: errors.New("no store catalog is configured for this session")}
		}
		var (
			opened storecatalog.Opened
			err    error
		)
		if kind == storepickermode.CentralStore {
			opened, err = catalog.CreateCentral(ctx, dir, name, prefix)
		} else {
			opened, err = catalog.CreateLocal(ctx, dir, prefix)
		}
		return storeCreatedMsg{submit: submit, dir: dir, opened: opened, err: err}
	}
}

// handleStoreCreated ends a submit of the store form. A result that comes
// after the form that submitted was cancelled leaves the modal alone, whatever
// it now shows, and a failure is a toast.
func (m *Model) handleStoreCreated(msg storeCreatedMsg) tea.Cmd {
	submitter := m.showActionModal && m.storeForm.kind != 0 && m.storeForm.submit == msg.submit
	if msg.err != nil {
		m.logger().Error("failed to create task-manager store", "dir", msg.dir, "error", msg.err.Error())
		if !submitter {
			return m.showToast("Failed to create store: "+msg.err.Error(), toaster.StyleError)
		}
		m.storeForm.submit = 0
		return m.refuseStoreForm(displaytext.OneLine(msg.err.Error()), toaster.StyleError)
	}

	if submitter {
		m.showActionModal = false
		m.storeForm = storeForm{}
	}
	// The working directory has a store now; offering to create another would
	// only fail on the one just made.
	m.storePicker.SetCreateTarget("")
	return m.switchStore(msg.opened)
}

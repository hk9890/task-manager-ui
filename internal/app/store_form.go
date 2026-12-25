package app

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/storecatalog"
	"github.com/hk9890/task-manager-ui/internal/ui/modal"
	"github.com/hk9890/task-manager-ui/internal/ui/toaster"
)

// storeForm is the create-a-store form while it is open. It rides the shell's
// action-modal slot, so it inherits that overlay's rendering, key capture and
// refresh suppression; kind is what tells a submit apart from the comment
// delete question's.
type storeForm struct {
	kind core.StoreKind // zero when no store form is open
	dir  string

	// submit is the submit whose store is being created, zero while none
	// is. The form stays open until creation succeeds, so a rejected name or
	// prefix is corrected in place instead of retyped, and a second submit
	// meanwhile is ignored. A form opened after a cancel starts at zero, so
	// the result of the cancelled submit is told apart from its own.
	submit int
}

func (m *Model) openStoreForm(kind core.StoreKind, dir string) tea.Cmd {
	proposed := core.ProposeStore(m.services.StoreCatalog, kind, dir)

	// The form draws the directory; storeForm.dir keeps the raw path the store
	// is created in.
	shown := displaytext.OneLine(dir)

	cfg := modal.Config{ConfirmText: "Create", MinWidth: 72}
	switch kind {
	case core.LocalStore:
		cfg.Title = "Create Local Store"
		cfg.Message = "Creates a .tasks store in\n" + shown
		cfg.Inputs = []modal.InputConfig{
			{Key: "prefix", Label: "ID prefix", Value: proposed.Prefix},
		}
	case core.CentralStore:
		cfg.Title = "Create Central Store"
		cfg.Message = "Registers a central store for\n" + shown
		cfg.Inputs = []modal.InputConfig{
			{Key: "name", Label: "Name", Value: proposed.Name},
			{Key: "prefix", Label: "ID prefix", Value: proposed.Prefix},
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

	store := core.NewStore{Kind: m.storeForm.kind, Dir: m.storeForm.dir, Name: values["name"], Prefix: values["prefix"]}
	if refusal := store.Refusal(); refusal != "" {
		return m.refuseStoreForm(refusal, toaster.StyleWarn)
	}

	m.storeSubmits++
	m.storeForm.submit = m.storeSubmits
	return createStoreCmd(m.appCtx, m.services.StoreCatalog, m.storeForm.submit, store)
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
func createStoreCmd(ctx context.Context, catalog storecatalog.Catalog, submit int, store core.NewStore) tea.Cmd {
	return func() tea.Msg {
		opened, err := core.CreateStore(ctx, catalog, store)
		return storeCreatedMsg{submit: submit, dir: store.Dir, opened: opened, err: err}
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

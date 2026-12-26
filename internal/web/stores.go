package web

import (
	"context"
	"net/http"
	"path/filepath"
	"time"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/storecatalog"
)

var storesTemplate = pageTemplate("stores.html")

type storesView struct {
	// Problem is why no store is open, nil when one is.
	Problem   *problemView
	BesideTUI bool
	// ListError is why the stores could not be listed, empty when they were.
	ListError string
	Stores    []storeView
	// LocalNote says that the list has no local store.
	LocalNote bool
	// Sync is the sync state of this machine, empty when it has none.
	Sync string
	// Create is the forms for the directory that the start found without a
	// store.
	Create []createStoreView
}

type storeView struct {
	// Key is the registry name as it is, and Name the text to draw.
	Key    string
	Name   string
	Path   string
	Active bool
	// Refusal is why the store cannot be opened, empty when it can.
	Refusal string
}

type createStoreView struct {
	Kind    string
	Central bool
	Dir     string
	Name    string
	Prefix  string
	Refusal string
}

func (s *Server) serveStores(w http.ResponseWriter, r *http.Request) {
	// With no store open, the search field in the head is led here too, also
	// from the help.
	if isHtmxRequest(r) && !isRegionRequest(r) {
		w.Header().Set(historyHeader(r, "/stores"), "/stores")
	}
	store := storeOf(r.Context())
	entries, sync, err := s.listStores(store.services.StoreCatalog)
	const record, failure = "failed to list central task-manager stores", "The stores could not be listed"
	// The whole page is drawn without the list too: with no store open every
	// page leads here, and a local store needs no list to be created.
	fatal := err
	if !isRegionRequest(r) {
		fatal = nil
	}
	if s.writeReadError(w, r, fatal, record, failure) {
		return
	}

	view := storesView{BesideTUI: s.opts.BesideTUI, LocalNote: store.fromLocal || (err == nil && len(entries) == 0), Sync: sync}
	if err != nil {
		s.log.Warn(record, "error", err.Error())
		view.ListError = failure + ": " + displaytext.Lines(err.Error())
	}
	if !store.isOpen() {
		problem := noStoreProblem(store.startup)
		view.Problem = &problem
	}
	for _, entry := range entries {
		view.Stores = append(view.Stores, storeView{
			Key:     entry.Name,
			Name:    displaytext.OneLine(entry.Name),
			Path:    entry.ProjectPath,
			Active:  isActive(store.services, entry.StorePath),
			Refusal: displaytext.Lines(core.StoreRefusal(entry)),
		})
	}
	if dir := store.startup.StorelessDir; dir != "" {
		for _, name := range []string{"local", "central"} {
			proposed := core.ProposeStore(store.services.StoreCatalog, storeKinds[name], dir)
			view.Create = append(view.Create, newCreateStoreView(name, proposed, ""))
		}
	}
	s.writePage(w, r, http.StatusOK, storesTemplate, "Stores", "/stores", view)
}

// listStores is the central stores and the sync line. A failed list reads no
// sync state. A sync state that cannot be read gives no line and is only
// logged: the list does not depend on it.
func (s *Server) listStores(catalog storecatalog.Catalog) (entries []storecatalog.Entry, sync string, err error) {
	entries, err = core.ListStores(s.ctx, catalog)
	if err != nil {
		return nil, "", err
	}
	status, err := catalog.SyncStatus(s.ctx)
	if err != nil {
		s.log.Warn("failed to read this machine's sync state", "error", err.Error())
		return entries, "", nil
	}
	return entries, syncText(status), nil
}

func syncText(status storecatalog.SyncStatus) string {
	if !status.SetUp {
		return ""
	}
	state := "Not synced yet"
	switch {
	case status.Running:
		state = "Sync running"
	case !status.LastSync.IsZero():
		state = "Last sync " + timeText(status.LastSync.Local())
	}
	return state + " · " + status.Branch
}

func isActive(services core.Services, storePath string) bool {
	return storePath != "" && storePath == services.ActiveStorePath
}

// isLocal reports whether the open store is the .tasks directory of a project.
func isLocal(services core.Services) bool {
	return filepath.Base(services.ActiveStorePath) == ".tasks"
}

func noStoreProblem(startup core.Startup) problemView {
	if title, text := startup.Problem(nil); title != "" {
		return problemView{Title: title, Text: text}
	}
	return problemView{Title: "No store is open", Text: displaytext.Lines(startup.UnresolvedStore)}
}

// storeKinds is the kinds of store that the forms create, by the value they
// post.
var storeKinds = map[string]core.StoreKind{"local": core.LocalStore, "central": core.CentralStore}

func newCreateStoreView(kind string, n core.NewStore, refusal string) createStoreView {
	return createStoreView{
		Kind:    kind,
		Central: n.Kind == core.CentralStore,
		Dir:     displaytext.OneLine(n.Dir),
		Name:    n.Name,
		Prefix:  n.Prefix,
		Refusal: refusal,
	}
}

func (s *Server) serveOpenStore(w http.ResponseWriter, r *http.Request) {
	name := r.PostFormValue("name")
	opened, err := core.OpenStore(s.ctx, storeOf(r.Context()).services.StoreCatalog, name)
	if err != nil {
		s.log.Error("failed to open task-manager store", "store", name, "error", err.Error())
		s.refuse(w, r, displaytext.OneLine("Failed to open store "+name+": "+err.Error()))
		return
	}
	s.switchStore(w, r, opened, storeOf(r.Context()).startup.StorelessDir)
}

func (s *Server) serveCreateStore(w http.ResponseWriter, r *http.Request) {
	store := storeOf(r.Context())
	kind := r.PostFormValue("kind")
	n := core.NewStore{
		Kind:   storeKinds[kind],
		Dir:    store.startup.StorelessDir,
		Name:   r.PostFormValue("name"),
		Prefix: r.PostFormValue("prefix"),
	}
	if n.Kind == 0 || n.Dir == "" {
		http.NotFound(w, r)
		return
	}
	refusal := n.Refusal()
	if refusal == "" {
		opened, err := core.CreateStore(s.ctx, store.services.StoreCatalog, n)
		if err == nil {
			// The directory has a store now, so no form offers another one.
			s.switchStore(w, r, opened, "")
			return
		}
		s.log.Error("failed to create task-manager store", "dir", n.Dir, "error", err.Error())
		refusal = displaytext.OneLine(err.Error())
	}
	s.write(w, http.StatusUnprocessableEntity, storesTemplate, "create", newCreateStoreView(kind, n, refusal), true)
}

// switchStore makes opened the store of every page and leads to its board. A
// store that is open already stays as it is. storelessDir is the directory
// that still has no store.
func (s *Server) switchStore(w http.ResponseWriter, r *http.Request, opened storecatalog.Opened, storelessDir string) {
	ctx, leave := context.WithCancel(s.ctx)
	// The watch starts before a page can read the store, or a change between
	// the two is missed.
	changes := s.watch(ctx, opened.Repo)

	var next openStore
	var failure error
	switched := false
	current := s.finish(w, r, func() {
		if isActive(s.store.services, opened.StorePath) {
			return
		}
		services, err := s.store.services.ForStore(opened)
		if err != nil {
			failure = err
			return
		}
		s.store.leave()
		s.setStore(ctx, leave, services, core.Startup{StorelessDir: storelessDir})
		s.refreshDue = time.Time{}
		s.feed.publish(topicStore, s.store.number)
		s.addNotice(notice{Text: "Opened store " + displaytext.OneLine(opened.Name), Success: true})
		next, switched = s.store, true
	})
	if !switched {
		leave()
	}
	if !current {
		return
	}
	if failure != nil {
		s.log.Error("failed to switch task-manager store", "store", opened.Name, "error", failure.Error())
		s.refuse(w, r, displaytext.OneLine("Failed to open store "+opened.Name+": "+failure.Error()))
		return
	}
	if switched {
		s.log.Info("switched task-manager store", "store", opened.Name, "store_path", opened.StorePath, "project_path", opened.ProjectPath)
		s.followStore(next, changes)
		s.pollAgents()
		s.endShownSuccesses()
	}
	w.Header().Set("HX-Redirect", "/board")
	w.WriteHeader(http.StatusNoContent)
}

package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/storecatalog"
)

var errNoStoreCatalog = errors.New("no store catalog is configured for this session")

// StoreRefusal says why entry cannot be opened, "" when it can. The reason the
// store directory could not be read takes a line of its own.
func StoreRefusal(entry storecatalog.Entry) string {
	if entry.Health.Usable() {
		return ""
	}
	refusal := fmt.Sprintf("Store %s is %s and cannot be opened", entry.Name, entry.Health)
	if entry.Detail != "" {
		refusal += "\n" + entry.Detail
	}
	return refusal
}

// ListStores is the central stores of this machine.
func ListStores(ctx context.Context, catalog storecatalog.Catalog) ([]storecatalog.Entry, error) {
	if catalog == nil {
		return nil, errNoStoreCatalog
	}
	return catalog.Stores(ctx)
}

// OpenStore opens a central store by registry name.
func OpenStore(ctx context.Context, catalog storecatalog.Catalog, name string) (storecatalog.Opened, error) {
	if catalog == nil {
		return storecatalog.Opened{}, errNoStoreCatalog
	}
	return catalog.Open(ctx, name)
}

// StoreKind is the kind of store an interface offers to create.
type StoreKind int

const (
	// LocalStore is a .tasks directory inside the project.
	LocalStore StoreKind = iota + 1
	// CentralStore is a store under the central root, registered for the
	// project.
	CentralStore
)

// NewStore is a store to create: what the form that asks for it holds.
type NewStore struct {
	Kind StoreKind
	// Dir is the project directory, as the raw path the store is created for.
	Dir string
	// Name is the registry name of a central store; a local store has none.
	Name   string
	Prefix string
}

// ProposeStore is a new store of kind for dir with the default name and
// prefix. The name is one line of text to draw.
func ProposeStore(catalog storecatalog.Catalog, kind StoreKind, dir string) NewStore {
	proposed := NewStore{Kind: kind, Dir: dir}
	if kind == CentralStore {
		proposed.Name = displaytext.OneLine(filepath.Base(dir))
	}
	if catalog != nil {
		proposed.Prefix = catalog.DerivePrefix(dir)
	}
	return proposed
}

// Refusal says what is missing before the store can be created, "" when
// nothing is. The store has checks of its own, which CreateStore reports.
func (n NewStore) Refusal() string {
	if n.Kind == CentralStore && strings.TrimSpace(n.Name) == "" {
		return "Enter a name for the central store"
	}
	if strings.TrimSpace(n.Prefix) == "" {
		return "Enter an ID prefix for the new store"
	}
	return ""
}

// CreateStore creates n and opens it.
func CreateStore(ctx context.Context, catalog storecatalog.Catalog, n NewStore) (storecatalog.Opened, error) {
	if catalog == nil {
		return storecatalog.Opened{}, errNoStoreCatalog
	}
	name, prefix := strings.TrimSpace(n.Name), strings.TrimSpace(n.Prefix)
	if n.Kind == CentralStore {
		return catalog.CreateCentral(ctx, n.Dir, name, prefix)
	}
	return catalog.CreateLocal(ctx, n.Dir, prefix)
}

package core

import (
	"errors"

	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
)

// Startup is what the resolution of the store and the link found, and what an
// interface opens on because of it. The zero value opens the store the
// services hold.
type Startup struct {
	// UnresolvedStore is why startup found no store to open. Non-empty starts
	// the interface on the store list instead of a board, holds the operator
	// there until a store is open, and says why.
	UnresolvedStore string

	// StorelessDir is the working directory when no store resolved for it. The
	// store list offers to create a store there. Empty offers nothing — in
	// particular when --store-name named an unregistered store, since the
	// working directory may well have one of its own.
	StorelessDir string

	// OpenIssue is the ID of the issue link the app was started with. Once
	// the store passes its health check the interface opens Detail on it.
	OpenIssue string

	// OpenQuery is the filter of the query link the app was started with:
	// Expr, IncludeClosed, Sort, Reverse and Limit. Once the store passes its
	// health check the interface opens the store search on it.
	OpenQuery *domain.SearchIssuesQuery

	// LinkError is why the link the app was started with opened no store.
	// Non-empty starts the interface on the reason, and it reads no store.
	LinkError string
}

// Problem is the title and the text of the reason that nothing can run: the
// link opened no store, or health, the result of a repository health check or
// read, says that there is none. Both are empty when neither is so.
func (s Startup) Problem(health error) (title, text string) {
	switch {
	case s.LinkError != "":
		return "Cannot open the link", displaytext.Lines(s.LinkError)
	case StoreMissing(health):
		return "No task-manager store here", "No task-manager store resolved for this directory: no local .tasks store, and no central store registered for it.\n\nRun 'taskmgr init' to create one, use --cwd to point at a directory that has one, or use --store-name to open a central store by name ('taskmgr store list' shows them)."
	}
	return "", ""
}

// StoreMissing reports whether err, the result of a repository health check,
// says that there is no store: nothing can run on it. Every other failure is
// one the store may recover from, and the reads that follow show it.
func StoreMissing(err error) bool {
	var repoErr domain.RepositoryError
	return errors.As(err, &repoErr) && repoErr.Code == domain.ErrorCodeNoDatabaseFound
}

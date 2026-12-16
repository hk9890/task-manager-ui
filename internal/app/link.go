package app

import (
	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/mode"
)

// linkErrorTitle is the title of the startup-error screen for a link that
// opened no store.
const linkErrorTitle = "Cannot open the link"

// openStartupLink opens the surface the link the app was started with names:
// Detail on an issue, or the store search on a query. It runs once, after the
// store passed its health check; later checks open nothing.
//
// The operator may have left the Board for the picker, the configuration
// screen or another surface before the check answered. The link is then
// dropped: it does not take the screen from under them.
func (m *Model) openStartupLink() tea.Cmd {
	issueID, query := m.runtime.OpenIssue, m.runtime.OpenQuery
	m.runtime.OpenIssue, m.runtime.OpenQuery = "", nil
	if m.active != mode.Board {
		return nil
	}
	switch {
	case issueID != "":
		return m.drillInto(domain.IssueReference{ID: issueID})
	case query != nil:
		m.search.SetLink(*query)
		return m.openSearch()
	}
	return nil
}

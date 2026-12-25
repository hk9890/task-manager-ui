package app

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/ui/toaster"
)

// launchCmd starts a launcher, or refuses it with the reason when it would run
// in a project path that is gone.
func (m *Model) launchCmd(action string) tea.Cmd {
	issueContext, ok := m.selectedIssueContext()
	if !ok {
		return m.showToast("No selected issue for launcher", toaster.StyleWarn)
	}
	// Checked again at the press, not only when the store was bound: a project
	// restored while its store stays open must launch again without a switch,
	// and the footer follows from here on.
	m.projectRootMissing = core.ProjectRootMissing(m.services.ProjectRoot)
	if err := m.services.CheckLaunch(action); err != nil {
		// The reason leads and the path trails: a toast clips at terminal
		// width, and a project path is long enough to push the reason off it.
		return m.showToast(fmt.Sprintf("Launcher %q is off: %v", action, err), toaster.StyleWarn)
	}
	return launchActionCmd(m.ctx, m.services, action, issueContext)
}

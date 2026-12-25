package core

import (
	"context"
	"errors"
	"fmt"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

// AgentsAbsent is why no agent may be shown: no host, no project path to ask
// about, a root that is no project of the host, or pollErr, the error the
// last poll failed with, such as a host that is not installed; "" when
// nothing keeps the host from answering. rootMissing is ProjectRootMissing of
// the project path.
func (s Services) AgentsAbsent(rootMissing bool, pollErr error) string {
	switch {
	case s.Agents == nil:
		return "no agent host: agents are off"
	case s.ProjectRoot == "":
		return "the store has no project path to ask the agent host about"
	case rootMissing:
		return "the project path is not accessible: " + s.ProjectRoot
	case errors.Is(pollErr, agent.ErrNoProject):
		return s.ProjectRoot + " is no project of the agent host"
	case pollErr != nil:
		return "the agent host failed: " + pollErr.Error()
	}
	return ""
}

// AgentsOff says why no agent can start in the store's project: no host, no
// project path, or a path that is not accessible; "" when one can.
// rootMissing is ProjectRootMissing of the project path.
func (s Services) AgentsOff(rootMissing bool) string {
	switch {
	case s.Agents == nil:
		return "No agent host: agents are off"
	case s.ProjectRoot == "":
		return "Agents are off: the store has no project path"
	case rootMissing:
		return "Agents are off: project path not accessible: " + s.ProjectRoot
	}
	return ""
}

// ResumeAgent reopens the conversation session in the project at root and
// brings its agent to the front. It returns the agent it opened also when
// only the focus failed.
func ResumeAgent(ctx context.Context, host agent.Host, root, session string) (agent.Agent, error) {
	resumed, err := host.Resume(ctx, root, session)
	if err == nil {
		err = host.Focus(ctx, resumed)
	}
	return resumed, err
}

// CloseAgent closes a, and then unlinks it from the issues in repo
// (UnlinkAgent). closeErr is set when the close failed, and nothing is
// unlinked then; unlinkErr when an unlink after the close failed.
func CloseAgent(ctx context.Context, host agent.Host, repo repository.Repository, a agent.Agent, force bool) (unlinked []string, closeErr, unlinkErr error) {
	if err := host.Close(ctx, a, force); err != nil {
		return nil, err, nil
	}
	unlinked, unlinkErr = UnlinkAgent(ctx, repo, a.Session)
	return unlinked, nil, unlinkErr
}

// LinkAgent puts the link label of session on the issues ids. An issue that
// fails does not stop the others.
func LinkAgent(ctx context.Context, repo repository.Repository, session string, ids []string) error {
	label, err := agent.LinkLabel(session)
	if err != nil {
		return err
	}
	var errs []error
	for _, id := range ids {
		if err := repo.UpdateIssue(ctx, id, domain.UpdateIssueInput{AddLabels: []string{label}}); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

// UnlinkAgent removes the link label of session from the open issues that
// carry it, and returns the IDs of the issues it was removed from. The store
// refuses every change to a closed issue, so a closed one keeps its label.
func UnlinkAgent(ctx context.Context, repo repository.Repository, session string) ([]string, error) {
	label, err := agent.LinkLabel(session)
	if err != nil {
		// No issue carries a label the store refuses: the agent was never linked.
		return nil, nil
	}
	page, err := repo.Search(ctx, domain.SearchIssuesQuery{Labels: []string{label}})
	if err != nil {
		return nil, err
	}
	var unlinked []string
	for _, result := range page.Results {
		id := result.Issue.ID
		if err := repo.UpdateIssue(ctx, id, domain.UpdateIssueInput{RemoveLabels: []string{label}}); err != nil {
			return unlinked, fmt.Errorf("%s: %w", id, err)
		}
		unlinked = append(unlinked, id)
	}
	return unlinked, nil
}

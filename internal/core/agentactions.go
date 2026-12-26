package core

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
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

// AgentResumed is how a resume ended: what ApplyResume records.
type AgentResumed struct {
	// Gone is the agent that the operator resumed, and Agent the one that the
	// host opened on its session, zero when it opened none.
	Gone, Agent agent.Agent
	Err         error
}

// ResumeAgent reopens the conversation of gone in the project at root and
// brings its agent to the front.
func ResumeAgent(ctx context.Context, host agent.Host, root string, gone agent.Agent) AgentResumed {
	resumed, err := host.Resume(ctx, root, gone.Session)
	if err == nil {
		err = host.Focus(ctx, resumed)
	}
	return AgentResumed{Gone: gone, Agent: resumed, Err: err}
}

// ApplyResume ends the resume that AgentState.BeginResume recorded. An agent that
// the host opened is live, also when only the focus failed. open says that the
// interface still shows the store the resume began in.
func ApplyResume(agents *AgentState, r AgentResumed, open bool) []FollowUp {
	title := displaytext.OneLine(r.Gone.Title())
	agents.endResume(r.Gone.Session)
	var work []FollowUp
	if open && (r.Err == nil || r.Agent.Ref != "") {
		work = agents.opened(r.Agent)
	}
	if r.Err != nil {
		return append(work, reportOn(nil, OutcomeFailed, fmt.Sprintf("Could not resume %s: %v", title, r.Err)))
	}
	return append(work, reportOn(nil, OutcomeDone, "Resumed "+title))
}

// AgentClosed is how a close ended: what ApplyClose records.
type AgentClosed struct {
	Agent agent.Agent
	// Err is set when the close failed, and nothing is unlinked then. UnlinkErr
	// is set when an unlink after the close failed.
	Err, UnlinkErr error
	// Unlinked is the issues that lost the link label of the agent.
	Unlinked []string
}

// CloseAgent closes a, and then unlinks it from the issues in repo
// (UnlinkAgent).
func CloseAgent(ctx context.Context, host agent.Host, repo repository.Repository, a agent.Agent, force bool) AgentClosed {
	if err := host.Close(ctx, a, force); err != nil {
		return AgentClosed{Agent: a, Err: err}
	}
	unlink := UnlinkAgent(ctx, repo, a)
	return AgentClosed{Agent: a, Unlinked: unlink.Unlinked, UnlinkErr: unlink.Err}
}

// ApplyClose takes a closed agent off the live ones. One that is closed and still
// linked is reported as a failure: its issue shows it gone. open says that the
// interface still shows the store the close began in.
func ApplyClose(logger *slog.Logger, agents *AgentState, c AgentClosed, open bool) []FollowUp {
	title := displaytext.OneLine(c.Agent.Title())
	if c.Err != nil {
		return []FollowUp{reportOn(nil, OutcomeFailed, fmt.Sprintf("Could not close %s: %v", title, c.Err))}
	}
	var work []FollowUp
	if open {
		work = showUnlink(c.Agent, c.Unlinked, c.UnlinkErr)
		agents.drop(c.Agent)
		work = append(work, FollowUp{Kind: FollowUpShowAgents})
		work = append(work, agents.pollAgain()...)
	}
	if c.UnlinkErr != nil {
		LogWriteFailure(logger, "", c.UnlinkErr)
		return append(work, reportOn(nil, OutcomeFailed, fmt.Sprintf("Closed %s, but could not unlink it from %v", title, c.UnlinkErr)))
	}
	return append(work, reportOn(nil, OutcomeDone, "Closed "+title))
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

// AgentUnlinked is how an unlink ended: what ApplyUnlink records.
type AgentUnlinked struct {
	Agent agent.Agent
	// Unlinked is the issues that lost the link label of the agent, and Err why
	// not each one did.
	Unlinked []string
	Err      error
}

// UnlinkAgent removes the link label of a from the open issues that carry it.
// The store refuses every change to a closed issue, so a closed one keeps its
// label.
func UnlinkAgent(ctx context.Context, repo repository.Repository, a agent.Agent) AgentUnlinked {
	unlinked, err := removeLinks(ctx, repo, a.Session)
	return AgentUnlinked{Agent: a, Unlinked: unlinked, Err: err}
}

// ApplyUnlink reports the unlink of a gone agent, which changes no live one. open
// says that the interface still shows the store the unlink began in.
func ApplyUnlink(logger *slog.Logger, u AgentUnlinked, open bool) []FollowUp {
	title := displaytext.OneLine(u.Agent.Title())
	var work []FollowUp
	if open {
		work = showUnlink(u.Agent, u.Unlinked, u.Err)
	}
	if u.Err != nil {
		LogWriteFailure(logger, "", u.Err)
		return append(work, reportOn(nil, OutcomeFailed, fmt.Sprintf("Could not unlink %s: %v", title, u.Err)))
	}
	return append(work, reportOn(nil, OutcomeDone, "Unlinked "+title))
}

// showUnlink brings on screen that the issues ids lost the link label of a. With
// err, another issue still carries it.
func showUnlink(a agent.Agent, ids []string, err error) []FollowUp {
	var work []FollowUp
	if len(ids) > 0 {
		work = append(work, FollowUp{Kind: FollowUpReload, IssueIDs: ids})
	}
	if err == nil {
		work = append(work, FollowUp{Kind: FollowUpDropLinks, Agent: a})
	}
	return work
}

// removeLinks removes the link label of session from the open issues, and
// returns the ones it was removed from.
func removeLinks(ctx context.Context, repo repository.Repository, session string) ([]string, error) {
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

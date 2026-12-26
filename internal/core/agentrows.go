package core

import (
	"context"
	"slices"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

// AgentRow is one agent of the Agents list. Issue is the issue it is linked
// to, nil for an agent that is linked to none.
type AgentRow struct {
	Agent agent.Agent
	Issue *domain.IssueSummary
}

// The titles of the two groups of AgentRows.
const (
	LinkedAgentsTitle   = "Linked"
	UnlinkedAgentsTitle = "Not linked"
)

// AgentLinkedIssues reads every issue that carries a link label, closed ones
// included.
func AgentLinkedIssues(ctx context.Context, repo repository.Repository) ([]domain.IssueSummary, error) {
	page, err := repo.Search(ctx, domain.SearchIssuesQuery{LabelContains: agent.LinkLabelPrefix, IncludeClosed: true})
	if err != nil {
		return nil, err
	}
	return issuesOf(page), nil
}

// WithoutDropped is issues without the link labels of the dropped sessions on
// the open ones: a read begun before the unlink still carries them. A session
// no open issue carries is no longer dropped, because the store's unlink has
// landed, and leaves the set.
func WithoutDropped(issues []domain.IssueSummary, dropped map[string]bool) []domain.IssueSummary {
	issues = slices.Clone(issues)
	for session := range dropped {
		label := agent.LinkLabelPrefix + session
		carried := false
		for i, issue := range issues {
			if issue.Status == domain.StatusClosed || !slices.Contains(issue.Labels, label) {
				continue
			}
			carried = true
			issues[i].Labels = slices.DeleteFunc(slices.Clone(issue.Labels), func(l string) bool { return l == label })
		}
		if !carried {
			delete(dropped, session)
		}
	}
	return issues
}

// AgentRows is the Agents list: first each agent linked to an issue, by the link
// labels of issues and the comments of commentLinks (agent.Link), then each
// live agent linked to none. Each group puts the agent that needs the
// operator most first (agent.ByNeed). withheld reports that a link label is neither drawn
// linked nor gone, because its issue changed after the poll of polledAt began.
func AgentRows(live []agent.Agent, liveKnown bool, polledAt time.Time, issues []domain.IssueSummary, commentLinks []CommentLink) (rows []AgentRow, withheld bool) {
	var bySession map[string]agent.Agent
	if liveKnown {
		bySession = make(map[string]agent.Agent, len(live))
		for _, a := range live {
			if a.Session != "" {
				bySession[a.Session] = a
			}
		}
	}
	targets := make([]domain.IssueSummary, 0, len(issues)+len(commentLinks))
	links := make([]agent.IssueLinks, 0, cap(targets))
	for _, issue := range issues {
		targets = append(targets, issue)
		links = append(links, agent.IssueLinks{Labels: issue.Labels, Closed: issue.Status == domain.StatusClosed, UpdatedAt: issue.UpdatedAt})
	}
	for _, link := range commentLinks {
		targets = append(targets, link.Issue)
		links = append(links, agent.IssueLinks{CommentSessions: link.Sessions})
	}
	seen := make(map[string]bool)
	linkedAgents, withheld := agent.Link(bySession, polledAt, links)
	for _, linked := range linkedAgents {
		seen[linked.Agent.Key()] = true
		issue := targets[linked.Issue]
		rows = append(rows, AgentRow{Agent: linked.Agent, Issue: &issue})
	}
	var unlinked []AgentRow
	for _, a := range live {
		if !seen[a.Key()] {
			unlinked = append(unlinked, AgentRow{Agent: a})
		}
	}
	slices.SortStableFunc(unlinked, func(x, y AgentRow) int { return agent.ByNeed(x.Agent, y.Agent) })
	return append(rows, unlinked...), withheld
}

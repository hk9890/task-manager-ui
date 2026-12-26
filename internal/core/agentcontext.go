package core

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
)

// ContextIssueLimit is the most issues of a query the agent gets.
const ContextIssueLimit = 20

// AgentContext is what an interface shows when the operator asks an agent:
// the interface fills it, and the context chips and the conversation follow
// from it.
type AgentContext struct {
	// Query is the text of the board's query, "" for none. QueryIssues is the
	// first open issues it leaves, at most ContextIssueLimit, and QueryTotal
	// how many it leaves in all.
	Query       string
	QueryIssues []domain.IssueSummary
	QueryTotal  int
	// Issue is the selected issue, nil for none, and LinkedAgents the agents
	// linked to it, in the order of agent.Linked.
	Issue        *domain.IssueDetail
	LinkedAgents []agent.Agent
	// Agent is the selected agent, nil for none.
	Agent *agent.Agent
	// SelectedText is the text the operator selected, without what the
	// interface draws around it. The agent gets it on one line.
	SelectedText string
	// WholeBoard says the context is the Board with no filter
	// (ConversationPrompt).
	WholeBoard bool
}

// ContextChip is one part of what the agent gets of the context: an issue,
// the issues a query leaves, or a selected text.
type ContextChip struct {
	Label    string
	IssueIDs []string
	Text     string
	// Issue marks the chip of the selected issue, and Closed that it is
	// closed: the store takes no link label on it.
	Issue  bool
	Closed bool
	// Sent marks a chip a prompt carried to the agent already.
	Sent bool
	// Key tells the chip from the others of its Chat.
	Key string
	// Agent is the key of the agent of an agent chip: two agents may share
	// a title.
	Agent string
}

// Chips is the context as chips: the selected agent, the open issues the
// query leaves, the selected issue and the selected text.
func (x AgentContext) Chips() []ContextChip {
	var chips []ContextChip
	if x.Agent != nil {
		chips = append(chips, ContextChip{Label: "agent " + displaytext.OneLine(x.Agent.Title()), Agent: x.Agent.Key()})
	}
	if len(x.QueryIssues) > 0 {
		ids := make([]string, 0, len(x.QueryIssues))
		for _, issue := range x.QueryIssues {
			ids = append(ids, issue.ID)
		}
		count := fmt.Sprintf("%d open issues", x.QueryTotal)
		if x.QueryTotal == 1 {
			count = "1 open issue"
		}
		if x.QueryTotal > len(ids) {
			count = fmt.Sprintf("%d of %d open issues", len(ids), x.QueryTotal)
		}
		chips = append(chips, ContextChip{Label: "query " + displaytext.OneLine(x.Query) + " · " + count, IssueIDs: ids})
	}
	if x.Issue != nil {
		issue := x.Issue.Summary
		chips = append(chips, ContextChip{Label: "issue " + displaytext.OneLine(issue.ID), IssueIDs: []string{issue.ID},
			Issue: true, Closed: issue.Status == domain.StatusClosed})
	}
	if text := strings.Join(strings.Fields(x.SelectedText), " "); text != "" {
		chips = append(chips, ContextChip{Label: fmt.Sprintf("selection · %d chars", utf8.RuneCountInString(text)), Text: text})
	}
	return chips
}

// ChipIssueIDs is the issues of the chips, each once, in chip order.
func ChipIssueIDs(chips []ContextChip) []string {
	var ids []string
	for _, chip := range chips {
		for _, id := range chip.IssueIDs {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
	}
	return ids
}

// LinkTargets is the issues a new agent is linked to: the selected issue for
// a question, every issue in the context for a prompt that may change them.
func LinkTargets(chips []ContextChip, mayChange bool) []string {
	var ids []string
	for _, chip := range chips {
		if (mayChange || chip.Issue) && !chip.Closed {
			ids = append(ids, chip.IssueIDs...)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

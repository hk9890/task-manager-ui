package core

import (
	"context"

	"github.com/hk9890/task-manager-ui/internal/dashboard"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

// SearchLimit is the most issues one store search returns. The total it
// returns with them says when the store holds more matches.
const SearchLimit = 100

// DashboardInputs is what the board composes its columns from, for a dashboard
// read with closedLimit as its limit of closed issues.
func DashboardInputs(data repository.DashboardData, closedLimit int) dashboard.Inputs {
	return dashboard.Inputs{
		Ready:         data.ReadyExplain.Ready,
		Blocked:       data.ReadyExplain.Blocked,
		StoredBlocked: data.Blocked,
		InProgress:    data.InProgress,
		Closed:        data.Closed,
		ClosedLimit:   closedLimit,
		ClosedTotal:   data.ClosedTotal,
	}
}

// ClosedPageInputs is what the Done column is composed from when page is the
// next page of closed issues after prior, the ones already loaded. The other
// columns of the result are empty.
func ClosedPageInputs(prior []domain.IssueSummary, page repository.DashboardData) dashboard.Inputs {
	return dashboard.Inputs{
		Closed:      page.Closed,
		ClosedTotal: page.ClosedTotal,
		PriorClosed: prior,
	}
}

// CommentLink is an In Progress issue and the sessions of the agents that
// commented on it: the agents it links without a link label.
type CommentLink struct {
	Issue    domain.IssueSummary
	Sessions []string
}

// CommentLinks is the issues of inProgress an agent commented on, in their
// order, each with the sessions of those agents. sessions holds them by issue
// ID (repository.DashboardData.InProgressSessions).
func CommentLinks(inProgress []domain.IssueSummary, sessions map[string][]string) []CommentLink {
	var links []CommentLink
	for _, issue := range inProgress {
		if commented := sessions[issue.ID]; len(commented) > 0 {
			links = append(links, CommentLink{Issue: issue, Sessions: commented})
		}
	}
	return links
}

// ListDocs reads every doc, the last changed first.
func ListDocs(ctx context.Context, repo repository.Repository) ([]domain.IssueSummary, error) {
	// Limit 0 means "no limit" in both backends: the doc set is small and the
	// list scrolls, so paging it would add state with nothing to show for it.
	// Docs deliberately span the closed history: a doc is reference material, and
	// closing one archives it rather than finishing work. The Search default is
	// open-only (see domain.SearchIssuesQuery.IncludeClosed), so this opts in.
	page, err := repo.Search(ctx, domain.SearchIssuesQuery{Types: []string{"doc"}, IncludeClosed: true})
	if err != nil {
		return nil, err
	}
	docs := issuesOf(page)
	domain.SortByLastChange(docs)
	return docs, nil
}

// SearchStore searches the store for text and returns at most SearchLimit
// issues, in the order of the store, and how many it holds in all. It reads
// the open issues, or all of them with includeClosed. link is the filter of
// the query link the search was opened on, nil for none: its Expr, Sort,
// Reverse and Limit apply under the text, and includeClosed alone is the scope.
func SearchStore(ctx context.Context, repo repository.Repository, text string, includeClosed bool, link *domain.SearchIssuesQuery) (issues []domain.IssueSummary, total int, err error) {
	query := domain.SearchIssuesQuery{
		Text:          text,
		IncludeClosed: includeClosed,
		Limit:         SearchLimit,
	}
	if link != nil {
		query.Expr, query.Sort, query.Reverse = link.Expr, link.Sort, link.Reverse
		if link.Limit > 0 {
			query.Limit = min(link.Limit, SearchLimit)
		}
	}
	page, err := repo.Search(ctx, query)
	if err != nil {
		return nil, 0, err
	}
	return issuesOf(page), page.Metadata.Total, nil
}

func issuesOf(page domain.SearchResultPage) []domain.IssueSummary {
	issues := make([]domain.IssueSummary, 0, len(page.Results))
	for _, result := range page.Results {
		issues = append(issues, result.Issue)
	}
	return issues
}

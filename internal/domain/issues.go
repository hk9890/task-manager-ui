package domain

import "time"

// StatusClosed is the status of a closed issue.
const StatusClosed = "closed"

// StatusInProgress is the status of an issue at work: the board's In
// Progress column.
const StatusInProgress = "in_progress"

// IssueSummary is the compact issue projection used in list and queue views.
type IssueSummary struct {
	ID        string
	Title     string
	Status    string
	Type      string
	Priority  int
	Assignee  string
	Labels    []string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// IssueReference identifies a related issue.
type IssueReference struct {
	ID       string
	Title    string
	Type     string
	Priority int
	Status   string
}

// ParentGroupBrowserContext is the normalized parent-group relationship
// projection used by the issue-details left browser panel.
type ParentGroupBrowserContext struct {
	Parent IssueReference
}

// IssueComment is a normalized issue comment representation.
type IssueComment struct {
	ID     string
	Author string
	// Agent and Session name the coding agent that wrote the comment and
	// that agent's session; both are empty for a comment a person wrote.
	Agent     string
	Session   string
	Body      string
	CreatedAt time.Time
}

// IssueDetail is the full issue read model for details and editing flows.
type IssueDetail struct {
	Summary            IssueSummary
	Creator            string
	Description        string
	Notes              string
	ClosedAt           time.Time
	CloseReason        string
	ParentGroupBrowser ParentGroupBrowserContext
	BlockedBy          []IssueReference
	Blocks             []IssueReference
	Related            []IssueReference
	// Children holds issues for which this issue is the parent
	// (dependency_type=parent-child in the dependents direction).
	Children []IssueReference
	// Comments are oldest first, in the order the store wrote them.
	Comments []IssueComment
}

// BlockedIssueView is the blocked-work projection used by blocked dashboards.
type BlockedIssueView struct {
	Issue     IssueSummary
	BlockedBy []IssueReference
}

// SearchResult is a single matched issue for search responses.
type SearchResult struct {
	Issue IssueSummary
}

// SearchResultMetadata carries operator-facing page metadata.
type SearchResultMetadata struct {
	// Total is every match in scope, before Offset and Limit cut the page.
	Total int
}

// SearchResultPage represents a paged search response from the repository.
type SearchResultPage struct {
	Results  []SearchResult
	Metadata SearchResultMetadata
}

package core

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/hk9890/task-manager-ui/internal/dashboard"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
	"github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

func issueIDs(issues []domain.IssueSummary) []string {
	ids := make([]string, len(issues))
	for i, issue := range issues {
		ids[i] = issue.ID
	}
	return ids
}

// Every doc is listed, a closed one too, the last changed first.
func TestListDocsOrdersEveryDocByLastChange(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	repo := memory.New()
	repo.Seed(memory.Issue{ID: "tm-1", Title: "Three days old", Type: "doc", Updated: now.Add(-72 * time.Hour)})
	repo.Seed(memory.Issue{ID: "tm-2", Title: "Fresh", Type: "doc", Status: "closed", Updated: now})
	repo.Seed(memory.Issue{ID: "tm-3", Title: "A month old", Type: "doc", Updated: now.Add(-720 * time.Hour)})
	repo.Seed(memory.Issue{ID: "tm-4", Title: "A task", Type: "task", Updated: now})

	docs, err := ListDocs(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := issueIDs(docs), []string{"tm-2", "tm-1", "tm-3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("docs = %v, want %v", got, want)
	}
}

// A search asks for SearchLimit issues at most. A link narrows it with its own
// expression, order and limit, and does not set the scope.
func TestSearchStoreAppliesTheLinkUnderTheText(t *testing.T) {
	t.Parallel()

	link := func(limit int) *domain.SearchIssuesQuery {
		return &domain.SearchIssuesQuery{Expr: `type == "bug"`, Sort: "updated", Reverse: true, Limit: limit, IncludeClosed: true, Text: "ignored"}
	}
	linked := func(limit int) domain.SearchIssuesQuery {
		return domain.SearchIssuesQuery{Text: "login", Expr: `type == "bug"`, Sort: "updated", Reverse: true, Limit: limit}
	}
	cases := map[string]struct {
		includeClosed bool
		link          *domain.SearchIssuesQuery
		want          domain.SearchIssuesQuery
	}{
		"no link":                      {false, nil, domain.SearchIssuesQuery{Text: "login", Limit: SearchLimit}},
		"no link, all issues":          {true, nil, domain.SearchIssuesQuery{Text: "login", IncludeClosed: true, Limit: SearchLimit}},
		"a link with no limit":         {false, link(0), linked(SearchLimit)},
		"a link with a lower limit":    {false, link(5), linked(5)},
		"a link with a limit too high": {false, link(SearchLimit + 1), linked(SearchLimit)},
	}
	for name, tc := range cases {
		repo := fakes.NewTracked()
		// The memory backend refuses the expression of a link, after the call is
		// recorded.
		if _, _, err := SearchStore(context.Background(), repo, "login", tc.includeClosed, tc.link); err != nil && tc.link == nil {
			t.Fatalf("%s: %v", name, err)
		}
		calls := repo.CallsFor(fakes.MethodSearch)
		if len(calls) != 1 || !reflect.DeepEqual(calls[0].Args, tc.want) {
			t.Errorf("%s: asked for %+v, want %+v", name, calls, tc.want)
		}
	}
}

func TestSearchStoreReturnsOnePageAndTheTotal(t *testing.T) {
	t.Parallel()

	repo := memory.New()
	for i := range SearchLimit + 5 {
		repo.Seed(memory.Issue{ID: fmt.Sprintf("tm-%03d", i), Title: "Work", Type: "task", Status: "open"})
	}
	issues, total, err := SearchStore(context.Background(), repo, "work", false, nil)
	if err != nil || len(issues) != SearchLimit || total != SearchLimit+5 {
		t.Errorf("got %d issues of %d, error %v; want %d of %d", len(issues), total, err, SearchLimit, SearchLimit+5)
	}
}

func TestTheListReadsReportAFailedRead(t *testing.T) {
	t.Parallel()

	want := errors.New("store locked")
	repo := fakes.NewErrorInjecting(memory.New())
	repo.SetError(fakes.MethodSearch, want)
	_, docsErr := ListDocs(context.Background(), repo)
	_, _, searchErr := SearchStore(context.Background(), repo, "", false, nil)
	_, linkedErr := AgentLinkedIssues(context.Background(), repo)
	for name, err := range map[string]error{"docs": docsErr, "search": searchErr, "agents": linkedErr} {
		if !errors.Is(err, want) {
			t.Errorf("%s: error = %v, want %v", name, err, want)
		}
	}
}

func TestDashboardInputsFillTheirColumns(t *testing.T) {
	t.Parallel()

	data := repository.DashboardData{
		ReadyExplain: domain.ReadyExplainResult{
			Ready:   []domain.IssueSummary{{ID: "ready"}},
			Blocked: []domain.BlockedIssueView{{Issue: domain.IssueSummary{ID: "waiting"}}},
		},
		Blocked:     []domain.IssueSummary{{ID: "blocked"}},
		InProgress:  []domain.IssueSummary{{ID: "active"}},
		Closed:      []domain.IssueSummary{{ID: "done-1"}},
		ClosedTotal: 2,
	}
	cols := dashboard.Compose(DashboardInputs(data, 1))
	for name, tc := range map[string]struct {
		got  dashboard.ColumnData
		want []string
	}{
		"Not Ready":   {cols.NotReady, []string{"blocked", "waiting"}},
		"Ready":       {cols.Ready, []string{"ready"}},
		"In Progress": {cols.InProgress, []string{"active"}},
		"Done":        {cols.Done, []string{"done-1"}},
	} {
		if got := issueIDs(tc.got.Issues); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s holds %v, want %v", name, got, tc.want)
		}
	}
	if cols.Done.Total != 2 || cols.Done.TotalIsExact {
		t.Errorf("Done counts %d, exact %v; want 2 with more to load", cols.Done.Total, cols.Done.TotalIsExact)
	}

	data.Closed = []domain.IssueSummary{{ID: "done-2"}}
	next := dashboard.Compose(ClosedPageInputs(cols.Done.Issues, data))
	if got, want := issueIDs(next.Done.Issues), []string{"done-1", "done-2"}; !reflect.DeepEqual(got, want) || !next.Done.TotalIsExact {
		t.Errorf("Done after the next page holds %v, exact %v; want %v and exact", got, next.Done.TotalIsExact, want)
	}
}

func TestCommentLinksKeepTheOrderAndLeaveOutAnIssueWithNoComment(t *testing.T) {
	t.Parallel()

	inProgress := []domain.IssueSummary{{ID: "tm-3"}, {ID: "tm-1"}, {ID: "tm-2"}}
	sessions := map[string][]string{"tm-2": {"s-2"}, "tm-3": {"s-3", "s-3b"}, "tm-9": {"s-9"}}
	want := []CommentLink{
		{Issue: inProgress[0], Sessions: []string{"s-3", "s-3b"}},
		{Issue: inProgress[2], Sessions: []string{"s-2"}},
	}
	if got := CommentLinks(inProgress, sessions); !reflect.DeepEqual(got, want) {
		t.Errorf("links = %+v, want %+v", got, want)
	}
}

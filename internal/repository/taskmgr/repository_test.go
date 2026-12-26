package taskmgr

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hk9890/task-manager/sdk/tasks"

	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

func ptr[T any](v T) *T { return &v }

func newTestRepo(t *testing.T, opts ...tasks.Option) (*Repository, *tasks.Store) {
	t.Helper()
	t.Setenv("TASKMGR_HOME", t.TempDir()) // keep the developer's global packages out of the store
	store, err := tasks.Init(t.TempDir(), "tm", opts...)
	if err != nil {
		t.Fatalf("tasks.Init: %v", err)
	}
	return New(store, WithAuthor("tester")), store
}

func mustCreate(t *testing.T, r *Repository, in domain.CreateIssueInput) string {
	t.Helper()
	res, err := r.CreateIssue(context.Background(), in)
	if err != nil {
		t.Fatalf("CreateIssue(%q): %v", in.Title, err)
	}
	return res.IssueID
}

func TestCreateAndIssue(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()

	id := mustCreate(t, r, domain.CreateIssueInput{
		Title: "First task", Description: "body text",
		Type: "bug", Priority: ptr(1), Assignee: "ada", Labels: []string{"area:x"},
	})

	d, err := r.Issue(ctx, id)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if d.Summary.Title != "First task" || d.Summary.Type != "bug" || d.Summary.Priority != 1 {
		t.Errorf("summary mismatch: %+v", d.Summary)
	}
	if d.Summary.Assignee != "ada" {
		t.Errorf("assignee = %q, want ada", d.Summary.Assignee)
	}
	if d.Creator != "tester" {
		t.Errorf("creator = %q, want tester", d.Creator)
	}
	if d.Description != "body text" {
		t.Errorf("description = %q", d.Description)
	}
	if len(d.Summary.Labels) != 1 || d.Summary.Labels[0] != "area:x" {
		t.Errorf("labels = %v", d.Summary.Labels)
	}
}

func TestIssueNotFound(t *testing.T) {
	r, _ := newTestRepo(t)
	_, err := r.Issue(context.Background(), "tm-9999")
	if !errors.Is(err, repository.ErrIssueNotFound) {
		t.Fatalf("Issue unknown id: got %v, want ErrIssueNotFound", err)
	}
}

func TestWriteUnknownIDCommandFailed(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()
	missing := "tm-9999"

	cases := map[string]func() error{
		"UpdateIssue":   func() error { return r.UpdateIssue(ctx, missing, domain.UpdateIssueInput{Priority: ptr(1)}) },
		"CloseIssue":    func() error { return r.CloseIssue(ctx, missing, domain.CloseIssueInput{Reason: "x"}) },
		"AddComment":    func() error { return r.AddComment(ctx, missing, domain.AddCommentInput{Body: "hi"}) },
		"EditComment":   func() error { return r.EditComment(ctx, missing, "c", domain.EditCommentInput{Body: "hi"}) },
		"DeleteComment": func() error { return r.DeleteComment(ctx, missing, "c") },
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			err := fn()
			var re domain.RepositoryError
			if !errors.As(err, &re) {
				t.Fatalf("got %T (%v), want domain.RepositoryError", err, err)
			}
			if re.Code != domain.ErrorCodeCommandFailed {
				t.Errorf("code = %q, want command_failed", re.Code)
			}
		})
	}
}

func TestCreateEmptyTitleValidation(t *testing.T) {
	r, _ := newTestRepo(t)
	_, err := r.CreateIssue(context.Background(), domain.CreateIssueInput{Title: ""})
	var re domain.RepositoryError
	if !errors.As(err, &re) {
		t.Fatalf("got %T (%v), want domain.RepositoryError", err, err)
	}
	if re.Code != domain.ErrorCodeValidationFailed {
		t.Errorf("code = %q, want validation_failed", re.Code)
	}
}

func TestDashboardSections(t *testing.T) {
	r, store := newTestRepo(t)
	ctx := context.Background()

	idA := mustCreate(t, r, domain.CreateIssueInput{Title: "A open"})
	idB := mustCreate(t, r, domain.CreateIssueInput{Title: "B inprogress"})
	if err := r.UpdateIssue(ctx, idB, domain.UpdateIssueInput{Status: ptr("in_progress")}); err != nil {
		t.Fatalf("update B: %v", err)
	}
	idC := mustCreate(t, r, domain.CreateIssueInput{Title: "C blocked-status"})
	if err := r.UpdateIssue(ctx, idC, domain.UpdateIssueInput{Status: ptr("blocked")}); err != nil {
		t.Fatalf("update C: %v", err)
	}
	idG := mustCreate(t, r, domain.CreateIssueInput{Title: "G deferred"})
	if err := r.UpdateIssue(ctx, idG, domain.UpdateIssueInput{Status: ptr("deferred")}); err != nil {
		t.Fatalf("update G: %v", err)
	}
	idF := mustCreate(t, r, domain.CreateIssueInput{Title: "F closed"})
	if err := r.CloseIssue(ctx, idF, domain.CloseIssueInput{Reason: "done"}); err != nil {
		t.Fatalf("close F: %v", err)
	}
	// Dep-blocked: blocker open, dependent open but gated. Created via the SDK
	// because the Repository create surface does not carry dependency edges.
	blockerRes, err := store.Create(tasks.CreateInput{Title: "D blocker"})
	if err != nil {
		t.Fatalf("store.Create blocker: %v", err)
	}
	blocker := blockerRes.Issue
	depRes, err := store.Create(tasks.CreateInput{Title: "E dep", BlockedBy: []string{blocker.ID}})
	if err != nil {
		t.Fatalf("store.Create dep: %v", err)
	}
	dep := depRes.Issue

	dash, err := r.Dashboard(ctx, repository.DashboardOptions{})
	if err != nil {
		t.Fatalf("Dashboard: %v", err)
	}

	if !containsID(summaryIDs(dash.ReadyExplain.Ready), idA) {
		t.Errorf("ReadyExplain.Ready missing A: %v", summaryIDs(dash.ReadyExplain.Ready))
	}
	if !containsID(summaryIDs(dash.ReadyExplain.Ready), blocker.ID) {
		t.Errorf("ReadyExplain.Ready missing blocker D: %v", summaryIDs(dash.ReadyExplain.Ready))
	}
	if !containsID(summaryIDs(dash.InProgress), idB) {
		t.Errorf("InProgress missing B: %v", summaryIDs(dash.InProgress))
	}
	if !containsID(summaryIDs(dash.Blocked), idC) {
		t.Errorf("Blocked(status) missing C: %v", summaryIDs(dash.Blocked))
	}
	// A deferred issue (active, non-closed) must stay visible in the Not Ready set.
	if !containsID(summaryIDs(dash.Blocked), idG) {
		t.Errorf("Not Ready missing deferred G: %v", summaryIDs(dash.Blocked))
	}
	if !containsID(summaryIDs(dash.Closed), idF) {
		t.Errorf("Closed missing F: %v", summaryIDs(dash.Closed))
	}
	if dash.ClosedTotal != 1 {
		t.Errorf("ClosedTotal = %d, want 1", dash.ClosedTotal)
	}
	blockedIDs := make([]string, 0, len(dash.ReadyExplain.Blocked))
	for _, b := range dash.ReadyExplain.Blocked {
		blockedIDs = append(blockedIDs, b.Issue.ID)
	}
	if !containsID(blockedIDs, dep.ID) {
		t.Errorf("ReadyExplain.Blocked missing dep E: %v", blockedIDs)
	}
}

// TestDashboardSkipsTheSessionsOfAnUnreadableCommentStream pins that one
// broken comment sidecar drops that issue's sessions and fails nothing else.
func TestDashboardSkipsTheSessionsOfAnUnreadableCommentStream(t *testing.T) {
	r, store := newTestRepo(t)
	ctx := context.Background()

	var ids []string
	for _, title := range []string{"broken", "healthy"} {
		id := mustCreate(t, r, domain.CreateIssueInput{Title: title})
		if err := r.UpdateIssue(ctx, id, domain.UpdateIssueInput{Status: ptr("in_progress")}); err != nil {
			t.Fatalf("update %s: %v", title, err)
		}
		if _, err := store.AddComment(id, tasks.Actor{Name: "ada", Agent: "claude-code", Session: "s-" + title}, "note"); err != nil {
			t.Fatalf("AddComment %s: %v", title, err)
		}
		ids = append(ids, id)
	}
	broken, healthy := ids[0], ids[1]

	sidecars, err := filepath.Glob(filepath.Join(store.Dir(), "comments", broken+".*"))
	if err != nil || len(sidecars) != 1 {
		t.Fatalf("expected one comment sidecar for %s, got %v (%v)", broken, sidecars, err)
	}
	if err := os.WriteFile(sidecars[0], []byte("---\nid: [unclosed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Comments(broken); err == nil {
		t.Fatal("expected the broken sidecar to fail to read")
	}

	dash, err := r.Dashboard(ctx, repository.DashboardOptions{})
	if err != nil {
		t.Fatalf("Dashboard: %v", err)
	}
	if !containsID(summaryIDs(dash.InProgress), broken) {
		t.Errorf("InProgress missing the issue with the broken sidecar: %v", summaryIDs(dash.InProgress))
	}
	if _, ok := dash.InProgressSessions[broken]; ok {
		t.Errorf("InProgressSessions has an entry for the broken sidecar: %v", dash.InProgressSessions)
	}
	if got := dash.InProgressSessions[healthy]; !equalSlice(got, []string{"s-healthy"}) {
		t.Errorf("InProgressSessions[%s] = %v, want [s-healthy]", healthy, got)
	}
}

func TestSearch(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()

	hit := mustCreate(t, r, domain.CreateIssueInput{Title: "Widget redesign", Description: "more widget detail"})
	_ = mustCreate(t, r, domain.CreateIssueInput{Title: "Unrelated work"})

	page, err := r.Search(ctx, domain.SearchIssuesQuery{Text: "widget"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	ids := searchIDs(page.Results)
	if !containsID(ids, hit) {
		t.Errorf("expected hit %s in %v", hit, ids)
	}
	if len(page.Results) != 1 {
		t.Errorf("expected 1 result, got %d (%v)", len(page.Results), ids)
	}
	if page.Metadata.Total != len(page.Results) {
		t.Errorf("Total = %d, want %d for an unbounded query", page.Metadata.Total, len(page.Results))
	}
}

// TestSearchPaging pins the window a paged search returns and the total the
// search view counts its rows against, on the backend the shipped binary uses.
//
// Three matching issues make the boundary explicit: Limit 0 means unbounded,
// a window past the last match is cut there, and Total is every match
// whatever the window.
func TestSearchPaging(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()

	const matches = 3
	for _, title := range []string{"Widget alpha", "Widget beta", "Widget gamma"} {
		_ = mustCreate(t, r, domain.CreateIssueInput{Title: title})
	}

	cases := []struct {
		name        string
		limit       int
		offset      int
		wantResults int
	}{
		{"unbounded", 0, 0, matches},
		{"window shorter than the match set", 2, 0, 2},
		{"window exactly the match set", 3, 0, matches},
		{"window longer than the match set", 4, 0, matches},
		{"offset window ending at the last match", 2, 1, 2},
		{"offset window stopping one short", 1, 1, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page, err := r.Search(ctx, domain.SearchIssuesQuery{
				Text:   "widget",
				Limit:  tc.limit,
				Offset: tc.offset,
			})
			if err != nil {
				t.Fatalf("Search: %v", err)
			}
			if len(page.Results) != tc.wantResults {
				t.Errorf("Search(limit=%d offset=%d) returned %d results, want %d",
					tc.limit, tc.offset, len(page.Results), tc.wantResults)
			}
			if page.Metadata.Total != matches {
				t.Errorf("Total = %d, want every match in scope, %d (limit=%d offset=%d)",
					page.Metadata.Total, matches, tc.limit, tc.offset)
			}
		})
	}
}

// TestSearchAllWordsAndSemantics verifies the taskmgr backend matches free text
// with AND-of-words (TextAllWords): every whitespace-separated word must appear,
// order-independent and across fields — matching the task-manager CLI `search`.
func TestSearchAllWordsAndSemantics(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()

	// "redesign" is in the title, "chassis" only in the description: an
	// AND-of-words match must be able to span both fields.
	hit := mustCreate(t, r, domain.CreateIssueInput{Title: "Widget redesign", Description: "new chassis layout"})
	_ = mustCreate(t, r, domain.CreateIssueInput{Title: "Widget cleanup", Description: "tidy imports"})

	cases := []struct {
		name  string
		query string
		want  []string
	}{
		{"both words present", "widget redesign", []string{hit}},
		{"order independent", "redesign widget", []string{hit}},
		{"words span title and description", "widget chassis", []string{hit}},
		{"one word absent excludes all", "widget absent", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page, err := r.Search(ctx, domain.SearchIssuesQuery{Text: tc.query})
			if err != nil {
				t.Fatalf("Search(%q): %v", tc.query, err)
			}
			ids := searchIDs(page.Results)
			if len(ids) != len(tc.want) {
				t.Fatalf("Search(%q) = %v, want %v", tc.query, ids, tc.want)
			}
			for _, w := range tc.want {
				if !containsID(ids, w) {
					t.Errorf("Search(%q) = %v, missing %s", tc.query, ids, w)
				}
			}
		})
	}
}

func TestUpdateReopenLandsOnRequestedStatus(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()

	id := mustCreate(t, r, domain.CreateIssueInput{Title: "lifecycle"})
	if err := r.UpdateIssue(ctx, id, domain.UpdateIssueInput{Status: ptr("closed")}); err != nil {
		t.Fatalf("close via update: %v", err)
	}
	d, err := r.Issue(ctx, id)
	if err != nil {
		t.Fatalf("issue after close: %v", err)
	}
	if d.Summary.Status != "closed" {
		t.Fatalf("status after close-via-update = %q, want closed", d.Summary.Status)
	}
	// Reopen onto a non-default status: must land on in_progress, not open.
	if err := r.UpdateIssue(ctx, id, domain.UpdateIssueInput{Status: ptr("in_progress")}); err != nil {
		t.Fatalf("reopen via update: %v", err)
	}
	d, err = r.Issue(ctx, id)
	if err != nil {
		t.Fatalf("issue after reopen: %v", err)
	}
	if d.Summary.Status != "in_progress" {
		t.Errorf("status after reopen = %q, want in_progress", d.Summary.Status)
	}
}

func TestAddCommentAndCatalogs(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()

	id := mustCreate(t, r, domain.CreateIssueInput{Title: "with comment", Labels: []string{"area:db"}})
	if err := r.AddComment(ctx, id, domain.AddCommentInput{Body: "a note"}); err != nil {
		t.Fatalf("AddComment: %v", err)
	}
	d, err := r.Issue(ctx, id)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if len(d.Comments) != 1 || d.Comments[0].Body != "a note" || d.Comments[0].Author != "tester" {
		t.Errorf("comments = %+v", d.Comments)
	}

	cat, err := r.Catalogs(ctx)
	if err != nil {
		t.Fatalf("Catalogs: %v", err)
	}
	if len(cat.Statuses) != len(tasks.Statuses) {
		t.Errorf("statuses = %d, want %d", len(cat.Statuses), len(tasks.Statuses))
	}
	if len(cat.Types) != len(tasks.Types) {
		t.Errorf("types = %d, want %d", len(cat.Types), len(tasks.Types))
	}
	if !containsLabel(cat.Labels, "area:db") {
		t.Errorf("labels missing area:db: %+v", cat.Labels)
	}
}

func TestEditAndDeleteComment(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()

	id := mustCreate(t, r, domain.CreateIssueInput{Title: "with comment"})
	if err := r.AddComment(ctx, id, domain.AddCommentInput{Body: "a note"}); err != nil {
		t.Fatalf("AddComment: %v", err)
	}
	comments := func() []domain.IssueComment {
		t.Helper()
		d, err := r.Issue(ctx, id)
		if err != nil {
			t.Fatalf("Issue: %v", err)
		}
		return d.Comments
	}
	added := comments()[0]

	if err := r.EditComment(ctx, id, added.ID, domain.EditCommentInput{Body: "a better note"}); err != nil {
		t.Fatalf("EditComment: %v", err)
	}
	edited := comments()
	if len(edited) != 1 || edited[0].Body != "a better note" || edited[0].Author != "tester" {
		t.Fatalf("comments after edit = %+v", edited)
	}
	if edited[0].ID == added.ID {
		t.Errorf("comment ID after edit = %q, want a new ID", edited[0].ID)
	}

	if err := r.DeleteComment(ctx, id, edited[0].ID); err != nil {
		t.Fatalf("DeleteComment: %v", err)
	}
	if left := comments(); len(left) != 0 {
		t.Errorf("comments after delete = %+v, want none", left)
	}
}

// The editor sends the text field as typed, so a body that opens with a blank
// line must come back with it, through the add and the edit path alike.
func TestCommentBodyKeepsALeadingBlankLine(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()

	id := mustCreate(t, r, domain.CreateIssueInput{Title: "with comment"})
	if err := r.AddComment(ctx, id, domain.AddCommentInput{Body: "\nadded"}); err != nil {
		t.Fatalf("AddComment: %v", err)
	}
	d, err := r.Issue(ctx, id)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if len(d.Comments) != 1 || d.Comments[0].Body != "\nadded" {
		t.Fatalf("comments after add = %+v, want one with body %q", d.Comments, "\nadded")
	}

	if err := r.EditComment(ctx, id, d.Comments[0].ID, domain.EditCommentInput{Body: "\nedited"}); err != nil {
		t.Fatalf("EditComment: %v", err)
	}
	d, err = r.Issue(ctx, id)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if len(d.Comments) != 1 || d.Comments[0].Body != "\nedited" {
		t.Errorf("comments after edit = %+v, want one with body %q", d.Comments, "\nedited")
	}
}

func TestCommentWriteValidation(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()

	id := mustCreate(t, r, domain.CreateIssueInput{Title: "with comment"})
	if err := r.AddComment(ctx, id, domain.AddCommentInput{Body: "a note"}); err != nil {
		t.Fatalf("AddComment: %v", err)
	}
	d, err := r.Issue(ctx, id)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	commentID := d.Comments[0].ID

	cases := map[string]func() error{
		"AddComment empty body":         func() error { return r.AddComment(ctx, id, domain.AddCommentInput{Body: " \n"}) },
		"EditComment empty body":        func() error { return r.EditComment(ctx, id, commentID, domain.EditCommentInput{Body: " \n"}) },
		"EditComment unknown comment":   func() error { return r.EditComment(ctx, id, "nosuchid", domain.EditCommentInput{Body: "x"}) },
		"DeleteComment unknown comment": func() error { return r.DeleteComment(ctx, id, "nosuchid") },
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			var re domain.RepositoryError
			if err := fn(); !errors.As(err, &re) || re.Code != domain.ErrorCodeValidationFailed {
				t.Errorf("got %v, want validation_failed", err)
			}
		})
	}
}

// Every SDK enum value needs a description here, or the picker renders the value
// with a blank explanation. This fails when task-manager adds a type or status
// rather than letting the gap ship silently.
func TestCatalogDescriptionsCoverEverySDKValue(t *testing.T) {
	r, _ := newTestRepo(t)

	cat, err := r.Catalogs(context.Background())
	if err != nil {
		t.Fatalf("Catalogs: %v", err)
	}
	for _, s := range cat.Statuses {
		if s.Description == "" {
			t.Errorf("status %q has no description", s.Name)
		}
	}
	for _, ty := range cat.Types {
		if ty.Description == "" {
			t.Errorf("type %q has no description", ty.Name)
		}
	}
}

func TestContextCancellation(t *testing.T) {
	r, _ := newTestRepo(t)
	id := mustCreate(t, r, domain.CreateIssueInput{Title: "x"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	ops := map[string]func() error{
		"Dashboard":     func() error { _, e := r.Dashboard(ctx, repository.DashboardOptions{}); return e },
		"Issue":         func() error { _, e := r.Issue(ctx, id); return e },
		"Search":        func() error { _, e := r.Search(ctx, domain.SearchIssuesQuery{}); return e },
		"Catalogs":      func() error { _, e := r.Catalogs(ctx); return e },
		"HealthCheck":   func() error { return r.HealthCheck(ctx) },
		"CreateIssue":   func() error { _, e := r.CreateIssue(ctx, domain.CreateIssueInput{Title: "y"}); return e },
		"UpdateIssue":   func() error { return r.UpdateIssue(ctx, id, domain.UpdateIssueInput{Priority: ptr(1)}) },
		"CloseIssue":    func() error { return r.CloseIssue(ctx, id, domain.CloseIssueInput{}) },
		"AddComment":    func() error { return r.AddComment(ctx, id, domain.AddCommentInput{Body: "z"}) },
		"EditComment":   func() error { return r.EditComment(ctx, id, "c", domain.EditCommentInput{Body: "z"}) },
		"DeleteComment": func() error { return r.DeleteComment(ctx, id, "c") },
	}
	for name, fn := range ops {
		t.Run(name, func(t *testing.T) {
			if err := fn(); !errors.Is(err, context.Canceled) {
				t.Errorf("%s: got %v, want context.Canceled", name, err)
			}
		})
	}
}

func TestDashboardClosedPagingAndOrder(t *testing.T) {
	// Deterministic, strictly increasing clock so each close gets a distinct
	// time. The SDK takes a clock at construction only, so it goes to Init.
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var tick int
	clock := func() time.Time { tick++; return base.Add(time.Duration(tick) * time.Hour) }

	r, _ := newTestRepo(t, tasks.WithClock(clock))
	ctx := context.Background()

	a := mustCreate(t, r, domain.CreateIssueInput{Title: "alpha"})
	b := mustCreate(t, r, domain.CreateIssueInput{Title: "bravo"})
	c := mustCreate(t, r, domain.CreateIssueInput{Title: "charlie"})
	// Close in order a, b, c → c has the newest close time.
	for _, id := range []string{a, b, c} {
		if err := r.CloseIssue(ctx, id, domain.CloseIssueInput{Reason: "done"}); err != nil {
			t.Fatalf("close %s: %v", id, err)
		}
	}

	// Default window: newest-closed first.
	dash, err := r.Dashboard(ctx, repository.DashboardOptions{})
	if err != nil {
		t.Fatalf("Dashboard: %v", err)
	}
	if got := summaryIDs(dash.Closed); !equalSlice(got, []string{c, b, a}) {
		t.Errorf("Closed order = %v, want newest-first %v", got, []string{c, b, a})
	}
	if dash.ClosedTotal != 3 {
		t.Errorf("ClosedTotal = %d, want 3", dash.ClosedTotal)
	}

	// Limit 1 → only the newest; total still 3.
	dash, _ = r.Dashboard(ctx, repository.DashboardOptions{ClosedLimit: 1})
	if got := summaryIDs(dash.Closed); !equalSlice(got, []string{c}) {
		t.Errorf("ClosedLimit:1 = %v, want %v", got, []string{c})
	}
	if dash.ClosedTotal != 3 {
		t.Errorf("ClosedTotal with limit = %d, want 3", dash.ClosedTotal)
	}

	// Offset 1 → skip the newest.
	dash, _ = r.Dashboard(ctx, repository.DashboardOptions{ClosedOffset: 1})
	if got := summaryIDs(dash.Closed); !equalSlice(got, []string{b, a}) {
		t.Errorf("ClosedOffset:1 = %v, want %v", got, []string{b, a})
	}

	// Offset past the end → empty window, full total.
	dash, _ = r.Dashboard(ctx, repository.DashboardOptions{ClosedOffset: 5})
	if len(dash.Closed) != 0 {
		t.Errorf("ClosedOffset:5 window = %v, want empty", summaryIDs(dash.Closed))
	}
	if dash.ClosedTotal != 3 {
		t.Errorf("ClosedTotal beyond end = %d, want 3", dash.ClosedTotal)
	}
}

func TestCreateDefaultPriority(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()
	id := mustCreate(t, r, domain.CreateIssueInput{Title: "no priority"}) // Priority nil
	d, err := r.Issue(ctx, id)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if d.Summary.Priority != tasks.PriorityDefault {
		t.Errorf("default priority = %d, want PriorityDefault=%d", d.Summary.Priority, tasks.PriorityDefault)
	}
}

func TestSearchLabelMatchAll(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()
	both := mustCreate(t, r, domain.CreateIssueInput{Title: "both labels", Labels: []string{"x", "y"}})
	_ = mustCreate(t, r, domain.CreateIssueInput{Title: "one label", Labels: []string{"x"}})

	page, err := r.Search(ctx, domain.SearchIssuesQuery{Labels: []string{"x", "y"}})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if ids := searchIDs(page.Results); !equalSlice(ids, []string{both}) {
		t.Errorf("Labels[x,y] (AND) = %v, want only %v", ids, []string{both})
	}
}

func TestUpdateClosedFieldOnlyConflict(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()
	id := mustCreate(t, r, domain.CreateIssueInput{Title: "to close"})
	if err := r.CloseIssue(ctx, id, domain.CloseIssueInput{Reason: "done"}); err != nil {
		t.Fatalf("close: %v", err)
	}
	// A field-only update (no status change) on a closed issue is immutable.
	err := r.UpdateIssue(ctx, id, domain.UpdateIssueInput{Priority: ptr(0)})
	var re domain.RepositoryError
	if !errors.As(err, &re) || re.Code != domain.ErrorCodeConflict {
		t.Fatalf("field edit on closed issue: got %v, want conflict", err)
	}
}

func TestCreateWhitespaceTitleValidation(t *testing.T) {
	r, _ := newTestRepo(t)
	_, err := r.CreateIssue(context.Background(), domain.CreateIssueInput{Title: "   "})
	var re domain.RepositoryError
	if !errors.As(err, &re) || re.Code != domain.ErrorCodeValidationFailed {
		t.Fatalf("whitespace title: got %v, want validation_failed", err)
	}
}

func TestEmptyStoreNonNilSlices(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()

	dash, err := r.Dashboard(ctx, repository.DashboardOptions{})
	if err != nil {
		t.Fatalf("Dashboard: %v", err)
	}
	if dash.ReadyExplain.Ready == nil || dash.ReadyExplain.Blocked == nil ||
		dash.InProgress == nil || dash.Closed == nil || dash.Blocked == nil {
		t.Errorf("empty-store Dashboard has nil slice(s): %+v", dash)
	}
	if dash.ClosedTotal != 0 {
		t.Errorf("ClosedTotal = %d, want 0", dash.ClosedTotal)
	}

	page, err := r.Search(ctx, domain.SearchIssuesQuery{Text: "anything"})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if page.Results == nil {
		t.Errorf("empty-store Search.Results is nil, want non-nil")
	}
}

func TestSearchInvalidStatusFilter(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()
	mustCreate(t, r, domain.CreateIssueInput{Title: "open issue"})

	// Only-unknown status values must match nothing — not widen to all statuses.
	page, err := r.Search(ctx, domain.SearchIssuesQuery{Statuses: []string{"bogus"}})
	if err != nil {
		t.Fatalf("Search(all-invalid): %v", err)
	}
	if len(page.Results) != 0 {
		t.Errorf("all-invalid status filter returned %d results, want 0", len(page.Results))
	}

	// A mix keeps the valid values and drops the unknown one.
	page, err = r.Search(ctx, domain.SearchIssuesQuery{Statuses: []string{"open", "bogus"}})
	if err != nil {
		t.Fatalf("Search(mixed): %v", err)
	}
	if len(page.Results) != 1 {
		t.Errorf("[open,bogus] returned %d results, want 1", len(page.Results))
	}
}

// TestSearchScopeFollowsIncludeClosed pins that buildCriteria forwards the
// query's scope into Filter.IncludeClosed rather than hardcoding it: a
// default search returns open work only, and setting IncludeClosed reaches the
// closed history.
//
// This replaced an inverted pin (TestSearchDefaultStatusesIncludesClosed) that
// required closed issues in every default search. Hardcoding IncludeClosed:true
// made the search UI unusable against a real store, where closed issues
// outnumber open ones by orders of magnitude.
func TestSearchScopeFollowsIncludeClosed(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()

	openID := mustCreate(t, r, domain.CreateIssueInput{Title: "active widget"})
	closedID := mustCreate(t, r, domain.CreateIssueInput{Title: "archived widget"})
	if err := r.CloseIssue(ctx, closedID, domain.CloseIssueInput{Reason: "done"}); err != nil {
		t.Fatalf("CloseIssue: %v", err)
	}

	narrow, err := r.Search(ctx, domain.SearchIssuesQuery{Text: "widget"})
	if err != nil {
		t.Fatalf("Search(default): %v", err)
	}
	narrowIDs := searchIDs(narrow.Results)
	if !containsID(narrowIDs, openID) {
		t.Errorf("open issue %s missing from the default search; got %v", openID, narrowIDs)
	}
	if containsID(narrowIDs, closedID) {
		t.Errorf("closed issue %s present in the default search; got %v — buildCriteria must forward IncludeClosed, not hardcode it", closedID, narrowIDs)
	}

	wide, err := r.Search(ctx, domain.SearchIssuesQuery{Text: "widget", IncludeClosed: true})
	if err != nil {
		t.Fatalf("Search(IncludeClosed): %v", err)
	}
	wideIDs := searchIDs(wide.Results)
	if !containsID(wideIDs, openID) || !containsID(wideIDs, closedID) {
		t.Errorf("widened search missing an issue; got %v, want both %s and %s", wideIDs, openID, closedID)
	}
}

func TestSearchByDeferredStatus(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()
	id := mustCreate(t, r, domain.CreateIssueInput{Title: "postponed"})
	if err := r.UpdateIssue(ctx, id, domain.UpdateIssueInput{Status: ptr("deferred")}); err != nil {
		t.Fatalf("set deferred: %v", err)
	}
	_ = mustCreate(t, r, domain.CreateIssueInput{Title: "active"}) // open control

	// Regression for task-manager #21: filtering by the "deferred" status must
	// reach the query engine without a parse error (fixed in sdk v0.3.1).
	page, err := r.Search(ctx, domain.SearchIssuesQuery{Statuses: []string{"deferred"}})
	if err != nil {
		t.Fatalf("Search by deferred: %v", err)
	}
	if ids := searchIDs(page.Results); !equalSlice(ids, []string{id}) {
		t.Errorf("deferred filter = %v, want [%s]", ids, id)
	}
}

// -- helpers --

func summaryIDs(s []domain.IssueSummary) []string {
	out := make([]string, 0, len(s))
	for _, x := range s {
		out = append(out, x.ID)
	}
	return out
}

func searchIDs(s []domain.SearchResult) []string {
	out := make([]string, 0, len(s))
	for _, x := range s {
		out = append(out, x.Issue.ID)
	}
	return out
}

func equalSlice(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func containsID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func containsLabel(labels []domain.LabelOption, want string) bool {
	for _, l := range labels {
		if l.Name == want {
			return true
		}
	}
	return false
}

// TestSearchRunsTheExpressionAndOrderOfAQueryLink: the expression of a query
// link narrows the search as one term, so an || in it cannot widen the typed
// text, and the link's sort and reverse order the result.
func TestSearchRunsTheExpressionAndOrderOfAQueryLink(t *testing.T) {
	r, _ := newTestRepo(t)
	ctx := context.Background()
	p1, p3 := 1, 3

	crash := mustCreate(t, r, domain.CreateIssueInput{Title: "login crash", Type: "bug", Priority: &p1})
	slow := mustCreate(t, r, domain.CreateIssueInput{Title: "login slow", Type: "bug", Priority: &p3})
	_ = mustCreate(t, r, domain.CreateIssueInput{Title: "login docs", Type: "task"})

	page, err := r.Search(ctx, domain.SearchIssuesQuery{Text: "crash", Expr: `type == "bug" || type == "task"`})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if ids := searchIDs(page.Results); len(ids) != 1 || ids[0] != crash {
		t.Errorf("text and expression: got %v, want only %s", ids, crash)
	}

	page, err = r.Search(ctx, domain.SearchIssuesQuery{Expr: `type == "bug"`, Sort: "priority", Reverse: true})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if ids := searchIDs(page.Results); len(ids) != 2 || ids[0] != slow || ids[1] != crash {
		t.Errorf("sort priority reversed: got %v, want [%s %s]", ids, slow, crash)
	}
}

// A store that was moved or deleted while the app has it open says so on every
// call, a retried write included.
func TestEveryCallOnAGoneStoreSaysToOpenItAgain(t *testing.T) {
	r, store := newTestRepo(t)
	ctx := context.Background()
	id := mustCreate(t, r, domain.CreateIssueInput{Title: "First task"})
	if err := os.Rename(store.Dir(), store.Dir()+"-moved"); err != nil {
		t.Fatal(err)
	}

	const want = "store was moved or deleted; open it again"
	calls := map[string]struct {
		call func() error
		code domain.ErrorCode
	}{
		"create issue":   {func() error { _, err := r.CreateIssue(ctx, domain.CreateIssueInput{Title: "x"}); return err }, domain.ErrorCodeNoDatabaseFound},
		"update issue":   {func() error { return r.UpdateIssue(ctx, id, domain.UpdateIssueInput{Title: ptr("x")}) }, domain.ErrorCodeNoDatabaseFound},
		"close issue":    {func() error { return r.CloseIssue(ctx, id, domain.CloseIssueInput{}) }, domain.ErrorCodeNoDatabaseFound},
		"add comment":    {func() error { return r.AddComment(ctx, id, domain.AddCommentInput{Body: "x"}) }, domain.ErrorCodeNoDatabaseFound},
		"edit comment":   {func() error { return r.EditComment(ctx, id, "c", domain.EditCommentInput{Body: "x"}) }, domain.ErrorCodeNoDatabaseFound},
		"delete comment": {func() error { return r.DeleteComment(ctx, id, "c") }, domain.ErrorCodeNoDatabaseFound},
		"dashboard":      {func() error { _, err := r.Dashboard(ctx, repository.DashboardOptions{}); return err }, domain.ErrorCodeUnknown},
		"search":         {func() error { _, err := r.Search(ctx, domain.SearchIssuesQuery{Text: "x"}); return err }, domain.ErrorCodeUnknown},
		"issue":          {func() error { _, err := r.Issue(ctx, id); return err }, domain.ErrorCodeUnknown},
		"catalogs":       {func() error { _, err := r.Catalogs(ctx); return err }, domain.ErrorCodeUnknown},
		"health check":   {func() error { return r.HealthCheck(ctx) }, domain.ErrorCodeUnknown},
	}
	for op, c := range calls {
		var re domain.RepositoryError
		if err := c.call(); !errors.As(err, &re) || re.Error() != op+": "+want || re.Code != c.code || re.Cause == nil {
			t.Errorf("%s = %v (code %q), want %q with code %q and the cause", op, err, re.Code, op+": "+want, c.code)
		}
	}
}

// A copied issue file fails the read of the whole store, so the error must open
// with what to repair.
func TestAFileUnderAnotherNameIsNamedInTheReadError(t *testing.T) {
	r, store := newTestRepo(t)
	id := mustCreate(t, r, domain.CreateIssueInput{Title: "First task"})
	data, err := os.ReadFile(filepath.Join(store.Dir(), id+".md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store.Dir(), id+" (copy).md"), data, 0o644); err != nil {
		t.Fatal(err)
	}

	_, err = r.Dashboard(context.Background(), repository.DashboardOptions{})
	if err == nil || !strings.HasPrefix(err.Error(), "dashboard: parse "+id+" (copy).md: ") {
		t.Errorf("Dashboard = %v, want the error to open with the file", err)
	}
}

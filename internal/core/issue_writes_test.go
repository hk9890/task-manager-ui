package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/domain"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

const linkLabel = "agent-session:s-1"

// writeStore holds tm-1, an open task with a description, an assignee, a
// label and the link label of an agent.
func writeStore() *fakes.TrackedRepository {
	repo := fakes.NewTracked()
	repo.Memory.Seed(memoryrepo.Issue{
		ID: "tm-1", Title: "Task", Status: "open", Type: "task", Priority: 1,
		Assignee: "alice", Labels: []string{"ui", linkLabel}, Description: "body",
	})
	return repo
}

func stored(t *testing.T, repo *fakes.TrackedRepository) domain.IssueDetail {
	t.Helper()
	issue, err := repo.Memory.Issue(context.Background(), "tm-1")
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	return issue
}

func methods(repo *fakes.TrackedRepository) []fakes.Method {
	var out []fakes.Method
	for _, call := range repo.Calls() {
		out = append(out, call.Method)
	}
	return out
}

func TestCreateIssueTrimsTheOneLineFields(t *testing.T) {
	t.Parallel()

	repo := fakes.NewTracked()
	id, err := CreateIssue(context.Background(), repo, IssueValues{
		Title: " New ", Type: "bug", Priority: DefaultPriority, Assignee: " alice ", Labels: "ui, , docs", Text: "a\nb\n",
	})
	if err != nil || id == "" {
		t.Fatalf("CreateIssue = %q, %v", id, err)
	}
	input := repo.CallsFor(fakes.MethodCreateIssue)[0].Args.(domain.CreateIssueInput)
	if input.Title != "New" || input.Type != "bug" || *input.Priority != DefaultPriority || input.Assignee != "alice" ||
		!slices.Equal(input.Labels, []string{"ui", "docs"}) || input.Description != "a\nb\n" {
		t.Errorf("CreateIssue received %+v (priority %d)", input, *input.Priority)
	}
}

func TestSaveIssueWritesOnlyTheChangedFields(t *testing.T) {
	t.Parallel()

	repo := writeStore()
	before := ValuesOf(stored(t, repo))

	saved, err := SaveIssue(context.Background(), repo, "tm-1", before, before)
	if err != nil || saved != (IssueSave{}) || len(methods(repo)) != 0 {
		t.Fatalf("a save without a change = %+v, %v and called %v", saved, err, methods(repo))
	}

	// Another write lands while the form is open.
	other := "bob"
	if err := repo.Memory.UpdateIssue(context.Background(), "tm-1", domain.UpdateIssueInput{Assignee: &other}); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	after := before
	after.Title = "Renamed"
	saved, err = SaveIssue(context.Background(), repo, "tm-1", before, after)
	if err != nil || saved != (IssueSave{Wrote: true}) {
		t.Fatalf("SaveIssue = %+v, %v", saved, err)
	}
	if issue := stored(t, repo).Summary; issue.Title != "Renamed" || issue.Assignee != "bob" {
		t.Errorf("the store holds %+v, want the new title and the assignee of the other write", issue)
	}
}

// A form does not show the link label of an agent, and a save that changes
// the labels keeps it in the store.
func TestAFormHidesTheLinkLabelsAndASaveKeepsThem(t *testing.T) {
	t.Parallel()

	repo := writeStore()
	before := ValuesOf(stored(t, repo))
	if before.Labels != "ui" {
		t.Fatalf("the form shows the labels %q, want ui", before.Labels)
	}

	after := before
	after.Labels = "api"
	if _, err := SaveIssue(context.Background(), repo, "tm-1", before, after); err != nil {
		t.Fatalf("SaveIssue: %v", err)
	}
	if labels := slices.Sorted(slices.Values(stored(t, repo).Summary.Labels)); !slices.Equal(labels, []string{linkLabel, "api"}) {
		t.Errorf("the store holds the labels %v, want the link label and api", labels)
	}
}

func TestACloseWritesTheOtherFieldsFirst(t *testing.T) {
	t.Parallel()

	repo := writeStore()
	before := ValuesOf(stored(t, repo))
	after := before
	after.Title, after.Status, after.Reason = "Renamed", domain.StatusClosed, " shipped "

	saved, err := SaveIssue(context.Background(), repo, "tm-1", before, after)
	if err != nil || saved != (IssueSave{Wrote: true, Closed: true}) {
		t.Errorf("SaveIssue = %+v, %v", saved, err)
	}
	if got, want := methods(repo), []fakes.Method{fakes.MethodIssue, fakes.MethodUpdateIssue, fakes.MethodCloseIssue}; !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
	if issue := stored(t, repo); issue.Summary.Title != "Renamed" || issue.Summary.Status != domain.StatusClosed || issue.CloseReason != "shipped" {
		t.Errorf("the store holds %+v with reason %q", issue.Summary, issue.CloseReason)
	}
}

func TestARefusedCloseReportsWhetherTheOtherFieldsAreSaved(t *testing.T) {
	t.Parallel()

	refusal := errors.New("a hook refused the close")
	for name, title := range map[string]string{"with another change": "Renamed", "alone": "Task"} {
		repo := writeStore()
		repo.SetError(fakes.MethodCloseIssue, refusal)
		before := ValuesOf(stored(t, repo))
		after := before
		after.Title, after.Status = title, domain.StatusClosed

		saved, err := SaveIssue(context.Background(), repo, "tm-1", before, after)
		if !errors.Is(err, refusal) || saved != (IssueSave{Wrote: title != "Task"}) {
			t.Errorf("%s: SaveIssue = %+v, %v", name, saved, err)
		}
		if issue := stored(t, repo).Summary; issue.Title != title || issue.Status != "open" {
			t.Errorf("%s: the store holds %+v", name, issue)
		}
	}
}

func TestARefusedUpdateStopsTheClose(t *testing.T) {
	t.Parallel()

	repo := writeStore()
	refusal := errors.New("a hook refused the update")
	repo.SetError(fakes.MethodUpdateIssue, refusal)
	before := ValuesOf(stored(t, repo))
	after := before
	after.Title, after.Status = "Renamed", domain.StatusClosed

	saved, err := SaveIssue(context.Background(), repo, "tm-1", before, after)
	if !errors.Is(err, refusal) || saved != (IssueSave{}) || repo.HasCall(fakes.MethodCloseIssue) {
		t.Errorf("SaveIssue = %+v, %v and called %v", saved, err, methods(repo))
	}
}

func TestAnIssueClosedSinceTheFormOpenedKeepsItsStatus(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	for status, want := range map[string]string{"blocked": "was closed in the meantime", domain.StatusClosed: "closed already"} {
		repo := writeStore()
		before := ValuesOf(stored(t, repo))
		after := before
		after.Title, after.Status, after.Reason = "Renamed", status, "mine"
		if err := repo.Memory.CloseIssue(ctx, "tm-1", domain.CloseIssueInput{Reason: "theirs"}); err != nil {
			t.Fatalf("fixture: %v", err)
		}

		saved, err := SaveIssue(ctx, repo, "tm-1", before, after)
		if err == nil || !strings.Contains(err.Error(), want) || saved != (IssueSave{}) {
			t.Errorf("%s: SaveIssue = %+v, %v", status, saved, err)
		}
		if issue := stored(t, repo); issue.Summary.Title != "Task" || issue.Summary.Status != domain.StatusClosed || issue.CloseReason != "theirs" {
			t.Errorf("%s: the store holds %+v with reason %q", status, issue.Summary, issue.CloseReason)
		}
	}
}

// The form of a closed issue reopens it on purpose.
func TestAFormThatOpenedOnAClosedIssueReopensIt(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := writeStore()
	if err := repo.Memory.CloseIssue(ctx, "tm-1", domain.CloseIssueInput{Reason: "done"}); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	before := ValuesOf(stored(t, repo))
	after := before
	after.Status = "open"
	if saved, err := SaveIssue(ctx, repo, "tm-1", before, after); err != nil || saved != (IssueSave{Wrote: true}) {
		t.Errorf("SaveIssue = %+v, %v", saved, err)
	}
	if status := stored(t, repo).Summary.Status; status != "open" {
		t.Errorf("the store holds the status %q", status)
	}
}

func TestCommentWrites(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := writeStore()
	if err := AddComment(ctx, repo, "tm-1", "> quoted\n\n"); err != nil {
		t.Fatalf("AddComment: %v", err)
	}
	comment := stored(t, repo).Comments[0]
	if comment.Body != "> quoted" {
		t.Errorf("the store holds the comment %q, want no empty line at its end", comment.Body)
	}

	if wrote, err := EditComment(ctx, repo, "tm-1", comment.ID, comment.Body, comment.Body); wrote || err != nil || repo.HasCall(fakes.MethodEditComment) {
		t.Errorf("an unchanged comment: wrote %v, %v, calls %v", wrote, err, methods(repo))
	}
	if wrote, err := EditComment(ctx, repo, "tm-1", comment.ID, comment.Body, "edited"); !wrote || err != nil {
		t.Fatalf("EditComment = %v, %v", wrote, err)
	}
	comment = stored(t, repo).Comments[0]
	if comment.Body != "edited" {
		t.Errorf("the store holds the comment %q", comment.Body)
	}
	if wrote, err := EditComment(ctx, repo, "tm-1", "no-such-comment", "edited", "again"); wrote || err == nil {
		t.Errorf("a refused edit = %v, %v", wrote, err)
	}

	if err := DeleteComment(ctx, repo, "tm-1", comment.ID); err != nil {
		t.Fatalf("DeleteComment: %v", err)
	}
	if comments := stored(t, repo).Comments; len(comments) != 0 {
		t.Errorf("the store holds the comments %+v after the delete", comments)
	}
}

func TestIssueUpdateIsTheDifferenceField(t *testing.T) {
	t.Parallel()

	before := IssueValues{Title: "Task", Status: "open", Type: "task", Priority: 1, Assignee: "alice", Labels: "ui, docs", Text: "body"}
	str := func(s string) *string { return &s }

	tests := []struct {
		name        string
		change      func(*IssueValues)
		want        domain.UpdateIssueInput
		wantChanged bool
		wantClosing bool
	}{
		{name: "nothing", change: func(*IssueValues) {}},
		{name: "white space around a one-line field is no change", change: func(v *IssueValues) { v.Title, v.Assignee = " Task ", "alice " }},
		{name: "the labels in another order are no change", change: func(v *IssueValues) { v.Labels = "docs,ui, ui" }},
		{name: "a cleared assignee unassigns", change: func(v *IssueValues) { v.Assignee = "" }, want: domain.UpdateIssueInput{Assignee: str("")}, wantChanged: true},
		{name: "cleared labels are removed", change: func(v *IssueValues) { v.Labels = " " }, want: domain.UpdateIssueInput{RemoveLabels: []string{"docs", "ui"}}, wantChanged: true},
		{name: "other labels are added and removed, never set", change: func(v *IssueValues) { v.Labels = "ui, api" }, want: domain.UpdateIssueInput{AddLabels: []string{"api"}, RemoveLabels: []string{"docs"}}, wantChanged: true},
		{name: "the text is compared as typed", change: func(v *IssueValues) { v.Text = "body " }, want: domain.UpdateIssueInput{Description: str("body ")}, wantChanged: true},
		{name: "blank lines around the text are no change", change: func(v *IssueValues) { v.Text = "\n  \nbody\n\n" }},
		{name: "the indent of the first line is a change", change: func(v *IssueValues) { v.Text = "\n    body\n" }, want: domain.UpdateIssueInput{Description: str("    body")}, wantChanged: true},
		{name: "a text of blank lines is an empty one", change: func(v *IssueValues) { v.Text = " \n\n" }, want: domain.UpdateIssueInput{Description: str("")}, wantChanged: true},
		{name: "a status but closed is a field", change: func(v *IssueValues) { v.Status = "blocked" }, want: domain.UpdateIssueInput{Status: str("blocked")}, wantChanged: true},
		{name: "closed is a close, not a field", change: func(v *IssueValues) { v.Status = "closed" }, wantClosing: true},
		{name: "a close with another field", change: func(v *IssueValues) { v.Status, v.Type = "closed", "bug" }, want: domain.UpdateIssueInput{Type: str("bug")}, wantChanged: true, wantClosing: true},
	}
	for _, tt := range tests {
		after := before
		tt.change(&after)
		input, changed, closing := issueUpdate(before, after)

		if changed != tt.wantChanged || closing != tt.wantClosing {
			t.Errorf("%s: changed %v, closing %v; want %v, %v", tt.name, changed, closing, tt.wantChanged, tt.wantClosing)
		}
		deref := func(p *string) string {
			if p == nil {
				return "<nil>"
			}
			return *p
		}
		for field, pair := range map[string][2]*string{
			"title": {input.Title, tt.want.Title}, "status": {input.Status, tt.want.Status}, "type": {input.Type, tt.want.Type},
			"assignee": {input.Assignee, tt.want.Assignee}, "description": {input.Description, tt.want.Description},
		} {
			if deref(pair[0]) != deref(pair[1]) {
				t.Errorf("%s: %s = %s, want %s", tt.name, field, deref(pair[0]), deref(pair[1]))
			}
		}
		if !slices.Equal(input.AddLabels, tt.want.AddLabels) || !slices.Equal(input.RemoveLabels, tt.want.RemoveLabels) ||
			input.Labels != nil || input.ClearLabels || input.Priority != nil {
			t.Errorf("%s: add %v, remove %v, set %v, clear %v, priority %v", tt.name, input.AddLabels, input.RemoveLabels, input.Labels, input.ClearLabels, input.Priority)
		}
	}

	after := before
	after.Priority = 3
	if input, changed, _ := issueUpdate(before, after); !changed || input.Priority == nil || *input.Priority != 3 {
		t.Errorf("a changed priority gives %+v (changed %v)", input, changed)
	}

	closedBefore := before
	closedBefore.Status = "closed"
	reopened := closedBefore
	reopened.Status = "open"
	if input, changed, closing := issueUpdate(closedBefore, reopened); !changed || closing || input.Status == nil || *input.Status != "open" {
		t.Errorf("a reopen gives %+v (changed %v, closing %v)", input, changed, closing)
	}
	if _, changed, closing := issueUpdate(closedBefore, closedBefore); changed || closing {
		t.Error("a closed issue left closed is a change")
	}
}

package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/dashboard"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

func between(from, to string) url.Values { return url.Values{"from": {from}, "to": {to}} }

func (h *harness) closeForTest(t *testing.T, id, reason string) {
	t.Helper()
	if err := h.repo.Memory.CloseIssue(context.Background(), id, domain.CloseIssueInput{Reason: reason}); err != nil {
		t.Fatal(err)
	}
}

func TestAMoveWritesTheStatusAlone(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seedForm()
	if w := h.post("/issues/demo-1/move", between("Ready", "In Progress")); w.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", w.Code)
	}
	calls := h.repo.CallsFor(fakes.MethodUpdateIssue)
	if len(calls) != 1 {
		t.Fatalf("the store got %v, want one update", h.writes())
	}
	input := calls[0].Args.(domain.UpdateIssueInput)
	if input.Status == nil || *input.Status != "in_progress" {
		t.Errorf("the update is %+v, want the status in_progress", input)
	}
	if issue := h.stored(t, "demo-1"); issue.Summary.Title != "Fix the parser" || issue.Description != twoLines || len(issue.Summary.Labels) != 2 {
		t.Errorf("the move changed another field: %+v", issue.Summary)
	}
	if !slices.Contains(h.noticeTexts(), "Moved demo-1 to In Progress") {
		t.Errorf("the notices are %q", h.noticeTexts())
	}
	if w := h.post("/issues/demo-1/move", between("In Progress", "In Progress")); w.Code != http.StatusNoContent || len(h.writes()) != 1 {
		t.Errorf("its own column: status %d, and the store got %v", w.Code, h.writes())
	}
}

func TestARefusedMoveWritesNothingAndSaysWhy(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seed("demo-1", "Fix the parser", "open")
	h.repo.Memory.Seed(memoryrepo.Issue{ID: "demo-2", Title: "Write the guide", Status: "open", DependsOn: []string{"demo-1"}})
	h.seed("demo-3", "Ship it", "open")
	h.closeForTest(t, "demo-3", "Theirs.")
	for id, tc := range map[string]struct {
		fields url.Values
		notice string
	}{
		"demo-2": {between("Not Ready", "Ready"), "demo-2 waits for demo-1 Fix the parser"},
		"demo-3": {between("Ready", "In Progress"), "demo-3 was closed. Drag it from Done to reopen it"},
		"demo-1": {between("Ready", "Archive"), "The board has no column Archive"},
	} {
		w := h.post("/issues/"+id+"/move", tc.fields)
		if w.Code != http.StatusUnprocessableEntity || w.Body.Len() != 0 {
			t.Errorf("%s: %d with %q, want 422 with no text", id, w.Code, w.Body.String())
		}
		if !slices.Contains(h.noticeTexts(), tc.notice) {
			t.Errorf("%s: no notice %q in %q", id, tc.notice, h.noticeTexts())
		}
	}
	if writes := h.writes(); len(writes) != 0 || h.stored(t, "demo-3").CloseReason != "Theirs." {
		t.Errorf("the store got %v", writes)
	}

	h.repo.SetError(fakes.MethodUpdateIssue, domain.RepositoryError{Code: domain.ErrorCodeTimeout, Operation: "update issue", Message: "the store is busy"})
	if w := h.post("/issues/demo-1/move", between("Ready", "In Progress")); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("a write that the store refused: status %d, want 422", w.Code)
	}
	assertHas(t, strings.Join(h.noticeTexts(), "\n"), "demo-1 was not moved: ", "the store is busy")
	if got := len(h.logged.records(t, "issue write failed")); got != 1 {
		t.Errorf("%d records of the refusal, want 1", got)
	}
}

// closedAfterRead is a store where another program closes each issue right
// after it is read.
type closedAfterRead struct {
	repository.Repository
}

func (r closedAfterRead) Issue(ctx context.Context, id string) (domain.IssueDetail, error) {
	issue, err := r.Repository.Issue(ctx, id)
	if err != nil || issue.Summary.Status == domain.StatusClosed {
		return issue, err
	}
	return issue, r.CloseIssue(ctx, id, domain.CloseIssueInput{Reason: "Theirs."})
}

func TestAMoveKeepsACloseThatCameAfterItsRead(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir(), func(opts *Options) {
		opts.Services.Repo = closedAfterRead{opts.Services.Repo}
	})
	h.seed("demo-1", "Fix the parser", "open")
	if w := h.post("/issues/demo-1/move", between("Ready", "In Progress")); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("status %d, want 422", w.Code)
	}
	want := "demo-1 was not moved: the issue was closed in the meantime, so its status is not changed"
	if !slices.Contains(h.noticeTexts(), want) {
		t.Errorf("no notice %q in %q", want, h.noticeTexts())
	}
	if issue := h.stored(t, "demo-1"); issue.Summary.Status != domain.StatusClosed || issue.CloseReason != "Theirs." {
		t.Errorf("the store holds %q with the reason %q", issue.Summary.Status, issue.CloseReason)
	}
}

func TestAMoveToDoneAsksForTheReasonFirst(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seedForm()
	w := h.post("/issues/demo-1/move", between("In Progress", "Done"))
	if w.Code != http.StatusOK || len(h.writes()) != 0 {
		t.Fatalf("status %d, and the store got %v before Close", w.Code, h.writes())
	}
	assertHas(t, w.Body.String(), "<dialog", "Close demo-1?", "Fix the parser", `hx-post="/issues/demo-1/move"`)

	// A refused close keeps the reason in the dialog.
	fields := formFields(t, w.Body.String())
	fields.Set("reason", "Shipped.")
	h.repo.SetError(fakes.MethodCloseIssue, errors.New("no open children allowed"))
	w = h.post("/issues/demo-1/move", fields)
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("a refused close: status %d, want 422", w.Code)
	}
	assertHas(t, w.Body.String(), "demo-1 was not moved: no open children allowed", "data-changed")
	h.repo.SetError(fakes.MethodCloseIssue, nil)

	fields = formFields(t, w.Body.String())
	if w := h.post("/issues/demo-1/move", fields); w.Code != http.StatusNoContent {
		t.Errorf("the close: status %d, want 204", w.Code)
	}
	if issue := h.stored(t, "demo-1"); issue.Summary.Status != domain.StatusClosed || issue.CloseReason != "Shipped." {
		t.Errorf("the store holds %q with the reason %q", issue.Summary.Status, issue.CloseReason)
	}

	// Another close came first: the dialog keeps the reason, and theirs stays.
	fields.Set("reason", "Mine.")
	w = h.post("/issues/demo-1/move", fields)
	if w.Code != http.StatusUnprocessableEntity || h.stored(t, "demo-1").CloseReason != "Shipped." {
		t.Errorf("a second close: status %d, and the store holds %q", w.Code, h.stored(t, "demo-1").CloseReason)
	}
	assertHas(t, w.Body.String(), "demo-1 was closed.", `value="Mine."`)
}

func TestAReopenRepeatsTheReasonThatTheStoreDeletes(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seedForm()
	h.closeForTest(t, "demo-1", "Shipped.\nSee the guide.")
	if w := h.post("/issues/demo-1/move", between("Done", "Ready")); w.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", w.Code)
	}
	if issue := h.stored(t, "demo-1"); issue.Summary.Status != "open" || issue.CloseReason != "" {
		t.Errorf("the store holds %q with the reason %q", issue.Summary.Status, issue.CloseReason)
	}
	want := "Moved demo-1 to Ready. It was closed with the reason: Shipped.\nSee the guide."
	if !slices.Contains(h.noticeTexts(), want) {
		t.Errorf("no notice %q in %q", want, h.noticeTexts())
	}
}

// app.js drags what has draggable, and finds the button of a column by its id.
func TestACardMovesByDragAndFromItsMenu(t *testing.T) {
	t.Parallel()

	h := newHarness(t, t.TempDir())
	h.seed("demo-1", "Fix the parser", "open")
	body := h.get("/board").Body.String()
	assertHas(t, body, `data-id="demo-1" draggable="true"`, `<a href="/issues/demo-1" draggable="false">Fix the parser</a>`,
		`popovertarget="menu-demo-1"`, `<div id="menu-demo-1" class="menu" popover`, `data-does="issue.copy-id" data-copy="demo-1"`)
	if count := strings.Count(body, `id="dialog"`); count != 1 {
		t.Errorf("the page has %d places for a dialog, want 1", count)
	}
	for _, column := range newBoardView(core.NewBoard(dashboard.Inputs{}), core.Query{}, 1, time.Now()).Columns {
		button := `data-column="` + column.Anchor + `" aria-label="Move to ` + column.Title +
			`" popovertarget="menu-demo-1" popovertargetaction="hide" hx-post="/issues/demo-1/move" hx-vals='{"from": "Ready", "to": "` + column.Title + `"}'`
		if column.Title == core.ColumnReady {
			button += " disabled"
		}
		assertHas(t, body, button+">"+column.Title+"</button>")
	}
}

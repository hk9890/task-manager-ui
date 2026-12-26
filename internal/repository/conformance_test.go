package repository_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/hk9890/task-manager/sdk/tasks"

	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
	"github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/repository/taskmgr"
)

// conformanceIssue is a backend-agnostic seed record. IDs differ between backends
// (memory accepts explicit IDs; taskmgr generates them), so the conformance
// assertions compare by Title instead.
type conformanceIssue struct {
	title       string
	description string
}

var conformanceSeed = []conformanceIssue{
	{title: "Widget redesign", description: "new chassis layout"},
	{title: "Widget cleanup", description: "tidy imports"},
	{title: "Gadget audit", description: "security review"},
}

func buildMemoryBackend(t *testing.T) repository.Repository {
	t.Helper()
	r := memory.New()
	for i, s := range conformanceSeed {
		r.Seed(memory.Issue{
			ID:          fmt.Sprintf("m-%d", i+1),
			Title:       s.title,
			Description: s.description,
			Status:      "open",
		})
	}
	return r
}

// newTaskmgrStore builds an empty SDK store under a private taskmgr home. The
// SDK inherits the per-user config's packages on the first write, so without the
// pin a body gate installed on the developer's machine would fail these tests.
func newTaskmgrStore(t *testing.T) *tasks.Store {
	t.Helper()
	t.Setenv("TASKMGR_HOME", t.TempDir())
	store, err := tasks.Init(t.TempDir(), "tm")
	if err != nil {
		t.Fatalf("tasks.Init: %v", err)
	}
	return store
}

func buildTaskmgrBackend(t *testing.T) repository.Repository {
	t.Helper()
	store := newTaskmgrStore(t)
	r := taskmgr.New(store, taskmgr.WithAuthor("tester"))
	for _, s := range conformanceSeed {
		if _, err := r.CreateIssue(context.Background(), domain.CreateIssueInput{
			Title:       s.title,
			Description: s.description,
		}); err != nil {
			t.Fatalf("CreateIssue(%q): %v", s.title, err)
		}
	}
	return r
}

func searchTitles(t *testing.T, r repository.Repository, query string) []string {
	t.Helper()
	page, err := r.Search(context.Background(), domain.SearchIssuesQuery{Text: query})
	if err != nil {
		t.Fatalf("Search(%q): %v", query, err)
	}
	titles := make([]string, 0, len(page.Results))
	for _, res := range page.Results {
		titles = append(titles, res.Issue.Title)
	}
	sort.Strings(titles)
	return titles
}

func issueIDByTitle(t *testing.T, r repository.Repository, title string) string {
	t.Helper()
	page, err := r.Search(context.Background(), domain.SearchIssuesQuery{Text: title})
	if err != nil {
		t.Fatalf("Search(%q): %v", title, err)
	}
	for _, res := range page.Results {
		if res.Issue.Title == title {
			return res.Issue.ID
		}
	}
	t.Fatalf("no issue titled %q", title)
	return ""
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// buildMemoryBackendWithClosed returns a memory repository seeded with the
// standard conformanceSeed plus one closed issue whose title contains "archived".
// Used by conformance tests that need a closed issue present.
func buildMemoryBackendWithClosed(t *testing.T) repository.Repository {
	t.Helper()
	r := memory.New()
	for i, s := range conformanceSeed {
		r.Seed(memory.Issue{
			ID:          fmt.Sprintf("m-%d", i+1),
			Title:       s.title,
			Description: s.description,
			Status:      "open",
		})
	}
	r.Seed(memory.Issue{
		ID:     "m-closed",
		Title:  "archived widget",
		Status: "closed",
	})
	return r
}

// buildTaskmgrBackendWithClosed returns a taskmgr repository seeded with the
// standard conformanceSeed plus one closed issue whose title contains "archived".
func buildTaskmgrBackendWithClosed(t *testing.T) repository.Repository {
	t.Helper()
	store := newTaskmgrStore(t)
	r := taskmgr.New(store, taskmgr.WithAuthor("tester"))
	for _, s := range conformanceSeed {
		if _, err := r.CreateIssue(context.Background(), domain.CreateIssueInput{
			Title:       s.title,
			Description: s.description,
		}); err != nil {
			t.Fatalf("CreateIssue(%q): %v", s.title, err)
		}
	}
	res, err := r.CreateIssue(context.Background(), domain.CreateIssueInput{
		Title: "archived widget",
	})
	if err != nil {
		t.Fatalf("CreateIssue(archived): %v", err)
	}
	if err := r.CloseIssue(context.Background(), res.IssueID, domain.CloseIssueInput{Reason: "done"}); err != nil {
		t.Fatalf("CloseIssue: %v", err)
	}
	return r
}

// backends returns the two conformance backends under their display names, for
// clause tests that assert both implementations behave identically.
func backends(t *testing.T) []struct {
	name string
	repo repository.Repository
} {
	t.Helper()
	return []struct {
		name string
		repo repository.Repository
	}{
		{"memory", buildMemoryBackend(t)},
		{"taskmgr", buildTaskmgrBackend(t)},
	}
}

// TestRepositoryContractConformance pins the clauses the Repository interface
// godoc states, one subtest per clause, against both backends. Prose in
// repository.go is not enforcement: before this table existed the interface
// documented an Issue() error contract that neither backend implemented and a
// concurrency guarantee only one of them provided, and nothing failed. A clause
// worth writing down belongs here.
func TestRepositoryContractConformance(t *testing.T) {
	t.Run("Catalogs name sets match across backends", func(t *testing.T) {
		bs := backends(t)
		names := func(r repository.Repository) (statuses, types []string) {
			c, err := r.Catalogs(context.Background())
			if err != nil {
				t.Fatalf("Catalogs: %v", err)
			}
			for _, s := range c.Statuses {
				statuses = append(statuses, s.Name)
			}
			for _, ty := range c.Types {
				types = append(types, ty.Name)
			}
			sort.Strings(statuses)
			sort.Strings(types)
			return statuses, types
		}

		memStatuses, memTypes := names(bs[0].repo)
		tmStatuses, tmTypes := names(bs[1].repo)

		if !equalStrings(memStatuses, tmStatuses) {
			t.Errorf("status catalogs diverged: memory=%v taskmgr=%v — a form fed by the memory fixture would offer values the real store rejects",
				memStatuses, tmStatuses)
		}
		if !equalStrings(memTypes, tmTypes) {
			t.Errorf("type catalogs diverged: memory=%v taskmgr=%v — a form fed by the memory fixture would offer values the real store rejects",
				memTypes, tmTypes)
		}
	})

	t.Run("Issue on an unknown ID returns ErrIssueNotFound", func(t *testing.T) {
		for _, b := range backends(t) {
			_, err := b.repo.Issue(context.Background(), "no-such-issue")
			if !errors.Is(err, repository.ErrIssueNotFound) {
				t.Errorf("%s: Issue(unknown) = %v, want repository.ErrIssueNotFound", b.name, err)
			}
		}
	})

	t.Run("write methods on an unknown ID return ErrorCodeCommandFailed", func(t *testing.T) {
		for _, b := range backends(t) {
			ctx := context.Background()
			status := "closed"
			for op, err := range map[string]error{
				"UpdateIssue":   b.repo.UpdateIssue(ctx, "no-such-issue", domain.UpdateIssueInput{Status: &status}),
				"CloseIssue":    b.repo.CloseIssue(ctx, "no-such-issue", domain.CloseIssueInput{Reason: "done"}),
				"AddComment":    b.repo.AddComment(ctx, "no-such-issue", domain.AddCommentInput{Body: "hi"}),
				"EditComment":   b.repo.EditComment(ctx, "no-such-issue", "c", domain.EditCommentInput{Body: "hi"}),
				"DeleteComment": b.repo.DeleteComment(ctx, "no-such-issue", "c"),
			} {
				var re domain.RepositoryError
				if !errors.As(err, &re) || re.Code != domain.ErrorCodeCommandFailed {
					t.Errorf("%s: %s(unknown) = %v, want domain.RepositoryError with ErrorCodeCommandFailed", b.name, op, err)
				}
			}
		}
	})

	t.Run("an edited comment has the new text and a new ID, a deleted one is gone", func(t *testing.T) {
		for _, b := range backends(t) {
			ctx := context.Background()
			id := issueIDByTitle(t, b.repo, "Gadget audit")
			comments := func() []domain.IssueComment {
				detail, err := b.repo.Issue(ctx, id)
				if err != nil {
					t.Fatalf("%s: Issue: %v", b.name, err)
				}
				return detail.Comments
			}

			if err := b.repo.AddComment(ctx, id, domain.AddCommentInput{Body: "first"}); err != nil {
				t.Fatalf("%s: AddComment: %v", b.name, err)
			}
			added := comments()[0]

			if err := b.repo.EditComment(ctx, id, added.ID, domain.EditCommentInput{Body: "second"}); err != nil {
				t.Fatalf("%s: EditComment: %v", b.name, err)
			}
			edited := comments()
			if len(edited) != 1 || edited[0].Body != "second" || edited[0].ID == added.ID {
				t.Fatalf("%s: comments after edit = %+v, want one comment \"second\" with a new ID (was %q)", b.name, edited, added.ID)
			}

			if err := b.repo.DeleteComment(ctx, id, edited[0].ID); err != nil {
				t.Fatalf("%s: DeleteComment: %v", b.name, err)
			}
			if left := comments(); len(left) != 0 {
				t.Errorf("%s: comments after delete = %+v, want none", b.name, left)
			}
		}
	})

	t.Run("an empty comment and an unknown comment ID return ErrorCodeValidationFailed", func(t *testing.T) {
		for _, b := range backends(t) {
			ctx := context.Background()
			id := issueIDByTitle(t, b.repo, "Gadget audit")
			if err := b.repo.AddComment(ctx, id, domain.AddCommentInput{Body: "first"}); err != nil {
				t.Fatalf("%s: AddComment: %v", b.name, err)
			}
			detail, err := b.repo.Issue(ctx, id)
			if err != nil {
				t.Fatalf("%s: Issue: %v", b.name, err)
			}
			commentID := detail.Comments[0].ID

			for op, err := range map[string]error{
				"AddComment(empty)":      b.repo.AddComment(ctx, id, domain.AddCommentInput{Body: " "}),
				"EditComment(empty)":     b.repo.EditComment(ctx, id, commentID, domain.EditCommentInput{Body: " "}),
				"EditComment(unknown)":   b.repo.EditComment(ctx, id, "nosuchid", domain.EditCommentInput{Body: "hi"}),
				"DeleteComment(unknown)": b.repo.DeleteComment(ctx, id, "nosuchid"),
			} {
				var re domain.RepositoryError
				if !errors.As(err, &re) || re.Code != domain.ErrorCodeValidationFailed {
					t.Errorf("%s: %s = %v, want domain.RepositoryError with ErrorCodeValidationFailed", b.name, op, err)
				}
			}
		}
	})

	t.Run("a cancelled context is reported as ctx.Err", func(t *testing.T) {
		for _, b := range backends(t) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if _, err := b.repo.Dashboard(ctx, repository.DashboardOptions{}); !errors.Is(err, context.Canceled) {
				t.Errorf("%s: Dashboard(cancelled) = %v, want context.Canceled", b.name, err)
			}
			if _, err := b.repo.Search(ctx, domain.SearchIssuesQuery{Text: "widget"}); !errors.Is(err, context.Canceled) {
				t.Errorf("%s: Search(cancelled) = %v, want context.Canceled", b.name, err)
			}
		}
	})
}

// TestSearchScopeExcludesClosedUnlessAsked pins the search scope contract on both
// backends: a default search sees open work only, and IncludeClosed widens it to
// the closed history.
//
// This replaced an inverted pin (TestSearchIncludesClosedIssuesByDefault), which
// required closed issues in every default search. That default did not survive
// contact with a real store: closed issues accumulate without bound, so at ~880
// closed against ~10 open every search returned effectively nothing but finished
// work, and the search UI offered no way to narrow it.
//
// The test also guards cross-backend parity: the widened query must find the same
// closed issue on both backends (T2 from the 2026-06-27 project review).
func TestSearchScopeExcludesClosedUnlessAsked(t *testing.T) {
	mem := buildMemoryBackendWithClosed(t)
	tm := buildTaskmgrBackendWithClosed(t)

	closedInResults := func(t *testing.T, backend repository.Repository, includeClosed bool) bool {
		t.Helper()
		page, err := backend.Search(context.Background(), domain.SearchIssuesQuery{
			Text:          "archived",
			IncludeClosed: includeClosed,
		})
		if err != nil {
			t.Fatalf("Search: %v", err)
		}
		for _, res := range page.Results {
			if res.Issue.Status == "closed" {
				return true
			}
		}
		return false
	}

	for _, tc := range []struct {
		name    string
		backend repository.Repository
	}{
		{"memory", mem},
		{"taskmgr", tm},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if closedInResults(t, tc.backend, false) {
				t.Errorf("%s: default search for %q returned a closed issue — closed history is out of scope unless asked for",
					tc.name, "archived")
			}
			if !closedInResults(t, tc.backend, true) {
				t.Errorf("%s: search for %q with IncludeClosed did not return the closed issue — the widened scope must reach it",
					tc.name, "archived")
			}
		})
	}
}

// TestSearchConformanceAcrossBackends pins the parity contract the memory backend
// claims ("mirrors the task-manager SDK's TextAllWords semantics so search behaves
// identically across the memory and taskmgr backends"): identical text queries
// against equivalently-seeded memory and taskmgr backends must return the same set
// of issues. This is the shared contract the two independent suites previously
// lacked, and it guards against the search-semantics drift the project-review
// flagged (the now-fixed notes-search divergence being one instance).
//
// Seed: {"Widget redesign" desc="new chassis layout"}, {"Widget cleanup" desc="tidy imports"},
// {"Gadget audit" desc="security review"}.
func TestSearchConformanceAcrossBackends(t *testing.T) {
	mem := buildMemoryBackend(t)
	tm := buildTaskmgrBackend(t)

	// Ground-truth table: sorted expected titles for each query.
	// Whole-word queries (unambiguous under both substring and word-boundary
	// matching) exercising single-field, cross-field AND, and no-match cases.
	cases := []struct {
		query      string
		wantTitles []string // sorted; nil means no results expected
	}{
		{"widget", []string{"Widget cleanup", "Widget redesign"}}, // matches both widget titles
		{"widget redesign", []string{"Widget redesign"}},          // AND within a title
		{"chassis", []string{"Widget redesign"}},                  // description only
		{"tidy", []string{"Widget cleanup"}},                      // description only
		{"audit security", []string{"Gadget audit"}},              // AND across title + description
		{"widget absent", nil},                                    // one absent word excludes all
		{"nonexistentxyzzy", nil},                                 // matches nothing
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.query, func(t *testing.T) {
			wantTitles := tc.wantTitles
			if wantTitles == nil {
				wantTitles = []string{}
			}

			memTitles := searchTitles(t, mem, tc.query)
			tmTitles := searchTitles(t, tm, tc.query)

			// Ground-truth assertion: each backend must return the expected titles.
			if !equalStrings(memTitles, wantTitles) {
				t.Errorf("memory search %q: got %v, want %v", tc.query, memTitles, wantTitles)
			}
			if !equalStrings(tmTitles, wantTitles) {
				t.Errorf("taskmgr search %q: got %v, want %v", tc.query, tmTitles, wantTitles)
			}
			// Parity check: backends must also agree with each other.
			if !equalStrings(memTitles, tmTitles) {
				t.Errorf("search %q diverged: memory=%v taskmgr=%v (backends must agree)", tc.query, memTitles, tmTitles)
			}
		})
	}
}

// buildMemoryBackendWithDoc returns a memory repository seeded with the standard
// conformanceSeed plus one open, dependency-free issue of type "doc".
func buildMemoryBackendWithDoc(t *testing.T) repository.Repository {
	t.Helper()
	r := memory.New()
	for i, s := range conformanceSeed {
		r.Seed(memory.Issue{
			ID:          fmt.Sprintf("m-%d", i+1),
			Title:       s.title,
			Description: s.description,
			Status:      "open",
		})
	}
	r.Seed(memory.Issue{
		ID:     "m-doc",
		Title:  conformanceDocTitle,
		Status: "open",
		Type:   "doc",
	})
	return r
}

// buildTaskmgrBackendWithDoc returns a taskmgr repository seeded with the standard
// conformanceSeed plus one open, dependency-free issue of type "doc".
func buildTaskmgrBackendWithDoc(t *testing.T) repository.Repository {
	t.Helper()
	store := newTaskmgrStore(t)
	r := taskmgr.New(store, taskmgr.WithAuthor("tester"))
	for _, s := range conformanceSeed {
		if _, err := r.CreateIssue(context.Background(), domain.CreateIssueInput{
			Title:       s.title,
			Description: s.description,
		}); err != nil {
			t.Fatalf("CreateIssue(%q): %v", s.title, err)
		}
	}
	if _, err := r.CreateIssue(context.Background(), domain.CreateIssueInput{
		Title: conformanceDocTitle,
		Type:  "doc",
	}); err != nil {
		t.Fatalf("CreateIssue(doc): %v", err)
	}
	return r
}

// conformanceDocTitle is the title of the seeded doc-type issue. It shares no
// word with conformanceSeed so an assertion cannot match it by accident.
const conformanceDocTitle = "onboarding handbook"

// TestOpenDocIsNeitherReadyNorBlocked pins that a document never reaches the
// board's work columns on either backend.
//
// tasks.Type.IsWork() is false for "doc" and no other type, and the SDK applies
// it inside Store.Ready/Store.Blocked rather than leaving it to callers
// (TASK-STORAGE-SPEC §9), so the taskmgr backend cannot surface a doc there. The
// memory backend computed Ready and Blocked from status and dependencies alone,
// which put an open doc in Ready — a board the product cannot produce, certified
// by the fixture that exists to stand in for it. Deleting the doc skip from
// memory's Dashboard must break this test; that is the pin.
func TestOpenDocIsNeitherReadyNorBlocked(t *testing.T) {
	for _, b := range []struct {
		name string
		repo repository.Repository
	}{
		{"memory", buildMemoryBackendWithDoc(t)},
		{"taskmgr", buildTaskmgrBackendWithDoc(t)},
	} {
		data, err := b.repo.Dashboard(context.Background(), repository.DashboardOptions{})
		if err != nil {
			t.Fatalf("%s: Dashboard: %v", b.name, err)
		}

		var readyTitles []string
		for _, iss := range data.ReadyExplain.Ready {
			readyTitles = append(readyTitles, iss.Title)
		}
		var blockedTitles []string
		for _, view := range data.ReadyExplain.Blocked {
			blockedTitles = append(blockedTitles, view.Issue.Title)
		}

		for _, c := range []struct {
			set    string
			titles []string
		}{
			{"Ready", readyTitles},
			{"Blocked", blockedTitles},
		} {
			for _, got := range c.titles {
				if got == conformanceDocTitle {
					t.Errorf("%s: ReadyExplain.%s contains the doc %q — docs are not work and must appear in neither set (got %v)",
						b.name, c.set, conformanceDocTitle, c.titles)
				}
			}
		}

		// Guard against the assertion passing because the board is empty: the
		// work-type seed must still be Ready on both backends.
		if len(readyTitles) != len(conformanceSeed) {
			t.Errorf("%s: ReadyExplain.Ready = %v, want the %d work-type seed issues — the doc exclusion must not drop real work",
				b.name, readyTitles, len(conformanceSeed))
		}
	}
}

// freshBackends returns one empty backend of each kind. The conformance seed is
// deliberately absent: write-path assertions build exactly the state they need.
func freshBackends(t *testing.T) []struct {
	name string
	repo repository.Repository
} {
	t.Helper()

	store := newTaskmgrStore(t)

	return []struct {
		name string
		repo repository.Repository
	}{
		{"memory", memory.New()},
		{"taskmgr", taskmgr.New(store, taskmgr.WithAuthor("tester"))},
	}
}

// TestWriteValidationConformance pins that both backends reject the same
// invalid writes. The memory backend validated an empty title on create and
// nothing at all on update, so a UI test seeded with it certified create and
// update flows that the production backend rejects — an uppercase label from
// the create dialog being the concrete case.
func TestWriteValidationConformance(t *testing.T) {
	invalidPriority := 99
	longTitle := strings.Repeat("x", 201)

	creates := []struct {
		name  string
		input domain.CreateIssueInput
	}{
		{"empty title", domain.CreateIssueInput{Title: "   "}},
		{"multi-line title", domain.CreateIssueInput{Title: "first\nsecond"}},
		{"over-long title", domain.CreateIssueInput{Title: longTitle}},
		{"unknown type", domain.CreateIssueInput{Title: "ok", Type: "bogus"}},
		{"priority out of range", domain.CreateIssueInput{Title: "ok", Priority: &invalidPriority}},
		{"uppercase label", domain.CreateIssueInput{Title: "ok", Labels: []string{"UI"}}},
		{"label with a space", domain.CreateIssueInput{Title: "ok", Labels: []string{"needs review"}}},
		{"multi-line assignee", domain.CreateIssueInput{Title: "ok", Assignee: "a\nb"}},
	}

	for _, tc := range creates {
		t.Run("create/"+tc.name, func(t *testing.T) {
			for _, b := range freshBackends(t) {
				_, err := b.repo.CreateIssue(context.Background(), tc.input)
				if err == nil {
					t.Errorf("%s: CreateIssue(%+v) succeeded, want a validation error", b.name, tc.input)
					continue
				}
				var repoErr domain.RepositoryError
				if !errors.As(err, &repoErr) || repoErr.Code != domain.ErrorCodeValidationFailed {
					t.Errorf("%s: CreateIssue error = %v, want ErrorCodeValidationFailed", b.name, err)
				}
			}
		})
	}

	updates := []struct {
		name  string
		input domain.UpdateIssueInput
	}{
		{"empty title", domain.UpdateIssueInput{Title: strPtr("  ")}},
		{"multi-line title", domain.UpdateIssueInput{Title: strPtr("first\nsecond")}},
		{"unknown status", domain.UpdateIssueInput{Status: strPtr("not-a-status")}},
		{"unknown type", domain.UpdateIssueInput{Type: strPtr("bogus")}},
		{"priority out of range", domain.UpdateIssueInput{Priority: &invalidPriority}},
		{"uppercase label", domain.UpdateIssueInput{Labels: []string{"UI"}}},
	}

	for _, tc := range updates {
		t.Run("update/"+tc.name, func(t *testing.T) {
			for _, b := range freshBackends(t) {
				created, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{Title: "subject"})
				if err != nil {
					t.Fatalf("%s: CreateIssue: %v", b.name, err)
				}

				err = b.repo.UpdateIssue(context.Background(), created.IssueID, tc.input)
				if err == nil {
					t.Errorf("%s: UpdateIssue(%+v) succeeded, want a validation error", b.name, tc.input)
					continue
				}
				var repoErr domain.RepositoryError
				if !errors.As(err, &repoErr) || repoErr.Code != domain.ErrorCodeValidationFailed {
					t.Errorf("%s: UpdateIssue error = %v, want ErrorCodeValidationFailed", b.name, err)
				}

				// The rejected update must not have landed.
				detail, err := b.repo.Issue(context.Background(), created.IssueID)
				if err != nil {
					t.Fatalf("%s: Issue: %v", b.name, err)
				}
				if detail.Summary.Title != "subject" {
					t.Errorf("%s: rejected update changed the issue: title = %q", b.name, detail.Summary.Title)
				}
			}
		})
	}
}

// TestCreateDefaultsConformance pins the create-time defaults. An unset priority
// stored P0 on the memory backend and P2 on the production one, so a blank
// Priority field in the create dialog sorted to the top of every column under
// test and to the middle in reality.
func TestCreateDefaultsConformance(t *testing.T) {
	for _, b := range freshBackends(t) {
		created, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{Title: "defaults"})
		if err != nil {
			t.Fatalf("%s: CreateIssue: %v", b.name, err)
		}

		detail, err := b.repo.Issue(context.Background(), created.IssueID)
		if err != nil {
			t.Fatalf("%s: Issue: %v", b.name, err)
		}
		if detail.Summary.Priority != 2 {
			t.Errorf("%s: default priority = %d, want 2", b.name, detail.Summary.Priority)
		}
		if detail.Summary.Type != "task" {
			t.Errorf("%s: default type = %q, want task", b.name, detail.Summary.Type)
		}
		if detail.Summary.Status != "open" {
			t.Errorf("%s: default status = %q, want open", b.name, detail.Summary.Status)
		}
	}
}

// TestReopenClearsCloseFieldsConformance pins the reopen invariant. The memory
// backend assigned the status directly, so a reopened issue kept its closedAt
// and close reason and rendered as a live issue that says it was closed.
func TestReopenClearsCloseFieldsConformance(t *testing.T) {
	for _, b := range freshBackends(t) {
		created, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{Title: "lifecycle"})
		if err != nil {
			t.Fatalf("%s: CreateIssue: %v", b.name, err)
		}
		if err := b.repo.CloseIssue(context.Background(), created.IssueID, domain.CloseIssueInput{Reason: "done"}); err != nil {
			t.Fatalf("%s: CloseIssue: %v", b.name, err)
		}
		if err := b.repo.UpdateIssue(context.Background(), created.IssueID, domain.UpdateIssueInput{Status: strPtr("open")}); err != nil {
			t.Fatalf("%s: UpdateIssue(reopen): %v", b.name, err)
		}

		detail, err := b.repo.Issue(context.Background(), created.IssueID)
		if err != nil {
			t.Fatalf("%s: Issue: %v", b.name, err)
		}
		if detail.Summary.Status != "open" {
			t.Errorf("%s: status after reopen = %q, want open", b.name, detail.Summary.Status)
		}
		if !detail.ClosedAt.IsZero() {
			t.Errorf("%s: reopened issue still carries ClosedAt = %v", b.name, detail.ClosedAt)
		}
		if strings.TrimSpace(detail.CloseReason) != "" {
			t.Errorf("%s: reopened issue still carries CloseReason = %q", b.name, detail.CloseReason)
		}
	}
}

// TestUpdateOfAClosedIssueIsAConflictConformance pins that a closed issue takes
// no update but a reopen. The issue editor shows this refusal when a field of
// a closed issue is changed with the status left on closed, so a memory
// backend that took the write certified a flow the real store refuses.
func TestUpdateOfAClosedIssueIsAConflictConformance(t *testing.T) {
	for _, b := range freshBackends(t) {
		created, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{Title: "lifecycle"})
		if err != nil {
			t.Fatalf("%s: CreateIssue: %v", b.name, err)
		}
		if err := b.repo.CloseIssue(context.Background(), created.IssueID, domain.CloseIssueInput{Reason: "done"}); err != nil {
			t.Fatalf("%s: CloseIssue: %v", b.name, err)
		}

		for name, input := range map[string]domain.UpdateIssueInput{
			"a field":                {Title: strPtr("renamed")},
			"a field and the status": {Title: strPtr("renamed"), Status: strPtr("closed")},
		} {
			err := b.repo.UpdateIssue(context.Background(), created.IssueID, input)
			var repoErr domain.RepositoryError
			if !errors.As(err, &repoErr) || repoErr.Code != domain.ErrorCodeConflict {
				t.Errorf("%s: UpdateIssue(%s) on a closed issue = %v, want ErrorCodeConflict", b.name, name, err)
			}
		}

		detail, err := b.repo.Issue(context.Background(), created.IssueID)
		if err != nil {
			t.Fatalf("%s: Issue: %v", b.name, err)
		}
		if detail.Summary.Title != "lifecycle" || detail.Summary.Status != "closed" {
			t.Errorf("%s: the refused update changed the issue: title %q, status %q", b.name, detail.Summary.Title, detail.Summary.Status)
		}
	}
}

// TestSearchByIssueIDConformance pins that a full issue ID is a search term on
// both backends. The SDK's virtual "text" field is lower(id + title +
// description); the memory backend matched title and description only, so ID
// search worked in production and silently returned nothing under --repo memory.
func TestSearchByIssueIDConformance(t *testing.T) {
	for _, b := range freshBackends(t) {
		created, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{Title: "findable by id"})
		if err != nil {
			t.Fatalf("%s: CreateIssue: %v", b.name, err)
		}

		page, err := b.repo.Search(context.Background(), domain.SearchIssuesQuery{Text: created.IssueID})
		if err != nil {
			t.Fatalf("%s: Search: %v", b.name, err)
		}
		if len(page.Results) != 1 || page.Results[0].Issue.ID != created.IssueID {
			t.Errorf("%s: Search(%q) = %d results, want the issue itself", b.name, created.IssueID, len(page.Results))
		}
	}
}

// TestPriorityBoundsConformance pins the 0..4 range at its edges. The
// out-of-range case in TestWriteValidationConformance uses 99, which leaves the
// bound itself free to drift: a fixture accepting 5 would certify a create the
// production store rejects, and the priority picker is the flow that would ship
// broken.
func TestPriorityBoundsConformance(t *testing.T) {
	accepted := []int{0, 4}
	rejected := []int{-1, 5}

	for _, p := range accepted {
		t.Run(fmt.Sprintf("accepts/%d", p), func(t *testing.T) {
			for _, b := range freshBackends(t) {
				priority := p
				if _, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{
					Title:    "priority edge",
					Priority: &priority,
				}); err != nil {
					t.Errorf("%s: CreateIssue with priority %d failed: %v", b.name, p, err)
				}
			}
		})
	}

	for _, p := range rejected {
		t.Run(fmt.Sprintf("rejects/%d", p), func(t *testing.T) {
			for _, b := range freshBackends(t) {
				priority := p
				_, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{
					Title:    "priority edge",
					Priority: &priority,
				})
				if err == nil {
					t.Errorf("%s: CreateIssue with priority %d succeeded, want a validation error", b.name, p)
					continue
				}
				var repoErr domain.RepositoryError
				if !errors.As(err, &repoErr) || repoErr.Code != domain.ErrorCodeValidationFailed {
					t.Errorf("%s: CreateIssue error = %v, want ErrorCodeValidationFailed", b.name, err)
				}
			}
		})
	}
}

func strPtr(v string) *string { return &v }

// TestCloseWithEmptyReasonConformance pins what an empty close reason stores.
// The SDK writes CloseReason only when the reason is non-empty
// (Store.applyStatus); the memory backend wrote the literal "Closed", so a
// fixture-backed run showed a close reason the production backend never stores.
func TestCloseWithEmptyReasonConformance(t *testing.T) {
	for _, b := range freshBackends(t) {
		created, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{Title: "closes quietly"})
		if err != nil {
			t.Fatalf("%s: CreateIssue: %v", b.name, err)
		}
		if err := b.repo.CloseIssue(context.Background(), created.IssueID, domain.CloseIssueInput{}); err != nil {
			t.Fatalf("%s: CloseIssue: %v", b.name, err)
		}

		detail, err := b.repo.Issue(context.Background(), created.IssueID)
		if err != nil {
			t.Fatalf("%s: Issue: %v", b.name, err)
		}
		if detail.Summary.Status != "closed" {
			t.Errorf("%s: status after close = %q, want closed", b.name, detail.Summary.Status)
		}
		if strings.TrimSpace(detail.CloseReason) != "" {
			t.Errorf("%s: close reason after an empty-reason close = %q, want empty", b.name, detail.CloseReason)
		}
	}
}

// TestClosingAnAlreadyClosedIssueIsANoOpConformance pins close idempotence. The
// SDK returns a successful no-op for an issue already in closed/ (Store.Close),
// writing nothing; the memory backend re-stamped both the close time and the
// updated time, so a second close looked like a fresh one.
func TestClosingAnAlreadyClosedIssueIsANoOpConformance(t *testing.T) {
	for _, b := range freshBackends(t) {
		created, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{Title: "closed twice"})
		if err != nil {
			t.Fatalf("%s: CreateIssue: %v", b.name, err)
		}
		if err := b.repo.CloseIssue(context.Background(), created.IssueID, domain.CloseIssueInput{Reason: "first"}); err != nil {
			t.Fatalf("%s: CloseIssue: %v", b.name, err)
		}
		first, err := b.repo.Issue(context.Background(), created.IssueID)
		if err != nil {
			t.Fatalf("%s: Issue: %v", b.name, err)
		}

		if err := b.repo.CloseIssue(context.Background(), created.IssueID, domain.CloseIssueInput{Reason: "second"}); err != nil {
			t.Fatalf("%s: CloseIssue(again): %v", b.name, err)
		}
		second, err := b.repo.Issue(context.Background(), created.IssueID)
		if err != nil {
			t.Fatalf("%s: Issue: %v", b.name, err)
		}

		if !second.ClosedAt.Equal(first.ClosedAt) {
			t.Errorf("%s: second close re-stamped ClosedAt: %v -> %v", b.name, first.ClosedAt, second.ClosedAt)
		}
		if second.CloseReason != first.CloseReason {
			t.Errorf("%s: second close rewrote the reason: %q -> %q", b.name, first.CloseReason, second.CloseReason)
		}
	}
}

// TestUpdateDedupesLabelsConformance pins the label dedupe on update. Both
// backends dedupe on create; the memory backend copied an update's labels
// verbatim, so a duplicate reached the board that production would have
// collapsed.
func TestUpdateDedupesLabelsConformance(t *testing.T) {
	for _, b := range freshBackends(t) {
		created, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{Title: "labelled"})
		if err != nil {
			t.Fatalf("%s: CreateIssue: %v", b.name, err)
		}
		if err := b.repo.UpdateIssue(context.Background(), created.IssueID, domain.UpdateIssueInput{
			Labels: []string{"alpha", "beta", "alpha"},
		}); err != nil {
			t.Fatalf("%s: UpdateIssue: %v", b.name, err)
		}

		detail, err := b.repo.Issue(context.Background(), created.IssueID)
		if err != nil {
			t.Fatalf("%s: Issue: %v", b.name, err)
		}
		if got := detail.Summary.Labels; !equalStrings(got, []string{"alpha", "beta"}) {
			t.Errorf("%s: labels after update = %v, want [alpha beta]", b.name, got)
		}
	}
}

// TestAddLabelsKeepsTheOtherLabelsConformance pins the add-label write the
// agent link takes: the label joins the set the issue has, which no write
// replaces, and adding a label it has already writes no second one.
func TestAddLabelsKeepsTheOtherLabelsConformance(t *testing.T) {
	for _, b := range freshBackends(t) {
		created, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{Title: "linked", Labels: []string{"alpha"}})
		if err != nil {
			t.Fatalf("%s: CreateIssue: %v", b.name, err)
		}
		for range 2 {
			if err := b.repo.UpdateIssue(context.Background(), created.IssueID, domain.UpdateIssueInput{
				AddLabels: []string{"agent-session:s-1"},
			}); err != nil {
				t.Fatalf("%s: UpdateIssue: %v", b.name, err)
			}
		}

		detail, err := b.repo.Issue(context.Background(), created.IssueID)
		if err != nil {
			t.Fatalf("%s: Issue: %v", b.name, err)
		}
		if got := detail.Summary.Labels; !equalStrings(got, []string{"agent-session:s-1", "alpha"}) && !equalStrings(got, []string{"alpha", "agent-session:s-1"}) {
			t.Errorf("%s: labels after the add = %v, want alpha and agent-session:s-1", b.name, got)
		}
	}
}

// TestClearLabelsThenAddConformance pins that a clear starts from no labels and
// the added and removed labels of the same write still apply.
func TestClearLabelsThenAddConformance(t *testing.T) {
	for _, b := range freshBackends(t) {
		created, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{Title: "cleared", Labels: []string{"alpha", "beta"}})
		if err != nil {
			t.Fatalf("%s: CreateIssue: %v", b.name, err)
		}
		if err := b.repo.UpdateIssue(context.Background(), created.IssueID, domain.UpdateIssueInput{
			ClearLabels:  true,
			AddLabels:    []string{"gamma", "delta"},
			RemoveLabels: []string{"delta"},
		}); err != nil {
			t.Fatalf("%s: UpdateIssue: %v", b.name, err)
		}
		detail, err := b.repo.Issue(context.Background(), created.IssueID)
		if err != nil {
			t.Fatalf("%s: Issue: %v", b.name, err)
		}
		if got := detail.Summary.Labels; !equalStrings(got, []string{"gamma"}) {
			t.Errorf("%s: labels = %v, want [gamma]", b.name, got)
		}
	}
}

// TestCloseReasonLimitConformance pins the longest close reason, in characters
// and not in bytes, and that a refused close leaves the issue open.
func TestCloseReasonLimitConformance(t *testing.T) {
	const limit = 4096
	for _, b := range freshBackends(t) {
		created, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{Title: "long reason"})
		if err != nil {
			t.Fatalf("%s: CreateIssue: %v", b.name, err)
		}
		err = b.repo.CloseIssue(context.Background(), created.IssueID, domain.CloseIssueInput{Reason: strings.Repeat("ä", limit+1)})
		var repoErr domain.RepositoryError
		if !errors.As(err, &repoErr) || repoErr.Code != domain.ErrorCodeValidationFailed {
			t.Fatalf("%s: CloseIssue over the limit = %v, want code %q", b.name, err, domain.ErrorCodeValidationFailed)
		}
		if want := "close_reason: must be at most 4096 characters, got 4097"; repoErr.Message != want {
			t.Errorf("%s: message = %q, want %q", b.name, repoErr.Message, want)
		}
		detail, err := b.repo.Issue(context.Background(), created.IssueID)
		if err != nil {
			t.Fatalf("%s: Issue: %v", b.name, err)
		}
		if detail.Summary.Status == domain.StatusClosed {
			t.Errorf("%s: a refused close closed the issue", b.name)
		}
		if err := b.repo.CloseIssue(context.Background(), created.IssueID, domain.CloseIssueInput{Reason: strings.Repeat("ä", limit)}); err != nil {
			t.Errorf("%s: CloseIssue at the limit: %v", b.name, err)
		}
	}
}

// TestRemoveLabelsKeepsTheOtherLabelsConformance pins the label write the
// issue editor takes: a removed label leaves the set, and a label the write
// does not name stays, an agent link among them.
func TestRemoveLabelsKeepsTheOtherLabelsConformance(t *testing.T) {
	for _, b := range freshBackends(t) {
		created, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{
			Title:  "edited",
			Labels: []string{"alpha", "beta", "agent-session:s-1"},
		})
		if err != nil {
			t.Fatalf("%s: CreateIssue: %v", b.name, err)
		}
		if err := b.repo.UpdateIssue(context.Background(), created.IssueID, domain.UpdateIssueInput{
			AddLabels:    []string{"gamma"},
			RemoveLabels: []string{"alpha"},
		}); err != nil {
			t.Fatalf("%s: UpdateIssue: %v", b.name, err)
		}

		detail, err := b.repo.Issue(context.Background(), created.IssueID)
		if err != nil {
			t.Fatalf("%s: Issue: %v", b.name, err)
		}
		got := slices.Sorted(slices.Values(detail.Summary.Labels))
		if want := []string{"agent-session:s-1", "beta", "gamma"}; !equalStrings(got, want) {
			t.Errorf("%s: labels after the edit = %v, want %v", b.name, got, want)
		}
	}
}

// TestSearchByLabelContainsConformance pins the read the Agents tab takes: the
// issues with a label that contains the text, without case, closed ones too
// when asked, and with every other filter still applied.
func TestSearchByLabelContainsConformance(t *testing.T) {
	ctx := context.Background()
	for _, b := range freshBackends(t) {
		for _, input := range []domain.CreateIssueInput{
			{Title: "linked", Labels: []string{"alpha", "agent-session:s-1"}},
			{Title: "linked twice", Labels: []string{"agent-session:s-2", "agent-session:s-3"}},
			{Title: "unlinked", Labels: []string{"alpha"}},
			{Title: "bare"},
		} {
			if _, err := b.repo.CreateIssue(ctx, input); err != nil {
				t.Fatalf("%s: CreateIssue %q: %v", b.name, input.Title, err)
			}
		}
		closed, err := b.repo.CreateIssue(ctx, domain.CreateIssueInput{Title: "linked and closed", Labels: []string{"agent-session:s-4"}})
		if err != nil {
			t.Fatalf("%s: CreateIssue: %v", b.name, err)
		}
		if err := b.repo.CloseIssue(ctx, closed.IssueID, domain.CloseIssueInput{Reason: "done"}); err != nil {
			t.Fatalf("%s: CloseIssue: %v", b.name, err)
		}

		for _, tc := range []struct {
			query domain.SearchIssuesQuery
			want  []string
		}{
			{domain.SearchIssuesQuery{LabelContains: "AGENT-SESSION:"}, []string{"linked", "linked twice"}},
			{domain.SearchIssuesQuery{LabelContains: "agent-session:", IncludeClosed: true}, []string{"linked", "linked and closed", "linked twice"}},
			{domain.SearchIssuesQuery{LabelContains: "agent-session:", Labels: []string{"alpha"}}, []string{"linked"}},
			{domain.SearchIssuesQuery{LabelContains: "agent-session:", Text: "twice"}, []string{"linked twice"}},
		} {
			page, err := b.repo.Search(ctx, tc.query)
			if err != nil {
				t.Fatalf("%s: Search %+v: %v", b.name, tc.query, err)
			}
			var got []string
			for _, result := range page.Results {
				got = append(got, result.Issue.Title)
			}
			sort.Strings(got)
			if !equalStrings(got, tc.want) {
				t.Errorf("%s: Search %+v = %v, want %v", b.name, tc.query, got, tc.want)
			}
		}
	}
}

// TestSearchPagingConformance pins what a paged search reports about the
// matches it did not return: the window holds what Limit and Offset leave, and
// Total counts every match. The rule belongs to both backends or the parity
// claim in repository.go is prose.
func TestSearchPagingConformance(t *testing.T) {
	const matches = 3

	cases := []struct {
		name        string
		limit       int
		offset      int
		wantResults int
	}{
		{"no limit returns every match", 0, 0, matches},
		{"window shorter than the match set", 2, 0, 2},
		{"offset window stopping one short", 1, 1, 1},
		{"window exactly the match set", matches, 0, matches},
		{"last window reaching the end", 2, 2, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, b := range freshBackends(t) {
				for i := 0; i < matches; i++ {
					if _, err := b.repo.CreateIssue(context.Background(), domain.CreateIssueInput{
						Title: fmt.Sprintf("sprocket %d", i+1),
					}); err != nil {
						t.Fatalf("%s: CreateIssue: %v", b.name, err)
					}
				}

				page, err := b.repo.Search(context.Background(), domain.SearchIssuesQuery{
					Text:   "sprocket",
					Limit:  tc.limit,
					Offset: tc.offset,
				})
				if err != nil {
					t.Fatalf("%s: Search: %v", b.name, err)
				}

				if len(page.Results) != tc.wantResults {
					t.Errorf("%s: Search(limit=%d offset=%d) returned %d results, want %d",
						b.name, tc.limit, tc.offset, len(page.Results), tc.wantResults)
				}
				if got := page.Metadata.Total; got != matches {
					t.Errorf("%s: Total = %d, want every match in scope, %d (limit=%d offset=%d)",
						b.name, got, matches, tc.limit, tc.offset)
				}
			}
		})
	}
}

// sessionSeed is one issue of the comment-session seed: its title, its status
// and the sessions of its comments in order ("" is a comment a person wrote).
type sessionSeed struct {
	title    string
	status   string
	sessions []string
}

var sessionSeeds = []sessionSeed{
	{title: "Agent at work", status: "in_progress", sessions: []string{"s-1", "", "s-2", "s-1"}},
	{title: "Person at work", status: "in_progress", sessions: []string{""}},
	{title: "Waiting work", status: "open", sessions: []string{"s-3"}},
}

func buildMemoryBackendWithSessions(t *testing.T) repository.Repository {
	t.Helper()
	r := memory.New()
	for i, s := range sessionSeeds {
		id := fmt.Sprintf("m-%d", i+1)
		r.Seed(memory.Issue{ID: id, Title: s.title, Status: s.status})
		for _, session := range s.sessions {
			comment := memory.Comment{Author: "ada", Body: "note"}
			if session != "" {
				comment.Agent, comment.Session = "claude-code", session
			}
			r.SeedComments(id, comment)
		}
	}
	return r
}

func buildTaskmgrBackendWithSessions(t *testing.T) repository.Repository {
	t.Helper()
	store := newTaskmgrStore(t)
	r := taskmgr.New(store, taskmgr.WithAuthor("tester"))
	ctx := context.Background()
	for _, s := range sessionSeeds {
		res, err := r.CreateIssue(ctx, domain.CreateIssueInput{Title: s.title})
		if err != nil {
			t.Fatalf("CreateIssue(%q): %v", s.title, err)
		}
		if err := r.UpdateIssue(ctx, res.IssueID, domain.UpdateIssueInput{Status: strPtr(s.status)}); err != nil {
			t.Fatalf("UpdateIssue(%q): %v", s.title, err)
		}
		for _, session := range s.sessions {
			by := tasks.Actor{Name: "ada"}
			if session != "" {
				by.Agent, by.Session = "claude-code", session
			}
			if _, err := store.AddComment(res.IssueID, by, "note"); err != nil {
				t.Fatalf("AddComment(%q): %v", s.title, err)
			}
		}
	}
	return r
}

// TestInProgressSessionsConformance pins that both backends report the
// distinct comment sessions of an In Progress issue, in comment order, and no
// entry for an issue without one or for an issue that is not In Progress. The
// detail of the issue carries the agent and the session of each comment.
func TestInProgressSessionsConformance(t *testing.T) {
	for _, b := range []struct {
		name string
		repo repository.Repository
	}{
		{"memory", buildMemoryBackendWithSessions(t)},
		{"taskmgr", buildTaskmgrBackendWithSessions(t)},
	} {
		data, err := b.repo.Dashboard(context.Background(), repository.DashboardOptions{})
		if err != nil {
			t.Fatalf("%s: Dashboard: %v", b.name, err)
		}
		agentAtWork := issueIDByTitle(t, b.repo, "Agent at work")

		if len(data.InProgressSessions) != 1 {
			t.Errorf("%s: InProgressSessions = %v, want one entry, for %q", b.name, data.InProgressSessions, agentAtWork)
		}
		if got, want := data.InProgressSessions[agentAtWork], []string{"s-1", "s-2"}; !equalStrings(got, want) {
			t.Errorf("%s: InProgressSessions[%q] = %v, want %v", b.name, agentAtWork, got, want)
		}

		detail, err := b.repo.Issue(context.Background(), agentAtWork)
		if err != nil {
			t.Fatalf("%s: Issue: %v", b.name, err)
		}
		if first := detail.Comments[0]; first.Agent != "claude-code" || first.Session != "s-1" {
			t.Errorf("%s: first comment agent/session = %q/%q, want claude-code/s-1", b.name, first.Agent, first.Session)
		}
		if second := detail.Comments[1]; second.Agent != "" || second.Session != "" {
			t.Errorf("%s: second comment agent/session = %q/%q, want none", b.name, second.Agent, second.Session)
		}
	}
}

// TestCommentsComeInTheOrderWrittenConformance pins the order Detail draws
// comments from: oldest first, in the order the store wrote them, also within
// one second, where the time alone cannot order them.
func TestCommentsComeInTheOrderWrittenConformance(t *testing.T) {
	ctx := context.Background()
	written := []string{"first", "second", "third", "fourth"}
	for _, b := range freshBackends(t) {
		created, err := b.repo.CreateIssue(ctx, domain.CreateIssueInput{Title: "discussed"})
		if err != nil {
			t.Fatalf("%s: CreateIssue: %v", b.name, err)
		}
		for _, body := range written {
			if err := b.repo.AddComment(ctx, created.IssueID, domain.AddCommentInput{Body: body}); err != nil {
				t.Fatalf("%s: AddComment(%q): %v", b.name, body, err)
			}
		}

		detail, err := b.repo.Issue(ctx, created.IssueID)
		if err != nil {
			t.Fatalf("%s: Issue: %v", b.name, err)
		}
		var got []string
		for _, comment := range detail.Comments {
			got = append(got, comment.Body)
		}
		if !equalStrings(got, written) {
			t.Errorf("%s: comments = %v, want %v", b.name, got, written)
		}
	}
}

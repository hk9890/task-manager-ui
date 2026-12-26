package core

import (
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/domain"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
)

func TestTheFormOfANewIssue(t *testing.T) {
	t.Parallel()

	catalogs := memoryrepo.DefaultCatalogs()
	form := CreateIssueForm(catalogs)
	if form.Before != form.Values || form.Values.Priority != DefaultPriority || form.Values.Type != catalogs.Types[0].Name {
		t.Errorf("the form opens with %+v and shows %+v", form.Before, form.Values)
	}
	if len(form.Statuses) != len(catalogs.Statuses) || !slices.Contains(form.Statuses, "deferred") {
		t.Errorf("the statuses are %v", form.Statuses)
	}
}

func TestAFormKeepsAValueThatTheStoreDoesNotOffer(t *testing.T) {
	t.Parallel()

	issue := domain.IssueDetail{
		Summary:     domain.IssueSummary{ID: "tm-1", Status: "parked", Type: "legacy", Priority: 9},
		Description: "a\r\nb\rc",
	}
	form, err := EditIssueForm(issue, memoryrepo.DefaultCatalogs(), true)
	if err != nil {
		t.Fatal(err)
	}
	if form.Types[0] != "legacy" || form.Statuses[0] != "parked" || !slices.Contains(form.Statuses, domain.StatusClosed) {
		t.Errorf("the choices are %v and %v", form.Types, form.Statuses)
	}
	if form.Before.Priority != LastPriority || form.Before.Text != "a\nb\nc" || form.Values.Text != form.Before.Text {
		t.Errorf("the form opens with %+v", form.Before)
	}
	// An issue with no type opens on the first choice, and that is no change.
	issue.Summary.Type = ""
	if form, _ := EditIssueForm(issue, memoryrepo.DefaultCatalogs(), false); form.Before.Type == "" || form.Before != form.Values {
		t.Errorf("no type: the form opens with %+v and shows %+v", form.Before, form.Values)
	}
}

func TestAFormThatClosesKeepsTheRealStatus(t *testing.T) {
	t.Parallel()

	issue := domain.IssueDetail{Summary: domain.IssueSummary{ID: "tm-1", Status: "in_progress", Type: "task"}}
	form, err := EditIssueForm(issue, memoryrepo.DefaultCatalogs(), true)
	if err != nil || form.Before.Status != "in_progress" || form.Values.Status != domain.StatusClosed {
		t.Fatalf("the form opens on %q and shows %q, %v", form.Before.Status, form.Values.Status, err)
	}
	if shown, readOnly := form.Before.ReasonField(form.Values.Status); !shown || readOnly {
		t.Errorf("the reason of a close: shown %v, read-only %v", shown, readOnly)
	}
	if shown, _ := form.Before.ReasonField("open"); shown {
		t.Error("the reason shows on an open issue")
	}

	issue.Summary.Status = domain.StatusClosed
	if _, err := EditIssueForm(issue, memoryrepo.DefaultCatalogs(), true); !errors.Is(err, ErrIssueClosed) {
		t.Errorf("a close of a closed issue: %v", err)
	}
	form, err = EditIssueForm(issue, memoryrepo.DefaultCatalogs(), false)
	if err != nil {
		t.Fatal(err)
	}
	if shown, readOnly := form.Before.ReasonField(domain.StatusClosed); !shown || !readOnly {
		t.Errorf("the reason of an issue closed before: shown %v, read-only %v", shown, readOnly)
	}
}

// An error that is no repository error did not come from a write, so it is
// not recorded as one.
func TestAnErrorThatIsNoRepositoryErrorIsNoWriteFailure(t *testing.T) {
	t.Parallel()

	var logs strings.Builder
	log := slog.New(slog.NewTextHandler(&logs, nil))
	LogWriteFailure(log, "tm-1", errors.New("the agent host reported no session"))
	if logs.Len() != 0 {
		t.Errorf("logged %q, want nothing", logs.String())
	}
}

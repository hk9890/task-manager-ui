package core

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository/nostore"
)

func TestStoreMissingIsTheNoStoreFailureOnly(t *testing.T) {
	t.Parallel()

	if err := nostore.New().HealthCheck(context.Background()); !StoreMissing(err) {
		t.Errorf("StoreMissing(%v): got false for the no-store repository", err)
	}
	for _, err := range []error{nil, errors.New("read failed"), domain.RepositoryError{Code: domain.ErrorCodeTimeout}} {
		if StoreMissing(err) {
			t.Errorf("StoreMissing(%v): got true, want false", err)
		}
	}
}

// The link comes first: with a link that opened no store there is none to
// check. The text of a link is untrusted, and is cleaned.
func TestProblemNamesTheTwoStartupErrors(t *testing.T) {
	missing := nostore.New().HealthCheck(context.Background())
	for _, tc := range []struct {
		name   string
		start  Startup
		health error
		title  string
		text   string
	}{
		{"no problem", Startup{}, nil, "", ""},
		{"a failure that is none of the two", Startup{}, errors.New("disk"), "", ""},
		{"no store", Startup{}, missing, "No task-manager store here", "taskmgr init"},
		{"a link", Startup{LinkError: "bad\x1b[31m link\nsecond line"}, missing, "Cannot open the link", "bad [31m link\nsecond line"},
	} {
		title, text := tc.start.Problem(tc.health)
		if title != tc.title || !strings.Contains(text, tc.text) || (tc.title == "" && text != "") {
			t.Errorf("%s: got %q, %q", tc.name, title, text)
		}
	}
}

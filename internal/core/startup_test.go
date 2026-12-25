package core

import (
	"context"
	"errors"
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

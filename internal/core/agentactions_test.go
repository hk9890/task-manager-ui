package core

import (
	"context"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

// A session that makes no valid label was never linked: the unlink searches
// and writes nothing.
func TestTheUnlinkOfASessionThatMakesNoLabelWritesNothing(t *testing.T) {
	t.Parallel()

	repo := fakes.NewTracked()
	unlinked, err := UnlinkAgent(context.Background(), repo, "Not A Session!")
	if unlinked != nil || err != nil {
		t.Errorf("UnlinkAgent = %v, %v; want nothing", unlinked, err)
	}
	if calls := repo.Calls(); len(calls) != 0 {
		t.Errorf("repository calls = %+v, want none", calls)
	}
}

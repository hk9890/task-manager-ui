package core

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

// linkedTo is the link label of session.
func linkedTo(t *testing.T, session string) string {
	t.Helper()
	label, err := agent.LinkLabel(session)
	if err != nil {
		t.Fatal(err)
	}
	return label
}

func storedLabels(t *testing.T, repo *fakes.TrackedRepository, id string) []string {
	t.Helper()
	issue, err := repo.Memory.Issue(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return issue.Summary.Labels
}

// Each reason names its cause, and the missing host comes before the missing
// path. Only AgentsAbsent looks at the last poll.
func TestTheReasonWhyAgentsAreOffNamesTheCause(t *testing.T) {
	t.Parallel()

	host := &fakes.FakeAgentHost{}
	for name, tc := range map[string]struct {
		services    Services
		rootMissing bool
		pollErr     error
		absent, off string
	}{
		"no host":         {services: Services{}, absent: "no agent host", off: "No agent host"},
		"no project path": {services: Services{Agents: host}, absent: "no project path", off: "no project path"},
		"root missing": {
			services: Services{Agents: host, ProjectRoot: "/project"}, rootMissing: true,
			absent: "not accessible: /project", off: "not accessible: /project",
		},
		"no project of the host": {
			services: Services{Agents: host, ProjectRoot: "/project"}, pollErr: fmt.Errorf("list: %w", agent.ErrNoProject),
			absent: "/project is no project of the agent host",
		},
		"failed poll": {
			services: Services{Agents: host, ProjectRoot: "/project"}, pollErr: errors.New("exit status 1"),
			absent: "the agent host failed: exit status 1",
		},
		"nothing": {services: Services{Agents: host, ProjectRoot: "/project"}},
	} {
		absent := tc.services.AgentsAbsent(tc.rootMissing, tc.pollErr)
		if !strings.Contains(absent, tc.absent) || (absent == "") != (tc.absent == "") {
			t.Errorf("%s: AgentsAbsent = %q, want %q in it", name, absent, tc.absent)
		}
		off := tc.services.AgentsOff(tc.rootMissing)
		if !strings.Contains(off, tc.off) || (off == "") != (tc.off == "") {
			t.Errorf("%s: AgentsOff = %q, want %q in it", name, off, tc.off)
		}
	}
}

// The agent is open once the resume succeeded, so a failed focus still
// returns it.
func TestAResumeWhoseFocusFailsReturnsTheAgent(t *testing.T) {
	t.Parallel()

	focusErr := errors.New("no window")
	host := &fakes.FakeAgentHost{Resumed: idleAgent, FocusErr: focusErr}
	got, err := ResumeAgent(context.Background(), host, "/project", idleAgent.Session)
	if got != idleAgent || !errors.Is(err, focusErr) {
		t.Errorf("ResumeAgent = %+v, %v; want the agent and the focus error", got, err)
	}
}

func TestAFailedResumeFocusesNothing(t *testing.T) {
	t.Parallel()

	resumeErr := errors.New("no such session")
	host := &fakes.FakeAgentHost{ResumeErr: resumeErr}
	if _, err := ResumeAgent(context.Background(), host, "/project", "s-4"); !errors.Is(err, resumeErr) {
		t.Errorf("error = %v, want the resume error", err)
	}
	if calls := host.Calls(); len(calls) != 1 || calls[0].Method != "Resume" {
		t.Errorf("host calls = %+v, want the resume alone", calls)
	}
}

// A refused close leaves the agent open, so its issues stay linked.
func TestARefusedCloseUnlinksNothing(t *testing.T) {
	t.Parallel()

	repo := fakes.NewTracked()
	repo.Memory.Seed(memory.Issue{ID: "demo-1", Title: "Linked", Labels: []string{linkedTo(t, idleAgent.Session)}})
	refused := errors.New("the agent runs")
	host := &fakes.FakeAgentHost{CloseErr: refused}

	unlinked, closeErr, unlinkErr := CloseAgent(context.Background(), host, repo, idleAgent, false)
	if unlinked != nil || !errors.Is(closeErr, refused) || unlinkErr != nil {
		t.Errorf("CloseAgent = %v, %v, %v; want the refusal alone", unlinked, closeErr, unlinkErr)
	}
	if calls := repo.Calls(); len(calls) != 0 {
		t.Errorf("repository calls = %+v, want none", calls)
	}
}

// A close removes the link label of the closed agent only, and from the open
// issues only: the store refuses a change to a closed one.
func TestACloseRemovesTheLinkFromTheOpenIssues(t *testing.T) {
	t.Parallel()

	link, other := linkedTo(t, idleAgent.Session), linkedTo(t, runningAgent.Session)
	repo := fakes.NewTracked()
	repo.Memory.Seed(memory.Issue{ID: "demo-1", Title: "Linked", Labels: []string{"ui", link, other}})
	repo.Memory.Seed(memory.Issue{ID: "demo-2", Title: "Closed", Status: domain.StatusClosed, Labels: []string{link}})
	repo.Memory.Seed(memory.Issue{ID: "demo-3", Title: "Not linked", Labels: []string{other}})
	host := &fakes.FakeAgentHost{}

	unlinked, closeErr, unlinkErr := CloseAgent(context.Background(), host, repo, idleAgent, true)
	if !reflect.DeepEqual(unlinked, []string{"demo-1"}) || closeErr != nil || unlinkErr != nil {
		t.Errorf("CloseAgent = %v, %v, %v; want demo-1 unlinked", unlinked, closeErr, unlinkErr)
	}
	if calls := host.Calls(); len(calls) != 1 || calls[0].Arg != idleAgent.Ref || !calls[0].Force {
		t.Errorf("host calls = %+v, want one forced close of the agent", calls)
	}
	if got := storedLabels(t, repo, "demo-1"); slices.Contains(got, link) || !slices.Contains(got, "ui") || !slices.Contains(got, other) {
		t.Errorf("labels = %v, want only the link of the closed agent removed", got)
	}
}

// The agent is closed when the unlink fails: the two errors stay apart.
func TestAFailedUnlinkAfterACloseIsNotACloseError(t *testing.T) {
	t.Parallel()

	repo := fakes.NewTracked()
	repo.Memory.Seed(memory.Issue{ID: "demo-1", Title: "Linked", Labels: []string{linkedTo(t, idleAgent.Session)}})
	busy := errors.New("the store is busy")
	repo.SetError(fakes.MethodUpdateIssue, busy)

	unlinked, closeErr, unlinkErr := CloseAgent(context.Background(), &fakes.FakeAgentHost{}, repo, idleAgent, false)
	if len(unlinked) != 0 || closeErr != nil || !errors.Is(unlinkErr, busy) {
		t.Errorf("CloseAgent = %v, %v, %v; want the unlink error alone", unlinked, closeErr, unlinkErr)
	}
}

func TestALinkGoesOnAfterAnIssueThatFails(t *testing.T) {
	t.Parallel()

	repo := fakes.NewTracked()
	repo.Memory.Seed(memory.Issue{ID: "demo-1", Title: "Open", Labels: []string{"ui"}})

	err := LinkAgent(context.Background(), repo, idleAgent.Session, []string{"demo-missing", "demo-1"})
	if err == nil || !strings.Contains(err.Error(), "demo-missing") {
		t.Errorf("error = %v, want one that names the issue that failed", err)
	}
	if got := storedLabels(t, repo, "demo-1"); !slices.Contains(got, "ui") || !slices.Contains(got, linkedTo(t, idleAgent.Session)) {
		t.Errorf("labels = %v, want the link added to the label it had", got)
	}
}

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

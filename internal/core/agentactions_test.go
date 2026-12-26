package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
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
	gone := agent.GoneAgent(idleAgent.Session)
	got := ResumeAgent(context.Background(), host, "/project", gone)
	if got.Gone != gone || got.Agent != idleAgent || !errors.Is(got.Err, focusErr) {
		t.Errorf("ResumeAgent = %+v; want the agent and the focus error", got)
	}
}

func TestAFailedResumeFocusesNothing(t *testing.T) {
	t.Parallel()

	resumeErr := errors.New("no such session")
	host := &fakes.FakeAgentHost{ResumeErr: resumeErr}
	if got := ResumeAgent(context.Background(), host, "/project", agent.GoneAgent("s-4")); !errors.Is(got.Err, resumeErr) {
		t.Errorf("error = %v, want the resume error", got.Err)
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

	closed := CloseAgent(context.Background(), host, repo, idleAgent, false)
	if closed.Agent != idleAgent || closed.Unlinked != nil || !errors.Is(closed.Err, refused) || closed.UnlinkErr != nil {
		t.Errorf("CloseAgent = %+v; want the refusal alone", closed)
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

	closed := CloseAgent(context.Background(), host, repo, idleAgent, true)
	if want := (AgentClosed{Agent: idleAgent, Unlinked: []string{"demo-1"}}); !reflect.DeepEqual(closed, want) {
		t.Errorf("CloseAgent = %+v; want demo-1 unlinked", closed)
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

	closed := CloseAgent(context.Background(), &fakes.FakeAgentHost{}, repo, idleAgent, false)
	if len(closed.Unlinked) != 0 || closed.Err != nil || !errors.Is(closed.UnlinkErr, busy) {
		t.Errorf("CloseAgent = %+v; want the unlink error alone", closed)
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
	unlinked := UnlinkAgent(context.Background(), repo, agent.GoneAgent("Not A Session!"))
	if unlinked.Unlinked != nil || unlinked.Err != nil {
		t.Errorf("UnlinkAgent = %+v; want nothing", unlinked)
	}
	if calls := repo.Calls(); len(calls) != 0 {
		t.Errorf("repository calls = %+v, want none", calls)
	}
}

// What follows a close is the same whether or not the unlink after it worked: the
// agent is not live any more. Only an agent with no link left goes off a copy of
// the issues. In a store that was left, the report alone follows.
func TestAClosedAgentIsNotLiveAlsoWhenItsUnlinkFailed(t *testing.T) {
	t.Parallel()

	refused := domain.RepositoryError{Code: domain.ErrorCodeTimeout, Operation: "update issue", Message: "store busy"}
	for name, tc := range map[string]struct {
		closed  AgentClosed
		steps   []string
		live    []agent.Agent
		report  string
		outcome Outcome
		records int
	}{
		"closed": {
			closed: AgentClosed{Agent: idleAgent, Unlinked: []string{"demo-1"}},
			steps:  []string{"reload demo-1", "drop links Tab 4", "show agents", "poll"}, live: []agent.Agent{runningAgent},
			report: "Closed Tab 4", outcome: OutcomeDone,
		},
		"linked to no issue": {
			closed: AgentClosed{Agent: idleAgent},
			steps:  []string{"drop links Tab 4", "show agents", "poll"}, live: []agent.Agent{runningAgent},
			report: "Closed Tab 4", outcome: OutcomeDone,
		},
		"unlink failed": {
			closed: AgentClosed{Agent: idleAgent, Unlinked: []string{"demo-1"}, UnlinkErr: fmt.Errorf("demo-2: %w", refused)},
			steps:  []string{"reload demo-1", "show agents", "poll"}, live: []agent.Agent{runningAgent},
			report: "Closed Tab 4, but could not unlink it from demo-2: update issue: store busy", outcome: OutcomeFailed, records: 1,
		},
		"close refused": {
			closed: AgentClosed{Agent: idleAgent, Err: errors.New("the agent runs")}, live: []agent.Agent{runningAgent, idleAgent},
			report: "Could not close Tab 4: the agent runs", outcome: OutcomeFailed,
		},
	} {
		for _, open := range []bool{true, false} {
			steps, live := tc.steps, tc.live
			if !open {
				steps, live = nil, []agent.Agent{runningAgent, idleAgent}
			}
			log := &bytes.Buffer{}
			agents := polled(t, runningAgent, idleAgent)

			work := ApplyClose(slog.New(slog.NewTextHandler(log, nil)), agents, tc.closed, open)

			name := fmt.Sprintf("%s, store open %v", name, open)
			assertSteps(t, name, work, append(slices.Clone(steps), "report")...)
			if !reflect.DeepEqual(agents.Live(), live) {
				t.Errorf("%s: live = %+v, want %+v", name, agents.Live(), live)
			}
			if report := reported(work); report.Report != tc.report || report.Outcome != tc.outcome || report.Conv != nil {
				t.Errorf("%s: report = %+v, want %q", name, report, tc.report)
			}
			if got := strings.Count(log.String(), "issue write failed"); got != tc.records {
				t.Errorf("%s: %d records of a refused write, want %d", name, got, tc.records)
			}
		}
	}
}

// An unlink changes no live agent, so it starts no poll and outdates none.
func TestAnUnlinkLeavesTheLiveAgentsAlone(t *testing.T) {
	t.Parallel()

	refused := domain.RepositoryError{Code: domain.ErrorCodeTimeout, Operation: "update issue", Message: "store busy"}
	gone := agent.Agent{Session: "s-gone", Label: "Tab 7", Status: agent.Gone}
	log := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(log, nil))

	done := AgentUnlinked{Agent: gone, Unlinked: []string{"demo-1", "demo-2"}}
	work := ApplyUnlink(logger, done, true)
	assertSteps(t, "unlinked", work, "reload demo-1 demo-2", "drop links Tab 7", "report")
	if report := reported(work); report.Report != "Unlinked Tab 7" || report.Outcome != OutcomeDone {
		t.Errorf("report = %+v, want the unlink", report)
	}
	assertSteps(t, "unlinked in a store left", ApplyUnlink(logger, done, false), "report")

	work = ApplyUnlink(logger, AgentUnlinked{Agent: gone, Unlinked: []string{"demo-1"}, Err: refused}, true)
	assertSteps(t, "failed", work, "reload demo-1", "report")
	if report := reported(work); report.Report != "Could not unlink Tab 7: update issue: store busy" || report.Outcome != OutcomeFailed {
		t.Errorf("report = %+v, want the refusal", report)
	}
	if got := strings.Count(log.String(), "issue write failed"); got != 1 {
		t.Errorf("%d records of a refused write, want 1:\n%s", got, log)
	}
}

// A resumed agent is live before a poll lists it, also when only the focus failed.
// The end of the resume frees its session in each case, also after a store switch.
func TestAResumedAgentIsLiveAtOnce(t *testing.T) {
	t.Parallel()

	gone := agent.Agent{Session: idleAgent.Session, Label: "Tab 7", Status: agent.Gone}
	for name, tc := range map[string]struct {
		resumed AgentResumed
		left    bool
		steps   []string
		live    []agent.Agent
		report  string
		outcome Outcome
	}{
		"resumed": {
			resumed: AgentResumed{Agent: idleAgent}, steps: []string{"show agents", "poll", "report"}, live: []agent.Agent{idleAgent},
			report: "Resumed Tab 7", outcome: OutcomeDone,
		},
		"focus failed": {
			resumed: AgentResumed{Agent: idleAgent, Err: errors.New("no window")}, steps: []string{"show agents", "poll", "report"}, live: []agent.Agent{idleAgent},
			report: "Could not resume Tab 7: no window", outcome: OutcomeFailed,
		},
		"resume failed": {
			resumed: AgentResumed{Err: errors.New("no such session")}, steps: []string{"report"},
			report: "Could not resume Tab 7: no such session", outcome: OutcomeFailed,
		},
		"store left": {
			resumed: AgentResumed{Agent: idleAgent}, left: true, steps: []string{"report"},
			report: "Resumed Tab 7", outcome: OutcomeDone,
		},
	} {
		agents := polled(t)
		agents.BeginResume(gone.Session)
		tc.resumed.Gone = gone

		work := ApplyResume(agents, tc.resumed, !tc.left)

		assertSteps(t, name, work, tc.steps...)
		if report := reported(work); report.Report != tc.report || report.Outcome != tc.outcome {
			t.Errorf("%s: report = %+v, want %q", name, report, tc.report)
		}
		if !slices.Equal(agents.Live(), tc.live) || agents.Resuming(gone.Session) {
			t.Errorf("%s: live = %+v, resuming %v; want %+v and the resume ended", name, agents.Live(), agents.Resuming(gone.Session), tc.live)
		}
	}
}

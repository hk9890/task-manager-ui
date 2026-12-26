package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
	memoryrepo "github.com/hk9890/task-manager-ui/internal/repository/memory"
	"github.com/hk9890/task-manager-ui/internal/testing/fakes"
)

// steppedHost is an agent host whose calls of one method wait until the test
// lets them go on.
type steppedHost struct {
	*fakes.FakeAgentHost
	method string
	step   chan struct{}

	mu    sync.Mutex
	ended []error
}

func (h *steppedHost) wait(ctx context.Context, method string) error {
	if method != h.method {
		return nil
	}
	var err error
	select {
	case <-h.step:
	case <-ctx.Done():
		err = ctx.Err()
	}
	h.mu.Lock()
	h.ended = append(h.ended, err)
	h.mu.Unlock()
	return err
}

func (h *steppedHost) List(ctx context.Context, root string) ([]agent.Agent, error) {
	agents, err := h.FakeAgentHost.List(ctx, root)
	return agents, errors.Join(err, h.wait(ctx, "List"))
}

func (h *steppedHost) Read(ctx context.Context, a agent.Agent) (string, error) {
	said, err := h.FakeAgentHost.Read(ctx, a)
	return said, errors.Join(err, h.wait(ctx, "Read"))
}

func (h *steppedHost) Start(ctx context.Context, spec agent.Spec) (agent.Agent, error) {
	started, err := h.FakeAgentHost.Start(ctx, spec)
	return started, errors.Join(err, h.wait(ctx, "Start"))
}

func (h *steppedHost) Wait(ctx context.Context, a agent.Agent) (agent.Status, error) {
	status, err := h.FakeAgentHost.Wait(ctx, a)
	return status, errors.Join(err, h.wait(ctx, "Wait"))
}

func (h *steppedHost) Resume(ctx context.Context, root, session string) (agent.Agent, error) {
	resumed, err := h.FakeAgentHost.Resume(ctx, root, session)
	return resumed, errors.Join(err, h.wait(ctx, "Resume"))
}

// workingHost is a steppedHost whose agents end no turn.
type workingHost struct{ *steppedHost }

func (h workingHost) Wait(ctx context.Context, _ agent.Agent) (agent.Status, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

// callsOf is the calls of method to the agent host.
func (h *harness) callsOf(method string) []fakes.AgentHostCall {
	return slices.DeleteFunc(h.agents.Calls(), func(call fakes.AgentHostCall) bool { return call.Method != method })
}

// inProject runs test on a clock of its own, on a project with two live agents:
// s-1, which runs and is linked to demo-1, and s-2, which is idle and linked to
// none. demo-1 links s-gone too, which is not live.
func inProject(t *testing.T, test func(t *testing.T, h *harness), edit ...func(*Options)) {
	t.Helper()
	root := t.TempDir()
	inBubble(t, func(t *testing.T, h *harness) {
		h.agents.Agents = []agent.Agent{
			{Ref: "demo:home:1", Session: "s-1", Label: "Tab 1", Name: "fix-the-parser", Status: agent.Running, Activity: "Editing parser.go"},
			{Ref: "demo:home:2", Session: "s-2", Label: "Tab 2", Status: agent.Idle},
		}
		h.agents.Said = "All *done*."
		h.agents.Resumed = agent.Agent{Ref: "demo:home:3", Session: "s-gone", Label: "Tab 3", Status: agent.Idle}
		h.repo.Memory.Seed(memoryrepo.Issue{
			ID: "demo-1", Title: "Fix the parser", Status: "in_progress",
			Labels: []string{"backend", "agent-session:s-1", "agent-session:s-gone"},
		})
		time.Sleep(2 * time.Second)
		test(t, h)
	}, append([]func(*Options){func(o *Options) { o.Services.ProjectRoot = root }}, edit...)...)
}

// act posts for the agent of key and waits until the work is over.
func (h *harness) act(t *testing.T, action, key string, more ...string) string {
	t.Helper()
	values := url.Values{"agent": {key}}
	for _, name := range more {
		values.Set(name, "1")
	}
	w := h.post("/agents/"+action, values)
	if w.Code != http.StatusNoContent && w.Code != http.StatusOK {
		t.Errorf("%s %s: status %d", action, key, w.Code)
	}
	synctest.Wait()
	return w.Body.String()
}

func TestThePagesShowTheAgentsOfTheProject(t *testing.T) {
	t.Parallel()

	inProject(t, func(t *testing.T, h *harness) {
		assertHas(t, h.get("/agents").Body.String(), "Waiting for the agent host")
		h.followAgents()
		synctest.Wait()

		body := h.get("/agents").Body.String()
		last := -1
		for _, want := range []string{
			`Linked <span class="count">2</span>`, "fix-the-parser", ">running<", "Editing parser.go", "Tab 1", "Fix the parser", "demo-1",
			"Session s-gone", ">gone<", `Not linked <span class="count">1</span>`, "Tab 2", ">idle<", "Select an agent",
		} {
			at := strings.Index(body[last+1:], want)
			if at < 0 {
				t.Fatalf("%q is not on the page, or not in its place:\n%s", want, body)
			}
			last += at + 1
		}
		if len(h.callsOf("Read")) != 0 {
			t.Error("a page with no agent selected read a message")
		}

		filtered := h.get("/agents?q=editing").Body.String()
		assertHas(t, filtered, "1 of 2", "<mark>Editing</mark> parser.go")
		if strings.Contains(filtered, "Tab 2") {
			t.Error("an agent that does not match is on the page")
		}
		assertHas(t, h.get("/agents?q=nothing").Body.String(), "No agent matches")
		assertHas(t, h.get("/agents?agent=s-9").Body.String(), "This agent is not listed.")

		assertHas(t, h.get("/board").Body.String(), `<span class="agent" data-status="running">agent running</span>`)
		assertHas(t, h.get("/issues/demo-1").Body.String(), `Agents <span class="count">2</span>`,
			`<a href="/agents?agent=s-1">fix-the-parser</a>`, ">running<", `<a href="/agents?agent=s-gone">Session s-gone</a>`, ">gone<")
	})
}

func TestThePaneShowsTheSelectedAgent(t *testing.T) {
	t.Parallel()

	inProject(t, func(t *testing.T, h *harness) {
		h.followAgents()
		synctest.Wait()
		assertHas(t, h.get("/agents?agent=s-1").Body.String(), "reading…", `hx-post="/agents/focus"`, `hx-post="/agents/close"`,
			`<dd><a href="/issues/demo-1">Fix the parser</a>`)
		synctest.Wait()
		assertHas(t, h.get("/agents?agent=s-1").Body.String(), "<p>All <em>done</em>.</p>")

		gone := h.get("/agents?agent=s-gone").Body.String()
		assertHas(t, gone, "The host no longer runs this agent.", `hx-post="/agents/resume"`, `hx-post="/agents/unlink"`)
		if strings.Contains(gone, `hx-post="/agents/close"`) || len(h.callsOf("Read")) != 1 {
			t.Error("a gone agent can be closed, or was read")
		}
	})
}

func TestThePageSaysWhyThereIsNoAgent(t *testing.T) {
	t.Parallel()

	inProject(t, func(t *testing.T, h *harness) {
		h.agents.ListErr = errors.New("revier is not installed")
		h.followAgents()
		synctest.Wait()
		assertHas(t, h.get("/agents").Body.String(), "No agents: the agent host failed: revier is not installed")
	})
	h := newHarness(t, t.TempDir())
	h.repo.SetError(fakes.MethodSearch, errors.New("the disk is gone"))
	if w := h.get("/agents"); w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), "the disk is gone") {
		t.Errorf("a failed read: %d with %q", w.Code, w.Body.String())
	}
	h.repo.SetError(fakes.MethodSearch, nil)
	assertHas(t, h.get("/agents").Body.String(), "No agents: the store has no project path")
}

func TestAgentTextIsShownAsText(t *testing.T) {
	t.Parallel()

	const attack = "<script>alert(1)</script>"
	inProject(t, func(t *testing.T, h *harness) {
		h.agents.Agents[0].Name, h.agents.Agents[0].Activity, h.agents.Agents[0].Label = attack, attack, attack+"1"
		h.agents.Agents[0].Status = attack
		h.agents.Agents[1].Ref, h.agents.Agents[1].Session, h.agents.Agents[1].Label = attack, "", attack
		h.agents.Agents[1].Status = agent.NeedsYou
		h.agents.Said = attack
		h.followAgents()
		synctest.Wait()
		for _, target := range []string{"/board", "/issues/demo-1", "/agents", "/agents?agent=s-1", agentURL(attack), agentURL(attack) + "&q=script"} {
			h.get(target)
			synctest.Wait()
			body := h.get(target).Body.String()
			if strings.Contains(body, "<script>") {
				t.Errorf("%s: the page runs the text of an agent:\n%s", target, body)
			}
			assertHas(t, body, "&lt;script&gt;")
		}
		if question := h.act(t, "close", attack); !strings.Contains(question, "&lt;script&gt;") || strings.Contains(question, "<script>") {
			t.Errorf("the question is %q", question)
		}
	})
}

// The page of a selected agent is drawn on every change. Each draw asks for the
// last message, and core.LastMessages says when that is a read.
func TestTheLastMessageIsNotReadOnEveryDraw(t *testing.T) {
	t.Parallel()

	inProject(t, func(t *testing.T, h *harness) {
		draw := func(times int) string {
			body := ""
			for range times {
				body = h.region("/agents?agent=s-1").Body.String()
				synctest.Wait()
			}
			return body
		}
		reads := func(when string, want int) {
			t.Helper()
			if got := len(h.callsOf("Read")); got != want {
				t.Errorf("%s: %d reads, want %d", when, got, want)
			}
		}
		poll := func() {
			h.pollAgents()
			synctest.Wait()
		}
		stepped := &steppedHost{FakeAgentHost: h.agents, method: "Read", step: make(chan struct{})}
		h.store.services.Agents = stepped
		poll()

		draw(3)
		reads("three draws while the read runs", 1)
		h.region("/agents?agent=s-2")
		synctest.Wait()
		reads("a draw of another agent", 2)
		close(stepped.step)
		synctest.Wait()
		draw(3)
		poll()
		draw(3)
		reads("the same status and activity", 2)

		h.agents.Agents[0].Activity = "Testing"
		poll()
		draw(3)
		reads("another activity", 3)

		h.agents.Agents[0].Status = agent.Idle
		h.agents.ReadErr = errors.New("timed out")
		poll()
		if body := draw(3); !strings.Contains(body, "read failed: timed out") {
			t.Errorf("the page does not say why:\n%s", body)
		}
		reads("draws after an error", 4)
		h.agents.ReadErr = nil
		before := h.feed.count
		poll()
		if h.feed.count == before {
			t.Error("the poll after an error draws no page again")
		}
		assertHas(t, draw(2), "<em>done</em>")
		reads("a poll after an error", 5)

		h.do(h.request(http.MethodPost, "/reload"))
		draw(2)
		reads("a reload", 6)
	})
}

func TestTheAgentsArePolledWhileAPageIsVisible(t *testing.T) {
	t.Parallel()

	inProject(t, func(t *testing.T, h *harness) {
		polls := func(when string, want int) {
			t.Helper()
			synctest.Wait()
			if got := len(h.callsOf("List")); got != want {
				t.Errorf("%s: %d polls, want %d", when, got, want)
			}
		}
		h.followAgents()
		polls("at the start", 1)
		time.Sleep(time.Hour)
		polls("an hour with no page", 1)

		page := h.open(h.load(t), nil)
		time.Sleep(3*core.AgentPollInterval + time.Second)
		polls("three intervals with a page", 4)
		page.want(t, "with the same agents")
		h.agents.Change(func() { h.agents.Agents[0].Status = agent.NeedsYou })
		time.Sleep(core.AgentPollInterval)
		page.want(t, "a new status", "agents")
		h.agents.Change(func() { h.agents.ListErr = errors.New("no answer") })
		time.Sleep(2 * core.AgentPollInterval)
		page.want(t, "an error that stays", "agents", "agents")

		page.leave()
		synctest.Wait()
		before := len(h.callsOf("List"))
		time.Sleep(time.Hour)
		polls("the page is hidden", before)
	})
}

// With --no-auto-refresh nothing runs on a timer, and each action still polls
// once.
func TestEachActionPollsOnceWithNoAutoRefresh(t *testing.T) {
	t.Parallel()

	inProject(t, func(t *testing.T, h *harness) {
		h.followAgents()
		synctest.Wait()
		page := h.open(h.load(t), nil)
		defer page.leave()
		polls := func(when string, want int) {
			t.Helper()
			time.Sleep(time.Minute)
			synctest.Wait()
			if got := len(h.callsOf("List")); got != want {
				t.Errorf("%s: %d polls, want %d", when, got, want)
			}
		}
		polls("the start", 1)
		h.act(t, "resume", "s-gone")
		polls("a resume", 2)
		h.act(t, "close", "s-2")
		polls("a close", 3)
		h.act(t, "focus", "s-1")
		polls("a focus", 3)
		h.do(h.request(http.MethodPost, "/reload"))
		polls("a reload", 4)
	}, func(o *Options) { o.NoAutoRefresh = true })
}

// The first prompt of a conversation starts an agent: one poll after the start,
// and one after the answer.
func TestAStartPollsOnceAndItsAnswerOnce(t *testing.T) {
	t.Parallel()

	inChat(t, func(t *testing.T, h *harness) {
		stepped := &steppedHost{FakeAgentHost: h.agents, method: "Wait", step: make(chan struct{})}
		h.store.services.Agents = stepped
		p := h.openChat(t, "issue", "demo-2")
		polls := func(when string, want int) {
			t.Helper()
			time.Sleep(time.Minute)
			synctest.Wait()
			if got := len(h.callsOf("List")); got != want {
				t.Errorf("%s: %d polls, want %d", when, got, want)
			}
		}
		polls("before the prompt", 1)
		h.send(t, p, "why?")
		polls("the start", 2)
		close(stepped.step)
		polls("the answer", 3)
	})
}

// A second poll beside one in flight does nothing, so a count of calls does not
// tell one from two. Each uses up one tick of the wait after a failed project
// lookup.
func TestAStartAsksForOnePollOnly(t *testing.T) {
	t.Parallel()

	inChat(t, func(t *testing.T, h *harness) {
		h.store.services.Agents = workingHost{&steppedHost{FakeAgentHost: h.agents}}
		p := h.openChat(t, "issue", "demo-2")
		h.agents.Change(func() { h.agents.ListErr = agent.ErrNoProject })
		h.pollAgents()
		synctest.Wait()
		for range core.AgentPollRetryTicks - 1 {
			h.pollAgents()
		}
		if got := len(h.callsOf("List")); got != 2 || !h.agentState.LookupWaits() {
			t.Fatalf("fixture: %d polls, and the wait goes on: %v", got, h.agentState.LookupWaits())
		}
		h.send(t, p, "why?")
		if got := len(h.callsOf("List")); got != 2 || h.agentState.LookupWaits() {
			t.Errorf("%d polls, and the wait goes on: %v; want the start to use up the last tick alone", got, h.agentState.LookupWaits())
		}
	})
}

// A poll that began before a close lists the closed agent, and one that began
// before a resume or a start does not list the new one.
func TestAPollInFlightAtAnActionIsDroppedAndRunsAgain(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		action, key string
		host        func(*fakes.FakeAgentHost)
		live        []string
	}{
		{"close", "s-2", func(f *fakes.FakeAgentHost) { f.Agents = f.Agents[:1] }, []string{"s-1"}},
		{"resume", "s-gone", func(f *fakes.FakeAgentHost) { f.Agents = append(f.Agents, f.Resumed) }, []string{"s-1", "s-2", "s-gone"}},
		// The fake host lists an agent that it started.
		{"start", "", func(*fakes.FakeAgentHost) {}, []string{"s-1", "s-2", "s-9"}},
	} {
		t.Run(tc.action, func(t *testing.T) {
			t.Parallel()
			inProject(t, func(t *testing.T, h *harness) {
				h.followAgents()
				synctest.Wait()
				stepped := &steppedHost{FakeAgentHost: h.agents, method: "List", step: make(chan struct{})}
				h.store.services.Agents = workingHost{stepped}
				h.agents.Started = newAgent
				h.pollAgents()
				synctest.Wait()
				if tc.action == "start" {
					h.send(t, h.openChat(t, "page", "/board"), "why?")
				} else {
					h.act(t, tc.action, tc.key)
				}
				h.agents.Change(func() { tc.host(h.agents) })
				check := func(when string, polls int) {
					t.Helper()
					if got := len(h.callsOf("List")); got != polls {
						t.Errorf("%s: %d polls, want %d", when, got, polls)
					}
					var live []string
					for _, a := range h.liveAgents().list {
						live = append(live, a.Session)
					}
					if !slices.Equal(live, tc.live) {
						t.Errorf("%s: the live agents are %q, want %q", when, live, tc.live)
					}
				}
				check("with the poll in flight", 2)
				stepped.step <- struct{}{}
				synctest.Wait()
				check("after the poll in flight", 3)
				stepped.step <- struct{}{}
				synctest.Wait()
				check("after the next poll", 3)
			}, func(o *Options) { o.NoAutoRefresh = true })
		})
	}
}

// The operator said yes to a close, never to an unlink: the link is what lets a
// gone agent be resumed.
func TestACloseOfAnAgentThatEndedMeanwhileUnlinksNothing(t *testing.T) {
	t.Parallel()

	inProject(t, func(t *testing.T, h *harness) {
		h.followAgents()
		synctest.Wait()
		assertHas(t, h.act(t, "close", "s-1"), "Close it anyway?")
		h.agents.Change(func() { h.agents.Agents = h.agents.Agents[1:] })
		h.pollAgents()
		synctest.Wait()

		// The yes to the question, and a click on a page drawn before the end.
		for _, answer := range [][]string{{"force"}, nil} {
			h.act(t, "close", "s-1", answer...)
			if got := h.noticeTexts(); !slices.Equal(got, []string{"Not closed: Session s-1 is gone."}) {
				t.Errorf("%q: the notices are %q", answer, got)
			}
			if labels := h.labels(t); !slices.Contains(labels, "agent-session:s-1") {
				t.Errorf("%q: the close removed the link: %q", answer, labels)
			}
		}
		if got := h.callsOf("Close"); len(got) != 0 {
			t.Errorf("the host was asked to close a gone agent: %+v", got)
		}
	})
}

// steppedSearch is a repository whose searches wait for the test.
type steppedSearch struct {
	repository.Repository
	step chan struct{}
}

func (r *steppedSearch) Search(ctx context.Context, query domain.SearchIssuesQuery) (domain.SearchResultPage, error) {
	page, err := r.Repository.Search(ctx, query)
	<-r.step
	return page, err
}

// A request reads the store before it acts, and a resume from another tab of
// the browser can begin and end during that read.
func TestAnActionSeesAResumeThatEndedWhileItReadTheStore(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		action, notice string
		focused        int
	}{
		{"resume", "Brought Tab 3 to the front", 2},
		{"unlink", "Not unlinked: Tab 3 is not gone.", 1},
	} {
		t.Run(tc.action, func(t *testing.T) {
			t.Parallel()
			inProject(t, func(t *testing.T, h *harness) {
				h.followAgents()
				synctest.Wait()
				repo := h.store.services.Repo
				slow := &steppedSearch{Repository: repo, step: make(chan struct{})}
				h.store.services.Repo = slow
				go h.post("/agents/"+tc.action, url.Values{"agent": {"s-gone"}})
				synctest.Wait()
				h.store.services.Repo = repo
				h.agents.Change(func() { h.agents.Agents = append(h.agents.Agents, h.agents.Resumed) })
				h.act(t, "resume", "s-gone")

				close(slow.step)
				synctest.Wait()
				if resumed, focused := len(h.callsOf("Resume")), len(h.callsOf("Focus")); resumed != 1 || focused != tc.focused {
					t.Errorf("%d resumes and %d focuses, want 1 and %d", resumed, focused, tc.focused)
				}
				if got := h.noticeTexts(); got[len(got)-1] != tc.notice {
					t.Errorf("the notices are %q, want %q at the end", got, tc.notice)
				}
				if labels := h.labels(t); !slices.Contains(labels, "agent-session:s-gone") {
					t.Errorf("the link of the live agent is gone: %q", labels)
				}
			}, func(o *Options) { o.NoAutoRefresh = true })
		})
	}
}

func TestEachActionCallsTheHost(t *testing.T) {
	t.Parallel()

	inProject(t, func(t *testing.T, h *harness) {
		h.followAgents()
		synctest.Wait()
		page := h.open(h.load(t), nil)
		defer page.leave()
		acted := func(what, notice string, want ...fakes.AgentHostCall) {
			t.Helper()
			calls := slices.DeleteFunc(h.agents.Calls(), func(call fakes.AgentHostCall) bool { return call.Method == "List" })
			if !slices.Equal(calls, want) {
				t.Errorf("%s: the calls are %+v, want %+v", what, calls, want)
			}
			if texts := h.noticeTexts(); len(texts) == 0 || texts[len(texts)-1] != notice {
				t.Errorf("%s: the notices are %q, want %q at the end", what, texts, notice)
			}
		}
		focus := fakes.AgentHostCall{Method: "Focus", Arg: "demo:home:1"}
		h.act(t, "focus", "s-1")
		acted("focus", "Brought fix-the-parser to the front", focus)

		question := h.act(t, "close", "s-1")
		assertHas(t, question, "<dialog", "fix-the-parser is running. Close it anyway?", `form="dialog-cancel" autofocus>Cancel</button>`, `name="force" value="1"`)
		acted("a close that asks", "Brought fix-the-parser to the front", focus)

		closed := fakes.AgentHostCall{Method: "Close", Arg: "demo:home:1", Force: true}
		h.act(t, "close", "s-1", "force")
		acted("a close", "Closed fix-the-parser", focus, closed)
		if labels := h.labels(t); !slices.Equal(labels, []string{"backend", "agent-session:s-gone"}) {
			t.Errorf("after the close demo-1 has the labels %q", labels)
		}

		h.act(t, "unlink", "s-gone")
		h.act(t, "unlink", "s-gone")
		acted("a second unlink", "That agent is not listed any more.", focus, closed)
		if labels := h.labels(t); !slices.Equal(labels, []string{"backend"}) {
			t.Errorf("after the unlink demo-1 has the labels %q", labels)
		}
		if topics := page.topics(); !slices.Contains(topics, "issues") {
			t.Errorf("the pages were not told of the write: %q", topics)
		}
	})
}

func (h *harness) labels(t *testing.T) []string {
	t.Helper()
	detail, err := h.repo.Issue(t.Context(), "demo-1")
	if err != nil {
		t.Fatal(err)
	}
	return detail.Summary.Labels
}

func TestAFailedActionSaysWhy(t *testing.T) {
	t.Parallel()

	inProject(t, func(t *testing.T, h *harness) {
		h.followAgents()
		synctest.Wait()
		failure := errors.New("no such\ntab")
		h.agents.FocusErr, h.agents.CloseErr, h.agents.ResumeErr = failure, failure, failure
		h.act(t, "focus", "s-1")
		h.act(t, "close", "s-2")
		h.act(t, "resume", "s-gone")
		h.act(t, "focus", "s-gone")
		h.act(t, "unlink", "s-2")
		h.repo.SetError(fakes.MethodUpdateIssue, domain.RepositoryError{Code: domain.ErrorCodeTimeout, Operation: "update issue", Message: "store busy"})
		h.act(t, "unlink", "s-gone")
		texts := h.noticeTexts()
		for i, want := range []string{
			"Could not bring fix-the-parser to the front: no such tab", "Could not close Tab 2: no such tab",
			"Could not resume Session s-gone: no such tab", "Session s-gone is gone.", "Not unlinked: Tab 2 is not gone.",
			"Could not unlink Session s-gone: demo-1: ",
		} {
			if i >= len(texts) || !strings.HasPrefix(texts[i], want) {
				t.Fatalf("the notices are %q, want %q as number %d", texts, want, i)
			}
		}
		if got := len(h.logged.records(t, "issue write failed")); got != 1 {
			t.Errorf("%d records of the refused write, want 1", got)
		}
	})
}

// A store switch or the stop between two issues of an unlink ends neither the
// write to the second one nor its report.
func TestAnUnlinkOutlivesTheStoreAndTheStop(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(t *testing.T, h *harness){
		"store switch": func(t *testing.T, h *harness) { assertLeadsToTheBoard(t, h.post("/stores/open", named("other"))) },
		"stop":         func(_ *testing.T, h *harness) { h.Shutdown(func(string) {}) },
	} {
		for outcome, tc := range map[string]struct {
			secondUpdate error
			notice       string
			links        int
			records      int
		}{
			"both issues are written": {notice: "Unlinked Session s-gone"},
			"the second write fails":  {domain.RepositoryError{Code: domain.ErrorCodeTimeout, Operation: "update issue", Message: "store busy"}, "Could not unlink Session s-gone: demo-2: update issue: ", 1, 1},
		} {
			t.Run(name+", "+outcome, func(t *testing.T) {
				t.Parallel()
				inProject(t, func(t *testing.T, h *harness) {
					h.repo.Memory.Seed(memoryrepo.Issue{ID: "demo-2", Title: "Write the guide", Status: "open", Labels: []string{"agent-session:s-gone"}})
					other := h.offer("other")
					h.followAgents()
					synctest.Wait()
					goOn := make(chan struct{})
					h.store.services.Repo = slowRepository{h.repo, goOn}
					h.act(t, "unlink", "s-gone")
					goOn <- struct{}{}
					synctest.Wait()

					ended := make(chan struct{})
					go func() {
						defer close(ended)
						end(t, h)
					}()
					synctest.Wait()
					h.repo.SetError(fakes.MethodUpdateIssue, tc.secondUpdate)
					close(goOn)
					<-ended
					synctest.Wait()

					if got := h.noticeTexts(); len(got) == 0 || !strings.HasPrefix(got[len(got)-1], tc.notice) {
						t.Errorf("the notices are %q, want %q at the end", got, tc.notice)
					}
					if got := len(h.logged.records(t, "issue write failed")); got != tc.records {
						t.Errorf("%d records of a refused write, want %d", got, tc.records)
					}
					left, err := h.repo.Search(t.Context(), domain.SearchIssuesQuery{Labels: []string{"agent-session:s-gone"}})
					if err != nil || len(left.Results) != tc.links {
						t.Errorf("%d issues are still linked (%v), want %d", len(left.Results), err, tc.links)
					}
					if calls := other.CallsFor(fakes.MethodUpdateIssue); len(calls) != 0 {
						t.Errorf("the new store got %+v", calls)
					}
				}, func(o *Options) { o.NoAutoRefresh = true })
			})
		}
	}
}

// The operator closes the tab of the browser while the harness of the agent
// comes up. The host would close the tab it opened if its call ended here.
func TestAResumeOutlivesTheBrowserThatAskedForIt(t *testing.T) {
	t.Parallel()

	inProject(t, func(t *testing.T, h *harness) {
		h.followAgents()
		synctest.Wait()
		stepped := &steppedHost{FakeAgentHost: h.agents, method: "Resume", step: make(chan struct{})}
		h.store.services.Agents = stepped

		ctx, leave := context.WithCancel(h.http.BaseContext(nil))
		r := h.request(http.MethodPost, "/agents/resume").WithContext(ctx)
		r.PostForm = url.Values{"agent": {"s-gone"}}
		if w := h.do(r); w.Code != http.StatusNoContent {
			t.Fatalf("status %d while the resume runs, want 204", w.Code)
		}
		leave()
		synctest.Wait()
		if got := h.noticeTexts(); !slices.Equal(got, []string{"Resuming Session s-gone…"}) {
			t.Errorf("while the resume runs the notices are %q", got)
		}
		h.act(t, "resume", "s-gone")
		h.act(t, "unlink", "s-gone")
		if got := len(h.callsOf("Resume")); got != 1 || !slices.Contains(h.labels(t), "agent-session:s-gone") {
			t.Errorf("%d resumes, and the labels %q: want one, and the link kept", got, h.labels(t))
		}

		close(stepped.step)
		synctest.Wait()
		if !slices.Equal(stepped.ended, []error{nil}) {
			t.Errorf("the resume ended with %v, want a normal end", stepped.ended)
		}
		if got := h.callsOf("Focus"); len(got) != 1 || got[0].Arg != "demo:home:3" {
			t.Errorf("the focus after the resume: %+v", got)
		}
		if got := h.noticeTexts(); got[len(got)-1] != "Resumed Session s-gone" || slices.Contains(got, "Resuming Session s-gone…") {
			t.Errorf("after the resume the notices are %q", got)
		}
	}, func(o *Options) { o.NoAutoRefresh = true })
}

// A link label written after the poll began can name an agent that the poll
// did not see. The next poll tells, also when it lists the same agents.
func TestTheNextPollBringsAnAgentThatThePageHeldBack(t *testing.T) {
	t.Parallel()

	for _, target := range []string{"/agents", "/issues/demo-2"} {
		inProject(t, func(t *testing.T, h *harness) {
			h.followAgents()
			synctest.Wait()
			h.repo.Memory.Seed(memoryrepo.Issue{
				ID: "demo-2", Title: "Write the guide", Status: "open", Labels: []string{"agent-session:s-new"}, Updated: time.Now(),
			})
			page := h.open(h.load(t), nil)
			defer page.leave()
			if body := h.get(target).Body.String(); strings.Contains(body, "Session s-new") {
				t.Errorf("%s shows the agent before a poll can tell", target)
			}
			page.want(t, "before the poll")
			time.Sleep(core.AgentPollInterval)
			page.want(t, "after the poll", "agents")
			assertHas(t, h.get(target).Body.String(), "Session s-new")
			time.Sleep(3 * core.AgentPollInterval)
			page.want(t, "after more polls", "agents")
		})
	}
}

// The end of the server drops what comes later, and waits for a resume.
func TestAReadThatTheStopCutsShortIsNoMessage(t *testing.T) {
	t.Parallel()

	inProject(t, func(t *testing.T, h *harness) {
		h.followAgents()
		synctest.Wait()
		h.store.services.Agents = &steppedHost{FakeAgentHost: h.agents, method: "Read", step: make(chan struct{})}
		h.get("/agents?agent=s-1")
		synctest.Wait()
		h.Shutdown(func(string) {})
		if last, known := h.lastMessages.Of(h.agents.Agents[0]); known {
			t.Errorf("the stop left the message %+v", last)
		}
	})
}

// offerProject is offer for a store whose project is there, so that its agents
// are asked for. It returns the directory of the project.
func (h *harness) offerProject(t *testing.T, name string) string {
	t.Helper()
	h.offer(name)
	opened := h.catalog.Opens[name]
	opened.ProjectPath = h.opts.Dir
	h.catalog.Opens[name] = opened
	return opened.ProjectPath
}

// A poll, a read and a resume can be in flight when the operator opens another
// store. What they give is of the project of before.
func TestASwitchDropsTheAgentsOfTheStoreOfBefore(t *testing.T) {
	t.Parallel()

	for _, method := range []string{"List", "Read", "Resume"} {
		t.Run(method, func(t *testing.T) {
			t.Parallel()
			inProject(t, func(t *testing.T, h *harness) {
				h.followAgents()
				synctest.Wait()
				root := h.offerProject(t, "other")
				old := &steppedHost{FakeAgentHost: h.agents, method: method, step: make(chan struct{})}
				h.store.services.Agents = old
				h.pollAgents()
				if method != "List" {
					synctest.Wait()
					h.get("/agents?agent=s-1")
					h.act(t, "resume", "s-gone")
				}
				synctest.Wait()

				ofOther := &fakes.FakeAgentHost{Agents: []agent.Agent{{Ref: "other:home:1", Session: "s-other", Label: "Other tab", Status: agent.Idle}}}
				h.store.services.Agents = ofOther
				assertLeadsToTheBoard(t, h.post("/stores/open", named("other")))
				synctest.Wait()
				close(old.step)
				synctest.Wait()

				if got := ofOther.Calls(); len(got) != 1 || got[0].Method != "List" || got[0].Arg != root {
					t.Errorf("the host got the calls %+v, want one List of %s", got, root)
				}
				if live := h.liveAgents().list; len(live) != 1 || live[0].Session != "s-other" {
					t.Errorf("the live agents are %+v", live)
				}
				if last, known := h.lastMessages.Of(h.agents.Agents[0]); known {
					t.Errorf("the message of the store of before is kept: %+v", last)
				}
				if h.agentState.Resuming("s-gone") {
					t.Error("the resume that ended is still in flight")
				}
				body := h.get("/agents").Body.String()
				assertHas(t, body, "Other tab")
				if strings.Contains(body, "fix-the-parser") {
					t.Error("the page shows an agent of the store of before")
				}
			}, func(o *Options) { o.NoAutoRefresh = true })
		})
	}
}

// An action whose read of the store ends after a switch acts on no agent.
func TestAnActionAcrossASwitchGetsA409(t *testing.T) {
	t.Parallel()

	for _, action := range []string{"focus", "resume", "close", "unlink"} {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			inProject(t, func(t *testing.T, h *harness) {
				h.followAgents()
				synctest.Wait()
				h.offer("other")
				search := &steppedSearch{Repository: h.repo, step: make(chan struct{})}
				h.store.services.Repo = search
				calls := len(h.agents.Calls())
				answers := make(chan *httptest.ResponseRecorder, 1)
				go func() { answers <- h.post("/agents/"+action, url.Values{"agent": {"s-gone"}}) }()
				synctest.Wait()
				assertLeadsToTheBoard(t, h.post("/stores/open", named("other")))
				close(search.step)
				if w := <-answers; w.Code != http.StatusConflict {
					t.Errorf("status %d, want 409", w.Code)
				}
				synctest.Wait()
				if got := h.agents.Calls()[calls:]; len(got) != 0 {
					t.Errorf("the host got the calls %+v", got)
				}
				if got := h.noticeTexts(); !slices.Equal(got, []string{"Opened store other"}) {
					t.Errorf("the notices are %q", got)
				}
			}, func(o *Options) { o.NoAutoRefresh = true })
		})
	}
}

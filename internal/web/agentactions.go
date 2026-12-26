package web

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
)

// whileOpen is withStore for the result of a call to the agent host: the stop
// drops it too.
func (s *Server) whileOpen(store openStore, step func()) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if store.ctx.Err() != nil {
		return false
	}
	step()
	return true
}

// beginFollowUps does the part of work that changes the state or tells a page, and
// returns the part that blocks, for after the unlock. The caller holds s.mu.
func (s *Server) beginFollowUps(store openStore, work []core.FollowUp) func() {
	var saves, calls []func()
	for _, next := range work {
		switch next.Kind {
		case core.FollowUpShowAgents:
			s.feed.publish(topicAgents, "")
		case core.FollowUpReload:
			s.publishIssues()
		case core.FollowUpReport:
			s.report(next)
		case core.FollowUpSave:
			saves = append(saves, next.Save)
		case core.FollowUpPoll:
			calls = append(calls, s.pollAgents)
		case core.FollowUpFocus:
			calls = append(calls, func() { s.focusAgent(store, next.Agent) })
		case core.FollowUpWait:
			calls = append(calls, func() { s.awaitAnswer(store, next.Wait) })
		}
	}
	return func() {
		s.endShownSuccesses()
		for _, save := range saves {
			save()
		}
		// A store that was left meanwhile, or the stop, gets the write and no call to
		// the host.
		if store.ctx.Err() != nil {
			return
		}
		for _, call := range calls {
			call()
		}
	}
}

// followAgents polls the agents of the project now, and then every
// core.AgentPollInterval while a page is visible: each poll runs the host.
func (s *Server) followAgents() {
	s.pollAgents()
	if s.opts.NoAutoRefresh {
		return
	}
	s.run("agent poll timer", func() {
		for {
			select {
			case <-time.After(core.AgentPollInterval):
			case <-s.ctx.Done():
				return
			}
			s.mu.Lock()
			visible := s.pages > 0
			if !visible {
				s.agentState.SkipPoll()
			}
			s.mu.Unlock()
			if visible {
				s.pollAgents()
			}
		}
	})
}

// pollAgents lists the live agents, unless there is nothing to ask or
// core.AgentState.BeginPoll holds the poll back.
func (s *Server) pollAgents() {
	store := s.currentStore()
	if !store.isOpen() ||
		store.services.AgentsAbsent(core.ProjectRootMissing(store.services.ProjectRoot), nil) != "" {
		return
	}
	began := false
	s.whileOpen(store, func() { began = s.agentState.BeginPoll(time.Now()) })
	if !began {
		return
	}
	s.run("agent poll", func() {
		for again := true; again; {
			agents, err := store.services.Agents.List(store.ctx, store.services.ProjectRoot)
			again = false
			s.whileOpen(store, func() { again = s.applyPoll(store, agents, err) })
		}
		s.catchUpChats(store)
	})
}

// applyPoll takes the result of a poll, and publishes it when a page must show
// something else. It reports whether an action outdated the poll, and another
// one began. The caller holds s.mu.
func (s *Server) applyPoll(store openStore, agents []agent.Agent, err error) (again bool) {
	before, known, failure := s.agentState.Live(), s.agentState.Known(), s.agentState.PollErr()
	if !s.agentState.EndPoll(s.log, store.services.ProjectRoot, agents, err) {
		return s.agentState.BeginPoll(time.Now())
	}
	changed := known != s.agentState.Known() || !slices.Equal(before, s.agentState.Live()) || errorText(failure) != errorText(err)
	retry := s.lastMessages.Retry()
	if changed || retry || s.agentsWithheld {
		s.agentsWithheld = false
		s.feed.publish(topicAgents, "")
	}
	return false
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// awaitPollAfter makes the first poll after the one of polledAt a change, also
// when it lists the same agents: a page left out a link label that only that
// poll can tell from a gone agent.
func (s *Server) awaitPollAfter(store openStore, polledAt time.Time) {
	s.whileOpen(store, func() {
		if s.agentState.PolledAt().Equal(polledAt) {
			s.agentsWithheld = true
			return
		}
		s.feed.publish(topicAgents, "")
	})
}

// pollAgentsAgain applies step, the change an action on an agent of store made,
// and lists the agents again: now, or after the poll in flight. That poll is
// outdated under the lock of step, or its old list could undo the change.
func (s *Server) pollAgentsAgain(store openStore, step func()) {
	inFlight := false
	if s.whileOpen(store, func() {
		step()
		inFlight = s.agentState.OutdatePoll()
	}) && !inFlight {
		s.pollAgents()
	}
}

// reloadAgents is Reload for the agents: it asks the host at once, and reads
// each last message again.
func (s *Server) reloadAgents() {
	s.mu.Lock()
	s.lastMessages.Forget()
	s.agentState.EndLookupWait()
	s.mu.Unlock()
	s.pollAgents()
}

// postedAgent is the agent with the posted key, as the page shows it now. When
// there is none it answers the request, and ok is false.
func (s *Server) postedAgent(w http.ResponseWriter, r *http.Request) (a agent.Agent, ok bool) {
	if s.writeNoStore(w, r) || !parsePost(w, r) {
		return agent.Agent{}, false
	}
	ctx, done := readContext(r)
	defer done()
	rows, err := s.readAgentRows(ctx, storeOf(r.Context()), s.liveAgents())
	if s.writeReadError(w, r, err, "the agents were not read", "The agents could not be read") {
		return agent.Agent{}, false
	}
	key := r.PostForm.Get("agent")
	at := slices.IndexFunc(rows, func(row core.AgentRow) bool { return row.Agent.Key() == key })
	if at < 0 {
		if s.finish(w, r, func() { s.addNotice(notice{Text: "That agent is not listed any more."}) }) {
			w.WriteHeader(http.StatusNoContent)
		}
		return agent.Agent{}, false
	}
	return rows[at].Agent, true
}

// agentNow is a with the status it has now: a resume can end while a request
// reads the store. The caller holds s.mu.
func (s *Server) agentNow(a agent.Agent) agent.Agent {
	if live, isLive := s.agentState.BySession()[a.Session]; isLive {
		return live
	}
	return a
}

func titleOf(a agent.Agent) string { return displaytext.OneLine(a.Title()) }

// Each action answers at once, and its outcome is a notice.

func (s *Server) serveAgentFocus(w http.ResponseWriter, r *http.Request) {
	a, ok := s.postedAgent(w, r)
	if !ok || !s.finish(w, r, func() { a = s.agentNow(a) }) {
		return
	}
	if a.Status == agent.Gone {
		s.notify(titleOf(a)+" is gone. Resume it to bring it to the front.", false)
	} else {
		s.focusAgent(storeOf(r.Context()), a)
	}
	w.WriteHeader(http.StatusNoContent)
}

// serveAgentResume resumes a gone agent. An agent that is live by now comes to
// the front: a resume would open a second tab on its session.
func (s *Server) serveAgentResume(w http.ResponseWriter, r *http.Request) {
	a, ok := s.postedAgent(w, r)
	if !ok {
		return
	}
	gone, begin := false, false
	if !s.finish(w, r, func() {
		a = s.agentNow(a)
		gone = a.Status == agent.Gone
		begin = gone && s.agentState.BeginResume(a.Session)
	}) {
		return
	}
	switch {
	case !gone:
		s.focusAgent(storeOf(r.Context()), a)
	case !begin:
		s.notify("Already resuming "+titleOf(a), false)
	default:
		s.resumeAgent(storeOf(r.Context()), a)
	}
	w.WriteHeader(http.StatusNoContent)
}

// closeQuestion is what the dialog asks before a close.
type closeQuestion struct {
	Key  string
	Text string
}

// serveAgentClose does what core.AgentState.CloseStep says, but unlinks no gone
// agent: the operator asked for a close, and Unlink is a button of its own. When
// the step is to ask first, it answers with the dialog, which posts again with
// force.
func (s *Server) serveAgentClose(w http.ResponseWriter, r *http.Request) {
	a, ok := s.postedAgent(w, r)
	if !ok {
		return
	}
	store, force := storeOf(r.Context()), r.PostForm.Get("force") == "1"
	var step core.AgentCloseStep
	if !s.finish(w, r, func() {
		a = s.agentNow(a)
		step = s.agentState.CloseStep(a)
	}) {
		return
	}
	s.answerClose(w, store, a, step, force)
}

// answerClose does step, what a close of a leads to, and answers the request.
func (s *Server) answerClose(w http.ResponseWriter, store openStore, a agent.Agent, step core.AgentCloseStep, force bool) {
	switch {
	case step == core.CloseAgentWaits:
		s.notify("Not closed: the agent is being resumed. Try again once it is up.", false)
	case step == core.CloseAgentUnlinks:
		s.notify("Not closed: "+titleOf(a)+" is gone.", false)
	case step == core.CloseAgentAsks && !force:
		s.write(w, http.StatusOK, agentsTemplate, "close-question", closeQuestion{Key: a.Key(), Text: displaytext.OneLine(core.CloseAgentQuestion(a))}, true)
		return
	default:
		s.closeAgent(store, a, force)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) serveAgentUnlink(w http.ResponseWriter, r *http.Request) {
	a, ok := s.postedAgent(w, r)
	if !ok {
		return
	}
	var step core.AgentCloseStep
	if !s.finish(w, r, func() {
		a = s.agentNow(a)
		step = s.agentState.CloseStep(a)
	}) {
		return
	}
	switch step {
	case core.CloseAgentUnlinks:
		s.unlinkAgent(storeOf(r.Context()), a)
	case core.CloseAgentWaits:
		s.notify("Not unlinked: the agent is being resumed. Try again once it is up.", false)
	default:
		s.notify("Not unlinked: "+titleOf(a)+" is not gone.", false)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) focusAgent(store openStore, a agent.Agent) {
	s.run("agent focus", func() {
		err := store.services.Agents.Focus(store.ctx, a)
		switch {
		case store.ctx.Err() != nil:
		case err != nil:
			s.notify("Could not bring "+titleOf(a)+" to the front: "+displaytext.OneLine(err.Error()), false)
		default:
			s.notify("Brought "+titleOf(a)+" to the front", true)
		}
	})
}

// resumeAgent reopens the conversation of the gone agent a, after a BeginResume.
// The resume runs on no context of the request or the store, as the close does:
// the host closes the tab it opened when a resume is cut short.
func (s *Server) resumeAgent(store openStore, a agent.Agent) {
	ended := s.notifyProgress("Resuming " + titleOf(a) + "…")
	s.run("agent resume", func() {
		resumed, err := core.ResumeAgent(context.Background(), store.services.Agents, store.services.ProjectRoot, a.Session)
		// An agent the host opened is live, also when only the focus failed.
		if err == nil || resumed.Ref != "" {
			s.pollAgentsAgain(store, func() {
				if s.agentState.Add(resumed) {
					s.feed.publish(topicAgents, "")
				}
			})
		}
		// After the agent is among the live ones, or another resume could begin
		// in between.
		s.mu.Lock()
		s.agentState.EndResume(a.Session)
		s.mu.Unlock()
		ended()
		if err != nil {
			s.notify("Could not resume "+titleOf(a)+": "+displaytext.OneLine(err.Error()), false)
			return
		}
		s.notify("Resumed "+titleOf(a), true)
	})
}

// closeAgent closes a and unlinks it from the issues of store, the store the
// close began on.
func (s *Server) closeAgent(store openStore, a agent.Agent, force bool) {
	s.run("agent close", func() {
		unlinked, err, unlinkErr := core.CloseAgent(context.Background(), store.services.Agents, store.services.Repo, a, force)
		if err != nil {
			s.notify("Could not close "+titleOf(a)+": "+displaytext.OneLine(err.Error()), false)
			return
		}
		s.pollAgentsAgain(store, func() {
			s.agentState.Drop(a)
			s.feed.publish(topicAgents, "")
		})
		if len(unlinked) > 0 {
			s.publishWrite(store)
		}
		if unlinkErr != nil {
			core.LogWriteFailure(s.log, "", unlinkErr)
			s.notify("Closed "+titleOf(a)+", but could not unlink it from "+displaytext.OneLine(unlinkErr.Error()), false)
			return
		}
		s.notify("Closed "+titleOf(a), true)
	})
}

// unlinkAgent removes the link label of the gone agent a from the open issues
// of store. As the close, it runs on no context of the request or the store: a
// store switch or the stop must not leave the label on some of them.
func (s *Server) unlinkAgent(store openStore, a agent.Agent) {
	s.run("agent unlink", func() {
		unlinked, err := core.UnlinkAgent(context.Background(), store.services.Repo, a.Session)
		if len(unlinked) > 0 {
			s.publishWrite(store)
		}
		if err != nil {
			core.LogWriteFailure(s.log, "", err)
			s.notify("Could not unlink "+titleOf(a)+": "+displaytext.OneLine(err.Error()), false)
			return
		}
		s.notify("Unlinked "+titleOf(a), true)
	})
}

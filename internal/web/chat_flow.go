package web

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
)

// What the controls of the agent panel do, and the way of a prompt from the
// post to its answer (core.Services.PreparePrompt).

// The events that an answer sends to app.js: the server took the typed text
// (textTaken), and the panel goes away.
const (
	eventTextTaken   = "chat-taken"
	eventPanelHidden = "chat-hidden"
)

// textTaken is the event for the prompt asked then. It names the prompt, so that
// app.js finds it in the transcript when the agent did not get it.
func textTaken(asked time.Time) string {
	return fmt.Sprintf(`{"%s":{"prompt":"%s"}}`, eventTextTaken, promptMark(asked))
}

// chatControl is one control of the panel: what it does to the chat, and to an
// entry of the Sessions list. The caller holds s.mu.
type chatControl struct {
	chat    func(c *core.Chat, text string) core.ChatStep
	session func(c *core.Chat, entry core.SessionEntry) core.ChatStep
	// focus brings an agent that the control started to the front.
	focus bool
}

func (s *Server) sendControl() chatControl {
	return chatControl{chat: func(c *core.Chat, text string) core.ChatStep {
		request, ok := c.Prompt(s.store.services, text)
		if !ok {
			return core.ChatStep{}
		}
		return core.ChatStep{Kind: core.ChatPrompts, Prompt: request}
	}}
}

func (s *Server) terminalControl() chatControl {
	return chatControl{
		chat: func(c *core.Chat, text string) core.ChatStep {
			return c.Terminal(s.store.services, &s.agentState, text)
		},
		session: func(c *core.Chat, entry core.SessionEntry) core.ChatStep {
			return c.SessionTerminal(&s.agentState, entry)
		},
		focus: true,
	}
}

func (s *Server) closeControl() chatControl {
	return chatControl{
		chat: func(c *core.Chat, _ string) core.ChatStep { return c.Close(&s.agentState) },
		session: func(c *core.Chat, entry core.SessionEntry) core.ChatStep {
			return c.CloseSession(&s.agentState, entry)
		},
	}
}

func (s *Server) serveChatControl(control chatControl) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.refuseChat(w, r) {
			return
		}
		if control.session != nil && r.PostForm.Has("session") {
			s.pressOnSession(w, r, control)
			return
		}
		s.pressOnChat(w, r, control)
	}
}

// pressOnSession runs control on the posted entry of the Sessions list. The list
// hides the transcript, so a refusal is a notice. Unlink never closes an agent
// that is live by now.
func (s *Server) pressOnSession(w http.ResponseWriter, r *http.Request, control chatControl) {
	entry, ok := s.postedSession(w, r)
	if !ok {
		return
	}
	var act func()
	if !s.finish(w, r, func() {
		entry.Agent = s.agentNow(entry.Agent)
		c := core.Chat{Conv: &core.Conversation{}}
		step := control.session(&c, entry)
		if step.Kind == core.ChatCloses && r.URL.Query().Has("unlink") {
			c.Conv.Note("Not unlinked: " + titleOf(step.Agent) + " is not gone.")
			step = core.ChatStep{}
		}
		for _, note := range c.Conv.Kept.Turns {
			s.addNotice(notice{Text: note.Text})
		}
		act = s.beginStep(w, r, c.Conv, step, control.focus)
	}) {
		return
	}
	act()
}

// pressOnChat runs control on the chat of the path, as its page shows it. It
// reads the issues of the context first: one can be closed since the panel
// opened, and the page sends no text of an issue.
func (s *Server) pressOnChat(w http.ResponseWriter, r *http.Request, control chatControl) {
	store := storeOf(r.Context())
	var ids []string
	refusal := ""
	if !s.finish(w, r, func() {
		var c core.Chat
		c, refusal = s.postedChat(r)
		for _, chip := range c.Chips {
			if len(chip.IssueIDs) == 1 {
				ids = append(ids, chip.IssueIDs[0])
			}
		}
	}) {
		return
	}
	var act func()
	if refusal == "" {
		ctx, done := readContext(r)
		issues := core.ReadIssues(ctx, store.services.Repo, ids)
		done()
		if !s.finish(w, r, func() {
			if open := s.chatOf(r.PathValue("n")); open != nil {
				open.TakeIssues(issues)
			}
			var c core.Chat
			if c, refusal = s.postedChat(r); refusal != "" {
				return
			}
			conv := c.Conv
			step := control.chat(&c, r.PostForm.Get("prompt"))
			if step.Kind == core.ChatDrops {
				s.chats = slices.DeleteFunc(s.chats, func(open *chat) bool { return open.number == r.PathValue("n") })
			}
			act = s.beginStep(w, r, conv, step, control.focus)
			s.feed.publish(topicChat, "")
		}) {
			return
		}
	}
	if refusal != "" {
		s.refuse(w, r, refusal)
		return
	}
	act()
}

// beginStep records the start of step on conv, and returns the work and the
// answer to the request, for after the unlock. The caller holds s.mu.
func (s *Server) beginStep(w http.ResponseWriter, r *http.Request, conv *core.Conversation, step core.ChatStep, focus bool) func() {
	store := storeOf(r.Context())
	event, hidden := "", eventPanelHidden
	if r.PostForm.Has("session") {
		// The panel shows the list, and not the conversation of the entry.
		hidden = ""
	}
	run := func() {}
	switch step.Kind {
	case core.ChatPrompts:
		progress := "Starting an agent…"
		if conv.Started() {
			progress = "Sending to " + displaytext.OneLine(conv.Title()) + "…"
		}
		work, ok := store.services.PreparePrompt(s.log, &s.agentState, &s.conversations, conv, step.Prompt)
		if !ok {
			return func() { w.WriteHeader(http.StatusUnprocessableEntity) }
		}
		event, run = textTaken(work.Asked), func() { s.runPrompt(store, work, progress, focus) }
	case core.ChatFocuses:
		run = func() { s.focusAgent(store, step.Agent) }
	case core.ChatResumes:
		if s.agentState.BeginResume(step.Agent.Session) {
			run = func() { s.resumeAgent(store, step.Agent) }
		} else {
			run = func() { s.notify("Already resuming "+titleOf(step.Agent), false) }
		}
	case core.ChatCloses:
		closing := s.agentState.CloseStep(step.Agent)
		return func() {
			if hidden != "" {
				w.Header().Set("HX-Trigger", hidden)
			}
			s.answerClose(w, store, step.Agent, closing, false)
		}
	case core.ChatUnlinks:
		event, run = hidden, func() { s.unlinkAgent(store, step.Agent) }
	case core.ChatDrops:
		event = hidden
	default:
		return func() { w.WriteHeader(http.StatusUnprocessableEntity) }
	}
	return func() {
		run()
		if event != "" {
			w.Header().Set("HX-Trigger", event)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// runPrompt sends a prepared prompt of store. It runs on no context of the
// request or the store: a start cut short leaves an agent that nobody knows.
func (s *Server) runPrompt(store openStore, work core.PromptWork, progress string, focus bool) {
	ended := s.notifyProgress(progress)
	s.run("agent prompt", func() {
		// The file holds the prompt before a delivery after a store switch
		// marks it there (core.ApplyLeftDelivery).
		runSave(work.Save)
		delivery := work.Run(context.Background())
		ended()
		s.promptDelivered(store, delivery, focus)
	})
}

func runSave(save func()) {
	if save != nil {
		save()
	}
}

// saveConversations is the write of the conversations of the open store. The
// caller holds s.mu and runs it after the unlock.
func (s *Server) saveConversations() func() {
	return s.conversations.Save(s.log, s.store.services.AgentSessions, s.store.services.ActiveStorePath)
}

// promptDelivered records how a prompt of store ended, and waits for the answer
// to one the agent took. One of a store that is not open now goes to the file of
// that store alone, and one of a store that is open again to its conversation
// there. The stop does not drop a delivery: else the next start knows no agent of
// the conversation.
func (s *Server) promptDelivered(store openStore, d core.PromptDelivery, focus bool) {
	if d.LinkErr != nil {
		core.LogWriteFailure(s.log, "", d.LinkErr)
	}
	var save func()
	var result core.DeliveryResult
	pollInFlight := false
	record := func() {
		chats := make([]*core.Chat, len(s.chats))
		for i, open := range s.chats {
			chats[i] = &open.Chat
		}
		result = core.ApplyDelivery(&s.agentState, d, chats...)
		if result.Opened {
			s.agentState.Add(d.Agent)
			pollInFlight = s.agentState.OutdatePoll()
			s.feed.publish(topicAgents, "")
		}
		if result.Outcome != core.PromptTaken {
			s.reportUnseen(d.Conv, result.Report(d.Conv))
		}
		s.feed.publish(topicChat, "")
		save = s.saveConversations()
	}
	if !s.withStore(store.number, record) {
		kept := store.services.ReadConversations()
		s.mu.Lock()
		back := s.store.services.ActiveStorePath == store.services.ActiveStorePath && s.conversations.Rejoin(s.log, kept, d)
		if back {
			store = s.store
			record()
		} else {
			save = core.ApplyLeftDelivery(s.log, &s.agentState, d)
		}
		s.mu.Unlock()
		if !back {
			report, failed := d.ReportLeft()
			s.notify(displaytext.OneLine(report), !failed)
			runSave(save)
			return
		}
	}
	runSave(save)
	// A start links its agent also when the prompt failed.
	if result.Outcome == core.PromptTaken || result.Outcome == core.FirstPromptFailed {
		s.publishWrite(store)
	}
	if store.ctx.Err() != nil {
		return
	}
	if result.Opened && !pollInFlight {
		s.pollAgents()
	}
	if result.Outcome != core.PromptTaken {
		return
	}
	if focus {
		s.focusAgent(store, d.Agent)
	}
	s.awaitAnswer(store, func(ctx context.Context) core.Answer {
		return core.WaitForAnswer(ctx, store.services.Agents, d.Conv, d.Agent)
	})
}

// awaitAnswer runs work, which gets an answer, nil for none, on the context of
// store. An answer that ends with that context, at a store switch or the stop, is
// dropped: a note in its place would keep core.CatchUp from the real one.
func (s *Server) awaitAnswer(store openStore, work func(context.Context) core.Answer) {
	if work == nil {
		return
	}
	s.run("agent wait", func() {
		answer := work(store.ctx)
		var save func()
		if !s.whileOpen(store, func() {
			status := core.ApplyAnswer(&s.agentState, answer)
			s.reportUnseen(answer.Conv, answer.Report(status))
			s.feed.publish(topicChat, "")
			s.feed.publish(topicAgents, "")
			save = s.saveConversations()
		}) {
			return
		}
		runSave(save)
		s.pollAgentsAgain(store, func() {})
		// The agent may have changed the issues.
		s.publishWrite(store)
	})
}

// awaitJoined runs read, nil for none, which gets the last answer of an agent
// that the app did not prompt.
func (s *Server) awaitJoined(store openStore, read func(context.Context) core.Joined) {
	if read == nil {
		return
	}
	s.run("agent read", func() {
		joined := read(store.ctx)
		s.whileOpen(store, func() {
			core.ApplyJoined(joined)
			s.feed.publish(topicChat, "")
		})
	})
}

// catchUpChats gets the answers that the open chats missed. The agents can be
// unknown when a chat opens, so it runs after each poll.
func (s *Server) catchUpChats(store openStore) {
	var missed []func(context.Context) core.Answer
	s.whileOpen(store, func() {
		for _, open := range s.chats {
			if work := core.CatchUp(&s.agentState, store.services.Agents, open.Conv); work != nil {
				missed = append(missed, work)
			}
		}
	})
	for _, work := range missed {
		s.awaitAnswer(store, work)
	}
}

// reportUnseen makes conv the unread conversation and leaves a notice with a way
// to it, unless a visible page shows it: its transcript says it already. The
// caller holds s.mu.
func (s *Server) reportUnseen(conv *core.Conversation, report string) {
	if slices.ContainsFunc(s.chats, func(open *chat) bool { return open.Conv == conv && s.shownChats[open.number] > 0 }) {
		return
	}
	s.unread = conv
	s.addNotice(notice{Text: displaytext.OneLine(report), conv: conv})
}

// markSeen ends the unread mark and the notice of conv: a page shows it. The
// caller holds s.mu.
func (s *Server) markSeen(conv *core.Conversation) {
	if s.unread == conv {
		s.unread = nil
	}
	before := len(s.notices)
	s.notices = slices.DeleteFunc(s.notices, func(n notice) bool { return n.conv == conv })
	if len(s.notices) != before {
		s.feed.publish(topicNotices, "")
	}
}

// conversationOfNotice is what Open on the notice id shows, nil when the notice
// is gone. The caller holds s.mu.
func (s *Server) conversationOfNotice(id string) *core.Conversation {
	for _, n := range s.notices {
		if strconv.Itoa(n.ID) == id {
			return n.conv
		}
	}
	return nil
}

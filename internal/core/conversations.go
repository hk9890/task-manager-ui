package core

import (
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
	"github.com/hk9890/task-manager-ui/internal/domain"
)

// Conversation is one agent conversation: what is kept of it, and the live
// agent that holds it, zero until its first prompt started one. Busy is true
// while a prompt waits for its answer.
type Conversation struct {
	Kept  agentsession.Session
	Agent agent.Agent
	Busy  bool
	// Refused is the time of the turn of the last prompt that did not reach the
	// agent, zero for none.
	Refused time.Time

	// sendingIn is the store a prompt is on its way in, from PreparePrompt to
	// its delivery, else "".
	sendingIn string
}

// Started reports whether the conversation has an agent, live or gone.
func (c *Conversation) Started() bool { return c.Kept.Session != "" || c.Agent.Ref != "" }

// heldBy reports whether a is the agent of the conversation. An agent whose
// harness has not named its session yet is known by its handle alone.
func (c *Conversation) heldBy(a agent.Agent) bool {
	if c.Kept.Session != "" {
		return a.Session == c.Kept.Session
	}
	return c.Agent.Ref != "" && a.Ref == c.Agent.Ref
}

// Title is what the operator calls the conversation: the title of its agent, or
// its first prompt.
func (c *Conversation) Title() string {
	if title := c.Agent.Title(); title != "" {
		return title
	}
	return c.Kept.Title
}

// Conversations is the agent conversations of the store an interface shows.
// The zero value is ready to use.
type Conversations struct {
	// list holds the newest first.
	list []*Conversation
	// sending is the ones of the stores left with a prompt still on its way.
	sending []*Conversation
	// unreadable is true when the session file did not read: nothing is then
	// saved over it, because it may hold conversations a save would lose.
	unreadable bool
	// saveGen numbers the saves, and saver, this instance's own, drops one
	// that comes late.
	saveGen int
	saver   *agentsession.Saver
}

// LeaveStore forgets the conversations, which belong to the store the
// interface leaves. The numbers of its saves go on, and the prompts on their
// way: the delivery of each still comes.
func (c *Conversations) LeaveStore() {
	sending := slices.DeleteFunc(append(c.sending, c.list...), func(conv *Conversation) bool { return conv.sendingIn == "" })
	*c = Conversations{sending: sending, saveGen: c.saveGen, saver: c.saver}
}

// KeptConversations is one read of the session file of a store.
type KeptConversations struct {
	store    string
	sessions []agentsession.Session
	err      error
}

// ReadConversations reads the conversations kept of the store, for
// Conversations.Take: none when nothing is kept. It blocks, and takes no context:
// nothing cuts the read of one local file short.
func (s Services) ReadConversations() KeptConversations {
	kept := KeptConversations{store: s.ActiveStorePath}
	if s.AgentSessions != "" {
		kept.sessions, kept.err = agentsession.Load(s.AgentSessions, s.ActiveStorePath, time.Now())
	}
	return kept
}

// Take joins kept to the conversations of the open store, for each time one is
// opened: another instance of the app can have added a conversation, or turns
// to one that a chat shows. One with a prompt still on its way since the
// interface left this store is here again.
func (c *Conversations) Take(logger *slog.Logger, kept KeptConversations) {
	c.returnTo(kept.store)
	if kept.err != nil {
		if !c.unreadable {
			logger.Warn("agent sessions not loaded", "error", kept.err)
		}
		c.unreadable = true
		return
	}
	c.unreadable = false
	for _, s := range kept.sessions {
		conv := &Conversation{Kept: s}
		if at := slices.IndexFunc(c.list, func(held *Conversation) bool { return held.Kept.Same(s) }); at >= 0 {
			conv = c.list[at]
			later := s.Updated.After(conv.Kept.Updated)
			conv.Kept = conv.Kept.Merge(s)
			if !later {
				continue
			}
			c.list = slices.Delete(c.list, at, at+1)
		}
		at := slices.IndexFunc(c.list, func(held *Conversation) bool { return held.Kept.Updated.Before(conv.Kept.Updated) })
		if at < 0 {
			at = len(c.list)
		}
		c.list = slices.Insert(c.list, at, conv)
	}
}

// returnTo puts the conversations with a prompt still on its way in store, the
// open one, among the ones of it again.
func (c *Conversations) returnTo(store string) {
	for _, conv := range c.sending {
		if conv.sendingIn != "" && conv.sendingIn == store {
			c.Add(conv)
		}
	}
	c.sending = slices.DeleteFunc(c.sending, func(conv *Conversation) bool { return conv.sendingIn == "" || conv.sendingIn == store })
}

// Rejoin reports whether the interface is back in the store that the prompt of
// d began in, with store the open one, and has its conversation: ApplyDelivery
// then records d as if the interface had never left. It needs no read of the
// session file: a save joins what the file holds.
func (c *Conversations) Rejoin(store string, d PromptDelivery) bool {
	if store != d.store {
		return false
	}
	c.returnTo(store)
	return slices.Contains(c.list, d.Conv)
}

// Save takes a snapshot of the conversations and returns the write of it to
// the file of the store at storeDir in dir, or nil when none is kept. The
// write blocks and may run on any goroutine: writes run one at a time, and an
// older snapshot is never written over a newer one (agentsession.Saver).
func (c *Conversations) Save(logger *slog.Logger, dir, storeDir string) func() {
	if dir == "" || storeDir == "" || c.unreadable {
		return nil
	}
	if c.saver == nil {
		c.saver = &agentsession.Saver{}
	}
	c.saveGen++
	gen, saver := c.saveGen, c.saver
	sessions := make([]agentsession.Session, 0, len(c.list))
	for _, conv := range c.list {
		s := conv.Kept
		s.Turns = slices.Clone(s.Turns)
		sessions = append(sessions, s)
	}
	return func() {
		if err := saver.SaveNewest(dir, storeDir, gen, sessions); err != nil {
			logger.Warn("agent sessions not saved", "error", err)
		}
	}
}

// Add puts conv first, unless it is one of the conversations already.
func (c *Conversations) Add(conv *Conversation) {
	if !slices.Contains(c.list, conv) {
		c.list = slices.Insert(c.list, 0, conv)
	}
}

// busyOn reports whether a prompt to a waits for its answer, or can wait for it:
// until a start returns, nothing says which agent is the new one, so it can be each
// agent that holds no conversation. A prompt of a store left counts until its
// delivery: nothing records its answer here.
func (c *Conversations) busyOn(a agent.Agent) bool {
	left := slices.DeleteFunc(slices.Clone(c.sending), func(conv *Conversation) bool { return conv.sendingIn == "" })
	starting := false
	for _, conv := range slices.Concat(c.list, left) {
		if conv.heldBy(a) {
			return conv.Busy
		}
		starting = starting || conv.Busy && !conv.Started()
	}
	return starting
}

// For is the conversation to open in the context x. A selected agent has its
// own (OfAgent). A selected text begins a new one. When the context is one
// issue, it is the one of the live agent linked to it; else the last one kept
// on the issue; else one on the gone agent a link label names, so the next
// prompt resumes it. Else it is a new one.
func (c *Conversations) For(x AgentContext) *Conversation {
	if x.Agent != nil {
		return c.OfAgent(*x.Agent)
	}
	chips := x.Chips()
	if x.SelectedText != "" || len(chips) != 1 || len(chips[0].IssueIDs) != 1 {
		return &Conversation{}
	}
	id := chips[0].IssueIDs[0]
	for _, a := range x.LinkedAgents {
		if a.Status != agent.Gone && a.Session != "" {
			conv := c.OfAgent(a)
			if len(conv.Kept.IssueIDs) == 0 {
				conv.Kept.IssueIDs = []string{id}
			}
			return conv
		}
	}
	for _, conv := range c.list {
		if len(conv.Kept.IssueIDs) == 1 && conv.Kept.IssueIDs[0] == id {
			return conv
		}
	}
	for _, a := range x.LinkedAgents {
		if a.Session != "" {
			return &Conversation{Kept: agentsession.Session{Session: a.Session, Title: a.Title(), IssueIDs: []string{id}}}
		}
	}
	return &Conversation{}
}

// OfAgent is the conversation the agent holds, or a new one on it, so a
// follow-up goes to that agent.
func (c *Conversations) OfAgent(a agent.Agent) *Conversation {
	for _, conv := range c.list {
		if a.Session != "" && conv.Kept.Session == a.Session {
			conv.Agent = a
			return conv
		}
	}
	return &Conversation{Agent: a, Kept: agentsession.Session{Session: a.Session, Title: a.Title()}}
}

// SessionEntry is one row of the Sessions list: an agent of the project,
// with the conversation kept on it, or a kept conversation of no listed agent.
type SessionEntry struct {
	Agent agent.Agent
	Issue *domain.IssueSummary
	Conv  *Conversation
}

// SessionEntries is the Sessions list: rows, the ones of the Agents list, then
// the kept conversations of no such agent, the last changed first.
func (c *Conversations) SessionEntries(rows []AgentRow) []SessionEntry {
	var entries []SessionEntry
	seen := make(map[string]bool)
	for _, row := range rows {
		entry := SessionEntry{Agent: row.Agent, Issue: row.Issue}
		for _, conv := range c.list {
			if row.Agent.Session != "" && conv.Kept.Session == row.Agent.Session {
				entry.Conv = conv
			}
		}
		seen[row.Agent.Key()] = true
		entries = append(entries, entry)
	}
	kept := slices.Clone(c.list)
	slices.SortStableFunc(kept, func(a, b *Conversation) int { return b.Kept.Updated.Compare(a.Kept.Updated) })
	for _, conv := range kept {
		if conv.Kept.Session != "" && seen[conv.Kept.Session] {
			continue
		}
		entries = append(entries, SessionEntry{Conv: conv})
	}
	return entries
}

// Session is the session of the entry, "" when it has none yet.
func (e SessionEntry) Session() string {
	if e.Agent.Session != "" || e.Conv == nil {
		return e.Agent.Session
	}
	return e.Conv.Kept.Session
}

// Label is the title and the issues of the entry.
func (e SessionEntry) Label() string {
	title, issues := e.Agent.Title(), ""
	if e.Conv != nil && e.Conv.Kept.Title != "" {
		title = e.Conv.Kept.Title
	}
	switch {
	case e.Issue != nil:
		issues = e.Issue.ID
	case e.Conv != nil:
		issues = strings.Join(e.Conv.Kept.IssueIDs, " ")
	}
	return strings.TrimSpace(title + "  " + issues)
}

// Key tells the entry from the others of the list, whatever its row: a poll
// sorts the agents again, and an answer the kept conversations.
func (e SessionEntry) Key() string {
	if key := e.Agent.Key(); key != "" {
		return key
	}
	if e.Conv.Kept.Session != "" {
		return e.Conv.Kept.Session
	}
	return "kept " + e.Conv.Kept.Created.String()
}

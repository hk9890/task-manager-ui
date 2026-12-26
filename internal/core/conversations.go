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
}

// Started reports whether the conversation has an agent, live or gone.
func (c *Conversation) Started() bool { return c.Kept.Session != "" || c.Agent.Ref != "" }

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
	// list holds the newest first, read from the session file once (loaded).
	list   []*Conversation
	loaded bool
	// unreadable is true when the session file did not read: nothing is then
	// saved over it, because it may hold conversations a save would lose.
	unreadable bool
	// saveGen numbers the saves, and saver, this instance's own, drops one
	// that comes late.
	saveGen int
	saver   *agentsession.Saver
}

// LeaveStore forgets the conversations, which belong to the store the
// interface leaves. The numbers of its saves go on.
func (c *Conversations) LeaveStore() {
	*c = Conversations{saveGen: c.saveGen, saver: c.saver}
}

// Load reads the conversations of the store at storeDir kept in dir, on the
// first call for a store only. An empty dir keeps none.
func (c *Conversations) Load(logger *slog.Logger, dir, storeDir string) {
	if dir == "" || c.loaded {
		return
	}
	c.loaded = true
	sessions, err := agentsession.Load(dir, storeDir, time.Now())
	if err != nil {
		c.unreadable = true
		logger.Warn("agent sessions not loaded", "error", err)
		return
	}
	slices.SortFunc(sessions, func(a, b agentsession.Session) int { return b.Updated.Compare(a.Updated) })
	c.list = nil
	for _, s := range sessions {
		c.list = append(c.list, &Conversation{Kept: s})
	}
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

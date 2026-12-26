package web

import (
	"context"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/agentsession"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

// The agent panel: which chat a page shows, and what its controls post. The
// prompts and their answers are in chat_flow.go.

// maxChats is the most chats the server keeps. A tab that shows an older one
// opens its conversation again.
const maxChats = 100

// chat is one open view of a conversation, under the number that a tab keeps.
// The number has the random part of the process, so one of an earlier process
// names no chat.
type chat struct {
	core.Chat
	number string
}

// shownChat is c as the page of the post shows it: without the chips that the
// operator removed there. The tab alone knows them, for the chat it names. The
// caller holds s.mu.
func shownChat(r *http.Request, c *chat) *chat {
	if r.FormValue("chat") != c.number {
		return c
	}
	return &chat{Chat: c.Without(r.Form["dropped"]), number: c.number}
}

// chatOf is the chat with number, nil when there is none. The caller holds
// s.mu.
func (s *Server) chatOf(number string) *chat {
	at := slices.IndexFunc(s.chats, func(c *chat) bool { return c.number == number })
	if at < 0 {
		return nil
	}
	// The chat used last stands last, so maxChats drops the one of the oldest
	// use.
	found := s.chats[at]
	s.chats = append(slices.Delete(s.chats, at, at+1), found)
	return found
}

// addChat gives c a number. The caller holds s.mu.
func (s *Server) addChat(c core.Chat) *chat {
	s.openedChats++
	added := &chat{Chat: c, number: s.process + "-" + strconv.Itoa(s.openedChats)}
	if len(s.chats) == maxChats {
		s.chats = slices.Delete(s.chats, 0, 1)
	}
	s.chats = append(s.chats, added)
	return added
}

// refuseChat answers a post of the panel that cannot go: with no store open, or
// where no agent can start. It reports whether it did.
func (s *Server) refuseChat(w http.ResponseWriter, r *http.Request) bool {
	if s.writeNoStore(w, r) || !parsePost(w, r) {
		return true
	}
	services := storeOf(r.Context()).services
	if off := services.AgentsOff(core.ProjectRootMissing(services.ProjectRoot)); off != "" {
		s.refuse(w, r, displaytext.OneLine(off))
		return true
	}
	return false
}

// serveOpenChat opens the conversation that the post asks for: the one of a
// notice, the unread one, a session of the list, or the one of the context that
// the page shows. A selected text joins the chat of an open panel.
func (s *Server) serveOpenChat(w http.ResponseWriter, r *http.Request) {
	if s.refuseChat(w, r) {
		return
	}
	services, form := storeOf(r.Context()).services, r.PostForm
	selection := form.Get("selection")
	if form.Has("selection") && strings.TrimSpace(selection) == "" {
		s.refuse(w, r, "No text is selected.")
		return
	}
	var conv *core.Conversation
	joined := ""
	kept := services.ReadConversations()
	if !s.finish(w, r, func() {
		s.conversations.Take(s.log, kept)
		switch {
		case form.Has("notice"):
			conv = s.conversationOfNotice(form.Get("notice"))
		case form.Has("unread"):
			conv = s.unread
		case form.Has("selection") && form.Has("open"):
			if open := s.chatOf(form.Get("chat")); open != nil {
				open.AddText(selection)
				joined = open.number
			}
		}
	}) {
		return
	}
	switch {
	case joined != "":
		s.writePanel(w, r, joined)
	case conv != nil:
		s.openSession(w, r, core.SessionEntry{Conv: conv})
	case form.Has("notice"):
		s.refuse(w, r, "That notice is gone. Sessions lists its conversation.")
	case form.Has("session"):
		if entry, ok := s.postedSession(w, r); ok {
			s.openSession(w, r, entry)
		}
	default:
		s.openContext(w, r)
	}
}

// postedSession is the entry of the Sessions list with the posted key. When
// there is none it answers the request, and ok is false.
func (s *Server) postedSession(w http.ResponseWriter, r *http.Request) (entry core.SessionEntry, ok bool) {
	ctx, done := readContext(r)
	defer done()
	rows, err := s.readAgentRows(ctx, storeOf(r.Context()), s.liveAgents())
	if s.writeReadError(w, r, err, "the agents were not read", "The sessions could not be read") {
		return core.SessionEntry{}, false
	}
	if !s.finish(w, r, func() {
		for _, listed := range s.conversations.SessionEntries(rows) {
			if listed.Key() == r.PostForm.Get("session") {
				entry, ok = listed, true
			}
		}
	}) {
		return core.SessionEntry{}, false
	}
	if !ok {
		s.refuse(w, r, "The selected session left the list.")
	}
	return entry, ok
}

// openSession answers with the panel on the session of entry.
func (s *Server) openSession(w http.ResponseWriter, r *http.Request, entry core.SessionEntry) {
	store := storeOf(r.Context())
	var ids []string
	if !s.finish(w, r, func() {
		if entry.Conv != nil {
			ids = slices.Clone(entry.Conv.Kept.IssueIDs)
		}
	}) {
		return
	}
	ctx, done := readContext(r)
	defer done()
	issues := core.ReadIssues(ctx, store.services.Repo, ids)
	s.showChat(w, r, func(open *chat) *chat {
		if open != nil && open.Conv == entry.Conv {
			return open
		}
		var c core.Chat
		c.ShowSession(&s.conversations, entry)
		c.TakeIssues(issues)
		return s.addChat(c)
	})
}

// openContext answers with the panel on the context that the page shows, or on
// the issue or the agent that the post names.
func (s *Server) openContext(w http.ResponseWriter, r *http.Request) {
	ctx, done := readContext(r)
	defer done()
	x, missing, err := s.readAgentContext(ctx, storeOf(r.Context()), r.PostForm)
	if s.writeReadError(w, r, err, "the context of an agent was not read", "The context for the agent could not be read") {
		return
	}
	if missing != "" {
		s.refuse(w, r, missing)
		return
	}
	x.SelectedText = r.PostForm.Get("selection")
	s.showChat(w, r, func(open *chat) *chat {
		if x.Agent == nil && x.Issue != nil {
			x.LinkedAgents = core.LinkedAgents(s.agentState.BySession(), s.agentState.PolledAt(), *x.Issue)
		}
		// The panel hidden on the same context shows the same conversation
		// again. One with a removed chip does not show it any more.
		if open != nil && x.SelectedText == "" && open.WholeBoard() == x.WholeBoard && shownChat(r, open).Shows(x) {
			return open
		}
		var c core.Chat
		c.Open(&s.conversations, x)
		return s.addChat(c)
	})
}

// showChat answers with the panel on the chat that choose gives, under the
// lock, from the one the tab shows now, nil for none.
func (s *Server) showChat(w http.ResponseWriter, r *http.Request, choose func(open *chat) *chat) {
	store := storeOf(r.Context())
	number := ""
	var catchUp func(context.Context) core.Answer
	var join func(context.Context) core.Joined
	if !s.finish(w, r, func() {
		shown := choose(s.chatOf(r.PostForm.Get("chat")))
		number = shown.number
		s.shareConversation(shown)
		catchUp = core.CatchUp(&s.agentState, store.services.Agents, shown.Conv)
		join = core.Join(&s.agentState, store.services.Agents, shown.Conv)
		s.markSeen(shown.Conv)
	}) {
		return
	}
	s.awaitAnswer(store, catchUp)
	s.awaitJoined(store, join)
	s.writePanel(w, r, number)
}

// shareConversation gives c the conversation that another chat shows on the
// same agent. No list has that one before its first prompt, and two of them
// would send two prompts at once. What the agent said last is read again. The
// caller holds s.mu.
func (s *Server) shareConversation(c *chat) {
	kept := c.Conv.Kept
	if kept.Session == "" || !kept.Created.IsZero() {
		return
	}
	for _, other := range s.chats {
		if other.Conv != c.Conv && other.Conv.Kept.Session == kept.Session && other.Conv.Kept.Created.IsZero() {
			other.Conv.Agent, other.Conv.Kept.Turns = c.Conv.Agent, nil
			c.Conv = other.Conv
			return
		}
	}
}

// readAgentContext is what the page of the post shows, for an agent. An issue or
// an agent that the post names stands in place of the one of the page. missing
// says that the store has no such issue or the host no such agent.
func (s *Server) readAgentContext(ctx context.Context, store openStore, form url.Values) (x core.AgentContext, missing string, err error) {
	page, err := url.Parse(form.Get("page"))
	if err != nil {
		page = &url.URL{}
	}
	issueID, agentKey := form.Get("issue"), form.Get("agent")
	if issueID == "" && agentKey == "" {
		issueID = issueOfPage(page)
		if page.Path == "/agents" {
			agentKey = page.Query().Get("agent")
		}
	}
	if agentKey != "" {
		rows, err := s.readAgentRows(ctx, store, s.liveAgents())
		if err != nil {
			return x, "", err
		}
		at := slices.IndexFunc(rows, func(row core.AgentRow) bool { return row.Agent.Key() == agentKey })
		if at < 0 {
			return x, "That agent is not listed any more.", nil
		}
		x.Agent = &rows[at].Agent
		if issue := rows[at].Issue; issue != nil {
			x.Issue = &domain.IssueDetail{Summary: *issue}
		}
		return x, "", nil
	}
	if page.Path == "/board" {
		var query core.Query
		query.Set(page.Query().Get("q"))
		x.WholeBoard = query.Empty() && issueID == ""
		if !query.Empty() {
			data, err := store.services.Repo.Dashboard(ctx, repository.DashboardOptions{ClosedLimit: 1})
			if err != nil {
				return x, "", err
			}
			var open [][]domain.IssueSummary
			for _, column := range core.NewBoard(core.DashboardInputs(data, 1)).Columns {
				if column.Status != domain.StatusClosed {
					open = append(open, query.Filter(column.Issues))
				}
			}
			x.Query = query.Text()
			x.QueryIssues, x.QueryTotal = core.FirstOpen(open, core.ContextIssueLimit)
		}
	}
	if issueID != "" {
		detail, err := store.services.Repo.Issue(ctx, issueID)
		if errors.Is(err, repository.ErrIssueNotFound) {
			return x, "The store has no issue " + displaytext.OneLine(issueID) + ".", nil
		}
		if err != nil {
			return x, "", err
		}
		x.Issue = &detail
	}
	return x, "", nil
}

// issueOfPage is the issue that the page at address is about, "" for none.
func issueOfPage(address *url.URL) string {
	if address.Path == "/docs" {
		return address.Query().Get("doc")
	}
	rest, _ := strings.CutPrefix(address.Path, "/issues/")
	id, _, _ := strings.Cut(rest, "/")
	if rest == address.Path || id == "new" {
		return ""
	}
	return id
}

type chatView struct {
	// Number is empty when the tab has no chat that the server knows.
	Number string
	// Since is the value of the feed from before the read, as a page has it.
	Since string
	// Update says that the answer is for a panel that is drawn already.
	Update bool
	Title  string
	Mark   agentMark
	// Working is what the agent does now, "" while it does nothing.
	Working    string
	Chips      []chipView
	WholeBoard bool
	MayChange  bool
	Intents    []intentView
	// About is the issue of the chat, and Comments the address of its
	// comments, "" for none.
	About    string
	Comments string
	Turns    []turnView
	// Listed says that the Sessions list stands in place of the transcript.
	Listed   bool
	Sessions []sessionView
	// Offer is the issue of the page when the chat is not about it.
	Offer *offerView
}

// URL is the address of the panel.
func (v chatView) URL() string {
	if v.Number == "" {
		return "/chats/none"
	}
	return "/chats/" + v.Number
}

type chipView struct{ Key, Label string }

type intentView struct{ Name, Help string }

type turnView struct {
	Role  string
	Label string
	Text  string
	// Body is an answer as Markdown.
	Body template.HTML
	// Prompt is the mark of a prompt (promptMark), and Refused says that it did
	// not reach the agent.
	Prompt  string
	Refused bool
}

// promptMark tells rules.js one prompt from another, by the time of its turn.
func promptMark(asked time.Time) string { return strconv.FormatInt(asked.UnixNano(), 10) }

type sessionView struct {
	Key   string
	Label string
	Mark  agentMark
	// HasAgent says that Terminal and Close can act, and Gone that the close is
	// an unlink.
	HasAgent bool
	Gone     bool
}

type offerView struct{ ID, Title string }

// serveChat answers with the panel, or with the part of it that changes.
func (s *Server) serveChat(w http.ResponseWriter, r *http.Request) {
	if s.writeNoStore(w, r) {
		return
	}
	s.writePanel(w, r, r.PathValue("n"))
}

func (s *Server) writePanel(w http.ResponseWriter, r *http.Request, number string) {
	store := storeOf(r.Context())
	ctx, done := readContext(r)
	defer done()
	view := chatView{Since: stateOf(r.Context()).since, Update: r.FormValue("part") == "update", Listed: r.FormValue("sessions") == "1"}
	var rows []core.AgentRow
	if view.Listed {
		var err error
		rows, err = s.readAgentRows(ctx, store, s.liveAgents())
		if s.writeReadError(w, r, err, "the agents were not read", "The sessions could not be read") {
			return
		}
	}
	var offered domain.IssueDetail
	if page, err := url.Parse(r.FormValue("page")); err == nil && issueOfPage(page) != "" {
		// The page itself says why its issue is not read.
		offered, _ = store.services.Repo.Issue(ctx, issueOfPage(page))
	}
	var turns []agentsession.Turn
	var refused time.Time
	kept := store.services.ReadConversations()
	if !s.finish(w, r, func() {
		s.conversations.Take(s.log, kept)
		if view.Listed {
			view.Sessions = s.newSessionViews(s.conversations.SessionEntries(rows))
		}
		if c := s.chatOf(number); c != nil {
			c = shownChat(r, c)
			s.fillChatView(&view, c)
			turns, refused = slices.Clone(c.Conv.Kept.Turns), c.Conv.Refused
			if id := offered.Summary.ID; id != "" && !slices.Contains(core.ChipIssueIDs(c.Chips), id) {
				view.Offer = &offerView{ID: id, Title: issueTitle(offered.Summary.Title)}
			}
		}
	}) {
		return
	}
	for _, turn := range turns {
		view.Turns = append(view.Turns, newTurnView(turn, refused))
	}
	for _, intent := range store.services.Config.Agent.Intents {
		view.Intents = append(view.Intents, intentView{Name: "/" + intent.Name, Help: displaytext.OneLine(intent.Prompt)})
	}
	name := "panel"
	if view.Update {
		name = "panel-update"
	}
	s.write(w, http.StatusOK, chatTemplate, name, view, true)
}

// fillChatView copies what the panel shows of c. The caller holds s.mu.
func (s *Server) fillChatView(view *chatView, c *chat) {
	view.Number = c.number
	view.WholeBoard, view.MayChange = c.WholeBoard(), c.MayChange
	view.Title, view.Mark = "New conversation", agentMark{Status: "new", Words: "new"}
	if c.Conv.Started() || c.Conv.Busy {
		view.Title = displaytext.OneLine(c.Conv.Title())
		view.Mark = markOf(s.agentState.StatusOf(c.Conv))
	}
	switch s.agentState.StatusOf(c.Conv) {
	case agent.Running:
		view.Working = "Agent is working"
		if live, ok := s.agentState.AgentOf(c.Conv); ok && live.Activity != "" {
			view.Working += " · " + displaytext.OneLine(live.Activity)
		}
	case agent.NeedsYou:
		view.Working = "The agent waits for you in its tab: Terminal brings it to the front."
	}
	for _, chip := range c.Chips {
		view.Chips = append(view.Chips, chipView{Key: chip.Key, Label: chip.Label})
	}
	if id := c.IssueID(); id != "" {
		view.About, view.Comments = displaytext.OneLine(id), commentsURL(id)
	}
}

func newTurnView(turn agentsession.Turn, refused time.Time) turnView {
	view := turnView{Role: turn.Role, Text: displaytext.Lines(turn.Text)}
	switch turn.Role {
	case agentsession.RoleYou:
		view.Label, view.Prompt, view.Refused = "You", promptMark(turn.At), turn.At.Equal(refused)
	case agentsession.RoleAgent:
		view.Label, view.Body = "Agent", renderMarkdown(turn.Text)
	}
	return view
}

func (s *Server) newSessionViews(entries []core.SessionEntry) []sessionView {
	views := make([]sessionView, 0, len(entries))
	for _, entry := range entries {
		status := s.agentState.StatusOfEntry(entry)
		views = append(views, sessionView{
			Key:      entry.Key(),
			Label:    displaytext.OneLine(entry.Label()),
			Mark:     markOf(status),
			HasAgent: entry.Agent.Ref != "" || entry.Session() != "",
			Gone:     status == agent.Gone,
		})
	}
	return views
}

// serveNewChat answers with the panel on a new conversation with the context
// that the page shows.
func (s *Server) serveNewChat(w http.ResponseWriter, r *http.Request) {
	if s.refuseChat(w, r) {
		return
	}
	number, refusal := "", ""
	if !s.finish(w, r, func() {
		var c core.Chat
		if c, refusal = s.postedChat(r); refusal != "" {
			return
		}
		c.New()
		// The page shows a selected text, and the new agent does not have it.
		for i := range c.Chips {
			c.Chips[i].Sent = false
		}
		number = s.addChat(c).number
	}) {
		return
	}
	if refusal != "" {
		s.refuse(w, r, refusal)
		return
	}
	s.writePanel(w, r, number)
}

// postedChat is the chat of the path as its page shows it: with the posted chips
// alone, and under the posted switch. Another tab with the same chat cannot
// change it. refusal says why there is none. The caller holds s.mu.
func (s *Server) postedChat(r *http.Request) (c core.Chat, refusal string) {
	open := s.chatOf(r.PathValue("n"))
	if open == nil {
		return c, "This conversation is not open any more. Agent or Sessions opens it again."
	}
	c, ok := open.Only(r.PostForm["chip"], r.PostForm.Get("may-change") == "1")
	if !ok {
		return c, "Nothing was sent: the page shows a context that the server does not know. Load the page again."
	}
	return c, ""
}

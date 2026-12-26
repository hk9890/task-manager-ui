package web

import (
	"context"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hk9890/task-manager-ui/internal/agent"
	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

// agentMark is the status of an agent and the words that say it.
type agentMark struct {
	Status string
	Words  string
}

func markOf(status agent.Status) agentMark {
	return agentMark{Status: string(status), Words: displaytext.OneLine(agent.StatusWord(status))}
}

type agentsView struct {
	Query  string
	Groups []agentGroupView
	// Empty is why there is no row, in place of the groups.
	Empty string
	// Selected is the key in the address, "" for none, and Pane that agent, nil
	// when it is not listed.
	Selected string
	Pane     *agentPane
}

type agentGroupView struct {
	// Anchor is the id of the group in the page.
	Anchor string
	Title  string
	// Count is the agents of the group, or "1 of 4" under a filter.
	Count string
	Cards []agentCard
}

type agentCard struct {
	Key   string
	Title []core.MatchRun
	Mark  agentMark
	// PaneURL shows the agent beside the list as it is filtered now, and
	// SelectURL under the text that the filter field holds at the click.
	PaneURL   string
	SelectURL string
	Selected  bool
	Activity  []core.MatchRun
	// Label is empty when the title is the label.
	Label      []core.MatchRun
	IssueID    []core.MatchRun
	IssueTitle []core.MatchRun
}

type agentPane struct {
	// Key is what a button posts, so it is not cleaned.
	Key      string
	Title    string
	Mark     agentMark
	Gone     bool
	Activity string
	Label    string
	Session  string
	Issue    *cardView
	Message  template.HTML
	// Note stands in place of Message: why there is none.
	Note string
}

func agentURL(key string) string { return "/agents?" + url.Values{"agent": {key}}.Encode() }

// liveAgents is what the server knew of the live agents at one moment.
type liveAgents struct {
	list      []agent.Agent
	known     bool
	polledAt  time.Time
	pollErr   error
	bySession map[string]agent.Agent
	statuses  map[string]agent.Status
}

func (s *Server) liveAgents() liveAgents {
	s.mu.Lock()
	defer s.mu.Unlock()
	return liveAgents{
		list:      slices.Clone(s.agentState.Live()),
		known:     s.agentState.Known(),
		polledAt:  s.agentState.PolledAt(),
		pollErr:   s.agentState.PollErr(),
		bySession: s.agentState.BySession(),
		statuses:  s.agentState.StatusBySession(),
	}
}

// readAgentRows is every agent of the project, linked or not, with live as the
// live ones. A link label that only the next poll can tell from a gone agent
// has no row (core.AgentRows): the page is then read again after that poll.
func (s *Server) readAgentRows(ctx context.Context, store openStore, live liveAgents) ([]core.AgentRow, error) {
	repo := store.services.Repo
	issues, err := core.AgentLinkedIssues(ctx, repo)
	if err != nil {
		return nil, err
	}
	data, err := repo.Dashboard(ctx, repository.DashboardOptions{ClosedLimit: 1})
	if err != nil {
		return nil, err
	}
	rows, withheld := core.AgentRows(live.list, live.known, live.polledAt, issues, core.CommentLinks(data.InProgress, data.InProgressSessions))
	if withheld {
		s.awaitPollAfter(store, live.polledAt)
	}
	return rows, nil
}

func (s *Server) serveAgents(w http.ResponseWriter, r *http.Request) {
	if s.writeNoStore(w, r) {
		return
	}
	store, live := storeOf(r.Context()), s.liveAgents()
	ctx, done := readContext(r)
	defer done()
	rows, err := s.readAgentRows(ctx, store, live)
	if s.writeReadError(w, r, err, "the agents were not read", "The agents could not be read") {
		return
	}
	var query core.Query
	query.Set(r.URL.Query().Get("q"))
	selected := r.URL.Query().Get("agent")
	view := newAgentsView(rows, query, selected)
	if len(rows) == 0 {
		view.Empty = "No agents"
		switch absent := store.services.AgentsAbsent(core.ProjectRootMissing(store.services.ProjectRoot), live.pollErr); {
		case absent != "":
			view.Empty += ": " + displaytext.OneLine(absent)
		case !live.known:
			view.Empty = "Waiting for the agent host…"
		}
	}
	if at := slices.IndexFunc(rows, func(row core.AgentRow) bool { return row.Agent.Key() == selected }); at >= 0 {
		view.Pane = s.newAgentPane(store, rows[at])
	}
	s.writePage(w, r, http.StatusOK, agentsTemplate, "Agents", "/agents", view)
}

func newAgentsView(rows []core.AgentRow, query core.Query, selected string) agentsView {
	view := agentsView{Query: query.Text(), Selected: selected}
	shown := query.FilterAgents(rows)
	if len(shown) == 0 {
		view.Empty = "No agent matches"
	}
	for _, group := range []struct {
		anchor, title string
		linked        bool
	}{{"linked", core.LinkedAgentsTitle, true}, {"not-linked", core.UnlinkedAgentsTitle, false}} {
		others := func(row core.AgentRow) bool { return (row.Issue != nil) != group.linked }
		cards := slices.DeleteFunc(slices.Clone(shown), others)
		if len(cards) == 0 {
			continue
		}
		count := strconv.Itoa(len(cards))
		if !query.Empty() {
			count += " of " + strconv.Itoa(len(slices.DeleteFunc(slices.Clone(rows), others)))
		}
		out := agentGroupView{Anchor: group.anchor, Title: group.title, Count: count}
		for _, row := range cards {
			out.Cards = append(out.Cards, newAgentCard(row, query, selected))
		}
		view.Groups = append(view.Groups, out)
	}
	return view
}

func newAgentCard(row core.AgentRow, query core.Query, selected string) agentCard {
	runs := func(text string) []core.MatchRun { return core.MatchRuns(displaytext.OneLine(text), query.Words()) }
	key := row.Agent.Key()
	card := agentCard{
		Key:       key,
		Title:     runs(row.Agent.Title()),
		Mark:      markOf(row.Agent.Status),
		PaneURL:   "/agents?" + url.Values{"q": {query.Text()}, "agent": {key}}.Encode(),
		SelectURL: agentURL(key),
		Selected:  key == selected,
		Activity:  runs(row.Agent.Activity),
	}
	if row.Agent.Title() != row.Agent.Label {
		card.Label = runs(row.Agent.Label)
	}
	if row.Issue != nil {
		card.IssueID = runs(row.Issue.ID)
		card.IssueTitle = core.MatchRuns(issueTitle(row.Issue.Title), query.Words())
	}
	return card
}

// newAgentPane is the pane of row. It starts the read of the last message when
// that is due (core.LastMessages): the pane says so until the read is over.
func (s *Server) newAgentPane(store openStore, row core.AgentRow) *agentPane {
	a := row.Agent
	pane := &agentPane{
		Key:      a.Key(),
		Title:    displaytext.OneLine(a.Title()),
		Mark:     markOf(a.Status),
		Gone:     a.Status == agent.Gone,
		Activity: displaytext.OneLine(a.Activity),
		Session:  displaytext.OneLine(a.Session),
	}
	if a.Title() != a.Label {
		pane.Label = displaytext.OneLine(a.Label)
	}
	if row.Issue != nil {
		card := newCardView(*row.Issue, "", core.Query{})
		pane.Issue = &card
	}
	if pane.Gone {
		pane.Note = "The host no longer runs this agent. Resume it to read what it said."
		return pane
	}
	switch last, known := s.lastMessage(store, a); {
	case !known:
		pane.Note = "reading…"
	case last.Err != nil:
		pane.Note = "read failed: " + displaytext.OneLine(last.Err.Error())
	case strings.TrimSpace(last.Text) == "":
		pane.Note = "(nothing yet)"
	default:
		pane.Message = renderMarkdown(last.Text)
	}
	return pane
}

// lastMessage is the last message of the live agent a, and false while none is
// known. The read runs beside the request, and its end is a change of the
// agents.
func (s *Server) lastMessage(store openStore, a agent.Agent) (last core.LastMessage, known bool) {
	begin := false
	s.whileOpen(store, func() {
		begin = s.lastMessages.Begin(a)
		last, known = s.lastMessages.Of(a)
	})
	if begin {
		s.run("agent read", func() {
			text, err := store.services.Agents.Read(store.ctx, a)
			if err != nil {
				s.log.Debug("reading the last message of an agent failed", "error", err.Error())
			}
			s.whileOpen(store, func() {
				s.lastMessages.End(a, text, err)
				s.feed.publish(topicAgents, "")
			})
		})
	}
	return last, known
}

// newIssueAgents is the agents linked to the issue.
func (s *Server) newIssueAgents(store openStore, detail domain.IssueDetail) []linkedAgentView {
	live := s.liveAgents()
	// The row of a label withheld here comes with the next poll, as on /agents.
	if _, withheld := core.AgentRows(live.list, live.known, live.polledAt, []domain.IssueSummary{detail.Summary}, nil); withheld {
		s.awaitPollAfter(store, live.polledAt)
	}
	var linked []linkedAgentView
	for _, a := range core.LinkedAgents(live.bySession, live.polledAt, detail) {
		linked = append(linked, linkedAgentView{
			Key:   a.Key(),
			URL:   agentURL(a.Key()),
			Title: displaytext.OneLine(a.Title()),
			Mark:  markOf(a.Status),
		})
	}
	return linked
}

type linkedAgentView struct {
	Key   string
	URL   string
	Title string
	Mark  agentMark
}

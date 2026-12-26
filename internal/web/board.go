package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

type boardView struct {
	Query string
	// Depth is how many closed issues the page asked for, and 0 for the first
	// ones alone.
	Depth   int
	Columns []columnView
}

type columnView struct {
	// Anchor is the id of the column in the page.
	Anchor string
	Title  string
	// DropHint is what the head says while a card is dragged.
	DropHint string
	// Count is the issues of the column, or "3 of 41" under a filter.
	Count string
	Cards []cardView
	// Unloaded is how many issues of the column were not read, and More the
	// address of the board with the next ones. AtEnd says that the end of the
	// column loads them when it comes into view.
	Unloaded int
	More     string
	AtEnd    bool
}

type dividerView struct {
	ID   string
	Text string
}

type cardView struct {
	// Dividers stand before the card.
	Dividers   []dividerView
	ID         string
	URL        string
	IDRuns     []core.MatchRun
	Title      []core.MatchRun
	Type       string
	Priority   int
	ShowStatus bool
	Status     string
	// Agent is the agent mark, nil for a card with no live agent.
	Agent *agentMark
}

// problemView is why there is nothing to show.
type problemView struct {
	Title string
	Text  string
}

func (s *Server) serveBoard(w http.ResponseWriter, r *http.Request) {
	if s.writeNoStore(w, r) {
		return
	}
	live := s.liveAgents()
	depth := closedDepth(r.URL.Query().Get("closed"))
	ctx, done := readContext(r)
	defer done()
	data, err := storeOf(r.Context()).services.Repo.Dashboard(ctx, repository.DashboardOptions{ClosedLimit: depth})
	if s.writeReadError(w, r, err, "the board was not read", "The board could not be read") {
		return
	}

	var query core.Query
	query.Set(r.URL.Query().Get("q"))
	board := core.NewBoard(core.DashboardInputs(data, depth))
	board.MarkAgents(live.statuses, data.InProgressSessions)
	view := newBoardView(board, query, depth, time.Now())
	s.writePage(w, r, http.StatusOK, boardTemplate, "Board", "/board", view)
}

// closedDepth is how many closed issues the page asks for.
func closedDepth(asked string) int {
	depth, err := strconv.Atoi(asked)
	if err != nil {
		return core.ClosedPageSize
	}
	return max(core.ClosedPageSize, depth)
}

func boardURL(query core.Query, depth int) string {
	values := url.Values{"closed": {strconv.Itoa(depth)}}
	if !query.Empty() {
		values.Set("q", query.Text())
	}
	return "/board?" + values.Encode()
}

// writeNoStore leads to the store list, which has the reason, when no store is
// open, and reports whether it did. A post then changes nothing.
func (s *Server) writeNoStore(w http.ResponseWriter, r *http.Request) bool {
	switch {
	case storeOf(r.Context()).isOpen():
		return false
	case r.Method == http.MethodPost:
		s.refuse(w, r, "No store is open")
	default:
		http.Redirect(w, r, "/stores", http.StatusSeeOther)
	}
	return true
}

// writeReadError answers for a read of the store that failed with err or was
// cut short, and reports whether it was so. record is the message in the log,
// and failure the title of the page.
func (s *Server) writeReadError(w http.ResponseWriter, r *http.Request, err error, record, failure string) bool {
	if r.Context().Err() != nil || s.ctx.Err() != nil {
		// A stop ends s.ctx before the requests under it, so this order misses
		// no stop.
		if s.ctx.Err() != nil {
			// The browser still waits. An empty 200 would replace its board.
			http.Error(w, "taskmgr-ui is stopping.", http.StatusServiceUnavailable)
		}
		// Else the browser left: nobody reads the answer.
		return true
	}
	if err == nil {
		return false
	}
	// The switch to another store ends a read of the old one.
	if !s.finish(w, r, func() {}) {
		return true
	}
	s.log.Warn(record, "error", err.Error())
	title, text := core.Startup{}.Problem(err)
	if title == "" {
		title, text = failure, displaytext.Lines(err.Error())
	}
	s.writeProblem(w, r, http.StatusInternalServerError, title, text)
	return true
}

// writeProblem answers a part of a page with no text and a notice, and htmx
// keeps the old rows. For a failed page of Back or Forward it keeps them too,
// and app.js shows the text.
func (s *Server) writeProblem(w http.ResponseWriter, r *http.Request, status int, title, text string) {
	if isHtmxRequest(r) {
		if status == http.StatusOK {
			status = http.StatusInternalServerError
		}
		if s.finish(w, r, func() { s.addNotice(notice{Text: title + ". " + text}) }) {
			w.WriteHeader(status)
		}
		return
	}
	if isHistoryRestore(r) && status >= http.StatusInternalServerError {
		http.Error(w, title+". "+text, status)
		return
	}
	s.writePage(w, r, status, problemTemplate, title, r.URL.Path, problemView{Title: title, Text: text})
}

func newBoardView(board core.Board, query core.Query, depth int, now time.Time) boardView {
	view := boardView{Query: query.Text()}
	if depth > core.ClosedPageSize {
		view.Depth = depth
	}
	for _, column := range board.Columns {
		shown := query.Filter(column.Issues)
		count := strconv.Itoa(column.Total)
		if !query.Empty() {
			count = strconv.Itoa(len(shown)) + " of " + count
		}
		anchor := "column-" + strings.ReplaceAll(strings.ToLower(column.Title), " ", "-")
		cards := make([]cardView, 0, len(shown))
		for _, issue := range shown {
			card := newCardView(issue, column.Status, query)
			if status, marked := column.Agents[issue.ID]; marked {
				mark := markOf(status)
				card.Agent = &mark
			}
			cards = append(cards, card)
		}
		if column.AgeMarkers {
			for i, marker := range core.AgeMarkers(shown, now) {
				card := &cards[marker.Before]
				card.Dividers = append(card.Dividers, dividerView{
					ID:   anchor + "-age-" + strconv.Itoa(i),
					Text: marker.Threshold.Label + " · " + strconv.Itoa(marker.Count),
				})
			}
		}
		hint := "Drop here"
		if column.Title == core.ColumnDone {
			hint = "Drop here, asks for a reason"
		}
		view.Columns = append(view.Columns, columnView{
			Anchor:   anchor,
			Title:    column.Title,
			DropHint: hint,
			Count:    count,
			Cards:    cards,
			Unloaded: column.Total - len(column.Issues),
			More:     boardURL(query, depth+core.ClosedPageSize),
			AtEnd:    query.Empty(),
		})
	}
	return view
}

// newCardView is the card of issue in a column that says impliedStatus by
// itself.
func newCardView(issue domain.IssueSummary, impliedStatus string, query core.Query) cardView {
	id := displaytext.OneLine(issue.ID)
	return cardView{
		ID:         id,
		URL:        issueURL(issue.ID),
		IDRuns:     core.MatchRuns(id, query.Words()),
		Title:      core.MatchRuns(issueTitle(issue.Title), query.Words()),
		Type:       displaytext.OneLine(issue.Type),
		Priority:   issue.Priority,
		ShowStatus: issue.Status != impliedStatus,
		Status:     statusWords(issue.Status),
	}
}

func issueTitle(title string) string {
	if title = strings.TrimSpace(displaytext.OneLine(title)); title == "" {
		return "(untitled)"
	}
	return title
}

func statusWords(status string) string {
	return strings.ReplaceAll(displaytext.OneLine(status), "_", " ")
}

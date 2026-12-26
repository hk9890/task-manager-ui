package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

// closedDepth is how many closed issues the Done column holds.
const closedDepth = 50

type boardView struct {
	Query   string
	Columns []columnView
}

type columnView struct {
	// Anchor is the id of the column in the page.
	Anchor string
	Title  string
	// Count is the issues of the column, or "3 of 41" under a filter.
	Count string
	Cards []cardView
	// Unloaded is how many issues of the column were not read.
	Unloaded int
}

type cardView struct {
	ID         string
	IDRuns     []core.MatchRun
	Title      []core.MatchRun
	Type       string
	Priority   int
	ShowStatus bool
	Status     string
}

// problemView is why there is nothing to show.
type problemView struct {
	Title string
	Text  string
}

func (s *Server) serveBoard(w http.ResponseWriter, r *http.Request) {
	services := storeOf(r.Context()).services
	if title, text := s.opts.Startup.Problem(nil); title != "" {
		s.writeProblem(w, r, http.StatusOK, title, text)
		return
	}
	if reason := s.opts.Startup.UnresolvedStore; reason != "" {
		s.writeProblem(w, r, http.StatusOK, "No store is open", displaytext.Lines(reason)+".\n\nStart taskmgr-ui in a directory that has a store, or use --cwd or --store-name to name one.")
		return
	}

	data, err := services.Repo.Dashboard(r.Context(), repository.DashboardOptions{ClosedLimit: closedDepth})
	if r.Context().Err() != nil {
		// A stop ends s.ctx before the requests under it, so this order misses
		// no stop.
		if s.ctx.Err() != nil {
			// The browser still waits. An empty 200 would replace its board.
			http.Error(w, "taskmgr-ui is stopping.", http.StatusServiceUnavailable)
		}
		// Else the browser left: nobody reads the answer.
		return
	}
	if err != nil {
		s.log.Warn("the board was not read", "error", err.Error())
		title, text := s.opts.Startup.Problem(err)
		if title == "" {
			title, text = "The board could not be read", displaytext.Lines(err.Error())
		}
		s.writeProblem(w, r, http.StatusInternalServerError, title, text)
		return
	}

	var query core.Query
	query.Set(r.URL.Query().Get("q"))
	view := newBoardView(core.NewBoard(core.DashboardInputs(data, closedDepth)), query)
	s.writePage(w, r, http.StatusOK, boardTemplate, "Board", "/board", view)
}

// writeProblem answers with the reason alone when htmx keeps the old rows of
// the page and app.js shows the reason: for a region, and for a failed page of
// Back or Forward.
func (s *Server) writeProblem(w http.ResponseWriter, r *http.Request, status int, title, text string) {
	if isRegionRequest(r) || (isHistoryRestore(r) && status >= http.StatusInternalServerError) {
		http.Error(w, title+". "+text, http.StatusInternalServerError)
		return
	}
	s.writePage(w, r, status, problemTemplate, title, "/board", problemView{Title: title, Text: text})
}

func newBoardView(board core.Board, query core.Query) boardView {
	view := boardView{Query: query.Text()}
	for _, column := range board.Columns {
		shown := query.Filter(column.Issues)
		count := strconv.Itoa(column.Total)
		if !query.Empty() {
			count = strconv.Itoa(len(shown)) + " of " + count
		}
		cards := make([]cardView, 0, len(shown))
		for _, issue := range shown {
			cards = append(cards, newCardView(issue, column.Status, query))
		}
		view.Columns = append(view.Columns, columnView{
			Anchor:   "column-" + strings.ReplaceAll(strings.ToLower(column.Title), " ", "-"),
			Title:    column.Title,
			Count:    count,
			Cards:    cards,
			Unloaded: column.Total - len(column.Issues),
		})
	}
	return view
}

// newCardView is the card of issue in a column that says impliedStatus by
// itself.
func newCardView(issue domain.IssueSummary, impliedStatus string, query core.Query) cardView {
	title := strings.TrimSpace(displaytext.OneLine(issue.Title))
	if title == "" {
		title = "(untitled)"
	}
	id := displaytext.OneLine(issue.ID)
	return cardView{
		ID:         id,
		IDRuns:     core.MatchRuns(id, query.Words()),
		Title:      core.MatchRuns(title, query.Words()),
		Type:       displaytext.OneLine(issue.Type),
		Priority:   issue.Priority,
		ShowStatus: issue.Status != impliedStatus,
		Status:     strings.ReplaceAll(displaytext.OneLine(issue.Status), "_", " "),
	}
}

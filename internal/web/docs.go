package web

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
	"github.com/hk9890/task-manager-ui/internal/repository"
)

type docsView struct {
	Query string
	// Count is the docs of the store, or "3 of 41" under a filter.
	Count string
	Cards []docCard
	// Selected is the ID of the address, "" for none.
	Selected string
	// Preview is the selected doc, nil when the store has no such doc.
	Preview *previewView
}

type docCard struct {
	cardView
	// PreviewURL shows the doc beside the list as it is filtered now, and
	// SelectURL under the text that the filter field holds at the click.
	PreviewURL string
	SelectURL  string
	Selected   bool
}

type previewView struct {
	issueView
	URL string
}

func (s *Server) serveDocs(w http.ResponseWriter, r *http.Request) {
	if s.writeNoStore(w, r) {
		return
	}
	repo := storeOf(r.Context()).services.Repo
	ctx, done := readContext(r)
	defer done()
	docs, err := core.ListDocs(ctx, repo)
	if s.writeReadError(w, r, err, "the docs were not read", "The docs could not be read") {
		return
	}
	var query core.Query
	query.Set(r.URL.Query().Get("q"))
	selected := r.URL.Query().Get("doc")
	view := newDocsView(docs, query, selected)

	if slices.ContainsFunc(docs, func(doc domain.IssueSummary) bool { return doc.ID == selected }) {
		detail, err := repo.Issue(ctx, selected)
		// A doc deleted since the list was read is one the store does not have.
		if !errors.Is(err, repository.ErrIssueNotFound) {
			if s.writeReadError(w, r, err, "a doc was not read", "The doc could not be read") {
				return
			}
			view.Preview = &previewView{issueView: newIssueView(detail), URL: issueURL(selected)}
		}
	}
	s.writePage(w, r, http.StatusOK, docsTemplate, "Docs", "/docs", view)
}

func newDocsView(docs []domain.IssueSummary, query core.Query, selected string) docsView {
	shown := query.Filter(docs)
	view := docsView{Query: query.Text(), Selected: displaytext.OneLine(selected), Count: strconv.Itoa(len(docs))}
	if !query.Empty() {
		view.Count = strconv.Itoa(len(shown)) + " of " + view.Count
	}
	for _, doc := range shown {
		view.Cards = append(view.Cards, docCard{
			cardView:   newCardView(doc, "open", query),
			PreviewURL: "/docs?" + url.Values{"q": {query.Text()}, "doc": {doc.ID}}.Encode(),
			SelectURL:  "/docs?" + url.Values{"doc": {doc.ID}}.Encode(),
			Selected:   doc.ID == selected,
		})
	}
	return view
}

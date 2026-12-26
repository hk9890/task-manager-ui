package web

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/domain"
)

type searchView struct {
	Query         string
	IncludeClosed bool
	// Linked says that the filter of a query link applies under the text:
	// Expression, and the parameters in Kept, which each search sends again.
	Linked     bool
	Expression string
	Kept       []parameter
	// UnlinkedURL is this search without the filter of the link.
	UnlinkedURL string

	// Count is the issues that match, or "100 of 240" when not all are shown.
	Count string
	Cards []cardView
	// Empty is what stands in place of no result.
	Empty string
}

type parameter struct{ Name, Value string }

// linkParameters is the filter of a query link as parameters of the address of
// a search, without its scope. linkOf reads them.
func linkParameters(link domain.SearchIssuesQuery) []parameter {
	var kept []parameter
	if link.Expr != "" {
		kept = append(kept, parameter{"expr", link.Expr})
	}
	if link.Sort != "" {
		kept = append(kept, parameter{"sort", link.Sort})
	}
	if link.Reverse {
		kept = append(kept, parameter{"reverse", "1"})
	}
	if link.Limit > 0 {
		kept = append(kept, parameter{"limit", strconv.Itoa(link.Limit)})
	}
	return kept
}

func linkOf(address url.Values) domain.SearchIssuesQuery {
	// A limit that is no number is no limit.
	limit, _ := strconv.Atoi(address.Get("limit"))
	return domain.SearchIssuesQuery{
		Expr:    address.Get("expr"),
		Sort:    address.Get("sort"),
		Reverse: address.Get("reverse") == "1",
		Limit:   limit,
	}
}

func searchURL(text string, includeClosed bool, kept []parameter) string {
	address := url.Values{"q": {text}}
	if includeClosed {
		address.Set("all", "1")
	}
	for _, p := range kept {
		address.Set(p.Name, p.Value)
	}
	return "/search?" + address.Encode()
}

func (s *Server) serveSearch(w http.ResponseWriter, r *http.Request) {
	if s.writeNoStore(w, r) {
		return
	}
	address := r.URL.Query()
	var query core.Query
	query.Set(address.Get("q"))
	includeClosed := address.Get("all") == "1"
	link := linkOf(address)
	ctx, done := readContext(r)
	defer done()
	issues, total, err := core.SearchStore(ctx, storeOf(r.Context()).services.Repo, query.Text(), includeClosed, &link)
	if s.writeReadError(w, r, err, "the store was not searched", "The search failed") {
		return
	}

	// The field in the head searches from every page. Back from the results
	// leads to that page, and not to each text on the way. A history restore
	// gets neither header: it would add an entry on each Back. A refresh of the
	// region gets none too: its page can be left before the answer.
	if isHtmxRequest(r) && !isRegionRequest(r) {
		if from, err := url.Parse(r.Header.Get("HX-Current-URL")); err == nil && from.Path == "/search" {
			w.Header().Set("HX-Replace-Url", "true")
		} else {
			w.Header().Set("HX-Push-Url", "true")
		}
	}
	s.writePage(w, r, http.StatusOK, searchTemplate, "Search", "/search", newSearchView(issues, total, query, includeClosed, link))
}

func newSearchView(issues []domain.IssueSummary, total int, query core.Query, includeClosed bool, link domain.SearchIssuesQuery) searchView {
	kept := linkParameters(link)
	view := searchView{
		Query:         query.Text(),
		IncludeClosed: includeClosed,
		Linked:        len(kept) > 0,
		Expression:    displaytext.OneLine(link.Expr),
		Kept:          kept,
		UnlinkedURL:   searchURL(query.Text(), includeClosed, nil),
		Count:         strconv.Itoa(total),
		Empty:         "No issue matches",
	}
	if total > len(issues) {
		view.Count = strconv.Itoa(len(issues)) + " of " + view.Count
	}
	// The store reads the closed issues too when an expression names closed
	// work, so the text then claims no scope.
	if !includeClosed && link.Expr == "" {
		view.Empty = "No open issue matches"
	}
	for _, issue := range issues {
		view.Cards = append(view.Cards, newCardView(issue, "", query))
	}
	return view
}

package web

import (
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/hk9890/task-manager-ui/internal/core"
)

var helpTemplate = pageTemplate("help.html")

type helpView struct {
	Pages  []helpPage
	Frame  []helpPart
	Exempt []core.Exemption
}

// helpPage is one page. Address is the pattern of its route.
type helpPage struct{ Name, Address, Text string }

// Linked reports whether Address leads to the page as it is, with no issue to
// fill in.
func (p helpPage) Linked() bool { return !strings.Contains(p.Address, "{") }

// helpPart is one part that stands beside every page.
type helpPart struct{ Name, Text string }

var helpPages = []helpPage{
	{"Board", "/board", "The issues in the columns Not Ready, Ready, In Progress and Done. The filter narrows the cards by title or ID. Drag a card to another column, or use Move to in its menu; Done asks for the close reason first. Copy ID in the menu copies the ID of the issue. The end of Done loads older issues."},
	{"Docs", "/docs", "The issues of type doc, open and closed, with a filter. A click on one shows it beside the list. Copy ID in its menu copies its ID."},
	{"Agents", "/agents", "The coding agents of the project, linked to an issue or not. Select one to see its last message, bring it to the front, talk to it or close it. A gone agent can be resumed or unlinked."},
	{"Search", "/search", "Searches the titles, IDs and descriptions of the whole store while you type in the field at the top. A switch includes the closed issues. Copy ID in the menu of a result copies its ID."},
	{"Issue", "/issues/{id}", "One issue: its description, notes, comments, fields, relations and agents. Add, edit and delete comments here, and start a launcher on the issue."},
	{"New issue", "/issues/new", "The form that creates an issue."},
	{"Edit issue", "/issues/{id}/edit", "The form for all fields of an issue, its description included. The field Status closes and reopens it. Nothing is written before Save."},
	{"Stores", "/stores", "The central stores of this machine. A local .tasks store is not listed: open it by starting taskmgr-ui in its project. Open changes the store of every open page. When taskmgr-ui starts in a directory with no store, a form here creates one. The store name at the top leads here."},
	{"Settings", "/settings", "The theme, and the glyph set of the terminal interface. A choice is written to the config file at once."},
	{"Help", "/help", "This page."},
}

var helpFrame = []helpPart{
	{"Agent", "Opens a conversation with a coding agent about what the page shows. After an unread answer it opens that conversation. The agent answers only, unless you choose May change issues. Enter sends, and Shift+Enter starts a new line."},
	{"Reload", "Reads the page and the agents again. An open page also follows the store by itself, unless taskmgr-ui was started with --no-auto-refresh."},
	{"Selected text", "Select a text of an issue, a doc or an answer to ask the agent about it, search the store for it, or quote it in a comment."},
	{"Forms", "Ctrl+Enter sends a form. A page or a dialog with changed text asks before it closes."},
}

// serveHelp needs no open store.
func (s *Server) serveHelp(w http.ResponseWriter, r *http.Request) {
	view := helpView{Pages: helpPages, Frame: helpFrame}
	for _, id := range slices.Sorted(maps.Keys(core.WebExempt)) {
		view.Exempt = append(view.Exempt, core.WebExempt[id])
	}
	s.writePage(w, r, http.StatusOK, helpTemplate, "Help", "/help", view)
}

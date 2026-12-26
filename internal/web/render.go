package web

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"slices"

	"github.com/hk9890/task-manager-ui/internal/core"
	"github.com/hk9890/task-manager-ui/internal/displaytext"
	"github.com/hk9890/task-manager-ui/internal/theme"
	"github.com/hk9890/task-manager-ui/internal/version"
)

//go:embed templates
var templateFiles embed.FS

// Each page is the layout with the templates "page" and, where the page has a
// live part, "region" of its own file.
var (
	boardTemplate   = pageTemplate("board.html", "rows.html", "board_move.html")
	docsTemplate    = pageTemplate("docs.html", "rows.html")
	searchTemplate  = pageTemplate("search.html", "rows.html")
	agentsTemplate  = pageTemplate("agents.html", "rows.html")
	issueTemplate   = pageTemplate("issue.html", "comment.html")
	problemTemplate = pageTemplate("problem.html")
	chatTemplate    = template.Must(template.ParseFS(templateFiles, "templates/chat.html"))
	noticesTemplate = template.Must(template.ParseFS(templateFiles, "templates/notices.html"))
	refusedTemplate = template.Must(template.ParseFS(templateFiles, "templates/refused.html"))

	issueFormTemplate = pageTemplate("issue_form.html")
	commentTemplate   = template.Must(template.ParseFS(templateFiles, "templates/comment.html"))
)

func pageTemplate(files ...string) *template.Template {
	paths := []string{"templates/layout.html", "templates/notices.html"}
	for _, file := range files {
		paths = append(paths, "templates/"+file)
	}
	return template.Must(template.New("").Funcs(template.FuncMap{"queryLimit": func() int { return core.QueryLimit }}).ParseFS(templateFiles, paths...))
}

// page is what the layout shows around the content of one page.
type page struct {
	Title       string
	Theme       string
	StoreName   string
	StoreNumber string
	// Since is the value of the feed from before the page was read.
	Since   string
	Notices []notice
	Version string
	// Tab is the path of the tab the page belongs to.
	Tab string
	// SearchText is the text of the search field in the head.
	SearchText string
	Content    any
}

// writePage answers with the whole page, or with its region alone when htmx
// asks for it. content of a store that is not open now is not shown.
func (s *Server) writePage(w http.ResponseWriter, r *http.Request, status int, tmpl *template.Template, title, tab string, content any) {
	var notices []notice
	if !s.finish(w, r, func() { notices = slices.Clone(s.notices) }) {
		return
	}
	store := storeOf(r.Context())
	name := "layout"
	searched, _ := content.(searchView)
	data := any(page{
		Title:       title,
		Theme:       store.services.Config.UI.Theme,
		StoreName:   displaytext.OneLine(store.services.StoreName),
		StoreNumber: store.number,
		Since:       stateOf(r.Context()).since,
		Notices:     notices,
		Version:     displaytext.OneLine(version.Version),
		Tab:         tab,
		SearchText:  searched.Query,
		Content:     content,
	})
	if isRegionRequest(r) {
		name, data = "region", content
	}
	s.write(w, status, tmpl, name, data, true)
}

func isHtmxRequest(r *http.Request) bool { return r.Header.Get("HX-Request") == "true" }

// isRegionRequest reports a request of htmx for the region. For an element
// with hx-select, htmx asks for the whole page and takes its part itself.
func isRegionRequest(r *http.Request) bool {
	return isHtmxRequest(r) && r.Header.Get("HX-Request-Type") != "full"
}

// isHistoryRestore reports a request of htmx for Back or Forward. It asks for
// the whole page and has no HX-Request.
func isHistoryRestore(r *http.Request) bool {
	return r.Header.Get("HX-History-Restore-Request") == "true"
}

// historyHeader is the header that gives an answer the address path. Text typed
// on that page replaces its entry in the history, and any other page gets a new
// entry, so that Back leads to it.
func historyHeader(r *http.Request, path string) string {
	if from, err := url.Parse(r.Header.Get("HX-Current-URL")); err == nil && from.Path == path {
		return "HX-Replace-Url"
	}
	return "HX-Push-Url"
}

// write draws tmpl to a buffer first, so that an error in it is a 500 and not
// half a page.
func (s *Server) write(w http.ResponseWriter, status int, tmpl *template.Template, name string, data any, loggedIn bool) {
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, name, data); err != nil {
		s.log.Error("a web page was not drawn", "template", name, "error", err.Error())
		http.Error(w, "The page could not be drawn. The log of taskmgr-ui has the cause.", http.StatusInternalServerError)
		return
	}
	if loggedIn {
		s.setCookie(w)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(out.Bytes())
}

// writeRefusal is the answer of the gate. It names neither the host nor the
// token, because who reads it did not show that it may know them.
func (s *Server) writeRefusal(w http.ResponseWriter, status int) {
	text := "Open the address that taskmgr-ui printed."
	switch status {
	case http.StatusUnauthorized:
		text = "This browser is not logged in. The current address of taskmgr-ui is the last one it printed in its terminal."
		if s.opts.BesideTUI {
			text = "This browser is not logged in. The current address of taskmgr-ui is on the configuration screen of its terminal interface."
		}
	case http.StatusConflict:
		text = "This page shows a store that is not open now, or taskmgr-ui was started again. Load the page again."
	}
	s.write(w, status, refusedTemplate, "refused.html", text, false)
}

// themeCSS is the colours of every theme, a block each. app.css uses these
// names and holds no colour of its own.
var themeCSS = makeThemeCSS()

func makeThemeCSS() []byte {
	var out bytes.Buffer
	for _, name := range theme.Names() {
		p := theme.Colours(name)
		scheme := "light"
		if p.Dark {
			scheme = "dark"
		}
		fmt.Fprintf(&out, "html[data-theme=%q] {\n  color-scheme: %s;\n", name, scheme)
		for _, colour := range []struct{ name, hex string }{
			{"base", p.Base}, {"mantle", p.Mantle},
			{"surface0", p.Surface0}, {"surface1", p.Surface1}, {"surface2", p.Surface2}, {"overlay1", p.Overlay1},
			{"text", p.Text}, {"subtext1", p.Subtext1},
			{"blue", p.Blue}, {"green", p.Green}, {"mauve", p.Mauve}, {"peach", p.Peach}, {"red", p.Red}, {"teal", p.Teal}, {"yellow", p.Yellow},
		} {
			fmt.Fprintf(&out, "  --%s: %s;\n", colour.name, colour.hex)
		}
		out.WriteString("}\n")
	}
	return out.Bytes()
}

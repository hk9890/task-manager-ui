package web

import (
	"embed"
	"net/http"
	"path"
)

// route is one path of the interface. actions is the IDs of core.Actions that
// it brings to the web.
type route struct {
	method  string
	pattern string
	actions []string
	handler http.HandlerFunc
}

func (s *Server) routeTable() []route {
	return []route{
		{method: http.MethodGet, pattern: "/{$}", handler: s.serveRoot},
		{method: http.MethodGet, pattern: "/board", actions: []string{"nav.tab-board", "board.filter", "board.load-more-done"}, handler: s.serveBoard},
		{method: http.MethodGet, pattern: "/docs", actions: []string{"nav.tab-docs", "docs.filter", "docs.preview", "docs.open-issue"}, handler: s.serveDocs},
		{method: http.MethodGet, pattern: "/search", actions: []string{"nav.open-search", "search.query", "search.scope", "search.open-issue", "search.start-link"}, handler: s.serveSearch},
		{method: http.MethodGet, pattern: "/events", handler: s.serveEvents},
		{method: http.MethodPost, pattern: "/reload", actions: []string{"view.reload", "agent.reload"}, handler: s.serveReload},
		{method: http.MethodGet, pattern: "/notices", handler: s.serveNotices},
		{method: http.MethodPost, pattern: "/notices/{n}/dismiss", handler: s.serveDismiss},
		{method: http.MethodGet, pattern: "/issues/{id}", actions: []string{"issue.view", "board.open-issue", "issue.open-related", "nav.back", "issue.start-link"}, handler: s.serveIssue},
		{method: http.MethodGet, pattern: "/stores", actions: []string{"nav.open-stores", "store.reload-list"}, handler: s.serveStores},
		{method: http.MethodPost, pattern: "/stores/open", actions: []string{"store.open"}, handler: s.serveOpenStore},
		{method: http.MethodPost, pattern: "/stores", actions: []string{"store.create-local", "store.create-central"}, handler: s.serveCreateStore},
		{method: http.MethodGet, pattern: "/settings", actions: []string{"nav.open-settings"}, handler: s.serveSettings},
		{method: http.MethodPost, pattern: "/settings", actions: []string{"settings.theme", "settings.glyphs"}, handler: s.serveSaveSetting},
		{method: http.MethodGet, pattern: "/help", actions: []string{"nav.open-help"}, handler: s.serveHelp},
		{method: http.MethodGet, pattern: "/issues/new", actions: []string{"issue.create"}, handler: s.serveNewIssue},
		{method: http.MethodPost, pattern: "/issues", actions: []string{"editor.save"}, handler: s.serveCreateIssue},
		{method: http.MethodGet, pattern: "/issues/{id}/edit", actions: []string{"issue.edit", "issue.close", "issue.reopen", "editor.cancel"}, handler: s.serveEditIssue},
		{method: http.MethodPost, pattern: "/issues/{id}", actions: []string{"editor.save"}, handler: s.serveSaveIssue},
		{method: http.MethodPost, pattern: "/issues/{id}/comments", actions: []string{"comment.add"}, handler: s.serveAddComment},
		{method: http.MethodGet, pattern: "/issues/{id}/comments/{comment}", handler: s.serveCommentDialog("comment-edit", "")},
		{method: http.MethodPost, pattern: "/issues/{id}/comments/{comment}", actions: []string{"comment.edit"}, handler: s.serveEditComment},
		{method: http.MethodGet, pattern: "/issues/{id}/comments/{comment}/delete", handler: s.serveCommentDialog("comment-delete", "/delete")},
		{method: http.MethodPost, pattern: "/issues/{id}/comments/{comment}/delete", actions: []string{"comment.delete"}, handler: s.serveDeleteComment},
		{method: http.MethodPost, pattern: "/issues/{id}/move", actions: []string{"board.move-card"}, handler: s.serveMove},
		{method: http.MethodPost, pattern: "/issues/{id}/launch/{action}", actions: []string{"launch.nvim", "launch.opencode", "launch.shell-command"}, handler: s.serveLaunch},
		{method: http.MethodGet, pattern: "/agents", actions: []string{"nav.tab-agents", "agents.filter", "agents.select", "issue.show-agent", "agent.open-issue"}, handler: s.serveAgents},
		{method: http.MethodPost, pattern: "/agents/focus", actions: []string{"agent.focus"}, handler: s.serveAgentFocus},
		{method: http.MethodPost, pattern: "/agents/resume", actions: []string{"agent.resume"}, handler: s.serveAgentResume},
		{method: http.MethodPost, pattern: "/agents/close", actions: []string{"agent.close"}, handler: s.serveAgentClose},
		{method: http.MethodPost, pattern: "/agents/unlink", actions: []string{"agent.unlink"}, handler: s.serveAgentUnlink},
		{method: http.MethodPost, pattern: "/chats", actions: []string{"conversation.open", "conversation.open-unread", "conversation.open-session", "selection.ask-agent"}, handler: s.serveOpenChat},
		{method: http.MethodGet, pattern: "/chats/{n}", actions: []string{"conversation.sessions"}, handler: s.serveChat},
		{method: http.MethodPost, pattern: "/chats/{n}/send", actions: []string{"conversation.send", "conversation.intent", "conversation.may-change"}, handler: s.serveChatControl(s.sendControl())},
		{method: http.MethodPost, pattern: "/chats/{n}/new", actions: []string{"conversation.new"}, handler: s.serveNewChat},
		{method: http.MethodPost, pattern: "/chats/{n}/terminal", actions: []string{"conversation.terminal"}, handler: s.serveChatControl(s.terminalControl())},
		{method: http.MethodPost, pattern: "/chats/{n}/close", actions: []string{"conversation.close-agent"}, handler: s.serveChatControl(s.closeControl())},
		{method: http.MethodPost, pattern: "/issues/{id}/comments/quote", actions: []string{"selection.quote"}, handler: s.serveQuote},
		{method: http.MethodGet, pattern: "/static/theme.css", handler: s.serveThemeCSS},
		{method: http.MethodGet, pattern: "/static/{file}", handler: s.serveStatic},
	}
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	for _, r := range s.routeTable() {
		mux.HandleFunc(r.method+" "+r.pattern, r.handler)
	}
	return mux
}

func (s *Server) serveRoot(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/board", http.StatusSeeOther)
}

//go:embed static
var staticFiles embed.FS

// staticTypes is the content type of each kind of file that is served. The
// table of the machine is not asked: with nosniff, a wrong entry there would
// turn the script off.
var staticTypes = map[string]string{
	".css": "text/css; charset=utf-8",
	".js":  "text/javascript; charset=utf-8",
	".svg": "image/svg+xml",
}

func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	contentType, served := staticTypes[path.Ext(name)]
	data, err := staticFiles.ReadFile("static/" + name)
	if !served || err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	_, _ = w.Write(data)
}

func (s *Server) serveThemeCSS(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", staticTypes[".css"])
	_, _ = w.Write(themeCSS)
}

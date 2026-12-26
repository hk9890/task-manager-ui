package core

// Actions is the ID of every operator action of the app: what an operator can
// make it do, in any interface. A cursor move, scrolling, the focus of a pane
// and typing in a field are no actions.
//
// A new action is a new ID here. A test of each interface then fails until the
// interface has the action (internal/app/actions_test.go,
// internal/web/actions_test.go).
var Actions = []string{
	"nav.tab-board", "board.filter",
	"board.load-more-done", "view.reload",
	"issue.view", "board.open-issue", "issue.open-related", "nav.back", "issue.start-link",
	"nav.tab-docs", "docs.filter", "docs.preview", "docs.open-issue",
	"nav.open-search", "search.query", "search.scope", "search.open-issue", "search.start-link",
	"issue.create", "issue.edit", "issue.close", "issue.reopen", "editor.save", "editor.cancel",
	"comment.add", "comment.edit", "comment.delete",
	"launch.nvim", "launch.opencode", "launch.shell-command",
	"nav.open-stores", "store.open", "store.reload-list", "store.create-local",
	"store.create-central",
	"nav.open-settings", "settings.theme", "settings.glyphs",
	"board.move-card",
	"nav.tab-agents", "agents.filter", "agents.select", "agent.reload", "issue.show-agent",
	"agent.focus", "agent.resume", "agent.close", "agent.unlink", "agent.open-issue",
	"conversation.open", "conversation.open-unread", "conversation.send", "conversation.intent",
	"conversation.may-change", "conversation.drop-chip", "conversation.new",
	"conversation.sessions", "conversation.open-session", "conversation.terminal",
	"conversation.close-agent", "conversation.hide", "conversation.recall-prompt",
	"selection.ask-agent", "selection.search", "selection.quote", "selection.close-menu",
	"nav.open-help",
	"app.quit", "selection.copy",
}

// WebExempt is the actions the web interface does not have, each with the
// reason.
var WebExempt = map[string]string{
	"app.quit":       "closing the page leaves it, and the process stops in its terminal; a stop button in --ui=both would also end the terminal interface",
	"selection.copy": "the browser copies selected text itself",
}

// WebPending is the actions the web interface does not have yet. A change that
// brings one takes its ID off.
var WebPending = []string{
	"board.load-more-done", "view.reload",
	"issue.view", "board.open-issue", "issue.open-related", "nav.back", "issue.start-link",
	"nav.tab-docs", "docs.filter", "docs.preview", "docs.open-issue",
	"nav.open-search", "search.query", "search.scope", "search.open-issue", "search.start-link",
	"issue.create", "issue.edit", "issue.close", "issue.reopen", "editor.save", "editor.cancel",
	"comment.add", "comment.edit", "comment.delete",
	"launch.nvim", "launch.opencode", "launch.shell-command",
	"nav.open-stores", "store.open", "store.reload-list", "store.create-local",
	"store.create-central",
	"nav.open-settings", "settings.theme", "settings.glyphs",
	"board.move-card",
	"nav.tab-agents", "agents.filter", "agents.select", "agent.reload", "issue.show-agent",
	"agent.focus", "agent.resume", "agent.close", "agent.unlink", "agent.open-issue",
	"conversation.open", "conversation.open-unread", "conversation.send", "conversation.intent",
	"conversation.may-change", "conversation.drop-chip", "conversation.new",
	"conversation.sessions", "conversation.open-session", "conversation.terminal",
	"conversation.close-agent", "conversation.hide", "conversation.recall-prompt",
	"selection.ask-agent", "selection.search", "selection.quote", "selection.close-menu",
	"nav.open-help",
}

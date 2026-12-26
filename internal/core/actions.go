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
	"issue.create", "issue.edit", "issue.close", "issue.reopen", "issue.copy-id", "editor.save", "editor.cancel",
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

// Exemption is why an interface does not have an action, in words for the
// operator.
type Exemption struct {
	Action string
	Reason string
}

// WebExempt is the actions the web interface does not have. Its help page shows
// them.
var WebExempt = map[string]Exemption{
	"app.quit": {
		Action: "Quit",
		Reason: "Close the page to leave it, and stop taskmgr-ui in its terminal. With --ui=both, a stop button here would also end the terminal interface.",
	},
	"selection.copy": {
		Action: "Copy a selected text",
		Reason: "The browser copies selected text itself.",
	},
}

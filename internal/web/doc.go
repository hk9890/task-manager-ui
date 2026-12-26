// Package web is the web interface of taskmgr-ui: pages that a server in the
// process of the app makes from internal/core, for one operator on the same
// machine.
//
// The state of a page is in its URL, and each page is a fresh read of the
// store. One region of a page is live: the same URL gives the whole page, or
// the region alone when htmx asks for it. No text field is in a live region.
// An open page follows the store through one event stream, which names what
// changed and carries no data (live.go).
// One lock guards all shared state (Server.mu), and nothing that blocks runs
// under it. All pages share one open store; work that ends after the operator
// opened another one changes nothing (state.go). One gate checks every request before a handler runs (gate.go).
package web

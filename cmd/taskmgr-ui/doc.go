// Command taskmgr-ui is the terminal and web UI for browsing task-manager
// issues.
//
// This package owns what comes before an interface: flag parsing, config
// resolution, logging setup, repository backend selection, and which interface
// runs. Everything after the Bubble Tea program starts belongs to internal/app,
// and the web server to internal/web.
package main

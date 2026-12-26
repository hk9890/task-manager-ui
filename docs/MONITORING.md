# Monitoring

## Current diagnostics surface

The log is the whole diagnostics surface — there is no metrics, health-endpoint or
trace-export path to reach for. Runtime diagnostics are centralized through
`internal/logging` and used by `cmd/taskmgr-ui/main.go` at startup.

- `stdout` remains the success surface for non-interactive `--help`, `--version`,
  `--print-config`, and `--check-config`
- `stderr` remains the operator-facing surface for startup failures, config
  warnings, and other warnings/errors
- all startup paths, including non-interactive `--print-config` and
  `--check-config`, also write diagnostics to the persistent JSON Lines log when
  the sink is available

## Centralized logging contract

`internal/logging` is the single logging entrypoint for runtime diagnostics.

**The persistent JSON sink writes INFO and above.** `--debug` lowers it to DEBUG
(`newJSONFileHandler`). A DEBUG record does not exist in a default run's log file —
if you are looking for one, relaunch with `--debug`.

Implemented behavior:

- persistent JSON Lines log sink at `$XDG_STATE_HOME/taskmgr-ui/taskmgr-ui-<session_id>.log`
  - fallback path: `~/.local/state/taskmgr-ui/taskmgr-ui-<session_id>.log`
  - each taskmgr-ui process writes to its own file named after its `session_id`, so
    concurrent processes never share a file or its rotation state
  - this sink is user/machine scoped and the directory can contain log files
    from multiple sessions, projects, and multiple taskmgr-ui builds
- per-run `session_id` attached to structured records
- root provenance fields on every record:
  - `project_root`
  - `build_version`
- fixed lumberjack rotation defaults
  - max size: 10 MB
  - max backups: 5
  - max age: 30 days
  - compression enabled
- on startup, stale `taskmgr-ui-*.log` files older than the rotation max age (30 days)
  are pruned from the state directory; the current session's file is never
  deleted regardless of age; errors from individual prune operations are
  silently ignored so that cleanup never aborts startup
- the state directory also holds `sessions/`: the agent conversations of each store, one
  `<hash of the store directory>.json` file each, mode 0600 (`internal/agentsession`), and beside it
  an empty `.json.lock` file, which a save locks against every other save. The lock file stays after
  the save; do not delete it while the app runs. The log prune does not touch the directory; a
  conversation older than 30 days is dropped when the file is read
- the state directory also holds `web/login.json`, mode 0600: the host name and the login key of the
  web interface (`internal/web/login.go`). `--ui=web` and `--ui=both` make it once and never change
  it. Its key is a secret: never print the file into a log, an issue or a chat. A delete gives a new
  address and logs every browser out, both at the next start
- stderr mirroring for warnings/errors and debug-prefix compatibility
- stderr-only fallback with a single warning if the persistent sink is
  unavailable

Structured records include at least:

- `timestamp`
- `level`
- `message`
- `session_id`
- `project_root`
- `build_version`
- `component`, on records emitted through a component logger: `startup`
  (`cmd/taskmgr-ui/main.go`), and `agents`, `board`, `docs`, `search`,
  `storepicker` (`internal/app/model.go`), and `web` (`internal/web`).
  Shell-level records — the health check below among them — go through the root logger
  and carry no `component` key.

To attribute a session safely in a collected set of log files, use `session_id`
together with `project_root` and `build_version`. Startup records inherit those
root attributes automatically.

### Store-resolution record

Opening the `taskmgr` backend emits one `startup` record, `resolved
task-manager store`, carrying:

- `kind` — `local`, `central`, or `override_name`
- `store_path` — the resolved store directory
- `project_path` — the project the store tracks

This is the record that distinguishes a project running on its own `.tasks`
directory from one whose store was promoted with `taskmgr store move --central`,
and it is the first thing to read when the UI opens a board the `taskmgr` CLI
does not agree with. Note that `project_root` (the root attribute on every
record) is the working directory, while `project_path` is the store's project —
they differ for a central store, and for a run started in a subdirectory
([CONFIGURATION.md](CONFIGURATION.md) covers what a launcher template does with it).

When nothing resolves — no store for the working directory, or no registered store
under `--store-name` — the app starts on the store picker instead, and the `startup`
record is `no task-manager store resolved; starting on the store picker`, carrying
`reason`, `cwd` and `store_name`. Any other failure to resolve is reported by the
existing `interactive startup failed` record; it names the working directory, or the
store name when `--store-name` was given.

A start with a `taskmgr://` link resolves the store the link names. It writes the same
`resolved task-manager store` record when the store opens. A link that does not parse or does
not resolve writes the `startup` ERROR `cannot open the link`, with `link` and `error`, and the
app shows the same error on its startup-error screen, or on its page. It writes no
`interactive startup failed`. With `--ui=tui` and `--ui=both` it writes nothing to stderr: a link
handler's window closes with the process. With `--ui=web` the ERROR reaches stderr too.

The WARN `resolved store's project path is not accessible; launchers without an explicit work_dir
will fail`, with `project_path` and `error`, follows the record when that path is gone. Resolution
checks the store directory, never the project path recorded for it, so a
registry entry outliving a moved or deleted project opens normally and the board
reads fine. The app refuses the launchers that would run there, with a toast, and
the Detail footer reads `launchers off: project path missing`; the refusal writes
no record. Re-point the entry by running
`taskmgr store move --relink --to <store>` from the project's new location.

### Configuration records of a start

A start that stops at its configuration writes one of these ERROR records (`component=startup`, with
`error`) to the log and to stderr, and exits `1` before an interface runs:

- `failed to load config` (with `path` too, empty without `--config`) — the config file could not be read
  or parsed, or it holds a value that is refused. `error` names the file.
- `invalid launcher configuration` — a launcher definition is unsafe or malformed
  (`core.ValidateLauncherDefinitions`).
- `invalid ui configuration` — the theme or the glyph set is not a known one (`styles.Apply`).
- `failed to encode resolved config` — `--print-config` could not write the config as YAML.

`--check-config` and `--print-config` write the first three for the same configurations as a start does.

`config warning` (WARN, `component=startup`, with `warning`) stops no start. It reaches the log and
stderr once for each part of the config that has no effect, such as an unknown key or a launcher action
that no keybinding starts (`core.UnlaunchableActions`). `warning` names the part.

### What a healthy run logs after startup

These, all expected:

- `switched task-manager store` (INFO) — a store opened or created from the picker, or with
  `component=web` on the page `/stores` of the web interface, became active, with `store`, `store_path` and `project_path`. `store` is the name `StoreName`
  returns (`internal/storecatalog/taskmgr/catalog.go`): cleaned, not cut to the menu bar, and
  empty for a directory name that draws no cell, where the bar reads `stores`. The two paths are
  raw, as every path in a record is. From this record on, the startup
  resolution record no longer names the store in use; read the latest of the two. In `--ui=both` each interface has its own
  store, so read the records with and without `component=web` apart.
- the Done-column load-more trace (DEBUG, `internal/mode/board/model.go`) — only when the
  column actually pages, and only under `--debug`.
- `project is not a revier project; agent status not shown` (DEBUG, with `project_root` and
  `error`) — the agent poll (`core.Services.ApplyPoll`, `internal/core/followups.go`) found no revier project at the project
  root: `revier status` ran and named another project or none. Detail, the board and the Agents tab show no agent; the tab
  names the cause (`Services.AgentsAbsent`, `internal/core/agentactions.go`). Logged once until a
  poll succeeds, and only under `--debug`. The poll then asks again about once a minute while
  the terminal has the focus, at the focus-in after a longer blur, and at once after a store
  switch.

- `the web interface answers` (INFO, `component=web`, with `port`) — the server of `--ui=web` or
  `--ui=both` started.
- `a browser logged in with the address of the web interface` (INFO, `component=web`) — a token was
  used, and the address has the next one. One that no operator made means that another local user or
  program read the address: delete `web/login.json` and start again.

Anything else after startup means something went wrong.

### Runtime failure records

These are what a session that went wrong leaves behind, and the first thing to read
when a run misbehaved. With `--ui=tui` and `--ui=both` all reach the persistent log only, because
stderr is suppressed for the interactive session. `--ui=web` draws no screen, so there the warnings
and errors reach stderr too.

- `task-manager health check failed` — emitted for every failure code. Only
  `no_database_found` also draws the fatal-error screen; an unreadable or corrupt
  store shows nothing on screen and the board simply renders whatever the first
  `Dashboard` call returned.
- `dashboard refresh failed; keeping the last loaded columns` (WARN, with `error`) — the rows on the
  board are the previous load's.
- `cardinality threshold exceeded` (WARN) — an active group (Ready, Blocked or In Progress)
  holds more than 500 issues (`dashboard.cardinalityThreshold`). Nothing is truncated and
  nothing is wrong; it is a signal that the column is unusually large.
- `load-more for Done column failed` (WARN, with `error`) — a Done page did not arrive. The error is set
  on the Done column, so the operator sees it on screen too
  (`applyLoadMoreClosed`, `internal/mode/board/model.go`).
- `failed to list central task-manager stores` (WARN, with `error`, `storepicker`) — the store
  picker could not read the central registry (`core.ListStores`, `internal/core/stores.go`). The
  picker shows the cause inline and keeps whatever it listed before; on a first open it has nothing
  to keep and shows the error alone. It does not read the sync state then, so no
  `failed to read this machine's sync state` comes with it.
- `failed to read this machine's sync state` (WARN, with `error`, `storepicker`) — the picker's
  read of `tasks.PublishStatus` failed (`Model.applySync`, `internal/mode/storepicker/model.go`):
  a damaged publish state, or no machine ID. No toast and no sync line; the store list does not
  change. Each open or reload of the picker reads it again and logs again.
- `agent sessions not loaded` (WARN, with `error`) — the session file of the store could not be
  read or parsed when the agent window or the agent panel of the web interface opened
  (`internal/core/conversations.go`). It opens without the stored conversations. Each open reads the
  file again, and the record comes once until a read succeeds.
- `agent sessions not saved` (WARN, with `error`) — a conversation could not be written to the
  session file (`internal/core/conversations.go`, and `internal/core/agentflow.go` for the store
  the operator left). The window still shows it; it is gone after a restart. An `error` that starts
  with `lock` and names a `.json.lock` file means that another process held the lock for more than
  two seconds, such as a suspended one. One that starts with `the program ended` means that a save
  hung at the quit of the terminal interface, and its last turn can be lost
  (`internal/app/pending_saves.go`). The next save of the open store repeats the write; the
  write for a store the operator left is not repeated.
- `issue write failed` (WARN, with `error`, `cause`, and `issue` where one is known) — the
  store refused a write or could not take it (`core.LogWriteFailure`, `internal/core/issue_writes.go`):
  an issue editor save, a comment delete, or the agent link label written or removed. With
  `component=web`, a write from a page. The screen or the page shows the refusal, on the form, in a
  toast or in a notice. `cause` is the SDK's own text, which the
  screen leaves out; for a busy store (`domain.ErrorCodeTimeout`) it names the store directory and
  how long the write waited for the lock.
- `failed to open task-manager store`, `failed to switch task-manager store` — a store
  chosen in the picker did not become active. The app stays on the store it was on, and
  the toast carries the same cause.
- `failed to create task-manager store` — creating a store from the picker failed, most
  often on a registry name already taken. The form stays open with what was typed, and
  shows the same cause.
- `failed to change the ui configuration` (with `path` and `error`) — a theme or glyph set
  stepped on the configuration screen was not written to the config file
  (`Model.applyConfigChange`, `internal/app/config_screen.go`). Nothing changed on screen, and
  the toast carries the same cause.
- `store change watch not started; the refresh tick is the only trigger` (WARN, with `error`),
  `store change watch ended; the refresh tick is the only trigger` (WARN) — the watch
  `Model.watchStore` starts on the active store (`internal/app/storewatch.go`) is off: the
  operating system refused it, or the store directory was removed or renamed. No toast. The views
  refresh on the one-minute tick, on focus regain and on the reload key until another store is opened.
- `revier agent listing failed; agent status not shown` (WARN, with `project_root` and
  `error`) — `revier list` failed for a resolved project, or `revier status` did not run: no
  `revier` on the `PATH` (`revier is not installed`), a timeout, or a failed exit
  (`core.Services.ApplyPoll`, `internal/core/followups.go`). The agents leave Detail, the board and the Agents tab; the tab names
  the cause (`Services.AgentsAbsent`, `internal/core/agentactions.go`). No toast. Logged once per
  failure: the next record comes after a poll succeeds and another one fails. In `--ui=both` each
  interface polls for itself, so each writes its own; the one with `component=web` is of the pages.
- `reading the issues linked to agents failed` (WARN, with `error`, `component=agents`) — the Agents tab's search for
  the issues that carry a link label failed (`Model.Update`, `internal/mode/agents/model.go`). No
  toast. The tab keeps the issues of the last read that succeeded. When none did, it shows only
  the live agents and those linked by a comment, with no label-linked and no `gone` agent, until a
  reload or an auto refresh of the tab reads them.
- `reading the last message of an agent failed` (DEBUG, with `error`, `component=agents`, or
  `component=web` for the Agents page) — the
  `Host.Read` of the agent selected on the Agents tab failed (`Model.messageRead`,
  `internal/mode/agents/model.go`, and `Server.lastMessage`, `internal/web/agents.go`). No toast. The Agent pane shows `read failed:` with the same
  cause; the next poll, the tab's reload, or the Reload button of the page, reads it again.
  Visible only under `--debug`.
- `stale load-more page dropped; a reload superseded it` (DEBUG) — a Done-column page
  discarded because a reload landed first; expected, not a fault. Visible only under
  `--debug`.

- `web requests refused` (WARN, `component=web`, with `reason`, `count` and `path`) — the gate of the web
  interface refused requests (`Server.logRefused`, `internal/web/gate.go`). `reason` is the step:
  `host`, `origin`, `cross-origin`, `login` or `store number`. The requests of one reason in one minute
  make one record, written at the end of that minute or at the stop, so a refusal of just now is not
  in the log yet. `path` is the first path, cut at 200 characters, without its query.
- `the board was not read`, `an issue was not read`, `the choices of a form were not read`, `the docs were
  not read`, `a doc was not read`, `the store was not searched`, `the agents were not read`, `the context of
  an agent was not read` (WARN, `component=web`, with `error`) —
  the page shows the same cause, an open page as a notice over its old rows. `the agents were not read` comes
  from the Agents page and from Sessions in the agent panel. `the context of an agent was not read` comes from
  an open of that panel (`Server.openContext`, `internal/web/chat.go`): the panel stays as it was. An
  unknown ID makes no record: the issue page answers 404, or the same notice, and Docs shows its list and says that the store has no
  such doc.
- `store change watch not started; the refresh timer is the only trigger` (WARN, `component=web`, with
  `error`), `store change watch ended; the refresh timer is the only trigger` (WARN, `component=web`) —
  the watch of the web interface on its store is off (`Server.follow`, `internal/web/live.go`). An open
  page reads again once a minute and on Reload.
- `failed to list central task-manager stores` (WARN), `failed to read this machine's sync state`
  (WARN), `failed to open task-manager store`, `failed to switch task-manager store`,
  `failed to create task-manager store` and `failed to change the ui configuration` (ERROR), each with
  `component=web` — the records above, from the pages `/stores` and `/settings`. The page shows the cause
  as a notice or in its form, and the store and the theme stay.
- `the config file was not read` (WARN, `component=web`, with `error`) — the page `/settings` found a
  config file that does not load. The page shows the same cause.
- `the web server failed` (ERROR, `component=web`, with `address` and `error`) — a listener ended. In
  `--ui=both` the TUI stays; start the app again to get the web interface back.
- `panic in the web server` (ERROR, `component=web`, with `work`, `panic` and `stack`),
  `a web page was not drawn` (ERROR, `component=web`, with `template` and `error`) — a bug. The process
  goes on.
- a message that starts with `http:` (WARN, `component=web`) — from `net/http` itself, through
  `http.Server.ErrorLog` (`newServer`, `internal/web/web.go`). `http: panic serving <address>`, with
  the cause and the stack in the same message, is a panic in a page handler: a bug. The answer to
  that request is missing or cut short, and the process goes on.
- `the web server stopped with work in flight` (WARN, `component=web`) — a write or an agent start was
  not over 10 s after the stop. Its result is not recorded.

### Guard traces

Every surface suppresses work that arrives while its own is still in flight and records
why, at DEBUG, so a run that looks idle can be told from one that is guarding. None is a
fault, and none reaches the log without `--debug`:

| Record | Emitted by |
|---|---|
| `manual <surface> refresh suppressed; refresh already in flight` | board, docs, and detail (`internal/app/refresh.go`) |
| `manual search refresh suppressed; search already in flight` | the store search's reload key (`internal/mode/search/model.go`). The pause after an edit counts as in flight, so the record also appears before that search has started |
| `startReload re-entry suppressed` | the board and docs reload paths, one level in |
| `store listing re-entry suppressed; one is already in flight` | the store picker's reload key (`internal/mode/storepicker/model.go`). Opening the picker is never suppressed — it always lists again |
| `load-more suppressed; already in flight`, `load-more suppressed; all closed issues loaded` | `internal/mode/board/model.go` |
| `search result dropped; a later search superseded it` | `internal/mode/search/model.go` — only the latest result is applied. An edit starts a pause and then a search; an edit inside the pause replaces it and leaves no record |

Repeats of one of these under a key held down, or under an edit of the store search while a search is in flight, are the guard working. The Done-column
runbook in [RUNNING.md](RUNNING.md) reads them that way.

## `--debug` coverage

`--debug` does two things: it lowers the persistent sink to DEBUG, and it mirrors
machine-visible startup diagnostics to `stderr` with the compatibility prefix
`[taskmgr-ui-debug]`:

- startup resolution lines from `cmd/taskmgr-ui/main.go` for both interactive and
  non-interactive startup paths that load config
  - `resolved config path` (`path`)
  - `resolved cwd` (`cwd`)
  - `auto-refresh` (`enabled`)
  - `repo backend` (`repo`, `repo_file`, and the `--store-name` override
    `store_name`)
- the run `session_id`, printed once so operators can correlate stderr output with
  structured log records — for interactive startup and for startup-only commands such
  as `--check-config` and `--print-config`

With `--ui=tui` and `--ui=both` the mirror ends there. The store-resolution record described above
is not part of it: it is emitted after stderr suppression is raised for the interactive session, so
it reaches the persistent log only.

`--ui=web` never suppresses stderr, so `--debug` mirrors every record of the run, the
store-resolution record and the DEBUG records included.

The repository backend is in-process, so there is no per-command argv/exit-code/duration
execution trace, and the backend emits no diagnostic records of its own.

## Capture commands

For a non-interactive diagnostics capture:

```bash
taskmgr-ui --cwd /path/to/project --debug --check-config 2> /tmp/taskmgr-ui-debug-check.log
```

Launching the product itself is [RUNNING.md](RUNNING.md)'s subject — a stderr redirect
around a run with `--ui=tui` or `--ui=both` captures almost nothing, because stderr is suppressed
once the TUI starts. Around `--ui=web` it captures the warnings and errors, and every record with
`--debug`.

Use the persistent JSON Lines log when you need durable machine-readable
diagnostics. Each process writes to its own file named after its `session_id`
(printed on `stderr` under `--debug`):

```bash
tail -f ~/.local/state/taskmgr-ui/taskmgr-ui-*.log            # all sessions
tail -f ~/.local/state/taskmgr-ui/taskmgr-ui-<session_id>.log # one session
```

Substitute `"$XDG_STATE_HOME"/taskmgr-ui/` when that variable is set.

When inspecting multiple log files, do not assume adjacent records across files
came from the same repository or binary. Filter by `session_id`, `project_root`,
and `build_version`.

## Relevant code paths

- `cmd/taskmgr-ui/main.go` — CLI parsing, startup logger initialization, startup warnings/errors, non-interactive startup command handling, and repository construction (`buildRepository`: `tasks.Resolve` → `taskmgr.New`; `openLink`: `tasks.ParseLink` → `tasks.ResolveLink`)
- `internal/logging/logging.go` — central logger construction, persistent JSON Lines sink, session IDs, stderr mirroring, and fallback warning
- `internal/mode/board/model.go` — the dashboard-refresh, cardinality and load-more records
- `internal/mode/search/model.go`, `internal/mode/docs/model.go`, `internal/app/refresh.go` — the
  guard traces above

## Runtime UI evidence

For rendered TUI state rather than diagnostics, drive the built binary with the
`tui-dev:tui-drive` skill ([RUNNING.md](RUNNING.md)).

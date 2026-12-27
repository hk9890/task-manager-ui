# Overview

The map of this repository: where things live and how to find them fast. Module
`github.com/hk9890/task-manager-ui`, binary `taskmgr-ui`, entrypoint `cmd/taskmgr-ui/main.go`.

## Repository layout

```
cmd/taskmgr-ui/           entrypoint: flag parsing, config resolution, logging setup, repository
                          backend selection, and which interface runs (web.go for --ui=web and
                          both). Resolves the store the app starts on; every later store is opened
                          through storecatalog/ from the picker
internal/
  app/                    the root shell: mode lifecycle, routing, selection and detail
                          coordination, the screen margin, the shell half of the issue editor
                          (issue_editor.go) and of the agent window (agentwindow.go), and the
                          content of the help screen (help.go)
  mode/                   board, docs, agents, search, detail, storepicker, configscreen, issueedit
                          and agentwindow feature models, plus the shell message contracts and
                          Query, the keys that type the filter text (query.go).
                          Type.IsWork() is false for doc, so doc issues reach no board column —
                          docs/ is the tab that browses them. search/ is the store search: a
                          browse surface that is not a tab. rowlist/ is the list code those
                          two share. agents/ is the tab of the project's agents, linked to
                          an issue or not. agentwindow/ is the window over the screen for the
                          conversation with one agent
  core/                   what the app does, apart from any interface: the services an interface runs
                          on (services.go), what startup found (startup.go), and the rules to open
                          and create a store (stores.go), to open a form on an issue
                          (issue_form.go), to write an issue or a comment
                          (issue_writes.go), to start a launcher (launchers.go) and to write the
                          config (uiconfig.go). The live agents and the work on them in flight
                          (agentstate.go), what the app does to an agent (agentactions.go), and the
                          last message of each agent, with when it is read again (lastmessages.go).
                          What an agent gets of the context (agentcontext.go), the text of its
                          prompts and the status line of its answers (agentprompt.go), the agent
                          conversations of the store (conversations.go), one of them on screen with
                          its context and its controls (chat.go), the flow of one prompt, from the
                          send to the answer (agentflow.go), and the work that follows a change of the
                          agents (followups.go).
                          What the lists show: the filter text (query.go), the reads and their
                          order (lists.go) and the rows of the Agents tab (agentrows.go). Also
                          what Detail shows of an issue: the comment order, the relation groups,
                          the time it was open and the linked agents (detail.go)
                          The board as data, with the agent marks of its cards (board.go) and its age
                          dividers (agemarker.go), what a move of a card to another column writes
                          (board_move.go), and the ID of every operator action
                          (actions.go)
  web/                    the web interface: the server and its stop (web.go), the login file (login.go),
                          the gate every request passes (gate.go), the route table (routes.go), the
                          open store (state.go), the event stream, store watch and refresh timer (live.go),
                          the notices (notices.go), the templates and the colours (render.go), the
                          Markdown of an issue as HTML (markdown.go) and the pages (board.go,
                          docs.go, search.go, issue.go, agents.go, stores.go with the store switch,
                          settings.go, help.go),
                          the move of a card (board_move.go), the issue form and its saves (issue_form.go), and the comments and launchers of
                          the issue page (issue_actions.go). The poll of the agents and what a page
                          does to one are in agentactions.go. The agent panel is in chat.go, and the way
                          of its prompts in chat_flow.go. templates/ is the HTML; static/ the style,
                          the scripts and the vendored htmx
  theme/                  the theme names, the colours of each as hex values, and the glyph set names
  ui/                     rendering: a state struct in, a string out (DESIGN-GUIDE.md)
    styles/                 every colour role, the glyph sets, the key legend, the
                            shared FormSection chrome and Screen, the chrome of the full screens
    shared/                 issuerow, markdown, renderhelpers, textutil — reused across modes
    board/                  the columns and the query line above them; the docs tab and the
                            store search draw through it too
    detail/                 the issue detail panes, the comments and the buttons in them
    agents/                 the Agents tab: the query line, the agents in two groups, two lines
                            each, and the Agent pane beside them on a wide screen
    storepicker/            the full-screen store list; not a tab, so it renders instead of the shell
    configscreen/           the full-screen configuration screen: the theme, the glyph set and,
                            in --ui=both, the web address; it renders instead of the shell too
    issueedit/              the full-screen issue editor: an issue's fields and description,
                            or a comment's text; it renders instead of the shell too
    helpscreen/             the full-screen help: every key, in sections; it renders instead of
                            the shell too
    modal/ toaster/ overlay/ loading/ scroll/ fatalerror/   shared shell primitives
    selectmenu/             the menu a drag selection opens at the release cell; an overlay
    agentwindow/            the agent window: the context chips, the transcript, the button row,
                            the prompt line, and the slash-command or Sessions list; an overlay
  domain/                 issue, query, mutation, catalog and error models
  repository/             the Repository interface, plus shared errors and types
    taskmgr/                production backend: in-process adapter over the SDK
    memory/                 test and --repo memory backend, over filestorage JSONL
    filestorage/            the JSONL fixture format and its loader; nothing here writes one
    nostore/                what the app holds while no store is open; every call fails as a
                            missing store
  storecatalog/           the port for the central store registry — which stores exist, against
                          repository/, which reads the issues inside one. taskmgr/ is the SDK
                          implementation over tasks.Stores
  dashboard/              Compose: dashboard.Inputs in, dashboard.Columns out
  displaytext/            OneLine and Lines: make a path, a name or an error text from outside
                          safe to draw
  config/                 config model, defaults, YAML loading, keybinding resolution, and Set,
                          the one writer of the config file (set.go)
  launcher/               external tool launch actions and the process runner
  agent/                  the agent Host: start, list, focus, resume, prompt, wait on, read and close
                          the coding agents of a project
    revier/                 the Host over the revier command line
  agentsession/           the agent conversations of a store, kept in one file per store, with a lock
                          file beside it, under the state dir
  logging/                the single logging entrypoint: session IDs, JSON Lines sink, stderr mirroring
  testing/                repository fakes, the UI test harness, and repofixture — the writer for
                          the `--repo-file` JSONL that filestorage only reads. styletest/ puts the
                          start theme back after a test. hygiene/ is the
                          scans of the tracked docs and source files (DOCUMENTING.md)
  version/                build-time injected Version, Commit, Date
scripts/                  release-notes.sh and the git hooks
```

The rules that govern this layout are [CODING.md](CODING.md)'s Core Architectural Rules.

## Finding things

```bash
rg -n '^\t\w+Action\w+ +=' internal/config/keybindings.go   # every bindable action; DefaultKeyBindings has the keys
rg -n '^type \w+Msg\b' internal/                           # every Bubble Tea message type; the shell contracts are the exported ones in internal/mode/contracts.go
rg -n '^\t[A-Z]\w+\(' internal/repository/repository.go    # every repository operation
rg -n '^func Render' internal/ui/                          # every top-level renderer
rg -n '^func HitTest' internal/ui/                         # what each renderer draws at a cell; the mouse reads through these
rg -n '^\t\w+Color = ' internal/ui/styles/theme.go          # every colour role of the TUI, and the palette colour it takes
rg -n '^\t\w+ +string$' internal/theme/theme.go            # every colour of a theme's palette
rg -n 'pattern: ' internal/web/routes.go                   # every route of the web interface
rg -n '^\t"[a-z-]+": +\{?' internal/ui/styles/glyphs.go internal/theme/theme.go   # every glyph set and theme name
rg -n '<config-key>' internal/config/                      # where a config key is read
rg -n 'files:|pkg:|allow:' .golangci.yml                  # the import rules (depguard)
```

## External resources

| Resource | Where |
|---|---|
| Backing store and SDK | [`github.com/hk9890/task-manager`](https://github.com/hk9890/task-manager) — `sdk/tasks`, pinned in `go.mod`. File repository behavior surprises upstream before working around them in `internal/repository/taskmgr/`. |
| TUI framework | [Bubble Tea v2](https://pkg.go.dev/charm.land/bubbletea/v2), with [Lip Gloss v2](https://pkg.go.dev/charm.land/lipgloss/v2) for styling and [Glamour v2](https://pkg.go.dev/charm.land/glamour/v2) for markdown |
| Git remote | https://github.com/hk9890/task-manager-ui |

# Coding

Repository-specific implementation constraints, for a change under `cmd/`, `internal/` or
`scripts/`, or to `.mise.toml`, `.github/workflows/ci.yml` or `.github/workflows/macos.yml`. Go,
Bubble Tea, module `github.com/hk9890/task-manager-ui`, binary `taskmgr-ui`.

**Another doc outranks this file inside its area** — read the row before you edit:

| Area | Doc |
|---|---|
| `internal/ui/`, `internal/mode/` | [DESIGN-GUIDE.md](DESIGN-GUIDE.md) — colour roles, glyphs, chrome, selection, overlays, width math |
| `internal/config/` | [CONFIGURATION.md](CONFIGURATION.md) — the config model, keybinding resolution, launcher interpolation |
| `internal/logging/` | [MONITORING.md](MONITORING.md) — the record shape, the sink, and what `--debug` mirrors |
| `scripts/git-hooks/` | [CHANGE-WORKFLOW.md](CHANGE-WORKFLOW.md) — what the hook does, and `mise run hooks:install` |

## Build and run

```bash
mise run build       # the binary, with version metadata injected
mise run quality     # the merge gate; see What the tools enforce
```

## Core Architectural Rules

1. **No direct SQL.** All issue reads and writes go through `repository.Repository`; nothing in the product reaches a database directly.

2. **SDK surfaces only.** Reach a store through the task-manager Go SDK (`github.com/hk9890/task-manager/sdk/tasks`), in-process ([decision 0001](decisions/0001-taskmgr-ui-opens-a-store-in-process-through-the-task-manager-go-sdk.md)).

3. **Repository is source-specific.** A `taskmgr.Repository` instance is bound to one task-manager store (one project directory). Federation is a future layer above repositories, not a change to the core interface.

4. **Dashboard composition is centralized.** `internal/dashboard.Compose` is pure: `dashboard.Inputs` in, `dashboard.Columns` out, and `core.NewBoard` gives them the titles and the status each column implies. `core.DashboardInputs` and `core.ClosedPageInputs` map one `repository.DashboardData` result into `Inputs` (`internal/core/lists.go`), and the board model owns query routing; the renderer stays independent of where the data came from.

5. **Issue editing is one in-app screen.** The issue editor is a full screen in two packages: `internal/mode/issueedit` holds the widgets and the keys, `internal/ui/issueedit` draws it.

   - It edits `title`, `status`, `type`, `priority`, `assignee`, `labels`, the `description` as multi-line text, and the close reason while the status is `closed`. A comment is the same screen with the text field alone.
   - What the form opens with is `core.IssueForm` (`internal/core/issue_form.go`), here and on the form page of the web interface: the choices, the status on `closed` for a close, the read-only reason, and LF line ends.
   - The screen writes nothing. It emits `issueedit.SubmitMsg` with the values it opened with and the values it holds.
   - The shell hands both to one function per write in `internal/core/issue_writes.go` (`saveEditor`, `internal/app/issue_editor.go`). `SaveIssue` writes the difference (`issueUpdate`), so a field nobody changed is not written. It refuses a change of the status when the issue was closed after the form opened (`checkNotClosedSince`): the save would delete the reason of that close, or drop the typed one.
   - A refused write leaves the screen open with the typed values and shows the error on it (`Model.handleEditorSaved`).
   - No flow hands the terminal to an external editor ([decision 0003](decisions/0003-an-issue-is-edited-on-one-full-screen-inside-the-app.md)).

6. **Launchers are thin.** A launcher receives issue context and starts one detached process; it must not become an orchestration engine ([decision 0004](decisions/0004-a-launcher-starts-one-detached-process-and-returns-at-once.md)).

   The agent host (`agent.Host` in `internal/agent`, `Services.Agents`) is a seam outside the
   store path, over the program that runs the agents. Each call is bounded: none outlives its
   context, and the host sets its own timeout on top. One exception: when a start or a resume
   gives up, the close of the tab it opened may outlive the context, under its own timeout, so no
   half-started agent stays open (`closeOrphan`). The steps inside a call (the harness wait,
   the session lookup, the prompt) belong to the host, not to the core. revier is
   its one implementation (`internal/agent/revier`); the core reads `agent.Agent.Ref` as opaque.
   Each `revier` runs in a process group of its own (`newCommand`), so a ctrl+c in the terminal of
   the app stops no agent start half done.
   Its poll is a timer under the [Switching stores](#switching-stores) rules: the tick is
   unscoped, the listing it starts is scoped.

   - The agent window, and the agent panel of the web interface, hold a conversation through the host
     ([decision 0009](decisions/0009-the-agent-window-holds-a-conversation-through-the-agent-host.md)).
     `core.Chat` is one conversation on screen: which one opens, its context chips, and what New,
     Terminal, Close agent and Sessions lead to. The chips belong to the chat and never to the
     `core.Conversation`, which two chats can share.
     In the terminal interface the chat, the prompt line with its history, the lists and the keys of the
     window are in `internal/mode/agentwindow`. That package makes no call to the host and reads no
     file: it returns a message, such as a `StepMsg`, that asks the shell for it. The shell acts on it in
     the same `Update`, before the next key (`Model.runWindowRequest`, `internal/app/agentwindow.go`), and
     keeps the host commands and the store epochs.
     Each prompt runs on no store's context and is tagged with the store it began on (`Model.sendPrompt`,
     `Server.runPrompt`): the first prompt is `Host.Start` without the focus, then `Host.Focus` when the
     `Terminal` button started it; a later one is `Host.Prompt`, after `Host.Resume` when the session is
     gone. `Host.Wait` and `Host.Read` then run on the store's context (`Model.awaitAnswer`,
     `Server.awaitAnswer`), so a store switch ends the wait and drops the answer. The parts of this
     flow are in `internal/core/agentflow.go`.
   - What follows a poll, a delivery, an answer, a close, an unlink and a resume is a list of
     `core.FollowUp` (`internal/core/followups.go`): the function that records the result returns it, and
     each interface only runs it, as commands (`Model.follow`) or as goroutines (`Server.beginFollowUps`).
     Add a step to that list, never to a handler of one interface. The interface decides whether the store
     that the work began on is still open.
   - The app closes an agent only on an operator's close: `Close agent` in the window or the panel, a
     close in the Sessions list, or on the Agents tab.
   - No prompt goes while the agent runs or needs you, while its last prompt has no
     answer yet, or, for a session the last poll did not show, before the first poll answers
     (`core.Services.PreparePrompt`). The check reads the last poll, so it can race: revier then
     queues the prompt.
   - An agent is linked to an issue by the label `agent.LinkLabel(session)`, written with
     `UpdateIssueInput.AddLabels`, which keeps every other label (`core.LinkAgent`). An answers-only
     prompt links the selected issue; a prompt that may change the issues links every open issue
     of the window's context; a closed issue gets no link (`core.LinkTargets`). An agent the host
     returns with a session is linked even when its start failed at a later step: it is open and
     may work on the issues.
   - The conversations of a store are kept on this machine, one file per store, by
     `internal/agentsession`, in the directory `Services.AgentSessions` names
     ([decision 0010](decisions/0010-taskmgr-ui-keeps-the-agent-conversations-of-a-store-on-this-machine.md)).
     No session file is written with no store directory: the memory backend and the no-store
     state keep none. Another instance of the app can hold the same conversation: a save joins the
     two copies, and so does each open of the window or draw of the panel (`core.Conversations.Take`).
     The result has the turns of both, in the order of their time, and the rest of the copy with the
     later turn (`Session.Updated`), then of the one revised last (`Session.Merge`). Call
     `Session.Revise` when a prompt, its delivery or its answer changes a kept conversation, never for
     a note of a refusal or for what opening the window fills in: that window's copy can be older than
     the file.
   - The terminal interface reads the session file in a scoped command (`Model.readConversations`), and
     `Model.handleConversationsRead` takes the result. Only there does the window choose its conversation:
     one chosen without the file can be a second one on the issue, and its first prompt starts a second
     agent. Only there does the open ask for a missed answer (`Model.catchUp`): the file can hold it. Until
     then the window holds each input that acts on a conversation (`waits`,
     `internal/mode/agentwindow/model.go`). A delivery needs no read (`core.Conversations.Rejoin`).
   - Put each save of the conversations in `Model.saves` before its `tea.Cmd`: at a quit Bubble Tea
     drops a command that has not begun and does not wait for one that runs. `Model.FinishSaves` ends
     these saves after the program ended. In the web interface `Server.Shutdown` waits for them, as for
     all the work of `Server.run`.
   - The Agents tab reads the last message of the selected agent itself, through the `Host.Read`
     the shell hands `agentsmode.NewModel` as `agents.Read`, nil without a host.
     `core.LastMessages` says when a message is read again, for the web interface too. It is a read, as
     the tab's issue read is, so it runs on the store's context and is scoped with the tab's other
     commands; every call that changes an agent stays with the shell.
   - The agents of an issue are `agent.Linked`: its link labels and, on an In Progress issue, its
     comment sessions, merged with the last poll. `agent.Link` is the one copy of that rule; Detail
     and the Agents tab both call it. A link label no live agent holds is `agent.Gone`, on an issue
     that is not closed only, and only on an issue last updated before the second the poll
     began (`IssueLinks.UpdatedAt`, `core.AgentState.PolledAt`).
   - A close from the app removes the link label from the open issues after the host closes the
     agent, as `RemoveLabels`, in one unscoped command (`Model.closeAgent`,
     `internal/app/agents.go`). An unlink of a gone agent is the same removal without the host
     call (`Model.unlinkGoneAgent`). Either, on success, takes the agent off Detail and the Agents
     tab before the reload lands (`core.FollowUpDropLinks`).
   - A link label stays in the store and off the screen: draw labels through
     `agent.VisibleLabels`. The `{{issue.labels}}` placeholder leaves them out too
     (`contextFor`, `internal/launcher/service.go`).
   - No write replaces the label set of an issue. The issue editor shows the visible labels only
     and writes what changed as `AddLabels` and `RemoveLabels` (`issueUpdate`,
     `internal/core/issue_writes.go`); a set would drop every link label, and every label written
     since the editor opened.

   **Shell-launcher security rule:** issue fields are operator-untrusted input, and a
   launcher template MUST NOT place one where it is re-parsed as a command line.
   `launcher.ValidateDefinitions` (`internal/launcher/service.go`) rejects such a
   definition at startup and under `--check-config`.
   [CONFIGURATION.md](CONFIGURATION.md#writing-a-launcher-template-safely) has the
   forbidden shapes and the safe form a config author writes.

7. **One editor, several ways in.** Each opener is a method in `internal/app/issue_editor.go`:

   - `create_issue` opens it empty (`openNewIssue`).
   - `update_issue` and the `edit` button of the Detail Content pane open it on the selected issue (`openIssueEditor`).
   - `close_issue` opens it with the status on `closed` and the focus on the reason (`openIssueClose`). It writes nothing by itself.
   - `comment_issue` and the `add` button of the Comments heading open the text field alone (`openCommentAdd`); Enter on the selected comment opens it on that comment (`openCommentEdit`).
   - The Quote entry of the selection menu opens the text field with the quote in it, on the issue the menu named (`openCommentOn`, which `openCommentAdd` also calls).
   - A comment delete is not a way in: `delete_comment` asks yes or no in the action modal (`confirmCommentDelete`).
   - Reload the detail after every comment write: the SDK gives an edited comment a new ID, author and time. `handleEditorSaved` and `handleCommentDeleted` do it on a store that is not watched; the watch does it on one that is.
   - Add a new editable field as a row of that screen, as a field of the web form with its `was-` twin (`internal/web/templates/issue_form.html`, `postedValues`), and to `IssueValues`, `ValuesOf`, `CreateIssue` and `issueUpdate` in `internal/core/issue_writes.go`.
   - Write an issue edit or a close through `core.SaveIssue`.

8. **App shell owns mode lifecycle and cross-mode coordination.** `internal/app` owns active-mode switching, selection ownership by mode, and detail loading/reloading decisions. `internal/mode/*` packages own feature-local state and emit shell contracts (`SelectionChangedMsg`, `ActionRequestMsg`) instead of reaching across package boundaries.

9. **Selection/detail sync is event-driven, not polled.** Browse modes emit `SelectionChangedMsg` when selection changes; app reacts by updating shared selection state and (when needed) issuing detail loads. Do not reintroduce polling-based synchronization loops.

10. **Repository mapping is typed and operation-scoped.** `internal/repository/taskmgr` maps the SDK's typed model onto taskmgr-ui's domain types through explicit converters (see `convert.go`). Avoid `map[string]any`/generic map decoding paths for primary read flows.

## Layers

The layers of `internal/`; the other packages there stand in none. `.golangci.yml` holds the
import rules of the project, between these layers and beyond them: each `depguard` rule says what
it bans and why.

| Layer | What goes in it |
|---|---|
| `internal/app` | the shell: mode lifecycle, routing, and selection and detail coordination (rule 8) |
| `internal/mode` | the feature models of the surfaces, and the shell contracts they emit |
| `internal/ui` | the renderers: a state struct in, a string out |
| `internal/core` | what the app does, apart from any interface: the services, what the lists show, the rules behind the actions, and the state of the live agents (`AgentState`), of their last messages (`LastMessages`), of the agent conversations (`Conversations`) and of one on screen (`Chat`). One interface owns a state value and serialises every call to it. A function that blocks returns a result, and takes a context where one can end it, which the read and the write of the session file have not; the shell calls it in a `tea.Cmd`. It starts no goroutine and locks nothing. It returns the reason for a refusal as plain text, never a toast, a style or a key name, and what follows a change of the agents as a list that the interface runs (`FollowUp`) |
| `internal/web` | the web interface: the server, its gate and its pages ([The web interface](#the-web-interface)). It calls `internal/core` and draws with `html/template` |
| `internal/repository` | the `Repository` interface and its backends: every issue read and write (rule 1) |
| `internal/displaytext`, `internal/theme`, `internal/agent`, `internal/agentsession` | shared leaves: text cleaning, the names and colours of the themes, the agent host seam, the kept conversations |

Add an import rule as a `depguard` rule in `.golangci.yml`. Prove it fires with a throwaway import
before you merge it: an import that closes a cycle fails type-checking first and proves nothing, so
put the probe in a new package under the directory the rule covers.

## The web interface

[Decision 0011](decisions/0011-taskmgr-ui-can-serve-a-web-interface-from-the-same-binary.md) is why
it is built so. Five rules hold for every page and route in `internal/web`:

1. **The state of a page is in its URL.** Each page is a fresh read of the store: no cache and no
   paging state on the server.
2. **One region per page is live.** The same URL gives the whole page, or the region alone when htmx
   asks for it, from one template (`Server.writePage`). An element with `hx-select`, such as the search
   field in the head, gets the whole page and takes its part itself. The notices and the transcript of
   the agent panel are regions of the layout, with the addresses `/notices` and `/chats/{n}?part=update`.
3. **No text field is in a live region.** A refresh then cannot take typed text away.
4. **One lock guards all shared state**, `Server.mu`. Nothing that blocks runs under it.
5. **One gate checks every request before any handler runs** (`internal/web/gate.go`), static files
   too. Never add a route outside `Server.routeTable`, and never relax a step for one route.

And for the code around them:

- A rule about state goes in `internal/web/static/rules.js`: when to read a region again, what the tab keeps
  of the agent panel and of a sent comment, what a page does after a store switch. It takes events and
  facts, returns what to do, and names nothing of the browser, so a unit test runs it
  ([TESTING.md](TESTING.md#where-does-my-new-test-go)). `app.js` reads the page, calls the rule and does
  what it returns. DOM work with no rule in it stays there.
- A region names what it shows in `data-topics` and has an `id` and `hx-sync="this:abort"`. `app.js`
  reads it again when the event stream names one of these topics (`internal/web/live.go`). Give each
  card and row a stable `id`, or a refresh loses the focus and the open folds in it.
- An element that draws the region, or the `main` around it, syncs on the region, as
  `hx-sync="#region:replace"` does. Else an older answer can replace a newer one.
- Publish a change with `Server.publish` after it is in the store or in the state, never before. The
  store watch publishes `issues`, for the writes of this process too. A store with no watch, or
  `--no-auto-refresh`, has none: call `Server.publishWrite` after each write, which publishes then.
- Take the lock with `Server.finish` after work without the lock, such as a read, and with
  `Server.withStore` in a goroutine. Both run the step only while the store that the work began with is
  still open; `finish` answers the request with a 409 when it is not. Without it, the result of the old
  store lands in the state of the new one.
- Start each page of the store with `Server.writeNoStore`: with no store open it leads to `/stores`. Read
  the store on `readContext`, which a store switch ends.
- Switch the store through `Server.switchStore` (`internal/web/stores.go`) only. Add state that belongs to
  a store to `Server.setStore`, or a switch keeps it. The terminal interface in the same process has its
  own copy of the services and keeps its store.
- Write to the store through `Server.runWrite`: neither a closed tab nor a stop cuts the write. Answer
  a write of the page in place with 204 and a notice, a saved form with `leadToIssue`, and a refusal
  with 422 and the same form, which holds the typed text and the reason. A write that ends after a store
  switch is saved in its own store, so it gets the same answer and never a 409.
- Post what a form opened with beside what it holds, and compare text with LF line ends
  (`core.LineFeeds`): a browser sends CRLF.
- Move a card through `POST /issues/{id}/move` (`Server.serveMove`, `internal/web/board_move.go`) only.
  `core.DropStatus` holds what each column writes and each refusal. `app.js` clicks the button of the
  column in the menu of the card for a drop, and moves no card: the refresh does.
- The region of a page does not change while a card is dragged, or while its menu or the menu of a selected text is open (`isHeld`,
  `internal/web/static/app.js`): a refresh waits, and so does an answer on its way.
- Mark the part of a page that stays at the end of the window with `data-foot`, so the notices stand
  over it, and one of variable height that stays at the top with `data-head`. The focus then never goes
  behind them, nor behind the notices (`scroll-padding-block`, `internal/web/static/app.css`).
- Every timer of the agent poll is in `Server.followAgents` (`internal/web/agentactions.go`): it polls
  while a page is visible. Record the result of work on an agent with `Server.apply`, which runs its
  follow-ups too.
  A draw never calls the agent host: ask for a last message through `Server.lastMessage`.
- Work on an agent answers its POST at once and reports with a notice. A start, a prompt, a resume, a
  close and an unlink run on `context.Background()`, for the reason in [Switching stores](#switching-stores).
  They write the link labels there, not through `Server.runWrite`, for which the POST would wait. Every other
  call to the host runs on the context of the open store. Drop its result when it comes after a store
  switch or the stop. The delivery of a prompt is the exception:
  `Server.promptDelivered` records it after both.
- An action that must ask first answers 200 with a `<dialog>` into `#dialog`, which stands in the layout,
  outside the region. `app.js` opens it, and closes it when the server took the form in it with a 204. A
  closed dialog leaves the page. A dialog with changed text asks before it closes: give its Cancel button
  `form="dialog-cancel"`.
- Show an agent conversation through a `chat` (`internal/web/chat.go`): a `core.Chat` under a number that
  the tab keeps. Send and Terminal post the keys of the chips and the switch that the page shows, and
  `Server.postedChat` takes these alone. Each request under `/chats` names the chips that the operator
  removed on the page, and `shownChat` is the chat without them. Never take the text of an issue from
  the page.
- The panel carries the value of the event stream from before its read (`data-since`), as a page does. `app.js`
  reads the transcript again when the stream is at another value by the time the panel is drawn: an event
  that came before that found no transcript.
- Set `core.Conversation.Refused` where a prompt did not reach the agent. The panel marks that prompt, and
  its text goes back into an empty field (`makeChat` in `rules.js`). Leave it unset when the agent has
  the text and did not start on it: a second send would give it twice.
- Apply an answer in `Server.awaitAnswer` only: it drops one that ends with the context of the store. A
  note in its place would keep `core.CatchUp` from the real answer after the next start.
- `Server.report` leaves a notice about a conversation only when no visible page shows it. The event
  stream names the chat of each visible page.
- htmx leaves the value of a button out when the button stands in a form that it does not send. For the
  addresses under `/chats`, `app.js` adds it, with the page and the chat of the tab.
- Report an outcome with `Server.notify`, or `Server.addNotice` under the lock. A request for a region that fails answers with no text and
  leaves a notice. Refuse a post that has no form with `Server.refuse`: its 422 tells htmx to swap nothing, so
  the target keeps what it shows.
- Start every goroutine through `Server.run`: it counts the work a stop waits for, and a panic
  outside it ends the terminal interface in `--ui=both`.
- The login key goes into the cookie and nothing else; the token into the address and nothing else.
  Log neither, nor a query.
- Use no inline script, no `style` attribute, no `hx-on` and no `js:` value: the content security
  policy blocks them.
- Draw Markdown through `renderMarkdown` (`internal/web/markdown.go`) only, and never set
  `html.WithUnsafe`. Issue text is untrusted, and an agent reads its source: a construct whose source
  goldmark leaves out of the page, such as a comment, must show as escaped text.
- Take a colour as `var(--name)` from the names `makeThemeCSS` writes. Never call `styles.Apply` or
  read `internal/ui/styles` for a page: the terminal interface writes those variables while it runs.
- A new operator action is an ID in `core.Actions`. Name it in its route, or, when `app.js` does it alone,
  in `data-does` on its control. A button with no request of its own, no `type="submit"` and no
  `data-does` fails a test, unless `unmarkedButtons` (`internal/web/actions_test.go`) gives the
  reason. An action that cannot be on the web goes into `core.WebExempt` with the reason, which the
  page `/help` shows
  ([decision 0012](decisions/0012-a-feature-lands-in-the-terminal-and-the-web-interface-together.md)).
- A new page gets an entry in `helpPages` (`internal/web/help.go`).
- To update htmx, replace `htmx.min.js` and `htmx.LICENSE` in `internal/web/static/`, and the version
  and checksum in `VENDOR` there and in `internal/web/assets_test.go`.

## CLI startup semantics

`taskmgr-ui --help` is the flag roster. Only what `--help` cannot say is written here.

- `--help`, `--version`, `--print-config` and `--check-config` return without booting
  Bubble Tea. Everything else starts the interface that `--ui` names: `tui` (the default), `web` or
  `both`.
- `--ui=web` and `--ui=both` open the port and read or make the login file before an interface runs,
  so a port in use or a login file that cannot be used exits `1` with nothing drawn. `--ui=tui` does
  neither.
- `--ui=web` ends with exit `0` on SIGINT, SIGTERM and SIGHUP. A second SIGINT or SIGTERM ends the
  stop at once; a second SIGHUP does not, because a closing terminal sends several. Under `nohup` the
  server ignores SIGHUP. In `--ui=both` the server ends with the TUI.
- Relative `--config` and `--cwd` paths resolve against the process start cwd.
- `--store-name` takes precedence over `--cwd` for store selection.
- The one positional argument is a `taskmgr://` link. `cmd/` opens it with `tasks.ParseLink` and
  `repositorytaskmgr.ResolveLink`, never by its own parsing, and refuses it beside `--store-name` or
  `--repo=memory`. A link that does not open starts the app on the startup-error screen with
  `core.Startup.LinkError`, not an exit `1`: a link handler's window closes with the process.
- `--print-config` prints the resolved source comment and YAML, then exits; launcher
  validation runs first, so an unsafe definition exits `1` here too.
- `--check-config` loads config, emits warnings, validates the launcher definitions the
  same way an interactive start does, then prints `config OK` and exits. An unsafe or
  malformed definition exits `1` — the point of the command is that it reaches the same
  verdict as a start.

### Store resolution

`buildRepository` must resolve the store, never call `tasks.Open`: `Open` performs local
discovery only, so a project whose store was promoted with `taskmgr store move --central`
would report "no .tasks directory found". `tasks.Resolve` applies the same precedence as the
`taskmgr` CLI — see the SDK for the order.

Every store the app opens is resolved through `repositorytaskmgr.Resolve`, never through
`tasks.Resolve` itself: `buildRepository` and the store catalog's `Catalog.resolve` call it. A link
is resolved through `repositorytaskmgr.ResolveLink` the same way. Each passes `tasks.WithLockTimeout(repositorytaskmgr.StoreLockTimeout)`. Without it a write blocks its
command with no limit while a hook or a publish holds the store's write lock. With it the write fails with
`tasks.ErrStoreBusy`, which `mapWriteErr` maps to `domain.ErrorCodeTimeout`. The issue editor's
error line, or the toast of a write from elsewhere, says the store is busy and the write can be
tried again.

Nothing resolving is not an error. When `tasks.Resolve` reports `ErrNoStore`, or
`ErrStoreNotRegistered` for a `--store-name`, `resolveStartupStore` starts the app on the store
picker with the `nostore` repository, and the operator stays there until a store is open. Every
other resolution failure — a store that exists but cannot be opened — still exits `1`: starting on
the picker would hide it.

The project root the app runs with is the active store's project path, not the target
directory. That is what `{{project.root}}` interpolates to
([CONFIGURATION.md](CONFIGURATION.md#launcher-interpolationcontext-surface)) and it differs
from the working directory whenever the app is started from a subdirectory or against a
central store. `--repo=memory` has no store to ask, so it keeps the target directory.

### Switching stores

`cmd/` resolves the store the app starts on. Every later store is opened in-process through
`storecatalog.Catalog.Open`:
[decision 0002](decisions/0002-a-store-switch-happens-inside-the-running-program.md). The terminal
interface makes it active by `Model.bindStore` (`internal/app/model.go`), as the rules below say; the
web interface has its own switch ([The web interface](#the-web-interface)). Core
Architectural Rule 3 still holds: each repository instance is bound to one store, and switching
replaces it.

- Rebuild store-bound state through `bindStore`, the path startup also takes. It cancels the
  previous store's context and constructs board, docs, search and detail from scratch; a
  per-mode `Reset()` is a second place to forget a field.
- Pass every command that reads the store through `Model.scoped`. It tags the result with the
  store epoch, and `update` drops a result whose epoch is stale. Cancelling the context
  stops a read but not a command that has already produced its message, so the tag is what
  keeps the previous store's issues off the new store's board.
- Leave timer commands unscoped. A refresh or spinner tick re-arms only from its own
  handler, so a dropped tick stops the chain for the rest of the session. A one-shot timer that
  belongs to a store is the opposite case: the pause before a store search is scoped, and the
  previous store's is dropped.
- A repeating timer whose handler starts a subprocess skips that work while `Model.terminalBlurred`
  reports the terminal lost the focus, and still re-arms. Record the skip, and do the work once at
  the focus-in (`Model.regainFocus`): one `revier` call per agent poll tick costs several percent of
  a core per instance.
- The store watch (`internal/app/storewatch.go`) is the opposite case and is scoped: `bindStore`
  starts one per store on that store's context, so the previous store's wait ends by itself and
  its last message must not reach the new store's chain. The wait also re-arms only from its own
  handler; an open overlay does not stop it, because `Model.overlayConsumes` takes only keys and
  the modal's own messages from the shell.
- An agent start, resume, close and unlink are the exception to `Model.scoped`: each command is unscoped
  and runs on no store's context, so a store switch neither stops it half done (a resume
  cancelled there makes the host close the tab it opened, and an unlink leaves the label on some of
  its issues) nor drops the toast of its result.
  The prompts of the agent window are unscoped for the same reason. A start, a prompt, a close
  and an unlink write their link label change to the repository they began on, and each tags its result with
  that store's epoch (`Model.sendPrompt`, `Model.resumeAgent`, `Model.closeAgent`,
  `Model.unlinkGoneAgent`). The handler
  reloads, polls, drops the agent or starts the wait for the answer only when that epoch is the
  active one. A prompt of a store left is recorded in that store's session file alone
  (`core.ApplyLeftDelivery`), unless that store is open again: its conversation then goes on as if
  the app had never left (`core.Conversations.Rejoin`).
- On a watched store (`Model.storeWatched`) the watch owns the reload after a write, the app's own
  writes included. Do not reload from the handler of a write result there: the signal for that
  write reloads a second time.

`TASKMGR_DIR` is rejected by the SDK rather than honored; unset it and use `--cwd` or
`--store-name`.

### Exit-code contract for non-interactive paths

| Condition | Exit code |
| --- | --- |
| Successful `--help`, `--version`, `--print-config`, `--check-config` | `0` |
| Runtime/config failures (cwd/config load, config marshal, a port in use, a login file that cannot be used) | `1` |
| CLI usage failures (unknown flag, a second positional arg, a link with `--store-name` or `--repo=memory`, an unknown `--ui`, `--port` with `--ui=tui`) | `2` |

### Version/build metadata

`internal/version.Version`, `Commit` and `Date` default to `dev` / `unknown` / `unknown`.
Release builds inject them via GoReleaser ldflags (`.goreleaser.yaml`); `mise run build`
injects the same three symbols for local dev builds (`.mise.toml`).

## Naming Conventions

### Test fakes (`internal/testing/fakes`)

Two naming styles coexist by design:

| Style | When to use | Examples |
|---|---|---|
| `Fake<Thing>` + public struct literal | Simple, non-repository seams — typically a one-method interface or command type | `FakeLauncher`, `FakeProcessRunner` |
| `<Adjective>Repository` + `New*` constructor | Repository wrappers that carry non-trivial state or construction logic | `ErrorInjectingRepository` / `NewErrorInjecting`, `DelayingRepository` / `NewDelayingRepository` |

New fakes follow the style that matches the complexity: struct literal + `Fake` prefix for thin
seams; named type + constructor for stateful wrappers.

## What the tools enforce

`mise run quality` is the merge gate, and `mise run ci` its alias; the linux CI job runs exactly it,
and `ci:portable` is the subset that the `macOS` workflow runs. `mise run quality:fast` is the ~15s
pre-commit subset. Run `mise tasks` for the rest.

This table says where each rule is written. It does not restate the rules — open the source when you
need the exact one.

| Gate | Enforces | Rule lives in |
|---|---|---|
| `lint` | `staticcheck`, `errcheck`, `ineffassign`, `unused` and `govet`, plus the import rules in `depguard` ([Layers](#layers)). Test code and the `integration` tier are linted too | `.golangci.yml` |
| `vet` | the `go vet` suite, under every build tag | the toolchain |
| `fmt:check` | `goimports -local github.com/hk9890/task-manager-ui` | `.mise.toml` |
| `tidy:check` | a tidy `go.mod` / `go.sum` | the toolchain |
| `release:check` | a valid GoReleaser config | `.goreleaser.yaml` |
| `scripts:check` | shell syntax under `scripts/` and `.claude/hooks/` | `.mise.toml` |
| `test` | the unit tier | [TESTING.md](TESTING.md) |
| `test:coverage` | a coverage floor on the profile that `test:integration` writes — 75 locally, 69 in CI | `.mise.toml`, `.github/workflows/ci.yml` |
| `test:integration` | the unit tier and the real-OS-seam tier, plus five repo hygiene scans: no leaked tracker IDs, no stale doc citations, no dead link anchors, every `internal/` package in the OVERVIEW.md map, and every INFO, WARN and ERROR message literal in MONITORING.md ([DOCUMENTING.md](DOCUMENTING.md)) | `internal/testing/hygiene/tracker_id_hygiene_integration_test.go`, `internal/testing/hygiene/doc_citation_hygiene_integration_test.go` (the fence rule of the anchor gate in `internal/testing/hygiene/doc_fences_test.go`), `internal/testing/hygiene/overview_package_map_integration_test.go`, `internal/testing/hygiene/log_message_hygiene_integration_test.go` |

The five hygiene scans are ordinary Go tests, tagged `//go:build integration` because they shell
out to `git` — absent `git` would otherwise fail the unit tier.

**Tool versions** are pinned in `.mise.toml` under `[tools]` with no leading `v`. `mise` puts them on
`PATH`, and CI activates `mise` through `jdx/mise-action`, so no separate global install is needed.

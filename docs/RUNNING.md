# Running

How an agent launches and drives `taskmgr-ui` by hand to reproduce a bug or verify a change. For the
web interface see [Web launch contract](#web-launch-contract). For the terminal interface, call the
Skill tool with `tui-dev:tui-drive` to start, drive, read, screenshot and record it; it takes the
app's facts from [Launch contract](#launch-contract). tui-drive runs on Linux only. A person runs the
app against this project's own store with `mise run taskmgr-ui`.

For the automated suites and the gates see [TESTING.md](TESTING.md); for reading what a run already
did see [MONITORING.md](MONITORING.md).

## Launch contract

In each shell, set `scratch` to the absolute path of the scratch directory tui-drive names. The
blocks below read `${scratch:?}`, so an unset one stops the block rather than writing to the
checkout.

- **Build:** `go build -o "${scratch:?}/bin/taskmgr-ui" ./cmd/taskmgr-ui`.
- **Start:** `$scratch/bin/taskmgr-ui`, with `--debug` for a runbook that reads DEBUG records; cwd
  `$scratch/store`; writable `$scratch`; env `PATH=$scratch/fakebin:$PATH` and
  `XDG_STATE_HOME=$scratch/state`.
- **Environment:** the app gets the wrapper's environment plus the `--env` values; nothing from your
  own shell reaches it.
- **Store:** seed it at `$scratch/store` ([Seed a throwaway store](#seed-a-throwaway-store)) — the
  sandbox hides `/tmp` and makes every path outside a `--writable` directory read-only.
- **Fake `revier`:** `mkdir -p "$scratch/fakebin"`, write it to `$scratch/fakebin/revier` and
  `chmod +x` it, or the app runs the real one from `PATH` (Live agents, under
  [What to check in a manual run](#what-to-check-in-a-manual-run)); for a run with no agent its
  `list` prints `[]`. A fake that reads a variable, as `fakeRevier` reads `REVIER_PROJECT_PATH`
  and `REVIER_LOG`, needs it in `--env`.
- **Ready text:** `Ready`, then wait for `░` to be gone — the loading skeleton draws the column
  titles before the store has loaded, with rows of `░`.
- **Size:** 200 columns for any flow that touches Done — at 120 only Not Ready, Ready and In
  Progress fit.
- **Home:** the app's home and config directory are the wrapper's own. The config screen writes
  there, not to your `~/.config/taskmgr-ui/config.yaml`, and the store picker lists no central
  stores. The log lands under `$scratch/state/taskmgr-ui/` ([MONITORING.md](MONITORING.md)).

## Web launch contract

Call the Skill tool with `web-dev:web-drive` to drive the web interface. Set `scratch` as above, to the
scratch directory web-drive names.

- **Build:** `go build -o "${scratch:?}/bin/taskmgr-ui" ./cmd/taskmgr-ui`.
- **Before the start:** seed the store at `$scratch/store`
  ([Seed a throwaway store](#seed-a-throwaway-store)), and put the fake `revier` at
  `$scratch/fakebin/revier`, as [Launch contract](#launch-contract) says.
- **Start:** this one command, in the background. `--port=0` takes a free port, so two runs do not
  meet; port 8275 can be in use by the operator's own app.

  ```bash
  cd "${scratch:?}/store" && exec env PATH="$scratch/fakebin:$PATH" XDG_STATE_HOME="$scratch/state" XDG_CONFIG_HOME="$scratch/config" TASKMGR_HOME="$scratch/taskmgr" "$scratch/bin/taskmgr-ui" --ui=web --port=0
  ```

- **Central stores:** `TASKMGR_HOME` holds the registry that `/stores` lists and its forms write to. Without
  it the run lists, opens and creates central stores of the operator. Fill it with
  `TASKMGR_HOME="$scratch/taskmgr" taskmgr init --prefix other --store-name other` in a directory
  of its own.

- **State:** `XDG_STATE_HOME` holds the login file (`taskmgr-ui/web/login.json`) and the log. Set it on
  every start: without it the run uses the login and the address of the operator.
- **Ready line:** the first line of stdout, `http://<name>.localhost:<port>/?token=…`. It is the URL.
  A start with a `taskmgr://<store>/issue/<id>` link prints `/issues/<id>?token=…` in its place, and one
  with a `taskmgr://<store>/query?q=<expression>` link `/search?…&token=…`.
- **Sign-in:** open the ready line. Its token works once and gives the browser a cookie; the address
  then has no token. For a second browser, open the line the app printed last. A browser that has
  the cookie opens `http://<name>.localhost:<port>/board` itself, also after a restart on the same
  `XDG_STATE_HOME` and `--port`.
- **No browser opens:** the app prints the address and starts none.
- **curl:** it leads names under `.localhost` to the machine itself. Keep the cookie with
  `-c "$scratch/jar" -b "$scratch/jar"`; `127.0.0.1` and `localhost` get a 403 on purpose.
- **Both interfaces:** start `--ui=both --port=0` under tui-drive with `--network`, or no browser
  outside its sandbox reaches the port. The address is on the configuration screen (`alt+c`).
  Pass `--env TASKMGR_HOME=$scratch/taskmgr` for central stores.
- **Stop:** SIGTERM or SIGINT, exit 0.

## Seed a throwaway store

```bash
mkdir -p "${scratch:?}/store"
( cd "$scratch/store" && taskmgr init --local --prefix demo )
```

Add the issues the run needs. `taskmgr create --json` prints the new ID, which is what a later
`update` or `close` references; `taskmgr` is the default backend, so no `--repo` flag is needed.
Pass `--description "${body:?}"` on every create of a task, bug, feature or chore: a global taskmgr
package that checks issue bodies, such as `task-writing`, applies to the creates you run from your
shell and refuses one whose body lacks what `$body` holds. For an epic, `taskmgr guide filing` names
the body the store asks for. The app under tui-drive has the wrapper's home, so the global package
does not check the app's own writes.

```bash
cd "${scratch:?}/store" || exit 1
body=$'## Context\nSeed.\n\n## Problem\nSeed.\n\n## Recommended action\nSeed.\n\n## Acceptance criteria\n- [ ] Seed.'

# N ready issues
for i in $(seq 1 25); do taskmgr create --title "Ready work $i" --description "${body:?}" >/dev/null || exit 1; done

# one in progress — create sets status open, update moves it
id="$(taskmgr create --title "Active work" --description "${body:?}" --json | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')" || exit 1
taskmgr update "$id" --status in_progress

# N closed — closing is what puts an issue in the Done column
for i in $(seq 1 240); do
  cid="$(taskmgr create --title "Finished work $i" --description "${body:?}" --json | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')" || exit 1
  taskmgr close "$cid" --reason "Seed." >/dev/null
done
```

A failed create stops the block. Seeding takes a few seconds. The runbooks below say which counts they need.

## Prove a mutation actually landed

A rendered screen shows what the app drew, not what it wrote. Bracket the run with the store:

```bash
cd "${scratch:?}/store" || exit 1
issueID="$(taskmgr list --json | python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["id"])')"
before="$(taskmgr show "$issueID" --json)"
# ... tui-drive run that opens Detail, edits, saves, returns to Board ...
after="$(taskmgr show "$issueID" --json)"
[ "$before" != "$after" ] && echo "changed: true" || echo "changed: false"
```

A save flow must report `changed: true`; drive the same flow out through `esc` instead of save and it
must report `changed: false`.


## Gotchas

- **A single character is typed, not run.** On Board, Docs, Agents and the store search `j` goes
  into the query and narrows the rows. Every action is an `alt+<letter>` chord or a named key;
  clear typed text with `esc` before you count rows.
- **A modal holds the keyboard until it is dismissed.** Keys sent meanwhile are typed into the
  overlay. Send `esc`, then wait for the overlay to be gone rather than counting keystrokes.
- **A toast dismisses after 3s.** Send the key and wait for the toast's text in one Bash call
  (`key press` then `expect text`): a wait in the next tool call can start after it is gone.
- **From 105 columns the content is 4 columns narrower than the terminal, and from 27 rows 2 rows
  shorter, at every width; from 101 to 104 columns it is 100 wide, and at 25 and 26 rows 24
  high** ([the screen margin](DESIGN-GUIDE.md#the-screen-margin)). A mouse cell is a terminal
  cell, margin included: read it off the screen. Drive at 100 columns or fewer to check a layout at
  its exact width, and at 24 rows or fewer at its exact height.
- **The terminal reports truecolor.** For the 256-colour hover, pass `--env COLORTERM=`; with
  `--env TERM=xterm` as well, the 16 colours draw no hover band. A style is proved by a test
  ([TESTING.md](TESTING.md#runtime-ui-verification)); `cells` and screenshots show it in a run.
- **The issue editor types every key but `ctrl+c`, the help key and `esc`.** Save with `ctrl+s`,
  then wait for the editor's title to be gone: a key sent before that is typed or, during the
  write, dropped. `esc` leaves without a save.

## What to check in a manual run

- **Surfaces** — board, docs, detail, the store search (`alt+f`), the store picker (`alt+s`) and
  help (`alt+h`) each render and stay readable at your terminal size, inside blank columns above
  100 columns and blank rows above 24 rows.
- **Pointer** — the row, the tab and the menu-bar button under the pointer are each lit, and a
  click on a lit cell does what the key does.
- **Configuration screen** — `alt+c` opens it; `right` on each row redraws the screen in the next
  theme or glyph set, and `esc` returns to a surface drawn in it. Launch with
  `--config $scratch/config.yaml` on a file that has comments; afterwards it holds the new value
  and still has its comments.
- **Filter** — typing on Board and on Docs narrows the rows, marks the matched text and turns the
  header counts into `N of M`; `esc` clears it.
- **Issue editor** — `alt+n`, `alt+u` and `delete` each open it; at 80x24 `tab` reaches every
  field and both buttons, `ctrl+s` saves and the detail shows the new values, and a write the
  store refuses leaves the typed text on screen under the refusal.
- **Comments** — in detail, `right` from Content reaches the comments; `enter` edits the selected
  one, `alt+d` asks before it deletes, and the `add`, `edit` and `delete` buttons do the same on a
  click.
- **External tools** — `alt+v`, `alt+p` and `alt+l` from detail leave the app alive with the
  expected toast.
- **Agent window** — drive it with a fake `revier` first on `PATH`, such as `fakeRevier` in
  `internal/agent/revier/revier_integration_test.go`: against this project's own store, a real
  one starts a real agent on the issue. The fake must answer `agent new`, `agent prompt`,
  `agent wait` and `agent read`.
  - `alt+i` on Board, Docs, the Agents tab, the store search and Detail opens the window over the
    screen, with the context chips of that screen; the `agent alt+i` button of the tab line does
    the same.
  - A question and `enter` start an agent: the question and then the answer of `agent read` land
    in the transcript, with no JSON status line.
  - A second question goes to the same agent through `revier agent prompt`, not `agent new`.
  - `esc` hides the window while the agent works; its answer then shows the toast
    `alt+i to read · <agent> answered: <summary>`, and `alt+i` opens that conversation.
  - `/implement` on an open issue labels it `agent-session:<session>`; on a closed issue it is
    off.
  - The `New` button (`alt+n`) starts an empty conversation; `Sessions` (`alt+s`) lists the
    earlier one, and `enter` on it opens it again. A click on a button does what its key does.
  - `Terminal` (`alt+t`) runs `revier agent focus` on a live agent, `revier agent new --resume`
    and then `agent focus` on a gone one, and before the first prompt `agent new` and then
    `agent focus`.
- **Live agents** — the app runs `revier` itself every few seconds, so put a fake `revier` first on
  `PATH` for every run, never the real one: `alt+i` would focus or start a real agent.
  Make its `status` print `project` and `path` lines for the project root and its
  `list --json` print an agent whose `.state.session` wrote a comment on an In
  Progress issue, as `fakeRevier` in `internal/agent/revier/revier_integration_test.go` does. The card
  carries the agent mark, Detail lists the agent under `Agents`. In the agent window, `Close agent`
  (`alt+x`) runs `revier agent close`, and a prompt to a gone conversation runs `revier agent new --resume`
  first, so the fake must answer both. `shift+tab` from Board opens the
  Agents tab: the agent stands under `Linked`, one with no link under `Not linked`, each with
  the `.state.name` the fake gives; `enter`, `alt+x` and `alt+o` act on the selected one.

- **Web interface** — the board has four columns, and a word in the filter leaves and marks the cards
  that match. The browser console has no error, and each request goes to the address itself. A title
  such as `<script>alert(1)</script>` shows as text. A click on a card opens the issue, a click on a
  relation opens that issue, and "Back to the list" and the Back key each return to the board with its
  filter and scroll position. A comment, a tag and an image in a description show as text and as a link.
  `taskmgr update <id> --status in_progress` in the store moves the card, and changes the page of the
  issue, with no reload. With more than 50 closed issues, the end of Done loads the next 50 when it
  comes into view. A stopped app shows a bar after about 3 s, and a start on the same
  `--port` and `XDG_STATE_HOME` takes it away. `chmod 000` on the `.tasks` directory and then Reload
  shows a notice over the old rows.
  On Docs a click on a row shows the preview and puts `doc=` in the address. A word typed in the field in
  the head finds an issue by its description, from every page; Back leads to that page. With a changed form on the page, the search waits for `enter`,
  and the browser asks before it leaves the form.
  The store name in the head leads to `/stores`: Open on another store shows its board in a second tab
  too, and with `--ui=both` the TUI keeps its store. A start in a directory with no store leads every
  page but `/help` to `/stores`, and its form creates one. On `/settings` a theme changes the colours of a second
  tab, and the config file holds it and keeps its comments.
  Each write shows in `taskmgr show <id> --json`: New issue, Edit, Close with its reason, and a comment
  added, edited and deleted. An empty title comes back as the form with the typed text and the reason. A
  drag of a card, from its title or its body, moves it to another column, and "Move to" in its menu does the
  same with the keyboard alone. Done asks for the reason first, and Cancel writes nothing. An issue with an
  open blocker does not move to Ready, and the notice names the blocker. A `taskmgr update` during a drag
  does not end it, and shows after the drop. An answer that comes while a menu is open waits for the menu,
  also for more than the 60 s of the request timeout of htmx. A
  launcher button starts the configured program, so point `shell-command` in
  `$scratch/config/taskmgr-ui/config.yaml` at a script that writes a file.
- **Agents in the web interface** — with a fake `revier` as under Live agents, that also takes an agent
  off its list on `agent close` and adds one on `agent new --resume`. The card of a linked issue says
  `agent running`, the issue page lists the agent, and Agents has it under `Linked`; a new status in the
  `list` of the fake shows after about 3 s, with no reload. `Bring to front`, `Resume` and `Close` each
  show a notice and a call in the log of the fake; `Unlink` removes the label and calls no `revier`.
  `Close` of a running agent asks first, with the focus on `Cancel`. After `Cancel`, a `Close` of an
  idle agent closes that one and shows no question. The store switch of the web page
  shows the agents of the other project only.
- **Agent panel in the web interface** — with the same fake, whose `agent prompt`, `agent wait` and
  `agent read` answer as under Agent window. Let its `agent wait` take a few seconds, or the states
  between are gone too soon.
  - `Agent` in the head opens the panel on every page of the store, with the context of that page; `Ask the
    agent` in the menu of a card or a row, and `Conversation` on Agents, open it on that issue and that agent.
  - A question and `Enter` start an agent: the answer shows as Markdown with no reload and no JSON line. A
    second question calls `revier agent prompt`, and not `agent new`.
  - With the panel open at 1000 and 1280 px, a click on each control of the head, the board and the issue
    page works, and a drop on Done asks for the reason. At 400 and 900 px the panel begins below the head
    and `Hide` gives the page back. No page scrolls sideways. At 683x310 px on `/stores`, the form of the panel
    scrolls to `Send`, two lines of the conversation stay, and `Hide` stays in view.
  - `New`, `Sessions`, `Terminal` and `Close agent` make the `revier` calls that the agent window makes. A
    click on `/review` only fills the field.
  - The unsent text, a removed chip and the switch are still there after a change of page. The page of
    another issue shows `This page: <id> <title>` with `Ask about it`. A removed issue chip comes back
    with `Ask the agent` on that issue.
  - `Agent` on `/agents?agent=none` leaves the notice `That agent is not listed any more.`, and an open panel
    stays with its text.
  - `Hide` during a turn: the answer leaves a notice, and its `Open` shows the conversation. With the panel
    open on it there is no notice.
  - With an `agent prompt` that exits 1, a question to an idle agent is in the field again, beside its `Not
    sent` note. With an `agent read` that answers at once, `Conversation` on an agent that the app did not
    prompt shows its last message with no reload.
  - Stop the app during a turn and start it again on the same `--port` and `XDG_STATE_HOME`. The issue then
    opens with the answer, and with no "No answer" line.
  - A text selected with the mouse in a description, a comment, a preview or an answer opens a menu. `Ask
    the agent` adds a `selection` chip, `Search the store` opens the results, and `Quote in a comment` fills
    the comment field of the issue page, or a dialog elsewhere. After `Esc`, a click on
    `Reload` does not bring the menu back, although the text is still selected.

## Behaviours that need a large store

These three need a store large enough to page, and the first needs a live resize: tui-drive's
`resize <cols> <rows>`.

### Closed-limit scales with terminal height

**Proves:** `sectionItemCapacity()` scales with the height the mode receives (`uiboard.ContentRows`:
the height less the two head lines and the two column borders, floored at 1, and `20` before the
first `WindowSizeMsg`), and the reload key re-reads it. An auto refresh keeps the depth already loaded.

Seed a store with more than 200 closed issues and launch with `--debug`. The mode receives the
terminal height minus the two rows of the screen margin and four rows of shell chrome, so at a
terminal of `H` rows Done loads `H-10` issues: 30 at height 40. The header reads `M`, the true
closed total, whatever is loaded. Focus Done and press `down` until the log records the first
`dispatching load-more for Done column`: it fires once fewer than `loadMoreThreshold` loaded rows
remain from the selection, on the 27th issue at height 40. Keep the app running, resize to 200 rows, press `alt+r` and walk
again: the first dispatch comes on the 187th issue, and the header still reads `M`.

An early dispatch after the resize means `loadDashboardCmd` is not passing `sectionItemCapacity()` into
`DashboardOptions.ClosedLimit` in `internal/mode/board/model.go`, or `applyWorkspaceSizeToBrowseModes`
in `internal/app/render.go` never gave the board the new size. A header equal to the loaded count
means `ClosedTotal` is computed after the limit slice instead of before.

### The selection bar follows the selection

**Proves:** the scroll window keeps the selected row on screen when it clips the list.

Seed more than 22 ready issues, open at height 25, focus the Ready column and press `down` twenty times.
The `▌` selection bar must still be on screen, on both lines of its row, the header must read the
column's total, and the bottom border `N earlier · K more`. Repeat in the
detail Dependencies pane (press Left to focus it) on an issue with more than 12 relations.

A lost bar means `scroll.EnsureVisible` is not called from `moveRow` in
`internal/mode/board/model.go`, or from `moveRelatedSelection` in
`internal/mode/detail/model.go`. The detail panes count what they do not show on the bottom border,
as a column does. A plain bottom border on a clipped column or pane means `styles.ExtentNote`
(`internal/ui/styles/extent.go`) never fired. A Dependencies header that does not read the total of
relations points at `dependenciesBox` in `internal/ui/detail/details.go`.

### Done-column pagination

**Proves:** scrolling past the loaded slice pages in more, once per crossing.

Seed roughly 89 closed issues and open at 30 rows or fewer. Launch with `--debug` — the load-more
records are DEBUG level and reach the persistent log only under that flag
([MONITORING.md](MONITORING.md)). Focus Done and hold `down`: the header stays `M`, the bottom
border's `K more` falls by one a row (the pages not loaded yet count as more), the selection bar
stays visible, and the run logs one `dispatching load-more for Done column` per threshold crossing
— any `load-more suppressed` beside it is the double-load guard doing its job. Press `alt+r`: the
selection returns to the top and the border reads `K more` alone again.

An auto refresh reads Done to the depth already loaded. When the selected issue is not in those rows
— closes by another process pushed it down — the refresh reads up to `anchorSearchPageLimit` further
pages and puts the cursor back on it. To drive it: page Done down, stop on a row within a few rows
of the loaded end without moving, and close that many issues or more with the `taskmgr` CLI. The
selected ID stays the same. An issue that is in none of those pages leaves the cursor on its row
index.

At the last issue the bottom border reads `N earlier` alone.

No load-more record while the walk crosses the loaded end means the `maybeLoadMoreClosed` threshold or the `loadMoreClosedCmd` offset wiring; `alt+r` not resetting means the
`doneLoadedCount` reset path, repeated loads per crossing mean the `doneLoadInFlight` guard, and a
cursor on another issue after a refresh means `startAnchorSearch` or `continueAnchorSearch` — all in
`internal/mode/board/model.go`.

# Running

How an agent launches and drives `taskmgr-ui` by hand to reproduce a bug or verify a change. Call the
Skill tool with `tui-dev:tui-drive` to start, drive, read, screenshot and record it; it takes the
app's facts from [Launch contract for tui-drive](#launch-contract-for-tui-drive). The PTY harness in
[Drive it without a terminal](#drive-it-without-a-terminal) is the scripted capture, with JSON
output.

For the automated suites and the gates see [TESTING.md](TESTING.md); for reading what a run already
did see [MONITORING.md](MONITORING.md).

## Launch

```bash
mise run taskmgr-ui                                  # build + run against this project's own store
go build -o /tmp/taskmgr-ui ./cmd/taskmgr-ui         # a throwaway binary to drive elsewhere
```

`taskmgr-ui` is TUI-first: it takes over the terminal with the alt screen, so **raw stdout capture
proves nothing about what rendered.** Capture the screen, not the stream.

## Seed a throwaway store

```bash
repoPath="$(mktemp -d)"
( cd "$repoPath" && taskmgr init --prefix demo )
```

Add the issues the run needs. `taskmgr create --json` prints the new ID, which is what a later
`update` or `close` references; `taskmgr` is the default backend, so no `--repo` flag is needed.

```bash
cd "$repoPath"

# N ready issues
for i in $(seq 1 25); do taskmgr create --title "Ready work $i" >/dev/null; done

# one in progress — create sets status open, update moves it
id="$(taskmgr create --title "Active work" --json | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')"
taskmgr update "$id" --status in_progress

# N closed — closing is what puts an issue in the Done column
for i in $(seq 1 240); do
  cid="$(taskmgr create --title "Finished work $i" --json | python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])')"
  taskmgr close "$cid" >/dev/null
done
```

Seeding 240 closed issues takes a couple of minutes. The runbooks below say which counts they need.

## Launch contract for tui-drive

`<tt>`, `<session>` and `<scratch>` are the wrapper, session and scratch directory the
`tui-dev:tui-drive` skill names.

- **Build:** `go build -buildvcs=false -o <scratch>/bin/taskmgr-ui ./cmd/taskmgr-ui`.
- **Store:** `repoPath=<scratch>/store; mkdir -p "$repoPath"`, then seed it as above — not in
  `mktemp -d`: the sandbox hides `/tmp` and makes every path outside a `--writable` directory
  read-only.
- **Fake `revier`:** `mkdir -p <scratch>/fakebin`, write it to `<scratch>/fakebin/revier` and
  `chmod +x` it, or the app runs the real one from `PATH` (Live agents, under
  [What to check in a manual run](#what-to-check-in-a-manual-run)); for a run with no agent its
  `list` prints `[]`. The app sees only the variables passed with `--env`: a fake that reads one, as
  `fakeRevier` reads `REVIER_PROJECT_PATH` and `REVIER_LOG`, needs it there.
- **Start:**

  ```bash
  <tt> --writable <scratch> --session <session> run --cols 120 --rows 40 --cwd <scratch>/store \
    --env PATH=<scratch>/fakebin:$PATH --env XDG_STATE_HOME=<scratch>/state \
    -- <scratch>/bin/taskmgr-ui
  ```

  Add `--debug` after the binary for a runbook that reads DEBUG records.
- **Ready text:** `Ready`, then wait for `░` to be gone — the loading skeleton draws the column
  titles before the store has loaded, with rows of `░`.
- **Size:** 120x40; `--cols 200` for any flow that touches Done ([Gotchas](#gotchas)).
- **Network and sandbox:** no network; the default sandbox.
- **Home:** the sandbox gives the app its own home and config directory, under
  `~/.cache/tui-dev/<session id>/`. The config screen writes `config/taskmgr-ui/config.yaml` there,
  not your `~/.config/taskmgr-ui/config.yaml`, and the store picker lists no central stores. The log lands
  under `<scratch>/state/taskmgr-ui/` ([MONITORING.md](MONITORING.md)).

## Drive it without a terminal

`scripts/capture_taskmgr_ui_screen.py` runs the binary under a PTY and returns the rendered screen,
which is how a run becomes agent-visible proof. It needs `pyte`:

```bash
python3 -m pip install --user pyte
```

Drive it with `--step` instructions rather than a delay chain — a wait settles on what is on screen,
a sleep guesses:

| Step | Waits for |
|---|---|
| `send-key:<KEY>` | nothing; sends the key: a single character, `CTRL+<letter>`, `ALT+<letter>`, or a name from `keymap` in `feed_keys` — `ENTER`, `ESC`, `TAB`, `DELETE`, `UP`, `PGDOWN`, … |
| `send-paste:<TEXT>` | nothing; sends `TEXT` as a terminal sends a paste, inside the bracketed-paste markers, with each line break as a carriage return. The app receives it as one paste, not as typed keys |
| `send-mouse:<ACTION>:<COL>:<ROW>` | nothing; sends `click`, `move`, `wheel-up`, `wheel-down`, or one part of a drag — `press`, `drag`, `release` — at that cell, counted from 0 as the checkpoint screens are. Two `click` steps in a row are a double click. Fails with `mouse reporting is off` when the app has not asked the terminal for the mouse, as a real terminal would then send nothing |
| `wait-for-text:<TEXT>[:timeout-ms]` | `TEXT` to appear on the rendered screen |
| `wait-for-text-once:<TEXT>[:timeout-ms]` | `TEXT` anywhere in the output stream since this step began — the verb for text already overwritten, such as a toast (they dismiss after 3s) |
| `wait-for-no-text:<TEXT>[:timeout-ms]` | `TEXT` to disappear from the rendered screen |
| `sleep-ms:<MS>` | the clock, as a last resort |
| `checkpoint:<name>` | nothing; records the screen under `<name>` |

```bash
python3 scripts/capture_taskmgr_ui_screen.py \
  --cwd "$repoPath" --width 200 --height 34 --startup-wait 1.2 --timeout 25 \
  --step 'wait-for-text:Ready:3000' \
  --step 'send-key:ENTER' \
  --step 'wait-for-text:Details:3000' \
  --step 'checkpoint:detail-open' \
  --step 'send-key:ESC' \
  --step 'wait-for-text:Board:2000' \
  --step 'send-key:CTRL+C' \
  -- -- /tmp/taskmgr-ui
```

The script writes one JSON object to stdout and exits non-zero on failure — the final screen is
`screen`, each `checkpoint:` lands in `checkpoints[]`, per-step evidence in `steps[]`. Redirect it to
a file; the payload is large.

`--timeout` caps the whole run and defaults to 10s — set it above the sum of your step timeouts, or a
slow store open aborts the flow mid-way and reads as an application failure.

### Prove a mutation actually landed

A rendered screen shows what the app drew, not what it wrote. Bracket the capture with the store:

```bash
issueID="$( (cd "$repoPath" && taskmgr list --json) | python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["id"])' )"
before="$( (cd "$repoPath" && taskmgr show "$issueID" --json) )"
# ... capture run that opens Detail, edits, saves, returns to Board ...
after="$( (cd "$repoPath" && taskmgr show "$issueID" --json) )"
[ "$before" != "$after" ] && echo "changed: true" || echo "changed: false"
```

A save flow must report `changed: true`; drive the same flow out through `ESC` instead of save and it
must report `changed: false`. The `--cwd` store persists between the capture run and the assertion.

## Gotchas

- **`pyte` shows the icons of the `nerd` glyph set as private-use characters.** Capture with the
  default `unicode` set to read the issue tokens in a checkpoint
  ([CONFIGURATION.md](CONFIGURATION.md#runtime-configuration)).
- **The Done column needs a wide terminal.** At `--width 120` only Not Ready, Ready and In Progress
  fit, so a `wait-for-text:Done` never settles. Use `--width 200` for any flow that touches Done.
- **A single character is typed, not run.** On Board, Docs, Agents and the store search `send-key:j` puts
  `j` in the query and narrows the rows. Every action is an `ALT+<letter>` chord or a named key;
  type text one `send-key` per character, and clear it with `ESC` before a step that counts rows.
- **A modal holds the keyboard until it is dismissed.** Keys sent meanwhile are typed into the
  overlay. Send `ESC`, then wait for the overlay to be gone rather than counting keystrokes.
- **From `--width 105` the content is 4 columns narrower than the terminal, and from `--height 27`
  2 rows shorter, at every width; from 101 to 104 columns it is 100 wide, and at 25 and 26 rows 24
  high** ([the screen margin](DESIGN-GUIDE.md#the-screen-margin)). A `send-mouse`
  cell is a terminal cell, margin included: read it off a checkpoint screen. Capture at 100
  columns or fewer to drive a layout at its exact width, and at 24 rows or fewer at its exact
  height.
- **A stripped screen does not show a colour.** Add `--dump-raw` and read the escape codes in the
  `raw` key of the JSON to check a foreground, a background or bold; set `COLORTERM=truecolor`.
  For the 256-colour hover, set `COLORTERM=` and `TERM=xterm-256color`; with `TERM=xterm` the 16
  colours draw no hover band.
- **The issue editor types every key but `CTRL+C`, the help key and `ESC`.** Save with `CTRL+S`,
  then wait for the editor's title to be gone: a key sent before that is typed or, during the
  write, dropped. `ESC` leaves without a save.
- **A capture is plain text.** It holds no colour, no bold and no underline, so it cannot show a
  hover, a selection band or a theme ([TESTING.md](TESTING.md#runtime-ui-verification) has what
  proves a style). tui-drive's `cells` and screenshots show them.
- **During a capture, `--debug` output reaches the persistent log, not stderr** — tail the log
  ([MONITORING.md](MONITORING.md)), never a stderr redirect.
- Capture failures name themselves: `step <index> (...) timed out after <N>ms` is one wait that did
  not settle (read `steps[*].observed_excerpt`), `capture timed out after <Ns>` needs a longer
  `--timeout`, `missing command after --` means the script never got the binary, and
  `ModuleNotFoundError: No module named 'pyte'` means the install step above was skipped.

## What to check in a manual run

- **Surfaces** — board, docs, detail, the store search (`alt+f`), the store picker (`alt+s`) and
  help (`alt+h`) each render and stay readable at your terminal size, inside blank columns above
  100 columns and blank rows above 24 rows.
- **Pointer** — the row, the tab and the menu-bar button under the pointer are each lit, and a
  click on a lit cell does what the key does.
- **Configuration screen** — `alt+c` opens it; `right` on each row redraws the screen in the next
  theme or glyph set, and `esc` returns to a surface drawn in it. Launch with `--config` on an
  existing scratch file, or the run rewrites your own config; afterwards the file holds the new
  value and still has its comments.
- **Filter** — typing on Board and on Docs narrows the rows, marks the matched text and turns the
  header counts into `N of M`; `esc` clears it.
- **Issue editor** — `alt+n`, `alt+u` and `delete` each open it; at 80x24 `tab` reaches every
  field and both buttons, `ctrl+s` saves and the detail shows the new values, and a write the
  store refuses leaves the typed text on screen under the refusal.
- **Comments** — in detail, `right` from Content reaches the comments; `enter` edits the selected
  one, `alt+d` asks before it deletes, and the `add`, `edit` and `delete` buttons do the same on a
  click.
- **External tools** — `alt+v`, `alt+p` and `alt+l` from detail leave the app alive with the
  expected toast. `alt+i` opens the agent dialog, and an intent under `Start new` shows `Starting an agent to …`
  and then `Started <agent name> on <id>`, with the label `agent-session:<session>` on the issue. Drive it
  with a fake `revier` first on `PATH`, such as `fakeRevier` in
  `internal/agent/revier/revier_integration_test.go`: against this project's own store, a real
  one starts a real agent on the issue.
- **Live agents** — the app runs `revier` itself every few seconds, so put a fake `revier` first on
  `PATH` for every run, never the real one: `alt+i` would focus or start a real agent.
  Make its `status` print `project` and `path` lines for the project root and its
  `list --json` print an agent whose `.state.session` wrote a comment on an In
  Progress issue, as `fakeRevier` in `internal/agent/revier/revier_integration_test.go` does. The card
  carries the agent mark, Detail lists the agent under `Agents`. `alt+i`
  opens the agent dialog; its Close and Resume entries run `revier agent close` and
  `revier agent new --resume`, so the fake must answer both. `shift+tab` from Board opens the
  Agents tab: the agent stands under `Linked`, one with no link under `Not linked`, each with
  the `.state.name` the fake gives; `enter`, `alt+x` and `alt+o` act on the selected one.

## Behaviours that need a real terminal

These three cannot be driven under the PTY harness: the first needs a live resize, and all three
need a store large enough to page. Drive them with tui-drive, where `resize <cols> <rows>` is the
live resize.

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

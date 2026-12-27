# Testing Strategy

The testing vocabulary, commands and harness conventions for `taskmgr-ui`. Automated tests are the
primary proof of correctness; a user-facing change also needs the built binary driven, which
[RUNNING.md](RUNNING.md) owns.

## Test Tiers

The repository uses a two-tier model.

### Tier 1 — Unit (`mise run test`, fast, no external processes)

- Fast, deterministic, in-process. A test that shells out to `git`, or that listens on a network
  port, belongs in Tier 2 — the first is why the hygiene scans are tagged.
- Uses a stub `repository.Repository` or the in-process `memory.Repository` for repository-backed assertions.
- Asserts app behavior: model logic, view rendering, key handling.
- Live in `*_test.go` files alongside the package under test (no build tag required).
- Examples: `internal/mode/*/model_test.go`, `internal/ui/*/*_test.go`, `internal/app/model_test.go`.

### Tier 2 — Integration (`mise run test:integration`, `//go:build integration`)

- Tagged with `//go:build integration`, so `mise run test` leaves them out. `mise run test:integration` runs them, and the `test:coverage` gate of `ci` runs that task.
- These exercise real OS-level seams (for example launcher subprocess execution, or a listener on a network port) that a synchronous fake cannot reach.
- No external tracker binary is required: the repository backend is the in-process task-manager SDK, and integration tests construct their stores directly.
- Example: `internal/launcher/process_runner_integration_test.go`.

### Backend behavior tests

- `internal/repository/taskmgr/repository_test.go` asserts the active backend directly: dashboard
  sections, search, mutation effects, write-path error codes, time-field semantics, catalogs and
  context cancellation. `internal/repository/conformance_test.go` asserts parity with
  `memory.Repository`. Both stay untagged.
- `internal/repository/memory/repository_test.go` covers the in-repo fixture backend.

## Where Does My New Test Go?

| What the test asserts | Where it goes | Tool |
|---|---|---|
| App behavior given any repository state (model logic, view rendering, key handling) | Tier 1 — unit | hand-rolled stub `repository.Repository` or `memory.New()` seeded via `Seed` / `SeedComments` / `SeedClosed` / `SeedCatalogs` |
| `taskmgr` backend semantics (reads, mutations, write-path error mapping) | `internal/repository/taskmgr/repository_test.go` | a real `tasks.Store` via `tasks.Init(t.TempDir(), ...)` wrapped by `taskmgr.New` |
| A state rule of the web pages (`internal/web/static/rules.js`) | Tier 1 — unit, `internal/web/rules_test.go` | the steps of `ruleCases`, which runs the script in goja, with no browser. What `app.js` does is checked in a browser ([RUNNING.md](RUNNING.md#web-launch-contract)) |
| Files the code reads or writes | Tier 1 — unit | real files under `t.TempDir()` |
| A real OS seam: a subprocess or a listener on a network port, loopback too | Tier 2 — a `//go:build integration` test | the real process or port, run under `mise run test:integration` |

- Build a `memory.Repository` with `memory.New(...)`; use `WithClock` / `WithIDGenerator` for
  deterministic timestamps and IDs.
- A package whose tests assert a drawn time sets `time.Local` to a fixed zone other than UTC in its
  `TestMain` (`internal/web/main_test.go`), so the time is the same on every machine and a missing
  conversion fails.
- Keep seeded data small and focused so each test states one intent clearly.

Decision rule: if the test does not touch a real OS seam, such as a subprocess or a network listener, and costs <100ms, it is a unit test; otherwise tag it `integration`. Files under `t.TempDir()` are a unit seam, not an OS seam, and so is the in-process task-manager SDK store built there via `tasks.Init(t.TempDir(), ...)` — so the backend behavior and conformance tests that use it stay untagged.

## Commands

```bash
mise run test                # unit tests only (fast, no external deps)
mise run test:integration    # unit + integration tests; writes coverage.out
mise run test:all            # unit + integration tests
mise run test:verbose        # unit tests with -v
mise run test:coverage       # test:integration, then the coverage threshold
mise run test:coverage:report # per-file coverage, least covered first; no threshold, gates nothing
mise run test:coverage:uncovered # the line ranges no test executes; no threshold, gates nothing
mise run quality             # the merge gate, and exactly what the linux CI job runs; ci is its alias
mise run quality:fast        # ~15s pre-commit subset of quality
```

Run `mise tasks` to see the full list.

Package-scoped `go test` runs without the race detector — the gates add `-race`. To reproduce a gate
race locally use `CGO_ENABLED=1 go test -race ./internal/<pkg>`; the repo default is
`CGO_ENABLED=0`, which makes a bare `-race` fail.

Harness-focused runs (package-scoped):

```bash
go test ./internal/testing/... -v
go test ./internal/repository/taskmgr/... -v
```

## When to Run Which Gate

- **Per-commit / pre-push (local dev):** `mise run quality:fast` is sufficient.
- **End-of-change validation (closing an epic, acceptance review, before declaring "done"):** `mise run quality` is required: `quality:fast` leaves out the integration tests, which exercise real OS seams invisible to the unit suite, and most other checks of the gate. `quality:fast` is not a substitute.

## Render-regression guards

Three packages guard the artifacts a passing state assertion still ships — frame stacking, doubled
column headers, and log output bleeding into a rendered frame:

| Package | Guards against |
|---|---|
| `internal/mode/board/render_regression_test.go` | frame stacking on the board — asserts the border count per rendered frame |
| `internal/logging/render_regression_test.go` | log output bleeding into a rendered frame |
| `internal/app/render_regression_test.go` | doubled column headers and frame stacking at app-composition level |

A failure in any of them is a release blocker: it means a visible artifact, not a style preference.
So is a failure in the `internal/repository/taskmgr` behavior tests — wrong counts, order or search
results reach the screen as wrong numbers.

A test that prints a `t.Logf` diagnostic and still ends in PASS is advisory. Read the message and
judge whether to follow up; do not hold a release for it.

## Runtime UI verification

A change to user-visible behavior — layout, navigation, search, startup shell, the issue editor and
launcher flows — needs more than a green suite.

**First, the fast deterministic loop.** These are unit tests, no build tag, and they are the default
quick proof while implementing:

```bash
go test ./internal/testing/ui ./internal/mode/search ./internal/app -run 'TestAssertionHelpersCoverStartupErrorsAndActions|TestEveryEditSearchesTheStoreForTheQuery|TestModelReusableBoardDetailScenarioCoversScrollAndBack|TestQueriesSurviveTabSwitchDetailRoundTripAndAutoRefresh|TestModelStartupBoardLayoutSanityAndNoRuntimeErrors' -v
```

**Then the real app.** A user-facing change is not verified until it has been driven in the built
binary. [RUNNING.md](RUNNING.md) owns launching and driving it, and what to check; run it and state
pass or fail yourself rather than asking the operator to validate basics.

**A style is proved by a test.** A change to a colour role or a weight — a hover, a selection, a
theme — is proved by a test that renders under `testui.ForceTrueColor` and asserts the style. A
look at it in the built binary is optional.

### Process-level capture policy

Process-level capture stays manual — the in-process fixtures plus the built-binary run cover the
risk. Automate one only for a bug class that cannot be proven in-process, and only with a readiness
signal, a hard timeout, and guaranteed child-process cleanup.

## Bubble Tea UI Testing Strategy (default)

Default repository strategy for Bubble Tea surfaces:

1. **`teatest` program-driven tests** for real Bubble Tea runtime behavior (message flow, keyboard input, program wiring).
2. **Golden output verification** for `View()` rendering stability.
3. **Model/message-driven state-machine tests** where behavior needs direct state verification in addition to rendered output.

Shared helpers live under `internal/testing/ui`:

- `NewTestModel`: starts `teatest` with deterministic terminal size.
- `NewTestModelWithSize`: starts `teatest` at explicit terminal width/height. A test that needs
  another size than the default passes it here and never sends the running program a
  `tea.WindowSizeMsg` (`tm.Send`): Bubble Tea sends the initial size from inside `Run`, so it can
  arrive after the sent one and win.
- `AssertMatchesGoldenNormalized`: **the default.** Compares with trailing-space normalization, colour codes kept.
- `AssertMatchesGoldenStripANSI`: same, with colour escapes removed. Use only where the golden pins column geometry and colour would be noise.
- `Plain`: removes the colour escapes from a string, for an assertion on the text alone. Use `ansi.Strip`
  only where a test must remove other escape sequences too.
- `WaitForOutputContainsAll`: waits for real runtime output containing required UI snippets before assertions.

Flow helpers (`internal/testing/ui/scenarios.go`): `ApplyKeySequence` with `OpenDetailKeys` /
`DetailBackKeys` / `DetailScrollKeys`, and
`DrainCmd` to run a `tea.Cmd` to completion with nested `tea.BatchMsg` values flattened. Draining is
not always what you want: an open modal schedules a repeating tick, so step those flows by hand.
`OpenedIssueID` reads the issue whose Detail a command asks the shell to open.

Build a key in a test with `Press`, `Runes` or `Paste` (`internal/testing/ui/keys.go`),
never a `tea.KeyPressMsg{...}` literal. `Press` takes the key's name as a keybinding writes it —
`"enter"`, `"shift+tab"`, `"alt+x"`, `"space"` — and panics on an unknown one. Pass the result on;
do not read its fields. The key type changes shape between Bubble Tea majors, and then only
`keys.go` changes. Build a mouse event the same way, with `Click`, `Release`, `Move`, `Drag` or
`Wheel` (`internal/testing/ui/mouse.go`); `Offset` moves one by a number of cells. A test of a mode
takes the `mode.MouseMsg` on a drawn text from `MouseAt`, in the same file.

Screen assertions (`internal/testing/ui/assertions.go`): `AssertContainsAll`,
`AssertStartupBoardLayoutSanity`, `AssertNoObviousRuntimeErrorPanels`, `AssertActionRequest`.

Size, cells and colour in an `internal/app` test:

- Size the model with `m.setTerminalSize(tea.WindowSizeMsg{...})` or by sending the message.
  `m.width` and `m.height` are the screen inside the margin
  ([DESIGN-GUIDE.md](DESIGN-GUIDE.md#the-screen-margin)); set them directly only to measure one
  renderer at a screen width.
- Read what a model draws with `testui.View(m)`, and a renderer's string through
  `testui.Downsample`. Lip Gloss draws every colour in true colour and leaves the downsample to the
  program's output, which a test that reads a view directly skips; both helpers render for the
  test's profile. Read `m.View().Content` only to assert on the raw escapes.
- Send a cell found with `testui.FindCell(t, testui.View(m), ...)` as it is: it is a terminal
  cell. Pass a cell counted on `m.screen()` or on one header line through `onScreen`
  (`internal/app/mouse_test.go`), which adds the margin.
- Assert a foreground, a background or bold on the escape codes, under `testui.ForceTrueColor`.
  A stripped golden passes with the wrong colour. `testui.DrawnIn` gives a text as it is drawn in a
  foreground. `testui.SGRBefore` gives the last code before a text on a line,
  `testui.LineOf` that line, and `testui.Foreground` the code of a colour role to compare with.
- Set the render profile with `testui.ForceTrueColor` or `testui.UseColorProfile`. Without one the
  suite renders for `colorprofile.NoTTY`, which strips every SGR sequence, bold and reverse too.
  `colorprofile.ASCII` is a terminal without colour: it keeps bold, underline and reverse and
  drops every colour, as the program does under `NO_COLOR`.
  The hover roles are chosen by the profile passed to `styles.Apply`, so a test of a 256- or a
  16-colour terminal passes that profile to both, as
  `applyOnEveryTerminal` does (`internal/ui/styles/row_highlight_test.go`). A test that
  changes the styles calls `styletest.RestoreInitial` (`internal/testing/styletest`) first, also
  one that changes them through a run of the program or the configuration screen. The
  tests inside `internal/ui/styles` restore the styles themselves, because `styletest` imports that
  package.

Golden file convention:

- Store golden files under the tested package's `testdata/` directory.
- Keep one scenario per golden for readable diffs.
- Name a golden that pins a specific terminal width with a `_w<width>` suffix (e.g. `board_columns_w120.golden`). Width decides which layout branch the snapshot exercises and is the one attribute a reader cannot recover without opening the test. In `internal/app` the suffix is the terminal width: the content is 100 columns from `_w100` to `_w104` and 4 columns narrower than the suffix above that ([DESIGN-GUIDE.md](DESIGN-GUIDE.md#the-screen-margin)).
- When the width comes from a layout constant rather than a literal, use a symbolic suffix — `_w3col`, `_w2col`, `_w3col_less1` — so the filename cannot go stale if the constant moves.

### Regenerating goldens

```bash
TASKMGR_UI_UPDATE_GOLDEN=1 go test ./internal/...   # rewrite every golden from current output
```

Every assertion helper above regenerates with exactly the bytes it then compares, so a regeneration run against unchanged code produces **no** diff — if `git status` shows a golden after one, the rendering really changed. Review that diff; do not commit it blind.

Goldens are stored with no trailing newline (that is what the normalizing helpers emit). Do not add one.
A golden pins the row count: a newline at its end is a blank last row of the screen, and stays.

Use one idiom per package and prefer the shared helpers: three packages once carried their own regeneration wrappers writing three different byte streams, so which directory you were in decided what got committed.

### Dashboard UX verification workflow (required for redesign work)

Dashboard UX changes must prove real layout behavior, not only internal model state.

Required checks:

1. Run parameterized board layout goldens at representative widths (minimum 80/120/180 columns).
2. Include at least one realistic full-board capture using seeded `memory` fixture data when practical.
3. Include a board → detail → board runtime round-trip test that verifies rendered layout/focus behavior after returning.
4. Add at least one density/chrome assertion to prevent regressions that technically pass state checks but degrade visible issue density.
5. Drive the built app against a seeded board ([RUNNING.md](RUNNING.md)).

Example focused runs:

```bash
go test ./internal/mode/board -run TestBoardModeDashboardLayoutGoldensAcrossWidths -v
go test ./internal/app -run 'TestModelFixtureShapedBoardCaptureGolden|TestModelStartupBoardLayoutSanityAndNoRuntimeErrors' -v
```

### Controller-async contract tests

Add one to `TestSearchControllerAsyncContracts` whenever a bug's root cause is a key
arriving while a prior async Cmd is still in flight. Drive the controller against
`fakes.DelayingRepository` (`internal/testing/fakes/delaying.go`); it wraps any
`repository.Repository`, so the pattern carries to detail-mode follow-ups.

Give each outcome [DESIGN-GUIDE.md](DESIGN-GUIDE.md) names for such a key its own case — the
result, the empty result, the failed result. An outcome with no case has a guard no test holds.

The store search waits a pause after an edit. Tests run with a pause of zero: `newModel` in the
search package sets the `pause` field, and `mustNewModel` and `mustNewModelWithOptions` in
`internal/app` call `Model.SetEditPause`. The Agents tab waits a pause before it reads the last
message of an agent, and the same two call its `Model.SetReadPause`; `newPaneTab` in the agents
package sets the `pause` field. A shell test that needs a pause of zero after a store switch sets it
again, because `bindStore` builds a new search and a new Agents tab.

The ordinary harness cannot see these races: `ApplyControllerKeySequence` drains
every Cmd before the next key arrives, so `m.loading` is always `false` by the time
the next message is processed.

### Exceptions

If a surface is not practical for teatest+golden (for example, highly volatile ANSI animation timing), document the exception in the package test file and use the narrowest deterministic alternative (typically message/state assertions).

## Shared fake seams

A launcher and a subprocess are the only external things you may fake: `FakeLauncher`,
`FakeProcessRunner` (`internal/testing/fakes`). Each returns what you configure and records its
calls. A test that touches a launcher or a subprocess is required to use them.

The central store registry is the one more: an app or picker test takes `FakeStoreCatalog`, because
the real catalog reads and writes the registry of whoever runs the suite. The SDK implementation
itself is tested against a real registry in `internal/storecatalog/taskmgr`, under a
`TASKMGR_HOME` of the test's own.

A test that starts the web server gives it a login directory of its own: `newHarness`
(`internal/web/harness_test.go`) takes a `t.TempDir()`, and a test that runs the program sets
`XDG_STATE_HOME` (`newSandbox`, `cmd/taskmgr-ui/web_integration_test.go`). The default is the login of
whoever runs the suite.

An agent host is one more: a test that polls, starts, prompts or focuses an agent takes
`FakeAgentHost` (`internal/testing/fakes/agent_host.go`), because the real revier starts and
focuses real agents. `Services.AgentSessions` is the directory of the kept agent conversations;
empty keeps none, and a test that keeps them points it at `t.TempDir()`. The exec path of `revier.NewHost` is Tier 2: `internal/agent/revier/revier_integration_test.go`
puts a fake `revier` script first on `PATH`.

The system clipboard is the last: a shell test replaces `Model.copyText` to read the text a
selection or the copy key sends. The real one is `tea.SetClipboard`, whose message only a running
program writes to the terminal.

- Failure-path tests wrap any `repository.Repository` in `fakes.NewErrorInjecting`
  (`internal/testing/fakes/error_injecting.go`); do not hand-roll an error-returning stub.
- A controller test that needs to seed fixtures *and* inspect calls takes
  `fakes.NewTracked()` (`internal/testing/fakes/tracked.go`): a `memory.Repository` to seed through
  `Memory`, wrapped by the recorder. Do not rebuild that pair per package.
- `fakes.Call` carries the operation's typed `Args`, its `IssueID` and, for a comment write, its
  `CommentID`, so assert on what a call received
  through `CallsFor` rather than writing a stub to capture arguments.

# Configuration

The runtime config model, keybinding resolution, and the launcher interpolation
surface — what a `config.yaml` may say and how it is resolved. Two different
files are in play: taskmgr-ui's own config, and the store's, which the SDK reads
and which can refuse the app's writes.

## Runtime configuration

Configuration lives in `internal/config` and is loaded once at startup via
`config.LoadWithOptions(...)` (the startup path used by `cmd/taskmgr-ui/main.go`;
`config.Load()` is the simpler no-options variant). The running app does not load the file
again, but the settings page of the web interface shows the theme and the glyph set the file holds
(`Services.ReadUIConfig`). The app writes the file from
[the configuration screen and that page](#the-configuration-screen-writes-the-file).

Config path resolution, in order:

- `--config <path>` when given — the file must exist, or startup fails with
  `config path %q does not exist`.
- Otherwise `<os.UserConfigDir()>/taskmgr-ui/config.yaml`, which may be absent. On Linux
  this is typically `~/.config/taskmgr-ui/config.yaml`.

Load semantics:

- A missing config file at the **default** path is allowed; taskmgr-ui starts with defaults.
- An empty or comment-only file sets nothing: taskmgr-ui starts with defaults, at any path.
- Explicit config file values override environment-driven defaults.
- Unknown YAML keys are ignored and surfaced as startup warnings.
- Invalid YAML, a file with more than one YAML document, unreadable existing config files,
  invalid values, and duplicate launcher actions fail startup.

The model is intentionally small and only covers app-shell concerns:

- `Launcher.Definitions`
  - Defaults to three built-in launcher actions:
    - `nvim` → launches `nvim` with a read-only issue context buffer. The issue fields
      reach it through `env` as `TASKMGR_UI_ISSUE_*` and the Ex commands read them back
      as `$VAR`; a `+cmd` argument is an Ex command line, so a placeholder there would be
      executable text.
    - `opencode` → launches `opencode run` with issue metadata args/env.
    - `shell-command` → launches `sh -lc` with a simple formatted issue-context
      print command.
  - Each definition supports these YAML keys:
    - `action` (required unique action key)
    - `command` (required executable/template string)
    - `args` (optional argv templates)
    - `env` (optional `KEY=value` templates)
    - `workdir` (optional working-directory template; defaults to project root)
  - YAML launcher overrides merge by `action`:
    - matching built-ins are replaced field-by-field from the provided override
    - new action names are appended
    - unspecified built-ins remain available
    - `args` and `env` follow nil-sentinel semantics: omitting the key in YAML
      leaves the field nil in the override struct, so the built-in value is
      preserved; writing `args: []` produces a non-nil empty slice that
      **replaces** the built-in args (use this to explicitly clear defaults)
  - The built-in `agent` launcher was removed: agents start from `agent.intents`. An override of
    action `agent` without a `command` fails startup and `--check-config` with an error that says
    so; delete the override and move its prompt to an intent.
  - Only the three built-in action names can be launched — there is no keybinding
    action for any other. Startup warns by name for a definition nothing can
    start; override a built-in instead of appending a new action.
- `Agent.Intents`
  - The slash commands `/<name>` of the agent window, in list order: the window's only
    commands; its own actions are buttons. `launch_agent` opens the window on Board, Docs, the
    Agents tab, the store search and Detail, with a store open; the `agent` button of the Detail
    ID line opens it too.
  - An intent sends its `prompt` to the agent of the conversation through the agent host: the
    first prompt starts an agent without the focus, a later one goes to the same agent. The
    words typed after the command are appended to the prompt. The placeholders name the
    selected issue, and stay unfilled with no issue on screen. The command may change the
    issues: it labels every open issue of the window's context `agent-session:<session>`, not
    only the selected one, and it is off on a closed issue.
  - Defaults to `implement`, `review` and `groom`. `implement` and `review` are each a short
    prompt that names `{{issue.id}}`. `groom` works on every issue of the context: it finds
    duplicates, splits an issue that holds two changes, and sharpens the acceptance criteria.
  - Each intent has a `name` (required, unique, one word of `a-z`, `0-9` and `-`) and a `prompt` (required, one
    line: revier submits a prompt as one line). Startup and `--check-config` refuse any other
    name. The prompt takes the
    [launcher placeholders](#launcher-interpolationcontext-surface), and it is text, never a
    command line.
  - YAML intents merge by `name`: a matching default takes the file's `prompt`, a new name is
    appended, and a default the file does not name stays.
- `UI.ShowModeSwitcherHelp`
  - Defaults to `true`.
  - Controls whether the shell renders the key legend on its last line.
- `UI.Theme`
  - Defaults to `catppuccin-mocha`. The others are `catppuccin-macchiato`, `catppuccin-frappe`
    and `catppuccin-latte`, the one light theme.
  - The theme does not follow the terminal background: set `catppuccin-latte` on a light terminal.
- `UI.Glyphs`
  - Defaults to `unicode`, which spells an issue's type, priority and status as letters.
  - `nerd` draws the three as icons and needs a [Nerd Font](https://www.nerdfonts.com/); without
    one they show as boxes.
  - `ascii` is for a terminal whose font is not yours.
- An unknown theme or glyph set fails startup, and `--check-config`, with the valid names.
  `theme.Validate` (`internal/theme/theme.go`) owns both lists.
- Both change while the app runs, on the configuration screen (`open_config`) and on the page
  `/settings` of the web interface, which write the new value to this file.

Example config:

```yaml
launcher:
  definitions:
    - action: opencode
      command: opencode-dev
      args:
        - run
        - --issue
        - "{{issue.id}}"
    - action: shell-command
      command: sh
      args:
        - -lc
        - 'printf "issue=%s\n" "$0"'
        - "{{issue.id}}"

agent:
  intents:
    - name: plan
      prompt: "Plan taskmgr issue {{issue.id}} and write the plan as a comment on it."

ui:
  show_mode_switcher_help: false
  theme: catppuccin-latte
  glyphs: unicode

keybindings:
  shell:
    quit: [ctrl+q]
    toggle_help: [f1]
    open_search: [ctrl+f]
  board:
    move_up: [ctrl+p]
    move_down: [ctrl+n]
  detail:
    scroll_down: [ctrl+d]
    scroll_up: [ctrl+b]
  modal:
    enter: [space]
    escape: [q]
```

## The configuration screen writes the file

The `open_config` shell action opens a screen whose section Appearance has two rows, which step
`UI.Theme` and `UI.Glyphs` through `theme.Names()` and `theme.GlyphSets()`. Each step is one
`Model.applyConfigChange` (`internal/app/config_screen.go`), in this order:
`Services.WriteUIConfig`, which checks the name and calls `config.Set`, `styles.Apply`, then
`Services.Config.UI`.

The page `/settings` of the web interface writes through `Services.WriteUIConfig` too
(`Server.serveSaveSetting`, `internal/web/settings.go`). A theme then changes every open web page. In
`--ui=both` each interface keeps the theme it draws with: a value set in one shows in the other after
the next start.

- The file comes before the apply. A write that fails changes nothing on screen, raises the toast
  `Config not changed:` with the error, and logs one record ([MONITORING.md](MONITORING.md)).
- The file written is `Result.Path`, the path the loader resolved: the `--config` file, or the
  default path. A default file that does not exist is created, with its directory.
- The value is written also when the app holds it already: the file can hold another one, from the
  other interface or from another process.
- Only the key that changed is written, as `ui.theme` or `ui.glyphs`. Every other value the app
  holds stays the one of startup: an edit made by hand while the app runs takes effect at the
  next start.

`config.Set(path, section, key, value)` (`internal/config/set.go`) edits the file as text, at the
position the YAML parser reports, and keeps every other byte: comments, key order, blank lines,
indentation and CRLF line ends.

- An existing value is replaced in place, in block or flow style. The new value is quoted only
  when YAML needs it, so the quotes of an old value go.
- A missing key becomes a line after the last entry of its section, at the indentation of that
  entry. A missing section is added at the end of the file; so is the first section of an empty,
  comment-only or missing file.
- The new text must pass the loader's own decode and validation, and must decode to the old
  document with only that key changed, before it is written.
- A shape it cannot edit is refused with `config "<path>": cannot set ui.theme: <reason>; change
  it by hand`, and the file is untouched: a section that is not a plain mapping, a missing key in
  a flow-style section, a missing section in a flow-style file, a value that is an alias, a
  mapping, a block scalar or longer than one line, a value with an anchor or a tag, a key written
  twice, a file with more than one YAML document, and a file the loader rejects as it stands.
- The write is whole or nothing: a temp file in the same directory, synced, then a rename. An
  existing file keeps its mode, and a symlinked config stays a link, with its target written. A
  link whose target is missing is replaced by a regular file.
- A file the operator cannot write is refused with the permission error, although the rename
  needs the directory only: `chmod a-w` on the config file holds against the screen.

## The store's own config

The resolved store's `.tasks/config.yaml` and the per-user `~/.taskmgr/config.yaml`
belong to task-manager, not to taskmgr-ui. The SDK reads both on every command, so
a fault in either reaches the operator as a refused write in the UI.

### The withdrawn `hooks:` key

SDK v0.9.0 withdrew `hooks:`. A config no longer declares hooks inline; it lists
under `use:` the packages it takes them from.

A file still carrying a `hooks:` block is recorded as a config **defect**, and a
defect fails every mutation while leaving reads intact. The board, detail and
search render normally and every write is refused — the app looks healthy and is
read-only. A close leaves the issue editor open with the refusal above the form:

```
close issue: unknown: <store>/.tasks/config.yaml: the `hooks:` key was withdrawn: …
```

Run `taskmgr package list` for the full text: a defect prints as a broken
row naming the key and the file it is in. The editor cuts the refusal after 4 lines
(`maxErrorLines`, `internal/ui/issueedit/issueedit.go`).

Migrate by moving each hook entry into a package directory, adding it with
`taskmgr package add`, then deleting the `hooks:` block from the file.

## Keybindings

Keybindings are resolved once at startup from the `keybindings` section.

- Supported contexts: `shell`, `board`, `detail`, `modal`
- Overrides merge per action; you only need to specify actions you want to change
- Unknown actions and unknown contexts are dropped with a startup warning, not a failure.
  Invalid key names, an empty key list for an action, and two actions bound to the same key
  in one context fail startup.
- **A printable key is refused outside `modal`.** A key that is one printable character, or
  `space`, fails startup and `--check-config` in `shell`, `board` and `detail`:
  `key "s" for action "open_store_picker" in shell context is a printable key, which types
  into the filter; bind it with alt+ or ctrl+`. The Board, Docs and Agents tabs and the store search
  type every such key into their query (`mode.Query`, `internal/mode/query.go`), so an action
  on one would never run there. `isPrintableKey` (`internal/config/keybindings.go`) is the test.
- **`backspace`, `ctrl+w`, `ctrl+u` and `ctrl+t` are refused in `shell` and `board`.** The first
  three edit that query and `ctrl+t` toggles the scope of the store search. The four are built
  in: those surfaces take them before any binding. A binding on one fails startup and
  `--check-config`: `key "ctrl+u" for action "reload" in board context edits the filter, which
  takes it before any binding; bind another key`. `detail` and `modal` keep them: neither has a
  query. `reservedKeys` (`internal/config/keybindings.go`) is the list.

Supported actions by context:

- `shell`
  - `quit`, `toggle_help`, `open_search`, `open_store_picker`, `open_config`,
    `mode_cycle_next`, `mode_cycle_prev`, `escape`, `reload_detail`, `create_issue`,
    `update_issue`, `close_issue`, `comment_issue`, `copy_issue_id`, `save_edit`,
    `launch_nvim`, `launch_opencode`, `launch_shell_command`, `launch_agent`
  - `save_edit` acts in the issue editor only. The keys that move between the fields there —
    `tab`, `shift+tab`, the arrows, `enter`, `pgup`, `pgdown` — are built in and follow no
    binding. Of the other `shell` actions only `quit`, `toggle_help` and `escape` act there.
- `board`
  - `move_left`, `move_right`, `move_up`, `move_down`, `move_home`, `move_end`, `page_up`,
    `page_down`, `open_detail`, `reload`, `close_agent`, `open_issue`
  - Docs mode, the store search and the store picker have no context of their own: each
    reads the row movement (`move_up`, `move_down`, `move_home`, `move_end`, `page_up`,
    `page_down`), `open_detail` and `reload` from this one. Rebinding them moves all four
    surfaces together, which is deliberate — each is a single list of rows, and a context
    of its own would ask for the same movement to be rebound twice. In the picker
    `open_detail` opens the highlighted store. On the Docs tab `page_up` and `page_down`
    scroll the Preview while it is drawn, and page the list without it.
  - The Agents tab reads the row movement and `reload` from this context too. There
    `open_detail` brings the selected agent to the front, `close_agent` closes it, or
    unlinks a gone one, and `open_issue` opens its issue in Detail; the other surfaces ignore the last two.
    `page_up` and `page_down` scroll the Agent pane while it is drawn, and page the list without
    it, as on the Docs tab.
  - The configuration screen reads `move_up` and `move_down` from this context. The keys that
    step a value there, `left`, `right` and `enter`, are built in and follow no binding.
- `detail`
  - `scroll_up`, `scroll_down`, `page_up`, `page_down`, `home`, `end`, `delete_comment`
  - `delete_comment` acts while the comments have the focus. `left`, `right` and `enter` in
    Detail are built in and follow no binding.
- `modal`
  - `next`, `prev`, `left`, `right`, `enter`, `escape`

For the default operator keybindings (as shipped), see
[user-guide/key-bindings.md](user-guide/key-bindings.md).

## Launcher interpolation/context surface

Launcher templates support these placeholders across `command`, every `args`
entry, every `env` entry, and `workdir`, and so does the `prompt` of an intent:

- `{{issue.id}}`
- `{{issue.title}}`
- `{{issue.labels}}` (comma-joined label list, without the `agent-session:<session>` labels
  that link an agent)
- `{{issue.assignee}}`
- `{{project.root}}`

Notes:

- Unsupported placeholders are passed through literally.
- Empty issue fields interpolate as empty strings.
- `workdir` falls back to project root when blank.
- When the active store's project path does not exist, a launcher whose `workdir` is
  blank or uses `{{project.root}}` is refused with a toast rather than exec'd in a
  directory that is gone, and the Detail footer says the launchers are off. A launcher
  with a `workdir` of its own still runs.
- In `command` and `workdir` an issue field may only *extend* what the operator wrote: the value
  must not start with one, and at launch a field carrying `/`, `\` or a `..` segment refuses the
  launch. `command: "/opt/tools/run-{{issue.id}}"` is fine; `command: "{{issue.assignee}}"` is
  rejected at startup, because the issue would then name the program outright.
- `{{project.root}}` is the active store's project path, not the directory
  `taskmgr-ui` was started in: the root of the project holding the local `.tasks`
  store, or the project path registered for a central store. It follows a store
  switch from the picker. See
  [CODING.md → Store resolution](CODING.md#store-resolution).

### Writing a launcher template safely

Issue fields are operator-untrusted input. [CODING.md](CODING.md)'s Shell-launcher
security rule states the invariant; this is how a config author satisfies it.

Two questions decide whether a template is safe: what re-parses an issue field as code, and what
lets an issue field choose the program.

Three shapes re-parse an argument as a command line, and none may carry an interpolated
issue field:

- the body after a `-c` / `-lc`-style flag (`sh`, `bash`, `su`, `python`, …)
- a plain argument handed to a command that dispatches it to a shell (`tmux new-window`,
  `ssh host`, `watch`)
- a `+cmd`, `-c` or `--cmd` argument to an Ex-command editor (`vi`, `vim`, `nvim`,
  `view`, `vimdiff`, `ex`) — Ex chains on `|` and reaches a login shell through `:!`

For the first, pass the placeholders as positional arguments after the body and reference
them as `$0`, `$1`, `$2` inside the script. For the other two, pass the field through
`env`, which is not re-parsed. Inside an Ex command read it back as `$VAR`, and set a
buffer name with `nvim_buf_set_name()` rather than `:execute`, which re-parses its
argument.

A file argument to the same editor is data, not code, so `nvim /tmp/{{issue.id}}.md` is
allowed.

For `command` and `workdir` the rule is the one in the Notes above: the operator's literal fixes the
program and the directory, and the issue field only extends it. Both halves are enforced —
`ValidateDefinitions` rejects a leading placeholder at startup and under `--check-config`, and
`Launch` refuses a value that would walk out of the path with a separator or a `..`.

```yaml
# SAFE — issue fields are positional args, never re-parsed as code
command: sh
args:
  - "-lc"
  - "printf 'id=%s title=%s\n' \"$0\" \"$1\""
  - "{{issue.id}}"
  - "{{issue.title}}"

# UNSAFE — do not do this
args:
  - "-lc"
  - "printf 'id=%s title=%s\n' \"{{issue.id}}\" \"{{issue.title}}\""
```

`taskmgr-ui --check-config` rejects a definition that breaks the rule, and so does every
normal start.

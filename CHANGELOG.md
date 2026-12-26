# Changelog

What changed in each release, written for whoever runs `taskmgr-ui`. This is the
history readable from a checkout with no network.

Each [GitHub release](https://github.com/hk9890/task-manager-ui/releases)
carries its `vX.Y.Z` section of this file as its notes.

## v0.27.0

- **Action required if your config uses `alt+y`: it now copies the ID of the
  selected issue.** A config that binds `alt+y` to another shell action no longer
  starts, and the error names both: `key "alt+y" conflicts between actions`. Give
  that action another key, or move the new one with `copy_issue_id`.
- **New: a web interface.** `taskmgr-ui --ui=web` shows the issues of the store
  in a browser on the same machine, and `--ui=both` runs it beside the terminal
  interface. It has the board with drag and drop, the issues with their comments
  and relations, Docs, the store search, the stores, the launchers and the
  agents, with a panel to talk to an agent on every page. It prints an address to
  open, and only a browser that is logged in with it gets a page. Nothing changes
  without `--ui`: no port opens.
  [`docs/user-guide/web-interface.md`](https://github.com/hk9890/task-manager-ui/blob/v0.27.0/docs/user-guide/web-interface.md)
  has the login, the port and the limits.
- **Security: an issue could hide instructions to an agent from you.** Whoever
  can write an issue in a store you open could put a sentence in invisible
  Unicode tag characters in a title, a label, a description or a comment. An
  agent reads it, and you did not see it. The defaults did not protect you. Each
  tag character now shows as its code, such as `{U+E0061}`, except in the flags of
  England, Scotland and Wales. Other invisible characters still do not show. A
  description or a comment could also send control characters to the terminal
  through a character reference; these do not reach it any more.
- **`Close agent` asks first while a prompt waits for its answer or an agent
  starts.** Before, the close could fail with "the agent is running", or end an
  agent that just started.
- **Times of issues and comments are in the time zone of the machine.** They were
  in UTC, with no zone shown.
- **Fixed: an agent conversation could lose turns.** Two running copies of
  taskmgr-ui on one store wrote over the turns of each other, a quit right after
  a prompt could lose it, and a power loss could empty the file. A refused prompt
  also hid the answer to the one before it.
- **Fixed: an answer you missed now shows in an open agent window.** You had to
  hide the window and open it again.
- **Fixed: a save could reopen an issue that was closed since the editor opened,**
  and delete its close reason. The save is now refused and says why.
- **Fixed: a store that cannot be read says why.** A board column wraps the
  error over several lines, so the file and its repair can be read. While the
  column still has issues, the error takes at most half of it. When the store was
  moved or deleted, each read and write says to open it again.
- **Fixed: a slow disk no longer freezes the app when the agent window opens.**
  The window says `reading…` until your conversations are read. A quit during
  that time loses a prompt that you just entered.
- **Fixed: the Docs preview stayed empty after the store picker closed,** when the
  docs arrived while the picker was open.
- **Fixed: a drag on the edit button could open the editor under the selected
  text.** After `Quote in a comment` from there, `esc` did not leave the editor.
- **Changed: the muted text of the dark themes is light grey on a terminal with 16
  colours.** It was blue on `catppuccin-mocha` and cyan on `catppuccin-macchiato`.
- **Changed: three log records.** `failed to list central task-manager stores` is
  now WARN, not ERROR. `dashboard refresh failed; keeping the last loaded columns`
  and `load-more for Done column failed` now give the cause in `error`, not in
  `err`. Change a log filter that uses the old level or field.

## v0.26.0

- **Action required: the agent window's own commands are now buttons.**
  `/new`, `/sessions`, `/focus` and `/close` are gone, and typing one shows
  `No command /<name>.` Use the buttons under the transcript, or their keys:
  `New` (`alt+n`), `Sessions` (`alt+s`), `Terminal` (`alt+t`, in place of
  `/focus`) and `Close agent` (`alt+x`). A click on a button does the same.
  `Close agent` on a `gone` agent now unlinks it, as on the Agents tab, and
  before the first prompt it drops the new conversation. The slash commands
  are now your intents only, and an intent may now be named `new`,
  `sessions`, `focus` or `close`.
- **New: continue a conversation in a terminal.** `Terminal` brings the tab of
  a live agent to the front, and resumes a `gone` agent in a new tab first.
  Before the first prompt it starts the agent on the context with the line
  typed, or, with an empty line, tells the agent to wait for you in its tab.
- **The Sessions list shows the sessions of this project**, not only the stored
  conversations: the agents linked to an issue, live or `gone`, and the live
  agents linked to none. `alt+t` continues the selected session in its
  terminal tab.
- **`alt+i` on an issue with a live agent linked to it opens that agent's
  conversation**, in Detail and on the Board without a filter, before any
  stored conversation on the issue. With neither, an issue with a `gone`
  agent linked to it now opens a conversation on that agent on the Board too,
  not only in Detail, and the next prompt resumes it. When the window opens on
  an agent it did not start, it shows a live agent's last answer and a note
  that the earlier history is in the agent's terminal tab.
- **`enter` runs the selected command of the list**, so `/imp` and `enter`
  runs `/implement`. A lone `/` runs nothing.
- **The agent is told which issue is the selected one.** On the Board with a
  filter, the prompt names the selected issue apart from the other issues of
  the context; without a filter, it tells the agent that the board shows every
  open issue.
- **The selection menu now lists Ask the agent first**, then search, quote and
  close, each with an icon of the glyph set. Ask is off where no agent can
  start, for example without revier or while revier fails.
- **Fixed: a `gone` agent being resumed is no longer opened twice or left
  unlinked.** Right after a resume, a second `enter` on it opened a second
  terminal tab on the same session, and `alt+x` unlinked it while the resumed
  agent kept running. The agent now counts as live as soon as its resume ends,
  and `alt+x` during the resume, on the Agents tab or in the window, says
  `Not closed: the agent is being resumed. Try again once it is up.`

## v0.25.0

- **New: open a `taskmgr://` link.** `taskmgr-ui <link>` opens the link from
  any directory. An issue link opens Detail on the issue, and `escape` shows
  the board. A query link opens the store search with the query's filter and
  order. A link that does not parse, or that names a store that is not
  registered, shows the reason on the error screen. The README shows the
  kitty entry that opens a clicked link over the window.

## v0.24.0

- **Action required: an agent intent name must be one word.** Startup and
  `--check-config` now refuse an `agent.intents` entry whose `name` is not one
  word of `a-z`, `0-9` and `-`, or is `new`, `sessions`, `focus` or `close`.
  Rename that intent in your config.
- **Action required: `enter` no longer confirms a delete or a close.** The
  question before a comment is deleted, and the question before a busy agent
  is closed, now open with the focus on `Cancel`. One `enter` no longer deletes
  the comment or force-closes the agent. Press `y` to confirm.
- **New: the agent window.** `alt+i`, or the `agent` button at the right end of
  the tab line, opens a window where you talk to one coding agent. It opens on
  the Board, Docs, the Agents tab, the store search and in Detail, not only in
  Detail. The window takes its context from the screen: the issue in Detail,
  the issue under the cursor and the open issues a filter leaves on the Board,
  or the selected agent on the Agents tab. The first prompt starts an agent,
  and each later prompt goes to the same agent. The answer shows in the window,
  or in a toast when the window is hidden.
- **The agent dialog of Detail is gone; its entries are commands of the
  window.** Type `/` to list them. `/implement`, `/review`, the new `/groom` and
  the intents of your config start or prompt an agent, and text typed after the
  command is added to the prompt. `/focus` and `/close` act on the agent.
  `/sessions` lists the conversations of the store: `enter` opens one and
  resumes a `gone` agent, and `alt+x` closes the agent or unlinks a `gone` one.
- **An intent now links every open issue of the window's context**, not only
  the selected issue: on the Board with a filter, the issue under the cursor
  and up to 20 open issues the filter leaves get the `agent-session:<session>`
  label.
- **A plain prompt only asks for an answer.** `alt+e` lets the agent change the
  issues as well.
- **Ask the agent about a selection now opens the agent window.** The selection
  menu entry, now `Ask the agent about it`, puts the selected text in the
  window as context instead of opening a one-line instruction. The prompt there
  only answers until you press `alt+e`. When the agent asks a question
  while the window is hidden, a warning toast says so, instead of a dialog that
  offered to bring the agent to the front.
- **Conversations are kept.** taskmgr-ui keeps the conversations of each store
  under `$XDG_STATE_HOME/taskmgr-ui/sessions/` and drops one 30 days after its
  last prompt or answer.
- **Fixed: the Catppuccin Latte theme on 256 and 16 colours.** Red showed as
  grey, so `P0`, the bug type, `BLK` and every error were quieter than `P1`. On
  16 colours the selection bar, the active tab and the active search button
  were drawn in their own background colour. Each now shows.
- **Fixed: a page key or the wheel in Detail scrolled the selection out of
  view.** After `pgdown`, `pgup`, `home` or `end` in Dependencies, or `pgdown`,
  `pgup` or the wheel with the comments focused, `enter` opened or edited, and
  `alt+d` deleted, a row that was not drawn. The selection now moves with the
  pane. `pgup` on the comments under a long description, and `pgdown` and
  `pgup` on a one-row Dependencies pane, no longer do nothing.
- **Fixed: comments written in the same second** now show the last-written
  first, and one comment is counted as `1 comment`, not `1 comments`.
- **Fixed: a narrow or short window.** Under 24 columns the Board ran off the
  screen and lost its right border, and the tab line was cut mid-word. Both now
  fit any width. On a terminal too short to show a whole issue, a Board column
  still counts the issues out of view. In Detail, a narrow Dependencies or
  Details pane no longer loses the right corner of its border.
- **Fixed: the store form lost its errors.** A create the store refused, and an
  empty name or prefix, showed only in a toast, which cut the reason or which
  the form hid. The reason now shows in the form, wrapped.

## v0.23.0

- **Every screen has a calmer, consistent look.** The Board, Docs, the store
  search, Detail, the Agents tab, the store picker, the configuration screen,
  the help screen, the issue editor, the startup-error screen, the dialogs and
  the toasts now share one left edge, one accent and one way to show what is
  out of view. A refresh no longer dims the rows and panes on screen. Nothing
  moved to a different key, and no config changes.
- **The Board is easier to scan.** Column titles and their counts are
  quieter. A row no longer repeats the status its column already
  shows. Closed rows are dimmed. The active tab is marked in the accent colour
  instead of a solid block. When a column has more rows than fit, the count of
  the rows out of view is on its bottom border. A board too narrow for every
  column names the columns it hides. The key legend shows arrow keys as arrows.
- **Pane headers stay in view.** In Detail and the Docs Preview, the ID, the
  title and the buttons stay at the top while the body scrolls. A pane that
  scrolls shows its count on the bottom border, as a Board column does.
- **Colours mean attention.** An open issue's `OPN` status is grey. Only a
  status that needs attention has a colour. A `P2` priority is grey too: only
  `P0` and `P1` keep a colour. The Docs list leaves `OPN` out.
- **Empty lists say what is missing**, for example `No docs` and
  `No open issue matches`. The Agents tab shows a pulsing placeholder until
  the first list of agents arrives.
- **Detail is easier to read.** The relations and the Details fields are in
  groups under dividers, and the Details fields form one aligned table. The
  Details pane no longer has its Counts group. The key legend follows the pane
  that has the focus, and it leaves the edit and agent keys to the buttons that
  show them.
- **The store picker counts the stores** in its header and the stores out of
  view on its bottom border. A long path is shortened from the front, so its
  end stays visible.
- **Other screens.** The configuration screen shows your home directory as
  `~`. The issue editor titles a close `Close issue <id>` and names the store
  of a new issue. Started outside a store, the app shows the title
  `No task-manager store here` and the key `q` to quit. In the legends of Docs,
  the Agents tab and the store search, the tab keys come last.
- **Fixed: the Dependencies count in Detail was wrong.** An issue with three
  relations could show `7 of 14`. It now counts each relation once, the parent
  included.
- **Fixed: the cursor in the issue editor's text stopped on an empty row** under
  a line that fills the width. Up, the page keys and the mouse wheel no longer
  leave the cursor on that row. `ctrl+n` and `ctrl+p` now move as Down and Up
  do, also from the last line to Save and from the first line to the field
  above.

## v0.22.1

- **Fixed: each idle taskmgr-ui used about a tenth of a CPU core.** With a
  store open, the app ran `revier` every 3 seconds to list the agents, also
  in a window that did not have the focus. That cost ran in `revier` and the
  processes it starts, so the CPU that `top` shows for taskmgr-ui did not
  include it, and ten idle windows used about one core. The app now asks
  `revier` only while its terminal has the focus. When the focus comes back,
  or when you press a key or click in the window, it asks once if it skipped
  an ask meanwhile. A window without the focus, such as a split beside the
  agent you type in, shows the agents of the last ask. A window with the
  focus still asks every 3 seconds, and each ask now costs less. A terminal
  that does not report the focus gets the agents every 3 seconds, as before.
- **Fixed: an app that started on the store picker used CPU for as long as it
  ran.** When no store resolved at start, the app used about 1% of a core
  behind the picker. It now uses close to none while the picker waits for
  you.
- **Fixed: a running agent could show as `gone` for a few seconds, with Resume
  and Unlink.** When another taskmgr-ui or the `taskmgr` CLI linked an agent
  to an issue, Detail and the Agents tab drew that agent `gone` until the next
  ask, though `revier` ran it. Resume then opened a second tab on the same
  conversation. An issue that changed since the last ask now shows no `gone`
  agent until the next ask. If such an agent was selected on the Agents tab,
  no row is selected until then.

## v0.22.0

- **Action required if your config binds `alt+i` in the `shell` keys, or
  `alt+o` or `alt+x` in the `board` keys.** These keys now have default
  actions: `alt+i` is `launch_agent`, `alt+o` is `open_issue` and `alt+x` is
  `close_agent`. If your config gives one of these keys to another action in
  the same group, startup and `--check-config` fail, for example with
  this error:
  `key "alt+i" conflicts between actions "launch_agent" and "update_issue" in shell context`.
  Give the new action a different key, for example
  `keybindings.shell.launch_agent: [ctrl+g]`, or move your own action to a
  different key. If your config binds one of these keys in another group,
  for example `alt+i` in the `detail` keys or `alt+o` in the `shell` keys, the
  app starts, but the two actions get in each other's way. Move one of them to
  a different key.
- **Start a coding agent on an issue from Detail.** This needs `revier` on
  the `PATH` and a store whose project is a revier project. Press `alt+i`, or
  click the `agent` button on the ID line, to open `Agents on <id>`. The
  dialog lists the agents linked to the issue: `Focus` or `Close` a live
  agent, `Resume` or `Unlink` a gone one. `Start new` holds `implement`,
  `review` and the intents from your config. An intent starts an agent in the
  background and keeps the focus in taskmgr-ui. To add an intent, write a
  `name` and a one-line `prompt` under `agent.intents`. The prompt can use the
  launcher placeholders, such as `{{issue.id}}`. On a closed issue, the entry
  reads `Start new: off, the issue is closed`. If revier is not installed, no
  agent status shows and a start fails with an error toast.
- **Issues show their linked agents.** An agent started from taskmgr-ui is
  linked through an `agent-session:` label on the issue: taskmgr-ui hides the
  label, and `taskmgr` shows it. While an agent runs, it is linked too to an
  In Progress issue that it commented on. The Details pane (before: Metadata) lists the linked
  agents under `Agents`, with the status `running`, `idle`, `needs you` or
  `gone`. A board card with a live linked agent shows a mark: green while the
  agent runs, grey while it is idle, orange while it needs you.
- **A new Agents tab lists every agent of the project.** It comes after Docs,
  so `tab` goes Board → Docs → Agents → Board. `Linked` shows each agent with
  the ID and title of its issue. `Not linked` shows live agents with no issue.
  Type to filter. `enter` brings the agent to the front, and resumes it first
  if it is gone. `alt+x` closes the agent, and asks first while it runs or
  needs you. On a gone agent, `alt+x` unlinks it. `alt+o` opens the linked
  issue, and `alt+r` reads the agents again. On a terminal 100 columns wide or
  more, the Agent pane beside the list shows the status, the issue, the
  session and the last message of the selected agent. `pgup`, `pgdown` and the
  mouse wheel over the pane scroll it. A click on an agent in the Details pane
  opens this tab on that agent. With no agents, the tab says why.
- **Letting go of a drag now opens a menu beside the pointer.** The text still
  goes to the clipboard first, as it is drawn, and the menu is headed
  `Sent N characters to the clipboard`. `Quote in a comment on <id>` opens the comment
  editor with the text as a Markdown quote. `Search the store` opens the store
  search with the text as its query. The quote and the search leave out pane
  borders and the screen indent. Use `up`/`down` and `enter`, or click an
  entry. `esc` or a click outside the menu closes it, and that click does
  nothing else. The entries are off where they would drop work in progress,
  such as in the issue editor.
- **Ask an agent about selected text.** The drag menu has
  `Ask an agent about it on <id>`. Type a one-line instruction and press `Ask`. The agent works on
  the issue in the background. When it is done, the issue loads again and a
  toast shows its summary. taskmgr-ui waits up to 30 minutes for the answer.
  After that, a toast says the agent did not report back, and the agent keeps
  running. A switch to another store ends the wait: no toast comes, and the
  agent keeps running. If the agent has a question or needs you, a dialog on Detail asks
  `Bring it to the front?`. On any other screen, a toast tells you to answer
  from the agent dialog or the Agents tab. The entry is off on a closed issue.
- **The Docs tab shows the selected doc in a Preview pane beside the list.**
  On a terminal 100 columns wide or more, the preview follows the selection
  and shows the title, the description and the notes. `pgup` and `pgdown`
  now scroll the preview, not the list, and so does the mouse wheel over the
  preview. `enter` still opens the doc in detail mode. On a narrower terminal
  the tab is one list, as before.
- **The store picker shows when this machine last synced its stores.** When
  `taskmgr sync` is set up, the last line of the store picker (`alt+s`) reads,
  for example, `Last sync 18 min ago · machine/<id>`. While a sync runs, it
  reads `Sync running`, and before the first sync `Not synced yet`. With no
  sync set up, there is no line. To set up sync, use `taskmgr sync init` from
  taskmgr v0.14.0 or later.
- **Fixed: a save to a busy store could wait forever on `Saving…`.** When
  another write or a running `taskmgr sync` held the store, a save waited with
  no limit. Now the save fails after 10 seconds with an error that ends
  `store busy: another write holds the lock; try again`. The write that
  timed out writes nothing. When a save also closes the issue, its other
  changes can already be saved, and the editor then says
  `The other changes are saved.` Your text stays in the editor, so you can
  save again. This applies to
  every change to an issue or a comment.
- **Fixed: a comment that quotes three lines or more was drawn as plain
  text,** with its `>` marks, like a log. It is now drawn as a quote.
- **Changed: the Docs list no longer shows the `older than 1 day` and
  `older than 1 week` dividers.** The Board still shows them.

## v0.21.0

- **Action required on macOS 12 Monterey.** The macOS binaries now need
  macOS 13 Ventura or later; macOS 12 is not supported. On macOS 12, stay on
  v0.20.0 or update macOS.
- **Action required if your config file has a `---` line after its
  settings.** A config file with more than one YAML document now fails
  startup and `--check-config` with `the file holds more than one YAML
  document`. A single `---` at the end of the file counts. Before, the app
  read the first document and ignored the rest without a warning. Delete the
  `---` line, and move any settings below it into the first document.
- **Security: a crafted link in an issue could make the detail page slow to
  draw.** A link with a crafted, very long path in the description of an issue
  or in a comment made each draw of that detail page slow (GO-2026-6218). Only
  someone who can write to a store you open could put it there, and no setting
  prevented it. The release binaries are now built with Go 1.27.2, which fixes
  it.
- **Fixed: an empty config file, or one with only comments, stopped
  startup** with `decode yaml: EOF`. Such a file now starts the app with the
  defaults, at the default path and at a `--config` path alike.
- **Fixed: on a 256-colour terminal, the latte theme drew a near-black band**
  under the row, the tab or the menu-bar button under the pointer. The band is
  now light grey.
- **Fixed: descriptions and comments were drawn in colours the terminal does
  not have.** A 16-colour terminal was sent 256-colour codes, and a 256-colour
  terminal was sent true-colour codes in code blocks. Every colour is now drawn
  in the colours of the terminal.
- **Fixed: under `NO_COLOR`, descriptions and comments were drawn in
  colour.** They now have no colour, as the rest of the screen.
- **Fixed: a paste with Windows line ends added an empty line after every
  line** in the issue editor, and two spaces in place of one in a title, a
  filter or a dialog field.
- **Fixed: a comment that started with a blank line lost that line** when the
  issue editor saved it.
- **Changed: under `NO_COLOR`, bold and reverse text are drawn.** Before, no
  text attribute was drawn outside descriptions and comments.
- **Changed: on a 256-colour terminal some colours use other palette entries,**
  for example the grey of muted text and the selection band.
- **Changed: the placeholder of a dialog field is drawn in the grey of muted
  text,** as every other placeholder is.

## v0.20.0

- **Action required if you edit an issue with `alt+e`.** The key, the handoff
  to your `$EDITOR` and the `editor.command` config key are gone. Edit the
  issue with `alt+u`: the new issue editor also holds the description. A
  config that sets `editor.command`, or that binds the `edit_issue` action,
  still starts, with a startup warning for each: delete the entry.
- **Action required if your config binds `ctrl+s` in the shell context or
  `alt+d` in the detail context.** `ctrl+s` now saves in the issue editor and
  `alt+d` deletes a comment. A config that already binds one of them to
  another action of that context fails startup and `--check-config`, for
  example with `key "ctrl+s" conflicts between actions ... in shell context`.
  Rebind one of the two; the new actions are `save_edit` in `shell` and
  `delete_comment` in `detail`.
- **Changed: one issue editor replaces the dialogs.** `alt+n`, `alt+u`,
  `delete` and `alt+a` now open a full screen and no longer a box over the
  screen. It has a row for the title, the status, the type, the priority, the
  assignee and the labels, and the description below them as text of many
  lines. `tab`, `shift+tab`, `up` and `down` move between the fields, and in
  the description `up` and `down` move the cursor until its first or its last
  line. `left` and `right` step the status, the type and the priority through
  the values of the store. `ctrl+s` or the `Save` button saves, and `esc` or
  `Cancel` leaves without a question. Only the fields you changed are written.
  `delete` opens the editor with the status on `closed` and the cursor on the
  close reason, and writes nothing until you save. For a comment the editor
  has the text alone. The dialogs for the status and for the priority alone
  are gone.
  [`docs/user-guide/key-bindings.md`](https://github.com/hk9890/task-manager-ui/blob/v0.20.0/docs/user-guide/key-bindings.md#issue-editor)
  has all the keys.
- **Fixed: the dialogs to create and to update an issue did not fit a terminal
  of fewer than about 39 rows.** On a terminal of 30 rows the labels, the
  description and the buttons were not drawn. The issue editor fits a terminal
  of 80 columns and 24 rows.
- **Changed: a refused save keeps the editor open.** When the store refuses a
  save, for example for an empty title or a description that a store hook
  rejects, the editor stays open with what you typed, and the refusal stands
  in red above the form. Correct it and save again.
- **Added: edit and delete a comment.** On the detail page `right` from the
  content moves to the comments, and `up` and `down` select one. `enter` edits
  the selected comment in the issue editor, and `alt+d` deletes it after a yes
  in a dialog. An edited comment gets a new time and your name, so it moves to
  the top. A rule now stands between two comments.
- **Added: buttons on the detail page.** `edit` stands at the right end of the
  line with the ID of the issue, `add` on the `Comments` heading, and `edit`
  and `delete` on the selected comment. Each shows the key that does the same,
  and a click presses it.
- **Changed: the Metadata pane of the detail page only shows the fields.** It
  takes no focus, no key and no click: `left` and `right` move between the
  dependencies, the content and the comments, and `enter` on the status or the
  priority no longer opens a dialog. The pane does not scroll. When the screen
  is too short for all its rows, as on a terminal of 80 columns and 24 rows,
  it ends on `… (N more)`. It is 2 columns narrower, and the content has those
  columns.
- Changed: the detail page does not draw the line of the view tabs. `tab` and
  `shift+tab` still leave it for a tab.

## v0.19.1

- **Security — an escape sequence in an issue reached your terminal.** The app
  sent a control character in a description, the notes, a comment or a field
  of an issue to the terminal as it was. Whoever can write an issue in a store
  you open could send an escape sequence to your terminal, for example one
  that sets the window title. No setting was needed. `taskmgr` accepts a
  control character in a description and in a close reason, and the sequence
  went out when the detail page of that issue drew that text. It refuses one
  in a title, an assignee and a label, so those need a store file that
  another tool wrote; such a title went out as soon as the Board listed the
  issue. A control character other than a line break or a TAB now draws as a
  space, and a format character that shapes nothing, such as a right-to-left
  override, is dropped.
- **Fixed: a TAB in a description or in the notes broke the issue detail
  page.** When the app drew the body as markdown, because it has a heading, a
  list, a quote, a code block or a link, the line with the TAB ran past the
  border of its pane. Most such lines also ran past the edge of the terminal,
  and each of those moved the rows above it up by one. With two of them, or
  with one on a terminal of 24 rows, the menu bar left the screen. A line
  stayed on the screen only when its TABs moved the text by no more than the
  blank columns at the right of a wide terminal: 1 column from 102 columns, 2
  from 104. A TAB now draws as spaces up to the next 4-column stop, and the
  line stays in its pane.
- **Fixed: the detail page cut text of a description, the notes or a comment
  that did not fit its pane.** In a body drawn as markdown, a word wider than
  the pane, such as a long URL or a run of Chinese or Japanese text, ended in
  `…` and the rest of it was shown nowhere. A line of a code block with no
  space in it did too, and so did every long line of a comment that the app
  frames as command output. A table with more columns than the pane has room
  for lost the text of its headings, and one with still more columns lost
  most of its cells. This text now goes on in the next line. A table that
  cannot fit draws as wrapped text: each row keeps the bars between its
  cells, but the cells no longer stand in columns.
- **Fixed: a description, the notes or a comment wrapped in the wrong place.**
  A line broke at a hyphen inside a word, and one word then stood alone on the
  next line. A long line of a code block went on at the left margin, without
  the indent of the block. The second line of a long list item started under
  the bullet or the number, not under the text. A quote line with a long word
  went on without its bar, and so did a line of a list or of a second quote
  inside a quote. Text with no markdown broke in the middle of a word. A line
  that the app wraps now breaks at a space and goes on under the text of its
  first line, and only a word wider than the line is broken. Two cases did not
  change: a list item that its author wrapped by hand still goes on under its
  bullet or its number, and a cell of a table still breaks at a hyphen.
- Changed: a comment that the app frames as command output now wraps its long
  lines, and its limit of 28 lines counts lines on the screen. A log with long
  lines shows fewer of its lines before `… (+N lines elided)`. The limit of 18
  lines of another comment did not change.
- Changed: in a comment framed as command output and in a description, the
  notes or a comment with no markdown, a line that wraps loses its runs of
  spaces: each run inside the line becomes one space, so text aligned in
  columns loses its alignment on that line. The indent at the start of the
  line stays, unless it is wider than half the pane: such a line wraps with
  no indent. A line that fits keeps its spaces.
- Changed: a block quote that its author wrapped by hand keeps those line
  ends. Before, the quote flowed to the width of the pane. A line break that
  the author forced in a paragraph, with two spaces or a backslash at the line
  end, now stays too. A paragraph wrapped by hand still flows when the body
  has markdown in it.
- Fixed: a line break or a TAB in a field of an issue broke the frame.
  `taskmgr` accepts one in a close reason, so a reason of two lines given to
  `taskmgr close --reason` was enough to break the detail page of that issue.
  It stores none in the other fields, so there it comes from a store file
  that another tool or a hand edit wrote. A line break in the title, in the
  ID or in the first three characters of the status made the row of the issue
  one line higher on the Board, on the Docs tab and in the store search, so
  each row below it moved down. On the detail page, a line break in the
  title, the ID, the status, the type, the assignee, the owner, the close
  reason, a label or the author of a comment added a row and moved the
  borders. A TAB in one of them but the ID pushed the rest of its line past
  the border of the pane. Each of these fields now draws on one line.

## v0.19.0

- **Action required: the keys changed.** No action is on a bare letter, digit or
  symbol key any more, because those keys now type into the filter. The new
  defaults: `alt+h` help, `alt+s` stores, `alt+f` search, `alt+r` reload,
  `alt+e` edit, `alt+n` new issue, `alt+u` update, `alt+a` comment, `delete`
  close, `alt+v` / `alt+p` / `alt+l` the three launchers, `ctrl+c` quit. Move
  with the arrow keys, `pgup`, `pgdown`, `home` and `end`, and open with
  `enter`: `h`, `j`, `k`, `l` and `o` no longer move or open. `ctrl+q`, `?`,
  `1`–`4`, `ctrl+space`, `/` and `>` are gone. The `y` / `n` keys of a dialog
  are unchanged. The `alt+` keys need a terminal that sends `alt` as an escape
  prefix; on macOS turn on the Option-as-Meta setting of the terminal. `esc`
  and a letter that reach the app together read as that `alt+` key: under tmux
  keep `escape-time` at 10 ms or lower, the default since tmux 3.5.
  [`docs/user-guide/key-bindings.md`](https://github.com/hk9890/task-manager-ui/blob/v0.19.0/docs/user-guide/key-bindings.md)
  has the whole list.
- **Action required if your config binds keys.** A `keybindings` entry in the
  `shell`, `board` or `detail` context that binds a single printable character
  or `space` now fails startup and `--check-config`, with an error that names
  the key, the action and the context. Bind the action to an `alt+` or `ctrl+`
  key, for example `quit: [ctrl+q]`. The `modal` context still takes any key.
  An entry on a key that a new default gives to another action in the same
  context also fails, for example with `key "alt+n" conflicts between actions
  ... in shell context`. Rebind one of the two. The shell actions `mode_board`,
  `mode_docs`, `mode_search`, `mode_detail` and `toggle_search`, the board
  action `load_more` and the whole `search` context no longer exist: an entry
  for one is ignored with a startup warning, so delete it. New actions are
  `open_search` in `shell` and `move_home`, `move_end`, `page_up` and
  `page_down` in `board`.
- **Action required if your config binds `backspace`, `ctrl+w`, `ctrl+u` or
  `ctrl+t`.** An entry in the `shell` or `board` context on one of these keys
  now fails startup and `--check-config`, with an error that names the key, the
  action and the context. The filter and the store search now take these keys
  first, so such a binding cannot run on those screens. Bind the action to
  another key. The `detail` and `modal` contexts still take them.
- **Action required if your config binds `alt+c` in the shell context.** `alt+c`
  now opens the configuration screen, and a config that already binds it to
  another shell action fails startup with `key "alt+c" conflicts between actions
  ... in shell context`. Rebind one of the two; the new action is `open_config`.
- **Added: a configuration screen.** `alt+c`, or the new `config` button on the
  menu bar, opens a screen where `left` and `right` step the theme and the
  glyph set. A change shows at once and is written to the config file, which
  keeps its comments and its layout; a missing file is created. When the file
  cannot be changed safely, nothing changes and a toast says why. `esc` returns
  to where you came from.
- **Changed: the header.** The first button on the menu bar is the name of the
  open store, in bold; it opens the store picker, as `stores` did. A name
  longer than 24 columns is cut to 24. On a narrow bar it is cut further, down
  to 8 columns, before a button is dropped. The text at the right of the tab
  line — the store, the view, the selected issue and `Idle` — is gone: each
  part repeated what the screen already shows.
- **Changed: the look of the screen.** On a terminal wider than 100 columns the
  app leaves blank columns at the sides, 2 on each side from 104 columns. On
  one higher than 24 rows it leaves a blank row above and below from 26 rows,
  whatever its width. The margin takes the first 4 columns over 100 and the
  first 2 rows over 24, so the app is not drawn smaller when the window grows.
  Help is a full screen and no longer a box over the screen: the keys stand in
  sections in one column, the keys of Detail, of a dialog and of the
  configuration screen included, `alt+h` or `esc` closes it, and `enter` no
  longer does. A description too long for the screen goes on in its column on
  the next line, and a help taller than the screen reads `… (N earlier)` on its
  first row and `… (N more)` on its last. The configuration screen has the same
  chrome: a title line, a rule, one blue line and a second rule. On the
  configuration screen the blue line names the config file a change is written
  to. A menu-bar button has a space on each side, and the button or the tab
  under the pointer is lit over that whole cell; a click anywhere on it counts.
  A button's label is the text colour, and the rule under the bar starts under
  the first label. In the key legend the key is now the dim part and what it
  does the bright part, the hints are joined by `•`, the line starts one column
  in, and it ends in `…` when hints are left off. The bar is wider, so a narrow
  terminal drops the version and the last buttons sooner. The band on the row
  under the pointer is now the shade between the background and the selected
  row: lighter than the background on a dark theme, darker on
  `catppuccin-latte`. A 256-colour terminal draws that band in a grey. A
  16-colour terminal has no shade for it: the row under the pointer is not
  marked there, a tab changes its text colour and a button's label turns bold.
- **Fixed: a directory with a line break or a tab in its name broke the store
  picker.** The path drew on two lines, so a click landed one row off. A store
  name and a path now draw on one line, without format characters such as a
  right-to-left override. The error of a failed store listing does too: a
  registry file with a value of the wrong type gave an error of two or more
  lines. The same holds for the create-store form, every toast and the error
  of a board column or of the detail view: a directory name with an escape
  sequence in it reached the terminal from the create-store form. A format
  character that shapes nothing, such as a right-to-left override or a soft
  hyphen, is dropped; a joiner in an emoji or a script stays. A long error on
  the detail view wraps, and a toast draws at most 6 lines, the last a `…`
  when it cut the message.
- **Added: type to filter.** On the Board and Docs tabs every key you type goes
  into a filter on the line above the columns. A row stays when every word of
  the filter is in its title or its ID. The matched text is marked and each
  column header reads `N of M`, the matching rows of the loaded rows.
  `backspace`, `ctrl+w` and `ctrl+u` edit the filter and `esc` clears it. The
  filter stays through a tab switch, a detail round trip and a reload.
- **Changed: search is no longer a tab.** `alt+f`, or the new `search` button
  on the menu bar, opens the store search from a tab or from the detail. It is
  one list of results and searches as you type: a search runs 150 ms after the
  last key, and `enter` pressed inside that time opens the result of what you
  typed. There is no `enter` to run the query, no preview pane and no pane
  focus. `ctrl+t` still switches between open issues and all issues. A search
  shows at most 100 results and the header reads `100 of M` when the store
  holds more. `esc` clears the query and then returns to where you opened the
  search; from a result's detail `esc` returns to the results. The view tabs
  are Board and Docs.
- Changed: the Done column loads the next page of closed issues only by itself,
  when the selection comes near the end of the loaded rows. The `>` key that
  loaded a page on demand is removed.
- Added: `pgup`, `pgdown`, `home` and `end` move the selection on the Board, the
  Docs tab, the store search and the store picker.
- Changed: when the terminal is too narrow for all board columns, the columns
  stay in place until the focus leaves them, and then move only as far as
  needed. A click or `left`/`right` on a column already drawn no longer shifts the
  board. The wheel now scrolls the column under the pointer and focuses it.
- Fixed: one central store directory that cannot be read no longer empties the
  store picker. That store is listed as `broken`, and `enter` on it shows the
  reason on a second toast line.
- Fixed: one central store directory that cannot be read no longer stops the
  app from starting elsewhere. Before, `taskmgr-ui` exited with `failed to open
  task-manager store for ...` in every directory that has no local `.tasks`
  store. It now opens the store of that directory, or the store picker when the
  directory has none. Only a start in the project of the unreadable store, or
  with `--store-name` on it, still fails.
- Fixed: the error toast of a refused write said the reason two times. A write
  that a hook refuses, or that the store finds not valid, names it one time.
- Fixed: the result of a write, an edit or a launcher that came back while help
  or a dialog was open was lost, and no toast reported it. The toast now shows.
- Fixed: when the detail of an issue failed to load, the toast `Failed to load
  selected issue details` came back on each change of the store and each timed
  refresh. It now shows one time for an issue, and again when you reload.
- Fixed: a refresh you did not ask for moved the cursor to another issue in the
  Done column when other closes had pushed the selected issue below the rows
  already loaded. The refresh now loads up to 3 more pages of Done to find the
  issue again, and the cursor returns to it. When the issue is not in those
  pages, the cursor stays on its row as before.

## v0.18.0

- **Action required on a light terminal.** The app now draws in a theme of its
  own, `catppuccin-mocha` by default, and no longer follows the terminal
  background. Mocha is dark: on a light terminal the selected row and much of
  the text are hard to read. Set `ui: {theme: catppuccin-latte}` in your config.
- **Action required if you select text by dragging.** The app now takes the
  mouse, and a plain drag no longer makes a terminal selection. Hold `shift`
  and drag for the terminal's own selection. The mouse cannot be turned off.
- **Changed: the screen layout.** The first line is a menu bar with the
  `stores`, `reload`, `help` and `quit` buttons, each with its key, and the
  version on the right. The view tabs Board, Docs and Search have a line of
  their own under it. An issue row is two lines: type and title, then priority,
  status and ID. A store picker row is the name and status, then the project
  path. The selected row is marked by a bar and a band of colour in place of
  `›`. The last line names what each key does. A screen shows about half as
  many issues as before.
- **Added: the views follow the store.** The board, the Docs tab, the search
  results and the detail now reload when anything writes the store: the
  `taskmgr` CLI, an agent or another `taskmgr-ui`. This also happens while the
  terminal is not focused. Before, a view reloaded at most once a minute, and
  an app whose terminal reported that it lost the focus did not reload until
  the focus came back. A change that arrives under a dialog or the help overlay
  shows when it closes. A change that arrives while you type a search query
  shows when you run the query or leave the query field. Where the store cannot
  be watched, the views refresh on focus and once a minute as before.
  `--no-auto-refresh` turns the new refresh off with the other two; `r` reloads
  at once either way.
- **Added: mouse support.** Click a row to select it and click it again to open
  it. Click a view tab, a menu-bar button or a pane. The wheel moves a list's
  selection and scrolls detail text and the help. Dialogs take keys only.
  [`docs/user-guide/key-bindings.md`](https://github.com/hk9890/task-manager-ui/blob/v0.18.0/docs/user-guide/key-bindings.md#mouse)
  has the whole list.
- **Added: drag to copy.** A drag selects a box of text and letting go sends it
  to the clipboard through the terminal. The toast says `Sent`, not `Copied`:
  a terminal or multiplexer that ignores the OSC 52 clipboard sequence leaves
  the clipboard as it was, and the app cannot tell. Use `shift` and drag there.
- **Added: themes.** `ui.theme` takes `catppuccin-mocha`, `catppuccin-macchiato`,
  `catppuccin-frappe` or `catppuccin-latte`, the one light theme.
- **Added: glyph sets.** `ui.glyphs` takes `unicode`, the default, which spells
  type, priority and status as letters as before; `nerd`, which draws them as
  icons and needs a [Nerd Font](https://www.nerdfonts.com/); or `ascii`. An
  unknown theme or glyph set fails startup and `--check-config` with the valid
  names.
- **Changed: the search results scroll.** A search loads up to 100 results and
  the Results pane scrolls through them with the selection. Before, it loaded
  only the results that fit the pane, and the others could be reached only by
  narrowing the query. The header reads `7 of 13` when the pane shows part of
  the list.
- Fixed: the help overlay was cut at the bottom of the terminal and the rest
  could not be read. It now scrolls on the detail scroll keys, `j`/`k`,
  `pgup`/`pgdown`, `home`/`end`, and under the wheel.
- Fixed: on the Search view in a terminal shorter than 11 rows, the first lines
  of the screen scrolled off the top. The screen is now cut to the terminal
  height: the menu bar stays on the first line and the key legend on the last.
- Fixed: a refresh you did not ask for returned the Done column to its first
  page. With the column paged down, the selected issue left the column and the
  cursor moved to another one. The column now reloads as deep as it was paged,
  and the cursor stays on its issue while that issue is within those rows. A
  cursor move made while a refresh ran was also undone when it finished. `r`
  still returns to the first page.

## v0.17.0

- **Action required if your config binds `s` in the shell context.** `s` now
  opens the store picker, and a config that already binds it to another shell
  action fails startup with `key "s" conflicts between actions ... in shell
  context`. Rebind one of the two; [`docs/user-guide/key-bindings.md`](./docs/user-guide/key-bindings.md)
  has an example.
- **Added: a store picker.** `s` from any tab lists every central task store
  registered on this machine with its name, project path and health, and marks
  the one in use. `enter` switches the running app to the highlighted store in
  place: the board, Docs tab, search, detail and launchers all follow, and the
  header names the new store. A store the registry knows but cannot open stays
  listed with the reason. `esc` returns to the tab you came from.
- **Changed: starting with no task store opens the picker instead of exiting.**
  `taskmgr-ui` run outside any project used to print `no .tasks directory found`
  and exit 1. It now opens on the picker with a toast saying why, as does an
  unknown `--store-name`. A store that exists but cannot be opened still exits
  1.
- **Added: create a store from the picker.** When started somewhere with no
  store, two rows above the registry offer to create a local store or a central
  store for that directory, with the ID prefix and registry name prefilled the
  way `taskmgr init` would choose them. The new store opens straight away.
- **Changed: launchers are refused while the active store's project directory
  is missing.** A central store whose project was moved or deleted still opens,
  but `n`, `p` and `l` used to run in a directory that was gone and blamed the
  launcher. Each now refuses with a toast naming the path, and the Detail
  footer says the launchers are off. A launcher with its own `workdir` still
  runs; `e` is unaffected.
- **Columns now read newest change first.** Not Ready, Ready, In Progress and
  the Docs tab order their rows by last change, most recent at the top, with
  priority as the tie-break. Before, priority came first and a P0 issue
  untouched for a month sat above the work you changed an hour ago. Done keeps
  its close-date order.
- **Age markers show where the stale work starts.** A muted divider reading
  `older than 1 day` and another reading `older than 1 week` sit before the
  first issue past that age, each with the count of issues below it. A column
  of fresh work shows no divider; a column where everything is stale shows
  both stacked at the top. Done draws none.
- Fixed: a write that a store hook refused was reported as
  `update issue failed: update issue: unknown: ...`, as if the app had faulted.
  It is now reported as a refusal with the hook's own reason, the way the
  `taskmgr` CLI reports it.
- Fixed: under `--repo memory`, a search page shorter than the full result set
  was reported as complete, so no further page was offered and the list was
  silently truncated.

## v0.16.0

- **Security — you were exposed if you use the built-in `nvim` launcher.**
  Pressing `n` on an issue ran whatever an attacker had put in its title,
  assignee or labels as a shell command. The shipped launcher was enough; no
  customisation was needed. It is fixed.
- **Security — your own launcher config may now be refused at startup.** Two
  shapes that let issue content decide what runs are rejected: a command line
  handed to another program to re-parse — `sh -c`, `tmux new-window`, `ssh`,
  `watch`, `su`, `python`, and editors taking an Ex command — and a `command` or
  `workdir` that begins with an issue placeholder. `--check-config` names the
  offending action. The `tmux` example that used to be in
  [`docs/CONFIGURATION.md`](./docs/CONFIGURATION.md) was one of these; replace it
  if you copied it. Passing an issue field as an ordinary argument or through
  `env` is unaffected, as is the documented `tool-{{issue.id}}` shape.
- **Action required if a `hooks:` block is left in your store's
  `.tasks/config.yaml` or in your `~/.taskmgr/config.yaml`.** taskmgr-ui is now
  read-only against such a store: the board, detail and search render normally,
  and every write is refused. Move each hook entry into a package directory, add
  it with `taskmgr package add`, then delete the `hooks:` block.
  `taskmgr package list` prints the full diagnostic, and
  [`docs/CONFIGURATION.md`](./docs/CONFIGURATION.md) has the detail.
- Fixed: updating an issue you had drilled into from Dependencies wiped its
  labels and assignee — the dialog opened with those fields blank, and
  submitting it saved the blanks.
- Fixed: when your edited file could not be read back, it was deleted along with
  everything you had just written. It is now kept, and the error names its path.
- Fixed: the editor round-trip could save one field's text into another, and an
  editor set to `fileformat=dos` reported a change to a file you had not touched
  and wrote the carriage returns into the issue.
- Fixed: a board row kept its old title after an `e` edit until the next
  refresh — a minute away — under a toast saying the update had succeeded.
- Fixed: an issue could appear in two board columns at once and be counted in
  both headers, and auto-refresh then moved the cursor out of In Progress.
- Fixed: drilling from Dependencies into a child issue left `e`, `x`, `u`, `a`
  and the launchers acting on the parent, with nothing on screen to say so.
- Fixed: `ctrl+t` flipped the search scope badge without re-running the search,
  so the Results header named a scope the rows did not match, with no key to
  restore agreement.
- Fixed: the Update Status and Update Priority dialogs could apply a value other
  than the one you submitted.
- Fixed: info and warning toasts drew an empty box with no text — which is how
  every launcher result and every warning reached you.
- Fixed: a toast wider than the terminal was drawn past the right edge.
- Fixed: descriptions, notes and comments rendered in dark-theme colours on a
  light terminal, and a CJK or emoji line was cut off instead of wrapped.
- Fixed: a line containing tabs — pasted source, a Makefile, a TSV table — ran
  past the pane border instead of wrapping, and a wrapped line lost its indent.
- Fixed: two panes rendering markdown at the same time could interleave their
  text or crash the app.
- Fixed: `deferred` issues rendered as an unrecognised status. They now have
  their own colour and the `DFR` and `D` tokens.
- Fixed: opening any dialog froze the spinner and ended auto-refresh for the
  rest of the session, and a terminal resized behind a dialog was ignored.
- Fixed: one failed auto-refresh cleared the board behind an error row, reset the
  closed count to zero — which suppressed every later load-more — and dropped
  your selection. The error is now shown over the rows already on screen, and a
  resized or shrunk column no longer scrolls to an empty pane.
- Fixed: a page of rows that arrived after a reload left a gap in the column that
  no later load-more filled.
- Fixed: `r` in detail mode did nothing and left the header stuck on
  "Loading: detail" for the rest of the session.
- Fixed: an unreadable or corrupt store, and a failed editor round-trip, reported
  no cause. Both now name it.
- Fixed: a failed write to the terminal stopped the same diagnostic reaching the
  log file, which is the surface that matters when the terminal is already
  misbehaving.
- Fixed: the search skeleton did not animate on a cold start, and `ready`
  rendered in the muted unknown-status colour.
- Changed: detail mode no longer redraws the issue ten times a second for the
  life of the process.
- Fixed: `--repo memory` diverged from a real store on create, update, close,
  reopen and search. The two now agree.

## v0.15.0

- Added: a Docs tab listing every `doc`-type issue in one column. It is the only
  surface that shows an **open** doc — the SDK keeps non-work types out of the
  Ready queue, so an open doc never reaches a board column. Enter opens the
  selected doc in detail mode, `r` reloads, and `4` switches to the tab
  directly.
- Changed: `tab` and `shift+tab` now cycle the header tab strip (Board, Docs,
  Search) instead of moving board columns and search panes. The board keeps
  `l`/`right` for the next column; search keeps `ctrl+j`/`ctrl+k` for pane
  focus. `ctrl+pgdown`/`ctrl+pgup` still cycle, but over the three tabs only —
  they no longer step into detail mode, which is reached with `enter` (or `3`)
  and left with `esc`.
- Changed: upgraded the task-manager SDK from v0.7.0 to v0.8.0. The UI's own
  behaviour is unchanged. The SDK now reads a `hooks` block from the per-user
  `~/.taskmgr/config.yaml` and runs it before the store's own hooks, so a global
  hook that already applied to `taskmgr` writes now also applies to writes made
  from `taskmgr-ui`; a hook that refuses one surfaces its message in the error
  toast.
- Changed: search covers open work by default. A store accumulates closed issues
  without bound, so every query used to bury live work under finished work. The
  Results header names the active scope, and `ctrl+t` toggles closed history
  into the query — a control key because the query box takes every printable
  rune as text. The Docs tab still lists closed docs: closing a doc archives
  reference material rather than finishing work.
- Fixed: the selection chevron could vanish in a clipped detail pane. A scrolled
  pane spends its first and last row on the `… (N earlier)` / `… (N more)`
  indicators, and the selection was allowed to sit on exactly those rows, so
  holding `j` in the Dependencies or Metadata pane scrolled the window with no
  visible chevron.
- Fixed: the `--repo memory` backend put open `doc` issues in the Ready and
  Blocked columns, which the real backend never does. The two now apply the same
  rule.

## v0.14.0

- Fixed: `taskmgr-ui` failed to start in any project whose store had been
  promoted with `taskmgr store move --central`, reporting "no .tasks directory
  found". Stores are now resolved the way the `taskmgr` CLI resolves them —
  local `.tasks` by walk-up, then the central registry — and a new
  `--store-name <name>` flag opens a registered central store from anywhere.
- Changed: `{{project.root}}` in launcher templates now interpolates the
  resolved store's project path rather than the directory `taskmgr-ui` was
  started in. These differ when the app is started from a subdirectory of the
  project, or against a central store.
- Changed: `TASKMGR_DIR`, which the previous store open ignored, is now refused
  by the SDK with an explanatory error. Unset it and use `--cwd` or
  `--store-name`.
- Added: a startup warning when the resolved store's project path no longer
  exists — a central registry entry outliving a moved or deleted project opens
  normally, while launchers without an explicit `work_dir` would exec in a
  directory that is gone.

## v0.13.0

- Upgraded the task-manager SDK to v0.7.0 and added support for its `doc` issue
  type. Doc issues now render with their own compact-row token and colour
  instead of `?`, and — following the SDK's `Type.IsWork` — are excluded from
  the Ready and Blocked board columns, so an open doc is reachable via search.
  Issue bodies over 64KB, which the SDK now keeps in a content sidecar, render
  in the detail view instead of appearing empty.
- Internal: documentation/code drift fixes across the repository contract and
  backend catalogs, runtime diagnostics routed through the injected logger, the
  application lifecycle context threaded through shell reads, a unified
  golden-file harness, and expanded modal keyboard coverage.

## v0.12.1

- Maintenance release: internal refactors (god-file splits, consistency-seam
  unification, repository test seams), removal of dead code including leftover
  Windows-only paths, expanded and cross-backend test coverage, hardened
  tracker-ID guardrails, and documentation accuracy fixes. No user-facing
  behavior changes.

## v0.12.0

- Initial public release.

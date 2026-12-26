# Key Bindings

This document describes the current default keyboard shortcuts used by Task
Manager UI.

These defaults are defined in `internal/config/keybindings.go` and can be
overridden through runtime config.

## Shell / Global

Outside a dialog no action is on a bare letter, digit or symbol key: on the
Board, Docs and Agents tabs and in the store search those keys type into the filter or
the query, in the issue editor into the field, and in the agent window into the prompt. The actions sit on `alt+`
chords and on keys that print nothing.

- `ctrl+c` — quit
- `alt+h` — toggle help
- `tab`, `ctrl+pgdown` — next view tab (Board → Docs → Agents → Board)
- `shift+tab`, `ctrl+pgup` — previous view tab
- `alt+f` — open the store search, from a tab or from detail
- `esc` — clear the filter or the query when it holds text; otherwise return from detail or the search to where you came from, from Docs or Agents to Board, or dismiss toast state. A toast that stays until dismissed takes the first `esc` and does nothing else
- `alt+r` — manually reload detail mode from the repository immediately (detail mode only)
- `alt+n` — create an issue, in the [issue editor](#issue-editor)
- `alt+u` — edit the selected issue, its description included
- `delete` — close the selected issue: opens the editor with the status on `closed` and the cursor on the close reason; nothing is written until you save
- `alt+a` — comment on the selected issue, in the editor
- `alt+y` — copy the ID of the selected issue: sent to the clipboard through the terminal, as [a drag](#mouse) sends text
- `alt+s` — open the store picker: every central task store on this machine
- `alt+c` — open the configuration screen: the theme and the glyph set, and with `--ui=both` the address of the web interface
- `alt+v` — launch `nvim` action in detail mode
- `alt+p` — launch `opencode` action in detail mode
- `alt+l` — launch `shell-command` action in detail mode
- `alt+i` — open the [agent window](#agent-window) on what the screen shows: on the Board, Docs and Agents tabs, in the store search and in detail mode. It does not open on the store picker, the configuration screen, the issue editor, or with no store open

`alt+v`, `alt+p`, `alt+l` and the agents of `alt+i` run in the store's project directory. When that
directory is gone — the project was moved or deleted — they are refused with a
message, and the detail footer reads `launchers off`.

The `agent-session:<session>` labels are not shown, in Detail, in the issue editor
or in `{{issue.labels}}`, and a save in the editor keeps them. Detail lists each
linked agent under `Agents` with its status: `running`, `idle`, `needs you`, or
`gone` for a labelled agent that no longer runs. A closed issue shows no `gone`
agent, as on the Agents tab. What it does is on the Agents tab.

A close from the agent window or the Agents tab removes the agent's label from
its open issues, so the issue is no longer linked. A close of an agent that is
running, waits for you or has a prompt without an answer asks first, then closes
it with force. While an agent starts, a close of an idle agent that taskmgr-ui
has no conversation with asks too: it can be the new one. An agent that
ends by itself keeps its label: it shows as `gone`, and you can resume it or
unlink it. Unlink removes the label from its open issues and starts nothing.

A terminal must send `alt` as an escape prefix for the `alt+` keys to arrive.
Most do; on macOS, turn on "Use Option as Meta key" (Terminal) or set the Option
key to `Esc+` (iTerm2). Every action can be rebound in the config.

## Agent Window

`alt+i`, or the `agent` button at the right end of the tab line, opens a window
over the screen where you talk to one coding agent. The button is drawn where
the tab line has room for it. The screen under the window stays live: it
refreshes while the window is up.

The window shows the context it gives the agent at the top, as chips:

- in detail mode: the issue
- on the Board: the issue under the cursor; with a filter, also the open issues
  the filter leaves, at most 20. The agent is told which issue is the selected
  one; without a filter it is told the board shows every open issue
- on the Agents tab: the selected agent, with its conversation, and its issue
- from the selection menu: the selected text, in a new conversation; on the
  Agents tab in the selected agent's conversation, and inside the window in
  the conversation on screen

Under the chips is the transcript of the conversation, then a row of buttons,
and at the bottom the prompt line. The window is either a new conversation, on
the context of the screen, or a conversation on one agent session, live or
`gone`; its top border says which. The first prompt starts a revier agent; each later prompt goes to
the same agent. A prompt is refused while the agent runs or waits for you, and
while taskmgr-ui does not know the agents of the project yet. A `gone` agent is
resumed first. The answer goes in the transcript. When the window is hidden, a
toast says `alt+i to read · <agent> answered: <summary>`, and `alt+i` opens that
conversation. It is a success toast when the agent is done, an error toast when
it failed or did not answer, and a warning toast when it asks a question or
waits for you. A long
toast wraps over up to three lines; one cut to fit them stays until `esc`.

`alt+i` on an issue with a live agent linked to it opens the conversation of
that agent, in detail mode and on the Board without a filter. Else it opens the
last conversation on the issue, else one on a `gone` agent linked to it: a
prompt resumes it. On the Board with a filter it opens a new conversation.
When the window opens on an agent it did not start, it shows the agent's last
answer, and a note that the earlier history is in the agent's terminal tab.

A prompt is either answers only or may change the issues; `alt+e` switches.
The agent is linked to issues by an `agent-session:<session>` label. An answers-only
prompt links the selected issue only. A prompt that may change the issues links
every open issue of the context. A closed issue gets no link, and on a closed
issue the intent commands are off.

The buttons, each with its key:

- `New` (`alt+n`) — start a new conversation on the context
- `Sessions` (`alt+s`) — list the sessions of this project: the agents linked to
  an issue, live or `gone`, the live agents linked to none, and the stored
  conversations of no such agent
- `Terminal` (`alt+t`) — continue the conversation in the agent's terminal tab:
  a live agent's tab comes to the front, and a `gone` one is resumed in a new
  tab first. Before the first prompt it starts the agent with the context and
  the line typed (an intent such as `/implement` runs as with `enter`), or with
  an empty line the request to wait for you, and brings its tab to the front
- `Close agent` (`alt+x`) — close the agent of the conversation, as on the
  Agents tab; on a `gone` agent, unlink it. Before the first prompt it drops the
  new conversation

Type `/` to list the commands: `/implement`, `/review`, `/groom` and every intent
of your config. An intent sends its prompt, with the issue filled in; text after
the command is added to it. An intent may change the issues.

The keys of the window:

- `enter` — send the prompt, or run the selected command; a lone `/` runs nothing
- `/` — first in the prompt: show the command list
- `tab` — complete the selected command
- `up`, `down` — move in the command list; without the list, the previous or the next prompt
- `pgup`, `pgdown` — scroll the transcript; the wheel scrolls it too
- `alt+e` — switch between answers only and may change the issues
- `alt+d` — drop the last context chip
- `backspace`, `ctrl+w`, `ctrl+u` — delete a character, a word, the prompt
- `esc` — hide the window; the agent keeps working
- `alt+h` — open the help screen; the window stays

In the Sessions list:

- `up`, `down` — move
- `enter` — open the selected session; the next prompt goes to its agent, after a resume when it is gone
- `alt+t` — continue the selected session in its terminal tab
- `alt+x` — close the agent of the session; on a `gone` agent, unlink it
- `esc` — back to the conversation

While the window is up it takes every key and every paste; `ctrl+c` still
quits. A drag selects text inside the window. The keys of the window are built
in and cannot be rebound; `alt+n`, `alt+s` and `alt+t` mean the buttons only
while the window is up; `alt+x` follows the Agents tab's `close_agent`,
`alt+h` the help key, and `alt+i` its own binding.

taskmgr-ui keeps the conversations of each store on this machine, under
`$XDG_STATE_HOME/taskmgr-ui/sessions/`, and drops one 30 days after its last
prompt or answer. The window reads them each time it opens. While it says
`reading…` you can type: a prompt goes once they are read, and a quit before that
drops it.

## Filter

The Board, Docs and Agents tabs each have a filter on the line above the list. It is
always live: no key enters it, you type.

- any letter, digit, symbol or `space` — add to the filter; pasted text is added too
- `backspace` — delete the last character
- `ctrl+w` — delete the last word
- `ctrl+u` — clear the filter
- `esc` — clear the filter; with an empty filter `esc` does what it does elsewhere

A row stays when every word of the filter is in its title or its ID, whatever
the case. The rows keep their order, the matched text is marked, and each column
header reads `N of M`: `N` matching rows of the `M` loaded. The filter has no
cursor — `left` and `right` move between the board columns — and holds at most
64 characters.

The board has one filter for all four columns. When the focused column has no
match, the focus moves to the first column that has one, and returns when its
column has a match again unless you moved it meanwhile. In the Done column the
filter covers the rows loaded so far; moving toward the end of the matches loads
the next page.

A filter stays through a tab switch, a detail round trip and a reload. Opening
another store ends it. These keys are built in and cannot be rebound.

## Board Mode

- `left` — move to previous column
- `right` — move to next column
- `up` — move up within the current column
- `down` — move down within the current column
- `pgup`, `pgdown` — move one page within the current column
- `home`, `end` — move to the first or the last row of the current column
- `enter` — open selected issue in detail mode
- `alt+r` — manually reload board data immediately

The Done column loads the next page of closed issues by itself when the
selection comes near the end of the loaded rows.

## Docs Mode

One column listing every `doc`-type issue, open and closed — closing a doc
archives it. Docs are not work, so they never reach the Ready or In Progress
columns; this tab is where they are browsed. On a terminal 100 columns wide or
more, a Preview pane beside the list shows the selected doc as you move. Docs
mode reuses the board keymap:

- `up`, `down` — move up or down
- `pgup`, `pgdown` — scroll the preview a page; without the preview, move one page
- `home`, `end` — move to the first or the last doc
- `enter` — open selected doc in detail mode
- `alt+r` — manually reload the docs list immediately

## Agents Tab

Every agent of the project, in two groups: `Linked`, the agents linked to an
issue, and `Not linked`, the live agents linked to none. Each agent is two lines:
its name, its status and what it does, then its tab and the ID and title of its
issue. A long name is cut; the status stays. A labelled agent that no longer runs is `gone`; it is listed only on an
open issue. Without an agent the tab says why: no agent host, no project path,
the path not accessible, the path is no revier project, or the error revier gave.
Until revier first answers, the list shows placeholder rows.

Type to filter the agents: every word must be in the agent's name, its tab or
what it does, or in the ID or title of its issue. `esc` clears the filter.

From 100 columns the Agent pane stands beside the list. It shows the selected
agent: its status and what it does, its issue, its tab and session, and the last
thing it said, which revier reads once the selection rests on the agent and again
when the agent moves on to other work. A `gone` agent has nothing to read.

- `up`, `down`, `home`, `end` — move
- `pgup`, `pgdown` — scroll the Agent pane; without the pane, move a page. The
  wheel over the pane scrolls it too
- `enter` — bring the selected agent to the front; resume a `gone` one first,
  and the legend reads `enter resume`. A resume takes seconds: a toast says it
  started, the spinner turns until it ends, and a second `enter` meanwhile opens
  no second tab
- `alt+x` — close the selected agent; one that runs, needs you, has a prompt
  without an answer or can be the one that starts now asks first.
  On a `gone` agent it unlinks the agent from its open issues, and the legend
  reads `alt+x unlink`; while its resume runs it unlinks nothing, and a toast
  says so. A closed or unlinked agent leaves the tab and the Details pane at
  once
- `alt+o` — open the issue the selected agent is linked to in detail mode;
  `esc` there returns to the tab. The legend names it only on a linked agent
- `alt+r` — read the linked issues again and ask revier for the agents at once

A click selects an agent and a second click brings it to the front. Edit,
comment, close and copy ID act on the issue of the selected agent.

## Store Search

`alt+f`, or the `search` button on the menu bar, opens the store search from a
tab or from detail. It is not a tab: no tab is marked while it is up, and the
`search` button on the menu bar is lit instead. It asks the store when you stop
typing, and it also finds an issue through its description;
the filter of a tab reads only the titles and IDs of the rows already loaded.

- type, `backspace`, `ctrl+w`, `ctrl+u` — edit the query, as in the filter; the search runs a moment after the last key
- `ctrl+t` — switch between open issues and all issues. Opened with `alt+f`, the
  search starts on open issues; the column title reads `Results · open` or `Results · all`
- `up`, `down`, `pgup`, `pgdown`, `home`, `end` — move in the results
- `enter` — open selected result in detail mode; `esc` there returns to the results.
  While a search is still running or about to run, `enter` waits for it and opens the result it
  selects; any other key, a click or the wheel before that cancels the wait
- `alt+r` — run the search again
- `esc` — clear the query; with an empty query, return to where the search was opened from
- `tab`, `shift+tab` — leave the search for a tab

Opened with `alt+f`, with an empty query, the search lists the open issues. A search returns at most
100 issues; the header reads `100 of M` when the store holds `M` matches. The
matched words are marked in the title and the ID, so a result found through its
description carries no mark. Edit, comment, close and copy ID act on the
selected result.

A query link (`taskmgr-ui 'taskmgr://<store>/query?q=…'`) opens the search with
the link's filter instead: an empty query lists what the link selects, the
link's `all` sets the scope, and the column title names the expression,
`Results · <expression>`, or `Results · all · <expression>`. Typed text narrows
that result. Leaving the search with `esc` or `tab` drops the filter, and
`alt+f` then opens the plain search.

The movement, `enter` and reload keys are the board's and follow a rebind of
them. `ctrl+t` is built in and cannot be rebound.

## Detail Mode

The line of view tabs is not drawn in detail mode: the issue has that row.
`tab` and `shift+tab` still leave detail for a tab. While the issue loads, the
spinner stands in the first cell of the menu bar.

- `left`, `right` — move focus between Dependencies, Content and the comments; an issue without a comment has no comments stop
- `up` — scroll up one line in the focused pane; in Dependencies, move the cursor
- `down` — scroll down one line in the focused pane; in Dependencies, move the cursor
- `pgup` — page up; in Dependencies, the cursor stays on a row the page draws, and moves one relation when the page draws only a group heading
- `pgdown` — page down; in Dependencies, the cursor stays on a row the page draws, and moves one relation when the page draws only a group heading
- `home` — jump to top; in Dependencies, the first relation
- `end` — jump to bottom; in Dependencies, the last relation
- `enter` (Dependencies focused) — open the highlighted related issue

The Details pane shows the issue's fields and the agents linked to it. It takes
no focus and no key, and does not scroll: on a short screen it counts the rest
on its bottom border. Change a field in the issue editor (`alt+u`). A click on the row
of an agent switches to the Agents tab with that agent selected.

The comments stand at the end of the Content pane, newest first, each under a
bold line with its author and time, with a rule between two of them. With the
comments focused, the selected comment carries the selection bar:

- `up`, `down` — the comment above or below
- `home`, `end` — the first or the last comment
- `pgup`, `pgdown` — scroll the pane; the cursor moves to a comment the page draws when its comment leaves it. A page that draws only the space between two comments moves the cursor to the next comment that way. A page that draws only the description moves the focus to Content, so `pgup` scrolls on to the top
- `enter` — edit the selected comment, in the issue editor
- `alt+d` — delete the selected comment, after a yes in a dialog

An edited comment gets a new time and your name, so it moves to the top.

The buttons in the Content pane each show the key that does the same, and a
click presses it: `agent` (`alt+i`) and `edit` (`alt+u`) on the first line, the
line of the issue's ID, `add` on the `Comments` heading (`alt+a`), and `edit`
(`enter`) and `delete` (`alt+d`) on the first line of the selected comment. Each
stands at the right end of its line. A pane too narrow for a button leaves it
out; an ID line too narrow for both of its buttons drops `agent` first. The key
still works.

An agent is linked to an issue by an `agent-session:<session>` label, which a
prompt in the agent window writes. A live agent whose revier
session wrote a comment on the issue is linked too, but only while the issue is
In Progress: in detail mode, on the board and on the Agents tab.
taskmgr-ui asks `revier` for the live agents every few seconds while its
terminal has the focus. While it has not, it asks nothing; when the focus comes
back, or you press a key or click in it, it asks once if it skipped an ask
meanwhile. A window without the focus, such as a split beside the agent you
type in, shows the agents of the last ask. The Details
pane lists the linked agents in an `Agents` group, one line each: its status
— `running`, `idle`, `needs you`, or `gone` for a labelled agent revier does not
list — then its name. An issue changed since the last ask shows no `gone`
agent until the next ask: a label written since may name an agent revier runs. A long name is cut; the status stays. The Agents tab lists every agent of the project. On the board, a card of any
column that a live agent is linked to carries the agent mark after its status,
or after its priority where the column already says the status, green while the agent runs, grey while it is idle and orange while it needs you.

When revier is not on the `PATH`, or the project is no revier project, the live
agents are not known: no labelled agent is listed, none is offered for resume,
and no card carries the mark. The Agents tab says which of the two it is. The
agent window still opens, and a start fails with a line in its transcript.

A resume, a close or an unlink of an agent runs to its end and is reported after
a store switch too.

`left`, `right` and `enter` are built in and cannot be rebound.

## Issue Editor

One full screen writes an issue: `alt+n` opens it empty, `alt+u` on the selected
issue, `delete` on the selected issue with the status on `closed`. It has a row
for the title, the status (not on a new issue), the type, the priority, the
assignee and the labels, and the description as text of many lines below them.
For a comment (`alt+a`, or `enter` on a comment in detail) it has the text
alone.

| Key | Does |
|---|---|
| `tab` / `shift+tab` | next / previous field or button |
| `down` / `up` | next / previous field; in the text they move the cursor, `up` on its first line goes to the field above and `down` on its last line goes to `Save` |
| `left` / `right` | step Status, Type or Priority through the store's values; on a button, the other button |
| `enter` | in the text: a new line; elsewhere: the next field, or press the button |
| `pgup` / `pgdown` | in the text: a page |
| `ctrl+s` | save |
| `esc` | leave without a save; the typed text is dropped without a question |

- Status, Type and Priority show their value between `‹` and `›`: you step them,
  you do not type them. Labels are typed with commas between them.
- A `Reason` row appears under the status while it is `closed`. Saving then
  closes the issue with that reason. On an issue that is already closed the
  reason is shown and cannot be changed; step the status to another value and
  save to reopen it.
- When the issue was closed elsewhere while the editor is open, a save that changes
  the status is refused, and that close keeps its reason.
- Only the fields you changed are written. With no change the toast reads
  `No changes saved`.
- When the store refuses the save — an empty title, a description a store hook
  rejects — the editor stays open with what you typed, and the refusal stands
  in red above the form. Correct it and save again.
- While a save runs the buttons read `Saving…` and only `ctrl+c` and help do
  anything.
- Pasting with the terminal's own paste types the text. `alt+h` and `ctrl+c`
  work as everywhere; every other `alt+` letter does nothing here. `alt+left`
  and `alt+right` move by a word, `alt+backspace` and `alt+delete` delete one.
- A tab character in a description you change is saved as 4 spaces.

`ctrl+s` can be rebound (`save_edit`); the other keys of the table are built in
and cannot. `esc` follows the shell's `escape`.

## Store Picker

The full-screen list of every central task store registered on this machine,
opened with `alt+s` from any tab. A local `.tasks` store is not listed: open one by
starting `taskmgr-ui` in its project. The picker reuses the board keymap:

- `up`, `down` — move up or down
- `pgup`, `pgdown` — move one page
- `home`, `end` — move to the first or the last row
- `enter` — open the highlighted store; the app switches to it and shows its board
- `alt+r` — re-read the registry
- `esc` — return to the tab you opened it from, or quit when no store is open

When `taskmgr-ui` starts somewhere with no task store, it opens on the picker
instead of exiting. Until you open a store from it, only `esc`, quit and help
do anything. Two rows at the top of the list offer to create a local or a
central store for that directory: select one and press `enter` to fill in its
name and ID prefix.

## Configuration Screen

The full-screen list of settings, opened with `alt+c` or the `config` button on
the menu bar, from a tab, the store search or detail. It does not open from the
store picker. The section Appearance has two rows: `theme` and `glyphs`.

With `--ui=both` a second section, Web interface, shows the current address of
the web interface. The line is read-only: no key moves to it, and a mouse drag
over it copies it. A window too narrow for the address says how many columns it
needs.

- `up`, `down` — move between the rows
- `left`, `right` — step the value of the row back or forward; the list wraps at both ends
- `enter` — step the value forward, as `right` does
- `esc` — return to where you opened it from
- `alt+h`, `ctrl+c` — help and quit, as everywhere

`up` and `down` follow the board keymap. `left`, `right` and `enter` are built
in and cannot be rebound. Every other key does nothing here, and the mouse only
selects text.

A change shows at once and is written to the config file at once; the line
under the title names that file. The file keeps its comments, its order and
its layout: only the one value changes, and a missing `ui:` section or key is
added. A file that does not exist yet is created.

When the file cannot be changed safely, nothing changes and a toast reads
`Config not changed:` with the reason, which ends in `change it by hand`. This
happens, for example, when `ui:` is written as `ui: {}` on one line without the
key, when the value uses a YAML anchor or alias, or when the file no longer
loads.

## Help

`alt+h`, or the `help` button on the menu bar, opens help from any screen, the
store picker and the configuration screen included. It is a full screen: every
key in sections, by what the keys act on, with the keys as your config binds
them. The keys of a dialog, of the issue editor, of the configuration screen
and of the agent window each have a section.
A description too long for the screen goes on in its column on the next line.
When help is taller than the screen, its first row reads `… (N earlier)` and
its last `… (N more)`: the lines above and below the screen, counted in lines,
without the line under the mark.

- `up` / `down` — scroll one line
- `pgup` / `pgdown` — scroll one page; a page opens at the start of an entry
- `home` / `end` — jump to the top or the bottom
- `alt+h`, `esc` — close it and return to the screen it opened over; it opens at the top again

The scroll keys are the Detail Mode scroll keys and follow a rebind of them.
Every other key does nothing while help is open, `ctrl+c` included: close help
first.

## Modal Dialogs

Two dialogs are left: the form that creates a store, from the store picker, and
the question before a comment is deleted. The delete question, and the question
before a busy agent is closed, open with `Cancel` focused: `enter` alone deletes
or closes nothing, and `y` confirms.

- `tab`, `down` — move to next field
- `shift+tab`, `up` — move to previous field
- `left` — move button focus left
- `right` — move button focus right
- `enter` — advance from input focus, or confirm on button focus
- `esc` — cancel any modal
- `y` — submit when button row is focused
- `n` — cancel when the button row is focused

## Mouse

The mouse does what the keys above do. It has no bindings to configure and
cannot be turned off: the app takes every click, wheel notch and plain drag.
**Hold `shift` and drag** to select text with the terminal's own selection
instead.

- The selected row carries a band of colour across its width. The row under the
  pointer carries a quieter one, a step nearer the background. A 256-colour
  terminal draws the band under the pointer in a grey, so the two stay two
  shades. A 16-colour terminal has no shade for it: the row under the pointer
  is not marked there, a tab changes its text colour and a button's label turns
  bold.
- A tab or a menu-bar button under the pointer is lit by a band that covers the
  space on each side of it: over the band a tab's text brightens and a button's
  label turns bold. A click anywhere on the band counts.
- **Click a row** to select it. **Click it again** within 0.4 s to open it, as
  `enter` does: an issue, a doc or a search result opens in detail mode, a row of
  the detail Dependencies pane navigates to that issue, a store picker row opens
  that store.
- **Click a view tab** — Board, Docs, Agents — to switch to it. **Click `agent`**
  at the right end of the tab line to open the agent window, as `alt+i` does.
- **Click a button** on the menu bar, the first line — the name of the open store, `search`,
  `reload`, `config`, `help`, `quit` — to do what the key shown beside it does. The store's name
  opens the store picker. `reload` reloads the view on screen. `config` opens the configuration
  screen, which takes keys only.
- **Click the Dependencies or the Content pane** in detail mode to focus it. **Click a comment** to select it.
- **Click a button** in the detail Content pane — `agent` and `edit` on the ID line, `add`,
  and `edit` and `delete` on the selected comment — to do what the key shown beside it does.
- In the issue editor, **click a field** to put the cursor in it and **click `Save` or `Cancel`**
  to press it. The wheel over the text moves its cursor three lines a notch.
- **Wheel** over a list moves its selection one row a notch. On the board that is
  the column under the pointer, which takes the focus.
- **Wheel** over the detail Content pane, the Docs Preview, the Agent pane, or on the help screen,
  scrolls it three lines a notch; with the comments focused, the cursor follows as on `pgup` and `pgdown`. A click on the Docs Preview does nothing. Help on a terminal under 10 rows scrolls
  fewer, so no line is skipped.
- While a dialog is open, the mouse reaches nothing under it: a dialog takes
  keys only. On the help screen the wheel scrolls and a click does nothing.
- **Drag** to select a box of text; `esc` during the drag drops it. The box can
  cross panes and overlays, and the screen holds still under it until you let
  go. A drag that runs into the blank margin stops the box at the last drawn
  cell.
- Letting go sends the text to the clipboard through the terminal, with the
  OSC 52 sequence, and opens a menu beside the pointer headed `Sent N
  characters to the clipboard`. The app cannot tell whether the terminal took
  it. A terminal or multiplexer that ignores OSC 52 leaves the clipboard as it
  was: **hold `shift` and drag** there, and copy with the terminal.
- The menu offers, in this order, to ask the agent about it, to search the
  store for it, to quote the text in a new comment on the selected issue, and
  to close; each entry has an icon of the glyph set. `up`/`down` and
  `enter` or a click choose; `esc` or a click outside closes it, and the click
  outside does nothing else. Quote, ask and search are off on screens where
  they would drop work in progress, such as the issue editor, and while the agent
  window says `reading…`. Ask is off
  where no agent can start, for example without revier.
- Ask the agent about it opens the agent window with the text as a chip. Text
  selected inside the window goes to the conversation on screen. Quote and
  search hide the window first. Switch stores before the agent answers and the
  answer shows when you come back to the store and open that conversation.
- Quote and search leave out the pane borders, the selection bar and the
  indent the screen adds; the clipboard gets the box as drawn. They are off
  for a box of borders alone. A resize during a drag drops the box and
  copies nothing.
- The menu opens on the side of the pointer away from where the drag began,
  so it does not cover the box.

## Notes

- On a terminal wider than 100 columns the app leaves blank columns at the
  sides, and on one higher than 24 rows a blank row above and below, whatever
  its width. The margin takes the first 4 columns over 100 and the first 2 rows
  over 24, so the app is never drawn narrower or shorter in a larger window.
  From 104 columns it is 2 columns on each side, and from 26 rows a row above
  and below. A terminal of 100 columns or fewer has no blank columns, and one
  of 24 rows or fewer no blank rows. A click in the margin does nothing.
- Keybindings are context-specific. The same key may do different things in
  shell, board, detail, and modal contexts.
- `tab`/`shift+tab` belong to the view tabs everywhere except in a modal and
  in the issue editor, where they move between fields, and in the agent window,
  where `tab` completes a command — each takes keys before the shell sees them. From the store search and from detail they leave it for
  a tab.
- Modal `y`/`n` behavior exists in addition to the configurable modal keymap.
- The startup-error screen also quits on `q`.
- An `esc` pressed while the issue editor is still opening cancels it and leaves
  the filter as it is. So does any other key, a click, the wheel or a drag that
  selects text.
- A terminal sends `alt+u` as `esc` followed by `u`, so `esc` and a letter that
  reach the app together are read as the `alt+` key: `esc` then a quick `u`
  opens the editor where you meant to clear the filter and type. A local
  terminal keeps them apart. Under tmux set `set -sg escape-time 10` or lower
  (the default since tmux 3.5); over a slow link, clear the filter with `ctrl+u`.
- Data views refresh by themselves when the store changes, whoever wrote it — the
  `taskmgr` CLI, an agent, another `taskmgr-ui` — also while the terminal is not
  focused. A change that arrives under a dialog or the help screen shows when it
  closes. Where the store cannot be watched, they refresh when the app regains
  focus and once a minute. `--no-auto-refresh` turns all three off; `alt+r` reloads
  at once either way.

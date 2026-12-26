# Web Interface

`taskmgr-ui` can show the issues of a store in a browser on the same machine. It does what the
terminal interface does: it shows and changes issues, starts launchers, and works with coding agents.
The page **Help** in the browser says what each page does.

## Start

Run it in a project, as you run the terminal interface:

```bash
taskmgr-ui --ui=web
```

It prints an address and keeps running. No browser opens by itself.

1. Open the address, such as `http://<name>.localhost:8275/?token=<token>`, in a browser on this
   machine. The board shows. In a directory with no store, the page **Stores** shows instead: open a
   central store there, or create a store for the directory.
2. Bookmark the board. Its address, `http://<name>.localhost:8275/board`, stays the same and holds no
   token.

`--ui` has three values:

- `tui` — the terminal interface, the default. No port opens.
- `web` — the web interface alone, until you stop it.
- `both` — the two in one process. Each has its own open store. A store you open in one does not change
  the other.

A `taskmgr://` link as the argument prints the address of its issue or search.

## Port

The port is 8275, so that a bookmark keeps working. When it is in use, the start fails and says so.
Choose another one with `--port`:

```bash
taskmgr-ui --ui=web --port=8300
```

A bookmark holds the port: start with the same `--port` each time. `--port=0` takes a free port, which
is another one at each start.

## Log in

The token in the printed address logs one browser in, once. The next address, with a new token, is:

- with `--ui=web`, the last line in the terminal
- with `--ui=both`, on the configuration screen of the terminal interface (`alt+c`); a mouse drag over
  it copies it

Open that address in a second browser to log it in too. A browser that is logged in needs no token, also
after a restart of taskmgr-ui: open your bookmark. The login lasts 30 days from the last page you opened.
After that, open a new address.

The name in the address and the login are in one file, `$XDG_STATE_HOME/taskmgr-ui/web/login.json`
(`~/.local/state/taskmgr-ui/web/login.json` when `XDG_STATE_HOME` is not set).

All running copies of taskmgr-ui share this login. A copy reads the file only when it starts.

**To log every browser out**, stop every running taskmgr-ui that has a web interface, delete that file, and
start again. A copy that still runs keeps the old login. The address then has a new name, so make a new
bookmark. The start also asks you to delete the file when it cannot be used, for example because other users
can read it.

## Stop

- `--ui=web`: press `ctrl+c` in its terminal, or close the terminal. It waits up to 10 seconds for a
  write or an agent start to end; a second `ctrl+c` ends it at once.
- `--ui=both`: quit the terminal interface.

An open page then says that it has no connection, and goes on when taskmgr-ui runs again. A form keeps
the text you typed.

## Browsers

Chrome and Firefox are checked, on Linux. Safari is not. The browser must lead names under `.localhost`
to this machine, and the pages need JavaScript.

## What differs from the terminal interface

- You move a card by drag, or with **Move to** in its menu. In the terminal interface the field Status of
  the issue editor does this.
- The key bindings of the config do not apply. `tab`, `enter` and `esc` work as in every web page, and
  `ctrl+enter` sends a form.
- The agent window is a panel beside the page. In a browser window below 1000 pixels it stands over the
  page, and **Hide** gives the page back. `enter` sends the prompt and `shift+enter` starts a new
  line. A prompt that does not reach the agent comes back into the field, unless you typed another one.
- Outcomes show as notices at the bottom left. A success goes away by itself; an error and an agent
  answer stay until you dismiss or open them.
- A theme applies to every open page at once. With `--ui=both`, a theme you set in one interface shows in
  the other after the next start. The glyph set is for the terminal interface only.
- There is no quit button, and the browser copies selected text itself.

## Limits

- **Another program can get your login.** While taskmgr-ui does not run, another program on this machine
  can take its port. Your bookmark, or a page still open, then sends the login to that program. It can use
  the login later, and can leave a script at this address that acts on the pages of taskmgr-ui. To end
  both, log every browser out as above and open the new address.
- The 30 days are a rule of the browser. A copied login works until you log every browser out as
  above.
- Another user of this machine who reads the printed address before you open it can use its token first.
  Your browser then says that it is not logged in. Log every browser out as above.
- A bookmark names a page and not a store: it opens in the store that taskmgr-ui has open.
- The page **Stores** lists the central stores only, as the terminal interface does. To return to a local
  `.tasks` store after you opened another one, start taskmgr-ui again in its project.
- A search or a filter holds 64 characters. The field takes no more.
- After a restart, a form with changed text cannot be saved. Copy the text and load the page again.
- A hidden tab gets no notice until you look at it. There are no desktop notifications.
- A text shows as plain text and not as Markdown, with the reason above it, when it is longer than 64 KB, has
  a line with 100 or more quotes or lists in each other, can make a table of more than 100,000 cells, or has
  links that repeat more than 1 MB of addresses and titles.
- Six visible windows use all connections that a browser gives to one address. Hidden tabs use none.
- With `--ui=both`, a closed terminal window ends taskmgr-ui at once, with no wait for a write.
- An agent start that takes longer than the 10 seconds at the stop goes on without taskmgr-ui, which
  keeps no record of it.
- On macOS, the port, the stop and `--ui=both` have no automatic test.

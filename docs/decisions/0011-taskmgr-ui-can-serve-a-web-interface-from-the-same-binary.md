# 0011: taskmgr-ui can serve a web interface from the same binary

`--ui` selects the interface: `tui` (the default), `web` or `both`. The web server runs in the
process of the app and opens the store through the SDK, as the terminal interface does
([decision 0001](0001-taskmgr-ui-opens-a-store-in-process-through-the-task-manager-go-sdk.md)): there
is still no daemon and no server to install. In `both`, each interface has its own active store,
and the server ends with the terminal interface.

The server is for one operator on one machine. It listens on both loopback addresses only, and each
request needs the login cookie, which a token gives, and passes a check of `Host` and `Origin`,
because the interface starts processes: without them another local user, or a web page in the browser,
could start one.

The host is a random name under `.localhost`, because a browser sends a cookie to every port of a
host: with `localhost`, each local server would get it. The name and a login key are made once and
kept in one file in the state directory, readable by the operator alone, so a bookmark and a login
survive a restart. The printed address holds a token that works once and ends with the process. It
sets a cookie that lasts 30 days and is renewed while it is used.

Accepted risk: while the app does not run, a local program on its port can receive the cookie, from
the bookmark or an open page, and use it later. It can also leave a service worker at the address. A
delete of the login file ends both at the next start.

The pages are Go templates with htmx and two small scripts of our own. Every asset is embedded in the
binary; the build needs no Node and a page loads nothing from the network.

Decisions 0005 and 0006 are about the terminal interface only. Of 0002 and 0003, the web interface
keeps the rule and not the terminal screen: a store switch needs no restart, and one form edits all
fields of an issue with its description. A card can also be moved to another column by drag, which
writes its status only and asks for a reason on a close.

Rejected: a JavaScript application over a JSON API, because it adds a second toolchain and moves
behaviour out of the Go code that both interfaces share.

Rejected: the terminal interface in a browser through a web terminal, because it stays a terminal
screen and gives no web interaction.

Rejected: a key that starts the server from the running terminal interface, because a restart with
`--ui=both` does the same.

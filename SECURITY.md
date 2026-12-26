# Security Policy

## Reporting a vulnerability

Please report security vulnerabilities **privately**. Do not open a public
issue for a suspected vulnerability.

Report only through GitHub's
[private vulnerability reporting](https://github.com/hk9890/task-manager-ui/security/advisories/new)
("Report a vulnerability" under the repository's **Security** tab).

Please include:

- A description of the issue and its impact.
- Steps to reproduce (commands, inputs, environment).
- The affected version or commit.

You can expect an initial acknowledgement within a few days. Once a fix is
available, a patched release will be published and the reporter credited unless
anonymity is requested.

## Supported versions

This is an early-stage project. Security fixes are applied to the latest
released version on the `main` branch. Older tagged releases are not
back-patched.

## Scope

`taskmgr-ui` is a local terminal application that reads and writes a file-based
task-manager store and can launch external tools configured by the user. That
store is not always in the project directory: it is either a local `.tasks/`
directory or a central store under `~/.taskmgr`, selected by `--store-name` or
by the registry. Of particular relevance:

- **Launcher commands** run external processes using user-provided
  configuration. Treat your config file as trusted input.
- The app makes no network calls of its own at runtime. With `--ui=web` or `--ui=both` it listens on
  the loopback addresses only, and answers only a browser that logged in with the printed address.

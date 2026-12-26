# Documenting

The generic standard — which file owns what, and how a project doc is written — is the
`instruction-writing:writing-project-docs` skill. This file records only the delta, and wins where
the two disagree.

All five gates below scan the **git-tracked** set (`git ls-files`), not the working tree, and run
under `mise run ci` rather than the unit suite because they shell out to `git`. So `git add` a new
doc before `mise run ci`, or the gates never see it.

## The citation gate

`TestDocsCiteLivePaths` (`internal/testing/hygiene/doc_citation_hygiene_integration_test.go`) fails when a
tracked Markdown file cites a path under `internal/`, `cmd/`, `scripts/`, `docs/` or `.github/` that
does not exist.

- **Cite a symbol, never a line number.** `path:42` and `path#L42` both fail the gate. A line anchor
  survives no edit above it, and no check can see that it moved, because the file still exists.
- An unexported Go symbol may be cited, against the standard's *Anchors* rule: the name is the search
  term that finds the code.
- A citation carrying a `*` passes when the shape still matches something, so `internal/mode/*` is
  fine.
- The gate proves cited paths resolve. It cannot prove a *symbol* still exists — `constructRepository`
  outlived its rename in two docs — so read the code when you cite a function.
- The gate checks a path written from the repository root, in Markdown only. A record link from a
  doc under `docs/` (`decisions/NNNN-…`), in a workflow file or in a Go comment is not checked: run
  `rg -n 'decisions/NNNN' docs .github cmd internal` when you replace a record.

## The anchor gate

`TestDocsLinkAnchorsResolve`, in the same file, fails when a Markdown link points at a `#fragment`
that names no heading in the target document — which the citation gate cannot see, because the
target file still exists.

- Fragments are matched against GitHub's slug rules: lowercased, punctuation dropped, spaces
  hyphenated. `## Launcher interpolation/context surface` is `#launcher-interpolationcontext-surface`
   — the slash vanishes rather than becoming a separator.
- Links inside fenced code blocks are skipped, so an example link is never a build failure. A fence
  that nothing closes fails the gate: it hides every link after it.

## The tracker-ID gate

`TestNoLeakedLocalTrackerIDs` (`internal/testing/hygiene/tracker_id_hygiene_integration_test.go`) scans tracked
`*.go` and `*.md` files and fails on a `taskmgr` issue ID.

- Name the behaviour, not the issue key. A reader outside this machine cannot resolve a store-local
  issue ID, and the store it points into is not in the repository. The gate matches the ID shape
  itself, so a placeholder in prose fails it too.

## The package-map gate

`TestOverviewMapsEveryInternalPackage` (`internal/testing/hygiene/overview_package_map_integration_test.go`)
fails when a tracked package under `internal/` is not named, as a word, in the layout block of
[OVERVIEW.md](OVERVIEW.md).

- Add a line for a new package to the layout block, in its place in the tree.
- A package the map leaves out on purpose goes into `unmappedPackages`, in that file, with the
  reason.

## The log-message gate

`TestMonitoringNamesEveryLogMessage` (`internal/testing/hygiene/log_message_hygiene_integration_test.go`)
fails when the message of an `Info`, `Warn` or `Error` log call does not stand between backticks in
[MONITORING.md](MONITORING.md). A line break inside the message is fine there.

- A message that stays out of the doc on purpose goes into `undocumentedMessages`, in that file, with
  the reason.
- The gate reads a message that is one string literal in an `Info`, `Warn` or `Error` call. It does
  not see one that reaches the call through a variable, as in `Server.writeReadError`, one that is
  put together from parts, or one of a `WarnContext` or `Log` call, and it reads no DEBUG call.
- It cannot prove that an entry is still true, nor that its message is still in the code.

## Doc trees outside the canonical set

Adding a doc under `docs/` takes two registrations, in this order, or nothing will ever load it:

1. A `MUST read … before <action>` route in [AGENTS.md](../AGENTS.md).
2. An inline link from [CONTRIBUTING.md](../CONTRIBUTING.md) where a human needs it.

A record under [decisions/](decisions/) needs no registration of its own: the folder has both. Add
a path the record governs to the AGENTS.md route when the route does not name it.

[CODING.md](CODING.md)'s header table states which doc outranks which inside each area.

- [DESIGN-GUIDE.md](DESIGN-GUIDE.md) sits outside the canonical topic set deliberately: folding the
  interaction law into [CODING.md](CODING.md) would bury the implementation constraints an agent
  opens that file for, and this product *is* its terminal surface.
- [CONFIGURATION.md](CONFIGURATION.md) is a reference for a data format — the config file, keybinding
  resolution, and the launcher interpolation surface — which is why it is separate.
- [user-guide/](user-guide/) is written for someone who runs `taskmgr-ui` and never opens this
  repository. It may name a source path only where the reader sets the thing themselves — the
  keybinding defaults cite `internal/config/keybindings.go` because that is what a config override
  replaces. A sentence there about behaviour says what [DESIGN-GUIDE.md](DESIGN-GUIDE.md) says
  about the same behaviour: change both in one edit.

## Decisions

What this repository has decided not to document, and why. Re-open one here rather than filling the
gap somewhere else. A decision about the product itself is a record in [decisions/](decisions/).

- **`CHANGELOG.md` stays.** The GitHub release notes are generated per release, but the tracked file
  is the one history readable from a checkout with no network.
- **No prose architecture doc.** [OVERVIEW.md](OVERVIEW.md) maps the packages and stops. The
  boundaries are stated once in [CODING.md](CODING.md)'s Core Architectural Rules and are blocking at
  review ([REVIEWING.md](REVIEWING.md)); a third copy in prose would drift from both.
- **The log-record list stays in [MONITORING.md](MONITORING.md).** The standard leaves a catalogue of
  log messages to code comments. An agent that reads a log starts from the message, not from the file
  that wrote it. [The log-message gate](#the-log-message-gate) and [REVIEWING.md](REVIEWING.md) hold the
  list to the code.
- **No manual gate list.** [CODING.md](CODING.md) says which gate enforces a rule and where that rule
  is written; `mise tasks` and `.mise.toml` say what each task runs. Restating a task body in prose
  is a copy that goes stale on the next edit.
- **No issue process.** How work is filed, claimed and closed is not this repository's to define, so
  its docs leave it out on purpose.
- **Every runbook that drives the built binary lives in [RUNNING.md](RUNNING.md).** Three behaviours
  — height-scaled closed limits, the selection bar following, Done-column pagination — need a store
  large enough to page. They are procedures for driving the product, not test policy, so TESTING.md
  links them rather than holding them.

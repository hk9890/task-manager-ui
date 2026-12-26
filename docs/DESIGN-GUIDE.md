# Design Guide

The interaction and rendering law for every surface under `internal/ui/` and `internal/mode/`.

Four rules here are gated — type/colour parity (`renderhelpers/type_style_parity_test.go`), the
tab strip's ownership of `tab`/`shift+tab`, and no action on a key a browse surface takes for
itself (both `internal/config/keybindings_test.go`; `internal/mode/search/model_test.go` pins the
reserved keys to the surfaces), and text cut only through `textutil`
(`internal/ui/shared/textutil/cut_rule_test.go`). The rest is held at review
([REVIEWING.md](REVIEWING.md)).

`modal` and `toaster` are the exception to the pure renderer of [CODING.md](CODING.md#layers) —
they carry Bubble Tea state of their own. `loading` is stateless but owns a message and a command
(`TickMsg`, `SpinnerTickCmd`); the frame counter lives in the shell. Every other package is pure.

## Colour roles

- Name a role from `internal/ui/styles/colors.go`; never write a hex literal or a palette colour at
  a call site.
- A role takes its colour in `applyPalette` (`internal/ui/styles/theme.go`), from the palette of the
  theme (`theme.Colours`, `internal/theme/theme.go`). That function is the only place a role gets its
  colour, so a new role is one declaration in `colors.go` and one line there, and it then holds in
  every theme.
- A new theme is one entry in `palettes` (`internal/theme/theme.go`), which says if it is dark —
  `styles.Dark` picks the glamour style that `markdownStyle` starts from.
- `styles.Apply` runs from `cmd/taskmgr-ui` before the first frame, and again on each change made
  on the configuration screen (`Model.applyConfigChange`, `internal/app/config_screen.go`). The
  roles are package variables with no guard, so call it under a running program from `Update`
  only, never inside a `tea.Cmd`: `View` reads them on the same goroutine.
- After an `Apply` of another theme or glyph set under a running program, clamp the scroll
  offsets as a resize does (`applyWorkspaceSizeToBrowseModes`, `detail.ClampScroll`): a light
  theme renders markdown in another glamour style and a glyph set draws tokens of another width.
  An `Apply` of another colour profile moves no width and needs no clamp.
- A test draws with `catppuccin-mocha` and the `unicode` glyphs, which the package starts on; one
  that applies another restores it in `t.Cleanup` and stays out of `t.Parallel`.
- The roles are grouped by what they mean, not by hue: text (`TextPrimaryColor`, `TextMutedColor`,
  `TextSecondaryColor`), shell chrome (`ShellTab*`, `ShellAction*`, `ShellHoverBgColor`,
  `ShellRuleColor`, `ShellFooterHelpColor`), the query line and its matches (`QueryAccentColor`,
  `MatchTextColor`), the full screens (`ScreenSubtitleColor`, `SectionHeadingColor`,
  `SettingLabelColor` on the configuration screen and the issue editor, and `ErrorTextColor` for
  the refusal of a save on the issue editor, the error of a board column, a failed read in the
  Docs Preview and the Agent pane, the load error of Detail, the listing error of the store picker
  and the title of the startup-error screen),
  borders and overlays (`BorderDefaultColor`, `OverlayBorderColor`, `BorderHighlightFocusColor`),
  buttons (primary / secondary / danger, each with a `Focus` variant), toasts
  (`ToastBorder{Success,Error,Info,Warn}Color`), the status of a live revier agent
  (`AgentRunningColor`, `AgentIdleColor`, `AgentAttentionColor`, resolved by
  `styles.AgentStatusStyle`), and the issue vocabulary below.
- One accent marks the screen: the focus colour, Mauve. Chrome sits below the content: the
  menu-bar labels and the legend descriptions are `TextSecondaryColor`-grade, the keys and counts
  `TextMutedColor`-grade, and the store's name is the one bright word of the bar.
- A full screen draws no hue of its own: its subtitle (`ScreenSubtitleColor`), a section heading
  (`SectionHeadingColor`, bold) and a setting label (`SettingLabelColor`) are
  `TextSecondaryColor`-grade.
- A priority that asks for no action takes `TextSecondaryColor` on the selection band: its own
  grey is too faint on `RowSelectedBgColor`.
- Focus on a pane or a column is `BorderHighlightFocusColor` on the border. Only the tabs, the
  `search` button while the search is up, the modal buttons and the Save and Cancel buttons of the
  issue editor carry a state on a background instead: the tabs and that button in the
  `ShellTabActive*` roles, each other button in its own `Focus` role. A button at rest is its label
  on the selection surface, Surface1 (`Button*BgColor`): the primary in `TextPrimaryColor`, the secondary in
  `TextSecondaryColor`, a danger button in `ErrorTextColor`. The focused one is `ButtonTextColor` on
  the focus colour, or on Red for a danger button: the one solid block of colour on the screen marks
  what Enter acts on. A row's
  background is not focus: it is the selection or the pointer (`RowSelectedBgColor`,
  `RowHoverBgColor`).
- The pointer lights what is under it one surface below the selection: on a true-colour terminal
  `RowHoverBgColor` under a row and `ShellHoverBgColor` under a tab or a menu-bar button are
  Surface0, and `RowSelectedBgColor` is Surface1, so both stand apart from the terminal
  background: lighter on a dark flavour, darker on latte.
- On 256 colours both hover roles are the grey of the ramp nearest to Surface0 (`greyRamp`,
  `internal/ui/styles/theme.go`), so the band does not depend on the palette entry the colour
  conversion picks for Surface0. On a dark flavour no other role is drawn in that entry.
- The 16 colours have no entry between the background and the selection, so both hover roles are
  empty there and draw no band. What is left under the pointer is the bold label of a button and
  the text colour of a tab; a row shows nothing.
- On a palette profile the terminal draws every other colour in the entry nearest to it, which can
  change with an update of the colour conversion library. `applyPalette` chooses the entry itself
  where a role must not depend on it. Red is the nearest entry
  of the 256-colour cube (`colourCube`), and on 16 colours bright red, or red on latte, so P0 and
  every error keep a hue. On 16 colours the selection surface is the grey next to the background,
  bright black, or white on latte, and the muted text is the other one of these two greys. The
  roles of Overlay1, such as a closed issue, are blue there. Every pair the
  chrome draws one on the other stays two entries, and the red roles stay red, in every theme
  (`TestEveryPairTheChromeDrawsStaysTwoColoursOnEveryTerminal`,
  `TestTheRedRolesStayRedOnEveryTerminal`, `internal/ui/styles/theme_test.go`).
- `styles.Apply` takes the colour profile for the two cases. `cmd/taskmgr-ui` reads the terminal's
  profile with `colorprofile.Detect` and passes it there and in `app.RuntimeOptions.ColorProfile`,
  which the configuration screen applies a theme on. The program detects the profile again when it
  starts; `Model.update` re-applies the theme when its `tea.ColorProfileMsg` reports another one.
- In true colour and on 256 colours the hover band is neither the selection band nor the entry of
  Base, which a row at rest stands on. On every profile a hovered tab and a hovered button differ
  from the ones at rest, and the key of a hovered button from its background
  (`TestHoverRolesStayDistinctOnEveryTerminal`, `TestTheKeyOfAHoveredButtonIsReadableOnEveryTerminal`,
  `internal/ui/styles/row_highlight_test.go`).

## The issue vocabulary

An issue's type, priority and status each render as a compact token plus a colour, resolved by
`styles.IssueTypeStyle`, `styles.IssuePriorityStyle`, and `styles.IssueStatusStyle`.

| Field | Token in the `unicode` and `ascii` sets | Source |
|---|---|---|
| Type | `B` bug, `T` task, `F` feature, `E` epic, `C` chore, `D` doc, `?` unknown | `renderhelpers.CompactIssueType` |
| Priority | `P0`–`P4` | `renderhelpers.CompactPriority` |
| Status | `OPN`, `IP`, `BLK`, `CLS`, `RDY`, `DFR` | `renderhelpers.CompactIssueState` |
| Status (dense rows) | `O`, `I`, `B`, `C`, `R`, `D` | `renderhelpers.CompactIssueStateNarrow` |

The `nerd` set draws each of the three as a one-cell icon instead (`glyphSets` in
`internal/ui/styles/glyphs.go`), and one icon serves both status widths.

- A list whose every row has one status says it once: a board column sets `Column.Status`
  (`core.BoardColumn.Status`, `internal/core/board.go`), and a card with that status leaves its token
  out (`RenderConfig.ImpliedStatus`). Only a status that differs is drawn, such as `BLK` in Not
  Ready. The Docs column implies open, so only a closed doc draws its status; the store search and
  Detail set none and draw every status.
- Priority takes a hue only where it asks for action: P0 and P1. P2 to P4 are the quiet grey of
  `IssuePriorityP3Color`.
- Status takes a hue only where it asks for attention. `OPN`, where every issue starts, is the grey
  of `TextSecondaryColor` (`IssueStatusOpenColor`). `IP`, `BLK`, `RDY` and `DFR` keep their hue, and
  `CLS` is the dimmer grey of a closed row.

Adding an issue type or status takes a token in every glyph set **and** a colour: one with a
distinct glyph but no distinct colour reads as unrecognised on the board.
`internal/ui/shared/renderhelpers/type_style_parity_test.go` pins both sets together — the status
half reads an explicit case in `CompactIssueState` as the signal, so a token that matches what its
default branch would derive counts as no token at all.

Reach for the `*Styled` variant (`CompactIssueTypeStyled`, `CompactPriorityStyled`, …) to render, and
the plain one for width math — a styled token carries escape bytes that break `len`-based arithmetic.
A renderer whose colour depends on its own state, such as a card's selection or a closed row's
recede, draws the plain token in a colour role itself (`priorityStyle`,
`internal/ui/shared/issuerow/row.go`).

## Glyphs

A marker that carries meaning comes from the applied glyph set, `styles.Glyphs`. The operator picks
the set — `nerd`, `unicode` or `ascii` — because a program cannot ask which font is loaded. The
column below shows the `unicode` set:

| Glyph | Means | Field of `styles.GlyphSet` |
|---|---|---|
| `▌ ` / two spaces | the selection gutter, always 2 cells wide; take it from `styles.SelectionPrefix` | `Cursor` |
| `⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏` | work in flight; draw it with `loading.Glyph` | `Spinner` |
| `❯` | the prompt in front of a query line | `Prompt` |
| `‹ ›` | either side of a value the operator steps through, on the configuration screen and the issue editor; and the columns a narrow board hides, on that side | `StepPrev`, `StepNext` |
| `← → ↑ ↓` | an arrow key in a key legend, through `styles.LegendKey`; two of them side by side, `←→`, through `styles.LegendPair` | `KeyLeft`, `KeyRight`, `KeyUp`, `KeyDown` |
| `✓ ✗ ℹ ⚠` | toast severity, in a toast only, in the colour of the toast's border | `ToastSuccess` and its siblings |
| `✦ ⌕ ❝ ×` | the icons of the selection menu's ask, search, quote and close, in front of the entry only | `MenuAsk`, `MenuSearch`, `MenuQuote`, `MenuClose` |
| `●` | a live revier agent works on the issue, in the colour of the agent's status; after the status token, or the priority where the column implies the status, of a card whose link label names the agent, in any column, and of an In Progress card the agent commented on; drawn only with an agent | `Agent` |
| the issue tokens above | type, priority, status | `IssueType`, `Priority`, `Status` |

- A new marker is a field of `GlyphSet` with a value in all three sets. A row marker that is not a
  letter token is one cell wide; a toast glyph may be two, and `glyphCells`
  (`internal/ui/toaster/toaster.go`) budgets for the wider. A spinner's frame count divides ten,
  the length of the shell's frame counter.

The rest is the same in every set, and each has one definition:

| Glyph | Means | Defined in |
|---|---|---|
| `…` | truncated content — one cell, so it keeps more text than `...` | `textutil.TruncateString`, `textutil.TruncateStringFront`, `textutil.MarkCut`; `legendCut` (`internal/ui/styles/legend.go`) where the legend drops hints; `capLines` (`internal/ui/toaster/toaster.go`) where a toast drops lines; `errorLines` (`internal/ui/issueedit/issueedit.go`) where the refusal of a save drops lines; `errorLines` (`internal/ui/board/board.go`) where the error of a column drops lines; `refusalLines` (`internal/ui/modal/modal.go`) where the refusal of a modal submit drops lines |
| `╭ ╮ ╰ ╯ ─ │` | a section border (a modal and the selection menu frame themselves with `styles.OverlayFrame`: the title in the top border, bold in `OverlayTitleColor`, the border in `OverlayBorderColor`, a note on the bottom border in `TextMutedColor`, each cut with `…` so that one dash stays on each side; a toast frames itself with `lipgloss.RoundedBorder()`) | `styles.FormSection` |
| `░` | skeleton loading bar, in every slot of a skeleton row | `issuerow.SkeletonGlyph` |
| `├─ └─ │` | comment output tree | `internal/ui/detail/comments.go` |
| `─` in `BorderDefaultColor` | the rule under the Content header, between two comments, and under the head of the Agent pane | `styles.ContentRule` in `internal/ui/styles/format.go` |
| `• ` | a list item of the Details pane | `internal/ui/detail/metadata.go` |
| `·` | separator between fields, between menu-bar buttons, between the buttons in a pane, between legend hints, and between the counts on a column's bottom border | inline at the call site; `styles.PaneButtonSeparator` in `internal/ui/styles/pane_button.go`; `legendSeparator` in `internal/ui/styles/legend.go` |

Spend a new glyph only when an existing one cannot carry the meaning, and define it next to its
siblings rather than inline at the call site.

Pick the **text-presentation** form of a symbol that has both — `ℹ` and `⚠`, never `ℹ️` and `⚠️`.
The emoji-presentation variant appends U+FE0F, which `lipgloss.Width` measures as two cells and a
terminal following wcwidth draws as one. The frame is then built a cell wider than it is drawn and
`overlay.Place` splices the line short, so the toast rendered as a broken box with no message.
`toaster.TestToastGlyphWidthsAgreeWithWcwidth` pins the two measures together for the toast set.

## Build from the shared chrome

- Frame every column, pane and shell with `styles.FormSection`. It owns the rounded corners, the
  title inlays (`TopLeft` / `TopRight`), focus colouring, and padding each line to the inner width.
- A `FormSection` title is text, not border: bold, `TextSecondaryColor`, and the focus colour
  while focused. `TopRight` and `BottomRight` are notes: `TextMutedColor`, never bold, in both
  states. Only the border and the title carry the focus.
- `FormSection` returns the literal string `too narrow` below width 6
  (`styles.MinFormSectionWidth`). From width 6 each border keeps both corners: a note that does
  not fit is left out, then the title is cut with `…`, so a caller passes its title and note
  uncut. A caller that needs a different degraded rendering handles the narrow case before calling.
- Draw a full screen that is text and not a list — help, the configuration screen, the issue
  editor — with
  `styles.Screen` (`internal/ui/styles/screen.go`), not with a box. It owns six things:
  - the title line in the menu bar's place: one space, the title bold in `TextPrimaryColor`, and
    the build version in `ShellFooterHelpColor` flush right, left off when fewer than two cells
    separate the two;
  - the `styles.InsetRule` the shell has under its bar, on the same cells, so the rule does not
    move when the screen opens;
  - the subtitle, one cell in, in `ScreenSubtitleColor`: one line that says what the body is;
  - a `styles.Rule` under the subtitle, from the screen's first cell to its last;
  - the body, `styles.ScreenBodyRows(height)` rows of it. A line wider than the screen ends at the
    last cell with no `…`: a renderer wraps the line or cuts it with the mark itself;
  - the key legend on the last line, one cell in. Build it with `styles.KeyLegend` at
    `styles.ScreenTextWidth(width)`.
- Open a section of such a screen with `styles.SectionHeading`: the title bold in
  `SectionHeadingColor`, a space, and a `styles.Rule` to the width passed. Put a blank line between
  two sections.
- A full screen has two left edges: the title, the subtitle, every section heading and the legend
  one cell in; the text under them in the fourth cell, after a selection gutter in the second.
- A divider inside a list is `styles.ListDivider`: after the selection gutter, the text in
  `TextMutedColor`, a space, and a `styles.Rule` that ends one cell short of the edge. The age
  divider of a board column is one, and so is a group head of the Dependencies pane and of the
  Details pane of Detail, a group of the Agents tab, and the head of the list in the agent window. A heading
  inside a pane of text is `styles.GroupHeading`: bold, `TextMutedColor`, no rule. `Last message`
  in the Agent pane is one.
- Inside a pane every line of text starts after the 2-cell selection gutter, in the column of the
  pane's title and of a list's row text (`styles.AfterGutter`). Only a rule runs from border to
  border. The Content pane of Detail, the Docs Preview and the Agent pane follow this rule. The
  issue title in the Content pane and the Preview is bold in `TextPrimaryColor`. Their headings
  (Description, Notes, the Comments heading) are `styles.GroupHeading`.
- A closed issue recedes in every row: its title is `TextSecondaryColor` and its priority
  `TextMutedColor`, except while it is selected (`RenderCompact`, `RenderReferenceCompact`). The
  type letter keeps its hue.
- `ui/shared/issuerow` is the single compact issue-row renderer for every issue list. Row rendering
  stays there.
- A row in a list is two lines: what it is, then its details, dimmer. `issuerow.RenderCompact`
  draws the type and the title over the priority, the status unless the list implies it, and the
  ID; `ui/storepicker` draws a store's name and status, or what a create row does, over its
  project path, muted, and `TextSecondaryColor` on the selection band. A list that scrolls, counts or hit-tests its rows reads `issuerow.Height` (the
  picker its own `rowLines`) rather than assuming a line. A relation
  in a detail pane is the exception, `issuerow.RenderReferenceCompact`: those panes are a few rows
  tall.
- `ui/board` is the one list container. The docs tab and the store search are each a board column
  by another name, so they draw through `board.Render` with a single `Column` rather than growing a
  renderer of their own. Each takes the content lines its column holds from `board.ContentRows`,
  which subtracts the list head and the two borders; none repeats that arithmetic. Both hold a
  `rowlist.List` (`internal/mode/rowlist`) for the selection, the scroll offset, the move keys and
  the mouse. The Agents tab is the exception: its rows are agents in two groups under list
  dividers, not issues, so `ui/agents` draws its own box and counts its own `RowLines`.
- A pane beside a list is `board.State.Aside`, drawn `AsideWidth` cells wide right of the columns,
  under the list head, at `board.ColumnHeight`; the columns share what it leaves, and `HitTest`
  reports no column on it. Size the two with `styles.SplitWidths`: the list a third of the screen,
  held between 40 and 56 cells, `styles.SplitGap` between them, and the list alone below
  `styles.SplitMinWidth`. [The Docs tab](#the-docs-tab) is the one user.
- `ui/detail` renders the issue detail; it is separate from compact row rendering by design.

### A button in a pane

A menu-bar button is about the surface; a button in a pane is about what that pane shows. Detail
has its buttons in the Content pane: `agent` and `edit` on the ID line, the first line of the pane,
`add` on the Comments heading, and `edit` and `delete` on the header line of the selected comment.
The Details pane may hold buttons and clickable rows too; its
one clickable row today is the row of an agent
([A clickable row in the Details pane](#a-clickable-row-in-the-details-pane)).

- Draw it with `styles.PaneButton` (`internal/ui/styles/pane_button.go`): the two runs and the roles of a
  menu-bar button, `" label "` in `ShellActionColor` and `"key "` in `ShellFooterHelpColor`.
- It shows the key that does the same, read from the binding; `enter` on a comment is built in
  and spelled out. The button is a second way to reach the action, never the only one.
- Under the pointer both runs take `ShellHoverBgColor` and the label turns bold, as on the bar
  (`State.Hover`).
- Put buttons at the right end of a line with `placeButtons`, joined by `styles.PaneButtonSeparator`, so
  the last cell of every button line is the same column: `edit` on the ID line ends where `add`
  ends (`TestTheEditButtonEndsInTheColumnOfTheAddButton`, `internal/ui/detail/comments_test.go`).
  It draws none when fewer than `buttonTextFloor` cells would stay for the text. The ID is never
  cut for a button. The width alone picks the ID line's set — `agent` and `edit`; else `edit`;
  else none (`placeIDLineButtons`) — so no button comes or goes with the agents of the issue.
  Place the buttons of one line with one `placeButtons` call.
- `HitTest` reads the cells `placeButtons` returned, through `renderContentPaneLines`, so a click
  lands on the button that is drawn.
- A pane border holds no button.
- The ID line, the title and the rule under them stay at the top of the Content pane while its
  body scrolls, so the issue and its `agent` and `edit` buttons stay on screen. The Docs Preview
  pins the same three lines. A pane under `pinMinRows` inner rows scrolls them with the body.
- A page key moves the Content pane by the rows of its body under the pinned lines, less one
  (`ScrollOffsets.ContentInnerHeight`), as the Preview does (`detail.PreviewPageRows`). It moves
  the Dependencies pane by its inner rows less one. A page skips no line.
- A pane in skeleton state draws no button and reports none.

### A clickable row in the Details pane

The Details pane of Detail shows the fields of the issue and the agents linked to it, and it may
carry buttons and actions on what it shows. It takes no focus, so a click there acts at once: one
click runs the row, no first click selects it.

- A row of the `Agents` group is clickable. A click switches to [the Agents
  tab](#the-agents-tab) with that agent selected (`ActionSelectAgent`, `Model.selectAgent`,
  `internal/app/agents.go`). The request names the agent by its session
  (`mode.RequestAgentCmd`), so the click acts on the row that is drawn.
- The keyboard path to the agent is the tab cycle to the Agents tab, where `launch_agent` opens
  the agent's conversation in [the agent window](#the-agent-window). Every new action in the pane
  needs a key or a menu entry that does the same, as a button in a pane does.
- Under the pointer the row draws the hover band, `styles.RowHighlight` with `RowHoverBgColor`,
  across the inner width of the pane, as a reference row of the Dependencies pane does.
- `HitTest` reports `FocusPaneDetails` and the session in `Hit.Agent` on such a row only, read
  through `detailsPaneLines`, the lines `RenderDetailsPane` draws. Every other line of the pane,
  its border and the pane in skeleton state report nothing.
- The wheel over the pane scrolls nothing.
- The Agents group is each linked agent's status word — `running`, `idle`, `needs you`, `gone`
  (`agent.StatusWord`) — padded to the longest in the group, then its title
  (`agent.Agent.Title`). The pane width cuts a long title, never the status. What it does is on
  the Agents tab. A live agent whose session wrote a comment on the issue is in the group on an
  In Progress issue only (`core.LinkedAgents`), as on the board and the Agents tab; a link label links
  it on an issue of any status. A link label no live agent holds is `gone` after a poll that
  answered, on an issue last updated before that poll began. Before the first answer and after a
  failed poll the live agents are not known, so such a label draws no row (`agent.Linked`). The
  Labels group leaves the link labels out.

## The screen margin

Everything the app draws is the **screen**, and the screen stands inside a margin of blank cells:
2 columns on each side and 1 row above and below. The margin fills a cell at a time and each
direction by itself, so the screen is never narrower nor shorter on a terminal that is wider or
taller:

| Terminal columns | Margin, left + right | Screen columns |
|---|---|---|
| up to 100 (`marginMinWidth`) | none | the terminal's |
| 101 to 104 | 1 + 0, 1 + 1, 2 + 1, 2 + 2 | 100 |
| 105 or more | 2 + 2 | the terminal's less 4 |

| Terminal rows | Margin, top + bottom | Screen rows |
|---|---|---|
| up to 24 (`marginMinHeight`) | none | the terminal's |
| 25, 26 | 1 + 0, 1 + 1 | 24 |
| 27 or more | 1 + 1 | the terminal's less 2 |

- The rows do not wait for a side column: a terminal of 80 columns and 30 rows has a blank row
  above and below and none at the sides. Rows that came with the first side column made the
  screen 2 rows shorter at 101 columns than at 100.
- `Model.setTerminalSize` (`internal/app/render.go`) is the only place the terminal's size is
  acted on. It splits each direction with `splitMargin` into `Model.marginLeft`, `marginTop`,
  `marginBottom` and the screen, `Model.width` and `Model.height`. The model does not hold the
  terminal size. `TestTheScreenNeverShrinksWhenTheTerminalGrows` (`internal/app/margin_test.go`)
  holds both sizes against a terminal a column narrower and a row shorter.
- No surface acts on a `tea.WindowSizeMsg`: `shouldForwardTo` (`internal/app/routing.go`) keeps it
  from the tabs, and the shell sizes the modal and each full screen (`Model.fullScreens`) with
  `SetSize`. An open dialog is handed the message with every message the shell does
  not consume, and has no arm for it. The board, docs, search and store picker models still have
  an arm for the message; the shell never feeds it.
- Size every surface, overlay and toast from `Model.width` and `Model.height`. `Model.screen` draws
  them all for that size, and `Model.frame` is the only place the margin is drawn.
- `Model.update` turns a `tea.MouseMsg` into a `pointer` (`internal/app/mouse.go`) and moves it
  into screen coordinates once, before `mouseHeld` and `handleMouse`. Count every cell after that
  from the screen's first cell; a cell of the margin is outside every hit test.
- A line wider than the screen runs through the margin and off the terminal, so a renderer cuts or
  wraps to the width it is given — `fatalerror.Render` and `helpscreen.Render` wrap for that reason.
  `TestEverySurfaceIsDrawnInsideTheMargin` (`internal/app/margin_test.go`) holds each surface to it.

## The shell chrome

The shell frames the workspace with four lines, three while Detail is open, all drawn in
`internal/app/render.go`: the menu bar, the rule under it and the tab line (`Model.renderHeader`),
and the key legend below (`Model.renderFooter`).

- The menu bar holds the buttons from the left edge and the build version flush right. A button is
  a shell action that is not about the selected row, and it shows the key bound to that action: the
  bar is a second way to reach it, never the only one. Add one as an entry in `barActions`, with
  the method the key switch in `handleShellKey` also calls.
- A button is two runs, `" label "` in `ShellActionColor`, a step below the text colour, and `"key "`
  in `ShellFooterHelpColor` (`barCell.runs`), so it has a space on each side, and two buttons are
  joined by `barSeparator`.
  The first button's leading space is the line's gutter: its label starts in the screen's second
  cell. The cell with both spaces is what the pointer lights and what a click takes
  (`barCell.covers`); a separator cell runs nothing.
- Under the pointer the whole cell takes `ShellHoverBgColor` and the label turns bold
  (`Model.renderMenuBar`). No foreground changes.
- A button that opens a surface names it in `barAction.surface`. While that surface is up the
  button is drawn as an active tab is, and the pointer does not change it: only `search` does
  this, because the store search lights no tab.
- The rule under the bar is `styles.InsetRule`: it starts one cell in, under the first button's
  label, and ends at the screen's edge.
- The first button opens the store picker, and its label is the active store's name
  (`Model.storeLabel`), bold in `TextPrimaryColor`: the header names the store nowhere else. A
  name wider than `storeLabelMax` is cut; with no name the label is `stores`.
- `reload` is one button for every surface: it runs the reload of the surface on screen and shows
  that surface's key (`Model.reloadKey`).
- `config` opens the configuration screen (`Model.openConfig`), a surface above the shell.
- When the bar does not fit, the version goes first. Then the store's name is cut down to
  `storeLabelFloor`, then the buttons go from the right, and the store button, when it stands
  alone, is cut to the room that is left (`Model.barCells`).
- The tab line holds the spinner cell, the view tabs and, at its right end, the `agent` button.
  A screen narrower than the tabs cuts the line at its edge with `…` (`Model.renderTabs`). The
  `agent` button is the one exception to a line of tabs alone, and the operator approved it. It
  cannot stand on the menu bar, because a menu-bar button is not about the selected row, and the
  agent window takes what the screen shows as its context. It is drawn as a menu-bar button is,
  ends one cell short of the screen's edge, and shows the `launch_agent` key
  (`Model.agentTabButton`). It is drawn, and takes a click, only where it fits right of the tabs
  (`Model.agentTabButtonFits`, `Model.agentTabButtonAt`). Nothing else goes there. Do not repeat there
  what the screen already says: on Board and Docs the active tab is the surface, and the
  highlighted row is the selection. The store search lights no tab.
- Detail does not draw the tab line: it is a drill-in and would light no tab, so the body has the
  row. The spinner stands there in the menu bar's first cell, the gutter in front of the store
  button's label, which is the column it has on the tab line (`Model.renderMenuBar`). The glyph
  is one cell, so no button moves and `barCell.covers` still holds. The `agent` button of Detail
  is the one on the ID line of the Content pane ([A button in a pane](#a-button-in-a-pane)).
- Size a surface from its own header height, `browseHeaderRows` or `detailHeaderRows`, never from
  the header on screen: a resize in Detail must not give the board the row Detail has more
  (`applyWorkspaceSizeToBrowseModes`, `detailViewportHeight`). `Model.workspaceSize` stays the
  measure of the surface on screen.
- The legend is one line of `styles.KeyHint` values through `styles.KeyLegend`, one cell in
  (`Model.renderFooter`). A key is `ShellFooterHelpColor`, what it does `TextSecondaryColor`, and
  the separator `ShellRuleColor`: the key is the dim run. An arrow key is its glyph and a pair of
  them stands side by side, `←→ columns`, through `styles.LegendPair`; any other key, a rebound
  one included, is its name. The legends of the picker, the configuration screen, the issue
  editor and help draw their keys the same way, one cell in; the help screen's own table names
  them. `KeyLegend` drops the hints that do not fit from the end and marks the drop with ` …`
  where that fits. Order a surface's hints in
  `footerHints` by how much an operator needs them. The tab keys come last: the tab strip names the
  tabs. A shell action with no button, such as creating an issue, is named there. The copy key comes
  last before the tab keys, on the Agents tab only with a linked issue.
  Detail's legend follows the focused pane: `←→ panes`, then what ↑↓ and Enter do there, then
  Escape, the comment key, help, quit and the copy key. A Dependencies pane with no relation names
  no ↑↓ and no Enter: the keys do nothing there (`footerState.detailRelations`). The edit and agent
  keys stand on their buttons on the ID line, so the legend leaves them out. Where the width drops a
  button (`placeIDLineButtons`), or a pane under `pinMinRows` scrolls the ID line away, help names
  its key: a narrow legend has no room for more hints.
  The workspace height is measured from the rendered chrome (`Model.workspaceSize`), so none of
  the four lines may wrap. `Model.renderSurface` cuts the body to that height: a renderer keeps a
  floor of rows, and a frame taller than the screen loses its top lines and puts every click a
  row off.

### The tabs

- The tabs are the three views in `mode.BrowseModes` order — Board, Docs, Agents. Detail never appears
  there: it is a drill-in, not a tab. Nor does [the store search](#the-store-search): no
  tab is drawn active while it is up, and the `search` button of the menu bar is drawn as an active
  tab is, `ShellTabActiveTextColor` on `ShellTabActiveBgColor`, bold.
- The active tab is `ShellTabActiveTextColor`, the focus accent, on `ShellTabActiveBgColor`, the
  selection surface, and bold: no solid block of colour in the chrome. The rest are
  `ShellTabInactiveColor`. The tab under the pointer is `ShellTabHoverColor` on `ShellHoverBgColor`,
  its two padding cells included: the background a hovered button takes (`Model.renderTabs`). Tabs
  and buttons are the two surfaces whose state rides a background — on a pane or a column it rides
  the border instead.
- A new browse surface is one entry in `mode.BrowseModes`, one arm in `Model.browseController`, and
  one label in `tabLabels` (`internal/app/render.go`). The controller must satisfy `mode.Browse`;
  registering it there is what wires forwarding, sizing, loading state and auto-refresh at once.
  Adding it anywhere else puts the strip and the cycle order out of step.
- `tab` / `shift+tab` belong to the tabs everywhere except inside a modal, the issue editor and
  the agent window, each of which takes keys before the shell switch. A modal and the issue
  editor move between their fields with them; the agent window completes a slash command with
  `tab`, and drops `shift+tab`. From
  the store search and from Detail they leave it for a tab, although Detail does not draw the
  strip. A browse surface must not claim either key.

### The Docs tab

The Docs tab (`internal/mode/docs`) lists every doc, open and closed, in one board column. From
`styles.SplitMinWidth` columns the Preview pane of the selected doc stands beside it
(`detail.RenderPreview`): the meta row, the title and the rule of the Content pane, then the
description and the notes as markdown. It has no button, no comment and no focus; Enter still
opens Detail.

- The list is ordered by last change and draws no age dividers (`Column.AgeMarkers` false): the
  preview shows the doc, and a divider between docs says nothing a reader acts on.
- The preview follows the selection and reads nothing itself. The shell reads the selected issue
  for Detail on every selection change, and its `detailLoadedMsg` handler hands each read to the
  tab (`docs.Model.ShowDoc`, `ShowDocFailure`). The tab keeps the outcome of the last read only,
  and draws it only while its issue is the selected doc. Do not give the tab a read of its own: a
  move would read the doc twice.
- A read the shell makes for another surface (the Board, the search, a drill-in) replaces that
  outcome, so every way back to the tab reads the selection again: a tab switch and Escape from
  Detail both call `ensureDetailForCurrentSelectionCmd`. A new way back must too, or the pane
  waits on a read nobody started.
- Until the read lands the pane draws the row's header over skeleton rows, and skeleton rows alone
  while the first list loads; a failed read draws `load failed: <error>` in `ErrorTextColor` after
  the gutter, wrapped, in place of the body, until the next read lands.
- The page keys of the board context scroll the preview while it is drawn (`previewKey`): the tab
  reads every key from that context, so the reserved keys stay refused for it. Below
  `styles.SplitMinWidth` they page the list; above it no key pages the list, which `home`, `end`
  and the wheel still cross. The legend names them only while they scroll
  (`footerHints`). Each doc opens at its top, a reload's included. The scroll is clamped only
  against a read of the selected doc (`clampPreview`), so a read of another issue, a resize
  meanwhile or a round trip through another surface leaves the doc where it was.
- The wheel over the preview scrolls it `previewWheelLines` lines a notch, never more than a page,
  the body rows less one (`detail.PreviewPageRows`), and moves no selection; a click there does
  nothing, and ends a double click begun on the list. `board.OverAside` says whether a cell is on
  the pane, from the layout `Render` draws.

### The Agents tab

The Agents tab (`internal/mode/agents`, drawn by `internal/ui/agents`) lists every agent of the
store's project. It draws the list head of the board — the rule and the query line
(`board.RenderQueryLine`) — then one box titled `Agents` with the number of agents and, from
`styles.SplitMinWidth` columns, the Agent pane beside it, at the widths `styles.SplitWidths` gives.

- The query filters the rows in memory (`core.Query.FilterAgents`): every word is in the agent's title, its
  label or what it does, or in the ID or the title of its issue. The selection
  follows the [query-line rules](#keys-and-the-query-line). The rows mark each query word
  (`issuerow.MarkMatches`). A query that matches nothing says `No matches`, as a board column does.

- Two groups, each under a `styles.ListDivider` that names the group and its count, `Linked · 3`;
  the divider parts them. `Linked` is the agents linked to an
  issue, then `Not linked`, the live agents linked to none. A group with no agent is left out.
  Within a group the agent that needs the operator most comes first (`agent.Rank`), then by title.
- An agent is linked by a link label on any issue, closed ones included, or by a comment on an In
  Progress card (`core.CommentLinks`); a label wins over a comment, and the first issue over a
  later one (`agent.Link`, which `core.AgentRows` and `core.LinkedAgents` share). A link label no
  live agent holds is a `gone` row, on an open issue only, only after a poll that answered, and
  only on an issue last updated before the second that poll began: a label written since may name
  an agent that poll did not see. Until the next poll such a label draws no row. While the
  selected row is withheld so, no row is selected: the row at its place may be an idle agent the
  close key closes without a question.
  The Details pane of Detail follows the same rule: a closed issue has no
  `gone` agent (`core.LinkedAgents`), because the store refuses the
  unlink of its label.
- A row is two lines. The first is the agent's title (`agent.Agent.Title`: the harness's name, or
  the label without one), bold, its status word in the colour of `styles.AgentStatusStyle` (`gone`
  muted), and ` · ` and what it does; all three cleaned with `displaytext.OneLine`. A long title is cut before the status, never the
  status (`agentLine`, `internal/ui/agents/agents.go`). The second, in `TextSecondaryColor` as the ID of an issue
  row, is the label when the title is a name, and the ID and the title of the linked issue. What
  the agent does is `TextMutedColor`, and `TextSecondaryColor` on the selection band, where
  `TextMutedColor` is too faint. The selection gutter and the band stand on both lines.
- Without a row the box says `No agents` after the selection gutter in `TextMutedColor`, as an
  empty board column does, and, wrapped under it at the same edge and muted, why: no agent host,
  no project path, the path not accessible, no project of the host, or the error of the last poll
  (`Services.AgentsAbsent`, `internal/core/agentactions.go`). Until the first poll answers, the box draws skeleton rows and its count
  is `issuerow.SkeletonGlyph`, as a board column on its first load.
- The agents outside the window are counted on the bottom border, as on a board column
  (`styles.ExtentNote`). A row counts as outside while its first line is.
- The Agent pane (`RenderPane`, `internal/ui/agents/pane.go`) is a `FormSection` that never takes
  the focus. It shows the selected agent: the title and the status as the row draws them, what it
  does wrapped and muted, a rule in `BorderDefaultColor`, the linked issue as the Content pane of
  Detail heads it — type, priority, status and ID, the title bold under them — or `none`, the label
  when the title is a name, the session, then `Last message` as markdown, also where it looks
  like plain text (`markdown.Renderer.RenderMarkdown`): an agent writes markdown.
- The last message is `agent.Host.Read`, which the shell hands the tab as `agents.Read`. It is read
  once the selection rests on an agent for `readPause`, only while the pane is on screen, and never
  for a gone agent (`Model.readSoon`). The shell calls `agents.Model.SetShown` after every message
  (`Model.Update`), so a tab switch or a resize that puts the pane on screen starts the read, and
  the tab reads nothing while another surface is up. One read per agent is in flight at a time.
- The message is kept by agent with what the agent did when it was read (`core.LastMessages`); a poll
  that reports another activity or status reads it again, and the older message stays on screen until the answer
  comes. A failed read is tried again on the next poll, never at once. The tab's reload forgets
  every message.
- While the pane is drawn the `page_up` and `page_down` keys of the board context scroll it by its
  rows less one, and the wheel over it scrolls it (`OnPane`); below `styles.SplitMinWidth` they
  page the list; above it no key pages the list, which `home`, `end` and the wheel still cross
  (`Model.page`). A new selection starts the pane at its top.
- `agents.Model.Select` clears the query, which could hide the agent asked for.
- The move keys of the board context move the selection. `open_detail` (Enter) brings the agent to
  the front and resumes a gone one first (`ActionOpenAgent`). A resume raises an info toast,
  `Resuming <title>…`, and turns the header spinner until it ends; an Enter on the same session
  while it is in flight starts nothing (`Model.resumeAgent`). `close_agent` closes it, and asks
  first when it is running or needs you (`ActionCloseAgent`, `Model.requestAgentClose`). An agent
  with a prompt that waits for its answer counts as running, also while the last poll still says
  idle (`core.AgentState.CloseStep`). While an agent starts, each idle agent with no conversation in
  the app counts so too: it can be the new one. On a gone
  one it unlinks the agent without a host call (`Model.unlinkGoneAgent`), and a success toast says
  `Unlinked <title>`; while a resume of it is in flight it unlinks nothing, and a warning toast says
  `Not closed: the agent is being resumed. Try again once it is up.` A close that succeeds unlinks
  the agent: its link label leaves every open issue that carries it (`Model.closeAgent`), so it is no `gone` row afterwards. A closed issue
  keeps the label, because the store refuses the change, and a removal that fails raises an error
  toast that names the issue, where the closed agent then shows as `gone`. A close or an unlink that succeeds takes the agent off the Details
  pane and the Agents tab at once (`core.FollowUpDropLinks`), before the reload drops its label: until
  then the label would draw it `gone`, and Enter would resume the agent just closed. An agent that
  ends by itself keeps its label, is `gone`, and can be resumed or unlinked. `open_issue` opens the
  linked issue in Detail, and Escape there returns to the tab; on an agent linked to none it raises
  the toast an empty selection raises. The legend names the keys that act on the selected row as
  they act on it: `open_detail` as `resume` and `close_agent` as `unlink` on a gone row,
  `open_issue` only on a linked one, and none of the three without a row (`footerHints`,
  `internal/app/render.go`), then the page keys of the board context as `scroll` while the
  Agent pane is on screen; `type` → `filter` and Escape → `clear` follow them. The tab has no
  button.
- The selection of the tab is the linked issue of the selected row, nil for an agent linked to
  none, so the issue keys act on that issue. A read that changes that issue, its status say,
  announces it again. Until the live agents and the linked issues are both known the selection
  stays on the top row, so the tab opens on the agent that needs the operator most. The
  selection stays on its agent when a poll moves the rows. A failed poll empties the tab but keeps that agent, and the next poll that answers selects
  it again. A Detail opened with `open_issue` keeps its issue while a poll moves or removes the row
  under it: the shell holds that issue as a drill-in (`ActionOpenDetail` in `Model.update`).
- One click selects a row, a second brings its agent to the front; the wheel over the list moves the
  selection.
- The agents come from the shell's poll (`Model.publishAgents`), the comment links with them in
  one `agents.Model.SetAgents`. The poll runs every few seconds and skips its ticks while the
  terminal reports that it lost the focus; the focus-in, a key or a click then polls once
  (`Model.regainFocus`). The tab reads the issues with a link label itself, with
  `core.AgentLinkedIssues`, on its first entry, its reload and its auto refresh. Its
  reload, the key and the `reload` button, also polls the host at once (`ActionPollAgents`,
  `Model.pollAgentsNow`), with no auto refresh too.
- An agent the app starts is live at once, one whose turn ended shows the status it stopped on at
  once, and one the app closes leaves at once. A poll in flight at any of them began before it, so its
  result is dropped and another poll runs (`core.Services.ApplyPoll`): it would draw the started agent
  `gone` or put the closed one back.
- `Model.selectAgent` switches to the tab with an agent selected. A row that is not there yet, a
  gone agent before the read, is selected when it comes (`agents.Model.Select`). When the live
  agents and the linked issues are both known and the agent has no row, such as a gone agent of a
  closed issue, the selection stays where it was.

## Keys and the query line

Board, Docs, Agents and the store search each hold one `mode.Query` (`internal/mode/query.go`) and draw it
on the line above their columns, under a rule. It is always live: no key enters it and nothing
focuses it.

- **No action is bound to a printable key outside a modal**
  ([decision 0005](decisions/0005-outside-a-modal-no-action-is-bound-to-a-printable-key.md)).
  `mode.IsQueryKey` names the keys a query takes — every rune key and `space` without alt, `backspace`, `ctrl+w`, `ctrl+u` — and the
  surface offers each key to `Query.HandleKey` before its bindings. `handleShellKey` asks the
  surface on screen (`Browse.TakesKey`), so a key it took runs no shell action. Bind a new action
  to an `alt+` chord or a key that prints nothing; `config.ResolveKeyBindings` refuses anything
  else ([CONFIGURATION.md](CONFIGURATION.md#keybindings)).
- A built-in key that prints nothing — `backspace`, `ctrl+w`, `ctrl+u`, the scope key of the store
  search — is also in `reservedKeys` (`internal/config/keybindings.go`), which refuses it in the
  `shell` and `board` contexts. `TestReservedKeysOfTheConfigAreTheKeysTheSurfacesTake`
  (`internal/mode/search/model_test.go`) fails while that list and the surfaces disagree.
- The startup-error screen (`internal/ui/fatalerror`) is the one exception: it quits on `q` as well
  as on the quit key. It shows a store that is not there, and a link the app was started with
  that opened no store. It has no query line and no other action, so the key can type into nothing.
  It draws its title bold in `ErrorTextColor`, the body wrapped to at most 72 cells and centred on
  the screen, and `q quit` as a key legend under it.
- **A full screen that takes typed text** — the issue editor is the one — takes every key before
  the shell switch and gives back only quit, help and Escape (`HandleKey`,
  `internal/mode/issueedit/model.go`):
  - a rune key without Alt is text. The bubbles widgets insert the runes of an `alt+` chord too,
    so pass a rune key to a widget only when its `Mod` does not contain `tea.ModAlt`;
  - the keys that move between the fields are matched as the keys themselves, as on the
    configuration screen. They do not read the `modal` context: that context allows a printable
    key, and a printable key here is text;
  - an action of the screen is a key that prints nothing, bound in the `shell` context.
    `save_edit` is the one, and it has no case in the shell switch, so it does nothing elsewhere;
  - bind no widget key to the system clipboard (`KeyMap.Paste` is unbound). The terminal's own
    paste arrives as a `tea.PasteMsg`, which `HandlePaste` types into the focused field, and so
    does a key message that carries more than one rune.
- The query has no cursor and is edited at its end only, so the arrow keys stay with the list.
  `core.QueryLimit` caps it.
- A paste (`tea.PasteMsg`) goes where a typed key goes: the active query (`Query.Paste`), an open
  dialog's input, or the issue editor. Help and a drag selection drop it, as they drop a key.
- On a tab or the store search, Escape clears a non-empty query before it leaves the surface or
  hides a toast: the shell calls `Browse.ClearQuery` and acts on Escape itself only when that
  reports nothing cleared. Two things come first: an Escape that arrives while the issue editor is
  still opening cancels that open and leaves the query as it is (`pendingEditor`, `handleShellKey`),
  and an Escape under a held toast hides that toast and does nothing else.
- A tab's query is a filter over the rows in memory: `core.Query.Filter` keeps the rows where every word
  is in the title or the ID, in their order. The model keeps the loaded rows and the matching rows
  apart (`issues` and `shown` in `internal/mode/board/model.go`); selection, scroll, hit test and
  `View` read the matching rows, paging reads the loaded ones.
- When the query changes, a list keeps its selection on the same issue while that issue still
  matches and otherwise takes the first match. A focused board column left with no match gives the
  focus to the first column that has one and takes it back with its first match, unless the
  operator moved the focus meanwhile (`queryChanged`, `queryHome`).
- The query outlives a reload, an auto refresh, a tab switch and a detail round trip. It ends with
  the model, at a store switch.
- `board.Render` draws the list head (`renderHead`, `internal/ui/board/board.go`), two lines: a
  rule from `styles.Rule`, across the whole width, and the query line, indented
  three cells so the prompt stands over the column titles and the text of the rows. `HitTest` reports no column on
  either. The query line (`RenderQueryLine`, `internal/ui/board/query.go`) comes from
  `State.Query` and `State.Placeholder`: `Glyphs.Prompt`, the text, then a cursor block, the prompt
  and the cursor in `QueryAccentColor`. An empty query shows the placeholder in `TextMutedColor`,
  so the line says what a key press does. A text wider than the line loses its front. A board too
  narrow for all its columns names the hidden ones at the right end of the same line, muted, each
  side behind its step glyph: `‹ Not Ready`, `In Progress · Done ›`. On a line that would leave
  the query fewer than `minQueryRoom` cells it counts them, `2 ›`, then draws the glyphs alone,
  then nothing (`hiddenColumns`).
- `issuerow.RenderCompact` marks every occurrence of a query word in the title and the ID with
  `styles.MatchTextStyle` (`RenderConfig.Match`). It marks the text after the cut to width, so a
  mark adds no cell.
- The legend names the typing itself — `type` → `filter` — because no key opens the filter.

### The store search

The store search (`internal/mode/search`) is a browse surface in everything but the tab line. It
satisfies `mode.Browse` and is registered in `browseSurfaces` (`internal/app/routing.go`), which is
what gives it forwarding, sizing, the header spinner, auto refresh and a rebuild at a store switch. It
is absent from `mode.BrowseModes`, so the tab cycle never lands on it and `lastBrowse` never names
it.

- A shell action opens it — `open_search`, a menu-bar button — from a tab or from Detail
  (`Model.openSearch`). `Model.searchFrom` holds the surface it was opened from and is empty while
  the search is not up.
- While it is up it owns the selection, also under a Detail opened from it: `currentSelection`
  reads the search row, and Escape in that Detail returns to the results as they were left.
- Its query is not matched in memory, and the app ranks nothing
  ([decision 0008](decisions/0008-store-search-is-the-search-of-the-sdk-and-taskmgr-ui-ranks-nothing.md)). An edit waits `editPause`, and one `Repository.Search` runs
  for the text as it is when the pause ends (`Model.searchAfterPause`), so a typed word costs one
  search. The pause and each search carry a generation, and an older one is dropped. The scope key
  and Escape search at once and replace a waiting edit; a reload and an auto refresh are dropped
  during the pause, as they are during a search. `State.Search` tells the renderer that the
  store matched the rows: the header then counts as a column without a query does.
- Enter, or the second click on a row, while a search is in flight is held (`Model.openDetail`,
  `heldOpen`): the rows on screen answer an older query, or an auto refresh is about to move the
  selection off an issue that left the result. The pause of an edit counts as in flight. The
  detail opens on the selected row of the newest result. Any later key, click or wheel notch drops
  the held Enter, and so does the pointer leaving the surface. An empty or failed result opens
  nothing, and the opening search, which has no rows yet, holds nothing.
- `ctrl+t` toggles the scope between open issues and all of them (`isScopeKey` in
  `internal/mode/search/model.go`). It is built in, as the query keys are, and the column title
  names the scope.
- The legend names the scope key `scope`, because the column title names the scope, and Escape
  `clear` while the query holds text and `back` without it (`footerHints`).
- Escape clears a non-empty query, and with an empty one returns to `searchFrom`
  (`Model.closeSearch`).
- A query link the app was started with opens the search over the Board, with its filter
  (`Model.SetLink`, `internal/mode/search/model.go`). Each search runs the link's expression, sort
  and limit under the typed text, and the link's `all` sets the scope. The column title names the
  expression, cleaned with `displaytext.OneLine`; it is not editable, because the link is input
  from outside. In the open scope the title says `Results`, not `Results · open`: the store reads
  the closed issues too when the expression names closed work.
- Every way off the search drops the link's filter and its scope (`Model.leaveSearch`, `internal/app/model.go`), and the
  next open searches again. A link that arrives after the operator left the Board opens nothing.
- Only the first search draws the column as loading. A search runs after every edit, and drawing
  every one as a load would flicker the column.

## Surfaces above the shell

The store picker (`internal/mode/storepicker`, `internal/ui/storepicker`), the configuration
screen (`internal/mode/configscreen`, `internal/ui/configscreen`), the issue editor
(`internal/mode/issueedit`, `internal/ui/issueedit`) and help
(`internal/app/help.go`, `internal/ui/helpscreen`) are neither tabs nor drill-ins: each renders
**instead of** the shell, as `fatalerror` does, so the shell chrome is absent while it is up and
it draws its own key legend in the footer's place (`Model.renderSurface`). None is in
`mode.BrowseModes`, so none appears in the tab cycle. The configuration screen, the issue editor
and help are drawn in the chrome of `styles.Screen`
([Build from the shared chrome](#build-from-the-shared-chrome)); the picker keeps its list frame.

The picker, the configuration screen and the issue editor are modes, and each satisfies
`mode.FullScreen` (`internal/mode/contracts.go`). A new one is an ID there and an entry in
`Model.fullScreens` (`internal/app/routing.go`): the entry is what wires its keys, paste, mouse,
size, drawing, spinner and Escape at once, and a method it lacks is a build error. One is open at a
time: `Model.active` names it, and `Model.screenReturn` is the surface it was opened from, Detail
included, where Escape puts the operator back.

A full screen takes keys before the shell key switch and reports whether it consumed each one —
`HandleKey` returns `(consumed, cmd)` — so Escape, quit and help keep working without it
re-implementing them. Of the shell key switch it reaches only these three (`Model.runsUnderScreen`)
and, on the picker, the tab keys, which leave it for a tab (`TabKeysLeave`). Every other shell
action is inert: one that acts on the selected issue would take the answer of
`currentSelection()`, a row that is not on screen, and the others would put a surface over one that
is itself above the shell.

A selection that lands under a full screen starts no detail load. When the configuration screen or
the issue editor closes, the shell starts it (`ensureDetailForCurrentSelectionCmd`), so the Detail
below shows the issue its keys act on. When the picker closes, it does not (`Model.closeScreen`).

Opening a store from the picker lands on the new store's Board, whatever mode the picker was
opened from — the previous store's Detail and selection are gone.

The picker is also the start screen when no store resolves. With no store open there is nothing
below it, so the operator is held there: Escape quits, quit and help work, and every other shell
key is inert until a store is opened. Its legend names Escape as `quit` and leaves the quit key
out.

The configuration screen opens from a tab, the store search and Detail (`Model.openConfig`).

- Its title is `Configuration`. It has the section Appearance, under a `styles.SectionHeading`
  that starts one cell in and stops one cell short of the edge, as a section of help does, with a
  row for the theme and one for the glyph set. Each row is one blank cell, the selection gutter,
  the label in `SettingLabelColor` padded to `labelWidth`, and the value between
  `Glyphs.StepPrev` and `Glyphs.StepNext` (`styles.SteppedValue`): the value in
  `TextPrimaryColor`, the markers in `TextMutedColor`, or `TextSecondaryColor` on the band. The
  markers say the value is stepped, not typed. The band ends where the heading's rule ends.
- `move_up` and `move_down` of the board context move the cursor, clamped. `left`, `right` and
  `enter` step the value through `theme.Names()` or `theme.GlyphSets()` and wrap at both ends.
  The three are matched as the keys themselves, without Alt, so an `alt+` chord stays a shell key.
- The screen changes nothing itself. A step emits `configscreen.ChangeMsg` with the one new value,
  and the shell validates, writes the config file, applies and then calls the screen's `SetValues`,
  so a write that fails leaves the screen showing what is drawn
  ([CONFIGURATION.md](CONFIGURATION.md#the-configuration-screen-writes-the-file)).
- In `--ui=both` a second section, Web interface, shows the current address of the web interface on a
  read-only line, which no cursor reaches (`State.WebURL`). It is the way to the address: the TUI
  covers the terminal it was printed in. A drag copies it. It fits a terminal of 80 columns whole;
  a narrower one shows the columns it needs instead, never a part of the address (`renderWebURL`).
- The subtitle names the file a change is written to, with the home directory as `~`
  (`shortHome`, `internal/app/config_screen.go`). A path too long for the line loses its
  front, so the file name stays.
- A screen too short for the body loses the blank line and the heading of Web interface, then the
  body's first lines, as far as it takes to draw the selected row and the address (`Render`,
  `internal/ui/configscreen/configscreen.go`).
- It takes no mouse event. The bar button opens it and the keys work it.

The issue editor opens from a tab, the store search and Detail, through the openers of
`internal/app/issue_editor.go` ([CODING.md](CODING.md)'s rule 7 lists them), and Escape returns to
the surface it was opened from.

- Its title names what it writes — `New issue`, `Edit issue <id>`, `Close issue <id>` when the
  close key opened it, `New comment on <id>`, `Edit comment on <id>` — over the issue's title as
  the subtitle, or, on a new issue, `in <store>`. An issue has a row for each one-line field and
  the description under a `styles.SectionHeading`; a comment has the text alone.
- A row is one blank cell, the selection gutter, the label in `SettingLabelColor` padded to
  `labelWidth`, and the value; the label and the text start in the fourth cell, and the heading of
  the text one cell in, as a section of help. The markers of a stepped value are `TextMutedColor`.
  Status, type and priority are stepped between `Glyphs.StepPrev` and `Glyphs.StepNext`
  through the store's catalog, so a save can send only a value the store has; `left` and `right`
  step and wrap. The other rows are text inputs. A stepped value and a read-only one are cut
  with `…` at the cells an input has (`renderRow`).
- The Reason row is drawn only while the status is `closed`. On an issue that was closed before
  it is muted and takes no focus: the store takes a reason only when it closes.
- `tab` and `shift+tab` walk every field and the two buttons, and wrap. `up`, `down` and `enter`
  move between the rows; in the text `enter` is a newline and the arrows move the cursor.
- `up` on the first drawn line of the text moves the focus to the field above, and `down` on the
  last drawn line moves it to Save (`textCursorOnFirstLine`, `textDown`,
  `internal/mode/issueedit/model.go`). A wrapped line is several drawn lines. `LineInfo` counts
  an empty row under a line that fills the width, and the widget moves the cursor up and down
  into it: `textUp` and `textDown` pass over that row (`textCursorUnderFullLine`), and `down`
  leaves the text from the last row with text in it and from the empty row under it. A cursor the
  widget moves into that row, past a row of wide characters, or with a page key or a wheel notch,
  goes onto the line's last character (`textLeaveEmptyRow`). `ctrl+p` and `ctrl+n`, which the
  widget binds to the line above and below, do what `up` and `down` do. A comment has no field
  above its text, so `up` on its first line does nothing. The page keys and the wheel stay in the
  text.
- Save and Cancel stand under the text, with a blank line on each side, each with the key that
  does the same (`save_edit`, Escape), and the focused one takes its `Focus` role. Their block
  starts one cell in, their labels in the fourth cell. On a short screen the blank line under them
  is the first line to go. The focused row has the selection bar and no band.
- The text takes the rows the form leaves, and never fewer than `minTextRows`
  (`TextRows`, `internal/ui/issueedit/issueedit.go`). At 80x24 every field and both buttons are
  drawn at all times. A screen too short for the form shows a window of it that ends on the
  focused field (`window`), with no earlier or more mark, as on the configuration screen.
- A refused save stays on the screen: the editor keeps the typed values and draws the refusal in
  `ErrorTextColor` above the form, in the fourth cell, wrapped, `maxErrorLines` lines at most
  with `…` on the last. It does not scroll with the form. A short screen gives it fewer lines, as many as leave the
  text its heading and `minTextRows`, or one, so the focused field is still drawn (`errorLines`).
- Escape discards the typed text without a question. A save is in flight from the key or the
  click that asks for it (`submit`, `internal/mode/issueedit/model.go`), not from the moment the
  shell hears of it, so a second save key starts no second write. Until the result is back the
  button line reads `Saving…` and the screen takes no key but quit and help, Escape included,
  so the result always finds the typed values on screen.
- The screen writes nothing itself: Save emits `issueedit.SubmitMsg`, and the shell starts the
  write ([CODING.md](CODING.md)'s rule 5).
- A request to edit or close an issue reads the issue and the catalogs first, and one to create
  an issue reads the catalogs. Any key, click or wheel notch before the answer drops the request
  (`pendingEditor`), because each can move the selection the editor was asked for. So does a drag
  that selects text, also one from the press on the `edit` button, and so does a full screen that
  opens (`Model.showScreen`): the later request wins, and the editor never opens under a selection
  or in place of another screen. A comment opens at once, with no read.
- The legend names `tab/shift+tab`, the save key, Escape, `←→` on an issue, and quit
  (`Model.hints`, `internal/mode/issueedit/model.go`).

Help is not a mode: `Model.showHelp` puts it in the place of whatever surface is active, the
picker, the configuration screen and the issue editor included, and `Model.active` stays as it was.

- Its title is `Keyboard Help`, over the subtitle `every key taskmgr-ui answers to`.
  `helpSections` (`internal/app/help.go`) is the content: sections named by what their keys act
  on, each an entry per key, the dialogs, the configuration screen and the issue editor included. Add a key there as
  a `helpscreen.Entry`, with the key read from `config.ResolvedKeyBindings`; spell a key out only
  when no binding names it — the query's keys, the scope key of the store search, the pane keys
  and `enter` in Detail, `y` and `n` in a dialog, the keys that step a value on the configuration
  screen, the keys that move in the issue editor, the keys of the agent window, the mouse. An entry names a key
  and what it does, nothing else. A key with several bindings names them joined by `, `; ` / `
  joins only the two keys of a pair of directions.
- A new action in `internal/config/keybindings.go` takes an entry in `helpSections`:
  `TestHelpNamesEveryBoundAction` (`internal/app/help_screen_test.go`) fails without one. No test
  finds a key a surface matches as the key itself, so add its entry with the key.
- `helpscreen.Render` draws each section under a `styles.SectionHeading` that starts one cell in
  and stops one cell short of the edge. An entry is three spaces, the key in
  `TextSecondaryColor`, two spaces, and the description in `TextPrimaryColor`: in the table the
  key is what is looked up. Every section pads its keys to one column, the widest key on the
  screen, so the screen reads as one table.
- A description wider than its column goes on in that column on the next lines, broken at spaces
  with `textutil.WrapAtSpaces`, and stops one cell short of the edge. A column under
  `wrapMinWidth` cells keeps the entry on one line, cut at the edge.
- A body that does not start at the first line draws `scroll.Earlier` on its first row, and one
  that does not end at the last line `scroll.More` on its last row, in `TextMutedColor`, at the
  key column: help has no border to count them on. Each counts the lines beyond the window, not
  the one it stands on. A body under `clipMinRows` rows draws lines alone (`window`, `internal/ui/helpscreen/helpscreen.go`).
- The screen is drawn from the resolved bindings and the applied theme on every frame
  (`Model.renderHelp`), and the model holds only `helpOffset`. It therefore shows a rebound key
  and follows a theme change with no rebuild.
- `Model.helpKey` takes every key while help is up: `toggle_help` and the shell's Escape close it,
  the detail scroll keys scroll it, and every other key does nothing, quit included. It opens at
  the top (`Model.openHelp`); `scrollHelpBy` clamps the offset to `helpscreen.MaxOffset`, also
  after a resize. `MaxOffset` counts the wrapped lines at the screen's width, and a page key
  moves up to `helpscreen.PageRows`, the body less the two indicator rows, then to where the
  row under the indicator starts an entry, a heading or a gap (`helpscreen.PageOffset`). A page
  down moves back to it; a page up moves forward to it, so the page still draws the line under
  the old Earlier indicator and skips no line.

When nothing resolved for the working directory, the picker offers to create a store there as two
action rows above the registry — `Row.Action` in `internal/ui/storepicker`. An action is a row, not
a key: it costs no binding and no config surface, and it disappears once the directory has a
store. The header count counts stores only. Each is two lines like a store row: what it creates,
then the directory, muted. A path on either kind of row that is too long loses its front, so the
directory's own name stays. The form rides the shell's action-modal slot and stays open until the
store is created, so a rejected name or prefix is corrected in place. Every refusal of the form —
an empty name or prefix, and the store's own refusal — is drawn in the form, under the directory,
in `ErrorTextColor` and wrapped (`modal.Model.SetRefusal`), and raises no toast: a toast is cut to
one line, and the form hides one on a short screen. A submit clears the last refusal first
(`Model.submitStoreForm`), so a stale reason never stands beside the next. The refusal takes four
lines at most, and on a short screen only the lines the inputs and the buttons leave free, so the
Create and Cancel row stays drawn; a longer text ends in `…`. It keeps one line at least: where no
line is free it gives up the blank line under it, then takes the place of the message. A screen too
short for the refusal and the buttons both, where the form cannot draw its buttons anyway, shows the
refusal as a toast over the form (`modal.Model.RefusalDrawn`). A failed create that lands after
its form was cancelled is a toast too, and leaves alone any form opened since
(`Model.handleStoreCreated`). The store's refusal does not name the directory, as the form already
does.

When this machine has sync set up, the picker draws its sync state on the last line inside the
box: `storecatalog.Catalog.SyncStatus`, drawn by `renderSync` in `internal/ui/storepicker`. The
line is not a row. It sits after the selection gutter in `TextMutedColor`, costs the rows one line
in `RowCapacity`, and `HitTest` does not reach it. It reads `Sync running`, `Last sync N min ago`
(or `h`, `d`, `just now`) or `Not synced yet`, then `·` and the branch; a line too long for the box
cuts the branch, not the time. The time counts from when the listing landed, so it changes only on
a load or a reload. There is no line with no sync set up, when its read failed, or when the
listing failed, which then does not read the sync state; the failure is logged
([MONITORING.md](MONITORING.md#runtime-failure-records)).

## Selection and scrolling

- Take the gutter from `styles.SelectionPrefix(selected, styled)`. It returns both variants: use
  `plain` for width math and truncation, `rendered` for output. Deriving one from the other by
  stripping escapes is what the two return values exist to prevent.
- A selected row also carries a band: `styles.RowHighlight(row, width, selected, hovered)` lays
  `RowSelectedBgColor` under the whole row, or the quieter `RowHoverBgColor` under the row the
  pointer is on, and the selection's on a row that is both. `issuerow` applies it; a list that
  renders its own rows calls it on each line of the finished row, as `ui/storepicker` does. The
  selection bar stays with it, on every line of the row: a terminal without colour draws no band.
- A selected comment is text, not a row: it takes the bar on each of its lines and no band. Every
  comment line starts with the 2-cell gutter whatever the selection, so the line count does not
  follow the cursor (`renderComments`, `internal/ui/detail/comments.go`). The bar is drawn only
  while the comments have the focus (`FocusPaneComments`).
- The Details pane of Detail is no focus stop (`focusStops`, `internal/mode/detail/model.go`), so
  its border never takes the focus colour; it has no cursor and no scroll offset. A pane too short
  for its lines counts the rest on its bottom border (`RenderDetailsPane`). Its `Agents` group is
  drawn only with a linked agent, right after `Core` so a short pane keeps it, and its rows take a
  click
  ([A clickable row in the Details pane](#a-clickable-row-in-the-details-pane)). Every action on
  the issue itself is a key and a button of the Content pane
  ([A button in a pane](#a-button-in-a-pane)). Its groups stand under `styles.ListDivider`, and its
  fields are one table: the label in `TextMutedColor` padded to the widest label of the pane, two
  spaces, the value in `TextPrimaryColor`. It repeats no count another pane draws.
- A move of the comment cursor scrolls the Content pane with two calls, the last line of the
  comment and then its first: a comment that fits is drawn whole and a taller one starts at its
  header line (`scrollToComment`, `internal/mode/detail/model.go`).
- A page key in the comments or the Dependencies pane scrolls the pane a page, and the selection
  follows the window: it stays while the window draws a line of it, else it moves to the first row
  the window draws on a page down and the last on a page up (`rowInWindow`,
  `internal/mode/detail/model.go`). `home` and `end` select the first and the last row. Enter and
  the delete key act on a row that is drawn. No page key is dead:
  - A window of the Content pane that ends above the first comment draws only the description,
    which belongs to Content: the scroll stays and the focus moves to Content
    (`followCommentWindow`). A window on the gap between two comments selects the nearest comment
    in the direction of the page, and the pane scrolls on to it. The wheel over the Content pane
    with the comments focused follows the same rules.
  - A window of the Dependencies pane that draws a group divider and no relation moves the cursor
    one relation in the direction of the page, and the pane scrolls to it.
- A move that changes the selection calls `scroll.EnsureVisible(offset, sel, window)`: no pane
  spends a row on an indicator, so the window is the rows it draws. It counts rows of one line;
  a list of two-line rows passes its capacity in rows, as `mode/storepicker` does with
  `RowCapacity`. The Agents tab is the exception: its group dividers are lines
  `scroll.EnsureVisible` does not count, so it scrolls with `agents.EnsureVisible`
  (`internal/ui/agents`).
- An empty column says `No issues`, or `No matches` when a query emptied it, after the selection
  gutter in `TextMutedColor`. A failed column pins `load failed: <error>` there in
  `ErrorTextColor`, wrapped: over an empty column whole at most, and over half of one that still has
  rows (`errorLines`, `internal/ui/board/board.go`). An auto refresh keeps it until its result lands.
  The store picker draws its loading line, its empty state and its listing error the same way: after
  the gutter, the error in `ErrorTextColor`.
  A list that names its rows says it in their noun through `Column.Empty`: `No docs` on the Docs
  tab, and `No open issue matches` in the open scope of the store search, where closed issues were
  not searched.
- The Dependencies pane of Detail draws only the groups that hold a relation, each under a
  `styles.ListDivider` that names it and its count, `Blocked by · 1`, and says `No dependencies`
  after the gutter in `TextMutedColor` when none does. The skeleton draws every group. Its cursor,
  like a board column's selection, is drawn only while the pane has the focus.
- A board column ordered by last change (`Column.AgeMarkers`) draws a muted divider before the first
  issue older than a day and another before the first older than a week: after the selection
  gutter, the label and the count of issues below it, muted, `older than 1 day · 12`, then a rule
  in `ShellRuleColor` to one cell short of the edge (`core.AgeMarkers` places them, `renderAgeMarker` draws them with
  `styles.ListDivider`). A divider
  is a row, not an issue:
  `ScrollOffset` and `SelectedRow` stay issue indices. A mode model that draws through `ui/board`
  takes its offset from `board.EnsureVisible`, bounded by `board.MaxOffset`, not from
  `scroll.EnsureVisible` — the two count the lines the renderer draws, the dividers between the
  offset and the selection among them. Pass them the content rows less `board.ErrorRows`, the lines
  of a pinned error. The renderer slides the window itself when a divider appears between the key
  press and the draw. Done keeps the backend's close-date order and draws none.
- A board column's header reads its total, `Column.Total`, whatever the window shows, and
  `issuerow.SkeletonGlyph` on its first load. While a filter is active it reads `N of M`, the
  matching rows of the loaded rows (`Column.Loaded`). The store search loads one page and no
  other, so a page the store holds more matches than reads `N of M` too: the page of every match.
- The issues outside the window are counted on the bottom border, `3 earlier · 18 more`, then
  `18 more`, then `+18` as the width shrinks. The pages a load-more can still fetch count as
  more; under a filter and in the search only the rows held count. A window too short for a whole
  issue draws the title line of the selected one, and the note counts the issues around it. A refresh keeps the note; a
  load-more in flight has none (`styles.ExtentNote`, which every list and pane shares, the store
  picker included).
- The store picker's header reads its number of stores, never `N of M`, and its bottom border the
  stores outside the window. The create rows count in neither (`countLabel`,
  `internal/ui/storepicker`).
- A detail pane's header reads the total of what it lists — the Content pane its comments, the
  Dependencies pane every relation it draws, the Parent included — and `issuerow.SkeletonGlyph`
  while it is a skeleton. It never counts lines (`dependenciesBox`,
  `internal/ui/detail/details.go`). The lines or relations outside a pane's window are counted on
  its bottom border, `5 earlier · 28 more`, as on a board column: the Content, Dependencies and
  Details panes, the Docs Preview and the Agent pane.

## The mouse

The mouse repeats what a key already does; it adds no behaviour of its own and no config surface.
The selection menu is the one exception: no key selects text, so no key reaches what it offers.

- `Model.handleMouse` (`internal/app/mouse.go`) routes every `pointer`, which arrives in
  screen coordinates ([The screen margin](#the-screen-margin)). It routes in the keyboard's
  order — help or a dialog, surface above the shell, header, active surface — and hands the
  surface a `mode.MouseMsg` in that surface's own coordinates. A mode never sees the raw event.
- The agent window takes every event while it is up and no action modal stands over it, before
  `Model.handleMouse` (`Model.update`, `Model.agentWindowMouse`): the wheel scrolls its transcript
  three rows a notch, as `pgup` and `pgdown` scroll it, and a drag selects text as it does
  anywhere (`mouseHeld`). A click runs the button under it as its key does, and the button under
  the pointer is lit as a button in a pane is (`HandleMouse`, `internal/mode/agentwindow`).
- Help or an open dialog takes the event and the surface below gets a `mode.MouseLeave`. Help
  scrolls three lines a wheel notch (`helpWheelLines`) and no more than `helpscreen.PageRows`, so a
  body of a few rows skips no line, as it scrolls on the detail scroll keys (`Model.scrollHelp`);
  a dialog ignores the mouse.
- A surface answers "what is drawn at this cell" with a pure `HitTest(state, x, y)` beside its
  `Render`, built from the same layout helpers. A mode model builds one state value for both — its
  `viewState` — so a click cannot land on a row other than the one drawn under it.
- Test a `HitTest` against the renderer, not against arithmetic: `testui.FindCell` finds where
  `Render` drew a text, and the test asserts `HitTest` reports that row there.
- An open request names its row: a surface builds it with `mode.RequestOpenDetailCmd` from the
  selection it holds, and the shell adopts that selection (`Model.adoptSelection`) before it opens
  the detail. The request so does not depend on the `SelectionChangedMsg` of that row arriving
  first.
- One click selects a row and a second opens it. Take the decision from `mode.ClickTracker`: a
  second click on the same cell opens the row the first one selected, because selecting a row drawn
  with only its first line scrolls the list and slides another row under the pointer.
- The wheel moves a list's selection one row a notch — on the board the selection of the column
  under the pointer, which takes the focus — and scrolls a pane of text. The comment cursor
  follows a wheel scroll as it follows a page key ([Selection and scrolling](#selection-and-scrolling)).
- A focus change must not move what is under the pointer. A board too narrow for all its columns
  keeps the drawn ones in place until the focus leaves them, and then moves only as far as it takes
  to draw the focused column (`board.ColumnStart`). The mode model owns the window start and
  passes it in `State.ColumnStart`.
- Hover is derived on every draw from the stored pointer cell, never stored as a row, so a row that
  scrolls or reloads under a still pointer is the one marked. It draws as the quieter row band
  (Selection and scrolling); a hovered tab or menu-bar button takes `ShellHoverBgColor` over its
  whole padded cell ([The shell chrome](#the-shell-chrome)).
- A click on a menu-bar button runs the method its key runs (`Model.mouseOnHeader`).
- A click on a button in a pane sends the request its key sends (`buttonActions`,
  `internal/mode/detail/mouse.go`). A click on a comment gives the comments the focus and puts
  the cursor on it; a second click does nothing more, and the click does not scroll the pane.
  A click on the row of an agent in the Details pane selects that agent on the Agents tab
  ([A clickable row in the Details pane](#a-clickable-row-in-the-details-pane)).
- A full screen takes the event before the header and the surface are measured
  (`FullScreen.HandleMouse`).
- The configuration screen drops every mouse event. Text selection still works there, because it
  runs before the routing.
- On the issue editor (`Model.HandleMouse`, `internal/mode/issueedit/model.go`) a click on a row
  or on the text gives it the focus, as `tab` does; a click on Save or Cancel does what `enter`
  does there; the wheel over the text moves its cursor three lines a notch. A read-only row takes
  no click, and nothing does during a save. It lights nothing under the pointer: a lit button
  there would show a focus that Enter does not act on.
- `Model.View` asks for `tea.MouseModeAllMotion`, which stops the terminal's own drag-select, so
  the shell selects text itself (`internal/app/textselect.go`,
  [decision 0006](decisions/0006-the-app-captures-the-mouse-and-selects-text-itself.md)): a drag of the left button draws a
  reverse-video box over the screen as it was when the drag began, and the release sends the box
  to the clipboard with OSC 52. A drag that runs into the margin stops the box at the screen's
  edge (`mouseHeld`). While the box is up every other mouse event and every key
  but Escape and quit is dropped — each would change the screen the box stands over. A resize
  that changes the screen's size ends the drag with no copy: the box stands over a screen of the
  old size. One that changes the margin alone does not (`resizesScreen`).
- The drag freezes the screen without the toast (`Model.frozenScreen`), and `Model.screen` draws
  the toast live over the frozen screen: its dismiss timer runs on, so a toast that came meanwhile
  would otherwise go unseen. The selection menu is drawn over the toast, so a click lands on what
  is drawn.
- The release opens the selection menu (`internal/app/selectmenu.go`, drawn by
  `internal/ui/selectmenu`) beside the release cell, over the frozen screen with the box still on
  it. `selectmenu.Place` puts it one cell clear of the release cell, on the side away from the
  press, so it leaves the box clear, and on the other side where it would leave the screen.
  - Its hint, `shift+drag if not copied`, is the note on its bottom border, cut with `…` on a
    narrow screen.
  - Its title says sent, not copied: OSC 52 has no reply. The toast of `copy_issue_id`
    (`Model.copyIssueID`, `internal/app/selection.go`) says sent for the same reason.
  - It offers, in this order, `Ask the agent about it`, a store search for the text on one line,
    a quote of the text in a new comment on the selected issue, and close; each entry behind its
    icon, `MenuAsk`, `MenuSearch`, `MenuQuote` and `MenuClose` of the glyph set. The quote goes to
    the issue its
    label names, taken when the menu opens. Quote, ask and search read the text without the screen's chrome (`quotable`): the border
    rows at the top and the bottom, the leading columns that hold a side border `│`, the gutter or
    a space on every line, and the trailing side borders. A tree or a table drawn in the text keeps
    its glyphs; the clipboard keeps the box as drawn. The search runs once, at once
    (`search.Model.SetQuery`). Quote, ask and search are off on the picker, the configuration
    screen, the issue editor, help and under a dialog, where each would leave the surface with work
    on it, while the agent window reads, where each would act before the input that waits, and for a
    box of chrome alone. Ask is off where the agent window would not open on the
    store's project and while the last agent poll failed (`Model.selectionActions`).
  - Ask opens [the agent window](#the-agent-window) with the text as a `selection` chip, on one
    line (`Model.openAgentWindow`). With the window up on a conversation, the chip joins that
    conversation, so the next prompt asks about the text. Quote and search hide the window first:
    each leaves for a surface that takes the keys, and the window takes every key while it is up.
  - Up and down move over the entries that are on, Enter or a click runs one, Escape or a click
    outside closes it, and quit quits. A click outside does nothing else. Every other key, paste and mouse event is
    dropped while it is up, and a resize that changes the screen's size closes it.

## Overlays

- Place an overlay with `overlay.Place` — it is ANSI-aware, splicing the foreground into the
  background line by line while preserving the escapes on both sides. Lip Gloss's own placement
  helpers corrupt already-rendered colour, so they are not an alternative here.
- A modal is centred (`overlay.Center`); a toast is bottom-centred with `PadY: 2`
  (`overlay.Bottom`), so it closes above the bottom border of a column, and stands one blank cell
  clear of the text on each side. Both are placed on the screen, so the margin stays blank around
  them.
- A modal, the selection menu and the agent window stand in a ring of one blank cell
  (`overlay.Config.Halo`), so their border never touches a line of the screen under it.
- The action modal, the toast, the selection menu and the agent window are the only overlays. Help
  is a full screen ([Surfaces above the shell](#surfaces-above-the-shell)).
- The action modal carries three things: the store form of the picker (`Model.openStoreForm`),
  the yes or no before a comment is deleted (`Model.confirmCommentDelete`), and the yes or no
  before a busy agent is closed (`Model.requestAgentClose`). The delete and close questions have
  no input, a `modal.ButtonDanger` confirm, and take `y` and `n`. A `modal.ButtonDanger` modal
  opens with the focus on Cancel (`modal.NewWithKeys`), so Enter alone deletes or closes nothing;
  `y` confirms. `handleOverlayMessage` tells them apart by `agentClose` and `storeForm.kind`. A
  new field of an issue is a row of the issue editor, never a modal.
- A toast carries an identity: `toaster.Model.Show` bumps `seq`, and a scheduled `DismissMsg` carries
  the `seq` it was scheduled for. Compare it on receipt, so a stale timer cannot dismiss the toast
  that replaced it.
- A toast is cut to one line per line feed and closes after three seconds. Keep the line feeds of an
  error in its text: joined to one line, the end of the error is cut at the screen width. A report that
  wraps (`Model.showReport`) is one line instead.
- A toast draws at most `maxMessageLines` lines (`internal/ui/toaster/toaster.go`): a line feed
  in a path or an error text is a line of the box. `capLines` gives the last of them to the cut
  mark, a line that holds only `…`.

## The agent window

The agent window (`internal/mode/agentwindow`, drawn by `internal/ui/agentwindow`; the shell opens it
in `internal/app/agentwindow.go`) is a conversation with one coding agent, over the live screen
([decision 0009](decisions/0009-the-agent-window-holds-a-conversation-through-the-agent-host.md)).

- `launch_agent` opens it on Board, Docs, the Agents tab, the store search and Detail; it does
  nothing on the store picker, the configuration screen, the issue editor and with no store open.
  The `agent` button of the tab line, the `agent` button on the ID line of Detail
  (`mode.ActionLaunchAgent`) and `Ask the agent about it` of the selection menu open it too.
  Without an agent host, or without an accessible project path, a warning toast says why instead
  (`Model.agentsOff`).
- It is drawn centred over the screen in a ring of one blank cell, at most `maxWidth` cells wide
  (`agentwindow.Size`), under the action modal and the toast (`Model.withAgentWindow`). It is not
  counted in `Model.overlayOpen`, so the auto refresh and the store watch go on under it. While it
  is up it takes every key and paste; quit still quits, and `toggle_help` opens help while the
  window stays (`Model.agentWindowKey`).
- Its top border is `Agent · new conversation`, or `Agent · ` and the agent's title, or, with no
  agent title, the conversation's first prompt. Its first row
  is the context: `context`, muted, then one chip per part, in `TextSecondaryColor` on
  `RowSelectedBgColor`, and the agent's status word at the right end in the colour of
  `styles.AgentStatusStyle` — `new` before a first prompt, `running` while a prompt waits for its
  answer. Chips that do not fit end in a muted `…`; with none the row says `none`. A rule, the
  transcript, a rule, the button row and the prompt line follow. The bottom border names the
  keys.
- The window is in one of two modes, and the top border says which: a new conversation, on the
  context of the screen, until its first prompt; and a conversation on one session, live or gone,
  after it, or once the window opens on one. The button row holds `New`, `Sessions`, `Terminal`
  and `Close agent`, from the left, each drawn as [a button in a pane](#a-button-in-a-pane) is,
  with the key that does the same: `alt+n`, `alt+s`, `alt+t` and the `close_agent` key. Every
  button is drawn in both modes, so no button comes or goes with the conversation; a window too
  narrow for a whole button draws it and the ones after it not at all. A click runs a button as
  its key does (`agentwindow.HitTest`). The window's own keys come before the `close_agent` key,
  should it be rebound to one of them.
- The chips are what the screen shows when the window opens (`Model.screenContext`). On Detail
  and on a list: the selected issue, `issue <id>`. On Board with a query: also the open issues the
  query leaves, at most `core.ContextIssueLimit`, as one `query` chip that counts them. On the Agents
  tab: the selected agent, `agent <title>`, and its issue. With a selection: the text,
  `selection · <n> chars`. `alt+d` drops the last chip. The first prompt names the selected issue
  apart from the other issues of the chips, and on Board with no query says the board shows
  every open issue, which `taskmgr ready` and `taskmgr list` list. A later prompt names only an issue
  that no prompt of the conversation named, as when the window opens on the agent of another issue
  (`core.ConversationPrompt`).
- The window opens on a conversation in this order (`Model.openAgentWindow`): the one whose answer
  a toast announced; the one it hid, while the context is the same; on the Agents tab, the one the
  selected agent holds (`core.Conversations.OfAgent`); when the context is one issue
  (`core.Conversations.For`), on Board as on Detail, the conversation of the live agent linked to
  the issue, else the last stored one on the issue, else one on the gone agent a link label names,
  so the next prompt resumes it; else a new one. A selection opens a new one, except while the
  window is up on a conversation, where its chip joins that conversation, and on the Agents tab,
  where it joins the selected agent's conversation: a question about text there is about that agent.
- The prompt line is the query line's glyph (`styles.Glyphs.Prompt`) in `QueryAccentColor`, bold, the text with a reverse
  cursor, cut from the front, and the mode word at the right end. `enter` sends the line, `up`
  and `down` walk the lines sent, `backspace`, `ctrl+u` and `ctrl+w` edit, and a paste is typed
  on one line.
- `alt+e` switches the mode word between `answers only`, `TextMutedColor`, the default, and
  `may change the issues`, bold in `TextPrimaryColor`. The switch changes the wording of the
  prompt only (`core.ConversationPrompt`) and the links: an answers-only prompt links the selected
  issue, one that may change them links every open issue of the context (`core.LinkTargets`). A
  closed issue gets no link, because the store refuses the label.
- A line that starts with `/` and holds no space shows the command list over the bottom of the
  transcript (`matchingCommands`, `internal/mode/agentwindow/model.go`): a `styles.ListDivider` head, then a row per command
  that starts with the line, the name and its help in `TextMutedColor`, the cursor's row on the
  selection band. `up` and `down` move the cursor, `tab` completes the name, and `enter` runs
  the command under the cursor once a letter of it is typed; a lone `/` runs nothing, and with no
  list `enter` runs what is typed.
- The commands are the configured intents, one `/<name>` each (by default `/implement`,
  `/review` and `/groom`); the window's own actions are its buttons. An intent's help is its
  prompt. An intent sends its prompt, the placeholders filled from the selected issue and the
  rest of the line added, and may change the issues whatever the switch says; on a closed issue
  it is refused.
- `New` starts a new conversation on the context the window shows, answers only.
- `Terminal` continues the conversation in the agent's terminal tab: it brings a live agent's
  tab to the front, and resumes a gone one in a new tab first, as Enter does on
  [the Agents tab](#the-agents-tab) (`Model.openAgent`). Before the first prompt it starts the
  agent with the context and the line typed, as a first prompt does, under the same switch, and
  brings its tab to the front; a typed intent runs as its command does, refused on a closed issue,
  and with an empty line the request is to wait for the operator. The window stays on the
  conversation and reads the answer of that first prompt.
- `Close agent` hides the window and closes the agent as `close_agent` does on the Agents tab,
  or unlinks a gone one; while a resume of its session runs it does neither (`core.Chat.Close`). Before the first prompt there is no agent: it drops the new
  conversation and hides the window.
- `Sessions` lists the sessions of the store's project, in the list at the foot of the
  transcript, as the intents are listed: first
  the rows of the Agents tab — the agents linked to an issue, live or gone, then the live agents
  linked to none — then the stored conversations of no such agent, the last changed first; each
  session once. It starts the Agents tab's first read when the tab has not had one, and the list
  fills in when the read lands. A row is the status word (`no agent` for a kept conversation
  with no session), then the title and the issues; an empty list says `none`. `enter` puts the window on that session, `alt+t` continues it in its tab as `Terminal`
  does, the `close_agent` key closes its live agent or unlinks a gone one (`closeSession`, `internal/mode/agentwindow/model.go`), and
  Escape goes back.
- On a session the window did not drive, such as an agent started in its tab, one `Host.Read`
  fills in the agent's last answer, and a muted note says that the earlier history is in its
  terminal tab ([decision 0009](decisions/0009-the-agent-window-holds-a-conversation-through-the-agent-host.md)).
- A button or a prompt that cannot run adds a muted note to the transcript and sends nothing. A note
  names a button, never its key: the transcript is kept, and another interface may show it.
- The transcript is the turns of the conversation: `you:` bold in `QueryAccentColor`, `agent:` bold
  in `TextSecondaryColor`, the text wrapped at spaces beside them, and a note muted with no label.
  An answer is drawn without the JSON status line it ends with (`core.WithoutStatusLine`). An empty
  transcript draws a muted hint; while a prompt waits, the context row says `running`. It shows
  its end; `pgup`, `pgdown` and the wheel scroll it.
- The first prompt starts an agent through the agent host, unscoped and tagged with the store
  epoch, as every start is. A later one goes to the same agent (`agent.Host.Prompt`), after a gone
  session is resumed. A follow-up is refused, with a note, while the last prompt waits, while the
  agent is running or needs you (`Terminal` brings it to the front), while the agents of the project
  are not known yet, and while its resume is in flight (`core.Services.PreparePrompt`). The wait
  for the answer and its read are scoped to the store (`Model.awaitAnswer`): a store switch drops
  them, and a start or a prompt of the store left raises a toast instead (`Model.report`),
  and writes the conversation, with the agent's session, into that store's file
  (`core.ApplyLeftDelivery`). When that store
  is open again by then, the prompt goes on as if the app had never left it. Only what the
  agent took counts: a prompt is marked sent, and the context delivered, when the start or the prompt succeeds; a prompt that
  did not arrive leaves the context to go with the next one.
  When the window opens on a conversation whose last sent prompt has no answer, because a store
  switch dropped the wait or another interface sent the prompt, a scoped wait and read fill in the
  answer (`core.CatchUp`). When the agents of the project are not known at that time, the first poll
  that answers while the window is open does it (`Model.applyAgentList`). The wait also runs when the last poll shows the agent idle: that poll can
  be older than the prompt. A note after the prompt, such as the one of a
  refused second prompt, does not stop this; the note of a turn with no answer does.
- Escape hides the window; the agent keeps working. An answer, a failed start or a prompt that did
  not arrive, while the window is hidden or shows another conversation, raises a report
  (`Model.report`), the key hint first:
  `<key> to read · <title> answered: <summary>` (`did not answer` or `waits for you` where it says
  so). It is a success toast when the agent is done, an error toast when it failed or did not
  answer, and a warning toast when it asks a question or waits for you. `Model.showReport` draws
  it: it wraps over up to three lines, and one cut to fit them stays until Escape or the next
  toast. The next `launch_agent` opens that conversation (`Model.unreadAnswer`).
- The conversations of a store are kept on this machine (`internal/agentsession`,
  [decision 0010](decisions/0010-taskmgr-ui-keeps-the-agent-conversations-of-a-store-on-this-machine.md)).
  A store switch empties the window (`Model.bindStore`). Each open of the window or of `Sessions`
  reads the file again and shows the turns that another interface added (`core.Conversations.Take`).
- The window and the `Sessions` list are on screen before that read lands. A window on a conversation
  that the app does not hold yet draws `Agent` as its title, the chips, no status word, and a muted
  `reading…` as its transcript; the list draws one row, `reading…`. The prompt line takes text at once.
  A key or a click that acts on the conversation or on the list, `enter` included, waits for the read,
  and so does all that is typed behind it, in order (`waits`,
  `internal/mode/agentwindow/model.go`). Escape waits only behind such a key, and the line typed is still
  there when the window opens again on the same context. When one of them hides the window, the ones
  behind it are dropped (`Model.replayInput`): they were typed at the window, and must not answer the
  question of a close that came up since. Quit does not wait: a prompt that still waits for the read is not sent and not kept.

## Width and height

- A screen narrower than a readable board column gets one column as wide as the screen, its title
  cut to fit; below `styles.MinFormSectionWidth` the column is `too narrow`, cut to the width
  (`board.Render`).
- Measure rendered width with `lipgloss.Width`, never `len` — a styled string carries escape bytes
  and a wide rune covers two cells.
- Measure and cut text with `internal/ui/shared/textutil` — `TruncateString`,
  `TruncateStringFront`, `MarkCut`, `WrapLines`, `WrapAtSpaces`, `PadToWidth`, `StripANSI`,
  `Clamp`. Each is ANSI-aware; the `strings` equivalents are not. `cut_rule_test.go` fails on an
  `ansi` cut anywhere else under `internal/ui/` and `internal/mode/`; a file that must cut by cells
  is listed there with its reason.
  A body is the exception: it wraps in `internal/ui/shared/markdown` ([Text and markdown](#text-and-markdown)).
  `styles` owns colour and chrome, not text math.
- A string the app did not write — a directory name, a path, an error text that embeds one — is
  cleaned with `internal/displaytext` before it is drawn. A newline in it adds a line to the frame
  and puts every click below a row off; an escape sequence runs in the terminal; a bidirectional
  override reorders the cells beside it; a Unicode tag character outside a flag emoji is text that an
  agent reads and the operator does not see, so it shows as `{U+E0061}`. The value a file or store operation uses stays raw, so
  the cleaning is at the places such a text passes on its way to the screen:
  - where a display-only value enters: `StoreName`, the path and detail of a catalog entry, and
    the sync branch in `SyncStatus` (`internal/storecatalog/taskmgr`);
  - `Model.showToast`, with `displaytext.Lines`, because a toast may hold line feeds the app wrote.
    A caller that wraps the text first cleans it before the wrap, as `Model.applyConfigChange`
    does: a control character has no width until it is drawn as a space;
  - `Model.openStoreForm`, the configuration screen's `Model.Open` and the store picker's
    `renderRow`, each of which draws a value that is also a key; the author in the comment
    delete question (`Model.confirmCommentDelete`);
  - the error of a board column, the error text of the detail view, the store picker's
    `renderError` and the refusal in the store form (`Model.handleStoreCreated`);
  - every field of an issue, where it is drawn: `issuerow`, `renderhelpers.CompactIssueID` and
    the default branch of `renderhelpers.CompactIssueState` for a title, an ID and a status in a
    row; `Render`, `contentHeaderMetaRow`, `renderContentPaneLines`, `renderCompact`,
    `renderMetadataPrefixedLine` and `renderComments` in `internal/ui/detail`; the title, the
    subtitle, a stepped value and the error of the issue editor (`Render`,
    `internal/ui/issueedit/issueedit.go`). The text inside an editor widget is not cleaned: it
    is the value that is written;
  - the source of a body, in `markdown.Renderer.RenderReadOnly` and `markdown.RenderPlain`
    (`drawable`), which also expands a TAB to its 4-cell stop: a TAB measures as no cell and the
    terminal draws it to the next stop, so a line with one runs past its pane. glamour turns a
    character reference such as `&#27;` into its character later, so `drawableReferences` cleans
    the references of a Markdown body before the render.

  A new place that draws such a string calls `displaytext.OneLine` itself. A log record is not
  cleaned ([MONITORING.md](MONITORING.md#what-a-healthy-run-logs-after-startup)).
- `renderhelpers.CompactIssueID` shortens an ID from the front (`…` + tail) after first dropping the
  `task-manager-ui-` prefix, because the distinguishing part of an issue ID is its tail.

## Loading feedback

- Long work renders the spinner: advance the frame with `loading.NextFrame`, draw it with
  `loading.Glyph`, drive it with `loading.SpinnerTickCmd`.
- The shell says work is in flight with the spinner cell in front of the tabs
  (`Model.headerSpinnerCell`), drawn while `Model.workInFlight` reports a surface loading, the
  Agents tab waiting for the first answer of the agent host (`agents.Model.WaitsForHost`), the agent
  window reading the kept conversations (`agentwindow.Model.Reading`), or an agent start, prompt or
  resume in flight: each of these three waits for the agent's harness, which takes seconds; idle draws
  nothing.
  In Detail, which has no tab line, the glyph stands in the menu bar's first cell
  ([The shell chrome](#the-shell-chrome)).
- A cold start draws skeleton rows (`issuerow.RenderCompactSkeleton`) rather than an empty frame.
  Their shade cycles through `styles.SkeletonShades` on the phase from `loading.SkeletonPhase`, which
  advances every 4 spinner frames for a ~1.2 s pulse.
- A refresh of a list or of Detail draws the stale rows as they are, at full contrast, and keeps
  the counts on its bottom border: the spinner already says a reload is in flight, and a tint on
  every refresh read as flicker. Detail draws its stale panes the same way.
- Launch success and failure both reach the operator as a toast; a launcher never fails silently.

## Text and markdown

- Comments render newest-first, against the backend's oldest-first default, and the heading says so:
  `Comments (N · newest first)`. `core.OrderedComments` is that order, for the renderer and for
  the model's cursor. The store keeps a time to the second, so comments of one second take the
  reverse of the backend's order, never an order by ID. An issue with no comment still draws the heading, as `Comments (0)`, because
  the `add` button stands on it.
- A date and time is drawn with `core.LocalTime`, in the time zone of the machine, in both
  interfaces. What is stored, sorted, logged or compared is never converted.
- A comment starts with its author line, bold: `[i/N] author · time`. Two comments are separated
  by a blank line, `contentHeaderRule` and a blank line; the three lines belong to no comment.
- The issue editor's widgets hold a TAB as 4 spaces and CRLF as LF. `Model.Open` reads its
  baseline back from the widgets, so an untouched description is no change; a changed one is
  written as the widget holds it.
- Markdown on a read-only surface goes through `markdown.Renderer.RenderReadOnly`, which degrades
  deterministically: empty input to `(no content)`, plain text and any renderer failure to plain
  wrapped text.
- A line of a body is wrapped, never cut: a pane scrolls down only, so a cut line loses its end.
  Every line `RenderReadOnly` returns fits the width it was given, and the text is the same at
  every width. A body is shortened in two places, each with a mark on its last line:
  a comment (`applyCommentElision`) and the description of the compact view
  (`renderMarkdownPreviewLines`).
- glamour styles a body in `markdownStyle`, built from glamour's dark or light style and the
  roles: a heading is bold `TextPrimaryColor` with its `#` marks and no background, and the text is
  `TextPrimaryColor`. The renderer and its memo are keyed by the applied theme (`styles.Theme`).
  glamour wraps none of a body (`renderMarkdownANSIMemoized`,
  `internal/ui/shared/markdown/renderer.go`). `wrapRenderedLine` wraps each line at spaces, breaks
  a word only when it is wider than the line, and starts a continuation line under the text of its
  first line, with the quote bars. Only a table wider than the pane comes from a glamour render
  at the width (`spliceTables`), because glamour sizes the columns. Where glamour cut a cell to
  make the table fit, the rows wrap as text instead.
- A body is drawn flush: `markdownStyle` sets no document margin and no blank line before the first
  block, and a plain body wraps at the same measure, `rightMargin` cells short of the width it is
  given. The pane puts each line after its gutter, so a plain body and a markdown body start in one
  column.
- Text that is not markdown wraps through `markdown.RenderPlain`, which keeps the line breaks and
  the indent of the source. A log-like comment body is drawn with it. A line that starts with `>`
  is a Markdown quote, not a log line, so a comment that quotes a selection is drawn as markdown
  (`isLogLikeComment`).

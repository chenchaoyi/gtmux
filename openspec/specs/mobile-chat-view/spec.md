# Mobile Chat View Specification

## Purpose

Render an agent's parsed transcript (see `chat-transcript`, fed by
`/api/transcript`) as a readable conversation on the phone — so a glance at "对话/
chat" tells you what the agent did and said without parsing its raw terminal. It is
the mobile client renderer of the transcript capability; the browser mirror renders
the same data (see `browser-mirror`).

## Requirements

### Requirement: Conversation of turns with markdown

The system SHALL render each turn as a user-prompt bubble followed by the agent's
reply, both rendered as markdown, kept fresh as the transcript grows, with an empty/
loading state when there is no history yet.

#### Scenario: Render a turn

- **WHEN** a transcript turn is shown
- **THEN** the user's prompt and the agent's reply render markdown inside their respective bubbles

#### Scenario: Expand a long prompt

- **WHEN** a long user prompt is collapsed on the phone or iPad
- **THEN** its bounded plain-text preview and existing expand control remain available
- **AND** expanding it renders the complete markdown with selectable text and the chosen font size
- **AND** HQ prompts remain fully visible, and pending sends remain visibly pending

#### Scenario: Untrusted message content

- **WHEN** a prompt contains HTML or a link using an executable or local protocol
- **THEN** it cannot execute HTML or open that protocol; HTTP(S) and mailto links may open externally; local document references use only the authenticated registered-document adapter, never an OS file URL

### Requirement: Multi-segment replies as separate speech bubbles

The system SHALL render a reply's `segments` as separate speech bubbles in
chronological order, with the agent avatar on every text bubble and the
tool steps that ran between texts shown as a collapsible group (tapping expands the
steps) between the bubbles — so interleaved process reads clearly and segment
boundaries are obvious.

#### Scenario: Steps between bubbles

- **WHEN** a turn has text → tools → more text
- **THEN** each text shows as its own bubble and a collapsible "N steps" group sits
  between them, expandable on tap

### Requirement: The chat marks where the conversation broke

The chat SHALL mark where the conversation BROKE, not where the clock changed.

A separator SHALL appear above a turn when it is the first turn carrying a timestamp,
when its calendar day differs from the turn before it, or when it follows the turn before
it by at least a configured gap. A turn meeting none of those SHALL carry no time of its
own, so that a separator means a pause rather than a minute.

The label SHALL be derived from the prompt timestamp and include the date for clarity
(relative "today/yesterday" wording, calendar date otherwise, the year when not the
current year), localized en/zh.

It SHALL be drawn as a separator and not as a line of text: the label centred, with a rule
either side of it, so a reader scrolling back sees the breaks rather than reading clocks.

A turn with no usable timestamp SHALL never produce a separator, and SHALL NOT break the
comparison for the turns around it.

#### Scenario: A working back-and-forth

- **WHEN** turns arrive a few minutes apart through one sitting
- **THEN** no separator appears between them

#### Scenario: Coming back after a pause

- **WHEN** a turn follows the one before it by at least the gap
- **THEN** a separator above it gives the date and time, centred between two rules

#### Scenario: A new day

- **WHEN** a turn's calendar day differs from the turn before it
- **THEN** a separator appears, whatever the gap

#### Scenario: The start of the history

- **WHEN** the first turn carrying a timestamp is shown
- **THEN** it carries a separator, so the conversation has a beginning

### Requirement: Long-press to select and Copy

The system SHALL let the user long-press to select and Copy text in the chat view
(prompt bubbles and rendered reply blocks), matching the copy affordance of the
terminal view.

#### Scenario: Copy a reply

- **WHEN** the user long-presses a reply bubble
- **THEN** text selection + the Copy callout are offered

### Requirement: Chat renders a window of recent turns, not the whole history

The chat view SHALL render only a window of the most recent turns rather than the entire
transcript, and SHALL offer an explicit control to extend that window further back. This
is required because the view mounts every turn eagerly with replies expanded: a real
long-running session has produced thousands of reply bubbles and tool-step rows, whose
combined view count exhausts device memory and terminates the app when the user switches
to Chat. The window SHALL keep the NEWEST turns, since the tail is what the reader opened
Chat to see. When turns are hidden — whether by this window or dropped by the server —
the view SHALL say so and say how many, rather than presenting a partial conversation as
the whole one.

#### Scenario: Opening a long conversation

- **WHEN** the user switches to Chat on a session with far more turns than the window
- **THEN** the most recent turns are rendered and the app remains running

#### Scenario: Reaching further back

- **WHEN** the user asks for earlier turns
- **THEN** the window extends toward the start of the available history

#### Scenario: Truncation is disclosed

- **WHEN** any turns are not being shown, whether windowed away or dropped before
  reaching the client
- **THEN** the view states that earlier history is not shown and how many turns that is

### Requirement: A restarted conversation says where it restarts

When the server reports that a session began by starting the conversation over, and no
turns are being withheld by the window or dropped before reaching the client, the chat
view SHALL say so — naming the command and, when known, the local clock time — instead of
presenting a short history with no explanation. The restart disclosure itself SHALL
offer no control to load more turns from that session: those are all the turns available
for it. Loading a preceding HQ session is a separate action, described below.

Truncation SHALL take precedence over this disclosure: while turns remain loadable or
were dropped, that is what the reader needs to know, and the restart is only the end of
the road once nothing else is hidden.

On the HQ console, the separate "Load the earlier session" control SHALL be offered
when the server reports an earlier session and no turns remain hidden by the client
window. It asks for another session from the HQ audit chain, as specified in
[The HQ console reaches the session before a clear](../mobile-app/spec.md#requirement-the-hq-console-reaches-the-session-before-a-clear).
The retired Activity zone is not a destination for this disclosure. A worker's Detail
has no session-chain control and SHALL omit it.

This exists because a cleared conversation and a broken one look identical: a supervisor
shift that had run for hundreds of turns was cleared and the phone showed three bubbles,
which was read as a bug in the app.

#### Scenario: Opening a conversation that was cleared

- **WHEN** the session began with a `/clear` and nothing else is hidden
- **THEN** the view states that this conversation starts there, names the command and the
  time, and offers no load-more control as part of that disclosure; an available
  preceding HQ session has its own control

#### Scenario: A truncated conversation that also restarted

- **WHEN** turns are windowed away or were dropped by the server
- **THEN** the view discloses the truncation, not the restart

#### Scenario: An ordinary conversation

- **WHEN** the session was not started over and nothing is hidden
- **THEN** the view renders no such line at all

### Requirement: A turn in progress is visible in the conversation

While the agent is working, the chat view SHALL show progress in the conversation itself,
at the tail where the reader is looking, and SHALL state HOW LONG the turn has been
running. A status word alone is not sufficient: it sits above the scroll where the reader
has already passed it, and it cannot distinguish a turn that is thinking from one that has
hung — and only one of those is worth interrupting. When the pane has produced visible
output the view SHALL show that output; when it has produced none yet the view SHALL still
mark the turn as running rather than showing nothing. Where the elapsed time is unknown the
view SHALL omit it rather than present a fabricated duration.

#### Scenario: A long turn with no output yet

- **WHEN** the agent has been working for a while without printing anything
- **THEN** the conversation shows that a turn is running and how long it has been running

#### Scenario: A turn producing output

- **WHEN** the agent is working and its screen has content
- **THEN** that content is shown live at the tail of the conversation, titled with how
  long the turn has been running when its start is known

#### Scenario: The start time is unknown

- **WHEN** the view cannot tell when the turn began
- **THEN** it reports the turn as running without claiming an elapsed time

### Requirement: Full reply actions

Phone and iPad Chat SHALL provide icon-only Copy reply and Share beneath each text-bearing turn, including when folded. Actions SHALL use every textual segment in order as Markdown, falling back to response for older transcripts, and exclude the prompt and tool output. In-progress replies SHALL use only text received so far. Copy SHALL show a temporary checkmark confirmation, and Share SHALL open the system share sheet without selecting a recipient. Actions SHALL retain localized accessibility labels and touch targets at least 44 by 44 points, without visible text labels. Tool-only turns SHALL not show these actions. The unboxed action row SHALL follow the final text segment before any trailing tool calls.

#### Scenario: Copy a folded segmented reply

- **WHEN** the reader copies a reply with hidden text segments
- **THEN** the clipboard contains all of that turn's textual segments in order, not its truncated preview
- **AND** the copy control confirms completion

#### Scenario: Share a reply

- **WHEN** the reader taps Share below a reply
- **THEN** the system share sheet receives the same complete text and the reader chooses the destination

### Requirement: Secondary tool activity opens only on reader intent

Phone and iPad Chat SHALL keep both live and historical tool groups folded by default as a grey summary on the reading canvas. Opening SHALL reveal compact icon-led rows without a separate card background. Only a call with recorded additional input, directory or a partial-detail notice SHALL offer detail expansion. Empty inspectors and repeated tool-name placeholders SHALL be omitted. Original input SHALL remain selectable, horizontally scrollable and copyable; bounded multiline scrolling and partial/summary-only notices SHALL remain. Reader choices SHALL survive updates and turn completion. Commentary and elapsed-time progress SHALL remain visible independently.

#### Scenario: Argument-free wait

- **WHEN** a reader expands a group containing only a Wait without recorded parameters
- **THEN** it shows one non-interactive Wait row, without an empty inspector or detail chevron

#### Scenario: Inspect a real command

- **WHEN** a reader expands recorded long command input
- **THEN** the displayed text can be scrolled and copied without executing it, and closing the group removes its detail views

#### Scenario: Live calls arrive

- **WHEN** calls append to a working turn
- **THEN** the summary updates without automatically opening the list or overriding a deliberate reader choice

### Requirement: Native session trace tools

The native App SHALL expose Trace through a session-tools control, alongside Diff
when available. Chat and Terminal SHALL remain presentation modes. Trace SHALL share
the parent transcript reader without replacing its composer or restarting an active
Chat subscription. HQ and readable external sessions SHALL use the same reader UI;
plain shells SHALL NOT offer Trace. External sessions SHALL remain read-only.

#### Scenario: Inspect without changing mode
- **WHEN** a user opens Trace from Chat and closes it
- **THEN** the mounted conversation, unsent draft and reading position remain
- **AND** opening or closing the tool does not start a duplicate transcript read

### Requirement: Adaptive trace reading

Trace SHALL provide a virtualized list, search over loaded history, type and session
filters, position-based tail following, original-text Copy, Markdown/source and recorded input,
working directory and truncation notices. Details SHALL be closable. Compact views
SHALL preserve the mounted list and return to its selected record; wide views SHALL
use measured content width and font scale to split list/details. Closing details
SHALL expand the list. Absent times and outcomes SHALL NOT be fabricated.

#### Scenario: Freeze a selected revision
- **WHEN** a selected record changes during streaming or history is prepended
- **THEN** its displayed text and historical speaker remain together
- **AND** an explicit update action adopts the latest recorded version

#### Scenario: Retire private records
- **WHEN** client, credential, pane, home or session identity changes
- **THEN** old records, selections and profiles cannot appear in the new scope
- **AND** a delayed old read cannot replace its history

#### Scenario: External read access is revoked
- **WHEN** the external conversation returns HTTP 401 or 403
- **THEN** the cached conversation clears and Trace closes

### Requirement: Shared trace indexing

The browser and native readers SHALL consume one typed pure event model through a
generated browser asset and shared synthetic fixtures. A generation check SHALL
reject stale or manually changed output. Historical profiles and files SHALL use
the selected message identity through the existing authorized readers.

#### Scenario: Compare providers
- **WHEN** Codex, Claude, Kimi, OpenCode or DSH records are indexed by either reader
- **THEN** the same fixture yields the same ordered records, inputs and session boundaries

### Requirement: Bounded native Diff reading

Diff SHALL mount only a window of native rows while retaining access to every returned row and horizontal scrolling. Row metrics SHALL track system text size. Native line measurement SHALL be bounded; any shortened line SHALL have a visible notice. A failed request SHALL show an error and Retry, separately from an empty diff. Closing or switching panes SHALL retire earlier responses.

#### Scenario: Inspect a large working tree
- **WHEN** a diff contains 35000 lines
- **THEN** native row views remain bounded and the user can scroll, close and reopen the tool

#### Scenario: Retry a failed read
- **WHEN** the Diff read fails and the user selects Retry
- **THEN** the error remains distinct from no changes and a successful retry shows the current pane's diff

### Requirement: Compact external conversation identity

Phone and iPad external readers SHALL share a compact header containing one title
line and one harness / read-only line. Tapping the title SHALL reveal the full title,
source, original-client input guidance and recorded connection evidence in a bounded,
scrollable, dismissible details sheet. Secondary evidence SHALL NOT permanently
expand the header or grant input authority. Back and tools SHALL retain independent
44pt targets. Details SHALL close when the server, home, session or authorization
changes, while dismissal SHALL preserve the conversation.

#### Scenario: Read an external conversation on a narrow screen
- **WHEN** a paired owner opens an external conversation with a long title and launch evidence
- **THEN** the header stays two lines and evidence is available by tapping its title
- **AND** closing details returns to the same read-only conversation without sending input

### Requirement: Progress-oriented trace reading
Native Trace SHALL open at the newest recorded activity without a Follow latest mode switch. It SHALL group records by their exact conversation and stable turn identity, provide a latest-turn summary, and compact consecutive tool calls without discarding records. Refresh SHALL preserve a reader away from the tail and the selected detail revision. Near-tail readers MAY continue following new activity.

#### Scenario: Inspect history while the agent updates
- **WHEN** a reader scrolls away from the tail or inspects a historical record
- **THEN** appends, streamed text and loaded earlier history do not pull the viewport away
- **AND** a one-shot latest action can return to the newest activity

### Requirement: Independent native trace disclosures and provenance
Phone and iPad Trace SHALL share independent Turns/Calls bulk disclosures and
individually openable counted call runs, including runs of one or two calls. Bulk
choices SHALL apply to new records, individual choices SHALL survive refresh, and
filtering SHALL reveal matches temporarily. A folding-induced scroll SHALL NOT resume
following. Context SHALL retain recorded order without generating human messages.
Overview, Preview, Raw content and Source SHALL share the frozen selected revision,
use actual provenance and retain original text for copy outside Source.

#### Scenario: Fold turns independently from calls during streaming
- **WHEN** the reader collapses turns then expands calls while new records arrive
- **THEN** turns remain collapsed and new groups inherit the corresponding bulk defaults
- **AND** a programmatic tail scroll does not move the reader to new activity

#### Scenario: Inspect a recorded context revision
- **WHEN** the reader switches detail tabs and a selected context record changes
- **THEN** the displayed original revision stays frozen until explicitly updated
- **AND** Source exposes recorded origin and available clocks without inventing a model request

### Requirement: Compact complete code and structured Diff reading
Native Chat and Trace SHALL format supported code for compact reading while preserving original source copying and fallback for unsupported or incomplete code. A code reader SHALL identify its language and allow original-text reading. Session text size SHALL adjust one point at a time, preserve legacy actual sizes and apply to Chat and Terminal. Diff SHALL expose working-tree file cards, actual change counts, independently folded hunks, old/new line numbers, syntax colors and complete original file patches while preserving bounded row mounting and scroll indicators. Diff SHALL preserve recorded whitespace and code layout without a format control; wrapping SHALL change only line presentation.

#### Scenario: Read one file while other change regions are folded
- **WHEN** a reader expands a file or hunk in a large Diff
- **THEN** only that disclosure changes and unchanged source remains available in the complete file reader
- **AND** wrapped code fits the narrow viewport, with original-width reading still available

### Requirement: Adaptive reader hierarchy and dismissal
Phone and iPad SHALL share reader components. Trace details SHALL use Back on compact
canvases and Hide details on wide canvases, distinct from the single outer Close.
Resizing or large text SHALL retain the selected source. Native dismissal SHALL retain
the themed painted tree until completion without freezing retired authorization data.
Trace, Diff, code readers, profiles and menus SHALL give Escape only to the foremost
active overlay. Large-text Diff SHALL keep gutters and wrapped content in its viewport.

#### Scenario: Leave a selected call on iPad
- **WHEN** a selected Trace call moves from a wide canvas to a narrow multitasking window
- **THEN** the same source stays selected and the detail action becomes Back to trace
- **AND** Escape leaves details before Trace without acting on the page underneath

#### Scenario: Dismiss a dark Trace during a scope change
- **WHEN** the native dismissal starts while the identity or authorization retires data
- **THEN** the theme stays painted through dismissal and old private props are not frozen

### Requirement: Shared code cards and nested call ownership
Chat and Trace SHALL share code presentation and pure reading transforms. Static recorded command wrappers MAY expose separately labelled embedded Python/JavaScript script previews, with Full call first and initially selected, followed by each outer command and its embedded scripts in recorded expansion order. Copy SHALL preserve complete recorded input. Dynamic expressions SHALL NOT be evaluated. Compact Python formatting SHALL preserve literal content and statement-suite ownership or fall back verbatim. Raw mode SHALL remain unchanged. Expanded tool groups SHALL visually indent their children and expose their group position, preserving stable identities and refresh anchors.

#### Scenario: Read a Python heredoc inside a JavaScript tool call
- **WHEN** a complete static command contains a Python heredoc
- **THEN** Preview offers Python syntax and compact formatting alongside Full call
- **AND** original-copy and Raw content preserve the complete recorded wrapper

#### Scenario: Expand five consecutive tool calls
- **WHEN** a counted tool group expands
- **THEN** its five calls have a visible nested relationship and recorded group positions
- **AND** the following progress record returns to the outer level

### Requirement: HQ current briefing without duplicate navigation
Phone and iPad HQ overviews SHALL present the Board card as a non-interactive current summary, without a disclosure or duplicate board page. Amber and red machine warnings from the existing owner-only resource read SHALL appear within this summary. Missing readings SHALL NOT imply a healthy or warned machine; retained failed readings SHALL remain explicitly stale. Knowledge and Usage details and the legacy server fallback SHALL remain available.

#### Scenario: Inspect current HQ state
- **WHEN** the user opens a workspace-capable HQ overview with a recorded machine warning
- **THEN** the current Board summary contains that warning and no board-navigation control
- **AND** the original matters stay directly below and other resource details remain reachable

### Requirement: Nested links and submitted command inspection

Shared App Markdown SHALL preserve link activation inside supported emphasis and pass inherited styling and callbacks to the native range renderer. Literal code and unsafe link schemes SHALL remain inert. Shared Chat and Trace code readers SHALL expose a bounded outline of static command inputs with the corresponding source selectors. They SHALL retain Full call first, original-copy semantics and unchanged recorded tool-call counts. Dynamic expressions SHALL NOT be evaluated, and input outlines SHALL NOT claim execution or success. The browser SHALL use the same generated command analysis.

#### Scenario: A code-mode call includes a file read

- **WHEN** a recorded wrapper includes a static command and a dynamic command expression
- **THEN** the static command can be inspected as input while the dynamic expression remains only in Full call

### Requirement: Chat loads recent turns and pages earlier content
Chat SHALL request a recent window, retain fetched source pages across latest refreshes, preserve source-session order and reader position, and mount at most20 additional turns per expansion. Temporary failures SHALL preserve visible content and offer retry; authorization loss SHALL retire the affected snapshot.

#### Scenario: Earlier history and a later refresh
- **WHEN** the reader loads an earlier page and a latest-window refresh arrives
- **THEN** the earlier records SHALL remain chronological with updated matching source IDs, a late response for another conversation SHALL NOT enter the current view, and an unobserved gap SHALL stay behind an explicit Jump to the authoritative recent window

### Requirement: Compact conversation spacing
Phone and iPad Chat, including HQ, SHALL use shared compact gutters and group the
text, Activity disclosure and reply actions of one turn without stacked blank
padding. Markdown trailing block space SHALL NOT be counted twice in a message
bubble; collapsed plain-text previews SHALL retain their bottom inset. Text size,
line height, selection, receipt footprint and disclosure state SHALL remain
unchanged. Participant, Activity and reply-action targets SHALL remain at least
44pt without overlapping neighbouring controls.

#### Scenario: Read a reply split by tool activity
- **WHEN** commentary is followed by Activity and a final reply
- **THEN** those parts SHALL read as one compact turn, with reply actions aligned to the text and a quieter date separator between turns

### Requirement: Isolated live-clock rendering and session-binding draft retention
`ChatView` SHALL isolate its 1s working clock inside `LiveProgress`, memoize `MarkdownView`, `ToolSteps`, and reading colors, and gate/cache live terminal line parsing. `Composer` SHALL stay mounted across `session_id` resolution on the same pane, preserving text and attachments, migrating stored drafts, flushing dirty drafts on unmount, clearing drafts on send, and protecting held failed text prompts from control keys.

#### Scenario: Typing while session identity resolves and working clock ticks
- **WHEN** the user types and stages an attachment before `session_id` resolves on a working pane
- **THEN** 1s clock ticks skip historical Markdown turns, `session_id` resolution retains the draft and attachments, and control keys keep held failed text prompts

### Requirement: Live View expands immediately with tail-first scrollback and isolated chat renders

Expanding Live View in `ChatView` SHALL render only a bounded tail window (at most 64 lines initially) on the opening frame and expand older scrollback lines on demand when scrolling upward, while isolating Live View state and 1.5s pane updates from reconciling the conversation turns tree.

#### Scenario: Expanding Live View mounts only the initial tail window and loads older lines on demand

- **WHEN** a user expands Live View on a pane holding 600 lines of terminal scrollback
- **THEN** the initial expanded render mounts only the trailing 64-line window (2 chunks) instead of all 600 lines, and loading earlier output expands upward without losing scroll position

#### Scenario: Toggling Live View or updating live pane lines does not re-render conversation turns

- **WHEN** Live View is toggled open or new terminal output arrives while viewing a multi-turn conversation
- **THEN** the memoized conversation turns body does not re-render due to live pane line changes alone

### Requirement: Show in-flight background tasks inside mobile conversation view

When an agent reports `bg: true`, Phone and iPad `ChatView` SHALL render a compact amber background-task bar below the latest turn (and above the composer) showing the task count and `bg_text` summary in both `idle` and `working` states. When live pane inspection is available, tapping the bar SHALL open Live View so the user can inspect real-time task output; when `bg` is false, the bar SHALL be absent.

#### Scenario: Idle conversation with running background task

- **WHEN** `ChatView` renders an `idle` agent with `bg: true`, `bg_count: 1`, and `bg_text` naming a running command
- **THEN** an amber background-task bar (`⧗`) appears below the conversation turns showing the count/label and `bg_text`
- **AND** tapping it opens the Live View overlay labeled with the background-running state

#### Scenario: Working conversation with concurrent background task

- **WHEN** `ChatView` renders a `working` agent with `bg: true` and `bg_text`
- **THEN** both the amber background-task bar and the `LiveProgress` row are visible below the turns without colliding

#### Scenario: Conversation without background tasks

- **WHEN** `ChatView` renders an agent whose `bg` is absent or false
- **THEN** no background-task bar is rendered

### Requirement: Theme-consistent Mobile DiffModal and Trace Jump-to-Chat

Mobile `DiffModal` SHALL adapt all surfaces, cards, hunks, and syntax highlighting to the active light/dark palette, support selectable code rows, Expand/Collapse all, manual refresh, and persisted wrap preference. Mobile `TraceModal` SHALL render the shared overview minimap bar, separate record-type and session filter sections, use theme-contrast Markdown links and document-preview appearance, and provide a Jump-to-Chat action that scrolls `ChatView` to that turn.

#### Scenario: Light-mode DiffModal supports selection, expand-all, refresh, and persisted wrap

- **WHEN** a user opens `DiffModal` in light mode
- **THEN** its body, summary bar, file cards, and syntax colors use light surfaces with selectable code lines
- **AND** toggling Wrap persists across modal reopens, and Expand/Collapse all and Refresh controls work in place

#### Scenario: Mobile TraceModal overview and Jump-to-Chat

- **WHEN** a user opens `TraceModal` on a session with recorded turns and selects a record
- **THEN** the overview minimap renders above the timeline, Kind and Session filters appear in separate sections, and activating `Jump to chat` closes Trace and scrolls `ChatView` to that turn

### Requirement: Mobile ChatView displays a trailing error banner with recovery actions
When `agent.error` is true, `ChatView` SHALL render a trailing error card displaying `agent.error_text` along with Retry and View Terminal actions when available.

#### Scenario: Errored tmux session shows error summary and recovery actions in ChatView
- **WHEN** `ChatView` renders an idle pane with `agent.error === true` and `agent.error_text`
- **THEN** `chat-error-card` displays the error summary and exposes tappable `chat-error-retry` and `chat-error-terminal` actions

### Requirement: Autolinks and bare HTTP(S) URLs open in the native browser

Shared App Markdown SHALL recognize CommonMark angle-bracket autolinks (`<http://...>`, `<https://...>`, `<mailto:...>`) and bare `http://` / `https://` prose URLs with trailing punctuation trimmed, while keeping code spans, scheme-prefixed tokens, placeholders, and non-HTTP(S)/mailto angle brackets inert. External HTTP(S) and `mailto:` links SHALL invoke `Linking.openURL`, while loopback preview URLs route through `openPreview`.

#### Scenario: Tapping an angle-bracket or bare HTTPS install link in Chat

- **WHEN** an agent reply or user prompt contains `<https://builds.ccy.dev/install/token>` or `直接打开：https://builds.ccy.dev/install/token。`
- **THEN** the angle brackets and trailing `。` are not part of the link target, the URL renders as a single tappable link in `MarkdownView` / `RangeText`, and tapping it calls `Linking.openURL` with `https://builds.ccy.dev/install/token`

#### Scenario: Code spans, placeholders, and local paths remain inert

- **WHEN** message prose contains `` `https://example.com/api` ``, `<https://...>`, `git+https://github.com/org/repo`, or `<file:///tmp/secret.md>`
- **THEN** none of them produce an actionable link or invoke `openFile` / `Linking.openURL`

### Requirement: Show structured parallel subagents and background items in session chat view
When an agent reports `bg: true` with non-empty `bg_items`, Phone, iPad, and Web chat views SHALL display a subagent-aware heading when all items are subagents and list each running item's label and live detail inside the amber background-work card while keeping tap-to-inspect live output intact.

#### Scenario: Idle conversation with parallel running subagents
- **WHEN** an `idle` agent reports `bg: true`, `bg_count: 3`, and `bg_items` containing three `kind: "subagent"` entries with labels and live details
- **THEN** the amber card below the conversation turns displays a subagent-aware heading (`3 subagents running` / `3 个子代理并行运行中`) and lists all three subagents with their details
- **AND** tapping it opens the Live View overlay

### Requirement: Structured Participant Profile inspector layout
Mobile `ParticipantProfileModal` SHALL pin the participant identity header and `Close` button above the scrollable body, render recorded facts inside a full-width grouped inset card without half-width clipping or trailing dividers, present launch processes in compact grouped rows that avoid repeating an identical name and command while preserving copy targets, and align provenance source/timestamp rows cleanly. Web `.profile-grid` SHALL span single or odd trailing fields across the full grid width.

#### Scenario: Inspecting an agent with one long model identifier and a launch process chain
- **WHEN** the user opens `ParticipantProfileModal` for an agent reporting a single model fact (`gemini-4-neon-high`) and launch processes including a bare binary name (`agy`)
- **THEN** the agent identity header remains pinned above `profile-content`, the model fact renders in a full-width grouped card row, and the `agy` process row renders its label once without duplicating `agy` while keeping copy functional

### Requirement: Balanced reply column
Session and HQ Chat SHALL center full agent reply bodies within the reading area, align Activity and actions to that column, and preserve 44pt participant targets. The HQ fold control SHALL clear the floating header.
#### Scenario: Read a mixed-language HQ turn
- **WHEN** a phone or tablet displays agent text, tools and a collapsed reply
- **THEN** the reply column has matching outer gutters in both states and the history control uses a vector icon when actionable

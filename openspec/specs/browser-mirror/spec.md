# Browser Mirror Specification

## Purpose

Let a person on any computer watch a Mac's tmux agent sessions in a plain web
browser, with zero install — a mirror of the agent radar and live panes with
input only where the owner or a share link grants it,
served by `gtmux serve` / `gtmux tunnel` and reachable over LAN or the hosted
tunnel when the network permits it. New owner pairing links use a one-time code
from the Mac; a guest can use a share link. The browser also accepts legacy token
fragments for compatibility. A phone-to-computer handoff action was removed in #512;
the archived browser-mirror proposal records the earlier design, not the current UI.

## Requirements

### Requirement: Browser access copy serves owners and guests

The browser access page SHALL explain that its code field accepts either an
owner pairing code or a guest share code. A rejected code SHALL prompt the
reader to check it or get a new one without assuming a share-link sender.
An empty chat view SHALL point to Terminal for the current screen without
misstating how the agent transcript is recorded.

#### Scenario: A Mac owner mistypes a pairing code

- **WHEN** enrollment refuses the code entered on the browser access page
- **THEN** the page gives a usable next step without telling the owner to ask
  another person to resend a share link

### Requirement: Browser pairing via a one-time enroll code

The web UI SHALL authenticate by redeeming a short-lived, single-use enroll code
into a per-device token; a newly generated owner pairing link SHALL carry a code,
not the master token. The browser SHALL read `/#c=<code>` for owner pairing and
`/#code=<code>` for share codes, redeem through `POST /api/enroll`, and store the
resulting token in localStorage. It SHALL remove the credential fragment before
starting redemption. Legacy `#g=` / `#t=` token fragments remain accepted and are
also removed from the address bar; this compatibility path is not code redemption.

#### Scenario: Pairing link authenticates the browser

- **WHEN** a browser opens `/#c=<valid-code>`
- **THEN** the page redeems the code via `/api/enroll`, stores the returned device
  token, removes the `#c=` fragment, and shows the radar

#### Scenario: Expired or invalid code

- **WHEN** a browser with no saved credential opens `/#c=<expired-or-unknown-code>`
- **THEN** the page explains that access is not set up, offers a code field and
  the Mac’s `gtmux pair` path, and does not load agents

### Requirement: Pairing code from the Mac

A browser owner SHALL be able to obtain a one-time pairing link with `gtmux pair`
on the Mac. Interactive `gtmux serve` and `gtmux tunnel` banners SHALL advertise
browser addresses, and print a code link when a code is available. A loaded
always-on tunnel is reused; if its URL file is missing, the command points to
`gtmux tunnel --status` instead of inventing an address. If tunnel code minting is
unavailable, its legacy QR may contain the master token, but its printed bare
browser URL does not by itself authenticate a new browser.

The phone's former “Open on computer” settings row was deliberately removed by
commit `61bf41e85669e9d5dcdf0c9fc46862eebeade853` (#512). An API client helper or an
archived checked task is not evidence that the current phone offers that action.

The `gtmux serve` banner SHALL print the token and the pairing link only when it prints
to a terminal. Written anywhere else, which in practice is the LaunchAgent's capture
(`logs/serve.stderr`), it SHALL print neither, SHALL NOT mint a code for it, and SHALL say where
the token lives and how to pair instead; serve SHALL also narrow its stdout and stderr
to their owner (0600) when they are plain files. Either credential gets a device full
control of the Mac, and that log is created world-readable under directories other
accounts can list: before this it held the token once per restart and a fresh pairing
code with each.

#### Scenario: Serve banner advertises the browser (LAN)

- **WHEN** `gtmux serve` starts in a terminal
- **THEN** its banner prints the reachable LAN browser URL(s), the token and a one-time
  pairing link

#### Scenario: Serve under launchd writes no credential to its log

- **WHEN** `gtmux serve` starts with its output going to a file
- **THEN** the file is made readable by its owner only, and the banner in it names
  neither the token nor a pairing link, pointing at `gtmux pair` instead

#### Scenario: Tunnel banner advertises the public browser address

- **WHEN** the selected tunnel starts and a pairing code is minted
- **THEN** its banner prints that tunnel’s public HTTPS browser URL (for hosted
  Standard, `https://gtmux-<id>.ccy.dev/`) and a one-time pairing link
- **AND** access still requires a working Mac-to-tunnel and browser-to-public-endpoint route

#### Scenario: Pair a new browser from the Mac

- **WHEN** the owner runs `gtmux pair` against a reachable local serve
- **THEN** it prints a one-time browser pairing link; opening it redeems the code
  for that browser’s own credential

### Requirement: Live pane mirror that fits the browser window

Selecting a session SHALL render that pane's live screen with xterm.js, updated by
polling `GET /api/pane`, and SHALL refit the terminal to the browser window on
resize. Resizing SHALL change only the VIEW; it SHALL NOT resize the source Mac's
tmux pane.

#### Scenario: Live mirror updates

- **WHEN** a session is selected and its pane content changes on the source Mac
- **THEN** the browser mirror reflects the new content within the poll interval

#### Scenario: Window resize refits the view only

- **WHEN** the browser window is resized
- **THEN** the terminal refits to the new size and the source Mac's pane width is
  unchanged

#### Scenario: A phone-width window keeps the pane's controls on screen

- **WHEN** a pane is open in a window narrower than 800px
- **THEN** its top bar wraps instead of overflowing: back, title and server stay on the
  first row, the title truncating first, and the identity and input chips and the
  controls follow on the rows below; nothing in the bar lies outside the window and the
  page does not scroll sideways
- **AND** the appearance panel opens below the bar, not over it

### Requirement: Chat (对话) mode mirrors the transcript

The pane view SHALL offer Chat / Terminal presentation modes and a separate Trace session tool; the chat mode SHALL
render the pane's parsed transcript (see `chat-transcript`) by polling
`GET /api/transcript` — a user-prompt bubble followed by the reply's `segments` as
separate speech bubbles with the interleaved tool steps as collapsible groups,
mirroring the phone's chat view. Chat SHALL use the same authorized free-text composer as Terminal. Its
waiting card MAY send a parsed option's number when the caller is authorized, as
defined by the input-capability requirement below.

#### Scenario: Switch to chat mode

- **WHEN** a session is selected and the user switches to 对话/chat mode
- **THEN** the browser renders the parsed transcript as a conversation (prompt
  bubble, segmented reply bubbles, collapsible steps) and keeps it fresh by polling
  `/api/transcript`

#### Scenario: Free-text entry in Chat

- **WHEN** the chat mode is displayed
- **THEN** an authorized caller can type and send a message without leaving Chat; a read-only caller sees an explanation instead, while authorized structured-choice replies remain available

### Requirement: Reachable over LAN and tunnel

The web UI SHALL be reachable on the LAN (`http://<ip>:<port>/`) and remotely via
the existing `gtmux tunnel` public HTTPS hostname (`https://gtmux-<id>.ccy.dev/`),
with the same `/api/*` contract. LAN access requires a reachable bind address and
firewall route; remote access requires both sides to reach the tunnel. Direct may
serve under a `/p<port>/` path, which the browser SHALL preserve for API requests.

#### Scenario: Opened over the tunnel

- **WHEN** `gtmux tunnel` is running and a browser opens the public HTTPS URL with a
  valid pairing link
- **THEN** the web UI pairs and mirrors panes over the tunnel

### Requirement: Desktop "workbench" mode

On a wide screen the served UI SHALL offer a "workbench" mode: a left session/agent
rail plus a freeform board of draggable, resizable pane tiles (multiple panes visible
at once), with layout presets, snap-to-grid and a ⌘K command palette. Polling SHALL NOT open new panels automatically, including when an old saved preference enabled it. Layout changes affect
only this browser; input is available in panes authorized by `/api/share`. It uses
the same authenticated `/api/pane` + `/api/transcript` data as the single-pane mirror.

#### Scenario: Arrange multiple panes

- **WHEN** the user is on a wide screen and adds panes to the workbench board
- **THEN** each pane renders live and can be dragged/resized/arranged, with the
  arrangement applied via presets or manual placement; authorized panes may accept input

#### Scenario: Resize a freeform workbench tile

- **WHEN** the user drags any of the tile's four edges or corners with a pointer or touch
- **THEN** the dragged edges move within board bounds and minimum dimensions while opposite edges stay anchored. Resizing a clipped tile restores a usable starting frame
- **AND** window dimensions and position persist in this browser, with no change to the terminal or composer draft

#### Scenario: Automatically opened panes use visible space

- **WHEN** the user opens another pane without specifying its position
- **AND** the workbench has room to place it beside or below the existing panes
- **THEN** the new pane uses that space and keeps the earlier controls reachable
- **AND** saved layout coordinates and explicit placements remain authoritative

### Requirement: Radar parity with the native surfaces

The browser radar SHALL reflect the same status vocabulary as the CLI/menu-bar: it
SHALL show sensed non-tmux sessions as a `source:"native"` "Elsewhere" category and
SHALL render the background-running idle modifier on an idle row whose settled turn
left in-flight background work.

#### Scenario: Native + background-running shown

- **WHEN** `/api/agents` includes a `source:"native"` row and/or an idle row carrying
  the background-running marker
- **THEN** the browser radar surfaces the "Elsewhere" category and the background
  modifier, matching the menu-bar/mobile presentation

### Requirement: Web UI served by `gtmux serve` — view, plus consented per-pane input

`gtmux serve` SHALL serve a self-contained web UI at `GET /`, embedded in the binary
(`//go:embed`, no build step, offline-safe, cgo-free) and served same-origin as the
existing `/api/*`. The UI SHALL present the agent radar and a pane mirror, using the
shared status language (color+shape+glyph; sections waiting→errored→working→idle→running,
where errored groups an idle turn that ended in failure)
identical to the other surfaces. The UI is READ-ONLY BY DEFAULT. It MAY additionally
expose a terminal-input affordance, but ONLY for panes the caller is authorized to type
into, which it SHALL learn from `GET /api/share` (`{input, panes}` for the caller) and
NEVER assume: no input control is shown for a pane the server does not authorize, and
any typing goes through `POST /api/send`, whose server-side gate is authoritative. A
guest whose host has not consented, or a disallowed pane, shows no input control.

The input affordance SHALL communicate capability: authorized panes show the composer without a redundant writable badge. Read-only panes show a read-only label and explain why input is unavailable. The top bar SHALL name the caller's identity
(owner = 全权, guest = 协作视图), resolved from `GET /api/share` (`all:true` ⇒
owner). On a typable waiting pane the parsed numbered options SHALL be live —
one click sends the bare digit (no Enter) via `POST /api/send`, matching the phone's
ApprovalCard; on a view-only pane they stay inert with the reply-elsewhere hint. Only
options `GET /api/options` actually returned SHALL be shown as numbered options: with
none (an open question, or the options request failed) the page SHALL draw no number
buttons, and SHALL say there are no numbered choices and where to answer instead.

#### Scenario: Browser loads the web UI

- **WHEN** a browser requests `GET /` from a running `gtmux serve`
- **THEN** the embedded web UI is returned and renders the agent radar after pairing

#### Scenario: Input shown only for authorized panes

- **WHEN** the UI has fetched `GET /api/share` for the caller
- **THEN** an input affordance is shown ONLY for the panes it lists; other panes stay
  view-only, and a guest with input off sees no input control anywhere

#### Scenario: The server gate, not the UI, is authoritative

- **WHEN** a guest `POST`s `/api/send` for a pane not in its authorized set
- **THEN** the send is refused server-side regardless of the UI state

#### Scenario: A send that does not complete keeps the text

- **WHEN** the composer's send is refused (any non-2xx other than 401, a 403 included) or gets no answer (the request fails)
- **THEN** the text goes back into the box if the box is still empty, a note says why (refused, or not confirmed: it may or may not have reached the Mac), and nothing is sent again by itself

#### Scenario: Capability is stated, not implied

- **WHEN** a caller focuses a pane (or has it on the workbench board)
- **THEN** writable panes show their authorized composer without a writable label, while read-only panes show a read-only label and an input-not-allowed explanation

#### Scenario: Live parsed choices on a typable waiting pane

- **WHEN** a waiting pane the caller may type into shows its structured options
- **THEN** clicking an option sends that digit (no Enter) through `POST /api/send`,
  while a view-only caller sees the same options inert with the reply-elsewhere hint

#### Scenario: A waiting pane with no numbered choices gets no number buttons

- **WHEN** a pane is waiting and `GET /api/options` returns no options, or fails
- **THEN** the reply bar and the chat card show no numbered buttons, say there are no numbered choices and where to answer, and nothing can send a digit; the chat card's heading reads "waiting for your answer", not "approval"

### Requirement: A page that cannot show anything explains itself

When the browser cannot show sessions — it is not paired, or its link expired — the page
SHALL state WHICH of those it is, and SHALL give the exact step that resolves it. It SHALL
name only affordances that exist: an instruction referring to a control the product does
not have is worse than no instruction, because the reader spends their time looking for
it. It SHALL identify itself as gtmux, since a reader may arrive from a bookmark with no
other context. Commands SHALL be rendered as commands rather than as their markup source.
Like every other surface, it SHALL be bilingual.

#### Scenario: An unpaired browser

- **WHEN** the page is opened with no credential
- **THEN** it says the browser isn't paired, and gives the command that produces a link
  plus which of that command's outputs to open

#### Scenario: An expired link

- **WHEN** the page's credential is rejected as expired
- **THEN** it says the link expired — distinct from never having been paired — and how to
  mint a fresh one

#### Scenario: A guest arrives

- **WHEN** an unpaired reader holds a link someone shared with them
- **THEN** the page tells them such a link works without pairing

### Requirement: The pane view shows Codex's pinned prompt in full

In the single-pane terminal view, when a Codex pane's capture starts with Codex's pinned prompt
row — "› ", the prompt with its newlines joined, cut at the pane's width and ended with "…",
ending within two cells of the pane's `cols` — and a later row begins with "› " (the
composer), and exactly one of the conversation's ten most recent logged prompts is longer than
the row's text and begins with it (ignoring whitespace), and the row below does not carry on
with that same prompt, the browser mirror SHALL show that full prompt in a bar above the
terminal and SHALL write the capture to the terminal without the row. The bar SHALL show two
lines at rest, open to the whole prompt on a click, and offer Copy. Cell widths SHALL be the
phone's tmux-measured widths. In any other case — another agent, no `cols`, a row short of the
edge, no match, two matching prompts, no composer row, chat mode, a workbench tile — the capture
SHALL be written exactly as received and no bar shown. While the row is on screen and no prompt
explains it, the view SHALL fetch the conversation log at most once every 4 seconds, and stop
once it is explained.

#### Scenario: A cut Codex prompt in the browser

- **WHEN** a Codex pane's top row is cut at its right edge and the latest logged prompt begins
  with it
- **THEN** the bar shows the whole prompt and the terminal starts at the row below it

#### Scenario: Another agent's identical screen

- **WHEN** a Claude Code pane shows the same bytes
- **THEN** the terminal shows them unchanged and no bar appears

#### Scenario: The prompt is logged late

- **WHEN** Codex moves to a new prompt that its log does not hold yet
- **THEN** the cut row shows as captured, and the bar returns within one fetch of the prompt
  being logged

#### Scenario: The same rules as the phone

- **WHEN** the shared case fixture runs against the browser's matcher and the phone's
- **THEN** both give the same answer for every case

### Requirement: Browser entry preserves its Mac path prefix

The browser mirror SHALL load its scripts, styles, fonts and API calls inside the Mac path prefix even when a share URL has no trailing slash. Its asset base SHALL be set before any external asset reference, remain on the current origin, and exclude query strings and credential fragments. Root and explicit index.html entries SHALL use the same API prefix as the document base.

#### Scenario: A guest opens an existing Direct share URL

- **WHEN** a browser opens `/p35047#code=<valid-share-code>`
- **THEN** the page loads its assets from `/p35047/`, removes the fragment before redemption, and redeems through `/p35047/api/enroll`
- **AND** existing scope checks still determine which sessions and inputs the guest can access

#### Scenario: Root or explicit index entry

- **WHEN** the page opens at `/`, `/index.html`, `/p35047/` or `/p35047/index.html`
- **THEN** its asset URLs and API URLs share the correct root or `/p35047` prefix
- **AND** no credential fragment is added to any asset request

### Requirement: Corresponding conversation controls use consistent semantics

The browser focus and tile views SHALL order Chat then Terminal as presentation
modes for pane agents, matching the native App. Trace and Diff SHALL be available
through a separate session-tools entry. Readable external sessions SHALL offer
read-only Chat with Trace as a tool, without Terminal, Diff or a composer. Unreadable native sessions SHALL remain status-only. Plain panes SHALL
NOT offer Chat or Trace and opening them SHALL NOT replace the saved agent mode.
The initial pane-agent default SHALL remain Terminal. Expanding a tile or moving to
an adjacent agent SHALL preserve the current supported mode. Plain-pane titles SHALL
remain consistent between roster and focus. Diff SHALL remain available from panels and focused views.
Visible status and accessible status names SHALL use the same mapping. All-panes fold
controls SHALL use Collapse all and Expand all in English and 折叠全部 and 展开全部 in Chinese.

#### Scenario: Switch from a conversation to a shell

- **GIVEN** an agent uses the saved Chat mode
- **WHEN** the user opens a plain shell pane and then an agent
- **THEN** the shell exposes only Terminal and the agent restores Chat

#### Scenario: Corresponding agent tabs

- **WHEN** the user opens an agent in focus or a workbench tile
- **THEN** Chat appears before Terminal in either language

#### Scenario: Read an external conversation trace

- **WHEN** an external session is declared readable by the server
- **THEN** its entry identifies the read-only conversation and offers Chat and Trace through its exact session/home scope
- **AND** changing session, home or credential retires previous reads before they can repaint the new reader
- **AND** reading, filtering and copying never sends input to a real pane

#### Scenario: Expand a trace or move to the next pane

- **WHEN** Trace is selected and the reader expands a tile or moves to the next agent
- **THEN** the new focus remains in Trace instead of silently switching to Terminal

### Requirement: User prompt markdown

Browser Chat SHALL render user prompts with the same markdown renderer as replies in both the single-pane view and workbench tiles. The transcript source SHALL remain unchanged. HTML SHALL be rendered as text and actionable links SHALL be limited to HTTP(S) and mailto.

#### Scenario: Read a formatted user prompt

- **WHEN** a user prompt contains headings, emphasis, lists or fenced code
- **THEN** both browser Chat surfaces display its formatting inside the user bubble without executing HTML

### Requirement: Inspectable browser activity

Focused Chat SHALL show activity using the phone's operation names, neutral icons and bounded previews. A delegation preview SHALL prefer its recorded purpose. A wait preview SHALL label only known millisecond settings, without implying elapsed time or completion. The group SHALL show its call count once. A step with additional recorded input, directory or truncation SHALL offer a native disclosure; a summary-only step SHALL remain a plain row. Input SHALL remain plain text, independently copyable and scrollable in a bounded keyboard-focusable region. Live updates SHALL retain expansion, focus and input scroll. A borderless Collapse all action SHALL be available beside the conversation status. Workbench tiles SHALL share the focused Chat activity renderer.

#### Scenario: Inspect a long recorded command

- **WHEN** the reader opens a command row in focused Chat
- **THEN** its recorded command and working directory are available without expanding page width, and Copy copies the record unchanged
- **AND** a subsequent transcript update retains the row expansion, input scroll and keyboard focus

#### Scenario: Read a delegate or wait call

- **WHEN** recorded parameters include a delegation purpose or an explicit millisecond wait setting
- **THEN** the row shows a short purpose or labelled setting, while its inspector preserves the original parameters
- **AND** unknown, oversized or partial parameters are not interpreted as a successful outcome

### Requirement: Consistent browser clipboard actions

Copy SHALL use an icon-only control with an accessible name; Quote SHALL NOT be offered. They SHALL remain discoverable by keyboard and touch without covering reply text. Browser copy paths SHALL share a fallback when the secure Clipboard API is absent, rejects or throws; the fallback SHALL restore focus and selection. Feedback SHALL report success only when a copy operation succeeds.

#### Scenario: Copy on a plain HTTP connection

- **WHEN** the browser has no secure Clipboard API
- **THEN** Copy attempts the browser's legacy clipboard operation, preserves keyboard focus and selection, and reports its actual result
- **AND** no message or terminal key is submitted

### Requirement: Readable workbench tile controls

A narrow workbench tile SHALL wrap header controls while retaining single-line mode labels, the complete pane ID beside the title, and visible input capability. Window controls and the read-only label MAY move to another row as the tile narrows. Title truncation SHALL leave the pane ID readable. Controls and identity SHALL stay inside the tile without overlap at supported widths in both languages, including the 180px resize floor. At the 180 × 120px resize floor, a compact named action opens the same modes, tools and window actions above the tile, preserving their pointer and touch targets. Leaving the workbench SHALL retire the action dialog.

#### Scenario: Resize a compact tile

- **WHEN** the reader uses a 280px or 360px tile in English or Chinese
- **THEN** Chat, Terminal and Diff remain legible without splitting words or characters, and the input-capability chip remains visible

### Requirement: Viewing a question reveals the picker

In a focused Web conversation, an accepted revision-bound View question action SHALL open the in-app terminal without submitting the draft, choosing an answer or changing the saved Chat preference. Expired, denied and uncertain controls SHALL retain the shared input lock.

#### Scenario: Working session has a folded question

- **WHEN** the user taps View question in Chat
- **THEN** only that typed action is sent and the terminal picker becomes visible
- **AND** the unsent composer text remains intact at both narrow and desktop widths

### Requirement: Browser conversation workspace
The browser SHALL present prompts, chronological assistant segments, and expandable tool summaries consistently in focused and workbench chat. Replies SHALL show the turn's agent identity, supervisor sessions SHALL carry the HQ role mark, and text SHALL be copyable on pointer and touch devices. Conversation input SHALL use the existing scope-gated send path and remain intact during transcript refreshes.

#### Scenario: Continue a conversation
- **WHEN** an owner opens a conversation and sends a follow-up
- **THEN** the browser submits to that pane, preserves an unsent draft during polling, and retains readable spacing between messages

### Requirement: Transcript trace

The browser SHALL provide an ordered, searchable index of public prompts, assistant
segments and recorded tool input, falling back to recorded summaries when input is
absent. It SHALL preserve input whitespace and show recorded working directory and
truncation. Agent, loaded turn and session boundaries SHALL remain distinguishable,
including mixed-agent HQ history. Search SHALL cover all loaded records, including
recorded input, directory, agent and session; type and history-session filters SHALL
compose. It SHALL NOT invent request timing, token usage, private reasoning, tool
output or tool completion. Session status SHALL come from roster evidence and a
historical-session filter SHALL NOT imply that the historical session is working.

#### Scenario: Inspect a call

- **WHEN** the reader selects a tool event in the trace
- **THEN** its recorded input, or its summary if no input was recorded, is readable and copyable without altering whitespace
- **AND** a recorded directory or truncation flag is visible without claiming the complete raw request is available

#### Scenario: Inspect mixed-agent conversation history

- **WHEN** the transcript contains several sessions or agent providers
- **THEN** the list identifies each record's agent and loaded turn, exposes session boundaries and allows a history-session filter
- **AND** no prompt timestamp is presented as the timestamp of an individual tool invocation

#### Scenario: Read a long or incomplete transcript

- **WHEN** thousands of records, missing timestamps, duplicate prompts, tools-only turns or legacy responses arrive
- **THEN** the index preserves recorded ordering, keeps distinct entries and renders at most 200 record rows per page with explicit pagination
- **AND** search and the bounded overview cover the complete loaded index, including its final record
- **AND** empty data and empty filter results have distinct localized states

#### Scenario: Navigate the overview without tiny targets

- **WHEN** a reader locates an event from the overview
- **THEN** a native range control supports touch and keyboard positioning and decorative bars do not become tiny focusable buttons

### Requirement: Local browser entry
The menu bar SHALL offer a local browser workspace at 127.0.0.1, authenticated through a short-lived one-time code. If no serve is available it SHALL start only a loopback listener. It SHALL not enable a tunnel or rewrite an existing remote service.

#### Scenario: Open without remote access
- **WHEN** the user opens the local workspace with remote access off
- **THEN** a loopback-only serve starts and the browser redeems a one-time code for its own authenticated credential

### Requirement: Browser appearance preference
The browser SHALL offer System, Light and Dark appearance modes, default to System, persist an explicit choice per browser origin, apply the resolved mode before first paint, and react to system appearance changes only while System is selected. The workspace, conversation, trace, controls and overlays SHALL adapt; terminal captures SHALL retain their recorded terminal palette.

#### Scenario: System appearance changes
- **WHEN** System is selected and the operating system changes to dark appearance
- **THEN** browser chrome updates without reloading or losing drafts

### Requirement: Closeable trace details

The trace inspector SHALL be closeable. Closing it SHALL give the event list the full
available width and allow longer previews. Closing SHALL survive polling and filtering;
selecting an event or choosing Show details SHALL reopen it. Width-appropriate compact
views SHALL drill into details and return to the same selected row and focus, rather
than dividing an already narrow reading area. Identifiable records SHALL retain their
selection across history additions. Selected text and focused detail controls SHALL
hold their displayed revision during updates to the SAME event and resume after release. If the selected event disappears when a session is replaced, the inspector SHALL immediately show the newly selected event rather than retain the old session under the new list. Inspecting or
manually scrolling SHALL stop automatic following. Viewer-owned observers and timers
SHALL be disposed when the trace is retired.

#### Scenario: Read with the inspector closed

- **WHEN** the user closes event details and a transcript update arrives
- **THEN** the event list remains full width and the inspector remains closed

#### Scenario: Read a call on a phone or compact tile

- **WHEN** a reader selects a record in a narrow content pane
- **THEN** details use the reading area and the underlying list is not an interactive accessibility target
- **AND** closing details restores the list and focuses the original row

#### Scenario: Preserve reading while history changes

- **WHEN** older or newer identifiable history is inserted while a record is selected
- **THEN** the same record remains selected, without substituting another record at its previous array index
- **AND** a selected text range remains intact until the reader releases it

#### Scenario: Session changes while an old call is selected
- **WHEN** the current transcript replaces the selected event and its old source text remains selected or focused
- **THEN** the inspector immediately displays the newly selected event with matching session metadata on desktop and compact layouts
- **AND** ordinary streaming updates to an existing selected event still preserve the reader's selection

### Requirement: Recognizable browser identity
The browser SHALL provide a bundled gtmux favicon and a localized contextual tab title for the workspace, access page and focused conversation modes. Workspace branding and navigation SHALL provide readable size and spacing on desktop and narrow screens.

#### Scenario: Identify a conversation tab
- **WHEN** a user opens Trace for an agent
- **THEN** the tab title identifies that conversation, Trace and gtmux, and shows the bundled favicon

#### Scenario: Session tool title restores its underlying context
- **WHEN** Trace or Diff opens from focused Chat, Terminal or a workbench panel
- **THEN** the browser title identifies the session and active tool
- **AND** closing the tool restores the underlying conversation mode or workspace title without changing presentation or input

### Requirement: Compact message actions
Conversation messages, tool summaries and trace details SHALL offer a Copy icon with a localized tooltip, accessible name and brief success/failure feedback. They SHALL not offer Quote. Touch targets SHALL remain usable and icons SHALL adapt to appearance.

#### Scenario: Copy a message using its icon
- **WHEN** the reader activates Copy by pointer, touch or keyboard
- **THEN** text reaches the clipboard and the icon reports the actual result without changing to a text button

### Requirement: Consistent browser controls
The browser SHALL use a shared icon system for action controls, with 20px action glyphs, at least 36×36 CSS-pixel desktop targets and 44×44 coarse-pointer targets. Compact tiles SHALL preserve the same target metrics. Action controls SHALL have localized accessible names, visible focus and hover feedback. Layout and appearance disclosures SHALL expose expanded state, support Escape dismissal and return focus. Session rows and authorized reply choices SHALL support keyboard activation.

#### Scenario: Use compact controls by keyboard or touch
- **WHEN** the reader uses a tile's navigation, message actions or composer keys
- **THEN** controls remain legible, touch targets retain their size and authorized actions can be reached by keyboard

### Requirement: Message footer and truthful clipboard feedback
Conversation actions SHALL appear outside the message background in a separate footer. Message copy SHALL use a compact icon with a touch target of at least 44px on coarse pointers. Recorded prompt timestamps and sender attribution SHALL appear in that footer; absent or invalid times SHALL be omitted. Clipboard actions for messages, pinned prompts, pane commands and terminal captures SHALL indicate the actual copy result, including failure of the fallback copy path.

#### Scenario: Clipboard access fails
- **WHEN** both the clipboard API and fallback copy fail
- **THEN** the interface reports failure rather than success and preserves keyboard focus

### Requirement: Consistent browser interface language
Browser routes and overlays SHALL use concise localized action labels, factual empty states and explicit recovery messages. Chinese copy SHALL distinguish the workspace, panels, agent conversations and tmux panes consistently. Agent transcripts and literal commands SHALL remain unchanged. Settings SHALL distinguish conversation text size from terminal font/size controls, with immediate and persisted effects on their respective surfaces.

#### Scenario: Read an empty layout menu
- **WHEN** no layout has been saved
- **THEN** the menu states that no saved layouts exist and offers a clearly named Save current layout action

### Requirement: Collapsible working conversation preview
Chat SHALL show a collapsed-by-default Live strip while the current agent is working, shared by focused conversations and workspace panels. Expanding SHALL show up to 2,000 rows from the authorized pane capture, including available terminal scrollback. Live SHALL render supported ANSI colors and emphasis with the terminal palette while ordinary selection remains plain text. Pausing SHALL retain the painted frame and its effective palette. Changed captured text or styles indicate new output, including a successful empty capture. A theme response alone SHALL NOT indicate new output. Terminal escape sequences SHALL NOT create HTML, change web navigation or send input. The open panel SHALL cover the chat from the composer edge and stay bounded to that conversation. In a short workspace tile it SHALL make room for readable terminal text inside the tile, while preserving its composer and transcript geometry. Its top handle SHALL resize by pointer, touch and keyboard. The panel SHALL retain its height and disclosure per pane across polling and mode switches, preserve the transcript viewport and drafts, and remain visible at the selected height when the same pane becomes idle or waits for input. Runtime SHALL use the recorded current-state start and server clock when available, and be omitted when unknown. Capture errors SHALL identify unavailable or stale output and retry. Late responses SHALL not appear in a different pane, mode, turn or credential scope, and revoked access SHALL clear cached Live content.

#### Scenario: An observed conversation becomes bound
- **WHEN** the latest turn from a fresh bound transcript identifies the same observed session
- **THEN** the open panel, its height and its frozen reading position survive; a different session starts with a fresh panel

#### Scenario: Clear and missing transcript association
- **WHEN** the server reports a new clear or new-session marker before the first new turn
- **THEN** the old capture and frozen reading position retire. Successive resets retire the reader even when the log lacks timestamps. Repeating the same reset generation preserves the fresh reader. An ordinary empty transcript alone preserves an established reader.
- **WHEN** a formerly observed history can no longer be associated and the working pane is readable
- **THEN** a fresh Live control can read that pane while the conversation reports its association failure.

#### Scenario: Watch an active turn
- **WHEN** the reader expands Live during a working conversation
- **THEN** current output updates without replacing transcript history or changing the draft, and a status refresh retains the open panel until the reader closes it or its source becomes unavailable

#### Scenario: Read earlier terminal output

- **WHEN** the reader scrolls up in Live or selects terminal text and a new capture arrives
- **THEN** the current reading position and capture remain available
- **AND** returning to live displays the latest output and follows the bottom

#### Scenario: Switch sessions during a slow capture
- **WHEN** a capture response arrives after the reader switches to another session
- **THEN** that response cannot populate the new session's Live content

### Requirement: Shared browser composer parity
Focused conversations and workspace panels SHALL share app-style composition: an upward-arrow Send control, terminal keys ordered Tab, Up, Down, Enter, Backspace, Ctrl-C and Esc, and expandable text entry on touch screens. Enter SHALL insert a newline by default; a persisted Return sends preference MAY enable sending. Modified Enter SHALL send, while IME confirmation and key repeats SHALL not submit accidentally. A full-size editor SHALL preserve the same draft. Controls SHALL remain reachable at narrow/short viewports and adapt to visual viewport and safe-area insets.

#### Scenario: Compose on mobile
- **WHEN** the reader opens the input field or expanded editor on a touch screen
- **THEN** it has 44px controls, multiline text, a separate Send action and reachable controls above the reduced viewport

### Requirement: Staged browser attachments
The composer SHALL support images, files, clipboard images/text, drag-and-drop and mobile camera selection through browser capabilities. Selection SHALL stage attachments without uploading or sending. Photos SHALL offer annotation with draw, arrow, box, opaque redaction, colors, undo and clear. Export SHALL retain original dimensions; a smaller export SHALL require an explicit choice after failure. Send SHALL upload staged files with progress and submit one combined message only after every upload succeeds. Upload failures SHALL keep text and attachments, identify size-limit refusals and allow explicit retry. Selection and asynchronous clipboard results SHALL remain bound to their pane and credential.

#### Scenario: Upload fails before send
- **WHEN** a staged file upload is refused or interrupted
- **THEN** no partial message is sent, the draft and files remain available and the error offers an appropriate recovery

### Requirement: Browser draft and recall state
Text drafts SHALL persist per pane in credential- and server-scoped browser storage. Input history SHALL group by project/session and saved phrases SHALL be editable. Recall SHALL insert text for review without sending. Credential revocation SHALL clear private composition state and close related dialogs. File bytes MAY remain in memory only; after a reload the interface SHALL identify attachments that need reselection and retain any unconfirmed-delivery warning.

#### Scenario: Recall a prior message
- **WHEN** the reader selects history or a saved phrase
- **THEN** the text enters the draft without dispatching and another pane or credential cannot inherit that draft implicitly

### Requirement: Pending prompt feedback and retry identity
After Send, Chat SHALL show a temporary prompt with sending/delivered state until a newly recorded matching occurrence arrives. A pre-existing identical prompt SHALL not confirm a new send. Pending prompts SHALL remain scoped to the pane and credential. An unchanged retry SHALL reuse its send identifier; a new message after acknowledgement SHALL receive a new identifier.

#### Scenario: Acknowledged prompt reaches the transcript
- **WHEN** a newly recorded occurrence matches the pending prompt
- **THEN** the temporary row merges into the recorded conversation without duplication

#### Scenario: Uploaded image representation changes
- **WHEN** a submitted local image path appears in a new recorded prompt as a Codex image envelope or normalized Markdown image
- **THEN** the browser uses the same comparison rule as phone and iPad to retire its temporary row
- **AND** differing human text, attachment paths and pre-existing occurrences cannot acknowledge a new send

### Requirement: Speaker identity sheets

User, sender and agent avatars in conversations SHALL be keyboard/touch-activatable
and open an adaptive identity sheet using the app's avatar and information hierarchy.
Sheets SHALL distinguish humans, HQ and agents using the App's identity copy and recorded-fact hierarchy, including shared human quotation and fact ordering. Unrelated browser permissions or current environment information SHALL NOT replace that hierarchy.
Owner agent sheets SHALL read recorded facts from the existing participant-profile
endpoint, with known model/version/provider/permission fields and source/time disclosure.
Historical message profiles SHALL use recorded session and time, including older sessions
of the same agent provider. Missing message identity and guest connections SHALL NOT
request current facts as a substitute. Closing or changing credentials SHALL retire
pending reads. Missing personal/device information and historical identities SHALL NOT
be replaced with inferred current data. Settings SHALL use an icon with a localized
accessible name.

#### Scenario: Inspect a historical speaker

- **WHEN** an older message belongs to the same provider as the currently working session
- **THEN** the sheet requests facts for the message's recorded session and time
- **AND** it does not assign the current session's status or navigation to that message

#### Scenario: Retire profile reads

- **WHEN** a profile closes, another profile opens or access is revoked
- **THEN** a delayed response cannot repaint a different profile or remain visible after revocation

#### Scenario: Missing identity or guest access

- **WHEN** a message lacks recorded identity or the reader is a guest
- **THEN** the sheet explains the unavailable recorded facts without querying a current profile

### Requirement: Session tools preserve the presentation mode

Chat and Terminal SHALL be presentation modes. Trace and Diff SHALL be available
as direct actions beside, but visually separate from, the mode switch in panels and focus. Modes and actions SHALL stay below session identity across viewport sizes. Font size SHALL have one entry in Settings. A tool SHALL retain the
underlying mode, draft and reading position, and retire pending reads on close or
identity/access changes. Readable external sessions SHALL offer Trace without
Terminal, Diff or input. Focused Chat SHALL retain the normal conversation layout.

#### Scenario: Inspect changes from focused Chat

- **WHEN** a reader opens Diff from focused Chat and closes it
- **THEN** the original conversation, selected mode and unsent draft remain
- **AND** Trace is available directly beside the presentation switch

### Requirement: Workspace reading hierarchy

The actual supervisor role SHALL have a distinct pinned section above ordinary
session status groups. Its avatar SHALL use the canonical three-cell gtmux brand mark and an independent status badge. Empty workspaces SHALL offer a usable session-picker action
and a secondary context-specific, attributed excerpt. Native select controls SHALL
retain 44px height, inset arrows and visible focus. Tool summaries SHALL be compact
and unboxed; records without additional input SHALL NOT open empty inspectors.

#### Scenario: Begin from an empty workspace

- **WHEN** the board has no open panels
- **THEN** a clear session-selection action opens the existing searchable picker
- **AND** the atmospheric quotation remains secondary to that action

### Requirement: Authenticated conversation attachment preview

Browser conversation links SHALL reuse the App document reference and metadata
validation contract and owner-only artifact endpoints. An explicit click SHALL load
bounded, digest-verified bytes. Images SHALL have bounded dimensions before decoding.
Closing or losing access SHALL retire reads and release private object URLs. Raw
HTML and arbitrary external resources SHALL NOT execute through the preview.

#### Scenario: Reject corrupted image bytes

- **WHEN** image content differs from its verified metadata digest or size
- **THEN** the preview shows a recoverable failure without decoding that content

### Requirement: Trace opens latest and preserves reading anchors
Trace SHALL open at the newest loaded record regardless of roster status, without a Follow latest mode toggle. Scrolling away SHALL pause implicit tail following; returning to the tail or using a one-shot latest action SHALL resume it. Refresh and loaded history additions SHALL preserve the visible record and its pixel position, including across rendered page boundaries. Explicit range, keyboard, filter and page navigation SHALL take precedence over refresh anchoring.

#### Scenario: Read history during updates
- **WHEN** the user reads an older visible record while new turns or earlier history arrive
- **THEN** its visible pixel position is retained and the inspector does not reopen itself
- **AND** a one-shot latest action remains available without consuming toolbar space

### Requirement: App-aligned session list sections
Desktop and mobile browser session lists SHALL use the App's status glyphs and secondary row information. A recorded error SHALL override the completed badge and error/background text SHALL replace the normal location line. Every populated roster section, including HQ and external sections, SHALL expose a counted, keyboard-accessible collapse/expand control. Choices SHALL persist through polling and reload; collapsed rows SHALL not participate in radar keyboard navigation.

#### Scenario: Inspect an errored idle session
- **WHEN** an idle session has a recorded error
- **THEN** both browser list entrances show the amber error badge and error text instead of a green completion tick and pane-only secondary text

#### Scenario: Keep a section collapsed
- **WHEN** a section is collapsed and its rows change or the page reloads
- **THEN** the section remains collapsed with its updated count and an explicit expand action

### Requirement: Scoped typography and touch input tools
Settings SHALL group display, conversation and terminal preferences with labeled touch-sized controls and viewport-bounded scrolling. Conversation prose and exact focused/tiled terminal sizes SHALL update immediately and survive reload. Reset SHALL restore defaults. Extra terminal keys and input tools SHALL appear for primary coarse/touch input and remain hidden for desktop pointer/keyboard input, independently of viewport width. Composer, attachments, send and drafts SHALL remain available across input-device changes.

#### Scenario: Adjust text while reading
- **WHEN** the reader changes conversation or terminal size
- **THEN** the matching rendered text changes without reload and retains that setting after reload
- **AND** a terminal tile uses the same selected size as the focused terminal

#### Scenario: Resize a desktop window
- **WHEN** a desktop browser window becomes narrow
- **THEN** the touch input-tools row remains hidden and the ordinary composer retains its draft

### Requirement: Direct compact appearance settings
Browser settings SHALL expose System, Light and Dark as immediately selectable choices, without opening a menu. The control SHALL retain native radio keyboard and selection semantics, persisted preferences and system following. Settings SHALL avoid redundant singleton headings and keep labels, size sliders and short hints compact while preserving touch targets and viewport bounds.

#### Scenario: Switch appearance in one action
- **WHEN** a reader activates a visible appearance choice
- **THEN** the page applies it immediately, exposes its selected state and preserves it after reload
- **AND** selecting System resumes following system appearance

### Requirement: Compact readable conversation activity
Browser conversation activity SHALL avoid stacked outer row padding around its disclosure targets. Call rows SHALL retain at least 44px touch targets, readable text/icons and full recorded-input expansion while reducing redundant gaps between messages, copy controls and turns. Separate turns SHALL remain visually distinct, and external conversations SHALL use the same rendering rules.

#### Scenario: Read a long expanded call group
- **WHEN** a reader expands a group of recorded calls
- **THEN** each single-line call uses one compact touch-sized row and opens its full recorded input without changing the conversation or sending input

### Requirement: App-aligned session heading casing
The desktop and narrow browser rosters SHALL use the App's uppercase English category headings, including status and external categories. Chinese labels SHALL remain unchanged. Hide/Show actions SHALL keep sentence case, and inline session statuses SHALL retain the shared status vocabulary rather than inheriting heading capitalization.

#### Scenario: Category disclosure in either browser roster
- **WHEN** an English-speaking user opens or collapses a session section on desktop or mobile web
- **THEN** its category name matches the App's uppercase heading
- **AND** the disclosure action remains Hide or Show with its normal touch target

### Requirement: Independent trace disclosures and detail modes
Browser Trace SHALL provide independent Turns and Calls bulk disclosures. Every
contiguous call run, including one or two calls, SHALL remain independently openable
as a counted row with tool names. Explicit bulk defaults SHALL apply to new groups;
individual choices SHALL survive same-scope refresh. Filtering SHALL reveal matches
without mutating those choices. Folding-induced scrolling SHALL NOT resume tail
following. The rendered page bound SHALL include projected group rows.

#### Scenario: Read a collapsed run while new activity arrives
- **WHEN** calls are collapsed and one run is opened before more records arrive
- **THEN** the opened run and visible reading anchor remain stable and new runs inherit the bulk choice
- **AND** expanding Calls does not expand collapsed Turns

#### Scenario: Inspect context and return from details
- **WHEN** an authorized reader selects recorded context
- **THEN** Overview, Preview, Raw content and Source show actual facts, formatted text, original text and provenance respectively
- **AND** no absent model request, call timestamp, timing, token count or tool result is invented
- **AND** closing a record hidden by folding returns focus to its visible parent disclosure

### Requirement: Navigable compact browser settings
Browser Settings SHALL use Appearance, Chat and Terminal sections with short hints,
category navigation and bounded internal scrolling. Wide panels SHALL use side
navigation and narrow panels a horizontal row. Light, Dark and System SHALL have
recognizable icons and native radio behavior. Existing immediate/persisted preference
semantics, Escape/focus return and desktop/touch target sizes SHALL remain effective.

#### Scenario: Change system appearance from a narrow panel
- **WHEN** a reader opens Settings at 320px and selects System
- **THEN** all categories and choices remain reachable without page overflow
- **AND** system changes update appearance while explicit Light or Dark overrides them

### Requirement: Trace navigation preserves system shortcuts and record identity
Trace keyboard navigation SHALL handle unmodified direction/Home/End keys without consuming Alt/Control/Command combinations. Trace readers SHALL prefer opaque recorded source identities to prompt/time occurrence counts. For older clockless data with repeated prompts, recorded content SHALL distinguish otherwise ambiguous turns without changing a single streaming turn's key.

#### Scenario: Modified direction key in event details
- **WHEN** the reader presses Command-Left, Control-Home or Alt-Right
- **THEN** the component does not change the selected detail or consume the shortcut

#### Scenario: Repeated prompts across loaded history
- **WHEN** earlier or later turns are loaded around a selected repeated prompt
- **THEN** its source-identified tool detail remains associated with the same recorded turn

### Requirement: Complete compact code and structured working-tree Diff
The browser SHALL load complete selected tool input on reader intent with truthful loading/failure/retry states and original copying. Code formatting and Diff structure SHALL share the native model. Working-tree Diff SHALL present file cards, file and hunk counts, line ranges and old/new line numbers with independent disclosure and syntax colors. Long hunks SHALL mount in readable batches and narrow layouts SHALL wrap without widening the page.

#### Scenario: Context and code are read in the same trace
- **WHEN** the reader switches from a tool call to context Raw content without a code-language field
- **THEN** the content stays readable and exact without a rendering exception
- **AND** system shortcuts, historical viewport and private-scope retirement remain intact

### Requirement: Distinct adaptive trace detail navigation
Trace SHALL distinguish returning from record details from closing the tool. A compact
reader SHALL provide a leading Back action and a wide inspector a trailing Hide details
action. Resizing between phone, tablet and desktop widths SHALL retain the selected
original call, contain the inspector and preserve keyboard focus when details close.

#### Scenario: Resize an inspected call through tablet multitasking widths
- **WHEN** the viewport changes through portrait, landscape and narrow tablet widths
- **THEN** the original selected source remains readable without widening the page
- **AND** closing details restores focus to its original record without sending input

### Requirement: Compact Diff controls and folded Trace entry
Browser working-tree Diff SHALL preserve recorded whitespace and code layout without a format control. Wrapping SHALL change only line presentation, retaining shared syntax colors and one compact source-number gutter. Copy SHALL retain the original patch. Trace SHALL begin with folded turns and preserve manual disclosure choices across updates; newly arriving turns SHALL remain folded unless the reader chose a bulk-open default.

#### Scenario: Change wrapping without rewriting the patch
- **WHEN** a reader opens a patch and toggles wrapping
- **THEN** recorded code layout, syntax colors and original source numbers remain intact and copying yields the complete original patch
- **AND** Diff has no format control

#### Scenario: Open Trace while new turns arrive
- **WHEN** Trace is first opened and another turn arrives
- **THEN** every turn remains folded until the reader explicitly opens it or searches its records

### Requirement: Shared code cards and nested call ownership
Chat and Trace SHALL share code presentation and pure reading transforms. Static recorded command wrappers MAY expose separately labelled embedded Python/JavaScript script previews, with Full call first and initially selected, followed by each outer command and its embedded scripts in recorded expansion order. Copy SHALL preserve complete recorded input. Dynamic expressions SHALL NOT be evaluated. Compact Python formatting SHALL preserve literal content and statement-suite ownership or fall back verbatim. Raw mode SHALL remain unchanged. Expanded tool groups SHALL visually indent their children and expose their group position, preserving stable identities and refresh anchors.

#### Scenario: Read a Python heredoc inside a JavaScript tool call
- **WHEN** a complete static command contains a Python heredoc
- **THEN** Preview offers Python syntax and compact formatting alongside Full call
- **AND** original-copy and Raw content preserve the complete recorded wrapper

#### Scenario: Read an interpreter argument array recorded by Run command
- **WHEN** a recorded JSON argv array, or static command field array, explicitly identifies a shell command or interpreter inline script
- **THEN** Chat and Trace on browser and App offer the same derived language views after the complete original call
- **AND** unknown executables, script paths, dynamic expressions and incomplete wrappers remain original rather than guessed as Python
- **AND** Copy and Raw content preserve the original array and arguments without execution

#### Scenario: Expand five consecutive tool calls
- **WHEN** a counted tool group expands
- **THEN** its five calls have a visible nested relationship and recorded group positions
- **AND** the following progress record returns to the outer level

### Requirement: Conversation navigation preserves reading position
Long browser conversations SHALL provide a bounded loaded-turn overview with proximity emphasis, summary preview and explicit navigation. Desktop pointer and keyboard input and mobile touch SHALL be supported. Original source turn ordinals SHALL be used when provided, and overview navigation SHALL NOT send agent input or load hidden private content.

#### Scenario: Preview and navigate a long conversation
- **WHEN** a reader hovers or focuses the overview, or taps it on mobile
- **THEN** the corresponding loaded turn's short prompt and reply are previewed
- **AND** an explicit jump locates that turn without changing the session

#### Scenario: A new turn arrives while reading earlier content
- **WHEN** the conversation refreshes while the reader is away from the tail
- **THEN** their reading position is preserved
- **AND** the overview remains bounded for large loaded histories

### Requirement: Browser trace presentation shares native semantics
Browser Trace SHALL consume the same typed analysis, record labels, tool classification, summaries, filter names and detail labels as the App. Tool glyphs SHALL use the existing shared activity icon semantics.

#### Scenario: The same transcript is opened on both clients
- **WHEN** a tool, message or context record is displayed
- **THEN** its semantic label and summary match across clients without inventing output or timing data

#### Scenario: A recent window starts at original turn 253
- **WHEN** turns 253 through 256 each contain a request and reply without calls
- **THEN** the loaded-window count is four turns and eight records
- **AND** each turn reports zero calls and two messages, with context counted separately when present
- **AND** original turn ordinals remain unchanged when earlier pages are loaded

#### Scenario: Selecting a record uses the native detail conventions
- **WHEN** a reader opens Trace and then selects a record
- **THEN** the reader initially sees folded turns in a full-width list and selection opens Preview
- **AND** the reply label, tool icon, speaker profile and detail metadata match the App
- **AND** complete session identities remain available in Overview and Source without crowding ordinary headings

### Requirement: Terminal grids fit their actual host bounds
Terminal padding and host size changes SHALL be accounted for by the terminal fit operation, including composer, maximization, font and viewport changes. Disposal SHALL cancel pending fitting observers.

#### Scenario: A narrow terminal is resized or maximized
- **WHEN** its available width or height changes
- **THEN** the grid remains within the host with its rightmost column visible
- **AND** resizing does not clear the existing screen

### Requirement: Conversation readers keep earlier windows reachable
Browser Chat SHALL expose existing bounded earlier-history cursors in focus and
tiles, reuse shared transcript merge rules, and retain the visible reading anchor,
expanded tools and code selection through prepends and recent-window refreshes.
It SHALL fence requests by current credential and canonical conversation identity.

#### Scenario: Earlier history arrives while recent output updates
- **WHEN** the reader loads an earlier page and a recent-window poll completes
- **THEN** contiguous history remains ordered, the visible turn stays anchored,
  and missing overlap or source reset is explicit rather than silently joining a gap

#### Scenario: A request loses scope or its target changes
- **WHEN** history is denied or the active conversation changes before completion
- **THEN** the stale reply cannot populate another conversation or grant input

### Requirement: Readable external sessions share desktop tile management
Readable external conversations SHALL support desktop double-click and drag to
independent, resizable workbench tiles. Saved layouts SHALL resolve their canonical
session/home identity against the current authorized roster. Presentation SHALL NOT
create a tmux pane, terminal input permission or a replayable execution command.

#### Scenario: Two external conversations are opened together
- **WHEN** the reader opens two readable external sessions on a desktop
- **THEN** both tiles coexist, retain their own conversation and geometry, and can
  enter and leave focus without replacing the other tile

### Requirement: Reader chrome follows the App vocabulary
Turn rows SHALL avoid repeating the agent name on every turn. Expanded Live SHALL
use a readable terminal surface and retain manual scrolling. Code actions SHALL
have consistent icon-button chrome and accessible names. Horizontal indicators
SHALL have reading space clear of the final text baseline.

#### Scenario: Code and execution paths scroll horizontally
- **WHEN** the reader reaches the bottom and scrolls a long line horizontally
- **THEN** the last line stays readable and its copy action remains reachable

### Requirement: Compact semantic activity and non-overlapping maximized headers

Browser Activity and Trace SHALL use the shared App presenter for recorded semantic actions while preserving raw method names, inputs and record counts in details. Complete bounded argv MAY be formatted for previews without evaluation or inferred call hierarchy. Fine-pointer Activity rows SHALL retain a minimum 30px height; touch rows SHALL retain 44px targets. A maximized pane SHALL reserve header space for Restore layout, title and window controls, follow board resizing, and restore its original dimensions.

#### Scenario: Narrow maximized pane with a long title
- **WHEN** the reader maximizes a pane and narrows the browser
- **THEN** the named return icon, ellipsized title and window controls remain separate and usable
- **AND** restoring returns the prior pane dimensions

### Requirement: Shared branded loading motion
All browser branded page/tile loaders SHALL use fixed App100-unit geometry and
a1.8s cyan-focus cycle ordered top-right, bottom, top-left. Reduce Motion SHALL
keep a static top-right highlight, including live preference changes. Decorative
panes SHALL be hidden from accessibility; a present label SHALL form one status.
Loading motion SHALL NOT change request cancellation, empty/error semantics or
input authorization; completed/retired views SHALL remove their loaders.

#### Scenario: Loading resolves or the view changes
- **WHEN** a pending Chat read completes or is retired by switching to Terminal
- **THEN** its loader and focus animations leave the visible view and a late reply cannot restore them

### Requirement: Consistent role, touch and attachment feedback
HQ SHALL remain a separate role in both narrow radar and wide workbench layouts,
without entering ordinary status groups. Coarse-pointer mode switches and conversation
fold controls SHALL retain44px targets. Built-in English activity labels SHALL use the
shared lowercase status mapping without rewriting agent-authored prose.
Composer sending SHALL use the shared three-pane loading geometry, including a static
Reduce Motion state; filled controls MAY use a contrasting foreground highlight.
Attachment progress SHALL appear inside its thumbnail with queued, preparing, uploading,
saving, complete and failed stages. Percentages SHALL use actual computable byte progress;
body completion SHALL remain saving until a valid saved-path response. Failure SHALL
retain the attachment and draft for explicit retry. Image edit and remove SHALL have
independent targets; multi-image selection SHALL stage the batch without serial editors.

#### Scenario: All bytes were sent but the server has not acknowledged persistence
- **WHEN** an upload reaches loaded=total or its body-complete event fires
- **THEN** the thumbnail shows saving rather than100% or complete
- **AND** a valid successful saved-path response completes that attachment
- **AND** timeout, denied upload or invalid saved path keeps a failed attachment for retry

#### Scenario: HQ changes status on a narrow browser
- **WHEN** the supervisor changes between waiting, working and idle
- **THEN** it remains in Headquarters and ordinary groups/counts exclude that role

### Requirement: Full conversation header state
Workbench panels and focused Chat/Terminal SHALL present the existing roster state
across the full conversation header using an opaque low-saturation background, a
semantic top edge and a non-color symbol for known agent states. Focused Chat/Terminal
SHALL also show the localized status label. Workbench panels SHALL expose that label
to assistive readers without taking another line and keep the pane ID beside the title.
Working SHALL use cyan, waiting red, idle green and running gray with the idle label. An explicit
error SHALL take precedence in amber for agents and readable conversations. Plain
terminals and unavailable states SHALL remain neutral. Light and dark backgrounds
and inks SHALL be calibrated separately with normal header text contrast at least
4.5:1. Waiting SHALL NOT add perpetual attention motion. Header state SHALL remain
distinct from keyboard focus and SHALL NOT infer status from prompt text or alter
capabilities, drafts, reading position or tools.

#### Scenario: One of several conversations changes state
- **WHEN** the existing bounded roster read reports a state or explicit error change
- **THEN** only the corresponding header updates its fill, edge, localized status and symbol
- **AND** focused Terminal updates without fetching or redrawing hidden Chat

#### Scenario: A pane has no current roster status
- **WHEN** the roster has no state for an open agent pane
- **THEN** the header uses the neutral unavailable state and preserves the view

#### Scenario: A focused conversation is retired
- **WHEN** the user returns home, changes credentials or loses access
- **THEN** the conversation header state is cleared
- **AND** a delayed response cannot restore that retired state

### Requirement: Visibility-gated browser polling and conditional transcript reads
The browser mirror SHALL stop Workbench tile terminal polling when the Workbench is inactive or the tile is removed, pause active radar, pane, chat, and options polling while `document.hidden` is true, trigger an immediate refresh when `visibilitychange` restores visibility, and send per-pane/per-tile `If-None-Match` headers on chat transcript polls so `304 Not Modified` responses skip JSON parsing and DOM updates.

#### Scenario: Hidden browser tab and unchanged chat transcript
- **WHEN** the browser tab is hidden or a chat poll receives `304 Not Modified` for its current `ETag`
- **THEN** hidden pollers issue no requests until `visibilitychange` refreshes the active view, and `304` responses short-circuit without parsing JSON or rebuilding the chat DOM

### Requirement: Flex-stacked single-pane Web terminal and resilient key uncertainty recovery

The single-pane Web terminal view (`#pane`) SHALL stack `#pinned`, `#term`, `#reply-bar`, `#pane-input`, and `#pane-ro` in a vertical flex layout without fixed header or composer pixel offsets, re-fitting xterm when `#term` resizes. When a legacy or digit key send returns network or 5xx uncertainty while `cap` is null, `terminal-keys.js` SHALL render recovery actions without throwing when `cap` arrives.

#### Scenario: Uncertain legacy key send followed by capability refresh

- **WHEN** a legacy or digit key send returns HTTP 503 while `cap` is null and `cap` subsequently loads
- **THEN** the uncertainty notice renders without throwing a `TypeError`, keeps `"Continue without retry"` interactive, and retains the original key name if retried

### Requirement: Show in-flight background tasks in Web conversation live strip

When an agent reports `bg: true`, the Web conversation view's bottom live strip (`.chat-live`) SHALL remain visible in both `idle` and `working` states, rendering an amber `⧗` background-task indicator and truncated `bg_text` summary (or structured `.live-bg-list` rows when `bg_items` is present). Collapsed `.chat-live` SHALL auto-size (`height: auto; min-height: var(--live-strip-height)`) so multi-line `.live-bg-list` rows are never clipped above the composer, and SHALL sync `.conversation-main`'s `--live-strip-height` custom property so conversation scroll padding clears the strip. Clicking the strip SHALL toggle live terminal output without dismissing the strip on collapse while `bg` remains true; once `status` is not `working`, `bg` is false, and the strip is collapsed, it SHALL be removed.

When rendering `agent.queued_prompts` in Web and Mobile Chat views, queued items whose normalized text matches (or is a truncated prefix of) either an optimistic local pending prompt OR the active trailing persisted turn (`!hasReply || status === 'working'`) SHALL be deduplicated so a prompt that has already landed in the transcript does not render twice alongside a dashed `Queued` copy.

#### Scenario: Idle Web conversation with background work

- **WHEN** `syncChatLive` receives an `idle` agent with `bg: true`, `bg_count: 2`, and `bg_text`
- **THEN** `.chat-live` is mounted with `data-bg="1"`, amber `⧗` status/summary text, and a live-output toggle
- **AND** opening and closing the strip keeps it visible until `bg` becomes false

#### Scenario: Working Web conversation with background work

- **WHEN** `syncChatLive` receives a `working` agent with `bg: true` and `bg_text`
- **THEN** `.chat-live` preserves the working status and clock while displaying the amber `⧗` background summary inline

### Requirement: Desktop composer keys, state-preserving Diff, and Tile approvals

Web desktop sessions (`pointer: fine`) SHALL keep composer quick-tools (snippets, input history, terminal keys entry, and control keys) accessible. Web Diff polling SHALL preserve expanded paths, wrap preference, and scroll offset while offering Expand/Collapse all and error Retry. Workbench tiles SHALL render waiting approval cards and refresh Chat after sends, and Focused Terminal arrow keys SHALL NOT hijack scrolling to switch panes.

#### Scenario: Desktop composer exposes snippets, history, and terminal keys

- **WHEN** a user opens a writable session in a desktop browser (`pointer: fine`)
- **THEN** `.cx-keys` remains visible with Quick replies, Input history, and Terminal keys controls enabled

#### Scenario: Diff poll preserves tree state and supports Retry

- **WHEN** `/api/diff` returns updated content while directories/files are expanded or Wrap is off
- **THEN** the expanded paths and Wrap preference are preserved across the re-render
- **AND** an initial load failure renders an actionable Retry button

#### Scenario: Workbench tile renders approval card and refreshes Chat on send

- **WHEN** a workbench tile's agent enters `waiting` or receives a sent message in Chat mode
- **THEN** the tile renders the waiting approval controls and refreshes its tile transcript after sending

### Requirement: Focused status parity, Chat navigation, and Trace Jump-to-Chat

Web `pollConversationStatus` SHALL track `error`, `error_text`, `bg`, `bg_count`, `bg_text`, and `since`, syncing `lastAgents` and server clock; focused headers and `.chat-state` SHALL show amber `errored` and `bg` cues consistently. Web Chat SHALL offer Jump-to-Bottom and Expand/Collapse all, and Web Trace SHALL provide a Jump-to-Chat action that closes Trace and highlights the matching turn in Chat.

#### Scenario: Errored and background states stay consistent across header and chat banner

- **WHEN** an `idle` pane reports `error: true` or `bg: true` in focused view
- **THEN** both `#bar` and `.chat-state` reflect the errored/background state without showing green `idle`

#### Scenario: Trace jumps directly to the matching turn in Chat

- **WHEN** a user activates `Jump to chat` on a Trace inspector record
- **THEN** the Trace dialog closes and Chat scrolls to and highlights the corresponding turn

### Requirement: Web Chat displays a trailing error banner with Retry and Terminal actions
When `agent.error` is true in Focused Chat or a Workbench Tile in Chat mode, the browser UI SHALL render a `.chat-error` banner with `agent.error_text`, a Retry button, and a Terminal switch button.

#### Scenario: Errored session renders inline error banner in Web Chat
- **WHEN** Focused Chat or a Workbench Tile renders an agent with `error: true` and `error_text`
- **THEN** `.chat-error` displays the error text and provides working Retry and Terminal buttons

### Requirement: Desktop workbench exposes an All-Panes entry that adds panes to the board
The desktop workbench top bar SHALL provide an opt-in **All panes** control opening the separate tmux pane browser without merging plain panes into the agent sidebar rail. When opened from the desktop workbench, returning from All panes SHALL restore the workbench, and choosing any pane (agent or plain shell) SHALL return to the workbench and add or focus that pane as a workbench tile.

#### Scenario: Open a plain shell pane onto the desktop workbench
- **WHEN** a user on a wide screen clicks All panes in the workbench top bar and chooses a `tier:"plain"` shell pane
- **THEN** the workbench returns with that shell pane opened as a terminal tile on the board
- **AND** clicking Back in All panes returns to the workbench instead of the narrow radar

### Requirement: Web settings provides a browser disconnect action
The Web settings panel SHALL expose a confirmation-gated **Disconnect this browser** control when a browser credential is active, without altering the existing three settings category tabs. Confirming disconnect SHALL remove the stored browser token and saved composer drafts in this browser, close active views and dialogs, and return to the unpaired access gate.

#### Scenario: Owner disconnects the current browser from Settings
- **WHEN** an authenticated user opens Settings, activates Disconnect this browser, and confirms
- **THEN** `gtmux.token` and saved `gtmux.compose:*` drafts are cleared from `localStorage`, open views and dialogs close, and the pairing access gate is shown

### Requirement: Workbench layout presets save through an in-app modal dialog
Saving a desktop workbench layout preset SHALL use a styled, keyboard-accessible in-app modal dialog instead of `window.prompt()`. Submitting an empty name SHALL keep the dialog open with an inline validation message; submitting a valid name SHALL persist the preset and update the active layout label, and cancelling or pressing Escape SHALL close the dialog without saving.

#### Scenario: Save a layout preset via the in-app modal
- **WHEN** the user chooses Save current layout in the workbench Layout menu, enters a layout name in the modal dialog, and submits
- **THEN** the preset is saved and selected in the Layout menu without invoking `window.prompt()`
- **WHEN** the user clears the input and submits
- **THEN** an inline validation message is shown and no empty preset is saved

### Requirement: Browser chat autolinks and bare HTTP(S) URLs

Browser Markdown (`mdRender` and `mdPreview`) SHALL recognize CommonMark angle-bracket autolinks (`<http://...>`, `<https://...>`, `<mailto:...>`) and bare `http://` / `https://` prose URLs with balanced trailing punctuation trimmed, emitting `<a target="_blank" rel="noopener noreferrer">` elements while keeping code spans, placeholders, and unsafe/local angle brackets non-interactive and preserving whole URLs across preview truncation.

#### Scenario: Angle-bracket and bare URLs in browser Chat

- **WHEN** a prompt or reply contains `<https://example.org/install>` or `(https://example.org/docs_(v2))`
- **THEN** browser Chat renders `_blank` `noopener noreferrer` links to `https://example.org/install` and `https://example.org/docs_(v2)` without surrounding `< >` or outer parentheses

#### Scenario: Unsafe schemes and truncated preview inputs

- **WHEN** browser Markdown renders `<file:///tmp/a>`, `<javascript:alert(1)>`, `` `https://example.org` ``, or `mdPreview` truncates a long message across a URL
- **THEN** unsafe/local angle brackets and code spans have no `href`, and `mdPreview` never emits a shortened URL destination

### Requirement: Browser settings include language, default view mode, connection summary, and resilient keyboard dismissal
The browser `#settings` panel SHALL offer Language (`System` / `English` / `中文`, persisted in `gtmux.lang` and applied immediately), Default view mode (`Chat` / `Terminal`, defaulting to `Chat` for newly opened agent windows and Workbench tiles while keeping plain shell panes in `Terminal` and honoring saved tile modes, persisted in `gtmux.paneMode`), connection role/host context above Disconnect, and reset feedback. Pressing `Escape` anywhere while `#settings` is open SHALL close `#settings` and restore focus to its trigger without leaking to background navigation, and resizing the viewport SHALL re-anchor `#settings`.

#### Scenario: Switching browser language updates UI immediately
- **WHEN** a user selects `中文` or `English` in `#lang-sel` inside `#settings`
- **THEN** `gtmux.lang` persists the selection and chrome labels and document `lang` update immediately without reloading the page

#### Scenario: Document-level Escape closes settings even when focus moved outside the panel
- **WHEN** `#settings` is open and focus is on `document.body` (outside `#settings`) and the user presses `Escape`
- **THEN** `#settings` closes and focus returns to `#gear` or `#wb-gear` without navigating away from the current view

### Requirement: Same-origin Web server switcher and Connected Servers management
The Web client SHALL stay visually unchanged when no remote servers are paired, SHALL provide owner-only Connected Servers management (`add`, `rename`, `remove`) inside Settings, and SHALL display a header Server Switcher pill once at least one remote server is connected so users can switch between the local host and any paired remote over `/api/remote/<id>` without changing browser origin or re-pairing.

#### Scenario: Single-machine Web view shows no server switcher pill
- **WHEN** an owner opens the Web client on a host with zero paired remote servers
- **THEN** the header omits the server switcher pill while Settings still provides a `Connect server` action to pair a remote host

#### Scenario: Switching Web to a paired remote routes API calls and SSE through /api/remote/<id>
- **WHEN** an owner selects a paired remote server (`bwh`) from the header Server Switcher (or opens `/?server=bwh`)
- **THEN** the Web client routes `/api/agents`, `/api/panes`, `/api/stream`, and pane actions through `/api/remote/bwh/api/...`, clears previous host pane state, and allows switching back to the local host cleanly

### Requirement: All Panes browser provides scannable hierarchy, vector fold controls, and quick filters
The Web All Panes browser SHALL render session group headers with accessible vector SVG fold chevrons (`>= 14px`), opaque sticky backgrounds, visible row dividers, hover/focus affordances, a bounded desktop reading measure (`max-width: 960px`), and quick filter pills (`All`, `Agents`, `Shell`, and `Needs attention` when applicable) that compose with search.

#### Scenario: Collapsing and expanding a session uses an SVG chevron and preserves sticky boundaries
- **WHEN** the user views the All Panes browser on desktop or mobile
- **THEN** each session header displays an SVG fold icon (never a bare `▸`/`▾` character), a bottom divider, an opaque sticky background, and a hover highlight
- **AND** wide viewports keep session titles and status rollups within a centered reading column

#### Scenario: Filtering All Panes by category composes with search
- **WHEN** the user selects `Agents`, `Shell`, or `Needs attention` in the All Panes filter bar
- **THEN** only matching panes and their containing sessions remain visible alongside any active search query, and switching back to `All` restores the complete inventory

### Requirement: Tabbed dialogs maintain symmetric vertical breathing room and prevent card clipping
Tabbed browser dialogs such as HQ Hub SHALL apply symmetric top and bottom padding around tab bars below header dividers and wrap diagnostic KPI grids cleanly without right-edge overflow.

#### Scenario: HQ Hub tabs sit centered between dividers
- **WHEN** HQ Hub is opened on desktop or mobile
- **THEN** `.hq-hub-tabs` applies equal non-zero top and bottom padding between the header border and tab-bar border, and Machine KPI cards stay contained within the dialog body width

### Requirement: Owner-only inline unread review markers and toggles in Web mirror

In owner mode, the Web mirror SHALL keep flagged sessions inside existing execution-state sections (`Waiting`, `Errored`, `Working`, `Idle`) without a separate **Needs review** section. Flagged **Idle** rows SHALL sort first by `review_at` descending with auto-dot vs `>= 14px` SVG bookmark icons, a **Clear all / 全部已看** control on the **Idle** header when unread items exist, mark/clear toggles, and `auto_clear` on viewing `"auto"` panes. Guest views SHALL hide badges and controls.

#### Scenario: Owner Web review section and guest isolation

- **WHEN** an owner views the Web radar with flagged idle sessions
- **THEN** flagged idle panes appear at the top of **Idle** (with no separate `needs_review` section) alongside a **Clear all** action on the **Idle** header, and opening an `"auto"` session sends `auto_clear`
- **AND** when a guest views a shared Web link, no unread badges or review-flag mutation controls are rendered

### Requirement: Scoped browser send recovery

The system SHALL keep uncertain input recoverable until its own evidence arrives.

#### Scenario: Scoped browser send recovery under contention

- **WHEN** a status reply names a different send or terminal output merely quotes a prefix
- **THEN** the pending draft remains recoverable

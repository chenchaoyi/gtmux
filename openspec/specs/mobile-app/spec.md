# Mobile App Specification

## Purpose

A phone app (the third surface) to monitor your tmux coding agents remotely, get
lock-screen push when one needs you, and — gated only by the pairing bearer token —
type back into a pane to unstick or steer an agent. Its look mirrors the menu-bar
app, so all three surfaces read as one product.

## Requirements

### Requirement: Terminal captures respect screen history boundaries

The shared pane capture used by phone, iPad and web SHALL select its history range
inside one tmux command queue. Normal screens SHALL include the existing bounded
scrollback; alternate screens SHALL expose only their current frame, never the
frozen normal-screen history. Capture SHALL preserve ANSI, physical rows, trailing
blank rows and bottom-relative cursor geometry, and SHALL NOT clear buffers,
restart clients or synthesize terminal history from conversation logs.

#### Scenario: An alternate-screen Codex follows older shell output

- **WHEN** normal history contains an old git file list and the active alternate screen contains a later Codex turn
- **THEN** the Terminal response contains only the active frame, without a false join to the old list
- **AND** after the program returns to its normal screen, real bounded scrollback remains available

### Requirement: Interactive controls use spoken labels

The phone and iPad SHALL give interactive controls a short, meaningful label in the
selected language. Automation identifiers SHALL live in `testID` and SHALL NOT be
spoken as accessibility labels. Connection-page helper text SHALL remain legible in
light and dark appearance.

#### Scenario: A screen reader reaches the composer

- **WHEN** VoiceOver focuses send, attachment, or expand
- **THEN** it hears the action in the selected language rather than a test identifier

#### Scenario: The user reaches HQ or a numbered answer

- **WHEN** accessibility focuses the HQ card or an approval choice
- **THEN** HQ names its opening action and fleet state, and each choice names its
  number and actual answer, with a button role; automation retains its test identifier

### Requirement: Pair with a Mac

The system SHALL let the user pair a Mac by host+token, a scanned pairing QR, or a
guest share link, validating reachability + token before saving the pair to the device
Keychain. On receiving a credential the app SHALL detect its KIND: an **enroll code** is
redeemed via `POST /api/enroll` into a `device` (owner, full) token — carried either
by the structured pairing QR or by a pair link (`…/#c=<code>`, the browser medium of
`gtmux pair`), so scanning any pairing medium works; a **share link's code** (the
`#code=<code>` a `gtmux share` link carries now, scanned or pasted whole, or typed as the
code beside the address) is redeemed via the same `POST /api/enroll` for that link's own
token and kept with the scope the response reports (`guest` when an older Mac reports
none); a **guest token** (the `#g=<token>` an older share link carried; legacy `#t=` links
are still accepted) is used directly as the bearer, without enrollment. Any path in the
link's address (a Direct server's `/p<port>`) is part of the Mac's address and kept. After connecting, the app SHALL read `GET /api/share` to resolve its
scope — `all:true` ⇒ owner (full); otherwise a **guest** scoped to the returned
`view_panes` (viewable) and `panes` (typable) — and enter the matching mode.

#### Scenario: Manual pairing

- **WHEN** the user enters the Mac's reachable host and token and connects
- **THEN** the app verifies `/api/health` + an authed call, saves the pair to the
  Keychain, and shows the Radar; a failure gives a plain reachability diagnosis

#### Scenario: A pairing request nothing answers ends with a diagnosis

- **WHEN** a pairing step (the enroll redeem, the health check, or the authed check) gets
  no answer within 15 seconds, for example because a VPN on the phone swallows it
- **THEN** the app stops waiting (the enroll request is cancelled), leaves the spinner,
  and reports the server as unreachable, with a hint to retry with any VPN or proxy off;
  "token rejected" is shown only when the server answered 401/403, never for a request
  that timed out, dropped, or got an edge's 5xx

#### Scenario: Open a share link that carries a code

- **WHEN** the user scans or pastes `https://<host>/p<port>#code=4F7K-Q9X2`, or types the
  address and `4F7K-Q9X2` as the code
- **THEN** the app redeems the code at `https://<host>/p<port>/api/enroll`, keeps the
  returned token as a guest (the scope the Mac reports), and saves nothing if the code is
  refused

#### Scenario: Pair as a guest from a share link

- **WHEN** the user opens or scans a `gtmux share` guest link/QR (a `#g=<token>` URL, or a legacy `#t=` one)
- **THEN** the app stores that guest token as its bearer WITHOUT enrolling, reads
  `GET /api/share`, sees `all:false`, and enters guest mode scoped to the returned
  `view_panes`/`panes`

#### Scenario: Repeat pairing preserves a single saved connection

- **WHEN** an owner scans a new valid code for a saved endpoint or one of its previously
  authenticated alternate addresses
- **THEN** the app replaces its credential in place, preserving local name, order,
  notification choice, alternate addresses and route; equivalent URL spellings and
  pre-existing duplicates collapse with the selected URL kept consistent
- **AND** names and Direct place IDs never identify a server; unknown DNS/IP aliases,
  schemes, non-default ports and routing paths remain distinct without identity proof

#### Scenario: Concurrent or abandoned pairing does not change another connection

- **WHEN** camera frames or taps arrive together, or a response arrives after cancel,
  sheet dismissal or a target switch
- **THEN** only one operation is admitted and an abandoned operation cannot save or
  select its target; the scanner can be opened again with a fresh admission latch
- **AND** saved-list mutations serialize against the latest committed snapshot, so
  delayed callbacks cannot discard another mutation

#### Scenario: Credential persistence fails after a one-time code was redeemed

- **WHEN** the Keychain rejects or returns false for the credential write
- **THEN** the previous list and connection remain applied; the sheet explains the
  save failure and offers Retry saving without redeeming the spent code again
- **AND** cancel is disabled while a native write is committing; leaving before a
  successful save or losing the redemption reply requires a new code, without
  relaxing the server's single-use, five-minute or restart-invalidated code rules

#### Scenario: Response bodies and old connections cannot keep pairing stuck

- **WHEN** enrollment headers arrive but its response body stalls
- **THEN** the same 15-second deadline stops waiting and cancels the request; a late
  body cannot report success or save credentials
- **AND** a successful repeat pair dismisses the add sheet, while rejected/expired
  codes and unreachable routes show actionable English and Chinese feedback
- **AND** after credential replacement the old SSE subscription is closed, and old
  HTTP or SSE callbacks cannot overwrite the new credential's connection state;
  its scope snapshot also belongs to that credential, so a new guest's failed scope
  query cannot inherit the previous owner's controls or grants

#### Scenario: Scan in phone or tablet landscape

- **WHEN** the camera sheet is opened on a supported phone or iPad orientation
- **THEN** its scan square adapts to the available window and safe areas, retaining
  the title and Cancel action; compact landscape hides the secondary instructions

### Requirement: Mirror the status language

The system SHALL render agents with the status language identical to the menu-bar
app — authoritative status colors, the same shapes+glyphs (waiting red square+
pause, working cyan static ring, idle green check, running gray dot), and the
fixed section order waiting→working→idle→running.

#### Scenario: Radar matches the menu bar

- **WHEN** the Radar shows agents
- **THEN** their colors, shapes, glyphs, sectioning, and `primary`/`secondary`
  row text match the menu-bar app

### Requirement: Live radar via SSE

The system SHALL load agents from `/api/agents` and refetch on the `agents` SSE
event, refetch immediately when the app returns to the FOREGROUND (iOS suspends the
SSE stream while backgrounded, so the cached list would otherwise be stale until a
manual pull-to-refresh), show an in-app banner on a foreground `alert`, and reflect
connection state. `/api/agents` is the only data source.

#### Scenario: Live update

- **WHEN** an agent's status changes on the Mac
- **THEN** the Radar updates via the SSE-triggered refetch

#### Scenario: Refresh on foreground

- **WHEN** the app returns to the foreground after being backgrounded
- **THEN** it immediately refetches `/api/agents` so the list is current, independent
  of the (suspended) SSE stream

### Requirement: Radar distinguishes authoritative reads from connection and empty state

Phone and iPad SHALL show initial loading until the current client supplies a valid
agents array, without zero counts or empty-state guidance. A changed URL/credential
SHALL retire old results immediately. Same-client refresh/failure SHALL retain its
last successful list and timestamp. Malformed successful bodies SHALL fail, never
become an empty list. Demo SHALL explicitly declare its supplied snapshot.

The whole read SHALL have a 15-second deadline and reject late/cancelled answers.
Only one read SHALL run per scope; a burst during it SHALL retain one trailing
refresh. A pull indicator SHALL follow the owned request's settlement rather than
an arbitrary timer or later unrelated bursts. Existing polling/reconnect cadence,
access/refusal confirmation and activity/notification rules SHALL remain.

#### Scenario: A stream opens before its first list

- **WHEN** the stream connects while the first agents response is pending
- **THEN** Radar shows Loading sessions without zero counts or a cheerful empty state
- **AND** only a successful unfiltered worker-empty array can show the fixed short
  browser Dune excerpt/attribution and existing permission-gated session action
- **AND** filtered, failed, denied or expired access states SHALL stay distinct

#### Scenario: Changes arrive while a list is being read

- **WHEN** SSE triggers arrive during a pending list read
- **THEN** a trailing read obtains the newer snapshot without overlapping requests
- **AND** a timeout releases the read lane for explicit retry without allowing its
  late answer to replace a newer response

#### Scenario: The regular main area has no selection

- **WHEN** the current list has not succeeded or has a read/access failure
- **THEN** the unselected regular main area uses the shared read presentation even
  with its sidebar hidden, without claiming there are no agents
- **AND** a successful populated roster offers selection and preserves automatic selection

#### Scenario: A cached read fails before the stream reconnects

- **WHEN** SSE opens while a failed cached-list refresh has not succeeded
- **THEN** the cached rows, readable failure notice and last-update time remain
- **AND** a pending retry shows progress and prevents duplicate taps
- **AND** malformed content is not described as proof of a network outage
- **AND** only current-client read success clears the notice; owner/guest actions
  preserve existing authority

### Requirement: An unreachable Mac leaves its last state on screen, muted

When the Mac cannot be reached the app SHALL keep what it last knew rather than clearing
the screen, and SHALL mute it: the rows and their section bars drop to half strength while
the banner above them, which carries the reason and the Retry, stays at full. The header
stays at full too, since its buttons still work. The ages in those rows go on counting
while the Mac is away, so a list at full strength reads as current when none of it is.

#### Scenario: The Mac stops answering

- **WHEN** the phone cannot reach the Mac
- **THEN** the agent list stays on screen at half strength under a full-strength banner,
  and returns to full strength when the Mac answers again

### Requirement: The live connection rebuilds itself after the Mac goes away

The app SHALL recover the live stream on its own after the Mac stops answering
entirely — a serve restarted by `gtmux update`, a Mac that slept, a tunnel that
blinked — and SHALL NOT require a relaunch, a foreground cycle or a tap on Retry. It
SHALL rebuild the subscription on a stream error with a backoff no longer than 30
seconds, read `/api/agents` over HTTP on each attempt so the board is current even
while the stream is still refused, and refetch once when the stream comes back, since
changes made while it was gone were never sent. An outage SHALL be recorded once in
the phone's diagnostic record, not once per attempt.

#### Scenario: The Mac's serve restarts

- **WHEN** the Mac's serve stops for half a minute and comes back at the same address
- **THEN** the app returns to connected on its own, and a fleet change made after it
  came back reaches the radar without a pull-to-refresh

#### Scenario: A long outage

- **WHEN** the Mac is unreachable for several minutes, across several retries
- **THEN** the diagnostic record holds one "live connection dropped" entry for that
  outage, and one entry saying how long it was gone when it returns

### Requirement: A Mac that refuses this phone says so wherever the reader looks

When the Mac answers and refuses this phone's token (401 or 403: the phone was revoked
from the Mac's device list, or the token is wrong), the app SHALL report access rejected,
never a connection problem, since pairing again is the way back and no network will help.
The radar's banner offers to pair again; the server list it leads to SHALL label that Mac
"Access rejected", not "Offline"; an open pane's header SHALL name the Mac with "access
rejected", not "reconnecting". The live stream's refusal SHALL count as the same verdict as
the HTTP read's: both are tried on every attempt and their answers arrive in either order,
so neither may turn the other's refusal into "Can't reach". A stream nothing answered stays
offline.

#### Scenario: Revoked while the app was closed

- **WHEN** the app opens against a Mac that has revoked this phone
- **THEN** the radar shows the access-rejected banner, not "Can't reach", and keeps
  showing it across retries
- **AND** the server list the banner leads to labels that Mac "Access rejected"

#### Scenario: Revoked while a pane is open

- **WHEN** the Mac revokes this phone while one of its panes is open
- **THEN** the pane's header names the Mac with "access rejected", never "reconnecting"

#### Scenario: A send the Mac refuses for this phone

- **WHEN** a send is answered 401 (the Mac no longer accepts this phone's token)
- **THEN** the failure bar says the Mac refused this phone and offers pairing again, never
  a retry, and the text goes back into the composer, where it is kept as the pane's draft
- **WHEN** a send is answered 403 (the token is good but typing into this pane is not
  shared with it, or the share went stale)
- **THEN** the bar says typing into this pane is not shared with this connection, offers
  neither pairing again nor a retry, and the text goes back into the composer

#### Scenario: Revoked while the live stream sits quiet

- **WHEN** the live stream is open, the fleet sends nothing, and the Mac revokes this phone
- **THEN** within 75 seconds a read finds it (one read once a minute has passed with no
  successful read, only while the stream is live and the app is in front; none on a busy
  fleet), and the app reads as access rejected

### Requirement: Detail with terminal + chat views

The system SHALL show a selected agent's Detail in two switchable views kept fresh:
a "终端/terminal" view rendering the pane's live screen via the native pane renderer
(see `mobile-pane-renderer`), and a "对话/chat" view rendering the parsed transcript
(see `mobile-chat-view`, fed by `/api/transcript`). (A phone-side "focus on Mac"
action was removed in #85 — it has little value when you are remote; the `/api/focus`
endpoint stays for the browser mirror + as a stable contract.)

#### Scenario: Terminal view

- **WHEN** the user opens an agent's Detail terminal view
- **THEN** the pane's live screen is rendered (colors, cursor, long-press copy) and
  kept fresh

#### Scenario: Chat view

- **WHEN** the user switches Detail to the chat view
- **THEN** the parsed transcript is shown as a conversation and kept fresh

#### Scenario: The controls row holds at the accessibility text sizes

- **WHEN** the reader's text size is one of the accessibility sizes
- **THEN** the Chat/Terminal switch keeps each label on one line and the tool keys,
  full-screen included, stay on screen: the row's labels follow the text size up to the
  largest standard size and stop there, while the terminal and the conversation keep
  scaling; the radar's section count bubbles hold the same way, and an agent's letter mark
  stays inside its avatar

### Requirement: Push registration + tap deep-link

The system SHALL, when paired and push is enabled, request notification
permission, register the APNs device token to the Mac, and deep-link a tapped
notification to that agent's Detail (including cold start).

#### Scenario: Tap a push

- **WHEN** the user taps a delivered push carrying a `pane`
- **THEN** the app opens to that agent's Detail

#### Scenario: The launch notification is acted on once

- **WHEN** the app was launched by tapping a notification from one Mac, and the user later
  picks another Mac in the server list
- **THEN** the app connects to the Mac they picked; the notification that launched it is
  not acted on again (iOS keeps returning it for the life of the process, and acting on it
  switched the phone back to the Mac that sent it and opened that pane)

### Requirement: Terminal input, gated by the pairing token

The system SHALL let the user type into a pane — literal text (optionally + Enter),
named control keys, and the waiting-pane `1/2/3` approval choices — via
`POST /api/send`, gated ONLY by the pairing bearer token (no separate
authorization), so the token must be treated as a password. After a send, the app
SHALL refresh the pane promptly (not wait for the next poll) so the user sees the
effect of their input quickly; it MAY optimistically echo a sent prompt. The echo SHALL distinguish a request in flight from an accepted terminal delivery, without claiming agent execution. Once a newly recorded matching prompt appears anywhere in a refreshed transcript, the echo SHALL be retired and SHALL not reappear after later turns. Pre-existing identical prompts SHALL not confirm a repeated send, and a late send failure SHALL not clear a newer echo.
The control-key row SHALL acknowledge a local tap with brief in-place visual and
selection-haptic feedback, since a remote TUI may not redraw or visibly change.
This acknowledgement SHALL NOT claim server delivery; a failed send remains visible
through the send-failure bar. The shared row SHALL send key-only payloads in both
ordinary pane Detail and the HQ console, and SHALL not acknowledge disabled input.

#### Scenario: Send text

- **WHEN** the user types a message in the composer and sends it
- **THEN** the text is delivered via `/api/send` and the pane refreshes promptly to
  show the result

#### Scenario: Transcript polling skips past the just-sent prompt
- **WHEN** the next transcript contains the sent prompt followed by later turns
- **THEN** its temporary echo is removed permanently, while older identical prompts alone do not confirm a new send
- **AND** an accepted terminal delivery waiting for a transcript is labelled as sent, not left looking unsent

#### Scenario: Codex records an uploaded image as an attachment
- **WHEN** a newly recorded prompt represents the submitted local image path as a Codex image envelope or its normalized Markdown image
- **THEN** the temporary echo is retired using the same attachment identity as the browser, preserving accompanying human text and attachment paths
- **AND** older occurrences, another image, unrelated prose and assistant replies cannot confirm that send

#### Scenario: A camera that does not open says why

- **WHEN** the reader picks Camera from the attach card and the camera does not open
  (access refused, no camera on the device, or another failure)
- **THEN** the composer says which of these it was, in the reader's language, in place of
  closing the card on nothing; a refused permission names where to turn it back on

#### Scenario: Return makes a new line unless the reader chose otherwise

- **WHEN** the reader presses Return in the composer with Settings › "Return sends" off
  (the default)
- **THEN** the message gains a new line and nothing is sent; the send button sends it
- **WHEN** "Return sends" is on and the reader presses Return
- **THEN** the message is sent as the send button would send it, and the box is left
  empty, without the new line

#### Scenario: Answer an approval

- **WHEN** a pane is waiting on a numbered prompt and the user taps a choice
- **THEN** the bare digit is sent via `/api/send` **without a trailing Enter** (the
  agent's numbered menus commit on the digit alone; a trailing Enter would leak onto
  the next prompt and auto-confirm it on consecutive selections) and the pane
  refreshes promptly
- **AND** the choices are presented as a compact row of number chips (`1..N`), not
  re-sketched label rows — the labels are already visible in the terminal/chat

#### Scenario: Tap a terminal control key

- **WHEN** the user taps Tab, an arrow, Enter, Backspace, Ctrl-C, or Escape
- **THEN** that exact key is submitted to the selected pane and its pill briefly
  acknowledges the local tap without changing the row's layout
- **AND** the same keys work in HQ's console; a refused send remains retryable

### Requirement: Mobile shows native sessions in an "Elsewhere" section
The mobile app SHALL group `source: "native"` sessions into their own "Elsewhere / 不在 tmux" section, separate from the tmux status groups. These rows are sense-only: they carry a `native` tag, no jump chevron, and tapping one SHALL NOT open a terminal mirror (there is none). Moving a native session into tmux stays a menu-bar/CLI action; the mobile app is display-only for the native category.
When a native Codex row carries a known `client`, the secondary label SHALL distinguish ChatGPT desktop from terminal Codex in the current UI language.
Its long-press sheet SHALL also identify that client, while keeping tmux pane actions disabled. A native row SHALL NOT offer a pane diff, even if the project has a Git branch, because it has no pane target.
The sheet SHALL open for a native row even though it has no tmux pane id; its entrance
animation and lifecycle SHALL use the radar row's composite identity.

#### Scenario: Native section on mobile
- **WHEN** the phone polls the radar and native sessions are present
- **THEN** they SHALL appear in a dedicated "Elsewhere" section, marked non-tappable (no terminal), distinct from the tmux groups

#### Scenario: Tapping a native row does nothing
- **WHEN** the user taps a native row on mobile
- **THEN** the app SHALL NOT navigate to a terminal/detail view for it

#### Scenario: Long-press a native row

- **WHEN** the user long-presses a native session at the bottom of the radar
- **THEN** the sheet appears above the dimmed backdrop with its read-only details,
  rather than staying off-screen because the session has no tmux pane id

### Requirement: Mark errored idle rows in the mobile radar

The mobile radar SHALL visually distinguish an idle agent that ended on an error
(`error: true` in the `agents --json` contract) from a successfully-finished idle
agent, using an amber ⚠ "errored" modifier and the `error_text` summary in place of
the green ✓. The row SHALL remain in the idle section and MUST NOT use the red
`waiting`/needs-you color.

#### Scenario: Errored idle agent

- **WHEN** an agent row has `status: idle` and `error: true`
- **THEN** the mobile radar renders it in the idle section with an amber ⚠ marker
  (not the green ✓) and surfaces the `error_text` summary
- **AND** it is not colored red and does not sort into the needs-you section

#### Scenario: Successful idle agent unchanged

- **WHEN** an agent row has `status: idle` without `error`
- **THEN** the mobile radar renders it exactly as today (green ✓)

### Requirement: The supervisor renders as its own layer (HQ card)

The radar SHALL render a supervisor session (`role:"supervisor"`) as a compact
card below the server chip — NEVER as a row inside the status sections (the
section grouping SHALL exclude supervisor rows). Tapping the card opens the
supervisor's Detail in CHAT mode (conversing with the supervisor is the primary
mobile path). When no supervisor is live the card is simply absent (starting one
requires the Mac; the phone shows no dead control).

#### Scenario: Supervisor live on mobile

- **WHEN** `/api/agents` includes a `role:"supervisor"` row
- **THEN** the radar shows the HQ card below the server chip, the row is excluded
  from the sections, and tapping the card opens its Detail in chat mode

#### Scenario: Supervisor absent on mobile

- **WHEN** no row carries `role:"supervisor"`
- **THEN** no HQ card (and no dead "start" control) is shown

### Requirement: The supervisor opens a HQ command center, not the generic detail

When the user opens a `role:"supervisor"` session on mobile, the app SHALL present a
dedicated HQ command center — NOT the generic Chat/Terminal detail — and that command
center SHALL be built from what only the supervisor knows, NOT from a second rendering of
the radar. It SHALL NOT list the fleet session-by-session: the per-session list belongs to
the radar, and repeating it here adds no information.

The command-center behavior below applies to the existing console and to the legacy
HQ page on servers without the shared workspace read adapter. Current servers open
the matter overview described below; its Talk to HQ action enters this console.

**The standing header SHALL carry the supervisor's judgment and nothing else** — the
page's identity, its connection state, and the one-line verdict. Everything else the
header once carried standing (fleet counts, subscription window, resource line, the board
entry) SHALL move behind a disclosure on that verdict, because the interactive zone below
pays for every standing pixel and a keyboard leaves it only a few lines. The disclosure
SHALL open with the supervisor's OWN most recent brief where it has one, its words rather
than recomputed counts, since the supervisor already produces a periodic brief and a
tally of states is the weaker answer to "what is going on". A resource condition SHALL be
promoted OUT of the disclosure only at the critical tier, which the verdict already
models.

Only the legacy HQ page on servers without workspace matters SHALL contain two switchable zones, each given the full body height rather than a
share of it: a WAITING-SESSIONS zone (one decision card per waiting session, each showing that
session's ask as the card's body rather than as a footnote, and offering both opening that
session directly and asking the supervisor to draft a reply), and a CONSOLE zone (a
conversation with the supervisor, with its recorded acts beside its words as required
below). The command bar — free text plus quick-command chips — SHALL remain available on
every zone. The zone selector SHALL carry each zone's own signal so the zones
the user is NOT looking at still report themselves. The legacy app SHALL open on the waiting-sessions
zone when something is waiting and on the console otherwise. Commands are HQ-mediated: the
command bar addresses the supervisor, which drives the fleet; the HQ screen has NO
direct-send input of its own. Every zone SHALL state its empty condition in words; NO zone
may render as a bare header over blank space.

#### Scenario: Open the supervisor

- **WHEN** the user taps the gtmux HQ card (a `role:"supervisor"` row)
- **THEN** the HQ command center opens with the verdict, your-call and console zones,
  with recorded acts beside the console's words, not the generic Chat/Terminal segmented detail

#### Scenario: The supervisor's newest word reaches the header

- **WHEN** the supervisor's newest line in the signal register (`⟣ ⚠`, `⟣ ✅` or `⟣ ◈`)
  sits inside a console turn after other replies, or after a working line in the same reply
- **THEN** the header shows it, because a turn holds every reply the supervisor made after
  the prompt that opened it and its joined text rarely starts with the register; a routine
  register line (`⟣ ▪`, `⟣ 📓`) that is newer still hides it, as before

#### Scenario: The standing header does not crowd the conversation

- **WHEN** the user is typing to the supervisor
- **THEN** the standing header is the identity row and the verdict line only, with the
  fleet counts, resource line and board entry reachable through the verdict's disclosure

#### Scenario: The supervisor's own brief leads the disclosure

- **WHEN** the supervisor has produced a brief and the user opens the disclosure
- **THEN** the supervisor's own most recent brief is what it opens with, and the derived
  counts follow it

#### Scenario: A machine at its critical tier

- **WHEN** the machine reaches its critical resource tier
- **THEN** the condition is stated in the standing header rather than only inside the
  disclosure, using the same red as the HQ resource badge; amber remains reserved for
  a lower-tier warning in the usage/context view

#### Scenario: The fleet is not listed twice

- **WHEN** the user is in the HQ command center with several sessions running
- **THEN** no per-session fleet list is shown, and the sessions are represented only by
  the counts in the disclosure and by decision cards for those actually waiting

#### Scenario: A waiting session's ask is the decision

- **WHEN** a session is waiting on the user
- **THEN** a decision card names it and shows its ask as the card's body, and offers
  opening that session directly as well as asking the supervisor to draft the reply

#### Scenario: Nothing needs the user

- **WHEN** no session is waiting
- **THEN** the your-call zone says so plainly instead of rendering empty

#### Scenario: A zone reports itself while hidden

- **WHEN** two sessions are waiting and the user is on the console zone
- **THEN** the your-call zone's selector still shows that two decisions are pending

#### Scenario: Opening HQ while blocked

- **WHEN** the user opens HQ and at least one session is waiting
- **THEN** the your-call zone is the one shown first

#### Scenario: Selecting a decision card targets a command

- **WHEN** the user selects a decision card
- **THEN** per-target quick actions (e.g. continue / inspect / reply-for-me) become
  available in the command bar, addressed to that session through the supervisor

### Requirement: The supervisor's own assessment is readable from the app

The app SHALL make the supervisor's situation board readable on the phone, with the time
it was last updated, so the user can see the supervisor's synthesis without opening its
terminal. It SHALL be presented read-only — the board is the supervisor's own working
memory, and the app is not an editor for it. When the supervisor keeps no board, or its
data is unavailable, the app SHALL degrade to the deterministic assessment line rather
than showing an error or an empty panel.

#### Scenario: Read the board

- **WHEN** the user opens the situation board from the HQ command center
- **THEN** the board's content is shown read-only together with how long ago it was
  last updated

#### Scenario: No board yet

- **WHEN** the supervisor has written no situation board
- **THEN** the assessment zone shows the deterministic conclusion alone, with no error
  and no empty panel

### Requirement: Guest mode is scoped and hides owner-only surfaces

When paired as a guest (`GET /api/share` returns `all:false`), the app SHALL confine
itself to the guest scope and SHALL NOT expose owner-only surfaces. It SHALL show only
the sessions on the view allowlist (the guest-filtered `/api/agents`), offer an input
affordance only on panes in the input allowlist, and HIDE the owner-only surfaces:
usage, the digest/HQ command console, the device roster/management, the share controls,
and the Anywhere/tunnel/remote-access configuration. It SHALL fail safe — never call an
owner-only endpoint (which `403`s), degrading rather than erroring — and SHALL show a
persistent banner naming the host and the count of scoped sessions, so the restricted
scope is never ambiguous.

#### Scenario: Guest sees only allowed sessions

- **WHEN** a guest-paired app loads the Radar
- **THEN** it shows only the host's view-allowed sessions, with an input affordance only
  on input-allowed panes, and a non-viewable pane's screen is never shown (`/api/pane`
  `403`)

#### Scenario: Owner-only surfaces are hidden for a guest

- **WHEN** a guest-paired app renders its UI
- **THEN** usage, the digest/HQ console, device management, the share controls, and
  remote-access config are not shown, and their owner-only endpoints are never called

#### Scenario: A revoked guest link ends access

- **WHEN** the host runs `gtmux share revoke <id>` for that guest's link
- **THEN** the guest app's calls stop being authorized and the app returns to its
  pairing screen rather than showing stale data
- **AND** it does so only once the refusal is confirmed (two reads in a row answered
  401, nothing answered differently in between; a 403 is never a revoke): the guest connection and what it
  showed are removed from the phone, once, with a note saying the link was revoked
- **AND** a read nothing answered (offline, a timeout) never counts, and an owner
  pairing, or another Mac's data, is never removed this way

### Requirement: The reader sets the server list's order

The server list SHALL show each section (paired Macs, guest connections) in an order the
reader sets on this phone: holding a row and dragging it SHALL move it to where it is
dropped, with the rows between showing the landing place and the page scrolling by itself
near its edges; VoiceOver SHALL offer Move up and Move down on each row. The order SHALL be
kept with the saved list, identified by each Mac's url, and written before it is shown: a
move that cannot be saved SHALL be put back and said. A new Mac SHALL go at the end of its
section; re-pairing a Mac or its answering at a new address SHALL keep its place; removing
one SHALL keep the others' order. Reordering SHALL NOT connect, disconnect, rename or
remove anything, nor change which Mac is open.

#### Scenario: A drag moves a Mac and is kept

- **WHEN** the reader holds the second Mac in My Macs, drags it above the first and lets go
- **THEN** it is first in My Macs, the Mac that was open is still open, and after the app
  restarts it is still first

#### Scenario: A drag that is taken away moves nothing

- **WHEN** a drag is cancelled by the system, or a held row is let go without moving
- **THEN** the order is unchanged and nothing is saved

#### Scenario: Reordering without dragging

- **WHEN** a VoiceOver user picks Move down on a Mac
- **THEN** it moves one place down and VoiceOver says its new place

### Requirement: The app separates paired Macs from guest connections

The app's server list SHALL present the two-track model: paired Macs (owner
scope) under "我的 Mac/My Macs" and share-link connections (guest scope) under
"访客连接/Guest access", never intermixed. A guest connection SHALL display its
granted scope (how many sessions are viewable and how many typable, from
`GET /api/share`), and guest-mode copy SHALL say it is connected via a share
link (分享) rather than paired (配对).

#### Scenario: The list reads the two tracks

- **WHEN** the user has one paired Mac and one share-link connection saved
- **THEN** the server list shows the Mac under 我的 Mac and the guest connection
  under 访客连接, the latter labelled with its granted scope

#### Scenario: A guest connection shows its access

- **WHEN** the app is connected over a share link that grants 2 viewable / 1
  typable sessions
- **THEN** the guest banner/scope line reads that count, sourced from the
  caller-scope endpoint

### Requirement: A saved Mac can be renamed on the phone

The Servers page's More options SHALL offer Rename for every saved connection, owner
or guest, opening a text prompt prefilled with the current name. The new name SHALL
be stored on the phone only and shown wherever the app names that Mac (server list,
radar chip, connection pages, Live Activity). The Mac's own name SHALL be kept
beside it: pushes carry the Mac's own name, so notification routing and quick
replies SHALL keep matching on it, and the prompt SHALL say notifications still use
it. Saving an empty name, or the Mac's own name, SHALL restore the Mac's own name.
Re-pairing the same Mac SHALL keep the phone's name and refresh the Mac's own name.
More options SHALL show the Mac's own name above the address while a rename is in
effect.

#### Scenario: Rename a Mac

- **WHEN** the user renames "MBP-C35NXHDQDG-2300" to "Work laptop"
- **THEN** the server list and radar chip read "Work laptop"
- **AND** a push from that Mac still routes to it, since it names the Mac
  "MBP-C35NXHDQDG-2300"

#### Scenario: Restore the Mac's own name

- **WHEN** the user saves an empty name for a renamed Mac
- **THEN** the Mac is shown by its own name again

#### Scenario: Re-pair a renamed Mac

- **WHEN** a renamed Mac is paired again
- **THEN** it keeps the phone's name and its token is replaced

### Requirement: An owner-only screen manages this Mac's sharing

The app SHALL offer a "Manage this Mac" screen, reachable ONLY on an owner
connection (a paired device — `!isGuest`); a guest connection SHALL NOT surface
its entry. The screen SHALL let the owner manage SHARING for the connected Mac,
mirroring the menu bar: toggle the consent switch, see each share link with its
per-link scope, edit a link's See/Type per session, create a new link (name +
per-session scope in one step), and revoke a link. It SHALL also show the paired
DEVICE roster READ-ONLY, with a one-line note that revoking a device and changing
the remote-access door are done on the Mac (decision B). The screen SHALL NOT
present controls for the withheld actions, so no button 403s.

#### Scenario: An owner opens the management screen

- **WHEN** the app is connected with a device (owner) token
- **THEN** the "Manage this Mac" entry is available, and it shows the share
  controls (consent, per-link See/Type, create, revoke a link) plus a read-only
  device roster

#### Scenario: A guest never sees management

- **WHEN** the app is connected via a share link (guest)
- **THEN** the "Manage this Mac" entry is absent, and the app never calls the
  management endpoints

#### Scenario: The owner edits a link's scope from the phone

- **WHEN** the owner toggles a session's Type on a link and confirms
- **THEN** the app calls `POST /api/share/set` for that link only, and the change
  is reflected (per-link, not global)

#### Scenario: A change that did not take says so

- **WHEN** a write on the management screen (the typing switch, a link's scope, a new
  link, a revoke) fails
- **THEN** a line under the title says it did not take and why, and VoiceOver announces it:
  nothing answered (with Retry, which runs the same change again), the Mac refused this
  phone (401/403: pair again, no Retry), or the Mac turned the change down
- **AND** the screen is re-read from the Mac, so every switch shows what the Mac holds,
  never the change that failed; a change that takes clears the line

### Requirement: Mobile HQ card shows an intelligence headline, not fleet pips

The mobile HQ (chief-of-staff) card SHALL NOT render a row of per-worker "fleet pips"
(they duplicate the section list below it). Its subtitle SHALL be the same deterministic
intelligence headline as the menu-bar card: it names the worker that needs the user plus
a count of the rest when something is waiting, or reads as "all normal" when quiet,
coloured for attention when a worker or HQ itself needs the user.

#### Scenario: A worker is waiting

- **WHEN** the fleet has one or more waiting workers
- **THEN** the mobile HQ card subtitle names the first waiter and how many others are normal, with attention colour, and renders no pip row

#### Scenario: All quiet

- **WHEN** no worker is waiting
- **THEN** the mobile HQ card subtitle reads as "all normal", dim, with no pip row

### Requirement: Only an actual menu is offered as an approval card

The system SHALL present numbered choices only when the agent is actually offering a menu,
and SHALL distinguish a menu from a numbered LIST in ordinary output. Being blocked on the
user is not sufficient evidence, because an agent can be waiting on a free-form question
while its recent output happens to contain a numbered list — presenting that list as
choices offers options the agent never made, on a control that invites a single keypress
to answer with.

TWO independent conditions SHALL hold, because each has failed on its own:

- **The agent SHALL have asked.** The evidence is the waiting KIND recorded from the
  agent's own hook event (a permission request, a plan, or a question) — NOT the mere
  presence of a waiting state. gtmux also marks a pane waiting on its OWN screen
  inference (a dispatch it believes is stuck before running), and such a pane's agent has
  asked nothing; that state SHALL NOT qualify. A waiting state of unknown provenance SHALL
  read as no ask.
- **The screen SHALL show a live menu.** A menu marks its highlighted row with a selector
  cursor and the cursor LEADS that row; prose never does. A selector glyph appearing
  ELSEWHERE on a numbered line SHALL NOT qualify — several of those glyphs (`→`, `>`) are
  ordinary characters in prose and code.

An agent that emits no hook events at all offers no card, and the user replies in the
terminal — a degradation, never a hard failure.
The system SHALL further present a card ONLY for a CLEAN, SINGLE-select, tap-to-reply menu
a bare number-send can drive. It SHALL NOT present a card for a RICH picker the one-tap
card cannot express: a side-by-side preview picker (Claude Code's `AskUserQuestion`
renders each option beside a preview panel on the same line, so the parsed label swallows
the preview via an interior box rule, and it navigates by arrows/enter rather than a bare
number), OR a MULTI-select picker (each option marked with a `[ ]` / `[x]` checkbox — the
card can only single-tap-and-submit, so it cannot express "check 1 and 3, then submit").
Where no replyable menu can be identified the system SHALL present no card, leaving the
user to reply in their own words / in the terminal.

#### Scenario: A numbered list in prose

- **WHEN** a waiting session's output contains a numbered list that is not a menu
- **THEN** no approval card is shown

#### Scenario: A prose bullet containing an arrow is not a menu row

- **WHEN** a numbered line in ordinary output contains a selector glyph somewhere inside
  it (e.g. a findings bullet reading `(config.toml enabled = false)→ gtmux 收不到`) rather
  than as a cursor leading the row
- **THEN** the run is still read as a LIST and no approval card is shown

#### Scenario: A pane gtmux itself inferred was stuck offers no card

- **WHEN** a pane is marked waiting by gtmux's own screen inference (a dispatch believed
  stuck before running) and its agent has asked nothing
- **THEN** its choices are not parsed at all and no approval card is shown, however
  menu-like the screen text looks

#### Scenario: A real menu after prose

- **WHEN** the output contains both a numbered list and a genuine menu
- **THEN** the card offers the menu's choices

#### Scenario: A rich preview picker is not offered as a card

- **WHEN** a waiting session shows a rich picker (options rendered beside preview panels
  on the same line, driven by arrows/enter — e.g. `AskUserQuestion`)
- **THEN** no approval card is shown (its parsed labels are contaminated and a bare
  number-send cannot drive it), and the user replies in the terminal instead

#### Scenario: A multi-select picker is not offered as a one-tap card

- **WHEN** a waiting session shows a multi-select picker (options marked with `[ ]` / `[x]`
  checkboxes, toggled then submitted)
- **THEN** no approval card is shown (a one-tap-and-submit card cannot express a
  multi-selection), and the user replies in the terminal instead

### Requirement: A full-screen reader is escapable and clear of system UI

A full-screen reader the app presents SHALL be laid out clear of the device's own status
bar, and SHALL offer an unmistakable way out. Presenting it as a plain modal is not
sufficient: a modal is rendered in its own hierarchy where safe-area insets resolve to
zero, so its header and its close control are drawn underneath the clock and battery —
illegible, and overlapping system UI that intercepts the touch. The way out SHALL be
labelled rather than a bare glyph, and SHALL NOT be the only one, so leaving never depends
on hitting a single small target. Content authored as markup SHALL be rendered, not shown
as its source.

#### Scenario: Opening the reader

- **WHEN** a full-screen reader is presented
- **THEN** its header and close control sit below the system status bar

#### Scenario: Leaving

- **WHEN** the user wants to leave the reader
- **THEN** a labelled control and a gesture both dismiss it

#### Scenario: Markup content

- **WHEN** the content is markdown
- **THEN** it is rendered as formatted text, not as raw markup

### Requirement: Demo mode never shows or writes real user data

In demo mode the app SHALL present only sample data and SHALL NOT read from, or write to,
any store that holds the user's real content. The composer's input history is such a
store: it holds the actual messages the user typed against their own machine, and showing
those inside the demo both exposes them and breaks the demo's guarantee of being a
self-contained sample. In demo, the input history SHALL be a canned sample list, and
messages typed in demo SHALL NOT be persisted to the real history — so the demo neither
reveals real history nor grows it.

#### Scenario: Opening history in demo

- **WHEN** the user opens the composer's input history in demo mode
- **THEN** it shows a canned sample list, not messages typed against a real machine

#### Scenario: Typing in demo

- **WHEN** the user sends a message in demo mode
- **THEN** it is not added to the real input history

### Requirement: Input history is readable inside its sheet

The input-history sheet SHALL use the app's sheet surface and inset its scrollable rows
on the raised surface, in both themes. The rows SHALL remain selectable, and swiping a
row left SHALL still reveal its Delete action.

#### Scenario: Opening a populated history in dark mode

- **WHEN** the user opens input history with saved entries in dark mode
- **THEN** the list is an inset, rounded group with readable row padding rather than a page-coloured block
- **AND** tapping an entry restores it to the composer

### Requirement: The collapsing top chrome never resizes the scroll view under it

The detail screen and the HQ page fold their top chrome away while the reader is in
history and bring it back at the live tail. The chrome SHALL float over the scroll
view and fold by sliding, so the scroll view's frame does not change; the content
carries a constant top padding of the chrome's height. Folding by animating the
chrome's height changes the very distance the fold decision reads, and the header
argues with itself (measured on both screens: 2026-09-05 detail, 2026-09-12 HQ).

A zone whose content reads downward from under the chrome (the HQ page's "your call"
and "HQ's work") SHALL NOT fold at a threshold: a fold there leaves a blank band above
the first row. Its chrome scrolls away with the content, in step, clamped at the
chrome's own height, and returns the same way.

The tail-anchored views (the conversation, the terminal) have the same band at the top
of their content, and the chrome SHALL come back over it: the distance the fold rule
reads is the smaller of the distance from the tail and the distance past the band's end,
so a reader at the top of the content sees the chrome, not a blank strip its height. A
conversation short enough that both edges are within the fold line never folds.

#### Scenario: A small scroll into history on the HQ console

- **WHEN** the reader scrolls the HQ console into history by a little more than the
  fold line but less than the chrome's height
- **THEN** the chrome folds once and stays folded; it does not flicker, and the reader
  is not pulled back to the tail

#### Scenario: The top of a short conversation

- **WHEN** the reader scrolls the HQ console up to "Load the earlier session" after a
  `/clear` left the session a few turns long
- **THEN** the chrome is shown over its padding band and the session-start line sits
  directly under it; the band is never seen blank (2026-09-16: half a screen of nothing
  above the session-start line, with the chrome folded and nothing to unfold it)

#### Scenario: A small scroll in a top-anchored zone

- **WHEN** the reader scrolls "HQ's work" by less than the chrome's height
- **THEN** the chrome has moved up by exactly that much and no blank band shows above
  the first row; scrolling back to the top brings it fully back

### Requirement: Demo mode shows the same product the radar does

Demo mode is the only view of the app App Review gets, and a new user's first
impression of it. It SHALL therefore offer the same surfaces the real radar offers,
over sample data — not a reduced version of them. A surface reachable from the real
radar and absent from the demo is a feature a reviewer cannot see and a user is not
shown.

Demo-only affordances (a sample-data banner, a "pair your Mac" call to action, a
close control) are expected and SHALL remain. What must not differ is the product:
the fleet tally, the filters, the sections, the floating supervisor control, the
detail view, and the all-panes browser.

Where a piece of chrome is drawn on both, it SHOULD be one shared component rather
than a copy in each — the demo fell behind the real radar twice by being a copy.

#### Scenario: A surface exists on the radar but not in demo

- **WHEN** the real radar offers a surface (for example the all-panes browser)
- **THEN** the demo offers it too, over sample data, reachable the same way

#### Scenario: A pane opened from the demo browser

- **WHEN** a pane is opened from the demo's all-panes browser, including a plain
  (non-agent) pane
- **THEN** it shows a believable sample screen rather than an empty one

### Requirement: Native terminal text selection on iOS

The iOS terminal viewer SHALL provide system-native text selection over the
colored terminal rendering: long-press selects the word under the finger with
the standard selection band and BIDIRECTIONAL drag handles, and Copy places
exactly the selected range on the clipboard. Selection geometry SHALL be
supplied by the app (uniform row grid + measured character advances), never
inferred by a second text-layout pass, so the band always lands on the glyphs
the user sees regardless of CJK content or line wrapping.

#### Scenario: Select a range anywhere in the buffer

- **WHEN** the user long-presses a line — at the live tail or deep in
  scrollback — and drags either handle in either direction
- **THEN** the selection band tracks the touched glyphs exactly, the terminal
  does not jump or auto-scroll, and Copy yields precisely the banded text.

#### Scenario: Any Dynamic Type size

- **WHEN** the device's text size (Dynamic Type) is set to any value — below,
  at, or above the default — and the user long-presses anywhere in the buffer,
  including the bottom-most rows at the live tail
- **THEN** selection works identically across the whole buffer: the rendered
  terminal honors the OS text size, and every geometry consumer (row wrap,
  row height, the selection overlay's font) derives from the same effective
  font size, so no region of the buffer is dead to selection.

#### Scenario: Zero standing cost

- **WHEN** no selection is active
- **THEN** the selection layer performs no text layout and typing/scrolling
  performance is unaffected by its presence.

### Requirement: What's new is shown once after an update, in the reader's language

After the app updates, it SHALL show the release notes for EVERY version the reader crossed
— not only the newest — ONCE, and SHALL make them reachable again from Settings, because a
changelog that can be seen only once cannot be gone back to. This is the phone's
counterpart to `gtmux whatsnew`, and it SHALL follow the same TWO-LAYER shape: the popup is
a CAPPED summary (someone who just updated is on their way somewhere else), with the full
list one tap away.

Because a user may skip several releases, the notes SHALL be a PER-VERSION ARCHIVE carried
in the binary. The App Store metadata cannot serve: it holds only the current submission's
text. The archive SHALL be generated, not authored a second time, and a conformance check
SHALL fail when the generated form and the archive disagree — the generation is a release
step someone will eventually forget.

Versions SHALL be ordered by numeric segment (so 0.10 follows 0.9), newest first, and
entries newer than the RUNNING build SHALL be excluded — a checkout's archive can be ahead
of the binary, and promising a user something their build does not have is worse than
saying less.

When the summary is capped:

- a version SHALL be shown WHOLE or folded — never with a partial list of its bullets,
  since "3 of 6 changes in 0.46.0" is a claim no reader can act on;
- the fold SHALL be a SUFFIX, never a gap: once a version does not fit, everything older
  folds with it, because skipping a version to fit a smaller one behind it would tell the
  reader that the skipped release changed nothing;
- the NEWEST version SHALL always be shown, even when it alone exceeds the cap;
- the remainder SHALL be named with its count and expandable in place.

A version's notes SHALL be laid out as written: a line beginning `- ` is an item under
the heading line before it, and a heading carries no bullet of its own. A release written
without `- ` lines stays a flat list of bullets.

The card SHALL carry the product's own identity rather than generic chrome — the pane-grid
brand mark that is also the app icon, and versions set in the same monospace the terminal
uses — and nothing beyond it: no section taxonomy, no accent fills, no animation. A version
SHALL be named ONCE, so the header's version and the per-version headings never both print
it.

Nothing SHALL wrap the scrolling region in a pressable: a press responder taken on touch
START prevents the scroll view from ever claiming the gesture, which makes the card scroll
in fits or not at all. A dismiss-on-backdrop affordance SHALL therefore be a SIBLING behind
the card, never an ancestor of it.

The bullets SHALL be rendered in the reader's resolved language (the system/EN/中文
setting), falling back to the other language when its own is absent — the same fallback the
CLI makes between a tag's `user:` and `user-zh:` blocks — and the cap SHALL count the
language actually being read.

The popup SHALL NOT appear on a FRESH INSTALL: there is no "new" for someone who has never
seen the old. That install SHALL be recorded silently, so the first UPDATE is what greets
them. A version with nothing archived SHALL likewise show nothing and record.

#### Scenario: A multi-version jump reports every version crossed

- **WHEN** the reader last acknowledged 0.45.0 and now runs 0.47.0, with notes archived for
  0.46.0 and 0.47.0
- **THEN** both versions' notes are shown, newest first, grouped under their versions

#### Scenario: An ordinary update is not truncated

- **WHEN** a single version's notes fit within the summary cap
- **THEN** they are all shown and no fold appears

#### Scenario: A long history folds into a counted remainder

- **WHEN** the crossed versions carry more bullets than the cap
- **THEN** the newest versions are shown whole, the rest are folded as a counted remainder,
  and expanding it reveals them in place

#### Scenario: A fresh install is not greeted

- **WHEN** the app launches for the first time
- **THEN** nothing is shown and the running version is recorded silently

#### Scenario: The notes follow the language setting

- **WHEN** the reader's resolved language is Chinese
- **THEN** the Chinese bullets are shown, falling back to the English ones only if the
  Chinese notes are absent

#### Scenario: The card scrolls

- **WHEN** the notes are longer than the card
- **THEN** they scroll normally — no pressable is an ancestor of the scrolling region, so
  the gesture is never stolen on touch start

#### Scenario: A version is named once

- **WHEN** several versions are reported and each carries a heading
- **THEN** the header does not repeat the newest version's number

#### Scenario: The notes stay readable after dismissal

- **WHEN** the user opens Settings → About
- **THEN** the full archive can be opened again on demand

### Requirement: The layout adapts to the canvas, in either orientation

The two-column (sidebar + detail) layout SHALL be chosen by the window's WIDTH **and**
HEIGHT, not width alone. A modern phone in landscape is wider than the width breakpoint and
barely 400pt tall; giving it the tablet layout is the inverse of the rule that a tablet is
not a big phone. The height threshold SHALL clear every tablet orientation and no phone.

In FULL-SCREEN reading mode, the floating exit control SHALL NOT cover content: the content
SHALL begin below it. This costs a little of the reading space full-screen exists to
maximize, and that is the correct trade — space the reader can see beats space that hides a
line, which is most acute in landscape where the whole reading area is a few hundred points
tall.

Safe-area insets SHALL be applied HORIZONTALLY as well as at the top, because in landscape
the notch/Dynamic Island sits on a side; with only the top edge applied, the terminal and
the transcript both render underneath it. (Horizontal insets are zero in portrait, so this
affects landscape alone.)

#### Scenario: A phone in landscape keeps the single-column layout

- **WHEN** the window is wider than the split breakpoint but only a few hundred points tall
  (a phone rotated to landscape)
- **THEN** the stacked phone layout is used, not the tablet's sidebar-plus-detail

#### Scenario: A tablet gets the split layout in both orientations

- **WHEN** the window is a tablet canvas in portrait or landscape
- **THEN** the two-column layout is used

#### Scenario: The full-screen exit control never hides a line

- **WHEN** the reader enters full-screen in either mode
- **THEN** the content starts below the floating exit control rather than beneath it

#### Scenario: Landscape content clears the notch

- **WHEN** the device is in landscape with the notch on one side
- **THEN** the content is inset horizontally so nothing renders under it

#### Scenario: A sheet opened sideways stays sideways

- **WHEN** a sheet or full-screen modal (New session, snippets, history, settings rows, and every other `<Modal>`) opens while the phone or tablet is in landscape
- **THEN** it opens in landscape and the screen does not turn upright; every `<Modal>` declares the app's orientations, because React Native's iOS default is portrait only

### Requirement: The HQ page headline renders the core's verdict

The HQ page's assessment headline SHALL render the verdict served with the digest rather
than deriving one from the rows it happens to display. Deriving it locally is what let the
phone report a quiet fleet while the same moment's menu bar reported a machine under
pressure — the phone's local rule considered neither the supervisor's own waiting state
nor the machine's resource tier.

The sentence SHALL be composed on the device, in the reader's own language, from the
served state and facts. When no verdict is served the page SHALL fall back to its local
derivation rather than showing nothing.

#### Scenario: The phone speaks on a state it used to miss

- **WHEN** the served verdict is the supervisor's own call, or the machine's resource
  tier, while every worker is idle
- **THEN** the HQ page headline reports it, in the reader's language, instead of "all
  normal — nothing needs you"

### Requirement: Long-pressing a session says what the row cannot

A radar row is clamped for density, so the long-press exists to reveal what the clamp
hides. It SHALL show the full task, the full error text where the session ended on one,
and the background-work note where work is still in flight — and it SHALL identify the
pane it belongs to, leading with the pane id, because a truncated name cannot tell two
panes running one project apart.

It SHALL NOT merely restate the row. Repeating the agent name and the task — both already
visible on the row that was pressed — spends a deliberate gesture on nothing.

It SHALL offer the step that is otherwise two screens away: jumping the Mac's terminal to
that pane, and copying the command that does the same thing from a shell. It SHALL NOT
offer a destructive action; a long-press is a browsing gesture.

#### Scenario: A task or error too long for the row

- **WHEN** a row's task or error text is clamped
- **THEN** the long-press shows it in full

#### Scenario: Identifying which pane this is

- **WHEN** the sheet opens for a pane in tmux
- **THEN** it leads with the pane id, with the session/window location beside it

### Requirement: Each kind of row tells its own truth

The radar carries agent sessions, sessions sensed outside tmux, and plain panes a user
promoted onto the list. They are different things, and the sheet SHALL NOT present them
identically.

A session sensed outside tmux SHALL be shown as such, and the actions that require a pane
SHALL be offered as unavailable WITH THE REASON rather than silently absent or,
worse, offered and broken. A watched plain pane SHALL NOT be given an agent status it
does not have.

#### Scenario: A session that is not in tmux

- **WHEN** the sheet opens for a row sensed outside tmux
- **THEN** it says so, and the jump is unavailable with the reason given

#### Scenario: A watched plain pane

- **WHEN** the sheet opens for a promoted plain pane
- **THEN** it shows the pane and its command, and no agent status

### Requirement: The HQ page shows what the supervisor DID, not only what the fleet did

A supervisor that acts on the user's behalf and never shows its work is indistinguishable
from a dashboard. Measured over one week on a real machine, the supervisor dispatched
work 27 times, reclaimed 4 finished dispatches, recorded 168 knowledge entries, audited
its own products 8 times and rotated its own aged session — and none of it was readable
from the app, whose activity zone showed the FLEET's lifecycle instead.

The HQ page SHALL present the supervisor's own acts — dispatch, reclaim, record, audit,
rotate, and alarms about the supervision itself — as a first-class zone, each act naming what it
acted on, what it was, and how it ended, with a tally over a recent window. The fleet's
lifecycle ledger SHALL remain available beside it as a filter rather than as the default,
because a session starting or stopping is not news and a chief of staff dispatching work
is.

These acts SHALL be read from the journal the core already serves, narrowed by the core
BEFORE its record cap: the acts are sparse in a feed the wake plumbing dominates, and a
client filtering after the cap sees hours where the reader needs a week. Wake DELIVERY is
not an act — it is the core knocking on the supervisor's door, not the supervision
working. An act kind the client does not recognise SHALL still render as a
readable row rather than a raw token, so a newly journalled kind degrades instead of
leaking an identifier at the user.

#### Scenario: The supervisor dispatched work while the user was away

- **WHEN** the supervisor dispatched a task to a worker and the user opens the HQ page
- **THEN** that dispatch appears as an act naming the worker, what was sent and whether
  it landed

#### Scenario: The fleet ledger is still reachable

- **WHEN** the user wants the session lifecycle rather than the supervisor's acts
- **THEN** a filter beside the acts shows the fleet ledger, without either view dropping
  records the other holds

#### Scenario: An unrecognised act kind

- **WHEN** the journal carries an act kind this client predates
- **THEN** the row still renders in words rather than as a raw event token

### Requirement: The HQ console reaches the session before a clear

HQ starts over often (`/clear`, `/new`, `gtmux hq --rotate`), and each start is a new
session log, so the console showed only what came after the last one (2026-09-15:
「每次只能展示上一次 clear 后的一点内容」). The serve SHALL stitch earlier HQ sessions in
front of the current one on request (`?earlier=N`), following the `hq-session` audit
chain, marking the first turn of each later session with a break; the console SHALL
draw that seam (the clock and the command that began the new session) and SHALL offer
「载入上一段对话」 above the oldest turn while the serve reports one more session, asking
for one more hop per tap. A worker's Detail, which has no chain, offers nothing.

#### Scenario: Reading back past a clear

- **WHEN** HQ cleared at 23:03 and the reader taps 「载入上一段对话」
- **THEN** the turns of the session before the clear appear above, and between them and
  the current session a seam reads 「— 新一段对话 · 23:03 /clear —」; the offer stays while
  an even earlier session is known

### Requirement: The HQ conversation shows the work while it happens

A supervisor can take minutes over one turn. Showing only an elapsed timer while it works
and then folding its steps behind a dim toggle once it stops presents the process exactly
when it cannot be watched and hides it while it can.

The HQ console SHALL surface the in-flight turn's steps as they arrive, falling back to
the elapsed-time line only while there is genuinely nothing yet — never inventing an
elapsed time it does not have. The CURRENT turn's steps SHALL be shown expanded and
history SHALL stay collapsed: watching and archaeology are different needs.

#### Scenario: The supervisor is working and has taken steps

- **WHEN** the supervisor is mid-turn and has produced steps
- **THEN** the console shows those steps as they arrive, rather than only an elapsed timer

#### Scenario: The supervisor is working and has produced nothing yet

- **WHEN** the supervisor is mid-turn with no step recorded
- **THEN** the console shows the elapsed-time line, and shows no duration at all when the
  start time is unknown

#### Scenario: The turn finishes

- **WHEN** the turn completes
- **THEN** its steps collapse to the history presentation

### Requirement: A send that did not land says why, in the core's own words

When `POST /api/send` refuses, the app SHALL show the reason the core gave rather than a
generic failure. The three refusals differ in what the reader should do — someone is
typing in that pane, the pane is gone, the key is not allow-listed — and one bar that
cannot tell them apart sends the reader to the Mac for all three.

No override is offered. `POST /api/send` carries no field for one — the core's
draft-clobber switch is reachable only from the CLI — so an "send anyway" button would
either lie or require a contract change, and a contract change is not a display decision.
The copy says what is true and what the reader can do instead.

#### Scenario: A pane with someone typing in it

- **WHEN** a send is refused because the pane holds unsent text
- **THEN** the app says so in the core's words, keeps the typed message, and does not
  offer an override the API cannot carry

#### Scenario: A pane that is asking

- **WHEN** a send is refused because the pane shows the agent's choice menu (the server
  says the agent is asking something)
- **THEN** the app says to answer it first, keeps the typed message, and offers no retry

#### Scenario: A pane that is gone

- **WHEN** a send is refused because the pane no longer exists
- **THEN** the app says so, and offers no override

### Requirement: A send into a working session says the session is busy

An accepted text send into a working session SHALL briefly confirm delivery to the terminal and the radar's working status, without claiming a queue position, consumption or eventual task completion. The receipt SHALL disappear within six seconds, when the matching submitted prompt appears in the transcript, when the session stops working, or when the reader changes pane/server. A late response SHALL NOT recreate a notice already retired by transcript confirmation or replace a newer submission's receipt. Control keys SHALL NOT create message-waiting notices. Failed or uncertain sends SHALL retain their existing persistent recovery feedback and text.

#### Scenario: The agent replies without becoming idle
- **WHEN** an accepted message appears in the transcript while the agent remains working
- **THEN** the old working-send receipt disappears immediately without waiting for idle

#### Scenario: Terminal mode has no timely transcript confirmation
- **WHEN** a message is accepted by a working terminal and no matching transcript arrives
- **THEN** the informational receipt expires within six seconds without claiming the agent consumed it
- **AND** a later failure remains actionable and is not cleared by an old success timer

#### Scenario: Sending into an idle session
- **WHEN** a send lands in a pane that is not mid-turn
- **THEN** the app says nothing extra

### Requirement: A server row's More options is a menu at its ••• control

The Servers page's More options SHALL open a menu anchored to the row's ••• control, below it,
or above it when it does not fit below. The menu SHALL name the Mac (and the Mac's own name
while a rename is in effect, then the address) and offer, in order, Details and Rename;
Disconnect, only for the Mac that is open; and removal, last, set apart and in the destructive
colour, which SHALL still ask for confirmation. Each item SHALL be a button to accessibility.
A tap outside the menu SHALL close it without acting. A chosen item SHALL run once the menu has
been dismissed.

#### Scenario: The open Mac's menu

- **WHEN** the reader opens More options on the Mac that is open
- **THEN** it offers Details, Rename, Disconnect and, last, Remove this server…

#### Scenario: Another Mac's menu

- **WHEN** the reader opens More options on a Mac that is not open
- **THEN** it offers no Disconnect

#### Scenario: Removing from the menu

- **WHEN** the reader chooses Remove this server…
- **THEN** the Mac is removed only after the confirmation that follows

### Requirement: Markdown code spans pair backtick runs of equal length

Wherever the phone renders markdown, a code span SHALL open on a run of backticks and close on
the next run of the same length, so a span can hold a backtick; a run with no partner SHALL stay
plain text. Where the text is prose (the board and knowledge entries), inline code SHALL carry
no background and SHALL be set at 85% of the surrounding text, so the monospace face does not
read as a larger font.

#### Scenario: A span that holds a backtick

- **WHEN** an entry writes ``` ``step 1) run `echo X` `` ``` mid-sentence
- **THEN** that is one monospace token, and the rest of the sentence stays in the prose face

### Requirement: The phone's knowledge sheet shows the axes and carries an entry

The knowledge sheet SHALL show kind, provenance and audience, group the pool by
neighbourhood, and offer the entry's audience-aware actions. `carry` (local audiences),
`land` (a recorded ref), `retire` (a reason), and `withdraw` (a reason) SHALL use
`POST /api/hq/knowledge/act`, owner-only. For `everyone`, feedback SHALL instead open the
entry's prefilled issue URL; it is not an HTTP knowledge mutation, and gtmux SHALL NOT
publish the issue itself. The person may then record its actual URL through `land`.

#### Scenario: A guest opens the sheet

- **WHEN** a guest token reads `/api/hq/knowledge`
- **THEN** it is refused, as every `/api/hq/*` surface is

### Requirement: Knowledge details prioritize reading over record management

Phone and iPad SHALL share a bounded-width reader using the app's current palette.
The title and actual use state SHALL lead. A literal first prose paragraph MAY be
shown as Key guidance; current Details SHALL start open, explicit History and Record
details SHALL start folded. Ordered source slices SHALL preserve the complete text,
and reference-style Markdown and HTML comments SHALL retain their shared parsing
scope. Only complete supported historical titles MAY fold; a following peer or
higher heading SHALL keep the entire body open. Current sections SHALL NOT be
classified as history by a title prefix. No summary SHALL be invented. Provenance, audience and language fallback SHALL remain accessible.

At most one eligible primary action SHALL stay outside the reading scroll; other
existing actions SHALL use the shared More menu. Viewed-revision confirmation and
mutation authority SHALL remain unchanged. Opening a prefilled feedback URL SHALL
NOT be described as a created issue.

#### Scenario: Read or refresh an entry

- **WHEN** a scoped entry read is pending
- **THEN** the reader shows loading and bounds the whole response to 15 seconds
- **AND** a failed read offers retry rather than an empty entry
- **AND** a refresh retains the last readable content, while cancelled, late,
  wrong-ID or changed-source responses cannot replace the current entry

#### Scenario: Inspect history and act

- **WHEN** the reader expands History or Record details
- **THEN** the original content and record facts remain available
- **AND** a delayed menu or action callback cannot change another entry/source
- **AND** a failed refresh never repeats an already completed mutation

### Requirement: Phone knowledge actions and diagnostics use actionable language

The phone SHALL label `retire` as "No longer applicable" (「不再适用」), require
a reason, and describe recorded destinations plainly. Pairing and
diagnostic messages SHALL tell the user what happened and the next useful step
without exposing internal token exchange details where they are not needed.

#### Scenario: A pairing code yields no credential

- **WHEN** enrollment cannot complete after a code is scanned
- **THEN** the phone asks the user to refresh the pairing code on the Mac and
  scan again

### Requirement: The knowledge sheet follows the app's language for content too

The knowledge sheet SHALL show each entry's half matching the app's language, fall back to
the other half with a small language tag, and match find against both halves.

#### Scenario: A Chinese base read on an English phone

- **WHEN** the phone's language is English and an entry has no English half
- **THEN** the entry shows its Chinese with a `zh` tag, and nothing on the sheet is hidden

### Requirement: The knowledge sheet marks a sensitive entry

A knowledge entry the API marks `sensitive` SHALL show "sensitive" on its row and in its
axes line, in the reader's language.

#### Scenario: A sensitive entry on the phone

- **WHEN** the knowledge sheet lists an entry with `sensitive: true`
- **THEN** the row's meta line starts with "sensitive ·" (「敏感 ·」) and the detail's axes
  line says it stays on the Mac

### Requirement: A plan window's bar is coloured by the core's tier

The usage sheet SHALL draw each plan window as a 6pt bar with round ends on a track that is
a pale wash of the fill's colour, keep at least a round dot for any non-zero value, and
write the figure as "N% used". The colour SHALL follow the window's `tier` from the core
and nothing else: blue for an ordinary window, amber for `warn`, the status red for `full`,
with the figure taking the amber or red. The phone SHALL NOT judge a percentage on its own;
a window from a serve too old to send `tier` SHALL be red at 100% and never amber.

#### Scenario: A week at its cap and a busy session

- **WHEN** the plan reads claude session 95% with no tier and claude week (fable) 100%
  with tier `full`
- **THEN** the session bar is blue and its figure reads in the page's ink, and the fable
  bar is red end to end with "100% used" in red

### Requirement: The usage sheet shows tokens by day

The usage sheet SHALL replace the per-session lifetime "output so far" block with a
tokens block: today's and this week's totals across every agent as two figures, a
seven-day bar chart (one neutral series, today in the stronger ink, direct labels on
today and the tallest day, weekday initials beneath), and the week's split per agent.
The block SHALL be absent when the serve carries no `history`.

#### Scenario: A week of work

- **WHEN** `history` reports seven days with today at 12.4M and the week at 69.0M
- **THEN** the sheet shows "12.4M today · 69.0M this week", seven bars with today's
  labelled, and one row per agent with its week total

### Requirement: The usage sheet distinguishes slow reads and failed reads from no usage

The phone and iPad SHALL give the owner usage read enough time for a live Mac with many
sessions to answer, without holding another resource's read lane. A valid report with
no sessions SHALL show a no-data state; a 404 SHALL say that the connected Mac does
not provide Usage. A timeout, network failure, server error, invalid report or access
refusal SHALL NOT be displayed as zero usage. The sheet SHALL explain the applicable
next step, keep a prior successful report visibly marked as a previous reading,
offer an explicit retry where retry can help, and keep bounded technical details
collapsed until opened. A late answer from a retired read SHALL NOT replace newer data.

#### Scenario: A slow but successful fleet read

- **WHEN** the Mac returns a valid usage report after more than 15 seconds
- **THEN** the sheet shows that report without turning it into a timeout or zero usage

#### Scenario: A failed refresh with a prior report

- **WHEN** a later usage request times out after a successful read
- **THEN** the previous figures remain visible and labelled as a previous reading, with
  a Retry action and collapsed technical details

#### Scenario: No sessions or an old endpoint

- **WHEN** a valid report carries no sessions, or the connected Mac answers 404
- **THEN** the first shows the no-data explanation and the second explains endpoint
  unavailability; neither invents zero usage

### Requirement: A decision on the board can be given to HQ from the item itself

The situation board sheet SHALL render the commander's section (「还等你定的」 / "Still
waiting on you") as its numbered items, each a row under its group heading with a "Tell
HQ" affordance. Tapping an item SHALL offer "Do as you suggest" when the item carries a
recommendation, and "Let me say…" always. "Do as you suggest" SHALL send to HQ's pane a
reply that names the item by HQ's number and first line and accepts the recommendation;
"Let me say…" SHALL close the sheet and place that quote in the composer for the commander
to finish, opening the composer's field when it was resting (a quote placed in a field
nobody can see is not a hand-off). Without a handler the rows SHALL be read-only. A section with no numbered items
SHALL render as before.

#### Scenario: Taking HQ's recommendation

- **WHEN** the commander taps item 1 (「折中还是纯指路 —— 我建议折中…」) and chooses "Do as you suggest"
- **THEN** HQ receives 「态势板「还等你定的」第 1 条（折中还是纯指路 —— 我建议折中。…）：按你的建议办。」

#### Scenario: Saying it himself

- **WHEN** the commander taps item 5 (no recommendation) — only "Let me say…" is offered — and chooses it
- **THEN** the sheet closes, the composer's field opens, and it holds 「态势板「还等你定的」第 5 条（…）：」 with the cursor after it

### Requirement: A door on the HQ page shows one fact per line

Each of the three resource tiles (board, knowledge, usage) SHALL split its value into
at most two facts at its " · " joints. Each fact MAY wrap onto two lines on compact
screens, and larger Dynamic Type sizes SHALL stack the tiles. A fact SHALL NOT end in
an ellipsis while its next line is free. With tokens by day available, the usage door's
value SHALL be today's and this week's totals; the tightest window is read in the usage
sheet behind it.

While a door's first fetch is still out, its tile SHALL be drawn in place with the
brand-mark loading placeholder where the value will be (not tappable); the tiles SHALL
NOT appear one by one as their fetches land. A door whose fetch settled with nothing to
show SHALL leave no tile. "Nothing to show" is an answer: an empty result or a serve
without the endpoint (404); the existing board and knowledge readers also treat a
refusal (401/403) as absent. Usage treats a refusal as an access failure. A fetch that failed (a 5xx, a
tunnel's 502, a body that is not JSON, or no response) is not one: the door SHALL keep
what it last showed.

#### Scenario: Opening the HQ page

- **WHEN** the conversation context is expanded and the board, knowledge and usage reads are still in flight
- **THEN** three tiles are already there, each with the loading mark; each turns into its
  value as its read lands

#### Scenario: A read fails after the doors have values

- **WHEN** the board, knowledge and usage reads return 502 after they had returned values
- **THEN** the three doors keep their last values; they leave only when a read answers
  with nothing to show

#### Scenario: A phone-width tile

- **WHEN** the knowledge base holds 499 entries and 6 promotions wait on the commander
- **THEN** the tile reads "499 entries" over "6 waiting on you", both whole

### Requirement: A marked-up picture is exported as the picture, at its own size

The image editor SHALL export only the picture's own area, never the canvas around it,
at the picture's own pixel size whatever that size is, as an 8-bit JPEG; it SHALL NOT
scale a picture down unasked. Every mark (Draw, Arrow, Box, Redact) SHALL land in the
export where it was drawn on the picture, scaled by one factor on both axes, and Redact
SHALL stay opaque. Undo SHALL remove the last mark from the export as from the screen. If
the device cannot make the full-size export, the editor SHALL say so with the picture's
size and offer a smaller one (long edge 4096) for the reader to choose, and SHALL keep
the editor and its marks if they do not.

#### Scenario: A screenshot marked and sent

- **WHEN** the reader opens a 1290 × 2796 screenshot in the editor, draws a Redact box
  and presses Done
- **THEN** the file handed to the composer is a 1290 × 2796 JPEG of the screenshot alone,
  with the box at the same place on it, and it is uploaded as `markup.jpg` / `image/jpeg`

#### Scenario: A photo larger than 4096 pixels

- **WHEN** the reader marks up an 8064 × 6048 photo and presses Done
- **THEN** the export is 8064 × 6048; only if the device cannot make it does the editor
  say so, with that size, and offer 4096 × 3072, which happens only if the reader picks it

### Requirement: HQ's composer supports staged attachments

The HQ page SHALL use the shared composer's attachment flow in both compact and
regular layouts. The plus beside the input SHALL open the attachment menu. Picking
a file or finishing a photo edit SHALL stage the attachment locally; cancelling the
menu or picker SHALL send nothing. Only Send SHALL upload staged attachments through
the current client's upload API, scoped to HQ's pane, then send the saved paths to
that same HQ pane. An upload failure SHALL retain the staged attachment for retry.

#### Scenario: Attaching a file to HQ

- **WHEN** the commander opens HQ's composer, taps plus and selects a file
- **THEN** the file is staged without uploading or sending; Send uploads it for HQ's
  current pane and includes the saved path in the message to that pane

#### Scenario: Cancelling an attachment

- **WHEN** the commander cancels the attachment menu or photo picker on HQ
- **THEN** no attachment is added or uploaded and no message is sent; plus can open
  the menu again

### Requirement: The HQ page's composer rises above the keyboard

Opening the composer's field on the HQ page SHALL leave the field fully visible above the
software keyboard on every zone, the same as on a session's Detail.

#### Scenario: Typing to HQ on a phone

- **WHEN** the commander taps ⌨ on the HQ page, or a board item's "Let me say…" opens the field
- **THEN** the field, the key row and the chips sit above the keyboard; none is covered

### Requirement: HQ's recorded acts sit in the console, beside its words

Only older servers without workspace matters SHALL retain the two zones, "Waiting sessions"
and "Console". Workspace-capable servers SHALL use the shared matter overview and a
single conversation. There SHALL be no zone of its own for the supervisor's recorded acts (hq-work direction A, 2026-09-15: the tab said
in a fourth place what HQ's own words, the header's "HQ did" row and the Mac card already
said, with nothing to act on). The acts (`gtmux:audit:*` minus wake delivery) SHALL be
drawn in the console as small rows between the turns, each above the first turn that
came after it and the rest after the last turn: time, a dot (cyan for a dispatch or
reclaim, amber for an alarm, dim otherwise), the verb with its target, the detail, and
the worded outcome; a row that leads somewhere (a pane, a knowledge entry) SHALL open it
on tap. Three or more consecutive acts with the same verb inside one hour SHALL fold to
one row (「记账 ×6 ›」) that opens on tap. The header's "HQ did" row SHALL keep the day's
tally and open a sheet listing the acts, whichever zone is open: the purpose sentence,
the last 24 hours' tally, then the acts by day in bursts, each row leading where its act
did. It SHALL NOT merely switch to the console: that was usually the zone already open,
so the tap only selected it again and nothing visible happened (2026-10-05).

#### Scenario: The HQ did row opens the acts

- **WHEN** the Console zone is already open and the reader taps the header's "HQ did" row
- **THEN** a sheet lists the day's tally and the acts, and tapping a dispatch in it closes
  the sheet and opens that pane

#### Scenario: A dispatch beside the claim

- **WHEN** HQ's reply at 23:36 says it sent %9 the commander's decision and the journal
  records the dispatch landing at 23:37
- **THEN** the console shows the reply bubble and, above the next turn, a row
  「23:37 · 派活 → %9 · 司令答了你那批问题里的第一条… · 已送达 ›」 that opens %9

### Requirement: HQ's work reads as sentences and leads somewhere

The "HQ's work" section SHALL open with one sentence saying what it is for (what HQ did
on the commander's behalf, listed to be checked; nothing needs handling). Each knowledge
act SHALL read as a sentence in the reader's language (recorded / rewrote / hit again /
promoted / landed / retired / …) with the journal's words kept for an unknown shape; a
dispatch's outcome SHALL be worded (landed / refused: a draft was in the box). A dispatch
or reap SHALL open that session on tap; a knowledge act SHALL open the knowledge base at
that entry.

#### Scenario: Checking what HQ recorded

- **WHEN** the journal holds `hit pitfalls/capture-pane-e-at-the-moment ×2`
- **THEN** the row reads 「又踩到：capture-pane-e-at-the-moment（第 2 次）」 and tapping
  it opens that entry in the knowledge base

### Requirement: The What's New popup folds older versions

When the popup spans versions, the newest version SHALL be open and every older version
SHALL be folded to its heading with an item count, opening in place on tap; the same
in Settings. A single-version popup SHALL show its items with no heading.

#### Scenario: Three skipped versions

- **WHEN** the popup holds 0.47.0 (6 items), 0.46.0 (5) and 0.45.0 (4)
- **THEN** 0.47.0's items are shown, 0.46.0 and 0.45.0 read as "0.46.0 · 5 items" and
  "0.45.0 · 4 items", and tapping 0.46.0 opens its five items in place

### Requirement: A paired Mac may answer at more than one address

The app SHALL fetch, on its first connection to a paired Mac and on every later one, the
addresses that Mac says it could answer at, and SHALL keep them with that Mac. When the
address it is using stops answering, it SHALL try the others, bounded the same way every
pairing step is, and SHALL save the one that answered as the address it uses from then on.

Only an address the Mac itself reported SHALL enter the list. A Mac is reported unreachable
only after every address in its list has been tried.

#### Scenario: The Mac moved to another server

- **WHEN** the saved address stops answering and another address the Mac reported does
- **THEN** the app connects through that one, saves it, and the user sees no more than the
  reconnect the app already shows

#### Scenario: None of the addresses answer

- **WHEN** every address for that Mac fails
- **THEN** the app reports it unreachable, with the same plain diagnosis it gives today,
  and keeps the addresses for the next attempt

#### Scenario: Addresses come only from the Mac

- **WHEN** the app refreshes a Mac's addresses
- **THEN** it stores what that Mac reported on an authenticated call and nothing else

### Requirement: The app shows which Direct server carries the Mac

The app SHALL show, with the connection state, WHERE that connection goes: the server's
name as a place, in the reader's language, when the Mac reports one. When there is nothing
to name (a local address, the standard tunnel) it SHALL show the address instead, as it
did before. While the Mac is unreachable it SHALL still name where it was last reached.

For every paired owner, Settings SHALL retain a Route entry regardless of loading,
read failure or the number of available Direct routes. It SHALL show the current or
last reported place and open the route page while connected. A guest SHALL not
see or change routes; their Status row SHALL still show the destination. Offline
owners SHALL see their last known place and a connection requirement.

The route page SHALL distinguish loading, failed reads and valid empty lists,
offer retry, and never describe zero routes as one route. A failed refresh SHALL
retain known choices and disable moving until a successful read. A new Mac SHALL
not inherit the previous Mac's choices. Choices SHALL appear before phone-side
probes finish; only reachable alternatives are selectable. Older reads and probes
SHALL NOT overwrite newer requests or an accepted move. Settings SHALL refresh
on return and reconnection. If no route is marked current, it SHALL show a checking
state rather than a blank value. Sharing & pairing SHALL retain its owner-only
share links and device roster.

#### Scenario: A failed read does not remove a setting

- **WHEN** an owner's route request fails
- **THEN** Settings still shows Route and the saved place, and the route page shows
  failure and retry instead of claiming that the Mac has one route

#### Scenario: A new Mac replaces an earlier request

- **WHEN** the user switches Macs before a route read or probe finishes
- **THEN** the previous Mac's response cannot populate the new Mac's route choices

#### Scenario: A Mac on a named server

- **WHEN** the Mac reports the server it is on
- **THEN** the connection line reads as the state and that place ("Connected · Shanghai"),
  in the reader's language

#### Scenario: Nothing to name

- **WHEN** the Mac is reached over a local address or the standard tunnel
- **THEN** the connection line keeps showing the address, as before

#### Scenario: Unreachable

- **WHEN** the Mac cannot be reached
- **THEN** the line says so and still names where it was last reached

#### Scenario: Returning from a move

- **WHEN** the owner moves to another route and returns from the route page
- **THEN** Settings fetches the current route again and names the selected place

#### Scenario: One route never answers

- **WHEN** the Mac reports multiple routes and one phone-side probe times out
- **THEN** Settings shows the route row and the route page shows the places from
  the returned list immediately, while measured times fill in independently

### Requirement: HQ's chat shows what is still running

In HQ's chat, above the composer, the app SHALL show one row when anything dispatched is
still running. It SHALL say how many are running, and SHALL say separately when one or more
of them is waiting on the user, because that is the state that needs a person. When nothing
is running the row SHALL NOT be rendered.

This SHALL hold on both the phone's HQ page and the iPad's split-shell HQ page, which
render HQ separately from an ordinary pane detail. The demonstration's tasks SHALL point
to panes that exist in its sample fleet and SHALL follow the sample pane's changing
status, so its task rows can be followed without contradicting the radar.

When the iPad shell first opens, it SHALL prefer an ordinary session for the main area.
If HQ is the only row, it SHALL open the dedicated HQ page, not an ordinary pane detail.

The row SHALL read as a control rather than as a status line: its own surface and a
chevron, in the same visual language as the approval card that already sits there. Colour
SHALL continue to carry state only, never tappability.

The row SHALL NOT appear in a worker pane's chat, because that pane is itself one of the
running things.

#### Scenario: Something is waiting on the user

- **WHEN** one dispatched task is waiting for input and two others are working
- **THEN** the row says so in two parts, with the waiting part in the waiting colour

#### Scenario: Nothing is running

- **WHEN** no dispatched task is running
- **THEN** no row is rendered and the composer sits where it always does

### Requirement: Opening the row lists the work and leads to it

Tapping the row SHALL open a sheet listing the tasks in two groups, running and finished,
with the finished group carrying its count and both collapsible. Each row SHALL carry the
goal, the agent, the pane, and how long the task has been in that state.

Tapping a row SHALL navigate to that task's pane. A task whose pane is gone SHALL be shown
dimmed and SHALL NOT offer navigation.

On a regular iPad canvas, the task sheet and share-link delivery sheet SHALL be centred
and limited to a readable width. On a compact canvas they SHALL remain bottom sheets.

#### Scenario: Following work from the iPad HQ page

- **WHEN** the user opens HQ in the iPad split shell and taps a dispatched task
- **THEN** the task's pane replaces HQ in the main area while the sidebar stays visible

#### Scenario: Reading a task sheet on iPad

- **WHEN** the user opens the task list in a regular iPad window
- **THEN** the sheet stays within the reading column instead of stretching across the screen

#### Scenario: Going to the work

- **WHEN** the user taps a running task in the sheet
- **THEN** the app opens that task's pane

#### Scenario: A task whose pane was closed

- **WHEN** a task's pane no longer exists
- **THEN** its row is dimmed, carries no chevron, and does not navigate

### Requirement: Mobile views SHALL cancel pending callbacks on unmount

The mobile app SHALL cancel pending copy-feedback timers and chat animation frames
when their views unmount.

#### Scenario: A user leaves after copying a share value or while chat frames are queued

- **WHEN** the share sheet or chat view unmounts
- **THEN** its pending feedback timer or animation frames SHALL be cancelled

### Requirement: HQ records explanation names the two instruction owners

The Settings explanation of HQ records SHALL identify `LOCAL.md` as the user's lasting
instructions and `AGENTS.md` as gtmux's built-in instructions. It SHALL say which one is
preserved on update and which one gtmux regenerates, and that user instructions take
priority. It SHALL distinguish the current situation board from accumulated knowledge.
The phone's export row and explanation SHALL say the shared `.tar.gz` is unencrypted.

#### Scenario: The user asks what the two instruction files mean

- **WHEN** the user opens the HQ records explanation in Settings
- **THEN** they can tell which instructions they own, which gtmux updates, and why the
  board and knowledge base serve different purposes

#### Scenario: The user exports a phone copy

- **WHEN** the user considers sharing the phone's HQ archive
- **THEN** Settings states before export that the resulting file is unencrypted

### Requirement: Fixed full-screen chat controls remain inside the safe area

The phone and iPad full-screen chat fold controls SHALL use the raw top safe-area
inset and a horizontal gutter independently of scrolling content. Their label and
touch target SHALL clear device corners and the Dynamic Island. Normal-mode flow,
horizontal safe-area handling and collapse/expand actions SHALL be preserved.

#### Scenario: Full-screen chat on a phone with rounded corners

- **WHEN** the user enters full-screen chat with a nonzero top safe-area inset
- **THEN** the fixed Collapse all / Expand all control floats below that inset,
  while content can still scroll across the full viewport

#### Scenario: Normal mode or landscape

- **WHEN** full-screen is off, or the top inset becomes zero in landscape
- **THEN** normal controls retain their flow layout; full-screen controls use the
  current zero top inset inside the existing horizontal safe area

### Requirement: Board disclosures preserve a readable outline and source detail

The phone and iPad board reader SHALL use a shared 16-point stroked chevron for sections, entries and folded pane rows. Whole-row disclosure buttons SHALL have a touch target of at least 44 points, press feedback and an accessible expanded state. Long prose SHALL offer labelled Show full text / Show less actions in the app language.

Folded pane rows SHALL prioritize an explicitly labelled task when present and retain the original pane ID and location as secondary context. Expanded fields SHALL place their labels above selectable values and permit long values to reveal independently. Only known field labels SHALL be localized; unknown headings and source values SHALL remain intact. Generic nonfolded Markdown SHALL retain its existing presentation.

The outline SHALL preserve author order, omit empty entries and avoid repeating a decision body already lifted to the top. Child entries of a lifted section SHALL remain accessible. Inserting differently named sections, entries or pane rows during polling SHALL retain the user's expansion state for existing content.

#### Scenario: Read a pane with a long status

- **WHEN** a pane table has a task, location and a long status field
- **THEN** its folded row shows the task and pane/location context; opening it exposes labelled fields and a full-text action without changing the source

#### Scenario: Empty or promoted decision entry

- **WHEN** the recognized decision heading is empty or its body is displayed above the outline
- **THEN** no empty or duplicate body control appears, and any supporting child entries remain accessible

#### Scenario: Board polling inserts earlier content

- **WHEN** a poll inserts a differently named entry or pane before an open one
- **THEN** the existing entry or pane remains open, with its current source text

#### Scenario: Reachable bilingual controls

- **WHEN** a user taps a header or the full-text action in English or Chinese
- **THEN** the whole header responds, the action has a readable label, and assistive technology receives its expanded state

### Requirement: A terminal refresh does no needless work in the composer

The pane screen's composer is a controlled input: every keystroke waits for the JS thread.
So a terminal refresh SHALL NOT make the composer do work its props did not ask for. The
composer SHALL be memoized and receive callbacks that keep their identity across the
screen's renders. Its key row SHALL be built from components declared outside it, so a
keystroke or a re-render never unmounts and remounts the row. A poll whose result has not
changed SHALL keep its previous value, so it does not re-render the screen. The full
capture SHALL NOT be parsed for a view that is not mounted. (2026-10-05: typing still
stuttered while the terminal refreshed after the 09-03 fix, which only cut the terminal's
own re-renders.) This removes work a refresh caused; it does not bound typing latency
while a large pane refreshes. Measured 2026-10-06 on a 2000-line pane redrawn every 250ms,
the JS thread stayed nearly saturated with or without it.

#### Scenario: A terminal refresh while typing

- **WHEN** the screen above re-renders with the composer's props unchanged, as each
  terminal refresh does
- **THEN** the composer does not re-render, and a keystroke leaves the key row's pills
  mounted as they were

### Requirement: A terminal refresh re-renders only the rows it changed

The pane screen's terminal draws each visual row as its own memoized block, so a refresh
costs the rows whose content changed. A row SHALL keep its key across a refresh that only
moved it: rows are keyed by their logical line (by its text when that text appears once,
else by the nearest line above with different text and how many repeats past it), then by
their place in that line's wrap, so a scroll does not renumber the repeated rows below the
lines that left. A render of the terminal that changes no row (the new text arriving
before its snapshot is taken, a scroll-state change, a parent render) SHALL reuse the row
stack rather than rebuild and compare every row. The capture's glyph normalisation SHALL
NOT rebuild the text when it has nothing to change.

This bounds the cost of a refresh by what changed; it does not bound a refresh that
changes every row. A pane whose whole screen changes on every poll still re-renders every
row it shows, up to the 1000-line cap (2026-10-06: measured, not addressed here).

#### Scenario: Output scrolls

- **WHEN** a refresh moves the screen up by a few lines, and the lines on it wrap into
  rows that repeat (a long line's tail, blank lines)
- **THEN** only the rows of the new lines re-render

#### Scenario: A render that changes no row

- **WHEN** the terminal renders again with the same rows
- **THEN** it hands React the same row stack, and no row is rebuilt or compared

### Requirement: Start a session on the paired Mac

The app SHALL offer New session in the radar and All panes for owner connections, with a labelled empty-radar action. Offline controls SHALL be disabled; guests and demo SHALL have no creation controls. A keyboard-ready form SHALL identify the active Mac, accept an optional name, preview canonicalization and offer Create and open. Compact canvases SHALL use a bottom sheet; regular canvases SHALL use a bounded centred form with the same behavior.

#### Scenario: Name a new session

- **WHEN** the form opens
- **THEN** a short hint next to the name field explains the default numeric name and 80-character, single-line input limit
- **AND** an empty name lets tmux assign its default number, trimming and punctuation adjustments are previewed before submission, and control characters or tmux format sequences block creation with inline feedback

#### Scenario: Consistent toolbar appearance
- **WHEN** New session appears as an icon-only toolbar action on phone or iPad
- **THEN** its icon uses the same neutral secondary foreground as adjacent controls in either theme, while the labelled empty-radar action uses the brand accent
- **AND** press feedback and disabled opacity remain visible

#### Scenario: The keyboard rises with the form

- **WHEN** the New session form opens on a phone, the first time after launch or later
- **THEN** it appears already lifted to where the keyboard will put it (the last keyboard
  height the app saw, or before any, a guess from the screen), the name field is focused
  on the next frame, and only the keyboard's own announced height corrects the lift, on
  the keyboard's duration and curve: the form never settles at the bottom and then jumps

#### Scenario: No software keyboard comes

- **WHEN** the form opens lifted and no software keyboard can come: the name field's focus
  did not take (500 ms after the focus call, neither its focus event nor its own focus
  state says it took: on a busy JS thread the event can come after that check), or it
  took and no keyboard spoke within 3s (a hardware keyboard, most likely). React Native
  sets the focus state on the focus call even when the native focus then fails, so a
  focus that fails silently is caught by the 3s grace: the form hangs 3s, never drops
  early
- **THEN** the form settles at the bottom instead of hanging above an empty band
- **AND** it never settles while a keyboard may still come: a keyboard that speaks late
  (later than 900 ms) after a focus that took is followed from the lifted place, so the
  form does not drop and then rise; closing the form ends its timers and listeners, and a
  keyboard already on screen places the form at its height at once

#### Scenario: Create and open on phone or iPad
- **WHEN** the owner creates a session and receives its real pane identity
- **THEN** the form closes before Workspace opens that pane in Terminal, using phone navigation or the iPad main area

#### Scenario: Busy form prevents a second creation
- **WHEN** creation is in flight
- **THEN** submission, name editing and dismissal are disabled and the creating state is visible

#### Scenario: Uncertain result remains actionable
- **WHEN** a network interruption or creation failure prevents confirmation
- **THEN** the form retains the same request ID and name, offers explicit Retry and Check sessions, and does not assume success

#### Scenario: Recoverable conflict or unsupported server
- **WHEN** creation reports a duplicate name or unsupported endpoint
- **THEN** the app preserves the form and offers a new name or an instruction to update gtmux on the Mac

#### Scenario: Server changes during creation
- **WHEN** a form unmounts while its request is in flight
- **THEN** its late result does not open a pane in the newly selected Mac's workspace

### Requirement: The app is universal and one size-class rule decides its shell

The app SHALL build for iPhone and iPad from one target, and SHALL choose between two
shells from one rule: `regular` when the window is at least 768 points wide and 600
points tall (a sidebar with the radar beside a main pane), `compact` otherwise (the
phone's stack, unchanged). Screens SHALL NOT read the window size to choose a layout
themselves.

#### Scenario: iPad in landscape or portrait

- **WHEN** the app runs on an iPad in any orientation, or in a Stage Manager window at
  least 768×600
- **THEN** the radar is a sidebar and the selected pane, the HQ page or All panes
  fills the main pane

#### Scenario: iPad Split View at one half, or Slide Over

- **WHEN** the window is narrower than 768 points or shorter than 600
- **THEN** the app shows the phone's stack, and a rotation or a resize that crosses the
  line switches shells without losing the selection

### Requirement: The regular shell composes the phone's screens, never copies them

The sidebar SHALL render the same radar component the phone screen renders, differing
only by props (how a row is opened, which row is selected, its width, which HQ entry it
carries). Detail, the HQ page and All panes SHALL be the same components on both shells.
A structural test SHALL fail the build when a second radar chrome, a screen picking its
own layout from the window size, or the old split screen reappears.

#### Scenario: A radar feature lands on the phone

- **WHEN** a section, banner or row affordance is added to the radar
- **THEN** the iPad sidebar shows it in the same commit, with no second implementation

### Requirement: What is open is workspace state

The selected pane, the HQ page or All panes SHALL be held in one workspace context. The
compact shell SHALL map a selection to navigation and the regular shell to the main
pane; push deep links, keyboard commands and in-app "open" actions SHALL set the
selection and never address a shell.

#### Scenario: A push opens a pane on the iPad

- **WHEN** a waiting push is tapped while the regular shell is showing
- **THEN** that pane is selected in the sidebar and shown in the main pane, with no
  screen pushed

### Requirement: Wide layouts where the width changes the reading

On the regular shell the HQ page SHALL show its report header across the main pane, the
console beneath it, and a right-hand inspector carrying "Your call" and "HQ's work"; All
panes SHALL lay session cards in a grid; the Knowledge sheet SHALL show its list beside
the open entry. Chat and the HQ console SHALL cap at a reading width and centre; the
terminal SHALL use the full width.

#### Scenario: A blocked session while the HQ page is open on an iPad

- **WHEN** a session starts waiting
- **THEN** its decision card appears in the inspector beside the console, without a tab
  switch

### Requirement: Hardware keyboard and pointer

On iPad the app SHALL register key commands from one keymap table: ↑/↓ move the radar
selection, ⏎ opens it, ⌘1–9 jump to a row, ⌘⇧H opens HQ, ⌘⇧P All panes, ⌘F the pane
search, ⌘K focuses the composer, esc closes a sheet, ⌘[ / ⌘] switch chat and terminal,
⌘+ / ⌘− change the font size, ⌃⌘S hides the sidebar. Rows and buttons SHALL show a hover
tint under a pointer. The ⌘-hold overlay SHALL list the commands with their titles.

#### Scenario: A keyboard user opens the third row

- **WHEN** ⌘3 is pressed with the regular shell showing
- **THEN** the third radar row is selected and its detail fills the main pane

### Requirement: Release test delivery skips unchanged iOS inputs

Before signing or starting its native build job, release-test delivery SHALL compare
the exact release commit with the nearest earlier published stable release in the
official latest-100 release list. It SHALL include runtime JS, dependencies, bundled
notes, assets and native iOS inputs, exclude version stamps, Android, tests, docs and
delivery tooling, and treat unknown mobile inputs as requiring a build. Unavailable
or invalid Git baselines SHALL stop delivery. With no earlier published release in
the bounded list it SHALL conservatively build. Explicit UI previews SHALL retain
their validated-main build path without requiring release changes.

#### Scenario: A CLI or Mac release only stamps the phone version

- **WHEN** only generated phone versions and non-shipping files differ
- **THEN** the native job is skipped before environment approval, signing and upload
- **AND** the workflow summary states the compared release and skip reason

#### Scenario: A native setting changes along with the version

- **WHEN** an Xcode project changes a build setting besides MARKETING_VERSION
- **THEN** release-test delivery requires a phone package

### Requirement: The iPad ships with its own store screenshots

The App Store listing SHALL carry a 13" iPad screenshot set drawn by the same demo-mode
pipeline as the phone set, in both locales, framed for the iPad slot.

#### Scenario: A release stamps a new version

- **WHEN** `set-version.sh` runs and the app's source changed
- **THEN** the iPad set is regenerated with the phone set, and the design gate fails if
  either is missing

### Requirement: Original terminal layout preserves captured rows

The phone and iPad Detail terminal SHALL default to Wrap lines (wrapped rows). A neutral display icon in the terminal toolbar
SHALL open the shared anchored menu with separate Line wrapping and Text size groups. Wrap lines and Original width
SHALL each show a short visible explanation, a stable leading layout icon and a reserved trailing selection slot.
Only the chosen layout SHALL show a checkmark, a neutral selected background and selected accessibility state;
selection SHALL NOT replace either option's layout icon. Menu actions SHALL have at least 44 pt touch targets.
The display-settings entrance SHALL use a sliders icon; the layout options SHALL use wrapped text and straight text
with a horizontal arrow, distinct from that entrance and sidebar icons. The menu SHALL use a consistent two-size
type hierarchy: 15 pt title, option labels and text-size controls; 12 pt group captions and descriptions. Only the title
SHALL be semibold, option labels SHALL use regular weight, and A− / A+ SHALL use the same medium weight and size.
Group captions and the text-size row SHALL share the same leading inset. Text size SHALL show the current base point
size in primary text between A− and A+ controls. These controls
SHALL update the shared Chat/Terminal preference immediately without dismissing the menu; the exhausted direction
SHALL be visibly disabled and reported disabled to accessibility. The menu SHALL fit inside the device safe areas
and scroll its body when the viewport is too short. Fixed menu chrome SHALL use the shared chrome text-scale cap.
The terminal SHALL NOT overlay a bottom-left layout control or reserve padding for one. Chat SHALL use the same toolbar
display icon, anchored menu, typography, current-size indication and bounded immediate text-size controls, with no wrapping
or original-width options. Switching modes SHALL preserve the shared size and Terminal layout; inactive Terminal selection
SHALL NOT disable Chat settings. Full-screen SHALL retain the selected layout; users SHALL exit full-screen to adjust it.
Original SHALL preserve captured physical row boundaries, indentation, ANSI colours and cursor/selection geometry,
using a canvas at least as wide as the viewport, reported pane columns, widest captured row in display cells and cursor.
When pane columns are absent, the captured rows SHALL determine the width. History wider than the current pane SHALL
remain readable by horizontal scrolling. Switching layouts SHALL NOT resize the Mac pane, invent paragraph joins or
recover bytes Codex has truncated; the separate pinned-prompt reader remains responsible for that content.
Both layouts SHALL retain the same vertical scroller and selection layer. Polling SHALL preserve the selected mode.
On iOS, switching away from the live tail SHALL preserve the visible captured line where it remains in the snapshot.
Active native text selection SHALL disable layout and text-size changes in the display menu. Android SHALL preserve source rows in Original with its
existing native text-selection overlay and horizontal scrolling.

#### Scenario: Chat omits terminal-only options

- **WHEN** the user opens Chat's display menu
- **THEN** the same text-size controls are available without either terminal layout option
- **AND** adjusting Chat's size then switching to Terminal retains that size and the previous Terminal layout

#### Scenario: Repeated terminal text size adjustment

- **WHEN** the user opens the display menu and increases the text size twice
- **THEN** each enabled tap immediately changes the shared size and updates its displayed value
- **AND** the menu stays open, disables increase at the largest step, and does not repeat either change when dismissed

#### Scenario: Change layout without changing its icon

- **WHEN** the user selects Original width instead of Wrap lines
- **THEN** both layout icons remain in place and only the trailing check and selected background move
- **AND** reopening the menu reports the actual chosen layout to accessibility

#### Scenario: Codex history formatted for a wide Mac pane

- **WHEN** a 189-column capture contains mixed Chinese and Latin text with indented continuation rows
- **THEN** Wrap may fit each captured row to the phone width, while Original retains exactly the captured row boundaries
- **AND** the user can scroll horizontally without remounting the vertical scroller

#### Scenario: Older server or narrower Mac pane

- **WHEN** the capture includes a row wider than the reported pane, or the server supplies no columns
- **THEN** Original measures display cells in the captured rows rather than ANSI bytes and keeps the widest row readable

#### Scenario: Refresh while reading or selecting

- **WHEN** Original is selected and a new snapshot arrives
- **THEN** Original remains selected and unchanged rows retain their render identities
- **AND** changing layouts during a native text selection is disabled

### Requirement: The Detail terminal shows Codex's pinned prompt in full

Codex pins the prompt of the turn on screen to row 0 as one row: "› ", the prompt with its
newlines joined, cut to the pane's width and ended with "…", kept after the turn ends. When a
Codex pane's capture starts with such a row — ending within two cells of the pane's width
(the server's `cols`) — and a later row begins with "› " (the composer), and exactly one of
the conversation's ten most recent logged prompts is longer than the row's text and begins
with it (ignoring whitespace), and the row below does not carry on with that same prompt (a
history message wrapped rather than cut), the Detail terminal SHALL show that full prompt in
a bar at the bottom of the floating chrome and SHALL render the capture without the row. A
prompt still being sent from the phone SHALL NOT be a candidate. The bar SHALL remain a compact, explicitly height-bounded instruction entrance with a one-line preview. Tapping SHALL open the whole prompt in an independent safe-area reading sheet with a scrolling body, Copy and Done actions; opening it SHALL NOT enlarge the terminal chrome or change terminal top padding. A long press SHALL copy the full prompt; its screen-reader
label SHALL carry at most the first 160 characters, as this turn's prompt. Its height SHALL be
part of the terminal's top padding and of the distance the chrome slides out. In any other
case — another agent, no width from the server, a row short of the edge, no match, two
matching prompts, no composer row, full screen — the terminal SHALL render the capture exactly
as received, and the Chat view SHALL NOT show the bar. While the row is on screen in the
terminal and no prompt explains it, the terminal SHALL refetch the conversation log, at most
once every 4 seconds, and stop once it is explained.

#### Scenario: A cut Codex prompt

- **WHEN** a Codex pane's top row reads "› 你是独立只读诊断 worker … 任务：核实…" to the pane's
  right edge and the conversation's latest prompt begins with that text
- **THEN** the bar shows the whole prompt and the terminal starts at the row below it

#### Scenario: Another agent shows the same bytes

- **WHEN** a Claude Code pane's capture is identical
- **THEN** the terminal renders it unchanged and no bar appears

#### Scenario: The prompt is not known yet

- **WHEN** no recent prompt matches the cut row
- **THEN** the terminal shows the cut row as captured, and refetches the log until it matches

#### Scenario: A new turn under an unchanged status

- **WHEN** Codex moves from prompt A to prompt B while staying working, and B reaches its log
  after the terminal last read it
- **THEN** the bar disappears, the cut row shows as captured, and the bar returns with B
  within one refetch of B being logged

#### Scenario: Two prompts open the same way

- **WHEN** two different recent prompts both begin with the row's text
- **THEN** the terminal shows the cut row as captured and no bar appears

#### Scenario: The user's own "…"

- **WHEN** row 0 is a prompt that ends with the user's own "…" short of the right edge, or
  is no longer than the row, or continues on the next row
- **THEN** the terminal shows it as captured and no bar appears

#### Scenario: Full screen

- **WHEN** the user enters full screen on a Codex pane with a pinned prompt
- **THEN** the cut row stays in the terminal and no bar is shown

### Requirement: The Servers page says which Macs answer and which one is open

The Servers page SHALL show two facts about every Mac, each with its own mark:

- **which one is open.** A check mark SHALL lead the open Mac's name, and only that one;
- **whether it answers.** Every row SHALL have a status line, whose dot and words SAY
  whether the Mac answers.

For the open Mac, the status line SHALL be the live connection's state:

- connected (filled green dot);
- connecting (amber);
- refused this phone (red, "Access rejected", as the refusal requirement says);
- cannot be reached (red).

The connection mark and optional keep-running ring SHALL share a single drawing centre and a fixed-size slot; toggling the ring SHALL NOT shift the dot, status text or row height. The server list and detail sheet SHALL share the connection-mark component.

For every other Mac, it SHALL be what a probe of that Mac found (hollow dot):

- answers (green);
- answers but refused this phone (red, "Access rejected"), when an authenticated request
  to it (the host details) was refused with 401;
- cannot be reached (red);
- checking (grey), before the first probe returns.

The probe SHALL be the unauthenticated `GET /api/health`, sent to each Mac while the page
is shown: on arrival, and every 15 seconds after, with a short timeout. A Mac that answers
the probe may still refuse this phone; the page SHALL NOT claim more than that it answers,
unless an authenticated request has shown the refusal.

Every row SHALL be exactly two lines high whatever its state. A pending notification
setting SHALL be said on the status line, after the reachability ("cannot be reached ·
notification setting syncs when it answers"), never on a line of its own. A sync in
flight SHALL use that same status line, without a third line. So nothing the reader taps,
and nothing the probes find, resizes a row or moves the list.

#### Scenario: Three Macs, one open

- **WHEN** the phone is paired to Home (open, connected), Office (off) and a third Mac
  that answers
- **THEN** Home carries the check mark and "Connected" with a filled green dot
- **AND** Office reads "Can't reach" with a hollow red dot, and the third "Available" with a
  hollow green dot

#### Scenario: A setting that cannot reach its Mac

- **WHEN** Office cannot be reached and its notification setting is pending
- **THEN** Office's status line says both on one line, and its owner More menu offers an explicit notification-sync retry
- **AND** when a later probe finds Office answering, reconciliation resumes under its bounded retry policy

#### Scenario: A Mac that answers but no longer takes this phone

- **WHEN** a Mac that is not open answers its probe, and its host details answered 401
- **THEN** its status line reads "Access rejected" in red, not "Available", so the list agrees with its Details

#### Scenario: Tapping does not move the list

- **WHEN** the reader taps a bell, or taps another Mac to switch to it
- **THEN** every row keeps its height while the switch or the sync is in flight

### Requirement: The radar's title switches Mac

The radar's title SHALL be the button that opens the Servers page, and SHALL look like
one:

- the connection dot SHALL lead the open Mac's name;
- a chevron in the brand colour SHALL follow it;
- the whole run (dot, name, chevron) SHALL be one target.

There SHALL be no separate switch glyph: a grey ⇄ square between the name and the dot
went unnoticed (2026-10-05). The dot keeps its connection colours, and its server-mode
ring. Accessibility SHALL name the action and the Mac ("Switch Mac: <name>").

#### Scenario: The reader looks for how to switch

- **WHEN** the radar is open on a Mac
- **THEN** its title reads "● <name> ⌄" with a brand-coloured chevron, and tapping any part
  of it opens the Servers page

### Requirement: The Servers page says what each Mac is

For each Mac paired as owner that answers its reachability probe, the app SHALL ask
`GET /api/host`, keeping the answer for five minutes under the credential (address and token,
never the address alone) and asking again once it is stale while the page is shown, and SHALL
keep the list subtitle limited to connection and notification-sync state. Host name
and system information SHALL remain in Details instead of repeating the row title. A server row's More options SHALL offer Details: what the phone keeps (the name
given on this phone as the sheet's title, over the Mac's state and system; the address, which
can be copied; the access) and what the Mac reported (names, system and
build, chip and architecture, cores, memory, uptime, gtmux version, how long serve has run,
tmux), leaving out any empty field. A share link SHALL never be asked, and the sheet SHALL say
why the Mac's part is missing: a share link does not include it, the Mac's gtmux is too old
(404), the Mac no longer accepts the credential (401: pair again), or the Mac could not be
reached. An answer given to an owner credential SHALL never be shown on a share link's row.

#### Scenario: An owned Mac answers

- **WHEN** the Servers page probes an owned Mac and it answers
- **THEN** its status line reads "Available", host details remain available from More → Details, and the row stays two lines high

#### Scenario: The same address paired again as a share link

- **WHEN** an address whose owner answer is cached is saved again with a share-link credential
- **THEN** that row shows no host clause, and the Mac is not asked

#### Scenario: Details with a long value

- **WHEN** a Mac reports a chip string wider than the sheet
- **THEN** the chip's label keeps its width and the value goes under it at full width, without Intel's "(R)", "(TM)" or "CPU"

#### Scenario: Details for a share link

- **WHEN** the reader opens Details on a share-link row
- **THEN** the sheet shows the name, address and access, and says a share link does not include the Mac's system details, without asking the Mac

### Requirement: Owner desktop follow form
Paired phone and iPad owners SHALL use a shared safe-area-aware, bounded per-conversation settings form. Each toggle SHALL save immediately using the confirmed read revision and prevent duplicate writes and dismissal during a pending write. Server or conversation changes SHALL isolate late responses. Guests and incompatible cores SHALL NOT expose an actionable follow control.

#### Scenario: Conflict
- **WHEN** another device has updated the same policy
- **THEN** the form reads and displays current settings without claiming the rejected write succeeded; if that read fails, further changes require a successful reload

#### Scenario: Late response
- **WHEN** the user switches server while a request is pending
- **THEN** the old response cannot update another conversation

### Requirement: Clear desktop follow sheet
Phone and iPad SHALL share one desktop-conversation settings sheet with one HQ-follow switch and a subordinate group of notification/knowledge switches. Each option SHALL have a short explanation and an accessible switch label. Switch appearance SHALL match native App settings, without a grey enabled-track override. The sheet SHALL show scope once, retain a scrolling body, provide Done in the header and reserve fixed space for loading, update and error feedback. Save/Cancel draft actions SHALL NOT be shown. All three rows SHALL remain present throughout reading, toggling and error states. Before the first successful read, placeholders SHALL avoid claiming default permissions.

#### Scenario: Optional capabilities
- **WHEN** HQ follow is disabled
- **THEN** the optional switches remain in place but are unavailable; enabling HQ grants neither option automatically, and disabling HQ clears both grants while retaining existing records

#### Scenario: Save error
- **WHEN** a write fails, conflicts or loses its receipt
- **THEN** the form reads canonical settings before allowing another change, explains the result without claiming success, and offers Reload; a failed read disables all changes

### Requirement: Radar clearance is bounded and folded counts are explicit

The mobile radar SHALL reserve floating-disc clearance once, independently of measured viewport height and virtualized cell estimates. On iOS it SHALL use a native bottom content inset; without the disc (including the iPad sidebar) the inset SHALL be zero. When content shrinks or the viewport grows, a scroll offset beyond the new end SHALL be clamped without moving valid history or negative refresh offsets. Empty and collapsed lists SHALL still accept pull-to-refresh. The footer SHALL explain how many rows are hidden in collapsed sections, and SHALL show no count when all section rows are visible. HQ is excluded from section totals because it has a separate entrance.

#### Scenario: Fold or shrink a radar list

- **WHEN** sections are folded, sessions disappear, or the layout becomes an iPad sidebar
- **THEN** no viewport-height minimum is added to the scroll content, clearance remains bounded, and the footer describes folded rows rather than suggesting missing sessions

### Requirement: Follow toggles apply immediately without shifting the sheet
The shared phone/iPad follow sheet SHALL issue one revision-checked write per toggle using the last confirmed policy. It SHALL keep the same option rows and status area through loading, saving and failure. HQ is a prerequisite for the two independent optional capabilities. Done SHALL close the sheet except while a write and its reconciliation are pending. Unmounting SHALL prevent late responses from refreshing a different server or conversation.

#### Scenario: Master toggle
- **WHEN** an owner turns HQ follow off and then on
- **THEN** both child grants are cleared by the off write and are not restored by the on write, and no row is inserted or removed

#### Scenario: Failed update
- **WHEN** an update is not acknowledged
- **THEN** the displayed values are reconciled with a fresh read, or edits remain disabled until an explicit reload succeeds; permissions are not retried automatically

### Requirement: Floating HQ resource shortcuts

The owner floating HQ disc SHALL offer Usage and Knowledge base on long press when HQ is available. A short tap SHALL retain its normal HQ navigation; movement beyond the drag threshold SHALL cancel the hold and SHALL NOT open a page, even if the finger returns to its origin. Interruption and unmount SHALL cancel pending timers. A recognized hold SHALL provide haptic feedback and suppress its release tap. VoiceOver SHALL provide equivalent named actions. Destination navigation SHALL wait for native menu dismissal on iOS, carry the current HQ identity and requested sheet through compact and demo navigation, and reuse the existing current-Mac resource sheets. Initial resource reads SHALL distinguish loading and failure from confirmed empty data. Guests SHALL NOT receive the floating HQ entrance; absent HQ SHALL retain its start explanation.

#### Scenario: Hold then choose

- **WHEN** an owner holds the disc without dragging and chooses Knowledge base
- **THEN** the menu closes before that sheet opens on the HQ page, and releasing the hold does not also open the default HQ page

#### Scenario: Drag or cancel

- **WHEN** the gesture moves beyond the threshold or is interrupted before recognition
- **THEN** no shortcut menu or navigation occurs and no pending timer survives unmount

### Requirement: Footer notices are separated from the viewport

HQ background-task controls and send-failure notices SHALL have at least 8pt of external top clearance and 12pt of vertical internal padding. Wrapped refusal copy SHALL have explicit line spacing. Send-progress text SHALL have top padding rather than touching the terminal edge. Dismissing a refusal SHALL be an explicitly labelled button with a minimum 44pt touch target, retaining the existing draft and retry behavior. Phone and iPad SHALL share these components.

#### Scenario: A notice appears beneath the terminal
- **WHEN** a background-task control, send-failure card or send-progress message appears
- **THEN** its first text line is separated from the viewport edge, and the failure card remains dismissible without targeting a small unlabelled glyph

#### Scenario: HQ resource readers with accessibility
- **WHEN** the user opens Usage or Knowledge from HQ
- **THEN** close controls have a readable action label and button role with a 44pt target, and knowledge search/clear announce their purposes rather than test identifiers

### Requirement: Function icons distinguish the route from the Mac

The Settings Route entry SHALL use a globe, identifying the network route rather than
the server-stack icon used for Mac identity/status. Phone and iPad SHALL share this icon.
Knowledge shortcuts SHALL retain the open-book metaphor used on the Mac.

#### Scenario: Route and Mac status are adjacent

- **WHEN** the owner opens Settings on phone or iPad
- **THEN** Route has a globe icon and Mac status retains its server icon

### Requirement: Scoped periodic reads

The phone and iPad SHALL allow at most one periodic read per resource and view scope. Reads SHALL have a deadline, be cancelled on scope disposal, and never publish after disposal or invalidation. Failed reads SHALL retain the last valid snapshot; manual actions SHALL be able to invalidate a pre-action snapshot.

#### Scenario: A slow capture outlives a page change

- **WHEN** the reader leaves a pane while its capture is pending
- **THEN** the capture is cancelled and cannot replace data on the next pane

### Requirement: Background suspension is not a read outage
Periodic read lanes and the live stream SHALL pause when the app leaves the foreground.
Pending reads SHALL be cancelled as lifecycle cancellation, and fresh reads/stream
subscriptions SHALL resume immediately on return. Late callbacks from closed streams
SHALL NOT change state or log an outage. Mutating requests SHALL NOT be retried or
cancelled by this read-only lifecycle policy.

#### Scenario: Return after a long background interval
- **WHEN** the app returns after several minutes in the background
- **THEN** it starts a fresh read without publishing a stale pending response
- **AND** intentional cancellation is not recorded as a timeout

### Requirement: Diagnostic elapsed time and request deadlines remain distinct
Diagnostics SHALL record configured deadlines separately from elapsed wall time when
known. Older records SHALL describe elapsed time without presenting it as a configured
timeout. A dropped stream with HTTP 200 SHALL describe an interrupted open stream,
not an HTTP rejection. Genuine transport failures and non-success HTTP responses
SHALL remain visible.

#### Scenario: Delayed timeout callback
- **WHEN** a 15-second request deadline is observed after 816 seconds of elapsed wall time
- **THEN** diagnostics retain both values instead of claiming an 816-second configured timeout

### Requirement: Completing image markup restores caption focus
After adding or re-editing a photo, the composer SHALL focus its visible caption
input after markup dismissal, including when the input was already mounted. A
cancelled edit SHALL NOT newly focus the composer. The staged image SHALL remain
local until Send.

#### Scenario: Caption input was already visible
- **WHEN** a photo edit completes while the caption input already exists
- **THEN** completed modal dismissal focuses that input without another tap
- **AND** a duplicate dismissal callback does not trigger another focus request

### Requirement: Server detail fields have a consistent reading order
Every server-detail fact SHALL place its label above a selectable, wrapping value.
Long identifiers SHALL NOT compete with the label on one horizontal line. Copy
controls SHALL remain adjacent to their own field.

#### Scenario: Long host identifier
- **WHEN** a computer name or hostname is long
- **THEN** the label stays readable above the full wrapping value

### Requirement: Owners can inspect server access history
Phone and iPad SHALL share a read-only access-history screen under server management, using the owner-only API and bounded pagination. It SHALL show device, time, operation, optional pane/session and HTTP outcome in compact date-grouped log rows, with full identity and metadata available as selectable values in an accessible row disclosure. Local 24-hour times SHALL include seconds; day headings SHALL follow the selected UI language. It SHALL support refresh/earlier records and distinguish unsupported servers, denied access, expired pages and transient failures. Failed pagination SHALL preserve loaded records; server switching SHALL invalidate late responses. Guest credentials SHALL NOT request history.
Phone/iPad SHALL share Logs/Sources, exact device-ID entry/selection, operation/outcome filters and clear. Summaries SHALL accumulate bounded pages, preserve metadata and drill into exact-ID logs. Old-server filter mismatch SHALL require an update; server switching SHALL clear filters/identities and discard stale responses. Partial summaries SHALL not claim full totals.

#### Scenario: A history page expires during inspection
- **WHEN** an earlier-page request returns HTTP 410
- **THEN** already loaded records remain visible and the user can refresh from the newest page
- **AND** a response from a previously selected server cannot replace the current history

#### Scenario: Scanning compact access records in Chinese
- **WHEN** the owner opens access history with the Chinese UI on an English-language system
- **THEN** dates are Chinese, each local time includes seconds, and same-day rows share a date heading
- **AND** the summary shows the target and HTTP outcome, and expanding a row reveals the full identity and request metadata
- **AND** pagination preserves source order and does not repeat the same-day heading

#### Scenario: Drilling into a device summary
- **WHEN** the owner selects one of two same-name devices
- **THEN** its full pairing ID selects its server-side log and other filters remain
- **AND** changing servers cannot carry that old ID or its late results into the new server

#### Scenario: External-only history and recording rules on phone and iPad
- **WHEN** either shell requests history without custom filters
- **THEN** it explicitly requests external origin and requires the matching echo and external-only rows/groups
- **AND** an older server cannot silently display mixed internal traffic as external access
- **AND** a labelled accessible Recording rules button opens coverage, sampling, retention and request-result explanations

### Requirement: Demonstration fixtures form a coherent isolated world
The offline demonstration SHALL reuse the production phone/iPad views with synthetic data only. Permission approval and refusal SHALL have distinct outcomes. Radar, terminal, chat, HQ assessment and pane titles SHALL agree after a decision. A client SHALL retain its session start timestamps across reads, and exiting SHALL cancel its pending scripted transitions. Usage identities and totals, knowledge topic counts and bodies SHALL agree with the sampled content. The tour SHALL include Codex segmented replies and a public desktop conversation shown through the production read-only view, without enabling desktop input or real host administration. The fake HTTP screenshot seed SHALL reuse these data sources.

#### Scenario: Rejecting the sample permission
- **WHEN** the user chooses not to run the sample tests
- **THEN** no test success is reported and HQ no longer asks to approve that permission

#### Scenario: Approving the sample permission
- **WHEN** the user approves the sample tests
- **THEN** the session first works and later finishes, with a matching transcript, assessment, pane title and completion indicator

#### Scenario: Browsing a public Codex sample
- **WHEN** the user opens the sample desktop conversation
- **THEN** the existing read-only conversation view displays synthetic replies and no composer or follow administration

### Requirement: Settings and remote keys provide distinct readable symbols
Settings SHALL distinguish connection status, switching servers and the local HQ records copy using existing outline symbols matching their meaning. The phone and iPad SHALL share this presentation.

Composer Up, Down, Return and Backspace SHALL use legible 24pt symbols within targets of at least 44×44pt and expose spoken names. Key order, sent tmux key values, disabled behavior and local tap feedback SHALL be preserved.

#### Scenario: A reader uses a remote key
- **WHEN** the reader taps an enabled symbol key
- **THEN** its existing tmux key value is emitted once and the existing brief acknowledgment appears without shifting the row
- **AND** the symbol is readable inside a target of at least 44×44pt

### Requirement: Terminal layout transitions preserve reading context
The phone and iPad terminal SHALL show shared branded loading feedback before rebuilding for a Wrap/Original change. Scrollers SHALL remain mounted. A reader in history SHALL remain at the same captured line and character area as far as the target layout permits, including partial-row offset and horizontal position. Readers following live output SHALL remain at the tail. Intermediate native scroll/size callbacks SHALL NOT change that intent.

Restoration SHALL complete when content height is unchanged. Superseded requests and unmounted views SHALL cancel scheduled work. Active native selection SHALL defer layout changes. Loading SHALL finish after applying the latest layout and restoring position, then resume the existing snapshot policy.

#### Scenario: A reader switches while viewing a long line
- **WHEN** a reader switches Wrap to Original and back
- **THEN** feedback appears before reflow and the same captured line/character remains the reading anchor
- **AND** intermediate clamping does not jump the reader to live output

#### Scenario: The layout does not change content height
- **WHEN** a layout switch keeps the same row count
- **THEN** restoration and loading completion do not depend on a new content-size event

#### Scenario: A request is superseded
- **WHEN** another layout is requested before the previous one settles or the view unmounts
- **THEN** obsolete scheduled callbacks do not apply a stale layout or position

### Requirement: Conversation block copying has visible feedback

On iOS, long-press Copy in a conversation SHALL visibly highlight the entire text
block that the command copies while the menu is open. Markdown formatting, inline
links, font scaling and existing block spacing SHALL remain available. This SHALL
NOT imply range selection or selection across blocks. Non-conversation Markdown
and Android selection SHALL retain their existing behavior.

#### Scenario: Copy a formatted paragraph

- **WHEN** the user long-presses a formatted conversation paragraph and chooses Copy
- **THEN** that paragraph is highlighted while the menu is open and its rendered
  text, including line breaks, is copied without unrelated response blocks

#### Scenario: The menu becomes stale

- **WHEN** a menu is dismissed, its block is removed or its text changes
- **THEN** the highlight is removed and the old menu cannot copy new text; a late
  dismissal callback cannot clear a newer selection

#### Scenario: The user navigates with accessibility actions

- **WHEN** a conversation text block exposes its Copy accessibility action
- **THEN** the action has a localized label and copies the same block as long-press

### Requirement: App Store readiness includes a version-bound accessibility review

The Store preparation workflow SHALL require a private review bound to the exact
candidate version, build and package-receipt hash. It SHALL compare the current live
version/build and published declarations with the review baseline and require separate
iPhone/iPad common-task evidence, all capability decisions, limitations, change impact
and optional Accessibility URL review. Missing, incomplete, mismatched or stale reviews
SHALL prevent ready_for_user_review and SHALL be checked before asset-placement writes.
Rechecking SHALL replace stale ready results, including on API failure.

#### Scenario: A previous review is reused for another candidate
- **WHEN** the package receipt, version or build differs from the reviewed candidate
- **THEN** preparation reports incomplete with an actionable reason
- **AND** it does not place assets or treat the previous receipt as current approval

#### Scenario: New support exists only in the candidate
- **WHEN** a reviewed capability is absent from the live declarations
- **THEN** readiness requires an explicit post-live owner and follow-up plan
- **AND** neither preparation nor review commands publish the future claim

#### Scenario: Support regresses or the live baseline changes
- **WHEN** a candidate removes an existing claim or the current live baseline differs
- **THEN** preparation requires a fresh review and resolution before readiness

### Requirement: Accessibility publication is verified after the app goes live

A read-only post-live check SHALL compare the exact live version/build and both
device-family published declarations against the reviewed candidate decisions.
Pending app release, missing declarations or mismatched claims SHALL remain incomplete.
The workflow SHALL retain private evidence and require operator publication/preview;
it SHALL NOT infer VoiceOver acceptance from labels, CI or simulator screenshots.
The optional Accessibility URL SHALL NOT become mandatory. App Submit SHALL remain
a separate operator action.

#### Scenario: A build is approved but not yet live
- **WHEN** the reviewed candidate is not the live version/build
- **THEN** the post-live check remains incomplete and does not publish declarations

#### Scenario: The live version and claims match
- **WHEN** the exact candidate is live and both families' published claims match
- **THEN** the read-only check records alignment without submitting or changing metadata

### Requirement: Legible and coherent mobile launch identity
The mobile launch presentation SHALL retain the gtmux pane-grid identity and cyan accent with neutral panes visible in both light and dark appearance. The static native launch and RN startup view SHALL share the same mark and theme background. RN supporting copy and loading feedback SHALL remain readable without covering the safe area or requiring an artificial minimum launch duration. Loading motion SHALL respect Reduce Motion. Phone and iPad layouts SHALL use the same restrained identity without stretching the mark.

#### Scenario: Light appearance
- **WHEN** the app opens with a light appearance
- **THEN** all neutral logo panes remain distinct from their ground
- **AND** supporting copy has readable contrast

#### Scenario: Native-to-RN handoff
- **WHEN** native launch hands off to the RN startup view
- **THEN** the mark and background remain visually coherent
- **AND** readiness immediately exits the startup view without an imposed delay

#### Scenario: Adaptive launch layout
- **WHEN** the app uses an iPad, landscape, larger text or Reduce Motion
- **THEN** the mark retains its proportions and supporting/loading content stays reachable
- **AND** reduced-motion loading remains static

### Requirement: Discoverable terminal Keys panel

The phone and iPad SHALL provide a visible Keys entry beside the composer keyboard
toggle. The panel SHALL consume the shared catalog and offer Navigation, Function
and Characters categories, including advertised F1–F12 events. It SHALL retain the
existing frequent-control order, preserve the target's draft/attachments and adapt
to compact/regular layouts, large text and at least 44 × 44 pt touch targets.

#### Scenario: Send F2 without opening the software keyboard
- **WHEN** an input-authorized user opens Keys, selects Function and taps an available F2
- **THEN** one F2 event is sent without an appended Enter or submission of the saved composer draft

#### Scenario: Large text in compact layout
- **WHEN** the function-key grid no longer fits with accessible labels and touch targets
- **THEN** the panel reduces columns or scrolls its content while keeping Close reachable
- **AND** it does not shrink touch targets to fit

### Requirement: One-shot modifiers and honest key feedback

Ctrl/Alt/Shift selections SHALL modify only the next explicitly tapped target key,
and SHALL send nothing by themselves. They SHALL clear after that tap, dismissal,
target change, backgrounding or input-permission loss. Unsupported combinations
SHALL have accessible reasons. The initial panel SHALL NOT lock modifiers, auto-repeat
keys, execute macros, replay offline keys or capture global hardware shortcuts.

#### Scenario: Shift then Left
- **WHEN** a user selects Shift and taps Left
- **THEN** the selected combination is captured as one event and Shift is cleared
- **AND** further sends wait for its result rather than forming an invisible offline queue

#### Scenario: Panel dismissal
- **WHEN** a user selects modifiers and dismisses the panel without tapping a target
- **THEN** no input is sent, modifier selection is cleared and the draft remains intact

#### Scenario: Uncertain delivery
- **WHEN** a key send loses its response and delivery cannot be established
- **THEN** feedback says the result is unconfirmed rather than executed or safely unsent
- **AND** the client retains the exact event without automatically replaying it

### Requirement: Structured transcript activity

Phone, iPad and Web SHALL display each transcript tool-step segment as a neutral disclosure with an activity heading and total call count. Expanded groups SHALL preserve call order and bounded argument summaries. App, browser and Trace SHALL use common recorded semantic operation labels rather than transport names when those operations are known; details SHALL retain the actual method, arguments and status. Unknown or mixed commands SHALL NOT be split into invented Read/Search calls. Complete bounded argv previews MAY be formatted without evaluating scripts. Web MAY retain its existing tool-count summary and wrapping argument previews.

#### Scenario: Read a group in a native session
- **WHEN** a reader opens tool steps on a phone or iPad
- **THEN** Phone/iPad SHALL use an unboxed grey summary and compact rows with distinct neutral semantic icons for known actions, with a generic icon for unknown tools. Only rows with additional recorded input, directory or a partial-detail notice SHALL offer detail expansion; empty inspectors SHALL be omitted. Details SHALL retain the recorded tool name, one selected original input and its recorded directory. Native code SHALL wrap within its viewport and share bounded syntax highlighting with Trace Preview and Markdown code fences. Long input SHALL offer a dedicated wrapping reader without horizontal drag controls or explanatory information actions; its selected source SHALL remain stable while underlying activity updates. Copy SHALL preserve the complete recorded input. Partial input and summary-only older cores SHALL retain concise provenance markers. Whole-group collapse SHALL remove row/detail content.

#### Scenario: Render a Codex group
- **WHEN** a session records Codex tool calls
- **THEN** Codex summaries SHALL prefer non-empty string `title`, then `description`, before existing command/path fallbacks, retaining the existing 80-rune limit. Surfaces SHALL render summaries as plain text and SHALL NOT infer per-call success, completion, duration or output from the existence of a call. Phone/iPad live and historical groups SHALL start folded until the reader opens them, and explicit reader choices SHALL survive updates and dropped older turns.

#### Scenario: Repeated browser calls

- **WHEN** a segment records six `js` calls with descriptions and one `wait`
- **THEN** its group counts seven calls, summarizes the repeated tools, and shows the recorded descriptions when expanded
- **AND** no call is labelled successful from its presence in the log

#### Scenario: An older core provides only tool names

- **WHEN** steps have no argument summaries
- **THEN** their ordered tool identities remain readable and the group can still be folded

#### Scenario: Inspect a long command on phone or iPad

- **WHEN** a reader expands a recorded command row
- **THEN** its original line breaks and argument text are selectable, syntax-colored and wrapped within the viewport, with the actual tool name and any recorded directory
- **AND** folding the row or whole group removes the detail, while appended calls do not override the reader's group choice
- **AND** a limited input is labelled partial, an old-core preview is labelled summary-only, and no result or duration is invented

### Requirement: Push reconciliation follows foreground lifecycle
Push registration and unregistration reconciliation SHALL cancel its current request when the app becomes inactive or backgrounded, SHALL stop queued alternate-route attempts, and SHALL remain pending for the existing foreground retry. Cancellation SHALL NOT be recorded as a request timeout. The existing write queue SHALL retain its barrier until the transport settles; cancellation SHALL NOT release a still-pending write and allow an older notification preference to overtake a newer one. Real foreground deadline and HTTP failures SHALL remain observable. This SHALL NOT change notification permission or pairing authority.

#### Scenario: Suspension during push registration
- **WHEN** the app leaves the foreground while registration is pending
- **THEN** the request is cancelled, no alternate route starts, and foreground reconciliation can retry

### Requirement: Pending questions stay near the conversation

A host-advertised question action SHALL appear as a compact, count-aware card at the upper conversation edge instead of a bottom keyboard pill. It SHALL remain visible when normal header chrome folds or the keyboard opens, respect safe areas and preserve the existing full-screen reading boundary. The same phone/iPad component SHALL show one entry, and the composer SHALL omit its duplicate when the session dock owns it. It SHALL use the original typed action/revision/context, preserve permission and uncertain-input gates, and SHALL NOT invent question text or change agent lifecycle status.

#### Scenario: User opens a question while composing

- **WHEN** the header folds for keyboard input and the host still advertises a question
- **THEN** the upper question card remains available above the conversation
- **AND** tapping it submits the same revision-bound action as the previous entry, without selecting an answer

#### Scenario: Earlier input has an unknown outcome

- **WHEN** the terminal input controller is busy or uncertain
- **THEN** the card remains explanatory but cannot submit another action

#### Scenario: Opening a question reveals the terminal picker

- **WHEN** the revision-bound question action passes the shared input gate
- **THEN** the keyboard is dismissed and the in-app terminal becomes visible without changing the saved mode preference or submitting the draft
- **AND** a short landscape window keeps a minimum 44-point action with its accessible hint

#### Scenario: Accessibility text size keeps the question action usable

- **WHEN** the system font size reaches an accessibility category
- **THEN** question-control labels follow the shared chrome text cap and remeasure on font-scale changes
- **AND** conversation body text remains independent of that cap

### Requirement: Drafts remain isolated across servers and sessions

Phone and iPad composers SHALL key drafts by server address, pane and agent session when known, without including bearer tokens. Detail and HQ SHALL use the same identity function and remount their composer when it changes. Legacy pane-only entries SHALL NOT be guessed into a server. The terminal key panel SHALL retain a readable pane locator.

#### Scenario: Two Macs use the same pane number

- **WHEN** a user leaves an unsent draft on Mac A's %7 and opens Mac B's %7
- **THEN** neither the stored draft nor mounted composer text/attachments from A appears in B
- **AND** returning to A restores A's own scoped draft

### Requirement: Global fold controls do not overprint messages

The floating Collapse all control SHALL keep its outer 44pt bar transparent and pass-through (`pointerEvents="box-none"`) while wrapping its label in a compact opaque surface pill (`surface` fill with hairline divider border) so scrolled message glyphs never overprint the label, and initial content SHALL clear its bounds. It SHALL follow chrome translation and full-screen safe-area positioning. Fixed control text SHALL use the shared chrome scale cap independently of conversation text.

#### Scenario: A long reply reaches the top edge

- **WHEN** messages scroll below the global fold action
- **THEN** message glyphs do not overprint its label
- **AND** the action remains a minimum 44pt target and still toggles all replies

### Requirement: Mobile HQ uses the shared matter overview
The App SHALL offer Needs input, Following and recent changes from the authoritative HQ workspace read projection. It SHALL stack groups in narrow panes and flow current-matter cards in a shared grid when the available content width and text scale permit. A matter reader SHALL show explicit assessment, participants and paged saved updates; receipt delivery MUST NOT imply completion. Talk to HQ, resources, drafts, composer and session tools SHALL retain the existing console behavior.

#### Scenario: A matter is opened without sending an instruction
- **WHEN** an owner opens a matter and chooses Ask HQ
- **THEN** the existing HQ console opens with an editable prefill and sends nothing automatically

#### Scenario: A historical participant's pane was reused
- **WHEN** the original agent/home/session no longer matches the live roster or its membership ended
- **THEN** the participant remains readable metadata and cannot open the new occupant of that pane

#### Scenario: An old or temporarily unreachable server
- **WHEN** the workspace list returns 404 or 501
- **THEN** the App retains the legacy HQ page
- **WHEN** refreshing fails transiently
- **THEN** the last overview remains with a retry action
- **WHEN** access is revoked
- **THEN** private overview and matter content are cleared

### Requirement: Session-led Trace details and HQ briefing cards
The App SHALL lead Trace with the selected session name, show full recorded tool input with wrapping, and avoid repeating an individual input in its group heading. HQ SHALL show actual board, knowledge and usage summaries before independent matter cards. Summary requests SHALL preserve owner scope, cancellation and transient-error semantics. Current assessments SHALL be identified as current rather than attributed to historical changes.

#### Scenario: A long command is inspected on a phone
- **WHEN** a reader selects an individual tool in an expanded call group
- **THEN** details show that call's full recorded input with wrapping and exact copy
- **AND** closing details retains the timeline, folds and reading position

#### Scenario: HQ opens with available summaries
- **WHEN** an owner opens the matter overview
- **THEN** resource summaries precede matters without requiring another reader
- **AND** cards show authoritative current states and dated updates without treating delivery as completion

#### Scenario: Resource authorization is revoked
- **WHEN** an owner-only summary request returns an authorization error
- **THEN** the overview, selection and resource summaries are cleared and pending summary and workspace reads are retired; an older response cannot repopulate them
- **WHEN** a summary refresh fails transiently
- **THEN** its previous reading remains explicitly marked and independent resources can still update

### Requirement: HQ conversations share one authoritative matter overview
Workspace-capable HQ conversations SHALL use the same current matter counts and overview navigation as the outer HQ page. They SHALL NOT expose a second waiting-session attention tab or inspector. The full context SHALL collapse together, while a critical machine condition remains visible in the compact headline. Expanded context SHALL have a bounded scroll area. Unknown data SHALL NOT be displayed as zero.

#### Scenario: An agent waits without a persistent matter
- **WHEN** digest shows a waiting agent but the authoritative HQ matter set has a different needs-input count
- **THEN** the conversation reflects the matter set and opens the same overview as the outer HQ entrance

#### Scenario: Context is folded
- **WHEN** a reader collapses the context
- **THEN** resource cards and HQ detail rows are hidden, a critical condition remains in the compact headline, and the chat/composer stay mounted

#### Scenario: An older server
- **WHEN** the workspace adapter is absent or explicitly unsupported
- **THEN** the legacy session view remains available as Waiting sessions, distinct from persistent HQ matters

### Requirement: Diff scroll indicators stay inside the visible reading viewport
Phone and iPad SHALL show light vertical scroll indicators on the dark Diff canvas while scrolling. When long lines widen the nested vertical list, its indicator SHALL remain at the visible viewport edge across horizontal positions and viewport changes. Horizontal indicators SHALL also contrast with the canvas. Row virtualization, bounded line measurements and recorded content SHALL remain intact.

#### Scenario: A wide diff is panned horizontally
- **WHEN** a reader scrolls vertically with the horizontal view at its left, middle or right position
- **THEN** the vertical indicator remains visible at the current viewport edge rather than the long-line content edge
- **AND** changing the viewport or reading appearance does not hide it or mount the whole diff

### Requirement: Compact complete Diff and independent reading controls
Native working-tree Diff SHALL keep wrap and display formatting independent, retain syntax colors, use one compact original source-number gutter, and virtualize bounded Unicode-safe display segments without dropping a structured line tail. Continuations SHALL NOT invent source line numbers; Copy SHALL preserve the original patch.

#### Scenario: Format a long recorded change and disable wrapping
- **WHEN** a reader formats a complete supported code line and changes wrapping
- **THEN** formatting and syntax colors remain selected independently
- **AND** additions, deletions, original source numbers and complete original copying remain available

### Requirement: Focused HQ conversations and collapsed Trace entry
HQ conversations reached from the matter workspace SHALL omit its duplicate resource, brief and activity overview while preserving identity, Back, session tools and mediated input. Legacy servers without the workspace SHALL retain their existing resource entry. Session tools SHALL place action icons before their titles. Trace progress SHALL use the same primary session name as the session list. Turns SHALL start collapsed, including arriving turns, until an explicit disclosure, search or latest action opens them.

#### Scenario: Read new trace activity without opening every turn
- **WHEN** a reader opens Trace and new turns arrive
- **THEN** turn contents remain folded and the progress card identifies the selected session
- **AND** individual manual disclosures survive refresh

### Requirement: Reachable image annotation edges and independent viewport movement
The markup editor SHALL place its canvas between safe-area-aware controls, keep all image edges reachable, and offer viewport pan, zoom and Fit without creating annotation marks. Resizing or transforming the viewport SHALL preserve annotation positions and the original-pixel export. Full-screen conversation controls SHALL float independently without an opaque full-width background or intercepting gestures outside their targets.

#### Scenario: Move and resize an annotated screenshot
- **WHEN** a reader pans, zooms or resizes an annotated screenshot viewport
- **THEN** existing marks remain aligned with the image and viewport movement creates no marks
- **AND** Done exports the original picture dimensions with marks at their original image coordinates

### Requirement: Android reuses the shared mobile product
The Android application MUST consume the same server authorization, session identity, React Native navigation, session/HQ views and readers as iOS. Native adapters SHALL supply operating-system document, sharing, keyboard, haptic, notification and widget facilities without a second business model.

#### Scenario: A user scans or denies camera access
- **WHEN** an Android user opens the scanner
- **THEN** the app requests camera access at use, and denial leaves manual pairing available

#### Scenario: A user opens a local document
- **WHEN** an owner opens an authorized conversation file or local image reference
- **THEN** bounded native transport validates session/home and content SHA, the parent-document API authorizes local images, and the page receives no pairing credentials or arbitrary local-file/network bridge

#### Scenario: Optional push is not configured
- **WHEN** Firebase configuration, Google services or notification permission is unavailable
- **THEN** settings explains that state, the rest of the app remains usable, and an Android token is never routed to APNs

#### Scenario: Widget data is no longer current
- **WHEN** the app is backgrounded or the owner connection changes
- **THEN** the credential-free widget remains explicitly last-seen or clears the prior connection, rather than claiming fresh usage

### Requirement: Android delivery uses verified source and signing
Android QA automation MUST target an explicit owned emulator and a distinct QA package. Production delivery SHALL require private signing inputs, an exact reviewed main commit with successful Android checks, version/certificate provenance, bundled JS and native-library verification, and 16 KB page compatibility. Package delivery and store submission MUST be separately reported.

#### Scenario: Signing input is missing
- **WHEN** a production Android build lacks private signing inputs or exact source identity
- **THEN** the build fails instead of using the public debug key

#### Scenario: Automation is pointed at an unrelated device
- **WHEN** the Android UI runner receives a physical device or an AVD outside its owned naming scope
- **THEN** it refuses to install, reset or drive that device

### Requirement: Android shares the mobile product
Android SHALL reuse the React Native session/HQ/Chat/Terminal/Trace/Diff/composer and access models, with native adapters for operating-system capabilities. It SHALL preserve paired owner/guest scopes, actual turn numbers, bounded history and cross-client labels/icons. Release artifacts SHALL use an explicit Android identity, source/version provenance and a private release signer, never the public QA signer.

#### Scenario: Android opens an existing session
- **WHEN** a paired owner opens a session on an Android phone or tablet
- **THEN** the existing shared views display the same session, original turns, tools and capabilities, with safe insets and usable Back/IME behavior

### Requirement: Android acceptance and delivery are explicit
Android delivery SHALL verify APK/AAB identity, version, signature, native library alignment and source provenance. Isolated emulator interactions, unit checks, screenshots, physical-device behavior, live push and Store publication SHALL be reported separately. Missing account/provider setup SHALL not become a false success or silent no-op.

#### Scenario: Push provider is not configured
- **WHEN** Firebase or its server provider is unavailable
- **THEN** the app remains usable, identifies unavailable background push and does not register an FCM token as APNs or claim tested delivery

### Requirement: Android emulator diagnostics survive driver failure

The owned-emulator runner SHALL retain a bounded device-log tail independently of WebDriver screenshots and source capture. A lost automation connection SHALL preserve its first failed flow, mark dependent later flows as not run, and keep a nonzero exit. Diagnostic capture SHALL NOT restart shared ADB, reuse a physical device, or silently turn a partial run into success.

#### Scenario: Instrumentation stops while reading Trace

- **WHEN** the owned emulator loses its automation connection during a flow
- **THEN** screenshot/source failure does not prevent independent device-log retention
- **AND** later flows are recorded as not run and the required CI check fails

### Requirement: HQ overview makes withheld matters discoverable
Phone and iPad SHALL use the same overview disclosure component to expose the
visible/total and remaining matter count, with a clear expand/collapse control and
accessible expanded state. The presentation SHALL preserve canonical matter state.

#### Scenario: An overview contains more matters than its preview
- **WHEN** only three of twenty matters are shown
- **THEN** the remaining seventeen are visibly indicated beside the preview and an
  explicit action expands them; collapsing restores the preview without losing matters

### Requirement: Historical chat permits an explicitly local draft
Phone and iPad historical Chat views SHALL permit local text editing while conversation association is pending, and SHALL explain that sending remains unavailable. This opt-in SHALL NOT enable uploads, remote submit, terminal keys or send-history mutation. A local draft SHALL use the observed conversation identity only for persistence; verification of that same identity SHALL retain it and another identity SHALL have a separate draft. Other disabled composers SHALL remain disabled.

#### Scenario: Open the keyboard over read-only historical Chat
- **WHEN** the reader opens the compact or full-screen input for historical Chat
- **THEN** the local text field is editable and its pending-association reason is visible
- **AND** Return or a previously captured send callback cannot upload, send or clear the local draft

### Requirement: Diff identifies the worktree and starts with a collapsed directory tree
The shared phone/iPad Diff SHALL show the supplied worktree identity, branch and HEAD comparison context with file and loaded-line addition/deletion totals. Directories, files and hunks SHALL start collapsed with explicit disclosure and Collapse all. Untracked names SHALL NOT count as added code, and truncated payload counts SHALL be labelled partial. A clean worktree SHALL retain context without displaying metadata as code. Original source, line numbers, complete-file reading, Unicode-safe wrapping and virtualized rows SHALL remain available.

#### Scenario: Review a linked worktree from a nested pane directory
- **WHEN** the reader opens Diff for a pane whose directory is inside a linked worktree
- **THEN** the heading identifies that actual worktree and branch, and directory rows summarize its loaded changes
- **AND** explicit directory, file and hunk disclosures reveal the original patch while Collapse all hides them again

### Requirement: Pending history retains scoped Live inspection
Last-known history SHALL retain the authorized current-pane Live disclosure while conversation input remains restricted. Expanded output SHALL identify its current pane and unconfirmed history association. Explicit desktop-only readers, native sources and missing panes SHALL NOT disclose terminal output. Detail and HQ SHALL immediately retire captures from a different API client or pane and reject late old-scope responses.

#### Scenario: History is read-only but the pane is readable
- **WHEN** a working pane has last-known history and an authorized screen read
- **THEN** Live opens and closes with a source caption, retaining the existing bounded output
- **AND** conversation sends, keys and uploads remain restricted

#### Scenario: The pane or API client changes
- **WHEN** a screen from the previous client or pane is cached or arrives late
- **THEN** it is absent from the new Live preview until the current scope supplies its own screen

### Requirement: Chat Live terminal height can be adjusted

An expanded Live terminal with captured output SHALL expose an adjustable grip in the same compact header as its status and close action. Upward and downward drags SHALL change the height of a bottom-anchored layer within the available Chat viewport. The grip SHALL also support accessible increase and decrease actions. The preview SHALL preserve the newest captured line and show more captured lines as height increases. The selected height SHALL follow the same conversation scope as the disclosure. At any height, the reader SHALL be able to scroll through the latest 1,000 available capture lines. Browsing earlier output SHALL hold that capture until the reader returns to the tail, the measured viewport fits the entire held capture, or the reader reopens Live.

#### Scenario: Find Live in a working conversation

- **WHEN** the reader can inspect the pane and Live is collapsed
- **THEN** a single outlined disclosure highlights the Live action beside the existing working label in either appearance and offers at least a 48-point touch target

#### Scenario: Transcript and status refresh while Live is open
- **WHEN** the same readable pane receives new conversation text or moves to waiting or idle
- **THEN** the expanded Live panel stays mounted at its selected height and displays the current status. HQ and Detail retain authorized rows during transient read failures. A pane access rejection or missing pane clears the captured rows and their scroll view. The empty view distinguishes denied access, a missing pane and a successful read with no output. A new observed session or home on the same pane starts folded at its default height. Observation confidence updates preserve the current reader. If the observation disappears before the binding is confirmed, HQ and Detail conceal the expanded reader until the new source is known. Confirmation of the same session restores the same viewport, selected height and reading position.
- **AND** closing it while idle leaves it closed when work resumes

#### Scenario: Resize the working preview
- **WHEN** a reader drags the grip upward or activates its increase action
- **THEN** the preview shows more of the existing terminal output while keeping the latest line visible
- **AND** the expanded layer covers the conversation while its scroll position and layout stay in place
- **AND** the conversation composer and terminal input scope remain independent of the resize
- **AND** reducing available space temporarily clamps the preview while retaining the selected height

### Requirement: Local Markdown links open conversation previews

The mobile conversation reader SHALL recognize an angle-delimited inline Markdown link destination, including paths with spaces, Unicode and parentheses. Markdown escapes and character references in file destinations SHALL be interpreted once before resolving the file. Bare paths with literal angle characters after their first character SHALL remain supported. Supported local destinations SHALL use the existing scoped file preview. Code spans and rejected destinations SHALL remain inert. External web and mail links SHALL decode only semicolon-terminated character references and SHALL require a recognized protocol after that decoding. A malformed external protocol SHALL produce neither a web link nor a local preview.

#### Scenario: Open an HTML report with spaces in its filename

- **WHEN** an inline link points to a local HTML report with its destination enclosed in angle brackets
- **THEN** tapping the link requests preview for the original filename without the Markdown delimiters

### Requirement: Recorded attachment messages replace temporary echoes atomically

HQ and ordinary session Chat SHALL compare dual image representations using complete equal ordered path/link inventories, preserving human prose and actual attachment multiplicity. A newly recorded matching prompt SHALL replace its temporary echo in the same committed UI render. This SHALL NOT confirm a new send using an older identical occurrence, change delivery/target authority, or automatically resend.

#### Scenario: One attachment has both its path and generated link in history
- **GIVEN** a pending message contains text and an image path
- **WHEN** a new transcript occurrence contains that same text and path plus a generated image link for the same attachment
- **THEN** the UI shows the recorded message once with no pending confirmation row, including the first committed render and a late delivery receipt
- **AND** different paths, order, repeated-file count, prose, or only an old occurrence do not acknowledge this send

### Requirement: Conversations inherit App Appearance
Phone and iPad Chat, HQ and shared reading controls SHALL use the existing persisted App Appearance preference (System, Light, Dark). System SHALL follow device changes; explicit choices SHALL override them. Updating the preference SHALL recolor the mounted conversation and nested readers without replacing messages or resetting conversation state. Terminal output SHALL retain its host/terminal palette. No separate Chat preference SHALL be required.

#### Scenario: Appearance changes in an open conversation
- **WHEN** the user selects Light or Dark in App Settings, or changes device appearance while System is selected
- **THEN** Chat, markdown/code, activity details and participant controls use matching foreground/background colors while the mounted conversation and disclosures remain intact
- **AND** Terminal and expanded Live terminal output retain their terminal palette

### Requirement: Quiet ingress feedback without message movement
Successful send acknowledgements SHALL appear only as a compact accessible check in the existing user-avatar footprint for at most 2.5 seconds. Transcript confirmation SHALL remove the mark immediately. Sending and queued states SHALL remain distinguishable and SHALL NOT be timed out into success. Recorded messages SHALL NOT retain an ingress status line. Hiding a mark SHALL NOT remove the optimistic message, mutate delivery state or trigger resending.

#### Scenario: Transcript confirms a locally sent message
- **WHEN** the new matching source record replaces the optimistic presentation
- **THEN** the same user row and bubble remain mounted with unchanged dimensions and no persistent Received label
- **AND** an older identical prompt or late receipt cannot acknowledge another send or restore its status line

#### Scenario: Return to an unconfirmed successful send
- **WHEN** the user leaves and returns before or after the successful send's original display deadline
- **THEN** the same send uses only its remaining lifetime and never starts a new success indicator window
- **AND** queued/sending states retain their own meaning, while a new send has an independent lifetime and transcript confirmation removes the indicator immediately

### Requirement: Photo batches stage together and remain individually editable

The shared phone/iPad Composer SHALL permit multiple photos in the system library picker. One valid photo SHALL retain editor-first behavior; multiple valid photos SHALL stage together in picker order without sequential editors. Each staged image SHALL remain individually editable in place. Cancellation SHALL preserve existing text and staged images, and a late picker response after unmount SHALL be ignored. Selection SHALL never upload or send.

#### Scenario: Select several photos and edit one

- **WHEN** the user selects multiple photos, then opens and finishes the second thumbnail's editor
- **THEN** all valid photos stage in picker order without an automatic editor queue, and only the second image is replaced
- **AND** no upload or message occurs until an authorized explicit Send

#### Scenario: The library disappears before photo reading finishes

- **WHEN** a native photo selection is still reading after the picker dismisses
- **THEN** the composer shows Reading photos and blocks Send, Return, captured send callbacks and a second photo request until that read settles
- **AND** cancellation, errors and completion release the guard without discarding the caption or existing attachments, uploading or submitting automatically
- **AND** a successful explicit send clears only its captured attachment IDs; later returned attachments remain staged

### Requirement: Upload feedback distinguishes measured transfer from saving

During staged attachment upload, the shared Composer SHALL show one compact status row with the active filename and batch position. Preparing, uploading and server processing SHALL be distinguishable. A progress bar MAY interpolate smoothly toward the measured fraction but SHALL NOT invent transfer progress or completion, and SHALL honor Reduce Motion. Unknown totals SHALL remain indeterminate. Body completion SHALL mean processing, not a successful save; only a valid successful response SHALL complete a file. Settled transports SHALL ignore late progress events. Failure SHALL preserve the caption and all staged attachments without automatic submission. Existing input, target and send guards SHALL remain.

#### Scenario: File transferred but server has not saved it

- **WHEN** upload bytes finish and the server response is pending
- **THEN** the row shows Saving instead of a successful 100% label, and no message is submitted
- **AND** if the response fails, every staged attachment and the caption remain for an explicit retry

### Requirement: Send recovery distinguishes unavailable input from a verified question

The shared Detail and HQ recovery row SHALL describe the last failed send without inferring a current question from generic waiting text. Only the known native question code SHALL identify a reply requirement. HTTP 401/403 SHALL retain their authority-specific recovery regardless of a body code. The row SHALL use a compact neutral surface with readable text and 44pt actions. History-only views SHALL offer draft editing without a send retry.

#### Scenario: Unknown native input state was called a question by an older server

- **WHEN** a send is refused with legacy generic asking text or an unavailable-input code
- **THEN** the row gives a neutral explanation and an explicit Retry, without claiming the session currently needs an answer
- **AND** no dispatch, identity, draft or permission guard is bypassed and no automatic retry occurs

#### Scenario: The user retries or edits the held message

- **WHEN** an explicit retry starts
- **THEN** the row remains mounted with busy and disabled actions until the real response, and the original send ID is reused
- **AND** duplicate captured actions and callbacks after client/conversation change or unmount cannot replay a send or alter another scope
- **WHEN** the user chooses Edit
- **THEN** the old notice clears, the composer opens with the held text appended to any newer text, and staged attachments remain

#### Scenario: Authority refusal arrives after the user starts a new draft

- **WHEN** a 401 or 403 arrives after the user types newer text or stages new attachments
- **THEN** the held message is restored once alongside the newer text without replacing it or the attachments
- **AND** Edit focuses the restored draft without appending it a second time, while pairing and retry restrictions remain unchanged

### Requirement: Shared three-pane App loading feedback

App-owned indeterminate loading views on phone and tablet SHALL share the gtmux pane-grid engine across page placeholders, inline/modal reads, buttons and pending-receipt indicators. The pane geometry SHALL remain fixed while a brand-cyan highlight cycles smoothly through all three panes. Whole-logo flashing and physical rotation SHALL NOT be used. Inverse button contexts MAY use a contrasting highlight. Existing sizes, outer styles, labels and reader/receipt footprints SHALL remain compatible.

The cycle SHALL use native-driven opacity, remain static until Reduce Motion is known to be disabled, pause outside the foreground, and release animation/listeners on unmount. A live accessibility change SHALL win over an older preference query. Decorative panes SHALL NOT announce every frame. Determinate upload progress, send/queue/receipt lifetimes, readiness and actual request outcomes SHALL NOT be controlled by the animation. Static brand artwork, OS launch and native pull-to-refresh gestures retain their platform ownership.

#### Scenario: A pending App view uses the shared pane cycle
- **WHEN** a page, modal, button or inline status is genuinely loading
- **THEN** its fixed logo footprint shows the same three-pane highlight cycle
- **AND** completion removes the pending indication without adding a minimum delay or inventing progress

#### Scenario: Motion is reduced or the App leaves the foreground
- **WHEN** Reduce Motion is enabled, remains unknown, or the App is inactive/backgrounded
- **THEN** no loading loop runs and the mark retains a static brand state
- **AND** unmount removes observers and cancels animation

### Requirement: Notification reconciliation coalesces intent and bounds retries

App notification registration and unregistration SHALL coalesce unchanged in-flight intent and retain successful current intent for 30 minutes. Display-only Mac edits and repeated foreground events SHALL NOT replay it. Subscription, token, credential or reported-address changes SHALL become eligible immediately while retaining the actual per-Mac write barrier. Failed automatic attempts SHALL back off from 30 seconds to 5 minutes, use one foreground-only timer and remain pending. Backgrounding and unmount SHALL stop retry timers; stale completions SHALL NOT replace current state. A verified successful route MAY be preferred only while it remains reported by the same pairing. Guest and unknown-token restrictions SHALL remain. An explicit owner retry MAY bypass cooldown for that target and SHALL expose actual busy feedback without resizing its row. Registration-route failure SHALL NOT be described as proof of APNs delivery failure.

#### Scenario: A list edit follows a successful subscription

- **WHEN** the same Mac is renamed or the app returns to the foreground before refresh is due
- **THEN** the current subscription is retained without another write or busy flicker

#### Scenario: An unreachable Mac is explicitly retried

- **WHEN** its owner chooses Retry notification sync in More
- **THEN** only that target bypasses cooldown; it shows syncing on its existing status line and the action is disabled while pending transport work settles

### Requirement: Reading feedback prioritizes the next useful action

App read failures SHALL show a concise neutral explanation and one primary Retry action, with optional lower-emphasis navigation. The existing parent SHALL retain scope and request ownership; retry SHALL visibly show busy and disable duplicate interaction. Actions SHALL retain 44 point targets and use the resolved Appearance. Existing messages and raw evidence SHALL remain available. Technical association/session-log explanations SHALL NOT replace the user-facing read outcome.

#### Scenario: A cached conversation fails to refresh

- **WHEN** the current read fails and messages are already visible
- **THEN** the messages remain readable with a compact update-failure message, Retry and an optional Terminal action

### Requirement: Legacy tool records retain readable and exact evidence

The shared tool reader SHALL use its existing conservative activity classification when an operation is missing. Explicit operation SHALL win. A recognized complete command SHALL be shown directly with readable terminal output, while original input, complete copies and opaque numeric text remain exact. This display interpretation SHALL NOT execute a command, infer success or reinterpret arbitrary tool data as shell input.

#### Scenario: An old exec record has no operation field

- **WHEN** a complete recorded argv and terminal result are available
- **THEN** the reader shows the command and readable output first, without duplicate single-command outline/tabs, and retains exact original input and raw view

### Requirement: Legible and identifiable shared controls
Normal secondary reading text SHALL meet 4.5:1 against its actual opaque App surface
in light and dark themes, including selected and waiting backgrounds. Disabled or
decorative tokens SHALL remain separate. Composer add, expand, send and attachment
remove actions SHALL have independent targets at least44pt, without overlapping image
edit. Global color scheme SHALL be discoverable in Appearance outside Terminal.
Settings switches SHALL expose their own label, checked/disabled state and disabled
reason. Session rows SHALL identify session, agent, status, location/time and destination.

#### Scenario: Read and operate shared controls without relying on sight
- **WHEN** the user reaches notification switches or two same-named sessions
- **THEN** each actionable control has a distinct contextual name and current state
- **AND** setting labels are not duplicated as unrelated accessibility children
- **AND** actual VoiceOver/TalkBack and native large-type acceptance remain separately recorded

### Requirement: Terminal scrollback retention while reading

The human Terminal viewer SHALL request up to 2,000 lines of pane scrollback even during alternate-screen sessions while keeping the native renderer's 1,000-line safety bound. While the reader is scrolled above the live tail, the native terminal SHALL hold the frozen frame until the reader returns to the bottom instead of snapping back on a timer.

#### Scenario: Reader scrolls up in an active terminal
- **WHEN** the user scrolls above the live bottom of a streaming terminal pane (including up to 2,000 lines of captured scrollback rendered within the 1,000-line native bound)
- **THEN** the view stays frozen on the user's history instead of snapping back on a short timer
- **AND** scrolling back to the bottom immediately flushes the latest snapshot and resumes live follow

### Requirement: Amber cached-list freshness notice and bounded manual retry

When a session-list refresh fails or times out while same-client sessions remain cached, the app SHALL display an amber freshness notice with Retry kept available during background reads. An explicit pull or Retry SHALL show busy loader feedback and settle when its requested read completes or 15 seconds from the tap expires without cancelling shared background reads, while transport and access failures keep their red tint and permission boundaries.

#### Scenario: Cached session list fails to refresh
- **WHEN** a session-list read fails or times out while a prior same-client snapshot is displayed
- **THEN** cached sessions remain visible under an amber **Session list is out of date** / **Saved sessions · updated …** banner with Retry available
- **AND** tapping Retry shows **Updating session list…** with the shared brand loader for at most 15 seconds for that tap token (even if queued behind a background read) without cancelling shared background or trailing refreshes

### Requirement: Per-thumbnail attachment upload status and guarded manual retry

Staged composer attachments SHALL display upload state directly on each 72pt thumbnail without a 0% overlay or separate progress row. A failed upload SHALL expose an explicit **Retry sending** action through the guarded send path that retains caption and staged attachments, respects send availability, and never auto-retries. Upload completion SHALL reject empty or whitespace-only saved paths.

#### Scenario: Attachment upload fails and the user retries explicitly
- **WHEN** a staged 72pt thumbnail (showing queued clock, indeterminate brand loader, or determinate ring) fails upload and the user taps **Retry sending**
- **THEN** retry runs through the guarded send path keeping the existing caption and staged attachments without automatic background retries
- **AND** if sending is currently unavailable, the retry respects that send guard

#### Scenario: Upload response returns a blank saved path
- **WHEN** an attachment upload response contains an empty or whitespace-only saved path
- **THEN** the client rejects the upload result as an error instead of staging or sending an invalid attachment path

### Requirement: Bounded native Live scrollback layers
Mobile expanded Live terminal scrollback SHALL partition its up-to-1,000 captured lines into vertical `Text` chunks of at most 32 rows inside a column container, and SHALL wrap lines exceeding 320 terminal cells while keeping narrower rows unwrapped for horizontal scrolling, so each native text layer stays within GPU texture limits.

#### Scenario: Pane capture exceeds single-texture height on Retina displays
- **WHEN** a reader expands Live on a pane with 1,000 captured lines on a `@3x` phone or `@2x` tablet
- **THEN** the scrollback renders in stacked chunks of at most 32 rows without exceeding native backing-store limits
- **AND** wide terminal lines up to 320 cells scroll horizontally while pathological wider lines wrap without losing ANSI styling

### Requirement: Foreground-gated polling cadences and bounded SSE retries
Mobile screens SHALL gate periodic reads on navigation focus and `AppState === 'active'` with `AbortSignal`. `HQConsoleView` SHALL poll resources at 30s and activity at 6s (skipping hidden feeds in `workspaceMode`), while `HQWorkspaceView` pauses periodic polling on the console. `AgentsProvider` SHALL close errored SSE streams before backoff, cap consecutive `401`/`403` retries at two, keep SSE open on `inactive`, and throttle owner `share` reads.

#### Scenario: Backgrounded or unauthorized mobile session
- **WHEN** a screen loses focus, enters `background`, or receives two consecutive `401`/`403` SSE responses
- **THEN** unfocused/backgrounded pollers and errored SSE streams stop immediately, `inactive` keeps SSE open, and confirmed `401`/`403` retries halt

### Requirement: Cross-platform mobile prompts, screen-reader focus, and responsive modal layout

Mobile text prompts SHALL use a cross-platform modal input rather than iOS-only `Alert.prompt`. Modal sheets SHALL NOT wrap interactive children in an accessible touch-stopper that collapses VoiceOver/TalkBack focus, icon controls SHALL carry localized `accessibilityLabel`s, full-screen modals and iPad `UsageSheet` heatmaps SHALL fit within safe areas and sheet bounds, and `openDiff`, `onOpenTaskPane`, and readable external push taps SHALL navigate to their targets.

#### Scenario: Naming a new share link or renaming a server on Android

- **WHEN** an Android owner taps `New link…` in server management or `Rename` in a server menu
- **THEN** a modal text input sheet opens, accepts the label, and submits or cancels cleanly on Android and iOS alike

#### Scenario: Navigating an attachment or share sheet with a screen reader

- **WHEN** VoiceOver or TalkBack is active while `AttachSheet`, `ShareDeliverySheet`, or the `HQDisc` explainer sheet is open
- **THEN** each inner action button is individually focusable with a localized `accessibilityLabel` instead of collapsing into a single container element

### Requirement: Selectable agent scope, tailored limit cards, and comparative usage analysis

`UsageSheet` on phone and iPad SHALL let users filter and persist which agents are shown, render tailored limit cards (quota windows with headroom and reset pace, exact balances, and session context capacity), and present a comparative analysis view with share bars, lens switching, and factual insights.

#### Scenario: Selecting agents scopes limits, charts, comparison, and sessions

- **WHEN** the user toggles visible agents or selects agent filter chips in `UsageSheet`
- **THEN** limits, output charts, comparative rows, and sessions update to the chosen agents and persist visibility preferences locally

#### Scenario: Heterogeneous limits and comparative insights stay factual

- **WHEN** `UsageSheet` renders agents with quota windows, wallet balances, and context-only telemetry
- **THEN** each agent displays its native limit unit and reset/pace context without inventing prices or quota percentages, alongside comparative share and pace insights

### Requirement: iPad regular shell preserves navigation, non-overlapping chrome, responsive density, and keyboard control

On iPad regular canvases, `SplitShell` SHALL render its collapsed-sidebar toggle in-flow inside main-pane headers (`44×44`), select native sessions by `sameAgent`, and sync navigation across `compact ↔ regular` transitions. Modals SHALL stay centered and bounded, `PaneBrowserView` and `KnowledgeSheet` SHALL size columns by measured width, and hardware shortcuts (`⌘K`, `⌘⏎`, `Esc`, `⌘=`/`-`, `⌘⇧N`, `⌘,`) and pointer hover SHALL work consistently.

#### Scenario: Collapsed sidebar toggle sits in-flow and never overlaps HQ or Detail header controls

- **WHEN** the iPad sidebar is hidden while viewing HQ Console, HQ Overview, Detail, All panes, or an external conversation
- **THEN** the `44×44` show-sidebar button renders inside the view's header row rather than floating over the back button, avatar, or title

#### Scenario: Multitasking width transitions preserve the active session across compact and regular shells

- **WHEN** an iPad window resizes from `compact` to `regular` while on `Detail`, `HQ`, or `Panes`, or from `regular` to `compact` while a session is selected in `SplitShell`
- **THEN** the navigation stack transitions cleanly so the active session stays visible in `SplitShell` on `regular` and as a pushed screen on `compact`

#### Scenario: KnowledgeSheet on iPad allows returning from topics and highlights the active entry

- **WHEN** a user opens a topic in `KnowledgeSheet` on iPad and selects an entry
- **THEN** the left column retains its back button to the full index, shows the topic title, and marks the active entry row as selected

#### Scenario: Selecting a second native session in iPad SplitShell opens that exact session

- **WHEN** two or more native/desktop sessions with empty `pane_id` appear in the iPad sidebar and the user selects the second one
- **THEN** `SplitShell` resolves the live agent using `sameAgent` and displays the second session rather than jumping back to the first

### Requirement: Consistent Mobile display persistence, external header controls, and scoped history clear

Mobile `DetailScreen` SHALL persist terminal line-wrap layout (`fit` vs `original`) across sessions, adapt fullscreen Chat controls to the active light/dark palette, align iPad Chat `JumpToBottom` with the reading column, and expose Diff for non-native tmux panes even on detached HEAD. `DesktopConversationView` SHALL expose `SessionDisplayMenu` and fullscreen toggle, and `HistoryModal` clear SHALL distinguish current-session clear from clearing all projects.

#### Scenario: Terminal layout persists and external conversations offer display settings

- **WHEN** a user switches terminal layout to Original width and reopens a pane, or opens a readable external conversation
- **THEN** the saved terminal layout is restored and `DesktopConversationView` provides the display size menu and fullscreen control

#### Scenario: Scoped input history clear avoids silent cross-project wipe

- **WHEN** a user taps Clear inside `HistoryModal`
- **THEN** the confirmation explicitly separates clearing the current session scope from clearing all projects

### Requirement: Single-window iOS scene lifecycle with buffered notification and link handoff
The iOS app SHALL adopt the single-window `UIWindowScene` lifecycle via `SceneDelegate` while keeping the React Native factory on `AppDelegate`. Cold and warm notification responses and scene links SHALL be buffered until JavaScript acknowledges them, UIKit quick-reply completions SHALL wait for asynchronous send settlement with a bounded fallback timeout, and live root layout metrics SHALL drive shared viewport sizing across iPhone and iPad.

#### Scenario: Background quick reply arrives before a visual scene connects
- **WHEN** a notification quick-reply action arrives while no visual `UIWindowScene` is attached
- **THEN** `AppDelegate` starts the headless React root, buffers the response with its completion callback, and JavaScript drains and acknowledges it after the reply finishes without blocking on safe-area insets

#### Scenario: Cross-server notification tap supersedes an earlier switch
- **WHEN** a user taps a notification for server B while a switch to server A is still settling
- **THEN** generation-checked intent ownership discards the superseded server A intent and opens the target pane only after server B is active and navigation is ready

#### Scenario: Scene link arrives while attaching a headless bridge or in warm state
- **WHEN** a `gtmux://usage` link arrives through `SceneDelegate`
- **THEN** `SceneLinkBuffer` retains the link until `UsageWidgetBridge` drains and acknowledges it, and guest or demo connections consume the initial link without reopening it on a later owner session

### Requirement: Mounted adaptive SplitShell preserves reader state across size-class transitions
`SplitShell` SHALL keep the selected workspace reader (`DetailView`, `HQView`, or `PaneBrowserView`) and `RadarPanel` mounted across `compact ↔ regular` window resizes so folding, unfolding, or resizing never drops composer drafts, scroll position, Diff, or Trace state, while preserving horizontal safe-area insets on screens and modals.

The compact reader SHALL reserve back navigation for a single touch starting at the left edge and SHALL NOT interrupt a photo annotation.

#### Scenario: Folding and unfolding preserves mounted reader state
- **WHEN** a user opens a session in `SplitShell`, edits draft state, expands from compact to regular, and folds back to compact
- **THEN** the mounted `DetailView` instance and its state remain intact without remounting, and returning to the compact list or pressing hardware back works cleanly

### Requirement: Isolated foldable hinge bridge and posture classifier
The iOS app SHALL expose an isolated `GtmuxHinge` native module that compiles cleanly across iOS 26.x and iOS 27.1+ SDKs and observes `UIHingeInteraction` when available, and JS SHALL classify foldable postures (`none`, `closed`, `flat-landscape`, `flat-portrait`, `tabletop`) and crease geometry inside `mobileapp/src/duo/` without altering ordinary phone or iPad behavior when no hinge is present.

#### Scenario: Ordinary non-hinge device reports posture none
- **WHEN** `GtmuxHinge` is absent or reports `available: false`
- **THEN** `useDevicePosture()` returns `kind: 'none'` and `isFoldable: false`, leaving ordinary phone, iPad, and Android layouts completely unchanged

#### Scenario: Foldable hinge states map to accurate crease geometry
- **WHEN** a foldable device reports `closed`, `fullyOpen` (landscape or portrait), or `partiallyOpen`
- **THEN** `classifyPosture()` returns the corresponding posture (`closed`, `flat-landscape`, `flat-portrait`, or `tabletop`) along with the physical crease axis, offset, pane dimensions, and safe gutter size

### Requirement: Crease-aligned dual-screen workbench on unfolded iPhone Duo
When a foldable device is in `flat-landscape` posture, `SplitShell` SHALL align its sidebar/reader seam with the physical center crease using a safe crease gutter, and `DetailView` SHALL offer an isolated `Dual` / `双屏` toggle that renders the existing Chat and Terminal views simultaneously on the left and right halves across the crease without duplicating polling or altering non-foldable devices.

#### Scenario: Ordinary non-foldable device renders zero Duo chrome
- **WHEN** `posture.kind === 'none'` (ordinary iPhone, iPad, or Android)
- **THEN** `SplitShell` uses the standard `sidebarWidth(width)` with no crease gutter and `DetailView` renders neither the Duo toggle nor any Duo layout wrapper

#### Scenario: Unfolded flat-landscape Duo aligns split to crease and supports live Chat+Terminal dual-screen mode
- **WHEN** `posture.kind === 'flat-landscape'` (e.g. `951×669 pt`)
- **THEN** `SplitShell` aligns the sidebar width to `posture.primarySize` with a `posture.gutterSize` crease gutter, and enabling the `Dual` / `双屏` toggle hides the sidebar and displays live Chat on the left screen and live Terminal on the right screen across the crease

### Requirement: Half-folded tabletop flex layout on partially open iPhone Duo
When a foldable device enters `tabletop` posture (`UIHingeStatusPartiallyOpen`), `DetailView` SHALL automatically arrange the session across the horizontal hinge crease with unobstructed live session output on the top half and an ergonomic control deck (quick terminal keys, waiting approval card, failure recovery, and composer) on the bottom half.

#### Scenario: Half-folded tabletop posture splits display and control deck across the horizontal fold
- **WHEN** `posture.kind === 'tabletop'` and the session is not fullscreen
- **THEN** `DuoTabletopLayout` sizes the top display to `posture.primarySize`, inserts a `posture.gutterSize` crease bar, and places quick terminal keys (`Esc`, `Ctrl+C`, `Tab`, `↑`, `↓`, `⏎`) together with the existing composer and approval controls on the bottom half

### Requirement: Mobile Situation Board Search, Live Pane Jump, Refresh, and Reading Layout
The mobile `BoardSheet` MUST support in-board search across decisions, sections, and `###` entries; one-tap jumping to live panes referenced on the board; pull-to-refresh; safe-area and centered wide-canvas layout with Escape dismissal; sub-entry counts with section expand/collapse controls; and readable accent links wired for document and localhost previews.

#### Scenario: Searching filters decisions, sections, and entries while preserving prior open state
- **WHEN** the user types a search query into `hq-board-search`
- **THEN** only matching decision items, sections, and `###` entries are shown and auto-expanded
- **AND** clearing the query restores the full board with the user's previous expansion state intact

#### Scenario: Live panes referenced on the board offer one-tap session jumping
- **WHEN** `BoardSheet` receives `agents` and `onOpenPane` and the board mentions live panes such as `%12` or `%7`
- **THEN** live pane chips appear sorted with `waiting` panes first, and tapping a chip or the `"Open %N ›"` button inside an expanded table row invokes `onOpenPane` with that pane ID

#### Scenario: Multi-entry section offers expand-all and collapse-all controls without bloating initial render
- **WHEN** the user opens a section containing multiple `###` entries
- **THEN** entries start collapsed with countable badges, and an inline Expand all / Collapse all toggle expands or collapses all entries in that section

#### Scenario: Board links use high-contrast reading link color and support file/localhost previews
- **WHEN** `BoardSheet` renders Markdown links or loopback URLs with `openFile` / `openPreview` provided
- **THEN** links render in the theme's reading link color and invoke the corresponding preview handler on press

### Requirement: HQ Waiting Interaction Card and On-Demand Live Terminal Recovery
The mobile app MUST allow paired users to answer waiting HQ prompts directly inside `HQScreen`, inspect HQ's live tmux terminal screen with interactive recovery keys on demand, and jump directly to the live terminal screen from `SendFailedBar` whenever a send is refused due to screen state (`draft`, `asking`, `unavailable`, or `unconfirmed`).

#### Scenario: Waiting HQ prompt or survey can be answered in one tap
- **WHEN** HQ's status is `waiting` with replyable options (including digit `0`, such as `[0] Skip`)
- **THEN** `HQScreen` renders `SessionInteractionCard` with the prompt options and dispatches the chosen digit key (`0..9`) on tap

#### Scenario: User can inspect and recover HQ terminal on demand or from a send refusal
- **WHEN** a user opens `SessionToolsMenu` in `HQScreen` or taps `Terminal` (`查看终端`) on `SendFailedBar` after a `draft-present` or screen-state send refusal
- **THEN** the app opens `LiveTerminalModal` showing live colored pane output and interactive recovery keys (`Esc`, `Ctrl+U`, `Ctrl+C`, `0`, `↑`, `↓`, `Enter`, `q`)
- **AND** tapping `Terminal` (`查看终端`) on `SendFailedBar` in `DetailScreen` switches directly to Terminal mode

### Requirement: Mobile pairing adopts server-reported display name while preserving local aliases

When redeeming a v2 pairing QR, pair URL, or share code via `POST /api/enroll`, the mobile app SHALL use a non-empty `serverName` from the enrollment response as the server's default display name (falling back to any QR `name` or URL host label on older servers) while preserving any custom local alias previously set by the user on that phone.

#### Scenario: Direct pairing adopts serverName instead of tunnel host label

- **WHEN** the user scans a Direct v2 pairing QR or opens `https://tunnel.ccy.dev/p59948/#c=<code>` for a server reporting `serverName: "bwh"`
- **THEN** the newly saved server displays `"bwh"` rather than `"tunnel"`, and re-pairing an already renamed server keeps the user's custom local alias while updating its underlying `macName`

### Requirement: Mobile Settings cards respect safe-area insets and surface Live Activity and system notification guidance
Phone and iPad Settings screens SHALL inset grouped cards horizontally, honor bottom and horizontal safe areas, remove dangling dividers on trailing rows, theme switches consistently, and expose iOS Live Activity status or Android notification-settings deep-linking alongside a clear warning when both notification alert kinds are disabled while master push is enabled.

#### Scenario: Android denied notification permission provides system-settings escape hatch
- **WHEN** Android reports `permission-denied` for push notifications in `SettingsScreen`
- **THEN** tapping the system-settings action calls `Linking.openSettings()` so the user can grant notification permission directly

#### Scenario: Master push enabled with both alert kinds disabled warns the user
- **WHEN** `pushEnabled` is true and both `pushKinds.waiting` and `pushKinds.done` are false
- **THEN** `SettingsScreen` displays an explicit warning subtitle explaining that notifications and Live Activity are paused

### Requirement: Touch-friendly Commands and Skills palette with multi-skill chips
The mobile, iPad, and Web session composers SHALL provide a Commands and Skills picker triggered by a `/` button or leading `/` and `$` input, confirming destructive commands such as `/exit` and attaching chosen skills as removable chips. Typing a single-token `/<query>` or `$<query>` without whitespace SHALL open an inline filtered autocomplete popover directly above the input with a footer link to the full palette.

#### Scenario: Selecting a skill attaches a removable chip without premature send
- **WHEN** a user selects one or more skills from the palette or inline autocomplete popover
- **THEN** each skill appears as a removable chip above the composer and the triggering `/query` or `$query` text is cleared so the user can enter task text and submit them together via `POST /api/command`

#### Scenario: Terminal mode sends slash inputs in terminal mode
- **WHEN** a user submits input while viewing the Live/Terminal tab
- **THEN** the client includes `mode: "terminal"` so single-line slash commands execute as terminal commands

#### Scenario: Long skill and command descriptions expand in place before selection
- **WHEN** a skill or custom command in the Mobile, iPad, or Web palette has a multi-line description exceeding the collapsed preview
- **THEN** the item provides an inline expand/collapse toggle that reveals the full description without selecting the item or closing the palette

#### Scenario: Typing a slash or dollar query filters candidates inline and applies with keyboard or tap
- **WHEN** a user types `/`, `/com`, `$`, or `$open` as a single token in the Web, iPhone, or iPad composer
- **THEN** matching commands and skills (for `/`) or skills (for `$`) appear in an inline popover directly above the input, loading the pane catalog on demand if uncached
- **AND** on Web, `ArrowUp`/`ArrowDown`, `Tab`/`Enter`, and `Escape` navigate, apply, and dismiss the popover, while typing whitespace or having zero catalog matches allows normal submission without interference
- **AND** selecting a destructive command (`requires_confirm`) still requires explicit confirmation before execution, and the footer action opens the full palette pre-filled with the current query

### Requirement: Mobile Situation Board presents a live-correlated executive briefing without empty-state flashes
The Mobile Situation Board (`BoardSheet`) SHALL preserve preloaded board data with explicit loading, error, and Retry states, render the structured executive briefing (KPI strip, freshness indicator, WCAG-AA lifted Decisions with inline accept/reply actions, priority-grouped live pane cards, chronological handoff timeline, standing context, and Raw toggle), and filter/auto-expand matching pane cards and handoff entries during search.

#### Scenario: Closed Situation Board isolates background board polls and normalizes nullable structured arrays
- **WHEN** `Talk to HQ` preloads `GET /api/hq/board` while `BoardSheet` is closed (`visible === false`), including payloads from older servers where `structured` array fields or `handoffs[].entries` are `null`
- **THEN** `BoardSheet` defers body tree rendering while closed without crashing `HQScreen`, and opening `BoardSheet` normalizes nullable array fields to `[]` and renders prose handoff subsections cleanly

#### Scenario: Opening Situation Board from HQ Overview never flashes empty and supports inline decision actions
- **WHEN** the user taps the Situation Board card from HQ Overview on iPhone, iPad, or Android
- **THEN** `BoardSheet` immediately renders the preloaded board (or an explicit loading indicator if uncached, or an error banner with Retry on fetch failure) instead of flashing `"No situation board notes yet"`
- **AND** pending decisions display inline Accept recommendation / Reply actions without truncating text inside a native alert dialog

#### Scenario: Searching inside Mobile Situation Board reveals matching panes and handoffs
- **WHEN** the user enters a search query matching text inside a pane's task/status or a handoff entry
- **THEN** `BoardSheet` filters to matching pane cards and handoff entries and expands matching details so results are immediately visible

#### Scenario: HQ Overview Board card cleanly separates board posture from machine resource alerts
- **WHEN** HQ Overview renders resource cards while the host has an amber or red resource warning
- **THEN** the Situation Board card summarizes board-specific posture (pending decisions, tracked/active fleet, freshness) without embedding unrelated local machine resource alerts inside the board card

### Requirement: The phone can change which route its Mac uses

For a paired Mac, the app SHALL list its available Direct routes with THIS DEVICE's measured
round trip (marking silent routes as unreachable) and let the user move the Mac. Before moving,
it SHALL warn that other paired devices briefly drop and reconnect, never-connected devices must
re-scan, and prior guest links stop working. After moving, it SHALL follow the Mac via its saved
addresses and show the landed route. Guest connections SHALL NOT show routes.

#### Scenario: A slow route, from where the user is

- **WHEN** the user opens the routes for their paired Mac
- **THEN** each route shows the round trip this phone measured, and the one in use is marked

#### Scenario: Moving from the phone

- **WHEN** the user picks another route and confirms
- **THEN** the Mac moves, this phone follows it to the new route on its own, and says which
  one it is on

#### Scenario: A guest connection

- **WHEN** the connection is a guest link
- **THEN** no route section appears

### Requirement: First-run Welcome Hero and returning Add Server entry

On first run (zero saved servers), the mobile app SHALL present a focused Welcome Hero
with a `Get Started` action, a discoverable `View demo` / `查看演示` button when demo
mode is offered, and quick Language/Appearance controls. Returning users opening "Add a
server" when servers are already saved SHALL land directly on `Connect to Host` (`choose`).

#### Scenario: First-run Welcome Hero vs returning Add Server

- **WHEN** pairing opens with zero saved servers
- **THEN** the app shows the Welcome Hero with `Get Started`, `View demo` / `查看演示`,
  and quick Language/Appearance controls
- **AND** when a returning user with saved servers opens "Add a server", the sheet starts
  directly at `Connect to Host` (`choose`)

### Requirement: Responsive progressive pairing sheet and Back unwinding

Steps `choose`, `qr`, and `manual` SHALL render in a bottom-docked rounded sheet on
portrait phones and a centered floating rounded card on iPad, wide, or compact landscape
viewports, using vector stroke icons (`>= 16px`). Back navigation and Android hardware
Back SHALL unwind an open setup guide first, then `qr`/`manual` to `choose`, then
`choose` to `welcome` (first run) or dismiss the modal.

#### Scenario: Progressive navigation and Back unwinding

- **WHEN** the user opens `qr` or `manual` from `choose` and expands the setup guide
- **THEN** pressing Back or Android hardware Back first collapses the guide, then returns
  to `choose`, then returns to `welcome` (first run) or closes the modal (returning)

### Requirement: Embedded QR scanner and contextual OS setup guide

The QR step SHALL embed a rounded camera viewfinder directly inside the sheet (offering
inline Settings and manual-entry recovery if camera access is denied) above a contextual
`Instructions for [macOS] [Linux]` setup guide whose expanded cards provide copyable
commands with copied feedback.

#### Scenario: Embedded QR scanner and contextual OS setup guide

- **WHEN** the user chooses `Pair via QR Code` and toggles `macOS` or `Linux`
- **THEN** the sheet renders the embedded rounded viewfinder and expands concise setup
  steps with 1-tap copyable commands and copied feedback

### Requirement: Smart manual host entry with pasted-link detection

The manual entry step SHALL auto-detect complete pasted owner pairing links and guest
share links, displaying a detected badge and hiding the Token input while a complete link
is present. It SHALL accept an optional custom display name, preserve field-specific empty
validation without network calls, and retain Keychain retry safety without re-redeeming
spent single-use codes.

#### Scenario: Smart manual entry with pasted link and optional custom name

- **WHEN** the user pastes a complete owner pairing link (`#c=…`) or guest share link
  (`#code=…`) into Server Address
- **THEN** the form shows a link-detected indicator, hides the separate Token field, and
  saves the optional custom display name when provided
- **AND** empty required fields still report field validation without contacting the
  network, and a Keychain save failure after redeeming a code offers `Retry saving`

### Requirement: Cross-device inline unread review markers, toggles, and Detail auto-clear

On iPhone, iPad, and Android, `RadarPanel` SHALL keep flagged sessions inside `Waiting`, `Errored`, `Working`, and `Idle` without a separate **Needs review** section. In owner mode, flagged **Idle** rows SHALL sort first by `review_at` descending with auto-dot vs `>= 14px` SVG bookmark badges, a **Clear all** button on the **Idle** header when unread items exist, `RowSheet` toggle, and `DetailScreen` toggle plus `auto_clear`. Guests SHALL see none.

#### Scenario: Mobile radar Needs review grouping, toggles, and auto-clear

- **WHEN** an owner opens the mobile app with flagged idle panes
- **THEN** flagged panes appear at the top of **Idle** (with no separate `needs_review` section) with inline unread/bookmark badges and a **Clear all** control on the **Idle** header
- **AND** guest connections never display unread badges or review-flag controls

### Requirement: Mobile composer follows docked keyboard changes
The conversation and HQ input SHALL follow changes in docked iOS keyboard overlap without restarting chrome animations on repeated visible frames.

#### Scenario: Input method changes height
- **WHEN** the keyboard shrinks while editing
- **THEN** the input follows the updated overlap and retains its compact bottom spacing

#### Scenario: Floating or hidden keyboard
- **WHEN** the keyboard no longer occupies the bottom edge
- **THEN** the reader reclaims the unused space and preserves safe-area clearance

### Requirement: Transcript table alignment
Mobile transcript tables SHALL use the same bounded widths across header and data rows.

#### Scenario: Short header and long values
- **WHEN** row text exceeds the width of its heading
- **THEN** the cell wraps within its column and the table remains horizontally scrollable

### Requirement: Keyboard state agrees across mobile controls
The iOS conversation and HQ header SHALL track docked keyboard visibility through frame changes.

#### Scenario: Keyboard moves away from the bottom
- **WHEN** an iPad keyboard floats while editing at the live edge
- **THEN** the header becomes available and the reader regains bottom space

#### Scenario: Equivalent frames repeat
- **WHEN** the same visibility is reported repeatedly
- **THEN** the header animation does not restart

### Requirement: Proportional usage comparisons
Mobile and menu bar agent comparisons SHALL sort and draw usage by measured values without a minimum percentage.

#### Scenario: Zero or small values
- **WHEN** a row has zero quota usage and other rows have small positive percentages
- **THEN** the zero row has no fill and lower percentages sort below higher ones

### Requirement: Reachable attachment choices
The mobile composer SHALL release input focus when opening the attachment menu, keep actions reachable under keyboard transitions, and preserve existing draft content.

#### Scenario: Tapping add during keyboard presentation
- **WHEN** the attachment chooser opens before keyboard dismissal finishes
- **THEN** its options remain scrollable and only the first selected action runs after dismissal

### Requirement: Conversation effort
Mobile Codex profiles with a model SHALL show the reported effort or an explicit unavailable value. Global defaults and other models MUST NOT supply missing effort.

#### Scenario: Conversation effort on a phone
- **WHEN** a Codex profile has no turn effort
- **THEN** the effort row indicates that no value was reported

### Requirement: Mobile speaker attribution
Phone and iPad SHALL distinguish incoming and outgoing messages by shape and position independent of color, preserving participant controls.

#### Scenario: Mobile speaker attribution on a phone
- **WHEN** a reply follows a prompt
- **THEN** the pointers face opposite avatars with a visible break between speakers

### Requirement: Scoped mobile send recovery

The system SHALL reconcile an uncertain send only with matching evidence.

#### Scenario: Scoped mobile send recovery under contention

- **WHEN** a status reply names another send, the pre-send screen is missing, or a different prompt shares a prefix
- **THEN** the recovery action remains available without automatic resend

### Requirement: Workspace input and refresh ordering

The system SHALL honor current user actions over stale asynchronous results.

#### Scenario: Workspace input and refresh ordering under contention

- **WHEN** a knowledge poll finishes after an explicit refresh or sidebar hydration finishes after a toggle
- **THEN** the latest explicit choice or refresh wins

### Requirement: Tabletop input serialization

The system SHALL route tabletop shortcuts through the terminal key controller.

#### Scenario: Tabletop input serialization under contention

- **WHEN** another key is pending or uncertain
- **THEN** the shortcut cannot send a second key

### Requirement: Searchable settings navigation
Settings SHALL provide local search across visible categories and setting names and use sidebar navigation where space allows. Existing routes and access restrictions SHALL be preserved.

#### Scenario: Locate a setting
- **WHEN** a person enters a setting name
- **THEN** show matching groups and their controls or a clear empty state and a way to restore navigation

#### Scenario: Adapt to the available window
- **WHEN** settings opens or the usable space changes
- **THEN** the active detail remains readable and controls remain accessible without horizontal scrolling

### Requirement: Stage a video from the mobile library
The shared mobile composer SHALL offer a localized Video action after Photo Library. It SHALL select one video per invocation, show the 30 MB limit and a cloud processing notice, and stage a removable file without opening image markup. The composer SHALL upload only on explicit Send, preserving captions and attachment order, and SHALL never imply that an agent can decode a movie.

#### Scenario: Attach a clip with existing photos
- **WHEN** the user selects a valid local video with a caption and photos staged
- **THEN** the clip joins the draft without uploading, and sending includes the saved paths in selection order after the caption
- **AND** a failed upload keeps the draft for explicit retry

#### Scenario: Invalid or cancelled selection
- **WHEN** selection is cancelled, the provider fails, the result is malformed or a known size exceeds 30,000,000 bytes
- **THEN** no clip is staged or uploaded and previous content survives
- **AND** cancellation is silent and other failures give localized guidance

#### Scenario: Library read outlives its sheet
- **WHEN** native selection is pending
- **THEN** the composer blocks repeated library reads and sending until the read finishes
- **AND** responses after unmount or switching to a different draft are discarded

#### Scenario: Two videos have the same name
- **WHEN** iOS returns separate clips with the same display name
- **THEN** the system copies have distinct local paths and retain their names for upload

### Requirement: One startup signal
The React Native startup view SHALL group the app identity and a localized progress label, announce one busy state, and leave immediately on readiness. On sufficiently tall screens it SHALL include an attributed excerpt from the existing bilingual Dune epigraph.

#### Scenario: Startup in portrait
- **WHEN** settings are restoring and the screen has room for supporting copy
- **THEN** one pane mark, the wordmark and progress appear above the attributed excerpt

#### Scenario: Compact startup
- **WHEN** available height is limited or the text size is large
- **THEN** progress remains accessible without a fixed footer or overlapping text
- **AND** the shared mark remains still with Reduce Motion enabled

### Requirement: Interactive session back
Native navigation SHALL retain edge-back. Only session detail on supported iOS 26+ native stacks MAY use interactive content pop, with priority for horizontal scroll controls and the image editor lock. Compact inline edge navigation SHALL reveal the list progressively during the drag, preserve reader state on cancellation and ignore stale completions.

#### Scenario: Return from a compact session
- **WHEN** a user swipes back from Chat or Terminal and reverses before release
- **THEN** the reader follows the gesture and stays open with its draft
- **AND** completing a new swipe reveals the prior screen without a second back

### Requirement: Recognizable mobile keycaps and visible delivery
The phone and iPad Keys panel SHALL display labeled vector symbols for modifiers and common shortcuts, with exact chords and localized shortcut purposes. It SHALL keep the target, combination preview and delivery feedback outside the scrolling key grid. A touch cue SHALL acknowledge the tap only. Only a confirmed send SHALL show a transient success, renewed on repeated sends. Unknown outcomes SHALL retain recovery controls until resolved.

#### Scenario: Send a chord from a long grid
- **WHEN** a user selects modifiers and taps an enabled character
- **THEN** the preview becomes the actual in-flight chord and reflects its outcome without scrolling
- **AND** a successful result confirms sending to the terminal without implying execution

#### Scenario: Missing or expired acknowledgement
- **WHEN** an acknowledgement is lost or the input context has expired
- **THEN** the actual key and the appropriate warning remain visible
- **AND** no unrelated prior key is presented as the attempted send or replayed automatically

#### Scenario: Limited viewport
- **WHEN** space is limited by rotation, split view or larger text
- **THEN** the close control and feedback remain reachable while controls can scroll without shrinking tap targets

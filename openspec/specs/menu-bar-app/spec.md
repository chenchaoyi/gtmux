# Menu-Bar App Specification

## Purpose

An always-visible macOS menu-bar app that shows, at a glance, the most-urgent
agent state and a popover list grouped by who needs you. It is a pure consumer of
the core radar contract (local serve with standalone CLI fallback), shells out
to `gtmux focus`, and is the click
target for notifications.

## Requirements

### Requirement: Ambient status item

The system SHALL render an `NSStatusItem` whose glyph encodes the most-urgent
state by COLOR — the brand-grid mark tinted to the state's palette color
(waiting → working → idle → calm) — with a count badge of the most-urgent
actionable count. (Since the 2026-06 UI overhaul, #160, the glyph is color-only:
one tinted brand mark for every state, NOT a per-state shape.)

#### Scenario: Most-urgent wins

- **WHEN** at least one agent is waiting
- **THEN** the status item's brand mark is tinted the waiting (red) color and shows
  the waiting count badge

### Requirement: Grouped popover

The system SHALL show a popover listing agents grouped in fixed order
waiting → working → idle → running, only non-empty sections, each row carrying
the agent avatar + status badge + session/task, with the waiting section
emphasized.

#### Scenario: Jump from a row

- **WHEN** a row is clicked (or Enter / ⌘1–9)
- **THEN** the app runs `gtmux focus <pane>` and lands on that agent

### Requirement: New session prompt is compact and ready for typing

The New session action SHALL open a small, left-aligned window with one session-name
field. The field SHALL receive focus and show a selected concrete suggested name
(`work-` plus eight random hexadecimal characters), ready to accept or replace.
The same name SHALL remain as the placeholder after clearing the field. The label
and field SHALL share one compact row. The window SHALL size to native controls
and keep Cancel/Create immediately below. Opening or cancelling SHALL create nothing.
Create SHALL pass either the trimmed entered name or the exact displayed suggestion
as one argument to `gtmux new`. CLI and mobile blank-name defaults SHALL remain unchanged.

#### Scenario: Create a session without entering a name

- **WHEN** the user immediately confirms or clears the suggested name and confirms
- **THEN** the app passes the exact displayed suggestion as the name to `gtmux new`

#### Scenario: Type and create a named session

- **WHEN** the user replaces the selected suggestion and confirms
- **THEN** the app passes the trimmed entered name as one argument to `gtmux new`

### Requirement: The popover grows with the fleet and stays on screen

The popover SHALL size its agent list to the list's measured content height, capped
so that the whole panel — list plus its measured chrome (header, HQ card, footer,
update banner) — fits the display holding the menu bar. The panel's height SHALL be
reported to the popover itself, because `NSPopover` positions its window from
`contentSize` and a SwiftUI view that resizes itself never updates that property.

#### Scenario: A dozen agents

- **WHEN** the fleet has more rows than fit a short panel and the display has room
- **THEN** the popover is tall enough to show them without scrolling, and its top
  edge stays below the top of the display

#### Scenario: More rows than the display can hold

- **WHEN** the list's content is taller than the room left by the chrome
- **THEN** the list is capped at the remaining room and scrolls inside it; the panel
  still fits the display

#### Scenario: A resize leaves the open panel off screen

- **WHEN** the panel is resized while open and the result is positioned outside the
  display
- **THEN** the app re-attaches it to the status item; a panel that is merely tall
  enough to touch the top of the display is left alone

### Requirement: Pure CLI consumer

The system SHALL consume gtmux-core through the CLI and SHALL NOT duplicate
agent detection logic; gtmux-core stays the single data source. The agent list
comes from `gtmux agents --json`; other readers use their corresponding CLI
commands, including `resource --json`, `restore --plan --pending --json`, `awake --json`,
and the HQ board, knowledge, capture, usage and event reads specified below.
Notification delivery uses the core's existing notify queue.

#### Scenario: Poll for updates

- **WHEN** the refresh timer fires
- **THEN** the app re-runs `gtmux agents --json` and repaints

### Requirement: Notification click target

The system SHALL be the notification target (`com.gtmux.menubar`): it drains the
notify queue, posts native banners, and on click jumps to the last-finished
agent.

#### Scenario: Click a banner

- **WHEN** the user clicks a delivered notification
- **THEN** the app activates and runs `gtmux focus --last`

### Requirement: Menu bar shows a distinct native-sessions category
The menu-bar popover SHALL group `source: "native"` sessions under their own labelled section (e.g. "Elsewhere" / "不在 tmux"), separate from the tmux-based needs-you / working / idle groups, so users can see these sessions exist and their rough info (agent, project, state, idle time) without implying they can be jumped to or replied to.
When the native row carries a known Codex `client`, its subtitle SHALL identify ChatGPT desktop or the terminal, alongside the agent name; an unknown client SHALL retain the existing fallback.

#### Scenario: Native section rendered when native sessions exist
- **WHEN** the app polls `agents --json` and native sessions are present
- **THEN** they SHALL appear in a dedicated, clearly-labelled category distinct from the tmux groups

#### Scenario: Native rows expose no jump or reply affordance
- **WHEN** a native row is rendered
- **THEN** it SHALL NOT show a jump chevron or a reply/send control, and clicking it SHALL NOT attempt a terminal focus

### Requirement: Move-to-tmux action in the menu bar
The menu bar SHALL provide a "Move to tmux" action on an eligible native row that resumes that conversation in a fresh tmux session. The action SHALL be shown only for a row that is movable (idle, resumable, with an on-disk conversation, and not owned by ChatGPT desktop), and SHALL surface a confirmation before acting: the conversation resumes in a new tmux session; once it is running there, gtmux tries to close the original process, and the original terminal tab stays open.

#### Scenario: Move a native session
- **WHEN** the user triggers Move to tmux on a movable native row and confirms
- **THEN** the app SHALL invoke the resume/spawn path to open a tmux session running that conversation

#### Scenario: Move hidden for ineligible rows
- **WHEN** a native row is not movable (working, non-resumable, or no on-disk conversation)
- **THEN** the Move to tmux action SHALL NOT be offered for that row

### Requirement: Mark errored idle rows in the popover

The menu-bar popover SHALL visually distinguish an idle agent that ended on an
error (`error: true` in the `agents --json` contract) from a successfully-finished
idle agent, using an amber ⚠ "errored" modifier and the `error_text` summary in
place of the green ✓. The row SHALL remain in the IDLE section and MUST NOT use the
red `waiting`/needs-you color.

#### Scenario: Errored idle agent

- **WHEN** an agent row has `status: idle` and `error: true`
- **THEN** the popover renders it in the IDLE section with an amber ⚠ marker (not
  the green ✓) and shows the `error_text` summary
- **AND** it is not colored red and does not sort into NEEDS YOU

#### Scenario: Successful idle agent unchanged

- **WHEN** an agent row has `status: idle` without `error`
- **THEN** the popover renders it exactly as today (green ✓)

### Requirement: Check for updates + one-click self-update

The app SHALL check for a newer release (reusing the CLI's own `gtmux update --check`)
and offer a one-click update that reuses `gtmux update` (CLI + app), spawned DETACHED
so it survives replacement and relaunch of the app.

The CLI update path SHALL install release assets using local code without fetching
or executing a remote installer script. A CLI archive, including one supplied by a
mirror, SHALL match SHA256 checksums downloaded over official GitHub HTTPS.
Unavailable, invalid or mismatched official checksums SHALL stop installation.
Checksum and app-ZIP requests and their redirects SHALL remain on HTTPS at
`github.com`, `release-assets.githubusercontent.com` or `objects.githubusercontent.com`,
with no URL credentials or non-default HTTPS port. The app ZIP is published outside
the CLI checksum artifact and SHALL use official HTTPS only, without mirror fallback.
The updater SHALL preserve the existing binary until verification and staging succeed.

#### Scenario: A proxy supplies replacement executable bytes

- **WHEN** a mirror archive does not match the checksum fetched from GitHub
- **THEN** those bytes are not installed or executed

#### Scenario: The official checksum source is unavailable or redirects to a proxy

- **WHEN** checksum retrieval fails or redirects outside the official HTTPS boundary
- **THEN** update fails without accepting a mirror checksum or replacing the CLI

The one-click update SHALL ALWAYS terminate in a defined state — **relaunched to the
new version**, or an **`updateFailed` retry** — and SHALL NOT sit on the "Updating…"
spinner forever. Concretely:

- The installer SHALL relaunch the swapped app with a **force-new-instance** launch
  (`open -n`), never a bare `open` that can re-activate a not-yet-exited old instance
  instead of launching the freshly-swapped binary. The app's newest-wins
  single-instance guard SHALL terminate any older instance so no duplicate status item
  remains.
- The detached job records its exit code. A **non-zero exit** (network blip / SHA
  mismatch) SHALL flip to `updateFailed` with a retry.
- On a recorded **exit 0**, the updater is expected to have replaced + relaunched the
  app; if the app is nonetheless STILL running past a short grace period, the relaunch
  did not take, and the app SHALL self-heal by comparing the on-disk installed bundle
  version to its own running version:
  - **installed version newer than running** → the swap succeeded but the relaunch was
    missed; the app SHALL force-launch the installed bundle (`open -n`) and terminate
    itself, so the new version takes over.
  - **installed version equal to running** (or unreadable) → the swap never happened
    (e.g. the app download was skipped); the app SHALL flip to `updateFailed` with a
    retry rather than spin.
- A download that wedges BEFORE any exit code is recorded SHALL still be caught by a
  hard timeout that flips to `updateFailed`.

#### Scenario: Update fails and offers retry

- **WHEN** a one-click update's download fails (network blip / SHA mismatch)
- **THEN** the app flips to an "update failed — retry" banner (not a stuck spinner),
  and tapping it re-runs the update

#### Scenario: Installer relaunch is missed but the swap succeeded

- **WHEN** the detached `gtmux update` records exit 0, but this app is still running
  past the grace period AND the on-disk `Gtmux.app` bundle version is newer than the
  running version
- **THEN** the app force-launches the installed bundle with `open -n` and terminates
  itself, so the newer version takes over (rather than spinning on "Updating…")

#### Scenario: Installer reported success but the app was never swapped

- **WHEN** the detached `gtmux update` records exit 0, but this app is still running
  past the grace period AND the on-disk `Gtmux.app` bundle version equals the running
  version (the app step was skipped)
- **THEN** the app flips to an "update failed — retry" banner rather than spinning on
  "Updating…"

### Requirement: Right-click to quit

The status item SHALL expose a right-click (secondary-click) context menu with a Quit
action, so the app can be quit without going through the popover.

#### Scenario: Right-click Quit

- **WHEN** the user right-clicks the status item and chooses Quit
- **THEN** the app terminates

### Requirement: Background-running idle modifier in the popover

An idle row whose settled turn left in-flight background work SHALL carry a
background-running modifier in the popover (matching the radar/`agents --json` `bg`
fields), so a "done but a background task is still running" session is distinguishable
from a fully-finished one.

#### Scenario: Idle row with background work

- **WHEN** an idle agent's `agents --json` row carries the `bg` marker
- **THEN** its popover row shows the background-running modifier alongside the idle badge

### Requirement: The supervisor renders as its own layer (HQ card)

The popover SHALL render a supervisor session (`role:"supervisor"`) as a
persistent compact card between the header summary and the grouped section list
— NEVER as a row inside the waiting/working/idle/running sections (those rows
SHALL exclude supervisor rows). The card SHALL be visually framed so it does NOT
read as one more session: a ROLE BANNER above it (a small uppercase
"CHIEF OF STAFF / 参谋长" label with an oversight glyph and a short purpose line,
e.g. "watches all sessions / 统观全局") and a BORDERED panel (agent rows carry no
border — the border is the primary "not a row" cue).

The card's avatar SHALL be a circular **HQ medallion** — the gtmux brand pane-grid
mark plus an "HQ" wordmark inside a ring — that is the SAME visual token as the mobile
HQ disc (MOBILE §17), so the supervisor reads as one identity across surfaces. The
medallion's RING COLOR and a small corner BADGE SHALL encode the full HQ state model,
in parity with the mobile disc and resolved by the same priority order (a pure resolver
mirroring the mobile `discState`):

- **needs-your-call** — the supervisor itself is `waiting` → RED ring + a `!` badge.
- **worker-needs-you** — ≥1 non-supervisor session is `waiting` → RED ring + the waiting
  COUNT as the badge.
- **resource-bottleneck** — the machine is at the `red` resource tier (a genuine
  bottleneck; from a slow `gtmux resource --json` poll of `machine.tier`, NOT a soft
  amber) → RED ring + a `⚠` badge.
- **working** — the supervisor is `working` → CYAN ring, no badge.
- **normal** — all quiet → GREEN ring, no badge.

RED is reserved for "needs attention" (a decision or a genuine bottleneck); the badge
disambiguates which. The ring/badge colors SHALL be the authoritative status palette
(DESIGN §9 / `Theme.Status`), the same values the section badges use — the medallion
adds NO new colors. The card SHALL still carry the deterministic INTELLIGENCE HEADLINE
as its subtitle (the chief-of-staff conclusion: who needs you + how many others are
normal, or "all normal"); the ring/badge is the at-a-glance layer and the headline is
the sentence. Clicking the card focuses the supervisor's pane (the command console
lives on mobile/web, not the menu bar).

When no supervisor is live, the slot SHALL show a quiet grey (dimmed) medallion with a
"not running — start" affordance that launches `gtmux hq` (the app stays a CLI
consumer).

#### Scenario: Supervisor live

- **WHEN** an `agents --json` row carries `role:"supervisor"`
- **THEN** the popover shows the HQ card (the HQ medallion + intelligence headline)
  above the sections, and that row does NOT appear inside any section

#### Scenario: The medallion ring encodes state in parity with the mobile disc

- **WHEN** the supervisor is `working` and nothing is waiting and the machine is not at
  the red tier
- **THEN** the medallion ring is CYAN with no badge
- **AND WHEN** a non-supervisor session is `waiting`, the ring is RED with the waiting
  count as the badge
- **AND WHEN** the supervisor itself is `waiting`, the ring is RED with a `!` badge,
  outranking a waiting worker and a resource bottleneck

#### Scenario: A soft resource amber does not redden the medallion

- **WHEN** `gtmux resource --json` reports `machine.tier` = `amber` (a soft heads-up,
  not a bottleneck) and nothing is waiting
- **THEN** the medallion stays on the supervisor's own state (working / normal) — only
  a `red` tier drives the resource state (低噪, matching the mobile disc)

#### Scenario: Supervisor absent

- **WHEN** no row carries `role:"supervisor"`
- **THEN** the HQ slot shows the quiet grey medallion start affordance, and clicking it
  shells `gtmux hq`

### Requirement: Shared-input control surface

The menu-bar app SHALL provide a host control surface for web-shared VIEW and INPUT that
mirrors `gtmux share`, so the host can consent to and scope both what a guest SEES and
what a guest TYPES into without dropping to a terminal. The controls SHALL live in a
"Shared input" section of Preferences, beside Remote access (guests arrive over the same
serve/tunnel):

- a **consent toggle** (default reflecting the current state; OFF by default), which
  turns shared input on/off;
- a **per-pane allowlist** rendered from the live agent list — each tmux pane
  (`source == "tmux"`, a real `%N`) a row with TWO independent controls: 👁 **can-see**
  (adds the pane to the guest VIEW allowlist) and ⌨️ **can-type** (adds it to the INPUT
  allowlist). The can-type control SHALL be DISABLED unless can-see is on for that pane
  (input ⊆ view). Each row SHALL carry the SAME identity the session list shows — the
  agent avatar (official icon + state), the agent's own session title (`primary`), and a
  dim `session · %pane` line — ordered like the radar (state rank → session title), so
  the host controls the pane they RECOGNISE from the popover;
- **guest share links**: existing links listed with a per-link revoke, and a "new share
  link" action that mints a link and copies its URL to the clipboard.

The app SHALL remain a pure CLI consumer: it MAY read the local `share.json` for the
consent/view/input state, but SHALL perform every mutation by invoking `gtmux share …`
(including `gtmux share view add/remove %N` for the view controls), and SHALL obtain the
guest list and minted URL from the CLI's token-free `--json` output. The server gate
stays authoritative; the app only reflects and drives it.

When shared input is LIVE (consent on AND at least one input-allowed pane AND at least one
guest link), the popover SHALL show a quiet exposure indicator — a type-into-terminal
exposure is never silent, the same ethos as the "Remote on" indicator.

#### Scenario: Host consents and allows a pane from the menu bar

- **WHEN** the host ticks 👁 can-see on a tmux pane row, then ticks ⌨️ can-type on it
- **THEN** the app invokes `gtmux share view add %N` then `gtmux share add %N`, and the row reflects both — that pane is now guest-viewable and (with consent on) guest-typable

#### Scenario: Can-type is gated by can-see

- **WHEN** a pane's 👁 can-see is off
- **THEN** its ⌨️ can-type control is disabled; turning can-see off on a pane that was typable also clears its can-type (input ⊆ view)

#### Scenario: Allowlist rows carry the session-list identity

- **WHEN** the host opens the Shared-input allowlist while several same-agent (e.g. all Claude Code) tmux panes are live
- **THEN** each row shows that pane's own session title (`primary`) with the agent avatar and a dim `session · %pane`, matching the popover's session list — the rows are distinguishable by session, not a generic agent name repeated with only a raw `%N` to tell them apart

#### Scenario: Minting a share link copies it

- **WHEN** the host taps "new share link"
- **THEN** the app invokes `gtmux share new --json`, shows the resulting URL, and copies it to the clipboard for the host to send to a collaborator

#### Scenario: Revoking a link from the menu bar

- **WHEN** the host taps revoke on a listed guest link
- **THEN** the app invokes `gtmux share revoke <id>`, exactly that link stops working, and it disappears from the list

#### Scenario: Live shared input is not silent

- **WHEN** consent is on, at least one pane is input-allowed, and at least one guest link exists
- **THEN** the popover shows a compact shared-input exposure indicator that opens Preferences when tapped

### Requirement: Preferences present the two-track pair/share model

The Preferences window SHALL organize remote capability into the two-track model:
a 远程访问/Remote-access section (the door: Off / Local network / Anywhere), a
你的设备/Pair section, and a 分享/Share section — so "my own surfaces" and
"collaborator access" never mix.

The Remote-access section is the SHARED reachability door: BOTH paired (owner) devices
AND shared (guest) collaborators reach the Mac through it, so it SHALL be its OWN
section (not nested under the Pair roster) — its settings govern pair and share alike.

When Anywhere is on, the Remote-access section SHALL surface which TUNNEL BACKEND is
active (Standard = the zero-config hosted tunnel, vs Direct = the user's own VPS +
domain), and — when Direct is configured on this Mac — SHALL offer a Standard | Direct
switch that changes the backend, so the choice the CLI's `gtmux tunnel --backend`
already exposes is not hidden behind an opaque "Anywhere". The backend governs both
pair and share URLs (both ride the same tunnel), so it lives in the door section, not
the Pair section.

The Pair section SHALL list paired (owner-scope) devices — name, a kind icon,
last-seen, and per-row revoke — plus a single "配对新设备/Pair a device" action
opening one sheet that renders the SAME enroll code in the three media (phone QR /
browser URL+code / terminal attach one-liner).

Every surface showing a pairing code (that sheet and the "Pair your phone" window)
SHALL keep it redeemable while it is open. A code expires after 5 minutes, works once,
and lives only in the serve's memory, so the surface SHALL replace it a minute before it
expires, after a device enrolls, and when the serve's `boot` (on `/api/health`) changes,
and SHALL NOT change the QR otherwise. Before this, a window minted one code when it
opened and showed it for as long as it stayed open; after an update restarted the serve
on 2026-09-19 the QR looked fine and every scan failed.

The Share section SHALL carry the consent master switch and the guest-link list —
each row showing the label, a scope summary (viewable count · typable count ·
expiry if any), created-at, and revoke — with a per-link inline scope editor (the
See/Type per-session columns) and a "新建分享/New share" sheet that names the link
AND selects its sessions in one step. Editing a link's scope SHALL affect ONLY
that link (the legacy global broadcast forms are not used by this UI).

#### Scenario: The reachability line catches up with the tunnel

- **WHEN** the "Pair your phone" window opens while the tunnel is still reconnecting (an
  update restarts it) and says it cannot reach the address
- **THEN** it checks again every 5 seconds and shows the address as reachable within
  one check of the tunnel answering, without the user pressing Refresh, keeping the
  last answer on screen in between
- **WHEN** the address is reachable
- **THEN** it is still checked every 30 seconds, so a tunnel that drops while the window
  is open is noticed

#### Scenario: A pairing QR outlives what kills its code

- **WHEN** a pairing window has been open for four minutes, or a device has just
  enrolled with its code, or the serve restarted and `/api/health` reports a new `boot`
- **THEN** within a few seconds the window shows a newly minted code, and a phone that
  scans it pairs
- **WHEN** none of those has happened
- **THEN** the QR stays exactly as it was

#### Scenario: Pair and Share never mix

- **WHEN** the user opens Preferences with two paired devices and two share links
- **THEN** the devices appear only under Pair and the links only under Share, each
  with its own list styling and actions

#### Scenario: Anywhere surfaces its tunnel backend

- **WHEN** Anywhere is on and Direct is configured on this Mac
- **THEN** the Remote-access section shows a Standard | Direct switch reflecting the
  active backend, and choosing one re-runs the tunnel on that backend
- **WHEN** Anywhere is on and Direct is NOT configured
- **THEN** it shows that Standard (hosted) is active and how to set up Direct, rather
  than hiding the backend entirely

#### Scenario: A share is created with its scope in one step

- **WHEN** the user clicks 新建分享, names it "Alice", ticks session A as
  See+Type, and confirms
- **THEN** one link is minted whose scope is exactly that selection, the URL is
  copied/surfaced, and other links' scopes are untouched

#### Scenario: Per-link editing touches one link

- **WHEN** the user expands link "Alice" and unticks a session's Type
- **THEN** only Alice's input allowlist changes; other links and the template are
  unaffected

### Requirement: HQ card shows an intelligence headline, not fleet pips

The menu-bar HQ (chief-of-staff) card SHALL NOT render a row of per-worker "fleet pips"
(they duplicate the section list and the summary count, and are anonymous). Its subtitle
SHALL be a deterministic intelligence headline synthesized from the worker fleet: when a
worker is waiting, it names the one that needs the user plus a count of the rest that are
normal; when nothing is waiting, it reads as "all normal, nothing needs you". The
headline is coloured for attention (red/amber) when a worker or HQ itself needs the user,
and dim when quiet.

#### Scenario: A worker is waiting

- **WHEN** the fleet has one or more waiting workers
- **THEN** the HQ card subtitle names the first waiter and how many others are normal (e.g. "api needs you · 4 others normal"), with attention colour — and shows no pip row

#### Scenario: All quiet

- **WHEN** no worker is waiting
- **THEN** the HQ card subtitle reads as "all normal — nothing needs you", dim, with no pip row

### Requirement: Popover width sized for content legibility

The menu-bar popover SHALL use a fixed content width (a single design token,
`Theme.Size.popoverWidth`) wide enough that the digest text — the HQ card's
goal/last/ask line and each agent row's session/task line — is legible before
tail-truncation. The width SHALL be **420pt**, matching a companion menu-bar app so the
two menu-bar apps read as one visual family. Every row SHALL inherit this width (via
the popover frame or `maxWidth: .infinity`); no per-row width may be hardcoded.

Long content SHALL be handled by single-line tail-truncation, NOT by reflowing the
popover: the goal/last/ask and session/task lines SHALL remain
`lineLimit(1)` + `truncationMode(.tail)` at any width, so the wider frame only reveals
more text and never changes the number of lines.

The width SHALL be a fixed constant rather than content-adaptive: because every row is
single-line tail-truncated, no row's content requires a wider frame, so an adaptive /
max-width popover would add width jitter with no legibility gain.

#### Scenario: Popover renders at the calibrated width

- **WHEN** the popover is shown
- **THEN** its content frame is 420pt wide
- **AND** the width comes from the single `Theme.Size.popoverWidth` token, not a
  per-row constant

#### Scenario: A long goal/last/ask line truncates rather than reflows

- **WHEN** an HQ card or agent row carries a goal/last/ask or session/task string
  longer than the row can show
- **THEN** the string is shown on one line, tail-truncated with an ellipsis
- **AND** the wider frame reveals more of the string but does not add a second line
  or change the popover width

### Requirement: Server mode marks the existing glyph, and only Preferences changes it

While server mode is on, the app SHALL indicate it by modifying the EXISTING menu-bar
glyph and SHALL NOT add a second status item. Two icons read as two applications; one
icon in a different state reads as the same application doing something.

The indication SHALL borrow the recording-indicator language — a small lit dot that
breathes slowly — because that is the one visual convention users already read as "this
is still running, you left it on", and being forgotten is this feature's central risk.
This is a deliberate exception to the rules that colour encodes agent state and that the
product animates only once, and it SHALL be bounded so it cannot be mistaken for a
waiting agent: the dot SHALL be small and sit ON the mark (a waiting agent turns the
WHOLE mark, a different silhouette at a glance), its motion SHALL be slow and shallow
enough to read as "alive" rather than "alarm", and it SHALL stay legible when the mark
beneath it carries the waiting colour.

The animation SHALL exist only while server mode is on — no timer and no repainting when
it is off. Server mode SHALL NOT appear as a row or section in the agent radar.

Every surface MAY show this state; within the menu-bar app, only Preferences SHALL
provide its controls. Enabling it requires local administrator authorization; turning
it off through an installed guard normally does not. The owner API can request a
stand-down without authorization at the Mac, but the phone UI only shows the state.
The popover MAY state it alongside the agent summary, read-only.

#### Scenario: On and visible without adding an icon

- **WHEN** server mode is on
- **THEN** the existing glyph carries a slowly breathing dot, the menu bar gains no
  additional status item, and the glyph's own colour still reflects only the agent state

#### Scenario: Not confusable with an agent waiting

- **WHEN** server mode is on and an agent is also waiting
- **THEN** the mark carries the waiting colour AND the dot remains distinguishable on top
  of it, so both states are readable at once

#### Scenario: Off costs nothing

- **WHEN** server mode is off
- **THEN** no animation timer is running and the glyph is drawn exactly as it was before
  the feature existed

### Requirement: The server-mode indicator uses a bounded recording dot

The indicator SHALL be a small red dot on the existing brand mark, following the
recording-indicator exception in DESIGN §17 rather than adding a separate status item.
Its distinct shape SHALL carry presence even when the brand mark beneath it is waiting
red. The dot SHALL use the existing authoritative red (`#EF4444`), an inverse halo for
contrast, and only the slow, shallow breathing specified above; it SHALL NOT introduce
another colour token, gradient or glow. Its animation timer SHALL exist only while
server mode is on.

The dot's red colour SHALL indicate the continuing server-mode state, not claim that a
guardrail has tripped. A guardrail that needs attention SHALL have its reason stated in
Preferences. While server mode is on, the popover's read-only server-mode summary
SHALL use the authoritative red to signal that attention is needed.

#### Scenario: Healthy versus wanting attention

- **WHEN** server mode is on and healthy, and then a guardrail trips
- **THEN** the small breathing dot remains on the existing mark in both cases
- **AND** Preferences states the attention reason and the read-only summary turns
  authoritative red while server mode is on; the brand mark's own colour continues
  to encode the agent state

### Requirement: The administrator prompt is explained before it appears

Before triggering the macOS administrator dialog, the app SHALL show a plain-language card
that states: what changes (one system power setting), that server mode stays on until the
user turns it off, that a persistent menu-bar indicator will be present the whole time and
can end it, that a de-escalation-only guard is installed in the same authorization and
removes itself, that running on battery is supported at or above the enable threshold,
that the system warns at 30% charge and restores sleep at the 20% floor rather than
ending solely because the adapter was unplugged, that a closed lid dissipates heat
worse, and that the machine stays remotely reachable for the duration. The copy SHALL
follow the design system's first-run tone rule — factual, no marketing phrasing — and SHALL be provided in both English and Chinese. Server mode SHALL
be manageable from Preferences ONLY, in its own titled section placed before the
remote-access, pairing and sharing sections — those three form one continuous run about
who may reach the machine and SHALL NOT be split. The section SHALL show the live state,
how long it has been on, charge when on battery, guard health, and the platform verdict,
and SHALL offer an explanation of what server mode is for someone meeting the term for
the first time.

#### Scenario: First enable

- **WHEN** the user turns server mode on from the menu bar for the first time
- **THEN** the explainer card appears before any system dialog, states that it stays on
  until switched off, and declining it leaves every system setting unchanged

### Requirement: The supervisor's two memories are readable, and the knowledge base is judgeable, at the Mac

The HQ card SHALL open Overview and knowledge in the same retained HQ workspace
window, rather than separate readers or content inside the popover. Overview SHALL
use explicit matters for current work and retain the complete authored board as a
secondary, dated Handoff snapshot. The report's handoff row SHALL open that snapshot. Knowledge SHALL show what it owes the commander at the top. Both SHALL read
exclusively through the CLI (`gtmux hq workspace list --overview --json`,
`gtmux hq --board --json`, `gtmux knowledge list --json`, `gtmux capture --list --json`), so the app stays a pure
consumer and never resolves the HQ home itself; that path is relocatable and symlinked on
real machines, so it SHALL be asked for (`gtmux hq --home`) rather than rebuilt.

Reader shortcut icons SHALL identify their destination: an open book for Knowledge,
a grid for Overview, and a document for the Handoff snapshot. The Knowledge metaphor SHALL match the phone/iPad
HQ shortcut; tooltips and accessibility labels SHALL continue to name the destination.
Native symbol styling need not be pixel-identical across platforms.

#### Scenario: The Knowledge shortcut is recognisable across surfaces

- **WHEN** an owner opens the Mac HQ banner or the phone/iPad HQ shortcut menu
- **THEN** Knowledge is represented by a book, and its accessible name identifies the knowledge base

The knowledge reader SHALL additionally offer the JUDGMENT actions — `promote`,
manual `land`, audience-directed carry, `withdraw`, `retire`, `dismiss`, and the
`everyone` audience's feedback link — and SHALL NOT offer the AUTHORING verbs `add`
and `supersede`. The boundary this draws is between judging what is already written and
writing new prose. Resource destinations SHALL NOT dispatch or send instructions;
scoped HQ instructions belong to the workspace conversation/matter composer.

Each CLI-backed act SHALL:

- run the corresponding CLI verb from the HQ home, so the ledger — not a second
  implementation in the app — decides what it means and whether it is allowed;
  carry runs `knowledge land <id>` without `--ref`;
- require a REASON for `promote`, manual `land`, `withdraw`, `retire` and `dismiss`
  (`--why`, or `--ref` for manual `land`), and take exactly ONE confirmation naming
  the act and its subject before running; carry needs that confirmation but no reason;
- report a failure as the CLI's own stderr, verbatim and unedited;
- refresh the window's contents on success, so the reader sees the state they created.

The feedback action SHALL open the prefilled issue in a browser, without running a
CLI mutation or publishing the issue.

Which acts an entry offers SHALL follow its audience and promotion lifecycle:
a pending `hq` / `machine` / `repo` promotion offers carry, `withdraw` and `retire`;
a pending `everyone` promotion offers feedback when its issue URL is present, manual
`land`, `withdraw` and `retire`; an old promotion without an audience offers manual
`land`, `withdraw` and `retire`. Any other live entry offers `promote` and `retire`.
Candidates SHALL be grouped by dedup key, because `dismiss --capture <key>` consumes
every pending line sharing it.

The candidate section SHALL identify these as unfiled leads for HQ to verify and
distil, not as a user approval queue. It SHALL explain that dismissal is an
optional correction for an incorrect or redundant lead. Long leads SHALL be
represented by at most two preview lines in the left index. Selecting a lead SHALL
show its complete, selectable original text and dismissal action in the right
detail pane, with a visible selection mark in the index. The detail SHALL scroll
independently; index rows SHALL NOT expand or offer dismissal inline. Refreshes
SHALL preserve selection by capture key and update changed lead text or metadata;
a lead removed by HQ or dismissed elsewhere SHALL show an unavailable state.

Form and wording SHALL match the phone's knowledge sheet (MOBILE, `hq-knowledge-on-phone`)
rather than inventing a third dialect: `land` and `retire` reuse its copy, and the acts sit
in the entry's detail view rather than on the index rows a reader is scanning.

#### Scenario: A long pending lead

- **WHEN** HQ has not yet distilled a long capture candidate
- **THEN** the left index shows a two-line preview without overlap or inline actions
- **AND WHEN** the user selects the lead
- **THEN** the right pane shows the complete original text, explains HQ's review,
  and offers dismissal through the existing reason-and-confirmation sheet

#### Scenario: A selected lead changes during review

- **WHEN** a refresh changes a lead's text or grouping without changing its key
- **THEN** its selected detail updates without changing selection
- **AND WHEN** that key leaves the pending queue
- **THEN** the detail says the lead is no longer awaiting review

#### Scenario: Reading the board

- **WHEN** the commander opens the board reader and the supervisor has written one
- **THEN** the document is shown in a resizable window, selectable, laid out lazily so a
  50 KB board opens without a stall
- **AND WHEN** no board has ever been written
- **THEN** the window says so as an ordinary state, not as a failure

#### Scenario: Understanding the board outline

- **WHEN** the Mac reader displays the canonical English or Chinese seeded sections
- **THEN** it labels them Sessions and Handoff log in the app language, without step
  numbers or a sorting instruction; custom headings and document order are preserved
- **AND** unlabelled supplementary blocks after the sessions table appear under HQ notes,
  collapsed by default, with every source block retained in order and full text on expansion
- **AND** each nonempty body and child remains available under its original section
- **AND** sections start collapsed, empty entries are omitted, and old decisions are not
  lifted into a red current-attention block; counts exclude empty entries
- **AND** sections, entries and pane rows use consistent 13-point SF chevrons with at
  least 32-point hit areas and accessible expanded states; long prose has labelled
  Read full text and Collapse text actions
- **AND** reading does not rewrite HQ records or turn its snapshot into live radar state

#### Scenario: Opening a pane from the Mac situation board

- **WHEN** a Handoff snapshot contains a pane number such as `%29`
- **THEN** it remains a plain source reference rather than an actionable current pane link
- **AND** table disclosure still expands its saved fields
- **AND** current controls remain available from a matter's identity-checked linked conversation

#### Scenario: The board's lists render as lists on the Mac as on the phone

- **WHEN** the board carries a numbered list whose items wrap onto indented lines
- **THEN** the Mac shows numbered items, each owning its wrapped lines, exactly as the
  phone does — never the items run together as one paragraph

#### Scenario: Closing out a promotion at the Mac

- **WHEN** the commander opens a promoted entry and confirms "mark it landed" with a ref
- **THEN** `gtmux knowledge land <id> --ref <ref>` runs from the HQ home, the ledger
  records it with the same `gtmux:audit:knowledge` trail any other door would leave, and
  the window re-reads so the entry has left the "waiting on you" section

#### Scenario: A refused act says what the CLI said

- **WHEN** an act is refused (an entry with no pending promotion, an unknown candidate
  key, a machine with no HQ home)
- **THEN** the CLI's own message is shown unedited, and nothing in the ledger changed

#### Scenario: An act that needs a reason cannot run without it

- **WHEN** the confirm sheet for an act that requires a reason is open with an empty
  or blank reason
- **THEN** the confirming action is unavailable and no process is spawned

#### Scenario: Authoring is not offered here

- **WHEN** the commander looks for a way to add or supersede an entry
- **THEN** the window offers neither, and says the writing verbs stay in the CLI

### Requirement: The HQ window shows an entry's three axes and carries it

The knowledge tab SHALL show kind, provenance (with count) and audience on an entry as
the four audience words (中控 · 本机 · 仓库 · 全体 / hq · machine · repo · everyone), and
SHALL offer "Apply knowledge" for `hq` / `machine` / `repo` (preview, append, land) and
"Feedback to gtmux" for `everyone`, plus "Cancel sharing" for `withdraw`. Choosing an audience SHALL describe preparation of a sharing brief, not immediate application; recording a destination SHALL retain the existing `land --ref` operation. The pool view SHALL group by
neighbourhood.

#### Scenario: Carrying a machine-wide lesson

- **WHEN** the user confirms "Apply knowledge" on a `machine` entry
- **THEN** the canonical file and every agent block are refreshed, the entry lands with
  the canonical path as ref, and doctor's sync row is green

### Requirement: The knowledge window follows the app's language for content too

The knowledge window SHALL show each entry's half matching the app's language setting,
fall back to the other half with a small language tag, and match search against both.

#### Scenario: Switching the app to English

- **WHEN** the language setting changes to English while the knowledge window is open
- **THEN** entries with an English half re-render in English without a refetch, the rest
  show Chinese with a `zh` tag

### Requirement: The HQ card expands into the chief-of-staff report

The HQ card SHALL carry a disclosure at the right end of its head that opens, inside the
card's bordered panel, the same report table the phone's HQ page expands into (MOBILE
§17): a key column and a value column, one row per question — `machine` (readings; a door
to the reader's machine tab) · `knowledge` (entry count, what it owes the commander and
the oldest debt; a door) · `handoff` (saved snapshot age; a door) · `usage` (today's and this week's
tokens when the CLI carries `history`, then one window per plan, the tightest, from
`gtmux usage --json`; a door to the reader's Usage tab; absent when neither is readable) · `HQ did` (the last day's tally of
the supervision's own acts, from `gtmux events --since 24h --acts`, in the phone's fixed
order). The head's click SHALL open the retained HQ workspace; Terminal remains an explicit separate action. Keys, values and verbs
SHALL follow the app's language.

Rows SHALL follow the phone's rules: a row with nothing to say is absent, never a zero;
the machine row leads, in the attention colour and allowed a second line, ONLY at the red
tier, keeps its ordinary place in amber at the amber tier, and is plain otherwise; the
knowledge row alone may turn amber, and only when the oldest promotion has waited past the
two-week line `gtmux doctor` uses.

The expansion SHALL open itself once on ENTERING an attention state (the supervisor
waiting, a worker waiting, or a red resource tier) and never close itself; a manual toggle
SHALL be remembered across popover openings. Its data SHALL be read through the CLI only
while the expansion is showing in an open popover, and the events read SHALL run from the
app's own working directory, never the HQ home, so it cannot advance HQ's consumption
watermark.

#### Scenario: A red machine explains itself on the card

- **WHEN** `gtmux resource --json` reports `machine.tier` = `red` while the card was
  collapsed
- **THEN** the card opens itself, the machine row is first and red, and it reads the
  memory, disk, load and reclaimable-orphan figures, with a door to the machine tab

#### Scenario: The knowledge debt is on the card

- **WHEN** 7 promotions await the commander and the oldest has waited 16 days
- **THEN** the knowledge row reads the entry count, "7 waiting on you" and "oldest 16d"
  (「7 条待你带走 · 最久 16 天」 in Chinese) in amber, and opens the knowledge tab

#### Scenario: All normal stays one line

- **WHEN** nothing is waiting, the machine is healthy and the reader has not opened the
  report
- **THEN** the card shows the medallion and the headline only, with the disclosure closed

### Requirement: The reader window shows usage

The HQ workspace SHALL offer a Usage sidebar destination reading `gtmux usage --json`: the tightest
non-session window and its reset as a lead, quotas grouped by agent as bars coloured by
each window's tier (blue, amber when the core warns, red at 100%, with no separate warning
line),
per-agent output with the note that it is not a billing period, and sessions sorted by
trouble (alerted, then burn rate, then context share) with parked sessions folded into a
count. It SHALL poll only while that destination is visible in the workspace.

#### Scenario: Where am I standing

- **WHEN** the plan windows read claude session 30%, claude week (all models) 29%, claude
  week (fable) 49%, codex week 0%
- **THEN** the card's usage row reads "claude Fable 49% · codex wk 0%" and the Usage destination
  leads with the fable week at 49%

### Requirement: The reader window shows the machine

The HQ workspace SHALL offer a Machine sidebar destination reading `gtmux resource --json`:
the four readings (memory, disk, load, power), the core's own warning sentence, the
per-agent RSS/CPU table heaviest first with each pane's session name, and the orphan
processes the core calls reclaimable with the core's own hint. The destination SHALL be read-only:
it SHALL offer no kill or reclaim action. It SHALL poll only while that destination is visible in the workspace.

#### Scenario: Reading a red tier

- **WHEN** the machine is at the red tier because memory is critical
- **THEN** the Machine destination shows the memory reading marked critical, the core's warning
  sentence, and the heaviest agent process in the attention colour, with no button that
  ends a process

### Requirement: The Mac export asks for its lock first, then the place, then confirms

Export… in the workspace’s Knowledge archive area SHALL open a sheet that asks for the passphrase (two fields, a
show toggle, and one hint line naming the one thing to fix) before the save panel, SHALL
offer to keep the passphrase in this Mac's keychain so the next export does not ask, SHALL
show a remembered passphrase as a single line with a way to change it, SHALL hand the
passphrase to the CLI over stdin and never on the command line, and SHALL end on a
confirmation page carrying the written path, its size, and how the file opens — or, on
failure, the CLI's own words. A clickable archive explanation SHALL show when the last export was made and whether it
was encrypted, together with archive size, local snapshots, reported backup-destination observations and the local-storage boundary. Unknown backup observations SHALL remain available without an invented conclusion.

#### Scenario: First export on a Mac

- **WHEN** the commander clicks Export… with no passphrase in the keychain, types one of
  twelve characters twice and leaves "remember" on
- **THEN** the hint indicates the recommended password length, the save panel offers `gtmux-hq-<date>.tar.gz.age`, the
  file is written locked, the passphrase is stored in the keychain, and the sheet ends on
  the path, the size and the sentence saying how it opens

#### Scenario: Second export

- **WHEN** the commander clicks Export… again
- **THEN** the sheet shows one line saying the keychain's passphrase will be used, with
  "Change…", and the export is one click away

### Requirement: The knowledge window marks a sensitive entry

A knowledge entry the API marks `sensitive` SHALL show a lock on its row and "sensitive ·
this Mac only" in its axes line; an attempt to promote it past `hq` SHALL show the CLI's
refusal verbatim.

#### Scenario: A sensitive entry in the list

- **WHEN** the knowledge window lists an entry with `sensitive: true`
- **THEN** its row carries a lock and its detail's axes line says it stays on this Mac

### Requirement: The reader's Usage tab shows tokens by day

The Usage tab SHALL show, in place of the per-agent lifetime totals, the same tokens
block as the phone: today's and this week's totals, a seven-day bar chart with today in
the stronger ink and direct labels on today and the tallest day, and the week's split per
agent; absent when the CLI carries no `history`.

#### Scenario: The same week on the Mac

- **WHEN** `gtmux usage --json` reports the week above
- **THEN** the Usage tab's tokens block reads the same two figures and draws the same
  seven bars

### Requirement: The pairing window explains an unreachable address from tunnel status

When the "Pair your phone" window cannot reach its own pairing address, it SHALL use
fresh `status/tunnel.json` as evidence of the connector state for either backend.
A fresh connected state SHALL NOT be treated as proof that phones can connect;
the window SHALL say the address has not been verified. A down state SHALL show
its recorded error without claiming that every other network is unreachable.
Stale or missing status SHALL mean the state is unknown. The window SHALL NOT read
logs to decide. A successful gtmux health response SHALL verify the address.

#### Scenario: Direct on a network that hijacks DNS

- **WHEN** the backend is Direct, the window's probe fails, and `status/tunnel.json`
  reports `down` with a resolver error
- **THEN** the window reports the failed connection check with that error
- **AND** it does not tell the user that a phone on cellular connects

#### Scenario: Connected evidence without verified reachability

- **WHEN** the window's probe fails and `status/tunnel.json` reports a fresh `connected` state
- **THEN** the window says the tunnel reports a connection but the address has not been verified
- **AND** it suggests checking the network or proxy without claiming cellular works

### Requirement: The menu bar app writes to the gtmux log store

The menu bar app SHALL write its entries to the gtmux log store in the shared schema and
under the same redaction, and SHALL mirror them to the unified log under subsystem
`com.gtmux.menubar`: its start, the notifications it shows or does not show (actor
`menubar`), failures (a gtmux command it ran, a pairing-code mint, an update) with their
exit or HTTP status, and each change of the pairing window's reachability verdict. The
gtmux commands and serve requests it makes SHALL name it as their actor
(`GTMUX_ACTOR=menubar`, `X-Gtmux-Actor: menubar`), so what gtmux does for it is recorded
as the menu bar's act. `GTMUXBAR_DEBUG` SHALL add debug entries.

#### Scenario: A pairing code could not be minted

- **WHEN** the menu bar fails to mint a pairing code
- **THEN** the store gains a `mint.failed` entry from component `menubar` with the HTTP
  status or error, and `gtmux logs --component menubar` shows it

### Requirement: The empty panel offers the two ways out of it

With no agents on the radar, the popover SHALL offer a concise explanation and
a primary New session row, describing that it opens a tmux terminal where the
user starts their agent. The existing restore row SHALL remain available when
a working set exists. It SHALL NOT repeat the app mark from the header.

Manual terminal instructions SHALL be collapsed by default. Expansion SHALL
show an agent-neutral tmux command with Copy and brief confirmation, followed
by a separate step to start an agent. Examples SHALL include Codex and Claude
and name other supported agents, without implying Claude-only support.

#### Scenario: An empty radar is actionable

- **WHEN** the radar is empty
- **THEN** New session is visible without expanding manual instructions

#### Scenario: Manual startup is agent-neutral

- **WHEN** the user expands the manual instructions
- **THEN** Copy copies the tmux-only command, and a separate step explains
  starting the user's chosen agent

### Requirement: The Direct section chooses a server

The Direct part of the remote-access sheet SHALL list the servers the provisioner offers
this Mac, each with its region label in the reader's language and the measured round trip
from this Mac, and SHALL mark the one in use. The list SHALL NOT print an address: opening
a server SHALL show that server's own detail, where the address belongs.

A server's detail SHALL name the region, its round trip and the address this Mac has (or
would have) there, and SHALL carry the one action that fits it: moving this Mac there, or,
for the server in use, handing over the pairing code. Moving SHALL first say what it costs,
including that guest links minted before it stop working.

The list SHALL come from the provisioner at run time, never from a list built into the app,
so a server added by the operator appears without an app update.

#### Scenario: Opening a server that is not in use

- **WHEN** the user opens a server this Mac is not on
- **THEN** its detail shows the region, the round trip and the address this Mac would have
  there, and offers to move this Mac to it

#### Scenario: Opening the server in use

- **WHEN** the user opens the server this Mac is on
- **THEN** its detail shows that Mac's current address there and hands over the pairing code

#### Scenario: A server added by the operator

- **WHEN** the operator adds a server to the provisioner's list
- **THEN** it appears in the sheet with its label and round trip, with no app update

#### Scenario: Moving says what it costs first

- **WHEN** the user chooses to move to another server
- **THEN** they are told that devices which have connected before follow on their own, that
  a device which never connected after pairing has to scan again, and that guest links
  minted before the move have to be re-minted

### Requirement: Remote access confirmation uses one factual explanation

Preferences, Pair your phone and pairing's access setup SHALL use the same
confirmation before enabling Anywhere. It SHALL name paired devices and share
link recipients as possible users and explain that access stays enabled after a
restart until turned off. The confirmation SHALL not imply that the address
alone grants access or that only the Mac's master token can authorize a client.

#### Scenario: Enable Anywhere from any Mac entry point

- **WHEN** the user selects Anywhere in Preferences or pairing setup
- **THEN** the same confirmation appears before the setting changes, and Cancel
  leaves the setting unchanged

### Requirement: Knowledge action wording matches the phone

The Mac knowledge reader SHALL describe `retire` as marking an entry no longer
applicable, and SHALL explain where `land`, `carry` and `withdraw` record their
results without metaphorical instructions.

#### Scenario: Retire an entry

- **WHEN** the user opens the `retire` action
- **THEN** the action says "标记为不再适用" in Chinese while retaining the
  existing `retire` ledger operation

### Requirement: Remote access choices look and read the same in both Mac windows

Preferences and Pair your phone SHALL present the shared Remote access setting
with Access, Connection method, and Route in that order. Access and Connection
method SHALL use full-width, left-aligned choice controls with the same labels
and option order in both windows. Connection method SHALL appear only for
Anywhere, and Route only for Direct. The Route list SHALL share the choice
controls' width and identify the selected server on its row without repeating
its name in the heading. Optional method
guidance SHALL be available from a clickable help control; Preferences SHALL
keep the current address there rather than in a permanent settings row. Errors
from failed changes SHALL remain visible beside the controls. A move in either
window SHALL update the other's route and address without reopening it.
The Route measurement footer SHALL name latency and keep its relative age
current while either window remains open; a hover hint SHALL explain that the
round-trip latency is measured from this Mac.

#### Scenario: Compare both windows while Anywhere is active

- **WHEN** the user opens Preferences and Pair your phone while Anywhere is active
- **THEN** both windows show Access (Off / Local network / Anywhere) followed by
  Connection method (Standard / Direct), then Route (the Direct server choices),
  with aligned choices and a same-width Route list marking its selected server

#### Scenario: Find connection details on demand

- **WHEN** the user opens help for a choice in Preferences
- **THEN** its explanation is available; Access help also shows the current
  address when one exists, while the pairing card still shows that address

#### Scenario: Read a recent route measurement

- **WHEN** the Direct server list has just been measured
- **THEN** both windows say that latency was just measured and offer another
  measurement; the measurement origin is available on hover

#### Scenario: Recover from a failed route list request

- **WHEN** the first route request fails, times out, or returns malformed data
- **THEN** both Mac windows show an error and an enabled Retry action even without
  cached routes; requests have a finite deadline and duplicate requests are coalesced
- **AND** reopening a retained window with Direct active explicitly refreshes routes,
  without depending on SwiftUI appearing again
- **AND** a failed refresh preserves the last successful list and measurement time;
  success replaces them and clears the error
- **AND** diagnostics record the failure category and exit status without raw CLI output

#### Scenario: A Direct route moves in one window

- **WHEN** the user confirms a move to another Direct server in either Mac window
- **THEN** both windows show the new route and address, and Pair your phone refreshes
  the pairing code for the new address

#### Scenario: Local access needs no route

- **WHEN** the user selects Off or Local network in either window
- **THEN** both windows hide Connection method and Route while showing the same
  Access choices

### Requirement: Screenshot to an agent from the menu bar

The menu bar app SHALL start a screenshot from a global hotkey (⌥⌘4) and from a button in
the popover's header row, without changing the existing ⌥⌘G palette hotkey. Before
capturing it SHALL check Screen Recording permission; without it, it SHALL request it once
and explain where to grant it, with a button that opens that System Settings pane, and
SHALL NOT capture. It SHALL close the palette and preserve an already open popover during display freezing and selection, including the system fallback, so a region can contain the menu itself. Selection clicks and Escape SHALL belong to the selector. Cancellation or failure SHALL leave the menu open with explicit dismissal available; success SHALL close it before the editor opens. Completion SHALL NOT reopen a dismissed menu, and the next opening SHALL return to transient behavior. It SHALL then freeze
every display and let the user select on the frozen picture: a crosshair in the brand colour,
and a loupe beside the pointer showing the pixels under it magnified, with the pixel under the
hot spot marked. A drag SHALL select a region on one display, cut from the frozen picture at
full resolution. Space SHALL switch to selecting a whole window, captured on its own.
The preview SHALL show the canvas background through transparent window corners, and Copy,
Save and Send SHALL preserve those pixels' transparency in the PNG. A capture
cancelled with Esc SHALL be treated as nothing having happened. When the displays cannot be
frozen it SHALL fall back to the system's interactive capture. The annotation editor SHALL open only after the capture, on the
screen under the pointer, with arrow, line, box, oval, mosaic and text tools, three colours,
three widths, undo and redo, and Esc to cancel; while its canvas has focus, A, L, R, O, M and T
SHALL pick a tool, 1, 2 and 3 a colour, and [ and ] a thinner or thicker width, and those keys SHALL
type as usual in the note and in a text mark. The line SHALL follow the pointer freehand; Shift while dragging
SHALL make it straight, a box a square and an oval a circle. The width SHALL set a line's stroke, a text mark's size and a mosaic's
block size. A mosaic SHALL replace the capture under its rectangle with opaque blocks averaged
from it, on screen and in every export alike, so what was under it cannot be read in the image
that is copied, saved or sent. A drag SHALL redraw only the
marks: the capture SHALL be resampled only when display size or backing scale changes, and drawing SHALL NOT re-render the rest
of the editor. The window's title SHALL name gtmux ("gtmux shot"), with the brand mark before
it. Copy and Save SHALL sit in the window's title bar as icons, with ⇧⌘C and ⌘S, each naming
itself and its key in its tooltip and to accessibility. The key hints SHALL sit directly under
the capture and the composer directly under them, at a fixed height, so the window holds no
empty band and neither a note nor a status line moves the capture. Save's default name SHALL be
short and identify gtmux (`gtmux-shot-MMdd-HHmmss.png`). Copy, Save and Send SHALL export the same flattened image at the capture's full
pixel resolution. Copy SHALL put PNG and TIFF on the pasteboard; Save SHALL write a PNG to a
location the user chooses. Send SHALL go to an agent pane chosen in the editor, defaulting
to the agent pane a terminal showed most recently, then the last target used, then the most
recently active agent, and SHALL happen only when the user presses Send.

#### Scenario: Copy a marked region

- **WHEN** the user presses ⌥⌘4, selects a region, draws a rectangle and presses Copy
- **THEN** the pasteboard holds the region with the rectangle, at the capture's pixel size
- **AND** no pane received anything

#### Scenario: A copy is confirmed beside Copy

- **WHEN** the user presses Copy or ⇧⌘C and the image reaches the pasteboard
- **THEN** a check and "Copied" appear beside Copy in the title bar, without moving Copy,
  Save or the capture, and go away by themselves after a few seconds; a second copy
  restarts that time
- **AND** VoiceOver announces it without moving focus, and the status line still says it
- **WHEN** the copy fails
- **THEN** "Copied" is not shown, and the status line says why

#### Scenario: Hide a token before sending

- **WHEN** the user drags the mosaic tool over a line holding a secret and presses Send
- **THEN** the image the agent receives shows blocks there, each one colour, and the line
  cannot be read; the rest of the capture is unchanged

#### Scenario: Place a corner with the loupe

- **WHEN** the user presses ⌥⌘4 and moves the pointer
- **THEN** a loupe beside it shows the pixels under the pointer magnified, the one under the
  hot spot marked, and the pointer's position; while dragging it shows the selection's size
- **AND** the image the editor opens is exactly the pixels inside the selection

#### Scenario: Cancel the capture

- **WHEN** the user presses Esc during the selection
- **THEN** no editor opens, no file is left behind and no pane is touched

#### Scenario: No Screen Recording permission

- **WHEN** the app lacks Screen Recording permission and the user presses ⌥⌘4
- **THEN** nothing is captured and the app explains how to grant it, with a button that
  opens the System Settings pane

#### Scenario: Keep editing while taking another screenshot

- **WHEN** an editor is open and the user presses ⌥⌘4 again
- **THEN** a new region selection starts and opens an independent editor
- **AND** the earlier document retains its image, annotations, note, target, undo and receipt
- **AND** cancelling or failing the new selection preserves every earlier document
- **AND** selection is serialized and a maximum of eight open editors bounds resource use; reaching this limit explains how to save or close a document without discarding work

#### Scenario: Capture the open menu itself

- **WHEN** the owner starts a screenshot with the menu already open
- **THEN** the frozen display includes the menu and region selection does not dismiss it
- **AND** a successful capture closes the menu before the annotation editor opens

#### Scenario: Cancel a menu capture

- **WHEN** the owner cancels selection with Escape
- **THEN** the menu stays open and an outside click can dismiss it
- **AND** a later opening uses ordinary transient behavior

### Requirement: Sending a screenshot never answers a prompt or sends twice

When Send is pressed the editor SHALL fix the target (pane, session, name) and disable the
picker until the result, which SHALL name that target. Before sending, it SHALL re-read the
target pane. It SHALL refuse with a message, sending nothing, when the pane is gone or its
id now belongs to another session, or the agent is **waiting** on the user, since typed text
and Enter could answer a permission prompt or a question. An agent list that cannot be read
SHALL be reported as such, in the app's language, not as a pane that is gone. A
`refused-waiting` whose evidence says the text was pasted and the Enter withheld SHALL add that
the note and image path may already be in the agent's input box, to check before sending
again; a refusal before the paste SHALL NOT say so, and neither SHALL be retried
automatically. It SHALL send through
`gtmux send --json <pane> --message-file - --attach <png>` and report the result: delivered
or queued as success; a refused draft, a duplicate or an unconfirmed delivery with the
reason, keeping the editor and its image open. It SHALL NOT retry by itself, and its retry
control SHALL tell the user to check the pane first. For a refusal because the agent is
asking, a refusal after the paste, or an unconfirmed delivery, the editor SHALL offer to show
that pane, and SHALL do nothing else on the user's behalf. The target picker SHALL list every
agent pane with its status, mark the one a terminal showed most recently, and mark a pane
waiting on the user without hiding it.

#### Scenario: The agent is waiting on a permission prompt

- **WHEN** the target pane's status is waiting and the user presses Send
- **THEN** nothing is typed into the pane and the editor says the agent is waiting

#### Scenario: The input box has someone's unsent text

- **WHEN** `send` refuses because the pane's input box holds a draft
- **THEN** the editor stays open and says so, and nothing was appended to the draft

#### Scenario: The pane closed while the editor was open

- **WHEN** the target pane no longer exists at Send
- **THEN** the editor says the pane is gone and offers the remaining panes

### Requirement: Desktop conversation settings
The menu bar SHALL show desktop rows in a separate group with the saved policy badge and a per-conversation settings window. Draft changes SHALL NOT alter the saved badge until a successful receipt; failure/conflict SHALL preserve draft choices and offer reload.

#### Scenario: Save
- **WHEN** the user enables HQ follow
- **THEN** notification and knowledge remain off unless independently selected

#### Scenario: Stop
- **WHEN** the user chooses status-only and saves
- **THEN** the primary action stops follow and clears both permissions

### Requirement: Compact desktop follow form
Desktop conversation settings SHALL expose one HQ-follow switch, with notification and knowledge switches grouped below it only when enabled. Identity/scope and capability explanations SHALL each appear once. Editable settings SHALL appear only after a successful initial read, and the fixed footer SHALL offer Cancel and a revision-checked save.

#### Scenario: Initial read fails
- **WHEN** loading conversation settings fails
- **THEN** the form offers reload without presenting default-valued editable settings

#### Scenario: Stop then re-enable before saving
- **WHEN** HQ follow is turned off and back on in the draft
- **THEN** both optional permissions remain off until individually selected

### Requirement: Screenshot editor scales with its window
The editor SHALL prefer the capture's original point size for initial placement,
clamp its window to the current display's usable frame without an arbitrary 85%
limit, and fit its image and annotations proportionally to the live canvas when
the user resizes the window. Exports SHALL keep the original pixel resolution.

#### Scenario: Resize a Retina capture
- **WHEN** the user enlarges or shrinks the editor containing annotations
- **THEN** the image and marks change size together with the same aspect ratio and image coordinates
- **AND** the exported image retains its original pixel size

### Requirement: Screenshot notes support multiline text
Return SHALL insert a newline in the note. Command-Return SHALL request a send
only when sending is available and no input-method composition is in progress.
The note area SHALL have a stable height and scroll long text, so editing a note
does not move the capture. Existing send guards SHALL continue to apply.

#### Scenario: Enter a multiline note
- **WHEN** a user presses Return while writing a note
- **THEN** a newline is inserted without sending
- **AND** Command-Return invokes the same guarded action as the Send button

### Requirement: Upgrade notes are readable once and revisitable
The menu-bar app SHALL show a compact, resizable What's new window after an
upgrade when the user first opens the menu, following the phone's newest-expanded/older-folded version grouping.
Hidden background launches SHALL NOT activate the reading window; a response after
the menu closes SHALL wait for the next opening.
It SHALL show only notes up to the installed app version and provide
a permanent Software update preferences entry. Prose SHALL wrap to the actual
window width and scroll; Return, Escape and window close SHALL dismiss the reader.
The header and footer SHALL remain compact with a plain dismissal action and no
duplicate release-version label. The window SHALL fit measured wrapped content
after loading or disclosure changes, capped at 85% of usable display height.
Longer notes SHALL remain fully scrollable. A user resize or zoom SHALL take
precedence over later automatic sizing, and same-newest-version refreshes SHALL
preserve disclosure state.
It SHALL acknowledge successfully read notes on dismissal, not on fetch start.
First installation SHALL be quiet; downgrade SHALL not lower acknowledgement.
Missing acknowledgement on an existing install SHALL migrate the prior launch
version before the environment check replaces that marker.

#### Scenario: Notes arrive after the reader opens
- **WHEN** an asynchronous read returns notes that wrap across several lines
- **THEN** the window grows to fit the actual content within the display-height cap
- **AND** any content beyond that cap remains reachable by scrolling

#### Scenario: Reader chooses a window size
- **WHEN** the user resizes or zooms the reader and then refreshes the notes
- **THEN** the chosen window size is retained
- **AND** expanded older releases remain expanded when the newest version is unchanged

#### Scenario: Skip several releases
- **WHEN** the installed app is newer than the acknowledged version
- **THEN** the automatic reader includes each unseen version in the latest-30-release
  source range, newest first, without including releases newer than the installed app
- **AND** a source-range gap is disclosed with a release-archive entry

#### Scenario: Fresh install or acknowledged version
- **WHEN** there is no prior launch/acknowledgement, or the current version is at or below it
- **THEN** no automatic reader is shown; the manual entry remains available

#### Scenario: Read fails or is superseded
- **WHEN** the CLI times out, fails or returns invalid version/schema data
- **THEN** acknowledgement is unchanged and manual reading provides Retry
- **AND** a later menu opening retries a failed automatic read at most once per minute,
  without overlapping reads or a background retry timer
- **AND** a successful automatic read is offered once per process; opening manual history
  suppresses further automatic attempts
- **AND** a superseded automatic reply cannot replace a manual history request

#### Scenario: Reopen notes offline
- **WHEN** a valid bilingual receipt for the installed version is cached
- **THEN** the manual reader opens without a network request and changes language
  using the selected block, falling back to the other language when absent

### Requirement: Structured notes reuse the core's authored blocks
`gtmux whatsnew --json` SHALL return schema 1 with `since`, `until`, `limit` (30),
`published_through`, `oldest_available` and newest-first `entries` carrying `version`,
`en` and `zh`. JSON SHALL exclude drafts, prereleases and generated commit subjects.
`--until` SHALL supply an inclusive upper bound; the existing text command SHALL
retain its open upper bound when that flag is absent. Failed reads SHALL return
nonzero rather than an empty successful receipt.

#### Scenario: Installed-version read
- **WHEN** the desktop requests `whatsnew --all --until <installed> --json`
- **THEN** both authored language blocks are returned only for stable releases at or
  below that version, with empty arrays for missing languages

#### Scenario: Existing CLI behavior
- **WHEN** text notes are requested without `--until`
- **THEN** newer published versions remain included as before

### Requirement: Bounded periodic CLI reads

Periodic menu-bar CLI reads SHALL have execution and output bounds and at most one operation per polling lane. Failures SHALL retain the last valid snapshot. Gates SHALL be released after success, launch failure, timeout and invalid output.

#### Scenario: A radar subprocess fails or stalls

- **WHEN** a periodic radar query fails or exceeds its deadline
- **THEN** the last valid fleet remains visible and a subsequent poll can run

### Requirement: Menu survives app-initiated focus changes
The menu SHALL stay visible when Restore opens terminal windows, so its existing progress remains readable. Automatically shown upgrade notes SHALL open alongside the just-opened menu, not replace it. Ordinary menu presentations SHALL retain transient behavior. A protected presentation SHALL still close on an outside click, Escape in the menu, status-item toggle or another explicit navigation action. Closing or completing an operation SHALL NOT reopen a dismissed menu or activate it over the terminal. Protection and event monitors SHALL end when the menu closes.

#### Scenario: Restore activates a terminal
- **WHEN** Restore starts from an open menu and terminal activation changes focus
- **THEN** the menu remains visible with the existing restore progress
- **AND** an explicit dismissal stays dismissed even when Restore completes

#### Scenario: Automatic notes become ready
- **WHEN** upgrade notes become ready while the menu is open
- **THEN** the reader and menu remain visible together
- **AND** interacting with the reader does not dismiss the menu
- **AND** a reply arriving after menu dismissal waits until the next opening

### Requirement: Local owners can inspect access history
Preferences SHALL offer an Access history window near paired-device management. The bounded resizable window SHALL consume the CLI access projection, support refresh and earlier pages, and keep loaded records after a read failure. Names/platform SHALL remain descriptive and HTTP acceptance SHALL NOT claim agent completion. Records SHALL use compact date-grouped log rows with inline identity/platform/IP/method/duration metadata, selectable text and Copy record, without per-record disclosures. Local 24-hour times SHALL include seconds; day headings SHALL follow the selected UI language, independently of the system locale.
The window SHALL offer Logs/Sources and exact device-ID, operation and outcome filters using the core reader. Source summaries SHALL open matching logs while preserving other filters. Incomplete summaries SHALL be labelled and manually continuable; old-query responses SHALL not overwrite current results.

#### Scenario: Local history cannot be read
- **WHEN** the CLI read fails
- **THEN** the window offers retry without presenting the failure as empty history

#### Scenario: Scanning compact access records in Chinese
- **WHEN** the owner opens access history with the Chinese UI on an English-language system
- **THEN** dates are Chinese, each local time includes seconds, and same-day rows share a date heading
- **AND** full device identity, target, metadata and HTTP outcome are readable without expanding a row
- **AND** pagination preserves source order and does not repeat the same-day heading

#### Scenario: Changing a device filter
- **WHEN** a slow older query completes after a new filter
- **THEN** only the new query is shown and unsupported filtering is not presented as success

#### Scenario: External-only history and accessible recording rules
- **WHEN** the owner opens the window without custom filters
- **THEN** the query explicitly requests external origin, requires a matching echo even for the baseline view, and rejects rows/groups outside that origin
- **AND** local tool and unidentified-source history do not fill rows or source options
- **AND** a labelled keyboard-accessible Recording rules button opens coverage, sampling, retention and request-result explanations without requiring hover

### Requirement: HQ workspace provides readable typography and classified activity
The full HQ window SHALL use a scoped reading type scale rather than compact menu-popover sizes: body and record titles at 15pt, sidebar labels at 14pt, metadata/code at least 13pt, and larger section/page headings. Sidebar category names SHALL not be smaller or fainter than child navigation labels. Markdown, native input, associated conversation cards and archive forms SHALL follow the same hierarchy without changing unrelated windows. Parallel Export/Import controls SHALL use the same 14pt regular-size style. Knowledge action labels SHALL remain intact in a horizontal row or a responsive vertical list, and audience metadata SHALL not be repeated. Knowledge disclosures SHALL use standard symbols with accessible expansion state, and wide prose SHALL remain within a readable column.

Existing action kinds SHALL be classified as instruction delivery, updates, matter/conversation organization, supervision, knowledge or maintenance, with an Other fallback. Workspace actions and journal events SHALL share a local-calendar, 24-hour timeline ordered by recorded time, with stable ties that do not assert cross-source causality. Only adjacent workspace actions with the same explicit matter ID within five minutes SHALL be grouped; grouping SHALL preserve every source record. Rows SHALL use semantic symbols, expose the category in accessible text, and support filtering the loaded records by category without changing chronology, joining groups across hidden unrelated records or mutating stored data. Full source text, exact time and IDs SHALL remain inspectable in a bounded sheet. Missing titles/times SHALL NOT be invented. Counts SHALL describe matching loaded source records; a clickable explanation SHALL state source limits and distinguish recorded actions from task completion. Unknown kinds SHALL remain available in All and Other. Failure outcomes SHALL remain distinguishable from successful historical records.

#### Scenario: A reader filters activity
- **WHEN** the reader selects an activity category
- **THEN** matching workspace and journal records remain in unified recorded-time order and the loaded record count is shown
- **AND** returning to All restores every record, including unknown kinds

#### Scenario: Reading a full HQ window
- **WHEN** the reader opens the sidebar, conversation, resources or composer
- **THEN** the scoped reading sizes are used and the compact menu typography remains unchanged

#### Scenario: Related actions are separated by another matter
- **WHEN** two actions on one matter have an unrelated action between them
- **THEN** filtering out the unrelated action does not combine the two groups
- **AND** every remaining source record can still be inspected

#### Scenario: Archive controls and explanations
- **WHEN** the reader opens Knowledge
- **THEN** Export and Import use matching text size and control size
- **AND** clicking HQ archives opens readable archive details without requiring hover

### Requirement: Screenshot delivery owns the editor until its receipt
While sending, a centered gtmux delivery panel SHALL cover the blurred, inactive
editor and identify the captured destination and terminal-confirmation state.
Notes, annotations, target selection, export controls and keyboard/undo routes
SHALL all be unavailable; close SHALL be disabled while sending. Copy SHALL NOT
replace delivery state. Confirmed sent/queued results SHALL remain locked until
the existing automatic close, which SHALL target only that editor. Every refusal,
failure or unconfirmed receipt SHALL restore editing with the note and marks
preserved, without automatic retry. The panel SHALL NOT claim task completion.
Progress SHALL respect reduced-motion and reduced-transparency preferences.

#### Scenario: Export and undo during a send
- **WHEN** the user invokes Copy, Save, Undo or Send again while delivery is pending
- **THEN** no export, edit, extra delivery or status overwrite occurs
- **AND** the original undo history remains usable after a failed receipt

#### Scenario: A late success belongs to an older editor
- **WHEN** a successful editor schedules its close and another editor opens
- **THEN** the old close cannot dismiss the newer editor

### Requirement: Gear menu exposes frequent actions
The gear menu SHALL contain Open local workspace, Environment check, Settings, Add Server, Connect Devices to This Mac, Check for updates and Quit.
It SHALL NOT duplicate What's new or Environment check entries. Upgrade notes SHALL
remain automatically presented and manually accessible in Software update preferences;
post-update environment checks SHALL retain their existing flow.

#### Scenario: Open the gear menu
- **WHEN** a user opens the menu
- **THEN** the existing workspace, environment and settings actions remain available and the two directions of pairing are separate

### Requirement: Reuse the running core radar without changing refresh cadence

The menu bar SHALL prefer an authenticated loopback snapshot of the running serve for its normal agents poll. Serve SHALL share one single-flight producer snapshot across HTTP and SSE readers for at most 1.5 seconds, retaining at most 4 MiB, without exposing mutable cached storage or crossing profile homes. The menu bar SHALL require a fresh running status file and a saved owner credential, reject redirects and oversized or malformed responses, and fall back to the existing fresh CLI reader on failure with a bounded retry interval. Explicit CLI/native-home overrides SHALL retain their standalone reader. Other CLI reads and the configured poll cadence SHALL remain unchanged.

#### Scenario: Multiple surfaces read the same radar

- **WHEN** the menu bar, HTTP and SSE readers request within the shared snapshot interval
- **THEN** they reuse the same core collection without a second menu-bar subprocess

#### Scenario: The service is stale or unusable

- **WHEN** serve status is stale, the request fails, or its response is invalid
- **THEN** the menu bar reads the standalone CLI and retries the shared service after its cooldown

### Requirement: Balanced built-in DeepSeek identity mark

The Mac shared icon reader SHALL add 10% white inset on each edge of the built-in DeepSeek whale without changing its official geometry, avatar frame or status badge. Custom icon hints SHALL retain their original layout.

#### Scenario: DeepSeek shares a list with Codex and Claude
- **WHEN** the Mac renders the built-in DeepSeek icon in an agent avatar
- **THEN** its mark has comparable visual weight inside the shared frame
- **AND** a custom icon is displayed without the built-in inset

### Requirement: External groups can be folded
Both non-tmux groups SHALL provide a whole-header Show/Hide button with a chevron and retained count, matching the existing status-group interaction. Each group's collapsed choice SHALL persist independently of other groups and survive popover reopen. Collapsed groups SHALL omit their rows from the flattened list while keeping their header visible.

#### Scenario: Fold external sessions
- **WHEN** the user folds the external-session group
- **THEN** its header and count remain, its rows disappear, and status and elsewhere groups retain their own choices

#### Scenario: Reopen and unfold
- **WHEN** the popover is reopened after folding a non-tmux group
- **THEN** it stays folded until the user unfolds it

### Requirement: Restore availability follows tmux recovery work

The menu bar SHALL use the core's read-only pending restore plan independently
of radar agent counts. The plan SHALL include saved sessions missing from tmux
and live sessions with no attached client, including plain shells without a save.
It SHALL exclude already attached sessions and external conversation histories.
Live detached entries SHALL use current window/pane counts and SHALL NOT promise
resumption of conversations from an older save. The complete saved-plan CLI
preview SHALL retain its existing behavior.

The app SHALL refresh this plan at launch, on its 25-second slow timer, when the
menu opens, and after restore exits; the fast radar poll SHALL NOT read the plan.
Overlapping plan reads SHALL be coalesced. A missing tmux server SHALL be known
empty topology; other query failures SHALL remain unknown and retain a quiet
restore fallback. A known empty pending plan SHALL hide the row. An active
restore SHALL keep its progress row visible as sessions reappear.

#### Scenario: External histories survive reboot

- **WHEN** external agent histories exist and saved tmux sessions are missing
- **THEN** Restore is visible and its preview lists those missing tmux sessions

#### Scenario: Only part of the working set has returned

- **WHEN** one saved session is attached and another is missing or detached
- **THEN** Restore remains visible and lists only the remaining recovery work

#### Scenario: The entire working set is connected

- **WHEN** every saved session is live and every live session has an attached client
- **THEN** the restore row is hidden after a successful availability read

#### Scenario: A topology read fails

- **WHEN** tmux returns an unexpected error or malformed response
- **THEN** the app treats the plan as unknown rather than hiding Restore or claiming all saved sessions are missing

### Requirement: Local browser workspace action
The menu bar SHALL expose a localized local workspace action at the bottom of the panel. Local workspace, new session, environment-check and remote actions SHALL share a consistent system action type scale; local workspace SHALL use a window icon distinct from remote access. It SHALL open the browser on 127.0.0.1 using a single-use enrollment code, reuse an existing serve, or start a loopback-only app-owned child. App termination SHALL stop only that child. A remote access change from the app SHALL release that child before starting a managed service.

#### Scenario: Manage agents without a tunnel
- **WHEN** the user chooses Open local workspace
- **THEN** the browser opens an authenticated local agent workspace without enabling a tunnel or changing existing remote service settings

### Requirement: Consistent native pairing delivery
Both native pairing entry points SHALL use shared components for the owner access explanation, measured reachability, the app QR with scan guidance, full selectable browser link and terminal command, and code renewal countdown and refresh. Both SHALL use one-time enrollment codes from PairStore, preserve route controls and existing renewal behavior, and SHALL NOT add a terminal command to guest share delivery.

#### Scenario: Pair from either native entry
- **WHEN** the user opens the standalone pairing window or the pairing sheet
- **THEN** the same pairing code can be used through the app, browser or terminal, with the same explanatory and renewal controls

### Requirement: A completed screenshot export ends its editing task
A screenshot editor SHALL close after the marked image is successfully copied or saved. Cancelled or failed exports SHALL preserve editing. The user's saved file SHALL survive temporary capture cleanup, including when its path matches a temporary capture name. A late save callback SHALL NOT close a newer editor.

#### Scenario: Copy or save succeeds
- **WHEN** the image reaches the clipboard or is successfully written to the chosen path
- **THEN** the editor closes without a discard confirmation
- **AND** the exported image remains available

#### Scenario: Export fails or is cancelled
- **WHEN** copying fails, writing fails, or the save sheet is cancelled
- **THEN** the image and annotations remain available in the editor

### Requirement: Visible restore outcomes and detached session meaning

The menu-bar Restore action SHALL retain in-progress exclusion and capture a bounded completion outcome off the main thread. Failure SHALL remain visible, including with an empty pending plan, and a new attempt SHALL clear the prior error. All-detached plans SHALL describe opening sessions in the terminal, distinguish them from saved missing sessions, and state that current sessions remain open.

#### Scenario: A restore command fails before opening a tab

- **WHEN** the application restore command exits unsuccessfully
- **THEN** the user sees a failure indication and can retry rather than receiving an unchanged silent button

### Requirement: Screenshot delivery feedback is prompt and translucent
After a verified successful receipt the screenshot editor SHALL close promptly
without a one-second success dwell. Sending SHALL keep the captured image visible
under a blurred, translucent backdrop with legible foreground feedback, honoring
the system's reduced-transparency setting. Failed or uncertain outcomes SHALL keep
their existing recovery behavior and SHALL NOT be reported as delivered.

#### Scenario: A successful receipt belongs to the current editor
- **WHEN** screenshot delivery confirms success
- **THEN** the current editor closes within the short feedback interval and a late
  completion cannot close a newer editor

#### Scenario: Delivery is unconfirmed
- **WHEN** the result is uncertain or failed
- **THEN** the editor retains the image, note and recovery controls

### Requirement: Screenshot receipts distinguish active input from next-turn queues
The screenshot sender SHALL require explicit attachment ingress rather than infer intent from a quoted upload path. It SHALL offer native image inputs to the exact active Codex turn only when its verified existing backend exposes direct-input capability, no pending input/approval flags and a bounded metadata-only active turn ID. It SHALL retain the addressed home/thread/backend checks and revalidate the destination immediately before mutation. Ordinary text and HQ input SHALL retain queue semantics. Older unsupported backends MAY use the original queue; uncertain or rejected mutations SHALL NOT be replayed through another path. No queued input SHALL be deleted, reordered, started or resubmitted by this operation.

#### Scenario: Supplement a long-running task
- **WHEN** the owner sends a new screenshot to an eligible working Codex session
- **THEN** the backend request includes the exact expected active turn and stable user-message ID, with text and image inputs
- **AND** feedback describes current-task acceptance without claiming task completion

#### Scenario: Queue acceptance is not terminal visibility
- **WHEN** only next-turn queue acceptance is confirmed
- **THEN** the screenshot feedback says queued and waiting for the next turn, without claiming terminal receipt
- **AND** contradictory, nonzero-success or unknown receipts keep a recoverable editor rather than reporting success

### Requirement: Screenshot target selection uses session identity and keyboard search
The screenshot target chip and picker SHALL show the same primary session title as the menu bar, with agent, tmux session and pane ID as secondary disambiguating context. The picker SHALL focus a search field when opened, support case/width/diacritic-insensitive token and ordered-subsequence matching, and retain stable ordering for tied scores. Arrow keys SHALL highlight a visible result, Return SHALL select that result, and Escape SHALL dismiss the picker. Input-method composition SHALL remain text input. Searching SHALL NOT send a screenshot or invoke annotation shortcuts. A changed target session SHALL require explicit reselection rather than silently following a reused pane ID.

#### Scenario: Find a session without the mouse
- **WHEN** the owner types a title abbreviation, project name or pane ID in the picker
- **THEN** matching sessions display their menu-bar titles and distinct locations
- **AND** arrows and Return select only a visible matching row; an empty result cannot select a hidden row

### Requirement: Screenshot refusal feedback identifies evidence accurately
A generic refused-waiting receipt SHALL NOT itself prove a pending human decision. Only explicit approval/menu evidence SHALL use that explanation. Known pre-mutation connection and target refusals SHALL say not sent and preserve the screenshot and note. Unknown receipts SHALL remain unconfirmed without automatic retry. A duplicate guard SHALL describe a matching send record, not assert that delivery succeeded. Diagnostics SHALL include a bounded stable reason code and preflight/dispatch stage, never message text or image paths.

#### Scenario: A missing native frontend is not an approval prompt
- **WHEN** an explicit refusal reports codex-frontend-unavailable
- **THEN** the editor says the input connection is not ready, not that a human request needs answering
- **AND** the user can view the session or keep editing, with no alternate-channel resend

### Requirement: Branded progress follows cross-surface focus motion
The shared branded progress mark SHALL use the same fixed three panes, geometry
and1.8s top-right/bottom/top-left cyan cycle as App/Web. Reduced motion or an inactive
scene SHALL render static top-right cyan; unmount SHALL end its scheduled updates.
HQ loading wrappers SHALL expose their label once and hide decorative panes.
Static identity art, native system progress controls and agent-working rings SHALL
retain their separate semantics.

#### Scenario: Reduced motion or inactive scene
- **WHEN** the branded loading view is reduced-motion or inactive
- **THEN** it keeps the static top-right focus without a repeating timeline

### Requirement: Non-color status within the brand mark
The status item SHALL retain the three-pane brand and include distinct non-color
symbols in its lower pane: pause for waiting, a static ring for working, and a check
for idle. Empty or running-only SHALL retain a neutral grid. The enabled awake modifier
SHALL remain separate and SHALL NOT obscure the status symbol. Count/display policy
SHALL remain unchanged. Actual tinted-wallpaper and constrained-menu-bar acceptance
SHALL be recorded separately from image-rendering tests.

#### Scenario: Color information is unavailable
- **WHEN** the mark is rendered without its RGB state tint in either theme
- **THEN** waiting, working and idle retain distinct geometry
- **AND** enabling the awake modifier preserves those differences

### Requirement: Off-main CLI work, sleep awareness, and independent surface visibility
The menu-bar app SHALL read notification reply options, render notification badge attachments, refresh `tab-alert`, and poll `PaneBrowserStore` (`AgentRefreshGate` + bounded `capturePoll`) off the main thread. `AppDelegate` SHALL pause `awakeTimer` and `tabOrderTimer` while displays sleep, gate remote-client and share refreshes on popover visibility, and give the popover and `PaneBrowserController` independent `SurfaceVisibility` states so closing one surface never stops animations in the other.

#### Scenario: Closing All Panes while the popover stays open
- **WHEN** `PaneBrowserController` closes while the menu-bar popover is visible, or an input notification arrives
- **THEN** only the pane browser's `SurfaceVisibility` turns off, and `NotificationManager` resolves `gtmux options` off-main before posting on the main actor

### Requirement: Surfaced share errors, distinct errored Command Palette group, and minimum symbol size

The macOS menu-bar app SHALL surface localized `ShareStore.lastError` in `NewShareSheet` and `PreferencesView`, distinguish errored idle sessions from normal idle sessions in `CommandPaletteView` with unique IDs and amber `ERRORED` / `出错` styling, resolve prompt avatars from the sender's agent family name, enforce ≥12pt SF Symbols on single-line modifiers, and label `session` quotas as `5h limit` / `5 小时额度`.

#### Scenario: Command Palette lists both an errored session and an idle session

- **WHEN** the user opens Command Palette while at least one session is in an errored idle state and another is normally idle
- **THEN** the two groups carry distinct SwiftUI identifiers and the errored group header renders as `ERRORED` / `出错` in the errored status color

### Requirement: Mac HQ Usage supports agent scope selection, tailored limit cards, and comparison

`HQUsageView` and `HQUsageAccounts` on macOS SHALL provide persistent agent visibility selection and quick scope chips, structured per-agent limit cards with headroom and reset pace, and a comparative analysis block matching the mobile information hierarchy.

#### Scenario: Mac HQ Usage scopes and compares selected agents

- **WHEN** the user selects or hides agents in the macOS HQ Usage view
- **THEN** limit cards, activity charts, comparative share rows, insights, and session rows scope to the active selection and persist hidden-agent choices in `UserDefaults`

### Requirement: Mac Command Palette provides IME-safe keyboard routing and top-anchored pointer-display layout
`CommandPaletteController` and `CommandPaletteView` SHALL pass keys through during IME composition, support `Ctrl+N`/`Ctrl+P`, clear a non-empty query on first `Escape`, re-focus search on every open, and keep selection stable across refreshes. Plain `1–9` replies SHALL fire only for loaded waiting options when empty. The panel SHALL open on the pointer display, anchor its top edge while resizing, and own its `SurfaceVisibility`.

#### Scenario: User types CJK with IME and filters agents on a secondary display
- **WHEN** the user opens `⌘⌥G` on a secondary display, composes Chinese text with an IME, filters to one result, and presses `Escape` twice
- **THEN** IME keys pass through without jumping or closing, the panel stays top-anchored on the pointer display, the first `Escape` clears the query, and the second `Escape` hides the panel

### Requirement: Mac Command Palette covers HQ, watched/external sessions, row modifiers, and quick commands
`CommandPaletteView` and `PaletteModel` SHALL surface HQ, watched panes, external/native sessions, and built-in quick commands (`>` mode, keyword search, and empty-fleet fallback) with relevance-ranked search. Rows SHALL show `waitingRowTint`, `errored`, `bg`, `detached`, `latest`, section counts, `⌘1–9` keycaps, calibrated light/dark borders, `⌘⏎` secondary open, and safe `⌘C` pane copy.

#### Scenario: User accesses HQ, watched/external sessions, and quick commands from Command Palette
- **WHEN** the user searches `hq`, an external/watched session, or a quick command (or prefixes with `>`) in `⌘⌥G`
- **THEN** matching sessions and quick actions appear ranked by relevance, `⏎` runs the primary action, `⌘⏎` opens HQ Workspace or the desktop conversation reader when applicable, and `⌘C` with no text selection copies the selected pane identifier

### Requirement: Menu-bar header summary aligns with visible sections and HQ card stays calm on alerts
`MenuView.summaryText` SHALL report counts matching visible sections below (separating `waiting`, `errored`, `working`, `idle`, and `external`/`elsewhere` sessions). When collapsed on a red machine tier, the HQ card SHALL show a single inline red machine alert row instead of auto-expanding routine rows, hide duplicate banner doors when expanded, and open HQ Activity on `HQ acts` click.

#### Scenario: Fleet with errored, working, idle, and external sessions
- **WHEN** the popover renders 1 errored, 2 working, 3 idle tmux agents, and 2 external sessions
- **THEN** the header summary shows `1 errored · 2 working · 3 idle · 2 external` (localized in zh/en) matching every section header count below

### Requirement: Menu-bar footer tiers health alerts and adds hover, search shortcuts, and agent context menu
`MenuView` SHALL show a full environment banner only while checking, failed, or with blocking issues, collapsing advisory-only findings into a compact footer badge, keep the `macwindow` local workspace button compact on the bottom bar, and render `vX.Y.Z`. Controls and readable external rows SHALL show hover feedback, `/` and `⌘F` SHALL open search, `Ctrl+N`/`Ctrl+P` SHALL navigate, and tmux rows SHALL offer a context menu.

#### Scenario: Advisory-only doctor findings and targeted agent screenshot
- **WHEN** environment health reports only non-blocking recommendations and the user right-clicks a tmux agent row
- **THEN** the footer shows a compact advisory badge instead of a full-width banner, and the row context menu offers copy pane ID, copy session name, targeted screenshot preselecting that pane, and local workspace

### Requirement: macOS Settings uses tabbed navigation, refreshes on reopen, supports standard shortcuts, and surfaces toggle errors
The macOS menu-bar Settings window SHALL be titled `gtmux Settings` / `gtmux 设置` (updating live when Language changes), organize sections as searchable sidebar tabs with direct entries for servers, devices and sharing, refresh all backing stores on every window reopen, support standard `⌘W` and `⌘,` shortcuts, and surface inline errors or system-approval guidance when stateful toggles fail.

#### Scenario: Reopening the retained Settings window refreshes backing state
- **WHEN** the Settings window is closed and reopened via `PreferencesController.show`
- **THEN** the refresh trigger increments so remote access, paired devices, sharing, server mode, notifications, diagnostics, and launch-at-login status re-sync with live system state

### Requirement: Conditional macOS Menubar server switcher with honest remote actions
The macOS menu-bar popover SHALL hide its server switcher when no remote servers are paired, SHALL display a compact server switcher bar once at least one remote server is paired via local `gtmux serve`, SHALL poll the selected remote's agents through `/api/remote/<id>/api/agents`, and SHALL handle remote session clicks honestly by opening the local Web view targeting that remote server and pane while keeping local-only footer controls scoped to This Mac.

#### Scenario: Menubar hides server switcher on single-machine setups
- **WHEN** `/api/remotes` reports zero connected remote servers
- **THEN** `MenuView` renders no server switcher bar and behaves identically to single-host mode

#### Scenario: Selecting a remote server in Menubar loads remote agents and routes clicks to Web or gtmux attach
- **WHEN** the user switches the Menubar server bar from This Mac to a paired remote (`bwh`)
- **THEN** `AgentStore` fetches agents from `/api/remote/bwh/api/agents`, shows a clear offline message if unreachable, and clicking a remote session opens `/?server=bwh#pane=<paneID>` in the browser instead of attempting a local terminal focus

### Requirement: Low-churn menu-bar polling, sleep pausing, and local serve reuse
`GtmuxBar` SHALL pause resource and server-mode timers on sleep, reuse one ephemeral `URLSession` for local serve reads, decode polled `[Agent]` payloads once, suppress unchanged `@Published` updates, read `/api/resource` and `/api/awake` via local serve with CLI fallback, and pace `awakeTimer` to 2 FPS.

#### Scenario: Unchanged polls and sleep avoid background churn
- **WHEN** consecutive `AgentStore` or `ServerModeStore` polls decode identical snapshots or macOS enters sleep
- **THEN** no redundant `@Published` update fires and background resource/awake polling timers stop until wake

#### Scenario: Shared local HTTP client serves agents, resource, and awake with fallback
- **WHEN** local `gtmux serve` is running and `GtmuxBar` polls agents, resource, or server mode
- **THEN** requests reuse one ephemeral `URLSession` without spawning CLI processes and fall back to CLI commands if serve is unavailable

### Requirement: macOS HQ Workspace presents Situation Board as a first-class interactive briefing
The macOS menu-bar app SHALL expose Situation Board (`"Situation Board"` / `"态势板"`) directly in the HQ Workspace sidebar and render an interactive executive briefing (KPI strip, freshness bar, search/filter, lifted Decisions, clickable live pane cards with `focus(_ pane:)`, chronological handoff timeline with stable fold IDs, collapsible standing context, and Raw toggle) within a bounded centered reading column (`<= 920pt`).

#### Scenario: Opening Situation Board on macOS shows live posture immediately and preserves fold state across polls
- **WHEN** the user selects Situation Board from the macOS HQ Workspace sidebar
- **THEN** pending decisions are lifted at the top, active/attention panes render as full-row clickable status cards that focus the target pane on click, search filters panes and handoffs in place, and periodic 20-second polls preserve the user's expanded/collapsed section state using content-derived IDs rather than positional indices

#### Scenario: macOS Markdown renderer handles strikethrough and line breaks cleanly
- **WHEN** board prose or table cells contain `~~strikethrough~~` or `<br>` tags
- **THEN** `Markdown.swift` renders strikethrough styling and line breaks rather than leaking literal syntax tokens

### Requirement: Modular screenshot engine with low-latency Route-A Auto window and area capture
Core screenshot capture, annotation, scrolling stitch, and sensitive-text scanning SHALL live in an independent `GtmuxScreenshot` Swift library target. Interactive capture SHALL cache `SCShareableContent`, freeze displays in parallel, and default to Auto selection (hover highlights window, click captures window, drag enters area + loupe and opens editor on mouse-up) with Space pan, arrow nudge, Tab cycling, and D self-timer.

#### Scenario: Natural Auto click-for-window and drag-for-area selection
- **WHEN** the user triggers interactive screenshot capture and clicks a highlighted window without dragging
- **THEN** that window is captured cleanly and opened in the editor
- **WHEN** the user drags beyond the drag threshold on a display
- **THEN** selection transitions seamlessly to area mode with the pixel loupe and opens the editor immediately on mouse-up

### Requirement: Contextual annotation bar with editing, counters, highlighter, privacy redaction, crop, and vertical scrolling capture
The screenshot editor SHALL provide a contextual toolbar with `Select` (move, restyle, Delete), `Arrow`, `Line`, `Rect`, `Ellipse`, `Highlight`, `Text`, `Counter`, unified `Privacy` (`Redact` + `Mosaic` + on-demand secret scan), undoable `Crop`, six colors, and persisted defaults (without Spotlight or Magnifier). Users SHALL also launch vertical scrolling capture from the overlay with auto-scroll/manual takeover and direct editor handoff.

#### Scenario: Editing existing marks and running vertical scrolling capture
- **WHEN** the user draws annotations, switches to Select, moves a mark, and deletes another
- **THEN** the remaining mark moves cleanly, the deleted mark is removed with full Undo/Redo support, and exported pixels match the canvas
- **WHEN** the user completes a vertical scrolling capture
- **THEN** the stitched image opens directly in the existing screenshot editor ready for annotation and agent delivery

### Requirement: Native remote host management in Preferences

The macOS app SHALL offer Add Server in its menu even before the first pairing and in Preferences under Remote servers alongside the remote host list, online status and confirmed removal. Both entries SHALL open the same link-first AddRemoteHostSheet. The opposite action SHALL explicitly allow devices to connect to this Mac. The pairing window SHALL label the copyable browser URL as a pairing link. All mutations SHALL use local gtmux serve without persisting remote secrets in the app.

#### Scenario: Add a server with a trusted link

- **WHEN** a user pastes an owner pairing link
- **THEN** show its destination without credentials and require confirmation before POST /api/remotes
- **AND** allow viewing sessions or finishing without changing selection after success

#### Scenario: Manual setup and recovery

- **WHEN** the user needs a manual connection
- **THEN** provide address, pairing code or token and an optional name without requiring them for a complete link
- **AND** reject guest links, offer a way to open an existing server without redeeming another code and allow explicit re-pairing
- **AND** give actionable localized recovery for invalid codes or failed connections without reflecting secrets

#### Scenario: Adding and removing a remote host through local serve

- **WHEN** the user adds a host in Preferences and later confirms removal
- **THEN** use DELETE /api/remotes and refresh the list

### Requirement: Contextual remote setup guide and aligned mobile pairing hint

`AddRemoteHostSheet` SHALL include contextual `macOS` and `Linux` setup instructions with
copyable commands, and `PairingCodeContent` SHALL update its mobile hint to
`Get Started → Pair via QR Code` / `开始连接 → 扫码配对` to match the progressive mobile
onboarding flow.

#### Scenario: Contextual OS instructions and updated mobile pairing hint

- **WHEN** the user toggles `macOS` or `Linux` in `AddRemoteHostSheet`
- **THEN** concise setup steps and 1-tap copyable commands appear for that platform
- **AND** `PairingCodeContent` displays `Get Started → Pair via QR Code` / `开始连接 → 扫码配对`

### Requirement: Dynamic inline unread review markers and review flag actions in macOS menu bar

The macOS menu bar app SHALL decode `needs_review`, `review_source`, and `review_at` on `Agent` rows and keep flagged sessions inside their existing execution-state sections (`Waiting`, `Errored`, `Working`, `Idle`) without creating a standalone `Needs review` section. Flagged `Idle` rows SHALL sort first by `review_at` descending with auto-dot vs `bookmark.fill` badges, show `Clear all / 全部已看` on the `Idle` header when unread items exist, and fire `auto_clear` on click.

#### Scenario: Needs review section grouping, indicators, and auto-clear on focus

- **WHEN** an idle pane has `needs_review: true`
- **THEN** it stays in **Idle** sorted ahead of read idle panes with its unread dot or manual bookmark badge, and the **Idle** header exposes **Clear all / 全部已看**
- **AND** clicking an `"auto"` flagged pane fires `auto_clear`, while clicking a `"manual"` pane preserves its bookmark
- **AND** when no panes are flagged unread, no **Clear all** button is shown

### Requirement: Mac Command Deck adapts responsively to display dimensions with dual-pane context preview
`CommandPaletteController`, `CommandPaletteView`, and `PaletteLayout` SHALL size panel width and body height relative to the target display's `visibleFrame` and measured `ChromeHeight`. Displays at least `960pt` wide SHALL default to a dual-pane layout toggleable via `⌘\` and persisted in `UserDefaults`, collapsing to single-pane on narrower screens. The right pane SHALL show live digest context and waiting reply options without shifting left-list height.

#### Scenario: Wide display vs narrow display opening Command Deck
- **WHEN** the user opens `⌘⌥G` on a `1728×1080` display and then on a `900×700` display
- **THEN** the wide display opens a top-anchored dual-pane deck sized proportionally to `visibleFrame` with live preview on the right, while the narrow display collapses to a single-pane layout within screen margins

### Requirement: Mac Command Deck aligns section ordering with menu bar and surfaces HQ Attention

`PaletteModel` and `CommandPaletteView` SHALL match the menu-bar section order: `HQ`, `HQ Attention` (Blocking then Proposals when non-empty), `Needs you`, `Errored`, `Working`, `Idle` (unread sessions sorted first with inline badges), `Watched`, `Elsewhere`, `External sessions`, and `Quick actions`. Flagged sessions SHALL support `⌘U`/`⌘⇧U` and `auto_clear` on jump. Empty opens SHALL focus the highest-priority actionable entry and keep unread idle rows above any collapsed `Idle` tail.

#### Scenario: User triages HQ Blocking matters, Proposals, and Needs review sessions from Command Deck

- **WHEN** the user opens `⌘⌥G` with a waiting session, an HQ Blocking matter, an HQ Proposal, and an unread idle session
- **THEN** sections render in menu-bar order without a separate `Needs review` section, the unread session appears at the top of **Idle** with its inline badge, initial focus lands on the waiting session, `⏎` opens an HQ matter in HQ Workspace, `⌘⏎` jumps to its linked pane, `⌘Y`/`⌘D` acts on a Proposal, and `⌘U`/`⌘⇧U` manages review flags

### Requirement: Mac Command Deck supports scope slicing, section jumping, inline quick reply, Pinyin search, and MRU switch
`CommandPaletteKeyRouter`, `PaletteModel`, and `PalettePinyinSearch` SHALL support `Tab`/`⇧Tab` scope cycling (`All`, `Attention`, `Working`, `HQ`), prefix filters (`!`, `?`, `>`, `%`), `⌥↑`/`⌥↓` section jumping, `⌘R` inline quick-reply delivery to tmux panes without switching windows, Chinese Pinyin full and initials search matching, and `⌘L` switching to the previously visited session while keeping IME composition keys untouched.

#### Scenario: Keyboard-only triage using Tab slice, Pinyin search, inline reply, and MRU switch
- **WHEN** the user cycles slices with `Tab`, types `rc` to find a session titled `日常更新`, presses `⌘R` to send a one-line reply, and later presses `⌘L`
- **THEN** `Tab` narrows visible rows to the active slice, `rc` matches `日常更新` via Pinyin initials, `⌘R` delivers the reply without stealing focus, and `⌘L` jumps to the previously visited session

### Requirement: Resizable environment report

Environment Check SHALL allow normal AppKit edge and corner resizing in both dimensions while maintaining a readable minimum and scrollable content.

#### Scenario: Changing the report window size

- **WHEN** a report is resized or refreshed
- **THEN** the hosting view follows the content bounds without imposing the report's ideal size on the window

### Requirement: Searchable settings navigation
Settings SHALL provide local search across visible categories and setting names and use sidebar navigation where space allows. Existing routes and access restrictions SHALL be preserved.

#### Scenario: Locate a setting
- **WHEN** a person enters a setting name
- **THEN** show matching groups and their controls or a clear empty state and a way to restore navigation

#### Scenario: Adapt to the available window
- **WHEN** settings opens or the usable space changes
- **THEN** the active detail remains readable and controls remain accessible without horizontal scrolling

# Remote Access Specification

## Purpose

Expose the agent radar and authorized controls to remote consumers through HTTP+SSE.
Paired owners can manage tmux work, including terminal input and session creation;
guest links remain limited to the panes and input scope granted by the host.

## Requirements

### Requirement: Attachments obey the caller's pane input grants

`POST /api/upload` SHALL apply the same host input consent, grant freshness and
per-link input allowlist as `/api/send` before parsing or saving a guest upload.
Guests SHALL name the target pane in the `id` query parameter; missing or denied
targets SHALL return `403`. Multipart fields SHALL NOT override that target.
Owners and paired devices SHALL retain uploads without a pane parameter.

#### Scenario: A guest has view permission only

- **WHEN** the guest uploads for a pane it may view but not type into
- **THEN** the server returns `403` without invoking the upload dependency

#### Scenario: A different link has input permission

- **WHEN** a guest targets a pane allowed only for another link
- **THEN** that other link's grants do not authorize the upload

#### Scenario: Authorized attachment or legacy owner client

- **WHEN** the host consents and the guest names its own current input-allowed pane
- **THEN** the attachment is saved under the existing uploads directory
- **AND** an owner or paired device can still upload without the query parameter

### Requirement: Browser interactions preserve their target and access boundary

The Web mirror SHALL bind roster and focused-pane reads to the requesting view
and credential. After navigation, a mode change or access loss, earlier responses
SHALL NOT update the new view or expire its credential. A newer completed read
SHALL supersede an older response without discarding valid slow responses merely
because another poll started. The workbench SHALL present native sessions as
status-only, excluding them from tile creation and pane navigation. Chat refreshes
SHALL include segment text and tool details, not just turn or step counts.
Focused controls SHALL remain within narrow viewports for agent and plain panes.
Workbench navigation controls SHALL remain clickable above the pane-tile stack.
Cycling focused panes SHALL preserve the original top-level return destination.
Composition-confirming Enter SHALL NOT submit a message. On authentication loss,
the page SHALL clear old focus and permission chrome, stop its view polling, and
allow code entry again; cached tiles SHALL be discarded and only authorized panes
restored after re-pairing.

#### Scenario: A slow reply arrives after navigation

- **WHEN** a pane or transcript response arrives after the reader changes pane or mode
- **THEN** it does not replace the current content, including when its body was delayed after its headers arrived
- **AND** a late unauthorized response does not expire the new view

#### Scenario: A native desktop conversation appears on a wide screen

- **WHEN** the workbench lists a native conversation without a tmux pane
- **THEN** it is marked status-only and cannot open a tile or become a pane-navigation target

#### Scenario: Steps change during a turn

- **WHEN** transcript segment text or tool details change while prompt, response and step counts stay the same
- **THEN** Chat refreshes the changed content in focus and workbench tiles

#### Scenario: Enter confirms an input-method candidate

- **WHEN** Enter is pressed during input-method composition
- **THEN** the draft remains and no send request is issued
- **AND** ordinary Enter outside composition continues to send

#### Scenario: A narrow-screen shell opens

- **WHEN** a plain shell opens on a narrow viewport with no Chat tab
- **THEN** its focus controls wrap within the viewport

#### Scenario: A tile overlaps the collapsed-sidebar control

- **WHEN** the sidebar is collapsed and a pane tile occupies its reopen button's position
- **THEN** the reopen button remains visible and clickable without moving the tile
- **AND** the board's Restore control remains clickable after repeatedly focusing a maximized tile

#### Scenario: Pane navigation begins in the workbench

- **WHEN** the reader opens focus from a workbench tile, cycles to another pane, and goes back
- **THEN** the workbench returns instead of the narrow-screen radar

#### Scenario: A shared credential expires

- **WHEN** authentication is refused
- **THEN** the access page shows no old title, identity or input-permission labels
- **AND** a new code can be entered without reloading the page
- **AND** only panes in the new credential's roster can be restored

### Requirement: HTTP API (read + terminal input)

The system SHALL, via `gtmux serve`, expose `GET /api/health`,
`GET /api/agents` (byte-identical to `agents --json`), `GET /api/pane?id=%N`
(`capture-pane -e`, ANSI color), `POST /api/focus?id=%N` (local pane select, no
input), and `POST /api/send` (type into a pane via `tmux send-keys` — a WRITE).
`/api/send` SHALL accept either an allow-listed named control key or literal text, and
is gated by the same bearer token as the rest (no separate authorization) — so the token
also gates terminal input. SINGLE-LINE text SHALL be delivered as literal KEYSTROKES
(`send-keys -l`) so an agent's numbered menu commits on the digit alone; MULTI-LINE text
SHALL ride the tmux paste buffer (bracketed) so its newlines don't reach the TUI as bare
Returns that submit each line separately. When `enter` is set, submission is a separate,
confirmed step.

#### Scenario: Agents match the CLI

- **WHEN** a client GETs `/api/agents`
- **THEN** the response is the same shape as `gtmux agents --json`; with no tmux server
  it still lists native sessions (agents outside tmux), and is an empty array only when
  there are none

#### Scenario: A native session with no tmux server

- **WHEN** no tmux server is running and an agent outside tmux has a live native session
- **THEN** `gtmux agents --json` and `GET /api/agents` list that session, and the snapshot
  the event hub diffs to raise its `agents` revisions and alerts includes it, told apart
  from other native sessions by its session id (a native row has no pane; the `agents`
  event itself carries only a revision, and clients then read `/api/agents`)

#### Scenario: Focus selects only

- **WHEN** a client POSTs `/api/focus?id=%12`
- **THEN** the pane is selected locally and its tab brought forward; no input is
  injected

#### Scenario: A jump the Mac could not show is not reported as done

- **WHEN** the pane exists but its terminal tab could not be focused (no tab shows the
  session, or the terminal could not be driven or could not open one)
- **THEN** the response is `502`, not `200`; a pane that does not exist stays `404`

#### Scenario: Send types into the pane

- **WHEN** a client POSTs `/api/send` with `{id, text, enter}` or `{id, key}`
- **THEN** the text (literal) or the allow-listed control key is sent to that pane
  via `tmux send-keys`; a disallowed key or missing pane returns an error

#### Scenario: A numbered-menu digit selects the option (keystroke, not paste)

- **WHEN** a client POSTs `/api/send` with a single-line `{id, text}` (e.g. `"1"`) and no
  Enter, answering an agent's numbered menu
- **THEN** the digit is sent as a literal keystroke (`send-keys -l`) and the menu commits
  that choice — a bracketed paste of the digit would be inserted as text and select
  nothing

### Requirement: Pane capture preserves a bottom-anchored cursor

`GET /api/pane` SHALL capture with `capture-pane -e -p -S -2000` (visible screen +
up to 2000 scrollback lines, ANSI SGR kept) and SHALL NOT right-trim trailing blank
rows, so the cursor offset anchors to the true bottom. The response MAY include an
optional `cursor{x, up, visible}` where `up` is rows up from the LAST captured line
(`pane_height-1-cursor_y`, `0` = bottom row) — letting a client place a cursor cell
without knowing the capture's top. The field is omitted when no cursor resolves.

#### Scenario: Cursor anchors to the bottom

- **WHEN** a client GETs `/api/pane` for a pane with a visible cursor
- **THEN** the response carries `cursor.up` measured up from the last captured line
  and `cursor.x` as the column, and trailing blank rows are not stripped

### Requirement: Read endpoints for chat, choices, and appearance

The system SHALL expose read-only `GET /api/transcript?id=%N` (the pane's parsed
chat history — see `chat-transcript`), `GET /api/options?id=%N` (a waiting pane's
parsed `1/2/3` choices, same parser as the menu-bar/CLI), and `GET /api/theme`
(the host terminal's resolved appearance — see `terminal-theme`). `/api/transcript`
returns `503` when its dependency is not wired and `[]` when the pane has no
session; `/api/options` returns `{"options":[]}` when nothing parses.

#### Scenario: Transcript when no session

- **WHEN** a client GETs `/api/transcript` for a pane with no resumable session
- **THEN** the server returns an empty list (not an error)

#### Scenario: Options parse a waiting prompt

- **WHEN** a client GETs `/api/options` for a pane the hook marks as waiting on a
  numbered prompt
- **THEN** the response lists the `{n,label}` choices the parser found

#### Scenario: Options are gated on the hook waiting state

- **WHEN** a client GETs `/api/options` for a pane that is NOT hook-waiting, even if
  its screen text looks like a numbered menu
- **THEN** the response is `{"options":[]}` — options are only parsed for a
  hook-confirmed waiting pane, never inferred from arbitrary output

### Requirement: Per-device enrollment so the master token isn't shared

The system SHALL let a trusted surface mint a short-lived single-use enroll code
(`POST /api/enroll/mint`) that a new device redeems for its own per-device token
(`POST /api/enroll`, the only authenticated-exempt `/api/*` route besides
`/api/health` — the code itself is the credential), and SHALL let the roster be
listed (`GET /api/devices`, no tokens) and revoked (`POST /api/devices/revoke`), so
a device enrolled through this flow uses its own revocable token. Legacy v1 pairing
can still carry the master token; see the [security model](../../../docs/design/SECURITY.md) for that compatibility path.

#### Scenario: Redeem an enroll code

- **WHEN** a device POSTs a valid enroll code to `/api/enroll`
- **THEN** it receives its own `{token, deviceId}`; an expired/unknown code returns 401

#### Scenario: An enrollment body exceeds the public input limit

- **WHEN** an unauthenticated caller posts more than 4096 bytes to `/api/enroll`, including whitespace or unknown fields
- **THEN** the server bounds reads of the actual body stream and returns `413` before parsing or redeeming, regardless of `Content-Length` or chunked transfer
- **AND** the code remains usable and the failed-guess allowance is unchanged

#### Scenario: A complete enrollment fits the limit

- **WHEN** a complete JSON enrollment body is at most 4096 bytes, including exactly 4096 bytes
- **THEN** valid owner and guest codes retain their existing token and scope semantics, subject to the existing failed-guess throttle
- **AND** malformed, incomplete or multiple JSON values return `400` without spending a code

#### Scenario: Revoke a device

- **WHEN** the master surface POSTs a device id to `/api/devices/revoke`
- **THEN** that device's token stops working immediately

### Requirement: Bearer auth and configurable bind

The system SHALL guard API routes with a Bearer token check, except `/api/health`
and `/api/enroll` (where the enrollment code is the credential). The master token
comparison SHALL be constant-time, and the generated master token SHALL persist
`0600` at `~/.config/gtmux/serve-token` (or the caller may supply `--token`). The
default bind is `0.0.0.0`; `--bind` selects another address, and tunnel services
bind serve to loopback. The operator is responsible for which interfaces are
reachable; `0.0.0.0` is not an enforced intranet-only boundary.

#### Scenario: Bad token rejected

- **WHEN** a request to a guarded route presents a missing/incorrect token
- **THEN** the server responds 401

### Requirement: Live updates via SSE

The system SHALL provide `GET /api/events` (SSE) that emits `agents{rev}` when the
set/status changes (refetch trigger), `alert{pane,kind,…}` on a waiting/done
transition, and `ping` heartbeats. `/api/agents` stays the only data payload.

#### Scenario: Change signals a refetch

- **WHEN** an agent's status changes
- **THEN** the server emits an `agents` SSE event and the client refetches
  `/api/agents`

### Requirement: Versioned contract

The system SHALL treat `api/contract.md` as the versioned source of truth (`v0`);
breaking changes bump the version and route prefix.

#### Scenario: Contract change

- **WHEN** a change breaks the v0 shape
- **THEN** the version and prefix are bumped rather than silently changed

### Requirement: Reachability is the consumer's network responsibility

The system SHALL require the consumer to provide network reachability to the Mac
for the live view — the radar server binds the interface but does NOT itself
tunnel. Push (see push-notifications) arrives independently. Reachability may come
from the same network, a mesh VPN (Tailscale), or an outbound tunnel (see the
tunnel requirement below); the client ultimately uses a reachable base URL and its
bearer token. A v2 pairing code is redeemed for that token; v1 token payloads remain
accepted.

The three reaches SHALL be named for the REACH, not for a medium: off, the local
network, and anywhere. The middle one was called "Wi-Fi", which named the wrong thing
twice over — a Mac on Ethernet is on that same local network, and a phone on a café's
Wi-Fi is not on this one.

#### Scenario: Same network or routable tunnel

- **WHEN** the phone shares a network with the Mac (the same local network, or a
  routable mesh VPN such as Tailscale)
- **THEN** the app pairs to the Mac's reachable address and the live view works

#### Scenario: Different networks, no tunnel

- **WHEN** the phone cannot reach the Mac (e.g. Mac at the office, phone at home)
  and no VPN or tunnel is set up
- **THEN** the live view is unavailable; a configured tunnel can supply a route
- **AND** push is a separate path, requiring a registered target and a reachable relay/APNs path

### Requirement: Outbound tunnel for no-VPN remote access

The system SHALL provide `gtmux tunnel` — a Mac-side, outbound reverse tunnel that
makes the API reachable through a public endpoint without a phone VPN app or
an inbound port on the Mac. Both networks must permit the chosen tunnel route.
The tunnel transport is provided by a **pluggable provider**: `cloudflare` (default; `cloudflared`) or `self` (a user-hosted
WebSocket-over-443 backend on the user's own VPS + domain). The tunnel client runs
only on the Mac. Regardless of provider, the command SHALL reuse the persistent
serve token, start serve in-process when it is not already up, and print the public
URL plus pairing media. Cloudflare uses an external `cloudflared` client, with an
installation offer when missing; Direct embeds its chisel client. Credentials
protect authorized reads and controls over the public URL. The transport choice
does not establish App Store eligibility. The command SHALL warn that, with a
public URL, anyone holding the serve owner token can read and control this Mac
through gtmux, including terminal input; it is not merely permission to read the radar.

#### Scenario: Token still gates a public URL

- **WHEN** the radar is reachable over a public tunnel URL (any provider)
- **THEN** protected API routes still require a bearer token (no token → 401),
  with the same health/enrollment exceptions and caller permissions as LAN access

#### Scenario: Tunnel client missing

- **WHEN** the Cloudflare provider is selected and `cloudflared` is not installed
- **THEN** the command offers to install it (with confirmation) and otherwise points
  at the manual install, rather than failing opaquely

#### Scenario: Default provider is Cloudflare

- **WHEN** `gtmux tunnel` is run on a fresh setup with no provider override
- **THEN** it uses the Cloudflare backend (hosted stable address)
- **AND** an already loaded always-on tunnel is reused instead of starting a second one

#### Scenario: Self-hosted provider on a hostile network

- **WHEN** the user selects the self-hosted backend (`gtmux tunnel --backend self` or
  `GTMUX_TUNNEL_BACKEND=self`) with their server configured (`GTMUX_SELFTUNNEL_URL` +
  `GTMUX_SELFTUNNEL_SECRET`)
- **THEN** the Mac dials out over 443 to the user's own domain and prints that domain
  as the pairing URL, so the phone pairs the same way
- **AND** when the self-hosted config is absent, the command explains what to set
  rather than crashing

#### Scenario: Selecting self is independent of the Cloudflare edge

- **WHEN** the Cloudflare edge is blocked on the current network (the hosted tunnel
  can't register)
- **THEN** the self-hosted provider still works if the user's VPS is reachable on 443
  (and the network permits that tunnel connection)

#### Scenario: Switching remote mode tears down the ACTIVE backend

- **WHEN** the always-on tunnel is running on the self-hosted (Direct) backend and the
  user turns remote access Off (or down to the local network) — via `gtmux serve
  --unservice` / `--service` or the menu-bar Off/Local-network picker
- **THEN** the self-hosted tunnel agent (`com.gtmux.selftunnel`) is unloaded + removed
  along with the serve and Cloudflare agents, so the derived mode actually leaves
  Anywhere (it does not read `.anywhere` because a backend agent was left behind)

The system SHALL, by default, preserve each Mac's hosted address while its existing
registration is reused, so normal restarts do not require new pairing. Confirmed
tunnel deletion and replacement can change that address (see recovery below). A
control-plane service (`tunnel-worker/`, a Cloudflare Worker) SHALL idempotently
provision a Cloudflare
*named* tunnel per Mac — keyed by a persisted random `deviceId` — point its ingress
at the configured local service, create a single-level DNS host compatible with
Universal SSL's full-setup coverage, and return the connector token the Mac runs `cloudflared` with. `gtmux tunnel --quick` SHALL
instead use an account-less Cloudflare quick tunnel whose URL rotates each run. The
hosted registration gate ships in the binary (a soft anti-abuse speed bump, not a
real secret) and SHALL be overridable, with the control-plane URL, via environment
variables for self-hosting.

#### Scenario: Stable address, pair once

- **WHEN** the user runs `gtmux tunnel` (hosted default) on a configured build
- **THEN** the control plane returns the same stable `gtmux-<id>.ccy.dev` address
  while reusing that Mac's existing registration, and cloudflared connects with
  the returned token. Paired clients keep their credentials across normal restarts

#### Scenario: Ephemeral quick tunnel

- **WHEN** the user runs `gtmux tunnel --quick`
- **THEN** an account-less `https://*.trycloudflare.com` tunnel comes up whose URL
  changes each run, with the same API authentication and caller permissions

#### Scenario: Hosted not configured in this build

- **WHEN** hosted mode is unconfigured (no registration gate baked in or set)
- **THEN** `gtmux tunnel` does not fail opaquely — it tells the user to use
  `--quick` or set the override env vars

#### Scenario: Self-hosted control plane

- **WHEN** a self-hoster sets `GTMUX_TUNNEL_API`, `GTMUX_TUNNEL_REG` and
  `GTMUX_TUNNEL_API_FALLBACK` to their own endpoints and gate value
- **THEN** `gtmux tunnel` provisions against those endpoints
- **AND** setting the fallback URL equal to the primary omits a second endpoint;
  leaving the fallback unset retains the compiled hosted fallback

### Requirement: Standard tunnel repair preserves pairing identity

The system SHALL support `gtmux tunnel --backend cloudflare --service --force` to
repair an existing Standard tunnel's ingress and DNS without replacing its device
identity, tunnel, or hostname. The control plane SHALL return an explicit repair
receipt. The CLI SHALL refuse an unacknowledged repair before changing service files.
Repair SHALL NOT overwrite a DNS route pointing outside Cloudflare Tunnel.

#### Scenario: Missing DNS for an existing tunnel

- **WHEN** a user forces repair and the registered tunnel still issues a token but
  its DNS record is missing
- **THEN** the control plane reapplies ingress, recreates the proxied CNAME for the
  same hostname, and acknowledges the repair
- **AND** the CLI refreshes the existing services without rotating the device ID

#### Scenario: Repair cannot be completed

- **WHEN** the provider fails, DNS conflicts with an unrelated route, the existing
  tunnel is unavailable, or an older control plane ignores the repair request
- **THEN** the command reports failure and leaves the local service files intact
- **AND** it does not create a replacement tunnel or claim network reachability

### Requirement: One Standard recovery action chooses the repair strategy

The pairing window SHALL expose one **Restore connection** action for Standard
access. It SHALL run `gtmux tunnel --backend cloudflare --service --recover`, repair
an existing usable tunnel in place, and replace it only when the provider confirms
that it is missing or deleted. Provider, authentication and network errors SHALL
NOT trigger replacement. The device ID SHALL remain unchanged in all cases.
The CLI SHALL require a `recovered: true` receipt before changing local services.
The pairing window SHALL verify a successful gtmux health response before reporting
reachability; connector metrics alone SHALL NOT imply that phones can connect.

#### Scenario: Recovery keeps the address

- **WHEN** the original Standard tunnel is usable but its DNS or ingress is damaged
- **THEN** Restore connection repairs the existing route, refreshes the code and
  probes the address without asking the user to choose a strategy or pair again

#### Scenario: Recovery needs a new address

- **WHEN** the provider confirms the registered tunnel is missing or deleted
- **THEN** recovery provisions a replacement under the same device ID
- **AND** the pairing window shows the new address and QR with a re-pairing prompt

#### Scenario: A temporary failure is not a reason to replace

- **WHEN** the provider or network fails without confirming the original tunnel is gone
- **THEN** recovery fails without creating a replacement or changing local service files
- **AND** the menu bar reports failure even when the existing Anywhere mode remains installed

#### Scenario: A connector reports connected but the address does not answer

- **WHEN** the local status reports connected and the public health probe fails
- **THEN** the pairing window says the address has not been verified
- **AND** it does not claim that a phone on cellular can connect

### Requirement: Paid "Direct" tier via redeemable code

The system SHALL provide a paid "Direct" tier layered on the self-hosted (443)
backend: `gtmux tunnel --redeem <code>` exchanges a purchased code, together with the
device's id, at the tunnel provisioner (`POST /direct/redeem`, validated against a
`DIRECT_CODES` store) for a Direct server URL, a chisel account belonging to THAT
DEVICE alone, and the reverse port assigned to it. The redeem MAY carry a server id or a
region preference, and the answer SHALL name the server the device was assigned. They are
persisted to the local self-tunnel config so subsequent `gtmux tunnel --backend self` runs
need no manual `GTMUX_SELFTUNNEL_URL`/`SECRET`. The in-process Chisel client (no external
binary) carries the transport.

No Direct credential SHALL be shared between devices. Each account SHALL be allowed to
bind exactly its own reverse port and nothing else — no other device's port, and no
forward tunnel to the server's own services. A device's port SHALL be unique across the
whole fleet, not merely within one server, so it stays the same wherever the device is
assigned. A code SHALL mint accounts for at most a configured number of devices;
re-redeeming on a device that already has an account SHALL return that account. Revoking a
code SHALL remove the accounts it minted, so the devices using them can no longer connect.

A Direct server SHALL accept only these accounts: no shared or catch-all user. It SHALL
obtain them from the provisioner through an endpoint that authenticates THAT server, and
SHALL receive only the accounts assigned to it, so no server holds the credentials of
devices that do not use it. A failure to obtain them SHALL keep the accounts it already
has rather than replace them with none. An answer that leaves the server with NO accounts
SHALL be applied only when the provisioner states it is the complete set for that server,
read from an account registry that exists, and names the server it is pinned to; any
other empty answer SHALL be treated as a failure to obtain them. The server SHALL pin the
first server its provisioner names in a complete answer, and SHALL take NO answer, empty or
not, that names a different one: it keeps its accounts and its pin and says why, until a
person who has confirmed the change removes the pin. It SHALL NEVER run with zero accounts, since the
transport turns authentication off when it has none; a server-local account that can bind
nothing SHALL always be present. When an account is removed, the server SHALL end every
established session, so the removed device cannot keep serving through a tunnel it opened
before; if ending them fails, it SHALL try again at every later sync until it succeeds,
whether or not the accounts changed again.

#### Scenario: Redeem a Direct code

- **WHEN** the user runs `gtmux tunnel --redeem <code>` with a valid code
- **THEN** the provisioner returns a Direct URL, this device's own account and its
  port; they are written to the self-tunnel config, and later `--backend self` runs
  connect with no manual env

#### Scenario: Redeem into a chosen region

- **WHEN** the redeem carries a region preference and a server in that region accepts new
  devices
- **THEN** the device is assigned that server, and the answer says which one, so the Mac
  can show it

#### Scenario: Invalid or spent code

- **WHEN** the redeemed code is unknown/expired
- **THEN** the command reports it clearly and writes no config (no opaque failure)

#### Scenario: One device cannot take another's port

- **WHEN** a device's account tries to bind a reverse port assigned to a different
  device, whether or not that device is connected
- **THEN** the server refuses it

#### Scenario: A code used on too many devices

- **WHEN** a code has already minted accounts for the configured number of devices and a
  new device redeems it
- **THEN** the redeem is refused with a message saying the code is in use on that many
  devices, and no account is minted

#### Scenario: A revoked device that is online

- **WHEN** a code is revoked while a device it unlocked is connected
- **THEN** that device's sessions end within one sync, and its reconnection is refused

#### Scenario: The last account on a server is revoked or moved away

- **WHEN** the provisioner's complete answer for a server, naming the server it is pinned
  to, holds no accounts
- **THEN** the server drops its last device account within one sync and ends that
  device's sessions, keeping only its server-local account

#### Scenario: An empty answer the provisioner does not vouch for

- **WHEN** an answer holds no accounts but carries no complete-set statement (an older
  provisioner, or a registry that is missing), names a different server, or counts a
  different number of accounts than it sends
- **THEN** the server keeps the accounts it has, and says why

#### Scenario: An answer for another server

- **WHEN** a pinned server receives a complete answer naming a different server, holding
  accounts or none
- **THEN** it keeps its accounts and its pin, says which server it is pinned to, and takes
  that server's answers only after a person removes the pin

#### Scenario: A server with no device accounts

- **WHEN** a Direct server has no device accounts (fresh, or the last one revoked)
- **THEN** it still refuses every client that does not hold an account

#### Scenario: One server never holds another's accounts

- **WHEN** a Direct server fetches its account file
- **THEN** it receives the accounts assigned to it, and the account of a device assigned
  elsewhere is absent

#### Scenario: A refused account is explained, not retried in silence

- **WHEN** `gtmux tunnel --backend self` starts with an account the server no longer
  accepts (the code was revoked, or the credentials were replaced)
- **THEN** it stops and tells the user to redeem their code again, instead of retrying the
  authentication failure indefinitely

### Requirement: Guest tokens with consented, per-pane shared input

The system SHALL let the host share the web page such that a collaborator SEES only the
panes the host chose to show and can type into the terminal ONLY with the host's explicit
consent and ONLY into panes the host selects, without ever granting that collaborator the
host's own full control. Every credential SHALL carry a SCOPE: `full` (the master token
and paired devices — the owner's own surfaces, unrestricted view and input) or `guest` (a
share link). The product vocabulary is two-track: PAIR (配对) names the owner's own
surfaces, SHARE (分享) names collaborator links.

Each guest link SHALL carry its OWN two per-pane allowlists — a **view** allowlist
(which panes that guest may SEE) and an **input** allowlist (which panes that guest may
TYPE into) — so different collaborators can be granted different sessions and different
verbs. The invariant **input ⊆ view** SHALL hold per link: allowing input on a pane
SHALL imply view on that pane, and removing view SHALL remove its input. Shared-input
CONSENT SHALL remain one host-level master switch (default OFF) gating ALL guest typing.
`POST /api/send` SHALL enforce the scope: a `full` caller is unrestricted; a `guest`
caller SHALL be allowed only when consent is ON and the target pane is on THAT LINK's
input allowlist, else `403`. All gates are server-side and authoritative.

The default SHALL be secure: consent off, and a link minted with no explicit scope in a
fresh install sees NO panes and may type into NONE.

Compatibility semantics for the legacy GLOBAL allowlists SHALL be: (1) MIGRATION — on
serve start, any guest link lacking per-link scope fields receives a one-time copy of
the legacy global lists; (2) TEMPLATE — a link minted without explicit scope flags
copies the current global lists; (3) BROADCAST — the legacy global mutations
(`gtmux share add/remove`, `share view add/remove`, the share config POST) update the
template AND fan out to every existing guest link, so pre-existing UIs keep their exact
observed behavior.

The host SHALL control this via `gtmux share`: `status` (per-link scope summaries);
`on/off` (consent); `new --label <name> [--view <panes>] [--type <panes>]
[--expires <dur|never>]` (mint with scope in one step); `set <id> [--view …] [--type …]
[--expires …]` (edit one link; an omitted flag leaves that facet untouched); `revoke
<id>`; plus the legacy global forms with broadcast semantics. `GET /api/share` SHALL
return the CALLER's capability (`{input, all, panes, view_panes}` — shape unchanged),
resolved for a guest from ITS OWN link scope. `gtmux share status --json` SHALL carry
each guest's `view_panes`, `panes`, and `expires_at` additively, and never a bare token.

#### Scenario: Two links, two scopes

- **WHEN** the host mints link A with `--view %1 --type %1` and link B with `--view %2`
- **THEN** A sees and may type into only `%1`, B sees only `%2` and may type nowhere,
  and each link's `GET /api/share` reports its own capability

#### Scenario: A guest is blocked until consent AND its own allowlist

- **WHEN** a guest token `POST`s `/api/send` while consent is off, or for a pane not on
  that link's input allowlist (even if another link allows it)
- **THEN** the send is refused (`403`) and the terminal is not touched

#### Scenario: Legacy global edits keep their meaning

- **WHEN** the host runs the legacy `gtmux share add %3` with two existing links
- **THEN** `%3` lands on BOTH links' input (and view) allowlists and on the template
  for future links — the pre-per-link behavior, byte-for-byte as a guest observes it

#### Scenario: Migration copies the global lists once

- **WHEN** serve starts with legacy guest links (no per-link scope) and a non-empty
  global allowlist
- **THEN** each such link receives a one-time copy of the global lists and behaves
  exactly as before the upgrade

#### Scenario: Allowing input implies view; removing view removes input (per link)

- **WHEN** the host grants a link input on a pane, then later removes that pane from the
  SAME link's view list
- **THEN** granting input marked it viewable, and removing view drops its input too —
  that guest can never type into a pane it cannot see

#### Scenario: The owner keeps full input

- **WHEN** the master token or a paired device reads or sends to any pane
- **THEN** it is unrestricted, regardless of consent or any link's allowlists

#### Scenario: A share link is revoked on its own

- **WHEN** the host revokes one guest share link
- **THEN** exactly that link's token stops working; other guests and the owner's own
  devices are unaffected

### Requirement: Guest read access is scoped to the view allowlist

For a `guest`-scope caller, the server SHALL filter every read surface to THAT LINK's
view allowlist: `GET /api/agents` SHALL return only the rows for panes it may view,
`GET /api/pane` SHALL refuse (`403`) a pane it may not view, and the SSE agent stream
and the web terminal mirror SHALL likewise expose only that link's viewable panes.
`full`-scope callers (master token, paired devices) SHALL be unfiltered. The filter is
server-side and authoritative.

#### Scenario: A fresh guest sees nothing

- **WHEN** a guest opens a newly minted share link whose view allowlist is empty
- **THEN** `GET /api/agents` returns an empty radar, `GET /api/pane` refuses every pane,
  and the web page shows no sessions to view

#### Scenario: Two guests read different radars

- **WHEN** link A may view `%A` and link B may view `%B`, and each reads `/api/agents`
- **THEN** A's radar contains only `%A`'s row and B's only `%B`'s — neither sees the
  other's grant

#### Scenario: The owner's read is unfiltered

- **WHEN** the master token or a paired device reads `/api/agents` or `/api/pane`
- **THEN** the full radar and any pane's text are returned, unaffected by any guest view
  allowlist

### Requirement: Guest-scope restriction is client-agnostic

The server's guest-scope filtering SHALL apply identically to ANY client holding a
`guest` token — a web browser and a native app alike. Scope is a property of the token,
not of the client surface: the same guest-filtered `GET /api/agents`, `403` on a
non-viewable `GET /api/pane`, `403` on `/api/usage` + `/api/digest`, suppressed SSE
`alert` events, and consent+allowlist-gated `POST /api/send` apply regardless of which
client presents the token. A native app connecting with a guest token is therefore a
first-class guest, restricted exactly as a guest browser.

#### Scenario: A native app with a guest token is restricted

- **WHEN** the gtmux mobile app connects with a `guest` token (not a `device` token)
- **THEN** it is restricted exactly as a guest browser: it sees only view-allowed panes
  in `/api/agents`, is refused (`403`) a non-viewable pane's `/api/pane`, and cannot
  `POST /api/send` outside the input allowlist

#### Scenario: A device token is unaffected

- **WHEN** the app connects with a `device` token (the owner's own paired phone)
- **THEN** it has full view + input, unaffected by any guest allowlist — identical to
  the master token

### Requirement: WebSocket attach endpoint

The serve contract SHALL include `GET /api/attach?id=%N` — a WebSocket endpoint that
bridges a tmux pane's PTY to the caller. It SHALL be authenticated and open to OWNERS
only (the master token and paired devices), which may attach any pane. A `guest` token
SHALL be refused with `403` and a stated reason before the upgrade, whatever its link
grants, and no PTY SHALL be spawned: the bridge runs a tmux client on the pane's whole
session, which shows the window's other panes and, to a caller who may type, the tmux
prefix and command prompt, so it cannot be bounded to the panes a link grants. A guest
keeps the browser and phone views, which are scoped per pane. The bridge SHALL use binary
frames with a one-byte opcode (client→server `INPUT`/`RESIZE`/`PAUSE`/`RESUME`,
server→client `OUTPUT` carrying raw PTY bytes) and bound its buffering with client-driven
`PAUSE`/`RESUME` flow control. Scope enforcement is server-side and authoritative; a
client flag never widens it.

#### Scenario: A share link is refused a terminal

- **WHEN** a guest opens `/api/attach?id=%N`, for any pane, including one its link grants
  for viewing and typing
- **THEN** the server answers `403` with the reason before the WebSocket upgrade and spawns
  no PTY

### Requirement: The CLI is a first-class client of the serve contract

The gtmux CLI (`gtmux attach`) SHALL be a first-class client of the `gtmux serve`
contract, alongside the web page and the mobile app, using the SAME token-scope model:
a device/master token attaches as an owner (full). A `guest` token is refused a terminal
by the server, as above, and the CLI SHALL say so in the server's words and keep nothing:
it SHALL NOT save the share link as a remote it offers to attach again. The server
enforces scope identically regardless of client surface.

#### Scenario: A terminal client with a guest token is refused

- **WHEN** `gtmux attach https://host/#g=<token> %N` connects with a guest token
- **THEN** it exits non-zero with the reason that a share link cannot open a terminal,
  spawns no tmux client on the Mac, and saves no remote; the same link still opens its
  scoped view in a browser

### Requirement: Share links may expire

A guest link SHALL support an optional expiry: minted with `--expires <duration>` (or
edited via `share set`), its token SHALL stop authenticating once the expiry passes —
rejected exactly like a revoked token (`401`) — with no background sweeper required.
The default SHALL be no expiry (revocation stays manual). `share status` SHALL show
each link's remaining validity; an expired link SHALL be labelled expired.

#### Scenario: An expired link stops authenticating

- **WHEN** a link minted with `--expires 24h` is used after 24 hours
- **THEN** every request with its token is rejected `401`, as if revoked

#### Scenario: No expiry by default

- **WHEN** a link is minted without `--expires`
- **THEN** it never expires; only revocation ends it

### Requirement: A share link is its own short code

A guest link SHALL carry a CODE beside its token, minted with the link and lasting exactly
as long as it does. The code is the link's public form: the address with `#code=<code>`,
which is clickable and pasteable, or the address and the code said as two lines, which is
readable out loud. Both open the same access; there is one artifact, not two.

Redeeming a code SHALL return the link's own token, creating nothing, so a code can never
widen a scope. It SHALL be reusable and SHALL NOT expire on its own: revoking the link or
reaching its expiry ends the code with everything else about that link.

A code SHALL be at least 40 bits, drawn from an alphabet a person can transcribe
(Crockford base32 without `I`, `L`, `O` and `U`), grouped for reading, and matched without
regard to case, dashes or spaces. Its length and the bound on guessing are ONE decision:
failed redeems SHALL be bounded per caller and in total, and the length SHALL keep the
tries available in a YEAR far below the combinations, since a lasting code has no window
that closes for it.

The code SHALL live in the URL's FRAGMENT rather than its query, so that it is not sent to
the tunnel, the proxy in front of it, or their logs. The raw-token form (`#g=<token>`)
SHALL keep working for links already handed out.

#### Scenario: One thing to hand over

- **WHEN** the owner mints a share link
- **THEN** they get one address carrying `#code=`, plus the two lines to read out if the
  other end cannot paste, and both open the same access

#### Scenario: A browser that cannot paste

- **WHEN** someone opens the bare address and types the code
- **THEN** the page holds the link's credential from then on, exactly as if they had
  opened the link, and typing it again later works as well

#### Scenario: A terminal guest

- **WHEN** someone runs `gtmux attach <link>` or `gtmux attach <host> --code <code>`
- **THEN** it connects with the link's scope and keeps the token for that host, so a later
  attach needs neither

#### Scenario: The link is revoked

- **WHEN** a share link is revoked
- **THEN** its code stops being accepted, and every device that redeemed it loses access

### Requirement: Pairing is one flow with three media

The system SHALL offer ONE owner-pairing flow rendered in three media from a single
short-lived enroll code: a QR (for the phone app), an `https://<host>/#c=<code>` URL
(for a browser), and a one-line `gtmux attach '<url>#c=<code>'` command (for another
computer's terminal). The `gtmux pair` command SHALL provide it: bare `gtmux pair`
mints a code and prints all three; `pair list` lists paired (owner) devices; `pair
revoke <id>` revokes one. `gtmux devices` SHALL remain as an alias of the roster
surface. All three media redeem into the SAME roster with `full` scope; guests never
appear under `pair list` (they live under `gtmux share status`).

#### Scenario: One code, three doors

- **WHEN** the owner runs `gtmux pair`
- **THEN** one enroll code is minted and printed as a QR, a browser URL, and an attach
  one-liner — any ONE of which can be redeemed once for an owner device token

#### Scenario: Guests never show as paired devices

- **WHEN** the owner runs `gtmux pair list` with guest links outstanding
- **THEN** only owner-scope devices are listed; the guests appear under
  `gtmux share status` instead

### Requirement: Owner devices manage sharing; the device roster and door stay Mac-scoped

The system SHALL authorize the remote-management surface by caller scope so that an
owner device (a paired phone / browser / terminal — `full` scope, like the master
token) can MANAGE SHARING remotely, while the device roster and the remote-access
door remain restricted:

- The SHARE-management endpoints — `POST /api/share/config` (consent + the global
  lists), `POST /api/share/new`, `POST /api/share/set` — SHALL accept any `full`
  caller (master OR owner device) and SHALL refuse a `guest` (`403`).
- `GET /api/devices` SHALL be restricted to `full` callers (master or owner
  device) and SHALL refuse a `guest` (`403`).
- `POST /api/devices/revoke` SHALL honor the caller's scope: a master MAY revoke
  ANY roster entry; an owner device MAY revoke ONLY a `guest` entry (a share
  link) and SHALL be refused (`403`) when the target is a paired device; a guest
  SHALL be refused entirely.
- Toggling the remote-access door (starting/stopping serve or the tunnel) SHALL
  remain a local Mac operation with no remote endpoint.
- `GET /api/share/link?id=<id>` SHALL re-hand an existing guest link's TOKEN to a
  `full` caller (master or owner device) and SHALL refuse a `guest` (`403`) and an
  unknown id (`404`), so a host who didn't copy a link at mint time can copy it
  again (the CLI `gtmux share link <id>` and the menu-bar row's copy button both use
  it; the token rides the `#g=` URL fragment, never a bare field).

`GET /api/share` (the caller's own capability) SHALL remain available to any
authenticated scope, unchanged.

#### Scenario: An owner device manages a share link

- **WHEN** an owner device token calls `POST /api/share/new`, `POST /api/share/set`,
  or `POST /api/share/config`
- **THEN** the operation is authorized (as it would be for the master token)

#### Scenario: A guest cannot reach the management surface

- **WHEN** a `guest` token calls `GET /api/devices`, `POST /api/share/config`,
  `POST /api/share/new`, or `POST /api/share/set`
- **THEN** each is refused (`403`) — closing the prior unguarded device-list/revoke

#### Scenario: An owner may revoke a share link but not a paired device

- **WHEN** an owner device calls `POST /api/devices/revoke` for a `guest` entry
- **THEN** the share link is revoked
- **WHEN** the same owner device calls it for a paired (`device`) entry
- **THEN** it is refused (`403`), and only the master token (from the Mac) can
  revoke a paired device

#### Scenario: Re-hand an existing link's URL

- **WHEN** a `full` caller (master or owner device) calls `GET /api/share/link?id=<id>`
  for a live guest link
- **THEN** it returns that link's token (for rebuilding the `#g=` URL)
- **WHEN** a `guest` calls it, or the id is unknown
- **THEN** it is refused (`403`) or reported not-found (`404`) respectively

### Requirement: Revoke unregisters the device's push token; the token store is master-only

`POST /api/devices/revoke` SHALL, after removing a roster entry, unregister every push
token bound to that device id (so revoking a device stops its notifications in one step,
consistent with the scoped-revoke authorization already in place). The push-token
management endpoints SHALL be MASTER-only:

- `GET /api/push/tokens` SHALL return the registered tokens REDACTED (prefix only) to the
  master token, and refuse any non-master caller (`403`).
- `POST /api/push/forget {deviceId|orphans|all}` SHALL drop the selected tokens for the
  master token, and refuse any non-master caller (`403`).

`POST /api/push/register` / `POST /api/push/unregister` (a device managing its OWN token)
remain available to an authenticated device as before.

#### Scenario: Revoke drops the token

- **WHEN** the master (or an owner device, per the scoped-revoke rules) revokes a device
  that had a registered push token
- **THEN** the revoke also unregisters that device's push token

#### Scenario: Token store is master-only

- **WHEN** a device or guest token calls `GET /api/push/tokens` or `POST /api/push/forget`
- **THEN** it is refused (`403`), and only the master token (the Mac's own CLI) may
  inspect or clear the store

### Requirement: Pane grants are valid only for the tmux server they were made against

The system SHALL bind guest pane grants to the identity of the tmux server they were
granted against, and SHALL REFUSE those grants while a different tmux server is running,
until the owner grants again. This is required because a tmux pane id is unique only
within one tmux server lifetime: after a restart the ids are reassigned, so a stored id
addresses a different pane than the owner shared. Refusal SHALL apply to every guest path: attaching (before any PTY is spawned),
sending input, reading pane content, and the guest's agent list (which SHALL be empty
rather than risk revealing a pane the owner never shared). Grants carrying no recorded
server identity SHALL be treated as invalid. When no tmux server identity is available the
system SHALL NOT treat grants as invalid. The system SHALL report this state to the owner
so they can re-grant, rather than failing silently. The system SHALL NOT automatically
re-map grants onto a new server by session name, since a name can be reused or renamed and
an automatic re-map could grant access to the wrong session.

#### Scenario: Grants from a previous tmux server are refused

- **WHEN** a guest whose link was scoped before a reboot tries to view or type into a pane after restore
- **THEN** the request is refused and the guest is not shown any pane, because the stored pane ids can no longer be proven to mean what the owner shared

#### Scenario: Re-granting restores access

- **WHEN** the owner grants pane scope again against the running tmux server
- **THEN** the grants are bound to that server and the guest's access works normally

#### Scenario: The owner is told, not left guessing

- **WHEN** grants were made against a different tmux server
- **THEN** the share status reports the grants as stale and tells the owner to re-grant

#### Scenario: A guest is told why the shared radar is empty

- **WHEN** `GET /api/share` succeeds with `stale:true` for a guest
- **THEN** Web and the shared phone/iPad radar SHALL retain that state and explain that share access has expired and the guest must ask the owner to grant access again
- **AND** they SHALL keep the guest connection, distinguish this from a revoked token (`401`), and refresh the capability with roster reads so the message clears after the owner re-grants
- **AND** owner access and ordinary empty guest rosters SHALL NOT show the expired-access message; a guest empty state SHALL NOT instruct the guest to start an agent in the owner's tmux

### Requirement: Supervisor knowledge is served to owner clients

The server SHALL expose the supervisor's situation board and the severity-tagged event
ledger to owner clients, so a remote surface can present the supervisor's own assessment
and the fleet's history rather than only the present instant. The board SHALL be served
read-only, with the time it was last written, and SHALL report its absence as an ordinary
state rather than an error, since a supervisor that has written no board yet is normal.
The event ledger SHALL be filterable by a severity floor and bounded in length, because a
remote client must not have to download the whole log to show recent activity. Both
SHALL be refused to a guest caller: they carry the whole fleet and the supervisor's
private assessment, which are owner surfaces and never part of a shared scope. Both SHALL
remain available when no supervisor is running, reporting empty rather than failing.

#### Scenario: An owner client reads the supervisor's board

- **WHEN** an owner-scoped client requests the situation board
- **THEN** it receives the board's text and the time it was last written

#### Scenario: No board has been written

- **WHEN** the supervisor has never written a situation board
- **THEN** the request succeeds and reports that no board exists, rather than erroring

#### Scenario: Recent activity is bounded and filtered

- **WHEN** an owner-scoped client requests the event ledger at a severity floor
- **THEN** it receives only records at or above that severity, newest first, no more
  than the requested number

#### Scenario: A guest cannot read either

- **WHEN** a guest-scoped caller requests the board or the event ledger
- **THEN** the request is refused, exactly as for the digest and usage surfaces

### Requirement: A roster entry identifies the device it names

A paired device SHALL register under a name that identifies THAT device, using what the
device knows about itself (its form factor), and SHALL NOT prefix it with the product's
own name: inside gtmux's own roster a "gtmux" prefix carries no information — nothing in
that list is not a gtmux device — while pushing the identifying part out to where a narrow
row truncates it. The system SHALL NOT claim a device model it cannot establish, since a
confidently wrong model is worse than an honest general one.

The name SHALL NOT carry the device's OS VERSION. The device reports that version on
every request, the roster keeps it, and every surface prints it beside the name — so a
name that carried its own copy said the same thing twice, and its copy froze at pairing
while the one beside it stayed current.

Surfaces that display the roster SHALL clean an entry registered before these rules, both
a legacy product prefix and an OS version at the end of a name, so an existing roster
reads correctly without anyone re-pairing, and SHALL never render an entry as blank. A
name someone chose themselves SHALL survive the cleaning.

#### Scenario: A phone pairs

- **WHEN** a phone enrolls into the roster
- **THEN** its entry names its form factor, with no product prefix and no OS version

#### Scenario: An entry from before the rule

- **WHEN** the roster contains an entry registered as "gtmux • iPhone" or "iPad · iOS 26.6.1"
- **THEN** every surface displays it as "iPhone" and "iPad", with the live OS version on
  the line beside it

#### Scenario: Revoking one of two alike devices

- **WHEN** the owner revokes a paired device whose name it shares with another
- **THEN** the confirmation names it with what separates the two, its OS version, where
  it last connected from and when, and the command line says which device it took out
  rather than only the id it was given

#### Scenario: A device actually named after the product

- **WHEN** an entry's whole name is the product name
- **THEN** it is still displayed, rather than being stripped to an empty row

### Requirement: A message that was not submitted is reported as a failure

The system SHALL report a message it declined to submit as a FAILURE, never as success.
For an AGENT pane it pastes into the pane's input box and confirms the full message
landed before submitting; when it cannot confirm, it does not submit. (A PLAIN terminal
pane — a bare shell with no coding agent — has no input box to confirm and is typed
into directly; see the agent-dispatch spec.) Reporting success for a message that was never
submitted is worse than the refusal it hides: the message sits unsent in the box on the
host while every remote surface shows it as delivered, and the sender can only discover
this by inspecting the host directly. The time allowed for a paste to render before it is
judged incomplete SHALL scale with the size of the message, since a fixed budget makes a
large message fail for being large rather than for being wrong. A client receiving this
failure SHALL tell the user and SHALL preserve the message text so it can be retried
without retyping.

#### Scenario: A paste that could not be confirmed

- **WHEN** the input box does not settle on the full message
- **THEN** the message is not submitted AND the caller is told the send failed

#### Scenario: A large message is given time to render

- **WHEN** a long message is pasted
- **THEN** it is allowed proportionally more time to appear before being judged incomplete

#### Scenario: The sender keeps their text

- **WHEN** a send is reported as failed
- **THEN** the client shows the failure and keeps the text available to retry

#### Scenario: A plain terminal pane has no input box to confirm

- **WHEN** the send targets a plain terminal pane (a bare shell, no coding agent)
- **THEN** the text is typed directly and submitted rather than failed for an
  unconfirmable input box

### Requirement: Helper tools are found where they are installed, not only on PATH

The system SHALL locate the helper binaries it shells out to (the tunnel client, the
package manager) by searching the standard install locations when they are absent from
`PATH`, and SHALL report a tool as missing only when it is genuinely not installed. A
process launched from the GUI inherits the login daemon's PATH, which contains neither
package-manager prefix, so trusting PATH alone reports an installed tool as missing — and
the user is told to install what they already have, on a machine where the identical
command succeeds from a terminal. A surface that launches the CLI SHALL additionally pass
those locations down in the child's PATH, so tools resolved further down the call chain
are found too.

#### Scenario: The tunnel client is installed but off the GUI PATH

- **WHEN** the user enables remote access from the menu bar on a Mac whose tunnel client
  lives in a package-manager prefix
- **THEN** the tunnel client is found and remote access is enabled

#### Scenario: A tool really is absent

- **WHEN** a helper binary is installed nowhere
- **THEN** it is reported as missing, with how to install it

### Requirement: A remote-access mode change that fails says why, where it was attempted

Every surface that offers the remote-access mode switch SHALL show the reason when a
change does not take effect. Without it a failed switch is indistinguishable from a
control that does nothing: the confirmation closes, the selector returns to its previous
value, and nothing on screen accounts for it — which is how an environment problem reads
as a broken button.

#### Scenario: Enabling fails

- **WHEN** the user confirms a switch to always-on access and it cannot be enabled
- **THEN** the surface they used shows why, next to the control they used

### Requirement: Server mode is remotely visible and remotely revocable, never remotely enablable

The serve API SHALL expose the server-mode state to OWNER-scoped clients only
(`GET /api/awake`, the same document `gtmux awake --json` returns), and
SHALL accept an OWNER-scoped request that turns server mode OFF, which SHALL stand the
state down WITHOUT raising any authorization prompt — a remote caller is by definition not
at the machine, so a prompt would sit unanswered on an unattended screen and block the
request. (Client surfaces need not expose this; the capability exists because
de-escalation must always be possible.) A request to turn server
mode ON SHALL be refused by the server with an explicit reason, regardless of client,
because enabling requires a local interactive administrator authorization and an
unattended machine has nobody to answer it. GUEST tokens SHALL NOT be able to read or
change server mode at all — it is a machine-level control, not a per-pane one. A change of
server-mode state SHALL be pushed to connected clients over the existing live-update
channel so a remote surface does not show a stale state.

#### Scenario: Phone turns server mode off

- **WHEN** a paired owner device posts a request to turn server mode off
- **THEN** the server accepts the unprivileged stand-down request without an
  authorization prompt; a successful POST response acknowledges that request, not a
  verified restoration of sleep
- **AND** the guard restores sleep, and only after the live kernel reading confirms it
  does the state report `state:"off"` with `last_exit.reason:"revoked"`; connected
  clients see that confirmed change without polling
- **AND** a restore that cannot be confirmed keeps the ownership record and request for
  the guard to retry; an unreadable kernel reading reports `unknown`, not restored sleep

#### Scenario: Remote enable is refused

- **WHEN** any client — owner device included — posts a request to turn server mode on
- **THEN** the server refuses with a reason stating that server mode can only be enabled at
  the Mac, and no system setting changes

#### Scenario: A guest sees nothing

- **WHEN** a guest share token requests the server-mode endpoint
- **THEN** the request is denied like any other owner-only endpoint, and no server-mode
  state is disclosed
- **AND** a guest's live-update stream carries no server-mode change signal either

### Requirement: The HTTP contract carries the knowledge base, owner-only

`GET /api/hq/knowledge` SHALL serve the knowledge index, `GET /api/hq/knowledge/entry?id=`
one entry with its body, and `POST /api/hq/knowledge/act` the four remote mutations
(`land`, `retire`, `carry`, `withdraw`). `land` records a pending promotion's ref;
`carry` writes it to its local-audience carrier and lands it, refusing `everyone`;
`withdraw` returns it to live with a reason; `retire` removes a live entry with a reason.
All three endpoints SHALL be OWNER scope and SHALL refuse a guest `403`, the
same rule `/api/hq/board` and `/api/hq/events` follow, and for the same reason: the base is
the supervisor's private assessment, not part of a scoped share.

A serve running on a machine with no HQ home SHALL answer the reads `200` with empty
collections rather than an error — "no knowledge base" is an ordinary state a client
renders, not a failure it must handle.

#### Scenario: A mutation names an entry that is not live

- **WHEN** `POST /api/hq/knowledge/act` names an unknown or already-retired id
- **THEN** the response is `400` with a message naming the id, and nothing changes

#### Scenario: A malformed act is refused before it reaches the ledger

- **WHEN** the request carries an unknown verb, or `land` with no ref, or `retire` or
  `withdraw` with no reason
- **THEN** the response is `400` and the ledger is untouched

### Requirement: Direct servers are configuration, discovered at run time

The set of Direct servers SHALL be data held by the provisioner, not code: one record per
server carrying its id, base URL, region, a label in both languages, whether it accepts new
devices, and whether it is offered to every code or only to named ones. Adding, editing or
disabling a server SHALL require no change to the provisioner's source, no client release
and no app release.

No client SHALL carry a built-in list of servers. The CLI and the menu bar SHALL ask the
provisioner (`GET /direct/servers`) and render what it returns, so a server added today is
selectable by installations that already exist. A provisioner with no list configured SHALL
behave as one implicit server at its single configured address, so a deployment that
predates this requirement needs no migration.

Every Direct server SHALL answer a liveness path that no user's Mac sits behind, so a
client can measure the round trip to a server it has never used and an operator can check a
server with no device paired to it.

#### Scenario: A server added without a release

- **WHEN** the operator adds a server record to the provisioner's store and nothing else
- **THEN** an already-installed Mac lists it, can redeem onto it and can move to it, with
  no new version of the CLI, the menu-bar app or the phone app

#### Scenario: A server not offered to everyone

- **WHEN** a server is marked as offered only to named codes
- **THEN** a redeem that does not carry one of those codes is never assigned to it, and a
  listing for such a caller does not present it as a choice

#### Scenario: Measuring a server before using it

- **WHEN** a Mac lists the servers
- **THEN** it can time each one's liveness path, including servers it has no account on,
  and show the round trip beside each

#### Scenario: A provisioner with no list

- **WHEN** no server list is configured
- **THEN** redeem, listing and the account file behave exactly as a single server at the
  configured address

### Requirement: A Mac can move between Direct servers without re-pairing its devices

The system SHALL let a Mac move to another Direct server (`gtmux tunnel --server <id>`, or
the menu bar), authenticated by the device's own account, keeping its account and its port.
The move SHALL be a plain reassignment: the Mac reconnects on the new server once its
account is there, with no window to wait out and no two tunnels running at once.

After a successful move, the CLI and menu bar SHALL mark the server named by this Mac's
persisted Direct dial URL as current. A provisioner listing that still reports the previous
assignment SHALL NOT make the selected route jump back. If the local URL is absent or is
not among the offered servers, the listing MAY use the provisioner's current server.
The menu bar SHALL not start a second route-list refresh while a move is in progress.

A Mac SHALL tell an authenticated client every address it could answer at — its port on
each server it may use, the current one first. A paired client SHALL fetch that list when it
connects, keep it, and, when its saved address stops answering, try the others before
reporting the Mac unreachable, saving the one that worked. Probing another server SHALL be
safe by construction: a device's port is unique across the fleet, so no other device can be
behind that path on any server.

The pairing code SHALL keep carrying a single address, since its size is bounded by what a
scannable QR holds; the list is delivered over the connection that pairing establishes.

The product SHALL state what a move costs rather than leave it to be discovered: a device
that paired but never connected afterwards knows only the address it scanned, and a guest
share link minted before a move stops working and has to be re-minted.

After a move succeeds, the current server in the CLI, menu bar, and owner route list SHALL
be resolved from this Mac's persisted dial URL among the offered servers. A stale
provisioner `current` value SHALL NOT replace a known local route. When the local URL is
absent or not offered, the provisioner value MAY be used. The menu bar SHALL NOT refresh
the route list concurrently with a move.

#### Scenario: The provisioner still lists the old route after a move

- **WHEN** a move has persisted a new Direct dial URL on the Mac but the next server list
  names the former server as current
- **THEN** the CLI, menu bar and owner route list mark the locally selected server as
  current, and a menu-bar refresh cannot race the move and restore the former selection

#### Scenario: A phone that was away while its Mac moved

- **WHEN** a paired phone that has connected at least once opens after its Mac moved to
  another server
- **THEN** its saved address fails, it tries the other addresses it was given, finds the
  Mac, and saves that address, with nothing for the user to do

#### Scenario: A phone that never connected after pairing

- **WHEN** a phone paired and was closed before it ever connected, and the Mac then moved
- **THEN** it knows only the address from its pairing code, reports the Mac unreachable,
  and the Mac's menu bar offers a pairing code to scan again

#### Scenario: A probe that finds no Mac

- **WHEN** a client tries its Mac's port on a server the Mac is not on
- **THEN** nothing answers for that path, and no credential reaches another device, because
  that port belongs to that device on every server

#### Scenario: A guest link minted before the move

- **WHEN** a Mac moves and a guest link minted before the move is opened
- **THEN** the link does not reach the Mac, and the user was told at the moment of moving
  that existing links have to be re-minted

#### Scenario: The move is authenticated

- **WHEN** a move is requested without the device's own account credentials
- **THEN** the provisioner refuses it, and no device is reassigned

#### Scenario: Stale list right after a move

- **WHEN** the Mac has saved the destination URL but the provisioner still lists the old
  server as current
- **THEN** the destination remains marked current after the menu bar reloads the list

#### Scenario: Refresh requested while moving

- **WHEN** a refresh is requested while a menu-bar route move is in progress
- **THEN** the refresh waits for the move's own post-completion reload

### Requirement: serve reports what was dispatched and whether it is still running

`GET /api/tasks` SHALL return the dispatch ledger's entries joined with each task's live
pane status: `waiting`, `working`, `idle`, or `gone` when the pane no longer exists. Each
entry SHALL carry its id, goal, agent, pane and the time it was dispatched.

The endpoint SHALL be owner-only: a guest token SHALL be refused.

#### Scenario: A dispatched task that is now waiting on the user

- **WHEN** a task was dispatched to a pane that is now waiting for input
- **THEN** `GET /api/tasks` reports that task with status `waiting`

#### Scenario: The pane is gone

- **WHEN** a task's pane no longer exists
- **THEN** the task is still reported, with status `gone`

#### Scenario: A guest asks

- **WHEN** a guest-scoped token calls `GET /api/tasks`
- **THEN** it is refused, because a share link is scoped to panes and the ledger is not

### Requirement: Pane snapshots report their source width

`GET /api/pane` and successful `POST /api/send` pane snapshots SHALL report the
source tmux pane's column count when available, without changing the existing
text and cursor fields. The field SHALL be absent when tmux cannot report it.

#### Scenario: A wide pane is captured

- **WHEN** the server captures a pane that is 189 columns wide
- **THEN** its response includes `cols: 189` alongside the captured text

### Requirement: Owner creates a detached session remotely

The server SHALL accept authenticated owner `POST /api/sessions` with an optional name and a required request ID. It SHALL refuse guests, including guests allowed to type. It SHALL reject unknown fields, oversized payloads, invalid IDs and control characters. It SHALL create a detached default shell in the Mac user's home and return the real session, pane ID and location without activating a desktop terminal. Existing-name conflicts SHALL be explicit.

#### Scenario: Paired owner creates a session
- **WHEN** an owner submits a valid unused name and request ID
- **THEN** the response identifies the new detached shell and the action log records the authenticated actor, request ID and pane

#### Scenario: Guest cannot expand their scope
- **WHEN** a guest with terminal input permission requests a new session
- **THEN** the server refuses without creating a session

#### Scenario: Retry recovers a live session
- **WHEN** the same request ID and canonical name are retried after a lost response or serve restart while the tagged session is alive
- **THEN** the same session is returned, including a live pane, and no additional session is created by that serve process

#### Scenario: Changed arguments or existing name
- **WHEN** a request ID is reused with a different canonical name, or a new request uses an existing session name
- **THEN** creation is refused with `request_changed` or `name_exists`, respectively

#### Scenario: Receipt lookup fails
- **WHEN** existing receipt lookup fails for a reason other than an absent tmux server
- **THEN** the failure is returned instead of proceeding to create another session

### Requirement: Always-on service follows the selected backend

`gtmux tunnel --status` SHALL report Direct when the Direct LaunchAgent and
shared serve LaunchAgent are installed, including their loaded status and the
recorded URL. With no explicit `--backend`, `gtmux tunnel --service` SHALL
preserve an installed Direct backend; with an explicit backend it SHALL switch
as requested. A foreground tunnel command SHALL reuse a loaded always-on
tunnel of either backend.

#### Scenario: Direct already installed

- **WHEN** the user checks status and reruns `gtmux tunnel --service`
- **THEN** status names Direct and the command keeps the Direct route
- **AND** an explicit `--backend cloudflare` may still switch to Standard

### Requirement: Keep a successfully redeemed phone credential

After `POST /api/enroll` returns a device token for a v2 pairing code, the phone
SHALL save that Mac and token without requiring a second radar request. A
single-use code SHALL not be discarded because the initial radar request is
slow or the network drops after enrollment.

#### Scenario: Radar is slow after enrollment

- **WHEN** enrollment returns a device token but `/api/agents` is slow
- **THEN** the phone retains the issued token and can retry the connection

### Requirement: The serve describes its machine to the owner

`gtmux serve` SHALL answer `GET /api/host` for an owner credential with what the machine is:
its host name, its Computer Name where the platform has one, its operating system name,
version and build, its architecture, CPU model, core count and memory, its boot time, the
tmux and gtmux versions it runs, and when serve started. A field the platform does not offer
SHALL be empty or absent rather than guessed. A guest (share-link) credential SHALL be
refused with 403, and a request without a valid credential with 401, in both cases without
reading the machine. The values SHALL be read once per serve process, on first use, and every
external command SHALL be time-limited (2s), so only the first request can wait on them.
Values read from files (Linux os-release) SHALL be parsed as data, never sourced or expanded.

#### Scenario: The owner asks what the Mac is

- **WHEN** the owner's phone requests `GET /api/host`
- **THEN** it receives the machine's names, system, hardware, uptime and versions

#### Scenario: A share link asks

- **WHEN** a guest credential requests `GET /api/host`
- **THEN** the serve answers 403 and discloses nothing about the machine

### Requirement: Paired device labels can be edited on the Mac

The Mac preferences SHALL offer editing a paired-device display name, explicitly described as a roster label rather than a system device name. A master-authenticated POST /api/devices/rename SHALL accept a stable device ID and a nonblank UTF-8 name bounded to 40 Unicode characters, persist it using the roster's ordered write path, and preserve tokens, scope, platform and connection metadata. Guest entries SHALL NOT be renamed through this endpoint. Owner-device and guest tokens SHALL be refused. The editor SHALL retain input and show failure when the request fails, closing and refreshing only after success. Existing clients SHALL continue to read the name field. The additive nameIsCustom marker SHALL preserve literal custom labels instead of applying legacy display cleanup.

#### Scenario: Two generic iPhones

- **WHEN** the owner edits one paired iPhone's name on the Mac
- **THEN** its stored label changes on roster-reading surfaces without re-pairing or changing its token

#### Scenario: A paired phone attempts device administration

- **WHEN** an owner-device token calls the rename endpoint
- **THEN** it receives 403 and the roster remains unchanged

#### Scenario: Client details become available

- **WHEN** a browser enrolls or reconnects using its authenticated token
- **THEN** available browser family, major version, OS and address are recorded for the roster
- **AND** unknown details remain explicitly unknown rather than guessed

### Requirement: Bounded browser polling

The browser SHALL coalesce overlapping periodic reads for the same resource, view and credential. Read deadlines SHALL release the polling slot, and changing view or credential SHALL cancel obsolete reads. Mutation requests SHALL not be coalesced or automatically retried.

#### Scenario: A tunnel stops answering a poll

- **WHEN** a periodic request does not complete before its deadline
- **THEN** the request is cancelled, its slot is released, and a later poll can recover

### Requirement: Web composer delivery receipts are transient
Accepted text delivery to a working agent SHALL briefly confirm terminal delivery without claiming message consumption, queue position or task completion. Informational feedback SHALL expire after six seconds. Starting another submission SHALL cancel the old expiry timer. Refused and uncertain sends SHALL retain persistent recovery feedback and recoverable text. Control keys SHALL NOT create message-waiting notices.

#### Scenario: A successful send is followed by a refusal
- **WHEN** a working-send receipt is followed by a refused submission
- **THEN** the refusal and recoverable text remain visible and the old informational timer cannot dismiss them

### Requirement: Own the local listener before publishing serve identity

Foreground serve and tunnel-owned serve SHALL acquire the same non-expiring per-user/port kernel lease and bind before creating or advertising credentials, enrollment codes, status or background API work. Failure SHALL leave an existing owner's status and saved credential unchanged. Process exit SHALL release the lease without unlinking its lock target. SSE work SHALL end with the serving listener. Tunnel reuse SHALL require a ready gtmux health response and acceptance of the existing saved owner credential; an occupied foreign port SHALL NOT be advertised as ready.

#### Scenario: A second launch uses another bind address

- **WHEN** another process holds the same user's port lease
- **THEN** the contender fails before publishing identity or creating a credential even if its requested bind differs

#### Scenario: A tunnel encounters an unrelated service

- **WHEN** the port is occupied by a foreign service or the saved owner credential is missing or rejected
- **THEN** tunnel startup reports that the local radar is unavailable instead of minting a new credential or claiming readiness

### Requirement: Versioned terminal key events

The server SHALL expose a shared, versioned catalog of canonical keys and supported
modifier combinations scoped to a visible pane. The new typed key-event form on
`POST /api/send` SHALL preserve existing valid legacy requests. New key/action events
SHALL require a send ID and server/pane context, and SHALL NOT be combined with text,
an appended Enter or another input form. Unsupported events SHALL NOT become text.

#### Scenario: Function key and modifier
- **WHEN** an authorized client sends an advertised Ctrl+F2 event for its current pane context
- **THEN** the shared core encodes one terminal event for that pane without an additional Enter
- **AND** the receipt describes terminal delivery, not execution by the agent

#### Scenario: Unknown key or mixed input
- **WHEN** a client supplies an unknown key, invalid modifiers or more than one input form
- **THEN** the request is rejected before copy-mode exit or any terminal write

#### Scenario: Old server
- **WHEN** a new client cannot obtain the versioned key capability from an older server
- **THEN** it retains only the existing legacy controls and does not try new events or text fallbacks

### Requirement: Key input retains pane grants and bounded retry semantics

New key/action input SHALL use the existing host consent, current link-specific pane
input grant and grant-freshness checks. It SHALL revalidate server/pane identity
before injection and deduplicate concurrent or repeated IDs within a bounded, stated
receipt horizon by caller, boot, binding and payload. A duplicate receipt SHALL NOT
bypass a revoked grant. Uncertain events SHALL NOT be replayed after context/boot
changes or expiry. The system SHALL NOT claim exactly-once delivery across crashes.

#### Scenario: A different share link has permission
- **WHEN** a guest without its own current input grant sends a function key to a pane that another link may control
- **THEN** the request returns 403 and performs no terminal operation

#### Scenario: Concurrent duplicate
- **WHEN** the same authorized caller concurrently submits the same ID, event and current target context
- **THEN** at most one event is injected and the duplicate receives the retained outcome
- **AND** changing that ID's payload is rejected

#### Scenario: Reconnect after server restart
- **WHEN** the outcome of an event is uncertain and the server boot changes
- **THEN** the client reports the uncertain result and does not replay the event under the new boot

### Requirement: Contextual key actions require current evidence

An agent-specific semantic action SHALL be resolved by the core using current target,
action revision and keybinding evidence. Hooks or read-only structured events SHALL
be preferred where actually supported; a missing/known-broken source MAY use a narrow
core live-screen adapter. Discovery SHALL NOT resume a conversation or create another
controller. A pending asynchronous question SHALL NOT alone imply a blocking status.

#### Scenario: Codex question has disappeared
- **WHEN** a client invokes a formerly offered View question action after its context has changed
- **THEN** the server returns a stale-context refusal without opening queued-message editing or sending a key

#### Scenario: Keybinding cannot be verified
- **WHEN** the core cannot determine the current action binding
- **THEN** no semantic action is advertised, while supported generic keys remain available under their literal labels

### Requirement: Bounded inspectable transcript input

Transcript tool steps MAY provide optional operation, selected original input, input kind, recorded directory and a detail-truncation flag. Claude, Codex, Kimi and DSH SHALL preserve original selected strings rather than dumping arbitrary arguments. Input SHALL be bounded to 8 KiB, directory to 4 KiB and their combined additional retained bytes to 128 KiB per turn with UTF-8-safe prefixes. Cache accounting and existing response budgets SHALL include these fields. Command arrays SHALL retain JSON argument boundaries. No call result, duration or exit status SHALL be inferred.

#### Scenario: Oversized or unknown arguments

- **WHEN** a recorded input exceeds its field or turn limit, or only unrecognized arguments exist
- **THEN** the public step carries a marked prefix or no original input, respectively, while retaining its compatible summary
- **AND** no arbitrary argument object or tool output is exposed

### Requirement: Desktop navigation controls are not user dialogue

The shared Codex parser SHALL exclude a leading observed `external_codex_apps_open_page` envelope only when its body contains exactly one valid string/null `page_id`. Real text following the control SHALL remain a user prompt. Malformed controls and literal mentions after user prose SHALL remain visible.

#### Scenario: Desktop opens a conversation then the user speaks

- **WHEN** Desktop writes a page-open control and then a genuine user message
- **THEN** only the genuine message opens a user turn on every consumer of the shared transcript

### Requirement: Standard client certificate security floor

Every gtmux-managed Standard foreground, quick and service installation path SHALL
verify cloudflared before provision or launch. It SHALL reject versions below
2026.10.2, unknown releases and prereleases; non-Homebrew macOS requires 2026.10.3.
The shared process runner SHALL recheck before execution. Direct SHALL NOT require
cloudflared. Updates SHALL preserve installation channel and TLS verification.

#### Scenario: Unsafe client cannot launch

- **WHEN** the selected client reports an old or unverifiable version
- **THEN** gtmux SHALL require a successful original-channel update before launch
- **AND** a failed update SHALL leave the tunnel unstarted and explain the next action

#### Scenario: Dependency maintenance does not enroll remote access

- **WHEN** a normal install/update finds cloudflared already present
- **THEN** it SHALL maintain the security floor without enabling a tunnel
- **AND** read-only update checks and CLI-only updates SHALL NOT update the dependency
- **AND** an absent optional client SHALL NOT be added by routine dependency maintenance

#### Scenario: Running connector differs from installed client

- **WHEN** a managed Standard service is active after dependency maintenance
- **THEN** its dedicated loopback metrics SHALL verify the running release
- **AND** old or unverified runtime SHALL return an incomplete result with an explicit
  recovery action and long-lived connection warning, without silently restarting it
- **AND** legacy login services and other hosts remain outside this runtime assertion

### Requirement: HQ workspace remote reads are owner-only and bounded
The server SHALL expose GET /api/hq/workspace as a read-only adapter to the same local CLI overview and selected matter builders. Guests SHALL be rejected before invoking the adapter. The adapter SHALL accept a matter ID and optional unsigned before cursor, return at most 60 saved messages per page, reject mutation methods and reserved global/activity scopes, and bound responses to 8 MiB. Reading MUST NOT drain delivery, acknowledge events, follow participants or write records.

#### Scenario: A scoped guest requests matter data
- **WHEN** a guest requests the overview or selected detail
- **THEN** the server responds 403 without reading workspace data

#### Scenario: An invalid or unavailable read
- **WHEN** the requested matter does not exist, the cursor is invalid or the adapter is absent
- **THEN** responses are 404, 400 or 501 respectively, with no private source paths

### Requirement: Control-plane JSON is bounded before parsing
The control plane SHALL cap incoming JSON at 65,536 actual bytes before parsing for provisioning, Direct redemption, server listing and moving. The deployed Standard coordinator SHALL retain its stricter 4,096-byte limit for provisioning and recovery. Worker implementations SHALL reuse the shared bounded object reader and SHALL NOT await producer cancellation before returning an overflow error. Existing authentication and device/account authorization SHALL remain enforced. Oversized input SHALL return 413 without KV or provider work, regardless of length headers; malformed objects and invalid known field types SHALL return 400.

#### Scenario: Oversized request before validation
- **WHEN** a caller sends oversized JSON to an incoming control-plane handler
- **THEN** it returns 413 before reading KV or issuing a provider request

#### Scenario: Public server list with an empty body
- **WHEN** a caller asks for public Direct servers using an empty body
- **THEN** the handler still accepts that explicit empty-object form
- **AND** malformed nonempty JSON and wrong field types are rejected rather than treated as an empty request

### Requirement: Formatted conversation overview and local bookmarks

The browser conversation overview SHALL render bounded Markdown previews using the message renderer, preserving complete link destinations without loading images or additional conversation content. A user SHALL be able to mark and unmark a turn from its preview. Marked ticks SHALL use the product accent and a distinct dot. Bookmarks SHALL store opaque stable turn identities in an origin/base/credential and home/session scope, survive refresh and history prepending, and clear on authorization revocation. Partial loaded histories SHALL NOT renumber marks. Incoming content and earlier history SHALL preserve the visible reading anchor.

#### Scenario: Earlier turns are loaded around a bookmark

- **WHEN** earlier recorded turns are prepended to a marked conversation
- **THEN** the same original turn remains marked and the visible turn stays in place after overview layout

#### Scenario: Recent-history window rolls while reading

- **WHEN** a new turn pushes an older loaded turn outside the bounded history window
- **THEN** a still-loaded visible turn keeps its screen position
- **AND** tool disclosures and code-source selectors follow their real conversation identity rather than the changed list offset

#### Scenario: Browser storage is unavailable

- **WHEN** reading or writing local bookmark storage is refused or quota-exhausted
- **THEN** marked turns remain available through transcript redraws for this page lifetime and the preview states that limit
- **AND** authorization revocation clears those page-only marks before the connection can be used again

### Requirement: Shared Diff context preserves pane and host-path boundaries
GET /api/diff SHALL retain its id/diff envelope, original capture deadline and byte budget. It SHALL check pane reachability before capture. Owner and paired-device readers MAY receive the JSON-quoted actual worktree root in the generated preamble. Guest readers SHALL retain their authorized branch and original patch without this new absolute host-root field. Root-looking text inside a real patch SHALL remain unchanged.

#### Scenario: Read an allowed guest pane with worktree context
- **WHEN** a guest requests Diff for an explicitly shared pane
- **THEN** it receives that pane's branch and original patch without the new absolute worktree-root preamble
- **AND** a denied or unauthenticated request never invokes capture

### Requirement: Browser Diff shares collapsed hierarchy and loaded statistics
The browser Diff SHALL use the same directory model and context interpretation as the native reader. It SHALL start directories, files and hunks collapsed, offer Collapse all, preserve original copying and independent wrapping, label incomplete statistics and distinguish a clean metadata-only worktree from patch code. Path and branch text SHALL be rendered as text rather than HTML.

#### Scenario: Expand a directory on a narrow or desktop display
- **WHEN** the reader opens Diff and explicitly expands its directory, file and hunk
- **THEN** the original colored change lines become visible without horizontal overflow of controls
- **AND** Collapse all closes the tree while worktree context and totals remain visible

### Requirement: Pending-history Live names its pane
Browser Live SHALL identify the current pane and unconfirmed history association when showing last-known conversation history. It SHALL retain existing input restrictions, bounded output and scope/credential cancellation.

#### Scenario: A pending-history reader opens Live
- **WHEN** the reader expands an authorized current-pane preview
- **THEN** its pane and association status are visible with the bounded screen tail
- **AND** pending-history input remains unavailable

### Requirement: Coordinated Direct registry and secret-gated route disclosure

The tunnel control plane SHALL serialize Direct account mutations and server authfile reads through a strongly consistent SQLite Durable Object hydrated once from legacy KV, tolerating KV shadow write rate limits. `POST /direct/servers` SHALL disclose a device's current server and code-reserved servers only when the caller presents that device's matching account secret, and `POST /direct/revoke` SHALL authenticate an admin or sync bearer.

#### Scenario: Concurrent Direct mutations preserve all accounts

- **WHEN** multiple devices simultaneously redeem, move, and sync authfiles across edge locations within one second
- **THEN** the `DirectRegistry` Durable Object serializes every mutation in SQLite without lost accounts, duplicate ports, or KV `429` failures

#### Scenario: Unauthenticated server listing omits device assignment

- **WHEN** a caller POSTs `{ deviceId }` to `/direct/servers` without that device's matching Direct `secret`
- **THEN** the control plane returns `200` with only public non-reserved servers and omits `current` and code-reserved servers
- **AND** a caller presenting both `deviceId` and its matching `secret` receives `current` and servers reserved for its code

#### Scenario: Coordinated code revocation

- **WHEN** an operator POSTs `{ code }` to `/direct/revoke` with the configured admin or sync bearer token
- **THEN** `DirectRegistry` atomically removes all accounts minted by that code before deleting the code record, and unauthenticated callers receive `401`

### Requirement: Standard tunnel IPv6 prefix quotas and bounded reaper sweeps

The tunnel control plane SHALL normalize IPv6 client addresses to their `/64` network prefix before keying per-IP Standard tunnel creation counters. Device reclamation SHALL immediately skip already-reaped tombstones that carry no pending replacement without provider API queries, and scheduled sweeps SHALL persist cursor progress within a bounded time budget before reconciling active counts.

#### Scenario: IPv6 interface rotation shares one creation cap

- **WHEN** unregistered devices request new Standard tunnels from distinct addresses within the same IPv6 `/64` prefix
- **THEN** all requests count against the same `cap:ip:<prefix>` 24-hour ceiling and return `429` once `PROVISION_IP_CAP` is reached

#### Scenario: Reaped tombstones skip provider lookups and sweeps stay bounded

- **WHEN** the scheduled sweep visits an already-reaped tombstone without a pending replacement or hits its wall-clock sweep budget
- **THEN** tombstones return immediately with zero Cloudflare Tunnel API calls, `reap:cursor` preserves unvisited keys, and `reconcileActiveCount` still runs

### Requirement: Non-blocking hub loop, conditional transcripts, and remote scope hardening

`gtmux serve` SHALL run `onSlowTick` in a single-flight background goroutine followed by `checkServerMode`, re-verify enrolled and guest bearer tokens before writing SSE events, restrict `GET /api/addresses` to full-scope callers, strip `cwd`, `icon`, and `launch_host` from guest `/api/agents` responses, bound JSON `POST` bodies to 64 KiB, short-circuit unchanged `/api/transcript` `If-None-Match` polls, and mark/audit `/api/send` deliveries.

#### Scenario: Slow tick does not stall SSE or fast nudge ticks

- **WHEN** `onSlowTick` blocks on slow external sampling
- **THEN** radar diffs, fast nudge ticks, and SSE `ping` frames continue on schedule while overlapping slow ticks are skipped

#### Scenario: Revoked token or guest boundary is enforced live

- **WHEN** an enrolled device or guest link is revoked or expires while `/api/events` is open, or a guest requests `/api/addresses` or `/api/agents`
- **THEN** `/api/events` closes on the next event, `/api/addresses` returns `403`, and guest `/api/agents` omits host paths and icons

### Requirement: Enrollment returns optional server display name

`gtmux serve` SHALL accept an optional `--name NAME` override (and `gtmux tunnel --name NAME` SHALL forward an explicit name to its embedded or managed `serve`), resolving `serverName` from `--name`, OS computer name, or short hostname (`.local` and `.localdomain` stripped). `POST /api/enroll` SHALL include non-empty `serverName` in `200` redemption responses while keeping unauthenticated `GET /api/health` unchanged.

#### Scenario: Redeem code on a named Direct server

- **WHEN** a device redeems a valid owner or share code via `POST /api/enroll` against a server started with `--name bwh`
- **THEN** the `200` response includes `"serverName": "bwh"` alongside `{token, deviceId, scope}`, invalid codes still return `401` without `serverName`, and `GET /api/health` returns only `{status, service, boot}`

### Requirement: Per-pane command and skill discovery endpoint
The server SHALL expose `GET /api/pane/commands?id=%N` gated by pane read access, returning the pane's normalized agent key, working directory, built-in/TUI/custom commands, and `SKILL.md` skills with language-agnostic slugs, full rune-bounded descriptions (up to 2,000 Unicode runes, preserving CJK and plain multi-line frontmatter descriptions without byte-length truncation), argument hints, and confirmation metadata.

#### Scenario: Discovering project and user skills with project precedence
- **WHEN** a pane's working directory and user home both define a `SKILL.md` with the same slug
- **THEN** `GET /api/pane/commands` returns the project skill entry once with `source: "project"` and omits the shadowed user copy

#### Scenario: Share guest without pane read scope is denied
- **WHEN** a share-link guest requests `GET /api/pane/commands` for an unshared pane
- **THEN** the server responds with `403 Forbidden`

### Requirement: Dedicated command execution and slash-command routing
The server SHALL expose `POST /api/command` gated by pane input access and support an optional `mode` field on `POST /api/send`, routing explicit commands, Terminal-mode single-line slash commands, and bare single-line control slash commands (`/exit`, `/clear`, `/new`, `/compact`) through TUI keystroke submission rather than native user-prompt wrappers or bracketed paste.

#### Scenario: Executing /exit via command endpoint or bare slash input
- **WHEN** an authorized client sends `/exit` via `POST /api/command` or as a bare single-line input in Chat or Terminal mode
- **THEN** the server routes it via keystroke command execution instead of wrapping it as an ordinary agent prompt

#### Scenario: Multi-skill invocation adapts syntax to the target agent
- **WHEN** a client sends selected skill slugs with a user prompt to `POST /api/command` with `kind: "skill"`
- **THEN** the server formats `$slug` prefixes for Codex panes and `/slug` prefixes for other agents before delivering the turn

### Requirement: Owner-managed remote server registry and CLI
The system SHALL persist paired remote server metadata (`id`, `name`, `url`, `alts`, and `0600`-protected owner `token`) in `~/.config/gtmux/remotes.json` while remaining backward-compatible with legacy bare-token and `{token, alts}` entries, and SHALL expose `gtmux remotes [list|add|remove|rename]` without ever printing bearer tokens to stdout.

#### Scenario: Pairing a remote server via CLI stores its server name and lists it without tokens
- **WHEN** an owner runs `gtmux remotes add <pair-link>` (or `gtmux attach <pair-link>`) against a host whose `POST /api/enroll` returns `serverName`
- **THEN** `remotes.json` records a stable `id`, `name`, `url`, and `0600` owner token, and `gtmux remotes list --json` returns the entry without the token field

#### Scenario: Legacy remotes.json entries remain readable and assignable
- **WHEN** `remotes.json` contains a pre-existing `"https://host.example": "tok"` entry without `id` or `name`
- **THEN** `ListRemotes` synthesizes a deterministic URL-safe `id` and readable fallback `name` without losing the stored token

### Requirement: Owner-only remote server management and transparent reverse proxy API
The server SHALL expose owner-only endpoints `GET /api/remotes`, `POST /api/remotes`, `PATCH /api/remotes`, `DELETE /api/remotes`, and `/api/remote/<id>/api/*` proxying HTTP and SSE requests to paired remotes looked up strictly from `remotes.json`.

#### Scenario: Share guest is denied remote server listing and proxying
- **WHEN** a share-link guest token calls `GET /api/remotes`, `POST /api/remotes`, or `GET /api/remote/bwh/api/agents`
- **THEN** the server responds with `403 Forbidden`

#### Scenario: Owner proxy injects remote bearer token and blocks SSRF or recursive proxying
- **WHEN** an owner requests `GET /api/remote/<id>/api/agents` for a known `<id>` in `remotes.json`
- **THEN** the server forwards the request to `<remote.URL>/api/agents` with `Authorization: Bearer <remote.Token>`, rejects unknown `<id>` with `404 Not Found`, and rejects recursive `/api/remote/<id>/api/remote/...` paths with `400 Bad Request`

### Requirement: Direct remote-link subcommand and service identity

The system SHALL register `remote-link` as the primary hidden Direct client subcommand while keeping `tunnel-client` as an alias. New Direct user-service installations SHALL write `com.gtmux.remotelink` invoking `remote-link --port <port>` and remove any stale `com.gtmux.tunnel` or legacy `com.gtmux.selftunnel` service. Mode switches, teardown, status, doctor, storage maintenance, and menu-bar detection SHALL recognize both labels.

#### Scenario: New Direct install writes com.gtmux.remotelink and cleans legacy agents

- **WHEN** the user installs the Direct background service while a legacy `com.gtmux.selftunnel` or Cloudflare `com.gtmux.tunnel` service file exists
- **THEN** `com.gtmux.remotelink` is written with `remote-link --port <port>`
- **AND** both `com.gtmux.tunnel` and legacy `com.gtmux.selftunnel` are stopped and removed

#### Scenario: Legacy tunnel-client subcommand and selftunnel service remain compatible

- **WHEN** an existing host invokes `gtmux tunnel-client --port <port>` or still has only `com.gtmux.selftunnel` installed
- **THEN** `tunnel-client` routes to the same Direct client handler as `remote-link`
- **AND** `tunnelBackend`, status/doctor checks, teardown (`--unservice` / LAN switch), storage maintenance, and menu-bar detection recognize the legacy service

### Requirement: Automatic Direct service migration during gtmux update

During `gtmux update`, the system SHALL migrate an installed or loaded legacy `com.gtmux.selftunnel` service to `com.gtmux.remotelink` using `remote-link --port <port>`, and refresh any `com.gtmux.remotelink` service still invoking `tunnel-client`. Migration SHALL preserve the configured port (falling back to `8765`), preserve a valid installed `gtmux` executable path, never start an inactive service, and leave no duplicate Direct service files.

#### Scenario: Active legacy selftunnel service migrates smoothly with port and binary preserved

- **WHEN** `gtmux update` runs on a host with an active `com.gtmux.selftunnel` service configured for a custom port and valid `gtmux` executable path
- **THEN** `com.gtmux.remotelink` is written with that executable path and `remote-link --port <port>`
- **AND** `com.gtmux.selftunnel` is unloaded and removed before `com.gtmux.remotelink` is loaded

#### Scenario: Inactive legacy selftunnel service migrates without starting

- **WHEN** `gtmux update` runs on a host whose `com.gtmux.selftunnel` service file exists on disk but is not loaded
- **THEN** `com.gtmux.remotelink` replaces `com.gtmux.selftunnel` on disk
- **AND** `com.gtmux.remotelink` is not started

#### Scenario: Current com.gtmux.remotelink service restarts in place

- **WHEN** `gtmux update` runs on a host whose `com.gtmux.remotelink` service already uses `remote-link` and is loaded
- **THEN** `com.gtmux.remotelink` is restarted without rewriting or removing unrelated services

### Requirement: An owner device may move its Mac to another route remotely

The system SHALL let a PAIRED (owner) device ask its Mac which Direct routes it may use and
move it to one of them, through the Mac's own API. A GUEST token SHALL be refused on both,
and a guest surface SHALL NOT present the operation at all.

The move performed remotely SHALL be the same operation the Mac performs locally: the same
reassignment at the provisioner, the same reconnect, the same result. An unknown route SHALL
be refused without changing anything.

#### Scenario: The owner's phone moves the Mac

- **WHEN** a paired device asks its Mac to move to a route it may use
- **THEN** the Mac moves exactly as it would from its own menu bar, and answers with the
  route it is on

#### Scenario: A guest may not

- **WHEN** a guest token asks for the routes, or asks to move the Mac
- **THEN** both are refused, and nothing changes

#### Scenario: A route that is not there

- **WHEN** the requested route is not one this Mac may use
- **THEN** the request is refused and the Mac stays where it is

### Requirement: Owner-only review flag mutation API and guest payload stripping

`gtmux serve` SHALL expose `POST /api/review-flag` for full-scope callers, accepting JSON `{"pane":"%N","action":"mark"|"clear"|"auto_clear"|"clear_all"}`, validating inputs, updating host review flags, and bumping SSE `agents` revisions without emitting alerts or pushes. Guest callers (`scopeGuest`) SHALL receive `403 Forbidden`, and guest `GET /api/agents` responses SHALL strip `needs_review`, `review_source`, and `review_at`.

#### Scenario: Owner mutation succeeds and guest access is blocked and stripped

- **WHEN** an owner or paired device posts `{"pane":"%12","action":"mark"}` to `/api/review-flag`
- **THEN** the server returns `200 {"ok":true}`, updates the host flag, and bumps the SSE `agents` revision without emitting alerts or pushes
- **AND** when a `scopeGuest` caller posts to `/api/review-flag`, the server returns `403 Forbidden`
- **AND** guest `GET /api/agents` responses never contain `needs_review`, `review_source`, or `review_at`

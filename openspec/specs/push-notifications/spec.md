# Push Notifications Specification

## Purpose

Light up the phone's lock screen when an agent needs you or finishes — even when
the app is closed and the phone is off the VPN — by turning the server's own
agent-transition alerts into APNs pushes via a stateless relay.

## Requirements

### Requirement: Device registration

The system SHALL accept `POST /api/push/register` to store a device's APNs token
on the Mac (`~/.config/gtmux/push-tokens.json`, `0600`), so alerts can be
forwarded even when the app is closed. Push is the owner's: the serve's own token and
paired devices MAY register, and a share-link (guest) caller SHALL be refused `403` at
`POST /api/push/register`, `POST /api/push/activity` and `POST /api/push/unregister`.
The app never registers a guest link, but the server used to accept one and then send
it every alert, panes outside the link's view included (2026-10-06 audit).

#### Scenario: Register a device

- **WHEN** the app obtains its APNs device token and POSTs it
- **THEN** the token is persisted and used for subsequent alerts

#### Scenario: A share link cannot register

- **WHEN** a guest bearer POSTs to `/api/push/register`, `/api/push/activity` or `/api/push/unregister`
- **THEN** the server answers 403 and stores nothing

#### Scenario: A token a share link registered earlier is never sent to

- **WHEN** the store holds a token whose `deviceId` is a share link, or a device no longer on the roster (registered before registration was owner-only)
- **THEN** no alert, badge, test or Live Activity push is sent to it, and the token stays in the store, inspectable and removable with `gtmux devices --forget-push`

### Requirement: Choose notification sources per paired Mac

The phone SHALL offer an independent notification switch for each owner-paired Mac
in the Servers list, without changing which Mac is open. Existing pairings SHALL
default to enabled, and re-pairing the same Mac SHALL preserve the choice. Guest
links SHALL NOT register for owner alerts or show this switch. The device-wide
notification and alert-kind settings SHALL apply across the selected Macs.

The app SHALL reconcile the APNs token with every owner Mac on launch, after a
setting changes, and when the app returns to the foreground. An enabled Mac
receives `POST /api/push/register`; a disabled Mac receives
`POST /api/push/unregister` for the APNs token (including silent badge pushes).
If the device-wide setting is off or both alert kinds are off, all owner Macs SHALL
be unregistered.

The Live Activity SHALL follow the same choice for the open Mac. While that Mac may
not notify (its switch, the device-wide switch, or both alert kinds off), the app
SHALL NOT start or update a Live Activity for it, nor register its activity token.
When that choice turns off, the app SHALL send that Mac `POST /api/push/unregister`
with the activity token (so the Mac stops updating the card and pushes it an `end`)
and SHALL end the card locally even if the Mac cannot be reached. Turning a single
alert kind off SHALL NOT affect the Live Activity. Turning the choice back on SHALL
let the next refresh start a card and register its token, with no further step. Reconciliation
SHALL be serialized per Mac so a delayed older request cannot override the
latest choice, while an offline Mac does not block another Mac's setting.
An unreachable Mac SHALL appear as pending sync, with an explicit warning that it
may still notify (or may not notify yet) until the setting reaches it. The app SHALL
retry by itself when that Mac answers again, as well as on the triggers above; there
SHALL be no separate retry control, because the reader cannot make an unreachable Mac
answer. The app MAY use alternate addresses reported by that same pairing. It SHALL NOT
silently claim success.

The Servers page SHALL show each Mac as a row of exactly two lines (mobile-app,
"The Servers page says which Macs answer and which one is open"): the name with a
notification bell and More options, and a status line. The row's connect target SHALL
be separate from the bell. The bell SHALL be exposed to accessibility as a switch and
convey the stored preference. The address SHALL be shown in More options rather than
on the row. A pending setting SHALL be said on the status line, never as a line of its
own; a sync in flight SHALL NOT be shown at all, so tapping a bell or a Mac never
resizes a row. The global-pause notice SHALL appear once for the list, not per row.
Only the connected Mac SHALL carry a filled green connection marker, and server-mode
state SHALL NOT leak across Macs. Guest links SHALL be grouped separately and omit the
bell. More options SHALL hold removal with confirmation. Phone and iPad SHALL use the
same bounded content component.

#### Scenario: A selected Mac is offline

- **WHEN** a selected Mac loses connection
- **THEN** its status line says it cannot be reached rather than Connected, without
  altering its notification preference

#### Scenario: A healthy list reads one line per Mac

- **WHEN** the phone is paired to three Macs, one connected, none pending
- **THEN** each Mac takes one row of the same two lines, name and status, with no
  address shown
- **AND** More options names the Mac and shows its address

#### Scenario: Mute one of several Macs

- **WHEN** the phone is paired to A and B and the user disables notifications from B
- **THEN** B drops this phone's APNs token while A stays registered
- **AND** switching the open Mac does not alter either preference

#### Scenario: Muting the open Mac ends its Live Activity

- **WHEN** a Live Activity is showing for the open Mac and the user turns that
  Mac's notifications off
- **THEN** the Mac is asked to drop the activity token and the card ends
- **AND** no later refresh starts a new card until notifications are turned on

#### Scenario: One alert kind off keeps the Live Activity

- **WHEN** the user turns off only the `done` alert kind
- **THEN** the Live Activity keeps updating

#### Scenario: Mac is offline when muted

- **WHEN** the phone cannot reach B to unregister its token
- **THEN** B's status line says it cannot be reached and that it may still notify
  until the setting reaches it, with no retry control
- **AND** the unregistration is retried when B answers again, and on a later
  foreground reconciliation

#### Scenario: Notification quick reply belongs to another Mac

- **WHEN** a notification names a uniquely paired owner Mac other than the open one
- **THEN** a quick reply is sent to that Mac's pane
- **AND** an ambiguous or unknown Mac name never causes input on the open Mac
- **AND** the match uses the Mac's own name, never a name the user gave it on the
  phone

#### Scenario: Tapping a bell does not move the list

- **WHEN** the user taps a Mac's bell and the setting is sent to every owner Mac
- **THEN** no row changes height while the requests are in flight

### Requirement: Device unregistration on server removal

The system SHALL accept `POST /api/push/unregister` to drop a device's tokens from a
Mac, so that Mac stops pushing to a phone that has removed it as a paired server: the
APNs `token` stops alerts and silent-badge pushes, and the optional `activityToken`
stops Live Activity lock-screen updates, with the Mac pushing a Live Activity `end`
so a card it was keeping alive disappears. The endpoint is idempotent (200 even if a
token was never registered) and requires at least one of `token`/`activityToken`.
Each Mac keeps its own token set, so unregistering from one paired server SHALL NOT
affect push delivery from the others. The app calls it best-effort when the user
removes a paired Mac.

#### Scenario: Remove one of several paired servers

- **WHEN** a device is paired with servers A and B and the user removes server B
- **THEN** the app POSTs the device token to B's `/api/push/unregister`
- **AND** B drops the token and stops pushing that device's alerts
- **AND** A still has the token and keeps pushing its own alerts

#### Scenario: Removed server leaves the Live Activity

- **WHEN** the user removes the server the Live Activity is tracking
- **THEN** the app POSTs its Live Activity token to that server's `/api/push/unregister`
- **AND** the server drops the activity token and pushes a Live Activity `end`
- **AND** the server no longer sends lock-screen tally updates for that device

### Requirement: The Live Activity names the Mac as the user named it

The Live Activity SHALL show the open Mac under the name the user gave it on this phone
(its own name when the user gave none). The name is fixed for an activity's lifetime, so
when the user renames the Mac the app SHALL end that activity and start one under the
new name at the next tally update.

#### Scenario: Renaming the tracked Mac

- **WHEN** a Live Activity is showing for "Mac Studio" and the user renames it "Studio"
- **THEN** the lock screen shows "Studio" from the next tally update on

### Requirement: Live Activity survives a serve restart

The app SHALL re-assert its CURRENT Live Activity push token whenever it (re)connects to
the serve, so lock-screen updates survive a serve restart without relaunching the app.
The serve keeps Live Activity tokens IN MEMORY (per-activity/ephemeral, not persisted
like device tokens), so a restart drops them; and the OS fires the push-token callback
only on a token CHANGE, which a restart is not — so without this re-assert an ongoing
activity would go stale. A restart drops and reopens the SSE stream, so the connection
goes offline → live, which is the trigger.

#### Scenario: Serve restart, then reconnect

- **WHEN** the serve restarts (e.g. after `gtmux update`), dropping its in-memory Live
  Activity token, and the app's connection returns to live
- **THEN** the app re-POSTs its current Live Activity token to `POST /api/push/activity`,
  and lock-screen tally updates resume — no app relaunch needed

### Requirement: Live Activity goes stale when the server is unreachable

A Live Activity update SHALL carry a stale-date so a dead/unreachable server (which stops
pushing) lets iOS mark the lock-screen card stale on its own, and the widget SHALL render
a distinct "offline" state (dimmed + an offline marker) instead of a frozen tally that
reads as live. To keep a healthy-but-idle server from going stale between changes, the
serve SHALL re-push the last tally on a heartbeat shorter than the stale-date window. Both
the relay push (`aps.stale-date`) and the app's local updates (`ActivityContent.staleDate`)
set the date, so the killed-app (push-only) and foreground (app-driven) paths both hold.

#### Scenario: Server dies with the app closed

- **WHEN** the paired Mac stops reaching the phone (network switch, serve killed) and the
  app is backgrounded/killed, so no more Live Activity pushes arrive
- **THEN** iOS marks the activity stale at the last push's stale-date, and the widget dims
  the tally and shows an "offline" marker — rather than showing the frozen counts forever

#### Scenario: Healthy but idle server

- **WHEN** the serve is alive but the tally hasn't changed for a while (no on-change push)
- **THEN** the serve's heartbeat re-pushes the last tally within the stale-date window, so
  the card stays live (never falsely shows "offline")

### Requirement: Server-derived alerts drive push

The system SHALL derive `waiting`/`done` alerts from its own ~1.5s diff loop (not
by draining the notify queue) and forward each to the relay for delivery.

Successful `done` alerts SHALL require a verified turn-end hook or an explicit
terminal boundary belonging to the current session. Screen/CPU quietness and
idle-time cache files SHALL NOT constitute completion evidence. Completion copy
SHALL describe the end of a turn, not claim the user's whole task is complete.

#### Scenario: A running turn becomes quiet

- **WHEN** the radar displays idle from screen/CPU evidence without a verified end
- **THEN** no `done` alert or push is emitted, including after repeated polls

#### Scenario: Completion evidence arrives after the idle display

- **WHEN** the server observed working, then unconfirmed idle, then that turn's verified successful end
- **THEN** it emits one `done` alert when the evidence arrives
- **AND** failure, disappearance, changed session identity or revoked notification consent cancels pending attention
- **AND** startup idle and repaints of an already observed completion do not replay it

#### Scenario: A queued completion is superseded

- **WHEN** a completion is queued and the session starts another turn, changes identity or disappears before delivery
- **THEN** the queued push is dropped
- **AND** the current successful completion generation and consent are rechecked before each device delivery, including after a slow previous delivery

#### Scenario: Agent goes waiting

- **WHEN** an agent transitions any→waiting
- **THEN** a `waiting` alert is forwarded to the relay for push

### Requirement: Stateless APNs relay

The system SHALL deliver pushes through a stateless relay that holds the APNs key
(ES256 JWT + HTTP/2) and stores no device state or content — a request is only a
token + a one-line title/body + `pane`/`kind`. Secrets come from the environment
only, never the repo.

#### Scenario: Relay forwards to APNs

- **WHEN** the relay receives a `/push` with a device token and copy
- **THEN** it signs a JWT and delivers to APNs, returning ok/failure

#### Scenario: Sandbox vs production

- **WHEN** the app is a debug device build (aps-environment=development)
- **THEN** the relay MUST target sandbox APNs (`APNS_ENV=sandbox`) to match the
  token, else delivery fails

### Requirement: Push is network-independent

Push SHALL arrive over any network Apple can reach (cellular, foreign Wi-Fi),
independent of whether the phone can reach the Mac. The tunnel is only needed for
the live view.

#### Scenario: Phone off the VPN

- **WHEN** the phone cannot reach the Mac but is online
- **THEN** lock-screen alerts still arrive; tapping one deep-links to the agent
  (the live pane loads only once the phone can reach the Mac again)

### Requirement: Push tokens are bound to the enrolled device

Each registered APNs push token SHALL carry the roster id of the enrolled device that
registered it (`DeviceToken.deviceId`). The server SHALL derive it at
`POST /api/push/register` from the caller's own roster entry (the bearer token's
enrolled device), NOT from the request body — a caller cannot claim another device's
id. A token registered without a resolvable roster entry (e.g. a token persisted before
this capability) SHALL have an empty `deviceId` and be treated as UNLINKED (legacy).
A token registered with the serve's own token SHALL instead carry `origin:"master"`,
stamped server-side like `deviceId` and never read from the request body. A token with
neither is UNATTRIBUTED: nothing in it tells the owner's phone from a share link's (before
registration was owner-only, v0.28.0 stored a guest's token with no id at all), so the
server SHALL keep it but SEND NOTHING to it until it is registered again. The owner's app
re-registers on launch, on returning to the foreground, on a settings change and when the
Servers page finds a pending Mac reachable; a registration attributes the token only when
it SUCCEEDS, which needs the app's and that Mac's notifications on, an owner pairing and
an APNs token, and the Mac reachable (an offline Mac stays pending; notifications off sends
an unregister instead). A share link cannot register, so it cannot attribute one.
`gtmux devices --push` lists unattributed tokens as paused, with that recovery and the
`orphans` cleanup.
A Live Activity token SHALL be bound the same way at `POST /api/push/activity`, in
memory with the token itself.

#### Scenario: Register stamps the device id

- **WHEN** a paired device calls `POST /api/push/register` with its bearer token
- **THEN** the stored `DeviceToken` carries that device's roster id as `deviceId`

#### Scenario: Legacy tokens are paused until the owner registers again

- **WHEN** a token loaded from disk has neither `deviceId` nor `origin` (registered before either existed)
- **THEN** it is kept but no push is sent to it, and `gtmux devices --push` reports it as paused
- **AND** when the owner's app registers that token again successfully, with a paired device's token or the serve's own, it is attributed and sent to from then on; a share link's attempt is refused and leaves it paused

### Requirement: Revoking a device drops its push token

When an enrolled device (or a guest share link) is revoked, the server SHALL also
unregister every push token bound to that device id, its Live Activity tokens included,
so a removed/estranged device is no longer sent notifications — without editing the
on-disk token store. Each send checks its token's device, so a send prepared after the
revoke skips it; a request already handed to the relay (or by the relay to APNs) is not
recalled. An empty device id SHALL NOT match any token (a legacy revoke cannot
blanket-drop unlinked tokens).

#### Scenario: Revoke stops notifications

- **WHEN** `POST /api/devices/revoke` removes a device that had registered a push token
- **THEN** that device's push token is dropped and no new push is sent to it

#### Scenario: Revoke ends the device's Live Activity updates

- **WHEN** `POST /api/devices/revoke` removes a device that had registered a Live Activity token
- **THEN** that activity token is dropped, and the next tally update goes only to the devices that remain

#### Scenario: Legacy revoke is not a blanket drop

- **WHEN** a device with no bound token (empty id) is revoked
- **THEN** no unlinked (legacy) tokens are dropped

### Requirement: The push-token store is inspectable and clearable

The server SHALL expose the registered push-token store to the MASTER token (the Mac's
own CLI) for inspection and cleanup, and SHALL refuse any non-master caller (`403`):

- `GET /api/push/tokens` SHALL return each token REDACTED (a short prefix only, never the
  full secret) with its `deviceId`, platform, env, and kinds.
- `POST /api/push/forget` SHALL drop tokens by selector — `{deviceId}` (that device's
  tokens), `{orphans:true}` (only UNATTRIBUTED tokens: an empty `deviceId` and an `origin` other than `master`; a token bound to a device that is gone is selected by that device id, not by `orphans`), or `{all:true}` (every token)
  — persist the change, and return the count removed.

The CLI SHALL surface this as `gtmux devices --push` (the roster annotated with each
device's push binding + a count of unlinked tokens) and
`gtmux devices --forget-push <device-id|orphans|all>`.

#### Scenario: Inspect never leaks the token

- **WHEN** the master token calls `GET /api/push/tokens`
- **THEN** each entry shows a redacted token prefix (not the full token) plus deviceId,
  platform, env, and kinds

#### Scenario: Clear orphaned legacy tokens

- **WHEN** the master calls `POST /api/push/forget {orphans:true}`
- **THEN** only unattributed tokens — an empty `deviceId` and no `origin:"master"` — are
  removed and the store is persisted; a token registered with the serve's own token is kept
  even though its `deviceId` is empty

#### Scenario: A non-master caller is refused

- **WHEN** a device or guest token calls `GET /api/push/tokens` or `POST /api/push/forget`
- **THEN** it is refused (`403`)

### Requirement: The supervisor does not notify as a worker

The system SHALL NOT emit worker alerts — and therefore SHALL NOT push notifications — for
the supervisor session. The supervisor is a meta layer that the session list deliberately
does not present as one more session, and a push about something the user cannot find in
that list is a contradiction: it makes the meta layer read as broken rather than as a
layer. Suppression SHALL be scoped to the supervisor's ROLE and SHALL NOT mute workers,
and it SHALL NOT suppress the change signal that keeps the supervisor's own card live —
only the alert. A notification in the supervisor's own voice remains a separate design; it
is not this one wearing worker wording.

#### Scenario: The supervisor blocks on the user

- **WHEN** the supervisor enters a waiting state
- **THEN** no push notification is sent for it, while a worker entering the same state
  still notifies

#### Scenario: The supervisor finishes a turn

- **WHEN** the supervisor goes from working to idle
- **THEN** no completion notification is sent for it

### Requirement: A notification opens the surface its session belongs to

Tapping a notification SHALL open the same surface that opening that session from the
session list opens. A session presented by a dedicated surface SHALL NOT be opened by a
notification into the generic one, since that contradicts the distinction the list makes.

#### Scenario: Tapping a supervisor notification

- **WHEN** the user taps a notification belonging to the supervisor
- **THEN** the supervisor's own command surface opens, not the generic session detail

### Requirement: Desktop notification consent
Desktop alerts SHALL require both follow and notification consent. Status-only rows SHALL NOT contribute to managed Live Activity or badge totals. Enrollment SHALL NOT replay existing waiting/done state. Delivery SHALL recheck consent and SHALL preserve session-specific identity without offering input.

#### Scenario: Independent notification
- **WHEN** HQ follow is enabled with notifications off
- **THEN** no waiting or completion push is emitted

#### Scenario: Revocation
- **WHEN** an alert is queued before permission is disabled
- **THEN** delivery refuses it

#### Scenario: Other agents
- **WHEN** a new terminal pane appears waiting
- **THEN** the existing waiting alert behavior is retained

### Requirement: Verify APNs wire parity across relay implementations

The Go reference relay and deployed Worker SHALL share executable contract fixtures for APNs payloads and headers, including alert, silent, waiting options and Live Activity update/end requests. The Go relay SHALL preserve the APNs rejection status in its structured error response so the real serve relay client can retire a 410 token. Live Activity SHALL use its dedicated topic and push type rather than an ordinary alert. Per-token environment SHALL select the official production or sandbox APNs endpoint; injected test gateways MAY retain their explicit endpoint.

#### Scenario: APNs reports a dead token through the Go relay

- **WHEN** APNs responds with 410
- **THEN** the relay returns a structured APNs error and the real HTTP relay client classifies the token as gone

#### Scenario: A Live Activity is updated or ended

- **WHEN** the relay receives Live Activity content state and event fields
- **THEN** both implementations emit the same dedicated APNs headers and aps fields for the shared fixture

### Requirement: Relay requests fail closed and bound incoming JSON
The relay SHALL require a configured bearer for push operations and SHALL reject a caller without the matching bearer before reading its body. A missing relay credential SHALL leave health available while push returns 503. Incoming push JSON SHALL be one object of at most 65,536 streamed bytes; missing or misleading length headers SHALL NOT bypass that budget. The Go reference listener SHALL bound request reads independently of the downstream provider timeout.

#### Scenario: Relay credential is missing
- **WHEN** a relay has no configured bearer
- **THEN** push returns 503 without contacting APNs and health remains readable

#### Scenario: Oversized or malformed push
- **WHEN** an authenticated caller sends oversized JSON, including chunked input or padding after a valid object
- **THEN** the relay returns 413 before provider work
- **AND** malformed or multiple JSON values and non-object roots return 400

#### Scenario: Compatible request at the limit
- **WHEN** one valid object occupies exactly 65,536 bytes including whitespace
- **THEN** its supported fields and provider response behavior remain compatible

### Requirement: Hardened push relay validation, rate limits, and reference parity

Both push relay implementations SHALL compare bearer tokens in constant time over SHA-256 digests, accept `POST /` alongside `POST /push`, validate APNs device tokens against `/^[0-9a-fA-F]{32,512}$/` with HTTP `400` before gateway requests, return HTTP `503` when Android FCM is unconfigured, and return HTTP `400` for invalid client FCM intents. The Worker relay SHALL bound APNs fetches to 8 seconds and rate-limit per-IP (`/64` IPv6) bursts.

#### Scenario: Malformed APNs token or APNs timeout

- **WHEN** an authenticated caller sends an APNs token outside `/^[0-9a-fA-F]{32,512}$/` or APNs exceeds the 8-second timeout
- **THEN** invalid tokens fail closed with `400 {"error":"bad token"}` before gateway calls, and Worker APNs timeouts return `502`

#### Scenario: Scraped relay bearer floods from one IP or IPv6 /64

- **WHEN** authenticated push requests from one IPv4 address or IPv6 `/64` prefix exceed `RELAY_IP_RPM` within one minute
- **THEN** `relay-worker` returns `429` before contacting APNs or FCM

#### Scenario: Android FCM parity across Worker and Go relays

- **WHEN** an authenticated caller posts an Android intent to `/` or `/push`
- **THEN** both relays return `503` when FCM is unconfigured, `400` for `liveActivity`, oversized (`>4096B`), or malformed-token intents, and `502` for provider failures

### Requirement: Asynchronous badge fan-out, APNs token hygiene, and bounded collapse IDs

`PushManager.OnTally` SHALL dispatch silent badge updates asynchronously, push registration endpoints SHALL reject tokens exceeding 512 bytes, `sendNotification` SHALL retire persisted iOS tokens only when APNs reports `410` or `400` with reason `BadDeviceToken`, `SetStatusSource` SHALL read a short-TTL cached radar snapshot, and native `CollapseID` values exceeding 64 bytes SHALL be SHA-256 hashed.

#### Scenario: Dead iOS token is retired while transient errors keep registration

- **WHEN** the push relay returns APNs `410` or `400` `BadDeviceToken` for an iOS token versus `400` `PayloadTooLarge` or `502`
- **THEN** the dead token is unregistered and persisted while transient or payload-shape errors retain the token

### Requirement: Worker StopFailure triggers burst-gated desktop attention and mobile error push alerts
When a non-supervisor worker transitions into errored idle (`StopFailure`), gtmux SHALL emit a burst-gated desktop `attention` notification when not viewed and a `kind: "error"` SSE/push alert routed to devices wanting `error`, `waiting`, or all kinds.

#### Scenario: Fresh errored-idle transition pushes alert with error summary
- **WHEN** a worker pane transitions from working to idle with `Errored: true` and `ErrorText`
- **THEN** the server hub emits `Alert{Kind: "error", ErrorText}` and `PushManager` delivers it to eligible tokens subscribed to `waiting` or all kinds with `options: 0`

### Requirement: Relay supports full Live Activity lifecycle, source timestamps, and rich alert headers
Both `relay-worker/` and `relay/` SHALL emit identical APNs and FCM payloads for optional Live Activity fields (`event` start/update/end, source `timestamp`, `dismissal-date`, `relevance-score`, `attributes-type`, `attributes`, `apns-priority` 5/10) and alert fields (`thread-id`, `interruption-level`, `apns-expiration`, `android.collapse_key`, `agentKey`, `serverId`, `sessionId`, `homeId`, `promptId`, `errorText`, `dismissPane`), omitting unset optional keys for backwards compatibility.

#### Scenario: Live Activity end and start intents match across Worker and Go relay
- **WHEN** `event: "end"` includes `dismissalDate` or `event: "start"` includes `attributesType` and `attributes`
- **THEN** `relay-worker` and `relay` emit identical `aps` payloads and `apns-priority` headers

#### Scenario: FCM alert includes collapseId and error kind
- **WHEN** an Android `PushIntent` sets `kind: "error"` and `collapseId`
- **THEN** both relays set `android.collapse_key` alongside `data.collapseId` and preserve `data.kind = "error"`

### Requirement: Server Live Activity delivery is ordered, bounded, and lifecycle-complete
`hub` and `PushManager` SHALL sort waiters by recency so headline fields match `Items[0]`, bound `errored`/`bg`/`running` and `paneId`/`agent` within APNs size limits, serialize per-token updates with source timestamps, end with `dismissal-date` on unregister or empty fleet, evict prior same-device tokens, clear tokens on `Forget`, support Push-to-Start (`POST /api/push/activity-start`), and expose failure counters in `/api/push/tokens` and `doctor`.

#### Scenario: Two waiting agents keep headline, timer, and items aligned
- **WHEN** two agents are waiting with different `Since` timestamps
- **THEN** `Tally.WaitingSession`, `Tally.WaitingTitle`, `Tally.WaitingPane`, and `Tally.Items[0]` all refer to the same most-recent waiter

#### Scenario: Empty fleet or unregister dismisses the Lock Screen card immediately
- **WHEN** all worker sessions exit or `UnregisterActivity` is called
- **THEN** `PushManager` sends `event: "end"` with `dismissalDate` set to current time instead of refreshing a `0/0/0` state

### Requirement: Notifications isolate multi-host collapse IDs, avoid badge storms, dismiss resolved prompts, and guard quick replies
`PushManager` and `hub` SHALL scope `apns-collapse-id` by server identity, emit silent `pushBadge` only when `Waiting` changes, send targeted `dismissPane` silent pushes when a waiting pane resolves, step and cap re-nudges (`5m -> 15m -> 30m`, max 3), prepend the prompt headline above numbered choices in `optionsBody`, and reject `POST /api/send` with `409 Conflict` when a supplied `prompt_id` no longer matches the pane's current prompt.

#### Scenario: Working-to-idle transition with unchanged zero waiting count does not emit silent badge zero
- **WHEN** a worker finishes (`working -> idle`) while `Waiting` stays `0`
- **THEN** `done` alert is dispatched without an extra `pushBadge(0)` silent push

#### Scenario: Resolved waiting pane emits targeted silent dismiss
- **WHEN** a waiting pane transitions to `working` or `idle`
- **THEN** `PushManager` sends a targeted `silent: true` push with `dismissPane` set to that pane

#### Scenario: Quick reply with stale prompt_id is refused
- **WHEN** `POST /api/send` carries a `prompt_id` that does not match the pane's live waiting prompt
- **THEN** the server responds `409 Conflict` without typing into the pane

### Requirement: Mobile Live Activity aligns state, lifecycle, Push-to-Start, and deep links
The iOS Widget, ActivityKit module, and RN Live Activity layer SHALL sort waiters by recency, exclude `statusOnlyDesktop` rows, render `errored`/`bg`/`running` and bundled agent icons, freeze timers and dim Dynamic Island when stale, avoid idle `0` in compact trailing, serialize ActivityKit lifecycle calls, subscribe to `onPushToken`/`onPushToStartToken`/`activityStateUpdates`, support multi-host cards, and deep-link card/row taps via `gtmux://pane?...`.

#### Scenario: Waiter headline and items stay aligned while statusOnlyDesktop rows are excluded
- **WHEN** multiple workers are waiting and a `statusOnlyDesktop` session is present
- **THEN** `buildActivityItems` and `AgentsContext` exclude the status-only desktop row and align headline fields with the most-recent waiter in `items[0]`

#### Scenario: Cold-start stop and token lookup never rely solely on JS memory flags
- **WHEN** the app restarts after a crash with an existing Live Activity still on the Lock Screen
- **THEN** `LiveActivity.stop()` invokes native `end()` and `getPushToken()` falls back to `Activity.activities`

### Requirement: Mobile notifications handle errors, native sessions, inline reply, foreground targeting, and Android parity
The iOS and Android notification layers SHALL render `kind == "error"` distinctly, support native sessions without tmux panes, ignore `gtmux-test` taps, keep `PushBridge` active on `ServersScreen`, route by `serverId` first, fall back across `alts` with `prompt_id` on quick/inline replies, natively dismiss resolved waiting banners, suppress foreground banners only for the exact active pane, and on Android use split HIGH/LOW channels where `silent badge=0` never cancels `done`/`error` alerts.

#### Scenario: Android silent badge zero preserves done and error notifications
- **WHEN** Android receives a silent `badge=0` push for a server that has an active `done` or `error` notification
- **THEN** only waiting-channel notifications for that server are canceled while `done` and `error` notifications remain visible

#### Scenario: Multi-host notification routes by stable serverId and ignores gtmux-test taps
- **WHEN** two paired Macs share a display name and a push arrives with `serverId`, or a user taps a `gtmux-test` sample notification
- **THEN** `sourceForPush` resolves the exact Mac via `serverId`, and tapping `gtmux-test` does not navigate to a broken pane screen

### Requirement: Gated Dynamic HQ Summary Push (`hq-highlight`)
The local server MUST provide a master-only `POST /api/hq/notify` endpoint (invoked by `gtmux hq notify`) that delivers HQ-authored summary pushes (`kind: "hq-highlight"`) under quiet-hours, presence, hourly rate-limit, and dedup cooldown gates, and mobile apps MUST route notification taps to the target pane/session or HQ view.

#### Scenario: Quiet hours and DeepFocus suppress non-critical HQ highlight pushes
- **WHEN** `gtmux hq notify` sends a non-critical highlight during configured quiet hours or while presence is `deep_focus`
- **THEN** the server suppresses delivery, records the suppression reason in the audit journal, and sends zero push requests to the relay.

#### Scenario: Hourly cap and dedup cooldown bound HQ highlight notifications
- **WHEN** repeated highlights target the same dedup key within the cooldown window or exceed the hourly rate ceiling
- **THEN** the server suppresses excess notifications and returns a structured suppressed verdict without calling the relay.

### Requirement: Host-side push notification snooze

The server SHALL expose an owner-only `POST /api/push/snooze` endpoint that persists per-token `SnoozeUntil` (`0..86400` seconds, `0` clears), suppresses visible alert pushes (`waiting`, `done`, `error`, `hq-highlight`) until expiry while keeping silent badge/dismiss and Live Activity updates active, and surfaces active `snooze_until` in `GET /api/push/tokens`. Mobile `SNOOZE_30M` SHALL call `/api/push/snooze` with alt failover and fall back to legacy local snooze only on `404`/`405`.

#### Scenario: Owner snoozes alerts and delivery resumes automatically on expiry

- **WHEN** an enrolled owner device POSTs `{"duration_sec": 1800}` to `/api/push/snooze`
- **THEN** the server returns `200` with `ok`, `snooze_until`, `duration_sec`, and `matched`, persists `SnoozeUntil` across restarts and routine token re-registrations, and exposes active `snooze_until` in `GET /api/push/tokens`
- **AND** visible `waiting`, `done`, `error`, and `hq-highlight` pushes are suppressed while silent badge sync, silent dismiss, and Live Activity updates continue
- **AND** once `snooze_until` passes, visible alert pushes resume automatically without another client request and `GET /api/push/tokens` omits `snooze_until`

#### Scenario: Clear snooze immediately with duration_sec zero

- **WHEN** an owner device POSTs `{"duration_sec": 0}` to `/api/push/snooze`
- **THEN** `snooze_until` is cleared to `0` and subsequent visible alert pushes deliver immediately

#### Scenario: Invalid snooze payloads and non-POST requests fail closed

- **WHEN** a caller sends negative, missing, or `> 86400` `duration_sec`, an empty or `> 512` byte `token`, malformed JSON, an oversized body, or a non-POST method to `/api/push/snooze`
- **THEN** the server returns `400` for invalid/malformed inputs, `413` for oversized JSON, and `405` for non-POST without mutating state

#### Scenario: Guest caller and cross-device snooze attempts are isolated

- **WHEN** a guest share-link caller posts to `/api/push/snooze`
- **THEN** the server returns `403` and modifies nothing
- **WHEN** paired device A posts to `/api/push/snooze` targeting paired device B's push token
- **THEN** the server matches zero tokens (`matched: 0`) and leaves device B's snooze state untouched

#### Scenario: Mobile SNOOZE_30M uses host-side snooze and falls back only on 404 or 405

- **WHEN** the user taps `SNOOZE_30M` on a notification for a Mac supporting `/api/push/snooze`
- **THEN** the app calls `POST /api/push/snooze` (failing over across alternate URLs on transport/5xx errors) and on `200` cancels any legacy timer without unregistering push or scheduling a JS timer
- **AND** on authoritative `400`, `401`, or `403` responses, the app stops trying alternate URLs without unregistering push
- **WHEN** an older Mac answers `404` or `405`
- **THEN** the app falls back to the legacy unregister-and-30m-timer path

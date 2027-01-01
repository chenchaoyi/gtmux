# gtmux remote HTTP contract — `v0`

The single source of truth for the boundary between `gtmux serve`
(`internal/server`) and the remote mobile app (`mobileapp/`). It is
**versioned**: breaking changes bump the version and the prefix. `v0` names
the contract generation, not the product release: the mobile app has shipped,
and the current routes below use `/api/…`, without a `/v0` prefix. Changes must
account for clients already in use.

## Separate MCP listener

`gtmux mcp --remote-config FILE` owns an independent loopback listener. It supports stateless Streamable HTTP `POST /mcp` and `GET /.well-known/oauth-protected-resource[/mcp]`. It never adds a route to `gtmux serve`. Each POST requires a resource-specific OAuth bearer token. The body limit is 96 KiB. See [policy and scopes](../docs/design/agent-connections.md#4-connect-a-remote-assistant).

## Conventions

- Base: `http://<mac-host>:<port>` on a reachable local network, or the HTTPS
  address supplied by a tunnel. `gtmux serve` defaults to `0.0.0.0:8765`
  (all IPv4 interfaces); `--bind` and `--port` change this. Network exposure
  depends on the host's interfaces, routing, firewall and tunnel configuration.
- **Auth:** `/api/health` is unauthenticated; `POST /api/enroll` accepts an
  enrollment code instead of a bearer token. Other `/api/*` routes require
  `Authorization: Bearer <token>`. The master token is generated and persisted
  (`0600`) at `~/.config/gtmux/serve-token` on first `gtmux serve`, or supplied
  with `--token`. Paired devices and share links have their own enrolled tokens.
  A bad/absent token → `401`; a valid token still needs the permission required
  by the endpoint. See the scope and enrollment sections below.
- All JSON responses are UTF-8. Errors use `{"error":"<message>"}` with a
  matching HTTP status.
- **Writes:** the API can send terminal input, create sessions, upload files,
  manage pairing/share links, switch routes and change other Mac settings.
  Each endpoint below describes its permissions. `/api/send` needs input
  permission for its target pane; an authorized send can run commands as the
  Mac user. `/api/focus` selects a pane and activates its terminal without
  typing input.

## Endpoints

### `GET /api/health` — liveness / reachability (unauthenticated)

For the app's "can I reach this Mac?" self-check. No token required.

```
200 {"service":"gtmux","status":"ok","boot":"<16 hex>"}
```

`boot` (additive) is a random id that changes every time serve starts. Enroll codes
live only in the serve's memory, so a code minted under one boot is gone under the
next; a pairing window compares the two and mints a fresh code when they differ. It
is absent when the serve has no enrollment configured. It is random rather than a
start time, so this unauthenticated probe says nothing about uptime.

### `GET /api/addresses` — where else this Mac answers (any scope)

A paired client stores the address it scanned, and that address carries one Direct
server's host name. When the Mac moves to another server (`gtmux tunnel --server <id>`,
`openspec/changes/archive/2026-09-23-direct-server-choice`) the address dies, and without this the client has
nothing to try: it reports the Mac unreachable until someone scans a fresh pairing code.

```
200 {"addresses":["https://sh.example.dev/p35047","https://la.example.dev/p35047"],
     "current":"https://sh.example.dev/p35047",
     "server":{"id":"sh","en":"Shanghai","zh":"上海"}}
```

`addresses` is this Mac's port on every Direct server it may use, THE ONE IN USE FIRST,
and `current` repeats that first entry. `server` (additive, optional) is the server
carrying this Mac right now, named as a PLACE in both languages, so each surface renders
the one its reader uses. The phone shows it in Settings; an owner can open the
route picker there and switch an available Direct route through `POST /api/routes`.
It is absent when there is nothing to name: a LAN address, the standard tunnel, or a
provisioner with no server list. Only `https://` entries are ever returned: a
client sends its bearer token to these. The list is empty when no tunnel is running, which
is an ordinary answer and not an error.

A client fetches it on connect, keeps it with the pairing, and when its saved address stops
answering tries the others before reporting the Mac unreachable. Trying another server is
safe by construction: a device's reverse port is unique across the fleet, so no other
device can be behind that path on any server.

The pairing QR still carries ONE address, because a QR's module count is the constraint
there; a device that paired and never connected therefore knows only that address, and has
to scan again if the Mac moved meanwhile.

### `GET /api/agents` — the agent radar

For an owner, returns the **byte-identical** `gtmux agents --json` array, so CLI,
menu-bar app, and mobile app share one shape. Guest responses retain only rows
whose `pane_id` is on that link's view allowlist. Native rows can still appear
without a tmux server; the array is empty when there are no visible agent or
watched-pane rows. Native rows have empty tmux location fields and cannot be
focused or sent input.

```
200 [ {agent}, … ]    // application/json
401 {"error":"unauthorized"}
```

`agent` object (stable fields; see `internal/radar/agents.go` `agentJSON`):

| field | type | meaning |
|---|---|---|
| `pane_id` | string | tmux pane id (`%N`) — the jump key for `/api/focus` |
| `session` `window` `pane` `loc` | string | tmux location (`loc` = `session:window.pane`) |
| `agent` | string | display name (e.g. `Claude Code`, `Codex`) |
| `status` | string | `working` \| `waiting` \| `idle` \| `running` for agents; `""` for a watched plain pane (`watched:true`) |
| `task` | string | current task/title, status glyph stripped |
| `latest` | bool | the most-recently-finished pane |
| `activity` | bool | window activity flag |
| `source` | string | `tmux` or `native`; native agents are running outside tmux |
| `session_id` | string? | native agent's conversation id; this alone does not mean the conversation can be resumed |
| `adoptable` | bool? | true when the native conversation is idle, its agent supports resume, a message timestamp is readable from its log, and it is not Codex (exclusive frontend handoff is unavailable); omitted when false. The move command rechecks these conditions. |
| `terminal` | string? | native session's hosting terminal display name, sensed from the hook's environment/ancestry; absent when unrecognized. It does not make the row focusable. |
| `client` | string? | native Codex creation metadata (legacy compatibility): `chatgpt_desktop` for matching rollout metadata's exact `codex_work_desktop` or `Codex Desktop` originator, `terminal` for `codex-tui`; otherwise absent. `source` remains `native`. Creation metadata never proves current ownership. |
| `creation_client` | string? | Explicit creation source; same values as legacy `client`. Never current control. |
| `launch_host` | object? | Historical native hosting observation: `name` (display string, ≤80 Unicode characters), `kind` (`app` or `process`), `observed_at` (positive Unix seconds). Absent when unknown. No PID, process birth time, executable path or arguments. Display-only; does not establish current ownership, liveness, pane binding or action authority. |
| `current_client` | string? | Native Codex and DeepSeek Harness currently emit `unconfirmed`; the public protocol cannot establish a frontend owner. |
| `home_id` | string? | Opaque canonical conversation-home identity (agent-specific). Pair with server and `session_id`; never merge copies across homes. |
| `can_read_conversation` | bool? | Verified public history in this server's configured Codex or DSH home. Read-only; no input or consent grant. |
| `follow` | object? | Verified native conversation policy: `hq`, `notify`, `knowledge` (booleans), `revision` (integer), optional `follow_since`/`knowledge_since` (Unix seconds) and `knowledge_revision` (learning-interval identity). Missing settings default to all false; old cores omit this field. Status-only external conversation rows do not count toward managed attention. |
| `watched` | bool? | a user-promoted PLAIN pane (tiered-pane-control), not an agent; omitted for agents |
| `needs_review` | bool? | human-side review/unread marker (`session-review-flag`); omitted when false and always stripped for guests |
| `review_source` | string? | `"auto"` (unattended turn completion) or `"manual"` (user-pinned); stripped for guests |
| `review_at` | int? | Unix epoch seconds when the review flag was set; stripped for guests |
| `icon` | string? | identity-icon hint (`.app`/image path); omitted if none |
| `activity_at` `since` | int? | epoch seconds (last activity / current-state start) |
| `since_uncertain` | bool? | Explicitly unknown state duration. When true, omit elapsed text and do not borrow `activity_at`; absent/false retains legacy clock behavior. Also present on digest rows when applicable. |

For an idle Codex row, `since` reflects supported conversation activity or a verified
terminal turn boundary, not settings/usage telemetry, log mtime or a window repaint.
The core corrects an older cached idle time only against that same bound home/session/cwd,
without a newer message or active/wait marker. This correction is not a new completion
and does not change `latest`. If no supported activity or prior marker is available,
`since` is omitted/zero; consumers must not treat `activity_at` as a completion receipt.

For a tmux Codex row without a verified live frontend, an old named active marker
and a later finished cache can contradict one another. A ready composer with no
visible work, queue, approval or observed CPU work may then display idle. This
does not clear markers, create `completion_id`/`completed_at`, or set `latest`.
Fresh starts and verified frontends retain their existing lifecycle rules. If
current work is visible but its active timestamp predates a finished observation,
`since` uses a recognized current Working footer clock, or zero with
`since_uncertain:true`. This clock is display evidence, not a new turn-start event.

### `GET /api/session-follow` / `POST /api/session-follow` — external conversation follow (OWNER only)

Paired owners and the master token may read/change one verified Codex or DSH conversation;
guests receive 403 before any policy read or write. A GET takes `?session_id=<id>&home_id=<home_id>`. POST also accepts optional `home_id`.
A POST takes `{"session_id":"<id>","settings":{"hq":true,"notify":false,"knowledge":false,"revision":0}}`.
Both return the saved settings object described above. Successful POST increments the
revision; caller-supplied consent times are ignored. Defaults never imply consent.

Stopping HQ follow clears notification/knowledge permissions. Re-enabling starts a new
observation interval after the next Unix second; knowledge capture covers activity after consent (next Unix second),
not the previous conversation. Settings are per-home/thread and local to this Mac, excluded from
HQ backup/migration. No desktop input or adoption is granted. A success appends a
metadata-only audit receipt. Conflicting saves retain the existing policy.

Status: 400 malformed body/ID; 401 missing/invalid credential; 403 guest; 409 stale
revision; 422 unverified ID or unavailable/ambiguous home; 500 failed write; 503 unavailable callback.
Older servers return 404; clients must show an update instruction rather than pretend save.

### `POST /api/review-flag` — update host review / unread flags (OWNER only)

Full-scope callers (master token or paired devices) mutate per-pane human review flags
stored under `review-flags/<pane>`. Guest share tokens receive `403 Forbidden`.

Request JSON:
`{"pane":"%12","action":"mark"|"clear"|"auto_clear"|"clear_all"}`

- `mark`: sets `source: "manual"` on `pane` (persists across focus/open until explicitly cleared).
- `clear`: removes any review flag (`auto` or `manual`) on `pane`.
- `auto_clear`: removes only an `"auto"` flag on `pane` (never clears `"manual"`).
- `clear_all`: removes all review flags on the host (`pane` may be omitted).

Response: `200 {"ok":true}`. Mutations bump the SSE `agents` revision without emitting
alerts, push notifications, or HQ wake events. Older servers return `404`/`405`; clients
fall back cleanly without failing navigation.

### `GET /api/panes` — every tmux pane (tiered-pane-control)

For an owner (master/paired device), returns the **byte-identical**
`gtmux panes --json` array — every tmux pane, including plain shells and editors,
for the pane browser. Native agents outside tmux do not appear here. Empty array
when no tmux server is running. A guest is filtered to its view allowlist by the
same `pane_id` rule as `/api/agents`.

```
200 [ {pane}, … ]    // application/json
401 {"error":"unauthorized"}
500 {"error":"panes error"}         // producer returned an error
503 {"error":"panes unavailable"}   // producer not wired
```

`pane` object (see `internal/radar/panes.go` `PaneRow`):

> **Identity: `win_id` is the anchor, `win_name` is the gloss** (tmux-id-surface). The
> window INDEX cannot identify a window — measured on a real fleet, 8 of 12 active windows
> had index `0`, so grouping or labelling by index makes most of them indistinguishable.
> `@N` is unique per server. Note `win_id` is deliberately not named near `session_id`: on
> an agent row that field is the coding-agent ADOPT key, not tmux's `$N`.
>
> **Scope boundary:** tmux ids are stable only for the life of a tmux SERVER. A
> `kill-server` or reboot can renumber `%N`/`@N`, so these are right for "watch the fleet
> that is running" and MUST NOT be used as a cross-restart persistent key.

| field | type | meaning |
|---|---|---|
| `pane_id` `loc` | string | tmux pane id (`%N`) + `session:window.pane` |
| `session` `window` `pane` | string | tmux location parts (`window`/`pane` are INDEXES — mutable) |
| `win_id` | string? | the window's STABLE tmux id, `@N` (additive; absent on an older core) |
| `win_name` | string? | the window's name — a GLOSS: it drifts with `automatic-rename` and two windows may share one |
| `command` | string | `pane_current_command` |
| `cwd` `title` | string? | working directory and pane title; omitted when empty. A title equal to this Mac's full or short hostname is discarded. |
| `active` | bool | the window's active pane |
| `in_mode` | bool? | in copy-mode (input swallowed); omitted when false |
| `tier` | string | `agent` (a coding-agent pane) \| `plain` (shell/editor/other) |
| `agent` | string? | display name when `tier==agent` |
| `icon` | string? | identity-icon hint when `tier==agent` |
| `role` | string? | `supervisor` for the verified HQ agent, inherited from the radar. Absent for ordinary/plain panes. This endpoint does not independently reclassify names or cwd. |
| `viewed_at` | int? | unix seconds a terminal last showed this pane: the newest `client_activity` of the attached clients whose current pane it is. Omitted when no client shows it. The menu bar's screenshot target defaults to the newest (additive) |
| `project` `branch` | string? | git identity of `cwd`, on EVERY tier — repo-root basename and current branch (or short SHA when detached); both absent outside a repo. A client reads `branch` to know the pane HAS a repo: the phone offers its Diff control only then, since `GET /api/diff` returns `""` for a non-repo cwd |

### `GET /api/pane?id=%N` — read a pane's screen (read-only)

The shared capture helper selects a range in the tmux command queue. Normal
screens return `capture-pane -e -p -S -2000` (current screen plus up to 2000
real scrollback rows). Alternate screens return only `capture-pane -e -p`: their
frozen normal-screen history is not part of the current TUI and is never prepended.
The choice uses `if-shell -F`, not a separate mode-query/capture race. `-e` keeps
ANSI SGR so the mirror renders colors. Trailing blank rows are **preserved** (the capture is not right-trimmed)
so the cursor offset below anchors to the true bottom. `id` is URL-encoded
(`%` → `%25`, so pane `%12` is `?id=%2512`).

```
200 {"id":"%12","text":"…current screen…","cols":189,"cursor":{"x":4,"up":0,"visible":true}}
400 {"error":"missing id"}
404 {"error":"pane not found"}     // pane no longer exists
```

`cols` is the source tmux pane width in terminal cells. It is optional (omitted
when the server cannot read the width); an older server omits it as well. The
phone uses it for Original width layout and to recognise Codex's pinned prompt
row, which Codex cuts at the pane's right edge. Older servers without it preserve
captured width for layout and show the prompt row as captured.

`cursor` is **optional** (omitted when the server can't resolve a cursor for the
pane). It is **bottom-anchored** so a client can place a cursor block without
knowing the capture's top:

| field | type | meaning |
| --- | --- | --- |
| `x` | int | cursor column, 0-based from the left |
| `up` | int | rows **up from the last captured line** (`pane_height-1-cursor_y`); `0` = the bottom row |
| `visible` | bool | whether the pane's cursor is currently shown |

### `POST /api/sessions` — create a detached session (WRITE, OWNER)

Owner master or paired-device credentials only; guest links are refused even when they allow terminal input. Accepts a JSON body up to 4096 bytes: `{ "name": "work", "request_id": "creation-request-1234" }`. Unknown fields are refused. Name is optional/blank for tmux automatic naming, at most 256 UTF-8 bytes and contains no control characters. Trim surrounding whitespace and replace `.` / `:` with `-`, as local `gtmux new` does. The request ID is required: 16–80 ASCII letters, digits or hyphens.

The default shell starts detached in the Mac user's home. No command injection, directory override, agent launch or desktop terminal activation is accepted. Local CLI/menu-bar New still opens a local tab.

Success (200) identifies the real pane:

```json
{"session":"work","pane_id":"%18","window":"0","pane":"0","loc":"work:0.0"}
```

Repeated requests with the same ID and canonical name recover a live pane of the same tagged session, including after response loss or serve restart. Tags are created atomically with the session; the check/create operation is serialized within one serve process. The receipt lasts only while that tmux session exists, and concurrent independent serve processes are not coordinated. Changed names with an existing ID return 409 `request_changed`; existing names from another request return 409 `name_exists`.

Failures carry `{error, code}`: 400 `invalid_request` / `invalid_name`, 401 authentication refusal, 403 `owner_only`, 405 wrong method, 501 `unsupported`, 503 `create_failed`. A failed receipt lookup is an error, never permission to create another session. On an uncertain response, retain the ID/name and retry explicitly or inspect All panes. Logs record `act.new`, authenticated actor, request ID and the returned session/pane (or failure), without credentials.

### `POST /api/focus?id=%N` — select a pane locally

Selects that window+pane in tmux and brings its terminal tab forward on the Mac
(the same jump the watch TUI does on Enter). Injects no input. Body is ignored.

```
200 {"status":"ok"}
400 {"error":"missing id"}
404 {"error":"focus failed"}       // not a pane id, or pane is gone
405 {"error":"method not allowed"} // non-POST
501 {"error":"desktop focus is unavailable on this host"} // no tmux selection
502 {"error":"focus failed: the terminal could not be brought forward"}
                                   // the pane is there, but no terminal tab showed it, or
                                   // the terminal could not be driven or open one
```

### `POST /api/send` — type into a pane (WRITE)

Types into a pane via `tmux send-keys`. JSON body — supply **exactly one** of:

| field | type | meaning |
| --- | --- | --- |
| `id` | string | the target pane id (`%N`), required |
| `key` | string | a NAMED control key, allow-listed: `Enter`, `C-c`, `Escape`, `Tab`, `Up`, `Down`, `Left`, `Right`, `Space`, `BSpace`, `C-d`, `C-z`, `C-l` |
| `text` | string | literal text typed with `send-keys -l` (never interpreted as keys) |
| `enter` | bool | with `text`: also press Enter afterward |
| `send_id` | string | OPTIONAL client idempotency token (reused across a retry) |
| `prompt_id` | string | OPTIONAL waiting-prompt digest from a push notification quick-reply; when set, the server refuses with `409 Conflict` (`{"error":"prompt changed","code":"prompt-changed","submission":"not-submitted"}`) if the pane is no longer waiting on that exact prompt |

A `text`+`enter` send into an AGENT pane goes through the paste→confirm→submit core
(`dispatch.PasteAndSubmitResult`). An unreadable known composer or an existing
draft prevents appending. The terminal sender checks the complete paste in two
frames before Enter. The response returns without waiting for landing verification.
A submitted or queued response alone leaves an undelivered task unconfirmed. A **plain terminal pane** (no
coding agent in the pane's process subtree, a bare shell in the foreground) has no input
box to confirm, so it is typed into DIRECTLY — text (keystrokes when single-line, the
bracketed paste buffer when multi-line) then Enter, no box-confirm. Running the box-confirm
against a shell false-failed whenever stale box-drawing sat in the pane's scrollback (a
pane that used to run an agent): "not confirmed" for a send that would have worked.
`send_id` makes a retry idempotent: a token that already LANDED returns `200` WITHOUT
re-injecting, so an ambiguous network timeout (the send may have landed on the Mac while the
response was lost) can be retried without double-sending. An unknown submission has no successful receipt. Keep its original `send_id`
and inspect the conversation before deciding whether to retry. An old client that omits `send_id` falls back to the payload-hash re-send
interlock.

```
200 {"status":"ok","text":"…post-send screen…","cols":189,"cursor":{"x":4,"up":0,"visible":true}}
400 {"error":"missing id" | "nothing to send" | "send failed: …"}  // gone pane / key not allowed / not confirmed
405 {"error":"method not allowed"}                                 // non-POST
503 {"error":"input not available"}                                // Send not wired
```

A send callback refusal may add an optional `code` beside the existing `error` string;
HTTP status and legacy error wrapping are unchanged. Known values are
`input-awaiting-confirmation`, `input-state-unavailable`, `draft-present`,
`conversation-unavailable`, `target-changed`, `session-not-loaded`,
`input-spool-full`, `outcome-unconfirmed` and `input-unconfirmed`. A full input spool refuses a new request before native submission. Unknown codes are omitted by the
server and ignored by clients. Only explicit native `input-awaiting-confirmation`
evidence identifies a question; a generic waiting/unavailable verdict does not.
These codes describe the failed attempt, not current agent state or permission to
replay it. Authorization remains authoritative: 401/403 are never overridden by
a body code. A typed text-send failure can also return `submission: "not-submitted"` when zero
submission is established, or `submission: "unknown"` when acceptance is unresolved.
It echoes the original `send_id` if supplied and omits a success receipt.
A draft may remain on screen after a hold before Enter. A current refusal leaves
a same-ID outcome unknown if earlier submission cannot be ruled out. Success
reuses the original acknowledgement grade (`submitted`, `queued` or `accepted`).

The successful response includes the post-send pane snapshot when it can be read.
`cols` and `cursor` are optional, with the same meanings as `GET /api/pane`.

Successful text input may add `delivery:{"state":"queued|accepted|submitted","send_id":"<request send_id>"}`
to the existing `status:"ok"` pane snapshot. `queued` is accepted into a pending queue;
`accepted` is a native ingress receipt; `submitted` records the ordinary terminal
submission. None proves model execution or completion. Clients predating this
field may ignore it; clients talking to an older server retain their legacy status.
The mobile client bounds the whole send response, including JSON parsing, at 20s,
keeps the original send ID for explicit retry and never automatically replays a write.

### `GET /api/send/status?id=%N&send_id=<id>` — inspect an ambiguous send's delivery state (read-only)

Checks whether a prior `POST /api/send` carrying `send_id` has been confirmed, is still
in flight, or is unknown to this server process. Authenticated and subject to the same
input permission check (`mayInputPane`) as `POST /api/send` — a guest without input
permission for `id` receives `403`. Both `id` (URL-encoded pane ID, e.g. `%2512`) and
`send_id` query parameters are required. The response must echo the requested `send_id`. If present, `delivery.send_id` must match it too. Clients treat a missing top-level ID or a mismatch as unknown.

```
200 {"status":"confirmed","send_id":"<id>","delivery":{"state":"submitted","send_id":"<id>"}}
200 {"status":"in_flight","send_id":"<id>"}
200 {"status":"unknown","send_id":"<id>"}
400 {"error":"missing id or send_id"}
401 {"error":"unauthorized"}
403 {"error":"input not shared for this pane"}
405 {"error":"method not allowed"}
503 {"error":"send status not available"}    // SendStatus dep not wired
```

`status` is `confirmed`, `in_flight`, or `unknown` (any unrecognized internal state
normalizes to `unknown`). `delivery` (`{state, send_id?, command?, output?}`) is present
only when `status` is `confirmed` and the recorded receipt carries a non-empty `state`.

### `GET /api/input-capabilities?id=%N` — terminal key catalog

Authenticated and subject to the caller's view grant. Only a live tmux pane route is
eligible; a native/external conversation does not gain an input target. Returns
`version:1`, `can_input`, `keys`, `legacy_events`, `actions`, `retry_seconds:120` and
`context:{boot,pane_binding,expires_at,proof}`. Context is opaque and caller/pane-bound;
`proof` is signed with a private server secret, separate from the public boot ID.
Responses use `Cache-Control: no-store`. `catalog_version=1&catalog_boot=<context.boot>` omits the catalog only for that
server boot. A new server boot always returns the complete catalog, so new keys within
the existing schema do not require a client encoding update. It does not omit current context, grants or contextual actions.

Keys contain `{key,label,label_zh,group,modifier_sets}`. Modifiers are `control`, `alt`
and `shift`; only advertised sets are supported. The core owns the catalog and encoder
(`internal/terminalkeys`). Initial families: navigation/editing, F1–F12 and printable
ASCII shortcuts. Character shortcuts use classic terminal bytes; named keys follow
current tmux application modes. Shift+letters become uppercase characters. Ambiguous
Ctrl+Shift letters, Ctrl+digits and modified Enter/Tab combinations are withheld.
Ctrl+I is Tab, Ctrl+M is Return, and Ctrl+[ is Escape. No macros, repeat, raw escape
sequence API or promise of distinct extended character codes.

`404` means no route; `403` means no view grant; `503` means the feature is unavailable.
New clients keep legacy shortcuts on old servers and never convert unsupported keys
to text. Read permission does not imply input permission.

### Typed key/action forms of `POST /api/send`

In addition to the legacy fields above, an authorized client may send exactly one of:

```json
{"id":"%1","key_event":{"key":"F2","modifiers":["shift"]},"send_id":"key-unique-id","input_context":{"boot":"…","pane_binding":"…","expires_at":1792400000,"proof":"…"}}
```

Or `action:{id,revision}` in place of `key_event`, using a currently advertised action.
The server resolves the action to a key. New forms require a 1–160 byte `send_id` and
the original context; reject unknown fields, mixed `key`/`text`/`enter` forms (including
empty fields), duplicate/unknown modifiers and stale action revisions before terminal
side effects. No appended Enter. Explicit Return/Ctrl+M still sends a Return.

The existing owner/guest consent and per-link input grants are checked again after
waiting for the injection lock. Boot, signed context and live pane binding are checked
before injection and duplicate acknowledgment. Same-caller concurrent retries with the
same payload/context inject at most once during context validity. Changed payloads
with the same ID get `409`. Context expires after 120 seconds; receipts are retained
for at least that validity, with a 512-entry bound and refusal rather than eviction of
active receipts. A failed injection is retained as unconfirmed because tmux may already
have accepted bytes. Cached acknowledgments are not logged as new injections.

`400`: malformed key/form; `403`: input grant refused; `409`: stale/collision/unconfirmed;
`422`: unsupported combination; `503`: unavailable/full receipt cache. Success has the
same optional pane snapshot as legacy send and means delivery to the terminal only.
Clients serialize sends, stop subsequent sends on uncertainty and offer an explicit
same-event retry only with unchanged, unexpired boot/binding context. No automatic
replay after reconnect or restart; no exactly-once guarantee across process crashes.
Pane/process inspection and tmux injection are separate observations, not an atomic
lock on the agent's UI; users should inspect the terminal before resuming after errors.

The initial Codex `codex.view-question` action recognizes only a fresh collapsed footer
with count, a known displayed binding and a following composer, plus a live Codex route.
It supports the observed Shift+Left and Alt+Up hints, not arbitrary custom bindings.
It does not answer a question or change agent status. The pinned Codex hook registry
has no asynchronous-question lifecycle hook; see the source/acceptance boundaries in
[terminal-key research](../docs/design/terminal-keyboard-research.md).

### `GET /api/tasks` — what was dispatched, and whether it is still running (OWNER)

The dispatch ledger joined with each task's live pane status. gtmux has had both halves
for a long time and never put them together: the ledger says what was sent, to whom and
when; the radar says whether that pane is waiting, working or idle right now.

```
200 {"tasks":[{"id":"t1","goal":"add --check to restore","agent":"claude","pane":"%21","status":"waiting","since":1790000000}]}
403 {"error":"not allowed for a guest connection"}
502 {"error":"could not read the dispatch ledger"}
503 {"error":"tasks not available"}
```

`status` is `waiting` | `working` | `idle`, or `gone` when the pane no longer exists. A
gone task is still reported: it happened, and a list that silently drops it reads as
though it never did.

Owner only. A share link invites someone to watch a pane; the ledger says everything this
machine was told to do, which is a different thing to hand out.

### `GET / POST / PATCH / DELETE /api/remotes` & `/api/remote/<id>/api/*` — paired remote servers & proxy (OWNER)

Manages owner-paired remote servers persisted in `~/.config/gtmux/remotes.json` (`0600`) and transparently proxies `/api/*` requests (including SSE `/api/events`) to a saved remote identified strictly by `<id>`. Share guests always receive `403 Forbidden`; bearer tokens are never returned in any response.

- `GET /api/remotes[?probe=1]` → `200 {"local":{"name":"MyMac","host":"MyMac"},"remotes":[{"id":"bwh","name":"bwh","url":"https://…","probed":true,"online":true,"waiting":1,"working":0,"idle":1,"total":2}]}`
- `POST /api/remotes` `{target, code?, token?, name?}` → redeems a pair link/code, verifies owner scope (`all:true`), saves to `remotes.json`, and returns `200 {"remote":{id,name,url,alts}}`
- `PATCH /api/remotes` `{id, name}` → renames a saved remote
- `DELETE /api/remotes?id=<id>` → removes a saved remote
- `/api/remote/<id>/api/*` → strips `/api/remote/<id>`, injects `Authorization: Bearer <remote.Token>`, blocks unknown `<id>` (`404`), non-API paths (`404`), and recursive `/api/remote/` or `/api/remotes` paths (`400`).

### `POST /api/upload` — attach a file (WRITE)

`multipart/form-data` with a `file` part (≤ 30 MB). Saves it on the Mac under
`~/.local/share/gtmux/uploads/<rand>-<name>` and returns its path, so the phone
can hand a photo/file to an agent by path (e.g. send `look at <path>`).

Guest requests MUST supply the target pane as `?id=<pane_id>` (URL-encoded),
with the same host consent, non-stale grants and **that link's** input allowlist
used by `/api/send`. Missing or disallowed pane IDs receive `403` before the
multipart body is parsed or any upload is saved. A multipart `id` field does not
override the query. Owner/master and paired-device uploads remain compatible
without `id`. Web and phone/iPad clients include their composer's target pane.

```
200 {"path":"/Users/…/.local/share/gtmux/uploads/ab12cd34-photo.jpg"}
400 {"error":"missing file" | "bad upload (too large?)"}
403 {"error":"input not shared for this pane"}
405 {"error":"method not allowed"}
503 {"error":"upload not available"}
```

**Whatever proxies for serve has to allow the same 30 MB.** A `413` on this route comes
from the front end, not from serve: nginx caps a body at 1 MB unless told otherwise, so a
Direct tunnel whose front end is nginx refused every attachment over a megabyte, and a big
one had its connection dropped mid-body. The shipped site config sets
`client_max_body_size 32m` (`deploy/self-tunnel/nginx-site.conf`); Caddy has no default
cap. A client must treat a `413` as final rather than as something a retry fixes.

### `GET /api/icon?agent=<name>` — agent identity icon (PNG)

Returns the named agent's identity icon. A committed, embedded PNG is preferred
(looked up by registry key or display name); otherwise the core uses the configured
image path or extracts an icon from an installed app, cached by the app's mtime.
The mobile app uses this endpoint for agent avatars.

```
200 image/png   (Cache-Control: public, max-age=86400)
404 {"error":"no icon"}            // unknown agent / no resolvable icon
503 {"error":"icons not available"}  // Icon dep not wired
```

### `GET /api/diff?id=<pane>` — what the agent changed (read-only)

Returns a unified `git diff` (working tree vs `HEAD`, plus a list of untracked
files) of the worktree containing the pane's current directory — for reviewing an agent's edits
from the phone or browser. `diff` is `""` when the cwd isn't a git repo. Capped at ~400 KB within the existing 8-second capture budget.

```
200 {"id":"%12","diff":"# branch main\ndiff --git a/… …"}
400 {"error":"missing id"}
404 {"error":"diff failed: pane not found"}
503 {"error":"diff not available"}   // Diff dep not wired
```

Owner and paired-device responses may begin with `# worktree <JSON string>` followed by `# branch <name>`. The root is obtained from that Git worktree, including when the pane is in a subdirectory; clients must not infer it from the session title. Guest responses omit the new absolute-root preamble, retain branch and patch text, and remain subject to the existing pane allowlist before capture. `# untracked:` contains file names only, not new-file contents. A trailing truncation marker means counts describe only the loaded prefix. The JSON envelope remains unchanged for older clients.

### `GET /api/session/transcript?session_id=<id>` — verified external history

Owner/master and paired-device tokens only; guest tokens receive 403 before any
transcript read. Requires an exact conversation identity with verified persisted metadata in a
configured Codex or DSH home. This manual read never enables HQ follow, notifications or
knowledge collection. No pane ID or caller-provided file path is accepted. Optional `home_id` binds the request to the selected home; foreign scopes fail before content reads. Old ID-only requests fail on ambiguous recorded scopes or identities shared by multiple providers.

200 returns the same public turn array and ETag/`X-Gtmux-Turns-Dropped` headers as
`/api/transcript`, bounded to 300 turns and 512 KiB. The Codex parser combines verified
resumed rollout files. Both providers include public commentary/tools before the final answer,
and excludes private analysis and injected instructions. `If-None-Match` can return
304; retain the previous turns and dropped count. `Cache-Control: no-store` applies.

DSH reads the highest canonical v4 JSONL / concatenated checksummed Zstandard
artifact without modifying it. Unknown generations, ambiguous copies/encodings and
corrupt complete records are unavailable; incomplete tails wait. Public append
history is retained through model compaction; injected checkpoints, reasoning,
replay state and raw tool results are excluded. Saved metadata does not prove a
live Web client. DSH turns retain the same optional `from` sender as pane histories
when the journal links the exact home/session/native message sequence to a successful
delivery. A missing live pane does not erase this historical attribution or grant
input. Ambiguous/reused sequences and unmatched text/time remain unmarked. The ETag
includes sender evidence, so a late delivery record can update an unchanged history.
The internal native sequence is not serialized. See [DSH support and limits](../docs/guides/deepseek-harness.md).

Errors: 400 invalid ID, 405 non-GET (Allow: GET), 422 unknown identity or unavailable/ambiguous home,
503 missing core capability, 500 failed read. Error bodies do not disclose file paths.
Clients preserve loaded history on transient failure and stop/ignore requests after
closing or changing the selected Mac/conversation. Desktop follow settings remain
independent. This batch wires Mac CLI and mobile readers; Web stays diagnostic.

### `GET /api/participant-profile` — observed participant facts

Owner/paired-device GET only (`403` for guests; `405` for other methods). Successful
responses use `Cache-Control: no-store`. Supply `id=%N` for a verified live pane,
or `session_id` plus optional opaque `home_id` for a verified external conversation.
For a historical avatar, send the turn's `session_id` and exact RFC3339 `at`; it
must identify one loaded turn. HQ predecessor sessions must belong to the verified
HQ chain. An invalid query returns `400`, unavailable reader `503`, and unverified
or ambiguous identity `422` with no private filesystem details.

```json
{"agent":"codex","name":"Codex","session_id":"thread-id","historical":true,
 "facts":[{"key":"model","value":"recorded-model","source":"session_log","observed_at":1792454400000}]}
```

Facts are agent-specific, optional observations. `subscription` from
`session_rate_limits` means that session's recorded tier, not a live account check.
`partial` marks limited/unsupported coverage; `unavailable` marks a source I/O
failure. Current-only `execution_chain` contains up to eight `{name,path?,arguments?}`
observations and `chain_observed_at`. Times here are Unix **milliseconds**. No raw
argv, prompts, credentials or arbitrary configuration are returned. Copyable chain
text is sanitized observation, not an executable recipe. Historical responses never
borrow the current runtime chain or current hook snapshot. Reads do not enroll a
session, grant input, install hooks, or execute version probes/model turns.

The mobile dialog may separately request the current profile without `at` when a
message and its current agent share the same verified source session. It displays
only the returned chain/time under an explicitly current-observation section;
those fields are not merged into historical facts. Older stitched sessions and
other senders cannot use another session's runtime as a fallback. This reuses the
existing query and response contract; it adds no authority or background polling.

Transcript turns additionally carry optional `session_id` identifying their source
session, including stitched HQ predecessors. Older clients may ignore it; avatars
without source/time evidence show identity without guessing historical facts.

### `GET /api/transcript?id=%N` — the pane's parsed chat history (read-only)

Parses the agent's on-disk session log for the pane's cwd/session into an ordered
list of turns (one user prompt → the agent's reply, with its tool calls folded
into collapsible steps). Drives the phone's and browser's "对话/chat" view. A verified association with no recorded messages returns `[]`. For an existing pane, missing, malformed or stale association proof returns 409 with `code: "conversation-unassociated"`; source read failures return 503 with `code: "conversation-unavailable"`. Error bodies do not expose stored records or paths. See the `chat-transcript`
capability for the parsing rules (multi-segment replies, reject-feedback, harness
stripping, incremental cache).

**Independent recovery.** When the primary index is missing or malformed, a bounded
scan of at most 128 independent frontend receipts may recover a read-only history
identity. It requires one fresh, exact-home/location attachment and strict client,
root, backend birth and TTY checks; ambiguity, newer conflicting receipts, invalid
receipts or an oversized store fail closed. Successful fallback adds
`X-Gtmux-Conversation-State: recovered` (also on 304). Reads do not rewrite the
index or grant input/restore authority. Only the authenticated current bridge's
heartbeat, under the existing binding lease and epoch guard, can republish its own
primary record from its exact still-fresh saved receipt. Valid replacement records
are never reclaimed. Missing independent proof requires a new verified binding;
old JSON prefixes, launch arguments, titles and directory similarity are not proof.
Native send refusal evidence `codex-frontend-unavailable` identifies unavailable
conversation association, not a human permission/question prompt. The existing
structured delivery state is preserved; this refusal occurs before preparing or
claiming input and does not authorize retry through another transport.

Browser and App preserve already displayed messages, show association-specific
guidance and offer Retry instead of claiming the conversation is empty.

**A turn says who delivered its prompt, when it was not you** (`who-sent-this-turn`). A
turn carries an additive `from` whenever gtmux itself put that prompt in the pane on
someone else's behalf:

```json
{"prompt": "先停一下…", "from": {"kind": "hq", "label": "HQ"}}
{"prompt": "把这个做完", "from": {"kind": "agent", "label": "MP analysis", "agent": "Codex", "pane": "%11"}}
```

`kind` is `hq` or `agent`; `label` is what to print when there is no icon to draw; `agent`
and `pane` are what to draw one from. The field is ABSENT on every turn you produced
yourself — typed in the pane, sent from the phone, sent from the browser — which is nearly
all of them, so a client that knows nothing about it renders the conversation as before.

Attribution comes from gtmux's own record of the deliveries it performed, never from the
text: `gtmux:audit:send` carries the target pane, a bounded head of the payload and the
sender, and a turn is matched by pane and by a folded head. A turn older than the journal,
or one nothing matches, carries no `from` rather than a guess.

**Bounded by SIZE, newest-first** (`transcript-render-bounds`). The server keeps the most
recent turns that fit a byte budget (512 KiB) and drops older ones, and reports how many
in the `X-Gtmux-Turns-Dropped` response header (absent when nothing was dropped). At
least the newest turn is always served, even if it alone exceeds the budget.

A turn COUNT is not the bound: turns vary in size by orders of magnitude, and a real
147-turn session — half the parser's 300-turn cap — marshaled to **1.76 MB** carrying
1,885 reply bubbles and 2,974 tool steps, enough to get a phone app killed for memory.

The signal is a header, not an envelope: the body stays the plain turn array, so a client
predating this ignores the header instead of failing to decode.

**Opt-in recent window.** `GET /api/transcript?id=%N&recent=1` asks for at most the
newest 20 turns before the same byte budget. The default request remains unchanged.
Validators distinguish recent/full bodies. The oldest returned turn retains its original
`turn_ordinal` and `history_before`, so Chat can load earlier source pages using `before`.
History resolves the authorized pane/session first without parsing a redundant recent
window. Guest context stripping and cursor ownership checks remain the same. A parser
cache may retain a bounded whole-turn tail; requests beyond its coverage still read the
full requested source range, and a single oversized turn remains complete.

**A session that was STARTED OVER is announced too.** By default this endpoint reads
the pane's current resume record. A `/clear`, a `/new`, or the `gtmux hq --rotate` HQ
performs on itself starts a new conversation; an HQ caller can request its predecessors
with `earlier=N` (below). A reset does not itself count as dropped turns. The size budget
still applies, so reset and truncation headers can appear together. `X-Gtmux-Session-Reset`
carries the kind (`clear`/`new`) and `X-Gtmux-Session-Reset-At` the unix second it
happened (omitted when the log carried no usable clock; the kind is still sent). When the reset source is known,
`X-Gtmux-Session-Reset-ID` identifies it across polls, including before its first turn.
Readers can distinguish successive resets even when both lack timestamps. All three
headers are absent for an ordinary session. Claude Code only — its log is the one that records the
invocation; for other agents no claim is made rather than a wrong one.

```
200 [ {turn}, … ]    // application/json
    X-Gtmux-Turns-Dropped: 102     // 102 older turns not included (omitted when 0)
    X-Gtmux-Session-Reset: clear   // this session began by clearing the one before it
    X-Gtmux-Session-Reset-At: 1786253049
400 {"error":"missing id"}
404 {"error":"transcript failed: <reason>"}
503 {"error":"transcript not available"}   // Transcript dep not wired
```

`turn` object:

| field | type | meaning |
| --- | --- | --- |
| `prompt` | string | the user's instruction that opened the turn |
| `response` | string | the full reply — all segment texts joined by a blank line (back-compat / simple consumers) |
| `segments` | array? | the reply in chronological order; each item is one assistant text bubble plus the tool steps that ran AFTER it (text → tools → text → …) |
| `time` | string? | the prompt's wall-clock timestamp (RFC3339, as logged by the agent); omitted when the log carried none |
| `agent` | string? | canonical agent key of this turn's session; older HQ sessions retain their own identity, with ambiguous legacy identity left unset |
| `from` | object? | delivery sender (`hq` or `agent`), when matched to the audit journal as described above |
| `session_break` | object? | `{kind, at?}` on the first turn of a later session in a stitched HQ history |

`segment` = `{"text":string?, "steps":[{step}]?, "context":{context}?}`; `step` =
`{"kind":"tool", "title":"Edit|Bash|exec|…", "detail":"<short arg summary>"?, "operation":"read|list|search|command|edit|web|code|wait|agent|tool"?, "input":"<selected original input>"?, "input_kind":"command|arguments|parameters|code|path|query|url|description|prompt|changes"?, "workdir":"<recorded directory>"?, "details_truncated":true?, "input_ref":"<opaque original-call reader>"?}`.

`detail` remains a plain-text summary. For Codex, string `title` then `description`
takes precedence over command/path fallbacks, with collapsed whitespace and at most
80 Unicode code points plus an ellipsis. Optional richer fields are supplied by the
Claude, Codex, Kimi, DSH and Antigravity parsers only when recorded. `operation` describes the
exact known tool name or Codex recorded command classification, with unknown or mixed
commands retaining their generic category. Known typed Codex `item_completed` actions
add file reads, directory listings/searches, file changes and MCP calls alongside the
original code-mode envelope. Exact call ID plus normalized tool name deduplicates
response/native mirrors; similar command text does not. Native file changes use
`input_kind: changes` with selected recorded changes and status JSON, preserving
add/update/delete content, diff and move paths. These are recorded changes, not a
reconstruction of an original patch invocation or a success claim. Tool result bodies, stdout/stderr, reasoning and unrelated MCP configuration remain excluded from transcript polls. Recorded Codex native MCP/command completions additionally carry optional `call` metadata; their argument/result bodies are read only on demand.

`input` selects one known command/code/path/query/URL/description/prompt field;
its whitespace and line breaks are preserved. It is not a dump of arbitrary arguments.
Command arrays use JSON (`input_kind: arguments`) to preserve argument boundaries;
they must not be presented as an equivalent executable shell command. Input is capped
at 8 KiB and `workdir` at 4 KiB, with UTF-8-safe prefixes. Together these fields have
an additional 128 KiB budget per turn, included in cache retention accounting and the
existing transcript HTTP byte budget. `details_truncated` reports any exceeded limit,
including when a later call has no remaining detail budget. Clients must label partial
details and older summary-only data accurately. Older clients may ignore these fields.

`GET /api/tool-input?session_id=…&home_id=…&ref=…` returns one complete selected
original input as a `step`, bypassing preview budgets without expanding transcript polls.
`input_ref` identifies the resolved source record and call ordinal, with a content hash;
rewritten, incomplete or missing records return 404, never a summary labelled complete.
It is an authenticated, no-store owner/full-paired read, denied to guests. Session/home
identity is independently verified; references cannot choose file paths, context or another session. Readers parse at most one 32 MiB source record (DSH retains its source limits),
rejecting oversized records explicitly. Older servers may omit `input_ref` or return 503;
clients retain an honest preview and retry affordance. Formatting is read-only presentation;
Original command/code section Copy preserves its selected source. For recorded native calls, Raw content is a normalized, credential-filtered JSON envelope of the recorded arguments and result; it is not a byte-for-byte source-log dump. Formatting parser work is
bounded independently; unusually large input falls back verbatim without cutting content.

Optional `step.call` is `{provider?,name?,status?,duration_ms?,has_arguments?,has_result?,ref?}` in transcript polls. This bounded metadata does not retain any result body. `call.ref` addresses the native completion; it can differ from `input_ref` when a legacy/native mirror enriches an earlier call. The earlier selected input/ref and chronological identity remain unchanged. Cache accounting includes call metadata.

The same owner/full-paired `/api/tool-input` reader accepts `call.ref`. Its response adds `call.loaded:true` and recorded `arguments` / `result` JSON strings when present, plus `redacted` when recognized structured credential fields or binary MCP data were hidden. It does not claim arbitrary free text is secret-free. Missing result, recorded null/empty result, tool error, loading and transport failure remain distinct. Results are never inferred from names or command contents. The existing exact-source fingerprint, 32 MiB record bound, home/session validation, guest denial and no-store policy apply. Older records retain selected-input/summary behavior.

App and Web use one shared presentation model: commands/code retain the existing code reader, file changes retain recorded change JSON/diffs, parameter calls show named fields and structured/text results, and unknown tools use a factual fallback. Large detail sections page the visible text without cutting the complete Copy source.

`context` is an optional explicitly recorded harness input:
`{"title":string,"text":string,"source":string,"time":string?,"truncated":true?,"before_prompt":true?}`.
Compatible readers opt in with `context=1` on either transcript route. Older servers
ignore the query; older clients keep their original segment shape. Context is returned
only to opted-in owners and full-scope paired devices; guest responses strip
this field and resulting empty context-only segments. Audience-specific opaque ETags
prevent a privileged 304 from reusing an owner representation for a guest. Prefix
context attaches to the next real turn with `before_prompt:true`; other records retain
segment order. It never becomes `prompt` or `response`. Text is UTF-8 bounded to 8 KiB
per record and 64 KiB / 32 records per turn; retained partial text is marked. The
existing transcript/cache budgets remain effective. Older clients can ignore the field;
Chat should skip context-only segments. Provider coverage and provenance limits are
specified in [Trace](../docs/design/transcript-trace.md).

A recorded call alone says nothing about success, completion, exit code or duration.
No tool output, stdout/stderr or reasoning is ingested. Clients must render names,
summaries and input as literal text, never HTML or executable markup. Codex Desktop's
observed `external_codex_apps_open_page` navigation envelope with a single valid
string/null `page_id` is excluded from user prompts; following real text is retained.
Malformed envelopes and literal mentions within user prose remain visible.

**Earlier sessions (hq-console-history).** For the HQ pane, `?earlier=N` stitches the N
sessions before the current one in front of it, oldest first, following the `hq-session`
audit chain (`gtmux:audit:hq-session` records say which session id replaced which; only
HQ's sessions are chained, any other pane has nothing before its current log). The first
turn of each later session carries `session_break: {kind, at}` so a client draws the
seam. `X-Gtmux-Earlier-Available: 1` says one more session exists before the oldest one
served (absent at the end of the chain); the byte budget grows with N (capped at 4×) so
the stitched history reaches the client. The ETag includes the current session ID, its
log revision and the oldest session ID reached; it does not hash earlier sessions' contents.

### `GET /api/options?id=%N` — a waiting pane's interactive choices (read-only)

Parses a pane that is `waiting` on a numbered prompt (the SAME parser the
menu-bar/CLI use) into its `1/2/3` options, for the approval card.

**Two independent gates, and both must hold** — a card offering choices nobody offered
invites one keypress to "answer" with, so this endpoint is deliberately hard to open:

1. **The agent must have ASKED.** The gate is the waiting marker's KIND
   (`permission` / `plan` / `question` — written only by the hook, from an event the agent
   fired), **not** the marker's existence. gtmux's own slow tick writes that same marker
   for a dispatch it infers from the screen is stuck (`startup` / `draft`); those never
   open this endpoint. An unrecognized or empty kind reads as no ask.
2. **The screen must show a live MENU, not a numbered list.** The selector cursor must
   LEAD its row (`❯ 1. Yes`), where a TUI actually draws it — a selector glyph merely
   appearing somewhere on a numbered line does not qualify. `→` and `>` are in the glyph
   set and are ordinary prose characters.

A hook-less (Tier 0) agent writes no waiting marker at all, so it serves no card and the
user can inspect the current screen and use explicit keys in Chat or Terminal.

`options` is `[]` when nothing parses — AND when the prompt is a rich picker rather than a
clean tap-to-reply menu: Claude Code's `AskUserQuestion` renders each option beside a preview
panel on the same line, so the parsed labels are contaminated (an interior box rule) and
a bare number-send can't drive that UI. Serving `[]` there means the phone shows no
broken card; the user sees the live prompt through `/api/interaction` and uses explicit keys or text in Chat or Terminal instead.

```
200 {"options":[{"n":1,"label":"Yes"},{"n":2,"label":"Yes, and don't ask again"},{"n":3,"label":"No"}]}
400 {"error":"missing id"}
404 {"error":"pane not found"}
```

### `GET /api/interaction?id=%N` — current terminal input context

Authenticated, read-only and restricted by the same pane view scope as `/api/pane`.
It returns only the current visible screen, never scrollback; control sequences are
removed. Text is bounded to its final 80 lines / 16,000 Unicode characters, with
`truncated:true` when either bound applies. `awaiting_reply` is the existing
agent-declared ask predicate, not inferred from this text. Safe digit choices require
that predicate and the canonical live-menu parser; unknown/rich/multi-select menus
and truncated observations return `options:[]` and remain operable with explicit keys.

```
200 {"text":"Choose projects…","options":[],"awaiting_reply":true,"truncated":false}
400 {"error":"missing id"}
403 {"error":"forbidden: pane not shared"}
404 {"error":"pane not found"}
405 {"error":"method not allowed"}
501 {"error":"current screen unavailable"}
```

Manual reads need no waiting marker and do not change status or input permission.
Clients discard choices on failed reads and late results for another pane/server.
This is a polling snapshot, not an atomic approval token. Input still uses `/api/send`
and its existing consent, binding and result/retry contract. See
[conversation interaction](../docs/design/session-interaction.md).

### `GET /api/theme` — the host terminal's resolved appearance (read-only)

Returns the Mac terminal's resolved colors + font so the mirror can match the
user's real terminal (see the `terminal-theme` capability). `source` is
`ghostty | cmux | iterm2 | default`. cmux uses the Ghostty appearance reader.

```
200 {"source":"ghostty","background":"#17171a","foreground":"#d4d2cc","cursor":"#d4d2cc","palette":["#…", … 16],"fontFamily":"Hack","fontSize":13}
503 {"error":"theme not available"}   // Theme dep not wired
```

### `GET /api/host` — what this machine is (read-only, OWNER only)

The machine serve runs on, for the phone's server list and server details: its names,
operating system, hardware, uptime, and the gtmux and tmux it runs. A guest (share
link) gets 403: the link does not cover the machine. A snapshot taken on first use and
cached for the life of the serve process (a renamed host or an OS update shows after serve
restarts). On macOS each value comes from a short command (`scutil`, `sw_vers`, `sysctl`,
`tmux -V`) limited to 2s, so the first request after serve starts may wait for them; Linux
reads `/etc/os-release` (else `/usr/lib/os-release`, parsed as data, never sourced) and
`/proc`. `arch` is the architecture gtmux runs as and `cores` the logical CPUs its process may
use (Go's `GOARCH` and `NumCPU`, not a separate hardware probe). These two, `os`,
`gtmux_version` and `serve_started` are always set; any other
field may be empty or absent where the platform, or a probe that failed, does not offer it
(Linux reports `os_version` as its `PRETTY_NAME`).

```
200 {"hostname":"studio.local","computer_name":"Studio","os":"macOS","os_version":"26.1","os_build":"25B78",
     "arch":"arm64","cpu":"Apple M4 Max","cores":16,"memory_bytes":68719476736,"boot_time":1759450000,
     "tmux":"tmux 3.5a","gtmux_version":"1.0.95","serve_started":1759700000}
403 {"error":"forbidden: not shared"}   // a guest's share link
503 {"error":"host details not available"}   // Host dep not wired
```

The additive `capabilities` object declares `desktop_focus`, `desktop_notifications`, `menu_bar` and `lid_control` as booleans. macOS currently reports these true; Linux reports false. These describe platform support, not installed apps or authorization. New clients omit desktop-only actions on an explicit false; older servers omit the field and retain their existing presentation. This does not change guest/owner grants. `POST /api/focus` on a headless host returns 501 without selecting a window or pane.

An older gtmux has no such route (404); the phone says that gtmux is too old to report
its details.

### `GET /api/awake` — is this Mac being kept awake? (read-only, OWNER only)

Returns the same document as `gtmux awake --json`: `state`
(`on|off|lapsed|unknown`; `unknown` = the kernel's power node could not be read, which is not a lapse), `tier`, `since`, `power`, `battery_pct?`, `guard{installed,healthy}`,
`system_disablesleep` (the LIVE kernel reading; a placeholder `false` when `state` is `unknown`, never "sleep is back"), `persisted_disablesleep` (survives a
reboot), `owned_by_gtmux`, `last_exit?{at,reason}`, `platform{ok,verified,reason?,os_version?}`.
Guests get `403` — this is a machine-level control, not a per-pane one.
`guard.installed` means at least one of the guard script/plist exists, and
`guard.healthy` means both exist; neither verifies launchd execution. After the runtime
preflight succeeds, `platform.verified` is true for the macOS 26.x baseline and the
user-confirmed macOS 27.2.x baseline, not a record of independently testing every
hardware or patch configuration. Unknown versions retain the unverified indication.

### `POST /api/awake` — turn it OFF (WRITE, OWNER only, one direction)

| field | type | meaning |
| --- | --- | --- |
| `on` | bool | must be `false`. `true` (or omitted) is **always refused with `403`** |

**Enabling is not reachable remotely, for any client, including a paired owner device.**
It requires an interactive administrator authorization typed at the Mac; an unattended
machine has nobody to answer it, and a wrong remote enable would keep a laptop awake in a
bag until the battery is flat. Turning it OFF is the safe direction and stays available
from anywhere — restoring sleep must never depend on someone being present.

The current handler writes the unprivileged stand-down marker and returns
`200 {"ok":true}` once that request succeeds. It does not wait for the guard or verify
that the kernel has restored sleep. A missing guard or a failed restore can leave the
request pending; this path never falls back to an administrator prompt. Read
`GET /api/awake` for the subsequent status: owner streams get an `awake` event when the
request is accepted and again when the slow tick sees the state move. Failure to write the request returns `500`;
an unavailable dependency returns `503`; guests receive `403`. The phone client retains
this method, but its UI offers no off switch.

### `GET /api/digest` — the fleet's cognitive digest (read-only, OWNER only)

Byte-identical to `gtmux digest --json`: one row per managed agent carrying what a supervisor
needs to triage — `goal` / `last` / `ask` on top of the radar's state. This is the
`agent-digest` capability's wire form; the phone's HQ page reads it for the
"who is blocked, and on what" decision cards. Each row also states its perception
tier as `sense` (`driver` | `partial` | `screen`, additive + omitempty —
agent-drivers): `driver` means a session record resolved and its registered, enabled
content reader returned without error; `partial` means the record resolved but the
reader was absent, disabled or returned an error; `screen` means no session record
resolved. A missing log returns no turns and no error, so a row can be `driver`
with no transcript file. This reports lookup results, not proof of conversation
content or the origin of every state classification. With no session log,
`goal`/`last` and usage fields are absent; `ask` still comes from the pane.
Usage reads the session log separately and is not gated by the content capability switch.
A tmux row also carries `rss_mb` and `cpu` (additive + omitempty): its pane's process
tree, summed, as `GET /api/usage`'s `resource.agents` attributes it — read from the
process table the digest's own radar gather took, so a digest runs one `ps` and no
second. Absent on native rows and when the processes could not be read.

The SUPERVISOR row (`role:"supervisor"`) additionally carries `verdict` — the fleet-level
judgment, decided ONCE in the core so every surface reads the same conclusion:

| field | meaning |
| --- | --- |
| `state` | priority-ordered, and the ORDER is part of the contract: `hq_call` (the supervisor itself is waiting on you) > `needs_you` (≥1 worker waiting) > `resource` (machine at its critical tier) > `working` > `normal`. A consumer MUST NOT re-order it. |
| `waiting` | how many WORKER sessions are blocked on you (the supervisor is never counted — its own wait is `hq_call`) |
| `first` | the worker that has waited LONGEST, so a one-waiter sentence can name it; absent when nobody waits |
| `workers` | how many worker sessions exist at all, so a surface can say "N others normal" without recounting rows it may have filtered differently |

It carries **no rendered sentence, by design**: a headline is user-facing prose and each
surface owns its own language state (the phone has a follow-system/EN/中文 toggle; serve
has a single `GTMUX_LANG`), so a pre-rendered string would silently override a reader's
language choice. Decide centrally, render at the edge.

There is no `absent` state — the ABSENCE of a supervisor row is that state. `verdict` is
additive + `omitempty`, so a consumer built against an older core is unaffected and a
consumer that wants it must keep a local fallback for when it is missing.

```
200 [{"pane_id":"%17","loc":"api:0.0","agent":"Claude Code","source":"tmux","status":"waiting","kind":"permission","goal":"refactor auth","last":"split verifyToken()","ask":"1.Yes · 2.No","since":1784720000,"tok":5100,"ctx":0.62,"sense":"driver"},
     {"pane_id":"%4","loc":"hq:0.0","agent":"Claude Code","role":"supervisor","status":"idle","verdict":{"state":"needs_you","waiting":1,"first":"api","workers":3}}, …]
403 {"error":"forbidden: not shared"}   // guest scope
503 {"error":"digest unavailable"}      // DigestJSON dep not wired
```

### `GET /api/insights`, `GET /api/insights/sessions`, `GET|POST /api/insights/review`, `POST /api/insights/kb` — multi-agent session insights (OWNER only)

Returns deterministic, zero-token multi-agent session analytics from the single-ledger incremental index (`state.StorePath("insights")`) across Claude Code, Codex, Antigravity (`agy`), Kimi Code, OpenCode, DeepSeek Harness (`dsh`), Cursor (`cursor`), and Gemini CLI (`gemini`), plus opt-in redacted coaching reviews and one-click KB capture. All four routes set `Cache-Control: no-store`, return JSON `405 {"error":"method not allowed"}` for disallowed HTTP methods, and reject guest share tokens with `403 {"error":"forbidden: not shared"}`.

- `GET /api/insights?days=30&agent=&project=&refresh=0` — returns `{generated_at, days, filter_agent, filter_project, available_agents, available_projects, index:{last_sync_at, tracked_files, index_bytes}, summary:{sessions, prompts, turns, avg_turns, input_tokens, cached_tokens, output_tokens, total_tokens, cache_hit_rate, correction_count, correction_rate, high_friction_count, high_friction_rate}, heatmap:{grid[7][24], max_cell, peak_hour_start, peak_hour_end, late_night_pct, weekend_pct}, agents[], projects[], prompt_buckets[], prompt_finding, skills[], dormant_skills[], installed_skills_count, tools[], friction_sessions[], latest_review?}`.
  Tool rows may include `affected_sessions` (sessions with errors) and `max_streak` (consecutive failures). Each high-friction row can include up to three `failing_tools` from that session, ranked by errors then loops. Samples are indexed excerpts. Session tool details are excluded from review packs.
- `GET /api/insights/sessions?days=30&agent=&project=&friction_only=0&limit=50` — returns `{generated_at, days, total, sessions[]}` ranked by `friction_score` then recency.
- In both `friction_sessions[]` and `sessions[]`, optional `source_deleted: true` means the original log is missing. The summary still counts, `source_path` is omitted and review samples skip the session. Absent or false preserves the previous row format. Counts select one summary per agent and session ID before filtering by last activity and project. Linked worktrees use the main repository name when identifiable. `top_error` is a sample. Failure rates are matched errors per recorded call. A loop is a run of at least three failures for the same tool within a session, ending on success.
- `GET /api/insights/review` — returns `{review: ReviewReport | null}` for the most recently generated opt-in coaching review.
- `POST /api/insights/review` — body `{days?:30, agent?:"", project?:""}` (empty EOF body uses defaults; malformed JSON returns `400 {"error":"invalid json body"}`; payloads over 32 KiB return `413 {"error":"request body too large"}`) runs an opt-in redacted deep review (masking secrets/PII across samples, project names, and friction entries first), persists `state.StorePath("insights", "review.json")`, and returns `ReviewReport` (`{version, id, generated_at, days, agent?, project?, engine, sampled_sessions, redacted_hits, headline, strengths[], improvements[], recommendations[]}`).
- `POST /api/insights/kb` — body `{topic, lesson, review_id?, recommendation_id?}` captures a recommendation into HQ Knowledge (`knowledge.KnowledgeCapture`), marks `saved_to_kb: true` when `recommendation_id` matches `review.json`, and returns `{ok:true, candidate, saved_to_kb:true, marked}`.

### `GET /api/usage` — token accounting + subscription windows (read-only, OWNER only)

Byte-identical to `gtmux usage --json` (the `usage-watch` capability): per-session token
totals and rates, the plan's real limit windows with `pct_used`, `history` (tokens by
local day across every agent — `days[7]` oldest first each `{date,out,in,by_agent}`,
`today_out`/`today_in`, `week_out`/`week_in`, `by_agent[]` with `agent_key`,
`agent_name`, `today_out`, `week_out`; an older serve omits it; since 1.0.26 also
`activity` — `since`, `series[]` of `{date,out}` for every day with output over the
ledger's year, `all_out`, `peak_out`, `peak_date`, `streak`, `best_streak`,
`active_days`, `days_known` — the year at a glance every surface draws as a heatmap;
absent from a ledger that knows no day), and the machine
resource snapshot (`resource-watch`). Owner-only — it exposes the whole fleet's budget.
`resource.machine` carries an optional additive `tier` (`amber` | `red`, omitted when
normal) — the overall severity — so a client (e.g. the mobile HQ disc) can redden ONLY
on a genuine `red` bottleneck, never on a soft amber. Each `resource.agents[pane]` entry
additionally carries optional additive `procs` (process count in the pane subtree),
`top_cmd` (heaviest process basename), and `top_rss_mb` (its RSS in MB); `resource.history`
carries an optional bounded in-memory list (at most 24 points) of `{at, mem_free_pct,
disk_use_pct, load_ratio}` samples for short-term trend sparklines. `limits` may also carry an additive `unknown`
array (`[{agent, reason}]`) naming an agent whose plan could not be read — a log-sourced
agent's windows roll over on their own once it goes unused, and a row that simply
disappears is indistinguishable from a failure to read it. `reason` is a key the client
translates ("rolled-over"); a client that does not know the field is unaffected.
Each window and each `unknown` entry also carries an additive `agent_name` — the agent's
display label, from the agent registry. A client cannot derive it: it used to learn every
agent's spelling from SESSION rows, which leaves an agent that has a plan and no live
session showing its lowercase registry key beside a properly-spelled neighbour, and
asking `/api/icon` with that key (which now resolves a key as well as a label).
Each window may also carry additive `kind` (`hour` | `session` | `day` | `week` |
`month` | `week-all` | `week-model`), `model` (for `week-model`, as the agent spelled
it) and, for Claude as well as Codex, `reset_unix` — the window's identity as data, so a
client words it in its own language (the label stays the agent's English). Each window
may also carry an additive `tier` (`warn` | `full`, omitted for an ordinary window, since
1.0.30): `warn` for a weekly window at or past `limitsWarnPct`, the same rule as the
`limits·warn` wake, and `full` for any window at 100%. A client colours the window by it
instead of judging the percentage itself. A window may also carry additive `plan_type`
when the agent's local record reports its plan tier (currently Codex); it is absent when
the source does not provide one. `machine` may carry an additive `warn_key` (`disk-low` | `disk-critical` |
`memory-warn` | `memory-critical` | `load-high` | `load-critical` | `battery-low` | `battery-critical`)
naming the same condition `warn` says in the serve's language. `disk_use_pct` is the writable
data volume's capacity. It also carries an optional additive `battery` object
(`{present, percent, on_ac, state?, time_left?}`): a successful sample without an internal
battery sets `present:false`. The object is omitted when the command fails, its answer has no power-source line, or a battery line's charge cannot be read.
`resource.agents` maps pane IDs to `{rss_mb,cpu}` for their process trees, and
`resource.orphans` lists advisory reclaim candidates. These are alongside `resource.machine`,
not fields added to each token-usage session row. A low charge feeds `warn`/`tier` ONLY
while draining (`on_ac:false`), never on AC.

```
200 {"sessions":[…],"limits":{"windows":[{"label":"claude week (all models)","pct_used":41,"reset_at":"Sep 18 at 10:59pm","reset_unix":1789743540,"agent":"claude","kind":"week-all"}]},"resource":{"machine":{"warn":"disk getting low · 36GB free","warn_key":"disk-low","tier":"amber","disk_free_gb":36,"disk_use_pct":92,"mem_tier":"warn","battery":{"present":true,"percent":74,"on_ac":false,"state":"discharging","time_left":"2:13"}}}}
403 {"error":"forbidden: not shared"}
503 {"error":"usage unavailable"}
```

Usage additions for native DSH and dynamic sources:

- `sessions[]` may carry `source`, `session_id`, `home_id` and `title`; native rows
  have no pane ID. Consumers key them by agent/home/session and never invent a pane.
- `sources[]` contains `{agent,name,installed,tokens,account,status?}` for installed
  or observed sources. `account` is `quota`, `balance` or `unsupported`; installation
  never establishes a subscription. Historical totals remain after removal.
- `limits.windows[]` carries `observed_at` (epoch seconds) and `stale` when expired.
  Claude freshness follows the configured cache TTL; Codex uses the source record
  timestamp with a 24-hour maximum and its existing window-reset boundary. Stale
  windows have no alert tier and must not drive the tightest-window summary.
  `plan_type` is recorded evidence, not a live billing check. Legacy `limits.at`
  describes the command cache, not every agent's observation time.
- `limits.balances[]` is separate: `{agent,agent_name,account_id,observed_at,wallets}`,
  where `account_id` is a pseudonymous digest, and wallets contain `{currency,amount,kind}`.
  Preserve decimal strings including precision/sign; `kind` is `recharge` or `bonus`.
  Do not turn money into quota percent or sum currencies. Native observations are
  current-home scoped, account-deduplicated and expire after 15 minutes.
- `limits.dsh_account_status` reports `ready`, `signed-out`, `unavailable`,
  `unsupported` or `unverified-account`; no observation is `unsupported`.
  API-key/custom-provider balances remain unsupported, not zero.

These fields keep the existing owner-only permission boundary. The DSH `Usage`
hook is bounded metadata ingestion only and grants no lifecycle/input authority.

### `GET /api/resource` — local machine resource snapshot (read-only, OWNER only)

Returns the **byte-identical** `gtmux resource --json` snapshot (`resource.Report`, the
`resource-watch` capability): whole-machine disk/memory/CPU/battery pressure, per-pane
process-tree attribution, advisory orphan reclaim candidates, and a bounded in-memory
history ring (at most 24 samples). Owner-only (master or paired owner device), matching
`/api/usage`. No query parameters.

```
200 {"machine":{"disk_free_gb":36,"disk_use_pct":92,"mem_free_pct":18,"mem_tier":"warn","load_ratio":0.65,"ncpu":12,"warn":"disk getting low · 36GB free","warn_key":"disk-low","tier":"amber","battery":{"present":true,"percent":74,"on_ac":false,"state":"discharging","time_left":"2:13"}},"agents":{"%12":{"rss_mb":420,"cpu":3.5,"procs":4,"top_cmd":"node","top_rss_mb":310}},"orphans":[{"pid":4321,"rss_mb":950,"cpu":0.2,"comm":"Simulator","kind":"simulator","hint":"…"}],"history":[{"at":1789743540,"mem_free_pct":18,"disk_use_pct":92,"load_ratio":0.65}]}
401 {"error":"unauthorized"}
403 {"error":"forbidden: not shared"}   // guest scope
405 {"error":"method not allowed"}      // non-GET
500 {"error":"resource error"}          // producer returned an error
503 {"error":"resource unavailable"}    // ResourceJSON dep not wired
```

`agents`, `orphans`, and `history` are omitted when empty; `machine.warn`,
`machine.warn_key`, `machine.tier`, and `machine.battery` carry the same semantics as the
`resource.machine` block under `GET /api/usage`.

### `GET /api/hq/board` — the supervisor's situation board (read-only, OWNER only)

The synthesis gtmux HQ maintains by hand (`~/.config/gtmux/hq/notes/board.md`) so its
picture of the fleet survives a context reset — the one considered assessment anywhere in
the product, and what the mobile HQ page shows instead of re-listing the radar
(`hq-command-page`). Read-only: the board is HQ's own working memory, not something a
client edits.

A supervisor that has never written a board is ORDINARY, not an error — the response is
`200` with `exists:false`, and a client degrades to its deterministic assessment line.
Text is capped (128 KB, head kept — a board leads with its freshness line and current
focus).

```
200 {"exists":true,"updated_at":1784720000,"text":"# gtmux HQ — situation board\n…","structured":{"version":1,"freshness":{...},"fleet":{"total_live":4,"waiting":1,"working":1,"errored":0,"idle":2,"shell":0,"tracked_panes":4,"decisions":1,"open_proposals":1,"active_matters":2,"resource_tier":"normal","resource_summary":"…","hq_verdict":"ok","drift_untracked":0,"drift_gone":0},"decisions":[...],"panes":[...],"reaped":[...],"untracked_panes":[...],"handoffs":[...],"standing":[...],"extra_sections":[...]}}
200 {"exists":false}              // no board written, or no HQ home on this Mac
403 {"error":"forbidden: not shared"}   // guest scope
405 {"error":"method not allowed"}      // non-GET/HEAD
```
`Cache-Control: no-store` is set on every response. `structured` is additive and
omitted when `exists:false`; older clients ignore it and newer clients degrade to raw
`text` when talking to older servers. Unrecognized board headings are preserved under
`extra_sections`.

### `GET /api/hq/knowledge` — the knowledge index (OWNER only)

Every LIVE entry's identity and state, **without bodies** — the base on this machine is
several hundred entries whose bodies together are megabytes and whose identities are tens
of kilobytes, and a phone polls the index. Entries are **newest first** (the review
question is "what did it just learn"). Also carries the topic vocabulary with per-topic
counts and the two maintenance queues: pending promotions (with the age of the oldest —
what `gtmux doctor` flags past ~2 weeks) and pending capture candidates.

Optional query parameters `?topic=<name>`, `?kind=<kind>`, `?scope=<audience>`, and `?q=<text>` filter the
returned `entries` array in place while keeping the standard payload shape. Responses carry
`Cache-Control: no-store` and a stable `ETag` (invariant to `oldest_sec` age ticks); clients
sending a matching `If-None-Match` receive `304 Not Modified` with an empty body. Payloads
≥ 1024 bytes are gzip-compressed when the client sends `Accept-Encoding: gzip` (`Vary: Accept-Encoding`).

A Mac with no HQ home answers `200` with empty collections. "No knowledge base" is an
ordinary state a client renders, not a failure it has to tell apart from a read error.

```
200 {"entries":[{"id":"pitfalls/office-tls-resets","topic":"pitfalls","title":"…",
     "at":1784720000,"seq":9120,"pane":"%14","capture":"pitfalls/…",
     "promoted_at":1784700000,"promote_why":"…","promote_target":"AGENTS.md"}],
     "topics":[{"name":"pitfalls","count":137,"builtin":true}],
     "promotions":{"pending":6,"oldest_sec":1209600},
     "candidates":{"pending":0}}
403 {"error":"forbidden: not shared"}   // guest scope
```

### `GET /api/hq/knowledge/entry?id=<id>[&reveal=0|1]` — one entry, with its body (OWNER only)

Sensitive entries return masked body fields by default; pass `reveal=1` to decrypt a
sensitive entry body when the local vault key is available (`403` / `vault_locked` when
unavailable).

```
200 {"id":"pitfalls/office-tls-resets","topic":"pitfalls","title":"…","body":"…","at":…}
400 {"error":"id required"}
404 {"error":"no such entry"}           // unknown, or retired (gone from the live set)
```

Both reads carry an opaque `revision` for the folded entry. Manual `land` MUST send
that exact read revision; missing or stale versions fail with 400 before any ledger
append. A client captures it when confirmation opens, never refreshes it behind an
old confirmation. Older clients without the field must refresh/upgrade before manual
landing; automatic `carry` binds its own read under the ledger lock.

Both reads carry the entry's language (kb-bilingual): `lang` (`zh` | `en`, what it was
written in), `lang_assumed` (true when the record predates the field and the language
was inferred from the text), and — when HQ wrote the other half — `alt_lang` and
`alt_title` on every row, plus `alt_body` on the entry read. A client resolves with one
rule: its own language when the entry has it (source or alternate), else the source,
shown with a language tag. Older serves omit the fields; a client treats a missing
`lang` as "the source, untagged". A row may also carry `sensitive: true`
(kb-sensitive-entries): the commander's own detail, excluded from machine/repo
distribution — a client shows a lock and changes nothing else. A whole-HQ export
still includes these ledger entries; the mark does not remove them from that archive.

Entry detail may also carry `sources`, an array of retained candidate snapshots. Each
has `id`, `digest`, `at`, `topic`, `key`, `lesson`, `seq` and optional `context`, `source`,
`pane`, `task`, `session`, `project`, `count`, `agent`, `speaker`, `observed_at`,
`source_file`, `source_offset`, `source_turn`. Unknown metadata is omitted. The digest
is SHA-256 of the retained payload excluding ID/digest/computed group; it is not a truth
score. These sources are OWNER detail only, absent from the index and automatic
knowledge distribution. Older entries and servers may omit the array.

Knowledge audit records may carry `outcome` (`accepted`, `dismissed`, `committed`,
`failed`, `committed-view-failed`) and `phase` (`selection`, `ledger`, `directory-sync`,
`render`, `render-or-sync`, `local`, `carrier`). `op_id` correlates them with the ledger and diagnostics. A post-commit
failure does not undo a settlement; repair views with `knowledge render`. Missing
fields on older audit records mean unavailable. These fields do not change agent state.

### `POST /api/hq/knowledge/act` — manage promotions, candidates, sync & entries (OWNER only)

Supported `op` values (`land|retire|carry|withdraw|promote|dismiss|sync|confirm`):

- `land`: closes a pending promotion (`ref` names where the lesson landed; requires exact `revision`).
- `carry`: lets gtmux carry a pending promotion for `hq`, `machine`, or `repo` audiences and land it with the written path (refused for `everyone` or unset audience).
- `promote`: opens a promotion for a live entry (`audience`, optional `repo`, `why`, optional `carry_now: true` for 1-step promote+carry).
- `withdraw`: returns a promoted entry to live (`why` survives).
- `retire`: removes a live entry (`why` survives in the ledger).
- `dismiss`: dismisses a pending capture candidate (`id`, optional `why`).
- `sync`: refreshes rendered topic views and managed audience files.
- `confirm`: records human verification on an entry.

Index and entry rows carry the three axes: `kind` (including `preference`), `kind_assumed`,
`tags`, `provenance`, `hits`, `hit_last`, `audience`, `audience_repo`, `status`, and
`issue_url` on a pending `everyone` promotion.

Both CLI and HTTP doors journal `gtmux:audit:knowledge`.

```
POST {"op":"land","id":"pitfalls/office-tls-resets","ref":"AGENTS.md","revision":"<read revision>"}
POST {"op":"promote","id":"pitfalls/x","audience":"machine","why":"applies to all agents","carry_now":true}
POST {"op":"retire","id":"pitfalls/office-tls-resets","why":"the office network was fixed"}
200 {"ok":true,"ref":"...","sync":{...}}
400 {"error":"unknown op (land|retire|carry|withdraw|promote|dismiss|sync|confirm)"}
403 {"error":"forbidden: not shared"}   // guest scope
```

### `GET /api/hq/knowledge/health` — knowledge base health & lint summary (OWNER only)

Returns deterministic health metrics (live count, stale/sensitive counts, lint warnings,
vault lock status, promotion backlog, and pending candidate count). `Cache-Control: no-store`.

### `POST /api/hq/knowledge/capture` — quick-capture a candidate lesson (OWNER only)

Accepts `{"topic":"pitfalls","lesson":"..."}` and appends a pending capture candidate to the
distill spool (`200` with candidate JSON; `400` on invalid topic or empty lesson; `403` for guests).

### `POST /api/hq/knowledge/revise` — CAS Markdown edit of an existing entry (OWNER only)

Accepts `{"id":"...","base_revision":"...","title":"...","body":"...","alt_title":"...","alt_body":"...","tags":[...],"why":"..."}`.
Refuses stale `base_revision` with `409 Conflict` and refuses editing locked sensitive entries;
returns the updated revision and entry metadata on `200 OK`.

### `GET /api/hq/knowledge/history?id=<id>` — revision history for one entry (OWNER only)

Returns the chronological append-only revision list for `id` (`400` when `id` missing; `403` for guests).

### `GET /api/hq/proposals` — non-blocking HQ Proposal Tray (OWNER only)

Returns open proposals (or all including decided/expired with `?all=1` or `?all=true`),
sorted by preventable harm weight (`high` > `medium`/unset > `low`) then newest `created_at`
then `id`, alongside 30-day per-category `advice_stats` (with user overrides applied) and current
commander `presence`. Sets `Cache-Control: no-store`.

```
200 {"proposals":[{"id":"prop-...","category":"neglect","project":"gtmux","matter_id":"...","summary":"...","why_now":"...","evidence_refs":[...],"proposed_action":"...","autonomy_level":"L1","reversibility":"reversible","harm_tier":"high","status":"open","created_at":1796887394,"expires_at":1797492194,"advice_id":"a9"}],"advice_stats":[...],"presence":{"state":"available","updated_at":...,"state_since":...}}
403 {"error":"forbidden"}               // guest scope
405 {"error":"method not allowed"}
```

### `POST /api/hq/proposals/act` — 1-tap Proposal disposition (OWNER only)

Applies `approve | defer | dismiss | always` to a proposal (`{"id":"prop-...","action":"approve","reason":"...","defer_sec":14400}`).
Standing auto-allow (`always`) is strictly restricted to reversible `L1`/`L2` proposals
(returns `400` on irreversible or `L3`/`L4` items) and records a `KindPreference` entry in KB.
`approve` and `always` mark the linked advice `taken`; `dismiss` marks it `declined` and
captures any `reason` under `corrections`. Sets `Cache-Control: no-store` and returns JSON on all statuses:

```
200 {"proposal":{...},"preference_id":"..."}
400 {"error":"id and action are required"} // or invalid json / irreversible always / unknown id
403 {"error":"forbidden"}
405 {"error":"method not allowed"}
501 {"error":"proposals unavailable"}
```

### `GET /api/hq/calibration` — HQ judgment scorecard & overrides (OWNER only)

Owner/master or full paired device only (access group `hq`; guests receive `403`, non-GET receives `405`).
Sets `Cache-Control: no-store`. Reconciles expired proposals whose linked `advice_id` is still `open`,
runs `advice.ExpireStale` (7-day default TTL), and returns the 30-day `CalibrationSnapshot` shared with
`gtmux hq calibration status --json`.

```
200 {"window_days":30,"tally":{"given":12,"taken":8,"declined":2,"moot":1,"open":1,"omissions":1},"categories":[{"about":"hygiene","given":5,"taken":2,"declined":3,"moot":0,"open":0,"harmWeightedRate":0.4,"takenRate":0.4,"hasRate":true,"shouldThrottle":false,"eligibleForL3":false,"holdState":"hold","holdReason":"short-long-disagree","effectiveMode":"normal"}],"recent_feedback":[{"id":"a12","at":1796347668,"what":"…","about":"hygiene","harmTier":"medium","outcome":"declined","words":"Only remind on weekends","markedAt":1796350000}],"overrides":{"hygiene":{"about":"hygiene","mode":"quiet","updated_at":1796350100,"reason":"No weekend reminders"}}}
403 {"error":"forbidden"}
405 {"error":"method not allowed"}
```

`categories` always includes the four canonical proactive categories (`neglect`, `momentum`,
`hygiene`, `autonomy_upgrade`) alongside any observed or overridden categories. `effectiveMode`
is one of `normal | throttled | quiet | l3_ready`. `recent_feedback` carries up to 20 newest
`omission`, `declined`, or user-annotated `taken` entries across history. `overrides`,
`expired_stale`, and zero/empty `omitempty` fields (`omissions`, `userOverride`,
`userOverrideReason`, `throttleRecovered`) are omitted when empty/zero.

### `POST /api/hq/calibration/override` — set or clear a category proactivity override (OWNER only)

Owner/master or full paired device only (access group `hq`; guests receive `403`, non-POST receives `405`).
Sets `Cache-Control: no-store`. Accepts JSON (max 16 KiB): `{"about":"hygiene","mode":"auto|normal|quiet","reason":"optional note"}`.
`about` is required; `mode` normalizes `"" | "auto" | "default"` (clears override),
`"normal" | "active"` (forces active), or `"quiet" | "mute" | "muted"` (forces suppressed).
Persists to `<HQHome>/calibration-overrides.json`, journals `gtmux:audit:hq-calibration`, and
returns the refreshed `CalibrationSnapshot` (`200 OK`; `400` JSON error on invalid JSON/about/mode; `500` on storage/corrupt-file error; `501` if unwired).

### `POST /api/hq/calibration/omission` — report a missed HQ alert (OWNER only)

Owner/master or full paired device only (access group `hq`; guests receive `403`, non-POST receives `405`).
Sets `Cache-Control: no-store`. Accepts JSON (max 16 KiB): `{"what":"Missed disk >95% alert","about":"hygiene","harm":"high","why":"optional context"}`.
`what` is required (`about` defaults to `"general"`, `harm` defaults to `"medium"` across `low | medium | high`).
Records an atomic `omission` entry in `advice.jsonl`, journals `gtmux:audit:hq-calibration`, and returns:

```
200 {"id":"a15","snapshot":{...CalibrationSnapshot...}}
400 {"error":"what is required"}
403 {"error":"forbidden"}
405 {"error":"method not allowed"}
500 {"error":"..."}
501 {"error":"calibration unavailable"}
```

### `POST /api/hq/notify` — HQ-synthesized dynamic summary push (MASTER only)

Accepts a master-token-authenticated dynamic summary push (`channel: "hq-highlight"`):
`{"title":"...","body":"...","pane":"%5","session_id":"...","home_id":"...","matter_id":"...","proposal_id":"...","urgency":"normal|high|critical","harm_tier":"low|medium|high","away_only":false}`.

Non-critical highlights pass through deterministic gating:
1. Machine-enforced quiet hours (`quiet-hours`) and `deep_focus` suppression (`deep-focus`).
2. Optional `away_only` presence check (`not-away`).
3. Per-key dedup cooldown (`2h`, `dedup-cooldown`) and rolling hourly cap (default `3/h`, `rate-limited`), reserving the final slot (`maxPerHour >= 2`) against `low`-harm pushes (`harm-budget-reserved`).
4. Value-of-Information check (`HQNotifyVoI` / `EvaluateVoI`): suppresses targets where the commander is actively focused (`<60s` idle) on `pane` or net utility falls in `certify_skip` (`voi-user-actively-focused`, `voi-low-net-utility`) without consuming the hourly quota.

Every attempt is journaled as `gtmux:audit:hq-notify` (including `harm=<tier>`).

```
200 {"sent":1,"suppressed":false,"channel":"hq-highlight","dedup_key":"matter:m1","presence":"away"}
200 {"sent":0,"suppressed":true,"reason":"harm-budget-reserved","channel":"hq-highlight","dedup_key":"matter:m2","presence":"away"}
403 {"error":"forbidden: master token required"}
```

### `GET /api/hq/events` — the fleet event ledger (read-only, OWNER only)

The severity-tagged lifecycle ledger (`internal/events`), **newest first** — history,
where `/api/agents` only has the present instant. Same records `gtmux events --json`
prints, in feed order rather than log order.

| param | default | meaning |
|---|---|---|
| `severity` | *(all)* | floor: `routine` \| `notable` \| `important` — that tier **and above** |
| `limit` | `40` | max records, clamped to `200`; a junk value falls back to the default rather than erroring |
| `acts` | *(off)* | `1` narrows the feed to what the SUPERVISION did — dispatch, reclaim, knowledge, self-audit, rotation, and alarms about the supervision itself (`internal/events.IsSupervisorAct`). Any other value behaves as if absent, so a client that predates it is unaffected. |

`acts=1` exists because the acts are SPARSE in a feed the wake plumbing dominates: measured
on a real machine, the 200-record cap spanned 3.9 hours and carried 5 acts where that day
held 37, because 1532 of the week's records were wake deliveries. A client filtering after
the fact cannot show a week, so the filter is applied before the cap. Wake delivery is
deliberately NOT an act — it is gtmux knocking on HQ's door, not the supervision working;
its failure still surfaces as the `wake-degraded` alarm, which IS one.

Always a JSON array (never `null`); an unreachable/absent ledger reads as `[]`, since
"nothing happened" and "can't tell you" are the same thing to a reader.

Additive field `agent_session` — the agent's own conversation id for the session that
produced the record. It is what makes a PANE-LESS record attributable later: `pane` can
be absent for reasons outside gtmux's control (an agent that moves its conversation into
a background process the hook cannot tie to a pane), and the session id turns the
recovery into a lookup instead of a guess at the prose. Absent on records written before
it existed, which therefore stay unattributable — deliberately, since inventing an
attribution for them would put inference into an audit trail.

```
200 [{"ts":1784720000,"seq":108,"event":"Waiting","state":"waiting","pane":"%17","loc":"api:0.0","session":"api","agent":"Claude Code","kind":"permission","summary":"run the test suite?","severity":"important"}, …]
403 {"error":"forbidden: not shared"}   // guest scope
```

Both HQ surfaces are refused to a guest for the same reason `/api/digest` and
`/api/usage` are: they carry the WHOLE fleet plus HQ's private assessment, which are
owner surfaces and never part of a shared scope.

Desktop lifecycle records add `client` and `knowledge_allowed` (optional boolean).
HQ history omits status-only desktop lifecycle records, retaining audits. Native desktop
alerts add `session_id` and `client`, have no input pane, and require both follow and
notification consent. Status-only rows do not contribute to SSE managed tally/Live Activity.

### `GET /api/events` — live updates (Server-Sent Events)

`text/event-stream`. Lets the app react to changes instead of polling. On
connect the server sends one `agents` event to sync; thereafter:

| event | data | when |
|---|---|---|
| `agents` | `{"rev":N}` | the agent set/status changed — **refetch `/api/agents`**. `rev` is monotonic. |
| `alert` | `{"pane","kind","agent","loc","task","repeat"?}` | a transition: `kind:"waiting"` (any→waiting, needs you) or `kind:"done"` (working→idle). Also the push trigger. `repeat:true` marks a **re-nudge** — the pane has stayed `waiting` past the re-nudge interval (~5 min) without you acting, so it re-alerts/re-pushes ("still needs you") until you respond. |
| `awake` | `{}` | **owner streams only** (a guest's stream never carries it): the server-mode state changed — the slow tick (~20s) saw a different state, guard health, power or last exit — or a `POST /api/awake` off request was accepted. **Re-read `GET /api/awake`**; the event carries no state, and an accepted off request is not "off" until that document says so. A hint, not a delivery guarantee: a full client queue drops it, and a Mac that actually sleeps takes the stream with it, so a client also re-reads when the stream reconnects. |
| `ping` | `{}` | ~20s heartbeat to keep the stream alive. |

The server re-snapshots agents every ~1500ms (in step with the watch TUI).
`done` requires a verified successful turn-end hook or an explicit matching native/
transcript boundary; screen/CPU quietness and idle-time caches do not suffice.
If evidence arrives after an idle display, the server retains the observed work
and emits once when confirmed. Startup idle and an already observed completion
are not replayed. Failures, identity changes, disappearance or consent revocation
cancel pending completion attention. Queued pushes recheck the exact session and
completion generation before each device delivery. A local check cannot recall
an intent already handed to the relay/APNs. Internal evidence fields are not
added to the REST or SSE payloads.
SSE only signals *that* something changed; `/api/agents` stays the one
authoritative payload (no second data shape on the wire).

### `GET /api/attach?id=%N` — attach a pane's PTY (WebSocket, WRITE)

Upgrades to a **WebSocket** that bridges a tmux pane's PTY to the caller — the
`gtmux attach` client puts the local terminal in raw mode and passes bytes through
both ways. **Authed, owner and paired devices only**: a `guest` (share-link) token is
**refused 403** before the upgrade, `{"error":"forbidden: a share link cannot open a
terminal: …"}`, whatever panes its link grants. The bridge attaches a tmux client to the
pane's whole session, which a pane-scoped link must not reach. While a session is open,
an enrolled caller's token is re-checked every 2s; once it is revoked the server writes
a line saying access was revoked and ends the session.

Wire format: **binary** frames, first byte an opcode, payload from index 1 (no
base64 — raw PTY bytes):

| dir | opcode | payload |
|---|---|---|
| client→server | `i` INPUT | raw key bytes → the pane |
| client→server | `r` RESIZE | `{"cols":C,"rows":R}` → `pty.Setsize` |
| client→server | `p` PAUSE / `R` RESUME | flow control: after PAUSE the server starts no new PTY read or OUTPUT frame until RESUME (bytes already read, at most one 32 KiB buffer, are held and sent after it); per connection, repeated frames idempotent; input, revoke and disconnect are not held; the program ending ends the session and sends what was held. `gtmux attach` does not send them; without them the synchronous write still bounds memory |
| server→client | `o` OUTPUT | raw PTY bytes → the local screen |
| server→client | `c` (0x63) | JSON `{"x":C,"y":R,"alt":bool}` — pane cursor position and alternate-screen state |

The server spawns `tmux -u attach-session` for the pane inside a `creack/pty` PTY and
streams the master byte-for-byte. An optional **`&term=<name>`** query carries the
client's local `$TERM`; the server honors it for the spawned tmux client only when the
remote has terminfo for it (validated via `infocmp`, name sanitized) and otherwise falls
back to `xterm-256color`. It also forces a UTF-8 locale (`LC_CTYPE`) on the spawned
process so CJK / wide glyphs render instead of placeholder dashes (the serve's launchd
env has no `TERM`/locale). See `docs/design/remote-attach-research.md`.

### `POST /api/push/register` — register a device for push

Stores a device push token so the server can forward `alert`s (waiting/done) as
lock-screen notifications even when the app is closed. Tokens persist on the Mac
(`~/.config/gtmux/push-tokens.json`, `0600`); the relay stays stateless.

```
body: {"token":"<device-token>","platform":"ios","env":"production","kinds":["waiting","done"]}
200 {"status":"ok"}
400 {"error":"invalid token"}        // missing token / bad body
403 {"error":"forbidden: not shared"} // a share-link (guest) caller: push is the owner's
503 {"error":"push not configured"}  // server started without push support
```

`kinds` filters which alert kinds this device wants (`waiting` = needs-you,
`done` = finished, `error` = errored-idle turn, `hq-highlight` = HQ-synthesized dynamic
summary push). For backward compatibility, a token subscribed to `waiting` also opts into
`error` and `hq-highlight`. Omit or send `[]` for **all** kinds. Lets the phone opt out
of e.g. completion notifications from the settings screen.

`platform:"android"` registers an FCM token; it does not use APNs `env`. Android
requires a configured FCM relay and an optional Firebase-enabled client. The hosted
Worker and self-host reference route platforms explicitly; an unconfigured Android
provider returns unavailable and never falls through to Apple's gateway. Android
notification taps open the current prompt rather than auto-sending stale choices.

`env` selects `sandbox` for a development-signed build or `production` for App
Store/TestFlight. Both the hosted Worker and self-host Go reference honor this
per-token field; if omitted, the relay uses its configured `APNS_ENV` default.

The server BINDS the token to the caller's enrolled device — it stamps `deviceId`
from the bearer token's roster entry (never the request body), so revoking that
device drops the token (see `/api/devices/revoke`). A token registered with the serve's
own token has an empty `deviceId` and is stamped `origin:"master"` instead, also
server-side and never from the body; it is sent to. A token with neither — one
persisted before this binding existed — is **unattributed**: it is kept but paused,
nothing is sent to it, until the phone registers it again with access this Mac still
accepts (see `/api/push/tokens`). A share link cannot register (`403`).

Delivery path: `gtmux serve` → **push relay** (`--relay-url`, holds the APNs
key) → APNs → device. The relay's own contract is in `relay/README.md`. Push can
arrive while the phone cannot reach the Mac, provided the Mac can reach the relay
and the phone can receive Apple notifications with the necessary permissions.
Viewing a pane or sending a quick reply still requires a working route to the Mac.

**Quick-reply actions.** The hosted relay selects `AGENT_WAITING_2`, `_3` or `_4`
from the pane's counted choices, with neutral numbered buttons rather than assumed
Yes/Always/No meanings. A known count below two offers no buttons; an omitted
count uses the legacy `AGENT_WAITING` category. The app registers these categories
and sends the chosen digit to `/api/send` as `{id:<pane>, text:"1|2|3|4"}`
without Enter. It resolves the notification's Mac name to a unique owner pairing;
an unknown or ambiguous name does not send to the currently open Mac instead.
An older notification without a Mac name is accepted only when exactly one owner
pairing is saved.

### `POST /api/push/unregister` — stop pushing to a device

Drops a device's tokens from this Mac, so it stops pushing to a phone that has
**removed this server**: the APNs `token` stops alerts + silent-badge pushes, and
the optional `activityToken` stops Live Activity lock-screen updates (the Mac also
pushes an `end` so a card it was keeping alive disappears). The app calls it
best-effort when you delete a paired Mac. Each Mac keeps its own token set, so
removing one paired server never affects push from the others.

```
body: {"token":"<device-token>","activityToken":"<live-activity-token>"}
200 {"status":"ok"}                  // idempotent: 200 even if never registered
400 {"error":"invalid token"}        // both token and activityToken empty / bad body
403 {"error":"forbidden: not shared"} // a share-link (guest) caller
503 {"error":"push not configured"}  // server started without push support
```

At least one of `token` / `activityToken` must be present; either may be omitted.

### `POST /api/push/snooze` — temporarily silence alert pushes (OWNER only)

Suppresses visible alert pushes (`waiting`, `done`, `error`, `hq-highlight`) for
tokens owned by the calling device (or `origin:"master"` when called with the
master token) until `now + duration_sec`, while keeping silent badge syncs,
silent waiting-banner dismissals, and Live Activity updates flowing. The snooze
deadline is persisted on each matched token in `push-tokens.json` so it survives
`gtmux serve` restarts and automatically resumes once expired without a client
call.

```
body: {"duration_sec":1800,"token":"<optional push token>"}
200 {"ok":true,"snooze_until":1700001800,"duration_sec":1800,"matched":1}
400 {"error":"invalid snooze request"} // negative / missing / >86400 duration_sec, bad token, malformed JSON
403 {"error":"forbidden: not shared"}  // guest share-link caller
405 {"error":"method not allowed"}     // non-POST
413 {"error":"request body too large"} // oversized JSON body (>64 KiB)
503 {"error":"push not configured"}    // server started without push support
```

- `duration_sec`: integer seconds in `0..86400` (`maxPushSnoozeSec = 24h`).
  `0` clears an active snooze immediately (`snooze_until: 0`).
- `token` (optional): when provided, must be non-empty and `<= 512` bytes, and
  matches only if owned by the caller's authenticated `deviceId` (or
  `origin:"master"` for the master token) — one paired device can never snooze
  another paired device's tokens. When omitted, all registered tokens owned by
  the caller are updated.

### `POST /api/push/test` — send a test notification (OWNER only)

Sends a test push to **every** registered device (so the settings screen can
verify notifications end-to-end). No body.

```
200 {"sent":N}                       // N = registered tokens attempted, not confirmed delivery
403 {"error":"forbidden: not shared"} // guest caller
405 {"error":"method not allowed"}   // non-POST
503 {"error":"push not configured"}  // server started without push support
```

### `GET /api/push/tokens` — list the registered push tokens (MASTER only)

Returns the stored push tokens REDACTED (a short `tokenPrefix`, never the full
secret) with their device binding, so the Mac's own CLI (`gtmux devices --push`) can
inspect + clean up the store. **Master-only** — a device/guest is `403`.

```
200 {"tokens":[{"deviceId":"<id|empty>","tokenPrefix":"abc123…","platform":"ios","env":"sandbox","kinds":["waiting"],"origin":"master?","paused":true?,"snooze_until":1700001800?}],"activities":[{"tokenPrefix":"def456…","env":"production","registeredAt":1700000000}],"activityLastPush":1700000100,"activityFails":0,"activityLastFail":0,"pushFails":0,"pushLastFail":0,"activityStartTokens":1}
403 {"error":"forbidden: host-only"} // a device/guest caller
503 {"error":"push not configured"}
```

An empty `deviceId` marks a token with no device. `origin:"master"` says the serve's own
token registered it; with neither, the token is **unattributed**. `paused:true` marks a
token nothing is sent to now: unattributed, or bound to a share link or a device no longer
paired. `snooze_until` (Unix seconds) is included only while an active snooze is in
effect (`snooze_until > now`) and omitted once cleared or expired. The server keeps it. An unattributed token resumes when the owner's app registers
it again successfully: the app tries on launch, on returning to the foreground and on a
settings change, and it succeeds only with the app's and this Mac's notifications on and
this Mac reachable.

### `POST /api/push/forget` — drop push tokens (MASTER only)

Clears tokens by selector — `deviceId` (that device's tokens), `orphans` (only
unattributed tokens: an empty `deviceId` and an `origin` other than `master`), or `all`
(every token) — and persists. Backs
`gtmux devices --forget-push <id|orphans|all>`. **Master-only** — a device/guest is
`403`.

```
body: {"deviceId":"<id>"} | {"orphans":true} | {"all":true}
200 {"forgotten":N}
400 {"error":"give deviceId, orphans, or all"}
403 {"error":"forbidden: host-only"}
503 {"error":"push not configured"}
```

### `POST /api/push/activity` — register a Live Activity push token

Hands the Mac a Live Activity push token so the relay can push-to-update the
lock-screen tally even when the app is closed (see `push-notifications`).

```
body: {"token":"<activity-push-token>","env":"production"}
200 {"status":"ok"}
400 {"error":"invalid token"}        // missing token / bad body
403 {"error":"forbidden: not shared"} // a share-link (guest) caller
503 {"error":"push not configured"}
```

### `POST /api/push/activity-start` — register a Live Activity Push-to-Start token

Registers an iOS 17.2+ `Activity.pushToStartTokenUpdates` token for the calling
paired device so the server can start a Live Activity remotely when agents become
active and no live card is registered for that device (60 s per-device cooldown).

```
body: {"token":"<activity-start-token>","env":"production"}
200 {"status":"ok"}
400 {"error":"invalid token"}         // missing token / bad body
403 {"error":"forbidden: not shared"} // a share-link (guest) caller
503 {"error":"push not configured"}
```

## Enrollment (per-device tokens)

So a phone/browser never carries the master token, a trusted surface mints a
short-lived single-use **enroll code** that the new device redeems for its own
per-device token (see `browser-mirror` pairing). `POST /api/enroll` is the only
**unauthenticated** `/api/*` route besides `/api/health` — the code itself is the
credential. Other routes authenticate master, paired-device or guest credentials
and then apply the endpoint's scope restrictions.

### `POST /api/enroll` — redeem an enroll code (unauthenticated)

```
body: {"enrollCode":"<code>","name":"<device label>"}
200 {"token":"<per-device-token>","deviceId":"<id>","scope":"owner|guest","serverName":"<optional host display name>","serverId":"<optional stable host id>"}
400 {"error":"invalid request"}                 // missing/garbled body
401 {"error":"invalid or expired enroll code"}
405 {"error":"method not allowed"}              // non-POST
413 {"error":"request too large"}              // body exceeds 4096 bytes
429 {"error":"too many attempts; wait a minute"}
503 {"error":"enrollment not configured"}
```

The complete body is limited to **4096 bytes**, including JSON escapes and whitespace,
before parsing or redeeming a code. This limit applies to the actual stream, including
chunked requests and requests without a reliable `Content-Length`. Oversized bodies
return `413` without spending a code or counting a failed guess. Malformed or incomplete
JSON (including a second JSON value) returns `400`; exactly 4096 bytes is allowed.

`scope` says what the token is: `owner` for a pairing code (a new device), `guest` for a
share link's code (that link's own token, with the panes it was given). Additive: a client
reading an older serve gets no `scope` and should treat a share link's code as `guest`.
`serverName` (optional, omitted when empty) carries the host's display name (`--name`, OS
computer name, or short hostname) so compact v2 QRs and Direct `/p<port>` URLs adopt the
real server name without altering unauthenticated `GET /api/health`.

### `POST /api/enroll/mint` — mint a fresh enroll code

```
200 {"enrollCode":"<code>","expiresInSec":N,"boot":"<16 hex>"}
405 {"error":"method not allowed"}
503 {"error":"enrollment not configured"}
```

`boot` (additive) is the same id `/api/health` reports, returned with the code so a
client records the code against the boot it was actually minted under. A code stays
valid until `expiresInSec` passes, it is redeemed once, or `boot` changes, whichever
comes first. Minting a new code does not invalidate earlier ones.

### `GET /api/devices` — list enrolled devices (no tokens)

```
200 {"devices":[{"id":"…","name":"…","nameIsCustom":true?,"enrolledAt":<epoch>,"lastSeen":<epoch>?,"platform":"…"?,"lastIP":"…"?,"scope":"…"?}, …]}
503 {"error":"enrollment not configured"}
```

**The list is ORDERED** — most recently seen first, a device that has never connected
last, ties broken by enrolment then id. Consumers render it as given; they must not
re-sort. It used to come straight off a map, so two calls a second apart returned
different orders and each surface showed a different shuffle of the same roster.

`scope` is `"guest"` for a share link, absent/empty for an owner device (guest entries
also carry `viewPanes`/`inputPanes`/`expiresAt`, below). `platform` is the device's
self-reported client tag (`"iOS 26.6"`, sent as the `X-Gtmux-Client` request header) or,
for a browser that sends none, a `"<Browser> <major> · <OS>"` sniff of the User-Agent
(`"Chrome 141 · macOS"`) — so the roster shows WHAT a device is, not just its name.
`lastIP` is where it last connected from. `X-Forwarded-For` is honoured ONLY when the
request reaches serve over loopback — where gtmux's own tunnel client connects from; from
any other peer the header is a string the caller chose and the peer address is used
instead. Of the header, only the LAST entry is read: that is the one the tunnel's own proxy
wrote (Cloudflare appends, the self-hosted Caddy replaces), and anything to its left is the
caller's. The same address keys the redeem limiter on `POST /api/enroll`, which is why a
caller must not be able to choose it. A tunnel that does not set it leaves every remote device reading `127.0.0.1`. Both are recorded on the authenticated request
path and flushed to disk by the serve tick, so they survive a restart; available details are also captured on owner-device enrollment. Old entries without details need a new authenticated connection; missing metadata is not reconstructed from the label.

`GET /api/share/config` additionally returns `stale` (omitted when false): the pane grants
were made against a DIFFERENT tmux server, so every request through a share link is being
refused until the owner re-grants. The gates have always enforced it; the field exists so
the owner's surfaces can SAY so rather than showing a scope that no longer applies.

### `POST /api/devices/rename` — edit a paired-device roster label

Master-only; owner-device and guest callers receive 403. This changes the roster label,
not the device's system name. Guest entries cannot be renamed through this endpoint.

```
body: {"id":"<deviceId>","name":"<label>"}
200 {"id":"<deviceId>","name":"<cleaned label>"}
400 {"error":"invalid request"}
403 {"error":"forbidden: paired devices are managed on the Mac"}
404 {"error":"paired device not found"}
405 {"error":"method not allowed"}
503 {"error":"enrollment not configured"}
```

The name removes control characters, trims surrounding whitespace and is bounded to
40 Unicode characters without splitting UTF-8. A blank cleaned name is refused.
The ID, token, scope, enrollment time and connection details are retained. The roster
uses its existing generation-ordered persistence path. `nameIsCustom:true` is additive
in `GET /api/devices` and stored snapshots; consumers display these labels literally,
without legacy OS-suffix cleanup. Reconnects update client details, not the custom label.

### `POST /api/devices/revoke` — revoke a device's token now

Also unregisters any push token bound to that device (`deviceId`), so a revoked
device stops receiving notifications immediately — no separate `/api/push/forget`.

```
body: {"id":"<deviceId>"}
200 {"revoked":true|false}                       // false = no such device
400 {"error":"invalid request"}
405 {"error":"method not allowed"}
503 {"error":"enrollment not configured"}
```

## Sharing (guest links — the SHARE track of pair-share-model)

Every credential carries a SCOPE: the master token and enrolled devices are FULL
(the owner's own surfaces — the PAIR track); a share link is a GUEST. Each guest
link carries its OWN per-pane scope — a **view** allowlist and an **input**
allowlist (input ⊆ view) — plus an optional expiry; an expired link fails auth
(`401`) exactly like a revoked one. Typing additionally requires the host-level
consent switch. All gates are server-side and authoritative.

### `GET /api/share` — the caller's own capability (any scope)

```
200 {"input":true,"all":true,"panes":[],"view_panes":[]}          // full caller
200 {"input":false,"panes":[],"view_panes":["%1","%2"]}           // guest, view-only
200 {"input":true,"panes":["%1"],"view_panes":["%1","%2"]}        // guest, may type %1
```

A guest's reply resolves from ITS OWN link scope. `input` is true only when the
caller can actually type somewhere (consent on AND a non-empty input list). UIs
mirror (never widen) this.

The optional `stale:true` means guest pane grants belong to a previous tmux server.
The capability request still succeeds (`200`), but the guest radar is empty and pane
requests remain forbidden (`403`) until the owner re-grants. The lists describe only
this link's scope, never other links or host management data. Web and mobile clients
retain the flag and explain “Share access has expired. Ask the owner to grant access
again.” They refresh it with roster reads so the message clears after re-granting.
Missing/false `stale` is ordinary access, including an empty roster; `all:true` is
owner access. Neither is an expired share. Token revocation is separately `401`.

### `GET/POST /api/share/config` — the host policy (full: master or owner device)

```
GET  200 {"enabled":false,"panes":[],"view_panes":[]}
POST body: {"enabled":bool?,"panes":[…]?,"view_panes":[…]?}   // partial update
     200 <the updated state>
403 {"error":"forbidden: not shared"}                        // guest caller
```

`enabled` is the consent master switch for ALL guest typing. The pane lists are
the legacy GLOBAL lists, kept with two roles (pair-share-model): the TEMPLATE
copied into links minted without explicit scope, and a BROADCAST — a POST that
changes them also replaces every existing link's per-link lists (the pre-per-link
behavior, preserved for older UIs).

### `POST /api/share/new` — mint a guest link (full: master or owner device)

```
body: {"label":"Alice","view":["%1","%2"]?,"input":["%1"]?,"expiresInSec":86400?}
200 {"token":"<guest-token>","id":"<id>","name":"Alice","code":"4F7K-Q9X2"}
```

Omitted `view`/`input` copy the current template; omitted `expiresInSec` = never
expires. Input is normalized into view (input ⊆ view). `code` (additive) is the link's
short public form, minted with it: the caller builds `<base>#code=<code>`, and the same
code is what a guest types who cannot paste.

### Authorization (owner-remote-admin)

The SHARE-management endpoints (`/api/share/config`, `/api/share/new`,
`/api/share/set`, `/api/share/link`) and `GET /api/devices` are **FULL-only**: the
master token OR an owner device (a paired phone/browser/terminal). A `guest` is
refused (`403`) — so an owner can manage sharing remotely, and a guest cannot list
the roster (this closes a prior unguarded path). `POST /api/devices/revoke` is
SCOPED: a master may revoke any entry; an owner device may revoke ONLY a guest link
(`403 forbidden: paired devices are managed on the Mac` for a paired device); a
guest is refused. Toggling the remote-access door stays a local Mac operation.

### `POST /api/share/set` — edit ONE link's scope (full: master or owner device)

```
body: {"id":"<id>","view":[…]?,"input":[…]?,"expiresInSec":N?,"clearExpiry":true?}
200 {"id":"…","name":"…","viewPanes":[…],"inputPanes":[…],"expiresAt":<epoch|0>}
404 {"error":"unknown share link"}
```

Per-facet replace: an omitted field leaves that facet untouched. Only guest
entries are editable.

`GET /api/devices` additionally carries each guest entry's `viewPanes`,
`inputPanes`, and `expiresAt` (additive; absent on owner devices).

### `GET /api/share/link?id=<id>` — re-hand an existing link (full only)

```
200 {"id":"…","label":"…","token":"<guest-token>","code":"4F7K-Q9X2"}
403 {"error":"forbidden: not shared"}                // a guest caller
404 {"error":"unknown share link"}                   // no such guest link
```

Re-hands a guest link so an owner can send it again after minting (a link is not
view-once). The caller builds `<base>#code=<code>`; `token` is the older long form,
still accepted by every surface. Only guest links resolve; a paired device's token is
never returned.

### `POST /api/share/code` — an existing link's short code (full only)

```
{"id":"a1b2c3d4"}
200 {"id":"a1b2c3d4","code":"4F7K-Q9X2"}
403 {"error":"forbidden: not shared"}                 // a guest caller
404 {"error":"unknown or expired share link"}
```

The same code `GET /api/share/link` returns, on its own. It mints nothing: a link is
created with its code and this reads it back, so the code lasts exactly as long as the
link does and revoking the link ends it. Kept for the app versions that call it; new
callers read the code off the link.

### Share codes

A code is redeemed through `POST /api/enroll` like a pairing code, and CREATES NOTHING:
it hands back the token the link already has, with its panes and its expiry, so a code
can never widen a scope.

Codes are eight Crockford base32 characters (no `I`, `L`, `O`, `U`), grouped for reading
as `4F7K-Q9X2`, and matched without regard to case, dashes or spaces. That length and the
guessing bound are ONE decision: 40 bits is short enough to read out loud only because
`POST /api/enroll` counts FAILED redeems — 10 a minute from one caller, 60 a minute in
total — and answers `429 {"error":"too many attempts; wait a minute"}` past either line.
At 60 a minute an attacker gets about 31.5 million tries a year, which is one chance in
35,000 per year per live link. A successful redeem counts for nothing, so getting it right
after a typo costs the person nothing.

## `GET /api/hq/memory` — the supervisor's memory, as one archive

Owner only. Streams the HQ home (situation board, knowledge base, the operator's
`LOCAL.md`) as `application/gzip`, named by `Content-Disposition`.

No `Content-Length`: the archive is produced as it is written, so a length declared up
front would be a guess, and a client that trusted it could truncate a good backup and
believe it. The body is chunked; a cut stream is detectable as incomplete.

Refused to a guest, like every other `/api/hq/*` surface. A share link is for watching a
pane; this is every project detail the supervisor has written down.

### `GET`/`POST /api/routes` — the Direct routes this Mac can take (OWNER only)

Which Direct route a Mac uses belongs to the Mac, and a PAIRED device is the owner at a
distance: it types into panes and sends work, so choosing the route is the same act from
somewhere else (`openspec/changes/phone-moves-the-route`). A GUEST token is refused on both
methods with 403, and a guest surface never offers it.

```
GET  200 {"routes":[{"id":"sh","name":"上海","en":"Shanghai","zh":"上海",
                     "url":"https://sh.example.dev/p35047","current":true}, …]}
POST {"route":"la"} → 200 {"route":"la"}
```

Each route carries the ADDRESS this Mac has on it, and NO round trip. The round trip that
matters is the one the calling device measures for itself: someone on the other side of the
world is asking what their own connection costs, and the Mac's own figure answers a
different question.

`POST` performs the same move as `gtmux tunnel --server <id>`, so a Mac moves one way
whoever asked. A route this Mac may not use is refused with 409 and nothing changes; a body
with no route is 400; a Mac with no Direct configured answers 503 on both.

After a move, every paired device drops for the seconds the reconnect takes and finds the
Mac again through `GET /api/addresses`.

### Local HQ migration (no HTTP import endpoint)

`hq migrate` is a local CLI used by the Mac menu bar, not a remote owner or shared-page
mutation. Preview/review JSON carries sensitive source content only after explicit opt-in.
Application receipts contain `operation_id`, `stage_id`, `kind` (`knowledge` or `local`),
`imported`, `skipped`, `committed`, and optional `backup` / `error`; a nonzero exit can
still carry `committed:true`. Imported ledger operations retain original metadata and
may carry `migration`, the source archive content SHA-256. Old sequence/session/path
references remain evidence from the source Mac, not references to current local events.

## Standard tunnel control plane — separate from serve

The hosted control plane exposes `POST /provision`, authenticated with `x-gtmux-reg`
(the release's soft registration gate), rather than a serve bearer token. The CLI
sends `{deviceId, name, force?: true, recover?: true}`. Ordinary provisioning returns
`{hostname, url, token}`. A forced repair of an existing Standard registration also
returns `repaired: true` only after ingress and DNS reconciliation succeed.

Repair preserves the registration and hostname and never creates a replacement
tunnel. Missing registration or conflicting foreign DNS returns `409`; failed
provider operations return an error without a repair receipt. An older control plane
may ignore the new request field, so the CLI requires the receipt before replacing
or restarting local services. This response describes configuration repair, not an
end-to-end reachability probe.

For the menu bar's one-action workflow the CLI sends `recover: true` instead of
`force`. A successful response includes `recovered: true`. This first repairs the
registered route in place. The provider checks the registered tunnel and must confirm that
it is missing (`404`) or deleted (`deleted_at`) before a replacement
may be created under the same device ID. Provider/network errors never constitute
that confirmation. New registrations are saved only after a usable connector token
is obtained. The CLI rejects responses without the recovery receipt.

## GET /api/access-history — owner access audit
Owner or paired-device credential only; guest 403, missing/unknown bearer 401. Returns `Cache-Control: no-store`. Optional `limit` (1..200, default 100), `before` (opaque cursor), `actor` (exact actor or full device ID). Read-only, newest first; at most 4 MiB scanned per request.

```json
{"entries":[{"id":"op-id","at":"2026-10-16T10:00:00+08:00","actor":"phone:abcd1234","device_id":"full-device-id","name":"My iPhone","platform":"iOS 26","source_ip":"203.0.113.1","scope":"device","origin":"external","origin_basis":"paired_client","operation":"send","label_en":"Send terminal input","label_zh":"发送终端输入","method":"POST","target":"%21","status":200,"outcome":"ok","duration_ms":4}],"next":"opaque-cursor","partial":true,"retain_days":30,"query":{"origin":"external"}}
```

`entries` is always an array; `next`/`partial` and optional entry metadata may be absent. An empty page with `next` is continuable (ordinary diagnostics may consume the scan budget). Invalid or expired/truncated cursor: 410; unreadable store: 503; invalid limit/actor: 400. Refresh without `before` restarts. Clients must retain existing content on errors and discard stale replies after server switching.

This projection exposes only allowlisted access metadata, never arbitrary diagnostic attributes. Successful repeated reads are sampled over five minutes per verified identity/operation/pane or session; HTTP mutations, failed reads and every HQ archive download (`archive_export`) are individual. `session_id` is additive and optional: only a structured UUID from a home-validated transcript/follow-up request (other ID shapes are omitted), never arbitrary query text. Creation includes its returned `%pane` in `target`. Notification-registration reads use `notification_read`. An archive generation failure has `outcome:failed` even after HTTP 200 headers were committed; before output it returns 500. Archive download supports GET only (other methods: 405). SSE/attach connection boundaries are separate records, not their contents/keystrokes. Unknown bearer access receipts are sampled once per minute per external/local/unknown origin, separately from the global diagnostic warning counter. HTTP success is acceptance, not agent completion. Existing log retention/cap applies. See [design and boundaries](../docs/design/server-access-audit.md).

### Access-history filters and grouping
Optional `device_id` (exact full pairing ID), `operation` (allowlisted key), `outcome` (`ok|refused|failed`) and `group_by=device` apply before pagination. Existing exact `actor` and retention rules remain. Invalid values return 400. `query` echoes the normalized applied filter; new clients must refuse any response (including baseline) from old servers that omit or mismatch it, rather than presenting unfiltered data as filtered.

Every page includes `groups` (from its matching records), `operations:[{value,en,zh}]`, and `query:{origin,actor?,device_id?,operation?,outcome?,group_by?}`. Groups contain `key`, `actor`, optional `device_id/platform/source_ip`, `name`, `scope`, `origin`, `count/accepted/refused/failed`, `first_at/last_at`. Counters are recorded activity, not total requests. Groups use the full device ID, else recorded actor; names/IP never identify a group. Latest metadata follows the most recent matching record.

Log mode retains `entries`; grouped mode returns `entries:[]` and bounded group counters. Each call still scans at most 4 MiB and returns at most `limit` distinct groups (default 100, max 200). `next` means the summary is incomplete; clients sum nonoverlapping pages by key, preserve latest metadata and guard late replies after filter/server changes. A cursor from a different origin/device/actor/operation/outcome/view returns 410. Legacy cursors without the origin-bound filter key return 410 and require refresh. Grouping creates no new persistent store and does not reconstruct omitted history.


Access history defaults to `origin=external`; explicit `external|local|unknown|all` is supported for diagnostics. `query.origin` is always echoed. Filtering occurs before entries, groups and page limits. Every entry has `origin` and bounded `origin_basis`; each group has `origin`. UI clients require external origin on all returned entries/groups. Under `all`, a group spanning origins reports unknown. A verified paired/shared-link identity remains external over loopback transport; otherwise existing trusted peer/forwarding evidence determines external access. Loopback master scope alone is ambiguous. Recognized local-tool master requests without forwarding hints are local. Unresolved and historical records without positive device/non-loopback evidence remain unknown. No history is rewritten. See the design for evidence and privacy limits.

### DeepSeek Harness terminal evidence

A verified DSH terminal attachment uses the existing `dsh` agent identity and pane
routes; all send scope, consent and draft checks still apply. Web conversations
remain external and read-only. Native input acceptance proves queued input, not
model execution or task completion.

Lifecycle records may additionally carry `message_id` (stable public-message key),
`message_seq` (source sequence; gaps include filtered private/tool records), and
`message_role` (`user` or `assistant`). `ConversationMessage` carries a short public
summary for verified foreground intervals; `ConversationGap` reports unavailable or
changed source coverage. No HTTP route marks messages reviewed. Local
`transcript --messages --review-through` is an explicit declaration, independent of
HQ event-stream consumption. Existing transcript HTTP response shapes are unchanged.

## Conversation documents

Owner/full-scope only; both endpoints require bearer authentication and reject guests
before lookup. Resolve snapshots only verified public conversation links on an explicit owner/full-scope
click; unknown paths never grant arbitrary file access. Explicitly published copies remain supported.

- `POST /api/artifacts/resolve`: JSON `{reference,session_id,home_id?,parent_id?}`, bounded
  to 8192 bytes, one object and no unknown fields. Reference is a `gtmux-file:` +
  32 lowercase hex ID, a registered source path, or a local destination verified against
  public Markdown links in the requested conversation. Session/home identity must match.
  With `parent_id` (32 lowercase hex), resolve only destinations declared by the verified
  Markdown parent (or actual `img src`/`img,source srcset` image reference in an HTML parent) and contained in its directory tree; no transcript inference or root
  request can substitute for that parent. Relative chat links need a verified cwd.
  The server snapshots a verified source internally; fixed IDs remain immutable and
  source-path opens refresh current bytes. Removed versions are not automatically recreated. Returns `{id,name,kind,media_type,bytes,sha256,created_at,
  session_id,home_id?,source,sequence}`. `created_at` is Unix seconds; `sequence`
  orders registry revisions. Kinds: html, markdown, text, pdf, image.
- `GET /api/artifacts/content?id=ID&session_id=SESSION&home_id=HOME`: verified
  immutable bytes, HTTP range support, always `application/octet-stream` plus
  attachment, `nosniff`, `no-store`, sandbox CSP, SHA-256 header and ETag. Limits:
  30 MiB each, 512 copies / 512 MiB server total (automatic conversation-link copies
  evict superseded or recreatable cache entries at capacity; explicit `artifact add`
  copies stay pinned).

Errors: 400 invalid request, 401/403 no permission, 404 absent/wrong-identity/revoked
copy (`code:document_unpublished` on resolve), 503 capability unavailable, 507 preview
storage exhausted by non-evictable copies (`code:document_storage_full` on resolve). Old servers
may have a generic route 404. No response exposes whether another conversation has the
file. Removal cannot recall a copy already downloaded. Clients must not forward bearer
headers across redirects or into document content, must validate metadata/size/digest,
and must isolate HTML from app credentials, bridges and external navigation. HTML must
open with file scripts disabled and external resource loads blocked. Running scripts
requires explicit per-file native consent; interactive scripts must not be represented
as universally network-isolated (for example, WebRTC may use non-HTTP networking).
See [native preview design](../docs/design/conversation-documents.md).

## Localhost web preview

Owner/full-scope only; guest share links receive 403. Enables isolated native mobile WebViews to preview local HTTP dev servers running on the paired host over LAN or tunnel without exposing gtmux Bearer credentials.

- `POST /api/preview/sessions`: JSON `{"url":"http://127.0.0.1:<port>/path"}` (bounded to 4096 bytes). Requires `http://`, no userinfo, literal loopback host (`127.0.0.1`, `localhost`, or `[::1]`), and an explicit port (`1..65535`) that is not `gtmux serve`'s own listening port. Probes local TCP reachability (502 `code:"unreachable"` if closed) and returns `{id, target, path, entry_url, expires_at}`. Sessions are bounded (32 active, 30m idle TTL) and bound to the creating enrolled device so device revocation immediately invalidates them.
- `DELETE /api/preview/sessions?id=ID`: Owner-only immediate session revocation.
- `GET /_gtmux/preview/enter/<token>`: Single-use entry token (30s TTL) that sets `Cookie: gtmux_preview=<id>; Path=/; HttpOnly; SameSite=Lax` (plus `Secure` over HTTPS) and returns `302 Found` to the target path. Reused/expired tokens return `410 Gone`.
- Subsequent requests carrying a valid `gtmux_preview` cookie (and no valid gtmux `Authorization: Bearer` header) are reverse-proxied — including root-relative assets, cookies (with `gtmux_preview` stripped), `Host`/`Origin`/`Location` rewriting, and WebSocket upgrades (HMR) — to the bound loopback port. Expired or revoked preview cookies return `410 Gone` (`X-Gtmux-Preview-Status: expired`) and clear the cookie rather than falling through to gtmux's Web UI. See [In-app conversation previews](../docs/guides/in-app-previews.md).

### GET /api/hq/workspace

Owner/master or full paired device only; guests receive 403. Read-only, `Cache-Control: no-store`.
With no query, returns schema 1 with `schema`, `revision`, `matters` and `overview` from the stored projection shared with `gtmux hq workspace list --overview --json` (explicit matters plus the core's `needs_input`, `human_input`, `awaiting_hq`, `following`, `on_hold`, `recent`, active `proposals`, and `decisions` collections). `overview.decisions` summarizes the unified two-tier Decisions inbox as `{"blocking_count": <int>, "suggestions_count": <int>, "total_count": <int>}`, where `blocking_count == len(human_input)`, `suggestions_count == len(proposals)`, and `total_count == blocking_count + suggestions_count`. Assessment bodies stay in selected detail. The remote overview does not scan the roster or historical transcript sources. `?matter=ID[&before=SEQ]` returns the same matter detail as `workspace show`, with at most 60 saved messages and its `message_earlier_available` / `earlier_before` cursor. A page replaces the previous page; clients need not retain unbounded history. Reads never drain delivery queues, acknowledge event watermarks, follow participants or write records. No global/activity/participant or mutation HTTP surface is added.

Missing matter: 404; invalid scope/cursor: 400; unsupported method: 405; server without the adapter: 501. A client may retain its legacy HQ page on a list 404/501. Other failures are unread answers, not an empty workspace. Responses are limited to 8 MiB; failures do not expose local source paths. Identity remains agent + home + session; pane is only a display hint.

The additive core projection keeps checked `assessment`, `latest_receipt`, `next_responsibility` and deterministic `briefing` separate on overview items and under selected detail `projection`. Responsibility includes a stable follow-up ID, current state/reason, optional receipt/check references, `closure_audit` (flagged on holds extended `>= 2` times or `>= 7d`), and condition-driven `GoalHold` fields (`trigger_kind`: `on_pane_done | on_pr_ci | on_user_return | on_resource_ok`, `trigger_target`, `triggered_at`, `trigger_evidence`). `briefing` adds `health` (`active | quiet | stale | needs-input | held | terminal`), `stale`, `last_activity_at` (never fabricated), `idle_seconds`, exact live execution session counts (`active_session_count`, `working_session_count`, `waiting_session_count`, `live_sessions_known`), `human_action_needed`, `summary` / `summary_kind` / `summary_at`, and `next_step`. Matter detail messages may additionally carry `decision_status` (`active | answered | withdrawn | superseded`), `resolved_by`, and `resolved_at` computed across the complete store. A real unanswered question remains `waiting-user`; receipt text cannot replace it. Older consumers may ignore these fields. These reads never create obligations or drive actions; the local reconciliation pass owns persistent goal debt.

Transcript turns may additionally carry `record_id`, an opaque, session-scoped source-position identifier. Readers prefer it to prompt/time occurrence counts so repeated prompts and clockless records remain distinct through tail reads, streaming and history expansion. It is not an input target or authority to read files. Older servers may omit it; readers retain the legacy time identity and use recorded content for clockless fallback.

#### Earlier transcript pages

`GET /api/transcript?id=%N&before=CURSOR&context=1` and owner/full-scope `GET /api/session/transcript?session_id=SID&home_id=HOME&before=CURSOR&context=1` accept the opaque `history_before` value on the oldest returned turn. The response remains an oldest-first turn array. Additive turn fields: `turn_ordinal` (one-based canonical position within that source session), `history_before` (present on the first returned turn when earlier source turns exist). A successful page has `X-Gtmux-History-Page: 1` and `Cache-Control: no-store`. It contains at most 50 preceding turns, further limited by the ordinary transcript byte budget. This is independent of `earlier`, which stitches prior HQ sessions.

The existing pane/home authorization and guest context removal apply to every page. A cursor is a read position, not permission. Changed/replaced anchors return 409; an exceeded history-read deadline returns 408. A server without paging support returns 501. Clients must require the page header rather than treat an older server's ignored query as an earlier page. Appended records do not change an existing anchor. Numbering restarts only at an actual source-session boundary; pre-pagination clients continue to decode the unchanged array shape.

#### Relay and control-plane request budgets

Relay `POST /push` and the tunnel Worker's incoming `/direct/redeem`, `/direct/servers` and `/direct/move` JSON bodies are limited to 65,536 bytes before parsing. The deployed Standard coordinator retains its stricter 4,096-byte limit on `/provision` and `/standard/recover`; its internal provisioning handler also uses the bounded reader. Actual streamed bytes are counted; absent or misleading `Content-Length` cannot bypass this limit. Oversized input returns 413; malformed JSON, multiple JSON values, non-object roots and invalid known field types return 400. `/direct/servers` alone permits an empty body as a public server-list request. Existing endpoint authentication stays ahead of parsing. Relay `/push` requires a configured relay token (503 when missing); `/health` stays available. Provider responses retain their existing status/error format. No pairing, audience, region or APNs environment changes are implied.

### Pane history observation state

Owner reads of `/api/transcript` may explicitly include `observation=1`. Only after ordinary association fails, verified historical evidence may provide bounded read-only history. `X-Gtmux-Conversation-State` identifies `last-known`, `recovered` or `verified`, including on 304 responses. This never changes pane input/restore authority. Guest reads cannot use the fallback and guest roster projections omit `observed_conversation`. Ordinary API defaults, recent-window opt-in and history cursor bounds remain unchanged.

## Owner restore jobs

`GET /api/restore` returns `{plan, job?}`; `GET /api/restore/job?id=...` reads one receipt. Both are read-only with respect to restoring sessions. Guest/share tokens receive 403 even with input grants. Unavailable callbacks return 501; unknown topology/storage returns 503, never an empty-success projection.

A confirmed session closure is excluded from the plan when it matches the live tmux
server and the saved archive revision. A closed session is not restored as part of
a different session's accepted plan.

`plan` has `revision` (SHA256), `server_time`/`saved_at` (Unix seconds), `resume_mode` (`auto|type|off`), and `sessions[]` with `name, windows, panes, agents, resumable, state:"missing"`. This is the missing-only projection; live detached sessions are not missing. Paths, saved shell commands, transcript goals and native thread IDs are omitted. The revision covers full private producer inputs, including saved bytes and relevant resume records.

`POST /api/restore` accepts only `{request_id,revision}` in at most 1024 bytes. The ID is `<server_time>-<16..64 ASCII letters/digits/hyphens>`. A new ID must be within 24h of server time (at most 60s future skew). Persist before dispatch; repeated identical IDs return the original job, including failed/interrupted jobs, without relaunch. A changed revision on the same ID is 409 `request_changed`. A stale preview is 409 `plan_changed`; another active job is 409 `restore_busy`. Storage/launch failure is not evidence of a successful restoration. No request accepts a command, path, arbitrary session name, home or worker options. HTTP 202 means the durable job was reserved/observed, not that sessions started.

Jobs include `id, revision, created_at, updated_at, phase, code?, sessions[], agents?[]`. Phases are `queued|preparing|layout|agents|completed|partial|failed|interrupted`. Session states distinguish `missing|restored`; agent receipts retain `confirmed|pending|prefilled` and explicit skipped/failed reasons. Agent rows have `loc, pane, state` and optional `issue_state`, which preserves the original `pending|unknown|send-failed` delivery fact when `state` advances to `startup-timeout` or cancellation. Clients show both uncertainty and timeout; absence of the optional field remains compatible with older receipts. This is a result receipt, not input authority. `completed` is a completed worker with available sessions, not a device/UI acceptance claim. When observation expires without fresh matching identity, the agent state is `startup-timeout` and the job is partial. A successful initial send remains recorded as `issue_state: pending`.

A detached worker owns a once-only claim and the shared process-owned CLI/menu/remote execution lease. HTTP disconnect never cancels or retries it. Dead workers become interrupted on a later read after a 60s startup grace; no automatic reclaim/launch. Worker process budget 30 min. Keep up to 128 receipts, at least 48h for terminal receipts; unexpired receipts are not evicted to admit another job. Expired NEW IDs are refused, so removal of old receipts cannot replay them. Plans/results cap 256 sessions / 2048 agent rows, private receipt database 4 MiB; capacity/IO failure refuses rather than dropping unknown work. The App stores its ID before POST and reads it on reopening.

This API does not bypass saved-agent evidence, same-home/strict frontend admission, current shell/identity checks or pending command confirmation. Native startup HTTP 403 is not a session-count quota signal. Hard identity failures do not get an alternate input channel.

## Pane commands and skills

- `GET /api/pane/commands?id=%N`: gated by pane read scope (`mayReachPane`; share guests receive 403 on unshared panes). Returns `{agent, cwd, skill_prefix, commands[], skills[]}` discovered for the pane's normalized agent and working directory. `commands` separates built-in controls (`kind:"control"`, e.g. `clear` mapped to `/clear` or `/new`, `compact`, and `exit` with `requires_confirm:true`), built-in agent TUI commands (`kind:"tui"`, with `interactive_tui:true` set only on interactive terminal pickers such as `/model`, `/models`, `/resume`, `/rewind`, `/permissions`, `/approvals`, and `/sessions`), and workspace/user custom commands (`kind:"custom"`). `skills` lists `SKILL.md` bundles with project-over-user precedence, language-agnostic `slug`, `description`, `argument_hint`, `source`, and `disable_model_invocation`.
- `POST /api/command`: gated by pane input scope (`mayInputPane`; share guests receive 403 on unshared panes). Accepts `{id, kind, action?, slash?, arguments?, skills?, prompt?, send_id?}` (bounded to 64 KiB) and returns the same post-send receipt + refreshed screen snapshot as `POST /api/send`. Control/TUI/custom commands execute via keystroke passthrough (`send-keys -l` + `Enter`, guarded by `dispatch.BoxEmpty`) rather than native user-prompt wrappers or bracketed paste. `kind:"skill"` formats selected slugs using `$slug` for Codex and `/slug` for other agents.
- `POST /api/send` accepts an optional `mode` field (`"chat" | "terminal" | "command"`). In `"terminal"` or `"command"` mode, single-line slash inputs (`/cmd …`) route through the keystroke command executor; in default `"chat"` mode, bare single-line control commands (`/exit`, `/clear`, `/new`, `/compact`) route as commands while prose or multi-line messages remain ordinary chat prompts.

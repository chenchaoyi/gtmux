# Agent Radar Specification

## Purpose

Report coding agents inside tmux and hook-sensed native sessions, including
their status and location. Tmux rows carry the pane id used to jump; native
rows have no focusable tmux locator. User-watched plain panes also appear,
without an agent status. The CLI, menu-bar app, and mobile app consume this
shared radar.

## Requirements

### Requirement: Detect agents inside tmux

The system SHALL detect coding-agent processes running inside tmux panes, and
SHALL NOT report a leftover agent title left on a pane that has returned to a
plain shell (a stale title is not a live agent).

A title spinner is no exception. It is the last frame the title was given: an agent that
exits leaves it behind, and a restore can bring it back. When a pane's foreground command
is a shell, the pane SHALL be reported only if its process tree shows an agent running
beneath that shell (as one launched by a non-interactive `sh -c` with a compound command
does); it then keeps the status its title gives. A process table that cannot be read shows
no agent, so it SHALL NOT make such a pane an agent.

#### Scenario: Live agent in a pane

- **WHEN** a tmux pane's foreground command is a known agent, or its process
  subtree invokes one (e.g. `node …/bin/codex` whose pane command is `node`)
- **THEN** the pane is reported as an agent with its display name resolved

#### Scenario: Stale title over a shell

- **WHEN** a pane shows a leftover agent title but no agent process is running
  (e.g. a resurrect-restored pane whose agent was never relaunched)
- **THEN** the pane is NOT reported as an agent

#### Scenario: A spinner title over a shell

- **WHEN** a pane's title leads with a spinner glyph, its foreground command is a shell
  (`bash`, `zsh`, a login `-zsh`, …), and no agent runs in its process tree, or the process
  table cannot be read
- **THEN** the pane is NOT reported as an agent; an agent named only in a shell's `-c`
  command string is text, not a running process, and does not count

#### Scenario: An agent beneath a shell keeps its spinner

- **WHEN** a pane's title leads with a spinner glyph, its foreground command is a shell, and
  an agent runs beneath that shell in the pane's process tree
- **THEN** the pane is reported as that agent, `working`

#### Scenario: A window shared across sessions yields one row

- **WHEN** a tmux window is shared across sessions (a session group or linked window),
  so `list-panes -a` lists the same pane once per session
- **THEN** the pane is reported as a SINGLE row, deduplicated by `pane_id` — not once
  per session (which showed the same session twice on every consuming surface)

### Requirement: Classify agent status

The system SHALL classify each detected agent as `working`, `waiting`, `idle`,
or `running`, where `waiting` means blocked on the user (permission, a plan
decision, or a question).

`working` is decided from the AGENT's own hooks first, exactly as `waiting` is: the
hook records that a turn began and has not ended, which is the fact. Screen signals — a
title spinner, a changing pane — remain the fallback for panes that report no hooks.

This ordering is not a preference. Claude animated its pane title with a braille spinner
while it worked and showed a ready glyph when idle, and 2.1.237 stopped animating it: a
pane working flat out showed the same glyph as an idle one, and every Claude pane in a
fleet read `idle` indefinitely while the marker that knew better sat unread. A signal
owned by an agent can stop meaning what it meant; the hook is gtmux's own record.

The rule SHALL be agent-agnostic — it reads the marker, never the agent's name — so
every hook-equipped agent (Claude, Codex, Cursor, opencode, …) is covered by the same
mechanism, and an agent with no hooks is unaffected.

#### Scenario: Working because the hook says a turn is running

- **WHEN** a pane has a turn marker written by its agent's hook and the pane has not
  fallen silent
- **THEN** the agent's status is `working`, whatever its title shows

#### Scenario: A turn marker that the pane's own silence contradicts

- **WHEN** a turn marker exists but the pane has stopped painting for well past the
  grace (the end-of-turn hook never arrived)
- **THEN** the marker is no longer believed and the screen signals decide

#### Scenario: Working via title spinner

- **WHEN** a pane reports no hooks and its title leads with an animating braille
  spinner glyph, and the pane is an agent (its foreground is not a shell, or an agent
  runs beneath the shell)
- **THEN** the agent's status is `working`

#### Scenario: Working for a spinner-less agent

- **WHEN** an agent sets no title spinner (e.g. Codex) and its pane's visible
  content keeps changing between polls
- **THEN** the agent's status is `working`; if the content is static at a prompt,
  it is `idle`

#### Scenario: Waiting on the user

- **WHEN** a waiting marker exists for the pane (written by the notification
  hook) and the agent is not currently working
- **THEN** the agent's status is `waiting` and sorts to the top

#### Scenario: Stale Codex activity does not outvote an idle terminal

- **WHEN** an old named active marker predates a nonfuture finished observation,
  the frontend cannot be verified, and the current Codex composer is ready with no
  work, queued input, approval or observed process work
- **THEN** the core SHALL display idle without changing lifecycle markers,
  publishing completion proof or marking the pane latest-completed
- **AND** a fresh start, real work, approval, missing/older/future finished evidence
  or a verified frontend SHALL retain its existing conservative handling

#### Scenario: Current Codex duration has an obsolete start

- **WHEN** current work is visible but the active timestamp predates a finished observation
- **THEN** a recognized current Working footer MAY provide the display duration
- **AND** an unknown duration SHALL use zero `since` and `since_uncertain:true`,
  with no window-activity fallback across Mac, mobile and browser
- **AND** this display clock SHALL NOT create a lifecycle start or completion

#### Scenario: Repeated state readers preserve observed CPU activity

- **WHEN** readers sample a pane more than once in the same wall-clock second
- **THEN** already observed recent CPU activity SHALL be retained without
  division by zero or extending its existing expiry
- **AND** missing/stale evidence, a backward clock or a reset counter SHALL NOT
  grant new activity; comparisons SHALL respect the persisted counter precision

#### Scenario: Codex maintenance does not refresh idle completion time

- **WHEN** an idle Codex rollout receives settings, usage or other non-conversation
  records without a new user/assistant message or turn boundary
- **THEN** those records and nested or malformed timestamps do not advance its
  conversation activity time or promote it above more recently completed panes
- **AND** after a lifecycle event clears the finished marker, the fallback uses
  supported activity from that pane's bound rollout, not its file modification time
- **AND** when an existing marker disagrees with a terminal boundary in the same
  configured home/session/cwd, and no newer message, turn or pending marker contradicts
  it, the cached idle time is corrected without updating latest-completed or emitting
  a new completion event
- **AND** if the bound rollout's bounded tail has no supported activity and there is
  no prior marker, its idle start remains unknown instead of using a fresh window repaint

#### Scenario: Display timestamps do not become completion authority

- **WHEN** the radar writes or repairs a per-pane idle-time cache
- **THEN** that timestamp alone cannot confirm a finished turn for notifications
- **AND** only a versioned hook completion payload or an explicit matching native/transcript turn boundary supplies completion evidence
- **AND** legacy empty markers remain display-only until new lifecycle evidence arrives
- **AND** native terminal Stop evidence is admitted independently of generic per-pane marker caches
- **AND** surfaces omit an unknown idle duration rather than substituting window activity

#### Scenario: A prose list does not imply waiting

- **WHEN** a pane has NO hook waiting marker but its visible content contains a
  numbered list (e.g. a `1. … 2. …` list in the agent's own message)
- **THEN** the agent's status is NOT `waiting` — prose is not an approval menu;
  only a strict live Codex choice menu may recover a missing hook owner

### Requirement: Stable JSON contract

The system SHALL expose the radar as `gtmux agents --json`: a byte-identical,
stable-shaped array consumed by all surfaces. Fields and their meaning are a
contract (see `internal/radar/agents.go` `agentJSON`). Rows MAY carry an additive,
optional `role` field — currently the only value is `"supervisor"`, marking a
supervisor (中控) session. A matching `@gtmux_hq_home` pane stamp takes precedence;
matching the pane cwd to the supervisor home is a fallback only when no matching
stamp is present. The field is absent for normal agents so existing consumers
are unaffected.

#### Scenario: Structured output

- **WHEN** a consumer runs `gtmux agents --json`
- **THEN** it receives a JSON array where each item carries at least `pane_id`,
  `session`, `window`, `pane`, `loc`, `agent`, `status`, `task`, `latest`,
  `activity`, `source`, and optional
  `icon`/`since`/`activity_at`/`error`/`error_text`/`bg`/`bg_count`/`bg_text`/`role`
- **AND** an empty array only when there are no tmux agent panes, live
  `source:"native"` sessions, or live user-watched plain panes. `GatherAgents`
  appends native and watched rows after the agent scan; native rows can appear
  without a tmux server, and watched rows carry `watched:true` and `status:""`.

#### Scenario: Supervisor row carries role

- **WHEN** a supervisor session (see `supervisor-agent`) is live
- **THEN** its row includes `role:"supervisor"` and all other rows omit `role`

### Requirement: Agent-agnostic profiles

The system SHALL identify agents by configurable profiles (command names + a
display label + optional idle glyph + icon), with built-ins for common agents
and user overrides via `~/.config/gtmux/agents.json`.

#### Scenario: User override wins

- **WHEN** `~/.config/gtmux/agents.json` defines a profile whose name matches a
  built-in
- **THEN** the user entry takes precedence

### Requirement: Radar includes non-tmux (native) sessions
The `gtmux agents --json` payload SHALL, in addition to tmux panes, include agent sessions sensed outside tmux as rows with `source: "native"`. The addition SHALL be backward compatible: existing consumers that ignore `source` (or treat unknown sources as non-focusable) MUST continue to work, and native rows MUST NOT carry a tmux-only focusable locator.

#### Scenario: Native rows carry source and no locator
- **WHEN** a client requests `agents --json` and native sessions exist
- **THEN** each native session SHALL be a row with `source: "native"`, agent/project/state/idle-time populated, and no focusable tmux locator

#### Scenario: Backward compatibility for tmux-only clients
- **WHEN** an older client reads `agents --json` containing native rows
- **THEN** the tmux rows SHALL be unchanged in shape and the client SHALL be able to skip native rows via the `source` field without error

### Requirement: Native Codex rows use saved conversation titles

For a Codex session sensed outside tmux, the radar SHALL put its saved
`thread_name` from Codex's session index into the existing `task` field only when
the index entry's ID equals that native session's ID. The latest entry for an ID
SHALL win. If the title is missing, empty, or unreadable, `task` SHALL remain empty
so clients retain their project/terminal fallback. The radar MUST NOT use a
conversation prompt as a substitute title, and title lookup MUST NOT change the
native row's state, identity, or eligibility to move into tmux.

#### Scenario: Renamed native Codex session

- **WHEN** Codex's index has multiple title entries for the same live native session
- **THEN** that row's `task` contains the last saved title, and no other row inherits it

#### Scenario: No saved title

- **WHEN** the index is absent or has no nonempty title for a native session
- **THEN** the row's `task` is empty and clients use their existing fallback label

### Requirement: Native rows are not focus/jump targets
The radar SHALL mark native rows as neither focusable nor send-able, so surfaces do not offer jump-to-terminal or reply on them.

#### Scenario: Focus is refused for a native session
- **WHEN** a focus/jump is attempted against a native session's identity
- **THEN** the system SHALL NOT attempt a terminal jump (there is no tmux/terminal locator for it)

### Requirement: Mark idle sessions that ended on an error

The system SHALL distinguish an `idle` agent whose last turn ended on an API/tool
error from one that completed successfully, by reading the agent's transcript. An
errored idle session SHALL carry an `error` flag (and a short `error_text` summary)
so surfaces can mark HOW it ended. This is a modifier on the `idle` state — NOT a
new status — and MUST NOT be encoded with the `waiting`/needs-you color (red).

#### Scenario: Session ended on an API error

- **WHEN** an agent is `idle` and the last message of its Claude Code transcript is
  an assistant entry flagged `isApiErrorMessage: true` (e.g. `Unable to connect to
  API`, `response exceeded the … token maximum`, `Internal server error`)
- **THEN** the agent's row carries `error: true` and an `error_text` summary of the
  failure
- **AND** its status remains `idle`

#### Scenario: Transient mid-turn errors that recovered

- **WHEN** an agent's transcript contains `isApiErrorMessage` entries from earlier
  retries but its LAST message is a normal assistant/user entry (the turn recovered
  or continued)
- **THEN** the agent's row does NOT carry `error` (it completed normally)

#### Scenario: Non-idle or non-Claude agents

- **WHEN** an agent is `working`/`waiting`, or its transcript is unavailable/not a
  Claude Code log
- **THEN** the agent's row does NOT carry `error` (the flag only annotates idle
  sessions whose end can be read)

### Requirement: Mark idle sessions with background work still running

The system SHALL surface in-flight background work via additive `bg`, `bg_count`, and `bg_text` fields without altering primary status or using `waiting` red. On `idle` panes, radar reads `Stop` hook markers (`background_tasks` or Antigravity `fullyIdle`) and reconciles live Antigravity TUI footers. On `working` or `waiting` panes, radar SHALL also attach live background-work signals (such as Antigravity's `N task(s) · /tasks` footer and running banner) without clearing markers during an active turn.

#### Scenario: Turn ends with a background shell still running

- **WHEN** a Claude Code agent is `idle` and its `Stop` hook payload's `background_tasks` array holds at least one running/pending item (e.g. `npm run dev`)
- **THEN** the agent's row carries `bg: true`, `bg_count` equal to the number of in-flight items, and a `bg_text` summary of the work
- **AND** its status remains `idle`

#### Scenario: Turn ends with no background work

- **WHEN** a Claude Code agent is `idle` and its `Stop` payload's `background_tasks` array is empty (or absent)
- **THEN** the agent's row does NOT carry `bg` (the session is truly done)
- **AND** any previously recorded background-work marker for that pane is cleared

#### Scenario: Background work finishes on a later turn

- **WHEN** a pane previously marked `bg: true` produces a subsequent `Stop` payload whose `background_tasks` is empty
- **THEN** the pane's background-work marker is cleared and its row no longer carries `bg`

#### Scenario: Active turn with live background work

- **WHEN** an Antigravity agent is `working` (showing `esc to cancel`) or `waiting` while its TUI displays `N task(s) · /tasks` and a running task banner
- **THEN** the agent's row carries `bg: true`, `bg_count` equal to `N`, and `bg_text` extracted from the running banner
- **AND** its primary `status` remains `working` or `waiting`

#### Scenario: Non-idle or signal-less agents

- **WHEN** an agent is `working` or `waiting` with no live background-task signal and no on-disk background marker, or it exposes no background-work signal at turn end
- **THEN** the agent's row does NOT carry `bg`

#### Scenario: Surfaces render the modifier without red

- **WHEN** any surface (CLI, menu-bar, mobile, Web) renders a row or conversation indicator carrying `bg`
- **THEN** it shows a "background running" modifier (e.g. `⧗`) in an amber/neutral tone while preserving the session's primary status
- **AND** it MUST NOT use `waiting` red for the modifier

### Requirement: Radar marks an input-locked (copy-mode) pane

The `gtmux agents --json` contract SHALL carry an additive, optional `in_mode`
boolean: true when the tmux pane is currently in copy-mode / view-mode (the user
scrolled the scrollback), where typed input — manual or programmatic — is swallowed
as mode-navigation until the pane exits the mode. The field SHALL be absent
(omitempty) for panes not in a mode and for non-tmux (`source:"native"`) rows, so
existing consumers are unaffected. It lets a surface show WHICH pane is input-locked;
`gtmux send`/`spawn` themselves auto-exit the mode before delivering.

#### Scenario: An input-locked pane is flagged

- **WHEN** a tmux agent pane is in copy/view-mode and a consumer runs
  `gtmux agents --json`
- **THEN** that pane's row carries `in_mode:true`
- **AND** rows for panes not in a mode omit `in_mode`

### Requirement: A pre-turn startup gate or an unsubmitted dispatch draft reads as waiting

The radar SHALL treat two SCREEN states as `waiting` (needs-you) even though no hook
marker exists — a NARROW, explicit exception to "waiting is never inferred from screen
output", because these states BLOCK before any turn runs and fire no hook, so leaving
them `idle` would let them be reported as `done`:

- a session STARTUP/PERMISSION gate (e.g. Claude's "Do you trust the files in this
  folder?" confirmation, or another agent's equivalent), detected per-agent; and
- a STRUCTURED, non-empty input draft on a pane that is a TRACKED dispatch (the agent's
  goal was pasted but never submitted).

BOTH states SHALL be judged from a COLOR-aware capture that EXCLUDES text the agent
renders FAINT (SGR 2) — its suggested-next-command ghost / placeholder, which needs a key
to accept and is therefore neither user input nor a question being asked. Only
normal-brightness content SHALL count, as a draft or as a gate.

A REOPENED-SESSION menu — the resume picker and its kin — SHALL be recognized, per-agent
through the same registry the gate check uses, and SHALL be classified as NEITHER. It is
not a draft: it is a numbered menu the agent PAINTED, and the draft detector, asked
whether the composer holds unsubmitted text, reads painted chrome as typed input (this
produced a `stuck before running — draft` alarm on 2026-08-18 about a session nothing had
been dispatched to — the third time in two weeks agent chrome has been misread as user
input). It is equally not a gate: a reopened session parked at its resume menu is not
blocked work, and calling it one recreates the "waiting forever" false positive the
picker exclusion exists to prevent. Picker recognition SHALL carry the same BOTTOM-REGION
and FAINT narrowings as gate recognition, so a pane merely quoting the menu's wording is
not sitting at one.

The exception SHALL be scoped to a dispatch that has NOT yet had its goal land. "Blocked
before any turn runs" is a claim about the DISPATCH, and the ledger already answers it: a
dispatch whose goal landed was accepted by the agent, so it is neither at a launch gate
nor holding that goal unsent. A dispatch that is delivered (or queued) SHALL NOT be
screen-classified at all. Neither SHALL a dispatch record so old that the pane id it
names has outlived it — see the session-restore capability's pane-record reconciliation.

A startup gate SHALL be recognized only in the BOTTOM REGION of the capture — chrome the
agent is currently DRAWING. A capture spans ~200 lines of scrollback, so a gate phrase
that merely APPEARS in it (a pane quoting or diffing the phrase) SHALL NOT read as a gate.

Other waiting (tool-permission / plan / question) SHALL remain hook-driven and SHALL
NOT be inferred from arbitrary screen text. The strict live Codex approval-menu recovery
specified under "A ready Codex composer clears an obsolete waiting marker" is a separate,
narrow exception. This pre-turn classification SHALL be pure (it MUST NOT write any
marker from the read path); the reclassified status carries a kind (`startup` / `draft`).

#### Scenario: A worker stuck at the trust gate reads as waiting

- **WHEN** a dispatched worker sits at its startup/trust gate (no hook has fired) and
  the radar would otherwise classify it `idle`
- **THEN** the radar reports it `waiting` (kind `startup`), so `gtmux tasks` / the digest
  never show it `done`

#### Scenario: A tracked dispatch with an unsubmitted draft reads as waiting

- **WHEN** a TRACKED dispatch pane holds a structured, non-empty input draft (the goal
  was pasted but the Enter was swallowed)
- **THEN** the radar reports it `waiting` (kind `draft`), not `idle`/`done`

#### Scenario: A reopened-session menu is neither a draft nor a gate

- **WHEN** a tracked dispatch pane shows the agent's resume picker
- **THEN** the radar reads no draft and no gate — the menu is chrome the agent painted,
  and a session parked at it is not blocked work

#### Scenario: Menu wording in scrollback still leaves a real draft readable

- **WHEN** a pane's scrollback quotes the resume picker's wording while its composer
  holds a genuine unsubmitted draft
- **THEN** the radar still reports the draft — only the bottom region can be a menu

#### Scenario: A dim suggested-next-command is not a draft

- **WHEN** a tracked dispatch pane's composer shows only the agent's faint
  suggested-next-command ghost text (SGR 2), with no real user input
- **THEN** the radar does NOT read a draft and does NOT reclassify the pane as
  `waiting` — the ghost suggestion is excluded from draft detection

#### Scenario: A gate phrase the pane is QUOTING is not a gate

- **WHEN** a pane's scrollback contains a startup-gate phrase as CONTENT (a worker
  reading, diffing or discussing it) while the pane itself shows an ordinary composer
- **THEN** the radar does NOT read a startup gate — only the bottom region, where the
  agent draws its own chrome, is considered

#### Scenario: A dispatch that already ran is never screen-classified

- **WHEN** a tracked dispatch whose goal has LANDED is idle
- **THEN** the radar does NOT apply the stuck-before-running exception to it at all —
  neither `startup` nor `draft` — because a landed goal proves the pane is past both

#### Scenario: A normal idle pane is unaffected

- **WHEN** a pane is idle with an EMPTY input box, or holds a draft but is NOT a tracked
  dispatch (a human mid-compose)
- **THEN** it stays `idle` — the exception is scoped to startup gates + tracked-dispatch
  drafts only

### Requirement: The radar admits only agents and opt-in watched panes

The agent radar SHALL list coding-agent panes automatically and SHALL NOT
automatically list any non-agent pane. The ONLY non-agent rows permitted on the radar
are panes a user has explicitly promoted via "watch this pane"; such a row SHALL be
marked as a WATCHED pane, distinct from agent rows, and SHALL NOT be assigned an agent
status (waiting/working/idle/running) — a watched plain pane has no agent turn to be
in those states. This keeps the radar's core signal ("which agent needs you") intact
while allowing a deliberate, clearly-labeled exception.

#### Scenario: A plain pane is never auto-added

- **WHEN** the fleet contains agent panes and unrelated plain shell panes, and no pane
  has been watched
- **THEN** the radar lists only the agent panes; no plain pane appears

#### Scenario: A watched pane is marked distinctly

- **WHEN** a user has watched a plain pane
- **THEN** it appears on the radar with a watched indicator and no agent status glyph,
  distinguishable at a glance from an agent row

### Requirement: The pane producer captures the stable window tmux id

`panes --json` SHALL additively capture the tmux `window_id` (`@N`) as `win_id`, with
`window_name` as `win_name`, so a window can be grouped and addressed by an id that
survives renaming and reordering, not only by its mutable index. Both SHALL be optional
and additive: absent fields stay absent, and the fields SHALL be appended to the END of
the tmux format string so an index-based parser is undisturbed.

`agents --json` SHALL NOT carry these fields. The radar is a flat list of agents with no
window level, so a window id there would be a speculative field with no consumer; it is
added when one exists, not for symmetry.

The new tmux-identity fields SHALL be named so they do NOT collide with the existing
`session_id` JSON field, which is the coding-agent ADOPT key (populated for `source:
"native"` rows) and is NOT tmux's `$N` — hence `win_id`, not `window_id`.

#### Scenario: A renamed session keeps its panes' window identity

- **WHEN** a session is renamed or its windows are reordered
- **THEN** each pane's captured `@<window_id>` is unchanged, so a consumer grouping by
  window id sees the same windows

#### Scenario: The adopt key is not overloaded

- **WHEN** a consumer reads the tmux window id and the coding-agent adopt id
- **THEN** they are distinct JSON fields; the tmux id does not overwrite or alias the
  existing `session_id` adopt key

#### Scenario: Two windows that both have index 0 are still distinct

- **WHEN** two sessions each hold a window at index `0`
- **THEN** their panes carry different `win_id`s, so a consumer grouping by window id does
  not merge them — the measured failure that the index alone could not tell apart

### Requirement: A conversation continuing does not end its own turn

The radar SHALL preserve an in-progress turn when the same session announces a start.
An agent may announce that a session is starting while a turn is already running in that
pane — Claude does it when it compacts — and the turn then continues with no further
prompt from the user. The system SHALL treat such an announcement as the conversation
continuing, not as a new one taking the pane: when the announcement carries the SAME
session id as the turn in progress, the pane's turn state SHALL be left untouched.

An announcement from a DIFFERENT session SHALL still void the pane's turn state, which is
what that clearing was for: a marker orphaned by a prior session, or by a pane id reused
across a tmux restart, must not linger as a phantom `working` or `waiting`. A session
ENDING SHALL void it unconditionally.

The system SHALL also repair a turn marker that has gone missing: an event that only a
running turn can produce — the agent completing a tool — SHALL restore the marker if
none is present, without disturbing the start time of a turn that already has one.

A compaction is only a turn continuing when a turn was running. An agent reports why a
compaction ran: forced by the filling context mid-turn, or asked for by typing `/compact`
at the prompt. After a mid-turn compaction the system SHALL re-arm the pane's turn marker
(restoring one that went missing, without disturbing a start time that is already there).
After a typed `/compact` the system SHALL leave the pane's turn state untouched: no turn
was running, none starts, and nothing would ever end one it invented. An agent that does
not say why SHALL be read as the mid-turn case.

#### Scenario: A compaction mid-turn

- **WHEN** a session announces a start while that same session's turn is in progress
- **THEN** the pane keeps reporting `working`

#### Scenario: A typed `/compact` at an idle prompt

- **WHEN** an idle pane's agent finishes a compaction it reports as asked for by hand
- **THEN** the pane goes on reporting `idle` — it is not armed as `working` with nothing
  to end the turn (measured 2026-09-15: a pane read `working` for thirteen minutes after
  a typed `/compact`, until its user's next prompt)

#### Scenario: Another session takes the pane

- **WHEN** the announcement carries a different session id
- **THEN** the pane's turn state is cleared, as before

#### Scenario: A lost marker is repaired

- **WHEN** an agent completes a tool in a pane with no turn marker
- **THEN** the marker is restored and the pane reports `working` again

### Requirement: A turn that died is not a turn that is running

The radar SHALL report a transcript-ending error as ended and failed, even if the
turn marker says it is running. An agent's own log is the account that survives its
hooks going quiet — and a turn dying is exactly when the hook is least likely to
speak. A pane whose transcript ENDS on
an error SHALL be reported as ended and marked as failed, whatever its turn marker says,
so a dead turn cannot be shown as work in progress.

The reading is self-correcting: an agent that hit an error and carried on has something
else as its last message. It is display-only — the radar reports what the log shows and
does not reach into the hook's markers.

#### Scenario: The turn died and nothing said so

- **WHEN** a pane's turn marker says a turn is running but its transcript's last message
  is an error
- **THEN** the pane reports as ended and errored, not `working`

#### Scenario: An error the agent recovered from

- **WHEN** an error appears in the log but the agent has written since
- **THEN** the pane keeps reporting `working`

### Requirement: Codex capacity failures are not successful completions

For tmux Codex sessions whose upstream API failure emits no end hook or durable
error record, the radar SHALL recognize the observed native `■ Selected model is
at capacity. Please try a different model.` cell only as the final block before
an input-ready composer, with no work/queued-input indicator or choice menu.
A real start hook SHALL take precedence for the first two seconds while the
previous terminal frame repaints. It SHALL use the existing idle + errored,
error_text and end_reason=error fields
on all consumers. The fallback SHALL NOT fabricate hooks, modify turn ownership
or persist an inferred screen error. Unknown wording or native desktop sessions
SHALL remain outside this detector's scope.

#### Scenario: Capacity failure with a stale active hook

- **WHEN** the current Codex frame shows the supported terminal capacity error
  before its ready composer, even if an active hook marker remains
- **THEN** the row is idle and errored, rather than completed or working
- **AND** the display fallback does not stamp a successful completion

#### Scenario: An older error or a continuing retry

- **WHEN** the error is quoted, indented as tool output, followed by later output,
  or the frame still shows work, queued input or a choice menu
- **THEN** the fallback does not infer a terminal error
- **AND** a new working frame does not retain the previous inferred error

### Requirement: A ready Codex composer clears an obsolete waiting marker

The radar SHALL clear a contradicted waiting marker and report `idle` when a
quiet Codex pane displays an input-ready composer instead of an approval menu.
A live approval menu or working pane SHALL keep its waiting signal.
For Codex, a strict live approval menu SHALL also report `waiting` when an
ownerless hook left no marker; the slow tick SHALL persist that screen-confirmed
wait and notify HQ once.

#### Scenario: A prior hook misattributed another session's approval

- **WHEN** an idle Codex pane displays its ready composer while a waiting marker exists
- **THEN** the marker is removed and `agents --json` reports `idle`

#### Scenario: Real approval remains on screen

- **WHEN** a Codex pane displays an active approval menu
- **THEN** its waiting marker is retained

#### Scenario: Ownerless hook leaves a live approval menu

- **WHEN** a Codex pane displays a live approval menu and its hook event had no pane identity
- **THEN** radar reports the pane as waiting and the slow tick records the wait for HQ

### Requirement: Codex idle chrome cannot create a completed turn

The radar SHALL treat a Codex pane's settled, ready composer as idle when no
turn or wait marker exists, even if a quota or warning banner repaints the screen.
A visible in-progress turn or tool and a current hook marker SHALL keep normal
working detection. A resume record for another agent at the same tmux location
SHALL NOT supply this pane's transcript, error or completion evidence. Current
Codex rollout `session_meta.id` SHALL be accepted as a session identity when a
unique cwd identifies a conversation.

#### Scenario: Warning before Codex's first turn

- **WHEN** a pane was used by Claude, now runs Codex at its ready composer, and
  Codex redraws a usage warning before its first turn
- **THEN** the pane stays idle and no working-to-idle completion alert is emitted

#### Scenario: A real Codex turn begins

- **WHEN** the same pane shows a live Codex working indicator or has a current
  turn marker
- **THEN** the pane may report working and its later completion may alert

### Requirement: Reconcile spawned Codex identity before native deduplication

Radar SHALL recover a pending Codex spawn binding from an exact submitted user
message in a native session's matching rollout, subject to the same live-target,
incumbent, terminal-originator and expiry guards as the submitting hook. Recovery
SHALL read at most the last 8 MiB of each matching rollout. Assistant/tool echoes,
desktop clients and cwd/title/recency similarity SHALL NOT establish ownership.
After successful binding the native duplicate SHALL be suppressed and the shared
transcript endpoint SHALL read that conversation for the tmux pane.

#### Scenario: Missing hook ID or late initial rollout

- **WHEN** a native terminal session contains the exact prepared spawn submission
  and its original target is still live and unchanged
- **THEN** polling writes the verified binding, suppresses the duplicate native row
  and enables the pane's own Chat history

#### Scenario: Desktop thread shares the working directory and task text

- **WHEN** a desktop Codex rollout shares the target's cwd or echoes its delivery marker
- **THEN** that desktop thread remains separate and cannot claim the tmux binding

#### Scenario: Old worker has no delivery witness

- **WHEN** a historical unbound worker has no pending delivery intent
- **THEN** radar does not invent ownership from the title, cwd or timestamp
- **AND** recovery requires independently verified repair

### Requirement: Desktop radar policy
Radar SHALL expose the saved per-conversation follow policy only for verified native Codex sessions in the configured home. Status-only rows SHALL remain visible in a separate External Codex group and SHALL be excluded from managed counts and urgency. Native Codex cwd SHALL NOT imply HQ role. Current control SHALL remain explicitly unconfirmed; creation metadata SHALL NOT be rendered as its current controller. Other-home observations SHALL not borrow titles/status from the configured home.

#### Scenario: Unselected desktop
- **WHEN** a verified desktop session has no policy
- **THEN** its follow fields are false, it is not adoptable or HQ, and detection does not create managed attention

#### Scenario: Other clients
- **WHEN** a terminal Codex or other agent is detected
- **THEN** its existing grouping and behavior are retained

#### Scenario: Shared Codex backend emits a transient hook ID

- **WHEN** an external Codex record in the configured home has a live shared backend PID but no matching persisted rollout
- **THEN** it does not appear as an external conversation, and its stored observation is not deleted
- **AND** a later matching rollout can surface on the next gather; distinct actual thread IDs remain separate even when their PID or directory matches

### Requirement: Operation-owned Codex path discovery

A complete digest or usage producer SHALL share one lazy Codex transcript path-discovery
scope across gathering, structured content and per-session accounting. Ordered HQ
sensors MAY share the same path scope, but SHALL collect fresh rows at each step.
Scopes SHALL NOT persist between requests, cache transcript/status/permission facts,
bypass driver content switches or change the base rollout used for usage byte offsets.

#### Scenario: Digest contains multiple Codex sessions

- **WHEN** a digest gathers two Codex sessions and then reads their content and usage
- **THEN** transcript candidate discovery happens once for that operation
- **AND** the next operation discovers new rollouts and reads current content

#### Scenario: A sensor changes a marker between gathers

- **WHEN** ordered sensors reuse a collection after an earlier sensor changes state
- **THEN** the next gather sees the changed state while reusing only path discovery

### Requirement: Verified native terminal lifecycle outranks UI inference
For a currently verified terminal attachment whose adapter declares lifecycle observation, the radar SHALL derive status from a separate native snapshot published only by its verified hook sender after turn acceptance. Evidence SHALL match the current harness, home, session, pane, foreground and client incarnation. Generic markers, frame changes and CPU activity SHALL NOT override this evidence or fabricate a phase when it is absent. With no reliable evidence, the row SHALL remain neutral running without a fabricated completion time. A later explicit turn boundary in the exact durable DSH session MAY repair a missed hook using the existing incremental catalog. This SHALL NOT change input authority or other adapters' recovery paths.

#### Scenario: Native phases survive repaint
- **WHEN** an accepted native hook reports working, waiting, completion, interruption or failure for the current attachment
- **THEN** the shared radar keeps that phase and its transition time through UI repaint
- **AND** a new native start or resume still produces the real working state

#### Scenario: Evidence is absent or belongs to another binding
- **WHEN** only generic active/finished caches exist, or native evidence belongs to an old attachment, session, home, foreground or turn
- **THEN** that evidence does not claim the current turn's phase
- **AND** stale callbacks cannot revive a settled turn or end a newer turn

#### Scenario: Later explicit durable boundary repairs a missed hook
- **WHEN** the exact current DSH session has an explicit turn boundary later than the observed hook and within the current attachment lifetime
- **THEN** the radar may recover its working or terminal state
- **AND** default history idle and older or unrelated boundaries cannot override a native question

#### Scenario: All surfaces use the shared status
- **WHEN** terminal, menu bar, phone, iPad or Web reads the same radar
- **THEN** each receives the corrected shared lifecycle phase without a surface-specific heuristic

### Requirement: Quiet agents share one user-facing idle group
Menu bar, phone, iPad and Web SHALL group neutral `running` agents with confirmed `idle` agents under Idle / 空闲, with matching summary counts. They SHALL NOT add a separate standby group or rewrite core status, completion evidence or timestamps. Neutral rows SHALL retain their neutral dot rather than a completed checkmark. Existing error, watched and external-conversation categories SHALL remain separate.

#### Scenario: Neutral DeepSeek session
- **WHEN** a managed DeepSeek pane has neutral `running` status without a confirmed completion
- **THEN** it appears once in the existing idle group with a neutral badge
- **AND** its underlying status and unknown completion timestamp remain unchanged

#### Scenario: Mixed quiet sessions
- **WHEN** confirmed idle and neutral managed sessions coexist
- **THEN** the idle group count includes both, excluding failures, HQ, watched and external conversations according to their existing categories
- **AND** accessible status labels use the existing idle vocabulary

### Requirement: Interactive Codex below a generic launcher retains Codex identity

Another registered harness (including a version-named Claude client) SHALL NOT qualify merely because a Codex tool child exists. A launcher-owned tmux pane MAY use the existing Codex hook and exact delivery-binding paths only when a bounded shared verifier finds one Codex descendant with matching pane TTY, foreground process group and terminal stdin, and revalidates the identities. The launcher name SHALL NOT be an allowlist or grant control authority. Existing session, home, payload, draft and ambiguity guards SHALL remain in force. Historical source metadata SHALL remain distinct from current control authority. A pipe-backed app-server, detached worker, background process, changed incarnation or ambiguous subtree SHALL NOT qualify. Old external records SHALL NOT be attached by cwd, age or host-name similarity alone.

#### Scenario: A custom launcher owns an interactive Codex terminal

- **WHEN** a unique Codex descendant is in the pane's foreground group and uses its terminal stdin
- **THEN** the pane can use normal Codex hooks and exact delivery receipts while retaining its launcher separately

#### Scenario: A shared backend was started from tmux

- **WHEN** a Codex backend has piped stdin or no unique foreground terminal ownership
- **THEN** its history remains external and it gains no pane input route

#### Scenario: A source-less old observation remains unbound

- **WHEN** an external record has no verified terminal attachment
- **THEN** no current pane claims it based only on the launching program's name or shared directory

### Requirement: Verified DeepSeek terminal sessions retain conversation titles

An already verified DeepSeek Harness terminal attachment SHALL display the saved title of its exact session/home/root/cwd when present. Otherwise its current pane title MAY supply the display title after removing standalone decorative symbols and generic client/harness placeholders. Titles SHALL NOT grant identity, phase or input capability, borrow another session's metadata, or be inferred from conversation prose. Existing native hook status rules SHALL remain unchanged.

#### Scenario: A community TUI publishes a title before the durable title event

- **WHEN** a verified DeepSeek terminal attachment has no usable saved title but publishes a decorated pane title
- **THEN** the radar uses the cleaned title and retains the existing session identity and lifecycle status

#### Scenario: Saved metadata belongs to a different session scope

- **WHEN** metadata differs by session, home, root origin or cwd
- **THEN** the radar does not borrow that saved title

### Requirement: A verified Codex terminal client keeps its managed identity

The core SHALL admit process-backed Codex pane ownership only after verifying a stable foreground client, its actual terminal stdin, fresh pane incarnation, exact process birth, same home and matching explicit CLI rollout identity. Explicit `originator=codex-tui` creation MAY use the known string sources `cli` or `vscode`; neither source alone SHALL prove current terminal ownership. Unknown, missing or subagent sources and non-TUI origins SHALL remain ineligible for this recovery path. Titles, directories, inherited pane values, creation metadata or a shared backend PID alone SHALL NOT authorize a binding. Existing delivery nonce validation SHALL retain priority.

A current main-session start or submit hook MAY use its own verified client identity. Reconciliation of stored observations SHALL require exactly one eligible session for that client and unchanged observations/incumbent state before commit. A newly admitted identity SHALL parse as a real conversation; empty startups SHALL defer and known helpers or command-only stubs SHALL NOT claim the client. It SHALL preserve native history, reject changed or ambiguous evidence and suppress only the exact bound session's duplicate external row.

#### Scenario: HQ starts a new conversation in a reused pane

- **WHEN** the pane still names an older conversation but the new CLI session has an exact verified foreground client
- **THEN** chat, resume and list consumers use the new binding and emit only one managed pane row
- **AND** existing send guards and external access policies remain

#### Scenario: A TUI rollout carries an editor backend source

- **WHEN** explicit TUI creation carries `source=vscode` and its exact foreground terminal client is independently verified
- **THEN** recovery accepts that source as it accepts `source=cli`
- **AND** editor origin or a shared backend PID cannot replace the foreground evidence

#### Scenario: A shared backend or changed process is observed

- **WHEN** stdin is piped, the client is not foreground, its birth/pane changes, the home or rollout is mismatched, or multiple sessions claim it
- **THEN** recovery does not guess a binding or remove native history

### Requirement: DSH history does not recreate inactive external rows

The DSH catalog SHALL enrich live native observations but SHALL NOT seed unfollowed radar rows solely from saved conversations. An idle PID-less DSH observation without explicit HQ follow SHALL leave the list without deleting its observation, conversation or consent. Explicit HQ follow SHALL keep verified saved history visible after process retirement. An unfinished saved turn without a current observation SHALL use the existing neutral status, not claim live working or waiting. Existing hook grace, exact home/session identity, terminal deduplication and all input gates SHALL remain unchanged.

#### Scenario: Reboot leaves only saved ordinary history

- **WHEN** a DSH observation has been retired because its process exited or was reused, or no observation exists
- **AND** HQ follow is off
- **THEN** the catalog does not recreate that row, including saved unfinished turns
- **AND** exact history reads and stored permissions remain intact

#### Scenario: Explicit follow outlives the frontend

- **WHEN** a verified saved DSH conversation has HQ follow on but no current observation
- **THEN** it remains readable in the external list without gaining pane input or adoption
- **AND** an unfinished saved turn cannot claim current work or a human wait

#### Scenario: Later hooks and follow revocation

- **WHEN** a later accepted DSH hook reports work or waiting for the exact session
- **THEN** normal observation eligibility can surface it again
- **AND** revoking follow removes a history-only row while preserving its files

### Requirement: Fresh single-pane agent status

The CLI SHALL support `agents --json --pane %N` with the same fresh pane identity and status pipeline as the full radar. It SHALL skip unrelated pane histories and native-session enumeration, and SHALL NOT reap orphan markers from a partial scan. The option SHALL reject invalid pane IDs and incompatible watch/popup or non-JSON modes. A missing pane SHALL return an empty array.

#### Scenario: A screenshot needs a current permission verdict

- **WHEN** the menu-bar screenshot sender checks its chosen pane
- **THEN** it reads only that pane through the shared pipeline and retains session-name, waiting, strict-screen and draft protections

### Requirement: Foreign Codex active markers cannot revive a completed current thread
Radar SHALL correct a false working display only after validating the current thread identity and its own ended rollout plus ready nonworking terminal frame. It SHALL preserve unrelated markers and input authority.
#### Scenario: Another session marker survives
- **WHEN** a named marker belongs to another thread while the verified current thread has ended and is ready
- **THEN** recent window activity does not revive the current thread as working or create a new completion
#### Scenario: Ownership or readiness is uncertain
- **WHEN** binding is unavailable, the marker is unnamed/current, or current work/approval evidence exists
- **THEN** the foreign-marker correction does not suppress that evidence

### Requirement: Completed Codex turns resist late activity callbacks
Radar SHALL use the shared bounded rollout metadata parser to identify a current turn's explicit completion or abort. A named active marker for that same turn, even when written after the end, SHALL NOT make a verified live frontend working while its terminal is ready and has no work or approval evidence. This is display correction only, without marker deletion, new completion evidence or input authority changes.

#### Scenario: A callback writes active after its own turn ended
- **WHEN** the current frontend's home/session/pane/cwd is verified, its current explicit turn ID matches the last completed or aborted rollout turn, and its frame is ready
- **THEN** window activity does not revive working, and idle duration uses the actual end
- **AND** the marker and completion records are preserved

#### Scenario: New work, waiting or insufficient identity
- **WHEN** a newer turn/start, working or queued frame, approval, missing turn ID, ambiguous rollout or unverified frontend prevents exact completion proof
- **THEN** the correction preserves the existing conservative status and legacy timestamp-based reconciliation

#### Scenario: Late callback and real next prompt
- **WHEN** a Codex rearm callback explicitly matches the current turn and its structured completion, without a waiting marker
- **THEN** it cannot reactivate that turn or clear its completion
- **AND** continuing own-turn callbacks preserve the original active start time, while an actual new prompt/turn or ownership change refreshes it
- **AND** callbacks without explicit turn identity retain existing compatibility behavior
- **AND** a state-neutral manual compaction still records its real lifecycle receipt without restarting work or clearing the completed turn

### Requirement: Historical conversation observations remain distinct from live authority

Radar MAY fold an otherwise duplicated native Codex conversation into a managed pane only when bounded private bindings, the exact live frontend/root/terminal incarnation, same-home public provenance and unique ownership agree. It SHALL expose that history as a separate observation, never fill an unverified authoritative session ID or borrow lifecycle status, task time, input, adoption or restore authority. Ambiguous or conflicting evidence SHALL fail closed, and guest views SHALL omit the fallback identity.

#### Scenario: Unreadable resume record with a uniquely verified historical binding
- **WHEN** the current resume record cannot establish identity but the private historical and live terminal evidence agree uniquely
- **THEN** the matching history appears once with its managed pane and explicit association-pending status
- **AND** input and lifecycle validation continue to require their original live authority

### Requirement: Bounded v2 participant profile storage and cross-generation reconciliation

New hook observations SHALL write private snapshots under `participant-profiles/v2/` (0700 dir, 0600 files) using at most 256 reusable shard locks in `locks/` after process inspection. Readers SHALL merge legacy and v2 observations for the same agent, home, and session so newer model records govern model-dependent options and newer permission records govern permission modes, while preserving effort resets across generations.

#### Scenario: Model switches away and back across hook generations
- **WHEN** a newer observation selects a different model and later switches back after an effort reset
- **THEN** stale model-dependent options (`effort`, `variant`, `thinking`, `thinking_level`, `thinking_budget`, `context`, `model_alias`) from the older generation do not overwrite the newer model's defaults
- **AND** a newer effort observation may cross generations for matching models, while a legacy effort at or before the reset stays cleared even if a legacy hook later refreshes the model

#### Scenario: Concurrent hook updates under bounded shard locks
- **WHEN** many distinct sessions record hook profile observations
- **THEN** process inspection runs before acquiring a shard lock and writes reuse at most 256 shard locks under `participant-profiles/v2/locks/`

### Requirement: Fresh radar snapshot sharing and per-pass pane frame reuse

On every periodic status tick, `gtmux serve` SHALL run a fresh radar scan and publish it to the bounded HTTP list-read cache without letting the REST TTL suppress SSE ticks or an older concurrent REST load overwrite a fresher refresh. Within one gather pass, ordinary status probes SHALL reuse one captured frame per pane without retaining frames across polls, while wait-withdrawal and active approval checks SHALL capture a fresh frame.

#### Scenario: REST read arrives shortly after an SSE tick
- **WHEN** an authenticated HTTP client requests the agent list within the snapshot TTL after a serve tick
- **THEN** it receives the cached snapshot published by the serve tick without triggering a duplicate full radar gather, while standalone CLI reads keep their direct fresh path
- **AND** the next SSE tick still performs a fresh gather independently of the REST TTL

#### Scenario: Multiple ordinary probes inspect the same pane in one gather
- **WHEN** a single gather pass evaluates multiple ordinary status checks (hook-free frame, Codex screen error/wait, idle composer) for the same pane
- **THEN** those checks reuse one per-pass captured frame for that pane without keeping it across polls
- **AND** approval verification and wait-withdrawal final checks read a fresh pane frame rather than reusing the cached status frame

### Requirement: Antigravity rows resolve saved conversation titles and strip binary-name placeholders

The radar SHALL strip generic `agy`, `antigravity`, and `antigravity-cli` placeholder terminal titles from Antigravity panes, and SHALL populate `Task` for verified bound tmux panes and native rows from `$AGY_HOME/annotations/<conversation-id>.pbtxt` when a saved conversation title exists.

#### Scenario: Bound Antigravity pane displays its renamed or summarized conversation title

- **WHEN** an Antigravity tmux pane has `pane_title` `"agy"` and a verified resume record bound to a conversation whose `$AGY_HOME/annotations/<id>.pbtxt` contains `title:"gtmux agy dev"`
- **THEN** the radar row reports `Task` as `"gtmux agy dev"`

#### Scenario: Unbound or untitled Antigravity pane strips the binary-name placeholder

- **WHEN** an Antigravity tmux pane has `pane_title` `"agy"` and no saved annotation title
- **THEN** the radar row reports `Task` as `""` so surfaces fall back to the tmux session name rather than `"agy"`

### Requirement: Radar propagates StopFailure outcome and error summary on tmux panes
When a tmux pane settles to idle with `turn-outcome == "error"`, the radar SHALL mark the pane `Errored: true`, populate `ErrorText` from `turn-error/<pane>` when the transcript omits the error, and clear `Latest`.

#### Scenario: Antigravity StopFailure without transcript error surfaces as errored idle
- **WHEN** `gtmux hook --agent agy Stop` receives `terminationReason: "ERROR"` with a transport 404 summary not written to `transcript.jsonl`
- **THEN** `turn-outcome/<pane>` records `"error"`, `turn-error/<pane>` stores the clamped error summary, and `GatherAgents` reports `status: "idle"`, `error: true`, `error_text` populated, and `latest: false`

### Requirement: Preserve Antigravity parallel subagent background state
The system SHALL track in-flight parallel subagents and background commands via additive `bg_items` (`kind`, `label`, `detail`) alongside `bg`, `bg_count`, and `bg_text`. Antigravity screen reconciliation SHALL recognize both `N task(s) · /tasks` and `N subagent(s)` (including narrow soft wraps) plus live `● Agent(...)` banners, and SHALL NOT clear background markers while subagents remain active.

#### Scenario: Antigravity idle pane has running subagents on screen
- **WHEN** an Antigravity pane is `idle` showing `? for shortcuts` alongside `3 subagent(s)` (including narrow-viewport soft wraps such as `3 subage\nnt(s)`) and `● Agent(...)` status lines
- **THEN** radar preserves `bg: true`, reports `bg_count: 3`, populates `bg_items` with each subagent's role and detail, and does not clear the background marker

#### Scenario: Idle session with background work uses an amber background badge
- **WHEN** Mobile, macOS menubar, or Web renders a `StatusBadge` for a session with `status: "idle"`, `bg: true`, and `error: false`
- **THEN** the badge renders an amber background-running hourglass mark rather than a green finished checkmark

#### Scenario: Stop with in-flight background work suppresses premature done alert
- **WHEN** a session settles into `idle` with `bg: true` (`bg_count > 0`)
- **THEN** hook desktop notifications and server push completion alerts withhold the `"done"` notification until background work finishes

### Requirement: Isolate pane conversation bindings, markers, and titles across agent switches
Live pane read endpoints, hook ownership rules, and radar classification SHALL verify that stored `resume` records, launchers, per-pane markers (`usagewarn`, `bg`, `turn-error`), and leftover `pane_title` glyphs belong to the pane's current live agent. Switching agents on a reused tmux locator SHALL never serve the prior agent's transcript, participant profile, launcher, or idle glyph classification.

#### Scenario: Newly started Antigravity pane in a locator previously used by Claude Code
- **WHEN** `Diting:0.0` holds a stale `resume` record with `agent: "claude"` and a fresh `agy` process starts in that pane
- **THEN** `/api/transcript` and `/api/participant-profile` refuse the mismatched Claude record (`ErrConversationUnassociated` / `ErrUnverified`) instead of leaking Claude's conversation
- **AND** `ownsPane` allows Antigravity to displace the Claude record without inheriting Claude's launcher

#### Scenario: Stale Claude title does not override a newly launched agent in radar
- **WHEN** a pane has leftover `pane_title: "✳ Old Claude task"` or `"⠋ Claude Code"` while running `agy` or `codex`
- **THEN** radar identifies the live agent from the process command/subtree and does not apply Claude's `✳` idle marker to a non-Claude agent

### Requirement: Radar and transcript metadata lookups reuse stat-validated caches
Repeated radar polling against unchanged icon, profile, git HEAD, annotation, and transcript files SHALL reuse stat-validated process-local caches so unchanged files trigger zero redundant full-file reads or JSON parses, while any size or modification-time change invalidates the cache immediately.

#### Scenario: Steady-state radar and transcript probes avoid redundant file reads
- **WHEN** `BuiltinIconPath`, `LoadProfiles`, `gitInfo`, `AgySessionTitle`, `agyLastMessageError`, `LastMessageTime`, or `codexLastTurnEventIn` are called repeatedly while their backing files are unchanged
- **THEN** each unchanged lookup reuses its stat-validated cache with zero redundant full reads or parses
- **AND** modifying a backing file immediately returns the updated value on the next call

### Requirement: Frame and CPU accelerators avoid redundant disk truncates on static panes
`PaneFrameWorking` and `PaneCPUWorking` SHALL cache recent pane baselines per state directory in memory and throttle unchanged heartbeat disk writes while flushing immediately on state or content changes and staying within the cross-process staleness window.

#### Scenario: Static idle pane skips redundant disk writes within throttle window
- **WHEN** `PaneFrameWorking` or `PaneCPUWorking` is polled repeatedly for an unchanged pane within the throttle interval
- **THEN** unchanged polls avoid redundant `ReadFile` and `WriteFile` operations
- **AND** any content hash or active-CPU change flushes to disk immediately

### Requirement: Per-gather resume memoization and batched native process checks
During a single radar gather, live-resume and Codex frontend lookups SHALL be memoized per pane, `CodexFrontendForPaneReadiness` SHALL inspect `BridgePID` once, and `native.Live` SHALL batch exact-snapshot PID checks into a single `ps` call (zero when empty).

#### Scenario: Single gather memoizes per-pane resume and frontend lookups
- **WHEN** `gatherAgentsScoped` evaluates a pane across status, idle-since, completion, and HQ thread title resolution
- **THEN** `LoadLive` and `CodexFrontendForPane` execute at most once per pane in that gather pass

#### Scenario: Native live liveness batches process reads
- **WHEN** `native.Live` inspects multiple exact-snapshot native sessions
- **THEN** it performs one batched process query and zero queries when the store is empty

### Requirement: Throttled serve polling persistence and owner-only resource endpoint
Idle `dshfeed` ticks SHALL skip unchanged progress rewrites, `hqpane` SHALL throttle `last-seen-hq` writes and reuse one lookup per slow tick, `hub.tick()` SHALL throttle unchanged remote-client heartbeats, `serve` SHALL pace verified `session-closed` hook checks, and `GET /api/resource` SHALL serve owner-only snapshots.

#### Scenario: Idle dshfeed and remote-client heartbeats avoid steady-state disk churn
- **WHEN** an attached `dsh` session has no new bytes or SSE clients remain unchanged across ticks
- **THEN** `dshfeed` performs zero `saveProgress` rewrites and `hub.tick()` throttles `onClients` heartbeats while emitting immediately on connect/disconnect

#### Scenario: Owner-only resource API serves snapshots and blocks guests
- **WHEN** an authenticated client requests `GET /api/resource`
- **THEN** an owner token receives the machine resource JSON snapshot and a guest token receives HTTP 403

### Requirement: Host-persisted per-pane review flag state and dual-track triggers

The radar core SHALL persist per-pane review flags in `review-flags/<pane>` (`source: "auto" | "manual"`, `marked_at` epoch) via atomic `0600` private writes and emit optional `needs_review`, `review_source`, and `review_at` fields in `gtmux agents --json`. Unattended non-supervisor turns (`working → idle`, duration `>= 3s`) SHALL set `"auto"` without downgrading `"manual"`, while focus, send, or re-entering `working` SHALL auto-clear `"auto"` only. Dead panes SHALL be pruned.

#### Scenario: Auto-unread on unattended turn completion and manual persistence

- **WHEN** a non-supervisor pane completes a turn of at least 3 seconds while unfocused (`!tmux.Attended(pane)`)
- **THEN** `needs_review: true`, `review_source: "auto"`, and `review_at` are persisted and emitted in `gtmux agents --json`
- **AND** focusing the pane (`gtmux focus %pane`), sending a prompt, or re-entering `working` clears `"auto"` while preserving `"manual"`
- **AND** turns shorter than 3 seconds, attended turns, and supervisor (`role: "supervisor"`) turns are not auto-marked, and review flag transitions never emit HQ wake events or push notifications

### Requirement: CLI filtering and manual review flag controls

`gtmux agents` SHALL support `--unread` to filter to flagged sessions, `--mark-unread %pane` to set a manual review flag, `--mark-read %pane` to clear any review flag on that pane, and `--clear-all-unread` to clear all host review flags, while displaying an unread indicator in text output.

#### Scenario: CLI filter and mark/clear verbs

- **WHEN** the user runs `gtmux agents --mark-unread %12`, `gtmux agents --unread`, and `gtmux agents --mark-read %12`
- **THEN** `%12` is marked with `source: "manual"`, listed by `--unread`, and cleared by `--mark-read`

### Requirement: Consistent native turn evidence

The system SHALL keep native Codex completion and interruption evidence consistent.

#### Scenario: Consistent native turn evidence under contention

- **WHEN** a later abort supersedes an old Stop or the latest rollout is contradictory
- **THEN** the old Stop cannot produce a fresh successful completion

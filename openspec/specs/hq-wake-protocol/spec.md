# HQ Wake Protocol Specification

## Purpose

The deterministic wake channel into the HQ (supervisor) pane: decision-dense
events knock with one visually-distinct signal line; everything else stays
pull-side (events/digest). It replaces per-event receipt forwarding and the
producer-heartbeat suppression with a single, bounded, zero-token-when-quiet
arousal mechanism. Queued wakes are attempted by the resident fast drain once
the input box is safe; sensor cadence, coalescing and delivery confirmation also
affect when HQ receives them.

## Requirements

### Requirement: Single wake channel with deterministic classes

All gtmux-initiated injections into the HQ pane SHALL flow through one wake
channel with exactly two classes: IMMEDIATE wakes for decision-dense events —
`waiting·<kind>`, `resolved` (a wait cleared), `asks`, `done` (unattended
completion), `crash` (a turn that died on an agent/API failure), `goal-changed`
(a user-direct prompt in a non-HQ pane), `new-session` (a newly sensed agent
session), `reap-suggest`, `wake-degraded`, `tunnel` (remote access went down or came
back), `agent-relay` (a blocking request for HQ), `stuck·waiting` (the wait watchdog
escalation), and the standing resource/limits/usage warnings — and a periodic
`tick` wake. The standing set SHALL additionally include the
periodic MAINTENANCE classes `distill` and `self-check`, the SESSION-HEALTH class
`self-rotate`, raised by the serve slow-tick's own sensors, and the completeness class
`unread`. No other event class SHALL be typed into
the HQ pane;
process-level events (prompt submissions, working transitions) reach HQ only by
pull (`gtmux digest`, `gtmux events`). The wake line is the only knock, and it
always fires for wake-class events (gated only on a live HQ pane and `hqNudge`).
A retention gap is not a wake class: the pull itself announces it (the read-time
gap warning), because the reader is present at the exact moment it matters.

The class list SHALL be understood as a PRIORITY vocabulary, not a coverage guarantee: a
class states what HQ should look at first, and NOT the set of events HQ can learn about.
Completeness is guaranteed separately, by the consumption watermark below. An event that
matches no class SHALL therefore still reach HQ.

#### Scenario: A repeated crash is one incident

- **WHEN** the same pane fails with the same error again within five minutes of the
  failure that produced a `crash` wake
- **THEN** no second `crash` line is typed, while a different error, another pane, or the
  same error after the five minutes still knocks at once; every failure stays in the
  journal (session-events)

#### Scenario: A process event does not touch the HQ screen

- **WHEN** an agent submits a prompt or transitions working→working in a non-HQ pane
- **THEN** no text is injected into the HQ pane; the event is only appended to the
  session-events log for later pull

#### Scenario: Wake-class events knock even when the feed daemon is healthy

- **WHEN** a wake-class event (e.g. `goal-changed`) occurs while every other
  perception mechanism is healthy
- **THEN** the wake line is still typed into the HQ pane — no mechanism's
  health suppresses the knock

#### Scenario: An event matching no class still reaches HQ

- **WHEN** a session that gtmux never dispatched to reaches a turn-end that asks no
  question — matching neither `done` (no ledger entry) nor `asks`
- **THEN** no immediate class fires, and the event is nonetheless delivered to HQ by the
  unconsumed-events knock rather than being silently dropped

#### Scenario: The supervisor's own session is a wakeable subject

- **WHEN** the HQ session itself crosses a session-health threshold
- **THEN** a `self-rotate` wake is delivered on the same channel as every other class — the
  supervisor is not exempt from being the subject of a knock

### Requirement: Unattended completions wake HQ immediately with a judgment payload

A turn-end that leaves a session idle SHALL fire an immediate `done` wake when the
session's pane is NOT the focused pane of an attached tmux client at that moment
(the human was not watching it finish), OR when the pane is AWAITED — a pane HQ
dispatched work to (via `gtmux spawn` or `gtmux send`) and is expecting a completion
from. An AWAITED completion SHALL fire the immediate wake EVEN when the pane is the
focused pane of an attached client, overriding the attended-defer, because HQ is
explicitly waiting on that pane and must not be left to a deferred tick. The wake line
SHALL carry enough to judge without a drill: pane id and location, turn duration, the
session's goal, and the reply tail summary, each marked as DATA. A completion in the
focused pane of an attached client that is NOT awaited SHALL NOT fire an immediate wake
and SHALL count toward the tick tally instead. The awaited flag SHALL be cleared once
the wake fires (a one-shot per dispatch). The behavior SHALL remain configurable
(`hqWake.done`: `unattended` default | `always` | `tick`); the awaited override applies
under the `unattended` default (the case the bug occurs in).

#### Scenario: A background session finishes

- **WHEN** a session in an unfocused window reaches idle after work
- **THEN** HQ receives one `done` wake line carrying loc, duration, goal, and the
  reply tail

#### Scenario: A completion under the user's eyes stays quiet

- **WHEN** a session finishes in the pane the user currently has focused in an
  attached client, and the pane is NOT awaited
- **THEN** no immediate wake fires and the completion is included in the next tick
  brief

#### Scenario: An HQ-awaited completion wakes immediately even when attended

- **WHEN** HQ drove a pane via `gtmux send` (or `spawn`) — so the pane is awaited — and
  that pane finishes while it is the focused pane of an attached client
- **THEN** HQ receives an immediate `done` wake on the acked wake channel (not a
  deferred tick tally), and the awaited flag is cleared

### Requirement: Per-pane merge window bounds wake frequency

Immediate `done` wakes for the SAME pane SHALL be merged within a configurable
minimum-gap window (default 120s, `hqWake.paneMinGapSec`): a second completion
inside the window replaces/updates the queued line rather than adding another,
so a rapid-loop session cannot flood HQ's screen or token budget. Distinct panes
are not merged against each other (beyond the channel's existing coalescing).

#### Scenario: A rapid-fire session cannot flood HQ

- **WHEN** one pane produces five done transitions within the merge window
- **THEN** at most one wake line for that pane reaches HQ, carrying the newest
  payload

### Requirement: Summary tick with a zero-change gate

The system SHALL schedule a periodic summary tick (default every 10 minutes,
`hqWake.tickMinutes`), delivered as a `tick` wake line carrying the covered
sequence range and outcome counts — but ONLY when at least one outcome-level
change (done, new session, session gone, stall suspicion) accumulated since the
last delivered tick. With zero accumulated outcomes the tick SHALL be skipped
entirely: no wake, no injection, no tokens. An accumulation burst threshold
(default 5 outcomes, `hqWake.tickBurst`) SHALL fire the tick early.

#### Scenario: A quiet interval costs nothing

- **WHEN** the tick interval elapses with no outcome-level changes since the last
  delivered tick
- **THEN** nothing is injected into the HQ pane and no HQ turn occurs

#### Scenario: Accumulated outcomes trigger the early tick

- **WHEN** the fifth outcome-level change accumulates before the interval elapses
- **THEN** the tick wake is delivered early with the sequence range and counts

### Requirement: Signal visual language for injected lines

Every injected wake line SHALL open with the sigil `»`, then an ATTENTION GRADE glyph in a
fixed position, then `gtmux·<class>` and columnar fields separated by `│`, so signal
traffic is visually distinct from conversational text in the HQ pane at a glance AND can be
read by weight before it is read by words.

The grade SHALL be a three-step scale — decision (needs the commander: irreversible,
costly, or an explicit ask) · attention (a line is blocked or changed in a way worth
knowing) · ledger (bookkeeping: recorded and pullable, zero interrupt value) — and SHALL be
a PROJECTION of the class, defined in ONE place covering every declared class, never a
second judgment about what fired. A class with no grade SHALL be a build failure. A
compound class SHALL grade by its stem, the same rule the delivery priority follows.

The grade glyphs SHALL meet the same encoding bar as the sigil and separator: they SHALL
survive a POSIX/missing locale and a CJK-heavy font, and SHALL NOT be emoji. The scale
SHALL be readable by SHAPE alone — where a surface adds colour it does so on top, and
colour SHALL never be the only carrier.

Anything that RECOGNIZES a gtmux-authored line (the delivery ack's batch id, the
transcript's own-echo filter) SHALL match on the sigil, not on a literal `sigil + class`
prefix: the grammar has grown once between them and may again, and a recognizer that
silently stops matching turns HQ's own output into apparent user input, or re-sends every
wake forever. The sigil
and separators SHALL be chosen for encoding robustness (survive a missing/POSIX
locale) and the format SHALL be pinned by a fixture test. Agent-authored content
in the line (titles, goals, reply tails) SHALL remain quoted-and-labelled as
DATA per the existing nudge-payload convention.

#### Scenario: The grade leads the line

- **WHEN** a decision-grade class (e.g. `waiting`) and a ledger-grade one (e.g. `unread`)
  are delivered
- **THEN** each line carries its grade's glyph immediately after the sigil, before the
  class, and the class remains parseable behind it

#### Scenario: A wake line is visually distinct

- **WHEN** any wake-class or tick line is injected into the HQ pane
- **THEN** it opens with `» <grade> gtmux·<class>` and uses `│`-separated fields

#### Scenario: The format survives a hostile locale

- **WHEN** the wake line is rendered under a POSIX/C locale environment
- **THEN** the sigil and separators still render without mojibake (pinned by test
  fixtures)

### Requirement: Consumer staleness never suppresses the wake

The wake channel SHALL track when HQ last pulled the stream (a pull stamp
recorded when delta-read commands run from the HQ home) and SHALL NOT suppress
any wake based on producer-side health (the old daemon-heartbeat suppression is
removed). When HQ's last pull is older than a staleness threshold, the wake line
SHALL additionally carry a pull-overdue hint naming the exact catch-up command;
wake lines themselves remain payload-rich (self-contained) in all cases.

#### Scenario: A stale consumer still gets woken, with a catch-up hint

- **WHEN** a wake-class event fires while HQ has not pulled the stream for longer
  than the staleness threshold
- **THEN** the wake line is still injected and carries a pull-overdue hint with
  the catch-up command

### Requirement: Wake delivery records positive evidence and protects uncertain input

Wake producers SHALL queue a generation before attempting to submit it. A native
receiver may acknowledge acceptance before evidence of a new turn or prompt ingestion.
A Codex acknowledgement with a bound receipt SHALL be observed independently. Only
the exact prompt tied to the expected new turn in the original transcript confirms
start and delivery. For a `»` batch, the receipt's Codex home and rollout session
metadata SHALL match, the expected turn SHALL start at or after the submission
boundary, and the first input SHALL contain the exact batch with no added content.
While a standalone startup acknowledgement is active, a usable tail that lacks
the expected turn start MAY allow one extra read of at most 256 KiB from just
after verified metadata in the same, unambiguous rollout. The start and exact
first complete input SHALL both be proven by that continuous read and remain in
the original observation time bounds. A visible start without valid input proof,
an intervening turn boundary, an invalid input, or a read gap SHALL NOT provide
additional authority to settle the receipt. A user-role record may be skipped as
startup context only when all of its blocks are recognized harness text. If the
instructions heading names a directory, it SHALL match the absolute directory
from the verified rollout metadata exactly. A message
with ambiguous role SHALL leave the prefix unproved. This observation records
delivery evidence and SHALL NOT submit input. Its structured proof-source
diagnostic is best effort and separate from the durable delivery audit.
An active, standalone ordinary workspace reconciliation acknowledgement MAY
use the same bounded prefix only for the first turn in an unambiguous original
rollout of a confirmed Codex HQ rotation successor. The exact bound receipt,
first start, complete first input and eligible receipt time remain required.
The independent rotation audit SHALL name that successor; it alone gives no
input or delivery authority. Earlier input, execution, another turn or
unrecognized setup SHALL prevent prefix proof. Existing archived receipts
SHALL remain outside this observation.
The ordinary user-prompt filter SHALL continue to exclude wake echoes.
Accepted receipts that stay active past their own proof deadline raise an independent
notice. Each new missed proof deadline remains eligible for the rate-limited notice
while earlier receipts are still open. Archived receipts have a separate notice.
Full or expired observation windows SHALL archive exact receiver evidence without
blocking new wakes.
The private archive uses two bounded segments. Recovering a retained receipt SHALL
reuse any exact delivery audit already in the journal. A confirmed
wake SHALL NOT update workspace completion without the workspace's own evidence.
The terminal route SHALL confirm the current HQ identity and safe composer before
Paste, wait boundedly for the exact pasted draft to render and verify it over two
frames, issue Enter separately, and wait boundedly for confirmation once Enter clears
the composer. A live user draft, busy turn, copy mode, unreadable composer, or
unverified target SHALL hold automatic terminal input; when that pre-paste guard
trips before Paste is invoked, the claimed entries SHALL return to the pending queue
rather than parking as unknown submission. If Paste succeeds and the same verified
target holds the exact unedited draft while a transient busy state prevents immediate
Enter, the batch SHALL park for Enter-only repair rather than abandoning the draft.

A restart, transport error, or absent confirmation SHALL preserve the original intake
evidence without re-pasting or classifying the result as delivery or discard. A late
driver or screen receipt can confirm only the original batch. Screen confirmation
SHALL require a recognized input boundary with the batch ID in history and absent
from the draft. An unstructured capture cannot confirm delivery. The legacy receipt
path SHALL honor native protected slots and shall never replace an occupied claim.

An already parked uncertain claim MAY remain recognized after an OS device-number
change when its original sending slot is absent and both retained files are hard
links to the recorded inode with the exact original bytes. Recognition SHALL leave
the files and receipt intact and grant no authority to retry, retire or overwrite
them. An occupied slot, different inode, changed bytes or missing retained link
SHALL keep the ordinary recovery protection.

Desktop wake health notices SHALL combine simultaneous channel reasons into one
notification and one independent journal event, with the reason and inventory kept
available. Retained archives, refusals and other recorded incidents SHALL notify
again only on a new occurrence. Continuing conditions such as a stalled queue
SHALL keep periodic reminders. Workspace deadlines and relay follow-ups SHALL
keep their independent notification schedules.

Only a positive not-submitted proof, a retryable condition and the same verified
target authorize automatic native retry. A persisted pre-upgrade refusal with
no verified original target remains held with its original evidence. The original
generation identity is stable.
After 5 and 15 seconds of backoff, the third known refusal exhausts the budget and
retains the payload with a distinct reason. A deliberate refusal and an unknown
submission each remain visible to independent diagnostics.

#### Scenario: Restart after uncertain input

- **WHEN** a drainer stopped after taking a claim and a verified outcome is unavailable
- **THEN** recovery keeps the claim for confirmation and refuses automatic replay.
  An independent generation can proceed once storage and target guards are satisfied.

#### Scenario: A batch that arrived late is settled without input

- **WHEN** a retained batch's exact receipt arrives and its identities still match
- **THEN** the receipt settles only the original generation. A newer unrelated entry
  may be delivered on its own.

#### Scenario: The HQ session's own submit event acks the wake

- **WHEN** a wake batch is pasted and submitted into a hook-equipped HQ pane and the
  pane's prompt-submit event carrying the batch identifier appears on the stream
- **THEN** the delivery is confirmed from the event — the confirmation does not
  depend on finding the identifier in a scrolled capture

#### Scenario: A swallowed Enter is repaired by Enter alone

- **WHEN** a wake batch's paste landed in the HQ composer but its Enter was swallowed
  (no submit event; the identifier sits in the draft region)
- **THEN** after backoff the drain can send Enter alone if the same target and exact
  draft still match in two frames. The intent is persisted before Enter. Up to two
  fast repair Enters are allowed for a demonstrably intact draft; if a parked legacy
  uncertain attempt (from exhausted fast repair, transient redraw, or a crash between
  Paste and Enter) still leaves its exact unedited draft stranded in the same verified
  target's composer, a later drain MAY perform up to four additional backed-off
  Enter-only rescues (persisting the rescue count before Enter) so the channel does
  not deadlock behind its own paste. A changed draft, target, or unknown submission
  with no intact exact draft is preserved for receipt and never pasted again.

#### Scenario: An unedited stranded batch is repaired at any width

- **WHEN** a stranded batch carrying " │ " separators sits unedited in a Codex composer
  of any width, so the wrap may put a separator on a row's edge where the extraction
  strips it
- **THEN** the draft still counts as exactly the batch and the repair sends Enter; the
  channel is not left blocked behind the batch's own text

#### Scenario: Text typed around a stranded batch is never submitted

- **WHEN** the draft holding a stranded batch also holds other text — typed before it,
  after it, or in place of part of it — so that the draft is not exactly the batch.
  "Exactly" allows two differences and no others: whitespace (the TUI re-wraps, indents
  and pads), and a border glyph (│ ┃) at either edge of a displayed row or a prompt glyph
  (❯ › > ▌) at its start, which the draft extraction strips as box chrome and which the
  batch's own " │ " separators lose whenever the wrap puts one there
- **THEN** no Enter is sent; the batch is handed back with its attempt recorded (same
  identifier, line and receipt window), nothing is pasted while the box holds that text,
  and a late receipt for the identifier still closes the batch without a second paste

#### Scenario: A non-hook HQ falls back to the screen ack

- **WHEN** the HQ pane hosts an agent with no driver receipt capability
- **THEN** delivery confirmation uses the screen read exactly as before, unchanged

### Requirement: Ordinary waiting wakes are rechecked at their fresh claim

An ordinary waiting wake SHALL carry the task ID, verified conversation and
home, original terminal identity, and waiting episode when those facts are
available. On a fresh claim the queue SHALL suppress an individual line only
when positive evidence confirms that the exact source terminal retired or that
the waiting premise was released. A successful inventory of the original tmux
server can establish that its pane retired. A recognized clear composer for the
same verified source and episode, or exact post-wait turn-end evidence, can
establish a release. The journal SHALL record the reason and source attribution
for each suppressed line.

#### Scenario: A source is retired while HQ has a draft

- **WHEN** the original terminal retires while HQ holds an unsent draft
- **THEN** on the next safe fresh claim only the proved obsolete waiting lines
  are suppressed and audited. A ready protected relay can use that window once.

#### Scenario: Waiting provenance is incomplete or protected

- **WHEN** terminal or home identity differs, the terminal cannot be read,
  a later marker leaves the original episode ambiguous, or an old queue line
  lacks provenance
- **THEN** the line follows the existing queue and draft rules. Prior attempts,
  parked drafts and retained receipts follow the existing recovery rules.

### Requirement: Each coalesced wake batch carries a re-send identifier

Every delivered wake line SHALL end with a short identifier derived from the batch's
queue entries and payload, so that a re-send of an unconfirmed batch carries the SAME
identifier while a genuinely new batch carries a different one. The identifier SHALL be
what the delivery confirmation matches on, and the supervisor playbook SHALL treat a
repeated identifier as a re-send to ignore. Delivery is at-least-once: a duplicate is
recognizable, a loss is not acceptable.

#### Scenario: A retried batch is recognizable as a duplicate

- **WHEN** an unconfirmed batch is re-delivered and both attempts reach HQ
- **THEN** both lines carry the same trailing identifier, which HQ uses to ignore the
  second

#### Scenario: A new batch with identical text is not a duplicate

- **WHEN** two separate wake events produce identical line text at different times
- **THEN** their batches carry different identifiers

### Requirement: A broken wake channel escalates out of band

A sustained stall, known recovery conflict, capacity refusal, storage error or
repeated unconfirmed delivery SHALL be visible in a durable diagnostic and through
the existing independent owner desktop notice channel when available. A notice
does not depend on a running HQ, a working wake transport or the quiet setting.
Alert state SHALL be scoped by reason and repeated on a bounded cadence. Verified
recovery evidence clears the applicable condition. Historical uncertain batches
remain visible separately. The workspace SHALL retain overdue matters until
its own evidence settles them; its first overdue notice is independent of wake
admission.

#### Scenario: The wake channel breaks

- **WHEN** three consecutive wake deliveries fail to confirm
- **THEN** a `wake-degraded` control record at important severity is appended to the
  journal — visible to `gtmux events` and counted toward the consumption debt — and a
  desktop notification is attempted with per-reason rate limiting

#### Scenario: Only verified recovery clears its condition

- **WHEN** the applicable storage or input check succeeds and independent evidence
  confirms progress beyond the affected observation
- **THEN** the corresponding notice clears. Unrelated outstanding evidence or an
  unresolved workspace deadline keeps its own notice.

### Requirement: The HQ pane is resolved robustly, and a miss queues rather than drops

The live HQ pane SHALL be resolved by a single shared rule applied by every wake call
site, accepting a pane that names the HQ home in ANY of: a pane option stamped by
`gtmux hq` at spawn (which survives a `cd`), its `pane_current_path`, or its
`pane_start_path` — with both sides of every comparison normalized through symlink
resolution, so a symlinked config directory or a temp-dir alias cannot make an HQ
invisible. A path that cannot be normalized SHALL compare raw (the rule may only add
matches, never remove one). The stamp SHALL carry the HQ home it serves rather than a
bare role flag, so a tmux server shared by two gtmux installs resolves each to its own
supervisor and never to the other's. A successful resolution SHALL be stamped; when
resolution finds no HQ but one was stamped within the last 2 hours, the wake SHALL be
enqueued for a later drain instead of discarded.

#### Scenario: A symlinked HQ home still resolves

- **WHEN** the HQ home path or the pane's reported current path differs only by a symlink
- **THEN** the pane is recognized as the HQ pane and the wake is delivered

#### Scenario: Another install's supervisor is not ours

- **WHEN** a pane on the same tmux server is stamped with a DIFFERENT gtmux install's
  HQ home
- **THEN** it does not resolve as this install's HQ pane and receives no wake

#### Scenario: A momentarily unresolvable HQ does not lose the wake

- **WHEN** a wake fires while no HQ pane resolves, but an HQ was resolved within the last
  2 hours
- **THEN** the wake is queued and delivered on the next drain that finds the HQ pane

### Requirement: Wake queue is prioritized and bounded

Queue entries SHALL carry the priority of their wake class: decision-dense classes
(`waiting`, `agent-relay`, `stuck·waiting`, `asks`, `goal-changed`, `crash`,
`wake-degraded`) outrank
outcome classes (`done`, `resolved`, `new-session`, `reap-suggest`, `tunnel`, `tick`), which
outrank standing warnings (`resource·warn`, `limits·warn`, `usage·warn`) and the
standing maintenance, session-health and completeness classes specified below.
A drain SHALL emit entries
highest-priority first and oldest-first within a priority, SHALL bound one coalesced
delivery by BOTH a line count (8) and a payload size (~800 chars — large enough to be
useful, small enough that an agent TUI renders it rather than folding it into a
paste placeholder the ack could not read), and SHALL indicate that entries were held
back. The queue SHALL
be bounded (200 pending entries). At capacity, a newcomer ranked below every
existing entry SHALL be refused and audited as queue-full. Other admissions may
evict the oldest entry in the lowest occupied priority. Record a successful
eviction only after removing the victim. Entries written by an earlier version
SHALL remain drainable.

#### Scenario: A decision-dense wake overtakes standing warnings

- **WHEN** a `goal-changed` wake is queued behind several `resource·warn` entries
- **THEN** the next drain delivers the `goal-changed` line first

#### Scenario: A backlog cannot become one unbounded paste

- **WHEN** more than 8 entries are due in one drain
- **THEN** at most 8 lines are coalesced into the delivery, it indicates the remainder is
  queued, and the rest are delivered by the following drain

### Requirement: A queued wake is flushed within seconds

A wake queued behind a half-typed HQ draft (or a pane in copy-mode) SHALL be flushed by a
dedicated fast drain no slower than every 3 seconds while `gtmux serve` runs — not on the
resource-sampling cadence. The drain SHALL stay gated on the cheap pending-queue check,
so an empty queue costs no pane capture.

#### Scenario: A knock behind a draft lands promptly

- **WHEN** the user finishes typing in the HQ pane, leaving the box empty with a wake
  queued
- **THEN** the queued wake is delivered within ~3 seconds, without waiting for the
  resource tick

#### Scenario: A quiet queue costs nothing

- **WHEN** the fast drain fires with an empty queue
- **THEN** no pane is captured and no tmux command is run

### Requirement: A wake fires on a prompt fingerprint with an expiry, and a slash command is a user act

A prompt submitted directly into a non-HQ pane SHALL wake HQ with `goal-changed`,
deduplicated on a fingerprint of the FULL cleaned prompt with a 5-minute expiry — an
identical prompt submitted again after the window SHALL wake again (repeating an
instruction is a real event; a permanent dedup is a lost one). The pane's goal (read back
by the `done` wake) SHALL be recorded separately from the dedup fingerprint, so the
expiry cannot churn it.

A submission the user made that carries no prose — a slash command — SHALL still wake,
labelled as DATA (`goal:"(slash-command) /compact"`). Only content the user did not
author — harness-injected blocks, gtmux's own wake lines beginning with `»` echoed back — SHALL
be silent.

#### Scenario: The same instruction, twice, an hour apart

- **WHEN** the user types the same prompt into an agent pane again after the dedup window
- **THEN** a second `goal-changed` wake is delivered

#### Scenario: A duplicate submission inside the window is suppressed

- **WHEN** an identical prompt fingerprint is seen for the same pane within 5 minutes
- **THEN** no additional wake is delivered

#### Scenario: A slash command is a user act

- **WHEN** the user runs a slash command in an agent pane
- **THEN** HQ receives a `goal-changed` wake whose goal is labelled as a slash command

#### Scenario: gtmux's own wake line never reads back as a goal

- **WHEN** a submission consists of injected harness content or a gtmux wake line beginning with `»`
  echoed back
- **THEN** no wake is delivered

### Requirement: A stuck-before-running pane wakes as waiting, not done

The wake protocol SHALL NOT fire a `done` wake for a pane that is idle only because it is
blocked at a startup/permission gate or holds a tracked dispatch's undelivered draft, and
SHALL instead fire a `waiting` wake (kind `startup` / `draft`) so a supervisor is nudged
to unblock it. The `waiting` marker driving that wake SHALL be written by the single
writer (the serve slow-tick), never as a side effect of a read-side radar scan.

#### Scenario: Startup-gate idle fires waiting, not done

- **WHEN** the slow-tick finds a tracked dispatch pane blocked at a startup gate (or
  holding its undelivered draft)
- **THEN** it fires a `» ◆ gtmux·waiting` signal (not `» ▸ gtmux·done`) and records the
  waiting marker so the watchdog escalates the stuck worker

#### Scenario: An incidental Stop does not relabel a stuck pane done

- **WHEN** a `Stop` fires on a pane whose post-Stop screen is a startup gate or a draft
  still holding the payload
- **THEN** no `done` wake is emitted for it

#### Scenario: Quoted gate text neither fires a false waiting nor swallows a real done

The suppression cuts both ways, so an over-broad gate match is expensive twice: it
manufactures a `waiting` knock that repeats until consumed, AND it silently withholds the
`done` of a pane that genuinely finished.

- **WHEN** a pane's screen contains a startup-gate phrase as CONTENT (quoted, diffed or
  discussed) rather than as chrome the agent is drawing
- **THEN** no `waiting` wake is fired for it, and a `done` wake it earns is NOT suppressed

### Requirement: A cleared wait fires a resolved wake on any observed transition

A `resolved` wake SHALL fire whenever a pane transitions from `waiting` to
non-`waiting`, regardless of WHICH hook event (or no hook event) cleared the wait.
Emission SHALL NOT be gated solely on a specific set of hook events: a permission or
question approved in the pane's OWN window, after which the agent simply resumes,
often produces no prompt-submit / resumed / stop hook promptly (an agent may register
no post-tool hook, so the `waiting` marker persists until the turn's eventual stop),
yet the wait HAS cleared and HQ MUST be told so it can retract a stale needs-you.

The single writer (the serve slow-tick) SHALL observe each pane's `waiting` marker
and, on a `waiting → non-waiting` transition it detects, emit ONE `resolved` wake as
a backstop to the hook's event-specific emit. The transition state it tracks SHALL be
written only by that single writer (no read-modify-write race). The hook's immediate
`resolved` emit for the events it already covers SHALL remain as the fast path.

The hook fast path and the slow-tick backstop SHALL be DEDUPED so a single cleared
wait produces exactly ONE `resolved` wake, whichever channel observes the clear
first. The `resolved` wake SHALL be delivered on the acknowledged/retried/deduped
wake channel (the same channel as every other wake), NOT a bespoke best-effort send,
so it is retried on failure and escalates via the broken-channel path rather than
being silently dropped.

#### Scenario: Permission approved in the source window fires resolved

- **WHEN** a pane is `waiting·permission`, the user approves in that pane's own
  window, and the agent resumes with no resolving hook event
- **THEN** the slow-tick detects the `waiting → non-waiting` transition and fires one
  `resolved` wake so HQ retracts any pending chase about that pane

#### Scenario: A clear is announced exactly once

- **WHEN** both the hook fast path and the slow-tick backstop could observe the same
  cleared wait
- **THEN** only one `resolved` wake is emitted (the first observer wins; the other is
  deduped)

#### Scenario: resolved rides the acked channel

- **WHEN** a `resolved` wake's delivery to the HQ pane fails
- **THEN** it is retried on the acknowledged wake channel and, on repeated failure,
  surfaces via the broken-channel escalation — it is never silently lost

### Requirement: Periodic maintenance wakes at standing priority

The periodic maintenance triggers `distill` and `self-check` SHALL be delivered as wake
lines on the same draft-guarded, acknowledged channel as every other class, at
`PriorityStanding` — the lowest priority. They SHALL therefore never be drained ahead of a
decision-dense knock, and SHALL be the first evicted when the wake queue is at its cap,
because a standing condition re-fires on its own cadence while a decision knock does not.
A maintenance trigger SHALL NOT be delivered silently to the feed alone: an event-driven
supervisor with no timer of its own cannot self-initiate a periodic ritual, so a
maintenance record with no knock is a trigger delivered to nobody.

#### Scenario: Maintenance never preempts a blocked agent

- **WHEN** a `distill` wake and a `waiting` wake are queued together
- **THEN** the `waiting` line drains first — the maintenance line waits its turn

#### Scenario: Maintenance is evicted before a decision knock

- **WHEN** the wake queue is at its cap and a new decision-dense wake arrives
- **THEN** a queued `distill` / `self-check` line is evicted rather than the decision wake,
  since the maintenance trigger re-fires on its next cadence boundary

#### Scenario: A due maintenance pass actually reaches the pane

- **WHEN** a maintenance sensor decides a pass is due and an HQ pane is live
- **THEN** a `» · gtmux·distill …` / `» · gtmux·self-check …` line is delivered to that pane,
  not only written to the perception feed

### Requirement: Unconsumed events wake HQ regardless of class

gtmux SHALL maintain a CONSUMPTION WATERMARK for HQ: the event sequence through which HQ
has read the stream. When the end of the stream exceeds that watermark continuously for the
aggregation window (`hqWake.unreadDebounceSec`, default 120 s), gtmux SHALL deliver an
`unread` wake naming the count of unconsumed events and the cursor to pull from, and SHALL
repeat it at `hqWake.unreadRepeatSec` (default 300 s) for as long as the watermark does not
advance. The wake SHALL carry NO severity or importance claim — classification is HQ's
judgment, made after the pull, because it requires context gtmux does not have.

The class SHALL queue at `PriorityStanding`, so it never drains ahead of a decision-dense
knock and is evicted first at the queue cap. Delivery SHALL be suppressed while an
undelivered knock is already queued (it adds nothing HQ will not already act on), without
clearing the standing debt.

Records authored by the HQ pane itself SHALL be excluded from the count: every delivered
wake re-enters the stream as HQ's own submission and its reply as HQ's own turn-end, so
counting them would make the sensor a perpetual source of its own input.

A pane-less lifecycle BLINK SHALL also be excluded from the count: a `SessionStart` with
no pane whose matching pane-less `SessionEnd` from the same agent arrives within a short
pairing window SHALL be excluded, and that end with it. A short-lived child process or
subagent whose hook fires without a pane is not something HQ can act on or attribute, so
it is not a read HQ owes.

gtmux's own AUDIT records (`gtmux:audit:*`) SHALL also be excluded from the count: they
document acts the supervision already performed — a wake it delivered, a send it made — so
counting them would make the trail the loop's fuel, one fresh unread record per delivered
knock. The exclusion is exactly the audit sub-namespace: `gtmux:` control records OUTSIDE
it (maintenance triggers, degradations, reconciles) carry new information and SHALL keep
counting.

The blink exclusion SHALL be defined by that PAIRING, never by the empty `pane` alone. An
empty pane is not a blink signature: it is also carried by every native (non-tmux) agent's
turns and by gtmux's own `gtmux:*` maintenance trigger records, and the `session` field
cannot discriminate because it holds the tmux session name and is empty on every pane-less
record by construction. Those two populations SHALL keep counting — decisively so, because
the class-wake channel fires only for a pane, making the `unread` knock the ONLY channel
they have. A pane-less `SessionStart` that is not quickly matched by an end SHALL keep
counting too: it is a native session coming online.

Excluded records SHALL remain in the stream: the exclusion is from the "owes HQ a read"
tally, never from the log. The supervisor's own delta pull SHALL show the SAME set the
count defines (see "Consumption is HQ's own explicit act"), and any other read SHALL return
them unchanged.

The `unread` line SHALL name the composition of its count — a compact by-source breakdown
alongside the total — so an echo-dominated or single-source accumulation is diagnosable
from the delivered line itself rather than requiring a manual stream read. The breakdown
SHALL be bounded so a wide fleet cannot grow the line past the delivery batch's budget.

The watermark SHALL NOT advance for any reason other than HQ consuming (below). In
particular, delivering a wake SHALL NOT advance it, and — mirroring the maintenance
sensors — the sensor SHALL be a complete no-op when no supervisor pane is resolvable,
since a watermark advanced with no HQ to tell would declare an HQ that arrived moments
later caught up on events it never saw.

On first use, with no watermark recorded, gtmux SHALL adopt the current end of the stream
rather than reporting the entire retained history as unconsumed.

#### Scenario: An unclassified event still knocks

- **WHEN** an event lands in the stream that no wake class claims, and HQ does not consume
  it within the aggregation window
- **THEN** an `» · gtmux·unread  <n> unconsumed │ pull: gtmux events --since-seq <n> --json`
  line is delivered to the HQ pane

#### Scenario: The debt is not cleared by knocking

- **WHEN** an `unread` wake has been delivered and HQ has not consumed the stream
- **THEN** the watermark is unchanged and the knock repeats at the repeat interval

#### Scenario: A burst becomes one line

- **WHEN** twenty events land inside the aggregation window
- **THEN** one `unread` line is delivered, naming the total, rather than one line per event

#### Scenario: No supervisor means no watermark movement

- **WHEN** the sensor runs with no HQ pane resolvable
- **THEN** nothing is queued and the watermark is not advanced, so an HQ that appears later
  is still told about everything that accrued

#### Scenario: HQ's own screen traffic is not a backlog

- **WHEN** the only records past the watermark were authored by the HQ pane (a delivered
  wake echoed back as a submission, and HQ's own reply)
- **THEN** no `unread` wake is delivered

#### Scenario: A pane-less process blink is not a backlog

- **WHEN** the only records past the watermark are same-second `SessionStart`/`SessionEnd`
  pairs with an empty `pane` from a short-lived subprocess
- **THEN** no `unread` wake is delivered, and those records remain in the log — returned by
  `gtmux events --since-seq --all` and by any non-supervisor read

#### Scenario: gtmux's own audit trail is not a backlog

- **WHEN** the only records past the watermark are `gtmux:audit:*` records (delivered
  wakes, supervisor sends, a rotation)
- **THEN** no `unread` wake is delivered, the watermark steps over them exactly as it does
  for pure echo, and the records remain in the log

#### Scenario: A pane-less agent's work is still a backlog

- **WHEN** the records past the watermark are a pane-less agent's turn events, a `gtmux:*`
  maintenance trigger (not audit), or a pane-less `SessionStart` with no matching end in
  the pairing window
- **THEN** they count toward the debt and an `unread` wake is delivered — the blink
  exclusion keys on the Start/End pairing, never on the empty `pane` alone, and the audit
  exclusion keys on the `gtmux:audit:` sub-namespace alone

#### Scenario: The knock names what it counted

- **WHEN** an `unread` wake is delivered for three events from two sources
- **THEN** the line carries a compact breakdown of the count by source alongside the total,
  within the delivery batch's length budget

### Requirement: Consumption is HQ's own explicit act

The watermark SHALL advance only on an act by the supervisor, identified by the same
cwd-keyed role rule the radar uses, widened to the home's TREE: the invocation runs from
the HQ home or from a directory beneath it (`notes/`, `knowledge/`, where HQ lands after
writing). Nobody but HQ works in there, and requiring the home exactly turned the
watermark into something HQ had to remember to earn — reproduced seven times in eight
days as "I pulled, I saw the events, and the same cursor knocked again". Two acts SHALL
count:

- an UNFILTERED `gtmux events --since-seq <n>` delta read, advancing the watermark to the
  highest sequence the read covered — the pull HQ already performs on every wake, so the
  guarantee requires no new discipline of it;
- `gtmux events --ack <seq>`, the explicit writeback for a stream reconciled another way
  (e.g. a full `gtmux digest`), clamped to the end of the stream and monotonic.

A read filtered by `--severity` or `--acts` SHALL NOT advance the watermark, since it
showed HQ a subset; `--all` is not a filter (it shows more, never less). Neither SHALL a
read whose cursor starts AHEAD of the current watermark, since it skipped the range
between, nor a read that reported a sequence gap. All of these remain permitted — they
simply leave the debt standing. An invocation from outside the HQ home's tree SHALL NOT
move the watermark, and SHALL NOT be warned about it.

The supervisor's own delta pull SHALL show the SAME set the count defines: an UNFILTERED
`--since-seq` read run from the HQ home itself SHALL omit the records the tally excludes — the
caller's own pane records, the pane-less blinks, and gtmux's own `gtmux:audit:*` trail —
and SHALL report on stderr how many it withheld, so the omission is never silent. `--all`
SHALL restore the raw view. Both forms SHALL advance the watermark: neither is a
`--severity` filter showing a SUBSET of what HQ owes; one shows exactly that set and the
other a superset of it. A read from a directory beneath the home counts as consumption but
shows the raw view, withholding nothing. Any read that is not the supervisor's SHALL be
returned unchanged.

This exists because the two sets disagreeing was, measured, the largest single cost in HQ
perception: 68.7 % of the records a knock's pull returned were HQ's own, so the median
knock spent an HQ turn reading its own trail to find one new fact.

The caller's own pane SHALL be identified from its environment (`$TMUX_PANE`), never by
resolving the HQ pane through tmux — the read path must stay free of tmux round-trips,
whose wedging has frozen a producer before.

A read from an unrelated cwd SHALL stay silent — a non-supervisor caller owns no
watermark and is not nagged about one. `--ack` keeps its own rule: it is accepted from the
HQ home and the directories beneath it, and refused loudly anywhere else.

#### Scenario: The everyday pull is the writeback

- **WHEN** HQ runs `gtmux events --since-seq <n> --json` from its home after a wake
- **THEN** the watermark advances to the end of what the read returned, and the `unread`
  knock stops

#### Scenario: A filtered read leaves the debt standing

- **WHEN** HQ reads `gtmux events --since-seq <n> --severity important`
- **THEN** the watermark does not move, and the unconsumed events knock again

#### Scenario: A skip-ahead read is not consumption

- **WHEN** HQ reads a delta whose cursor is higher than its own watermark
- **THEN** the watermark does not move, so the range jumped over is not silently dropped

#### Scenario: Only the supervisor can acknowledge

- **WHEN** `gtmux events --ack` is run outside the HQ home
- **THEN** it is refused and the watermark is unchanged

#### Scenario: A read from a subdirectory of the HQ home counts

- **WHEN** an unfiltered `--since-seq` read runs from a directory beneath the HQ home
  (e.g. `knowledge/`, or one level deeper), with no gap and a cursor not ahead of the
  watermark
- **THEN** the watermark advances to the end of what it returned, exactly as from the
  home itself, and the read shows the raw view

#### Scenario: An acts read leaves the debt standing

- **WHEN** HQ reads `gtmux events --since-seq <n> --acts`, with or without `--all`
- **THEN** the watermark does not move: the read showed HQ's own acts, not the fleet

#### Scenario: A bystander's read is not nagged

- **WHEN** an unfiltered `--since-seq` read runs from a cwd unrelated to the HQ home
- **THEN** no warning is emitted and the watermark does not move

#### Scenario: The pull shows the debt, not HQ's own trail

- **WHEN** HQ pulls a delta from its home whose range holds its own wake echo, its own
  reply, a pane-less blink pair, a `gtmux:audit:wake-delivered` record, and one turn-end
  from a worker pane
- **THEN** only the worker's turn-end is printed, stderr names how many records were
  withheld, and the watermark still advances to the end of the range

#### Scenario: --all restores the raw view and still consumes

- **WHEN** HQ pulls the same delta with `--all`
- **THEN** every record in the range is printed, nothing is reported as withheld, and the
  watermark advances

#### Scenario: A bystander's pull is not reshaped

- **WHEN** an unfiltered `--since-seq` read runs from a cwd unrelated to the HQ home
- **THEN** every record in the range is printed — the pull view is the supervisor's view of
  its own debt, and a caller with no debt has no echo to hide

### Requirement: A repeat-until-cleared wake re-checks that it still has something to say

Several wake classes repeat until an ACT clears them, which is correct — a knock is a debt,
not an FYI. Every such class SHALL additionally answer, before each REPEAT, the question its
first knock already answered: has anything changed since I last said this?

A repeat SHALL be suppressed while its FINGERPRINT is unchanged, and any drift SHALL re-arm
it. The fingerprint SHALL be built from WHAT is over the line — the set of breached criteria
— and from observable movement in the world outside the knocked role. It SHALL NOT be built
from the rendered figures: several of those only ever grow, so a fingerprint containing them
drifts by construction and suppresses nothing.

Movement SHALL exclude the knocked role's OWN activity. Counting it would re-arm the alarm
on the very turn that answers it, and that loop is measurable: one night produced 17
`self-rotate` knocks in 10 hours against a completely static fleet, with context climbing
78% → 96% largely on the answer-the-knock turns themselves — an alarm manufacturing its own
evidence. Escalation driven by the role's own work still re-arms, through the breach set.

Because the dangerous direction on an alarm channel is silence, suppression SHALL be bounded
at both ends: a MINIMUM spacing applies even to a changed fingerprint, so a flapping world
cannot produce a flapping alarm; and a SAFETY FLOOR SHALL restate an entirely unchanged
breach eventually, so a standing debt cannot be forgotten. A class MAY be configured with no
floor, which means silence until something changes; that SHALL NOT be a default.

Delivering a repeat SHALL NOT clear the debt. Only the act the class named clears it.

#### Scenario: An unchanged repeat says nothing

- **WHEN** a standing class is evaluated past its minimum spacing, its breach set is
  identical to the last delivered knock's, and no outside movement has been observed
- **THEN** no wake is delivered

#### Scenario: Any drift re-arms

- **WHEN** the breach set changes, or movement is observed outside the knocked role
- **THEN** the next evaluation past the minimum spacing delivers a wake

#### Scenario: The floor keeps a debt from being forgotten

- **WHEN** a breach has stood entirely unchanged for the class's safety floor
- **THEN** one wake is delivered, and the suppression window restarts

#### Scenario: Recovery forgets the suppression

- **WHEN** every criterion falls back under its line
- **THEN** the stored fingerprint is discarded, so a later breach knocks immediately rather
  than inheriting a suppression it never earned

### Requirement: A degraded HQ session wakes itself to rotate

gtmux SHALL observe the health of the SUPERVISOR'S OWN session — the one faculty no other
sensor watches — and SHALL wake HQ when that session is no longer fit to judge. The
observation SHALL be made by the resident serve process, never left to HQ's own initiative:
an event-driven supervisor is not running between wakes and has no timer, so a
self-assessment it must remember to perform is a self-assessment that never happens.

At least three facts SHALL be sensed, any one of which crossing its threshold is a breach:

- **context occupancy** — the session's live context fraction, the same figure `gtmux
  digest` reports as `ctx`;
- **session age** — measured from the session transcript's FIRST message, NOT from when
  gtmux first observed the session, so a serve restart cannot reset an old session's age to
  zero;
- **turn count** — HQ-pane prompt submissions since the current session began.

Thresholds SHALL be conservative by default (context ≥ 75%, age ≥ 12 h, turns ≥ 300) and
each SHALL be independently configurable under `hqWake` (`selfRotateCtx`,
`selfRotateHours`, `selfRotateTurns`), with a non-positive value disabling that criterion
alone.

On a standing breach gtmux SHALL deliver a `self-rotate` wake naming the breached figures,
at `PriorityStanding` — behind every decision-dense knock and evicted first at the queue
cap. It SHALL follow the repeat-until-cleared rule below: `hqWake.selfRotateRepeatSec`
(default 1800 s) is the MINIMUM spacing, a repeat fires only when the breach set or the
fleet has changed, and `hqWake.selfRotateFloorSec` (default 12 h) is the maximum silence
when nothing has changed at all. The wake SHALL be a complete no-op when no supervisor
pane is resolvable.

The debt SHALL clear ONLY when the session actually rotates — observed as a CHANGE of the
HQ pane's agent session id. Delivering the wake SHALL NOT clear it, mirroring the
consumption watermark: gtmux stops asking only when the act it asked for has happened.

#### Scenario: A heavy session knocks

- **WHEN** the HQ session's context occupancy is at or past the configured fraction
- **THEN** a `» ◆ gtmux·self-rotate  ctx <n>% · <age> · <turns> turns │ …` line is delivered to
  the HQ pane

#### Scenario: A healthy session is silent

- **WHEN** every sensed figure is below its threshold
- **THEN** nothing is queued and nothing is written to the event stream

#### Scenario: No supervisor, no alarm

- **WHEN** the sensor runs with no HQ pane resolvable
- **THEN** nothing is queued, and no session-health verdict is reported as a failure — an
  absent supervisor is not a degraded one

#### Scenario: Knocking does not clear the debt

- **WHEN** a `self-rotate` wake has been delivered and the session id is unchanged
- **THEN** the breach still stands; the knock is restated when the breach set or the fleet
  changes, and otherwise at the safety floor

#### Scenario: An age-only breach against a still fleet stops repeating

- **WHEN** the only breached criterion is age (which can never recover), no fleet events
  have occurred since the last knock, and the session id has not changed
- **THEN** no repeat is delivered until the safety floor — a healthy session is not nagged
  by a number that only grows

#### Scenario: A repeat re-arms the moment anything moves

- **WHEN** a suppressed breach is joined by a second criterion, or any fleet event occurs
- **THEN** the next evaluation past the minimum spacing delivers a knock

#### Scenario: Rotation clears the debt

- **WHEN** the HQ pane's agent session id changes
- **THEN** the health window restarts from the new session — age, turns and the knock
  cadence all reset

#### Scenario: One criterion can be disabled without disabling the sensor

- **WHEN** `hqWake.selfRotateTurns` is set to 0 and the turn count is high while context and
  age are low
- **THEN** no wake is delivered, and a later context breach still knocks

### Requirement: HQ rotates itself through gtmux, not through raw tmux

`gtmux hq --rotate` SHALL resolve a live HQ pane and its current agent session ID, then
durably queue one request bound to that pane and session (retrying boundedly if the shared
HQ input lease is momentarily held by a background drain tick, while failing closed if the
lease remains held). The command SHALL say that the
rotation is pending, not completed. The resident serve SHALL submit the agent's reset
input only after the requesting turn ends, the same session's completion evidence is
visible, and the input box is confirmed empty. For Codex, a latest `task_complete` older
than the settled UI is required; a visible composer during `task_started` is insufficient.
The request SHALL survive a serve restart. A duplicate request for the same session SHALL
not submit a second reset. No live HQ pane or unknown old session ID SHALL fail clearly.

It SHALL NOT type into a box that is not confirmed empty. A reset input is pasted and
submitted, so on a box holding an unsubmitted draft the act does not reset a session — it
submits that draft, joined to a slash command, as an instruction. Withholding is the cheap
side: the session id does not change, so the sensor knocks again and the rotation happens
at the next attempt against an empty box.

This exists so the rotation stays inside HQ's role boundary: HQ decides and hands off, gtmux
performs the tmux mechanics, and the HARD role whitelist (HQ runs no concrete command, and
never sends navigation keys into a TUI) is not weakened to make self-rotation possible.

Rotation SHALL leave a durable chain in the journal. Queueing SHALL append
`gtmux:audit:rotate-requested` naming the retiring session. Submitting keys is not success:
only observing a distinct, real successor session ID SHALL append `gtmux:audit:rotate`
with both IDs. A rejected reset or timed-out attempt SHALL append
`gtmux:audit:rotate-failed` with a reason and SHALL NOT claim a new session. When the
health sensor later observes the HQ session id REPLACE a known one (the rotation
settling — or any session change, including a hand-typed reset), it SHALL append
`gtmux:audit:hq-session` naming the successor and the predecessor before the old window
is discarded. A FIRST sighting appends nothing: it replaces no one, nothing is being
lost (the live resume record still names that session), and a healthy first sight
keeping the stream untouched is the sensors' silence discipline. The state files keep
only the current session (unchanged); the journal is where the predecessor chain
survives, so "which session preceded this HQ, and where is its transcript" is a journal
query instead of information destroyed at every handoff.

#### Scenario: Rotation is a gtmux verb

- **WHEN** HQ has brought its board and knowledge base current and runs `gtmux hq --rotate` during its own active Codex turn
- **THEN** gtmux queues the reset without typing, and reports pending; after the turn finishes and the input box is safe, the resident process sends the reset once
- **AND** only a new session ID confirms rotation and restarts the health window
- **AND** that ID SHALL come from the original pane and generation's current session evidence for the retiring agent's driver. Settlement requires a recorded reset-key completion timestamp. A legacy direct client requires the same live client incarnation that supplied an independently verified hook observation, for the original generation after the recorded completion of the reset keys and within the current window. An unbound lifecycle event SHALL NOT establish, extend or confirm the handoff
- **AND** a Claude observation SHALL bind the hook's actual foreground ancestor, including a child launched by the pane shell, to its process birth and original pane terminal. Confirmation SHALL recheck the live foreground and require the same process, terminal and pane generation
- **AND** single-pane foreground checks MAY scope process snapshots to the pane terminal. Missing ancestry requires a full snapshot or an unverified result. Both observations, standard input and the pane identity must still agree.

#### Scenario: The current agent or session evidence is temporarily unavailable after reset

- **WHEN** the sent reset's original pane and generation still match but current agent or session evidence is missing
- **THEN** the request SHALL remain pending in the existing 45-second successor window, or in the existing three-minute handoff window after a verified successor is first observed
- **AND** a deadline tick SHALL consider available current evidence before recording a failure. For Codex, an observed history boundary after the applicable deadline SHALL NOT settle the request. Incomplete evidence SHALL record the phase and available identity reason, with no second reset or new briefing at an expired deadline. Briefing reservation SHALL recheck the clock after any target or composer probe
- **AND** a changed pane, generation or observed different agent SHALL fail immediately. An unavailable generation sample for the original pane may wait within the same deadline and grants no authority

#### Scenario: Rotation never submits what the user is typing

- **WHEN** a pending rotation finds an unsubmitted draft, copy/view mode, or no readable input box
- **THEN** it SHALL keep waiting without typing over user input; if no safe opportunity appears before the queue deadline, it SHALL record a failure without claiming success

#### Scenario: A rejected or lost reset has a failure receipt

- **WHEN** the reset cannot be submitted or no new session ID appears before the settle deadline
- **THEN** gtmux SHALL record a failed rotation naming the old session and reason, and SHALL NOT blindly submit the reset again

#### Scenario: Duplicate pending request

- **WHEN** the same HQ session calls `gtmux hq --rotate` again while its request is pending
- **THEN** the same pending request SHALL be reported without typing or queueing another reset

#### Scenario: Rotation without a supervisor fails loudly

- **WHEN** `gtmux hq --rotate` runs with no live HQ pane
- **THEN** it exits non-zero with a message naming the missing supervisor, rather than
  silently succeeding

#### Scenario: The successor chain survives the handoff

- **WHEN** the health sensor first observes the successor session id after a rotation
- **THEN** a `gtmux:audit:hq-session` record names both ids before the predecessor's
  window is discarded, while a FIRST-ever sighting and an unchanged session id on a
  later tick each append nothing

### Requirement: Wake outcomes are journaled as audit records

Every wake batch's terminal outcome SHALL leave one audit record in the session
journal, so "what did gtmux tell HQ, and what did it fail to tell HQ" are journal
queries rather than reconstructions:

- a CONFIRMED delivery (the drain's ack, or the Enter-only repair confirming)
  SHALL append `gtmux:audit:wake-delivered` carrying the batch identifier and the
  full delivered payload — one record per coalesced batch, never per entry;
- a DROP SHALL append `gtmux:audit:wake-dropped` carrying the dropped line and its
  reason: `evicted` (queue overflow), `unconfirmed` (the ack budget exhausted,
  whether from the drain path or an abandoned Enter repair), or `superseded` (the
  delivery-side revalidation probe found the premise gone — the control trace the
  standing-knock rule already promised).

A requeue below the ack budget, and a revalidation that RE-RENDERS rather than
drops, SHALL write nothing: only terminal outcomes are journaled. Audit records
follow the session-events audit rules: trail, not debt.

The self-rotate sensor's fleet-movement counter SHALL exclude control records
(audit included): gtmux's own bookkeeping is never fleet movement, so a delivered
wake's own audit record can never re-arm the standing knock that produced it.

#### Scenario: A delivered batch is reconstructable from the journal

- **WHEN** a wake batch coalescing three queued lines is confirmed delivered
- **THEN** exactly one `gtmux:audit:wake-delivered` record carries the batch id and
  the full coalesced payload

#### Scenario: Every silent drop now leaves a trace

- **WHEN** a queued wake is evicted at the queue cap, dropped after its final
  unconfirmed attempt, or dropped because its premise died in the queue
- **THEN** a `gtmux:audit:wake-dropped` record names the reason and carries the
  dropped line

#### Scenario: A retry is not a drop

- **WHEN** an unconfirmed batch is returned to the queue below its ack budget
- **THEN** no wake-dropped record is written

#### Scenario: The trail does not feed the standing knock

- **WHEN** wake deliveries append audit records while a `self-rotate` breach stands
- **THEN** those records advance neither the fleet-movement counter nor the unread
  debt, so no knock re-arms on gtmux's own bookkeeping

### Requirement: Remote access changes reach HQ

The serve slow tick SHALL read the tunnel's status (`status/tunnel.json`) and, when a
fresh status moves from connected to `down` or from `down` back to connected, SHALL append
a `gtmux:tunnel` control record at notable severity and deliver one `tunnel` wake naming
the backend and, for `down`, the tunnel's own last error as quoted data. A missing or
stale status, a `connecting` state, and the first sight of a connected tunnel SHALL
produce nothing. The seeded playbook SHALL teach that HQ has nothing to fix here and
relays the change.

#### Scenario: The Direct tunnel loses its server and recovers

- **WHEN** the tunnel's status reads `down` with a resolver error, and later `connected`
- **THEN** HQ gets one `tunnel` wake and one `gtmux:tunnel` record for each change, and
  none while the state holds

### Requirement: Desktop HQ attention enrollment
HQ unread debt, default event pulls, attention checks and history SHALL use the same desktop observation gate. Unselected conversations and events from before the current follow interval SHALL NOT create HQ debt. HQ SHALL NOT opt in conversations on its own.

#### Scenario: Default attention
- **WHEN** a desktop conversation emits lifecycle events with no enrollment
- **THEN** the raw ledger retains metadata but HQ debt and default pulls exclude it

#### Scenario: Observation interval
- **WHEN** the user stops and later reenrolls a conversation
- **THEN** only activity in the new interval is observed and prior records are retained

### Requirement: Automatic wakes preserve a maintenance window
Automatic Codex wakes SHALL freshly verify an exact loaded idle thread before at most one ordinary turn/start attempt. Known busy or unknown input SHALL remain local; uncertain submissions SHALL NOT be automatically replayed. The path SHALL NOT use explicit steering, persistent future queue, resume or fallback. The public protocol has no atomic idle-only precondition: an external turn may start between sampling and submission. Acceptance and an acknowledged turn ID SHALL NOT be represented as proof of a causally new turn, model-read or source-event consumption.

#### Scenario: A rotation is queued while automatic wakes are pending
- **GIVEN** an unsent rotation for the exact HQ pane and durable wake batches
- **WHEN** wake delivery or draining runs
- **THEN** no new automatic batch is claimed, pasted or submitted until the reservation ends
- **AND** existing exact stranded-batch repair and all identity/draft guards remain

#### Scenario: Automatic wakes compete with a Codex successor briefing
- **GIVEN** a Codex reset has been recorded with its startup briefing enabled
- **WHEN** an immediate or periodic drain runs before the existing rotation deadlines
- **THEN** regular wakes, protected Relay attention, and legacy repair input SHALL remain local while the successor is being resolved or its handoff is pending
- **AND** the addressed briefing gets the first safe opportunity, its own native batch and the existing original deadline
- **AND** a temporarily unavailable composer, missing frontend proof, or absent native route before submission SHALL keep the original briefing pending while the original pane generation and durable reservation still match. If the native path ran, only definite non-submission with an eligible hold SHALL return that same briefing to the queue
- **AND** terminal acceptance or uncertainty SHALL NOT authorize replays, and expiry or completed rotation SHALL release the input reservation without repeating reset

#### Scenario: A queued rotation briefing outlives its recipient
- **GIVEN** a sent rotation reserves one startup briefing for its verified Codex successor
- **WHEN** the queue drains, and again at the native submission boundary
- **THEN** the original request SHALL include the recorded completion of the reset keys. The Codex Home, successor session, frontend and pane instance SHALL match and the original confirmation deadline SHALL still be in the future
- **AND** an unbound legacy rotation briefing or a terminal refusal SHALL remain unsent, a possible submission SHALL remain uncertain, and none SHALL be replayed or use keyboard fallback
- **AND** other wakes and Relay attention resume their ordinary submission rules when the reservation ends, and rotation confirmation retains its existing timing rules

#### Scenario: No safe maintenance window arrives
- **WHEN** the existing rotation deadline expires
- **THEN** the original routine failure audit and one independent attention notification request report failure without repeating reset or removing old native queue entries
- **AND** the desktop consumer does not require an agent waiting prompt, offers Jump-only actions and respects notification settings, system permission, stale suppression and Focus; enqueue/center acceptance is not OS presentation proof

#### Scenario: A native outcome is durable but local cleanup is interrupted
- **GIVEN** original A has a pre-submission batch intent with its exact payload, delivery identity and claim fingerprints (device/inode, payload hash and observed ctime generation)
- **WHEN** the process stops after possible native submission and a genuinely new B later arrives
- **THEN** A is retained uncertain or closed from a known terminal result without regrouping or resubmitting it, while B may proceed normally
- **AND** malformed or conflicting recovery evidence does not authorize input or deletion of replacement work; a fresh same-text event is not body-hash deduplicated

#### Scenario: A newer keyed producer writes while the old batch is busy
- **WHEN** A is claimed, a delayed producer publishes newest B in the same key slot, and native delivery refuses while busy
- **THEN** returning A never replaces B; the latest payload and original key/due/priority survive
- **AND** recovery from interrupted no-clobber publication preserves the already-published queue inode and any legitimate producer update

#### Scenario: HQ identity evidence temporarily disappears
- **WHEN** a queued unsent rotation cannot verify its current agent/session/frontend/active identity
- **THEN** it sends no reset, reports a bounded known reason or explicit unknown, and does not claim that a different session was observed
- **AND** repeated missing evidence or a changed diagnostic reason does not extend the first unavailable time or original deadline; persistent unavailability attempts one attention warning after 60 seconds while preserving the same request; only the original 30-minute deadline is terminal
- **AND** exact identity recovery still passes the original completed-turn, draft, active/waiting and target checks; an observed nonempty different session or agent remains a hard refusal

#### Scenario: A file identifier is reused or claim generation changes
- **WHEN** a cleanup candidate has the same device/inode and body but differs from saved ctime evidence
- **THEN** recovery holds without deleting or resubmitting the claim
- **AND** only an observed owned interrupted publication permits its expected metadata change: refused shared queue ownership may carry newest B, while an uncertain parked link must retain the exact original payload and inode

### Requirement: Warning ownership does not replace request expiry
A queued unsent rotation SHALL persist one request-owned identity warning attempt before publishing an attention. It SHALL retain the exact pending request, original CreatedAt and thirty-minute deadline after that warning. A changed diagnostic reason or process reload SHALL NOT repeat the warning or extend either original observation or request time. Exact identity recovery within the original deadline SHALL pass every existing admission guard before advancing at most once. Original expiry SHALL fail without input even if identity first became unavailable less than a minute earlier or has just recovered. Best-effort notification acceptance SHALL NOT be reported as OS display or user reading and an unknown publication SHALL NOT authorize retries.

#### Scenario: Warning followed by exact recovery
- **GIVEN** the same unsent request is identity-unavailable at one second
- **WHEN** it is still unknown at sixty-one seconds, then exactly recovers at sixty-two seconds
- **THEN** the first tick attempts one attention and retains the request without keys; the recovery tick may proceed only through all existing identity, target, draft, active, waiting, completed-turn and lease guards
- **AND** stale ticks, reason changes and reloads do not repeat the warning/reset or extend the original deadline

### Requirement: Persistent native claim incarnation evidence

New keyed entries SHALL have a distinct physical incarnation. Producers may
coalesce text in the still-pending generation while holding the queue write
lock, preserving its due position and identity. A proven collision between
the original claim and a privately owned parked leaf SHALL preserve both
files, pin and intent evidence, and exclude that claim from recovery and new
selection. Other due entries can proceed. Unreadable or unscoped evidence
SHALL hold admission.
Before publishing a native intent or attempting native input, the drainer SHALL create and verify a private same-inode hard-link anchor for each claim and synchronize the anchor directory. The durable intent SHALL retain exact anchor names, payload, delivery identity and observed generation metadata. A naturally unlinked and recreated claim cannot reuse the still-live original inode, independently of timestamp precision. Missing, foreign or unobservable anchors SHALL NOT authorize cleanup or input. Prepared/uncertain outcomes SHALL retain original evidence; known terminal cleanup SHALL retire only verified own references after its claim transition and remove the journal last. Pin admission SHALL stop at 1,600 retained references; recovery SHALL scan at most 200 intents and hold on overflow, with 128 KiB per evidence read. An unknown pre-intent orphan SHALL be retained rather than automatically replayed or removed. These checks apply under the cooperating-writer lease, not as atomic compare-and-unlink against arbitrary same-user replacement of every anchor and journal.

#### Scenario: An uncertain parked batch loses its anchor
- **GIVEN** an original batch has already been parked with an uncertain native result
- **WHEN** its retained anchor is missing or belongs to a different file
- **THEN** recovery protects that exact claim slot without replaying or deleting original evidence
- **AND** valid conflicting batches do not prevent genuinely independent entries from obtaining their own strict admission; malformed or unreadable intent holds the whole channel

### Requirement: Attributable recovery conflicts preserve progress for independent wakes

Recovery SHALL preserve old intent and pin evidence and protect the exact affected queue location. Recovery errors that cannot identify a safe scope SHALL hold new submissions. The producer SHALL give each new physical entry a unique incarnation while coalescing only an eligible unclaimed entry of the same key.

#### Scenario: Two old incarnations collide during parking

- **WHEN** two owned regular files with different identities occupy the known claim and its parked destination
- **THEN** both remain and an independent due wake may be admitted
- **AND** neither conflicting entry is replayed

### Requirement: Managed HQ reports retain a delivery opportunity during decision pressure
A prospective worker report addressed to HQ with exact managed task identity SHALL remain durable and MAY receive one protected native attention opportunity. Reports with exact same-source turn end evidence take priority. Other managed reports allow a short grace interval before they qualify. This opportunity SHALL neither evict nor trim existing decision entries, and SHALL use established identity, rotation, draft and receipt guards. The automation SHALL not infer urgency or instructions from the report body, grant authority, mark it consumed or replay a possibly submitted generation. Unclaimed recent reports that cannot make progress SHALL expose exact pull references through an independent, rate-limited alert.
#### Scenario: A full decision queue and a recent report
- **WHEN** the regular queue is full, a new managed report remains unclaimed, and a verified native input window is available
- **THEN** the report reference can join a guarded delivery without dropping a decision, and the original report remains unclaimed until HQ claims it

#### Scenario: An ordinary retry and a protected report have different groups
- **WHEN** an eligible protected report and a due ordinary retry have incompatible retry groups
- **THEN** the report SHALL use the first verified native window. The ordinary retry SHALL retain its original target, attempt and due time without sharing the report's submission.

#### Scenario: Several reports remain pending
- **WHEN** earlier notices are still rate-limited or a deferred report reaches its next check
- **THEN** unsurfaced references receive bounded notice opportunities, and due rechecks use ordinary reminders without renewing the exact report's native reservation

#### Scenario: Unknown delivery or a blocked input window
- **WHEN** a protected delivery might already have submitted, or HQ cannot safely receive it
- **THEN** its exact evidence is retained, no duplicate delivery is scheduled, and a later independent notice identifies the unclaimed report

### Requirement: Bounded terminal wake evidence and draft-aware retry holds

The HQ wake queue SHALL bound retained terminal files (`.refused`, `.native-uncertain`, `.legacy-uncertain`) by archiving aged or excess entries into a size-rotated private JSONL archive and retiring their `nativeIntent` and `.pin` files. Aged colliding claim slots SHALL archive the older retained file before settling. Native refusals for `InputDraftPresent` or `InputQuestion` SHALL requeue with bounded backoff instead of exhausting into `.refused`.

#### Scenario: Excess terminal wake evidence is archived and unpinned

- **WHEN** retained terminal wake files exceed the retention count or age bound
- **THEN** older entries and uncertain `nativeIntent` records are appended to the bounded terminal archive and their `.pin` and batch files are removed

#### Scenario: Aged colliding slot reconciles cleanly

- **WHEN** recovery encounters a valid `.sending` claim whose target terminal path holds a distinct aged regular file
- **THEN** the older retained file is archived with both digests, the `.sending` claim settles cleanly, and clean recovery can clear `claim-conflict`

#### Scenario: User draft or question holds wake without permanent exhaustion

- **WHEN** native wake delivery is refused with `InputDraftPresent` or `InputQuestion` across more than three retry ticks
- **THEN** the wake remains queued under bounded backoff and delivers once the composer clears

### Requirement: Atomic consumption watermark and outcome tally

HQ's consumption watermark (`consumed-seq`) and tick outcome tally (`tally.log`) SHALL prevent torn reads and lost concurrent updates: `Consumed` SHALL return unset (`-1`) only when the marker file does not exist and `0` when empty or malformed, `Consume` SHALL advance monotonically under an advisory file lock, and `ConsumeTick` SHALL atomically rename `tally.log` under a lock before reading and removing it.

#### Scenario: Concurrent outcome appends survive tick consumption

- **WHEN** a hook appends an outcome to `tally.log` concurrently with `ConsumeTick`
- **THEN** `ConsumeTick` renames and consumes only the claimed batch without deleting outcomes appended afterward

### Requirement: Uncertain native wakes reconcile across reboots and confirmed turns

Hardlinked native wake claims whose mount device ID (`st_dev`) changes across an OS reboot while retaining identical inode, ctime, and SHA-256 with their pin anchor SHALL park and archive cleanly without raising `claim-conflict`.

Uncertain native wakes attested in `events.jsonl` or superseded by a later confirmed wake after a 5-minute settle window SHALL archive into `terminal-archive.jsonl` and clear `submission-unknown` health debt once no uncertain wakes remain.

#### Scenario: Reboot-renumbered claim and superseded uncertain wake settle cleanly

- **WHEN** an interrupted `.sending` or `.native-uncertain` claim has a reboot-renumbered `st_dev` matching its `.pin` inode/SHA-256, or a replaceable uncertain wake is followed by a confirmed wake after 5 minutes
- **THEN** recovery parks and archives the evidence into `terminal-archive.jsonl` and clears `claim-conflict` and `submission-unknown` from `ReadHealth`

### Requirement: Active HQ turns extend queue stall thresholds

While the HQ pane holds a fresh active-turn marker (`< 45 minutes`), queued wakes waiting for the turn to end SHALL NOT trigger `stalled` health alerts at the 10-minute idle threshold.

#### Scenario: HQ executes a 20-minute turn with queued wakes

- **WHEN** HQ has an active turn marker younger than 45 minutes and wakes have waited 20 minutes
- **THEN** `ReadHealth` and `Degraded` do not report `stalled`

### Requirement: HQ wake delivery supports verified DeepSeek Harness terminal bridges
`hqnudge` SHALL identify, guard, and deliver wakes and bound rotation briefings to a live `dsh` (`dst`) HQ pane through its verified `agentclient` native bridge rather than falling back to raw tmux paste or failing identity checks.

#### Scenario: Live wake identity and frame normalization for dsh HQ
- **WHEN** the HQ pane is driven by `dsh` (`dst`) with a verified `agentclient.ForPane` attachment
- **THEN** `liveWakeIdentity` derives a stable target identity from the verified attachment, `foreground` and `receipt` resolve the `"dsh"` driver, and empty-composer checks normalize `dst` chrome via `agentclient.NormalizeFrame`.

#### Scenario: Native wake and rotation-brief delivery for dsh HQ
- **WHEN** a wake batch or bound `RotationBrief` drains into a live `dsh` HQ pane
- **THEN** `prepareNativeWakeFor` delivers through `agentclient.WrapIO` (`/gtmux-send <request_id>` with durable receipt verification) rather than raw tmux paste.

### Requirement: Cold-start baseline anchoring prevents pre-HQ history avalanches

When `gtmux hq` initializes a brand-new HQ home for the first time, it SHALL anchor unset perception and maintenance baselines (consumption watermark, distillation watermark, self-check timestamp, and summary tick cursor) to the current time and latest event sequence so pre-HQ history is never treated as owed work. Existing markers SHALL NOT be overwritten.

#### Scenario: First-time HQ launch anchors unset baselines cleanly

- **WHEN** a user who has accumulated historical events runs `gtmux hq` for the very first time (seeding a fresh HQ home)
- **THEN** unset consumption, distill, self-check, and tick baselines are anchored to `(now, latestSeq)` and any pre-HQ tally is cleared
- **AND** slow-tick maintenance sensors do not immediately fire historical `distill`, `self-check`, `tick`, or `unread` wakes

### Requirement: Startup cooldown defers standing sensors without blocking urgent wakes

On every fresh HQ launch or revive, gtmux SHALL record a startup timestamp and defer low-priority standing and maintenance sensors (`distill`, `self-check`, `mine`, `tick`, `unread`) for 5 minutes, while keeping urgent real-time decision wakes (`waiting`, `asks`, `crash`, `agent-relay`) immediate.

#### Scenario: Standing sensors defer during the startup cooldown window

- **WHEN** HQ has launched or revived within the last 5 minutes
- **THEN** `distill`, `self-check`, `mine`, `tick`, and `unread` sensors defer without firing
- **AND** normal sensor evaluation resumes once the 5-minute cooldown expires

### Requirement: Automatic first-pass transcript mining is bounded

Automatic first-pass transcript mining triggered by the resident slow tick SHALL bound its cold-start lookback to 24 hours and cap appended candidates per automatic pass to the 15 newest leads, while explicit manual `gtmux knowledge mine` CLI runs SHALL retain their configured `--since` window.

#### Scenario: Cold-start automatic mining caps lookback and spool volume

- **WHEN** the resident `mineSensor` runs its first automatic pass on a machine with weeks of historical session logs
- **THEN** it looks back at most 24 hours and appends at most 15 newest candidates to the pending-distill spool

### Requirement: Long-absence recovery switches to snapshot rebuild and audited stale-queue collapse

When unconsumed event debt exceeds 200 events or its oldest unconsumed event is at least 6 hours old (even without a sequence gap), `unreadSensor` SHALL direct HQ to rebuild from `gtmux digest --json` and acknowledge through the scanned max sequence. On HQ start or revive, gtmux SHALL collapse ordinary pending transient wakes older than 2 hours into one summary wake while auditing each collapsed entry as `expired-offline`, leaving urgent, fresh, and protected queue files intact.

#### Scenario: Large or aged unread backlog emits snapshot rebuild guidance

- **WHEN** HQ has more than 200 unconsumed events or an unconsumed event at least 6 hours old with no sequence gap
- **THEN** `unreadSensor` emits an `unread` knock directing HQ to run `gtmux digest --json` and `gtmux events --ack <maxSeq>`

#### Scenario: Stale transient offline wakes collapse with audit while preserving urgent and protected wakes

- **WHEN** `CollapseStaleOnStart` runs with ordinary transient wakes (`done`, `goal-changed`, `new-session`, `tick`, `unread`, `resolved`, `reap-suggest`, standing warnings) older than 2 hours alongside urgent (`waiting`, `asks`, `crash`, `agent-relay`), fresh (<2h), and protected (`.hqrelay`, `.hqwaiting`, `.sending`) entries
- **THEN** only the expired ordinary transient wakes are removed and audited as `expired-offline`, one compact summary wake is queued, and all urgent, fresh, and protected entries remain intact

### Requirement: Exhausted legacy-uncertain wakes do not suppress unread or spin HQ input
Parked `.legacy-uncertain` wake files whose rescue attempts are exhausted or whose attempt record targets a different session MUST NOT suppress the `unread` completeness sensor or force busy-turn recovery spinning every fast tick.

#### Scenario: Exhausted legacy-uncertain file leaves unread active
- **WHEN** a `.legacy-uncertain` file remains parked after reaching `legacyRescueMaxAttempts`
- **THEN** `hqnudge.Pending()` returns `false` and the `unread` sensor continues delivering unread notifications

### Requirement: Cross-agent HQ rotation reserves and authorizes target-agent startup briefing
When HQ rotates across agents (for example `claude` to `codex` or `dsh`), `RotationWindow`, `MatchesRotationBrief`, and `ProcessPendingHQRotation` MUST key handoff reservation, startup briefing authorization, and post-relaunch pane IO on `effectiveTargetAgent()`.

#### Scenario: Claude-to-Codex rotation matches rotation brief
- **WHEN** HQ queues a relaunch rotation from `claude` to `codex` and Codex starts a successor session
- **THEN** `ReserveBrief` is set, `RotationWindow` reports `RotationHandoff`, and `MatchesRotationBrief` authorizes the Codex startup briefing

### Requirement: Symlinked HQ home tree refreshes pull freshness
`insideHQHome()` MUST normalize symlinks on both the working directory and `state.HQHome()`, and `stampHQPull()` MUST authorize via `isHQRead()` so HQ reads from subdirectories or symlinked HQ homes refresh pull freshness.

#### Scenario: Symlinked HQ subdirectory counts as HQ read and stamps pull
- **WHEN** HQ runs `gtmux events` from a subdirectory inside a symlinked `GTMUX_HQ_HOME`
- **THEN** `insideHQHome()` returns `true` and `stampHQPull()` records HQ pull freshness

### Requirement: HQ wake channel auto-dismisses optional CLI feedback surveys safely

When an optional CLI feedback survey with a verified `Skip` or `Dismiss` option blocks the HQ composer across two agreeing frames (not in copy-mode, active, or waiting), gtmux SHALL auto-dismiss it under a bounded cooldown (1/30s, max 3/5m), re-verify an empty composer, journal `gtmux:audit:hq-survey-dismissed`, and report feedback-survey blocks accurately if dismissal cannot proceed.

#### Scenario: Survey blocking queued HQ wakes is dismissed and wakes drain

- **WHEN** HQ has queued wakes or a pending rotation and its pane shows a two-frame confirmed optional feedback survey with `[0] Skip`
- **THEN** gtmux sends the verified dismiss key, re-verifies an empty composer, appends `gtmux:audit:hq-survey-dismissed` (excluded from unread debt), and drains the queued wake or rotation

#### Scenario: Real approval or trust menus are never auto-dismissed

- **WHEN** the HQ pane shows a permission, approval, question, or folder trust menu
- **THEN** gtmux sends no dismiss keys and holds automatic input until the user responds

### Requirement: HQ wake vocabulary includes bounded transient recovery class

`hqwake.ClassHQRecover` (`hq-recover`) SHALL be a registered outcome-priority, attention-grade wake class documented in EN/ZH CLI docs and taught in the seeded EN/ZH HQ playbooks so HQ reconciles board, events, and workspace after an aborted turn.

#### Scenario: Recovery wake class is graded and prioritized consistently

- **WHEN** gtmux builds a `hq-recover` wake line
- **THEN** `PriorityOf` returns `PriorityOutcome`, `GradeOf` returns `GradeAttention`, and both EN and ZH playbooks and CLI docs document `hq-recover`

### Requirement: Proactive neglect and horizon sensors wake HQ with zero-change discipline
The wake protocol SHALL include `stuck·working` (outcome priority, attention grade), `matter·neglect` (standing priority, attention grade), and `horizon·brief` (standing priority, ledger grade), documented in CLI docs and taught in every shipped playbook language. Each sensor SHALL enforce per-episode or 24-hour deduplication, quiet-hour suppression for scheduled briefs, and strict zero-change silence when nothing needs attention.

#### Scenario: Continuously spinning worker alerts HQ once per episode
- **WHEN** a non-HQ pane remains continuously in `working` status past the 25-minute stall threshold
- **THEN** the sensor emits one `stuck·working` wake naming the pane and duration
- **AND** does not re-emit until the pane leaves `working` and starts a new episode

#### Scenario: Horizon brief stays completely silent when nothing needs attention
- **WHEN** a configured `morningBrief` time arrives during non-quiet hours and there are no stale matters, no waiting or spinning panes, no overdue open advice, and no unconsumed events
- **THEN** no `horizon·brief` wake is emitted

### Requirement: Off-Pane Git Hygiene and Opt-In PR/CI Wake Classes
The HQ wake protocol MUST define `git·hygiene` (default-on local read-only Git hygiene and dual-pane same-branch conflict detection) and `pr·watch` (explicitly opt-in `gh` PR/CI probe) with 24h per-finding deduplication and zero-change silence.

#### Scenario: Dual-pane same-branch editing emits git·hygiene wake
- **WHEN** two distinct live panes share the same canonical repository and branch
- **THEN** `AnalyzeGitHygiene` emits a `branch-collision` finding naming both panes without running any remote network git command.

#### Scenario: PR/CI probe remains inert unless explicitly opted in
- **WHEN** `hqProactive.prWatch` is unset or `false`
- **THEN** `prWatchSweep` performs zero subprocess or network calls.

### Requirement: Locked HQ wake paste avoids redundant multi-frame composer sleeps
Once `hqnudge` has confirmed composer reachability under the `hqinput` lock in `drain`, `attemptLegacyWake` and `deliverPayload` SHALL NOT repeat additional two-frame `BoxEmpty` sleeps before pasting the wake batch, keeping hook-triggered wake delivery within short harness hook timeouts.

#### Scenario: Hook-triggered wake drains after a single locked reachability check
- **WHEN** `hqnudge.drain` acquires `hqinput` lock and confirms `ReachEmpty` on the HQ pane
- **THEN** the legacy paste+Enter path delivers the batch without repeating redundant 300ms two-frame sleeps prior to `paste`

### Requirement: Terminal wake and rotation ownership
A terminal wake SHALL require an exact batch receipt for the intended session or an unambiguous history boundary. A quoted continuation SHALL remain draft content. Rotation and bootstrap SHALL recheck the intended target and stable owned text after paste before sending Enter.

#### Scenario: User edits a wake
- **WHEN** an additional paragraph or quoted line appears in the composer
- **THEN** recovery leaves it untouched and cannot use the still-visible draft as a receipt

#### Scenario: Reset is interrupted
- **WHEN** the target changes, copy mode opens or the reset draft changes
- **THEN** no reset Enter or blind repaste follows

### Requirement: Bounded terminal input and visible wake stalls
HQ SHALL bound each terminal paste to 800 UTF-8 bytes including framing, retain whole notices and relay priority, and verify the same target and stable exact draft before any continuation or Enter. Late receipts SHALL stop repair. Folded counts SHALL trigger health reporting for persistent stalls, never input.

#### Scenario: Last entry would fold the batch
- **WHEN** revalidated messages fit separately but their final framed batch would exceed the limit
- **THEN** the receiver gets complete notices within the budget, and deferred messages remain independently deliverable

#### Scenario: Terminal obscures a pending paste
- **WHEN** a recorded attempt remains folded on the same idle terminal and no receipt exists
- **THEN** the operator can see the blockage without another wake, and no key is sent on the strength of a character count

#### Scenario: Reset draft renders late
- **WHEN** the reset target remains unchanged and an empty composer renders the exact command after a delay
- **THEN** the sender can wait for two stable frames before the first Enter and never repeats a possibly submitted command

#### Scenario: A turn starts after repair
- **WHEN** a repair or rescue sends Enter while another batch is queued
- **THEN** end this drain and recheck readiness on a later tick before the next submission

# hq-attention-system Specification

## Purpose
Separate HQ's event awareness from what it reports to the user. This specification
covers event catch-up and degradation, the standing pending-decision view, reporting
thresholds, self-check triggers, and read-time event attribution.

## Requirements

### Requirement: Split feeding-HQ from showing-user

The system SHALL keep HQ's awareness independent of user surfacing: gtmux SHALL
NOT force-type low-value (`routine`/QUIET) event lines into the HQ pane as a way
to inform HQ. HQ's full awareness comes from the session journal itself —
decision-dense events knock (the wake channel), and HQ pulls the complete delta
(`gtmux events --since-seq <n>`) on any knock; there is NO push copy of the
stream. HQ's awareness of an event SHALL be independent of whether the user is
shown anything about it.

#### Scenario: Low-value events reach HQ silently

- **WHEN** a QUIET-tier event (e.g. a resolved wait, a send-landed confirmation)
  occurs while an HQ pane is live
- **THEN** no visible `» gtmux·<class>` line is typed for it, and HQ receives it
  in its next pulled delta

#### Scenario: HQ omniscience is decoupled from user surfacing

- **WHEN** any event occurs while an HQ pane is live
- **THEN** the event is retained in the journal and delivered through HQ's next
  pull regardless of surfacing tier, and only a CRITICAL/NORMAL judgment by HQ
  produces user-visible output

### Requirement: Zero-loss cursor catch-up and gap detection

The pull read SHALL be seq-exact and self-auditing at the moment of consumption:
`gtmux events --since-seq <n>` SHALL return exactly the retained events with
sequence greater than the cursor, oldest first, and SHALL detect a gap — the
first returned event not being cursor+1, a hole inside the returned tail, or an
EMPTY tail while a positive cursor sits behind the sequence counter (the counter
survives the log files, so nothing-retained-yet-behind is the severest loss, not
proof of none) — every time it reads. On a gap it SHALL warn the reader (one
CRITICAL line, separate from the record output so `--json` consumers stay
parseable) to rebuild from a full `gtmux digest` snapshot and then write the
watermark back explicitly with `gtmux events --ack`, suggesting the sequence
COUNTER as the target (with an empty tail the retained maximum equals the
cursor — a no-op suggestion). A cursor of 0 ("everything retained") never
reports a leading gap.

Cursor reads SHALL filter consumed records while scanning, before accumulating
the retained tail. They SHALL NOT build an in-memory copy of consumed history
on each resident tick. Both retained generations, ordering and gap detection
remain unchanged; this does not cap or omit unread events.

#### Scenario: A caught-up cursor over a large retained journal

- **WHEN** thousands of consumed records precede one unread event
- **THEN** the reader retains only the matching tail while scanning, returns that
  event, and preserves the existing gap checks

**A gap read is NOT consumption.** A read that detected a gap SHALL NOT advance
the consumption watermark implicitly — the warning would otherwise get exactly
one chance to be seen before the debt vanished. The debt stands, every
subsequent pull re-warns, and the unread completeness net keeps knocking (a
tally whose only content is a gap still knocks, and is never auto-consumed as
echo), until the reader acks explicitly after rebuilding. The consumption row
`gtmux doctor` reports SHALL show a standing gap as slipped.

#### Scenario: Restart replays missed events

- **WHEN** HQ last acked sequence N and pulls `--since-seq N` while the journal
  has advanced to N+K
- **THEN** the read returns the events with sequence in (N, N+K] and none twice

#### Scenario: A gap triggers reconciliation

- **WHEN** HQ pulls `--since-seq N` and the first retained event after N is not
  N+1 (events rotated away), or the returned tail has a hole
- **THEN** the output carries one CRITICAL warning telling HQ to reconcile from
  a full digest snapshot and then `--ack` — at the moment of the read, not at
  some daemon's startup

#### Scenario: A contiguous read stays clean

- **WHEN** HQ pulls `--since-seq N` and the retained tail is contiguous from N+1
- **THEN** no gap warning is printed and the read counts as consumption

#### Scenario: A gap read leaves the watermark where it was

- **WHEN** HQ pulls `--since-seq N` and a gap is detected
- **THEN** the watermark does not move, the next pull warns again, and only an
  explicit `gtmux events --ack <seq>` (after the digest rebuild) settles the
  debt

#### Scenario: An echo-only gap still knocks

- **WHEN** everything retained past the watermark is HQ's own echo except that a
  sequence hole stands between the watermark and the retained tail
- **THEN** the unread sensor does not auto-advance the watermark and knocks,
  naming the gap and the rebuild-then-ack exit

#### Scenario: An empty tail behind the counter is a gap, not silence

- **WHEN** the journal files are gone (cleanup, disk fault) while the sequence
  counter survives, and HQ pulls `--since-seq N` with 0 < N < the counter
- **THEN** the read warns exactly like any other gap — an empty result is not
  read as "nothing happened"

### Requirement: Degradation is surfaced as CRITICAL

The system SHALL surface a perception-layer degradation to the user as a
CRITICAL condition immediately. Two degradations remain: a broken WAKE channel
(knocks queued but unconfirmed — the `wake-degraded` control record appended to
the session journal at `important` severity, plus one visible HQ-pane nudge and
a desktop notification), and a RETENTION overrun (events rotated away unread —
the read-time gap warning of the catch-up requirement). Recovery SHALL clear
the degradation state without re-alerting on the recovery.

#### Scenario: An outage is announced at once

- **WHEN** wake deliveries stop landing on a live HQ pane
- **THEN** a `wake-degraded` control record lands in the journal (counting
  toward the consumption debt), one visible nudge reaches the HQ pane, and a
  desktop notification fires

#### Scenario: Recovery does not re-alert

- **WHEN** a previously degraded wake channel becomes healthy again
- **THEN** the degradation state clears and no new alert fires for the recovery
  itself

### Requirement: Pending-decision standing view

The ledger SHALL support a first-class "awaiting-commander" disposition, and
the system SHALL provide a standing view of exactly those entries (`gtmux tasks
--pending` — a filter on the existing ledger surface, no new top-level command), with
mark / unmark surfaces on the same command (`--await <id>` / `--resolve <id>
[disposition]`). The view SHALL be the single home of "what is on the commander's
plate": stable ordering, en+zh, and content that changes ONLY when an entry enters,
leaves, or changes state in the pending set. Briefs and reports reference this view
instead of re-printing the list (measured motivation: every brief of a 400+-turn shift
re-printed the same unchanged 「你手上未变: A · B · C…」 list — a persistent view
simulated in a scrolling transcript).

Each entry SHALL carry the free-text `disposition` and the `awaiting-since` /
first-seen / last-update timestamps — additive and optional, so a legacy entry
(including one written when the ledger carried tier/priority/surfaced/archive
fields) still loads. `gtmux tasks --verbose` SHALL add the disposition detail
to the live rows.

The ordering SHALL be TOTAL — the oldest wait first, then pane, then id — so
two reads of an unchanged set cannot differ. Every row renders at attention
grade (`▸`): an entry on the plate is a thing awaiting a decision, which is
not bookkeeping. The view
SHALL NOT render a relative clock (a countdown would churn the output the view
exists to stabilize) and SHALL NOT require a radar scan (it is polled, and the
plate is not a question about pane state).

Membership SHALL be the disposition and nothing else, so setting any other
disposition also removes an entry. The disposition is additive: a legacy
ledger entry without it still loads, none is pending, and marking one requires
no migration.

#### Scenario: The plate has one home

- **WHEN** an attention item is marked awaiting-commander
- **THEN** it appears in the pending view, and remains there unchanged-in-place until its
  state changes (decided, withdrawn, escalated)

#### Scenario: Two reads of an unchanged plate are identical

- **WHEN** the pending view is read twice with no entry entering, leaving, or changing
- **THEN** the two outputs are byte-identical

#### Scenario: Legacy entries are unaffected

- **WHEN** a ledger written before this change is loaded — with or without the
  retired tier/priority/surfaced/archive fields
- **THEN** every entry loads, none is in the pending set, and marking one
  awaiting-commander requires no migration

### Requirement: Attention grades render distinctly on gtmux-owned surfaces

Surfaces gtmux itself renders — at minimum `gtmux events --follow` and the tasks/ledger
views — SHALL render each row's attention grade (decision · attention · ledger, the same
three-value scale the wake lines carry) distinctly: in color when stdout is a tty,
suppressed under `NO_COLOR`, and byte-identical to today's output when not a tty (pipes
and scripts see no change). Color encodes ONLY the grade — consistent with the design
rule that color carries exactly one meaning per surface. The agent-facing pane content
is out of scope here: the composer and agent TUIs cannot carry ANSI color, which is why
the wake line's grade is a glyph (see hq-wake-protocol).

#### Scenario: A tty read scans by grade

- **WHEN** `gtmux events --follow` runs on an interactive terminal
- **THEN** decision-grade rows are visually distinct from attention- and ledger-grade
  rows by color, and the glyph/text content is identical to the uncolored form

#### Scenario: Scripts see no change

- **WHEN** the same command's output is piped, or `NO_COLOR` is set
- **THEN** the bytes carry no escape sequences and match today's format

### Requirement: Surfacing configuration

The system SHALL let the user tune the surfacing threshold. `config.json` SHALL support a
`surfaceTier` (`critical`|`normal`|`quiet`, default `normal` = surface NORMAL and above)
and a `quiet` toggle equivalent to raising the threshold to CRITICAL-only. The system
SHALL provide `gtmux quiet [on|off|status]` as the front door, and SHALL expose the
resolved threshold so HQ gates its prints accordingly. The threshold SHALL NEVER suppress
a degradation CRITICAL.

#### Scenario: Quiet mode raises the bar

- **WHEN** `gtmux quiet on` is set
- **THEN** the resolved surfacing threshold becomes CRITICAL-only and NORMAL items are
  ledger-recorded without a user-visible print

#### Scenario: Default threshold matches today's attention level

- **WHEN** no surfacing config is set
- **THEN** the resolved threshold is NORMAL-and-above

#### Scenario: A degradation is never quieted

- **WHEN** the surfacing threshold is CRITICAL-only (quiet on) and a feed degradation
  occurs
- **THEN** the degradation is still surfaced (it is CRITICAL and cannot be suppressed)

### Requirement: Self-check triggers sensed by gtmux

The system SHALL sense, LLM-free in the slow-tick, when HQ should run a self-check and
raise a `self-check` trigger to HQ (delivered as a journal control record, not counted as
user-facing). A trigger SHALL be raised when: the machine has been idle ≥ ~2 h with no
CRITICAL/NORMAL surfaced AND ≥ ~12 h since the last self-check (the resting-user case); OR
a threshold trips (open ledger entries over a cap, the journal over its rotation ceiling,
or a consumption-watermark gap); OR a daily floor (≥ 24 h since the last self-check).
Triggers SHALL be rate-limited to at most one per hour.

#### Scenario: Resting-user idle trigger

- **WHEN** the machine has been idle ≥ ~2 h with nothing surfaced and it has been ≥ ~12 h
  since the last self-check
- **THEN** gtmux raises a self-check trigger to HQ

#### Scenario: Threshold trigger fires immediately

- **WHEN** the open ledger exceeds its cap or the journal exceeds its rotation ceiling
- **THEN** gtmux raises a self-check trigger without waiting for idle

#### Scenario: Rate limited

- **WHEN** conditions would raise a second self-check trigger within an hour of the last
- **THEN** no second trigger is raised until the hour has elapsed

### Requirement: An event carries the session that produced it

Every lifecycle event SHALL record the agent's own conversation id alongside the pane it
was observed in. The pane can be absent for reasons outside the system's control — an
agent may move a conversation into a process that cannot be tied to a pane — and without
the session id such a record is attributable only by matching its summary prose against
transcripts, which is a heuristic with a real miss rate and not a result that belongs in
an audit trail.

A reader SHALL be able to attribute a pane-less record by LOOKUP: the recorded session
id resolved against the pane bindings. That attribution SHALL happen at read time and
SHALL be rendered distinctly from a pane the event was recorded with, because a binding
says where a conversation lives now, which is a different claim from where the event
happened. The log itself SHALL remain append-only — nothing is rewritten.

#### Scenario: A pane-less record is attributed at read time

- **WHEN** a record has no pane but carries a session id that a pane is currently bound to
- **THEN** the reader reports that pane, marked as attributed rather than recorded

#### Scenario: A recorded pane is never overridden

- **WHEN** a record already names the pane it was observed in
- **THEN** that pane stands, whatever the current bindings say

#### Scenario: Nothing is invented for a record with no session id

- **WHEN** a record predates the session id and carries none
- **THEN** no attribution is reported for it

### Requirement: A reader is told who wrote a prompt

Two prompt submissions on the same pane are indistinguishable by field whether the person
typed the words or the supervisor delivered them: same event, same origin, same severity,
same session id. Only the system's own record of the delivery separates them, and the
supervisor's pull view withholds that record as something it does not owe.

A reader SHALL therefore be told the AUTHOR of a prompt it delivered, without having to
ask for the raw view. The attribution SHALL be worked out at read time by joining the
prompt against the deliveries recorded for that pane, and SHALL be rendered distinctly
from what the record carries, because it is worked out rather than observed.

Only a delivery that REACHED the pane may attribute a prompt; a refused or failed one
never arrived. A delivery SHALL attribute at most one prompt, and a prompt be attributed
to at most one delivery: the one on the same pane, with agreeing words, close to it in
time, the more specific agreement and then the nearer in time winning. Identical words
sent and typed at different times are different prompts, so a delivery SHALL NOT claim a
prompt far from it in time, and a tie between equally good candidates SHALL leave them
unattributed. A prompt that nothing matches SHALL be left unattributed, which is the
reading that is correct when the system cannot tell; it is not proof that the person
typed it.

This SHALL change nothing about what is owed or shown: the delivery trail stays out of the
consumption debt and stays hidden from the default view. It is read for the answer, not
for display.

#### Scenario: A native Codex HQ reply is shown in Chat or Trace

- **WHEN** a prompt has the complete canonical text of a replied, accepted HQ relay receipt in the same Codex home and thread
- **THEN** App and browser readers use the existing HQ sender identity for the first matching source record after request creation, independent of the current pane number
- **AND** earlier history pages use the same source-record association; a later human copy, changed body, missing receipt or wrong home/thread remains unattributed
- **AND** a header alone grants no identity or authority; receipt acceptance is not evidence of agent execution or task completion
- **AND** receipt changes invalidate cached sender presentation without changing the underlying conversation or granting observation/input permissions

#### Scenario: The supervisor's own words

- **WHEN** the supervisor delivers an instruction into a pane and then reads the delta
- **THEN** that prompt is reported as the supervisor's, in the default view, with no flag

#### Scenario: The person's own words

- **WHEN** someone types into the pane directly
- **THEN** the prompt carries no author, because nobody delivered it

#### Scenario: The evidence stays hidden

- **WHEN** the author is reported in the supervisor's pull view
- **THEN** the delivery records it was derived from are still withheld from that view and
  still excluded from the consumption debt

#### Scenario: The same short words, typed and later delivered

- **WHEN** the person types "继续" into a pane, and an hour later the supervisor delivers
  "继续" into the same pane
- **THEN** only the delivered prompt is the supervisor's; the person's earlier one carries
  no author

#### Scenario: Two senders, the same words

- **WHEN** the supervisor delivers "继续" into a pane, and later another agent delivers
  "继续" into it too
- **THEN** each prompt is attributed to the sender that delivered it

#### Scenario: A delivery that never landed

- **WHEN** a delivery into the pane was refused or failed
- **THEN** it attributes nothing, so the person's own line is never credited to another

### Requirement: Codex HQ replies remain source-owned inbox data
Codex HQ replies SHALL remain durable pull-readable records. Automatic coordination SHALL NOT queue full replies, start idle turns or resume conversations. At most one fresh short hint SHALL be admitted per exact eligible active turn; notification acceptance and source fetch SHALL NOT claim model reading or execution.

#### Scenario: Replies accumulate while a source is idle
- **WHEN** HQ saves multiple replies while their source conversation is idle or unsupported
- **THEN** replies SHALL remain available through the source inbox and bounded explicit wait, without creating delayed human turns or altering legacy queued inputs

### Requirement: Machine-enforced quiet hours govern surfacing schedules
`hqsurface` SHALL support an optional `hqSchedule` configuration (`quietStart`, `quietEnd`, `morningBrief`, `eodBrief`, `weekendQuiet`). Inside configured quiet hours (including overnight windows) or enabled weekend quiet, `ResolveThresholdAt` SHALL resolve to `SurfaceCritical` unless overridden by env vars. Critical degradations SHALL never be silenced, and `gtmux quiet status` SHALL show active schedule settings.

#### Scenario: Overnight quiet window enforces critical-only surfacing
- **WHEN** `hqSchedule` configures `quietStart: "23:00"` and `quietEnd: "08:30"` and `ResolveThresholdAt` is evaluated at `02:15` local time
- **THEN** the resolved threshold is `critical`
- **AND** at `10:00` local time with manual `quiet` off, the resolved threshold returns to `normal`

### Requirement: Advice ledger tracks per-category acceptance and throttling
`internal/advice` SHALL compute per-category (`About`) acceptance statistics over a time window, flagging standard categories with at least 5 decided outcomes and acceptance rate below 30% as `ShouldThrottle: true`, subject to the Phase 5 high-harm conservative floor, Dual-Window Hold Gate, and omission recovery rules in `supervisor-agent`. It SHALL also list open advice older than a cutoff timestamp for horizon reviews.

#### Scenario: Repeatedly declined advice category triggers throttle flag
- **WHEN** a standard advice category has 1 `taken` and 4 `declined` outcomes with agreeing short/long windows and zero recent omissions
- **THEN** `StatsByAbout` reports `TakenRate == 0.20` and `ShouldThrottle == true`
- **AND** a category with fewer than 5 decided outcomes, acceptance rate `>= 30%`, short-vs-long window disagreement, high-harm conservative floor (`< 8` decided or `>= 20%`), or a verified recent high-harm omission reports `ShouldThrottle == false`

### Requirement: L2 autonomous actions yield immediately to live commander activity
Before executing an L2 reversible autonomous action, `CheckCommanderYield` / `EnforceCommanderYield` SHALL verify freshness TTL, absence of newer user instructions after `ObservedSeq`, non-busy pane status, clean composer, absence of active human focus, and absence of a contending action lease. Any violation SHALL abort cleanly and append a `gtmux:audit:yielded` (`yielded-to-user`) record.

#### Scenario: User issues a new instruction after HQ planned an L2 action
- **WHEN** HQ invokes an L2 autonomous `gtmux send --l2` or `gtmux reap --l2` planned at `ObservedSeq: 100` and a user instruction lands on the target pane at sequence `101`
- **THEN** `EnforceCommanderYield` returns `Yield: true` with reason `user-instruction-after-plan`, appends a `gtmux:audit:yielded` audit record, and aborts without sending input or reclaiming resources

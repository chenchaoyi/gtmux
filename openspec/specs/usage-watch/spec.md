# usage-watch Specification

## Purpose
Read session token usage and subscription windows, evaluate usage warnings, and
report the local-day token ledger through the CLI and apps.

## Requirements

### Requirement: Deterministic per-session usage extraction

The system SHALL compute, per agent session and without any LLM call, from the
session's own transcript: cumulative input/output tokens, the live CONTEXT
footprint as a fraction of the model window, and a timestamp-based sliding-window
spend RATE (output tokens/min over the recent window). Sessions whose log carries
no usage SHALL degrade to empty fields.

The system SHALL support both shapes agent logs use, because reading one with the
other's arithmetic is silently wrong rather than empty:

- **per-message deltas** (Claude: each assistant message's own usage) — totals are
  the SUM, accumulated incrementally by byte offset so no caller rescans the log;
- **running totals** (Codex: a `token_count` event after each turn carrying the
  session's totals so far) — totals are the LAST reading. Summing them would
  multiply a session's burn by its turn count.

The context window SHALL be taken from the best available source, in order: a
configured per-agent override, a window the log STATES outright (Codex reports
`model_context_window`), then inference from evidence (the smallest known tier ≥
the observed footprint). A snapshot SHALL carry the window it was judged against,
so a later evaluation cannot re-derive a different one.

#### Scenario: Session usage computed from per-message deltas

- **WHEN** a Claude session has assistant messages with usage + timestamps
- **THEN** its usage row reports totals, context fraction, and the recent rate

#### Scenario: Session usage computed from running totals

- **WHEN** a Codex session's log carries `token_count` events
- **THEN** its totals are the last event's, not the sum of every event's
- **AND** its context fraction is measured against the window the log stated

### Requirement: Layered thresholds with ahead-of-time projection

The system SHALL evaluate each session against PER-AGENT-TYPE thresholds from
`~/.config/gtmux/usage.json` (sensible defaults when absent): context fraction,
per-session burn, and per-agent-type aggregate rate. It SHALL also
PROJECT (current + rate × horizon) and flag a session/type whose projection
crosses a threshold BEFORE it is reached. The first breached-or-projected layer
is reported as a compact `usage_warn` string.

A CUMULATIVE quantity SHALL NOT alarm on its total crossing a line. Session output only
ever grows, so such an alarm has no de-assert condition: once true it stays true for the
session's life, and a warning that cannot clear is a permanent label rather than a
warning. Burn SHALL therefore be judged on RATE — the projection, which becomes false
when the rate drops. A session already past the line SHALL still warn while it is
producing, naming the rate, and SHALL fall silent when it stops.

A repeated usage warning for the same pane SHALL be subject to a minimum restate
interval, independent of which LAYER is reported. Layer identity alone is not a dedup: the
first breached layer is reported, so a value dithering around one threshold changes which
layer speaks and every change reads as news. A momentary drop below a threshold SHALL NOT
be treated as a recovery that re-arms the alarm, for the same reason.

#### Scenario: Projected breach warns early

- **WHEN** a session's context is under the warn line but its rate projects
  crossing it within the horizon
- **THEN** its usage row carries a `usage_warn` naming the layer and the ETA

#### Scenario: A stopped session past the burn line is silent

- **WHEN** a session's cumulative output is past its burn threshold but the session is no
  longer producing
- **THEN** no burn warning is reported — the total alone is not an alarm

#### Scenario: A session past the line and still burning warns with its rate

- **WHEN** a session is past its burn threshold and still producing
- **THEN** the warning names the rate, so the condition can be seen to improve

#### Scenario: A dithering value does not re-announce itself

- **WHEN** a session's context crosses back and forth over its threshold within the
  restate interval, changing which layer is reported
- **THEN** at most one warning is delivered for that pane in the interval

#### Scenario: Thresholds are per agent type

- **WHEN** usage.json sets different limits for claude vs codex
- **THEN** each session is judged against its own agent type's layers

### Requirement: Usage over CLI and API

The system SHALL provide `gtmux usage [--json]` (per-session rows + a
per-agent-type rollup) and the additive `GET /api/usage` (bearer-gated), byte-
consistent with the CLI JSON.

#### Scenario: Fleet usage at a glance

- **WHEN** `gtmux usage --json` (or the API) is called
- **THEN** every radar session appears with its usage fields and the rollup
  totals per agent type

### Requirement: Warnings reach the user and the supervisor

A breached or projected threshold SHALL surface as an amber usage MODIFIER on
the radar row (a modifier like errored/bg — never a status), and — when an hq
session is live — as a `usage·warn` WAKE on a newly reported layer, subject to
the per-pane minimum restate interval above (`hqNudge:false` disables).

The wake SHALL ride the single wake channel like every other injection: the declared
`usage·warn` class, the `» gtmux·<class>` signal format, and the channel's draft guard,
ack, and queue. It SHALL NOT be hand-built and typed into the pane directly — that path
had no draft guard, so a warning firing while the user was mid-sentence in HQ appended
itself to their draft AND submitted it.

#### Scenario: Warn nudges the supervisor once

- **WHEN** a session first breaches (or projects into) a layer while HQ is live
- **THEN** one `usage·warn` wake reaches the HQ pane; an unchanged breach is not
  re-nudged

#### Scenario: The warning cannot clobber a half-typed HQ draft

- **WHEN** a usage warning fires while the user is composing in the HQ pane
- **THEN** nothing is typed: the wake queues and lands once the box is empty, like every
  other wake

### Requirement: Subscription-window limits from whatever the agent itself reports

The system SHALL obtain real subscription-window usage as `{label, pctUsed,
resetAt}` per window, from the agent's OWN reporting — authoritative server data,
NOT local estimation and NOT a private endpoint. Absent or unparseable data SHALL
yield no limits for that agent, leaving the rest of usage working.

Agents report it in different places, and the system SHALL use whichever the
agent actually offers rather than assuming one mechanism:

- **A sanctioned command** (Claude): a configurable, cached command
  (default `claude -p "/usage"`), because Claude records nothing about windows
  locally — its transcript holds session COST, and its stats cache holds all-time
  model totals; neither knows a window or a reset.
- **The agent's own log** (Codex): the server's rate-limit response, recorded into
  the session rollout beside the token counts. Reading it costs no process and no
  command. Codex's own `/usage` reports activity history rather than remaining
  quota, so the command mechanism has no counterpart there.

A window SHALL be identified by its DURATION, never by its position in the source
(Codex's `primary` field is observed carrying both the 5-hour and the weekly
window). A window whose reset time has already passed SHALL NOT be reported as
current: a log-derived reading can outlive its own window, and an expired
percentage is unknown rather than low.

Each window SHALL carry which agent's plan it belongs to, in its LABEL as well as
a field — including the first agent's, since an unqualified label beside a
qualified one reads as the general case beside a special one. A consumer acting
on it (the dispatch preflight suggests a cheaper model) thereby acts on the plan
the work will actually bill against.

Each window SHALL also carry its identity as DATA: a `kind` (`hour` | `session` | `day`
| `week` | `month` | `week-all` | `week-model`) and, for a per-model week, the `model`
as the agent spelled it; and a Claude window's printed reset SHALL be resolved to
`reset_unix` in the zone the line named, with the year taken from the clock (a reset is
at most a week ahead, so a time more than a day in the past belongs to next year). Both
are additive: a label of no known shape carries no kind, and a reset of no known shape
carries no epoch. The point is language: the label is the agent's own English, and a
surface reading it in Chinese SHALL word the window from `kind` (`本周（全部模型）`) and
the reset from `reset_unix` (`9月18日 22:59`) — the phone, the menu bar's reader and
`gtmux usage` alike — falling back to the printed words when the data is absent.

#### Scenario: A Chinese reader sees Chinese windows

- **WHEN** Claude prints `Current week (all models): 58% used · resets Sep 18 at 10:59pm (Asia/Shanghai)`
- **THEN** the window carries `kind:"week-all"` and a `reset_unix` for that instant in Asia/Shanghai
- **AND** the phone in Chinese shows `本周（全部模型）` and `9月18日 22:59`, in English the printed words

#### Scenario: Windows read from an agent's log

- **WHEN** a Codex rollout carries a rate-limit block with a 300-minute and a
  10080-minute window
- **THEN** they are reported as that agent's session and week windows
- **AND** a window whose reset has already passed is omitted

### Requirement: An agent whose plan cannot be read says so

A window that has ended is correctly omitted, but omission alone SHALL NOT be the
whole answer. An agent reporting through its own log goes quiet on its own the
moment it is not used: the last reading's windows roll over, every row for that
agent disappears, and nothing distinguishes that from the system having stopped
reading them. On 2026-09-07 an operator read exactly that as a defect.

The system SHALL therefore report, alongside the windows, any agent whose plan is
currently unreadable, naming the agent and the reason as a KEY that surfaces
translate. This SHALL be additive to the existing report so a shipped client that
does not know the field is unaffected.

It SHALL be reported only where the absence is news: the agent must have been used
recently enough that a missing figure means something, taking one week to match the
weekly window itself. An agent with no reading at all SHALL stay silent, since an
operator who does not use it must not be told about it.

A log-sourced agent SHALL be re-read on every path, the cache hit included. Its
source is a local file with nothing to amortise, and caching it both served windows
that had since ended and prevented a rolled-over reading from reporting itself.

#### Scenario: A log-sourced agent's last reading rolls over

- **WHEN** Codex's newest reading was written yesterday and both of its windows
  have since reset
- **THEN** no Codex window is reported as current
- **AND** the report names Codex as unreadable with reason "rolled-over"
- **AND** `gtmux limits` prints a line saying the window has ended and that one
  Codex turn brings the figure back

#### Scenario: An agent that has not been used in a month stays silent

- **WHEN** the newest Codex reading is thirty days old and expired
- **THEN** the report names no unreadable agent

#### Scenario: A fresh cache does not hide a log-sourced agent

- **WHEN** the Claude cache is within its TTL and carries a Codex window whose
  reset has since passed
- **THEN** that stale Codex window is not served
- **AND** the Codex reading is re-read from disk on that same call

#### Scenario: Windows parsed from /usage

- **WHEN** the limits command reports "Current week (all models): 58% used ·
  resets Jul 17 …"
- **THEN** the system records a window {label:"week (all models)", pctUsed:58,
  resetAt:"Jul 17 …"}

### Requirement: Limits are cached, not run per call

The system SHALL cache the parsed limits with a TTL (default 15 minutes, shortened to 5 minutes when any window is near its cap) because
obtaining them spawns a process; it SHALL refresh at most once per TTL on demand
(a `--refresh` flag forces one), and it SHALL NEVER spawn the command once per
`gtmux usage` invocation.

A FAILED run SHALL NOT be cached as fresh, and SHALL NOT be retried on every call
either. The system SHALL record the last attempt separately from the last success and
back off between failures (growing, capped at the TTL), so that a command which keeps
failing costs no more than one that is working. It SHALL bound each run with a timeout,
because the command spawns a real agent session and an unbounded one can be waited on
while the next call starts another beside it. An explicit user refresh SHALL bypass the
backoff. It SHALL run the command in an empty directory of its own, never in the caller's
working directory: the session it starts looks through the directory it starts in, and
`gtmux serve` and the menu-bar app run in `/`, from where it reached protected folders and
macOS asked the user for them in gtmux's name. When that directory cannot be made the
command SHALL NOT run, and the attempt SHALL count as a failure for the backoff. Only one
refresh SHALL run at a time across the processes that share the cache: a caller that finds
one running serves the cache, and a forced refresh waits for it and takes its outcome, a
failure included, without running the command again. When that one-at-a-time lock cannot
be taken at all, no refresh SHALL run. A forced refresh that finds none running SHALL still
bypass the backoff.

#### Scenario: Fresh cache is reused

- **WHEN** `gtmux usage`/`gtmux limits` is called within the TTL of the last run
- **THEN** the cached windows are served without spawning the command again

#### Scenario: A failing command is not retried on every call

- **WHEN** the limits command fails and several callers ask for limits in quick
  succession
- **THEN** the command runs once, the last good windows and their success time are left
  untouched, and further runs wait out a growing backoff

#### Scenario: Recovery clears the backoff

- **WHEN** the command succeeds after a run of failures
- **THEN** the cache is written with a fresh success time and the next failure starts
  the backoff over from its shortest step

#### Scenario: The command never runs where gtmux runs

- **WHEN** `gtmux serve` (working directory `/`) refreshes the limits
- **THEN** the command runs in gtmux's own empty probe directory, so the agent session it
  starts has nothing to look through and asks macOS for nothing
- **AND WHEN** that directory cannot be made
- **THEN** the command does not run at all, and the failure enters the backoff

#### Scenario: Two callers find the cache stale at once

- **WHEN** two callers (say `gtmux serve` and the menu-bar app) find the cache stale at the
  same moment
- **THEN** the command runs once; the second caller serves the cache meanwhile, or, when it
  forced the refresh, waits and takes the first run's outcome, even within the same second
  as the cache and even when that run failed

#### Scenario: A hung command is abandoned

- **WHEN** the limits command does not return within its timeout
- **THEN** it is killed, the call returns the last good snapshot, and the failure enters
  the backoff like any other

### Requirement: Limits surface and warn

The system SHALL surface the windows in `gtmux usage`/`gtmux limits` (+ `--json`
and `GET /api/usage`), and SHALL raise a warning (the amber usage modifier +, when
HQ is live, one `limits·warn` wake through the wake channel, deduped per window) when a
window crosses its configured threshold (default: any weekly window ≥ 85%).

Each window SHALL carry that judgement as data: `tier` is `warn` for a weekly window at or
past the warn threshold and `full` for any window at 100%, and is omitted otherwise. It is
computed when the report is read, from the threshold in force, so a cached snapshot is
judged by the current rule, and the warning line and the tier SHALL use one rule so they
can never name different windows.

#### Scenario: A raised threshold quiets a cached warning

- **WHEN** the cache was saved with a weekly window at 90% under an 85% threshold, and the
  threshold is now 95%
- **THEN** neither the window's `tier` nor the report's warning line flags it, on every
  path that serves the cache

#### Scenario: Weekly window near the cap warns

- **WHEN** a weekly window reports ≥ the warn threshold
- **THEN** `gtmux limits` marks it and one `limits·warn` wake reaches a live HQ,
  at most once per window per crossing

#### Scenario: Each window says where it stands

- **WHEN** the plan reads claude session 95%, claude week (all models) 66%, claude week
  (fable) 88% and codex week 100%
- **THEN** the session and the all-models week carry no tier, the fable week carries
  `warn`, and the codex week carries `full`

### Requirement: Tokens are totalled by local day across every agent

The system SHALL keep a daily token ledger: each usage message in every agent transcript
on the machine SHALL be attributed by its own timestamp to the local day it happened (a
cumulative log contributing the delta between consecutive totals), read incrementally
from a per-file byte watermark under a file lock, retaining a year (366 days). A file's
watermark SHALL be kept while the file exists and could still contribute to a retained day,
even when the file is too old to be scanned, so a session that resumes later is read only
from where it was left. `gtmux usage
--json` and `GET /api/usage` SHALL carry `history`: the last seven local days oldest
first with per-agent counts, `today_out`/`today_in`, `week_out`/`week_in`, and the
seven-day split per agent with the registry's display name. `gtmux usage` SHALL print one
line containing today and this seven-date aggregate.

#### Scenario: Two days of two agents

- **WHEN** a Claude log carries 1,000 output tokens dated yesterday and 2,000 dated today,
  and a previously unread Codex log's first two cumulative totals are 500 → 800 today
- **THEN** `history.today_out` is 2,800, `history.week_out` is 3,800, and the week's split
  reads claude 3,000 · codex 800 (the first 500, then the additional 300)

#### Scenario: Reading twice counts once

- **WHEN** the ledger is updated, nothing is appended, and it is updated again
- **THEN** the totals are unchanged

#### Scenario: A session resumed after days idle is not counted again

- **WHEN** a log counted 10 output tokens on day 1, sat untouched past the scan window while
  the ledger was updated, and gains 20 more on day 10
- **THEN** day 1 still reads 10, day 10 reads 20, and the all-time total is 30

### Requirement: The year at a glance

`history` SHALL also carry `activity` when the ledger knows any day: `since` (the first
day it knows, so "all" names its window rather than claiming a lifetime), `series` (every
day with output, oldest first, empty days omitted), `all_out`, `peak_out` with
`peak_date`, `streak` (consecutive days with output ending today, or yesterday while
today is still empty), `best_streak`, `active_days` and `days_known`.
The calendar SHALL use fixed graphical bands independent of the peak.

#### Scenario: Comparing output over time

- **WHEN** activity is available
- **THEN** every surface draws three figures (today, seven local days, all since), peak,
  streak, daily average, active days and a Monday-first calendar with neutral zero and
  graphical bands starting at 1, 250k, 500k, 1M, 2M, 4M and 8M output tokens.
  Phone, tablet and Mac show a numeric key and a separate wrapping day readout.
  Weekly colors use weekly totals. Terminal glyphs retain the relative peak scale.
  Month labels sit above the grid. The ring marks today until a day is selected.
  Weekly bars and cumulative output use the same series. Phone and iPad fit weeks
  to their width, up to 44 on iPad. The Mac reader shows 44 columns.
  `gtmux usage --activity` fits the terminal width and `gtmux usage` adds a summary
  of total, peak and streak. Older servers without activity retain seven-day bars.

#### Scenario: A day is read off the calendar

- **WHEN** the ledger holds 4.1M on Aug 12 (the peak), 3.5M on Sep 8 and Sep 14, and 450k
  today, Tuesday Sep 15
- **THEN** Sep 15 sits in Tuesday's row of the last column, ringed, at graphical level 2; Sep 8 at
  level 5; Wednesday of the last column is an empty slot; and tapping Sep 8 reads
  「9月8日 · 3.5M · claude 3.3M · codex 200k」

### Requirement: Incremental counters are scoped by agent and session

The usage watcher SHALL key persistent incremental counters by the canonical agent key and
session id together. When the pair-keyed counter is absent, it SHALL read a legacy session-only
counter and write subsequent updates under the pair key.

#### Scenario: Two agents use the same session id

- **WHEN** two agents have sessions with the same opaque session id
- **THEN** their cumulative counters remain separate

#### Scenario: A legacy counter is present

- **WHEN** a pair-keyed counter is absent and the old session-only counter exists
- **THEN** gtmux reads the old counter and persists the next update under the pair key

### Requirement: DSH usage follows native settlement semantics

The system SHALL count DSH v4 provider-reported token buckets from native durable
settlements, replacing a repeated turn/step sample and counting explicit retry
attempts separately. Input and cache traffic SHALL remain distinct; reasoning
output SHALL NOT be added twice. Session and local-day totals SHALL reuse bounded
incremental reads, retain source identity and reject unsupported or ambiguous logs.
Native account observations SHALL never change lifecycle or receipt state.

#### Scenario: A settlement is restated and then retried

- **WHEN** a turn/step usage sample is updated and an explicit retry starts
- **THEN** the update replaces its earlier sample and the new attempt contributes once

### Requirement: Native usage readers distinguish capacity from recorded output

The Mac and mobile readers SHALL group provider-reported quota windows and exact
monetary balances separately from the host-recorded output-token history. They
SHALL label the legacy `history.week_out` aggregate as Last 7 days, including
today and the preceding six host-local dates, in both the detail and its Usage
entry summary. Per-agent token figures SHALL share the same Today / Last 7 days
column labels inside the output-history block. Calendar-week chart buckets SHALL
remain distinct from this seven-date aggregate and from provider reset windows.

Current provider readings SHALL remain primary. Historical quota windows,
unreadable-source reasons, account capability gaps, recorded plan identifiers
and observation times SHALL remain inspectable in an adjacent disclosure that
starts closed. Missing balance or quota data SHALL NOT be shown as a zero.
Currency and decimal balance strings SHALL retain their exact values without
combining different currencies. An ordinary single quota SHALL NOT repeat as a
lead summary; warnings and full windows SHALL remain eligible for that summary.

#### Scenario: One provider has current and historical readings

- **WHEN** a provider reports a current weekly quota and a historical session quota
- **THEN** only the current quota is initially shown in the capacity section
- **AND** the historical value and source details remain reachable by expanding the disclosure
- **AND** expanding or collapsing it does not change output-token totals

#### Scenario: Output is readable without an account balance

- **WHEN** local DSH output is recorded but native account balance is unavailable
- **THEN** the output breakdown still shows the recorded tokens
- **AND** the balance limitation is available in the source disclosure without a fabricated zero balance

### Requirement: Agent-scoped CLI usage and per-agent activity series

`gtmux usage` SHALL accept `--agent <keys>` (repeatable or comma-separated) to filter plan windows, balances, sessions, and history totals to the requested agents, and `History.Activity.Series` SHALL carry per-agent daily output (`by_agent`) alongside Kimi Code transcript token extraction.

#### Scenario: CLI filters usage report to selected agents

- **WHEN** `gtmux usage --agent codex,agy` or `gtmux usage --agent codex --json` runs
- **THEN** only matching agents' windows, balances, sessions, daily totals, and activity metrics are emitted

#### Scenario: Kimi Code wire journal contributes token and context usage

- **WHEN** a Kimi Code `wire.jsonl` records `llm.request` (`maxTokens`) and `step.end` token usage
- **THEN** `usage` attributes input/output deltas and context fraction to `kimi` and marks `kimi` `tokens: true` in `sources`

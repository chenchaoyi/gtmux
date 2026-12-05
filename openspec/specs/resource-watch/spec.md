# resource-watch Specification

## Purpose
Report local resource pressure and per-pane process use, give advisory reclaim
candidates, damp HQ warnings, and bound gtmux's own logs and uploads.

## Requirements

### Requirement: Machine resource snapshot

The system SHALL compute a deterministic, cgo-free snapshot of local resources:
on macOS: disk free and capacity% (via `df` on the WRITABLE data volume — macOS
`/System/Volumes/Data`, falling back to `/` where that is absent, so capacity%
reflects real user usage and not the near-empty read-only system volume), memory
pressure (via `sysctl -n kern.memorystatus_vm_pressure_level`, mapping
1/2/4 to normal/warn/critical; free percentage is sampled separately with
`memory_pressure -Q`), CPU saturation (loadavg ÷ core count), and POWER/BATTERY (via `pmset -g
batt` on macOS: charge %, on-AC vs draining, state, and time-left; `present:false` on a
battery-less host, and the battery object omitted when the command fails, its answer has no
power-source line, or it has a battery line whose charge cannot be read). A source
that is unavailable SHALL degrade to an empty field
without failing the rest.

On Linux, the sampler SHALL use statfs on the gtmux-state filesystem, MemAvailable / MemTotal from procfs (warn below 10%, critical below 5%), and the 1-minute load average divided by accessible CPUs. Battery monitoring is not applicable for this server implementation. Completeness SHALL distinguish a not-applicable battery source from a failed applicable source; missing disk/memory/load readings SHALL NOT clear an existing alarm.

The snapshot SHALL also expose an overall severity `tier`
(`amber` | `red`; omitted when normal) — the worst of the disk/memory/load/battery
tiers — so a consumer can distinguish a soft heads-up from a genuine bottleneck
without re-deriving thresholds. The snapshot's `warn` sentence SHALL be in the
process's language (`GTMUX_LANG`), and the same condition SHALL also be named as a key
(`warn_key`: `disk-low` | `disk-critical` | `memory-warn` | `memory-critical` |
`load-high` | `load-critical` | `battery-low` | `battery-critical`), so a consumer that
speaks another language than the serve (the phone, whose launchd serve has none) words
it from the key and the readings. A LOW battery charge SHALL count toward the warn/tier
ONLY while the machine is drawing from the battery (never on AC), so a plugged-in
laptop is never flagged for its charge level. An exhausted reading SHALL be judged as the
worst tier, never as a missing one: `df` answering 0 free with its capacity is a full
volume, and a charge read as 0% while draining is an empty battery. Only a source that
did not answer is missing.

#### Scenario: Snapshot reflects the machine

- **WHEN** `gtmux resource` is run
- **THEN** it reports disk free + capacity% on the writable data volume, the
  memory-pressure tier, load ÷ cores, the battery (charge % · on-AC/draining · time
  left) when present, and an overall `tier` when not normal

#### Scenario: A draining low battery warns, on AC it does not

- **WHEN** the machine is on battery power and the charge falls below the battery
  amber/red threshold
- **THEN** the snapshot's `warn` names the battery and the overall `tier` reflects it
  (so it rides the existing `resource·warn` nudge to HQ)
- **AND WHEN** the same low charge is seen while plugged into AC
- **THEN** the battery contributes nothing to `warn`/`tier`

#### Scenario: A full disk and an empty battery are readings

- **WHEN** `df` reports 0 free with a capacity, or the battery reads 0% while draining
- **THEN** that resource is at its red tier and the snapshot warns
- **AND WHEN** `df` or `pmset` does not answer at all
- **THEN** that resource contributes nothing, rather than reading as full or empty

#### Scenario: Linux resource completeness
- **WHEN** Linux provides valid disk, available-memory and load readings
- **THEN** the sample is complete without a battery monitor
- **AND** a missing applicable reading prevents alarm recovery

### Requirement: Per-agent resource attribution

The system SHALL attribute resource use to specific agents by walking each radar
pane's process tree from its pane PID and summing RSS and CPU%, surfaced per
digest/usage row — so HQ can see which agent is heavy, isomorphic to token
accounting.

#### Scenario: Heavy agent is identifiable

- **WHEN** an agent's process tree consumes significant RSS/CPU
- **THEN** its digest row carries that RSS/CPU (`rss_mb`, `cpu`), and usage carries it in
  `resource.agents` under the agent's pane id

### Requirement: Actionable reclaim candidates

The system SHALL identify reclaimable processes — heavy processes NOT owned by any
live pane (orphans a prior session left behind, e.g. a leftover simulator runtime
or a still-listening dev server) — each named with its pid and a reclaim hint, so
HQ's advice is executable rather than vague.

The reclaim suggestion SHALL be advisory and clearly marked as a guess, and SHALL be
decoupled from the alarm: the alarm states that the machine is short of a resource and
stands on its own, while the suggestion is a heuristic that has been measured wrong. Its
absence SHALL NOT withhold the alarm, and its being wrong SHALL NOT make the alarm wrong.
A suggestion SHALL be re-read with the alarm before a queued warning is delivered, and a
suggestion whose candidate no longer holds SHALL be dropped (or replaced by the current
one for the same condition) WITHOUT dropping the alarm.

In HQ warning tails, the suggestion SHALL ride a memory or load warning, and SHALL NOT
ride a disk or battery one. It SHALL label sampled RSS as memory use, not as guaranteed
memory or disk savings. The full resource CLI may still show disk status and candidates
in separate sections. Ending a process does not itself delete its disk files; indirect
disk effects depend on current swap use or open references to already unlinked files.
No saving is promised: the relevant resource must be measured before and after any
authorized action. A candidate is advice, not termination authority: verify current
identity, purpose and dependencies within the existing authorized scope. For local
development cleanup, use the existing [storage scope rules](../../../docs/development-storage.md#3-verify-cleanup-scope-before-removing-anything).

A candidate SHALL first survive the question: if this process ends, what ends with it? A
process the running work STANDS ON — the terminal multiplexer every session lives inside,
the system's own resident processes, the agents themselves — SHALL never be offered, whatever
its size and whatever owns it. Ending one frees nothing useful and stops every piece of
work on the machine at once, including whatever is reading the suggestion.

The reason such a process reaches the list at all SHALL be treated as structural rather
than accidental: the list ranks by size and looks for something large that no task claims,
and a foundation process is long-lived, sizeable and claimed by no task precisely because
it is the floor. "Nothing owns it" and "it can be reclaimed" are different statements, and
the more fundamental a thing is the more certainly no task will own it.

#### Scenario: The floor is never a candidate

- **WHEN** a resource warning fires while the terminal multiplexer every session runs
  inside is large and owned by no pane
- **THEN** it is not named as reclaimable

#### Scenario: A real leftover still surfaces

- **WHEN** a stray dev server or simulator runtime is heavy and owned by no pane
- **THEN** it is still named, so the suggestion keeps the half worth acting on

#### Scenario: A disk warning carries no process suggestion

- **WHEN** the disk crosses its amber or red line while a reclaim candidate exists
- **THEN** the warning is delivered with no reclaim suggestion attached

#### Scenario: A memory warning names what the candidate holds

- **WHEN** memory pressure crosses its line and a reclaim candidate exists
- **THEN** the warning carries the candidate's name, its size, and the word for the
  resource that size is measured in

A queued resource warning SHALL be re-validated immediately before delivery, and SHALL NOT
be delivered when the tier it claims has since recovered — a warning is decided when it is
raised but delivered when the channel next can type, and the machine can recover in that
gap. A tier that has WORSENED SHALL still be delivered; understating a live problem is the
harmless direction, and the escalation exemption raises it on the next sample. Recovery
SHALL be judged only from a complete re-read, in which every source answered: a re-read
with a source missing reads as zeros, which is what a healthy machine looks like, so the
warning SHALL be delivered as queued. A warning whose condition has eased but not cleared
(red to amber, or another resource now first) SHALL be delivered as the current condition.

#### Scenario: A recovered warning is not delivered

- **WHEN** a `resource·warn` is queued and the machine returns to normal before the wake
  channel can deliver it
- **THEN** the queued wake is dropped rather than delivered

#### Scenario: A re-read that could not be taken does not drop a warning

- **WHEN** a `resource·warn` is queued and, at delivery, a sampling command fails
- **THEN** the queued wake is delivered as it was

#### Scenario: A dead reclaim hint does not ride the alarm

- **WHEN** a memory warning is queued with a reclaim candidate, and at delivery the warning
  still holds but that candidate is gone
- **THEN** the warning is delivered without the dead suggestion, or with the candidate the
  re-read found for the same condition

#### Scenario: A warning that eased is delivered as it is now

- **WHEN** a disk-critical warning is queued and, at delivery, the disk has recovered to
  the amber tier
- **THEN** the delivered line states the current amber condition, not the critical one

#### Scenario: Orphan named for reclaim

- **WHEN** a heavy process is not under any live pane's tree
- **THEN** it appears as a reclaim candidate with pid + hint

### Requirement: Tick-driven warnings with correct dedup

The system SHALL evaluate resource tiers on the serve tick and emit a
`resource·warn` nudge to a live HQ ONLY from that single-writer tick — never from
a getter invoked by multiple concurrent callers — so a single crossing is nudged
exactly once. Dedup SHALL key on the TIER (normal/amber/red), NOT the exact warning
value: a value that jitters WITHIN the same tier (e.g. disk-free 40→39→38 GB, all
amber) SHALL NOT re-nudge; only a tier crossing nudges. The same single-writer,
by-tier dedup SHALL apply to `limits·warn`.

A tier crossing SHALL additionally be damped against a value dithering ON a threshold,
by three mechanisms:

- **Hysteresis.** A tier SHALL be entered at its configured threshold but left only once
  the sample clears an exit margin (`resource.diskHysteresisGB`, default 2 GB;
  `resource.loadHysteresis`, default 0.15) — e.g. red at under 15 GB free clears only at
  17 GB or more. Memory, whose tier is the kernel's already-discrete pressure level, needs
  no margin. The reported snapshot (`gtmux resource`, digest, `GET /api/usage`) SHALL
  keep reporting the RAW tier: hysteresis governs the alert, not the readout.
- **Confirmation window.** A tier change SHALL commit only after `resource.confirmSamples`
  (default 3) consecutive samples agree on it.
- **Minimum restate interval.** A committed tier SHALL NOT re-nudge within
  `resource.minRestateMinutes` (default 30) of the last nudge — UNLESS it is an
  escalation to a strictly more severe tier, which SHALL always nudge.

`limits·warn`, whose dedup key is a window identity rather than an ordered severity,
SHALL keep the plain by-tier dedup: suppressing a new window's first warning would be a
loss, not a damped flap.

#### Scenario: One crossing, one nudge

- **WHEN** a resource crosses into a warn tier while HQ is live
- **THEN** exactly one `resource·warn` line is delivered

#### Scenario: Intra-tier jitter does not re-nudge

- **WHEN** a resource value changes but stays within the same tier (e.g. disk-free
  drifts 40→39→38 GB, all amber)
- **THEN** no additional nudge is delivered until the tier itself changes

#### Scenario: A value dithering on the threshold does not flap

- **WHEN** disk-free oscillates across the red line (15.1 → 14.9 → 15.1 GB) and load
  oscillates around 1.0× cores
- **THEN** the tier holds until the sample clears the exit margin, and no repeated
  `resource·warn` is delivered

#### Scenario: A brief spike does not commit a tier

- **WHEN** a single sample reads a worse tier and the next samples do not agree
- **THEN** no tier change commits and no nudge is delivered

#### Scenario: An escalation is never suppressed by the restate interval

- **WHEN** a confirmed amber escalates to red within the minimum restate interval
- **THEN** the `resource·warn` for red is delivered immediately

### Requirement: Resource surfaces and pre-flight check

The system SHALL expose `gtmux resource [--json]` and include a resource block on
`GET /api/usage`/digest (snapshot + per-agent + reclaim candidates). Before adding
load — `gtmux hq`/`gtmux new` — the system SHALL warn when a resource is at its red
line.

#### Scenario: Pre-flight red-line warning

- **WHEN** the user spawns a session while a resource is at its red line
- **THEN** the command warns before proceeding

### Requirement: gtmux bounds its own on-disk footprint

The system SHALL bound the disk it consumes for its own logs and upload sink, so a
long-running install cannot fill the volume with its own output. On the serve slow-tick,
gated to run at most once per 30 minutes, gtmux SHALL:

- **Cap the launchd logs.** The always-on `gtmux serve` / tunnel LaunchAgents log to
  `~/.local/share/gtmux/logs/*.stderr` (and legacy
  `{serve,tunnel,selftunnel}.log` in the data root), which launchd NEVER
  rotates. When such a log exceeds a maximum size, gtmux SHALL truncate it to only its most
  recent tail (starting on a clean line boundary), so the file cannot grow without limit
  while the `O_APPEND` writer keeps appending. The old `restore.log` is retired
  by the [diagnostics cleanup](../diagnostics/spec.md), rather than tail-capped.
- **Prune the uploads sink.** The phone-upload directory `~/.local/share/gtmux/uploads/`,
  written on every `/api/upload`, SHALL be pruned: entries older than the retention window
  are deleted, and if the directory still exceeds a total-size cap, the oldest entries are
  deleted until it is under the cap.
- **Age out dead-pane churn markers.** The per-pane ephemeral marker dirs (`frame/`,
  `cpu/`, `goalchanged/`, `sends/`) accumulate a file per pane and never clean up a dead
  pane's leftover. gtmux SHALL delete markers older than a staleness cutoff, and SHALL keep
  a pane's markers while tmux still has that pane, whatever their age: `goalchanged/` and
  `sends/` are written only when something happens, not each sample, so their mtime alone
  does not show a pane is alive. When tmux answers that no server is running, no pane is
  alive and the cutoff alone decides; when tmux cannot be asked at all, no marker is aged
  out until a sweep that can tell which panes are gone. The digest /
  idle-since sources (`resume/`, `usage/`, `usagewarn/`) SHALL NOT be aged out.

The sweep SHALL be best-effort (a missing path or an I/O error is a no-op that does not
disturb the rest of the tick) and SILENT (housekeeping, not a perception event — it emits
no HQ nudge).

Additionally, `gtmux doctor` SHALL surface a `gtmux disk usage` row reporting the total gtmux
state-dir footprint, flagging it amber past a soft threshold and red past a hard one, so a
retention breach (typically a runaway unrotated log) is legible before the disk fills.

#### Scenario: An over-cap launchd log is trimmed to its tail

- **WHEN** a launchd capture (`logs/serve.stderr`, or `serve.log` under an older plist) has
  grown past the maximum size and the hygiene sweep runs
- **THEN** the file is shrunk to its most recent tail (bounded), starting on a clean line

#### Scenario: Stale uploads are pruned

- **WHEN** the uploads dir holds files older than the retention window, or its total size
  exceeds the cap
- **THEN** the old files (and, past the size cap, the oldest files first) are deleted

#### Scenario: A dead pane's stale marker is aged out, a live pane's is kept

- **WHEN** a churn-marker dir holds a stale marker (a dead pane, old mtime) alongside a
  fresh one (a live pane, recently refreshed)
- **THEN** the stale marker is deleted and the fresh one survives

#### Scenario: A fresh, small footprint is left alone

- **WHEN** the logs are under the cap and the uploads/marker dirs are small and recent
- **THEN** the sweep deletes and truncates nothing

#### Scenario: The doctor flags a runaway footprint

- **WHEN** the gtmux state dir grows past the hard threshold (a runaway unrotated log)
- **THEN** `gtmux doctor`'s `gtmux disk usage` row reports it red, pointing at the likely log

### Requirement: Subprocess drilldown and bounded trend history

Per-pane resource attribution SHALL record the pane subtree process count (`procs`) and heaviest process (`top_cmd`, `top_rss_mb`) during the existing process-tree walk on both macOS and Linux. `CurrentResource` SHALL attach an in-memory bounded ring buffer (`history`, at most 24 samples of `{at, mem_free_pct, disk_use_pct, load_ratio}`) without disk writes.

#### Scenario: Multi-process pane exposes heaviest child process

- **WHEN** a live pane's process subtree contains multiple processes (e.g. a shell running `node` and `go`)
- **THEN** `resource.agents[pane]` reports `procs` equal to the subtree count, `top_cmd` equal to the heaviest process basename, and `top_rss_mb` equal to its RSS in MB

#### Scenario: In-memory history stays bounded without disk I/O

- **WHEN** `CurrentResource` samples repeatedly over time
- **THEN** `report.history` retains at most 24 ordered samples in memory and never writes trend files to disk

### Requirement: Cross-surface read-only machine diagnostics

Owner-authorized desktop, mobile (phone and iPad), and Web surfaces SHALL present read-only machine diagnostics from the core `resource` snapshot: language-independent severity highlights, multi-condition summaries, sortable session process lists with subprocess drilldown and pane navigation, and localized orphan hints with copyable commands. Destructive process termination SHALL remain excluded from read-only views, and guest tokens SHALL NOT access host process or orphan details.

#### Scenario: Remote owner inspects heavy pane from Phone, iPad, or Web

- **WHEN** an authenticated owner opens Machine diagnostics in Mobile `UsageSheet` or Web HQ
- **THEN** they see active session processes sorted by RSS or CPU with subprocess summaries, can tap/click a row to jump to that session, and can copy localized orphan cleanup commands without raw markdown backticks

#### Scenario: Guest share token cannot view host processes

- **WHEN** a guest share link accesses the Web or mobile API
- **THEN** `/api/usage` remains owner-only (`403`) and Web HQ does not expose host process or orphan lists

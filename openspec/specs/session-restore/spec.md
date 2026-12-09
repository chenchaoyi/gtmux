# Session Restore Specification

## Purpose

Bring your tmux workspace back after the terminal quits or the machine reboots —
layout, directories, and screen text — driving tmux-resurrect/continuum
deterministically so a large layout is never lost or silently replaced.

## Requirements

### Requirement: Managed direct Codex terminals preserve future scrollback

Direct interactive Codex commands constructed for managed spawn, HQ and standard
restore/adopt SHALL default to `--no-alt-screen`, inserted before subcommands and
session identities. Explicit screen options and custom launcher recipes SHALL
remain unchanged. The resume identity registry/parser SHALL retain compatibility
with older command lines. No running client or global Codex configuration SHALL
be modified; previously unrecorded terminal frames SHALL NOT be claimed recovered.

#### Scenario: A standard Codex conversation resumes after restore

- **WHEN** the saved record names direct Codex and a known session ID
- **THEN** its existing cwd guard and exact session ID are preserved, and its future terminal output uses inline mode
- **AND** a custom wrapper retains its own recipe instead of receiving additional Codex flags

### Requirement: Reattach after quitting the terminal

The system SHALL, when the tmux server is still alive but the terminal was quit,
open one terminal tab per session and attach them (see terminal-jump's restore).

#### Scenario: Tabs gone, sessions alive

- **WHEN** the terminal is quit and `gtmux restore` is run
- **THEN** each tmux session gets an attached terminal tab

#### Scenario: Every unattached session gets its own tab

- **WHEN** restore opens tabs for the unattached sessions
- **THEN** it opens a NEW tab for EVERY one of them and never silently drops a
  session by reusing the current tab for the first (which previously orphaned the
  alphabetically-first session when the current process wasn't a reusable terminal)

### Requirement: Restore tabs in the recorded order

The system SHALL restore terminal tabs in the user's last recorded tab order
rather than tmux's alphabetical `list-sessions` order. The always-on menu-bar app
records the live tab→session order on a slow timer (`gtmux save-tab-order` →
`~/.local/share/gtmux/tab-order`, plain text, one session per line); restore
replays it.

#### Scenario: Tabs come back in your arrangement

- **WHEN** restore opens tabs and a tab-order record exists
- **THEN** sessions present in the record are opened in that order, and any
  sessions not in the record follow in their existing relative order

#### Scenario: No record yet

- **WHEN** no tab-order record exists (e.g. the menu-bar app never ran)
- **THEN** restore falls back to the default order, unchanged

### Requirement: Restore after reboot via resurrect

The system SHALL, when the tmux server is down, start it and DRIVE tmux-resurrect
restore explicitly as a direct subprocess with the server selected by `$TMUX` and
a robust PATH, waiting for the restore to complete rather than racing a fixed timeout.

#### Scenario: Large layout takes time

- **WHEN** restoring a large saved layout that takes longer than a fixed timeout
- **THEN** the system waits until restored sessions settle, then proceeds

### Requirement: Recover when an empty server is already up after reboot

The system SHALL recover the saved layout even when a tmux server is ALREADY
running but missing it — the post-reboot trap where a reopened terminal tab (or
anything) started an empty server before `gtmux restore` ran, which would
otherwise skip the restore. It SHALL drive the restore when an eligible saved
session is missing; when none is missing, it SHALL leave live sessions alone. This is the same
recovery rule specified below in “A running server missing saved sessions has them
restored”.

#### Scenario: Empty server, saved sessions missing

- **WHEN** a server is up whose sessions do not include any of the saved
  sessions, and a real saved layout exists
- **THEN** the system drives the tmux-resurrect restore into the running server

#### Scenario: Sessions already present

- **WHEN** a server is up that already has all the saved sessions (a normal reattach
  after the terminal quit)
- **THEN** the system does NOT re-restore, avoiding duplicate sessions

### Requirement: Observed session closures update pending restore

gtmux serve SHALL use the tmux session-closed event to record a saved session
that has closed while the same tmux server can still prove it is running other
sessions. The record SHALL apply only to the observed server and archive
revision. The pending CLI, menu-bar and remote restore views, and actual gtmux
restoration into that server, SHALL use the same evidence. The original
Resurrect archive remains available as a recovery point.

#### Scenario: Close two sessions before the next save

- **WHEN** two saved sessions close in a surviving tmux server before autosave
- **THEN** both are omitted from pending restore, and restoring a different
  missing session does not recreate them

#### Scenario: Detach, reuse a name, or lose the server

- **WHEN** a session still exists without a terminal client, including a
  same-named replacement
- **THEN** it remains available for reattachment
- **AND** an unrecognized or restarted server, a changed archive revision, or
  unavailable closure evidence cannot turn a saved session into a confirmed closure

### Requirement: Never overwrite a good save

The system SHALL, if a saved layout exists but did not restore, refuse to keep a
bare fallback session as if all is well (which continuum would then autosave over
the good save) — it warns and points at the save instead.

#### Scenario: Restore failed but a save exists

- **WHEN** a save with real sessions exists but the restore produced nothing
- **THEN** the system warns loudly, does not overwrite the save, and surfaces its
  path for recovery

### Requirement: Repair a poisoned `last` pointer

The system SHALL, before booting the server, repair a tmux-resurrect `last`
symlink that points at an empty save (resurrect repoints `last` on any content
change, even a 0-byte race), pointing it at the newest save that has a layout.

#### Scenario: `last` points at an empty save

- **WHEN** `last` is missing or resolves to a save with no window/pane lines
- **THEN** it is repointed to the newest timestamped save that has a layout; a
  `last` already resolving to a real layout is left untouched

### Requirement: Restore scrollback when configured

The system SHALL restore each pane's scrollback (screen text) when
`@resurrect-capture-pane-contents` is on, with `history-limit` controlling depth.

#### Scenario: Scrollback snapshot

- **WHEN** capture-pane-contents is enabled and a restore runs
- **THEN** each pane's prior scrollback comes back as a snapshot

### Requirement: Warn when restoring from a stale save

`gtmux restore` SHALL warn the user when the tmux-resurrect save it is about to restore
is older than one day. The warning names how old the save is and that sessions created
since will not come back, and is written both to the user (stderr) and the restore log.
A fresh or absent save produces no warning. This keeps a silently-broken autosave (a save
that stopped updating) from restoring an ancient snapshot without any signal.

#### Scenario: Stale save at reboot restore

- **WHEN** the tmux server is down and `gtmux restore` resolves a resurrect save whose contents are more than a day old
- **THEN** it prints a prominent warning that the saved layout is N old and newer sessions won't restore, and logs the same, before restoring

#### Scenario: Fresh save restores quietly

- **WHEN** the resolved save is recent (updated within the last day)
- **THEN** no staleness warning is printed and restore proceeds normally

### Requirement: serve backstops the resurrect save

`gtmux serve` SHALL, on its slow tick, trigger a tmux-resurrect save ITSELF whenever a
tmux server is up AND the last resurrect save FILE has gone stale, so that save freshness
does not depend on the periodic autosaver being correctly armed OR on it actually
running. The staleness of the file — never the presence of the autosave trigger in the
multiplexer's status line — SHALL be the criterion. An autosave trigger that hangs off
the status line only fires while a client is attached and redrawing, so a sleeping
machine carries a perfectly-configured trigger and saves nothing; a gate on the trigger's
PRESENCE therefore reads as "handled" during exactly the outages it exists to cover
(measured: 76 gaps in 3.5 days, the longest just under six hours, with the backstop never
firing once).

Where the trigger IS present the system SHALL allow a WIDER (but finite) staleness grace
before stepping in, so an armed autosaver gets the first move. When the last save is
fresh it SHALL do nothing. The save SHALL run as a direct subprocess with `$TMUX` and a
robust PATH (NEVER `tmux run-shell`, which runs in the server's minimal-PATH environment,
exits non-zero, and can poison the `last` pointer with an empty save), and the `last`
pointer SHALL be repaired afterward if a save wrote an empty file. Concurrent backstop
saves SHALL be prevented (single-flight).

A successful backstop attempt SHALL be recorded separately from the last changed
snapshot. When tmux-resurrect finds an identical layout and leaves `last` untouched,
serve SHALL wait its normal backstop interval before trying again. A failed attempt
SHALL retry after a shorter bounded interval, rather than at every serve tick.

The health check that reports autosave status SHALL likewise report the save's observed
AGE, and SHALL flag an armed trigger that has not written the save for a long while
rather than reporting it healthy.

#### Scenario: Backstop fires when an armed autosaver is not actually saving

- **WHEN** the autosave trigger is present in the status line but nothing has written the
  save for longer than the armed grace (the machine slept, or no client was attached)
- **THEN** serve triggers a resurrect save itself, because written into the configuration
  is not the same as running

#### Scenario: Backstop fires when continuum is dead

- **WHEN** no autosave trigger is present and the save has gone stale past the shorter
  interval
- **THEN** serve triggers a resurrect save itself

#### Scenario: Backstop is a no-op when continuum is healthy

- **WHEN** serve's slow tick runs and the last resurrect save was written within the
  applicable interval
- **THEN** serve does not trigger a save — a saver that is working keeps the file fresh,
  and that freshness is itself the interlock against a second concurrent save

#### Scenario: Health check flags an armed trigger that has stopped saving

- **WHEN** the trigger is present, the layout has not changed for hours and no recent successful backstop execution can be verified
- **THEN** the health row reports the snapshot age and recent saving as unconfirmed
- **AND** does not claim that an unchanged layout proves saving stopped

#### Scenario: Successful save retains an unchanged layout
- **WHEN** the backstop's save script exits successfully and the layout is unchanged
- **THEN** serve records completion separately from layout mtime, scoped to the tmux socket/server PID and bounded valid-layout fingerprint
- **AND** doctor accepts that matching success only within the armed grace
- **AND** legacy, failed, future, expired, replaced-layout and different-server receipts do not certify health
- **AND** the receipt makes no claim about pane-content archives or actual restore results

### Requirement: Resume a conversation from the directory it is filed under

When relaunching an agent conversation, `gtmux restore` SHALL resume it from the directory
the conversation is actually filed under, not merely the working directory last observed
for the pane — an agent may change directory mid-session, and resuming from the moved-to
directory fails to find the conversation. For an agent whose transcript store is known
(Claude Code), the system SHALL locate the transcript by session id and take the session's
recorded working directory from the transcript itself rather than decoding the store's
directory name (that encoding is lossy). If no transcript exists for the session id, the
system SHALL SKIP the resume and record why, rather than running a command that can only
report a missing conversation. Agents whose store cannot be inspected SHALL be unaffected.

#### Scenario: The agent changed directory during the session

- **WHEN** a conversation was started in one directory, the agent later changed into a subdirectory, and restore relaunches it
- **THEN** the resume runs from the directory the conversation is filed under, so the conversation is found

#### Scenario: The conversation no longer exists

- **WHEN** a resume record names a session id with no transcript on disk
- **THEN** restore skips that resume and logs the reason, leaving a usable pane instead of an error message

### Requirement: Resume only panes that were running an agent when the layout was saved

`gtmux restore` SHALL decide whether a restored pane gets an agent conversation from the
tmux-resurrect SAVE — the `pane_current_command` / `pane_full_command` it recorded for
that pane — and NOT from the presence of a resume record at the pane's locator.

A resume record is written by the agent's hooks and is never pruned, so it attests only
that an agent ran in that pane at SOME point; treating it as evidence of a live session
made every pane that had ever hosted an agent a permanent resume target. A pane the save
shows sitting at an interactive shell SHALL NOT be resumed into, and a pane with no line
in the save SHALL NOT be resumed into either (restore did not create it). When the save
records a program that is not an agent, the pane SHALL NOT be resumed into. When the save
records something that cannot be identified — no full command, and a
`pane_current_command` that names no known agent (a live Claude Code pane reports its
VERSION there) — the resume SHALL be allowed and the ambiguity logged: silently failing
to bring back a conversation that really was running is the worse failure.

When NO save can be read at all, the gate SHALL be disabled rather than deny every
resume, so a missing save degrades to the previous behavior and not to silence.

The parser SHALL handle both of tmux-resurrect's pane-line layouts. resurrect re-reads its
own dump with a tab-delimited shell `read`, and because a tab is IFS whitespace a pane with
an EMPTY title loses that field, shifting every later field left by one; such lines carry
the pane's pid where the command belongs and a full command computed from the wrong pid.
The directory field's `:` prefix distinguishes the layouts, and the full command on a
shifted line SHALL be discarded.

#### Scenario: A shell pane is left alone

- **WHEN** a restored pane's saved line shows an interactive shell, and a resume record
  exists at that pane's locator from an agent that ran there in the past
- **THEN** restore types nothing into that pane and logs that the save shows a shell

#### Scenario: A live agent pane comes back

- **WHEN** a restored pane's saved line shows an agent command (`claude --resume <id>`)
- **THEN** restore resumes that pane's conversation

#### Scenario: An empty pane title does not disguise a shell

- **WHEN** a saved pane line lost its title field (fields shifted left), so the fixed
  command column holds the pane's pid
- **THEN** the parser reads the shifted layout and still sees the pane's real command,
  so a shell pane on such a line is refused like any other

#### Scenario: Unidentifiable but running

- **WHEN** a saved pane line records no usable full command and a
  `pane_current_command` that matches no known agent
- **THEN** restore allows the resume and logs that the evidence was unclear

### Requirement: Recover the conversation id from the saved command line

When a pane the save shows running an agent has NO resume record at its locator,
`gtmux restore` SHALL take the conversation id from the agent command line the save
recorded for that pane (e.g. `claude --resume <id>`), before falling back to any
directory-based guess. The resume record SHALL still take precedence when present: hooks
keep it current across `/clear` and compaction, whereas the saved command line only knows
the id the process was launched with.

#### Scenario: Missing record, id in the save

- **WHEN** a restored pane was running `claude --resume <id>` at save time and no resume
  record exists for its locator
- **THEN** restore resumes `<id>` into it rather than leaving the pane empty

#### Scenario: The record disagrees with the saved command line

- **WHEN** both a resume record and a saved command-line id exist for the same pane
- **THEN** the record wins

### Requirement: The cwd fallback requires layout-position agreement

When a restored pane's exact locator has no saved resume record and the save recorded no
conversation id for it, `gtmux restore` MAY recover a conversation by a fallback, but ONLY
from a record that shares BOTH the pane's working directory AND its window.pane layout
position (the coordinates tmux-resurrect preserves across a reboot). A directory match
alone SHALL NOT authorize a resume. This is required because many restored panes are plain
shells (editors, extra terminals) that merely sit inside a project directory without ever
having hosted an agent; a directory-only fallback injected a historical conversation into
every such pane, so a single session came back showing several agent conversations that
were never running. Position agreement is necessary but not sufficient: ownership and uniqueness SHALL also
be checked as required by Restore fallback preserves conversation ownership. A pane at a
position no agent ever occupied SHALL recover nothing.

The fallback runs only for panes that already passed the liveness gate above, and because
it is a GUESS — the record it matches was saved under a DIFFERENT locator — it SHALL
additionally refuse records that were last updated more than a fortnight before the save.
The directory compared SHALL be the one the SAVE recorded for the pane when available,
which is the pre-reboot truth; the pane's live working directory is `/` whenever the
directory failed to restore.

#### Scenario: A bare shell pane sharing a project directory is not injected

- **WHEN** a restored pane at a window.pane position that never hosted an agent sits
  in a directory where some other pane once ran a conversation
- **THEN** restore resumes nothing into it, rather than injecting a historical
  conversation from that directory

#### Scenario: A renamed session still resumes at its position

- **WHEN** a pane's exact locator no longer matches (its session was renamed) but exactly one eligible
  conversation remains at an absent original locator, sharing directory and position
- **THEN** restore recovers that conversation into the pane

#### Scenario: A long-abandoned record is not guessed into a pane

- **WHEN** the only record matching a pane's directory and position was last updated
  more than a fortnight before the save was taken
- **THEN** restore recovers nothing into that pane

### Requirement: The restore plan shows what restore will actually do

`gtmux restore --plan` (and its `--json` form, the menu bar's source for the expandable
restore row) SHALL list, per saved session, only the agent conversations that the real
restore would relaunch — applying the same liveness gate and the same
record → saved-command-line → directory-guess order. A conversation the plan lists but
restore would not resume (or the reverse) is a defect: the plan is a promise about what
the restore is about to do.

#### Scenario: The plan does not advertise a phantom

- **WHEN** a saved pane was an interactive shell but a resume record exists at its locator
- **THEN** the plan lists no conversation for that pane

#### Scenario: The plan counts the same conversations restore resumes

- **WHEN** a plan is built from a save and a restore is then driven from that same save
- **THEN** the conversations listed and the conversations resumed are the same set

### Requirement: Only a real conversation may claim a pane's resume record

The system SHALL NOT let a session take over a pane's resume record unless that session
is a real conversation — one whose log yields at least one parsed turn. This is required
because an agent runs parts of its own machinery as SEPARATE sessions in the SAME pane
(a slash command such as `/usage` gets its own session id and fires the same hooks), so a
differing session id is not evidence that the pane changed hands. Recording such a stub
makes the pane's chat history read as empty and, worse, makes restore relaunch the stub
after a reboot instead of the conversation that was running — losing access to the work
through the very record meant to preserve it. A session already recorded for the pane
SHALL always be able to update its own record, and a real conversation SHALL still be
able to take over a pane, so a genuine handover is unaffected. When the recorded
conversation's log no longer exists, the system SHALL allow the claim regardless, since a
record that can never be resumed must not pin the pane.

#### Scenario: A command stub does not steal the pane

- **WHEN** a slash command runs as its own session in a pane already recorded for a live
  conversation
- **THEN** the pane's record still names the live conversation, so chat history and
  restore both continue to point at the work

#### Scenario: A genuine handover still works

- **WHEN** the user starts a new conversation in a pane that was recorded for an older one
- **THEN** the new conversation becomes the pane's record

#### Scenario: The same conversation keeps reporting

- **WHEN** the session already recorded for a pane fires another hook
- **THEN** its record is updated, without inspecting any log

#### Scenario: A record pointing at a vanished conversation is replaceable

- **WHEN** the recorded conversation's log no longer exists on disk
- **THEN** another session may claim the pane, rather than the pane staying bound to a
  conversation that can never be resumed

### Requirement: Restore is defined by a contract, and the contract is executed

The system SHALL define what restore preserves as an enumerated contract, and SHALL verify
each machine-verifiable dimension automatically by saving a known session topology,
destroying the server, restoring, and asserting that dimension. Verification SHALL drive a
real terminal multiplexer rather than a substitute, because the failures being guarded
against arise in the interaction between the system, the save/restore tool and a live
server — the part a substitute removes. Verification SHALL be confined to a private server
and a private save location, so it can never affect the operator's own sessions or saves.
The contract SHALL state which dimensions are NOT machine-verifiable rather than omitting
them, so its coverage is not overstated.

The enumerated dimensions are: the set of sessions; each session's window order and names;
each window's pane layout; each pane's working directory; and the active window and pane
per session. The order of a host terminal's own windows is part of the contract but is NOT
machine-verifiable and remains a manual check.

#### Scenario: A dimension regresses

- **WHEN** a change breaks any machine-verifiable dimension of restore
- **THEN** the verification fails and names the dimension that broke

#### Scenario: Verification cannot harm live work

- **WHEN** the verification runs on a machine with live sessions and existing saves
- **THEN** neither is read, modified, or destroyed

### Requirement: A running server missing saved sessions has them restored

When a server is already running and any eligible saved session is absent from it,
the system SHALL restore the eligible absent sessions. It SHALL NOT require that ALL saved sessions be absent: after a
restart something routinely starts one session on its own, and requiring all-absent made
that the condition under which the remaining sessions were never recovered — permanently,
once the next autosave recorded their absence. Restoring alongside live sessions is safe
because the save/restore tool creates only what does not already exist.

#### Scenario: One session came back on its own

- **WHEN** a running server holds one saved session and is missing the others
- **THEN** the missing ones are restored

#### Scenario: Nothing is missing

- **WHEN** every eligible saved session is already live
- **THEN** no restore is driven

### Requirement: Restore returns you to the window and pane you were on

The system SHALL restore each session's active window and that window's active pane. It
SHALL NOT rely on a mechanism that requires an attached client, because restore runs
headlessly — before any client attaches — and such a mechanism silently does nothing,
leaving every session on its first window regardless of where the user was working. Where a
save records no active window for a session, the system SHALL leave that session alone
rather than selecting a default, since selecting the first window is indistinguishable from
the failure being corrected.

#### Scenario: A session was left on a later window

- **WHEN** a session was saved with a non-first window active
- **THEN** after restore that window is active, and within it the pane that was active

#### Scenario: The save records no active window

- **WHEN** a save marks no active window for a session
- **THEN** no window is selected for it

### Requirement: The layout backstop never runs alongside the autosaver

The system SHALL NOT run its own layout save CONCURRENTLY with the periodic autosaver:
two save runs over the same files have produced duplicate save files and a truncated
pane-contents archive — the system corrupting the very save restore depends on — and
corrupting the save is strictly worse than the staleness the backstop guards against.

The interlock SHALL be the save's own FRESHNESS, not the autosaver's configuration. An
autosaver that is running keeps the save fresh, so a staleness-triggered backstop never
wakes beside it; an autosaver that is merely ARMED has been measured saving nothing for
hours, so treating "armed" as "running" disables the backstop during exactly the outages
it exists for. Where a trigger is present the system SHALL additionally (a) allow a wider
staleness grace before stepping in and (b) YIELD briefly and re-check the save before
running it, standing down if the autosaver saved in the meantime — the one moment both
plausibly fire together is a wake from sleep, when the status line redraws and the
service's tick resumes at the same instant.

The system SHALL also invoke the save script in its QUIET mode, because its default mode
paints a progress message into the multiplexer's message line on every attached client
and forks an extra process to animate it, producing recurring on-screen noise with no
visible cause.

#### Scenario: The autosaver is armed

- **WHEN** the periodic save trigger is present and saves are still landing
- **THEN** the system does not save the layout itself

#### Scenario: The autosaver is missing

- **WHEN** the periodic save trigger is absent and the save has gone stale
- **THEN** the system saves the layout itself, without printing to the message line

#### Scenario: The autosaver saves during the grace window

- **WHEN** the system has decided to step in for an armed autosaver and that autosaver
  writes the save during the yield
- **THEN** the system stands down instead of running a second, concurrent save

### Requirement: A restore names the moment it is restoring

`gtmux restore` SHALL, on every restore, state WHICH saved moment is coming back — the
save's clock time and its age — to the user and to the restore log.

The existing day-scale staleness warning is not sufficient for this, because the loss
that costs work is invisible at that resolution: a save 37 minutes old passes every
threshold and still omits everything done in those 37 minutes. Naming the moment turns
"restore broke my layout" into "the layout I am restoring is the one from 09:57".

#### Scenario: A recent save still says how recent

- **WHEN** restore resolves a save written 37 minutes ago
- **THEN** it prints the save's time and age, even though no staleness warning applies

#### Scenario: No save, no note

- **WHEN** no resurrect save can be resolved
- **THEN** no age line is printed

### Requirement: A restore verifies the layout it restored

After a successful restore, the system SHALL compare each SAVED window's pane count and
arrangement against the window that came back, and SHALL report every window that
differs — to the restore log in full, and to the user as a bounded summary.

Neither side of the restore reports this today: the system confirmed only that session
NAMES came back, and the restore plugin applies window properties with its errors
discarded, so a window whose pane count no longer matches the save is refused a layout by
the multiplexer ("have 3 panes but need 2") and silently keeps a default arrangement.
Two windows failed this way (2026-08-15, 2026-08-18) and neither produced a single line
of evidence.

The comparison SHALL be made on a NORMALIZED layout — removing the checksum, active/index
metadata, and per-pane numbers across both legacy tmux checksum layouts (tmux 3.7 and earlier)
and tmux 3.8+ V2 JSON layouts (`{"V":2,"L":...}`) into one canonical geometry form — because a
restarted server reissues pane ids and a tmux upgrade may switch layout encoding, so a raw
comparison would report unchanged windows as drifted. Pane-count drift SHALL be reported in preference to
arrangement drift for the same window, since a pane-count mismatch is the CAUSE of most
arrangement drift rather than another symptom. A saved window with no live counterpart
SHALL be reported; a LIVE window the save never had SHALL NOT be (sessions created after
the save are normal, and reporting them would bury the signal).

#### Scenario: A window comes back with the wrong number of panes

- **WHEN** a window recorded with 2 panes comes back with 3
- **THEN** the restore names that window and both pane counts, on the terminal and in the
  restore log; the terminal labels backup/current counts, names the extra pane count,
  provides a command to open the window and advises checking which panes are still
  needed before closing any. It SHALL NOT claim the extra pane is safe to close or
  infer which layout was applied from the count alone.

#### Scenario: A faithful restore says nothing

- **WHEN** every saved window comes back with the same pane count and arrangement — pane
  ids renumbered by the new server notwithstanding
- **THEN** no drift is reported

#### Scenario: A session created after the save is not drift

- **WHEN** the running server has a session the save never recorded
- **THEN** it is not reported as drift

### Requirement: Pane-keyed state is reconciled with the panes that exist

The system SHALL drop pane-keyed state records whose panes the multiplexer no longer has
— on completion of a restore, and periodically while `gtmux serve` runs.

A pane id is a per-server SEQUENCE NUMBER, not an identity: restarting the server
reissues it from the start, so a record that outlives its pane does not merely go stale,
it begins describing whichever pane inherited its number. Measured after one reboot:
50/52 enrollment records, 27/29 goal records, 31/32 send records and 93/103 wake records
named panes that had not existed for up to two weeks, while live panes carried those
numbers — producing one session's instructions attributed to another's pane, and a
two-week-old undelivered dispatch record steering a screen-scrape of an unrelated
project's pane into a fabricated alarm.

The sweep SHALL cover every pane-keyed family, SHALL delete only files whose NAME is a
pane id, and SHALL refuse to run on an EMPTY live-pane set (an unreadable pane query must
read as "unknown", never as "no panes exist"). Records keyed by LOCATOR or by
conversation id — the resume records restore itself depends on, and usage records — SHALL
NOT be touched.

An undelivered dispatch record older than a fortnight SHALL keep its ledger truth (the
goal really never landed, and status views SHALL keep saying so) but SHALL NO LONGER
drive live judgments about the pane id it names.

#### Scenario: A reboot's reissued pane ids do not inherit old records

- **WHEN** a restore completes on a freshly started server
- **THEN** pane-keyed records naming panes that no longer exist are removed before any
  conversation is brought back

#### Scenario: A failed pane query reaps nothing

- **WHEN** the live-pane set cannot be read
- **THEN** no records are removed

#### Scenario: Conversation records survive

- **WHEN** the sweep runs at the moment every pane is gone
- **THEN** resume and usage records are untouched, because restore reads them precisely
  then

#### Scenario: An ancient undelivered dispatch stops steering its pane

- **WHEN** a dispatch record that never delivered is older than the shelf life and its
  pane id has been reissued
- **THEN** it no longer triggers a screen-classification of that pane, while status views
  still report the dispatch as undelivered

### Requirement: The tmux server restore creates answers for itself

macOS attributes a file access to the process tree's root application, fixed at creation
and unchanged thereafter. A tmux server created as a child of the menu-bar app therefore
lends that app's name to everything inside it — every agent, and every command those
agents run — for as long as the server lives.

The system SHALL create the boot tmux server with an identity of its own rather than the
caller's, so that work done by a user's agents is attributed to the agents' own process
tree and not to gtmux.

This SHALL apply only where the attribution is actually wrong. A restore started from a
terminal is already attributed to that terminal, which is the application the user
launched and therefore the honest answer; only a caller that knows itself to be an
application asks for the detour, since the system cannot read its own attribution without
privilege.

A server created this way SHALL be given the environment it needs EXPLICITLY, because a
process created this way inherits none of the user's — measured as a bare system path and
no language at all. The path is what fails visibly today: without it nothing the server
starts can find tmux, git or any agent binary.

Restoring the working set takes precedence over the attribution: if the system cannot
create the server with its own identity, it SHALL create it the previous way rather than
fail. A working set that returns under the wrong name is better than one that does not
return.

#### Scenario: A permission prompt raised by an agent's own work

- **WHEN** an agent running in a restored server touches data macOS protects
- **THEN** the prompt names the agent's own process tree, not gtmux

#### Scenario: A restore started from a terminal

- **WHEN** the restore is not started by an application that identifies itself as one
- **THEN** the server is created exactly as before

#### Scenario: The server can still find the tools

- **WHEN** a server is created with its own identity
- **THEN** it holds the caller's search path, so the agents and tools it starts resolve

#### Scenario: The privileged path is unavailable

- **WHEN** the server cannot be created with its own identity
- **THEN** the server is created as before and the restore proceeds

### Requirement: A conversation resumes the way it was started

An agent is not always launched by its own name. A user's environment may put a wrapper
in front of it — one that supplies configuration, credentials or a network the plain
binary does not have — and a resume that ignores this brings the conversation back as a
different thing, or not at all.

The system SHALL record how an agent was launched, alongside which agent it is and where
it was running, and SHALL reproduce that command when resuming the conversation. Where no
launch command was recorded, it SHALL fall back to the agent's generic resume form, so a
record written before this existed resumes exactly as well as it did.

Recording a command SHALL NOT widen what is resumable: the decision about whether a saved
pane ran an agent is unchanged, and a recorded command is replayed only for a pane that
decision already accepts.

#### Scenario: An agent behind a wrapper

- **WHEN** a session was started through a wrapper and is later resumed
- **THEN** it is resumed through that same wrapper

#### Scenario: A record from before this existed

- **WHEN** a resume record carries no launch command
- **THEN** the agent's generic resume form is used, as before

#### Scenario: A pane that ran no agent

- **WHEN** the saved layout shows a pane was a plain shell
- **THEN** nothing is resumed into it, whatever any record remembers

### Requirement: Restore fallback preserves conversation ownership
Before resuming any shell pane, the system SHALL reserve conversation IDs bound to live non-shell panes. A cwd/position fallback SHALL NOT select a record whose original locator still exists in the saved layout or live topology. It SHALL accept only one distinct unreserved conversation and SHALL refuse multiple candidates rather than choosing by recency. A skipped fallback SHALL be reported to the user and diagnostics; the restore plan SHALL use the same locator and ambiguity rules. Exact and saved-command matches SHALL retain priority over guesses.

#### Scenario: Ownership changes while an earlier pane starts
- **WHEN** a queued fallback is no longer uniquely attributable to its original available record at dispatch
- **THEN** neither native nor compatibility recovery writes to the queued target

#### Scenario: A queued wrapper target changes foreground
- **WHEN** the target pane cannot be verified at the same locator with a shell in the foreground just before a compatibility dispatch
- **THEN** the attempt reports a changed target and sends neither text nor Enter

#### Scenario: Another client already owns the conversation
- **WHEN** a restored shell shares cwd and position with a running pane's recorded conversation
- **THEN** no resume command for that conversation is typed into the shell

#### Scenario: Two old conversations could match
- **WHEN** two distinct eligible conversations remain after ownership exclusions
- **THEN** restore skips the fallback and names its ambiguity instead of choosing the newest

#### Scenario: The original locator still exists
- **WHEN** a record belongs to another locator still in the saved layout, even if that pane is an idle shell
- **THEN** it cannot be interpreted as a renamed session

#### Scenario: A unique rename remains recoverable
- **WHEN** exactly one fresh candidate shares cwd and position, its original locator is absent, and its conversation is not reserved
- **THEN** both plan and restore select that conversation

### Requirement: Restore output separates the inventory from diagnostic detail

Normal `gtmux restore` output SHALL show a compact session inventory with window, pane and resumable-agent counts, without historical prompts. The existing read-only `--plan` preview SHALL retain bounded conversation excerpts, while `--plan --json` SHALL preserve its contract. Human rows SHALL use display-width-aware truncation. Layout warnings SHALL show the affected and saved totals, bounded short per-window facts and a full-log command; full geometry and diagnoses SHALL remain in the restore log. Progress SHALL NOT claim a faithful layout or recovered screen text before that is established.

#### Scenario: A large workspace has long historical prompts

- **WHEN** normal restore prints its inventory
- **THEN** each session occupies one compact row and historical prompts appear only in the explicit preview
- **AND** missing transcripts are counted separately from resumable agents

#### Scenario: Several restored windows differ

- **WHEN** pane counts, geometry or missing windows differ from the save
- **THEN** the warning retains both totals and short per-window facts without repeating the full explanation
- **AND** the complete diagnosis remains available through the printed restore-log command

### Requirement: Restore displays a read-only pane-ID receipt

After loading a saved layout and reading live windows, restore SHALL list each saved
session/window with its saved and current pane IDs. It SHALL extract IDs from layout
leaf positions across both legacy checksum layouts and tmux 3.8+ V2 JSON layouts, never
inferring their order from numeric IDs or pane indices. Individual
backup-to-current pairs SHALL require identical normalized arrangements and complete,
unique ID sets, except that one saved and one current pane in the same window is
unambiguous even after a resize. Otherwise it SHALL list both sets separately and
state that individual correspondence is unknown. Missing windows and legacy layouts
without IDs SHALL be explicit. The receipt SHALL NOT affect input, resume, cleanup or
layout-changing decisions; the read-only plan JSON remains unchanged.

#### Scenario: Matching layouts with renumbered panes
- **WHEN** the saved and live layouts have identical geometry and unique pane IDs
- **THEN** each old ID is paired with the current ID at that same layout position

#### Scenario: A changed window cannot be paired safely
- **WHEN** a multi-pane window has a different count or normalized arrangement
- **THEN** both ID sets remain visible without guessed individual pairs

#### Scenario: Old evidence is unavailable
- **WHEN** an older saved window has no readable pane IDs
- **THEN** the receipt names the missing evidence and still shows available current IDs

### Requirement: Recognize saved managed Codex frontends

The system SHALL recognize a saved interactive `gtmux codex` frontend using the
same argv admission policy as managed launch. It SHALL preserve the original
conversation identity through the existing exact-location record or explicit
saved resume argument, and apply the same evidence in preview and execution.
A record with a previous managed frontend SHALL resume through a required
managed bridge using the verified Codex executable. If that bridge cannot
start, recovery SHALL surface the failure without falling back to standalone
Codex. Native Codex command compatibility and live-input ownership checks SHALL
remain.

#### Scenario: A managed frontend survives the reboot liveness gate

- **WHEN** the saved process is an interactive `gtmux codex --` frontend
- **THEN** the preview includes its original conversation and restore continues that same conversation in the restored shell
- **AND** quoted executable paths and the standard forwarding delimiter do not hide the agent

#### Scenario: A saved managed thread reconnects its App session

- **WHEN** restore selects a conversation with a previous managed frontend
- **THEN** automatic restore reserves the same home and thread before writing to the pane
- **AND** a new live attachment for the exact thread, pane root and terminal confirms recovery
- **AND** tmux accepting a command, a standalone client or an expired receipt cannot confirm managed recovery

#### Scenario: Saved infrastructure must not revive stale conversations

- **WHEN** the save records a shell, another gtmux command or a non-interactive Codex mode
- **THEN** a historical resume record does not authorize continuing a conversation there

#### Scenario: Live frontend expiry must not discard reboot history

- **WHEN** a saved managed frontend's live lease has expired after reboot
- **THEN** matching saved Codex process and home evidence allow its original history to restore
- **AND** live ownership/input still require fresh proof and a foreign home is refused

#### Scenario: A new thread replaces the initial launch conversation

- **WHEN** a saved frontend was launched with a resume ID but its hook record follows a later `/new`
- **THEN** preview and restore prefer that exact-location current thread over the launch-time ID

### Requirement: Application restore tolerates inherited terminal markers

Explicit application restore invocations SHALL not be rejected solely because the GUI inherited TMUX from its launcher. The selected socket environment and existing additive restore behavior SHALL be preserved. Ordinary terminal invocations from inside tmux SHALL remain refused.

#### Scenario: A menu-bar app was launched by tmux

- **WHEN** the app invokes restore with its explicit application flag and inherited TMUX
- **THEN** restore reaches the pending-session path without replacing live sessions or clearing the socket environment

### Requirement: Codex recovery requires durable same-home history
Live frontend identity SHALL remain separate from its last verified recovery checkpoint.
Preview and execution SHALL inspect matching regular rollout metadata in the selected
Codex home, including legacy IDs, archived files, continuation rollouts and `.jsonl.zst` history.
Plain siblings SHALL take precedence over compressed copies. An allocated
unsaved ID SHALL not authorize resume, and an older checkpoint SHALL not silently replace
the current thread. Missing, unreadable, malformed and foreign-home history SHALL remain
distinct. Paginated history SHALL not require parsing mutable SQLite schemas.

#### Scenario: HQ switched to an unsaved thread before reboot
- **WHEN** a saved frontend names an in-memory thread without durable history
- **THEN** restore skips its resume command and explains why
- **AND** a prior verified checkpoint remains distinct from the live thread

#### Scenario: Older or archived Codex history remains usable
- **WHEN** readable metadata has the exact target ID in legacy, archived or continued history
- **THEN** both preview and restore recognize the same recovery point
- **AND** a foreign home or mismatching header never supplies that proof

### Requirement: Restore receipts distinguish submission and startup
Normal terminal output SHALL use aligned, display-width-bounded rows and clear section headers, preserving complete IDs at narrow widths. Key send SHALL record submission, not conversation recovery. Fresh target binding or hooks establish `confirmed`; live-process checks on the exact pane and locator MAY establish `process-running` only for accepted (`pending`) sends running the expected agent, never claiming conversation confirmation. Missing history and send failures SHALL remain explicit.

#### Scenario: A client rejects the command after tmux accepted it
- **WHEN** the command is sent and after bounded observation the pane remains at a shell with no fresh target confirmation or expected agent process
- **THEN** the output and diagnostics retain `startup-timeout` (counted as pending confirmation) rather than confirmed recovery or `process-running`

#### Scenario: An accepted submission outlasts startup observation
- **WHEN** the restore command was cleanly sent (`pending`) and the short per-pane serial pacing window elapses while a post-launch settle pass is configured
- **THEN** the serial progress row reports calm in-flight launch (`launching`) rather than a premature timeout warning
- **AND** after the serial launch batch finishes, a bounded post-launch settle pass rechecks only accepted (`pending`) submissions: hook/bridge-reporting agents (`claude`, `codex`) wait up to the settle budget for exact `confirmed` (falling back to `process-running` at budget expiry only if their expected agent process is alive in the exact pane), while non-hook agents (such as `agy`) transition to `process-running` as soon as their expected agent process is verified alive in the exact pane and exit waiting early
- **AND** uncertain (`unknown` or `send-failed`) deliveries are never polled or promoted to `confirmed` or `process-running`
- **AND** when an accepted submission still has neither exact confirmation nor a live expected agent process after settle finishes, it finalizes as `startup-timeout` counted as pending confirmation
- **AND** the final terminal summary presents structured, priority-ordered groups (exceptions first, then confirmed and running) with accurate post-settle totals and a single consistent restore-log hint

#### Scenario: Many windows restored into a narrow terminal
- **WHEN** the pane receipt or startup summary contains long names or IDs
- **THEN** rows align and wrap within available columns without dropping identities or interpreting control characters

### Requirement: Native restore retains selected evidence and uncertain occupation

Automatic native Codex restore SHALL bind the exact saved-layout bytes and incumbent
record used to select a target before waiting for earlier panes. It SHALL recheck
that evidence before preparation and before sending. A changed archive or owner
SHALL produce a skipped target rather than establish a newer validation baseline.
A same-boot occupation for the exact Codex home and conversation SHALL also prevent
an automatic compatibility send after a switch to a custom wrapper.

#### Scenario: An uncertain native send is followed by a wrapper installation

- **WHEN** the same home and conversation already have a same-boot restore attempt
- **AND** the executable route later selects a compatibility wrapper
- **THEN** automatic restore sends no additional command or Enter
- **AND** a fresh conversation may still use its legitimate wrapper recipe

#### Scenario: A queued target changes while an earlier pane starts

- **WHEN** the selected layout bytes or incumbent for a later pane change
- **THEN** that later pane receives no restore command

#### Scenario: Startup confirmation arrives during the final polling interval

- **WHEN** a pending attempt becomes ready during its last allowed pause
- **THEN** a bounded confirmation runs before deciding timeout and starting the next pane
- **AND** cancellation retains priority and the shared waiting budget is not extended

### Requirement: Startup outcomes remain visible and preserve delivery uncertainty

Local automatic restore SHALL write a pane-identified terminal result before the
next eligible pane begins preparation. Remote job receipts SHALL persist the first
issue fact separately from later launching, process-running, startup timeout, or
cancellation states. Clients SHALL show both timeout and unknown/failed delivery
when both apply, without automatic replay. Older receipts without the optional
issue-state field SHALL remain readable.

#### Scenario: A startup timeout precedes another local preparation
- **WHEN** the first attempt exhausts its startup observation allowance and either delivery was uncertain or no post-launch settle pass is configured
- **THEN** the local output identifies that pane and timeout before preparation of the next attempt
- **AND** when delivery was accepted (`pending`) and a post-launch settle pass is configured, the local output identifies that pane and its in-flight launch status (`launching`, `confirmed`, or `process-running`) before preparation of the next attempt

#### Scenario: An uncertain send times out in a remote restore job
- **WHEN** the first send result is unknown and startup later times out
- **THEN** intermediate and final persisted receipts retain both facts (`state: "startup-timeout"` and `issue_state: "unknown"`)
- **AND** the client displays uncertainty and timeout in either supported language
- **AND** an accepted (`pending`) send whose target never starts finalizes to `state: "startup-timeout"` with `issue_state: "pending"` after the settle pass completes

### Requirement: Revalidate historical ownership and preserve local archive compatibility

Automatic recovery SHALL recheck the locator supplying a historical record and retain an uncertain write in the batch. Local inventory SHALL accept valid line-bounded saves above the remote preview size limit.

#### Scenario: A historical locator changes owner during serial recovery

- **GIVEN** a renamed pane was matched by directory and layout position
- **WHEN** its source record changes before the command is written
- **THEN** restore skips the pane and sends neither text nor Enter

#### Scenario: A compatible launcher returns an uncertain write

- **WHEN** the compatibility sender cannot confirm the literal write or Enter
- **THEN** the first result records uncertainty and the same batch sends no further command for that conversation

#### Scenario: A local layout exceeds the remote preview size budget

- **WHEN** a valid local archive with individually bounded lines exceeds the remote byte cap
- **THEN** local preview inventories its panes even above the remote byte cap
- **AND** a read failure is distinguished from an empty archive

### Requirement: Explicit remote recovery with durable progress
The server SHALL allow only an owner to preview missing saved sessions and explicitly start one headless restore job. Reads, reconnection and UI reopening SHALL NOT start recovery. Existing running/detached sessions SHALL remain untouched by remote agent startup. A stale or unreadable preview SHALL refuse before mutation.

#### Scenario: Connection lost after start
- **WHEN** the owner loses the HTTP response or closes the App
- **THEN** the persisted request and one claimed worker remain authoritative
- **AND** later reads or retries with the same ID return its state without executing again

#### Scenario: Startup is not confirmed
- **WHEN** a restore command was sent but the exact agent identity has not been observed
- **THEN** progress reports pending confirmation, never confirmed success

#### Scenario: Existing progress is readable without a new preview
- **WHEN** a paired pending request ID already exists
- **THEN** the client reads that exact job independently of a new workspace preview
- **AND** a failed read keeps the ID and exposes a read-only status retry without automatically starting work

### Requirement: Visible menu restore progress
The menu SHALL keep its progress visible after Restore is chosen, without overriding explicit dismissal or stealing focus.

#### Scenario: Restore click
- **WHEN** Restore begins
- **THEN** the generic menu action close does not hide the progress
- **AND** an explicit outside click or Escape still closes the menu

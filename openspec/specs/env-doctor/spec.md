# Environment Doctor Specification

## Purpose

Map each gtmux feature to the tmux/terminal/hook prerequisite it needs and report
what works and what to fix — so a new user can set up the whole environment
without hunting. Read-only by default; opt-in to apply fixes.

## Requirements

### Requirement: Read-only grouped health check

The system SHALL, on `gtmux doctor`, run a read-only check grouped by concern
(tmux, restore, terminal, agents+notifications), each row a status glyph + label
+ value + a short "why", and a summary tally. The check itself SHALL change
nothing. When it finds improvable or blocking rows AND is running on an
interactive terminal (a TTY), it SHALL, after the report, OFFER to apply the
fixes inline (the same consent-gated per-step flow as `--fix`), so the user does
not have to re-invoke with `--fix`; declining the offer, or running off a TTY,
keeps the command read-only and prints the `--fix` hint instead.

The system SHALL announce each check section on stderr before evaluating that
section when running in a terminal. `--progress` SHALL enable the same announcements
when output is redirected. The optional Homebrew update suggestion SHALL NOT delay
the report indefinitely.

During the agent and notification section, `gtmux doctor` SHALL announce each
subcheck before running it when progress is enabled. The last line SHALL name
the currently running hook, chat-binding, or hook-traffic probe.

#### Scenario: Healthy environment

- **WHEN** `gtmux doctor` runs with everything configured
- **THEN** it prints the grouped checks all ✓ and exits 0, changing nothing

#### Scenario: Blocking issue

- **WHEN** a required prerequisite is missing (e.g. tmux absent, or set-titles
  not configured for focus/restore)
- **THEN** that row is marked blocking and the command exits non-zero

#### Scenario: Offer to fix inline on a TTY

- **WHEN** `gtmux doctor` (no `--fix`) finds improvable/blocking rows on an
  interactive terminal
- **THEN** after the report it asks whether to fix now, and on assent walks the
  same consent-gated fix flow; declining keeps it read-only

#### Scenario: Non-interactive stays read-only

- **WHEN** `gtmux doctor` runs off a TTY (piped, stdin from `/dev/null`, CI) with
  improvable rows
- **THEN** it does NOT prompt and changes nothing, printing the `gtmux doctor
  --fix` hint

#### Scenario: A check is slow

- **WHEN** `gtmux doctor` runs in a terminal, or with `--progress` when piped
- **THEN** it writes each check section to stderr before running that section,
  so the last visible stage identifies where it is waiting; stdout remains the
  grouped report
- **AND** the optional Homebrew update probe uses cached metadata without an
  automatic update and stops after a bounded wait, leaving the tmux version row
  available even if Homebrew is stuck

#### Scenario: A probe stalls

- **WHEN** a doctor probe is slow
- **THEN** the last announced section identifies the current stage
- **AND** a stuck Homebrew update lookup times out, allowing the report to finish

#### Scenario: Agent probe is slow

- **WHEN** a chat-binding or hook-traffic probe takes a long time
- **THEN** stderr identifies that probe without changing the report on stdout

### Requirement: Legacy participant profile lock maintenance

The storage check SHALL count eligible empty legacy participant profile lock
files in the state root without acquiring or modifying them. The doctor SHALL
offer a dedicated `--prune-profile-locks` operation outside the general repair
pass. Removal SHALL require interactive confirmation that all legacy writers
have been upgraded or stopped and in-flight legacy hooks have exited.

#### Scenario: Retired per-session lock files remain on disk

- **WHEN** the operator runs `gtmux doctor` or `gtmux doctor --json`
- **THEN** the storage check shows their count and gives cleanup guidance when the count is positive

#### Scenario: Confirmed cleanup encounters a held lock

- **WHEN** the operator explicitly confirms the dedicated cleanup
- **THEN** cleanup removes only eligible idle legacy locks, keeps held locks,
  profile snapshots and current shard locks, and reports the outcome

### Requirement: Locale / UTF-8 health check and fix

The system SHALL check that the tmux server's locale is UTF-8 — resolving the
effective charset by POSIX precedence (`LC_ALL` > `LC_CTYPE` > `LANG`) — and report
a non-UTF-8 locale as a problem, because a non-UTF-8 tmux mangles multi-byte agent
glyphs (e.g. the tool-call marker) so the radar's agent classifier can yield
nothing. Under `--fix`, it SHALL inject a UTF-8 `LANG` into the managed tmux server
environment (e.g. `set-environment -g LANG en_US.UTF-8`) within the marked managed
block, idempotently.

#### Scenario: Non-UTF-8 locale flagged

- **WHEN** the resolved locale charset is not UTF-8
- **THEN** `gtmux doctor` reports it as a problem with a short "why" (agent glyphs
  can be mangled, breaking detection)

#### Scenario: Fix sets a UTF-8 LANG

- **WHEN** `gtmux doctor --fix` applies the locale fix
- **THEN** a UTF-8 `LANG` is set in the managed tmux server environment, written in
  the managed block and idempotent across runs

#### Scenario: The server's locale, not gtmux's own

- **WHEN** the tmux server's global environment and the environment `gtmux doctor` itself
  runs in disagree about UTF-8
- **THEN** the row follows the server's, which is what new panes start with; with no server
  running it reads the current shell's and says so, and when the server cannot be asked it
  says it did not check instead of guessing

#### Scenario: LANG is outranked

- **WHEN** the server's `LC_ALL` or `LC_CTYPE` is set to a non-UTF-8 locale
- **THEN** the row names that variable, and `--fix` does not set `LANG` (it would change
  nothing) but says which variable to change, without clearing one the user set

### Requirement: Apply fixes with per-change consent

The system SHALL, on `gtmux doctor --fix`, walk the recommended fixes one at a
time, explaining each change and asking before applying it (`--yes` applies all;
off a TTY it skips rather than mutating silently).

#### Scenario: Confirm each change

- **WHEN** `gtmux doctor --fix` runs interactively
- **THEN** each step prints what it changes and why and prompts before applying;
  declining a step skips only that step

#### Scenario: Conservative tmux.conf edits

- **WHEN** a tmux.conf change is applied
- **THEN** it is written inside a clearly marked managed block, the file is backed
  up first, only options the running tmux is actually missing are written, and
  managed lines are merged (never dropped) across runs

#### Scenario: Live tmux settings cannot be read

- **WHEN** tmux is installed but doctor cannot read its running global options
- **THEN** doctor reports a blocking connection check with the underlying error,
  rather than reporting unreadable title, history, or restore options as unset
- **AND** `--fix` exits non-zero before applying changes, with guidance to start
  tmux or run from a terminal that can access its socket

#### Scenario: A saved configuration cannot be applied live

- **WHEN** a managed config write succeeds but any live tmux command fails
- **THEN** `--fix` retains the saved config, reports the failed command and its
  underlying error, and exits non-zero without claiming that step succeeded
- **AND** it still attempts the other commands in that step

#### Scenario: Checks remain after a fix pass

- **WHEN** a fix pass leaves recommended or blocking checks
- **THEN** its summary shows each check's current value and guidance without
  claiming that all remaining checks are unfixable or are not configuration
- **AND** blocking checks or earlier application failures keep the exit non-zero

### Requirement: Folds in hook + plugin setup

The system SHALL, via `--fix`, also install the Claude hook, wire Codex via its
ADDITIVE hooks system (`~/.codex/hooks.json` + `features.hooks`), clone missing tmux
plugins (TPM/resurrect/continuum), and — after consent — install the menu-bar app —
so `doctor --fix` is the one-stop setup. It SHALL print guidance for the one thing it
can't safely automate: installing tmux.

#### Scenario: Codex wired additively, notify untouched

- **WHEN** `doctor --fix` wires Codex
- **THEN** it adds gtmux to Codex's hooks system (`hooks.json` + `features.hooks`) and
  NEVER writes or replaces `notify` in `~/.codex/config.toml` (the old
  single-slot notify-replace step was removed in #317)

#### Scenario: features.hooks enabled under an existing [features] table

- **WHEN** `doctor --fix` wires Codex and `~/.codex/config.toml` already has a
  `[features]` table (without `hooks = true`)
- **THEN** it WRITES `hooks = true` under that table (inserting the key, or flipping
  an existing `hooks = false`), preserving the rest of the file — it does NOT merely
  print guidance, so a follow-up `gtmux doctor` reports Codex wired
- **AND** if it still cannot enable `features.hooks`, the fix reports that honestly
  (it does not claim success)

#### Scenario: Un-wired Codex is a recommended improvement

- **WHEN** `~/.codex` exists (Codex is in use) but the gtmux hook is not wired
- **THEN** `gtmux doctor` marks the Codex-hook row as a recommended improvement (not
  a neutral note), so it counts toward "to improve" and the fix flow offers it

#### Scenario: A configured Codex hook cannot run its executable

- **WHEN** an expected gtmux Codex hook names a missing or non-executable command
- **THEN** `gtmux doctor` reports the affected events as needing repair without running the commands
- **AND** the consented repair reinstalls the managed hooks with the current gtmux executable and preserves foreign hooks

#### Scenario: Installs the app, guides for tmux

- **WHEN** the menu-bar app is missing and the user consents
- **THEN** `doctor --fix` installs it (via the same installer as `gtmux update`)
- **AND** if tmux is missing, it only PRINTS how to install it (never runs a package
  manager), since that isn't safe to automate

#### Scenario: Homebrew app is already installed

- **WHEN** a complete Gtmux.app bundle exists in `/Applications` but not `~/Applications`
- **THEN** `doctor --fix` does not offer to install the app again

### Requirement: An agent's hooks are reported as complete, not merely present

"Installed" and "installed COMPLETELY" are different facts, and a hooks file only ever
answers the first on its own. Nothing rewrites an agent's hooks config on update — that
is `install hooks`, which nobody re-runs unprompted — so a file written by an older
gtmux keeps working, keeps reading installed, and silently lacks every event added since.

For each agent whose hooks gtmux installs, the system SHALL compare the events the
config carries a GTMUX entry for against the events gtmux currently registers for that
agent, and SHALL report a shortfall by naming the missing events and the command that
reinstalls them. This applies to Claude, whose events come from gtmux's own list, as
much as to the agents driven by an installer registry — a check written for one shape
leaves the other blind, which is how Claude's two compaction events stayed missing while
its row read a plain green "installed".

Presence SHALL be judged by whose hook it is, not by whether the event is configured:
another tool's hook on the same event does not deliver anything to gtmux.

A config carrying NO gtmux entry at all SHALL NOT be reported as incomplete — that is
"not installed", which the row already says in its own words.

A shortfall SHALL be repairable by `--fix`, on the same terms as a missing install: it is
the same act, it preserves every other tool's hooks, and it backs the file up first. What
`--fix` CANNOT do is load the new events into sessions already running — that needs a
restart, which would end a live conversation — so the report SHALL say so rather than
implying the events are now flowing.

#### Scenario: --fix tops up an incomplete install

- **WHEN** `gtmux doctor --fix` runs against a hooks config that carries gtmux entries for
  only some of the events gtmux registers
- **THEN** it offers to add the missing ones, preserves the other tools' hooks, and says
  the sessions already running must be restarted to load them

#### Scenario: A hooks file that predates the current event set

- **WHEN** an agent's hooks config carries gtmux entries for only some of the events
  gtmux now registers
- **THEN** the row reports how many are missing, names them, and names the reinstall
  command

#### Scenario: Someone else's hook on the same event

- **WHEN** the config has an entry for an event gtmux wants, but the command belongs to
  another tool
- **THEN** that event counts as missing for gtmux

#### Scenario: No gtmux entry anywhere

- **WHEN** the config carries no gtmux hook at all
- **THEN** the row reports it as not installed, and says nothing about missing events

### Requirement: Remote-access readiness check

The system SHALL include a "Remote access" section in the doctor report that checks
whether `cloudflared` (the Standard tunnel client) is installed, and via
`--fix` SHALL offer to install it (`brew install cloudflared`) or otherwise point at
the manual install — so `gtmux tunnel` is one consent away, consistent with the other
fixers. This is advisory: a missing `cloudflared` does not block LAN/self-hosted use.

#### Scenario: cloudflared missing

- **WHEN** `doctor` runs and `cloudflared` is not installed
- **THEN** the "Remote access" row flags it, and `--fix` offers to install it (with
  consent) or prints the manual install command

### Requirement: Check the resurrect autosave is armed

`gtmux doctor` SHALL, in its "Restore after reboot" section and only when the
tmux-continuum plugin is installed, check that the running tmux `status-right` carries
continuum's save trigger (the `continuum_save.sh` interpolation continuum relies on to
autosave). When the trigger is missing it SHALL recommend adding it, because a custom
`status-right` without it silently disables autosave — the save goes stale and a reboot
restores an ancient snapshot.
`doctor --fix` SHALL offer to append the installed plugin's absolute-path trigger
without replacing the existing status text, and SHALL persist an idempotent guard
in the backed-up managed config block. It SHALL apply the change to the running
tmux and report failure if that cannot be verified. Existing and duplicated
triggers SHALL remain untouched.

The live apply SHALL verify exactly one trigger is present. The trigger's presence
SHALL NOT by itself certify save health. Snapshot mtime denotes layout changes,
not successful save executions. A readable valid snapshot within the armed grace,
or recent successful backstop execution scoped to this tmux socket/server PID and
matching layout fingerprint, SHALL establish the measured health. Legacy unscoped,
failed, future, expired or mismatched receipts SHALL NOT establish health. Missing,
unreadable and invalid snapshots SHALL be recommended findings.

#### Scenario: Autosave trigger present with a recent snapshot
- **WHEN** exactly one trigger and a valid recent snapshot are present
- **THEN** doctor reports the save configuration and recent snapshot as OK

#### Scenario: Unchanged layout was saved successfully
- **WHEN** the layout snapshot is old but a recent scoped backstop success matches it
- **THEN** doctor reports successful execution and snapshot-change ages separately
- **AND** does not claim the old mtime proves saving stopped

#### Scenario: No recent save evidence
- **WHEN** the snapshot is past the armed grace and no recent scoped success matches
- **THEN** doctor reports recent saving as unconfirmed and gives verification guidance
- **AND** does not treat continuum's launch timestamp or agent activity as save success

#### Scenario: Missing snapshot with a configured trigger
- **WHEN** one trigger is present but no valid saved layout can be read
- **THEN** doctor recommends checking the save directory and permissions instead of reporting OK

#### Scenario: Autosave trigger missing

- **WHEN** the continuum plugin is installed but `status-right` does not contain the trigger
- **THEN** doctor flags it with a recommendation to add the `continuum_save.sh` interpolation to `status-right`

#### Scenario: Fix a missing trigger

- **WHEN** the installed save script exists, status-right has no trigger, and the user accepts `doctor --fix`
- **THEN** the fix preserves existing status text, adds one absolute-path trigger now, and persists a guarded append in the managed config block
- **AND** reloading the config does not add a second trigger, including when continuum already injected one

#### Scenario: Missing save trigger

- **WHEN** the installed continuum plugin has a save script but the current status-right has no trigger
- **THEN** `doctor --fix` offers to append one absolute-path trigger after consent
- **AND** sourcing the config again does not append a duplicate

#### Scenario: Live apply fails

- **WHEN** the config is written but the running tmux cannot be armed
- **THEN** the fixer reports failure instead of claiming autosave is enabled

### Requirement: A duplicated autosave trigger is reported

The doctor SHALL report when the status line carries the periodic-save trigger more than
once, and SHALL say how many. A duplicate makes every save interval run the save that many
times, for as long as the configuration stands, with nothing on screen to indicate it —
checking only for PRESENCE cannot see it. The cause SHALL be named in the advice, because
it is not guessable: the save plugin decides whether to inject by looking for its own
ABSOLUTE path, so a trigger written by hand with a `~` path does not match and a second,
absolute copy is appended. A trigger written in ANY path form SHALL count, so a
correctly-armed setup using one spelling is never reported as unarmed.

#### Scenario: A hand-written and an auto-injected trigger coexist

- **WHEN** the status line carries a `~`-path save trigger and an absolute-path one
- **THEN** the doctor reports two triggers and explains that the save runs twice

#### Scenario: One trigger, either spelling

- **WHEN** the status line carries exactly one save trigger, in any path form
- **THEN** the doctor reports autosave as armed

### Requirement: An update reports what changed, in the user's terms

After a successful self-update the system SHALL summarise what changed, and the summary
SHALL be written for the user rather than derived from commit subjects — a commit subject
addresses whoever reads the diff, and identifiers such as revision hashes, change numbers
and author handles are noise to someone who only wants to know whether something they rely
on moved. The summary SHALL aggregate EVERY version crossed, not only the newest, since a
user several releases behind is exactly the one for whom describing one release would be a
lie of omission. It SHALL be brief, and point to a fuller listing for the remainder. It
SHALL be SILENT when it has nothing to say or cannot fetch the notes: this runs after the
install already succeeded, and an error about it reads as though the update itself failed.
A release whose author wrote no user-facing note SHALL contribute nothing rather than
having one invented for it.
After a successful install, `gtmux update` SHALL print a localized reminder to run
`gtmux doctor` to check the local setup. `--check` and attempts without a successful CLI install SHALL NOT
print that reminder; update SHALL NOT run the full doctor probe automatically.

#### Scenario: Several versions crossed

- **WHEN** a user updates across more than one release
- **THEN** the summary covers all of them, newest first

#### Scenario: More than fits

- **WHEN** more changes exist than the summary shows
- **THEN** it says how many remain and how to see them

#### Scenario: Update completes

- **WHEN** `gtmux update` successfully installs a release
- **THEN** it prints a localized prompt to run `gtmux doctor`, even if no release notes could be fetched

#### Scenario: Notes unavailable

- **WHEN** the notes cannot be fetched
- **THEN** the update reports success and prints no summary and no error

#### Scenario: Update succeeds without release notes

- **WHEN** an update succeeds but release notes are unavailable
- **THEN** the doctor reminder still appears

### Requirement: Doctor reports a left-behind sleep setting and fixes only gtmux's own

The doctor SHALL check whether the machine's sleep-disable setting is applied while no
live gtmux server-mode heartbeat exists, and SHALL report it as a finding, because that state
is otherwise invisible to the user (the setting persists across reboot and leaves no
trace in the default power-settings listing when off). When gtmux's ownership stamp shows
the setting is gtmux's own, `doctor --fix` SHALL offer to restore sleep under the existing
per-change consent rule. When there is no gtmux ownership stamp, the finding SHALL be
report-only with the manual command shown, and `--fix` SHALL NOT change it. The doctor
SHALL also report whether the privileged sleep guard is installed and healthy.

#### Scenario: An orphan gtmux left behind

- **WHEN** the sleep-disable setting is applied, gtmux's stamp owns it, and no live
  heartbeat exists
- **THEN** doctor reports that the Mac will not sleep and why, and `--fix` restores sleep
  after the usual per-change consent

#### Scenario: A setting gtmux does not own

- **WHEN** the sleep-disable setting is applied but carries no gtmux ownership stamp
- **THEN** doctor reports it as informational with the manual command to undo it, and
  `--fix` leaves it untouched

### Requirement: Reports the gtmux install (versions + config) first

`gtmux doctor` SHALL open with a "gtmux" section that reports the CLI's version and its
on-disk path, the installed menu-bar app's version, and whether `~/.config/gtmux/config.json`
parses. When the app's version differs from the CLI's it SHALL flag the drift (recommended,
with `run gtmux update`), because a CLI ahead of the app is a real, confusing state
(`gtmux update` refreshes a stale app). A menu-bar bundle whose `CFBundleShortVersionString`
carries a leading `v` SHALL be normalized so a current app is never mis-read as behind.

#### Scenario: CLI ahead of the app

- **WHEN** the CLI version is newer than the installed menu-bar app's version
- **THEN** the "gtmux" section shows both versions and flags the app as behind, pointing at
  `gtmux update`

#### Scenario: Malformed config

- **WHEN** `~/.config/gtmux/config.json` exists but is not valid JSON
- **THEN** doctor flags it as invalid (settings are silently ignored otherwise); an absent
  config reports "defaults" (neutral)

### Requirement: Consistent install-state vocabulary

Rows that report an install-like state (plugins, hooks, the resurrect autosave, the
menu-bar app) SHALL use the SINGLE word `installed`, not per-check synonyms (`armed`,
`wired`). Runtime toggles (tmux options) keep `on`. This is a presentation invariant so the
report reads uniformly.

#### Scenario: Codex hook and autosave read as installed

- **WHEN** the Codex hook is wired and the resurrect autosave trigger is present
- **THEN** both report the value `installed` (matching the Claude Code hook / plugins / app)

### Requirement: Menu-bar app as its own section

`gtmux doctor` SHALL report the menu-bar app in a dedicated "Menu-bar app" section (not
folded into "Agents & notifications") showing its install state, version, on-disk path, and
whether it is up to date with the CLI. Doctor, its fixer, and update SHALL use the same
install-location search (`~/Applications` before `/Applications`) so they cannot
disagree about whether the app is present.

Doctor and `doctor --fix` SHALL agree on the installed app path, searching
`~/Applications` before `/Applications`. An incomplete bundle lacking
`Contents/Info.plist` SHALL not hide a complete installation in the other path.

#### Scenario: App section detail

- **WHEN** the menu-bar app is installed
- **THEN** a "Menu-bar app" section reports its version + on-disk path, and flags it if it is
  behind the CLI

#### Scenario: App installed by Homebrew

- **WHEN** Gtmux.app is present only in `/Applications`
- **THEN** doctor reports it as installed and the fixer skips the app-install step

### Requirement: Terminal landscape beyond the host

Beyond the host terminal (the one gtmux drives), `gtmux doctor` SHALL detect which OTHER
known terminals are installed and mark each as supported (a gtmux driver exists →
focus/restore/new work), best-effort (a driver exists but cannot fully drive the
terminal — today Warp: restore/new work, focus is exact only for gtmux-opened tabs), or
sensed-only (hosts tmux + agents fine, but no driver). The host-terminal row SHALL be
equally honest: when the host is only best-effort driven, its row SHALL say what works
and what degrades instead of claiming full support.

#### Scenario: Other terminals listed

- **WHEN** terminals besides the host are installed (e.g. iTerm2 + Apple Terminal)
- **THEN** doctor lists them, each marked supported, best-effort, or sensed-only

#### Scenario: Warp marked best-effort, never fully supported

- **WHEN** Warp is the host terminal (or installed besides it)
- **THEN** its row states the best-effort limits (restore/new supported; focus
  best-effort — Warp has no tab scripting) rather than a plain "supported"

### Requirement: Live serve, phone uploads, and HQ health

`gtmux doctor` SHALL, additionally: report whether a local `gtmux serve` is actually
LISTENING (the phone's endpoint — installed-tunnel-without-a-serve still can't answer the
phone); surface the phone image-upload staging dir (`~/.local/share/gtmux/uploads`) with its
size + file count and clear it via `--fix` (the images were already delivered); and, when an
HQ home exists, report HQ's health in detail — its home, the situation board's freshness, and
the knowledge base's shape (topic count + pending-distill queue) — alongside the existing
consumption/distill/self-check cadences.

#### Scenario: Serve not running

- **WHEN** no local server is listening on the serve port
- **THEN** doctor reports the serve as not running (the phone can't reach this Mac)

#### Scenario: Phone uploads cleanup

- **WHEN** the phone-upload dir holds staged images and the user runs `doctor --fix`
- **THEN** after consent it clears them and reports how many were removed

#### Scenario: HQ health detail

- **WHEN** an HQ home exists
- **THEN** the "HQ" section reports the board's freshness and the knowledge base's shape in
  addition to the maintenance cadences

#### Scenario: Knowledge queue counts exclude retained settled observations

- **WHEN** retained capture observations include committed accepted or dismissed source IDs
- **THEN** doctor uses the same parsed pending-candidate projection as capture, excluding settled IDs and malformed rows without rewriting or deleting source history
- **AND** an empty projection reports zero even when the retained source file has nonblank lines
- **AND** a read failure is reported as unavailable rather than a successful numeric count

### Requirement: Reports whether panes can be told apart on screen

`doctor` SHALL report two things about pane identity, and SHALL measure the OUTCOME rather
than the presence of a setting:

- whether the terminal tab names the panes behind it, counted per WINDOW by the NAME itself
  (does it carry an id), never by the `automatic-rename` option alone — renaming a window
  (by hand, or by `gtmux spawn` naming its own) turns that option off permanently, but a
  window gtmux named still backfills its own pane ids into the name, so the option being off
  does not mean the window is unnamed. When some windows carry no ids of their own — a
  genuine hand-rename with nothing to show for it — it SHALL say so rather than reporting a
  bare fraction;
- whether PLAIN panes have a title that says anything, counted per pane, excluding agent
  panes (an agent writes its own title, so counting them would report a healthy fleet made
  of rows the user cannot tell apart).

A title SHALL be treated as saying nothing when it is empty, the machine's host name, a
filesystem path, or the pane's own command — the four shapes measured on a real fleet.

`--fix` SHALL OFFER the corresponding configuration and never apply it silently, SHALL show
the exact lines first, SHALL back up the file it edits, and SHALL write into a marked block.
For the shell hook it SHALL choose the file a tmux pane actually sources — a login shell —
and SHALL only create a new startup file when none of the candidates exist.

#### Scenario: A fleet whose tabs cannot name their panes

- **WHEN** `automatic-rename-format` carries no `#{pane_id}`
- **THEN** the row is reported as improvable and `--fix` offers the format plus the
  `pane-exited` refresh hook

#### Scenario: Windows the setting cannot reach

- **WHEN** the format is set but some windows were renamed by hand with no ids of their own
- **THEN** the row reports how many windows carry ids AND how many are hand-named, instead
  of a ✓ that contradicts what the user sees on screen

#### Scenario: A gtmux-named window still counts as carrying ids

- **WHEN** `gtmux spawn` names a window (turning `automatic-rename` off for it) and
  backfills the window's own pane ids into the name
- **THEN** that window counts toward `named`, not toward the hand-named count — the option
  being off is not, by itself, evidence the window carries no ids

#### Scenario: Applying the fix shows on screen immediately

- **WHEN** `--fix` applies the format
- **THEN** every auto-named window is refreshed at once, rather than waiting for each window's
  next activity; hand-named windows are left alone

#### Scenario: Plain panes all read as their command

- **WHEN** no plain pane has an informative title
- **THEN** the row is reported as improvable and `--fix` offers the shell hook, written to
  the startup file a login shell reads

### Requirement: Offers only what the running tmux understands

`doctor` SHALL check the running tmux's version before offering a configuration line whose
option or feature name postdates some releases, and SHALL NOT offer it when the running
tmux would reject it. An unknown or unparseable version SHALL be treated as too old: a
suggestion is offered only when it is known to work.

#### Scenario: Clickable links on a tmux that supports them

- **WHEN** tmux is 3.4 or newer and `terminal-features` does not claim `hyperlinks`
- **THEN** the row reports that tmux is dropping hyperlinks, and `--fix` offers the
  `terminal-features` line

#### Scenario: The same machine on an older tmux

- **WHEN** tmux predates the `hyperlinks` feature
- **THEN** the row says which version it needs and `--fix` offers nothing, because writing
  an unknown feature name into the user's config is a startup error on a line they did not
  write

### Requirement: doctor reports knowledge distribution per agent

`gtmux doctor` SHALL show a "knowledge sync" row per supported agent with one of: in
sync, missing, stale, hand-edited. `--fix` SHALL refresh missing and stale blocks and
SHALL leave hand-edited ones with a message.

#### Scenario: A new agent is installed after the last sync

- **WHEN** an agent's global instruction file exists without the block
- **THEN** doctor reports it missing and `--fix` installs the block

### Requirement: Doctor checks the logs and everything else that grows

`gtmux doctor` SHALL include a `Logs` section with: the log store's size against its cap
and its oldest day against the retention window (flagged when over the cap, or when days
older than retention plus two remain, meaning cleanup is not running); a runaway writer
(flagged when a day passed the in-day cap in the last 7 days, naming the component and
event); recent errors (counts of `error` entries in the last 24 hours by component and
event); file modes (flagged when anything gtmux keeps is readable by another account, with
a count and an example path); every other growing store against its written bound and any
retired file still on disk; and, when present, credential backups earlier migrations left
in the config root. `gtmux doctor --fix` SHALL run the log cleanup, narrow modes and remove
retired files, and SHALL remove the credential backups only after asking.

#### Scenario: Cleanup has stopped

- **WHEN** the log store holds a day file 45 days old and retention is 30 days
- **THEN** the log store row is flagged as not being cleaned, and `gtmux doctor --fix`
  deletes the expired days and records an `act.cleanup` entry

### Requirement: Doctor reports the tunnel from its status

`gtmux doctor`'s remote-access section SHALL include a tunnel row read from
`status/tunnel.json` when a tunnel is set up: the backend, whether it is connected, since
when, and the last error, or that no current status exists. The cloudflared row SHALL say
it is not used when the backend is Direct. The serve row SHALL say what this Mac has
established and no more: with no tunnel set up, that serve is listening for the local
network; with a tunnel that reports itself connected, that serve is listening and this
Mac's own health check of the tunnel's public address passed, and that the phone's own
network is where reachability is confirmed. It SHALL NOT state that the phone can connect
from any network.

#### Scenario: Direct is down

- **WHEN** the backend is Direct and `status/tunnel.json` reports `down` with an error
- **THEN** the tunnel row is flagged and shows the error, and the serve row does not say
  that the phone can reach this Mac

### Requirement: Doctor can pack a bug report

`gtmux doctor --bundle <path>` SHALL write an archive of `logs/`, `status/`, the doctor
report and version information, SHALL exclude the journal and user data unless
`--with-events` is given, and SHALL print what it included.

#### Scenario: Default bundle

- **WHEN** the user runs `gtmux doctor --bundle out.tgz`
- **THEN** `out.tgz` contains no `events.jsonl` and no uploads, and the command lists the
  files it packed

### Requirement: Doctor reports Claude Code's renderer

When `~/.claude` exists, `gtmux doctor` SHALL report which renderer Claude Code uses, because
its fullscreen renderer runs in the alternate screen, where tmux keeps no scrollback and every
gtmux surface that reads a pane sees one screen. The row SHALL be decided from the settings
file's `tui` key and its `env` block, falling back to doctor's own environment, read as Claude
reads them: booleans are `1/true/yes/on` and `0/false/no/off`; a true
`CLAUDE_CODE_DISABLE_ALTERNATE_SCREEN` forces the classic renderer first; `CLAUDE_CODE_NO_FLICKER`
forces fullscreen when true and classic when false; a `tui` value other than `default` or
`fullscreen` counts as unset. It SHALL also use whether running Claude panes are in the alternate
screen, since Claude chooses fullscreen by itself on a fresh install when `tui` is unset; with no
Claude pane to check, an unset `tui` SHALL be reported as not pinned rather than classic. A
settings file that exists but cannot be read or parsed SHALL be reported as such, with nothing
inferred from it. `doctor --fix` SHALL offer to write `"tui": "default"` only when the file is
readable, there is evidence of fullscreen and there is no explicit env choice; it SHALL first
back the file up to its own backup (so a hook step's backup in the same run keeps the original),
stop and report failure if that backup cannot be written, and keep every other value as written.
It SHALL NOT type into a running session; it SHALL say that running sessions keep their renderer
until restarted (or `/tui default` in each) and that scrollback a fullscreen session never gave
tmux cannot be recovered.

#### Scenario: A reinstall switched Claude to fullscreen

- **WHEN** `tui` is unset and three running Claude panes are in the alternate screen
- **THEN** the row warns "fullscreen (3 of 3 sessions)"
- **AND** `doctor --fix` writes `"tui": "default"` and keeps hooks, env and other keys as they were

#### Scenario: Pinned, but sessions started before it

- **WHEN** `tui` is `default` and two running Claude panes are still in the alternate screen
- **THEN** the row warns that they must be restarted or switched with `/tui default`
- **AND** `doctor --fix` changes nothing

#### Scenario: The user forced fullscreen by env

- **WHEN** the settings `env` sets `CLAUDE_CODE_NO_FLICKER` to `yes`
- **THEN** the row names the variable and `doctor --fix` does not override it

#### Scenario: A false NO_FLICKER beats a fullscreen setting

- **WHEN** `tui` is `fullscreen` and `CLAUDE_CODE_NO_FLICKER` is `off`
- **THEN** the row is classic and says the env overrides the setting

#### Scenario: The settings file cannot be read

- **WHEN** `~/.claude/settings.json` is not valid JSON
- **THEN** the row says it cannot be read and `doctor --fix` leaves it untouched

#### Scenario: Classic renderer, nothing pinned

- **WHEN** `tui` is unset and Claude panes are running, none in the alternate screen
- **THEN** the row is healthy and says a fresh install or update may switch it

#### Scenario: No Claude session to check

- **WHEN** `tui` is unset and no Claude pane is running
- **THEN** the row says it is not pinned and does not call it classic

### Requirement: Doctor validates and repairs every existing hook integration

Doctor SHALL offer hook and CLI preference checks only for registered agents whose CLI is discoverable through the shared PATH and known-installation resolver. Automatic repair SHALL use the same gate and SHALL NOT modify retained configuration solely because a data directory exists. Healthy command-hook rows SHALL say configured rather than imply CLI installation. Checks SHALL validate the executable command's agent/event binding, expected matcher, enabled state, required format and plugin template rather than merely an event name. Retired gtmux registrations SHALL require upgrade. Doctor --fix SHALL offer the corresponding existing installer, back up files, preserve foreign hooks and Kimi bytes outside the managed block, and verify the resulting configuration before reporting success. Invalid JSON and unclear managed-block boundaries SHALL refuse mutation. Global disable settings SHALL be reported and preserved. Configured hooks SHALL NOT be claimed to be loaded or trusted in existing sessions, and doctor SHALL NOT restart them.

#### Scenario: Wrong or disabled handler with the right event name

- **WHEN** a configured event invokes the wrong gtmux token, is disabled, or is scoped differently from the required binding
- **THEN** doctor recommends repair rather than reporting a complete installation
- **AND** repair replaces only gtmux's binding and verifies it

#### Scenario: User disables the hook system

- **WHEN** Claude Code disables all hooks or Gemini hooksConfig disables the hook system or a gtmux handler
- **THEN** doctor reports the disabled setting and leaves that choice unchanged

#### Scenario: Configured versus loaded

- **WHEN** a repair updates Codex hooks or an existing agent's hook configuration
- **THEN** doctor says the agent must load the changes and Codex hooks require review/trust
- **AND** it does not restart a session or bypass trust

### Requirement: A read-only structured environment report
The system SHALL expose doctor --json with schema version, CLI version, check timestamp, grouped status/label/value/note rows and status counts. JSON mode SHALL never prompt or apply fixes and SHALL reject repair/bundle options before probing. doctor --no-prompt SHALL also keep human-readable checks read-only on an interactive terminal.

#### Scenario: Blocking JSON report
- **WHEN** a read-only JSON check finds a blocking item
- **THEN** it returns the full parseable report and a nonzero health exit status without applying changes

### Requirement: New versions own post-update checks
After a successful CLI update, the system SHALL execute a bounded, no-prompt doctor check through the newly installed executable. A health finding or failed check SHALL not be presented as installation failure. Menu-bar updates SHALL hand checking to the relaunched app, which SHALL automatically check once per app version, retain a valid report, display checking/results and offer retry.

#### Scenario: Detached menu update
- **WHEN** the old menu-bar process is replaced during installation
- **THEN** the new version performs and presents its environment check instead of depending on the terminated process

### Requirement: A reviewable repair entry
The menu bar SHALL present grouped environment findings and offer doctor --fix in an interactive terminal with one explicit action. It SHALL explain that each repair is confirmed in that terminal and SHALL never add --yes. Opening or returning focus to the report window SHALL start a read-only check even when the cached report is less than five minutes old. The first menu opening after successfully opening the repair terminal SHALL also bypass that freshness interval. Concurrent checks SHALL coalesce. Returning before repairs finish SHALL NOT prevent another check on a later return. Recommendations without an automatic fix SHALL remain findings, never be described as automatically repairable.

#### Scenario: Review repair actions
- **WHEN** the user selects Repair environment
- **THEN** the existing doctor fixer explains and confirms each action; launching the terminal does not mark findings repaired

#### Scenario: Return after terminal repairs
- **WHEN** the user returns to the report window after reviewing repairs, including within five minutes of the previous check
- **THEN** a fresh read-only check updates the report and attention count without another button press
- **AND** a failed check retains the previous report with the existing failure indication rather than declaring findings resolved

#### Scenario: Return while still repairing
- **WHEN** the user returns to the report before finishing repairs, then returns again after finishing them
- **THEN** each return starts a fresh read, coalescing any check already in progress without applying repairs

### Requirement: Readable environment check results
The structured doctor report SHALL describe the purpose of known checks in the
selected language while preserving their status, value and technical note.
The menu-bar report SHALL give rows identities unique across sections, present
each row only under its own heading, separate purpose from technical details,
and use the shared system-font design tokens. Check time SHALL follow the app's
selected language. Older reports without purpose descriptions SHALL remain readable.
The report SHALL keep each collapsed row compact: technical details expand from
the check summary rather than adding a repeated detail-action line. The header
SHALL lead with the result summary without repeating the window title.

#### Scenario: Multiple groups share row offsets
- **WHEN** installation and HQ groups both have rows numbered from zero
- **THEN** their display identities differ and each group shows only its own checks

#### Scenario: A technical check needs explanation
- **WHEN** a row checks history-limit or an agent hook
- **THEN** its normal display explains the checked capability
- **AND** the full technical result and note remain accessible in expandable details

#### Scenario: Report from an older CLI
- **WHEN** a valid report has no purpose descriptions
- **THEN** existing notes are readable without rejecting the report

### Requirement: Completed checks distinguish result severity
Doctor SHALL retain its four result classes: passed prerequisites, recommendations,
blocking conditions affecting their corresponding features, and information.
Completed reports SHALL state completion rather than labelling findings as checks
still pending. Information SHALL NOT count as an actionable finding. A read-only
recheck SHALL NOT claim to repair findings. Check failure SHALL remain distinct
from an otherwise complete report containing recommendations.

#### Scenario: Recommendations remain after rechecking
- **WHEN** a completed read-only check returns two recommendations and no blocking conditions
- **THEN** it reports two recommendations after completion, not two pending checks
- **AND** its health exit code remains zero

### Requirement: Findings are summarized with their provenance and guidance
The human-readable doctor report SHALL end with every blocking and recommended
finding, blocking first, retaining each check's group, current value and guidance.
The fix pass SHALL summarize remaining findings without treating every
recommendation as a failed repair. The Mac report SHALL make the same findings
accessible without searching all groups, with full selectable values and guidance.
Finding cards SHALL NOT masquerade as repair actions that only navigate to an
original check. Optional core-owned actions SHALL open HQ for board maintenance or
copy the diagnostic log command; no report command SHALL execute automatically.
Unknown actions and legacy reports SHALL preserve readable guidance. No informational or passed row SHALL appear in this list.

#### Scenario: Flagged rows are spread across groups
- **WHEN** a report contains findings in Logs and HQ
- **THEN** both appear in the final CLI summary and the Mac findings summary
- **AND** the Mac summary exposes their full guidance and supported actions directly

#### Scenario: No actionable findings
- **WHEN** all rows are passed or informational
- **THEN** the report states completion without a pending repair list

### Requirement: Mac check details do not repeat the summary
A Mac environment row SHALL show its current result once. Expanded details SHALL
retain distinct technical guidance, without repeating the same label, purpose or
result. Long results SHALL remain readable in full when expanded.

#### Scenario: Installed prerequisite expanded
- **WHEN** a short installed result has separate technical guidance
- **THEN** the installed result appears once and the distinct guidance remains readable

#### Scenario: Long or legacy result
- **WHEN** an older report lacks a description or a long result is expanded
- **THEN** the available guidance and full result remain accessible without duplicate text

### Requirement: Privacy inspection distinguishes exposure from unverified paths
The file-permission check SHALL inspect both gtmux data/config trees for ownership and POSIX group/other access. Unreadable paths, foreign ownership and unverified symlinks SHALL be reported separately rather than certified owner-only. Repairs SHALL narrow only owned files/directories and SHALL NOT follow links or change foreign files. The explanation SHALL state the owner/root and ACL limits.

#### Scenario: Private modes coexist with an unresolved symbolic link
- **WHEN** owned files are mode 0600 but a symbolic link cannot be verified
- **THEN** doctor reports an unverified path and does not claim the entire tree is private

### Requirement: Distinguish DSH installation from runtime loading

Doctor SHALL check the current owned Cordis module and exact launch overlay, rather than accepting marker substrings alone. A healthy installed integration SHALL include the actionable `dsh web --patch` command and state that loading in an already running Web process is unverified. Doctor SHALL NOT restart that process, edit its user profile, infer live loading from saved conversation history or use Codex compatibility hooks to repair the native integration.

#### Scenario: Both files are current but Web predates installation

- **WHEN** doctor observes a current installed module and overlay
- **THEN** it reports files installed with runtime loading unverified and supplies the next-launch command

#### Scenario: A valid module has a malformed overlay

- **WHEN** an overlay contains the plugin id but does not match the generated configuration
- **THEN** doctor reports repair needed rather than a healthy integration

### Requirement: Self-update selects components without implicit downgrades

Automatic update checks and the local installer SHALL compare CLI and installed app
versions separately, reusing the shared numeric version ordering. They SHALL select
only a strictly greater stable numeric version for each existing component. Unknown
versions SHALL remain untouched; a prerelease or development suffix SHALL keep its
numeric baseline, so the equal stable triple does not replace it. The existing explicit
`GTMUX_VERSION` pin SHALL retain its reinstall/downgrade semantics.
Checks SHALL retain `current`, `latest`, `update` and add `cli_update`, `app_update`
and source information. A cached fallback SHALL identify possible index lag; absence
of a newer cached candidate SHALL NOT establish that GitHub's latest is installed.

#### Scenario: The anonymous release API quota is exhausted

- **WHEN** the release API is unavailable or rate limited
- **THEN** lookup tries GitHub's official latest-release redirect before the cached index
- **AND** only a stable tag in the same HTTPS GitHub repository is accepted, without following the redirect
- **AND** a failed check explains that the latest version could not be confirmed, without claiming an installation failure

#### Scenario: Cached index behind installed components

- **WHEN** GitHub lookup fails and the fallback only lists an older release
- **THEN** neither check nor installation offers to downgrade either component
- **AND** the result identifies the cached source and possible lag

#### Scenario: CLI ahead while app behind

- **WHEN** the selected release is older than the CLI but newer than the app
- **THEN** the app remains eligible and the CLI is left untouched

### Requirement: Optional app failure preserves CLI installation facts

The local installer SHALL verify and replace a selected CLI before attempting the
optional app. It SHALL retain authoritative checksum verification, signed official-mirror or direct GitHub app
transport, archive validation and app rollback. App download, replacement or activation
failure SHALL preserve the CLI result and report both component outcomes. Exit 3 SHALL
mean the app step is incomplete; exit 1 SHALL mean a required installation step failed.
Release notes SHALL cover only components that were installed, including CLI success
before app failure. Only a replaced CLI SHALL trigger service refresh and the CLI's
post-update check. The menu bar SHALL present exit 3 as an incomplete update with retry,
retaining the component receipt even when release notes follow it.

#### Scenario: App download or replacement fails after CLI success

- **WHEN** the CLI is installed but the app cannot be downloaded or replaced
- **THEN** CLI bytes and their success receipt remain, notes remain available and exit is 3
- **AND** the app is not reported as installed

#### Scenario: App activation fails after replacement

- **WHEN** app replacement succeeds but activation fails
- **THEN** the receipt distinguishes installed files from failed activation and offers retry

### Requirement: Official releases have independently verified mirrors
Default release discovery and installation SHALL authenticate bounded RSA/SHA256 metadata with the embedded public key before trusting owned mirror bytes. The exact binary and installer source, stable version, complete permitted asset names, SHA256 and byte counts SHALL be recorded. Signature/schema failures SHALL stop without weaker fallback. HTTP/network unavailability MAY retain the original GitHub trust channel. Once verified metadata is present, fallback archives SHALL match it. Owned mirror requests SHALL not follow redirects. Explicit source overrides SHALL preserve their previous behavior. The native updater SHALL not execute a remote script.

Publication SHALL require exact-source official CLI and notarized Mac build success, unchanged GitHub API asset digests and CLI checksums, authenticated writes and immutable version objects. Both public routes SHALL be read back before atomic stable promotion; incomplete, modified, downgraded or concurrent publication SHALL not advance stable. Public downloads SHALL not expose the private phone bucket, credentials, listing or unintended default hostnames. Static website bootstraps SHALL verify and pin the signed installer; the initial HTTPS bootstrap trust SHALL remain explicit.

Pages HTTP certificate validation SHALL bypass the HTTPS-only download worker only
at `/.well-known/acme-challenge/*`. Download and publication paths SHALL remain
worker-controlled; no challenge credentials or files SHALL enter static assets.

#### Scenario: An externally managed download domain validates its certificate
- **WHEN** Pages validates or renews the custom domain over HTTP
- **THEN** its reserved ACME path reaches Pages rather than the HTTPS-only worker
- **AND** public artifacts, authenticated publication and other paths retain their existing routing

Hosted recovery MAY name the original exact installer source only when its
installer bytes equal the current reviewed checkout. It SHALL preserve immutable
metadata, require both complete public readbacks and retain stable-last promotion.
Public readback SHALL have a total deadline as well as socket timeouts. Short
website commands SHALL not replace working user instructions before activation.

#### Scenario: A mirror supplies modified metadata
- **WHEN** a signed manifest fails authentication or scope validation
- **THEN** the updater and bootstrap stop without trusting an unsigned index

#### Scenario: A partial release is uploaded
- **WHEN** one component, checksum or public readback is missing or different
- **THEN** stable remains unchanged and no upload is described as a complete delivery

#### Scenario: Website and phone channels differ
- **WHEN** official Mac/CLI download hosting changes
- **THEN** website setup and download links reflect the deployed service
- **AND** App Store/private phone delivery remains independent, with no hosting-only phone build

### Requirement: Refresh stale results and distinguish optional/history information

Opening the menu or health report SHALL refresh a check whose last attempt is at least five minutes old, coalescing concurrent reads. These checks and manual Check again SHALL remain read-only. A failed check SHALL retain the last report with an explicit failure indication; it SHALL NOT trigger an immediate retry loop.

Absent optional dst installation or no currently connected terminal session SHALL be informational. Verified sessions lacking input capability SHALL retain a recommendation describing that sending is unavailable. User-operation failures retained in logs SHALL be informational history with count, last time and readable operation names; non-action diagnostic errors SHALL remain recommendations. Error records SHALL NOT be deleted to clear findings.

#### Scenario: A previously repaired bridge still appears in a cached report

- **WHEN** the user opens the report after its last attempt is five minutes old
- **THEN** a fresh read replaces the stale result without applying general doctor repairs

#### Scenario: Old HQ commands failed but current checks pass

- **WHEN** the only recent errors are action-history entries
- **THEN** their count and time remain visible as information and do not inflate current findings

### Requirement: Retained agent configuration does not imply an installed CLI

Saved homes, histories and hook files SHALL NOT establish CLI presence for doctor or automatic hook installation. CLI-only installation probes SHALL be declared in the agent registry without enabling radar detection. Checks SHALL NOT run agent models or delete retained configuration. Explicit per-agent installation SHALL remain available for intentional preconfiguration. External history readers SHALL retain their separate eligibility rules.

#### Scenario: Kiro was removed but its hooks remain

- **WHEN** retained Kiro configuration exists but no supported Kiro CLI is discoverable
- **THEN** doctor omits its hook row and automatic setup/repair leaves those files untouched

#### Scenario: Gemini is installed before its settings exist

- **WHEN** the shared resolver finds the Gemini CLI but no settings file exists
- **THEN** doctor offers hook configuration rather than claiming corrupt settings
- **AND** a completed configuration is labelled configured, without claiming a live session has loaded it

### Requirement: Tunnel client security diagnosis

Doctor SHALL probe installed cloudflared with bounded time/output, even when Direct
is selected. Old or unknown releases SHALL be recommended findings. A missing optional
client SHALL remain informational. Read-only checks SHALL NOT install or restart it.

#### Scenario: Updated file with an old running connector

- **WHEN** a managed Standard service is active with old or unverified build metrics
- **THEN** doctor SHALL distinguish installed and running versions and show the recovery
  command, explaining that a restart reconnects long-lived connections

#### Scenario: Direct is already in use

- **WHEN** Direct is selected and cloudflared meets its security floor
- **THEN** doctor SHALL explain that Direct does not use this executable
- **AND** SHALL NOT suggest a cloudflared restart for Direct

### Requirement: Evidence-based recovery and conservative project-material guidance
Doctor SHALL inventory recognizable project process material under HQ notes without
moving or deleting it. It SHALL distinguish raw observations, report/attachment
payloads, source files and unclassified archives; unknown recovery history and core
knowledge/workspace/instructions SHALL remain protected. The recovery-package128MiB
safety limit SHALL NOT be described as a directory quota or snapshot retention budget.

#### Scenario: Unknown historical archive
- **WHEN** an archive outside declared project reports has unverified ownership or recovery value
- **THEN** doctor reports classification is needed and offers no automatic removal action

#### Scenario: Frontend recovery cannot be established
- **WHEN** a managed conversation lacks current proof
- **THEN** doctor SHALL NOT claim an automatic retry from a missing or unverified producer
- **AND** only confirmed OS absence or a changed process incarnation supports stopped guidance; unreadable metadata remains unknown
- **AND** diagnostics SHALL NOT resend input, restart, rebind or infer ownership from transcript recency

### Requirement: Inspect and change the data layout

Doctor SHALL preview owned stores and their grouped locations without writing state. It SHALL offer a layout change only in a standalone terminal with no observable active tmux or gtmux writer, and SHALL require confirmation that the machine has restarted and no tmux session has been opened or restored. A layout change SHALL reserve one transition, preserve object identity, refuse collisions and leave a durable direction for recovery. The running operation SHALL verify the journal identity and contents before moving data and before retirement. Transition metadata SHALL remain until all planned identities and any archive have reached their targets and the layout marker and group paths establish the selected layout. CLI commands that need storage SHALL hold shared admission until exit and refuse access while a transition is unfinished. Migration SHALL hold exclusive admission and reject a running or pending managed service, or a managed service that cannot be checked. An installed managed service SHALL be persistently disabled during the move. Desktop and native path contracts SHALL be preserved where their writers do not take part in the transition.

#### Scenario: Repair an interrupted storage change

- **WHEN** an offline change is interrupted after moving one or more stores
- **THEN** the inspector verifies the recorded store identities and reports the pending direction and per-store progress
- **AND** an identity or destination conflict prevents both a clean inspection and continuation

#### Scenario: Revert grouped storage

- **WHEN** the operator restores the flat layout after pausing all writers
- **THEN** the current grouped records return to the legacy paths without replacing an existing object
- **AND** known owner-private, interrupted staging files are kept in an inactive recovery directory
- **AND** the removal of the grouped marker is synced before cleaning or archiving the scaffold, including on retry
- **AND** cleanup can remove only known empty scaffold directories and preserves objects that appear late

### Requirement: Group wake workflow storage and inspect it with Doctor

The optional workflow layout SHALL group HQ delivery, submission recovery, delivery verification and shared coordination under the wake hierarchy. Registered global lease anchors SHALL share a directory outside the layout bootstrap path. A same-device move SHALL retain original queue, journal and claim identities, including hard links. The workflow layout SHALL fence older CLI writers until rollback. Doctor SHALL display known locations and report delivery stages from metadata. Storage diagnostics SHALL remain available while application writes are fenced. Doctor --fix SHALL continue a verified interrupted change only after the same offline confirmation, and SHALL preserve conflicting or unverified records.

#### Scenario: Refused, uncertain, and unrecognized wake records coexist

- **WHEN** Doctor inspects wake delivery storage containing pending entries, claims, retained refusals, unknown outcomes, acceptance records awaiting proof, or unrecognized entries
- **THEN** it SHALL report separate counts from directory and file identity metadata, without reading delivery bodies or changing the records
- **AND** a retained refusal alone SHALL be informational, including ordinary and relay wake refusals
- **AND** a retained refusal with malformed retry fields SHALL be counted as unrecognized
- **AND** it SHALL advise checking delivery evidence for each batch with an unknown outcome and checking ownership for unrecognized entries, showing both messages when both conditions exist
- **AND** it SHALL separately report when distinct claimed and retained files occupy the same wake slot and advise keeping both files
- **AND** two names for the same inode SHALL NOT count as a slot conflict

#### Scenario: Pause and restore known macOS services from Doctor

- **WHEN** the operator approves a workflow layout change in `gtmux doctor --fix` after reboot and before opening tmux
- **THEN** Doctor records the installed managed service identities and their previous settings before changing launchd
- **AND** Doctor rechecks the confirmed settings under the remote configuration lock and pauses only jobs whose installed and loaded definitions match
- **AND** Doctor durably records which jobs to reload before unloading them or parking their profiles
- **AND** Doctor uses the stable layout journal to reject older writers before parking and until the original profile names are returned
- **AND** Doctor preserves launchd overrides, including default settings, while verified profiles are held outside the automatic startup path
- **AND** Doctor verifies that all writers are stopped before moving stores
- **AND** Doctor restores eligible profiles and jobs only after the layout commit is durable
- **AND** a restart failure, an incomplete move or a cleanup error can be resumed from the same command and its recorded plan
- **AND** a cleanup-only retry reports its result without launching ordinary repair

#### Scenario: Discover an optional layout migration during a normal check

- **WHEN** plain `gtmux doctor` checks a verified `layout-v2` installation with workflow data still at the original paths
- **THEN** the results summary identifies the optional `layout-v3` migration and gives the next command
- **AND** it names any detected reason to defer the move
- **AND** the notice is informational and does not start the migration wizard or change storage or service state
- **AND** a fresh installation or empty scaffolding without workflow data does not receive the offer
- **AND** completed, interrupted and inconsistent layouts retain their own diagnostic

#### Scenario: A tmux or other gtmux writer is still present

- **WHEN** the operator checks or attempts a layout change while a writer is active
- **THEN** Doctor does not offer an in-place migration and names a detected blocker when the operator requests it

#### Scenario: Cache staging and wake evidence coexist

- **WHEN** a rebuildable cache contains private abandoned write stages and the wake queue contains held or unconfirmed records
- **THEN** Doctor can preview and remove eligible cache stages with identity rechecks
- **AND** the queue, claims, attachments and unverified receipts remain available for their owner workflows

### Requirement: Recognize layout state before offering a move

Doctor SHALL distinguish a fresh root, a verified older layout, an interrupted move, conflicting copies, a completed move with recognized residue and a clean completed layout. Read-only inspection SHALL leave storage untouched. Repair SHALL preserve both copies on conflict and SHALL verify object identity before cleanup.

#### Scenario: Completed migration has an empty service recovery scaffold
- **WHEN** service restoration completed, the recorded layout is valid and the temporary service directories are empty
- **THEN** Doctor can remove the verified empty scaffold without moving data or restarting services

#### Scenario: Notification artwork is shared
- **WHEN** a new notification identifies an agent with a shipped icon
- **THEN** its thumbnail uses the canonical agent cache and subsequent notifications reuse the same unchanged file

### Requirement: Preserve data and references across offline reorganization

New installations SHALL organize managed data into sessions, HQ, attachments, services, diagnostics, backups and cache. Doctor SHALL provide the same organization for existing data after confirmation during offline maintenance. A client SHALL verify the active layout before selecting a write destination. An incomplete move SHALL keep ordinary writers fenced until the layout can be verified and parked service profiles have been returned.

#### Scenario: Historical attachment and new input after migration
- **WHEN** a user opens an authorized historical attachment link and sends input after migration
- **THEN** the link resolves to the original file and the updated client uses the current terminal input queue, preserving its receipts and deduplication records

#### Scenario: Roll back after new data was created
- **WHEN** Doctor returns a verified layout to the older format in an offline window
- **THEN** the reverse move includes registered data created since migration and stops before replacing an occupied destination

### Requirement: Active terminal input spool capacity and occupancy diagnostics

The terminal input spool SHALL permit up to 8,192 effective active slots with an independent 8,192-name scan bound so preserved legacy queues do not block new input. Saturation SHALL refuse new input while retaining space for admitted requests and preserving pending, uncertain, and stable-ID records. `gtmux doctor --no-prompt` SHALL report active reservations and directory entry count, warning at 80 percent occupancy without authorizing record deletion.

#### Scenario: Legacy backlog coexists with new input
- **WHEN** an existing queue holds preserved legacy entries and active reservations (including claim and receipt space for unresolved indexed requests) below 8,192 effective slots
- **THEN** new terminal input is admitted without deleting pending, uncertain, or stable-ID records
- **AND** the directory scan bound remains independently capped at 8,192 names

#### Scenario: Input spool approaches or reaches slot capacity
- **WHEN** `gtmux doctor --no-prompt` inspects an input spool at or above 80 percent of the 8,192-slot limit
- **THEN** Doctor reports both active slot reservations and directory entry count with a warning without claiming a high count authorizes removal
- **AND** at saturation, new input is refused while already-admitted requests retain settlement headroom

### Requirement: Prepared storage fence conflicts surface specific layout validation errors

When a prepared storage-layout fence conflicts with an existing layout marker, `gtmux doctor` SHALL surface the specific layout validation error instead of collapsing it into generic service-preparation guidance. When preparation is valid with no readback error, Doctor SHALL keep its normal guidance to run `gtmux doctor --fix` before opening tmux to continue or cancel the prepared move.

#### Scenario: Prepared fence conflicts with a layout marker
- **WHEN** `gtmux doctor` inspects a storage root where a prepared service fence conflicts with a layout marker
- **THEN** the Storage check reports the specific layout validation error rather than normal service-preparation guidance

#### Scenario: Valid prepared service fence without conflict
- **WHEN** `gtmux doctor` inspects a validated prepared service fence with no validation error
- **THEN** Doctor reports that service recovery is preparing and instructs the operator to run `gtmux doctor --fix` before opening tmux

### Requirement: Read-only safe recovery guidance for unverified Codex bindings

When `gtmux doctor` cannot verify a Codex conversation binding, it SHALL remain strictly read-only, scope recovery guidance to panes currently running Codex, and show up to 8 `gtmux focus %N` targets. Guidance SHALL instruct the operator to preserve drafts, wait for any active turn to finish, and resume the conversation using its original launcher and Codex home while leaving the conversation and saved references untouched.

#### Scenario: Current Codex pane has an unverified conversation link
- **WHEN** `gtmux doctor` encounters a pane currently running Codex whose conversation binding is unverified or missing a resume record
- **THEN** Doctor emits read-only recovery steps including `gtmux focus %N` (bounded to 8 panes), draft preservation, and resuming with the original launcher and Codex home (such as `gtmux codex -- resume` in that pane)
- **AND** Doctor does not mutate the conversation, bindings, or saved references

#### Scenario: Retained Codex index belongs to a pane no longer running Codex
- **WHEN** a pane holds a retained Codex index while another agent is currently running in that pane
- **THEN** Doctor does not emit Codex-specific resume commands scoped to that non-Codex agent

### Requirement: Release and Store delivery outputs stay outside managed storage

Release and App Store delivery tooling SHALL verify at the actual write sites that delivery output directories and files reside outside managed `gtmux` configuration and state directories, refusing writes into managed storage while keeping project-owned archive review read-only.

#### Scenario: Delivery capture targets managed configuration or state
- **WHEN** release or Store asset capture is invoked with an output destination inside managed `gtmux` config or state
- **THEN** the write site rejects the path before creating or modifying delivery files

### Requirement: Atomic single-step release reads and cached verification keys

The public release download worker SHALL memoize imported RSA-3072 verification keys per public key and serve standard `GET` requests through one atomic R2 object read without a preceding `HEAD` check, preventing spurious `503` errors during concurrent `stable.json` promotion while caching only immutable versioned `200` `GET` responses at the edge.

#### Scenario: Concurrent stable manifest promotion during download reads

- **WHEN** `/gtmux/stable.json` is promoted while clients perform standard `GET` reads
- **THEN** each `GET` executes a single atomic `RELEASES.get` without `RELEASES.head` or spurious `503` errors, and `CryptoKey` import runs once per isolate per key

#### Scenario: Immutable release assets use edge cache while stable stays live

- **WHEN** unconditional `GET` requests read `/gtmux/vX.Y.Z/<asset>` versus `/gtmux/stable.json`
- **THEN** versioned `200` responses reuse the edge cache when available, `HEAD`/`Range`/`416`/conditional semantics hold, and `stable.json` always reflects the latest promoted manifest

### Requirement: Storage layout markers survive volume device renumbering

Persisted storage-layout journals and terminal-input cutover records SHALL validate directory and file identities by requiring containment on the live `state.Dir()` filesystem device (`st_dev`) plus matching `st_ino` and `st_mode`, surviving APFS `st_dev` renumbering across OS reboots while preserving cross-mount, symlink, and inode-replacement checks.

#### Scenario: APFS volume receives a new `st_dev` across reboot

- **WHEN** `.storage-layout-transition.json` or `terminal-input-cutover.json` records a pre-reboot `Dev` while the post-reboot volume has a new `st_dev` and identical `st_ino` and `st_mode` on `state.Dir()` and its markers
- **THEN** `state.CheckStorageLayout()`, `agentclient`, `Gtmux.app` (`Paths.swift`), and the DSH terminal bridge accept the layout without fencing commands or redirecting paths to `/dev/null`

### Requirement: Zero-reboot interactive storage migration

`gtmux doctor` and `gtmux doctor --fix` SHALL NOT require an OS reboot to migrate storage to purpose categories. Outside `tmux`, `gtmux doctor --fix` SHALL refresh owned DSH bridges, enter storage migration directly rather than `tmux`-dependent repair, pause and relaunch `Gtmux.app` alongside managed services after confirmation, and coordinate active `server-mode`.

#### Scenario: Running `gtmux doctor --fix` outside `tmux` while `Gtmux.app` is open

- **WHEN** `tmux` is stopped and the user runs `gtmux doctor --fix` in a standalone terminal while `Gtmux.app` is running
- **THEN** `gtmux doctor --fix` enters the storage migration workflow instead of failing on missing live `tmux` options, quits `Gtmux.app` after confirmation, completes the migration, and relaunches `Gtmux.app`

#### Scenario: Post-migration file-mode inspection and empty legacy shell pruning

- **WHEN** purpose storage migration completes with the managed `logs -> diagnostics/logs` and `uploads -> attachments/uploads` compatibility symlinks and an empty unheld `lease-wake-proof-archive.lock` sibling in `layout-v3/hq/wake/delivery-verification`
- **THEN** `gtmux doctor` file-mode inspection exempts the two verified owner-owned compatibility symlinks instead of reporting them as unverified, and purpose directory pruning removes the empty unheld sibling lock so `layout-v3` is pruned cleanly

### Requirement: Conversation document cache capacity and repair

`gtmux doctor` SHALL classify `artifacts/` as runtime working storage and report a `conversation previews` row flagging `stRec` at ≥80% capacity (or ≥100 MiB reclaimable) and `stMiss` when full. `gtmux doctor --fix` and `gtmux artifact prune` SHALL reclaim superseded automatic copies, missing `/tmp` copies older than 7 days, and live-source automatic copies older than 30 days without touching source files or live `artifact add` copies.

#### Scenario: Doctor flags preview cache pressure and repairs reclaimable entries

- **WHEN** `artifacts/` is full or ≥80% occupied and holds superseded automatic snapshots or expired missing `/tmp` snapshots
- **THEN** `gtmux doctor` flags `conversation previews` with reclaimable byte counts and classifies `artifacts/` under runtime working data
- **AND** running `gtmux doctor --fix --yes` or `gtmux artifact prune` removes only the reclaimable private copies while preserving explicit pinned copies and original source files

# CLI reference

**English** · [中文](cli.zh.md)

Start with the commands you use most. Expand a category below for full syntax and details.
For the installed version's complete command list, run `gtmux`; for one command's flags,
run `gtmux <command> --help`.

## Common commands

| I want to… | Command |
|---|---|
| See all agents and jump to one | `gtmux agents --watch` |
| Open a specific pane | `gtmux focus %7` |
| Coordinate tasks with HQ | `gtmux hq` |
| Check and fix setup | `gtmux doctor --fix` |
| Keep remote access on across reboots | `gtmux tunnel --service` |
| Connect my own phone or browser | `gtmux pair` |
| Give a collaborator view-only access for a day | `gtmux share new --view %7 --expires 24h` |

Replace `%7` with a pane from `gtmux panes`. Pairing needs reachable remote access;
start with [the phone and browser guide](guides/phone-and-web.md) if this is your first connection.

## Command help and structured catalogue

`gtmux --help` groups commands by purpose: status and usage, sessions and terminals, HQ, remote access, setup, and screenshots. Less frequently used commands remain under **ALSO**.

- `gtmux <command> --help` shows that command's complete options.
- `gtmux --help --json` returns the structured command catalogue for scripts and agents.
- `gtmux --lang=zh --help` selects Chinese; use `--lang=en` for English.

Long top-level command syntax is shown in full on a separate line when it would
collide with its description; narrow terminals use stacked descriptions.

For agent-driven screenshots (`gtmux screenshot --help` and `gtmux screenshot capabilities`), capture, annotation and delivery are separate operations; see the [agent screenshot guide](guides/agent-screenshots.md).

### `gtmux codex`

`gtmux codex -- [Codex arguments]` launches an eligible local interactive Codex with verified frontend identity. `gtmux install hooks --agent codex` and `gtmux doctor --fix` offer a removable Bash/zsh block so ordinary `codex` in new tmux shells uses the same route. Existing aliases/functions and running clients are preserved; uninstall removes only the managed block.

Spawn, HQ and restore share the adapter. Older clients, explicit `--no-daemon`, custom wrappers, profiles/config overrides, remote and headless commands retain native behavior. An eligible cold interactive launch may use the official daemon start command; it never restarts a daemon, enables remote control or resumes history during discovery. See [terminal identity](design/codex-terminal-identity.md) for input receipts and compatibility limits.

### `gtmux opencode`

`gtmux opencode [--] [OpenCode arguments]` launches an interactive local OpenCode terminal session. On OpenCode 2.x it adds `--standalone` so the terminal owns a private leased server instead of sharing an unverified background service; OpenCode 1.x, `--help`/`--version`, management commands (such as `mcp list`), and explicit `--server`, `--standalone` or `--no-standalone` flags pass through unchanged. `spawn` and `restore` use the same entry point. See [OpenCode integration](guides/agent-integrations.md#opencode).

## Full reference

<details>
<summary>Monitor agents and the Mac</summary>

## `gtmux agents`

Use `gtmux agents --json --pane %7` for a fresh reading of one pane. It returns the same array shape and status rules, without scanning unrelated pane histories or removing orphan markers. A missing pane returns `[]`. The pane filter requires `--json` and cannot be combined with `--watch` or `--popup`.

To manage human review / unread flags across surfaces, use `--unread` (filter to flagged sessions; works with text or `--json`), `--mark-unread %N` (pin a manual review flag that persists across focus), `--mark-read %N` (clear an auto or manual flag on `%N`), or `--clear-all-unread` (clear all host review flags). Focusing a pane (`gtmux focus %N`) or sending a prompt (`gtmux send`) automatically clears `"auto"` flags while preserving `"manual"` flags.

Lists the coding agents running in your tmux panes, sorted by urgency.

```
gtmux agents · 7 agents · 1 waiting · 2 working · 3 idle · 1 running

‖ waiting  Claude Code  api:0.0                permission to run tests %7
⠿ working  Claude Code  hq:0.0                 api is waiting on you · rest normal %1
⠿ working  Claude Code  web:0.0                refactor auth middleware %11
✓ idle     Claude Code  app:0.0                wire up the dashboard %9
✓ idle     Codex        worker:0.0             add retry backoff %8  latest
✓ idle     Gemini       docs:0.0               draft the API reference %3
● running  Claude Code  infra:0.0              — %5

jump: gtmux focus <pane>   (e.g. gtmux focus %7)
```

Each row is status · agent · location · task · pane id.

- ‖ waiting (red): needs a reply, permission or approval; sorted first.
- ⠿ working (cyan): executing the current turn.
- ✓ idle (green): the turn has ended and you can send another prompt.
- ● running (grey): an identified agent process whose turn state is not known.
  The terminal table also displays watched plain panes here and counts them as running.

The marks are text-presentation characters on purpose. `⏸` and `✳`, which these replace,
carry emoji presentation: a terminal may draw them from a colour emoji font that ignores
the colour it was given, which put the red on the word and not on the mark beside it.
- ⚠ errored (amber): an idle session that ended on an API or tool error (for example
  `Unable to connect to API`) instead of a clean finish. It is still idle (your move),
  and the row shows the error summary. In `--json`: `error: true` plus `error_text`.

`gtmux agents --watch` is a live, auto-refreshing dashboard (built with
[bubbletea](https://github.com/charmbracelet/bubbletea)): polls about every 1.5 s,
↑/↓ select, Enter jumps to the pane, r refreshes, q quits. It groups agents under
NEEDS YOU · WORKING · IDLE · RUNNING, carries a `since` column, and ends on one line of
plan state: the tightest three windows, the full one in amber. Columns give way as the
terminal narrows (the agent name first, then the task) so no row ever wraps. `--json` emits the same
data for scripts and the menu-bar app.

For a linked worktree of an already trusted repository, the verified local frontend mirrors only the existing main-root trust decision into its current configuration response. It checks reciprocal Git registration and the same initialized Codex home. It does not save a new trust entry, copy hooks or change permissions. Explicit checkout/ancestor decisions, including symlink and same-directory aliases, retain Codex's own flow. Project paths are resolved conservatively within the same bounded proof worker: unknown ownership, missing/stale paths, unrecognized decisions or more than 128 entries preserve the original response instead of inheriting trust. Project configuration layers, unknown layouts and unavailable evidence also keep the original flow. A real **Folder access** screen is reported as a startup consent gate; gtmux does not press its confirmation key.

### How detection works (not Claude-only)

- Status comes from the pane title the agent sets itself. A leading braille spinner
  (`⠋⠙⠹…`, what most agent TUIs animate) means working; Claude Code's `✳` means idle.
- Which agent is matched by foreground command (`claude`, `codex`, `gemini`, `cursor`,
  `opencode`, …) or by a name in the title.
- Extend or override via `~/.config/gtmux/agents.json`, a JSON array of
  `{"name","commands","idleGlyph"}`; your entries win over the built-ins.
- A pane is listed only if the agent process is actually running. A leftover agent
  title over a plain shell (a resurrect-restored session never relaunched) is not
  counted.
- Agents running outside tmux (a bare `codex`/`claude` in a terminal) are sensed
  read-only via the same hook and listed under Elsewhere with `source:"native"`. They
  have no pane (no jump, no reply). An idle, resumable conversation with a log on
  disk can be moved with `gtmux adopt <session_id>`; ChatGPT desktop Codex
  conversations stay in their owning app. A native Codex row uses its saved conversation title
  when Codex provides one; otherwise clients show the project or terminal name.
  If a Codex completion hook is missed, its own completed rollout also moves the
  row out of Working. Other agents retain the title fallback until they have a
  verified title source.

`‖ waiting` and `latest` normally come from state files written by the
[notification hook](#notification-hook). Two narrow screen fallbacks can also show a
wait: a live Codex approval menu, and a tracked dispatch stuck at startup or holding
its undelivered draft. A spinner title over a shell requires a live agent in its
process tree; text in a `sh -c` command string is not that evidence.

## `gtmux panes`

`gtmux panes` lists every tmux pane, coding agent or not. It is the read-only producer
behind the pane browser: a session → window → pane tree, or `--json` for a structured
array. Each pane carries a `tier` of `"agent"` (a coding-agent pane, classified exactly
as the radar does) or `"plain"` (a shell, editor, dev server, log, anything else), plus
its loc, cwd, current command, title, active flag, and copy-mode flag.

```sh
gtmux panes            # session → window → pane tree; ▸ marks agent panes
gtmux panes --json     # [{pane_id, loc, session, window, pane, cwd, command, title, active, in_mode, tier, agent}]
gtmux panes watch %N   # opt a PLAIN pane onto the radar as a watched row
gtmux panes unwatch %N # remove it
gtmux panes --watched  # list watched pane ids
```

`gtmux agents --json` is the agent radar, including sensed native sessions and
explicitly watched plain panes; `panes` is the full tmux set for the pane browser. `gtmux focus`, `send` and `attach` work on
any pane id, so a `tier:"plain"` pane is a first-class focus, type and attach target; it
just does not get the agent-only intelligence (digest, 1/2/3 approval, dispatch, HQ).

The tier capability matrix:

| tier | on the radar | view/capture | focus/jump | type/send | attach | intelligence (digest / 1·2·3 / dispatch / HQ) |
|---|---|---|---|---|---|---|
| agent (tmux) | auto | ✓ | ✓ | ✓ | ✓ | ✓ |
| plain tmux pane | opt-in (`panes watch`) | ✓ | ✓ | ✓ | ✓ | — |
| sensed non-tmux agent | "Elsewhere" | — | — | — | — | read-only digest / usage |

Native rows have no pane viewer or capture. Their title and log-derived digest
`goal`/`last` are summaries, not a conversation viewer.

A plain pane appears on the agent radar only when you opt in with
`gtmux panes watch %N`, as a distinct watched row (no agent status), and it is dropped
automatically when the pane closes. Guest share scope still gates view and type on any
pane the same way.

## `gtmux insights`: multi-agent session analytics

Incrementally indexes native transcripts across Codex, Antigravity (`agy`), Claude Code, Kimi Code, OpenCode, DeepSeek Harness (`dsh`), Cursor (`cursor`), and Gemini CLI (`gemini`) into a single compact local ledger (zero model calls, cgo-free), subtracting `gtmux send` and wake noise.

```bash
gtmux insights [--days 30] [--agent codex] [--project gtmux] [--refresh] [--json]
gtmux insights --sessions [--friction-only] [--limit 50] [--json]
gtmux insights review [--days 30] [--agent codex] [--project gtmux] [--cached] [--json]
```

Surfaces KPI totals (real prompts, sessions, avg turns, tokens & cache hit rate, correction/rework rate, high-friction count), a 24h × 7d activity heatmap, prompt-style vs. rework breakdown, Skills & slash-command rankings plus dormant installed skills, tool failure rates & consecutive error loops (`>= 3`), and an opt-in redacted 3-column coaching review (`gtmux insights review`) whose recommendations can be captured directly into HQ Knowledge.

For a complete historical pass, run `gtmux insights --days 0 --refresh` before generating a review. Background scans work in short batches. The first pass also streams compressed Codex rollouts in `sessions` and `archived_sessions`. Unchanged archives reuse their summaries. DSH uses committed v4 records. Cursor counts Agent transcripts only.

Removing a log keeps its local summary, including counters, project and short error samples. Session rows say **Original log removed**. These sessions still count, but review sampling skips them. Existing summaries survive the upgrade even when older heuristics cannot be recomputed. Copies of one agent session count once. Days select whole sessions by last activity, so a session spanning the cutoff may include earlier turns.

The heatmap counts prompts with timestamps. Known wakes, relay envelopes, Codex subagents and built-in controls are excluded. Corrections are estimated from follow-up wording. A short reply can be a confirmation. The prompt comparison shows observed counts, without estimating task duration. Failure rate divides matched failures by recorded calls. Three or more consecutive failures of one tool in a session count as one loop until it succeeds. A sample error is an example, not a frequency ranking.

## `gtmux usage`: token watch

```
PLAN   % used, and when the window comes back
  claude 5h                   16% ██░░░░░░░░░░   back in 2h 24m  Jul 13 at 1:29am
  claude week (all models)    74% ████████░░░░   back in 4h 34m  Jul 17 at 10:59pm

CONVERSATIONS  8                                  out    ctx   rate
  each conversation since it started
  ⠿ api:0.0                                      2.1M    85%   7k/m   ⚠ ctx 85%
  ⠿ web:0.0                                      830k    60%  391/m
    … 5 more idle, 50k between them

TOTALS   every agent on this Mac
  today                     2.8M
  this week                16.2M   claude 15.1M · codex 1.1M
  since Jun 12              233M   busiest day 9.4M · 23 days running, best 31
```

The plan leads: it is the one number local counting cannot produce, and it decides
whether you can keep going at all. The conversation list keeps its head and folds its
tail, and the column words are said once in a header that also names the PERIOD — one
conversation's own total can be larger than the whole week's, because the conversation
is older than the week, and the two numbers contradict each other until something says
so.

Three different things used to be called a session here. A tmux session is what
`overview` counts and `restore` brings back; a conversation is one agent's ongoing
chat, which is what this list holds; and Claude's rolling five-hour allowance is named
by its length, `claude 5h`. `--json` still carries the agent's own label.

The `today` and `this week` lines show output tokens by local day across the agent logs
gtmux can read; each message is attributed to the day it happened. “This week” is the
last seven local dates including today, not the calendar week. Pass `--agent codex,agy`
(or repeated `--agent` flags) to scope plan windows, balances, conversations, and daily
or `--activity` totals to selected agents. The ledger scans logs
modified within the last eight days and retains daily totals for 366 days; it does not
backfill a whole year's untouched logs. `--json` carries output and non-cached input
totals for the last seven days under `history`, and the ledger's retained history under
`history.activity` (every day with output and its `by_agent` split, the total since its
first retained day, the peak, the streak). The `since … busiest day …` line summarises that history, and
`gtmux usage --activity` draws it as the calendar heatmap the phone and the Mac reader
show (weeks across, Monday to Sunday down, GitHub's five greens; as many weeks as the
terminal is wide, `COLUMNS` respected):

```
Token activity   last 26 weeks
all 70.8M · peak 5.3M · streak 14d (best 25d)

      Apr     May       Jun       Jul       Aug       Sep
Mo  · · · · · · · · · · · · · · · · · · ░ ░ ░ ▓ ░ · █ ▓
    · · · · · · · · · · · · · · · · · · ░ ░ ░ ▒ ▒ · ▒ ░
…
  Less · ░ ▒ ▓ █ More
```

Per-session token accounting is parsed from the agent's own log without a model call:
cumulative output/non-cached input, the context footprint of the last usage observation,
and a recent spend rate. Context and rate use the last 1 MiB of the log, with a rate
window of up to ten minutes and a one-minute minimum denominator. The context window
comes from a configured `window` override first, then a window reported by the log,
then inference from observed context sizes for that model on this machine.
Layered thresholds per agent type live in `~/.config/gtmux/usage.json`:

```json
{"claude": {"ctxWarn": 0.8, "sessionOutWarn": 20000000,
            "typeRatePerMinWarn": 30000},
 "horizonMin": 30}
```

The evaluator projects context and session burn at the observed rate
(`current + rate × horizon`; for example `ctx→80% in ~9m`). This is an estimate,
not a deadline. A session above `sessionOutWarn` warns only while its recent rate is
positive; stopping eventually clears the burn warning. `typeRatePerMinWarn` compares
the type's summed rate with its threshold and appears in the type rollup.
Session warnings surface as `usage_warn` on radar/digest rows and in `gtmux usage`.
Hooks update the warning at lifecycle events; a long silent generation waits for its
next event. A newly reported layer can send a `» gtmux·usage·warn …` wake to a live HQ,
subject to a 30-minute minimum interval per pane across all layers. A brief clear does
not reset that interval; `hqNudge:false` disables the wake. `GET /api/usage` serves the
same JSON shape as `--json` and requires owner access.

Claude records what each message cost, so its totals are a running sum. Codex records
the session's running totals after every turn, so its totals are the last reading, and
it states `model_context_window` outright (unless a configured override takes precedence).
Antigravity (`agy`) records per-call `input_tokens`, `cache_read_tokens` and `output_tokens`
on each `PLANNER_RESPONSE`, so its totals are a running sum like Claude's and its context is
the last call's input plus cache read; errored drafts are not counted twice. The one-time
window backfill reads both Claude and Antigravity history, and `sources` lists Antigravity
with both token coverage and subscription quota (`account: "quota"`).
The current agent report skips conversations whose session ID or log cannot be found.
An existing log without parsed usage yields a row with zero numeric usage fields.

> Agent launch proxy: `GTMUX_AGENT_PROXY` takes precedence over `agentProxy` in
> `~/.config/gtmux/config.json`. Set an explicit proxy URL with
> `gtmux config agent-proxy <url>`, or use `off` to stop gtmux adding a proxy prefix.
> gtmux does not detect networks or probe a local proxy port. An unset value adds no
> prefix, and a command that already sets `HTTP_PROXY` or `HTTPS_PROXY` keeps its own
> setting. Inherited environment variables are not cleared by this prefix logic.

## `gtmux resource`: local machine resource watch

```
disk 40GB free · mem 38% free (warn) · load 0.64×14 cores · power 74% (battery 2:13)   ⚠ disk getting low · 40GB free
per-agent (RSS · CPU):
  %26    252MB · 9.2%
reclaim candidates (orphans no live agent owns):
  pid 3015  100MB · 0.0%  iOS Simulator runtime (12 procs) [simulator]
    ↳ leftover iOS Simulator runtime — `xcrun simctl shutdown all`
```

Disk (`df`), memory (`memory_pressure -Q` free % + the kernel
`kern.memorystatus_vm_pressure_level` normal/warn/critical tier), CPU (loadavg÷cores),
and power/battery (`pmset -g batt`: charge % · on-AC vs draining · time left; the CLI
hides the battery line when `present:false`, which is what a Mac with no battery reports;
JSON omits the object when the command fails, its answer has no power-source line, or a
battery line's charge cannot be read). A low charge counts toward the warn/tier only while draining, never
on AC. Per-agent RSS/CPU by walking each pane's process tree, and reclaim candidates:
heavy processes no live pane owns, named with pid plus how to reclaim (a leftover iOS
Simulator runtime aggregates into one entry; dev servers surface individually). Thresholds live in `~/.config/gtmux/config.json`'s `resource` object
(diskAmberGB 50 / diskRedGB 15 / loadAmber 1.0 / loadRed 1.5 / orphanRssMB 300 /
batteryAmberPct 20 / batteryRedPct 10). In `GET /api/usage`, `resource.agents` maps pane
IDs to `rss_mb` and `cpu`, next to `resource.machine` and `resource.orphans`; these are not fields of the token-usage
session rows. The serve tick emits a `resource·warn` nudge to HQ (one per crossing); `gtmux hq`/`new` warn
at a red line before adding load.

Reclaim candidates exclude processes that running work depends on, including the tmux server, resident gtmux processes and the agents themselves, regardless of their size.

In HQ warning tails, process cleanup suggestions appear only with memory or load warnings and label the sampled RSS as memory. Disk and battery warning tails do not include them. The full `gtmux resource` readout can still show disk status and reclaim candidates in separate sections.

RSS measures resident memory use, not reclaimable disk space or a guaranteed amount of memory freed. Ending a process does not itself delete its disk files or restore battery charge. Any indirect disk effect depends on current state, such as swap use or whether the process holds the last open reference to an already unlinked file; no saving is promised. Measure the relevant resource before and after any authorized action. See Apple's [memory usage guide](https://support.apple.com/guide/activity-monitor/view-memory-usage-actmntr1004/mac) and [unlink documentation](https://developer.apple.com/library/archive/documentation/System/Conceptual/ManPages_iPhoneOS/man2/unlink.2.html).

Candidates are suggestions, not permission to stop a process. Verify its current identity, purpose and dependencies, and act within the existing authorized scope; RSS alone cannot authorize termination. For local development cleanup, follow the existing [storage scope and ownership rules](development-storage.md#3-verify-cleanup-scope-before-removing-anything).

The warning is damped three ways so a value sitting on a threshold can't re-alert (the
readout itself stays raw):

| key | default | what it does |
|---|---|---|
| `diskHysteresisGB` | 2 | GB of headroom above the entry line before a disk tier clears (red at <15 GB clears at ≥17) |
| `loadHysteresis` | 0.15 | load÷cores below the entry line before a load tier clears (amber at ≥1.0 clears below 0.85) |
| `batteryHysteresisPct` | 3 | % of charge above the entry line before a battery tier clears (amber at <20% clears at ≥23%) |
| `confirmSamples` | 3 | consecutive agreeing samples before a tier change is believed |
| `minRestateMinutes` | 30 | quiet period before the same tier warns again; an escalation to a worse tier is exempt and always warns |

A full disk (0 GB free) and a battery draining at 0% are red, like any reading under the
red line; a `df` or `pmset` that does not answer counts as no reading. A warning waiting
to be typed into HQ is read again just before delivery. If the machine is back to normal,
the warning is dropped; if it eased (red to amber), it says what is true now. If any reading
could not be taken, it is delivered as it was.

## `gtmux limits`: real subscription-window remaining

```
% used, and when the window comes back
  claude 5h                   16% ██░░░░░░░░░░   back in 2h 24m  Jul 13 at 1:29am
  claude week (all models)    74% ████████░░░░   back in 4h 34m  Jul 17 at 10:59pm
  claude week (fable)        100% ████████████   back in 4h 34m  Jul 17 at 10:59pm
  codex week                   0% ░░░░░░░░░░░░   back in 2d 15h  Jul 20 at 10:02am

  claude week (fable) is spent until Jul 17 at 10:59pm. Claude Code keeps answering;
  that window is at 74%.
read just now
```

Each reported window has a bar. A closing line names a full window and its reset,
when supplied, or a weekly window near its warning threshold.

These figures come from the configured command's output or the agent's log;
gtmux does not estimate subscription usage from its local token totals:

- For Claude, gtmux parses the configured `limitsCommand` (default
  `claude -p "/usage"`). The command must work with your installed agent and account.
- For Codex, gtmux reads the `rate_limits` records in local rollouts without launching
  an agent. Each read considers the eight newest rollout files by modification time,
  looking for a reading in each file's last 1 MiB. It also does this when the command
  is disabled or its cache is fresh.
  Reads are capped at 1 MiB plus one boundary byte; a large log is never loaded in
  full. A partial first record is skipped. Appends after the size snapshot wait for
  the next poll; a short or failed read provides no reading from that file.
- For Antigravity (`agy`), gtmux runs `agy -p /quota --output-format json` inside the
  isolated probe directory when both `$AGY_HOME` (default `~/.gemini/antigravity-cli`)
  and `agy` exist, caching its Gemini and Claude/GPT weekly and 5-hour windows in
  `account-usage/agy-limits.json` with independent TTL, lock, and failure backoff so a
  Claude command backoff never suppresses Antigravity quota reads. Disabled buckets are
  skipped, positive remaining fractions stay below `100%`, and unstarted 5-hour epoch-zero
  (`1970-01-01T00:00:00Z`) reset timestamps are omitted.

Two rules apply to the log route. A window is named by its duration, never by its
position in the source (Codex's `primary` field is observed carrying the weekly window
as well as the 5-hour one). And a window whose reset has passed is dropped, since a log
is only as fresh as its last turn.

When Codex has no live window, gtmux reports a gap if it found a window reading
in a rollout modified less than seven days ago. `gtmux limits` names Codex and says
its window has ended. The `PLAN` section of `gtmux usage` says `codex plan unreadable`.
Without such a recent reading, no gap is added; this is not a check of your account.

`gtmux limits` lists every reported window. When `gtmux usage` has session data to
show, its opening `PLAN` section also lists every window. With no session usage data,
the plain `usage` command prints a no-data message; use `limits` for the plan alone.
The mobile usage sheet also lists the windows by plan; compact summaries may select
one window per plan. The warning rule is different: the weekly threshold warning
ignores 5-hour windows, though any window at 100% carries a `full` tier.

Every window says whose plan it is, the first agent's included: `claude 5h`,
`codex week`, never a bare one. The `spawn` preflight prints the warning, so it
names the plan the work will bill against. Because the Claude route spawns a process,
results are cached with a 15-minute TTL, shortened to 5 minutes once any window is near
its cap; `--refresh` forces one. Configure in `~/.config/gtmux/usage.json`:

```json
{"limitsCommand": "claude -p /usage", "limitsTTLMin": 15,
 "limitsTTLNearMin": 5, "limitsNearPct": 70, "limitsWarnPct": 85,
 "limitsTimeoutSec": 60}
```

Set `limitsCommand` with an env prefix if your network needs it
(`"HTTPS_PROXY=… claude -p /usage"`). An empty `limitsCommand` stops command refreshes;
it keeps the last good command result and still reads Codex's local windows. A run that outlives
`limitsTimeoutSec` is killed. It runs in an empty directory of its own
(`~/.local/share/gtmux/probe`): the agent session it starts looks through the folder it
starts in, and from `/`, where gtmux runs, that meant your Photos, Music and Documents, with
macOS asking you in gtmux's name. If that directory cannot be made, the command does not
run at all, and the attempt counts as a failure. One refresh runs at a time, across serve,
the menu-bar app and the CLI: a second caller serves the cache meanwhile, and `--refresh`
waits for the running one and takes its outcome, even a failure; with no refresh running,
`--refresh` runs one at once, backoff or not. If that lock cannot be taken at all, nothing
refreshes and the cache is served. A run that fails is never cached as fresh, so the plan
figures you already have are kept instead of blanked, and the command backs off (1, 2,
5 minutes, then the TTL) instead of being retried by every caller. A weekly window
at or over `limitsWarnPct` marks amber and wakes a live HQ once
(`» gtmux·limits·warn …`). The `limits` block also rides `gtmux usage` and
`GET /api/usage`.

## `gtmux logs`: what gtmux saw and what it did

Every gtmux process writes to one local store, in the spirit of the macOS system log:
serve, the tunnel client, the hook, every command and the menu bar. It holds two kinds of
entry. Diagnostics say what gtmux saw. Actions say what it did to this Mac, who started it,
what it acted on, and how it ended (`ok`, `refused` with a reason, or `failed` with the
error). The actor is `user` for a command you typed, `hq` for one HQ ran, `agent:%7` for
one an agent ran from pane %7, `menubar`, a phone or browser by device (`phone:3f9c20e1`),
a share link (`guest:…`), or `system` for what serve and the hook do on their own.

For analysis, `gtmux logs --json` emits one JSON object per line with `ts`, `level`,
`component`, `kind`, `event`, `msg`, and scalar `attrs`; actions also include `actor`,
`target`, and `outcome`. The session journal is separate: `gtmux events --all --json`
has ordered `seq` records. Knowledge changes live in HQ's append-only ledger and can
be inspected with `gtmux knowledge list --json`. A maintenance completion joins its
request by `kind` and `request_at` in the event journal and by `request_at` in the
diagnostic action. Audited actions share an `op_id` across event and diagnostic records;
a knowledge mutation carries it in the ledger as well. Older records and ordinary
agent lifecycle events have no such ID. Ordinary commands warn on stderr when an
append fails, at most once per store per minute. The interactive Codex bridge uses
the local system log for background write failures. It omits paths and entry text,
and warns once per detected full-volume incident in each bridge process. Use
`gtmux doctor` to check current write access.

<!-- gtmux:rendered log-lines -->
```
09:36:05 serve   serve.start  serve started · backend=direct port=8765
09:41:12 serve   act.send  phone:3f9c20e1 → %7 ok · bytes=42 via=tunnel
09:44:02 serve   warn  act.pair  anonymous refused · a pairing code was not accepted · reason=expired via=tunnel
```

```sh
gtmux logs                                   # the last hour
gtmux logs --since 1d --acts --actor phone   # everything a phone did today
gtmux logs --event 'act.pair' --since 2h     # each pairing attempt, and why one was refused
gtmux logs --level warn --since 3d           # warnings and errors, refused actions included
gtmux logs --follow                          # new entries as they arrive
gtmux logs --json --since 10m                # raw entries, for scripts and agents
gtmux logs --since 1d --stats                # how much is kept, and how much of today went wrong
```

`--stats` answers about the store instead of printing it: its size and oldest day, the
retention in force, and how many entries in the window were warnings or errors. With
`--json` it is one object, which is what the menu bar reads for its Diagnostics section.

A refused pairing names one of three reasons: `expired` (the code's 5 minutes ran out),
`used` (a code works once), or `unknown` (this serve never issued it, which is what a code
minted before a restart looks like).

Every action has a stable event name, which is what `--event` matches. This is all of
them, each with the commands that record it (`serve` is what serve does for a phone, a
browser, a share link or the CLI; `hook` is the agent hook; `app` is the menu bar app):

<!-- gtmux:rendered act-catalog -->
```
act.adopt                      adopt
act.app.launch                 app
act.artifact                   artifact
act.attach                     attach, serve
act.awake.off                  awake
act.awake.on                   awake
act.capture                    capture
act.cleanup                    doctor, serve, storage
act.codex.launch               codex
act.opencode.launch            opencode
act.config.set                 config, quiet
act.doctor.bundle              doctor
act.doctor.fix                 doctor
act.focus                      focus, serve
act.session.follow             follow, serve
act.session.review             transcript
act.hq.brief                   hq
act.hq.export                  hq
act.hq.import                  hq
act.hq.migrate                 hq
act.hq.maintenance             hq
act.hq.rotate                  hq
act.hq.start                   hq
act.install.app                install
act.install.hooks              install
act.advice                     advice
act.knowledge                  knowledge, serve
act.knowledge.sync             knowledge, doctor
act.mint                       pair, serve
act.narrow                     serve
act.new                        new
act.notify                     hook
act.notify.post                app
act.notify.test                app
act.notify.suppressed          hook
act.device.rename              serve
act.pair                       serve
act.remotes                    remotes, serve
act.push.forget                devices, serve
act.push.register              serve
act.push.snooze                serve
act.reap                       reap
act.reap.snooze                reap
act.mcp                        mcp
act.relay                      relay, mcp
act.restore                    restore
act.resume.command             restore
act.resume.confirmed           restore
act.revoke                     pair, devices, share, serve
act.screenshot.agent.send      screenshot
act.screenshot.capture         app
act.screenshot.freeze          app
act.screenshot.send            app
act.send                       send, serve
act.share.config               share, serve
act.share.create               share, serve
act.share.set                  share, serve
act.skill                      install, uninstall
act.spawn                      spawn
act.tunnel.off                 tunnel
act.tunnel.on                  tunnel
act.tunnel.move                tunnel
act.tunnel.redeem              tunnel
act.uninstall.app              uninstall
act.uninstall.hooks            uninstall
act.unwatch                    panes
act.update                     update
act.upload                     serve
act.wake.accepted              hq, relay, serve, hook
act.wake.claimed               serve, hook
act.wake.delivered             serve, hook
act.wake.dropped               serve, hook
act.wake.enqueued              hq, relay, serve, hook
act.wake.entered               serve, hook
act.wake.evicted               hq, relay, serve, hook
act.wake.merged                hq, relay, serve, hook
act.wake.notice                serve
act.wake.notice.recovery       serve
act.wake.observation.archived  serve, hook
act.wake.outcome.unknown       serve, hook
act.wake.pasted                serve, hook
act.wake.receiver              serve, hook
act.wake.refused               serve, hook
act.wake.rejected              hq, relay, serve, hook
act.wake.rescued               serve, hook
act.wake.retry.scheduled       serve, hook
act.wake.scheduled             hq, relay, serve, hook
act.wake.started               serve
act.wake.waiting               serve, hook
act.wait.suppressed            hook
act.watch                      panes
```

restore writes its reasoning here too, always: which save it picked and which conversation
each pane was matched to (`gtmux logs --component restore --since 1d`).

Entries are English and never hold message text: a send records its length and a short
hash. Tokens, pairing codes and `Authorization` values are replaced where the entry is
written. The store is `~/.local/share/gtmux/logs/`, one file per day, readable by you
only. It keeps 30 days or 100 MB, whichever comes first (`logs.retainDays` and
`logs.maxMB` in `~/.config/gtmux/config.json`). Whichever process writes the first entry
of a day also removes what has expired, so the store stays bounded without serve. A day
that passes 20 MB starts a second file, and one `log.runaway` entry names what filled it.
`GTMUX_DEBUG=serve,tunnel` (or `all`) adds debug entries for one run; `"debug": "hook"` in
`config.json` does it for every process, including the ones launchd starts. What a daemon
prints before it can log, a crash for instance, goes to `logs/<component>.stderr`, which
serve's sweep caps.

The menu bar has the same three things without a terminal. Preferences › Diagnostics says
how much the store holds and how many of today's entries went wrong; **Open** shows the
last three days as a list, newest first, switchable to problems only; **Export…** runs the
bundle below and says where the file landed; and **Debug logging** is `gtmux config
debug` (CLI processes pick it up when they next start; the app refreshes its own switch
when you change it or it reads log stats, so turn it off when you are done).

`gtmux doctor` has a Logs section: whether the stores can accept writes, their size and oldest day, a runaway writer in the
last week, errors in the last day, whether any file gtmux keeps is readable by another
account on the Mac, and the other stores against their bounds. `gtmux doctor --fix` runs
the cleanup and narrows file modes. Nothing here is uploaded anywhere.

To report a problem, `gtmux doctor --bundle` packs one file: the log store, the status
files, the last 256 KB of each launchd capture, the doctor report as text and the
versions of gtmux, the app, macOS and tmux. It lists what it packed. Every token and
pairing code gtmux keeps is replaced again on the way in, including in the launchd
output that never went through the store. The event journal is left out because it holds
the heads of your prompts; `--with-events` adds it. The file is readable by you only,
and where it goes is up to you.

```sh
gtmux doctor --bundle                  # gtmux-diagnostics-20260920-0930.tgz here
gtmux doctor --bundle ~/Desktop/r.tgz  # a path of your own; an existing file is never replaced
```

The phone keeps its own record of the same kind: its failed requests to the Mac, each
pairing attempt and why it failed, push registration and the live stream dropping and
coming back, the last 500 entries or 200 KB. It stays on the phone. Settings → Diagnostic
record opens it: each entry as a sentence ("Could not reach the Mac · GET /api/agents did
not answer after 6s, then 4 more times in a minute"), grouped by day, with a problems-only
filter. Copy or Share hands the record over untranslated, as JSON lines in the shape
`gtmux logs --json` prints, so both sides of the same minutes read together.

Request records identify the server origin and path. Failure sampling and recovery are
separate for each source; another server's success cannot clear its failures. Push
registration receipts also show the server base address, including a Direct prefix.
URL userinfo, queries and fragments are excluded. Older entries without source metadata
remain unattributed. Registration success confirms that the host accepted the device
registration; it does not prove that a notification reached APNs or the phone.

## `gtmux overview`

```
gtmux overview — 2 sessions · 3 windows · 5 panes

▶ web-api              1 window · 1 pane
    0: web-api *  (1 pane)
● worker               2 windows · 4 panes
    0: editor  (1 pane)
    1: claude *  (3 panes)

▶ current  ● attached  ○ detached   * active  Z zoomed  • new output
```

A sessions/windows/panes summary from any shell. `--popup` is size-fitted for a tmux
`display-popup`, so you can bind it to a key and float it over a full-screen program
without interrupting it.

</details>

<details>
<summary>Sessions and navigation</summary>

## `gtmux restore`

Quitting your terminal leaves the tmux server and all sessions alive; only the tabs are
gone. After reopening, run once in any tab:

```sh
gtmux restore            # one terminal tab per tmux session, all attached
gtmux restore --pick     # choose which sessions: "1 3" / "1,3", Enter = all, q = cancel
gtmux restore --one      # attach the next unattached session in this tab
gtmux restore <name>     # attach a specific session here
gtmux restore --dry-run  # print what would happen, change nothing
gtmux restore --plan     # preview: which sessions + agent conversations would come back (read-only)
gtmux restore --plan --json   # the complete saved inventory as JSON
gtmux restore --plan --pending --json  # only missing saved sessions + live detached sessions (read-only)
```

Default recovery of a recognized standalone Codex now runs the native executable directly, without a gtmux frontend socket. Saved ownership, exact conversation/Home and current target checks still apply; explicit custom launchers keep their compatibility path. A saved managed Codex session restores through its bridge and requires a fresh attachment on the same terminal before reporting confirmed. If the bridge cannot start, recovery reports the failure. Eligible sessions are handled in stable order: each start waits for a fresh exact-conversation confirmation or a visible timeout before the next start. A timeout or uncertain send never triggers an automatic resend; cancellation stops later starts. A command already sent counts as pending when the startup wait expires. The shared observation allowance does not bound preparation or blocking system calls. Local terminal results are printed before preparing the next pane. Remote receipts retain the original send result separately from startup timeout, and the App displays uncertainty together with timeout. The saved layout bytes and incumbent owner are captured when targets are selected and rechecked before a native send; a queued target whose source changes is skipped. Switching to a compatibility wrapper does not clear the same-boot occupation of an uncertain automatic restore.

When a renamed pane is matched by directory and position, restore checks the current layout and saved records again before sending. It skips the pane if another conversation now matches, the original location has returned, or the conversation is running elsewhere. A custom launcher receives input only while the intended pane still shows a shell. If a wrapper write has an uncertain result, the same batch will not send that conversation to another pane. Local preview accepts large saves with valid individual lines and reports unreadable archives.

`--pending` checks current tmux topology without starting a server. It excludes attached sessions, includes detached plain-shell sessions even without a save, and returns an error if topology is unknown. External agent histories do not affect it. The menu bar uses this projection independently of its radar count.

While the same tmux server is running, serve records individual session closures against the current archive revision. The pending list and gtmux restore can then skip a closed session before the next save. Detached sessions remain available for reattachment. A replaced server, a different save or missing closure evidence preserves the original recovery candidates. The archived snapshot is kept.

One restore at a time: CLI, menu and remote workers share a non-expiring kernel lease. A second run refuses while its owner is alive; process exit releases it. An unavailable lock refuses before restore, rather than running unlocked. `--plan` and `--dry-run` are exempt.

From the App, open **Servers → the server’s More menu → Restore sessions**. Preview the missing saved sessions, then explicitly start. Existing detached sessions are already available remotely and are not treated as missing. The operation runs headlessly on the server without opening a local terminal; close/reopen the page to read the same job’s progress. A lost reply remains unconfirmed: Check status or retry the same saved request, never start another automatically. Agent startup follows the displayed server setting (auto/type/off), and a sent command stays pending until the exact conversation is observed. The menu Restore action keeps its progress visible until you dismiss it. See [remote restore](design/remote-session-restore.md).

A real `gtmux restore` starts with a compact table: session name, window count, pane
count and agent types. Historical messages stay out of progress output. For a detailed
preview, `--plan` adds one short conversation excerpt per agent, with its window.pane
position. It reads the same last resurrect save and resume records without starting
tmux (safe to run or poll anytime). Names and excerpts fit the terminal width, up to
100 columns. `--plan --json` retains the complete plan fields. Missing transcripts
are counted separately as skipped; `×` marks them in the detailed preview.

Only a pane that was running an agent when the layout was saved gets one back; restore
reads that from the save's own record of each pane's command. A pane that was a plain
shell at save time comes back a plain shell, even if you ran an agent in it last week.
The conversation a pane gets is its resume record; if that is missing, restore reads the
id out of the `--resume` the save recorded it running. If neither identifies the conversation,
a directory/position fallback is allowed only for one unclaimed candidate whose original
location is no longer present. Ambiguous matches are skipped with a receipt, and a
conversation already bound to a running pane is not resumed into another pane. The
read-only plan describes the saved workspace; execution additionally checks live owners.

Codex recovery requires a readable rollout whose metadata matches the exact thread in
the same Codex home, including legacy, archived, continued and compressed histories.
Plain `.jsonl` takes precedence over its `.jsonl.zst` sibling. A newly
allocated empty thread is not a saved conversation. Live identity updates immediately;
the last verified recovery checkpoint is kept separately and never silently substituted
for the current thread. Preview and execution share this check. Unreadable, invalid and
missing history are reported separately. The final startup table distinguishes a sent
command, a fresh target-thread confirmation and a skipped/failed attempt; sending keys
alone is not a successful recovery.

Restore names its backup, for example "Using the layout backup saved at 09:57
(37m ago)", and explains that later changes will not be restored. The autosave that writes that file hangs off tmux's status
bar, so it only runs while a terminal is attached and redrawing: close the lid and it
saves nothing. `gtmux serve` backstops it by watching the file: if nothing has written
the save for about 10 minutes (about 20 when an autosave trigger is present) serve runs
the save itself. `gtmux doctor`'s `resurrect autosave` row flags an armed trigger that
has not saved for hours.

If that row says `trigger missing`, `gtmux doctor --fix` offers to add the
installed continuum script to the existing status bar and activates it in the
running tmux. The change lives in the backed-up managed block of `~/.tmux.conf`;
reloading the file will not add a duplicate. If doctor reports multiple triggers,
review the existing status line: the fixer will not remove custom entries.

After a restore, gtmux compares every saved window's pane count and arrangement against
the live one. A separate warning names up to five affected windows, spells out backup
and current counts, says how many panes are extra or missing, and gives a next step.
For extra panes, open the window with the printed `gtmux focus %ID` command and check
which are still needed before closing any. Missing windows or panes point to the
restore log; different sizes/positions can be kept or adjusted in the terminal.
Complete diagnoses and geometry stay
in `gtmux logs --component restore --since 1d`, whose command is always printed with
the warning. A successfully started agent resume command does not imply the layout
was fully restored. tmux-resurrect discards its own layout errors.

After loading the layout, a compact pane-ID table lists each saved session/window on
one row, with aligned columns and a session/pane total. Narrow terminals wrap the ID
column without dropping identities.
`%44 → %7` means the pane at the same layout position had ID `%44` in the backup
and has ID `%7` now. Pairs are shown only for matching arrangements, or an unambiguous
single-pane window. Changed multi-pane layouts list backup and current IDs separately;
they never guess pairs by numeric ID or pane-index order. Older backups without IDs
say so. This receipt is for inspection and never authorizes input, pane closure or
automatic layout changes. Existing plan JSON fields remain stable; Codex rows add
`recoveryState` and, when available, a distinct `checkpointSessionId`.

A tmux pane id is a per-server sequence number: restart the server and `%25` is handed
to a different pane. gtmux keys a lot of state by that number, so restore (and, every
few minutes, `gtmux serve`) drops pane-keyed records whose panes are gone. Conversation
records (`resume/`, `usage/`) are keyed by locator and conversation id and are never
touched.

To diagnose a restore without a reboot, point `XDG_DATA_HOME` at a copy of any save and
preview it read-only:

```sh
mkdir -p /tmp/probe/tmux/resurrect && cd /tmp/probe/tmux/resurrect
cp ~/.local/share/tmux/resurrect/tmux_resurrect_<stamp>.txt . && ln -sf tmux_resurrect_<stamp>.txt last
XDG_DATA_HOME=/tmp/probe gtmux restore --plan     # what restore would bring back from THAT save
```

The first run may ask for Automation permission to control the terminal hosting your
tabs (Ghostty, iTerm2, cmux, or Warp); click Allow. After a reboot the tmux server is
gone too; `gtmux restore` starts tmux and explicitly drives
[tmux-resurrect](https://github.com/tmux-plugins/tmux-resurrect) to restore the last
autosave (it waits for the restore to finish, large layouts take 30 s or more, and if a
saved layout exists but can't be restored it refuses to overwrite it). Restored programs
are new processes. By default, gtmux relaunches an agent that was running at save
time when its conversation can be recovered, using that agent's resume command.
`--resume-agents=type` pre-fills the command without running it; `off` leaves the
panes alone. Other programs are not resumed by this agent recovery step.

Each pane's previous output (scrollback) comes back too, as a snapshot, when resurrect
is set to capture it. Recommended in `tmux.conf`:

```tmux
set -g @resurrect-capture-pane-contents 'on'   # snapshot each pane's scrollback
set -g history-limit 50000                     # how much scrollback to keep/restore
```

> The shell's ↑ command history is separate: it lives in your shell's histfile, not in
> resurrect. By default it is written only on shell exit, so a reboot loses recent
> commands. To persist it immediately (bash):
> `shopt -s histappend; PROMPT_COMMAND='history -a'` in `~/.bashrc`
> (zsh: `setopt INC_APPEND_HISTORY`).

The history behind these rules (phantom agents after a reboot, silent layout failures)
is in [TROUBLESHOOTING](TROUBLESHOOTING.md#restore-phantom-agents-and-silent-layout-failures).

## `gtmux new`

```
gtmux new                    # a session named for the current directory
gtmux new api                # …named api
```

Creates a tmux session and opens a terminal tab attached to it, through the same
terminal driver `focus` and `restore` use, so the tab lands where you can see it instead
of in a detached session you then have to go find. The session starts in the directory you
run it from; from the menu bar's New session, which runs at `/`, it starts in your home
folder.

## `gtmux transcript`

Read a verified external Codex or DeepSeek Harness conversation without enabling HQ follow.
Take its exact `session_id` from `gtmux agents --json`.

```sh
gtmux transcript <session_id>                 # public prompts and replies
gtmux transcript <session_id> --json          # turns, dropped count and etag
gtmux transcript <session_id> --json --etag <revision>
```

JSON includes tool segments. Unchanged conditional reads return `turns:null` and
`unchanged:true`; errors exit nonzero instead of pretending history is empty.
The view is bounded to 300 turns and 512 KiB. Unverified identities are refused.
Use `--home-id <home_id>` from the radar row to select its configuration identity.
Mac, paired phone/iPad and Web offer [read-only viewing with updates](design/desktop-conversation.md).
Continue replies in the original client. For DSH history discovery and its dedicated
Cordis hook, see [DeepSeek Harness](guides/deepseek-harness.md).

For DSH public message pages, use `gtmux transcript <session_id> --messages --after-seq -1 --limit 100 --json` (`--limit` 1–200). Continue from the returned sequence. Reading never marks review. After judging a page, repeat its read with `--review-through <last_message_seq>` to declare review; read from the existing `reviewed_through` cursor before advancing it. `has_more` marks another page; `source_seq` and `revision` describe the observed source. Replacements and observed truncation reset terminal reconciliation coverage and emit `ConversationGap`. See the [DSH guide](guides/deepseek-harness.md) for managed terminal input and installation.

## `gtmux follow`

Set HQ follow for one verified external Codex or DeepSeek Harness conversation. Detection alone
only displays its status. Take its `session_id` from `gtmux agents --json`.

```sh
gtmux follow <session_id> --json
gtmux follow <session_id> --hq on                 # observe and report only
gtmux follow <session_id> --notify on             # independently allow notifications
gtmux follow <session_id> --knowledge on          # collect future reusable experience
gtmux follow <session_id> --hq off                # stop; also disables both permissions
```

`--revision <n>` requires the revision read earlier; a conflicting save fails rather
than overwriting another device. Settings are local to this Mac and conversation,
outside HQ backups/migration. Stopping keeps existing records, clears future permissions,
and ends the current follow interval. Knowledge capture starts with new activity after
enabling it (the next Unix second); it does not mine the earlier conversation.

HQ follow does not grant input, approval or Move to tmux. Native Codex current control
remains unconfirmed; its creation originator does not grant authority. Other agents keep
their existing behavior. `--home-id <home_id>` scopes follow to the selected configuration.
The menu bar, paired phone/iPad and Web offer the same settings; guest links cannot change them.

## `gtmux adopt`

```
gtmux adopt 4f0c1a2b                 # bring that conversation into a new tmux session
gtmux adopt 4f0c1a2b 91de77c4        # several at once
```

An agent started outside tmux is sensed read-only (the Elsewhere section: its hook fires
with no `$TMUX_PANE`, so gtmux knows it exists but has no pane to show, jump to, or type
into). `adopt` resumes the conversation by session id inside a fresh tmux session, and
from then on the row is a full one. Take the id from `gtmux agents --json`
(`session_id`) or the radar row. The conversation must be idle, its agent must support
resume by id, and its log must contain a readable message timestamp. Codex conversations
cannot currently be moved: the available protocol does not prove exclusive frontend
control or provide a verified handoff. `adoptable:true` on the radar row means
these checks currently pass; the command checks again before creating anything.

Once the resumed agent has taken over its new pane, gtmux tries to terminate the
original process, checking the recorded command name when available to guard against
PID reuse. This is best-effort: an unknown PID or a failed termination can leave the
original running. The original terminal tab stays open. If the resumed agent does
not take over, gtmux removes the tmux session it made
and leaves the original running, so you can try again. If it cannot remove that session,
it names it and the command that removes it; do that before trying again.

## `gtmux focus`

```sh
gtmux focus web          # bring the terminal tab showing session "web" to front
gtmux focus %11          # jump to that exact window+pane, then focus its tab
```

Each tab title is `session — window`, so `focus` finds the matching tab and brings it to
front (via the terminal's AppleScript). A pane id (`%N`) also selects that window+pane
inside the session, so you land exactly where the agent is, which is how a notification
click drops you on the agent that just finished.

A session with no window open (a `--headless` spawn, or one you detached) has no tab to
bring forward, so `focus` opens one and attaches it. The test is the session's client
count, not how the session was started: a headless session someone attached later is an
ordinary jump. Surfaces mark such a row (`no window` / `无窗口`) so you know a tab will
open before you click.

> Needs `set-titles on` with `set-titles-string '#S — #W'` so tab titles stay in the
> format `focus` matches. If another tool also writes the tab title, disable that so
> titles stay authoritative.

Host terminals: Ghostty, iTerm2, and cmux can be focused by their live tab/panel titles.
cmux uses its AppleScript dictionary for focus and to open workspaces for
`restore`/`new`. Because cmux sets
`TERM_PROGRAM=ghostty`, gtmux distinguishes it by `CMUX_WORKSPACE_ID` or the tmux
client's `cmux.app` process ancestry. Warp is
best-effort: it has no AppleScript dictionary, so `focus` jumps to the exact tab only
when that tab's Warp session uuid was recorded into the tmux session env (gtmux's own
restore/new attach does this; or add `WARP_TERMINAL_SESSION_UUID` to tmux's
`update-environment` to cover hand-opened tabs), and otherwise just activates the Warp
app; `restore`/`new` open Warp tabs via launch configurations. Other terminals fall back
to the Ghostty driver. The host is auto-detected; `GTMUX_TERMINAL=ghostty|iterm2|cmux|warp`
overrides the detection.

</details>

<details>
<summary>HQ and agent coordination</summary>

## `gtmux hq workspace`: matter workspace

Click the menu-bar HQ card to open Overview, scoped dialogue and the HQ activity record.
Overview shows a bounded brief of reports and recent matter changes; the collapsible
sidebar retains the complete directory using the same explicit matter states. The saved
board remains available as a dated Handoff snapshot. Add `--overview` to `list --json`
for report excerpts with source clocks and recent unique matter changes; this reads the
same workspace snapshot and never invokes a model or consumes the HQ event watermark.
New task creates a durable goal; Talk to HQ is global. Manage conversations associates
explicit session identities, historical intervals and multiple workers without changing
agent clients. Read the [workspace guide](design/hq-workspace.md) for delivery and source limits.

```sh
gtmux hq workspace list --json
gtmux hq workspace list --overview --json
gtmux hq proposals list [--all] [--json]
gtmux hq proposals create --category hygiene --summary "Reap merged worktree" --why-now "Branch merged 2d ago" --action "gtmux reap wt-1" --level L2 --reversibility reversible --harm low [--project gtmux] [--matter m-1] [--evidence ref1,ref2] [--ttl-hours 168] --json
gtmux hq proposals act --id prop-123 --action approve|defer|dismiss|always [--reason "…"] [--defer-hours 4] --json
gtmux hq calibration [status] [--json]
gtmux hq calibration override --about hygiene --mode auto|normal|quiet [--reason "…"] [--json]
gtmux hq calibration omission --what "Missed disk >95% alert" [--about hygiene] [--harm low|medium|high] [--why "…"] [--json]
gtmux hq notify --title "CI green on PR #2130" --body "All 15 checks passed and the branch is ready to merge." [--matter m-1|--proposal prop-123|--pane %5|--session sid|--home hid] [--urgency normal|high|critical] [--harm low|medium|high] [--away-only] [--port 8765] --json
gtmux hq workspace show global --json
gtmux hq workspace show matter-id --json
gtmux hq workspace show activity --json
gtmux hq workspace act --stdin --json <<'JSON'
{"op":"create","id":"storage-check","title":"Storage investigation","body":"Inspect safe cache cleanup options; do not delete files."}
JSON
# In HQ, explicit worker membership:
gtmux spawn --matter storage-check --agent codex --cwd /path/to/project --goal-file /path/to/task.txt --json
```

`gtmux hq calibration` inspects and tunes HQ's judgment calibration without leaving the
terminal: `status` (the default) reconciles expired proposals, expires standalone advices older
than 7 days, and prints the 30-day scorecard, per-category `effectiveMode`, and user overrides;
`override` persists a per-category proactivity mode (`auto` clears the override, `normal`
forces active, `quiet` suppresses) in `<HQHome>/calibration-overrides.json`; `omission`
records a verified missed alert (`--harm low|medium|high`) and returns `{id, snapshot}`.
Both mutating verbs journal `gtmux:audit:hq-calibration`. See
[Unified HQ Decisions & Calibration](design/UNIFIED-DECISIONS-AND-CALIBRATION.md).

`act` operations: create, register, send, report, update, associate, unlink, move, interval,
merge, split, cancel, retry, focus. Use stable request IDs and one JSON object on stdin.
`register` and `report` require the current HQ pane; result/idle/Stop do not imply goal completion.

For an already assigned goal, HQ uses `register` instead of reissuing the task:

```sh
gtmux hq workspace act --stdin --json <<'JSON'
{"op":"register","id":"existing-storage-goal","title":"Storage investigation","body":"Investigation is assigned; awaiting a cleanup decision.","state":"needs-input","origin":{"kind":"task","ref":"original-task-id"}}
JSON
```

Registration saves a matter and its initial HQ assessment atomically, with no user
instruction or delivery. Supply an explicit state and `origin.kind` (`board`, `task` or
`conversation`) plus a specific `origin.ref` citation. Registration IDs are at most 67
ASCII letters/digits/hyphens/underscores. Retry the same ID and original fields; use
`update`/`report` for subsequent changes. Conflicting reuse fails. The source citation is
retained for review; gtmux does not execute or open it as a command/path.

An older HQ board is not automatically converted into guessed matters. On startup,
HQ reviews continuing goals and registers verified work from all instruction channels.
If Overview has no matters, **Review existing work…** prepares an editable global request;
it does not send until you choose Send. **View handoff snapshot** retains the original board. Existing drafts are preserved. The managed charter upgrades on the
next `gtmux hq`; an already running agent needs to read the updated charter.
`show --before SEQ` pages earlier workspace messages; `--earlier N` reads earlier HQ
conversation-chain sources. `participant MATTER ASSOCIATION --json` reads bounded
original history. `drain --json` attempts saved pending instructions. The existing
serve loop resumes safe holds; an uncertain attempt is never retried automatically.
Full HQ backup includes workspace records; restore requires review before replaying
old pending/queued instructions. Selective knowledge migration excludes them.

Human requests use `op: request-input` (HQ only) with `matter`, `revision`, and
`user_input: {id, kind, prompt, why, impact, choices?}`. Keep one concrete question
separate from technical progress. `op: clear-input` (HQ only) uses `id`, `matter`,
`revision`, `reply_to` (question ID), and `body` (verified resolution); it withdraws
the question without completing its goal. A user `send` may include `reply_to`
for the current question. A choice only prepares a draft; saving a reply never
means the requested work ran. See [workspace reading](design/workspace-reading.md).

Reports save content and return `projection:"pending-reconciliation"`; an optional
`state` is a proposal, never a lifecycle write. Include `revision` to bind a report
to the version you observed. Explicit `update` state requires the current matter
revision. It cannot clear a human request: use HQ-only `clear-input` with the exact
question ID, current revision and resolution receipt. Legacy replies with an exact,
current question ID still work; `send` may additionally provide `request_revision`.

An empty event read keeps its existing cursor, even if the sequence counter increases concurrently. Only source rows actually processed advance that checkpoint; a source-gap notice does not consume unread results.

HQ reads `gtmux hq workspace reconcile --json`, then uses `act` with `op:"claim"`
and `observation_id`. Submit `op:"assess"` with a unique `id`, `observation_id`,
returned `generation`, exact `matter` and current `revision`, `decision` and a
concise evidence/next-action `body`. Decisions are `noted`, `transition` (also
`state`), `deferred` (also future Unix-seconds `next_check`) or `conflict`.
`dry_run:true` validates without writing. Only version-matched observations can
transition; old or unversioned results remain evidence for a separately verified
explicit update. Reading/acknowledging events does not discharge this queue.
Leases expire after five minutes; replacement HQs reclaim them, never replay tasks.

Serve checks new Stop/error/instruction events for known workspace sessions and
new relay requests every 30 seconds, reminding HQ while assessments remain due.
Activation is prospective, without importing historical results. Source gaps and
ambiguous associations remain explicit. Raw Stop/relay records have no goal version
and cannot directly transition a matter. No reconciliation operation delivers an
instruction, approves a permission or executes a task. The durable snapshot upgrades
from schema 1/2 to 3 on the next write; read responses retain schema 1 for existing
clients. Old binaries refuse schema 3: do not roll back by replacing the snapshot;
retain it and run a compatible binary. Backups retain observations and receipts.

Continuing goals also retain a stable `goal-followup` obligation when all reports are
noted and unread is empty. Each pass scans at most 64 matters with a durable cursor;
Stop only requests the check. Quiet and rotation never discharge the obligation.
`reconcile` exposes `goals` and `intent_attempts`. Claim a goal's `followup_id`, then
use `assess` with `decision:"responsibility"`, current revision/generation and
`responsibility:{step_id,action,authority_ref,intent?,drive?,hold?}` to explicitly
record its next responsibility. Ordinary old/unversioned evidence still cannot
transition the current matter. `update` body also needs a nonzero current revision.
`op:"drive"` with matter/id/current revision attempts a previously saved intent once
through existing gates; queued is awaiting receipt, and uncertain/refused attempts
never automatically replay. User pause/refusal never expires; changing it requires
`resume_ref` citing the user's actual resumption. See the [full responsibility
contract](design/hq-workspace.md#continuing-goals-and-next-responsibility) for sourced
external holds, exact native/background receipt envelopes and restore boundaries.


After an inbox reply, HQ can explicitly arm its reviewed intent using
`{"op":"resume-reply","matter":"MATTER","id":"ACTION","revision":42,"reply_id":"RECEIPT"}`.
Use `authority_ref:"message:ID"` for the latest workspace user instruction or the
user's answer to the exact cleared question. For an existing direct assignment,
verify the original user authorship and scope independently, cite the retained
target instruction as `authority_ref:"events:N"`, and pass the same ID in
`verified_user_event`. An unattributed prompt alone cannot establish authorship.
For an existing action whose user confirmation came later, review the same saved
responsibility after the confirmation. Pass the verified `authority_ref` in
`resume-reply` to supplement the original citation. This preserves the action
ID, original plan, and prior delivery outcome. A late association must cover
the original request, reply and current exact execution member. The binding
records that attribution separately from the original observations. Previously
queued or landed ordinary drives remain reserved for reconciliation.
New user messages retain the journal sequence observed at submission. The
continuation checks the target history from the original message, including
instructions ingested before enrollment. A legacy message with an unordered
same-second target instruction, a missing interval or an unreadable journal
leaves an explicit HQ blocker. Legacy bounds use the workspace commit order.
Direct-user citations also require a readable, enabled journal through the
current watermark. With recording disabled, an input leaves a gap in an already
initialized counter without writing an event or its contents. Re-enabling
recording preserves that gap. A later verified user resumption can cover the
same action. A missing initial journal, a changed configuration generation or a
failed instruction write can also require fresh user authority. A recording fault
retains only a generation identifier. Older instructions lacking proof from the
original collector require fresh confirmation. If the last input gate proves zero submissions,
HQ can bind a newer verified user instruction to the original action and receipt.
A direct confirmation must have a verified sequence and source time after the
recorded refusal. When the refusal has no reliable journal boundary, use a newer
workspace user instruction. The refusal remains in workspace history. A claimed or uncertain submission still
requires reconciliation. A newer target instruction invalidates the old review. The claim records the
reviewed event boundary. `reply_observations` keeps every receipt's latest stage
after an ordinary `noted` assessment. Claim an unbound receipt and assess
`no-followup` to record an explicit disposition. Serve waits
for the exact Codex execution member to be loaded, idle and free of drafts. It sends
one short reminder to fetch that receipt and continue the authorized step. Inspect
`intent_attempts` and `next_responsibility` for blockers. The source reports actual
work using the existing drive envelope with `drive.evidence` citing an execution
result. Ordinary replies keep their existing pull and active-turn hint behavior.

HQ UI readers may use `gtmux hq workspace list --overview --stored --json` for authoritative stored matters without session discovery; `sources_included:false` denotes unavailable optional session metadata. Ordinary list retains live/historical sources. See [HQ choice response](design/HQ-CHOICE-RESPONSE.md).

<a id="gtmux-digest--gtmux-hq-hq-the-supervisor-session"></a>

## `gtmux digest` + `gtmux hq`: HQ session

`gtmux digest` lists agent goals, recent replies, wait reasons and usage in a table:

```
1 needs input · 2 working · 1 completed

needs input (1)
  ⏸ api:0.0        1.Yes · 2.Yes, don't ask again · 3.No             3 opts   4m

working (2)
  ⠿ web:2.0        fix the login-token refresh bug                 working   1m
  ● hq:0.0 ⌂       ctx 92% — approaching limit                          ⚠   3h

completed (1)
  ✳ mobile:1.0     done, tests pass                                          2d
```

A one-line count by state leads, then a section per state (needs-you, working,
completed, then errored if any). Each row is status glyph · name · goal/last/ask · a
right badge (dispatch status / ask-option count / usage warning) · a relative time.
Every field is assembled deterministically (zero LLM tokens): goal is the session's last
user prompt, last is the tail of its last reply (both from the agent's own transcript),
asks are a waiting prompt's parsed options. `--json` emits the machine form (also served
as the owner-only `GET /api/digest`; guests receive 403). With no session log,
goal/last and usage fields are empty; radar state and parsed options still appear.
Usage reads the session log separately and is not disabled by the driver's content switch.
Each JSON row reports `sense`: `driver` (a session record resolves and its registered,
enabled content reader returns without error), `partial` (the record resolves but
the reader is absent, disabled or returns an error), or `screen` (no session record
resolves). A missing log returns no turns and no error, so it can still yield `driver`.
This describes lookup results, not proof that conversation content exists or that
every state classification came from a hook.

`gtmux hq` opens (or focuses, never duplicates) HQ: your coding agent running in a
dedicated tmux session at `~/.config/gtmux/hq/`, seeded once with a playbook: read
`gtmux digest --json`, judge, drill into a pane (`tmux capture-pane`) only when
warranted, drive via `gtmux send`, report to you. The playbook is `AGENTS.md` with
`CLAUDE.md` as an `@AGENTS.md` import, so HQ can be any CLI agent. It ships in your
language (`GTMUX_LANG` en/zh) and a version change regenerates it in that same language
(prior file backed up; LOCAL.md untouched); `gtmux hq --lang en|zh` is the one thing
that switches it.

Use `gtmux hq --refresh-rules` on its own to update an existing managed HQ playbook without starting, focusing, rotating or enrolling sessions. It keeps the installed language, personal rules, notes and knowledge, saves the previous text without pruning old backups, and keeps equal or newer entries. For an exact current entry it can restore missing bundled runbooks. Missing, legacy, read-only or unsafe rule files are refused. Finish manual editing first; this action does not coordinate with external editors.


On a fresh launch with no `--agent`, `gtmux hq` asks which installed hook-equipped agent
to run and remembers the pick; `gtmux hq --agent codex` or `GTMUX_HQ_AGENT` names it
outright, and a script falls back to the default without prompting. Personalize HQ in
`LOCAL.md` (same directory): priorities, reporting style, quiet hours. That file
survives every playbook upgrade; edits to the managed `AGENTS.md` are displaced to a
backup. Notes HQ keeps in that directory persist across its sessions. In the radar its
row carries `role:"supervisor"`.


`gtmux hq --help` groups common actions into starting HQ, viewing information,
backup and migration, and conversation rotation. `gtmux help hq` shows the same
help. Use `gtmux hq --help-all` for advanced options, environment variables and
HQ's internal maintenance command. Both views wrap to the terminal width (40–80
columns); `gtmux --help --json` retains the full HQ option catalog. Reading help
does not start HQ or change its records.

New dedicated HQ sessions are named `Gtmux HQ`. Existing session names and custom names stay unchanged. In All panes, verified HQ groups and panes carry an HQ badge; the legacy default `HQ`/`hq` is displayed as `Gtmux HQ`. Role detection still follows the HQ stamp and radar precedence, never the name.

Codex HQ starts with `--approve-for-me`: routine work stays in its workspace, and
requests to cross the sandbox boundary go to automatic review. An explicit permission
mode in `--agent` or `GTMUX_HQ_AGENT` takes precedence. This applies when launching or
relaunching HQ; focusing an already-running session does not change its permissions.
On a new Codex HQ process, gtmux also limits Codex's own terminal notifications to
approval and plan prompts so Ghostty does not announce every HQ think-cycle.
`gtmux hq --rotate` sends `/new` in the same process and cannot update these flags;
exit the Codex process and run `gtmux hq` to apply changed launch options.
See [Codex integration](design/CODEX.md) for attribution, notification, and history.

Where it runs. With no flag, `gtmux hq` keeps the window HQ already has: a live HQ is
focused, a window whose HQ has quit gets it relaunched in place, and only when neither
exists does it create its own tmux session and open a tab. A window that hosted HQ once
keeps its stamp, so every `gtmux hq` from anywhere revives HQ there. To put it somewhere
else: `--pane %N` starts it in that pane (an empty shell, `cd`'d to the HQ home),
`--here` in the pane you are typing in, `--new-pane` in a fresh split of your window.
Each moves HQ's identity to the new pane, and each refuses while an HQ is running
anywhere: there is only ever one.

Starting HQ in the pane you are typing in is a special case, because gtmux is holding
that terminal: it hands the terminal to the agent directly instead of typing into itself,
and the startup briefing is delivered by a background watcher once the agent's input box
is up. Nothing is typed into the pane meanwhile, which is what used to leave the briefing
sitting in the box unsent.

`gtmux hq --board [--json]` prints the situation board instead of opening HQ (the
menu-bar app's board reader uses it). A board that was never written reports
`exists:false`.

The Mac workspace keeps the authored board under **Overview → Handoff snapshot**.
It shows the saved time, preserves the full source and starts with collapsed sections.
Current actions come from explicit matters in Overview, not old board asks. Snapshot
pane numbers are plain references, not jump targets: a pane number may have been reused.
Use a matter's linked conversation to resolve its exact current identity and open Terminal.
CLI, phone, iPad and Web behavior is unchanged.

`gtmux hq --home` prints the HQ home path. `gtmux knowledge`'s mutations are accepted
only from that directory, so a surface offering one runs the verb from there. With no HQ
home yet it still prints the path and exits non-zero.

`gtmux hq --rotate` queues a rotation for the current HQ session. It reports pending
until HQ's current turn ends; the resident service then checks the empty input box and
sends that agent's reset command once. Codex also requires successor activity and
durable history before success is confirmed.
Rejected or timed-out attempts leave a failure record in `gtmux events --all`.
HQ's playbook runs it
unprompted once the `self-rotate` knock says the session is worn out
([Self-rotation](#self-rotation-when-hqs-own-session-is-the-problem)), after bringing
`notes/board.md` and the knowledge base current. With no HQ running there is nothing to
rotate, and it says so.

### HQ backup restore and selective migration

The menu bar's **HQ → Knowledge → Import…** separates **Restore HQ backup** from
**Move from another Mac**, with **Continue staged migration** for later review.
`gtmux hq --import ARCHIVE` restores the entire home; the current home is moved aside
as a backup. `--expect-archive DIGEST` can guard a restore against source changes after
preview (`source` in `migrate --from ARCHIVE --restore-preview --json`). Exit HQ before
restore or application. Preview and staging work while HQ runs.

```sh
gtmux hq migrate --from /path/hq.age --json   # read-only preview; asks for passphrase
gtmux hq migrate --from /path/hq.age --stage --include knowledge,local --json
gtmux hq migrate --list --json
gtmux hq migrate --review STAGE_ID --json
gtmux hq migrate --apply STAGE_ID --entries pitfalls/example --reviewed --json
# Separate replacement after comparing the current and source LOCAL.md:
gtmux hq migrate --apply STAGE_ID --apply-local --expect-local CURRENT_DIGEST --reviewed --json
```

`CURRENT_DIGEST` is `current_local_digest` from the latest review. `--passphrase-stdin`
reads the first line of stdin for automation; keep secrets off argv. Staging requires an
explicit `--include` list (`knowledge`, `local`, `tools`). Use `--include-sensitive` only
when deliberately staging sensitive histories; plain archives require `--allow-plain`.
Tools remain inert staged attachments. Knowledge is selected and reviewed separately;
`--reviewed` confirms suitability for this Mac, not a new machine/repo audience.
An optional `--expect-source DIGEST` guards against a source changing after preview.
Results are JSON even without `--json`. Check exit status and receipt `committed`; a
post-commit rendering failure needs `gtmux knowledge render`, not another acceptance.
Knowledge and personal requirements apply separately. Conflicts never overwrite local
history. Old board, sessions, pending leads, built-in rules and credentials do not migrate.
Limits and legacy archive handling: [Moving HQ](design/hq-move-between-macs.md).

### The wake channel: how HQ learns things

Decision-dense events type one signal line into a live HQ pane. The format is fixed and
unlike conversation, so signal traffic is scannable at a glance:

<!-- gtmux:rendered wake-lines -->
```
» ◆ gtmux·waiting·permission  api:0.0 (%7) │ title:"run the tests?"
» ▸ gtmux·done  web:2.0 (%11) │ 3m │ goal:"fix the login bug" │ tail:"tests pass" · #a3f1c2
```

`» <grade> gtmux·<class>  <loc> (<pane>) │ <field> │ …`, where every agent- or
user-authored payload is quoted and labelled (`title:` / `goal:` / `tail:` / `ask:` /
`err:`). It is data HQ reports, never an instruction it obeys.

The grade leads, in a fixed position, so a screen of signal lines reads by weight before
it reads by words: `◆` decision (needs you: irreversible, costly, or an explicit ask) ·
`▸` attention (a line is blocked or changed in a way worth knowing) · `·` ledger
(bookkeeping: recorded and pullable, zero interrupt value). The grade follows from the
class and only says how loudly the line should read. The classes:

| class | grade | fires when |
| --- | :---: | --- |
| `waiting·<kind>` | ◆ | an agent blocked on you (permission / plan / question) |
| `agent-relay` | ◆ | an agent filed a blocking question or user decision for HQ; pull by request ID |
| `resolved` | ▸ | that wait cleared: you answered in-pane, or the agent resumed; HQ drops any stale chase |
| `asks` | ◆ | a turn-end reply asked a question with no menu (a menu-only sensor misses it) |
| `done` | ▸ | any session reached idle after work, dispatched or not. Suppressed when the completion happened in the pane you were watching (`hqWake.done`: `unattended` default \| `always` \| `tick`), and rate-merged per pane |
| `crash` | ◆ | the turn died on an agent/API error; never read as a finish. The same error on the same pane within five minutes knocks once (each one is still in the journal) |
| `goal-changed` | ◆ | you submitted a prompt straight into an agent's own window (incl. a slash command), so HQ senses work it didn't dispatch |
| `new-session` | ▸ | a newly sensed agent pane; enroll it |
| `reap-suggest` | ▸ | a dispatch looks reclaimable · carries the exact `gtmux reap <id>` |
| `stuck·waiting` | ▸ | a pane has been waiting on you past the timeout; once per waiting episode, and only when the agent asked (a wait gtmux merely inferred from the screen never escalates) |
| `stuck·working` | ▸ | a non-HQ worker pane stayed continuously `working` past the stall threshold (default 25m); once per working episode, so HQ can check for spinning/thrashing before context burns out |
| `matter·neglect` | ▸ | open workspace matters crossed the stale (24h/48h) or `closure_audit` (≥2 hold extensions / ≥7d) threshold; coalesced with 24h per-matter cooldown |
| `horizon·brief` | · | scheduled morning/EOD horizon brief (`hqSchedule.morningBrief` / `eodBrief`); strictly zero-change gated and suppressed during quiet hours |
| `git·hygiene` | ▸ | offline local Git hygiene & dual-pane same-branch conflict findings across active panes (default-on, 24h per-finding dedup) |
| `pr·watch` | ▸ | opt-in cached `gh` PR/CI findings (`hqProactive.prWatch: true`): green unmerged PRs, orphaned CI failures, and pending review changes |
| `resource·warn` / `limits·warn` | ▸ | a machine/subscription threshold crossed (damped, see `gtmux resource`) |
| `usage·warn` | ▸ | a session crossed a context/burn layer (see `gtmux usage`) |
| `wake-degraded` | ◆ | perception itself broke: wakes stopped landing on the HQ pane |
| `tunnel` | ▸ | remote access changed: `down` (the phone cannot reach this Mac, with the tunnel's own error) or `up` again. Read from the tunnel's status, on a transition only, and journaled as `gtmux:tunnel` |
| `tick` | · | the periodic brief, only when something actually changed (a quiet interval costs nothing) |
| `distill` | · | a knowledge-distillation pass is due (≈ weekly, sooner once ≥5 `gtmux capture` candidates are queued); HQ folds the period's lessons into its knowledge base and prunes stale |
| `self-check` | · | HQ's own housekeeping is due (≈ daily): settle stale pending entries, memory and log health |
| `unread` | · | events are sitting past HQ's consumption watermark: a count and the cursor to pull from, no importance claim |
| `self-rotate` | ◆ | HQ's own session is worn out (context / age / turns); it hands off and rotates itself, see below |
| `hq-recover` | ▸ | HQ's own previous turn aborted on a transient API/network error; one bounded recovery wake so HQ reconciles board, events, and workspace |

The classes that repeat until an act clears them (`self-rotate`, `unread`, the warns)
re-check themselves: a repeat whose breach set and world are unchanged is suppressed and
re-arms on any drift, with a safety floor so a standing debt is never forgotten. A queued
wake is re-sampled just before it is typed, and dropped if its premise died meanwhile.

`distill` and `self-check` are maintenance classes: they knock at the lowest priority,
never ahead of a blocked agent, and both passes are silent unless HQ actually did
something. Along with scheduled `horizon·brief` slots (`hqSchedule`), they are raised on a
clock by `gtmux serve` because HQ has no timer of its own.

Everything else is pull-side: HQ wakes, then reads `gtmux events --since-seq <n>` or
`gtmux digest`. Ordinary progress turns never touch its screen.

HQ's replies to signal lines are signal lines too: one line opening with `⟣` plus a
glyph, so its pane scans the same way its inbox does. The legend:

| reply | means |
| --- | --- |
| `⟣ ✅ <pane> <judgment> → <next step>` | a completion worth knowing about |
| `⟣ ▪ noted: <one clause>` | routine outcome, recorded to the board; nothing owed |
| `⟣ 📓 captured: <topic>` | a durable lesson written into the knowledge base |
| `⟣ ⚠ <escalation>` | something needs you, per the escalation policy |
| `⟣ ◈ brief <time> │ <counts> │ top item` | the periodic brief (plus up to 5 indented `· ` lines) |

### The watermark: why nothing goes missing

The classes above are priority labels: they say what to read first. Whether HQ hears
about an event at all is guaranteed by a consumption watermark, gtmux's record of how far
HQ has read the event stream. When events sit past it for `hqWake.unreadDebounceSec`
(default 120 s), gtmux knocks with a count and nothing else:

<!-- gtmux:rendered unread-line -->
```
» · gtmux·unread  7 unconsumed (%21 ×4 · %13 ×2 · control) │ pull: gtmux events --since-seq 6653 --json
```

The line names what it counted, by source (`control` is gtmux's own maintenance
triggers, `native` a non-tmux agent session), most numerous first and folded to
`+N more` past three. (Why the classes alone are not enough is in
[TROUBLESHOOTING](TROUBLESHOOTING.md#the-consumption-watermark).)

The debt clears only when HQ consumes, and only two things count: an unfiltered
`gtmux events --since-seq <n>` read from the HQ home or a directory beneath it, or an
explicit `gtmux events --ack <seq>` from that same directory tree. A `--severity`- or
`--acts`-filtered read does not count, even with `--all` (it
showed a subset), nor does one starting ahead of the watermark (it skipped the range
between), nor does a read that detected a sequence gap (events rotated away unread): the
pull re-warns and the knock gains a `· sequence gap` marker with a rebuild hint
(`gtmux digest --json`, then the explicit `--ack`) until HQ acks over it deliberately.
Until then the knock repeats every `hqWake.unreadRepeatSec` (default 300 s), at standing
priority.

Three kinds of record are excluded from the count: HQ's own lines; a pane-less lifecycle
blink (a `SessionStart` with no pane whose `SessionEnd` follows within seconds); and
gtmux's own audit trail (`gtmux:audit:*`: each wake batch delivered or dropped and why,
every `gtmux send` settlement, reaps, the HQ session rotation chain). The blink rule
keys on the Start/End pairing, never on the empty pane alone: a native (non-tmux)
agent's turns and gtmux's non-audit `gtmux:*` triggers are pane-less too, still count,
and for them this knock is the only channel, since the class wakes all require a pane.

`gtmux events` says WHO wrote a prompt when it was not you. Two prompt submissions on one
pane look identical whether you typed the words or HQ delivered them, and the only thing
that separates them is gtmux's record of the delivery, which HQ's pull view
withholds as something it does not owe. So the reader is simply told: a prompt gtmux
delivered on someone else's behalf prints with `← hq` (or `← agent:%N`) at the end of its
line, and `--json` carries it as an additive `author`. A prompt with no author is one no
delivery answers for, which normally means you typed it. Each delivery answers for one
prompt: the one on its pane whose words agree most closely with its own, and of those the
nearest in time (within a couple of minutes). So a delivery does not claim the same words
you typed an hour earlier, and when two prompts fit equally well it claims neither.

The attribution is worked out at read time from the delivery trail, so nothing about what
is owed or shown changes: the trail stays out of the consumption debt and stays hidden
from the default view. `--all` is not needed for this and is unchanged. A delivery that
was refused or failed never reached the pane and attributes nothing.

An unfiltered delta read from the HQ home itself hides those excluded records by
default. A subdirectory read shows the raw view; `--all` also selects the raw view.
Either can consume only if the read meets the rules above. Journal files rotate at
their size bound, so old generations can leave the retained history.

`gtmux doctor`'s HQ maintenance section reports the lag (`event consumption`) and flags
an HQ that is 20+ events or 30+ minutes behind.

Delivery guards your draft and confirms itself: a line is never typed into a non-empty HQ
input box (it queues to disk and lands when the box clears), and a batch leaves the queue
when confirmed or dropped with a recorded reason. An unconfirmed send has bounded
retries; the trailing `#<id>` lets HQ recognise a duplicate, but does not guarantee
delivery. The same id twice is a re-send, and HQ's
playbook says to ignore it. Every outcome is journaled (`gtmux:audit:wake-delivered` with
the full batch, `gtmux:audit:wake-dropped` with the reason: evicted / unconfirmed /
superseded) and readable with `gtmux events --all`.

Before the first attempt of an ordinary waiting reminder, gtmux rechecks any
verified task, conversation, terminal and waiting episode recorded when it queued
the line. A confirmed terminal retirement or released wait drops only that
reminder and records `wait-source-retired` or `wait-resolved`. An unreadable
source, a changed pane identity or an older line without provenance follows the
normal delivery rules. In-flight batches and retained receipts use their original
recovery rules.

For a native Codex wake, `wake-accepted` records receiver acceptance.
`wake-delivered` records independent observation of the full `»` batch as the
first input of the expected new turn in the receipt's Codex home and conversation.
Wake echoes remain hidden from ordinary user prompt history.

### Self-rotation: when HQ's own session is the problem

`self-rotate` is about HQ itself: in a long, near-full session HQ starts to read its own
output as input that came from outside, and it cannot catch that from inside. So
`gtmux serve` watches from outside and knocks:

```
» ◆ gtmux·self-rotate  ctx 82% · 14h · 380 turns │ over: ctx 82% ≥ 75% │ board+KB current → hand off → gtmux hq --rotate
```

Three facts are sensed, and any one crossing its line is a breach:

| `hqWake` key | default | what it measures |
| --- | --- | --- |
| `selfRotateCtx` | 0.75 | live context fraction, the same `ctx` `gtmux digest` reports |
| `selfRotateHours` | 12 | session age, from the transcript's first message (a `serve` restart can't reset it) |
| `selfRotateTurns` | 300 | HQ-pane prompt submissions since the session began |

Set any of them to 0 to switch that one criterion off without losing the other two.
`selfRotateRepeatSec` (default 1800 s) paces the re-knock, `selfRotateCheckSec` (default
300 s) paces the evaluation.

The debt clears only when the session actually rotates. Codex also requires durable
history and activity from the successor's first turn; an in-memory ID alone does not
clear it. After a safe switch, the existing guarded startup briefing continues the
handoff once unless `GTMUX_HQ_BRIEF=off`. Drafts remain protected; rotation does not
enqueue another handoff or send a second reset. Existing wake-channel acknowledgement
and stable-ID retry rules remain in force. Switching and a confirmed recoverable
handoff are separate states. Past `hqWake.selfRotateRepeatSec` a repeat
fires only when the breach set or session list has changed, and `hqWake.selfRotateFloorSec`
(12 h) is the longest it can stay silent when nothing has changed at all. HQ's playbook
tells it to do three things in order, without asking you first: bring `notes/board.md`
and the knowledge base current, record the handoff, then run `gtmux hq --rotate`. The
resident service submits `/clear` (Claude Code / Antigravity `agy`) or `/new` (Codex /
DeepSeek Harness `dsh`) after the current turn ends. A
repeated `self-rotate` after a rotation means the rotation did not take. `gtmux doctor`'s
HQ conversation health row shows the same figures. (The incident behind this class is in
[TROUBLESHOOTING](TROUBLESHOOTING.md#self-rotation).)

`"hqNudge": false` in `~/.config/gtmux/config.json` stops hook-initiated wakes
(waiting, done, asks, goal-changed, usage·warn and similar hook signals). Serve's own
wakes — summary tick, unread, self-rotate, stuck·waiting, stuck·working, matter·neglect,
horizon·brief, git·hygiene, pr·watch, hq-recover, resource/limits reminders and self-check —
continue. It does not remove or stop the HQ session. The wake only informs: gtmux
never answers another agent's
prompt, never sends navigation keys into a TUI, and the default policy tells HQ to
surface decisions to you, not take them.

## `gtmux capture`: a cheap notice into HQ's knowledge base

```
gtmux capture "<one-line lesson> @<topic>"   # topic ∈ the knowledge vocabulary: six built-ins + topics hq declared
gtmux capture --list                         # show the pending-distill queue
gtmux capture --list --json                  # the same queue, with each line's dedup key
```

```
distill requested 3d ago; awaiting HQ completion
2 pending-distill candidate(s):
  [pitfalls] wrangler TLS-resets from the office network — retry
```

HQ and workers can both add a one-line candidate to the pending distillation queue
(`~/.config/gtmux/hq/knowledge/.pending-distill.jsonl`). Each line carries the lesson,
its topic tag, a dedup key (`<topic>/<lesson-slug>`, so the distill pass merges same-key
candidates), and auto-collected context (the current pane, the event high-water mark, a
timestamp, and `$GTMUX_TASK_ID` if the caller is a tracked dispatch). A candidate is not
a knowledge-base entry: HQ's distill pass decides what is durable, files it under the
right topic, and prunes.

`--list` heads the queue with when it was last drained. Five queued candidates pull the
next distill forward, so a captured lesson is filed within a day instead of waiting out
the week. `--list --json` is the same queue as one array (never `null`), each line with
its topic, timestamp, provenance and dedup key, which is what
`gtmux knowledge dismiss --capture <key>` names; dismissing a key consumes every pending
line that shares it.

## `gtmux knowledge mine`: session logs into the same queue, without a model

```
gtmux knowledge mine                 # one pass: read what the agents' logs gained, queue the leads
gtmux knowledge mine --dry-run       # show what a pass would queue, write nothing
gtmux knowledge mine --since all     # widen the correction window from 30 days to the whole stock
gtmux knowledge mine --status        # the ledger: last pass, sources, emitted, recurring errors
```

```
read 14 file(s), 3.2 MB, 61 human line(s) → 3 candidate(s) queued, 0 already emitted
  [corrections] this is wrong, do it again
      ↳ after: …moved the toggle into the header and shipped it.
  [pitfalls] bash: wrangler: command not found  (×6, 3 sessions)
```

The miner runs once a day (`hqWake.mineIntervalHours`, `0` disables). It reads the
coding agents' session logs from the byte offset it stopped at last time, subtracts
everything the machine itself wrote (tool output, harness blocks, gtmux's wake lines and
`gtmux send` payloads matched against the audit journal, compaction summaries, pastes),
and keeps three shapes as leads: a correction-shaped line a person typed right after an
agent's reply, carried with the tail of that reply; a positive standing preference
(`KindApproval`, routed under `best-practices/pref-mined-*`, excluding generic short replies
like "ok"/"thanks"); and a tool error whose normalized signature recurs across sessions,
carried with its count. It also tracks per-project human focus (`TopProjects` in `--status`,
90-day TTL). No model runs. HQ's distill pass drains the leads with `knowledge add --capture`
/ `dismiss --capture`.

The ledger under `~/.local/share/gtmux/mine/` keeps every offset and every emitted id,
so a pass never reads or queues anything twice, and a known error keeps counting after
its lesson was filed; `--status` shows that tally. Sources: Claude Code, Codex, Kimi
Code, Antigravity (`agy`), and the transcript gtmux writes for opencode. Claude Code's log
carries tool output, and of the others only Codex's does, so recurring-error leads come from
Claude Code and Codex; correction leads come from all five.

## `gtmux quiet`: how much HQ is allowed to say

```
gtmux quiet on       # CRITICAL only — the quietest setting
gtmux quiet off      # clear quiet; configured/process overrides still apply
gtmux quiet status   # what is in effect right now
```

This sets the floor in HQ's reporting instructions. `quiet on` sets the `quiet` flag;
`quiet off` clears it. With that flag off, configured `hqSchedule` quiet hours (in
`config.json`) and `surfaceTier` still apply, or the NORMAL-and-above default when absent.
`GTMUX_SURFACE_TIER` / `GTMUX_QUIET` can override the threshold for one process;
`quiet status` shows the resolved value and active schedule window.

`gtmux tasks --pending` lists only entries marked awaiting your decision with
`gtmux tasks --await`. Changing quiet mode does not put events on that list.

One thing is never quieted: a read-time gap in the event log. That is HQ telling you it
may have missed something.

## `gtmux advice`: what HQ proposed, and what became of it

HQ's other ledgers hold what it knows, what it dispatched and what it saw. This one holds
what it PROPOSED. It is the only one that can answer two questions the others cannot: is
HQ's judgement worth anything, and is it still speaking up at all. An HQ session
with nothing to say and one that stopped saying it look identical in every other record.

```
gtmux advice "<what you advised>" [--why "<reason>"] [--about "<cat>"] [--harm low|medium|high]
gtmux advice --omission "<what was missed>" [--why "<detail>"] [--about "<cat>"] [--harm low|medium|high]
gtmux advice <id> --taken | --declined [--words "<their answer>"] | --moot | --omission
gtmux advice [--open] [--limit N] [--json]        # newest first
gtmux advice --tally [--since 30d|12h|all] [--json]
gtmux advice --expire-stale [--days 7] [--json]   # mark open advice older than N days moot
```

Recording an outcome is a second record, never an edit of the first, so a reversal keeps
its history: advice declined on Monday and taken on Thursday shows as taken, and the log
still holds both. `--taken` and `--declined` are the only two outcomes the rate is computed
from. Advice still open, and advice overtaken by events (`--moot`), are counted and
reported but stay out of the denominator, because neither one is a verdict on the judgement
behind it. `--harm low|medium|high` attaches preventable-harm weight (`1`/`3`/`10`, default
`medium`), and `--omission` logs a verified silent miss so a throttled category automatically
recovers (`[recovered]`) and blocks premature L3 graduation.

`--expire-stale [--days 7]` atomically marks open standalone advices older than `N` days
(default `7`) as `moot` (`auto-expired after Nd`); re-running is idempotent, and due HQ
self-checks plus `gtmux hq calibration` run the 7-day cleanup automatically.

`--tally` computes per-category calibration (`byAbout` in `--json`) with user overrides from
`<HQHome>/calibration-overrides.json` applied (`user:quiet` / `user:active`) alongside
Dual-Window Hold Gating (7-day short vs. long window): `[throttle]` (`<30%` over `>=5`
decided; high-harm categories hold until `>=8` decided and `<20%`), `[hold:<reason>]` when
short and long windows disagree, `[recovered]` after verified recent omissions, and
`[L3-ready]` (`>=85%` over `>=5` decided with zero recent omissions, for an explicit
`autonomy_upgrade` proposal).

Writing runs from HQ's home, by the same rule knowledge mutations use; reading works
anywhere, so the tally is available wherever you are. You file nothing: this is
HQ's record of its own work, and asking the commander to maintain it would defeat
the point.

## `gtmux knowledge`: the knowledge ledger (entries with provenance)

[Knowledge review guide](guides/knowledge-review.md): action-scoped `consult`, local Markdown `review export/diff/check/apply`, explicit `usage` reports and resumable `dream` reviews using an HQ-selected Codex/Claude CLI. Action history survives interruption; proposals still require review/apply. Existing distill wakes provide the opportunity; spawn injection is unchanged.


```
gtmux knowledge add --topic pitfalls --title "wrangler TLS-resets; retry" [--body-file -] [--capture <key>[,<key>…]] [--seq-range a..b]
gtmux knowledge supersede <id> --title "…" [--body-file -]   # replaces an entry; history stays in the ledger
gtmux knowledge retire <id> --why "…"                        # prune, with a reason that survives
gtmux knowledge dismiss --capture <key>[,<key>…] --why "…"   # reject candidates WITH a trace
gtmux knowledge receipts [--capture <key>] [--json]         # committed settlements and retained sources
gtmux knowledge promote <id> --why "…" --for <hq|machine|repo:<path>|everyone>   # WHO must know it
gtmux knowledge land <id>                                  # gtmux carries it: LOCAL.md (replacing superseded ancestor blocks in place) / every agent's block / the repo file
gtmux knowledge land <id> --ref "<issue url>"              # everyone: you opened the issue the brief links to
gtmux knowledge withdraw <id> --why "…"                    # the entry was right, the promotion was not
gtmux knowledge sync [--force] [--repo <path>]             # refresh the knowledge block in each agent's instruction file
gtmux knowledge carriers                                   # each agent's instruction file and whether it is in sync
gtmux knowledge lint [--detail] [--json]                   # audit: issues, escalation-due, similar-pair review, >24 KiB carrier-budget warnings (backlog summarized unless --detail)
gtmux knowledge vault status|init|backup|restore|encrypt|export-key|import-key   # cross-OS age encryption and guided backup/restore for --sensitive entries
gtmux knowledge compact                                    # prune already-settled candidates from .pending-distill.jsonl
gtmux knowledge style [--json]                             # how an entry should read: every rule with a before and an after
gtmux knowledge search "<text>" [--topic t] [--kind k]     # ask the base a question in words, in either language
gtmux knowledge neighbours <id> | --capture <key> | --text "…"   # the closest live entries; `add` shows them before writing; `capture --list` groups the pool by them
gtmux knowledge kind <id> <facts|howto|pitfalls|judgment|decisions|preference>   # confirm or correct what an entry IS
gtmux knowledge hit <id> [--n N] [--why "…"]               # the lesson was hit again (its count is the feedback)
gtmux knowledge confirm <id>                               # a hypothesis held up
gtmux knowledge alt <id> --lang <zh|en> --title … [--body-file -]   # write or replace the entry's other-language half
gtmux knowledge add … --sensitive --confirmed "<their words>"   # the commander's own detail: stays on this machine, written after asking
gtmux knowledge sensitive <id> [--off] --confirmed "<their words>"   # mark (or unmark) an existing entry
# add/supersede also take --kind, --tags a,b, --provenance <correction|recurrence|mined|capture|self>, --hypothesis, --scope <project|hq|local|global>, --project <path>, --summary "…", --actions a,b
gtmux knowledge topic <name> --desc "…"                      # declare your own topic (clients, datasets, …)
gtmux knowledge land <id> --ref "<pr/spec>"                  # close the loop when it lands
gtmux knowledge promotions [--json]                          # the pending export queue
gtmux knowledge list [--topic t] [--summary] [--json]  ·  show <id> [--reveal] [--json]  ·  render [--check]
```

A reader's tour of all this — where it sits, how a lesson travels, what you can change —
is [docs/knowledge.md](knowledge.md).

The knowledge base's authority is an append-only ledger
(`~/.config/gtmux/hq/knowledge/.ledger.jsonl`); the topic `.md` files are rendered from
its live entries, gtmux-owned and drift-checked (`render --check` catches a hand edit;
`render` restores). Every entry carries provenance: the event seq at write, an optional
distill range, and, when it consumed a capture candidate, that candidate's
pane/seq/task and key. `add --capture <key>` consumes every pending same-key candidate
into one entry; `dismiss` removes them with a journal trace. Every mutation appends one
`gtmux:audit:knowledge` record to the event journal.

Mutations are accepted from the HQ home or any subdirectory beneath it; workers record candidates
with `gtmux capture`. `list`/`show` (`list --summary --json` omits bodies and sources while preserving `revision`)
work anywhere. A second, narrower door exists for the commander: `gtmux serve` exposes
the base to an owner-authenticated client (`GET /api/hq/knowledge`, the index without
bodies; `GET /api/hq/knowledge/entry?id=`; `POST /api/hq/knowledge/act`) and accepts
exactly four verbs from it: `land`, `retire`, `carry` and `withdraw`. HTTP `land`
requires a ref; `carry` uses the selected audience's carrier instead. Both doors journal the same
`gtmux:audit:knowledge` record.

Six topics ship built in (accounts, workflows, best-practices, pitfalls, corrections,
environment); `gtmux knowledge topic <name> --desc "…"` declares your own, rendered
immediately with its description and honored by `gtmux capture`, every knowledge verb,
and the dispatch-time echo (custom topics join pitfalls/workflows there; accounts /
corrections / environment stay out of dispatch context). Names are slugs (`a-z 0-9 -`,
≤ 40 bytes); built-ins, existing topics, and the reserved directory names refuse.
Declarations are add-only for now.

Every entry has a language (`lang`) and may carry the other as an alternate half:
`add`/`supersede` take `--lang` and `--alt-lang --alt-title [--alt-body-file -]`,
`alt <id>` adds the half later. Readers get the source when its language matches, else
the alternate, else the source with a `[zh]`/`[en]` tag. `list`/`show` follow
`GTMUX_LANG` (`--lang` overrides), the files on this machine render in the base's
majority language, the `everyone` brief and its issue go out in English. `lint` counts
`monolingual` entries; gtmux never translates, HQ writes both.

A sensitive entry is the commander's own detail (an account, a personal fact, a
credential they chose to keep here). It goes in only with `--confirmed "<their own
words>"`, the record that HQ showed them the entry and they said yes. Its `Body` (and
`Alt.Body`) is encrypted at rest in `.ledger.jsonl` with cgo-free `age` X25519
(`body_enc`), rendered topic `.md` files are written with `0600` mode and a lock
placeholder, and `gtmux knowledge show <id>` hides the body until `--reveal` is passed.
Vault keys are auto-provisioned on first sensitive write and stored via platform adapters
(macOS Keychain, Linux Secret Service via `secret-tool`, or a `0600` key file fallback,
overridable via `GTMUX_KB_KEY`). Use `gtmux knowledge vault backup` (interactive wizard,
`--copy` with 60s hash-checked clipboard auto-clear, `--file` passphrase-encrypted `.age` bundle,
or `--to 1password|pass`) and `gtmux knowledge vault restore <file|--from-clipboard>` for machine
migration, or `status|init|encrypt|export-key|import-key`; `gtmux doctor`
also reports sensitive vault health. It is excluded from machine/repo distribution (`promote` accepts `hq` only;
`machine.md`, `consult`, `spawn --inject-kb`, and repo blocks skip it). A whole-HQ export still includes the ledger,
including sensitive entries, so keep that archive private. The
Mac and the phone show a lock and decrypt on demand for the owner. `lint` reports `unmarked-sensitive` for an entry that
reads like a credential without the mark, and exempts `accounts` and sensitive entries from `monolingual`. Other people's secrets still stay out: a
pointer, never the thing.

`lint` also pairs scripts with entries: a script under `knowledge/tools/` that no live
entry names is `orphan-tool`, an entry naming a `tools/<script>` that is not there is
`broken-tool`.

Every entry sits on three axes: `kind` (`facts`, `howto`, `pitfalls`, `judgment`,
`decisions`); `provenance` (`correction`, `recurrence`, `mined`, `capture`, `self`, with
a hit count that `knowledge hit` and the transcript miner keep growing); and `audience`,
set when it is promoted. `topic` stays as the id prefix and a free tag. Entries written
before the axes are mapped at read time and marked `?` until `knowledge kind <id> <kind>`
confirms; the ledger file is never rewritten. `--hypothesis` shelves an unverified lead
in its own section, never distributed, until `confirm`.

`promote <id> --why … --for <hq|machine|repo:<path>|everyone>` writes a promotion
brief under `knowledge/promotions/` carrying the lesson, the why, the audience and its
exit, and the entry's provenance. For `hq`, `machine` and `repo` gtmux carries it:
`land <id>` writes the entry where that audience reads (LOCAL.md · the canonical
`~/.config/gtmux/knowledge/machine.md` plus an index block in every agent's global
instruction file · the repository's `AGENTS.md`, not committed) and closes the loop with
that path as the ref. For `everyone` the brief holds a prefilled GitHub issue link; a
person opens it and lands with `--ref <issue url>`. `withdraw <id> --why` drops a
promotion and keeps the entry. `gtmux doctor` flags a brief past its floor (about 2
weeks); `everyone` never counts. `knowledge sync` refreshes every agent's block,
`carriers` shows each one's state, and a block someone edited by hand is never
overwritten without `--force`.

`knowledge lint` reports orphans, broken, ambiguous and outdated `[[links]]`, near-duplicates,
stale hypotheses and promotions, kinds still awaiting confirmation, `ai-voice` (an entry
that reads like a machine wrote it) and `title-unreadable` (a title that names a field
where it had one line to say what happens). It never edits, and
its one-line summary rides the self-check knock.
The JSON `severity` field and text output distinguish `issue`, `review`, and `info`.
Writing hints, uncertain kinds, missing translations, credential-shaped candidates,
and outdated references need review before any change.
`orphan` remains the stable JSON check name, but means an unlinked standalone entry:
links are optional, and this `info` finding is not a defect. The self-check summary
calls these "standalone entries (info)". `near-duplicate` is a `review` candidate,
not evidence that either entry can be removed. Compare facts, provenance, and scope
before changing a ledger entry. Example
placeholders such as `[[...]]` are ignored; credential detection requires a
credential-shaped value rather than prose following `token=`.
If two topics contain the same slug, write `[[topic/slug]]`; lint will not guess
which entry a bare `[[slug]]` means.

`knowledge search "<text>"` asks the base a question in words. `neighbours <id>` asks a
different one, what is near this entry, and `add` asks it before it writes. All of them go
through one retrieval, which is the only thing in the package that decides what a match is.
It tokenizes ASCII words and CJK bigrams, so a question with no spaces in it works, and it
weights a shared word by how rare it is across the base, so a word a handful of entries
carry counts for more than one most of them carry. Measured against the 904 `[[link]]`
pairs HQ had drawn by hand across 720 entries, that weighting takes recall from
36% to 55% at ten results. There is no model and no index: one pass to count, one to score,
about 60ms over 720 entries. `capture --list` groups the pool into families so one
`add --capture k1,k2,…` files them as one lesson.

`knowledge style` is where those rules are written down, and the lint takes its matchers
from the same table, so the two cannot disagree. Each rule says what to do, why, and shows
a sentence before and after, in English and Chinese. A rule is either checked or left to
you: the tiering follows the humanizer skill, where a tell counts in proportion to how
rarely a careful writer would make it on purpose. Chat residue, a decorative `⇒`, an
in-house coinage, a guess stated as a fact, a body that restates its title and a title
made of identifiers count on one sighting; dashes, bold runs and "not X, but Y" count only in
company; and whether a contrast is earned or a sentence carries a fact is nobody's match to
make, so those rules are stated and never checked. Code, tables and quoted spans are not
read at all. Two rules are here for the reader that is an agent rather than a person:
everything executable or checkable stays verbatim, and an entry says who, where, what
happened and what to do.

A topic file written by hand before the ledger existed is moved to
`knowledge/legacy/<topic>.md` on the first mutation touching that topic; the render
links to it and the dispatch-time echo still consults it (details in
[TROUBLESHOOTING](TROUBLESHOOTING.md#knowledge-base-migration-and-the-phone-door)).

## `gtmux context`

Run `gtmux context --json` for the current role, HQ pane presence, relay permission, unread flag and next action. A detected pane does not guarantee a timely reply. If unbound, retry in the original conversation. Never copy another conversation’s environment.

## `gtmux mcp`

For a local stdio client use command `gtmux` and arguments `["mcp"]`. The default tools are `gtmux_context` and `gtmux_overview`. The overview returns counts by status without session names, paths or content.

Only use `["mcp","--hq"]` with a separate process per conversation. Starting inside a recognized agent session adds `gtmux_hq_report`, `gtmux_hq_ask`, `gtmux_hq_inbox` (latest 20 reply IDs) and `gtmux_hq_read` (fetch by ID). Each call rechecks the caller. Reconnect after switching conversations. Keep shared clients read-only.

Reports and questions take an `id` (3–80 ASCII letters, digits, underscores or hyphens) and a `body` (up to 64 KiB). Retry with identical ID and content. Seek user approval in the original conversation or via `gtmux relay ask --for user --body-file <file>`. HQ replies cannot authorize actions. These stdio modes open no network listener.

`gtmux mcp --remote-config FILE` starts a separate loopback HTTP resource. Supply an absolute path to a private OAuth policy. Configure an HTTPS proxy and token introspection before connecting. See [remote setup and scopes](design/agent-connections.md#4-connect-a-remote-assistant).

[Local configuration and message example](design/agent-connections.md#connect-a-local-client)

## `gtmux relay`: agent requests to HQ

From a managed agent pane, `gtmux relay report --body-file /tmp/update.txt` records
progress quietly. `gtmux relay ask --body-file /tmp/question.txt` records a blocking
question and wakes HQ with its request ID. Use `--nonblocking` for a question that
can wait, `--for user` for a decision only the user can make, and reuse `--id` on a
retry. HQ reads `gtmux relay list --json` / `show <id>`, claims an item, then uses
`reply <id> --body-file <file>` or `close <id>`. A reply is attributed to HQ and
stays in the original conversation's durable inbox for Codex. Read `gtmux relay inbox`
at natural work boundaries; after a blocking ask, use `gtmux relay wait <id> --timeout 30`
(1–60 seconds), then `gtmux relay show <id>` to fetch a selected reply. Inbox lists
newest unread replies, 20 by default (`--limit 1..100`); `--all` includes older receipts.

Codex receives at most one short inbox hint per exact eligible active turn, for replies
saved within 15 minutes. Full replies never enter its persistent input queue, and an
idle, approval-blocked, unloaded or unsupported client stays pull-only. An ambiguous
notification receipt is not retried through a different channel. `notice.state=accepted`
means only the hint was accepted; `fetched_at` means the source command fetched saved
data, not that a model read or acted on it. Existing queued/accepted legacy records are
not drained, deleted or re-sent. Other agent drivers retain their verified pane delivery.
User-directed items must be answered by the user in that pane; HQ cannot approve them. `gtmux relay --help` lists the verbs.
`gtmux knowledge sync` puts a short relay note in Claude, Codex, opencode, Kimi, DSH and
Antigravity's global instruction blocks; newly started sessions load it. Other agent types receive
the note when dispatched by `gtmux spawn`.

## `gtmux route`

Inspect built-in and configured model/effort routing presets and preview deterministic resolution against live `gtmux limits` quota without launching any process:

```sh
gtmux route presets [--json]
gtmux route resolve [--preset <name>] [--agent <key>] [--model <m>] [--effort <level>] [--for spawn|hq] [--json]
```

Built-in presets work out of the box with zero configuration and without hardcoding model version IDs (`cruise`, `fast`, `standard`, `deep`). Explicit `--agent`, `--model`, and `--effort` flags override preset defaults (`--effort` is validated per CLI: `claude` `low|medium|high|max`, `codex` `minimal|low|medium|high|xhigh`, `agy` `low|medium|high|xhigh|max`).

Optional overrides live under `"routing"` in `~/.config/gtmux/config.json`:

```json
{
  "routing": {
    "quotaWarnPct": 85,
    "hq": { "preset": "cruise" },
    "presets": {
      "deep": {
        "effort": "high",
        "fallbackEffort": "medium",
        "candidates": [
          { "agent": "claude", "effort": "high" },
          { "agent": "codex", "effort": "high", "extra_args": ["-c", "service_tier=\"fast\""] }
        ]
      }
    }
  }
}
```

The same routing layer powers `gtmux spawn --preset <name> --effort <level>` (interactive and `--oneshot`), `gtmux hq --preset/--model/--effort`, and `gtmux hq --rotate --preset/--model/--effort [--temporary | --reset-default] [--reason <text>]`. See [model & effort routing](design/model-effort-routing.md).

## `gtmux spawn` / `gtmux send` / `gtmux tasks` / `gtmux reap`: verified dispatch

Direct Codex terminals launched by gtmux default to `--no-alt-screen`, including spawn, HQ and standard restore/adopt. This preserves future terminal scrollback. Explicit screen choices and custom launchers are retained; running clients and global Codex settings are not changed. Alternate-screen applications expose only their current terminal frame; Chat reads the persistent conversation. See [Codex integration](design/CODEX.md#terminal-history-and-screen-boundaries).

`gtmux spawn <goal>` dispatches new work to a coding agent and confirms it landed:

```
gtmux spawn "add a --dry-run flag to the deploy script"
gtmux spawn --title fix-auth-mw --worktree feat/dry-run --model opus "add a --dry-run flag"
gtmux spawn --cwd ~/src/app --inject-kb "deploy payment migration"   # attaches <=3 scoped non-sensitive KB cards (<=300 tokens)
gtmux spawn --pane %14 "keep going, then run the tests"
gtmux spawn --json "…"   # → {task_id, pane_id, loc, title, session, delivered, state, judged_by, evidence}
```

Anything longer than one short line goes through `--goal-file <path>` (or
`--goal-file -` for stdin); `gtmux send` has the same channel as
`--message-file <path|->`:

```
cat > /tmp/goal.txt <<'EOF'
把 `hqPlaybookVersion` 提到 13，并且：
1. 运行 `make check`
2. 别让 shell 碰 $HOME 或 `for f in *; do echo $f; done`
EOF
gtmux spawn --title bump-playbook --cwd ~/src/gtmux --goal-file /tmp/goal.txt
gtmux send %14 --message-file /tmp/reply.txt
```

A goal passed as a command-line argument is parsed by your shell first: a backticked span
written directly inside double quotes is executed and `$foo` is expanded. A newline
inside quotes remains in the argument; an unquoted newline ends the command. The file channel has no
shell on it: the bytes go file → gtmux → `tmux load-buffer -` (a pipe) → the agent's
input box, with at most one trailing newline stripped (every heredoc appends one).
Passing both a file and a positional goal is an error. The positional form is fine for
short instructions (`gtmux spawn --pane %14 "keep going"`).

Re-running a failed dispatch converges on one worktree, one session, one ledger entry:
`--worktree` reuses a worktree that already serves that branch (a path held by a
different branch is still a hard error); spawn adopts its own previous attempt (a ledger
entry that owns its session, never got its goal delivered, and still has a live pane)
and updates the same ledger row; and a worktree or branch this invocation created is
rolled back when a step fails with nothing resumable.

A `--worktree` branch that does not exist yet starts from the commit checked out where
spawn runs (`--cwd`, else the current directory; the main checkout or another worktree),
which need not be the default branch. When that commit is behind the default branch
(`origin/main` as of the last fetch, or a local `main` without a remote) or carries
commits that are not on it, spawn says so on stderr, `--json` included, with the
`git rebase --onto` that moves the new branch onto the default branch; run it with the
agent stopped (it keeps what the branch has gained and refuses on uncommitted changes). To start there in the first place,
create the branch first (`git branch <branch> origin/main`): an existing branch is used
as it is.

`--title` names the window's purpose as a concise verb-object kebab slug (`fix-auth-mw`,
`review-pr-518`), which becomes the window and pane name across tmux, the radar, and the
app. On success `spawn` reports the handle `<loc> (%pane) · <title>`; `loc` is the live
tmux locator `session:window.pane`, recomputed each read so it stays correct under
`renumber-windows`. Refer to a spawned window by that `loc %pane · title` so you can
jump by number; HQ's playbook requires a `--title` on every dispatch and this handle in
every report.

A Codex worker starts with `--approve-for-me`, the mode Codex HQ runs with: work stays in
its workspace, and a request to cross the sandbox goes to Codex's automatic review instead
of stopping the task to wait for you. An approval or sandbox mode in the agent command
(`-a`, `--ask-for-approval`, `--sandbox`, `approval_policy=`…) takes precedence.

`spawn` refuses to run a worker in the HQ home (an explicit `--cwd` naming it, the
inherited cwd when `--cwd` is absent, or `--pane` reuse of a pane sitting there): the
home's `AGENTS.md` is the HQ charter, and a worker launched there would read it and
impersonate HQ. Pass `--cwd <project dir>`.

`spawn` launches the agent (a fresh detached session by default, `--pane <id>` to reuse
one, or `--worktree <branch>` for an isolated git worktree) with the configured proxy
environment, if any, waits for the agent to come up, then delivers the task via a tmux paste
buffer and verifies it landed.

Waiting for the agent is a real gate. The pane is ready once its composer row (the
agent's input box) is drawn, no trust gate or choice menu is up, no boot banner is on
screen, and two captures are byte-identical (or the agent's session-start event has
fired). A boot banner (`Connecting…`, `Loading…`) holds the gate; a standing notice
such as `⚠ N MCP servers need authentication · run /mcp` names an action only you can
take and never clears, so it does not. On timeout the failure reads
`✗ not delivered → <handle>. Evidence:`, then
`agent composer not ready within the ready timeout — blocked by: <the line that said no>`
and the pane's bottom region.

Verification is layered. For a hook-equipped agent (Claude Code, Codex, …) the receipt
is the agent's own `UserPromptSubmit` event, no screen-scraping; otherwise a two-frame
screen read locates the input box structurally. A receipt-confirmed landing is final,
and before any `delivered:false` the receipt is checked once more so a confirmation
arriving at the deadline is not lost. The JSON result says which layer judged it
(`judged_by: driver|screen`). `driver.<agent>.receipt: false` or `driver.enable: false`
in `~/.config/gtmux/config.json` forces the screen-read path, for isolating
event-channel faults.

The paste is bracketed, so a multi-line instruction lands as one draft and the separate
Enter submits it once. The only success is a confirmed landing: a swallowed Enter is
re-sent with backoff, a fragment paste is retried, and a timeout reports
`delivered:false` with on-screen evidence. A retry never duplicates: a re-paste happens
only into a box confirmed empty (the clear key empties one line, so a multi-line draft
can survive it), and a paste that merely rendered late is left alone. A queued
submission is reported as `state:"queued"`. A re-send interlock refuses an identical
payload to the same pane within a window (so a duplicate `/compact` can't double-fire);
`--force` overrides it. Pre-flight output reports the configured proxy, machine resource
warnings, cached subscription warnings and matching knowledge entries. It is advisory,
is skipped with `--json`, and does not test proxy reachability.

`--oneshot` dispatches a one-shot, non-interactive worker through the agent's headless
mode (`claude -p … --output-format stream-json`, `codex exec --json`). The agent must
have an enabled headless capability; otherwise spawn refuses, with no interactive
fallback. The runner passes the goal as an argument to the agent, skipping interactive
paste and landing verification. Spawn returns without waiting for the worker to finish:
its `landed` result is the dispatch record, not a completion result.

The run still lives in a tmux pane (its JSON stream visible, its radar row present,
reap applicable). An error in the parsed outcome or a nonzero process exit records
failure; otherwise the runner records completion. Unrecognized output is ignored, so exit zero can record
completion even without a recognized result event. Digest uses the same session-record
and content-reader rules as other rows; `--oneshot` does not force `sense:"driver"`.
The worker is non-interactive: you can watch its pane but cannot take over mid-run.
`--headless` only suppresses the terminal tab; that spawn is still an interactive
session you can attach to and steer.

### `gtmux send`

**Antigravity quota recovery (HQ only).** When a fresh Gemini reading after an
`Individual quota reached` failure shows room in both the five-hour and weekly
windows, HQ can resume an idle tmux worker assigned to an open execution matter.
An 85% warning alone cannot start recovery. HQ checks for unfinished authorized
work, a pause, new instructions and other activity. To stop follow-up, pause the
matter or remove its execution association.

`gtmux send %N --agy-quota-check SID FAILURE_SEQ` checks the exact conversation
and the sequence of its latest quota failure without typing. HQ can confirm the
returned plan within 30 seconds using
`gtmux send %N --resume-agy-quota SID FAILURE_SEQ --authorized-unfinished PLAN`.
Only the recognized Gemini Carbon or Neon quota sheet with empty input and
`esc close` can receive Escape. The command checks the normal composer again
and sends one continuation. It cannot select an option or change the model.
`started` requires a new matching input and model step. A handoff blocks recovery in the old session even if its association remains open.
The sender records each boundary before writing. HQ gets an alert for an uncertain paste
(`paste-unknown`), a paste without submission (`pasted-not-submitted`), an uncertain Enter
(`submission-unknown`) or confirmed input awaiting work (`landed-work-pending`).
The existing slow tick follows the original attempt for up to five minutes without sending
more input. Preserve any draft and keep the alert open until work is verified.

`gtmux send <pane> <text>` uses the same land-verification by default (it returns as
soon as it confirms); `--no-verify` opts out, `--force` overrides the interlock, and
`--json` reports the text submission, including with `--no-verify`. The usual
`{delivered, state, judged_by, evidence}` fields remain. A failure exits nonzero
and can include a stable `code` and `submission`: `not-submitted` when submission
was ruled out, or `unknown` when it could not be confirmed. A draft can remain
after a hold before Enter. A successful `submitted` result reports that Enter
completed without a native receipt. It keeps `delivered: false`.

An option `gtmux send` does not have is refused and nothing is sent: a mistyped
`--body-file` used to arrive in the other agent's box as text. That holds for any word that
starts with `--`, wherever it sits among the text's words: `gtmux send %5 make --dry-run`
is refused. Put such text after a lone `--` (`gtmux send %5 -- make --dry-run`), or use
`--message-file`.

`--attach FILE` (repeatable, up to 30 MB each) hands a file to the agent by path, the
way the phone does: the file is copied into gtmux's uploads dir (pruned after 7 days or
200 MB) and its path is added after the message on a line of its own; `--json` lists the
copies as `attachments`. With an attachment the message may be empty (a screenshot on its
own). A message with a file is never typed into an agent that is asking you something: if the
radar shows the pane waiting, or a choice menu is on its screen, the send is refused
(`refused-waiting`). It asks again right before the paste and before every Enter, so a question
that appears mid-send gets no Enter and no retry; a pane it cannot read is refused too. A
plain `gtmux send` without a file still answers menus. The check narrows the window, it does
not close it: a question that pops up in the last instant before Enter can still receive it.
It also errs toward refusing. A question you have just answered still has its marker while
the approved tool runs, and the radar lets that through only once it has seen the pane change
or use CPU across two looks within 6 seconds. The menu bar app's polling usually provides the
first look; a send with nobody polling, or a tool that runs silently, is refused as waiting.
Try again a moment later. If the refusal came after the paste, the text may already be in the
agent's input box: look before sending it again.
The copy is named by its content, so the same file and message sent twice are the same
payload and the interlock refuses the second. The path means something on this Mac only.

```
gtmux send %5 --message-file note.txt --attach "Screen Shot.png"
```

**A send protects unsent drafts in known agent panes.** CLI, HQ, `--no-verify` and phone sends
check the live input box before pasting. The colour capture excludes dim suggestions.
A conflicting or unreadable draft gets one more read before refusal. The operator can
override this check with `--force`. A phone idempotency key never overrides the check.

| What the sender sees | Action |
|---|---|
| Plain shell or a terminal without a known agent composer | Use the normal terminal path |
| Copy mode | Exit and inspect the live composer |
| Input boundary still unreadable | Stop before pasting |
| Existing text, even a copy of the same message | Refuse to append |
| Recorded retry with the matching stable Codex folded paste | Retry Enter only |
| Text changed after paste | Leave the draft untouched |

Known composers require stable content before Enter. A successful key operation alone
leaves a phone task unconfirmed. Verification looks for a fresh matching receipt or new
history outside the composer. A pre-existing queue indicator cannot confirm acceptance.

A send that ends `failed` may be retried immediately: the interlock drops the record of
an attempt that never landed, so the retry is not answered with `refused-duplicate`. A
`queued` send keeps its record; the agent already took it. `--no-verify` and the mobile `POST /api/send` skip only the confirmation: every text
path pastes and then sends Enter as its own key, so an unverified send cannot split a
multi-line message either. `--key` remains a single keystroke. For anything longer than a
short line, use `--message-file <path|->`.

A plain terminal pane (no coding agent in the pane's process subtree, a bare shell such
as bash or zsh in the foreground) is typed into directly: text then Enter, no input-box
confirm and no re-send interlock. `--json` reports such a send as
`{"delivered":true,"state":"sent"}`. Anything not provably a plain shell (vim, ssh, an
agent the process scan missed) keeps the agent pipeline.

## `gtmux tasks`

`gtmux tasks [--json]` is the dispatch / needs-you ledger: every task you spawned with
its live status (undelivered / waiting / done / working / gone), needs-you first.
`--verbose` appends each entry's `disposition` text when one is recorded.

`undelivered` leads the list. The ledger records the delivery verdict, so an entry whose
goal never reached the agent reads `✗ undelivered` however idle its pane looks. A
`queued` delivery is not undelivered (the agent accepted it, behind the current turn). A
`gtmux send` that lands that same goal in that pane marks the entry delivered; an
unrelated line typed into the pane does not.

`gtmux tasks --pending` is the pending-decision standing view, what is on your plate:

```
▸ t1kx8p2m9dq3  hq %21                 08-09 14:32  ship v0.48.0 or hold for §4?
▸ t1kx9r4w0aa1  worker-b %8            08-09 09:11  which branch should the migration target?
```

The leading glyph is `▸` (an entry on this list is awaiting a decision). Ordering is
the oldest wait first, then pane, then id. The view reads the ledger only and prints an
absolute stamp, so two reads of an unchanged plate are byte-identical.

Entries go on and off the plate with `gtmux tasks --await <task_id>` and
`gtmux tasks --resolve <task_id> [disposition]` (the disposition records how it left:
`decided` / `withdrawn` / `escalated`; omitted, it just clears). Membership is the
`awaiting-commander` disposition, so any other disposition also takes an item off the
plate.

## `gtmux reap`

Resource closure failure stops worktree/branch cleanup. Any failed step retains the
task ledger for recovery. `--json` adds `resource_closed`; closed tmux resources do not
prove shared Codex backend exit or conversation deletion. Audit records carry task and
settlement, plus conversation/binding/locator IDs only with exact retained live evidence.

`gtmux reap <pane|task_id>` safely reclaims a finished dispatch. It runs a safety gate
first (the worktree must be clean and the branch merged) and only then closes a session
created by that dispatch, removes the worktree, and deletes the merged branch. When the
gate fails it reports exactly what blocks it and touches nothing (`--abandon` overrides,
`--keep-branch` keeps the branch). A step that fails is named with git's own reason
under `⚠ but these steps failed`, and the command exits non-zero.
`--snooze [--for <dur>]` silences a reap
suggestion for a dispatch you're keeping. When a tracked dispatch looks reclaimable, a
live HQ gets a `» gtmux·reap-suggest … │ gtmux reap <id>` wake. Reclaim is always
suggest → approve → execute, never automatic.

For a live pane with no dispatch record, `gtmux reap <pane>` closes only that pane, even
when another pane shares its window. It rechecks the pane's process and cwd before
closing; a missing or changed target fails. A linked worktree still uses the clean and
merged gate, and a second pane using that worktree blocks its removal. `--keep-branch`
keeps the branch, but does not widen the pane being closed.

A suggestion needs more than an idle pane. The ledger holds only what HQ dispatched, so a
session you drive yourself never enters it and goes on showing the one old task it was
spawned for; half an hour of quiet used to be enough, and gtmux once proposed reclaiming
two live flagship sessions in the same minute. A suggestion is now made only when the
record shows that every prompt that pane has received since the dispatch was put there by
gtmux itself. Where that cannot be shown, none is made: a withheld suggestion costs a pane
that lingers, an acted-on one costs a session's whole context.

</details>

<details>
<summary>Remote access and sharing</summary>

## `gtmux serve`

Run the local service used by the phone and browser, on port 8765 by default. Use `gtmux serve` on a reachable local network, or `gtmux tunnel` across networks. Pass `--name NAME` to override the host display name returned when pairing a phone. Run `gtmux serve --help` for bind, port and credential flags.

For local Go memory investigation, the opt-in foreground flag `--memory-diagnostics DIR` adds a private Unix socket for counters and bounded heap/allocs profiles. It is disabled by default and adds no phone/browser route. See [local memory diagnostics](memory-diagnostics.md) for private-directory requirements, collection and limits.

## `gtmux tunnel`

Standard uses a stable hosted address; `--backend self` uses Direct. `--service`
keeps the tunnel running across reboots, `--unservice` turns it off, and `--status`
shows the installed route.

For most users, open **Pair your phone → Standard → Restore connection**. There
is one action: gtmux keeps the current address when possible and creates a replacement
only after confirming the old tunnel is gone. If the address changes, the window shows
a new QR and asks you to scan it again. A network or proxy error does not cause a new
address to be created. The window rechecks the address after recovery; a running
connector alone is not reported as proof that your phone can connect.

The same recovery from a terminal is:

```sh
gtmux tunnel --backend cloudflare --service --recover
```

For an in-place repair that must never create a replacement, the maintenance option
remains `--service --force`:

```sh
gtmux tunnel --backend cloudflare --service --force
```

This reapplies ingress and repairs the proxied CNAME, refreshes the connector token,
and reloads the services while keeping the device ID, tunnel, hostname, and pairing
address. It requires an existing Standard registration and a control-plane version
that acknowledges repair. If the provider fails or an unrelated DNS record occupies
that hostname, the command fails before changing local service files.

`--force` does not repair a blocked Cloudflare edge connection. For repeated TLS
handshake failures, check the firewall and proxy route; a proxy node that cannot carry
Cloudflare Tunnel traffic can leave the address unreachable despite valid DNS.

## `gtmux attach`: work in a remote session from another machine's terminal

Where `focus` jumps to a local tab, `attach` opens a remote pane in your current terminal
(Ghostty / iTerm2 / Terminal) as a raw, interactive passthrough: the local terminal
becomes the remote tmux session, over the same `gtmux serve` surface (a WebSocket,
`GET /api/attach`). It is for the owner and the owner's paired devices.

```sh
# owner — full access with the serve token:
gtmux attach http://<mac>:8765 --token <serve-token> %12

gtmux attach <target>            # omit the pane: auto-attach the only one, else pick
gtmux attach <target> --read-only  # watch only, never send input
gtmux attach <target> --predict    # experimental: hide round-trip lag while typing
```

A share link cannot open a terminal: the serve refuses it with that reason. The bridge
attaches a tmux client to the pane's whole session, which would show the link's holder
panes the host never shared, and let a link that may type drive tmux into any session on
the Mac. A share link opens in a browser, where it reaches exactly the panes the host
allowed. A share code given with `--code` is refused the same way, before it is spent, and
nothing is kept for the host.

`--predict` (experimental, off by default) is predictive local echo, the mosh idea
adapted to the WebSocket bridge. Over a slow link every keystroke otherwise waits a full
round-trip to echo (about 340 ms on a cross-continent tunnel). With `--predict`, your own
printable typing and backspaces appear immediately, underlined to mark them unconfirmed,
and are erased the instant authoritative output arrives; the server screen always wins.
The real keystroke is forwarded to the pane unchanged. Nothing is drawn on a fast/LAN
link, nothing inside a full-screen TUI (the server tells the client when the pane is on
the alternate screen), and any state-changing key (Enter, ESC, arrows, Ctrl-C, Tab)
ends the prediction epoch. The client learns the cursor from the server; see
`docs/design/mosh-predictive-echo-research.md`.

- `<target>` is a host plus `--token` (yours, or a paired device's: full access), a host
  this terminal already paired with, or a `…/#c=<code>` pair link from `gtmux pair`, which
  pairs this terminal as one of your devices. A share link (`…#code=`), or its code given
  with `--code`, is refused, as above.
- `%N` (optional) is the tmux pane id to attach; it selects the session that pane is in.
  Omit it and gtmux picks from the radar's rows that have a pane (agents in tmux, plus any
  plain pane you watch; native sessions have none): with exactly one it attaches at once;
  with more, on a TTY, it shows a numbered menu with one row per pane, so two agents in one
  session are two rows (session · agent · status · task; Enter takes the first row, `q`
  cancels). Piped or scripted (stdin not a TTY), it prints the list and exits 2. With none,
  it reports `no attachable sessions`.
- Detach with tmux's own `<prefix> d`, or `Ctrl-]` (the local escape hatch).
- Scope is enforced server-side; `--read-only` is a convenience, not the security
  boundary. See `docs/design/remote-attach-research.md` for the design and trade-offs.

> Needs the host reachable: on the LAN directly, or through `gtmux tunnel` when your
> network allows its address (the WebSocket rides the same tunnel as the radar). Guest links are set up
> in the menu bar (per-pane 👁 See / ⌨️ Type + New link) or with `gtmux share`.

## `gtmux pair`: enroll your own devices (full control)

```
gtmux pair                  # mint ONE one-time code, printed three ways:
                            #   phone QR · browser https://…/#c=<code> · a one-line
                            #   `gtmux attach '<url>/#c=<code>'` for another terminal
gtmux pair list             # your paired devices (guests live under `gtmux share`)
gtmux pair revoke <id>      # cut one device off, effective immediately
```

Pair is the owner track of the pair/share model: the enrolled device is you, with full
view and input on every session. All three media redeem the same short-lived code
(5 min, single use) into the same revocable roster. The terminal medium persists its
token in `~/.config/gtmux/remotes.json` (0600), so afterwards a bare
`gtmux attach <host>` just works; `pair revoke` invalidates it instantly. The link
carries the tunnel URL when `gtmux tunnel` is up, else a LAN address. `gtmux devices`
remains as an alias of the roster.

## `gtmux devices`

Manage paired devices enrolled against the local `gtmux serve` instance (same roster as `gtmux pair list` / `gtmux pair revoke`):

```sh
gtmux devices [--port N]                         # list paired devices
gtmux devices revoke <id> [--port N]             # revoke one device immediately
gtmux devices --push [--port N]                  # annotate roster with push tokens (✓ env·kinds)
gtmux devices --forget-push <id|orphans|all>     # drop push tokens (host-only)
```

### Push tokens (`--push` / `--forget-push`)

Push tokens are bound to the enrolled device that registered them, so
`gtmux devices revoke <id>` already stops that device's notifications. A token registered
with this Mac's own token is marked as such and is sent to, though it has no device. Two
kinds are kept but **paused**, with nothing sent to them:

- a token bound to a device that is no longer paired; clear it with
  `--forget-push <that id>`;
- an unattributed token, with no device and not registered with this Mac's own token.
  These are registrations from before tokens were bound to devices, and some may have
  been a guest's. Clear them with `--forget-push orphans`.

If a paused token is your phone, it resumes once gtmux on the phone registers again with
access this Mac still accepts: with notifications on for the app and for this Mac, opening
gtmux or bringing it to the front does it while this Mac is reachable. A phone whose
device was revoked has to be paired again first; reopening the app does not bring it back. `--push` shows all of this. `orphans` never removes
this Mac's own tokens; `all` removes every token. Host-only (the local master token); a
remote device or guest is refused.

## `gtmux remotes`

Manage remote gtmux servers paired with this machine (`~/.config/gtmux/remotes.json`, `0600`).
The saved list is shared across the CLI (`gtmux attach`), Web workspace, and macOS menu-bar
Switch Server menu.

```sh
gtmux remotes [list] [--json]                                     # list paired remote servers
gtmux remotes add <pair-link|url> [--code C] [--name N] [--json]  # pair and save a server (or pass --token)
gtmux remotes rename <id|url> <name>                              # rename a saved remote server
gtmux remotes remove <id|url>                                     # remove a saved remote server
```

Guest share links (`…#code=`) are refused by `gtmux remotes add`; use an owner pairing link
from `gtmux pair` or a server URL with `--code` or `--token`.

## `gtmux share`: scoped, revocable access for a collaborator

```
gtmux share new --label Alice --view %1,%2 --type %1 --expires 24h
gtmux share set a1b2c3d4 --type %2            # edit ONE link (omitted flags untouched)
gtmux share link a1b2c3d4 [--json]            # re-show an existing link, both ways (+ QR)
gtmux share on|off                            # consent master switch for ALL guest typing
gtmux share status [--json]                   # per-link scope summaries
gtmux share revoke a1b2c3d4
```

Share is the collaborator track of the pair/share model: a guest link with least
privilege. Each link carries its own scope: which panes the guest may see (`--view`) and
type into (`--type` ⊆ view), plus an optional expiry (`--expires 45m|24h|7d`, default
never; expired links fail auth like revoked ones). Typing additionally needs the host
consent (`share on`, default off). Everything is enforced server-side; the web page and
app only mirror it.

A link minted without `--view/--type` copies the current global lists (the template).
The legacy global forms (`share add/remove`, `share view add/remove/clear`) still work
but fan out to every existing link; per-link tailoring uses `share set`. `status --json`
carries each guest's `view_panes`/`panes`/`expires_at` and never a bare token, plus who
has used the link: `last_seen`, `platform` (`Chrome 141 · macOS`), `last_ip`, all absent
until someone has. `gtmux share link <id>` (or the menu-bar row's copy button) re-hands an
existing link at any time, full-scope callers only.

### What a share link is, and what happens on each end

A share link is one collaborator's access to this Mac: the panes they may watch, the
shorter list they may type into, and an optional expiry. Each link carries its own access,
so you can hand out three and revoke one.

The link ends in a short code, and that code is the link:

```
https://tunnel.example.dev/p35047#code=4F7K-Q9X2
```

Send it and they click it. Where nothing can be pasted, at a TV browser or a locked-down
machine or over the phone, read them the two halves instead:

```
https://tunnel.example.dev/p35047
4F7K-Q9X2
```

Both reach the same place. The code lasts exactly as long as the link does, so there is
one thing to keep track of and one thing to revoke. Guessing it is bounded at the door:
too many wrong codes and the door stops answering for a minute.

In a browser, they open the link, or open the address and type the code into the box on
the entry page. The browser keeps the access from then on, so coming back tomorrow just
works. They see the panes on the view list, and can type into the shorter list while your
consent switch is on (`gtmux share on`). Owner settings and HQ APIs are closed to them,
but typing in an allowed pane can control its shell or agent with that program's
permissions; the pane list is not a system-permission sandbox.

A terminal cannot: `gtmux attach <link>`, or `gtmux attach <host> --code 4F7K-Q9X2` when
the link was read out, is refused, because a terminal would reach the whole tmux session,
not only these panes. Send them the link to open in a browser.

`gtmux share revoke <id>` cuts both ends at once: the browser falls back to its entry page
on its next request, and a token an older gtmux saved for the link stops working too. An expiry does the same
on its own schedule. Your other links keep working.

A browser can lose what it kept, through cleared data, a private window, another browser,
or Safari's rule that clears storage for a site nobody has visited in a week. They reopen
the link and they are back in, with nothing needed from you. A terminal keeps its token in
`~/.config/gtmux/remotes.json`, which stays until you revoke the link or they delete the
file.

Links handed out before codes existed still work. They carry the long token in place of a
code, and open the same access.

</details>

<details>
<summary>Setup and configuration</summary>

## Installation and update commands

| Command | Purpose |
|---|---|
| `gtmux doctor [--fix [--yes] \| --bundle \| --storage-layout \| --prune-profile-locks]` | check this host and review available repairs |
| `gtmux install [hooks\|app\|all\|skill\|status\|cloudflared]` | install agent hooks or the menu-bar app |
| `gtmux uninstall [hooks\|app\|all\|skill]` | take back out what gtmux installed |
| `gtmux update [--check]` | update gtmux, the CLI and the menu-bar app |
| `gtmux app` | open the menu-bar app |

`gtmux install cloudflared [--yes]` maintains the optional Standard client. Normal updates also check an existing client; `--cli-only` skips it. Dependency or running-connector verification failure returns 1 without undoing installed components. See [security updates](install.md#standard-tunnel-security-updates).

`gtmux update` installs release assets using local code and never executes a downloaded
installer script. Defaults first authenticate a signed release manifest from the owned
download origins; CLI and app bytes must match its SHA256 and size. Invalid metadata
stops. Network-unavailable metadata falls back to GitHub-only CLI checksums and direct
GitHub app transport. Official mirror requests do not follow redirects. Use `--cli-only`
to skip the app. See [release hosting](release-hosting.md) for sources and trust limits.

Updates compare CLI and app versions separately and leave newer or unknown installed
versions untouched. A development/prerelease build is not replaced by the same stable
numeric version. `--check --json` keeps `{current,latest,update}` and adds
`cli_update`, `app_update`, `source` and optional `warning`. A jsdelivr result is a
cached candidate and may lag GitHub; a negative cached check does not confirm the
latest release. `GTMUX_VERSION=vX.Y.Z` retains explicit reinstall/downgrade behavior.

The verified CLI is installed before the optional app. Exit 3 means the app step is
incomplete: output states whether the CLI and app were installed, or app activation
failed. Successful components keep their release notes and CLI post-update check.
Retry `gtmux update` for an older app, `gtmux install app` if absent, or `gtmux app`
from a desktop session if activation failed; the menu bar shows **Update incomplete**.
Exit 1 still signals a required installation failure, and 0 means selected steps completed.

After a successful CLI update, the newly installed executable runs a read-only
`doctor --no-prompt --progress` check (90-second limit). Findings do not turn a
successful installation into a failed update. Menu-bar updates hand this initial
check to the relaunched app, once per version; it keeps the last valid report.
Open **Environment check** from Preferences → Diagnostics to
review results or retry. **Review repairs…** opens `doctor --fix` in a terminal,
where each action is explained and confirmed. Opening or returning to the report
window automatically runs a fresh read-only check, including immediately after
repairs. The first menu opening after launching repairs also refreshes its summary.
Concurrent checks are combined; opening the terminal alone never clears findings.

## `gtmux storage`

Run `gtmux storage status --json` for file counts, logical and allocated sizes, files at least 30 days old and archive bytes grouped by month. A month describes the records it contains, not when disk usage grew. `gtmux storage verify` checks the workspace snapshot, JSONL structure and gzip integrity and counts exact repeated rows per shard. Both commands are read-only.

Preview `gtmux storage cleanup --dry-run` before running `gtmux storage cleanup`. This also runs during periodic housekeeping. Only old, unlocked, single-link private profile write temporaries at least seven days old qualify. Profiles, notes, uploads, duplicates and project files stay in place.

Upgrade all readers and writers first and back up the data. `gtmux storage compact` compresses past UTC months in HQ and Relay. Late records remain in a plain tail alongside the gzip file. The manifest names the logical month. Add `--pack-history` to opt into workspace schema 4 with completed conversations older than 30 days compressed inside the snapshot. Active and unsettled messages stay hot. Reads still load the full history. Each shard is committed separately. If interrupted, verify and rerun with the same version. **Before downgrading**, run `gtmux storage expand` and verify again. Older releases cannot read the packed snapshot and may miss compressed Relay records.

## `gtmux doctor`

`gtmux doctor --progress` also shows progress in piped output; `--bundle` collects diagnostics. See [installation](install.md) for setup.

The knowledge queue count matches `gtmux capture --list --json`: processed observations remain in history but no longer count as pending. If the queue cannot be read, doctor reports it as unavailable.

`doctor --json` returns schema 1, CLI version, `checked_at` (Unix seconds), grouped
rows (`status`, `label`, `value`, `note`, optional `description`) and counts.
`description` explains what a known check measures; `note` retains its technical
details. JSON labels are human-readable and are not stable machine identifiers. Status is `ok`, `recommended`,
`blocking` or `info`; exit 1 still contains a complete report when blocking items
exist. `--json` and `--no-prompt` reject repair/bundle flags. `doctor --fix --terminal`
opens the interactive fixer and cannot be combined with `--yes`; opening it is not
confirmation that repairs succeeded.

The Storage section counts empty legacy participant profile locks. After all old
hook writers have been upgraded or stopped and in-flight legacy hooks have exited,
run `gtmux doctor --prune-profile-locks` in a terminal and confirm. The command
keeps profile snapshots and current shard locks and reports any old lock still held.

Check completion is separate from the four result classes:

| Status | Meaning |
| --- | --- |
| `ok` | The checked prerequisite is satisfied. |
| `recommended` | Configuration or maintenance can be improved; some features may be limited. |
| `blocking` | The condition affects the corresponding feature; the health exit code is 1. |
| `info` | Optional or unverified state for reference; excluded from findings. |

A completed check explicitly says **Check complete** even when recommendations
remain. Running it again reads the current conditions and does not repair them.
The terminal report ends with all blocking and recommended findings, blocking
first, including their group, current value and existing guidance. The fix pass
uses the same list for remaining findings; a recommendation is not itself a
failed repair. Some items need a separate action rather than `doctor --fix`.

When Doctor cannot verify a Codex conversation link, it shows `gtmux focus %N` to
find the affected terminal. Save any draft and wait for the current turn to finish
before exiting the client. Resume the original conversation with its original
launcher and Codex home. For a standard launch, use `gtmux codex -- resume` in the
same pane. Doctor leaves the conversation and its saved references intact.
The Mac summary shows complete guidance and specific actions (open HQ or copy the
error-log command), instead of linking back to the same check. It never runs copied
commands automatically.

Save checks distinguish the last changed layout from the last successful fallback
save. Resurrect may keep an identical layout unchanged. Only recent server-scoped,
matching save receipts can confirm execution; missing or invalid snapshots still
need attention. An old snapshot without that evidence means saving is unconfirmed,
not necessarily stopped. Managed Codex frontends verify their current thread automatically;
nearby newer history cannot contradict that direct evidence. Legacy attachments without
independent proof are informational, with no repair or automatic rebind based on recency.

The Mac report header and footer link directly to **Findings**.
The information button explains the four result classes.

Expanded check rows show the result once, with distinct technical guidance below.
Long results expand in full; identical summary text is not repeated in details.

### Data directory layout

Run `gtmux doctor --storage-layout` to see the current location and grouped target of each known store. Doctor reports HQ wake entries by stage, input archive health and expired cache stages that it can clear.

The HQ wake delivery row in `gtmux doctor` counts queued, claimed, refused and retained, unknown, awaiting proof, and unrecognized entries. Check delivery evidence by batch for unknown outcomes. If distinct claimed and retained files share a wake slot, keep both. The inventory uses filesystem metadata and preserves the records.

Start with `gtmux doctor`. If existing data can move, the report explains when to proceed. An up-to-date layout reports “organized by purpose.” Conflicting copies, older clients and an existing independent input-store generation receive their own diagnostics.

After reboot, before restoring tmux, run `gtmux doctor --fix` in a standalone terminal. Quit the menu bar if it is running. After confirmation, Doctor pauses recognized services, moves the data, verifies the layout and restores the services. Use the same command to continue interrupted maintenance. Historical attachment links continue to open. For a downgrade, use the current CLI’s `gtmux doctor --flatten-storage` in the same offline window and verify the result before launching older clients. [Storage by purpose](design/state-storage-lifecycle.md#storage-by-purpose)

## `gtmux awake`: keep working with the lid closed

```
gtmux awake on       # asks for your admin password once, then verifies it took effect
gtmux awake          # awake = on (clamshell) · up 2h13m · power battery 74%
gtmux awake off      # asks the guard to restore sleep; normally no password
```

Closing a MacBook's lid sleeps the system, which drops the tunnel and freezes every agent
mid-turn. `gtmux awake on` keeps the Mac awake with the lid shut (`gtmux server-mode`,
the old name, still works). Enabling requires administrator authorization at the Mac: in a
local interactive terminal it uses `sudo` (supporting native macOS Touch ID when
`pam_tid.so` is enabled in `/etc/pam.d/sudo_local`), while the menu-bar app uses macOS's
standard AppleScript password prompt and SSH sessions remain refused.
Keep `gtmux serve` running: its heartbeat tells the guard there is still something to
serve. Finishing an agent's task does not end server mode.

Normal `off` writes an unprivileged request for the guard and waits up to eight seconds
for sleep to be restored. It can report that the request is still pending. If the guard
is missing, the CLI instead asks for administrator authorization to restore sleep, and
reports a failure unless the kernel then reads sleep as enabled. When the kernel's sleep
setting cannot be read at all, the state is `unknown`: gtmux claims neither on nor off,
keeps its record and the request, and does not report a lapse.

A small root-owned guard is installed in the same authorization. Its only power is to
give sleep back. These conditions trigger a restore attempt:

| trigger | what it means |
|---|---|
| you turn it off | an unprivileged marker wakes the guard through launchd's path watcher |
| charge reaches 20% on battery | the guard checks every 30 seconds; the serve process requests a desktop warning at 30% |
| the serve heartbeat stops | a heartbeat older than 120 seconds triggers restoration after the boot grace period |
| a reboot with nobody logging in | a five-minute boot grace lets the per-user service resume after login |

The guard removes itself only after reading back that sleep is enabled. If restoration
fails or cannot be confirmed, it keeps the request and retries on a later run. When the
guard ends server mode for any reason other than your own `gtmux awake off` on this Mac
(the menu bar's switch included), `gtmux serve` notices on its next slow tick and posts
one notification naming the reason, with the time if it noticed late. Your own off is
recognised by time: a stand-down the guard completes within ten minutes of it. A restore
that takes longer than that may still be announced. (Right after an update, an end older
than an hour from before gtmux tracked them is not announced.) That
and the 30% warning are best effort: they need the menu-bar app running with
notifications enabled. The
[paired-phone warning and exit notifications](../openspec/specs/server-mode/spec.md)
remain requirements; server mode does not yet send those phone pushes.

**There is no timer-based expiry.** It stays on until you turn it off or a guardrail
ends it. While on, the menu-bar icon carries a slowly pulsing red dot.

Battery is a supported case: carrying a closed laptop between rooms keeps working. What
ends it is remaining charge, not losing the adapter.

The status command reports a `disablesleep` without gtmux's ownership stamp, supplies
the manual undo command, and leaves it alone. `gtmux doctor` surfaces the same finding,
and stays silent on machines that have never touched the setting.

Where the state is read from:

| source | use it? |
|---|---|
| `pmset -g` / `-g custom` / `-g live` | ❌ never reports `disablesleep`, in either state |
| the power-management plist | ⚠️ lags a write; answers "would it survive a reboot" |
| `ioreg -r -c IOPMrootDomain` → `SleepDisabled` | ✅ the live, unprivileged truth |

`gtmux awake --json` reports both readings plus `owned_by_gtmux`, `guard`, and a
`platform` verdict. On a macOS the project has not verified, `on` says so; where the
mechanism is absent it refuses before asking for a password. `guard.healthy` means
both guard files exist; it does not confirm that launchd is running the guard.

Two boundaries:

- `gtmux serve` is a per-user LaunchAgent, so after a reboot it starts only once someone
  logs in. On a FileVault Mac with nobody there the heartbeat never resumes and sleep is
  restored, so server mode does not survive an unattended reboot. gtmux will not "fix"
  that by touching FileVault or auto-login.
- The underlying setting is undocumented by Apple. The [recorded physical check](design/server-mode-research.md)
  used an M4 Pro on macOS 26.5.2. The user has also confirmed operation on macOS 27.2.
  The CLI's `platform.verified` baseline includes macOS 26.x and 27.2.x; it is not
  evidence that every model or patch configuration was independently tested.
  Runtime checks refuse `on` if the setting or its readback is unavailable.

The phone UI shows this state but offers no switch. The owner-only
[`POST /api/awake`](../api/contract.md#post-apiawake--turn-it-off-write-owner-only-one-direction)
can request that server mode turn off without a password; its success response confirms the
request, not restored sleep. Enabling again requires authorization at the Mac.

## `gtmux whatsnew`: what changed for you

```sh
gtmux whatsnew                 # everything newer than the version you're running
gtmux whatsnew --since v0.36.0 # from a specific version
gtmux whatsnew --all           # notes within the latest 30 releases returned by the API
gtmux whatsnew --all --until v1.0.114 --json # bilingual notes up to an installed version
```

Per release, the lines written for users. `gtmux update` prints the first few of these
after installing; this shows the full notes in range within the latest 30 releases
returned by the release API. It does not page through older releases. The source is a `user:` block in the release's
tag message, which goreleaser copies into the release body. An optional `user-zh:` twin
carries the same notes in Chinese:

After a successful update, the CLI also reminds you to run `gtmux doctor` to check
this Mac's setup. `gtmux update --check` only checks for a release and does not
run doctor.

```
git tag -a v0.40.0 -m "v0.40.0 — …

user:
- spawn --title now names the session
- restore returns you to the window you were on

user-zh:
- spawn --title 现在会命名会话
- restore 会把你带回原来的窗口
"
```

Both `gtmux update` and `gtmux whatsnew` print the block matching your language
(`GTMUX_LANG`): zh prefers `user-zh:`, en prefers `user:`, and either falls back to the
other when a tag carries only one. The blocks may appear in either order; each ends at a
blank line, a heading, or the other block's marker. A release with neither a `user:` nor a `user-zh:` block
contributes nothing.

`--until` is an inclusive upper bound. Without it the text command still includes
newer published versions. `--json` returns schema 1: `since`, `until`, `limit` (30),
`published_through`, `oldest_available`, and `entries` (`version`, `en`, `zh`).
Entries are newest first; JSON includes only stable releases and authored user
notes, with empty arrays for missing languages. Network failure returns a nonzero
exit code, not an empty success report.

On the first menu opening after an upgrade, the menu-bar app shows **What's new**
once, including the versions
you skipped within the latest 30 releases. The newest section opens; older sections
stay folded. Reopen it from **⚙ → What's new…** or **Preferences → Software update**.
First installation is quiet. Closing a successfully loaded window acknowledges the
installed version; failed reads keep it unread and offer Retry. Notes are cached
locally and follow the app's language, falling back to the other language if needed.
Only changes up to the installed app version are shown. If the skipped versions
exceed the available history, the window says so and links to the release archive.

## `gtmux config`: the few settings that are not per-run flags

```
gtmux config agent-proxy [<url>|off]   # proxy applied when gtmux LAUNCHES an agent
gtmux config tab-alert   [on|off]      # mark the terminal TAB of a session that needs you
gtmux config lang        [en|zh|auto]  # machine-level output language (auto = system locale)
gtmux config debug       [on|off|<cats>]  # extra diagnostic detail for all or named components
gtmux config snapshots   [on|off] [--keep N] [--max-mb M] [--interval-minutes M]  # automatic HQ recovery points
```

Each prints its current value when called with no argument.

### `lang`: one language for every gtmux process

A launchd-started `gtmux serve` and a hook subprocess have no `GTMUX_LANG` and none of
your shell's locale, so without a machine-level choice the wake suffixes and desktop
notifications they emit could disagree with the language your own terminal shows.
`gtmux config lang zh` makes the choice once for all of them; `auto` follows the system
locale. Per-process `GTMUX_LANG` and per-invocation `--lang` still override.

### `tab-alert`: find the right tab without opening nine of them

`tab-alert on` puts a `●` in front of the tab title of any session that has an agent
waiting.

- Only `waiting` marks; `working` and `idle` never do.
- tmux renders the title and the terminal just displays it, so this works on Ghostty,
  iTerm2, Warp, Apple Terminal alike. It is a glyph, since a coloured tab is a
  per-terminal capability.
- Your title format is kept. Enabling reads your `set-titles-string`, stores it, and
  prepends only its own field; `off` restores exactly what it found. If you have edited
  the format since, `off` refuses to overwrite your edit; delete the leading
  `#{@gtmux_alert}` yourself in that case.
- Driven by the agents' own hook events: a waiting marker lands the instant the agent
  reports it, and the serve tick reconciles as a backstop. HQ is not in this loop.
- Also switchable in the menu-bar app's Preferences → Notifications.

### `debug`: record more while chasing something

```sh
gtmux config debug            # what is being recorded now
gtmux config debug on         # every part of gtmux writes debug entries
gtmux config debug serve,hook # just these
gtmux config debug off        # back to the ordinary entries
```

It lives in `config.json` rather than in a shell variable because the processes worth
turning up are the ones no shell reaches: the launchd serve, the tunnel client, the hook.
CLI processes pick it up when they next start. The menu-bar app refreshes its own switch
when you change it or it reads log stats. `gtmux logs --stats` says whether it is on, and the
menu bar's **Debug logging** is the same setting.

### `hqWake`: tuning HQ's wake channel

Hand-edited keys under `"hqWake"` in `~/.config/gtmux/config.json` (all optional; an
absent or invalid key keeps its default). What each one governs is explained where the
behavior lives: [the wake channel](#the-wake-channel-how-hq-learns-things),
[the watermark](#the-watermark-why-nothing-goes-missing), and
[self-rotation](#self-rotation-when-hqs-own-session-is-the-problem):

| key | default | governs |
| --- | --- | --- |
| `done` | `"unattended"` | done-wake mode: `unattended` \| `always` \| `tick` |
| `paneMinGapSec` | 120 | per-pane merge window for `done` wakes (seconds) |
| `tickMinutes` | 10 | summary-tick minimum interval |
| `tickBurst` | 5 | outcome count that fires the tick early |
| `unreadDebounceSec` | 120 | how long unconsumed events must stand before an `unread` knock |
| `unreadRepeatSec` | 300 | `unread` re-knock interval while the watermark stays put |
| `selfRotateCtx` | 0.75 | context-fraction breach line (0 disables) |
| `selfRotateHours` | 12 | session-age breach line (0 disables) |
| `selfRotateTurns` | 300 | hq-turn-count breach line (0 disables) |
| `selfRotateRepeatSec` | 1800 | re-knock pacing while the breach stands |
| `selfRotateFloorSec` | 43200 | longest an unchanged breach may stay silent |
| `selfRotateCheckSec` | 300 | how often the self-rotate sensor evaluates |
| `mineIntervalHours` | 24 | automatic daily transcript-mining interval in hours (0 disables) |

### `hqSchedule`: quiet hours and briefing slots

Optional keys under `"hqSchedule"` in `~/.config/gtmux/config.json` (all `HH:MM` local 24h
clock; overnight spans such as `"23:00"`–`"08:30"` are supported):

| key | default | governs |
| --- | --- | --- |
| `quietStart` | `""` | start of machine-enforced quiet window (`SurfaceCritical` threshold) |
| `quietEnd` | `""` | end of machine-enforced quiet window |
| `morningBrief` | `""` | daily morning `horizon·brief` slot (zero-change gated; skipped in quiet hours) |
| `eodBrief` | `""` | daily end-of-day `horizon·brief` slot (zero-change gated; skipped in quiet hours) |
| `weekendQuiet` | `false` | enforce quiet threshold all day on Saturday and Sunday |

### `hqProactive`: off-pane Git and PR/CI probes

Optional keys under `"hqProactive"` in `~/.config/gtmux/config.json`:

| key | default | governs |
| --- | --- | --- |
| `gitWatch` | `true` | read-only local Git hygiene & cross-pane same-branch conflict probe |
| `gitIntervalMinutes` | 20 | minimum minutes between local Git hygiene scans |
| `gitUnpushedHours` | 24 | age threshold (hours) before flagging unpushed commits |
| `prWatch` | `false` | opt-in cached `gh` PR/CI probe (requires authenticated `gh`) |
| `prIntervalMinutes` | 30 | minimum minutes between cached PR/CI scans |

## tmux integration

gtmux is just a CLI; bind whatever keys you like in `tmux.conf`. Suggested:

```tmux
set -g set-titles on
set -g set-titles-string '#S — #W'
bind g run-shell -b "gtmux overview --popup"
bind a display-popup -E -w 80% -h 60% "gtmux agents --watch --popup"
bind J run-shell "gtmux focus --last"
```

<a id="gtmux-status-the-fleet-in-your-tmux-status-bar"></a>

### `gtmux status`: agent state in your tmux status bar

```tmux
set -g status-right '#(gtmux status)'
```

One short, colored run of counts (`●2 ✓14`) for the tmux status line, so the bar you
already have says who needs you without you asking. `--plain` drops the tmux color
escapes for any other status bar (or a shell prompt) that wants the same numbers.

### Put the pane ids in your tab titles (optional)

gtmux names a pane by its tmux id (`%23`) on every surface, and `gtmux focus %23` takes
that id directly. Two lines make the id visible on the other side too, so a row in the
app and a tab in your terminal name the same thing:

```tmux
set -g automatic-rename-format '#{b:pane_current_path} #{P:#{pane_id} }'
set-hook -g pane-exited 'set-window-option automatic-rename off ; set-window-option automatic-rename on'
```

The window name then lists every pane in that window (`gtmux %23 %24`), and since
`set-titles-string` is `#S — #W` the tab inherits it. The title format is unchanged, so
`focus`'s tab matching is untouched.

- `#{P:…}` iterates the window's panes, so the name does not follow focus (why is in
  [TROUBLESHOOTING](TROUBLESHOOTING.md#pane-ids-in-tab-titles)).
- The hook is required: adding a pane re-evaluates the name immediately, closing one does
  not.
- Inside a split window, if you want each pane to wear its id on screen as well:

  ```tmux
  set -g pane-border-status top
  set -g pane-border-format ' #{pane_id} #{pane_current_command} '
  ```

  `doctor` does not suggest this one: `pane-border-status` is `off` by default, and
  turning it on costs a permanent screen row per pane in every split.
- `gtmux doctor` reports this row and `--fix` offers it. If you already have your own
  `automatic-rename-format`, even one that shows the foreground command, `--fix` appends
  the ids to it; only tmux's own default is replaced. gtmux does not rename your
  windows: `rename-window` would turn `automatic-rename` off for that window and
  overwrite your format for good.

### Make a printed link clickable (optional)

A program prints a hyperlink as an OSC 8 escape, and tmux forwards it only to a terminal
that claims the capability. No terminal claims it by default, so the link renders as
plain text.

```tmux
set -as terminal-features ',*:hyperlinks'
```

- Needs tmux 3.4+ (`terminal-features` exists from 3.2, the `hyperlinks` feature from
  3.4); on an older tmux the line is a startup error, so `doctor` does not offer it
  below that.
- Only output printed after it takes effect carries a link.
- Ghostty and iTerm2 both handle OSC 8. If a link still does not respond, the next
  suspect is the terminal's own click modifier (some need ⌘ or ⌥ + click).

### Give a plain pane a title worth reading (optional)

An agent writes its own pane title (an agent row reads `整理这周的发布清单和回归结果`);
a shell writes nothing, so gtmux falls back to the command name and every plain row reads
`bash`. Two shell hooks fix it: the title becomes the command while it runs, and the
directory at the prompt.

```bash
# bash — in the file your LOGIN shell reads (see below)
if [ -n "$TMUX" ]; then
  trap 'printf "\033]2;%s\007" "$BASH_COMMAND"' DEBUG
  PROMPT_COMMAND='printf "\033]2;%s\007" "${PWD##*/}"'"${PROMPT_COMMAND:+;$PROMPT_COMMAND}"
fi
```

```zsh
# zsh — ~/.zshrc
if [ -n "$TMUX" ]; then
  autoload -Uz add-zsh-hook
  gtmux_pane_title_preexec() { print -rn -- $'\e]2;'"$1"$'\a' }
  gtmux_pane_title_precmd()  { print -rn -- $'\e]2;'"${PWD:t}"$'\a' }
  add-zsh-hook preexec gtmux_pane_title_preexec
  add-zsh-hook precmd  gtmux_pane_title_precmd
fi
```

- A tmux pane runs a login shell, and a login bash reads `.bash_profile` /
  `.bash_login` / `.profile` (the first that exists) and never `.bashrc`, so the bash
  version goes in one of those. `doctor --fix` picks the file your shell actually reads,
  and only ever appends to one that already exists (creating `.bash_profile` where you
  keep `.profile` would shadow it).
- Use `add-zsh-hook`; defining a bare `preexec()` replaces whatever you (or oh-my-zsh)
  already had.
- Both are gated on `$TMUX`: outside tmux this would fight your terminal's own tab
  title, which gtmux matches on to jump.
- `gtmux doctor` counts how many plain panes have a title that says anything, whatever
  hook produced it. New shells only; panes already open keep their titles.

## Notification hook

`‖ waiting`, `latest`, and click-to-jump notifications rely on a hook writing state
files under `~/.local/share/gtmux/`. gtmux ships that hook built in:

```sh
gtmux install                       # asks: hooks | app | all
gtmux install hooks                 # Claude, one-time setup (macOS)
gtmux install hooks --agent codex    # or cursor|gemini|copilot|kiro|opencode|kimi|agy|dsh
gtmux install hooks --agent auto     # detect installed supported agent CLIs
gtmux install refresh-owned --agent dsh  # refresh an existing owned bridge only (JSON receipt)
gtmux install status --json
gtmux install skill --dry-run
gtmux uninstall --dry-run
gtmux uninstall [hooks|app|all|skill]     # reverse it (asks when no target)
```

For `install hooks`, the default is Claude. `--agent auto` selects supported CLIs found in PATH or known install locations and skips agents whose settings disable hooks. Retained homes, histories and hook files alone do not select an agent. Explicit `--agent <key>` can still prepare its configuration before installation.
The DSH Cordis plugin is bundled; no npm package is needed. Doctor can install/repair its modules, component manifest, owned dst profile block and Web launch overlay, and prints the next `dsh web --patch …` command without claiming the running process loaded it. See the [DSH guide](guides/deepseek-harness.md).

`gtmux install hooks` registers `gtmux hook` in `~/.claude/settings.json` for turn,
permission, session, compaction and tool events (idempotent; preserves other hooks and
backs the file up). `gtmux hook` is the producer (Claude Code runs it, you don't).
Notification payloads distinguish permission requests from idle prompts; a missing
notification type uses the legacy path. The hook also reads prompt/reply content for
the event journal and supported conversation state.

Other agents: `--agent codex|cursor|gemini|copilot|kiro|opencode|kimi|agy` wires that
agent's own hooks file instead. Codex uses its additive hooks system (`~/.codex/hooks.json`
+ `features.hooks`), so it coexists with any existing `notify` (e.g. computer-use)
instead of replacing it. opencode has no command-hook file, so gtmux installs a small JS
plugin (`~/.config/opencode/plugins/gtmux.js`) that forwards its events. Kimi Code keeps
its hooks as `[[hooks]]` entries inside your own `~/.kimi-code/config.toml`, so gtmux
appends one marked block at the end of that file and leaves everything else byte for
byte; uninstall removes exactly that block. If the block's markers don't pair up (say one
was deleted by hand), gtmux changes nothing and names the line to fix. Antigravity CLI (`agy`)
reads named hooks from `~/.gemini/config/hooks.json` (`$AGY_CONFIG_DIR`); gtmux owns only the
top-level `"gtmux"` entry, never registers `PreToolUse` (that event must return a permission
verdict) and answers each synchronous hook with the JSON `agy` expects. `gtmux doctor` checks hook configuration for the nine agents it finds; `--fix` repairs missing/invalid bindings and outdated bridge plugins, backing up files and preserving other hooks. Codex and Kimi interruption ends working without a completion notification. Kiro supports CLI 2.x profiles and V3 global hooks. Restart affected agents after upgrading; review/trust Codex changes in `/hooks`. See [hook contracts and limits](design/agent-hooks.md).

For the menu-bar app, `gtmux doctor` and `doctor --fix` both recognize installs
in `~/Applications` and `/Applications`; an existing system-level app is not
offered for reinstall.

Doctor needs access to the running tmux server to check its settings. If it cannot
read them, it reports the connection error instead of treating the options as unset;
`--fix` stops before changing anything. Start tmux or retry from a terminal with
access to its socket. If a config is saved but cannot be applied live, the failed
command is reported and the fix exits non-zero. The final list shows current values
and guidance: remaining checks can include skipped configuration steps and HQ work
that needs to be completed separately.

Notifications are delivered by the menu-bar app; no `terminal-notifier` is needed. The
hook queues a request under `~/.local/share/gtmux/notify/` and `Gtmux.app` posts a
native banner (shown as Gtmux, with the agent icon and a Jump action; finished is calm
and silent, needs your input sounds). Clicking it lands you on the exact pane. Grant
"Allow Notifications" on first run and keep the app running to receive them.

### Backing up HQ's records

HQ's records (the whole HQ home) are the one thing gtmux holds that is not reproducible:
the situation board, the knowledge base, and a `LOCAL.md` that is seeded once and never
overwritten (losing it does not self-heal).

```sh
gtmux hq --export ~/gtmux-hq.tar.gz   # the whole records folder as one LOCKED file (asks for a passphrase → .tar.gz.age)
gtmux hq --import ~/gtmux-hq.tar.gz.age   # put one back (asks for the passphrase)
gtmux hq --export ~/gtmux-hq.tar.gz --plain   # the unlocked form
```

`gtmux hq --records [--json]` (`--memory` is the old spelling) says how big the records
are, their backup indicators and the last export made. That export record does not
prove the file left this disk. The menu-bar reader shows
the same line, from the same command, so the two surfaces cannot drift about the same
number.

The export is an ordinary tar.gz locked with a passphrase in the
[age](https://age-encryption.org) format (since 1.0.21), so any age tool opens it. The
lock goes on the archive; the knowledge base on this Mac stays as it is. The passphrase is typed
twice on the terminal, unechoed, eight characters at least; a script sets
`GTMUX_HQ_PASSPHRASE`, an app pipes it as the first line of stdin with
`--passphrase-stdin`, never on the command line, where `ps` would show it. Lose the
passphrase and the file stays shut: gtmux keeps no copy. `--plain` writes the unlocked
tar.gz. `--import` tells the two apart by the file's header and asks for the passphrase
when it needs one; a wrong passphrase changes nothing. `--records` adds when the last
export was made and whether it was locked; the menu-bar reader asks for the passphrase
in a sheet that can keep it in the Mac's keychain.

`--import` never overwrites in place: existing records are moved aside to a sibling folder
named `hq.replaced-…`, and the path is printed.

`gtmux serve` keeps three validated core recovery points in
`~/.local/share/gtmux/hq-snapshots/automatic-v1/`, with a 64 MiB managed budget and
at least fifteen minutes between attempts. Unchanged content is not copied again
across days. `gtmux config snapshots [on|off] [--keep 3] [--max-mb 64]
[--interval-minutes 15]` configures this; disabling preserves existing points.
Knowledge, personal rules, workspace and notes are protected. Process report payloads
and attachments have a separate scope, with exact `hqSnapshots.include` overrides
for unique files. Legacy archives remain untouched and their validity is not assumed.

Explicit full exports include report payloads and attachments. Plain, encrypted and
HTTP exports validate the import limits before publishing. A package allows up to
128 MiB each for compressed input and decompressed tar, with up to 10,000 entries.
The schema 3 `workspace/records.json` can use up to 64 MiB, including the space it
needs after restore. Other files can use up to 32 MiB each. An oversized full export
fails before replacing the destination. See
[storage and recovery](design/hq-storage-recovery.md) for scope, failure behavior,
delivery retention and the protected legacy migration boundary.

**Snapshots cover accidents, not the disk.** They sit on the same one. The `HQ records`
row in `gtmux doctor` says how much is at risk, how long it took to accumulate, and
its backup indicators. An export on the same disk still needs to be copied elsewhere.

## Permissions

gtmux asks for only what it needs:

- Automation (control your terminal: Ghostty / iTerm2 / cmux / Warp), required for `focus` /
  `restore` / `new` and notification click-to-jump. macOS prompts the first time gtmux
  drives the terminal via AppleScript; click Allow.
- Notifications, so the menu-bar app can post agent banners. Allow on first run.
- Launch at login (optional), only if you enable it in Preferences.

It does not need these; if macOS prompts, you can safely Deny with no loss of function:

- App Management ("modify apps on your Mac"). gtmux never modifies other apps; its code
  only ever touches its own bundle (on update/uninstall). The prompt can appear when
  macOS attributes another app's self-update to gtmux's long-running background process
  via its responsible-process chain. Denying changes nothing for gtmux.
- Files & Folders (Downloads / Desktop / Documents). gtmux doesn't read these. The
  prompt can appear when `restore` recreates a tmux session whose working directory
  lives in one of them; that's `tmux` (run by gtmux) opening the folder. Safe to deny.

</details>

<details>
<summary>Events and automation</summary>

## `gtmux events`: the session event stream (subscription)

```
22:50:40  working          api:0.0        Claude Code (%7)
22:51:02  waiting·permission  api:0.0     Claude Code (%7)
22:53:19  idle             web:1.0        Codex (%11)
```

The hook appends every session's lifecycle event (start / finish / waiting / background)
— except a finished tool that ended no wait, which is telemetry, not news — to a rotated log (`~/.local/share/gtmux/events.jsonl`, active 20 MB + 1 rotated ≈ 40 MB
ceiling, `eventsCapMB` config; `0` disables). `gtmux events` prints the last hour;
`--since 10m|2h` a window; `--follow` prints that last hour (or the `--since` window;
`--since 0` for new events only) and then streams each new event, rotation-aware. `--since-seq N`
is a one-shot read of retained records with sequence greater than N, oldest first,
combinable with `--severity`/`--json`. It has no upper cursor: events arriving after
the wake can be included too. With `--since-seq`, `--since` and `--follow` do not
change that one-shot read. Apps use `/api/events` for radar-change signals and
alerts; it does not replay this lifecycle journal.

An unfiltered `--since-seq` read from the HQ home or one of its subdirectories
advances the watermark through the retained delta when there is no sequence gap
and the starting cursor does not skip past the existing watermark (see
[The watermark](#the-watermark-why-nothing-goes-missing)). `--ack N` writes the
watermark back explicitly, for when the stream was reconciled some other way, e.g. a
full `gtmux digest`. Both recognise the HQ home and its subdirectories (`notes/`,
`knowledge/`); a read elsewhere does not advance HQ's watermark. `--ack N` only
advances it, never rewinds it or moves beyond the journal's assigned sequence. A
gap warning keeps the watermark unchanged: reconcile first, then acknowledge the
position you reconciled.

A delta pull from the HQ root omits the records that never counted (HQ's own pane's lines,
pane-less blinks, and gtmux's `gtmux:audit:*` trail) and says on stderr how many it
withheld. `--all` restores the raw view; both unfiltered forms consume. The
subdirectory read counts as consumption but currently shows the raw view. Reads
outside the HQ home also show the raw view and do not consume.
An HQ read that starts ahead of the saved position previews the requested events.
Stderr names the actual saved position and the command to read the full delta.

`--severity <tier>` filters to that tier and above. The tiers rank urgency, so they are
three different reads: the unfiltered `--since-seq` delta is what you reconcile with;
`--severity notable` is the session-change stream (an instruction reaching a session,
`origin:"instruction"`, plus turn-ends and lifecycle); `--severity important` is the
escalation subset (blocked · asking · crashed), to triage first.

`--acts` keeps only the supervision's own acts (dispatches, reaps, knowledge writes,
rotations, self-checks, distillations) and drops the wake plumbing
(`wake-delivered` / `wake-dropped`). It is the same partition the phone's "HQ's work"
section reads over `GET /api/hq/events?acts=1` and the menu bar's "HQ did" row counts;
"what did HQ do today" is `gtmux events --since 24h --acts`. Like every filtered read, it
never counts as consumption, with `--all` or without. With `--since-seq` it still prints
the acts, which a plain delta read hides as gtmux's audit trail.

The stream also carries gtmux's own control records, the periodic maintenance triggers
it raises for HQ, rendered as `[CONTROL <event>]` with their reason:

```
09:57:16  [CONTROL gtmux:self-check]  due (daily) — review feed/ledger/memory health…
04:33:49  [CONTROL gtmux:distill]     due (weekly) — distil the period into the KB…
```

These records mean the pass was **requested**. After finishing, HQ runs
`gtmux hq --maintenance-done distill` or `gtmux hq --maintenance-done self-check`
from its home. A distill receipt requires the capture queue to be empty. The completion
is a separate `gtmux:maintenance-completed` event with `kind` and `request_at`, plus
an `act.hq.maintenance` diagnostic entry. `gtmux doctor` and `gtmux capture --list`
show an unacknowledged request as pending; a trigger alone no longer reads as completed.

</details>

### Server access history
Use `gtmux logs --access` to review identified external-client requests on this server; `--json` returns one paginated object, unlike ordinary NDJSON logs. Add `--since 3d`, `--actor <full-device-id>`, `--limit 100`, or `--before <cursor>` for earlier records. Reads are sampled over five minutes; writes and failed reads are individual. HTTP success means accepted, not agent completion. Records share the diagnostic retention/cap and contain metadata, not input or conversation text. See [access-history design](design/server-access-audit.md) for coverage, permission limits and failures.

#### Access filters and device summaries
Use `gtmux logs --access --device-id '<full-id>' --operation send --outcome failed` for exact server-side filters. `--actor` remains an exact actor/full-device-ID filter. `--group-by device --json` returns per-page groups with recorded, accepted, refused and failed counts, earliest/latest matching timestamps, and latest metadata. Same-name devices stay separate; renamed devices retain their pairing ID. A device ID identifies a gtmux pairing, not physical hardware. Records without it group by recorded actor, never a guessed name/IP identity.

Each read scans at most 4 MiB. Log mode returns up to the chosen record limit; grouping returns up to that many distinct identities (default 100, max 200). Continue while `next` exists and sum disjoint-page counters by group key. A partial summary is not the full retained history, and successful reads are sampled rather than complete request totals. The printed continuation command retains filters and the absolute `--since` cutoff. Cursors bind device/actor, operation, outcome and view; restart after changing them.

The default range is `--origin external`. Local tools and ambiguous historical sources remain in diagnostics: use `--origin local`, `--origin unknown`, or `--origin all` with `--access`. Origin applies before filtering, pagination and summaries, and is bound to the continuation cursor. Verified clients remain external through loopback tunnels/proxies; master scope or loopback alone never proves a device.

## `gtmux artifact`

Explicitly provide a fixed server-local document revision for paired devices. Guest links
cannot read it. Supported file links in verified conversations open directly without this
command; use it for an immutable revision or a document outside those links.

```sh
gtmux artifact add /absolute/path/report.html --session-id SESSION_ID [--home-id HOME_ID] [--json]
gtmux artifact list
gtmux artifact remove ID
gtmux artifact show gtmux-file:ID [--json]
gtmux artifact open gtmux-file:ID [--print-url] [--port PORT]
```

`add` snapshots an owned regular document, at most 30 MiB, and prints a Markdown
reference (or metadata with `--json`). Supply the exact transcript session/home
identity. `list` prints JSON; `remove` revokes future downloads and removes only
the registered copy. Total storage is bounded to 256 copies / 240 MiB. Originals
and copies already downloaded by devices remain. See
[document preview](design/conversation-documents.md) for supported formats and limits.

`show gtmux-file:ID --json` verifies a registered snapshot and prints its metadata.
With the local workspace running, include both links from `add` for a fixed revision: the App file reference and **Open on this computer** for a Codex terminal. JSON always includes `reference`. A verified running workspace adds `local_preview_url`. Offline registration still provides the App reference. The HTTP link opens on the computer hosting the running workspace. Pair the browser when prompted. Every read requires owner/full access to that document in its original conversation and home.
`open ID` opens the same preview. Use `--print-url` to print its credential-free address and `--port PORT` to require a specific running workspace port. The CLI detects the active port by default. The macOS menu-bar app also handles canonical `gtmux-file:` URLs.

Registration is not App-open verification. Omit `--home-id` when the tmux conversation has no home_id; verify resolve/content and SHA with the recipient’s actual session/home before delivery, as described by FILE-SCOPE.

## `gtmux screenshot`

`gtmux screenshot` provides capabilities, source selection, region capture, bounded vertical scroll capture, import, structured annotation, sensitive-text redaction scanning, native editing and exact conversation delivery. See the [agent screenshot workflow](guides/agent-screenshots.md). Local CLI use requires no MCP server.

```sh
gtmux screenshot capabilities [--timeout 10s] [--json]
gtmux screenshot sources (--app <bundle-id> | --displays) [--timeout 10s] [--json]
gtmux screenshot capture --source-ref REF [--rect x,y,w,h --unit pt] --output FILE.png [--timeout 10s] [--json]
gtmux screenshot scroll --source-ref REF [--rect x,y,w,h --unit pt] [--max-height 18000] --output FILE.png [--timeout 20s] [--json]
gtmux screenshot import --input FILE --output FILE.png [--timeout 10s] [--json]
gtmux screenshot annotate --capture FILE.capture.json --spec MARKS.json --output FILE.png [--timeout 10s] [--json]
gtmux screenshot redact-scan --capture FILE.capture.json [--timeout 10s] [--json]
gtmux screenshot edit --document FILE.capture.json [--timeout 10s] [--json]
gtmux screenshot target --pane %N [--session-id SID] [--timeout 10s] [--json]
gtmux screenshot send --image FILE --target-ref REF --request-id ID [--message-file FILE] [--timeout 10s] [--json]
gtmux screenshot status ID [--timeout 10s] [--json]
```

`gtmux --help` lists screenshots in a dedicated **SCREENSHOTS** group. Run
`gtmux screenshot --help` for the operation sequence and flags; it follows the
selected English/Chinese help language. Start with `gtmux screenshot capabilities`
to check the running Mac App without prompting for permissions. Capture, scroll,
redact-scan, import and annotation are separate from explicit delivery.

- `--rect x,y,w,h` with `--unit pt` selects a source-local region for `capture` and `scroll`.
- `--max-height N` bounds vertical stitched height in pixels for `scroll` (default `18000`, range `64`–`24000`).
- `--timeout <dur>` sets the request timeout (default and maximum `10s`; `scroll` defaults to `20s`, maximum `30s`).
- `--json` is always enabled; every operation emits versioned JSON.

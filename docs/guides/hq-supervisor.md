---
title: Coordinate tasks with HQ
description: Start HQ and configure event notifications, task dispatch, decision scope, knowledge and migration.
order: 5
category: hq
---

**English** · [中文](hq-supervisor.zh.md)

HQ is a supervisor session for coordinating other agents. gtmux starts one of your installed coding agents in a separate tmux session with the HQ charter. It reads session events and summaries, tracks progress, assigns work and refers decisions that need your input to you.

![gtmux HQ on iPad: the conversation with HQ in the middle, one decision waiting on you at the right, the radar in the sidebar](img/hq-supervisor-ipad-en.jpg)


On Mac, the HQ card opens one **HQ workspace**. Its sidebar includes conversations,
activity and **Situation board / Knowledge / Machine / Usage**. Card shortcuts select
these pages in the same window. **Knowledge → Import…** offers backup restore,
selective migration from another Mac and continuation of a staged migration.
Linked conversations show agent, current pane and status; a saved pane without a
current identity is marked **Last pane**. Click a card to read its original conversation.
Mac and App summary cards show a repeated matter title/question once, keeping the
reason visible. A different question and its full details remain available.

## Start HQ

Install and sign in to the coding-agent CLI that HQ will run on, and install the gtmux
hook for the agents you use, HQ's included (`gtmux install hooks --agent <name>`): the
hook's events are what wake HQ. Then:

```sh
gtmux hq
```

- With more than one supported agent installed, the first `gtmux hq` asks which one
  should run HQ (Claude Code is the default when it is there) and remembers the answer.
  `gtmux hq --agent codex`, or the `GTMUX_HQ_AGENT` variable, names it outright. Any
  supported agent can run HQ, and [self-rotation](#self-check-and-self-rotation) works
  automatically with Claude Code (`/clear`), Codex (`/new`), Antigravity `agy` (`/clear`),
  and DeepSeek Harness `dsh` (`/new`).
- HQ runs in its own tmux session, `Gtmux HQ`, with its home in `~/.config/gtmux/hq/`.
  There is only ever one: `gtmux hq` from anywhere focuses it, or relaunches it in the same
  window if it quit.
- To put it somewhere else: `--here` (the pane you are typing in), `--pane %N` (an empty
  shell pane) or `--new-pane` (a fresh split of your window). Each refuses while an HQ is
  running.
- Its first message is a startup briefing: one line on who it is, then a status table. On
  the very first launch it ends by asking three questions (what you mainly work on, how you
  want status reported, any quiet hours) and writes your answers into `LOCAL.md`.

The charter HQ follows (`AGENTS.md` in its home) belongs to gtmux. After `gtmux update`,
the next `gtmux hq` regenerates it when a newer one shipped and keeps a backup. Your own
rules go in [`LOCAL.md`](#your-own-rules-localmd), which upgrades never touch. HQ speaks
your language (`GTMUX_LANG`); `gtmux hq --lang en|zh` switches it.

## What wakes HQ, and what stays quiet

gtmux sends event notifications to HQ, which then reads the details. A notification appears as one line in HQ’s pane:

<!-- gtmux:rendered wake-lines -->
```
» ◆ gtmux·waiting·permission  api:0.0 (%7) │ title:"run the tests?"
» ▸ gtmux·done  web:2.0 (%11) │ 3m │ goal:"fix the login bug" │ tail:"tests pass" · #a3f1c2
```

The symbol after `»` indicates priority: `◆` needs a decision, `▸` is worth reviewing and `·` is for the record. HQ reads the details through `gtmux events` and `gtmux digest`, then replies in one line. These events trigger notifications:

| What happened | Line |
|---|---|
| an agent is waiting on you: a permission, a plan, a question | `waiting·<kind>` |
| that wait cleared, for example you answered in the pane | `resolved` |
| a reply ended with a question but no menu | `asks` |
| an agent finished work you were not watching | `done` |
| a turn died on an agent or API error | `crash` |
| you typed straight into an agent's own pane | `goal-changed` |
| a new agent session appeared | `new-session` |
| a dispatch looks ready to reclaim | `reap-suggest` |
| a pane has waited on you too long | `stuck·waiting` |
| a non-HQ worker pane has been continuously `working` past the stall threshold (25m) | `stuck·working` |
| an open workspace matter became stale or triggered a hold closure audit | `matter·neglect` |
| a configured morning or EOD horizon briefing slot came due (zero-change gated) | `horizon·brief` |
| read-only local Git hygiene or cross-pane same-branch conflict found | `git·hygiene` |
| opt-in cached PR/CI probe found a green unmerged PR, failing CI orphan, or review change request | `pr·watch` |
| disk, memory, battery, plan limits or a session's context crossed a line | `resource·warn`, `limits·warn`, `usage·warn` |
| HQ's own previous turn hit a transient API/network error and received one bounded recovery wake | `hq-recover` |
| remote access dropped or came back | `tunnel` |
| an agent filed a blocking request with `gtmux relay` | `agent-relay` |
| wakes stopped reaching HQ | `wake-degraded` |

What stays quiet: ordinary progress never reaches HQ's screen. By default a finish in the
pane you are looking at is counted into the next brief instead of waking HQ, unless HQ is
waiting on that pane because it spawned or sent work there. Several finishes in one pane
are merged. A line is never typed over text half-written in HQ's input box; it waits until
the box is empty.

Three more knocks come from gtmux's own clock rather than from an agent:

- **The summary tick.** At most every 10 minutes, sooner after 5 outcomes, and only when
  something changed, HQ gets `tick` and writes one brief of up to six lines.
- **The unread knock.** The table above sets priority, not coverage. gtmux tracks how far
  HQ has read the event stream, and when events sit unread for two minutes it knocks with
  a count and where to read from. It repeats every five minutes until HQ reads them, so an
  event no line claims cannot go missing.
- **Housekeeping.** `self-check` about daily and `distill` about weekly; see
  [below](#self-check-and-self-rotation).

<!-- gtmux:rendered unread-line -->
```
» · gtmux·unread  7 unconsumed (%21 ×4 · %13 ×2 · control) │ pull: gtmux events --since-seq 6653 --json
```

Much of this runs in `gtmux serve`, the background process remote access also uses, so
keep it running. The agents' hooks send the lines about a turn themselves
(`waiting·<kind>`, `resolved`, `asks`, `done`, `crash`, `goal-changed`, `new-session`, `reap-suggest`,
`usage·warn`), and `gtmux relay` sends `agent-relay`. Everything else comes from serve: the
three knocks above, `stuck·waiting`, `stuck·working`, `matter·neglect`, `horizon·brief`,
`git·hygiene`, `pr·watch`, `resource·warn`, `limits·warn`, `hq-recover`, `tunnel`,
`wake-degraded` and `self-rotate`, plus the reset that `gtmux hq --rotate` queues. A line
that had to wait, for an empty input box or for a pane's merge window, goes out on serve's
next pass a few seconds later, or at the next turn end.

`"hqNudge": false` in `~/.config/gtmux/config.json` turns off only the hook-sent lines;
`agent-relay` and everything serve sends still arrive. The intervals are `hqWake` settings
([reference](../cli.md#hqwake-tuning-hqs-wake-channel)). Every line and its exact rule:
[the wake channel](../cli.md#the-wake-channel-how-hq-learns-things).

## The situation board

HQ records session progress and decisions in `~/.config/gtmux/hq/notes/board.md`. After a context reset or a new session, it reads the board before continuing.

- At the top, a table with one row per live pane, named by its pane ID (`%23`, the same ID
  `gtmux focus %23` takes), pruned when the work ends.
- Below it, a handoff log, newest first.
- A `Still waiting on you` section for decisions that are yours. The phone and the menu bar
  lift it to the top; most of the time it is empty.

Read it with `gtmux hq --board`, the board button on the menu-bar HQ card, or **Board** on
the phone's HQ page. It is the picture HQ last wrote, not the live radar, so check when it
was updated.

The Mac reader labels the standard sections **Sessions** and **Handoff log**, without
numbers or sorting instructions. Supplementary content after the sessions table appears
under **HQ notes**, collapsed until you open it to read the full record. Empty entries
are hidden; decisions needing your input appear separately at the top. Pane IDs open
the terminal; chevrons expand details. These display rules leave the source archive unchanged.

## How HQ triages

Every event in the stream carries a severity, and HQ decides what to print by it:

- `important`: an agent blocked, asking or crashed. Always printed.
- `notable`: changes across sessions, such as an instruction reaching a session, a turn
  ending, a session starting or ending. Printed unless you
  [turn quiet on](#how-much-hq-says-gtmux-quiet).
- `routine`: written to the board and the ledger, not printed.

You can read the same stream yourself:

```sh
gtmux events --severity important    # what is blocked, asking or crashed
gtmux events --severity notable      # what changed across the fleet
gtmux events --since 24h --acts      # the last 24 hours of supervision: HQ's acts and gtmux's own triggers
```

A tool finishing mid-turn without ending a wait is not recorded at all. Before it passes on
"api needs you", HQ checks the live state again and drops the item if you already
answered in that pane. Its answers to wake lines open with `⟣` and a glyph and take one
line each, except the periodic brief, which may add up to five indented lines, so they scan
apart from conversation:

| Reply | Means |
|---|---|
| `⟣ ✅ …` | a completion worth knowing, and the next step |
| `⟣ ▪ noted: …` | routine, written to the board |
| `⟣ 📓 captured: …` | a lesson went into the knowledge base |
| `⟣ ⚠ …` | something needs you |
| `⟣ ◈ brief …` | the periodic brief |

## When HQ decides and when it asks you

You can work with HQ three ways: dispatch something yourself, adopt a suggestion it made,
or talk it through and let HQ decide. In the last case it acts on its own only when the
step is **reversible, low-risk and inside a direction you already discussed**, and it says
what it did and to whom. It brings the decision to you when the step:

- cannot be undone,
- touches permissions or credentials,
- changes the plan or the approach, or
- falls outside what you discussed.

It never answers another agent's permission, plan or question prompt for you; it brings
the prompt to you with its recommendation. It does not send arrow or Tab keys into an
agent's screen, and it runs no project commands itself: builds, git, even a read-only look
at a repo go to an agent it picks or spawns.

When an instruction has two readings that lead to different work, HQ names the one it is
taking in a sentence and starts. It stops to ask only when one reading cannot be undone,
reaches outside this machine, or touches credentials.

Everything it escalates goes on your plate and stays there until it is answered:

```sh
gtmux tasks --pending     # what is waiting on your decision
```

This is a ledger HQ keeps: an item is on it because HQ put it there. On the phone, open HQ →
**Overview → Decisions** (or **Waiting sessions** on older servers) for the live view of items and agents waiting on you right now, oldest first.
`gtmux advice --tally` keeps HQ honest the other way: it counts how often its advice was
taken or declined.

![The phone's HQ waiting view: one agent waiting on you right now, with buttons to open the session or ask HQ](img/hq-supervisor-your-call-en.jpg)

## Dispatch and reclaim work

You or HQ start work with `gtmux spawn`:

```sh
gtmux spawn --title fix-login --cwd ~/src/app "fix the login redirect loop"
gtmux spawn --title bump-deps --cwd ~/src/app --worktree chore/deps --goal-file /tmp/goal.txt
gtmux spawn --pane %14 "keep going, then run the tests"
```

- `--title` names the window with a short verb-object slug, and the report hands back
  `<loc> (%pane) · <title>` so you can jump by number.
- `--cwd` picks the project, `--worktree <branch>` gives the agent its own git worktree,
  and `--preset`, `--agent`, `--model`, and `--effort` choose who does the work and how
  deeply it reasons. Built-in presets (`fast`, `standard`, `deep`) work out of the box with
  zero configuration—they inherit your installed CLI's own primary model and tune its
  reasoning effort while checking `gtmux limits` for tight quota. HQ chooses the preset
  or explicit `agent/model/effort` for each dispatch, offloads isolated deep analysis with
  `gtmux spawn --oneshot --preset deep`, and escalates stalled lower-tier workers to `deep`.
  See [model & effort routing](../design/model-effort-routing.md) and [`gtmux route`](../cli.md#gtmux-route).
- A goal longer than a line goes through `--goal-file`, so no shell touches the text.
- Delivery is verified: gtmux waits until the agent is ready, pastes the goal, and
  confirms it arrived, from the agent's own prompt event where a hook exists or by reading
  the screen. A failure prints `✗ not delivered → <loc> (%pane) · <title>. Evidence:`
  followed by what it saw, and running the same spawn again reuses what the first attempt
  created.
- Neither `spawn` nor `gtmux send` types into an input box that holds someone else's
  unsent text: they refuse and quote the draft back.

Track and reclaim:

```sh
gtmux tasks                        # every dispatch and its live state, undelivered and waiting first
gtmux reap <task_id>               # close a finished dispatch
gtmux reap <task_id> --snooze      # keep it: no reap suggestion for 24 hours (--for 72h sets another span)
```

`reap` checks that the worktree is clean and the branch is merged, and only then closes the
session, removes the worktree and deletes the branch; otherwise it says what blocks it and
changes nothing. HQ proposes a reap when one looks ready (`reap-suggest`) and runs it only
after you agree.

Agents can talk to HQ too. From a worker pane, `gtmux relay report` files progress and
`gtmux relay ask` files a question. A request wakes HQ when it blocks: every `ask` unless
it carries `--nonblocking`, and a `report` with `--blocking` or `--for user`; the rest wait
quietly in the ledger. A decision only you can make (`--for user`) still comes to you: HQ
cannot approve it for you ([relay](../cli.md#gtmux-relay-agent-requests-to-hq)).

## Ask HQ things

Send instructions from the Mac HQ workspace, the phone, or HQ’s terminal pane.

- Ask for "status" and you get a table: who needs you first, then what is working and what
  finished, token use, and how much of your plan window is left.
- The phone's HQ page has one-tap prompts: **Brief**, **Pending sessions**, **What's
  important** and **Pending decisions**.
- The menu-bar popover shows HQ as its own card above the sessions. Click it to open
  the HQ workspace; its header icons select the board and knowledge destinations.
- On iPad, HQ's conversation sits beside what is waiting on you and what HQ did.

## Knowledge, and learning from corrections

HQ keeps a knowledge base of what it learns: how an account's login works, a network quirk,
a footgun someone already paid for.

- When you correct HQ, an agent crashes, or the same trap is hit a second time, HQ either
  files a lesson (`⟣ 📓 captured`) or says in a clause why there is nothing lasting in it.
- Any agent can drop a candidate:
  `gtmux capture "wrangler TLS-resets on the office network; retry @pitfalls"`. Once a day
  gtmux also reads the agents' session logs, with no model, and queues the places where you
  corrected an agent or a tool failed again and again. About once a week (`distill`) HQ files or dismisses each candidate, with a reason.
- Before it advises you or dispatches work, HQ consults the base (`gtmux knowledge consult --role hq`), surfacing scoped rules and any reusable scripts HQ wrote in `knowledge/tools/`. `gtmux spawn` prints matching `consult` cards before it dispatches, and `gtmux spawn --inject-kb` optionally attaches up to three non-sensitive cards (at most 300 tokens) directly to the worker goal.
- A lesson bigger than this machine gets promoted: into `LOCAL.md`, to every agent on this
  Mac, into one repository's `AGENTS.md`, or to gtmux itself as a pre-filled issue. `gtmux knowledge lint` flags recurring lessons (`escalation-due`) that keep hitting before they are promoted or tightened.
- Your own details, such as an account, environment IP, or SSH key path, go in only after HQ shows you
  the exact text and you say yes. Sensitive entries are encrypted at rest with `age` X25519 (macOS Keychain, Linux Secret Service, or a `0600` key file fallback), redacted in rendered `.md` files (`0600`), and decrypted on demand with `gtmux knowledge show <id> --reveal`.

Where the base lives, the commands, and what you can change yourself:
[What HQ remembers](../knowledge.md).

![HQ's knowledge base on iPad: two promoted lessons waiting on you, recent entries, and one entry open with its history and actions](img/hq-supervisor-knowledge-en.jpg)

The example shows two lessons awaiting review. After switching servers, wait for the selected server’s knowledge base to load before opening an entry. If refresh fails, check your connection and try again.

## Your own rules: LOCAL.md

`~/.config/gtmux/hq/LOCAL.md` holds your standing instructions. The managed charter
points to it after its own rules, and updates preserve the file. A new HQ session needs
to read it through to the end if its agent does not follow file imports. Keep rules that
apply to every session here.

```markdown
- I mostly work on the api and web repos; the mobile app can wait.
- Report in one short table, no prose.
- Quiet hours 22:00–08:00: interrupt me only for something blocked.
```

> Tip: For **machine-enforced** quiet hours (and zero-change-gated morning/EOD briefs) that
> mute desktop and mobile surfaces automatically rather than relying only on prose in
> `LOCAL.md`, configure [`hqSchedule`](../cli.md#hqschedule-quiet-hours-and-briefing-slots)
> in `~/.config/gtmux/config.json`.

Store reusable lessons in the knowledge base with their source and scope. An applicable
lesson can be promoted into `LOCAL.md` as a marked section. Review which audience should
receive it before publishing it to instruction files.

## Three concepts: Decisions, Situation Board, and Knowledge & HQ Calibration

Across the terminal, macOS Workspace, Web, iPhone, and iPad, HQ organizes everything into three clean views so you never have to chase internal logs or competing queues ([design details](../design/UNIFIED-DECISIONS-AND-CALIBRATION.md)):

1. **Decisions (`Blocking` + `HQ Suggestions`)**: one inbox ordered strictly by urgency.
   - **Blocking** items—waiting agent prompts and escalations that stop work until you answer—always appear at the top.
   - **HQ Suggestions**—non-blocking proactive proposals ranked by impact—sit immediately below. Each card offers one-tap **Approve**, **Defer**, **Dismiss** (with an optional short reason inline), or **Always allow** (for reversible L1/L2 actions).
2. **Situation Board**: the global fleet snapshot (live sessions, active matters, host resources, handoff log) with a compact Decisions count rather than a duplicate inbox.
3. **Knowledge & HQ Calibration**: long-lived rules in the **Knowledge Base**, paired with an **HQ Calibration** sub-view where you steer how proactive HQ should be:
   - **Inspect the scorecard**: view HQ's 30-day acceptance rate, omissions, and per-category status (`neglect`, `momentum`, `hygiene`, `autonomy_upgrade`, plus any custom category).
   - **Override category proactivity**: switch any category between **Auto** (SilentEvo dual-window harm-weighted calibration), **Active** (keep reminding even if past acceptance dipped), and **Quiet** (suppress suggestions in that category).
   - **Report a missed alert (`Omission`)**: log something HQ should have caught (`--harm low|medium|high`) so an auto-throttled category recovers immediately and avoids premature L3 automation.
   - **Save recurring feedback to KB**: turn a dismissal reason or omission in Recent Feedback into a lasting Knowledge Base preference in one tap.

From the terminal, the same controls are available under `gtmux hq calibration`:

```sh
gtmux hq calibration status
gtmux hq calibration override --about hygiene --mode quiet --reason "No weekend cleanup nudges"
gtmux hq calibration omission --what "Missed disk >95% alert" --about hygiene --harm high
```

## Proactive HQ: schedules, proposals, dynamic highlights & calibration

Beyond reactive wakes, HQ operates as a calibrated proactive chief of staff ([design authority](../design/PROACTIVE-HQ.md) · [unified decisions & calibration](../design/UNIFIED-DECISIONS-AND-CALIBRATION.md)):

- **Machine-enforced schedules & off-pane probes**: Configure `hqSchedule` (`quietStart`,
  `quietEnd`, `morningBrief`, `eodBrief`, `weekendQuiet`) and `hqProactive` (`gitWatch`
  default on, `prWatch` opt-in) in `~/.config/gtmux/config.json` ([reference](../cli.md#hqschedule-quiet-hours-and-briefing-slots)).
- **Unified Decisions & HQ Suggestions (`gtmux hq proposals`)**: Blocking `Needs Input` items
  always render above non-blocking HQ Suggestions across CLI, macOS, Phone, iPad, and Web.
  Suggestions carry preventable harm tiers (`--harm low|medium|high`); high-impact items rank
  first with a calm `High impact` badge, and 1-tap **Approve / Defer / Dismiss (optional short
  reason) / Always allow (reversible L1/L2 only)** actions feed directly into `advice.jsonl`
  and KB `kind: preference`. Expired suggestions and standalone advices older than 7 days
  auto-expire to `moot`.
- **HQ-synthesized dynamic pushes (`gtmux hq notify`)**: Sends concise 1–2 sentence
  summaries (`hq-highlight`) gated by quiet hours, `deep_focus` detection, Value-of-Information
  active-focus skip (`<60s` idle on the target pane), hourly rate caps with final-slot
  reservation against `low`-harm chatter, and 2h deduplication.
- **L0–L4 autonomy & Yield-to-Commander**: Autonomous reversible L2 actions (`gtmux send --l2`,
  `gtmux reap --l2`) run a live pre-flight check (`EnforceCommanderYield`) against newer user
  instructions, busy panes, drafts, active focus, and repo/branch action leases—aborting with
  `gtmux:audit:yielded` instead of competing with you.
- **Self-calibration, user overrides & omission audit (`gtmux hq calibration` / `gtmux advice`)**:
  Tracks per-category acceptance with harm weights, a 7-day vs. long-window Dual-Window Hold
  Gate (`[hold:<reason>]`), explicit L2→L3 graduation readiness (`[L3-ready]`), bounded daily
  silent `spot-check:` / `passive-omission:` hints on due self-checks, persistent user category
  overrides (`auto` / `normal` / `quiet`), and verified omission recovery
  (`gtmux hq calibration omission` / `gtmux advice --omission ... --harm high` → `[recovered]`).

## Model & effort gears (HQ cruise and worker presets)

You do not need to edit `config.json` to get sensible model and reasoning-effort defaults.
gtmux ships four built-in presets that work out of the box without hardcoding brittle model
version names—each keeps your installed CLI's own primary model and tunes reasoning effort
against live `gtmux limits` quota:

| Preset | Used for | Default effort | Under tight quota |
|---|---|---|---|
| `cruise` | HQ's default routine patrol and triage | `medium` | steps down to `low` |
| `fast` | Quick lookups, docs, lightweight checks | `low` | stays `low` |
| `standard` | Everyday feature work, bug fixes, tests | `medium` | steps down to `low` |
| `deep` | Architecture, hard debugging, strict verification | `high` | steps down to `medium` |

- **HQ stays light by default**: `gtmux hq` launches on your primary model at `cruise`
  effort so routine wakes stay fast and economical. For an isolated deep analysis or review,
  HQ offloads a `gtmux spawn --oneshot --preset deep` worker instead of bloating its own
  context window.
- **Temporary gear shifts**: When a prolonged planning or arbitration session genuinely
  needs deeper reasoning inside HQ itself, HQ (or you) can run
  `gtmux hq --rotate --effort high --temporary --reason "architecture review"`. Resident
  `serve` waits for an empty composer (`BoxEmpty`), exits cleanly, and relaunches HQ with
  the new gear in the same pane; the next routine `gtmux hq --rotate` automatically reverts
  back to `cruise` (or run `gtmux hq --rotate --reset-default` any time).
- **Inspect or customize optionally**: Run `gtmux route presets` or
  `gtmux route resolve --preset deep` to see the exact command and quota check without
  launching anything. Power users who want ordered cross-agent fallback chains or extra CLI
  flags (such as Codex `-c service_tier="fast"` or Claude `--fallback-model`) can override
  presets under `"routing"` in `~/.config/gtmux/config.json` ([CLI reference](../cli.md#gtmux-route),
  [design notes](../design/model-effort-routing.md)).

## Self-check and self-rotation

gtmux schedules two kinds of HQ maintenance.

- `self-check`, about daily. HQ checks pending decisions, its board, event progress
  and knowledge diagnostics.
- `distill`, about weekly or earlier when five capture candidates accumulate. HQ
  reviews the authorized candidates, records useful lessons with evidence and gives
  a reason for dismissals.

HQ records a completion for the specific request, including a completed pass with no
changes. In `gtmux doctor`, check **HQ event follow-up**, **HQ self-check** and **Knowledge
distillation** separately. A requested pass stays pending until its completion receipt
is recorded. A preview that starts ahead of the saved read position leaves it unchanged.
To catch up, run `gtmux events --since-seq N --json` from the HQ directory or one of its
subdirectories. Use the sequence in the unread reminder's `pull:` line or the preview
warning. Leave out `--severity` and `--acts` so the read can advance the watermark. If
gtmux reports a gap, reconcile a full `gtmux digest` before acknowledging the reconciled
sequence. See [how the watermark works](../cli.md#the-watermark-why-nothing-goes-missing).

**Self-rotation.** To limit the effects of long sessions and accumulated context, gtmux monitors HQ’s session. It triggers `self-rotate` at 75% context use, 12 hours or 300 turns. HQ updates the board and knowledge base, writes a handover and runs `gtmux hq --rotate`.

After the turn ends and the input box is empty, gtmux sends `/clear` for Claude Code or
Antigravity (`agy`), and `/new` for Codex or DeepSeek Harness (`dsh`). Rotation completes
only after a new session ID appears; that session reads the board before continuing. Other
agents require exiting and running `gtmux hq` again. Thresholds are configured through
`hqWake`; `gtmux doctor` shows them in the HQ conversation health row ([details](../cli.md#self-rotation-when-hqs-own-session-is-the-problem)).

## How much HQ says: gtmux quiet

```sh
gtmux quiet on       # only CRITICAL reaches you
gtmux quiet off      # clear the quiet switch
gtmux quiet status   # what is in effect now
```

`quiet off` clears only the switch: `hqSchedule` quiet hours and `surfaceTier` in
`config.json`, or `GTMUX_SURFACE_TIER` and `GTMUX_QUIET` for one process, can still set the
bar. With none of them it is NORMAL and above, and `quiet status` shows what is in effect
(including any active schedule window). Quiet changes what HQ prints, not what it records.
One thing is never quieted: a gap in the event log, which means HQ may have missed something.

## Move HQ to another Mac

HQ's records (the board, the knowledge base and your `LOCAL.md`) are the one thing gtmux
holds that it cannot rebuild. Export them as one passphrase-locked file:

```sh
gtmux hq --export ~/gtmux-hq.tar.gz        # asks for a passphrase, writes gtmux-hq.tar.gz.age
gtmux hq --import ~/gtmux-hq.tar.gz.age    # on the other Mac, with HQ not running
gtmux hq --records                         # size, backup state, last export
```

`--import` replaces the whole home: the one already there is moved aside to a sibling
folder named `hq.replaced-…`, and the path is printed. Run `gtmux hq` afterwards so HQ starts
from the restored board.
Lose the passphrase and the file stays shut; gtmux keeps no copy. The rest of a move
(hooks, pairing the phone again) is in [Moving to a new Mac](../install.md#moving-to-a-new-mac).

To bring over only the knowledge base or `LOCAL.md` and review it first, use
`gtmux hq migrate`, or the menu bar's HQ → Knowledge → Import… → Move from another Mac…
([selective migration](../cli.md#hq-backup-restore-and-selective-migration)).

`gtmux serve` also keeps three validated core recovery points in
`~/.local/share/gtmux/hq-snapshots/automatic-v1/` (64 MiB cap, at least 15 minutes
between attempts; configure with `gtmux config snapshots`). They sit on the same disk,
so keep an export somewhere else too.

---

Next: [Manage from your phone and the web](phone-and-web.md) ·
[Attach from any computer](attach-from-anywhere.md) · Every flag:
[`gtmux hq` in the CLI reference](../cli.md#gtmux-digest--gtmux-hq-hq-session)

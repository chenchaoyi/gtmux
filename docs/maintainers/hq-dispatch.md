# HQ and terminal dispatch

`digest`+`hq` = the supervisor
  (中控) MVP: a deterministic per-agent digest (goal/last/ask, zero LLM tokens;
  also `GET /api/digest`) + a supervisor agent session at `~/.config/gtmux/hq/`
  (radar rows carry `role:"supervisor"`; the hook nudges it on waiting events —
  `hqNudge:false` disables). See `openspec/changes/archive/2026-07-12-supervisor-mvp`. The HQ is a
  **chief-of-staff** (参谋长), not just an event forwarder: its seed teaches a persistent
  situation board (`notes/board.md`, survives context resets), a severity-tagged event
  ledger (`events.jsonl` records carry `routine|notable|important`; THREE reads, not one
  — unfiltered `--since-seq` = the reconcile delta · `--severity notable` = fleet changes
  (incl. a user instruction reaching a session, `origin:"instruction"`) · `--severity
  important` = the escalation SUBSET. A filter is a triage shortcut, never HQ's model of
  the world — change `hq-attention-stream`), decision-authority tiers (reversible∧
  low-risk∧in-discussed-scope → HQ decides+dispatches; else escalate), graded escalation
  + reconcile-before-relay (kills stale needs-you), and a correction→charter learning
  loop (`corrections` topic; a CHARTER-LEVEL lesson exits mechanically — change
  `hq-promotion-exit`: `gtmux knowledge promote` → a brief under `knowledge/promotions/`
  → `land --ref` closes it; doctor flags a brief pending past ~2 weeks). See
  `openspec/changes/archive/2026-07-14-hq-chief-of-staff`.
  **HQ perception = the wake protocol** (`internal/hqwake`, spec `hq-wake-protocol`,
  change hq-perception-v2 + Proactive HQ Phases 1–5 — see `docs/design/PROACTIVE-HQ.md`):
  decision-dense events — `waiting·kind / resolved / asks / agent-relay /
  done(unattended) / crash(StopFailure) / goal-changed / new-session / reap-suggest /
  stuck·waiting / stuck·working / matter·neglect / horizon·brief / git·hygiene /
  pr·watch / resource·warn / limits·warn / usage·warn / distill / self-check /
  self-rotate / hq-recover / wake-degraded / tunnel / tick / unread` — type ONE
  `» gtmux·<class> │ …` signal line into the HQ pane
  (draft-guarded, coalesced; done is rate-merged per pane, and a completion in the
  FOCUSED pane of an attached client defers to the tick instead — `hqWake.done`
  config). Everything else is pull-side: HQ wakes → `gtmux events --since-seq N` /
  `digest` → judges in a short turn, replying in the `⟣` signal register. A summary
  tick (10 min / burst 5, zero-change gate = zero cost) delivers the periodic brief;
  the startup runbook teaches enrollment (建联, goal-aware dossiers) without a
  background tail. Keep a full legacy CLAUDE.md active for manual review.
  **Starting HQ in the pane `gtmux hq` is ITSELF running in** (`--here`, or a revive of the
  pane you are sitting in) types NOTHING: gtmux holds that terminal, so typed text is
  buffered by the tty and handed to the agent as stdin (a startup briefing arrived as an
  unsubmitted draft, 2026-09-20). It hands the briefing to a detached watcher
  (`gtmux hq --brief-pane %N`, hidden) and `exec`s itself into the agent — the `exec`
  matters, or the shell stays the pane's foreground process and the ready gate never sees
  the agent. `internal/hq/briefhere.go`; the ready gate refuses to read `gtmux` itself as
  the agent (`dispatchbridge.SelfCommand`).
  **Those classes are PRIORITY, not coverage** (change `hq-watermark-wakes`,
  `internal/hqwake/watermark.go` + `internal/hq/unread.go`): deciding *which* events
  deserve a knock needs context only HQ has, so gtmux stopped deciding. It tracks HQ's
  CONSUMPTION WATERMARK and knocks `unread` (count + pull cursor, NO severity claim) for
  anything past it — 120s debounce, 300s repeat, PriorityStanding — so an event no class
  claims can no longer vanish (a `gtmux send`-driven session's turn-end did exactly that
  on 2026-08-01). **Only HQ consuming advances the watermark**: an UNFILTERED
  `events --since-seq` from the HQ home OR any directory beneath it (`notes/`,
  `knowledge/`: the measured `cd`-drift after writing counts, #960), or `gtmux events
  --ack <seq>`; a `--severity`/`--acts`-filtered, skip-ahead or gap read does not (`--all`
  is not a filter), and a read from outside the home's tree neither counts nor warns. Excluded from the count (never from the stream): HQ's own
  pane records (else the knock feeds itself), a pane-less lifecycle BLINK — a
  `SessionStart` whose `SessionEnd` pairs within 10s — and gtmux's own `gtmux:audit:*`
  trail (change hq-action-journal: wake delivered/dropped, send, reap, rotate,
  hq-session records — acts the supervision performed, journaled for audit, never debt;
  non-audit `gtmux:*` triggers still count). **The blink rule keys on that
  PAIRING, never on the empty pane alone**: native (non-tmux) agents' turns and gtmux's own
  `gtmux:*` triggers are pane-less too, and since every CLASS wake is gated on `pane != ""`,
  `unread` is their only channel. The knock line names its composition
  (`7 unconsumed (%21 ×4 · control)`). **HQ's PULL shows that same set** — the supervisor's
  unfiltered `--since-seq` omits what the count omits (measured: 68.7% of a knock's pull was
  HQ's own echo), reports the withheld count on stderr, and `--all` restores the raw view;
  both still consume (neither shows LESS than the debt — that is what disqualifies a
  `--severity` read). Nothing leaves the log; a non-supervisor read is untouched.
  `gtmux doctor`'s `event consumption` row flags a lagging HQ.
  **HQ's OWN SESSION is watched too** (change `hq-self-rotate`,
  `internal/hq/selfrotate.go`): a long, near-full session degrades the boundary between what
  HQ produced and what reached it — on 2026-08-03 one read its own `Stop` output as the
  commander's `UserPromptSubmit` and withdrew a correct suspicion. HQ can neither self-detect
  it (the failing faculty is the one that would notice) nor self-schedule the check (no timer
  between wakes), so the serve slow tick senses **ctx / age (from the transcript's FIRST
  message, so a serve restart can't reset it) / turn count** and knocks `self-rotate` at
  standing priority when any crosses its line (`hqWake.selfRotate{Ctx 0.75, Hours 12, Turns
  300, RepeatSec 1800, CheckSec 300}`; a 0 THRESHOLD disables that criterion alone). Same
  shape as the watermark — **only the act clears the debt**: a NEW agent session id, never
  the knock. Playbook v16 makes it unattended (board+KB current → hand off → `gtmux hq
  --rotate`, which types the agent's own `/clear`|`/new` so HQ never touches tmux and the
  role whitelist stands — and which HOLDS on a box not confirmed empty: a reset pasted onto
  a half-typed line submits THAT LINE as an instruction, which on 2026-08-29 cleared a live
  session. The guard is `dispatch.BoxEmpty`, the ONE answer to "may I type here?" for every
  writer; `check-design.sh` fails a new pane-writer that isn't declared). Deliberately NOT
  folded into `self-check`, which audits HQ's
  PRODUCTS silently at ≤1/h; this audits the JUDGE and must be heard. `gtmux doctor`'s
  `HQ conversation health` row shows the figures.
  **Wake DELIVERY is acked** (change `hq-wake-reliability`, `internal/hqnudge`): paste
  + Enter as separate steps, and a claim (`.txt` → `.sending` rename) is deleted ONLY
  on confirmation. Every terminal outcome is journaled (hq-action-journal): a confirmed
  batch as `gtmux:audit:wake-delivered` (id + full payload, once per batch), every drop
  as `gtmux:audit:wake-dropped` with its reason (evicted / unconfirmed / superseded);
  `gtmux send`/`reap`/`--rotate` and the sensor-observed HQ session chain journal
  likewise, and degradation emitters append to the JOURNAL — #647's fix, finished
  (retire-perception-spool then removed the spool copy layer entirely: the journal is
  the single stream, and `gtmux events --since-seq` warns about a sequence gap at read
  time). The ack is three layers (agent-drivers P2): the DRIVER RECEIPT
  first — the HQ session's own `UserPromptSubmit` carrying the batch `#id` (the hook
  records a wake batch's id as its event Summary; `hqwake.BatchID`) — then the screen
  read (id in history, not draft); an id still in the DRAFT is the precise
  swallowed-Enter verdict: the claim parks as `.stuck` and the next drain re-sends
  ONLY Enter (draft must be exactly the batch — whitespace and the row-edge chrome glyphs the draft extraction strips aside; text typed around it hands the batch back instead; bounded, never a re-paste, same
  id). Any error or missed ack requeues — and each unconfirmed attempt is recorded
  (`hq-nudge-attempts/`) so the next drain asks about THAT attempt's id (receipt, then
  screen) and closes just its entries if it arrived, even when they would go out next in
  a different batch; a wake a busy Codex HQ submitted late is closed, not re-pasted — a
  claim stranded >60s by a dead drainer is
  reclaimed, 3 unconfirmed deliveries raise a CRITICAL `wake-degraded` (control
  record + desktop notification — the alarm can't ride the broken channel). Delivery is therefore at-least-once: each
  batch ends with `#<id>`, stable across a re-send, and playbook v3 tells HQ to ignore
  a repeated id. The queue drains by class priority (decision > outcome > standing),
  caps at 8 lines per batch + 200 entries, and is flushed by a 3s serve fast tick
  (`OnFastTick`), not the 20s sampler. The HQ pane itself resolves via
  `internal/hqpane` — the `@gtmux_hq_home` pane option, then symlink-NORMALIZED
  cwd/start-path (a symlinked `~/.config` silently ate every wake before this); an
  unresolvable HQ seen within 2h HOLDS the wake instead of dropping it.
  **The distill spool has a second feeder** (change `hq-transcript-mining`, `internal/mine`):
  once a day the serve slow tick reads the agents' session logs (Claude Code, Codex, Kimi Code,
  Antigravity `agy`, gtmux's own opencode transcript) LLM-free from a byte watermark, subtracts what the machine wrote (tool output, harness blocks, wake lines,
  `gtmux send` payloads matched against the audit journal), and queues correction-shaped
  exchanges, positive standing preferences (`KindApproval`), and recurring tool errors as
  `source:"transcript"` LEADS alongside per-project focus (`TopProjects`) — `gtmux knowledge mine`
  runs it by hand, `--status` shows the ledger (`~/.local/share/gtmux/mine/`). Playbook v37+
  teaches the triage. Tests use synthetic logs only; nothing from a real session enters the repo.
  A self-check sensor raises a `self-check` trigger (idle/threshold/daily, ≤1/h)
  HQ acts on (carrying bounded `spot-check:` and `passive-omission:` hints when due);
  `internal/hqsurface` owns surfacing tiers, control-record names, `hqSchedule`
  (machine-enforced quiet hours and morning/EOD brief slots), and `hqProactive`
  (`gitWatch`/`prWatch`). Proactive HQ Phases 1–5 (`docs/design/PROACTIVE-HQ.md`) add
  first-class `Proposal` cards (`gtmux hq proposals`), VoI-gated dynamic pushes
  (`gtmux hq notify`), `EnforceCommanderYield` + `gtmux:audit:yielded` (`send --l2` /
  `reap --l2`), and SilentEvo harm-weighted dual-window advice calibration
  (`gtmux advice --harm` / `--omission`). `gtmux tasks` doubles as the **attention
  ledger** (free-text disposition + the `--pending` plate view; `--verbose` adds the
  disposition detail — the unwired tier/priority/surfaced/archive verbs were removed
  by slim-attention-ledger); `gtmux quiet
  [on|off|status]` tunes the surfacing threshold (a read-time gap CRITICAL is never
  quieted). HQ gates its OWN prints by the tier — CRITICAL/NORMAL print, QUIET is
  ledger-only.
  **HQ playbook is VERSION-TRACKED.** The templates live in
  `internal/hq/playbook/{en,zh}/`. The seeded `AGENTS.md` holds standing rules and
  links to versioned runbooks. Normal startup and rules-only refresh install the
  matching runbooks before a replacement entry and back up the old entry.
  Bump `hqPlaybookVersion` and update its fingerprint when changing either language
  or any bundled runbook. `LOCAL.md` stays user-owned. Claude can import it, while
  Codex reads it explicitly as directed by the entry. Startup preserves full
  legacy and separate personal policy for review. Upgrades leave board and
  knowledge records in place.
  `spawn`+`tasks`+`reap` = **verified dispatch** (`internal/dispatch`): `spawn`
  launches an agent (new session / `--pane` / `--worktree`), proxied by construction,
  and delivers a task with LAND-VERIFICATION (hook-event first via the #388 stream,
  hardened two-frame screen-read as fallback; a re-send interlock refuses a duplicate
  payload, `--force` overrides — but a delivery that ends `failed` DROPS its interlock
  record unless its Codex folded paste remains in the composer; that retry sends only
  Enter after matching the recorded payload and two draft frames). **No path ever
  writes into an unsubmitted draft**: every delivery reads the box first and refuses
  (`state:"refused-draft"`) when it holds someone else's text — a paste APPENDS, so
  delivering would submit their half-written line with your payload. The override is
  `Opts.ClobberDraft`, deliberately SEPARATE from the interlock's `Force`: serve sets Force
  on every `/api/send` (it has its own sendID idempotency), and merging them would leave the
  phone — a send from another device into a pane whose owner may be typing — unprotected.
  A fragment verdict on a hook-equipped pane where the paste DID land no longer clears the
  draft (the screen can't tell a short render from a short paste; the receipt judges).
  **The guard is scoped and fails OPEN** (its job is to protect a send, never block one):
  it runs ONLY when `Opts.HasComposer` — a KNOWN agent drives the pane (a vim/ssh/TUI pane
  has no composer, and reading one there returns the transcript as a "draft"); it reads the
  COLOR capture via `DraftOfColored` and needs TWO agreeing frames (a plain capture strips
  the SGR-faint markers, so Claude's ghost suggestion reads as a typed draft — shipped in
  v0.46.2, fixed v0.46.3, see TROUBLESHOOTING); and it PROCEEDS on everything it cannot
  judge — unreadable capture, copy-mode, no input region, our own text. Bounded at 2 reads
  + 1 poll interval, never loops. Full decision table in the `agent-dispatch` spec.
  `gtmux send` verifies by default (`--no-verify` opts out — that skips CONFIRMATION, never
  the draft guard); `POST /api/send` stays fast/unverified. `tasks` is the dispatch/needs-you
  ledger; `reap` safely reclaims a finished dispatch (worktree-clean + branch-merged
  gate, else report-only; `--snooze` to keep). See `openspec/changes/archive/2026-07-12-hq-dispatch`.

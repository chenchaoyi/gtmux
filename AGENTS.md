# gtmux — repo guide for coding agents

> Canonical repository instructions live in **`AGENTS.md`**. `CLAUDE.md` and `GEMINI.md` are thin `@AGENTS.md` import pointers enforced by `scripts/workflow_guard.py` — edit `AGENTS.md` only.

## Mandatory workflow (every agent harness — read before editing code)

1. **Branch & identity**: Work in a clean branch/worktree off `origin/main` (never commit to `main`). Use public author/committer identity (`python3 mobileapp/scripts/release-preflight.py --identity-only`).
2. **OpenSpec SDD lifecycle** (works in any harness — `.agents/skills/openspec*` for Antigravity `agy` / Codex / OpenCode / Kimi / Gemini / Cursor / Copilot; `.claude/skills/openspec*` for Claude Code; or direct CLI `npx --yes @fission-ai/openspec@2.2.0 <new|status|instructions|validate|archive>`):
   - **Non-trivial change** (new capability, new agent integration, new CLI command/flag, cross-surface behavior, or >3 packages / architecture change): **MUST** start with `openspec new change <id>` → write `proposal.md` (with `## Surfaces` covering terminal, menubar, phone, iPad, Web), `design.md`, `specs/` deltas, and `tasks.md` → validate with `npx --yes @fission-ai/openspec@2.2.0 validate <id> --strict` → implement → archive in the same PR with `npx --yes @fission-ai/openspec@2.2.0 archive <id> --yes`.
   - **Small change** (doc typo, localized bugfix, 1-sentence spec clarification): may edit `openspec/specs/<capability>/spec.md` directly and note the small-change rationale in the PR's `## OpenSpec` section.
3. **Test design before test code** (`docs/test/DESIGN-WORKFLOW.md`): Before creating or modifying any test file, record and review cases in `docs/test/designs/<change>.json`, seal it (`python3 scripts/test_design.py --seal-plan ...`), and **commit the sealed design first**. Then implement code & tests, map selectors in `docs/test/implementations.json`, refresh (`python3 scripts/test_design.py --refresh`), and verify PR commit ordering (`python3 scripts/test_design.py --pr-history --base <base> --head <head>`).
4. **Gates & PR**: Run `make check` and `./scripts/check-design.sh` (`CGO_ENABLED=0 go build ./cmd/gtmux`, English code comments, bilingual en+zh doc pairs, valid OpenSpec specs). Open PRs using `--body-file <path>` (never `--body "$(...)"`) filling out `## Surfaces`, `## OpenSpec`, `## Verification`, and `## Test design`.
5. **Mobile package delivery — ALWAYS dual-platform iOS + Android (`mobileapp/scripts/deliver-mobile-package.py`)**: Whenever a release/install ("发版安装" / "打包安装") includes non-version-stamp changes under `mobileapp/` or `shared/UsageWidgets/` since the previous release tag (check `git diff <prev-tag>..HEAD -- mobileapp/ shared/UsageWidgets/`), **automatically dispatch and deliver BOTH iOS (`ios-test-delivery.yml`) AND Android (`android-test-delivery.yml`) packages** — never skip mobile packaging just because no device is attached. Run `python3 mobileapp/scripts/deliver-mobile-package.py` for both `--platform ios` and `--platform android` to try direct local/wireless installation first (`idevice_id`/`ideviceinstaller` for iOS, physical non-emulator `adb` for Android) and verify readback version; when no target device is reachable, reuse valid `publication.json` or upload via `test-publisher.py` to `https://builds.ccy.dev` and **return both `https://builds.ccy.dev/install/...` links directly to the user in the private conversation reply** (`--audience user`), while using `--audience receipt` (URL token redacted) for HQ Relay receipts, logs, and Git (never print `BUILDS_*` publisher credentials anywhere).
6. **UI Craft discipline (`docs/design/UI-CRAFT.md`)**: Every Web, Mobile, or macOS UI change MUST obey `docs/design/UI-CRAFT.md` — 4px spacing with symmetric vertical padding around dividers (no `padding-top: 0` hugging a divider), `>= 14px` SVG stroke icons instead of bare Unicode triangles (`▸`/`▾`) for interactive fold controls, single-definition CSS ownership without distant higher-specificity overrides, opaque sticky headers, bounded desktop reading columns (`<= 960px`) & overflow-safe dialog grids, explicit hover/focus/active states, and multi-viewport visual verification before handoff. Machine checks run in `./scripts/check-design.sh`.

## Repo map (which twin is the deployed one — don't edit the wrong side)

| Path | Role |
|---|---|
| `cmd/gtmux` + `internal/` | the Go CLI core (cgo-free) — the single data source |
| `macapp/` | macOS menu-bar app (Swift/AppKit), core radar consumer (local serve or standalone CLI) |
| `mobileapp/` | shared iOS/iPad/Android app (bare RN, `com.gtmux.app`); Android native adapters and delivery: `mobileapp/ANDROID.md` |
| `relay-worker/` | **DEPLOYED push relay** (Cloudflare Worker, `gtmux-relay.ccy.dev`) — changes need `npx wrangler deploy` |
| `relay/` | Go **self-host reference impl** of the relay — NEVER deployed; keep payload shape in sync with `relay-worker/` |
| `tunnel-worker/` | **DEPLOYED tunnel provisioner** (Cloudflare Worker, `api.gtmux.ccy.dev`) |
| `download-worker/` | isolated Pages + R2 public release downloads; signed metadata and authenticated immutable publication; private operator config is not committed |
| `deploy/self-tunnel/` | self-host tunnel-server configs/docs (Caddy + chisel) |
| `api/contract.md` | v0 HTTP/SSE contract (serve ↔ apps) |
| `docs/design/` | the design authority (DESIGN/MOBILE/HANDOFF + research) |
| `docs/guides/` | the scenario guides (en+zh pairs, screenshots in `img/`, provenance in `img/SOURCES.md`) — ccy.dev renders them |
| `openspec/` | `specs/` = what IS built · `changes/` = in-flight only |
| `scripts/check-design.sh` | CI design/architecture conformance gate |
| `ops/` | untracked, operator-private (secrets/runbooks) — never commit |

Deliver server-local files with ordinary Markdown links to their real absolute paths.
An owner/full-scope paired viewer can open a verified public conversation link directly;
the server checks its exact session/home and snapshots the source on click. Code examples
and unlinked paths do not grant access. `gtmux artifact add FILE --session-id SESSION_ID
[--home-id HOME_ID]` remains available for fixed revisions or files outside transcript links,
and for compatibility with older servers. For a registered revision with a running local workspace, include both links from
`artifact add` in your reply: the App file reference and the credential-free HTTP preview
for Codex terminals on the host computer. Verify resolution before claiming delivery works;
users should not need to register an attachment. See
[conversation documents](docs/design/conversation-documents.md).

**gtmux** is a command center for tmux sessions and the agents in them. Two surfaces
over one Go core (gtmux-core is the single data source):

- **CLI** — `cmd/gtmux` (Go, **must stay cgo-free**). Commands: `opencode`, `agents`, `panes`,
  `digest`, `hq`, `quiet`, `capture`, `screenshot`, `knowledge`, `advice`, `usage`, `insights`, `limits`, `logs`, `events`, `resource`, `awake`, `overview`, `restore`, `focus`, `new`, `adopt`, `follow`, `transcript`, `spawn`, `route`, `codex`, `relay`, `tasks`, `reap`, `send`, `artifact`, `share`, `pair`, `attach`, `status`, `config`, `hook`,
  `serve`, `tunnel`, `devices`, `remotes`, `doctor`, `update`, `whatsnew`, `install`, `uninstall`. `attach` = the remote terminal client: `gtmux attach <host|pair-link|share-link>
  [%pane]` bridges a remote tmux pane's PTY to your local terminal over a WebSocket
  (`GET /api/attach`), raw passthrough; owner and paired devices only (a share link is
  refused: the bridge would reach the whole tmux session). See
  `openspec/changes/archive/2026-07-14-remote-terminal-client` + `docs/design/remote-attach-research.md`. Logic lives in `internal/`: the command layer is `internal/app` (CLI dispatch + thin command shims + spawn/send/serve/tunnel), over the extracted, compiler-enforced clusters — `internal/radar` (the pane-data KERNEL: the `agents`/`digest`/`usage` producers + their JSON shapes + `CurrentResource`/`PreflightResource`), `internal/hq` (the supervisor subsystem — the `hq`/`slowtick`/`selfcheck`/`distill`/`diskhygiene`/`tiergate`/`watchdog`/`tasks`/`events` files), `internal/dispatchbridge` (the tmux/events dispatch adapter), and the `internal/panefocus` pane-jump leaf. Import rule is strictly acyclic — `app → hq → {knowledge, mine, radar, dispatchbridge} → leaves`; **`hq` NEVER imports `app`**, nothing below `app` imports it (see openspec change `decompose-app-package`). **The knowledge base is its own leaf, `internal/knowledge`** (change `hq-knowledge-engine`, phase 1 — a pure move pinned by `internal/knowledge/testdata/golden`): the ledger, its verbs, render, pool, promotions and the API shapes live there; `hq` keeps only supervision (sensors, playbook, the `knowledge mine` verb and the capture banner as thin shims in `knowledgeshim.go`), and `mine` never imports `knowledge`. `internal/humanize` is the shared age formatter. `digest`+`hq` = the supervisor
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
- **Native menu-bar app** — `macapp/` (Swift / AppKit + `NSStatusItem` +
  `NSPopover` + SwiftUI). A pure **consumer** of the core: polls the authenticated loopback radar when
  serve is ready, falls back to `gtmux agents --json`, and shells out to `gtmux focus`. It's also the
  notification click target (`com.gtmux.menubar`; reopen → `gtmux focus --last`).

## Platform support

The cgo-free CLI/server supports macOS and Linux amd64/arm64; the native menu-bar app remains macOS-only. See platform compatibility in `docs/install.md` / `.zh.md`. Platform behavior belongs in adapters: `internal/userservice` (launchd/systemd), `internal/resource/host_*.go` + samplers, `internal/hostinfo/platform_*.go`, `internal/hostplatform` (capability facts), and `internal/terminal` (`headless.go`). Do not add growing GOOS branches to enrollment, routes, HQ or UI code. Future Unix support needs its own adapters and runtime tests, not merely another release target. Preserve per-user tmux identity and never restart agent work when updating serve.

## Build & verify

- Native/iOS verification and release tasks follow `docs/development-storage.md` (Chinese twin available): register paths/owners and space budgets, reuse compatible caches, and close authorized task-local storage after preserving evidence. Keep large build/dependency trees out of HQ knowledge/notes. Final handoff names every retained path, reason and next owner/review.

- CLI: `make build`. App: `make app` (Swift app + bundled CLI → `Gtmux.app`; outside CI, `macapp/build.sh` auto-selects a local `Developer ID Application` identity so reinstalling `~/Applications/Gtmux.app` preserves macOS Screen Recording/Automation TCC grants — never overwrite a Developer ID-signed installed app with an ad-hoc build; pass `GTMUX_ALLOW_ADHOC=1` only for disposable test artifacts).
- **Run the gate before every commit** (same as CI): `make check`
  (= gofmt + `go vet` + staticcheck + `go test -race` + publisher/CI/test-design/design checks). For the app:
  `cd macapp && swift build -c release`. For the **mobile app**, the equivalent
  one-command gate is `cd mobileapp && npm run check` (= `tsc --noEmit` + `eslint .`
  + `jest --ci`; 0 errors required, eslint warnings tolerated) — same three checks
  CI's `mobile` job runs. The release tag gate also runs `make check` (not a weaker
  `go test`), so a tag can't ship a regression a PR would have caught.
- macOS UI automation: target the full path of the intended installed `Gtmux.app`, not only `com.gtmux.menubar`. `macapp/build/Gtmux.app` is an ignored build output with the same bundle ID and may be older. Check bundle version and running executable path; duplicate bundles do not prove duplicate running apps. Treat an AX/tool timeout separately from identifier ambiguity; do not delete builds or reset permissions to guess at a fix.
- Physical iPhone acceptance: read `mobileapp/e2e/REAL-DEVICE.md` before choosing screenshot/automation tools. Preserve pairings and use isolated WDA resources; screenshots, AX checks and VoiceOver speech are separate results.
- The CLI MUST stay cgo-free — `CGO_ENABLED=0 go build ./cmd/gtmux` must pass.
  Only the Swift app is native; nothing in `internal/` may pull in cgo.
- Release: push an annotated tag `vX.Y.Z` whose message contains contiguous, non-empty `user:` and `user-zh:` What's New blocks (verify locally before tagging with `python3 scripts/macos_release_source.py --check-notes <file>`; `release.yml` fails closed without both blocks or passing `main` push CI) → goreleaser ships the CLI tarballs and a macOS
  job runs `macapp/build.sh` to ship `Gtmux-<v>-macos.zip`. CI builds the app
  but **can't see the menu bar** — smoke-test on real macOS before trusting a tag.
- **Signing & notarization:** outside CI, `build.sh` auto-detects a local
  `"Developer ID Application: …"` keychain identity (preferring the team of an
  installed `Gtmux.app`) for a STABLE signature (hardened runtime; TCC grants persist
  across updates). Pass `GTMUX_SIGN_ID="Developer ID Application: …"` to pin one, or
  `GTMUX_ALLOW_ADHOC=1` / `GTMUX_SIGN_ID=-` for an explicit ad-hoc build (CI builds
  without `GTMUX_SIGN_ID` remain ad-hoc; ad-hoc apps are Gatekeeper-blocked on other
  Macs → needs `xattr -dr com.apple.quarantine`). Set `GTMUX_NOTARY_KEY`/`_ID`/
  `_ISSUER` (App Store Connect API key) OR `GTMUX_NOTARY_PROFILE` (keychain) to
  **notarize + staple** — then it opens on any Mac with no quarantine dance. **CI
  does this automatically when the release secrets are set** (`release.yml` app job
  imports the cert into a throwaway keychain): `MACOS_CERT_P12` (base64 .p12),
  `MACOS_CERT_PASSWORD`, `MACOS_NOTARY_KEY_P8` (base64 .p8), `MACOS_NOTARY_KEY_ID`,
  `MACOS_NOTARY_ISSUER` (the signing identity is auto-derived from the cert). **This
  is the primary path** — a **tag push with the secrets missing FAILS the app job**
  (it won't silently ship ad-hoc or drop the app). `make app-release` from a Mac is a
  manual fallback only. One-time setup: `docs/release-signing.md`.
- **Mac App Store is NOT a viable target as built:** the app shells out to
  `gtmux`/`tmux`/`osascript` and reads `~/.local/share/gtmux`, `~/.tmux/…` etc.,
  none of which survive the App Sandbox MAS mandates (and there's no entitlement
  for "drive tmux / control arbitrary terminals"). Ship **Developer ID + notarized
  direct distribution**; MAS would require a sandbox-compatible rearchitect.
- Workflow: branch → PR → CI green → squash-merge → tag. Don't commit to `main`.
- **Public task commits:** run `python3 mobileapp/scripts/release-preflight.py --identity-only` before publishing; use the project public or a GitHub no-reply author/committer for the operation. Never silently change shared/global Git identity or claim a ref deletion erases already-published metadata.
- **Release preparation:** use `mobileapp/scripts/set-version.sh --version X.Y.Z` to stamp a future version without creating a temporary tag. Before the first release PR, run `python3 mobileapp/scripts/release-preflight.py --version X.Y.Z --platform ios --platform android` for the platforms actually selected (`--platform none` for CLI/Mac only). Android notes stay independent. See `docs/release-process.md` and its Chinese twin for retrieval and timing.
- **Release scope check:** before preparing a release, list the changes requested in
  the current conversation and their PR/merge status. Include every authorized change
  in that release; do not silently narrow the scope to the current branch or leave a
  requested UI change in an open PR. Merge and verify those changes before tagging or
  building the deliverable. CLI/Mac-only releases MUST skip phone rebuilding when
  iOS inputs are unchanged; version stamps alone are not a mobile change. Use
  `mobileapp/scripts/delivery-scope.py` before hosted or local release-test delivery;
  see `mobileapp/DISTRIBUTION.md` for the baseline and explicit-preview boundary.
  When mobile UI changes are included, build and deliver the
  signed phone package from the final release commit; a CLI/Mac tag alone is incomplete.
  Report the mobile package's version, build and installation/publication status
  separately from the CLI/Mac release, and disclose any actual blocker.
- **Phone test delivery:** when an authorized release includes a phone test package,
  **try direct wireless installation first** on the intended, previously paired
  network device (`idevice_id -n`, installer `-n -u <one-UDID>`), then read back the
  installed version. If discovery/connection fails, publish the registered-device
  Ad Hoc IPA through the independent ccy.dev uploader and deliver a scoped Safari
  installation link; do not repeatedly ask the user to choose or wait for USB.
  An explicit Safari-flow test goes straight to publication. Reuse the same validated
  IPA. Prefer the opt-in `ios-test-delivery.yml` hosted build/publication once its
  protected environment has been reviewed and a real run verified. A new Mac then
  only triggers Actions and privately retrieves the encrypted result; no signing or
  publisher credential transfer is needed. This public repository never exposes raw
  IPAs, profiles, installer URLs or private logs as artifacts. The workflow stays
  disabled until explicit credential/environment setup; ordinary PR/fork checks need
  no release secrets. Until enabled, use the local fallback and existing private
  publisher configuration. On another machine, preflight
  before archiving: `mobileapp/scripts/test-publisher.py check` supports local/CI
  settings, XDG defaults and an explicit configuration path. Git/HQ does not transport
  credentials; use only an existing verified SSH or authorized secret channel for
  one-time import, never assume the original Mac's paths or connectivity. The adapter
  delegates to a locally selected ccy.dev uploader and keeps stdout/stderr private.
  Local readiness is not proof of remote authorization or Apple signing.
  Routine uploads need no ccy.dev
  code change, PR or redeployment, and no new bucket/credential per release.
  App Store/TestFlight stays a separate flow. Store preparation uses `docs/appstore/preparation.md`
  and its Chinese twin: pre-upload package verification, resumable hosted assets,
  independent ASC readback and a user-only final Submit step.
  `docs/appstore/accessibility.md` / `.zh.md`: EVERY Store submission needs a private
  candidate package/version/build-bound review, separate iPhone/iPad evidence and
  current PUBLISHED declaration readback. `asc-preparation.rb status|assets` requires
  it; unchanged answers still need review. Do not infer VoiceOver support from labels
  or CI. New claims wait for the exact live build; retain an owner/follow-up and run
  `asc-accessibility.rb live-status` after manual ASC publication. The optional URL
  can stay empty; public CI only tests synthetic data, never publishes declarations.
  See `mobileapp/DISTRIBUTION.md` and its Chinese twin for signing, publication, retry,
  disk-space and acceptance requirements. A package published or a link downloaded
  is not a phone installation; a user-confirmed installation is not proof of retained
  pairing, APNs, Live Activity, iPad layout or VoiceOver. Record each result separately.
- **Every release tag MUST carry a `user:` block in its tag message** — the lines
  `gtmux update` prints after installing and `gtmux whatsnew` lists. Write them for the
  USER (what moved that they'd notice), not as commit subjects; goreleaser copies the tag
  body into the release, and the CLI reads it back **from the GitHub RELEASE body, not the
  local tag** — so a botched line can be repaired with `gh release edit <tag> --notes-file
  <path>` (run it INSIDE the repo; from anywhere else it fails with "not a git repository")
  without rewriting the tag. **Keep every bullet on ONE line**: the reader renders the block
  line-by-line, so a wrapped bullet ships as two bullets, the second one starting mid-sentence
  (v0.53.0 did exactly that). **Both `user:` and `user-zh:` blocks are required** (`release.yml`
  and `python3 scripts/macos_release_source.py --check-notes` fail closed if either block is
  missing or empty): the CLI serves the block matching the reader's language (`GTMUX_LANG`)
  and falls back to the other on historical single-block tags. Blocks may appear in
  either order; each ends at a blank line, a `#` heading, or the other block's marker.

  ```
  git tag -a v0.40.0 -m "v0.40.0 — <one-line dev summary>

  user:
  - spawn --title now names the session
  - restore returns you to the window you were on

  user-zh:
  - spawn --title 现在会命名会话
  - restore 会把你带回原来的窗口
  "
  ```
- **git-ops footgun:** never build a `gh pr create` / `git commit` body via
  `--body "$(cat <<'EOF' … EOF)"` or `-m "$(…)"` when the text contains backticks —
  the `"$(…)"` re-enables command substitution, so `` `gtmux serve` `` in prose gets
  **executed** (this once spawned a rogue serve that squatted :8765). Use
  `--body-file <path>` / `git commit -F <path>` instead. After a PR-create that
  warned/errored, `ps aux | grep 'gtmux serve'` and kill strays.
- **Debug/release pitfalls live in `docs/TROUBLESHOOTING.md`** — a living checklist
  (duplicate-serve pairing bug, QUIC-blocked tunnel, relay-redeploy, etc.). Consult
  it when pairing/push/release misbehaves, and **append a new entry whenever a
  footgun costs real time** (symptom → root cause → must-check).

**Recovery maintenance:** changes to test-delivery signing, upload credentials, workflow inputs
or expiry dates must update both `mobileapp/DISTRIBUTION` language versions and the
operator's private recovery guide, manifest, reminders and encrypted backup. Verify
recovery by decrypting and comparing files; keep the outer decryption key separately.
An exported reminder is not a scheduled reminder, and a local backup is not offsite.

## Deploy — where each artifact ships (DON'T FORGET)

Six artifacts, **four different delivery paths**. A code change isn't "shipped"
until the right one runs:

| Artifact | Ships via | Command / notes |
|---|---|---|
| **CLI** (`gtmux`) | git tag `vX.Y.Z` → `release.yml` (goreleaser) | tarballs + Homebrew. Users get it with `gtmux update` / curl `install.sh`. |
| **macOS app** (`Gtmux.app`) | git tag → `release.yml`'s **app job** signs+notarizes+uploads+casks it in CI (the primary path, once the 5 signing secrets are set — see Signing below; a tag with the secrets missing now **fails the job** rather than shipping ad-hoc). `make app-release` from a Mac is a **manual fallback** (CI outage/hotfix). | `Gtmux-<v>-macos.zip` + Homebrew cask → `/Applications` by default (unless Homebrew’s app directory is overridden); the install script uses `~/Applications`. |
| **Mobile app** (`com.gtmux.app`) | **NOT a git tag** — separately signed development build or Ad Hoc archive. Release test delivery: `mobileapp/DISTRIBUTION.md` → reachable paired phone over the network first → otherwise the existing ccy.dev uploader and Safari link; routine uploads require no ccy.dev PR/deployment. The command below is the development-build path. `set-version.sh` ARCHIVES the store notes under the stamped version in `mobileapp/release-notes/` (only when they changed — most stamps cross a CLI-only version) and regenerates `src/releaseNotes.ts` from that archive, which is what the in-app What's New popup renders (it must show EVERY version a user skipped, so the per-release-overwritten store metadata cannot be the source). Edit the store notes, then re-run it; `check-design.sh` regenerates and diffs, so drift is a red build. **Run that gate AFTER the stamp, never before** — before it, the old version is compared against its own notes and passes, so a release whose app CHANGED but whose notes did not sails through locally and fails in CI (v1.0.3 did exactly this). The check fires on the app's source hash, not on your judgement of whether the change was big enough to mention. | `cd mobileapp && bash scripts/set-version.sh` then (pods: `bundle install && cd ios && bundle exec pod install` — Ruby from `mobileapp/.ruby-version` via rbenv, never a global `pod`; a new Xcode also needs `xcodebuild -downloadPlatform iOS` once, see TROUBLESHOOTING "Setting up a Mac to build the phone app") `xcodebuild -workspace ios/GtmuxMobile.xcworkspace -scheme GtmuxMobile -configuration Release -destination 'generic/platform=iOS' -derivedDataPath ios/build/dd DEVELOPMENT_TEAM=2337SY8FRT CODE_SIGN_STYLE=Automatic MARKETING_VERSION=<v> APS_ENVIRONMENT=development -allowProvisioningUpdates build` → `ideviceinstaller -n -u "${TEST_DEVICE_UDID:?select the paired network test device}" install <app>` (libimobiledevice, `brew install ideviceinstaller`; it goes through the installation service, which needs NO developer disk image and works on a LOCKED phone). **Build for `generic/platform=iOS`, NOT for the device's udid**: a udid destination makes xcodebuild wait for the device to become *ready*, which mounts the developer disk image, which fails on a LOCKED phone (`kAMDMobileImageMounterDeviceLocked`) — 2026-09-03 that cost a build and a wrong instruction to go unlock the phone. **`xcrun devicectl device install app` is NOT locked-safe either**: it mounts the DDI on demand, so it only works while the image is already mounted (`devicectl device info details` → `ddiServicesAvailable: true`); after an iOS update or reboot it is not, and 2026-09-15 the same wrong instruction went out a second time. Compiling and signing never need the device attached; installing never needs it unlocked — if a tool asks, change the tool, not the commander. Embeds the `GtmuxWidget` + `GtmuxNotificationService` app-extension targets (wired by the `ios/add_*.rb` xcodeproj scripts). **`APS_ENVIRONMENT` controls the aps-environment entitlement AND the reported push env: a dev device build MUST pass `=development` (→ sandbox APNs, matching the dev signing); an Ad Hoc distribution or App Store/TestFlight archive uses `production` (Ad Hoc export also needs a distribution profile). The app reads it back (LiveActivityModule `apnsEnv` constant from `Info.plist APNS_ENV`) and reports it at push-register so ONE relay routes per token.** |
| **Push relay** (`gtmux-relay.ccy.dev`) | **the LIVE relay is the Cloudflare Worker `relay-worker/` (TS)** — NOT the Go `relay/` (that's the self-host reference impl) | `cd relay-worker && npx wrangler deploy` (wrangler is OAuth-logged-in). **Per-token APNs env:** each push intent carries `env` (`sandbox`/`production`) that the device reported at register (via serve's `DeviceToken.Env`/`PushIntent.Env`), so ONE relay serves dev + App Store; `APNS_ENV` is only the fallback for env-less (old) tokens. (The Go reference also honors per-token env; its global value is the fallback.) **Keep `relay-worker/src/index.ts` and `relay/apns.go` in sync on payload SHAPE, and REDEPLOY the Worker** — editing only the Go one changes nothing live. |
| **Tunnel provisioner** (`api.gtmux.ccy.dev`) | Cloudflare Worker `tunnel-worker/` | `cd tunnel-worker && npx wrangler deploy`. See `docs/design/remote-access-tunnel.md`. |
| **User docs + guides on the site** (`ccy.dev/projects/gtmux/…`) | the ccy.dev repo's sync script, run **after each release**: it pulls this repo's user docs and `docs/guides/` (with `img/`) **as of the latest release tag** | run the sync in the ccy.dev repo, then deploy the site. A doc merged here is not on the site until the next release's sync; the guide URLs stay `/projects/gtmux/guides/<slug>`. |

Corp-network caveat: `api.cloudflare.com` is intermittently TLS-reset from the
office — wrangler calls may need a retry (see `docs/design/remote-access-tunnel.md`).

## Spec-driven development (OpenSpec)

This repo uses **OpenSpec** for spec-driven development. `openspec/specs/`
holds the current capability specs (the source of truth for what IS built);
`openspec/changes/` holds in-flight change proposals. For any non-trivial
feature, **propose a change first**, implement against it, then sync/archive:

- **Shared `.agents/skills/` & `.claude/skills/`** (Antigravity `agy`, Claude Code, Codex, OpenCode, Kimi, Gemini, Cursor, Copilot): `/openspec`, `/openspec-propose`, `/openspec-apply-change`, `/openspec-sync-specs`, `/openspec-archive-change`, `/openspec-explore`.
- **Any harness (direct CLI)**: `npx --yes @fission-ai/openspec@2.2.0 new change <id>` → `status` / `instructions` → `validate <id> --strict` → `archive <id> --yes`.
- Refresh cross-harness skills when bumping the pinned OpenSpec version (materializing regular files in `.claude/skills/` because CI forbids symlinks): `npx --yes @fission-ai/openspec@2.2.0 init --scope project --tools agents --no-animation && rm -rf .claude/skills/openspec* && cp -R .agents/skills/openspec* .claude/skills/`.

Keep specs aligned with the code: when behavior changes, update the relevant
`openspec/specs/<capability>/spec.md`. Capabilities are backfilled for the major
existing features (agent-radar, terminal-jump, notifications, menu-bar-app,
env-doctor, session-restore, remote-access, push-notifications, mobile-app).

### Test design before test code

Follow `docs/test/DESIGN-WORKFLOW.md` and `docs/test/TEST-PLAN.md`.
Record observable cases and review them before implementing or changing tests. Commit
sealed design records in `docs/test/designs/` first; only then change tests and map
them in `docs/test/implementations.json`. Update the source catalogue and case index.
PR CI checks commit order as well as seals and mappings; main validates the resulting
snapshot after squash. These checks do not replace semantic review. Existing catalogue
entries are a migration baseline, not invented historical review or pass evidence.
Capture/diagnostic tools are explicit manual entries, not ordinary regression passes.

### RULE — spec ⇄ code ⇄ test consistency (REQUIRED; part of "done")

A 2026-07-12 audit found docs/specs/tests drifting from the code (e.g. the
`self-hosted-tunnel` change was fully implemented — `internal/app/tunnelself.go` —
yet its `tasks.md` sat at 0/14 and it was never archived). To stop that drift, a PR
that changes the **observable behavior of a spec'd capability is NOT done** until,
in the **same PR**:

1. **Spec updated** — edit the relevant `openspec/specs/<capability>/spec.md` (small
   change) or land it via an `openspec/changes/<id>` proposal (non-trivial). A
   behavior change with no spec delta is incomplete.
2. **Tests updated** — add/adjust the test(s) that pin the new behavior (Go
   `*_test.go` / mobile jest / e2e). "It builds" is not coverage.
3. **Docs/memory corrected** — any doc, memory, or `AGENTS.md` line that cites the
   changed file / flag / behavior is fixed in the same PR. No stale references.
4. **CLI surface documented (usage/docs drift)** — a NEW or RENAMED command must be
   reflected everywhere a user or reader looks, in the same PR: the `AGENTS.md` command
   list (**enforced** — `check-design.sh` fails a dispatched command that isn't listed;
   add genuinely-internal ones to its `HIDDEN` allowlist), the **command table**
   (`internal/app/helpdata.go` — one entry with its group, both language halves, whether
   it writes, and each flag's values/ceiling/companions; `help.go` renders it as the
   screen, as that command's own `--help`, and as `gtmux --help --json`, and a Go test
   fails a dispatched command missing from it), a `## gtmux <cmd>` section in
   `docs/cli.md`, and — if it adds/changes an HTTP surface — `api/contract.md`. (This
   rule exists because `attach` once shipped absent from the usage + `docs/cli.md`.)
5. **Docs conformance (enforced, with a stated boundary)** — `check-design.sh` now also
   checks the docs claims that HAVE a machine-readable source: every wake class must be
   taught in BOTH `docs/cli.md`'s class table and the seeded playbook (a class taught in
   neither is a knock HQ's charter never mentions — `usage·warn` and `stuck·waiting` did
   exactly that for months); retired tokens must not return (each denylist entry names the
   change that retired it; `openspec/changes/**` is excluded so a proposal can quote what
   it retires). Doc examples of code-generated formats are marked
   `<!-- gtmux:rendered <id> -->` and compared against the real builder by
   `internal/docs` — `make docs-fix` rewrites them; never hand-copy a rendered line.
   **The boundary is part of the rule:** none of this checks whether prose is TRUE. "The
   `done` wake fires for any session" is a sentence no grep can falsify, and a green gate
   is NOT a reviewed doc — that judgment stays a reviewer's, exactly as before.

**Historical consistency (the spec lifecycle is not optional).** propose →
implement → **sync-specs + archive-change**. The moment a change in
`openspec/changes/` is implemented + merged, ARCHIVE it (same PR, or the very next),
and keep its `tasks.md` checkboxes truthful as you go. Invariant: `specs/` = what IS
built · `changes/` = ONLY truly in-flight work · `changes/archive/` = the audit
trail. An implemented change left in `changes/` (or unchecked tasks over shipped
code) is exactly the drift we are eliminating. **The PR that finishes a change archives
it** with `npx @fission-ai/openspec@2.2.0 archive <id> --yes`, which also applies its
spec delta. Never write "open a PR / wait for CI / merge" as a task: the PR doing the
work can never tick it, and on 2026-10-03 that one line had left 6 merged changes sitting
in `changes/` with their deltas never synced. One feature, one change: implementing a
designed change under a NEW change id orphans the old one (`hq-move-between-macs`).
**Device or live-app acceptance is not a task either.** Archive when the code merges, and
write what was NOT verified (a real iPhone, a live cmux, an iPad build) under an
`## Acceptance` note in `tasks.md` and in the PR. A problem found later is a new fix
change. Holding a merged change open for acceptance kept three shipped features out of
`specs/` for weeks; `specs/` must equal what shipped, verified or not.

**Enforced:** `scripts/check-design.sh` (CI's "design + architecture conformance"
step) runs `openspec validate --specs --strict` (a malformed/broken spec fails the
build like a red test) AND the **command-docs drift check** — every command dispatched
in `internal/app/app.go` must appear in the `AGENTS.md` command list (minus the `HIDDEN`
allowlist), and `docs/cli.md` must not document a command that no longer exists. It
also fails an in-flight change whose tasks are all checked (archive it) and any unchecked
PR/CI/merge step in a `tasks.md`.
Validation only proves the spec is well-formed and the command registry is complete;
the spec-matches-behavior, "worth a curated usage/cli.md entry", and the rest of archive
hygiene (a change whose code merged in a PR that never touched it) stay a **review-gate
checklist** (a reviewer confirms them before squash-merge — they can't be fully automated).

## Conventions / invariants

- **Contracts (don't break):** the `gtmux agents --json` schema (incl. the
  additive optional `role` field) + the `gtmux digest --json`/`GET /api/digest`
  shape (incl. the additive `sense: driver|partial|screen` perception tier,
  agent-drivers) + `gtmux usage --json`/`GET /api/usage` (usage-watch); resolve
  `active`, `waiting`, `last-finished` and `notify` against the active storage layout
  (see `docs/design/state-storage-lifecycle.md`). Notifications use the shared
  agent icon cache. Preserve legacy artwork still referenced by queued notifications. Hook events
  `Stop`/`Notification`/`UserPromptSubmit`; bundle id `com.gtmux.menubar`. The
  hook→app **notify queue** (`internal/notify` writes JSON; macapp
  `NotificationManager` drains & posts) is the notification channel — there is no
  terminal-notifier/osascript fallback (notifications need the app running).
- **i18n:** every user-facing string is en+zh via `internal/i18n` and `GTMUX_LANG`.
- **PR REVIEWS ARE ENGLISH.** Write review summaries, inline review comments and
  follow-up review replies in English, even when the user conversation is in Chinese.
  Keep documentation changes in their English/Chinese pairs; bilingual documentation
  does not make PR reviews bilingual. See `docs/ci.md` → Review language.
- **USER DOCS ARE BILINGUAL, and both halves ship in the same PR** (2026-09-06). The pairs
  are `README.md`/`README.zh.md` and, under `docs/`, `cli`/`phone`/`install` × `.md`/`.zh.md`.
  A change to one half without the other is an incomplete change, the same way a behavior
  change without a spec delta is. Write the Chinese, do not translate it: no translationese,
  no padding — Chinese is denser, so the twin is usually SHORTER than the English, and a
  sentence that only makes sense as a translation of an English sentence is a defect.
  **The boundary:** `docs/TROUBLESHOOTING.md` and `docs/release-signing.md` are maintainer
  logs, not user docs, and stay single-language on purpose — they change constantly and
  nobody reads them to learn the product. If you add a new USER doc, it is born as a pair.
  The scenario guides under `docs/guides/` are user docs too (`check-design.sh` pairs them).
- **Documentation ownership** (2026-10-08): this repo is the ONE source of user documentation —
  the README pair, the user docs under `docs/`, and the guides in `docs/guides/` (frontmatter
  `title`/`description`/`order`, no `# ` H1 in the body, images `img/<slug>-<frame>-<en|zh>.jpg`; the
  site depends on that layout). ccy.dev renders them from a release tag, or a reviewed immutable main commit for
  documentation-only updates, and owns only its landing, privacy, support and Direct pages. Fix a guide here, never on the
  site.
- **DESIGN DOCS ARE BILINGUAL TOO** (2026-09-13; they were Chinese-first before). Every
  `docs/design/<name>.md` is English with a `<name>.zh.md` twin, same rule as user docs:
  both halves in the same PR, written not translated, the § numbering and file paths kept
  identical so a cross-reference works from either half. Dated logs — a file whose name
  carries its date or that records one review (`ITERATIONS-2026-06`, `AUDIT-2026-09-07`,
  `REVIEW-mobile-01`, `HANDOFF-mobile-2026-06`, `DECISIONS-FOR-CCY`, `RESEARCH-prior-art-2026-06`)
  — are history, not authority, and stay single-language; `check-design.sh` lists them.
- **CODE IS ENGLISH.** Comments, identifiers and commit messages are English: the readers
  are contributors, users reading source from an issue, and coding agents, and a file that
  switches language mid-way is worse than either. Chinese lives where it already does — the
  `.zh.md` halves, user-facing strings, PR descriptions and the board. A comment may QUOTE
  Chinese verbatim — the commander's report, a product string, a pane name — inside
  quotation marks (「」 or ""), glossed once; it may not be written in Chinese.
  `scripts/check-comment-language.py` (run by `check-design.sh`) fails Chinese prose in a
  comment and lets a quote through.
- **Scope (decided):** gtmux focuses on the **tmux + agent** workflow. Its rich
  view/control surface is **tmux-only** (`agents` scans `tmux list-panes`; focus &
  send need a pane). **Non-tmux ("native") agent sessions are now SENSED**
  (read-only): a hook that fires with no `$TMUX_PANE` records the session by id in
  `internal/native`, and the radar shows it as a `source:"native"` row — sense-only
  (no view/jump/send), in the menu-bar's "Elsewhere / 不在 tmux" category. Resumable
  non-Codex sessions can be **adopted into tmux** (`gtmux adopt <session_id>` resumes
  the conversation in a fresh tmux session). Native Codex uses separate creation
  metadata and unconfirmed current control; configured-home/thread identity scopes
  reading and permissions. Verified Codex public conversations can be read without
  resuming them. HQ follow, notifications and knowledge retention require explicit
  per-conversation consent. Codex Move is unavailable until exclusive handoff is
  verified. See `openspec/specs/native-agent-sessions` and
  `docs/design/codex-client-lifecycle.md`. Still OUT of scope: a live screen/preview or
  in-place input for native sessions, and detecting agents that install **no** gtmux
  hook (no hook = no signal). The per-terminal tab-title scanner (needed for native
  *jump*) remains deferred — `source/terminal/tab` + `focus --terminal/--tab` are
  latent groundwork for it.
- **Terminal coupling** goes through the `internal/terminal.Terminal` interface
  (`FocusTab`/`IsViewing`/`OpenWindow`/`SpawnTabs`); `internal/ghostty.Driver`,
  `terminal.iterm2`, `terminal.cmux`, and `terminal.warp` are the impls (cmux
  uses its AppleScript dictionary for exact panel focus and workspace creation
  (its CLI socket can reject menu-bar callers); detect `CMUX_WORKSPACE_ID`
  before its `TERM_PROGRAM=ghostty`;
  Warp is BEST-EFFORT: no
  AppleScript dictionary — focus = `warp://session/<uuid>` when gtmux's own
  attach recorded the uuid into the tmux session env, else app-activate;
  restore/new via launch configs; its macOS process name is `stable`). `terminal.Active()` resolves the host
  driver via `detect.go` (`GTMUX_TERMINAL` override → `$TERM_PROGRAM` → tmux
  client process ancestry → Ghostty fallback). Callers
  (`focus`/`restore`/`new`/`hook`) use `terminal.Active()`, never a terminal
  package directly (except the still-deferred native `ghostty.FocusTerminalTab`).
  The radar side (`agents`/`overview`/notify) is tmux-only and terminal-agnostic.
  **iTerm2 gotchas (verified on real iTerm2):** the AppleScript target is
  `"iTerm"` (NOT `"iTerm2"` — that loads no scripting dictionary), the macOS
  *process* name is `"iTerm2"`, and the iTerm session `name` carries the tmux
  title (often suffixed `" (tmux)"` → drivers prefix-match). iTerm2's AX window
  title is empty, so `IsViewing` asks iTerm directly (`frontmost` + current
  session `name`) instead of System Events. Add new terminals as drivers
  (kitty/WezTerm/Apple Terminal feasible; Alacritty not — no tabs/scripting) — see
  `docs/design/multi-agent-multi-terminal.md`.
- **Verifying the status item / popover on macOS** (screen capture is
  permission-blocked): query the accessibility tree, e.g. `osascript -e 'tell
  application "System Events" to get count of menu bar items of menu bar 1 of
  (first process whose name is "GtmuxBar")'`; or run the binary directly with
  `GTMUXBAR_DEBUG=1` (logs to stderr).

---

## gtmux 设计规范（必读 —— 后续每次 UI 迭代都必须遵循）

gtmux 是一个产品、**五种形态**（终端含远程 attach · 菜单栏 · 手机 · iPad · Web），共用同一个核心和同一套
状态语言。**改动任何 UI 前，先读对应权威设计规范，并严格遵循；不得擅自偏离。** **每个改用户可见行为的
OpenSpec 提案必须带 `## Surfaces` 一节，逐条说明五种形态各是什么（做了 / 不适用及原因 / 留给谁）**——
`check-design.sh` 查在途提案里五个名字齐不齐，判断对不对留给评审。规矩、原因和防偏移的结构见
`docs/design/SURFACES.md`（2026-09-12：iPad 分栏做了一半就延后，两个月里雷达的每次改动都只落在手机上）。

- 改 **iPad 形态**（regular 壳：侧栏 + 主区、键盘、多任务）→ `docs/design/MOBILE.md` §5 + change `ipad-universal-app`；
  手机与 iPad 是同一份实现加 prop，`mobileapp/src/screens/shellDrift.test.ts` 读源码守着。

- 改 **菜单栏 app**（`NSStatusItem + NSPopover + SwiftUI`）→ 先读 `docs/design/DESIGN.md`。
- 改 **移动端 app**（bare React Native，`mobileapp/`）→ 先读 `docs/design/MOBILE.md`。
- **接入一个新 coding agent**（或迭代已有的）→ 先读 `docs/design/agent-onboarding.md`（支持分层、身份唯一来源 `internal/agents` 注册表、逐步流程 + 踩坑清单）。
- **词要分清（2026-09-14）**：「知识库」只指 `~/.config/gtmux/hq/knowledge/`（台账 + 渲染出的主题文件 + `promotions/` + `tools/`）；`LOCAL.md`、`AGENTS.md`、`notes/board.md` 都不是知识库。这四样合起来叫 **HQ 的档案（records）**，即 `gtmux hq --export / --import / --records` 处理的整个家目录；旧词「记忆 / memory」已弃用（`--memory` 仅作别名）。定义原文见 `docs/design/knowledge-layers.md` 开头。
- **动 HQ 的知识库 / 章程 / `LOCAL.md`**（或想弄清一条经验该落在哪一层）→ 先读 `docs/design/knowledge-layers.md`（三层归属、`promote → land` 的出口、以及「该进代码的那一类」为什么目前只靠自由文本区分）。要改分类、分发或蒸馏规则，再读 `docs/design/knowledge-engineering-research.md`（九种业界做法的对照与取舍：种类 / 出处 / 读者三条轴，借 lint、近邻预分组、渐进披露；不借 PARA、向量库）。
- 落地总入口 / 顺序 / 验收 → `docs/design/HANDOFF.md`；可视参照 `docs/design/mockup/`。
- 以上每份都是英文正本 + `.zh.md` 中文半份（2026-09-13 起），读哪一半都行，改要两半一起改。

要点（各形态统一）：

- **「等你输入」= 仅 `waiting`（红）；`working`（蓝）永不等输入。** 结构化 `1/2/3` 回应只挂 waiting。
- **状态语言三重编码**（色+形+字形），全表面统一：waiting=红方块·双竖线 / working=青圆·静态加载环 /
  idle=绿圆·✓ / running=灰圆·点。颜色**只**表达状态，状态色用权威值（见下方「代码位置对照」/
  `mobileapp/src/ui/theme.ts`）。
- **层级**：waiting 响、idle 静。分区顺序 needs-you→working→idle→running。
- **agent 身份**图标:官方图标**内置在 `assets/agent-icons/<key>.png`**(嵌入二进制,`gtmux update` 随发,三端统一从这里取,开箱即显示),仅用于**标识对应 agent**(nominative use),来源与授权逐条记在 `assets/agent-icons/SOURCES.md`;已装官方桌面 app 时仍可用系统真图标,都取不到才回退中性单字标。**gtmux 自身不绘制任何第三方商标**;这是「仓库不放第三方商标」的**明确例外**(见 `assets/agent-icons/SOURCES.md`)。
- **双语** en/zh（跟随 `GTMUX_LANG` / 设备语言），CJK 不换行用省略号；语言三态（跟随系统/EN/中文）即时生效。
- **动效最小**：agent 状态环遵循 DESIGN §10，空闲零动画。App 读取中的加载提示统一使用固定三方块、品牌蓝依次平滑移动；不整体闪烁或旋转 logo，遵循减弱动态效果和前后台状态。
- **视觉克制**：无彩虹渐变、无彩色发光阴影；文案平实、禁止营销腔（尤其首次运行/权限卡）。
- **支持原生终端**（无 tmux）：行与跳转按 `source: tmux|native` 泛化（DESIGN §7 / MOBILE §2）。
- **连接指示**用 server 名 + 状态点（已连接绿 / 重连琥珀 / 离线红），不用 "live" 字样；离线不清屏、留缓存置灰。
- **移动端**：监控 + focus + 推送 + **终端输入**（`POST /api/send` → `tmux send-keys`，仅
  bearer token 把关，默认开启 —— token 泄露即可在 Mac 上执行命令,务必当密码看待）。语音输入仍属 P3。
- **命名**统一小写 `gtmux`。
- **与 `DESIGN.md` / `MOBILE.md` 冲突的改动，先提出、不擅自偏离；改了设计就同步更新这两份规范。**

### 代码位置对照（重要：DESIGN.md 写于原生化迁移之前）

`docs/design/DESIGN.md` / `HANDOFF.md` 里引用的 Go 文件在迁移到原生 Swift app（v0.0.11）后
已删除。按下表换算到现状，**实现以现状为准、设计意图以 DESIGN.md 为准**：

| DESIGN.md 引用 | 现状位置 |
|---|---|
| `internal/menubar/icon.go`（状态色权威值 `#EF4444/#06B6D4/#22C55E/#8E8E93`） | `macapp/Sources/GtmuxBar/Theme.swift` 的 `Theme.Status.waiting/working/idle/none`——**已用 DESIGN 的精确 hex，且有一致性测试断言其匹配**；`AgentStore.swift` 的 `Status.color`/`nsColor`（枚举名为 `Status`，非 `AgentState`）只是委托给 `Theme.Status.*`。 |
| `internal/menubar/model.go`（`agents --json` 契约 / Agent shape） | 产出端 `internal/radar/agents.go`（`agentJSON`）；消费端 `macapp/Sources/GtmuxBar/AgentStore.swift`（`Agent`）。 |
| `cmd/gtmux-menubar/`（cgo systray 入口） | 已废弃；菜单栏 app 现为 `macapp/`（Swift）。systray 不再使用。 |

agent 官方图标 —— **主来源现为仓库内置**（`assets/agent-icons/<key>.png`,经
`assets` 包 `//go:embed` 嵌入 CLI）：`GET /api/icon`(serve)优先返回内置图标,
手机/浏览器**开箱即显示**,无需装桌面 app、无需运行时联网。菜单栏 app `AgentIcons`
仍解析 `agents --json` 的 `icon`:`.app` 路径走 `NSWorkspace` 取**已装应用真图标**、
图片路径直接加载、`~/.config/gtmux/icons/<agent-key>.png` 免配置投放,都取不到才回退
中性单字标。内置图标**仅用于标识对应 agent**、来源记于 `assets/agent-icons/SOURCES.md`;gtmux 自身不绘制第三方商标。内置默认:Claude/Cursor 指向各自
`/Applications/*.app`,**Codex 用内置 `assets/agent-icons/codex.png`**(Codex 的官方
mark —— 不是 ChatGPT 的 logo;codex CLI 无独立 .app,曾错抽 ChatGPT.app 的图标)。
内置图标现在**三端都能取到**:`radar.IconFor` 会把内置 PNG 落盘到
`~/.local/share/gtmux/cache/agent-icons/<key>.png` 并把**该路径**作为 `icon` 提示返回(内容变了才
重写,写入走 rename)。所以菜单栏 app 无需改 Swift —— 它本来就是「把 hint 当文件打开」;
以前返回的是 `builtin:<key>` 这种不透明 token,手机/浏览器只看非空所以正常,菜单栏打不开就
回退单字标(Codex 的非 tmux 行显示 "Cx" 即此)。`~/.config/gtmux/icons/<slug>.png` 仍是手动覆盖。

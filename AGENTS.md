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
  `digest`, `hq`, `quiet`, `capture`, `screenshot`, `knowledge`, `advice`, `usage`, `insights`, `limits`, `logs`, `events`, `resource`, `awake`, `overview`, `restore`, `focus`, `new`, `adopt`, `follow`, `transcript`, `spawn`, `route`, `codex`, `context`, `mcp`, `relay`, `tasks`, `reap`, `send`, `artifact`, `share`, `pair`, `attach`, `status`, `config`, `hook`,
  `serve`, `tunnel`, `devices`, `remotes`, `doctor`, `storage`, `update`, `whatsnew`, `install`, `uninstall`. `attach` = the remote terminal client: `gtmux attach <host|pair-link|share-link>
  [%pane]` bridges a remote tmux pane's PTY to your local terminal over a WebSocket
  (`GET /api/attach`), raw passthrough; owner and paired devices only (a share link is
  refused: the bridge would reach the whole tmux session). See
  `openspec/changes/archive/2026-07-14-remote-terminal-client` + `docs/design/remote-attach-research.md`. Logic lives in `internal/`: the command layer is `internal/app` (CLI dispatch + thin command shims + spawn/send/serve/tunnel), over the extracted, compiler-enforced clusters — `internal/radar` (the pane-data KERNEL: the `agents`/`digest`/`usage` producers + their JSON shapes + `CurrentResource`/`PreflightResource`), `internal/hq` (the supervisor subsystem — the `hq`/`slowtick`/`selfcheck`/`distill`/`diskhygiene`/`tiergate`/`watchdog`/`tasks`/`events` files), `internal/dispatchbridge` (the tmux/events dispatch adapter), and the `internal/panefocus` pane-jump leaf. Import rule is strictly acyclic — `app → hq → {knowledge, mine, radar, dispatchbridge} → leaves`; **`hq` NEVER imports `app`**, nothing below `app` imports it (see openspec change `decompose-app-package`). **The knowledge base is its own leaf, `internal/knowledge`** (change `hq-knowledge-engine`, phase 1 — a pure move pinned by `internal/knowledge/testdata/golden`): the ledger, its verbs, render, pool, promotions and the API shapes live there; `hq` keeps only supervision (sensors, playbook, the `knowledge mine` verb and the capture banner as thin shims in `knowledgeshim.go`), and `mine` never imports `knowledge`. `internal/humanize` is the shared age formatter.
- `gtmux mcp` uses local stdio. `--remote-config FILE` is an opt-in OAuth resource for remote clients. Keep its grants separate from device pairing and operator identity. See [agent connections](docs/design/agent-connections.md).
- `insights` retains historical summaries after transcript cleanup. Keep migration tests and comparison runs in isolated ledgers. Use `insights --days 0 --refresh` for a complete pass before historical reviews.
- HQ-only `send --agy-quota-check` and `send --resume-agy-quota` require an open execution association. Confirm unfinished authority with `--authorized-unfinished`. Never automate generic keys for quota recovery.
- Before changing HQ, hooks, wakes, dispatch or knowledge, read [HQ and terminal dispatch](docs/maintainers/hq-dispatch.md). Protect user drafts, verify delivery and preserve the HQ playbook version and fingerprint rules.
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
- Before preparing, signing, installing, publishing or deploying any artifact, read the [release and installation checklist](docs/maintainers/release.md) in full. It covers scope, public identity, dual-platform delivery, signing, recovery, release notes and deployment targets. Keep the final App Store Submit step user-only.
- Workflow: branch → PR → CI green → squash-merge → tag. Don't commit to `main`.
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

### Regression ownership

For every fix, reproduce the defect at the lowest reliable layer and add or strengthen a regression case. Prefer types, unit tests, Jest, properties and contract tests. Reserve UI automation for behavior that depends on real interaction. Every PR reviews existing tests for overlap, stale expectations and removal. Record the decision and any human checks in the three PR template fields. Validate locally with `python3 scripts/test_design.py --pr-history --base "$(git rev-parse origin/main)" --head "$(git rev-parse HEAD)" --review-file <PR-body-file>`. See [test maintenance](docs/test/DESIGN-WORKFLOW.md).

### Spec, code and test consistency

Read the [consistency checklist](docs/maintainers/consistency.md) before changing behavior or reviewing a PR. In the same PR, update the affected specs, tests, docs and references. For CLI changes update this registry, both languages in `internal/app/helpdata.go`, `docs/cli.md` and any affected API contract. Archive completed changes before merge. Record pending manual acceptance separately.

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
- Before changing terminal drivers or checking the macOS status item, read [terminal drivers and macOS verification](docs/maintainers/terminal.md). Route terminal operations through `terminal.Active()`.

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

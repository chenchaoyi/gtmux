# Property-Based Testing (PBT) Design & Business Property Catalog

[中文](PBT.zh.md) · [Test system](TEST-PLAN.md) · [Design workflow](DESIGN-WORKFLOW.md) · [Case catalogue](CASES.md)

Property-Based Testing (PBT) is a first-class verification discipline in `gtmux`, complementing example-based unit tests across **L1** (pure logic, parsers, algebraic laws, fuzzing) and **L2** (model-based state machines over isolated storage/components).

Every `PBT-xxx` suite is recorded from **two perspectives** in this catalog:
- **Business Guarantee**: what user-visible failure is strictly impossible, written in plain product language so PMs, QA, and engineers can review test intent without reading code.
- **Technical Invariant (Oracle) & Generator**: the formal algebraic law or reference state machine checked against randomized and adversarial inputs.

---

## 1. Why PBT & Triage Rules (When to Write PBT vs Example Tests)

An audit of 763 historical `fix` commits on `main` showed that **54.4% of all historical defects — and 79.0% of the most recent 100 fixes** — belong to stateful lifecycle/identity/race invariants or parser/algebra/redaction invariants. Instead of converting every bug fix into a brittle one-off check, triage every fix or new capability into three tiers:

| Tier | Defect Class | Use PBT? | Technique & Stack |
|---|---|---|---|
| **Tier A — Stateful / Lifecycle / Concurrency** | Pane identity & cross-agent reuse, subagent `bg` conservation, wake queue & stranded repair, watermark/gap reads, share/epoch/revocation, Direct tunnel registry ACLs, history pagination & optimistic echo | **YES (highest ROI)** | Model-based state machines (`rapid.StateMachine` in Go, `fast-check` / seeded action sequences in TS) |
| **Tier B — Pure Logic / Parser / Algebra / Security** | Terminal width wrapping inverse, ANSI/SGR parsing, prompt option/gate disambiguation, quota routing dominance, Yield-to-Commander guards, credential redaction & vault encryption, Markdown XSS/smuggling, IPv6 rate-limit bucketing, tmux layout isomorphism | **YES** | Universal algebraic properties (`pgregory.net/rapid`, `fast-check`, Vitest/Node/Swift seeded PBT) + coverage-guided fuzzing (`testing.F`) |
| **Tier C — Visual / Native Platform / Infra** | SwiftUI/RN layout aesthetics, Dynamic Type, iOS native gestures, Xcode signing/notarization, CI workflow YAML, copy polish | **NO** | Keep targeted L2/L3/L4/M checks; do not force synthetic PBT onto visual perception |

---

## 2. Mandatory 5-Part PBT Design Specification

Before writing or expanding any `PBT-*` test, record its sealed design in `docs/test/designs/<change>.json` (following [DESIGN-WORKFLOW.md](DESIGN-WORKFLOW.md)) and document five explicit elements in this catalog:

1. **Business Guarantee (Plain Language)**: The user-facing rule that must never break ("what disaster can never happen").
2. **Bug Family & Historical Anchors**: The real failure class and representative commits/PRs subsumed by the property.
3. **Universal Invariant (Oracle)**: The exact mathematical or behavioral predicate checked for every input/sequence (never a tautology that repeats the implementation's own formula).
4. **Generator & Shrinking Strategy**: Input domain, adversarial corner-case weighting (empty, Unicode/CJK, ANSI escapes, narrow/wide widths, cycles, cross-agent pane reuse, ties, extreme timestamps), and counterexample shrinking.
5. **Counterexample Pinning**: Every shrunk counterexample that reveals a real defect is fixed in production code and permanently pinned in the deterministic regression corpus or generator edge pool.

---

## 3. Business-Readable Property Catalog (`PBT-001`–`PBT-024`)

All 24 PBT suites are organized by **7 product domains** so any stakeholder can audit what guarantees `gtmux` enforces end to end.

### Domain 1 · Terminal Control, Draft Safety & Session Restore

| ID | Layer · File | Business Guarantee (What Can NEVER Happen) | Technical Invariant (Oracle) & Generator |
|---|---|---|---|
| **PBT-001** | L1 · `internal/dispatch/pbt_test.go` | **Never overwrite or submit a human's half-typed draft.** Sending a task or HQ wake into a pane recognizes the exact wrapped payload across any terminal width, rejects any pane where the user typed even one character, and never mistakes dim ghost-text suggestions for a real draft. | (a) `DraftIsExactly(Extract(Wrap(p, W)), p) == true` for `W ∈ [20..240]`; (b) any non-whitespace/non-edge rune edit returns `false`; (c) SGR-2 faint text yields `DraftOfColored == ""` while normal text survives. Gen: multi-line payloads, box chrome (`│`/`┃`/`❯`/`›`/`>`/`▌`), widths `20..240`, SGR-2 spans, single-rune mutations (#1297, #1294, #733, #488, #1979). |
| **PBT-002** | L1 · `internal/prompt/pbt_test.go` | **Never trigger a fake approval card from scrollback history, and never crash on chaotic terminal output.** Numbered lists or `"Do you trust"` text quoted in conversation history above a clean prompt never look like a live permission dialog. | (a) Zero panics on arbitrary byte/ANSI/Unicode captures; (b) `ParseOptions` returns strictly contiguous `1..N` indices with zero residual ANSI escapes; (c) `PromptHeadline` `<= 120` runes; (d) quoted menus/trust lines above a clean composer box never trigger. Gen: `FuzzParseOptions`, `FuzzIsStartupGate`, structured history+box captures (#1346, #1341, #2028). |
| **PBT-020** | L1 · `internal/ansi/pbt_test.go` | **Never lose line boundaries or corrupt draft detection on rich terminal colors.** Stripping ANSI escapes or dropping dim ghost text keeps the exact line count, ignores 256-color/24-bit color bytes that happen to contain `"2"`, and respects every ECMA-48 reset sequence. | (a) Zero panics & zero residual ESC bytes; (b) `Strip` and `StripDroppingFaint` are idempotent; (c) `StripDroppingFaint` preserves exact `\n` count; (d) `38;5;2` / `38;2;r;g;b` / `38:2::r:g:b` never toggle faint; (e) `ESC[2;m`, `ESC[00m`, `ESC[022m` reliably clear faint. Gen: `rapid` SGR/extended-color/multi-line faint streams + `FuzzStripDroppingFaint`. |
| **PBT-022** | L1 · `internal/app/restore_pbt_test.go` | **Never raise false layout-drift alarms across tmux 3.7/3.8 upgrades, and never auto-resume an idle shell on restore.** Identical split-pane geometry compares identically regardless of tmux layout format, and an idle shell whose window title starts with `:` is never misread as an unclear agent pane. | (a) Random nested H/V layout trees encoded in tmux `<=3.7` checksum format and tmux `3.8+` V2 JSON normalize identically (`normalizeLayout(3.7) == normalizeLayout(3.8)`), produce zero false `layoutDrift`, and satisfy idempotence `normalizeLayout(normalizeLayout(s)) == normalizeLayout(s)`; (b) unshifted `:`-titled shell lines parse as unshifted idle shells and refuse resume; truncated 9-field `:`-titled lines are rejected rather than misclassified as shifted. |

### Domain 2 · Multi-Agent Session Identity, Attribution & Quota Routing

| ID | Layer · File | Business Guarantee (What Can NEVER Happen) | Technical Invariant (Oracle) & Generator |
|---|---|---|---|
| **PBT-003** | L1 · `internal/events/pbt_test.go` | **Never misattribute who sent a prompt.** Even when audit logs arrive out of order, every send claims at most one prompt, failed/refused sends claim nothing, and exact ties abstain instead of guessing. | (a) Permutation invariance `AuthorOf(perm(recs)) == AuthorOf(recs)`; (b) 1-to-1 bijection between sends and prompts; (c) refused/failed sends claim 0 prompts; (d) exact symmetric ties return empty. Gen: multi-pane `UserPromptSubmit` + `gtmux:audit:send` logs with random shuffles and forced ties (#1504, #1156). |
| **PBT-006** | L2 · `internal/state/pbt_test.go` | **Never let a previous agent's state bleed into a new agent sharing the same pane.** Reusing a tmux pane for a different agent clears leftover background-task badges, turn errors, and resume bindings, while parallel subagents keep exact active counts and separate panes never interfere. | `rapid.StateMachine` vs minimal reference model at every step: (a) cross-agent reuse clears prior `bg`, `turn-error`, and mismatched `resume`; (b) `bg` count conservation (`count > 0 <=> HasBg`); (c) distinct `%N` panes stay strictly isolated (#1990, #2054, #2055). |
| **PBT-018** | L1 · `internal/routing/pbt_test.go` | **Never route a task to an exhausted AI provider while a usable one still has headroom.** Routing strictly prefers healthy/unknown over tight over exhausted providers regardless of raw percentage numbers, ignores stale quota snapshots, and reports the true exhausted window. | (a) Tier dominance: `pickCandidate` never lets a `QuotaExhausted` candidate with lower numeric `pct` overwrite a usable `QuotaTight` candidate; (b) `QuotaStatus` is permutation-invariant over window slices and always pairs `detail` with the worst-tier window; (c) stale windows (`>2h`) never trigger fallback. |

### Domain 3 · HQ Supervision, Proactive Autonomy & Resource Safety

| ID | Layer · File | Business Guarantee (What Can NEVER Happen) | Technical Invariant (Oracle) & Generator |
|---|---|---|---|
| **PBT-005** | L1 · `internal/resource/pbt_test.go` | **Never miss a full disk or dying battery, and never alarm on missing probes.** Alert severity rises monotonically as resources tighten, 0 GB free disk or 0% draining battery is always Red, plugged-in hosts stay Normal for battery, and incomplete readings explicitly report incomplete. | (a) Monotone non-increasing severity vs free disk/battery and non-decreasing vs load; (b) valid 0 GB free (`DiskUsePct > 0`) and valid 0% draining (`Present && !OnAC`) always `TierRed`; (c) `OnAC` or `!Present` always `TierNormal`; (d) partial probes yield `Complete() == false` (#1460, #1456, #1462). |
| **PBT-011** | L2 · `internal/hqnudge/pbt_test.go` | **Never lose HQ wake alerts or collide with the commander typing in HQ.** Wakes hold while a human draft or copy-mode is active, repair swallowed-Enter deliveries by pressing Enter only (zero duplicate pastes), and flush completely once HQ is clear. | `rapid.StateMachine`: (a) zero draft clobbering; (b) copy-mode holds never paste; (c) `.stuck` swallowed-Enter repair sends Enter-only (`0` extra pastes); (d) all queued wakes deliver once reachable and empty (#1294, #647). |
| **PBT-012** | L2 · `internal/hqwake/pbt_test.go` | **Never silently drop unread events by jumping the HQ cursor forward.** The consumption watermark only moves forward on contiguous reads, refuses skip-ahead reads, bootstraps cleanly, and falls back safely on file corruption. | `rapid.StateMachine` vs reference model: (a) strict monotonicity; (b) `ConsumeRead(from, to)` with `from > wm` never advances watermark; (c) clean bootstrap from `WatermarkUnset`; (d) corrupt/negative files read as `0` (`hq-watermark-wakes`). |
| **PBT-015** | L2 · `internal/hqworkspace/pbt_test.go` | **Never bloat HQ's workspace snapshot, thrash the disk when idle, or resurrect archived relays.** Compaction keeps hot history bounded while preserving active matters and intent attempts, idle scans write zero bytes, and archived relays stay archived. | `rapid.StateMachine`: (a) `HasPendingMessages` matches fresh `Read` with 0 decodes when unchanged; (b) archived relays never re-enter `Reconciliations` and trigger 0 writes; (c) `Compact` bounds hot `Changes`, keeps active/non-terminal/`IntentAttempts`, and conserves `manifest.json` totals; (d) idle `ScanGoals` writes 0 bytes (#2107, #2109). |
| **PBT-019** | L1 · `internal/hq/proactive_pbt_test.go`, `internal/hqsurface/pbt_test.go`, `internal/advice/pbt_test.go` | **Proactive HQ must never fight an active human commander, never disturb during quiet hours, never double-fire or skip daily horizon briefings across midnight, and must auto-throttle noisy advice.** If *any* tmux client is focused and recently active, or any draft/human-instruction hazard exists, HQ yields (fail-closed). | (a) Yield-to-Commander monotonicity: any single hazard (recent human instruction, non-empty draft, focused idle `<30s`, or active client on any multi-client session—even when `paneID == ""`) forces `Yield == true`, taking minimum idle across all attached clients; (b) `ParseClockMinute` strictly rejects signed strings (`"+1:00"`, `"-0:05"`) and `InQuietHours` matches exact `(end-start) mod 1440` span across midnight; (c) `horizonSlotDue` wraps midnight without double-firing and evaluates all configured slots without short-circuit blocking; (d) advice ledger conserves `Total == Pending + Taken + Declined + Moot` and throttles iff `decided >= 5 && takenRate < 0.30`. |
| **PBT-025** | L2 · `internal/hq/proactive_p2_pbt_test.go`, `internal/hqworkspace/proposals_pbt_test.go`, `internal/server/hq_proactive_test.go` | **Never grant standing auto-allow to irreversible or L3/L4 proposals, never leak expired or snoozed proposals into the active tray, never push non-critical HQ highlights during quiet hours or DeepFocus or above the hourly cap, and never let presence classification return an invalid state.** | (a) Proposal state machine: irreversible or L3/L4 proposals NEVER transition to `always_allowed`; `OpenProposals` strictly excludes terminal, expired, and active-deferred items; (b) `EstimatePresence` is total over valid states and strictly monotone into `Away` when effective idle `>= AwaySec`; (c) `EvaluateHQNotifyGate` never allows non-critical notifications during quiet hours, `deep_focus`, or above rolling `maxPerHour`; (d) `CanonicalActionLeaseKey` is deterministic, path-clean, and case-insensitive on action kind. |
| **PBT-026** | L2 · `internal/hq/proactive_p3_pbt_test.go`, `internal/hqworkspace/hold_trigger_pbt_test.go` | **Never report duplicate or order-dependent Git branch collisions, never false-alarm on PRs that already have an active worker on that branch, and never thrash disk writes while waiting on unsatisfied conditional GoalHolds.** | (a) `AnalyzeGitHygiene` is strictly permutation-invariant and emits unique keys across arbitrary multi-pane worktree snapshots; (b) `AnalyzePRSnapshots` suppresses `ci-failed-orphan` and `review-pending` whenever an active worker sits on the PR branch; (c) `EvaluateHoldTriggers` performs 0 disk writes while unsatisfied, transitions monotonically to `owes-hq` once fired, and never re-fires an already-triggered hold. |
| **PBT-027** | L1 · `internal/mine/approval_pbt_test.go`, `internal/advice/calibration_pbt_test.go`, `internal/knowledge/dream_preference_pbt_test.go` | **Never turn generic "ok/thanks" replies into fake user preferences, never misclassify corrections as praise, never simultaneously throttle and L3-graduate the same advice category, and never flag sensitive entries or depend on ledger ordering during preference-drift review.** | (a) Generic acknowledgments never trigger `isApprovalShaped` and mixed correction+approval inputs always keep `KindCorrection` precedence; (b) `StatsByAbout` conserves all outcome counts, enforces strict mutual exclusion (`!(ShouldThrottle && EligibleForL3)`), and satisfies rate monotonicity when appending `Taken` vs `Declined`; (c) `preferenceDriftSignals` is strictly permutation-invariant, never flags `Sensitive` or `accounts` entries, and never flags active non-overlapping preferences. |

### Domain 4 · Knowledge Vault, Security & Credential Redaction

| ID | Layer · File | Business Guarantee (What Can NEVER Happen) | Technical Invariant (Oracle) & Generator |
|---|---|---|---|
| **PBT-004** | L1 · `internal/diag/pbt_test.go` | **Never leak pairing codes, bearer tokens, or registered secrets into Go logs or URLs.** Any secret (`len >= 8`) is scrubbed consistently and idempotently while keeping non-sensitive diagnostic fields readable. | (a) Zero leakage across `#c=`, `#code=`, `#g=`, `#t=`, `&code=`, `Bearer`, `Authorization`, and registered secrets; (b) non-sensitive keys preserved; (c) `Redact(Redact(s)) == Redact(s)` (#1444, #1120). |
| **PBT-007** | L1 · `internal/knowledge/pbt_test.go` | **Never hang on circular knowledge links or reorder rendered knowledge files unpredictably.** Rendering and folding terminate on `supersedes` cycles and produce byte-identical output regardless of input order. | (a) Arbitrary graphs with `supersedes` cycles terminate; (b) folding/rendering is permutation-invariant and byte-deterministic; (c) `Slug` is deterministic, ASCII-safe, and non-empty (#1212, #1174, #1166). |
| **PBT-008** | L1 · `mobileapp/src/diag/pbt.test.ts` | **Never leak credentials from Mobile diagnostics either (Go/Mobile parity).** Matches `PBT-004` across every secret wrapper and `Diag.secret` registration on phone and tablet. | Random secrets (`len >= 8`) across `#c=`, `#code=`, `#g=`, `#t=`, `Bearer`, `Authorization`, and registered secrets never appear in diagnostic entries/text; redaction is idempotent (#1444). |
| **PBT-021** | L2 · `internal/knowledge/vault_pbt_test.go` | **Never store sensitive credentials in plaintext on disk or inject them into AI prompts.** Encrypting the sensitive vault scrubs `Body`, `Alt`, `Memory`, and raw `Sources` across `.ledger.jsonl` and rendered Markdown, excludes sensitive/account entries from `Consult` for all roles, fails closed when the vault key is absent, and round-trips Obsidian notes without breaking on multi-line titles. | (a) `age` X25519 encrypt/decrypt round-trips losslessly and fails closed under a different identity; (b) `EncryptSensitiveLedger` leaves zero secret substrings across `.ledger.jsonl` (including `Memory.Summary`, `Memory.Exceptions`, `Sources.Lesson`) and `accounts.md`; (c) `consultEntries` never returns sensitive/`accounts` items for `hq` or `worker` and obeys `EstimatedTokens <= budget` and `len(Items) <= 6`; (d) `revealEntry` recovers exact plaintext and returns `ErrVaultKeyUnavailable` when `.vault.key` is removed; (e) `renderVaultEntry` + `parseVaultNote` round-trips cleanly even with `\r`/`\n` in titles. |

### Domain 5 · Usage Accounting & Daemon Cache Consistency

| ID | Layer · File | Business Guarantee (What Can NEVER Happen) | Technical Invariant (Oracle) & Generator |
|---|---|---|---|
| **PBT-014** | L1 · `internal/usage/pbt_test.go` | **Never double-count or drop token usage across laptop sleep/wake or partial log flushes.** Reading session logs incrementally in arbitrary chunks produces the exact same daily token totals as a clean full scan from byte 0. | Incremental `updateDaily` across arbitrary random byte splits (including partial lines and >8-day clock sleep jumps) equals a single fresh `updateDaily` from byte 0 bit-for-bit across all retained days. |
| **PBT-016** | L2 · `internal/state/pbt_test.go` | **Never let in-memory frame/CPU caches drift from disk or thrash disk during steady-state polling.** Cached reads match direct state across external edits, deletions, and clock jumps, while unchanged polls inside the 3s throttle window perform zero disk I/O. | `rapid.StateMachine`: (a) cached `PaneFrameWorking`/`PaneCPUWorking` match pure reference model across polls, clock jumps, external writes, and removals; (b) unchanged polls within 3s trigger 0 disk reads/writes; (c) mutations flush immediately (#2108). |
| **PBT-017** | L1 · `internal/transcript/pbt_test.go` | **Never serve stale session titles/errors or re-read 256 KiB transcript tails unnecessarily.** Cached transcript metadata matches fresh disk reads bit-for-bit across rewrites, appends, and truncations, with zero cache misses on unchanged files. | `rapid.StateMachine`: (a) cached `AgySessionTitle`, `agyLastMessageError`, `lastMessageTimeInFile`, and `codexLastTurnEventIn` equal fresh reads across arbitrary mutations; (b) unchanged repeat reads add 0 `PerfFileReadMisses` (#2108). |

### Domain 6 · Mobile, Web & macOS Client Rendering & History Integrity

| ID | Layer · File | Business Guarantee (What Can NEVER Happen) | Technical Invariant (Oracle) & Generator |
|---|---|---|---|
| **PBT-009** | L1 · `mobileapp/src/screens/pendingChatEcho.pbt.test.ts` | **Never falsely confirm a new chat message from an older identical prompt.** Optimistic chat echo waits for a genuinely new turn, confirms exactly once, never extends expiry on duplicate receipts, and never prematurely expires queued sends. | (a) Pre-existing identical prompts never confirm a new send; (b) appending a matching turn confirms once regardless of interleaved turns; (c) repeated acks never extend `receiptExpiresAt`; (d) `queued` delivery never arms the short expiry timer (#1bfc97424, #80c92f03f). |
| **PBT-010** | L1 · `mobileapp/src/ui/ansi.pbt.test.ts` | **Never crash on messy terminal ANSI or overflow iOS Live Activity's 4 KB payload cap.** Printable text survives in order with zero residual escapes, and Live Activity summaries always stay strictly within length and item limits. | (a) `parseAnsi` never throws, emits zero residual ESC sequences, and preserves printable text in order; (b) `summarizeActivityTally` enforces `waitingTitle <= 120`, `waitingSession <= 64`, `items.length <= 4`, `item.title <= 96`, and `items.length + more == activeNonIdleCount` (#95fb0179c, #2057). |
| **PBT-023** | L1 · `mobileapp/src/ui/markdown_security.pbt.test.ts`, `mobileapp/src/ui/term.pbt.test.ts`, `mobileapp/src/trace/mergeHistory.pbt.test.ts` | **Never let HTML-entity smuggling turn a Markdown link into a local `file:` exploit, never corrupt HTML comments inside code blocks, never break terminal selection geometry on mobile/web, and never duplicate or delete chat turns when a stale network poll arrives.** | (a) `parseInline` blocks `javascript:`/`data:`/`vbscript:` and entity-smuggled `file:`/`gtmux-file:`/local-path destinations (`&#102;ile:///...`) while preserving literal local paths and valid external links; `stripComments` preserves `<!-- -->` inside `` ``` `` and `~~~` fences; (b) `wrapLine` keeps cell width `<= cols` without splitting UTF-16 surrogate pairs, `flattenGrid` guarantees `text.split('\n').length === rows.length` and collision-free keys, `linkify`/`annotateUrls` never emit authority-less bare `https://` links; (c) `mergeHistory` (tested in both RN and generated Web `trace-model.js`) never duplicates turns, never truncates newer turns on stale polls, and flags true divergence/gaps. |
| **PBT-024 (macOS)** | L1 · `macapp/Tests/GtmuxBarTests/UsageTimelinePBTTests.swift` | **Never crash, hang, or miscalculate totals in the macOS menu bar on malformed usage/timeline payloads.** Duplicate agent keys merge safely without trapping, corrupt/ancient dates cannot freeze the UI thread, extreme timestamps cannot overflow `Int64`, and disjoint agent filters conserve sums. | (a) `hqBuildAgentComparison` merges duplicate `agentKey` entries without `Dictionary` trap and bounds `NaN`/`Infinity` percentages; (b) `hqFilterUsageReport` validates canonical `yyyy-MM-dd` keys, bounds iteration to `<= 400` days, and merges duplicate dates so `filter(A) + filter(B) == filter(A ∪ B)`; (c) `HQActivityTimeline.days` uses overflow-checked subtraction and `<= 9999-12-31` guard without merging upward jumps; (d) `DesktopChatStep.action` matches Go/Web/Mobile web-tool classification. |

### Domain 7 · Remote Sharing, Tunnel Provisioning & Push Relay

| ID | Layer · File | Business Guarantee (What Can NEVER Happen) | Technical Invariant (Oracle) & Generator |
|---|---|---|---|
| **PBT-013** | L2 · `internal/server/share_pbt_test.go` | **Never let a read-only guest type into a pane, and never reuse stale pane grants after a tmux restart.** Input permission is always a strict subset of view permission, and any tmux epoch change invalidates old grants (fail-closed). | `rapid.StateMachine`: (a) `input_panes ⊆ view_panes` at every step; (b) `Panes` and `ViewPanes` strictly sorted, deduplicated, non-empty; (c) broadcast fires iff pane slices change; (d) `GrantsStale()` returns `true` whenever `curEpoch != "" && curEpoch != stampedEpoch`. |
| **PBT-024 (Workers)** | L2 · `tunnel-worker/test/pbt.spec.ts`, `relay-worker/test/pbt.spec.ts` | **Never let a device stay on a restricted tunnel server after switching codes, never collide tunnel ports, never bypass IPv6 `/64` rate limits with bracketed addresses, and never reset an active spammer's rate limit under saturation.** | (a) Direct registry action sequences preserve globally unique ports, `<= 1` server per device in `authfile`, strict `mayUse(server, code)` enforcement on code switches (relocate or 404 fail-closed), and refusal of `accepting: false` drained servers for new/moved devices; (b) `normalizeClientIP` and `normalizeRelayClientIP` agree 100%, collapse full/compressed/bracketed/port/zone IPv6 to `/64`, unwrap IPv4-mapped IPv6, and are idempotent; (c) `allowIPRequest` refreshes LRU order on both allowed and throttled hits so active callers are never evicted at the 4096-IP cap. |

---

## 4. Wave 3 Quality Hardening Log (Real Defects Caught & Fixed)

Running the Wave 3 PBT audit and generators uncovered and fixed **18 real defects** across every tier of the repository:

| Area | Suite | Real Defect Caught | Hardening Fix |
|---|---|---|---|
| Go Routing | `PBT-018` | `pickCandidate` saturated fallback let an exhausted candidate with lower numeric `pct` overwrite a usable `QuotaTight` candidate; `QuotaStatus` paired worst tier with the wrong window detail on certain orderings. | Enforce strict tier dominance in `pickCandidate` and make `QuotaStatus` permutation-invariant with tier-matched `detail` (`internal/routing/routing.go`). |
| Go Proactive HQ | `PBT-019` | `ParseClockMinute` accepted signed strings (`"+1:00"`, `"-0:05"`); `horizonSlotDue` failed to wrap midnight and short-circuit `return` blocked a second overlapping slot; `CheckCommanderYield` only read the first tmux client and skipped focus checks when `paneID == ""`. | Strict ASCII digit parsing (`internal/hqsurface/config.go`), mod-1440 midnight wrap + `continue` (`internal/hq/horizon.go`), and fail-closed min-idle scan across all clients even for session-only actions (`internal/hq/yieldguard.go`). |
| Go ANSI | `PBT-020` | `StripDroppingFaint` ignored ECMA-48 empty SGR params (`ESC[2;m`), leading-zero codes (`ESC[02m`/`00m`/`022m`), and colon-separated ITU T.416 extended colors (`38:2::r:g:b`). | Added `normSGRParam` and colon-form color skipping (`internal/ansi/ansi.go`). |
| Go Knowledge Vault | `PBT-021` | `EncryptSensitiveLedger` left plaintext inside `Memory` (`Summary`/`Exceptions`) and `Sources` (`Candidate.Lesson`); `renderVaultEntry` broke YAML frontmatter on `\r`/`\n` in titles. | Scrub `Memory` & `Sources` during encryption (`internal/knowledge/secretvault.go`) and flatten newlines in vault note titles (`internal/knowledge/vault.go`). |
| Go Restore | `PBT-022` | `parseSavedPaneLine` misclassified truncated `:`-titled unshifted shell lines as shifted unclear panes; `layoutLeafRe` ate sibling widths when `normalizeLayout` ran twice (non-idempotent). | Require `f[7] ∈ {"0","1"}` for shifted classification (`internal/app/restoresave.go`) and require trailing delimiter `([,}\]]|$)` in `layoutLeafRe` (`internal/app/restorecheck.go`). |
| Mobile & Web | `PBT-023` | (1) HTML-entity smuggling (`&#102;ile:///etc/passwd`) bypassed raw scheme checks; (2) `stripComments` deleted `<!-- -->` inside fenced code blocks; (3) `linkify`/`annotateUrls` emitted bare `https://` links; (4) `flattenGrid` drifted row count on embedded `\n` and aliased `\u0000` keys; (5) `mergeHistory` truncated newer turns on stale polls and accepted foreign mid-overlap prefixes. | Hardened `mobileapp/src/ui/markdown.ts`, `mobileapp/src/ui/term.ts`, `mobileapp/src/trace/model.ts`, and regenerated `internal/server/web/trace-model.js`. |
| Workers | `PBT-024` | (1) `direct.ts` allowed keeping a code-restricted server after switching codes and picking drained (`accepting: false`) servers; (2) both Workers failed to normalize bracketed IPv6 (`[2001:db8::1]:443`) to `/64`; (3) `relay-worker` `allowIPRequest` updated `Map` in place without LRU refresh, resetting active spammers at 4096 IPs. | Hardened `tunnel-worker/src/{direct,index}.ts` and `relay-worker/src/index.ts`. |
| macOS Swift | `PBT-024` | (1) `hqBuildAgentComparison` trapped on duplicate `agentKey` and unsafe `NaN`/`Inf` casts; (2) `hqFilterUsageReport` hung on corrupt/ancient dates (`"0001-01-01"` / `"zzzz"`) and overwrote duplicate-date series entries (breaking sum conservation); (3) `HQActivityTimeline` risked `Int64` subtraction overflow and merged upward timestamp jumps; (4) `DesktopChatStep.action` missed `websearch`/`search_web`/`web.run` parity. | Hardened `macapp/Sources/GtmuxBar/{HQUsagePresentation,HQActivityTimeline,DesktopChatPresentation}.swift`. |

---

## 5. Running PBT Locally & in CI

| Command | Scope & Budget | When to Run |
|---|---|---|
| `go test -race ./...` | Runs all Go `PBT-*` properties (`rapid` default: 100 checks/property) + `testing.F` seed corpora | Every PR & `make check` |
| `cd mobileapp && npm run check` | Runs all Mobile/Web `fast-check` properties (`numRuns: 100` default) inside `jest --ci` | Every Mobile/Web PR |
| `cd tunnel-worker && npm test` | Runs `tunnel-worker/test/pbt.spec.ts` inside Cloudflare Vitest runtime | Every Tunnel Worker PR |
| `cd relay-worker && npm test` | Runs `relay-worker/test/pbt.spec.ts` via Node test runner | Every Relay Worker PR |
| `cd macapp && swift test --filter UsageTimelinePBTTests` | Runs macOS Usage/Timeline/Chat PBT suite | Every macOS PR |
| `make test-pbt` | Fast local sweep of all Go + Mobile PBT suites | Fast local iteration on invariants |
| `make test-pbt-deep` | Extended budget (`-rapid.checks=2000`, `go test -fuzz=... -fuzztime=15s`, `FAST_CHECK_NUM_RUNS=500`) | Pre-release / exploratory deep sweeps |

### Reproducing & Pinning a Shrunk Counterexample

- **Go (`rapid`)**: Re-run with `-rapid.seed=<N>` (`go test ./internal/<pkg> -run <TestName> -rapid.seed=<N>`). Once fixed, add the minimal counterexample to the deterministic regression corpus or generator edge pool.
- **Go (`testing.F`)**: `go test` writes failing fuzz inputs to `testdata/fuzz/<FuzzName>/`; commit sanitized synthetic corpora so future `go test` runs replay them automatically.
- **Mobile (`fast-check`)**: Re-run with `FAST_CHECK_SEED=<seed> npx jest <file>`.
- **Workers & Swift**: Each seeded PBT prints the exact deterministic seed and trial number; pin the shrunk input as an explicit case in the suite.

---

## 6. Continuous Iteration Process ("Bug → Property → Corpus")

Every time a Tier A or Tier B bug is fixed in `gtmux`:

1. **State the Business Guarantee first**: *"What user-facing rule did this bug violate?"*
2. **Ask the Property Question**: *"What universal invariant and input/action sequence would have discovered it automatically?"*
3. **Extend before proliferating**:
   - If an existing `PBT-*` family covers this domain, **add the missing action/edge case to its generator or state machine** and seal the design update.
   - If this is a new recurring bug family, **allocate the next `PBT-xxx` ID** in a sealed design file and add it to the domain catalog above.
4. **Pin the minimal counterexample**: Never rely solely on random luck to re-discover a fixed bug — keep a deterministic regression seed or corpus entry alongside the property.

### Remaining High-ROI PBT Backlog

| Priority | Status | Target Package / Surface | Planned Business Guarantee & Invariant |
|---|---|---|---|
| **W4-1** | Planned | `internal/radar` + `internal/hook` | Full pane-binding / tmux-epoch / subagent hook ordering races / idle warning redraw anti-flicker (`rapid.StateMachine`). |
| **W4-2** | Planned | `mobileapp/src/state` & `internal/server/web` | Multi-server switch & stale in-flight HTTP/SSE response cancellation state machine (`fast-check`). |

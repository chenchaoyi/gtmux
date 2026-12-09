# Change: Proactive HQ Phase 1 Foundation & Architecture Authority

## Why

gtmux HQ already has a strong event-driven wake protocol, durable workspace tracking, and a structured Knowledge Base, yet still acts primarily reactively:
- User preferences are trapped in prose `LOCAL.md` or negativity-only corrections, and `advice.jsonl` acceptance rates do not feed back into HQ's decisions.
- Quiet hours are prose-only in `LOCAL.md` rather than machine-enforced across surfaces.
- Stale workspace matters and closure-audit triggers remain passive UI badges, continuously spinning workers go unnoticed by the waiting-only watchdog, and there is no zero-change-gated horizon briefing cadence.
- Opening L2 reversible autonomous actions requires a strict real-time anti-collision guard so HQ never acts on stale perception while the commander has just typed an instruction in the same window.

## What Changes

- Add the canonical bilingual architecture blueprint (`docs/design/PROACTIVE-HQ.md` and `docs/design/PROACTIVE-HQ.zh.md`) defining the 4-pillar Proactive HQ system (KB Preferences, Interruptibility & HQ-Synthesized Push, Neglect Radar, Calibrated L0–L4 Autonomy + Yield-to-Commander Guard) and Phases 1–4.
- **KB Preferences & HQ Consult**: Add first-class `KindPreference = "preference"` (`internal/knowledge`), bilingual UI labels across CLI/macOS/Mobile/Web, and HQ decision-time consult actions (`communicate`, `prioritize`, `propose`, `escalate`).
- **Advice Feedback & Throttle Stats**: Add per-category acceptance stats, `<30%` throttle detection (≥5 decided items), and overdue open-advice queries in `internal/advice`.
- **Machine-Enforced Quiet Hours**: Add `hqSchedule` (`quietStart`, `quietEnd`, `morningBrief`, `eodBrief`, `weekendQuiet`) in `internal/hqsurface` enforced by `ResolveThresholdAt(now)` and reported in `gtmux quiet status`.
- **Proactive Neglect & Horizon Sensors**: Add deterministic, zero-change-gated `stuck·working`, `matter·neglect`, and `horizon·brief` wake classes (`internal/hqwake`) and single-goroutine slow-tick sensors (`internal/hq/spinwatch.go`, `matterwatch.go`, `horizon.go`).
- **Yield-to-Commander Guard**: Add deterministic real-time anti-collision pre-flight check (`internal/hq/yieldguard.go`) for L2 autonomous actions (freshness TTL, event-journal user-instruction fence, live pane busy/draft/focus check).
- **Playbook v80**: Teach HQ the new wake classes, preference consultation, L0–L4 autonomy rules (including L2 reversible actions), and the mandatory Yield-to-Commander rule in both English and Chinese.

## Surfaces

- **Terminal (`cmd/gtmux`, `internal/hq`, `internal/knowledge`, `internal/advice`, `internal/hqsurface`, `internal/hqwake`)**: Primary Phase 1 implementation — `KindPreference`, HQ consult actions, advice category stats, `hqSchedule` quiet hours in `gtmux quiet status`, `stuck·working` / `matter·neglect` / `horizon·brief` sensors, `CheckCommanderYield` guard, and Playbook v80.
- **macOS menu bar (`macapp/`)**: Adds bilingual display label for `preference` kind in `KnowledgePresentation.swift`.
- **Phone (`mobileapp/`)**: Adds bilingual display label for `preference` kind in `knowledgePresentation.ts`.
- **iPad (`mobileapp/`)**: Shared React Native `knowledgePresentation.ts` inherits the `preference` label automatically.
- **Web (`internal/server/web/`)**: Adds bilingual display label for `preference` kind in `hq-hub.js`.

## Impact

- Affected specs: `hq-knowledge`, `hq-attention-system`, `hq-wake-protocol`
- Affected docs: `docs/design/PROACTIVE-HQ.md`, `docs/design/PROACTIVE-HQ.zh.md`, `docs/cli.md`, `docs/cli.zh.md`

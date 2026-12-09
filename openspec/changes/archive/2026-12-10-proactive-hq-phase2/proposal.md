# Proposal: Proactive HQ Phase 2 — Proposal Tray, Flow/Breakpoint Presence, Dynamic HQ Push, and Action Leases

## Why

Phase 1 of Proactive HQ (`docs/design/PROACTIVE-HQ.md`) delivered the foundational guardrails (KB `KindPreference`, `advice` category throttling, `hqSchedule` quiet hours, `matter·neglect`/`stuck·working`/`horizon·brief` sensors, and `CheckCommanderYield`). However, HQ still lacks four user-facing capabilities required to act as a calm, high-precision personal chief-of-staff:

1. **No first-class Proposal loop**: Non-blocking HQ suggestions have no dedicated tray separate from blocking `Needs Input`, nor a 1-tap disposition loop (`Approve` / `Snooze` / `Dismiss` / `Always allow`) that feeds back into `advice.jsonl` and KB `preferences`.
2. **No presence / flow-state awareness**: `gtmux serve` does not yet combine macOS HID idle time with tmux client activity to distinguish `DeepFocus` (hold non-urgent interruptions), `Breakpoint` (ideal delivery window), `Available`, and `Away`.
3. **No dynamic HQ highlight push**: Mobile push notifications remain tied to predefined lifecycle templates rather than allowing HQ to send concise, context-rich 1–2 sentence summaries (`gtmux hq notify`, `channel: "hq-highlight"`) under strict quiet-hours, presence, rate-limit, and dedup gates.
4. **No single-flight repo/branch action lease**: Concurrent L2 autonomous actions lack a kernel-backed `(repo_root, branch, action_kind)` lock integrated into `CheckCommanderYield`.

## What Changes

- Add a CGO-free presence/flow/breakpoint estimator (`internal/hq/presence*.go`) reading macOS HID idle time (`ioreg`) + tmux client activity and persisting lightweight state in `gtmux serve` slow tick.
- Add a kernel-flock `(repo_root, branch, action_kind)` single-flight action lease (`internal/hq/actionlock.go`) integrated into `CheckCommanderYield`.
- Add `gtmux hq notify` CLI + `POST /api/hq/notify` master-only endpoint + `PushManager.PushHQHighlight` gated by quiet hours, presence (`DeepFocus` suppression), hourly sliding-window rate cap, and dedup cooldown, with Mobile tap routing.
- Add first-class `Proposal` records inside `hqworkspace` (`Database.Proposals` + `Overview.Proposals`), CLI `gtmux hq proposals [list|create|act]`, HTTP `GET /api/hq/proposals` + `POST /api/hq/proposals/act`, closed feedback into `advice` + `knowledge.RecordPreference`, and matching Proposal Tray UIs across Web, Mobile, and macOS.
- Bump HQ Playbook to v81 (`en` + `zh`) and add `PBT-025` covering Phase 2 invariants.

## Surfaces

- **Terminal**: `gtmux hq proposals [list|create|act]`, `gtmux hq notify`, presence snapshot in slow tick, repo/branch action leases, and Playbook v81 instructions.
- **Menubar**: macOS `HQWorkspaceOverview` renders the Proposals tray with Approve / Snooze / Dismiss / Always allow controls backed by `gtmux hq proposals`.
- **Phone**: iPhone `HQOverview` renders the Proposals tray (distinct from blocking Needs Input) with 1-tap actions, and tapping `hq-highlight` push notifications routes to the referenced pane/session or HQ view.
- **iPad**: Shared RN `HQOverview` renders the Proposals tray and handles `hq-highlight` push deep links cleanly alongside split-view navigation.
- **Web**: HQ Hub renders the Proposals tray above Matters with UI-Craft-compliant 1-tap disposition buttons and live status refresh.

## Impact

- Backward-compatible additive fields in `hqworkspace.Database` (`proposals,omitempty`) and `Overview` (`proposals,omitempty`); `WireSchema = 1` unchanged.
- `hq-highlight` reuses the existing `PushIntent.Kind` wire contract so deployed `relay-worker` and Go `relay/` require zero breaking changes.
- Zero CGO dependencies introduced (`CGO_ENABLED=0 go build ./cmd/gtmux` preserved).

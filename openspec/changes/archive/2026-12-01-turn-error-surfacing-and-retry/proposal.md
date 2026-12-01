# Proposal: Turn Error Surfacing, Notifications, and HQ Transient Retry

## Why

When a coding agent turn dies on a transport/API error (e.g., Antigravity HTTP 404 `NOT_FOUND` printed only to its TUI and omitted from `transcript.jsonl`), `gtmux hook` records `StopFailure` and writes `turn-outcome/<pane> = "error"`, yet four gaps leave the user seeing a green `idle` pane with no notification and no message in Chat:

1. `internal/radar/agents.go` computes `endReason = "error"` from `turn-outcome/<pane>` on tmux panes but never propagates it to `Errored = true`, and `applyTurnOutcome` discards the `StopFailure` error summary.
2. Neither desktop notifications (`internal/hook`) nor mobile push/SSE (`internal/server`) alert the user on worker `StopFailure` / errored-idle transitions.
3. Mobile `ChatView` and Web Chat render no trailing error banner or one-tap Retry / View Terminal recovery actions when `agent.error` is true.
4. HQ's playbook holds on worker crashes even when the failure is an obvious transient network/API transport error with an empty composer, requiring manual nudges.

## What Changes

- Persist `StopFailure` error summary in `state.TurnErrorPath(pane)` alongside `turn-outcome/<pane>`, clear it on new turn/completion/reset, and propagate `turn-outcome == "error"` + `turn-error` into `radar.Pane.Errored` and `ErrorText` (with `Latest = false`).
- Emit a burst-gated desktop `attention` notification on worker `StopFailure` and a `kind: "error"` SSE alert + mobile push transition on fresh errored-idle transitions (honored for devices subscribed to `waiting`, `error`, or all kinds).
- Render a trailing error card in Mobile `ChatView` and Web Focused/Tile Chat showing the failure summary with one-tap Retry and View Terminal actions.
- Bump `hqPlaybookVersion` to 72 with bilingual HQ guidance allowing a single bounded auto-retry (`继续` / `continue`) on clear transient network/API errors when the composer is empty, and escalating without looping on repeat failure or non-transient errors.

## Surfaces

- **Terminal**: `gtmux agents` / `watch` / `digest` immediately mark `StopFailure` tmux panes as errored (`⚠` + `error_text`) even when transcripts omit the error.
- **Menu bar**: `Gtmux.app` displays the errored badge/section from radar and posts a clickable `attention` banner for burst-gated worker `StopFailure` notifications (no Swift changes required).
- **Phone**: Receives mobile push alerts on worker `error` transitions and shows a trailing error card with Retry + View Terminal actions in `ChatView`.
- **iPad**: Receives the same mobile push alerts and renders the trailing error card inside the centered `ChatView` reading column.
- **Web**: Focused Chat and Workbench Tile Chat render a trailing `.chat-error` banner with `error_text`, Retry, and View Terminal controls.

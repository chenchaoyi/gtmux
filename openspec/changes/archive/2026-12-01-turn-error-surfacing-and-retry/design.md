# Design: Turn Error Surfacing, Notifications, and HQ Transient Retry

## State & Radar Closure
- `internal/state`: Add `TurnErrorPath(pane)` under `StorePath("turn-error", pane)` and include `StorePath("turn-error")` in `ReapOrphanTurnMarkers`.
- `internal/hook`: `applyTurnOutcome(event, pane, errorText)` writes `"error"` to `TurnOutcomePath(pane)` and `clampData(strings.TrimSpace(errorText), 160)` to `TurnErrorPath(pane)` on `StopFailure`, and removes `TurnErrorPath(pane)` on `Interrupt`, `Stop`, `UserPromptSubmit`, `TurnStarted`, `SessionStart`, `SessionEnd`.
- `internal/radar`: For non-`nativeLifecycle` tmux panes in `status == "idle"`, if `endReason == "error"` (and not stale/foreign-ended), set `errored = true`, backfill `errorText` from `state.ReadMarker(state.TurnErrorPath(id))` when empty, and force `latest = false`.

## Notifications & Mobile Push
- Desktop (`internal/hook`): On non-HQ worker `StopFailure`, check `crashBurstCount(pane, errorText, now)` once for both `nudgeCrash` and desktop notification. On first occurrence in the 5-minute burst window and when the session is not currently viewed, enqueue `notify.Send(notify.Options{Kind: "attention", ...})` carrying the clamped error summary.
- Mobile/SSE (`internal/server` + `internal/app`): Carry `Errored` and `ErrorText` on `server.AgentStatus` and `ErrorText` on `server.Alert`. In `hub.tick()`, emit `Alert{Kind: "error", ...}` on fresh transition into errored idle for non-supervisor, non-status-only panes (respecting desktop explicit notify consent). In `DeviceToken.wants("error")`, allow tokens with empty `Kinds`, `"error"`, or `"waiting"`. `pushCopy` formats bilingual `⚠` copy with `options = 0` so existing `relay-worker` delivers standard alert banners without quick-reply buttons.

## Chat Error Cards (Mobile & Web)
- Mobile `ChatView`: Add optional `onRetryTurn?: () => void` prop wired from `DetailScreen` (`sendPane({text: lang === 'zh' ? '继续' : 'continue', enter: true})`). When `agent.error` is true and `!liveOverlay`, render a themed amber warning card (`testID="chat-error-card"`) above the live/bg area with selectable `agent.error_text`, Retry button (`testID="chat-error-retry"`), and View Terminal button (`testID="chat-error-terminal"`).
- Web `app.js` + `style.css`: Render `.chat-error` in Focused Chat and Workbench Tile Chat when `agent.error` is true, showing `agent.error_text` plus Retry and Terminal buttons.

## HQ Transient-Error Single-Retry Playbook (v72)
- Update `internal/hq/playbook/{en,zh}/dispatch.md` and `startup.md`, bump `hqPlaybookVersion` to 72, and record the new fingerprint in `internal/hq/hq.go`.
- Bounded rule: On `crash` (`StopFailure`), verify the pane and error. If it is a clear transient network/upstream transport error (HTTP 404/429/5xx, `NOT_FOUND`, `EOF`, timeout, connection lost/reset) and the composer is empty and the turn has not yet been auto-retried once, send one resume nudge (`继续` / `continue`) via `gtmux send --message-file` and report concisely. Never loop on repeat failure, non-transient errors, or non-empty drafts.

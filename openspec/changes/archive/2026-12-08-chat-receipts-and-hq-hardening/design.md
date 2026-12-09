# Design: Chat Command Receipts and HQ Pipeline Hardening

## 1. Claude Transcript Command Classification & Local Output

- In `internal/transcript/claude.go`:
  - In `claudeStep` `case "user":`, when `extractClaudeLocalCommand(raw)` succeeds, call `st.openCommand(cmd, e.Timestamp)` and also check `extractClaudeLocalCommandOutput(raw)` on the same message before returning.
  - In `extractClaudeLocalCommandOutput(raw)`, inspect both `<local-command-stdout>` and `<local-command-stderr>`. Return `ok = true` when either tag is present, joining non-empty ANSI-stripped outputs with `"\n"`.
  - In `claudeStep` `case "assistant":`, if `st.cur != nil && st.cur.Kind == "command"` and `(text != "" || len(steps) > 0)`, clear `st.cur.Kind = ""` so prompt-expanding commands/skills render full Markdown + tool steps and satisfy `resumeowner.go`'s conversation check.

## 2. Command Output Extraction, TUI Affordances & Receipt Deduplication

- **Go (`internal/app/serve.go`), Web (`internal/server/web/app.js`), Mobile (`mobileapp/src/ui/commandReceipt.ts`)**:
  - After computing the common prefix length `start`, also strip the matching common suffix (persistent prompt/status footer) while `bEnd > start && aEnd > start && before[bEnd-1] == after[aEnd-1]`.
  - When `start == 0` and `before` is non-empty, search for the trailing anchor inside the suffix-trimmed `after` slice and record `anchored = true` when found.
  - Require `cmdIdx >= 0` when `len(before) == 0 || (start == 0 && !anchored)` so an unanchored capture never dumps ancient scrollback.
- **Client fallback & recovery**:
  - Mobile (`DetailScreen.tsx`) and Web (`app.js`) skip client-side `extractPaneCommandOutput` / `extractWebCommandOutput` whenever the server already populated `delivery.command` (meaning server-side extraction ran) or `beforeText`/`beforeScreen` is empty.
  - Web `handleUnconfirmedOutcome`'s late `checkSendStatus` confirmation also updates the matching command receipt to `{status: 'done', error: ''}`.
- **Interactive TUI affordances**:
  - Mobile `ChatView.tsx` and Web `app.js` render `"Terminal ›"` on interactive TUI command receipts whenever `onOpenTerminal` / `onTerminal` is available (not only when `!interactive`).
  - Mobile `ChatView.tsx` passes an idempotent `openLiveOverlay` (`setLiveOverlay(true)`) to `CommandEventRow.onOpenLive`.
  - Web `appendPendingPrompts` wires Workbench tile `onTerminal` to `setTileMode(tile, 'term')` when `!curPane || curPane !== id`.
- **Count-based receipt deduplication**:
  - Each live receipt optionally stores `priorPersisted?: number` (count of persisted `kind === 'command'` turns with the same normalized command already in `turns` at send time).
  - `visibleCommandReceipts` / `visibleWebCommandReceipts` suppresses a non-failed receipt once persisted matching command turns exceed `priorPersisted + ordinalOfThisReceipt` (falling back to the legacy timestamp check only if `priorPersisted` is absent).

## 3. HQ Wake `.legacy-uncertain`, Cross-Agent Rotation & Event Pull

- **`internal/hqnudge`**:
  - Add a focused helper `hasActionableLegacyUncertain(nowNano int64, pane string)` (or `legacyUncertainActionable`) that checks whether any `.legacy-uncertain` file is linked to a valid `attemptRecord` whose `RescueAttempts < legacyRescueMaxAttempts` (and, when `pane` is provided, matches `pane` and current target with `nowNano >= minReadyAt` for active-recovery wakefulness).
  - `Pending()` (used by `unread.go` and drain gating) counts `.legacy-uncertain` only when at least one attempt is still rescue-eligible (`RescueAttempts < legacyRescueMaxAttempts` and has matching valid attempt record) — terminal/exhausted parked files never silence `unread`.
  - `hasActiveRecoveryState(pane string)` skips exhausted/wrong-target/backoff-sleeping `.legacy-uncertain` and attempt files so `drain` does not hammer `hqinput` every 3s while HQ is busy.
- **`internal/hqinput/rotation.go` & `internal/hq/rotate_pending.go`**:
  - Decode `Mode` and `TargetAgent` in `RotationWindow` and `MatchesRotationBrief`; compute `effectiveAgent := r.TargetAgent; if effectiveAgent == "" { effectiveAgent = r.Agent }` and validate against `effectiveAgent`.
  - In `rotate_pending.go`, use `r.effectiveTargetAgent()` for `r.ReserveBrief` at send time (line 623) and for `dispatchbridge.RotationIO` once relaunched (`r.Mode == rotationModeRelaunch && r.RelaunchedAt != 0`).
- **`internal/hq/eventscmd.go`**:
  - Normalize both `cwd` and `state.HQHome()` via `filepath.EvalSymlinks` (falling back to `filepath.Clean`) in `insideHQHome()`.
  - Call `isHQRead()` in `stampHQPull()`.

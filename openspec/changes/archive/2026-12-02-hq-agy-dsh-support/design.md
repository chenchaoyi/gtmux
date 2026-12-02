# Design: HQ Support for Antigravity (`agy`) Self-Rotation and DeepSeek Harness (`dsh`)

## Empirical Findings (Verified Live)

1. **Antigravity (`agy`) `/clear`**:
   - Submitting `/clear` + `Enter` resets the active conversation context immediately in-memory with no confirmation prompt, and emits **no** hook event until the next prompt is submitted.
   - Submitting the next prompt triggers `PreInvocation` → `SessionStart` with a brand-new `conversationId` (`agent_session != retiring`), followed by `UserPromptSubmit` and `Stop` (touching `state.FinishedPath(pane)`).
   - Therefore, after `agy` receives `/clear` + `Enter` (`r.SubmittedAtNS > 0`), `rotate_pending.go` waits `rotationReadyDelay` (3s) for `/clear` to settle with an idle, empty composer, records `r.BootstrapAt` durably before typing, and submits `hqBriefingPrompt()` once (when `hqBriefingEnabled()`). That single handoff prompt both wakes the successor HQ and produces the new `conversationId` that confirms `AuditRotateConfirmed`.

2. **DeepSeek Harness (`dsh` via `dst`) `/new`**:
   - `dst` launched via `agentclient.Command("dsh", "dst", "")` attaches to `terminal-clients/<pid>.json` with `agent: "dsh"`, `client: "dst"`, `home_id`, `session_id`, `instance`, `pid`, `binding_epoch`, and `input_ready: true`.
   - `/clear` in `dst` only clears the viewport; `/new` starts a brand-new session immediately with no confirmation dialog and updates `terminal-clients/<pid>.json` to the new `session_id` and `binding_epoch` while keeping `input_ready: true`.
   - Crucially, `/new` is a TUI slash command and MUST be typed via raw tmux `Paste` + `Enter` (guarded by `prompt.IsComposerReady` and `dispatch.BoxEmpty` over `dstFrame`-normalized captures), NOT wrapped as `/gtmux-send <id>` (which calls `agent.followup` and sends `"/new"` as a user message).
   - Once the new `dsh` `session_id` appears in `agentclient.ForPane(pane)`, `rotate_pending.go` queues a bound `hqinput.RotationBrief` targeting the exact new `(HomeID, SessionID, Instance, PID, Stamp)` and `hqnudge` delivers it through `agentclient.WrapIO` (`/gtmux-send <id>`). Rotation confirms once the successor's first turn is recorded (or immediately on new `session_id` when `GTMUX_HQ_BRIEF=off`).

## Key Design Decisions

- **Single pane-writer boundary**: `dispatchbridge.RotationIO(pane, agent)` lives in `internal/dispatchbridge/dispatchbridge.go` (already a declared pane writer in `scripts/check-design.sh`), so no new package calls `tmux.Paste`/`tmux.SendKey`.
- **Unified native wake path in `hqnudge`**: `prepareNativeWakeFor` supports both Codex (`io.SubmitNative != nil`) and verified terminal-bridge agents (`io.Accepted != nil`, i.e., `dsh`/`dst` via `agentclient.WrapIO`). `agentclient.NormalizeFrame` is exported so `hqnudge`'s `boxEmpty` and `emptyRecognizedWakeBox` normalize `⌸ ❯ ... ⛶` frames consistently.
- **Safe suppression of futile self-rotate knocks**: `selfRotateSensorForAgent` keeps updating turn/age state for `gtmux doctor`, but skips emitting `self-rotate` wakes when `agent != "" && rotateInput(agent) == ""`. `SessionHealthRow.CanRotate` drives honest `doctor` copy.
- **Strict home boundaries**: `hqworkspace` resolves live `dsh` conversations via `agentclient.ForPane` and enforces `dsh.HomeID()` symmetrically with `transcript.CodexHomeID()`.
- **Playbook versioning**: Bump `hqPlaybookVersion` from 73 to 74 and add its fingerprint after updating `en/startup.md` and `zh/startup.md`.

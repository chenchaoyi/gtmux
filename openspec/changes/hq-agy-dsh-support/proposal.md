# Proposal: Full HQ Support for Antigravity (`agy`) Self-Rotation and DeepSeek Harness (`dsh`)

## Why

1. **Antigravity (`agy`) HQ cannot self-rotate**: `selfRotateSensor` emits `self-rotate` wakes when an `agy` HQ session crosses age/turns/ctx limits, but `gtmux hq --rotate` refuses with `"this HQ agent has no known reset command"` because `rotateInput(agent)` only maps `codex` and `claude`. Meanwhile, `agy` natively supports `/clear` (alias `/new`) to reset conversation context, creating a new `conversationId` on the next submitted prompt.
2. **Unsupported agents suffer futile knock loops**: When HQ runs an agent with no known reset command (`rotateInput(agent) == ""`), the self-rotate sensor keeps knocking and telling HQ to run `gtmux hq --rotate`, consuming HQ context on an impossible command while `gtmux doctor` repeats the same unattainable instruction.
3. **DeepSeek Harness (`dsh` / `dst`) lacks full HQ runtime support**:
   - Launching HQ with `--agent dsh` / `--agent dst` or picking DeepSeek Harness interactively resolves bare `"dsh"` instead of the interactive `dst` launcher (`agentclient.Command("dsh", "dst", "")`), and `dispatchbridge.agentKey` fails to recognize `env ... dst ...` wrapped commands.
   - `hqnudge` fails to deliver wakes to a `dsh` HQ: `liveWakeIdentity` requires `r.Agent == pane_current_command` (which is `"node"`, never `"dsh"`), `prepareNativeWakeFor` ignores `agentclient.WrapIO` (`io.Accepted != nil`), and draft/box checks lack `dstFrame` normalization.
   - `dsh` HQ cannot self-rotate via `/new` (which immediately switches `session_id` in `dst` without confirmation) or receive a bound rotation handoff briefing through its native bridge.
   - `hqworkspace` (`workspaceConversation` and historical reads) does not resolve live `dsh` HQ attachments or enforce `dsh.HomeID()` boundaries.

## What Changes

- **HQ launch & dispatch recognition (`dsh`)**: Resolve DeepSeek Harness launch binary to `dst`, expand bare `dsh`/`deepseek-harness`/`dst` in `hqLaunchOptions` via `agentclient.Command("dsh", "dst", "")`, unwrap `env`/`KEY=VAL`/`dst` in `dispatchbridge.agentKey`, pass `agentCmd` into `DispatchIO` for startup briefings, and add `dsh` attachment readiness to `readyCommand`.
- **HQ wake delivery & identity (`dsh`)**: Resolve live `dsh` attachment identity in `hqnudge.liveWakeIdentity`, `prod.foreground`, and `prod.receipt`; normalize `dst` frames for composer/box checks; route `dsh` wakes through `agentclient.WrapIO` in `prepareNativeWakeFor`.
- **HQ self-rotation (`agy` & `dsh`) + futile-knock suppression**:
  - Map `rotateInput("agy") = "/clear"` and `rotateInput("dsh") = "/new"`.
  - Resolve live `dsh` session evidence via `agentclient.ForPane` and `agy` fallback in `hqSessionEvidence`, plus include `"dsh"` in `transcript.AgentForSession`.
  - Use raw TUI `RotationIO` (composer-ready & draft-guarded) to send `/new` to `dst` without wrapping it as `/gtmux-send`.
  - Support automatic post-reset handoff briefing & successor confirmation for both `dsh` (bound native `RotationBrief` after immediate session switch) and `agy` (submit startup briefing once after `/clear` settle so `agy` creates and reports its new `conversationId`).
  - Suppress `self-rotate` knocks asking HQ to run `gtmux hq --rotate` when `rotateInput(agent) == ""`, and reflect `CanRotate` in `gtmux doctor`.
- **HQ Workspace & Playbook**:
  - Resolve live `dsh` HQ conversations via `agentclient.ForPane` and validate `dsh.HomeID()` in `hqworkspace`.
  - Update bilingual `startup.md` rotation guidance (Playbook v74) to include `Antigravity (agy)` and `DeepSeek Harness (dsh)`.

## Surfaces

- **terminal**: `gtmux hq` interactive picker & `--agent dsh`/`dst` launch, `gtmux hq --rotate` for `agy` and `dsh`, `gtmux doctor` `HQ conversation health` guidance, and `gtmux` wake/briefing delivery into `dsh`/`agy` HQ panes.
- **menubar**: No Swift UI changes; consumes `gtmux` core status and board transparently when HQ runs on `agy` or `dsh`.
- **phone**: No RN UI changes; benefits directly from `hqworkspace` resolving live `dsh` HQ targets and receiving clean HQ handoffs after `agy`/`dsh` rotation.
- **iPad**: Same as phone — shared HQ workspace & chat APIs over `gtmux serve`.
- **Web**: No Web UI changes; consumes the same `gtmux serve` HQ workspace and radar APIs transparently.

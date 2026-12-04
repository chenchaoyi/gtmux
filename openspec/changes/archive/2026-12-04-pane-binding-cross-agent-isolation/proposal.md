# Change: Isolate cross-agent pane conversation bindings, fix stale markers/titles, and strengthen state-transition test coverage

## Why
When a user launches a new agent (such as Antigravity `agy`) inside a tmux `session:window.pane` locator that previously hosted another agent (such as Claude Code), stale on-disk `resume` bindings, per-pane markers (`usagewarn`, `bg`, `turn-error`), and leftover `pane_title` text bleed across agents:
- `transcriptPaneReadFull`, `transcriptObservedForPane`, `participantProfile`, `hook.lastReply`, and `hq.attributionMap` read `resume` records without verifying `rec.Agent` matches the live agent running in the pane.
- `ownsPane()` never checks `prev.Agent != agentKey`, blocking a newly launched different agent from displacing a prior agent's resume record before Turn 1 flushes to disk, and `launcherFor()` can inherit a prior agent's wrapper launcher.
- Web `chatScope` omits `a.agent` (so switching agents in a pane can retain stale turns/ETags), and Mobile `DetailScreen` resets optimistic pending prompts on `pane_id` rather than `chatIdentity`.
- Leftover `✳` / spinner `pane_title` strings, `usagewarn`/`bg` markers, and Antigravity subagent `SessionStart` ordering races can further corrupt pane classification and state.

## What Changes
- **Live-Agent Verification (`internal/radar`, `internal/app`, `internal/hook`, `internal/hq`)**:
  - Strengthen `radar.AgentDriverKey(paneID)` to recognize foreground live-agent commands (including version-named native Claude Code `2.x.y`) in addition to process-subtree walking.
  - Require `rec.Agent == liveKey` in `transcriptPaneReadFull`, `participantProfile`, `hook.lastReply`, and `hq.attributionMap`; require `liveKey == "codex"` in `transcriptObservedForPane`.
- **Cross-Agent Ownership, Launcher & Marker Hygiene (`internal/hook`, `internal/resume`, `internal/state`)**:
  - Allow `ownsPane(loc, agentKey, sid)` to displace a stale record immediately whenever `prev.Agent != agentKey`.
  - Clear stale cross-agent `resume` bindings on `SessionStart` (even when `agentSession == ""`), guard `launcherFor()` by `prev.Agent == agentKey`, clear `usagewarn` on `SessionStart`/`SessionEnd`, clear `bg` on `StopFailure`, and include `turn-error`/`usagewarn-gate`/`bg`/`usagewarn` in orphan/dead-pane reaping.
  - Harden Antigravity subagent filtering (`isAgySubagentHook` after `paneFromAncestry`, parent-check before `lastUserInput` fast-path, and compact `transcript.jsonl` fallback when `transcript_full.jsonl` exceeds 256 KB).
- **Stale `pane_title` Defense (`internal/radar`)**:
  - Only apply `✳` idle classification when the live agent actually uses `✳` as its `IdleGlyph`, and prefer process-subtree agent identification over leftover `pane_title` names when the foreground command is not a live agent.
- **Web & Mobile Cross-Agent Chat Cache Isolation (`internal/server/web`, `mobileapp`)**:
  - Include `a.agent` in Web `chatScope` and `changed` diffing so cross-agent pane reuse clears cached turns, history, and ETag in both Focus and Workbench Tiles while preserving same-agent transient `409` recovery (`CAS-004`).
  - Scope Mobile `DetailScreen` pending-prompt resets to `chatIdentity` and clear `etagRef` on association `409`.
- **Test Design & Exploratory Testing Iteration (`docs/test/TEST-PLAN*.md`)**:
  - Document mandatory **State Transition & Stale-State Chaos** scenarios in `docs/test/TEST-PLAN.md` and `docs/test/TEST-PLAN.zh.md`, and add cross-agent pane-reuse matrix tests across Go, Web, and Mobile.

## Surfaces
- **Terminal / CLI**: `gtmux hook` cleanly hands over cross-agent resume bindings/launchers and clears stale markers; `gtmux agents` / `gtmux digest` avoid stale-title misclassification.
- **macOS Menu-bar App**: Receives clean, non-bleeding agent identity, task title, and usage/bg modifiers from `gtmux agents` / `serve`.
- **Phone (iOS / Android)**: Switching agents on a reused pane never displays the prior agent's transcript or pending prompt; association `409` clears stale ETags cleanly.
- **iPad**: Inherits clean cross-agent Chat isolation inside `SplitShell`.
- **Web**: Focus and Workbench Tile Chat views include `agent` in `chatScope`, immediately clearing stale turns and ETags when a pane changes agent.

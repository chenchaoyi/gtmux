# Design: Pane Binding Cross-Agent Isolation & Lifecycle Hygiene

## 1. Unified Live-Agent Verification (`radar.AgentDriverKey`)
- Extend `radar.AgentDriverKey(paneID)` so after checking `agentclient` and walking the process subtree (`driverKeyFromSubtree`), if the subtree returns `""`, it falls back to matching `pane_current_command` via `cmdIsLiveAgent` (including `claudeVersionRe` for version-named native Claude binaries).
- Returns `""` when the foreground command is unknown or stubbed, ensuring fail-safe compatibility with minimal tmux stubs while rejecting confirmed cross-agent mismatches (`liveKey != "" && rec.Agent != "" && rec.Agent != liveKey`).

## 2. Read-Path Enforcement
- `transcriptPaneReadFull` (`internal/app/serve.go`): reject mismatched `rec.Agent != liveKey` with `server.ErrConversationUnassociated`.
- `transcriptObservedForPane` (`internal/app/serve.go`): reject `liveKey != "" && liveKey != "codex"` with `server.ErrConversationUnassociated`.
- `participantProfile` (`internal/app/participantprofile.go`): reject mismatched `r.Agent != liveKey` with `sessionpolicy.ErrUnverified`.
- `lastReply` (`internal/hook/summary.go`): only fall back to `resume.LoadLive(loc)` when `agentKey == "" || rec.Agent == agentKey`.
- `attributionMap` (`internal/hq/eventsattr.go`): skip resume records whose `rec.Agent` conflicts with `agents.KeyForLabel(p.Agent)` when the pane is identified as a different live agent.

## 3. Hook Ownership, Launcher & Marker Hygiene
- `ownsPane(loc, agentKey, sid)`: return `true` immediately when `prev.Agent != "" && agentKey != "" && prev.Agent != agentKey`.
- `launcherFor(loc, pane, agentKey, event)`: only carry forward `prev.Launcher` when `prev.Agent == "" || prev.Agent == agentKey`.
- `SessionStart`: when `agentSession == ""` and an incumbent record belongs to a different agent (`prev.Agent != agentKey`), remove the stale cross-agent record (`resume.Remove(loc)`). Clear `UsageWarnPath(pane)` on `SessionEnd` and non-`sameSessionTurn` `SessionStart`. Clear `BackgroundPath(pane)` on `StopFailure`.
- `isAgySubagentHook`: re-check after `paneFromAncestry` when `$TMUX_PANE` was empty; check `isAgySubagentOfPane` before trusting `lastUserInput`; fall back to compact `transcript.jsonl` if `transcript_full.jsonl` tail exceeds 256 KB.

## 4. Client Cache Isolation (Web + Mobile)
- Web `chatScope(a)` includes `a.agent`; `pollConversationStatus` and tile refresh reset cached turns/history/ETag whenever `chatScope` changes (while same-scope transient 409 continues to preserve turns per `CAS-004`).
- Mobile `DetailScreen` resets optimistic pending-prompt state on `[client, chatIdentity]`, and both `DetailScreen` and `HQScreen` clear `etagRef.current` on association `409`.

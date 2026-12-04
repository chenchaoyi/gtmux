# Tasks: pane-binding-cross-agent-isolation

- [ ] 1. Record and commit sealed test design in `docs/test/designs/pane-binding-cross-agent-isolation.json`.
- [ ] 2. Enhance `radar.AgentDriverKey` (live foreground command + version-named Claude fallback) and fix stale `pane_title` handling in `classifyAgent`/`identifyPane`.
- [ ] 3. Enforce live-agent verification in `transcriptPaneReadFull`, `transcriptObservedForPane`, `participantProfile`, `hook.lastReply`, and `hq.attributionMap`.
- [ ] 4. Fix `ownsPane`, `launcherFor`, cross-agent `SessionStart` cleanup (`resume.Remove`), `usagewarn`/`bg` cleanup, `panePlainDirs`/`ReapOrphanTurnMarkers`, and Antigravity subagent hook guards.
- [ ] 5. Isolate Web `chatScope` / tile refresh on agent change and Mobile `DetailScreen`/`HQScreen` pending-prompt + association ETag resets.
- [ ] 6. Update bilingual `docs/test/TEST-PLAN.md` and `docs/test/TEST-PLAN.zh.md` with mandatory State Transition & Stale-State Chaos coverage.
- [ ] 7. Implement tests (`PBI-001`–`PBI-005`), update `docs/test/implementations.json`, refresh & verify test design, archive OpenSpec, run gates, and open PR.

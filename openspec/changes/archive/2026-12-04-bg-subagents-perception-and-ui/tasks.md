# Tasks: bg-subagents-perception-and-ui

- [ ] 1. Record and commit sealed test design in `docs/test/designs/bg-subagents-perception-and-ui.json`.
- [ ] 2. Extend `internal/state` with `BackgroundItem`, `WriteBackgroundItems`, and `ReadBackgroundDetail` (JSON + legacy TSV compatible).
- [ ] 3. Update `internal/hook` (`agy.go`, `hook.go`) to emit `bg_items` for subagents/tasks and suppress premature desktop `done` alerts when `bgCount > 0`.
- [ ] 4. Fix `internal/radar/agy_bg.go` and `internal/radar/agents.go` to parse `N subagent(s)` (soft-wrap tolerant) and `● Agent(...)` lines, merge `bg_items`, expose `bg_items` in `agentJSON`, and propagate `BgSig` to `server.AgentStatus`.
- [ ] 5. Suppress premature `"done"` push alerts in `internal/server/completion.go` while `a.Bg` is true.
- [ ] 6. Upgrade `StatusBadge` (`idle && bg && !error` → amber hourglass badge) across Mobile (`StatusBadge.tsx`, `AgentRow.tsx`, `DetailScreen.tsx`), macOS (`Components.swift`, `AgentStore.swift`), and Web (`app.js`).
- [ ] 7. Render structured `bg_items` parallel list and subagent-aware labels in Mobile (`types.ts`, `ChatView.tsx`, `detailHeaderBg.ts`) and Web (`app.js`, `style.css`).
- [ ] 8. Add and run unit tests across Go, Mobile, macOS, and Web; update `docs/test/implementations.json`, refresh test design, validate & archive OpenSpec, run full local gates, and open PR.

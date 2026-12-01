# Tasks: Conversation Background Task Indicator

- [x] Seal and commit test design `docs/test/designs/chat-background-task-indicator-20261201.json` (`CBT-001`..`CBT-003`) before editing tests.
- [x] Extend `internal/radar/agents.go` to attach `bg`/`bg_count`/`bg_text` across `idle`, `working`, and `waiting` states and add `TestCBT001` in `internal/radar/agy_bg_test.go`.
- [x] Add `TestIds.detail.chatBackground` and render the amber background-task bar in `mobileapp/src/ui/ChatView.tsx` (with Live View tap-to-inspect), plus unit tests in `mobileapp/src/ui/ChatView.backgroundTask.test.tsx`.
- [x] Update Web `syncChatLive` / `paintLive` in `internal/server/web/app.js` and `internal/server/web/style.css` for `idle + bg` and `working + bg`, plus tests in `internal/server/web/app.test.cjs`.
- [x] Map test selectors in `docs/test/implementations.json`, refresh catalogue, validate and archive OpenSpec change, and pass `make check`, `cd mobileapp && npm run check`, `node --test internal/server/web/app.test.cjs`, `./scripts/check-design.sh`, and `scripts/test_design.py --pr-history`.

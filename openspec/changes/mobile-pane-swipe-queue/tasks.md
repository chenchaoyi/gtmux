## Tasks

- [ ] Finalize open design decisions with user (sibling panes vs Radar queue ordering, gesture conflict model, post-approval next-waiting pill)
- [ ] Author `design.md` and delta specs under `specs/` and validate with `openspec validate mobile-pane-swipe-queue --strict`
- [ ] Seal test design in `docs/test/designs/mobile-pane-swipe-queue.json` before test code
- [ ] Implement pure pane-queue navigation model and `DetailScreen` quick-switch controls for iOS, iPad, and Android
- [ ] Add Jest and E2E tests covering gesture safety, empty/single-pane cases, and waiting queue transitions

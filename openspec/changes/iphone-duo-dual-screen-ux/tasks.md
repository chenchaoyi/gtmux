# Tasks: iPhone Duo Dual-Screen Workbench & Tabletop Flex UX

- [ ] 1. Add `mobileapp/src/duo/layout.ts`, `DuoWorkbenchToggle.tsx`, `DuoDualPaneView.tsx`, and `DuoTabletopLayout.tsx`.
- [ ] 2. Wire thin posture delegation hooks into `SplitShell.tsx` (crease-aligned sidebar & dual-workbench sidebar auto-hide) and `DetailScreen.tsx` (dual-screen toggle + dual-pane/tabletop delegation reusing existing `chatEl`/`termEl`/controls).
- [ ] 3. Add Jest unit and component tests (`src/duo/layout.test.ts`, `src/duo/DuoLayouts.test.tsx`, and `SplitShell.duo.test.tsx`), map selectors in `docs/test/implementations.json`, and refresh test design.
- [ ] 4. Archive OpenSpec change `iphone-duo-dual-screen-ux`, verify `cd mobileapp && npm run check` and `./scripts/check-design.sh`.

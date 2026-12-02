# Design: iPhone Duo Dual-Screen Workbench & Tabletop Flex UX

## Modularity & Non-Forking Rules

- All Duo-specific geometry, toggle UI, dual-pane frame, and tabletop control deck live in `mobileapp/src/duo/`:
  - `layout.ts`: pure `duoSplitSidebarGeometry`, `shouldUseDuoDualScreen`, `shouldUseDuoTabletop` helpers.
  - `DuoWorkbenchToggle.tsx`: renders `null` unless `posture.kind === 'flat-landscape'`.
  - `DuoDualPaneView.tsx`: side-by-side container aligning `primary` (Chat) and `secondary` (Terminal) across `posture.creaseOffset` with `posture.gutterSize`.
  - `DuoTabletopLayout.tsx`: top/bottom flex container placing live output above the horizontal fold and a quick-key + approval + composer control deck below the fold.
- `SplitShell.tsx` and `DetailScreen.tsx` delegate only when `posture.isFoldable` is true and reuse their already-mounted `chatEl`, `termEl`, `SessionInteractionCard`, `SendFailedBar`, and `Composer` trees without duplicating polling or input delivery logic.
- Ordinary iPhone, iPad, and Android (`posture.kind === 'none'`) render zero Duo components and follow the exact existing tree.

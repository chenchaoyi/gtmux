# Tasks: Adaptive Mounted SplitShell & Isolated Foldable Hinge Module

- [ ] 1. Upgrade `WorkspaceContext.tsx`, `SplitShell.tsx`, `DetailScreen.tsx`, `HQScreen.tsx`, `DiffModal.tsx`, `UsageSheet.tsx`, and `App.tsx` to use the unified mounted adaptive `SplitShell` with live `windowMetrics` and horizontal safe-area edges.
- [ ] 2. Add isolated native `mobileapp/ios/GtmuxMobile/HingeBridge.m` (cross-SDK guarded with `__has_include(<UIKit/UIHingeInteraction.h>)` and `@available(iOS 27.1, *)`) and register it in `project.pbxproj`.
- [ ] 3. Add isolated `mobileapp/src/duo/posture.ts` and `mobileapp/src/duo/HingeContext.tsx` and wire `HingeProvider` into `App.tsx`.
- [ ] 4. Add/update Jest tests (`SplitShell.resize.test.tsx`, `shellDrift.test.ts`, `WorkspaceContext.test.tsx`, `src/duo/posture.test.ts`, `src/duo/HingeContext.test.tsx`), map selectors in `docs/test/implementations.json`, and refresh test design.
- [ ] 5. Archive OpenSpec change `duo-adaptive-shell-hinge`, verify `npm run check`, Objective-C syntax check on `HingeBridge.m`, and `./scripts/check-design.sh`.

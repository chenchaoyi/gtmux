# Design: Adaptive Mounted SplitShell & Isolated Foldable Hinge Module

## Architectural Principles

- **Share what does not differ**: `SplitShell`, `WorkspaceContext`, `DetailView`, `HQView`, `PaneBrowserView`, and horizontal safe-area handling are shared across ordinary iPhone, iPad, Android, and iPhone Duo with zero device-specific forks.
- **Isolate foldable hardware**: Native `UIHingeInteraction` observation lives exclusively in `mobileapp/ios/GtmuxMobile/HingeBridge.m`, and JS posture/crease geometry lives exclusively in `mobileapp/src/duo/` (`posture.ts`, `HingeContext.tsx`).
- **Cross-SDK compile safety**: `HingeBridge.m` gates `<UIKit/UIHingeInteraction.h>` with `#if __has_include(<UIKit/UIHingeInteraction.h>)` and `@available(iOS 27.1, *)`, compiling cleanly on both Xcode 26.3 CI and Xcode 27.2+ SDKs.

## Key Components

1. `WorkspaceContext.tsx`: adds `selectionRevision`, `initialize(sel)` (for regular-mode initial selection without hiding the compact list), and `inlineSelection` / `onInlineSelect`.
2. `SplitShell.tsx`: keeps `workspace-list` (`RadarPanel`) and `workspace-reader` (`DetailView` / `HQView` / `PaneBrowserView`) mounted across `compact ↔ regular` transitions, reads live width from `ui/windowMetrics`, preserves `detailFullscreen`, `onShowSidebar`, `activeSection`, `RadarReadState`, `openDiffRequest`, and Android `BackHandler`.
3. `HingeBridge.m`: attaches `UIHingeInteraction` to the key window's `rootViewController.view` when available on iOS 27.1+, emitting `gtmuxHingeChange` events and resolving `currentHingeState()`.
4. `mobileapp/src/duo/posture.ts` & `HingeContext.tsx`: classifies device posture (`none | closed | flat-landscape | flat-portrait | tabletop`) and crease geometry cleanly with deterministic test override support.

# Proposal: Adaptive Mounted SplitShell & Isolated Foldable Hinge Module

## Why

Folding or unfolding an iPhone Duo (or resizing an iPad Stage Manager / Split View window) crosses the `compact ↔ regular` size-class boundary (`466×678 pt` folded vs `951×669 pt` unfolded). Unmounting the active session screen across that transition drops composer drafts, scroll anchors, Diff modals, and Trace state. At the same time, leveraging iPhone Duo's real hinge posture (`UIHingeInteraction`, iOS 27.1+) requires clean isolation so ordinary iPhones, iPads, and Android devices share the adaptive shell with zero device forks while hinge sensing stays completely modular and compiles cleanly on both Xcode 26.3 CI and Xcode 27.2+.

## What Changes

1. **Unified Mounted Adaptive `SplitShell` (shared across all devices, zero device forks)**:
   - Keep `RadarPanel` (`workspace-list`) and the active reader (`workspace-reader`: `DetailView`, `HQView`, `PaneBrowserView`) mounted across `compact ↔ regular` transitions via `inlineSelection` in `WorkspaceContext` and display toggling in `SplitShell`, preserving drafts, scroll position, fullscreen, sidebar toggle, Diff, and Trace.
   - Route `SplitShell` and `DiffModal` window dimensions through `useWindowDimensions` from `ui/windowMetrics` and apply horizontal safe-area edges (`left`/`right`) across `SplitShell`, `HQScreen`, `DiffModal`, and `UsageSheet`.
2. **Isolated Native `GtmuxHinge` Bridge (`mobileapp/ios/GtmuxMobile/HingeBridge.m`)**:
   - Self-contained `RCTEventEmitter` guarded by `#if __has_include(<UIKit/UIHingeInteraction.h>)` and `if (@available(iOS 27.1, *))` so both Xcode 26.3 (`iOS 26.2 SDK`) and Xcode 27.2 (`iOS 27.2 SDK`) compile cleanly without modifying `AppDelegate.swift`.
   - Observes `UIHingeInteraction` on the active scene window root view and emits `{available, status, angle}` updates (`closed`, `partiallyOpen`, `fullyOpen`, `unknown`) or `{available: false}` on non-hinge devices.
3. **Isolated JS Foldable Posture Module (`mobileapp/src/duo/`)**:
   - `posture.ts`: pure posture & crease-geometry classifier (`classifyPosture`) mapping `{width, height, hinge}` to `none | closed | flat-landscape | flat-portrait | tabletop` with crease axis, offset, pane dimensions, and gutter size.
   - `HingeContext.tsx`: thin `HingeProvider` + `useDevicePosture()` hook (complete no-op when `GtmuxHinge` is absent or unavailable; supports deterministic test/preview override).

## Surfaces

- **terminal**: No changes.
- **menubar**: No changes.
- **phone**: Shares the unified mounted `SplitShell` and horizontal safe-area insets; receives live foldable posture on hinge-capable devices via the isolated `src/duo/` module while ordinary iPhones remain unaffected (`posture.kind === 'none'`).
- **iPad**: Shares the exact same unified mounted `SplitShell` and horizontal safe areas so Stage Manager / Split View resize preserves drafts and reader state without device forks.
- **Web**: No changes.

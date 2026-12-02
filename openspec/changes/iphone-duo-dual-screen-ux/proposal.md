# Proposal: iPhone Duo Dual-Screen Workbench & Tabletop Flex UX

## Why

With the clean `UIWindowScene` lifecycle (Phase 1) and the unified mounted `SplitShell` + isolated `GtmuxHinge` / `src/duo/` posture module (Phase 2) in place, iPhone Duo can now go beyond basic resize compatibility and actively exploit its dual-screen foldable hardware while keeping ordinary iPhone, iPad, and Android code paths untouched and maintainable.

## What Changes

All foldable-specific layout and UI components live strictly inside `mobileapp/src/duo/` and compose existing views (`RadarPanel`, `ChatView`, `NativeTerm`, `SessionInteractionCard`, `Composer`) with zero duplicated business logic:

1. **Crease-Aligned Unfolded Split (`mobileapp/src/duo/layout.ts` + thin `SplitShell` hook)**:
   - When `posture.kind === 'flat-landscape'` (`951×669 pt`), `SplitShell` aligns the sidebar/reader divider to the physical center crease with a safe crease gutter so no controls or cards straddle the fold.
2. **Unfolded Dual-Screen Workbench (`mobileapp/src/duo/DuoDualPaneView.tsx` + `DuoWorkbenchToggle.tsx`)**:
   - On `flat-landscape` agent sessions, expose a subtle bilingual `Dual` / `双屏` toggle in the session controls bar.
   - Enabling Dual-Screen Workbench collapses the sidebar and displays the existing `Chat` view on the left half and live `Terminal` view on the right half simultaneously across the physical crease — zero duplicated polling or state, and completely invisible on non-foldable devices (`posture.kind === 'none'`).
3. **Half-Folded Tabletop Flex Mode (`mobileapp/src/duo/DuoTabletopLayout.tsx`)**:
   - When `posture.kind === 'tabletop'` (`UIHingeStatusPartiallyOpen`), automatically arrange the active session across the horizontal hinge crease: unobstructed live session output on the top half, a clear crease indicator bar across the fold, and an ergonomic Tabletop Control Deck on the bottom half (quick terminal action keys `Esc / Ctrl+C / Tab / ↑ / ↓ / ⏎` + existing waiting `SessionInteractionCard` + `SendFailedBar` + `Composer`).

## Surfaces

- **terminal**: No changes.
- **menubar**: No changes.
- **phone**: Adds isolated Duo dual-screen and tabletop layouts under `mobileapp/src/duo/` triggered exclusively by live foldable posture; ordinary iPhones (`posture.kind === 'none'`) keep their exact existing layout and zero extra chrome.
- **iPad**: Unchanged (`posture.kind === 'none'`).
- **Web**: No changes.

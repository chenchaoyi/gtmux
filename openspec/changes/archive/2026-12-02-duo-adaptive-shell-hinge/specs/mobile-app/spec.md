## ADDED Requirements

### Requirement: Mounted adaptive SplitShell preserves reader state across size-class transitions
`SplitShell` SHALL keep the selected workspace reader (`DetailView`, `HQView`, or `PaneBrowserView`) and `RadarPanel` mounted across `compact ↔ regular` window resizes so folding, unfolding, or resizing never drops composer drafts, scroll position, Diff, or Trace state, while preserving horizontal safe-area insets on screens and modals.

#### Scenario: Folding and unfolding preserves mounted reader state
- **WHEN** a user opens a session in `SplitShell`, edits draft state, expands from compact to regular, and folds back to compact
- **THEN** the mounted `DetailView` instance and its state remain intact without remounting, and returning to the compact list or pressing hardware back works cleanly

### Requirement: Isolated foldable hinge bridge and posture classifier
The iOS app SHALL expose an isolated `GtmuxHinge` native module that compiles cleanly across iOS 26.x and iOS 27.1+ SDKs and observes `UIHingeInteraction` when available, and JS SHALL classify foldable postures (`none`, `closed`, `flat-landscape`, `flat-portrait`, `tabletop`) and crease geometry inside `mobileapp/src/duo/` without altering ordinary phone or iPad behavior when no hinge is present.

#### Scenario: Ordinary non-hinge device reports posture none
- **WHEN** `GtmuxHinge` is absent or reports `available: false`
- **THEN** `useDevicePosture()` returns `kind: 'none'` and `isFoldable: false`, leaving ordinary phone, iPad, and Android layouts completely unchanged

#### Scenario: Foldable hinge states map to accurate crease geometry
- **WHEN** a foldable device reports `closed`, `fullyOpen` (landscape or portrait), or `partiallyOpen`
- **THEN** `classifyPosture()` returns the corresponding posture (`closed`, `flat-landscape`, `flat-portrait`, or `tabletop`) along with the physical crease axis, offset, pane dimensions, and safe gutter size

## ADDED Requirements

### Requirement: Crease-aligned dual-screen workbench on unfolded iPhone Duo
When a foldable device is in `flat-landscape` posture, `SplitShell` SHALL align its sidebar/reader seam with the physical center crease using a safe crease gutter, and `DetailView` SHALL offer an isolated `Dual` / `双屏` toggle that renders the existing Chat and Terminal views simultaneously on the left and right halves across the crease without duplicating polling or altering non-foldable devices.

#### Scenario: Ordinary non-foldable device renders zero Duo chrome
- **WHEN** `posture.kind === 'none'` (ordinary iPhone, iPad, or Android)
- **THEN** `SplitShell` uses the standard `sidebarWidth(width)` with no crease gutter and `DetailView` renders neither the Duo toggle nor any Duo layout wrapper

#### Scenario: Unfolded flat-landscape Duo aligns split to crease and supports live Chat+Terminal dual-screen mode
- **WHEN** `posture.kind === 'flat-landscape'` (e.g. `951×669 pt`)
- **THEN** `SplitShell` aligns the sidebar width to `posture.primarySize` with a `posture.gutterSize` crease gutter, and enabling the `Dual` / `双屏` toggle hides the sidebar and displays live Chat on the left screen and live Terminal on the right screen across the crease

### Requirement: Half-folded tabletop flex layout on partially open iPhone Duo
When a foldable device enters `tabletop` posture (`UIHingeStatusPartiallyOpen`), `DetailView` SHALL automatically arrange the session across the horizontal hinge crease with unobstructed live session output on the top half and an ergonomic control deck (quick terminal keys, waiting approval card, failure recovery, and composer) on the bottom half.

#### Scenario: Half-folded tabletop posture splits display and control deck across the horizontal fold
- **WHEN** `posture.kind === 'tabletop'` and the session is not fullscreen
- **THEN** `DuoTabletopLayout` sizes the top display to `posture.primarySize`, inserts a `posture.gutterSize` crease bar, and places quick terminal keys (`Esc`, `Ctrl+C`, `Tab`, `↑`, `↓`, `⏎`) together with the existing composer and approval controls on the bottom half

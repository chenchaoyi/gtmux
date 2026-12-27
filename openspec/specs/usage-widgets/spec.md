# usage-widgets Specification

## Purpose
Display trusted provider capacity or local output records in bounded, credential-free system widgets.

## Requirements

### Requirement: Provider usage at a glance

The system SHALL offer iOS/iPadOS 17+ Home Screen and Lock Screen usage widgets using the existing provider usage report. It SHALL preserve quota and balance units, identify the source server, expose the reading time, and distinguish unavailable, historical and expired data from current readings. It SHALL NOT infer a subscription or reset an expired quota to zero.

#### Scenario: Recorded window expires

- **WHEN** a widget reaches the recorded reset time without a new report
- **THEN** it shows that an updated reading is needed instead of presenting the old percentage as current capacity

### Requirement: Credential-free widget snapshots

The widget extension SHALL read only a bounded typed snapshot from its shared container, without pairing credentials, host URLs, conversation content or provider account identifiers. Refresh work SHALL remain in the parent application using the current owner connection, enforce cancellation and response limits, reject redirects, and discard results from a previous selected server. Disconnect, guest selection, unpair and authorization rejection SHALL clear shared usage state.

#### Scenario: Server changes during a refresh

- **WHEN** a previous server response arrives after selection changes
- **THEN** it cannot replace the new server snapshot or restore removed data

### Requirement: Native platform delivery is explicit

The snapshot model and SwiftUI views SHALL be shared by iOS/iPadOS widgets and
a separately compiled native macOS 14+ sandboxed WidgetKit extension. The Mac app
SHALL embed the extension and its resource bundle and sign it before the parent.
Both bundles SHALL contain resolvable configuration metadata and matching release
and build versions. The initial configuration SHALL permit Automatic selection.

#### Scenario: Install both Mac bundles

- **WHEN** the Mac app ships
- **THEN** the signed extension and resources are embedded with matching versions and Automatic selection

### Requirement: Native widget isolation

Native Mac delivery SHALL use a separate signer-derived team-prefixed App Group,
not the iOS container or shared credentials. The CLI SHALL have no group grant;
the extension SHALL have no network or automation grant. iPhone widget Continuity
SHALL be described separately. Refresh timing SHALL remain subject to WidgetKit
and background execution budgets.

#### Scenario: Background refresh is delayed

- **WHEN** the platform postpones refresh work
- **THEN** the widget identifies the old reading and offers an app entry point without claiming a live connection

### Requirement: Saved provider choice remains explicit

Widget configuration SHALL offer Automatic and the distinct providers present in the display snapshot, with stable nonempty identifiers and readable names. Automatic SHALL prioritize current readings over older readings, then the most constrained quota. Selecting an unavailable provider SHALL show unavailable data rather than choosing another provider.

#### Scenario: Selection persists beyond the editor

- **WHEN** a user selects DeepSeek in the system widget editor
- **THEN** the rendered widget uses the saved DeepSeek choice and shows its available recorded output or actual capacity reading with the correct units

### Requirement: Recorded output is a distinct fallback

Usage widgets SHALL display an agent's recorded daily and seven-day output tokens
when the report has no quota or balance reading for that agent. They SHALL identify
the data as local records, retain the source day and scan time, and never convert
tokens into money, remaining quota or an account-wide billing claim. Absent history
SHALL remain unavailable, while an explicitly reported zero SHALL remain zero.

#### Scenario: DSH has output history but no balance

- **WHEN** the report contains DSH output history and no DSH capacity reading
- **THEN** selecting DSH displays recorded output tokens with a local-record label and no currency or quota gauge

#### Scenario: A cached day ends

- **WHEN** the recorded day no longer matches the display's current calendar day
- **THEN** the widget labels the recorded date instead of calling the value today's output

#### Scenario: Capacity data is available

- **WHEN** the same provider has an actual quota or balance reading
- **THEN** that reading retains its original units and takes precedence over the output fallback

### Requirement: Bounded native Mac refresh and handoff

The menu-bar parent SHALL poll the existing usage CLI only when a native usage widget
is configured, at least 60 seconds between starts, with bounded time/output and no
overlap. Timeline reload requests SHALL be at least 300 seconds apart. Failure SHALL
retain a dated reading rather than invent a current value. The sandboxed extension
SHALL read only the existing typed bounded display projection.

#### Scenario: No widget or overlapping refresh

- **WHEN** no native widget is configured or a poll is already running
- **THEN** the parent SHALL NOT launch a new usage poll

#### Scenario: Widget opens usage

- **WHEN** the app receives the exact usage shortcut without credentials, query,
  fragment, port or alternate path
- **THEN** it SHALL open the existing usage page without starting HQ
- **AND** generic reopen focus SHALL NOT jump to a terminal instead

#### Scenario: Unsigned local build

- **WHEN** no Developer ID team can be derived
- **THEN** the extension may compile but SHALL NOT claim group sharing or receive the
  iOS container as a fallback

### Requirement: Shared widget identity and delivery coverage

The Home Screen and native Mac usage widgets SHALL reuse the colored gtmux app mark and shared view composition. Provider marks SHALL remain distinct from the product identity. Server names SHALL truncate within the header, while the quota and reading time remain legible. The release scope classifier SHALL include shared widget sources, resources and package configuration as iOS inputs, excluding shared tests and documentation.

#### Scenario: Only a shared widget resource changes

- **WHEN** a release changes the shared widget brand resource without changing React Native code
- **THEN** mobile delivery requires a new package and both widget targets receive the canonical app mark

### Requirement: Compact shared medium widget layout

The shared Apple medium usage view SHALL avoid duplicate stacked identity headers, keep the primary value and window label together, and retain visible source and reading time within its fixed frame. Single-provider zero, stale, expired and long-label states and multi-provider output/quota states SHALL preserve existing units and freshness semantics in light and dark appearance.

#### Scenario: A provider reports zero weekly usage

- **WHEN** the medium widget shows one provider with a long server name
- **THEN** zero remains an actual zero and the updated reading footer remains visible without a second identity header

### Requirement: Scoped usage and omissions
The Apple Home Screen and Mac widgets SHALL associate quota readings with their provider and applicable model and period. The overview SHALL disclose omitted providers and quota windows and separately count hidden current exhausted limits. Stale or expired values SHALL NOT rank as current exhausted limits.

#### Scenario: Multiple providers
- **WHEN** at least three providers have readings
- **THEN** the automatic medium view prioritizes three distinct providers, and the large view groups up to six

#### Scenario: Explicit comparison
- **WHEN** two distinct agents are pinned
- **THEN** the medium widget compares their windows without silently substituting another agent
- **AND** tapping continues to open the full Usage page

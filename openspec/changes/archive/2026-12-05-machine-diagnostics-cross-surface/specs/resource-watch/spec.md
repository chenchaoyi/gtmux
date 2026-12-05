# Delta Specification: resource-watch

## ADDED Requirements

### Requirement: Subprocess drilldown and bounded trend history

Per-pane resource attribution SHALL record the pane subtree process count (`procs`) and heaviest process (`top_cmd`, `top_rss_mb`) during the existing process-tree walk on both macOS and Linux. `CurrentResource` SHALL attach an in-memory bounded ring buffer (`history`, at most 24 samples of `{at, mem_free_pct, disk_use_pct, load_ratio}`) without disk writes.

#### Scenario: Multi-process pane exposes heaviest child process

- **WHEN** a live pane's process subtree contains multiple processes (e.g. a shell running `node` and `go`)
- **THEN** `resource.agents[pane]` reports `procs` equal to the subtree count, `top_cmd` equal to the heaviest process basename, and `top_rss_mb` equal to its RSS in MB

#### Scenario: In-memory history stays bounded without disk I/O

- **WHEN** `CurrentResource` samples repeatedly over time
- **THEN** `report.history` retains at most 24 ordered samples in memory and never writes trend files to disk

### Requirement: Cross-surface read-only machine diagnostics

Owner-authorized desktop, mobile (phone and iPad), and Web surfaces SHALL present read-only machine diagnostics from the core `resource` snapshot: language-independent severity highlights, multi-condition summaries, sortable session process lists with subprocess drilldown and pane navigation, and localized orphan hints with copyable commands. Destructive process termination SHALL remain excluded from read-only views, and guest tokens SHALL NOT access host process or orphan details.

#### Scenario: Remote owner inspects heavy pane from Phone, iPad, or Web

- **WHEN** an authenticated owner opens Machine diagnostics in Mobile `UsageSheet` or Web HQ
- **THEN** they see active session processes sorted by RSS or CPU with subprocess summaries, can tap/click a row to jump to that session, and can copy localized orphan cleanup commands without raw markdown backticks

#### Scenario: Guest share token cannot view host processes

- **WHEN** a guest share link accesses the Web or mobile API
- **THEN** `/api/usage` remains owner-only (`403`) and Web HQ does not expose host process or orphan lists

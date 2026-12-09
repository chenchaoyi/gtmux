## ADDED Requirements

### Requirement: First-Class Non-Blocking Proposal Tray and Closed Feedback Loop
The HQ workspace MUST store and expose first-class non-blocking proposals (`Proposal`) separately from blocking `Needs Input` items, supporting 1-tap disposition (`approve`, `defer`, `dismiss`, `always`) with closed feedback into `advice` and `knowledge`.

#### Scenario: Creating and approving a proposal updates workspace and advice ledger
- **WHEN** HQ creates a proposal via `gtmux hq proposals create` with category, summary, `why_now`, `proposed_action`, `autonomy_level`, and `reversibility`
- **THEN** the proposal is stored in `hqworkspace`, linked to a new `advice` record, and projected in `Overview.Proposals` across CLI, Web, Mobile, and macOS
- **AND** acting with `approve` transitions the proposal to `approved` and marks the linked `advice` record `taken`.

#### Scenario: Standing auto-allow refuses irreversible or L4 proposals and records preference on reversible L1/L2
- **WHEN** a user invokes `always` on an irreversible or L4 proposal
- **THEN** the store rejects the action without mutating state or creating a preference
- **WHEN** a user invokes `always` on a reversible L1 or L2 proposal
- **THEN** the proposal transitions to `always_allowed`, the linked `advice` record is marked `taken`, and a `KindPreference` entry is recorded in `internal/knowledge`.

### Requirement: Flow and Breakpoint Presence Estimation
`gtmux serve` MUST estimate commander presence (`deep_focus`, `breakpoint`, `available`, `away`) without CGO by combining platform HID idle time (macOS `ioreg`, graceful fallback on non-macOS) with tmux client activity.

#### Scenario: Sustained active typing enters DeepFocus and window switch or return from away enters Breakpoint
- **WHEN** the commander stays active in the same tmux window/pane beyond the focus hold threshold
- **THEN** the estimator classifies presence as `deep_focus`
- **WHEN** the commander switches windows or returns after extended away idle
- **THEN** the estimator classifies presence as `breakpoint`.

### Requirement: Single-Flight Repo and Branch Action Lease
Autonomous L2 actions MUST acquire a kernel-flock `(repo_root, branch, action_kind)` lease and `CheckCommanderYield` MUST fail closed (`action-lease-held`) when another process holds the lease.

#### Scenario: Concurrent action on same repo and branch yields cleanly
- **WHEN** one worker holds an active action lease for `(repo, branch, kind)`
- **THEN** a second acquire attempt for the same canonical tuple fails with contention and `CheckCommanderYield` returns `Yield: true` with reason `"action-lease-held"`.

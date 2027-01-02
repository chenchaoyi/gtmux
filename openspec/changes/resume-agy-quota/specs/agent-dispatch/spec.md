## ADDED Requirements

### Requirement: Bounded Antigravity quota recovery
HQ SHALL resume only followed, authorized unfinished Antigravity work after confirmed exhaustion and fresh same-pool recovery. It SHALL yield to user activity, holds and concurrent writers. Only the recognized quota sheet with blank input may receive one Escape. The sender SHALL recheck the composer, use verified dispatch and require new transcript input and work. Uncertainty SHALL remain visible without retry.

#### Scenario: Recovery after the quota reset
- **WHEN** the same eligible worker is blocked on the recognized sheet, its session and weekly windows have capacity and HQ confirms current authority
- **THEN** the worker can receive one continuation after dismissal and a fresh empty-box check
- **AND** the same episode cannot submit a second continuation

#### Scenario: Refusal or uncertain progress
- **WHEN** evidence is stale, scope changes, a user acts, another menu appears, or receipt and work cannot be established
- **THEN** the system holds or reports the uncertain attempt without selecting an option or replaying input

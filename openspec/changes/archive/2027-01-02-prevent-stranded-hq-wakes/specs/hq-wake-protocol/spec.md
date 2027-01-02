## ADDED Requirements

### Requirement: Bounded terminal input and visible wake stalls
HQ SHALL bound each terminal paste to 800 UTF-8 bytes including framing, retain whole notices and relay priority, and verify the same target and stable exact draft before any continuation or Enter. Late receipts SHALL stop repair. Folded counts SHALL trigger health reporting for persistent stalls, never input.

#### Scenario: Last entry would fold the batch
- **WHEN** revalidated messages fit separately but their final framed batch would exceed the limit
- **THEN** the receiver gets complete notices within the budget, and deferred messages remain independently deliverable

#### Scenario: Terminal obscures a pending paste
- **WHEN** a recorded attempt remains folded on the same idle terminal and no receipt exists
- **THEN** the operator can see the blockage without another wake, and no key is sent on the strength of a character count

#### Scenario: Reset draft renders late
- **WHEN** the reset target remains unchanged and an empty composer renders the exact command after a delay
- **THEN** the sender can wait for two stable frames before the first Enter and never repeats a possibly submitted command

#### Scenario: A turn starts after repair
- **WHEN** a repair or rescue sends Enter while another batch is queued
- **THEN** end this drain and recheck readiness on a later tick before the next submission

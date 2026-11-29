## ADDED Requirements

### Requirement: Uncertain native wakes reconcile across reboots and confirmed turns

Hardlinked native wake claims whose mount device ID (`st_dev`) changes across an OS reboot while retaining identical inode, ctime, and SHA-256 with their pin anchor SHALL park and archive cleanly without raising `claim-conflict`.

Uncertain native wakes attested in `events.jsonl` or superseded by a later confirmed wake after a 5-minute settle window SHALL archive into `terminal-archive.jsonl` and clear `submission-unknown` health debt once no uncertain wakes remain.

#### Scenario: Reboot-renumbered claim and superseded uncertain wake settle cleanly

- **WHEN** an interrupted `.sending` or `.native-uncertain` claim has a reboot-renumbered `st_dev` matching its `.pin` inode/SHA-256, or a replaceable uncertain wake is followed by a confirmed wake after 5 minutes
- **THEN** recovery parks and archives the evidence into `terminal-archive.jsonl` and clears `claim-conflict` and `submission-unknown` from `ReadHealth`

### Requirement: Active HQ turns extend queue stall thresholds

While the HQ pane holds a fresh active-turn marker (`< 45 minutes`), queued wakes waiting for the turn to end SHALL NOT trigger `stalled` health alerts at the 10-minute idle threshold.

#### Scenario: HQ executes a 20-minute turn with queued wakes

- **WHEN** HQ has an active turn marker younger than 45 minutes and wakes have waited 20 minutes
- **THEN** `ReadHealth` and `Degraded` do not report `stalled`

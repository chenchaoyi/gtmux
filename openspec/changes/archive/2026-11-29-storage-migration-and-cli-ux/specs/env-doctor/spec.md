## ADDED Requirements

### Requirement: Storage layout markers survive volume device renumbering

Persisted storage-layout journals and terminal-input cutover records SHALL validate directory and file identities by requiring containment on the live `state.Dir()` filesystem device (`st_dev`) plus matching `st_ino` and `st_mode`, surviving APFS `st_dev` renumbering across OS reboots while preserving cross-mount, symlink, and inode-replacement checks.

#### Scenario: APFS volume receives a new `st_dev` across reboot

- **WHEN** `.storage-layout-transition.json` or `terminal-input-cutover.json` records a pre-reboot `Dev` while the post-reboot volume has a new `st_dev` and identical `st_ino` and `st_mode` on `state.Dir()` and its markers
- **THEN** `state.CheckStorageLayout()`, `agentclient`, `Gtmux.app` (`Paths.swift`), and the DSH terminal bridge accept the layout without fencing commands or redirecting paths to `/dev/null`

### Requirement: Zero-reboot interactive storage migration

`gtmux doctor` and `gtmux doctor --fix` SHALL NOT require an OS reboot to migrate storage to purpose categories. Outside `tmux`, `gtmux doctor --fix` SHALL refresh owned DSH bridges, enter storage migration directly rather than `tmux`-dependent repair, pause and relaunch `Gtmux.app` alongside managed services after confirmation, and coordinate active `server-mode`.

#### Scenario: Running `gtmux doctor --fix` outside `tmux` while `Gtmux.app` is open

- **WHEN** `tmux` is stopped and the user runs `gtmux doctor --fix` in a standalone terminal while `Gtmux.app` is running
- **THEN** `gtmux doctor --fix` enters the storage migration workflow instead of failing on missing live `tmux` options, quits `Gtmux.app` after confirmation, completes the migration, and relaunches `Gtmux.app`

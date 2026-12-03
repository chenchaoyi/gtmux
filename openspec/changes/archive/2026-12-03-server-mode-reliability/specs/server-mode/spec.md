## ADDED Requirements

### Requirement: Server mode state updates are atomic and decoupled from hub stalls

`internal/servermode` SHALL serialize ownership stamp writes and publish `state.json` atomically via temp-file rename so concurrent readers never observe truncated or partial JSON. `gtmux serve` SHALL run a dedicated lightweight heartbeat loop independent of `hub.run` so tmux or slow-tick stalls cannot starve the sleepguard liveness window.

#### Scenario: Concurrent heartbeat writes and status reads

- **WHEN** `Heartbeat`, `HeartbeatIfOwnedAt`, and `LoadState` run concurrently across goroutines
- **THEN** `LoadState` always decodes a valid `Record` and `state.json` is never truncated or corrupted

### Requirement: Transient lapse readings require confirmation and exits are logged

`serverModeTick` SHALL require three consecutive `StateLapsed` samples before clearing the ownership stamp and announcing a lapse; an intervening `StateOn` or `StateOff` resets the streak and `StateUnknown` leaves it unchanged. Every new guard exit observed from `last-exit.json` SHALL be recorded in `gtmux` diagnostic logs (`servermode.exit`) alongside its reason and timestamp.

#### Scenario: Transient kernel readback blip does not revoke server mode

- **WHEN** `serverModeTick` observes one or two `StateLapsed` readings followed by `StateOn`
- **THEN** `state.json` is preserved, no lapse notification is sent, and the lapse streak resets to zero

#### Scenario: Sustained lapse clears the stamp on the third reading

- **WHEN** `serverModeTick` observes three consecutive `StateLapsed` readings
- **THEN** `state.json` is cleared, `servermode.lapsed` is logged, and one lapse notification is emitted

### Requirement: Sleepguard filters InternalBattery and allows reboot/stall grace

The de-escalation guard SHALL allow `300s` of stale heartbeat and `900s` of post-boot grace before restoring sleep, and SHALL parse charge percentage exclusively from `InternalBattery` lines in `pmset -g ps` so external peripherals or UPS entries cannot trigger false `battery-low` exits.

#### Scenario: External low-charge device alongside healthy internal battery

- **WHEN** `pmset -g ps` reports `Battery Power` with a non-internal device at `5%` before `InternalBattery-0` at `80%`
- **THEN** the guard reads `80%` from `InternalBattery-0` and does not restore sleep

### Requirement: Menu-bar quit preserves active server mode by default

When quitting the macOS menu-bar app while Server Mode is active, the confirmation prompt SHALL place "Quit anyway" as the default first button and "Turn off and quit" as an explicit second button so accidental Return presses do not disable Server Mode.

#### Scenario: Default button keeps server mode active

- **WHEN** the user confirms the first (default) button on the menu-bar quit prompt while Server Mode is on
- **THEN** the app quits without invoking `serverMode.turnOff`

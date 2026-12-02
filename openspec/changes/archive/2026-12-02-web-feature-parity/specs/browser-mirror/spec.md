## ADDED Requirements

### Requirement: Desktop workbench exposes an All-Panes entry that adds panes to the board
The desktop workbench top bar SHALL provide an opt-in **All panes** control opening the separate tmux pane browser without merging plain panes into the agent sidebar rail. When opened from the desktop workbench, returning from All panes SHALL restore the workbench, and choosing any pane (agent or plain shell) SHALL return to the workbench and add or focus that pane as a workbench tile.

#### Scenario: Open a plain shell pane onto the desktop workbench
- **WHEN** a user on a wide screen clicks All panes in the workbench top bar and chooses a `tier:"plain"` shell pane
- **THEN** the workbench returns with that shell pane opened as a terminal tile on the board
- **AND** clicking Back in All panes returns to the workbench instead of the narrow radar

### Requirement: Web settings provides a browser disconnect action
The Web settings panel SHALL expose a confirmation-gated **Disconnect this browser** control when a browser credential is active, without altering the existing three settings category tabs. Confirming disconnect SHALL remove the stored browser token and saved composer drafts in this browser, close active views and dialogs, and return to the unpaired access gate.

#### Scenario: Owner disconnects the current browser from Settings
- **WHEN** an authenticated user opens Settings, activates Disconnect this browser, and confirms
- **THEN** `gtmux.token` and saved `gtmux.compose:*` drafts are cleared from `localStorage`, open views and dialogs close, and the pairing access gate is shown

### Requirement: Workbench layout presets save through an in-app modal dialog
Saving a desktop workbench layout preset SHALL use a styled, keyboard-accessible in-app modal dialog instead of `window.prompt()`. Submitting an empty name SHALL keep the dialog open with an inline validation message; submitting a valid name SHALL persist the preset and update the active layout label, and cancelling or pressing Escape SHALL close the dialog without saving.

#### Scenario: Save a layout preset via the in-app modal
- **WHEN** the user chooses Save current layout in the workbench Layout menu, enters a layout name in the modal dialog, and submits
- **THEN** the preset is saved and selected in the Layout menu without invoking `window.prompt()`
- **WHEN** the user clears the input and submits
- **THEN** an inline validation message is shown and no empty preset is saved

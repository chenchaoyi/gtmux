## ADDED Requirements

### Requirement: Browser settings include language, default view mode, connection summary, and resilient keyboard dismissal
The browser `#settings` panel SHALL offer Language (`System` / `English` / `中文`, persisted in `gtmux.lang` and applied immediately), Default view mode (`Chat` / `Terminal`, persisted in `gtmux.paneMode`), connection role/host context above Disconnect, and reset feedback. Pressing `Escape` anywhere while `#settings` is open SHALL close `#settings` and restore focus to its trigger without leaking to background navigation, and resizing the viewport SHALL re-anchor `#settings`.

#### Scenario: Switching browser language updates UI immediately
- **WHEN** a user selects `中文` or `English` in `#lang-sel` inside `#settings`
- **THEN** `gtmux.lang` persists the selection and chrome labels and document `lang` update immediately without reloading the page

#### Scenario: Document-level Escape closes settings even when focus moved outside the panel
- **WHEN** `#settings` is open and focus is on `document.body` (outside `#settings`) and the user presses `Escape`
- **THEN** `#settings` closes and focus returns to `#gear` or `#wb-gear` without navigating away from the current view

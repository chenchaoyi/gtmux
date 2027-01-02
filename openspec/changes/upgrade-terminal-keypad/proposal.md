## Why

The receipt sits below the scrollable grid. Users can miss the result of Ctrl+C and send it twice. The caret abbreviations also hide what each shortcut usually does.

## What Changes

Give the mobile key panel recognizable keycaps, common shortcut names and a stationary combination preview and delivery indicator. Preserve the server catalog, one-shot selection and uncertain-delivery safeguards.

## Capabilities

### Modified Capabilities
- `mobile-app` — key recognition and in-panel delivery feedback.

## Surfaces

- Terminal — unchanged tmux events, no extra Return.
- Menubar — no mobile key panel.
- Phone — shared iOS and Android panel in session and HQ composers.
- iPad — same controls in bounded trailing sheet and compact splits.
- Web — separate renderer, no API or catalog change.

## Impact

React Native UI, key controller, bilingual reference and Jest component coverage.

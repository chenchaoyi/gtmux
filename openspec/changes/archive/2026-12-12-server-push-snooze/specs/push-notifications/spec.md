# Push Notifications Delta Specification

## ADDED Requirements

### Requirement: Host-side push notification snooze

The server SHALL expose an owner-only `POST /api/push/snooze` endpoint that persists per-token `SnoozeUntil` (`0..86400` seconds, `0` clears), suppresses visible alert pushes (`waiting`, `done`, `error`, `hq-highlight`) until expiry while keeping silent badge/dismiss and Live Activity updates active, and surfaces active `snooze_until` in `GET /api/push/tokens`. Mobile `SNOOZE_30M` SHALL call `/api/push/snooze` with alt failover and fall back to legacy local snooze only on `404`/`405`.

#### Scenario: Owner snoozes alerts and delivery resumes automatically on expiry

- **WHEN** an enrolled owner device POSTs `{"duration_sec": 1800}` to `/api/push/snooze`
- **THEN** the server returns `200` with `ok`, `snooze_until`, `duration_sec`, and `matched`, persists `SnoozeUntil` across restarts and routine token re-registrations, and exposes active `snooze_until` in `GET /api/push/tokens`
- **AND** visible `waiting`, `done`, `error`, and `hq-highlight` pushes are suppressed while silent badge sync, silent dismiss, and Live Activity updates continue
- **AND** once `snooze_until` passes, visible alert pushes resume automatically without another client request and `GET /api/push/tokens` omits `snooze_until`

#### Scenario: Clear snooze immediately with duration_sec zero

- **WHEN** an owner device POSTs `{"duration_sec": 0}` to `/api/push/snooze`
- **THEN** `snooze_until` is cleared to `0` and subsequent visible alert pushes deliver immediately

#### Scenario: Invalid snooze payloads and non-POST requests fail closed

- **WHEN** a caller sends negative, missing, or `> 86400` `duration_sec`, an empty or `> 512` byte `token`, malformed JSON, an oversized body, or a non-POST method to `/api/push/snooze`
- **THEN** the server returns `400` for invalid/malformed inputs, `413` for oversized JSON, and `405` for non-POST without mutating state

#### Scenario: Guest caller and cross-device snooze attempts are isolated

- **WHEN** a guest share-link caller posts to `/api/push/snooze`
- **THEN** the server returns `403` and modifies nothing
- **WHEN** paired device A posts to `/api/push/snooze` targeting paired device B's push token
- **THEN** the server matches zero tokens (`matched: 0`) and leaves device B's snooze state untouched

#### Scenario: Mobile SNOOZE_30M uses host-side snooze and falls back only on 404 or 405

- **WHEN** the user taps `SNOOZE_30M` on a notification for a Mac supporting `/api/push/snooze`
- **THEN** the app calls `POST /api/push/snooze` (failing over across alternate URLs on transport/5xx errors) and on `200` cancels any legacy timer without unregistering push or scheduling a JS timer
- **AND** on authoritative `400`, `401`, or `403` responses, the app stops trying alternate URLs without unregistering push
- **WHEN** an older Mac answers `404` or `405`
- **THEN** the app falls back to the legacy unregister-and-30m-timer path

# Design — Progressive onboarding & pairing alignment

## Context

`PairingScreen` previously rendered the QR scan trigger, manual host/token inputs, error text, connect button, and demo card in one long form, while tapping Scan opened a separate full-screen black `<Modal>` for `ScanScreen`. On macOS, `Preferences -> Remote & Sharing` managed inbound access (remote access mode, paired devices, guest sharing) but had no outbound `Remote hosts` management section even though `RemoteServersStore` already polled `GET /api/remotes`.

## Goals / Non-Goals

- **Goals**:
  - Separate first-run welcome from returning "Add server" entry without breaking any existing pairing security invariants (`scanEpoch` stale callback rejection, single-use enroll code non-retry on Keychain save failure, `activeUrl` switch invalidation, guest scope isolation).
  - Keep `View demo` / `查看演示` immediately visible on the Welcome Hero with the exact `accessibilityRole="button"`, `accessibilityLabel`, and `<Text>` contract expected by App Store review docs and E2E selectors (`demoEntrySuffix`).
  - Provide crisp `>= 16px` SVG stroke icons on mobile (`react-native-svg`) and SF Symbols on macOS, avoiding bare Unicode symbols (`◉`, `▸`, `▾`, `‹`) on interactive controls.
  - Keep macOS `RemoteServersStore` strictly a consumer of local `gtmux serve` (`/api/remotes`), never reading or storing remote bearer tokens.
- **Non-Goals**:
  - Changing Go server endpoints or credential formats.
  - Introducing new third-party dependencies.

## Decisions

### 1. Pure onboarding state & link-detection module (`mobileapp/src/pairing/onboardingFlow.ts`)
- `OnboardingStep = 'welcome' | 'choose' | 'qr' | 'manual'`.
- `initialOnboardingStep(firstRun: boolean)` returns `'welcome'` when `firstRun` is true and `'choose'` when `firstRun` is false.
- `stepBack(step, firstRun, showingGuide)` closes an expanded OS guide first (keeping the current step), then unwinds `'qr' | 'manual'` -> `'choose'`, and `'choose'` -> `'welcome'` (when `firstRun`) or `null` (dismiss modal when `!firstRun`).
- `detectPastedLink(raw)` detects guest share links via `parseShareLink(raw)`, owner `#c=` links via `parsePairLink(raw)`, `gtmux://` pairing URLs (supporting `c=`, `code=`, `g=`, `t=` parameters or host+fragment), and pairing JSON objects (`{...}`) via `parsePairingQR(raw)`.
- `canSubmitManual(host, token)` returns true when `detectPastedLink(host)` succeeds or when both `normalizeHost(host)` and `token.trim()` are non-empty.
- `SETUP_GUIDES` defines structured bilingual (`en`/`zh`) `macos` and `linux` instructions and copyable commands (`gtmux pair`, Homebrew install command on macOS, shell install script on Linux).

### 2. Responsive sheet layout & embedded QR viewfinder
- On narrow portrait phones (`width < 600 && height >= 500`), Steps `choose`, `qr`, and `manual` render inside a bottom-docked rounded sheet (`borderTopLeftRadius: 28`, `borderTopRightRadius: 28`) floating over a gently dimmed Welcome Hero background.
- On iPad, wide screens, or compact landscape (`width >= 600 || height < 500`), Steps `choose`, `qr`, and `manual` render inside a centered floating rounded card (`maxWidth: 440`, `borderRadius: 28`) with scrollable interior.
- `ScanScreen` adds `embedded?: boolean` and `onSwitchManual?: () => void`. Embedded mode renders a rounded square viewfinder (`borderRadius: 20`, `overflow: 'hidden'`) with corner brackets and animated scan line, and an inline permission-denied card offering `Open Settings` and `Set Up Manually`. Non-embedded mode remains unchanged for backwards compatibility.
- When scanning fails or Keychain save fails after redeeming a one-time code (`pendingSave.current != null`), `PairingScreen` returns to `choose` (or stays on `manual` if triggered manually) showing `TestIds.pairing.error`, and exposes the `TestIds.pairing.connect` retry button so the user can retry saving the already-redeemed credential without re-scanning.
- Optional custom `Host Name` (`TestIds.pairing.name`) overrides the saved `PairedMac.name` while preserving `macName` when the server supplies its own `serverName` during enrollment.

### 3. macOS `RemoteServersStore` + `AddRemoteHostSheet` + `Preferences`
- `RemoteServersStore.makeAddRemoteBody(target:secret:name:)` trims inputs, detects complete pairing links (`#c=`, `gtmux://`, `code=`) and omits `code`/`token` when the target already embeds credentials; otherwise classifies an 8-char alphanumeric pairing code (`XXXX-XXXX` or `XXXXXXXX`) or short code (`<= 16` chars without whitespace when no token markers) as `code` vs longer bearer secrets as `token`, and includes optional trimmed `name`. Wait: to match Go `connect.ParseTarget(req.Target, req.Token, req.Code)` cleanly: Go accepts `code` for enroll/share codes and `token` for bearer tokens; classifying 8-character `[0-9a-zA-Z]{4}-?[0-9a-zA-Z]{4}` (and short pairing codes matching `^[0-9A-Za-z-]{4,16}$` with `<= 16` chars, or specifically matching the repo's pairing/share code format) as `code` and longer/other secrets as `token` keeps both `gtmux pair` codes and `serve --token` tokens working cleanly.
- `addRemote` posts JSON to `<localBaseURL>/api/remotes` with `Authorization: Bearer <localToken>` and `X-Gtmux-Actor: menubar`, decodes `{"remote": ...}` or server `{"error": ...}` message, and refreshes the remote list on success.
- `removeRemote(id:)` sends `DELETE <localBaseURL>/api/remotes?id=<encodedId>` with the same local owner auth and refreshes the remote list.
- `AddRemoteHostSheet` encapsulates observable form/validation/guide state (`AddRemoteHostState`) so Swift unit tests can exercise validation, link detection, OS guide toggling, and payload building deterministically.

## Risks / Trade-offs

- Existing mobile unit tests (`PairingScreen.empty.test.tsx`, `PairingScreen.repeat.test.tsx`, `PairingScreen.sharecode.test.tsx`) and E2E scripts (`smoke.test.ts`, `e2e/android/run.cjs`) assume manual inputs are immediately visible on first mount; we will update them to navigate through `pairing-get-started` -> `pairing-manual` (or `pairing-scan`) without weakening any security, race, or retry assertions.
- `PairingScreen.demo.test.tsx` and App Store screenshot scripts look up the `View demo` / `查看演示` button immediately on first launch; placing it directly below `Get Started` on Step 1 (`welcome`) keeps all demo tests and screenshot selectors working unmodified.

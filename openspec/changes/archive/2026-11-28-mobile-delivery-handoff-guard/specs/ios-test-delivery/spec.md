## ADDED Requirements

### Requirement: Deterministic local-first installation and remote link handoff

`mobileapp/scripts/deliver-mobile-package.py` SHALL inspect owner-only (`0700`) task directories outside gtmux state, attempt direct installation on a reachable paired physical device first (`ideviceinstaller` for iOS, non-emulator `adb` for Android) with version readback, and otherwise reuse valid `publication.json` or publish via `test-publisher.py` to `builds.ccy.dev`. `--audience user` SHALL return `installation_url`, while `--audience receipt` SHALL redact URL tokens.

#### Scenario: Paired phone is reachable locally or wirelessly

- **WHEN** `deliver-mobile-package.py` discovers the target paired iOS device via `idevice_id` or physical Android device via `adb`
- **THEN** it installs the verified IPA/APK directly, confirms the readback version on device, and reports `installed_locally` without requiring a remote installer link

#### Scenario: No local device is reachable

- **WHEN** no target physical device is reachable on USB or LAN (or only `emulator-*` serials exist)
- **THEN** `deliver-mobile-package.py` reuses a valid unexpired `publication.json` or publishes via `test-publisher.py` to `builds.ccy.dev`, outputs the clickable `installation_url` under `--audience user`, and redacts the URL token under `--audience receipt`

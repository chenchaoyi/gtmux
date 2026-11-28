## Why

Authorized mobile package deliveries had a workflow gap between encrypted CI retrieval / local signing and final tester handoff: `fetch-delivery.py` stopped at encrypted bytes, `DISTRIBUTION.md` mixed publisher credential secrecy with the 24-hour `builds.ccy.dev/install/...` tester URL, and the wireless-first / remote-link-fallback rule in `AGENTS.md` lived past line 275 where harness system-prompt truncation could omit it. As a result, when a paired phone was unreachable locally, an agent could leave the remote installation link inside a host-only `publication.json` file instead of returning it directly in the conversation reply.

## What Changes

- Add `mobileapp/scripts/deliver-mobile-package.py` (for `--platform ios` and `--platform android`) to enforce a deterministic two-step handoff:
  1. Probe reachable local/wireless target devices first (`idevice_id`/`ideviceinstaller` for iOS so locked phones without DDI still install; physical non-emulator `adb` serials for Android) and verify installed version readback.
  2. When no target device is reachable (or `--link-only` is requested), reuse a valid unexpired `publication.json` or publish the signed IPA/APK to `builds.ccy.dev` via `test-publisher.py`, returning the exact `https://builds.ccy.dev/install/...` URL for `--audience user` while redacting URL tokens in `--audience receipt`.
- Pin the mobile delivery handoff rule in the top `## Mandatory workflow` section of `AGENTS.md` (within the first 80 lines) and enforce its presence via `scripts/workflow_guard.py`.
- Classify `deliver-mobile-package.py` and `deliver_mobile_package_test.py` in `scripts/ci.py` (`QUALITY_ONLY_SCRIPTS`, exercised by `make publisher-test`), and clarify the credential-vs-tester-link boundary in `mobileapp/DISTRIBUTION*.md`, `mobileapp/ANDROID*.md`, and `docs/release-process*.md`.

## Capabilities

### Modified Capabilities
- `ios-test-delivery`: Require deterministic local/wireless-first installation with automatic `builds.ccy.dev` upload/reuse and explicit `--audience user` URL return versus `--audience receipt` token redaction.
- `ci-checks`: Enforce top-of-`AGENTS.md` placement of the mobile delivery handoff rule in `workflow_guard.py` and classify `deliver-mobile-package` maintainer scripts in `ci.py`.

## Impact

- `mobileapp/scripts/deliver-mobile-package.py`, `mobileapp/scripts/deliver_mobile_package_test.py`
- `scripts/workflow_guard.py`, `scripts/workflow_guard_test.py`, `scripts/ci.py`, `scripts/ci_test.py`
- `AGENTS.md`, `mobileapp/DISTRIBUTION.md`, `mobileapp/DISTRIBUTION.zh.md`, `mobileapp/ANDROID.md`, `mobileapp/ANDROID.zh.md`, `docs/release-process.md`, `docs/release-process.zh.md`

## Surfaces

- **terminal**: Maintainer CLI workflow gains `deliver-mobile-package.py` with structured `--audience user` / `--audience receipt` JSON; `gtmux` runtime CLI unchanged.
- **menubar**: Unchanged (`Gtmux.app` runtime unaffected).
- **phone**: Receives seamless wireless installation when reachable on LAN/USB, or an immediately clickable `https://builds.ccy.dev/install/...` link in the conversation reply when unreachable.
- **iPad**: Shares the same `ideviceinstaller` wireless-first and `builds.ccy.dev` Safari OTA fallback as iPhone.
- **Web**: Unchanged (`builds.ccy.dev` installer page remains the existing 24-hour scoped OTA page).

## Context

`fetch-delivery.py` retrieves and verifies age-encrypted mobile build results, and `test-publisher.py` uploads local packages to `https://builds.ccy.dev` without exposing `BUILDS_*` secrets in command arguments. However, no script bridged decrypted/signed mobile packages to the final delivery decision (try reachable paired device first, else upload/reuse remote `builds.ccy.dev` link and return it to the user while keeping receipts/logs redacted), and `AGENTS.md` placed phone delivery instructions past 46 KB where harness context limits truncate.

## Goals / Non-Goals

**Goals:**
- Provide one zero-dependency Python helper (`mobileapp/scripts/deliver-mobile-package.py`) supporting `--platform ios` and `--platform android`, optional age decryption + safe tar unpack (`--encrypted` + `--identity`), local/wireless-first installation, automatic `test-publisher.py` upload when `publication.json` is absent or expired, intermediate pruning (`--prune-intermediates`), and strict audience-scoped output (`--audience receipt` vs `--audience user`).
- Guarantee `AGENTS.md` declares the rule in its top `Mandatory workflow` block (`<= 80` lines), enforced by `scripts/workflow_guard.py`.
- Clarify bilingual maintainer docs (`DISTRIBUTION*.md`, `ANDROID*.md`, `release-process*.md`) on publisher secrets vs 24-hour user installation URLs.

**Non-Goals:**
- Modifying `gtmux` Go binaries, mobile runtime UI, or `builds.ccy.dev` server infrastructure.
- Allowing `emulator-*` serials or non-owner directories to satisfy physical delivery.

## Decisions

1. **Device discovery & install tools**:
   - **iOS**: Query `idevice_id -l` (USB) and `idevice_id -n` (network) rather than `xcrun devicectl`, because `ideviceinstaller` installs signed Ad Hoc IPAs onto locked paired devices without mounting a Developer Disk Image. Verify installation by reading back `ideviceinstaller ... -l -o xml` (falling back to plain `-l`) and checking `com.gtmux.app` + `CFBundleShortVersionString`.
   - **Android**: Query `adb devices`, keeping only state `device` serials that do not start with `emulator-`. Install with `adb -s <serial> install -r <apk>` and verify `versionName=<version>` from `adb -s <serial> shell dumpsys package com.gtmux.app`.
   - **Target selection**: An explicit `--device` must be among discovered reachable devices; with `--device` omitted, exactly 1 discovered device is auto-selected, while `0` or `>1` devices skip local installation with an explicit reason (`no_reachable_device` / `multiple_devices_specify_device`) and proceed to remote link delivery.
2. **Remote publication reuse vs upload**:
   - Hosted iOS runs already include `publication.json`; if present with a valid HTTPS `/install/<token>` URL (`expiresAt > now + 60`) and matching package `sha256`/`bytes`, `deliver-mobile-package.py` reuses it without re-uploading.
   - When `publication.json` is absent (local iOS build or signed Android APK) or expired, `deliver-mobile-package.py` invokes `test-publisher.py` (`publish` when no `receipt.json` build ID exists, or `link --build <id>` when already uploaded with an expired link) into owner-only `0600` files inside the private work directory.
3. **Audience separation (`--audience receipt` vs `--audience user`)**:
   - `--audience receipt` (default) redacts the secret path token (`https://builds.ccy.dev/install/<redacted>`) while preserving `build`, `version`, `sha256`, `installation_id`, and `expires_at` for HQ Relay reports and logs.
   - `--audience user` emits the exact `installation_url` when `outcome == "remote_install_link"` so the agent pastes it directly in the private user reply.

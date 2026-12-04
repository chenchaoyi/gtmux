# Proposal: Accelerate Release Pipeline Without Weakening Gates

## Why

Measured end-to-end timing for `v1.0.234` took ~60 minutes from release-prep PR creation to device installation:
1. Release-prep PR #2049 (version stamp and bilingual notes only) ran full iOS compilation and 4-shard Android emulator E2E twice: 20.5 min on PR CI and 19.2 min again on `main` push CI (~39.7 min total), even though product code was already verified before merge.
2. `release.yml` waited 8.5 min in `goreleaser` rerunning `go test -race ./...` even when Go/CLI inputs were unchanged since the last green `main` CI `test` job, stalling behind the 7.2 min signed Mac build.
3. `ios-test-delivery.yml` cold-installed npm/Bundler/CocoaPods (3.0 min) and capped `xcodebuild` at `-jobs 2` on multi-core ARM64 `macos-15` runners (10.6 min).

## What Changes

1. **P0 — Immutable release-metadata-only CI scope (`scripts/ci.py`)**: Add fail-closed immutable git blob/diff verification (`confirmed_release_metadata_only`) for pure release-preparation diffs (`version.ts`, `releaseNotes.ts`, `MARKETING_VERSION`-only `project.pbxproj`, `android.json`, `release-notes/*.{txt,srchash}`, `fastlane/*/release_notes.txt`, and docs). When proven, CI runs `scope`, `quality`, and `mobile` (`tsc`, `eslint`, all Jest tests) without repeating redundant Android emulator E2E and unsigned iOS builds. Any non-metadata change or git verification failure falls back to full native + emulator checks.
2. **P1 — Verified fast Go release gate (`scripts/macos_release_source.py`, `.github/workflows/release.yml`)**: On official tag pushes, prove whether a recent green `main` push CI run's `test` job already passed on an ancestor commit with zero Go/CLI/shared-contract changes between that ancestor and `GITHUB_SHA`. When proven, `goreleaser` runs the full static/security/design/script gates (`check_go_security.py`, `fmt`, `vet`, `lint`, `publisher-test`, `ci-test`, `test-design`, `design-check`) without repeating the 7.5 min `go test -race` suite; otherwise it runs full `make check`.
3. **P2 — Faster iOS delivery & CI builds (`.github/workflows/ios-test-delivery.yml`, `.github/workflows/ci.yml`)**: Enable lockfile-keyed read-only download caching (`setup-node` npm cache, `setup-ruby` `bundler-cache: true`, and exact-key `actions/cache` for `~/Library/Caches/CocoaPods`) and bound `xcodebuild -jobs` to available ARM64 cores (capped at 4) while keeping isolated fresh `DerivedData` and all signing/DER-entitlement/release gates intact.

## Surfaces

- **Terminal**: Faster `release.yml` CLI tarball and Homebrew tap publishing when Go inputs are already proven tested on `main`; zero CLI runtime behavior changes.
- **Menubar**: Faster release completion because `goreleaser` no longer stalls `publish notarized Mac app` behind redundant Go race tests; Mac build/signing/notarization unchanged.
- **Phone**: Release-prep PRs and `main` pushes complete in ~3 min instead of ~20 min while keeping full `mobile` (`tsc`/`eslint`/`jest`) verification and full signed `ios-test-delivery.yml` archiving with faster dependency install and multi-core Xcode builds; product PRs retain full Android emulator and iOS CI.
- **iPad**: Shares `mobileapp/` CI and `ios-test-delivery.yml` pipelines; receives the same release-prep and iOS build speedups without relaxing verification.
- **Web**: Unaffected for Web code changes (Web scope rules unchanged); benefits indirectly from faster release cycles.

# Design: Accelerate Release Pipeline

## P0: Immutable Release-Metadata-Only Proof (`scripts/ci.py`)

Parallel to `confirmed_unit_test_isolation(head)`:
- `confirmed_release_metadata_only(base, head, event, paths)` verifies the immutable git diff between `diff_base` (`git merge-base base head` for `pull_request`, `base` for `push`) and `head`.
- Every path in `paths` must be in the release-metadata allowlist or `document(path)`, and at least one path must be a release-metadata file:
  - `mobileapp/fastlane/metadata/en-US/release_notes.txt`
  - `mobileapp/fastlane/metadata/zh-Hans/release_notes.txt`
  - `mobileapp/release-notes/<X.Y.Z>.(en|zh).txt`
  - `mobileapp/release-notes/<X.Y.Z>.srchash`
  - `mobileapp/release-notes/android.json`
  - `mobileapp/src/version.ts`
  - `mobileapp/src/releaseNotes.ts`
  - `mobileapp/ios/GtmuxMobile.xcodeproj/project.pbxproj`
- Immutable blob checks at `head`:
  1. `version.ts`: exact match against `set-version.sh` template (`export const APP_VERSION = '<X.Y.Z>';`).
  2. `releaseNotes.ts`: strict grammar check matching `gen-release-notes.sh` static output (header comments, `export interface ReleaseNote`, `export const RELEASE_NOTES: ReleaseNote[] = [ ... ];` with single-quoted literal strings only — no imports, calls, expressions, or template strings).
  3. `project.pbxproj`: normalize `MARKETING_VERSION = [0-9.]+;` in both `diff_base` and `head` blobs and require byte equality (identical to `mobileapp/scripts/delivery-scope.py`).
  4. `android.json`: valid JSON list of `{version, en, zh}` objects with semver strings and non-empty string arrays.
  5. `*.srchash`: 64 lowercase hex characters.
- Any error or mismatch returns `False` (fail-closed to existing conservative classification).
- When `release_metadata_only=True`, `classify` selects `mobile` only (still running `scope`, `quality`, and `mobile` with `tsc`, `eslint`, codegen checks, and all Jest suites).

## P1: Verified Fast Go Release Gate (`scripts/macos_release_source.py` + `release.yml`)

- `source` job checks out with `fetch-depth: 0` so `macos_release_source.py` can verify git ancestry and diffs.
- On official tag pushes (`release=True`, `recovery=False`), `resolve_go_gate(source_sha, api, git_runner)` inspects recent completed `success` `ci.yml` push runs on `main` (checking `source_sha` first, then up to 10 recent ancestor commits).
- For the newest ancestor `tested_sha` whose run contains a `test` job with `status == 'completed'` and `conclusion == 'success'`:
  - Verify `git merge-base --is-ancestor tested_sha source_sha`.
  - Run `ci.changed_files(tested_sha, source_sha, 'push')` and `ci.classify(paths)`.
  - Return `'fast'` ONLY when `plan['full'] is False` and neither `'test'` nor `'cross-build'` is in `plan['selected']`.
- Any missing run, non-ancestor, API/git error, symlink, or Go/CLI/shared-contract file change returns `'full'` (fail-closed).
- Snapshot dispatches always return `'full'`.
- In `release.yml`, `goreleaser` runs `python3 scripts/check_go_security.py && make fmt vet lint publisher-test ci-test test-design design-check` when `go_gate == 'fast'`, and `python3 scripts/check_go_security.py && make check` otherwise.

## P2: Read-Only Dependency Caching and Multi-Core Xcode Builds

- In `.github/workflows/ios-test-delivery.yml`:
  - Enable `cache: npm` (`cache-dependency-path: source/mobileapp/package-lock.json`) on `actions/setup-node`.
  - Enable `bundler-cache: true` on `ruby/setup-ruby` and verify gems with `bundle check || bundle install`.
  - Add SHA-pinned `actions/cache@5a3ec84eff668545956fd18022155c47e93e2684` (`v4.2.3`) for `~/Library/Caches/CocoaPods` keyed strictly by `cocoapods-${{ runner.os }}-${{ hashFiles('source/mobileapp/ios/Podfile.lock') }}` (no prefix restore-keys; never caches `Pods/`, `DerivedData`, or signing material).
  - Replace hardcoded `-jobs 2` with `XCODE_JOBS="$(sysctl -n hw.ncpu 2>/dev/null || echo 3)"` capped at 4.
- Apply the same exact-key CocoaPods download cache and capped multi-core `XCODE_JOBS` to `ci.yml`'s `ios-native` job.

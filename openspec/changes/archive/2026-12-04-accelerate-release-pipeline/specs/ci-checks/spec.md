## ADDED Requirements

### Requirement: Immutable release-metadata-only CI scope
When a `pull_request` or `push` diff touches only mobile release-preparation metadata (plus optional docs) and immutable git checks confirm `version.ts`, `releaseNotes.ts`, `android.json`, `.srchash`, and `MARKETING_VERSION`-normalized `project.pbxproj` carry no code or Xcode setting changes, `scripts/ci.py` SHALL select only `mobile` with `scope` and `quality`. Any unverified diff or lookup error SHALL fail closed to full native and emulator checks.

#### Scenario: Release-prep PR or main push stamps version and bilingual notes only
- **WHEN** a commit updates only `version.ts`, generated `releaseNotes.ts`, `MARKETING_VERSION` in `project.pbxproj`, `android.json`, `.srchash`, and `.txt` release notes
- **THEN** `confirmed_release_metadata_only` returns `True` and `ci.classify` selects `["mobile"]` without `ios-native` or `ANDROID_JOBS`

#### Scenario: Release-prep diff includes a non-version Xcode or product change
- **WHEN** `project.pbxproj` changes any setting outside `MARKETING_VERSION` or any product source file is modified alongside release metadata
- **THEN** `confirmed_release_metadata_only` returns `False` and `ci.classify` fails closed to full affected native and emulator checks

### Requirement: Verified fast Go release gate on unchanged Go inputs
On a `vX.Y.Z` tag push, `scripts/macos_release_source.py` SHALL emit `go_gate=fast` only when an ancestor passed `ci.yml`'s `test` job on `main` push CI and `scripts/ci.py` proves no Go, CLI, or shared-contract inputs changed since; otherwise it SHALL emit `go_gate=full`. Under `fast`, `release.yml` SHALL still run security, fmt, vet, lint, publisher-test, ci-test, test-design, and design-check gates before GoReleaser, skipping only redundant `go test -race`.

#### Scenario: Tag built on release-prep commit after green Go main CI
- **WHEN** `vX.Y.Z` tags a release-prep commit whose ancestor passed `main` push CI's `test` job and intermediate commits changed only mobile metadata or docs
- **THEN** `Resolve release source` outputs `go_gate=fast` and `goreleaser` runs all static/security/design/script gates without repeating `go test -race`

#### Scenario: Tag has untested Go changes or missing ancestor CI evidence
- **WHEN** any `.go` or shared-contract file changed after the last green `main` `test` job, or API/git verification fails, or `release.yml` runs as a snapshot dispatch
- **THEN** `Resolve release source` outputs `go_gate=full` and `goreleaser` runs full `make check`

## MODIFIED Requirements
### Requirement: Immutable release-metadata-only CI scope
Outside a pending release on main, when a `pull_request` or `push` diff touches only mobile release-preparation metadata (plus optional docs) and immutable git checks confirm `version.ts`, `releaseNotes.ts`, `android.json`, `.srchash`, and `MARKETING_VERSION`-normalized `project.pbxproj` carry no code or Xcode setting changes, `scripts/ci.py` SHALL select only `mobile` with `scope` and `quality`. Any unverified diff or lookup error SHALL fail closed to full native and emulator checks.

#### Scenario: Release-prep PR or main push stamps version and bilingual notes only
- **WHEN** a commit updates only `version.ts`, generated `releaseNotes.ts`, `MARKETING_VERSION` in `project.pbxproj`, `android.json`, `.srchash`, and `.txt` release notes
- **THEN** `confirmed_release_metadata_only` returns `True` and `ci.classify` selects `["mobile"]` before the full main release override

#### Scenario: Release-prep diff includes a non-version Xcode or product change
- **WHEN** `project.pbxproj` changes any setting outside `MARKETING_VERSION` or any product source file is modified alongside release metadata
- **THEN** `confirmed_release_metadata_only` returns `False` and `ci.classify` fails closed to full affected native and emulator checks

#### Scenario: Follow-up before tagging
- **WHEN** main has changed the version stamp since the last stable first-parent tag, including in an earlier commit
- **THEN** every push in that release window SHALL run all suites, even when the latest diff is limited to settings or docs

## MODIFIED Requirements

### Requirement: Read-only dependency caching and bounded multi-core iOS archive builds
`ios-test-delivery.yml` SHALL verify Xcode 27.3 build 27C47 before signing, keep isolated ephemeral `DerivedData` and signing material uncached, while permitting exact lockfile-keyed read-only download caches for npm, Bundler, and CocoaPods (`~/Library/Caches/CocoaPods`) and scaling `xcodebuild -jobs` to available ARM64 cores capped at 4.

#### Scenario: Hosted iOS delivery runs on an ARM64 xcode-27 runner
- **WHEN** `ios-test-delivery.yml` installs dependencies and archives the Ad Hoc IPA
- **THEN** npm, Bundler, and CocoaPods download caches use exact lockfile keys without caching `DerivedData` or signing assets, and `xcodebuild` runs with `XCODE_JOBS` bounded to `[1, 4]`

#### Scenario: Hosted iOS delivery runs on an ARM64 macos-15 runner
- **WHEN** a stale host lacks the required Xcode build
- **THEN** delivery stops before signing or publishing

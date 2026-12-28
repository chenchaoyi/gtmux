# ios-test-delivery Specification

## Purpose
Provide portable maintainer test delivery through an opt-in, private hosted workflow
and a safe local fallback, separate from product behavior and App Store submission.

## Requirements

### Requirement: Publisher setup is portable and checked before a publication build

When test delivery needs hosted publication, maintainers SHALL check local publisher
settings before an expensive archive. A reachable direct installation SHALL NOT
require publication credentials. A fresh machine SHALL support an explicit config
path, BUILDS_PUBLISHER_CONFIG, XDG_CONFIG_HOME/default HOME location, or complete
local/CI environment settings. Paths to the ccy.dev uploader and its Python runtime
SHALL be selected on the current machine, not copied as another user's absolute paths.
Preflight SHALL be local and SHALL NOT claim remote authorization, signing or device
acceptance. Missing setup SHALL identify the prerequisite without printing values or
creating credentials, resources or remote access.

#### Scenario: A different HOME has no publisher file

- **WHEN** a release operator runs preflight on a fresh machine
- **THEN** missing field names and initialization guidance are reported before archiving
- **AND** existing configuration is not assumed to arrive through Git or HQ

#### Scenario: Complete CI secrets are available

- **WHEN** the five publisher settings are supplied through the environment
- **THEN** the adapter works without a configuration file and does not put values in arguments

### Requirement: Configuration transfer and uploader output stay private

Configuration SHALL be obtained only over an existing verified SSH or authorized
secret channel for a trusted release operator. The runbook SHALL NOT claim that an
unverified source host is reachable. Stdin import SHALL validate bounded JSON,
permit only documented fields, create a mode-0600 file and refuse overwrite,
symlinks, malformed or incomplete input. File loading SHALL require owner ownership
and mode 0600. The adapter SHALL delegate IPA publication and link issuance to the
existing ccy.dev uploader with credentials in its environment. Both stdout and stderr
SHALL be written to new mode-0600 private paths, never echoed to public logs; failures
SHALL retain their exit status and existing IPA/receipt. Testers SHALL receive only
their scoped installation link, not publisher credentials.

#### Scenario: SSH fails or returns incomplete input

- **WHEN** stdin import has no valid complete publisher configuration
- **THEN** no configuration is created and an existing file is not modified

#### Scenario: Publication fails after writing private output

- **WHEN** the delegated uploader exits unsuccessfully
- **THEN** its exit status is preserved and private output remains for diagnosis
- **AND** a retry uses new output paths and the same validated IPA/receipt

### Requirement: Open-source hosted delivery is explicitly trusted and private

A hosted test-package workflow SHALL be manual and disabled until operator setup.
It SHALL run from the default main branch. Release-test mode SHALL accept only a
stable annotated tag whose resolved commit belongs to main and whose latest main
CI passed. Release-test archive/signing MAY overlap CLI release creation. Before
any installer upload it SHALL independently recheck the published stable release,
unchanged remote tag, latest main CI and successful CLI job in the latest exact-tag
official workflow. Pending CLI work MAY be awaited using GETs for at most fifteen
minutes; failed/cancelled CLI work, source drift and deadline expiry SHALL block
upload while preserving encrypted package/recovery output. UI-preview mode SHALL accept an exact main commit with latest main CI
passed without requiring or creating a release tag, GitHub Release or ASC submission.
It SHALL retain the source App version, use a distinct workflow build number and
label installation metadata/notes with UI-preview purpose and commit identity.
Before expensive building it SHALL validate the required setup. A protected
maintainer environment SHALL hold iOS distribution signing and publisher secrets;
fork and PR runs SHALL NOT enter that workflow or receive those credentials.
The private uploader SHALL be checked out at a pinned revision with read-only
access, not copied into the public repository. Export SHALL use Ad Hoc profiles
for the App and both extensions with matching team, valid expiry, registered
common devices and production APNs. Raw IPA, profiles, credentials, logs and
installer bearer URLs SHALL NOT be public artifacts or summary content. Recovery
artifacts SHALL be encrypted to an operator-held age identity; the private identity
SHALL NOT be sent to GitHub. Credentials SHALL NOT be configured by merging code.

Export verification SHALL validate every package signature before reading its signed
entitlements in explicit machine-readable DER form. It SHALL NOT parse codesign's
default human display as a plist or require a legacy XML blob. The supported
version-1 DER dictionary SHALL preserve string and boolean types; unknown versions,
malformed data and missing required permissions SHALL fail closed. App identity,
disabled debugger and production APNs checks SHALL remain required.

#### Scenario: The signed export has DER entitlements without legacy XML

- **WHEN** all three package signatures and profiles are valid and signed version-1 DER entitlements are available
- **THEN** verification checks the same application identities and distribution permissions using DER
- **AND** malformed DER or a true/string debugger permission prevents publication without echoing the payload

#### Scenario: A fork or unapproved ref requests publication

- **WHEN** hosted delivery is not enabled, runs from a non-main ref, or targets an unchecked commit or a lightweight/wrong-source release-test tag
- **THEN** no signing, build or publication job proceeds

#### Scenario: CLI is still building when a package is ready

- **WHEN** a trusted release-test archive finishes before the matching CLI job
- **THEN** publication waits within its bound without rebuilding or retrying a mutation
- **AND** a failed latest CLI job or moved remote tag prevents installer upload

#### Scenario: Publication or export fails

- **WHEN** a trusted runner fails after preparing private output
- **THEN** it reports a failing status without dumping private output
- **AND** any uploaded recovery files are encrypted, with no credentials/profile setup files included

#### Scenario: A tester installs the hosted package

- **WHEN** a maintainer retrieves the encrypted result and shares the scoped installer link
- **THEN** no publisher credential is needed on the tester's machine
- **AND** build/publication success is not reported as device installation acceptance

#### Scenario: UI verification needs a package but no release

- **WHEN** a maintainer chooses UI-preview for a CI-green main commit
- **THEN** no release, tag or store metadata is created
- **AND** the Ad Hoc package and its installation notes identify the preview commit/build

### Requirement: Private uploader access is a dedicated read-only deploy key

The hosted workflow SHALL check out its pinned private uploader using an environment
SSH secret dedicated to a read-only deploy key on that repository. It SHALL NOT use
a personal broad-access token or the maintainer's login SSH key. Preflight SHALL
require the deploy-key secret before importing signing material or building.

#### Scenario: Only a personal token is configured

- **WHEN** the dedicated uploader SSH key is absent
- **THEN** preflight reports the missing secret name without printing credential values
- **AND** no signing or archive proceeds

### Requirement: Store package verification precedes binary upload

The canonical Store lane SHALL preserve its archive and require matching app/extension symbols before uploading. Existing-IPA uploads SHALL require an original IPA or archive baseline and explicit version/build. Both paths SHALL verify all three signatures, Store profiles, exact identity/version, executable/resource continuity and signed DER entitlement continuity, permitting the Store beta-reporting difference and, only for development-signed archive baselines, disabling debugger access and switching enabled APNs to production. Keychain/app groups and all other rights SHALL remain exact. Failure SHALL prevent upload. An IPA fallback without symbols SHALL retain that limitation. Encrypted hosted recovery SHALL retain sanitized archive Products, Info and symbols, exclude profiles/signing setup/external links and document expiry.

#### Scenario: Resigning adds a generic keychain access group
- **WHEN** signed permissions differ from the original beyond beta-reporting
- **THEN** verification fails before any binary upload

#### Scenario: Archive symbols do not match an extension
- **WHEN** the canonical archive lacks matching native UUID evidence
- **THEN** the canonical Store lane cannot upload

### Requirement: Hosted Store assets support validated reuse by stage

Manual main-only capture SHALL separate unsigned simulator builds, checkpointed device/locale captures and rendering. Reused runs SHALL belong to the same repository/workflow, be manual on main and completed. Build source/toolchain/architecture/content and recorded group hashes SHALL be verified before reuse. Changed capture inputs SHALL invalidate group completion. Corruption SHALL fail closed. Rendered raw exports SHALL include only checkpoint-recorded inputs plus release-derived widget rendering; unrecorded files SHALL NOT be carried into final assets. Each completed locale SHALL be preserved even if a later one fails. Rendering-only SHALL require all four groups for the exact release and record current renderer/caption identity separately from original app/capture evidence. No signing credentials or real data SHALL enter public artifacts.

#### Scenario: The second locale fails after the first completed
- **WHEN** the operator resumes using the completed failed run
- **THEN** the verified build and first locale may be reused without recapture
- **AND** incomplete or mismatched groups must run again

#### Scenario: Only captions change
- **WHEN** rendering-only selects a complete matching capture checkpoint
- **THEN** no native build or simulator is needed
- **AND** the manifest preserves capture origin and records the new rendering inputs

#### Scenario: An operator cancels rendering
- **WHEN** the workflow is cancelled
- **THEN** rendering is not forced to continue by an unconditional status guard
- **AND** checkpoint/evidence cleanup remains best effort, without claiming absent uploads were saved

### Requirement: Store processing and readiness are explicit and independently checked

ASC preparation SHALL flush progress, optionally retain an owner-only journal without credentials/URLs, and bound image processing waits. Pending processing SHALL retain a resumable result without duplicate uploads or premature placement replacement. Independent status SHALL compare the actual IPA receipt, VALID selected build, expected localized version text, content-matched screenshot groups and active creative placements. Errors SHALL invalidate earlier readiness. Only all passing checks SHALL report ready for user review. Account forms, review contact and visual preview SHALL remain separately documented checks; final Submit SHALL remain a user action.

#### Scenario: Apple processing outlasts the configured wait
- **WHEN** an uploaded image remains processing at the deadline
- **THEN** the command exits with a pending status and reruns reuse that image
- **AND** existing group placements remain until replacement images are ready

#### Scenario: One readiness check or API call fails
- **WHEN** text, build, package or asset evidence is incomplete or unavailable
- **THEN** the current saved status is not ready
- **AND** preparation never submits the version

### Requirement: Deterministic local-first installation and remote link handoff

`mobileapp/scripts/deliver-mobile-package.py` SHALL inspect owner-only (`0700`) task directories outside gtmux state, attempt direct installation on a reachable paired physical device first (`ideviceinstaller` for iOS, non-emulator `adb` for Android) with version readback, and otherwise reuse valid `publication.json` or publish via `test-publisher.py` to `builds.ccy.dev`. `--audience user` SHALL return `installation_url`, while `--audience receipt` SHALL redact URL tokens.

#### Scenario: Paired phone is reachable locally or wirelessly

- **WHEN** `deliver-mobile-package.py` discovers the target paired iOS device via `idevice_id` or physical Android device via `adb`
- **THEN** it installs the verified IPA/APK directly, confirms the readback version on device, and reports `installed_locally` without requiring a remote installer link

#### Scenario: No local device is reachable

- **WHEN** no target physical device is reachable on USB or LAN (or only `emulator-*` serials exist)
- **THEN** `deliver-mobile-package.py` reuses a valid unexpired `publication.json` or publishes via `test-publisher.py` to `builds.ccy.dev`, outputs the clickable `installation_url` under `--audience user`, and redacts the URL token under `--audience receipt`

### Requirement: Read-only dependency caching and bounded multi-core iOS archive builds
`ios-test-delivery.yml` SHALL verify Xcode 27.3 build 27C47 before signing, keep isolated ephemeral `DerivedData` and signing material uncached, while permitting exact lockfile-keyed read-only download caches for npm, Bundler, and CocoaPods (`~/Library/Caches/CocoaPods`) and scaling `xcodebuild -jobs` to available ARM64 cores capped at 4.

#### Scenario: Hosted iOS delivery runs on an ARM64 xcode-27 runner
- **WHEN** `ios-test-delivery.yml` installs dependencies and archives the Ad Hoc IPA
- **THEN** npm, Bundler, and CocoaPods download caches use exact lockfile keys without caching `DerivedData` or signing assets, and `xcodebuild` runs with `XCODE_JOBS` bounded to `[1, 4]`

#### Scenario: Hosted iOS delivery runs on an ARM64 macos-15 runner
- **WHEN** a stale host lacks the required Xcode build
- **THEN** delivery stops before signing or publishing

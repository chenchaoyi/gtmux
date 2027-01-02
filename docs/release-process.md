# Release preparation and timing

**English** · [中文](release-process.zh.md)

Open a PR and run the required checks on its final candidate. After merging, wait
for checks on the resulting main commit before creating the annotated tag. The CLI,
Mac app and any selected mobile package use the same reviewed source. Record signing,
notarization, installer availability and actual installation separately.

## Read release acceptance evidence

Open **GitHub Releases → Assets**. Match the tag, run ID and attempt in
`acceptance-<tag>-<run>-<attempt>.md`, `.html` and `.json` to the successful release run. Open HTML locally to filter by suite, outcome or test name.
Use the Markdown report for checks and links, and the JSON for individual results.
A retry keeps previous attempts. For example, list tests that did not pass:

```sh
jq '.ci.cases | to_entries[] | .key as $suite | .value[] | select(.result != "pass") | [$suite,.suite,.test,.result,.id]' acceptance-*.json
```

The report captures the latest successful main push for the exact product commit,
all jobs and steps, earlier CI attempts, and completed release jobs at attachment time.
Go, Jest, Web logic and browser tests, Android QA unit tests, Swift widgets and menu-bar
tests export individual outcomes on main. Other checks are reported at step level.
Skipped jobs add no passing cases. The fast Go gate links its original run separately.
Older recovery builds may have no case exports. Labels with sensitive or dynamic
content may be shortened to an ID. CI logs and screenshot artifacts can expire.
Keep private device IDs, installation links, credentials and raw logs out of releases.

Attachment and GitHub digest verification must succeed before the signed mirror
advances. CLI and Mac assets can already exist at this point. If evidence is missing,
inspect the exact CI run and rerun affected jobs before retrying publication.
Check mirror status, post-release smoke tests and independent mobile installation
separately. A report cannot attest to actions performed after it was attached.

The local Mac fallback requires a clean checkout of the product tag and the original
unallocated Mac job with successful CLI publication. It verifies the uploaded ZIP digest
and attaches `acceptance-<tag>-local-<asset-id>` reports before updating the cask.
The original failed job remains visible.

When the CLI is available but the Mac build fails or is cancelled, a separate
job attempts to attach `incomplete-*` reports. A cancelled workflow or unavailable
runners can prevent that job from starting. Check the release run in either case.

A partial retry may assign a new ID to an earlier successful job. When completion predates creation of that ID, the report requires a unique original with the same run, commit, runner, start and end times, and steps. It reads artifacts from that execution. Screenshot bundles with multiple possible producers remain in the attachment list without per-test links.

### Reading scope and coverage

The HTML inventory and JSON `ci.review` read the product revision. Designs are compared with the nearest stable first-parent release. Retired IDs leave the active set. A new design becomes a regression candidate when the next version retains it unchanged. A changed definition is listed separately. PBT spans layers, so do not add its count to the design total.

Source entries include older tests. Only a unique suite and test identity on both sides links an entry to a runner result. Dynamic entries, unexported suites and duplicates may remain unmatched. Open a design to see its planned files and direct ID matches. A file match alone does not establish a pass. Check the exported results for subtests and skips, and the job logs for other runners.

Go coverage sums statements in distinct blocks hit at least once over all statements in the verified profile of the selected test attempt. It includes closures outside named functions, so the function summary can differ. Use missed statement counts to prioritize review. This diagnostic has no pass threshold. Missing profiles, other languages and device journeys have no inferred code coverage.

## Prepare once, before the first release PR

Check the effective author and committer before publishing any task commit:

```sh
python3 mobileapp/scripts/release-preflight.py --identity-only
```

The check accepts the project's public `gtmux@ccy.dev` identity or a GitHub no-reply
identity, and prints neither configured address. If the repository inherits a work
email, select the public identity for the operation with `GIT_AUTHOR_NAME`,
`GIT_AUTHOR_EMAIL`, `GIT_COMMITTER_NAME` and `GIT_COMMITTER_EMAIL`; do not silently
change shared/global Git configuration. The platform preflight includes this check.
This prevents new disclosures; it does not erase metadata already published.

1. Compare the requested changes with the previous published release. Use
   `mobileapp/scripts/delivery-scope.py` for iOS inputs and review Android inputs
   independently. CLI/Mac-only changes do not require a phone package.
2. Write each selected platform's bilingual notes. Apple metadata and
   `mobileapp/release-notes/android.json` are independent histories.
3. Stamp the intended version without inventing a temporary tag:

   ```sh
   bash mobileapp/scripts/set-version.sh --version X.Y.Z
   python3 mobileapp/scripts/release-preflight.py --version X.Y.Z --platform ios --platform android
   ```

   Select only the platforms actually being delivered. For CLI/Mac-only scope use
   `--platform none`. Preflight reads stamps, native marketing versions, notes,
   generated Apple history and its source fingerprint. It writes nothing, creates
   no tag and does not replace design, CI, signing or delivery-scope gates.
4. Run the normal required checks after stamping. Commit the prepared notes and
   generated files together, then open the PR. After merging and confirming green
   `main` push CI, recheck remote version occupancy and active workflows, and verify
   that the annotated tag message file carries contiguous, non-empty `user:` and
   `user-zh:` What's New blocks (`python3 scripts/macos_release_source.py --check-notes <file>`)
   immediately before creating and pushing `vX.Y.Z` (`release.yml` rejects tags missing
   either block or green `main` CI).

## Build once, verify independently

Android CI builds, lints, and tests the QA APK once. Phone and tablet each run two
independent shards on the same package. The checks `Android phone emulator flows`
and `Android tablet emulator flows` verify that their device completed every case
exactly once against the native build's receipt. A failed shard does not cancel its
siblings. Failure-only reruns resolve retained phone and tablet receipts to their actual
execution attempts and use the original successful APK build output. The Android
delivery gate continues to accept the complete legacy combined check or the
native, phone, and tablet checks together.

Mac signing/notarization and protected mobile signing remain mandatory.
Mac builds now overlap the CLI gate/build. A separate publisher waits for both,
checks the immutable ZIP against the build job's source/ref/run/attempt and SHA256,
and only then uploads it and updates the cask. The official mirror also waits for
that publisher. Failed-only reruns retain the successful build's artifact ID and
build attempt; they do not substitute a ZIP from a newer or older run.

The Mac notarization helper requires Apple's explicit `Accepted` JSON status before
retrieving the ticket. An observed CloudKit connection loss (`stapler` exit 68 with
`NSURLErrorDomain Code=-1005`) retries only that lookup, at most three times with
two- and five-second pauses. It never retries signing or submission, and permanent
errors stop immediately. Stapled-ticket validation remains mandatory. This avoids
rebuilding a valid app for a brief ticket download failure without treating a
rejected or unstapled package as publishable.

Start selected iOS and Android delivery workflows immediately after the authorized
annotated tag push. iOS can prepare the exact green main source before the GitHub
Release exists; its existing protected-environment review is unchanged. Before
installer publication it rechecks the stable release, remote annotated tag, latest
main CI and latest successful CLI job. It waits up to fifteen minutes with GETs
only if CLI is still building, and stops without uploading on failure. The original
IPA/archive and failure diagnostics still go to encrypted recovery. No new tag,
release, mobile build or Store submission is authorized by this optimization.
All Apple jobs use the standard ARM64 `xcode-27` image, including retries,
signed delivery and Store assets. Each job prints the selected Xcode version
and stops unless it matches 27.3 build 27C47. Unsigned iOS CI checks the ARM64
Simulator binaries for the app and both embedded extensions.

## Recovering unallocated CI jobs

The default branch listener inspects completed same-repository CI failures on
main and open PRs. It requires an unassigned cancelled Apple job with zero steps,
the provider's allocation error and a failed aggregate. It checks the latest
run, attempt and live source before requesting failed jobs and their dependents
only. After three attempts including manual retries, inspect annotations before
taking further action. GitHub may suppress downstream events. A missing retry
never satisfies the required check. Billing, cancellation by an operator,
test failures, forks, dispatches, releases and signed deliveries stay manual.
The listener reads trusted code only, with no candidate checkout or artifacts.

Android source and automation paths select mobile and Android suites. Apple
target metadata selects mobile and iOS. Mixed changes retain the union and
unknown inputs expand to full CI. Gradle reuses cacheable task outputs under
the existing setup action. Cross-target Go objects use a separate cache key.
Chromium downloads use the Web lockfile and the installer still runs. CocoaPods
downloads in CI are separated by host architecture. Never copy signing inputs
or simulator products from CI into release jobs.

## Expected savings and remaining limits

Release 171 measured 6m07s for CLI, followed by 7m54s for Mac, then 39s for the
mirror: 14m47s overall. Overlapping the builds removes roughly six minutes from
that desktop path, less artifact transfer/publisher setup. iOS was dispatched
6m32s after the tag and took 15m43s; early preparation can overlap most of that
initial CLI wait. These savings overlap: do not add them into a twelve-minute
end-to-end claim. They are scheduling estimates, not a measured new signed release.

Native compilation (iOS archive/export 10m28s, Android release build 7m33s in 171),
full phone/tablet automation, runner capacity and environment review remain real
costs. Keep candidate and actual-main checks. Do not promote a QA APK as a
production build or reuse signed archives across changed source/version/profile
inputs. Any compilation cache needs explicit input and trust boundaries before
adoption; a faster warm sample alone does not establish equivalence.

Three bounded optimizations reduce release-prep and tag-build latency while
preserving every verification and trust boundary:
- **Release-prep metadata CI scope (`scripts/ci.py`)**: Except for release pushes on main, when immutable git blob
  and diff checks prove a PR or `main` push modifies only mobile version stamps
  and bilingual release notes (`version.ts`, generated `releaseNotes.ts`,
  `MARKETING_VERSION`-only `project.pbxproj`, `android.json`, `.srchash`, and
  `.txt` notes), CI runs `scope`, `quality`, and `mobile` (`tsc`, `eslint`, and
  all Jest suites) without re-running redundant Android emulator E2E or unsigned
  iOS compilation. Any non-metadata file or non-version Xcode edit fails closed
  to full native and emulator checks.
- **Verified fast Go release gate (`scripts/macos_release_source.py`, `release.yml`)**:
  On official `vX.Y.Z` tag pushes, if a verified ancestor on `main` already
  passed `ci.yml`'s `test` job and `scripts/ci.py` confirms zero Go, CLI, or
  shared-contract changes since that ancestor, `goreleaser` runs the complete
  static, security, script, and design gates (`check_go_security.py`, `fmt`,
  `vet`, `lint`, `publisher-test`, `ci-test`, `test-design`, `design-check`)
  without repeating `go test -race ./...`. Any untested Go/contract change,
  snapshot dispatch, or verification error fails closed to full `make check`.
- **Read-only iOS dependency caches and multi-core Xcode builds (`ios-test-delivery.yml`, `ci.yml`)**:
  `setup-node` (npm), `setup-ruby` (`bundler-cache: true`), and SHA-pinned
  `actions/cache` for `~/Library/Caches/CocoaPods` use exact lockfile keys only
  (never caching `DerivedData`, `Pods/`, or signing material), and `xcodebuild`
  scales `-jobs` to available ARM64 runner cores capped at 4.

From the version stamp through the final pre-tag fix, each main push runs all suites. Normal scope resumes once the nearest stable tag contains the same stamp.

## Publish the website documentation

The gtmux repository owns the README, reference and guides. Review the product site
copy in the website repository. Preview generated documentation with the exact
candidate commit. Sync the published site to the final release tag once the signed
release is available. Check the docs source manifest, internal links and public
pages on both website origins. Keep each site's existing access policy.

## Retrieve encrypted results consistently

Create an empty owner-only directory under task storage (`umask 077; mkdir ...`).
For a successful delivery whose workflow and delivery use the same exact commit:

```sh
python3 mobileapp/scripts/fetch-delivery.py --platform ios \
  --run RUN_ID --attempt ATTEMPT --artifact ARTIFACT_ID \
  --source FULL_COMMIT --output PRIVATE_RESULT_DIR
```

Use `--platform android` for Android. Authentication comes from the existing
`GH_TOKEN` or `gh auth token`; do not put credentials in arguments. The command
checks latest exact-source main CI, workflow/run/attempt, complete successful jobs,
artifact identity/expiry, published length/SHA256 and a single regular age-encrypted
ZIP member. It writes `VERIFIED.json` and encrypted bytes only. It does not decrypt,
sign, publish, install, issue links or retry a mutation. A delivery that intentionally
builds a different commit from its workflow checkout needs separate provenance
review; this command refuses to infer that relationship.

Only transient GET errors and HTTP 429/502/503/504 are retried, at most three times.
Normal TLS certificate and hostname checks stay enabled. If current evidence shows
an address-family problem, `--ipv4` changes resolution only in that process. The
GitHub credential is never forwarded to the artifact storage redirect. No global
proxy, DNS, TLS or authentication settings are changed.

Rerunning with the same output directory revalidates metadata and cached bytes,
avoiding another binary download. An incomplete or corrupted cache fails without
overwriting it; inspect it and select a new private directory. Do not mix decrypted
results into the transport directory. Decrypt and validate package signatures,
entitlements, source, native symbols and private publication receipts separately,
then run `python3 mobileapp/scripts/deliver-mobile-package.py` to install directly on a reachable paired physical device first or upload/return the `builds.ccy.dev/install/...` link (`--audience user` for the private user reply; `--audience receipt` for redacted HQ/audit receipts),
using the existing platform runbooks.

### Retry an interrupted mobile upload

Keep the signed package, verification record and private work directory together. Run the same handoff command again. The uploader reuses its existing `receipt.json` when resuming a publish. An expired publication with a build ID needs only a new link. A failed replacement leaves the previous record intact.

For Android, pass the matching `VERIFICATION.json`. The handoff checks `apk.sha256` and `apk.bytes` before device access. If verification fails, check the signed package and its source receipt together. Do not edit the digest or substitute another signing identity.

## Measure the delay before changing the process

Record these separately: preparation/rework, PR/main critical path, runner queue,
protected-environment review, build/export/notarization, transport/retries,
installation and evidence/cleanup. A job with runner ID zero and no steps did not
spend that time compiling. API job `started_at` can also include approval wait;
compare review and runner-acquisition events before calling it execution time.

Release 169 provides a concrete baseline:

| Stage | Observed time | Interpretation |
| --- | --- | --- |
| Final main CI | about 31 min | Android build 8m19s, then phone 9m58s and tablet 10m51s serially |
| Notes correction CI | about 27 min candidate + 31 min main | Android notes were omitted from the first preparation; early preflight prevents this omission |
| CLI release | 6m19s | Includes the full release gate; retained |
| Signed Mac job after acquisition | 6m17s | One earlier attempt never acquired a runner and waited 15m02s |
| iOS job after acquisition | 15m56s | One earlier attempt never acquired a runner; review and queue wait are separate |
| Android production build | 9m12s | Independent delivery, not emulator test time |

The parallel emulator path removes one serial leg (roughly ten minutes in this
sample), offset by artifact transfer, dependency setup and actual runner queue.
Measure new candidate and main runs before claiming an end-to-end speedup. It does
not promise to eliminate hosted-runner capacity or intermittent TLS failures.

If a job was never acquired, inspect its annotation and retry only failed jobs
after confirming the previous attempt has ended. GitHub documents
[failed-job reruns](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/re-run-workflows-and-jobs).
Keep successful build receipts; a rerun stays on the original ref and SHA. Any
future runner migration needs a separate unsigned/native and signing-chain
validation against the official [runner inventory](https://github.com/actions/runner-images).

Transport copies and build intermediates remain task-owned. Preserve only unique
recovery material and concise evidence. Before writing the permanent release
archive, run the [project destination and retention checks](design/hq-storage-recovery.md#stored-deliverables).
Configuration changes never authorize deletion of older protected archives.

For browser changes, run `node --test internal/server/web/*.test.cjs` before `npm test --prefix tests/web`. The VM logic harness must load the same generated shared models as the real page; rendered-browser success does not cover a missing harness dependency. `make check` is the core gate and does not run either separate browser layer.

Before opening the first PR, audit both current user guides and design documents for the changed interactions. Keeping only the design authority current can leave obsolete instructions in the published website and cause another CI cycle after the implementation is otherwise ready.

## Mac runner availability

Native Mac CI and signed releases use the same verified Apple toolchain.
CI builds the app and Widget host/extension for arm64 and x86_64 and runs
the native tests, design and resource checks. Signing and notarization remain required.
Host availability does not guarantee queue time; report actual next-release
measurements separately from build work and failed experiments.

## Complete a release after a Mac-only failure

When the current stable release's CLI archives are complete but the Mac build failed,
the repository owner can manually dispatch `release` on `main` (after its latest
main-branch checks pass) with `recovery_tag=vX.Y.Z`. The product tag, CLI assets and
release audience stay unchanged; recovery does not rebuild every platform.

Recovery independently checks the product annotated tag, the latest main-branch CI
for both the product source and the workflow definition, the most recent failed
release run for that tag and its successful CLI record, and the published CLI asset
digests. Other repositories, operators, branches, superseded versions or releases
that already published a Mac package are refused. Recovery builds the original
product source in an isolated clean directory on `xcode-27` / Xcode 27.3 (27C47), the same
host verified for universal compilation in ordinary releases.
[Upstream reproduced the Intel runner ticket-connection failure](https://github.com/actions/runner-images/issues/14924),
so the host changed; actual signing, notarization and stapling on the run remain the
delivery gate.

Signing, Apple `Accepted` status, ticket stapling, independent staple validation,
source/workflow/run/attempt/digest checks, the Homebrew cask and the dual-origin
signed mirror must all succeed. If recovery fails again, the submitted Mac ZIP is
kept only in an authenticated, two-day diagnostic artifact and never treated as a
publishable package. An interrupted publication can reuse an already uploaded object
whose digest matches byte-for-byte without overwriting different content. The signed
release manifest records the original product source while the build receipt records
the workflow definition separately.

Original failure records remain intact, and the recovery run is reported separately
from the original CLI run. A successful recovery does not replace local installation
verification. Workflow fixes can be reverted normally without rewriting product tags.
See [signing and notarization](release-signing.md).

## Watch a release from an operator machine

Use `make release-push TAG=vX.Y.Z` to push the reviewed annotated tag and watch
in the foreground. A bare Git push runs hosted jobs only. Resume with
`make release-watch TAG=vX.Y.Z` on the clean tagged checkout. The watcher polls
every 30 seconds for up to 180 polls. After five minutes queued it probes this
machine. It never cancels a job. Only a completed capacity cancellation with no
runner or steps, a successful CLI and no competing publisher allow a local build.
Investigate build, test, signing and notarization failures separately.

Use `make release-check` on each Mac. Allow 4 GiB free on both the checkout and temporary volumes and 8 GiB RAM, install
Xcode and Go, and configure public Git identity, GitHub and tap write access,
service settings, Developer ID and Apple notarization as in [signing](release-signing.md).
Use GTMUX_RELEASE_HOSTING_DIR (default ~/.config/gtmux/release-hosting) for
signing-private.pem and publication-token, or set GTMUX_RELEASE_SIGNING_KEY_FILE
and GTMUX_RELEASE_PUBLISH_TOKEN privately. Missing prerequisites leave hosted
work intact. Never copy secrets into a checkout or a report.

If the ZIP and local acceptance assets already exist, run
`python3 scripts/mac_fallback.py mirror vX.Y.Z --archive /path/to/original.zip`
from clean, tested current main on a trusted signing Mac. Retain the original
ZIP for comparison. Both download origins must return all exact assets before
stable changes. See delivery-*.html, .md and .json alongside the original
acceptance assets. Local installation compares the operator's binaries at
publication time. Hosted builds cannot observe them. Private device delivery
is tracked separately.

Without explicit gtmux notary settings, the local publisher also accepts the
exported ASC_KEY_PATH, ASC_KEY_ID and ASC_ISSUER_ID together.

### Required test evidence

Map the executable test, not a second selector for the helper it calls. CI checks unbound helper selectors before scheduling devices. Run `python3 scripts/release_acceptance.py --verify <main-sha>` after main CI passes and before tagging. The v1.0.275 tag stopped before publication, so its changes are compared against v1.0.274.

Keep macOS-only Go tests in `*_darwin_test.go` and register their titles in `scripts/native_acceptance.py`. The Mac job runs them and exports results by package and test name. A Linux skip cannot satisfy this check.

Expand **Required checks** in the acceptance report. The denominator counts source entries, including four regression checks for draft safety, working state and HQ delivery. New entries in instrumented suites are compared with the preceding stable tag. Every main push before the prepared version ships selects all test jobs. Before a new tag publishes or a local Mac package is built, missing baselines, missing core declarations, ambiguous matches, skipped instances and missing passes block delivery. Historical recovery retains its original evidence rules.

Use the source entry ID and the job link to investigate gaps. An entry may have multiple runner rows. A literal browser width loop needs every declared width. Jest groups instances at the reported source line and cannot prove parameters that the runner never enumerated. Source selectors can refer to helpers. Register the executable test title or method in the reviewed mapping for new automated checks. Benchmarks, harnesses and fixtures are listed separately. Manual and device-only checks without a supported exporter still require separate review. Replays show what the current checks would require, without changing historical results.

**Device results.** Expand Android emulator runs to inspect each phone and tablet shard. Attribution requires the selected successful jobs, matching archive digests, product and attempt, the same APK and complete non-overlapping scenario sets. A phone result cannot satisfy a tablet or iOS check. Go parent records are context only when the dynamic subtest cannot be identified. A missing declaration flags a source index that needs review.

### Device regressions and gaps

PRs selected for native iOS compile the unsigned app and extensions and run four iPhone checks covering connection, pairing, draft protection and busy sends. Only the full and optional Duo profiles seed a photo and test native editor handoff. See `ios-smoke-<attempt>`. Main and release validation require the full `acceptance-mobile-e2e-<attempt>` results. Run **iPhone Duo (optional)** manually for the 17 phone scenarios. Its `ios-duo-<attempt>` results are separate. A missing device fails preflight before dependencies install. An iPad screenshot timeout retries the capture once. Interactions and assertions never retry.

For a local check, run `python3 scripts/device_journeys.py ios --profile full --preflight` before building. With dependencies installed and at least 4 GiB free on both the home and results volumes, use `RUNNER_TEMP="$(mktemp -d)" IOS_PROFILE=full bash scripts/run-device-journeys.sh`. Reserve additional space for a cold build. Keep personal paths and logs private.

Local iOS journeys open Simulator by default. Keep the desktop session signed in. Set `GTMUX_E2E_HEADLESS=1` only on a host where XCTest works without a window. GitHub Actions always uses headless mode. Booting the simulator and installing the app do not verify the Appium session.

For a functional check without a build, run `python3 scripts/device_journeys.py ios --profile duo --probe` in the account that runs tests. This boots a disposable device, launches Settings and deletes the device. A migration warning remains visible even if launch succeeds. Only the actual journeys count as test evidence. Duo remains optional. Both the probe and the full run limit shutdown and deletion to 60 seconds each, targeting only the UUID returned by creation. A failed cleanup cannot yield a pass.

iPhone checks invalid addresses, pairing, session details, usage in both languages and themes, draft protection, busy sends, notifications and server switching. iPad checks split view, HQ, tasks and session navigation. Run simulators serially. The iPhone suite also checks numbered answers, empty lists, long tasks, guest access and empty knowledge. All 18 required journeys including photo markup must pass with captures bound to the revision, producing attempt and file digests. A live-server scenario is separate. No nightly full run is scheduled.

Open **Historical entries** in the HTML report to filter by result or search by ID. A declaration can own several parameter values. A duplicate links to its owner. Removed titles, setup steps and checks outside this run never add a pass. The native job also runs the Darwin launch test, two document programs and both App Store metadata suites.

When a declaration changes, review the corresponding rule in `scripts/registration.json` against source and the runner output. The anchor is the first 20 hex characters of SHA-256 over the trimmed declaration line. IDs use the runner's full suite and title. Jest uses the exact source location and instance count. Never change the frozen historical list or accept partial groups.

HTML embeds synthetic screenshots. The previous stable acceptance asset supplies Go statement coverage deltas in percentage points and recovered job counts. Compare captures only across identical models and runtimes. Review the mean absolute RGB difference on a 16 × 16 sample manually. Unavailable comparisons remain blank.

The 636 historical gaps at 1.0.271 are bounded by ID, source path and name. Helpers and retired declarations never count as passes. New unmatched entries, unpassed mandatory scenarios and missing device evidence block publication.

Local reruns require a dedicated temporary output location, the matching simulator build and installed Appium drivers. The macOS check operates only on the running app at the supplied path with existing Accessibility permission. Local results are supplemental and cannot replace the hosted gate. Keep local logs and real user surfaces private.

```bash
out=$(mktemp -d)
python3 scripts/device_journeys.py ios --app "$SIM_APP" --output "$out/ios"
ANDROID_SERIAL=emulator-5554 python3 scripts/device_journeys.py android --app "$QA_APK" --output "$out/android"
python3 scripts/device_journeys.py macos --app "$HOME/Applications/Gtmux.app" --output "$out/mac"
```

The report shows wall time from first job start to last completion, including retry gaps, and the longest job. Overlapping jobs count once. Device lanes check project-local drivers against the lockfile. The collector downloads at most four case archives at once and validates every selected attempt.

### Reading execution times

Expand **Timeline** in the acceptance report. Main CI spans workflow creation to the final non-skipped job, including waits and gaps between attempts. Concurrent jobs share a UTC axis. Cumulative time sums each measured execution once, including retries, with carried results in their original attempt. Waiting starts at job creation and includes scheduling. Unassigned cancellations have wait time only. A dash means unknown. Release jobs appear separately as completed at report time.

For a private replay use `python3 scripts/release_acceptance.py --with-ios-timing <trusted-acceptance.json> <local-receipt.json> <new-directory>`. Only set `GTMUX_IOS_FALLBACK_JOB=<numeric-job-id>` at launch for a clean full run on the same commit after the original hosted iOS job ended without a runner. The handoff timestamp is local invocation, with no inference about earlier decisions. Local observations never change hosted gates or pass counts. Keep receipts private.

# ci-checks Specification

## Purpose
Choose PR checks conservatively, expose the chosen scope, and fail incomplete
validation without involving release credentials or deployment approval.

## Requirements

### Requirement: Conservative check selection

PR and main-push CI SHALL always run policy/docs, strict specs, bilingual pairing, workflow validation and CI guard tests. Only recognized docs, `.openspec.yaml` metadata and policy-only guard scripts MAY omit platform suites. Known module and scoped Go package changes SHALL run complete corresponding suites and explicit downstream consumers; mixed changes SHALL use the union.

#### Scenario: Prose changes

- **WHEN** a PR changes only recognized Markdown documents, archived/active `.openspec.yaml` metadata, or policy-only guard scripts
- **THEN** policy and documentation gates run while native/platform suites can skip

#### Scenario: Pure Go CLI or supervisor package changes

- **WHEN** a PR changes non-HTTP Go packages (such as `cmd/gtmux` or `internal/hq`) without touching shared contract, server, artifact, relay, or dependency files
- **THEN** policy/docs, complete Go (`test`), and `cross-build` suites run while unrelated iOS, Android, menu-bar, Web, and Worker suites can skip (whereas `internal/server`, `internal/artifact`, and `relay` include their Web, RN, menu-bar, or relay consumers)

#### Scenario: Uncertain or mixed impact

- **WHEN** diff resolution fails, a new unknown component is added, `scripts/ci.py` or `api/contract.md` changes, or a shared contract file is renamed into docs (both rename paths and deletions are classified, and manual CI runs all suites)
- **THEN** all platform suites are selected

#### Scenario: Module changes

- **WHEN** a PR changes menu-bar Swift code and Web styles
- **THEN** Swift, complete Go and Web suites run, while unrelated phone/Worker suites can skip

### Requirement: Uncertain impact triggers full validation
Shared contracts/assets, dependencies, CI selector changes, symlinks or unknown/unreadable diffs SHALL run all suites and explain the selection.

#### Scenario: Uncertain impact triggers full validation
- **WHEN** the diff cannot be read
- **THEN** run every suite and explain why

### Requirement: Stable result aggregation

The always-running aggregate SHALL require successful scope, policy and every
selected suite. Missing, failed, cancelled or skipped required suites SHALL fail
the aggregate. An unexpected failure in an unselected suite SHALL also fail.
The classifier tests SHALL discover workflow jobs so an added suite cannot silently
escape aggregation. PR CI SHALL use read-only permissions and no delivery secrets.
Manual check cancellation SHALL NOT cancel the main-push check used by test delivery.

#### Scenario: A selected job skips

- **WHEN** native compilation is selected but the native job is skipped
- **THEN** the aggregate fails rather than reporting the PR as checked

#### Scenario: Manual full check overlaps a main check

- **WHEN** a manual full check starts while the main-push check is running
- **THEN** it runs in a separate cancellation group and the main check continues

### Requirement: Rendered and native build checks

Affected Web CI SHALL exercise real embedded assets against a synthetic loopback API
in Chromium, covering enrollment/retry, private-content revocation, live Chat refresh,
sidebar/restore controls and read-only narrow-screen layouts. Failure evidence SHALL
be retained.

#### Scenario: A narrow toolbar overflows

- **WHEN** a CSS change makes the plain-shell toolbar wider than a narrow viewport
- **THEN** the rendered browser suite fails and retains a screenshot/trace

### Requirement: Unsigned simulator products
Affected mobile CI SHALL compile the app and its extensions for iOS
Simulator targeting ARM64 independently of the runner host architecture, without signing, provisioning, uploading or installing. Runner-space
preflight SHALL fail before a native build with insufficient space.

#### Scenario: Unsigned simulator products
- **WHEN** an iOS runner lacks build space
- **THEN** fail before compiling the app or extensions

### Requirement: Incomplete scanner output is a failure

The vulnerability gate SHALL fail scanner execution failure or missing/invalid JSON
protocol output. It SHALL continue to fail reachable advisories with an upstream fix
and warn on reachable advisories without a fix.

#### Scenario: Scanner startup fails

- **WHEN** the scanner exits nonzero without JSON findings
- **THEN** CI fails and does not claim no reachable vulnerability

### Requirement: Distinguish validator startup failure from invalid specifications

The design gate SHALL require a complete structured verdict from the pinned OpenSpec validator for the current checkout with a nonempty inventory and consistent totals. Invalid specification results SHALL fail as spec errors. Missing tools, invocation/cache failures, timeouts, malformed output, contradictory success and checkout mismatch SHALL fail as tool/setup errors, never success or an asserted malformed-spec verdict without evidence.

#### Scenario: npx cannot start the validator

- **WHEN** the process cannot execute or does not produce a complete current-checkout report
- **THEN** the gate fails with a tool/setup diagnosis

#### Scenario: The validator reports an invalid item

- **WHEN** a complete report contains a failed specification even with process exit zero
- **THEN** the gate fails with the actual invalid item

### Requirement: Keep operator privacy policy outside public checker source

Exact personal/operator terms SHALL be read from private CI configuration or a
private local JSON policy, never embedded in the public checker. The check SHALL
inspect tracked paths and text, including checker code and fixtures, without
printing policy values or matched source content. Configured but missing, malformed
or unreadable policy and source-read failures SHALL fail the check. The wrapper
SHALL remove policy variables before starting unrelated build/spec helpers.

#### Scenario: A checker contains a private term

- **WHEN** a tracked checker or fixture reintroduces a configured private identifier
- **THEN** the check fails without exempting its own source or echoing the identifier

#### Scenario: Private policy is unavailable

- **WHEN** a repository-owned policy job has no usable private policy
- **THEN** it fails instead of claiming privacy coverage
- **AND** a fork job without that policy explicitly reports its coverage gap

### Requirement: Private policy availability
Repository-owned PR, main-push and manual policy jobs SHALL require the private
policy. Fork jobs SHALL NOT receive it and SHALL explicitly disclose skipped
exact-term coverage; maintainers SHALL apply the private check before merging an
outside contribution. The check SHALL NOT claim image-content, general-secret or
historical-commit coverage.

#### Scenario: Private policy availability
- **WHEN** a fork runs checks without access to private terms
- **THEN** report the coverage gap and require the private check before merge

### Requirement: Parallel Android checks preserve one build identity

The selected Android CI SHALL build and lint the QA APK once, record its source and SHA256, and run the complete phone and tablet emulator suites in independent jobs using those identical bytes. Artifact names SHALL include run attempt. Missing artifacts, source mismatch, checksum failure, skipped or failed selected legs SHALL fail the aggregate. Each leg SHALL retain separate evidence.

#### Scenario: One emulator leg fails

- **WHEN** the phone passes but the tablet fails or is cancelled
- **THEN** the required aggregate fails, while phone evidence remains available

### Requirement: Early release preparation and bounded retrieval

Maintainers SHALL be able to stamp an explicit stable version without creating a tag and preflight version and bilingual notes for every selected mobile platform before opening the release PR. Android notes SHALL remain independent of Apple notes.

#### Scenario: Android notes are missing

- **WHEN** an Android release is selected without that version's bilingual Android entry
- **THEN** the read-only preflight fails before a native build or tag publication

#### Scenario: The transport fails transiently

- **WHEN** an artifact GET fails before completion
- **THEN** retrieval may retry within its bound, and only complete digest-verified encrypted bytes become output

### Requirement: Exact delivery retrieval
Retrieval SHALL require an exact successful source/run/attempt/workflow and a nonexpired encrypted artifact with a published digest. GET retries SHALL be bounded, credentials SHALL NOT cross an origin boundary, and corrupted or partial downloads SHALL NOT be exposed as verified results.

#### Scenario: Exact delivery retrieval
- **WHEN** a download has no matching trusted digest
- **THEN** withhold the result

### Requirement: Verify actual native target coverage

Unsigned iOS CI SHALL retain the normal standard host and explicitly compile for ARM64 Simulator. It SHALL inspect the actual app and both embedded extension executables before success. Missing products or an unexpected architecture SHALL fail the gate. The complete native build SHALL pass on the actual candidate and main, without signing credentials or changes to the production delivery runner.

#### Scenario: An extension target drifts

- **WHEN** an embedded extension is missing or compiled for an unexpected architecture
- **THEN** the unsigned native gate fails even if xcodebuild itself returned success

### Requirement: Check effective public commit identity

Release preflight SHALL inspect the effective author and committer identities before platform preparation succeeds. It SHALL accept the project public or GitHub no-reply identity, redact rejected configured addresses, and never change shared Git configuration. A separate identity-only mode SHALL be available before ordinary public task commits. This check SHALL NOT claim removal of metadata already published.

#### Scenario: A work identity is inherited

- **WHEN** the effective author or committer uses an address outside the public identity policy
- **THEN** preparation fails without printing that address or changing configuration

### Requirement: Parallel desktop builds preserve publication ordering

The CLI release gate/build and Mac signing/notarization build MAY run concurrently
at the same official source. The Mac build SHALL have read-only repository access
and SHALL NOT upload release assets or update casks. A separate publisher SHALL
require both successful builds, consume only their run-scoped immutable Mac ZIP,
and verify its source, ref, run, original build attempt, size and trusted SHA256
before upload. It SHALL NOT rebuild or re-sign during transfer.

#### Scenario: CLI fails while Mac succeeds

- **WHEN** the parallel Mac build passes but the CLI release gate fails
- **THEN** no Mac release asset, cask or signed mirror is published by that run

#### Scenario: Only publication is retried

- **WHEN** a failed publisher is rerun after its Mac build already succeeded
- **THEN** it verifies the original successful build artifact ID and build attempt
- **AND** a changed ZIP or artifact from another source/run is rejected

### Requirement: Mirror publication ordering
The official signedmirror SHALL wait for successful Mac publication as well as both builds. Historical
serial releases SHALL remain eligible for exact-source mirror validation.

#### Scenario: Mirror publication ordering
- **WHEN** Mac publication fails
- **THEN** leave the signed mirror unchanged

### Requirement: Mac host selection preserves universal product checks

Mac native checks and signed release builds MAY use different qualified standard
hosts. CI SHALL compile the app and Widget host/extension for arm64 and x86_64 and
run every native unit suite and design check on its selected host. A host with
native rendering failures SHALL NOT count as native UI acceptance, even if it
compiles a universal artifact.

#### Scenario: A Mac job changes hosted architecture

- **WHEN** a standard Intel host builds a signed release and native CI uses ARM
- **THEN** both product architectures are compiled and every native check runs on the qualified CI host
- **AND** official artifacts remain universal with the same publication gates

### Requirement: Release architecture verification
Release artifacts SHALL retain existing universal,
signing and notarization checks. iOS host selection and actual ARM64 product
verification SHALL remain independent.

#### Scenario: Release architecture verification
- **WHEN** a host changes
- **THEN** retain universal, signing and notarization checks

### Requirement: Reviewed test design and traceable case catalogue

Test additions, changes, moves and removals SHALL record observable expected behavior,
layer and planned sources in a reviewed design before implementation. The review SHALL
state its actual author/type and SHALL NOT fabricate independent or user approval.
PR CI SHALL verify that the sealed case design precedes test implementation commits.

#### Scenario: Implementation and design arrive together

- **WHEN** a PR introduces its reviewed design in the same commit as its first test edit
- **THEN** the test-design history gate fails even if snapshot hashes match

#### Scenario: An implementation drifts from its record

- **WHEN** a test source changes without updating its reviewed mapping and catalogue
- **THEN** validation fails instead of silently claiming coverage

### Requirement: Test catalogue integrity
Snapshot gates SHALL verify source hashes, case indexes and implementation selectors;
a normal final squash SHALL retain the reviewed record and snapshot checks. Legacy
inventory SHALL NOT be labelled retrospective approval or runtime passes.

#### Scenario: Test catalogue integrity
- **WHEN** an implementation selector no longer exists
- **THEN** fail the snapshot gate

### Requirement: Separate native oracles and manual tools

Affected iOS CI SHALL execute the production Foundation HTML and Markdown procedural
oracles with assertions enabled, separately from unsigned app compilation. Ordinary
RN/Appium regression collection SHALL exclude the audited HQ-header/knowledge captures,
keyboard probe and send-reproduction tools. Existing separately gated Store/site/visual
capture workflows MAY retain their dedicated entry points and SHALL NOT count as
functional acceptance merely because capture completed.

#### Scenario: Native document behavior fails

- **WHEN** the production parser fails a native document oracle
- **THEN** the iOS job fails even if the application would compile

#### Scenario: A diagnostic points at an ordinary service

- **WHEN** URL/token are supplied but the endpoint lacks the synthetic fixture identity or exact target
- **THEN** the send diagnostic refuses before accessing a device

### Requirement: Isolated diagnostic targets
Explicit send diagnostics SHALL verify an owned loopback fake server and an exact,
unambiguous pane before device access, and SHALL NOT choose the first live agent.
Knowledge capture SHALL NOT perform knowledge promotion actions.

#### Scenario: Isolated diagnostic targets
- **WHEN** the target pane is ambiguous
- **THEN** stop before accessing the device

### Requirement: Independent cross-client behavior assertions

Cross-client presentation regressions SHALL consume shared synthetic expectations
but exercise actual RN components and browser DOM independently. Fixtures SHALL cover
provider identities, source turn ordinals and record counts, HQ message provenance,
Markdown/code and scoped document actions. Passing shared pure helpers alone SHALL NOT
be reported as rendered parity or native device acceptance.

#### Scenario: One renderer uses the wrong count or label

- **WHEN** one renderer changes loaded-window counts, call labels or sender identity
- **THEN** its component/browser test fails against the shared expectation fixture

### Requirement: Hermetic real-handler contracts
Synthetic Go HTTP handler outputs SHALL be compared with independent RN and Web fake responses in ordinary CI, including types, empty values, pagination and permission errors. Fakes SHALL NOT replay expected responses to manufacture agreement.

#### Scenario: A fake drifts from history semantics
- **WHEN** a fake renumbers source turns or returns a different stale-cursor status
- **THEN** its hermetic contract check fails without a running user server

### Requirement: Isolated and measurable test execution
Android journeys SHALL retain their full assertions and permit capability blocks with explicit setup and blocked dependencies. Browser process reuse SHALL preserve per-case contexts and fake servers. Timings SHALL distinguish action and evidence/setup cost. Test-only CI narrowing SHALL prove non-product ownership and fail closed on uncertain dependencies.

#### Scenario: A block setup fails
- **WHEN** setup fails before its selected UI checks
- **THEN** dependent checks are blocked with the first cause and independent blocks remain eligible

#### Scenario: A browser context changes storage
- **WHEN** the next case uses the same browser process
- **THEN** its fresh context and fixture cannot observe the previous case state

### Requirement: Incremental test-design history preserves historical mappings
When a PR modifies an existing test file and appends newly reviewed case IDs in `implementations.json`, `--pr-history` SHALL verify that every newly added case ID was sealed in an earlier commit without requiring untouched historical case plans to be re-sealed. Modifying an existing test file without adding a new case ID SHALL still require at least one mapped case plan to be freshly sealed before the first test edit.

#### Scenario: Appending a reviewed case to an existing test file
- **WHEN** an existing test file retains its historical case ID and adds a new case ID sealed in an earlier PR commit
- **THEN** `--pr-history` succeeds without modifying the historical design seal
- **AND** editing the test file with neither a new case ID nor a freshly sealed existing plan fails

### Requirement: Scoped mobile release metadata and non-shared RN UI checks
Mobile release metadata (`.srchash`, `android.json`, `GtmuxMobile.xcodeproj`) SHALL select only affected mobile, iOS, and Android checks, and non-shared RN UI sources SHALL omit `web` while Web-consumed `mobileapp/` sources continue selecting `web`.

#### Scenario: Pure RN component and mobile release prep
- **WHEN** a PR edits a non-Web-shared RN UI component or mobile release-note metadata
- **THEN** `ci.py` selects the affected mobile and native suites without `menubar`, Go `test`, or `web`

### Requirement: Sharded Android phone CI and SHA-pinned Node 24 workflows
Android phone and tablet CI SHALL each execute across two verified shards under their aggregate check names. Workflow files SHALL pin third-party actions by commit SHA on Node 24 runtimes, avoid moving `macos-latest` aliases, and include `./scripts/check-design.sh --source-only` in `make check`.

#### Scenario: Android phone and tablet shard verification
- **WHEN** Android CI runs on a mobile change
- **THEN** both phone and tablet verify all 31 cases across two parallel shards under `Android phone emulator flows` and `Android tablet emulator flows`
- **AND** a corrupt system image archive permits one download retry before boot, without replaying gestures or assertions

### Requirement: Release source gate enforces annotated tags and bilingual What's New notes
Before building or publishing release artifacts on a `refs/tags/vX.Y.Z` push, `Resolve release source` (`scripts/macos_release_source.py`) SHALL verify that the tag is an annotated tag pointing to the exact `GITHUB_SHA` commit with passing `main` push CI and contiguous, non-empty `user:` and `user-zh:` What's New blocks without orphan bullets. `--check-notes <file>` SHALL validate tag notes locally before tagging.

#### Scenario: Tag push missing user: or user-zh: What's New blocks fails before builds
- **WHEN** `release.yml` runs on a `vX.Y.Z` tag that is lightweight, lacks passing `main` push CI, omits `user:` or `user-zh:`, or splits bullet lines across a blank line
- **THEN** `Resolve release source` fails closed before `goreleaser` or `menu-bar app (macOS)` executes

#### Scenario: Pre-tag local note validation
- **WHEN** an operator runs `python3 scripts/macos_release_source.py --check-notes <file>` on a release-notes file containing valid `user:` and `user-zh:` blocks
- **THEN** the check exits `0` and confirms both English and Chinese user-note counts

### Requirement: Top-of-file mobile delivery rule guard and script scope

`scripts/workflow_guard.py` SHALL verify that `AGENTS.md` declares `mobileapp/scripts/deliver-mobile-package.py` within the top mandatory-workflow header (`<= 80` lines) so harness context truncation cannot omit the local-first / remote-link-fallback rule. `scripts/ci.py` SHALL classify `mobileapp/scripts/deliver-mobile-package.py` and `mobileapp/scripts/deliver_mobile_package_test.py` under `QUALITY_ONLY_SCRIPTS` exercised by `make publisher-test`.

#### Scenario: Mobile delivery handoff rule omitted or buried in AGENTS.md

- **WHEN** `AGENTS.md` omits `deliver-mobile-package.py` or moves it past line 80
- **THEN** `workflow_guard.py` fails closed in the mandatory policy check

#### Scenario: Maintainer mobile handoff script classification

- **WHEN** a change edits only `mobileapp/scripts/deliver-mobile-package.py` and `mobileapp/scripts/deliver_mobile_package_test.py`
- **THEN** `ci.classify` keeps `full=False` and `selected=[]` while `make publisher-test` runs the unit suite in `quality`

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

### Requirement: Verified fast Go release gate on unchanged Go inputs
On a `vX.Y.Z` tag push, `scripts/macos_release_source.py` SHALL emit `go_gate=fast` only when an ancestor passed `ci.yml`'s `test` job on `main` push CI and `scripts/ci.py` proves no Go, CLI, or shared-contract inputs changed since; otherwise it SHALL emit `go_gate=full`. Under `fast`, `release.yml` SHALL still run security, fmt, vet, lint, publisher-test, ci-test, test-design, and design-check gates before GoReleaser, skipping only redundant `go test -race`.

#### Scenario: Tag built on release-prep commit after green Go main CI
- **WHEN** `vX.Y.Z` tags a release-prep commit whose ancestor passed `main` push CI's `test` job and intermediate commits changed only mobile metadata or docs
- **THEN** `Resolve release source` outputs `go_gate=fast` and `goreleaser` runs all static/security/design/script gates without repeating `go test -race`

#### Scenario: Tag has untested Go changes or missing ancestor CI evidence
- **WHEN** any `.go` or shared-contract file changed after the last green `main` `test` job, or API/git verification fails, or `release.yml` runs as a snapshot dispatch
- **THEN** `Resolve release source` outputs `go_gate=full` and `goreleaser` runs full `make check`

### Requirement: Property-based tests run within existing Go and Mobile CI gates

Property-based test suites (`PBT-*`) in Go (`pgregory.net/rapid`, `testing.F`) and `mobileapp` (`fast-check`) SHALL run inside standard `go test -race ./...` and `cd mobileapp && npm run check` CI gates with bounded default budgets, keeping `CGO_ENABLED=0` builds and sealed test-design traceability intact. Deep budgets SHALL be exposed via `make test-pbt` and `make test-pbt-deep`.

#### Scenario: Default PR CI executes Wave 1 Go and Mobile PBT suites

- **WHEN** `go test -race ./...` and `cd mobileapp && npm run check` run on a PR
- **THEN** all `PBT-001` through `PBT-010` property tests and fuzz seed corpora execute deterministically within bounded budgets
- **AND** `CGO_ENABLED=0 go build ./cmd/gtmux` remains unaffected because PBT helpers are confined to `_test.go` and `devDependencies`

#### Scenario: Wave 2 state-machine and conservation suites run in PR CI

- **WHEN** `go test -race ./...` or `make test-pbt` runs on a PR
- **THEN** `PBT-011` through `PBT-014` (`hqnudge`, `hqwake`, `server` share lattice, `usage` incremental conservation) execute deterministically within bounded budgets

#### Scenario: Shrunk counterexample is reproducible

- **WHEN** a `rapid` or `fast-check` property fails on a generated input or state-machine sequence
- **THEN** the runner prints the shrunk minimal counterexample and replay seed so the failure can be reproduced locally and pinned into the regression corpus

### Requirement: Bounded recovery of unassigned CI jobs
CI SHALL retry only confirmed hosted macOS allocation failures for the current source and latest attempt, with at most two automatic retries. It SHALL preserve all selected checks and avoid executing candidate code in the recovery job.

#### Scenario: Capacity unavailable
- **WHEN** an eligible job never starts and the provider explicitly reports it could not acquire a runner
- **THEN** only failed jobs and their dependents are requested again after freshness checks

#### Scenario: Ambiguous or outdated failure
- **WHEN** work started, another job independently failed, the head changed or the retry budget ran out
- **THEN** the listener does not request another run

### Requirement: Compatible native builds and input-aware reuse
CI SHALL retain ARM64 unsigned simulator outputs on qualified standard hosts and ARM-only Mac UI checks. Recognized platform-local edits SHALL retain their downstream checks. Caches SHALL be optional and shall not replace verification.

#### Scenario: Platform-local change
- **WHEN** a change is confined to Android app sources or Android automation
- **THEN** mobile and all Android checks run without requiring Apple runners

### Requirement: Release acceptance evidence
Each tagged release SHALL attach a human-readable report and machine-readable evidence for its exact main push before signed promotion.

#### Scenario: Selected suites only
- **WHEN** the release source has successful scoped main CI
- **THEN** report jobs, steps, skips, available test cases and evidence references without treating skipped suites as passing

#### Scenario: Invalid evidence
- **WHEN** a required result is missing or belongs to another source
- **THEN** stop promotion and do not publish a successful acceptance claim

### Requirement: Verified local Mac release recovery
Maintainers SHALL be able to recover an unallocated hosted release on a capable Mac without replacing published assets or skipping source, CI, signing, notarization or public readback checks.

#### Scenario: Hosted capacity exhausted
- **WHEN** an operator watches an exact tag and the unassigned Mac job ends with provider capacity evidence and a successful CLI
- **THEN** run local recovery only after host readiness and release ownership checks and record the outcome

#### Scenario: Unsafe recovery
- **WHEN** a runner executed failing steps, the source changed, another publisher is active or verification fails
- **THEN** stop before local promotion

#### Scenario: Delivery evidence
- **WHEN** a release is verified after publication
- **THEN** expose source, allocation delay, notarization, mirror status and separately observed installation without disclosing private data

### Requirement: Release test inventory and module coverage
Release evidence SHALL separate test inventory from executed cases, show new and retained designs, identify property tests and report measured Go package statement coverage without treating missing evidence as a pass.
#### Scenario: Version review
- **WHEN** a release has a prior stable tag and a verified profile
- **THEN** the report distinguishes changed designs and regression candidates, shows missing matches, and lists covered and total statements by package
#### Scenario: Incomplete history
- **WHEN** history or coverage is unavailable
- **THEN** the affected comparison or metric is unavailable without weakening case validation

### Requirement: Trace release case outcomes
Release checks SHALL distinguish supporting selectors from executable cases and require attributable passes for designated core tests and new automated declarations in instrumented suites.
#### Scenario: Evidence is missing
- **WHEN** a required test has no attributable passing result
- **THEN** release verification fails and identifies the affected source entry

#### Scenario: Darwin-only Go tests
- **WHEN** a Go test is declared in a Darwin-only test file
- **THEN** the native Mac suite must register it before device checks start, and its receipt requires one passing event for the exact package and test name

### Requirement: Preserve runner and device boundaries
Release reports SHALL distinguish exact instance results from contextual evidence and keep Android emulator outcomes separate from device-only tests.
#### Scenario: Partial evidence
- **WHEN** a generated instance is ambiguous or a device receipt does not match its job
- **THEN** the report withholds the corresponding pass and shows the missing evidence

### Requirement: Verify the hosted Apple toolchain
Native CI and release jobs SHALL use the standard ARM64 xcode-27 image, verify Xcode 27.3 build 27C47 before building and preserve all product architecture checks. Capacity retries SHALL stay on the same qualified image.

#### Scenario: A runner selects a different toolchain
- **WHEN** the selected Xcode version or build differs
- **THEN** preflight fails before compilation or signing

### Requirement: Auditable regression checks
CI SHALL check proposed changes for known regressions using trusted history and deterministic checks. Evaluation SHALL distinguish repeated historical edits from independently verified behavioral coverage and retain missed cases in its denominator.

#### Scenario: A known unsafe change returns
- **WHEN** a proposed edit restores a previously repaired code pattern
- **THEN** report the affected location and the prior fix, with an actionable diagnostic

#### Scenario: Invalid history
- **WHEN** required history cannot be read
- **THEN** fail the guard rather than reporting an empty successful scan

### Requirement: Historical test registration review
Release acceptance SHALL show how historical test registrations relate to actual runner outcomes, source declarations, and checks outside the release matrix. It SHALL keep the frozen inventory boundary and exclude unconfirmed results from passing counts.

#### Scenario: A declaration changes or shares evidence
- **WHEN** a name changes, multiple registrations refer to one declaration or only parent evidence exists
- **THEN** show the relationship or unresolved reason without manufacturing another passing test

#### Scenario: Additional executed suites
- **WHEN** CI executes supplemental checks
- **THEN** identify each result and validate its source and producing attempt before reporting it

### Requirement: Store capture script isolation
The planner SHALL retain policy, documentation and mobile validation for isolated edits of the two Store screenshot tests. Native build and Android jobs MAY be omitted only with verified Metro exclusion and modified-file status. Maintainers SHALL be able to verify one device against a validated release simulator build.

#### Scenario: Only the iPad capture changes
- **WHEN** the iPad Store test is modified alongside its test records
- **THEN** CI selects mobile checks and explains the iPad verification option

#### Scenario: Product or shared changes
- **WHEN** a capture changes alongside a driver, dependency, runtime source or unknown file
- **THEN** the normal combined plan applies and forced full runs retain every gate

#### Scenario: Targeted verification
- **WHEN** a maintainer selects phone or iPad verification
- **THEN** a matching existing build is required, both languages and appearances are freshly captured and no partial Store render or reusable checkpoint is produced

### Requirement: Release test execution timing
Release acceptance SHALL summarize main CI elapsed time, cumulative measured execution, scheduling intervals, retries and slow measured work separately from delivery. Offline HTML, Markdown and JSON SHALL distinguish missing evidence from zero and preserve access to original attempts without publishing runner identity or logs.

#### Scenario: Parallel jobs and a partial rerun
- **WHEN** a successful main run contains overlapping jobs, a failed attempt and a carried success
- **THEN** elapsed time spans the run once, aggregate job time counts each execution once and reviewers can inspect the longest measured steps and their source attempts.

#### Scenario: Partial or missing measurements
- **WHEN** a job never received a runner, was skipped or has invalid timestamps
- **THEN** the report does not attribute unobserved time to execution or infer why an allocation failed, marks partial measurements and keeps the test verdict unchanged.

#### Scenario: Parallel test groups and local handoff
- **WHEN** reviewers open a report with concurrent jobs, retries or a measured handoff
- **THEN** the common UTC axis shows each job's wait, start, finish and execution time, and exposes steps and measured simulator phases. Local execution is recorded separately only with matching source and explicit timing. Supplementary runs never change CI status or turn a wait into a local handoff.

### Requirement: Regression and test maintenance review
Each iteration SHALL choose the lowest reliable layer for a regression and explicitly review existing checks for retention, consolidation, replacement or removal. Native UI automation SHALL focus on behavior that depends on the real UI. Manual observations SHALL remain separate from automated success.

#### Scenario: A pull request declares a fix
- **WHEN** a fix is reviewed
- **THEN** a new reviewed case maps to the changed regression test, and the reviewer identifies the defect, lower-layer coverage and any device-only check.

#### Scenario: Independent smoke and full iOS acceptance
- **WHEN** CI selects iPhone smoke for a pull request
- **THEN** the smoke checks require no photo seeding, and a smoke result cannot satisfy full main acceptance including the native photo journey.

### Requirement: Signed local Android comparisons remain advisory
The project SHALL allow an operator to run one assigned Android shard on a local emulator and independently compare signed evidence with hosted coverage for the same trusted main push. Only the existing hosted results SHALL satisfy required checks.

#### Scenario: The local run finishes first
- **WHEN** the controller verifies the source, attempt, shared package and emulator and assigns a fresh challenge before execution
- **THEN** the controller signs complete local coverage and keeps it pending until the same hosted shard succeeds
- **AND** comparison records both architectures and exact case agreement without uploading device details

#### Scenario: Invalid or repeated evidence
- **WHEN** a source, run, assignment, artifact, signature, device or case differs, the challenge expired or was consumed, or an assertion failed
- **THEN** no match is issued and no hosted failure is replaced

#### Scenario: Unsupported source
- **WHEN** the requested run comes from a pull request, another repository, a different workflow or a mismatched checkout
- **THEN** the controller refuses to execute the journey

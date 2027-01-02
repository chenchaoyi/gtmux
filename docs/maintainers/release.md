# Release and installation checklist

- Release: use `make release-push TAG=vX.Y.Z` (resume with `make release-watch TAG=vX.Y.Z`, see docs/release-process.md) to push an annotated tag `vX.Y.Z` whose message contains contiguous, non-empty `user:` and `user-zh:` What's New blocks (verify locally before tagging with `python3 scripts/macos_release_source.py --check-notes <file>`; `release.yml` fails closed without both blocks or passing `main` push CI) → goreleaser ships the CLI tarballs and a macOS
  job runs `macapp/build.sh` to ship `Gtmux-<v>-macos.zip`. CI builds the app
  but **can't see the menu bar** — smoke-test on real macOS before trusting a tag.
- **Signing & notarization:** outside CI, `build.sh` auto-detects a local
  `"Developer ID Application: …"` keychain identity (preferring the team of an
  installed `Gtmux.app`) for a STABLE signature (hardened runtime; TCC grants persist
  across updates). Pass `GTMUX_SIGN_ID="Developer ID Application: …"` to pin one, or
  `GTMUX_ALLOW_ADHOC=1` / `GTMUX_SIGN_ID=-` for an explicit ad-hoc build (CI builds
  without `GTMUX_SIGN_ID` remain ad-hoc; ad-hoc apps are Gatekeeper-blocked on other
  Macs → needs `xattr -dr com.apple.quarantine`). Set `GTMUX_NOTARY_KEY`/`_ID`/
  `_ISSUER` (App Store Connect API key) OR `GTMUX_NOTARY_PROFILE` (keychain) to
  **notarize + staple** — then it opens on any Mac with no quarantine dance. **CI
  does this automatically when the release secrets are set** (`release.yml` app job
  imports the cert into a throwaway keychain): `MACOS_CERT_P12` (base64 .p12),
  `MACOS_CERT_PASSWORD`, `MACOS_NOTARY_KEY_P8` (base64 .p8), `MACOS_NOTARY_KEY_ID`,
  `MACOS_NOTARY_ISSUER` (the signing identity is auto-derived from the cert). **This
  is the primary path** — a **tag push with the secrets missing FAILS the app job**
  (it won't silently ship ad-hoc or drop the app). `make app-release` from a Mac is a
  manual fallback only. One-time setup: `docs/release-signing.md`.
- **Mac App Store is NOT a viable target as built:** the app shells out to
  `gtmux`/`tmux`/`osascript` and reads `~/.local/share/gtmux`, `~/.tmux/…` etc.,
  none of which survive the App Sandbox MAS mandates (and there's no entitlement
  for "drive tmux / control arbitrary terminals"). Ship **Developer ID + notarized
  direct distribution**; MAS would require a sandbox-compatible rearchitect.
- Workflow: branch → PR → CI green → squash-merge → tag. Don't commit to `main`.
- **Public task commits:** run `python3 mobileapp/scripts/release-preflight.py --identity-only` before publishing; use the project public or a GitHub no-reply author/committer for the operation. Never silently change shared/global Git identity or claim a ref deletion erases already-published metadata.
- **Release preparation:** use `mobileapp/scripts/set-version.sh --version X.Y.Z` to stamp a future version without creating a temporary tag. Before the first release PR, run `python3 mobileapp/scripts/release-preflight.py --version X.Y.Z --platform ios --platform android` for the platforms actually selected (`--platform none` for CLI/Mac only). Android notes stay independent. See `docs/release-process.md` and its Chinese twin for retrieval and timing.
- **Release scope check:** before preparing a release, list the changes requested in
  the current conversation and their PR/merge status. Include every authorized change
  in that release; do not silently narrow the scope to the current branch or leave a
  requested UI change in an open PR. Merge and verify those changes before tagging or
  building the deliverable. CLI/Mac-only releases MUST skip phone rebuilding when
  iOS inputs are unchanged; version stamps alone are not a mobile change. Use
  `mobileapp/scripts/delivery-scope.py` before hosted or local release-test delivery;
  see `mobileapp/DISTRIBUTION.md` for the baseline and explicit-preview boundary.
  When mobile UI changes are included, build and deliver the
  signed phone package from the final release commit; a CLI/Mac tag alone is incomplete.
  Report the mobile package's version, build and installation/publication status
  separately from the CLI/Mac release, and disclose any actual blocker.
- **Phone test delivery:** when an authorized release includes a phone test package,
  **try direct wireless installation first** on the intended, previously paired
  network device (`idevice_id -n`, installer `-n -u <one-UDID>`), then read back the
  installed version. If discovery/connection fails, publish the registered-device
  Ad Hoc IPA through the independent ccy.dev uploader and deliver a scoped Safari
  installation link; do not repeatedly ask the user to choose or wait for USB.
  An explicit Safari-flow test goes straight to publication. Reuse the same validated
  IPA. Prefer the opt-in `ios-test-delivery.yml` hosted build/publication once its
  protected environment has been reviewed and a real run verified. A new Mac then
  only triggers Actions and privately retrieves the encrypted result; no signing or
  publisher credential transfer is needed. This public repository never exposes raw
  IPAs, profiles, installer URLs or private logs as artifacts. The workflow stays
  disabled until explicit credential/environment setup; ordinary PR/fork checks need
  no release secrets. Until enabled, use the local fallback and existing private
  publisher configuration. On another machine, preflight
  before archiving: `mobileapp/scripts/test-publisher.py check` supports local/CI
  settings, XDG defaults and an explicit configuration path. Git/HQ does not transport
  credentials; use only an existing verified SSH or authorized secret channel for
  one-time import, never assume the original Mac's paths or connectivity. The adapter
  delegates to a locally selected ccy.dev uploader and keeps stdout/stderr private.
  Local readiness is not proof of remote authorization or Apple signing.
  Routine uploads need no ccy.dev
  code change, PR or redeployment, and no new bucket/credential per release.
  App Store/TestFlight stays a separate flow. Store preparation uses `docs/appstore/preparation.md`
  and its Chinese twin: pre-upload package verification, resumable hosted assets,
  independent ASC readback and a user-only final Submit step.
  `docs/appstore/accessibility.md` / `.zh.md`: EVERY Store submission needs a private
  candidate package/version/build-bound review, separate iPhone/iPad evidence and
  current PUBLISHED declaration readback. `asc-preparation.rb status|assets` requires
  it; unchanged answers still need review. Do not infer VoiceOver support from labels
  or CI. New claims wait for the exact live build; retain an owner/follow-up and run
  `asc-accessibility.rb live-status` after manual ASC publication. The optional URL
  can stay empty; public CI only tests synthetic data, never publishes declarations.
  See `mobileapp/DISTRIBUTION.md` and its Chinese twin for signing, publication, retry,
  disk-space and acceptance requirements. A package published or a link downloaded
  is not a phone installation; a user-confirmed installation is not proof of retained
  pairing, APNs, Live Activity, iPad layout or VoiceOver. Record each result separately.
- **Every release tag MUST carry a `user:` block in its tag message** — the lines
  `gtmux update` prints after installing and `gtmux whatsnew` lists. Write them for the
  USER (what moved that they'd notice), not as commit subjects; goreleaser copies the tag
  body into the release, and the CLI reads it back **from the GitHub RELEASE body, not the
  local tag** — so a botched line can be repaired with `gh release edit <tag> --notes-file
  <path>` (run it INSIDE the repo; from anywhere else it fails with "not a git repository")
  without rewriting the tag. **Keep every bullet on ONE line**: the reader renders the block
  line-by-line, so a wrapped bullet ships as two bullets, the second one starting mid-sentence
  (v0.53.0 did exactly that). **Both `user:` and `user-zh:` blocks are required** (`release.yml`
  and `python3 scripts/macos_release_source.py --check-notes` fail closed if either block is
  missing or empty): the CLI serves the block matching the reader's language (`GTMUX_LANG`)
  and falls back to the other on historical single-block tags. Blocks may appear in
  either order; each ends at a blank line, a `#` heading, or the other block's marker.

  ```
  git tag -a v0.40.0 -m "v0.40.0 — <one-line dev summary>

  user:
  - spawn --title now names the session
  - restore returns you to the window you were on

  user-zh:
  - spawn --title 现在会命名会话
  - restore 会把你带回原来的窗口
  "
  ```
**Recovery maintenance:** changes to test-delivery signing, upload credentials, workflow inputs
or expiry dates must update both `mobileapp/DISTRIBUTION` language versions and the
operator's private recovery guide, manifest, reminders and encrypted backup. Verify
recovery by decrypting and comparing files; keep the outer decryption key separately.
An exported reminder is not a scheduled reminder, and a local backup is not offsite.

## Deploy — where each artifact ships (DON'T FORGET)

Six artifacts, **four different delivery paths**. A code change isn't "shipped"
until the right one runs:

| Artifact | Ships via | Command / notes |
|---|---|---|
| **CLI** (`gtmux`) | git tag `vX.Y.Z` → `release.yml` (goreleaser) | tarballs + Homebrew. Users get it with `gtmux update` / curl `install.sh`. |
| **macOS app** (`Gtmux.app`) | git tag → `release.yml`'s **app job** signs+notarizes+uploads+casks it in CI (the primary path, once the 5 signing secrets are set — see Signing below; a tag with the secrets missing now **fails the job** rather than shipping ad-hoc). `make app-release` from a Mac is a **manual fallback** (confirmed runner shortage only). | `Gtmux-<v>-macos.zip` + Homebrew cask → `/Applications` by default (unless Homebrew’s app directory is overridden); the install script uses `~/Applications`. |
| **Mobile app** (`com.gtmux.app`) | **NOT a git tag** — separately signed development build or Ad Hoc archive. Release test delivery: `mobileapp/DISTRIBUTION.md` → reachable paired phone over the network first → otherwise the existing ccy.dev uploader and Safari link; routine uploads require no ccy.dev PR/deployment. The command below is the development-build path. `set-version.sh` ARCHIVES the store notes under the stamped version in `mobileapp/release-notes/` (only when they changed — most stamps cross a CLI-only version) and regenerates `src/releaseNotes.ts` from that archive, which is what the in-app What's New popup renders (it must show EVERY version a user skipped, so the per-release-overwritten store metadata cannot be the source). Edit the store notes, then re-run it; `check-design.sh` regenerates and diffs, so drift is a red build. **Run that gate AFTER the stamp, never before** — before it, the old version is compared against its own notes and passes, so a release whose app CHANGED but whose notes did not sails through locally and fails in CI (v1.0.3 did exactly this). The check fires on the app's source hash, not on your judgement of whether the change was big enough to mention. | `cd mobileapp && bash scripts/set-version.sh` then (pods: `bundle install && cd ios && bundle exec pod install` — Ruby from `mobileapp/.ruby-version` via rbenv, never a global `pod`; a new Xcode also needs `xcodebuild -downloadPlatform iOS` once, see TROUBLESHOOTING "Setting up a Mac to build the phone app") `xcodebuild -workspace ios/GtmuxMobile.xcworkspace -scheme GtmuxMobile -configuration Release -destination 'generic/platform=iOS' -derivedDataPath ios/build/dd DEVELOPMENT_TEAM=2337SY8FRT CODE_SIGN_STYLE=Automatic MARKETING_VERSION=<v> APS_ENVIRONMENT=development -allowProvisioningUpdates build` → `ideviceinstaller -n -u "${TEST_DEVICE_UDID:?select the paired network test device}" install <app>` (libimobiledevice, `brew install ideviceinstaller`; it goes through the installation service, which needs NO developer disk image and works on a LOCKED phone). **Build for `generic/platform=iOS`, NOT for the device's udid**: a udid destination makes xcodebuild wait for the device to become *ready*, which mounts the developer disk image, which fails on a LOCKED phone (`kAMDMobileImageMounterDeviceLocked`) — 2026-09-03 that cost a build and a wrong instruction to go unlock the phone. **`xcrun devicectl device install app` is NOT locked-safe either**: it mounts the DDI on demand, so it only works while the image is already mounted (`devicectl device info details` → `ddiServicesAvailable: true`); after an iOS update or reboot it is not, and 2026-09-15 the same wrong instruction went out a second time. Compiling and signing never need the device attached; installing never needs it unlocked — if a tool asks, change the tool, not the commander. Embeds the `GtmuxWidget` + `GtmuxNotificationService` app-extension targets (wired by the `ios/add_*.rb` xcodeproj scripts). **`APS_ENVIRONMENT` controls the aps-environment entitlement AND the reported push env: a dev device build MUST pass `=development` (→ sandbox APNs, matching the dev signing); an Ad Hoc distribution or App Store/TestFlight archive uses `production` (Ad Hoc export also needs a distribution profile). The app reads it back (LiveActivityModule `apnsEnv` constant from `Info.plist APNS_ENV`) and reports it at push-register so ONE relay routes per token.** |
| **Push relay** (`gtmux-relay.ccy.dev`) | **the LIVE relay is the Cloudflare Worker `relay-worker/` (TS)** — NOT the Go `relay/` (that's the self-host reference impl) | `cd relay-worker && npx wrangler deploy` (wrangler is OAuth-logged-in). **Per-token APNs env:** each push intent carries `env` (`sandbox`/`production`) that the device reported at register (via serve's `DeviceToken.Env`/`PushIntent.Env`), so ONE relay serves dev + App Store; `APNS_ENV` is only the fallback for env-less (old) tokens. (The Go reference also honors per-token env; its global value is the fallback.) **Keep `relay-worker/src/index.ts` and `relay/apns.go` in sync on payload SHAPE, and REDEPLOY the Worker** — editing only the Go one changes nothing live. |
| **Tunnel provisioner** (`api.gtmux.ccy.dev`) | Cloudflare Worker `tunnel-worker/` | `cd tunnel-worker && npx wrangler deploy`. See `docs/design/remote-access-tunnel.md`. |
| **User docs + guides on the site** (`ccy.dev/projects/gtmux/…`) | the ccy.dev repo's sync script, run **after each release**: it pulls this repo's user docs and `docs/guides/` (with `img/`) **as of the latest release tag** | run the sync in the ccy.dev repo, then deploy the site. For a documentation-only update, compare the published docs with the last tag, sync the reviewed, immutable main commit, and run the site sync check. Keep unreleased features out. The guide URLs stay `/projects/gtmux/guides/<slug>`. |

Corp-network caveat: `api.cloudflare.com` is intermittently TLS-reset from the
office — wrangler calls may need a retry (see `docs/design/remote-access-tunnel.md`).

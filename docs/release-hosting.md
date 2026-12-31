# Official downloads and release hosting

[中文](release-hosting.zh.md)

## User paths

The website entry points and download service are active. Activation requires complete file readback from both download origins and deployment of both websites before advertising the short commands. Availability and the selected stable version can change; signed metadata remains the release identity.

The short installer is `https://ccy.dev/gtmux/install`, with `https://ccy.pub/gtmux/install` as the other entry. These are static copies of `bootstrap.sh`. They require Bash and OpenSSL/LibreSSL, verify signed metadata using the embedded public key, pin a version, verify the installer’s SHA256 and size, then run that installer. An older/unmirrored explicit pin may use the verified current installer while keeping its requested GitHub artifact version. Fetching the initial bootstrap still trusts the selected website’s HTTPS and deployed code.

The default native updater and installer prefer `downloads.ccy.dev`, then `downloads.ccy.pub`. They use a signed `gtmux/stable.json` index and immutable `gtmux/vX.Y.Z/manifest.json` metadata. Four CLI archives, the notarized Mac app, CLI checksums and the installer are the only permitted files. Metadata records the exact binary source and the installer source separately, which allows an existing release to gain a reviewed installer without rebuilding or relabelling its binaries.

Native updater changes apply to builds containing this implementation. Existing binaries keep their original update channel until upgraded; mirroring a release does not change its executable bytes.

RSA-3072/SHA256 authenticates the original payload bytes; signed SHA256 and byte counts cover every artifact, including the Mac ZIP. A malformed signature stops the operation. Ordinary HTTP/network unavailability can try another official origin and the existing GitHub channel. Once metadata is verified, any fallback bytes must match it. Official mirror requests do not follow redirects. The native updater never executes a remote script. Explicit repository/mirror overrides retain their previous channel behavior; the short bootstrap always authenticates the official channel.

Direct download links use `https://downloads.ccy.dev/gtmux/latest/macos.zip` or `latest/darwin-arm64.tar.gz` (also `darwin-amd64`, `linux-arm64`, `linux-amd64`). These resolve to immutable version paths. GitHub Releases retain the complete official archives and checksums. Homebrew continues to use its existing GitHub casks.

## Mirror retention

R2 keeps the newest 20 complete versions through stable. For older binaries use [GitHub Releases](https://github.com/chenchaoyi/gtmux/releases). Versioned mirror links can return 404 after eviction. Signed manifests, checksums and installers stay available. The installer and updater can fall back to GitHub with the signed digest and size.

A separate scheduled Worker checks the signed stable pointer every 15 minutes, including after a manual recovery. It verifies the 20 retained manifests and file sizes before retiring at most one older version per run. Each archive needs a matching R2 checksum and a matching asset on a published GitHub release. A missing digest, a changed pointer or an incomplete inventory prevents deletion. Review failed invocations, persistent pending counts and the 12-page scan limit in Workers logs.

Public CI runs `npm --prefix download-worker test`. Keep production authority at Cloudflare. Copy `download-worker/retention.example.toml` outside Git, set the entry path to the reviewed `download-worker/retention.mjs` and bind only the public release bucket. Deploy with `wrangler deploy --config <private-config>` in audit mode first. Check the scheduled result, then explicitly set `RETENTION_MODE` to `apply` and redeploy. Keep HTTP routes and previews off. Keep account credentials out of GitHub workflows. To pause, return to audit mode. To restore a package, match the GitHub bytes against the retained signed manifest and publish only that missing file through the authenticated publisher.

## Build and publication

GitHub Actions still builds the cgo-free CLI and signs, notarizes and staples the universal Mac app. Only when both exact-source jobs succeed may `release.yml` publish the same bytes. The publisher rechecks GitHub API asset size/digests and the CLI checksum list, signs canonical metadata, uploads immutable objects, verifies both public download routes, then promotes stable last. Missing assets, bad digests, failed signing/jobs, changed version objects, downgrade or concurrent stable changes stop publication. No partial release becomes the stable pointer.

`release-mirror.yml` is a main-only manual backfill of an existing stable tag; it checks the original release jobs and records the current reviewed installer source. It does not build binaries, rewrite tags or replace GitHub artifacts. Recovery may supply an exact `installer_source` commit whose `install.sh` bytes must equal the current reviewed checkout; this preserves an already signed immutable manifest without relabelling its installer. Different bytes or an invalid commit stop. A failed post-promotion readback must be reported as uncertain delivery, not rolled back by overwriting the immutable release. Diagnose the recorded source and restore the service before retrying. Per-file progress identifies the bounded step; public readback checks a 120-second elapsed-time budget between body reads, with a 15-second socket timeout. For hosted recovery, run the main-only mirror workflow with its original version and frozen `installer_source`, then verify its full result before activating links.

The isolated Pages advanced-mode service reads a dedicated R2 bucket, supports GET/HEAD, ETags and single byte ranges, and exposes no listing, CORS, cookies or phone/private package paths. Its authenticated publisher accepts only the fixed release filenames. Default Pages hostnames cannot serve public downloads. Publication uses a separate bearer secret; the release job does not receive the Cloudflare account API credential. The example config contains no account identifiers or credentials.

## Operator setup and boundaries

1. Create a dedicated R2 Standard bucket and a Pages project; bind it as `RELEASES`. Use `download-worker/wrangler.example.toml` as an operator-private configuration. Keep the private phone distribution bucket separate.
2. Set the exact download host allowlist and the separate publication hostname. Associate each custom domain with Pages before configuring its subdomain CNAME. An external DNS provider can CNAME a subdomain without migrating its root zone. Preserve the existing website region/auth rules and deny public downloads through the default Pages hostname.
3. Retain the release private key in private storage/recovery material. Install it as GitHub secret `GTMUX_RELEASE_SIGNING_KEY`; install an independent publication bearer as both Pages secret `PUBLISH_TOKEN` and GitHub secret `GTMUX_RELEASE_PUBLISH_TOKEN`. The public verification key alone belongs in Git. Public-key changes require rebuilding consumers and updating the reviewed static bootstrap; do not silently rotate to an unrecognized key.
4. Run `make ci-test`, `python3 scripts/sync-release-feed.py --check`, `npm --prefix download-worker test` and `npm --prefix download-worker run build`, then deploy the exact reviewed source. Do not publish credentials, private recovery files or operator config as CI artifacts. Public scripts, examples, workflow secret names, manifests and public keys are appropriate repository content.
5. Keep `/.well-known/acme-challenge/*` excluded from the HTTPS-only Pages worker so Pages can complete HTTP domain validation and renewal. All download and publication paths remain behind the worker; do not add challenge files or credentials to static assets. See [Pages custom-domain validation](https://developers.cloudflare.com/pages/platform/known-issues/#custom-domains).
6. Before advertising the short URLs, verify DNS/TLS, actual signed metadata, full artifact hashes on both origins, short-bootstrap bytes, unauthorized publisher denial, default-host denial and browser download links. Code/CI success alone proves none of those endpoints are live.

Current publication is bounded to 90 MiB per file to stay below the default Cloudflare request upload cap; oversized files fail before stable promotion. Native consumers also impose a 256 MiB maximum. R2 egress is free under the published pricing, but storage/operations and Pages Functions requests have separate quotas shared with other account usage. Budget using measured file sizes and real traffic; a free allowance is not verified account headroom. This service uses Functions for R2 reads, so it is not an unlimited static-assets request claim.

The phone app stays on App Store/TestFlight/private signed delivery. Its Store/support/privacy URLs are website links and do not become binary download or publisher links. A hosting-only change is not a reason to rebuild the phone or modify a pending Store submission. Website installation/download text must match the deployed routes; generated documentation keeps its own exact source provenance.

References: [Pages custom domains](https://developers.cloudflare.com/pages/configuration/custom-domains/), [R2 pricing](https://developers.cloudflare.com/r2/pricing/), [Functions pricing](https://developers.cloudflare.com/pages/functions/pricing/), [platform limits](https://developers.cloudflare.com/workers/platform/limits/).

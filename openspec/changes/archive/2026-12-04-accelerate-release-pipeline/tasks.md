# Tasks: Accelerate Release Pipeline

- [x] Seal test design plan in `docs/test/designs/accelerate-release-pipeline.json` (`ARP-001`, `ARP-002`, `ARP-003`) before modifying tests
- [x] Implement P0 immutable release-metadata-only verification in `scripts/ci.py` and unit tests in `scripts/ci_test.py`
- [x] Implement P1 verified fast Go release gate in `scripts/macos_release_source.py`, `scripts/macos_release_source_test.py`, and `.github/workflows/release.yml`
- [x] Implement P2 lockfile-keyed read-only dependency caching and capped multi-core `xcodebuild` in `.github/workflows/ios-test-delivery.yml`, `.github/workflows/ci.yml`, and workflow contract tests
- [x] Update bilingual `docs/release-process.{md,zh.md}` and `docs/ci.{md,zh.md}`
- [x] Validate and archive `accelerate-release-pipeline` OpenSpec change, refresh test catalogue, pass `make ci-test publisher-test`, `actionlint`, and `./scripts/check-design.sh`

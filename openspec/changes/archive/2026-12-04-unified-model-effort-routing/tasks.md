## 1. Specification & Test Design

- [x] 1.1 Validate `unified-model-effort-routing` OpenSpec artifacts with `--strict`
- [x] 1.2 Seal and commit `docs/test/designs/unified-model-effort-routing.json` before creating or modifying test files

## 2. Core Routing, Spawn, and HQ Gear-Shift Implementation

- [x] 2.1 Implement `internal/routing` with per-agent capability table, safe command/argv builders, built-in zero-config presets (`cruise`/`fast`/`standard`/`deep`), `config.json` overrides, and quota-aware fallback resolution
- [x] 2.2 Wire `internal/driver` headless args and `internal/hq/dreamexec.go` to reuse `internal/routing` effort/model builders
- [x] 2.3 Add `gtmux route` (`presets`, `resolve`) subcommand and extend `gtmux spawn` and `oneshot-run` with `--preset` and `--effort`, recording `preset` and `effort` in `dispatch.Task` and JSON output
- [x] 2.4 Extend `gtmux hq` (`--preset`/`--model`/`--effort`, cruise gear persistence) and `gtmux hq --rotate` (`--preset`/`--model`/`--effort`/`--temporary`/`--reset-default`/`--reason`) with durable `BoxEmpty`-guarded process-level relaunch rotation and auto-revert state

## 3. Playbook, Bilingual Docs, Tests, and Verification

- [x] 3.1 Update HQ EN/ZH playbooks (`dispatch.md`, `startup.md`, `maintenance.md`), bump `hqPlaybookVersion`, and update `playbookFingerprints`
- [x] 3.2 Add paired design docs (`docs/design/model-effort-routing.{md,zh.md}`) and update user manuals (`docs/cli.{md,zh.md}`, `docs/guides/hq-supervisor.{md,zh.md}`) and `AGENTS.md` command list
- [x] 3.3 Implement unit/integration tests mapped in `docs/test/implementations.json`, refresh test catalogue, archive OpenSpec change, and verify `make check` and `./scripts/check-design.sh`

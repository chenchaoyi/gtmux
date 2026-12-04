# Change: Unified Model and Reasoning-Effort Routing (`unified-model-effort-routing`)

## Why

Model and reasoning-effort control in gtmux is currently fragmented across four separate launch paths:

1. `gtmux spawn` and `gtmux spawn --oneshot` accept `--agent` and `--model`, but have no `--effort` or named preset support, forcing callers to either burn default high reasoning budgets on routine work or hand-craft per-CLI flags.
2. `gtmux hq` locks the supervisor to a bare launch string (`.gtmux-hq-agent`), and `gtmux hq --rotate` only resets conversation context (`/new`, `/clear`). HQ cannot stay on a balanced primary-model cruise gear for routine triage and shift up (or offload a deep `--oneshot` packet) for heavy decisions.
3. Per-agent CLI dialects (`claude --effort`, `codex -c model_reasoning_effort=...`, `agy --effort`, `kimi --agent`, `dsh` client-managed models) are duplicated across `spawn.go`, `oneshot.go`, `hqagent.go`, and `dreamexec.go` instead of sharing one validated layer.
4. Users should never have to author a JSON config file before getting sensible behavior: built-in presets must work out of the box without hardcoding brittle model version strings, while still allowing optional power-user overrides (candidate fallback chains, provider profiles, extra flags such as Codex `service_tier="fast"`).

## What Changes

- **Unified execution profile & routing package (`internal/routing`)**:
  - Single source of truth for per-agent CLI capabilities and argument encoding (`model`, `effort`, `provider_profile`, `extra_args`), shared by `spawn`, `oneshot`, `hq`, `hq --rotate`, and `knowledge dream`.
  - Zero-config built-in presets (`cruise`, `fast`, `standard`, `deep`) anchored on each installed CLI's own primary model plus effort tier (`low`/`medium`/`high`) and live `gtmux limits` quota awareness, with optional user overrides and custom named presets under `config.json` -> `"routing"`.
- **Transparent routing CLI (`gtmux route`)**:
  - `gtmux route presets [--json]` inspects effective built-in and custom presets.
  - `gtmux route resolve [--preset <name>] [--agent <key>] [--model <m>] [--effort <e>] [--for hq|spawn] [--json]` resolves the exact launch recipe, quota reason, and any fallback step-down deterministically without launching anything.
- **Unified `gtmux spawn` flags and ledger metadata**:
  - Add `--preset <name>` and `--effort <level>` to `gtmux spawn` (working for both interactive panes and `--oneshot` headless runs), recording resolved `preset` and `effort` in `dispatch.Task` and `--json` output.
- **HQ cruise gear & safe process-level gear shift (`gtmux hq`)**:
  - Add `--preset`, `--model`, and `--effort` to `gtmux hq` (remembering the supervisor's default cruise gear).
  - Extend `gtmux hq --rotate` with `--preset`, `--model`, `--effort`, `--temporary`, `--reset-default`, and `--reason`: context-only rotations keep the fast `/new`/`/clear` path, while gear-changing rotations execute a durable, `BoxEmpty`-guarded exit-and-relaunch handoff in the resident `serve` loop and auto-revert `--temporary` overrides on the next routine rotation.
- **Playbook, design docs, and user manuals**:
  - Update bilingual HQ playbooks (`internal/hq/playbook/{en,zh}/`) with cruise-vs-deep guidance, `--oneshot --preset deep` offloading, and cascade escalation on stalled lower-tier workers.
  - Ship paired English and Chinese design documentation (`docs/design/model-effort-routing.{md,zh.md}`) and update user manuals (`docs/cli.{md,zh.md}`, `docs/guides/hq-supervisor.{md,zh.md}`).

## Surfaces

- **Terminal / CLI**: Adds `gtmux route` (`presets`, `resolve`), adds `--preset` and `--effort` to `gtmux spawn` (including `--oneshot`), adds `--preset`/`--model`/`--effort` to `gtmux hq`, and adds gear-shift flags (`--preset`, `--model`, `--effort`, `--temporary`, `--reset-default`, `--reason`) to `gtmux hq --rotate`. Remote `gtmux attach` is unchanged.
- **macOS menu-bar app**: Consumes existing CLI/JSON contracts; already renders observed `model` and `effort` from `agentprofile` without requiring Swift UI changes in this change.
- **Phone**: Already displays observed `model` and `effort` participant facts via `agentprofile`; no breaking mobile API or layout changes required here.
- **iPad**: Shares the same participant profile rendering as Phone; no breaking changes required here.
- **Web**: Already renders observed `model` and `effort` participant facts from `agentprofile`; no Web UI contract changes required here.

# model-effort-routing Specification

## Purpose

Define unified model, reasoning-effort, and named-preset routing across gtmux dispatch and supervisor lifecycles, including zero-config presets, quota-aware fallback, CLI dialect translation, and transparent inspection commands.

## Requirements

### Requirement: Unified per-agent launch capability and dialect translation

`internal/routing` SHALL translate `{agent, model, effort, provider_profile, extra_args}` into each agent CLI's native interactive and headless flags. Explicit unsupported or invalid `--effort` values SHALL return a clear error rather than silently dropping flags or emitting broken commands.

#### Scenario: Claude, Codex, and Antigravity effort flags translate accurately

- **WHEN** `routing` builds launch arguments for `claude`, `codex`, and `agy` with `effort: "high"`
- **THEN** `claude` receives `--effort high`, `codex` receives a compatible high-effort flag or isolated profile, and `agy` receives `--effort high`

#### Scenario: Explicit unsupported or invalid effort is rejected

- **WHEN** a caller explicitly requests `--effort high` for `kimi` or `--effort bogus` for `claude`
- **THEN** resolution fails with an actionable error naming the agent and its supported values

#### Scenario: Native effort without mutating user defaults
- **WHEN** Codex advertises an effort option or layered file profiles
- **THEN** the launcher SHALL prefer the supported invocation for that mode and preserve explicit user profiles, never overwriting configuration

### Requirement: Zero-config named presets with optional overrides and quota fallback

Built-in presets (`cruise`, `fast`, `standard`, `deep`) SHALL work without `config.json` edits or hardcoded model version IDs. Users MAY override presets or define custom named presets with ordered candidate chains and extra flags under `config.json`'s `routing` section. When a candidate's `limits` window is tight or exhausted, resolution SHALL prefer a healthy installed candidate or step down to `fallbackEffort` unless `--effort` was explicitly forced.

#### Scenario: Zero-config preset resolves on installed agents without config.json

- **WHEN** `config.json` contains no `routing` block and a caller resolves preset `deep` for `codex`
- **THEN** it selects `codex` with its default model and `effort: "high"` without requiring manual preset setup

#### Scenario: Tight subscription quota triggers candidate fallback or effort step-down

- **WHEN** a preset's primary candidate is at or above the quota warn threshold in `limits.Report`
- **THEN** resolution selects the next installed candidate with healthy quota, or steps down to `fallbackEffort` when the agent is pinned or all candidates are tight, and explains why in the resolution result

### Requirement: Transparent routing inspection CLI (`gtmux route`)

The system SHALL provide `gtmux route presets [--json]` and `gtmux route resolve [--preset <name>] [--agent <key>] [--model <m>] [--effort <e>] [--for hq|spawn] [--json]` to inspect effective presets, resolved launch commands, quota inputs, and fallback reasons without launching any process.

#### Scenario: Inspecting a preset resolution in JSON mode

- **WHEN** a caller runs `gtmux route resolve --preset standard --agent claude --json`
- **THEN** stdout emits structured JSON containing the resolved profile, launch command, quota state, fallback flag, and reason

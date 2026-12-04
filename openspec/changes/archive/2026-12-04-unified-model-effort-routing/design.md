# Design: Unified Model and Reasoning-Effort Routing

## 1. Architecture & Package Placement

`internal/routing` is a new leaf-level package positioned beside `internal/limits` and `internal/agents`:

- Allowed imports: standard library + leaf packages (`internal/agents`, `internal/agentclient`, `internal/limits`, `internal/usercfg`, `internal/i18n`, `internal/state`).
- Forbidden imports: `internal/app`, `internal/hq`, `internal/radar`, `internal/dispatchbridge`, `internal/knowledge`, `internal/mine`.
- Consumers:
  - `internal/driver` (extends `HeadlessSpec.Args` or adds effort/extra-args builder for `claude` and `codex` `--oneshot`),
  - `internal/app` (`gtmux route`, `gtmux spawn`, `gtmux oneshot-run`),
  - `internal/hq` (`gtmux hq`, `hqagent.go`, `rotate_pending.go`, `dreamexec.go`).

## 2. Execution Profile & Agent Capabilities

```go
type Profile struct {
    Agent           string   `json:"agent,omitempty"`
    Model           string   `json:"model,omitempty"`
    Effort          string   `json:"effort,omitempty"`
    ProviderProfile string   `json:"provider_profile,omitempty"`
    ExtraArgs       []string `json:"extra_args,omitempty"`
}
```

Per-agent CLI capability table (authoritative for both interactive launch strings and headless argv slices):

| Agent | Model Flag | Effort Flag & Allowed Values | Provider Profile Flag |
|---|---|---|---|
| `claude` | `--model <m>` | `--effort <low\|medium\|high\|max>` | unsupported |
| `codex` | `-m <m>` | `-c model_reasoning_effort="<minimal\|low\|medium\|high\|xhigh>"` | `-p <name>` |
| `agy` | `--model <m>` | `--effort <low\|medium\|high\|xhigh\|max>` | unsupported |
| `kimi` | `--model <m>` | unsupported | `--agent <name>` |
| `opencode` | `--model <m>` | unsupported | unsupported |
| `dsh` | unsupported (client-selected) | unsupported | unsupported |

Validation rules:
- Explicit `--effort` on an unsupported agent or with an invalid value returns an explicit error.
- Built-in preset default effort on an agent without a CLI effort flag (e.g., `kimi`, `opencode`, `dsh`) is cleanly omitted with a recorded `Notes` explanation so zero-config defaults never break non-effort CLIs.
- Interactive launch commands shell-quote arguments safely and avoid duplicating flags already present in an explicit user command string.

## 3. Zero-Config Presets & Quota-Aware Resolution

Built-in presets work with zero `config.json` entries and avoid hardcoding fragile model version strings:

- `cruise`: HQ routine patrol & triage — keeps the primary HQ agent & model with `effort: medium` (steps down to `low` when that agent's quota is tight).
- `fast`: lightweight lookups, docs, quick checks — `effort: low`.
- `standard`: everyday feature implementation, bug fixes, tests — `effort: medium` (steps down to `low` under quota pressure).
- `deep`: architecture, hard debugging, cross-repo arbitration, independent verification — `effort: high` (steps down to `medium` under quota pressure).

Optional `config.json` customization (`"routing"`):
- `quotaWarnPct` (default `85`): window `pct_used` threshold (in addition to `limits.TierWarn` / `limits.TierFull`) treated as tight quota.
- `hq`: default supervisor gear (`preset`, `agent`, `model`, `effort`, `provider_profile`, `extra_args`).
- `presets.<name>`: custom or overridden preset with `description`, `effort`, `fallbackEffort`, and ordered `candidates: []Profile`.

Resolution algorithm (`Resolve(req, env)` — pure and testable with injected `lookPath` and `limits.Report`):
1. Look up preset (built-in merged with user config); reject unknown preset names.
2. Determine candidate list:
   - Explicit `--agent` (or HQ's resolved agent when `For == "hq"`) constrains the agent unless overridden.
   - Configured `candidates` are evaluated in priority order: skip uninstalled binaries, prefer candidates with healthy quota (`!TierFull && !tight`), fall back to the least-saturated installed candidate if all are tight.
   - Zero-config fallback (no configured candidates and no explicit agent): evaluate installed agents in default order (`claude`, `codex`, `agy`, `kimi`, `opencode`), picking the first installed agent with healthy quota; if all are tight, pick the least-saturated installed agent.
3. Apply effort & step-down:
   - Explicit `--effort` overrides preset effort and is never silently downgraded.
   - Preset effort steps down to `fallbackEffort` when the chosen agent is under quota pressure (`tight` or `TierFull`) and records `QuotaFallback: true` + human-readable `Reason`.
4. Overlay explicit `--model`, `--effort`, `--provider-profile`, and `extra_args`, then validate against the chosen agent's `Capabilities`.

## 4. HQ Cruise Gear & Safe Process-Level Rotation

- Default HQ gear persists at `~/.config/gtmux/hq/.gtmux-hq-gear.json` (while `.gtmux-hq-agent` remains backwards-compatible for older tooling).
- Runtime temporary override state persists at `state.WorkflowPath("hqwake", "hq-gear-state.json")` (`active`, `default`, `temporary`, `reason`, `updated_at`).
- `gtmux hq --rotate` behavior:
  - **Context-only** (no gear flags and `temporary == false`): keeps existing `/new` or `/clear` rotation unchanged.
  - **Auto-revert** (no gear flags while `temporary == true`) or **`--reset-default`**: queues a `Mode: "relaunch"` rotation back to the stored default cruise gear (`Temporary: false`).
  - **Gear shift** (`--preset` / `--model` / `--effort` specified): resolves the target profile against the live HQ agent (or target agent), builds the target launch command via `routing.ApplyLaunchCommand(hqLaunchOptions(...), target)`, and queues a durable `rotationRequest` with `Mode: "relaunch"`, `Input: exitInput(currentAgent)` (`/exit`), `TargetAgent`, `TargetCmd`, `TargetProfile`, `Temporary`, and `Reason`.
- Resident `serve` state machine for `Mode == "relaunch"`:
  1. Wait for `rotationTurnFinished` + `dispatch.BoxEmpty(io)` + matching `TargetStamp` (`#{pid}:#{session_created}:#{pane_pid}`).
  2. Persist `SentAt`, send `/exit` + Enter, persist `SubmittedAtNS`.
  3. On subsequent ticks (`RelaunchedAt == 0`), poll the pane's foreground command until it returns to an interactive shell (`isShellCommand`) with the same `TargetStamp`.
  4. Persist `RelaunchedAt` before launching, then invoke the declared pane launcher (`hq.go`) with `agentenv.Launch(r.TargetCmd)`.
  5. Wait for the new agent session (`sid != r.Retiring` on `r.TargetAgent`), deliver the guarded handoff briefing once ready, record `AuditRotateConfirmed` with gear metadata, commit `hq-gear-state.json`, and remove `rotate-pending.json`.
  6. Never retry `/exit` or relaunch automatically after a write; timeouts settle as failed with clear diagnostics.

## 5. Documentation & Playbook Parity

- Design docs (EN + ZH): `docs/design/model-effort-routing.md` and `docs/design/model-effort-routing.zh.md`.
- User manuals (EN + ZH): `docs/cli.md` / `docs/cli.zh.md` (`gtmux route`, `spawn --preset/--effort`, `hq` & `hq --rotate` gear flags, `config.json` `routing` section) and `docs/guides/hq-supervisor.md` / `docs/guides/hq-supervisor.zh.md` (how HQ picks gears, zero-config presets, temporary gear shifts, cascade escalation).
- HQ playbooks (EN + ZH): bump `hqPlaybookVersion` (74 → 75) and update `playbookFingerprints` after updating `dispatch.md`, `startup.md`, and `maintenance.md`.
- Command registry: add `route` to `AGENTS.md`'s command list and `gtmux --help`.

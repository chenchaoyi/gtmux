# Unified Model & Reasoning-Effort Routing (`internal/routing`)

**English** · [中文](model-effort-routing.zh.md)

This document describes the architecture and design rationale behind gtmux's unified model, reasoning-effort, and named-preset routing system across `gtmux route`, `gtmux spawn` (interactive and `--oneshot`), `gtmux hq` (cruise launch and process-level gear-shift rotation), and `gtmux knowledge dream`.

---

## 1. Design Principles & Why Not an HTTP Proxy Router

Industry LLM routers fall into two broad categories: stateless HTTP proxy gateways (such as API-key interceptors that rewrite every turn on the wire) and stateful agent orchestrators. gtmux deliberately chooses **task-, phase-, and session-gear routing over native subscription CLIs**:

1. **No MITM proxy wrapper**: gtmux drives native coding CLIs (`claude`, `codex`, `agy`, `kimi`, `opencode`, `dsh`) in real tmux panes. Users retain native authentication, toolchains, and instant interactive takeover.
2. **Preserve Prompt Cache**: Swapping models mid-session on every request invalidates prefix caches and increases both latency and token burn. Routing at the task/phase/gear boundary keeps long-context caches warm.
3. **Two-dimensional control (`Model × Effort`)**: Modern reasoning models waste significant time and quota "overthinking" routine lookups and triage. Running a primary model at `low`/`medium` effort frequently outperforms running a weaker model at `high` effort—preserving instruction fidelity while cutting latency and cost.
4. **HQ as stateful Chief-of-Staff router**: HQ already holds the situation board, project scope, knowledge cards, live quota windows (`gtmux limits`), and deterministic software-engineering verifiers (compiler, typecheck, unit tests, CI). No external ML classifier is needed to guess difficulty blindly from a bare prompt string.

---

## 2. Two-Layer Abstraction: Zero-Config Presets + Orthogonal Overrides

A rigid 1D ordinal level (`L1`/`L2`/`L3`) cannot capture orthogonal provider controls (for example Codex `-p <profile>` and `-c service_tier="fast"`, Claude `--fallback-model`, or Kimi `--agent <profile>`). At the same time, forcing users to author a JSON config before getting sensible behavior makes routing unusable in practice.

gtmux resolves this tension with two decoupled layers:

### Layer 1: Zero-Config Built-in Named Presets (Declarative Recipes)

Four built-in presets work out of the box with **zero `config.json` edits** and **no hardcoded brittle model version IDs** (omitting `model` inherits each installed CLI's own primary model):

| Built-in Preset | Intended Workload | Default Effort | Tight-Quota Step-Down |
|---|---|---|---|
| `cruise` | HQ routine patrol, triage, and board upkeep | `medium` | `low` |
| `fast` | Quick lookups, docs, lightweight checks, mechanical edits | `low` | — |
| `standard` | Everyday feature implementation, bug fixes, tests | `medium` | `low` |
| `deep` | Architecture design, hard debugging, cross-repo arbitration, verification | `high` | `medium` |

Power users (or HQ acting on user preference) can optionally override any built-in preset or define custom named presets under `config.json` → `"routing"`, specifying ordered candidate chains (`candidates: []Profile`), `provider_profile`, and `extra_args`.

### Layer 2: Orthogonal Atomic Overrides

Any preset can be overridden per invocation with `--agent`, `--model`, or `--effort` (for example `gtmux spawn --preset standard --effort high` or `gtmux hq --rotate --effort high --temporary`). Explicit flags always win and explicit `--effort` is never silently downgraded.

---

## 3. Single Source of Truth: Per-Agent Capability & Dialect Table

`internal/routing` is a leaf package (importing only registry, limits, and config leaves; never importing `app`, `hq`, `radar`, `dispatchbridge`, `knowledge`, or `mine`). It is shared by `gtmux route`, `gtmux spawn`, `gtmux oneshot-run`, `internal/driver`, `gtmux hq`, and `internal/hq/dreamexec.go`.

| Agent | Model Flag | Effort Flag & Allowed Values | Provider Profile Flag | Clean Exit Command |
|---|---|---|---|---|
| `claude` | `--model <m>` | `--effort <low\|medium\|high\|max>` | unsupported | `/exit` |
| `codex` | `-m <m>` | `--effort <level>` / `--profile gtmux-effort-<level>` | `-p <name>` | `/exit` |
| `agy` | `--model <m>` | `--effort <low\|medium\|high\|xhigh\|max>` | unsupported | `/exit` |
| `kimi` | `--model <m>` | unsupported | `--agent <name>` | `/exit` |
| `opencode` | `--model <m>` | unsupported | unsupported | — |
| `dsh` | unsupported (chosen in `dst`) | unsupported | unsupported | — |

Codex interactive and `exec` capabilities are probed separately. Prefer `--effort` when available. Interactive clients supporting layered profiles can use an effort-only `$CODEX_HOME/gtmux-effort-<level>.config.toml` created at launch. Previews do not write files. Existing files, explicit arguments and user-selected profiles are preserved. Older clients, explicit profiles, collisions and unwritable directories can require the legacy `-c` fallback and its deprecation warning.

Validation rules:
- Explicit unsupported or invalid `--effort` fails immediately with exit `2` before creating any tmux session or git worktree.
- Built-in preset default effort on a non-effort CLI (such as `kimi` or `opencode`) is cleanly omitted with an explicit explanatory note in the resolution output so zero-config presets never break those CLIs.
- Interactive launch commands shell-quote arguments safely (`ShellQuote`) and never duplicate flags already explicitly present in a custom agent command.

---

## 4. Quota-Aware Candidate Fallback & Effort Step-Down

`routing.Resolve` inspects the cached `limits.Report` (ignoring stale windows) against `routing.quotaWarnPct` (default `85`) and `limits.TierWarn` / `limits.TierFull`:

1. **Candidate chain fallback**: When no `--agent` pins the target, installed candidates are scanned in priority order. The first installed candidate with `healthy` or `unknown` quota wins. If all installed candidates are `tight` or `exhausted`, the least-saturated candidate is chosen.
2. **Effort step-down**: If the selected agent is `tight` or `exhausted`, the request came from a preset with `fallbackEffort`, and `--effort` was not explicitly forced, effort steps down automatically (`high → medium`, `medium → low`) and sets `quota_fallback: true` with a human-readable `reason`.
3. **Deterministic inspection**: `gtmux route resolve [--preset ...] [--agent ...] [--model ...] [--effort ...] [--for spawn|hq] [--json]` runs the exact same resolver without starting any process.

---

## 5. HQ Dual-Mode Self-Adjustment & Process-Level Gear-Shift Rotation

HQ operates on two complementary mechanisms so routine patrol stays light and fast without sacrificing peak reasoning depth:

1. **Cruise default + `--oneshot` offload**:
   - Fresh `gtmux hq` launches default to `cruise` (HQ's primary model at balanced `medium` effort, stepping down to `low` under tight quota).
   - For isolated heavy analysis, design review, or verification, HQ prefers `gtmux spawn --oneshot --preset deep` so deep reasoning executes cleanly outside HQ's long-lived context window.
2. **Safe process-level gear-shift rotation (`gtmux hq --rotate`)**:
   - Plain `gtmux hq --rotate` without gear changes keeps the existing fast in-session reset (`/new` or `/clear`).
   - Adding `--preset`, `--model`, or `--effort` queues a durable `mode: "relaunch"` rotation request rather than blindly pasting interactive `/model` TUI menus (which can hang an unattended pane).
   - Resident `serve` advances the relaunch strictly through the existing safety gates:
     1. Confirm active turn finished, `TargetStamp` (`#{pid}:#{session_created}:#{pane_pid}`) matches, and `dispatch.BoxEmpty` confirms no user draft is present.
     2. Persist `SentAt`, submit `/exit` + Enter once.
     3. Wait for the pane's foreground command to return to an interactive shell (`isShellCommand`) with the same `TargetStamp`.
     4. Persist `RelaunchedAt` *before* sending the resolved replacement command (crash-safe single-launch guarantee).
     5. Deliver the guarded startup handoff briefing once ready, confirm a new successor session ID, commit `hq-gear-state.json`, and remove `rotate-pending.json`.
   - **Temporary auto-revert**: Passing `--temporary` elevates HQ for a heavy phase while preserving its default cruise gear. The next routine `gtmux hq --rotate` automatically relaunches back to the default cruise gear (or operators/HQ can invoke `gtmux hq --rotate --reset-default` explicitly).

---

## 6. Cascade Escalation & Observability

- **Cascade Escalation**: HQ playbooks instruct HQ to monitor deterministic verification signals (build, lint, test, CI). If a `fast` or `standard` worker stalls on repeated identical failures or hits an architectural dead end, HQ packages the verified diff and failure evidence and escalates to a `deep` worker or isolated verifier instead of letting a lower tier burn quota in loops.
- **Closed-loop observability**: `dispatch.Task` and `gtmux spawn --json` record requested `preset`, `model`, and `effort`; `internal/agentprofile` independently reads back the actually observed `model` and `effort` from each agent's session logs across Terminal, Menu Bar, Phone, iPad, and Web surfaces.

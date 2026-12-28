## MODIFIED Requirements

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

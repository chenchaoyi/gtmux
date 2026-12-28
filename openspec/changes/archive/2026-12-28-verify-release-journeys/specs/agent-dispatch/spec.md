## MODIFIED Requirements

### Requirement: Preset and reasoning-effort dispatch flags on `gtmux spawn`

`gtmux spawn` SHALL accept `--preset <name>` and `--effort <level>` for interactive panes and `--oneshot` runs, resolving them via `internal/routing` with explicit flags overriding preset defaults. `dispatch.Task` and `--json` output SHALL record resolved `preset`, `model`, and `effort`, while bare `gtmux spawn` preserves its prior default behavior.

#### Scenario: Interactive and oneshot spawn pass resolved effort flags

- **WHEN** `gtmux spawn --preset deep --agent codex` or `gtmux spawn --oneshot --agent claude --effort high` runs
- **THEN** the launched agent receives the translated effort flags (a compatible high-effort flag or isolated profile for Codex, `--effort high` for Claude) and the ledger records `preset` and `effort`

#### Scenario: Unsupported explicit effort refuses before creating a tmux session

- **WHEN** `gtmux spawn --agent dsh --effort high <goal>` or `gtmux spawn --agent kimi --effort high <goal>` runs
- **THEN** `spawn` exits non-zero with a clear capability error before creating any tmux session or worktree

#### Scenario: Native effort without mutating user defaults
- **WHEN** Codex advertises an effort option or layered file profiles
- **THEN** the launcher SHALL prefer the supported invocation for that mode and preserve explicit user profiles, never overwriting configuration

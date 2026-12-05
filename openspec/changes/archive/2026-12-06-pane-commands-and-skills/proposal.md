## Why

Typing `/exit` (or `/clear`, `/new`, `/compact`) from Mobile or Web — in either Chat or Terminal view — currently routes through `POST /api/send` as an ordinary conversation prompt (Codex native RPC, `dsh` `/gtmux-send` followup, or bracketed paste), so the agent treats `/exit` as chat text instead of executing a command. At the same time, remote users lack a touch-friendly way to discover and invoke each agent's slash commands and project/user skills (`SKILL.md`) without memorizing per-agent syntax (`/` vs `$`).

## What Changes

- Add `internal/panecommands` to discover per-pane commands (built-in controls, interactive TUI commands, and custom command files) and `SKILL.md` skills scoped to the pane's agent and working directory, preserving language-agnostic slugs and standard frontmatter (`name`, `description`, `argument-hint`, `disable-model-invocation`).
- Add `GET /api/pane/commands?id=%N` and `POST /api/command` (plus an optional `mode` field on `POST /api/send`) with strict owner/guest share-scope gating, routing explicit commands and bare control slash commands (`/exit`, `/clear`, `/new`, `/compact`) via TUI keystroke passthrough (bypassing native prompt wrappers and bracketed paste) and composing multi-skill invocations in each agent's native syntax (`$skill` for Codex, `/skill` otherwise).
- Add a unified Commands & Skills palette (`/` button and `/` or `$` composer triggers) with confirmation for destructive commands (`/exit`) and removable multi-skill chips above the composer in both Web and Mobile/iPad apps, plus `mode: "terminal"` when submitting from Live/Terminal view.

## Surfaces

- **Terminal / CLI**: `gtmux serve` exposes `GET /api/pane/commands` and `POST /api/command` and handles `POST /api/send` `mode` cleanly; direct CLI commands (`gtmux send`, `gtmux attach`) keep existing behavior.
- **macOS menu-bar app**: Read-only radar consumer; unaffected by remote composer palette changes.
- **Phone (iOS/Android)**: Adds `/` Commands & Skills picker sheet, confirmation prompt for `/exit`, removable multi-skill chips above the composer, and `mode: "terminal"` for Live terminal submissions.
- **iPad**: Shares the Mobile composer and Commands & Skills sheet cleanly across regular and compact layouts.
- **Web**: Adds `/` Commands & Skills popover/sheet, confirmation dialog for `/exit`, removable multi-skill chips above the composer, and `mode: "terminal"` in Terminal mode.

## Context

Remote clients (Mobile, iPad, Web) currently send all composer text through `POST /api/send`, which routes agent panes through `dispatch.PasteAndSubmitResult` (Codex native turn submission, `dsh` `/gtmux-send` followup, or `tmux.Paste` bracketed paste). That guarantees reliable multi-line prompts, but breaks interactive TUI slash commands such as `/exit`, `/clear`, `/new`, and `/compact`.

## Goals / Non-Goals

- **Goals**:
  - Separate explicit command/skill execution from ordinary conversation prompts across HTTP contract, server routing, Web, and Mobile/iPad.
  - Ensure bare control slash commands (`/exit`, `/clear`, `/new`, `/compact`) and Terminal-mode slash commands execute as real TUI commands instead of being sent as LLM chat messages.
  - Provide per-pane discovery of built-in controls, custom commands, and `SKILL.md` skills with language-agnostic slugs, localized descriptions, and argument hints.
  - Let users attach one or more skill chips to a message and automatically format the invocation for the target agent (`$slug` for Codex, `/slug` for Claude/agy/Cursor/Kimi/OpenCode).
- **Non-Goals**:
  - Replacing `gtmux attach` full interactive PTY emulation for multi-screen TUI editors.
  - Modifying agent CLI binaries or installing new hooks.

## Decisions

1. **Dedicated discovery & execution routes (`GET /api/pane/commands`, `POST /api/command`) + backward-compatible `POST /api/send` `mode`**:
   - Follows OpenCode (`GET /command` + `POST /session/{id}/command`) and Codex `app-server` (`skills/list`) separation while preserving full backward compatibility for older clients.
   - `GET /api/pane/commands` classifies under `accessRoutes["/api/pane/commands"] = "terminal"` and obeys `mayReadPane`; `POST /api/command` classifies under `accessWrites["/api/command"] = "send"` and obeys `mayInputPane`.
2. **Three-tier command taxonomy**:
   - `control`: semantic actions (`clear`, `compact`, `exit`) mapped to each agent's native slash command (`/clear` vs `/new`, `/compact`, `/exit`); `exit` sets `requires_confirm: true`.
   - `tui`: interactive terminal commands (`/model`, `/status`, `/permissions`, `/plan`) flagged `interactive_tui: true`.
   - `custom` & `skills`: read-only filesystem discovery bounded by directory/entry/file-size caps, rooted in the pane's `cwd` (project-scoped, higher precedence) and `state.Home()` (user-scoped).
3. **Keystroke TUI command execution**:
   - Bypass `codexNativeSubmit`, `dsh` `/gtmux-send`, and `paste-buffer -p` bracketed paste for slash commands.
   - Guard with `dispatch.BoxEmpty` (confirming no foreign draft sits in the composer), exit tmux copy-mode, type literal keystrokes via `tmux.SendText(pane, line, false)`, pause briefly for TUI autocomplete rendering, and send `Enter` (with one bounded follow-up `Enter` only if the exact slash command remains unsubmitted in the draft box behind a completion popup).
4. **Skill composition**:
   - `ComposeSkillInvocation(agent, skills, prompt)` joins deduplicated slugs using `$slug` for `codex` and `/slug` otherwise, followed by the trimmed prompt. If a prompt is present (or multiple skills), deliver via the standard prompt path; if a single slash skill has no prompt on a `/`-prefixed TUI agent, deliver via the keystroke command path.
5. **Cross-surface UI**:
   - Both Web (`makeComposer`) and Mobile/iPad (`Composer` + `CommandPaletteSheet`) expose a `/` trigger button, automatic trigger on leading `/` (Commands tab) or `$` (Skills tab), confirmation before `requires_confirm` actions, and a removable multi-skill chip strip above the composer.

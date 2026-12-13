# Standard Agent Skill Setup (`gtmux skill setup`)

## Why
Currently gtmux distributes concise machine knowledge (`machine.md`) teaching agents how to report to HQ via `gtmux relay`, and provides a dedicated Playbook for HQ itself. However, ordinary coding agents (Claude Code, Codex, Antigravity, Kimi Code, Gemini, Cursor, opencode) working inside user projects do not receive a clean, standard `SKILL.md` teaching them how to safely inspect sibling panes (`gtmux agents`, `gtmux capture`), capture visual evidence (`gtmux screenshot`), or coordinate tasks (`gtmux relay`, `gtmux spawn`) without violating draft/authority boundaries.

Rex ships `rex skill setup` to install a first-class agent skill across major coding harnesses in one command. Offering an equivalent `gtmux skill setup` (or integrating with `gtmux install` / `gtmux doctor`) gives every supported agent safe, discoverable, version-tracked gtmux capabilities.

## What Changes
- Author a concise, safety-bounded, harness-agnostic gtmux Agent Skill (`SKILL.md`) covering read-only inspection (`agents`, `capture`, `screenshot`, `logs`), safe HQ coordination (`relay`), and explicit safety boundaries (never bypassing draft guards, never self-approving user decisions, never mutating `~/.config/gtmux/`).
- Add a CLI command (`gtmux skill setup` / `status` / `remove`, exact verb TBD) that installs and keeps the skill version-synced into detected agent skill directories (e.g. `~/.agents/skills/gtmux/`, `~/.claude/skills/gtmux/`, etc.) and reports drift in `gtmux doctor`.

## Open Design Questions
1. **Command surface**: Should this be a new top-level command `gtmux skill <setup|status|remove>`, or a sub-option under `gtmux install --skills` / `gtmux hook` to keep the top-level CLI surface compact?
2. **Capability boundary for non-HQ agents**: Should the general agent skill expose only **read + relay + screenshot** (keeping `spawn`/`send`/`reap` HQ-only or opt-in), so regular project agents never accidentally drive other panes without user consent?
3. **Overlap with `machine.md`**: How should `gtmux skill` and the existing `gtmux knowledge` / `machine.md` injection divide responsibilities so agents do not pay duplicate prompt-token overhead?

## Surfaces
- **CLI / terminal**: New CLI setup/status/remove workflow plus `gtmux doctor` drift check and `AGENTS.md` / bilingual `docs/cli.{md,zh.md}` documentation.
- **macOS menubar**: Optional status row in Diagnostics / Preferences showing installed agent skills; no new menu bar window required.
- **phone (iOS / Android)**: Not applicable (local agent skill files live on the host machine).
- **iPad**: Not applicable (same as Phone).
- **Web**: Not applicable (local host skill installation; Diagnostics view may passively reflect `gtmux doctor` output).

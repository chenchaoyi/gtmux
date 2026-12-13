# OSC 7501 Program Status Protocol Support

## Why
Today gtmux detects pane activity through per-agent hooks (Claude Code, Codex, Kimi, Gemini, Cursor, opencode, DeepSeek Harness, Antigravity) plus screen-capture heuristics. Non-agent long-running tools (builds, test suites, Terraform approvals, deploy scripts) and emerging CLI agents without dedicated gtmux hooks cannot reliably declare `working`, `blocked` (permission/question/auth), `done`, or `error` states.

Superlogical / Mitchell Hashimoto published **OSC 7501 (Program Status Protocol)** (`ESC ] 7501 ; state=...:kind=...:app=...:msg=<base64> ESC \`) as an open, terminal-agnostic protocol. Supporting OSC 7501 lets any compliant CLI tool or future coding agent plug directly into gtmux's radar, push notifications, and HQ attention stream with zero custom hook plugins.

## What Changes
- **Inbound ingestion**: Explore and implement reliable capture/bridging of OSC 7501 status sequences emitted by processes inside tmux panes (evaluating tmux passthrough / pipe-pane / lightweight wrapper / hook bridge options) into gtmux's unified radar state (`working`, `waiting`, `idle`, `error`) and event stream.
- **Outbound emission (optional)**: Allow gtmux to optionally emit OSC 7501 sequences to the outer host terminal (e.g. Ghostty / Rex / cmux) so host terminal tabs reflect live agent status natively without terminal-specific hacks.

## Open Design Questions
1. **tmux capture mechanism**: tmux strips or transforms unrecognized OSC sequences unless passthrough or a PTY wrapper / `pipe-pane` observer is used. Which low-overhead capture path works reliably across tmux 3.x without breaking scrollback, performance, or existing hooks?
2. **Precedence with native agent hooks**: When an agent has BOTH a native gtmux hook and OSC 7501 output, how should states merge so they never flap or duplicate notifications?
3. **Radar scope for non-agent CLI tools**: Should OSC 7501-reporting tools like `terraform` or `cargo test` appear alongside AI agents in Radar, or in a dedicated "Tasks / Processes" subgroup (with optional push alert rules)?

## Surfaces
- **CLI / terminal**: Core OSC 7501 parser, state bridge, and optional outbound emission to host terminals; visible in `gtmux agents` / `gtmux panes` / `gtmux events`.
- **macOS menubar**: Displays normalized status, kind (`permission`/`question`/`auth`), and decoded message from OSC 7501 sources identically to hooked agents.
- **phone (iOS / Android)**: Surfaces OSC 7501 waiting/done/error states on Radar and triggers push alerts through the existing server notification pipeline.
- **iPad**: Same Radar/Detail representation and notifications as Phone.
- **Web**: Same Radar status, badges, and live SSE updates; no Web-specific protocol parsing required.

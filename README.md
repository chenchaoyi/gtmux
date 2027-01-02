<div align="center">

<img src="docs/assets/logo.png" width="104" alt="gtmux logo" />

# gtmux

Command center for tmux sessions and coding agents, local or remote.

[![Release](https://img.shields.io/github/v/release/chenchaoyi/gtmux?color=06B6D4&label=release)](https://github.com/chenchaoyi/gtmux/releases)
[![CI](https://github.com/chenchaoyi/gtmux/actions/workflows/ci.yml/badge.svg)](https://github.com/chenchaoyi/gtmux/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/go-1.26-00ADD8?logo=go&logoColor=white)](go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

**English** · [中文](README.zh.md)

</div>

gtmux reads your existing tmux sessions and detects running coding agents without requiring a custom launcher. Check which agents are waiting, working, or idle from your terminal, macOS menu bar, browser, iPhone, iPad, or Android, then reply or attach directly.

## At a glance

| Surface | Platform | What it does |
|---|---|---|
| **CLI & server** | macOS, Linux (`amd64`/`arm64`, cgo-free) | Fleet radar (`gtmux agents`), focus jump, remote PTY (`gtmux attach`), session restore, HQ coordinator, local HTTP/SSE server |
| **Menu-bar app** | macOS 14+ | Live status popover (`⌘⌥G`), click-to-focus pane jump, desktop alerts, native widgets, screenshot annotation (`⌥⌘4`) |
| **Web workbench** | Any modern browser | Local workspace or paired remote access, multi-pane tiled board, Chat/Terminal/Trace/Diff, floating HQ Hub & knowledge editor |
| **iPhone & iPad** | iOS / iPadOS ([App Store](https://apps.apple.com/us/app/gtmux/id6791144062)) | Push notifications, Live Activity, Home/Lock Screen widgets, multi-server switcher, iPad split workspace & All-panes grid |
| **Android** | Android phone & tablet ([guide](mobileapp/ANDROID.md)) | Shared React Native client with multi-server radar, Chat/Terminal, Trace, Diff, and push alerts |

**Supported agents:** **Claude Code**, **Codex**, **Gemini CLI**, **Kimi Code**, **OpenCode**, **Antigravity (`agy`)**, and **DeepSeek Harness (`dsh`)** — 15 agents in total including Cursor CLI, Copilot CLI, and Kiro CLI (see [Connect ChatGPT and coding assistants](docs/guides/agent-integrations.md)).

<a id="getting-started" data-doc-heading="Get connected"></a><a id="quickstart" data-doc-heading="1. Download and install"></a>

## Get connected

### 1. Download and install

On macOS, install both the CLI and the menu-bar app:

```sh
curl -fsSL https://ccy.dev/gtmux/install | bash
```

In mainland China, replace the URL with `https://ccy.pub/gtmux/install` (same signed releases). The installer verifies release signatures, places `gtmux` in `~/.local/bin`, and opens the menu-bar app.

Requires [tmux](https://github.com/tmux/tmux/wiki/Getting-Started) (`brew install tmux` on macOS) and at least one installed coding agent. For Homebrew, Linux, pinned versions, or CLI-only installs, see [docs/install.md](docs/install.md).

<a id="configuration" data-doc-heading="2. Configure with doctor"></a>

### 2. Configure with doctor

```sh
gtmux doctor
```

Run `gtmux doctor --fix` to apply recommended repairs interactively. Each step explains what it changes before writing (tmux titles, session autosave, agent hooks, menu-bar app). Configured hooks take effect the next time each agent starts; running sessions are left untouched. Details: [Configure with doctor](docs/install.md#configure-with-doctor).

### 3. Connect your phone or browser

For access outside your LAN, leave a tunnel running on the host:

```sh
gtmux tunnel
```

For LAN-only access, run `gtmux serve`, then `gtmux pair` in another terminal to print a one-time pairing QR and browser link (expires in 5 minutes). On macOS, you can also enable remote access in **gtmux → ⚙︎ → Connect Devices to This Mac…**.

- **iPhone / iPad:** install [gtmux from the App Store](https://apps.apple.com/us/app/gtmux/id6791144062) and tap **Add a server → Scan pairing QR**.
- **Android:** see [mobileapp/ANDROID.md](mobileapp/ANDROID.md).
- **Browser:** open the pairing link printed by `gtmux pair`, or use **Open local workspace** from the Mac menu bar (no tunnel needed).
- **Another Mac:** Copy the pairing link on the host. On this Mac, choose **gtmux → ⚙︎ → Add Server…**, paste the link, check the address and click **Connect**.

See [docs/phone.md](docs/phone.md) for network setup, persistent services, and push troubleshooting.

<a id="main-features" data-doc-heading="Use gtmux"></a><a id="five-ways-in" data-doc-heading="Use gtmux"></a><a id="guides" data-doc-heading="Use gtmux"></a><a id="what-it-looks-like" data-doc-heading="Use gtmux"></a>

## Use gtmux

Click any screenshot to view it at full size.

<a id="the-radar" data-doc-heading="1. Monitor your fleet and jump to what is waiting"></a><a id="terminal-inspect-and-attach" data-doc-heading="1. Monitor your fleet and jump to what is waiting"></a><a id="mac-menu-bar-open-the-session-that-needs-you" data-doc-heading="1. Monitor your fleet and jump to what is waiting"></a>

### 1. Monitor your fleet and jump to what is waiting

Run each agent in its own tmux pane (for example `tmux new -s api 'claude'`), then open the live radar:

```sh
gtmux agents --watch
```

Move with `↑`/`↓` and press `Enter` to focus that pane. Red marks sessions waiting for input, cyan working, green idle, and grey unknown turn state. From the Mac menu bar (`gtmux app`, shortcut `⌘⌥G`), clicking a row or desktop notification focuses the exact pane in Ghostty 1.3+, iTerm2, or cmux (Warp is best effort). Home Screen, Lock Screen, Live Activity, and macOS [usage widgets](docs/widgets.md) track active sessions, quota, and token output.

[![gtmux agents output rendered in a terminal, with example waiting, working, idle and running sessions](docs/guides/img/terminal-agents-en.png)](docs/guides/img/terminal-agents-en.png)

<details>
<summary>Text output example</summary>

```text
gtmux agents · 7 agents · 1 waiting · 2 working · 3 idle · 1 running

‖ waiting  Claude Code  api:0.0                permission to run tests %7
⠿ working  Claude Code  hq:0.0                 api is waiting on you · rest normal %1
⠿ working  Claude Code  web:0.0                refactor auth middleware %11
✓ idle     Claude Code  app:0.0                wire up the dashboard %9
✓ idle     Codex        worker:0.0             add retry backoff %8  latest
✓ idle     Gemini       docs:0.0               draft the API reference %3
● running  Claude Code  infra:0.0              — %5

jump: gtmux focus <pane>   (e.g. gtmux focus %7)
```

</details>

[![Native Mac menu-bar panel with waiting, working and idle example sessions and the local workspace action](docs/guides/img/menubar-agents-en.png)](docs/guides/img/menubar-agents-en.png)

Guides: [Run agents, read status and restore sessions](docs/guides/watch-a-fleet.md) · [Usage widgets](docs/widgets.md).

<a id="iphone-reply-away-from-your-desk" data-doc-heading="2. Reply from anywhere and share safely"></a><a id="ipad-keep-sessions-side-by-side" data-doc-heading="2. Reply from anywhere and share safely"></a><a id="web-open-the-workspace-in-a-browser" data-doc-heading="2. Reply from anywhere and share safely"></a>

### 2. Reply from anywhere, switch hosts, and share safely

- **Mobile (iPhone, iPad, Android):** read structured conversations or raw terminal output, tap offered approval options or type a reply, and switch across multiple paired Macs or Linux hosts from one server switcher.
- **Web workbench:** open multiple panes side by side on a tiled board or switch to the All-panes grid with quick status filters (`Enter` inserts a newline; `Ctrl`/`Cmd+Enter` sends).
- **Remote terminal:** run `gtmux attach <host>` from another computer to bridge a remote tmux pane's PTY directly to your local terminal (`Ctrl-]` detaches without stopping the session).
- **Scoped sharing:** keep **Pair** for your own devices; send collaborators a revocable **Share** link scoped to specific panes (read-only or typing enabled).

<a href="docs/guides/img/watch-a-fleet-radar-en.jpg"><img src="docs/guides/img/watch-a-fleet-radar-en.jpg" width="320" alt="iPhone radar with the waiting agent first, followed by working and idle sessions" /></a>

[![iPad with the radar in the sidebar and All panes in the main area](docs/guides/img/watch-a-fleet-panes-en.jpg)](docs/guides/img/watch-a-fleet-panes-en.jpg)

[![The browser workspace with a radar sidebar and a session open on the board](docs/guides/img/web-workspace-en.png)](docs/guides/img/web-workspace-en.png)

Guides: [Phone, iPad and browser guide](docs/guides/phone-and-web.md) · [In-app previews](docs/guides/in-app-previews.md) · [Attach from any computer](docs/guides/attach-from-anywhere.md).

### 3. Inspect conversations, slash commands, Trace, diffs, and visual context

- **Chat, Terminal, and Live view:** agent panes open in Chat by default, with one-click switching to raw Terminal or an expandable tail-first Live view while work is running.
- **Inline `/` commands and skills:** type `/` in the Web or mobile composer to filter and invoke agent slash commands and local skills, with execution receipts recorded in the conversation.
- **Background tasks and subagents:** active parallel subagents and background commands surface directly below the conversation with tap-to-inspect live output.
- **Trace, Git Diff, and screenshots:** inspect ordered prompts and tool calls in **Trace**, review repository changes in **Diff**, or capture annotated screenshots (`⌥⌘4` on macOS, or `gtmux screenshot`) and send them directly to a pane.
- **Session Insights (`gtmux insights`):** incrementally index local transcripts across agents with zero model calls to surface prompt/rework ratios, active hours, tool failure loops, and dormant skills, with opt-in redacted coaching reviews across CLI, Web, macOS, and mobile.

Guides: [Screenshots for local agents](docs/guides/agent-screenshots.md) · [Browser controls and Trace](docs/guides/phone-and-web.md#browser-controls).

### 4. Keep laptops serving with the lid closed and restore after reboots

- **Server mode (`gtmux awake on`):** keeps a MacBook running with the lid closed so `gtmux serve` and tunnels stay reachable. In a local terminal it uses `sudo` (supporting macOS Touch ID when `pam_tid.so` is enabled in `/etc/pam.d/sudo_local`). Turning it off requires no password.
- **Session restore (`gtmux restore`):** recreates saved tmux sessions and layouts (including tmux 3.8 JSON) after a reboot and resumes agent conversations with process-level startup verification and structured status output.

<a id="hq-the-supervisor" data-doc-heading="5. Coordinate work with HQ and a cross-surface knowledge base"></a>

### 5. Coordinate work with HQ and a cross-surface knowledge base

When several agents run in parallel, `gtmux digest` summarizes active panes without calling an LLM, and `gtmux hq` launches a standing coordinator session on one of your installed agent CLIs:

- **Situation board and verified dispatch:** HQ maintains `notes/board.md` across context resets, dispatches tasks with delivery verification (`gtmux spawn`), and cleans up merged worktrees (`gtmux reap`).
- **Proactive habits with collision guard:** supports user preference rules (`preference`), machine-enforced quiet hours (`hqSchedule`), neglect/stuck-work sensors, and a real-time `Yield-to-Commander` check so HQ backs off whenever you are actively typing or focused in a pane.
- **Unified HQ Decisions & Calibration:** one inbox across Web, macOS, and mobile keeps blocking decisions strictly above non-blocking HQ suggestions, paired with a 30-day judgment scorecard, per-category `Auto` / `Active` / `Quiet` overrides, and missed-alert (omission) reporting.
- **Cross-surface knowledge base (KMS):** browse, search, approve, and edit Markdown entries with conflict detection and revision history from the CLI, Mac menu bar, mobile app, or Web floating HQ Hub. Corrections, `gtmux capture`, and daily model-free log mining (`gtmux knowledge mine`) feed the ledger; `gtmux knowledge consult` and `gtmux spawn --inject-kb` inject scoped non-sensitive rules before work starts.
- **Encrypted sensitive vault:** entries marked `--sensitive` (accounts, host IPs, SSH key paths) are encrypted at rest with cgo-free `age` X25519 (macOS Keychain, Linux Secret Service, or `0600` key file fallback), redacted in rendered files, excluded from shared prompts, and backed up via `gtmux knowledge vault backup`.

Guides: [Coordinate work with HQ](docs/guides/hq-supervisor.md) · [HQ knowledge base](docs/knowledge.md) · [Review knowledge entries](docs/guides/knowledge-review.md) · [Proactive HQ architecture](docs/design/PROACTIVE-HQ.md) · [Unified Decisions & Calibration](docs/design/UNIFIED-DECISIONS-AND-CALIBRATION.md).

### 6. Agent integrations

Per-agent adapters separate process detection, hooks, transcript readers, and terminal control across **Claude Code**, **Codex**, **Gemini CLI**, **Kimi Code**, **OpenCode**, **Antigravity (`agy`)**, and **DeepSeek Harness (`dsh`)**, plus additional adapters including Cursor CLI, Copilot CLI, and Kiro CLI (15 agents total). Run `gtmux doctor --fix` to wire up hooks and wrappers for whichever agents you have installed.

Local agents can run `gtmux context --json` to discover HQ and available actions. Desktop clients can use `gtmux mcp` for read-only status. [Connections and permissions](docs/design/agent-connections.md)

Guides: [Connect ChatGPT and coding assistants](docs/guides/agent-integrations.md) · [DeepSeek Harness setup](docs/guides/deepseek-harness.md).

## Security and safety boundaries

- **Local-first core:** `gtmux` is a single cgo-free Go binary; LAN access talks straight to your host with no cloud relay required.
- **Draft guard:** dispatches read color-aware composer frames first and refuse to send if unsubmitted user text is present, ignoring faint ghost suggestions.
- **Asymmetric server mode:** enabling clamshell mode requires local interactive authorization (never reachable remotely); disabling uses an unprivileged marker, and a root-owned de-escalation-only guard automatically restores sleep on revoke, stale heartbeat, or 20% battery.
- **Scoped access:** pairing codes are single-use with a 5-minute TTL; collaborator Share links are revocable and restricted to selected panes.
- **At-rest secret isolation:** `--sensitive` knowledge entries stay encrypted with `age` X25519 and decrypt only on explicit reveal (`gtmux knowledge show <id> --reveal`).

<a id="docs" data-doc-heading="Reference"></a>

## Reference

- [Install, update and uninstall](docs/install.md): Homebrew, Linux, pinned versions, and moving to a new Mac.
- [Connection troubleshooting](docs/phone.md): LAN vs. tunnel, persistent services, pairing, and push delivery.
- [CLI reference](docs/cli.md): commands, structured `--help --json`, flags, and config options.
- [HQ knowledge base](docs/knowledge.md): ledger topics, encrypted vault, backups, and `LOCAL.md` standing rules.
- [Usage widgets](docs/widgets.md): iOS and macOS quota, balance, and token widgets.
- [Android guide](mobileapp/ANDROID.md): building, installing, and testing on Android phones and tablets.
- [Troubleshooting](docs/TROUBLESHOOTING.md): known issues and recovery steps.

For contributors: [CONTRIBUTING.md](CONTRIBUTING.md), [design documents](docs/design/README.md), and the [test plan](docs/test/TEST-PLAN.md).

## License

[MIT](LICENSE) © ccy

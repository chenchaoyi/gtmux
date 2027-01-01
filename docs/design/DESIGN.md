# gtmux menu-bar app: Design Requirements

> This file is the authoritative design spec for the gtmux menu-bar app. Implementation is required to follow it;
> for visual reference see `docs/design/mockup/` (interactive prototypes) and `docs/design/mockup/preview-*.png`
> (static screenshots). Every UI change must respect the tokens, status language and interaction rules defined here.

Known implementation gaps are tracked in [the design traceability matrix](../test/DESIGN-TRACEABILITY.md); this document is not a record that every requirement has passed acceptance.

Target implementation: native macOS, NSStatusItem + NSPopover + SwiftUI (a custom popover view; no system
NSMenu). Data follows the `gtmux agents --json` contract (`internal/radar/agents.go`).
Normal polling reuses the running serve’s authenticated loopback `/api/agents` snapshot:
one producer shared with HTTP/SSE, cached for at most 1.5s / 4 MiB. A fresh running
status and saved owner token are required; redirects, invalid or oversized responses
fall back to the standalone CLI, with a 10s service retry cooldown. Explicit CLI or
native-home overrides keep their own CLI reader. The configured refresh cadence
(default 1.5s) and hidden status/notification updates are unchanged.

---

## Current shared rules (2026-11-17)

These stable IDs define the current shared contract. Topic sections below explain it;
older mockup numbers identify historical artwork and do not override these rules.
The English and Chinese versions describe the same requirements. Component evidence
and platform exceptions belong in [the surface matrix](SURFACES.md#component-verification).

| Rule | Current requirement |
| --- | --- |
| `TEXT-READ` | Normal secondary text meets 4.5:1 on its actual background. Disabled/decorative tokens are separate. Native vibrancy needs actual material acceptance; an opaque-screen calculation cannot certify wallpaper. |
| `TOUCH-44` | Phone/tablet and coarse-pointer controls have independent targets at least 44pt/px. Enlarging hit areas must not overlap a neighboring edit/remove action. Fine-pointer desktop controls may retain the documented compact size. |
| `MOTION-LOAD` | Product loading uses the fixed three-pane logo with a clockwise cyan focus, 1.8s cycle/210ms crossfade; Reduce Motion keeps the upper-right pane lit. Working-state rings use their separate 2s cycle only while visible. Idle branding stays static. Filled controls may use a contrasting foreground highlight with the same geometry. OS-owned launch/progress/gesture controls and the explicitly enabled awake indicator are bounded exceptions; never invent transfer percentages. |
| `ROLE-HQ` | HQ is a role, separate from ordinary waiting/working/idle groups at every width. Its live status remains visible but does not turn it into an ordinary session. |
| `A11Y-CONTEXT` | Settings expose label, value/state, disabled reason and action. Session rows identify session, agent, status, location/time and destination without blindly merging unrelated controls. Source semantics are not spoken-device acceptance. |
| `UPLOAD-PHASE` | Attachment feedback belongs on its thumbnail: queued, preparing, uploading, saving, complete or failed. Percentages use measured bytes only; loaded=total is saving until a valid server acknowledgement. Failure keeps the draft and explicit retry. |
| `STATE-LABEL` | Built-in English activity labels use lowercase consistently; preserve agent-authored prose and user names. Global color scheme belongs to Appearance, outside Terminal. |
| `FILE-SCOPE` | Unavailable means unavailable to the current conversation, not proof of deletion. Offer new-link recovery; retain distinct permission/network failures and exact session/home checks. Verify resolve and content with the recipient's actual scope before claiming delivery. |

## 0. Design principles

1. A glance tool: looked at dozens of times a day. Quiet, fast and scannable beats decorated.
2. Hierarchy is everything: "needs you" must ring; "idle" must be quiet enough to almost not register.
3. Never colour alone: every status = colour + shape + glyph, triple-encoded (readable colour-blind, in peripheral vision, and on a tinted menu bar).
4. Native, restrained, trustworthy: this is a developer tool. No rainbow gradients, no glowing shadows, no marketing copy.
5. Restrained motion follows `MOTION-LOAD`: visible work and loading may animate; idle branding stays static.

---

## 1. Status model (core)

Every agent has four statuses (matching the CLI, see `internal/radar/agents.go`):

| status | meaning | colour (implemented in `macapp/Sources/GtmuxBar/Theme.swift`) | shape | glyph (white, inside the badge) |
| --- | --- | --- | --- | --- |
| `waiting` | blocked on you, waiting for your input (most urgent, sorted first) | `#EF4444` red | **square** (corner radius ~3.5px) | **double bar ⏸** (pause) |
| `working` | busy, running (don't interrupt) | `#06B6D4` cyan | circle | **loading ring** (open ring, **slowly rotating**, see §10) |
| `idle` | this turn finished, your move (not urgent) | `#22C55E` green | circle | **checkmark ✓** (done) |
| `running` | alive; no confirmed working/waiting/completion signal | `#8E8E93` grey | circle | **small dot** |

- UI grouping is deliberately simpler than evidence: neutral `running` belongs to Idle, with its grey dot and original timestamps preserved. It never creates a separate standby group or claims a completed turn.
- "Most urgent status" priority: `waiting > working > idle/running`.
- This glyph language is uniform across every surface: the menu-bar status item, popover row badges, the legend and Preferences all use the same set.
- **The colour channel is reserved for status alone**; never use it to tell agent types apart (see §6).

---

## 2. The menu-bar status item (NSStatusItem), the most important surface

A 16pt glyph that must be readable in a second in peripheral vision, colour-blind, and on light / dark / tinted menu bars. **Waiting must be carried by shape and glyph; colour alone is never enough.**

### Brand grid with non-color status symbols

Keep the three-pane brand silhouette. A transparent symbol in the lower pane carries
state: pause bars for waiting, a static ring for working, a check for idle. Empty or
running-only uses the neutral grid. Whole-mark tint remains, but grayscale still carries
the symbol; count policy is unchanged. The enabled server-mode dot occupies the upper-right
pane and must not obscure the status symbol. Wallpaper/notch acceptance is separate.
This replaces the historical standalone circle/square glyph proposal.

### Three display modes (a preference, matching §8 "Status bar display")

1. `dot`: brand/status glyph only, with no count.
2. `dot + count` (default): dot/glyph + the count of the most urgent actionable status (`waiting`, else `working`, see
   `BadgeText`).
3. `hide-when-idle`: when nobody is waiting on you, the status item is hidden entirely; never intrudes.

### Rendering and adaptation

- `StatusItemGlyph` draws a non-template native image, retaining status tint. AppDelegate's count title follows system menu-bar text appearance.
- The current glyph is the brand grid plus a lower-pane status symbol; legacy Go PNG and standalone SF Symbol proposals do not replace it.
- Opaque light/dark fixtures and non-RGB geometry can be checked automatically. Actual tinted wallpaper, system material and notch space require separate device evidence; neither calculations nor the existence of a screenshot certify them.

### tint / symbol tokens

| status | SF Symbol (suggested) | tint |
| --- | --- | --- |
| waiting | `pause.fill` / custom double-bar square | `#EF4444` |
| working | `circle.dotted` / loading ring | `#06B6D4` |
| idle | `checkmark` / `sparkle` | `#22C55E` |
| calm | `circle` (hollow) | `#8E8E93` |
| count badge | template text | auto B/W |

---

## 3. Popover (NSPopover + a custom SwiftUI view)

Opened by clicking the status item or by the global hotkey.

### Dimensions (pt)

| item | value |
| --- | --- |
| popover width | **420** |
| corner radius popover / row / chip | 13 / 8 / 5 |
| row height (two-line, default) / compact | 46 / 28 |
| agent avatar | 30 |
| list max-height | 360 (scrolls past 7 rows) |
| padding / inline gap | 7 / 11 |

Material: vibrancy (frosted glass). Light and dark both supported.

### Structure (top to bottom)

1. Header: the gtmux mark (pane grid, see §15) + a "waiting only" filter toggle + a search button; the next line is
   the summary `5 agents · 1 waiting · 2 working · 2 idle` (localised, see `Summary`). In search mode the summary
   line becomes the search field.
2. Grouped list: the section order is fixed, needs you (waiting) → errored → working →
   idle (including neutral `running` agents). Each section has a small title (all caps, weight 700, +0.5 tracking) + a count;
   the waiting section title is red, the errored section amber, the rest neutral.
   - "Errored" is a section inside the four-status language (2026-08-17): the status language still has exactly four entries; errored describes
     how this turn's idle ended. It gets its own section because "finished" and "stopped on an error" ask different
     things of the reader; mixing the latter into the former leaves a session that needs a human lying in "done" under a
     green ✓ (the commander hit this in practice).
   - **Never fold errored into "needs you"**: that section means "the agent is asking you a question you can answer", and an error
     is no question; you can't answer it, you can only go fix the environment. Folding it in dilutes the iron rule
     "red = waiting on your input".
   - Same for the summary line: errored is counted separately, no longer inside idle (otherwise the summary disagrees
     with the sections below it), and appears only when non-zero. Its collapsed state is independent of idle too; collapsing
     "done" must not hide the failures with it.
   - Every form factor matches: menu bar, phone, iPad and web all use this order and these section colours (the web caught up on 2026-08-17, iPad on 2026-09-12; the inventory is in `SURFACES.md`).
3. Footer: four action buttons Overview · Live watch · Restore · New session (icon + text); a divider;
   a gear Preferences on the left, the version line `gtmux 0.1.0 · designed by ccy` on the right.

### Row model

The row starts with the agent avatar (identifies "which tool"), with a status badge (§1's colour + shape + glyph) overlaid at its bottom-right.

```
[ agent 头像 30pt + 右下角状态徽章 15pt ]  session(主) · window(次)  [latest?]
                                            task（次要、灰、省略号截断）        time   ›/⏎
```

(agent avatar 30pt + status badge 15pt bottom-right · session (primary) · window (secondary) · optional latest · task (secondary, grey, ellipsised) · time · ›/⏎)

- First line: `session` (bold primary, 13/590) + `window` (secondary, grey, 11.5) + an optional `latest` marker.
- Second line: `task` (12, grey, `nowrap` + ellipsis; `—` when empty).
- Right column: relative time (mono, tabular-nums) + a jump marker (`›`→`⏎` on hover/selection).
- Waiting rows get extra weight: a faint red background `rgba(239,68,68,0.08)` + the red section title + the red square badge (pulsed once if needed).
  Every other status stays quiet (neutral avatar, low-saturation badge).
- `latest` = the agent that finished most recently, marked with a green text pill "latest / 最近完成" (do not add another ✓;
  it would duplicate the idle badge's ✓).

### Interaction states

- hover = selection: moving the mouse onto a row moves the keyboard selection highlight there (a single highlight, command-palette style).
- Selected row: `rgba(255,255,255,0.12)` (dark) / `rgba(0,0,0,0.07)` (light), the right marker becomes `⏎`.
- Keyboard: `↑/↓` move, `⏎` jumps (`gtmux focus <target>`), `⎋` leaves search / closes.
- Clicking a selected row or `⏎` → calls `gtmux focus` (pane id for tmux; native, see §7).
- Scrolls past max-height; section titles may be sticky.
- The "waiting only" toggle filters the list down to waiting.

---

## 4. Quick switcher (global hotkey, default ⌘⌥G)

Two forms; both stay aligned with the menu-bar popover's section ordering and screen-relative sizing:

- A · popover search mode: typing inside the popover fuzzy-filters the same list (reusing every status and row style). In place, zero navigation.
- B · standalone Command Deck (the `⌘⌥G` hotkey entry): a centred, screen-relative dual-pane panel sized proportionally to the target display's `visibleFrame` and measured chrome (`ChromeHeight`, defaulting to dual-pane on displays `>= 960pt` wide with `⌘\` toggle persisted in `UserDefaults`, collapsing to single-pane on narrow screens).
  - **Menubar-aligned section order**: `HQ` → `HQ Attention` (Blocking `humanInput` matters then active `Proposals`, hidden when empty) → `Needs you` → `Errored` → `Working` → `Idle` (unread sessions float to the top with inline badges and stay above any tail collapse past 3 when total fleet exceeds 10 and query is empty) → `Watched` → `Elsewhere` → `External sessions` → `Quick actions`.
  - **Live right-hand preview**: renders zero-LLM digest context (`Goal`, `Last`, `Ask`, branch, context %, memory/CPU, `in_mode`) from cached loopback `GET /api/digest`, hosts `WaitingReplyView` (`1–9` direct replies) without shifting the left list, renders structured HQ matter/proposal details, and provides `⌘R` inline quick-reply to tmux panes without leaving the current app.
  - **Keyboard-first triage**: smart initial focus lands on the highest-priority actionable entry (`Waiting` → `HQ Blocking` → `Errored` → `Needs review` → `HQ Proposal` → `Working` → `HQ`); `Tab`/`⇧Tab` and `!`/`?`/`>` prefixes slice views; `⌥↑↓` jumps sections; `⌘1–9` jumps directly; `⌘U`/`⌘⇧U` toggles or clears `Needs review`; `⌘Y`/`⌘D` approves or dismisses HQ Proposals; `⌘L` switches to the previously visited session (MRU).

Fuzzy-matched fields: `session / project / window / task / agent / pane / HQ matters & proposals`, including Chinese Pinyin initials and full pinyin (e.g. `rc` matches `日常更新`).

---

## 5. Empty state & first run

### Empty state

The empty panel offers a concise explanation and a primary New session row. It
says “No agent sessions” and explains that the user can create or restore a session
and start an agent in its terminal. The row says what it opens: a tmux terminal.
The existing restore row remains available when a saved working set exists.

Manual instructions are collapsed under “Start from a terminal”. Expanding reveals
two steps: create tmux with the agent-neutral `tmux new -s work` command (Copy with
brief confirmation), then launch the chosen agent, with both Codex and Claude
examples and the supported-agent list. Default content must not imply Claude-only
support or bury the primary action under instructions. No repeated app mark; use
the existing row typography, semantic colours and native disclosure. Both languages
and appearances must fit the normal popover width.

### First run (Automation permission)

`focus` uses AppleScript to switch the terminal to the right tab/pane, which needs a one-time macOS "Automation" permission. Use a friendly
explanation card; the system dialog alone, thrown straight at the user, is the wrong first contact.

Copy requirement: plain and matter-of-fact, no marketing voice (nothing like "see who's waiting at a glance" or "one click to jump"). Example:

> **跳转需要「自动化」权限**
> 点击某个 agent 时，gtmux 用 AppleScript 把它所在的终端标签页和 tmux pane 切到最前。这需要一次
> 「自动化」授权，只切换窗口、不读取终端内容。
>
> 1. 点「允许并继续」，会弹出 macOS 系统对话框
> 2. 在「"gtmux" 想要控制 "Ghostty"」中点「好」
> 3. 随时可在 系统设置 › 隐私与安全性 › 自动化 撤销
>
> *不授权也能用：`agents`、`overview` 照常工作，只是不能点击跳转。*

(Jumping needs the "Automation" permission. When you click an agent, gtmux uses AppleScript to bring its terminal tab and tmux pane to the front; that needs a one-time Automation grant, which only switches windows and never reads terminal contents. 1. Click "Allow and continue"; the macOS dialog appears. 2. In "gtmux wants to control Ghostty", click OK. 3. Revoke any time under System Settings › Privacy & Security › Automation. Works without it too: `agents` and `overview` keep working, you just can't click to jump.)

---

## 6. Agent identity (tell them apart, but don't colour them)

- The row avatar defaults to a neutral monogram (`C` / `Cx` / `G` / `A` / `oc` / `Cr` / `Cu` / `Am`), monochrome and neutral,
  never competing with the status colour.
- No brand colours for agents (purple/orange would fight the status colours and dilute waiting's red).
- **Real logos are third-party trademarks and are not drawn in the design.** The system leaves a hook: add an
  `icon` field to the agent profile (`~/.config/gtmux/agents.json`, see `agentProfile` in `internal/radar/agents.go`), and the app
  loads the official icon at runtime under each vendor's brand rules (the repo hook already has precedent, caching the Claude icon).
- Built-in identity marks share the avatar frame. The official DeepSeek whale fills its source canvas; the Mac icon reader adds 10% white inset on each edge so it has comparable visual weight to Codex and Claude. The source mark, avatar size, status badge and custom icon layout stay unchanged.
- A Preferences toggle "show agent name": when on, the second line is prefixed with a dim agent name (`Codex · task…`).

---

## 7. tmux and native terminals (generalising the data model)

gtmux supports agents inside tmux and also agents running directly in a native terminal (no tmux).

| source | primary id | secondary id | jump target |
| --- | --- | --- | --- |
| `tmux` | `session` | `window` | `gtmux focus <pane_id>` (`%N`) |
| `native` | saved Codex `task` when available; otherwise `project` or `terminal` | `terminal` (Ghostty / iTerm2 / Warp / Terminal…) | none; eligible idle sessions offer Move to tmux separately |

- A native-terminal agent has no tmux session/window/pane. Its primary label uses the saved
  Codex conversation title when one exists, then falls back to `project` or `terminal`;
  the secondary label gives the terminal, plus a small `native` marker. Other agents
  use the fallback until they have a verified title source.
- The `agents --json` contract gains these fields this round: `source: "tmux" | "native"`, `project`, `terminal`,
  `tab` (the native tab title) (tmux entries may omit project/terminal/tab; native entries may omit session/window/pane/loc).
- A native row is sense-only: no pane exists for focus or input. Move to tmux is a
  separate action for an eligible idle session, not a jump to its terminal tab.

---

### Desktop conversation follow

Verified `client:chatgpt_desktop` rows occupy a separate, subdued **Desktop apps**
section after native terminal rows. Their native ownership does not make them HQ,
even when their cwd is the HQ directory. The default **HQ off** badge excludes
them from managed counts, urgency, notifications and HQ digest. Followed desktop rows
stay in the section with **HQ following**; enrolled rows count toward managed attention.

Clicking the desktop row opens its [read-only conversation](desktop-conversation.md).
The settings icon or context-menu Follow settings opens **Follow settings**: a 420pt utility
window, 230pt high when off/loading and 380pt when on. Conversation identity and
**ChatGPT desktop · This Mac** appear once. One **HQ follow** switch controls observation;
only when on does a grouped **Notifications and knowledge** section show independent
**Conversation notifications** and **Save to knowledge base** switches, each with one
short explanation. Both start off. Controls appear only after a successful initial read;
read failure offers Reload instead of editable defaults. Turning follow off clears both
optional grants, and turning it back on does not restore them. A retention note appears
only when stopping saved follow. Details scroll while Cancel and Save remain in the footer.
Draft changes show **Unsaved changes**; **Saved** appears only after a receipt. The CTA is **Enable follow**, **Save** or
**Stop following** according to the draft. A successful CLI receipt updates the badge;
failed/conflicting saves preserve the draft and offer reload. Saving blocks duplicate
writes and closing the window. The core owns all permissions and revisions; no app-side
agent detection. Existing avatar and semantic palette apply.

CLI, API, HQ boundaries and learning times: [desktop follow design](desktop-follow.md).

### External group visibility

Both **External sessions** and **Elsewhere** have independent, persisted Show/Hide
header buttons, with a chevron and count retained when folded. Their rows leave the
flat list when folded; other groups and per-conversation follow choices are unaffected.
Completed/idle Codex or DSH observations without a recorded process ID or explicit HQ follow
stay outside the live overview; the core retains their records/history, and fresh
working/waiting activity can surface them again. This is absence of live evidence,
not a claim that a frontend closed. DSH's saved catalog only seeds explicitly
HQ-followed history; unfinished saved turns alone use neutral status rather than
claiming current work or a wait. See [agent integrations](../guides/agent-integrations.md#which-external-conversations-remain-visible).

### Historical native launch host

A valid optional `launch_host` displays the harness and observed host (for example,
`Codex · sample-client`). An unconfirmed native client without host evidence displays
`Codex · External session`. Conversation details show the host observation time and
retain “Current input client unconfirmed”; the host never changes action permissions.
All detection belongs to the Go core, with no consumer-side ancestry lookup. See
[agent integrations](../guides/agent-integrations.md#where-an-external-conversation-was-launched)
for extraction and privacy limits. The observation can be old; it is not current ownership.

## 8. Preferences window

General loads the CLI inventory when Manage integrations opens. Start with an empty selection. List the exact changes for confirmation, call out remote disconnection and verify the resulting inventory.

Settings and management labels follow [interface language](interface-language.md).

The standard macOS settings grid (labels right-aligned, controls left-aligned). Fields:

- Language: `跟随系统` (follow system, default) / `English` / `中文`. Reads `GTMUX_LANG`; once locked it is written to preferences and overrides.
  Switching takes effect immediately: status item, popover and notifications all follow.
- Refresh interval: slider, default 1.5s.
- Launch at login: toggle.
- Status bar display: `点+数字` / `仅圆点` / `空闲时隐藏` (dot + number / dot only / hide when idle; the three modes of §2).
- Global hotkey: recordable (default ⌘⌥G).
- Notifications: a desktop-notification row with its explanation, followed by compact system permission and test controls within the same group. Terminal-tab markers have a separate group. Input waits request sound with normal priority; successful turn-end alerts are silent and respect Focus. See [desktop notifications](desktop-notifications.md).

### Incomplete updates

The updater preserves CLI and app outcomes separately. Exit 3 from the CLI means
**Update incomplete**, with retry and the component receipt retained even when notes
follow it. A cached fallback without a newer candidate is inconclusive, not proof
that the latest release is installed.


Lookup tries the anonymous release API, then GitHub's documented latest-release
redirect, then the potentially delayed cached index. The redirect reader accepts
only a stable tag in this repository on `https://github.com`; it does not follow
redirects or read page HTML. No GitHub login or token is required. Failed-check
help text explains that the latest release could not be confirmed. Download and
checksum trust rules remain unchanged.

### What's new after an upgrade

The menu-bar app follows the phone's release-note interaction: a compact, resizable
reading window opens once on the first menu opening after an upgrade, with the newest version expanded
and older versions folded. System typography, neutral chrome, wrapping selectable
prose, a scrollable body and a plain dismissal action keep it a reading surface.
The title and footer stay small, and each release version appears only once.
The window fits the measured, wrapped content, including after an asynchronous read
or disclosure change, up to 85% of the display's usable height. Longer notes scroll
without truncating entries. Once the user resizes or zooms the window, subsequent
reads respect that size. Refreshing the same newest version preserves disclosures.
Return acknowledges; Escape and the window close button dismiss identically.
Preferences → Software update provides the permanent What's new entry. The gear menu offers Open local workspace, Environment check, Settings, Add Server, Connect Devices to This Mac, Check for updates and Quit.

First install is silent. Before the environment check replaces its launch marker,
the release-note store migrates that marker as the previous version when there is no
acknowledgement yet. Closing successfully read notes acknowledges the running app;
a failed/timed-out/invalid read does not. Downgrading does not lower the acknowledgement.
Automatic-read failure is silent and preserves the unread version. A later menu
opening retries, at most once per minute and with no overlapping reads or background
retry timer. A successful read is presented once per process; manual history takes
precedence over subsequent automatic attempts. The permanent entry also provides Retry.
A response arriving after the menu closes waits for the next opening; hidden
background launches never activate this window. Cached
bilingual notes remain readable offline and react to language changes without fetching.

The core supplies `whatsnew --all --until <installed> --json`: stable release notes,
both language blocks, newest first. The Mac filters unseen versions without parsing
release bodies. It never presents a newer release as installed. The latest-30-release
source limit is disclosed when skipped history falls outside it, with a release-archive
link; the manual view uses the same bounded source. A stale automatic response cannot
replace a manually requested history view. The phone retains its compiled mobile-note
archive; the shared behavior does not pretend desktop and phone changes are identical.

---

## 9. Design tokens

### Colours

```
# Status colours (Theme.Status in macapp/Sources/GtmuxBar/Theme.swift)
waiting  #EF4444   working  #06B6D4   idle  #22C55E   none/running  #8E8E93

# Dark popover (vibrancy)
bg      rgba(28,28,31,0.60) + blur(28px) saturate(180%)
fg/2/3  rgba(255,255,255,0.95) / #B8B8C2 / #A3A3AE
divider rgba(255,255,255,0.09)    row-selected rgba(255,255,255,0.12)

# Light popover
bg      rgba(252,252,253,0.72) + blur
fg/2/3  #1d1d1f / #565661 / #62626C
divider rgba(0,0,0,0.08)          row-selected rgba(0,0,0,0.07)
```

(Status colours implemented in `Theme.Status` · dark popover (vibrancy) · light popover.)

> Backgrounds / wallpapers use neutral, low-chroma colours; rainbow gradients are forbidden; cards get no coloured glow shadows.

### Typography

- UI: the system font `-apple-system` / SF Pro Text/Display; Chinese in PingFang SC.
- Code / pane id / loc / commands: SF Mono (`ui-monospace`).
- Sizes/weights: command-palette title 18/680 · session 13/590 · task 12/400 · section title 11/700 +0.5 caps · mono 11.

The full HQ workspace uses a separate reading scale (`HQTypography`): page heading 20pt,
section heading 16pt, body and record title 15pt, sidebar 14pt, metadata/code 13pt.
Sidebar group labels are semibold at the same size as regular child labels; matter
names are not bold. HQ Markdown and native input use the reading scale, while other
Markdown hosts and the compact menu keep their existing sizes. Dense chart axes may
use smaller labels; primary navigation and reading content may not.

### Spacing / radii

8pt grid. See the §3 dimension table.

---

### A row you can't jump to has to say so first (2026-08-16)

A row whose session has no terminal client attached says so on the row, and clicking it opens a window and attaches.
Why: clicking a row means "take me there", but a session with no terminal client attached (dispatched with `--headless`, or
detached by hand) has no tab to jump to at all. The old code did its select inside tmux, then went looking for a terminal tab
that could not exist, and nothing happened, silently. All the user could conclude was "click-to-jump is broken".

- The criterion is the client count (`session_attached`); how the session was started does not enter into it. Measured: the `restart-feed` window
  carries the `⌁` headless marker in its name, yet attached=1 and it jumps fine; `disk-drift-triage` has attached=0 and can't.
  The marker records where a session came from; the attachment state says whether there is a window right now.
- Behaviour: when nobody is attached, `gtmux focus` opens a tab and attaches (the same call `gtmux new`/`restore` use).
  All three screens share this one primitive, so focus from the phone does the same: back at the desk, it is already open.
- Presentation: such rows get a small neutral tag `no window / 无窗口`, with a tooltip saying "clicking will open a window for it".
  The tag stays neutral (amber would read as a fault, and this is no fault; the row sits among a crowd of ordinary idle rows).
- Desktop notification subtitles also start with `%N` (2026-08-17). A notification is the only surface with no list to
  look at: one title, one subtitle the system truncates, nothing else. Measured on a fleet of 4 sessions each holding two
  panes, the worst pair was "title MP / subtitle api-service 服务端需求" versus "title MP / subtitle api-service
  featu…": same session name, same beginning, the rest cut off, two banners impossible to tell apart. Four characters of id
  solve it, and that id is the one the click jumps to, the one the pane browser leads with, the one HQ names.
- A Codex Stop with no verified pane does not post a completion banner: it cannot identify HQ or jump anywhere.
  Its lifecycle event remains in the journal for later attribution. HQ's routine completion stays silent; an HQ request
  for a decision can still notify.
- A Codex `PermissionRequest` is earlier than the human decision: auto-review can handle it. gtmux waits for a live,
  persistent numbered menu before marking the pane waiting or posting an input banner. A request without a verified
  pane is left to the radar's per-pane menu detection. Codex HQ launches with TUI notifications filtered to
  `approval-requested` and `plan-mode-prompt`, preventing its separate terminal-native Ghostty completion banner;
  an explicit agent-command override is respected.
- **`%N` may never be squeezed out**: the second line is normally `会话 · %N` (session · %N), but the error / background-run
  labels used to replace the whole line, so the row that most needed identifying was the only one without a pane id. The id
  now sits first on the second line, ahead of the long copy that gets truncated.

### A slow action must speak for itself, and needs a concurrency floor (2026-08-17)

Any action that takes seconds and changes the world needs both a visible "in progress" state and a concurrency guard that
does not depend on the UI. Only the former, and a second entry point still double-runs it; only the latter, and the user
still clicks repeatedly for lack of feedback. The "restore your last workspace" row got three things wrong at once, each
causing the next:

- Too light: at 11pt / fg2 / no background it was the weakest element on the whole panel, and the reason you are looking at
  the panel is that there is nothing above it. "We haven't counted the sessions yet" is a reason to word it carefully; it is
  no reason to whisper the only action on screen. It now carries the same weight as the "N sessions known" version.
- Nothing changed on click: restoring opens a pile of tabs and waits on the terminal for each, which can take several
  seconds, and the row looked identical before and after the click. What the screen honestly told the user was "nothing
  happened", so clicking again was an entirely reasonable response. Now the click swaps the whole row for
  "正在恢复工作现场…" (restoring…) + a spinner, and the row stops being clickable: that is the honest form of "clicking again
  does nothing"; a button that quietly swallows the click says the opposite.
- No floor: a repeated trigger restored the entire workspace twice. A disabled control in the UI cannot stop a second
  entry point (`gtmux restore` in a terminal, the phone, or the click that got in first), so the real backstop is in the CLI:
  a run lock carrying pid and start time, one restore at a time; a dead process or an exceeded limit is taken over automatically
  (a crash must not jam the feature forever); `--plan`/`--dry-run` are exempt, because refusing to show the plan during a
  restore is the guard standing between the user and the answer.

## 10. Motion

- The working loading ring rotates slowly, one turn per 2 seconds, linear (revised 2026-08-13; it was specified static before). Reason: of the four
  statuses, only working is a process; the other three are conditions at a moment, working is
  "happening now". A static ring makes the shape do the decoding; a rotating one says it outright. One turn per 2 seconds
  reads as "alive" rather than "urgent": urgency is red's job, and **waiting-state red never moves**.
  - It rotates only in an interface the user has open: the popover, the phone app, the web page. The menu-bar status
    item icon stays static: it is on screen all day, and motion there is ambient noise. (The server-mode
    breathing dot is a separate, pre-existing exception, and it likewise exists only while enabled.)
  - Respect the system "reduce motion" (macOS `accessibilityReduceMotion` / iOS `AccessibilityInfo` /
    web `prefers-reduced-motion`). A glance tool has no standing to override that choice.
  - All three surfaces share one set of parameters, because they are one recognition token: the ring you see on the phone
    and the web is the same ring as in the menu bar.
  - "Only rotates while open" is guaranteed by swapping the rotating view out for a static one whenever the interface is
    hidden; a comment saying so guarantees nothing (measured 2026-08-15).
    Once `.repeatForever` starts it runs until the view goes away, and the menu-bar app's two interfaces keep their views
    after closing: the popover's `NSHostingController` is held long-term by `NSPopover`, and the "all panes" window is
    `isReleasedWhenClosed = false`. So the ring kept spinning in windows you could not see, stacking one more layer per open.
    Measured (same build, same fleet, one working agent): 0.1 to 0.3% CPU before opening, 4.6 to 11% after open-and-close and
    still climbing; the commander's menu bar after 3.5 hours sat at 20%, 87.9% with the interface open.
    A visibility gate does nothing: with one added and the state genuinely flipping to false, CPU did
    not move; a running repeatForever does not stop because its driving state changed or its animation was swapped for nil.
    The only thing that ends the animation is the view ceasing to exist.
    Tearing down the whole view tree is the wrong way to get there (tried 2026-08-16): CPU did drop to 0.0 to 0.2%, but every reopen laid
    out from scratch; measured, the first frame was `root=168` while the window still held last time's 983, so a blank band
    at the top of the panel and the last rows falling off the bottom. Removing the one smallest view that carries the
    animation is enough: the ring is split into a "rotating" and a "static" view, and the static one is swapped in when the
    interface is not visible; no view, no animation, while the rest of the panel stays alive and measured. Measured 1.0 to 1.3%
    and no longer climbing, the view tree built once.
  - The panel's size has exactly one authority, `NSHostingController.sizingOptions = [.preferredContentSize]` (measured 2026-08-16).
    There used to be two: SwiftUI measured the panel height
    and pushed it into `popover.contentSize`, while the hosting view was sizing itself too, and the two disagreed:
    `asked=420x983` versus `drew=420x849`, 134pt apart, which NSPopover filled with its own background, so a blank band at
    the top of the panel and the first list row pushed past the bottom edge. (849 = chrome + the list's first measurement
    682; 983 = chrome + the settled 816; the window followed the latter, the view stopped at the former, and nobody corrected
    anybody.) The SwiftUI side keeps
    only the clamp to screen height (`listMaxHeight`), and that sink is left with just the positioning job of "move the
    window back on screen after the panel grows". A debug build prints a MISMATCH line when asked and drew differ by ≥2pt;
    on screen this inconsistency shows only as a blank panel, which is why it went unnoticed for two releases.
  - Live Activity (lock screen / Dynamic Island) cannot rotate; that is a platform limit. Tested on a real device
    on 2026-08-13 (iPhone 15 Pro Max / iOS 26.6): a `.repeatForever` rotation sent straight into the widget does not move.
    WidgetKit renders timeline snapshots; between updates only system-driven views update themselves.
    The lock screen still carries the signal: the elapsed time at the right of each row is `Text(style: .relative)`,
    which the system ticks every second. The same sentence (happening now, for how long) is said by whatever mechanism each
    surface actually has.
    **Do not fake rotation with push**: Live Activity updates are rate-limited, and burning push budget and battery to spin a
    ring is a bad deal on a lock screen.
- An optional attention cue (not a standing animation): on the idle→waiting transition the status item / badge gets one pulse cue.
- Idle is zero animation. Hover/selection/open may use very restrained micro-transitions; the whole stays quiet.
- Page loading keeps its brand geometry fixed. In the App, browser and menu-bar shared branded loaders, a cyan highlight advances smoothly through the three panes, shared by page and inline loaders; it never rotates or fades the whole logo. Reduce Motion keeps the top-right focus static. Native backgrounding/unmount stops the cycle; browser read/view retirement removes the loader. The agent working ring retains its separate motion language. Native launch artwork and platform-owned gesture feedback retain their OS behavior.

---

## 11. Accessibility (VoiceOver) & i18n

- Each row = one button. label = "session, agent, status, task, time"; hint = "jump to this pane / terminal".
- **Never let colour carry meaning alone** (shape + glyph already provide the redundancy).
- Hit area ≥ 44pt (menu items may be slightly smaller, but the clickable area must be enough).
- i18n: `GTMUX_LANG` en/zh; the language preference has three states. Chinese (CJK) is wider → fixed row height, a flexible middle column, `nowrap` + ellipsis,
  never wraps or overflows. Counts are digits, so width stays stable.
- Three tiers of English casing, one rule across all three surfaces (decided 2026-09-05; the authoritative version is MOBILE §6):
  ① Sentence case for names and actions (tab/segment titles, buttons, sheet titles, settings rows):
  `Situation board` / `Knowledge` / `Mark it landed…` / `Focus`; capitalise only the first word, proper nouns keep theirs
  (`HQ` / `gtmux`). ② All lowercase for the status words themselves (`waiting` / `idle` / `errored` /
  `read-only`); they are the status language shared by all three surfaces, and a status word takes no name's capital. ③ Small all-caps for the key
  next to a value (`WAITING ON YOU` / `NEWEST`), produced by `.uppercased()` from lowercase source, so the capitals stay a
  visual tier and the source never spells them. Verbs in the keyboard hint bar (`↑↓ select`) are captions and ① does not apply.

---

## 12. Logo / brand mark

- App mark = the pane grid (option C): two panes across the top with the RIGHT one lit
  `#06B6D4` cyan, and one neutral pane spanning both columns beneath them, on a dark
  square-cornered icon. Used in the popover header, the empty state, first run, the quick
  switcher, the QR centre, Dock/About.
- **Which pane is lit is part of the mark.** The Mac drew it mirrored — a 2×2 grid, cyan
  top-LEFT — for as long as it existed, in every one of those places, while the App Store
  icon and the phone's `BrandMark` had it top-right (caught 2026-09-21 in a pairing QR).
  A drawn copy of an icon drifts silently, so the Mac defines the mark's geometry ONCE
  (`BrandMark` in `Components.swift`: which panes, which one is lit) and both renderers,
  the SwiftUI `GtmuxLogo` and the AppKit QR centre, draw from it. `BrandMarkTests` reads
  where the cyan lands in both renderers' pixels.
- The Mac app icon is not drawn by hand any more. `macapp/AppIcon.icns` was a binary with no
  source: mirrored like the drawings, and with opaque WHITE corners that showed as a white
  frame on a dark Dock. It is now generated from the iOS App Store art by
  `macapp/scripts/make-icon.swift` (Apple's grid: an 824pt rounded square on a 1024pt
  canvas, clear margins, a soft shadow), so the two platforms share one drawing, and
  `BrandMarkTests` reads the shipped file for the lit pane and the clear corners.
- The three dots (red/cyan/green) are demoted to a secondary motif (legend, emphasis); no longer the main logo.
- Status item ≠ logo: the menu bar shows the status glyph (§2); the app logo never goes there.

---

## 13. Status and edge-case matrix

| scenario | status item | popover |
| --- | --- | --- |
| 0 agents | grey hollow ring / may hide | the empty state: concise explanation, New session and restore actions, optional manual instructions; no error |
| 1 waiting | red square + count + one pulse | the single row lands straight in "needs you", pre-selected, ⏎ jumps |
| ~5 mixed | the most urgent wins (red first) | three sections; waiting highlighted, idle quiet; latest marked |
| 15+ | shows only the to-do count, never blows the bar width | scrolls after 360pt; "waiting only" narrows it |
| very long task | unaffected | single-line ellipsis, tooltip carries the full text; session is never squeezed |
| CJK Chinese | count is a digit, stable width | fixed row height + flexible middle column + ellipsis, no wrap/overflow |
| native terminal | as above | saved Codex title when available; otherwise project/terminal, with a `native` marker |
| idle→waiting | green circle → red square + one pulse | the only moment of motion |

---

## 14. Footer v3 (layered by frequency) · §14 mockup

The permanent footer is down to one row: left "＋ New session", right the ⚙︎ menu (Open local workspace / Environment check… / Settings… ⌘, / Add Server… / Connect Devices to This Mac… / Check for updates · version / Quit ⌘Q). The contextual notice row "↩ N sessions to reattach" appears when saved tmux sessions are missing or live sessions have no attached client, and clicking it restores. Connection/sharing state (green dot + device count, the "input" chip) is inline in the permanent row and shown only when true. Buttons are icon + text on one line throughout (no more two stacked lines); the version number moves into the ⚙︎ menu; pairing also has a CTA on the empty-state card.

New session opens a compact named window, not a system alert. Its field takes focus after the window becomes key, so typing works immediately. The Name field shows a concrete, selected suggestion (`work-` plus eight random hexadecimal characters), ready to accept or replace. Clearing it still creates that exact suggested name, which remains visible as the placeholder; opening the prompt creates nothing. This explicit native default does not change blank-name behavior in the CLI or phone app. Native control metrics determine the compact height, with Cancel/Create directly below. Return creates; Escape cancels without creating a session.

The restore row has three states (decided 2026-08-11, because "nothing is running" and "something is waiting to come back" are two different things that used to look the same):
① Sessions can be restored → the bar form: filled background (`rowSelected`), `fg` semibold, chevron; the same
"gtmux is handing you a one-click action" shape as the update bar. ② Plan fetched and empty (fresh install) → the row does
not appear at all; the empty-state card's tmux guidance is the only thing that belongs there. ③ Plan unknown (not yet polled / the CLI
call failed) → keep the old quiet row; unknown and none are different answers, and quietly removing a usable entry point because one
shell-out failed is the worse mistake.
The update bar's cyan is deliberately left alone: the two render vertically adjacent in the footer, two identical
prominent bars pointing at different actions invite mis-clicks, and cyan means `working` in the status language anyway.

The restore row expands (restore-plan): the contextual row has a chevron on the right; expanded, it lists what will be restored: each session (name + `Nw·Mp` window/pane counts) and, under it, the agent sessions that will be reattached (↻ green = reattachable / × grey = transcript lost, will not be restored; the label is the session goal, else cwd). The main label still restores in one click; the chevron only expands. Data source = `gtmux restore --plan --pending --json` (read-only, refreshed at launch, every 25 seconds, when opening the menu, and after restore exits). Purpose: after a reboot, review first, then decide, and match the same plan data the CLI uses (one data source, two screens). Normal `gtmux restore` shows compact session/count rows; the explicit `--plan` preview adds bounded conversation excerpts. The chevron is hidden when the plan is empty. External history rows and radar agent counts never gate this entry. The pending preview excludes attached sessions, includes detached plain shells even without a saved layout, and labels live detached sessions separately from missing saved sessions; live rows use current window/pane counts and never promise to resume stale saved conversations. A missing server is known empty topology; a failed query remains unknown. While restore is running, its progress remains visible even as agents reappear. The ordinary `--plan --json` remains the complete saved inventory.

Restore ownership (2026-10-09): fallback never picks by recency among distinct conversations.
It excludes records whose original locator remains in the saved layout or live topology;
a unique fresh candidate at an absent original locator can still recover a renamed session.
Execution also reserves IDs bound to already-running panes before sending any resume command.
A skipped fallback leaves the shell untouched and reports the reason. The saved-workspace
preview uses the same saved-layout selection; live-program reservations are checked when executing.


## 16. Pane browser · tiered-pane-control (separate from the radar, a red line)

gtmux's control primitives (`focus`/`send`/`attach`) were always pane-level and work on any tmux pane; only the radar's "smart" layer (detection/digest/1·2·3/dispatch/HQ) is agent-only. So "manage every pane" is a presentation decision; no capability refactor is involved. **The one hard limit: never flatten every pane into the radar**, or vim/htop/logs crowd in with the agents, "who is waiting on you" gets diluted, and the radar degrades into yet another tmux session list (tmux itself is that red ocean).

Three surfaces, tiered and separated:

- A standalone browser window (`⚙︎ → 浏览所有 pane…`, "browse all panes…", outside the radar popover): the session→window→pane tree from `gtmux panes --json`, each row tagged `tier=agent|plain`. Agent rows get a ▸ marker + name/title; plain rows = the command name. Clicking any row = focus; hovering a plain row shows a 👁 watch toggle (pins it onto the radar). This is where "all of tmux" is managed, which is what keeps the radar clean. Panes of one session naturally cluster together → the desktop side's "agent neighbour panes" are covered here (the phone Detail's neighbour strip is in MOBILE).
- Until the first read of `gtmux panes --json` lands, the window says it is reading ("Reading the panes on this Mac…", count line "reading…") rather than "No tmux panes" or a zero; a failed first read says it could not read and is trying again, and a failed refresh keeps the rows and adds " · not refreshed" (2026-10-06, the phone's rule).

Verified HQ groups and panes in the browser carry a neutral HQ badge, using the core role (or the radar join for an older core). Legacy `HQ`/`hq` is displayed as `Gtmux HQ`; custom names, raw group keys and pane focus ids stay intact. Identity does not replace status colour.
- A watched section inside the radar (below §3): opted-in plain panes appear as their own section: a thin divider + a 👁 "watched" small title, rows carry 👁 (no agent status: waiting/working/idle are agent concepts), placed after every agent, dropped automatically when the pane closes. **Never added automatically.**
- The tier contract: agent = the full smart set; plain tmux pane = focus/input/watch/attach; non-tmux agent = read-only (Elsewhere). One `send`/`attach` for all; the only difference is whether the radar gives it the extra buffs. Guest scope applies to any pane as usual.
- The browser window aligns with the phone's version of this screen (2026-08-12): session groups are collapsible (chevron + name, choice remembered),
  the header has one-click collapse/expand all, a persistent search field (session/command/directory/title/agent), and the count line reads
  `N 个 pane · M 个会话` (N panes · M sessions), with the "K waiting on you" part in waiting red. Session headers carry a rollup (pane count · agent
  count + a pip per status). The rollup lives on the header so it still speaks when collapsed: folded, you must still see "1 in here is waiting on
  you", or collapsing hides exactly the reason this screen exists. Agent rows show the real status badge (joined to the radar by pane_id).
  Label rules share a source with the phone (`PaneLabels` ↔ `api/types.paneLabel`): an agent row never takes `command` as first choice
  (Claude 2.x's `pane_current_command` is a version number, #659). Plain rows need a name:
  printing only the command makes every shell on a machine `bash`, true but distinguishing nothing, and these rows are exactly where the reader picks one.
  Naming order follows "what this step says beyond the previous one": `title` (someone chose it deliberately; a whole path does not count as a name, many shells
  write cwd into the title, sometimes with a colon prefix) → `win_name` (unless tmux's automatic-rename turned it into the command name) →
  `project` (which repo, stable across subdirectories, and what people actually call it) → the last segment of `cwd` → `command` (the last resort).
  Each screen has its own implementation (different languages), but the same chain and the same test cases; changing one side means changing the other,
  because the two rule sets were once written separately, and that is when they diverged.
- Identity uses tmux's stable ids (tmux-id-surface, 2026-08-14): what a row is recognised by is the foundation of this screen.
  The rule in one line: the id is the anchor, the name is annotation, the sigil marks the tier. A session uses its name (unique already,
  and what `attach -t` accepts); a window uses `@id + name` (tmux's `automatic-rename` makes names drift, and two windows can share a name, so
  `@id` is the anchor); a pane uses `%id + gtmux's own derived label` (`pane_title` is unusable here; measured across a whole fleet, every plain shell pane's
  `pane_title` was the same hostname).
  On each form factor:
  - `%N` leads the row, and is never right-aligned or trailing. It is the row's only stable and unique token (the tab title, `gtmux focus %N`, and what HQ says
    all use it); the old `w.p` coordinate is deleted: it changes whenever panes are rearranged, and a coordinate that changes does not deserve a column.
  - Every session draws its window bands (`@id name`, faint background), including single-window sessions.
    This was reversed once on 2026-08-14: the original reason for "don't draw it for a single window" was "save a row", but that was counting rows
    without looking at the tree. A single-window session then put its panes directly under the session header, and that indent elsewhere means "window",
    so the same shape one row apart meant two things, and you had to decide which kind of session it was before reading. One row for a predictable
    three-level tree is worth it. A collapsed session header must still list all its window ids (folded to `+N` past 5); folded, it must still say what is inside.
  - The agent name is no longer repeated inline. Six rows all saying "Claude Code" repeat what the official icon at the row start already said;
    the icon carries identity, the text is kept for "what it is doing". (The menu bar keeps the name in the tooltip, so it is still there when the icon
    can't be fetched and the monogram is the fallback.)
  - `%N` is click-to-copy `gtmux focus %N`, with an inline "copied" echo (a copy with no echo is indistinguishable from a click that did nothing);
    the click acts only on the id, the whole row is still "open this pane".
  - Ids are searchable: `%23` / `@17` / bare digits all match. A token visible on screen must be recognised by the search field.
  - Honest limit: tmux ids are stable only within one server's lifetime (`kill-server`/a reboot renumbers), so they anchor
    "the fleet right now" and must not be used as a persistent key across restarts.
- The browser window's height follows the session count (2026-08-12): it used to open at 620pt whether the machine had 3 sessions or 81.
  Now it opens at the measured content height (chrome + the list's wanted height), minimum 400, maximum = usable screen height − title bar − 120
  (with real margin: a window that nearly fills the screen reads as "took over the screen" rather than "a panel you opened", and the list scrolls anyway).
  Width 480 is written as a minimum width: `NSHostingController` sizes the window by the minimum, and idealWidth measurably
  does nothing (the window came out at 480, measured 420). Same decomposition as the popover, but a different container and different rules: a window is
  resizable and belongs to the user, so this is "how big to open", with no cap enforced during use; once the user drags an edge (`didEndLiveResize`) it yields permanently.
  And fitting once is not enough: the pane list is fetched asynchronously, so the moment the window appears the content is a few points tall, and a
  one-shot fit locks in `wanted=8` (measured). So keep fitting for 2.5s after opening, then stop; panes poll in and out every 1.5s, and a window that
  grows by itself under the reader's eyes is worse than one whose size is imperfect.

Positioning: gtmux remains a "coding agent command center"; "any pane reachable" is a capability, and the headline stays the command center. The story must not become "a general tmux manager".

## 15. References (borrowed from)

Tailscale (a restrained status item, connection state readable at a glance) · OrbStack (two-line list, gentle material) ·
Stats/exelban (in-bar density, configurable "what to show") · Raycast (command palette, fuzzy search, bottom shortcut bar) ·
Dato/itsycal (lightweight native fit) · CCMenu (the mature status + list + jump pattern).


---

## HQ supervisor (ROLE-HQ) · historical §12 mockup

HQ entry/reselection reveals the newest loaded conversation; historical reading survives refresh. Activity uses a unified local-time rail with bounded, explicitly related action groups and per-record inspection. Archive controls and forms share the workspace type scale. Synthetic CI previews support review without capturing live data.

`gtmux hq` = `role:"supervisor"`, the meta session that watches the whole fleet. The menu bar sets it apart with a chief-of-staff card:
- Entry: the HQ role banner and outlined card remain above the agent list. The card opens the HQ workspace; Open in Terminal is an explicit action and remains available from its context menu.
- HQ uses one retained sidebar/detail workspace (`HQWorkspaceController`). The banner's Overview icon opens current explicit matters; knowledge, machine and usage select their named resources. The report's Handoff snapshot row opens the saved board. Overview shows bounded report excerpts and recent matter changes; the sidebar retains the full matter directory with counts and independent disclosures (red pause / cyan ring / green check). Resources precedes the sidebar matter groups. The sidebar column removes the system toggle so only the shared leading toolbar toggle remains. Talk to HQ, activity and scoped matter detail remain distinct. Overview/resources have no composer; drafts retain their scope. First reads use a three-pane cyan-focus gtmux mark; refresh retains valid content, and errors expose Retry. Chat uses names above bubbles, mobile avatars, Copy below, and time separators at the first known clock, day changes or gaps of at least 15 minutes. See [HQ workspace](hq-workspace.md).
- Knowledge keeps judgment actions beside the entry, search, list/detail navigation, export and the three existing import paths (restore, selective migration, resume staging). Machine and usage remain read-only. Feature views reuse the existing Theme and data contracts. See [HQ workspace](hq-workspace.md) for navigation, modules and lifecycle.
- HQ medallion · full state parity (menubar-hq-state-parity, replacing the early v2 "no badge"): the card avatar = a round HQ medallion (brand mark + "HQ" wordmark + status ring), the same recognition token as the phone's HQ floating disc (MOBILE §17): two screens read one HQ. The medallion's ring colour + corner badge carry all six states, with exactly the phone's `discState` priority (the pure parser `AgentStore.hqState`): HQ itself waiting on you → red ring `!` ＞ a worker waiting on you → red ring + count ＞ resource bottleneck (machine red tier, from the slow-poll `gtmux resource --json` `machine.tier`; soft amber does not count) → red ring `⚠` ＞ HQ working → cyan ring ＞ all normal → green ring. Red = needs attention (a decision or a real bottleneck), the badge says which kind; ring/badge use only the authoritative status colours (§9 `Theme.Status`), no new colour. The subtitle is still the intelligence headline (hq-meta-layer): one deterministically synthesised chief-of-staff sentence, "who is waiting on you + the other N are fine" or "all fine · nothing needs you", turning red in the attention states. Ring/badge are the glance layer, the headline the sentence layer; they complement each other. The fleet pip strip is gone (anonymous dots duplicating the list/summary), and so is the whole-card amber outline (state now lives on the medallion ring; a worker waiting on you is unified from the old "amber" to red, matching the phone disc and the radar's waiting). The status-bar count still includes HQ, but notification / push / lock-screen tallies exclude HQ; HQ no longer pushes any notification the way a worker does (#557); a separate notification category in the chief-of-staff voice remains to-do (see hq-meta-layer). With no HQ, the avatar = a greyed medallion + "未运行·点击启动" (not running · click to start; shells `gtmux hq`).
  - The Knowledge destination may carry judgement-type actions (menubar-kb-actions, replacing the early "land / retire stay out of the menu bar"): the four verbs `promote` / `land` / `retire` / `dismiss` are all judgements on something already written, and the cheapest place to judge is where you read it. After hq-knowledge-engine there are three more exit-type actions, still judgements, no authoring: `promote` first asks who this one is for (HQ / this machine / the repo / everyone, single choice); entries awaiting take-away get an exit per reader: HQ / this machine / the repo are "Apply knowledge" (gtmux writes to the selected audience, `land` without a ref), everyone is "feed back to gtmux ↗" (opens a pre-filled issue, then `land` with the link); Record destination saves that reference, and Cancel sharing maps to `withdraw`. Choose audience prepares the existing promotion brief without applying it. The entry detail gains a three-axis line (kind · source×count · reader), and candidate details carry a "≈ same thing" family number, matching one `add --capture k1,k2,…`. **Authoring actions stay out of the menu bar**: `add` / `supersede` need a body typed in, and a body typed into a popover fills the knowledge base with entries nobody wants to read sooner or later; the phone similarly exposes only `land` / `retire` / `carry` / `withdraw`, not authoring verbs.
  - Which entry gets which action is decided by lifecycle, and the CLI is the authority: promoted-but-not-landed entries (`待分发` / Ready to share, still listed first) get `land`, other valid entries get `promote`, both get `retire`; the candidate queue (`gtmux capture`'s pending distill pool) gets `dismiss`, grouped by dedup key, because `dismiss --capture <key>` clears every row with that key. `promote` on an already promoted entry is refused by the CLI ("land first"), and a button whose only output is an error is simply not offered.
  - The candidate list is HQ's work queue, not a user approval queue. The Mac labels it as leads awaiting HQ. The left index shows two-line previews; selecting one highlights it and opens its complete, selectable original text in the right detail pane. The explanation and optional dismissal action live in that detail, using the existing reason-and-confirmation sheet. Long text scrolls in the detail; rows never expand or carry inline actions. Polling preserves the capture key selection, refreshes revised text and grouping, and reports when the lead leaves the queue.
  - Form and wording follow the phone (`KnowledgeSheet.tsx`): an entry row only opens; actions hang inside the entry detail, judged with the body in view; the required input follows the act (`promote/withdraw/retire/dismiss` take `--why`; manual `land` takes `--ref`, while the audience-specific “write it in” action runs `land` without a ref or a new reason), one confirmation before executing, the confirmation naming verb and object; on failure the CLI's stderr is shown verbatim, unprocessed: "you need a pending promotion to land" already says what to do next, and replacing it with a home-grown "operation failed" throws that away. The `land` / `retire` copy is taken word for word from the phone; one verb should not be worded two ways on two screens.
  - Execution goes only through `gtmux knowledge <verb>`, never editing files behind the ledger's back; the change lands in `gtmux:audit:knowledge` as usual. CLI mutations check that the process cwd is the HQ home, so the menu bar runs them there. This is a caller convention, not an agent identity check or a filesystem security boundary; remote calls have a separate owner-auth gate.
  - The situation board uses a two-level outline (`BoardOutline.swift`), preserving
    the phone's source sections and author order. Mac-only `BoardPresentation.swift`
    labels seeded sections Sessions and Handoff log without step numbers or sorting
    instructions; custom headings remain unchanged. Unlabelled supplementary content
    after the sessions table goes under HQ notes, collapsed by default with full text
    on expansion. Leading prose and explicitly headed content stay directly visible.
    No HQ file is rewritten, no record is reordered and no snapshot is presented as live state.
    In the Mac workspace the board is a dated Handoff snapshot: sections and pane rows
    start collapsed, and old asks are not lifted into a current red attention block.
    Empty entries are omitted; all nonempty source bodies and children remain accessible.
    Counts prefer own table rows or bullets, otherwise visible child entries.
    Sections, entries and pane rows share 13pt SF chevrons, at least 32pt hit areas and
    accessible expanded values. Long prose offers labelled Read full text / Collapse text controls.
    `BoardPresentationTests` cover presentation rules and lossless grouping;
    `BoardOutlineTests` continue to pin source parsing.
  - Pane IDs in the Mac Handoff snapshot are plain references, not jump targets. A saved
    pane number can be reused. Current conversation control resolves the exact identity
    from a matter's linked conversation instead. Other surfaces retain their existing behavior.
  - The situation board is rendered (`Markdown.swift` parsing + `MarkdownBlocks` rendering). The first version dumped raw markdown source and made the reader parse it in their head, while the phone rendered from day one: one document, two screens, two looks. The block model copies the phone's (`mobileapp/src/ui/markdown.ts`): heading / paragraph / list / code / quote / table / rule, inline only `code` and bold (measured, that is all this board uses: 1 `#`, 2 `##`, 72 `###`, one 6-column table, 50 list items, 254 lines with inline code, 45 with bold).
    - Tables render row by row as cards: that table's 6 columns are all prose, and no window width turns it into a readable grid; the same judgement and the same measurement as the phone.
    - Blocks are built lazily (`LazyVStack`). Laying out the whole text at once is the mistake this reading surface already made once (the first version stuffed 34KB into one SwiftUI `Text`, and switching tabs froze; `Text` does no virtualisation).
  - Knowledge’s HQ archives area provides export and the three import paths. Size, snapshots, protection status and last-export details are in the archive label’s help, preserving the CLI’s protection wording.
  - The knowledge base is grouped by topic and collapsible (`knowledgeTopics`, sorted like the phone: topics with more entries first, empty topics not listed).
    On a real machine this base is 386 entries in 7 topics, two of them 177 and 162 apiece; a flat 386 rows is something you scroll through looking for the end.
    Collapsed, the whole base is 7 rows. A short "recent" block stays at the top,
    because "what did it just learn" is the first question on opening this page, and a mis-remembered lesson is never inert: it is replayed into
    every dispatch. Collapsing does not reintroduce a cap: the earlier line "a cap means an entry the commander can never retire"
    still stands, every entry is still in its topic. The phone taps into a topic (on a small screen a filtered full page reads better);
    the menu bar expands in place: the same information, interaction chosen per screen.
  - HTML comments are not rendered (the same rule on both ends). The board's opening `<!-- 写法规则:一格一句话… -->` (writing rule: one sentence per cell…)
    is HQ's note to whoever edits the board next; rendered, it becomes "the reader sees an instruction meant for someone else in the most prominent spot".
    An unclosed `<!--` keeps the text after it: HTML would treat the rest as comment, but the board is hand-written, and one typo would make the whole
    document vanish from that point with no explanation on screen; leaving one stray marker is the smaller failure.
  - Knowledge entry bodies use the same renderer (`MarkdownBody`, sharing the block rendering with the board). Entries are markdown too: evidence tables, `code` identifiers, `[[links]]` to sibling entries. Printing them raw makes the reader parse them, and the links are this base's structure; printed as brackets they are noise and hide the structure.
    - `[[entry]]` renders in link style with the brackets removed (`MDInline.link`). A single bracket is ordinary punctuation and is kept as is.
  - Data and execution both go only through the CLI (`gtmux hq --board --json`, `gtmux knowledge list --json`, `gtmux capture --list --json`, plus the judgement verbs); the menu bar does not guess where the HQ home is, it asks the CLI (`gtmux hq --home`), the same path `--board` takes: that path is relocatable, local or a symlink, and it should be resolved in exactly one place.
- HQ medallion · full state parity (menubar-hq-state-parity, replacing the early v2 "no badge"): the card avatar = a round HQ medallion (brand mark + "HQ" wordmark + status ring), the same recognition token as the phone's HQ floating disc (MOBILE §17): two screens read one HQ. The medallion's ring colour + corner badge carry all six states, with exactly the phone's `discState` priority (the pure parser `AgentStore.hqState`): HQ itself waiting on you → red ring `!` ＞ a worker waiting on you → red ring + count ＞ resource bottleneck (machine red tier, from the slow-poll `gtmux resource --json` `machine.tier`; soft amber does not count) → red ring `⚠` ＞ HQ working → cyan ring ＞ all normal → green ring. Red = needs attention (a decision or a real bottleneck), the badge says which kind; ring/badge use only the authoritative status colours (§9 `Theme.Status`), no new colour. The subtitle is still the intelligence headline (hq-meta-layer): one deterministically synthesised chief-of-staff sentence, "who is waiting on you + the other N are fine" or "all fine · nothing needs you", turning red in the attention states. Ring/badge are the glance layer, the headline the sentence layer; they complement each other. The fleet pip strip is gone (anonymous dots duplicating the list/summary), and so is the whole-card amber outline (state now lives on the medallion ring; a worker waiting on you is unified from the old "amber" to red, matching the phone disc and the radar's waiting). The status-bar count still includes HQ, but notification / push / lock-screen tallies exclude HQ; HQ no longer pushes any notification the way a worker does (#557); a separate notification category in the chief-of-staff voice remains to-do (see hq-meta-layer). With no HQ, the avatar = a greyed medallion + "未运行·点击启动" (not running · click to start; shells `gtmux hq`).
- The card expands into the chief-of-staff report (menubar-hq-report, 2026-09-14; mockup `mockup/menubar-hq/`): the head opens the HQ workspace, but a ⌄ at its right end opens, inside the bordered panel, the phone's report table (MOBILE §17, `hqHeaderModel.ts`), ported with no redesign (`HQCardReport.swift`, pure, pinned in both languages): a key column (`machine · knowledge · board · HQ did`, en 80 / zh 48 wide, measured, one width for all rows) and a value; the rows that are doors carry a `›` and select the matching workspace destination. A row with nothing to say is absent. `knowledge` folds the phone's "owed" row into the door (`478 entries · 7 waiting on you · oldest 16d`; the popover has 420pt, the phone has two rows), amber only past the two-week line `gtmux doctor` uses. `HQ did` is the last day's tally of the supervision's own acts (`gtmux events --since 24h --acts`, read from the app's own cwd so it never advances HQ's watermark), in the phone's fixed order (by consequence, whatever the counts). The machine row leads only when it is red, and then it is red and may wrap to two lines (a truncated reading is worse than a wrapped one, and it is the reason the card opened); at amber it keeps its ordinary place in amber; healthy it is plain grey and still a door. The card opens itself on entering an attention state (HQ waiting · a worker waiting · a resource bottleneck), once; leaving red does not close it, staying red does not reopen what the reader closed; a manual toggle is remembered (`hq.cardExpanded`). All normal: one line, as before. The banner's two icons stay as shortcuts; the labelled rows are the discoverable way in (2026-09-14: 「kb 与 board 不太明显」). Data only while open: the expansion polls its four reads on expand and every 60s while the popover is open; collapsed it costs nothing beyond the resource poll the medallion already runs, which now keeps the whole snapshot instead of the tier alone.
- The export is locked, and the sheet asks for the lock before the place (hq-export-passphrase, 2026-09-14; mockup `mockup/hq-export/`): Export… opens a sheet (passphrase, once more, a Show toggle, and one hint line that names the one thing to fix: "too short", "the two differ", "good") and only then the save panel, offering `gtmux-hq-<date>.tar.gz.age`. Deciding the lock after naming and placing the file, then being refused for a short passphrase, is the wrong order. A checkbox keeps the passphrase in this Mac's keychain, on by default: the lock is for the copy that travels, and the person at their own keyboard gets no chore out of it (the commander: 「电脑是自己的，不应该给自己设置太多麻烦」), so the second export opens on a single line, "using the passphrase in this Mac's keychain · Change…", and is one click. The sheet ends on a confirmation page: the path, the size, and the sentence saying how it opens (`gtmux hq --import`, or any age tool) and that gtmux keeps no copy; on failure, the CLI's stderr verbatim. The passphrase reaches the CLI over stdin, never argv. The records line gains "last export 3d ago, locked": it records when an export was made and whether it was encrypted. It does not establish that the chosen destination is off this Mac or that the copy still exists. Nothing else changes: the base on disk, the snapshots and the board stay as they are, and no surface nags about what the base holds.
- The card's `usage` row and the workspace’s Usage destination (menubar-hq-usage, 2026-09-14: 「这里没有 usage 的信息，跟 app 里感受不一样」). The phone's header has a usage door; the Mac card lacked it. Now a `usage` row sits between the board and the machine: today's and last seven days' tokens, then one window per plan, the tightest (`today 2.8M · 7d 16.2M · claude Fable 49% · codex wk 0%`; usage-door-tokens, 2026-09-14), the phone's `tightestPerPlan` + `planLabel` ported, absent when no plan is readable; its door is the workspace’s Usage destination, the phone's UsageSheet (MOBILE §17.2) on the Mac: a lead card with the tightest non-session window and its reset, quotas grouped by agent as bars coloured by the core's tier (usage-bar-tiers, 2026-09-17: the phone's blue, amber when warned, red at 100%, figure `已用 N%`; the separate warning line under the lead card is gone, since the bar and figure already say it), the year at a glance (usage-activity, 2026-09-15: the phone's block at 44 columns, three figures, the stats line, and the daily heatmap / weekly bars / cumulative line behind a segmented control, in GitHub's green ramp; a clicked day reads out beneath; an older CLI leaves the seven-day bars), sessions sorted by trouble (alerted → burn rate → context share; the parked fold into one count row). The machine is its own destination here rather than a section. Reads `gtmux usage --json`, which is the cached probe, only while the destination is visible.
- The workspace’s Machine destination: `gtmux resource` laid out to read: four readings (memory · disk · load · power), the core's own warning sentence under them (the medallion's ⚠ finally has somewhere on the Mac to say what it is: 「当有资源告警的时候，menubar 并无法显示情况」), the per-agent RSS/CPU table heaviest first with the session name beside the pane id, and the orphans the core calls reclaimable with its own hint text. Reading only, no kill, no reclaim: resource reclamation would require its own design, confirmation and audit record. Read only while the destination is visible.
- Popover height grows with the fleet (2026-08-11, corrected 2026-08-12): list height = measured content height, capped at
  `min(820, usable screen height − 24 − measured chrome height)`. Before, only `.frame(maxHeight:)` was set, and a SwiftUI
  `ScrollView` has no intrinsic content height: it is "satisfied" at any size, so inside a content-sized
  `NSHostingController` it collapsed to the minimum and the generous cap was never used: a screen with room for 17 rows showed 3.
  The cap answers "how tall may you be", and nothing was answering "how tall do you want to be". The content has to report its own height before the popover can grow to it.
  - But letting SwiftUI alone grow pushes the panel off screen (the regression measured in v0.50.0): `NSPopover` positions its window by
    `contentSize`, and a SwiftUI view that resizes itself inside an `NSHostingController` never updates that property, so the popover kept
    positioning by the original size and all the extra height overflowed above the screen. Measured (12 agents, 1728×1117): the panel measured 732pt,
    `contentSize` stayed 320×320, the window was 758pt tall with its top edge at y=1501 while the screen ends at 1084: the header, the HQ card and the
    first rows were off screen. Note what these numbers rule out: 732 fits comfortably in a 983 budget; the panel was never too tall, it had just never been "declared".
    That fix reported measured height through `PanelSize` and set `popover.contentSize`. It was superseded by the 2026-08-16 sizing correction in §10: the hosting controller owns size; the `PanelSize` sink now repairs position only.
  - Chrome must be measured, never a constant: the HQ card exists only while HQ runs, the update bar only when a new version exists;
    any guessed allowance is wrong under some combination. The cap is computed from the measured chrome (`PanelMetrics`, a pure, testable function).
  - An open panel that changes size does not re-anchor: measured with 300 sessions, the window landed at y=-3504 on first open and was only
    rescued about 0.5s later by an incidental resize. So check once after a size change, and re-`show(relativeTo:)` only when it is really off screen:
    this is a repair, never a routine step, because the panel can change height on every poll, and every reopen resets the selection the user is
    walking with the arrow keys. The test's upper bound is the full screen frame, the lower bound the usable area (the bubble's arrow sits under
    the menu bar by design); using the usable area for the upper bound would judge a correctly placed panel as off screen and reopen it forever.
- Judgement in the core, wording at the edge (hq-verdict-single-source, 2026-08-11): the six-state verdict is decided by the Go core
  (`internal/radar.hqVerdict`), attached to the digest's supervisor row; no rendered sentence is sent down: the headline must be localised and
  each surface has its own language state, so a sent-down string would override the reader's choice. Because the menu bar reads the fast-poll
  `agents --json` (the verdict rides on digest, and sampling the machine on every fast poll is exactly the cost its separate slow timer avoids)
  it still parses locally, but `testHQStateMatchesCoreVerdictOrdering` aligns it with the core case by case; this incident was precisely
  "one rule written twice, silently diverging": with the machine in the red tier the menu bar said "机器资源紧张" (machine resources tight) and the phone said
  "都正常" (all fine). The two screens' different forms are deliberate (card vs disc, see MOBILE §17); the coordination comes from one token +
  one verdict, and looking alike is no part of it. Don't "fix" that difference in passing.
- The command deck is on the phone / web (the menu-bar card only jumps to the pane). Its structure is defined by MOBILE.md §17 / WEB.md §10; don't copy the details here. Copying once caused drift: early mobile did have a "fleet situation board (`/api/digest`)" zone, which `hq-command-page` deleted (the list belongs to the radar; the HQ page answers only what the radar can't: judgement / your call / activity / conversation). The menu-bar side does not change.
- **The command deck talks only to HQ**, and HQ drives the fleet (`send/spawn`); it advises, it never decides for you. To reach a worker's Detail, go through "open session" on a "your call" decision card (the long-press on a fleet row is gone; that fleet-row list was deleted with `hq-command-page`).

## Anywhere and Sharing (PREF-SHARING) · historical §13 mockup

- **One recovery action for Standard access.** Pairing offers **Restore connection**, not separate repair/recreate choices. It preserves the address when possible, replaces only a provider-confirmed missing/deleted tunnel, refreshes the QR after a changed address, and explains that the phone must scan again. Failures remain visible even when Anywhere is already installed. A successful gtmux health response verifies the address; connector metrics alone never justify saying cellular works. Network/proxy failures do not trigger replacement.

Two orthogonal tabs:
- Remote access (the shared base, applying to Pair and Share alike): LAN is free; the Standard tunnel is free (a stable hosted address, set up once); the Direct tunnel is an optional backend whose paid redemption code returns a server configuration from the operator's pool. Self-hosting with your own server and credentials is a separate option (see [self-tunnel setup](../../deploy/self-tunnel/README.md)). Direct provides an alternative for networks that block the hosted edge; it does not guarantee access from every network.
- The identity layer: Pair = your own devices, full power = everything the menu bar can do (including HQ); Share = collaborators, per-session grants of "visible / input" (input implies visible), per-link scope, revocable, never including HQ or Preferences. Enforced server-side. Copy standardised on "visible/input"; flat icons (geometric shapes + monospace chips, no emoji).
- **State the action and result in UI copy (2026-09-28).** The Anywhere confirmation explains who can connect and how long the setting remains enabled, without implying that the public address or a master token alone determines access. Pair and Share omit redundant link handoff instructions. `retire` reads as “标记为不再适用” on Mac and phone without changing the ledger act. Pairing and diagnostics errors give a useful next step without internal credential-exchange detail.
- **Name the measurement and its age (2026-09-28).** “Measured here, just now” did not say what was measured and read like a literal translation. The status now reads “Latency: measured just now / measured 12s ago”; a hover tip explains that round-trip latency is measured from this Mac to each route. The access heading matches Preferences as “Remote access”; the phone names the Mac directly (`MOBILE.md`).
- **Four rules the pairing window follows (2026-09-23, second pass).** (1) **The row you are on reads loudest.** It takes no clicks, because you are already there, but it is marked with a check and a tint, never dimmed: `.disabled` greyed it out, so the most important row became the faintest one. (2) **Every control fills the width.** The window is a fixed 340, so its blocks take exact widths; a segmented picker given only a maxWidth keeps its intrinsic size and centres inside it, which is what left two narrow controls floating over left-aligned headings. (3) **A measurement says when it was taken, and can be taken again.** The round trips carry "Latency: measured just now / measured 12s ago" and a "measure again" next to them; before this they were frozen at whenever the window opened, with no way to ask for more. (4) **A countdown, not a constant.** "The code expires in 5 minutes" is the same sentence one second before it dies; the footer counts down in m:ss and says the code renews itself, which is what happens while the window is open.
- **The pairing window, rebuilt 2026-09-23 (`direct-server-choice`).** It had become a stack: two segmented controls of different widths, a server list, a 220pt code, then five centred lines of different sizes (what to do, the address, a state, a grey note, a link). Nothing said which of them was the answer. Access and Connection method use the same full-width, left-aligned choices in this card and Preferences; short explanations sit behind clickable help icons. When Direct is selected, both windows show the same Route list of named servers below Connection method; the selected row names the current place and says "In use" with a check, without repeating that place in the heading. Then comes the code. The code card is the QR at 148pt, one line saying what to do with it, then **the state first and the address second**: the state is what someone opens this window to learn, the address is what they use once it is good. Under the state, one line of consequence where there is one (only on this Wi-Fi / reachable from any network / pick another server to recover). The footer carries how long the code lasts and the way to mint a new one. Off shows neither placeholder nor icon: its one job is to help pick, so it says what each way means. A server row has NO chevron, because tapping it switches rather than opening a page, and **after a switch the window follows immediately** — it used to keep the old address and its "can't reach it yet" until the next poll, which is the same fact with the wrong conclusion drawn from it; for a short window after a move the state reads "just moved to X, reconnecting" and says that phones which have connected before follow on their own.
- **Which Direct server (2026-09-23, `direct-server-choice`).** Direct is a POOL, not one server, so the Anywhere section lists the servers this Mac may use whenever Direct is the backend: each row is a place (its label in the reader's language, its region under it), a round trip measured from this Mac just now, and a dot that says one thing only — whether that server answered. The one in use has a checkmark and soft tint, never a disabled fade, and a server that did not answer says "no answer" instead of a time, because that is why the phone cannot reach this Mac and the reason to move. **No address appears in the list**: an address belongs to one server, so it belongs to that server, not to a list of places. The list comes from the CLI at run time (`gtmux tunnel --servers --json`), so a server the operator adds shows up with no new version of the app. Choosing another server asks first, and the question names what it costs: a phone that has connected before follows on its own, a device that only ever scanned has to scan again, and guest links made before the move stop working. The pairing code on screen is re-minted afterwards, since it carried the old address.
- Whole-window layout (aligned with Preferences.swift): a 460-wide grouped form: General / Status bar / Notifications / Remote access (the shared full-width Access `关闭|局域网|任意网络` (Off|LAN|Anywhere) and Connection method `标准|直连` (Standard|Direct) choices + the same-width Direct Route list when selected + clickable help for optional guidance and the current address + a live "currently connected" list, hidden when empty) / My devices · Pairing (device list + revoke + Pair a new device…) / Sharing (master input switch + share-link list with per-link expandable scope editing + New share… + a new link shown only once) / Software update (a compact version/check row plus What's new). Enabling Anywhere first shows one shared confirmation across Preferences and pairing: it names paired devices and share-link recipients, and says access survives a restart until turned off.
- Two sheets: PairDeviceSheet = one one-time code over three media, which the sheet keeps redeemable while it is open: each code expires after 5 minutes, works once and lives only in the serve's memory, so it is replaced a minute before expiry, after a device enrolls, and when `/api/health`'s `boot` changes (a serve restart); the QR changes only then, and the replaced code keeps working until its own expiry. The three media: the phone scans a QR / the browser opens `url/#c=code` / the terminal runs `gtmux attach`; the ⚙︎ menu's "Connect Devices to This Mac…" and the empty-state CTA go there directly (skipping Preferences). The sheet always shows an access status bar at the top (mode + address + switch); when it detects remote access is off it runs a pre-step first (choose LAN/Anywhere, and under Anywhere optionally the tunnel backend Standard/Direct, Direct greyed out until unlocked → clicking "Enable" only opens the door, the pairing code is produced by ②), self-repairing without bouncing back: Preferences is the management surface, the sheet is the task flow. The status bar includes the backend (e.g. "任意网络 · 标准", Anywhere · Standard). NewShareSheet = name + per-session "visible/input" checkboxes, one step to build the link (input greyed out until visible is checked; at least 1 visible to create); after creation it flips to the delivery page, the same shape as pairing. **Pairing delivery (unified 2026-10-28):** the standalone pairing window and PairDeviceSheet share `PairingNotice`, `PairingConnectionView` and `PairingCodeContent`. Both use a 600pt presentation: measured connection state, app QR on the left with Pair → Scan guidance, full selectable browser link and terminal command stacked on the right, then a renewal countdown and Refresh code action. The standalone entry keeps its full access/route management above this block; the sheet keeps its access summary and enable-access pre-step. The QR and copied values use the same single-use code. **Nothing on the card says how to hand it over.** A row reading "read out these two lines" was instructing the owner in their own delivery (「用户自己选择如何传递信息即可，read it out这种指令很蠢」); the link carries its own short code, and what to do with it is the owner's call. The three entries share one link and one scope. **A share link's card has no Terminal card (2026-10-07):** since #1372 the serve refuses a share link a terminal, because a terminal reaches the whole tmux session, not only the shared panes, so a share link's card shows the QR and the browser link only; pairing keeps all three.

**The export sheet (rebuilt 2026-09-21).** A field's label sits ABOVE it, not beside it. The label used to live in a fixed 64pt
box: "Passphrase" does not fit that at 12pt and rendered as "Passphras / e", and no single width could have held both it and 口令
— a side label cannot serve a ten-letter English word and a two-character Chinese one at once. Above the field, the width question
stops existing. The sheet is 480 wide so the primary button finishes its sentence ("Choose where and export…" read as
"Choose where and exp…" at 440). Seven flat elements became three blocks with a rule between them: what this is · the passphrase ·
what happens after. `Show` rides the passphrase field's own label line, where it belongs, rather than sharing a row with the
strength reading, which is a different subject. The strength line stands alone under both fields and carries a MARK as well as a
colour, so the reading survives a colour-blind reader and a screenshot; it is always rendered, empty text and all, because an empty
`Text` still holds its line height and that is what keeps the buttons still while you type (not rendering it costs 26pt of jump).
The warning has its own line: nothing shares a row with the buttons any more.

**One language setting, one answer (2026-09-21).** The menu-bar app follows `GTMUX_LANG`, then the machine config's `lang`, then the
system locale — the same order the CLI's `resolveLang` uses. It used to skip the config, so on a Mac whose first preferred language
is `en-CN` while `~/.config/gtmux/config.json` says `"lang": "zh"`, `gtmux` printed Chinese and the HQ window stayed English. That is
not a cosmetic split: the reader's language decides which half of a bilingual knowledge entry is shown, so the two halves of the
product disagreed about what the commander could READ. Choosing English or Chinese in the app still overrides the file — the setting
in front of the person is the stronger statement. A bilingual entry with no half in the reader's language is shown in the one it has,
tagged `[en]` / `[zh]`; gtmux does not translate, and the tag says so rather than hiding it.

**The selected knowledge row is marked (2026-09-21).** List and detail sit side by side, and the row carried nothing to say it was the
one filling the pane beside it, so answering "which entry am I reading" meant matching titles across the divider. A fill AND a 3pt bar
down the leading edge: the fill alone is a few percent of grey on a list of grey rows, which is the reading that failed.

## Popover action layout · historical §14 mockup

The footer's 5 peer icons → three layers: top HQ entry · connection bar (remote/share state always present) · action group (Overview/New/Restore/Live) · bottom (Preferences + version). Pair folds into the connection entry.


## 17. Server mode · server-mode (stay awake with the lid closed)

Closing the lid puts macOS to sleep, the tunnel drops with it, and the agent's turn freezes on the spot, so "commanding from the phone" stops
working the moment the lid closes. Server mode is the switch for that. Underneath is an undocumented Apple kernel setting
(`disablesleep` → `IOPMrootDomain.SleepDisabled`), which needs one administrator authorisation; measured, it keeps serving with the lid closed,
and even unplugged, walking around on battery (command `gtmux awake`; openspec change `server-mode`,
`docs/design/server-mode-research.md`).

**The indicator sits on the existing logo; there is never a second status item** (corrected 2026-07-31: the earlier implementation added a separate
`NSStatusItem`, so the menu bar showed two gtmux icons, which reads as two apps installed):

- On the existing brand mark: while awake, a 5.5pt red dot is overlaid at the centre of the mark, with a 1pt inverse halo
  (so it stays distinct when the mark itself is red), breathing slowly on a 2.4-second cycle (alpha 0.55↔1.0).
  One gtmux exists, only its state differs; two icons = two apps.
  (Evolution: a thin frame around the edge → a baseline bar → the red dot. The first two were too subtle; at 18pt they looked like
  a rendering artefact or failed to read as "still running".)
- **This is an explicit exception to §9 "colour expresses status only" and §10 "zero motion"**; the reasoning is under "why this red dot is allowed" below.
- Why this red dot is allowed (decided 2026-07-31): the recording indicator is the one visual language every user already reads:
  "something is still running, and you started it". And server mode's biggest risk is precisely being forgotten. A symbol everyone understands
  beats a shape that is more "by the rules" but that nobody can read.
  Three constraints box the exception in, so it cannot be misread as "an agent is waiting on you":
  ① it is a small dot at the centre of the mark, while waiting turns the whole mark red: completely different silhouettes in peripheral vision;
  ② the breathing is slow and shallow (2.4s, alpha 0.55↔1.0), read as "alive" rather than "alarm"; the rest of gtmux has zero motion,
     so this one movement itself says "this is an ongoing state";
  ③ the inverse halo keeps it visible on a waiting-red background.
  The timer exists only while enabled and is destroyed on disable; an idle gtmux still draws not a single frame.
- Present only while on; gone the moment it is off.
- The menu bar no longer offers an off switch; see "one control surface" below.
- The popover header echoes it after the summary line as `· Runs with lid closed` (`· 合盖保持运行`), only while on, red when the guardrail trips.
  Read-only: a notice where the eye lands, with no control attached.

The authorisation card (§5 tone: plain, matter-of-fact, no marketing voice, en+zh) must explain three limitations, with live numbers filled in:
battery (sleep resumes at 20%, a reminder at 30%, how long it lasts at current draw) · heat (worse cooling with the lid closed, naming the fanless
Air) · exposure (remotely reachable while unattended for long stretches; the screen lock is unaffected and still locks per system settings).
Plus one line, "stays on until you turn it off yourself": a hard requirement of the spec, standing in for the auto-expiry that was removed.
On an unverified macOS add a line "unverified ≠ unsupported" and change the button to "I understand, enable anyway".

Known limitation (evaluated 2026-07-31, decided not to fix): the system's administrator prompt shows the name osascript and a generic
lock icon, with no gtmux branding. The reason is that the process requesting authorisation is osascript (menu-bar app → CLI → osascript).
The only way to make it show the gtmux icon is to have the menu-bar app request authorisation in its own process
(`NSAppleScript`), but that scrapes against the architectural iron rule "the menu-bar app is a pure consumer of the CLI", and gambles on the
hardened runtime not blocking it (Apple Events have a record, see memory `app-automation-entitlement`).
An icon is not worth an architectural boundary. The authorisation card has already said everything before the prompt appears,
and that is where the trust is carried. If Apple ever offers a way that doesn't sacrifice the layering, revisit.

Turning server mode off through the installed guard normally needs no password (corrected 2026-07-31). Earlier versions popped the administrator dialog on every disable, just so it
took effect "immediately": a password box in exchange for a few seconds, placed in front of the one action that must never fail. Now it writes
an unprivileged stand-down marker, and launchd `WatchPaths` wakes the daemon; the local CLI escalates only when the daemon is missing
(deleted, or the setting was never gtmux's to begin with). When the daemon restores sleep it also clears gtmux's ownership record, or a normal
disable would be read by the next status read as "lapsed". A remote owner request only writes the marker: its success response is not confirmation
that sleep has been restored, and it never opens an administrator prompt.

One control surface: the Mac's Preferences (decided 2026-07-31). A `?` tooltip next to the group title explains "what server mode is"
(one sentence, no permanent real estate); the explanation card before enabling is a custom-drawn sheet (420pt,
`ServerModeConfirmView`). An `NSAlert` wraps too much when narrow, and once an `accessoryView` widens it the system switches to a centred layout, so the title is centred
and the body left-aligned, a mixed alignment. Only a custom sheet guarantees one alignment, one type scale and the same look as Preferences; bullets
use a hanging indent, wrapping aligned with the body instead of falling back to the left margin.
It is its own group, placed before
Remote access / Pairing / Sharing: those three are a continuous "door + identity" set that must not be split down the middle,
whereas server mode is a property of this machine (awake or not), and "who may come in" is a different question.

The phone only shows it, never controls it: the state appears as a thin ring outside the connection status dot (MOBILE §18), with no switch.
Capability was never the limit: turning it off remains available through the owner API without a password. Enabling it again requires
administrator authorization at the Mac. The UI decision is to keep control in Mac Preferences rather than offer a switch that can only turn it off.

**Hard limits**: server mode never enters the radar (it is not an agent), never changes the agent status item, never touches the screen lock / auto-login /
FileVault, can never be enabled remotely.

---

## Icon sizes (ICON-SIZE), a hard requirement (decided 2026-08-12, machine-checked)

The rule: no SF Symbol in the menu-bar app is declared below 12pt, and no icon is smaller than the text beside it; `check-design.sh` enforces the floor.
Why it became a machine check: the magnifier in every pane-browser search field, the rows
of 9pt chevron / eye / xmark in the popover: all "an icon smaller than the text next to it". Once or twice is an oversight; twenty-two places is
systemic: hands writing SwiftUI reach for a small number by reflex. So it is a rule plus a machine check, no longer left to discipline.

Rules (apply to every SF Symbol in the menu-bar app)

1. Icons are always SF Symbols; text characters are never used as icons (`⌕` `✕` `⚙` `▸` and the like).
   A text glyph's ink size has nothing to do with its point size: `⌕` at 13pt looks smaller than the 12pt placeholder text next to it,
   which is exactly the spot the commander pointed out. An SF Symbol's point size is its optical size.
2. **Minimum 12pt.** In any `Image(systemName:).font(.system(size: N))`, `N` must not be below 12.
   (Enforced by check-design.sh, see below.)
3. An icon must not be smaller than the text it accompanies. A labelled icon's symbol size ≥ the label's font size;
   the leading icon of an input field / toolbar takes 13pt (one step above 12pt body), because it has to be seen first.
4. A clickable icon's hit area is ≥ 22×22 (`.frame(width:height:)` + `.contentShape(Rectangle())`),
   decoupled from the visual size: the icon may be restrained, the hot zone may not.
  - The marker is a prefix, so matching must tolerate a prefix (fixed in v0.51.1, learned the hard way): `gtmux focus` finds the terminal tab by
    title-prefix matching, and `tab-alert` puts `● ` at the very front of the title, so on v0.50.0/v0.51.0 "clicking the waiting row in the menu bar
    doesn't jump", and only waiting rows broke (only they are marked), exactly the ones the user most wants to click. The fix goes beyond `●`:
    terminals add their own decorations too (Ghostty adds a glyph to background tabs that rang the bell), so matching should be tolerant by nature;
    `ghostty.TitleMatchesSession` strips the leading non-alphanumerics before comparing.
    Details and the two AppleScript traps are in `docs/TROUBLESHOOTING.md`.

5. Exemption: the status badge (`StatusBadge`). It is a shape we draw ourselves, its size dictated by §1's status-language table
   (the inline 9 to 11pt is deliberate, because it always sits against a larger identity avatar and is no standalone icon).
   **This is the only exemption**, and it must go through `StatusBadge`; no other hand-drawn small icon may be used to get around this rule.

The limits of the machine check (stated honestly): `check-design.sh` can only read the declared point size;
it cannot judge optical size, nor rules 3 and 4. It guards the rule-2 floor plus rule 1's known offending characters.
"Is this icon big enough here" is still a review judgement; the floor, though, no longer depends on memory.

## 18. Screenshot to an agent · menubar-screenshot-to-agent (2026-10-04)

One path from the menu bar for "show the agent this": capture a region, mark it, then copy
it or hand it with a note to an agent pane. Nothing touches a pane until Send.

- **Entry:** ⌥⌘4 (the ⌥⌘ family next to ⌥⌘G, shaped like the system's ⇧⌘4) and a
  `camera.viewfinder` button in the popover's header row. Preferences lists both hotkeys.
  The hotkey class dispatches by id, so the two keys never fire each other's action.
- **Permission:** Screen Recording is checked first. The first time, macOS shows its own
  prompt; after that, an alert says where the switch is, with Open System Settings. No
  capture happens without it.
- **Capture:** the palette closes. An open popover stays visible while the displays freeze and throughout selection, including the system fallback, so a region can include the menu itself. Selection clicks and Escape belong to the selector; cancellation or failure leaves the menu open with ordinary outside-click, Escape and status-item dismissal. A successful capture closes the menu before opening the editor; completion never reopens a dismissed menu. gtmux uses its own selector because the system's
  `screencapture -i` has no magnifier, so a corner could be placed only as precisely as the
  pointer could be seen. Every display is frozen first (ScreenCaptureKit, under the same Screen
  Recording permission), then shown full screen, a little dimmed, under a crosshair in brand
  cyan (§12's lit pane — brand, not a status) with guides across the display. Beside the
  pointer a loupe shows the 15 × 15 pixels under it, unsmoothed, the hot spot's pixel outlined
  in cyan; under the loupe, the pointer's position, or while dragging the selection's size in
  points. Drag selects a region on one display, cut from the frozen picture at full resolution
  (edges on the pixel grid), so what was selected is what was seen; a click selects nothing.
  Space switches to picking a whole window (the frontmost ordinary window under the pointer,
  highlighted), captured on its own without the windows over it or its shadow, as the system
  does. Esc cancels and leaves nothing behind. Several displays and mixed scales each get their
  own overlay at their own scale; the display under the pointer takes the keys. When the freeze
  cannot be made, the system selector runs instead. Not reproduced from the system tool: Space
  to move a selection while dragging, Shift / Option to lock an edge or grow from the centre.
  The editor opens only afterwards, so neither it nor the popover can be in the picture.
- **Editor:** a plain titled window on the screen under the pointer (not the palette's
  hide-on-resign panel: menus and the save sheet take focus). Its unified title bar carries
  the brand mark (§12) before the title **"gtmux shot"** (zh「gtmux 截图」; a bare "Screenshot"
  said nothing about whose window it was), the capture's size in pixels, the image Copy and Save hand out (`2880 × 1800 px`; it read `1440 × 900 · @2x`, points and a scale, until 1.0.91), and Copy
  and Save as icons only (the system's copy and save symbols; each names itself and its key in
  its tooltip and to VoiceOver), out of the drawing area. The capture sits as an object on a
  quiet backdrop (a step darker than the window), rounded and shadowed; the tools float over its
  top edge in one pill: arrow, line, box, oval, mosaic, text; three colours (user content, outside the
  status-colour rule); three widths (thin, medium, thick: one choice sets a line's stroke, a
  text mark's size and a mosaic's block size); undo and redo through the window's undo manager,
  so ⌘Z / ⇧⌘Z also work from the Edit menu. The line follows the pointer freehand, its points
  joined by curves; Shift while dragging makes it straight, a box a square and an oval a circle. A mosaic replaces the capture under its rectangle with blocks averaged from
  it (8 / 12 / 18 pt), opaque, so nothing under it can be read in the export; it covers marks
  drawn before it. While the canvas has focus (it does when the window opens) A / L / R / O / M /
  T pick a tool, 1 / 2 / 3 a colour and [ / ] a thinner or thicker width; in the note or a text
  mark those keys type. A line right under the capture's edge says so. The canvas
  draws the marks with the same code as the export, so what is on screen is what is copied,
  saved or sent. Initial placement prefers the capture's original point size and uses
  the display's usable frame, without an arbitrary 85% screen limit. The image and marks
  fit the actual canvas proportionally and grow or shrink with explicit window resizing;
  stored annotation coordinates and exported pixels do not change.
- **Drawing stays under the pointer:** the canvas is an AppKit view. The capture is a layer's
  contents, resampled when the display size or backing scale changes; a drag redraws only the marks view and
  publishes nothing to SwiftUI. (The SwiftUI canvas re-rendered the whole window and rescaled the
  full-resolution capture on every mouse event, and drawing lagged.)
- **Composer:** "Send to" and a target chip (agent mark, name, session/pane and status),
  followed by a native multiline note ("Message to <agent> (optional)") and a bottom-aligned
  Send button. Return inserts a newline; ⌘↩ sends through the same guarded action as the
  button, only when sending is available and no input-method composition is active.
  The note is a fixed 64 pt high and longer text scrolls: typing or showing status never
  moves the capture. The chip opens the agent-pane list, identifies the pane last typed in
  and marks waiting panes. Status stays in the target row, up to two lines with full text
  on hover; refusals and uncertain deliveries offer "Show the pane" (`gtmux focus`).
- **Copy / Save / Send:** one flattened export at the capture's pixel resolution; a text mark
  still being typed is committed first by all three. Copy Image is ⇧⌘C (⌘C stays text copy in
  the note) and puts PNG and TIFF on the pasteboard; Save opens a save panel named short and plainly
  gtmux's, `gtmux-shot-1004-210046.png` (month, day, time to the second);
  Send goes to the chosen pane through `gtmux send --json --message-file - --attach`.
- **Target:** the radar's agent panes. Default: the agent pane a terminal showed most
  recently (`viewed_at`), then the last target (pane and session), then the most recently
  active agent; a waiting pane is never the default. `viewed_at` is the last input in that
  terminal client, not window focus: a terminal looked at but not typed in counts for less.
- **Send safety:** the target (pane, session, name) is fixed when Send is pressed and the picker
  is disabled until the result. While sending, a centered brand delivery panel covers the whole content area over a blurred, inactive editor. It names the captured destination and says that terminal confirmation is pending. The note, annotations, target picker, Copy/Save and keyboard/undo routes are locked together; closing is disabled during delivery. Success stays locked until the existing automatic close; refusal or uncertainty restores editing without losing the note or marks. Receipt does not mean that the agent completed the task. The target is re-read just before sending: gone, or the same pane id in
  another session → "pick another"; an agent list that cannot be read → said so; waiting on the
  user → refused, because typed text and Enter could answer a permission prompt. `send
  --attach` asks again with the radar's own verdict plus an on-screen menu check, before the
  paste and before every Enter; that narrows the window, it does not close it. It errs toward
  refusing (an answered question whose tool runs silently can read as still waiting). When the
  refusal came after the paste, the status line adds that the note and path may already be in
  the agent's input box, to check before sending again.
  `send`'s draft guard and re-send interlock stand: a refused draft or a duplicate keeps the
  editor open with the reason. An unconfirmed delivery offers "Send Again" with a line that
  says to look at the pane first; there is no automatic retry.
- **Lifecycle:** the editor counts as open while its window exists, minimised or not; ⌥⌘4
  brings it back. The close after a successful send only closes the editor that sent.
- **Colour:** the export is sRGB; a Display P3 capture is converted, so very saturated colours
  can shift slightly.
- **Feedback:** one status line in the editor (no toast system exists): copied, saved,
  or the reason it was not sent. Sending and confirmed sent/queued states use the full-editor delivery panel (the window then closes).
  A copy is also confirmed where it was asked for: a check and "Copied" beside Copy in the
  title bar, in a slot of fixed width so nothing moves, gone after 2.5 s (a second copy
  restarts it), announced to VoiceOver without taking focus. A failed copy never shows it.
  The status line alone sat at the bottom of the window, far from the button (2026-10-05).

### Function icons across surfaces (2026-10-10)

Use the same visual metaphor for the same destination. Knowledge uses an open book
(`HQResourcePage.symbol = book` on Mac, `SIcon knowledge` on phone/iPad); the HQ banner
no longer uses a diamond. Route uses a globe, distinct from the server icon for Mac
identity/status. Keep native SF Symbols and the app's existing vector style; text-only
rows need no decorative icon. Tooltips and accessible labels name icon-only entries.
See [the icon inventory](ICON-PARITY-2026-10-10.md) for scope and verification.

### Paired-device labels and metadata (2026-10-10)

The paired-device row retains two lines: display name, then platform · address · last
seen. Its pencil opens a compact focused name editor with Save/Cancel and retained
input on failure. Only the Mac's master credential can rename an owner device. This
sets `nameIsCustom`, preserving authentication, scope and client information. Custom
labels bypass legacy-name cleanup. Generic browser labels read Browser, never browser.
Unknown metadata says “Client details unavailable”; reconnecting updates available
browser family/major/OS. An iPadOS client keeps a tablet icon even after renaming, and
Safari on an iPhone remains a browser icon. No Apple entitlement is added to assert a
user-assigned system name. The waiting section reads “Needs you / 需要你”, matching the
phone, iPad and Web. See SURFACES for the corresponding interaction audit.

### HQ matter workspace (2026-10)

The HQ card head now opens the native [HQ workspace](hq-workspace.md), replacing
its former direct Terminal jump. Terminal remains in the card context menu and
workspace toolbar. The card's disclosure/report rows select resources in the same
retained workspace; there is no separate reader window. The new workspace groups explicit goals, scoped conversation, participant
records and operation history; its state is distinct from the agent radar state.
The workspace document governs its sidebar, left/right conversation, identity,
delivery/draft guards, source bounds and first-batch surface disposition. The older
paragraphs describing an unchanged head/jump are superseded by this entry.

## Server access history
Preferences → paired devices → Access history opens a bounded read-only window over the shared CLI projection. Compact date-grouped log rows show local time, device, operation/target and HTTP result, with full identity and source metadata inline; dates follow the UI language. Refresh/pagination failures preserve loaded records. See [recording and permission boundaries](server-access-audit.md).

Access history offers Logs/Sources and exact device, operation and outcome filters. Full pairing IDs distinguish same-name devices; device summaries open their matching log. Incremental summaries state when earlier pages remain, and counts describe recorded sampled activity. Native controls share the core filter vocabulary; stale query replies cannot replace the selected view.

The default history, source options and counts contain identified external access only. Verified paired clients remain external behind loopback proxies; local tools and unidentifiable history remain in diagnostic ranges. The baseline CLI query requires an external-origin echo, so old mixed-history output cannot be presented as external access. Recording rules opens a labelled, keyboard-accessible popover explaining coverage, sampling, retention and request acceptance.


### Usage scope and compact breakdown (2026-10-20)

Phone and Mac use Limits & balances → Output tokens → Sessions. Current provider capacity remains primary; historical quota bars, source gaps, recorded plan identifiers and observation times move into the adjacent History & sources disclosure, closed by default and still inspectable. The output chart owns a compact agent table with shared Today / Last 7 days columns and states its coverage: conversations recorded by the connected machine, not a bill or provider quota percentage. Monetary amounts retain currency and precision; unavailable never means zero. A lone ordinary quota is not repeated as a lead summary; alerts remain prominent. See [research and limits](usage-presentation-research.md).

### Menu footer hierarchy (2026-10-29)

Local workspace, new session, environment checks and remote access share the 12pt system action face. Version remains secondary metadata. The local workspace uses `macwindow`; remote access retains its network/globe identity.

### Terminal order polling and storage diagnostics

Tab-order snapshots use a bulk Ghostty property read with a four-second process deadline and a shared-budget legacy fallback. The menu bar gives this background task a six-second outer bound, one in-flight query and retries from 12 seconds up to five minutes. The first failure, changed cause and five-minute summaries retain counts; only a verified successful save records recovery. Empty/degraded snapshots preserve the last saved order. Logs carry safe reasons and counts, never terminal titles or script output.

Doctor measures logical file sizes for working state, retained release/recovery files and reports separately, without following symlinks; these are distinct from volume available space. Existing footprint thresholds apply to working state; a large retained archive is informational. Large working state names its largest measured item. Unreadable paths are reported as incomplete rather than healthy. This measurement never deletes retained files or changes their access.

### Incoming relay and control-plane JSON

Push relay and tunnel control-plane request bodies have a 64 KiB byte budget before JSON decoding; the deployed Standard coordinator retains its stricter 4 KiB limit for provisioning/recovery. Worker consumers share `shared/worker-json.mts`; the Go reference relay uses `http.MaxBytesReader`. Both count the stream even when `Content-Length` is absent or misleading. Requests require a single object; malformed or wrong-root input returns 400, oversized input 413. Public Direct server listing keeps its explicit empty-body request. Invalid string fields are rejected before KV/provider work. Authentication remains ahead of body reading where the endpoint requires a bearer or registration gate. Missing relay credentials fail closed with 503 while health remains available. The reference Go listener bounds header/body reads and provider calls. These changes do not alter configured clients' grants, remote-access audience, device pairing or APNs environment.

### Restore invocation and screenshot preflight

The menu-bar app explicitly identifies restore as an application invocation, so inherited TMUX markers cannot masquerade as a nested interactive terminal. Ordinary nested CLI restores stay refused; socket selection and additive restore semantics are retained. Detached sessions are described as opening in Terminal, with current sessions preserved. Restore runs off-main with bounded completion and visible failure feedback. Screenshot preflight and attachment guards reuse a fresh target-pane radar projection rather than repeatedly enumerating unrelated histories; waiting, draft and session-name protections remain.

### Screenshot receipt timing (2026-11-04)

After confirmed sent/queued delivery, announce the receipt and close that exact editor after 180ms instead of 1.2s. Failure or uncertain delivery keeps the recoverable editor. The existing blurred capture remains visible beneath a subtle translucent tint; only the centered status card uses material. Reduce Transparency retains an opaque fallback. No timer may dismiss a newer editor.

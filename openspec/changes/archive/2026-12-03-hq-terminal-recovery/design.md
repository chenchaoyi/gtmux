# Design: HQ Terminal Recovery and Prompt/Draft Guard Accuracy

## 1. Inline Bracketed Choice Prompt Parsing (`internal/prompt`)

Antigravity CLI renders an inline rating/choice bar at the bottom of the screen that replaces the normal boxed composer:

```text
 How's the CLI experience so far? Help us improve:
 [1] Good  [2] Fine  [3] Bad  [0] Skip

? for shortcuts                                    auto · Gemini 4 Neon · high
```

We add `parseInlineBracketOptions(lines []string) []Option` as a secondary parser when vertical numbered menus are absent:
- Scans bottom-up within the last 8 non-empty lines (skipping footer hints like `? for shortcuts`).
- Aborts immediately if a bare composer prompt (`>`, `❯`, `›`) appears BELOW the candidate line (proving the prompt was already dismissed).
- Matches lines composed exclusively of 2..9 `[N] Label` items (where `N` is a single digit `0..9`, digits are unique, items are separated by 2+ spaces, and each label is 1..24 runes without Markdown link syntax `(http...` or sentence-ending prose punctuation).
- Requires a non-empty prompt/question line immediately above (excluding horizontal rules and bare prompts).

## 2. Guarding `splitByPrompt` Against Historical Prompts (`internal/dispatch`)

When a boxed agent hides its composer to display a modal/survey, the last `────` on screen is a turn divider, and the `> ...` line below it is the ALREADY-SUBMITTED previous prompt. `splitByPrompt` previously stopped at the first blank line and returned that historical prompt as a live draft regardless of what sat below the blank line.

Now `splitByPrompt` inspects non-empty lines below the blank separator (`lines[end:]`):
- Compact status footer lines (1–2 lines like `? for shortcuts`, `context left`, `shift+tab`, `esc to interrupt`, `auto · ...`) are tolerated as real no-box footers (preserving Codex).
- If the tail contains >2 non-empty lines, or contains clear turn-output markers (`○ `, `● `, `⚠ `, `✦ `, `⟣ `, `Error ID:`) or an inline bracketed option prompt, the candidate `> ...` line is historical transcript, so `splitByPrompt` returns `("", "", false)`.

`draftBlocked` and `Reach` also consult `prompt.WaitingOptions` even when `!structured`:
- `draftBlocked` returns `StateRefusedWaiting` (`EvidenceMenuOpen`) instead of either misclaiming `draft-present` or blindly pasting text into an active survey/menu.
- `Reach` returns `ReachWaiting` (`"waiting"`), allowing `gtmux doctor` and `slowtick` to report that HQ is waiting on an on-screen prompt rather than holding an unsent draft.

## 3. Mobile Recovery Surface (`LiveTerminalModal`, `HQScreen`, `SendFailedBar`)

- **`LiveTerminalModal`**: Self-contained `pageSheet` modal displaying live colored pane output (`NativeTerm`) polled at 1.5s while visible, a Refresh action, and a compact interactive key strip (`Esc`, `Ctrl+U`, `Ctrl+C`, `0`, `↑`, `↓`, `Enter`, `q`) routed through `useTerminalKeys`.
- **`HQScreen`**:
  - Adds `usePaneInteraction` + `useTerminalKeys` + `SessionInteractionCard` when `live.status === 'waiting'`.
  - Adds `onTerminal` to `SessionToolsMenu` so the user can inspect HQ's live pane at any time.
  - Passes `onViewTerminal={() => setTerminalOpen(true)}` to `SendFailedBar`.
- **`SendFailedBar`**:
  - For screen-state failures (`draft`, `asking`, `unavailable`, `unconfirmed`), renders a `Terminal` / `查看终端` button when `onViewTerminal` is supplied.
  - On `DetailScreen`, `onViewTerminal` switches directly to `Terminal` mode (`pickMode('terminal')`).

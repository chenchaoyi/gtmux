# Proposal: HQ Terminal Recovery and Prompt/Draft Guard Accuracy

## Why

On a live Antigravity CLI (`agy`) HQ pane (`%33`), an inline CLI feedback survey (`How's the CLI experience so far? Help us improve: / [1] Good  [2] Fine  [3] Bad  [0] Skip`) temporarily replaced the boxed composer. That exposed two compounding failures:

1. **False-positive "unsent draft" classification**: Because `internal/prompt` did not recognize single-line bracketed choice prompts (`[1] ... [2] ... [0] ...`) and `internal/dispatch.SplitInputRegion`'s `splitByPrompt` fallback did not reject historical submitted prompt lines (`> ...`) that already had full agent turn output below them, gtmux misread the previous turn's submitted prompt as an unsubmitted draft. That blocked HQ wakes for hours, reported a misleading "unsent draft" message in `gtmux doctor` and `POST /api/send`, and failed to surface the survey as a waiting prompt.
2. **No escape hatch on HQ mobile**: On `HQScreen`, there was no `SessionInteractionCard` for waiting HQ prompts, no way to inspect HQ's live tmux terminal screen when HQ was idle/errored/blocked, and `SendFailedBar` showed only *"Unsent draft on Mac. Resolve it and try again."* without a way to view the live terminal screen or send recovery keys (`0`, `Esc`, `Ctrl+U`, `q`) from the phone.

## What Changes

- **Prompt & draft guard accuracy (`internal/prompt`, `internal/dispatch`, `internal/app`, `internal/hq`)**:
  - Recognize bottom-of-screen inline bracketed single-digit choice prompts (e.g., `[1] Good  [2] Fine  [3] Bad  [0] Skip`) in `prompt.ParseOptions` and `prompt.WaitingOptions`, supporting digit `0` as well as `1..9`.
  - Reject historical submitted prompt lines in `dispatch.splitByPrompt` when non-footer turn output (agent replies, tool calls, errors, or inline prompts) appears below the blank separator.
  - Detect active waiting menus via `prompt.WaitingOptions` in `dispatch.draftBlocked` and `dispatch.Reach` (`ReachWaiting`) even when the composer box is hidden/replaced, reporting the real waiting-prompt cause in `gtmux doctor` and `slowtick` instead of a phantom draft.
- **Digit `0` support across terminal key controllers**:
  - Allow digit `0` (`0..9`) in mobile `terminalKeys.ts` and Web `terminal-keys.js` so `[0] Skip` works as a one-tap reply choice.
- **Mobile HQ & SendFailedBar terminal recovery (`mobileapp`)**:
  - Wire `SessionInteractionCard` (via `usePaneInteraction` + `useTerminalKeys`) into `HQScreen` so waiting HQ prompts and surveys can be answered in one tap directly inside HQ Chat.
  - Add a modular `LiveTerminalModal` (reusing `NativeTerm`, `useTerminalKeys`, and `useModalEscape`) with live pane polling and quick recovery keys (`Esc`, `Ctrl+U`, `Ctrl+C`, `0`, `↑`, `↓`, `Enter`, `q`), reachable anytime from HQ's `SessionToolsMenu` (`Terminal` / `终端画面`).
  - Add an optional `onViewTerminal` action (`Terminal` / `查看终端`) on `SendFailedBar` for screen-state refusals (`draft`, `asking`, `unavailable`, `unconfirmed`), wired to open `LiveTerminalModal` on `HQScreen` and switch to Terminal mode on `DetailScreen`.

## Surfaces

- **Terminal**: `internal/prompt`, `internal/dispatch`, `internal/app/doctor.go`, `internal/hq/slowtick.go` accurately distinguish inline waiting prompts from unsubmitted drafts and report `waiting` instead of phantom `draft`.
- **Menu bar (macOS)**: Benefits automatically from `gtmux options` / `radar` waiting detection on inline bracketed prompts without separate UI changes.
- **Phone (iOS & Android)**: `HQScreen` gains `SessionInteractionCard` + `Terminal` entry in `SessionToolsMenu` + `LiveTerminalModal` with recovery keys; `SendFailedBar` offers `View terminal` on both `HQScreen` and `DetailScreen`; `terminalKeys.ts` supports digit `0`.
- **iPad**: Shares `HQScreen`, `LiveTerminalModal`, `SessionInteractionCard`, and `SendFailedBar` inside adaptive `SplitShell` / `pageSheet` presentation.
- **Web**: `internal/server/web/terminal-keys.js` supports digit `0` so `[0] Skip` choices work on Web approval cards too.

# Session Review Flag / Unread Marker

## Why
Agent status in gtmux (`waiting`, `working`, `idle`) is fully automatic. When several sessions finish while the user is away or focused elsewhere, all of them drop into `idle` together — making it easy to forget which completed sessions have not actually been inspected yet, or which ones need a later manual pass (e.g. diff review or follow-up prompt).

Benchmarking Rex's `Mark as Unread` (`⌥⌘U`) highlights how a lightweight human-attention marker bridges the gap between automated agent liveness and human review state.

## What Changes
- Introduce a host-persisted, cross-surface **Needs Review / Unread** marker on agent panes/sessions, distinct from automatic agent status (`waiting`/`working`/`idle`).
- Support two complementary triggers (exact default policy to be finalized before implementation):
  1. **Manual toggle**: mark or clear any pane as unread / needs-review from CLI, macOS menu bar, Web, iPhone, or iPad.
  2. **Automatic "finished unseen" trigger (optional / configurable)**: automatically mark a pane as unread when an agent transitions from `working` to `idle` while unfocused/unattended, and clear automatically when the user views or focuses the pane (or replies to it).
- Expose unread state through Go core (`internal/radar` + `gtmux serve` HTTP/SSE API) so all surfaces stay in sync without polling logs or duplicating state.

## Open Design Questions
1. **Auto-mark vs Manual-only**: Should completed unattended turns (`working → idle`) automatically become `unread` (like an inbox where reading clears it), or should `unread` be strictly manual-only (or both: auto-unread on finish + manual pin/mark-unread)?
2. **Clear semantics**: Does opening a pane in Mobile/Web or focusing it in macOS/Ghostty clear `unread` immediately, after a short dwell (e.g. 2s), or only via explicit action / user reply?
3. **Radar placement**: Should unread `idle` sessions sit in a lightweight collapsible section between `Waiting` and `Working`/`Idle` (e.g. "Needs review" / "待回看"), or stay in `Idle` with a prominent dot + filter chip?
4. **HQ / Notification interaction**: Should unread markers stay strictly human-side UI state (never waking HQ or firing extra push notifications), or should HQ's situation board optionally see long-unreviewed finished sessions?

## Surfaces
- **CLI / terminal**: `gtmux agents` displays the unread indicator; add a lightweight verb/flag (or `gtmux agents --unread` / mark command) to toggle and filter review flags.
- **macOS menubar**: Show unread indicator in popover & desktop workspace, support context-menu toggle and keyboard shortcut (`⌥⌘U` or aligned shortcut), and sync clear-on-focus if auto-clear is chosen.
- **phone (iOS / Android)**: Show unread badge/section on Radar, support swipe-row toggle and quick "Mark read / Mark unread" action in Detail header.
- **iPad**: Same Radar/Detail unread affordances inside the split workspace sidebar and detail header.
- **Web**: Same unread indicator, filter/section behavior, and toggle action; guest share links remain read-only and never see or mutate owner review flags.

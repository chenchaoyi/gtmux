# Session Review Flag / Unread Marker

## Why
Agent status in gtmux (`waiting`, `working`, `idle`) is fully automatic. When several sessions finish while the user is away or focused elsewhere, all of them drop into `idle` together — making it easy to forget which completed sessions have not actually been inspected yet, or which ones need a later manual pass (e.g. diff review or follow-up prompt).

Benchmarking Rex's `Mark as Unread` (`⌥⌘U`) highlights how a lightweight human-attention marker bridges the gap between automated agent liveness and human review state.

## What Changes
- Introduce a host-persisted, cross-surface **Needs review / Unread** marker (`needs_review`, `review_source`, `review_at`) stored per pane in `review-flags/<pane>`, distinct from automatic agent liveness (`waiting`/`working`/`idle`).
- **Dual-track trigger (`1A`)**:
  1. **Auto-unread (`source: "auto"`)**: Automatically set when a non-supervisor (`role != "supervisor"`) agent completes a turn (`working → idle` with worked duration `>= 3s` to filter blips) while unfocused/unattended (`!tmux.Attended(pane)`). Never downgrades an existing `"manual"` flag to `"auto"`.
  2. **Manual flag (`source: "manual"`)**: User can explicitly mark or clear any pane (including HQ if explicitly toggled) from CLI, macOS menu bar, Web, iPhone, iPad, or Android.
- **Clear semantics (`2A`)**:
  - `auto_clear`: Clears only `"auto"` flags (never clears `"manual"` flags). Fired automatically when viewing the pane in Mobile/Web, focusing via `gtmux focus` or macOS menu bar click, when host sampling observes local `tmux.Attended(pane)` becoming focused, when sending a new instruction (`UserPromptSubmit` hook / `POST /api/send` / `gtmux send`), or when a pane transitions back into `working`.
  - `clear`: Explicit user "Mark as read / 标为已看" clears both `"auto"` and `"manual"`.
  - `clear_all`: Explicit user "Clear all / 全部已看" clears all review flags on the host.
  - `mark`: Explicit user "Mark as unread / 标为待回看" sets `"manual"`, persisting across view/focus until explicitly cleared.
- **Radar placement (`3A`)**:
  - Render a dynamic collapsible **"Needs review" / "待回看"** section directly between **Waiting (`等待输入`)** and **Working (`运行中`)** on macOS, Web, iPhone, iPad, and Android.
  - Hidden completely at 0 items (zero visual noise).
  - Lifts non-waiting/non-working (`idle` / `running`) panes with `needs_review == true` out of `Idle` into `Needs review` (sorted by `review_at` descending) so no pane appears twice; `waiting` and `working` panes remain in their liveness sections with a subtle bookmark/dot badge if flagged.
  - Section header includes a compact **"Clear all" / "全部已看"** action.
  - Distinct visual indicators: `"auto"` renders a crisp teal/blue accent dot (never red/amber); `"manual"` renders a crisp vector bookmark icon (`>= 14px` SVG stroke on Web/Mobile, SF Symbol `bookmark.fill` on macOS).
- **Strict HQ / Notification / Guest boundaries (`4`)**:
  - Strictly human-side cross-surface reading state: never emits HQ wake events, never triggers push notifications, and never touches HQ board/tasks.
  - Strictly owner-only: `POST /api/review-flag` returns `403 Forbidden` for `scopeGuest`, and guest `GET /api/agents` responses strip `needs_review`, `review_source`, and `review_at`.

## Surfaces
- **CLI / terminal**: `gtmux agents` renders an unread indicator and adds `--unread`, `--mark-unread %pane`, `--mark-read %pane`, and `--clear-all-unread`; `gtmux focus %pane` and `gtmux send` automatically fire `auto_clear`.
- **macOS menubar**: Popover (`MenuView`) renders dynamic collapsible "Needs review" / "待回看" section between Waiting and Working with "Clear all", distinct auto-dot vs manual `bookmark.fill` badge, context-menu toggle ("Mark as unread" / "Mark as read"), and automatic `auto_clear` on clicking/focusing an auto-unread row.
- **phone (iOS / Android)**: Shared `RadarPanel` renders the dynamic collapsible "Needs review" / "待回看" section between Waiting and Working with "Clear all", distinct auto-dot vs `>= 14px` SVG bookmark icon, long-press action sheet toggle, and `DetailScreen` header bookmark toggle + automatic `auto_clear` on opening an auto-unread pane (graceful `404`/`405` legacy fallback).
- **iPad**: Inherits the exact same `RadarPanel` (sidebar) and `DetailScreen` (detail header) review-flag section, indicators, long-press toggle, header toggle, and auto-clear behavior inside `SplitShell`.
- **Web**: Owner mode renders the dynamic collapsible "Needs review" / "待回看" section between Waiting and Working with "Clear all", distinct auto-dot vs `>= 14px` SVG bookmark icon, per-row/detail toggle, and `auto_clear` on viewing an auto-unread pane; guest share links remain read-only and never see or mutate owner review flags.

# Mobile Pane Swipe and Waiting Queue Navigation

## Why
When multiple agents are waiting for approval or running in sibling panes on mobile, reviewing or approving each one currently requires backing out to the Radar list and tapping into the next pane.

Rex handles multi-pane desktop layouts on small screens by letting users swipe fluidly between panes without leaving the detail context. For gtmux's agent-centric workflow, combining fast sibling-pane switching with a direct "Next waiting" triage jump turns 3 consecutive mobile approvals from 6+ taps into 2 effortless gestures.

## What Changes
- Add quick in-detail navigation between panes on mobile (`DetailScreen`) without returning to Radar:
  - One-tap **"Next waiting"** / **"下一个待处理"** jump chip when other agents are waiting (especially right after submitting an approval/reply).
  - Horizontal swipe or header pager affordance to cycle between panes within the same tmux session/window (or the current filtered Radar list), carefully avoiding conflicts with iOS edge-back swipe and horizontal terminal/code scrolling.
- Refine the terminal quick-key accessory bar for both touch and external hardware keyboard ergonomics.

## Open Design Questions
1. **Navigation order**: Should swiping/cycling move through **sibling panes in the same tmux session**, or through **the current Radar queue** (e.g. waiting → unread → working)?
2. **Gesture conflict safety**: Given `DetailScreen` already contains horizontal code/diff scroll views, iOS edge-back swipe, and terminal copy selection, should switching be triggered via **header swipe + prev/next pills** (zero scroll conflict) rather than full-body horizontal paging?
3. **Auto-advance after approval**: After tapping a quick-approval option (`1/2/3`) on a waiting agent, should we show a subtle `"Next waiting (2) →"` pill or stay put silently?

## Surfaces
- **CLI / terminal**: Not applicable (mobile touch navigation enhancement).
- **macOS menubar**: Not applicable for touch gestures; desktop workspace already supports sidebar pane switching and command palette.
- **phone (iOS / Android)**: In-detail quick pane switcher / header swipe and "Next waiting" triage pill on `DetailScreen`.
- **iPad**: Consistent "Next waiting" shortcut and keyboard navigation in SplitShell without conflicting with the persistent sidebar.
- **Web**: Optional keyboard shortcut parity (`J`/`K` or next-waiting jump) evaluated during design review; touch swipe not required.

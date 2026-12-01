# Proposal: HQ Tracking Closure Discipline and On-Hold Grouping

## Why

In live HQ workspaces, long-lived `hold=external` and `hold=paused` matters accumulate inside the active "Following" (`正在跟进`) list — e.g. 29 held/paused matters drowning out 1 genuinely active matter. Two root causes drive this:

1. HQ playbook `workspace.md` treats optional personal device verification as mandatory forever, silently rolling `next_check` forward indefinitely without closing delivered or release-superseded work.
2. Backend projections and all three UIs (macOS, Mobile, Web) bucket every `state == "open"` matter into one flat "Following" list instead of separating active work from held/paused external waits.

## What Changes

- Track `since` and `extensions` on `GoalHold` in `internal/hqworkspace`, surface deterministic `closure_audit` signals when an external hold reaches ≥2 extensions or ≥7 days, and separate held `open` matters into `overview.on_hold` instead of `overview.following`.
- Upgrade HQ playbook to v73 (`en` + `zh` `workspace.md`) with clear delivery-completion criteria, superseded-release closure, and a hard cap on silent external-hold extensions.
- Split active "Following" (`正在跟进`) from a default-collapsed "On hold" (`等待与暂缓`) section across macOS, Mobile (iOS/iPad/Android), and Web.

## Surfaces

- **Terminal / CLI**: `internal/hqworkspace` hold tracking (`since`, `extensions`, `closure_audit`, `overview.on_hold`) and HQ playbook v73 (`en`/`zh` `workspace.md`).
- **macOS Menubar**: `HQWorkspaceModels`, `HQWorkspacePresentation`, `HQWorkspaceStore`, `HQWorkspaceSidebar`, and `HQOverviewModel` separate held open matters into default-collapsed `On hold` (`等待与暂缓`) with distinct status labels.
- **Phone (iOS / Android)**: `HQOverview`, `hqWorkspaceModel`, and `hqWorkspace.ts` separate active `Following` from default-collapsed `On hold` with distinct status labels and active counts.
- **iPad**: Shares Mobile `HQOverview` and `hqWorkspaceModel` split and default-collapsed `On hold` disclosure.
- **Web (Browser mirror)**: `hq-matter.js` splits `Following` from a default-collapsed `<details>` `On hold` (`等待与暂缓`) group with distinct status labels.

## Capabilities

- `hq-workspace`
- `supervisor-agent`

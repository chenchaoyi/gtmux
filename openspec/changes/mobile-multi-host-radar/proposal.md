# Mobile Multi-Host Unified Radar and Quick Switcher

## Why
Today the macOS menu bar and Web client let users switch seamlessly between their local host and paired remote hosts (`/api/remotes`) via a top server-chip bar. On mobile (`mobileapp/App.tsx`), however, only one server (`activeUrl`) is mounted at a time; checking another Mac or Linux VPS requires opening `ServersScreen`, tapping another row, and waiting for a full `AgentsProvider` remount.

Rex's iOS app lets users browse live sessions across all connected hosts in one place and filter by host. Reusing gtmux's existing owner-only `/api/remotes` hub proxy (plus locally paired servers) can bring the same effortless multi-host awareness to iPhone, iPad, and Android.

## What Changes
- Add a compact top **host switcher pill bar** on mobile Radar (matching macOS `MenuView` and Web) showing the active server plus paired remotes (and/or other paired servers on the phone) with per-host waiting counts and online status dots.
- Evaluate an optional **"All hosts"** aggregated Radar view that merges waiting/working agents across reachable hosts with a host badge per row, allowing direct tap-through to any remote pane without manual server switching.

## Open Design Questions
1. **Topology source**: Should mobile multi-host aggregate **the active host's `/api/remotes` proxy** (matching macOS/Web, zero extra mobile tunnel connections needed), **all owner servers paired directly on the phone**, or unify both deduplicated by `serverId`?
2. **Scope of v1**: Start with **instant top switcher chips + live waiting badges** (fast switch, single active SSE stream), or build full **simultaneous multi-host aggregated Radar**?
3. **Battery & background cost**: How should reachability and waiting-count polling throttle on cellular/background so multi-host visibility does not drain battery or spam unreachable hosts?

## Surfaces
- **CLI / terminal**: Reuses existing `gtmux remotes` registry and `/api/remotes` API; no breaking CLI changes.
- **macOS menubar**: Already provides top server switcher chips; keep visual terminology and waiting-badge semantics aligned with mobile.
- **phone (iOS / Android)**: Top host switcher chips (and optional All-hosts aggregated Radar view) with per-host waiting counts and seamless pane open.
- **iPad**: Same multi-host chips in the SplitShell sidebar header so iPad users can monitor multiple machines side-by-side.
- **Web**: Already supports server switching via `/api/remotes`; align any new "All hosts" summary conventions if adopted.

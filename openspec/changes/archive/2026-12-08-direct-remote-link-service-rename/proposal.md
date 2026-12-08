# Direct Remote-Link Subcommand and Service Rename

## Why

The always-on Direct remote-access service currently uses the hidden subcommand `gtmux tunnel-client` and the user-service label `com.gtmux.selftunnel`. Renaming them to `gtmux remote-link` and `com.gtmux.remotelink` aligns process arguments and background service names with the Direct remote-link role while keeping existing hosts working smoothly across updates.

## What Changes

- Add `remote-link` as the primary hidden Direct client subcommand (`gtmux remote-link --port <n>`) and retain `tunnel-client` as a backward-compatible hidden alias.
- Rename the Direct user-service label (macOS LaunchAgent and Linux systemd user unit) to `com.gtmux.remotelink` for new installations while keeping read-side, teardown, doctor, storage maintenance, and menu-bar compatibility with legacy `com.gtmux.selftunnel`.
- Automatically and safely migrate legacy `com.gtmux.selftunnel` services (and any `com.gtmux.remotelink` service still invoking `tunnel-client`) during `gtmux update`, preserving the configured port, valid installed executable path, and active/inactive state without leaving duplicate services.
- Update remote-access design, troubleshooting, and storage maintenance documentation to reference `remote-link` and `com.gtmux.remotelink` alongside legacy migration notes.

## Surfaces

- `terminal`: hidden CLI subcommand `remote-link` (with `tunnel-client` alias), `gtmux tunnel --backend self --service` / `--unservice` / `--status`, `gtmux serve --service` / `--unservice`, `gtmux update` automatic migration, and `gtmux doctor` service checks.
- `menubar`: `RemoteAccess` LaunchAgent ground-truth detection recognizes both `com.gtmux.remotelink.plist` and legacy `com.gtmux.selftunnel.plist` so Anywhere/Direct state remains accurate before and after migration.
- `phone`: no protocol or UI changes; paired phones continue reaching the host through the same Direct URL and `/api/addresses`.
- `iPad`: no protocol or UI changes; paired iPads continue reaching the host through the same Direct URL and `/api/addresses`.
- `Web`: no protocol or UI changes; web clients continue connecting over the same serve/Direct route.

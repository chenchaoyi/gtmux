# Design: Direct Remote-Link Subcommand and Service Rename

## Subcommand Dispatch and Alias

- `internal/app/app.go` dispatches `case "remote-link", "tunnel-client":` to `cmdSelfTunnelClient(args)`.
- Both `"remote-link"` and `"tunnel-client"` are registered as hidden internal commands in `scripts/check-design.sh` (`HIDDEN`) and `internal/app/help_test.go` (`notYourCommands`).

## User-Service Label and Backward Compatibility

- Primary constant: `selfTunnelAgentLabel = "com.gtmux.remotelink"`.
- Legacy constant: `legacySelfTunnelAgentLabel = "com.gtmux.selftunnel"`.
- New Direct installations (`tunnelSelfServiceInstall`) write `com.gtmux.remotelink` invoking `[selfPath(), "remote-link", "--port", <port>]` with `state.CapturePath("tunnel")`, and retire both `com.gtmux.tunnel` and legacy `com.gtmux.selftunnel`.
- Teardown and mode switches (`tunnelServiceInstall`, `serveServiceInstall`, `serviceRemoveAll`) always stop and remove both `com.gtmux.remotelink` and legacy `com.gtmux.selftunnel`.
- Read-side helpers (`tunnelBackend`, `serviceInstalled`, `alreadyServingTunnel`, `tunnelServiceStatus`, `selfTunnelRunning`, `restartSelfTunnel`) recognize either label so un-migrated hosts keep functioning.
- Doctor and storage maintenance (`doctor_purpose.go`, `doctor_layout.go`, `doctor_storage_workflow.go`, `doctorplatform_other.go`, `internal/state/storage_service_profiles.go`, `internal/userservice/storage_launchd.go`) include both `com.gtmux.remotelink` and `com.gtmux.selftunnel`, and `storageProfileArguments` accepts both `"remote-link"` and `"tunnel-client"` for both labels.
- macOS menu-bar app (`macapp/Sources/GtmuxBar/RemoteAccess.swift`) derives Direct mode when either `com.gtmux.remotelink.plist` or `com.gtmux.selftunnel.plist` exists.

## Smooth Migration in `gtmux update`

`restartServeAgents()` keeps restarting loaded `com.gtmux.serve`, then reconciles the Direct service:

1. If legacy `com.gtmux.selftunnel` is installed/loaded, or `com.gtmux.remotelink` is installed and still invokes `tunnel-client`:
   - Acquire `lockRemoteServices()` (if busy, fall back cleanly to restarting whichever Direct label is currently loaded and report clearly).
   - Parse the existing service file (macOS XML plist `ProgramArguments` or Linux systemd `# gtmux-spec:` / `ExecStart`) for the configured `--port` (validating `1..65535`, falling back to `defaultServePort` `8765`) and executable path `args[0]`.
   - Preserve `args[0]` when it is an absolute, clean path to an existing regular executable named `gtmux` (e.g. `Gtmux.app/Contents/MacOS/gtmux` or `~/.local/bin/gtmux`), falling back to `selfPath()`.
   - Record `wasLoaded := serviceLoaded(selfTunnelAgentLabel) || serviceLoaded(legacySelfTunnelAgentLabel)`.
   - Write `com.gtmux.remotelink` first before removing legacy `com.gtmux.selftunnel`. If writing fails, leave legacy untouched and fall back to restarting active service.
   - Unload (if loaded) and remove legacy `com.gtmux.selftunnel` before loading `com.gtmux.remotelink`.
   - Load `com.gtmux.remotelink` only when `wasLoaded` is true; never start an inactive service. If loading the new service fails, roll back to the previous legacy definition and reload it when it was loaded.
   - Report clear EN/ZH migration status.
2. If `com.gtmux.remotelink` is already current and loaded, restart it via `serviceManager().Restart(selfTunnelAgentLabel)`.

# Tasks: unified-cross-platform-settings

- [ ] 1. Record and commit sealed test design in `docs/test/designs/unified-cross-platform-settings.json`.
- [ ] 2. Implement Web Settings upgrades (`index.html`, `app.js`, `style.css`) — language switcher, default mode, connection summary, reset feedback, document-level Escape & resize re-anchor, generalized scroll-spy.
- [ ] 3. Implement CLI `gtmux config` grouped overview (`internal/app/configcmd.go`).
- [ ] 4. Implement macOS Menubar Settings overhaul (`Preferences.swift`, `Settings.swift`, `AppDelegate.swift`, `RemoteAccessControls.swift`, `NotificationPreferences.swift`, `PairStore.swift`, `ShareStore.swift`, `ServerModeStore.swift`, `MenuView.swift`, `DiagnosticsWindow.swift`).
- [ ] 5. Implement Mobile Settings UX overhaul (`SettingsScreen.tsx`, `SettingsRow.tsx`, `ManageMacScreen.tsx`, `RouteScreen.tsx`, `DiagScreen.tsx`, `AccessHistoryScreen.tsx`, `ServersScreen.tsx`, `testIds.ts`).
- [ ] 6. Add and run tests (`SET-UX-001`–`SET-UX-004`) across Go, Web, macOS, and Mobile; update `implementations.json`, refresh & validate test design, archive OpenSpec, run full local gates, and open PR.

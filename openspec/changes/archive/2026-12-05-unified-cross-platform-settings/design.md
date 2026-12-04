# Design: Unified Cross-Platform Settings UX Overhaul

## 1. Web Settings (`internal/server/web/`)
- Preserve the 3-button left navigation (`settings-nav-appearance`, `settings-nav-chat`, `settings-nav-terminal`) and `<= 480px` compact popover height so narrow `320px` viewports keep >=44×44 touch targets and all existing Playwright assertions pass.
- Add `gtmux.lang` (`system` | `en` | `zh`) inside Appearance section; changing it recalculates `ZH`, `LABEL`, re-runs `labelChrome()`, re-labels dynamic chrome, and re-renders active views without reloading the page.
- Add `#default-mode-sel` (`chat` | `term`) inside Chat section bound to `gtmux.paneMode`; `#settings-reset` restores `gtmux.lang`, `gtmux.paneMode`, appearance, return-sends, and font/size with a brief `#settings-reset-status` confirmation.
- Add `#settings-conn-summary` inside `#settings-connection-actions` showing current host and role (`Owner` / `Guest`).
- Attach a document-level `Escape` keydown listener and window `resize` re-anchor while `#settings` is open; generalize scroll-spy bottom fallback to the last `fieldset`.

## 2. CLI `gtmux config` (`internal/app/configcmd.go`)
- Bare `gtmux config` and `gtmux config list`/`show` print a grouped human-readable summary of effective settings (`lang`, `agent-proxy`, `tab-alert`, `debug`, `snapshots`) plus `configPath()` and a `--help` hint. `gtmux config --help` / `-h` prints full grouped usage.

## 3. macOS Menubar Settings (`macapp/Sources/GtmuxBar/`)
- Introduce `enum PreferencesTab: String, CaseIterable` (`.general`, `.remote`, `.notifications`, `.diagnostics`) presented as a top segmented bar inside `PreferencesView`, keeping `Form { ... }.formStyle(.grouped)` clean and focused per tab.
- Widen window to `540×580` (`minSize: 500×480`, `maxSize: 640×860`, `[.titled, .closable, .resizable]`), titled `gtmux Settings` / `gtmux 设置`, updating live via `.onChange(of: l10n.mode)`.
- Add `PreferencesController.refreshNonce` (via a tiny `ObservableObject`) incremented on every `show(...)` call so retained windows always refresh stores and `AppSettings.shared.syncLaunchAtLogin()`.
- Add `Close` (`⌘W` → `performClose:`) and `Settings…` (`⌘,` → `openSettingsFromMenu:`) to `AppDelegate.installEditMenu()`.
- Preserve `NotificationPreferences` exact initializer signature for `NotificationPreferencesLayoutTests`, and keep all SF Symbol sizes `>= 12pt`.

## 4. Mobile Settings (`mobileapp/`)
- Add horizontal padding (`16pt`) to `SettingsScreen`, `ManageMacScreen`, and `RouteScreen` bodies and full safe-area edges (`['top', 'bottom', 'left', 'right']`) across Settings screens.
- Preserve existing test-pinned labels (`Color scheme`, `Appearance`, `待处理提醒`, `本轮结束`, `Status`, `Route`, `"Android push is not configured"`) while upgrading:
  - Dangling dividers removed; `Access history` chevron added; `<Switch>` themed with `ACCENT`.
  - iOS Live Activity status row via `LiveActivity.areEnabled()` (tap opens `Linking.openSettings()`); Android `permission-denied` & channels deep-link via `Linking.openSettings()`; warning subtitle when both alert kinds are off while master push is ON.
  - High-frequency groups (`Appearance`, `Terminal`, `Notifications`, `General`) placed above `Backup and migration`; bottom danger group names the active server (`Remove <name>` / `移除 <name>`).

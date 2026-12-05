import AppKit
import Combine
import ServiceManagement

/// Settings is the persisted preferences store (DESIGN §8), UserDefaults-backed.
/// AppDelegate observes it to repaint the status item and re-time polling.
final class AppSettings: ObservableObject {
    static let shared = AppSettings()
    private let d = UserDefaults.standard

    @Published var displayMode: DisplayMode {
        didSet { d.set(displayMode.rawValue, forKey: "statusbar.mode") }
    }
    @Published var refreshInterval: Double {
        didSet { d.set(refreshInterval, forKey: "refresh.interval") }
    }
    @Published var notifications: Bool {
        didSet { d.set(notifications, forKey: "notifications") }
    }
    @Published var launchAtLogin: Bool {
        didSet {
            guard !syncingLaunchAtLogin else { return }
            applyLaunchAtLogin()
        }
    }
    @Published var launchAtLoginError: String?
    private var syncingLaunchAtLogin = false

    private init() {
        displayMode = DisplayMode(rawValue: d.string(forKey: "statusbar.mode") ?? "") ?? .dotCount
        refreshInterval = (d.object(forKey: "refresh.interval") as? Double) ?? 1.5
        notifications = (d.object(forKey: "notifications") as? Bool) ?? true
        launchAtLogin = (SMAppService.mainApp.status == .enabled)
    }

    /// Re-reads macOS Login Items status so changes made in System Settings
    /// stay reflected when the Settings window reopens.
    func syncLaunchAtLogin() {
        let status = SMAppService.mainApp.status
        let actual = (status == .enabled)
        syncingLaunchAtLogin = true
        if launchAtLogin != actual {
            launchAtLogin = actual
        }
        syncingLaunchAtLogin = false
        if status == .requiresApproval {
            launchAtLoginError = L10n.shared.tr(
                "Approval required in System Settings › Login Items.",
                "需要在“系统设置 › 登录项”中批准开机自启。")
        } else {
            launchAtLoginError = nil
        }
    }

    private func applyLaunchAtLogin() {
        launchAtLoginError = nil
        do {
            if launchAtLogin { try SMAppService.mainApp.register() }
            else { try SMAppService.mainApp.unregister() }
            if SMAppService.mainApp.status == .requiresApproval {
                launchAtLoginError = L10n.shared.tr(
                    "Approval required in System Settings › Login Items.",
                    "需要在“系统设置 › 登录项”中批准开机自启。")
            }
        } catch {
            dbg("launch-at-login toggle failed: \(error)")
            let actual = (SMAppService.mainApp.status == .enabled)
            syncingLaunchAtLogin = true
            launchAtLogin = actual
            syncingLaunchAtLogin = false
            launchAtLoginError = L10n.shared.tr(
                "Could not update Launch at login (\(error.localizedDescription)).",
                "未能更新开机自启设置（\(error.localizedDescription)）。")
        }
    }
}

import AppKit
import SwiftUI

final class EnvironmentHealthController: NSObject, NSWindowDelegate {
    static let shared = EnvironmentHealthController()
    private var window: NSWindow?
    private let model: EnvironmentHealth
    init(model: EnvironmentHealth = .shared) {
        self.model = model; super.init()
        NotificationCenter.default.addObserver(self, selector: #selector(applicationDidBecomeActive),
                                               name: NSApplication.didBecomeActiveNotification, object: nil)
    }
    deinit { NotificationCenter.default.removeObserver(self) }
    @discardableResult
    func show(l10n: L10n) -> NSWindow {
        model.refreshForPresentation()
        if let window {
            window.title = l10n.tr("Environment check", "运行环境检查")
            NSApp.activate(ignoringOtherApps: true)
            window.makeKeyAndOrderFront(nil)
            return window
        }
        let w = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 720, height: 600),
                         styleMask: [.titled, .closable, .resizable, .miniaturizable], backing: .buffered, defer: false)
        w.isReleasedWhenClosed = false
        w.title = l10n.tr("Environment check", "运行环境检查")
        // Let the scroll viewport follow AppKit, independent of report length.
        let host = NSHostingView(rootView: EnvironmentHealthView(model: model, l10n: l10n))
        host.sizingOptions = []
        let viewport = NSView(frame: w.contentLayoutRect)
        host.frame = viewport.bounds
        host.autoresizingMask = [.width, .height]
        viewport.addSubview(host)
        w.contentView = viewport
        w.contentMinSize = NSSize(width: 560, height: 420)
        w.delegate = self; window = w; w.center()
        NSApp.activate(ignoringOtherApps: true); w.makeKeyAndOrderFront(nil)
        return w
    }
    func windowDidBecomeKey(_ notification: Notification) { model.refreshForPresentation() }
    @objc private func applicationDidBecomeActive(_ notification: Notification) {
        guard let window, window.isVisible, !window.isMiniaturized else { return }
        model.refreshForPresentation()
    }
    func windowWillClose(_ notification: Notification) { window = nil }
}

struct EnvironmentHealthView: View {
    @ObservedObject var model: EnvironmentHealth
    @ObservedObject var l10n: L10n
    @State private var showClasses = false
    private let findingsAnchor = "doctor-findings-summary"

    var body: some View {
        ScrollViewReader { proxy in
            VStack(spacing: 0) {
                HStack(spacing: 10) {
                    if model.checking { ProgressView().controlSize(.small) }
                    VStack(alignment: .leading, spacing: 4) {
                        Text(model.checking ? l10n.tr("Checking environment…", "正在检查运行环境…") : model.failed ? l10n.tr("Check did not finish", "检查未完成") : model.report?.summary(lang: l10n.lang) ?? l10n.tr("Environment check", "运行环境检查"))
                            .font(Theme.Font.session).fixedSize(horizontal: false, vertical: true)
                        if let report = model.report {
                            Text(l10n.tr("Checked ", "检查时间：") + report.checkedTime(lang: l10n.lang) + " · gtmux " + report.version)
                                .font(Theme.Font.task).foregroundStyle(.secondary)
                        }
                    }
                    Spacer(minLength: 0)
                    Button { showClasses.toggle() } label: {
                        Image(systemName: "info.circle").font(.system(size: 14))
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(l10n.tr("Check result classes", "检查结果分类"))
                    .help(l10n.tr("Check result classes", "检查结果分类"))
                    .popover(isPresented: $showClasses) { EnvironmentResultClasses(l10n: l10n) }
                    if let report = model.report, report.findings > 0 {
                        Button(l10n.tr("Review \(report.findings)", "查看 \(report.findings) 项")) {
                            withAnimation { proxy.scrollTo(findingsAnchor, anchor: .top) }
                        }.buttonStyle(.link)
                    }
                    Button(l10n.tr("Check again", "重新检查")) { model.check() }.disabled(model.checking)
                }.padding(.horizontal, 16).padding(.vertical, 12).frame(maxWidth: 960)
                if model.failed {
                    Text(l10n.tr("Retry the check; any report below is the last successful result.", "请重试检查；下方如有报告，是上次成功检查的结果。"))
                        .font(Theme.Font.task).foregroundStyle(.secondary).padding(.horizontal, 20).padding(.bottom, 12)
                }
                if model.bridgeUpdated {
                    Text(l10n.tr("Updated the DeepSeek state component. See its check for the Web launch command; existing sessions are not restarted.", "已自动更新 DeepSeek 状态连接组件；Web 启用命令见对应检查项，已有会话不自动重启。"))
                        .font(Theme.Font.task).foregroundStyle(.secondary)
                        .accessibilityIdentifier("environment-bridge-updated")
                        .padding(.horizontal, 20).padding(.bottom, 10)
                }
                Divider()
                ScrollView {
                    if let report = model.report {
                        VStack(alignment: .leading, spacing: 16) {
                            ForEach(report.displaySections) { section in
                                EnvironmentHealthSection(section: section, l10n: l10n)
                            }
                            if !report.attentionItems.isEmpty {
                                EnvironmentFindingsSummary(findings: report.attentionItems, l10n: l10n) {
                                    HQWorkspaceController.shared.show(l10n: l10n, selection: .overview)
                                }.id(findingsAnchor)
                            }
                        }
                        .padding(.horizontal, 16).padding(.vertical, 12)
                        .frame(maxWidth: 960).frame(maxWidth: .infinity)
                    }
                }
                Divider()
                HStack(alignment: .center, spacing: 16) {
                    Text(repairGuidance)
                        .font(Theme.Font.task).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                    Spacer(minLength: 0)
                    if let report = model.report, report.findings > 0 {
                        Button(l10n.tr("Findings (\(report.findings))", "需关注（\(report.findings)）")) {
                            withAnimation { proxy.scrollTo(findingsAnchor, anchor: .top) }
                        }.buttonStyle(.link)
                    }
                    if let report = model.report, report.findings > 0 {
                        Button(l10n.tr("Review repairs…", "查看修复方案…")) { model.repair() }
                            .accessibilityIdentifier("environment-review-repairs")
                            .disabled(model.checking || model.repairOpening)
                    }
                }.padding(.horizontal, 16).padding(.vertical, 12).frame(maxWidth: 960)
            }
            .font(Theme.Font.task).frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }
    private var repairGuidance: String {
        if model.repairFailed { return l10n.tr("Could not open the terminal. Run gtmux doctor --fix manually.", "无法打开终端，请手动运行 gtmux doctor --fix。") }
        if model.repairOpened { return l10n.tr("Complete the steps in the terminal. Returning here automatically checks the results.", "请在终端完成修复，返回此窗口时会自动检查结果。") }
        if model.report?.findings == 0 { return l10n.tr("No current issues need action. Optional features and operation history remain in the report.", "当前没有需要处理的问题；可选功能与操作历史仍保留在检查结果中。") }
        return l10n.tr("Review available repairs in the terminal; some findings need a separate action.", "在终端查看可修复项；部分事项需另行处理。")
    }

}

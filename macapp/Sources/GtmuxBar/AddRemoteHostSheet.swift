import AppKit
import SwiftUI

enum RemoteSetupPlatform: String, CaseIterable, Identifiable, Equatable {
    case macos
    case linux

    var id: String { rawValue }

    var label: String {
        switch self {
        case .macos: return "macOS"
        case .linux: return "Linux"
        }
    }

    var symbol: String {
        switch self {
        case .macos: return "laptopcomputer"
        case .linux: return "terminal"
        }
    }
}

struct RemoteSetupStep: Equatable {
    let en: String
    let zh: String
    let command: String?
}

final class AddRemoteHostState: ObservableObject {
    @Published var target: String = ""
    @Published var secret: String = ""
    @Published var name: String = ""
    @Published var expandedPlatform: RemoteSetupPlatform? = nil
    @Published var busy: Bool = false
    @Published var errorMessage: String? = nil

    var isLinkDetected: Bool {
        RemoteServersStore.isCompletePairingLink(target)
    }

    var shouldShowSecretField: Bool {
        !isLinkDetected
    }

    var canSubmit: Bool {
        guard !busy else { return false }
        let cleanTarget = target.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanTarget.isEmpty else { return false }
        if isLinkDetected {
            return true
        }
        return !secret.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    func toggleGuide(_ platform: RemoteSetupPlatform) {
        expandedPlatform = (expandedPlatform == platform) ? nil : platform
    }

    func requestBody() -> [String: String] {
        RemoteServersStore.makeAddRemoteBody(target: target, secret: secret, name: name)
    }

    static func steps(for platform: RemoteSetupPlatform) -> [RemoteSetupStep] {
        switch platform {
        case .macos:
            return [
                RemoteSetupStep(
                    en: "Open Gtmux.app in the menu bar → Pair a device",
                    zh: "打开菜单栏 Gtmux.app →「配对设备」",
                    command: nil
                ),
                RemoteSetupStep(
                    en: "Or run in Terminal to get a pairing link:",
                    zh: "或在终端运行命令获取配对链接：",
                    command: "gtmux pair"
                ),
                RemoteSetupStep(
                    en: "Not installed yet? Install with Homebrew:",
                    zh: "尚未安装？使用 Homebrew 安装：",
                    command: "brew install chenchaoyi/tap/gtmux"
                ),
            ]
        case .linux:
            return [
                RemoteSetupStep(
                    en: "Run on your Linux server to print a pairing link:",
                    zh: "在 Linux 服务器运行命令生成配对链接：",
                    command: "gtmux pair"
                ),
                RemoteSetupStep(
                    en: "Not installed yet? Install gtmux first:",
                    zh: "尚未安装？先安装 gtmux：",
                    command: "curl -fsSL https://downloads.gtmux.ccy.dev/install.sh | sh"
                ),
            ]
        }
    }
}

/// Calm native macOS sheet for connecting another gtmux host via local `POST /api/remotes`.
struct AddRemoteHostSheet: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var store: RemoteServersStore
    @StateObject private var state = AddRemoteHostState()
    @State private var copiedCommand: String? = nil
    @Environment(\.colorScheme) private var scheme
    let onClose: () -> Void

    private var warningColor: Color {
        scheme == .dark ? Theme.Status.waiting : Theme.Status.waiting
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            VStack(alignment: .leading, spacing: 4) {
                Text(l10n.tr("Connect to Remote Host", "连接远端主机"))
                    .font(.system(size: 16, weight: .semibold))
                Text(l10n.tr("Paste a pairing link from another machine, or enter its address and pairing code.",
                             "粘贴另一台主机的配对链接，或填写服务器地址与配对码 / Token。"))
                    .font(.system(size: 12))
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding(.horizontal, 20)
            .padding(.vertical, 16)

            Divider()

            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    VStack(alignment: .leading, spacing: 6) {
                        Text(l10n.tr("Server Address or Pairing Link", "服务器地址或配对链接"))
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(.secondary)
                        TextField("https://…/#c=…  or  192.168.1.20:8765", text: $state.target)
                            .textFieldStyle(.roundedBorder)
                            .disabled(state.busy)
                    }

                    if state.isLinkDetected {
                        HStack(spacing: 6) {
                            Image(systemName: "checkmark.circle.fill")
                                .font(.system(size: 13))
                                .foregroundStyle(Theme.Status.idle)
                            Text(l10n.tr("Pairing link detected", "已识别配对链接"))
                                .font(.system(size: 12, weight: .medium))
                        }
                        .padding(.horizontal, 10)
                        .padding(.vertical, 6)
                        .background(
                            RoundedRectangle(cornerRadius: 8)
                                .fill(Color.primary.opacity(0.05))
                        )
                    } else {
                        VStack(alignment: .leading, spacing: 6) {
                            Text(l10n.tr("Pairing Code or Token", "配对码或 Token"))
                                .font(.system(size: 12, weight: .medium))
                                .foregroundStyle(.secondary)
                            SecureField(l10n.tr("Pairing code or bearer token", "配对码或 Bearer Token"), text: $state.secret)
                                .textFieldStyle(.roundedBorder)
                                .disabled(state.busy)
                        }
                    }

                    VStack(alignment: .leading, spacing: 6) {
                        Text(l10n.tr("Host Name", "主机名称"))
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(.secondary)
                        TextField(l10n.tr("Name (optional)", "显示名称（可选）"), text: $state.name)
                            .textFieldStyle(.roundedBorder)
                            .disabled(state.busy)
                    }

                    if let err = state.errorMessage, !err.isEmpty {
                        HStack(alignment: .top, spacing: 6) {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .font(.system(size: 12))
                                .foregroundStyle(warningColor)
                                .padding(.top, 1)
                            Text(err)
                                .font(.system(size: 12))
                                .foregroundStyle(warningColor)
                                .fixedSize(horizontal: false, vertical: true)
                                .textSelection(.enabled)
                        }
                        .padding(10)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(
                            RoundedRectangle(cornerRadius: 8)
                                .fill(Theme.Status.waiting.opacity(0.08))
                        )
                    }

                    instructionsSection
                }
                .padding(.horizontal, 20)
                .padding(.vertical, 16)
            }

            Divider()

            HStack(spacing: 10) {
                Spacer(minLength: 0)
                Button(l10n.tr("Cancel", "取消")) {
                    onClose()
                }
                .keyboardShortcut(.cancelAction)
                .disabled(state.busy)

                Button {
                    submit()
                } label: {
                    if state.busy {
                        HStack(spacing: 6) {
                            ProgressView().controlSize(.small)
                            Text(l10n.tr("Connecting…", "连接中…"))
                        }
                    } else {
                        Text(l10n.tr("Connect", "连接"))
                    }
                }
                .buttonStyle(.borderedProminent)
                .keyboardShortcut(.defaultAction)
                .disabled(!state.canSubmit)
            }
            .padding(.horizontal, 20)
            .padding(.vertical, 12)
        }
        .frame(width: 456)
        .frame(minHeight: 340, maxHeight: 540)
    }

    private var instructionsSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            Divider()
            HStack(spacing: 8) {
                HStack(spacing: 5) {
                    Image(systemName: "questionmark.circle")
                        .font(.system(size: 12))
                        .foregroundStyle(.secondary)
                    Text(l10n.tr("Instructions for", "获取配对码"))
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(.secondary)
                }
                Spacer(minLength: 0)
                ForEach(RemoteSetupPlatform.allCases) { platform in
                    let active = state.expandedPlatform == platform
                    Button {
                        state.toggleGuide(platform)
                    } label: {
                        HStack(spacing: 5) {
                            Image(systemName: platform.symbol)
                                .font(.system(size: 12))
                            Text(platform.label)
                                .font(.system(size: 12, weight: .medium))
                        }
                        .padding(.horizontal, 10)
                        .padding(.vertical, 5)
                        .background(
                            Capsule()
                                .fill(active ? Color.accentColor.opacity(0.16) : Color.primary.opacity(0.06))
                        )
                        .overlay(
                            Capsule()
                                .stroke(active ? Color.accentColor : Color.primary.opacity(0.12), lineWidth: 1)
                        )
                    }
                    .buttonStyle(.plain)
                    .foregroundStyle(active ? Color.accentColor : Color.primary)
                }
            }
            .padding(.top, 4)

            if let platform = state.expandedPlatform {
                let steps = AddRemoteHostState.steps(for: platform)
                VStack(alignment: .leading, spacing: 10) {
                    ForEach(Array(steps.enumerated()), id: \.offset) { index, step in
                        VStack(alignment: .leading, spacing: 6) {
                            HStack(alignment: .top, spacing: 6) {
                                Text("\(index + 1).")
                                    .font(.system(size: 11.5, weight: .semibold).monospacedDigit())
                                    .foregroundStyle(.secondary)
                                    .frame(width: 16, alignment: .trailing)
                                Text(l10n.tr(step.en, step.zh))
                                    .font(.system(size: 12))
                                    .foregroundStyle(.secondary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                            if let cmd = step.command {
                                HStack(spacing: 8) {
                                    Text(cmd)
                                        .font(.system(size: 11.5, design: .monospaced))
                                        .lineLimit(2)
                                        .textSelection(.enabled)
                                    Spacer(minLength: 4)
                                    Button {
                                        copyCommand(cmd)
                                    } label: {
                                        let copied = copiedCommand == cmd
                                        Label(
                                            copied ? l10n.tr("Copied", "已复制") : l10n.tr("Copy", "复制"),
                                            systemImage: copied ? "checkmark" : "doc.on.doc"
                                        )
                                        .font(.system(size: 11, weight: .medium))
                                    }
                                    .buttonStyle(.bordered)
                                    .controlSize(.small)
                                }
                                .padding(.horizontal, 10)
                                .padding(.vertical, 6)
                                .background(
                                    RoundedRectangle(cornerRadius: 8)
                                        .fill(Color.primary.opacity(0.05))
                                )
                                .padding(.leading, 22)
                            }
                        }
                    }
                }
                .padding(12)
                .background(
                    RoundedRectangle(cornerRadius: 10)
                        .fill(Color.primary.opacity(0.04))
                )
            }
        }
    }

    private func copyCommand(_ cmd: String) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(cmd, forType: .string)
        copiedCommand = cmd
        DispatchQueue.main.asyncAfter(deadline: .now() + 1.8) {
            if copiedCommand == cmd {
                copiedCommand = nil
            }
        }
    }

    private func submit() {
        guard state.canSubmit else { return }
        state.busy = true
        state.errorMessage = nil
        let target = state.target
        let secret = state.secret
        let name = state.name
        Task {
            let result = await store.addRemote(target: target, secret: secret, name: name)
            await MainActor.run {
                state.busy = false
                switch result {
                case .success:
                    onClose()
                case .failure(let err):
                    state.errorMessage = err.localizedMessage(l10n)
                }
            }
        }
    }
}

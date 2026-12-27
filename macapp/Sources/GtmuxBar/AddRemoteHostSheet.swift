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
}

struct RemoteSetupStep: Equatable {
    let en: String
    let zh: String
    let command: String?
}

final class AddRemoteHostState: ObservableObject {
    @Published var target = "" {
        didSet {
            if target != oldValue {
                error = nil
                replacing = false
                if !secret.isEmpty { secret = "" }
            }
        }
    }
    @Published var secret = "" {
        didSet { if secret != oldValue { error = nil } }
    }
    @Published var name = ""
    @Published var expandedPlatform: RemoteSetupPlatform?
    @Published var manual = false {
        didSet {
            if !manual || RemotePairingLink.address(target) == nil { target = "" }
            useToken = false
            expandedPlatform = nil
            error = nil
        }
    }
    @Published var useToken = false {
        didSet { secret = ""; error = nil }
    }
    @Published var replacing = false
    @Published var busy = false
    @Published var error: AddRemoteError?
    @Published var connected: RemoteServerSummary?

    var link: RemotePairingLink? { RemotePairingLink(target) }
    var isLinkDetected: Bool { link != nil }
    var shouldShowSecretField: Bool { manual && !isLinkDetected }
    var address: String? { link?.address ?? RemotePairingLink.address(target) }

    var canSubmit: Bool {
        guard !busy, connected == nil else { return false }
        if isLinkDetected { return true }
        guard manual, address != nil else { return false }
        let value = secret.trimmingCharacters(in: .whitespacesAndNewlines)
        return useToken ? !value.isEmpty : RemoteServersStore.isLikelyPairingCode(value)
    }

    func existing(in servers: [RemoteServerSummary]) -> RemoteServerSummary? {
        guard connected == nil, !replacing, let address else { return nil }
        return servers.first { RemotePairingLink.address($0.url, allowBare: false) == address }
    }

    func toggleGuide(_ platform: RemoteSetupPlatform) {
        expandedPlatform = expandedPlatform == platform ? nil : platform
    }

    func requestBody() -> [String: String] {
        RemoteServersStore.makeAddRemoteBody(target: target, secret: secret, name: name, useToken: useToken)
    }

    @MainActor
    func submit(to store: RemoteServersStore) async {
        guard canSubmit, existing(in: store.remotes) == nil else { return }
        busy = true
        error = nil
        defer { busy = false }
        switch await store.addRemote(target: target, secret: secret, name: name, useToken: useToken) {
        case .success(let server):
            connected = server
            target = ""
            secret = ""
        case .failure(let failure):
            if failure == .invalidCode {
                if isLinkDetected { target = "" }
                secret = ""
            }
            error = failure
        }
    }

    static func steps(for platform: RemoteSetupPlatform) -> [RemoteSetupStep] {
        switch platform {
        case .macos:
            return [
                RemoteSetupStep(
                    en: "On the other Mac, open gtmux → gear → Connect Devices to This Mac. Copy the pairing link.",
                    zh: "在另一台 Mac 上点 gtmux → 齿轮 →「让其他设备连接本机」，复制配对链接。",
                    command: nil
                ),
                RemoteSetupStep(
                    en: "Or run this on the other Mac and copy the browser link:",
                    zh: "也可以在另一台 Mac 的终端运行，复制浏览器链接。",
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
                    en: "Run on the Linux server and copy the browser link:",
                    zh: "在 Linux 服务器上运行，复制浏览器链接。",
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

struct AddRemoteHostSheet: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var store: RemoteServersStore
    @StateObject var state = AddRemoteHostState()
    @State private var copiedCommand: String?
    @State private var showName = false
    @FocusState private var inputFocused: Bool
    var width: CGFloat = 456
    let onClose: (RemoteServerSummary?) -> Void

    private var existing: RemoteServerSummary? { state.existing(in: store.remotes) }
    private var destination: RemoteServerSummary? { state.connected ?? existing }

    private var title: String {
        if state.connected != nil { return l10n.tr("Server connected", "已连接服务器") }
        if existing != nil { return l10n.tr("Server already added", "已添加过这台服务器") }
        if state.isLinkDetected { return l10n.tr("Confirm server", "确认服务器") }
        return l10n.tr("Add Server", "添加服务器")
    }

    private var hint: String {
        if let server = destination { return server.name }
        if state.isLinkDetected { return l10n.tr("Check the address before connecting.", "请核对服务器地址。") }
        if state.manual { return l10n.tr("Enter the server address and pairing code or token.", "输入服务器地址和配对码或令牌。") }
        return l10n.tr("Copy the pairing link on the other computer and paste it here.", "在另一台电脑上复制配对链接，回到这里粘贴。")
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            VStack(alignment: .leading, spacing: 16) {
                HStack(spacing: 12) {
                    Image(systemName: destination == nil ? "server.rack" : "checkmark.circle")
                        .font(.system(size: 22, weight: .medium))
                        .foregroundStyle(Color.accentColor)
                        .frame(width: 44, height: 44)
                        .background(Color.accentColor.opacity(0.1), in: RoundedRectangle(cornerRadius: 12))
                        .accessibilityHidden(true)
                    VStack(alignment: .leading, spacing: 4) {
                        Text(title).fixedSize(horizontal: false, vertical: true).font(.system(size: 18, weight: .semibold))
                        Text(hint).foregroundStyle(.secondary).lineLimit(2)
                    }
                }
                if let server = state.connected {
                    addressRow(server.url, editable: false)
                } else {
                    if let address = state.address, state.isLinkDetected || existing != nil {
                        addressRow(address, editable: true)
                    } else if state.shouldShowSecretField {
                        manualForm
                    } else {
                        linkField
                    }
                    if existing != nil {
                        HStack {
                            Text(l10n.tr("Use the saved connection.", "可以直接使用已保存的连接。"))
                            Spacer()
                            Button(l10n.tr("Pair again", "重新配对")) {
                                if !state.isLinkDetected { state.manual = true }
                                state.replacing = true
                            }
                        }
                        .accessibilityIdentifier("pair-existing")
                    } else if state.isLinkDetected || state.manual {
                        options
                    }
                    if let error = state.error {
                        Label(error.localizedMessage(l10n), systemImage: "exclamationmark.triangle")
                            .fixedSize(horizontal: false, vertical: true)
                            .accessibilityIdentifier("pair-error")
                    }
                    if !state.isLinkDetected && existing == nil { helpRow }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(20)
            .disabled(state.busy)
            Divider()
            HStack(spacing: 12) {
                Spacer()
                Button(destination == nil ? l10n.tr("Cancel", "取消") : l10n.tr("Done", "完成")) {
                    onClose(nil)
                }.keyboardShortcut(.cancelAction)
                if let server = destination {
                    Button(l10n.tr("View Sessions", "查看会话")) { onClose(server) }
                        .buttonStyle(.borderedProminent)
                        .keyboardShortcut(.defaultAction)
                        .accessibilityIdentifier("pair-view")
                } else {
                    Button {
                        Task { await state.submit(to: store) }
                    } label: {
                        if state.busy {
                            HStack(spacing: 8) {
                                ProgressView().controlSize(.small)
                                Text(l10n.tr("Connecting…", "连接中…"))
                            }
                        } else {
                            Text(state.error != nil && state.canSubmit ? l10n.tr("Retry", "重试") : l10n.tr("Connect", "连接"))
                        }
                    }
                    .buttonStyle(.borderedProminent)
                    .keyboardShortcut(.defaultAction)
                    .disabled(!state.canSubmit)
                    .accessibilityIdentifier("pair-connect")
                }
            }
            .disabled(state.busy)
            .padding(.horizontal, 20).padding(.vertical, 12)
        }
        .frame(width: width)
        .fixedSize(horizontal: false, vertical: true)
        .interactiveDismissDisabled(state.busy)
        .onAppear { inputFocused = true }
    }

    private func addressRow(_ address: String, editable: Bool) -> some View {
        HStack(spacing: 8) {
            Image(systemName: "desktopcomputer").font(.system(size: 16))
            Text(address).font(.body.monospaced()).fixedSize(horizontal: false, vertical: true).textSelection(.enabled)
                .layoutPriority(1)
                .accessibilityIdentifier("pair-address")
            Spacer(minLength: 0)
            if editable {
                Button(l10n.tr("Change", "更换")) {
                    state.target = ""
                    state.secret = ""
                    inputFocused = true
                }.fixedSize().layoutPriority(2)
            }
        }
        .padding(12)
        .background(.quaternary, in: RoundedRectangle(cornerRadius: 10))
    }

    private var linkField: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                SecureField(l10n.tr("Pairing link", "配对链接"), text: $state.target)
                    .textFieldStyle(.roundedBorder).controlSize(.large).focused($inputFocused)
                    .accessibilityIdentifier("pair-link")
                Button(l10n.tr("Paste", "粘贴")) {
                    if let text = NSPasteboard.general.string(forType: .string), !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        state.target = text.trimmingCharacters(in: .whitespacesAndNewlines)
                    } else {
                        state.error = .invalidInput
                    }
                }.controlSize(.large)
            }
            if !state.target.isEmpty && existing == nil {
                Text(state.address != nil
                     ? l10n.tr("Address detected. Choose “Use address and code” below.", "已识别地址，请在下方选择「用地址和配对码」。")
                     : l10n.tr("Use a complete pairing link from your own server. Guest links won’t work.", "请粘贴自己服务器的完整配对链接，访客分享链接无法使用。"))
                    .foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    private var manualForm: some View {
        VStack(alignment: .leading, spacing: 12) {
            TextField(l10n.tr("Server address", "服务器地址"), text: $state.target,
                      prompt: Text(l10n.tr("Server address (studio.local:8765)", "服务器地址（如 studio.local:8765）")))
                .focused($inputFocused).accessibilityIdentifier("pair-host")
            if existing == nil {
                HStack {
                    SecureField(state.useToken ? l10n.tr("Access token", "访问令牌") : l10n.tr("Pairing code", "配对码"),
                                text: $state.secret).accessibilityIdentifier("pair-secret")
                    Button(state.useToken ? l10n.tr("Use code", "用配对码") : l10n.tr("Use token", "用令牌")) {
                        state.useToken.toggle()
                    }.buttonStyle(.link)
                }
                if !state.target.isEmpty && state.address == nil {
                    Text(l10n.tr("Enter just the server address, without credentials.", "只填写服务器地址，不要包含凭据。"))
                        .foregroundStyle(.secondary)
                } else if !state.useToken && !state.secret.isEmpty && !RemoteServersStore.isLikelyPairingCode(state.secret) {
                    Text(l10n.tr("Check the pairing code or choose Use token.", "请检查配对码，或选择「用令牌」。")).foregroundStyle(.secondary)
                }
            }
        }
        .textFieldStyle(.roundedBorder).controlSize(.large)
    }

    private var options: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(l10n.tr("This Mac can view and control all gtmux sessions on that server. Only pair your own devices.",
                         "这台 Mac 可查看和操作对方的所有 gtmux 会话。请只配对自己的设备。"))
                .foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            DisclosureGroup(l10n.tr("Custom name", "自定义名称"), isExpanded: $showName) {
                TextField(l10n.tr("Use the server name by default", "默认使用服务器名称"), text: $state.name)
                    .textFieldStyle(.roundedBorder).padding(.top, 4)
            }
        }
    }

    private var helpRow: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                if !state.manual {
                    Button {
                        state.toggleGuide(state.expandedPlatform ?? .macos)
                    } label: {
                        Label(l10n.tr("Get a pairing link", "如何获取配对链接？"),
                              systemImage: state.expandedPlatform == nil ? "chevron.right" : "chevron.down")
                    }.buttonStyle(.link).accessibilityIdentifier("pair-help")
                }
                Spacer()
                Button(state.manual ? l10n.tr("Use pairing link", "改用配对链接") : l10n.tr("Use address and code", "用地址和配对码")) {
                    state.manual.toggle()
                    inputFocused = true
                }.buttonStyle(.link).accessibilityIdentifier("pair-manual")
            }
            if let platform = state.expandedPlatform {
                VStack(alignment: .leading, spacing: 8) {
                    Picker(l10n.tr("Other computer", "另一台电脑"), selection: Binding(
                        get: { platform }, set: { state.expandedPlatform = $0 }
                    )) {
                        ForEach(RemoteSetupPlatform.allCases) { item in Text(item.label).tag(item) }
                    }.pickerStyle(.segmented).labelsHidden()
                    ForEach(Array(AddRemoteHostState.steps(for: platform).enumerated()), id: \.offset) { _, step in
                        Text(l10n.tr(step.en, step.zh)).fixedSize(horizontal: false, vertical: true)
                        if let cmd = step.command {
                            HStack {
                                Text(cmd).font(.system(size: 12, design: .monospaced)).textSelection(.enabled)
                                    .fixedSize(horizontal: false, vertical: true)
                                Spacer(minLength: 4)
                                Button(copiedCommand == cmd ? l10n.tr("Copied", "已复制") : l10n.tr("Copy", "复制")) {
                                    copyCommand(cmd)
                                }.controlSize(.small)
                            }
                        }
                    }
                }
                .padding(12)
                .background(.quaternary, in: RoundedRectangle(cornerRadius: 10))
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
}

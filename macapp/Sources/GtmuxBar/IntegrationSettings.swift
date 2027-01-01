import SwiftUI

struct IntegrationInventory: Decodable, Equatable {
    struct Skill: Decodable, Equatable {
        static let directory = "~/.agents/skills/gtmux"
        let state: String
    }

    let hooks: [String]
    let skill: Skill
    let services, userApp, systemApp, loginItem: Bool

    enum CodingKeys: String, CodingKey {
        case hooks = "registered_hooks", skill, services = "service_files"
        case userApp = "user_app", systemApp = "system_app", loginItem = "login_item_file"
    }

    var removable: [IntegrationAction] {
        var actions = [IntegrationAction]()
        for key in hooks where key != "auto" && key.range(of: #"^[a-z0-9][a-z0-9_-]*\z"#, options: .regularExpression) != nil {
            let action = IntegrationAction.hook(key)
            if !actions.contains(action) { actions.append(action) }
        }
        if ["installed", "outdated"].contains(skill.state) { actions.append(.skill) }
        if services { actions.append(.service) }
        return actions
    }
}

enum IntegrationAction: Hashable {
    case hook(String), skill, service, installSkill

    var arguments: [String] {
        switch self {
        case .hook(let key): return ["uninstall", "hooks", "--agent", key]
        case .skill: return ["uninstall", "skill"]
        case .service: return ["serve", "--unservice"]
        case .installSkill: return ["install", "skill"]
        }
    }

    func label(_ tr: (String, String) -> String) -> String {
        switch self {
        case .hook(let key): return tr("\(key) hooks", "\(key) 事件钩子")
        case .skill: return tr("Local HQ skill", "本地 HQ 技能")
        case .service: return tr("Remote access and tunnels", "远程访问和隧道")
        case .installSkill: return tr("Install HQ skill", "安装 HQ 技能")
        }
    }

    func verified(in current: IntegrationInventory) -> Bool {
        switch self {
        case .hook(let key): return !current.hooks.contains(key)
        case .service: return !current.services
        case .skill: return ["absent", "unmanaged"].contains(current.skill.state)
        case .installSkill: return current.skill.state == "installed"
        }
    }
}

struct IntegrationReview: Identifiable {
    let id = UUID()
    let snapshot: IntegrationInventory
    let actions: [IntegrationAction]
    var installing: Bool { actions == [.installSkill] }

    init?(_ snapshot: IntegrationInventory, selection: Set<IntegrationAction>) {
        self.snapshot = snapshot
        if selection == [.installSkill], snapshot.skill.state == "absent" {
            actions = [.installSkill]
        } else {
            let selected = snapshot.removable.filter(selection.contains)
            guard !selected.isEmpty, selected.count == selection.count else { return nil }
            actions = selected
        }
    }

    enum Result: Equatable {
        case stale, unavailable, complete, check([IntegrationAction])
    }

    typealias Runner = ([String]) -> Data?

    static func run(_ args: [String]) -> Data? {
        if case let .ok(data) = GtmuxCLI.capturePollResult(args, timeout: args.first == "install" ? 10 : 30) {
            return data
        }
        return nil
    }

    static func inspect(using runner: Runner = run) -> IntegrationInventory? {
        guard let data = runner(["install", "status", "--json"]) else { return nil }
        return try? JSONDecoder().decode(IntegrationInventory.self, from: data)
    }

    func apply(using runner: Runner = run) -> (IntegrationInventory?, Result) {
        guard let current = Self.inspect(using: runner) else { return (nil, .unavailable) }
        guard current == snapshot else { return (current, .stale) }
        let failed = actions.filter { runner($0.arguments) == nil }
        guard let final = Self.inspect(using: runner) else { return (nil, .unavailable) }
        let check = actions.filter { failed.contains($0) || !$0.verified(in: final) }
        return (final, check.isEmpty ? .complete : .check(check))
    }
}

struct IntegrationControls: View {
    let inventory: IntegrationInventory
    @Binding var selected: Set<IntegrationAction>
    let tr: (String, String) -> String
    let review: (IntegrationReview) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if inventory.skill.state == "absent" {
                Text(tr("Help local assistants find HQ and send updates.",
                        "让本地助手知道如何联系 HQ 和汇报进展。"))
                Button(IntegrationAction.installSkill.label(tr)) {
                    if let plan = IntegrationReview(inventory, selection: [.installSkill]) { review(plan) }
                }
            } else if inventory.skill.state == "unmanaged" {
                VStack(alignment: .leading, spacing: 4) {
                    Text(tr("No skill installed. To reinstall, move this folder, then click Refresh.",
                            "未安装技能。如需重新安装，请先移走这个目录，再点“刷新”。"))
                    Text(IntegrationInventory.Skill.directory)
                        .font(.system(.callout, design: .monospaced))
                        .textSelection(.enabled)
                }
            } else if inventory.skill.state == "conflict" {
                Text(tr("The local skill was edited or installed separately. It will be kept.",
                        "已有技能经过修改或来自其他安装渠道，将保留原文件。"))
            } else if inventory.skill.state == "outdated" {
                Text(tr("Remove the older skill and reinstall to update it.", "请先移除旧版技能，再安装新版。"))
            } else if inventory.skill.state != "installed" {
                Text(tr("Couldn’t check the local skill. Its files will be kept.", "无法检查本地技能，将保留原文件。"))
            }
            if !inventory.removable.isEmpty {
                Text(tr("Select components to remove", "选择要移除的组件")).font(.headline)
                ForEach(inventory.removable, id: \.self) { action in
                    Toggle(action.label(tr), isOn: Binding(
                        get: { selected.contains(action) },
                        set: { if $0 { selected.insert(action) } else { selected.remove(action) } }
                    )).toggleStyle(.checkbox)
                }
                if selected.contains(.service) {
                    Text(tr("Connected devices will disconnect. Background access and tunnels will stop.",
                            "已连接的设备会断开，后台远程访问和隧道将停止。"))
                }
                Button(tr("Review removal…", "确认移除范围…")) {
                    if let plan = IntegrationReview(inventory, selection: selected) { review(plan) }
                }.disabled(selected.isEmpty)
            } else {
                Text(tr("No managed components to remove.", "没有可移除的托管组件。"))
            }
            Divider()
            Group {
                Text(tr("Keeps the app, CLI, history and paired devices.", "保留应用、命令行工具、历史记录和设备配对。"))
                if inventory.userApp || inventory.loginItem {
                    Text(tr("To remove the user app and login item, run gtmux uninstall app in Terminal.",
                            "如需移除用户目录下的应用和登录项，请在终端运行 gtmux uninstall app。"))
                        .textSelection(.enabled)
                }
                if inventory.systemApp {
                    Text(tr("Remove the system app through its installer.", "系统目录下的应用请通过原安装渠道卸载。"))
                }
            }.font(.callout).foregroundStyle(.primary.opacity(0.8))
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .fixedSize(horizontal: false, vertical: true)
        .padding(.vertical, 8)
    }
}

struct IntegrationSettings: View {
    @ObservedObject var l10n: L10n
    @State private var inventory: IntegrationInventory?
    @State private var selected = Set<IntegrationAction>()
    @State private var pending: IntegrationReview?
    @State private var result: IntegrationReview.Result?
    @State private var busy = false
    @State private var expanded = false

    var body: some View {
        DisclosureGroup(l10n.tr("Manage integrations", "管理集成"), isExpanded: $expanded) {
            if expanded {
                VStack(alignment: .leading, spacing: 8) {
                    if let result { Text(message(result)).fixedSize(horizontal: false, vertical: true) }
                    if let inventory {
                        IntegrationControls(inventory: inventory, selected: $selected, tr: l10n.tr) { pending = $0 }
                    }
                    Button(busy ? l10n.tr("Checking…", "检查中…") : l10n.tr("Refresh", "刷新")) { update() }
                }
                .disabled(busy)
                .onAppear { if inventory == nil && result == nil { update() } }
            }
        }
        .alert(item: $pending) { plan in
            let title = plan.installing ? l10n.tr("Install the local HQ skill?", "安装本地 HQ 技能？")
                : l10n.tr("Remove selected components?", "移除所选组件？")
            var detail = plan.installing ? IntegrationInventory.Skill.directory
                : plan.actions.map { $0.label(l10n.tr) }.joined(separator: "\n")
            if plan.actions.contains(.service) {
                detail += l10n.tr("\nRemote devices will disconnect.", "\n远程设备会断开连接。")
            }
            let apply = { update(plan) }
            return Alert(title: Text(title), message: Text(detail),
                         primaryButton: plan.installing
                            ? .default(Text(l10n.tr("Install", "安装")), action: apply)
                            : .destructive(Text(l10n.tr("Remove", "移除")), action: apply),
                         secondaryButton: .cancel(Text(l10n.tr("Cancel", "取消"))))
        }
    }

    private func message(_ result: IntegrationReview.Result) -> String {
        switch result {
        case .complete: return l10n.tr("Changes verified.", "已核实更改。")
        case .stale: return l10n.tr("Components changed. Review the refreshed list.", "组件已变化，请重新选择。")
        case .unavailable: return l10n.tr("Couldn’t verify components. Refresh to check.", "无法核实组件状态，请刷新。")
        case .check(let actions):
            return l10n.tr("Check these items: ", "以下项目需要检查：") + actions.map { $0.label(l10n.tr) }.joined(separator: ", ")
        }
    }

    private func update(_ plan: IntegrationReview? = nil) {
        guard !busy else { return }
        busy = true
        result = nil
        selected = []
        Task {
            let refreshed = await Task.detached(priority: .userInitiated) { () -> (IntegrationInventory?, IntegrationReview.Result?) in
                if let plan { return plan.apply() }
                let state = IntegrationReview.inspect()
                return (state, state == nil ? .unavailable : nil)
            }.value
            inventory = refreshed.0
            result = refreshed.1
            busy = false
        }
    }
}

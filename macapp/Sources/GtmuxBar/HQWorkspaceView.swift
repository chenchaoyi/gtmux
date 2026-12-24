import SwiftUI

struct HQWorkspaceView: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var store: HQWorkspaceStore
    @State private var manage = false
    @State private var rename = false
    @State private var titleDraft = ""
    @State private var pendingLifecycleState: String? = nil
    @State private var columns: NavigationSplitViewVisibility = .all
    @State private var headerHeight: CGFloat = 0

    var body: some View {
        GeometryReader { bounds in
        NavigationSplitView(columnVisibility: $columns) {
            HQWorkspaceSidebar(l10n: l10n, store: store)
                .frame(minWidth: 220, idealWidth: 260, maxWidth: 340)
                .navigationSplitViewColumnWidth(min: 220, ideal: 260, max: 340)
                // Remove the default at its owning column so it does not duplicate the leading control.
                .toolbar(removing: .sidebarToggle)
        } detail: {
            VStack(spacing: 0) {
                if let error = store.error, store.selection.resourcePage == nil, store.readPhase == .content {
                    HQPageFailureBanner(
                        title: l10n.tr("HQ update interrupted", "HQ 更新中断"),
                        message: error, retryLabel: l10n.tr("Reload", "重新读取"), busy: store.loading,
                        onRetry: { store.refresh() }
                    )
                }
                if let page = store.selection.resourcePage {
                    HQResourcesView(
                        l10n: l10n,
                        store: store.resources,
                        page: page,
                        workspace: store,
                        onOverview: { store.select(.overview) },
                        onAskHQ: { prompt in
                            store.prepareExistingWorkReview(body: prompt)
                        }
                    )
                } else if store.readPhase == .loading {
                    HQBrandLoading(label: l10n.tr("Loading HQ…", "正在载入 HQ…"))
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                } else if store.readPhase == .failed {
                    ScrollView {
                        HQPageFailureBanner(
                            title: l10n.tr("Unable to load HQ", "无法载入 HQ"),
                            message: store.error ?? l10n.tr("Check the server connection and retry.", "请检查服务器连接，然后重试。"),
                            retryLabel: l10n.tr("Reload", "重新读取"), onRetry: { store.refresh() }
                        )
                    }
                } else if store.selection == .overview {
                    HQWorkspaceOverview(l10n: l10n, store: store)
                } else if store.selection == .activity {
                    HQWorkspaceActivityView(l10n: l10n, detail: store.detail) { store.select(.matter($0)) }
                } else if store.selection == .newTask {
                    newTask
                } else {
                    detailBody(headerLimit: max(140, bounds.size.height * 0.42))
                }
                if store.selection.showsComposer {
                    if store.occupiedDraftNotice, store.selection == .conversation {
                        Divider()
                        HStack(spacing: 10) {
                            Image(systemName: "doc.on.clipboard")
                                .font(.system(size: 13, weight: .medium))
                                .foregroundStyle(.secondary)
                                .accessibilityHidden(true)
                            Text(l10n.tr(
                                "Kept your existing draft — copied the new prompt to clipboard.",
                                "已保留原有草稿，新内容已复制到剪贴板。"
                            ))
                            .font(HQTypography.caption)
                            .foregroundStyle(.primary)
                            .fixedSize(horizontal: false, vertical: true)
                            Spacer(minLength: 8)
                            Button {
                                store.clearOccupiedDraftNotice()
                            } label: {
                                Image(systemName: "xmark")
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundStyle(.secondary)
                                    .frame(width: 22, height: 22)
                                    .contentShape(Rectangle())
                            }
                            .buttonStyle(.plain)
                            .accessibilityLabel(l10n.tr("Dismiss notice", "关闭提示"))
                            .accessibilityIdentifier("hq-occupied-draft-dismiss")
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 8)
                        .background(Color.accentColor.opacity(0.08))
                        .accessibilityElement(children: .contain)
                        .accessibilityIdentifier("hq-occupied-draft-banner")
                    }
                    Divider()
                    HQWorkspaceComposer(l10n: l10n, store: store)
                }
            }
            .frame(maxWidth: .infinity, minHeight: 0, maxHeight: .infinity)
        }
        .frame(width: bounds.size.width, height: bounds.size.height)
        .environment(\.locale, Locale(identifier: l10n.lang == "zh" ? "zh_CN" : "en_US"))
        .font(HQTypography.body)
        .environment(\.markdownTypography, .workspace)
        .navigationTitle("gtmux HQ")
        .toolbar {
            ToolbarItem(placement: .navigation) {
                HQWorkspaceToolbar(l10n: l10n, store: store, resources: store.resources, columns: $columns) {
                    GtmuxCLI.spawn(["hq"])
                }
            }
        }
        .sheet(isPresented: $manage) {
            if let matter = store.currentMatter {
                HQWorkspaceParticipants(l10n: l10n, store: store, matter: matter)
            }
        }
        .sheet(isPresented: $rename) {
            VStack(alignment: .leading, spacing: 16) {
                Text(l10n.tr("Rename matter", "修改事项名称")).font(HQTypography.title)
                TextField(l10n.tr("Name", "名称"), text: $titleDraft).textFieldStyle(.roundedBorder)
                HStack {
                    Spacer()
                    Button(l10n.tr("Cancel", "取消")) { rename = false }.keyboardShortcut(.cancelAction)
                    Button(l10n.tr("Rename", "修改")) {
                        guard let matter = store.currentMatter else { return }
                        store.perform(
                            HQWorkspaceAction(
                                op: "update", matter: matter.id, title: titleDraft, revision: matter.revision)
                        ) { rename = false }
                    }.disabled(
                        titleDraft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || store.acting)
                }
            }.padding(22).frame(width: 400)
        }
        .onAppear { store.start() }
        .onDisappear { store.stop() }
        .confirmationDialog(
            lifecycleConfirmationTitle,
            isPresented: Binding(
                get: { pendingLifecycleState != nil },
                set: { if !$0 { pendingLifecycleState = nil } }),
            titleVisibility: .visible
        ) {
            if let targetState = pendingLifecycleState, let matter = store.currentMatter {
                Button(
                    targetState == "completed"
                        ? l10n.tr("Mark completed", "确认标记完成")
                        : l10n.tr("Close matter", "确认结束事项"),
                    role: targetState == "closed" ? .destructive : nil
                ) {
                    store.perform(
                        HQWorkspaceAction(
                            op: "update", matter: matter.id, state: targetState,
                            revision: matter.revision))
                    pendingLifecycleState = nil
                }
            }
            Button(l10n.tr("Cancel", "取消"), role: .cancel) { pendingLifecycleState = nil }
        } message: {
            Text(lifecycleConfirmationMessage)
        }
        .environment(\.hqWorkspaceSheetSize, HQWorkspaceSheet.size(in: bounds.size))
        }
    }

    private var lifecycleConfirmationTitle: String {
        guard let matter = store.currentMatter, let state = pendingLifecycleState else { return "" }
        if state == "completed" {
            return l10n.tr("Mark “\(matter.title)” as completed?", "确认将「\(matter.title)」标记为已完成？")
        }
        return l10n.tr("Close “\(matter.title)”?", "确认结束事项「\(matter.title)」？")
    }

    private var lifecycleConfirmationMessage: String {
        if pendingLifecycleState == "closed" {
            return l10n.tr(
                "Closing stops pending instructions from being delivered. History and linked records remain readable, and you can reopen the matter later.",
                "结束事项后将暂停待送达指令；历史记录和关联对话仍保留，后续可随时选择「继续跟进」。")
        }
        return l10n.tr(
            "Marks this matter completed in the workspace. Linked conversations and history remain intact.",
            "将该事项在工作台中标记为已完成；关联对话和历史记录均保留不变。")
    }

    private func detailBody(headerLimit: CGFloat) -> some View {
        VStack(spacing: 0) {
        if let matter = store.currentMatter {
            let liveWorkers = HQOverviewModel.workers(matter, in: store.snapshot)
            let briefing = HQMatterBriefingPresentation.summarize(
                matter: matter,
                briefing: store.detail?.projection?.briefing,
                liveWorkers: liveWorkers,
                sourcesKnown: store.sourcesKnown,
                l10n: l10n)
            ScrollView(.vertical) {
            VStack(alignment: .leading, spacing: 10) {
                HStack(alignment: .top) {
                    VStack(alignment: .leading, spacing: 5) {
                        Text(matter.title).font(HQTypography.title).lineLimit(2).textSelection(.enabled)
                        if let origin = matter.origin {
                            HQMatterSource(l10n: l10n, origin: origin)
                        }
                    }
                    Spacer()
                    Menu {
                        Button(l10n.tr("Rename…", "修改名称…")) {
                            titleDraft = matter.title
                            rename = true
                        }
                        if matter.state == "open" || matter.state == "needs-input" {
                            Button(l10n.tr("Mark completed…", "标记完成…")) {
                                pendingLifecycleState = "completed"
                            }
                            Button(l10n.tr("Close matter…", "结束事项…")) {
                                pendingLifecycleState = "closed"
                            }
                        } else {
                            Button(l10n.tr("Continue following", "继续跟进")) {
                                store.perform(
                                    HQWorkspaceAction(
                                        op: "update", matter: matter.id, state: "open", revision: matter.revision)
                                )
                            }
                        }
                    } label: {
                        Image(systemName: "ellipsis")
                    }.menuStyle(.borderlessButton).frame(width: 32, height: 28)
                        .accessibilityLabel(l10n.tr("Matter actions", "事项操作"))
                }
                HQHumanInputCard(l10n: l10n, matter: matter, preparedChoice: store.preparedHumanChoice) { question, choice in
                    store.prepareHumanReply(question, choice: choice)
                }
                HQMatterBriefingCard(l10n: l10n, matter: matter, summary: briefing)
                HQMatterActionBar(
                    l10n: l10n,
                    matter: matter,
                    acting: store.acting,
                    onCheckStatus: { store.requestStatusCheck(for: matter, zh: l10n.lang == "zh") },
                    onAddGuidance: { store.focusComposerForGuidance() },
                    onRequestComplete: { pendingLifecycleState = "completed" },
                    onRequestClose: { pendingLifecycleState = "closed" },
                    onReopen: {
                        store.perform(
                            HQWorkspaceAction(
                                op: "update", matter: matter.id, state: "open", revision: matter.revision))
                    })
                HStack {
                    Text(l10n.tr("Agent conversations", "Agent 对话")).font(HQTypography.rowTitle)
                    Spacer()
                    Button(l10n.tr("Conversations & records…", "对话与记录…")) { manage = true }
                }
                HQParticipantSummary(l10n: l10n, store: store, matter: matter)
                if let parent = matter.parent,
                    let source = store.snapshot?.matters.first(where: { $0.id == parent })
                {
                    Button(l10n.tr("Split from: \(source.title)", "拆分自：\(source.title)")) {
                        store.select(.matter(parent))
                    }.buttonStyle(.borderless).font(HQTypography.caption)
                }
            }.padding(16).frame(maxWidth: .infinity, alignment: .leading)
                .background(GeometryReader { geometry in
                    Color.clear.preference(key: HQMatterHeaderHeight.self, value: geometry.size.height)
                })
            }.frame(height: min(headerHeight > 0 ? headerHeight : headerLimit, headerLimit))
                .onPreferenceChange(HQMatterHeaderHeight.self) { height in
                    if abs(headerHeight - height) > 0.5 { headerHeight = height }
                }
            Divider()
            HQWorkspaceConversationView(l10n: l10n, store: store)
        } else if case .matter = store.selection {
            ContentUnavailableView(
                l10n.tr("Matter unavailable", "事项暂不可读"), systemImage: "doc.text",
                description: Text(l10n.tr("Reload, or choose another matter.", "请重新读取，或选择其他事项。")))
        } else {
            HStack {
                Text(l10n.tr("Talk to HQ", "与 HQ 对话")).font(HQTypography.title)
                Spacer()
                if let supervisor = store.snapshot?.supervisor {
                    Text(hqConversationStatus(supervisor.status, l10n)).font(HQTypography.body).foregroundStyle(
                        .secondary)
                } else if store.snapshot != nil && store.sourcesKnown {
                    Button(l10n.tr("Start HQ in Terminal", "在终端启动 HQ")) { GtmuxCLI.spawn(["hq"]) }
                }
            }.padding(16)
            Divider()
            HQWorkspaceConversationView(l10n: l10n, store: store)
        }
        }.frame(minHeight: 0, maxHeight: .infinity)
    }

    private var newTask: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(l10n.tr("Give HQ a task", "交代新任务")).font(HQTypography.title)
            Text(
                l10n.tr(
                    "Describe the goal and any limits. HQ will organize the work and keep you informed.",
                    "说明要解决的问题和执行范围，HQ 会组织跟进并向你汇报。")
            )
            .font(HQTypography.body).foregroundStyle(.secondary)
            if store.sourcesKnown, store.snapshot != nil, store.snapshot?.supervisor == nil {
                Label(
                    l10n.tr(
                        "HQ is not running. Your instruction will be saved pending delivery.",
                        "HQ 尚未运行，指令会保存为待送达。"), systemImage: "info.circle"
                )
                .font(HQTypography.body)
                Button(l10n.tr("Start HQ in Terminal", "在终端启动 HQ")) { GtmuxCLI.spawn(["hq"]) }
            }
            Spacer()
        }.padding(22).frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }

}

private struct HQMatterHeaderHeight: PreferenceKey {
    static var defaultValue: CGFloat = 0
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) { value = max(value, nextValue()) }
}

import AppKit
import SwiftUI

/// Right-hand live context preview column for the macOS Command Deck.
/// Renders live digest context (`Goal`, `Last`, `Ask`, branch, context %, resource metrics),
/// hosts `WaitingReplyView` (so expanding 1–9 reply options never shifts the left list),
/// provides `⌘R` inline quick-reply for tmux panes, and displays structured detail cards
/// for HQ Blocking matters, HQ Proposals, and quick commands.
struct PalettePreviewView: View {
    @ObservedObject var model: PaletteModel
    @ObservedObject var context: PaletteContextStore
    @ObservedObject var l10n: L10n
    let onJump: (Agent) -> Void
    let onSecondary: (Agent) -> Void
    let onSendReplyOption: (Agent, Int) -> Void
    let onSendQuickReply: (Agent, String) -> Void
    let onToggleReview: (Agent) -> Void
    var onUnwatch: (Agent) -> Void = { _ in }
    let onOpenHQMatter: (HQMatter) -> Void
    let onOpenHQWorkspace: () -> Void
    let onJumpPaneID: (String) -> Void
    let onActProposal: (HQProposal, String) -> Void
    let onCommand: (PaletteCommand) -> Void

    @Environment(\.colorScheme) private var scheme
    @FocusState private var quickReplyFocused: Bool
    private var p: Theme.Palette { .of(scheme) }

    var body: some View {
        VStack(spacing: 0) {
            if let entry = model.selectedEntry {
                switch entry {
                case let .agent(agent):
                    agentPreview(agent)
                case let .hqMatter(item):
                    hqMatterPreview(item)
                case let .hqProposal(proposal):
                    hqProposalPreview(proposal)
                case let .command(cmd):
                    commandPreview(cmd)
                }
            } else {
                emptyPreview
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(scheme == .dark ? Color.white.opacity(0.025) : Color.black.opacity(0.018))
        .onChange(of: model.quickReplyFocusNonce) { _, _ in
            DispatchQueue.main.async {
                if model.quickReplyActive {
                    quickReplyFocused = true
                }
            }
        }
        .onChange(of: model.quickReplyActive) { _, active in
            if active {
                DispatchQueue.main.async {
                    if model.quickReplyActive {
                        quickReplyFocused = true
                    }
                }
            } else {
                quickReplyFocused = false
            }
        }
    }

    // MARK: - Agent preview

    @ViewBuilder
    private func agentPreview(_ agent: Agent) -> some View {
        if agent.watched {
            watchedPanePreview(agent)
        } else {
            standardAgentPreview(agent)
        }
    }

    @ViewBuilder
    private func watchedPanePreview(_ agent: Agent) -> some View {
        let digest = context.digest(for: agent)
        VStack(spacing: 0) {
            ScrollView {
                VStack(alignment: .leading, spacing: 12) {
                    HStack(alignment: .top, spacing: 10) {
                        RoundedRectangle(cornerRadius: 8, style: .continuous)
                            .fill(scheme == .dark ? Color.white.opacity(0.08) : Color.black.opacity(0.05))
                            .frame(width: 32, height: 32)
                            .overlay(Image(systemName: "eye").font(.system(size: 14)).foregroundStyle(p.fg2))

                        VStack(alignment: .leading, spacing: 4) {
                            HStack(spacing: 6) {
                                Text(agent.primary)
                                    .font(.system(size: 15, weight: .semibold))
                                    .foregroundStyle(p.fg)
                                    .lineLimit(2)
                                Spacer(minLength: 4)
                                if !agent.relativeTimeLabel.isEmpty {
                                    Text(agent.relativeTimeLabel)
                                        .font(.system(size: 11, design: .monospaced))
                                        .foregroundStyle(p.fg3)
                                        .monospacedDigit()
                                }
                            }
                            HStack(spacing: 6) {
                                badgePill(
                                    symbol: "eye",
                                    text: l10n.tr("Watched pane", "关注窗格"),
                                    color: p.fg2
                                )
                                if !agent.paneID.isEmpty {
                                    monoChip(agent.paneID)
                                }
                                if !agent.loc.isEmpty {
                                    monoChip(agent.loc)
                                }
                            }
                        }
                    }

                    HQActionLayout {
                        if !agent.loc.isEmpty {
                            metaChip(symbol: "terminal", text: agent.loc, tint: p.fg2)
                        } else if !agent.session.isEmpty {
                            metaChip(symbol: "terminal", text: agent.session, tint: p.fg2)
                        }
                        if let proj = nonEmpty(digest?.project) ?? nonEmpty(agent.project) {
                            metaChip(symbol: "folder", text: proj, tint: p.fg2)
                        }
                        if agent.detached {
                            metaChip(symbol: "rectangle.slash", text: l10n.tr("no window", "无窗口"), tint: p.fg3)
                        }
                    }

                    subtleInfoCard(
                        l10n.tr(
                            "Pinned plain tmux pane (\(agent.loc.isEmpty ? agent.paneID : agent.loc)). Press ⏎ to focus it in your terminal, or stop watching when you no longer need it on the radar.",
                            "已关注的普通 tmux 窗格（\(agent.loc.isEmpty ? agent.paneID : agent.loc)）。按 ⏎ 可直接切到终端窗格，不再需要时可取消关注。"
                        )
                    )
                }
                .padding(16)
            }

            Divider().overlay(p.divider)
            HStack(spacing: 8) {
                Button {
                    onJump(agent)
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "arrow.up.forward.app")
                            .font(.system(size: 12, weight: .medium))
                        Text(l10n.tr("Jump", "跳转"))
                            .font(.system(size: 11.5, weight: .semibold))
                        keycap("⏎")
                    }
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.small)

                if !agent.paneID.isEmpty {
                    Button {
                        onUnwatch(agent)
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "eye.slash")
                                .font(.system(size: 12))
                            Text(l10n.tr("Stop watching", "取消关注"))
                                .font(.system(size: 11.5, weight: .medium))
                        }
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                }

                Spacer(minLength: 0)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
        }
    }

    @ViewBuilder
    private func standardAgentPreview(_ agent: Agent) -> some View {
        let digest = context.digest(for: agent)
        let linked = context.linkedMatters(forPane: agent.paneID)
        let canTmuxInteract = !agent.isNative && !agent.paneID.isEmpty

        VStack(spacing: 0) {
            ScrollView {
                VStack(alignment: .leading, spacing: 12) {
                    agentHeader(agent, digest: digest)
                    agentMetaStrip(agent, digest: digest)

                    if agent.isSupervisor {
                        hqSupervisorDigestBlock(agent, digest: digest)
                    } else {
                        if agent.errored {
                            let err = !agent.errorText.isEmpty ? agent.errorText : (digest?.error ?? "")
                            if !err.isEmpty {
                                previewBlock(
                                    title: l10n.tr("Error", "报错详情"),
                                    symbol: "exclamationmark.triangle.fill",
                                    accent: Theme.Status.errored,
                                    body: err
                                )
                            }
                        }

                        if agent.bg {
                            let bgSummary = !agent.bgText.isEmpty ? agent.bgText : (digest?.bg ?? "")
                            if !bgSummary.isEmpty {
                                previewBlock(
                                    title: l10n.tr("Background work", "后台任务"),
                                    symbol: "clock.arrow.circlepath",
                                    accent: Theme.Status.errored,
                                    body: bgSummary
                                )
                            }
                        }

                        if let goal = nonEmpty(digest?.goal) ?? nonEmpty(digest?.task) {
                            previewBlock(
                                title: l10n.tr("Goal", "当前目标"),
                                symbol: "target",
                                accent: p.fg2,
                                body: goal
                            )
                        }

                        if agent.state == .waiting, let ask = nonEmpty(digest?.ask) {
                            previewBlock(
                                title: l10n.tr("Waiting prompt", "当前提问"),
                                symbol: "questionmark.bubble",
                                accent: Theme.Status.waiting,
                                body: ask
                            )
                        } else if let last = nonEmpty(digest?.last) {
                            previewBlock(
                                title: l10n.tr("Latest output", "最近输出"),
                                symbol: "text.alignleft",
                                accent: p.fg2,
                                body: last
                            )
                        } else if !agent.errored && !agent.bg {
                            subtleInfoCard(
                                l10n.tr(
                                    "Live transcript summary appears here once the session has recent turns.",
                                    "会话产生最近一轮输出后，这里会自动呈现目标与摘要。"
                                )
                            )
                        }

                        if canTmuxInteract && agent.state == .waiting {
                            VStack(alignment: .leading, spacing: 6) {
                                HStack(spacing: 6) {
                                    Image(systemName: "number.square")
                                        .font(.system(size: 12, weight: .semibold))
                                        .foregroundStyle(Theme.Status.waiting)
                                    Text(l10n.tr("Quick reply options (press ⌥1–9)", "快捷回复选项（按 ⌥1–9）"))
                                        .font(.system(size: 11, weight: .semibold))
                                        .foregroundStyle(p.fg2)
                                    Spacer()
                                }
                                WaitingReplyView(
                                    agent: agent,
                                    l10n: l10n,
                                    onSend: { n in onSendReplyOption(agent, n) },
                                    onJump: { onJump(agent) },
                                    showCollapseHint: false,
                                    onOptionsLoaded: { opts in model.recordOptions(opts, for: agent.paneID) }
                                )
                            }
                        }

                        if !linked.isEmpty {
                            VStack(alignment: .leading, spacing: 6) {
                                sectionLabel(l10n.tr("Linked HQ matters", "关联 HQ 事项"), symbol: "link")
                                ForEach(linked.prefix(3)) { matter in
                                    Button {
                                        onOpenHQMatter(matter)
                                    } label: {
                                        HStack(spacing: 6) {
                                            Circle()
                                                .fill(matter.state == "needs-input" ? Theme.Status.waiting : Theme.Status.working)
                                                .frame(width: 6, height: 6)
                                            Text(matter.title)
                                                .font(.system(size: 12, weight: .medium))
                                                .foregroundStyle(p.fg)
                                                .lineLimit(1)
                                            Spacer(minLength: 4)
                                            Image(systemName: "arrow.up.right")
                                                .font(.system(size: 12))
                                                .foregroundStyle(p.fg3)
                                        }
                                        .padding(.horizontal, 10)
                                        .padding(.vertical, 7)
                                        .background(cardSurface, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
                                        .overlay(
                                            RoundedRectangle(cornerRadius: 8, style: .continuous)
                                                .stroke(p.divider, lineWidth: 0.5)
                                        )
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                        }
                    }
                }
                .padding(16)
            }

            Divider().overlay(p.divider)
            agentActionFooter(agent, canTmuxInteract: canTmuxInteract)
        }
    }

    private func agentHeader(_ agent: Agent, digest: PaletteDigestRow?) -> some View {
        HStack(alignment: .top, spacing: 10) {
            if agent.isSupervisor {
                HQMedallion(
                    state: model.store.hqState,
                    waitingCount: model.store.workerWaiting,
                    size: 32,
                    badgeBG: scheme == .dark ? Color(hex: 0x18181B) : Color(hex: 0xF6F6F8)
                )
            } else if agent.watched {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(scheme == .dark ? Color.white.opacity(0.08) : Color.black.opacity(0.05))
                    .frame(width: 32, height: 32)
                    .overlay(Image(systemName: "eye").font(.system(size: 14)).foregroundStyle(p.fg2))
            } else {
                AgentAvatar(agent: agent)
            }

            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 6) {
                    Text(agent.isSupervisor ? "HQ" : agent.primary)
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(p.fg)
                        .lineLimit(2)
                    Spacer(minLength: 4)
                    if !agent.relativeTimeLabel.isEmpty {
                        Text(agent.relativeTimeLabel)
                            .font(.system(size: 11, design: .monospaced))
                            .foregroundStyle(p.fg3)
                            .monospacedDigit()
                    }
                }

                HStack(spacing: 6) {
                    statusChip(for: agent, kind: digest?.kind)
                    if !agent.paneID.isEmpty {
                        monoChip(agent.paneID)
                    }
                    if !agent.agent.isEmpty && !agent.isSupervisor {
                        Text(agent.agent)
                            .font(.system(size: 11.5))
                            .foregroundStyle(p.fg3)
                            .lineLimit(1)
                    }
                }
            }
        }
    }

    private func agentMetaStrip(_ agent: Agent, digest: PaletteDigestRow?) -> some View {
        HQActionLayout {
            if let proj = nonEmpty(digest?.project) ?? nonEmpty(agent.project) {
                let branch = nonEmpty(digest?.branch)
                let label = branch.map { "\(proj) (\($0))" } ?? proj
                metaChip(symbol: "folder", text: label, tint: p.fg2)
            } else if !agent.secondary.isEmpty {
                metaChip(symbol: "terminal", text: agent.secondary, tint: p.fg2)
            }

            if let ctx = digest?.ctx, ctx > 0 {
                let pct = Int(round(ctx * 100))
                let tint: Color = pct >= 90 ? Theme.Status.waiting : (pct >= 75 ? Theme.Status.errored : p.fg2)
                metaChip(symbol: "gauge.medium", text: "ctx \(pct)%", tint: tint)
            }

            if let rss = digest?.rssMB, rss > 0 {
                let cpuText = (digest?.cpu ?? 0) >= 1 ? String(format: " · %.0f%% CPU", digest?.cpu ?? 0) : ""
                metaChip(symbol: "memorychip", text: "\(rss) MB\(cpuText)", tint: p.fg2)
            }

            if digest?.inMode == true {
                metaChip(symbol: "lock.fill", text: l10n.tr("copy-mode", "滚动模式"), tint: Theme.Status.errored)
            }

            if agent.detached {
                metaChip(symbol: "rectangle.slash", text: l10n.tr("no window", "无窗口"), tint: p.fg3)
            }

            if agent.needsReview {
                let isManual = agent.reviewSource == "manual"
                metaChip(
                    symbol: isManual ? "bookmark.fill" : "circle.inset.filled",
                    text: isManual ? l10n.tr("Pinned review", "手动待回看") : l10n.tr("Needs review", "自动待回看"),
                    tint: Theme.Status.working
                )
            }
        }
    }

    private func hqSupervisorDigestBlock(_ agent: Agent, digest: PaletteDigestRow?) -> some View {
        let blocking = context.blockingMatters.count
        let suggestions = context.activeProposals.count
        let workerWaiting = model.store.workerWaiting
        return VStack(alignment: .leading, spacing: 10) {
            previewBlock(
                title: l10n.tr("Fleet status", "全局态势"),
                symbol: "waveform.path.ecg",
                accent: model.store.hqState == .normal ? Theme.Status.idle : Theme.Status.waiting,
                body: hqSummaryBody(blocking: blocking, suggestions: suggestions)
            )
            if agent.state == .waiting, let ask = nonEmpty(digest?.ask) {
                previewBlock(
                    title: l10n.tr("Waiting prompt", "当前提问"),
                    symbol: "questionmark.bubble",
                    accent: Theme.Status.waiting,
                    body: ask
                )
            } else if let last = nonEmpty(digest?.last) {
                previewBlock(
                    title: l10n.tr("Latest output", "最近输出"),
                    symbol: "text.alignleft",
                    accent: p.fg2,
                    body: last
                )
            }
            HStack(spacing: 8) {
                statMiniCard(
                    title: l10n.tr("Blocking", "阻塞待决"),
                    value: "\(blocking)",
                    tint: blocking > 0 ? Theme.Status.waiting : p.fg3
                )
                statMiniCard(
                    title: l10n.tr("Suggestions", "HQ 建议"),
                    value: "\(suggestions)",
                    tint: suggestions > 0 ? Theme.Status.working : p.fg3
                )
                statMiniCard(
                    title: l10n.tr("Waiting", "待处理"),
                    value: "\(workerWaiting)",
                    tint: workerWaiting > 0 ? Theme.Status.waiting : p.fg3
                )
            }
        }
    }

    private func hqSummaryBody(blocking: Int, suggestions: Int) -> String {
        if blocking > 0 || suggestions > 0 {
            return l10n.tr(
                "\(blocking) blocking decision\(blocking == 1 ? "" : "s") and \(suggestions) suggestion\(suggestions == 1 ? "" : "s") pending. Press ⏎ to jump to HQ pane or ⌘⏎ to open HQ Workspace.",
                "当前有 \(blocking) 项阻塞待决、\(suggestions) 条 HQ 建议。按 ⏎ 跳转 HQ 终端，按 ⌘⏎ 打开 HQ 工作台。"
            )
        }
        return l10n.tr(
            "No pending HQ decisions right now. Press ⏎ to jump to the HQ pane or ⌘⏎ to open HQ Workspace.",
            "目前没有待你拍板的 HQ 事项。按 ⏎ 跳转 HQ 终端，按 ⌘⏎ 打开 HQ 工作台。"
        )
    }

    @ViewBuilder
    private func agentActionFooter(_ agent: Agent, canTmuxInteract: Bool) -> some View {
        VStack(spacing: 8) {
            if canTmuxInteract && model.quickReplyActive {
                HStack(spacing: 8) {
                    Image(systemName: "arrowshape.turn.up.left.fill")
                        .font(.system(size: 12))
                        .foregroundStyle(Color.accentColor)
                    TextField(
                        l10n.tr("Quick reply to \(agent.paneID)… (⏎ send · Esc back)",
                                "直接回复 \(agent.paneID)…（⏎ 发送 · Esc 返回）"),
                        text: $model.quickReplyDraft
                    )
                    .textFieldStyle(.plain)
                    .font(.system(size: 12.5))
                    .foregroundStyle(p.fg)
                    .focused($quickReplyFocused)
                    .onAppear {
                        DispatchQueue.main.async {
                            if model.quickReplyActive {
                                quickReplyFocused = true
                            }
                        }
                    }
                    .onSubmit {
                        let text = model.quickReplyDraft.trimmingCharacters(in: .whitespacesAndNewlines)
                        guard !text.isEmpty else { return }
                        onSendQuickReply(agent, text)
                    }

                    Button {
                        let text = model.quickReplyDraft.trimmingCharacters(in: .whitespacesAndNewlines)
                        guard !text.isEmpty else { return }
                        onSendQuickReply(agent, text)
                    } label: {
                        Text(l10n.tr("Send", "发送"))
                            .font(.system(size: 11.5, weight: .semibold))
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.small)
                    .disabled(model.quickReplyDraft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 8)
                .background(
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .fill(scheme == .dark ? Color.white.opacity(0.06) : Color.black.opacity(0.04))
                )
                .overlay(
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(Color.accentColor.opacity(0.45), lineWidth: 1)
                )
            }

            HStack(spacing: 8) {
                Button {
                    onJump(agent)
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: agent.readableConversation && !agent.sessionID.isEmpty ? "doc.text" : "arrow.up.forward.app")
                            .font(.system(size: 12, weight: .medium))
                        Text(agent.readableConversation && !agent.sessionID.isEmpty
                             ? l10n.tr("Open", "查看")
                             : l10n.tr("Jump", "跳转"))
                            .font(.system(size: 11.5, weight: .semibold))
                        keycap("⏎")
                    }
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.small)

                if agent.isSupervisor {
                    Button {
                        onSecondary(agent)
                    } label: {
                        HStack(spacing: 4) {
                            Text(l10n.tr("HQ Workspace", "HQ 工作台"))
                                .font(.system(size: 11.5, weight: .medium))
                            keycap("⌘⏎")
                        }
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                } else if canTmuxInteract {
                    Button {
                        model.toggleQuickReply()
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "bubble.left")
                                .font(.system(size: 12))
                            Text(l10n.tr("Reply", "快回"))
                                .font(.system(size: 11.5, weight: .medium))
                            keycap("⌘R")
                        }
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.small)

                    if PaletteModel.isReviewableTmuxAgent(agent) {
                        Button {
                            onToggleReview(agent)
                        } label: {
                            HStack(spacing: 4) {
                                Image(systemName: agent.needsReview ? "bookmark.slash" : "bookmark")
                                    .font(.system(size: 12))
                                Text(agent.needsReview ? l10n.tr("Clear", "取消回看") : l10n.tr("Review", "待回看"))
                                    .font(.system(size: 11.5, weight: .medium))
                                keycap("⌘U")
                            }
                        }
                        .buttonStyle(.bordered)
                        .controlSize(.small)
                    }
                }

                Spacer(minLength: 0)
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
    }

    // MARK: - HQ Blocking Matter preview

    private func hqMatterPreview(_ item: PaletteHQMatterItem) -> some View {
        let matter = item.matter
        return VStack(spacing: 0) {
            ScrollView {
                VStack(alignment: .leading, spacing: 12) {
                    HStack(spacing: 8) {
                        badgePill(
                            symbol: "exclamationmark.circle.fill",
                            text: l10n.tr("HQ Blocking", "HQ 阻塞待决"),
                            color: Theme.Status.waiting
                        )
                        Text(matter.stateLabel(l10n))
                            .font(.system(size: 11.5, weight: .medium))
                            .foregroundStyle(p.fg2)
                        Spacer()
                        Text(relativeAge(matter.userInput?.at ?? matter.updatedAt))
                            .font(.system(size: 11, design: .monospaced))
                            .foregroundStyle(p.fg3)
                    }

                    Text(matter.title)
                        .font(.system(size: 15.5, weight: .semibold))
                        .foregroundStyle(p.fg)
                        .fixedSize(horizontal: false, vertical: true)

                    if let input = matter.userInput {
                        if !input.prompt.isEmpty {
                            previewBlock(
                                title: l10n.tr("Decision needed", "待你确认"),
                                symbol: "questionmark.circle",
                                accent: Theme.Status.waiting,
                                body: input.prompt
                            )
                        }
                        if !input.why.isEmpty {
                            previewBlock(
                                title: l10n.tr("Why now", "背景原因"),
                                symbol: "info.circle",
                                accent: p.fg2,
                                body: input.why
                            )
                        }
                        if !input.impact.isEmpty {
                            previewBlock(
                                title: l10n.tr("Impact", "影响范围"),
                                symbol: "bolt.circle",
                                accent: Theme.Status.errored,
                                body: input.impact
                            )
                        }
                        if let choices = input.choices, !choices.isEmpty {
                            VStack(alignment: .leading, spacing: 6) {
                                sectionLabel(l10n.tr("Suggested options", "可选方案"), symbol: "list.bullet")
                                HQActionLayout {
                                    ForEach(Array(choices.enumerated()), id: \.offset) { _, ch in
                                        Text(ch)
                                            .font(.system(size: 11.5, weight: .medium))
                                            .foregroundStyle(p.fg)
                                            .padding(.horizontal, 9)
                                            .padding(.vertical, 4)
                                            .background(cardSurface, in: RoundedRectangle(cornerRadius: 6, style: .continuous))
                                            .overlay(
                                                RoundedRectangle(cornerRadius: 6, style: .continuous)
                                                    .stroke(p.divider, lineWidth: 0.5)
                                            )
                                    }
                                }
                            }
                        }
                    } else if !item.subtitle.isEmpty {
                        previewBlock(
                            title: l10n.tr("Summary", "事项摘要"),
                            symbol: "doc.text",
                            accent: p.fg2,
                            body: item.subtitle
                        )
                    }

                    if !item.linkedPaneIDs.isEmpty {
                        VStack(alignment: .leading, spacing: 6) {
                            sectionLabel(l10n.tr("Linked execution panes", "关联执行窗格"), symbol: "terminal")
                            HQActionLayout {
                                ForEach(item.linkedPaneIDs, id: \.self) { pane in
                                    Button {
                                        onJumpPaneID(pane)
                                    } label: {
                                        HStack(spacing: 5) {
                                            Image(systemName: "arrow.up.forward.app")
                                                .font(.system(size: 12))
                                            Text(pane)
                                                .font(.system(size: 11.5, weight: .semibold, design: .monospaced))
                                        }
                                        .foregroundStyle(p.fg)
                                        .padding(.horizontal, 9)
                                        .padding(.vertical, 5)
                                        .background(cardSurface, in: RoundedRectangle(cornerRadius: 6, style: .continuous))
                                        .overlay(
                                            RoundedRectangle(cornerRadius: 6, style: .continuous)
                                                .stroke(p.divider, lineWidth: 0.5)
                                        )
                                    }
                                    .buttonStyle(.plain)
                                }
                            }
                        }
                    }
                }
                .padding(16)
            }

            Divider().overlay(p.divider)
            HStack(spacing: 8) {
                Button {
                    onOpenHQMatter(matter)
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "square.grid.2x2")
                            .font(.system(size: 12))
                        Text(l10n.tr("Open in HQ", "在 HQ 中处理"))
                            .font(.system(size: 11.5, weight: .semibold))
                        keycap("⏎")
                    }
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.small)

                if let pane = item.primaryLinkedPane {
                    Button {
                        onJumpPaneID(pane)
                    } label: {
                        HStack(spacing: 4) {
                            Text(l10n.tr("Jump \(pane)", "跳到 \(pane)"))
                                .font(.system(size: 11.5, weight: .medium))
                            keycap("⌘⏎")
                        }
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                }

                Spacer(minLength: 0)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
        }
    }

    // MARK: - HQ Proposal preview

    private func hqProposalPreview(_ proposal: HQProposal) -> some View {
        let busy = context.actingProposalID == proposal.id
        return VStack(spacing: 0) {
            ScrollView {
                VStack(alignment: .leading, spacing: 12) {
                    HQActionLayout {
                        badgePill(
                            symbol: proposal.categorySymbol,
                            text: proposal.categoryLabel(l10n),
                            color: proposalTint(proposal)
                        )
                        monoChip(proposal.autonomyLevel)
                        if proposal.isHighHarm {
                            badgePill(symbol: "exclamationmark.triangle", text: l10n.tr("High impact", "高影响"), color: Theme.Status.errored)
                        }
                        if proposal.reversibility == "irreversible" {
                            badgePill(symbol: "lock.shield", text: l10n.tr("Irreversible", "不可逆"), color: Theme.Status.waiting)
                        }
                        if let proj = proposal.project, !proj.isEmpty {
                            metaChip(symbol: "folder", text: proj, tint: p.fg2)
                        }
                    }

                    Text(proposal.summary)
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(p.fg)
                        .fixedSize(horizontal: false, vertical: true)

                    if !proposal.whyNow.isEmpty {
                        previewBlock(
                            title: l10n.tr("Why now", "建议理由"),
                            symbol: "sparkles",
                            accent: p.fg2,
                            body: proposal.whyNow
                        )
                    }

                    if !proposal.proposedAction.isEmpty {
                        previewBlock(
                            title: l10n.tr("Proposed action", "建议动作"),
                            symbol: "arrow.turn.down.right",
                            accent: Theme.Status.working,
                            body: proposal.proposedAction
                        )
                    }
                }
                .padding(16)
            }

            Divider().overlay(p.divider)
            HStack(spacing: 8) {
                Button {
                    onActProposal(proposal, "approve")
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: "checkmark")
                            .font(.system(size: 12, weight: .semibold))
                        Text(l10n.tr("Approve", "批准"))
                            .font(.system(size: 11.5, weight: .semibold))
                        keycap("⌘Y")
                    }
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.small)
                .disabled(busy)

                Button {
                    onActProposal(proposal, "defer")
                } label: {
                    Text(l10n.tr("Snooze", "稍后"))
                        .font(.system(size: 11.5, weight: .medium))
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                .disabled(busy)

                Button {
                    onActProposal(proposal, "dismiss")
                } label: {
                    HStack(spacing: 4) {
                        Text(l10n.tr("Dismiss", "忽略"))
                            .font(.system(size: 11.5, weight: .medium))
                        keycap("⌘D")
                    }
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                .disabled(busy)

                Spacer(minLength: 0)

                Button {
                    onOpenHQWorkspace()
                } label: {
                    HStack(spacing: 4) {
                        Text(l10n.tr("HQ", "进 HQ"))
                            .font(.system(size: 11.5, weight: .medium))
                        keycap("⏎")
                    }
                }
                .buttonStyle(.borderless)
                .controlSize(.small)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
        }
    }

    // MARK: - Command preview

    private func commandPreview(_ cmd: PaletteCommand) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(spacing: 12) {
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .fill(scheme == .dark ? Color.white.opacity(0.08) : Color.black.opacity(0.05))
                    .frame(width: 40, height: 40)
                    .overlay(
                        Image(systemName: cmd.symbol)
                            .font(.system(size: 18, weight: .medium))
                            .foregroundStyle(p.fg)
                    )
                VStack(alignment: .leading, spacing: 3) {
                    Text(cmd.title(l10n))
                        .font(.system(size: 15.5, weight: .semibold))
                        .foregroundStyle(p.fg)
                    if let sc = cmd.shortcut {
                        monoChip(sc)
                    }
                }
                Spacer()
            }

            Text(cmd.subtitle(l10n))
                .font(.system(size: 13))
                .foregroundStyle(p.fg2)
                .fixedSize(horizontal: false, vertical: true)

            Spacer()

            Divider().overlay(p.divider)
            HStack {
                Button {
                    onCommand(cmd)
                } label: {
                    HStack(spacing: 5) {
                        Text(l10n.tr("Run command", "执行指令"))
                            .font(.system(size: 12, weight: .semibold))
                        keycap("⏎")
                    }
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.small)
                Spacer()
            }
        }
        .padding(16)
    }

    private var emptyPreview: some View {
        VStack(spacing: 8) {
            Image(systemName: "rectangle.split.2x1")
                .font(.system(size: 22))
                .foregroundStyle(p.fg3)
            Text(l10n.tr("Select an item to inspect live context", "选中任意会话或事项即可预览实时上下文"))
                .font(.system(size: 12.5))
                .foregroundStyle(p.fg3)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    // MARK: - Shared visual components

    private var cardSurface: Color {
        scheme == .dark ? Color.white.opacity(0.05) : Color.black.opacity(0.035)
    }

    private func previewBlock(title: String, symbol: String, accent: Color, body: String) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            sectionLabel(title, symbol: symbol, color: accent)
            Text(body)
                .font(.system(size: 12.5))
                .foregroundStyle(p.fg)
                .lineSpacing(2.5)
                .fixedSize(horizontal: false, vertical: true)
                .textSelection(.enabled)
                .padding(.horizontal, 11)
                .padding(.vertical, 9)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(cardSurface, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(p.divider, lineWidth: 0.5)
                )
        }
    }

    private func subtleInfoCard(_ text: String) -> some View {
        Text(text)
            .font(.system(size: 12))
            .foregroundStyle(p.fg3)
            .fixedSize(horizontal: false, vertical: true)
            .padding(.horizontal, 11)
            .padding(.vertical, 9)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(cardSurface, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
    }

    private func sectionLabel(_ title: String, symbol: String, color: Color? = nil) -> some View {
        HStack(spacing: 5) {
            Image(systemName: symbol)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(color ?? p.fg3)
            Text(title.uppercased())
                .font(.system(size: 10.5, weight: .bold))
                .kerning(0.5)
                .foregroundStyle(p.fg3)
        }
    }

    private func statMiniCard(title: String, value: String, tint: Color) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(value)
                .font(.system(size: 16, weight: .bold, design: .monospaced))
                .foregroundStyle(tint)
                .monospacedDigit()
            Text(title)
                .font(.system(size: 10.5))
                .foregroundStyle(p.fg3)
                .lineLimit(1)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(cardSurface, in: RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 8, style: .continuous).stroke(p.divider, lineWidth: 0.5))
    }

    static func localizedWaitingKind(_ kind: String, l10n: L10n) -> String {
        let zhKind: String
        switch kind.lowercased() {
        case "permission": zhKind = "权限确认"
        case "plan": zhKind = "方案确认"
        case "question": zhKind = "提问"
        default: zhKind = kind
        }
        return l10n.tr(kind, zhKind)
    }

    static func waitingStatusLabel(kind: String?, l10n: L10n) -> String {
        guard let raw = kind?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty else {
            return l10n.tr("Waiting", "等待回复")
        }
        let localized = localizedWaitingKind(raw, l10n: l10n)
        return l10n.tr("Waiting (\(raw))", "等待回复 (\(localized))")
    }

    private func statusChip(for agent: Agent, kind: String?) -> some View {
        let color: Color
        let label: String
        if agent.errored {
            color = Theme.Status.errored
            label = l10n.tr("Errored", "出错")
        } else if agent.state == .waiting {
            color = Theme.Status.waiting
            label = Self.waitingStatusLabel(kind: kind, l10n: l10n)
        } else if agent.needsReview {
            color = Theme.Status.working
            label = l10n.tr("Needs review", "待回看")
        } else if agent.state == .working {
            color = Theme.Status.working
            label = l10n.tr("Working", "运行中")
        } else {
            color = Theme.Status.idle
            label = l10n.tr("Idle", "空闲")
        }
        return HStack(spacing: 4) {
            Circle().fill(color).frame(width: 6, height: 6)
            Text(label)
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(color)
        }
        .padding(.horizontal, 7)
        .padding(.vertical, 2.5)
        .background(color.opacity(scheme == .dark ? 0.16 : 0.12), in: Capsule())
    }

    private func badgePill(symbol: String, text: String, color: Color) -> some View {
        HStack(spacing: 4) {
            Image(systemName: symbol).font(.system(size: 12, weight: .semibold))
            Text(text).font(.system(size: 11, weight: .semibold))
        }
        .foregroundStyle(color)
        .padding(.horizontal, 7)
        .padding(.vertical, 3)
        .background(color.opacity(scheme == .dark ? 0.18 : 0.12), in: RoundedRectangle(cornerRadius: 5, style: .continuous))
    }

    private func metaChip(symbol: String, text: String, tint: Color) -> some View {
        HStack(spacing: 4) {
            Image(systemName: symbol).font(.system(size: 12))
            Text(text).font(.system(size: 11)).lineLimit(1)
        }
        .foregroundStyle(tint)
        .padding(.horizontal, 7)
        .padding(.vertical, 3)
        .background(cardSurface, in: RoundedRectangle(cornerRadius: 5, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 5, style: .continuous).stroke(p.divider, lineWidth: 0.5))
    }

    private func monoChip(_ text: String) -> some View {
        Text(text)
            .font(.system(size: 11, weight: .medium, design: .monospaced))
            .foregroundStyle(p.fg2)
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(cardSurface, in: RoundedRectangle(cornerRadius: 4, style: .continuous))
            .overlay(RoundedRectangle(cornerRadius: 4, style: .continuous).stroke(p.divider, lineWidth: 0.5))
    }

    private func keycap(_ s: String) -> some View {
        Text(s)
            .font(.system(size: 10, weight: .medium, design: .monospaced))
            .opacity(0.8)
    }

    private func proposalTint(_ proposal: HQProposal) -> Color {
        switch proposal.category {
        case "neglect": return Theme.Status.errored
        case "momentum": return Theme.Status.working
        case "hygiene": return Theme.Status.idle
        case "autonomy_upgrade": return Color.accentColor
        default: return p.fg2
        }
    }

    private func nonEmpty(_ s: String?) -> String? {
        guard let t = s?.trimmingCharacters(in: .whitespacesAndNewlines), !t.isEmpty else { return nil }
        return t
    }

    private func relativeAge(_ unix: Int64) -> String {
        guard unix > 0 else { return "" }
        let delta = max(0, Int(Date().timeIntervalSince1970) - Int(unix))
        if delta < 60 { return "\(delta)s" }
        if delta < 3600 { return "\(delta / 60)m" }
        if delta < 86400 { return "\(delta / 3600)h" }
        return "\(delta / 86400)d"
    }
}

import AppKit
import Combine
import CryptoKit
import SwiftUI

struct HQConversationRow: Identifiable {
    var id: String
    var at: Int64
    var order: UInt64 = 0
    var message: HQWorkspaceMessage?
    var turn: HQChatTurn?
    let changeToken: String

    init(id: String, at: Int64, order: UInt64 = 0, message: HQWorkspaceMessage? = nil, turn: HQChatTurn? = nil) {
        self.id = id
        self.at = at
        self.order = order
        self.message = message
        self.turn = turn
        let text =
            (message?.body ?? "") + (message?.delivery ?? "") + (message?.reply?.response ?? "")
            + (turn?.response ?? "")
        self.changeToken = id + SHA256.hash(data: Data(text.utf8)).map { String(format: "%02x", $0) }.joined()
    }
    static func rows(_ detail: HQWorkspaceDetail?) -> [HQConversationRow] {
        guard let detail else { return [] }
        var rows = detail.messages.map { HQConversationRow(id: $0.id, at: $0.at, order: $0.seq, message: $0) }
        var occurrences: [String: Int] = [:]
        for turn in detail.turns {
            let source = (turn.time ?? "") + turn.prompt + (turn.sessionBreak?.kind ?? "")
            let key = SHA256.hash(data: Data(source.utf8)).map { String(format: "%02x", $0) }.joined()
            let occurrence = occurrences[key, default: 0]
            occurrences[key] = occurrence + 1
            rows.append(
                HQConversationRow(
                    id: "source-" + key + "-\(occurrence)", at: HQChatTimeline.timestamp(turn.time) ?? 0,
                    turn: turn))
        }
        return rows.sorted {
            $0.at == $1.at ? ($0.order == $1.order ? $0.id < $1.id : $0.order < $1.order) : $0.at < $1.at
        }
    }
}

enum HQConversationRowGroup: Identifiable {
    case single(HQConversationRow, Date?)
    case signalGroup(id: String, turns: [HQChatTurn], date: Date?)

    var id: String {
        switch self {
        case .single(let row, _): return row.id
        case .signalGroup(let id, _, _): return id
        }
    }

    /// Collapses consecutive background wake turns (`turn.signal == true`) into one calm
    /// grouped disclosure instead of repeating identical single-turn disclosures down the stream.
    static func group(_ rows: [HQConversationRow], separators: [Date?]) -> [HQConversationRowGroup] {
        var out: [HQConversationRowGroup] = []
        var signalTurns: [HQChatTurn] = []
        var groupID: String?
        var groupDate: Date?

        func flushSignals() {
            guard !signalTurns.isEmpty, let id = groupID else { return }
            out.append(.signalGroup(id: "signal-group-" + id, turns: signalTurns, date: groupDate))
            signalTurns = []
            groupID = nil
            groupDate = nil
        }

        for (index, row) in rows.enumerated() {
            let sep = index < separators.count ? separators[index] : nil
            if row.message == nil, let turn = row.turn, turn.signal == true {
                if groupID == nil {
                    groupID = row.id
                    groupDate = sep
                }
                signalTurns.append(turn)
            } else {
                flushSignals()
                out.append(.single(row, sep))
            }
        }
        flushSignals()
        return out
    }
}

private struct HQTailPreference: PreferenceKey {
    static var defaultValue: CGFloat = .greatestFiniteMagnitude
    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) { value = nextValue() }
}

struct HQWorkspaceConversationView: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var store: HQWorkspaceStore
    /// Native harnesses observe actual tail geometry, not virtual document estimates.
    var scrollObserver: ((ScrollViewProxy, Bool, Bool) -> Void)? = nil
    @State private var atTail = true
    @State private var tailObserved = false
    @State private var followedTail = false
    @State private var lastObservedViewportSize: CGSize = .zero
    @State private var resizeReanchorTask: Task<Void, Never>? = nil
    @State private var positioning = true
    @StateObject private var scrollIntent = HQConversationScrollIntent()
    @State private var newContent = false
    @State private var uncertain: HQWorkspaceMessage?
    @State private var expandedReports: Set<String> = []
    @State private var expandedDecisions: Set<String> = []
    var body: some View {
        let rows = store.cachedConversationRows
        let groups = store.cachedConversationGroups
        GeometryReader { bounds in
            ScrollViewReader { proxy in
                ZStack(alignment: .bottom) {
                    ScrollView {
                        LazyVStack(alignment: .leading, spacing: 16) {
                            if store.detail?.earlierAvailable == true {
                                Button(l10n.tr("Earlier conversation", "更早的对话")) { store.loadEarlier() }
                                    .disabled(store.loading).frame(maxWidth: .infinity)
                            }
                            if rows.isEmpty {
                                if store.detail == nil && store.loading {
                                    HQBrandLoading(label: l10n.tr("Loading conversation…", "正在载入对话…"))
                                } else {
                                    Text(store.detail == nil
                                         ? l10n.tr("Conversation unavailable. You can still answer the current question.", "暂时无法读取对话，仍可答复当前问题。")
                                         : l10n.tr("No conversation yet.", "还没有对话。"))
                                        .font(HQTypography.body).foregroundStyle(.secondary).padding(.vertical, 40)
                                        .frame(maxWidth: .infinity)
                                }
                            }
                            ForEach(groups) { group in
                                VStack(alignment: .leading, spacing: 16) {
                                    switch group {
                                    case .single(let row, let date):
                                        if let date { HQChatTimeSeparator(date: date, l10n: l10n) }
                                        if let message = row.message {
                                            messageRow(message)
                                        } else if let turn = row.turn {
                                            HQTranscriptExchange(l10n: l10n, turn: turn)
                                        }
                                    case .signalGroup(_, let turns, let date):
                                        if let date { HQChatTimeSeparator(date: date, l10n: l10n) }
                                        HQBackgroundCheckGroup(l10n: l10n, turns: turns)
                                    }
                                }.id(group.id)
                            }
                            ForEach(Array(Set(store.detail?.warnings ?? [])).sorted(), id: \.self) { code in
                                Text(hqWorkspaceWarning(code, l10n)).font(HQTypography.caption).foregroundStyle(
                                    .secondary)
                            }
                            Color.clear.frame(height: 1).id("tail")
                                .background(
                                    GeometryReader { geometry in
                                        Color.clear.preference(
                                            key: HQTailPreference.self,
                                            value: geometry.frame(in: .named("workspaceScroll")).maxY)
                                    })
                        }.padding(.horizontal, 20).padding(.vertical, 12)
                            .frame(maxWidth: 780).frame(maxWidth: .infinity)
                            .background(HQEnclosingScrollViewBinder { scrollIntent.bind(scrollView: $0) })
                    }.modifier(HQConversationInitialAnchor())
                        .coordinateSpace(name: "workspaceScroll")
                        .task(id: store.conversationRevealSerial) {
                            positioning = true
                            atTail = true
                            newContent = false
                            let selection = store.selection
                            let scrollIntent = self.scrollIntent
                            let intent = scrollIntent.generation
                            scrollObserver?(proxy, tailObserved && atTail, false)
                            let revealed = await HQConversationTailReveal.run(
                                isCurrent: { selection == store.selection && intent == scrollIntent.generation },
                                reveal: { proxy.scrollTo("tail", anchor: .bottom) },
                                isVisible: { tailObserved && atTail })
                            guard !Task.isCancelled else { return }
                            positioning = false
                            if !revealed { newContent = !(tailObserved && atTail) }
                            scrollObserver?(proxy, tailObserved && atTail, true)
                        }
                        .onChange(of: store.selection) { _, _ in
                            resizeReanchorTask?.cancel()
                            resizeReanchorTask = nil
                            atTail = true
                            tailObserved = false
                            followedTail = false
                            newContent = false
                        }
                        .onChange(of: scrollIntent.generation) { _, _ in
                            resizeReanchorTask?.cancel()
                            resizeReanchorTask = nil
                            followedTail = false
                        }
                        .onDisappear {
                            resizeReanchorTask?.cancel()
                            resizeReanchorTask = nil
                        }
                        .onChange(of: bounds.size) { old, new in
                            guard old != new else { return }
                            let shouldReanchor = (atTail && tailObserved) || followedTail
                            lastObservedViewportSize = new
                            // A delayed correction from an earlier resize must not pull a history reader back.
                            resizeReanchorTask?.cancel()
                            resizeReanchorTask = nil
                            guard shouldReanchor else { return }
                            proxy.scrollTo("tail", anchor: .bottom)
                            guard !positioning else { return }
                            let selection = store.selection
                            let scrollIntent = self.scrollIntent
                            let intent = scrollIntent.generation
                            resizeReanchorTask = Task { @MainActor in
                                // Re-anchor after SwiftUI/AppKit finishes laying out wrapped rows for the new bounds.
                                for _ in 0..<2 {
                                    try? await Task.sleep(nanoseconds: 35_000_000)
                                    guard !Task.isCancelled, selection == store.selection, intent == scrollIntent.generation else { return }
                                    if !(tailObserved && atTail) {
                                        proxy.scrollTo("tail", anchor: .bottom)
                                    }
                                }
                            }
                        }
                        .onPreferenceChange(HQTailPreference.self) { y in
                            tailObserved = y < .greatestFiniteMagnitude
                            atTail = tailObserved && y >= 0 && y <= bounds.size.height + 36
                            if atTail {
                                newContent = false
                                followedTail = true
                                lastObservedViewportSize = bounds.size
                            } else if lastObservedViewportSize == bounds.size || lastObservedViewportSize == .zero {
                                followedTail = false
                                lastObservedViewportSize = bounds.size
                            }
                            scrollObserver?(proxy, tailObserved && atTail, !positioning)
                        }
                        .onChange(of: store.cachedConversationChangeTokens) { old, new in
                            guard old != new else { return }
                            if atTail || old.isEmpty {
                                proxy.scrollTo("tail", anchor: .bottom)
                            } else if Array(new.suffix(old.count)) != old {
                                newContent = true
                            }
                        }
                    if newContent {
                        Button(l10n.tr("Latest messages ↓", "最新消息 ↓")) { store.select(store.selection) }
                        .buttonStyle(.borderedProminent).padding(12)
                    }
                }
            }
        }
        .confirmationDialog(
            l10n.tr(
                "This instruction may already have reached HQ. Sending again could repeat the action.",
                "这条指令可能已送达 HQ，再次发送可能重复执行。"),
            isPresented: Binding(get: { uncertain != nil }, set: { if !$0 { uncertain = nil } }),
            titleVisibility: .visible
        ) {
            Button(l10n.tr("Send again", "确认再次发送")) {
                if let message = uncertain {
                    store.perform(HQWorkspaceAction(op: "retry", id: message.id, acknowledgeUncertain: true))
                    { store.attemptPending() }
                }
                uncertain = nil
            }
            Button(l10n.tr("Cancel", "取消"), role: .cancel) { uncertain = nil }
        }
    }
    private func displayBody(_ message: HQWorkspaceMessage) -> String {
        guard message.speaker == "hq", message.body.count > 360, !expandedReports.contains(message.id) else { return message.body }
        return String(message.body.prefix(360)) + "…"
    }

    @ViewBuilder private func messageRow(_ message: HQWorkspaceMessage) -> some View {
        let decisionStatus = HQMatterBriefingPresentation.resolveDecisionStatus(
            message, matter: store.currentMatter, messages: store.detail?.messages ?? [])
        if let status = decisionStatus, let badge = HQMatterBriefingPresentation.decisionBadge(status, l10n: l10n) {
            historicalDecisionRow(message, badge: badge)
        } else {
            standardMessageRow(message)
        }
    }

    @ViewBuilder private func historicalDecisionRow(_ message: HQWorkspaceMessage, badge: String) -> some View {
        let isExpanded = expandedDecisions.contains(message.id)
        let firstLine = message.body.split(separator: "\n", omittingEmptySubsequences: true).first.map(String.init) ?? message.body
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .center, spacing: 8) {
                Text(badge)
                    .font(HQTypography.caption.weight(.semibold))
                    .foregroundStyle(.secondary)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 2)
                    .background(Color.primary.opacity(0.08), in: Capsule())
                    .accessibilityIdentifier("hq-decision-badge-\(message.id)")
                Text(firstLine)
                    .font(HQTypography.caption)
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                Spacer(minLength: 8)
                Button(l10n.tr(isExpanded ? "Hide old decision" : "Show old decision", isExpanded ? "收起旧选择" : "展开旧选择")) {
                    if isExpanded { expandedDecisions.remove(message.id) }
                    else { expandedDecisions.insert(message.id) }
                }
                .buttonStyle(.borderless)
                .font(HQTypography.caption)
                .accessibilityIdentifier("hq-decision-toggle-\(message.id)")
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(Color.primary.opacity(0.025), in: RoundedRectangle(cornerRadius: 8))
            .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(Color.primary.opacity(0.08)))
            .accessibilityIdentifier("hq-historical-decision-\(message.id)")

            if isExpanded {
                HQChatBubble(l10n: l10n, user: false, label: "HQ", bodyText: message.body)
                    .opacity(0.78)
            }
        }
    }

    @ViewBuilder private func standardMessageRow(_ message: HQWorkspaceMessage) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HQChatBubble(
                l10n: l10n, user: message.speaker == "user",
                label: message.speaker == "user" ? l10n.tr("You", "你") : "HQ", bodyText: displayBody(message))
            if message.speaker == "hq", message.body.count > 360 {
                Button(l10n.tr(expandedReports.contains(message.id) ? "Collapse record" : "Read full record",
                               expandedReports.contains(message.id) ? "收起记录" : "展开完整记录")) {
                    if expandedReports.contains(message.id) { expandedReports.remove(message.id) }
                    else { expandedReports.insert(message.id) }
                }.buttonStyle(.borderless).font(HQTypography.caption)
            }
            if message.speaker == "user" {
                HStack(spacing: 8) {
                    Spacer(minLength: 40)
                    Text(hqDeliveryLabel(message, l10n)).font(HQTypography.caption).foregroundStyle(
                        message.delivery == "uncertain" ? Theme.Status.errored : Color.secondary)
                    if message.delivery == "pending" {
                        Button(
                            store.delivering ? l10n.tr("Sending…", "发送中…") : l10n.tr("Retry", "重试")
                        ) { store.attemptPending() }.disabled(store.delivering)
                        Button(l10n.tr("Cancel send", "取消发送")) {
                            store.perform(HQWorkspaceAction(op: "cancel", id: message.id))
                        }
                    } else if message.delivery == "uncertain" {
                        Button(l10n.tr("Send again…", "再次发送…")) { uncertain = message }
                    }
                }.font(HQTypography.caption).buttonStyle(.borderless).disabled(store.acting)
                if let evidence = message.evidence, !evidence.isEmpty {
                    DisclosureGroup(l10n.tr("Delivery evidence", "送达凭据")) {
                        Text(evidence).font(HQTypography.code).textSelection(.enabled)
                    }.font(HQTypography.caption).foregroundStyle(.secondary).padding(.leading, 40)
                }
                if let reply = message.reply { HQChatResponse(l10n: l10n, turn: reply) }
            }
        }
    }
}

struct HQBackgroundCheckGroup: View {
    let l10n: L10n
    let turns: [HQChatTurn]
    var body: some View {
        let title = turns.count == 1
            ? l10n.tr("Background check", "后台自动巡检")
            : l10n.tr("Background checks · \(turns.count)", "后台自动巡检 · \(turns.count) 次")
        DisclosureGroup(title) {
            VStack(alignment: .leading, spacing: 14) {
                ForEach(Array(turns.enumerated()), id: \.offset) { idx, turn in
                    VStack(alignment: .leading, spacing: 8) {
                        if let t = turn.time, !t.isEmpty {
                            Text(t).font(HQTypography.caption).foregroundStyle(.tertiary)
                        }
                        Text(turn.prompt).font(HQTypography.code).textSelection(.enabled)
                        HQChatResponse(l10n: l10n, turn: turn, speakerLabel: "HQ")
                    }
                    if idx + 1 < turns.count { Divider() }
                }
            }.padding(.top, 8)
        }.font(HQTypography.caption).foregroundStyle(.secondary)
    }
}

struct HQTranscriptExchange: View {
    let l10n: L10n
    let turn: HQChatTurn
    var speakerLabel = "HQ"
    var icon: String?
    var body: some View {
        if let sessionBreak = turn.sessionBreak {
            Label(l10n.tr("HQ conversation changed", "HQ 会话已切换"), systemImage: "arrow.triangle.2.circlepath")
                .font(HQTypography.caption).foregroundStyle(.secondary).help(sessionBreak.kind)
        }
        if turn.signal == true || turn.isSystemWake {
            DisclosureGroup(turn.isSystemWake ? l10n.tr("gtmux · System wake", "gtmux · 系统唤醒") : l10n.tr("Background check", "后台自动巡检")) {
                VStack(alignment: .leading, spacing: 10) {
                    Text(turn.prompt).font(HQTypography.code).textSelection(.enabled)
                    HQChatResponse(l10n: l10n, turn: turn, speakerLabel: speakerLabel, icon: icon)
                }.padding(.top, 8)
            }.font(HQTypography.caption).foregroundStyle(.secondary)
        } else {
            VStack(alignment: .leading, spacing: 12) {
                if !turn.prompt.isEmpty {
                    HQChatBubble(
                        l10n: l10n, user: turn.from == nil || turn.from?.kind == "user",
                        label: turn.from?.kind == "hq" ? "HQ" : turn.from?.label ?? l10n.tr("You", "你"),
                        bodyText: turn.prompt,
                        speakerAgent: turn.from?.agent)
                }
                HQChatResponse(l10n: l10n, turn: turn, speakerLabel: speakerLabel, icon: icon)
            }
        }
    }
}

struct HQChatResponse: View {
    let l10n: L10n
    let turn: HQChatTurn
    var speakerLabel = "HQ"
    var icon: String?
    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            if let segments = turn.segments, !segments.isEmpty {
                ForEach(Array(segments.enumerated()), id: \.offset) { _, segment in
                    if let text = segment.text, !text.isEmpty {
                        HQChatBubble(l10n: l10n, user: false, label: speakerLabel, bodyText: text, icon: icon)
                    }
                    if let steps = segment.steps, !steps.isEmpty {
                        DisclosureGroup(l10n.tr("Work details · \(steps.count)", "执行详情 · \(steps.count)")) {
                            ForEach(Array(steps.enumerated()), id: \.offset) { _, step in
                                VStack(alignment: .leading, spacing: 4) {
                                    Text(step.title).font(HQTypography.rowTitle)
                                    if let detail = step.detail {
                                        Text(detail).font(HQTypography.code)
                                            .textSelection(.enabled)
                                    }
                                }.padding(.vertical, 6)
                            }
                        }.font(HQTypography.caption).padding(.horizontal, 36)
                    }
                }
            } else if !turn.response.isEmpty {
                HQChatBubble(
                    l10n: l10n, user: false, label: speakerLabel, bodyText: turn.response, icon: icon)
            }
        }
    }
}

func hqDeliveryLabel(_ m: HQWorkspaceMessage, _ l: L10n) -> String {
    switch m.delivery {
    case "delivered": return l.tr("Delivered to HQ", "已送达 HQ")
    case "accepted-queue": return l.tr("Accepted in HQ queue", "已进入 HQ 队列")
    case "submitting": return l.tr("Confirming delivery…", "正在确认送达…")
    case "cancelled": return l.tr("Withdrawn before delivery", "已撤回，未送达")
    case "uncertain": return l.tr("Delivery unconfirmed", "未能确认送达")
    default:
        switch m.reason {
        case "hq-busy": return l.tr("Saved · HQ is working", "已保存 · 等待 HQ 空闲")
        case "hq-waiting": return l.tr("Saved · HQ needs input in Terminal", "已保存 · HQ 正在等待终端输入")
        case "refused-draft": return l.tr("Saved · preserving HQ input draft", "已保存 · HQ 输入框有草稿")
        case "hq-input-locked": return l.tr("Saved · another HQ input is in progress", "已保存 · 等待其他 HQ 输入结束")
        case "hq-input-lock-failed": return l.tr("Saved · HQ input lock unavailable", "已保存 · HQ 输入锁暂不可用")
        case "matter-closed": return l.tr("Saved · matter is closed", "已保存 · 事项已结束，暂停送达")
        case "hq-offline": return l.tr("Saved · HQ is not running", "已保存 · HQ 尚未运行")
        default: return l.tr("Saved · pending delivery", "已保存 · 待送达")
        }
    }
}

func hqConversationStatus(_ status: String, _ l: L10n) -> String {
    switch status {
    case "working": return l.tr("Working", "运行中")
    case "waiting": return l.tr("Needs input", "等待输入")
    case "idle": return l.tr("Idle", "空闲")
    default: return l.tr("Status unavailable", "状态未知")
    }
}
func hqWorkspaceWarning(_ code: String, _ l: L10n) -> String {
    switch code {
    case "reply-source-limit":
        return l.tr(
            "Reply previews cover the latest eight HQ conversation sources. Older original records are retained.",
            "回复预览覆盖最近八个 HQ 会话来源，更早的原始记录仍保留。")
    case "reply-source-unavailable":
        return l.tr(
            "An original reply record could not be read. Saved instructions remain available.",
            "部分原始回复暂不可读，已保存的指令仍可查看。")
    case "large-reply-original-only":
        return l.tr(
            "A large source reply is available in the original conversation, not in this bounded preview.",
            "超长回复请在原始会话中查看，当前预览未载入全文。")
    case "source-tail-limited":
        return l.tr(
            "Source history is a bounded preview. Open the original conversation for the full record.",
            "原始历史为有限预览，完整记录请在原始会话中查看。")
    case "activity-limited": return l.tr("Showing the latest 200 activity records.", "显示最近 200 条运行记录。")
    case "participant-history-limited":
        return l.tr(
            "Showing up to 200 recent turns within the selected interval. Older source records are unchanged.",
            "当前显示所选时段内最近 200 轮对话，更早的原始记录仍保留。")
    case "undated-turn-omitted":
        return l.tr(
            "Records without a source timestamp cannot be placed in this interval.", "没有来源时间的记录无法归入所选时段。")
    default: return code
    }
}

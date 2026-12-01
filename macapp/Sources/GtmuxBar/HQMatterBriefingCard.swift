import SwiftUI

struct HQMatterBriefingSummary: Equatable {
    var statusLine: String
    var health: String
    var isStale: Bool
    var isNeedsInput: Bool
    var isActive: Bool
    var humanActionNeeded: Bool
    var summaryText: String?
    var nextStep: String?
}

/// Pure Human-in-the-Loop briefing and decision-status presentation helpers shared across views and tests.
enum HQMatterBriefingPresentation {
    static let staleNoSessionSeconds: Int64 = 24 * 3600
    static let staleDefaultSeconds: Int64 = 48 * 3600

    static func statusCheckPrompt(title: String, zh: Bool) -> String {
        if zh {
            return "请核查事项「\(title)」的最新进展，并按「目标与结论 → 当前进展与卡点 → 是否需要我介入」给出简明人话简报。"
        }
        return "Please check the latest status of “\(title)” and reply with a concise Human-in-the-Loop briefing: goal & verdict, current progress & blockers, and whether my input is needed."
    }

    static func formatAge(_ seconds: Int64, zh: Bool) -> String {
        let clamped = max(0, seconds)
        if clamped < 60 { return zh ? "刚刚" : "just now" }
        if clamped < 3600 {
            let mins = clamped / 60
            return zh ? "\(mins) 分钟" : "\(mins)m"
        }
        if clamped < 86400 {
            let hours = clamped / 3600
            return zh ? "\(hours) 小时" : "\(hours)h"
        }
        let days = clamped / 86400
        return zh ? "\(days) 天" : "\(days)d"
    }

    static func summarize(
        matter: HQMatter,
        briefing: HQMatterBriefing?,
        liveWorkers: [HQCandidate],
        sourcesKnown: Bool,
        now: Int64 = Int64(Date().timeIntervalSince1970),
        l10n: L10n
    ) -> HQMatterBriefingSummary {
        let zh = l10n.lang == "zh"
        let hasOngoingExec = matter.activeParticipants.contains {
            $0.role == "execution" && ($0.until == nil || $0.until == 0)
        }
        let liveKnown = (briefing?.liveSessionsKnown ?? false) || !hasOngoingExec || sourcesKnown
        let activeCount: Int
        let workingCount: Int
        let waitingCount: Int
        if let b = briefing, b.liveSessionsKnown {
            activeCount = b.activeSessionCount
            workingCount = b.workingSessionCount
            waitingCount = b.waitingSessionCount
        } else {
            activeCount = liveWorkers.count
            workingCount = liveWorkers.filter { $0.status == "working" }.count
            waitingCount = liveWorkers.filter { $0.status == "waiting" }.count
        }

        let lastAt = briefing?.lastActivityAt ?? matter.updatedAt
        let idleSec: Int64
        if let bIdle = briefing?.idleSeconds, briefing?.lastActivityAt != nil {
            idleSec = max(0, bIdle)
        } else if lastAt > 0, now > lastAt {
            idleSec = now - lastAt
        } else {
            idleSec = 0
        }

        let health: String
        let isStale: Bool
        let humanNeeded: Bool
        if let b = briefing {
            health = b.health
            isStale = b.stale == true
            humanNeeded = b.humanActionNeeded
        } else {
            switch matter.state {
            case "completed", "closed":
                health = "terminal"
                isStale = false
                humanNeeded = false
            case "needs-input":
                let unanswered = matter.userInput != nil && matter.userInput?.answerId == nil
                health = unanswered ? "needs-input" : "quiet"
                isStale = unanswered && idleSec >= staleNoSessionSeconds
                humanNeeded = unanswered
            default:
                if workingCount > 0 || waitingCount > 0 {
                    health = "active"
                    isStale = false
                    humanNeeded = waitingCount > 0
                } else if (liveKnown && activeCount == 0 && idleSec >= staleNoSessionSeconds)
                    || idleSec >= staleDefaultSeconds
                {
                    health = "stale"
                    isStale = true
                    humanNeeded = true
                } else {
                    health = "quiet"
                    isStale = false
                    humanNeeded = false
                }
            }
        }

        var segments: [String] = [matter.stateLabel(l10n)]
        if health == "held" {
            segments.append(l10n.tr("Held on external condition", "等待外部条件"))
        }
        if matter.state == "open" || (matter.state == "needs-input" && matter.userInput?.answerId != nil) {
            if isStale && lastAt > 0 {
                let age = formatAge(idleSec, zh: zh)
                segments.append(zh ? "\(age)无更新" : "No updates for \(age)")
            }
            if liveKnown {
                if workingCount > 0 {
                    segments.append(
                        zh
                            ? "\(workingCount) 个会话工作中"
                            : "\(workingCount) session\(workingCount == 1 ? "" : "s") working")
                } else if waitingCount > 0 {
                    segments.append(
                        zh
                            ? "\(waitingCount) 个会话等待输入"
                            : "\(waitingCount) session\(waitingCount == 1 ? "" : "s") waiting")
                } else if activeCount > 0 {
                    segments.append(
                        zh
                            ? "\(activeCount) 个活跃会话"
                            : "\(activeCount) active session\(activeCount == 1 ? "" : "s")")
                } else {
                    segments.append(l10n.tr("No active sessions", "无活跃会话"))
                }
            }
            if !isStale && lastAt > 0 {
                let age = formatAge(idleSec, zh: zh)
                segments.append(
                    idleSec < 60
                        ? l10n.tr("Updated just now", "刚刚更新")
                        : (zh ? "\(age)前更新" : "Updated \(age) ago"))
            }
        } else if lastAt > 0 && health != "terminal" {
            let age = formatAge(idleSec, zh: zh)
            segments.append(
                idleSec < 60
                    ? l10n.tr("Updated just now", "刚刚更新")
                    : (zh ? "\(age)前更新" : "Updated \(age) ago"))
        }

        let summaryCandidate = (briefing?.summary ?? matter.assessment ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let summaryText = summaryCandidate.isEmpty ? nil : summaryCandidate
        let nextCandidate = (briefing?.nextStep ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let nextStep = (!nextCandidate.isEmpty && nextCandidate != summaryText) ? nextCandidate : nil

        return HQMatterBriefingSummary(
            statusLine: segments.joined(separator: " · "),
            health: health,
            isStale: isStale,
            isNeedsInput: health == "needs-input",
            isActive: health == "active",
            humanActionNeeded: humanNeeded,
            summaryText: summaryText,
            nextStep: nextStep)
    }

    static func resolveDecisionStatus(
        _ message: HQWorkspaceMessage,
        matter: HQMatter?,
        messages: [HQWorkspaceMessage]
    ) -> String? {
        if let explicit = message.decisionStatus, !explicit.isEmpty {
            return explicit
        }
        guard message.speaker == "hq", message.kind == "decision" else { return nil }
        if matter?.state == "needs-input", matter?.userInput?.id == message.id {
            return matter?.userInput?.answerId == nil ? "active" : "answered"
        }
        if messages.contains(where: { $0.speaker == "user" && $0.delivery != "cancelled" && $0.replyTo == message.id }) {
            return "answered"
        }
        if messages.contains(where: { $0.speaker == "hq" && $0.replyTo == message.id }) {
            return "withdrawn"
        }
        return "superseded"
    }

    static func decisionBadge(_ status: String, l10n: L10n) -> String? {
        switch status {
        case "withdrawn": return l10n.tr("Withdrawn", "已撤回")
        case "answered": return l10n.tr("Answered", "已答复")
        case "superseded": return l10n.tr("Resolved", "已处理")
        default: return nil
        }
    }
}

struct HQMatterBriefingCard: View {
    let l10n: L10n
    let matter: HQMatter
    let summary: HQMatterBriefingSummary
    @State private var expanded = false

    private var accentColor: Color {
        if summary.isNeedsInput { return Theme.Status.waiting }
        if summary.isStale { return Theme.Status.errored }
        if summary.isActive { return Theme.Status.working }
        if summary.health == "terminal" { return Theme.Status.idle }
        return Color.secondary
    }

    private var symbolName: String {
        if summary.isNeedsInput { return "bubble.left.and.bubble.right.fill" }
        if summary.isStale { return "exclamationmark.triangle.fill" }
        if summary.isActive { return "circle.circle.fill" }
        if summary.health == "held" { return "pause.circle.fill" }
        if summary.health == "terminal" { return "checkmark.circle.fill" }
        return "clock"
    }

    private var actionBadgeText: String {
        if summary.isNeedsInput { return l10n.tr("Decision needed", "请你拍板") }
        if summary.humanActionNeeded { return l10n.tr("Review suggested", "建议你介入") }
        if summary.health == "terminal" { return l10n.tr("Ended", "已收口") }
        return l10n.tr("No action needed", "暂无需介入")
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .center, spacing: 8) {
                Image(systemName: symbolName)
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(accentColor)
                    .accessibilityHidden(true)
                Text(summary.statusLine)
                    .font(HQTypography.rowTitle)
                    .foregroundStyle(summary.isStale || summary.isNeedsInput ? accentColor : .primary)
                    .fixedSize(horizontal: false, vertical: true)
                    .accessibilityIdentifier("hq-briefing-status-line")
                Spacer(minLength: 8)
                Text(actionBadgeText)
                    .font(HQTypography.caption.weight(.medium))
                    .foregroundStyle(summary.humanActionNeeded ? accentColor : .secondary)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 3)
                    .background(
                        (summary.humanActionNeeded ? accentColor : Color.primary).opacity(0.10),
                        in: Capsule())
                    .accessibilityIdentifier("hq-briefing-action-badge")
            }

            if let text = summary.summaryText {
                let isLong = text.count > 220
                Text(isLong && !expanded ? String(text.prefix(220)) + "…" : text)
                    .font(HQTypography.body)
                    .foregroundStyle(.primary)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
                    .accessibilityIdentifier("hq-briefing-summary")
                if isLong {
                    Button(l10n.tr(expanded ? "Show less" : "Show full briefing", expanded ? "收起简报" : "展开完整简报")) {
                        expanded.toggle()
                    }
                    .buttonStyle(.borderless)
                    .font(HQTypography.caption)
                }
            } else {
                Text(l10n.tr("No summary recorded yet. Use Check latest status to ask HQ for a briefing.", "尚无当前评估，可点击「核查最新进度」让 HQ 给出简明汇报。"))
                    .font(HQTypography.body)
                    .foregroundStyle(.secondary)
                    .accessibilityIdentifier("hq-briefing-empty-summary")
            }

            if let nextStep = summary.nextStep {
                HStack(alignment: .top, spacing: 6) {
                    Text(l10n.tr("Next:", "下一步："))
                        .font(HQTypography.caption.weight(.semibold))
                        .foregroundStyle(.secondary)
                    Text(nextStep)
                        .font(HQTypography.caption)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                        .textSelection(.enabled)
                }
                .accessibilityIdentifier("hq-briefing-next-step")
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(
            (summary.isStale || summary.isNeedsInput ? accentColor.opacity(0.08) : Color.primary.opacity(0.035)),
            in: RoundedRectangle(cornerRadius: 10))
        .overlay(
            RoundedRectangle(cornerRadius: 10)
                .strokeBorder(summary.isStale || summary.isNeedsInput ? accentColor.opacity(0.35) : Color.primary.opacity(0.08)))
        .accessibilityIdentifier("hq-matter-briefing-card")
    }
}

struct HQMatterActionBar: View {
    let l10n: L10n
    let matter: HQMatter
    let acting: Bool
    let onCheckStatus: () -> Void
    let onAddGuidance: () -> Void
    let onRequestComplete: () -> Void
    let onRequestClose: () -> Void
    let onReopen: () -> Void

    var body: some View {
        let isActive = matter.state == "open" || matter.state == "needs-input"
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                if isActive {
                    Button(action: onCheckStatus) {
                        Label(l10n.tr("Check latest status", "核查最新进度"), systemImage: "text.magnifyingglass")
                            .font(HQTypography.caption.weight(.medium))
                    }
                    .buttonStyle(.bordered)
                    .disabled(acting)
                    .accessibilityIdentifier("hq-action-check-status")

                    Button(action: onAddGuidance) {
                        Label(l10n.tr("Add guidance", "补充指示"), systemImage: "square.and.pencil")
                            .font(HQTypography.caption.weight(.medium))
                    }
                    .buttonStyle(.bordered)
                    .disabled(acting)
                    .accessibilityIdentifier("hq-action-add-guidance")

                    Button(action: onRequestComplete) {
                        Label(l10n.tr("Mark completed", "标记完成"), systemImage: "checkmark.circle")
                            .font(HQTypography.caption.weight(.medium))
                    }
                    .buttonStyle(.bordered)
                    .disabled(acting)
                    .accessibilityIdentifier("hq-action-mark-completed")

                    Button(action: onRequestClose) {
                        Label(l10n.tr("Close matter", "结束事项"), systemImage: "xmark.circle")
                            .font(HQTypography.caption.weight(.medium))
                    }
                    .buttonStyle(.bordered)
                    .disabled(acting)
                    .accessibilityIdentifier("hq-action-close-matter")
                } else {
                    Button(action: onReopen) {
                        Label(l10n.tr("Continue following", "继续跟进"), systemImage: "arrow.uturn.forward")
                            .font(HQTypography.caption.weight(.medium))
                    }
                    .buttonStyle(.bordered)
                    .disabled(acting)
                    .accessibilityIdentifier("hq-action-reopen-matter")
                }
            }
        }
        .fixedSize(horizontal: false, vertical: true)
        .accessibilityIdentifier("hq-matter-action-bar")
    }
}

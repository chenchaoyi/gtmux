import SwiftUI

/// A brief over explicit records. Full navigation remains in the sidebar.
struct HQWorkspaceOverview: View {
    @ObservedObject var l10n: L10n
    @ObservedObject var store: HQWorkspaceStore
    @State private var allMatters: HQMatterGroup?

    var body: some View {
        GeometryReader { bounds in
            ScrollView {
                VStack(alignment: .leading, spacing: 24) {
                    HStack(alignment: .top, spacing: 12) {
                        VStack(alignment: .leading, spacing: 6) {
                            Text(l10n.tr("Overview", "总览")).font(HQTypography.title)
                            Text(l10n.tr("Decisions, progress and changes in the last 24 hours.", "需要你决定的事、最新进展，以及最近 24 小时的变化。"))
                                .font(HQTypography.body).foregroundStyle(.secondary)
                        }
                        Spacer(minLength: 4)
                        Button(l10n.tr("Talk to HQ", "与 HQ 对话")) { store.select(.conversation) }
                    }
                    let proposals = HQOverviewModel.proposals(in: store.snapshot)
                    if store.snapshot?.matters.isEmpty == true {
                        HQWorkspaceEmptyMatters(l10n: l10n, store: store)
                        if !proposals.isEmpty { proposalsSection(proposals) }
                    } else {
                        if bounds.size.width >= 780 && !HQMatterGroup.needsInput.matters(in: store.snapshot).isEmpty
                            && !HQMatterGroup.following.matters(in: store.snapshot).isEmpty {
                            HStack(alignment: .top, spacing: 20) {
                                matterSection(.needsInput)
                                matterSection(.following)
                            }
                        } else {
                            matterSection(.needsInput)
                            matterSection(.following)
                        }
                        if !HQMatterGroup.awaitingHQ.matters(in: store.snapshot).isEmpty { matterSection(.awaitingHQ) }
                        let heldMatters = HQMatterGroup.onHold.matters(in: store.snapshot)
                        if !heldMatters.isEmpty {
                            HStack(spacing: 8) {
                                StatusBadge(status: HQMatterGroup.onHold.status, size: 15).accessibilityHidden(true)
                                Text(l10n.tr(
                                    "On hold · \(heldMatters.count)",
                                    "等待与暂缓 · \(heldMatters.count) 项"
                                )).font(HQTypography.body).foregroundStyle(.secondary)
                                Spacer(minLength: 4)
                                Button(l10n.tr("View all", "查看全部")) { allMatters = .onHold }
                                    .buttonStyle(.borderless)
                                    .accessibilityIdentifier("hq-overview-on-hold-all")
                            }.padding(.horizontal, 12).padding(.vertical, 8)
                                .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8))
                        }
                        if !proposals.isEmpty { proposalsSection(proposals) }
                        recentChanges
                    }
                    Divider()
                    HStack(spacing: 10) {
                        Button { store.select(.resource(.board)) } label: {
                            Label(HQResourcePage.board.title(l10n), systemImage: HQResourcePage.board.symbol)
                        }.buttonStyle(.borderless)
                        Text(l10n.tr("Live fleet posture, pending decisions, and handoff log", "实时舰队态势、待定决策与交接记录"))
                            .font(HQTypography.caption).foregroundStyle(.secondary)
                    }
                }.padding(22).frame(maxWidth: 1000, alignment: .leading).frame(maxWidth: .infinity)
            }
        }
        .sheet(item: $allMatters) { group in
            HQOverviewMatterPicker(l10n: l10n, group: group, matters: group.matters(in: store.snapshot)) {
                allMatters = nil
                store.select(.matter($0))
            } close: { allMatters = nil }
        }
    }

    private func matterSection(_ group: HQMatterGroup) -> some View {
        let matters = group.matters(in: store.snapshot)
        let items = HQOverviewModel.items(group, in: store.snapshot)
        let remaining = HQOverviewModel.remaining(group, in: store.snapshot)
        return VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 7) {
                StatusBadge(status: group.status, size: 17).accessibilityHidden(true)
                Text(group.title(l10n)).font(HQTypography.section)
                if group == .needsInput && !matters.isEmpty {
                    Text(l10n.tr("Blocking", "阻塞待决"))
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(Theme.Status.waiting)
                        .padding(.horizontal, 7)
                        .padding(.vertical, 2)
                        .background(Theme.Status.waiting.opacity(0.12), in: RoundedRectangle(cornerRadius: 5))
                        .accessibilityIdentifier("hq-overview-blocking-badge")
                }
                Text("\(items.count) / \(matters.count)").font(HQTypography.body.monospacedDigit()).foregroundStyle(.secondary)
                    .accessibilityLabel(l10n.tr("Showing \(items.count) of \(matters.count)", "已显示 \(items.count) 项，共 \(matters.count) 项"))
                Spacer(minLength: 4)
            }
            if matters.isEmpty {
                Text(group == .needsInput
                     ? l10n.tr("Nothing needs your input right now.", "目前没有待你处理的事项。")
                     : l10n.tr("No matters are being followed.", "目前没有跟进中的事项。"))
                    .font(HQTypography.body).foregroundStyle(.secondary).padding(.vertical, 10)
            } else {
                VStack(spacing: 0) {
                    ForEach(items) { item in
                        if item.id != items.first?.id { Divider().padding(.horizontal, 12) }
                        if let matter = matters.first(where: { $0.id == item.matterId }) {
                            HQOverviewMatterRow(l10n: l10n, item: item, matter: matter,
                                                workers: store.sourcesKnown ? HQOverviewModel.workers(matter, in: store.snapshot) : [],
                                                sourcesKnown: store.sourcesKnown) {
                                store.select(.matter(matter.id))
                            }
                        }
                    }
                    if remaining > 0 {
                        Divider()
                        Button { allMatters = group } label: {
                            HStack(spacing: 10) {
                                Image(systemName: "rectangle.stack").font(HQTypography.body).foregroundStyle(Color.accentColor)
                                VStack(alignment: .leading, spacing: 3) {
                                    Text(l10n.tr("View \(remaining) more",
                                                 "查看其余 \(remaining) 项"))
                                        .font(HQTypography.rowTitle)
                                    Text(l10n.tr("Showing \(items.count) of \(matters.count)", "已显示 \(items.count) / \(matters.count) 项"))
                                        .font(HQTypography.caption).foregroundStyle(.secondary)
                                }
                                Spacer(minLength: 4)
                                Image(systemName: "chevron.right").font(HQTypography.caption).foregroundStyle(Color.accentColor)
                            }.frame(maxWidth: .infinity, minHeight: 38, alignment: .leading)
                                .padding(.horizontal, 12).padding(.vertical, 9).contentShape(Rectangle())
                        }.buttonStyle(.plain).background(Color.accentColor.opacity(0.06))
                            .accessibilityIdentifier("hq-overview-all-\(group.rawValue)")
                            .accessibilityLabel(l10n.tr("View \(remaining) more · \(group.title(l10n))",
                                                       "查看其余 \(remaining) 项 · \(group.title(l10n))"))
                    }
                }.background(Color.primary.opacity(0.025), in: RoundedRectangle(cornerRadius: 10))
                    .clipShape(RoundedRectangle(cornerRadius: 10))
                    .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(Color.primary.opacity(0.08)))
            }
        }.frame(maxWidth: .infinity, alignment: .leading)
    }

    private func proposalsSection(_ proposals: [HQProposal]) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 8) {
                    Image(systemName: "sparkles")
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(Color.accentColor)
                        .accessibilityHidden(true)
                    Text(l10n.tr("HQ Suggestions", "HQ 建议")).font(HQTypography.section)
                    Text("\(proposals.count)")
                        .font(HQTypography.body.monospacedDigit())
                        .foregroundStyle(.secondary)
                    Spacer(minLength: 8)
                    Button {
                        store.resources.knowledgeNavigation.sectionTab = .calibration
                        store.select(.resource(.knowledge))
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "slider.horizontal.3")
                                .font(.system(size: 12, weight: .medium))
                                .accessibilityHidden(true)
                            Text(l10n.tr("Tune HQ", "调教 HQ"))
                                .font(HQTypography.caption)
                        }
                    }
                    .buttonStyle(.borderless)
                    .foregroundStyle(.secondary)
                    .accessibilityIdentifier("hq-overview-tune-hq")
                }
                Text(l10n.tr("Non-blocking · optional suggestions from HQ", "不阻塞执行 · HQ 主动建议"))
                    .font(HQTypography.caption)
                    .foregroundStyle(.secondary)
            }
            VStack(spacing: 0) {
                ForEach(proposals) { proposal in
                    if proposal.id != proposals.first?.id {
                        Divider().padding(.horizontal, 16)
                    }
                    HQProposalRow(
                        l10n: l10n,
                        proposal: proposal,
                        isBusy: store.actingProposalId == proposal.id,
                        disabled: store.acting || store.actingProposalId != nil
                    ) { action, reason in
                        Task {
                            await store.actOnProposal(id: proposal.id, action: action, reason: reason)
                        }
                    }
                }
            }
            .background(Color.primary.opacity(0.025), in: RoundedRectangle(cornerRadius: 10))
            .clipShape(RoundedRectangle(cornerRadius: 10))
            .overlay(RoundedRectangle(cornerRadius: 10).strokeBorder(Color.primary.opacity(0.08)))
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("hq-overview-proposals")
    }

    private var recentChanges: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text(l10n.tr("Recent changes", "最近变化")).font(HQTypography.section)
                Text(l10n.tr("24 hours", "24 小时")).font(HQTypography.caption).foregroundStyle(.secondary)
                Spacer()
                Button(l10n.tr("All activity", "全部运行记录")) { store.select(.activity) }
                    .font(HQTypography.caption)
            }
            if let overview = store.snapshot?.overview {
                if overview.recent.isEmpty {
                    Text(l10n.tr("No recorded matter changes in this period.", "这段时间没有可展示的事项变化。"))
                        .font(HQTypography.body).foregroundStyle(.secondary).padding(.vertical, 8)
                } else {
                    ForEach(overview.recent) { change in
                        if let matter = store.snapshot?.matters.first(where: { $0.id == change.matterId }) {
                            Button { store.select(.matter(matter.id)) } label: {
                                HStack(alignment: .firstTextBaseline, spacing: 12) {
                                    Text(HQChatTimeline.label(Date(timeIntervalSince1970: TimeInterval(change.at)), zh: l10n.lang == "zh"))
                                        .font(HQTypography.caption).foregroundStyle(.secondary)
                                        .frame(width: 110, alignment: .leading).lineLimit(1)
                                    Text(change.title(l10n)).font(HQTypography.caption).foregroundStyle(.secondary)
                                    Text(matter.title).font(HQTypography.body).foregroundStyle(.primary).lineLimit(1)
                                    Spacer(minLength: 0)
                                    Image(systemName: "chevron.right").font(HQTypography.caption).foregroundStyle(.tertiary)
                                }.frame(maxWidth: .infinity, minHeight: 32, alignment: .leading).contentShape(Rectangle())
                            }.buttonStyle(.plain)
                        }
                    }
                    if overview.recentTotal > overview.recent.count {
                        Text(l10n.tr("Latest \(overview.recent.count) of \(overview.recentTotal) changed matters",
                                     "展示 \(overview.recentTotal) 个有变化事项中的最近 \(overview.recent.count) 个"))
                            .font(HQTypography.caption).foregroundStyle(.secondary)
                    }
                }
            } else {
                Text(l10n.tr("Matter change details are unavailable.", "暂时无法读取事项变化明细。"))
                    .font(HQTypography.body).foregroundStyle(.secondary)
            }
        }
    }
}

/// Non-blocking suggestion card shown in the Overview HQ Suggestions tray.
private struct HQProposalRow: View {
    let l10n: L10n
    let proposal: HQProposal
    let isBusy: Bool
    let disabled: Bool
    let onAct: (String, String?) -> Void

    @State private var showNote = false
    @State private var noteText = ""

    private var trimmedNote: String? {
        let trimmed = noteText.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }

    private var submittedNote: String? {
        showNote ? trimmedNote : nil
    }

    private var categoryTint: Color {
        switch proposal.category {
        case "neglect": return Theme.Status.errored
        case "momentum": return Theme.Status.working
        case "hygiene": return Theme.Status.idle
        case "autonomy_upgrade": return Color.accentColor
        default: return Color.secondary
        }
    }

    private var autonomyTint: Color {
        if proposal.reversibility == "irreversible" || proposal.autonomyLevel == "L4" {
            return Theme.Status.waiting
        }
        if proposal.autonomyLevel == "L3" {
            return Theme.Status.errored
        }
        return Color.secondary
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                HStack(spacing: 4) {
                    Image(systemName: proposal.categorySymbol)
                        .font(.system(size: 12, weight: .semibold))
                        .accessibilityHidden(true)
                    Text(proposal.categoryLabel(l10n))
                        .font(.system(size: 11.5, weight: .semibold))
                }
                .foregroundStyle(categoryTint)
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(categoryTint.opacity(0.12), in: RoundedRectangle(cornerRadius: 6))
                .accessibilityIdentifier("hq-proposal-category-\(proposal.id)")

                Text(proposal.autonomyLevel)
                    .font(.system(size: 11, weight: .semibold, design: .monospaced))
                    .foregroundStyle(autonomyTint)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 3)
                    .background(autonomyTint.opacity(0.12), in: RoundedRectangle(cornerRadius: 5))
                    .overlay(RoundedRectangle(cornerRadius: 5).strokeBorder(autonomyTint.opacity(0.25)))
                    .accessibilityIdentifier("hq-proposal-autonomy-\(proposal.id)")

                if proposal.isHighHarm {
                    Text(l10n.tr("High impact", "高影响"))
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(Theme.Status.errored)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 3)
                        .background(Theme.Status.errored.opacity(0.10), in: RoundedRectangle(cornerRadius: 5))
                        .accessibilityIdentifier("hq-proposal-harm-\(proposal.id)")
                }

                if proposal.reversibility == "irreversible" {
                    Text(l10n.tr("Irreversible", "不可逆"))
                        .font(.system(size: 11, weight: .medium))
                        .foregroundStyle(Theme.Status.waiting)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 3)
                        .background(Theme.Status.waiting.opacity(0.10), in: RoundedRectangle(cornerRadius: 5))
                }

                if let project = proposal.project, !project.isEmpty {
                    Text(project)
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 3)
                        .background(Color.primary.opacity(0.05), in: RoundedRectangle(cornerRadius: 5))
                }

                Spacer(minLength: 4)

                if isBusy {
                    ProgressView().controlSize(.small)
                }
            }

            Text(proposal.summary)
                .font(HQTypography.rowTitle)
                .foregroundStyle(.primary)
                .fixedSize(horizontal: false, vertical: true)

            if !proposal.whyNow.isEmpty {
                Text(proposal.whyNow)
                    .font(HQTypography.body)
                    .foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }

            if !proposal.proposedAction.isEmpty {
                HStack(alignment: .top, spacing: 8) {
                    Image(systemName: "arrow.turn.down.right")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(.secondary)
                        .padding(.top, 2)
                        .accessibilityHidden(true)
                    Text(proposal.proposedAction)
                        .font(HQTypography.caption)
                        .foregroundStyle(.primary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 8)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.primary.opacity(0.04), in: RoundedRectangle(cornerRadius: 8))
            }

            if showNote {
                TextField(
                    l10n.tr("Optional note (e.g. why dismissing) to help tune HQ…", "选填备注（如忽略原因），帮助 HQ 校准…"),
                    text: $noteText
                )
                .textFieldStyle(.roundedBorder)
                .font(HQTypography.caption)
                .disabled(disabled)
                .accessibilityIdentifier("hq-proposal-note-\(proposal.id)")
            }

            HQActionLayout {
                Button {
                    onAct("approve", submittedNote)
                } label: {
                    HStack(spacing: 5) {
                        Image(systemName: "checkmark")
                            .font(.system(size: 12, weight: .semibold))
                            .accessibilityHidden(true)
                        Text(l10n.tr("Approve", "批准"))
                    }
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.small)
                .disabled(disabled)
                .accessibilityIdentifier("hq-proposal-approve-\(proposal.id)")

                Button {
                    onAct("defer", submittedNote)
                } label: {
                    HStack(spacing: 5) {
                        Image(systemName: "clock")
                            .font(.system(size: 12, weight: .medium))
                            .accessibilityHidden(true)
                        Text(l10n.tr("Snooze", "稍后"))
                    }
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                .disabled(disabled)
                .accessibilityIdentifier("hq-proposal-defer-\(proposal.id)")

                Button {
                    onAct("dismiss", submittedNote)
                } label: {
                    HStack(spacing: 5) {
                        Image(systemName: "xmark")
                            .font(.system(size: 12, weight: .medium))
                            .accessibilityHidden(true)
                        Text(l10n.tr("Dismiss", "忽略"))
                    }
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                .disabled(disabled)
                .accessibilityIdentifier("hq-proposal-dismiss-\(proposal.id)")

                if proposal.allowsStandingAuto {
                    Button {
                        onAct("always", submittedNote)
                    } label: {
                        HStack(spacing: 5) {
                            Image(systemName: "bolt.shield")
                                .font(.system(size: 12, weight: .medium))
                                .accessibilityHidden(true)
                            Text(l10n.tr("Always allow", "总是允许"))
                        }
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.small)
                    .disabled(disabled)
                    .accessibilityIdentifier("hq-proposal-always-\(proposal.id)")
                }

                Button {
                    showNote.toggle()
                } label: {
                    HStack(spacing: 4) {
                        Image(systemName: showNote ? "text.badge.minus" : "square.and.pencil")
                            .font(.system(size: 12, weight: .medium))
                            .accessibilityHidden(true)
                        Text(showNote ? l10n.tr("Hide note", "收起备注") : l10n.tr("Add note", "附言"))
                    }
                }
                .buttonStyle(.borderless)
                .controlSize(.small)
                .foregroundStyle(.secondary)
                .disabled(disabled)
                .accessibilityIdentifier("hq-proposal-note-toggle-\(proposal.id)")
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("hq-proposal-\(proposal.id)")
    }
}

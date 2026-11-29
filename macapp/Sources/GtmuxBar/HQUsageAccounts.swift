import SwiftUI

/// Platform limits, exact wallet balances, and session context capacity per selected agent.
struct HQUsageAccounts: View {
    @ObservedObject var l10n: L10n
    let report: HQUsageReport
    @State var detailsExpanded = false
    @Environment(\.colorScheme) private var scheme
    private var zh: Bool { l10n.lang == "zh" }
    private var current: [HQUsageWindowGroup] { hqUsageWindowGroups(report.limits?.windows ?? [], historical: false) }
    private var historical: [HQUsageWindowGroup] { hqUsageWindowGroups(report.limits?.windows ?? [], historical: true) }
    private var balances: [HQUsageBalance] { report.limits?.balances ?? [] }
    private var contextCards: [HQContextCapacityCard] { hqContextCapacityCards(report, zh: zh) }
    private var unknown: [HQUsageUnknownPlan] { report.limits?.unknown ?? [] }
    private var dshGap: Bool {
        report.sources?.contains(where: { $0.agent == "dsh" }) == true && !balances.contains(where: { $0.agent == "dsh" })
    }

    var body: some View {
        let p = Theme.Palette.of(scheme)
        let oldCount = historical.reduce(0) { $0 + $1.windows.count }
        if !current.isEmpty || !balances.isEmpty || !contextCards.isEmpty || oldCount > 0 || !unknown.isEmpty || dshGap {
            VStack(alignment: .leading, spacing: 10) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(l10n.tr("Limits & balances", "额度与余额")).font(HQTypography.rowTitle).foregroundStyle(p.fg)
                    Text(l10n.tr("Reported by your providers · per-agent capacity", "平台报告的额度、账户余额与会话上下文容量"))
                        .font(HQTypography.caption).foregroundStyle(p.fg3)
                }

                ForEach(current) { group in quotaCard(group, p: p, historicalCard: false) }

                ForEach(balances, id: \.accountID) { balance in
                    VStack(alignment: .leading, spacing: 7) {
                        HStack(spacing: 8) {
                            Text(balance.agent == "dsh" ? "DeepSeek Account" : balance.agentName)
                                .font(HQTypography.rowTitle).foregroundStyle(p.fg)
                            badge(l10n.tr("Balance", "余额"), p: p)
                            Spacer()
                        }
                        ForEach(Array(balance.wallets.enumerated()), id: \.offset) { _, wallet in
                            HStack {
                                Text(wallet.kind == "bonus" ? l10n.tr("Bonus", "赠送") : l10n.tr("Recharge", "充值"))
                                    .foregroundStyle(p.fg2)
                                Spacer()
                                Text(wallet.currency + " " + wallet.amount).font(HQTypography.code)
                                    .foregroundStyle(p.fg).textSelection(.enabled)
                            }
                            .font(HQTypography.caption)
                            .padding(.horizontal, 9).padding(.vertical, 5)
                            .background(RoundedRectangle(cornerRadius: 6, style: .continuous).fill(p.rowSelected.opacity(0.45)))
                        }
                    }
                    .padding(11)
                    .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(p.rowSelected.opacity(0.28)))
                    .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
                }

                ForEach(contextCards) { card in
                    contextCard(card, p: p)
                }

                if current.isEmpty && balances.isEmpty && contextCards.isEmpty {
                    Text(l10n.tr("Current limits and balances are unavailable.", "暂时没有可用的当前额度或余额。"))
                        .font(HQTypography.caption).foregroundStyle(p.fg3)
                }

                Divider()
                DisclosureGroup(isExpanded: $detailsExpanded) {
                    VStack(alignment: .leading, spacing: 10) {
                        Text(l10n.tr(
                            "Limits and balances come from providers. Output tokens below cover conversations recorded by the connected machine; they are not a bill or a quota percentage.",
                            "额度和余额来自平台；下方输出 Token 只统计连接机器已记录的对话，不代表账单，也不能换算成额度百分比。"))
                            .font(HQTypography.caption).foregroundStyle(p.fg2)
                        ForEach(current) { group in
                            VStack(alignment: .leading, spacing: 3) {
                                Text(group.name).foregroundStyle(p.fg2)
                                ForEach(Array(group.windows.enumerated()), id: \.offset) { _, w in
                                    Text(metadata(w)).foregroundStyle(p.fg3)
                                }
                            }.font(HQTypography.caption)
                        }
                        ForEach(balances, id: \.accountID) { b in
                            Text(b.agentName + " · " + readAt(b.observedAt)).font(HQTypography.caption).foregroundStyle(p.fg3)
                        }
                        ForEach(historical) { group in quotaCard(group, p: p, historicalCard: true) }
                        ForEach(unknown, id: \.agent) { gap in
                            Text((gap.agentName ?? gap.agent) + " · " + (gap.reason == "rolled-over"
                                ? l10n.tr("The last reported window has ended; a new session report can refresh it.", "上次报告的窗口已经过去，可由新的会话报告更新。")
                                : l10n.tr("Its limits are not readable right now.", "现在读不到额度。")))
                                .font(HQTypography.caption).foregroundStyle(p.fg3)
                        }
                        if dshGap {
                            Text("DeepSeek Account · " + hqUsageSourceNote(report.limits?.dshAccountStatus, zh: zh))
                                .font(HQTypography.caption).foregroundStyle(p.fg3)
                        }
                    }.padding(.top, 8)
                } label: {
                    Text(l10n.tr("History & sources", "历史与数据来源") + (oldCount > 0 ? l10n.tr(" · \(oldCount) historical", " · \(oldCount) 条旧读数") : ""))
                        .font(HQTypography.caption).foregroundStyle(p.fg2)
                }
                .accessibilityIdentifier("usage-account-details")
            }
        }
    }

    private func badge(_ text: String, p: Theme.Palette) -> some View {
        Text(text)
            .font(.system(size: 11, weight: .semibold))
            .foregroundStyle(p.fg2)
            .padding(.horizontal, 6).padding(.vertical, 2)
            .background(RoundedRectangle(cornerRadius: 5, style: .continuous).fill(p.rowSelected))
            .overlay(RoundedRectangle(cornerRadius: 5, style: .continuous).strokeBorder(p.divider, lineWidth: 0.5))
    }

    private func readAt(_ at: Int64) -> String {
        l10n.tr("Read ", "读取于 ") + Date(timeIntervalSince1970: TimeInterval(at)).formatted(date: .abbreviated, time: .shortened)
    }

    private func metadata(_ w: HQUsageWindow) -> String {
        [hqWindowTitle(w, zh: zh), w.planType.map { l10n.tr("Recorded plan: ", "记录的套餐：") + $0 }, w.observedAt.map(readAt)]
            .compactMap { $0 }.joined(separator: " · ")
    }

    private func quotaTone(_ w: HQUsageWindow) -> (fill: Color, track: Color, edge: Color?, text: Color?) {
        if w.stale == true { return (.secondary, .secondary.opacity(0.15), nil, .secondary) }
        let dark = scheme == .dark
        let wash = dark ? 0.24 : 0.22
        let line = dark ? 0.32 : 0.30
        switch hqQuotaTier(w) {
        case .full: return (Theme.Status.waiting, Theme.Status.waiting, nil, Theme.Status.waiting)
        case .warn:
            let a = Theme.Status.errored
            return (a, a.opacity(wash), a.opacity(line), dark ? a : Theme.Quota.amberTextLight)
        case .normal:
            let b = dark ? Theme.Quota.blueDark : Theme.Quota.blueLight
            return (b, b.opacity(wash), b.opacity(line), nil)
        }
    }

    @ViewBuilder private func quotaCard(_ group: HQUsageWindowGroup, p: Theme.Palette, historicalCard: Bool) -> some View {
        let nonSession = group.windows.filter { !hqIsSessionWindowKind($0.kind) }
        let pool = nonSession.isEmpty ? group.windows : nonSession
        let tight = pool.max { $0.pctUsed < $1.pctUsed }
        let tightLeft = tight.map { max(0, 100 - min(100, $0.pctUsed)) }
        let modelTag = group.windows.count > 1 ? l10n.tr("Multi-window", "多窗口额度") : l10n.tr("Quota", "订阅额度")

        let content = VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Text(group.name).font(HQTypography.rowTitle).foregroundStyle(p.fg)
                if !historicalCard { badge(modelTag, p: p) }
                Spacer()
                if !historicalCard, let left = tightLeft, let tWin = tight {
                    let headTone = quotaTone(tWin)
                    Text(l10n.tr("\(left)% left", "剩 \(left)%"))
                        .font(HQTypography.code)
                        .foregroundStyle(headTone.text ?? p.fg2)
                }
            }
            ForEach(Array(group.windows.enumerated()), id: \.offset) { _, w in
                let tone = quotaTone(w)
                let pace = w.stale == true ? nil : hqWindowPace(w, zh: zh)
                let resetText: String = {
                    if w.stale == true {
                        return [l10n.tr("Historical reading", "旧读数"), w.observedAt.map(readAt)].compactMap { $0 }.joined(separator: " · ")
                    }
                    return [hqUsageResetSummary(w, zh: zh), pace?.label ?? ""].filter { !$0.isEmpty }.joined(separator: " · ")
                }()

                VStack(alignment: .leading, spacing: 4) {
                    HStack(spacing: 10) {
                        Text(hqWindowTitle(w, zh: zh).replacingOccurrences(of: "^week(?=$|[ (])|^本周(?=$|[（(])", with: zh ? "周额度" : "Weekly limit", options: .regularExpression))
                            .font(HQTypography.caption).foregroundStyle(p.fg2)
                            .frame(width: 155, alignment: .leading)
                        GeometryReader { g in
                            ZStack(alignment: .leading) {
                                Capsule().fill(tone.track)
                                    .overlay(Capsule().strokeBorder(tone.edge ?? .clear, lineWidth: 0.5))
                                if w.pctUsed > 0 {
                                    Capsule().fill(tone.fill).frame(width: max(6, g.size.width * CGFloat(min(w.pctUsed, 100)) / 100))
                                }
                                if let ep = pace?.elapsedPct, ep > 3, ep < 97 {
                                    Rectangle().fill(p.fg2.opacity(0.45))
                                        .frame(width: 1.5, height: 7)
                                        .offset(x: g.size.width * CGFloat(ep) / 100)
                                }
                            }
                        }.frame(height: 7)
                        Text(l10n.tr("\(w.pctUsed)% used", "已用 \(w.pctUsed)%")).font(HQTypography.code)
                            .foregroundStyle(tone.text ?? p.fg).frame(width: 84, alignment: .trailing)
                    }
                    if !resetText.isEmpty {
                        Text(resetText)
                            .font(HQTypography.caption)
                            .foregroundStyle((pace?.aheadOfPace == true && w.stale != true) ? Theme.Status.errored : p.fg3)
                    }
                }
            }
        }

        if historicalCard {
            content
        } else {
            content
                .padding(11)
                .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(p.rowSelected.opacity(0.28)))
                .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
        }
    }

    @ViewBuilder private func contextCard(_ card: HQContextCapacityCard, p: Theme.Palette) -> some View {
        let barColor = card.hasWarn ? Theme.Status.errored : (scheme == .dark ? Theme.Quota.blueDark : Theme.Quota.blueLight)
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                Text(card.name).font(HQTypography.rowTitle).foregroundStyle(p.fg)
                badge(l10n.tr("Context", "上下文"), p: p)
                Spacer()
                if card.sessions > 0 {
                    Text(zh ? "\(card.sessions) 个会话" : "\(card.sessions) session\(card.sessions == 1 ? "" : "s")")
                        .font(HQTypography.caption).foregroundStyle(p.fg2)
                }
            }
            if card.sessions > 0 {
                HStack(spacing: 10) {
                    Text(l10n.tr("Peak session context", "会话上下文峰值"))
                        .font(HQTypography.caption).foregroundStyle(p.fg2)
                        .frame(width: 155, alignment: .leading)
                    GeometryReader { g in
                        ZStack(alignment: .leading) {
                            Capsule().fill(p.divider)
                            if card.peakCtxPct > 0 {
                                Capsule().fill(barColor)
                                    .frame(width: max(6, g.size.width * CGFloat(min(card.peakCtxPct, 100)) / 100))
                            }
                        }
                    }.frame(height: 7)
                    let rateSuffix = card.liveRate > 0 ? " · \(hqCompactTok(Int64(card.liveRate.rounded())))/m" : ""
                    Text("\(card.peakCtxPct)%\(rateSuffix)")
                        .font(HQTypography.code)
                        .foregroundStyle(card.hasWarn ? Theme.Status.errored : p.fg)
                        .frame(width: 96, alignment: .trailing)
                }
                Text(card.scopeNote).font(HQTypography.caption).foregroundStyle(p.fg3)
            } else {
                Text("\(card.scopeNote) · \(l10n.tr("7d output", "近 7 天输出")) \(hqCompactTok(card.weekOut))")
                    .font(HQTypography.caption).foregroundStyle(p.fg3)
            }
        }
        .padding(11)
        .background(RoundedRectangle(cornerRadius: 10, style: .continuous).fill(p.rowSelected.opacity(0.28)))
        .overlay(RoundedRectangle(cornerRadius: 10, style: .continuous).strokeBorder(p.divider, lineWidth: 1))
    }
}

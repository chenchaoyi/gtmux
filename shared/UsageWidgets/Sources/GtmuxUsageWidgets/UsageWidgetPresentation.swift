import Foundation

public enum UsageWidgetWords {
    public static func text(_ en: String, _ zh: String, chinese: Bool) -> String { chinese ? zh : en }

    public static func window(_ value: UsageWidgetWindow, agent: String, chinese: Bool) -> String {
        let known: [String: (String, String)] = [
            "hour": ("Hourly", "小时额度"), "session": ("5h limit", "5 小时额度"), "day": ("Daily", "日额度"),
            "week": ("Weekly", "周额度"), "week-all": ("Weekly", "周额度"), "month": ("Monthly", "月额度"),
        ]
        if value.kind == "week-model" {
            return value.model.isEmpty ? text("Weekly", "周额度", chinese: chinese) :
                value.model + " · " + text("Weekly", "周额度", chinese: chinese)
        }
        if value.kind == "session-model" {
            return value.model.isEmpty ? text("5h limit", "5 小时额度", chinese: chinese) :
                value.model + " · " + text("5h limit", "5 小时额度", chinese: chinese)
        }
        if let pair = known[value.kind] { return chinese ? pair.1 : pair.0 }
        let prefix = agent + " "
        return value.label.hasPrefix(prefix) ? String(value.label.dropFirst(prefix.count)) : value.label
    }

    public static func percent(_ value: Double) -> String {
        value.formatted(.number.precision(.fractionLength(0...1))) + "%"
    }

    public static func outputDay(_ output: UsageWidgetOutput, at date: Date, chinese: Bool, calendar: Calendar = .current) -> String {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.calendar = Calendar(identifier: .gregorian)
        formatter.timeZone = calendar.timeZone
        formatter.dateFormat = "yyyy-MM-dd"
        return output.day == formatter.string(from: date) ? text("Today", "今日", chinese: chinese) : output.day
    }

    public static func count(_ value: Int64) -> String {
        let number = Double(value)
        let pair: (Double, String) = value >= 1_000_000 ? (1_000_000, "M") : value >= 1_000 ? (1_000, "K") : (1, "")
        return (number / pair.0).formatted(.number.locale(Locale(identifier: "en_US_POSIX")).precision(.fractionLength(0...1))) + pair.1
    }

    public static func wallet(_ value: UsageWidgetWallet, chinese: Bool) -> String {
        switch value.kind {
        case "bonus": return text("Bonus", "赠送", chinese: chinese)
        case "recharge": return text("Recharge", "充值", chinese: chinese)
        default: return value.kind
        }
    }
}

/// A display projection for one timeline entry, re-evaluated at reset and stale dates.
/// Accounts and wallets stay distinct. Only the agent ID is used for the row budget.
struct UsageWidgetOverview {
    struct Group: Identifiable {
        let id: String
        let account: UsageWidgetAccount?
        let shown: [UsageWidgetWindow]
        let remaining: Int
    }

    let groups: [Group]
    let agentCount: Int
    let hiddenAgents: Int
    let hiddenLimits: Int
    let hiddenFull: Int
    let observedAt: TimeInterval
    let stale: Bool
    let rows: Bool

    init(snapshot: UsageWidgetSnapshot, primary: String, secondary: String, date: Date, large: Bool) {
        let staleSnapshot = snapshot.isStale(at: date)
        func current(_ window: UsageWidgetWindow) -> Bool {
            !staleSnapshot && !window.expired(at: date) && !window.stale(at: date)
        }
        func rank(_ account: UsageWidgetAccount) -> Double {
            if let first = account.windows.first { return current(first) ? first.percent : -2 }
            if staleSnapshot || account.observedAt.map({ date.timeIntervalSince1970 - $0 >= UsageWidgetSnapshot.staleInterval }) == true { return -2 }
            return -1
        }
        let sorted = snapshot.accounts.map { input -> UsageWidgetAccount in
            var account = input
            account.windows.sort {
                if current($0) != current($1) { return current($0) }
                if $0.percent != $1.percent { return $0.percent > $1.percent }
                return ($0.kind, $0.model, $0.label) < ($1.kind, $1.model, $1.label)
            }
            return account
        }.sorted {
            let a = rank($0), b = rank($1)
            return a == b ? $0.id < $1.id : a > b
        }
        var seen = Set<String>()
        let providers = sorted.filter { seen.insert($0.agent).inserted }
        agentCount = providers.count
        var pins = primary.isEmpty ? [] : [primary]
        if !secondary.isEmpty && primary != secondary { pins.append(secondary) }
        let useRows = !large && pins.isEmpty && providers.count > 2
        rows = useRows
        let ids = pins.isEmpty ? providers.prefix(large ? 6 : 3).map(\.agent) : pins
        let budget = useRows ? 1 : (ids.count == 1 && large ? 8 : 3)
        let visible = ids.map { id -> Group in
            let account = providers.first { $0.agent == id }
            let limits = account?.windows ?? []
            let prefix = Array(limits.prefix(budget))
            return Group(id: id, account: account, shown: prefix, remaining: limits.count - prefix.count)
        }
        groups = visible
        hiddenAgents = providers.count - visible.compactMap(\.account).count
        let omitted = sorted.flatMap { account in
            let shown = visible.first { $0.account?.id == account.id }?.shown.count ?? 0
            return Array(account.windows.dropFirst(shown))
        }
        hiddenLimits = omitted.count
        hiddenFull = omitted.filter { current($0) && $0.percent >= 100 }.count
        let timestamps = visible.compactMap { $0.account?.observedAt } + visible.flatMap { $0.shown.compactMap(\.observedAt) }
        let observed = timestamps.min() ?? snapshot.capturedAt
        observedAt = observed
        stale = staleSnapshot || date.timeIntervalSince1970 - observed >= UsageWidgetSnapshot.staleInterval ||
            visible.contains { $0.shown.contains { !current($0) } }
    }
}

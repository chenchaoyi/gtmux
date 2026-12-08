import SwiftUI

struct KnowledgeUsageSummary: View {
    let entry: KBEntry
    @ObservedObject var l10n: L10n
    let p: Theme.Palette

    var body: some View {
        let use = entry.usage(l10n)
        VStack(alignment: .leading, spacing: 5) {
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Text(l10n.tr("Use", "使用方式")).foregroundStyle(p.fg3)
                Text(use.title).foregroundStyle(p.fg)
                if !use.state.isEmpty { Text(use.state).foregroundStyle(p.fg2) }
            }
            .font(HQTypography.navigation)
            Text(use.explanation).font(HQTypography.caption).foregroundStyle(p.fg2)
                .fixedSize(horizontal: false, vertical: true)
            if let repo = entry.audienceRepo, !repo.isEmpty {
                Text(repo).font(HQTypography.code).foregroundStyle(p.fg3).textSelection(.enabled)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
        .accessibilityIdentifier("knowledge-use-summary")
    }
}

struct KnowledgeUsageGuide: View {
    @ObservedObject var l10n: L10n
    let p: Theme.Palette

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                Text(l10n.tr("Where rules take effect", "经验怎么变成规则"))
                    .font(HQTypography.rowTitle).foregroundStyle(p.fg)
                Text(l10n.tr("Entries stay in the knowledge base until HQ looks them up. To make an agent always follow one, write it to one of the files below:",
                    "默认只存在知识库里，HQ 用到时才会查。想让 Agent 每次启动都记住，就写入下面对应的规则文件："))
                    .font(HQTypography.navigation).foregroundStyle(p.fg2)
                ForEach(KnowledgeAudience.standingScopes, id: \.self) { scope in
                    VStack(alignment: .leading, spacing: 4) {
                        Text(scope.cardTitle(l10n)).font(HQTypography.navigation).foregroundStyle(p.fg)
                        Text(scope.cardSubtitle(l10n)).font(HQTypography.caption).foregroundStyle(p.fg2)
                    }
                }
                Text(l10n.tr("Select an entry on the left to read it or write it to a rule file.",
                    "点选左侧条目即可查看详情，或把它写入对应规则文件。"))
                    .font(HQTypography.caption).foregroundStyle(p.fg3)
            }
            .fixedSize(horizontal: false, vertical: true)
            .padding(24).frame(maxWidth: 600, alignment: .leading)
        }
    }
}

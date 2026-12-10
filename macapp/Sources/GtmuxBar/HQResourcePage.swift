import SwiftUI

enum HQResourcePage: String, CaseIterable, Hashable {
    case board
    /// Session Insights: local-first multi-agent analytics (heatmap, prompt rework, skills, tools, friction).
    case insights
    case knowledge
    /// The machine (menubar-hq-report): `gtmux resource` laid out to read — the destination the
    /// card's machine row opens, so a red tier has somewhere on the Mac to say what it is.
    case machine
    /// Usage (menubar-hq-usage): the quotas, who is burning them, the phone's UsageSheet
    /// on the Mac — the door the card's usage row opens.
    case usage

    /// Menu bar banner keeps Overview as its quick-glance shortcut; the sidebar lists every resource page directly.
    var workspaceShortcut: HQWorkspaceSelection {
        self == .board ? .overview : .resource(self)
    }
    var shortcutSymbol: String { self == .board ? "square.grid.2x2" : symbol }
    static var sidebarPages: [HQResourcePage] { allCases }

    func title(_ l10n: L10n) -> String {
        switch self {
        case .board: return l10n.tr("Situation Board", "态势板")
        case .insights: return l10n.tr("Insights", "会话洞察")
        case .knowledge: return l10n.tr("Knowledge", "知识库")
        case .machine: return l10n.tr("Machine", "机器")
        case .usage: return l10n.tr("Usage", "用量")
        }
    }

    /// Same meaning as the phone/iPad shortcuts; use native SF Symbols on the Mac.
    var symbol: String {
        switch self {
        case .board: return "doc.plaintext"
        case .insights: return "chart.xyaxis.line"
        case .knowledge: return "book"
        case .machine: return "desktopcomputer"
        case .usage: return "chart.bar"
        }
    }
}

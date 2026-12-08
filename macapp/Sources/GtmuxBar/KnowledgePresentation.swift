import Foundation
import SwiftUI

// Presentation only: these labels never change ledger keys or instruction files.
func knowledgeTopic(_ value: String, _ l10n: L10n) -> String {
    let words: [String: (String, String)] = [
        "accounts": ("Accounts and services", "账号与服务"),
        "workflows": ("Workflows", "操作流程"),
        "best-practices": ("Working principles", "做事原则"),
        "pitfalls": ("Common pitfalls", "避坑提醒"),
        "corrections": ("Corrections", "纠正记录"),
        "environment": ("Computer environment", "本机环境"),
    ]
    if let w = words[value] {
        return l10n.tr(w.0, w.1)
    }
    // Mirror Web knowledgeTopicLabel and Mobile formatTopicDisplay: collapse runs of '-'/'_'
    // to spaces, trim whitespace, and capitalize the first character.
    let cleaned = value
        .split(whereSeparator: { $0 == "-" || $0 == "_" })
        .joined(separator: " ")
        .trimmingCharacters(in: .whitespacesAndNewlines)
    guard let first = cleaned.first else { return value }
    return first.uppercased() + cleaned.dropFirst()
}

func standingRulesExplanation(_ l10n: L10n) -> String {
    l10n.tr(
        "Promoted into HQ or local agent instruction files and loaded automatically in every new session. All other knowledge stays in the library for HQ to look up on demand.",
        "已提升并写入 HQ 或本机 Agent 指令文件，每次新会话自动生效；其余知识保留在库中，由 HQ 按需检索参考。"
    )
}

/// Visual identity for a knowledge topic: SF Symbol plus a restrained low-saturation tint
/// intentionally distinct from DESIGN §9 agent status colors (red/cyan/green/amber).
struct KnowledgeTopicVisual: Equatable {
    let symbolName: String
    let lightInkHex: UInt32
    let darkInkHex: UInt32

    func ink(for scheme: ColorScheme) -> Color {
        Color(hex: scheme == .dark ? darkInkHex : lightInkHex)
    }

    func background(for scheme: ColorScheme) -> Color {
        Color(hex: scheme == .dark ? darkInkHex : lightInkHex, opacity: scheme == .dark ? 0.14 : 0.10)
    }

    func border(for scheme: ColorScheme) -> Color {
        Color(hex: scheme == .dark ? darkInkHex : lightInkHex, opacity: scheme == .dark ? 0.28 : 0.20)
    }
}

func knowledgeTopicVisual(_ topic: String) -> KnowledgeTopicVisual {
    switch topic {
    case "corrections":
        return KnowledgeTopicVisual(symbolName: "arrow.uturn.backward.circle", lightInkHex: 0x9A3B52, darkInkHex: 0xE39DAE)
    case "pitfalls":
        return KnowledgeTopicVisual(symbolName: "exclamationmark.triangle", lightInkHex: 0x8F571C, darkInkHex: 0xDFB17A)
    case "workflows":
        return KnowledgeTopicVisual(symbolName: "list.bullet.rectangle", lightInkHex: 0x2F5E8E, darkInkHex: 0x8BB5DF)
    case "best-practices":
        return KnowledgeTopicVisual(symbolName: "checkmark.seal", lightInkHex: 0x3B6B52, darkInkHex: 0x8BC4A6)
    case "environment":
        return KnowledgeTopicVisual(symbolName: "desktopcomputer", lightInkHex: 0x6B4E8E, darkInkHex: 0xBBA4DC)
    case "accounts":
        return KnowledgeTopicVisual(symbolName: "key", lightInkHex: 0x496570, darkInkHex: 0x97B8C4)
    default:
        return KnowledgeTopicVisual(symbolName: "tag", lightInkHex: 0x565E6B, darkInkHex: 0xB0B6C2)
    }
}

/// Compact scannable icon + label pill for a knowledge entry's topic.
struct KBTopicBadge: View {
    let topic: String
    @ObservedObject var l10n: L10n
    let scheme: ColorScheme

    var body: some View {
        let visual = knowledgeTopicVisual(topic)
        let ink = visual.ink(for: scheme)
        HStack(spacing: 4) {
            Image(systemName: visual.symbolName)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(ink)
            Text(knowledgeTopic(topic, l10n))
                .font(.system(size: 11.5, weight: .medium))
                .foregroundStyle(ink)
                .lineLimit(1)
        }
        .padding(.horizontal, 6)
        .padding(.vertical, 2)
        .background(visual.background(for: scheme), in: Capsule())
        .overlay(Capsule().strokeBorder(visual.border(for: scheme), lineWidth: 0.75))
        .fixedSize(horizontal: true, vertical: false)
        .accessibilityIdentifier("kb-topic-badge-\(topic)")
    }
}

/// One-line explanation shown at the top of the Standing rules view to clarify why only promoted
/// instruction rules appear there while all other entries remain searchable on demand.
struct HQStandingRulesBanner: View {
    @ObservedObject var l10n: L10n
    let p: Theme.Palette

    var body: some View {
        HStack(alignment: .top, spacing: 8) {
            Image(systemName: "info.circle")
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(p.fg2)
                .padding(.top, 1)
            Text(standingRulesExplanation(l10n))
                .font(.system(size: 12))
                .foregroundStyle(p.fg2)
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
        .background(p.rowSelected.opacity(0.45), in: RoundedRectangle(cornerRadius: 8))
        .overlay(RoundedRectangle(cornerRadius: 8).strokeBorder(p.divider, lineWidth: 0.75))
        .padding(.horizontal, 10)
        .padding(.top, 8)
        .padding(.bottom, 4)
        .accessibilityIdentifier("hq-knowledge-standing-rules-banner")
    }
}

func knowledgeKind(_ value: String, _ l10n: L10n) -> String {
    let words: [String: (String, String)] = [
        "facts": ("Facts", "事实信息"), "howto": ("How-to", "操作方法"),
        "pitfalls": ("Pitfalls", "避坑提醒"), "judgment": ("Judgment criteria", "判断依据"),
        "decisions": ("Decision record", "决策记录"),
    ]
    guard let w = words[value] else { return value }
    return l10n.tr(w.0, w.1)
}

func knowledgeProvenance(_ value: String, _ l10n: L10n) -> String {
    let words: [String: (String, String)] = [
        "correction": ("User correction", "用户纠正"), "recurrence": ("Repeated observation", "重复出现"),
        "mined": ("Conversation review", "会话整理"), "capture": ("Agent note", "Agent 记录"),
        "self": ("HQ observation", "HQ 观察"),
    ]
    guard let w = words[value] else { return value }
    return l10n.tr(w.0, w.1)
}

struct KnowledgeUsage {
    let title: String
    let state: String
    let explanation: String
    var line: String { state.isEmpty ? title : title + " · " + state }
}

extension KBEntry {
    // Recorded use is not proof that a running agent loaded an instruction file.
    func usage(_ l10n: L10n) -> KnowledgeUsage {
        guard let scope = KnowledgeAudience(rawValue: audience ?? "") else {
            if pending || (landedAt ?? 0) > 0 || !(audience ?? "").isEmpty {
                return KnowledgeUsage(title: l10n.tr("Use not recorded", "用途待确认"),
                    state: "",
                    explanation: l10n.tr("This older record has no recognized use. Review its destination before choosing a new plan.",
                        "这条旧记录没有注明可识别的用途。请先核对应用记录，再选择新的使用方案。"))
            }
            return KnowledgeUsage(title: l10n.tr("HQ reference", "HQ 按需查阅"), state: "",
                explanation: l10n.tr("Stored in the knowledge base for HQ to look up on demand; not written to any standing rule file.",
                    "仅存在知识库里，HQ 查资料或派活时按需读取，未写入固定规则文件。"))
        }
        let state = pending
            ? (scope == .everyone ? l10n.tr("Feedback to complete", "待完成反馈") : l10n.tr("Write pending", "待完成写入"))
            : ((landedAt ?? 0) > 0 ? l10n.tr("Application recorded", "已记录应用") : l10n.tr("Use selected", "已指定用途"))
        return KnowledgeUsage(title: scope.word(l10n), state: state,
            explanation: pending ? scope.explanation(l10n) : l10n.tr(
                "Destination recorded below. Running sessions may need to restart to load updated files, and product feedback does not confirm a release.",
                "已记录写入位置（见下方详情）。正在运行的会话需重开才会读到新规则；产品建议以 GitHub 实际合入为准。"))
    }
}

extension KnowledgeAudience {
    func explanation(_ l10n: L10n) -> String {
        switch self {
        case .hq: return l10n.tr(
            "Writes to HQ's LOCAL.md so HQ reads it on every start. Best for how HQ delegates, reports, and when it must ask you first.",
            "写入 HQ 的 LOCAL.md，HQ 每次启动都会读。适合规定 HQ 怎么派活、怎么汇报、什么事必须先问你。")
        case .machine: return l10n.tr(
            "Syncs into this computer's global agent instruction files (such as ~/.claude/CLAUDE.md and ~/.codex/AGENTS.md) for new sessions. Best for machine-wide quirks like proxies, shell aliases, or local tools.",
            "同步到这台电脑各 Agent 的全局规则文件（如 ~/.claude/CLAUDE.md、~/.codex/AGENTS.md），新开会话即生效。适合代理、别名、环境坑这类整机通用提醒。")
        case .repo: return l10n.tr(
            "Writes into the chosen repository's AGENTS.md (without committing). Best for that repo's build, test, and coding conventions.",
            "写入指定代码仓库的 AGENTS.md（不会自动 git commit）。适合这个仓库专属的构建命令、测试步骤和代码规范。")
        case .everyone: return l10n.tr(
            "Prepares a prefilled GitHub Issue draft for gtmux (only this entry); does not publish until you submit it.",
            "生成一条发给 gtmux GitHub 的 Issue 草稿，等你确认后再提交；只带这一条内容，不会上传其他知识。")
        }
    }
}

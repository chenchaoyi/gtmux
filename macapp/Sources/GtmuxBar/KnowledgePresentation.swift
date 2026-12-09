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
        "decisions": ("Decision record", "决策记录"), "preference": ("User preference", "用户偏好"),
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
    static let standingScopes: [KnowledgeAudience] = [.hq, .machine, .repo]

    var cardSymbol: String {
        switch self {
        case .hq: return "sparkles"
        case .machine: return "desktopcomputer"
        case .repo: return "folder"
        case .everyone: return "bubble.left.and.exclamationmark.bubble.right"
        }
    }

    func cardTitle(_ l10n: L10n) -> String {
        switch self {
        case .hq: return l10n.tr("HQ only", "仅 HQ")
        case .machine: return l10n.tr("All local agents", "本机全部 Agent")
        case .repo: return l10n.tr("Single repository", "仅指定项目")
        case .everyone: return l10n.tr("gtmux product feedback", "gtmux 产品改进建议")
        }
    }

    func cardSubtitle(_ l10n: L10n) -> String {
        switch self {
        case .hq: return l10n.tr(
            "Governs how HQ delegates, reports, and asks you first (writes to HQ LOCAL.md).",
            "写入 HQ 的 LOCAL.md，约束 HQ 派活、汇报与请示方式。")
        case .machine: return l10n.tr(
            "Syncs to global agent rules (CLAUDE.md, AGENTS.md, etc.) for new sessions.",
            "同步到本机各 Agent 全局规则（CLAUDE.md、AGENTS.md 等），新会话自动生效。")
        case .repo: return l10n.tr(
            "Writes to a chosen repo's AGENTS.md (no auto-commit).",
            "写入指定项目仓库的 AGENTS.md（不会自动提交）。")
        case .everyone: return l10n.tr(
            "Prepares a prefilled GitHub Issue draft for this entry only; never auto-publishes.",
            "生成仅含本条内容的 GitHub Issue 草稿，等你确认后才会提交。")
        }
    }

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

/// Ordered, exact-slice reading sections for human-friendly KB display. Never summarizes,
/// rewrites, or drops source characters.
struct KBReadingSections: Equatable {
    let takeaways: [String]
    let body: String
    let history: String
    let historyCount: Int

    private static let refLinkRe = try! NSRegularExpression(pattern: #"^ {0,3}\[[^\]\r\n]+\]:"#, options: [.anchorsMatchLines])
    private static let fenceOpenRe = try! NSRegularExpression(pattern: #"^ {0,3}(`{3,}|~{3,})"#)
    private static let fenceCloseRe = try! NSRegularExpression(pattern: #"^ {0,3}(`{3,}|~{3,})[ \t]*\r?\n?$"#)
    private static let headingRe = try! NSRegularExpression(pattern: #"^ {0,3}(#{1,6})[ \t]+([^\r\n]+)"#)
    private static let historyHeadingRe = try! NSRegularExpression(
        pattern: #"^(?:历史记录|历史|证据与历史|证据|出处|History(?:[ \t]+(?:records?|notes?))?|Evidence(?:[ \t]+(?:&|and)[ \t]+history)?|Sources?)(?:[ \t]*(?:\([^)]*\)|（[^）]*）|[:：].*))?$"#,
        options: [.caseInsensitive]
    )
    private static let takeawayHeadingRe = try! NSRegularExpression(
        pattern: #"^(?:核心规则|核心要点|通用判据|规则|Core[ \t]+rules?|Rules?|Takeaways?|Summary|TL;DR)(?:[ \t]*(?:\([^)]*\)|（[^）]*）|[:：].*))?$"#,
        options: [.caseInsensitive]
    )
    private static let takeawayLineRe = try! NSRegularExpression(
        pattern: #"^(?:(?:[-*•>][ \t]+)?(?:\*\*|__)?(?:新增通用判据|通用判据|核心规则|结论|规则)(?:\*\*|__)?[ \t]*：|(?:[-*•>][ \t]+)?(?:\*\*|__)?(?:Rules?|Takeaways?|Summary|TL;DR)(?:\*\*|__)?[ \t]*:)"#,
        options: [.caseInsensitive]
    )
    private static let provenanceLineRe = try! NSRegularExpression(
        pattern: #"^(?:(?:[-*•>][ \t]+)?(?:\*\*|__)?(?:出处|来源)(?:\*\*|__)?[ \t]*：|(?:[-*•>][ \t]+)?(?:\*\*|__)?(?:Evidence|Sources?)(?:\*\*|__)?[ \t]*:)"#,
        options: [.caseInsensitive]
    )
    private static let datedAddendumRe = try! NSRegularExpression(
        pattern: #"^(?:[-*•>][ \t]+)?(?:\*\*|__)?\d{4}-\d{2}-\d{2}(?:\*\*|__)?(?:[ \t]+(?:新增|补充|更新|修复|记录|复发|背景|事件|incident|update|added|note)|[，,：:])"#,
        options: [.caseInsensitive]
    )

    static func split(_ source: String) -> KBReadingSections {
        guard !source.isEmpty else {
            return KBReadingSections(takeaways: [], body: "", history: "", historyCount: 0)
        }
        // Preserve single Markdown scope when reference-style links or HTML comments appear.
        if source.contains("<!--") || firstMatch(refLinkRe, in: source) != nil {
            return KBReadingSections(takeaways: [], body: source, history: "", historyCount: 0)
        }

        // Step 1: Split trailing history/evidence section (explicit heading first).
        let lines = splitLinesPreservingNewlines(source)
        var historyStartIndex: String.Index? = nil
        var historyLevel = 0
        var fenceChar: Character? = nil
        var fenceLen = 0
        var idx = source.startIndex

        for line in lines {
            if let fc = fenceChar {
                if let m = firstMatch(fenceCloseRe, in: line),
                   let r = Range(m.range(at: 1), in: line)
                {
                    let marker = line[r]
                    if marker.first == fc && marker.count >= fenceLen {
                        fenceChar = nil
                        fenceLen = 0
                    }
                }
            } else if let m = firstMatch(fenceOpenRe, in: line),
                      let r = Range(m.range(at: 1), in: line)
            {
                let marker = line[r]
                fenceChar = marker.first
                fenceLen = marker.count
            } else if let m = firstMatch(headingRe, in: line),
                      let hashesRange = Range(m.range(at: 1), in: line),
                      let titleRange = Range(m.range(at: 2), in: line)
            {
                let level = line[hashesRange].count
                if historyLevel > 0 && level <= historyLevel {
                    // Peer or higher non-history section follows history: keep whole body open.
                    return KBReadingSections(takeaways: [], body: source, history: "", historyCount: 0)
                }
                let rawTitle = String(line[titleRange]).replacingOccurrences(
                    of: #"[ \t]+#+[ \t]*$"#, with: "", options: .regularExpression
                ).trimmingCharacters(in: .whitespacesAndNewlines)
                if historyLevel == 0 && firstMatch(historyHeadingRe, in: rawTitle) != nil {
                    historyStartIndex = idx
                    historyLevel = level
                }
            }
            idx = source.index(idx, offsetBy: line.count)
        }

        var current = source
        var history = ""
        if let hStart = historyStartIndex {
            current = String(source[..<hStart])
            history = String(source[hStart...])
        } else {
            // Step 1b: Peel trailing provenance or dated incident-log paragraphs/lines.
            let blocks = splitTopLevelBlocks(source)
            var tailStartBlock = blocks.count
            while tailStartBlock > 1 {
                let candidate = blocks[tailStartBlock - 1]
                let trimmed = candidate.text.trimmingCharacters(in: .whitespacesAndNewlines)
                if !candidate.isFence && !trimmed.isEmpty && !isTakeawayParagraph(trimmed) && isTrailingHistoryBlock(trimmed) {
                    tailStartBlock -= 1
                } else {
                    break
                }
            }
            if tailStartBlock < blocks.count {
                let cut = blocks[tailStartBlock].start
                current = String(source[..<cut])
                history = String(source[cut...])
            } else if let lastBlock = blocks.last, !lastBlock.isFence {
                // Peel trailing provenance lines at the bottom of the last block when preceded by content.
                let blockLines = splitLinesPreservingNewlines(lastBlock.text)
                var cutLine = blockLines.count
                while cutLine > 0 {
                    let t = blockLines[cutLine - 1].trimmingCharacters(in: .whitespacesAndNewlines)
                    if t.isEmpty {
                        cutLine -= 1
                        continue
                    }
                    if firstMatch(provenanceLineRe, in: t) != nil {
                        cutLine -= 1
                    } else {
                        break
                    }
                }
                let hasPrecedingNonEmpty = blockLines.prefix(cutLine).contains { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
                    || blocks.count > 1
                let hasPeeledNonEmpty = blockLines.suffix(from: cutLine).contains { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
                if cutLine < blockLines.count && hasPrecedingNonEmpty && hasPeeledNonEmpty {
                    let prefixLen = blockLines.prefix(cutLine).reduce(0) { $0 + $1.count }
                    let cutIdx = source.index(lastBlock.start, offsetBy: prefixLen)
                    current = String(source[..<cutIdx])
                    history = String(source[cutIdx...])
                }
            }
        }

        // Step 2: Extract explicit takeaway blocks/sections from `current` as exact slices.
        let blocks = splitTopLevelBlocks(current)
        var takeawayRanges: [Range<String.Index>] = []
        var i = 0
        while i < blocks.count {
            let b = blocks[i]
            let trimmed = b.text.trimmingCharacters(in: .whitespacesAndNewlines)
            if !b.isFence, let level = takeawayHeadingLevel(trimmed) {
                var endIdx = b.end
                var hasBodyAfterHeading = trimmed.contains("\n")
                var j = i + 1
                while j < blocks.count {
                    let next = blocks[j]
                    let nextTrim = next.text.trimmingCharacters(in: .whitespacesAndNewlines)
                    if !next.isFence, let nextLvl = anyHeadingLevel(nextTrim), nextLvl <= level {
                        break
                    }
                    if hasBodyAfterHeading && !next.isFence && !isListOrTakeawayBlock(nextTrim) {
                        break
                    }
                    endIdx = next.end
                    if !nextTrim.isEmpty { hasBodyAfterHeading = true }
                    j += 1
                }
                takeawayRanges.append(b.start..<endIdx)
                i = j
                continue
            }
            if !b.isFence && !trimmed.isEmpty && isTakeawayParagraph(trimmed) {
                takeawayRanges.append(b.start..<b.end)
            }
            i += 1
        }

        var takeaways: [String] = []
        var body = current
        if !takeawayRanges.isEmpty {
            var remainingParts: [String] = []
            var cursor = current.startIndex
            for r in takeawayRanges {
                if cursor < r.lowerBound {
                    remainingParts.append(String(current[cursor..<r.lowerBound]))
                }
                takeaways.append(String(current[r]).trimmingCharacters(in: .whitespacesAndNewlines))
                cursor = r.upperBound
            }
            if cursor < current.endIndex {
                remainingParts.append(String(current[cursor..<current.endIndex]))
            }
            let remainingBody = remainingParts.joined()
            let hasOtherProse = !remainingBody.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            let hasHistory = !history.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            // Surface takeaway card when it actually separates buried rules from surrounding prose
            // or pairs cleanly with collapsed history; leave short single-block notes inline.
            if (hasOtherProse && (current.count > 240 || blocks.count >= 2)) || (!hasOtherProse && hasHistory) {
                body = remainingBody
            } else {
                takeaways = []
                body = current
            }
        }

        let historyCount = countHistorySegments(history)
        return KBReadingSections(
            takeaways: takeaways,
            body: body,
            history: history,
            historyCount: historyCount
        )
    }

    private struct TopBlock {
        let start: String.Index
        let end: String.Index
        let text: String
        let isFence: Bool
    }

    private static func splitLinesPreservingNewlines(_ s: String) -> [String] {
        var result: [String] = []
        var start = s.startIndex
        while start < s.endIndex {
            if let nl = s[start...].firstIndex(of: "\n") {
                let next = s.index(after: nl)
                result.append(String(s[start..<next]))
                start = next
            } else {
                result.append(String(s[start..<s.endIndex]))
                break
            }
        }
        return result
    }

    private static func splitTopLevelBlocks(_ s: String) -> [TopBlock] {
        guard !s.isEmpty else { return [] }
        let lines = splitLinesPreservingNewlines(s)
        var blocks: [TopBlock] = []
        var blockStart = s.startIndex
        var blockIsFence = false
        var fenceChar: Character? = nil
        var fenceLen = 0
        var hasContent = false
        var idx = s.startIndex

        for line in lines {
            let nextIdx = s.index(idx, offsetBy: line.count)
            let isBlank = line.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty

            if let fc = fenceChar {
                if let m = firstMatch(fenceCloseRe, in: line),
                   let r = Range(m.range(at: 1), in: line)
                {
                    let marker = line[r]
                    if marker.first == fc && marker.count >= fenceLen {
                        fenceChar = nil
                        fenceLen = 0
                    }
                }
                hasContent = true
            } else if let m = firstMatch(fenceOpenRe, in: line),
                      let r = Range(m.range(at: 1), in: line)
            {
                if hasContent {
                    blocks.append(TopBlock(start: blockStart, end: idx, text: String(s[blockStart..<idx]), isFence: blockIsFence))
                    blockStart = idx
                }
                let marker = line[r]
                fenceChar = marker.first
                fenceLen = marker.count
                blockIsFence = true
                hasContent = true
            } else if isBlank {
                if hasContent {
                    blocks.append(TopBlock(start: blockStart, end: nextIdx, text: String(s[blockStart..<nextIdx]), isFence: blockIsFence))
                    blockStart = nextIdx
                    blockIsFence = false
                    hasContent = false
                }
            } else {
                if hasContent && blockIsFence {
                    blocks.append(TopBlock(start: blockStart, end: idx, text: String(s[blockStart..<idx]), isFence: true))
                    blockStart = idx
                    blockIsFence = false
                }
                hasContent = true
            }
            idx = nextIdx
        }
        if blockStart < s.endIndex {
            blocks.append(TopBlock(start: blockStart, end: s.endIndex, text: String(s[blockStart..<s.endIndex]), isFence: blockIsFence))
        }
        return blocks
    }

    private static func isTakeawayParagraph(_ trimmed: String) -> Bool {
        let firstLine = trimmed.split(separator: "\n", maxSplits: 1, omittingEmptySubsequences: true).first.map(String.init) ?? trimmed
        return firstMatch(takeawayLineRe, in: firstLine.trimmingCharacters(in: .whitespaces)) != nil
    }

    private static func isListOrTakeawayBlock(_ trimmed: String) -> Bool {
        let firstLine = (trimmed.split(separator: "\n", maxSplits: 1, omittingEmptySubsequences: true).first.map(String.init) ?? trimmed)
            .trimmingCharacters(in: .whitespaces)
        if firstLine.hasPrefix("- ") || firstLine.hasPrefix("* ") || firstLine.hasPrefix("• ") {
            return true
        }
        if firstLine.range(of: #"^\d+[.)][ \t]+"#, options: .regularExpression) != nil {
            return true
        }
        return isTakeawayParagraph(trimmed)
    }

    private static func isTrailingHistoryBlock(_ trimmed: String) -> Bool {
        let firstLine = trimmed.split(separator: "\n", maxSplits: 1, omittingEmptySubsequences: true).first.map(String.init) ?? trimmed
        let clean = firstLine.trimmingCharacters(in: .whitespaces)
        return firstMatch(provenanceLineRe, in: clean) != nil || firstMatch(datedAddendumRe, in: clean) != nil
    }

    private static func anyHeadingLevel(_ trimmed: String) -> Int? {
        let firstLine = trimmed.split(separator: "\n", maxSplits: 1, omittingEmptySubsequences: true).first.map(String.init) ?? trimmed
        guard let m = firstMatch(headingRe, in: firstLine),
              let r = Range(m.range(at: 1), in: firstLine) else { return nil }
        return firstLine[r].count
    }

    private static func takeawayHeadingLevel(_ trimmed: String) -> Int? {
        let firstLine = trimmed.split(separator: "\n", maxSplits: 1, omittingEmptySubsequences: true).first.map(String.init) ?? trimmed
        guard let m = firstMatch(headingRe, in: firstLine),
              let hashesRange = Range(m.range(at: 1), in: firstLine),
              let titleRange = Range(m.range(at: 2), in: firstLine) else { return nil }
        let rawTitle = String(firstLine[titleRange]).replacingOccurrences(
            of: #"[ \t]+#+[ \t]*$"#, with: "", options: .regularExpression
        ).trimmingCharacters(in: .whitespacesAndNewlines)
        guard firstMatch(takeawayHeadingRe, in: rawTitle) != nil else { return nil }
        return firstLine[hashesRange].count
    }

    private static func countHistorySegments(_ history: String) -> Int {
        let trimmed = history.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return 0 }
        let blocks = splitTopLevelBlocks(trimmed).filter { b in
            let t = b.text.trimmingCharacters(in: .whitespacesAndNewlines)
            if t.isEmpty { return false }
            // Skip a standalone heading block when counting evidence items beneath it.
            if !t.contains("\n"), anyHeadingLevel(t) != nil { return false }
            return true
        }
        if blocks.count > 1 { return blocks.count }
        let lines = trimmed.components(separatedBy: .newlines)
            .map { $0.trimmingCharacters(in: .whitespaces) }
            .filter { !$0.isEmpty && anyHeadingLevel($0) == nil }
        return max(1, lines.count)
    }

    private static func firstMatch(_ re: NSRegularExpression, in text: String) -> NSTextCheckingResult? {
        let range = NSRange(text.startIndex..<text.endIndex, in: text)
        return re.firstMatch(in: text, options: [], range: range)
    }
}

extension KBEntry {
    /// Clean 1-line readable preview for macOS knowledge list rows. Sensitive entries never
    /// expose prose and always render a localized encrypted placeholder.
    func previewSnippet(lang: String, l10n: L10n) -> String {
        if sensitive == true {
            return l10n.tr("Encrypted on this Mac", "本机加密条目")
        }
        guard let raw = resolved(lang).body, !raw.isEmpty else { return "" }
        let sections = KBReadingSections.split(raw)
        let preferred = sections.takeaways.first ?? (sections.body.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? raw : sections.body)
        for rawLine in preferred.components(separatedBy: .newlines) {
            var line = rawLine.trimmingCharacters(in: .whitespacesAndNewlines)
            if line.isEmpty || line.hasPrefix("#") || line.hasPrefix("```") || line.hasPrefix("~~~")
                || line.hasPrefix("---") || line.hasPrefix("|")
            {
                continue
            }
            while let first = line.first, "-*•> \t".contains(first) {
                line.removeFirst()
            }
            line = line.replacingOccurrences(of: #"\[([^\]]+)\]\([^)]+\)"#, with: "$1", options: .regularExpression)
            line = line.replacingOccurrences(of: #"\[\[([^\]\n]+)\]\]"#, with: "$1", options: .regularExpression)
            line = line.replacingOccurrences(of: "**", with: "")
            line = line.replacingOccurrences(of: "`", with: "")
            line = line.components(separatedBy: .whitespacesAndNewlines).filter { !$0.isEmpty }.joined(separator: " ")
            guard !line.isEmpty else { continue }
            if line.count > 140 {
                return String(line.prefix(139)) + "…"
            }
            return line
        }
        return ""
    }
}

/// Prompt instructing HQ to restructure a verbose entry into concise core rules + evidence,
/// or retire it when already fixed/obsolete.
func knowledgeRefinePrompt(entryID: String, title: String, l10n: L10n) -> String {
    let cleanTitle = title.trimmingCharacters(in: .whitespacesAndNewlines)
    let zhTitle = cleanTitle.isEmpty ? "" : "（\(cleanTitle)）"
    let enTitle = cleanTitle.isEmpty ? "" : " (\(cleanTitle))"
    return l10n.tr(
        "Please refine knowledge entry \(entryID)\(enTitle) into two parts: top 2–3 concise core rules, with remaining incident logs and citations consolidated under '## Evidence & history' (at most 3 representative entries). If it is already obsolete or fixed in a newer version, recommend retiring it with a brief reason.",
        "请精炼整理知识条目 \(entryID)\(zhTitle)：改为两段式结构——顶部保留 2–3 条简明核心规则，其余历史排查经过与出处归并到「## 证据与历史」（最多保留 3 条代表性记录）；若该条目已随版本修复或不再适用，请直接建议退休并说明原因。"
    )
}

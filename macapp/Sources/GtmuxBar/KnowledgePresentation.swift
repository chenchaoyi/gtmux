import Foundation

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
    guard let w = words[value] else { return value }
    return l10n.tr(w.0, w.1)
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

import Foundation

// The JUDGMENT calls the knowledge reader can make (DESIGN §12, menubar-kb-actions, and
// the audience exits of hq-knowledge-engine).
//
// §12 drew its line between READING HQ's memory and DRIVING the fleet, and put the whole
// knowledge base's action side on the phone and in the CLI. That was one line doing two
// jobs. Driving is still remote-only: nothing here dispatches, spawns or sends. But the
// verbs below are JUDGMENT on something already written, made by a reader looking at the
// entry, and they are cheapest exactly where the reading happens.
//
// What stays off the Mac is AUTHORING: `add` and `supersede` carry prose, and prose typed
// into a popover fills a knowledge base with entries nobody wants to read. Same reason
// they are off the phone's door.
//
// Every one that takes something away or changes a judgement requires a REASON, because
// the CLI requires one. `carry` does not: it is gtmux doing what the promotion already
// decided, and the only question is "now?".

/// One judgment call on one subject. The subject is an entry id, except for `dismiss`,
/// whose subject is a capture KEY (candidates are spool lines, not ledger entries), and
/// `feedback`, whose subject is the prefilled issue URL the CLI computed.
enum KnowledgeAct: Hashable {
    /// audience is who must know it — "hq" | "machine" | "repo:<path>" | "everyone" — or
    /// "" when the reader has not chosen yet (the sheet asks).
    case promote(id: String, audience: String)
    case land(id: String, revision: String = "")
    /// gtmux writes it where the audience reads (LOCAL.md / every agent's block / the
    /// repository's file) and lands it — `land` without a ref.
    case carry(id: String)
    case withdraw(id: String)
    case retire(id: String)
    case dismiss(key: String)
    case confirm(id: String)
    case sync
    case capture(topic: String, lesson: String)
    /// The everyone audience's exit: open the prefilled issue. No CLI process.
    case feedback(url: String)

    /// The exact `gtmux` invocation. There is no second implementation of what any of
    /// these verbs MEANS: the app spends a process and lets the CLI decide, so a refusal
    /// the ledger would give at the terminal is the refusal it gives here.
    func argv(reason: String) -> [String] {
        switch self {
        case let .promote(id, audience):
            var a = ["knowledge", "promote", id, "--why", reason]
            if !audience.isEmpty { a += ["--for", audience] }
            return a
        case let .land(id, revision): return ["knowledge", "land", id, "--revision", revision, "--ref", reason]
        case let .carry(id): return ["knowledge", "land", id]
        case let .withdraw(id): return ["knowledge", "withdraw", id, "--why", reason]
        case let .retire(id): return ["knowledge", "retire", id, "--why", reason]
        case let .dismiss(key): return ["knowledge", "dismiss", "--capture", key, "--why", reason]
        case let .confirm(id): return ["knowledge", "confirm", id]
        case .sync: return ["knowledge", "sync"]
        case let .capture(topic, lesson):
            let cleanTopic = topic.trimmingCharacters(in: .whitespacesAndNewlines)
            let cleanLesson = lesson.trimmingCharacters(in: .whitespacesAndNewlines)
            return ["capture", "--", cleanLesson, "@\(cleanTopic)"]
        case .feedback: return []
        }
    }

    /// True for the two that take something away. Only the wording differs; the CLI
    /// gates them identically.
    var removes: Bool {
        switch self {
        case .retire, .dismiss: return true
        default: return false
        }
    }

    /// Whether the sheet needs a line of text before it can confirm.
    var needsReason: Bool {
        switch self {
        case .carry, .confirm, .sync, .capture, .feedback: return false
        default: return true
        }
    }

    /// Whether this act runs the CLI at all (`feedback` opens a browser instead).
    var runsCLI: Bool {
        if case .feedback = self { return false }
        return true
    }
}

/// The four audiences, in the order the picker shows them, with the one word each wears
/// on every screen.
enum KnowledgeAudience: String, CaseIterable {
    case hq, machine, repo, everyone

    func word(_ l10n: L10n) -> String {
        switch self {
        case .hq: return l10n.tr("HQ standing rules", "HQ 固定规则")
        case .machine: return l10n.tr("Agents on this computer", "本机 Agent")
        case .repo: return l10n.tr("Agents in one project", "指定项目的 Agent")
        case .everyone: return l10n.tr("gtmux product feedback", "gtmux 产品改进建议")
        }
    }
}

/// The words one act wears: the row's button, and the confirm sheet's title, hint and
/// example.
///
/// UI labels describe the user's decision; argv retains the established ledger verbs.
/// Choosing an audience prepares a brief and never silently applies it.
struct KnowledgeActCopy {
    let button: String
    let title: String
    let hint: String
    let placeholder: String
    /// What the reason is called by the CLI flag it becomes ("" when there is none).
    let field: String
}

extension KnowledgeAct {
    func copy(_ l10n: L10n) -> KnowledgeActCopy {
        switch self {
        case .land:
            return KnowledgeActCopy(
                button: l10n.tr("Record result…", "记录应用结果…"),
                title: l10n.tr("Record the application result", "记录知识应用结果"),
                hint: l10n.tr(
                    "Enter where you recorded it, such as a PR, spec, runbook or issue. The ledger keeps this reference.",
                    "填写实际记录位置，例如 PR、规范、操作手册或 issue。台账会保存这项信息。"),
                placeholder: l10n.tr("e.g. AGENTS.md / PR #888", "例如 AGENTS.md / PR #888"),
                field: "--ref")
        case .carry:
            return KnowledgeActCopy(
                button: l10n.tr("Write instructions…", "写入指令…"),
                title: l10n.tr("Write knowledge into instructions", "将知识写入指令"),
                hint: l10n.tr(
                    "Writes this entry into LOCAL.md, local agent global rules, or the repo's AGENTS.md and records the destination. Repo files are not committed automatically; running sessions may need to restart.",
                    "把这条经验写入 LOCAL.md、本机 Agent 全局规则或仓库 AGENTS.md，并记下写入位置。仓库文件不会自动提交；正在运行的会话需重开才会读到。"),
                placeholder: "",
                field: "")
        case .withdraw:
            return KnowledgeActCopy(
                button: l10n.tr("Cancel this plan…", "取消本次安排…"),
                title: l10n.tr("Cancel this use plan", "取消本次使用安排"),
                hint: l10n.tr(
                    "The entry stays. Cancel the pending plan and record why. Instruction files already written are not rolled back.",
                    "保留知识条目，取消尚未完成的使用安排，并记录原因。不会回滚已写入的指令文件。"),
                placeholder: l10n.tr("e.g. only true on this machine", "例如 只在这台机器上成立"),
                field: "--why")
        case .retire:
            return KnowledgeActCopy(
                button: l10n.tr("Mark as no longer applicable…", "标记为不再适用…"),
                title: l10n.tr("Mark as no longer applicable", "标记为不再适用"),
                hint: l10n.tr(
                    "Explain why this entry no longer applies. The ledger keeps your reason.",
                    "说明这条知识为何不再适用。原因会保留在台账中。"),
                placeholder: l10n.tr("e.g. the office network was fixed",
                                     "例如 办公网已修好，这条不再成立"),
                field: "--why")
        case .promote:
            return KnowledgeActCopy(
                button: l10n.tr("Choose how to use…", "设置使用方式…"),
                title: l10n.tr("Choose how to use this knowledge", "选择知识的使用方式"),
                hint: l10n.tr(
                    "Save a use plan and a reason. Then write the instructions or review and submit product feedback from the entry.",
                    "选择用途并保存原因。保存后可在详情中写入指令，或审阅并提交产品反馈。"),
                placeholder: l10n.tr("e.g. every dispatch repeats this mistake",
                                     "例如 派活时总要说明完成标准"),
                field: "--why")
        case .dismiss:
            return KnowledgeActCopy(
                button: l10n.tr("Dismiss lead…", "驳回线索…"),
                title: l10n.tr("Dismiss this lead", "驳回这条线索"),
                hint: l10n.tr(
                    "Explain why this lead should be dismissed. It leaves the review queue, and the activity log keeps your reason.",
                    "说明驳回原因。线索将从待整理列表移除，原因会保留在活动记录中。"),
                placeholder: l10n.tr("e.g. already covered by pitfalls/…",
                                     "例如 已被 pitfalls/… 覆盖"),
                field: "--why")
        case .confirm:
            return KnowledgeActCopy(
                button: l10n.tr("Confirm", "确认"),
                title: l10n.tr("Confirm hypothesis", "确认待验证经验"),
                hint: l10n.tr(
                    "Marks this unverified note as confirmed in the knowledge ledger.",
                    "在知识库台账中将这条待验证经验标记为已确认。"),
                placeholder: "",
                field: "")
        case .sync:
            return KnowledgeActCopy(
                button: l10n.tr("Sync local agents", "同步本机 Agent"),
                title: l10n.tr("Sync local agent rules", "同步本机 Agent 规则"),
                hint: l10n.tr(
                    "Refreshes the managed gtmux rule block in local agent instruction files.",
                    "把本机共享规则同步写入各本地 Agent 的托管规则区块。"),
                placeholder: "",
                field: "")
        case .capture:
            return KnowledgeActCopy(
                button: l10n.tr("+ Capture", "+ 随手记录"),
                title: l10n.tr("Capture a note for HQ", "随手记录一条经验"),
                hint: l10n.tr(
                    "Adds a short lesson to the inbox queue so HQ can organize and file it.",
                    "把一句简明经验写入待整理队列，交由 HQ 归纳归档。"),
                placeholder: "",
                field: "")
        case .feedback:
            return KnowledgeActCopy(
                button: l10n.tr("Feedback to gtmux ↗", "反馈给 gtmux ↗"),
                title: l10n.tr("Feedback to gtmux", "反馈给 gtmux"),
                hint: l10n.tr(
                    "Opens prefilled feedback for you to review. After submitting, record the issue URL.",
                    "打开预填的改进反馈，由你审阅提交。提交后，用 issue 链接记录结果。"),
                placeholder: "",
                field: "")
        }
    }
}

/// Allowed promotion audiences for an entry: sensitive entries stay confined to HQ's LOCAL.md.
func allowedKnowledgeAudiences(for entry: KBEntry?) -> [KnowledgeAudience] {
    if entry?.sensitive == true {
        return [.hq]
    }
    return KnowledgeAudience.allCases
}

/// CLI sequence for promoting an entry, optionally carrying it into the target rule file
/// immediately when the audience supports automated writing.
func knowledgePromoteArgvs(id: String, audience: String, reason: String, carryNow: Bool) -> [[String]] {
    var seq: [[String]] = [KnowledgeAct.promote(id: id, audience: audience).argv(reason: reason)]
    if carryNow, !audience.isEmpty, audience != "everyone" {
        seq.append(KnowledgeAct.carry(id: id).argv(reason: ""))
    }
    return seq
}

/// CLI argv for CAS in-place revision (`gtmux knowledge revise`). Body travels via a
/// temporary file so multiline Markdown prose never rides shell/argv arguments.
func knowledgeReviseArgv(
    id: String,
    baseRevision: String,
    title: String,
    bodyFile: String,
    why: String,
    altLang: String? = nil,
    altTitle: String? = nil,
    altBodyFile: String? = nil
) -> [String] {
    var args = [
        "knowledge", "revise", id,
        "--revision", baseRevision,
        "--title", title,
        "--body-file", bodyFile,
    ]
    if let altLang, !altLang.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
        args += ["--alt-lang", altLang.trimmingCharacters(in: .whitespacesAndNewlines)]
    }
    if let altTitle, !altTitle.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
        args += ["--alt-title", altTitle.trimmingCharacters(in: .whitespacesAndNewlines)]
    }
    if let altBodyFile, !altBodyFile.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
        args += ["--alt-body-file", altBodyFile]
    }
    let cleanWhy = why.trimmingCharacters(in: .whitespacesAndNewlines)
    if !cleanWhy.isEmpty {
        args += ["--why", cleanWhy]
    }
    args.append("--json")
    return args
}

/// CLI argv for read-only revision history (`gtmux knowledge history`).
func knowledgeHistoryArgv(id: String, reveal: Bool = false) -> [String] {
    var args = ["knowledge", "history", id, "--json"]
    if reveal {
        args.append("--reveal")
    }
    return args
}

/// Computes the other language code to switch to when toggling a bilingual entry.
func knowledgeAlternateToggleTarget(for entry: KBEntry, activeLang: String) -> String? {
    guard let alt = entry.alt, !alt.lang.isEmpty else { return nil }
    let primary = (entry.lang?.isEmpty == false) ? entry.lang! : (alt.lang == "zh" ? "en" : "zh")
    return activeLang == alt.lang ? primary : alt.lang
}

/// Sensitive entries must be explicitly revealed AND entry detail must have finished loading
/// before opening the in-place editor so an owner never overwrites prose with an empty buffer.
func canEditKnowledgeEntry(_ entry: KBEntry, revealedIDs: Set<String>, detailLoaded: Bool = true) -> Bool {
    guard detailLoaded else { return false }
    if entry.sensitive == true {
        return revealedIDs.contains(entry.id)
    }
    return true
}

/// Which acts an entry offers, in the order they are shown.
///
/// The promotion lifecycle decides the first ones, and the CLI is the authority on that:
/// promoting an entry that is already promoted and unlanded is refused, so a pending entry
/// offers the exit its AUDIENCE has instead — gtmux carries it for hq / machine / repo, a
/// person opens the issue for everyone, and a promotion with no audience can only be
/// landed by hand or withdrawn.
func knowledgeActs(for entry: KBEntry) -> [KnowledgeAct] {
    let id = entry.id
    var prefix: [KnowledgeAct] = []
    if entry.status == "hypothesis" {
        prefix.append(.confirm(id: id))
    }
    guard entry.pending else { return prefix + [.promote(id: id, audience: ""), .retire(id: id)] }
    switch entry.audience ?? "" {
    case "hq", "machine", "repo":
        return prefix + [.carry(id: id), .withdraw(id: id), .retire(id: id)]
    case "everyone":
        var acts: [KnowledgeAct] = []
        if let url = entry.issueUrl, !url.isEmpty { acts.append(.feedback(url: url)) }
        return prefix + acts + [.land(id: id, revision: entry.revision ?? ""), .withdraw(id: id), .retire(id: id)]
    default:
        return prefix + [.land(id: id, revision: entry.revision ?? ""), .withdraw(id: id), .retire(id: id)]
    }
}

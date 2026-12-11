import Foundation
import CoreFoundation

struct DesktopChatSender: Decodable, Equatable {
    let kind: String
    let label: String
    var agent: String? = nil
    var pane: String? = nil
}

struct DesktopConversationEntry: Identifiable {
    let id: String
    let turn: DesktopChatTurn
}

/// Reports whether raw text consists solely of gtmux system-injected wake,
/// control, coordination, or notification lines (never matching real human
/// `[gtmux workspace message ...]`).
func isSystemWakePrompt(_ raw: String) -> Bool {
    var stripped = raw
        .replacingOccurrences(of: #"</?pasted_content(?:\s+id="[^"]*")?\s*>"#, with: "", options: .regularExpression)
        .trimmingCharacters(in: .whitespacesAndNewlines)
    if stripped.isEmpty || stripped.hasPrefix("[gtmux workspace message ") {
        return false
    }
    stripped = stripped
        .replacingOccurrences(of: #"(?s)<(system-reminder|task-notification)\b[^>]*>.*?</(system-reminder|task-notification)>"#, with: "", options: .regularExpression)
        .replacingOccurrences(of: #"(?s)<(system-reminder|task-notification)\b[^>]*>.*"#, with: "", options: .regularExpression)
        .trimmingCharacters(in: .whitespacesAndNewlines)
    if stripped.isEmpty || stripped.hasPrefix("[gtmux workspace message ") {
        return false
    }
    let coordPrefixes = [
        "[gtmux HQ inbox notice ",
        "[gtmux HQ coordination]",
        "[gtmux HQ reply to agent request ",
        "[gtmux agent note]",
        "[gtmux goal-step ",
        "[gtmux relay ",
    ]
    if coordPrefixes.contains(where: { stripped.hasPrefix($0) }) {
        return true
    }
    var matched = false
    var inQuote = false
    for line in stripped.split(separator: "\n", omittingEmptySubsequences: false) {
        let t = line.trimmingCharacters(in: .whitespacesAndNewlines)
        if t.isEmpty || t.range(of: #"^\[gtmux session binding\] [0-9a-f]{32}$"#, options: .regularExpression) != nil {
            continue
        }
        if inQuote {
            let quoteCount = t.filter { $0 == "\"" }.count
            if quoteCount % 2 == 1 { inQuote = false }
            continue
        }
        if coordPrefixes.contains(where: { t.hasPrefix($0) }) {
            return true
        }
        let isWake =
            t.hasPrefix("[CONTROL gtmux:") ||
            t.hasPrefix("[SYSTEM NOTIFICATION") ||
            t.hasPrefix("[gtmux]") ||
            t.hasPrefix("» ") ||
            (t.hasPrefix("»") && t.contains("gtmux·"))
        if isWake {
            matched = true
            let quoteCount = t.filter { $0 == "\"" }.count
            inQuote = (quoteCount % 2 == 1)
            continue
        }
        return false
    }
    return matched
}

extension DesktopChatTurn {
    var fullReply: String {
        let text = (segments ?? []).compactMap(\.text).filter { !$0.isEmpty }.joined(separator: "\n\n")
        return text.isEmpty ? response : text
    }
    var preview: String {
        Markdown.parseBlocks(fullReply).flatMap { block -> [String] in
            switch block {
            case .heading(_, let spans), .paragraph(let spans), .quote(let spans): return [mdPlain(spans)]
            case .bullets(let items), .ordered(let items, _): return items.map(mdPlain)
            case .code(let text): return [text]
            case .table(let header, let rows): return [header.map(mdPlain).joined(separator: " · ")] + rows.map { $0.map(mdPlain).joined(separator: " · ") }
            case .rule: return []
            }
        }.joined(separator: " · ").split(whereSeparator: \.isWhitespace).joined(separator: " ")
    }
    func identity(index: Int) -> String {
        "\(sessionID ?? ""):\(time ?? "row-\(index)"):\(prompt.prefix(128))"
    }
    var isSystemWake: Bool {
        if from?.kind == "system" { return true }
        if from != nil { return false }
        return isSystemWakePrompt(prompt)
    }
    var isHuman: Bool { !isSystemWake && (from == nil || from?.kind == "user") }
    func senderLabel(_ l: L10n) -> String {
        if isSystemWake { return l.tr("gtmux · System wake", "gtmux · 系统唤醒") }
        if isHuman { return l.tr("You", "你") }
        if from?.kind == "hq" { return "gtmux HQ" }
        return from?.label ?? l.tr("Agent", "Agent")
    }
}

extension DesktopChatStep {
    var action: String {
        let known = Set(["read", "list", "search", "command", "edit", "web", "code", "wait", "agent", "tool"])
        if let operation, known.contains(operation) { return operation }
        let loweredTitle = title.lowercased()
        if loweredTitle == "web.run" || loweredTitle == "web__run" ||
            loweredTitle.hasSuffix(".web.run") || loweredTitle.hasSuffix("__web.run") ||
            loweredTitle.hasSuffix(".web__run") || loweredTitle.hasSuffix("__web__run") {
            return "web"
        }
        let name = title.components(separatedBy: "__").last?.components(separatedBy: ".").last?.lowercased() ?? ""
        switch name {
        case "read", "readfile", "read_file", "read_text_file": return "read"
        case "ls", "list", "list_files", "list_directory", "glob": return "list"
        case "grep", "rg", "search", "search_query", "find", "find_files": return "search"
        case "bash", "shell", "exec", "exec_command", "local_shell", "run_command": return "command"
        case "edit", "write", "apply_patch", "patch", "write_file", "edit_file": return "edit"
        case "web_search", "websearch", "search_web", "webfetch", "web_fetch", "browse", "open_url", "fetch", "fetchurl": return "web"
        case "js", "python": return "code"
        case "wait", "wait_for", "waitfor", "sleep", "wait_agent", "taskoutput": return "wait"
        case "agent", "task", "spawn_agent", "delegate", "followup_task", "resume_agent": return "agent"
        default: return "tool"
        }
    }
    var symbol: String {
        switch action {
        case "read": return "doc.text"
        case "list": return "folder"
        case "search": return "magnifyingglass"
        case "command": return "terminal"
        case "edit": return "square.and.pencil"
        case "web": return "globe"
        case "code": return "curlybraces"
        case "wait": return "clock"
        case "agent": return "person.2"
        default: return "wrench.and.screwdriver"
        }
    }
    func actionLabel(_ l: L10n) -> String {
        switch action {
        case "read": return l.tr("Read file", "读取文件")
        case "list": return l.tr("List files", "浏览目录")
        case "search": return l.tr("Search", "搜索")
        case "command": return l.tr("Run command", "运行命令")
        case "edit": return l.tr("Edit file", "编辑文件")
        case "web": return l.tr("Browse web", "访问网页")
        case "code": return l.tr("Run code", "运行代码")
        case "wait": return l.tr("Wait", "等待")
        case "agent": return l.tr("Delegate", "委派任务")
        default: return title.isEmpty ? l.tr("Tool call", "工具调用") : title
        }
    }
    /// Cross-surface step-group summary matching mobile `activitySummary` and Web `activity.js`.
    /// Stays identical whether the disclosure row is collapsed or expanded.
    static func summary(_ steps: [DesktopChatStep], l10n: L10n) -> String {
        var counts: [String: Int] = [:]
        var order: [String] = []
        var hasGeneric = false
        for step in steps {
            let label: String
            if step.action == "tool" {
                hasGeneric = true
                label = l10n.tr("Tool call", "工具调用")
            } else {
                label = step.actionLabel(l10n)
            }
            if counts[label] == nil { order.append(label) }
            counts[label, default: 0] += 1
        }
        let ordered = order.sorted { a, b in
            let ca = counts[a] ?? 0
            let cb = counts[b] ?? 0
            if ca != cb { return ca > cb }
            return (order.firstIndex(of: a) ?? 0) < (order.firstIndex(of: b) ?? 0)
        }
        if ordered.count == 1 && !(hasGeneric && steps.count > 1) {
            return ordered[0]
        }
        if ordered.count == 2 && !hasGeneric {
            return ordered.joined(separator: l10n.tr(", ", "、"))
        }
        return l10n.tr("Steps", "步骤")
    }
    var recordedInput: String { input.flatMap { $0.isEmpty ? nil : $0 } ?? detail ?? "" }
    var hasDetails: Bool {
        !(input ?? "").isEmpty || !(workdir ?? "").isEmpty || detailsTruncated == true ||
            (!(detail ?? "").isEmpty && detail?.lowercased() != title.lowercased())
    }
    func preview(_ l: L10n) -> String {
        func compact(_ text: String) -> String {
            let text = text.split(whereSeparator: \.isWhitespace).joined(separator: " ")
            return text.count > 160 ? String(text.prefix(159)) + "…" : text
        }
        let parameters = inputKind == "parameters" || inputKind == "arguments" && (action == "agent" || action == "wait")
        if parameters, let input, !input.isEmpty {
            if let detail, !detail.isEmpty, !detail.trimmingCharacters(in: .whitespaces).hasPrefix("{"), detail != title { return compact(detail) }
            if input.utf8.count <= 8192, let data = input.data(using: .utf8),
               let values = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any] {
                if action == "agent" {
                    for key in ["description", "title", "message", "prompt", "task_name"] {
                        if let text = values[key] as? String, !text.isEmpty { return compact(text) }
                    }
                } else if action == "wait" {
                    for (key, en, zh) in [("duration_ms", "Requested", "设定"), ("yield_time_ms", "Up to", "最多"), ("timeout_ms", "Timeout setting", "超时设置")] {
                        if let number = values[key] as? NSNumber, CFGetTypeID(number) != CFBooleanGetTypeID(), number.doubleValue.isFinite, number.doubleValue >= 0, number.doubleValue <= 9_007_199_254_740_991 {
                            return l.tr("\(en) \(number.doubleValue / 1000)s", "\(zh) \(number.doubleValue / 1000) 秒")
                        }
                    }
                }
            }
            return l.tr("Recorded parameters", "已记录参数")
        }
        return compact(recordedInput.isEmpty ? title : recordedInput)
    }
}

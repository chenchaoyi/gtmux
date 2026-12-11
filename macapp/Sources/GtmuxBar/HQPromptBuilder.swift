import Foundation

/// Canonical builders for structured HQ composer prefill prompts.
/// Every prompt separates quoted context (`> ` lines) from the user's reply cue
/// with a blank line (`\n\n`) so the user can type immediately at the bottom.
enum HQPromptBuilder {
    /// Builds a Markdown blockquote context block followed by a blank line and prompt cue.
    /// Does not strip trailing spaces from `prompt` so cues like `"My reply: "` stay ready for typing.
    static func quotedContext(header: String, lines: [String] = [], prompt: String) -> String {
        var quoted: [String] = []
        let appendQuotedLines: (String) -> Void = { raw in
            let normalized = raw
                .replacingOccurrences(of: "\r\n", with: "\n")
                .replacingOccurrences(of: "\r", with: "\n")
            for subline in normalized.split(separator: "\n", omittingEmptySubsequences: false) {
                let trimmed = subline.trimmingCharacters(in: .whitespaces)
                guard !trimmed.isEmpty else { continue }
                quoted.append("> \(trimmed)")
            }
        }
        appendQuotedLines(header)
        for line in lines {
            appendQuotedLines(line)
        }
        guard !quoted.isEmpty else { return prompt }
        return quoted.joined(separator: "\n") + "\n\n" + prompt
    }

    /// Builds a structured prompt for discussing a Session Insights coaching review with HQ.
    static func insightsReview(
        reviewID: String,
        daysLabel: String,
        headline: String,
        friction: [String],
        actions: [String],
        lang: String
    ) -> String {
        let zh = lang == "zh"
        var metaParts: [String] = []
        let cleanID = reviewID.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanDays = daysLabel.trimmingCharacters(in: .whitespacesAndNewlines)
        if !cleanID.isEmpty { metaParts.append(cleanID) }
        if !cleanDays.isEmpty { metaParts.append(cleanDays) }
        let metaSuffix = metaParts.isEmpty ? "" : " (\(metaParts.joined(separator: " · ")))"
        let header = zh
            ? "**【会话洞察 · 深度复盘】**\(metaSuffix)"
            : "**[Session Insights · Coaching Review]**\(metaSuffix)"

        var lines: [String] = []
        let cleanHeadline = headline.trimmingCharacters(in: .whitespacesAndNewlines)
        if !cleanHeadline.isEmpty {
            lines.append(cleanHeadline)
        }
        let cleanFriction = friction
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
        if !cleanFriction.isEmpty {
            let joined = cleanFriction.joined(separator: zh ? "；" : "; ")
            lines.append(zh ? "主要摩擦：\(joined)" : "Key friction: \(joined)")
        }
        let cleanActions = actions
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
        if !cleanActions.isEmpty {
            let joined = cleanActions.joined(separator: zh ? "；" : "; ")
            lines.append(zh ? "可执行建议：\(joined)" : "Suggested actions: \(joined)")
        }

        let cue = zh ? "我的想法 / 问题：" : "My thoughts / question: "
        return quotedContext(header: header, lines: lines, prompt: cue)
    }

    /// Builds a structured prompt for discussing a single Session Insights recommendation with HQ.
    static func insightsRecommendation(
        reviewID: String,
        topic: String,
        title: String,
        lesson: String,
        evidence: String,
        lang: String
    ) -> String {
        let zh = lang == "zh"
        let cleanID = reviewID.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanTopic = topic.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanTitle = title.trimmingCharacters(in: .whitespacesAndNewlines)

        var headerSuffixParts: [String] = []
        if !cleanTitle.isEmpty { headerSuffixParts.append(cleanTitle) }
        var tags: [String] = []
        if !cleanTopic.isEmpty { tags.append("@\(cleanTopic)") }
        if !cleanID.isEmpty { tags.append(cleanID) }
        if !tags.isEmpty {
            headerSuffixParts.append("[\(tags.joined(separator: " · "))]")
        }
        let suffix = headerSuffixParts.isEmpty ? "" : " " + headerSuffixParts.joined(separator: " ")
        let header = zh
            ? "**【会话洞察 · 建议】**\(suffix)"
            : "**[Session Insights · Recommendation]**\(suffix)"

        var lines: [String] = []
        let cleanLesson = lesson.trimmingCharacters(in: .whitespacesAndNewlines)
        if !cleanLesson.isEmpty {
            lines.append(cleanLesson)
        }
        let cleanEvidence = evidence.trimmingCharacters(in: .whitespacesAndNewlines)
        if !cleanEvidence.isEmpty {
            lines.append(zh ? "依据：\(cleanEvidence)" : "Evidence: \(cleanEvidence)")
        }

        let cue = zh ? "我的想法 / 问题：" : "My thoughts / question: "
        return quotedContext(header: header, lines: lines, prompt: cue)
    }

    /// Builds a structured prompt for replying to a Situation Board decision item.
    static func boardDecisionReply(
        number: Int,
        headline: String,
        lang: String
    ) -> String {
        let zh = lang == "zh"
        let numTag = number > 0 ? " #\(number)" : ""
        let cleanHeadline = headline.trimmingCharacters(in: .whitespacesAndNewlines)
        let titleSuffix = cleanHeadline.isEmpty ? "" : " \(cleanHeadline)"
        let header = zh
            ? "**【态势板 · 待定\(numTag)】**\(titleSuffix)"
            : "**[Situation Board · Decision\(numTag)]**\(titleSuffix)"
        let cue = zh ? "我的回复：" : "My reply: "
        return quotedContext(header: header, lines: [], prompt: cue)
    }

    /// Builds a structured prompt asking HQ to refine or retire a knowledge base entry.
    static func knowledgeRefine(
        entryID: String,
        title: String,
        lang: String
    ) -> String {
        let zh = lang == "zh"
        let cleanID = entryID.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanTitle = title.trimmingCharacters(in: .whitespacesAndNewlines)
        let titleSuffix = cleanTitle.isEmpty ? "" : " \(cleanTitle)"
        let header = zh
            ? "**【知识库 · \(cleanID)】**\(titleSuffix)"
            : "**[Knowledge · \(cleanID)]**\(titleSuffix)"
        let cue = zh
            ? "请精炼整理该条目：顶部保留 2–3 条简明核心规则，其余历史排查经过与出处归并到「## 证据与历史」（最多 3 条）；若已过时请直接建议退休并说明原因。"
            : "Please refine this entry: keep 2–3 concise core rules at the top and consolidate remaining incident logs and citations under '## Evidence & history' (at most 3 items); if obsolete, recommend retiring it with a brief reason."
        return quotedContext(header: header, lines: [], prompt: cue)
    }

    /// Builds a structured prompt for answering a pending human-input question.
    static func humanInputReply(
        prompt: String,
        choice: String,
        lang: String
    ) -> String {
        let zh = lang == "zh"
        let cleanPrompt = prompt
            .replacingOccurrences(of: "\r\n", with: "\n")
            .replacingOccurrences(of: "\r", with: "\n")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        let promptLines = cleanPrompt
            .split(separator: "\n", omittingEmptySubsequences: false)
            .map { $0.trimmingCharacters(in: .whitespaces) }
            .filter { !$0.isEmpty }
        let firstLine = promptLines.first ?? ""
        let extraLines = Array(promptLines.dropFirst())
        let firstSuffix = firstLine.isEmpty ? "" : " \(firstLine)"
        let header = zh
            ? "**【待确认问题】**\(firstSuffix)"
            : "**[Question]**\(firstSuffix)"
        let cue = choice.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            ? (zh ? "我的回复：" : "My reply: ")
            : choice
        return quotedContext(header: header, lines: extraLines, prompt: cue)
    }
}

import Foundation

/// Lightweight, cached Chinese Pinyin normalization for keyboard-first Command Deck
/// search. Converts CJK strings once via CoreFoundation (`CFStringTransform`) into
/// contiguous full pinyin (`richanggengxin`) and word initials (`rcgx`), with zero
/// transform cost for pure-ASCII fields.
enum PalettePinyinSearch {
    struct Keys: Equatable, Sendable {
        let full: String
        let initials: String
    }

    private static let lock = NSLock()
    private static var cache: [String: Keys] = [:]
    private static let maxCacheEntries = 1024

    static func containsCJK(_ text: String) -> Bool {
        for scalar in text.unicodeScalars {
            let v = scalar.value
            if (0x4E00...0x9FFF).contains(v)
                || (0x3400...0x4DBF).contains(v)
                || (0xF900...0xFAFF).contains(v)
                || (0x20000...0x2A6DF).contains(v)
            {
                return true
            }
        }
        return false
    }

    static func keys(for text: String) -> Keys {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, containsCJK(trimmed) else {
            return Keys(full: "", initials: "")
        }

        lock.lock()
        if let hit = cache[trimmed] {
            lock.unlock()
            return hit
        }
        lock.unlock()

        let computed = computeKeys(trimmed)

        lock.lock()
        if cache.count >= maxCacheEntries {
            cache.removeAll(keepingCapacity: true)
        }
        cache[trimmed] = computed
        lock.unlock()
        return computed
    }

    private static func computeKeys(_ text: String) -> Keys {
        // Insert spaces around CJK scalars so mixed strings like "日常api" split cleanly
        // into syllable tokens ("ri chang api") rather than fusing with ASCII letters.
        var spaced = ""
        spaced.reserveCapacity(text.count * 2)
        for scalar in text.unicodeScalars {
            let v = scalar.value
            let isCJK = (0x4E00...0x9FFF).contains(v)
                || (0x3400...0x4DBF).contains(v)
                || (0xF900...0xFAFF).contains(v)
                || (0x20000...0x2A6DF).contains(v)
            if isCJK {
                spaced.append(" ")
                spaced.unicodeScalars.append(scalar)
                spaced.append(" ")
            } else {
                spaced.unicodeScalars.append(scalar)
            }
        }

        let mutable = NSMutableString(string: spaced)
        CFStringTransform(mutable, nil, kCFStringTransformToLatin, false)
        CFStringTransform(mutable, nil, kCFStringTransformStripCombiningMarks, false)

        let latin = (mutable as String).lowercased()
        let tokens = latin.components(separatedBy: CharacterSet.alphanumerics.inverted)
            .filter { !$0.isEmpty }
        guard !tokens.isEmpty else { return Keys(full: "", initials: "") }

        let full = tokens.joined()
        var initials = ""
        initials.reserveCapacity(tokens.count)
        for tok in tokens {
            if let first = tok.first {
                initials.append(first)
            }
        }
        return Keys(full: full, initials: initials)
    }

    private static func isAllowedQueryScalar(_ s: UnicodeScalar) -> Bool {
        guard s.isASCII else { return false }
        if CharacterSet.alphanumerics.contains(s) { return true }
        return s == " " || s == "\t" || s == "-" || s == "_"
    }

    private static func singleTokenScore(token: String, field: String, pinyinKeys: Keys?) -> Int {
        if field == token { return 75 }
        if field.hasPrefix(token) { return 65 }
        if field.contains(token) { return 55 }
        if let k = pinyinKeys, (!k.initials.isEmpty || !k.full.isEmpty) {
            if k.initials == token || k.full == token { return 75 }
            if k.initials.hasPrefix(token) || k.full.hasPrefix(token) { return 65 }
            if k.initials.contains(token) || k.full.contains(token) { return 50 }
        }
        return 0
    }

    /// Scores an ASCII/latin query against any CJK strings in `fields`.
    /// Supports spaces, hyphens, and underscores for multi-token Pinyin + ASCII queries
    /// (e.g. `"rc api"`, `"ri chang"`, `"rc_api"` matching `"日常更新 api"`).
    /// Returns 0 when the query itself is empty or non-ASCII, or no field has CJK.
    static func matchScore(fields: [String], query: String) -> Int {
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !q.isEmpty else { return 0 }
        // Only run Pinyin matching when query consists of ASCII alphanumerics and token separators.
        guard q.unicodeScalars.allSatisfy(isAllowedQueryScalar) else {
            return 0
        }
        let tokens = q.components(separatedBy: CharacterSet.alphanumerics.inverted)
            .filter { !$0.isEmpty }
        guard !tokens.isEmpty else { return 0 }

        let normalizedFields = fields
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }
            .filter { !$0.isEmpty }
        let prepared: [(field: String, hasCJK: Bool, keys: Keys?)] = normalizedFields.map { f in
            let cjk = containsCJK(f)
            return (f, cjk, cjk ? keys(for: f) : nil)
        }
        guard prepared.contains(where: \.hasCJK) else { return 0 }

        let compact = tokens.joined()
        var best = 0
        for item in prepared where item.hasCJK {
            guard let k = item.keys, (!k.initials.isEmpty || !k.full.isEmpty) else { continue }
            if k.initials == compact || k.full == compact {
                best = max(best, 75)
            } else if k.initials.hasPrefix(compact) || k.full.hasPrefix(compact) {
                best = max(best, 65)
            } else if k.initials.contains(compact) || k.full.contains(compact) {
                best = max(best, 50)
            } else if tokens.count == 1, compact.count >= 2,
                      (AgentStore.fuzzy(compact, in: k.initials) || AgentStore.fuzzy(compact, in: k.full)) {
                best = max(best, 25)
            }
        }

        if tokens.count > 1 {
            // Single-field multi-token match (e.g. "rc api" or "ri chang" against "日常更新 api").
            for item in prepared where item.hasCJK {
                var minScore = Int.max
                var allMatched = true
                for tok in tokens {
                    let s = singleTokenScore(token: tok, field: item.field, pinyinKeys: item.keys)
                    if s == 0 {
                        allMatched = false
                        break
                    }
                    minScore = min(minScore, s)
                }
                if allMatched, minScore != Int.max {
                    best = max(best, min(65, max(50, minScore)))
                }
            }

            // Cross-field multi-token match where at least one token matched via CJK Pinyin.
            if best < 50 {
                var allMatched = true
                var usedCJKPinyin = false
                for tok in tokens {
                    var bestTok = 0
                    for item in prepared {
                        let s = singleTokenScore(token: tok, field: item.field, pinyinKeys: item.keys)
                        if s > bestTok {
                            bestTok = s
                        }
                        if item.hasCJK, !item.field.contains(tok), s > 0 {
                            usedCJKPinyin = true
                        }
                    }
                    if bestTok == 0 {
                        allMatched = false
                        break
                    }
                }
                if allMatched && usedCJKPinyin {
                    best = max(best, 50)
                }
            }
        }

        return best
    }
}

/// Lightweight MRU (most-recently-used) ring of jumped agent IDs powering `⌘L`
/// last-session toggle (Alt-Tab ergonomics for tmux/agent panes).
struct PaletteMRUHistory: Equatable {
    private(set) var ids: [String] = []
    let limit: Int

    init(limit: Int = 16) {
        self.limit = max(2, limit)
    }

    mutating func record(_ agentID: String) {
        guard !agentID.isEmpty else { return }
        ids.removeAll { $0 == agentID }
        ids.insert(agentID, at: 0)
        if ids.count > limit {
            ids.removeLast(ids.count - limit)
        }
    }

    /// Resolves the best previous live agent to jump to when the user presses `⌘L`.
    /// Skips the currently selected agent ID (if provided) and any panes that have exited.
    func target(excluding currentID: String?, among agents: [Agent]) -> Agent? {
        let byID = Dictionary(uniqueKeysWithValues: agents.map { ($0.id, $0) })
        // Prefer the first recorded live agent that differs from the current one;
        // if we have only ever jumped to one agent (and it isn't selected), return it.
        var fallback: Agent?
        for (idx, id) in ids.enumerated() {
            guard let live = byID[id] else { continue }
            if let currentID, id == currentID {
                continue
            }
            if idx == 0 {
                // Most recent jumped agent is different from current selection -> jump back to it
                // unless there is a second distinct live agent and currentID is nil.
                if currentID != nil {
                    return live
                }
                fallback = live
            } else {
                return live
            }
        }
        return fallback
    }

    /// Resolves the target for `⌘L` inside the Command Deck.
    /// When the user has not manually moved selection after opening (`!selectionMovedByUser`),
    /// smart-focus may have landed on an urgent waiting session `C` while the user was actually
    /// working in `ids.first` (`B`), so we exclude `ids.first` first to jump back to `A`.
    func targetForPalette(
        selectedAgentID: String?,
        selectionMovedByUser: Bool,
        among agents: [Agent]
    ) -> Agent? {
        if !selectionMovedByUser, let mostRecent = ids.first {
            if let previous = target(excluding: mostRecent, among: agents) {
                return previous
            }
        }
        return target(excluding: selectedAgentID, among: agents)
    }
}

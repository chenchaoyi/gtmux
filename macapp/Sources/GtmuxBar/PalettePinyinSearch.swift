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

    /// Scores an ASCII/latin query against any CJK strings in `fields`.
    /// Returns 0 when the query itself is empty or non-ASCII, or no field has CJK.
    static func matchScore(fields: [String], query: String) -> Int {
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !q.isEmpty else { return 0 }
        // Only run Pinyin matching when query is ASCII alphanumeric (e.g. "rc", "richang").
        guard q.unicodeScalars.allSatisfy({ $0.isASCII && CharacterSet.alphanumerics.contains($0) }) else {
            return 0
        }

        var best = 0
        for field in fields where containsCJK(field) {
            let k = keys(for: field)
            if k.initials.isEmpty && k.full.isEmpty { continue }
            if k.initials == q || k.full == q {
                best = max(best, 75)
            } else if k.initials.hasPrefix(q) || k.full.hasPrefix(q) {
                best = max(best, 65)
            } else if k.initials.contains(q) || k.full.contains(q) {
                best = max(best, 50)
            } else if q.count >= 2 && (AgentStore.fuzzy(q, in: k.initials) || AgentStore.fuzzy(q, in: k.full)) {
                best = max(best, 25)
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
}

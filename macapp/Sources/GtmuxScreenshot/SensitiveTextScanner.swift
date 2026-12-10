import CoreGraphics
import Foundation
import Vision

public enum SensitiveTextKind: String, CaseIterable, Codable, Sendable {
    case secret
    case password
    case email
    case phone
    case card
    case idNumber
    case ipAddress

    public var displayLabel: String {
        switch self {
        case .secret: return "Secret / Token"
        case .password: return "Password"
        case .email: return "Email"
        case .phone: return "Phone"
        case .card: return "Card"
        case .idNumber: return "ID Number"
        case .ipAddress: return "IP Address"
        }
    }
}

public struct SensitiveMatch: Equatable, Sendable {
    public let kind: SensitiveTextKind
    public let range: Range<String.Index>

    public init(kind: SensitiveTextKind, range: Range<String.Index>) {
        self.kind = kind
        self.range = range
    }
}

/// A suggested opaque redaction box in top-left image pixels.
/// Deliberately carries ONLY bounding geometry and category — never raw secret text.
public struct RedactionSuggestion: Equatable, Sendable {
    public let kind: SensitiveTextKind
    public let label: String
    /// Bounding box in top-left image pixels (padded outward slightly to cover antialiased edges).
    public let rectImagePx: CGRect

    public init(kind: SensitiveTextKind, label: String? = nil, rectImagePx: CGRect) {
        self.kind = kind
        self.label = label ?? kind.displayLabel
        self.rectImagePx = rectImagePx
    }

    /// Converts the pixel box into image point coordinates for creating an opaque `.redact` mark.
    public func pointRect(scale: CGFloat, clampedTo bounds: CGRect) -> CGRect {
        let s = max(1, scale)
        let pt = CGRect(x: rectImagePx.minX / s, y: rectImagePx.minY / s,
                        width: rectImagePx.width / s, height: rectImagePx.height / s)
        return pt.standardized.intersection(bounds)
    }
}

/// High-precision pattern, entropy, and checksum detector for secrets and PII in recognized text.
/// Designed to avoid false positives on git commit SHAs, UUIDs, file paths, and code identifiers.
public enum SensitiveTextScanner {
    public static func matches(in line: String) -> [SensitiveMatch] {
        guard line.contains(where: { $0.isLetter || $0.isNumber }) else { return [] }
        var found: [SensitiveMatch] = []
        found += labeledValues(in: line)
        found += secretTokens(in: line)
        found += idNumbers(in: line)
        found += paymentCards(in: line)
        found += emails(in: line)
        found += chineseMobiles(in: line)
        found += ipv4Addresses(in: line)

        // Earlier checks carry higher specificity; deduplicate overlapping matches.
        var kept: [SensitiveMatch] = []
        for m in found where !kept.contains(where: { $0.range.overlaps(m.range) }) {
            kept.append(m)
        }
        return kept.sorted { $0.range.lowerBound < $1.range.lowerBound }
    }

    // MARK: - Precompiled regular expressions

    private static func compile(_ pattern: String) -> NSRegularExpression? {
        try? NSRegularExpression(pattern: pattern)
    }

    // MARK: - Labeled passwords & secrets

    private static let passwordLabels = #"password|passwd|pwd|passphrase|密码|口令"#
    private static let secretLabels = #"secret|token|api[ _-]?key|access[ _-]?key|private[ _-]?key|client[ _-]?secret|bearer|密钥|秘钥|令牌"#

    private static let labeledRegexes: [(NSRegularExpression, SensitiveTextKind)] = {
        let specs: [(String, SensitiveTextKind)] = [
            (passwordLabels, .password),
            (secretLabels, .secret),
        ]
        return specs.compactMap { labels, kind in
            let pattern = #"(?i)(?<![A-Za-z])(?:"# + labels + #")\s*["']?\s*(?:[:：=]|\s+)\s*["']?([^\s"',;，；]{4,})"#
            return compile(pattern).map { ($0, kind) }
        }
    }()

    private static func labeledValues(in line: String) -> [SensitiveMatch] {
        var found: [SensitiveMatch] = []
        for (regex, kind) in labeledRegexes {
            for r in regexRanges(regex, in: line, group: 1) {
                let candidate = String(line[r])
                // Ignore obvious placeholder words like "true", "false", "none", "null", "<redacted>".
                let lower = candidate.lowercased()
                if ["true", "false", "null", "none", "nil", "empty", "required", "optional"].contains(lower) { continue }
                found.append(SensitiveMatch(kind: kind, range: r))
            }
        }
        return found
    }

    // MARK: - Known API keys, JWTs, PEM blocks, and high-entropy tokens

    private static let keyRegexes: [NSRegularExpression] = [
        #"sk-(?:ant-|proj-)?[A-Za-z0-9_|-]{20,}"#,
        #"(?:sk|rk|pk)_(?:live|test)_[A-Za-z0-9|]{16,}"#,
        #"gh[pousr]_[A-Za-z0-9|]{30,}"#,
        #"github_pat_[A-Za-z0-9_|]{22,}"#,
        #"glpat-[A-Za-z0-9_|-]{20,}"#,
        #"npm_[A-Za-z0-9]{36}"#,
        #"hf_[A-Za-z0-9|]{30,}"#,
        #"(?:AKIA|ASIA)[0-9A-Z]{16}"#,
        #"xox[abprs]-[A-Za-z0-9|-]{10,}"#,
        #"AIza[0-9A-Za-z_-]{35}"#,
        #"eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}"#,
        #"-----BEGIN [A-Z ]*PRIVATE KEY-----"#,
    ].compactMap(compile)

    private static let highEntropyRegex = compile(#"(?<![A-Za-z0-9_+/-])[A-Za-z0-9_+/-]{32,}={0,2}(?![A-Za-z0-9_+/-])"#)
    private static let wordinessRegex = compile(#"[A-Z]?[a-z]{3,}"#)
    private static let emailRegex = compile(#"(?<![A-Za-z0-9._%+-])[A-Za-z0-9._%+-]{1,64}@[A-Za-z0-9.-]+\.[A-Za-z]{2,16}(?![A-Za-z0-9.-])"#)
    private static let chineseMobileRegex = compile(#"(?<![A-Za-z0-9])1[3-9][0-9]{9}(?![A-Za-z0-9])"#)
    private static let ipv4Regex = compile(#"(?<![0-9.])(?:(?:25[0-5]|2[0-4][0-9]|1[0-9]{2}|[1-9]?[0-9])\.){3}(?:25[0-5]|2[0-4][0-9]|1[0-9]{2}|[1-9]?[0-9])(?![0-9.])"#)
    private static let paymentCardRegex = compile(#"(?<![A-Za-z0-9])(?:[0-9][ -]?){13,19}(?<![ -])(?![A-Za-z0-9])"#)
    private static let idNumberRegex = compile(#"(?<![A-Za-z0-9])[1-9][0-9]{5}(?:19|20)[0-9]{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12][0-9]|3[01])[0-9]{3}[0-9Xx](?![A-Za-z0-9])"#)

    private static func secretTokens(in line: String) -> [SensitiveMatch] {
        var found = keyRegexes.flatMap { regexRanges($0, in: line) }.map { SensitiveMatch(kind: .secret, range: $0) }
        // High-entropy random token heuristic: >= 32 chars, mixed letters + digits, not pure hex/UUID, low wordiness.
        // Allow '=' only as trailing Base64 padding so "id=<uuid>" never merges key and value into one token.
        if let highEntropyRegex {
            for range in regexRanges(highEntropyRegex, in: line) {
                let token = line[range]
                let hasLetter = token.contains(where: \.isLetter)
                let hasDigit = token.contains(where: \.isNumber)
                let isHexLike = token.allSatisfy { $0.isHexDigit || $0 == "-" }
                if hasLetter, hasDigit, !isHexLike, wordiness(of: token) < 0.5, shannonEntropy(of: token) >= 3.5 {
                    found.append(SensitiveMatch(kind: .secret, range: range))
                }
            }
        }
        return found
    }

    public static func wordiness(of text: Substring) -> Double {
        guard let wordinessRegex else { return 0 }
        let s = String(text)
        let words = regexRanges(wordinessRegex, in: s).reduce(0) { $0 + s[$1].count }
        return Double(words) / Double(max(s.count, 1))
    }

    public static func shannonEntropy(of text: Substring) -> Double {
        guard !text.isEmpty else { return 0 }
        var counts: [Character: Int] = [:]
        for c in text { counts[c, default: 0] += 1 }
        let total = Double(text.count)
        return counts.values.reduce(0) { sum, n in
            let p = Double(n) / total
            return sum - p * log2(p)
        }
    }

    // MARK: - PII detectors

    private static func emails(in line: String) -> [SensitiveMatch] {
        guard let emailRegex else { return [] }
        return regexRanges(emailRegex, in: line)
            .map { SensitiveMatch(kind: .email, range: $0) }
    }

    private static func chineseMobiles(in line: String) -> [SensitiveMatch] {
        guard let chineseMobileRegex else { return [] }
        return regexRanges(chineseMobileRegex, in: line)
            .map { SensitiveMatch(kind: .phone, range: $0) }
    }

    private static func ipv4Addresses(in line: String) -> [SensitiveMatch] {
        guard let ipv4Regex else { return [] }
        return regexRanges(ipv4Regex, in: line)
            .filter { range in
                let ip = String(line[range])
                // Exclude loopback/unspecified/version-like zero addresses.
                return ip != "127.0.0.1" && ip != "0.0.0.0" && !ip.hasPrefix("0.")
            }
            .map { SensitiveMatch(kind: .ipAddress, range: $0) }
    }

    private static func paymentCards(in line: String) -> [SensitiveMatch] {
        guard let paymentCardRegex else { return [] }
        return regexRanges(paymentCardRegex, in: line)
            .filter { range in
                let digits = line[range].filter(\.isNumber)
                return (13...19).contains(digits.count) && passesLuhn(digits)
            }
            .map { SensitiveMatch(kind: .card, range: $0) }
    }

    private static func idNumbers(in line: String) -> [SensitiveMatch] {
        guard let idNumberRegex else { return [] }
        return regexRanges(idNumberRegex, in: line)
            .filter { isValidMainlandID(String(line[$0])) }
            .map { SensitiveMatch(kind: .idNumber, range: $0) }
    }

    public static func passesLuhn(_ digits: String) -> Bool {
        var sum = 0
        var doubleNext = false
        for ch in digits.reversed() {
            guard let d = ch.wholeNumberValue else { return false }
            if doubleNext {
                let v = d * 2
                sum += v > 9 ? v - 9 : v
            } else {
                sum += d
            }
            doubleNext.toggle()
        }
        return sum % 10 == 0
    }

    public static func isValidMainlandID(_ id: String) -> Bool {
        let chars = Array(id.uppercased())
        guard chars.count == 18 else { return false }
        let weights = [7, 9, 10, 5, 8, 4, 2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2]
        let checkChars: [Character] = ["1", "0", "X", "9", "8", "7", "6", "5", "4", "3", "2"]
        var total = 0
        for i in 0..<17 {
            guard let d = chars[i].wholeNumberValue else { return false }
            total += d * weights[i]
        }
        return chars[17] == checkChars[total % 11]
    }

    private static func regexRanges(_ regex: NSRegularExpression, in text: String, group: Int = 0) -> [Range<String.Index>] {
        let ns = text as NSString
        return regex.matches(in: text, range: NSRange(location: 0, length: ns.length)).compactMap { match in
            guard group < match.numberOfRanges else { return nil }
            let nr = match.range(at: group)
            guard nr.location != NSNotFound else { return nil }
            return Range(nr, in: text)
        }
    }
}

/// On-demand Apple Vision text recognizer feeding `SensitiveTextScanner`.
/// Invoked only when the user clicks "Scan Secrets" or an agent calls `gtmux screenshot redact-scan`.
public enum SensitiveTextVisionScanner {
    public static func scan(image: CGImage) async throws -> [RedactionSuggestion] {
        try await Task.detached(priority: .userInitiated) {
            try Self.scanSync(image: image)
        }.value
    }

    public static func scanSync(image: CGImage) throws -> [RedactionSuggestion] {
        let request = VNRecognizeTextRequest()
        request.recognitionLevel = .accurate
        request.recognitionLanguages = ["zh-Hans", "en-US"]
        request.usesLanguageCorrection = false
        let handler = VNImageRequestHandler(cgImage: image, options: [:])
        try handler.perform([request])
        let observations = request.results ?? []
        let imgW = CGFloat(image.width), imgH = CGFloat(image.height)
        let imgRect = CGRect(x: 0, y: 0, width: imgW, height: imgH)

        var suggestions: [RedactionSuggestion] = []
        for obs in observations {
            guard let candidate = obs.topCandidates(1).first else { continue }
            let text = candidate.string
            let found = SensitiveTextScanner.matches(in: text)
            for match in found {
                guard let box = try? candidate.boundingBox(for: match.range) else { continue }
                let norm = box.boundingBox
                // Vision coordinates are normalized bottom-left; convert to top-left image pixels.
                let pxRect = CGRect(
                    x: norm.minX * imgW,
                    y: (1.0 - norm.maxY) * imgH,
                    width: norm.width * imgW,
                    height: norm.height * imgH
                )
                let pad = max(2, pxRect.height * 0.14)
                let padded = pxRect.insetBy(dx: -pad, dy: -pad).integral.intersection(imgRect)
                guard !padded.isNull, padded.width >= 2, padded.height >= 2 else { continue }
                suggestions.append(RedactionSuggestion(kind: match.kind, rectImagePx: padded))
            }
        }
        return suggestions
    }
}

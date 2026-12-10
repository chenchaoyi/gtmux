import CoreGraphics
import Foundation

/// Clean-room vertical downward scrolling image stitcher.
///
/// Key engineering invariants:
/// - Excludes left/right margins from row correlation so appearing/fading overlay scrollbars
///   never corrupt offset estimation.
/// - Detects sticky top headers and bottom footers (rows that stay unchanged across scroll
///   frames while the interior moves), keeping the sticky header once at the top and the
///   sticky footer once at the bottom.
/// - Ignores identical duplicate frames and elastic upward bounce (overscroll).
/// - Enforces hard height and byte budgets so stitched output remains safe for editors and agents.
public final class ScrollStitcher {
    public static let defaultMaxHeight = 18_000
    public static let hardMaxHeight = 24_000
    public static let defaultMaxBytes = 64 << 20

    public enum Step: Equatable, Sendable {
        case started
        case unchanged
        case scrolled(offset: Int)
        case lost
        case full
    }

    public struct State: Equatable, Sendable {
        public let width: Int
        public let stitchedHeight: Int
        public let framesAccepted: Int
        public let stickyHeaderRows: Int
        public let stickyFooterRows: Int
        public let isFull: Bool
    }

    public let maxHeight: Int
    public let maxBytes: Int

    private var frameWidth: Int = 0
    private var frameHeight: Int = 0
    private var rows: [[UInt8]] = [] // RGBA bytes per row (width * 4)
    private var stickyHeaderCount: Int = 0
    private var stickyFooterCount: Int = 0
    private var stickyFooterRows: [[UInt8]] = []
    private var tentativeFooterRows: [[UInt8]] = []
    private var stickyFooterStreak: Int = 0
    private var previousFrame: FrameData?
    private var framesAccepted: Int = 0
    private var full: Bool = false

    private struct FrameData {
        let width: Int
        let height: Int
        let bytesPerRow: Int
        let pixels: [UInt8] // RGBA8888
        let rowHashes: [UInt64]
    }

    public init(maxHeight: Int = ScrollStitcher.defaultMaxHeight, maxBytes: Int = ScrollStitcher.defaultMaxBytes) {
        self.maxHeight = min(max(64, maxHeight), Self.hardMaxHeight)
        self.maxBytes = max(1 << 20, maxBytes)
    }

    public var state: State {
        State(
            width: frameWidth,
            stitchedHeight: currentHeight,
            framesAccepted: framesAccepted,
            stickyHeaderRows: stickyHeaderCount,
            stickyFooterRows: stickyFooterCount,
            isFull: full
        )
    }

    public var currentHeight: Int {
        rows.count + tentativeFooterRows.count + stickyFooterRows.count
    }

    /// Adds a newly captured frame and returns what happened.
    @discardableResult
    public func append(_ image: CGImage) -> Step {
        if full { return .full }
        guard let frame = Self.extractFrame(image) else { return .lost }
        guard let prev = previousFrame else {
            frameWidth = frame.width
            frameHeight = frame.height
            rows = (0..<frame.height).map { Self.rowSlice(frame, y: $0) }
            previousFrame = frame
            framesAccepted = 1
            if currentHeight >= maxHeight { full = true }
            return .started
        }
        guard frame.width == prev.width, frame.height == prev.height else {
            return .lost
        }

        // Fast check: identical frame (ignoring scrollbar edges).
        if Self.framesEqualIgnoringEdges(prev, frame) {
            return .unchanged
        }

        // Detect static sticky chrome at top and bottom between consecutive frames.
        let topStatic = Self.matchingPrefixRows(prev, frame)
        let rawBottomStatic = Self.matchingSuffixRows(prev, frame, excludingTop: topStatic)

        // Clamp sticky bands so a substantial interior remains for correlation.
        let maxTop = min(topStatic, frame.height / 3)
        let clampedBottom = min(rawBottomStatic, frame.height / 3)
        // Ignore uniform-color bottom margins that match the adjacent scrolling content's background.
        let maxBottom = (clampedBottom > 0 && Self.isUniformColorMargin(frame, startY: frame.height - clampedBottom, endY: frame.height, contentTop: maxTop))
            ? 0
            : clampedBottom
        let contentTop = maxTop
        let contentBottom = frame.height - maxBottom
        let contentHeight = contentBottom - contentTop
        guard contentHeight >= 16 else {
            return .unchanged
        }

        // Search for downward scroll offset dy in [1 ... contentHeight - 8].
        // A downward scroll moves content UP on screen: prev[y] == curr[y - dy] for y in [contentTop + dy ..< prevContentBottom].
        let priorFooterCount = !stickyFooterRows.isEmpty ? stickyFooterCount : tentativeFooterRows.count
        var effectivePrevBottom = contentBottom
        var matchedDY = Self.findDownwardOffset(
            prev: prev,
            curr: frame,
            contentTop: contentTop,
            contentBottom: contentBottom,
            prevContentBottom: contentBottom
        )
        var footerUnmounted = false
        if matchedDY == nil && priorFooterCount > maxBottom {
            let trimmedPrevBottom = frame.height - priorFooterCount
            if trimmedPrevBottom - contentTop >= 16,
               let retryDY = Self.findDownwardOffset(
                   prev: prev,
                   curr: frame,
                   contentTop: contentTop,
                   contentBottom: contentBottom,
                   prevContentBottom: trimmedPrevBottom
               ) {
                matchedDY = retryDY
                effectivePrevBottom = trimmedPrevBottom
                footerUnmounted = true
            }
        }
        guard let dy = matchedDY else {
            return .lost
        }
        guard dy > 0 else {
            return .unchanged
        }

        // Require bottom static rows to persist across >= 2 scrolled frames before locking as a sticky footer,
        // and keep stickyFooterCount/stickyFooterRows strictly consistent whenever maxBottom shrinks.
        if maxBottom > 0 {
            if !stickyFooterRows.isEmpty {
                let keep = min(maxBottom, stickyFooterCount)
                stickyFooterRows = ((frame.height - keep)..<frame.height).map { Self.rowSlice(frame, y: $0) }
                stickyFooterCount = keep
            } else if stickyFooterStreak == 0 {
                // First scrolled frame with a static bottom band: hold it tentatively without promoting yet.
                let trim = min(maxBottom, max(0, rows.count - contentTop))
                if trim > 0 {
                    tentativeFooterRows = ((frame.height - trim)..<frame.height).map { Self.rowSlice(frame, y: $0) }
                    rows.removeLast(trim)
                    stickyFooterStreak = 1
                }
            } else {
                // Second+ consecutive scrolled frame with static bottom chrome: promote common suffix to sticky footer.
                let keep = min(maxBottom, tentativeFooterRows.count)
                let excess = tentativeFooterRows.count - keep
                if excess > 0 && !footerUnmounted {
                    rows.append(contentsOf: tentativeFooterRows.prefix(excess))
                }
                tentativeFooterRows.removeAll(keepingCapacity: false)
                if keep > 0 {
                    stickyFooterRows = ((frame.height - keep)..<frame.height).map { Self.rowSlice(frame, y: $0) }
                    stickyFooterCount = keep
                    stickyFooterStreak += 1
                } else {
                    stickyFooterStreak = 0
                }
            }
        } else {
            if !tentativeFooterRows.isEmpty {
                if !footerUnmounted {
                    rows.append(contentsOf: tentativeFooterRows)
                }
                tentativeFooterRows.removeAll(keepingCapacity: false)
            }
            stickyFooterStreak = 0
            if !stickyFooterRows.isEmpty {
                stickyFooterRows.removeAll(keepingCapacity: false)
                stickyFooterCount = 0
            }
        }
        if maxTop > stickyHeaderCount {
            stickyHeaderCount = maxTop
        }

        // Append only the newly revealed content rows at the bottom of the moving viewport:
        // rows [effectivePrevBottom - dy ..< contentBottom].
        let appendStart = max(contentTop, effectivePrevBottom - dy)
        let appendCount = contentBottom - appendStart
        guard appendCount > 0 else { return .unchanged }

        let remainingHeight = maxHeight - currentHeight
        let bytesPerRow = frame.width * 4
        let remainingByBytes = max(0, (maxBytes / max(1, bytesPerRow)) - currentHeight)
        let allowed = min(appendCount, remainingHeight, remainingByBytes)
        if allowed <= 0 {
            full = true
            return .full
        }

        for y in appendStart..<(appendStart + allowed) {
            rows.append(Self.rowSlice(frame, y: y))
        }
        previousFrame = frame
        framesAccepted += 1
        if allowed < appendCount || currentHeight >= maxHeight || (currentHeight * bytesPerRow) >= maxBytes {
            full = true
            return .full
        }
        return .scrolled(offset: allowed)
    }

    /// Renders the accumulated stitched rows into a single sRGB `CGImage`.
    public func compose() -> CGImage? {
        let totalRows = rows.count + tentativeFooterRows.count + stickyFooterRows.count
        guard frameWidth > 0, totalRows > 0 else { return nil }
        let bytesPerRow = frameWidth * 4
        var buffer = Data(capacity: totalRows * bytesPerRow)
        for row in rows {
            buffer.append(contentsOf: row)
        }
        for row in tentativeFooterRows {
            buffer.append(contentsOf: row)
        }
        for row in stickyFooterRows {
            buffer.append(contentsOf: row)
        }
        guard let provider = CGDataProvider(data: buffer as CFData),
              let space = CGColorSpace(name: CGColorSpace.sRGB) else { return nil }
        return CGImage(
            width: frameWidth,
            height: totalRows,
            bitsPerComponent: 8,
            bitsPerPixel: 32,
            bytesPerRow: bytesPerRow,
            space: space,
            bitmapInfo: CGBitmapInfo(rawValue: CGImageAlphaInfo.premultipliedLast.rawValue),
            provider: provider,
            decode: nil,
            shouldInterpolate: false,
            intent: .defaultIntent
        )
    }

    // MARK: - Frame analysis (scrollbar-margin immune)

    private static func interiorRange(width: Int) -> Range<Int> {
        let margin = min(48, max(16, Int((Double(width) * 0.06).rounded())))
        if width <= margin * 2 + 8 {
            return 0..<width
        }
        return margin..<(width - margin)
    }

    private static func extractFrame(_ image: CGImage) -> FrameData? {
        let w = image.width, h = image.height
        guard w >= 8, h >= 16, let space = CGColorSpace(name: CGColorSpace.sRGB) else { return nil }
        let bytesPerRow = w * 4
        var pixels = [UInt8](repeating: 0, count: h * bytesPerRow)
        let ok = pixels.withUnsafeMutableBytes { raw -> Bool in
            guard let base = raw.baseAddress,
                  let ctx = CGContext(data: base, width: w, height: h, bitsPerComponent: 8, bytesPerRow: bytesPerRow,
                                      space: space, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue) else { return false }
            ctx.draw(image, in: CGRect(x: 0, y: 0, width: w, height: h))
            return true
        }
        guard ok else { return nil }
        let range = interiorRange(width: w)
        let step = max(1, (range.upperBound - range.lowerBound) / 64)
        var hashes = [UInt64](repeating: 0, count: h)
        for y in 0..<h {
            var hash: UInt64 = 14695981039346656037
            let rowBase = y * bytesPerRow
            var x = range.lowerBound
            while x < range.upperBound {
                let idx = rowBase + x * 4
                // Quantize slightly (top 5 bits) so minor subpixel dithering stays stable.
                let r = UInt64(pixels[idx] & 0xF8)
                let g = UInt64(pixels[idx + 1] & 0xF8)
                let b = UInt64(pixels[idx + 2] & 0xF8)
                let packed = (r << 16) | (g << 8) | b
                hash ^= packed
                hash &*= 1099511628211
                x += step
            }
            hashes[y] = hash
        }
        return FrameData(width: w, height: h, bytesPerRow: bytesPerRow, pixels: pixels, rowHashes: hashes)
    }

    private static func rowSlice(_ frame: FrameData, y: Int) -> [UInt8] {
        let start = y * frame.bytesPerRow
        return Array(frame.pixels[start..<(start + frame.bytesPerRow)])
    }

    private static func rowsSimilar(_ a: FrameData, ya: Int, _ b: FrameData, yb: Int, tolerance: Int = 8) -> Bool {
        if a.rowHashes[ya] == b.rowHashes[yb] { return true }
        let range = interiorRange(width: a.width)
        let step = max(1, (range.upperBound - range.lowerBound) / 48)
        let baseA = ya * a.bytesPerRow
        let baseB = yb * b.bytesPerRow
        var diffSum = 0
        var samples = 0
        var x = range.lowerBound
        while x < range.upperBound {
            let ia = baseA + x * 4
            let ib = baseB + x * 4
            diffSum += abs(Int(a.pixels[ia]) - Int(b.pixels[ib]))
            diffSum += abs(Int(a.pixels[ia + 1]) - Int(b.pixels[ib + 1]))
            diffSum += abs(Int(a.pixels[ia + 2]) - Int(b.pixels[ib + 2]))
            samples += 3
            x += step
        }
        guard samples > 0 else { return true }
        return (diffSum / samples) <= tolerance
    }

    private static func framesEqualIgnoringEdges(_ a: FrameData, _ b: FrameData) -> Bool {
        let step = max(1, a.height / 64)
        var y = 0
        while y < a.height {
            if !rowsSimilar(a, ya: y, b, yb: y, tolerance: 3) { return false }
            y += step
        }
        // Check last row too.
        return rowsSimilar(a, ya: a.height - 1, b, yb: b.height - 1, tolerance: 3)
    }

    private static func matchingPrefixRows(_ a: FrameData, _ b: FrameData) -> Int {
        var count = 0
        let limit = min(a.height, b.height)
        while count < limit && rowsSimilar(a, ya: count, b, yb: count, tolerance: 3) {
            count += 1
        }
        // Only treat as a real sticky bar if at least 4 rows match at the very top.
        return count >= 4 ? count : 0
    }

    private static func matchingSuffixRows(_ a: FrameData, _ b: FrameData, excludingTop top: Int) -> Int {
        var count = 0
        let limit = min(a.height, b.height) - top
        while count < limit && rowsSimilar(a, ya: a.height - 1 - count, b, yb: b.height - 1 - count, tolerance: 3) {
            count += 1
        }
        return count >= 4 ? count : 0
    }

    /// Returns true when every row in `[startY..<endY]` is a single uniform color AND that color
    /// matches the background of the scrolling content directly above it (e.g. blank white/dark page margin).
    private static func isUniformColorMargin(_ frame: FrameData, startY: Int, endY: Int, contentTop: Int) -> Bool {
        guard startY < endY, startY >= 0, endY <= frame.height else { return false }
        let range = interiorRange(width: frame.width)
        let xStep = max(1, (range.upperBound - range.lowerBound) / 32)
        let refIdx = startY * frame.bytesPerRow + range.lowerBound * 4
        let refR = Int(frame.pixels[refIdx])
        let refG = Int(frame.pixels[refIdx + 1])
        let refB = Int(frame.pixels[refIdx + 2])
        let yStep = max(1, (endY - startY) / 16)
        var y = startY
        while y < endY {
            let base = y * frame.bytesPerRow
            var x = range.lowerBound
            while x < range.upperBound {
                let idx = base + x * 4
                if abs(Int(frame.pixels[idx]) - refR) > 6 ||
                    abs(Int(frame.pixels[idx + 1]) - refG) > 6 ||
                    abs(Int(frame.pixels[idx + 2]) - refB) > 6 {
                    return false
                }
                x += xStep
            }
            y += yStep
        }
        let probeStart = max(contentTop, startY - 16)
        guard probeStart < startY else { return true }
        var matching = 0
        var total = 0
        for py in probeStart..<startY {
            let base = py * frame.bytesPerRow
            var x = range.lowerBound
            while x < range.upperBound {
                let idx = base + x * 4
                total += 1
                if abs(Int(frame.pixels[idx]) - refR) <= 8 &&
                    abs(Int(frame.pixels[idx + 1]) - refG) <= 8 &&
                    abs(Int(frame.pixels[idx + 2]) - refB) <= 8 {
                    matching += 1
                }
                x += xStep
            }
        }
        return total > 0 && Double(matching) / Double(total) >= 0.25
    }

    /// Finds the downward scroll offset `dy > 0` where `curr[contentTop ..< prevContentBottom - dy]`
    /// aligns with `prev[contentTop + dy ..< prevContentBottom]`.
    private static func findDownwardOffset(
        prev: FrameData,
        curr: FrameData,
        contentTop: Int,
        contentBottom: Int,
        prevContentBottom: Int
    ) -> Int? {
        let effectiveHeight = min(contentBottom, prevContentBottom) - contentTop
        let minOverlap = max(12, min(48, effectiveHeight / 4))
        let maxShift = effectiveHeight - minOverlap
        guard maxShift >= 1 else { return nil }

        // Build hash index of previous content rows to propose candidate shifts rapidly.
        var prevByHash: [UInt64: [Int]] = [:]
        prevByHash.reserveCapacity(max(1, prevContentBottom - contentTop))
        for y in contentTop..<prevContentBottom {
            let h = prev.rowHashes[y]
            if prevByHash[h]?.count ?? 0 < 8 {
                prevByHash[h, default: []].append(y)
            }
        }

        // Vote on shifts using informative (non-flat) probe rows in `curr`.
        var votes: [Int: Int] = [:]
        let probeStep = max(1, effectiveHeight / 40)
        var yCurr = contentTop
        while yCurr < min(contentBottom, prevContentBottom) - minOverlap {
            let h = curr.rowHashes[yCurr]
            if let matches = prevByHash[h], matches.count <= 4 {
                for yPrev in matches {
                    let dy = yPrev - yCurr
                    if dy >= 1 && dy <= maxShift {
                        votes[dy, default: 0] += 1
                    }
                }
            }
            yCurr += probeStep
        }

        var candidates = votes.sorted { a, b in
            a.value != b.value ? a.value > b.value : a.key < b.key
        }.prefix(12).map(\.key)

        // Fallback: if the page has repetitive rows or subtle antialiasing differences, sweep coarse steps.
        if candidates.isEmpty {
            let coarseStep = max(1, maxShift / 80)
            var dy = 1
            while dy <= maxShift {
                candidates.append(dy)
                dy += coarseStep
            }
        }

        var bestDY: Int?
        var bestError = Double.greatestFiniteMagnitude
        for dy in candidates {
            let overlap = min(prevContentBottom - dy, contentBottom) - contentTop
            guard overlap >= minOverlap else { continue }
            let err = meanRowError(prev: prev, curr: curr, prevStart: contentTop + dy, currStart: contentTop, overlap: overlap)
            if err < bestError {
                bestError = err
                bestDY = dy
            }
        }

        // Local refinement around the best coarse candidate.
        if let center = bestDY, bestError > 1.0 {
            let lo = max(1, center - 4)
            let hi = min(maxShift, center + 4)
            for dy in lo...hi where dy != center {
                let overlap = min(prevContentBottom - dy, contentBottom) - contentTop
                guard overlap >= minOverlap else { continue }
                let err = meanRowError(prev: prev, curr: curr, prevStart: contentTop + dy, currStart: contentTop, overlap: overlap)
                if err < bestError {
                    bestError = err
                    bestDY = dy
                }
            }
        }

        // Accept match only when interior pixels genuinely align.
        guard let matched = bestDY, bestError <= 10.0 else { return nil }
        return matched
    }

    private static func meanRowError(prev: FrameData, curr: FrameData, prevStart: Int, currStart: Int, overlap: Int) -> Double {
        let range = interiorRange(width: prev.width)
        let xStep = max(1, (range.upperBound - range.lowerBound) / 36)
        let yStep = max(1, overlap / 28)
        var diffSum = 0
        var samples = 0
        var offset = 0
        while offset < overlap {
            let baseP = (prevStart + offset) * prev.bytesPerRow
            let baseC = (currStart + offset) * curr.bytesPerRow
            var x = range.lowerBound
            while x < range.upperBound {
                let ip = baseP + x * 4
                let ic = baseC + x * 4
                diffSum += abs(Int(prev.pixels[ip]) - Int(curr.pixels[ic]))
                diffSum += abs(Int(prev.pixels[ip + 1]) - Int(curr.pixels[ic + 1]))
                diffSum += abs(Int(prev.pixels[ip + 2]) - Int(curr.pixels[ic + 2]))
                samples += 3
                x += xStep
            }
            offset += yStep
        }
        guard samples > 0 else { return Double.greatestFiniteMagnitude }
        return Double(diffSum) / Double(samples)
    }
}

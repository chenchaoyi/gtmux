import CoreGraphics
import Foundation

/// Clean-room vertical downward scrolling image stitcher.
///
/// Key engineering invariants:
/// - Restricts offset correlation and sticky-bar detection to the actively scrolling horizontal
///   band so fixed left/right sidebars (e.g. vertical browser tabs, inspectors) and wide uniform
///   margins never pollute offset estimation or produce doubled/sliced text.
/// - Excludes left/right scrollbar margins and holds back a bottom seam tail guard so macOS
///   rounded window corners never repeat as periodic black edge notches between frames, while
///   preserving a single clean bottom cap at compose time.
/// - Detects sticky top headers and bottom footers (rows that stay unchanged across scroll
///   frames while the interior moves), keeping the sticky header once at the top and the
///   sticky footer once at the bottom.
/// - Extends detected fixed left/right sidebars cleanly in appended rows using their backdrop
///   color instead of repeating sidebar tabs or bottom buttons.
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
    private var rows: [[UInt8]] = [] // Committed clean RGBA rows above the bottom seam guard
    private var tailRows: [[UInt8]] = [] // Bottom moving rows of previousFrame held back above footer
    private var prevMovingBottom: Int = 0
    private var stickyHeaderCount: Int = 0
    private var stickyFooterCount: Int = 0
    private var stickyFooterRows: [[UInt8]] = []
    private var tentativeFooterRows: [[UInt8]] = []
    private var stickyFooterStreak: Int = 0
    private var activeLeftSidebar: StaticSidebar?
    private var activeRightSidebar: StaticSidebar?
    private var previousFrame: FrameData?
    private var framesAccepted: Int = 0
    private var full: Bool = false

    private struct FrameData {
        let width: Int
        let height: Int
        let bytesPerRow: Int
        let pixels: [UInt8] // RGBA8888
    }

    private struct StaticSidebar {
        let width: Int
        let bgR: UInt8
        let bgG: UInt8
        let bgB: UInt8
    }

    private struct AlignmentMetrics {
        let overallError: Double
        let texturedError: Double?
        let texturedSamples: Int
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
        rows.count + tailRows.count + tentativeFooterRows.count + stickyFooterRows.count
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
            tailRows = []
            prevMovingBottom = frame.height
            previousFrame = frame
            framesAccepted = 1
            if currentHeight >= maxHeight { full = true }
            return .started
        }
        guard frame.width == prev.width, frame.height == prev.height else {
            return .lost
        }

        let baseRange = Self.interiorRange(width: frame.width)

        // Fast check: identical frame (ignoring scrollbar edges).
        if Self.framesEqual(prev, frame, xRange: baseRange) {
            return .unchanged
        }

        // Isolate the actively scrolling horizontal band so fixed sidebars and wide blank margins
        // cannot corrupt row hashes, sticky header/footer detection, or offset error scoring.
        guard let matchX = Self.detectActiveHorizontalSpan(prev, frame, within: baseRange) else {
            return .unchanged
        }

        // Detect static sticky chrome at top and bottom strictly within the moving horizontal band.
        let topStatic = Self.matchingPrefixRows(prev, frame, xRange: matchX)
        let rawBottomStatic = Self.matchingSuffixRows(prev, frame, excludingTop: topStatic, xRange: matchX)

        // Clamp sticky bands so a substantial interior remains for correlation.
        let maxTop = min(topStatic, frame.height / 3)
        let clampedBottom = min(rawBottomStatic, frame.height / 3)
        // Ignore uniform-color bottom margins that match the adjacent scrolling content's background.
        let maxBottom = (clampedBottom > 0 && Self.isUniformColorMargin(frame, startY: frame.height - clampedBottom, endY: frame.height, contentTop: maxTop, xRange: matchX))
            ? 0
            : clampedBottom
        let contentTop = maxTop
        var contentBottom = frame.height - maxBottom
        var contentHeight = contentBottom - contentTop
        guard contentHeight >= 16 else {
            return .unchanged
        }

        // Search for downward scroll offset dy in [1 ... effectiveHeight - minOverlap].
        // A downward scroll moves content UP on screen: prev[y] == curr[y - dy] for y in [contentTop + dy ..< prevContentBottom].
        let priorFooterCount = !stickyFooterRows.isEmpty ? stickyFooterCount : tentativeFooterRows.count
        var effectivePrevBottom = contentBottom
        var matchedDY = Self.findDownwardOffset(
            prev: prev,
            curr: frame,
            contentTop: contentTop,
            contentBottom: contentBottom,
            prevContentBottom: contentBottom,
            xRange: matchX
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
                   prevContentBottom: trimmedPrevBottom,
                   xRange: matchX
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

        // Update persistent static left/right sidebar tracking strictly from regions outside matchX.
        updateStaticSidebars(prev: prev, curr: frame, contentTop: contentTop, contentBottom: contentBottom, matchX: matchX)

        // Require bottom static rows to persist across >= 2 scrolled frames before locking as a sticky footer,
        // and keep stickyFooterCount/stickyFooterRows strictly consistent whenever maxBottom shrinks or grows.
        if maxBottom > 0 {
            if !stickyFooterRows.isEmpty {
                let keep = min(maxBottom, stickyFooterCount)
                stickyFooterRows = ((frame.height - keep)..<frame.height).map { Self.rowSlice(frame, y: $0) }
                stickyFooterCount = keep
                if maxBottom > keep {
                    // Align contentBottom and effectivePrevBottom with the footer rows actually retained so
                    // rows above stickyFooterRows are neither duplicated nor dropped.
                    let alignedBottom = frame.height - keep
                    contentBottom = alignedBottom
                    if !footerUnmounted {
                        effectivePrevBottom = alignedBottom
                    }
                }
            } else if stickyFooterStreak == 0 {
                // First scrolled frame with a static bottom band: hold it tentatively without promoting yet.
                let movingCount = rows.count + tailRows.count
                let trim = min(maxBottom, max(0, movingCount - contentTop))
                if trim > 0 {
                    tentativeFooterRows = ((frame.height - trim)..<frame.height).map { Self.rowSlice(frame, y: $0) }
                    popMovingTail(trim)
                    prevMovingBottom = max(contentTop, prevMovingBottom - trim)
                    stickyFooterStreak = 1
                }
                if maxBottom > trim {
                    let alignedBottom = frame.height - trim
                    contentBottom = alignedBottom
                    if !footerUnmounted {
                        effectivePrevBottom = alignedBottom
                    }
                }
            } else {
                // Second+ consecutive scrolled frame with static bottom chrome: promote common suffix to sticky footer.
                let keep = min(maxBottom, tentativeFooterRows.count)
                let excess = tentativeFooterRows.count - keep
                if excess > 0 && !footerUnmounted {
                    flushTailToRows()
                    rows.append(contentsOf: tentativeFooterRows.prefix(excess))
                    prevMovingBottom = min(frame.height, prevMovingBottom + excess)
                }
                tentativeFooterRows.removeAll(keepingCapacity: false)
                if keep > 0 {
                    stickyFooterRows = ((frame.height - keep)..<frame.height).map { Self.rowSlice(frame, y: $0) }
                    stickyFooterCount = keep
                    stickyFooterStreak += 1
                } else {
                    stickyFooterStreak = 0
                }
                if maxBottom > keep {
                    // Align contentBottom and effectivePrevBottom with the footer rows actually promoted so
                    // rows above stickyFooterRows are neither duplicated nor dropped.
                    let alignedBottom = frame.height - keep
                    contentBottom = alignedBottom
                    if !footerUnmounted {
                        effectivePrevBottom = alignedBottom
                    }
                }
            }
        } else {
            if !tentativeFooterRows.isEmpty {
                if !footerUnmounted {
                    flushTailToRows()
                    rows.append(contentsOf: tentativeFooterRows)
                    prevMovingBottom = min(frame.height, prevMovingBottom + tentativeFooterRows.count)
                }
                tentativeFooterRows.removeAll(keepingCapacity: false)
            }
            stickyFooterStreak = 0
            if !stickyFooterRows.isEmpty {
                stickyFooterRows.removeAll(keepingCapacity: false)
                stickyFooterCount = 0
            }
        }
        contentHeight = contentBottom - contentTop
        if maxTop > stickyHeaderCount {
            stickyHeaderCount = maxTop
        }

        // Compute the net newly revealed rows and enforce height/byte budgets.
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

        // Determine a safe bottom seam guard so rounded window corners never enter committed interior rows.
        let detectedCorners = Self.detectBottomCornerRows(prev: prev, curr: frame, contentTop: contentTop, contentBottom: contentBottom)
        let baseGuard = min(48, max(0, contentHeight / 6))
        let desiredGuard = min(max(baseGuard, detectedCorners > 0 ? detectedCorners + 4 : 0), max(0, contentHeight / 4))

        let currEnd = appendStart + allowed
        let hitCap = allowed < appendCount

        // Commit newly revealed moving rows above the bottom corner guard and refresh tailRows.
        commitMovingRows(
            from: frame,
            dy: dy,
            contentTop: contentTop,
            contentBottom: contentBottom,
            effectivePrevBottom: effectivePrevBottom,
            appendStart: appendStart,
            currEnd: currEnd,
            allowed: allowed,
            desiredGuard: hitCap ? 0 : desiredGuard
        )

        prevMovingBottom = currEnd
        previousFrame = frame
        framesAccepted += 1
        if hitCap || currentHeight >= maxHeight || (currentHeight * bytesPerRow) >= maxBytes {
            full = true
            return .full
        }
        return .scrolled(offset: allowed)
    }

    /// Renders the accumulated stitched rows into a single sRGB `CGImage`.
    public func compose() -> CGImage? {
        let totalRows = rows.count + tailRows.count + tentativeFooterRows.count + stickyFooterRows.count
        guard frameWidth > 0, totalRows > 0 else { return nil }
        let bytesPerRow = frameWidth * 4
        var buffer = Data(capacity: totalRows * bytesPerRow)
        for row in rows {
            buffer.append(contentsOf: row)
        }
        for row in tailRows {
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

    // MARK: - Tail-guard seam & sidebar compositing

    private func popMovingTail(_ count: Int) {
        var remaining = count
        if remaining > 0 && !tailRows.isEmpty {
            let fromTail = min(remaining, tailRows.count)
            tailRows.removeLast(fromTail)
            remaining -= fromTail
        }
        if remaining > 0 && !rows.isEmpty {
            let fromRows = min(remaining, rows.count)
            rows.removeLast(fromRows)
        }
    }

    private func flushTailToRows() {
        guard !tailRows.isEmpty else { return }
        rows.append(contentsOf: tailRows)
        tailRows.removeAll(keepingCapacity: false)
    }

    private func commitMovingRows(
        from frame: FrameData,
        dy: Int,
        contentTop: Int,
        contentBottom: Int,
        effectivePrevBottom: Int,
        appendStart: Int,
        currEnd: Int,
        allowed: Int,
        desiredGuard: Int
    ) {
        // When a sticky footer shrank without triggering footerUnmounted, prevMovingBottom may lag
        // effectivePrevBottom; flush the already-clean tailRows and append directly from safeAppendStart
        // so rows already committed up to prevMovingBottom are never duplicated.
        if prevMovingBottom != effectivePrevBottom {
            flushTailToRows()
            let safeAppendStart = min(currEnd, max(appendStart, prevMovingBottom - dy))
            let netCount = currEnd - safeAppendStart
            let nextGuard = min(desiredGuard, max(0, netCount - 1))
            let commitEnd = currEnd - nextGuard
            for y in safeAppendStart..<commitEnd {
                rows.append(preparedRow(frame, y: y, applySidebarBackdrop: true, preserveBottomCorner: false))
            }
            if nextGuard > 0 {
                tailRows = (commitEnd..<currEnd).map {
                    preparedRow(frame, y: $0, applySidebarBackdrop: true, preserveBottomCorner: true)
                }
            }
            return
        }

        // On the first scroll after Frame 0, retract Frame 0's bottom guard rows out of `rows` into `tailRows`
        // so Frame 0's bottom rounded corners are replaced cleanly by scrolled-up interior pixels from `frame`.
        if tailRows.isEmpty && desiredGuard > 0 && rows.count > contentTop {
            let maxRetractByOverlap = max(0, effectivePrevBottom - contentTop - dy)
            let retract = min(desiredGuard, rows.count - contentTop, maxRetractByOverlap)
            if retract > 0 {
                tailRows = Array(rows.suffix(retract))
                rows.removeLast(retract)
            }
        }

        let prevTail = tailRows.count
        let prevSeamY = effectivePrevBottom - prevTail
        let currStart = prevSeamY - dy
        let targetTotal = rows.count + prevTail + allowed
        let nextGuard = (currEnd == contentBottom) ? min(desiredGuard, max(0, contentBottom - contentTop - 1)) : 0

        var newSlice: [[UInt8]] = []
        newSlice.reserveCapacity(prevTail + allowed)

        if currStart >= contentTop {
            for y in currStart..<currEnd {
                let isTail = y >= (currEnd - nextGuard)
                // Only apply static sidebar backdrop to rows extending past Frame 0's original body.
                let stitchedY = rows.count + newSlice.count
                let beyondFirstFrame = stitchedY >= (contentBottom - max(0, desiredGuard))
                newSlice.append(preparedRow(frame, y: y, applySidebarBackdrop: beyondFirstFrame, preserveBottomCorner: isTail))
            }
        } else {
            // Huge scroll jump where part of tailRows scrolled past contentTop: preserve those top
            // rows from tailRows (above any bottom corner) and take the rest from `frame`.
            let gap = min(prevTail, contentTop - currStart)
            if gap > 0 {
                newSlice.append(contentsOf: tailRows.prefix(gap))
            }
            for y in contentTop..<currEnd {
                let isTail = y >= (currEnd - nextGuard)
                let stitchedY = rows.count + newSlice.count
                let beyondFirstFrame = stitchedY >= (contentBottom - max(0, desiredGuard))
                newSlice.append(preparedRow(frame, y: y, applySidebarBackdrop: beyondFirstFrame, preserveBottomCorner: isTail))
            }
        }

        // Keep exact row count invariant (`rows.count + tailRows.count == targetTotal`).
        let needed = max(0, targetTotal - rows.count)
        if newSlice.count > needed {
            newSlice = Array(newSlice.suffix(needed))
        }
        let actualTail = min(nextGuard, newSlice.count)
        let commitCount = newSlice.count - actualTail
        if commitCount > 0 {
            rows.append(contentsOf: newSlice.prefix(commitCount))
        }
        tailRows = actualTail > 0 ? Array(newSlice.suffix(actualTail)) : []
    }

    private func preparedRow(_ frame: FrameData, y: Int, applySidebarBackdrop: Bool, preserveBottomCorner: Bool) -> [UInt8] {
        var slice = Self.rowSlice(frame, y: y)
        guard applySidebarBackdrop else { return slice }
        if let left = activeLeftSidebar, left.width >= 4 {
            let startX = preserveBottomCorner ? Self.bottomCornerWidth(slice, width: frame.width, fromLeft: true, maxWidth: min(40, left.width - 2)) : 1
            let endX = max(startX, left.width - 1)
            for x in startX..<endX {
                let idx = x * 4
                slice[idx] = left.bgR
                slice[idx + 1] = left.bgG
                slice[idx + 2] = left.bgB
                slice[idx + 3] = 255
            }
        }
        if let right = activeRightSidebar, right.width >= 4 {
            let startX = frame.width - right.width + 1
            let corner = preserveBottomCorner ? Self.bottomCornerWidth(slice, width: frame.width, fromLeft: false, maxWidth: min(40, right.width - 2)) : 1
            let endX = max(startX, frame.width - corner)
            for x in startX..<endX {
                let idx = x * 4
                slice[idx] = right.bgR
                slice[idx + 1] = right.bgG
                slice[idx + 2] = right.bgB
                slice[idx + 3] = 255
            }
        }
        return slice
    }

    private static func bottomCornerWidth(_ row: [UInt8], width: Int, fromLeft: Bool, maxWidth: Int) -> Int {
        guard maxWidth > 0 else { return 1 }
        let refX = fromLeft ? min(width - 1, maxWidth + 4) : max(0, width - 1 - maxWidth - 4)
        let refI = refX * 4
        let refR = Int(row[refI]), refG = Int(row[refI + 1]), refB = Int(row[refI + 2])
        var count = 0
        for d in 0..<maxWidth {
            let x = fromLeft ? d : (width - 1 - d)
            let i = x * 4
            let diff = abs(Int(row[i]) - refR) + abs(Int(row[i + 1]) - refG) + abs(Int(row[i + 2]) - refB)
            let isCornerCutout = row[i + 3] < 245 || (diff > 60 && Int(row[i]) + Int(row[i + 1]) + Int(row[i + 2]) < 150)
            if isCornerCutout {
                count = d + 1
            } else if d >= 2 {
                break
            }
        }
        return max(1, count)
    }

    private func updateStaticSidebars(prev: FrameData, curr: FrameData, contentTop: Int, contentBottom: Int, matchX: Range<Int>) {
        let detectedLeft = Self.detectStaticSidebar(prev: prev, curr: curr, contentTop: contentTop, contentBottom: contentBottom, matchX: matchX, isLeft: true)
        if framesAccepted == 1 {
            activeLeftSidebar = detectedLeft
        } else if let current = activeLeftSidebar {
            if let next = detectedLeft, next.width >= 48 {
                let shrunkW = min(current.width, next.width)
                activeLeftSidebar = StaticSidebar(width: shrunkW, bgR: current.bgR, bgG: current.bgG, bgB: current.bgB)
            } else {
                activeLeftSidebar = nil
            }
        }

        let detectedRight = Self.detectStaticSidebar(prev: prev, curr: curr, contentTop: contentTop, contentBottom: contentBottom, matchX: matchX, isLeft: false)
        if framesAccepted == 1 {
            activeRightSidebar = detectedRight
        } else if let current = activeRightSidebar {
            if let next = detectedRight, next.width >= 48 {
                let shrunkW = min(current.width, next.width)
                activeRightSidebar = StaticSidebar(width: shrunkW, bgR: current.bgR, bgG: current.bgG, bgB: current.bgB)
            } else {
                activeRightSidebar = nil
            }
        }
    }

    // MARK: - Frame analysis (sidebar-aware & scrollbar-margin immune)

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
        return FrameData(width: w, height: h, bytesPerRow: bytesPerRow, pixels: pixels)
    }

    private static func rowSlice(_ frame: FrameData, y: Int) -> [UInt8] {
        let start = y * frame.bytesPerRow
        return Array(frame.pixels[start..<(start + frame.bytesPerRow)])
    }

    /// Detects the horizontal bounding span of columns that actually changed between `prev` and `curr`
    /// inside `baseRange`. Excludes static left/right sidebars and wide blank page margins.
    private static func detectActiveHorizontalSpan(_ prev: FrameData, _ curr: FrameData, within baseRange: Range<Int>) -> Range<Int>? {
        let spanW = baseRange.upperBound - baseRange.lowerBound
        guard spanW >= 8 else { return baseRange }
        let stripW = max(2, min(16, spanW / 48))
        let yStep = max(1, prev.height / 96)
        let sampledRows = (prev.height + yStep - 1) / yStep
        let minChangedRows = max(2, sampledRows / 40)

        var firstActive: Int?
        var lastActive: Int?
        var anyDiff = false

        var sx = baseRange.lowerBound
        while sx < baseRange.upperBound {
            let ex = min(baseRange.upperBound, sx + stripW)
            let midX = (sx + ex - 1) / 2
            let rightX = ex - 1
            var changedRows = 0
            var y = 0
            while y < prev.height {
                let rowBase = y * prev.bytesPerRow
                var rowDiff = false
                for px in [sx, midX, rightX] {
                    let i = rowBase + px * 4
                    let d = abs(Int(prev.pixels[i]) - Int(curr.pixels[i]))
                        + abs(Int(prev.pixels[i + 1]) - Int(curr.pixels[i + 1]))
                        + abs(Int(prev.pixels[i + 2]) - Int(curr.pixels[i + 2]))
                    if d > 18 {
                        rowDiff = true
                        break
                    }
                }
                if rowDiff {
                    changedRows += 1
                    anyDiff = true
                }
                y += yStep
            }
            if changedRows >= minChangedRows {
                if firstActive == nil { firstActive = sx }
                lastActive = ex
            }
            sx = ex
        }

        guard let lo = firstActive, let hi = lastActive else {
            return anyDiff ? baseRange : nil
        }

        // Ensure a usable minimum width inside baseRange.
        if hi - lo < 16 {
            let pad = (16 - (hi - lo)) / 2 + 1
            let clampedLo = max(baseRange.lowerBound, lo - pad)
            let clampedHi = min(baseRange.upperBound, hi + pad)
            return clampedLo..<clampedHi
        }
        return lo..<hi
    }

    /// Detects a static non-uniform sidebar on the left (`0..<matchX.lowerBound`) or right
    /// (`matchX.upperBound..<width`) whose pixels did not scroll between `prev` and `curr`.
    private static func detectStaticSidebar(
        prev: FrameData,
        curr: FrameData,
        contentTop: Int,
        contentBottom: Int,
        matchX: Range<Int>,
        isLeft: Bool
    ) -> StaticSidebar? {
        let contentH = contentBottom - contentTop
        guard contentH >= 24 else { return nil }
        let limit = isLeft ? matchX.lowerBound : (prev.width - matchX.upperBound)
        guard limit >= 48, limit < prev.width / 2 else { return nil }

        let yStep = max(1, contentH / 48)
        let xStep = 2

        // 1. Walk inward from the outer edge to verify how far pixels remained static between frames.
        var staticDepth = 0
        var d = 4 // skip outer 4px window border/corner edge
        while d < limit {
            let x = isLeft ? d : (prev.width - 1 - d)
            var diffSum = 0
            var samples = 0
            var y = contentTop
            while y < contentBottom {
                let i = y * prev.bytesPerRow + x * 4
                diffSum += abs(Int(prev.pixels[i]) - Int(curr.pixels[i]))
                diffSum += abs(Int(prev.pixels[i + 1]) - Int(curr.pixels[i + 1]))
                diffSum += abs(Int(prev.pixels[i + 2]) - Int(curr.pixels[i + 2]))
                samples += 3
                y += yStep
            }
            if samples > 0 && (diffSum / samples) <= 3 {
                staticDepth = d + xStep
            } else {
                break
            }
            d += xStep
        }
        staticDepth = min(staticDepth, limit)
        guard staticDepth >= 48 else { return nil }

        // 2. Trim back any trailing vertically-uniform page margin bordering the scrolling content
        //    so a centered webpage's blank margin is never mistaken for part of the sidebar.
        let marginRefX = isLeft ? max(0, matchX.lowerBound - 2) : min(prev.width - 1, matchX.upperBound + 1)
        let refY = contentTop + contentH / 2
        let refI = refY * curr.bytesPerRow + marginRefX * 4
        let refR = Int(curr.pixels[refI]), refG = Int(curr.pixels[refI + 1]), refB = Int(curr.pixels[refI + 2])

        var trimmedDepth = staticDepth
        while trimmedDepth > 48 {
            let x = isLeft ? (trimmedDepth - 1) : (prev.width - trimmedDepth)
            var matchesMargin = true
            var y = contentTop
            while y < contentBottom {
                let i = y * curr.bytesPerRow + x * 4
                if abs(Int(curr.pixels[i]) - refR) > 6 ||
                    abs(Int(curr.pixels[i + 1]) - refG) > 6 ||
                    abs(Int(curr.pixels[i + 2]) - refB) > 6 {
                    matchesMargin = false
                    break
                }
                y += yStep
            }
            if matchesMargin {
                trimmedDepth -= 1
            } else {
                break
            }
        }
        guard trimmedDepth >= 48 else { return nil }

        // 3. Confirm the static region has non-uniform vertical chrome (e.g. tabs, icons, text)
        //    and find its dominant backdrop color via quantized 4-bit-per-channel histogram.
        let startX = isLeft ? 4 : (curr.width - trimmedDepth + 2)
        let endX = isLeft ? (trimmedDepth - 2) : (curr.width - 4)
        guard endX > startX + 8 else { return nil }
        let sampleXStep = max(1, (endX - startX) / 24)
        var bins: [Int: (count: Int, sumR: Int, sumG: Int, sumB: Int)] = [:]
        var totalSamples = 0
        var y = contentTop
        while y < contentBottom {
            let rowBase = y * curr.bytesPerRow
            var x = startX
            while x < endX {
                let i = rowBase + x * 4
                let r = Int(curr.pixels[i]), g = Int(curr.pixels[i + 1]), b = Int(curr.pixels[i + 2])
                let key = ((r >> 4) << 8) | ((g >> 4) << 4) | (b >> 4)
                var entry = bins[key] ?? (0, 0, 0, 0)
                entry.count += 1
                entry.sumR += r
                entry.sumG += g
                entry.sumB += b
                bins[key] = entry
                totalSamples += 1
                x += sampleXStep
            }
            y += yStep
        }
        guard totalSamples > 0, let mode = bins.values.max(by: { $0.count < $1.count }) else { return nil }
        let bgR = mode.sumR / mode.count
        let bgG = mode.sumG / mode.count
        let bgB = mode.sumB / mode.count

        // Require at least 2% non-backdrop foreground pixels so a solid blank margin is left untouched.
        var foregroundCount = 0
        y = contentTop
        while y < contentBottom {
            let rowBase = y * curr.bytesPerRow
            var x = startX
            while x < endX {
                let i = rowBase + x * 4
                let diff = abs(Int(curr.pixels[i]) - bgR) + abs(Int(curr.pixels[i + 1]) - bgG) + abs(Int(curr.pixels[i + 2]) - bgB)
                if diff > 36 { foregroundCount += 1 }
                x += sampleXStep
            }
            y += yStep
        }
        guard Double(foregroundCount) / Double(totalSamples) >= 0.02 else { return nil }

        return StaticSidebar(
            width: trimmedDepth,
            bgR: UInt8(clamping: bgR),
            bgG: UInt8(clamping: bgG),
            bgB: UInt8(clamping: bgB)
        )
    }

    /// Detects bottom outer-edge rows (e.g. macOS rounded window corners) whose corner pixels remain
    /// static across scrolling frames while contrasting with the adjacent interior edge.
    private static func detectBottomCornerRows(prev: FrameData, curr: FrameData, contentTop: Int, contentBottom: Int) -> Int {
        let contentH = contentBottom - contentTop
        let maxCheck = min(64, contentH / 5)
        guard maxCheck >= 4, curr.width >= 32 else { return 0 }
        let probeOffset = min(36, max(8, curr.width / 48))

        var count = 0
        for d in 0..<maxCheck {
            let y = contentBottom - 1 - d
            let rowBase = y * curr.bytesPerRow
            let leftCorner = rowBase + 1 * 4
            let leftInner = rowBase + probeOffset * 4
            let rightCorner = rowBase + (curr.width - 2) * 4
            let rightInner = rowBase + (curr.width - 1 - probeOffset) * 4

            let leftStatic = abs(Int(prev.pixels[leftCorner]) - Int(curr.pixels[leftCorner]))
                + abs(Int(prev.pixels[leftCorner + 1]) - Int(curr.pixels[leftCorner + 1]))
                + abs(Int(prev.pixels[leftCorner + 2]) - Int(curr.pixels[leftCorner + 2])) <= 12
            let rightStatic = abs(Int(prev.pixels[rightCorner]) - Int(curr.pixels[rightCorner]))
                + abs(Int(prev.pixels[rightCorner + 1]) - Int(curr.pixels[rightCorner + 1]))
                + abs(Int(prev.pixels[rightCorner + 2]) - Int(curr.pixels[rightCorner + 2])) <= 12

            let leftContrast = abs(Int(curr.pixels[leftCorner]) - Int(curr.pixels[leftInner]))
                + abs(Int(curr.pixels[leftCorner + 1]) - Int(curr.pixels[leftInner + 1]))
                + abs(Int(curr.pixels[leftCorner + 2]) - Int(curr.pixels[leftInner + 2])) > 45
            let rightContrast = abs(Int(curr.pixels[rightCorner]) - Int(curr.pixels[rightInner]))
                + abs(Int(curr.pixels[rightCorner + 1]) - Int(curr.pixels[rightInner + 1]))
                + abs(Int(curr.pixels[rightCorner + 2]) - Int(curr.pixels[rightInner + 2])) > 45

            if (leftStatic && leftContrast) || (rightStatic && rightContrast) {
                count = d + 1
            } else if d >= 4 {
                break
            }
        }
        return count
    }

    private static func rowsSimilar(_ a: FrameData, ya: Int, _ b: FrameData, yb: Int, xRange: Range<Int>, tolerance: Int = 8) -> Bool {
        let step = max(1, (xRange.upperBound - xRange.lowerBound) / 48)
        let baseA = ya * a.bytesPerRow
        let baseB = yb * b.bytesPerRow
        var diffSum = 0
        var samples = 0
        var x = xRange.lowerBound
        while x < xRange.upperBound {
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

    private static func framesEqual(_ a: FrameData, _ b: FrameData, xRange: Range<Int>) -> Bool {
        let step = max(1, a.height / 64)
        var y = 0
        while y < a.height {
            if !rowsSimilar(a, ya: y, b, yb: y, xRange: xRange, tolerance: 3) { return false }
            y += step
        }
        return rowsSimilar(a, ya: a.height - 1, b, yb: b.height - 1, xRange: xRange, tolerance: 3)
    }

    private static func matchingPrefixRows(_ a: FrameData, _ b: FrameData, xRange: Range<Int>) -> Int {
        var count = 0
        let limit = min(a.height, b.height)
        while count < limit && rowsSimilar(a, ya: count, b, yb: count, xRange: xRange, tolerance: 3) {
            count += 1
        }
        // Only treat as a real sticky bar if at least 4 rows match at the very top.
        return count >= 4 ? count : 0
    }

    private static func matchingSuffixRows(_ a: FrameData, _ b: FrameData, excludingTop top: Int, xRange: Range<Int>) -> Int {
        var count = 0
        let limit = min(a.height, b.height) - top
        while count < limit && rowsSimilar(a, ya: a.height - 1 - count, b, yb: b.height - 1 - count, xRange: xRange, tolerance: 3) {
            count += 1
        }
        return count >= 4 ? count : 0
    }

    /// Returns true when every row in `[startY..<endY]` is a single uniform color AND that color
    /// matches the background of the scrolling content directly above it (e.g. blank white/dark page margin).
    private static func isUniformColorMargin(_ frame: FrameData, startY: Int, endY: Int, contentTop: Int, xRange: Range<Int>) -> Bool {
        guard startY < endY, startY >= 0, endY <= frame.height else { return false }
        let xStep = max(1, (xRange.upperBound - xRange.lowerBound) / 32)
        let refIdx = startY * frame.bytesPerRow + xRange.lowerBound * 4
        let refR = Int(frame.pixels[refIdx])
        let refG = Int(frame.pixels[refIdx + 1])
        let refB = Int(frame.pixels[refIdx + 2])
        let yStep = max(1, (endY - startY) / 16)
        var y = startY
        while y < endY {
            let base = y * frame.bytesPerRow
            var x = xRange.lowerBound
            while x < xRange.upperBound {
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
            var x = xRange.lowerBound
            while x < xRange.upperBound {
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

    /// Computes quantized row hashes, 16-bin luminance signatures, and horizontal-texture flags strictly over `xRange`.
    private static func rowFeatures(
        for frame: FrameData,
        yStart: Int,
        yEnd: Int,
        xRange: Range<Int>
    ) -> (hashes: [UInt64], signatures: [UInt8], textured: [Bool]) {
        let count = max(0, yEnd - yStart)
        let sigBins = 16
        var hashes = [UInt64](repeating: 0, count: count)
        var signatures = [UInt8](repeating: 0, count: count * sigBins)
        var textured = [Bool](repeating: false, count: count)
        guard count > 0 else { return (hashes, signatures, textured) }

        let span = max(1, xRange.upperBound - xRange.lowerBound)
        let hashStep = max(1, span / 64)
        var sigXs = [Int](repeating: xRange.lowerBound, count: sigBins)
        for b in 0..<sigBins {
            sigXs[b] = xRange.lowerBound + (b * span) / sigBins
        }

        for rowOffset in 0..<count {
            let rowBase = (yStart + rowOffset) * frame.bytesPerRow
            var hash: UInt64 = 14695981039346656037
            var minLum = 255
            var maxLum = 0
            var x = xRange.lowerBound
            while x < xRange.upperBound {
                let idx = rowBase + x * 4
                let r = Int(frame.pixels[idx])
                let g = Int(frame.pixels[idx + 1])
                let b = Int(frame.pixels[idx + 2])
                let lum = (r * 3 + g * 6 + b) / 10
                if lum < minLum { minLum = lum }
                if lum > maxLum { maxLum = lum }
                let packed = (UInt64(r & 0xF8) << 16) | (UInt64(g & 0xF8) << 8) | UInt64(b & 0xF8)
                hash ^= packed
                hash &*= 1099511628211
                x += hashStep
            }
            hashes[rowOffset] = hash
            textured[rowOffset] = (maxLum - minLum) >= 12

            let sigBase = rowOffset * sigBins
            for b in 0..<sigBins {
                let idx = rowBase + sigXs[b] * 4
                let lum = (Int(frame.pixels[idx]) * 3 + Int(frame.pixels[idx + 1]) * 6 + Int(frame.pixels[idx + 2])) / 10
                signatures[sigBase + b] = UInt8(clamping: lum)
            }
        }
        return (hashes, signatures, textured)
    }

    /// Finds the downward scroll offset `dy > 0` where `curr[contentTop ..< prevContentBottom - dy]`
    /// aligns with `prev[contentTop + dy ..< prevContentBottom]` strictly over `xRange`.
    private static func findDownwardOffset(
        prev: FrameData,
        curr: FrameData,
        contentTop: Int,
        contentBottom: Int,
        prevContentBottom: Int,
        xRange: Range<Int>
    ) -> Int? {
        let effectiveHeight = min(contentBottom, prevContentBottom) - contentTop
        let minOverlap = max(12, min(64, effectiveHeight / 4))
        let maxShift = effectiveHeight - minOverlap
        guard maxShift >= 1 else { return nil }

        let prevFeatures = rowFeatures(for: prev, yStart: contentTop, yEnd: prevContentBottom, xRange: xRange)
        let currFeatures = rowFeatures(for: curr, yStart: contentTop, yEnd: contentBottom, xRange: xRange)

        // 1. Informative row-hash voting over xRange (exact hit when pixels translate cleanly).
        let prevTexturedCount = prevFeatures.textured.reduce(0) { $0 + ($1 ? 1 : 0) }
        let useTexturedOnly = prevTexturedCount >= 8
        var prevByHash: [UInt64: [Int]] = [:]
        prevByHash.reserveCapacity(max(1, prevContentBottom - contentTop))
        for relY in 0..<prevFeatures.hashes.count {
            if useTexturedOnly && !prevFeatures.textured[relY] { continue }
            let h = prevFeatures.hashes[relY]
            if prevByHash[h]?.count ?? 0 < 8 {
                prevByHash[h, default: []].append(relY)
            }
        }

        var votes: [Int: Int] = [:]
        let probeLimit = max(1, min(currFeatures.hashes.count, effectiveHeight - minOverlap))
        let probeStep = max(1, effectiveHeight / 64)
        var relCurr = 0
        while relCurr < probeLimit {
            if !useTexturedOnly || currFeatures.textured[relCurr] {
                let h = currFeatures.hashes[relCurr]
                if let matches = prevByHash[h], matches.count <= 4 {
                    for relPrev in matches {
                        let dy = relPrev - relCurr
                        if dy >= 1 && dy <= maxShift {
                            votes[dy, default: 0] += 1
                        }
                    }
                }
            }
            relCurr += probeStep
        }

        var candidateSet = Set<Int>()
        var candidates: [Int] = []
        for dy in votes.sorted(by: { $0.value != $1.value ? $0.value > $1.value : $0.key < $1.key }).prefix(16).map(\.key) {
            if candidateSet.insert(dy).inserted { candidates.append(dy) }
        }

        // Evaluate high-precision alignment metrics on hash-voted candidates first.
        var evaluated: [Int: AlignmentMetrics] = [:]
        evaluated.reserveCapacity(candidates.count + 48)

        func score(_ shift: Int) -> AlignmentMetrics? {
            if let cached = evaluated[shift] { return cached }
            let overlap = min(prevContentBottom - shift, contentBottom) - contentTop
            guard overlap >= minOverlap else { return nil }
            let m = alignmentMetrics(
                prev: prev,
                curr: curr,
                prevStart: contentTop + shift,
                currStart: contentTop,
                overlap: overlap,
                xRange: xRange,
                prevTextured: prevFeatures.textured,
                currTextured: currFeatures.textured,
                contentTop: contentTop
            )
            evaluated[shift] = m
            return m
        }

        var hasExactHashHit = false
        for c in candidates {
            if let m = score(c), m.overallError <= 1.2, (m.texturedError ?? 0) <= 2.0 {
                hasExactHashHit = true
                break
            }
        }

        // 2. Blind-spot-free coarse signature sweep (stride <= 4px, always followed by >= ±4 refinement)
        //    whenever hash voting did not already lock onto a near-exact pixel translation.
        let coarseStep = max(1, min(4, maxShift / 120))
        if !hasExactHashHit {
            let sigBins = 16
            var coarseScores: [(dy: Int, err: Double)] = []
            coarseScores.reserveCapacity(maxShift / coarseStep + 1)
            var dy = 1
            while dy <= maxShift {
                let overlap = min(prevContentBottom - dy, contentBottom) - contentTop
                if overlap >= minOverlap {
                    let yStep = max(1, overlap / 24)
                    var diffSum = 0
                    var samples = 0
                    var offset = 0
                    while offset < overlap {
                        let pBase = (dy + offset) * sigBins
                        let cBase = offset * sigBins
                        for b in 0..<sigBins {
                            diffSum += abs(Int(prevFeatures.signatures[pBase + b]) - Int(currFeatures.signatures[cBase + b]))
                        }
                        samples += sigBins
                        offset += yStep
                    }
                    if samples > 0 {
                        coarseScores.append((dy, Double(diffSum) / Double(samples)))
                    }
                }
                dy += coarseStep
            }
            coarseScores.sort { a, b in
                a.err != b.err ? a.err < b.err : a.dy < b.dy
            }
            var keptCoarse: [Int] = []
            for entry in coarseScores {
                if keptCoarse.allSatisfy({ abs($0 - entry.dy) > coarseStep * 2 }) {
                    keptCoarse.append(entry.dy)
                    if candidateSet.insert(entry.dy).inserted { candidates.append(entry.dy) }
                    if keptCoarse.count >= 12 { break }
                }
            }
        }

        // 3. Evaluate high-precision alignment metrics on all seed candidates.
        var scoredSeeds: [(dy: Int, metrics: AlignmentMetrics)] = []
        for c in candidates {
            if let m = score(c) {
                scoredSeeds.append((c, m))
            }
        }
        scoredSeeds.sort { a, b in
            rankMetrics(a.metrics, a.dy, betterThan: b.metrics, b.dy)
        }

        // 4. Local ±radius refinement around the top 4 distinct seeds (radius >= coarseStep and >= 4)
        //    so every single integer dy in [1...maxShift] near any candidate valley is tested.
        let radius = max(4, coarseStep)
        var refinedCenters: [Int] = []
        for seed in scoredSeeds {
            if refinedCenters.allSatisfy({ abs($0 - seed.dy) > radius }) {
                refinedCenters.append(seed.dy)
                let lo = max(1, seed.dy - radius)
                let hi = min(maxShift, seed.dy + radius)
                for candidateDY in lo...hi {
                    _ = score(candidateDY)
                }
                if refinedCenters.count >= 4 { break }
            }
        }

        guard let best = evaluated.min(by: { a, b in
            rankMetrics(a.value, a.key, betterThan: b.value, b.key)
        }) else {
            return nil
        }

        // 5. Reject white-space-diluted or non-scrolling false matches.
        let bestMetrics = best.value
        guard bestMetrics.overallError <= 8.0 else { return nil }
        if bestMetrics.texturedSamples > 0, let texErr = bestMetrics.texturedError, texErr > 12.0 {
            return nil
        }
        let zeroOverlap = min(prevContentBottom, contentBottom) - contentTop
        if zeroOverlap >= minOverlap {
            let zeroMetrics = alignmentMetrics(
                prev: prev,
                curr: curr,
                prevStart: contentTop,
                currStart: contentTop,
                overlap: zeroOverlap,
                xRange: xRange,
                prevTextured: prevFeatures.textured,
                currTextured: currFeatures.textured,
                contentTop: contentTop
            )
            if zeroMetrics.overallError > 2.0 && bestMetrics.overallError >= zeroMetrics.overallError * 0.75 {
                return nil
            }
        }
        return best.key
    }

    private static func rankMetrics(_ a: AlignmentMetrics, _ dyA: Int, betterThan b: AlignmentMetrics, _ dyB: Int) -> Bool {
        let scoreA = a.texturedError.map { a.overallError * 0.5 + $0 * 0.5 } ?? a.overallError
        let scoreB = b.texturedError.map { b.overallError * 0.5 + $0 * 0.5 } ?? b.overallError
        if abs(scoreA - scoreB) <= 0.35 && scoreA < 2.0 && scoreB < 2.0 {
            return dyA < dyB
        }
        return scoreA != scoreB ? scoreA < scoreB : dyA < dyB
    }

    private static func alignmentMetrics(
        prev: FrameData,
        curr: FrameData,
        prevStart: Int,
        currStart: Int,
        overlap: Int,
        xRange: Range<Int>,
        prevTextured: [Bool],
        currTextured: [Bool],
        contentTop: Int
    ) -> AlignmentMetrics {
        let xStep = max(1, (xRange.upperBound - xRange.lowerBound) / 64)
        let yStep = max(1, overlap / 64)
        var diffSum = 0
        var samples = 0
        var texDiffSum = 0
        var texSamples = 0

        func sampleRow(_ offset: Int) {
            let py = prevStart + offset
            let cy = currStart + offset
            let baseP = py * prev.bytesPerRow
            let baseC = cy * curr.bytesPerRow
            let relP = py - contentTop
            let relC = cy - contentTop
            let isTex = (relP >= 0 && relP < prevTextured.count && prevTextured[relP])
                || (relC >= 0 && relC < currTextured.count && currTextured[relC])
            var rowDiff = 0
            var rowSamples = 0
            var x = xRange.lowerBound
            while x < xRange.upperBound {
                let ip = baseP + x * 4
                let ic = baseC + x * 4
                rowDiff += abs(Int(prev.pixels[ip]) - Int(curr.pixels[ic]))
                rowDiff += abs(Int(prev.pixels[ip + 1]) - Int(curr.pixels[ic + 1]))
                rowDiff += abs(Int(prev.pixels[ip + 2]) - Int(curr.pixels[ic + 2]))
                rowSamples += 3
                x += xStep
            }
            diffSum += rowDiff
            samples += rowSamples
            if isTex {
                texDiffSum += rowDiff
                texSamples += rowSamples
            }
        }

        var offset = 0
        while offset < overlap {
            sampleRow(offset)
            offset += yStep
        }
        if overlap > 1 && (offset - yStep) != (overlap - 1) {
            sampleRow(overlap - 1)
        }

        guard samples > 0 else {
            return AlignmentMetrics(overallError: Double.greatestFiniteMagnitude, texturedError: nil, texturedSamples: 0)
        }
        let overall = Double(diffSum) / Double(samples)
        let textured: Double? = texSamples > 0 ? (Double(texDiffSum) / Double(texSamples)) : nil
        return AlignmentMetrics(overallError: overall, texturedError: textured, texturedSamples: texSamples)
    }
}

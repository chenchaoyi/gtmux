import AppKit
import SwiftUI

/// Neutral single-char monogram for an agent (DESIGN §6). Identity is shown by a
/// neutral label, NEVER a status color, and we never draw a third-party logo.
func agentMonogram(_ name: String) -> String {
    switch name {
    case "Claude Code": return "C"
    case "DeepSeek Harness", "dsh": return "DS"
    case "Codex":       return "Cx"
    case "Gemini":      return "G"
    case "Copilot":     return "Co"
    case "opencode":    return "oc"
    case "Kimi Code":   return "Ki"
    case "Antigravity", "agy": return "Ag"
    case "Crush":       return "Cr"
    case "Cursor":      return "Cu"
    case "Amp":         return "Am"
    default:
        let t = name.trimmingCharacters(in: .whitespaces)
        return t.isEmpty ? "·" : String(t.prefix(1)).uppercased()
    }
}

/// StatusBadge — the unified status mark (DESIGN §1): color + shape + glyph.
/// Square+double-bars = waiting, ring = working (static), check = idle, dot =
/// running. White glyph inside the status-colored shape.
struct StatusBadge: View {
    let status: Status
    var size: CGFloat = Theme.Size.badge
    @Environment(\.surfaceVisibility) private var surfaceVisibility
    // errored-idle: an amber ⚠ modifier replacing the green ✓ (the idle session
    // ended on an error). Never for non-idle states.
    var errored = false
    // background-running: an amber hourglass modifier replacing the green ✓ when
    // an idle session still owns in-flight subagents or background commands.
    var bg = false

    var body: some View {
        StatusBadgeContent(status: status, size: size, errored: errored, bg: bg, visibility: surfaceVisibility)
    }
}

private struct StatusBadgeContent: View {
    let status: Status
    let size: CGFloat
    let errored: Bool
    let bg: Bool
    /// Drives the working ring's rotation. Honours the system's Reduce Motion — a
    /// preference a glance tool has no business overriding.
    @State private var spin = false
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @ObservedObject var visibility: SurfaceVisibility

    var body: some View {
        ZStack {
            base
            glyph
        }
        .frame(width: size, height: size)
    }

    private var bgIdle: Bool { !errored && status == .idle && bg }

    @ViewBuilder private var base: some View {
        if errored || bgIdle {
            Circle().fill(Theme.Status.errored)
        } else if status == .waiting {
            RoundedRectangle(cornerRadius: size * 0.24, style: .continuous).fill(status.color)
        } else {
            Circle().fill(status.color)
        }
    }

    @ViewBuilder private var glyph: some View {
        if errored {
            Image(systemName: "exclamationmark")
                .font(.system(size: size * 0.56, weight: .bold)).foregroundStyle(.white)
        } else if bgIdle {
            Image(systemName: "hourglass")
                .font(.system(size: size * 0.50, weight: .bold)).foregroundStyle(.white)
        } else {
            switch status {
            case .waiting:
                HStack(spacing: size * 0.13) {
                    Capsule().fill(.white).frame(width: size * 0.12, height: size * 0.42)
                    Capsule().fill(.white).frame(width: size * 0.12, height: size * 0.42)
                }
            case .idle:
                Image(systemName: "checkmark")
                    .font(.system(size: size * 0.52, weight: .bold)).foregroundStyle(.white)
            case .working:
                // The ring TURNS (DESIGN §10, amended 2026-08-13). It is the one place
                // motion earns its keep: "working" is the only state that is a process
                // rather than a condition, and a still ring said so with a shape you had
                // to decode. Slow (2s) and linear, so it reads as alive rather than
                // urgent — urgency stays red, and red never moves.
                //
                // Only in surfaces the user has OPENED. The menu-bar status item stays
                // static: it is on screen all day, and motion there is ambient noise.
                // Two RINGS, not one ring with a switch: swapping the view is what ends
                // a repeatForever, and what keeps a closed panel from animating forever.
                if visibility.visible && !reduceMotion {
                    Circle().trim(from: 0.08, to: 0.92)
                        .stroke(.white, style: StrokeStyle(lineWidth: size * 0.12, lineCap: .round))
                        .frame(width: size * 0.56, height: size * 0.56)
                        .rotationEffect(.degrees(spin ? 280 : -80))
                        .animation(.linear(duration: 2).repeatForever(autoreverses: false), value: spin)
                        .onAppear { spin = true }
                        .onDisappear { spin = false }
                } else {
                    Circle().trim(from: 0.08, to: 0.92)
                        .stroke(.white, style: StrokeStyle(lineWidth: size * 0.12, lineCap: .round))
                        .frame(width: size * 0.56, height: size * 0.56)
                        .rotationEffect(.degrees(-80))
                }
            case .running:
                Circle().fill(.white).frame(width: size * 0.3, height: size * 0.3)
            }
        }
    }
}

/// AgentIcons resolves an agent's identity icon (DESIGN §6). The `icon` hint from
/// `agents --json` is either a ".app" path → that app's REAL icon (via NSWorkspace), or
/// an image-file path: for the agents gtmux ships an icon for, the CLI writes its
/// built-in PNG (assets/agent-icons, identification only, sources in SOURCES.md) to a
/// cache file and hints that path. As a no-config convenience it also looks for
/// ~/.config/gtmux/icons/<agent-key>.png. Returns nil → the neutral monogram.
enum AgentIcons {
    private static var cache: [String: NSImage] = [:]

    static func image(for agent: Agent) -> NSImage? {
        image(icon: agent.icon, name: agent.agent)
    }

    /// Maps canonical agent keys, aliases, and display names to the built-in icon slug.
    static func canonicalKey(for identifier: String) -> String {
        let normalized = identifier
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .lowercased()
            .replacingOccurrences(of: "_", with: "-")
            .replacingOccurrences(of: " ", with: "-")
        switch normalized {
        case "claude", "claude-code": return "claude"
        case "codex": return "codex"
        case "agy", "antigravity", "antigravity-cli": return "agy"
        case "dsh", "deepseek-harness", "deepseek-account", "deepseek-账户": return "dsh"
        case "kimi", "kimi-code": return "kimi"
        case "gemini": return "gemini"
        case "cursor", "cursor-agent": return "cursor"
        case "opencode": return "opencode"
        case "grok": return "grok"
        case "glm": return "glm"
        case "copilot": return "copilot"
        case "kiro", "kiro-cli": return "kiro"
        default: return normalized
        }
    }

    /// Resolve by canonical agent key + display name + optional path hint, so surfaces
    /// without live radar rows (such as Usage) still show official agent logos.
    static func image(agentKey: String, name: String = "", icon: String = "") -> NSImage? {
        let cacheKey = !icon.isEmpty ? icon : (!agentKey.isEmpty ? "key:\(canonicalKey(for: agentKey))" : "name:\(name)")
        if let hit = cache[cacheKey] { return hit }
        guard let img = resolve(icon: icon, name: name, agentKey: agentKey) else { return nil }
        cache[cacheKey] = img
        return img
    }

    /// Resolve by the raw hint + display name, so ANY surface — radar, palette, the
    /// pane browser — gets the same official icon without needing an `Agent` value.
    static func image(icon: String, name: String) -> NSImage? {
        image(agentKey: "", name: name, icon: icon)
    }

    private static func balanceBuiltinWhale(_ image: NSImage) -> NSImage {
        NSImage(size: image.size, flipped: false) { rect in
            NSColor.white.setFill()
            rect.fill()
            image.draw(in: rect.insetBy(dx: rect.width * 0.1, dy: rect.height * 0.1))
            return true
        }
    }

    private static func resolve(icon hint: String, name: String, agentKey: String) -> NSImage? {
        let fm = FileManager.default
        if !hint.isEmpty, fm.fileExists(atPath: hint) {
            if hint.hasSuffix(".app") { return NSWorkspace.shared.icon(forFile: hint) }
            guard let image = NSImage(contentsOfFile: hint) else { return nil }
            let url = URL(fileURLWithPath: hint)
            // The official whale fills its canvas, unlike the Codex/Claude icons.
            // Balance only our built-in copy; custom icons keep their own layout.
            if url.lastPathComponent == "dsh.png", url.deletingLastPathComponent().lastPathComponent == "agent-icons" {
                return balanceBuiltinWhale(image)
            }
            return image
        }

        var slugs: [String] = []
        func appendSlug(_ raw: String) {
            guard !raw.isEmpty, !raw.contains("/"), !slugs.contains(raw) else { return }
            slugs.append(raw)
        }
        if !agentKey.isEmpty { appendSlug(canonicalKey(for: agentKey)) }
        if !hint.isEmpty, !hint.contains("/") { appendSlug(canonicalKey(for: hint)) }
        if !name.isEmpty {
            appendSlug(canonicalKey(for: name))
            appendSlug(name.lowercased().replacingOccurrences(of: " ", with: "-"))
        }

        for slug in slugs {
            // 1. User drop-in: ~/.config/gtmux/icons/<slug>.png
            let dropped = Paths.config("icons/\(slug).png")
            if fm.fileExists(atPath: dropped), let img = NSImage(contentsOfFile: dropped) {
                return img
            }
            // 2. Built-in cached PNG materialized by gtmux core: ~/.local/share/gtmux/cache/agent-icons/<slug>.png
            let cached = Paths.data("cache/agent-icons/\(slug).png")
            if fm.fileExists(atPath: cached), let img = NSImage(contentsOfFile: cached) {
                return slug == "dsh" ? balanceBuiltinWhale(img) : img
            }
        }

        // 3. Installed desktop app fallback when no PNG icon exists on disk.
        for slug in slugs {
            let appPath: String?
            switch slug {
            case "claude": appPath = "/Applications/Claude.app"
            case "cursor": appPath = "/Applications/Cursor.app"
            default: appPath = nil
            }
            if let appPath, fm.fileExists(atPath: appPath) {
                return NSWorkspace.shared.icon(forFile: appPath)
            }
        }
        return nil
    }
}

/// AgentAvatar — 30pt tile showing the agent's real icon when available, else a
/// neutral monogram, with the status badge overlaid bottom-right (DESIGN §3/§6).
struct AgentAvatar: View {
    let agent: Agent
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        avatar
            .frame(width: Theme.Size.avatar, height: Theme.Size.avatar)
            .overlay(alignment: .bottomTrailing) {
                StatusBadge(status: agent.state, errored: agent.errored, bg: agent.bg)
                    .overlay(badgeRing)
                    .offset(x: 4, y: 4)
            }
    }

    @ViewBuilder private var avatar: some View {
        let p = Theme.Palette.of(scheme)
        if let icon = AgentIcons.image(for: agent) {
            Image(nsImage: icon)
                .resizable().interpolation(.high).scaledToFit()
                .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
        } else {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .fill(scheme == .dark ? Color.white.opacity(0.09) : Color.black.opacity(0.05))
                .overlay(
                    Text(agentMonogram(agent.agent))
                        .font(.system(size: 12, weight: .semibold, design: .rounded))
                        .foregroundStyle(p.fg2))
        }
    }

    private var badgeRing: some View {
        Group {
            if agent.state == .waiting {
                RoundedRectangle(cornerRadius: Theme.Size.badge * 0.24, style: .continuous)
                    .stroke(scheme == .dark ? Color(hex: 0x1C1C1F) : Color(hex: 0xFCFCFD), lineWidth: 1.5)
            } else {
                Circle().stroke(scheme == .dark ? Color(hex: 0x1C1C1F) : Color(hex: 0xFCFCFD), lineWidth: 1.5)
            }
        }
    }
}

/// BrandMark — the gtmux mark's geometry, and the ONE place it is defined (DESIGN §12): two
/// panes across the top with the RIGHT one lit, and one wide pane beneath them.
///
/// The Mac drew the mark twice, once in SwiftUI and once in AppKit for the pairing QR, and
/// both drew it mirrored for as long as they existed (the cyan pane top-LEFT, where the App
/// Store icon lights the top-right) 「跟app store的logo蓝色的小方块是反的」(2026-09-21). Two
/// copies of a drawing can be wrong together or apart; one definition can only be wrong
/// once, and BrandMarkTests reads its pixels through both renderers.
enum BrandMark {
    struct Pane {
        let rect: CGRect // top-left origin, as SwiftUI lays out
        let lit: Bool
    }

    /// The panes inside a square of side `side`, `gap` apart.
    static func panes(side: CGFloat, gap: CGFloat) -> [Pane] {
        let cell = (side - gap) / 2
        return [
            Pane(rect: CGRect(x: 0, y: 0, width: cell, height: cell), lit: false),
            Pane(rect: CGRect(x: cell + gap, y: 0, width: cell, height: cell), lit: true),
            Pane(rect: CGRect(x: 0, y: cell + gap, width: side, height: cell), lit: false),
        ]
    }

    /// How round a pane's corners are, for the same square and gap.
    static func cornerRadius(side: CGFloat, gap: CGFloat) -> CGFloat { (side - gap) / 2 * 0.28 }

    /// Loading uses the App's 100-unit grid, with 8-unit margins and a 4-unit gap.
    /// Static identity marks keep their existing plate and geometry.
    static func loadingPanes(side: CGFloat) -> [CGRect] {
        panes(side: side * 0.84, gap: side * 0.04).map {
            $0.rect.offsetBy(dx: side * 0.08, dy: side * 0.08)
        }
    }
}

/// GtmuxLogo — the gtmux mark in SwiftUI, on its own small plate.
struct GtmuxLogo: View {
    var size: CGFloat = 16
    @Environment(\.colorScheme) private var scheme

    var body: some View {
        let gap: CGFloat = 1.5
        let neutral = scheme == .dark ? Color.white.opacity(0.32) : Color.black.opacity(0.30)
        let radius = BrandMark.cornerRadius(side: size, gap: gap)
        Canvas { ctx, _ in
            for pane in BrandMark.panes(side: size, gap: gap) {
                ctx.fill(Path(roundedRect: pane.rect, cornerRadius: radius, style: .continuous),
                         with: .color(pane.lit ? Theme.Status.working : neutral))
            }
        }
        .frame(width: size, height: size)
        .padding(2)
        .background(RoundedRectangle(cornerRadius: 4, style: .continuous)
            .fill(scheme == .dark ? Color.black.opacity(0.35) : Color.black.opacity(0.06)))
    }
}

/// HQMedallion — the circular HQ identity token SHARED with the mobile HQ disc
/// (MOBILE §17): the gtmux brand mark + an "HQ" wordmark inside a state RING, with a
/// corner BADGE. This is the menu-bar's answer to the phone's floating disc — the same
/// token as a fixed card avatar rather than a floating element. Ring/badge colors are
/// the authoritative status palette (DESIGN §9 / `Theme.Status`); the medallion adds NO
/// new colors. `badgeBG` is the card background it sits on, for the badge's cutout ring.
struct HQMedallion: View {
    let state: HQState
    var waitingCount: Int = 0
    var size: CGFloat = 30
    var badgeBG: Color = .clear

    var body: some View {
        Circle()
            .fill(Color.primary.opacity(0.04))
            .overlay(Circle().strokeBorder(ringColor, lineWidth: 2))
            .overlay(
                VStack(spacing: 0) {
                    GtmuxLogo(size: size * 0.42)
                    Text("HQ")
                        .font(.system(size: size * 0.24, weight: .heavy)).tracking(0.4)
                        .foregroundStyle(.primary.opacity(0.82))
                }
            )
            .frame(width: size, height: size)
            .opacity(state == .absent ? 0.5 : 1)
            .overlay(alignment: .topTrailing) { badge }
    }

    private var ringColor: Color {
        switch state {
        case .absent: return Theme.Status.none
        case .working: return Theme.Status.working
        case .normal: return Theme.Status.idle
        case .hqCall, .needsYou, .resource: return Theme.Status.waiting // red = attention
        }
    }

    // The corner badge disambiguates the red states: "!" (HQ itself) / count (a worker) /
    // "⚠" (a resource bottleneck). U+FE0E forces the monochrome glyph, matching the disc.
    private var badgeText: String? {
        switch state {
        case .hqCall: return "!"
        case .needsYou: return "\(waitingCount)"
        case .resource: return "\u{26A0}\u{FE0E}"
        default: return nil
        }
    }

    @ViewBuilder private var badge: some View {
        if let text = badgeText {
            Text(text)
                .font(.system(size: 9, weight: .heavy))
                .foregroundStyle(.white)
                .padding(.horizontal, 3)
                .frame(minWidth: 15, minHeight: 15)
                .background(Capsule().fill(Theme.Status.waiting))
                .overlay(Capsule().strokeBorder(badgeBG, lineWidth: 1.5))
                .offset(x: 5, y: -5)
        }
    }
}

/// PopoverClick decides whether an "open" is really the tail of a click that just closed
/// the panel.
///
/// A transient NSPopover is dismissed by AppKit on mouse-DOWN anywhere outside its window
/// — including on the status item that owns it. The status item's action fires on
/// mouse-UP, milliseconds later, and by then `popover.isShown` is false: the toggle reads
/// it as "closed, so open" and the panel the user just dismissed comes straight back.
/// Clicking again repeats it. The reported symptom is "clicking fast sometimes does
/// nothing, or lags" — it is not slowness, it is a close and an open cancelling out.
///
/// A separate function with no AppKit in it so the window can be reasoned about and
/// tested: too short and the echo gets through, too long and a real second click (the
/// user reopening on purpose) is swallowed. A deliberate reopen is a distinct gesture,
/// hundreds of milliseconds away; the echo is one mouse event.
enum PopoverClick {
    /// The span after a close during which an "open" is assumed to be the same click.
    static let echoWindow: TimeInterval = 0.2

    static func reopenIsAnEcho(ofCloseAt close: Date, now: Date) -> Bool {
        let dt = now.timeIntervalSince(close)
        return dt >= 0 && dt < echoWindow
    }
}

/// MenuVisibility says whether a surface that draws a turning ring is on screen.
///
/// The working ring animates with `.repeatForever`, which runs for as long as the VIEW
/// exists — and the panel's view tree outlives its own visibility (NSPopover keeps its
/// content controller; the all-panes window is kept with isReleasedWhenClosed = false).
/// So a closed surface went on animating, and each re-open added another: measured on a
/// fresh build with one working agent, 0.1–0.3 % CPU before opening anything and
/// 4.6–11 % after opening and closing, climbing.
///
/// Two things were tried before this. Telling the animation to stop does NOT work: a
/// running repeatForever survives its driving state flipping and its animation being
/// replaced with nil (verified — the flag reached false, the CPU did not move). Tearing
/// the view tree down DOES work, but then every re-open lays out from scratch, and the
/// panel opens with a band of empty space above it while the first pass measures.
///
/// What works without either cost: swap the VIEW. When this goes false the animated ring
/// is replaced by a still one — a different view, so SwiftUI destroys the animated one and
/// the animation goes with it — while the rest of the tree stays alive and measured.
final class SurfaceVisibility: ObservableObject {
    static let shared = SurfaceVisibility()
    static let inactive = SurfaceVisibility()
    @Published private(set) var visible = false
    init(visible: Bool = false) { self.visible = visible }
    func setVisible(_ on: Bool) { if visible != on { visible = on } }
}

typealias MenuVisibility = SurfaceVisibility

private struct SurfaceVisibilityKey: EnvironmentKey {
    static let defaultValue = SurfaceVisibility.inactive
}

extension EnvironmentValues {
    var surfaceVisibility: SurfaceVisibility {
        get { self[SurfaceVisibilityKey.self] }
        set { self[SurfaceVisibilityKey.self] = newValue }
    }
}

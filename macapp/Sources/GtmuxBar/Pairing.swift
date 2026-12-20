import AppKit
import CoreImage
import CoreImage.CIFilterBuiltins
import SwiftUI

// "Allow phone access" — produce the pairing QR the gtmux mobile app scans
// (matching mobileapp/src/pairing/qr.ts). Prefer the SECURE v2 shape
// {v,url,enrollCode,name}: a short-lived single-use code minted from the local
// radar, so the QR isn't a lasting credential. Fall back to legacy v1
// {v,url,token,name} when the radar can't mint (not running on :8765 / too old).
// The URL is the always-on tunnel address when set up (reachable from anywhere),
// else the Mac's LAN IP (same local network).

struct PairingInfo {
    let url: String
    let token: String
    let name: String
    let anywhere: Bool // true when via the always-on tunnel
}

enum Pairing {

    /// current returns the pairing info, or nil when there's no serve token yet
    /// (i.e. remote access was never set up — the caller shows guidance instead).
    static func current() -> PairingInfo? {
        guard let token = readTrimmed(Paths.config("serve-token")), !token.isEmpty else {
            return nil
        }
        DiagLog.registerSecret(token)
        let name = Host.current().localizedName ?? "Mac"
        // Prefer the recorded tunnel URL — written by `gtmux tunnel` (foreground)
        // and the always-on service. serve binds loopback under a tunnel, so a LAN
        // IP wouldn't actually be reachable; the tunnel URL is what works.
        if let turl = Paths.tunnelURL() {
            return PairingInfo(url: turl, token: token, name: name, anywhere: true)
        }
        let host = primaryIPv4() ?? "localhost"
        return PairingInfo(url: "http://\(host):8765", token: token, name: name, anywhere: false)
    }

    /// payload is the JSON the QR encodes: secure v2 when an enroll code was
    /// minted, else the legacy v1 token shape so pairing still works.
    static func payload(_ p: PairingInfo, enrollCode: String? = nil) -> String {
        let dict: [String: Any]
        if let code = enrollCode, !code.isEmpty {
            // v2 carries the Mac's name so the phone shows the computer name (e.g.
            // "ccy's MacBook Pro") rather than deriving a label from the URL host —
            // which, over an Anywhere tunnel, would be the opaque `gtmux-<id>`. The
            // name is ~20 bytes; negligible for the QR's capacity.
            dict = ["v": 2, "url": p.url, "enrollCode": code, "name": p.name]
        } else {
            dict = ["v": 1, "url": p.url, "token": p.token, "name": p.name]
        }
        // .sortedKeys → a DETERMINISTIC key order, so payload(info, code) returns the
        // byte-identical string on every call. Without it the dictionary's per-call
        // iteration order could vary, changing the QR content between renders.
        guard let data = try? JSONSerialization.data(withJSONObject: dict, options: .sortedKeys),
              let s = String(data: data, encoding: .utf8) else { return "" }
        return s
    }

    /// EnrollCode is a minted pairing code with what decides whether it can still be
    /// redeemed: when it runs out, and which serve boot it lives in. A code is valid
    /// until it expires, it is redeemed once, or the serve restarts and drops it from
    /// memory, whichever comes first.
    struct EnrollCode: Equatable {
        let code: String
        let mintedAt: Date
        let expiresAt: Date
        let boot: String? // nil from a serve too old to report one
    }

    /// How long before expiry a displayed code is replaced. The old code keeps working
    /// until its own expiry, so a phone that captured the previous QR a moment before
    /// the swap still pairs.
    static let renewLead: TimeInterval = 60

    /// How often a pairing window re-checks that its address answers.
    static let reachEvery: TimeInterval = 5
    /// Once reachable, it checks one tick in this many (every 30s), so a tunnel that
    /// drops while the window is open is still noticed.
    static let reachSettledEvery = 6

    /// A generic HTTP 200 page is not evidence that this address reaches gtmux.
    static func healthOK(_ data: Data?, httpStatus: Int?) -> Bool {
        guard httpStatus == 200, let data,
              let body = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { return false }
        return body["service"] as? String == "gtmux" && body["status"] as? String == "ok"
    }

    /// shouldReprobe says whether this tick re-checks the address. The window used to
    /// check once, when it opened: opened in the seconds after an update restarted the
    /// tunnel, it said "Can't reach it yet" and kept saying it long after the tunnel was
    /// back. "Yet" promised a second look that never came. Pure, for the tests.
    static func shouldReprobe(reachable: Bool?, tick: Int) -> Bool {
        reachable == true ? tick % reachSettledEvery == 0 : true
    }

    /// mintEnrollCode asks the local radar (loopback :8765, or explicit serve baseURL)
    /// for a short-lived single-use pairing code. completion(nil) when it can't —
    /// callers then fall back to the legacy token QR or unauthenticated open.
    static func mintEnrollCode(token: String, baseURL: URL? = nil, completion: @escaping (EnrollCode?) -> Void) {
        let root = (baseURL?.absoluteString ?? "http://127.0.0.1:8765").trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard let u = URL(string: root + "/api/enroll/mint") else {
            completion(nil)
            return
        }
        var req = URLRequest(url: u)
        req.httpMethod = "POST"
        req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
        req.timeoutInterval = 4
        URLSession.shared.dataTask(with: req) { data, resp, err in
            let status = (resp as? HTTPURLResponse)?.statusCode
            guard status == 200, let data = data else {
                var attrs: [String: Any] = [:]
                if let status { attrs["status"] = status }
                if let err { attrs["error"] = err.localizedDescription }
                DiagLog.warn("mint.failed", "a pairing code could not be minted", attrs)
                completion(nil)
                return
            }
            completion(parseMint(data, now: Date()))
        }.resume()
    }

    /// The last reachability verdict written to the log. The window re-probes every few
    /// seconds; only a change of verdict is worth an entry.
    private static var loggedVerdict: ReachVerdict?
    private static let verdictLock = NSLock()

    /// logReach records the pairing window's verdict about its own address when it
    /// changes: what the user was told, and the probe's HTTP status or error behind it.
    static func logReach(_ v: ReachVerdict, httpStatus: Int?, error: Error?) {
        verdictLock.lock()
        let changed = loggedVerdict != v
        loggedVerdict = v
        verdictLock.unlock()
        guard changed else { return }
        var attrs: [String: Any] = [:]
        if let httpStatus { attrs["status"] = httpStatus }
        if let error { attrs["error"] = error.localizedDescription }
        let name: String
        switch v {
        case .checking: return
        case .reachable: name = "reachable"
        case .tunnelConnectedAddressUnverified: name = "address-unverified"
        case .tunnelDown(let e):
            name = "tunnel-down"
            if !e.isEmpty { attrs["tunnelError"] = e }
        case .cannotReachYet: name = "cannot-reach-yet"
        }
        attrs["verdict"] = name
        if v == .reachable {
            DiagLog.info("reach.verdict", "the pairing address answers", attrs)
        } else {
            DiagLog.warn("reach.verdict", "the pairing address does not answer", attrs)
        }
    }

    /// parseMint decodes POST /api/enroll/mint. A serve that predates expiresInSec is
    /// taken at the 5 minutes every serve has used. Pure, for the tests.
    static func parseMint(_ data: Data, now: Date) -> EnrollCode? {
        guard let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let code = obj["enrollCode"] as? String, !code.isEmpty else { return nil }
        let ttl = (obj["expiresInSec"] as? Int).map(TimeInterval.init) ?? 300
        return EnrollCode(code: code, mintedAt: now, expiresAt: now.addingTimeInterval(ttl),
                          boot: obj["boot"] as? String)
    }

    /// parseBoot reads the boot id off GET /api/health; nil when the serve reports none.
    static func parseBoot(_ data: Data) -> String? {
        guard let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let b = obj["boot"] as? String, !b.isEmpty else { return nil }
        return b
    }

    /// codeNeedsRenewal decides whether the code on a pairing QR can no longer be
    /// trusted to redeem, so the window should mint another before someone scans it.
    ///
    /// The window used to mint once when it opened and show that code for as long as it
    /// stayed open. Five minutes later, or after anything restarted the serve (an
    /// update does), or after one device had already used it, the QR still looked fine
    /// and every scan failed. Pure, for the tests.
    ///
    /// - boot: what /api/health reports now; nil when the serve reports none, which
    ///   leaves only the clock to go on.
    /// - newestEnrolledAt: the latest `enrolledAt` on the device roster. A device that
    ///   enrolled after this code was minted most likely used it, and a code works once.
    static func codeNeedsRenewal(_ c: EnrollCode?, boot: String?, newestEnrolledAt: Int?,
                                 now: Date) -> Bool {
        guard let c = c else { return true }
        if let b = boot, let cb = c.boot, b != cb { return true }
        if let e = newestEnrolledAt, e >= Int(c.mintedAt.timeIntervalSince1970) { return true }
        return now >= c.expiresAt.addingTimeInterval(-renewLead)
    }

    /// qrImage renders `text` as a crisp QR (nearest-neighbor upscaled).
    static func qrImage(_ text: String, size: CGFloat = 240) -> NSImage? {
        let filter = CIFilter.qrCodeGenerator()
        filter.message = Data(text.utf8)
        filter.correctionLevel = "H" // level H tolerates the center logo occlusion (A5)
        guard let ci = filter.outputImage else { return nil }
        let scale = size / ci.extent.width
        let scaled = ci.transformed(by: CGAffineTransform(scaleX: scale, y: scale))
        let rep = NSCIImageRep(ciImage: scaled)
        let img = NSImage(size: NSSize(width: size, height: size))
        img.addRepresentation(rep)

        // Brand QR (A5): center the gtmux pane-grid mark on a white rounded
        // quiet-zone so the code still reads (EC level H covers the occlusion).
        img.lockFocus()
        let badge = size * 0.26
        let r = CGRect(x: (size - badge) / 2, y: (size - badge) / 2, width: badge, height: badge)
        NSColor.white.setFill()
        NSBezierPath(roundedRect: r, xRadius: badge * 0.22, yRadius: badge * 0.22).fill()
        drawPaneGrid(in: r.insetBy(dx: badge * 0.20, dy: badge * 0.20))
        img.unlockFocus()
        return img
    }

    /// The gtmux mark, for the brand QR center, drawn from BrandMark's geometry. AppKit's
    /// origin is bottom-left, so each pane is flipped into the rect.
    private static func drawPaneGrid(in r: CGRect) {
        let gap = r.width * 0.12
        let radius = BrandMark.cornerRadius(side: r.width, gap: gap)
        let neutral = NSColor.black.withAlphaComponent(0.32)
        for pane in BrandMark.panes(side: r.width, gap: gap) {
            let flipped = CGRect(x: r.minX + pane.rect.minX, y: r.maxY - pane.rect.maxY,
                                 width: pane.rect.width, height: pane.rect.height)
            (pane.lit ? Theme.Status.workingNS : neutral).setFill()
            NSBezierPath(roundedRect: flipped, xRadius: radius, yRadius: radius).fill()
        }
    }

    private static func readTrimmed(_ path: String) -> String? {
        guard let s = try? String(contentsOfFile: path, encoding: .utf8) else { return nil }
        return s.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    /// primaryIPv4 returns the Mac's Wi-Fi/Ethernet IPv4 (en0/en1), or nil.
    private static func primaryIPv4() -> String? {
        var result: String?
        var ifaddr: UnsafeMutablePointer<ifaddrs>?
        guard getifaddrs(&ifaddr) == 0, let first = ifaddr else { return nil }
        defer { freeifaddrs(ifaddr) }
        for ptr in sequence(first: first, next: { $0.pointee.ifa_next }) {
            let flags = Int32(ptr.pointee.ifa_flags)
            guard let sa = ptr.pointee.ifa_addr, sa.pointee.sa_family == UInt8(AF_INET),
                  (flags & IFF_UP) == IFF_UP, (flags & IFF_LOOPBACK) == 0 else { continue }
            let name = String(cString: ptr.pointee.ifa_name)
            guard name == "en0" || name == "en1" else { continue }
            var host = [CChar](repeating: 0, count: Int(NI_MAXHOST))
            if getnameinfo(sa, socklen_t(sa.pointee.sa_len), &host, socklen_t(host.count),
                           nil, 0, NI_NUMERICHOST) == 0 {
                result = String(cString: host)
            }
        }
        return result
    }
}

enum PairingLayout {
    static let defaultWidth: CGFloat = 600
    static let maxWidth: CGFloat = 680
    static let desiredHeight: CGFloat = 680
    static let minHeight: CGFloat = 420
    static let screenMargin: CGFloat = 32

    static func initialContentSize(visibleFrame: CGRect, titleBarHeight: CGFloat = 28) -> CGSize {
        let roomH = max(320, visibleFrame.height - titleBarHeight - screenMargin)
        let roomW = max(480, visibleFrame.width - screenMargin)
        return CGSize(
            width: min(defaultWidth, roomW),
            height: min(desiredHeight, max(min(minHeight, roomH), roomH))
        )
    }

    static func contentMinSize(visibleFrame: CGRect, titleBarHeight: CGFloat = 28) -> CGSize {
        let roomH = max(320, visibleFrame.height - titleBarHeight - screenMargin)
        let roomW = max(480, visibleFrame.width - screenMargin)
        return CGSize(
            width: min(defaultWidth, roomW),
            height: min(minHeight, roomH)
        )
    }

    static func contentMaxSize(visibleFrame: CGRect, titleBarHeight: CGFloat = 28) -> CGSize {
        let maxH = max(desiredHeight, visibleFrame.height - titleBarHeight)
        return CGSize(width: maxWidth, height: maxH)
    }
}

/// PairingController owns the "Pair your phone" window (the QR panel).
final class PairingController {
    static let shared = PairingController()
    private(set) var window: NSWindow?

    func show(l10n: L10n) {
        let screen = NSScreen.screens.first { NSMouseInRect(NSEvent.mouseLocation, $0.frame, false) } ?? NSScreen.main
        let visible = screen.map(ScreenshotLayout.safeVisibleFrame(for:)) ?? NSRect(x: 0, y: 0, width: 1280, height: 800)

        if window == nil {
            let initial = PairingLayout.initialContentSize(visibleFrame: visible)
            let w = NSWindow(
                contentRect: NSRect(origin: .zero, size: initial),
                styleMask: [.titled, .closable, .miniaturizable, .resizable],
                backing: .buffered,
                defer: false
            )
            let host = NSHostingController(rootView: PairingView(l10n: l10n))
            host.sizingOptions = []
            w.contentViewController = host
            let titleBar = max(24, w.frame.height - (w.contentView?.frame.height ?? initial.height))
            let content = PairingLayout.initialContentSize(visibleFrame: visible, titleBarHeight: titleBar)
            w.setContentSize(content)
            w.contentMinSize = PairingLayout.contentMinSize(visibleFrame: visible, titleBarHeight: titleBar)
            w.contentMaxSize = PairingLayout.contentMaxSize(visibleFrame: visible, titleBarHeight: titleBar)
            w.isReleasedWhenClosed = false
            w.setFrameOrigin(ScreenshotLayout.centeredOrigin(windowSize: w.frame.size, within: visible))
            window = w
        } else if let w = window {
            let titleBar = max(24, w.frame.height - (w.contentView?.frame.height ?? w.frame.height))
            w.contentMinSize = PairingLayout.contentMinSize(visibleFrame: visible, titleBarHeight: titleBar)
            w.contentMaxSize = PairingLayout.contentMaxSize(visibleFrame: visible, titleBarHeight: titleBar)
            if w.frame.height > visible.height || !visible.intersects(w.frame) {
                let content = PairingLayout.initialContentSize(visibleFrame: visible, titleBarHeight: titleBar)
                w.setContentSize(content)
                w.setFrameOrigin(ScreenshotLayout.centeredOrigin(windowSize: w.frame.size, within: visible))
            }
        }
        window?.title = l10n.tr("Pair your devices", "配对设备")
        DirectServerStore.shared.windowOpened(
            direct: RemoteAccess.shared.mode == .anywhere && RemoteAccess.shared.backend == .selfHosted,
            l10n: l10n)
        window?.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
    }
}

/// PairingView — the QR + reachable address. When only the LAN is reachable, a
/// one-tap "Turn on remote access" enables the always-on tunnel right here (no
/// terminal needed), and the QR updates to the anywhere-reachable address.
// Both pairing entries give the QR and selectable browser/terminal values the same width.
private let panelWidth: CGFloat = 600
private let panelPad: CGFloat = 16
private let panelContent: CGFloat = panelWidth - panelPad * 2
private let cardInset: CGFloat = 8

struct PairingView: View {
    @ObservedObject var l10n: L10n
    @ObservedObject private var remote = RemoteAccess.shared
    @ObservedObject private var ent = Entitlements.shared
    @State private var info: PairingInfo?
    @State private var recoveredNewAddress: String?
    // The code itself lives in PairStore, which keeps it redeemable while this window
    // is open; holdingCode balances this window's start with exactly one stop.
    @ObservedObject private var pairStore = PairStore.shared
    @State private var holdingCode = false
    @State private var showPaywall = false
    @State private var wantSelfHosted = false // which backend the Anywhere toggle uses
    @State private var showDirectCode = false // presents the shared DirectCodeSheet
    @State private var backendRevert = 0 // snaps the shared route picker back after canceled unlock
    @ObservedObject private var serverStore = DirectServerStore.shared
    // When this Mac last moved to another Direct server. For a short while after, "can't
    // reach it yet" is the wrong sentence: it is reconnecting, and every phone that has
    // connected before will follow on its own.
    @State private var movedAt: Date?
    var body: some View {
        // The same access and route controls as Preferences, then the Direct servers
        // (when relevant), then the code to scan. Wrapped in ScrollView so 13" screens never clip.
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                PairingNotice(l10n: l10n)
                section(l10n.tr("Remote access", "远程访问")) {
                    accessCard
                }
                if !ent.isPro { proHint }
                if let err = remote.lastError { errorLine(err) }

                if remote.busy {
                    switchingLine
                } else if let p = info, remote.mode != .off {
                    PairingCodeContent(l10n: l10n, info: p, onRefresh: { reload() }) {
                        PairingConnectionView(l10n: l10n, info: p, movedAt: movedAt,
                                              recoveredNewAddress: recoveredNewAddress)
                    }
                } else if remote.mode == .off {
                    offExplainer
                } else {
                    VStack(spacing: 10) {
                        ProgressView().controlSize(.large).frame(height: 148)
                        Text(l10n.tr("Preparing a one-time pairing code…", "正在准备一次性配对码…"))
                            .font(.system(size: 11)).foregroundStyle(.secondary)
                    }
                    .frame(maxWidth: .infinity)
                }
                Spacer(minLength: 0)
            }
            .padding(panelPad)
            .frame(width: panelWidth)
            .frame(maxWidth: .infinity)
        }
        .frame(minWidth: panelWidth, maxWidth: PairingLayout.maxWidth)
        .onAppear {
            remote.refresh()
            if !holdingCode { holdingCode = true; pairStore.startPairCode() }
            reload(renewCode: false) // startPairCode already minted
        }
        .onDisappear {
            if holdingCode { pairStore.stopPairCode(); holdingCode = false }
        }
        .onChange(of: remote.mode) { _, _ in reload() }
        // Switching the tunnel BACKEND (self↔hosted) keeps mode == .anywhere but
        // changes the URL — reload so the QR/URL/reachability follow the new backend.
        .onChange(of: remote.backend) { _, _ in reload() }
        .sheet(isPresented: $showPaywall) {
            PaywallView(l10n: l10n,
                        onUnlock: { ent.unlockFree(); showPaywall = false; confirmAnywhere() },
                        onClose: { showPaywall = false })
        }
        .sheet(isPresented: $showDirectCode) {
            DirectCodeSheet(l10n: l10n, remote: remote, isPresented: $showDirectCode)
        }
    }

    // section — a small heading over one block. Headings are what turned a stack of
    // controls into a page you can read top to bottom.
    @ViewBuilder private func section<Content: View>(_ title: String,
                                                    @ViewBuilder _ content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title)
                .font(.system(size: 10, weight: .semibold)).foregroundStyle(.secondary)
            content()
        }
    }

    // Access, connection method, and the Direct server list share one card. The
    // current server is marked in its own row, so the heading need not repeat it.
    @ViewBuilder private var accessCard: some View {
        VStack(spacing: 8) {
            RemoteAccessControls(l10n: l10n, mode: remote.mode, busy: remote.busy,
                                 modeSelection: modeBinding, backendSelection: backendBinding,
                                 backendRevert: backendRevert,
                                 controlWidth: panelContent - cardInset * 2,
                                 currentAddress: nil)
            if remote.mode == .anywhere && remote.backend == .selfHosted {
                Divider().padding(.horizontal, -cardInset)
                DirectServerChoice(store: serverStore, l10n: l10n,
                                   controlWidth: panelContent - cardInset * 2) {
                    // The address the code carries changed, so the panel must follow
                    // NOW: on 2026-09-23 it kept showing the old address and its
                    // "can't reach it yet" until the next poll came round.
                    movedAt = Date()
                    reload()
                }
            } else if remote.mode == .anywhere {
                Divider().padding(.horizontal, -cardInset)
                Text(l10n.tr("The standard route is hosted by gtmux; there is no server to pick.",
                             "标准线路由 gtmux 托管，没有可选的服务器。"))
                    .font(.system(size: 10)).foregroundStyle(.secondary)
                    .frame(maxWidth: .infinity, alignment: .leading)
                HStack {
                    Button(l10n.tr("Restore connection", "恢复连接")) {
                        remote.restoreConnection { success, addressChanged in
                            if success {
                                recoveredNewAddress = addressChanged ? remote.url : nil
                                reload()
                            }
                        }
                    }
                    .buttonStyle(.bordered).controlSize(.small)
                    .disabled(remote.busy)
                    Spacer()
                }
                Text(l10n.tr("Keeps your address when possible. If it changes, scan the new code on your phone.",
                             "尽量保留原地址；地址变更后，手机需重新扫码。"))
                    .font(.system(size: 10)).foregroundStyle(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .padding(cardInset)
        .background(cardBackground)
    }

    // The window with nothing turned on yet: its only job is to help pick, so it explains
    // the two ways rather than drawing a placeholder.
    @ViewBuilder private var offExplainer: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(l10n.tr("Pick how it connects, and a pairing code appears.",
                         "选择连接方式后即可获取配对码。"))
                .font(.system(size: 12))
            Text(l10n.tr("Local network: the phone and this Mac must be on the same Wi-Fi. Nothing in between.",
                         "局域网：手机和这台 Mac 在同一个 Wi-Fi 下才能连，不经过任何服务器。"))
                .font(.system(size: 11)).foregroundStyle(.secondary)
            Text(l10n.tr("Anywhere: through a tunnel, so cellular works too.",
                         "任意网络：走隧道，在外面用蜂窝也能连。"))
                .font(.system(size: 11)).foregroundStyle(.secondary)
        }
        .fixedSize(horizontal: false, vertical: true)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var cardBackground: some View {
        RoundedRectangle(cornerRadius: 9)
            .fill(Color(nsColor: .controlBackgroundColor))
            .overlay(RoundedRectangle(cornerRadius: 9).strokeBorder(Color.primary.opacity(0.08)))
    }

    private var modeBinding: Binding<RemoteMode> {
        Binding(
            get: { remote.mode },
            set: { m in
                switch m {
                case .off: remote.turnOff()
                case .lan: remote.enableLan()
                case .anywhere: ent.isPro ? confirmAnywhere() : (showPaywall = true)
                }
            })
    }

    // errorLine — why the last switch didn't take (e.g. Anywhere needs a hosted
    // build). Shown instead of silently reverting the chooser to the old mode.
    private func errorLine(_ text: String) -> some View {
        HStack(alignment: .top, spacing: 5) {
            Image(systemName: "exclamationmark.triangle.fill")
                .font(.system(size: 12)).foregroundStyle(.orange)
            Text(text)
                .font(.system(size: 10)).foregroundStyle(.secondary)
                .multilineTextAlignment(.leading)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.horizontal, 8).padding(.vertical, 6)
        .background(Color.orange.opacity(0.12)).cornerRadius(6)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var proHint: some View {
        HStack(spacing: 4) {
            Image(systemName: "lock.fill").font(.system(size: 12))
            Text(l10n.tr("“Anywhere” is a Pro feature", "“任意网络”为 Pro 功能"))
        }
        .font(.system(size: 10)).foregroundStyle(.tertiary)
    }

    private var switchingLine: some View {
        VStack(spacing: 8) {
            ProgressView().controlSize(.small)
            Text(remote.recovering
                 ? l10n.tr("Restoring connection…", "正在恢复连接…")
                 : l10n.tr("Switching remote access…", "正在切换远程访问…"))
                .font(.system(size: 11)).foregroundStyle(.secondary)
        }
        .frame(maxWidth: .infinity, minHeight: 148)
    }

    // Which tunnel is providing "anywhere" reachability — self-hosted (your own
    // VPS+domain) or the hosted Cloudflare tunnel.
    private var anywhereBackendNote: String {
        switch remote.backend {
        case .selfHosted:
            return l10n.tr("Reachable from anywhere · direct tunnel.", "任意网络可达 · 直连隧道。")
        case .cloudflare:
            return l10n.tr("Reachable from anywhere · standard tunnel.", "任意网络可达 · 标准隧道。")
        case .none:
            return l10n.tr("Reachable from anywhere (a tunnel is up).", "任意网络可达（隧道在运行）。")
        }
    }

    // wrap — a centered, wrapping text (fixedSize vertical so long lines never get
    // truncated to "…").
    private func wrap(_ text: String, size: CGFloat, color: HierarchicalShapeStyle) -> some View {
        Text(text)
            .font(.system(size: size, weight: size >= 13 ? .semibold : .regular))
            .foregroundStyle(color)
            .multilineTextAlignment(.center)
            .fixedSize(horizontal: false, vertical: true)
    }

    private func reload(renewCode: Bool = true) {
        let i = Pairing.current()
        info = i
        if i != nil {
            if renewCode { pairStore.renewPairCode() }
        }
    }

    // confirmAnywhere — confirm the standing exposure, then enable the always-on
    // tunnel (Pro). Reached only when Pro is unlocked (else the paywall shows).
    private func confirmAnywhere() {
        if confirmAnywhereAccess(l10n: l10n) {
            // Prefer the self-hosted backend when the user has configured one (that's
            // why they set it up); they can switch with the backend chooser.
            wantSelfHosted = remote.selfTunnelConfigured
            remote.enableAnywhere(selfHosted: wantSelfHosted)
        }
    }

    // Pick which gtmux tunnel carries "Anywhere": Standard (the
    // zero-config Cloudflare tunnel) or Direct (a chisel tunnel to a gtmux-run VPS,
    // baked into the CLI; a user's own selftunnel.conf overrides it). Always offered
    // in Anywhere mode. Switching re-runs the install (backends are mutually
    // exclusive, so the other is retired).
    private var backendBinding: Binding<TunnelBackend> {
        Binding(
            get: { remote.backend == .selfHosted ? .selfHosted : .cloudflare },
            set: { backend in
                let selfHosted = backend == .selfHosted
                // Direct is gtmux's paid tunnel: if it isn't unlocked on this Mac yet,
                // ask for an access code instead of switching (redeeming writes the
                // config the CLI needs). Standard, and an already-unlocked Direct, switch
                // straight through.
                if selfHosted && !remote.selfTunnelConfigured {
                    showDirectCode = true
                    // Snap the segmented control back to Standard: nothing switched, so
                    // the control must not REST on Direct. The control renders its tap
                    // optimistically and nothing else re-publishes here, so without this
                    // bump a canceled unlock leaves "Direct" selected while Standard is
                    // what's actually running — exactly the confusion this fixes.
                    backendRevert += 1
                    return
                }
                wantSelfHosted = selfHosted
                remote.enableAnywhere(selfHosted: selfHosted)
            })
    }

    // The "Unlock Direct" access-code sheet is now the shared DirectCodeSheet (also used
    // by Preferences), presented from the .sheet(isPresented: $showDirectCode) above.


}

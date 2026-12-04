import Combine
import Foundation

/// One paired OWNER device (the PAIR track of pair-share-model): the user's own
/// phone / browser / terminal, full control. Guests (share links) never appear
/// here — they live in ShareStore.
struct PairedDevice: Identifiable, Equatable {
    let id: String
    let name: String
    let enrolledAt: Int
    let lastSeen: Int
    /// What the device IS — "iOS 26.6", "Chrome 141 · macOS". The phone reports it per
    /// request; a browser's is sniffed from its User-Agent. Empty for a device that has
    /// not connected since the Mac started recording it.
    let platform: String
    /// Where it last connected from. Shown plainly: this is the user's own Mac, and
    /// "who is connected to it" is only a real answer if an address that should not be
    /// there can be spotted and acted on.
    let lastIP: String
    var nameIsCustom: Bool = false

    /// kind guesses a display icon from the device name (best-effort chrome only):
    /// the phone app labels itself with its idiom + OS version; the attach pair flow
    /// names entries after the hostname; browsers enroll via the web page.
    /// kind picks the row's icon from what the device IS, falling back to its NAME.
    ///
    /// The name was the only source before, which meant guessing from a string the device
    /// chose for itself — a phone paired as "ccy" got a laptop icon. The platform tag is
    /// the honest source; the name stays as the fallback for a device that has not
    /// connected since platforms were recorded. Same rule as the phone app's, deliberately.
    var kind: String {
        let p = platform.lowercased()
        if p.hasPrefix("ipados") || (p.hasPrefix("ios") && !nameIsCustom && name.lowercased().contains("ipad")) { return "ipad" }
        if p.hasPrefix("ios") { return "iphone" }
        if p.contains("safari") || p.contains("chrome") || p.contains("firefox")
            || p.contains("edge") || p.contains("opera") { return "globe" }
        if p.contains("ipad") { return "ipad" }
        if p.contains("iphone") { return "iphone" }
        if !p.isEmpty { return "laptopcomputer" }
        let n = name.lowercased()
        if n.contains("ipad") { return "ipad" }
        if n.contains("iphone") || n == "phone" { return "iphone" }
        if n.contains("safari") || n.contains("chrome") || n.contains("browser") { return "globe" }
        return "laptopcomputer"
    }

    /// The row's second line, built the same way on every surface: what it is, where from,
    /// when last seen — the parts that are known, joined by "·".
    func subtitle(now: Int, tr: (String, String) -> String) -> String {
        var parts: [String] = []
        parts.append(platform.isEmpty ? tr("Client details unavailable", "暂无客户端信息") : platform)
        if !lastIP.isEmpty { parts.append(lastIP) }
        if lastSeen > 0 {
            parts.append(tr("last seen ", "上次连接 ") + relativeTime(lastSeen, now: now) + tr(" ago", "前"))
        } else {
            parts.append(tr("never connected", "从未连接"))
        }
        return parts.joined(separator: " · ")
    }

    /// displayName cleans what a device registered under, so a roster paired under an
    /// older rule tidies itself without asking anyone to re-pair.
    ///
    /// Two shapes come off. The legacy "gtmux • " prefix carried no information — nothing
    /// in this list is not a gtmux device — while pushing the identifying part out to
    /// where it gets truncated. And an OS version at the end is said twice: the second
    /// line of this very row prints the version the device reports on every request, so
    /// the name's copy adds nothing and freezes at pairing (one roster read "iPad · iOS
    /// 26.6.1" over "iOS 26.6.1 · 127.0.0.1 · last seen 19h ago", 2026-09-20).
    var displayName: String {
        if nameIsCustom { return name }
        let cleaned = PairedDevice.tidyName(name)
        let fallback = cleaned.isEmpty ? name : cleaned
        switch fallback.lowercased() {
        case "browser": return L10n.shared.tr("Browser", "浏览器")
        case "terminal": return L10n.shared.tr("Terminal", "终端")
        default: return fallback.isEmpty ? "—" : fallback
        }
    }

    /// tidyName applies both cleanups. Pure + internal so it can be tested directly.
    static func tidyName(_ raw: String) -> String {
        stripEchoedOS(stripLegacyPrefix(raw))
    }

    /// stripLegacyPrefix removes a leading "gtmux", with or without a bullet separator.
    static func stripLegacyPrefix(_ raw: String) -> String {
        var s = raw.trimmingCharacters(in: .whitespaces)
        guard s.lowercased().hasPrefix("gtmux") else { return s }
        s = String(s.dropFirst("gtmux".count))
        s = s.trimmingCharacters(in: CharacterSet(charactersIn: " \u{2022}\u{00B7}"))
        return s
    }

    /// stripEchoedOS removes a trailing "· iOS 26.6.1", which the subtitle already carries
    /// and keeps current. A name someone chose themselves, "Lin · iPad", is untouched:
    /// only a version number at the very end matches.
    static func stripEchoedOS(_ raw: String) -> String {
        let pattern = "\\s*[\u{00B7}\u{2022}]\\s*(iOS|iPadOS|Android)\\s*[0-9][0-9.]*\\s*$"
        guard let r = raw.range(of: pattern, options: [.regularExpression, .caseInsensitive]) else { return raw }
        let s = String(raw[..<r.lowerBound]).trimmingCharacters(in: .whitespaces)
        return s.isEmpty ? raw : s
    }
}

/// PairStore reflects the owner-device roster (GET /api/devices — it carries NO
/// tokens) and revokes entries. Like Pairing, it authenticates with the serve
/// token from ~/.config/gtmux/serve-token; a missing token / dead serve simply
/// yields an empty list (the section then shows guidance).
final class PairStore: ObservableObject {
    static let shared = PairStore()

    @Published private(set) var devices: [PairedDevice] = []
    @Published var busy = false
    @Published var lastError: String?

    // The pairing QR's ONE-TIME code lives here, not in a view's @State, for two
    // reasons. Preferences re-renders every ~1.5s (the agent poll), and a code held in
    // the view would be re-minted, and the QR would visibly change, on every render.
    // And both pairing surfaces (the "Pair your phone" window and Preferences' "Pair a
    // device" sheet) need the same thing: a code that can still be redeemed.
    //
    // "Stable" used to mean "minted once per presentation". That kept the QR still,
    // and it also kept it dead: a code expires after 5 minutes, works once, and lives
    // only in the serve's memory, so a window left open, a second device, or an update
    // that restarted the serve all left a QR every scan failed on. So a timer now asks
    // the serve every few seconds and replaces the code the moment any of the three
    // has happened (Pairing.codeNeedsRenewal). The QR changes only then.
    @Published var pairInfo: PairingInfo?
    @Published private(set) var pairMinted: Pairing.EnrollCode?
    @Published var pairFailed = false
    var pairCode: String? { pairMinted?.code }
    private var mintingPair = false
    private var pairHolders = 0 // open surfaces showing the code
    private var keepAlive: Timer?
    static let keepAliveEvery: TimeInterval = 5

    /// startPairCode is called by a surface as it starts showing a code. The first
    /// caller mints and starts the keep-alive; later ones share the same code.
    func startPairCode() {
        pairHolders += 1
        if keepAlive == nil {
            let t = Timer(timeInterval: PairStore.keepAliveEvery, repeats: true) { [weak self] _ in
                self?.keepPairCodeLive()
            }
            // .common so it keeps firing while a menu or a slider is being tracked.
            RunLoop.main.add(t, forMode: .common)
            keepAlive = t
        }
        if pairMinted == nil { mintPairCode() }
    }

    /// stopPairCode is the matching call when a surface closes. The last one out
    /// stops the timer and drops the code, so the next open mints a fresh one.
    func stopPairCode() {
        pairHolders = max(0, pairHolders - 1)
        guard pairHolders == 0 else { return }
        keepAlive?.invalidate()
        keepAlive = nil
        pairMinted = nil
        pairInfo = nil
        pairFailed = false
        mintingPair = false
    }

    /// renewPairCode mints a fresh code now: the Refresh button, and a change of
    /// door or tunnel backend. The current code stays on screen until the new one
    /// arrives, so the QR never blinks to a spinner.
    func renewPairCode() { mintPairCode() }

    /// keepPairCodeLive is the timer's tick: ask the serve what changed and mint
    /// again when the code on screen can no longer be trusted to redeem.
    func keepPairCodeLive() {
        if mintingPair { return }
        // Re-read the address too: a backend switch rewrites the tunnel URL, and a
        // QR pointing at the old one fails exactly like an expired code.
        if let p = Pairing.current(), p.url != pairInfo?.url { pairInfo = p }
        guard let tok = token() else { return }
        localServeState(token: tok) { [weak self] state in
            guard let self = self, let state = state else { return } // serve down: next tick
            if Pairing.codeNeedsRenewal(self.pairMinted, boot: state.boot,
                                        newestEnrolledAt: state.newestEnrolledAt, now: Date()) {
                self.mintPairCode()
            }
        }
    }

    private func mintPairCode() {
        if mintingPair { return }
        guard let p = Pairing.current() else {
            pairFailed = pairMinted == nil
            return
        }
        mintingPair = true
        pairInfo = p
        Pairing.mintEnrollCode(token: p.token) { c in
            DispatchQueue.main.async {
                self.mintingPair = false
                if let c = c {
                    self.pairMinted = c
                    self.pairFailed = false
                } else if self.pairMinted == nil {
                    // Keep showing a code that may still work over showing nothing;
                    // the next tick tries again either way.
                    self.pairFailed = true
                }
            }
        }
    }

    /// localServeState reads what decides a code's fate from the local serve: its
    /// boot, and the newest owner enrollment. nil when the serve does not answer,
    /// which is not a reason to mint (that would fail too).
    private func localServeState(token: String,
                                 completion: @escaping ((boot: String?, newestEnrolledAt: Int?)?) -> Void) {
        guard let hu = URL(string: base + "/api/health"),
              let du = URL(string: base + "/api/devices") else { return completion(nil) }
        URLSession.shared.dataTask(with: URLRequest(url: hu, timeoutInterval: 2)) { data, resp, _ in
            guard (resp as? HTTPURLResponse)?.statusCode == 200 else {
                DispatchQueue.main.async { completion(nil) }
                return
            }
            let boot = data.flatMap(Pairing.parseBoot)
            var dreq = URLRequest(url: du, timeoutInterval: 2)
            dreq.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            dreq.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
            URLSession.shared.dataTask(with: dreq) { ddata, _, _ in
                let newest = ddata.flatMap(PairStore.parseDevices)?.map(\.enrolledAt).max()
                DispatchQueue.main.async { completion((boot, newest)) }
            }.resume()
        }.resume()
    }

    private var base: String { "http://127.0.0.1:8765" }

    private func token() -> String? {
        let p = Paths.config("serve-token")
        guard let t = try? String(contentsOfFile: p, encoding: .utf8) else { return nil }
        let trimmed = t.trimmingCharacters(in: .whitespacesAndNewlines)
        DiagLog.registerSecret(trimmed)
        return trimmed.isEmpty ? nil : trimmed
    }

    /// refresh reloads the roster, keeping only OWNER entries (scope != guest).
    func refresh() {
        guard let tok = token(), let url = URL(string: base + "/api/devices") else {
            DispatchQueue.main.async { self.devices = [] }
            return
        }
        var req = URLRequest(url: url, timeoutInterval: 3)
        req.setValue("Bearer \(tok)", forHTTPHeaderField: "Authorization")
        req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
        URLSession.shared.dataTask(with: req) { data, _, _ in
            let parsed = data.flatMap { PairStore.parseDevices($0) } ?? []
            DispatchQueue.main.async { self.devices = parsed }
        }.resume()
    }

    /// parseDevices decodes GET /api/devices, dropping guest entries. Pure —
    /// unit-tested against the wire shape.
    static func parseDevices(_ data: Data) -> [PairedDevice]? {
        guard let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let rows = obj["devices"] as? [[String: Any]] else { return nil }
        return rows.compactMap { r in
            if (r["scope"] as? String) == "guest" { return nil }
            return PairedDevice(id: r["id"] as? String ?? "",
                                name: r["name"] as? String ?? "",
                                enrolledAt: r["enrolledAt"] as? Int ?? 0,
                                lastSeen: r["lastSeen"] as? Int ?? 0,
                                platform: r["platform"] as? String ?? "",
                                lastIP: r["lastIP"] as? String ?? "",
                                nameIsCustom: r["nameIsCustom"] as? Bool ?? false)
        }
    }

    /// Renaming changes a roster label only. Keep the editor open on any failure.
    func rename(_ id: String, name: String, completion: @escaping (Bool) -> Void) {
        guard let tok = token(), let url = URL(string: base + "/api/devices/rename") else {
            completion(false); return
        }
        busy = true
        var req = URLRequest(url: url, timeoutInterval: 5)
        req.httpMethod = "POST"
        req.setValue("Bearer \(tok)", forHTTPHeaderField: "Authorization")
        req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = try? JSONSerialization.data(withJSONObject: ["id": id, "name": name])
        URLSession.shared.dataTask(with: req) { data, resp, _ in
            let ok = Self.renameSucceeded(data, status: (resp as? HTTPURLResponse)?.statusCode, id: id)
            DispatchQueue.main.async {
                self.busy = false
                if ok { self.refresh() }
                completion(ok)
            }
        }.resume()
    }

    static func renameSucceeded(_ data: Data?, status: Int?, id: String) -> Bool {
        guard status == 200, let data,
              let result = try? JSONSerialization.jsonObject(with: data) as? [String: String] else { return false }
        return result["id"] == id && !(result["name"] ?? "").isEmpty
    }

    /// revoke drops one device (effective immediately), then reloads.
    func revoke(_ id: String) {
        guard let tok = token(), let url = URL(string: base + "/api/devices/revoke") else {
            lastError = L10n.shared.tr("Local gtmux service is unavailable.", "本地 gtmux 服务不可用。")
            return
        }
        busy = true
        lastError = nil
        var req = URLRequest(url: url, timeoutInterval: 3)
        req.httpMethod = "POST"
        req.setValue("Bearer \(tok)", forHTTPHeaderField: "Authorization")
        req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = try? JSONSerialization.data(withJSONObject: ["id": id])
        URLSession.shared.dataTask(with: req) { _, resp, err in
            let code = (resp as? HTTPURLResponse)?.statusCode ?? 0
            DispatchQueue.main.async {
                self.busy = false
                if err != nil || code < 200 || code >= 300 {
                    self.lastError = L10n.shared.tr("Could not revoke device. Please try again.", "撤销设备失败，请重试。")
                }
                self.refresh()
            }
        }.resume()
    }
}

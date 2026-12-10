import AppKit
import Foundation
import SwiftUI

struct RemoteServerSummary: Identifiable, Decodable, Equatable {
    let id: String
    let name: String
    let url: String
    let probed: Bool?
    let online: Bool?
    let waiting: Int?
    let working: Int?
    let idle: Int?
    let total: Int?
    let error: String?
}

struct RemotesListPayload: Decodable, Equatable {
    struct LocalInfo: Decodable, Equatable {
        let name: String
        let host: String?
    }
    let local: LocalInfo
    let remotes: [RemoteServerSummary]
}

/// Pure consumer of local `gtmux serve`'s owner-only `/api/remotes` and
/// `/api/remote/<id>/api/agents` endpoints. Stays hidden on single-machine
/// setups (zero paired remotes) and never reads or stores remote credentials.
final class RemoteServersStore: ObservableObject {
    static let shared = RemoteServersStore()

    @Published var localName: String = ""
    @Published var remotes: [RemoteServerSummary] = []
    @Published var selectedID: String? = nil // nil = This Mac
    @Published var remoteAgents: [Agent] = []
    @Published var remoteLoading: Bool = false
    @Published var remoteError: String? = nil

    private var backgroundTimer: Timer?

    var hasRemotes: Bool { !remotes.isEmpty }
    var isViewingRemote: Bool { selectedID != nil }
    var selectedRemote: RemoteServerSummary? {
        guard let id = selectedID else { return nil }
        return remotes.first(where: { $0.id == id })
    }
    var totalRemoteWaiting: Int {
        remotes.reduce(0) { acc, r in
            acc + ((r.online == true) ? (r.waiting ?? 0) : 0)
        }
    }
    var otherServersWaiting: Int {
        remotes.reduce(0) { acc, r in
            guard r.id != selectedID, r.online == true else { return acc }
            return acc + (r.waiting ?? 0)
        }
    }

    static func decodeRemotes(_ data: Data) -> RemotesListPayload? {
        try? JSONDecoder().decode(RemotesListPayload.self, from: data)
    }

    private struct OptionsEnvelope: Decodable {
        let options: [ReplyOption]?
    }

    static func decodeOptions(_ data: Data) -> [ReplyOption] {
        if let env = try? JSONDecoder().decode(OptionsEnvelope.self, from: data), let opts = env.options {
            return opts
        }
        if let raw = try? JSONDecoder().decode([ReplyOption].self, from: data) {
            return raw
        }
        return []
    }

    static func agentsURL(baseURL: URL, remoteID: String) -> URL? {
        let encoded = remoteID.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? remoteID
        return URL(string: baseURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            + "/api/remote/\(encoded)/api/agents")
    }

    static func optionsURL(baseURL: URL, remoteID: String, paneID: String) -> URL? {
        let encoded = remoteID.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? remoteID
        var comps = URLComponents(string: baseURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            + "/api/remote/\(encoded)/api/options")
        comps?.queryItems = [URLQueryItem(name: "id", value: paneID)]
        return comps?.url
    }

    static func sendURL(baseURL: URL, remoteID: String) -> URL? {
        let encoded = remoteID.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? remoteID
        return URL(string: baseURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            + "/api/remote/\(encoded)/api/send")
    }

    static func ghosttyAttachArgs(gtmuxPath: String, remoteURL: String, paneID: String) -> [String] {
        ["-na", "Ghostty", "--args", "-e", gtmuxPath, "attach", remoteURL, paneID]
    }

    static func webPaneURL(baseURL: URL, remoteID: String, paneID: String?, enrollCode: String? = nil) -> URL? {
        var comps = URLComponents(url: baseURL, resolvingAgainstBaseURL: false)
        comps?.path = "/"
        comps?.queryItems = [URLQueryItem(name: "server", value: remoteID)]
        var fragParts: [String] = []
        if let code = enrollCode, !code.isEmpty {
            let encodedCode = code.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? code
            fragParts.append("c=\(encodedCode)")
        }
        if let pane = paneID, !pane.isEmpty {
            let encoded = pane.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? pane
            fragParts.append("pane=\(encoded)")
        }
        if !fragParts.isEmpty {
            comps?.percentEncodedFragment = fragParts.joined(separator: "&")
        }
        return comps?.url
    }

    static func sortAgents(_ agents: [Agent]) -> [Agent] {
        func rank(_ a: Agent) -> Int {
            if a.state == .waiting { return 0 }
            if a.errored { return 1 }
            if a.state == .working { return 2 }
            return 3
        }
        return agents.enumerated().sorted { lhs, rhs in
            let rl = rank(lhs.element), rr = rank(rhs.element)
            if rl != rr { return rl < rr }
            return lhs.offset < rhs.offset
        }.map(\.element)
    }

    static func attachCommand(remoteURL: String, paneID: String) -> String {
        let safeURL = remoteURL.replacingOccurrences(of: "'", with: "'\\''")
        let safePane = paneID.replacingOccurrences(of: "'", with: "'\\''")
        return "gtmux attach '\(safeURL)' '\(safePane)'"
    }

    func applyPayload(_ payload: RemotesListPayload) {
        localName = payload.local.name
        remotes = payload.remotes
        if let id = selectedID, !payload.remotes.contains(where: { $0.id == id }) {
            selectedID = nil
            remoteAgents = []
            remoteError = nil
        }
    }

    func select(_ id: String?) {
        if selectedID == id {
            if id != nil { refreshSelectedRemoteAgents() }
            return
        }
        selectedID = id
        remoteAgents = []
        remoteError = nil
        if id != nil {
            refreshSelectedRemoteAgents()
        }
    }

    func startBackgroundPolling() {
        refreshList(probe: true)
        guard backgroundTimer == nil else { return }
        backgroundTimer = Timer.scheduledTimer(withTimeInterval: 30, repeats: true) { [weak self] _ in
            guard let self else { return }
            self.refreshList(probe: self.hasRemotes)
        }
    }

    func stopBackgroundPolling() {
        backgroundTimer?.invalidate()
        backgroundTimer = nil
    }

    func refreshList(probe: Bool = true) {
        DispatchQueue.global(qos: .utility).async {
            guard let ep = RadarSnapshotReader.currentServeEndpoint() else { return }
            let suffix = probe ? "/api/remotes?probe=1" : "/api/remotes"
            guard let url = URL(string: ep.baseURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/")) + suffix) else { return }
            var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 9.0)
            req.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
            req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
            let data = Self.fetchSync(req, timeout: 9.5)
            guard let data, let payload = Self.decodeRemotes(data) else { return }
            DispatchQueue.main.async {
                self.applyPayload(payload)
                if self.selectedID != nil {
                    self.refreshSelectedRemoteAgents()
                }
            }
        }
    }

    func refreshSelectedRemoteAgents() {
        guard let id = selectedID else { return }
        DispatchQueue.main.async {
            self.remoteLoading = true
            self.remoteError = nil
        }
        DispatchQueue.global(qos: .userInitiated).async {
            guard let ep = RadarSnapshotReader.currentServeEndpoint(),
                  let url = Self.agentsURL(baseURL: ep.baseURL, remoteID: id) else {
                DispatchQueue.main.async {
                    guard self.selectedID == id else { return }
                    self.remoteLoading = false
                    self.remoteError = "local serve unavailable"
                }
                return
            }
            var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 9.0)
            req.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
            req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
            let data = Self.fetchSync(req, timeout: 9.5)
            let decoded = data.flatMap { try? JSONDecoder().decode([Agent].self, from: $0) }
            DispatchQueue.main.async {
                guard self.selectedID == id else { return }
                self.remoteLoading = false
                if let agents = decoded {
                    self.remoteAgents = Self.sortAgents(agents)
                    self.remoteError = nil
                } else {
                    self.remoteError = "unreachable"
                }
            }
        }
    }

    func fetchRemoteOptions(remoteID: String, paneID: String) async -> [ReplyOption] {
        await Task.detached(priority: .userInitiated) {
            guard let ep = RadarSnapshotReader.currentServeEndpoint(),
                  let url = Self.optionsURL(baseURL: ep.baseURL, remoteID: remoteID, paneID: paneID) else { return [] }
            var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 9.0)
            req.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
            req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
            guard let data = Self.fetchSync(req, timeout: 9.5) else { return [] }
            return Self.decodeOptions(data)
        }.value
    }

    func sendRemoteOption(paneID: String, option: Int) {
        guard let id = selectedID else { return }
        DispatchQueue.global(qos: .userInitiated).async {
            guard let ep = RadarSnapshotReader.currentServeEndpoint(),
                  let url = Self.sendURL(baseURL: ep.baseURL, remoteID: id) else { return }
            var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 9.0)
            req.httpMethod = "POST"
            req.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
            let payload: [String: Any] = ["id": paneID, "text": "\(option)", "enter": false]
            req.httpBody = try? JSONSerialization.data(withJSONObject: payload)
            _ = Self.fetchSync(req, timeout: 9.5)
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.6) {
                self.refreshSelectedRemoteAgents()
                self.refreshList(probe: true)
            }
        }
    }

    func openInWeb(paneID: String?) {
        guard let id = selectedID,
              let ep = RadarSnapshotReader.currentServeEndpoint() else { return }
        // Mint a short-lived single-use enroll code instead of placing the master token in a browser URL.
        Pairing.mintEnrollCode(token: ep.token, baseURL: ep.baseURL) { code in
            DispatchQueue.main.async {
                guard let url = Self.webPaneURL(
                    baseURL: ep.baseURL,
                    remoteID: id,
                    paneID: paneID,
                    enrollCode: code?.code
                ) else { return }
                NSWorkspace.shared.open(url)
            }
        }
    }

    func openInTerminal(paneID: String) {
        guard let remote = selectedRemote else { return }
        let fm = FileManager.default
        let home = fm.homeDirectoryForCurrentUser.path
        let candidates = [
            "\(home)/.local/bin/gtmux",
            "/opt/homebrew/bin/gtmux",
            "/usr/local/bin/gtmux",
            Bundle.main.executableURL?.deletingLastPathComponent().appendingPathComponent("gtmux").path ?? "",
        ]
        let gtmuxBin = candidates.first(where: { !$0.isEmpty && fm.isExecutableFile(atPath: $0) }) ?? "gtmux"
        if fm.fileExists(atPath: "/Applications/Ghostty.app") || fm.fileExists(atPath: "\(home)/Applications/Ghostty.app") {
            let p = Process()
            p.executableURL = URL(fileURLWithPath: "/usr/bin/open")
            p.arguments = Self.ghosttyAttachArgs(gtmuxPath: gtmuxBin, remoteURL: remote.url, paneID: paneID)
            try? p.run()
            return
        }
        let cmd = Self.attachCommand(remoteURL: remote.url, paneID: paneID)
        let escaped = cmd.replacingOccurrences(of: "\\", with: "\\\\").replacingOccurrences(of: "\"", with: "\\\"")
        let script: String
        if fm.fileExists(atPath: "/Applications/iTerm.app") {
            script = "tell application \"iTerm\"\nactivate\ncreate window with default profile command \"\(escaped)\"\nend tell"
        } else {
            script = "tell application \"Terminal\"\nactivate\ndo script \"\(escaped)\"\nend tell"
        }
        let p = Process()
        p.executableURL = URL(fileURLWithPath: "/usr/bin/osascript")
        p.arguments = ["-e", script]
        try? p.run()
    }

    func copyAttachCommand(paneID: String) {
        guard let remote = selectedRemote else { return }
        let cmd = Self.attachCommand(remoteURL: remote.url, paneID: paneID)
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(cmd, forType: .string)
    }

    private static func fetchSync(_ req: URLRequest, timeout: TimeInterval) -> Data? {
        let sem = DispatchSemaphore(value: 0)
        var out: Data?
        let cfg = URLSessionConfiguration.ephemeral
        cfg.connectionProxyDictionary = [:]
        cfg.urlCache = nil
        cfg.httpCookieStorage = nil
        let session = URLSession(configuration: cfg)
        let task = session.dataTask(with: req) { data, resp, _ in
            if let http = resp as? HTTPURLResponse, http.statusCode == 200 {
                out = data
            }
            sem.signal()
        }
        task.resume()
        if sem.wait(timeout: .now() + timeout) != .success {
            task.cancel()
            session.invalidateAndCancel()
            return nil
        }
        session.finishTasksAndInvalidate()
        return out
    }
}

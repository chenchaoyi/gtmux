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

    var hasRemotes: Bool { !remotes.isEmpty }
    var isViewingRemote: Bool { selectedID != nil }
    var selectedRemote: RemoteServerSummary? {
        guard let id = selectedID else { return nil }
        return remotes.first(where: { $0.id == id })
    }

    static func decodeRemotes(_ data: Data) -> RemotesListPayload? {
        try? JSONDecoder().decode(RemotesListPayload.self, from: data)
    }

    static func agentsURL(baseURL: URL, remoteID: String) -> URL? {
        let encoded = remoteID.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? remoteID
        return URL(string: baseURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
            + "/api/remote/\(encoded)/api/agents")
    }

    static func webPaneURL(baseURL: URL, remoteID: String, paneID: String?, ownerToken: String? = nil) -> URL? {
        var comps = URLComponents(url: baseURL, resolvingAgainstBaseURL: false)
        comps?.path = "/"
        comps?.queryItems = [URLQueryItem(name: "server", value: remoteID)]
        var fragParts: [String] = []
        if let tok = ownerToken, !tok.isEmpty {
            let encodedTok = tok.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? tok
            fragParts.append("t=\(encodedTok)")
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

    func refreshList(probe: Bool = true) {
        DispatchQueue.global(qos: .utility).async {
            guard let ep = RadarSnapshotReader.currentServeEndpoint() else { return }
            let suffix = probe ? "/api/remotes?probe=1" : "/api/remotes"
            guard let url = URL(string: ep.baseURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/")) + suffix) else { return }
            var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 5.5)
            req.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
            req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
            let data = Self.fetchSync(req, timeout: 6.0)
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
            var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 6.0)
            req.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
            req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
            let data = Self.fetchSync(req, timeout: 6.5)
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

    func openInWeb(paneID: String?) {
        guard let id = selectedID,
              let ep = RadarSnapshotReader.currentServeEndpoint(),
              let url = Self.webPaneURL(baseURL: ep.baseURL, remoteID: id, paneID: paneID, ownerToken: ep.token) else { return }
        NSWorkspace.shared.open(url)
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

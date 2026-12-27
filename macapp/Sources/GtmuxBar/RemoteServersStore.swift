import AppKit
import Foundation
import SwiftUI

/// The local owner API accepts #c= links. #code=, #g= and #t= grant guest
/// access and must never be converted to owner credentials.
struct RemotePairingLink: Equatable {
    let address: String
    let code: String

    var target: String { address + "/#c=" + code }

    static func address(_ text: String, allowBare: Bool = true) -> String? {
        let raw = text.trimmingCharacters(in: .whitespacesAndNewlines)
        let bare = !raw.contains("://")
        guard !raw.isEmpty, raw.count <= 512, !bare || allowBare,
              !raw.contains(where: { $0.isWhitespace || $0 == "\\" }),
              var parts = URLComponents(string: bare ? "http://" + raw : raw, encodingInvalidCharacters: false),
              let scheme = parts.scheme?.lowercased(), ["https", "http"].contains(scheme),
              let host = parts.host, !host.isEmpty, parts.percentEncodedHost?.contains("%") == false,
              parts.user == nil, parts.password == nil, parts.query == nil, parts.fragment == nil,
              parts.port.map({ (1...65535).contains($0) }) ?? true else { return nil }
        guard let authority = raw.components(separatedBy: "://").last?.split(separator: "/").first,
              !authority.hasSuffix(":") else { return nil }
        parts.scheme = scheme
        parts.host = host.lowercased()
        if allowBare && scheme == "http" && !host.contains(":") && parts.port == nil { parts.port = 8765 }
        var path = parts.percentEncodedPath
        while path.last == "/" { path.removeLast() }
        parts.percentEncodedPath = path
        return parts.url?.absoluteString
    }

    init?(_ text: String) {
        let raw = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let parts = URLComponents(string: raw, encodingInvalidCharacters: false) else { return nil }
        let base: String
        let value: String
        if parts.scheme?.lowercased() == "gtmux" {
            guard parts.host == "pair", parts.user == nil, parts.password == nil, parts.port == nil,
                  parts.fragment == nil, parts.path.isEmpty || parts.path == "/",
                  let items = parts.queryItems, items.count == 2,
                  let url = items.first(where: { $0.name == "url" })?.value,
                  let c = items.first(where: { $0.name == "c" })?.value else { return nil }
            base = url
            value = c
        } else {
            guard let fragment = parts.percentEncodedFragment, fragment.hasPrefix("c=") else { return nil }
            base = String(raw.prefix { $0 != "#" })
            value = String(fragment.dropFirst(2))
        }
        guard let address = Self.address(base, allowBare: false),
              RemoteServersStore.isLikelyPairingCode(value), value == value.trimmingCharacters(in: .whitespacesAndNewlines)
        else { return nil }
        self.address = address
        code = value
    }
}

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

enum AddRemoteError: Error, Equatable {
    case localServeUnavailable
    case invalidInput
    case invalidCode, remoteUnavailable, accessDenied, saveFailed
    case serverError(String)
    case networkError

    func localizedMessage(_ l10n: L10n) -> String {
        switch self {
        case .localServeUnavailable:
            return l10n.tr("Local gtmux serve is not running.", "本机 gtmux serve 未运行。")
        case .invalidInput:
            return l10n.tr("Enter a pairing link, or a server address with a pairing code or token.",
                           "请粘贴配对链接，或填写服务器地址和配对码或令牌。")
        case .invalidCode:
            return l10n.tr("Code invalid or expired. Get a new pairing link on the other computer.",
                           "配对码无效或已过期。请在另一台电脑上重新获取配对链接。")
        case .remoteUnavailable:
            return l10n.tr("Check the network and make sure gtmux is running on the other computer.",
                           "请检查网络，并确认另一台电脑上的 gtmux 正在运行。")
        case .accessDenied:
            return l10n.tr("Use a new pairing link from the host. Guest access is not enough.",
                           "请在目标电脑上获取新的配对链接，访客权限无法添加服务器。")
        case .saveFailed:
            return l10n.tr("Couldn’t save the server. Check local storage and get a fresh pairing link.",
                           "未能保存服务器。请检查本机存储空间，再获取新的配对链接。")
        case .serverError(let msg):
            return msg
        case .networkError:
            return l10n.tr("Could not reach local gtmux serve. Please try again.",
                           "无法连接本机 gtmux serve，请重试。")
        }
    }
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
    private var listGeneration: UInt64 = 0
    private var remoteAgentsGeneration: UInt64 = 0
    private let endpointProvider: () -> (baseURL: URL, token: String)?
    private let asyncFetcher: (URLRequest) async -> Data?
    private let asyncHTTPFetcher: (URLRequest) async -> (Data, Int)?

    init(
        endpointProvider: @escaping () -> (baseURL: URL, token: String)? = { RadarSnapshotReader.currentServeEndpoint() },
        asyncFetcher: @escaping (URLRequest) async -> Data? = { await RemoteServersStore.fetchAsync($0) },
        asyncHTTPFetcher: @escaping (URLRequest) async -> (Data, Int)? = { await RemoteServersStore.fetchHTTPAsync($0) }
    ) {
        self.endpointProvider = endpointProvider
        self.asyncFetcher = asyncFetcher
        self.asyncHTTPFetcher = asyncHTTPFetcher
    }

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

    static func remotesURL(baseURL: URL, deleteID: String? = nil) -> URL? {
        let base = baseURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard var comps = URLComponents(string: base + "/api/remotes") else { return nil }
        if let deleteID, !deleteID.isEmpty {
            comps.queryItems = [URLQueryItem(name: "id", value: deleteID)]
        }
        return comps.url
    }

    static func isLikelyPairingCode(_ secret: String) -> Bool {
        let trimmed = secret.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return false }
        if trimmed.range(of: #"^[0-9A-Za-z]{4}-?[0-9A-Za-z]{4}$"#, options: .regularExpression) != nil {
            return true
        }
        if trimmed.range(of: #"^[0-9a-fA-F]{16}$"#, options: .regularExpression) != nil {
            return true
        }
        return false
    }

    /// Builds the JSON payload for local `POST /api/remotes`. Complete pairing
    /// links omit the separate secret; otherwise short codes map to `code` and
    /// longer credentials map to `token`.
    static func makeAddRemoteBody(target: String, secret: String, name: String, useToken: Bool = false) -> [String: String] {
        let cleanTarget = target.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanSecret = secret.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanName = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let link = RemotePairingLink(cleanTarget)
        var body: [String: String] = ["target": link?.target ?? cleanTarget]
        if link == nil, !cleanSecret.isEmpty {
            if !useToken && isLikelyPairingCode(cleanSecret) {
                body["code"] = cleanSecret
            } else {
                body["token"] = cleanSecret
            }
        }
        if !cleanName.isEmpty {
            body["name"] = cleanName
        }
        return body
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
        return agents.sorted { l, r in
            let rl = rank(l), rr = rank(r)
            if rl != rr { return rl < rr }
            switch rl {
            case 0, 2:
                let cmp = l.primary.localizedCaseInsensitiveCompare(r.primary)
                if cmp != .orderedSame { return cmp == .orderedAscending }
                return l.id < r.id
            case 1:
                if l.since != r.since { return l.since > r.since }
                return l.id < r.id
            default:
                if l.needsReview != r.needsReview { return l.needsReview }
                if l.needsReview {
                    let a = l.reviewAt ?? l.since
                    let b = r.reviewAt ?? r.since
                    if a != b { return a > b }
                }
                if l.since != r.since { return l.since > r.since }
                return l.id < r.id
            }
        }
    }

    static func shellEscapeSingleQuoted(_ value: String) -> String {
        "'" + value.replacingOccurrences(of: "'", with: "'\\''") + "'"
    }

    static func isValidPaneID(_ paneID: String) -> Bool {
        guard paneID.hasPrefix("%"), paneID.count >= 2 else { return false }
        return paneID.dropFirst().allSatisfy { $0.isASCII && $0.isNumber }
    }

    static func isValidRemoteURL(_ remoteURL: String) -> Bool {
        guard !remoteURL.isEmpty else { return false }
        if remoteURL.unicodeScalars.contains(where: { $0.value < 0x20 || $0.value == 0x7F }) {
            return false
        }
        guard let comps = URLComponents(string: remoteURL),
              let scheme = comps.scheme?.lowercased(),
              scheme == "http" || scheme == "https",
              let host = comps.host, !host.isEmpty else {
            return false
        }
        return true
    }

    static func attachCommand(remoteURL: String, paneID: String, gtmuxBin: String? = nil) -> String? {
        guard isValidRemoteURL(remoteURL), isValidPaneID(paneID) else { return nil }
        let executable: String
        if let bin = gtmuxBin, !bin.isEmpty {
            if bin.unicodeScalars.contains(where: { $0.value < 0x20 || $0.value == 0x7F }) {
                return nil
            }
            executable = shellEscapeSingleQuoted(bin)
        } else {
            executable = "gtmux"
        }
        return "\(executable) attach \(shellEscapeSingleQuoted(remoteURL)) \(shellEscapeSingleQuoted(paneID))"
    }

    static func osascriptArguments(command: String, useITerm: Bool) -> [String] {
        let script: String
        if useITerm {
            script = """
            on run argv
              set cmd to item 1 of argv
              tell application "iTerm"
                activate
                create window with default profile command cmd
              end tell
            end run
            """
        } else {
            script = """
            on run argv
              set cmd to item 1 of argv
              tell application "Terminal"
                activate
                do script cmd
              end tell
            end run
            """
        }
        return ["-e", script, "--", command]
    }

    func applyPayload(_ payload: RemotesListPayload) {
        localName = payload.local.name
        remotes = payload.remotes
        if let id = selectedID, !payload.remotes.contains(where: { $0.id == id }) {
            remoteAgentsGeneration &+= 1
            selectedID = nil
            remoteAgents = []
            remoteLoading = false
            remoteError = nil
        }
    }

    func select(_ id: String?) {
        if selectedID == id {
            if id != nil { refreshSelectedRemoteAgents() }
            return
        }
        remoteAgentsGeneration &+= 1
        selectedID = id
        remoteAgents = []
        remoteLoading = false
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

    @discardableResult
    func refreshList(probe: Bool = true) -> Task<Void, Never> {
        Task { @MainActor [weak self] in
            guard let self else { return }
            let generation = self.listGeneration
            let endpoint = self.endpointProvider
            guard let ep = await Task.detached(priority: .utility, operation: { endpoint() }).value else { return }
            let suffix = probe ? "/api/remotes?probe=1" : "/api/remotes"
            guard let url = URL(string: ep.baseURL.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/")) + suffix) else { return }
            var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 9.0)
            req.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
            req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
            guard let data = await self.asyncFetcher(req), let payload = Self.decodeRemotes(data),
                  self.listGeneration == generation else { return }
            self.applyPayload(payload)
            if self.selectedID != nil { self.refreshSelectedRemoteAgents() }
        }
    }

    func refreshSelectedRemoteAgents() {
        let startRefresh: () -> Void = { [self] in
            guard let id = self.selectedID else { return }
            self.remoteAgentsGeneration &+= 1
            let generation = self.remoteAgentsGeneration
            self.remoteLoading = true
            self.remoteError = nil
            let endpointProvider = self.endpointProvider
            let asyncFetcher = self.asyncFetcher
            Task { [weak self] in
                guard let self else { return }
                guard let ep = endpointProvider(),
                      let url = Self.agentsURL(baseURL: ep.baseURL, remoteID: id) else {
                    await MainActor.run {
                        guard self.selectedID == id, self.remoteAgentsGeneration == generation else { return }
                        self.remoteLoading = false
                        self.remoteError = "local serve unavailable"
                    }
                    return
                }
                var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 9.0)
                req.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
                req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
                let data = await asyncFetcher(req)
                let decoded = data.flatMap { try? JSONDecoder().decode([Agent].self, from: $0) }
                await MainActor.run {
                    guard self.selectedID == id, self.remoteAgentsGeneration == generation else { return }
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
        if Thread.isMainThread {
            startRefresh()
        } else {
            DispatchQueue.main.async(execute: startRefresh)
        }
    }

    func fetchRemoteOptions(remoteID: String, paneID: String) async -> [ReplyOption] {
        guard let ep = endpointProvider(),
              let url = Self.optionsURL(baseURL: ep.baseURL, remoteID: remoteID, paneID: paneID) else { return [] }
        var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 9.0)
        req.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
        req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
        guard let data = await asyncFetcher(req) else { return [] }
        return Self.decodeOptions(data)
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
        guard let remote = selectedRemote,
              Self.isValidRemoteURL(remote.url),
              Self.isValidPaneID(paneID) else { return }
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
        guard let cmd = Self.attachCommand(remoteURL: remote.url, paneID: paneID, gtmuxBin: gtmuxBin) else { return }
        let useITerm = fm.fileExists(atPath: "/Applications/iTerm.app")
        let p = Process()
        p.executableURL = URL(fileURLWithPath: "/usr/bin/osascript")
        p.arguments = Self.osascriptArguments(command: cmd, useITerm: useITerm)
        try? p.run()
    }

    func copyAttachCommand(paneID: String) {
        guard let remote = selectedRemote,
              let cmd = Self.attachCommand(remoteURL: remote.url, paneID: paneID) else { return }
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(cmd, forType: .string)
    }

    private struct AddRemoteEnvelope: Decodable {
        let remote: RemoteServerSummary?
        let error: String?
    }

    private struct ErrorEnvelope: Decodable {
        let error: String?
    }

    func addRemote(target: String, secret: String, name: String, useToken: Bool = false) async -> Result<RemoteServerSummary, AddRemoteError> {
        let body = Self.makeAddRemoteBody(target: RemotePairingLink.address(target) ?? target, secret: secret, name: name, useToken: useToken)
        guard let cleanTarget = body["target"], !cleanTarget.isEmpty else {
            return .failure(.invalidInput)
        }
        if RemotePairingLink(cleanTarget) == nil {
            guard RemotePairingLink.address(cleanTarget) != nil, body["code"] != nil || body["token"] != nil else {
                return .failure(.invalidInput)
            }
        }
        guard let ep = endpointProvider(),
              let url = Self.remotesURL(baseURL: ep.baseURL),
              let encoded = try? JSONSerialization.data(withJSONObject: body) else {
            return .failure(.localServeUnavailable)
        }
        var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 15.0)
        req.httpMethod = "POST"
        req.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
        req.httpBody = encoded

        guard let (data, status) = await asyncHTTPFetcher(req) else {
            return .failure(.networkError)
        }
        let decoded = try? JSONDecoder().decode(AddRemoteEnvelope.self, from: data)
        if status == 200, let summary = decoded?.remote {
            await MainActor.run {
                // A previous probe may still contain the pre-pairing list.
                listGeneration &+= 1
                if let index = remotes.firstIndex(where: { $0.id == summary.id }) {
                    remotes[index] = summary
                } else {
                    remotes.append(summary)
                }
                refreshList(probe: true)
            }
            return .success(summary)
        }
        // The current server wraps upstream enroll errors in HTTP 502. Never
        // render the response text: it may include a URL or a credential.
        if status == 502, decoded?.error?.hasPrefix("enroll: HTTP 401 ") == true {
            return .failure(.invalidCode)
        }
        switch status {
        case 400: return .failure(.invalidInput)
        case 403: return .failure(.accessDenied)
        case 500: return .failure(.saveFailed)
        default: return .failure(.remoteUnavailable)
        }
    }

    func removeRemote(id: String) async -> Result<Void, AddRemoteError> {
        let cleanID = id.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanID.isEmpty else { return .failure(.invalidInput) }
        guard let ep = endpointProvider(),
              let url = Self.remotesURL(baseURL: ep.baseURL, deleteID: cleanID) else {
            return .failure(.localServeUnavailable)
        }
        var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 10.0)
        req.httpMethod = "DELETE"
        req.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
        req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")

        guard let (data, status) = await asyncHTTPFetcher(req) else {
            return .failure(.networkError)
        }
        if status == 200 {
            await MainActor.run {
                listGeneration &+= 1
                refreshList(probe: true)
            }
            return .success(())
        }
        let decoded = try? JSONDecoder().decode(ErrorEnvelope.self, from: data)
        let msg = decoded?.error?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        return .failure(.serverError(msg.isEmpty ? "HTTP \(status)" : msg))
    }

    static func fetchHTTPAsync(_ req: URLRequest) async -> (Data, Int)? {
        let cfg = URLSessionConfiguration.ephemeral
        cfg.connectionProxyDictionary = [:]
        cfg.urlCache = nil
        cfg.httpCookieStorage = nil
        let session = URLSession(configuration: cfg)
        defer { session.finishTasksAndInvalidate() }
        do {
            let (data, resp) = try await session.data(for: req)
            guard let http = resp as? HTTPURLResponse else { return nil }
            return (data, http.statusCode)
        } catch {
            return nil
        }
    }

    static func fetchAsync(_ req: URLRequest) async -> Data? {
        let cfg = URLSessionConfiguration.ephemeral
        cfg.connectionProxyDictionary = [:]
        cfg.urlCache = nil
        cfg.httpCookieStorage = nil
        let session = URLSession(configuration: cfg)
        defer { session.finishTasksAndInvalidate() }
        do {
            let (data, resp) = try await session.data(for: req)
            guard let http = resp as? HTTPURLResponse, http.statusCode == 200 else { return nil }
            return data
        } catch {
            return nil
        }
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

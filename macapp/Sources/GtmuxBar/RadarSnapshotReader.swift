import Foundation

/// Periodic readers share serve's existing HTTP snapshots when available.
/// Non-serve reads and a missing/failed local service keep the same standalone
/// CLI behavior.
final class RadarSnapshotReader: @unchecked Sendable {
    static let shared = RadarSnapshotReader(
        readHTTPPath: { localSnapshot(path: $0) },
        readCLI: { GtmuxCLI.capturePoll($0) }
    )
    private let readHTTPPath: (String) -> Data?
    private let readCLI: ([String]) -> Data?
    private let now: () -> Date
    private let lock = NSLock()
    private var retryAfterByPath: [String: Date] = [:]

    /// Legacy single-endpoint initializer (routes only `agents --json` to HTTP).
    convenience init(readHTTP: @escaping () -> Data?, readCLI: @escaping ([String]) -> Data?,
                     now: @escaping () -> Date = Date.init) {
        self.init(
            readHTTPPath: { path in path == "api/agents" ? readHTTP() : nil },
            readCLI: readCLI,
            now: now
        )
    }

    init(readHTTPPath: @escaping (String) -> Data?, readCLI: @escaping ([String]) -> Data?,
         now: @escaping () -> Date = Date.init) {
        self.readHTTPPath = readHTTPPath
        self.readCLI = readCLI
        self.now = now
    }

    func capture(_ args: [String]) -> Data? {
        guard let path = Self.endpointPath(for: args) else { return readCLI(args) }
        if path == "api/agents" {
            if let data = readValidatedHTTP(path: path, validate: { (try? JSONDecoder().decode([Agent].self, from: $0)) != nil }) {
                return data
            }
            return readCLI(args)
        }
        return readCLI(args)
    }

    /// Reads and decodes the live agent snapshot once (avoiding double JSON
    /// decoding between local serve validation and AgentStore publication).
    func captureAgents() -> [Agent]? {
        if let decoded: [Agent] = readDecodedHTTP(path: "api/agents") {
            return decoded
        }
        guard let data = readCLI(["agents", "--json"]) else { return nil }
        return try? JSONDecoder().decode([Agent].self, from: data)
    }

    /// Reads and decodes the machine resource snapshot via local serve
    /// `GET /api/resource`, falling back to `gtmux resource --json`.
    func captureResource() -> ResourceReport? {
        if let decoded: ResourceReport = readDecodedHTTP(path: "api/resource") {
            return decoded
        }
        guard let data = readCLI(["resource", "--json"]) else { return nil }
        return try? JSONDecoder().decode(ResourceReport.self, from: data)
    }

    /// Reads and decodes server-mode status via local serve `GET /api/awake`,
    /// falling back to `gtmux awake --json`.
    func captureAwake() -> ServerModeStatus? {
        if let decoded: ServerModeStatus = readDecodedHTTP(path: "api/awake") {
            return decoded
        }
        guard let data = readCLI(["awake", "--json"]) else { return nil }
        return try? JSONDecoder().decode(ServerModeStatus.self, from: data)
    }

    private static func endpointPath(for args: [String]) -> String? {
        switch args {
        case ["agents", "--json"]: return "api/agents"
        default: return nil
        }
    }

    private func mayTryHTTP(path: String) -> Bool {
        lock.lock()
        let allowed = now() >= (retryAfterByPath[path] ?? Date.distantPast)
        lock.unlock()
        return allowed
    }

    private func backoffHTTP(path: String) {
        lock.lock()
        retryAfterByPath[path] = now().addingTimeInterval(10)
        lock.unlock()
    }

    private func readValidatedHTTP(path: String, validate: (Data) -> Bool) -> Data? {
        guard mayTryHTTP(path: path) else { return nil }
        if let data = readHTTPPath(path), validate(data) {
            return data
        }
        backoffHTTP(path: path)
        return nil
    }

    private func readDecodedHTTP<T: Decodable>(path: String) -> T? {
        guard mayTryHTTP(path: path) else { return nil }
        if let data = readHTTPPath(path), let decoded = try? JSONDecoder().decode(T.self, from: data) {
            return decoded
        }
        backoffHTTP(path: path)
        return nil
    }

    static func serveEndpoint(status: Data?, token: String?, now: Date = Date()) -> (baseURL: URL, token: String)? {
        guard let status,
              let root = try? JSONSerialization.jsonObject(with: status) as? [String: Any],
              let state = root["state"] as? String, state == "running",
              let updated = root["updated"] as? String, let at = TunnelStatus.parseTime(updated),
              let staleAfter = root["staleAfter"] as? Double, staleAfter > 0,
              now.timeIntervalSince(at) <= staleAfter,
              let detail = root["detail"] as? [String: Any],
              let port = detail["port"] as? Int, (1...65535).contains(port),
              let bind = detail["bind"] as? String,
              let token = token?.trimmingCharacters(in: .whitespacesAndNewlines),
              !token.isEmpty, token.count <= 4096,
              !token.contains("\r"), !token.contains("\n") else { return nil }
        let host: String
        switch bind {
        case "127.0.0.1", "0.0.0.0", "localhost", "": host = "127.0.0.1"
        case "::1", "::": host = "[::1]"
        default: return nil
        }
        guard let baseURL = URL(string: "http://\(host):\(port)") else { return nil }
        return (baseURL, token)
    }

    static func currentServeEndpoint() -> (baseURL: URL, token: String)? {
        let environment = ProcessInfo.processInfo.environment
        if usesStandaloneProfile(environment) { return nil }
        let status = FileManager.default.contents(atPath: Paths.data("status/serve.json"))
        let token = try? String(contentsOfFile: Paths.config("serve-token"), encoding: .utf8)
        guard let ep = serveEndpoint(status: status, token: token) else { return nil }
        DiagLog.registerSecret(ep.token)
        return ep
    }

    static func request(status: Data?, token: String?, now: Date = Date()) -> URLRequest? {
        request(path: "api/agents", status: status, token: token, now: now)
    }

    static func request(path: String, status: Data?, token: String?, now: Date = Date()) -> URLRequest? {
        guard let ep = serveEndpoint(status: status, token: token, now: now) else { return nil }
        let url = ep.baseURL.appendingPathComponent(path)
        var request = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: 1.2)
        request.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
        request.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
        return request
    }

    static func usesStandaloneProfile(_ environment: [String: String]) -> Bool {
        ["GTMUX_BIN", "CODEX_HOME", "DSH_HOME"].contains { !(environment[$0] ?? "").isEmpty }
    }

    private static func localSnapshot(path: String) -> Data? {
        // Explicit CLI overrides also drive synthetic previews and test fixtures.
        let environment = ProcessInfo.processInfo.environment
        if usesStandaloneProfile(environment) { return nil }
        let status = FileManager.default.contents(atPath: Paths.data("status/serve.json"))
        let token = try? String(contentsOfFile: Paths.config("serve-token"), encoding: .utf8)
        guard let request = request(path: path, status: status, token: token) else { return nil }
        if let token { DiagLog.registerSecret(token.trimmingCharacters(in: .whitespacesAndNewlines)) }
        return RadarSnapshotHTTP.shared.read(request)
    }
}

/// Reusable bounded HTTP reader sharing one ephemeral URLSession and serial
/// OperationQueue across polls. Redirects never receive credentials, non-200
/// responses are rejected, and payloads above 4 MiB are canceled immediately.
final class RadarSnapshotHTTP: @unchecked Sendable {
    static let shared = RadarSnapshotHTTP()

    private final class TaskState {
        let done = DispatchSemaphore(value: 0)
        var data = Data()
        var accepted = false
        var result: Data?
    }

    private final class SessionDelegate: NSObject, URLSessionDataDelegate, @unchecked Sendable {
        weak var owner: RadarSnapshotHTTP?

        func urlSession(_ session: URLSession, task: URLSessionTask,
                        willPerformHTTPRedirection response: HTTPURLResponse, newRequest request: URLRequest,
                        completionHandler: @escaping (URLRequest?) -> Void) {
            completionHandler(nil)
        }

        func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive response: URLResponse,
                        completionHandler: @escaping (URLSession.ResponseDisposition) -> Void) {
            owner?.handleResponse(taskID: dataTask.taskIdentifier, response: response, completionHandler: completionHandler)
                ?? completionHandler(.cancel)
        }

        func urlSession(_ session: URLSession, dataTask: URLSessionDataTask, didReceive chunk: Data) {
            owner?.handleChunk(taskID: dataTask.taskIdentifier, dataTask: dataTask, chunk: chunk)
        }

        func urlSession(_ session: URLSession, task: URLSessionTask, didCompleteWithError error: Error?) {
            owner?.handleComplete(taskID: task.taskIdentifier, error: error)
        }
    }

    private let limit = 4_194_304
    private let configuration: URLSessionConfiguration
    private let stateLock = NSLock()
    private let queue: OperationQueue
    private let delegate = SessionDelegate()
    private var cachedSession: URLSession?
    private var inFlight: [Int: TaskState] = [:]
    private(set) var sessionCreateCount = 0

    init(configuration: URLSessionConfiguration = .ephemeral) {
        self.configuration = configuration
        self.queue = OperationQueue()
        self.queue.maxConcurrentOperationCount = 1
        self.delegate.owner = self
    }

    deinit {
        cachedSession?.finishTasksAndInvalidate()
    }

    private func session() -> URLSession {
        stateLock.lock()
        defer { stateLock.unlock() }
        if let existing = cachedSession {
            return existing
        }
        let config = configuration
        config.connectionProxyDictionary = [:]
        config.urlCache = nil
        config.httpCookieStorage = nil
        let created = URLSession(configuration: config, delegate: delegate, delegateQueue: queue)
        cachedSession = created
        sessionCreateCount += 1
        return created
    }

    func read(_ request: URLRequest) -> Data? {
        let state = TaskState()
        let task = session().dataTask(with: request)
        stateLock.lock()
        inFlight[task.taskIdentifier] = state
        stateLock.unlock()
        task.resume()
        guard state.done.wait(timeout: .now() + 1.5) == .success else {
            stateLock.lock()
            inFlight.removeValue(forKey: task.taskIdentifier)
            stateLock.unlock()
            task.cancel()
            return nil
        }
        stateLock.lock()
        let output = state.result
        stateLock.unlock()
        return output
    }

    private func handleResponse(taskID: Int, response: URLResponse,
                                completionHandler: @escaping (URLSession.ResponseDisposition) -> Void) {
        stateLock.lock()
        guard let state = inFlight[taskID] else {
            stateLock.unlock()
            completionHandler(.cancel)
            return
        }
        state.accepted = (response as? HTTPURLResponse)?.statusCode == 200 && response.expectedContentLength <= Int64(limit)
        let allowed = state.accepted
        stateLock.unlock()
        completionHandler(allowed ? .allow : .cancel)
    }

    private func handleChunk(taskID: Int, dataTask: URLSessionDataTask, chunk: Data) {
        stateLock.lock()
        guard let state = inFlight[taskID] else {
            stateLock.unlock()
            dataTask.cancel()
            return
        }
        guard state.accepted, chunk.count <= limit - state.data.count else {
            state.accepted = false
            state.data.removeAll()
            stateLock.unlock()
            dataTask.cancel()
            return
        }
        state.data.append(chunk)
        stateLock.unlock()
    }

    private func handleComplete(taskID: Int, error: Error?) {
        stateLock.lock()
        guard let state = inFlight.removeValue(forKey: taskID) else {
            stateLock.unlock()
            return
        }
        if error == nil, state.accepted {
            state.result = state.data
        }
        stateLock.unlock()
        state.done.signal()
    }
}

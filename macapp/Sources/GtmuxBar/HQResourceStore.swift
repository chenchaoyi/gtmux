import Combine
import Foundation

/// Result of a loopback HTTP API call to local `gtmux serve`.
enum HQAPIResult: Sendable {
    case response(Int, Data)
    case unavailable
}

/// Structured, user-actionable reason why a resource page poll failed.
enum HQPageFailure: Equatable, Sendable {
    case timeout
    case outputTooLarge
    case launchFailed
    case exit(status: Int32, detail: String)
    case decodeError

    func message(l10n: L10n, hasCachedData: Bool) -> String {
        switch self {
        case .timeout:
            if hasCachedData {
                return l10n.tr(
                    "Refresh timed out (>15s). Showing cached data — retry shortly or check gtmux serve.",
                    "读取超时（>15s），当前显示上次缓存数据，请稍后重试或检查 gtmux serve。"
                )
            }
            return l10n.tr(
                "Refresh timed out (>15s). Retry shortly or check gtmux serve.",
                "读取超时（>15s），请稍后重试或检查 gtmux serve。"
            )
        case .outputTooLarge:
            return l10n.tr("Response exceeded size limit.", "返回数据超出上限。")
        case .launchFailed:
            return l10n.tr("Could not run gtmux CLI. Check installation.", "无法启动 gtmux CLI，请检查安装。")
        case let .exit(status, detail):
            if !detail.isEmpty {
                return l10n.tr("Refresh failed: \(detail)", "读取失败：\(detail)")
            }
            return l10n.tr("Refresh failed (exit \(status)).", "读取失败（退出码 \(status)）。")
        case .decodeError:
            return l10n.tr("Invalid response format.", "返回数据格式异常。")
        }
    }

    static func fromCLI(status: Int32, stderr: String) -> HQPageFailure {
        switch status {
        case -2: return .timeout
        case -3: return .outputTooLarge
        case -1: return .launchFailed
        default:
            return .exit(status: status, detail: sanitizeFirstLine(stderr))
        }
    }

    private static func sanitizeFirstLine(_ raw: String) -> String {
        let line = raw
            .split(whereSeparator: \.isNewline)
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .first { !$0.isEmpty } ?? ""
        if line.count <= 140 { return line }
        return String(line.prefix(137)) + "…"
    }
}

/// Cached feature data, read only for the selected visible workspace destination.
final class HQResourceStore: ObservableObject {
    @Published private(set) var board: BoardDoc?
    @Published private(set) var entries: [KBEntry] = []
    @Published private(set) var topics: [KBTopic] = []
    @Published private(set) var entryDetails: [String: KBEntry] = [:]
    @Published private(set) var loadingEntryIDs: Set<String> = []
    @Published private(set) var entryHistory: [String: [KBRevisionRow]] = [:]
    @Published private(set) var loadingHistoryIDs: Set<String> = []
    /// Tracks sensitive entries the user has explicitly revealed in the current session.
    @Published private(set) var revealedEntryIDs: Set<String> = []
    @Published private(set) var candidates: [KBCandidateGroup] = []
    @Published private(set) var resource: ResourceReport?
    @Published private(set) var paneNames: [String: String] = [:]
    @Published private(set) var paneAgents: [String: Agent] = [:]
    @Published private(set) var machineUpdatedAt: Date?
    @Published private(set) var usage: HQUsageReport?
    @Published private(set) var insights: HQInsightsReport?
    @Published var insightsDays: Int = 30
    @Published var insightsAgent: String = ""
    @Published var insightsProject: String = ""
    @Published private(set) var isGeneratingInsightsReview = false
    @Published private(set) var insightsReviewError: String?
    @Published private(set) var savingRecommendationIDs: Set<String> = []
    @Published private(set) var insightsKBError: String?
    @Published private(set) var memory = HQMemoryState()
    @Published private(set) var refreshingPages: Set<HQResourcePage> = []
    @Published private(set) var loadedPages: Set<HQResourcePage> = []
    @Published private(set) var failedPages: Set<HQResourcePage> = []
    @Published private(set) var pageFailures: [HQResourcePage: HQPageFailure] = [:]
    let knowledgeNavigation = HQKnowledgeNavigation()
    let usageNavigation = HQUsageNavigation()
    var insightsReport: HQInsightsReport? { insights }
    var loading: Bool { refreshingPages.contains(.knowledge) }
    private(set) var activePage: HQResourcePage?
    var isPolling: Bool { timer != nil }
    private var timer: Timer?
    private var pendingRefreshPages: Set<HQResourcePage> = []
    private var insightsGeneration: UInt64 = 0
    private var insightsReviewGeneration: UInt64 = 0
    private var pendingInsightsForceRefresh = false
    private let gates = Dictionary(
        uniqueKeysWithValues: HQResourcePage.allCases.map { ($0, AgentRefreshGate()) })
    private let readResult: ([String]) -> GtmuxCLI.PollCLIResult
    private let postAPI: (String, Data) -> HQAPIResult
    private let captureKBCLI: (String, String) -> String?

    init(
        readResult: @escaping ([String]) -> GtmuxCLI.PollCLIResult = { GtmuxCLI.capturePollResult($0) },
        postAPI: @escaping (String, Data) -> HQAPIResult = { path, body in
            HQResourceStore.postLocalServeAPI(path: path, body: body)
        },
        captureKBCLI: @escaping (String, String) -> String? = { topic, lesson in
            HQResourceStore.captureKBViaCLI(topic: topic, lesson: lesson)
        }
    ) {
        self.readResult = readResult
        self.postAPI = postAPI
        self.captureKBCLI = captureKBCLI
    }

    convenience init(
        read: @escaping ([String]) -> Data?,
        postAPI: @escaping (String, Data) -> HQAPIResult = { path, body in
            HQResourceStore.postLocalServeAPI(path: path, body: body)
        },
        captureKBCLI: @escaping (String, String) -> String? = { topic, lesson in
            HQResourceStore.captureKBViaCLI(topic: topic, lesson: lesson)
        }
    ) {
        self.init(
            readResult: { args in
                if let data = read(args) { return .ok(data) }
                return .failed(status: 1, stderr: "")
            },
            postAPI: postAPI,
            captureKBCLI: captureKBCLI
        )
    }

    private func read(_ args: [String]) -> Data? {
        if case let .ok(data) = readResult(args) { return data }
        return nil
    }

    /// Returns a concise, actionable failure message for `page` when its latest poll failed.
    func failureMessage(for page: HQResourcePage, l10n: L10n) -> String? {
        guard failedPages.contains(page) else { return nil }
        if let failure = pageFailures[page] {
            return failure.message(l10n: l10n, hasCachedData: loadedPages.contains(page))
        }
        return l10n.tr("Couldn’t refresh. Try again.", "读取失败，请重试。")
    }
    deinit { timer?.invalidate() }

    func start(page: HQResourcePage) {
        guard activePage != page || timer == nil else { return }
        stop()
        activePage = page
        refresh()
        timer = Timer.scheduledTimer(withTimeInterval: 20, repeats: true) { [weak self] _ in
            self?.refresh()
        }
    }

    func stop() {
        timer?.invalidate()
        timer = nil
        activePage = nil
    }

    /// Each page has its own gate and snapshot. Late responses update only their
    /// own cache, never the selected destination's contents.
    func refresh(queueIfBusy: Bool = false) {
        guard let page = activePage else { return }
        refreshPage(page, queueIfBusy: queueIfBusy)
    }

    /// Builds the `gtmux insights` CLI arguments for the current filter state.
    static func insightsArgv(days: Int, agent: String, project: String, forceRefresh: Bool = false) -> [String] {
        var args = ["insights", "--days", String(max(0, days))]
        let trimmedAgent = agent.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmedAgent.isEmpty {
            args.append(contentsOf: ["--agent", trimmedAgent])
        }
        let trimmedProject = project.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmedProject.isEmpty {
            args.append(contentsOf: ["--project", trimmedProject])
        }
        if forceRefresh {
            args.append("--refresh")
        }
        args.append("--json")
        return args
    }

    /// Refreshes Session Insights using the current filters, passing `--refresh` when forced.
    func refreshInsights(force: Bool = false) {
        if force {
            pendingInsightsForceRefresh = true
        }
        refreshPage(.insights, queueIfBusy: true)
    }

    /// Builds the `gtmux insights review` CLI arguments for the current filter state.
    static func insightsReviewArgv(days: Int, agent: String, project: String) -> [String] {
        var args = ["insights", "review", "--days", String(max(0, days))]
        let trimmedAgent = agent.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmedAgent.isEmpty {
            args.append(contentsOf: ["--agent", trimmedAgent])
        }
        let trimmedProject = project.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmedProject.isEmpty {
            args.append(contentsOf: ["--project", trimmedProject])
        }
        args.append("--json")
        return args
    }

    /// Generates an opt-in Coaching Review via `POST /api/insights/review`, falling back
    /// to `gtmux insights review --json` when local `gtmux serve` is not running.
    func generateInsightsReview(done: ((String?) -> Void)? = nil) {
        guard !isGeneratingInsightsReview else { return }
        let requestInsightsGen = insightsGeneration
        insightsReviewGeneration = requestInsightsGen
        isGeneratingInsightsReview = true
        insightsReviewError = nil

        let days = max(0, insightsDays)
        let agent = insightsAgent.trimmingCharacters(in: .whitespacesAndNewlines)
        let project = insightsProject.trimmingCharacters(in: .whitespacesAndNewlines)
        let postAPI = self.postAPI
        let read = self.read

        struct ReviewRequestPayload: Encodable {
            let days: Int
            let agent: String
            let project: String
        }
        let body = (try? JSONEncoder().encode(ReviewRequestPayload(days: days, agent: agent, project: project))) ?? Data()

        DispatchQueue.global(qos: .userInitiated).async {
            var review: InsightsReviewReport?
            var errorMessage: String?

            switch postAPI("/api/insights/review", body) {
            case let .response(status, data):
                if (200..<300).contains(status),
                   let decoded = try? JSONDecoder().decode(InsightsReviewReport.self, from: data)
                {
                    review = decoded
                } else {
                    errorMessage = Self.decodeAPIError(data) ?? "HTTP \(status)"
                }
            case .unavailable:
                let argv = Self.insightsReviewArgv(days: days, agent: agent, project: project)
                if let data = read(argv),
                   let decoded = try? JSONDecoder().decode(InsightsReviewReport.self, from: data)
                {
                    review = decoded
                } else {
                    errorMessage = L10n.shared.tr("Unable to generate coaching review", "无法生成复盘建议")
                }
            }

            DispatchQueue.main.async {
                guard requestInsightsGen == self.insightsGeneration else {
                    if self.isGeneratingInsightsReview && self.insightsReviewGeneration == requestInsightsGen {
                        self.isGeneratingInsightsReview = false
                    }
                    done?(nil)
                    return
                }
                self.isGeneratingInsightsReview = false
                if let review {
                    self.insightsReviewError = nil
                    if var current = self.insights {
                        current.latestReview = review
                        self.insights = current
                    }
                    done?(nil)
                } else {
                    let msg = errorMessage ?? L10n.shared.tr("Unable to generate coaching review", "无法生成复盘建议")
                    self.insightsReviewError = msg
                    done?(msg)
                }
            }
        }
    }

    /// Saves one coaching recommendation to HQ KB via `POST /api/insights/kb`, falling back
    /// to `gtmux capture` when local `gtmux serve` is unavailable. Updates `savedToKB` optimistically
    /// and rolls back on failure.
    func saveInsightsRecommendationToKB(
        _ rec: InsightsReviewRecommendation,
        reviewID: String,
        done: ((String?) -> Void)? = nil
    ) {
        let recID = rec.id.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanTopic = rec.topic.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanLesson = rec.lesson.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !recID.isEmpty, !rec.savedToKB, !savingRecommendationIDs.contains(recID) else { return }
        guard !cleanTopic.isEmpty, !cleanLesson.isEmpty else {
            let msg = L10n.shared.tr("Topic and lesson are required", "主题和经验内容不能为空")
            insightsKBError = msg
            done?(msg)
            return
        }

        let requestInsightsGen = insightsGeneration
        savingRecommendationIDs.insert(recID)
        insightsKBError = nil
        setRecommendationSaved(recID: recID, reviewID: reviewID, saved: true)

        struct KBCaptureRequestPayload: Encodable {
            let topic: String
            let lesson: String
            let reviewID: String
            let recommendationID: String

            enum CodingKeys: String, CodingKey {
                case topic
                case lesson
                case reviewID = "review_id"
                case recommendationID = "recommendation_id"
            }
        }
        let body =
            (try? JSONEncoder().encode(
                KBCaptureRequestPayload(
                    topic: cleanTopic,
                    lesson: cleanLesson,
                    reviewID: reviewID.trimmingCharacters(in: .whitespacesAndNewlines),
                    recommendationID: recID
                )
            )) ?? Data()
        let postAPI = self.postAPI
        let captureKBCLI = self.captureKBCLI

        DispatchQueue.global(qos: .userInitiated).async {
            var errorMessage: String?

            switch postAPI("/api/insights/kb", body) {
            case let .response(status, data):
                if (200..<300).contains(status),
                   let resp = try? JSONDecoder().decode(InsightsKBCaptureResponse.self, from: data),
                   resp.ok || resp.savedToKB
                {
                    errorMessage = nil
                } else {
                    errorMessage = Self.decodeAPIError(data) ?? "HTTP \(status)"
                }
            case .unavailable:
                errorMessage = captureKBCLI(cleanTopic, cleanLesson)
            }

            DispatchQueue.main.async {
                self.savingRecommendationIDs.remove(recID)
                guard requestInsightsGen == self.insightsGeneration else {
                    done?(nil)
                    return
                }
                if let errorMessage {
                    self.setRecommendationSaved(recID: recID, reviewID: reviewID, saved: false)
                    self.insightsKBError = errorMessage
                    done?(errorMessage)
                } else {
                    self.setRecommendationSaved(recID: recID, reviewID: reviewID, saved: true)
                    self.insightsKBError = nil
                    done?(nil)
                }
            }
        }
    }

    private func setRecommendationSaved(recID: String, reviewID: String, saved: Bool) {
        guard var current = insights, var review = current.latestReview else { return }
        if !reviewID.isEmpty, !review.id.isEmpty, review.id != reviewID { return }
        guard let idx = review.recommendations.firstIndex(where: { $0.id == recID }) else { return }
        review.recommendations[idx].savedToKB = saved
        current.latestReview = review
        insights = current
    }

    private static func decodeAPIError(_ data: Data) -> String? {
        guard let root = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let msg = root["error"] as? String
        else { return nil }
        let trimmed = msg.trimmingCharacters(in: .whitespacesAndNewlines)
        return trimmed.isEmpty ? nil : trimmed
    }

    private static func postLocalServeAPI(path: String, body: Data, timeout: TimeInterval = 30) -> HQAPIResult {
        guard let ep = RadarSnapshotReader.currentServeEndpoint() else { return .unavailable }
        let normalizedPath = path.hasPrefix("/") ? String(path.dropFirst()) : path
        let url = ep.baseURL.appendingPathComponent(normalizedPath)
        var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: timeout)
        req.httpMethod = "POST"
        req.setValue("Bearer \(ep.token)", forHTTPHeaderField: "Authorization")
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.setValue("menubar", forHTTPHeaderField: "X-Gtmux-Actor")
        req.httpBody = body

        let sem = DispatchSemaphore(value: 0)
        var result: HQAPIResult = .unavailable
        let cfg = URLSessionConfiguration.ephemeral
        cfg.connectionProxyDictionary = [:]
        cfg.urlCache = nil
        cfg.httpCookieStorage = nil
        let session = URLSession(configuration: cfg)
        let task = session.dataTask(with: req) { data, resp, _ in
            if let http = resp as? HTTPURLResponse {
                result = .response(http.statusCode, data ?? Data())
            }
            sem.signal()
        }
        task.resume()
        if sem.wait(timeout: .now() + timeout + 0.5) != .success {
            task.cancel()
            session.invalidateAndCancel()
            return .unavailable
        }
        session.finishTasksAndInvalidate()
        return result
    }

    private static func captureKBViaCLI(topic: String, lesson: String) -> String? {
        let home = GtmuxCLI.captureFull(["hq", "--home"])
        let path = home.stdout.split(separator: "\n").last.map(String.init) ?? ""
        if home.status != 0 || path.isEmpty {
            return home.stderr.isEmpty ? L10n.shared.tr("Couldn't find HQ's folder.", "找不到 HQ 目录。") : home.stderr
        }
        let r = GtmuxCLI.captureFull(["capture", "--", lesson, "@\(topic)"], cwd: path)
        if r.status == 0 { return nil }
        return r.stderr.isEmpty ? L10n.shared.tr("Unable to capture recommendation into KB.", "无法将建议写入知识库。") : r.stderr
    }

    /// Updates one or more Session Insights filters and triggers an immediate refresh.
    func setInsightsFilters(days: Int? = nil, agent: String? = nil, project: String? = nil) {
        var changed = false
        if let days, insightsDays != days {
            insightsDays = days
            changed = true
        }
        if let agent, insightsAgent != agent {
            insightsAgent = agent
            changed = true
        }
        if let project, insightsProject != project {
            insightsProject = project
            changed = true
        }
        guard changed else { return }
        insightsGeneration &+= 1
        isGeneratingInsightsReview = false
        insightsReviewError = nil
        insightsKBError = nil
        refreshInsights(force: false)
    }

    private func refreshPage(_ page: HQResourcePage, queueIfBusy: Bool) {
        guard let gate = gates[page] else { return }
        guard gate.enter() else {
            if queueIfBusy { pendingRefreshPages.insert(page) }
            return
        }
        refreshingPages.insert(page)
        let readResult = readResult
        let requestInsightsGen = insightsGeneration
        let insightsArgv: [String]
        if page == .insights {
            let force = pendingInsightsForceRefresh
            pendingInsightsForceRefresh = false
            insightsArgv = Self.insightsArgv(
                days: insightsDays,
                agent: insightsAgent,
                project: insightsProject,
                forceRefresh: force
            )
        } else {
            insightsArgv = []
        }
        DispatchQueue.global(qos: .userInitiated).async {
            let result = HQResourceRead(page: page, insightsArgv: insightsArgv, read: readResult)
            DispatchQueue.main.async {
                gate.leave()
                self.refreshingPages.remove(page)
                let staleInsights = (page == .insights && requestInsightsGen != self.insightsGeneration)
                if !staleInsights {
                    if result.hasPayload { self.loadedPages.insert(page) }
                    if result.failed {
                        self.failedPages.insert(page)
                        self.pageFailures[page] = result.failure ?? .exit(status: 1, detail: "")
                    } else {
                        self.failedPages.remove(page)
                        self.pageFailures.removeValue(forKey: page)
                    }
                    if let doc = result.board, self.board != doc {
                        self.board = doc
                    }
                    if let rows = result.entries, Self.stamp(self.entries) != Self.stamp(rows) {
                        self.entries = rows
                        self.topics = knowledgeTopics(rows)
                        let revs = Dictionary(uniqueKeysWithValues: rows.map { ($0.id, $0.revision) })
                        self.entryDetails = self.entryDetails.filter { id, detail in
                            guard let currentRev = revs[id] else { return false }
                            return currentRev == nil || detail.revision == currentRev
                        }
                    }
                    if let groups = result.candidates, Self.stamp(self.candidates) != Self.stamp(groups) {
                        self.candidates = groups
                    }
                    if let report = result.resource {
                        self.resource = report
                        self.machineUpdatedAt = Date()
                    }
                    if let names = result.names, self.paneNames != names { self.paneNames = names }
                    if let agents = result.agents, self.paneAgents != agents { self.paneAgents = agents }
                    if let usage = result.usage { self.usage = usage }
                    if let report = result.insights, self.insights != report { self.insights = report }
                    if let memory = result.memory { self.memory = memory }
                }
                if self.pendingRefreshPages.remove(page) != nil && (self.activePage == page || page == .insights) {
                    self.refreshPage(page, queueIfBusy: false)
                }
            }
        }
    }

    /// The fingerprint the "did anything change" test compares.
    ///
    /// Identity alone is not enough now that the window ACTS. `promote` and `land` leave
    /// the id list byte-identical and change only the lifecycle stamps, so a reader who
    /// landed a promotion would have watched the entry sit in "waiting on you" until
    /// something unrelated happened to shift an id.
    static func stamp(_ rows: [KBEntry]) -> [String] {
        rows.map { "\($0.id)|\($0.revision ?? "")|\($0.promotedAt ?? 0)|\($0.landedAt ?? 0)" }
    }

    static func stamp(_ groups: [KBCandidateGroup]) -> [String] {
        groups.map { "\($0.key)|\($0.at)|\($0.count)|\($0.family)|\($0.topic)|\($0.lesson)" }
    }

    /// Test seam: the rows normally arrive from the CLI, off the main queue.
    func setEntriesForTest(_ rows: [KBEntry]) {
        entries = rows
        topics = knowledgeTopics(rows)
    }

    /// Test seam: sets an insights snapshot directly without spawning the CLI.
    func setInsightsForTest(_ report: HQInsightsReport?) {
        insights = report
        if report != nil {
            loadedPages.insert(.insights)
            failedPages.remove(.insights)
            pageFailures.removeValue(forKey: .insights)
        }
    }

    /// Returns cached full entry detail when available for the current revision.
    func resolvedEntry(_ entry: KBEntry) -> KBEntry {
        guard let detail = entryDetails[entry.id] else { return entry }
        if let rev = entry.revision, !rev.isEmpty, detail.revision != rev { return entry }
        return detail
    }

    /// Fetches full entry body on demand via `gtmux knowledge show <id> --json` and caches it.
    /// Sensitive entries stay masked until the user explicitly requests reveal (`reveal: true`).
    func loadEntryDetail(_ entry: KBEntry, reveal: Bool = false, force: Bool = false) {
        let isSensitive = entry.sensitive == true
        if isSensitive && !reveal && !revealedEntryIDs.contains(entry.id) {
            return
        }
        if !reveal && !force {
            if let body = entry.body, !body.isEmpty { return }
            if let altBody = entry.alt?.body, !altBody.isEmpty { return }
            if let cached = entryDetails[entry.id],
                entry.revision == nil || entry.revision?.isEmpty == true || cached.revision == entry.revision
            {
                return
            }
        }
        guard !loadingEntryIDs.contains(entry.id) else { return }
        loadingEntryIDs.insert(entry.id)
        let id = entry.id
        let passReveal = isSensitive && (reveal || revealedEntryIDs.contains(id))
        let read = read
        DispatchQueue.global(qos: .userInitiated).async {
            var args = ["knowledge", "show", id, "--json"]
            if passReveal {
                args.append("--reveal")
            }
            let detail: KBEntry? = read(args).flatMap {
                try? JSONDecoder().decode(KBEntry.self, from: $0)
            }
            DispatchQueue.main.async {
                self.loadingEntryIDs.remove(id)
                if let detail {
                    self.entryDetails[id] = detail
                    if force, let idx = self.entries.firstIndex(where: { $0.id == id }) {
                        self.entries[idx] = detail
                    }
                    if passReveal {
                        self.revealedEntryIDs.insert(id)
                    }
                }
            }
        }
    }

    func hideSensitiveEntry(_ id: String) {
        revealedEntryIDs.remove(id)
        entryDetails.removeValue(forKey: id)
    }

    func loadEntryHistory(_ id: String) {
        guard !id.isEmpty, !loadingHistoryIDs.contains(id) else { return }
        loadingHistoryIDs.insert(id)
        let reader = self.read
        DispatchQueue.global(qos: .userInitiated).async {
            let data = reader(knowledgeHistoryArgv(id: id, reveal: false))
            let rows = data.flatMap { try? JSONDecoder().decode(KBHistoryPayload.self, from: $0) }?.revisions ?? []
            DispatchQueue.main.async {
                self.loadingHistoryIDs.remove(id)
                self.entryHistory[id] = rows
            }
        }
    }

    func reviseEntry(
        id: String,
        baseRevision: String,
        title: String,
        body: String,
        why: String,
        altLang: String? = nil,
        altTitle: String? = nil,
        altBody: String? = nil,
        l10n: L10n,
        done: @escaping (String?) -> Void
    ) {
        let cleanTitle = title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanTitle.isEmpty else {
            done(l10n.tr("Title cannot be empty.", "标题不能为空。"))
            return
        }
        DispatchQueue.global(qos: .userInitiated).async {
            let home = GtmuxCLI.captureFull(["hq", "--home"])
            let path = home.stdout.split(separator: "\n").last.map(String.init) ?? ""
            if home.status != 0 || path.isEmpty {
                let msg =
                    home.stderr.isEmpty
                    ? l10n.tr(
                        "Couldn't find HQ's folder. Run gtmux hq once to create it.",
                        "找不到 HQ 的目录，先跑一次 gtmux hq 把它建好。")
                    : home.stderr
                DispatchQueue.main.async { done(msg) }
                return
            }
            let fm = FileManager.default
            let tmpDir = fm.temporaryDirectory.appendingPathComponent("gtmux-kb-revise-\(UUID().uuidString)", isDirectory: true)
            let tmpURL = tmpDir.appendingPathComponent("body.md")
            var altTmpURL: URL?
            do {
                try fm.createDirectory(at: tmpDir, withIntermediateDirectories: false, attributes: [.posixPermissions: 0o700])
                guard fm.createFile(atPath: tmpURL.path, contents: Data(body.utf8), attributes: [.posixPermissions: 0o600]) else {
                    throw NSError(domain: "HQResourceStore", code: 1,
                                  userInfo: [NSLocalizedDescriptionKey: "Could not create private temporary revision file."])
                }
                if let altLang, !altLang.isEmpty, let altBody {
                    let url = tmpDir.appendingPathComponent("alt.md")
                    guard fm.createFile(atPath: url.path, contents: Data(altBody.utf8), attributes: [.posixPermissions: 0o600]) else {
                        throw NSError(domain: "HQResourceStore", code: 2,
                                      userInfo: [NSLocalizedDescriptionKey: "Could not create private temporary alt revision file."])
                    }
                    altTmpURL = url
                }
            } catch {
                try? fm.removeItem(at: tmpDir)
                DispatchQueue.main.async { done(error.localizedDescription) }
                return
            }
            defer {
                try? fm.removeItem(at: tmpDir)
            }
            let argv = knowledgeReviseArgv(
                id: id,
                baseRevision: baseRevision,
                title: cleanTitle,
                bodyFile: tmpURL.path,
                why: why,
                altLang: altLang,
                altTitle: altTitle,
                altBodyFile: altTmpURL?.path
            )
            let r = GtmuxCLI.captureFull(argv, cwd: path)
            if r.status == 0 {
                DispatchQueue.main.async {
                    self.entryDetails.removeValue(forKey: id)
                    self.entryHistory.removeValue(forKey: id)
                    done(nil)
                    self.refresh(queueIfBusy: true)
                }
                return
            }
            let msg =
                r.stderr.isEmpty
                ? l10n.tr("gtmux could not be run from \(path)", "无法在 \(path) 下执行 gtmux")
                : r.stderr
            DispatchQueue.main.async { done(msg) }
        }
    }

    /// What the commander owes, oldest first — the debt, not the newest news.
    var pending: [KBEntry] {
        entries.filter { $0.pending }.sorted { ($0.promotedAt ?? 0) < ($1.promotedAt ?? 0) }
    }

    // MARK: acting

    /// Run one judgment call and report what the CLI said, or nil when it worked.
    ///
    /// Two things are deliberate here.
    ///
    /// FIRST, the verb runs FROM THE HQ HOME, because that is the only place `gtmux
    /// knowledge` accepts a mutation from (the cwd-keyed role rule that keeps workers out
    /// of the quality gate). The app does not know or guess where that is: it asks the CLI
    /// (`gtmux hq --home`), the same answer `--board` gave to the same question. The gate
    /// is not widened by one inch, and the commander at this Mac is the same caller the
    /// phone's door already serves.
    ///
    /// SECOND, a failure comes back as the CLI's OWN WORDS. "%s has no pending promotion to
    /// land (gtmux knowledge promotions)" tells the reader what happened and what to do
    /// next; a house-style "the action failed" throws all of that away. The one message
    /// this app writes itself is for the case where there was no CLI output at all, because
    /// the process never started.
    func perform(_ act: KnowledgeAct, reason: String, l10n: L10n, done: @escaping (String?) -> Void) {
        if case let .capture(topic, lesson) = act {
            let cleanTopic = topic.trimmingCharacters(in: .whitespacesAndNewlines)
            let cleanLesson = lesson.trimmingCharacters(in: .whitespacesAndNewlines)
            let capture = self.captureKBCLI
            DispatchQueue.global(qos: .userInitiated).async {
                let err = capture(cleanTopic, cleanLesson)
                DispatchQueue.main.async {
                    if err == nil { self.refreshPage(.knowledge, queueIfBusy: true) }
                    done(err)
                }
            }
            return
        }
        let reason = reason.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !act.needsReason || !reason.isEmpty else {
            done(l10n.tr("a reason is required", "理由必填"))
            return
        }
        performSequence([act.argv(reason: reason)], l10n: l10n, done: done)
    }

    func performSequence(_ argvs: [[String]], l10n: L10n, done: @escaping (String?) -> Void) {
        let commands = argvs.filter { !$0.isEmpty }
        guard !commands.isEmpty else {
            done(nil)
            return
        }
        DispatchQueue.global(qos: .userInitiated).async {
            let home = GtmuxCLI.captureFull(["hq", "--home"])
            let path = home.stdout.split(separator: "\n").last.map(String.init) ?? ""
            if home.status != 0 || path.isEmpty {
                let msg =
                    home.stderr.isEmpty
                    ? l10n.tr(
                        "Couldn't find HQ's folder. Run gtmux hq once to create it.",
                        "找不到 HQ 的目录，先跑一次 gtmux hq 把它建好。")
                    : home.stderr
                DispatchQueue.main.async { done(msg) }
                return
            }
            for argv in commands {
                let r = GtmuxCLI.captureFull(argv, cwd: path)
                if r.status != 0 {
                    let msg =
                        r.stderr.isEmpty
                        ? l10n.tr("gtmux could not be run from \(path)", "无法在 \(path) 下执行 gtmux")
                        : r.stderr
                    DispatchQueue.main.async {
                        done(msg)
                        self.refresh(queueIfBusy: true)
                    }
                    return
                }
            }
            DispatchQueue.main.async {
                done(nil)
                // The window must show the new state, not the state that prompted the
                // act: a retired entry is gone from the live set, a landed one is out
                // of the debt.
                self.refresh(queueIfBusy: true)
            }
        }
    }
}

/// One bounded CLI read batch. Injected transport keeps fixtures away from real HQ.
private struct HQResourceRead {
    var board: BoardDoc?
    var insights: HQInsightsReport?
    var entries: [KBEntry]?
    var candidates: [KBCandidateGroup]?
    var resource: ResourceReport?
    var names: [String: String]?
    var agents: [String: Agent]?
    var usage: HQUsageReport?
    var memory: HQMemoryState?
    var failed = false
    var failure: HQPageFailure?
    var hasPayload: Bool {
        board != nil || insights != nil || entries != nil || candidates != nil || resource != nil || usage != nil
    }

    init(page: HQResourcePage, insightsArgv: [String], read: ([String]) -> GtmuxCLI.PollCLIResult) {
        var firstFailure: HQPageFailure?
        func record(_ f: HQPageFailure) {
            if firstFailure == nil { firstFailure = f }
        }
        func fetch(_ args: [String]) -> Data? {
            switch read(args) {
            case let .ok(data): return data
            case let .failed(status, stderr):
                record(HQPageFailure.fromCLI(status: status, stderr: stderr))
                return nil
            }
        }
        func decode<T: Decodable>(_ args: [String]) -> T? {
            guard let data = fetch(args) else { return nil }
            guard let decoded = try? JSONDecoder().decode(T.self, from: data) else {
                record(.decodeError)
                return nil
            }
            return decoded
        }
        switch page {
        case .board:
            board = decode(["hq", "--board", "--json"])
            failed = board == nil
        case .insights:
            insights = decode(insightsArgv)
            failed = insights == nil
        case .knowledge:
            let rows: [KBEntry]? = decode(["knowledge", "list", "--summary", "--json"])
            let leads: [KBCandidate]? = decode(["capture", "--list", "--json"])
            entries = rows.map { Array($0.reversed()) }
            candidates = leads.map(groupCandidates)
            if let rawMem = fetch(["hq", "--records", "--json"]) {
                if let parsed = decodeHQMemoryState(rawMem) {
                    memory = parsed
                } else {
                    record(.decodeError)
                }
            }
            failed = rows == nil || leads == nil || memory == nil
        case .machine:
            resource = decode(["resource", "--json"])
            let agentRows: [Agent]? = decode(["agents", "--json"])
            agents = agentRows.map { rows in
                Dictionary(
                    rows.filter { !$0.paneID.isEmpty }.map { ($0.paneID, $0) },
                    uniquingKeysWith: { _, last in last })
            }
            names = agentRows.map { rows in
                Dictionary(
                    rows.filter { !$0.paneID.isEmpty }.map { ($0.paneID, $0.primary) },
                    uniquingKeysWith: { _, last in last })
            }
            failed = resource == nil || agentRows == nil
        case .usage:
            usage = decode(["usage", "--json"])
            failed = usage == nil
        }
        if failed {
            failure = firstFailure ?? .exit(status: 1, detail: "")
        }
    }
}

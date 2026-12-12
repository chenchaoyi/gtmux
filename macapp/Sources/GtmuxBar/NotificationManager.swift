import AppKit
import Combine
import CoreGraphics
import ImageIO
import UniformTypeIdentifiers
import UserNotifications

/// NotificationManager delivers gtmux's desktop notifications natively — the job
/// that used to belong to terminal-notifier. The CLI hook drops JSON requests in
/// ~/.local/share/gtmux/notify/; this drains that queue and posts real
/// UNUserNotificationCenter banners (shown as "Gtmux", with the agent icon, a
/// Jump action, and a click that lands you on the pane that finished).
///
/// Posting requires a real app bundle + notification permission, so this is a
/// no-op when run as a bare binary (Bundle has no identifier) — guarded so dev
/// runs of `.build/release/GtmuxBar` don't crash on UNUserNotificationCenter.
final class NotificationManager: NSObject, ObservableObject, UNUserNotificationCenterDelegate {
    static let shared = NotificationManager()

    private let queueDir: URL
    private let center: DesktopNotificationCenter
    private let enabled: () -> Bool
    private let options: (String) -> [ReplyOption]
    private let bundleIdentifier: String?
    private let now: () -> Date
    private let postQueue = DispatchQueue(label: "com.gtmux.menubar.notify-post", qos: .userInitiated)
    private let ioQueue = DispatchQueue(label: "com.gtmux.menubar.notify-io", qos: .utility)
    private var drainInFlight = false
    private var drainPending = false
    var onDiskScanForTesting: ((Bool) -> Void)?
    @Published private(set) var authorization = DesktopNotificationAuthorization(permission: .checking)
    enum TestState { case idle, sending, accepted, blocked, failed }
    @Published private(set) var testState = TestState.idle
    private var readingSettings = false
    private var pendingTest = false
    private var nextSettingsRead = Date.distantPast
    private var nextWatchAttempt = Date.distantPast
    private var waitingBanners: Set<String> = []
    private var waitingSnapshot: Set<String>?
    private var hqAttention: [String: Set<String>] = [:]
    private var pendingAttentionSweep: Set<String> = []
    private var attentionSweepInFlight = false
    private var nextAttentionSweep = Date.distantPast
    private var replacedLegacyReports: Set<String> = []
    private let hqAttentionPrefix = "gtmux-hq-attention-"

    init(center: DesktopNotificationCenter = SystemDesktopNotificationCenter(),
         queueDirectory: URL = URL(fileURLWithPath: Paths.data("notify"), isDirectory: true),
         enabled: @escaping () -> Bool = { AppSettings.shared.notifications },
         options: @escaping (String) -> [ReplyOption] = NotificationManager.readOptions,
         bundleIdentifier: String? = Bundle.main.bundleURL.pathExtension == "app" ? Bundle.main.bundleIdentifier : nil,
         now: @escaping () -> Date = Date.init) {
        self.center = center; self.queueDir = queueDirectory; self.enabled = enabled
        self.options = options; self.bundleIdentifier = bundleIdentifier; self.now = now
        super.init()
    }

    deinit { source?.cancel() }
    private var onJump: ((String) -> Void)?
    private var source: DispatchSourceFileSystemObject?

    /// Request: keep field names in sync with internal/notify `request`.
    struct Request: Decodable {
        var kind = "done"
        var title = ""
        var subtitle = ""
        var body = ""
        var pane = ""
        var session = ""
        var icon = ""
        var ts = 0
        var attentionID = ""
        // tolerate missing fields
        enum CodingKeys: String, CodingKey {
            case kind, title, subtitle, body, pane, session, icon, ts
            case attentionID = "attention_id"
        }
        init(from decoder: Decoder) throws {
            let c = try decoder.container(keyedBy: CodingKeys.self)
            func s(_ k: CodingKeys) -> String { (try? c.decode(String.self, forKey: k)) ?? "" }
            kind = (try? c.decode(String.self, forKey: .kind)) ?? "done"
            title = s(.title); subtitle = s(.subtitle); body = s(.body)
            pane = s(.pane); session = s(.session); icon = s(.icon)
            ts = (try? c.decode(Int.self, forKey: .ts)) ?? 0
            attentionID = s(.attentionID)
        }
    }

    private let doneCategory = "GTMUX_DONE"
    private let jumpAction = "JUMP"
    private let replyTextAction = "REPLY_TEXT"
    private let replyPrefix = "REPLY_" // + N

    private var onSend: ((String, Int) -> Void)?      // pane, option number
    private var onSendText: ((String, String) -> Void)? // pane, free text
    private var categories: [String: UNNotificationCategory] = [:]

    private func waitID(_ pane: String) -> String { "gtmux-wait-\(pane)" }
    private func doneID(_ pane: String) -> String { "gtmux-done-\(pane)" }

    /// Wire up authorization, the actions, the queue watcher, and an initial drain.
    /// `onJump` lands on a pane; `onSend`/`onSendText` answer a waiting prompt from
    /// the notification itself (A2) without opening the app.
    func start(onJump: @escaping (String) -> Void,
               onSend: @escaping (String, Int) -> Void = { _, _ in },
               onSendText: @escaping (String, String) -> Void = { _, _ in }) {
        self.onJump = onJump
        self.onSend = onSend
        self.onSendText = onSendText
        guard bundleIdentifier != nil else {
            dbg("notifications: no bundle id (bare binary) — skipping setup")
            return
        }
        center.setDelegate(self)
        // The "done" category is static (just Jump). "input" categories are built
        // per-pane at post time so the buttons carry the agent's real 1/2/3 labels.
        let jump = UNNotificationAction(
            identifier: jumpAction, title: L10n.shared.tr("Jump", "跳转"), options: [.foreground])
        register(UNNotificationCategory(identifier: doneCategory, actions: [jump],
                                        intentIdentifiers: [], options: []))
        // Watch before the initial read, and wait for the authorization verdict.
        // A request arriving during setup must neither disappear nor race the prompt.
        watch()
        refreshAuthorization(requestIfNeeded: true)
    }

    /// The normal poll is also a recovery path for a lost filesystem event.
    func reconcile(waitingPanes: Set<String>) {
        guard bundleIdentifier != nil else { return }
        waitingSnapshot = waitingPanes
        let resolved = waitingBanners.subtracting(waitingPanes)
        if !resolved.isEmpty {
            center.removeDelivered(resolved.map(waitID))
            waitingBanners.subtract(resolved)
        }
        if now() >= nextSettingsRead { refreshAuthorization() }
        if source == nil { watch() }
        drain()
    }

    func refreshAuthorization(requestIfNeeded: Bool = false) {
        guard bundleIdentifier != nil, !readingSettings else { return }
        readingSettings = true
        center.settings { [weak self] state in
            DispatchQueue.main.async {
                guard let self else { return }
                if requestIfNeeded && state.permission == .notRequested {
                    self.center.requestAuthorization { [weak self] error in
                        DispatchQueue.main.async {
                            guard let self else { return }
                            if let error {
                                DiagLog.warn("notify.authorization", "notification permission request failed",
                                             ["error": error.localizedDescription])
                            }
                            self.readingSettings = false
                            self.refreshAuthorization()
                        }
                    }
                } else {
                    if self.authorization != state {
                        DiagLog.info("notify.authorization", "read macOS notification settings",
                                     ["allowed": state.allowsDelivery, "banners": state.banners, "sounds": state.sounds])
                    }
                    self.authorization = state
                    self.readingSettings = false
                    self.nextSettingsRead = self.now().addingTimeInterval(30)
                    self.drain()
                    if self.pendingTest {
                        self.pendingTest = false
                        self.postTest()
                    }
                }
            }
        }
    }

    func sendTest() {
        guard testState != .sending else { return }
        guard bundleIdentifier != nil else { testState = .blocked; return }
        testState = .sending
        pendingTest = true
        refreshAuthorization(requestIfNeeded: true)
    }

    private func postTest() {
        guard enabled(), authorization.allowsDelivery else { testState = .blocked; return }
        let content = UNMutableNotificationContent()
        content.title = "gtmux"
        content.body = L10n.shared.tr("This is a test notification. No agent was contacted.", "这是一条测试通知，不会向会话发送消息。")
        content.sound = .default
        content.userInfo = ["test": true]
        center.add(UNNotificationRequest(identifier: "gtmux-test-" + UUID().uuidString,
                                        content: content, trigger: nil)) { [weak self] error in
            DispatchQueue.main.async {
                self?.testState = error == nil ? .accepted : .failed
                DiagLog.act("act.notify.test", target: "", outcome: error == nil ? "ok" : "failed",
                            error == nil ? "submitted a test notification to macOS" : "test notification submission failed")
            }
        }
    }

    func openSystemSettings() {
        if let url = URL(string: "x-apple.systempreferences:com.apple.Notifications-Settings.extension?id=com.gtmux.menubar") {
            NSWorkspace.shared.open(url)
        }
    }

    private func register(_ cat: UNNotificationCategory) {
        categories[cat.identifier] = cat
        center.setCategories(Set(categories.values))
    }

    // MARK: queue

    /// Watch the queue dir so a new request is posted near-instantly (a rename
    /// into the dir fires .write), not on the next poll tick.
    private func watch() {
        guard source == nil, now() >= nextWatchAttempt else { return }
        nextWatchAttempt = now().addingTimeInterval(30)
        do {
            try FileManager.default.createDirectory(at: queueDir, withIntermediateDirectories: true,
                                                    attributes: [.posixPermissions: 0o700])
        } catch {
            DiagLog.warn("notify.queue", "cannot create notification queue")
            return
        }
        let fd = open(queueDir.path, O_EVTONLY)
        guard fd >= 0 else { DiagLog.warn("notify.queue", "cannot watch notification queue"); return }
        let watcher = DispatchSource.makeFileSystemObjectSource(
            fileDescriptor: fd, eventMask: [.write, .delete, .rename, .revoke], queue: .main)
        watcher.setEventHandler { [weak self, weak watcher] in
            guard let self, let watcher else { return }
            if !watcher.data.intersection([.delete, .rename, .revoke]).isEmpty {
                watcher.cancel()
                self.source = nil
                self.watch()
            }
            self.drain()
        }
        watcher.setCancelHandler { close(fd) }
        source = watcher
        nextWatchAttempt = .distantPast
        watcher.resume()
    }

    private struct ScannedQueueFile {
        let url: URL
        let request: Request?
    }

    private struct DrainDiskSnapshot {
        let checkedAttentionScopes: Set<String>
        let attentionByScope: [String: Set<String>]
        let files: [ScannedQueueFile]?
    }

    private func drain() {
        guard bundleIdentifier != nil else { return }
        if drainInFlight {
            drainPending = true
            return
        }
        drainInFlight = true
        let dir = queueDir
        let scopes = attentionScopes
        let canReadQueue = !readingSettings && authorization.permission != .checking
        let scanHook = onDiskScanForTesting
        ioQueue.async { [weak self] in
            scanHook?(Thread.isMainThread)
            let snapshot = Self.scanQueueDisk(queueDir: dir, scopes: scopes, readQueueFiles: canReadQueue)
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.applyDrainSnapshot(snapshot)
                self.drainInFlight = false
                if self.drainPending {
                    self.drainPending = false
                    self.drain()
                }
            }
        }
    }

    private static func scanQueueDisk(queueDir: URL, scopes: [String], readQueueFiles: Bool) -> DrainDiskSnapshot {
        let fm = FileManager.default
        // The producer publishes state before each request. List first so the
        // snapshot checked here cannot precede a request in this batch.
        let listed = try? fm.contentsOfDirectory(at: queueDir, includingPropertiesForKeys: nil,
                                                 options: [.skipsHiddenFiles])
        let (checked, attention) = readAttentionSnapshots(queueDir: queueDir, scopes: scopes)
        let scannedFiles: [ScannedQueueFile]?
        if readQueueFiles, let listed {
            scannedFiles = listed
                .sorted(by: { $0.lastPathComponent < $1.lastPathComponent })
                .filter { $0.pathExtension == "json" }
                .map { url in
                    let req: Request? = (try? Data(contentsOf: url)).flatMap { try? JSONDecoder().decode(Request.self, from: $0) }
                    return ScannedQueueFile(url: url, request: req)
                }
        } else {
            scannedFiles = nil
        }
        return DrainDiskSnapshot(checkedAttentionScopes: checked, attentionByScope: attention, files: scannedFiles)
    }

    private func applyDrainSnapshot(_ snapshot: DrainDiskSnapshot) {
        let checkedAttentionScopes = applyAttentionSnapshots(snapshot.attentionByScope)
        sweepHQAttentionIfNeeded(checked: checkedAttentionScopes)
        guard !readingSettings, authorization.permission != .checking, let files = snapshot.files else { return }
        var filesToRemove: [URL] = []
        for entry in files {
            var consume = true
            defer { if consume { filesToRemove.append(entry.url) } }
            guard let req = entry.request else {
                DiagLog.act("act.notify.post", target: "", outcome: "refused",
                            "notification request could not be read", ["reason": "invalid_request"])
                continue
            }
            // Drop stale requests so a backlog (app was closed) doesn't spam on launch.
            if req.ts > 0, now().timeIntervalSince1970 - Double(req.ts) > 30 {
                DiagLog.act("act.notify.post", target: req.pane, outcome: "refused",
                            "a notification was not shown", ["reason": "stale", "kind": req.kind])
                continue
            }
            if req.kind == "attention" {
                if !req.attentionID.isEmpty {
                    guard let scope = attentionScope(req.attentionID) else { continue }
                    if !checkedAttentionScopes.contains(scope) {
                        consume = req.ts <= 0 // hold a fresh request while its state cannot be verified
                        continue
                    }
                    guard attentionActive(req.attentionID) == true else {
                        DiagLog.act("act.notify.post", target: req.attentionID, outcome: "refused",
                                    "HQ attention was already resolved", ["reason": "resolved", "kind": req.kind])
                        continue
                    }
                } else if req.pane.isEmpty, obsoleteLegacyAttention(req.title, req.body, checked: checkedAttentionScopes) {
                    continue
                }
            }
            guard enabled() else { // respect the toggle
                DiagLog.act("act.notify.post", target: req.pane, outcome: "refused",
                            "a notification was not shown", ["reason": "off", "kind": req.kind])
                continue
            }
            guard authorization.allowsDelivery else {
                DiagLog.act("act.notify.post", target: req.pane, outcome: "refused",
                            "notification permission is not available", ["reason": "system_permission", "kind": req.kind])
                continue
            }
            if req.kind == "input", let snapshot = waitingSnapshot, !req.pane.isEmpty, !snapshot.contains(req.pane) {
                DiagLog.act("act.notify.post", target: req.pane, outcome: "refused",
                            "the waiting prompt was already resolved", ["reason": "resolved", "kind": req.kind])
                continue
            }
            post(req)
        }
        if !filesToRemove.isEmpty {
            ioQueue.async {
                let fm = FileManager.default
                for f in filesToRemove { try? fm.removeItem(at: f) }
            }
        }
    }

    @MainActor
    func flushIOForTesting() async {
        for _ in 0..<200 {
            await withCheckedContinuation { cont in
                ioQueue.async {
                    DispatchQueue.main.async { cont.resume() }
                }
            }
            await withCheckedContinuation { cont in
                postQueue.async {
                    DispatchQueue.main.async { cont.resume() }
                }
            }
            if !drainInFlight && !drainPending && !attentionSweepInFlight {
                return
            }
            try? await Task.sleep(nanoseconds: 5_000_000)
        }
    }

    private func post(_ req: Request) {
        let isInput = req.kind == "input"
        let needOptions = isInput && !req.pane.isEmpty
        let pane = req.pane, kind = req.kind, icon = req.icon
        if !needOptions && icon.isEmpty {
            finishPost(req, replyOptions: [], attachment: nil)
            return
        }
        postQueue.async { [weak self] in
            guard let self else { return }
            let opts = needOptions ? self.options(pane) : []
            let att = icon.isEmpty ? nil : self.attachment(icon, kind: kind)
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.finishPost(req, replyOptions: opts, attachment: att)
            }
        }
    }

    private func finishPost(_ req: Request, replyOptions: [ReplyOption], attachment att: UNNotificationAttachment?) {
        // Each consumed queue file is an event. Stable system identifiers replace
        // an older banner without suppressing a later turn on the same pane.
        let content = UNMutableNotificationContent()
        content.title = req.title.isEmpty ? "gtmux" : req.title
        if !req.subtitle.isEmpty { content.subtitle = req.subtitle }
        content.body = req.body
        content.userInfo = ["pane": req.pane]
        if !req.session.isEmpty { content.threadIdentifier = req.session } // coalesce per session
        if let att { content.attachments = [att] }

        let isInput = req.kind == "input"
        let id: String
        if isInput, !req.pane.isEmpty {
            // Build this pane's reply buttons from the agent's real 1/2/3 labels
            // (resolved off-main via `gtmux options`), plus a free-text reply.
            content.categoryIdentifier = replyCategory(for: req.pane, options: replyOptions)
            content.sound = .default
            content.interruptionLevel = .active // respect the user's Focus settings
            id = waitID(req.pane)
        } else if req.kind == "attention" {
            // A failed maintenance operation is not a waiting question or a
            // finished turn. Keep Jump-only actions and normal Focus behavior.
            content.categoryIdentifier = doneCategory
            content.sound = .default
            content.interruptionLevel = .active
            if req.attentionID.isEmpty {
                id = req.pane.isEmpty ? UUID().uuidString : "gtmux-attention-\(req.pane)"
            } else {
                id = hqAttentionPrefix + req.attentionID
            }
        } else {
            content.categoryIdentifier = doneCategory
            content.sound = nil // finished is calm
            id = req.pane.isEmpty ? UUID().uuidString : doneID(req.pane)
        }

        let pane = req.pane, kind = req.kind
        center.add(UNNotificationRequest(identifier: id, content: content, trigger: nil)) { [weak self] error in
            DispatchQueue.main.async {
                guard let self else { return }
                if let error {
                    DiagLog.act("act.notify.post", target: pane, outcome: "failed",
                                "notification submission failed", ["error": error.localizedDescription, "kind": kind])
                } else {
                    if kind == "input", !pane.isEmpty {
                        if let snapshot = self.waitingSnapshot, !snapshot.contains(pane) {
                            self.center.removeDelivered([self.waitID(pane)])
                        } else { self.waitingBanners.insert(pane) }
                    }
                    if kind == "attention", let scope = self.attentionScope(req.attentionID) {
                        let dir = self.queueDir
                        let scopes = self.attentionScopes
                        self.ioQueue.async { [weak self] in
                            let (_, attention) = Self.readAttentionSnapshots(queueDir: dir, scopes: scopes)
                            DispatchQueue.main.async { [weak self] in
                                guard let self else { return }
                                let checked = self.applyAttentionSnapshots(attention)
                                if checked.contains(scope), self.attentionActive(req.attentionID) == false {
                                    self.center.removeDelivered([id])
                                } else {
                                    // A success under unknown state can introduce a
                                    // notification after the last completed sweep.
                                    self.pendingAttentionSweep.insert(scope)
                                    if scope == "relay" { self.replacedLegacyReports.insert(req.attentionID) }
                                }
                                self.sweepHQAttentionIfNeeded(checked: checked)
                            }
                        }
                    }
                    DiagLog.act("act.notify.post", target: pane, outcome: "ok",
                                "submitted a notification to macOS", ["kind": kind])
                }
            }
        }
    }

    private let attentionScopes = ["workspace", "relay", "channel"]

    private static func attentionScope(for identity: String, scopes: [String]) -> String? {
        scopes.first { identity.hasPrefix($0 + "/") && identity.count > $0.count + 1 }
    }

    private func attentionScope(_ identity: String) -> String? {
        Self.attentionScope(for: identity, scopes: attentionScopes)
    }

    private func attentionActive(_ identity: String) -> Bool? {
        guard let scope = attentionScope(identity) else { return nil }
        return hqAttention[scope]?.contains(identity)
    }

    private static func readAttentionSnapshots(queueDir: URL, scopes: [String]) -> (Set<String>, [String: Set<String>]) {
        // A missing or unreadable snapshot is not evidence of resolution.
        let limit = 128 * 1024
        var checked = Set<String>()
        var loaded: [String: Set<String>] = [:]
        for scope in scopes {
            let path = queueDir.appendingPathComponent("hq-\(scope).attention")
            guard let handle = try? FileHandle(forReadingFrom: path) else { continue }
            defer { try? handle.close() }
            guard let data = try? handle.read(upToCount: limit + 1), data.count <= limit,
                  let keys = try? JSONDecoder().decode(Set<String>.self, from: data),
                  keys.allSatisfy({ attentionScope(for: $0, scopes: scopes) == scope }) else { continue }
            checked.insert(scope)
            loaded[scope] = keys
        }
        return (checked, loaded)
    }

    private func applyAttentionSnapshots(_ loaded: [String: Set<String>]) -> Set<String> {
        var checked = Set<String>()
        for (scope, keys) in loaded {
            checked.insert(scope)
            guard hqAttention[scope] != keys else { continue }
            hqAttention[scope] = keys
            pendingAttentionSweep.insert(scope)
        }
        return checked
    }

    private func obsoleteLegacyAttention(_ title: String, _ body: String, checked: Set<String>,
                                         replacing: Set<String> = []) -> Bool {
        switch title {
        case "HQ workspace deadline overdue":
            return checked.contains("workspace")
        case "HQ wake delivery needs attention", "HQ 唤醒投递需要处理":
            return checked.contains("channel")
        case "HQ report still needs attention", "HQ 汇报仍待处理":
            guard checked.contains("relay"),
                  let command = body.range(of: "gtmux relay show ", options: .backwards),
                  let report = body[command.upperBound...].split(separator: " ").first else { return false }
            let identity = "relay/" + String(report)
            return attentionActive(identity) == false || replacing.contains(identity)
        default:
            return false
        }
    }

    private func sweepHQAttentionIfNeeded(checked: Set<String>) {
        // The OS may finish an old process's add after this process's first
        // sweep. Recheck at a bounded cadence even with unchanged state.
        let current = now()
        if current >= nextAttentionSweep { pendingAttentionSweep.formUnion(checked) }
        guard !attentionSweepInFlight, !pendingAttentionSweep.isDisjoint(with: checked) else { return }
        attentionSweepInFlight = true
        nextAttentionSweep = current.addingTimeInterval(60)
        center.delivered { [weak self] notifications in
            guard let self else { return }
            let dir = self.queueDir
            let scopes = self.attentionScopes
            self.ioQueue.async { [weak self] in
                let (_, attention) = Self.readAttentionSnapshots(queueDir: dir, scopes: scopes)
                DispatchQueue.main.async { [weak self] in
                    guard let self else { return }
                    let checked = self.applyAttentionSnapshots(attention)
                    let obsolete = notifications.filter { notification in
                        if notification.identifier.hasPrefix(self.hqAttentionPrefix) {
                            let identity = String(notification.identifier.dropFirst(self.hqAttentionPrefix.count))
                            guard let scope = self.attentionScope(identity), checked.contains(scope) else { return false }
                            return self.attentionActive(identity) == false
                        }
                        return notification.pane.isEmpty && UUID(uuidString: notification.identifier) != nil &&
                            self.obsoleteLegacyAttention(notification.title, notification.body, checked: checked,
                                                         replacing: self.replacedLegacyReports)
                    }
                    if !obsolete.isEmpty { self.center.removeDelivered(obsolete.map(\.identifier)) }
                    // An unreadable scope still owes a sweep, even if its next
                    // successful read matches a snapshot already in memory.
                    self.pendingAttentionSweep.subtract(checked)
                    if checked.contains("relay") { self.replacedLegacyReports.removeAll() }
                    self.attentionSweepInFlight = false
                }
            }
        }
    }

    /// Register (and return the id of) a per-pane category whose action buttons are
    /// the agent's actual choices: "1 · Yes", "2 · …", … + a free-text reply. Falls
    /// back to text-reply + Jump when no menu parses.
    private func replyCategory(for pane: String, options opts: [ReplyOption]) -> String {
        var actions = opts.prefix(3).map { o in
            UNNotificationAction(identifier: "\(replyPrefix)\(o.n)",
                                 title: "\(o.n) · \(o.label)", options: [])
        }
        actions.append(UNTextInputNotificationAction(
            identifier: replyTextAction,
            title: L10n.shared.tr("Reply…", "回复…"),
            options: [],
            textInputButtonTitle: L10n.shared.tr("Send", "发送"),
            textInputPlaceholder: L10n.shared.tr("Type a reply", "输入回复")))
        actions.append(UNNotificationAction(
            identifier: jumpAction, title: L10n.shared.tr("Jump", "跳转"), options: [.foreground]))

        let id = "GTMUX_REPLY_\(pane)"
        register(UNNotificationCategory(identifier: id, actions: actions,
                                        intentIdentifiers: [], options: []))
        return id
    }

    /// Build the notification thumbnail: the agent icon with a STATUS badge in the
    /// corner (kind-specific, matching the popover rows) so a needs-you banner reads
    /// differently at a glance from a finished one — waiting = red "stop" square with
    /// two bars, done = green ✓ disc. Rendered off-main using thread-safe CoreGraphics
    /// and written atomically to a fresh temp PNG (UNNotificationAttachment moves the file).
    private func attachment(_ iconPath: String, kind: String) -> UNNotificationAttachment? {
        Self.makeAttachment(iconPath: iconPath, kind: kind)
    }

    static func renderBadgePNGData(iconPath: String, kind: String) -> Data? {
        guard !iconPath.isEmpty else { return nil }
        let fileURL = URL(fileURLWithPath: iconPath)
        guard let source = CGImageSourceCreateWithURL(fileURL as CFURL, nil),
              let baseImage = CGImageSourceCreateImageAtIndex(source, 0, nil) else {
            return nil
        }
        let px = 96
        let s = CGFloat(px)
        let colorSpace = CGColorSpace(name: CGColorSpace.sRGB) ?? CGColorSpaceCreateDeviceRGB()
        guard let ctx = CGContext(
            data: nil,
            width: px,
            height: px,
            bitsPerComponent: 8,
            bytesPerRow: 0,
            space: colorSpace,
            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
        ) else {
            return nil
        }

        ctx.interpolationQuality = .high
        ctx.draw(baseImage, in: CGRect(x: 0, y: 0, width: s, height: s))

        let white = CGColor(colorSpace: colorSpace, components: [1, 1, 1, 1])!
        let waitingRed = CGColor(colorSpace: colorSpace, components: [0xEF / 255.0, 0x44 / 255.0, 0x44 / 255.0, 1])!
        let attentionOrange = CGColor(colorSpace: colorSpace, components: [0xF5 / 255.0, 0x9E / 255.0, 0x0B / 255.0, 1])!
        let idleGreen = CGColor(colorSpace: colorSpace, components: [0x22 / 255.0, 0xC5 / 255.0, 0x5E / 255.0, 1])!

        // Badge bottom-right (CoreGraphics origin is bottom-left), matching popover .badge.
        let d: CGFloat = 42
        let rect = CGRect(x: s - d - 1, y: 1, width: d, height: d)
        let ring = rect.insetBy(dx: -3, dy: -3)

        if kind == "input" {
            ctx.setFillColor(white)
            ctx.addPath(CGPath(roundedRect: ring, cornerWidth: 13, cornerHeight: 13, transform: nil))
            ctx.fillPath()

            ctx.setFillColor(waitingRed)
            ctx.addPath(CGPath(roundedRect: rect, cornerWidth: 10, cornerHeight: 10, transform: nil))
            ctx.fillPath()

            ctx.setFillColor(white) // two vertical bars = the "waiting for you" glyph
            let bw = d * 0.13, bh = d * 0.44, gap = d * 0.16
            let cy = rect.midY - bh / 2
            let leftBar = CGRect(x: rect.midX - gap / 2 - bw, y: cy, width: bw, height: bh)
            let rightBar = CGRect(x: rect.midX + gap / 2, y: cy, width: bw, height: bh)
            ctx.addPath(CGPath(roundedRect: leftBar, cornerWidth: bw / 2, cornerHeight: bw / 2, transform: nil))
            ctx.addPath(CGPath(roundedRect: rightBar, cornerWidth: bw / 2, cornerHeight: bw / 2, transform: nil))
            ctx.fillPath()
        } else if kind == "attention" {
            ctx.setFillColor(white)
            ctx.fillEllipse(in: ring)
            ctx.setFillColor(attentionOrange)
            ctx.fillEllipse(in: rect)
            ctx.setFillColor(white)
            let stem = CGRect(x: rect.midX - 2, y: rect.minY + 16, width: 4, height: 18)
            ctx.addPath(CGPath(roundedRect: stem, cornerWidth: 2, cornerHeight: 2, transform: nil))
            ctx.fillPath()
            ctx.fillEllipse(in: CGRect(x: rect.midX - 2, y: rect.minY + 8, width: 4, height: 4))
        } else {
            ctx.setFillColor(white)
            ctx.fillEllipse(in: ring)
            ctx.setFillColor(idleGreen)
            ctx.fillEllipse(in: rect)
            ctx.setStrokeColor(white)
            ctx.setLineWidth(4)
            ctx.setLineCap(.round)
            ctx.setLineJoin(.round)
            ctx.beginPath()
            ctx.move(to: CGPoint(x: rect.minX + d * 0.28, y: rect.minY + d * 0.52))
            ctx.addLine(to: CGPoint(x: rect.minX + d * 0.43, y: rect.minY + d * 0.36))
            ctx.addLine(to: CGPoint(x: rect.minX + d * 0.74, y: rect.minY + d * 0.66))
            ctx.strokePath()
        }

        guard let outImage = ctx.makeImage(),
              let outData = CFDataCreateMutable(nil, 0),
              let dest = CGImageDestinationCreateWithData(outData, UTType.png.identifier as CFString, 1, nil) else {
            return nil
        }
        CGImageDestinationAddImage(dest, outImage, nil)
        guard CGImageDestinationFinalize(dest) else { return nil }
        return outData as Data
    }

    static func makeAttachment(
        iconPath: String,
        kind: String,
        tempDir: URL = URL(fileURLWithPath: NSTemporaryDirectory()),
        builder: (String, URL) throws -> UNNotificationAttachment = {
            try UNNotificationAttachment(identifier: $0, url: $1, options: nil)
        }
    ) -> UNNotificationAttachment? {
        guard let png = renderBadgePNGData(iconPath: iconPath, kind: kind) else { return nil }
        let tmp = tempDir.appendingPathComponent("gtmux-icon-\(UUID().uuidString).png")
        do {
            try png.write(to: tmp, options: .atomic)
            return try builder("icon", tmp)
        } catch {
            try? FileManager.default.removeItem(at: tmp)
            dbg("notifications: attachment failed \(error)")
            return nil
        }
    }

    static func readOptions(_ pane: String) -> [ReplyOption] {
        let data = GtmuxCLI.capturePoll(["options", pane], timeout: 3) ?? Data("[]".utf8)
        return (try? JSONDecoder().decode([ReplyOption].self, from: data)) ?? []
    }

    // MARK: UNUserNotificationCenterDelegate

    /// Show the banner + play the sound even when gtmux is the frontmost app.
    func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        willPresent notification: UNNotification,
        withCompletionHandler handler: @escaping (UNNotificationPresentationOptions) -> Void
    ) {
        handler([.banner, .sound])
    }

    /// Click (or the Jump action) → land on the pane that finished.
    func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        didReceive response: UNNotificationResponse,
        withCompletionHandler handler: @escaping () -> Void
    ) {
        if response.notification.request.content.userInfo["test"] as? Bool == true { handler(); return }
        let pane = response.notification.request.content.userInfo["pane"] as? String ?? ""
        let action = response.actionIdentifier
        let userText = (response as? UNTextInputNotificationResponse)?.userText
        dispatchNotificationAction(action: action, pane: pane, userText: userText, completion: handler)
    }

    /// Hop onto the main queue before mutating `waitingBanners` or invoking AppDelegate
    /// callbacks, since `UNUserNotificationCenterDelegate` may deliver responses off-main.
    func dispatchNotificationAction(
        action: String,
        pane: String,
        userText: String? = nil,
        completion: @escaping () -> Void
    ) {
        let work = { [weak self] in
            defer { completion() }
            guard let self else { return }
            switch action {
            case UNNotificationDismissActionIdentifier:
                break
            case self.replyTextAction:
                if let text = userText, !text.isEmpty {
                    self.onSendText?(pane, text)
                    self.waitingBanners.remove(pane)
                }
            case let a where a.hasPrefix(self.replyPrefix):
                if let n = Int(a.dropFirst(self.replyPrefix.count)) {
                    self.onSend?(pane, n)
                    self.waitingBanners.remove(pane)
                }
            default:
                // JUMP action or the default click → land on the pane.
                self.onJump?(pane)
            }
        }
        if Thread.isMainThread {
            work()
        } else {
            DispatchQueue.main.async(execute: work)
        }
    }
}

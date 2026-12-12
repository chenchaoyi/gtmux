import AppKit
import SwiftUI

struct DesktopChatStep: Decodable, Equatable {
    let title: String
    let detail: String?
    var operation: String? = nil
    var input: String? = nil
    var inputKind: String? = nil
    var workdir: String? = nil
    var detailsTruncated: Bool? = nil
    enum CodingKeys: String, CodingKey {
        case title, detail, operation, input, workdir
        case inputKind = "input_kind", detailsTruncated = "details_truncated"
    }
}
struct DesktopChatSegment: Decodable, Equatable {
    let text: String?
    let steps: [DesktopChatStep]?
}
struct DesktopChatTurn: Decodable, Equatable {
    let prompt: String
    let response: String
    let segments: [DesktopChatSegment]?
    let time: String?
    var agent: String? = nil
    var from: DesktopChatSender? = nil
    var sessionID: String? = nil
    enum CodingKeys: String, CodingKey {
        case prompt, response, segments, time, agent, from
        case sessionID = "session_id"
    }
}
struct DesktopChatSnapshot: Decodable, Equatable {
    let turns: [DesktopChatTurn]?
    let dropped: Int
    let etag: String?
    let unchanged: Bool?
}

enum DesktopConversationPollingState: Equatable {
    case active
    case visibleInactive
    case paused

    var interval: TimeInterval? {
        switch self {
        case .active: return 2
        case .visibleInactive: return 6
        case .paused: return nil
        }
    }

    static func evaluate(isVisible: Bool, isMiniaturized: Bool, isOccluded: Bool, appIsActive: Bool) -> Self {
        guard isVisible, !isMiniaturized, !isOccluded else { return .paused }
        return appIsActive ? .active : .visibleInactive
    }

    static func from(window: NSWindow?, appIsActive: Bool) -> Self {
        guard let window else { return .paused }
        return evaluate(
            isVisible: window.isVisible,
            isMiniaturized: window.isMiniaturized,
            isOccluded: !window.occlusionState.contains(.visible),
            appIsActive: appIsActive
        )
    }
}

final class DesktopConversationModel: ObservableObject {
    let agent: Agent
    @Published var turns: [DesktopChatTurn] = []
    @Published var dropped = 0
    @Published var loading = true
    @Published var failed = false
    private(set) var etag: String?
    private(set) var scheduledInterval: TimeInterval?
    private(set) var pollingPaused = false
    private var stopped = true
    private var busy = false
    private var generation = 0
    private var timer: DispatchWorkItem?
    private let capture: ([String]) -> (status: Int32, stdout: String, stderr: String)
    private let pollingState: () -> DesktopConversationPollingState
    private let scheduleWork: (TimeInterval, DispatchWorkItem) -> Void
    private let notificationCenter: NotificationCenter
    private weak var observedWindow: NSWindow?
    private var observers: [NSObjectProtocol] = []

    var activeObserverCountForTesting: Int { observers.count }

    init(agent: Agent,
         pollingState: @escaping () -> DesktopConversationPollingState = { .active },
         notificationCenter: NotificationCenter = .default,
         scheduleWork: @escaping (TimeInterval, DispatchWorkItem) -> Void = { interval, item in
             DispatchQueue.main.asyncAfter(deadline: .now() + interval, execute: item)
         },
         capture: @escaping ([String]) -> (status: Int32, stdout: String, stderr: String) = {
             GtmuxCLI.captureBounded($0, timeout: 15, outputLimit: 4_194_304)
         }) {
        self.agent = agent
        self.pollingState = pollingState
        self.notificationCenter = notificationCenter
        self.scheduleWork = scheduleWork
        self.capture = capture
    }

    convenience init(agent: Agent,
                     active: @escaping () -> Bool,
                     capture: @escaping ([String]) -> (status: Int32, stdout: String, stderr: String) = {
                         GtmuxCLI.captureBounded($0, timeout: 15, outputLimit: 4_194_304)
                     }) {
        self.init(agent: agent, pollingState: { active() ? .active : .paused }, capture: capture)
    }

    deinit {
        detachObservers()
        timer?.cancel()
    }

    static func arguments(id: String, etag: String?) -> [String] {
        ["transcript", id, "--json"] + (etag.map { ["--etag", $0] } ?? [])
    }

    func attachWindow(_ window: NSWindow) {
        observedWindow = window
        if !stopped {
            registerObservers(for: window)
        }
    }

    func start() {
        guard stopped else { return }
        stopped = false
        generation += 1
        if let window = observedWindow {
            registerObservers(for: window)
        }
        refresh()
    }

    func stop() {
        stopped = true
        generation += 1
        timer?.cancel()
        timer = nil
        scheduledInterval = nil
        pollingPaused = false
        detachObservers()
    }

    func visibilityDidChange() {
        guard !stopped else { return }
        let state = pollingState()
        guard let interval = state.interval else {
            timer?.cancel()
            timer = nil
            scheduledInterval = nil
            pollingPaused = true
            return
        }
        if pollingPaused {
            pollingPaused = false
            if !busy {
                refresh()
            }
            return
        }
        if scheduledInterval != interval, !busy {
            if state == .active {
                refresh()
            } else {
                schedule()
            }
        }
    }

    func refresh() {
        guard !stopped && !busy else { return }
        timer?.cancel()
        timer = nil
        scheduledInterval = nil
        guard pollingState() != .paused else {
            pollingPaused = true
            return
        }
        pollingPaused = false
        busy = true
        let token = generation
        let args = Self.arguments(id: agent.sessionID, etag: etag) + (agent.homeID.isEmpty ? [] : ["--home-id", agent.homeID])
        let capture = capture
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            let result = capture(args)
            DispatchQueue.main.async { [weak self] in
                guard let self else { return }
                self.busy = false
                guard !self.stopped else { return }
                guard self.generation == token else { self.refresh(); return }
                self.loading = false
                if result.status == 0, let data = result.stdout.data(using: .utf8),
                   let snapshot = try? JSONDecoder().decode(DesktopChatSnapshot.self, from: data),
                   snapshot.unchanged == true || snapshot.turns != nil {
                    self.failed = false
                    if snapshot.unchanged != true {
                        self.turns = snapshot.turns ?? []; self.dropped = snapshot.dropped; self.etag = snapshot.etag
                    }
                } else { self.failed = true }
                self.schedule()
            }
        }
    }

    private func schedule() {
        guard !stopped else { return }
        timer?.cancel()
        timer = nil
        guard let interval = pollingState().interval else {
            scheduledInterval = nil
            pollingPaused = true
            return
        }
        pollingPaused = false
        scheduledInterval = interval
        let item = DispatchWorkItem { [weak self] in self?.refresh() }
        timer = item
        scheduleWork(interval, item)
    }

    private func registerObservers(for window: NSWindow) {
        detachObservers()
        let notify: (Notification) -> Void = { [weak self] _ in
            if Thread.isMainThread {
                self?.visibilityDidChange()
            } else {
                DispatchQueue.main.async { [weak self] in
                    self?.visibilityDidChange()
                }
            }
        }
        let entries: [(Notification.Name, Any?)] = [
            (NSWindow.didChangeOcclusionStateNotification, window),
            (NSWindow.didMiniaturizeNotification, window),
            (NSWindow.didDeminiaturizeNotification, window),
            (NSApplication.didBecomeActiveNotification, nil),
            (NSApplication.didResignActiveNotification, nil),
        ]
        observers = entries.map { name, object in
            notificationCenter.addObserver(forName: name, object: object, queue: nil, using: notify)
        }
    }

    private func detachObservers() {
        for token in observers {
            notificationCenter.removeObserver(token)
        }
        observers.removeAll()
    }
}

final class DesktopConversationController: NSObject, NSWindowDelegate {
    static let shared = DesktopConversationController()
    private var window: NSWindow?
    private var model: DesktopConversationModel?
    func show(agent: Agent, l10n: L10n) {
        guard agent.readableConversation && !agent.sessionID.isEmpty else { return }
        model?.stop(); window?.close()
        let w = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 840, height: 720),
                         styleMask: [.titled, .closable, .resizable, .miniaturizable], backing: .buffered, defer: false)
        w.isReleasedWhenClosed = false
        w.minSize = NSSize(width: 520, height: 420)
        w.title = agent.primary.isEmpty ? l10n.tr("conversation", "会话") : agent.primary
        let model = DesktopConversationModel(
            agent: agent,
            pollingState: { [weak w] in
                DesktopConversationPollingState.from(window: w, appIsActive: NSApp.isActive)
            }
        )
        model.attachWindow(w)
        self.model = model
        w.contentView = NSHostingView(rootView: DesktopConversationView(model: model, l10n: l10n))
        w.delegate = self; window = w; w.center()
        NSApp.activate(ignoringOtherApps: true); w.makeKeyAndOrderFront(nil); model.start()
    }
    func windowWillClose(_ notification: Notification) { model?.stop(); model = nil; window = nil }
}

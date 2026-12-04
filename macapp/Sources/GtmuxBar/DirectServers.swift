import SwiftUI

// Choosing a Direct server (openspec/changes/direct-server-choice).
//
// Direct was one server, so a user in another part of the world paid for the distance and
// an outage had nowhere to go. The servers are configuration the provisioner serves, and
// this screen renders whatever it returns: a server the operator adds today shows up here
// without a new version of this app.
//
// This surface stays a CONSUMER of the CLI, as every other part of it is: it reads
// `gtmux tunnel --servers --json` and calls `gtmux tunnel --server <id>`.

struct DirectServer: Identifiable, Decodable, Equatable {
    let id: String
    let url: String
    let region: String?
    let name: String
    let current: Bool
    let accepting: Bool
    let answering: Bool
    let rttMS: Int?

    enum CodingKeys: String, CodingKey {
        case id, url, region, name, current, accepting, answering
        case rttMS = "rtt_ms"
    }

    /// What the reader is told about the round trip. A server that did not answer says so:
    /// it is why their phone cannot reach this Mac, and the reason to move.
    func roundTrip(_ l10n: L10n) -> String {
        guard answering, let ms = rttMS else { return l10n.tr("no answer", "没有回应") }
        return "\(ms) ms"
    }

    func markingCurrent(_ selectedID: String) -> DirectServer {
        DirectServer(id: id, url: url, region: region, name: name,
                     current: id == selectedID, accepting: accepting,
                     answering: answering, rttMS: rttMS)
    }
}

/// ServerStore loads the list and performs a move, both through the CLI.
final class DirectServerStore: ObservableObject {
    // Both Mac windows edit the same active server. Sharing this store keeps their
    // selected row and measurements in sync when either window moves the route.
    static let shared = DirectServerStore()
    @Published var servers: [DirectServer] = []
    @Published var loading = false
    /// When the round trips were taken. A number with no time on it is not a measurement,
    /// and before this the figures were frozen at whenever the window opened.
    @Published var measuredAt: Date?
    @Published var moving: String? // the id being moved to
    @Published var lastError: String?

    typealias LoadResult = (status: Int32, stdout: String, stderr: String)
    private let fetch: () -> LoadResult

    init(fetch: @escaping () -> LoadResult = {
        // Two provisioner attempts (15s each), then parallel route probes (5s).
        GtmuxCLI.captureBounded(["tunnel", "--servers", "--json"], timeout: 40)
    }) {
        self.fetch = fetch
    }

    /// NSWindow is retained after close; reopening does not reliably run onAppear.
    func windowOpened(direct: Bool, l10n: L10n) {
        configureLanguage(l10n)
        if direct { load() }
    }

    func configureLanguage(_ l10n: L10n) {
        l10nFallback = l10n.tr("Unable to load routes. Try again.", "线路加载失败，请重试。")
        timeoutMessage = l10n.tr("Loading routes timed out. Try again.", "线路加载超时，请重试。")
    }

    func selectCurrent(_ id: String) {
        servers = servers.map { $0.markingCurrent(id) }
    }

    func load() {
        // A refresh started during a move can finish with the previous route and
        // overwrite the new selection. The move starts its own fresh load once done.
        guard !loading, moving == nil else { return }
        loading = true
        lastError = nil
        DispatchQueue.global().async {
            let result = self.fetch()
            let parsed = result.status == 0 ? Self.decode(Data(result.stdout.utf8)) : nil
            if parsed == nil {
                // Do not persist raw CLI output: endpoints may contain private addresses.
                DiagLog.warn("routes.load.failed", "Could not load route list", [
                    "exit": Int(result.status),
                    "reason": result.status == -2 ? "timeout" : result.status == 0 ? "invalid_response" : "command_failed",
                ])
            }
            DispatchQueue.main.async {
                self.loading = false
                if let list = parsed {
                    self.servers = list
                    self.measuredAt = Date()
                } else {
                    // Keep the last successful list and its measurement timestamp.
                    self.lastError = result.status == -2 ? self.timeoutMessage : self.l10nFallback
                }
            }
        }
    }

    func move(to id: String, done: @escaping (Bool) -> Void) {
        guard moving == nil, !loading else { return }
        moving = id
        lastError = nil
        DispatchQueue.global().async {
            let res = GtmuxCLI.captureResult(["tunnel", "--server", id])
            DispatchQueue.main.async {
                self.moving = nil
                if res.status != 0 {
                    self.lastError = res.stderr
                    done(false)
                    return
                }
                // The pairing verdict names the destination immediately after done.
                // Publish the selected route before fetching fresh measurements, or it
                // briefly says it moved to the server that was active before the move.
                self.selectCurrent(id)
                self.load()
                done(true)
            }
        }
    }

    /// The message shown when the list could not be read at all. Set by the view, which is
    /// where the reader's language lives.
    var l10nFallback = "Unable to load routes. Try again."
    private var timeoutMessage = "Loading routes timed out. Try again."

    /// The name of the server in use, as the reader reads it ("" when unknown). The
    /// pairing window says where it just moved TO, and an id would not be that place.
    func currentName(_ l10n: L10n) -> String {
        servers.first(where: { $0.current })?.name ?? ""
    }

    static func decode(_ data: Data) -> [DirectServer]? {
        struct Reply: Decodable { let servers: [DirectServer] }
        guard let reply = try? JSONDecoder().decode(Reply.self, from: data) else { return nil }
        return reply.servers
    }
}

/// The route list and its move confirmation are the same in Preferences and Pairing.
/// A caller may refresh its own reachability verdict after a successful move.
struct DirectServerChoice: View {
    @ObservedObject var store: DirectServerStore
    @ObservedObject var l10n: L10n
    var controlWidth: CGFloat? = nil
    var onMoved: () -> Void = {}

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Label(l10n.tr("Route", "线路"), systemImage: "globe")
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(.secondary)
            DirectServerList(store: store, l10n: l10n) { picked in
                guard directMoveConfirmation(picked, l10n: l10n).runModal() == .alertFirstButtonReturn else { return }
                store.move(to: picked.id) { ok in
                    if ok { onMoved() }
                }
            }
        }
        .frame(width: controlWidth, alignment: .leading)
        .frame(maxWidth: controlWidth == nil ? .infinity : nil, alignment: .leading)
        .onAppear {
            store.configureLanguage(l10n)
            store.load()
        }
    }

}

/// The list itself: region, round trip, and which one is in use. No address is printed
/// here — an address belongs to one server, so it belongs on that server's own row when it
/// is opened, not in a list of places.
struct DirectServerList: View {
    @ObservedObject var store: DirectServerStore
    let l10n: L10n
    /// Asked before a move, because a move has consequences for already-paired devices.
    let confirm: (DirectServer) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            ForEach(Array(store.servers.enumerated()), id: \.element.id) { i, s in
                if i > 0 { Divider().padding(.leading, 8) }
                row(s)
            }
            if let e = store.lastError {
                Text(e).font(.system(size: 10)).foregroundStyle(.secondary).lineLimit(3)
                    .padding(.horizontal, 8).padding(.top, 6)
            } else if store.servers.isEmpty {
                Text(store.loading
                        ? l10n.tr("Measuring…", "正在测…")
                        : l10n.tr("No Direct server is configured.", "未配置直连服务器。"))
                    .font(.system(size: 10)).foregroundStyle(.secondary)
                    .padding(.horizontal, 8).padding(.vertical, 6)
            }
            Divider().padding(.leading, 8)
            measuredLine.padding(.horizontal, 8).padding(.vertical, 6)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder private func row(_ s: DirectServer) -> some View {
        Button {
            guard pickableRoute(s), store.moving == nil, !store.loading else { return }
            confirm(s)
        } label: {
            HStack(spacing: 8) {
                // Colour says one thing only: whether the server answered.
                Circle()
                    .fill(s.answering ? Theme.Status.idle : Theme.Status.waiting)
                    .frame(width: 6, height: 6)
                // The name is the place; an id like cn-shanghai is not one.
                Text(s.name)
                    .font(.system(size: 12, weight: s.current ? .semibold : .regular))
                    .foregroundStyle(.primary)
                Spacer(minLength: 8)
                Text(s.roundTrip(l10n))
                    .font(.system(size: 11).monospacedDigit())
                    .foregroundStyle(.secondary)
                if s.current {
                    Text(l10n.tr("In use", "正在使用"))
                        .font(.system(size: 10, weight: .medium))
                        .foregroundStyle(.secondary)
                    // A check, not a dimming. The row you are on is the one that must read
                    // loudest; `.disabled` faded it instead, which said "broken".
                    Image(systemName: "checkmark")
                        .font(.system(size: 12, weight: .bold))
                        .foregroundStyle(Color.accentColor)
                } else if store.moving == s.id {
                    ProgressView().controlSize(.small)
                } else if !s.accepting {
                    Text(l10n.tr("closed", "不接新设备")).font(.system(size: 10)).foregroundStyle(.tertiary)
                }
            }
            .padding(.vertical, 7).padding(.horizontal, 8)
            .frame(maxWidth: .infinity)
            .background(s.current ? Color.accentColor.opacity(0.10) : Color.clear)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        // Not `.disabled`: that greys the row out. The row in use simply does nothing when
        // clicked, and a move in flight takes the clicks away without fading anything.
        .allowsHitTesting(pickableRoute(s) && store.moving == nil && !store.loading)
    }

    /// The line under the rows: when these figures were taken, and a way to take them
    /// again. They are measurements, and a measurement with no time on it says nothing.
    @ViewBuilder var measuredLine: some View {
        HStack(spacing: 8) {
            TimelineView(.periodic(from: .now, by: 5)) { context in
                Text(routeMeasurementLabel(at: store.measuredAt, now: context.date,
                                           loading: store.loading, l10n: l10n))
                    .font(.system(size: 10)).foregroundStyle(.tertiary)
                    .help(l10n.tr("Round-trip latency from this Mac to each route.", "显示本机到各线路的往返延迟。"))
            }
            Spacer(minLength: 0)
            Button(store.lastError != nil ? l10n.tr("Retry", "重试") : l10n.tr("Refresh", "刷新")) { store.load() }
                .accessibilityIdentifier("routes.refresh")
                .buttonStyle(.plain)
                .font(.system(size: 11))
                .foregroundStyle(Color.accentColor)
                .disabled(store.loading || store.moving != nil)
        }
    }

}

/// Keep the status short and name the measurement. The measurement origin lives in help.
func routeMeasurementLabel(at: Date?, now: Date, loading: Bool, l10n: L10n) -> String {
    if loading { return l10n.tr("Measuring latency…", "正在测量延迟…") }
    guard let at else { return l10n.tr("Latency: not measured yet", "延迟：尚未测量") }
    let seconds = max(0, Int(now.timeIntervalSince(at)))
    if seconds < 10 { return l10n.tr("Latency: measured just now", "延迟：刚刚测得") }
    if seconds < 60 {
        return l10n.tr("Latency: measured \(seconds)s ago", "延迟：\(seconds) 秒前测得")
    }
    return l10n.tr("Latency: measured \(seconds / 60)m ago", "延迟：\(seconds / 60) 分钟前测得")
}

/// pickableRoute: whether a row is a choice. The row in use is not — you are already
/// there — and that is expressed by taking its clicks away, never by fading it out: the
/// row that reads loudest must be the one you are on (2026-09-23).
func pickableRoute(_ s: DirectServer) -> Bool { !s.current }

/// codeLeft is the pairing code's countdown, m:ss, or nil once there is none left to
/// show. "The code expires in 5 minutes" was the same sentence a second before it died.
func codeLeft(_ expiresAt: Date, now: Date) -> String? {
    let left = Int(expiresAt.timeIntervalSince(now).rounded())
    guard left > 0 else { return nil }
    return String(format: "%d:%02d", left / 60, left % 60)
}

/// What a move costs, said BEFORE it happens: a device that has connected before follows on
/// its own, one that only ever scanned has to scan again, and links minted before the move
/// stop working. Discovering any of that afterwards is what this exists to prevent.
func directMoveConfirmation(_ s: DirectServer, l10n: L10n) -> NSAlert {
    let a = NSAlert()
    a.messageText = l10n.tr("Move this Mac to \(s.name)?", "把这台 Mac 换到「\(s.name)」？")
    a.informativeText = l10n.tr(
        """
        A phone that has connected to this Mac before follows on its own.

        A device that paired but never connected has to scan the pairing code again, and \
        guest links made before the move stop working.
        """,
        """
        之前连上来过的手机会自己跟过来。

        只扫过码、还没连上来过的设备要重新扫一次；换之前发出的分享链接会失效。
        """)
    a.addButton(withTitle: l10n.tr("Move", "换过去"))
    a.addButton(withTitle: l10n.tr("Cancel", "取消"))
    return a
}

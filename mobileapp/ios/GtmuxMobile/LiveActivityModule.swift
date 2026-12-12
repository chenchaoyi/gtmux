import ActivityKit
import Foundation
import React

// Serializes all ActivityKit lifecycle work (start / update / end) so rapid
// state flips never race `Activity.request` against `act.end`, and maintains
// per-server Live Activity cards independently for multi-host fleets.
@available(iOS 16.1, *)
private actor LiveActivityCoordinator {
  private var tokenTasks: [String: Task<Void, Never>] = [:]
  private var stateTasks: [String: Task<Void, Never>] = [:]
  private var tokensByKey: [String: String] = [:]
  private var pushToStartToken: String = ""
  private var pushToStartTask: Task<Void, Never>?

  private let staleWindow: TimeInterval = 40 * 60

  private static func keyFor(server: String, serverId: String) -> String {
    let sid = serverId.trimmingCharacters(in: .whitespacesAndNewlines)
    if !sid.isEmpty { return "id:" + sid }
    return "name:" + server.trimmingCharacters(in: .whitespacesAndNewlines)
  }

  private static func keyForActivity(_ act: Activity<GtmuxActivityAttributes>) -> String {
    keyFor(server: act.attributes.server, serverId: act.attributes.serverId)
  }

  private static func relevanceScore(_ st: GtmuxActivityAttributes.ContentState) -> Double {
    if st.waiting > 0 { return 100 }
    if st.errored > 0 { return 90 }
    if st.working > 0 || st.bg > 0 || st.running > 0 { return 60 }
    if st.idle > 0 { return 20 }
    return 10
  }

  func startObservingPushToStart(onToken: @escaping @Sendable (String) -> Void) {
    if #available(iOS 17.2, *) {
      guard pushToStartTask == nil else { return }
      pushToStartTask = Task {
        for await data in Activity<GtmuxActivityAttributes>.pushToStartTokenUpdates {
          if Task.isCancelled { break }
          let hex = data.map { String(format: "%02x", $0) }.joined()
          self.setPushToStartToken(hex)
          onToken(hex)
        }
      }
    }
  }

  private func setPushToStartToken(_ hex: String) {
    pushToStartToken = hex
  }

  func currentPushToStartToken() -> String {
    if !pushToStartToken.isEmpty { return pushToStartToken }
    if #available(iOS 17.2, *), let data = Activity<GtmuxActivityAttributes>.pushToStartToken {
      let hex = data.map { String(format: "%02x", $0) }.joined()
      pushToStartToken = hex
      return hex
    }
    return ""
  }

  func currentToken(server: String, serverId: String) -> String {
    let wantAll = server.isEmpty && serverId.isEmpty
    let key = Self.keyFor(server: server, serverId: serverId)
    if !wantAll, let cached = tokensByKey[key], !cached.isEmpty {
      return cached
    }
    if wantAll, let anyCached = tokensByKey.values.first(where: { !$0.isEmpty }) {
      return anyCached
    }
    // Cold-start fallback: read directly from ActivityKit's live list so a
    // killed/restarted app still recovers the running card's push token.
    for act in Activity<GtmuxActivityAttributes>.activities {
      if !wantAll && !Self.matchesActivity(act, server: server, serverId: serverId) {
        continue
      }
      if let data = act.pushToken {
        let hex = data.map { String(format: "%02x", $0) }.joined()
        if !hex.isEmpty {
          tokensByKey[Self.keyForActivity(act)] = hex
          return hex
        }
      }
    }
    return ""
  }

  /// Match an existing Live Activity to a target host without cross-host collisions:
  /// - When both sides have a non-empty serverId, match strictly on serverId (never
  ///   fall back to display name, which can collide across Macs like "MacBook Pro").
  /// - When either side is a legacy empty-serverId card/caller, match only on a
  ///   non-empty display name so empty server strings never wildcard-match another host.
  static func matchesActivity(
    activityServer: String,
    activityServerId: String,
    server: String,
    serverId: String
  ) -> Bool {
    let sid = serverId.trimmingCharacters(in: .whitespacesAndNewlines)
    let actSid = activityServerId.trimmingCharacters(in: .whitespacesAndNewlines)
    if !sid.isEmpty && !actSid.isEmpty {
      return actSid == sid
    }
    let srv = server.trimmingCharacters(in: .whitespacesAndNewlines)
    let actSrv = activityServer.trimmingCharacters(in: .whitespacesAndNewlines)
    return !srv.isEmpty && actSrv == srv
  }

  private static func matchesActivity(
    _ act: Activity<GtmuxActivityAttributes>,
    server: String,
    serverId: String
  ) -> Bool {
    matchesActivity(
      activityServer: act.attributes.server,
      activityServerId: act.attributes.serverId,
      server: server,
      serverId: serverId
    )
  }

  func startOrUpdate(
    state: GtmuxActivityAttributes.ContentState,
    server: String,
    serverId: String,
    onToken: @escaping @Sendable (String, String, String) -> Void,
    onState: @escaping @Sendable (String, String, String) -> Void
  ) async throws -> String {
    let matches = Activity<GtmuxActivityAttributes>.activities.filter { act in
      Self.matchesActivity(act, server: server, serverId: serverId)
    }

    // Reuse an existing card for this server ONLY if both static attributes still match
    // (a renamed host or a legacy empty-serverId card being backfilled is cleanly replaced).
    if let existing = matches.first,
       existing.attributes.server == server,
       existing.attributes.serverId == serverId,
       matches.count == 1 {
      observeActivity(existing, onToken: onToken, onState: onState)
      await applyUpdate(existing, state)
      return existing.id
    }

    // End duplicates, legacy empty-serverId cards, or renamed cards for THIS server only.
    for stale in matches {
      cancelObservers(for: stale.id)
      tokensByKey.removeValue(forKey: Self.keyForActivity(stale))
      await stale.end(dismissalPolicy: .immediate)
    }

    let attrs = GtmuxActivityAttributes(server: server, serverId: serverId)
    let act: Activity<GtmuxActivityAttributes>
    if #available(iOS 16.2, *) {
      act = try Activity.request(
        attributes: attrs,
        content: ActivityContent(
          state: state,
          staleDate: Date().addingTimeInterval(staleWindow),
          relevanceScore: Self.relevanceScore(state)
        ),
        pushType: .token
      )
    } else {
      act = try Activity.request(attributes: attrs, contentState: state, pushType: .token)
    }
    observeActivity(act, onToken: onToken, onState: onState)
    return act.id
  }

  func update(
    state: GtmuxActivityAttributes.ContentState,
    server: String,
    serverId: String,
    onToken: @escaping @Sendable (String, String, String) -> Void,
    onState: @escaping @Sendable (String, String, String) -> Void
  ) async {
    let wantAll = server.isEmpty && serverId.isEmpty
    for act in Activity<GtmuxActivityAttributes>.activities {
      if !wantAll && !Self.matchesActivity(act, server: server, serverId: serverId) {
        continue
      }
      observeActivity(act, onToken: onToken, onState: onState)
      await applyUpdate(act, state)
    }
  }

  func end(server: String, serverId: String) async {
    let wantAll = server.isEmpty && serverId.isEmpty
    for act in Activity<GtmuxActivityAttributes>.activities {
      if !wantAll && !Self.matchesActivity(act, server: server, serverId: serverId) {
        continue
      }
      cancelObservers(for: act.id)
      tokensByKey.removeValue(forKey: Self.keyForActivity(act))
      await act.end(dismissalPolicy: .immediate)
    }
    if wantAll {
      tokensByKey.removeAll()
    }
  }

  private func applyUpdate(_ act: Activity<GtmuxActivityAttributes>, _ s: GtmuxActivityAttributes.ContentState) async {
    if #available(iOS 16.2, *) {
      await act.update(ActivityContent(
        state: s,
        staleDate: Date().addingTimeInterval(staleWindow),
        relevanceScore: Self.relevanceScore(s)
      ))
    } else {
      await act.update(using: s)
    }
  }

  private func cancelObservers(for actId: String) {
    tokenTasks.removeValue(forKey: actId)?.cancel()
    stateTasks.removeValue(forKey: actId)?.cancel()
  }

  private func observeActivity(
    _ act: Activity<GtmuxActivityAttributes>,
    onToken: @escaping @Sendable (String, String, String) -> Void,
    onState: @escaping @Sendable (String, String, String) -> Void
  ) {
    let actId = act.id
    let srv = act.attributes.server
    let sid = act.attributes.serverId
    let key = Self.keyForActivity(act)

    if tokenTasks[actId] == nil {
      if let current = act.pushToken {
        let hex = current.map { String(format: "%02x", $0) }.joined()
        if !hex.isEmpty && tokensByKey[key] != hex {
          tokensByKey[key] = hex
          onToken(hex, srv, sid)
        }
      }
      tokenTasks[actId] = Task {
        for await data in act.pushTokenUpdates {
          if Task.isCancelled { break }
          let hex = data.map { String(format: "%02x", $0) }.joined()
          let changed = self.storeTokenIfChanged(key: key, hex: hex)
          if changed {
            onToken(hex, srv, sid)
          }
        }
      }
    }

    if stateTasks[actId] == nil {
      stateTasks[actId] = Task {
        for await st in act.activityStateUpdates {
          if Task.isCancelled { break }
          let label: String
          switch st {
          case .active: label = "active"
          case .dismissed: label = "dismissed"
          case .ended: label = "ended"
          case .stale: label = "stale"
          default: label = "pending"
          }
          if st == .dismissed || st == .ended {
            self.clearDismissed(actId: actId, key: key)
          }
          onState(label, srv, sid)
        }
      }
    }
  }

  private func storeTokenIfChanged(key: String, hex: String) -> Bool {
    guard !hex.isEmpty, tokensByKey[key] != hex else { return false }
    tokensByKey[key] = hex
    return true
  }

  private func clearDismissed(actId: String, key: String) {
    tokensByKey.removeValue(forKey: key)
    tokenTasks.removeValue(forKey: actId)?.cancel()
    stateTasks.removeValue(forKey: actId)
  }
}

@objc(LiveActivityModule)
class LiveActivityModule: RCTEventEmitter {
  private var hasListeners = false
  private let listenerLock = NSLock()

  @available(iOS 16.1, *)
  private static let sharedCoordinator = LiveActivityCoordinator()

  override static func requiresMainQueueSetup() -> Bool { true }

  override func supportedEvents() -> [String]! {
    ["onActivityPushToken", "onActivityPushToStartToken", "onActivityStateChange"]
  }

  override func startObserving() {
    listenerLock.lock()
    hasListeners = true
    listenerLock.unlock()
    if #available(iOS 16.1, *) {
      Task { [weak self] in
        await Self.sharedCoordinator.startObservingPushToStart { [weak self] token in
          self?.emitIfListening(name: "onActivityPushToStartToken", body: ["token": token])
        }
      }
    }
  }

  override func stopObserving() {
    listenerLock.lock()
    hasListeners = false
    listenerLock.unlock()
  }

  private func emitIfListening(name: String, body: [String: Any]) {
    listenerLock.lock()
    let active = hasListeners
    listenerLock.unlock()
    guard active else { return }
    DispatchQueue.main.async { [weak self] in
      guard let self else { return }
      self.listenerLock.lock()
      let stillActive = self.hasListeners
      self.listenerLock.unlock()
      guard stillActive else { return }
      self.sendEvent(withName: name, body: body)
    }
  }

  override func constantsToExport() -> [AnyHashable: Any]! {
    let raw = (Bundle.main.object(forInfoDictionaryKey: "APNS_ENV") as? String) ?? ""
    return ["apnsEnv": (raw == "production") ? "production" : "sandbox"]
  }

  @objc(areEnabled:rejecter:)
  func areEnabled(_ resolve: @escaping RCTPromiseResolveBlock, rejecter _: @escaping RCTPromiseRejectBlock) {
    if #available(iOS 16.1, *) {
      resolve(ActivityAuthorizationInfo().areActivitiesEnabled)
    } else {
      resolve(false)
    }
  }

  @objc(getPushToken:rejecter:)
  func getPushToken(_ resolve: @escaping RCTPromiseResolveBlock, rejecter _: @escaping RCTPromiseRejectBlock) {
    if #available(iOS 16.1, *) {
      Task {
        let tok = await Self.sharedCoordinator.currentToken(server: "", serverId: "")
        resolve(tok)
      }
    } else {
      resolve("")
    }
  }

  @objc(getPushTokenForServer:serverId:resolver:rejecter:)
  func getPushTokenForServer(_ server: NSString, serverId: NSString,
                             resolver resolve: @escaping RCTPromiseResolveBlock,
                             rejecter _: @escaping RCTPromiseRejectBlock) {
    if #available(iOS 16.1, *) {
      let srv = server as String
      let sid = serverId as String
      Task {
        let tok = await Self.sharedCoordinator.currentToken(server: srv, serverId: sid)
        resolve(tok)
      }
    } else {
      resolve("")
    }
  }

  @objc(getPushToStartToken:rejecter:)
  func getPushToStartToken(_ resolve: @escaping RCTPromiseResolveBlock, rejecter _: @escaping RCTPromiseRejectBlock) {
    if #available(iOS 16.1, *) {
      Task {
        let tok = await Self.sharedCoordinator.currentPushToStartToken()
        resolve(tok)
      }
    } else {
      resolve("")
    }
  }

  @objc(start:working:idle:title:session:items:server:resolver:rejecter:)
  func start(_ waiting: NSNumber, working: NSNumber, idle: NSNumber, title: NSString, session: NSString, items: NSString, server: NSString,
             resolver resolve: @escaping RCTPromiseResolveBlock,
             rejecter reject: @escaping RCTPromiseRejectBlock) {
    if #available(iOS 16.1, *) {
      guard ActivityAuthorizationInfo().areActivitiesEnabled else {
        reject("disabled", "Live Activities are disabled", nil)
        return
      }
      let srv = server as String
      let st = parseState(waiting, working, idle, title, session, items)
      let sid = st.serverId
      Task { [weak self] in
        guard let self else { return }
        do {
          let id = try await Self.sharedCoordinator.startOrUpdate(
            state: st,
            server: srv,
            serverId: sid,
            onToken: { [weak self] token, s, sId in
              self?.emitIfListening(name: "onActivityPushToken", body: ["token": token, "server": s, "serverId": sId])
            },
            onState: { [weak self] stateName, s, sId in
              self?.emitIfListening(name: "onActivityStateChange", body: ["state": stateName, "server": s, "serverId": sId])
            }
          )
          resolve(id)
        } catch {
          reject("start_failed", error.localizedDescription, error)
        }
      }
    } else {
      reject("unsupported", "iOS 16.1+ required", nil)
    }
  }

  @objc(update:working:idle:title:session:items:)
  func update(_ waiting: NSNumber, working: NSNumber, idle: NSNumber, title: NSString, session: NSString, items: NSString) {
    if #available(iOS 16.1, *) {
      let st = parseState(waiting, working, idle, title, session, items)
      let srv = parseServerName(items)
      let sid = st.serverId
      Task { [weak self] in
        guard let self else { return }
        await Self.sharedCoordinator.update(
          state: st,
          server: srv,
          serverId: sid,
          onToken: { [weak self] token, s, sId in
            self?.emitIfListening(name: "onActivityPushToken", body: ["token": token, "server": s, "serverId": sId])
          },
          onState: { [weak self] stateName, s, sId in
            self?.emitIfListening(name: "onActivityStateChange", body: ["state": stateName, "server": s, "serverId": sId])
          }
        )
      }
    }
  }

  @objc func end() {
    if #available(iOS 16.1, *) {
      Task {
        await Self.sharedCoordinator.end(server: "", serverId: "")
      }
    }
  }

  @objc(endForServer:serverId:)
  func endForServer(_ server: NSString, serverId: NSString) {
    if #available(iOS 16.1, *) {
      let srv = server as String
      let sid = serverId as String
      Task {
        await Self.sharedCoordinator.end(server: srv, serverId: sid)
      }
    }
  }

  private func parseServerName(_ itemsJson: NSString) -> String {
    guard let data = (itemsJson as String).data(using: .utf8),
          let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { return "" }
    return obj["server"] as? String ?? ""
  }

  @available(iOS 16.1, *)
  private func parseState(_ w: NSNumber, _ wk: NSNumber, _ i: NSNumber, _ title: NSString, _ session: NSString, _ itemsJson: NSString) -> GtmuxActivityAttributes.ContentState {
    var items: [GtmuxActivityAttributes.Item] = []
    var more = 0
    var errored = 0
    var bg = 0
    var running = 0
    var waitingPane = ""
    var waitingAgent = ""
    var serverId = ""
    if let data = (itemsJson as String).data(using: .utf8),
       let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
      if let arr = obj["items"] as? [[String: Any]] {
        items = arr.map {
          GtmuxActivityAttributes.Item(
            title: $0["title"] as? String ?? "",
            status: $0["status"] as? String ?? "",
            since: $0["since"] as? Int ?? 0,
            paneId: $0["paneId"] as? String ?? "",
            agent: $0["agent"] as? String ?? ""
          )
        }
      }
      more = obj["more"] as? Int ?? 0
      errored = obj["errored"] as? Int ?? 0
      bg = obj["bg"] as? Int ?? 0
      running = obj["running"] as? Int ?? 0
      waitingPane = obj["waitingPane"] as? String ?? ""
      waitingAgent = obj["waitingAgent"] as? String ?? ""
      serverId = obj["serverId"] as? String ?? ""
    }
    return GtmuxActivityAttributes.ContentState(
      waiting: w.intValue,
      working: wk.intValue,
      idle: i.intValue,
      errored: errored,
      bg: bg,
      running: running,
      waitingTitle: title as String,
      waitingSession: session as String,
      waitingPane: waitingPane,
      waitingAgent: waitingAgent,
      serverId: serverId,
      items: items,
      more: more
    )
  }
}

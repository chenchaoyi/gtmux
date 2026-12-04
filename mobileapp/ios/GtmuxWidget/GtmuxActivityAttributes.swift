import ActivityKit
import Foundation

// Shared between the app (LiveActivityModule starts/updates it) and the widget
// extension (renders it). The dynamic ContentState is the live agent tally.
@available(iOS 16.1, *)
public struct GtmuxActivityAttributes: ActivityAttributes {
  // One listed session: its name/task, status, epoch its state started, plus
  // optional paneId & canonical agent key for deep links and brand icons.
  public struct Item: Codable, Hashable {
    public var title: String
    public var status: String // waiting | error | working | bg | running
    public var since: Int // epoch seconds the state started; 0 if unknown
    public var paneId: String
    public var agent: String

    public init(title: String, status: String, since: Int, paneId: String = "", agent: String = "") {
      self.title = title
      self.status = status
      self.since = since
      self.paneId = paneId
      self.agent = agent
    }

    public init(from decoder: Decoder) throws {
      let c = try decoder.container(keyedBy: CodingKeys.self)
      title = try c.decodeIfPresent(String.self, forKey: .title) ?? ""
      status = try c.decodeIfPresent(String.self, forKey: .status) ?? ""
      since = try c.decodeIfPresent(Int.self, forKey: .since) ?? 0
      paneId = try c.decodeIfPresent(String.self, forKey: .paneId) ?? ""
      agent = try c.decodeIfPresent(String.self, forKey: .agent) ?? ""
    }
  }

  public struct ContentState: Codable, Hashable {
    public var waiting: Int
    public var working: Int
    public var idle: Int
    public var errored: Int
    public var bg: Int
    public var running: Int
    // The waiting agent's prompt/task (the detail line), "" if none.
    public var waitingTitle: String
    // The waiting agent's tmux session name (the bold headline — WHERE to look),
    // "" if none. Decoded leniently so an old push without it still renders.
    public var waitingSession: String
    public var waitingPane: String
    public var waitingAgent: String
    public var serverId: String
    // The top in-flight sessions to LIST concretely (waiting first), + how many
    // active sessions aren't shown. Decoded leniently (old push -> empty list).
    public var items: [Item]
    public var more: Int

    public init(
      waiting: Int,
      working: Int,
      idle: Int,
      errored: Int = 0,
      bg: Int = 0,
      running: Int = 0,
      waitingTitle: String = "",
      waitingSession: String = "",
      waitingPane: String = "",
      waitingAgent: String = "",
      serverId: String = "",
      items: [Item] = [],
      more: Int = 0
    ) {
      self.waiting = waiting
      self.working = working
      self.idle = idle
      self.errored = errored
      self.bg = bg
      self.running = running
      self.waitingTitle = waitingTitle
      self.waitingSession = waitingSession
      self.waitingPane = waitingPane
      self.waitingAgent = waitingAgent
      self.serverId = serverId
      self.items = items
      self.more = more
    }

    public init(from decoder: Decoder) throws {
      let c = try decoder.container(keyedBy: CodingKeys.self)
      waiting = try c.decodeIfPresent(Int.self, forKey: .waiting) ?? 0
      working = try c.decodeIfPresent(Int.self, forKey: .working) ?? 0
      idle = try c.decodeIfPresent(Int.self, forKey: .idle) ?? 0
      errored = try c.decodeIfPresent(Int.self, forKey: .errored) ?? 0
      bg = try c.decodeIfPresent(Int.self, forKey: .bg) ?? 0
      running = try c.decodeIfPresent(Int.self, forKey: .running) ?? 0
      waitingTitle = try c.decodeIfPresent(String.self, forKey: .waitingTitle) ?? ""
      waitingSession = try c.decodeIfPresent(String.self, forKey: .waitingSession) ?? ""
      waitingPane = try c.decodeIfPresent(String.self, forKey: .waitingPane) ?? ""
      waitingAgent = try c.decodeIfPresent(String.self, forKey: .waitingAgent) ?? ""
      serverId = try c.decodeIfPresent(String.self, forKey: .serverId) ?? ""
      items = try c.decodeIfPresent([Item].self, forKey: .items) ?? []
      more = try c.decodeIfPresent(Int.self, forKey: .more) ?? 0
    }
  }

  public var title: String
  // The paired Mac's human display name (static per activity).
  public var server: String
  // Optional stable non-secret server ID so two Macs with the same display name
  // keep distinct Live Activities and unambiguous deep links.
  public var serverId: String

  public init(title: String = "gtmux", server: String = "", serverId: String = "") {
    self.title = title
    self.server = server
    self.serverId = serverId
  }

  public init(from decoder: Decoder) throws {
    let c = try decoder.container(keyedBy: CodingKeys.self)
    title = try c.decodeIfPresent(String.self, forKey: .title) ?? "gtmux"
    server = try c.decodeIfPresent(String.self, forKey: .server) ?? ""
    serverId = try c.decodeIfPresent(String.self, forKey: .serverId) ?? ""
  }
}

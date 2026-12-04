import ActivityKit
import SwiftUI
import UIKit
import WidgetKit

// gtmux Live Activity — the live agent tally on the lock screen + Dynamic Island.
// Status marks match DESIGN §1 & §9: waiting = red rounded square + two bars,
// error = amber rounded square + exclamation mark, working = cyan circle + static
// ring, bg = amber circle + clock dot, idle = green circle + check, running = gray circle + dot.

enum AgentStatus { case waiting, error, working, bg, idle, running }

func zhLocale() -> Bool {
  (Locale.preferredLanguages.first ?? "en").hasPrefix("zh")
}
func L(_ en: String, _ zh: String) -> String { zhLocale() ? zh : en }

private func statusColor(_ s: AgentStatus) -> Color {
  switch s {
  case .waiting: return Color(red: 0.937, green: 0.267, blue: 0.267) // #EF4444
  case .error, .bg: return Color(red: 0.961, green: 0.620, blue: 0.043) // #F59E0B
  case .working: return Color(red: 0.024, green: 0.714, blue: 0.831) // #06B6D4
  case .idle: return Color(red: 0.133, green: 0.773, blue: 0.369) // #22C55E
  case .running: return Color(red: 0.557, green: 0.557, blue: 0.576) // #8E8E93
  }
}

struct StatusBadge: View {
  let status: AgentStatus
  var size: CGFloat = 18
  var body: some View {
    ZStack {
      if status == .waiting || status == .error {
        RoundedRectangle(cornerRadius: size * 0.28).fill(statusColor(status))
      } else {
        Circle().fill(statusColor(status))
      }
      glyph
    }
    .frame(width: size, height: size)
  }

  @ViewBuilder private var glyph: some View {
    switch status {
    case .waiting:
      HStack(spacing: size * 0.15) {
        Capsule().fill(.white).frame(width: size * 0.11, height: size * 0.44)
        Capsule().fill(.white).frame(width: size * 0.11, height: size * 0.44)
      }
    case .error:
      VStack(spacing: size * 0.09) {
        Capsule().fill(.white).frame(width: size * 0.12, height: size * 0.34)
        Circle().fill(.white).frame(width: size * 0.13, height: size * 0.13)
      }
    case .working:
      Circle()
        .stroke(.white, style: StrokeStyle(lineWidth: size * 0.10, lineCap: .round, dash: [size * 0.88, size * 0.40]))
        .frame(width: size * 0.46, height: size * 0.46)
    case .bg:
      Circle()
        .stroke(.white, lineWidth: size * 0.10)
        .frame(width: size * 0.48, height: size * 0.48)
        .overlay(
          Circle().fill(.white).frame(width: size * 0.16, height: size * 0.16)
        )
    case .idle:
      Path { p in
        p.move(to: CGPoint(x: size * 0.30, y: size * 0.52))
        p.addLine(to: CGPoint(x: size * 0.44, y: size * 0.66))
        p.addLine(to: CGPoint(x: size * 0.71, y: size * 0.35))
      }
      .stroke(.white, style: StrokeStyle(lineWidth: size * 0.11, lineCap: .round, lineJoin: .round))
      .frame(width: size, height: size)
    case .running:
      Circle().fill(.white).frame(width: size * 0.26, height: size * 0.26)
    }
  }
}

struct BrandMark: View {
  var size: CGFloat = 22
  var body: some View {
    Image("BrandIcon")
      .resizable()
      .interpolation(.high)
      .frame(width: size, height: size)
      .clipShape(RoundedRectangle(cornerRadius: size * 0.22, style: .continuous))
  }
}

private struct AgentMark: View {
  let agentKey: String
  var size: CGFloat = 14
  var body: some View {
    if !agentKey.isEmpty, let ui = UIImage(named: "UsageAgent-\(agentKey)") {
      Image(uiImage: ui)
        .resizable()
        .interpolation(.high)
        .frame(width: size, height: size)
        .clipShape(RoundedRectangle(cornerRadius: size * 0.25, style: .continuous))
    }
  }
}

private struct OfflineTag: View {
  var body: some View {
    HStack(spacing: 3) {
      Circle().fill(statusColor(.waiting)).frame(width: 5, height: 5)
      Text(L("offline", "已断开")).font(.caption2).fontWeight(.semibold)
        .foregroundColor(statusColor(.waiting).opacity(0.95)).lineLimit(1)
    }
  }
}

private struct MiniTally: View {
  let state: GtmuxActivityAttributes.ContentState
  var body: some View {
    HStack(spacing: 8) {
      cell(.waiting, state.waiting)
      if state.errored > 0 { cell(.error, state.errored) }
      cell(.working, state.working)
      if state.bg > 0 { cell(.bg, state.bg) }
      cell(.idle, state.idle)
    }
  }
  @ViewBuilder private func cell(_ s: AgentStatus, _ n: Int) -> some View {
    HStack(spacing: 3.5) {
      StatusBadge(status: s, size: 12)
      Text("\(n)").font(.caption2).fontWeight(.semibold).foregroundColor(.white.opacity(0.85))
    }
    .opacity(n > 0 ? 1 : 0.3)
  }
}

private func itemStatus(_ s: String) -> AgentStatus {
  switch s {
  case "waiting": return .waiting
  case "error": return .error
  case "working": return .working
  case "bg": return .bg
  case "idle": return .idle
  default: return .running
  }
}

// Static wall-clock label for stale cards (never uses SwiftUI .relative/.timer
// so an offline card's clock genuinely freezes).
private func staticClockLabel(_ epoch: Int) -> String {
  guard epoch > 0 else { return "" }
  let fmt = DateFormatter()
  fmt.dateFormat = "HH:mm"
  return fmt.string(from: Date(timeIntervalSince1970: TimeInterval(epoch)))
}

private func paneDeepLink(server: String, serverId: String, pane: String) -> URL? {
  var comps = URLComponents()
  comps.scheme = "gtmux"
  comps.host = "pane"
  var items: [URLQueryItem] = []
  if !server.isEmpty { items.append(URLQueryItem(name: "server", value: server)) }
  if !serverId.isEmpty { items.append(URLQueryItem(name: "serverId", value: serverId)) }
  if !pane.isEmpty { items.append(URLQueryItem(name: "pane", value: pane)) }
  comps.queryItems = items.isEmpty ? nil : items
  return comps.url
}

private struct SessionRow: View {
  let item: GtmuxActivityAttributes.Item
  let stale: Bool
  let server: String
  let serverId: String

  private var rowContent: some View {
    HStack(spacing: 8) {
      StatusBadge(status: itemStatus(item.status), size: 13)
        .saturation(stale ? 0 : 1)
      AgentMark(agentKey: item.agent, size: 14)
      Text(item.title.isEmpty ? "—" : item.title)
        .font(.subheadline).foregroundColor(.white.opacity(0.92)).lineLimit(1)
      Spacer(minLength: 6)
      if item.since > 0 {
        if stale {
          Text(staticClockLabel(item.since))
            .font(.caption).foregroundColor(.white.opacity(0.45)).monospacedDigit()
            .lineLimit(1)
        } else {
          Text(Date(timeIntervalSince1970: TimeInterval(item.since)), style: .relative)
            .font(.caption).foregroundColor(.white.opacity(0.5)).monospacedDigit()
            .lineLimit(1)
        }
      }
    }
  }

  var body: some View {
    if !item.paneId.isEmpty, let url = paneDeepLink(server: server, serverId: serverId, pane: item.paneId) {
      Link(destination: url) { rowContent }
    } else {
      rowContent
    }
  }
}

private func tint(_ s: AgentStatus, stale: Bool) -> LinearGradient {
  let c = stale ? Color.white.opacity(0.02) : statusColor(s).opacity(0.15)
  return LinearGradient(
    colors: [c, stale ? Color.white.opacity(0.02) : statusColor(s).opacity(0.03), Color.white.opacity(0.02)],
    startPoint: .top, endPoint: .bottom)
}

private struct ServerLine: View {
  let server: String
  let state: GtmuxActivityAttributes.ContentState
  let stale: Bool
  var showCounts: Bool = true
  var body: some View {
    HStack(spacing: 7) {
      Circle().fill(stale ? statusColor(.running) : statusColor(primaryStatus(state)))
        .frame(width: 5, height: 5)
      Text(server.isEmpty ? "gtmux" : server)
        .font(.caption).fontWeight(.semibold)
        .foregroundColor(.white.opacity(stale ? 0.45 : 0.6)).lineLimit(1)
      if stale { OfflineTag() }
      Spacer(minLength: 6)
      if showCounts && !stale {
        MiniTally(state: state)
      }
      BrandMark(size: 20)
    }
  }
}

private struct PrimaryBand: View {
  let state: GtmuxActivityAttributes.ContentState
  let stale: Bool
  var body: some View {
    HStack(alignment: .center, spacing: 11) {
      StatusBadge(status: stale ? .running : primaryStatus(state), size: 26)
      VStack(alignment: .leading, spacing: 1) {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
          if state.waiting > 0 && !state.waitingAgent.isEmpty {
            AgentMark(agentKey: state.waitingAgent, size: 15)
          }
          Text(primaryTitle(state))
            .font(.system(size: 16, weight: .bold)).foregroundColor(.white)
            .lineLimit(1).minimumScaleFactor(0.85)
          Spacer(minLength: 4)
          trailing
        }
        if let d = primaryDetail(state) {
          Text(d).font(.system(size: 12.5)).foregroundColor(.white.opacity(0.7)).lineLimit(1)
        }
      }
    }
  }

  @ViewBuilder private var trailing: some View {
    if stale {
      // Static wall-clock timestamp so an offline card's clock never ticks upward.
      if let since = state.items.first?.since, since > 0 {
        Text(staticClockLabel(since))
          .font(.system(size: 12.5)).foregroundColor(.white.opacity(0.45)).monospacedDigit().lineLimit(1)
      }
    } else if state.waiting > 0, let since = state.items.first?.since, since > 0 {
      Text(Date(timeIntervalSince1970: TimeInterval(since)), style: .timer)
        .font(.system(size: 15, weight: .bold)).foregroundColor(statusColor(.waiting))
        .monospacedDigit().lineLimit(1).frame(minWidth: 46, alignment: .trailing)
    } else if state.errored > 0 {
      Text(L("\(state.errored) err", "\(state.errored) 出错"))
        .font(.system(size: 13, weight: .semibold)).foregroundColor(statusColor(.error)).lineLimit(1)
    } else if state.working > 0, let since = longestSince(state) {
      Text(Date(timeIntervalSince1970: TimeInterval(since)), style: .timer)
        .font(.system(size: 13)).foregroundColor(.white.opacity(0.5))
        .monospacedDigit().lineLimit(1).frame(minWidth: 44, alignment: .trailing)
    } else if state.bg > 0 {
      Text(L("\(state.bg) bg", "\(state.bg) 后台"))
        .font(.system(size: 13)).foregroundColor(statusColor(.bg)).lineLimit(1)
    } else if state.running > 0 {
      Text(L("\(state.running) live", "\(state.running) 运行"))
        .font(.system(size: 13)).foregroundColor(.white.opacity(0.55)).lineLimit(1)
    } else if state.idle > 0 {
      Text(L("\(state.idle) idle", "\(state.idle) 个空闲")).font(.system(size: 13)).foregroundColor(.white.opacity(0.5)).lineLimit(1)
    }
  }
}

private func primaryTitle(_ st: GtmuxActivityAttributes.ContentState) -> String {
  if st.waiting > 0 {
    if !st.waitingSession.isEmpty { return st.waitingSession }
    return st.waitingTitle.isEmpty ? L("Needs you", "有人等你") : st.waitingTitle
  }
  if st.errored > 0 { return L("\(st.errored) errored", "\(st.errored) 个出错") }
  if st.working > 0 { return L("\(st.working) running", "\(st.working) 个在跑") }
  if st.bg > 0 { return L("\(st.bg) background", "\(st.bg) 个后台任务") }
  if st.running > 0 { return L("\(st.running) active", "\(st.running) 个运行中") }
  if st.idle > 0 { return L("All quiet", "都停下来了") }
  return L("Waiting for server…", "正在等待服务器同步…")
}

private func primaryDetail(_ st: GtmuxActivityAttributes.ContentState) -> String? {
  if st.waiting > 0 {
    let d = st.waitingTitle.isEmpty ? L("needs your input", "在等你回话") : st.waitingTitle
    return st.waiting > 1 ? L("\(d) · +\(st.waiting - 1) more waiting", "\(d) · 另有 \(st.waiting - 1) 个在等") : d
  }
  if st.errored > 0, let firstErr = st.items.first(where: { $0.status == "error" }), !firstErr.title.isEmpty {
    return firstErr.title
  }
  return nil
}

private func longestSince(_ st: GtmuxActivityAttributes.ContentState) -> Int? {
  st.items.filter { $0.since > 0 }.map(\.since).min()
}

private func primaryStatus(_ st: GtmuxActivityAttributes.ContentState) -> AgentStatus {
  if st.waiting > 0 { return .waiting }
  if st.errored > 0 { return .error }
  if st.working > 0 { return .working }
  if st.bg > 0 { return .bg }
  if st.running > 0 { return .running }
  if st.idle > 0 { return .idle }
  return .running
}

private func primaryPane(_ st: GtmuxActivityAttributes.ContentState) -> String {
  if !st.waitingPane.isEmpty { return st.waitingPane }
  return st.items.first?.paneId ?? ""
}

private func secondary(_ st: GtmuxActivityAttributes.ContentState) -> [GtmuxActivityAttributes.Item] {
  let rest = st.waiting > 0 ? Array(st.items.dropFirst()) : st.items
  return Array(rest.prefix(2))
}

@available(iOS 16.1, *)
private func isStale(_ context: ActivityViewContext<GtmuxActivityAttributes>) -> Bool {
  if #available(iOS 16.2, *) { return context.isStale }
  return false
}

@main
struct GtmuxWidgetBundle: WidgetBundle {
  var body: some Widget {
    if #available(iOS 17.0, *) { GtmuxUsageWidget() }
    if #available(iOS 16.1, *) { GtmuxLiveActivity() }
  }
}

@available(iOS 16.1, *)
struct GtmuxLiveActivity: Widget {
  var body: some WidgetConfiguration {
    ActivityConfiguration(for: GtmuxActivityAttributes.self) { context in
      let stale = isStale(context)
      let sid = context.state.serverId.isEmpty ? context.attributes.serverId : context.state.serverId
      VStack(alignment: .leading, spacing: 9) {
        ServerLine(server: context.attributes.server, state: context.state, stale: stale)
        PrimaryBand(state: context.state, stale: stale)
        if !secondary(context.state).isEmpty {
          Divider().overlay(Color.white.opacity(0.09))
          VStack(alignment: .leading, spacing: 7) {
            ForEach(Array(secondary(context.state).enumerated()), id: \.offset) { _, it in
              SessionRow(item: it, stale: stale, server: context.attributes.server, serverId: sid)
            }
          }
        }
        if stale {
          Text(L("Last reported state before the server went offline.", "这是服务器离线前最后一次同步的状态。"))
            .font(.system(size: 12.5)).foregroundColor(.white.opacity(0.5)).lineLimit(1)
        }
      }
      .opacity(stale ? 0.62 : 1)
      .padding(.horizontal, 14)
      .padding(.vertical, 12)
      .background(tint(primaryStatus(context.state), stale: stale))
      .activityBackgroundTint(Color.black.opacity(0.55))
      .activitySystemActionForegroundColor(.white)
      .widgetURL(paneDeepLink(server: context.attributes.server, serverId: sid, pane: primaryPane(context.state)))
    } dynamicIsland: { context in
      let stale = isStale(context)
      let sid = context.state.serverId.isEmpty ? context.attributes.serverId : context.state.serverId
      let activeStatus: AgentStatus = stale ? .running : primaryStatus(context.state)
      return DynamicIsland {
        DynamicIslandExpandedRegion(.center) {
          ServerLine(server: context.attributes.server, state: context.state, stale: stale)
            .opacity(stale ? 0.62 : 1)
        }
        DynamicIslandExpandedRegion(.bottom) {
          VStack(alignment: .leading, spacing: 9) {
            PrimaryBand(state: context.state, stale: stale)
            if let first = secondary(context.state).first {
              SessionRow(item: first, stale: stale, server: context.attributes.server, serverId: sid)
            }
          }
          .opacity(stale ? 0.62 : 1)
        }
      } compactLeading: {
        StatusBadge(status: activeStatus, size: 16)
      } compactTrailing: {
        if stale {
          Text(L("off", "离线"))
            .font(.caption2).foregroundColor(.white.opacity(0.45)).lineLimit(1)
        } else if context.state.waiting > 0, let since = context.state.items.first?.since, since > 0 {
          Text(Date(timeIntervalSince1970: TimeInterval(since)), style: .timer)
            .foregroundColor(statusColor(.waiting)).fontWeight(.bold)
            .monospacedDigit().frame(maxWidth: 54)
        } else if context.state.waiting > 0 {
          Text("\(context.state.waiting)").foregroundColor(statusColor(.waiting)).fontWeight(.bold)
        } else if context.state.errored > 0 {
          Text("\(context.state.errored)").foregroundColor(statusColor(.error)).fontWeight(.bold)
        } else if context.state.working > 0 {
          Text("\(context.state.working)").foregroundColor(.white).fontWeight(.semibold)
        } else if context.state.bg > 0 {
          Text("\(context.state.bg)").foregroundColor(statusColor(.bg)).fontWeight(.semibold)
        } else if context.state.running > 0 {
          Text("\(context.state.running)").foregroundColor(.white.opacity(0.8)).fontWeight(.semibold)
        } else {
          Text(L("ok", "闲")).font(.caption2).foregroundColor(statusColor(.idle)).fontWeight(.semibold)
        }
      } minimal: {
        StatusBadge(status: activeStatus, size: 16)
      }
      .widgetURL(paneDeepLink(server: context.attributes.server, serverId: sid, pane: primaryPane(context.state)))
      .keylineTint(statusColor(activeStatus))
    }
  }
}

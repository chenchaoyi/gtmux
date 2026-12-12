import Foundation
import React
import UIKit
import UserNotifications

// Registers gtmux's notification categories natively so UNTextInputNotificationAction
// ("Reply…") and "Snooze 30m" are guaranteed available alongside numeric quick replies.
func registerGtmuxNotificationCategories() {
  let zh = (Locale.preferredLanguages.first ?? "en").hasPrefix("zh")
  let replyAction = UNTextInputNotificationAction(
    identifier: "REPLY",
    title: zh ? "回复…" : "Reply…",
    options: [],
    textInputButtonTitle: zh ? "发送" : "Send",
    textInputPlaceholder: zh ? "输入回复内容" : "Type a reply"
  )
  let snoozeAction = UNNotificationAction(
    identifier: "SNOOZE_30M",
    title: zh ? "静音 30 分钟" : "Snooze 30m",
    options: []
  )
  func numAction(_ n: Int) -> UNNotificationAction {
    UNNotificationAction(identifier: "\(n)", title: "\(n)", options: [])
  }
  let categories: Set<UNNotificationCategory> = [
    UNNotificationCategory(identifier: "AGENT_WAITING_2", actions: [numAction(1), numAction(2), replyAction, snoozeAction], intentIdentifiers: [], options: []),
    UNNotificationCategory(identifier: "AGENT_WAITING_3", actions: [numAction(1), numAction(2), numAction(3), replyAction], intentIdentifiers: [], options: []),
    UNNotificationCategory(identifier: "AGENT_WAITING_4", actions: [numAction(1), numAction(2), numAction(3), numAction(4)], intentIdentifiers: [], options: []),
    UNNotificationCategory(identifier: "AGENT_WAITING", actions: [replyAction, snoozeAction], intentIdentifiers: [], options: []),
  ]
  UNUserNotificationCenter.current().setNotificationCategories(categories)
}

@objc(GtmuxNotificationResponses)
class GtmuxNotificationResponses: RCTEventEmitter {
  private var sceneObserver: NSObjectProtocol?
  override static func requiresMainQueueSetup() -> Bool { false }
  override func supportedEvents() -> [String]! { ["gtmuxSceneLinksAvailable"] }

  override func startObserving() {
    sceneObserver = NotificationCenter.default.addObserver(forName: sceneLinksAvailableNotification, object: nil, queue: .main) { [weak self] _ in
      self?.sendEvent(withName: "gtmuxSceneLinksAvailable", body: nil)
    }
  }

  override func stopObserving() {
    if let observer = sceneObserver { NotificationCenter.default.removeObserver(observer) }
    sceneObserver = nil
  }

  @objc(drain:rejecter:)
  func drain(_ resolve: RCTPromiseResolveBlock, rejecter reject: RCTPromiseRejectBlock) {
    resolve(NotificationResponseBuffer.drain())
  }

  @objc(acknowledge:action:)
  func acknowledge(_ identifier: String, action: String) {
    NotificationResponseBuffer.acknowledge(id: identifier, action: action)
    DispatchQueue.main.async {
      NotificationResponseCompletions.finish(id: identifier, action: action)
      (UIApplication.shared.delegate as? AppDelegate)?.endResponseBackgroundTaskIfIdle()
    }
  }

  @objc(pendingSceneLinks:rejecter:)
  func pendingSceneLinks(_ resolve: RCTPromiseResolveBlock, rejecter reject: RCTPromiseRejectBlock) {
    resolve(SceneLinkBuffer.drain())
  }

  @objc(acknowledgeSceneLink:)
  func acknowledgeSceneLink(_ identifier: String) {
    SceneLinkBuffer.acknowledge(identifier)
  }

  @objc(setActiveTarget:serverName:pane:)
  func setActiveTarget(_ serverId: NSString, serverName: NSString, pane: NSString) {
    ActiveNotificationTarget.set(
      serverId: serverId as String,
      serverName: serverName as String,
      pane: pane as String
    )
  }

  @objc func registerRichCategories() {
    registerGtmuxNotificationCategories()
  }

  @objc(currentSceneMetrics:rejecter:)
  func currentSceneMetrics(_ resolve: @escaping RCTPromiseResolveBlock, rejecter reject: RCTPromiseRejectBlock) {
    DispatchQueue.main.async {
      guard let app = UIApplication.shared.delegate as? AppDelegate,
            let window = app.window, window.isKeyWindow, window.windowScene != nil,
            window.rootViewController?.view.window === window,
            window.bounds.width > 0, window.bounds.height > 0 else {
        resolve(nil)
        return
      }
      let bounds = window.bounds
      let insets = window.safeAreaInsets
      resolve([
        "frame": ["x": bounds.origin.x, "y": bounds.origin.y, "width": bounds.width, "height": bounds.height],
        "insets": ["top": insets.top, "right": insets.right, "bottom": insets.bottom, "left": insets.left],
      ])
    }
  }
}

import UIKit
import React
import React_RCTAppDelegate
import ReactAppDependencyProvider
import UserNotifications

@main
class AppDelegate: UIResponder, UIApplicationDelegate, UNUserNotificationCenterDelegate {
  var window: UIWindow?

  var reactNativeDelegate: ReactNativeDelegate?
  var reactNativeFactory: RCTReactNativeFactory?
  var launchOptions: [UIApplication.LaunchOptionsKey: Any]?
  private var headlessResponseStarted = false
  var headlessRootView: UIView?
  private var responseBackgroundTask: UIBackgroundTaskIdentifier = .invalid

  func application(
    _ application: UIApplication,
    didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]? = nil
  ) -> Bool {
    let delegate = ReactNativeDelegate()
    let factory = RCTReactNativeFactory(delegate: delegate)
    delegate.dependencyProvider = RCTAppDependencyProvider()

    reactNativeDelegate = delegate
    reactNativeFactory = factory

    // Route notification taps/presentation through the push module → JS.
    UNUserNotificationCenter.current().delegate = self
    registerGtmuxNotificationCategories()
    UsageWidgetRefresh.shared.register()

    self.launchOptions = launchOptions
    return true
  }

  // MARK: hardware keyboard (iPad) — the keymap JS registered, as main-menu commands.

  func application(_ app: UIApplication, open url: URL,
                   options: [UIApplication.OpenURLOptionsKey: Any] = [:]) -> Bool {
    return RCTLinkingManager.application(app, open: url, options: options)
  }
  // The responder chain ends here, so a command from any first responder reaches it.

  override func buildMenu(with builder: UIMenuBuilder) {
    super.buildMenu(with: builder)
    guard builder.system == .main else { return }
    KeyCommands.install(into: builder)
  }

  override var keyCommands: [UIKeyCommand]? { KeyCommands.responderCommands() }

  @objc func gtmuxKeyCommand(_ sender: UIKeyCommand) {
    guard let id = sender.propertyList as? String else { return }
    KeyCommands.shared?.emit(id)
  }

  // MARK: APNs registration → JS (react-native-community/push-notification-ios)

  func application(
    _ application: UIApplication,
    didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data
  ) {
    RNCPushNotificationIOS.didRegisterForRemoteNotifications(withDeviceToken: deviceToken)
  }

  func application(
    _ application: UIApplication,
    didFailToRegisterForRemoteNotificationsWithError error: Error
  ) {
    let sel = NSSelectorFromString("didFailToRegisterForRemoteNotificationsWithError:")
    if RNCPushNotificationIOS.responds(to: sel) {
      RNCPushNotificationIOS.perform(sel, with: error as NSError)
    }
  }

  func application(
    _ application: UIApplication,
    didReceiveRemoteNotification userInfo: [AnyHashable: Any],
    fetchCompletionHandler completionHandler: @escaping (UIBackgroundFetchResult) -> Void
  ) {
    // Handle targeted silent dismissPane pushes natively so stale waiting banners
    // disappear immediately even when the app is suspended or headless.
    if let dismissPane = userInfo["dismissPane"] as? String, !dismissPane.isEmpty {
      let targetServerId = userInfo["serverId"] as? String ?? ""
      let targetServer = userInfo["server"] as? String ?? ""
      let targetCollapse = userInfo["collapseId"] as? String ?? ""
      UNUserNotificationCenter.current().getDeliveredNotifications { delivered in
        let ids = delivered.compactMap { note -> String? in
          let info = note.request.content.userInfo
          let notePane = (info["pane"] as? String) ?? (info["sessionId"] as? String) ?? ""
          let noteCollapse = info["collapseId"] as? String ?? ""
          if !targetCollapse.isEmpty && !noteCollapse.isEmpty && noteCollapse == targetCollapse {
            return note.request.identifier
          }
          guard notePane == dismissPane else { return nil }
          let noteServerId = info["serverId"] as? String ?? ""
          let noteServer = info["server"] as? String ?? ""
          if !targetServerId.isEmpty && !noteServerId.isEmpty {
            return targetServerId == noteServerId ? note.request.identifier : nil
          }
          if !targetServer.isEmpty && !noteServer.isEmpty {
            return targetServer == noteServer ? note.request.identifier : nil
          }
          return note.request.identifier
        }
        if !ids.isEmpty {
          UNUserNotificationCenter.current().removeDeliveredNotifications(withIdentifiers: ids)
        }
        DispatchQueue.main.async {
          RNCPushNotificationIOS.didReceiveRemoteNotification(userInfo, fetchCompletionHandler: completionHandler)
        }
      }
      return
    }
    RNCPushNotificationIOS.didReceiveRemoteNotification(userInfo, fetchCompletionHandler: completionHandler)
  }

  // MARK: foreground presentation + tap (UNUserNotificationCenterDelegate)

  func userNotificationCenter(
    _ center: UNUserNotificationCenter,
    willPresent notification: UNNotification,
    withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void
  ) {
    // Suppress the system banner ONLY when the user is already viewing the exact
    // same (server, pane). Cross-host alerts and alerts for other panes always show
    // visually in banner + notification center so nothing becomes a phantom sound.
    if ActiveNotificationTarget.matches(userInfo: notification.request.content.userInfo) {
      completionHandler([.badge])
      return
    }
    if #available(iOS 14.0, *) {
      completionHandler([.banner, .list, .sound, .badge])
    } else {
      completionHandler([.alert, .sound, .badge])
    }
  }

  func userNotificationCenter(
    _ center: UNUserNotificationCenter,
    didReceive response: UNNotificationResponse,
    withCompletionHandler completionHandler: @escaping () -> Void
  ) {
    // UIKit may deliver on a background queue; window and RN startup belong on main.
    DispatchQueue.main.async {
      let payload = bridgeNotificationResponse(response)
      let completionToken = NotificationResponseCompletions.retain(
        id: payload["gtmuxResponseId"] as? String ?? "",
        action: payload["actionIdentifier"] as? String ?? "",
        completion: completionHandler
      )
      DispatchQueue.main.asyncAfter(deadline: .now() + 20) { [weak self] in
        NotificationResponseCompletions.expire(token: completionToken)
        self?.endResponseBackgroundTaskIfIdle()
      }
      NotificationResponseBuffer.enqueue(payload)
      if UIApplication.shared.applicationState == .background && self.responseBackgroundTask == .invalid {
        self.responseBackgroundTask = UIApplication.shared.beginBackgroundTask(withName: "Notification response") { [weak self] in
          DispatchQueue.main.async { self?.endResponseBackgroundTask() }
        }
        // Bound the grant even if JS never starts or the server is unreachable.
        let task = self.responseBackgroundTask
        DispatchQueue.main.asyncAfter(deadline: .now() + 20) { [weak self] in
          guard let self = self, self.responseBackgroundTask == task else { return }
          self.endResponseBackgroundTask()
        }
      }
      if self.window == nil {
        var options = self.launchOptions ?? [:]
        options[.remoteNotification] = payload
        self.launchOptions = options
        if !self.headlessResponseStarted, let factory = self.reactNativeFactory {
          self.headlessResponseStarted = true
          // Keep the surface alive until a scene attaches it. Passing nil to the
          // factory's window helper would immediately release its root controller.
          self.headlessRootView = factory.rootViewFactory.view(
            withModuleName: "GtmuxMobile", initialProperties: nil, launchOptions: options
          )
        }
      }
      RNCPushNotificationIOS.didReceiveRemoteNotification(payload)
    }
  }

  func endResponseBackgroundTaskIfIdle() {
    guard NotificationResponseCompletions.isEmpty else { return }
    endResponseBackgroundTask()
  }

  private func endResponseBackgroundTask() {
    guard responseBackgroundTask != .invalid else { return }
    UIApplication.shared.endBackgroundTask(responseBackgroundTask)
    responseBackgroundTask = .invalid
  }
}

class ReactNativeDelegate: RCTDefaultReactNativeFactoryDelegate {
  override func sourceURL(for bridge: RCTBridge) -> URL? {
    self.bundleURL()
  }

  override func bundleURL() -> URL? {
#if DEBUG
    RCTBundleURLProvider.sharedSettings().jsBundleURL(forBundleRoot: "index")
#else
    Bundle.main.url(forResource: "main", withExtension: "jsbundle")
#endif
  }
}

// A window belongs to its scene: the scene can change size while the app is running.
// Keep the factory and delegate on AppDelegate for the lifetime of the React bridge.
class SceneDelegate: UIResponder, UIWindowSceneDelegate {
  var window: UIWindow?

  func scene(_ scene: UIScene, willConnectTo session: UISceneSession,
             options connectionOptions: UIScene.ConnectionOptions) {
    guard let scene = scene as? UIWindowScene,
          let app = UIApplication.shared.delegate as? AppDelegate,
          let factory = app.reactNativeFactory else { return }
    var options = app.launchOptions ?? [:]
    // React Native and the push module read their cold-start data from launchOptions.
    if let url = connectionOptions.urlContexts.first?.url {
      options[.url] = url
    }
    if let activity = connectionOptions.userActivities.first {
      options[.userActivityDictionary] = sceneUserActivityPayload(
        activity, typeKey: UIApplication.LaunchOptionsKey.userActivityType.rawValue
      )
    }
    if let response = connectionOptions.notificationResponse {
      let payload = bridgeNotificationResponse(response)
      NotificationResponseBuffer.enqueue(payload)
      options[.remoteNotification] = payload
    }
    let sceneWindow = UIWindow(windowScene: scene)
    window = sceneWindow
    app.window = sceneWindow
    if app.headlessRootView != nil {
      // Queue before making the scene visible: an active-state notification or
      // the visual consumer's first drain must not race ahead of these inputs.
      retainHeadlessSceneLinks(
        urls: connectionOptions.urlContexts.map(\.url),
        activities: Array(connectionOptions.userActivities)
      )
    }
    // RCTDeviceInfo captures the key window when it initializes and observes its
    // frame. Make the scene window key before creating the React root so resizing
    // is observed even if the module initializes synchronously.
    sceneWindow.rootViewController = UIViewController()
    sceneWindow.makeKeyAndVisible()
    if let headlessRoot = app.headlessRootView {
      sceneWindow.rootViewController?.view = headlessRoot
      app.headlessRootView = nil
    } else {
      factory.startReactNative(withModuleName: "GtmuxMobile", in: sceneWindow, launchOptions: options)
    }
  }

  func scene(_ scene: UIScene, openURLContexts contexts: Set<UIOpenURLContext>) {
    for context in contexts {
      if retainWarmUsageSceneLink(context.url) { continue }
      var options: [UIApplication.OpenURLOptionsKey: Any] = [:]
      if let source = context.options.sourceApplication { options[.sourceApplication] = source }
      if let annotation = context.options.annotation { options[.annotation] = annotation }
      RCTLinkingManager.application(UIApplication.shared, open: context.url, options: options)
    }
  }

  func scene(_ scene: UIScene, continue userActivity: NSUserActivity) {
    RCTLinkingManager.application(UIApplication.shared, continue: userActivity, restorationHandler: { _ in })
  }
}

// Both UIKit entry points must encode the same response identity and action.
private func bridgeNotificationResponse(_ response: UNNotificationResponse) -> [AnyHashable: Any] {
  let action = response.actionIdentifier == UNNotificationDefaultActionIdentifier ? nil : response.actionIdentifier
  return notificationResponsePayload(
    userInfo: response.notification.request.content.userInfo,
    requestID: response.notification.request.identifier,
    actionID: action,
    userText: (response as? UNTextInputNotificationResponse)?.userText
  )
}

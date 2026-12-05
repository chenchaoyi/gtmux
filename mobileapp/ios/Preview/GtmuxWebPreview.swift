import UIKit
import React

@objc(GtmuxWebPreview)
final class GtmuxWebPreview: NSObject {
  private weak var current: UIViewController?
  @objc static func requiresMainQueueSetup() -> Bool { true }

  @objc(open:resolver:rejecter:)
  func open(_ request: [String: Any], resolver resolve: @escaping RCTPromiseResolveBlock,
            rejecter reject: @escaping RCTPromiseRejectBlock) {
    DispatchQueue.main.async { [weak self] in
      guard let self, let presenter = RCTPresentedViewController(), self.current?.presentingViewController == nil,
            let preview = WebPreviewController(request: request) else {
        reject("preview_unavailable", "Local web preview is unavailable", nil)
        return
      }
      let navigation = UINavigationController(rootViewController: preview)
      if presenter.traitCollection.userInterfaceIdiom == .pad {
        navigation.modalPresentationStyle = .formSheet
        let size = presenter.view.bounds.size
        navigation.preferredContentSize = CGSize(
          width: min(1100, max(560, size.width - 48)),
          height: min(920, max(440, size.height - 48))
        )
      } else {
        navigation.modalPresentationStyle = .fullScreen
      }
      self.current = navigation
      presenter.present(navigation, animated: true) { resolve(nil) }
    }
  }
}

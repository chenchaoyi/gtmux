import UIKit
import WebKit
import SafariServices

private final class PreviewNoRedirectDelegate: NSObject, URLSessionTaskDelegate {
  func urlSession(
    _ session: URLSession,
    task: URLSessionTask,
    willPerformHTTPRedirection response: HTTPURLResponse,
    newRequest request: URLRequest,
    completionHandler: @escaping (URLRequest?) -> Void
  ) {
    completionHandler(nil)
  }
}

/// Isolated ephemeral WKWebView for previewing a local HTTP dev server on the paired host.
/// Uses WKWebsiteDataStore.nonPersistent(), installs no JS-to-app bridge, and keeps
/// gtmux Bearer credentials strictly in native URLSession calls outside WebKit.
final class WebPreviewController: UIViewController, WKNavigationDelegate, WKUIDelegate {
  private static let allowedHeaders: Set<String> = ["authorization", "x-gtmux-client"]
  private let request: [String: Any]
  private let sessionEndpoint: URL
  private let baseURL: URL
  private let basePath: String
  private let headers: [String: String]
  private let initialTargetURL: URL
  private let targetHostPort: String
  private let displayTitle: String
  private let targetPort: Int
  private let zh: Bool
  private let appearance: String

  private var webView: WKWebView?
  private var progressObservation: NSKeyValueObservation?
  private var urlObservation: NSKeyValueObservation?
  private var backObservation: NSKeyValueObservation?
  private var forwardObservation: NSKeyValueObservation?

  private var activeSessionID: String?
  private var currentTargetPath: String
  private var desktopMode = false
  private var retriedExpiry = false
  private var closing = false
  private let urlSession: URLSession

  private let progressBar = UIProgressView(progressViewStyle: .bar)
  private let titleLabel = UILabel()
  private let subtitleLabel = UILabel()
  private let container = UIView()
  private let overlay = UIView()
  private let spinner = UIActivityIndicatorView(style: .medium)
  private let messageLabel = UILabel()
  private let retryButton = UIButton(type: .system)
  private let copyOverlayButton = UIButton(type: .system)
  private let bottomBar = UIToolbar()

  private var backButton: UIBarButtonItem!
  private var forwardButton: UIBarButtonItem!
  private var reloadButton: UIBarButtonItem!
  private var viewportButton: UIBarButtonItem!
  private var copyButton: UIBarButtonItem!

  private func tr(_ en: String, _ cn: String) -> String { zh ? cn : en }

  private static func isHTTP(_ url: URL) -> Bool {
    guard let scheme = url.scheme?.lowercased() else { return false }
    return scheme == "http" || scheme == "https"
  }

  private static func encodedPathQueryFragment(of url: URL) -> String? {
    guard let comps = URLComponents(url: url, resolvingAgainstBaseURL: false) else { return nil }
    let rawPath = comps.percentEncodedPath
    let path = rawPath.isEmpty ? "/" : rawPath
    let decodedPath = comps.path
    if !path.hasPrefix("/") || path.hasPrefix("//") || decodedPath.hasPrefix("//")
      || path.contains("\\") || decodedPath.contains("\\") {
      return nil
    }
    var out = path
    if let q = comps.percentEncodedQuery, !q.isEmpty { out += "?\(q)" }
    if let f = comps.percentEncodedFragment, !f.isEmpty { out += "#\(f)" }
    return out
  }

  private static func formatHostPort(_ host: String?, _ port: Int) -> String {
    let h = (host?.isEmpty == false ? host! : "127.0.0.1")
    if h.contains(":") && !h.hasPrefix("[") {
      return "[\(h)]:\(port)"
    }
    return "\(h):\(port)"
  }

  init?(request: [String: Any]) {
    guard let sessionStr = request["sessionURL"] as? String,
          let sessionURL = URL(string: sessionStr),
          Self.isHTTP(sessionURL),
          let baseStr = request["baseURL"] as? String,
          let base = URL(string: baseStr),
          Self.isHTTP(base),
          let targetStr = request["url"] as? String,
          let target = URL(string: targetStr),
          target.scheme?.lowercased() == "http",
          let port = target.port, port >= 1, port <= 65535,
          let initialPath = Self.encodedPathQueryFragment(of: target) else {
      return nil
    }
    self.request = request
    self.sessionEndpoint = sessionURL
    self.baseURL = base
    let rawBasePath = (request["basePath"] as? String) ?? base.path
    let trimmedBasePath = rawBasePath.trimmingCharacters(in: .whitespacesAndNewlines).replacingOccurrences(of: "/+$", with: "", options: .regularExpression)
    self.basePath = (trimmedBasePath.isEmpty || trimmedBasePath == "/") ? "" : trimmedBasePath
    let rawHeaders = request["headers"] as? [String: String] ?? [:]
    var filtered: [String: String] = [:]
    for (k, v) in rawHeaders where Self.allowedHeaders.contains(k.lowercased()) && !v.isEmpty {
      filtered[k] = v
    }
    self.headers = filtered
    self.initialTargetURL = target
    self.targetPort = port
    let canonicalHostPort = Self.formatHostPort(target.host, port)
    self.targetHostPort = canonicalHostPort
    let rawTitle = (request["title"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
    self.displayTitle = rawTitle.isEmpty ? canonicalHostPort : rawTitle
    self.zh = (request["lang"] as? String) == "zh"
    self.appearance = (request["appearance"] as? String) ?? ""
    self.currentTargetPath = initialPath

    let cfg = URLSessionConfiguration.ephemeral
    cfg.timeoutIntervalForRequest = 15
    cfg.httpShouldSetCookies = false
    self.urlSession = URLSession(configuration: cfg, delegate: PreviewNoRedirectDelegate(), delegateQueue: nil)
    super.init(nibName: nil, bundle: nil)
  }

  required init?(coder: NSCoder) { fatalError("init(coder:) is not supported") }

  deinit {
    teardown()
  }

  override func viewDidDisappear(_ animated: Bool) {
    super.viewDidDisappear(animated)
    if isBeingDismissed || isMovingFromParent || navigationController?.isBeingDismissed == true {
      teardown()
    }
  }

  override func viewDidLoad() {
    super.viewDidLoad()
    if appearance == "dark" {
      overrideUserInterfaceStyle = .dark
    } else if appearance == "light" {
      overrideUserInterfaceStyle = .light
    }
    view.backgroundColor = .systemBackground
    configureNavigationBar()
    configureLayout()
    configureWebView()
    startPreview(forPath: currentTargetPath)
  }

  private func configureNavigationBar() {
    let closeBtn = UIBarButtonItem(barButtonSystemItem: .close, target: self, action: #selector(closePreview))
    closeBtn.accessibilityIdentifier = "web-preview-close"
    closeBtn.accessibilityLabel = tr("Close preview", "关闭预览")
    navigationItem.leftBarButtonItem = closeBtn

    titleLabel.font = .preferredFont(forTextStyle: .subheadline)
    titleLabel.textColor = .label
    titleLabel.lineBreakMode = .byTruncatingMiddle
    titleLabel.textAlignment = .center
    titleLabel.text = displayTitle

    subtitleLabel.font = .preferredFont(forTextStyle: .caption2)
    subtitleLabel.textColor = .secondaryLabel
    subtitleLabel.lineBreakMode = .byTruncatingMiddle
    subtitleLabel.textAlignment = .center
    subtitleLabel.text = currentTargetPath

    let titleStack = UIStackView(arrangedSubviews: [titleLabel, subtitleLabel])
    titleStack.axis = .vertical
    titleStack.alignment = .center
    titleStack.spacing = 1
    navigationItem.titleView = titleStack

    viewportButton = UIBarButtonItem(
      image: UIImage(systemName: "desktopcomputer"),
      style: .plain,
      target: self,
      action: #selector(toggleViewport)
    )
    viewportButton.accessibilityIdentifier = "web-preview-viewport"
    updateViewportButton()

    copyButton = UIBarButtonItem(
      image: UIImage(systemName: "doc.on.doc"),
      style: .plain,
      target: self,
      action: #selector(copyCurrentURL)
    )
    copyButton.accessibilityIdentifier = "web-preview-copy"
    copyButton.accessibilityLabel = tr("Copy URL", "复制地址")

    navigationItem.rightBarButtonItems = [copyButton, viewportButton]
  }

  private func configureLayout() {
    progressBar.translatesAutoresizingMaskIntoConstraints = false
    progressBar.isHidden = true
    container.translatesAutoresizingMaskIntoConstraints = false
    bottomBar.translatesAutoresizingMaskIntoConstraints = false

    backButton = UIBarButtonItem(
      image: UIImage(systemName: "chevron.backward"),
      style: .plain,
      target: self,
      action: #selector(goBack)
    )
    backButton.isEnabled = false
    backButton.accessibilityLabel = tr("Back", "后退")

    forwardButton = UIBarButtonItem(
      image: UIImage(systemName: "chevron.forward"),
      style: .plain,
      target: self,
      action: #selector(goForward)
    )
    forwardButton.isEnabled = false
    forwardButton.accessibilityLabel = tr("Forward", "前进")

    reloadButton = UIBarButtonItem(
      image: UIImage(systemName: "arrow.clockwise"),
      style: .plain,
      target: self,
      action: #selector(reloadPage)
    )
    reloadButton.accessibilityLabel = tr("Reload", "刷新")

    let flex = UIBarButtonItem(barButtonSystemItem: .flexibleSpace, target: nil, action: nil)
    let gap = UIBarButtonItem(barButtonSystemItem: .fixedSpace, target: nil, action: nil)
    gap.width = 20
    bottomBar.items = [backButton, gap, forwardButton, flex, reloadButton]

    view.addSubview(progressBar)
    view.addSubview(container)
    view.addSubview(bottomBar)

    NSLayoutConstraint.activate([
      progressBar.topAnchor.constraint(equalTo: view.safeAreaLayoutGuide.topAnchor),
      progressBar.leadingAnchor.constraint(equalTo: view.leadingAnchor),
      progressBar.trailingAnchor.constraint(equalTo: view.trailingAnchor),
      progressBar.heightAnchor.constraint(equalToConstant: 2),

      container.topAnchor.constraint(equalTo: progressBar.bottomAnchor),
      container.leadingAnchor.constraint(equalTo: view.leadingAnchor),
      container.trailingAnchor.constraint(equalTo: view.trailingAnchor),
      container.bottomAnchor.constraint(equalTo: bottomBar.topAnchor),

      bottomBar.leadingAnchor.constraint(equalTo: view.leadingAnchor),
      bottomBar.trailingAnchor.constraint(equalTo: view.trailingAnchor),
      bottomBar.bottomAnchor.constraint(equalTo: view.safeAreaLayoutGuide.bottomAnchor),
    ])

    overlay.translatesAutoresizingMaskIntoConstraints = false
    overlay.backgroundColor = .systemBackground
    container.addSubview(overlay)
    NSLayoutConstraint.activate([
      overlay.topAnchor.constraint(equalTo: container.topAnchor),
      overlay.leadingAnchor.constraint(equalTo: container.leadingAnchor),
      overlay.trailingAnchor.constraint(equalTo: container.trailingAnchor),
      overlay.bottomAnchor.constraint(equalTo: container.bottomAnchor),
    ])

    messageLabel.numberOfLines = 0
    messageLabel.textAlignment = .center
    messageLabel.font = .preferredFont(forTextStyle: .body)
    messageLabel.textColor = .secondaryLabel
    messageLabel.adjustsFontForContentSizeCategory = true

    retryButton.setTitle(tr("Retry", "重试"), for: .normal)
    retryButton.titleLabel?.font = .preferredFont(forTextStyle: .headline)
    retryButton.addTarget(self, action: #selector(retryConnection), for: .touchUpInside)

    copyOverlayButton.setTitle(tr("Copy URL", "复制地址"), for: .normal)
    copyOverlayButton.titleLabel?.font = .preferredFont(forTextStyle: .subheadline)
    copyOverlayButton.addTarget(self, action: #selector(copyCurrentURL), for: .touchUpInside)

    let stack = UIStackView(arrangedSubviews: [spinner, messageLabel, retryButton, copyOverlayButton])
    stack.axis = .vertical
    stack.alignment = .center
    stack.spacing = 12
    stack.translatesAutoresizingMaskIntoConstraints = false
    overlay.addSubview(stack)
    NSLayoutConstraint.activate([
      stack.centerYAnchor.constraint(equalTo: overlay.centerYAnchor),
      stack.leadingAnchor.constraint(equalTo: overlay.leadingAnchor, constant: 28),
      stack.trailingAnchor.constraint(equalTo: overlay.trailingAnchor, constant: -28),
    ])
  }

  private func configureWebView() {
    let config = WKWebViewConfiguration()
    config.websiteDataStore = .nonPersistent()
    if #available(iOS 15.4, *) {
      config.preferences.isElementFullscreenEnabled = false
    }
    config.allowsInlineMediaPlayback = true

    let wv = WKWebView(frame: .zero, configuration: config)
    wv.translatesAutoresizingMaskIntoConstraints = false
    wv.navigationDelegate = self
    wv.uiDelegate = self
    wv.allowsBackForwardNavigationGestures = true
    container.insertSubview(wv, belowSubview: overlay)
    NSLayoutConstraint.activate([
      wv.topAnchor.constraint(equalTo: container.topAnchor),
      wv.leadingAnchor.constraint(equalTo: container.leadingAnchor),
      wv.trailingAnchor.constraint(equalTo: container.trailingAnchor),
      wv.bottomAnchor.constraint(equalTo: container.bottomAnchor),
    ])
    webView = wv

    progressObservation = wv.observe(\.estimatedProgress, options: [.new]) { [weak self] view, _ in
      DispatchQueue.main.async {
        guard let self else { return }
        let p = Float(view.estimatedProgress)
        self.progressBar.isHidden = p >= 1.0 || p <= 0.0
        self.progressBar.setProgress(p, animated: true)
      }
    }
    urlObservation = wv.observe(\.url, options: [.new]) { [weak self] view, _ in
      DispatchQueue.main.async {
        self?.syncPathFromWebView(view.url)
      }
    }
    backObservation = wv.observe(\.canGoBack, options: [.new]) { [weak self] view, _ in
      DispatchQueue.main.async { self?.backButton.isEnabled = view.canGoBack }
    }
    forwardObservation = wv.observe(\.canGoForward, options: [.new]) { [weak self] view, _ in
      DispatchQueue.main.async { self?.forwardButton.isEnabled = view.canGoForward }
    }
  }

  private func showLoading() {
    overlay.isHidden = false
    spinner.isHidden = false
    spinner.startAnimating()
    messageLabel.text = tr("Connecting to \(targetHostPort)…", "正在连接 \(targetHostPort)…")
    retryButton.isHidden = true
    copyOverlayButton.isHidden = true
  }

  private func showError(_ message: String, allowRetry: Bool = true) {
    overlay.isHidden = false
    spinner.stopAnimating()
    spinner.isHidden = true
    messageLabel.text = message
    retryButton.isHidden = !allowRetry
    copyOverlayButton.isHidden = false
  }

  private func hideOverlay() {
    spinner.stopAnimating()
    overlay.isHidden = true
  }

  private func startPreview(forPath path: String) {
    guard !closing else { return }
    revokeSession()
    showLoading()
    let targetURLString = "http://\(targetHostPort)\(path.hasPrefix("/") ? path : "/\(path)")"
    var req = URLRequest(url: sessionEndpoint)
    req.httpMethod = "POST"
    req.setValue("application/json", forHTTPHeaderField: "Content-Type")
    for (k, v) in headers { req.setValue(v, forHTTPHeaderField: k) }
    var payload: [String: Any] = ["url": targetURLString]
    if !basePath.isEmpty {
      payload["base_path"] = basePath
    }
    req.httpBody = try? JSONSerialization.data(withJSONObject: payload)

    let sessionEndpoint = self.sessionEndpoint
    let headers = self.headers
    let task = urlSession.dataTask(with: req) { [weak self] data, response, error in
      let parsed = data.flatMap { try? JSONSerialization.jsonObject(with: $0) as? [String: Any] }
      let mintedID = parsed?["id"] as? String
      DispatchQueue.main.async {
        guard let self, !self.closing else {
          if let http = response as? HTTPURLResponse, http.statusCode == 200,
             let id = mintedID, !id.isEmpty {
            Self.sendRevoke(id: id, endpoint: sessionEndpoint, headers: headers)
          }
          return
        }
        if error != nil {
          self.showError(self.tr(
            "Could not reach the paired host. Check the connection and try again.",
            "无法连接到主机，请检查连接后重试。"
          ))
          return
        }
        guard let http = response as? HTTPURLResponse else {
          self.showError(self.tr("Could not start preview.", "无法启动预览。"))
          return
        }
        let code = parsed?["code"] as? String ?? ""
        switch http.statusCode {
        case 200:
          guard let id = mintedID, !id.isEmpty,
                let entryPath = parsed?["entry_url"] as? String else {
            self.showError(self.tr("Invalid preview session response.", "预览会话响应无效。"))
            return
          }
          if !self.basePath.isEmpty && !entryPath.hasPrefix(self.basePath + "/") {
            Self.sendRevoke(id: id, endpoint: sessionEndpoint, headers: headers)
            self.showError(self.tr(
              "Update gtmux on the host to preview local web servers over this tunnel.",
              "请升级主机上的 gtmux 以支持在当前隧道下预览本地服务。"
            ), allowRetry: false)
            return
          }
          guard let entryURL = URL(string: entryPath, relativeTo: self.baseURL)?.absoluteURL,
                self.sameOrigin(entryURL) else {
            Self.sendRevoke(id: id, endpoint: sessionEndpoint, headers: headers)
            self.showError(self.tr("Invalid preview session response.", "预览会话响应无效。"))
            return
          }
          self.activeSessionID = id
          self.retriedExpiry = false
          self.webView?.load(URLRequest(url: entryURL))
        case 403:
          self.showError(self.tr(
            "Localhost preview is only available on paired owner devices.",
            "本地服务预览仅对已配对的本机设备开放。"
          ), allowRetry: false)
        case 404, 405, 501:
          self.showError(self.tr(
            "Update gtmux on the host to preview local web servers.",
            "请升级主机上的 gtmux 以支持本地 Web 服务预览。"
          ), allowRetry: false)
        case 502:
          if code == "unreachable" {
            self.showError(self.tr(
              "No local web server is listening on \(self.targetHostPort). Make sure it is still running.",
              "本机 \(self.targetHostPort) 当前未响应，请确认服务仍在运行。"
            ))
          } else {
            self.showError(self.tr("Local server failed to respond.", "本地服务响应失败。"))
          }
        default:
          self.showError(self.tr(
            "Could not start preview (HTTP \(http.statusCode)).",
            "无法启动预览（HTTP \(http.statusCode)）。"
          ))
        }
      }
    }
    task.resume()
  }

  private static func sendRevoke(id: String, endpoint: URL, headers: [String: String]) {
    guard !id.isEmpty,
          var comps = URLComponents(url: endpoint, resolvingAgainstBaseURL: false) else { return }
    comps.queryItems = [URLQueryItem(name: "id", value: id)]
    guard let delURL = comps.url else { return }
    var req = URLRequest(url: delURL)
    req.httpMethod = "DELETE"
    for (k, v) in headers { req.setValue(v, forHTTPHeaderField: k) }
    let cfg = URLSessionConfiguration.ephemeral
    cfg.timeoutIntervalForRequest = 5
    cfg.httpShouldSetCookies = false
    let sess = URLSession(configuration: cfg, delegate: PreviewNoRedirectDelegate(), delegateQueue: nil)
    sess.dataTask(with: req).resume()
    sess.finishTasksAndInvalidate()
  }

  private func revokeSession() {
    guard let id = activeSessionID, !id.isEmpty else { return }
    activeSessionID = nil
    Self.sendRevoke(id: id, endpoint: sessionEndpoint, headers: headers)
  }

  private func teardown() {
    closing = true
    revokeSession()
    progressObservation?.invalidate()
    progressObservation = nil
    urlObservation?.invalidate()
    urlObservation = nil
    backObservation?.invalidate()
    backObservation = nil
    forwardObservation?.invalidate()
    forwardObservation = nil
    webView?.stopLoading()
    webView?.navigationDelegate = nil
    webView?.uiDelegate = nil
    urlSession.invalidateAndCancel()
  }

  private func sameOrigin(_ url: URL) -> Bool {
    guard let s1 = url.scheme?.lowercased(), let s2 = baseURL.scheme?.lowercased(), s1 == s2,
          let h1 = url.host?.lowercased(), let h2 = baseURL.host?.lowercased(), h1 == h2 else {
      return false
    }
    let p1 = url.port ?? (s1 == "https" ? 443 : 80)
    let p2 = baseURL.port ?? (s2 == "https" ? 443 : 80)
    return p1 == p2
  }

  private func hasBasePath(_ path: String) -> Bool {
    guard !basePath.isEmpty else { return true }
    return path == basePath || path.hasPrefix(basePath + "/")
      || path.hasPrefix(basePath + "?") || path.hasPrefix(basePath + "#")
  }

  private func prefixBasePath(_ path: String) -> String {
    guard !basePath.isEmpty else { return path }
    let normalized = path.hasPrefix("/") ? path : "/\(path)"
    if hasBasePath(normalized) { return normalized }
    return basePath + normalized
  }

  private func stripBasePath(_ path: String) -> String {
    guard !basePath.isEmpty else { return path }
    if path == basePath { return "/" }
    if path.hasPrefix(basePath + "/") {
      return String(path.dropFirst(basePath.count))
    }
    if path.hasPrefix(basePath + "?") || path.hasPrefix(basePath + "#") {
      return "/" + String(path.dropFirst(basePath.count))
    }
    return path
  }

  private func rewrittenSameOriginForBasePath(_ url: URL) -> URL? {
    guard !basePath.isEmpty, sameOrigin(url),
          let path = Self.encodedPathQueryFragment(of: url),
          !hasBasePath(path),
          let rewritten = URL(string: prefixBasePath(path), relativeTo: baseURL)?.absoluteURL,
          sameOrigin(rewritten) else {
      return nil
    }
    return rewritten
  }

  private func rewrittenSamePortLoopback(_ url: URL) -> URL? {
    guard let scheme = url.scheme?.lowercased(), scheme == "http",
          let host = url.host?.lowercased(),
          (host == "127.0.0.1" || host == "localhost" || host == "::1"),
          url.port == targetPort,
          let path = Self.encodedPathQueryFragment(of: url),
          let rewritten = URL(string: prefixBasePath(path), relativeTo: baseURL)?.absoluteURL,
          sameOrigin(rewritten) else {
      return nil
    }
    return rewritten
  }

  private func syncPathFromWebView(_ url: URL?) {
    guard let url, sameOrigin(url),
          let rawPath = Self.encodedPathQueryFragment(of: url) else { return }
    let path = stripBasePath(rawPath)
    if path.hasPrefix("/_gtmux/preview/enter/") { return }
    currentTargetPath = path
    subtitleLabel.text = path
  }

  private func updateViewportButton() {
    viewportButton.image = UIImage(systemName: desktopMode ? "iphone" : "desktopcomputer")
    viewportButton.accessibilityLabel = desktopMode
      ? tr("Switch to mobile layout", "切换为移动视图")
      : tr("Switch to desktop layout", "切换为桌面视图")
  }

  @objc private func toggleViewport() {
    desktopMode.toggle()
    updateViewportButton()
    if let url = webView?.url {
      webView?.load(URLRequest(url: url))
    } else {
      startPreview(forPath: currentTargetPath)
    }
  }

  @objc private func goBack() { webView?.goBack() }
  @objc private func goForward() { webView?.goForward() }

  @objc private func reloadPage() {
    if !overlay.isHidden || activeSessionID == nil {
      startPreview(forPath: currentTargetPath)
    } else {
      webView?.reload()
    }
  }

  @objc private func retryConnection() {
    startPreview(forPath: currentTargetPath)
  }

  @objc private func copyCurrentURL() {
    let full = "http://\(targetHostPort)\(currentTargetPath)"
    UIPasteboard.general.string = full
    copyButton.image = UIImage(systemName: "checkmark")
    DispatchQueue.main.asyncAfter(deadline: .now() + 1.2) { [weak self] in
      self?.copyButton.image = UIImage(systemName: "doc.on.doc")
    }
  }

  @objc private func closePreview() {
    teardown()
    dismiss(animated: true)
  }

  private func isCancelledOrPolicyInterrupt(_ error: Error) -> Bool {
    let ns = error as NSError
    if ns.code == NSURLErrorCancelled { return true }
    // WebKitErrorDomain code 102 ("Frame load interrupted") fires when decidePolicyFor
    // cancels a response (e.g. 410 expired auto-retry, 502 unreachable, or downloads).
    return ns.domain == "WebKitErrorDomain" && ns.code == 102
  }

  // MARK: - WKNavigationDelegate

  func webView(
    _ webView: WKWebView,
    decidePolicyFor navigationAction: WKNavigationAction,
    preferences: WKWebpagePreferences,
    decisionHandler: @escaping (WKNavigationActionPolicy, WKWebpagePreferences) -> Void
  ) {
    preferences.preferredContentMode = desktopMode ? .desktop : .mobile
    guard let url = navigationAction.request.url else {
      decisionHandler(.cancel, preferences)
      return
    }
    let scheme = url.scheme?.lowercased() ?? ""
    if scheme != "http" && scheme != "https" && scheme != "about" {
      decisionHandler(.cancel, preferences)
      return
    }
    if navigationAction.targetFrame?.isMainFrame == true {
      if sameOrigin(url) {
        if let prefixed = rewrittenSameOriginForBasePath(url) {
          decisionHandler(.cancel, preferences)
          webView.load(URLRequest(url: prefixed))
          return
        }
        decisionHandler(.allow, preferences)
        return
      }
      if let rewritten = rewrittenSamePortLoopback(url) {
        decisionHandler(.cancel, preferences)
        webView.load(URLRequest(url: rewritten))
        return
      }
      if navigationAction.navigationType == .linkActivated && (scheme == "http" || scheme == "https") {
        decisionHandler(.cancel, preferences)
        if presentedViewController == nil {
          let safari = SFSafariViewController(url: url)
          present(safari, animated: true)
        }
        return
      }
      decisionHandler(.cancel, preferences)
      return
    }
    decisionHandler(.allow, preferences)
  }

  func webView(
    _ webView: WKWebView,
    decidePolicyFor navigationResponse: WKNavigationResponse,
    decisionHandler: @escaping (WKNavigationResponsePolicy) -> Void
  ) {
    if !navigationResponse.canShowMIMEType {
      decisionHandler(.cancel)
      return
    }
    if navigationResponse.isForMainFrame,
       let http = navigationResponse.response as? HTTPURLResponse {
      let statusHeader = http.value(forHTTPHeaderField: "X-Gtmux-Preview-Status") ?? ""
      if http.statusCode == 410 && statusHeader == "expired" {
        decisionHandler(.cancel)
        if !retriedExpiry {
          retriedExpiry = true
          startPreview(forPath: currentTargetPath)
        } else {
          showError(tr("Preview session expired. Tap Retry to reconnect.", "预览会话已过期，请点击重试重新连接。"))
        }
        return
      }
      if http.statusCode == 502 && statusHeader == "unreachable" {
        decisionHandler(.cancel)
        showError(tr(
          "Local server on \(targetHostPort) stopped responding. Check that it is still running.",
          "本机 \(targetHostPort) 已停止响应，请确认服务仍在运行。"
        ))
        return
      }
    }
    decisionHandler(.allow)
  }

  func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
    hideOverlay()
    syncPathFromWebView(webView.url)
  }

  func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
    if isCancelledOrPolicyInterrupt(error) { return }
    showError(tr("Could not load preview page. Check the connection and try again.", "页面未能加载，请检查连接后重试。"))
  }

  func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
    if isCancelledOrPolicyInterrupt(error) { return }
    showError(tr("Could not load preview page. Check the connection and try again.", "页面未能加载，请检查连接后重试。"))
  }

  func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
    showError(tr("Preview stopped. Tap Retry to reload.", "预览已停止，请点击重试重新加载。"))
  }

  // MARK: - WKUIDelegate

  func webView(
    _ webView: WKWebView,
    createWebViewWith configuration: WKWebViewConfiguration,
    for navigationAction: WKNavigationAction,
    windowFeatures: WKWindowFeatures
  ) -> WKWebView? {
    if let url = navigationAction.request.url {
      if sameOrigin(url) {
        if let prefixed = rewrittenSameOriginForBasePath(url) {
          webView.load(URLRequest(url: prefixed))
        } else {
          webView.load(navigationAction.request)
        }
      } else if let rewritten = rewrittenSamePortLoopback(url) {
        webView.load(URLRequest(url: rewritten))
      } else if let scheme = url.scheme?.lowercased(), (scheme == "http" || scheme == "https"),
                presentedViewController == nil {
        present(SFSafariViewController(url: url), animated: true)
      }
    }
    return nil
  }

  @available(iOS 15.0, *)
  func webView(
    _ webView: WKWebView,
    requestMediaCapturePermissionFor origin: WKSecurityOrigin,
    initiatedByFrame frame: WKFrameInfo,
    type: WKMediaCaptureType,
    decisionHandler: @escaping (WKPermissionDecision) -> Void
  ) {
    decisionHandler(.deny)
  }
}

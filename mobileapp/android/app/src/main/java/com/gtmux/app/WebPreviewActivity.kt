package com.gtmux.app

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Color
import android.net.Uri
import android.os.Bundle
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.webkit.CookieManager
import android.webkit.PermissionRequest
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebStorage
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.FrameLayout
import android.widget.ImageButton
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import com.facebook.react.bridge.Promise
import com.facebook.react.bridge.ReactApplicationContext
import com.facebook.react.bridge.ReactContextBaseJavaModule
import com.facebook.react.bridge.ReactMethod
import com.facebook.react.bridge.ReadableMap
import org.json.JSONObject
import java.io.OutputStreamWriter
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Executors

data class WebPreviewRequest(
  val sessionURL: String,
  val baseURL: String,
  val basePath: String,
  val headers: Map<String, String>,
  val url: String,
  val title: String,
  val lang: String,
  val appearance: String,
) {
  companion object {
    fun parse(json: JSONObject): WebPreviewRequest {
      val sessionURL = json.optString("sessionURL", "")
      val baseURL = json.optString("baseURL", "")
      val url = json.optString("url", "")
      require(sessionURL.startsWith("http://") || sessionURL.startsWith("https://"))
      require(baseURL.startsWith("http://") || baseURL.startsWith("https://"))
      require(url.startsWith("http://"))
      WebPreviewPolicy.parseTargetPort(url)
      val rawBasePath = json.optString("basePath", "").ifBlank { Uri.parse(baseURL).encodedPath.orEmpty() }
      val trimmedBasePath = rawBasePath.trim().trimEnd('/')
      val basePath = if (trimmedBasePath.isEmpty() || trimmedBasePath == "/") "" else trimmedBasePath
      val rawHeaderMap = LinkedHashMap<String, String>()
      val rawHeaders = json.optJSONObject("headers")
      if (rawHeaders != null) {
        val keys = rawHeaders.keys()
        while (keys.hasNext()) {
          val k = keys.next()
          rawHeaderMap[k] = rawHeaders.optString(k, "")
        }
      }
      val headers = WebPreviewPolicy.filterHeaders(rawHeaderMap)
      val title = json.optString("title", "")
      val lang = json.optString("lang", "en")
      val appearance = json.optString("appearance", "")
      return WebPreviewRequest(sessionURL, baseURL, basePath, headers, url, title, lang, appearance)
    }
  }
}

/** In-memory launch handoff; credentials never enter an Intent extra or saved instance state. */
object WebPreviewLaunches {
  private val requests = ConcurrentHashMap<String, WebPreviewRequest>()
  fun add(request: WebPreviewRequest): String {
    val id = UUID.randomUUID().toString()
    requests[id] = request
    return id
  }
  fun take(id: String?) = if (id == null) null else requests.remove(id)
}

class WebPreviewModule(context: ReactApplicationContext) : ReactContextBaseJavaModule(context) {
  override fun getName() = "GtmuxWebPreview"

  @ReactMethod
  fun open(value: ReadableMap, promise: Promise) {
    try {
      val request = WebPreviewRequest.parse(JSONObject(value.toHashMap()))
      reactApplicationContext.runOnUiQueueThread {
        val activity = reactApplicationContext.currentActivity
        if (activity == null) {
          promise.reject("unavailable", "No active window")
          return@runOnUiQueueThread
        }
        val id = WebPreviewLaunches.add(request)
        try {
          activity.startActivity(Intent(activity, WebPreviewActivity::class.java).putExtra("request", id))
          promise.resolve(null)
        } catch (error: Exception) {
          WebPreviewLaunches.take(id)
          promise.reject("unavailable", "Could not open local preview", error)
        }
      }
    } catch (error: Exception) {
      promise.reject("invalid", "Invalid preview request", error)
    }
  }
}

class WebPreviewActivity : ComponentActivity() {
  private val worker = Executors.newSingleThreadExecutor()
  private val webBackCallback = object : OnBackPressedCallback(false) {
    override fun handleOnBackPressed() {
      web?.goBack()
    }
  }
  private lateinit var request: WebPreviewRequest
  private lateinit var baseUri: Uri
  private var targetPort: Int = -1
  private lateinit var targetHostPort: String
  private lateinit var displayTitle: String
  private var currentPath: String = "/"
  private var activeSessionID: String? = null
  private var desktopMode = false
  private var retriedExpiry = false
  private var mainFrameFailed = false
  private var defaultUserAgent: String = ""

  private lateinit var root: LinearLayout
  private lateinit var content: FrameLayout
  private lateinit var progressBar: ProgressBar
  private lateinit var titleView: TextView
  private lateinit var subtitleView: TextView
  private lateinit var viewportBtn: Button
  private lateinit var backBtn: Button
  private lateinit var forwardBtn: Button
  private var web: WebView? = null
  private var statusOverlay: View? = null

  private val dark: Boolean
    get() = when (request.appearance) {
      "dark" -> true
      "light" -> false
      else -> (resources.configuration.uiMode and 0x30) == 0x20
    }

  private fun tr(en: String, zh: String) = if (request.lang == "zh") zh else en
  private fun dp(value: Int) = (resources.displayMetrics.density * value).toInt()

  override fun onCreate(savedInstanceState: Bundle?) {
    super.onCreate(savedInstanceState)
    val input = WebPreviewLaunches.take(intent.getStringExtra("request"))
    if (input == null) {
      finish()
      return
    }
    request = input
    baseUri = Uri.parse(request.baseURL)
    val targetUri = Uri.parse(request.url)
    targetPort = WebPreviewPolicy.parseTargetPort(request.url)
    targetHostPort = WebPreviewPolicy.formatHostPort(targetUri.host, targetPort)
    displayTitle = WebPreviewPolicy.resolveDisplayTitle(request.title, targetHostPort)
    currentPath = buildPath(targetUri) ?: "/"

    val background = if (dark) Color.rgb(17, 17, 20) else Color.WHITE
    val foreground = if (dark) Color.rgb(232, 232, 237) else Color.rgb(36, 38, 43)
    val muted = if (dark) Color.rgb(156, 158, 166) else Color.rgb(108, 112, 120)
    val border = if (dark) Color.rgb(42, 43, 48) else Color.rgb(225, 227, 232)

    window.setBackgroundDrawable(android.graphics.drawable.ColorDrawable(background))
    root = LinearLayout(this).apply {
      orientation = LinearLayout.VERTICAL
      setBackgroundColor(background)
    }
    ViewCompat.setOnApplyWindowInsetsListener(root) { view, insets ->
      val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
      view.setPadding(bars.left, bars.top, bars.right, bars.bottom)
      insets
    }

    fun textBtn(label: String, desc: String, action: () -> Unit) = Button(this, null, android.R.attr.borderlessButtonStyle).apply {
      text = label
      contentDescription = desc
      minWidth = dp(44)
      minHeight = dp(48)
      setPadding(dp(8), 0, dp(8), 0)
      setTextColor(foreground)
      isAllCaps = false
      setOnClickListener { action() }
    }

    val toolbar = LinearLayout(this).apply {
      gravity = Gravity.CENTER_VERTICAL
      setPadding(dp(4), 0, dp(4), 0)
    }
    val closeBtn = ImageButton(this).apply {
      layoutParams = LinearLayout.LayoutParams(dp(48), dp(48))
      setImageResource(R.drawable.document_close)
      imageTintList = android.content.res.ColorStateList.valueOf(foreground)
      val outValue = android.util.TypedValue()
      theme.resolveAttribute(android.R.attr.selectableItemBackgroundBorderless, outValue, true)
      setBackgroundResource(outValue.resourceId)
      contentDescription = tr("Close preview", "关闭预览")
      setPadding(dp(12), dp(12), dp(12), dp(12))
      setOnClickListener { finish() }
    }
    toolbar.addView(closeBtn)

    val titleBox = LinearLayout(this).apply {
      orientation = LinearLayout.VERTICAL
      gravity = Gravity.CENTER_VERTICAL
      setPadding(dp(4), dp(4), dp(4), dp(4))
    }
    titleView = TextView(this).apply {
      text = displayTitle
      setTextColor(foreground)
      textSize = 15f
      maxLines = 1
      ellipsize = android.text.TextUtils.TruncateAt.MIDDLE
    }
    subtitleView = TextView(this).apply {
      text = currentPath
      setTextColor(muted)
      textSize = 12f
      maxLines = 1
      ellipsize = android.text.TextUtils.TruncateAt.MIDDLE
    }
    titleBox.addView(titleView)
    titleBox.addView(subtitleView)
    toolbar.addView(titleBox, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))

    viewportBtn = textBtn(tr("Desktop", "桌面"), tr("Toggle viewport", "切换视图")) { toggleViewport() }
    toolbar.addView(viewportBtn)
    toolbar.addView(textBtn(tr("Copy", "复制"), tr("Copy URL", "复制地址")) { copyCurrentURL() })
    root.addView(toolbar)

    progressBar = ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal).apply {
      max = 100
      visibility = View.GONE
    }
    root.addView(progressBar, LinearLayout.LayoutParams(-1, dp(2)))

    content = FrameLayout(this)
    root.addView(content, LinearLayout.LayoutParams(-1, 0, 1f))

    val divider = View(this).apply { setBackgroundColor(border) }
    root.addView(divider, LinearLayout.LayoutParams(-1, 1))

    val bottomBar = LinearLayout(this).apply {
      gravity = Gravity.CENTER_VERTICAL
      setPadding(dp(8), 0, dp(8), 0)
    }
    backBtn = textBtn("‹", tr("Back", "后退")) { web?.goBack() }.apply { isEnabled = false }
    forwardBtn = textBtn("›", tr("Forward", "前进")) { web?.goForward() }.apply { isEnabled = false }
    val spacer = View(this)
    val reloadBtn = textBtn(tr("Reload", "刷新"), tr("Reload", "刷新")) { reloadPage() }
    bottomBar.addView(backBtn)
    bottomBar.addView(forwardBtn)
    bottomBar.addView(spacer, LinearLayout.LayoutParams(0, 1, 1f))
    bottomBar.addView(reloadBtn)
    root.addView(bottomBar)

    setContentView(root)
    onBackPressedDispatcher.addCallback(this, webBackCallback)
    WindowCompat.getInsetsController(window, root).apply {
      isAppearanceLightStatusBars = !dark
      isAppearanceLightNavigationBars = !dark
    }

    setupWebView()
    startPreview(currentPath)
  }

  private fun setupWebView() {
    clearPreviewState()
    val wv = WebView(this)
    web = wv
    runCatching {
      CookieManager.getInstance().setAcceptCookie(true)
      CookieManager.getInstance().setAcceptThirdPartyCookies(wv, false)
    }
    defaultUserAgent = wv.settings.userAgentString
    wv.settings.apply {
      javaScriptEnabled = true
      domStorageEnabled = true
      allowFileAccess = false
      allowContentAccess = false
      javaScriptCanOpenWindowsAutomatically = false
      setSupportMultipleWindows(false)
      setGeolocationEnabled(false)
      builtInZoomControls = true
      displayZoomControls = false
      loadsImagesAutomatically = true
      useWideViewPort = true
      loadWithOverviewMode = true
      mixedContentMode = WebSettings.MIXED_CONTENT_COMPATIBILITY_MODE
    }
    wv.setDownloadListener { _, _, _, _, _ -> Unit }
    wv.webChromeClient = object : WebChromeClient() {
      override fun onProgressChanged(view: WebView?, newProgress: Int) {
        progressBar.visibility = if (newProgress in 1..99) View.VISIBLE else View.GONE
        progressBar.progress = newProgress
      }
      override fun onPermissionRequest(request: PermissionRequest) {
        request.deny()
      }
    }
    wv.webViewClient = object : WebViewClient() {
      override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
        content.removeView(view)
        if (web === view) web = null
        view.destroy()
        if (!isFinishing && !isDestroyed) {
          mainFrameFailed = true
          showStatus(tr("Preview stopped. Tap Retry to reload.", "预览已停止，请点击重试重新加载。"), allowRetry = true)
        }
        return true
      }

      override fun onPageStarted(view: WebView?, url: String?, favicon: Bitmap?) {
        super.onPageStarted(view, url, favicon)
        mainFrameFailed = false
      }

      override fun shouldOverrideUrlLoading(view: WebView, nav: WebResourceRequest): Boolean {
        val uri = nav.url
        val scheme = uri.scheme?.lowercase() ?: ""
        if (scheme != "http" && scheme != "https" && scheme != "about") return true
        if (!nav.isForMainFrame) return false
        if (sameOrigin(uri)) {
          val prefixed = rewrittenSameOriginForBasePath(uri)
          if (prefixed != null) {
            view.loadUrl(prefixed)
            return true
          }
          return false
        }
        val rewritten = rewrittenSamePortLoopback(uri)
        if (rewritten != null) {
          view.loadUrl(rewritten)
          return true
        }
        if (nav.hasGesture() && (scheme == "http" || scheme == "https")) {
          runCatching { startActivity(Intent(Intent.ACTION_VIEW, uri)) }
        }
        return true
      }

      override fun onPageFinished(view: WebView?, url: String?) {
        super.onPageFinished(view, url)
        if (!mainFrameFailed) {
          hideStatus()
        }
        updateNavButtons()
        if (url != null) syncPathFromUrl(Uri.parse(url))
      }

      override fun onReceivedHttpError(view: WebView?, req: WebResourceRequest?, errorResponse: WebResourceResponse?) {
        if (req?.isForMainFrame != true || errorResponse == null) return
        val status = errorResponse.statusCode
        val header = errorResponse.responseHeaders?.entries
          ?.firstOrNull { it.key.equals("X-Gtmux-Preview-Status", ignoreCase = true) }
          ?.value ?: ""
        if (status == 410 && header == "expired") {
          mainFrameFailed = true
          if (!retriedExpiry) {
            retriedExpiry = true
            startPreview(currentPath)
          } else {
            showStatus(tr("Preview session expired. Tap Retry to reconnect.", "预览会话已过期，请点击重试重新连接。"), allowRetry = true)
          }
        } else if (status == 502 && header == "unreachable") {
          mainFrameFailed = true
          showStatus(
            tr("Local server on $targetHostPort stopped responding. Check that it is still running.",
              "本机 $targetHostPort 已停止响应，请确认服务仍在运行。"),
            allowRetry = true
          )
        }
      }

      override fun onReceivedError(view: WebView?, req: WebResourceRequest?, error: WebResourceError?) {
        if (req?.isForMainFrame == true) {
          mainFrameFailed = true
          showStatus(tr("Could not load preview page. Check the connection and try again.", "页面未能加载，请检查连接后重试。"), allowRetry = true)
        }
      }
    }
    content.addView(wv, FrameLayout.LayoutParams(-1, -1))
  }

  private fun startPreview(path: String) {
    if (isFinishing || isDestroyed || worker.isShutdown) return
    revokeSession()
    mainFrameFailed = false
    showStatus(tr("Connecting to $targetHostPort…", "正在连接 $targetHostPort…"), allowRetry = false)
    val normalized = if (path.startsWith("/")) path else "/$path"
    val fullTarget = "http://$targetHostPort$normalized"
    runCatching {
      worker.execute {
        var conn: HttpURLConnection? = null
        try {
          conn = (URL(request.sessionURL).openConnection() as HttpURLConnection).apply {
            requestMethod = "POST"
            connectTimeout = 15_000
            readTimeout = 15_000
            doOutput = true
            instanceFollowRedirects = false
            setRequestProperty("Content-Type", "application/json")
            request.headers.forEach { (k, v) -> setRequestProperty(k, v) }
          }
          OutputStreamWriter(conn.outputStream, Charsets.UTF_8).use {
            val payload = JSONObject().put("url", fullTarget)
            if (request.basePath.isNotEmpty()) {
              payload.put("base_path", request.basePath)
            }
            it.write(payload.toString())
          }
          val status = conn.responseCode
          val stream = if (status in 200..299) conn.inputStream else conn.errorStream
          val body = stream?.bufferedReader()?.use { it.readText() } ?: ""
          val parsed = runCatching { JSONObject(body) }.getOrNull()
          val mintedId = parsed?.optString("id", "") ?: ""
          if ((isFinishing || isDestroyed) && status == 200 && mintedId.isNotEmpty()) {
            sendRevokeRequest(mintedId)
            return@execute
          }
          runOnUiThread {
            if (isFinishing || isDestroyed) {
              if (status == 200 && mintedId.isNotEmpty()) sendRevokeAsync(mintedId)
              return@runOnUiThread
            }
            when (status) {
              200 -> {
                val entry = parsed?.optString("entry_url", "") ?: ""
                if (mintedId.isEmpty() || entry.isEmpty()) {
                  showStatus(tr("Invalid preview session response.", "预览会话响应无效。"), allowRetry = true)
                  return@runOnUiThread
                }
                if (request.basePath.isNotEmpty() && !entry.startsWith("${request.basePath}/")) {
                  sendRevokeAsync(mintedId)
                  showStatus(
                    tr("Update gtmux on the host to preview local web servers over this tunnel.",
                      "请升级主机上的 gtmux 以支持在当前隧道下预览本地服务。"),
                    allowRetry = false
                  )
                  return@runOnUiThread
                }
                val entryURL = URL(URL(request.baseURL), entry).toString()
                if (!sameOrigin(Uri.parse(entryURL))) {
                  sendRevokeAsync(mintedId)
                  showStatus(tr("Invalid preview session response.", "预览会话响应无效。"), allowRetry = true)
                  return@runOnUiThread
                }
                activeSessionID = mintedId
                retriedExpiry = false
                if (web == null) setupWebView()
                web?.loadUrl(entryURL)
              }
              403 -> showStatus(tr("Localhost preview is only available on paired owner devices.", "本地服务预览仅对已配对的本机设备开放。"), allowRetry = false)
              404, 405, 501 -> showStatus(tr("Update gtmux on the host to preview local web servers.", "请升级主机上的 gtmux 以支持本地 Web 服务预览。"), allowRetry = false)
              502 -> showStatus(
                tr("No local web server is listening on $targetHostPort. Make sure it is still running.",
                  "本机 $targetHostPort 当前未响应，请确认服务仍在运行。"),
                allowRetry = true
              )
              else -> showStatus(tr("Could not start preview (HTTP $status).", "无法启动预览（HTTP $status）。"), allowRetry = true)
            }
          }
        } catch (_: Exception) {
          runOnUiThread {
            if (!isFinishing && !isDestroyed) {
              showStatus(tr("Could not reach the paired host. Check the connection and try again.", "无法连接到主机，请检查连接后重试。"), allowRetry = true)
            }
          }
        } finally {
          conn?.disconnect()
        }
      }
    }
  }

  private fun showStatus(message: String, allowRetry: Boolean) {
    hideStatus()
    val background = if (dark) Color.rgb(17, 17, 20) else Color.WHITE
    val box = LinearLayout(this).apply {
      orientation = LinearLayout.VERTICAL
      gravity = Gravity.CENTER
      setBackgroundColor(background)
      setPadding(dp(24), dp(24), dp(24), dp(24))
    }
    box.addView(TextView(this).apply {
      text = message
      textSize = 15f
      gravity = Gravity.CENTER
      setTextColor(if (dark) Color.LTGRAY else Color.DKGRAY)
    })
    if (allowRetry) {
      box.addView(Button(this).apply {
        text = tr("Retry", "重试")
        minHeight = dp(48)
        setOnClickListener { startPreview(currentPath) }
      }, LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
        topMargin = dp(16)
      })
    }
    statusOverlay = box
    content.addView(box, FrameLayout.LayoutParams(-1, -1))
    updateNavButtons()
  }

  private fun hideStatus() {
    statusOverlay?.let { content.removeView(it) }
    statusOverlay = null
    updateNavButtons()
  }

  private fun toggleViewport() {
    desktopMode = !desktopMode
    viewportBtn.text = if (desktopMode) tr("Mobile", "移动") else tr("Desktop", "桌面")
    web?.settings?.userAgentString = if (desktopMode) {
      "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
    } else {
      defaultUserAgent
    }
    reloadPage()
  }

  private fun reloadPage() {
    if (statusOverlay != null || activeSessionID == null) {
      startPreview(currentPath)
    } else {
      web?.reload()
    }
  }

  private fun copyCurrentURL() {
    val full = "http://$targetHostPort$currentPath"
    val cm = getSystemService(CLIPBOARD_SERVICE) as? ClipboardManager
    cm?.setPrimaryClip(ClipData.newPlainText("Local preview URL", full))
    Toast.makeText(this, tr("Copied URL", "已复制地址"), Toast.LENGTH_SHORT).show()
  }

  private fun updateNavButtons() {
    val canBack = web?.canGoBack() == true
    backBtn.isEnabled = canBack
    forwardBtn.isEnabled = web?.canGoForward() == true
    webBackCallback.isEnabled = statusOverlay == null && canBack
  }

  private fun sameOrigin(uri: Uri): Boolean {
    val s1 = uri.scheme?.lowercase() ?: return false
    val s2 = baseUri.scheme?.lowercase() ?: return false
    if (s1 != s2) return false
    if (!uri.host.equals(baseUri.host, ignoreCase = true)) return false
    val p1 = if (uri.port > 0) uri.port else if (s1 == "https") 443 else 80
    val p2 = if (baseUri.port > 0) baseUri.port else if (s2 == "https") 443 else 80
    return p1 == p2
  }

  private fun hasBasePath(path: String): Boolean {
    val bp = request.basePath
    if (bp.isEmpty()) return true
    return path == bp || path.startsWith("$bp/") || path.startsWith("$bp?") || path.startsWith("$bp#")
  }

  private fun prefixBasePath(path: String): String {
    val bp = request.basePath
    if (bp.isEmpty()) return path
    val normalized = if (path.startsWith("/")) path else "/$path"
    return if (hasBasePath(normalized)) normalized else bp + normalized
  }

  private fun stripBasePath(path: String): String {
    val bp = request.basePath
    if (bp.isEmpty()) return path
    if (path == bp) return "/"
    if (path.startsWith("$bp/")) return path.substring(bp.length)
    if (path.startsWith("$bp?") || path.startsWith("$bp#")) return "/" + path.substring(bp.length)
    return path
  }

  private fun rewrittenSameOriginForBasePath(uri: Uri): String? {
    if (request.basePath.isEmpty() || !sameOrigin(uri)) return null
    val rawPath = buildPath(uri) ?: return null
    if (hasBasePath(rawPath)) return null
    val rewritten = URL(URL(request.baseURL), prefixBasePath(rawPath)).toString()
    return if (sameOrigin(Uri.parse(rewritten))) rewritten else null
  }

  private fun rewrittenSamePortLoopback(uri: Uri): String? {
    if (!uri.scheme.equals("http", ignoreCase = true)) return null
    val host = uri.host?.lowercase() ?: return null
    if (host != "127.0.0.1" && host != "localhost" && host != "::1" && host != "[::1]") return null
    if (uri.port != targetPort) return null
    val safePath = buildPath(uri) ?: return null
    val rewritten = URL(URL(request.baseURL), prefixBasePath(safePath)).toString()
    return if (sameOrigin(Uri.parse(rewritten))) rewritten else null
  }

  private fun buildPath(uri: Uri): String? {
    val encoded = uri.encodedPath.orEmpty().ifEmpty { "/" }
    val decoded = uri.path.orEmpty()
    if (!encoded.startsWith("/") || encoded.startsWith("//") || decoded.startsWith("//")
      || encoded.contains("\\") || decoded.contains("\\")) {
      return null
    }
    var p = encoded
    val q = uri.encodedQuery
    if (!q.isNullOrEmpty()) p += "?$q"
    val f = uri.encodedFragment
    if (!f.isNullOrEmpty()) p += "#$f"
    return p
  }

  private fun syncPathFromUrl(uri: Uri) {
    if (!sameOrigin(uri)) return
    val rawPath = buildPath(uri) ?: return
    val p = stripBasePath(rawPath)
    if (p.startsWith("/_gtmux/preview/enter/")) return
    currentPath = p
    subtitleView.text = p
  }

  private fun clearPreviewState() {
    runCatching {
      val cm = CookieManager.getInstance()
      cm.removeAllCookies(null)
      cm.flush()
    }
    runCatching {
      WebStorage.getInstance().deleteOrigin(request.baseURL)
    }
    runCatching {
      web?.clearCache(true)
      web?.clearHistory()
      web?.clearFormData()
    }
  }

  private fun sendRevokeRequest(id: String) {
    runCatching {
      val urlStr = "${request.sessionURL}?id=${URLEncoder.encode(id, "UTF-8")}"
      val conn = (URL(urlStr).openConnection() as HttpURLConnection).apply {
        requestMethod = "DELETE"
        connectTimeout = 5_000
        readTimeout = 5_000
        instanceFollowRedirects = false
        request.headers.forEach { (k, v) -> setRequestProperty(k, v) }
      }
      try {
        conn.responseCode
      } finally {
        conn.disconnect()
      }
    }
  }

  private fun sendRevokeAsync(id: String) {
    Thread { sendRevokeRequest(id) }.apply { isDaemon = true }.start()
  }

  private fun revokeSession() {
    val id = activeSessionID ?: return
    activeSessionID = null
    sendRevokeAsync(id)
  }

  override fun onDestroy() {
    revokeSession()
    clearPreviewState()
    web?.stopLoading()
    web?.destroy()
    web = null
    worker.shutdown()
    super.onDestroy()
  }
}

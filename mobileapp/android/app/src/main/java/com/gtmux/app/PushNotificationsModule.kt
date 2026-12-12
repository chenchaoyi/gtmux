package com.gtmux.app

import android.Manifest
import android.app.*
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.app.RemoteInput
import com.facebook.react.bridge.*
import com.facebook.react.modules.core.DeviceEventManagerModule
import com.facebook.react.modules.core.PermissionAwareActivity
import com.facebook.react.modules.core.PermissionListener
import com.google.android.gms.common.GoogleApiAvailabilityLight
import com.google.firebase.FirebaseApp
import com.google.firebase.messaging.FirebaseMessaging
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import org.json.JSONObject
import java.lang.ref.WeakReference
import java.util.UUID

class PushNotificationsModule(context: ReactApplicationContext) : ReactContextBaseJavaModule(context), ActivityEventListener {
  init { instance = WeakReference(this); context.addActivityEventListener(this) }
  override fun getName() = "PushNotifications"
  private fun ready() = BuildConfig.FIREBASE_CONFIGURED && GoogleApiAvailabilityLight.getInstance().isGooglePlayServicesAvailable(reactApplicationContext) == 0

  @ReactMethod fun configure(names: ReadableArray) {
    val owners = (0 until minOf(names.size(), 64)).mapNotNull { names.getString(it) }.filter { it.isNotBlank() && it.length <= 256 }.toSet()
    val preferences = reactApplicationContext.getSharedPreferences("push-owners", Context.MODE_PRIVATE)
    val previous = preferences.getStringSet("names", emptySet()) ?: emptySet()
    preferences.edit().putStringSet("names", owners).apply()
    val removed = previous - owners
    contextNotifications().activeNotifications
      .filter { notification -> removed.any { PushNotificationsPolicy.shouldCancelForRemovedOwner(notification.tag, it) } }
      .forEach { contextNotifications().cancel(it.tag, it.id) }
    if (owners.isEmpty()) contextNotifications().cancelAll()
  }

  @ReactMethod fun setActiveTarget(serverId: String, serverName: String, pane: String) {
    synchronized(activeLock) {
      activeServerId = serverId
      activeServerName = serverName
      activePane = pane
    }
  }

  @ReactMethod fun syncStatusNotification(
    waiting: Double,
    working: Double,
    idle: Double,
    errored: Double,
    bg: Double,
    running: Double,
    waitingTitle: String,
    waitingSession: String,
    server: String,
    serverId: String,
  ) {
    if (!NotificationManagerCompat.from(reactApplicationContext).areNotificationsEnabled()) return
    val w = waiting.toInt()
    val wk = working.toInt()
    val idl = idle.toInt()
    val err = errored.toInt()
    val b = bg.toInt()
    val run = running.toInt()
    val total = w + wk + idl + err + b + run
    val key = "status:${if (serverId.isNotBlank()) serverId else server}"
    val mgr = contextNotifications()
    if (total <= 0) {
      mgr.cancel(key, STATUS_NOTIF_ID)
      return
    }
    val zh = reactApplicationContext.resources.configuration.locales[0].language.startsWith("zh")
    if (Build.VERSION.SDK_INT >= 26) {
      mgr.createNotificationChannel(
        NotificationChannel(
          PushNotificationsPolicy.CHANNEL_STATUS,
          if (zh) "实时状态" else "Live status",
          NotificationManager.IMPORTANCE_LOW
        )
      )
    }
    val headline = when {
      w > 0 -> if (waitingSession.isNotBlank()) waitingSession else if (zh) "$w 个等待处理" else "$w waiting"
      err > 0 -> if (zh) "$err 个出错" else "$err errored"
      wk > 0 -> if (zh) "$wk 个在跑" else "$wk running"
      b > 0 -> if (zh) "$b 个后台任务" else "$b in background"
      run > 0 -> if (zh) "$run 个运行中" else "$run active"
      else -> if (zh) "全部空闲（$idl）" else "All quiet ($idl)"
    }
    val detail = if (w > 0 && waitingTitle.isNotBlank()) {
      waitingTitle
    } else {
      buildList {
        if (w > 0) add(if (zh) "$w 等待" else "$w waiting")
        if (err > 0) add(if (zh) "$err 出错" else "$err errored")
        if (wk > 0) add(if (zh) "$wk 在跑" else "$wk working")
        if (b > 0) add(if (zh) "$b 后台" else "$b bg")
        if (idl > 0) add(if (zh) "$idl 空闲" else "$idl idle")
      }.joinToString(" · ")
    }
    val intent = Intent(reactApplicationContext, MainActivity::class.java)
      .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP)
    val tap = PendingIntent.getActivity(
      reactApplicationContext, STATUS_NOTIF_ID, intent,
      PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
    )
    val accent = when {
      w > 0 -> PushNotificationsPolicy.accentColorForKind("waiting")
      err > 0 || b > 0 -> PushNotificationsPolicy.accentColorForKind("error")
      wk > 0 -> 0xFF06B6D4.toInt()
      else -> PushNotificationsPolicy.accentColorForKind("done")
    }
    val builder = NotificationCompat.Builder(reactApplicationContext, PushNotificationsPolicy.CHANNEL_STATUS)
      .setSmallIcon(R.drawable.ic_notification)
      .setColor(accent)
      .setSubText(server.ifBlank { "gtmux" })
      .setContentTitle(headline.take(256))
      .setContentText(detail.take(512))
      .setOngoing(true)
      .setOnlyAlertOnce(true)
      .setSilent(true)
      .setContentIntent(tap)
    try { mgr.notify(key, STATUS_NOTIF_ID, builder.build()) } catch (_: SecurityException) { }
  }

  @ReactMethod fun clearStatusNotification(server: String, serverId: String) {
    val mgr = contextNotifications()
    if (server.isBlank() && serverId.isBlank()) {
      mgr.activeNotifications.filter { it.id == STATUS_NOTIF_ID }.forEach { mgr.cancel(it.tag, it.id) }
      return
    }
    val key = "status:${if (serverId.isNotBlank()) serverId else server}"
    mgr.cancel(key, STATUS_NOTIF_ID)
  }

  private fun contextNotifications() = reactApplicationContext.getSystemService(NotificationManager::class.java)

  @ReactMethod fun status(promise: Promise) {
    val granted = NotificationManagerCompat.from(reactApplicationContext).areNotificationsEnabled()
    promise.resolve(Arguments.createMap().apply {
      putBoolean("configured", BuildConfig.FIREBASE_CONFIGURED); putBoolean("available", ready()); putBoolean("granted", granted)
      putString("reason", if (!BuildConfig.FIREBASE_CONFIGURED) "not-configured" else if (!ready()) "google-services-unavailable" else if (!granted) "permission-denied" else "ready")
    })
  }

  @ReactMethod fun cachedToken(promise: Promise) {
    val tok = reactApplicationContext.getSharedPreferences("push-owners", Context.MODE_PRIVATE).getString("last_token", null)
    promise.resolve(tok)
  }

  @ReactMethod fun token(askPermission: Boolean, promise: Promise) {
    if (!ready()) { promise.resolve(null); return }
    reactApplicationContext.runOnUiQueueThread {
      val activity = reactApplicationContext.currentActivity
      val getToken = {
        if (!NotificationManagerCompat.from(reactApplicationContext).areNotificationsEnabled()) promise.resolve(null)
        else try {
          if (FirebaseApp.getApps(reactApplicationContext).isEmpty()) FirebaseApp.initializeApp(reactApplicationContext)
          FirebaseMessaging.getInstance().isAutoInitEnabled = true
          FirebaseMessaging.getInstance().token.addOnSuccessListener { tok ->
            if (!tok.isNullOrBlank()) {
              reactApplicationContext.getSharedPreferences("push-owners", Context.MODE_PRIVATE).edit().putString("last_token", tok).apply()
            }
            promise.resolve(tok)
          }.addOnFailureListener { promise.reject("push_unavailable", "Could not register Android notifications") }
        } catch (_: Exception) { promise.resolve(null) }
      }
      if (Build.VERSION.SDK_INT >= 33 && reactApplicationContext.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
        if (!askPermission || activity !is PermissionAwareActivity) { promise.resolve(null); return@runOnUiQueueThread }
        activity.requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 8416, PermissionListener { code, _, result ->
          if (code != 8416) false else { if (result.firstOrNull() == PackageManager.PERMISSION_GRANTED) getToken() else promise.resolve(null); true }
        })
      } else getToken()
    }
  }

  @ReactMethod fun initial(promise: Promise) { promise.resolve(consume(reactApplicationContext.currentActivity?.intent)) }
  @ReactMethod fun badge(n: Double) = Unit // Android launchers derive badge dots from active notifications.
  @ReactMethod fun addListener(name: String) = Unit
  @ReactMethod fun removeListeners(count: Double) = Unit
  override fun onActivityResult(activity: Activity, requestCode: Int, resultCode: Int, data: Intent?) = Unit
  override fun onNewIntent(intent: Intent) {
    consume(intent)?.let { map ->
      if (map.hasKey("replyText")) emit("onPushReply", map)
      else emit("onPushTap", map)
    }
  }

  private fun consume(intent: Intent?): WritableMap? {
    val nonce = intent?.getStringExtra("gtmux_notification_tap") ?: return null
    val replyText = RemoteInput.getResultsFromIntent(intent)?.getCharSequence(KEY_REPLY_TEXT)?.toString()?.trim()
    intent.removeExtra("gtmux_notification_tap")
    val prefs = reactApplicationContext.getSharedPreferences("notification-taps", Context.MODE_PRIVATE)
    val raw = prefs.getString(nonce, null) ?: return null
    prefs.edit().remove(nonce).apply()
    return runCatching {
      val json = JSONObject(raw)
      require(PushNotificationsPolicy.isTapNonceFresh(json.getLong("at"), System.currentTimeMillis()))
      val owners = reactApplicationContext.getSharedPreferences("push-owners", Context.MODE_PRIVATE).getStringSet("names", emptySet()) ?: emptySet()
      val server = json.optString("server", "")
      val serverId = json.optString("serverId", "")
      require(server in owners || (serverId.isNotBlank() && serverId in owners))
      val tag = json.optString("tag", "")
      if (tag.isNotBlank()) contextNotifications().cancel(tag, 1)
      Arguments.createMap().apply {
        putString("pane", json.optString("pane", ""))
        putString("server", server)
        if (serverId.isNotBlank()) putString("serverId", serverId)
        val sid = json.optString("sessionId", "")
        if (sid.isNotBlank()) putString("sessionId", sid)
        val hid = json.optString("homeId", "")
        if (hid.isNotBlank()) putString("homeId", hid)
        val pid = json.optString("promptId", "")
        if (pid.isNotBlank()) putString("promptId", pid)
        val kind = json.optString("kind", "")
        if (kind.isNotBlank()) putString("kind", kind)
        if (!replyText.isNullOrBlank()) putString("replyText", replyText)
      }
    }.getOrNull()
  }

  private fun emit(name: String, value: WritableMap) {
    if (reactApplicationContext.hasActiveReactInstance()) reactApplicationContext.getJSModule(DeviceEventManagerModule.RCTDeviceEventEmitter::class.java).emit(name, value)
  }

  override fun invalidate() { reactApplicationContext.removeActivityEventListener(this); super.invalidate() }

  companion object {
    const val KEY_REPLY_TEXT = "gtmux_reply_text"
    private const val STATUS_NOTIF_ID = 4201
    private val activeLock = Any()
    private var activeServerId = ""
    private var activeServerName = ""
    private var activePane = ""
    private var instance = WeakReference<PushNotificationsModule>(null)

    fun newToken(context: Context, token: String) {
      context.getSharedPreferences("push-owners", Context.MODE_PRIVATE).edit().putString("last_token", token).apply()
      instance.get()?.emit("onPushToken", Arguments.createMap().apply { putString("token", token) })
    }

    fun isViewingTarget(serverId: String, serverName: String, target: String): Boolean {
      synchronized(activeLock) {
        if (activePane.isBlank() || target != activePane) return false
        if (activeServerId.isNotBlank() && serverId.isNotBlank()) return activeServerId == serverId
        if (activeServerName.isNotBlank() && serverName.isNotBlank()) return activeServerName == serverName
        return false
      }
    }
  }
}

class GtmuxMessagingService : FirebaseMessagingService() {
  override fun onNewToken(token: String) {
    if (BuildConfig.FIREBASE_CONFIGURED) PushNotificationsModule.newToken(this, token)
  }

  override fun onMessageReceived(message: RemoteMessage) {
    if (BuildConfig.FIREBASE_CONFIGURED) show(this, message.data)
  }

  companion object {
    fun show(context: Context, data: Map<String, String>) {
      val pane = data["pane"] ?: ""
      val sessionId = data["sessionId"] ?: ""
      val homeId = data["homeId"] ?: ""
      val server = data["server"] ?: return
      val serverId = data["serverId"] ?: ""
      if (server.isBlank() || server.length > 256) return
      val owners = context.getSharedPreferences("push-owners", Context.MODE_PRIVATE).getStringSet("names", emptySet()) ?: emptySet()
      if (server !in owners && (serverId.isBlank() || serverId !in owners)) return

      val manager = context.getSystemService(NotificationManager::class.java)
      if (data["silent"] == "true") {
        val dismiss = data["dismissPane"]?.takeIf { it.isNotBlank() } ?: pane
        if (dismiss.isNotBlank()) {
          manager.cancel(PushNotificationsPolicy.notificationTag(server, "waiting", dismiss), 1)
          manager.cancel("$server/$dismiss", 1) // legacy tag cleanup
        } else if (data["badge"] == "0") {
          manager.activeNotifications
            .filter { PushNotificationsPolicy.shouldCancelOnZeroBadge(it.tag, server) }
            .forEach { manager.cancel(it.tag, it.id) }
        }
        return
      }

      val kind = data["kind"] ?: return
      if (!PushNotificationsPolicy.isAcceptedPayload(pane, sessionId, kind)) return
      if (!NotificationManagerCompat.from(context).areNotificationsEnabled()) return

      val target = PushNotificationsPolicy.targetKey(pane, sessionId, kind)
      if (PushNotificationsModule.isViewingTarget(serverId, server, target)) return

      val channel = PushNotificationsPolicy.channelForKind(kind)
      val zh = context.resources.configuration.locales[0].language.startsWith("zh")
      if (Build.VERSION.SDK_INT >= 26) {
        val (chName, importance) = when (channel) {
          PushNotificationsPolicy.CHANNEL_WAITING ->
            (if (zh) "需要你处理 / 异常" else "Needs attention & errors") to NotificationManager.IMPORTANCE_HIGH
          PushNotificationsPolicy.CHANNEL_HQ ->
            (if (zh) "HQ 主动动态" else "HQ highlights") to NotificationManager.IMPORTANCE_DEFAULT
          else ->
            (if (zh) "任务完成" else "Completed turns") to NotificationManager.IMPORTANCE_LOW
        }
        manager.createNotificationChannel(NotificationChannel(channel, chName, importance))
      }

      val tag = PushNotificationsPolicy.notificationTag(server, kind, target)
      val prefs = context.getSharedPreferences("notification-taps", Context.MODE_PRIVATE)
      val now = System.currentTimeMillis()
      val editor = prefs.edit()
      val existing = prefs.all.mapNotNull { (k, v) -> (v as? String)?.let { k to it } }.toMap()
      PushNotificationsPolicy.evictOldestTapNonces(existing, 63).forEach { editor.remove(it) }
      val nonce = UUID.randomUUID().toString()
      val tapPayload = JSONObject()
        .put("pane", pane)
        .put("kind", kind)
        .put("server", server)
        .put("serverId", serverId)
        .put("sessionId", sessionId)
        .put("homeId", homeId)
        .put("promptId", data["promptId"] ?: "")
        .put("tag", tag)
        .put("at", now)
        .toString()
      editor.putString(nonce, tapPayload).apply()

      val intent = Intent(context, MainActivity::class.java)
        .setAction("gtmux.notification.$nonce")
        .putExtra("gtmux_notification_tap", nonce)
        .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP)
      val tap = PendingIntent.getActivity(
        context, 0, intent,
        PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
      )

      val builder = NotificationCompat.Builder(context, channel)
        .setSmallIcon(R.drawable.ic_notification)
        .setColor(PushNotificationsPolicy.accentColorForKind(kind))
        .setGroup("gtmux:${serverId.ifBlank { server }}")
        .setContentTitle((data["title"] ?: "gtmux").take(256))
        .setContentText((data["body"] ?: "").take(2048))
        .setSubText(server)
        .setStyle(NotificationCompat.BigTextStyle().bigText((data["body"] ?: "").take(2048)))
        .setContentIntent(tap)
        .setAutoCancel(true)
        .setOnlyAlertOnce(PushNotificationsPolicy.shouldOnlyAlertOnce(kind))
        .setNumber(data["badge"]?.toIntOrNull()?.coerceIn(0, 9999) ?: 0)
        .addAction(0, if (zh) "查看" else "Open", tap)

      // Inline RemoteInput reply on tmux waiting prompts (needs MUTABLE PendingIntent on API 31+).
      if (kind == "waiting" && pane.matches(Regex("%[0-9]+"))) {
        val remoteInput = RemoteInput.Builder(PushNotificationsModule.KEY_REPLY_TEXT)
          .setLabel(if (zh) "输入回复内容…" else "Type a reply…")
          .build()
        val replyFlags = if (Build.VERSION.SDK_INT >= 31) {
          PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_MUTABLE
        } else {
          PendingIntent.FLAG_UPDATE_CURRENT
        }
        val replyIntent = Intent(context, MainActivity::class.java)
          .setAction("gtmux.reply.$nonce")
          .putExtra("gtmux_notification_tap", nonce)
          .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP)
        val replyPending = PendingIntent.getActivity(context, 1, replyIntent, replyFlags)
        val replyAction = NotificationCompat.Action.Builder(0, if (zh) "回复" else "Reply", replyPending)
          .addRemoteInput(remoteInput)
          .setAllowGeneratedReplies(false)
          .build()
        builder.addAction(replyAction)
      }

      try { manager.notify(tag, 1, builder.build()) } catch (_: SecurityException) { }
    }
  }
}

package com.gtmux.app

object PushNotificationsPolicy {
  const val CHANNEL_WAITING = "gtmux-waiting"
  const val CHANNEL_DONE = "gtmux-done"
  const val CHANNEL_STATUS = "gtmux-status"

  private val PANE_RE = Regex("%[0-9]+")
  private val AT_RE = Regex("\"at\"\\s*:\\s*(\\d+)")
  private val ALLOWED_KINDS = setOf("waiting", "done", "error")

  fun channelForKind(kind: String): String =
    if (kind == "done") CHANNEL_DONE else CHANNEL_WAITING

  fun shouldOnlyAlertOnce(kind: String): Boolean = kind == "done"

  fun accentColorForKind(kind: String): Int = when (kind) {
    "waiting" -> 0xFFEF4444.toInt()
    "error" -> 0xFFF59E0B.toInt()
    else -> 0xFF22C55E.toInt()
  }

  fun isAcceptedPayload(pane: String, sessionId: String, kind: String): Boolean {
    if (kind !in ALLOWED_KINDS) return false
    return PANE_RE.matches(pane) || pane == "gtmux-test" || sessionId.isNotBlank()
  }

  fun targetKey(pane: String, sessionId: String): String =
    if (pane.isNotBlank()) pane else sessionId

  fun notificationTag(server: String, kind: String, target: String): String =
    "$server/$kind/$target"

  // Silent badge=0 cancels ONLY waiting notifications for that server so a
  // simultaneous `done` or `error` alert (or ongoing status card) is never wiped.
  fun shouldCancelOnZeroBadge(tag: String?, server: String): Boolean {
    if (tag.isNullOrBlank() || server.isBlank()) return false
    return tag.startsWith("$server/waiting/")
  }

  fun evictOldestTapNonces(entries: Map<String, String>, maxKeep: Int = 63): List<String> {
    if (entries.size <= maxKeep) return emptyList()
    val sorted = entries.entries.sortedBy { (_, raw) ->
      AT_RE.find(raw)?.groupValues?.getOrNull(1)?.toLongOrNull() ?: 0L
    }
    return sorted.take(entries.size - maxKeep).map { it.key }
  }
}

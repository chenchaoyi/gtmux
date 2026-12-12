package com.gtmux.app

object PushNotificationsPolicy {
  const val CHANNEL_WAITING = "gtmux-waiting"
  const val CHANNEL_DONE = "gtmux-done"
  const val CHANNEL_HQ = "gtmux-hq"
  const val CHANNEL_STATUS = "gtmux-status"
  const val TAP_NONCE_MAX_AGE_MS = 24 * 60 * 60 * 1000L
  const val TAP_NONCE_MAX_FUTURE_SKEW_MS = 5 * 60 * 1000L

  private val PANE_RE = Regex("%[0-9]+")
  private val AT_RE = Regex("\"at\"\\s*:\\s*(\\d+)")
  private val ALLOWED_KINDS = setOf("waiting", "done", "error", "hq-highlight")

  fun channelForKind(kind: String): String = when (kind) {
    "done" -> CHANNEL_DONE
    "hq-highlight" -> CHANNEL_HQ
    else -> CHANNEL_WAITING
  }

  fun shouldOnlyAlertOnce(kind: String): Boolean = kind == "done"

  fun accentColorForKind(kind: String): Int = when (kind) {
    "waiting" -> 0xFFEF4444.toInt()
    "error" -> 0xFFF59E0B.toInt()
    "hq-highlight" -> 0xFF06B6D4.toInt()
    else -> 0xFF22C55E.toInt()
  }

  fun isAcceptedPayload(pane: String, sessionId: String, kind: String): Boolean {
    if (kind !in ALLOWED_KINDS) return false
    return PANE_RE.matches(pane) ||
      pane == "gtmux-test" ||
      pane.startsWith("hq:") ||
      (kind == "hq-highlight" && pane.isBlank()) ||
      sessionId.isNotBlank()
  }

  fun targetKey(pane: String, sessionId: String, kind: String = ""): String = when {
    pane.isNotBlank() -> pane
    sessionId.isNotBlank() -> sessionId
    kind == "hq-highlight" -> "hq:overview"
    else -> ""
  }

  fun notificationTag(server: String, kind: String, target: String): String =
    "$server/$kind/$target"

  // Silent badge=0 cancels ONLY waiting notifications for that server so a
  // simultaneous `done` or `error` alert (or ongoing status card) is never wiped.
  fun shouldCancelOnZeroBadge(tag: String?, server: String): Boolean {
    if (tag.isNullOrBlank() || server.isBlank()) return false
    return tag.startsWith("$server/waiting/")
  }

  fun isTapNonceFresh(createdAtMs: Long, nowMs: Long): Boolean {
    if (createdAtMs <= 0L) return false
    val ageMs = nowMs - createdAtMs
    return ageMs in -TAP_NONCE_MAX_FUTURE_SKEW_MS..TAP_NONCE_MAX_AGE_MS
  }

  fun shouldCancelForRemovedOwner(tag: String?, owner: String): Boolean {
    if (tag.isNullOrBlank() || owner.isBlank()) return false
    return tag.startsWith("$owner/") || tag == "status:$owner"
  }

  fun evictOldestTapNonces(entries: Map<String, String>, maxKeep: Int = 63): List<String> {
    if (entries.size <= maxKeep) return emptyList()
    val sorted = entries.entries.sortedBy { (_, raw) ->
      AT_RE.find(raw)?.groupValues?.getOrNull(1)?.toLongOrNull() ?: 0L
    }
    return sorted.take(entries.size - maxKeep).map { it.key }
  }
}

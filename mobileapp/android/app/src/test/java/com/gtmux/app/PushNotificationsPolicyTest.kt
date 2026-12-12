package com.gtmux.app

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PushNotificationsPolicyTest {
  @Test
  fun channelAndAlertPolicySplitWaitingErrorFromDone() {
    assertEquals(PushNotificationsPolicy.CHANNEL_WAITING, PushNotificationsPolicy.channelForKind("waiting"))
    assertEquals(PushNotificationsPolicy.CHANNEL_WAITING, PushNotificationsPolicy.channelForKind("error"))
    assertEquals(PushNotificationsPolicy.CHANNEL_DONE, PushNotificationsPolicy.channelForKind("done"))

    assertFalse(PushNotificationsPolicy.shouldOnlyAlertOnce("waiting"))
    assertFalse(PushNotificationsPolicy.shouldOnlyAlertOnce("error"))
    assertTrue(PushNotificationsPolicy.shouldOnlyAlertOnce("done"))
  }

  @Test
  fun zeroBadgeCancelsOnlyWaitingNotifications() {
    val waitingTag = PushNotificationsPolicy.notificationTag("Studio", "waiting", "%7")
    val doneTag = PushNotificationsPolicy.notificationTag("Studio", "done", "%7")
    val errorTag = PushNotificationsPolicy.notificationTag("Studio", "error", "%7")
    val otherHostTag = PushNotificationsPolicy.notificationTag("Other", "waiting", "%7")

    assertTrue(PushNotificationsPolicy.shouldCancelOnZeroBadge(waitingTag, "Studio"))
    assertFalse(PushNotificationsPolicy.shouldCancelOnZeroBadge(doneTag, "Studio"))
    assertFalse(PushNotificationsPolicy.shouldCancelOnZeroBadge(errorTag, "Studio"))
    assertFalse(PushNotificationsPolicy.shouldCancelOnZeroBadge(otherHostTag, "Studio"))
  }

  @Test
  fun payloadAcceptanceIncludesErrorAndNativeSessions() {
    assertTrue(PushNotificationsPolicy.isAcceptedPayload("%12", "", "waiting"))
    assertTrue(PushNotificationsPolicy.isAcceptedPayload("%12", "", "error"))
    assertTrue(PushNotificationsPolicy.isAcceptedPayload("%12", "", "done"))
    assertTrue(PushNotificationsPolicy.isAcceptedPayload("", "native-sess-1", "waiting"))
    assertTrue(PushNotificationsPolicy.isAcceptedPayload("", "native-sess-1", "error"))
    assertFalse(PushNotificationsPolicy.isAcceptedPayload("", "", "waiting"))
    assertFalse(PushNotificationsPolicy.isAcceptedPayload("%12", "", "unknown"))
  }

  @Test
  fun tapNonceEvictionDropsOldestTimestampFirst() {
    val entries = mapOf(
      "z-newest" to """{"at":3000}""",
      "a-oldest" to """{"at":1000}""",
      "m-middle" to """{"at":2000}""",
    )
    val evicted = PushNotificationsPolicy.evictOldestTapNonces(entries, maxKeep = 2)
    assertEquals(listOf("a-oldest"), evicted)
  }

  @Test
  fun hqHighlightPayloadsRouteToHqChannelWithOverviewFallback() {
    assertEquals(PushNotificationsPolicy.CHANNEL_HQ, PushNotificationsPolicy.channelForKind("hq-highlight"))
    assertFalse(PushNotificationsPolicy.shouldOnlyAlertOnce("hq-highlight"))
    assertEquals(0xFF06B6D4.toInt(), PushNotificationsPolicy.accentColorForKind("hq-highlight"))

    assertTrue(PushNotificationsPolicy.isAcceptedPayload("hq:overview", "", "hq-highlight"))
    assertTrue(PushNotificationsPolicy.isAcceptedPayload("hq:matter:m-42", "", "hq-highlight"))
    assertTrue(PushNotificationsPolicy.isAcceptedPayload("hq:proposal:p-1", "", "hq-highlight"))
    assertTrue(PushNotificationsPolicy.isAcceptedPayload("", "", "hq-highlight"))
    assertTrue(PushNotificationsPolicy.isAcceptedPayload("%9", "", "hq-highlight"))
    assertTrue(PushNotificationsPolicy.isAcceptedPayload("", "native-sess-9", "hq-highlight"))
    assertFalse(PushNotificationsPolicy.isAcceptedPayload("invalid-pane", "", "hq-highlight"))

    assertEquals("hq:overview", PushNotificationsPolicy.targetKey("", "", "hq-highlight"))
    assertEquals("hq:matter:m-42", PushNotificationsPolicy.targetKey("hq:matter:m-42", "", "hq-highlight"))
    assertEquals("native-sess-9", PushNotificationsPolicy.targetKey("", "native-sess-9", "hq-highlight"))

    val hqTag = PushNotificationsPolicy.notificationTag("Studio", "hq-highlight", "hq:overview")
    assertFalse(PushNotificationsPolicy.shouldCancelOnZeroBadge(hqTag, "Studio"))
  }

  @Test
  fun tapNonceFreshnessAllows24HoursAndSmallNegativeClockSkew() {
    val now = 1_700_000_000_000L
    val minute = 60 * 1000L
    val hour = 60 * minute

    assertTrue(PushNotificationsPolicy.isTapNonceFresh(now, now))
    assertTrue(PushNotificationsPolicy.isTapNonceFresh(now - 15 * minute, now))
    assertTrue(PushNotificationsPolicy.isTapNonceFresh(now - 2 * hour, now))
    assertTrue(PushNotificationsPolicy.isTapNonceFresh(now - 24 * hour, now))
    assertTrue(PushNotificationsPolicy.isTapNonceFresh(now + 5 * minute, now))

    assertFalse(PushNotificationsPolicy.isTapNonceFresh(now - 24 * hour - 1L, now))
    assertFalse(PushNotificationsPolicy.isTapNonceFresh(now + 5 * minute + 1L, now))
    assertFalse(PushNotificationsPolicy.isTapNonceFresh(0L, now))
    assertFalse(PushNotificationsPolicy.isTapNonceFresh(-100L, now))
  }

  @Test
  fun removedOwnerCancelsBothAlertAndStatusNotifications() {
    assertTrue(PushNotificationsPolicy.shouldCancelForRemovedOwner("Studio/waiting/%7", "Studio"))
    assertTrue(PushNotificationsPolicy.shouldCancelForRemovedOwner("status:Studio", "Studio"))
    assertTrue(PushNotificationsPolicy.shouldCancelForRemovedOwner("status:srv-123", "srv-123"))

    assertFalse(PushNotificationsPolicy.shouldCancelForRemovedOwner("Studio2/waiting/%7", "Studio"))
    assertFalse(PushNotificationsPolicy.shouldCancelForRemovedOwner("status:Studio2", "Studio"))
    assertFalse(PushNotificationsPolicy.shouldCancelForRemovedOwner("Other/waiting/%7", "Studio"))
    assertFalse(PushNotificationsPolicy.shouldCancelForRemovedOwner(null, "Studio"))
    assertFalse(PushNotificationsPolicy.shouldCancelForRemovedOwner("status:Studio", ""))
  }
}

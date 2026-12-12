package com.gtmux.app

import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class WebPreviewPolicyTest {
  @Test
  fun filterHeadersEnforcesAllowlistAndRejectsCrLfInjection() {
    val filtered = WebPreviewPolicy.filterHeaders(
      mapOf(
        "Authorization" to "Bearer secret-token",
        "X-Gtmux-Client" to "android/1.0",
        "Cookie" to "session=evil",
        "X-Forwarded-For" to "127.0.0.1",
        "authorization" to "Bearer updated",
      ),
    )
    assertEquals(setOf("Authorization", "X-Gtmux-Client", "authorization"), filtered.keys)
    assertEquals("android/1.0", filtered["X-Gtmux-Client"])

    assertThrows(IllegalArgumentException::class.java) {
      WebPreviewPolicy.filterHeaders(mapOf("Authorization" to "Bearer abc\r\nX-Injected: 1"))
    }
    assertThrows(IllegalArgumentException::class.java) {
      WebPreviewPolicy.filterHeaders(mapOf("X-Gtmux-Client" to "bad\nvalue"))
    }
    assertThrows(IllegalArgumentException::class.java) {
      WebPreviewPolicy.filterHeaders(mapOf("Authorization\r" to "Bearer abc"))
    }
    assertThrows(IllegalArgumentException::class.java) {
      WebPreviewPolicy.filterHeaders(mapOf("X-Gtmux-Client" to "\r\n"))
    }
  }

  @Test
  fun parseTargetPortValidatesExplicitHttpPortRange() {
    assertEquals(3000, WebPreviewPolicy.parseTargetPort("http://127.0.0.1:3000/"))
    assertEquals(5173, WebPreviewPolicy.parseTargetPort("http://[::1]:5173/app"))
    assertEquals(1, WebPreviewPolicy.parseTargetPort("http://localhost:1"))
    assertEquals(65535, WebPreviewPolicy.parseTargetPort("http://localhost:65535/test"))

    for (invalid in listOf(
      "http://127.0.0.1/",
      "http://127.0.0.1:0/",
      "http://127.0.0.1:65536/",
      "https://127.0.0.1:3000/",
    )) {
      assertThrows(invalid, IllegalArgumentException::class.java) {
        WebPreviewPolicy.parseTargetPort(invalid)
      }
    }
  }

  @Test
  fun canonicalHostPortStaysSeparateFromDisplayTitle() {
    assertEquals("127.0.0.1:4321", WebPreviewPolicy.formatHostPort("127.0.0.1", 4321))
    assertEquals("[::1]:5173", WebPreviewPolicy.formatHostPort("::1", 5173))
    assertEquals("[::1]:5173", WebPreviewPolicy.formatHostPort("[::1]", 5173))
    assertEquals("127.0.0.1:8080", WebPreviewPolicy.formatHostPort(null, 8080))

    assertEquals("My Dev App", WebPreviewPolicy.resolveDisplayTitle("  My Dev App  ", "127.0.0.1:4321"))
    assertEquals("127.0.0.1:4321", WebPreviewPolicy.resolveDisplayTitle("   ", "127.0.0.1:4321"))
    assertEquals("127.0.0.1:4321", WebPreviewPolicy.resolveDisplayTitle(null, "127.0.0.1:4321"))
  }
}

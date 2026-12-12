package com.gtmux.app

import java.net.URI
import java.net.URISyntaxException

object WebPreviewPolicy {
  private val ALLOWED_HEADERS = setOf("authorization", "x-gtmux-client")

  fun filterHeaders(raw: Map<String, String>): Map<String, String> {
    val filtered = LinkedHashMap<String, String>()
    for ((rawKey, rawVal) in raw) {
      require('\r' !in rawKey && '\n' !in rawKey && '\r' !in rawVal && '\n' !in rawVal) {
        "Header contains CR/LF"
      }
      val key = rawKey.trim()
      if (key.isEmpty() || rawVal.isBlank()) continue
      if (key.lowercase() in ALLOWED_HEADERS) {
        filtered[key] = rawVal
      }
    }
    return filtered
  }

  fun parseTargetPort(url: String): Int {
    val uri = try {
      URI(url)
    } catch (error: URISyntaxException) {
      throw IllegalArgumentException("Invalid target URL", error)
    }
    require(uri.scheme?.equals("http", ignoreCase = true) == true) { "Target URL must use http" }
    val port = uri.port
    require(port in 1..65535) { "Target port must be in 1..65535" }
    return port
  }

  fun formatHostPort(host: String?, port: Int): String {
    require(port in 1..65535) { "Target port must be in 1..65535" }
    val rawHost = host?.takeIf { it.isNotBlank() } ?: "127.0.0.1"
    val formattedHost = if (rawHost.contains(":") && !rawHost.startsWith("[")) "[$rawHost]" else rawHost
    return "$formattedHost:$port"
  }

  fun resolveDisplayTitle(title: String?, canonicalHostPort: String): String =
    title?.trim().orEmpty().ifBlank { canonicalHostPort }
}

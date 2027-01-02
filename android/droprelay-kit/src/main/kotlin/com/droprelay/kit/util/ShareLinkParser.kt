package com.droprelay.kit.util

import com.droprelay.kit.crypto.DropRelayE2ee
import java.net.URI

sealed interface ParsedDropTarget {
    data class RelayCode(
        val code: String,
        val e2eeKey: String = "",
        val serverOrigin: String = "",
    ) : ParsedDropTarget

    data class P2pPeer(
        val peerId: String,
        val serverOrigin: String = "",
    ) : ParsedDropTarget
}

object ShareLinkParser {
    private val PIN_REGEX = Regex("^(?:\\d{4}|\\d{6}|[A-Za-z0-9]{6})$")
    private val SIX_DIGIT_REGEX = Regex("^\\d{6}$")

    fun normalizeServerOrigin(raw: String): String {
        var s = raw.trim()
        if (s.isEmpty()) return ""
        if (!s.startsWith("http://", ignoreCase = true) && !s.startsWith("https://", ignoreCase = true)) {
            s = "http://$s"
        }
        return try {
            val u = URI(s)
            val scheme = u.scheme?.lowercase() ?: return ""
            if (scheme != "http" && scheme != "https") return ""
            val host = u.host ?: return ""
            val portPart = if (u.port > 0 && !((scheme == "http" && u.port == 80) || (scheme == "https" && u.port == 443))) {
                ":${u.port}"
            } else {
                ""
            }
            "$scheme://$host$portPart"
        } catch (_: Exception) {
            s.trimEnd('/')
        }
    }

    fun isValidPinCode(raw: String): Boolean = PIN_REGEX.matches(raw.trim())

    /**
     * Parses raw PIN codes (`1234`, `829401`, `A9K2M4`), HTTP/HTTPS DropRelay share links
     * (`/pan?code=1234#key=...`, `/p2p?connect=654321`), or `droprelay://` custom deep links.
     */
    fun parse(rawInput: String): ParsedDropTarget? {
        val raw = rawInput.trim()
        if (raw.isEmpty()) return null

        // Direct PIN input without URL
        if (!raw.contains("://") && !raw.contains('/') && !raw.contains('?') && !raw.contains('#')) {
            val clean = raw.replace(" ", "").replace("-", "")
            if (PIN_REGEX.matches(clean)) {
                return ParsedDropTarget.RelayCode(code = clean.uppercase())
            }
            return null
        }

        // Code#key shorthand such as "4829#key=..."
        if (!raw.contains("://") && !raw.contains('/') && !raw.contains('?') && raw.contains('#')) {
            val beforeHash = raw.substringBefore('#').trim()
            if (PIN_REGEX.matches(beforeHash)) {
                val keyStr = DropRelayE2ee.extractKeyStringFromHash(raw)
                return ParsedDropTarget.RelayCode(code = beforeHash.uppercase(), e2eeKey = keyStr)
            }
        }

        val e2eeKey = DropRelayE2ee.extractKeyStringFromHash(raw)
        val withoutFragment = raw.substringBefore('#')
        val uri = try {
            URI(withoutFragment)
        } catch (_: Exception) {
            return null
        }

        val scheme = uri.scheme?.lowercase().orEmpty()
        val serverOrigin = if (scheme == "http" || scheme == "https") {
            normalizeServerOrigin("${uri.scheme}://${uri.authority ?: ""}")
        } else {
            queryParam(uri.rawQuery, "server")?.let(::normalizeServerOrigin).orEmpty()
        }

        val connectPeer = queryParam(uri.rawQuery, "connect")
            ?: queryParam(uri.rawQuery, "pair")
            ?: hashParam(raw, "connect")
            ?: hashParam(raw, "pair")

        if (!connectPeer.isNullOrBlank() && SIX_DIGIT_REGEX.matches(connectPeer.trim())) {
            return ParsedDropTarget.P2pPeer(peerId = connectPeer.trim(), serverOrigin = serverOrigin)
        }

        val codeParam = queryParam(uri.rawQuery, "code")
            ?: queryParam(uri.rawQuery, "pin")
            ?: extractCodeFromPath(uri.path.orEmpty())

        if (!codeParam.isNullOrBlank() && PIN_REGEX.matches(codeParam.trim())) {
            return ParsedDropTarget.RelayCode(
                code = codeParam.trim().uppercase(),
                e2eeKey = e2eeKey,
                serverOrigin = serverOrigin,
            )
        }

        return null
    }

    private fun extractCodeFromPath(path: String): String? {
        val segments = path.split('/').filter { it.isNotBlank() }
        if (segments.size >= 2 && segments[0].lowercase() in setOf("s", "d", "z", "pan", "img", "txt")) {
            val candidate = segments[1]
            if (PIN_REGEX.matches(candidate)) return candidate
        }
        return null
    }

    private fun queryParam(rawQuery: String?, name: String): String? {
        if (rawQuery.isNullOrBlank()) return null
        for (part in rawQuery.split('&')) {
            val eq = part.indexOf('=')
            if (eq > 0) {
                val k = part.substring(0, eq)
                if (k.equals(name, ignoreCase = true)) {
                    return java.net.URLDecoder.decode(part.substring(eq + 1), "UTF-8")
                }
            }
        }
        return null
    }

    private fun hashParam(fullUrl: String, name: String): String? {
        val idx = fullUrl.indexOf('#')
        if (idx < 0) return null
        val frag = fullUrl.substring(idx + 1).trimStart('/', '?', '&')
        return queryParam(frag, name)
    }
}

package com.droprelay.app

import com.droprelay.app.ui.i18n.DropRelayI18n
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Locale

class DropRelayI18nTest {

    @Test
    fun `language menu exposes strictly 8 concrete languages without AUTO row`() {
        val codes = DropRelayI18n.SUPPORTED_LANGUAGES.map { it.code }
        assertEquals(listOf("zh-CN", "en", "ja", "ko", "zh-TW", "es", "fr", "de"), codes)
        assertFalse(codes.any { it.equals("auto", ignoreCase = true) })
    }

    @Test
    fun `silent system locale detection maps to expected language`() {
        assertEquals("zh-CN", DropRelayI18n.resolveActiveLanguage("", Locale.SIMPLIFIED_CHINESE))
        assertEquals("zh-TW", DropRelayI18n.resolveActiveLanguage("", Locale.TRADITIONAL_CHINESE))
        assertEquals("ja", DropRelayI18n.resolveActiveLanguage("", Locale.JAPAN))
        assertEquals("ko", DropRelayI18n.resolveActiveLanguage("", Locale.KOREA))
        assertEquals("de", DropRelayI18n.resolveActiveLanguage("", Locale.GERMANY))
        assertEquals("fr", DropRelayI18n.resolveActiveLanguage("", Locale.FRANCE))
        assertEquals("en", DropRelayI18n.resolveActiveLanguage("", Locale.US))
        assertEquals("ja", DropRelayI18n.resolveActiveLanguage("ja", Locale.SIMPLIFIED_CHINESE))
    }

    @Test
    fun `core UI labels translate to non-blank strings across all 8 languages`() {
        for (lang in DropRelayI18n.SUPPORTED_LANGUAGES) {
            val relay = DropRelayI18n.tr(lang.code, "快传")
            val extract = DropRelayI18n.tr(lang.code, "取件")
            val quota = DropRelayI18n.tr(lang.code, "当前 IP 配额")
            assertTrue(relay.isNotBlank())
            assertTrue(extract.isNotBlank())
            assertTrue(quota.isNotBlank())
        }
    }
}

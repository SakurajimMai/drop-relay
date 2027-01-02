package com.droprelay.app.data

import android.content.Context
import android.content.SharedPreferences
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import com.droprelay.app.BuildConfig
import com.droprelay.kit.model.ServerProfile
import com.droprelay.kit.model.TransferHistoryEntry
import com.droprelay.kit.p2p.P2pProtocol
import com.droprelay.kit.util.ShareLinkParser
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import java.security.KeyStore
import java.util.UUID
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

enum class AppThemeMode(val storageKey: String) {
    LIGHT("light"),
    DARK("dark"),
    SYSTEM("system");

    companion object {
        fun fromKey(raw: String?): AppThemeMode =
            entries.firstOrNull { it.storageKey.equals(raw, ignoreCase = true) } ?: LIGHT
    }
}

class AppPreferences(context: Context) {
    private val prefs: SharedPreferences =
        context.applicationContext.getSharedPreferences("droprelay_prefs_v1", Context.MODE_PRIVATE)

    private val json = Json {
        ignoreUnknownKeys = true
        encodeDefaults = true
        explicitNulls = false
    }

    private val _themeMode = MutableStateFlow(AppThemeMode.fromKey(prefs.getString(KEY_THEME, "light")))
    val themeMode: StateFlow<AppThemeMode> = _themeMode.asStateFlow()

    // Empty string means silently follow device locale (menu highlights active concrete language without showing an AUTO row)
    private val _manualLanguage = MutableStateFlow(prefs.getString(KEY_MANUAL_LANG, "").orEmpty())
    val manualLanguage: StateFlow<String> = _manualLanguage.asStateFlow()

    private val _servers = MutableStateFlow(loadServersInternal())
    val servers: StateFlow<List<ServerProfile>> = _servers.asStateFlow()

    private val _activeServerId = MutableStateFlow(loadActiveServerIdInternal(_servers.value))
    val activeServerId: StateFlow<String> = _activeServerId.asStateFlow()

    private val _history = MutableStateFlow(loadHistoryInternal())
    val history: StateFlow<List<TransferHistoryEntry>> = _history.asStateFlow()

    private val _p2pNickname = MutableStateFlow(loadOrInitNickname())
    val p2pNickname: StateFlow<String> = _p2pNickname.asStateFlow()

    private val _p2pConfirmReceive = MutableStateFlow(prefs.getBoolean(KEY_P2P_CONFIRM, true))
    val p2pConfirmReceive: StateFlow<Boolean> = _p2pConfirmReceive.asStateFlow()

    private val _p2pAutoDiscover = MutableStateFlow(prefs.getBoolean(KEY_P2P_AUTODISCOVER, false))
    val p2pAutoDiscover: StateFlow<Boolean> = _p2pAutoDiscover.asStateFlow()

    val p2pDeviceId: String by lazy {
        val saved = prefs.getString(KEY_P2P_DEVICE_ID, "").orEmpty()
        if (Regex("^\\d{6}$").matches(saved)) {
            saved
        } else {
            P2pProtocol.generateDeviceId().also { prefs.edit().putString(KEY_P2P_DEVICE_ID, it).apply() }
        }
    }

    val p2pSessionToken: String by lazy {
        val saved = readEncrypted(KEY_P2P_TOKEN_ENC)
        if (saved.length >= 16) {
            saved
        } else {
            P2pProtocol.generateSessionToken().also { writeEncrypted(KEY_P2P_TOKEN_ENC, it) }
        }
    }

    fun activeServer(): ServerProfile {
        val list = _servers.value
        val curId = _activeServerId.value
        return list.firstOrNull { it.id == curId } ?: list.first()
    }

    fun setThemeMode(mode: AppThemeMode) {
        prefs.edit().putString(KEY_THEME, mode.storageKey).apply()
        _themeMode.value = mode
    }

    fun setManualLanguage(langCode: String) {
        prefs.edit().putString(KEY_MANUAL_LANG, langCode).apply()
        _manualLanguage.value = langCode
    }

    fun setP2pNickname(newNickname: String) {
        val cleaned = newNickname.trim().take(28).ifBlank { P2pProtocol.generateEnglishNickname() }
        prefs.edit().putString(KEY_P2P_NICK, cleaned).apply()
        _p2pNickname.value = cleaned
    }

    fun setP2pConfirmReceive(enabled: Boolean) {
        prefs.edit().putBoolean(KEY_P2P_CONFIRM, enabled).apply()
        _p2pConfirmReceive.value = enabled
    }

    fun setP2pAutoDiscover(enabled: Boolean) {
        prefs.edit().putBoolean(KEY_P2P_AUTODISCOVER, enabled).apply()
        _p2pAutoDiscover.value = enabled
    }

    fun addOrSelectServer(name: String, rawUrl: String): ServerProfile {
        val normUrl = ShareLinkParser.normalizeServerOrigin(rawUrl)
        require(normUrl.isNotBlank()) { "请输入有效的服务器地址（如 https://www.denlu.top 或 http://192.168.1.10:8090）" }
        val existing = _servers.value.firstOrNull { it.url.equals(normUrl, ignoreCase = true) }
        if (existing != null) {
            selectServer(existing.id)
            return existing
        }
        val profile = ServerProfile(
            id = "srv_" + UUID.randomUUID().toString().take(8),
            name = name.trim().ifBlank { normUrl.removePrefix("https://").removePrefix("http://") },
            url = normUrl,
            isPreset = false,
        )
        val updated = _servers.value + profile
        saveServersInternal(updated)
        selectServer(profile.id)
        return profile
    }

    fun selectServer(serverId: String) {
        if (_servers.value.any { it.id == serverId }) {
            prefs.edit().putString(KEY_ACTIVE_SERVER_ID, serverId).apply()
            _activeServerId.value = serverId
        }
    }

    fun removeServer(serverId: String) {
        val current = _servers.value
        val target = current.firstOrNull { it.id == serverId } ?: return
        if (target.isPreset && current.size <= 1) return
        val remaining = current.filterNot { it.id == serverId }.ifEmpty { listOf(defaultPresetServer()) }
        saveServersInternal(remaining)
        if (_activeServerId.value == serverId) {
            selectServer(remaining.first().id)
        }
    }

    fun recordHistory(entry: TransferHistoryEntry) {
        val deduped = _history.value.filterNot {
            it.code == entry.code && it.serverUrl == entry.serverUrl && it.direction == entry.direction
        }
        val updated = (listOf(entry) + deduped).take(50)
        writeEncrypted(KEY_HISTORY_ENC, json.encodeToString(updated))
        _history.value = updated
    }

    fun removeHistory(entryId: String) {
        val updated = _history.value.filterNot { it.id == entryId }
        writeEncrypted(KEY_HISTORY_ENC, json.encodeToString(updated))
        _history.value = updated
    }

    fun clearHistory() {
        prefs.edit().remove(KEY_HISTORY_ENC).apply()
        _history.value = emptyList()
    }

    fun saveFeedbackReceipt(feedbackId: Long, receiptToken: String) {
        if (feedbackId <= 0L || receiptToken.isBlank()) return
        val map = loadFeedbackReceipts().toMutableMap()
        map[feedbackId] = receiptToken
        val trimmed = map.entries.sortedByDescending { it.key }.take(30).associate { it.key to it.value }
        writeEncrypted(KEY_FEEDBACK_RECEIPTS_ENC, json.encodeToString(trimmed))
    }

    fun buildFeedbackReceiptsHeader(): String =
        loadFeedbackReceipts().entries
            .sortedByDescending { it.key }
            .take(30)
            .joinToString(",") { "${it.key}:${it.value}" }

    private fun loadFeedbackReceipts(): Map<Long, String> {
        val raw = readEncrypted(KEY_FEEDBACK_RECEIPTS_ENC)
        if (raw.isBlank()) return emptyMap()
        return runCatching { json.decodeFromString<Map<Long, String>>(raw) }.getOrDefault(emptyMap())
    }

    private fun loadOrInitNickname(): String {
        val saved = prefs.getString(KEY_P2P_NICK, "").orEmpty().trim()
        if (saved.isNotBlank()) return saved
        val fresh = P2pProtocol.generateEnglishNickname()
        prefs.edit().putString(KEY_P2P_NICK, fresh).apply()
        return fresh
    }

    private fun defaultPresetServer(): ServerProfile = ServerProfile(
        id = "preset_official",
        name = "正式环境服务器",
        url = ShareLinkParser.normalizeServerOrigin(BuildConfig.DEFAULT_SERVER_URL)
            .ifBlank { "https://www.denlu.top" },
        isPreset = true,
    )

    private fun loadServersInternal(): List<ServerProfile> {
        val raw = prefs.getString(KEY_SERVERS_JSON, "").orEmpty()
        val parsed = if (raw.isNotBlank()) {
            runCatching { json.decodeFromString<List<ServerProfile>>(raw) }.getOrNull()
        } else {
            null
        }
        val preset = defaultPresetServer()
        if (parsed.isNullOrEmpty()) {
            return listOf(preset)
        }
        val migrated = parsed.map { item ->
            if (item.id == preset.id || (item.isPreset && item.url.equals("http://154.88.65.173:8090", ignoreCase = true))) {
                preset
            } else {
                item
            }
        }.distinctBy { it.url.lowercase() }
        val hasPresetUrl = migrated.any { it.url.equals(preset.url, ignoreCase = true) }
        return if (hasPresetUrl) migrated else listOf(preset) + migrated
    }

    private fun saveServersInternal(list: List<ServerProfile>) {
        prefs.edit().putString(KEY_SERVERS_JSON, json.encodeToString(list)).apply()
        _servers.value = list
    }

    private fun loadActiveServerIdInternal(list: List<ServerProfile>): String {
        val saved = prefs.getString(KEY_ACTIVE_SERVER_ID, "").orEmpty()
        return if (list.any { it.id == saved }) saved else list.first().id
    }

    private fun loadHistoryInternal(): List<TransferHistoryEntry> {
        val raw = readEncrypted(KEY_HISTORY_ENC)
        if (raw.isBlank()) return emptyList()
        return runCatching { json.decodeFromString<List<TransferHistoryEntry>>(raw) }.getOrDefault(emptyList())
    }

    // ================= Android Keystore AES-256-GCM Envelope =================

    private fun getOrCreateHardwareKey(): SecretKey? = runCatching {
        val ks = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        val existing = ks.getEntry(KEYSTORE_ALIAS, null) as? KeyStore.SecretKeyEntry
        if (existing != null) return@runCatching existing.secretKey

        val keyGen = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore")
        keyGen.init(
            KeyGenParameterSpec.Builder(
                KEYSTORE_ALIAS,
                KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT,
            )
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .build(),
        )
        keyGen.generateKey()
    }.getOrNull()

    private fun writeEncrypted(prefKey: String, plaintext: String) {
        val secretKey = getOrCreateHardwareKey()
        if (secretKey == null) {
            // Fallback on headless compatibility layers without AndroidKeyStore provider
            prefs.edit().putString(prefKey, "PLAIN:" + Base64.encodeToString(plaintext.encodeToByteArray(), Base64.NO_WRAP)).apply()
            return
        }
        val encoded = runCatching {
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.ENCRYPT_MODE, secretKey)
            val iv = cipher.iv
            val cipherBytes = cipher.doFinal(plaintext.encodeToByteArray())
            val combined = ByteArray(1 + iv.size + cipherBytes.size)
            combined[0] = iv.size.toByte()
            System.arraycopy(iv, 0, combined, 1, iv.size)
            System.arraycopy(cipherBytes, 0, combined, 1 + iv.size, cipherBytes.size)
            "KS1:" + Base64.encodeToString(combined, Base64.NO_WRAP)
        }.getOrElse {
            "PLAIN:" + Base64.encodeToString(plaintext.encodeToByteArray(), Base64.NO_WRAP)
        }
        prefs.edit().putString(prefKey, encoded).apply()
    }

    private fun readEncrypted(prefKey: String): String {
        val raw = prefs.getString(prefKey, null) ?: return ""
        if (raw.startsWith("PLAIN:")) {
            return runCatching {
                Base64.decode(raw.removePrefix("PLAIN:"), Base64.NO_WRAP).decodeToString()
            }.getOrDefault("")
        }
        if (!raw.startsWith("KS1:")) return ""
        val secretKey = getOrCreateHardwareKey() ?: return ""
        return runCatching {
            val combined = Base64.decode(raw.removePrefix("KS1:"), Base64.NO_WRAP)
            val ivLen = combined[0].toInt() and 0xff
            val iv = combined.copyOfRange(1, 1 + ivLen)
            val cipherBytes = combined.copyOfRange(1 + ivLen, combined.size)
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.DECRYPT_MODE, secretKey, GCMParameterSpec(128, iv))
            cipher.doFinal(cipherBytes).decodeToString()
        }.getOrDefault("")
    }

    companion object {
        private const val KEYSTORE_ALIAS = "droprelay_master_aes256_v1"
        private const val KEY_THEME = "theme_mode"
        private const val KEY_MANUAL_LANG = "manual_lang"
        private const val KEY_SERVERS_JSON = "servers_v1"
        private const val KEY_ACTIVE_SERVER_ID = "active_server_id_v1"
        private const val KEY_HISTORY_ENC = "history_enc_v1"
        private const val KEY_FEEDBACK_RECEIPTS_ENC = "feedback_receipts_enc_v1"
        private const val KEY_P2P_NICK = "p2p_nickname_v1"
        private const val KEY_P2P_DEVICE_ID = "p2p_device_id_v1"
        private const val KEY_P2P_TOKEN_ENC = "p2p_token_enc_v1"
        private const val KEY_P2P_CONFIRM = "p2p_confirm_recv_v1"
        private const val KEY_P2P_AUTODISCOVER = "p2p_autodiscover_v1"
    }
}

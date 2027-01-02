package com.droprelay.app.ui

import android.app.Application
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.Build
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.droprelay.app.data.AndroidFileHelper
import com.droprelay.app.data.AppPreferences
import com.droprelay.app.data.AppThemeMode
import com.droprelay.app.data.PickedLocalFile
import com.droprelay.app.data.SavedDownloadResult
import com.droprelay.app.p2p.AndroidP2pManager
import com.droprelay.app.p2p.P2pUiState
import com.droprelay.kit.crypto.DropRelayE2eeException
import com.droprelay.kit.model.CreatedRelayBundle
import com.droprelay.kit.model.ExtractedRelayBundle
import com.droprelay.kit.model.FeedbackItem
import com.droprelay.kit.model.FeedbackStats
import com.droprelay.kit.model.PublicStatsResponse
import com.droprelay.kit.model.ServerProbeResult
import com.droprelay.kit.model.ServerProfile
import com.droprelay.kit.model.TransferHistoryEntry
import com.droprelay.kit.model.UploadProgress
import com.droprelay.kit.network.DropRelayClient
import com.droprelay.kit.util.ParsedDropTarget
import com.droprelay.kit.util.ShareLinkParser
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap

enum class AppTab { RELAY, EXTRACT, P2P, FEEDBACK, SETTINGS }
enum class RelayMode(val wireKind: String) { FILES("pan"), IMAGES("img"), TEXT("txt") }

data class RelayFormState(
    val mode: RelayMode = RelayMode.FILES,
    val selectedFiles: List<PickedLocalFile> = emptyList(),
    val textContent: String = "",
    val title: String = "",
    val ttlSeconds: Int = 1800,
    val burnAfterRead: Boolean = false,
    val passwordEnabled: Boolean = false,
    val password: String = "",
    val e2eeEnabled: Boolean = true,
    val uploading: Boolean = false,
    val uploadProgress: UploadProgress? = null,
    val createdResult: CreatedRelayBundle? = null,
    val errorMessage: String = "",
)

data class ExtractUiState(
    val rawInput: String = "",
    val passwordInput: String = "",
    val e2eeKeyInput: String = "",
    val loading: Boolean = false,
    val requiresPassword: Boolean = false,
    val extracted: ExtractedRelayBundle? = null,
    val downloadingFileId: String? = null, // fileId or "zip"
    val downloadPercent: Int = 0,
    val lastSaved: SavedDownloadResult? = null,
    val errorMessage: String = "",
)

data class FeedbackUiState(
    val loading: Boolean = false,
    val submitting: Boolean = false,
    val enabled: Boolean = true,
    val maxChars: Int = 1000,
    val filter: String = "all", // "all" | "adopted" | "replied" | "mine"
    val items: List<FeedbackItem> = emptyList(),
    val mine: List<FeedbackItem> = emptyList(),
    val stats: FeedbackStats = FeedbackStats(),
    val errorMessage: String = "",
)

class DropRelayViewModel(application: Application) : AndroidViewModel(application) {
    val prefs = AppPreferences(application)
    val client = DropRelayClient(prefs.activeServer().url)

    val p2pManager = AndroidP2pManager(
        appContext = application.applicationContext,
        client = client,
        initialDeviceId = prefs.p2pDeviceId,
        sessionToken = prefs.p2pSessionToken,
        initialNickname = prefs.p2pNickname.value,
        initialDiscoverable = prefs.p2pAutoDiscover.value,
        initialConfirmReceive = prefs.p2pConfirmReceive.value,
    )

    private val _currentTab = MutableStateFlow(AppTab.RELAY)
    val currentTab: StateFlow<AppTab> = _currentTab.asStateFlow()

    private val _stats = MutableStateFlow<PublicStatsResponse?>(null)
    val stats: StateFlow<PublicStatsResponse?> = _stats.asStateFlow()

    private val _serverOnline = MutableStateFlow<Boolean?>(null)
    val serverOnline: StateFlow<Boolean?> = _serverOnline.asStateFlow()

    private val _serverProbes = MutableStateFlow<Map<String, ServerProbeResult>>(emptyMap())
    val serverProbes: StateFlow<Map<String, ServerProbeResult>> = _serverProbes.asStateFlow()

    private val _relayForm = MutableStateFlow(RelayFormState())
    val relayForm: StateFlow<RelayFormState> = _relayForm.asStateFlow()

    private val _extractState = MutableStateFlow(ExtractUiState())
    val extractState: StateFlow<ExtractUiState> = _extractState.asStateFlow()

    private val _feedbackState = MutableStateFlow(FeedbackUiState())
    val feedbackState: StateFlow<FeedbackUiState> = _feedbackState.asStateFlow()

    private val _toastMessage = MutableStateFlow<String?>(null)
    val toastMessage: StateFlow<String?> = _toastMessage.asStateFlow()

    private val _showQrScanner = MutableStateFlow(false)
    val showQrScanner: StateFlow<Boolean> = _showQrScanner.asStateFlow()

    val p2pState: StateFlow<P2pUiState> = p2pManager.state
    private val imageBitmapCache = ConcurrentHashMap<String, Bitmap>()
    private var activeUploadJob: Job? = null

    init {
        refreshServerStats()
        probeAllServers()
    }

    fun selectTab(tab: AppTab) {
        _currentTab.value = tab
        if (tab == AppTab.P2P) {
            p2pManager.ensureConnected()
        } else if (tab == AppTab.FEEDBACK && _feedbackState.value.items.isEmpty()) {
            loadFeedback()
        } else if (tab == AppTab.SETTINGS) {
            refreshServerStats()
            probeAllServers()
        }
    }

    fun setQrScannerVisible(visible: Boolean) {
        _showQrScanner.value = visible
    }

    fun showToast(msg: String) {
        if (msg.isNotBlank()) {
            _toastMessage.value = msg
        }
    }

    fun consumeToast() {
        _toastMessage.value = null
    }

    fun refreshServerStats() {
        viewModelScope.launch {
            try {
                val res = client.fetchStats()
                _stats.value = res
                _serverOnline.value = res.ok
            } catch (_: Exception) {
                _serverOnline.value = false
            }
        }
    }

    fun probeAllServers() {
        val list = prefs.servers.value
        for (srv in list) {
            viewModelScope.launch {
                val probe = client.probeServer(srv.url)
                _serverProbes.update { it + (srv.id to probe) }
                if (srv.id == prefs.activeServerId.value) {
                    _serverOnline.value = probe.reachable
                    if (probe.stats != null) _stats.value = probe.stats
                }
            }
        }
    }

    // ================= System Share Intent & Deep Link Ingestion =================

    fun handleIncomingIntent(intent: Intent?) {
        if (intent == null) return
        when (intent.action) {
            Intent.ACTION_SEND -> {
                val sharedText = intent.getStringExtra(Intent.EXTRA_TEXT)?.trim().orEmpty()
                val streamUri = getParcelableUri(intent)
                if (streamUri != null) {
                    val picked = AndroidFileHelper.inspectUri(getApplication(), streamUri)
                    if (picked != null) {
                        val isImage = picked.mimeType.startsWith("image/", ignoreCase = true)
                        _relayForm.update {
                            it.copy(
                                mode = if (isImage) RelayMode.IMAGES else RelayMode.FILES,
                                selectedFiles = listOf(picked),
                                createdResult = null,
                                errorMessage = "",
                            )
                        }
                        _currentTab.value = AppTab.RELAY
                        showToast("已载入分享文件：${picked.name}")
                    }
                } else if (sharedText.isNotEmpty()) {
                    // If the shared text itself is a DropRelay link, route directly to Extract/P2P!
                    val parsed = ShareLinkParser.parse(sharedText)
                    if (parsed != null && sharedText.contains("://")) {
                        handleSmartInput(sharedText)
                    } else {
                        _relayForm.update {
                            it.copy(
                                mode = RelayMode.TEXT,
                                textContent = sharedText,
                                createdResult = null,
                                errorMessage = "",
                            )
                        }
                        _currentTab.value = AppTab.RELAY
                        showToast("已载入分享文本")
                    }
                }
            }

            Intent.ACTION_SEND_MULTIPLE -> {
                val uris = getParcelableUriList(intent)
                val pickedList = uris.mapNotNull { AndroidFileHelper.inspectUri(getApplication(), it) }
                if (pickedList.isNotEmpty()) {
                    val allImages = pickedList.all { it.mimeType.startsWith("image/", ignoreCase = true) }
                    _relayForm.update {
                        it.copy(
                            mode = if (allImages) RelayMode.IMAGES else RelayMode.FILES,
                            selectedFiles = pickedList,
                            createdResult = null,
                            errorMessage = "",
                        )
                    }
                    _currentTab.value = AppTab.RELAY
                    showToast("已载入 ${pickedList.size} 个分享文件")
                }
            }

            Intent.ACTION_VIEW -> {
                val dataStr = intent.dataString?.trim().orEmpty()
                if (dataStr.isNotEmpty()) {
                    handleSmartInput(dataStr)
                }
            }
        }
    }

    /**
     * Unified smart router for QR scan results, pasted links, Quick Extract bar, and Deep Links.
     */
    fun handleSmartInput(rawInput: String) {
        val parsed = ShareLinkParser.parse(rawInput)
        if (parsed == null) {
            showToast("未能识别有效的提取码、分享链接或 6 位设备配对码")
            return
        }
        when (parsed) {
            is ParsedDropTarget.P2pPeer -> {
                if (parsed.serverOrigin.isNotBlank() && !parsed.serverOrigin.equals(client.serverUrl, ignoreCase = true)) {
                    switchOrAddServer("扫码节点", parsed.serverOrigin)
                }
                _currentTab.value = AppTab.P2P
                p2pManager.ensureConnected()
                p2pManager.requestPair(parsed.peerId, via = "qr")
            }

            is ParsedDropTarget.RelayCode -> {
                if (parsed.serverOrigin.isNotBlank() && !parsed.serverOrigin.equals(client.serverUrl, ignoreCase = true)) {
                    switchOrAddServer("分享链接节点", parsed.serverOrigin)
                }
                _extractState.update {
                    ExtractUiState(
                        rawInput = rawInput.trim(),
                        e2eeKeyInput = parsed.e2eeKey,
                    )
                }
                _currentTab.value = AppTab.EXTRACT
                submitExtract()
            }
        }
    }

    // ================= Tab 1: Relay Upload =================

    fun setRelayMode(mode: RelayMode) {
        _relayForm.update { it.copy(mode = mode, errorMessage = "") }
    }

    fun addRelayFiles(uris: List<Uri>, replace: Boolean = false) {
        val inspected = uris.mapNotNull { AndroidFileHelper.inspectUri(getApplication(), it) }
        if (inspected.isEmpty()) return
        _relayForm.update { cur ->
            val merged = if (replace) inspected else (cur.selectedFiles + inspected).distinctBy { it.uri }
            cur.copy(selectedFiles = merged, createdResult = null, errorMessage = "")
        }
    }

    fun removeRelayFile(uri: Uri) {
        _relayForm.update { cur ->
            cur.copy(selectedFiles = cur.selectedFiles.filterNot { it.uri == uri })
        }
    }

    fun clearRelaySelection() {
        _relayForm.update { cur ->
            cur.copy(selectedFiles = emptyList(), textContent = "", title = "", createdResult = null, errorMessage = "")
        }
    }

    fun updateRelayText(text: String) {
        _relayForm.update { it.copy(textContent = text, errorMessage = "") }
    }

    fun updateRelayTitle(title: String) {
        _relayForm.update { it.copy(title = title) }
    }

    fun updateRelayTtl(ttlSeconds: Int) {
        _relayForm.update { it.copy(ttlSeconds = ttlSeconds) }
    }

    fun updateRelayBurn(enabled: Boolean) {
        _relayForm.update { it.copy(burnAfterRead = enabled) }
    }

    fun updateRelayE2ee(enabled: Boolean) {
        _relayForm.update { it.copy(e2eeEnabled = enabled) }
    }

    fun updateRelayPasswordEnabled(enabled: Boolean) {
        _relayForm.update { it.copy(passwordEnabled = enabled, password = if (enabled) it.password else "") }
    }

    fun updateRelayPassword(pwd: String) {
        _relayForm.update { it.copy(password = pwd) }
    }

    fun dismissCreatedResult() {
        _relayForm.update { it.copy(createdResult = null) }
    }

    fun cancelActiveUpload() {
        activeUploadJob?.cancel()
        activeUploadJob = null
        _relayForm.update { it.copy(uploading = false, uploadProgress = null, errorMessage = "已取消上传") }
    }

    fun submitRelayUpload() {
        val snap = _relayForm.value
        if (snap.uploading) return
        if (snap.passwordEnabled && snap.password.trim().length < 4) {
            _relayForm.update { it.copy(errorMessage = "访问密码至少需要 4 个字符") }
            return
        }

        if (snap.mode == RelayMode.TEXT) {
            if (snap.textContent.isBlank()) {
                _relayForm.update { it.copy(errorMessage = "请输入需要分享的文本内容") }
                return
            }
            _relayForm.update { it.copy(uploading = true, errorMessage = "", createdResult = null) }
            activeUploadJob = viewModelScope.launch {
                try {
                    val created = client.createText(
                        content = snap.textContent,
                        title = snap.title,
                        ttlSeconds = snap.ttlSeconds,
                        burnAfterRead = snap.burnAfterRead,
                        password = if (snap.passwordEnabled) snap.password else "",
                        e2ee = snap.e2eeEnabled,
                    )
                    recordCreatedHistory(created)
                    _relayForm.update {
                        it.copy(
                            uploading = false,
                            textContent = "",
                            title = "",
                            createdResult = created,
                        )
                    }
                    refreshServerStats()
                } catch (e: Exception) {
                    _relayForm.update { it.copy(uploading = false, errorMessage = e.message ?: "创建文本失败") }
                }
            }
            return
        }

        if (snap.selectedFiles.isEmpty()) {
            _relayForm.update { it.copy(errorMessage = "请至少选择 1 个需要上传的文件") }
            return
        }

        val sources = snap.selectedFiles.map { AndroidFileHelper.toUploadSourceFile(getApplication(), it) }
        _relayForm.update {
            it.copy(
                uploading = true,
                uploadProgress = UploadProgress(0L, sources.sumOf { f -> f.size }, 0L, sources.first().name),
                errorMessage = "",
                createdResult = null,
            )
        }

        activeUploadJob = viewModelScope.launch {
            try {
                val created = client.uploadFilesChunked(
                    kind = snap.mode.wireKind,
                    files = sources,
                    title = snap.title,
                    ttlSeconds = snap.ttlSeconds,
                    burnAfterRead = snap.burnAfterRead,
                    password = if (snap.passwordEnabled) snap.password else "",
                    e2ee = snap.e2eeEnabled,
                    onProgress = { prog ->
                        _relayForm.update { cur -> cur.copy(uploadProgress = prog) }
                    },
                )
                recordCreatedHistory(created)
                _relayForm.update {
                    it.copy(
                        uploading = false,
                        uploadProgress = null,
                        selectedFiles = emptyList(),
                        title = "",
                        createdResult = created,
                    )
                }
                refreshServerStats()
            } catch (e: Exception) {
                _relayForm.update {
                    it.copy(
                        uploading = false,
                        uploadProgress = null,
                        errorMessage = e.message ?: "上传失败",
                    )
                }
            }
        }
    }

    fun destroyRelayItem(code: String, manageToken: String) {
        viewModelScope.launch {
            try {
                client.destroyItem(code = code, manageToken = manageToken)
                _relayForm.update { cur ->
                    if (cur.createdResult?.item?.code == code) cur.copy(createdResult = null) else cur
                }
                prefs.history.value.firstOrNull { it.code == code && it.direction == "upload" }?.let {
                    prefs.removeHistory(it.id)
                }
                showToast("中转项 $code 已从服务器彻底物理销毁")
                refreshServerStats()
            } catch (e: Exception) {
                showToast(e.message ?: "销毁失败")
            }
        }
    }

    private fun recordCreatedHistory(bundle: CreatedRelayBundle) {
        val now = System.currentTimeMillis()
        prefs.recordHistory(
            TransferHistoryEntry(
                id = UUID.randomUUID().toString(),
                serverUrl = client.serverUrl,
                code = bundle.item.code,
                kind = bundle.item.kind,
                title = bundle.item.title.ifBlank {
                    bundle.item.files.firstOrNull()?.name ?: if (bundle.item.kind == "txt") "加密文本便签" else "文件中转"
                },
                shareUrl = bundle.shareUrl,
                e2ee = bundle.item.e2ee,
                e2eeKey = bundle.e2eeKeyString,
                manageToken = bundle.manageToken,
                totalSize = bundle.item.totalSize,
                fileCount = bundle.item.fileCount.coerceAtLeast(1),
                expiresAtEpochMs = now + bundle.item.ttlSeconds * 1000L,
                createdAtEpochMs = now,
                direction = "upload",
            ),
        )
    }

    // ================= Tab 2: Extract & Download =================

    fun updateExtractInput(raw: String) {
        val parsed = ShareLinkParser.parse(raw)
        val autoKey = (parsed as? ParsedDropTarget.RelayCode)?.e2eeKey.orEmpty()
        _extractState.update {
            it.copy(
                rawInput = raw,
                e2eeKeyInput = if (autoKey.isNotBlank()) autoKey else it.e2eeKeyInput,
                errorMessage = "",
            )
        }
    }

    fun updateExtractPassword(pwd: String) {
        _extractState.update { it.copy(passwordInput = pwd, errorMessage = "") }
    }

    fun updateExtractE2eeKey(keyInput: String) {
        _extractState.update { it.copy(e2eeKeyInput = keyInput, errorMessage = "") }
    }

    fun clearExtractedView() {
        _extractState.value = ExtractUiState()
    }

    fun submitExtract() {
        val snap = _extractState.value
        if (snap.loading) return

        // If we already fetched an E2EE ciphertext bundle (e.g. burn-after-read note) and just need local decryption:
        val cached = snap.extracted
        if (cached != null && cached.needsE2eeKey && snap.e2eeKeyInput.isNotBlank()) {
            try {
                val unlocked = client.decryptCachedBundle(cached, snap.e2eeKeyInput)
                if (unlocked.needsE2eeKey) {
                    _extractState.update { it.copy(errorMessage = "解密密钥格式无效，请粘贴完整 #key= 或分享链接") }
                } else {
                    _extractState.update { it.copy(extracted = unlocked, errorMessage = "") }
                }
            } catch (e: DropRelayE2eeException) {
                _extractState.update { it.copy(errorMessage = "解密密钥不正确，无法通过 AES-256-GCM 完整性校验") }
            }
            return
        }

        val parsed = ShareLinkParser.parse(snap.rawInput)
        if (parsed is ParsedDropTarget.P2pPeer) {
            handleSmartInput(snap.rawInput)
            return
        }
        val relayTarget = parsed as? ParsedDropTarget.RelayCode
        if (relayTarget == null) {
            _extractState.update { it.copy(errorMessage = "请输入 4/6 位提取码或粘贴完整分享链接") }
            return
        }

        if (relayTarget.serverOrigin.isNotBlank() && !relayTarget.serverOrigin.equals(client.serverUrl, ignoreCase = true)) {
            switchOrAddServer("分享链接节点", relayTarget.serverOrigin)
        }

        val effectiveKey = relayTarget.e2eeKey.ifBlank { snap.e2eeKeyInput }
        _extractState.update { it.copy(loading = true, errorMessage = "", lastSaved = null) }

        viewModelScope.launch {
            try {
                // First peek if no password was entered yet so we don't trigger unnecessary brute-force strikes
                if (snap.passwordInput.isBlank() && !snap.requiresPassword) {
                    val peeked = client.peekItem(relayTarget.code)
                    if (peeked.hasPassword) {
                        _extractState.update {
                            it.copy(
                                loading = false,
                                requiresPassword = true,
                                e2eeKeyInput = effectiveKey,
                                errorMessage = "该分享受访问密码保护，请输入提取密码",
                            )
                        }
                        return@launch
                    }
                }

                val bundle = client.extractItem(
                    code = relayTarget.code,
                    password = snap.passwordInput,
                    e2eeKeyInput = effectiveKey,
                )
                val now = System.currentTimeMillis()
                prefs.recordHistory(
                    TransferHistoryEntry(
                        id = UUID.randomUUID().toString(),
                        serverUrl = client.serverUrl,
                        code = bundle.item.code,
                        kind = bundle.item.kind,
                        title = bundle.item.title.ifBlank {
                            bundle.item.files.firstOrNull()?.name ?: "取件 ${bundle.item.code}"
                        },
                        shareUrl = client.buildShareUrl(bundle.item.kind, bundle.item.code, bundle.e2eeKeyString),
                        e2ee = bundle.item.e2ee,
                        e2eeKey = bundle.e2eeKeyString,
                        totalSize = bundle.item.totalSize,
                        fileCount = bundle.item.fileCount.coerceAtLeast(1),
                        expiresAtEpochMs = now + bundle.item.remainingSeconds * 1000L,
                        createdAtEpochMs = now,
                        direction = "extract",
                    ),
                )
                _extractState.update {
                    it.copy(
                        loading = false,
                        requiresPassword = false,
                        e2eeKeyInput = effectiveKey,
                        extracted = bundle,
                        errorMessage = "",
                    )
                }
            } catch (e: DropRelayE2eeException) {
                _extractState.update {
                    it.copy(loading = false, errorMessage = "解密密钥错误：${e.message}")
                }
            } catch (e: Exception) {
                val msg = e.message ?: "提取失败"
                val pwdNeeded = msg.contains("密码")
                _extractState.update {
                    it.copy(
                        loading = false,
                        requiresPassword = it.requiresPassword || pwdNeeded,
                        errorMessage = msg,
                    )
                }
            }
        }
    }

    suspend fun loadGalleryBitmap(bundle: ExtractedRelayBundle, fileId: String): Bitmap? {
        val cacheKey = "${client.serverUrl}:${bundle.item.code}:$fileId:${bundle.e2eeKeyString.take(8)}"
        imageBitmapCache[cacheKey]?.let { return it }
        return runCatching {
            val bytes = client.fetchImageBytes(
                code = bundle.item.code,
                fileId = fileId,
                viewerToken = bundle.viewerToken,
                password = _extractState.value.passwordInput,
                isE2ee = bundle.item.e2ee,
                e2eeKeyString = bundle.e2eeKeyString,
            )
            val opts = BitmapFactory.Options().apply { inSampleSize = if (bytes.size > 4 * 1024 * 1024) 2 else 1 }
            BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opts)?.also { bmp ->
                if (imageBitmapCache.size > 24) imageBitmapCache.clear()
                imageBitmapCache[cacheKey] = bmp
            }
        }.getOrNull()
    }

    fun saveExtractedSingleFile(fileId: String, fileName: String, mimeType: String) {
        val snap = _extractState.value
        val bundle = snap.extracted ?: return
        if (snap.downloadingFileId != null) return

        _extractState.update { it.copy(downloadingFileId = fileId, downloadPercent = 0, errorMessage = "") }
        viewModelScope.launch {
            try {
                val saved = AndroidFileHelper.saveToSystemDownloads(
                    context = getApplication(),
                    fileName = fileName,
                    mimeType = mimeType,
                ) { out ->
                    client.downloadSingleFile(
                        code = bundle.item.code,
                        fileId = fileId,
                        output = out,
                        viewerToken = bundle.viewerToken,
                        password = snap.passwordInput,
                        isE2ee = bundle.item.e2ee,
                        e2eeKeyString = bundle.e2eeKeyString,
                        onProgress = { dl, total ->
                            if (total > 0L) {
                                val pct = ((dl * 100L) / total).toInt().coerceIn(0, 100)
                                _extractState.update { cur -> cur.copy(downloadPercent = pct) }
                            }
                        },
                    )
                }
                _extractState.update { it.copy(downloadingFileId = null, downloadPercent = 100, lastSaved = saved) }
                showToast("已保存至 Downloads/DropRelay/${saved.displayName}")
            } catch (e: Exception) {
                _extractState.update {
                    it.copy(downloadingFileId = null, errorMessage = e.message ?: "下载失败")
                }
            }
        }
    }

    fun saveExtractedZip() {
        val snap = _extractState.value
        val bundle = snap.extracted ?: return
        if (snap.downloadingFileId != null) return

        _extractState.update { it.copy(downloadingFileId = "zip", downloadPercent = 0, errorMessage = "") }
        viewModelScope.launch {
            try {
                val zipName = "DropRelay_${bundle.item.code}.zip"
                val saved = AndroidFileHelper.saveToSystemDownloads(
                    context = getApplication(),
                    fileName = zipName,
                    mimeType = "application/zip",
                ) { out ->
                    client.downloadZipArchive(
                        item = bundle.item,
                        output = out,
                        viewerToken = bundle.viewerToken,
                        password = snap.passwordInput,
                        e2eeKeyString = bundle.e2eeKeyString,
                        onProgress = { dl, total ->
                            if (total > 0L) {
                                val pct = ((dl * 100L) / total).toInt().coerceIn(0, 100)
                                _extractState.update { cur -> cur.copy(downloadPercent = pct) }
                            }
                        },
                    )
                }
                _extractState.update { it.copy(downloadingFileId = null, downloadPercent = 100, lastSaved = saved) }
                showToast("已打包保存至 Downloads/DropRelay/${saved.displayName}")
            } catch (e: Exception) {
                _extractState.update {
                    it.copy(downloadingFileId = null, errorMessage = e.message ?: "打包下载失败")
                }
            }
        }
    }

    // ================= Tab 4: Guest Feedback =================

    fun setFeedbackFilter(filter: String) {
        _feedbackState.update { it.copy(filter = filter) }
        if (filter != "mine") {
            loadFeedback(statusFilter = if (filter in setOf("adopted", "replied")) filter else "")
        }
    }

    fun loadFeedback(statusFilter: String = "") {
        _feedbackState.update { it.copy(loading = true, errorMessage = "") }
        viewModelScope.launch {
            try {
                val res = client.listFeedback(
                    status = statusFilter,
                    receiptsHeader = prefs.buildFeedbackReceiptsHeader(),
                )
                _feedbackState.update {
                    it.copy(
                        loading = false,
                        enabled = res.enabled,
                        maxChars = res.maxChars,
                        items = res.items,
                        mine = res.mine,
                        stats = res.stats,
                    )
                }
            } catch (e: Exception) {
                _feedbackState.update { it.copy(loading = false, errorMessage = e.message ?: "加载建议列表失败") }
            }
        }
    }

    fun submitFeedback(category: String, title: String, content: String, nickname: String, contact: String, onSuccess: () -> Unit) {
        if (content.isBlank()) {
            showToast("请填写反馈建议内容")
            return
        }
        _feedbackState.update { it.copy(submitting = true) }
        viewModelScope.launch {
            try {
                val res = client.submitFeedback(category, title, content, nickname, contact)
                val created = res.item
                if (created != null && res.receiptToken.isNotBlank()) {
                    prefs.saveFeedbackReceipt(created.id, res.receiptToken)
                }
                _feedbackState.update { it.copy(submitting = false) }
                showToast(res.message.ifBlank { "感谢反馈，建议已提交！" })
                onSuccess()
                loadFeedback()
            } catch (e: Exception) {
                _feedbackState.update { it.copy(submitting = false) }
                showToast(e.message ?: "提交反馈失败")
            }
        }
    }

    // ================= Tab 5: Server Nodes & Preferences =================

    fun selectServer(profile: ServerProfile) {
        prefs.selectServer(profile.id)
        client.updateServerUrl(profile.url)
        p2pManager.reconnectForServerChange()
        refreshServerStats()
        showToast("已切换至节点：${profile.name}")
    }

    fun switchOrAddServer(name: String, rawUrl: String) {
        runCatching {
            val profile = prefs.addOrSelectServer(name, rawUrl)
            client.updateServerUrl(profile.url)
            p2pManager.reconnectForServerChange()
            refreshServerStats()
            probeAllServers()
        }.onFailure {
            showToast(it.message ?: "服务器地址无效")
        }
    }

    fun removeServer(serverId: String) {
        prefs.removeServer(serverId)
        val active = prefs.activeServer()
        if (!active.url.equals(client.serverUrl, ignoreCase = true)) {
            client.updateServerUrl(active.url)
            p2pManager.reconnectForServerChange()
            refreshServerStats()
        }
    }

    fun setThemeMode(mode: AppThemeMode) = prefs.setThemeMode(mode)

    fun setLanguage(langCode: String) = prefs.setManualLanguage(langCode)

    fun setP2pNickname(nick: String) {
        prefs.setP2pNickname(nick)
        p2pManager.updateNickname(prefs.p2pNickname.value)
    }

    fun setP2pDiscoverable(enabled: Boolean) {
        prefs.setP2pAutoDiscover(enabled)
        p2pManager.setDiscoverable(enabled)
    }

    fun setP2pConfirmReceive(enabled: Boolean) {
        prefs.setP2pConfirmReceive(enabled)
        p2pManager.setConfirmBeforeReceive(enabled)
    }

    override fun onCleared() {
        super.onCleared()
        p2pManager.shutdown()
    }

    @Suppress("DEPRECATION")
    private fun getParcelableUri(intent: Intent): Uri? =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            intent.getParcelableExtra(Intent.EXTRA_STREAM, Uri::class.java)
        } else {
            intent.getParcelableExtra(Intent.EXTRA_STREAM)
        }

    @Suppress("DEPRECATION")
    private fun getParcelableUriList(intent: Intent): List<Uri> =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            intent.getParcelableArrayListExtra(Intent.EXTRA_STREAM, Uri::class.java).orEmpty()
        } else {
            intent.getParcelableArrayListExtra<Uri>(Intent.EXTRA_STREAM).orEmpty()
        }
}

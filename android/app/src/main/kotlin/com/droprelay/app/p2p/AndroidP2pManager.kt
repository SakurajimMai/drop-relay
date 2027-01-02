package com.droprelay.app.p2p

import android.content.Context
import android.net.Uri
import android.util.Base64
import com.droprelay.app.data.AndroidFileHelper
import com.droprelay.app.data.PickedLocalFile
import com.droprelay.kit.network.DropRelayClient
import com.droprelay.kit.p2p.P2pControlPayload
import com.droprelay.kit.p2p.P2pIceCandidatePayload
import com.droprelay.kit.p2p.P2pPeerInfo
import com.droprelay.kit.p2p.P2pProtocol
import com.droprelay.kit.p2p.P2pSdpPayload
import com.droprelay.kit.p2p.P2pSignalPayload
import com.droprelay.kit.p2p.P2pWsEnvelope
import com.droprelay.kit.p2p.UnpackedP2pFrame
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.decodeFromJsonElement
import kotlinx.serialization.json.encodeToJsonElement
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import org.webrtc.DataChannel
import org.webrtc.IceCandidate
import org.webrtc.MediaConstraints
import org.webrtc.PeerConnection
import org.webrtc.PeerConnectionFactory
import org.webrtc.RtpReceiver
import org.webrtc.SdpObserver
import org.webrtc.SessionDescription
import java.io.File
import java.io.RandomAccessFile
import java.nio.ByteBuffer
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException
import kotlin.coroutines.suspendCoroutine
import kotlin.math.ceil
import kotlin.math.max
import kotlin.math.min

enum class P2pConnectionStatus { DISCONNECTED, CONNECTING, CONNECTED }

data class P2pPairedPeerUi(
    val id: String,
    val nickname: String,
    val transport: String = "relay", // "webrtc" | "relay"
)

data class P2pChatItemUi(
    val id: String,
    val peerId: String,
    val peerNickname: String,
    val outgoing: Boolean,
    val isFile: Boolean,
    val text: String = "",
    val fileName: String = "",
    val fileSize: Long = 0L,
    val fileMime: String = "",
    val transferId: String = "",
    val progressPercent: Int = 0,
    val speedLabel: String = "",
    val status: String = "done", // "awaiting_confirm" | "streaming" | "done" | "rejected" | "error"
    val savedUri: Uri? = null,
    val timestampMs: Long = System.currentTimeMillis(),
)

data class P2pUiState(
    val status: P2pConnectionStatus = P2pConnectionStatus.DISCONNECTED,
    val myDeviceId: String = "",
    val myNickname: String = "",
    val pairQrUrl: String = "",
    val discoverable: Boolean = false,
    val confirmBeforeReceive: Boolean = true,
    val lanPeers: List<P2pPeerInfo> = emptyList(),
    val pairedPeers: List<P2pPairedPeerUi> = emptyList(),
    val selectedPeerId: String = "all", // "all" or 6-digit peer ID
    val messages: List<P2pChatItemUi> = emptyList(),
    val lastNotice: String = "",
)

/**
 * Native WebRTC DataChannel (`vitoolbox-p2p`, ordered, 60 KiB binary frames) + Go WebSocket signaling manager.
 * Fully interoperable with DropRelay Web `/p2p`, with graceful fallback to WebSocket Zero-Disk Memory Relay
 * when NAT traversal or native WebRTC libraries are unavailable on minimal devices.
 */
class AndroidP2pManager(
    private val appContext: Context,
    private val client: DropRelayClient,
    initialDeviceId: String,
    private val sessionToken: String,
    initialNickname: String,
    initialDiscoverable: Boolean,
    initialConfirmReceive: Boolean,
) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val json = Json {
        ignoreUnknownKeys = true
        encodeDefaults = true
        explicitNulls = false
    }

    private val _state = MutableStateFlow(
        P2pUiState(
            myDeviceId = initialDeviceId,
            myNickname = initialNickname,
            pairQrUrl = client.buildP2pPairUrl(initialDeviceId),
            discoverable = initialDiscoverable,
            confirmBeforeReceive = initialConfirmReceive,
        ),
    )
    val state: StateFlow<P2pUiState> = _state.asStateFlow()

    private var ws: WebSocket? = null
    private var reconnectJob: Job? = null
    private var heartbeatJob: Job? = null
    private var wantedConnected = false

    private val rtcFactory: PeerConnectionFactory? by lazy {
        runCatching {
            PeerConnectionFactory.initialize(
                PeerConnectionFactory.InitializationOptions.builder(appContext)
                    .setEnableInternalTracer(false)
                    .createInitializationOptions(),
            )
            PeerConnectionFactory.builder().createPeerConnectionFactory()
        }.getOrNull()
    }

    private inner class PeerRtcHolder(
        val peerId: String,
        var nickname: String,
    ) {
        @Volatile var pc: PeerConnection? = null
        @Volatile var dc: DataChannel? = null
        @Volatile var makingOffer: Boolean = false
        @Volatile var ignoreOffer: Boolean = false
        @Volatile var remoteDescSet: Boolean = false
        val pendingIce = ArrayList<P2pIceCandidatePayload>()
    }

    private inner class IncomingFileSession(
        val transferId: String,
        val fromPeerId: String,
        val fromNickname: String,
        val fileName: String,
        val fileSize: Long,
        val mimeType: String,
        val totalChunks: Int,
        val stagingFile: File,
    ) {
        val receivedBitmap = BooleanArray(max(1, totalChunks))
        @Volatile var receivedChunks: Int = 0
        @Volatile var receivedBytes: Long = 0L
        @Volatile var accepted: Boolean = false
        @Volatile var eofSeen: Boolean = false
        @Volatile var finalized: Boolean = false
        var startedNs: Long = System.nanoTime()
        var lastUiMs: Long = 0L
    }

    private inner class OutgoingFileSession(
        val transferId: String,
        val targetPeerId: String,
        val picked: PickedLocalFile,
        val totalChunks: Int,
    ) {
        @Volatile var cancelled: Boolean = false
        @Volatile var streamingStarted: Boolean = false
        var job: Job? = null
    }

    private val peers = ConcurrentHashMap<String, PeerRtcHolder>()
    private val incomingFiles = ConcurrentHashMap<String, IncomingFileSession>()
    private val outgoingFiles = ConcurrentHashMap<String, OutgoingFileSession>()
    private val seenControlIds = LinkedHashSet<String>()

    fun ensureConnected() {
        wantedConnected = true
        _state.update { it.copy(pairQrUrl = client.buildP2pPairUrl(it.myDeviceId)) }
        val cur = _state.value.status
        if (cur == P2pConnectionStatus.CONNECTED || cur == P2pConnectionStatus.CONNECTING) return
        openWebSocket()
    }

    fun reconnectForServerChange() {
        closeAllRtc()
        peers.clear()
        ws?.close(1000, "server_switch")
        ws = null
        _state.update {
            it.copy(
                status = P2pConnectionStatus.DISCONNECTED,
                pairQrUrl = client.buildP2pPairUrl(it.myDeviceId),
                lanPeers = emptyList(),
                pairedPeers = emptyList(),
                selectedPeerId = "all",
            )
        }
        if (wantedConnected) {
            openWebSocket()
        }
    }

    fun updateNickname(newNickname: String) {
        _state.update { it.copy(myNickname = newNickname) }
        sendWs(P2pWsEnvelope(type = "update-profile", nickname = newNickname))
    }

    fun setDiscoverable(enabled: Boolean) {
        _state.update { it.copy(discoverable = enabled) }
        sendWs(P2pWsEnvelope(type = "set-discoverable", discoverable = enabled, autoPair = enabled))
    }

    fun setConfirmBeforeReceive(enabled: Boolean) {
        _state.update { it.copy(confirmBeforeReceive = enabled) }
    }

    fun selectPeer(peerId: String) {
        _state.update { it.copy(selectedPeerId = peerId) }
    }

    fun requestPair(targetPeerId: String, via: String = "manual") {
        val clean = targetPeerId.trim()
        if (!Regex("^\\d{6}$").matches(clean)) {
            emitNotice("请输入 6 位数字设备配对码")
            return
        }
        if (clean == _state.value.myDeviceId) {
            emitNotice("不能与本机自己的设备 ID 配对")
            return
        }
        ensureConnected()
        if (peers.containsKey(clean)) {
            selectPeer(clean)
            return
        }
        sendWs(P2pWsEnvelope(type = "pair-request", to = clean, via = via))
        emitNotice("已向设备 $clean 发起配对请求")
    }

    fun sendTextMessage(text: String) {
        val trimmed = text.trim()
        if (trimmed.isEmpty()) return
        val targets = activeTargetPeers()
        if (targets.isEmpty()) {
            emitNotice("请先扫码或输入 6 位设备 ID 配对至少一台设备")
            return
        }
        val isPrivate = _state.value.selectedPeerId != "all"
        val payload = P2pControlPayload(
            kind = "text",
            cid = newControlId(),
            isPrivate = isPrivate,
            text = trimmed,
        )
        targets.forEach { holder ->
            sendControlToPeer(holder, payload)
        }
        appendChatItem(
            P2pChatItemUi(
                id = UUID.randomUUID().toString(),
                peerId = if (isPrivate) targets.first().peerId else "all",
                peerNickname = if (isPrivate) targets.first().nickname else "全部已连设备 (${targets.size})",
                outgoing = true,
                isFile = false,
                text = trimmed,
                status = "done",
            ),
        )
    }

    fun sendFiles(files: List<PickedLocalFile>) {
        val targets = activeTargetPeers()
        if (targets.isEmpty()) {
            emitNotice("请先连接至少一台设备后再发送文件")
            return
        }
        val isPrivate = _state.value.selectedPeerId != "all"
        for (picked in files) {
            for (holder in targets) {
                val txId = "tx_${System.currentTimeMillis()}_${UUID.randomUUID().toString().take(6)}"
                val totalChunks = if (picked.size == 0L) 0 else max(1, ceil(picked.size.toDouble() / P2pProtocol.CHUNK_SIZE).toInt())
                val session = OutgoingFileSession(
                    transferId = txId,
                    targetPeerId = holder.peerId,
                    picked = picked,
                    totalChunks = totalChunks,
                )
                outgoingFiles[txId] = session
                appendChatItem(
                    P2pChatItemUi(
                        id = txId,
                        peerId = holder.peerId,
                        peerNickname = holder.nickname,
                        outgoing = true,
                        isFile = true,
                        fileName = picked.name,
                        fileSize = picked.size,
                        fileMime = picked.mimeType,
                        transferId = txId,
                        progressPercent = 0,
                        status = "awaiting_confirm",
                    ),
                )
                sendControlToPeer(
                    holder,
                    P2pControlPayload(
                        kind = "file-offer",
                        cid = newControlId(),
                        isPrivate = isPrivate,
                        transferId = txId,
                        name = picked.name,
                        size = picked.size,
                        mime = picked.mimeType,
                        totalChunks = totalChunks,
                    ),
                )
            }
        }
    }

    fun acceptIncomingFile(transferId: String) {
        val tr = incomingFiles[transferId] ?: return
        if (tr.accepted) return
        val holder = peers[tr.fromPeerId] ?: run {
            updateTransferItem(transferId) { it.copy(status = "error", speedLabel = "对方已离线") }
            return
        }
        tr.accepted = true
        tr.startedNs = System.nanoTime()
        updateTransferItem(transferId) { it.copy(status = "streaming", progressPercent = 0) }
        sendControlToPeer(holder, P2pControlPayload(kind = "file-accept", cid = newControlId(), transferId = transferId))
        if (tr.totalChunks == 0) {
            finalizeIncomingFile(tr)
        }
    }

    fun rejectIncomingFile(transferId: String) {
        val tr = incomingFiles.remove(transferId) ?: return
        runCatching { tr.stagingFile.delete() }
        peers[tr.fromPeerId]?.let { holder ->
            sendControlToPeer(holder, P2pControlPayload(kind = "file-reject", cid = newControlId(), transferId = transferId))
        }
        updateTransferItem(transferId) { it.copy(status = "rejected", speedLabel = "") }
    }

    fun cancelTransfer(transferId: String) {
        outgoingFiles.remove(transferId)?.let { out ->
            out.cancelled = true
            out.job?.cancel()
            peers[out.targetPeerId]?.let { holder ->
                sendControlToPeer(holder, P2pControlPayload(kind = "file-cancel", cid = newControlId(), transferId = transferId))
            }
            updateTransferItem(transferId) { it.copy(status = "rejected", speedLabel = "已取消") }
            return
        }
        incomingFiles.remove(transferId)?.let { inc ->
            runCatching { inc.stagingFile.delete() }
            peers[inc.fromPeerId]?.let { holder ->
                sendControlToPeer(
                    holder,
                    P2pControlPayload(kind = "file-reject", cid = newControlId(), transferId = transferId, midTransfer = true),
                )
            }
            updateTransferItem(transferId) { it.copy(status = "rejected", speedLabel = "已取消") }
        }
    }

    private fun openWebSocket() {
        reconnectJob?.cancel()
        val snap = _state.value
        _state.update { it.copy(status = P2pConnectionStatus.CONNECTING) }

        val wsUrl = client.buildWebSocketUrl(
            deviceId = snap.myDeviceId,
            token = sessionToken,
            nickname = snap.myNickname,
            discoverable = snap.discoverable,
            autoPair = snap.discoverable,
        )
        val req = Request.Builder()
            .url(wsUrl)
            .header("Origin", client.serverUrl)
            .build()

        ws = client.okHttp.newWebSocket(
            req,
            object : WebSocketListener() {
                override fun onOpen(webSocket: WebSocket, response: Response) {
                    _state.update { it.copy(status = P2pConnectionStatus.CONNECTED) }
                    startHeartbeat(webSocket)
                }

                override fun onMessage(webSocket: WebSocket, text: String) {
                    handleWsText(text)
                }

                override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
                    webSocket.close(code, reason)
                }

                override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
                    if (ws === webSocket) {
                        onSocketLost()
                    }
                }

                override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
                    if (ws === webSocket) {
                        onSocketLost()
                    }
                }
            },
        )
    }

    private fun startHeartbeat(activeSocket: WebSocket) {
        heartbeatJob?.cancel()
        heartbeatJob = scope.launch {
            while (isActive && ws === activeSocket) {
                delay(22_000L)
                if (ws === activeSocket) {
                    runCatching { activeSocket.send("""{"type":"ping"}""") }
                }
            }
        }
    }

    private fun onSocketLost() {
        heartbeatJob?.cancel()
        _state.update { it.copy(status = P2pConnectionStatus.DISCONNECTED) }
        if (wantedConnected) {
            reconnectJob?.cancel()
            reconnectJob = scope.launch {
                delay(2500L)
                if (wantedConnected && _state.value.status == P2pConnectionStatus.DISCONNECTED) {
                    openWebSocket()
                }
            }
        }
    }

    private fun handleWsText(rawJson: String) {
        val env = runCatching { json.decodeFromString<P2pWsEnvelope>(rawJson) }.getOrNull() ?: return
        when (env.type) {
            "welcome" -> {
                val assignedId = env.id?.takeIf { it.isNotBlank() } ?: _state.value.myDeviceId
                env.pairedPeers.forEach { p ->
                    ensurePeerHolder(p.id, p.nickname)
                }
                _state.update {
                    it.copy(
                        status = P2pConnectionStatus.CONNECTED,
                        myDeviceId = assignedId,
                        pairQrUrl = client.buildP2pPairUrl(assignedId),
                        lanPeers = env.lanPeers.filterNot { lp -> lp.id == assignedId },
                    )
                }
                syncPeersToUi()
            }

            "lan-peers" -> {
                val myId = _state.value.myDeviceId
                _state.update { it.copy(lanPeers = env.lanPeers.filterNot { lp -> lp.id == myId }) }
            }

            "pair-incoming" -> {
                val fromId = env.from ?: return
                val nick = env.nickname.orEmpty().ifBlank { "Peer-${fromId.takeLast(2)}" }
                ensurePeerHolder(fromId, nick)
                // Accept reciprocal pair automatically just like Web /p2p
                sendWs(P2pWsEnvelope(type = "pair-request", to = fromId, via = env.via ?: "accept", silent = true))
                syncPeersToUi()
                if (_state.value.pairedPeers.size == 1) {
                    selectPeer(fromId)
                }
            }

            "pair-ready" -> {
                val peerId = env.from ?: env.id ?: return
                val nick = env.nickname.orEmpty().ifBlank { "Peer-${peerId.takeLast(2)}" }
                val holder = ensurePeerHolder(peerId, nick)
                syncPeersToUi()
                if (_state.value.pairedPeers.size == 1) {
                    selectPeer(peerId)
                }
                // Deterministic WebRTC initiator so only one side starts initial offer
                if (_state.value.myDeviceId < peerId) {
                    scope.launch { startWebRtc(holder, initiator = true) }
                }
            }

            "pair-error" -> {
                emitNotice(env.error ?: "设备配对失败，请确认对方在线")
            }

            "peer-profile" -> {
                val fromId = env.from ?: return
                val nick = env.nickname ?: return
                peers[fromId]?.nickname = nick
                syncPeersToUi()
            }

            "peer-left", "peer-unpaired" -> {
                val fromId = env.from ?: return
                peers.remove(fromId)?.let { closePeerRtc(it) }
                syncPeersToUi()
            }

            "signal" -> {
                val fromId = env.from ?: return
                val sigEl = env.signal ?: return
                val sig = runCatching { json.decodeFromJsonElement<P2pSignalPayload>(sigEl) }.getOrNull() ?: return
                val holder = ensurePeerHolder(fromId, env.nickname.orEmpty().ifBlank { "Peer-${fromId.takeLast(2)}" })
                scope.launch { handleWebRtcSignal(holder, sig) }
            }

            "relay-data" -> {
                val fromId = env.from ?: return
                val payEl = env.payload ?: return
                val payload = runCatching { json.decodeFromJsonElement<P2pControlPayload>(payEl) }.getOrNull() ?: return
                handlePeerPayload(fromId, payload)
            }
        }
    }

    // ================= WebRTC DataChannel (W3C Perfect Negotiation) =================

    private fun iceServers(): List<PeerConnection.IceServer> = listOf(
        PeerConnection.IceServer.builder("stun:stun.cloudflare.com:3478").createIceServer(),
        PeerConnection.IceServer.builder("stun:stun.miwifi.com:3478").createIceServer(),
        PeerConnection.IceServer.builder("stun:stun.l.google.com:19302").createIceServer(),
    )

    private suspend fun startWebRtc(holder: PeerRtcHolder, initiator: Boolean) {
        val factory = rtcFactory ?: return
        closePeerRtc(holder)

        val rtcConfig = PeerConnection.RTCConfiguration(iceServers()).apply {
            sdpSemantics = PeerConnection.SdpSemantics.UNIFIED_PLAN
        }

        val pc = factory.createPeerConnection(
            rtcConfig,
            object : PeerConnection.Observer {
                override fun onIceCandidate(candidate: IceCandidate?) {
                    if (candidate != null) {
                        val sig = P2pSignalPayload(
                            candidate = P2pIceCandidatePayload(
                                candidate = candidate.sdp,
                                sdpMid = candidate.sdpMid,
                                sdpMLineIndex = candidate.sdpMLineIndex,
                            ),
                        )
                        sendWs(
                            P2pWsEnvelope(
                                type = "signal",
                                to = holder.peerId,
                                signal = json.encodeToJsonElement(sig),
                            ),
                        )
                    }
                }

                override fun onDataChannel(dc: DataChannel?) {
                    if (dc != null) bindDataChannel(holder, dc)
                }

                override fun onIceConnectionChange(newState: PeerConnection.IceConnectionState?) {
                    if (newState == PeerConnection.IceConnectionState.DISCONNECTED ||
                        newState == PeerConnection.IceConnectionState.FAILED ||
                        newState == PeerConnection.IceConnectionState.CLOSED
                    ) {
                        syncPeersToUi()
                    }
                }

                override fun onSignalingChange(p0: PeerConnection.SignalingState?) {}
                override fun onIceConnectionReceivingChange(p0: Boolean) {}
                override fun onIceGatheringChange(p0: PeerConnection.IceGatheringState?) {}
                override fun onIceCandidatesRemoved(p0: Array<out IceCandidate>?) {}
                override fun onAddStream(p0: org.webrtc.MediaStream?) {}
                override fun onRemoveStream(p0: org.webrtc.MediaStream?) {}
                override fun onRenegotiationNeeded() {}
                override fun onAddTrack(p0: RtpReceiver?, p1: Array<out org.webrtc.MediaStream>?) {}
            },
        ) ?: return

        holder.pc = pc
        holder.remoteDescSet = false
        holder.pendingIce.clear()

        if (initiator) {
            val init = DataChannel.Init().apply { ordered = true }
            val dc = pc.createDataChannel(P2pProtocol.DATA_CHANNEL_LABEL, init)
            bindDataChannel(holder, dc)
            holder.makingOffer = true
            try {
                val offer = pc.createOfferAwait()
                pc.setLocalDescriptionAwait(offer)
                val local = pc.localDescription ?: offer
                val sig = P2pSignalPayload(
                    sdp = P2pSdpPayload(type = local.type.canonicalForm(), sdp = local.description),
                )
                sendWs(P2pWsEnvelope(type = "signal", to = holder.peerId, signal = json.encodeToJsonElement(sig)))
            } catch (_: Exception) {
                // Falls back gracefully to WebSocket relay
            } finally {
                holder.makingOffer = false
            }
        }
    }

    private fun bindDataChannel(holder: PeerRtcHolder, dc: DataChannel) {
        holder.dc = dc
        dc.registerObserver(
            object : DataChannel.Observer {
                override fun onBufferedAmountChange(previousAmount: Long) {}

                override fun onStateChange() {
                    syncPeersToUi()
                }

                override fun onMessage(buffer: DataChannel.Buffer?) {
                    if (buffer == null) return
                    val bb = buffer.data
                    val bytes = ByteArray(bb.remaining())
                    bb.get(bytes)
                    if (buffer.binary) {
                        when (val unpacked = P2pProtocol.unpackBinaryChunkFrame(bytes)) {
                            is UnpackedP2pFrame.Single ->
                                ingestChunk(holder.peerId, unpacked.transferId, unpacked.index, unpacked.bytes)
                            is UnpackedP2pFrame.Batch ->
                                unpacked.chunks.forEachIndexed { offset, slice ->
                                    ingestChunk(holder.peerId, unpacked.transferId, unpacked.startIndex + offset, slice)
                                }
                            null -> Unit
                        }
                    } else {
                        val txt = bytes.decodeToString()
                        runCatching { json.decodeFromString<P2pControlPayload>(txt) }.getOrNull()?.let {
                            handlePeerPayload(holder.peerId, it)
                        }
                    }
                }
            },
        )
    }

    private suspend fun handleWebRtcSignal(holder: PeerRtcHolder, sig: P2pSignalPayload) {
        if (rtcFactory == null) return
        val polite = _state.value.myDeviceId > holder.peerId
        try {
            val sdp = sig.sdp
            if (sdp != null) {
                val isOffer = sdp.type.equals("offer", ignoreCase = true)
                if (isOffer) {
                    val curPc = holder.pc
                    if (curPc == null) {
                        startWebRtc(holder, initiator = false)
                    } else {
                        val collision = holder.makingOffer || curPc.signalingState() != PeerConnection.SignalingState.STABLE
                        holder.ignoreOffer = !polite && collision
                        if (holder.ignoreOffer) return
                        if (collision) {
                            startWebRtc(holder, initiator = false)
                        }
                    }
                    val activePc = holder.pc ?: return
                    activePc.setRemoteDescriptionAwait(SessionDescription(SessionDescription.Type.OFFER, sdp.sdp))
                    holder.remoteDescSet = true
                    flushPendingIce(holder, activePc)
                    val answer = activePc.createAnswerAwait()
                    activePc.setLocalDescriptionAwait(answer)
                    val local = activePc.localDescription ?: answer
                    val ansSig = P2pSignalPayload(
                        sdp = P2pSdpPayload(type = local.type.canonicalForm(), sdp = local.description),
                    )
                    sendWs(P2pWsEnvelope(type = "signal", to = holder.peerId, signal = json.encodeToJsonElement(ansSig)))
                } else {
                    val activePc = holder.pc ?: return
                    activePc.setRemoteDescriptionAwait(SessionDescription(SessionDescription.Type.ANSWER, sdp.sdp))
                    holder.remoteDescSet = true
                    flushPendingIce(holder, activePc)
                }
            } else if (sig.candidate != null) {
                if (holder.ignoreOffer) return
                val cand = sig.candidate!!
                val activePc = holder.pc
                if (activePc == null || !holder.remoteDescSet) {
                    if (holder.pendingIce.size < 64) holder.pendingIce.add(cand)
                } else {
                    activePc.addIceCandidate(IceCandidate(cand.sdpMid ?: "", cand.sdpMLineIndex ?: 0, cand.candidate))
                }
            }
        } catch (_: Exception) {
            // Relay fallback remains active at all times
        }
    }

    private fun flushPendingIce(holder: PeerRtcHolder, pc: PeerConnection) {
        val copy = ArrayList(holder.pendingIce)
        holder.pendingIce.clear()
        for (c in copy) {
            runCatching {
                pc.addIceCandidate(IceCandidate(c.sdpMid ?: "", c.sdpMLineIndex ?: 0, c.candidate))
            }
        }
    }

    // ================= Control & Binary Streaming =================

    private fun handlePeerPayload(fromPeerId: String, payload: P2pControlPayload) {
        if (!payload.cid.isNullOrBlank() && payload.kind != "file-chunk") {
            val key = "$fromPeerId:${payload.cid}"
            synchronized(seenControlIds) {
                if (!seenControlIds.add(key)) return
                if (seenControlIds.size > 500) {
                    val first = seenControlIds.iterator().next()
                    seenControlIds.remove(first)
                }
            }
        }

        val holder = ensurePeerHolder(fromPeerId, peers[fromPeerId]?.nickname ?: "Peer-${fromPeerId.takeLast(2)}")
        syncPeersToUi()

        when (payload.kind) {
            "text" -> {
                val msg = payload.text.orEmpty()
                if (msg.isNotEmpty()) {
                    appendChatItem(
                        P2pChatItemUi(
                            id = UUID.randomUUID().toString(),
                            peerId = fromPeerId,
                            peerNickname = holder.nickname,
                            outgoing = false,
                            isFile = false,
                            text = msg,
                            status = "done",
                        ),
                    )
                }
            }

            "file-offer" -> {
                val txId = P2pProtocol.sanitizeTransferId(payload.transferId)
                if (txId.isEmpty() || incomingFiles.containsKey(txId)) return
                val fName = payload.name?.takeIf { it.isNotBlank() } ?: "unnamed_file"
                val fSize = (payload.size ?: 0L).coerceAtLeast(0L)
                val fMime = payload.mime.orEmpty().ifBlank { "application/octet-stream" }
                val totalChunks = if (fSize == 0L) 0 else max(1, payload.totalChunks ?: ceil(fSize.toDouble() / P2pProtocol.CHUNK_SIZE).toInt())

                val stageDir = File(appContext.cacheDir, "p2p_staging").apply { mkdirs() }
                val stageFile = File(stageDir, "${txId}.part")
                val autoAccept = !_state.value.confirmBeforeReceive

                val tr = IncomingFileSession(
                    transferId = txId,
                    fromPeerId = fromPeerId,
                    fromNickname = holder.nickname,
                    fileName = fName,
                    fileSize = fSize,
                    mimeType = fMime,
                    totalChunks = totalChunks,
                    stagingFile = stageFile,
                ).apply {
                    accepted = autoAccept
                }
                incomingFiles[txId] = tr

                appendChatItem(
                    P2pChatItemUi(
                        id = txId,
                        peerId = fromPeerId,
                        peerNickname = holder.nickname,
                        outgoing = false,
                        isFile = true,
                        fileName = fName,
                        fileSize = fSize,
                        fileMime = fMime,
                        transferId = txId,
                        progressPercent = 0,
                        status = if (autoAccept) "streaming" else "awaiting_confirm",
                    ),
                )

                if (autoAccept) {
                    sendControlToPeer(holder, P2pControlPayload(kind = "file-accept", cid = newControlId(), transferId = txId))
                    if (totalChunks == 0) finalizeIncomingFile(tr)
                }
            }

            "file-accept" -> {
                val txId = P2pProtocol.sanitizeTransferId(payload.transferId)
                val out = outgoingFiles[txId] ?: return
                if (out.streamingStarted || out.cancelled) return
                out.streamingStarted = true
                out.job = scope.launch { streamOutgoingFile(out, holder) }
            }

            "file-reject", "file-cancel" -> {
                val txId = P2pProtocol.sanitizeTransferId(payload.transferId)
                outgoingFiles.remove(txId)?.let {
                    it.cancelled = true
                    it.job?.cancel()
                }
                incomingFiles.remove(txId)?.let {
                    runCatching { it.stagingFile.delete() }
                }
                updateTransferItem(txId) { it.copy(status = "rejected", speedLabel = "") }
            }

            "file-chunk" -> {
                val txId = P2pProtocol.sanitizeTransferId(payload.transferId)
                val idx = payload.index ?: return
                val b64 = payload.data ?: return
                val bytes = runCatching { Base64.decode(b64, Base64.DEFAULT) }.getOrNull() ?: return
                ingestChunk(fromPeerId, txId, idx, bytes)
            }

            "file-end" -> {
                val txId = P2pProtocol.sanitizeTransferId(payload.transferId)
                val tr = incomingFiles[txId] ?: return
                tr.eofSeen = true
                if (tr.receivedChunks >= tr.totalChunks) {
                    finalizeIncomingFile(tr)
                } else {
                    val missing = ArrayList<Int>()
                    for (i in 0 until tr.totalChunks) {
                        if (!tr.receivedBitmap[i]) {
                            missing.add(i)
                            if (missing.size >= 24) break
                        }
                    }
                    if (missing.isNotEmpty()) {
                        sendControlToPeer(
                            holder,
                            P2pControlPayload(kind = "file-nack", cid = newControlId(), transferId = txId, missing = missing),
                        )
                    }
                }
            }

            "file-nack" -> {
                val txId = P2pProtocol.sanitizeTransferId(payload.transferId)
                val out = outgoingFiles[txId] ?: return
                val missing = payload.missing.orEmpty()
                if (missing.isNotEmpty()) {
                    scope.launch {
                        for (idx in missing) {
                            if (out.cancelled || idx < 0 || idx >= out.totalChunks) continue
                            val off = idx.toLong() * P2pProtocol.CHUNK_SIZE
                            val len = min(P2pProtocol.CHUNK_SIZE.toLong(), out.picked.size - off).toInt()
                            val bytes = AndroidFileHelper.readUriRange(appContext, out.picked.uri, off, len)
                            sendRelayChunk(holder.peerId, txId, idx, bytes)
                        }
                        sendControlToPeer(
                            holder,
                            P2pControlPayload(kind = "file-end", cid = newControlId(), transferId = txId, totalChunks = out.totalChunks),
                        )
                    }
                }
            }

            "file-ack" -> {
                val txId = P2pProtocol.sanitizeTransferId(payload.transferId)
                val out = outgoingFiles[txId] ?: return
                val acked = payload.receivedChunks ?: 0
                if (acked >= out.totalChunks && out.totalChunks > 0) {
                    outgoingFiles.remove(txId)
                    updateTransferItem(txId) { it.copy(status = "done", progressPercent = 100, speedLabel = "") }
                }
            }
        }
    }

    private suspend fun streamOutgoingFile(out: OutgoingFileSession, holder: PeerRtcHolder) {
        updateTransferItem(out.transferId) { it.copy(status = "streaming", progressPercent = 0) }
        val startedNs = System.nanoTime()
        var sentBytes = 0L
        var lastUiMs = 0L

        try {
            for (idx in 0 until out.totalChunks) {
                if (out.cancelled) return
                val off = idx.toLong() * P2pProtocol.CHUNK_SIZE
                val len = min(P2pProtocol.CHUNK_SIZE.toLong(), out.picked.size - off).toInt()
                val slice = AndroidFileHelper.readUriRange(appContext, out.picked.uri, off, len)

                val dc = holder.dc
                var sentViaWebRtc = false
                if (dc != null && dc.state() == DataChannel.State.OPEN) {
                    while (!out.cancelled && dc.state() == DataChannel.State.OPEN && dc.bufferedAmount() > P2pProtocol.WEBRTC_HIGH_WATER) {
                        delay(10L)
                    }
                    if (dc.state() == DataChannel.State.OPEN) {
                        val frame = P2pProtocol.packBinaryChunkFrame(out.transferId, idx, slice)
                        sentViaWebRtc = runCatching {
                            dc.send(DataChannel.Buffer(ByteBuffer.wrap(frame), true))
                        }.getOrDefault(false)
                    }
                }
                if (!sentViaWebRtc) {
                    sendRelayChunk(holder.peerId, out.transferId, idx, slice)
                }

                sentBytes += slice.size
                val nowMs = System.currentTimeMillis()
                if (idx == 0 || idx == out.totalChunks - 1 || nowMs - lastUiMs >= 80L) {
                    lastUiMs = nowMs
                    val elapsedSec = max(0.05, (System.nanoTime() - startedNs) / 1_000_000_000.0)
                    val speed = "${AndroidFileHelper.formatBytes((sentBytes / elapsedSec).toLong())}/s"
                    val pct = ((sentBytes * 100L) / max(1L, out.picked.size)).toInt().coerceIn(0, 99)
                    updateTransferItem(out.transferId) {
                        it.copy(status = "streaming", progressPercent = pct, speedLabel = speed)
                    }
                }
            }

            val eof = P2pControlPayload(
                kind = "file-end",
                cid = newControlId(),
                transferId = out.transferId,
                totalChunks = out.totalChunks,
            )
            sendControlToPeer(holder, eof)
            val elapsedSec = max(0.05, (System.nanoTime() - startedNs) / 1_000_000_000.0)
            val avgSpeed = "${AndroidFileHelper.formatBytes((out.picked.size / elapsedSec).toLong())}/s"
            outgoingFiles.remove(out.transferId)
            updateTransferItem(out.transferId) {
                it.copy(status = "done", progressPercent = 100, speedLabel = avgSpeed)
            }
        } catch (_: Exception) {
            if (!out.cancelled) {
                updateTransferItem(out.transferId) { it.copy(status = "error", speedLabel = "传输中断") }
            }
        }
    }

    private fun ingestChunk(fromPeerId: String, transferId: String, index: Int, bytes: ByteArray) {
        val tr = incomingFiles[transferId] ?: return
        if (!tr.accepted || tr.finalized || tr.fromPeerId != fromPeerId) return
        if (index < 0 || index >= tr.totalChunks) return

        synchronized(tr) {
            if (tr.receivedBitmap[index] || tr.finalized) return
            RandomAccessFile(tr.stagingFile, "rw").use { raf ->
                raf.seek(index.toLong() * P2pProtocol.CHUNK_SIZE)
                raf.write(bytes)
            }
            tr.receivedBitmap[index] = true
            tr.receivedChunks++
            tr.receivedBytes = min(tr.fileSize, tr.receivedBytes + bytes.size)
        }

        val holder = peers[fromPeerId]
        if (holder != null && (tr.receivedChunks == 1 || tr.receivedChunks % P2pProtocol.ACK_EVERY_CHUNKS == 0 || tr.receivedChunks == tr.totalChunks)) {
            sendControlToPeer(
                holder,
                P2pControlPayload(
                    kind = "file-ack",
                    transferId = transferId,
                    receivedChunks = tr.receivedChunks,
                ),
            )
        }

        val nowMs = System.currentTimeMillis()
        if (tr.receivedChunks == 1 || tr.receivedChunks == tr.totalChunks || nowMs - tr.lastUiMs >= 80L) {
            tr.lastUiMs = nowMs
            val elapsedSec = max(0.05, (System.nanoTime() - tr.startedNs) / 1_000_000_000.0)
            val speed = "${AndroidFileHelper.formatBytes((tr.receivedBytes / elapsedSec).toLong())}/s"
            val pct = if (tr.fileSize > 0L) {
                ((tr.receivedBytes * 100L) / tr.fileSize).toInt().coerceIn(0, 99)
            } else {
                100
            }
            updateTransferItem(transferId) {
                it.copy(status = "streaming", progressPercent = pct, speedLabel = speed)
            }
        }

        if (tr.receivedChunks >= tr.totalChunks) {
            finalizeIncomingFile(tr)
        }
    }

    private fun finalizeIncomingFile(tr: IncomingFileSession) {
        synchronized(tr) {
            if (tr.finalized) return
            tr.finalized = true
        }
        incomingFiles.remove(tr.transferId)
        scope.launch {
            try {
                val saved = AndroidFileHelper.saveToSystemDownloads(
                    context = appContext,
                    fileName = tr.fileName,
                    mimeType = tr.mimeType,
                ) { out ->
                    if (!tr.stagingFile.exists()) {
                        0L
                    } else {
                        tr.stagingFile.inputStream().use { ins ->
                            val buf = ByteArray(256 * 1024)
                            var copied = 0L
                            while (true) {
                                val n = ins.read(buf)
                                if (n < 0) break
                                if (n > 0) {
                                    out.write(buf, 0, n)
                                    copied += n
                                }
                            }
                            copied
                        }
                    }
                }
                runCatching { tr.stagingFile.delete() }
                val elapsedSec = max(0.05, (System.nanoTime() - tr.startedNs) / 1_000_000_000.0)
                val avgSpeed = "${AndroidFileHelper.formatBytes((tr.fileSize / elapsedSec).toLong())}/s"
                updateTransferItem(tr.transferId) {
                    it.copy(status = "done", progressPercent = 100, speedLabel = avgSpeed, savedUri = saved.uri)
                }
                emitNotice("已接收并保存至 Downloads/DropRelay/${saved.displayName}")
            } catch (e: Exception) {
                updateTransferItem(tr.transferId) {
                    it.copy(status = "error", speedLabel = e.message ?: "保存失败")
                }
            }
        }
    }

    private fun sendRelayChunk(toPeerId: String, transferId: String, index: Int, slice: ByteArray) {
        val payload = P2pControlPayload(
            kind = "file-chunk",
            transferId = transferId,
            index = index,
            data = Base64.encodeToString(slice, Base64.NO_WRAP),
            byteLen = slice.size,
        )
        sendWs(P2pWsEnvelope(type = "relay-data", to = toPeerId, payload = json.encodeToJsonElement(payload)))
    }

    private fun sendControlToPeer(holder: PeerRtcHolder, payload: P2pControlPayload) {
        val encodedJson = json.encodeToString(payload)
        val dc = holder.dc
        if (dc != null && dc.state() == DataChannel.State.OPEN) {
            runCatching {
                dc.send(DataChannel.Buffer(ByteBuffer.wrap(encodedJson.encodeToByteArray()), false))
            }
        }
        sendWs(
            P2pWsEnvelope(
                type = "relay-data",
                to = holder.peerId,
                payload = json.encodeToJsonElement(payload),
            ),
        )
    }

    private fun sendWs(envelope: P2pWsEnvelope): Boolean =
        runCatching { ws?.send(json.encodeToString(envelope)) ?: false }.getOrDefault(false)

    private fun activeTargetPeers(): List<PeerRtcHolder> {
        val sel = _state.value.selectedPeerId
        return if (sel == "all") {
            peers.values.sortedBy { it.peerId }
        } else {
            listOfNotNull(peers[sel])
        }
    }

    private fun ensurePeerHolder(peerId: String, nickname: String): PeerRtcHolder =
        peers.compute(peerId) { _, existing ->
            if (existing != null) {
                if (nickname.isNotBlank()) existing.nickname = nickname
                existing
            } else {
                PeerRtcHolder(peerId, nickname.ifBlank { "Peer-${peerId.takeLast(2)}" })
            }
        }!!

    private fun syncPeersToUi() {
        val uiList = peers.values
            .sortedBy { it.peerId }
            .map { h ->
                val isRtc = h.dc?.state() == DataChannel.State.OPEN
                P2pPairedPeerUi(
                    id = h.peerId,
                    nickname = h.nickname,
                    transport = if (isRtc) "webrtc" else "relay",
                )
            }
        _state.update { cur ->
            val nextSel = if (cur.selectedPeerId != "all" && uiList.none { it.id == cur.selectedPeerId }) {
                "all"
            } else {
                cur.selectedPeerId
            }
            cur.copy(pairedPeers = uiList, selectedPeerId = nextSel)
        }
    }

    private fun appendChatItem(item: P2pChatItemUi) {
        _state.update { it.copy(messages = (it.messages + item).takeLast(200)) }
    }

    private fun updateTransferItem(transferId: String, transform: (P2pChatItemUi) -> P2pChatItemUi) {
        _state.update { cur ->
            cur.copy(
                messages = cur.messages.map { msg ->
                    if (msg.transferId == transferId) transform(msg) else msg
                },
            )
        }
    }

    private fun emitNotice(msg: String) {
        _state.update { it.copy(lastNotice = msg) }
    }

    private fun closePeerRtc(holder: PeerRtcHolder) {
        runCatching { holder.dc?.close() }
        runCatching { holder.pc?.close() }
        holder.dc = null
        holder.pc = null
    }

    private fun closeAllRtc() {
        peers.values.forEach { closePeerRtc(it) }
    }

    private fun newControlId(): String = "c_${System.currentTimeMillis()}_${UUID.randomUUID().toString().take(6)}"

    fun shutdown() {
        wantedConnected = false
        heartbeatJob?.cancel()
        reconnectJob?.cancel()
        closeAllRtc()
        ws?.close(1000, "shutdown")
    }
}

private suspend fun PeerConnection.createOfferAwait(): SessionDescription = suspendCoroutine { cont ->
    createOffer(
        object : SdpObserver {
            override fun onCreateSuccess(desc: SessionDescription?) {
                if (desc != null) cont.resume(desc)
                else cont.resumeWithException(IllegalStateException("Null SDP offer"))
            }
            override fun onCreateFailure(err: String?) = cont.resumeWithException(IllegalStateException(err ?: "createOffer failed"))
            override fun onSetSuccess() {}
            override fun onSetFailure(err: String?) {}
        },
        MediaConstraints(),
    )
}

private suspend fun PeerConnection.createAnswerAwait(): SessionDescription = suspendCoroutine { cont ->
    createAnswer(
        object : SdpObserver {
            override fun onCreateSuccess(desc: SessionDescription?) {
                if (desc != null) cont.resume(desc)
                else cont.resumeWithException(IllegalStateException("Null SDP answer"))
            }
            override fun onCreateFailure(err: String?) = cont.resumeWithException(IllegalStateException(err ?: "createAnswer failed"))
            override fun onSetSuccess() {}
            override fun onSetFailure(err: String?) {}
        },
        MediaConstraints(),
    )
}

private suspend fun PeerConnection.setLocalDescriptionAwait(desc: SessionDescription): Unit = suspendCoroutine { cont ->
    setLocalDescription(
        object : SdpObserver {
            override fun onSetSuccess() = cont.resume(Unit)
            override fun onSetFailure(err: String?) = cont.resumeWithException(IllegalStateException(err ?: "setLocalDescription failed"))
            override fun onCreateSuccess(p0: SessionDescription?) {}
            override fun onCreateFailure(p0: String?) {}
        },
        desc,
    )
}

private suspend fun PeerConnection.setRemoteDescriptionAwait(desc: SessionDescription): Unit = suspendCoroutine { cont ->
    setRemoteDescription(
        object : SdpObserver {
            override fun onSetSuccess() = cont.resume(Unit)
            override fun onSetFailure(err: String?) = cont.resumeWithException(IllegalStateException(err ?: "setRemoteDescription failed"))
            override fun onCreateSuccess(p0: SessionDescription?) {}
            override fun onCreateFailure(p0: String?) {}
        },
        desc,
    )
}

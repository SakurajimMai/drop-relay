package com.droprelay.kit.p2p

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.security.SecureRandom

@Serializable
data class P2pPeerInfo(
    val id: String,
    val nickname: String,
)

@Serializable
data class P2pWsEnvelope(
    val type: String,
    val id: String? = null,
    val to: String? = null,
    val from: String? = null,
    val via: String? = null,
    val silent: Boolean? = null,
    val discoverable: Boolean? = null,
    @SerialName("auto_pair") val autoPair: Boolean? = null,
    val nickname: String? = null,
    @SerialName("lan_peers") val lanPeers: List<P2pPeerInfo> = emptyList(),
    @SerialName("paired_peers") val pairedPeers: List<P2pPeerInfo> = emptyList(),
    @SerialName("lan_ips") val lanIps: List<String> = emptyList(),
    val signal: JsonElement? = null,
    val payload: JsonElement? = null,
    val error: String? = null,
)

@Serializable
data class P2pSdpPayload(
    val type: String,
    val sdp: String,
)

@Serializable
data class P2pIceCandidatePayload(
    val candidate: String,
    val sdpMid: String? = null,
    val sdpMLineIndex: Int? = null,
)

@Serializable
data class P2pSignalPayload(
    val sdp: P2pSdpPayload? = null,
    val candidate: P2pIceCandidatePayload? = null,
)

@Serializable
data class P2pControlPayload(
    val kind: String,
    @SerialName("_cid") val cid: String? = null,
    val isPrivate: Boolean = false,
    val text: String? = null,
    val transferId: String? = null,
    val name: String? = null,
    val size: Long? = null,
    val mime: String? = null,
    val totalChunks: Int? = null,
    val index: Int? = null,
    val data: String? = null,
    val byteLen: Int? = null,
    val receivedChunks: Int? = null,
    val missing: List<Int>? = null,
    val midTransfer: Boolean? = null,
)

sealed interface UnpackedP2pFrame {
    val transferId: String

    data class Single(
        override val transferId: String,
        val index: Int,
        val bytes: ByteArray,
    ) : UnpackedP2pFrame

    data class Batch(
        override val transferId: String,
        val startIndex: Int,
        val chunks: List<ByteArray>,
    ) : UnpackedP2pFrame
}

/**
 * Wire-compatible P2P framing & nickname utilities matching `web/static/js/p2p.js`:
 * - 60 KiB (`61,440` B) chunk size safely below cross-browser 64 KiB SCTP limit & 256 KiB WS limit.
 * - Binary frame v1: `[0x44 ('D'), 0x52 ('R'), 0x01, idLen, uint32BE(chunkIndex), ...idBytes, ...payload]`
 * - Binary super-frame v2: `[0x44, 0x52, 0x02, idLen, uint32BE(startIdx), count, uint16BE(stride), ...idBytes, ...payload]`
 */
object P2pProtocol {
    const val DATA_CHANNEL_LABEL = "vitoolbox-p2p"
    const val CHUNK_SIZE = 60 * 1024 // 61,440 bytes
    const val WEBRTC_HIGH_WATER = 1536 * 1024L // 1.5 MiB
    const val WEBRTC_LOW_WATER = 512 * 1024L // 512 KiB
    const val ACK_EVERY_CHUNKS = 32

    private const val BIN_MAGIC_0: Byte = 0x44 // 'D'
    private const val BIN_MAGIC_1: Byte = 0x52 // 'R'
    private const val BIN_VERSION: Byte = 0x01
    private const val BIN_VERSION_BATCH: Byte = 0x02

    private val ADJECTIVES = arrayOf("Swift", "Nova", "Orbit", "Lunar", "Sonic", "Solar", "Cyber", "Apex")
    private val NOUNS = arrayOf("Falcon", "Dolphin", "Craft", "Rover", "Node", "Spark", "Lynx", "Ark")
    private val rng = SecureRandom()

    fun generateEnglishNickname(): String {
        val adj = ADJECTIVES[rng.nextInt(ADJECTIVES.size)]
        val noun = NOUNS[rng.nextInt(NOUNS.size)]
        val num = 10 + rng.nextInt(89)
        return "$adj$noun$num"
    }

    fun generateDeviceId(): String = (100_000 + rng.nextInt(900_000)).toString()

    fun generateSessionToken(): String {
        val bytes = ByteArray(16).also { rng.nextBytes(it) }
        return "p2p_" + bytes.joinToString("") { "%02x".format(it) }
    }

    fun sanitizeTransferId(raw: String?): String =
        raw.orEmpty().replace(Regex("[^a-zA-Z0-9_-]"), "").take(64)

    fun packBinaryChunkFrame(transferId: String, chunkIndex: Int, payload: ByteArray, length: Int = payload.size): ByteArray {
        val cleanId = sanitizeTransferId(transferId)
        require(cleanId.isNotEmpty()) { "transferId cannot be empty" }
        val idBytes = cleanId.encodeToByteArray()
        val headerLen = 8 + idBytes.size
        val frame = ByteArray(headerLen + length)
        frame[0] = BIN_MAGIC_0
        frame[1] = BIN_MAGIC_1
        frame[2] = BIN_VERSION
        frame[3] = idBytes.size.toByte()
        ByteBuffer.wrap(frame, 4, 4).order(ByteOrder.BIG_ENDIAN).putInt(chunkIndex)
        System.arraycopy(idBytes, 0, frame, 8, idBytes.size)
        System.arraycopy(payload, 0, frame, headerLen, length)
        return frame
    }

    fun unpackBinaryChunkFrame(frame: ByteArray): UnpackedP2pFrame? {
        if (frame.size < 9) return null
        if (frame[0] != BIN_MAGIC_0 || frame[1] != BIN_MAGIC_1) return null
        val ver = frame[2]
        if (ver != BIN_VERSION && ver != BIN_VERSION_BATCH) return null

        val idLen = frame[3].toInt() and 0xff
        val idOffset = if (ver == BIN_VERSION_BATCH) 11 else 8
        val headerLen = idOffset + idLen
        if (idLen < 1 || idLen > 64 || frame.size < headerLen) return null

        val startIndex = ByteBuffer.wrap(frame, 4, 4).order(ByteOrder.BIG_ENDIAN).int
        if (startIndex < 0) return null

        val rawId = String(frame, idOffset, idLen, Charsets.US_ASCII)
        val transferId = sanitizeTransferId(rawId)
        if (transferId.isEmpty()) return null

        if (ver == BIN_VERSION_BATCH) {
            val count = frame[8].toInt() and 0xff
            val stride = ((frame[9].toInt() and 0xff) shl 8) or (frame[10].toInt() and 0xff)
            if (count < 1 || count > 16 || stride < 1) return null
            val items = ArrayList<ByteArray>(count)
            var pos = headerLen
            for (c in 0 until count) {
                if (pos > frame.size) return null
                val len = if (c == count - 1) (frame.size - pos) else minOf(stride, frame.size - pos)
                items.add(frame.copyOfRange(pos, pos + len))
                pos += len
            }
            return UnpackedP2pFrame.Batch(transferId = transferId, startIndex = startIndex, chunks = items)
        }

        return UnpackedP2pFrame.Single(
            transferId = transferId,
            index = startIndex,
            bytes = frame.copyOfRange(headerLen, frame.size),
        )
    }
}

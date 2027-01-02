package com.droprelay.kit.crypto

import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import java.io.EOFException
import java.io.InputStream
import java.io.OutputStream
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.security.SecureRandom
import java.util.Base64
import javax.crypto.AEADBadTagException
import javax.crypto.Cipher
import javax.crypto.spec.GCMParameterSpec
import javax.crypto.spec.SecretKeySpec
import kotlin.math.ceil
import kotlin.math.max
import kotlin.math.min

@Serializable
data class E2eeFileMeta(
    val id: String = "0",
    val name: String,
    val mime: String = "application/octet-stream",
    val size: Long = 0L,
)

@Serializable
data class E2eeMetadataPayload(
    val v: Int = 1,
    val kind: String,
    val title: String = "",
    val plainSize: Long? = null,
    val files: List<E2eeFileMeta> = emptyList(),
)

data class E2eeKey(
    val keyBytes: ByteArray,
    val keyString: String,
) {
    override fun equals(other: Any?): Boolean {
        if (this === other) return true
        if (other !is E2eeKey) return false
        return keyBytes.contentEquals(other.keyBytes) && keyString == other.keyString
    }

    override fun hashCode(): Int = 31 * keyBytes.contentHashCode() + keyString.hashCode()
}

data class E2eeFileHeader(
    val segPlainSize: Int,
    val baseNonce: ByteArray,
    val plainSize: Long,
    val totalSegments: Int,
    val totalEncryptedSize: Long,
)

class DropRelayE2eeException(val code: String, message: String, cause: Throwable? = null) :
    Exception(message, cause)

/**
 * Bit-for-bit wire-compatible NIST SP 800-38D AES-256-GCM Zero-Knowledge E2EE engine
 * matching DropRelay Web (`web/static/js/e2ee.js` / `ViE2EE`).
 *
 * - Keys live strictly in `#key=<base64url_32B>` URL fragments and never touch server APIs or `/api/qr`.
 * - Metadata envelope: `"DRM1." + base64url(iv12 || AES-256-GCM(json, aad="DRE2EE01:META"))`
 * - Text note envelope: `"DRT1." + base64url(iv12 || AES-256-GCM(utf8, aad="DRE2EE01:TXT"))`
 * - Streaming file container (`DRE2EE01`):
 *   Header (32 B): `"DRE2EE01"` (8 B) | `segPlainSize` uint32_be (4 B, default 4 MiB) | `baseNonce` (12 B) | `plainSize` uint64_be (8 B)
 *   Segment `i`: `AES-256-GCM(key, iv = baseNonce ^ uint32_be(i), plainSlice, aad = "DRE2EE01" || uint32_be(i) || isLastByte)`
 */
object DropRelayE2ee {
    const val FILE_MAGIC_STR = "DRE2EE01"
    private val FILE_MAGIC = FILE_MAGIC_STR.encodeToByteArray()
    const val FILE_HEADER_BYTES = 32
    const val PLAIN_SEG_BYTES = 4 * 1024 * 1024 // 4 MiB per AEAD segment
    const val GCM_TAG_BYTES = 16
    const val GCM_IV_BYTES = 12
    const val ENC_SEG_BYTES = PLAIN_SEG_BYTES + GCM_TAG_BYTES

    private val AAD_META = "DRE2EE01:META".encodeToByteArray()
    private val AAD_TXT = "DRE2EE01:TXT".encodeToByteArray()

    private val rng = SecureRandom()
    private val json = Json {
        ignoreUnknownKeys = true
        encodeDefaults = true
        explicitNulls = false
    }

    fun randomBytes(length: Int): ByteArray = ByteArray(length).also { rng.nextBytes(it) }

    fun generateNonce12(): ByteArray = randomBytes(GCM_IV_BYTES)

    fun bytesToBase64Url(bytes: ByteArray): String =
        Base64.getUrlEncoder().withoutPadding().encodeToString(bytes)

    fun base64UrlToBytes(raw: String): ByteArray {
        val clean = raw.trim().replace('-', '+').replace('_', '/')
        val padded = when (clean.length % 4) {
            0 -> clean
            2 -> "$clean=="
            3 -> "$clean="
            else -> throw DropRelayE2eeException("E2EE_INVALID_BASE64", "Invalid Base64URL key or envelope")
        }
        return try {
            Base64.getDecoder().decode(padded)
        } catch (e: IllegalArgumentException) {
            throw DropRelayE2eeException("E2EE_INVALID_BASE64", "Invalid Base64URL encoding", e)
        }
    }

    fun generateKey(): E2eeKey {
        val raw = randomBytes(32)
        return E2eeKey(keyBytes = raw, keyString = bytesToBase64Url(raw))
    }

    fun extractKeyStringFromHash(hashOrUrl: String): String {
        val raw = hashOrUrl.trim()
        if (raw.isEmpty()) return ""
        val hashIdx = raw.indexOf('#')
        val hashPart = when {
            hashIdx >= 0 -> raw.substring(hashIdx + 1)
            raw.contains("://") || raw.startsWith("/") -> return ""
            else -> raw
        }
        val cleanHash = hashPart.trimStart('/', '?', '#', '&')
        if (cleanHash.contains('=')) {
            for (pair in cleanHash.split('&')) {
                val eq = pair.indexOf('=')
                if (eq > 0) {
                    val k = pair.substring(0, eq).trim()
                    val v = pair.substring(eq + 1).trim()
                    if ((k == "key" || k == "k") && v.isNotEmpty()) {
                        return v
                    }
                }
            }
        }
        if (Regex("^[A-Za-z0-9_-]{42,46}$").matches(cleanHash)) {
            return cleanHash
        }
        return ""
    }

    fun parseKey(rawInput: String?): E2eeKey? {
        val s = rawInput?.trim().orEmpty()
        if (s.isEmpty()) return null
        val candidate = extractKeyStringFromHash(s).ifEmpty { s }
        return try {
            val bytes = base64UrlToBytes(candidate)
            if (bytes.size != 32) null
            else E2eeKey(keyBytes = bytes, keyString = bytesToBase64Url(bytes))
        } catch (_: Exception) {
            null
        }
    }

    fun encryptGcm(keyBytes: ByteArray, iv12: ByteArray, plainBytes: ByteArray, aadBytes: ByteArray): ByteArray {
        require(keyBytes.size == 32) { "AES-256 key must be 32 bytes" }
        require(iv12.size == GCM_IV_BYTES) { "GCM IV must be 12 bytes" }
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, SecretKeySpec(keyBytes, "AES"), GCMParameterSpec(128, iv12))
        if (aadBytes.isNotEmpty()) {
            cipher.updateAAD(aadBytes)
        }
        return cipher.doFinal(plainBytes)
    }

    fun decryptGcm(keyBytes: ByteArray, iv12: ByteArray, cipherWithTag: ByteArray, aadBytes: ByteArray): ByteArray {
        if (keyBytes.size != 32 || iv12.size != GCM_IV_BYTES || cipherWithTag.size < GCM_TAG_BYTES) {
            throw DropRelayE2eeException("E2EE_DECRYPT_FAILED", "Invalid AES-256-GCM parameters or truncated ciphertext")
        }
        return try {
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.DECRYPT_MODE, SecretKeySpec(keyBytes, "AES"), GCMParameterSpec(128, iv12))
            if (aadBytes.isNotEmpty()) {
                cipher.updateAAD(aadBytes)
            }
            cipher.doFinal(cipherWithTag)
        } catch (e: AEADBadTagException) {
            throw DropRelayE2eeException("E2EE_DECRYPT_FAILED", "解密密钥不正确或密文已被篡改", e)
        } catch (e: Exception) {
            throw DropRelayE2eeException("E2EE_DECRYPT_FAILED", "AES-256-GCM 解密失败", e)
        }
    }

    fun encryptMeta(keyBytes: ByteArray, meta: E2eeMetadataPayload): String {
        val iv = generateNonce12()
        val plain = json.encodeToString(meta).encodeToByteArray()
        val enc = encryptGcm(keyBytes, iv, plain, AAD_META)
        val combined = ByteArray(GCM_IV_BYTES + enc.size)
        System.arraycopy(iv, 0, combined, 0, GCM_IV_BYTES)
        System.arraycopy(enc, 0, combined, GCM_IV_BYTES, enc.size)
        return "DRM1." + bytesToBase64Url(combined)
    }

    fun decryptMeta(keyBytes: ByteArray, metaEnvelope: String): E2eeMetadataPayload {
        val s = metaEnvelope.trim()
        if (!s.startsWith("DRM1.")) {
            throw DropRelayE2eeException("E2EE_INVALID_META", "Invalid DRM1 metadata envelope")
        }
        val combined = base64UrlToBytes(s.substring(5))
        if (combined.size < GCM_IV_BYTES + GCM_TAG_BYTES) {
            throw DropRelayE2eeException("E2EE_DECRYPT_FAILED", "Truncated DRM1 metadata envelope")
        }
        val iv = combined.copyOfRange(0, GCM_IV_BYTES)
        val cipher = combined.copyOfRange(GCM_IV_BYTES, combined.size)
        val plain = decryptGcm(keyBytes, iv, cipher, AAD_META)
        return json.decodeFromString(plain.decodeToString())
    }

    fun encryptText(keyBytes: ByteArray, textContent: String): String {
        val iv = generateNonce12()
        val plain = textContent.encodeToByteArray()
        val enc = encryptGcm(keyBytes, iv, plain, AAD_TXT)
        val combined = ByteArray(GCM_IV_BYTES + enc.size)
        System.arraycopy(iv, 0, combined, 0, GCM_IV_BYTES)
        System.arraycopy(enc, 0, combined, GCM_IV_BYTES, enc.size)
        return "DRT1." + bytesToBase64Url(combined)
    }

    fun decryptText(keyBytes: ByteArray, cipherEnvelope: String): String {
        val s = cipherEnvelope.trim()
        if (!s.startsWith("DRT1.")) {
            throw DropRelayE2eeException("E2EE_INVALID_TEXT", "Invalid DRT1 text envelope")
        }
        val combined = base64UrlToBytes(s.substring(5))
        if (combined.size < GCM_IV_BYTES + GCM_TAG_BYTES) {
            throw DropRelayE2eeException("E2EE_DECRYPT_FAILED", "Truncated DRT1 text envelope")
        }
        val iv = combined.copyOfRange(0, GCM_IV_BYTES)
        val cipher = combined.copyOfRange(GCM_IV_BYTES, combined.size)
        val plain = decryptGcm(keyBytes, iv, cipher, AAD_TXT)
        return plain.decodeToString()
    }

    fun encryptedFileSize(plainSize: Long, segPlainSize: Int = PLAIN_SEG_BYTES): Long {
        val safePlain = max(0L, plainSize)
        val segs = max(1L, (safePlain + segPlainSize - 1L) / segPlainSize)
        return FILE_HEADER_BYTES + safePlain + segs * GCM_TAG_BYTES
    }

    fun deriveSegmentIv(baseNonce12: ByteArray, segIndex: Int): ByteArray {
        require(baseNonce12.size == GCM_IV_BYTES)
        val iv = baseNonce12.copyOf()
        val buf = ByteBuffer.wrap(iv).order(ByteOrder.BIG_ENDIAN)
        val tail = buf.getInt(8) xor segIndex
        buf.putInt(8, tail)
        return iv
    }

    fun buildSegmentAad(segIndex: Int, isLast: Boolean): ByteArray {
        val aad = ByteArray(13)
        System.arraycopy(FILE_MAGIC, 0, aad, 0, 8)
        ByteBuffer.wrap(aad).order(ByteOrder.BIG_ENDIAN).putInt(8, segIndex)
        aad[12] = if (isLast) 1 else 0
        return aad
    }

    fun buildFileHeader(baseNonce12: ByteArray, plainSize: Long, segPlainSize: Int = PLAIN_SEG_BYTES): ByteArray {
        require(baseNonce12.size == GCM_IV_BYTES)
        val hdr = ByteArray(FILE_HEADER_BYTES)
        System.arraycopy(FILE_MAGIC, 0, hdr, 0, 8)
        val bb = ByteBuffer.wrap(hdr).order(ByteOrder.BIG_ENDIAN)
        bb.putInt(8, segPlainSize)
        System.arraycopy(baseNonce12, 0, hdr, 12, GCM_IV_BYTES)
        bb.putLong(24, plainSize)
        return hdr
    }

    fun parseFileHeader(hdrBytes: ByteArray): E2eeFileHeader {
        if (hdrBytes.size < FILE_HEADER_BYTES) {
            throw DropRelayE2eeException("E2EE_INVALID_HEADER", "Encrypted file header shorter than 32 bytes")
        }
        for (i in 0 until 8) {
            if (hdrBytes[i] != FILE_MAGIC[i]) {
                throw DropRelayE2eeException("E2EE_INVALID_HEADER", "Missing DRE2EE01 header magic")
            }
        }
        val bb = ByteBuffer.wrap(hdrBytes, 0, FILE_HEADER_BYTES).order(ByteOrder.BIG_ENDIAN)
        val segPlainSize = bb.getInt(8)
        if (segPlainSize < 1024 || segPlainSize > 64 * 1024 * 1024) {
            throw DropRelayE2eeException("E2EE_INVALID_HEADER", "Invalid DRE2EE01 segment size: $segPlainSize")
        }
        val baseNonce = hdrBytes.copyOfRange(12, 24)
        val plainSize = bb.getLong(24)
        if (plainSize < 0L) {
            throw DropRelayE2eeException("E2EE_INVALID_HEADER", "Invalid negative plaintext size")
        }
        val totalSegments = max(1L, ceil(plainSize.toDouble() / segPlainSize.toDouble()).toLong()).toInt()
        val totalEncryptedSize = FILE_HEADER_BYTES + plainSize + totalSegments.toLong() * GCM_TAG_BYTES
        return E2eeFileHeader(
            segPlainSize = segPlainSize,
            baseNonce = baseNonce,
            plainSize = plainSize,
            totalSegments = totalSegments,
            totalEncryptedSize = totalEncryptedSize,
        )
    }

    /**
     * Produces the exact encrypted byte range `[encStart, encEnd)` of a plaintext source on demand,
     * allowing 8~32 MiB chunked resumable uploads without duplicating multi-GB files on disk.
     */
    fun readEncryptedRange(
        keyBytes: ByteArray,
        baseNonce12: ByteArray,
        plainSize: Long,
        encStart: Long,
        encEnd: Long,
        readPlainSlice: (plainOffset: Long, length: Int) -> ByteArray,
    ): ByteArray {
        val totalEnc = encryptedFileSize(plainSize, PLAIN_SEG_BYTES)
        val start = encStart.coerceIn(0L, totalEnc)
        val end = encEnd.coerceIn(start, totalEnc)
        val outLen = (end - start).toInt()
        if (outLen == 0) return ByteArray(0)

        val out = ByteArray(outLen)
        val totalSegs = max(1L, (plainSize + PLAIN_SEG_BYTES - 1L) / PLAIN_SEG_BYTES).toInt()
        var writePos = 0
        var cursor = start

        if (cursor < FILE_HEADER_BYTES) {
            val hdr = buildFileHeader(baseNonce12, plainSize, PLAIN_SEG_BYTES)
            val takeEnd = min(FILE_HEADER_BYTES.toLong(), end).toInt()
            val takeLen = takeEnd - cursor.toInt()
            System.arraycopy(hdr, cursor.toInt(), out, writePos, takeLen)
            writePos += takeLen
            cursor = takeEnd.toLong()
        }

        if (cursor < end) {
            val firstBodyOff = cursor - FILE_HEADER_BYTES
            val lastBodyOff = (end - 1L) - FILE_HEADER_BYTES
            val firstSegIdx = min((totalSegs - 1).toLong(), firstBodyOff / ENC_SEG_BYTES).toInt()
            val lastSegIdx = min((totalSegs - 1).toLong(), lastBodyOff / ENC_SEG_BYTES).toInt()

            for (segIdx in firstSegIdx..lastSegIdx) {
                if (cursor >= end) break
                val plainSegStart = segIdx.toLong() * PLAIN_SEG_BYTES
                val plainSegLen = min(PLAIN_SEG_BYTES.toLong(), max(0L, plainSize - plainSegStart)).toInt()
                val plainBytes = if (plainSegLen > 0) readPlainSlice(plainSegStart, plainSegLen) else ByteArray(0)
                if (plainBytes.size != plainSegLen) {
                    throw EOFException("Expected $plainSegLen plaintext bytes at $plainSegStart, got ${plainBytes.size}")
                }
                val iv = deriveSegmentIv(baseNonce12, segIdx)
                val aad = buildSegmentAad(segIdx, segIdx == totalSegs - 1)
                val encSeg = encryptGcm(keyBytes, iv, plainBytes, aad)

                val segEncStart = FILE_HEADER_BYTES.toLong() + segIdx.toLong() * ENC_SEG_BYTES
                val localStart = max(0L, cursor - segEncStart).toInt()
                val localEnd = min(encSeg.size.toLong(), end - segEncStart).toInt()
                val copyLen = localEnd - localStart
                if (copyLen > 0) {
                    System.arraycopy(encSeg, localStart, out, writePos, copyLen)
                    writePos += copyLen
                    cursor += copyLen.toLong()
                }
            }
        }
        return out
    }

    fun encryptBytes(
        keyBytes: ByteArray,
        plainBytes: ByteArray,
        baseNonce12: ByteArray = generateNonce12(),
    ): ByteArray = readEncryptedRange(
        keyBytes = keyBytes,
        baseNonce12 = baseNonce12,
        plainSize = plainBytes.size.toLong(),
        encStart = 0L,
        encEnd = encryptedFileSize(plainBytes.size.toLong()),
        readPlainSlice = { off, len -> plainBytes.copyOfRange(off.toInt(), off.toInt() + len) },
    )

    fun decryptBytes(keyBytes: ByteArray, encryptedBytes: ByteArray): ByteArray {
        val baos = java.io.ByteArrayOutputStream()
        decryptStream(keyBytes, encryptedBytes.inputStream(), baos)
        return baos.toByteArray()
    }

    /**
     * Streams a `DRE2EE01` encrypted HTTP/file `InputStream` and writes verified plaintext
     * segment-by-segment into `output`, bounding peak heap usage to ~4 MiB regardless of file size.
     */
    fun decryptStream(
        keyBytes: ByteArray,
        input: InputStream,
        output: OutputStream,
        onProgress: ((encryptedReadBytes: Long, totalEncryptedBytes: Long) -> Unit)? = null,
    ): Long {
        val hdrBuf = readExactOrThrow(input, FILE_HEADER_BYTES, "E2EE_INVALID_HEADER")
        val hdr = parseFileHeader(hdrBuf)
        val encSegFull = hdr.segPlainSize + GCM_TAG_BYTES
        val segBuf = ByteArray(encSegFull)

        var encryptedRead = FILE_HEADER_BYTES.toLong()
        var plainWritten = 0L
        onProgress?.invoke(encryptedRead, hdr.totalEncryptedSize)

        for (segIdx in 0 until hdr.totalSegments) {
            val isLast = segIdx == hdr.totalSegments - 1
            val expectedPlainLen = if (isLast) {
                (hdr.plainSize - segIdx.toLong() * hdr.segPlainSize).toInt()
            } else {
                hdr.segPlainSize
            }
            val wantCipherLen = expectedPlainLen + GCM_TAG_BYTES
            if (wantCipherLen < GCM_TAG_BYTES || wantCipherLen > segBuf.size) {
                throw DropRelayE2eeException("E2EE_TRUNCATED_STREAM", "Invalid encrypted segment length: $wantCipherLen")
            }
            readFullyExact(input, segBuf, wantCipherLen)
            encryptedRead += wantCipherLen.toLong()

            val cipherSlice = if (wantCipherLen == segBuf.size) segBuf else segBuf.copyOfRange(0, wantCipherLen)
            val iv = deriveSegmentIv(hdr.baseNonce, segIdx)
            val aad = buildSegmentAad(segIdx, isLast)
            val plainSeg = decryptGcm(keyBytes, iv, cipherSlice, aad)
            if (plainSeg.size != expectedPlainLen) {
                throw DropRelayE2eeException("E2EE_SIZE_MISMATCH", "Segment plaintext length mismatch")
            }
            if (plainSeg.isNotEmpty()) {
                output.write(plainSeg)
                plainWritten += plainSeg.size.toLong()
            }
            onProgress?.invoke(encryptedRead, hdr.totalEncryptedSize)
        }

        // Verify no trailing garbage bytes exist
        if (input.read() != -1) {
            throw DropRelayE2eeException("E2EE_TRUNCATED_STREAM", "Unexpected trailing bytes after final DRE2EE01 segment")
        }
        if (plainWritten != hdr.plainSize) {
            throw DropRelayE2eeException("E2EE_SIZE_MISMATCH", "Decrypted plaintext total size mismatch")
        }
        output.flush()
        return plainWritten
    }

    private fun readExactOrThrow(input: InputStream, count: Int, errCode: String): ByteArray {
        val out = ByteArray(count)
        var off = 0
        while (off < count) {
            val n = input.read(out, off, count - off)
            if (n < 0) {
                throw DropRelayE2eeException(errCode, "Unexpected EOF reading $count bytes (got $off)")
            }
            off += n
        }
        return out
    }

    private fun readFullyExact(input: InputStream, target: ByteArray, count: Int) {
        var off = 0
        while (off < count) {
            val n = input.read(target, off, count - off)
            if (n < 0) {
                throw DropRelayE2eeException("E2EE_TRUNCATED_STREAM", "Truncated DRE2EE01 segment (wanted $count, got $off)")
            }
            off += n
        }
    }
}

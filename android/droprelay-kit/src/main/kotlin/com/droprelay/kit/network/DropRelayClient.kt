package com.droprelay.kit.network

import com.droprelay.kit.crypto.DropRelayE2ee
import com.droprelay.kit.crypto.E2eeFileMeta
import com.droprelay.kit.crypto.E2eeKey
import com.droprelay.kit.crypto.E2eeMetadataPayload
import com.droprelay.kit.model.ApiErrorResponse
import com.droprelay.kit.model.ChunkedChunkResponse
import com.droprelay.kit.model.ChunkedFileDecl
import com.droprelay.kit.model.ChunkedInitRequest
import com.droprelay.kit.model.ChunkedInitResponse
import com.droprelay.kit.model.ChunkedStatusResponse
import com.droprelay.kit.model.CreateFeedbackRequest
import com.droprelay.kit.model.CreateFeedbackResponse
import com.droprelay.kit.model.CreateRelayResponse
import com.droprelay.kit.model.CreatedRelayBundle
import com.droprelay.kit.model.ExtractRelayResponse
import com.droprelay.kit.model.ExtractedRelayBundle
import com.droprelay.kit.model.FeedbackListResponse
import com.droprelay.kit.model.FileEntryView
import com.droprelay.kit.model.ItemView
import com.droprelay.kit.model.PeekRelayResponse
import com.droprelay.kit.model.PublicStatsResponse
import com.droprelay.kit.model.ServerProbeResult
import com.droprelay.kit.model.UploadProgress
import com.droprelay.kit.util.ShareLinkParser
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.OutputStream
import java.net.URLEncoder
import java.security.MessageDigest
import java.util.concurrent.TimeUnit
import java.util.zip.CRC32
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream
import kotlin.math.max
import kotlin.math.min

class DropRelayApiException(
    val httpStatus: Int,
    val errorCode: String,
    override val message: String,
    val hint: String = "",
) : IOException(message)

/**
 * Random-access uploadable source abstraction (implemented on Android via ContentResolver / ParcelFileDescriptor
 * or FileChannel, and on JVM via File / ByteArray) so multi-GB files never buffer in heap memory.
 */
data class UploadSourceFile(
    val name: String,
    val mimeType: String,
    val size: Long,
    val readSlice: (offset: Long, length: Int) -> ByteArray,
)

@Serializable
private data class CreateTextJsonBody(
    val content: String,
    val title: String = "",
    val ttl: Int = 1800,
    val burn: Boolean = false,
    val max_downloads: Int = 0,
    val password: String = "",
    val e2ee: Boolean = false,
    val e2ee_meta: String = "",
)

@Serializable
private data class AuthJsonBody(
    val password: String = "",
    val token: String = "",
)

class DropRelayClient(
    initialServerUrl: String,
    httpClient: OkHttpClient? = null,
) {
    @Volatile
    var serverUrl: String = ShareLinkParser.normalizeServerOrigin(initialServerUrl)
        private set

    val okHttp: OkHttpClient = httpClient ?: OkHttpClient.Builder()
        .connectTimeout(12, TimeUnit.SECONDS)
        .readTimeout(90, TimeUnit.SECONDS)
        .writeTimeout(90, TimeUnit.SECONDS)
        .pingInterval(22, TimeUnit.SECONDS)
        .retryOnConnectionFailure(true)
        .build()

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
        coerceInputValues = true
        encodeDefaults = true
        explicitNulls = false
    }

    private val jsonMediaType = "application/json; charset=utf-8".toMediaType()
    private val octetMediaType = "application/octet-stream".toMediaType()

    fun updateServerUrl(newUrl: String) {
        val norm = ShareLinkParser.normalizeServerOrigin(newUrl)
        require(norm.isNotBlank()) { "无效的服务器地址: $newUrl" }
        serverUrl = norm
    }

    fun buildShareUrl(kind: String, code: String, e2eeKeyString: String = ""): String {
        val route = when (kind.lowercase()) {
            "img" -> "/img"
            "txt" -> "/txt"
            else -> "/pan"
        }
        val base = "$serverUrl$route?code=${URLEncoder.encode(code, "UTF-8")}"
        return if (e2eeKeyString.isNotBlank()) "$base#key=$e2eeKeyString" else base
    }

    fun buildP2pPairUrl(deviceId: String): String =
        "$serverUrl/p2p?connect=${URLEncoder.encode(deviceId, "UTF-8")}"

    fun buildWebSocketUrl(
        deviceId: String,
        token: String,
        nickname: String,
        discoverable: Boolean,
        autoPair: Boolean = false,
    ): String {
        val wsBase = when {
            serverUrl.startsWith("https://", ignoreCase = true) ->
                "wss://" + serverUrl.removePrefix("https://").removePrefix("HTTPS://")
            serverUrl.startsWith("http://", ignoreCase = true) ->
                "ws://" + serverUrl.removePrefix("http://").removePrefix("HTTP://")
            else -> "ws://$serverUrl"
        }
        val encId = URLEncoder.encode(deviceId, "UTF-8")
        val encTok = URLEncoder.encode(token, "UTF-8")
        val encNick = URLEncoder.encode(nickname, "UTF-8")
        val disc = if (discoverable) "1" else "0"
        val ap = if (autoPair) "1" else "0"
        return "$wsBase/api/p2p/ws?id=$encId&token=$encTok&nickname=$encNick&discover=$disc&autopair=$ap"
    }

    suspend fun fetchStats(targetServerUrl: String = serverUrl): PublicStatsResponse = withContext(Dispatchers.IO) {
        val base = ShareLinkParser.normalizeServerOrigin(targetServerUrl)
        val req = Request.Builder()
            .url("$base/api/stats")
            .header("Accept", "application/json")
            .get()
            .build()
        executeJson<PublicStatsResponse>(req)
    }

    suspend fun probeServer(candidateUrl: String): ServerProbeResult = withContext(Dispatchers.IO) {
        val norm = ShareLinkParser.normalizeServerOrigin(candidateUrl)
        if (norm.isBlank()) {
            return@withContext ServerProbeResult(
                serverUrl = candidateUrl,
                reachable = false,
                latencyMs = -1,
                errorMessage = "服务器 URL 格式无效",
            )
        }
        val startNs = System.nanoTime()
        try {
            val stats = fetchStats(norm)
            val elapsedMs = max(1L, (System.nanoTime() - startNs) / 1_000_000L)
            ServerProbeResult(
                serverUrl = norm,
                reachable = stats.ok,
                latencyMs = elapsedMs,
                stats = stats,
            )
        } catch (e: Exception) {
            val elapsedMs = max(1L, (System.nanoTime() - startNs) / 1_000_000L)
            ServerProbeResult(
                serverUrl = norm,
                reachable = false,
                latencyMs = elapsedMs,
                errorMessage = e.message ?: "无法连接到服务器",
            )
        }
    }

    suspend fun createText(
        content: String,
        title: String = "",
        ttlSeconds: Int = 1800,
        burnAfterRead: Boolean = false,
        maxDownloads: Int = 0,
        password: String = "",
        e2ee: Boolean = true,
    ): CreatedRelayBundle = withContext(Dispatchers.IO) {
        require(content.isNotEmpty()) { "文本内容不能为空" }
        var payloadContent = content
        var e2eeMeta = ""
        var e2eeKeyStr = ""

        if (e2ee) {
            val key = DropRelayE2ee.generateKey()
            e2eeKeyStr = key.keyString
            payloadContent = DropRelayE2ee.encryptText(key.keyBytes, content)
            e2eeMeta = DropRelayE2ee.encryptMeta(
                key.keyBytes,
                E2eeMetadataPayload(
                    v = 1,
                    kind = "txt",
                    title = title.trim(),
                    plainSize = content.encodeToByteArray().size.toLong(),
                ),
            )
        }

        val bodyObj = CreateTextJsonBody(
            content = payloadContent,
            title = if (e2ee) "" else title.trim(),
            ttl = ttlSeconds,
            burn = burnAfterRead,
            max_downloads = if (burnAfterRead) 1 else maxDownloads,
            password = password.trim(),
            e2ee = e2ee,
            e2ee_meta = e2eeMeta,
        )
        val req = Request.Builder()
            .url("$serverUrl/api/relay/text")
            .header("Accept", "application/json")
            .post(json.encodeToString(bodyObj).toRequestBody(jsonMediaType))
            .build()

        val resp = executeJson<CreateRelayResponse>(req)
        val item = resp.item ?: throw DropRelayApiException(500, "EMPTY_ITEM", resp.error ?: "创建文本失败")
        val displayItem = if (e2ee && title.isNotBlank()) item.copy(title = title.trim()) else item
        CreatedRelayBundle(
            item = displayItem,
            manageToken = resp.manageToken,
            shareUrl = buildShareUrl("txt", item.code, e2eeKeyStr),
            e2eeKeyString = e2eeKeyStr,
        )
    }

    /**
     * Uploads 1..N files or images via DropRelay's 8~32 MiB adaptive chunked resumable upload protocol,
     * supporting on-the-fly `DRE2EE01` zero-knowledge encryption, SHA-256 per-chunk integrity headers,
     * automatic byte-offset resume on transient socket drops, and clean server-side abort on cancellation.
     */
    suspend fun uploadFilesChunked(
        kind: String,
        files: List<UploadSourceFile>,
        title: String = "",
        ttlSeconds: Int = 1800,
        burnAfterRead: Boolean = false,
        maxDownloads: Int = 0,
        password: String = "",
        e2ee: Boolean = true,
        onProgress: ((UploadProgress) -> Unit)? = null,
    ): CreatedRelayBundle = withContext(Dispatchers.IO) {
        require(files.isNotEmpty()) { "请至少选择 1 个文件" }
        files.forEach { f ->
            require(f.size > 0L) { "不支持上传 0 字节的空文件 (${f.name})" }
        }

        val normalizedKind = if (kind.equals("img", ignoreCase = true)) "img" else "pan"
        var e2eeKey: E2eeKey? = null
        var fileNonces: List<ByteArray> = emptyList()
        var e2eeMetaStr = ""

        val decls = if (e2ee) {
            val generated = DropRelayE2ee.generateKey()
            e2eeKey = generated
            fileNonces = files.map { DropRelayE2ee.generateNonce12() }
            e2eeMetaStr = DropRelayE2ee.encryptMeta(
                generated.keyBytes,
                E2eeMetadataPayload(
                    v = 1,
                    kind = normalizedKind,
                    title = title.trim(),
                    files = files.mapIndexed { idx, f ->
                        E2eeFileMeta(
                            id = idx.toString(),
                            name = f.name,
                            mime = f.mimeType.ifBlank { "application/octet-stream" },
                            size = f.size,
                        )
                    },
                ),
            )
            files.mapIndexed { idx, f ->
                ChunkedFileDecl(
                    name = "encrypted_${idx + 1}.drvault",
                    size = DropRelayE2ee.encryptedFileSize(f.size),
                    mimeType = "application/octet-stream",
                )
            }
        } else {
            files.map { f ->
                ChunkedFileDecl(
                    name = f.name,
                    size = f.size,
                    mimeType = f.mimeType.ifBlank { "application/octet-stream" },
                )
            }
        }

        val initReqObj = ChunkedInitRequest(
            kind = normalizedKind,
            title = if (e2ee) "" else title.trim(),
            ttl = ttlSeconds,
            maxDownloads = if (burnAfterRead) 1 else maxDownloads,
            burn = burnAfterRead,
            password = password.trim(),
            e2ee = e2ee,
            e2eeMeta = e2eeMetaStr,
            files = decls,
        )

        val initHttpReq = Request.Builder()
            .url("$serverUrl/api/upload/init")
            .header("Accept", "application/json")
            .post(json.encodeToString(initReqObj).toRequestBody(jsonMediaType))
            .build()

        val initResp = executeJson<ChunkedInitResponse>(initHttpReq)
        val uploadId = initResp.uploadId
        val uploadToken = initResp.uploadToken
        val totalWireBytes = decls.sumOf { it.size }
        val baseChunkBytes = initResp.chunkSize.coerceIn(1024 * 1024, MAX_UPLOAD_CHUNK_BYTES)
        var currentChunkCap = baseChunkBytes

        var completedPriorFilesBytes = 0L
        val startedNs = System.nanoTime()

        try {
            for (fileIdx in files.indices) {
                currentCoroutineContext().ensureActive()
                val srcFile = files[fileIdx]
                val wireSize = decls[fileIdx].size
                var offset = initResp.files.getOrNull(fileIdx)?.receivedBytes ?: 0L

                while (offset < wireSize) {
                    currentCoroutineContext().ensureActive()
                    val take = min(currentChunkCap.toLong(), wireSize - offset).toInt()
                    val chunkBytes = if (e2ee && e2eeKey != null) {
                        DropRelayE2ee.readEncryptedRange(
                            keyBytes = e2eeKey.keyBytes,
                            baseNonce12 = fileNonces[fileIdx],
                            plainSize = srcFile.size,
                            encStart = offset,
                            encEnd = offset + take,
                            readPlainSlice = srcFile.readSlice,
                        )
                    } else {
                        srcFile.readSlice(offset, take)
                    }
                    if (chunkBytes.size != take) {
                        throw IOException("读取本地文件分片失败 (${srcFile.name} @ $offset)")
                    }
                    val chunkSha256 = sha256Hex(chunkBytes)

                    var attempt = 0
                    var chunkAccepted = false
                    while (!chunkAccepted) {
                        currentCoroutineContext().ensureActive()
                        val chunkStartNs = System.nanoTime()
                        try {
                            val chunkReq = Request.Builder()
                                .url("$serverUrl/api/upload/$uploadId/chunk?file=$fileIdx&offset=$offset")
                                .header("Accept", "application/json")
                                .header("X-Upload-Token", uploadToken)
                                .header("X-Chunk-SHA256", chunkSha256)
                                .post(chunkBytes.toRequestBody(octetMediaType))
                                .build()
                            val chunkResp = executeJson<ChunkedChunkResponse>(chunkReq)
                            offset = if (chunkResp.fileReceivedBytes > offset) {
                                chunkResp.fileReceivedBytes
                            } else {
                                offset + take
                            }
                            val chunkElapsedMs = (System.nanoTime() - chunkStartNs) / 1_000_000L
                            // AIMD adaptive chunk scaling: 8 MiB -> 16 MiB -> 32 MiB on fast links
                            if (chunkElapsedMs in 1..2100 && take >= currentChunkCap && currentChunkCap < MAX_UPLOAD_CHUNK_BYTES) {
                                currentChunkCap = min(MAX_UPLOAD_CHUNK_BYTES, currentChunkCap * 2)
                            } else if (chunkElapsedMs > 9000 && currentChunkCap > baseChunkBytes) {
                                currentChunkCap = max(baseChunkBytes, currentChunkCap / 2)
                            }
                            chunkAccepted = true
                        } catch (ce: CancellationException) {
                            throw ce
                        } catch (apiErr: DropRelayApiException) {
                            throw apiErr
                        } catch (ioErr: IOException) {
                            attempt++
                            if (attempt > 3) throw ioErr
                            delay(350L * attempt)
                            // Query server disk offset before retrying so partial writes resume cleanly
                            val status = runCatching { fetchChunkedStatus(uploadId, uploadToken) }.getOrNull()
                            val serverOff = status?.files?.getOrNull(fileIdx)?.receivedBytes
                            if (serverOff != null && serverOff > offset) {
                                offset = serverOff
                                chunkAccepted = true
                            }
                        }
                    }

                    val uploadedSoFar = completedPriorFilesBytes + offset
                    val totalElapsedSec = max(0.05, (System.nanoTime() - startedNs) / 1_000_000_000.0)
                    val bps = (uploadedSoFar / totalElapsedSec).toLong()
                    onProgress?.invoke(
                        UploadProgress(
                            uploadedBytes = uploadedSoFar,
                            totalBytes = totalWireBytes,
                            bytesPerSecond = bps,
                            currentFileName = srcFile.name,
                            phase = "uploading",
                        ),
                    )
                }
                completedPriorFilesBytes += wireSize
            }

            onProgress?.invoke(
                UploadProgress(
                    uploadedBytes = totalWireBytes,
                    totalBytes = totalWireBytes,
                    bytesPerSecond = 0L,
                    currentFileName = files.last().name,
                    phase = "committing",
                ),
            )

            val completeReq = Request.Builder()
                .url("$serverUrl/api/upload/$uploadId/complete")
                .header("Accept", "application/json")
                .header("X-Upload-Token", uploadToken)
                .post("{}".toRequestBody(jsonMediaType))
                .build()
            val completeResp = executeJson<CreateRelayResponse>(completeReq)
            val committedItem = completeResp.item
                ?: throw DropRelayApiException(500, "COMPLETE_FAILED", completeResp.error ?: "合并分片失败")

            val displayItem = if (e2ee) {
                committedItem.copy(
                    title = title.trim(),
                    files = committedItem.files.mapIndexed { idx, entry ->
                        val orig = files.getOrNull(idx)
                        if (orig != null) {
                            entry.copy(name = orig.name, mimeType = orig.mimeType, size = orig.size)
                        } else {
                            entry
                        }
                    },
                )
            } else {
                committedItem
            }

            val keyStr = e2eeKey?.keyString.orEmpty()
            CreatedRelayBundle(
                item = displayItem,
                manageToken = completeResp.manageToken,
                shareUrl = buildShareUrl(normalizedKind, committedItem.code, keyStr),
                e2eeKeyString = keyStr,
            )
        } catch (ce: CancellationException) {
            runCatching { abortChunkedUpload(uploadId, uploadToken) }
            throw ce
        }
    }

    private fun fetchChunkedStatus(uploadId: String, uploadToken: String): ChunkedStatusResponse {
        val req = Request.Builder()
            .url("$serverUrl/api/upload/$uploadId")
            .header("Accept", "application/json")
            .header("X-Upload-Token", uploadToken)
            .get()
            .build()
        return executeJson(req)
    }

    fun abortChunkedUpload(uploadId: String, uploadToken: String) {
        val req = Request.Builder()
            .url("$serverUrl/api/upload/$uploadId")
            .header("X-Upload-Token", uploadToken)
            .delete()
            .build()
        okHttp.newCall(req).execute().close()
    }

    suspend fun peekItem(code: String, token: String = ""): ItemView = withContext(Dispatchers.IO) {
        val cleanCode = code.trim().uppercase()
        val reqBuilder = Request.Builder()
            .url("$serverUrl/api/relay/$cleanCode")
            .header("Accept", "application/json")
            .get()
        if (token.isNotBlank()) {
            reqBuilder.header("X-Relay-Token", token)
        }
        val resp = executeJson<PeekRelayResponse>(reqBuilder.build())
        resp.item ?: throw DropRelayApiException(404, "NOT_FOUND", resp.error ?: "提取码不存在或已过期")
    }

    /**
     * Extracts a relay item (`txt`, `img`, or `pan`).
     * When `item.e2ee == true`:
     * - If `e2eeKeyInput` is missing, returns `needsE2eeKey = true` with raw encrypted item/content cached in memory
     *   so even a 1-time `burn_after_read` item can be decrypted locally once the user enters `#key=`.
     * - If `e2eeKeyInput` is valid, locally decrypts `DRM1.` metadata & `DRT1.` text content.
     */
    suspend fun extractItem(
        code: String,
        password: String = "",
        token: String = "",
        e2eeKeyInput: String = "",
    ): ExtractedRelayBundle = withContext(Dispatchers.IO) {
        val cleanCode = code.trim().uppercase()
        val req = Request.Builder()
            .url("$serverUrl/api/relay/$cleanCode/extract")
            .header("Accept", "application/json")
            .apply {
                if (token.isNotBlank()) header("X-Relay-Token", token)
            }
            .post(
                json.encodeToString(AuthJsonBody(password = password.trim(), token = token.trim()))
                    .toRequestBody(jsonMediaType),
            )
            .build()

        val resp = executeJson<ExtractRelayResponse>(req)
        val rawItem = resp.item ?: throw DropRelayApiException(404, "NOT_FOUND", resp.error ?: "提取失败")
        decryptExtractedBundleIfPossible(
            rawItem = rawItem,
            viewerToken = resp.token.ifBlank { token },
            rawContent = resp.content,
            e2eeKeyInput = e2eeKeyInput,
        )
    }

    /**
     * Re-attempts local zero-knowledge decryption on an already-extracted bundle without re-hitting `/extract`
     * (essential for burn-after-read notes where the server already destroyed the ciphertext after the 1st fetch).
     */
    fun decryptCachedBundle(
        cached: ExtractedRelayBundle,
        e2eeKeyInput: String,
    ): ExtractedRelayBundle = decryptExtractedBundleIfPossible(
        rawItem = cached.item,
        viewerToken = cached.viewerToken,
        rawContent = cached.textContent,
        e2eeKeyInput = e2eeKeyInput,
    )

    private fun decryptExtractedBundleIfPossible(
        rawItem: ItemView,
        viewerToken: String,
        rawContent: String?,
        e2eeKeyInput: String,
    ): ExtractedRelayBundle {
        if (!rawItem.e2ee) {
            return ExtractedRelayBundle(
                item = rawItem,
                viewerToken = viewerToken,
                textContent = rawContent,
                needsE2eeKey = false,
            )
        }
        val parsedKey = DropRelayE2ee.parseKey(e2eeKeyInput)
            ?: return ExtractedRelayBundle(
                item = rawItem,
                viewerToken = viewerToken,
                textContent = rawContent,
                needsE2eeKey = true,
            )

        var enrichedItem = rawItem
        if (rawItem.e2eeMeta.isNotBlank()) {
            val meta = DropRelayE2ee.decryptMeta(parsedKey.keyBytes, rawItem.e2eeMeta)
            val metaByIdx = meta.files.associateBy { it.id }
            val restoredFiles = rawItem.files.mapIndexed { idx, entry ->
                val mf = metaByIdx[idx.toString()] ?: meta.files.getOrNull(idx)
                if (mf != null) {
                    FileEntryView(
                        id = entry.id,
                        name = mf.name.ifBlank { entry.name },
                        mimeType = mf.mime.ifBlank { entry.mimeType },
                        size = if (mf.size > 0L) mf.size else entry.size,
                        sha256 = entry.sha256,
                    )
                } else {
                    entry
                }
            }
            enrichedItem = rawItem.copy(
                title = meta.title.ifBlank { rawItem.title },
                totalSize = if (restoredFiles.isNotEmpty()) restoredFiles.sumOf { it.size } else (meta.plainSize ?: rawItem.totalSize),
                files = restoredFiles,
            )
        }

        val decryptedText = if (rawItem.kind == "txt" && !rawContent.isNullOrEmpty()) {
            DropRelayE2ee.decryptText(parsedKey.keyBytes, rawContent)
        } else {
            rawContent
        }

        return ExtractedRelayBundle(
            item = enrichedItem,
            viewerToken = viewerToken,
            textContent = decryptedText,
            e2eeKeyString = parsedKey.keyString,
            needsE2eeKey = false,
        )
    }

    fun buildSingleFileDownloadUrl(
        code: String,
        fileId: String,
        viewerToken: String = "",
        password: String = "",
        inline: Boolean = false,
    ): String {
        val cleanCode = code.trim().uppercase()
        val base = "$serverUrl/api/relay/$cleanCode/file/${URLEncoder.encode(fileId, "UTF-8")}"
        val builder = base.toHttpUrlOrNull()?.newBuilder()
            ?: throw IllegalArgumentException("Invalid download URL: $base")
        if (inline) builder.addQueryParameter("inline", "1")
        if (viewerToken.isNotBlank()) builder.addQueryParameter("token", viewerToken)
        if (password.isNotBlank()) builder.addQueryParameter("password", password)
        return builder.build().toString()
    }

    /**
     * Streams a single file from `/api/relay/{code}/file/{fileId}` into `output`,
     * transparently performing streaming `DRE2EE01` AES-256-GCM decryption when `isE2ee == true`.
     */
    suspend fun downloadSingleFile(
        code: String,
        fileId: String,
        output: OutputStream,
        viewerToken: String = "",
        password: String = "",
        isE2ee: Boolean = false,
        e2eeKeyString: String = "",
        inline: Boolean = false,
        onProgress: ((downloadedBytes: Long, totalBytes: Long) -> Unit)? = null,
    ): Long = withContext(Dispatchers.IO) {
        val key = if (isE2ee) {
            DropRelayE2ee.parseKey(e2eeKeyString)
                ?: throw IllegalArgumentException("缺少端到端解密密钥 (#key=)")
        } else {
            null
        }
        val url = buildSingleFileDownloadUrl(code, fileId, viewerToken = "", password = password, inline = inline)
        val req = Request.Builder()
            .url(url)
            .apply {
                if (viewerToken.isNotBlank()) header("X-Relay-Token", viewerToken)
            }
            .get()
            .build()

        okHttp.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) {
                throw parseHttpError(resp.code, resp.body?.string().orEmpty())
            }
            val body = resp.body ?: throw IOException("响应体为空")
            if (isE2ee && key != null) {
                DropRelayE2ee.decryptStream(
                    keyBytes = key.keyBytes,
                    input = body.byteStream(),
                    output = output,
                    onProgress = onProgress,
                )
            } else {
                val total = body.contentLength()
                val buf = ByteArray(256 * 1024)
                var written = 0L
                val ins = body.byteStream()
                while (true) {
                    currentCoroutineContext().ensureActive()
                    val n = ins.read(buf)
                    if (n < 0) break
                    if (n > 0) {
                        output.write(buf, 0, n)
                        written += n
                        onProgress?.invoke(written, total)
                    }
                }
                output.flush()
                written
            }
        }
    }

    /**
     * Fetches and decrypts an image into memory bytes (used for E2EE gallery thumbnails & lightbox).
     */
    suspend fun fetchImageBytes(
        code: String,
        fileId: String,
        viewerToken: String = "",
        password: String = "",
        isE2ee: Boolean = false,
        e2eeKeyString: String = "",
    ): ByteArray = withContext(Dispatchers.IO) {
        val baos = ByteArrayOutputStream()
        downloadSingleFile(
            code = code,
            fileId = fileId,
            output = baos,
            viewerToken = viewerToken,
            password = password,
            isE2ee = isE2ee,
            e2eeKeyString = e2eeKeyString,
            inline = true,
        )
        baos.toByteArray()
    }

    /**
     * Downloads a multi-file batch as a standard UTF-8 `.zip` archive:
     * - Plaintext items stream directly from server `/api/relay/{code}/zip`.
     * - E2EE items download & locally decrypt each file into `ZipOutputStream` so the server never sees plaintext!
     */
    suspend fun downloadZipArchive(
        item: ItemView,
        output: OutputStream,
        selectedFileIds: List<String> = emptyList(),
        viewerToken: String = "",
        password: String = "",
        e2eeKeyString: String = "",
        onProgress: ((downloadedBytes: Long, totalBytes: Long) -> Unit)? = null,
    ): Long = withContext(Dispatchers.IO) {
        if (!item.e2ee) {
            val cleanCode = item.code.trim().uppercase()
            val urlBuilder = "$serverUrl/api/relay/$cleanCode/zip".toHttpUrlOrNull()!!.newBuilder()
            if (selectedFileIds.isNotEmpty()) {
                urlBuilder.addQueryParameter("files", selectedFileIds.joinToString(","))
            }
            if (password.isNotBlank()) {
                urlBuilder.addQueryParameter("password", password)
            }
            val req = Request.Builder()
                .url(urlBuilder.build())
                .apply {
                    if (viewerToken.isNotBlank()) header("X-Relay-Token", viewerToken)
                }
                .get()
                .build()

            okHttp.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) {
                    throw parseHttpError(resp.code, resp.body?.string().orEmpty())
                }
                val body = resp.body ?: throw IOException("ZIP 响应体为空")
                val total = if (body.contentLength() > 0) body.contentLength() else item.totalSize
                val buf = ByteArray(256 * 1024)
                var written = 0L
                val ins = body.byteStream()
                while (true) {
                    currentCoroutineContext().ensureActive()
                    val n = ins.read(buf)
                    if (n < 0) break
                    if (n > 0) {
                        output.write(buf, 0, n)
                        written += n
                        onProgress?.invoke(written, total)
                    }
                }
                output.flush()
                return@withContext written
            }
        }

        // Local zero-knowledge decrypted ZIP packaging
        val targetFiles = if (selectedFileIds.isEmpty()) {
            item.files
        } else {
            val set = selectedFileIds.toSet()
            item.files.filter { it.id in set }
        }
        val expectedPlainTotal = targetFiles.sumOf { it.size }.coerceAtLeast(1L)
        var cumulativeWritten = 0L
        val usedNames = HashMap<String, Int>()

        ZipOutputStream(output, Charsets.UTF_8).use { zos ->
            for (f in targetFiles) {
                currentCoroutineContext().ensureActive()
                val uniqueName = deduplicateZipName(f.name, usedNames)
                val entry = ZipEntry(uniqueName)
                zos.putNextEntry(entry)
                val fileBase = cumulativeWritten
                val bytes = downloadSingleFile(
                    code = item.code,
                    fileId = f.id,
                    output = object : OutputStream() {
                        override fun write(b: Int) {
                            zos.write(b)
                        }

                        override fun write(b: ByteArray, off: Int, len: Int) {
                            zos.write(b, off, len)
                        }
                    },
                    viewerToken = viewerToken,
                    password = password,
                    isE2ee = true,
                    e2eeKeyString = e2eeKeyString,
                    onProgress = { dl, _ ->
                        onProgress?.invoke(fileBase + dl, expectedPlainTotal)
                    },
                )
                cumulativeWritten += bytes
                zos.closeEntry()
            }
            zos.finish()
        }
        cumulativeWritten
    }

    suspend fun destroyItem(
        code: String,
        manageToken: String = "",
        password: String = "",
    ) = withContext(Dispatchers.IO) {
        val cleanCode = code.trim().uppercase()
        val req = Request.Builder()
            .url("$serverUrl/api/relay/$cleanCode")
            .header("Accept", "application/json")
            .apply {
                if (manageToken.isNotBlank()) header("X-Relay-Token", manageToken)
            }
            .delete(
                json.encodeToString(AuthJsonBody(password = password.trim(), token = manageToken.trim()))
                    .toRequestBody(jsonMediaType),
            )
            .build()
        okHttp.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) {
                throw parseHttpError(resp.code, resp.body?.string().orEmpty())
            }
        }
    }

    suspend fun listFeedback(
        category: String = "",
        status: String = "",
        query: String = "",
        page: Int = 1,
        receiptsHeader: String = "",
    ): FeedbackListResponse = withContext(Dispatchers.IO) {
        val urlBuilder = "$serverUrl/api/feedback".toHttpUrlOrNull()!!.newBuilder()
            .addQueryParameter("page", page.toString())
            .addQueryParameter("page_size", "30")
        if (category.isNotBlank() && category != "all") urlBuilder.addQueryParameter("category", category)
        if (status.isNotBlank() && status != "all") urlBuilder.addQueryParameter("status", status)
        if (query.isNotBlank()) urlBuilder.addQueryParameter("q", query.trim())

        val req = Request.Builder()
            .url(urlBuilder.build())
            .header("Accept", "application/json")
            .apply {
                if (receiptsHeader.isNotBlank()) {
                    header("X-Feedback-Receipts", receiptsHeader)
                }
            }
            .get()
            .build()
        executeJson(req)
    }

    suspend fun submitFeedback(
        category: String,
        title: String,
        content: String,
        nickname: String = "",
        contact: String = "",
    ): CreateFeedbackResponse = withContext(Dispatchers.IO) {
        val payload = CreateFeedbackRequest(
            category = category.ifBlank { "feature" },
            nickname = nickname.trim(),
            contact = contact.trim(),
            title = title.trim(),
            content = content.trim(),
        )
        val req = Request.Builder()
            .url("$serverUrl/api/feedback")
            .header("Accept", "application/json")
            .post(json.encodeToString(payload).toRequestBody(jsonMediaType))
            .build()
        executeJson(req)
    }

    private inline fun <reified T> executeJson(request: Request): T {
        okHttp.newCall(request).execute().use { resp ->
            val rawBody = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) {
                throw parseHttpError(resp.code, rawBody)
            }
            return json.decodeFromString(rawBody)
        }
    }

    private fun parseHttpError(status: Int, rawBody: String): DropRelayApiException {
        if (rawBody.isNotBlank()) {
            val parsed = runCatching { json.decodeFromString<ApiErrorResponse>(rawBody) }.getOrNull()
            if (parsed != null && parsed.error.isNotBlank()) {
                return DropRelayApiException(
                    httpStatus = status,
                    errorCode = parsed.errorCode.ifBlank { "HTTP_$status" },
                    message = parsed.error,
                    hint = parsed.hint,
                )
            }
        }
        return DropRelayApiException(
            httpStatus = status,
            errorCode = "HTTP_$status",
            message = "服务器返回错误 (HTTP $status)",
        )
    }

    private fun sha256Hex(bytes: ByteArray): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(bytes)
        val sb = StringBuilder(digest.size * 2)
        for (b in digest) {
            sb.append(((b.toInt() ushr 4) and 0x0f).toString(16))
            sb.append((b.toInt() and 0x0f).toString(16))
        }
        return sb.toString()
    }

    private fun deduplicateZipName(name: String, seen: MutableMap<String, Int>): String {
        val safe = name.replace('\\', '/').substringAfterLast('/').ifBlank { "file" }
        val key = safe.lowercase()
        val count = seen[key] ?: 0
        seen[key] = count + 1
        if (count == 0) return safe
        val dot = safe.lastIndexOf('.')
        return if (dot > 0) {
            "${safe.substring(0, dot)} (${count + 1})${safe.substring(dot)}"
        } else {
            "$safe (${count + 1})"
        }
    }

    companion object {
        const val MAX_UPLOAD_CHUNK_BYTES = 32 * 1024 * 1024 // Matches store.MaxUploadChunkSize (32 MiB)
    }
}

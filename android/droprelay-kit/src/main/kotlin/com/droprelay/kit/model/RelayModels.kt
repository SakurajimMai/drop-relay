package com.droprelay.kit.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class PublicLimits(
    @SerialName("max_file_size") val maxFileSize: Long = 2L * 1024 * 1024 * 1024,
    @SerialName("max_batch_size") val maxBatchSize: Long = 6L * 1024 * 1024 * 1024,
    @SerialName("max_image_size") val maxImageSize: Long = 25L * 1024 * 1024,
    @SerialName("max_text_bytes") val maxTextBytes: Long = 512L * 1024,
    @SerialName("max_files_per_batch") val maxFilesPerBatch: Int = 50,
    @SerialName("max_images_per_batch") val maxImagesPerBatch: Int = 20,
    @SerialName("min_ttl_seconds") val minTtlSeconds: Int = 60,
    @SerialName("max_ttl_seconds") val maxTtlSeconds: Int = 7 * 24 * 3600,
    @SerialName("default_ttl_seconds") val defaultTtlSeconds: Int = 1800,
)

@Serializable
data class IpQuotaStatus(
    @SerialName("window_seconds") val windowSeconds: Int = 60,
    @SerialName("upload_used_count") val uploadUsedCount: Int = 0,
    @SerialName("upload_limit_count") val uploadLimitCount: Int = 20,
    @SerialName("upload_used_bytes") val uploadUsedBytes: Long = 0L,
    @SerialName("upload_limit_bytes") val uploadLimitBytes: Long = 0L,
    @SerialName("active_used_items") val activeUsedItems: Int = 0,
    @SerialName("active_limit_items") val activeLimitItems: Int = 30,
    @SerialName("active_used_bytes") val activeUsedBytes: Long = 0L,
    @SerialName("active_limit_bytes") val activeLimitBytes: Long = 0L,
)

@Serializable
data class PublicStatsResponse(
    val ok: Boolean = false,
    val stats: PublicLimits = PublicLimits(),
    @SerialName("ip_quota") val ipQuota: IpQuotaStatus = IpQuotaStatus(),
    @SerialName("site_title") val siteTitle: String = "DropRelay",
    val announcement: String = "",
    @SerialName("allow_upload") val allowUpload: Boolean = true,
    @SerialName("active_storage") val activeStorage: String = "local",
    @SerialName("pin_code_mode") val pinCodeMode: String = "4d",
    @SerialName("feedback_enabled") val feedbackEnabled: Boolean = true,
    @SerialName("feedback_max_chars") val feedbackMaxChars: Int = 1000,
)

@Serializable
data class FileEntryView(
    val id: String,
    val name: String,
    @SerialName("mime_type") val mimeType: String = "application/octet-stream",
    val size: Long = 0L,
    val sha256: String = "",
)

@Serializable
data class ItemView(
    val code: String,
    val kind: String = "pan",
    val title: String = "",
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("expires_at") val expiresAt: String = "",
    @SerialName("remaining_seconds") val remainingSeconds: Long = 0L,
    @SerialName("ttl_seconds") val ttlSeconds: Int = 1800,
    @SerialName("max_downloads") val maxDownloads: Int = 0,
    @SerialName("download_count") val downloadCount: Int = 0,
    @SerialName("remaining_downloads") val remainingDownloads: Int = -1,
    @SerialName("burn_after_read") val burnAfterRead: Boolean = false,
    @SerialName("has_password") val hasPassword: Boolean = false,
    val e2ee: Boolean = false,
    @SerialName("e2ee_meta") val e2eeMeta: String = "",
    @SerialName("total_size") val totalSize: Long = 0L,
    @SerialName("file_count") val fileCount: Int = 0,
    val files: List<FileEntryView> = emptyList(),
    @SerialName("burned_now") val burnedNow: Boolean = false,
)

@Serializable
data class CreateRelayResponse(
    val ok: Boolean = false,
    val item: ItemView? = null,
    @SerialName("manage_token") val manageToken: String = "",
    val error: String? = null,
    @SerialName("error_code") val errorCode: String? = null,
)

@Serializable
data class PeekRelayResponse(
    val ok: Boolean = false,
    val item: ItemView? = null,
    val error: String? = null,
    @SerialName("error_code") val errorCode: String? = null,
)

@Serializable
data class ExtractRelayResponse(
    val ok: Boolean = false,
    val item: ItemView? = null,
    val content: String? = null,
    val token: String = "",
    val error: String? = null,
    @SerialName("error_code") val errorCode: String? = null,
)

@Serializable
data class ChunkedFileDecl(
    val name: String,
    val size: Long,
    @SerialName("mime_type") val mimeType: String = "application/octet-stream",
)

@Serializable
data class ChunkedFileStatus(
    val index: Int = 0,
    val name: String = "",
    val size: Long = 0L,
    @SerialName("received_bytes") val receivedBytes: Long = 0L,
    val complete: Boolean = false,
)

@Serializable
data class ChunkedInitRequest(
    val kind: String,
    val title: String = "",
    val ttl: Int = 1800,
    @SerialName("max_downloads") val maxDownloads: Int = 0,
    val burn: Boolean = false,
    val password: String = "",
    val e2ee: Boolean = false,
    @SerialName("e2ee_meta") val e2eeMeta: String = "",
    val files: List<ChunkedFileDecl>,
)

@Serializable
data class ChunkedInitResponse(
    val ok: Boolean = false,
    @SerialName("upload_id") val uploadId: String = "",
    @SerialName("upload_token") val uploadToken: String = "",
    @SerialName("chunk_size") val chunkSize: Int = 8 * 1024 * 1024,
    @SerialName("total_size") val totalSize: Long = 0L,
    @SerialName("received_bytes") val receivedBytes: Long = 0L,
    val files: List<ChunkedFileStatus> = emptyList(),
    val error: String? = null,
    @SerialName("error_code") val errorCode: String? = null,
)

@Serializable
data class ChunkedStatusResponse(
    val ok: Boolean = false,
    @SerialName("upload_id") val uploadId: String = "",
    @SerialName("chunk_size") val chunkSize: Int = 8 * 1024 * 1024,
    @SerialName("total_size") val totalSize: Long = 0L,
    @SerialName("received_bytes") val receivedBytes: Long = 0L,
    val complete: Boolean = false,
    val committed: Boolean = false,
    val files: List<ChunkedFileStatus> = emptyList(),
    val error: String? = null,
)

@Serializable
data class ChunkedChunkResponse(
    val ok: Boolean = false,
    @SerialName("file_index") val fileIndex: Int = 0,
    @SerialName("file_received_bytes") val fileReceivedBytes: Long = 0L,
    @SerialName("file_complete") val fileComplete: Boolean = false,
    @SerialName("received_bytes") val receivedBytes: Long = 0L,
    @SerialName("total_size") val totalSize: Long = 0L,
    val complete: Boolean = false,
    val error: String? = null,
    @SerialName("error_code") val errorCode: String? = null,
)

@Serializable
data class FeedbackStats(
    val total: Int = 0,
    val public: Int = 0,
    val pending: Int = 0,
    val replied: Int = 0,
    val adopted: Int = 0,
    val closed: Int = 0,
)

@Serializable
data class FeedbackItem(
    val id: Long = 0L,
    val category: String = "feature",
    val nickname: String = "",
    val title: String = "",
    val content: String = "",
    val status: String = "pending",
    val visibility: String = "public",
    @SerialName("admin_reply") val adminReply: String = "",
    @SerialName("replied_at") val repliedAt: String = "",
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("is_mine") val isMine: Boolean = false,
)

@Serializable
data class FeedbackListResponse(
    val ok: Boolean = false,
    val enabled: Boolean = true,
    @SerialName("auto_public") val autoPublic: Boolean = true,
    @SerialName("max_chars") val maxChars: Int = 1000,
    val items: List<FeedbackItem> = emptyList(),
    val mine: List<FeedbackItem> = emptyList(),
    val stats: FeedbackStats = FeedbackStats(),
    val total: Int = 0,
    val page: Int = 1,
    @SerialName("page_size") val pageSize: Int = 20,
)

@Serializable
data class CreateFeedbackRequest(
    val category: String = "feature",
    val nickname: String = "",
    val contact: String = "",
    val title: String = "",
    val content: String,
)

@Serializable
data class CreateFeedbackResponse(
    val ok: Boolean = false,
    val item: FeedbackItem? = null,
    @SerialName("receipt_token") val receiptToken: String = "",
    val message: String = "",
    val error: String? = null,
    @SerialName("error_code") val errorCode: String? = null,
)

@Serializable
data class ApiErrorResponse(
    val ok: Boolean = false,
    val error: String = "请求失败",
    @SerialName("error_code") val errorCode: String = "",
    val hint: String = "",
)

@Serializable
data class ServerProfile(
    val id: String,
    val name: String,
    val url: String,
    val isPreset: Boolean = false,
)

@Serializable
data class TransferHistoryEntry(
    val id: String,
    val serverUrl: String,
    val code: String,
    val kind: String,
    val title: String,
    val shareUrl: String,
    val e2ee: Boolean = false,
    val e2eeKey: String = "",
    val manageToken: String = "",
    val totalSize: Long = 0L,
    val fileCount: Int = 1,
    val expiresAtEpochMs: Long = 0L,
    val createdAtEpochMs: Long = 0L,
    val direction: String = "upload", // "upload" | "extract"
)

data class ServerProbeResult(
    val serverUrl: String,
    val reachable: Boolean,
    val latencyMs: Long,
    val stats: PublicStatsResponse? = null,
    val errorMessage: String? = null,
)

data class CreatedRelayBundle(
    val item: ItemView,
    val manageToken: String,
    val shareUrl: String,
    val e2eeKeyString: String = "",
)

data class ExtractedRelayBundle(
    val item: ItemView,
    val viewerToken: String,
    val textContent: String? = null,
    val e2eeKeyString: String = "",
    val needsE2eeKey: Boolean = false,
)

data class UploadProgress(
    val uploadedBytes: Long,
    val totalBytes: Long,
    val bytesPerSecond: Long,
    val currentFileName: String,
    val phase: String = "uploading",
)

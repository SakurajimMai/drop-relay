package com.droprelay.app.data

import android.content.ContentValues
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.provider.OpenableColumns
import android.system.Os
import android.webkit.MimeTypeMap
import androidx.core.content.FileProvider
import com.droprelay.kit.network.UploadSourceFile
import com.droprelay.kit.util.LocalQrCodec
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.io.OutputStream

data class PickedLocalFile(
    val uri: Uri,
    val name: String,
    val mimeType: String,
    val size: Long,
)

data class SavedDownloadResult(
    val displayName: String,
    val uri: Uri,
    val mimeType: String,
    val sizeBytes: Long,
)

object AndroidFileHelper {

    fun inspectUri(context: Context, uri: Uri): PickedLocalFile? {
        val resolver = context.contentResolver
        var displayName = ""
        var size = -1L

        runCatching {
            resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)
                ?.use { cursor ->
                    if (cursor.moveToFirst()) {
                        val nameIdx = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                        val sizeIdx = cursor.getColumnIndex(OpenableColumns.SIZE)
                        if (nameIdx >= 0 && !cursor.isNull(nameIdx)) {
                            displayName = cursor.getString(nameIdx).orEmpty()
                        }
                        if (sizeIdx >= 0 && !cursor.isNull(sizeIdx)) {
                            size = cursor.getLong(sizeIdx)
                        }
                    }
                }
        }

        if (size <= 0L) {
            runCatching {
                resolver.openAssetFileDescriptor(uri, "r")?.use { afd ->
                    if (afd.length > 0L) size = afd.length
                }
            }
        }
        if (size <= 0L) {
            runCatching {
                resolver.openInputStream(uri)?.use { ins ->
                    val buf = ByteArray(64 * 1024)
                    var total = 0L
                    while (true) {
                        val n = ins.read(buf)
                        if (n < 0) break
                        total += n
                    }
                    size = total
                }
            }
        }
        if (size <= 0L) return null

        if (displayName.isBlank()) {
            displayName = uri.lastPathSegment?.substringAfterLast('/')?.takeIf { it.isNotBlank() }
                ?: "file_${System.currentTimeMillis()}"
        }

        val ext = displayName.substringAfterLast('.', "").lowercase()
        val mime = resolver.getType(uri)
            ?: MimeTypeMap.getSingleton().getMimeTypeFromExtension(ext)
            ?: "application/octet-stream"

        return PickedLocalFile(
            uri = uri,
            name = displayName,
            mimeType = mime,
            size = size,
        )
    }

    fun toUploadSourceFile(context: Context, picked: PickedLocalFile): UploadSourceFile {
        val appCtx = context.applicationContext
        return UploadSourceFile(
            name = picked.name,
            mimeType = picked.mimeType,
            size = picked.size,
            readSlice = { offset, length ->
                readUriRange(appCtx, picked.uri, offset, length)
            },
        )
    }

    /**
     * Uses POSIX `Os.pread` on seekable ParcelFileDescriptors for zero-overhead random chunk slicing,
     * falling back cleanly to `InputStream` skip/read for virtual SAF providers.
     */
    fun readUriRange(context: Context, uri: Uri, offset: Long, length: Int): ByteArray {
        if (length <= 0) return ByteArray(0)
        val out = ByteArray(length)
        val resolver = context.contentResolver

        val preadSucceeded = runCatching {
            resolver.openFileDescriptor(uri, "r")?.use { pfd ->
                var filled = 0
                while (filled < length) {
                    val n = Os.pread(pfd.fileDescriptor, out, filled, length - filled, offset + filled)
                    if (n <= 0) break
                    filled += n
                }
                filled == length
            } ?: false
        }.getOrDefault(false)

        if (preadSucceeded) return out

        resolver.openInputStream(uri)?.use { ins ->
            var remainingSkip = offset
            while (remainingSkip > 0L) {
                val skipped = ins.skip(remainingSkip)
                if (skipped > 0L) {
                    remainingSkip -= skipped
                } else {
                    if (ins.read() < 0) throw IOException("EOF while seeking $uri to $offset")
                    remainingSkip--
                }
            }
            var filled = 0
            while (filled < length) {
                val n = ins.read(out, filled, length - filled)
                if (n < 0) break
                filled += n
            }
            if (filled != length) {
                throw IOException("Expected $length bytes from $uri at $offset, got $filled")
            }
            return out
        } ?: throw IOException("无法读取所选文件 ($uri)")
    }

    /**
     * Streams downloaded or P2P-received bytes straight into `Downloads/DropRelay/<fileName>`.
     */
    suspend fun saveToSystemDownloads(
        context: Context,
        fileName: String,
        mimeType: String,
        writer: suspend (OutputStream) -> Long,
    ): SavedDownloadResult = withContext(Dispatchers.IO) {
        val safeName = fileName.replace(Regex("[\\\\/:*?\"<>|]"), "_").ifBlank { "DropRelay_download" }
        val resolvedMime = mimeType.ifBlank { "application/octet-stream" }

        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            val resolver = context.contentResolver
            val values = ContentValues().apply {
                put(MediaStore.Downloads.DISPLAY_NAME, safeName)
                put(MediaStore.Downloads.MIME_TYPE, resolvedMime)
                put(MediaStore.Downloads.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS + "/DropRelay")
                put(MediaStore.Downloads.IS_PENDING, 1)
            }
            val itemUri = resolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)
                ?: return@withContext saveToAppFallbackDir(context, safeName, resolvedMime, writer)

            try {
                val bytes = resolver.openOutputStream(itemUri)?.use { out ->
                    writer(out)
                } ?: throw IOException("无法打开系统下载目录写入流")

                val doneValues = ContentValues().apply {
                    put(MediaStore.Downloads.IS_PENDING, 0)
                }
                resolver.update(itemUri, doneValues, null, null)
                return@withContext SavedDownloadResult(
                    displayName = safeName,
                    uri = itemUri,
                    mimeType = resolvedMime,
                    sizeBytes = bytes,
                )
            } catch (e: Exception) {
                runCatching { resolver.delete(itemUri, null, null) }
                throw e
            }
        }

        saveToAppFallbackDir(context, safeName, resolvedMime, writer)
    }

    private suspend fun saveToAppFallbackDir(
        context: Context,
        safeName: String,
        mimeType: String,
        writer: suspend (OutputStream) -> Long,
    ): SavedDownloadResult {
        val dir = File(context.filesDir, "downloads").apply { mkdirs() }
        val target = File(dir, "${System.currentTimeMillis()}_$safeName")
        val bytes = FileOutputStream(target).use { out ->
            writer(out)
        }
        val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", target)
        return SavedDownloadResult(
            displayName = safeName,
            uri = uri,
            mimeType = mimeType,
            sizeBytes = bytes,
        )
    }

    fun generateLocalQrBitmap(content: String, sizePx: Int = 560, darkColor: Int = 0xFF10131C.toInt()): Bitmap {
        val matrix = LocalQrCodec.encodeMatrix(content, sizePx)
        val w = matrix.width
        val h = matrix.height
        val pixels = IntArray(w * h) { idx ->
            val x = idx % w
            val y = idx / w
            if (matrix.get(x, y)) darkColor else 0xFFFFFFFF.toInt()
        }
        return Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888).apply {
            setPixels(pixels, 0, w, 0, 0, w, h)
        }
    }

    suspend fun decodeQrFromImageUri(context: Context, uri: Uri): String? = withContext(Dispatchers.IO) {
        val boundsOpts = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        context.contentResolver.openInputStream(uri)?.use {
            BitmapFactory.decodeStream(it, null, boundsOpts)
        }
        if (boundsOpts.outWidth <= 0 || boundsOpts.outHeight <= 0) return@withContext null

        var sample = 1
        while (boundsOpts.outWidth / sample > 1600 || boundsOpts.outHeight / sample > 1600) {
            sample *= 2
        }
        val decodeOpts = BitmapFactory.Options().apply {
            inSampleSize = sample
            inPreferredConfig = Bitmap.Config.ARGB_8888
        }
        val bmp = context.contentResolver.openInputStream(uri)?.use {
            BitmapFactory.decodeStream(it, null, decodeOpts)
        } ?: return@withContext null

        try {
            val w = bmp.width
            val h = bmp.height
            val pixels = IntArray(w * h)
            bmp.getPixels(pixels, 0, w, 0, 0, w, h)
            LocalQrCodec.decodeFromArgbPixels(pixels, w, h)
        } finally {
            bmp.recycle()
        }
    }

    fun formatBytes(bytes: Long): String {
        if (bytes <= 0L) return "0 B"
        val units = arrayOf("B", "KB", "MB", "GB", "TB")
        var v = bytes.toDouble()
        var idx = 0
        while (v >= 1024.0 && idx < units.lastIndex) {
            v /= 1024.0
            idx++
        }
        return if (idx == 0 || v >= 100.0) {
            "${v.toLong()} ${units[idx]}"
        } else {
            String.format(java.util.Locale.US, "%.1f %s", v, units[idx])
        }
    }

    fun formatDurationSeconds(seconds: Long): String {
        val s = seconds.coerceAtLeast(0L)
        if (s == 0L) return "0s"
        val d = s / 86400
        val h = (s % 86400) / 3600
        val m = (s % 3600) / 60
        val r = s % 60
        return when {
            d > 0 -> "${d}d ${h}h"
            h > 0 -> "${h}h ${m}m"
            m > 0 -> "${m}m ${r}s"
            else -> "${r}s"
        }
    }
}

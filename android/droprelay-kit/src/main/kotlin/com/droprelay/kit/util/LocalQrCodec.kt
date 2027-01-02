package com.droprelay.kit.util

import com.google.zxing.BarcodeFormat
import com.google.zxing.BinaryBitmap
import com.google.zxing.DecodeHintType
import com.google.zxing.EncodeHintType
import com.google.zxing.MultiFormatReader
import com.google.zxing.PlanarYUVLuminanceSource
import com.google.zxing.RGBLuminanceSource
import com.google.zxing.common.BitMatrix
import com.google.zxing.common.HybridBinarizer
import com.google.zxing.qrcode.QRCodeWriter
import com.google.zxing.qrcode.decoder.ErrorCorrectionLevel

/**
 * 100% local in-memory QR Code encoder & decoder powered by ZXing Core.
 * Guarantees `#key=` E2EE decryption fragments never leave the device.
 */
object LocalQrCodec {
    private val decodeHints = mapOf(
        DecodeHintType.POSSIBLE_FORMATS to listOf(BarcodeFormat.QR_CODE),
        DecodeHintType.CHARACTER_SET to "UTF-8",
        DecodeHintType.TRY_HARDER to true,
    )

    fun encodeMatrix(content: String, sizePx: Int = 512): BitMatrix {
        require(content.isNotBlank()) { "QR content cannot be blank" }
        val hints = mapOf(
            EncodeHintType.CHARACTER_SET to "UTF-8",
            EncodeHintType.ERROR_CORRECTION to ErrorCorrectionLevel.M,
            EncodeHintType.MARGIN to 2,
        )
        return QRCodeWriter().encode(content, BarcodeFormat.QR_CODE, sizePx, sizePx, hints)
    }

    fun decodeFromArgbPixels(pixels: IntArray, width: Int, height: Int): String? {
        if (width <= 0 || height <= 0 || pixels.size < width * height) return null
        val source = RGBLuminanceSource(width, height, pixels)
        return decodeSource(BinaryBitmap(HybridBinarizer(source)))
            ?: decodeSource(BinaryBitmap(HybridBinarizer(source.invert())))
    }

    fun decodeFromYuvPlane(
        yBytes: ByteArray,
        dataWidth: Int,
        dataHeight: Int,
    ): String? {
        if (dataWidth <= 0 || dataHeight <= 0 || yBytes.size < dataWidth * dataHeight) return null
        val source = PlanarYUVLuminanceSource(
            yBytes,
            dataWidth,
            dataHeight,
            0,
            0,
            dataWidth,
            dataHeight,
            false,
        )
        return decodeSource(BinaryBitmap(HybridBinarizer(source)))
    }

    private fun decodeSource(bitmap: BinaryBitmap): String? =
        try {
            MultiFormatReader().apply { setHints(decodeHints) }.decodeWithState(bitmap).text?.trim()
        } catch (_: Exception) {
            null
        }
}

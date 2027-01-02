package com.droprelay.kit.util

import com.droprelay.kit.p2p.P2pProtocol
import com.droprelay.kit.p2p.UnpackedP2pFrame
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ShareLinkParserAndQrTest {

    @Test
    fun `parses PIN codes, E2EE share links, and P2P pairing URLs`() {
        val pinOnly = ShareLinkParser.parse("4829")
        assertEquals(ParsedDropTarget.RelayCode(code = "4829"), pinOnly)

        val shareUrl = "http://154.88.65.173:8090/pan?code=a9k2m4#key=0123456789abcdef0123456789abcdef0123456789a"
        val parsedShare = ShareLinkParser.parse(shareUrl) as ParsedDropTarget.RelayCode
        assertEquals("A9K2M4", parsedShare.code)
        assertEquals("http://154.88.65.173:8090", parsedShare.serverOrigin)
        assertEquals("0123456789abcdef0123456789abcdef0123456789a", parsedShare.e2eeKey)

        val p2pUrl = "http://154.88.65.173:8090/p2p?connect=654321"
        val parsedP2p = ShareLinkParser.parse(p2pUrl) as ParsedDropTarget.P2pPeer
        assertEquals("654321", parsedP2p.peerId)
        assertEquals("http://154.88.65.173:8090", parsedP2p.serverOrigin)
    }

    @Test
    fun `local ZXing QR encoder and ARGB decoder roundtrip E2EE URL without network`() {
        val secretUrl = "http://154.88.65.173:8090/txt?code=7391#key=AbCdEfGhIjKlMnOpQrStUvWxYz0123456789_-AbCdE"
        val matrix = LocalQrCodec.encodeMatrix(secretUrl, sizePx = 320)
        val w = matrix.width
        val h = matrix.height
        val pixels = IntArray(w * h) { idx ->
            val x = idx % w
            val y = idx / w
            if (matrix.get(x, y)) 0xFF10131C.toInt() else 0xFFFFFFFF.toInt()
        }

        val decoded = LocalQrCodec.decodeFromArgbPixels(pixels, w, h)
        assertEquals(secretUrl, decoded)
    }

    @Test
    fun `P2P binary frame v1 packing and unpacking matches Web p2p_js`() {
        val payload = ByteArray(1024) { (it and 0xff).toByte() }
        val packed = P2pProtocol.packBinaryChunkFrame("tx_98765_abc", chunkIndex = 42, payload = payload)
        assertEquals(0x44.toByte(), packed[0])
        assertEquals(0x52.toByte(), packed[1])
        assertEquals(0x01.toByte(), packed[2])

        val unpacked = P2pProtocol.unpackBinaryChunkFrame(packed) as? UnpackedP2pFrame.Single
        assertNotNull(unpacked)
        assertEquals("tx_98765_abc", unpacked!!.transferId)
        assertEquals(42, unpacked.index)
        assertArrayEquals(payload, unpacked.bytes)

        val nick = P2pProtocol.generateEnglishNickname()
        assertTrue(Regex("^[A-Z][a-z]+[A-Z][a-z]+\\d{2}$").matches(nick))
    }
}

package com.droprelay.kit.crypto

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import java.io.ByteArrayOutputStream
import java.util.Random

class DropRelayE2eeTest {

    @Test
    fun `key generation, URL fragment extraction and parsing match Web ViE2EE`() {
        val generated = DropRelayE2ee.generateKey()
        assertEquals(32, generated.keyBytes.size)
        assertTrue(generated.keyString.length in 42..44)

        val url = "http://154.88.65.173:8090/pan?code=4829#key=${generated.keyString}"
        assertEquals(generated.keyString, DropRelayE2ee.extractKeyStringFromHash(url))

        val parsedFromUrl = DropRelayE2ee.parseKey(url)
        assertNotNull(parsedFromUrl)
        assertArrayEquals(generated.keyBytes, parsedFromUrl!!.keyBytes)

        // Plain URL without fragment must NEVER return a key
        assertEquals("", DropRelayE2ee.extractKeyStringFromHash("http://154.88.65.173:8090/pan?code=4829"))
        assertNull(DropRelayE2ee.parseKey("http://154.88.65.173:8090/pan?code=4829"))
    }

    @Test
    fun `DRM1 metadata and DRT1 text envelopes roundtrip and reject wrong key`() {
        val keyA = DropRelayE2ee.generateKey()
        val keyB = DropRelayE2ee.generateKey()

        val meta = E2eeMetadataPayload(
            v = 1,
            kind = "pan",
            title = "机密构建产物 APK",
            files = listOf(
                E2eeFileMeta(id = "0", name = "DropRelay-v1.2.10.apk", mime = "application/vnd.android.package-archive", size = 18_420_000L),
            ),
        )
        val encMeta = DropRelayE2ee.encryptMeta(keyA.keyBytes, meta)
        assertTrue(encMeta.startsWith("DRM1."))
        assertEquals(meta, DropRelayE2ee.decryptMeta(keyA.keyBytes, encMeta))

        val secretText = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI... 阅后即焚密钥 🔥"
        val encText = DropRelayE2ee.encryptText(keyA.keyBytes, secretText)
        assertTrue(encText.startsWith("DRT1."))
        assertEquals(secretText, DropRelayE2ee.decryptText(keyA.keyBytes, encText))

        try {
            DropRelayE2ee.decryptText(keyB.keyBytes, encText)
            fail("Expected DropRelayE2eeException when decrypting with wrong key")
        } catch (expected: DropRelayE2eeException) {
            assertEquals("E2EE_DECRYPT_FAILED", expected.code)
        }
    }

    @Test
    fun `DRE2EE01 multi-segment streaming range encryption matches streaming decryption`() {
        val key = DropRelayE2ee.generateKey()
        val nonce = DropRelayE2ee.generateNonce12()
        // 9.3 MiB crosses 3 segments (4 MiB + 4 MiB + 1.3 MiB)
        val plainSize = 9 * 1024 * 1024 + 317_911
        val plain = ByteArray(plainSize).also { Random(42L).nextBytes(it) }

        val totalEncSize = DropRelayE2ee.encryptedFileSize(plainSize.toLong())
        assertEquals(32L + plainSize + 3L * 16L, totalEncSize)

        // Simulate arbitrary uneven chunked upload ranges (e.g. 5 MiB + remaining)
        val split = 5 * 1024 * 1024 + 123L
        val chunk1 = DropRelayE2ee.readEncryptedRange(
            keyBytes = key.keyBytes,
            baseNonce12 = nonce,
            plainSize = plainSize.toLong(),
            encStart = 0L,
            encEnd = split,
            readPlainSlice = { off, len -> plain.copyOfRange(off.toInt(), off.toInt() + len) },
        )
        val chunk2 = DropRelayE2ee.readEncryptedRange(
            keyBytes = key.keyBytes,
            baseNonce12 = nonce,
            plainSize = plainSize.toLong(),
            encStart = split,
            encEnd = totalEncSize,
            readPlainSlice = { off, len -> plain.copyOfRange(off.toInt(), off.toInt() + len) },
        )

        val fullEncrypted = ByteArray(totalEncSize.toInt())
        System.arraycopy(chunk1, 0, fullEncrypted, 0, chunk1.size)
        System.arraycopy(chunk2, 0, fullEncrypted, chunk1.size, chunk2.size)

        val out = ByteArrayOutputStream()
        val written = DropRelayE2ee.decryptStream(key.keyBytes, fullEncrypted.inputStream(), out)
        assertEquals(plainSize.toLong(), written)
        assertArrayEquals(plain, out.toByteArray())
    }
}

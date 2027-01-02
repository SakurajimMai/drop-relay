package com.droprelay.kit.network

import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okio.Buffer
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.io.ByteArrayOutputStream

class DropRelayClientTest {
    private lateinit var server: MockWebServer
    private lateinit var client: DropRelayClient

    @Before
    fun setUp() {
        server = MockWebServer()
        server.start()
        client = DropRelayClient(server.url("/").toString())
    }

    @After
    fun tearDown() {
        server.shutdown()
    }

    @Test
    fun `E2EE text upload and extraction roundtrip preserves zero-knowledge plaintext`() = runTest {
        server.enqueue(
            MockResponse()
                .setResponseCode(201)
                .setBody("""{"ok":true,"manage_token":"mt_123","item":{"code":"8392","kind":"txt","e2ee":true,"total_size":128,"file_count":1}}"""),
        )

        val created = client.createText(
            content = "Top secret token: vtk_live_987654321",
            title = "API 凭据",
            ttlSeconds = 600,
            burnAfterRead = true,
            e2ee = true,
        )
        assertEquals("8392", created.item.code)
        assertTrue(created.shareUrl.contains("#key=${created.e2eeKeyString}"))

        val recordedPost = server.takeRequest()
        val postedJson = recordedPost.body.readUtf8()
        // Server must NEVER receive raw plaintext or raw title when E2EE is enabled
        assertFalse(postedJson.contains("vtk_live_987654321"))
        assertFalse(postedJson.contains("API 凭据"))
        assertTrue(postedJson.contains("DRT1."))
        assertTrue(postedJson.contains("DRM1."))

        // Extract encrypted envelope from body to simulate server returning it on /extract
        val contentEnvelope = Regex(""""content"\s*:\s*"([^"]+)"""").find(postedJson)!!.groupValues[1]
        val metaEnvelope = Regex(""""e2ee_meta"\s*:\s*"([^"]+)"""").find(postedJson)!!.groupValues[1]

        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody(
                    """{"ok":true,"content":"$contentEnvelope","item":{"code":"8392","kind":"txt","e2ee":true,"e2ee_meta":"$metaEnvelope","burn_after_read":true,"burned_now":true}}""",
                ),
        )

        // First extract without key -> holds ciphertext safely in memory without losing burn-after-read note
        val lockedBundle = client.extractItem(code = "8392", e2eeKeyInput = "")
        assertTrue(lockedBundle.needsE2eeKey)

        // Decrypt cached bundle offline using #key=
        val unlocked = client.decryptCachedBundle(lockedBundle, created.e2eeKeyString)
        assertFalse(unlocked.needsE2eeKey)
        assertEquals("Top secret token: vtk_live_987654321", unlocked.textContent)
        assertEquals("API 凭据", unlocked.item.title)
    }

    @Test
    fun `chunked E2EE file upload and streaming decrypted download roundtrip`() = runTest {
        val originalBytes = "Hello from DropRelay Native Android Compose Client! 🚀".repeat(120).encodeToByteArray()

        server.enqueue(
            MockResponse()
                .setResponseCode(201)
                .setBody("""{"ok":true,"upload_id":"up_1","upload_token":"ut_1","chunk_size":8388608,"total_size":${originalBytes.size + 48}}"""),
        )
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody("""{"ok":true,"file_index":0,"file_received_bytes":${originalBytes.size + 48},"file_complete":true,"complete":true}"""),
        )
        server.enqueue(
            MockResponse()
                .setResponseCode(201)
                .setBody(
                    """{"ok":true,"manage_token":"mt_pan","item":{"code":"5104","kind":"pan","e2ee":true,"file_count":1,"files":[{"id":"f0","name":"encrypted_1.drvault","mime_type":"application/octet-stream","size":${originalBytes.size + 48}}]}}""",
                ),
        )

        val bundle = client.uploadFilesChunked(
            kind = "pan",
            files = listOf(
                UploadSourceFile(
                    name = "architecture.txt",
                    mimeType = "text/plain",
                    size = originalBytes.size.toLong(),
                    readSlice = { off, len -> originalBytes.copyOfRange(off.toInt(), off.toInt() + len) },
                ),
            ),
            title = "设计文档",
            e2ee = true,
        )

        assertEquals("5104", bundle.item.code)
        assertEquals("architecture.txt", bundle.item.files.first().name)

        val initReq = server.takeRequest()
        assertEquals("/api/upload/init", initReq.path)
        val chunkReq = server.takeRequest()
        assertTrue(chunkReq.path!!.startsWith("/api/upload/up_1/chunk"))
        val uploadedCipherBytes = chunkReq.body.readByteArray()
        val completeReq = server.takeRequest()
        assertEquals("/api/upload/up_1/complete", completeReq.path)

        // Now verify streaming download decrypts DRE2EE01 back to exact originalBytes
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setBody(Buffer().write(uploadedCipherBytes)),
        )
        val downloadedOut = ByteArrayOutputStream()
        client.downloadSingleFile(
            code = "5104",
            fileId = "f0",
            output = downloadedOut,
            isE2ee = true,
            e2eeKeyString = bundle.e2eeKeyString,
        )
        assertArrayEquals(originalBytes, downloadedOut.toByteArray())
    }
}

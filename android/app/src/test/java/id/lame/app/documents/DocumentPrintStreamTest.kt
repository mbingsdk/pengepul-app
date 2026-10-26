package id.lame.app.documents

import kotlinx.coroutines.*
import org.junit.Assert.*
import org.junit.Test
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.OutputStream

class DocumentPrintStreamTest {
    @Test fun exactBoundedCopyCancellationAndSpoolFailure() = runBlocking<Unit> {
        val bytes = ByteArray(DOCUMENT_MAX_BYTES.toInt()) { (it % 251).toByte() }
        val output = ByteArrayOutputStream()
        var checks = 0
        assertEquals(DOCUMENT_MAX_BYTES, copyPrintBytes(ByteArrayInputStream(bytes), output) { checks++ })
        assertArrayEquals(bytes, output.toByteArray()); assertTrue(checks > 250)
        val over = ByteArrayOutputStream()
        try { copyPrintBytes(ByteArrayInputStream(bytes + byteArrayOf(1)), over) {}; fail() }
        catch (e: DocumentFault) { assertEquals("LIMIT", e.code) }
        assertEquals(DOCUMENT_MAX_BYTES, over.size().toLong())
        val cancelled = ByteArrayOutputStream(); checks = 0
        try {
            copyPrintBytes(ByteArrayInputStream(bytes), cancelled) {
                if (++checks == 3) throw CancellationException("cancel fixture")
            }; fail()
        } catch (_: CancellationException) { assertEquals(65536, cancelled.size()) }
        try {
            copyPrintBytes(ByteArrayInputStream(bytes), object : OutputStream() {
                override fun write(value: Int) { throw IOException("spool unavailable") }
            }) {}; fail()
        } catch (_: IOException) { /* No successful result from a failed destination. */ }
    }
    @Test fun handoffMessagesNeverClaimDeliveryOrPhysicalPrinting() {
        assertTrue(DocumentHandoff.SAVE.message.startsWith("Penyimpanan selesai"))
        assertTrue(DocumentHandoff.EXTERNAL.message.contains("belum dikonfirmasi"))
        assertTrue(DocumentHandoff.PRINT.message.contains("belum dikonfirmasi"))
        assertTrue(documentProblem("NO_PRINT_SERVICE").contains("tidak tersedia"))
    }
}

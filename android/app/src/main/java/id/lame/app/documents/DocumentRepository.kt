package id.lame.app.documents

import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.pdf.PdfRenderer
import android.os.ParcelFileDescriptor
import androidx.core.graphics.createBitmap
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import java.io.File
import java.util.UUID
import kotlin.coroutines.coroutineContext

class DocumentRepository(val access: DocumentAccess, private val transport: DocumentTransport,
    private val root: File, private val credential: (DocumentKind, String) -> String) {
    // No existing file is a download fallback, even when the same ref is retried.
    suspend fun fetch(ref: DocumentRef): AuthorizedDocument {
        var pending: File? = null
        var published: File? = null
        try { return withContext(Dispatchers.IO) {
        val grant = access.require(ref)
        val bearer = authorization(ref)
        val directory = File(root, "preview").apply { mkdirs() }
        val part = File(directory, "${UUID.randomUUID()}.part").also { pending = it }
        val complete = File(directory, "${UUID.randomUUID()}.pdf").also { published = it }
        try {
            val downloaded = transport.download(ref, bearer, part)
            checkPDFEnvelope(part)
            inspectPDF(part)
            coroutineContext.ensureActive()
            if (access.require(ref) != grant || authorization(ref) != bearer) throw DocumentFault("ACCESS_REQUIRED")
            if (!part.renameTo(complete)) throw DocumentFault("INVALID_RESPONSE")
            AuthorizedDocument(ref, complete, downloaded.digest, grant)
        } catch (e: Exception) {
            part.delete(); complete.delete()
            if (e is DocumentFault && e.code == "ACCESS_REQUIRED") access.block(ref, grant)
            throw e
        }
            } } catch (e: Exception) {
            // withContext may cancel delivery after rename; retain ownership until
            // the caller actually receives the result and remove both artifacts.
            withContext(kotlinx.coroutines.NonCancellable + Dispatchers.IO) { pending?.delete(); published?.delete() }
            throw e
        }
    }
    private fun authorization(ref: DocumentRef): String = try { credential(ref.kind, ref.business) }
        catch (_: Exception) { throw DocumentFault("ACCESS_REQUIRED") }
    suspend fun validate(document: AuthorizedDocument) {
        if (access.require(document.ref) != document.grant) throw DocumentFault("ACCESS_REQUIRED")
    }
}

// Always called off the main thread. The renderer and each descriptor/page have
// one owner and close in the same call; never cache 50 decoded page bitmaps.
fun inspectPDF(file: File): Int = try {
    ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY).use { fd ->
        PdfRenderer(fd).use { renderer ->
            if (renderer.pageCount !in 1..50) throw DocumentFault("LIMIT")
            repeat(renderer.pageCount) { n -> renderer.openPage(n).use {
                if (it.width <= 0 || it.height <= 0 || it.width > 20000 || it.height > 20000) throw DocumentFault("LIMIT")
            } }
            renderer.pageCount
        }
    }
} catch (e: DocumentFault) { throw e } catch (_: Exception) { throw DocumentFault("INVALID_RESPONSE") }

suspend fun renderDocumentPage(file: File, page: Int): Pair<Bitmap, Int> = withContext(Dispatchers.IO) {
    try {
        ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY).use { fd ->
            PdfRenderer(fd).use { renderer ->
                renderer.openPage(page.coerceIn(0, renderer.pageCount - 1)).use { p ->
                    // At most 2 megapixels / 8 MiB, independent of zoom/page count.
                    val scale = minOf(1400.0 / p.width, 1800.0 / p.height, kotlin.math.sqrt(2_000_000.0 / p.width / p.height))
                    val bitmap = createBitmap((p.width * scale).toInt().coerceAtLeast(1), (p.height * scale).toInt().coerceAtLeast(1), Bitmap.Config.ARGB_8888)
                    try {
                        bitmap.eraseColor(Color.WHITE)
                        p.render(bitmap, null, null, PdfRenderer.Page.RENDER_MODE_FOR_DISPLAY)
                        coroutineContext.ensureActive()
                        bitmap to renderer.pageCount
                    } catch (e: Exception) { bitmap.recycle(); throw e }
                }
            }
        }
    } catch (e: kotlinx.coroutines.CancellationException) { throw e }
    catch (e: DocumentFault) { throw e }
    catch (_: Exception) { throw DocumentFault("INVALID_RESPONSE") }
}

package id.lame.app.documents

import android.app.Activity
import android.content.Context
import android.content.pm.PackageManager
import android.os.Bundle
import android.os.CancellationSignal
import android.os.ParcelFileDescriptor
import android.print.PageRange
import android.print.PrintAttributes
import android.print.PrintDocumentAdapter
import android.print.PrintDocumentInfo
import android.print.PrintManager
import kotlinx.coroutines.*
import java.io.InputStream
import java.io.OutputStream
import kotlin.coroutines.coroutineContext

fun documentPrintAttributes(): PrintAttributes = PrintAttributes.Builder()
    .setMediaSize(PrintAttributes.MediaSize.ISO_A4)
    .setColorMode(PrintAttributes.COLOR_MODE_COLOR)
    .setMinMargins(PrintAttributes.Margins.NO_MARGINS).build()

// No source file ownership passes to Android: the adapter retains only identity
// and validated metadata, and downloads anew for EVERY onWrite (including preview).
suspend fun prepareDocumentPrint(repository: DocumentRepository, document: AuthorizedDocument,
    ended: (String?) -> Unit = {}): DocumentPrintAdapter {
    repository.validate(document)
    val pages = withContext(Dispatchers.IO) { inspectPDF(document.file) }
    repository.validate(document)
    return DocumentPrintAdapter(repository, document.ref, document.grant, document.digest, pages, ended)
}

fun handoffDocumentPrint(activity: Activity, adapter: DocumentPrintAdapter) {
    try {
        if (!activity.packageManager.hasSystemFeature(PackageManager.FEATURE_PRINTING)) throw DocumentFault("NO_PRINT_SERVICE")
        val manager = activity.getSystemService(Context.PRINT_SERVICE) as? PrintManager
            ?: throw DocumentFault("NO_PRINT_SERVICE")
        manager.print(adapter.jobName, adapter, documentPrintAttributes())
    } catch (e: Exception) {
        adapter.onFinish()
        if (e is DocumentFault) throw e
        throw DocumentFault("NO_PRINT_SERVICE")
    }
}

internal suspend fun copyPrintBytes(input: InputStream, output: OutputStream, verify: suspend () -> Unit): Long {
    val bytes = ByteArray(32768)
    var count = 0L
    while (true) {
        coroutineContext.ensureActive(); verify()
        val n = input.read(bytes)
        if (n < 0) break
        count += n
        if (count > DOCUMENT_MAX_BYTES) throw DocumentFault("LIMIT")
        output.write(bytes, 0, n)
    }
    output.flush(); verify(); coroutineContext.ensureActive()
    return count
}

class DocumentPrintAdapter internal constructor(private val repository: DocumentRepository,
    private val ref: DocumentRef, private val grant: DocumentGrant, private val digest: String,
    val pageCount: Int, private val ended: (String?) -> Unit) : PrintDocumentAdapter() {
    val jobName = ref.filename
    private val lifetime = SupervisorJob()
    private val scope = CoroutineScope(lifetime + Dispatchers.Main.immediate)
    private var task: Job? = null
    private var watching: Job? = null
    private var destination: ParcelFileDescriptor? = null
    private var finished = false
    @Volatile private var denied = false
    private var failure: String? = null

    override fun onStart() {
        if (watching != null || finished) return
        watching = scope.launch {
            repository.access.watch(ref).collect { current ->
                if (current != grant) {
                    denied = true; failure = "ACCESS_REQUIRED"
                    task?.cancel(); closeDestination()
                }
            }
        }
    }

    private suspend fun verify() {
        if (denied || repository.access.require(ref) != grant) throw DocumentFault("ACCESS_REQUIRED")
    }

    override fun onLayout(oldAttributes: PrintAttributes?, newAttributes: PrintAttributes,
        cancellationSignal: CancellationSignal, callback: LayoutResultCallback, extras: Bundle?) {
        if (finished || cancellationSignal.isCanceled) { callback.onLayoutCancelled(); return }
        onStart()
        task = scope.launch(start = CoroutineStart.UNDISPATCHED) {
            try {
                val info = layoutInfo(newAttributes)
                ensureActive()
                callback.onLayoutFinished(info, oldAttributes == null)
            } catch (_: CancellationException) {
                if (denied) callback.onLayoutFailed(documentProblem("ACCESS_REQUIRED")) else callback.onLayoutCancelled()
            } catch (e: Exception) {
                failure = (e as? DocumentFault)?.code ?: "PRINT_FAILED"
                callback.onLayoutFailed(documentProblem(failure!!))
            } finally { cancellationSignal.setOnCancelListener(null) }
        }.also { job -> cancellationSignal.setOnCancelListener { job.cancel() } }
    }

    internal suspend fun layoutInfo(attributes: PrintAttributes): PrintDocumentInfo {
        verify()
        val a4 = PrintAttributes.MediaSize.ISO_A4
        val media = attributes.mediaSize
        if (media?.widthMils != a4.widthMils || media.heightMils != a4.heightMils) throw DocumentFault("PRINT_A4")
        return PrintDocumentInfo.Builder(jobName).setContentType(PrintDocumentInfo.CONTENT_TYPE_DOCUMENT)
            .setPageCount(pageCount).build()
    }

    // The exact adapter write path is suspendable so tests can supply real file
    // descriptors without fabricating Android's package-private callback classes.
    internal suspend fun spool(pages: Array<out PageRange>, target: ParcelFileDescriptor) {
        var fresh: AuthorizedDocument? = null
        try {
            if (finished) throw CancellationException("Print session ended")
            if (pages.size != 1 || pages[0] != PageRange.ALL_PAGES && pages[0] != PageRange(0, pageCount - 1))
                throw DocumentFault("PRINT_ALL_PAGES")
            withTimeout(30000) {
                verify()
                fresh = repository.fetch(ref)
                val document = fresh!!
                if (document.grant != grant || document.digest != digest) throw DocumentFault("ACCESS_REQUIRED")
                withContext(Dispatchers.IO) {
                    if (inspectPDF(document.file) != pageCount) throw DocumentFault("RETRY_REQUIRED")
                    ParcelFileDescriptor.AutoCloseOutputStream(target).use { output ->
                        document.file.inputStream().use { input ->
                            val count = copyPrintBytes(input, output) { verify() }
                            if (count != document.file.length()) throw DocumentFault("INVALID_RESPONSE")
                        }
                    }
                }
                verify()
            }
        } finally {
            runCatching { target.close() }
            withContext(NonCancellable) { withContext(Dispatchers.IO) { fresh?.file?.delete() } }
        }
    }

    override fun onWrite(pages: Array<out PageRange>, destination: ParcelFileDescriptor,
        cancellationSignal: CancellationSignal, callback: WriteResultCallback) {
        if (finished || cancellationSignal.isCanceled) { destination.close(); callback.onWriteCancelled(); return }
        onStart()
        this.destination = destination
        task = scope.launch(start = CoroutineStart.UNDISPATCHED) {
            var result: String? = null
            try {
                spool(pages, destination)
            } catch (_: CancellationException) {
                result = if (denied) "ACCESS_REQUIRED" else if (cancellationSignal.isCanceled || finished) "CANCELLED" else "PRINT_FAILED"
            } catch (e: Exception) {
                result = if (denied) "ACCESS_REQUIRED" else (e as? DocumentFault)?.code ?: "PRINT_FAILED"
            } finally {
                cancellationSignal.setOnCancelListener(null)
                closeDestination()
                if (result == null && denied) result = "ACCESS_REQUIRED"
                if (result == null && (finished || cancellationSignal.isCanceled)) result = "CANCELLED"
                if (result == null) { failure = null; callback.onWriteFinished(arrayOf(PageRange(0, pageCount - 1))) }
                else if (result == "CANCELLED") callback.onWriteCancelled()
                else { failure = result; callback.onWriteFailed(documentProblem(result)) }
            }
        }.also { job -> cancellationSignal.setOnCancelListener { job.cancel(); runCatching { destination.close() } } }
    }

    private fun closeDestination() { runCatching { destination?.close() }; destination = null }
    override fun onFinish() {
        if (finished) return
        finished = true
        lifetime.cancel(); closeDestination()
        // Source cleanup belongs to the write coroutine's finally, after IO exits.
        ended(failure)
    }
}

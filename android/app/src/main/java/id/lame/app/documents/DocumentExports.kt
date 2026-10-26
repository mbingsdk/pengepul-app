package id.lame.app.documents

import android.content.ClipData
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.ParcelFileDescriptor
import androidx.core.content.FileProvider
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.Worker
import androidx.work.WorkerParameters
import id.lame.app.LameApplication
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.NonCancellable
import kotlin.coroutines.coroutineContext
import org.json.JSONObject
import java.io.File
import java.io.FileNotFoundException
import java.util.UUID
import java.util.concurrent.TimeUnit

fun documentSaveIntent(ref: DocumentRef) = Intent(Intent.ACTION_CREATE_DOCUMENT).apply {
    addCategory(Intent.CATEGORY_OPENABLE); type = "application/pdf"
    putExtra(Intent.EXTRA_TITLE, ref.filename)
}
fun documentExternalIntent(uri: Uri, share: Boolean): Intent {
    require(uri.scheme == "content")
    return Intent(if (share) Intent.ACTION_SEND else Intent.ACTION_VIEW).apply {
        if (share) { type = "application/pdf"; putExtra(Intent.EXTRA_STREAM, uri) }
        else setDataAndType(uri, "application/pdf")
        clipData = ClipData.newRawUri("PDF", uri)
        addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
    }
}

// The URI comes only from an explicit ACTION_CREATE_DOCUMENT result.
suspend fun saveDocument(context: Context, repository: DocumentRepository, d: AuthorizedDocument, uri: Uri) {
    if (uri.scheme != "content") throw DocumentFault("EXPORT_FAILED")
    try {
        withContext(Dispatchers.IO) {
            repository.validate(d)
            context.contentResolver.openOutputStream(uri, "wt")?.use { output ->
                d.file.inputStream().use { input ->
                    val bytes = ByteArray(65536)
                    while (true) {
                        coroutineContext.ensureActive(); repository.validate(d)
                        val n = input.read(bytes); if (n < 0) break
                        output.write(bytes, 0, n)
                    }
                }
                output.flush(); repository.validate(d)
            } ?: throw DocumentFault("EXPORT_FAILED")
        }
    } catch (e: Exception) {
        withContext(NonCancellable + Dispatchers.IO) {
            runCatching { android.provider.DocumentsContract.deleteDocument(context.contentResolver, uri) }
        }
        throw e
    }
}

class DocumentExports(private val context: Context) {
    private val shares = File(context.cacheDir, "document-shares")
    private val permits = File(context.cacheDir, "document-private/permits")
    private val repository get() = (context.applicationContext as LameApplication).container.documentRepository
    suspend fun publish(d: AuthorizedDocument): Uri = withContext(Dispatchers.IO) {
        repository.validate(d)
        val id = UUID.randomUUID().toString()
        val directory = File(shares, id).apply { mkdirs() }
        val metadata = File(permits.apply { mkdirs() }, "$id.json")
        try {
            val part = File(directory, "download.part")
            d.file.inputStream().use { input -> part.outputStream().use { input.copyTo(it) } }
            repository.validate(d)
            val file = File(directory, d.ref.filename)
            // Permit remains outside the FileProvider path; never contains bearer.
            metadata.writeText(JSONObject().apply {
                put("kind", d.ref.kind.name); put("business", d.ref.business); put("actor", d.ref.actor)
                put("source", d.ref.source); put("version", d.ref.version ?: "")
                put("binding", binding(d.grant)); put("created", System.currentTimeMillis())
            }.toString())
            if (!part.renameTo(file)) throw DocumentFault("EXPORT_FAILED")
            val uri = FileProvider.getUriForFile(context, "${context.packageName}.documents", file)
            WorkManager.getInstance(context).enqueue(OneTimeWorkRequestBuilder<DocumentCleanupWorker>()
                .setInitialDelay(DOCUMENT_RETENTION_MS, TimeUnit.MILLISECONDS).build())
            uri
        } catch (e: Exception) { directory.deleteRecursively(); metadata.delete(); throw e }
    }
    // Checked on every external open, including after process restart.
    suspend fun permitted(uri: Uri): Boolean = try {
        val segments = uri.pathSegments
        if (segments.size != 3 || segments[0] != "pdf" || !documentId(segments[1])) false
        else {
            val p = JSONObject(File(permits, "${segments[1]}.json").readText())
            val age = Math.subtractExact(System.currentTimeMillis(), p.getLong("created"))
            val ref = DocumentRef(DocumentKind.valueOf(p.getString("kind")), p.getString("business"), p.getString("actor"),
                p.getString("source"), p.getString("version").ifEmpty { null })
            age in 0 until DOCUMENT_RETENTION_MS && segments[2] == ref.filename &&
                binding(repository.access.require(ref)) == p.getString("binding")
        }
    } catch (_: Exception) { false }
    suspend fun cleanup() = withContext(Dispatchers.IO) {
        shares.listFiles()?.filter { documentId(it.name) && it.isDirectory }?.forEach { directory ->
            val pdf = directory.listFiles()?.singleOrNull { it.extension == "pdf" }
            val uri = pdf?.let { FileProvider.getUriForFile(context, "${context.packageName}.documents", it) }
            val age = System.currentTimeMillis() - directory.lastModified()
            if (uri != null && !permitted(uri) || uri == null && (age < 0 || age >= DOCUMENT_RETENTION_MS)) {
                if (uri != null) context.revokeUriPermission(uri, Intent.FLAG_GRANT_READ_URI_PERMISSION)
                directory.deleteRecursively(); File(permits, "${directory.name}.json").delete()
            }
        }
        // Abandoned preview/partial files after process death; active previews
        // are deleted by their ViewModel and never reused after restart.
        File(context.cacheDir, "document-private/preview").listFiles()?.forEach {
            val age = System.currentTimeMillis() - it.lastModified()
            if (age < 0 || age >= DOCUMENT_RETENTION_MS) it.delete()
        }
    }
    private fun binding(g: DocumentGrant) = id.lame.app.purchase.sync.sha256(
        "${g.module}|${g.business}|${g.actor}|${g.device}|${g.role}|${g.scopes.sorted()}|${g.expires}|${g.server}|${g.fetched}|${g.blocked}")
}

class DocumentFileProvider : FileProvider() {
    override fun openFile(uri: Uri, mode: String): ParcelFileDescriptor {
        val allowed = mode == "r" && runBlocking(Dispatchers.IO) { DocumentExports(requireNotNull(context)).permitted(uri) }
        if (!allowed) throw FileNotFoundException("Document access unavailable")
        return super.openFile(uri, mode) ?: throw FileNotFoundException("Document unavailable")
    }
}
class DocumentCleanupWorker(context: Context, parameters: WorkerParameters) : Worker(context, parameters) {
    override fun doWork(): Result = try {
        runBlocking { DocumentExports(applicationContext).cleanup() }
        if (File(applicationContext.cacheDir, "document-shares").listFiles().orEmpty().isNotEmpty() ||
            File(applicationContext.cacheDir, "document-private/preview").listFiles().orEmpty().isNotEmpty()) {
            WorkManager.getInstance(applicationContext).enqueue(OneTimeWorkRequestBuilder<DocumentCleanupWorker>()
                .setInitialDelay(DOCUMENT_RETENTION_MS, TimeUnit.MILLISECONDS).build())
        }
        Result.success()
    } catch (_: Exception) { Result.retry() }
}

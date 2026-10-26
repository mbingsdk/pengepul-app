package id.lame.app.documents

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import kotlinx.coroutines.launch
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.CoroutineStart
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.OkHttpClient
import okhttp3.Request
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.io.RandomAccessFile
import java.util.concurrent.TimeUnit
import kotlin.coroutines.coroutineContext

interface DocumentTransport {
    suspend fun download(ref: DocumentRef, authorization: String, target: File): DownloadedDocument
}
// Dedicated client: no interceptor, redirect, authenticator or disk cache.
class HttpDocumentTransport(baseUrl: String) : DocumentTransport {
    private val base: HttpUrl = baseUrl.toHttpUrl()
    private val client = OkHttpClient.Builder().followRedirects(false).followSslRedirects(false)
        .retryOnConnectionFailure(false).callTimeout(20, TimeUnit.SECONDS).build()
    override suspend fun download(ref: DocumentRef, authorization: String, target: File): DownloadedDocument = withContext(Dispatchers.IO) {
        val url = base.newBuilder().addPathSegments("v1/documents").addPathSegment(ref.kind.name)
            .addPathSegment(ref.source).addPathSegment("pdf").apply { ref.version?.let { addQueryParameter("version_id", it) } }.build()
        val call = client.newCall(Request.Builder().url(url).header("Authorization", authorization)
            .header("Accept", "application/pdf").header("Accept-Encoding", "identity").header("Cache-Control", "no-store").build())
        val cancellation = launch(Dispatchers.IO, start = CoroutineStart.UNDISPATCHED) {
            try { awaitCancellation() } finally { call.cancel() }
        }
        try {
            call.execute().use { response ->
                if (response.code != 200) throw DocumentFault(when (response.code) {
                    401, 403 -> "ACCESS_REQUIRED"; 404 -> "NOT_FOUND"; 409 -> "RETRY_REQUIRED"; 422 -> "LIMIT"; else -> "INVALID_RESPONSE"
                })
                val body = response.body ?: throw DocumentFault("INVALID_RESPONSE")
                val digest = response.headers.values("X-Lame-Document-SHA256").singleOrNull()
                if (response.headers.values("Content-Type").singleOrNull()?.lowercase() != "application/pdf" ||
                    digest == null || !Regex("[a-fA-F0-9]{64}").matches(digest) ||
                    !response.headers.values("Cache-Control").flatMap { it.split(",") }.any { it.trim().equals("no-store", true) } ||
                    response.header("Content-Encoding")?.let { !it.equals("identity", true) } == true) throw DocumentFault("INVALID_RESPONSE")
                val expected = body.contentLength()
                if (expected > DOCUMENT_MAX_BYTES) throw DocumentFault("LIMIT")
                var count = 0L
                FileOutputStream(target).use { output ->
                    body.byteStream().use { input ->
                        val buffer = ByteArray(8192)
                        while (true) {
                            coroutineContext.ensureActive()
                            val n = input.read(buffer)
                            if (n < 0) break
                            count += n
                            if (count > DOCUMENT_MAX_BYTES) throw DocumentFault("LIMIT")
                            output.write(buffer, 0, n)
                        }
                    }
                    output.fd.sync()
                }
                if (expected >= 0 && count != expected) throw DocumentFault("INVALID_RESPONSE")
                checkPDFEnvelope(target)
                DownloadedDocument(target, digest.lowercase())
            }
        } catch (e: Exception) {
            target.delete()
            coroutineContext.ensureActive()
            if (e is IOException) throw DocumentFault("OFFLINE")
            throw e
        } finally { cancellation.cancel(); call.cancel() }
    }
}
fun checkPDFEnvelope(file: File) {
    if (file.length() !in 16..DOCUMENT_MAX_BYTES) throw DocumentFault("INVALID_RESPONSE")
    RandomAccessFile(file, "r").use { input ->
        val prefix = ByteArray(8); input.readFully(prefix)
        if (!prefix.toString(Charsets.US_ASCII).startsWith("%PDF-")) throw DocumentFault("INVALID_RESPONSE")
        val tail = ByteArray(minOf(1024L, input.length()).toInt())
        input.seek(input.length() - tail.size); input.readFully(tail)
        if (!tail.toString(Charsets.US_ASCII).trimEnd().endsWith("%%EOF")) throw DocumentFault("INVALID_RESPONSE")
    }
}

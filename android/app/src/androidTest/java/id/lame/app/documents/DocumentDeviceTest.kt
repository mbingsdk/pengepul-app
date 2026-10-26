package id.lame.app.documents

import android.content.Context
import android.content.Intent
import android.graphics.Paint
import android.graphics.pdf.PdfDocument
import android.os.ParcelFileDescriptor
import androidx.test.core.app.ApplicationProvider
import id.lame.app.LameApplication
import id.lame.app.finance.openFinanceDb
import id.lame.app.owner.OwnerFixture
import id.lame.app.purchase.data.PurchaseAccess
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.first
import org.junit.Assert.*
import org.junit.Test
import java.io.File
import java.util.UUID

internal fun documentFixture(file: File, pages: Int = 3): File {
    file.parentFile!!.mkdirs()
    val pdf = PdfDocument()
    try {
        repeat(pages) { n ->
            val page = pdf.startPage(PdfDocument.PageInfo.Builder(595, 842, n + 1).create())
            page.canvas.drawText("Lame - Nota uji ${n + 1} - Rp1.005", 40f, 80f, Paint().apply { textSize = 20f })
            pdf.finishPage(page)
        }
        file.outputStream().use(pdf::writeTo)
    } finally { pdf.close() }
    return file
}
internal class ControlledDocumentTransport(private val fixture: File) : DocumentTransport {
    var calls = 0; var code: String? = null
    var entered: CompletableDeferred<Unit>? = null; var release: CompletableDeferred<Unit>? = null
    val requests = mutableListOf<DocumentRef>()
    override suspend fun download(ref: DocumentRef, authorization: String, target: File): DownloadedDocument {
        calls++; requests.add(ref); check(authorization == "Bearer fixture")
        target.writeText("partial")
        entered?.complete(Unit); release?.await()
        code?.let { throw DocumentFault(it) }
        fixture.copyTo(target, overwrite = true)
        return DownloadedDocument(target, "a".repeat(64))
    }
}
class DocumentDeviceTest {
    private val context get() = ApplicationProvider.getApplicationContext<Context>()
    @Test fun fourSourcesNativeRenderingAtomicityGrantRaceAndNoOfflineFallback() = runBlocking<Unit> {
        val name = "document-${UUID.randomUUID()}.db"; val db = openFinanceDb(context, name)
        val dir = File(context.cacheDir, "document-test-${UUID.randomUUID()}").apply { mkdirs() }
        val f = OwnerFixture()
        try {
            f.seed(db)
            val fixture = documentFixture(File(dir, "fixture.pdf"))
            val transport = ControlledDocumentTransport(fixture)
            val repo = DocumentRepository(DocumentAccess(db), transport, File(dir,"private")) { _, _ -> "Bearer fixture" }
            for (kind in DocumentKind.entries) {
                val ref = DocumentRef(kind,f.identity.business,f.identity.actor,UUID.randomUUID().toString(),if(kind==DocumentKind.PURCHASE_FINAL)UUID.randomUUID().toString()else null)
                val d = repo.fetch(ref)
                assertTrue(d.file.exists()); assertEquals(3,inspectPDF(d.file))
                val (bitmap,pages)=renderDocumentPage(d.file,2)
                assertEquals(3,pages);assertTrue(bitmap.allocationByteCount<=8_000_000);bitmap.recycle();d.file.delete()
                assertEquals(ref,transport.requests.last())
            }
            val ref = DocumentRef(DocumentKind.SALE_FINAL,f.identity.business,f.identity.actor,UUID.randomUUID().toString())
            transport.code="OFFLINE"
            try{repo.fetch(ref);fail()}catch(e:DocumentFault){assertEquals("OFFLINE",e.code)}
            assertTrue(File(dir,"private/preview").listFiles().orEmpty().isEmpty())
            transport.code=null
            transport.entered=CompletableDeferred();transport.release=CompletableDeferred()
            val pending=async { runCatching {repo.fetch(ref)} }
            transport.entered!!.await()
            assertTrue(File(dir,"private/preview").listFiles()!!.all{it.extension=="part"})
            val old=db.salesDao().access(ref.business)!!
            db.salesDao().saveAccess(old.copy(scopes="[\"customer.payment\"]"))
            transport.release!!.complete(Unit)
            assertEquals("ACCESS_REQUIRED",(pending.await().exceptionOrNull() as DocumentFault).code)
            assertTrue(File(dir,"private/preview").listFiles().orEmpty().isEmpty())
            val calls=transport.calls
            try{repo.fetch(ref);fail()}catch(e:DocumentFault){assertEquals("ACCESS_REQUIRED",e.code)}
            assertEquals(calls,transport.calls)
            assertFalse(DocumentGrant(ref.business,ref.actor,f.device,"FIELD_WORKER",setOf("sales.read"),Long.MAX_VALUE,0,System.currentTimeMillis(),false,"sales").permits(ref,System.currentTimeMillis()))
            db.salesDao().saveAccess(old)
            try{repo.fetch(ref.copy(actor=UUID.randomUUID().toString()));fail()}catch(e:DocumentFault){assertEquals("ACCESS_REQUIRED",e.code)}
            try{repo.fetch(ref.copy(business=UUID.randomUUID().toString()));fail()}catch(e:DocumentFault){assertEquals("ACCESS_REQUIRED",e.code)}
            transport.code="ACCESS_REQUIRED"
            try{repo.fetch(ref);fail()}catch(e:DocumentFault){assertEquals("ACCESS_REQUIRED",e.code)}
            assertTrue(db.salesDao().access(ref.business)!!.blocked)
        } finally {db.close();context.deleteDatabase(name);dir.deleteRecursively()}
    }
    @Test fun providerIsNarrowReadOnlyRevocableAndExportIntentsAreExplicit() = runBlocking<Unit> {
        val app = context.applicationContext as LameApplication
        // Isolate this fake grant from the app startup worker, which correctly
        // blocks enrollments with no Keystore bearer. Only a disposable emulator.
        val work = androidx.work.WorkManager.getInstance(context)
        work.cancelUniqueWork("purchase-upload").result.get()
        work.cancelUniqueWork("purchase-recovery").result.get()
        val db = app.container.database
        val b=UUID.randomUUID().toString();val a=UUID.randomUUID().toString();val now=System.currentTimeMillis()
        val grant=PurchaseAccess(b,a,UUID.randomUUID().toString(),"OWNER",now+3600000,now,now,"[]")
        db.purchaseDao().saveAccess(grant)
        val ref=DocumentRef(DocumentKind.PURCHASE_FINAL,b,a,UUID.randomUUID().toString(),UUID.randomUUID().toString())
        val file=documentFixture(File(context.cacheDir,"document-fixture-${UUID.randomUUID()}.pdf"))
        val d=AuthorizedDocument(ref,file,"b".repeat(64),app.container.documentRepository.access.require(ref))
        val exports=DocumentExports(context)
        try {
            val uri=exports.publish(d)
            assertEquals("content",uri.scheme);assertTrue(uri.authority!!.endsWith(".documents"))
            assertEquals(ref.filename,uri.lastPathSegment)
            context.contentResolver.openFileDescriptor(uri,"r").use{assertNotNull(it);assertEquals(file.length(),it!!.statSize)}
            try{context.contentResolver.openFileDescriptor(uri,"w");fail("write permitted")}catch(_:java.io.FileNotFoundException){}
            val share=documentExternalIntent(uri,true);val view=documentExternalIntent(uri,false);val save=documentSaveIntent(ref)
            assertEquals(Intent.ACTION_SEND,share.action);assertEquals(Intent.ACTION_VIEW,view.action)
            assertEquals(uri,androidx.core.content.IntentCompat.getParcelableExtra(share, Intent.EXTRA_STREAM, android.net.Uri::class.java))
            assertEquals(uri,share.clipData!!.getItemAt(0).uri)
            assertEquals(Intent.FLAG_GRANT_READ_URI_PERMISSION,share.flags)
            assertEquals("application/pdf",view.type);assertEquals(uri,view.data)
            assertEquals(Intent.ACTION_CREATE_DOCUMENT,save.action);assertTrue(save.categories.contains(Intent.CATEGORY_OPENABLE))
            assertEquals(ref.filename,save.getStringExtra(Intent.EXTRA_TITLE))
            val provider=context.packageManager.resolveContentProvider(uri.authority!!,0)!!
            assertFalse(provider.exported);assertTrue(provider.grantUriPermissions)
            try{androidx.core.content.FileProvider.getUriForFile(context,uri.authority!!,file);fail("whole cache exposed")}catch(_:IllegalArgumentException){}
            val expired = exports.publish(d)
            val permit = File(context.cacheDir,"document-private/permits/${expired.pathSegments[1]}.json")
            val metadata = org.json.JSONObject(permit.readText()).put("created",now-DOCUMENT_RETENTION_MS-1)
            permit.writeText(metadata.toString())
            assertFalse(exports.permitted(expired))
            try{context.contentResolver.openFileDescriptor(expired,"r");fail("expired read")}catch(_:java.io.FileNotFoundException){}
            db.purchaseDao().blockAccess(b)
            assertFalse(exports.permitted(uri))
            try{context.contentResolver.openFileDescriptor(uri,"r");fail("revoked read")}catch(_:java.io.FileNotFoundException){}
            exports.cleanup()
            assertFalse(File(context.cacheDir,"document-shares/${uri.pathSegments[1]}").exists())
        } finally {file.delete();db.purchaseDao().blockAccess(b);exports.cleanup()}
    }
    @Test fun invalidPdfExpiryAndMissingModuleNeverExposePreview() = runBlocking<Unit> {
        val name="doc-expiry-${UUID.randomUUID()}.db";val db=openFinanceDb(context,name);val dir=File(context.cacheDir,"doc-expiry-${UUID.randomUUID()}").apply{mkdirs()}
        val f=OwnerFixture();var clock=System.currentTimeMillis()
        try {
            f.seed(db,clock)
            val access=DocumentAccess(db){clock}
            val ref=DocumentRef(DocumentKind.SALE_FINAL,f.identity.business,f.identity.actor,UUID.randomUUID().toString())
            assertNotNull(access.watch(ref).first())
            clock+=3600000;assertNull(access.watch(ref).first())
            clock-=3600000
            val file=File(dir,"bad.pdf").apply{writeText("%PDF-1.7\nnot a real PDF\n%%EOF\n")}
            val repo=DocumentRepository(access,ControlledDocumentTransport(file),File(dir,"private")){_,_->"Bearer fixture"}
            try{repo.fetch(ref);fail()}catch(e:DocumentFault){assertEquals("INVALID_RESPONSE",e.code)}
            assertTrue(File(dir,"private/preview").listFiles().orEmpty().isEmpty())
            db.financeDao().saveAccess(db.financeDao().access(ref.business)!!.copy(scopes="[\"payment.record\"]"))
            try{access.require(ref.copy(kind=DocumentKind.SUPPLIER_PAYMENT));fail()}catch(e:DocumentFault){assertEquals("ACCESS_REQUIRED",e.code)}
        }finally{db.close();context.deleteDatabase(name);dir.deleteRecursively()}
    }
}

package id.lame.app.documents

import android.content.Context
import android.os.ParcelFileDescriptor
import android.print.PageRange
import android.print.PrintAttributes
import android.print.PrintDocumentInfo
import androidx.test.core.app.ApplicationProvider
import id.lame.app.finance.openFinanceDb
import id.lame.app.owner.OwnerFixture
import kotlinx.coroutines.*
import org.junit.Assert.*
import org.junit.Test
import java.io.File
import java.util.UUID

class DocumentPrintDeviceTest {
    private val context get() = ApplicationProvider.getApplicationContext<Context>()
    private fun output(file: File) = ParcelFileDescriptor.open(file,
        ParcelFileDescriptor.MODE_CREATE or ParcelFileDescriptor.MODE_TRUNCATE or ParcelFileDescriptor.MODE_READ_WRITE)

    @Test fun fourKindsOriginalBytesFreshEveryWriteLayoutAndSubsetDenial() = runBlocking<Unit> {
        val name = "print-${UUID.randomUUID()}.db"; val db = openFinanceDb(context, name)
        val dir = File(context.cacheDir, "print-${UUID.randomUUID()}").apply { mkdirs() }
        val f = OwnerFixture()
        try {
            f.seed(db)
            val pdf = documentFixture(File(dir,"source.pdf"))
            val transport = ControlledDocumentTransport(pdf)
            val repo = DocumentRepository(DocumentAccess(db),transport,File(dir,"private")){_,_->"Bearer fixture"}
            for (kind in DocumentKind.entries) {
                val ref = DocumentRef(kind,f.identity.business,f.identity.actor,UUID.randomUUID().toString(),
                    if(kind==DocumentKind.PURCHASE_FINAL)UUID.randomUUID().toString()else null)
                val d = repo.fetch(ref); val adapter = prepareDocumentPrint(repo,d); d.file.delete()
                try {
                    val info = adapter.layoutInfo(documentPrintAttributes())
                    assertEquals(3,info.pageCount);assertEquals(PrintDocumentInfo.CONTENT_TYPE_DOCUMENT,info.contentType)
                    assertEquals(ref.filename,info.name);assertEquals(ref.filename,adapter.jobName)
                    try { adapter.layoutInfo(PrintAttributes.Builder().setMediaSize(PrintAttributes.MediaSize.NA_LETTER).build());fail() }
                    catch(e:DocumentFault){assertEquals("PRINT_A4",e.code)}
                    val before=transport.calls
                    for(range in listOf(PageRange.ALL_PAGES,PageRange(0,2))) {
                        val target=File(dir,"spool.pdf");val descriptor=output(target)
                        adapter.spool(arrayOf(range),descriptor)
                        assertFalse(descriptor.fileDescriptor.valid())
                        assertArrayEquals(pdf.readBytes(),target.readBytes())
                        assertEquals(ref,transport.requests.last())
                        assertTrue(File(dir,"private/preview").listFiles().orEmpty().isEmpty())
                    }
                    assertEquals(before+2,transport.calls)
                    val subset=File(dir,"subset.pdf")
                    try{adapter.spool(arrayOf(PageRange(1,1)),output(subset));fail()}
                    catch(e:DocumentFault){assertEquals("PRINT_ALL_PAGES",e.code)}
                    assertEquals(0L,subset.length());assertEquals(before+2,transport.calls)
                    transport.code="NOT_FOUND" // Pending/unknown source denied by authoritative GET.
                    try{adapter.spool(arrayOf(PageRange.ALL_PAGES),output(subset));fail()}
                    catch(e:DocumentFault){assertEquals("NOT_FOUND",e.code)}
                    assertEquals(0L,subset.length());transport.code=null
                } finally { withContext(Dispatchers.Main){adapter.onFinish()} }
            }
        }finally{db.close();context.deleteDatabase(name);dir.deleteRecursively()}
    }

    @Test fun cancellationFailureRevocationAndIdentityNeverReusePreparedBytes() = runBlocking<Unit> {
        val name="print-race-${UUID.randomUUID()}.db";val db=openFinanceDb(context,name)
        val dir=File(context.cacheDir,"print-race-${UUID.randomUUID()}").apply{mkdirs()};val f=OwnerFixture()
        try {
            f.seed(db)
            val transport=ControlledDocumentTransport(documentFixture(File(dir,"source.pdf")))
            val repo=DocumentRepository(DocumentAccess(db),transport,File(dir,"private")){_,_->"Bearer fixture"}
            val ref=DocumentRef(DocumentKind.SALE_FINAL,f.identity.business,f.identity.actor,UUID.randomUUID().toString())
            val d=repo.fetch(ref);val adapter=prepareDocumentPrint(repo,d);d.file.delete()
            val target=File(dir,"spool.pdf")
            try {
                transport.entered=CompletableDeferred();transport.release=CompletableDeferred()
                val descriptor=output(target)
                val task=launch { adapter.spool(arrayOf(PageRange.ALL_PAGES),descriptor) }
                transport.entered!!.await()
                assertTrue(File(dir,"private/preview").listFiles().orEmpty().any{it.extension=="part"})
                task.cancelAndJoin()
                assertEquals(0L,target.length());assertFalse(descriptor.fileDescriptor.valid())
                assertTrue(File(dir,"private/preview").listFiles().orEmpty().isEmpty())
                transport.entered=null;transport.release=null
                // Real read-only destination: native write fails and both files/descriptors close.
                val readOnly=ParcelFileDescriptor.open(target,ParcelFileDescriptor.MODE_READ_ONLY)
                try{adapter.spool(arrayOf(PageRange.ALL_PAGES),readOnly);fail()}catch(_:java.io.IOException){}
                assertFalse(readOnly.fileDescriptor.valid())
                assertTrue(File(dir,"private/preview").listFiles().orEmpty().isEmpty())
                transport.code="ACCESS_REQUIRED" // Server revocation after preparation.
                try{adapter.spool(arrayOf(PageRange.ALL_PAGES),output(target));fail()}
                catch(e:DocumentFault){assertEquals("ACCESS_REQUIRED",e.code)}
                assertTrue(db.salesDao().access(ref.business)!!.blocked);assertEquals(0L,target.length())
                transport.code=null;f.seed(db)
                val old=db.salesDao().access(ref.business)!!
                // Existing Room invariants reject identity replacement and FIELD_WORKER enrollment.
                for(invalid in listOf(old.copy(userId=UUID.randomUUID().toString()),old.copy(role="FIELD_WORKER"))) {
                    try{db.salesDao().saveAccess(invalid);fail()}catch(_:android.database.sqlite.SQLiteConstraintException){}
                }
                try{repo.fetch(ref.copy(actor=UUID.randomUUID().toString()));fail()}
                catch(e:DocumentFault){assertEquals("ACCESS_REQUIRED",e.code)}
                for(changed in listOf(old.copy(scopes="[\"sales.write\"]"),old.copy(expiresAt=old.serverTime-1),old.copy(blocked=true))) {
                    db.salesDao().saveAccess(changed)
                    val calls=transport.calls
                    try{repo.fetch(ref);fail()}catch(e:DocumentFault){assertEquals("ACCESS_REQUIRED",e.code)}
                    assertEquals(calls,transport.calls)
                }
                db.salesDao().saveAccess(old)
                try{repo.fetch(ref.copy(business=UUID.randomUUID().toString()));fail()}
                catch(e:DocumentFault){assertEquals("ACCESS_REQUIRED",e.code)}
                withContext(Dispatchers.Main){adapter.onFinish()}
                try{adapter.spool(arrayOf(PageRange.ALL_PAGES),output(target));fail()}catch(_:CancellationException){}
                assertEquals(0L,target.length())
            }finally{withContext(Dispatchers.Main){adapter.onFinish()}}
        }finally{db.close();context.deleteDatabase(name);dir.deleteRecursively()}
    }

    @Test fun fiftyPagesAcceptedFiftyOneRejectedBeforePrintPreparation() = runBlocking<Unit> {
        val name="print-limit-${UUID.randomUUID()}.db";val db=openFinanceDb(context,name)
        val dir=File(context.cacheDir,"print-limit-${UUID.randomUUID()}").apply{mkdirs()};val f=OwnerFixture()
        try {
            f.seed(db)
            val file=File(dir,"source.pdf")
            val repo=DocumentRepository(DocumentAccess(db),ControlledDocumentTransport(file),File(dir,"private")){_,_->"Bearer fixture"}
            val ref=DocumentRef(DocumentKind.CUSTOMER_PAYMENT,f.identity.business,f.identity.actor,UUID.randomUUID().toString())
            documentFixture(file,50)
            val d=repo.fetch(ref);val adapter=prepareDocumentPrint(repo,d)
            assertEquals(50,adapter.pageCount);d.file.delete();withContext(Dispatchers.Main){adapter.onFinish()}
            documentFixture(file,51)
            try{repo.fetch(ref);fail()}catch(e:DocumentFault){assertEquals("LIMIT",e.code)}
            assertTrue(File(dir,"private/preview").listFiles().orEmpty().isEmpty())
        }finally{db.close();context.deleteDatabase(name);dir.deleteRecursively()}
    }
}

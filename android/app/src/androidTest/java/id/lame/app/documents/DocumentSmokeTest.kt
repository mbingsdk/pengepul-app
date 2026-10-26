package id.lame.app.documents

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.finance.openFinanceDb
import id.lame.app.sales.data.SalesAccess
import id.lame.app.sales.sync.SalesCredentials
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test
import java.io.File
import java.util.UUID

class DocumentSmokeTest {
    @Test fun realHttpRepositoryAndNativePdf() = runBlocking<Unit> {
        org.junit.Assume.assumeTrue("Requires disposable --documents harness", InstrumentationRegistry.getArguments().getString("documentSmoke") == "true")
        val context = ApplicationProvider.getApplicationContext<Context>()
        val input = JSONObject(File(context.filesDir,"document-input.json").readText())
        val name = "document-smoke-${UUID.randomUUID()}.db"
        val db = openFinanceDb(context,name)
        val dir = File(context.cacheDir,"document-smoke-${UUID.randomUUID()}")
        val credentials = SalesCredentials(context)
        val business = input.getString("business")
        try {
            val now = System.currentTimeMillis()
            db.salesDao().saveAccess(SalesAccess(business,input.getString("actor"),input.getString("device"),"OWNER",
                "[\"sales.read\"]",now+60000,now,now,"ACTIVE","ACTIVE"))
            credentials.save(business,input.getString("token"))
            val repository = DocumentRepository(DocumentAccess(db),HttpDocumentTransport(input.getString("url")),dir) { kind,b ->
                assertEquals("sales",kind.module);credentials.authorization(b)
            }
            val ref = DocumentRef(DocumentKind.SALE_FINAL,business,input.getString("actor"),input.getString("source"))
            val d = repository.fetch(ref)
            assertTrue(d.file.length()>1000);assertTrue(Regex("[a-f0-9]{64}").matches(d.digest))
            val (bitmap,pages)=renderDocumentPage(d.file,0)
            assertTrue(pages in 1..50);assertTrue(bitmap.width>0);bitmap.recycle()
            val fresh = repository.fetch(ref)
            assertEquals(d.digest,fresh.digest);assertNotEquals(d.file,fresh.file)
            assertArrayEquals(d.file.readBytes(),fresh.file.readBytes())
            d.file.delete();fresh.file.delete()
            assertTrue(File(dir,"preview").listFiles().orEmpty().isEmpty())
        } finally {
            db.close();context.deleteDatabase(name);dir.deleteRecursively()
            context.getSharedPreferences("sales_credentials",Context.MODE_PRIVATE).edit()
                .remove("$business.ciphertext").remove("$business.iv").commit()
        }
    }
}

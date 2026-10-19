package id.lame.app.owner
import android.content.Context
import androidx.test.core.app.ApplicationProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.finance.openFinanceDb
import id.lame.app.sales.data.SalesAccess
import id.lame.app.sales.sync.SalesCredentials
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.*
import org.junit.Test
import org.junit.Assert.*
import java.io.File
import java.util.UUID

class DailySmokeTest {
    @Test fun realHttpRepositoryRead()=runBlocking<Unit>{
        val context=ApplicationProvider.getApplicationContext<Context>()
        val enabled=InstrumentationRegistry.getArguments().getString("dailySmoke")=="true"
        if(!enabled){ // Ordinary device runs still verify a read; explicit harness selects real HTTP.
            val f=OwnerFixture();assertEquals(-1003L,decodeDaily(dailyFixture(),f.identity.business,"2026-10-19").sections.getValue("inventory").totals.single().grams);return@runBlocking
        }
        val input=ownerJson.parseToJsonElement(File(context.filesDir,"daily-input.json").readText()).jsonObject
        fun value(k:String)=input.getValue(k).jsonPrimitive.content
        val name="daily-smoke-${UUID.randomUUID()}.db";val db=openFinanceDb(context,name);val credentials=SalesCredentials(context)
        try{
            val now=System.currentTimeMillis();val identity=OwnerIdentity(value("business"),value("actor"))
            db.salesDao().saveAccess(SalesAccess(identity.business,identity.actor,value("device"),"OWNER","[\"sales.read\",\"receivable.read\"]",now+60000,now,now,"ACTIVE","ACTIVE"))
            credentials.save(identity.business,value("token"))
            val transport=HttpDailyTransport(ownerApi(value("url"))){module,b->assertEquals("sales",module);credentials.authorization(b)}
            val report=DailyRepository(db,transport).read(identity,value("date")).report!!
            assertEquals(1005L,report.sections.getValue("sales").totals.single().rupiah)
            assertEquals(705L,report.sections.getValue("customer_receivables").totals.single().rupiah)
            assertEquals(1,report.sections.getValue("sales").events.size)
            assertEquals("ACCESS_REQUIRED",report.sections.getValue("inventory").status)
            assertTrue(report.attention.isEmpty());assertNull(db.ownerDao().get(identity.business,identity.actor))
        }finally{db.close();context.deleteDatabase(name);context.getSharedPreferences("sales_credentials",Context.MODE_PRIVATE).edit().clear().commit()}
    }
}

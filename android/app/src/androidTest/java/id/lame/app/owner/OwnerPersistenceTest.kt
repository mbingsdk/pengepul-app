package id.lame.app.owner

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.finance.openFinanceDb
import id.lame.app.finance.financeHttpError
import id.lame.app.core.local.AppDatabase
import id.lame.app.purchase.data.PurchaseAccess
import id.lame.app.finance.data.FinanceAccess
import id.lame.app.inventory.data.InventoryAccess
import id.lame.app.sales.data.SalesAccess
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test
import java.io.IOException
import java.util.UUID

internal class OwnerFixture {
    val identity=OwnerIdentity("00000000-0000-4000-8000-000000000001","00000000-0000-4000-8000-000000000011")
    val device="00000000-0000-4000-8000-000000000012"
    val raw=InstrumentationRegistry.getInstrumentation().context.assets.open("overview.json").bufferedReader().use { it.readText() }
    var response=raw
    var failure:Int?=null
    var offline=false
    var calls=0
    val transport=OwnerTransport { calls++;failure?.let { financeHttpError(it,"FORBIDDEN") };if(offline)throw IOException("offline");response }
    suspend fun seed(db:AppDatabase,now:Long=System.currentTimeMillis(),role:String="OWNER") {
        val b=identity.business;val a=identity.actor;val expiry=now+3600000
        db.purchaseDao().saveAccess(PurchaseAccess(b,a,device,role,expiry,now,now,"[]"))
        db.financeDao().saveAccess(FinanceAccess(b,a,device,role,"[\"finance.read\"]",expiry,now,now,"ACTIVE"))
        db.inventoryDao().saveAccess(InventoryAccess(b,a,device,role,"[\"inventory.read\"]",expiry,now,now,"ACTIVE"))
        db.salesDao().saveAccess(SalesAccess(b,a,device,role,"[\"sales.read\",\"receivable.read\"]",expiry,now,now,"ACTIVE","ACTIVE"))
    }
    fun hidden(vararg sections:String,status:String="ACCESS_REQUIRED"):String {
        val root=ownerJson.parseToJsonElement(raw).jsonObject.toMutableMap()
        sections.forEach { root[it]=buildJsonObject { put("status",status);put("observed_at",if(status=="ACCESS_REQUIRED")JsonNull else root.getValue("observed_at"));put("data",JsonNull) } }
        root["needs_attention"]=JsonArray(root.getValue("needs_attention").jsonArray.filter { a ->
            val kind=a.jsonObject.getValue("kind").jsonPrimitive.content
            !("purchases" in sections && kind=="PURCHASE" || "sales" in sections && kind=="SALE")
        })
        return JsonObject(root).toString()
    }
}
class OwnerPersistenceTest {
    private val context get()=ApplicationProvider.getApplicationContext<Context>()
    @Test fun openModuleSurvivesMetadataRefreshButNotScopeLossRevocationExpiryOrIdentityChange()=runBlocking<Unit> {
        val name="owner-route-${UUID.randomUUID()}.db";val db=openFinanceDb(context,name);val f=OwnerFixture()
        val store=androidx.lifecycle.ViewModelStore();var now=System.currentTimeMillis()
        lateinit var model:OwnerViewModel
        try {
            f.seed(db,now);val repo=OwnerRepository(db,f.transport){now}
            InstrumentationRegistry.getInstrumentation().runOnMainSync { model=OwnerViewModel(repo);store.put("owner",model) }
            withTimeout(5000){model.state.first { it.view.overview!=null && "supplier_finance" in it.permittedSections }}
            assertTrue(model.canOpen("supplier_finance"));assertTrue(model.canRemain("supplier_finance",f.identity))
            assertFalse(model.canRemain("supplier_finance",f.identity.copy(actor=UUID.randomUUID().toString())))
            assertFalse(model.canRemain("supplier_finance",f.identity.copy(business=UUID.randomUUID().toString())))
            val a=db.financeDao().access(f.identity.business)!!
            now+=50;db.financeDao().saveAccess(a.copy(serverTime=now,fetchedAt=now))
            withTimeout(5000){model.state.first { it.view.overview==null }}
            assertFalse(model.canOpen("supplier_finance")) // New navigation still needs a valid snapshot.
            assertTrue(model.canRemain("supplier_finance",f.identity)) // Existing route retains live read permission.
            db.financeDao().saveAccess(a.copy(scopes="[\"payment.record\"]"))
            withTimeout(5000){model.state.first { "supplier_finance" !in it.permittedSections }}
            assertFalse(model.canRemain("supplier_finance",f.identity))
            db.inventoryDao().block(f.identity.business)
            withTimeout(5000){model.state.first { "inventory" !in it.permittedSections }}
            assertFalse(model.canRemain("inventory",f.identity))
            now+=3600001;db.purchaseDao().blockAccess(f.identity.business)
            withTimeout(5000){model.state.first { it.permittedSections.isEmpty() }}
            assertFalse(model.canRemain("sales",f.identity))
        } finally {
            InstrumentationRegistry.getInstrumentation().runOnMainSync { store.clear() }
            db.close();context.deleteDatabase(name)
        }
    }
    @Test fun atomicSnapshotOfflineRestartExpiryRevocationAndNoCrossActorCache()=runBlocking<Unit> {
        val name="owner-${UUID.randomUUID()}.db";var db=openFinanceDb(context,name);val f=OwnerFixture();var now=System.currentTimeMillis()
        try {
            f.seed(db,now);var repo=OwnerRepository(db,f.transport){now}
            assertEquals(listOf(f.identity),repo.identities());assertEquals("AVAILABLE",repo.refresh(f.identity).knowledge)
            val stored=db.ownerDao().get(f.identity.business,f.identity.actor)!!
            assertEquals(f.raw,stored.payload);assertEquals("100:105:101,102",stored.snapshotId)
            db.close();db=openFinanceDb(context,name);repo=OwnerRepository(db,f.transport){now};f.offline=true
            val offline=repo.refresh(f.identity);assertEquals("LAST_KNOWN",offline.knowledge);assertEquals("OFFLINE",offline.problem)
            assertEquals(-9007199254740993L,offline.overview!!.sections.getValue("supplier_finance").rows!!.single().numbers["payable_rupiah"])
            assertNull(repo.cached(f.identity.copy(actor=UUID.randomUUID().toString())).overview)
            assertNull(repo.cached(f.identity.copy(business=UUID.randomUUID().toString())).overview)
            now+=3600000;assertNull(repo.cached(f.identity).overview);assertEquals("ACCESS_REQUIRED",repo.cached(f.identity).knowledge)
            now-=3600000;f.offline=false;f.failure=403
            assertEquals("ACCESS_REQUIRED",repo.refresh(f.identity).knowledge);assertNull(db.ownerDao().get(f.identity.business,f.identity.actor))
            assertTrue(db.financeDao().access(f.identity.business)!!.blocked) // Alphabetical deterministic primary.
            assertNull(repo.cached(f.identity).overview)
        } finally { db.close();context.deleteDatabase(name) }
    }
    @Test fun serverHidingWriteOnlyAndMalformedResponseCannotLeakOrMixSnapshots()=runBlocking<Unit> {
        val name="owner-scopes-${UUID.randomUUID()}.db";val db=openFinanceDb(context,name);val f=OwnerFixture();val repo=OwnerRepository(db,f.transport)
        try {
            f.seed(db);assertNotNull(repo.refresh(f.identity).overview)
            f.response=f.hidden("supplier_finance");val hidden=repo.refresh(f.identity)
            assertEquals("ACCESS_REQUIRED",hidden.overview!!.sections.getValue("supplier_finance").status)
            assertNull(hidden.overview.sections.getValue("supplier_finance").rows)
            f.offline=true;assertNull(repo.refresh(f.identity).overview!!.sections.getValue("supplier_finance").rows);f.offline=false
            val a=db.salesDao().access(f.identity.business)!!;db.salesDao().saveAccess(a.copy(scopes="[\"customer.payment\"]"))
            assertNull(repo.cached(f.identity).overview)
            f.response=f.raw;assertEquals("INVALID_RESPONSE",repo.refresh(f.identity).problem) // Server cannot expand local read scope.
            f.response=f.hidden("sales","customer_receivables");assertNotNull(repo.refresh(f.identity).overview)
            val before=db.ownerDao().get(f.identity.business,f.identity.actor)!!
            f.response=f.response.replace("100:105:101,102","200:200:").replace("9223372036854775807","9223372036854775808")
            val invalid=repo.refresh(f.identity);assertNull(invalid.overview);assertEquals("UNKNOWN",invalid.knowledge)
            assertEquals(before,db.ownerDao().get(f.identity.business,f.identity.actor))
            f.failure=503;assertNull(repo.refresh(f.identity).overview)
            f.failure=null;f.response=f.hidden("supplier_finance","inventory","customer_receivables",status="INACTIVE")
            db.salesDao().saveAccess(a);val inactive=repo.refresh(f.identity).overview!!
            assertEquals("INACTIVE",inactive.sections.getValue("inventory").status);assertNull(inactive.sections.getValue("inventory").rows)
        } finally { db.close();context.deleteDatabase(name) }
    }
    @Test fun accessChangeDuringReadAndRoomRevocationHideLiveState()=runBlocking<Unit> {
        val name="owner-race-${UUID.randomUUID()}.db";val db=openFinanceDb(context,name);val f=OwnerFixture()
        try {
            f.seed(db);val repo=OwnerRepository(db,f.transport);repo.refresh(f.identity)
            val first=CompletableDeferred<Unit>();val hidden=CompletableDeferred<Unit>()
            val watch=launch { repo.watch(f.identity).collect { if(it.overview!=null)first.complete(Unit) else if(first.isCompleted)hidden.complete(Unit) } }
            withTimeout(5000){first.await()};db.inventoryDao().block(f.identity.business);withTimeout(5000){hidden.await()};watch.cancelAndJoin()
            val entered=CompletableDeferred<Unit>();val release=CompletableDeferred<Unit>()
            f.seed(db);val race=OwnerRepository(db,OwnerTransport { entered.complete(Unit);release.await();f.raw })
            val refresh=async { race.refresh(f.identity) };withTimeout(5000){entered.await()}
            db.purchaseDao().blockAccess(f.identity.business);release.complete(Unit)
            assertNull(withTimeout(5000){refresh.await()}.overview);assertNull(db.ownerDao().get(f.identity.business,f.identity.actor))
            val access=db.financeDao().access(f.identity.business)!!
            try { db.financeDao().saveAccess(access.copy(role="FIELD_WORKER"));fail("FIELD_WORKER grant must be rejected by Room") }
            catch(_:android.database.sqlite.SQLiteConstraintException) { }
            assertEquals("OWNER",db.financeDao().access(f.identity.business)!!.role)
        } finally { db.close();context.deleteDatabase(name) }
    }
    @Test fun fieldWorkspaceWithoutModuleGrantCannotEnterOwnerAndExpiryAlarmHidesCache()=runBlocking<Unit> {
        val name="owner-field-${UUID.randomUUID()}.db";val db=openFinanceDb(context,name);val f=OwnerFixture()
        try {
            val repo=OwnerRepository(db,f.transport)
            assertTrue(repo.identities().isEmpty());assertEquals("ACCESS_REQUIRED",repo.refresh(f.identity).knowledge)
            assertEquals(0,f.calls)
            val now=System.currentTimeMillis();f.seed(db,now)
            db.purchaseDao().saveAccess(db.purchaseDao().access(f.identity.business)!!.copy(expiresAt=now+2000))
            repo.refresh(f.identity)
            assertNotNull(repo.cached(f.identity).overview)
            withTimeout(5000) { repo.watch(f.identity).first { it.overview==null } }
            assertNull(repo.cached(f.identity).overview)
        } finally { db.close();context.deleteDatabase(name) }
    }
    @Test fun migrationSevenToEightPreservesEveryLegacyTableAndPendingData()=runBlocking<Unit> {
        val name="owner-v7-${UUID.randomUUID()}.db";val f=OwnerFixture()
        val schema=ownerJson.parseToJsonElement(InstrumentationRegistry.getInstrumentation().context.assets.open("id.lame.app.core.local.AppDatabase/7.json").bufferedReader().use { it.readText() }).jsonObject.getValue("database").jsonObject
        val before=linkedMapOf<String,String>()
        try {
            context.openOrCreateDatabase(name,Context.MODE_PRIVATE,null).use { old ->
                schema.getValue("entities").jsonArray.forEach { v -> val e=v.jsonObject;val table=e.getValue("tableName").jsonPrimitive.content
                    old.execSQL(e.getValue("createSql").jsonPrimitive.content.replace("\${TABLE_NAME}",table))
                    e["indices"]?.jsonArray?.forEach { old.execSQL(it.jsonObject.getValue("createSql").jsonPrimitive.content.replace("\${TABLE_NAME}",table)) }
                }
                old.execSQL("INSERT INTO installation VALUES(1,'retained-owner-migration')")
                old.execSQL("INSERT INTO weighing_workspace VALUES(?,?,?)",arrayOf(f.identity.business,f.identity.actor,f.device))
                old.execSQL("INSERT INTO purchase_access VALUES(?,?,?,'OWNER',9999999999999,1,1,'[]',0)",arrayOf(f.identity.business,f.identity.actor,f.device))
                old.execSQL("INSERT INTO finance_access VALUES(?,?,?,'OWNER','[]',9999999999999,1,1,'ACTIVE',0)",arrayOf(f.identity.business,f.identity.actor,f.device))
                old.execSQL("INSERT INTO inventory_access VALUES(?,?,?,'OWNER','[]',9999999999999,1,1,'ACTIVE',0)",arrayOf(f.identity.business,f.identity.actor,f.device))
                old.execSQL("INSERT INTO sales_access VALUES(?,?,?,'OWNER','[]',9999999999999,1,1,'ACTIVE','ACTIVE',0)",arrayOf(f.identity.business,f.identity.actor,f.device))
                old.execSQL("INSERT INTO finance_operations VALUES(?,?,?,?,?,?,'PAYMENT',100,'immutable-finance',?)",arrayOf(f.identity.business,"pending","source","supplier",f.device,f.identity.actor,"0".repeat(64)))
                old.execSQL("INSERT INTO finance_outbox VALUES(1,?,'pending','UNKNOWN','')",arrayOf(f.identity.business))
                schema.getValue("entities").jsonArray.forEach { v -> val table=v.jsonObject.getValue("tableName").jsonPrimitive.content
                    old.rawQuery("SELECT * FROM `$table`",null).use { c -> val rows=mutableListOf<String>();while(c.moveToNext())rows.add((0 until c.columnCount).joinToString("|"){c.getString(it) ?: "NULL"});before[table]=rows.joinToString("\n") }
                }
                old.execSQL("CREATE TABLE room_master_table(id INTEGER PRIMARY KEY,identity_hash TEXT)")
                old.execSQL("INSERT INTO room_master_table VALUES(42,?)",arrayOf(schema.getValue("identityHash").jsonPrimitive.content));old.version=7
            }
            val db=openFinanceDb(context,name)
            try { withContext(Dispatchers.IO) {
                val sqlite=db.openHelper.readableDatabase;assertEquals(8,sqlite.version)
                before.forEach { (table,expected) -> sqlite.query("SELECT * FROM `$table`").use { c -> val rows=mutableListOf<String>();while(c.moveToNext())rows.add((0 until c.columnCount).joinToString("|"){c.getString(it) ?: "NULL"});assertEquals(table,expected,rows.joinToString("\n")) } }
            };assertNull(db.ownerDao().get(f.identity.business,f.identity.actor)) } finally { db.close() }
        } finally { context.deleteDatabase(name) }
    }
}

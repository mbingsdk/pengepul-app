package id.lame.app.finance

import id.lame.app.inventory.data.*
import id.lame.app.sales.data.*
import android.content.Context
import androidx.room.Room
import androidx.room.withTransaction
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.core.local.AppDatabase
import id.lame.app.finance.data.*
import id.lame.app.finance.sync.*
import id.lame.app.purchase.data.*
import id.lame.app.purchase.sync.PurchaseCredentials
import id.lame.app.weighing.data.*
import id.lame.app.weighing.domain.newId
import id.lame.app.weighing.sync.DeviceCredentials
import kotlinx.coroutines.*
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.*
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import retrofit2.HttpException
import retrofit2.Response
import java.io.IOException
import java.text.SimpleDateFormat
import java.util.*

internal fun financeDate(value: Long) = SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss.SSS'Z'", Locale.US).apply { timeZone = TimeZone.getTimeZone("UTC") }.format(Date(value))
internal fun openFinanceDb(context: Context, name: String) = Room.databaseBuilder(context, AppDatabase::class.java, name)
    .addMigrations(WEIGHING_MIGRATION_1_2, PURCHASE_MIGRATION_2_3, FINANCE_MIGRATION_3_4, FINANCE_UI_MIGRATION_4_5, INVENTORY_MIGRATION_5_6, SALES_MIGRATION_6_7, id.lame.app.owner.OWNER_MIGRATION_7_8)
    .addCallback(WEIGHING_CALLBACK).addCallback(PURCHASE_CALLBACK).addCallback(FINANCE_CALLBACK).addCallback(FINANCE_UI_CALLBACK).addCallback(INVENTORY_CALLBACK).addCallback(SALES_CALLBACK).build()
internal fun financeHttpError(status: Int, code: String): Nothing = throw HttpException(Response.error<Unit>(status, """{"error":{"code":"$code"}}""".toResponseBody()))
internal class FinanceFixture : FinanceTransport {
    val b = newId(); val supplier = newId(); val actor = newId(); val device = newId()
    var cap = FinanceCapabilities(FinanceGrant(b, actor, device, "OWNER", financeScopes.toList(), financeDate(System.currentTimeMillis() + 3600000)), "ACTIVE", "supplier-finance-pilot-v1")
    var p = FinancePosition(1000, 500, 500)
    val opening = FinanceEffect(b, "OPENING", supplier, supplier, supplier, payableDelta = 1000, advanceDelta = 500, actorId = actor, reason = "test opening", postedAt = financeNow())
    val effects = mutableListOf(opening)
    override suspend fun suppliers(business: String) = listOf(FinanceSupplier(b, supplier, "Pak Amir", true))
    val receipts = mutableMapOf<String, FinanceReceipt>(); val sends = mutableListOf<String>()
    var lose = false; var revoked = false; var reject = false; var mismatch = false; var foreign = false; var interrupted = false
    override suspend fun capabilities(business: String): VerifiedFinanceAccess { if (revoked) financeHttpError(403, "FORBIDDEN"); return VerifiedFinanceAccess(cap, System.currentTimeMillis()) }
    override suspend fun position(business: String, supplier: String) = FinancePositionResponse(if (foreign) newId() else b, supplier, p)
    override suspend fun history(business: String, supplier: String, after: String?): FinanceHistoryPage {
        if (interrupted) throw IOException("interrupted history")
        return FinanceHistoryPage(b, supplier, synchronized(this) { effects.map { e ->
            if (e.kind !in setOf("OPENING", "ADVANCE")) e else e.copy(availableFromSourceRupiah = JsonPrimitive(e.advanceDelta + effects.filter { it.advanceKind == e.kind && it.advanceSourceId == e.sourceId }.sumOf { it.advanceDelta }))
        } }, "")
    }
    override suspend fun receipt(business: String, id: String): FinanceReceipt = synchronized(this) { receipts[id] ?: financeHttpError(404, "NOT_FOUND") }
    override suspend fun send(business: String, body: String): FinanceReceipt = synchronized(this) {
        if (reject) financeHttpError(409, "INSUFFICIENT_ADVANCE_OR_PAYABLE")
        val op = financeJson.decodeFromString<FinanceOperation>(body); sends.add(body)
        val receipt = receipts.getOrPut(op.operationId) {
            p = FinancePosition.apply(p, op.kind, op.amountRupiah)
            effects.add(FinanceEffect(b, op.kind, op.sourceId, op.operationId, supplier, advanceKind = op.advanceKind.takeIf { it.isNotEmpty() }, advanceSourceId = op.advanceSourceId.takeIf { it.isNotEmpty() },
                payableDelta = if (op.kind == "ADVANCE") 0 else -op.amountRupiah, advanceDelta = when (op.kind) { "PAYMENT" -> 0; "ADVANCE" -> op.amountRupiah; else -> -op.amountRupiah }, actorId = actor, reason = op.reason, postedAt = financeNow(), occurredAt = op.occurredAt, deviceId = device))
            FinanceReceipt(op, actor, financeNow(), p)
        }
        if (lose) { lose = false; throw IOException("committed response lost") }
        if (mismatch) receipt.copy(operation = receipt.operation.copy(amountRupiah = op.amountRupiah + 1)) else receipt
    }
}

@RunWith(AndroidJUnit4::class)
class FinancePersistenceTest {
    private val context get() = ApplicationProvider.getApplicationContext<Context>()
    private suspend fun rejected(code: String, block: suspend () -> Unit) { try { block(); fail("Expected $code") } catch (e: FinanceFault) { assertEquals(code, e.code) } }
    private suspend fun fixture(block: suspend (AppDatabase, FinanceRepository, FinanceFixture) -> Unit) {
        val name = "finance-${newId()}.db"; val db = openFinanceDb(context, name)
        try { val f = FinanceFixture(); val repo = FinanceRepository(db); repo.refresh(f.b, f.supplier, f); block(db, repo, f) }
        finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun offlineIntentAtomicRetryAndSignedBalances() = runBlocking<Unit> { fixture { db, repo, f ->
        val op = newId(); val source = newId()
        val first = repo.recordPayment(f.b, op, source, f.supplier, 200, "cash")
        assertEquals(first, repo.recordPayment(f.b, op, source, f.supplier, 200, "cash"))
        rejected("OPERATION_REUSED") { repo.recordPayment(f.b, op, source, f.supplier, 201, "cash") }
        rejected("SOURCE_ALREADY_RECORDED") { repo.recordPayment(f.b, newId(), source, f.supplier, 200, "cash") }
        assertNull(db.financeDao().receipt(f.b, op)); assertEquals(1000L, repo.position(f.b, f.supplier)!!.payable)
        assertEquals("LAST_KNOWN", repo.position(f.b, f.supplier)!!.knowledge)
        assertEquals(FinanceSyncResult.Complete, FinanceSync(db, f).flush())
        repo.recordAdvance(f.b, newId(), newId(), f.supplier, 100, "kasbon")
        repo.applyAdvance(f.b, newId(), newId(), f.supplier, 300, "offset", "OPENING", f.supplier)
        FinanceSync(db, f).flush(); repo.refresh(f.b, f.supplier, f)
        assertEquals(500L, repo.position(f.b, f.supplier)!!.payable)
        // Downloaded immutable application clears its local reservation.
        repo.applyAdvance(f.b, newId(), newId(), f.supplier, 200, "remaining", "OPENING", f.supplier)
        FinanceSync(db, f).flush()
        repo.recordPayment(f.b, newId(), newId(), f.supplier, 400, "credit")
        FinanceSync(db, f).flush(); repo.refresh(f.b, f.supplier, f)
        assertEquals(-100L, repo.position(f.b, f.supplier)!!.payable); assertEquals(-200L, repo.position(f.b, f.supplier)!!.net)
        assertTrue(db.financeDao().outbox(f.b).all { it.state == "ACKNOWLEDGED" })
        val sql = db.openHelper.writableDatabase
        withContext(Dispatchers.IO) {
            for (table in listOf("finance_operations", "finance_history", "finance_receipts")) {
                try { sql.execSQL("UPDATE $table SET businessId=businessId"); fail("Mutable $table") } catch (_: android.database.sqlite.SQLiteConstraintException) { }
                try { sql.execSQL("DELETE FROM $table"); fail("Deleted $table") } catch (_: android.database.sqlite.SQLiteConstraintException) { }
            }
            try { sql.execSQL("UPDATE finance_positions SET payable=1.25"); fail("REAL persisted") } catch (_: android.database.sqlite.SQLiteConstraintException) { }
        }
    } }
    @Test fun responseLossConcurrentSyncAndRestartKeepOriginalIds() = runBlocking<Unit> {
        val name = "finance-restart-${newId()}.db"; var db = openFinanceDb(context, name); val f = FinanceFixture()
        try {
            var repo = FinanceRepository(db); repo.refresh(f.b, f.supplier, f)
            val saved = repo.recordPayment(f.b, newId(), newId(), f.supplier, 100, "cash")
            f.lose = true; assertEquals(FinanceSyncResult.Retry, FinanceSync(db, f).flush()); assertEquals("UNKNOWN", db.financeDao().outbox(f.b).single().state)
            db.close(); db = openFinanceDb(context, name); repo = FinanceRepository(db)
            coroutineScope { repeat(4) { launch(Dispatchers.IO) { FinanceSync(db, f).flush() } } }
            assertEquals(saved.payload, db.financeDao().operation(f.b, saved.operationId)!!.payload)
            assertEquals(1, f.receipts.size); assertEquals(1, f.sends.size); assertEquals("ACKNOWLEDGED", db.financeDao().outbox(f.b).single().state)
            assertEquals(1000L, repo.position(f.b, f.supplier)!!.payable) // no optimistic replacement by a receipt
        } finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun rejectedMismatchRevocationAndUnknownCutoverRetainIntent() = runBlocking<Unit> { fixture { db, repo, f ->
        f.cap = f.cap.copy(cutoverState = "DISABLED"); repo.verify(f.b, f)
        rejected("FINANCE_INACTIVE") { repo.recordPayment(f.b, newId(), newId(), f.supplier, 1, "cash") }
        f.cap = f.cap.copy(cutoverState = "ACTIVE"); repo.verify(f.b, f)
        val saved = repo.recordPayment(f.b, newId(), newId(), f.supplier, 1, "cash")
        f.revoked = true; assertEquals(FinanceSyncResult.AccessRequired, FinanceSync(db, f).flush())
        assertEquals("ACCESS_REQUIRED", db.financeDao().outbox(f.b).single().state)
        rejected("ACCESS_REQUIRED") { repo.recordAdvance(f.b, newId(), newId(), f.supplier, 1, "kasbon") }
        f.revoked = false; f.reject = true; assertEquals(FinanceSyncResult.Examination, FinanceSync(db, f).flush())
        assertEquals(saved, db.financeDao().operation(f.b, saved.operationId)); assertEquals("CONFLICT", db.financeDao().outbox(f.b).single().state)
        assertTrue(db.financeDao().issues(f.b).any { it.code == "INSUFFICIENT_ADVANCE_OR_PAYABLE" })
    } }
    @Test fun cacheIsolationReceiptMismatchAndImportFailure() = runBlocking<Unit> { fixture { db, repo, f ->
        val before = repo.history(f.b, f.supplier)
        f.foreign = true; rejected("TENANT_MISMATCH") { repo.refresh(f.b, f.supplier, f) }; f.foreign = false
        f.interrupted = true; try { repo.refresh(f.b, f.supplier, f); fail("Interrupted") } catch (_: IOException) { }; f.interrupted = false
        assertEquals(before, repo.history(f.b, f.supplier))
        rejected("ACCESS_REQUIRED") { repo.recordPayment(newId(), newId(), newId(), f.supplier, 1, "foreign") }
        repo.recordPayment(f.b, newId(), newId(), f.supplier, 1, "cash"); f.mismatch = true
        assertEquals(FinanceSyncResult.Examination, FinanceSync(db, f).flush()); assertEquals("CONFLICT", db.financeDao().outbox(f.b).single().state)
        assertNull(db.financeDao().receipt(f.b, db.financeDao().outbox(f.b).single().operationId))
        f.cap = f.cap.copy(access = f.cap.access.copy(role = "FIELD_WORKER"))
        rejected("ACCESS_REQUIRED") { repo.verify(f.b, f) }
    } }
    @Test fun localOverflowScopesExpiryAndQueueRollback() = runBlocking<Unit> { fixture { db, repo, f ->
        f.p = FinancePosition(Long.MIN_VALUE, 0, Long.MIN_VALUE); repo.refresh(f.b, f.supplier, f)
        rejected("AMOUNT_OVERFLOW") { repo.recordPayment(f.b, newId(), newId(), f.supplier, 1, "cash") }
        assertTrue(db.financeDao().outbox(f.b).isEmpty())
        f.cap = f.cap.copy(access = f.cap.access.copy(capabilities = listOf("finance.read"))); repo.verify(f.b, f)
        rejected("FORBIDDEN") { repo.recordPayment(f.b, newId(), newId(), f.supplier, 1, "cash") }
        f.cap = f.cap.copy(access = f.cap.access.copy(capabilities = financeScopes.toList())); repo.verify(f.b, f)
        val a = db.financeDao().access(f.b)!!
        rejected("ACCESS_REQUIRED") { FinanceAccessStore(db) { a.fetchedAt - 1 }.require(f.b) }
        rejected("ACCESS_REQUIRED") { FinanceAccessStore(db) { a.fetchedAt + 3600001 }.require(f.b) }
        f.p = FinancePosition(1000, 500, 500); repo.refresh(f.b, f.supplier, f)
        withContext(Dispatchers.IO) { db.openHelper.writableDatabase.execSQL("CREATE TRIGGER test_queue_failure BEFORE INSERT ON finance_outbox BEGIN SELECT RAISE(ABORT,'fixture failure'); END") }
        try { repo.recordPayment(f.b, newId(), newId(), f.supplier, 1, "cash"); fail("Atomic failure") } catch (_: android.database.sqlite.SQLiteConstraintException) { }
        assertTrue(db.financeDao().operations(f.b).isEmpty())
    } }
    @Test fun blockedSupplierDoesNotStarveUnrelatedSupplierBeyondBatchLimit() = runBlocking<Unit> { fixture { db, repo, f ->
        val head = repo.recordPayment(f.b, newId(), newId(), f.supplier, 1, "blocked")
        db.financeDao().mark(f.b, head.operationId, "CONFLICT", "NEEDS_REVIEW")
        repeat(200) { repo.recordPayment(f.b, newId(), newId(), f.supplier, 1, "queued behind conflict") }
        val other = repo.recordPayment(f.b, newId(), newId(), newId(), 1, "unrelated supplier")
        assertEquals(FinanceSyncResult.Examination, FinanceSync(db, f).flush())
        assertNotNull(db.financeDao().receipt(f.b, other.operationId))
        assertNull(db.financeDao().receipt(f.b, head.operationId))
        assertEquals(1, f.receipts.size)
    } }
    @Test fun migrationThreeToFourKeepsPurchaseAndWeighingDataAndKeys() = runBlocking<Unit> {
        val name = "finance-migration-${newId()}.db"; val device = newId(); val b = newId(); val user = newId()
        val source = newId(); val session = newId(); val supplier = newId(); val purchase = newId(); val version = newId(); val operation = newId()
        val canonical = "preserved immutable commercial snapshot"; val payload = "preserved queued request bytes"; val receipt = "preserved accepted receipt bytes"
        val schema = financeJson.parseToJsonElement(InstrumentationRegistry.getInstrumentation().context.assets.open("id.lame.app.core.local.AppDatabase/3.json").bufferedReader().readText()).jsonObject.getValue("database").jsonObject
        DeviceCredentials(context).save("synthetic-weighing"); PurchaseCredentials(context).save(b, "synthetic-purchase"); FinanceCredentials(context).save(b, "synthetic-finance")
        try {
            context.openOrCreateDatabase(name, Context.MODE_PRIVATE, null).use { old ->
                schema.getValue("entities").jsonArray.forEach { value -> val entity = value.jsonObject; val table = entity.getValue("tableName").jsonPrimitive.content
                    old.execSQL(entity.getValue("createSql").jsonPrimitive.content.replace("\${TABLE_NAME}", table))
                    entity["indices"]?.jsonArray?.forEach { old.execSQL(it.jsonObject.getValue("createSql").jsonPrimitive.content.replace("\${TABLE_NAME}", table)) }
                }
                old.execSQL("INSERT INTO installation VALUES(1,?)", arrayOf(device))
                old.execSQL("INSERT INTO weighing_workspace VALUES(?,?,?)", arrayOf(b, user, device))
                old.execSQL("INSERT INTO purchase_access VALUES(?,?,?,'OWNER',9999999999999,1,1,'[]',0)", arrayOf(b, user, device))
                old.execSQL("INSERT INTO purchase_sources VALUES(?,?,?,?,1,0,?,?,?,'SERVER',NULL,1)", arrayOf(b, source, session, supplier, "hash", canonical, "{}"))
                old.execSQL("INSERT INTO purchase_headers VALUES(?,?,?,?,?,'FINALIZED',2,1,'PENDING',NULL,NULL,NULL,?)", arrayOf(b, purchase, session, device, source, version))
                old.execSQL("INSERT INTO purchase_versions VALUES(?,?,?,?,1,NULL,NULL,?,?,1000,1000,?)", arrayOf(b, purchase, version, source, canonical, "digest", operation))
                old.execSQL("INSERT INTO purchase_outbox VALUES(1,?,?,?,2,?,'hash','intent','expected',NULL,'UNKNOWN','')", arrayOf(b, purchase, operation, payload))
                old.execSQL("INSERT INTO purchase_receipts VALUES(?,?,?,?)", arrayOf(b, newId(), purchase, receipt))
                old.execSQL("CREATE TABLE room_master_table(id INTEGER PRIMARY KEY,identity_hash TEXT)"); old.execSQL("INSERT INTO room_master_table VALUES(42,?)", arrayOf(schema.getValue("identityHash").jsonPrimitive.content)); old.version = 3
            }
            val db = openFinanceDb(context, name)
            try {
                assertEquals(device, db.weighingDao().workspace()!!.deviceId); assertEquals(user, db.purchaseDao().access(b)!!.userId); assertTrue(db.financeDao().contexts().isEmpty())
                assertEquals("FINALIZED", db.purchaseDao().purchase(b, purchase)!!.state)
                assertEquals(canonical, db.purchaseDao().version(b, version)!!.canonical)
                assertEquals(payload, db.purchaseDao().operation(b, operation)!!.payload)
                assertEquals("UNKNOWN", db.purchaseDao().operation(b, operation)!!.state)
                withContext(Dispatchers.IO) { db.openHelper.readableDatabase.query("SELECT receipt FROM purchase_receipts WHERE businessId=?", arrayOf(b)).use { assertTrue(it.moveToFirst()); assertEquals(receipt, it.getString(0)) } }
            }
            finally { db.close() }
            assertEquals("synthetic-weighing", DeviceCredentials(context).read()); assertEquals("Bearer synthetic-purchase", PurchaseCredentials(context).authorization(b)); assertEquals("Bearer synthetic-finance", FinanceCredentials(context).authorization(b))
        } finally { context.deleteDatabase(name) }
    }
}

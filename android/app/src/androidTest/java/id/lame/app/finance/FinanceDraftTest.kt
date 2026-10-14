package id.lame.app.finance

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.finance.data.*
import id.lame.app.finance.sync.*
import id.lame.app.purchase.data.PurchaseAccess
import id.lame.app.weighing.domain.newId
import kotlinx.coroutines.*
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test

class FinanceDraftTest {
    private val context get() = ApplicationProvider.getApplicationContext<Context>()
    @Test fun draftAndConfirmedIntentSurviveRestartWithSameIds() = runBlocking<Unit> {
        val name = "finance-draft-${newId()}.db"; var db = openFinanceDb(context, name); val f = FinanceFixture()
        try {
            var repo = FinanceRepository(db); repo.refreshSuppliers(f.b, f); repo.refresh(f.b, f.supplier, f)
            val draft = repo.beginDraft(f.b, f.supplier, "PAYMENT")
            repo.editDraft(draft.copy(amount = "200", reason = "Already paid")); repo.reviewDraft(f.b, draft.operationId)
            db.close(); db = openFinanceDb(context, name); repo = FinanceRepository(db)
            assertEquals(draft.operationId, repo.workspace(f.b).draft!!.operationId)
            val reviewed = repo.workspace(f.b).draft!!
            coroutineScope { repeat(4) { launch { repo.confirmDraft(reviewed, false) } } }
            db.close(); db = openFinanceDb(context, name); repo = FinanceRepository(db)
            val w = repo.workspace(f.b)
            assertEquals("SAVED", w.draft!!.stage); assertEquals(1, w.operations.size)
            assertEquals(draft.sourceId, w.operations.single().intent.sourceId)
            assertEquals("PENDING", w.operations.single().outbox.state)
            FinanceSync(db, f).flush(); FinanceSync(db, f).flush(); assertEquals(1, f.receipts.size)
            repo.closeDraft(f.b, draft.operationId)
            assertEquals(1, repo.workspace(f.b).operations.size)
        } finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun atomicConfirmationFailureKeepsReviewWithoutPosting() = runBlocking<Unit> {
        val name = "finance-draft-rollback-${newId()}.db"; val db = openFinanceDb(context, name); val f = FinanceFixture()
        try {
            val repo = FinanceRepository(db); repo.refreshSuppliers(f.b, f); repo.refresh(f.b, f.supplier, f)
            val d = repo.beginDraft(f.b, f.supplier, "PAYMENT"); repo.editDraft(d.copy(amount = "100", reason = "paid")); repo.reviewDraft(f.b, d.operationId)
            withContext(Dispatchers.IO) { db.openHelper.writableDatabase.execSQL("CREATE TRIGGER fail_saved BEFORE UPDATE ON finance_drafts WHEN NEW.stage='SAVED' BEGIN SELECT RAISE(ABORT,'fixture'); END") }
            try { repo.confirmDraft(repo.workspace(f.b).draft!!, false); fail("Expected rollback") } catch (_: android.database.sqlite.SQLiteConstraintException) { }
            assertTrue(db.financeDao().operations(f.b).isEmpty()); assertTrue(db.financeDao().outbox(f.b).isEmpty())
            assertEquals("REVIEW", repo.workspace(f.b).draft!!.stage)
        } finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun purchaseGrantNeverBecomesFinanceGrant() = runBlocking<Unit> {
        val name = "finance-grant-${newId()}.db"; val db = openFinanceDb(context, name)
        try {
            val b = newId(); db.purchaseDao().saveAccess(PurchaseAccess(b, newId(), newId(), "OWNER", Long.MAX_VALUE, 1, 1, "[]"))
            val repo = FinanceRepository(db); assertTrue(repo.businesses().isEmpty())
            try { repo.workspace(b); fail("Inherited purchase grant") } catch (e: FinanceFault) { assertEquals("ACCESS_REQUIRED", e.code) }
        } finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun changedReviewAndInsufficientAdvanceNeverPost() = runBlocking<Unit> {
        val name = "finance-review-${newId()}.db"; val db = openFinanceDb(context, name); val f = FinanceFixture()
        try {
            val repo = FinanceRepository(db); repo.refreshSuppliers(f.b, f); repo.refresh(f.b, f.supplier, f)
            val d = repo.beginDraft(f.b, f.supplier, "PAYMENT")
            repo.editDraft(d.copy(amount = "100", reason = "Cash")); repo.reviewDraft(f.b, d.operationId)
            val oldReview = repo.workspace(f.b).draft!!
            repo.editDraft(oldReview.copy(amount = "200")); repo.reviewDraft(f.b, d.operationId)
            try { repo.confirmDraft(oldReview, false); fail("Posted changed review") } catch (e: FinanceFault) { assertEquals("DRAFT_CHANGED", e.code) }
            repo.closeDraft(f.b, d.operationId)
            val use = repo.beginDraft(f.b, f.supplier, "ADVANCE_APPLICATION")
            repo.editDraft(use.copy(amount = "501", reason = "Offset", advanceKind = "OPENING", advanceSource = f.supplier))
            try { repo.reviewDraft(f.b, use.operationId); fail("Exceeded available source") } catch (e: FinanceFault) { assertEquals("INSUFFICIENT_ADVANCE_OR_PAYABLE", e.code) }
            assertTrue(db.financeDao().operations(f.b).isEmpty())
        } finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun migrationFourToFivePreservesFinancePendingAndReceipt() = runBlocking<Unit> {
        val name = "finance-v4-${newId()}.db"; val f = FinanceFixture(); val operation = newId(); val source = newId(); val accepted = newId()
        val schema = financeJson.parseToJsonElement(InstrumentationRegistry.getInstrumentation().context.assets.open("id.lame.app.core.local.AppDatabase/4.json").bufferedReader().readText()).jsonObject.getValue("database").jsonObject
        try {
            context.openOrCreateDatabase(name, Context.MODE_PRIVATE, null).use { old ->
                schema.getValue("entities").jsonArray.forEach { value -> val entity = value.jsonObject; val table = entity.getValue("tableName").jsonPrimitive.content
                    old.execSQL(entity.getValue("createSql").jsonPrimitive.content.replace("\${TABLE_NAME}", table))
                    entity["indices"]?.jsonArray?.forEach { old.execSQL(it.jsonObject.getValue("createSql").jsonPrimitive.content.replace("\${TABLE_NAME}", table)) }
                }
                old.execSQL("INSERT INTO finance_access VALUES(?,?,?,'OWNER',?,9999999999999,1,1,'ACTIVE',0)", arrayOf(f.b, f.actor, f.device, "[\"finance.read\",\"payment.record\"]"))
                for (id in listOf(operation, accepted)) old.execSQL("INSERT INTO finance_operations VALUES(?,?,?,?,?,?,'PAYMENT',100,?,?)", arrayOf(f.b, id, if (id == operation) source else newId(), f.supplier, f.device, f.actor, "immutable-$id", "0".repeat(64)))
                old.execSQL("INSERT INTO finance_outbox VALUES(1,?,?,'UNKNOWN','')", arrayOf(f.b, operation))
                old.execSQL("INSERT INTO finance_receipts VALUES(?,?,?)", arrayOf(f.b, accepted, "original receipt"))
                old.execSQL("CREATE TABLE room_master_table(id INTEGER PRIMARY KEY,identity_hash TEXT)"); old.execSQL("INSERT INTO room_master_table VALUES(42,?)", arrayOf(schema.getValue("identityHash").jsonPrimitive.content)); old.version = 4
            }
            val db = openFinanceDb(context, name)
            try {
                assertEquals("immutable-$operation", db.financeDao().operation(f.b, operation)!!.payload)
                assertEquals(source, db.financeDao().operation(f.b, operation)!!.sourceId)
                assertEquals("UNKNOWN", db.financeDao().outbox(f.b).single().state)
                assertEquals("original receipt", db.financeDao().receipt(f.b, accepted)!!.payload)
                assertNull(db.financeDao().draft(f.b)); assertTrue(db.financeDao().suppliers(f.b).isEmpty())
            } finally { db.close() }
        } finally { context.deleteDatabase(name) }
    }
}

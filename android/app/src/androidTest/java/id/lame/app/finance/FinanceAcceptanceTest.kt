package id.lame.app.finance

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.finance.data.*
import id.lame.app.finance.sync.*
import id.lame.app.weighing.domain.newId
import kotlinx.coroutines.*
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import java.io.File

@RunWith(AndroidJUnit4::class)
class FinanceAcceptanceTest {
    @Test fun durableFinanceLifecycle() = runBlocking<Unit> {
        val context = ApplicationProvider.getApplicationContext<Context>()
        val stage = InstrumentationRegistry.getArguments().getString("financeStage")
        val input = if (stage == null) null else financeJson.parseToJsonElement(File(context.filesDir, "finance-acceptance-input.json").readText()).jsonObject
        fun value(key: String) = input!!.getValue(key).jsonPrimitive.content
        val f = FinanceFixture(); val name = input?.getValue("database")?.jsonPrimitive?.content ?: "finance-acceptance-${newId()}.db"
        val b = input?.getValue("business")?.jsonPrimitive?.content ?: f.b
        val supplier = input?.getValue("supplier")?.jsonPrimitive?.content ?: f.supplier
        val credentials = FinanceCredentials(context)
        val transport: FinanceTransport = if (input == null) f else HttpFinanceTransport(financeApi(value("url"))) { credentials.authorization(it) }
        val db = openFinanceDb(context, name); val repo = FinanceRepository(db)
        fun key(label: String): String = if (input == null) newId() else value(label)
        try {
            if (stage == null || stage == "import") {
                if (input != null) credentials.save(b, value("token"))
                repo.refresh(b, supplier, transport)
                assertEquals("ACTIVE", db.financeDao().access(b)!!.cutover)
                assertNull(db.purchaseDao().access(b)); assertNull(db.weighingDao().workspace())
            }
            if (stage == null || stage == "prepare") {
                repo.recordPayment(b, key("payment_op"), key("payment_source"), supplier, if (input == null) 200 else 2000000, "Confirmed cash")
                repo.recordAdvance(b, key("advance_op"), key("advance_source"), supplier, if (input == null) 100 else 1000000, "Confirmed kasbon")
                assertTrue(db.financeDao().outbox(b).all { it.state == "PENDING" }); assertTrue(db.financeDao().outbox(b).all { db.financeDao().receipt(b, it.operationId) == null })
            }
            if (stage == "lost") { assertEquals(FinanceSyncResult.Retry, FinanceSync(db, transport).flush()); assertTrue(db.financeDao().outbox(b).any { it.state == "UNKNOWN" }) }
            if (stage == null || stage == "sync") {
                coroutineScope { repeat(4) { launch(Dispatchers.IO) { FinanceSync(db, transport).flush() } } }
                assertEquals(FinanceSyncResult.Complete, FinanceSync(db, transport).flush())
                assertTrue(db.financeDao().outbox(b).all { it.state == "ACKNOWLEDGED" })
            }
            if (stage == "apply") {
                repo.refresh(b, supplier, transport)
                repo.applyAdvance(b, value("apply_op"), value("apply_source"), supplier, 600000, "Offset kasbon", "ADVANCE", value("advance_source"))
                assertEquals(FinanceSyncResult.Complete, FinanceSync(db, transport).flush())
                repo.refresh(b, supplier, transport); assertEquals(6059700L, repo.position(b, supplier)!!.payable); assertEquals(400000L, repo.position(b, supplier)!!.advance)
            }
            if (stage == "credit") {
                repo.recordPayment(b, value("credit_op"), value("credit_source"), supplier, 7000000, "Confirmed excess payment")
                assertEquals(FinanceSyncResult.Complete, FinanceSync(db, transport).flush()); repo.refresh(b, supplier, transport)
                assertEquals(-940300L, repo.position(b, supplier)!!.payable); assertEquals(-1340300L, repo.position(b, supplier)!!.net)
            }
            if (stage == "prepare-conflict") {
                repo.refresh(b, supplier, transport); assertEquals(142100L, repo.position(b, supplier)!!.payable)
                repo.applyAdvance(b, value("conflict_op"), value("conflict_source"), supplier, 142100, "Requested offset", "ADVANCE", value("advance_source"))
            }
            if (stage == "conflict") {
                assertEquals(FinanceSyncResult.Examination, FinanceSync(db, transport).flush())
                assertEquals("CONFLICT", db.financeDao().outbox(b).last().state)
                assertEquals("INSUFFICIENT_ADVANCE_OR_PAYABLE", db.financeDao().issues(b).last().code)
                repo.recordPayment(b, value("revoked_op"), value("revoked_source"), supplier, 1, "Pending access check")
            }
            if (stage == "revoked") {
                assertEquals(FinanceSyncResult.AccessRequired, FinanceSync(db, transport).flush())
                assertEquals("ACCESS_REQUIRED", db.financeDao().outbox(b).last().state)
                assertTrue(db.financeDao().access(b)!!.blocked)
            }
            if (input != null) File(context.filesDir, "finance-acceptance-result.json").writeText(buildJsonObject {
                put("operations", buildJsonArray { db.financeDao().operations(b).forEach { op -> add(buildJsonObject { put("id", op.operationId); put("hash", op.requestHash); put("receipt", db.financeDao().receipt(b, op.operationId)?.payload ?: "") }) } })
            }.toString())
        } finally { db.close(); if (input == null) context.deleteDatabase(name) }
    }
}

package id.lame.app.inventory

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.finance.openFinanceDb
import id.lame.app.inventory.data.*
import id.lame.app.inventory.sync.*
import id.lame.app.weighing.domain.newId
import kotlinx.coroutines.*
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test
import java.io.File

class InventoryAcceptanceTest {
    @Test fun durableInventoryLifecycle() = runBlocking<Unit> {
        val context = ApplicationProvider.getApplicationContext<Context>()
        val stage = InstrumentationRegistry.getArguments().getString("inventoryStage")
        val input = if (stage == null) null else inventoryJson.parseToJsonElement(File(context.filesDir, "inventory-acceptance-input.json").readText()).jsonObject
        fun value(key: String) = input!!.getValue(key).jsonPrimitive.content
        val f = InventoryFixture()
        val b = if (input == null) f.b else value("business")
        val commodity = if (input == null) f.commodity else value("commodity")
        val source = if (input == null) f.source else value("source")
        val output = if (input == null) f.output else value("output")
        val name = if (input == null) "inventory-acceptance-${newId()}.db" else value("database")
        val credentials = InventoryCredentials(context)
        val transport: InventoryTransport = if (input == null) f else HttpInventoryTransport(inventoryApi(value("url")), credentials::authorization)
        val db = openFinanceDb(context, name)
        val repo = InventoryRepository(db)
        try {
            if (stage == null || stage == "import") {
                if (input != null) credentials.save(b, value("token"))
                repo.refresh(b, transport)
                assertEquals("ACTIVE", repo.dao.access(b)!!.cutover)
                assertEquals(10000L, repo.workspace(b).stocks.sumOf { it.grams })
                assertNull(db.purchaseDao().access(b)); assertNull(db.financeDao().access(b)); assertNull(db.weighingDao().workspace())
            }
            if (stage == null || stage == "prepare") {
                val d = repo.beginDraft(b, "SORT")
                repo.editDraft(d.copy(commodityId = commodity, sourceGradeId = source, inputKg = "10", lossKg = "1",
                    outputs = inventoryJson.encodeToString(listOf(InventoryDraftOutput(output, "7"), InventoryDraftOutput(source, "2"))), reason = "Test disposable sorting"))
                repo.reviewDraft(b, d.operationId)
                val review = repo.dao.draft(b)!!
                assertEquals(repo.confirmDraft(review), repo.confirmDraft(review))
                assertEquals("PENDING", repo.dao.outbox(b).single().state)
                assertNull(repo.dao.receipt(b, d.operationId))
            }
            if (stage == "lost") {
                assertEquals(InventorySyncResult.Retry, InventorySync(db, transport).flush())
                assertEquals("UNKNOWN", repo.dao.outbox(b).single().state)
            }
            if (stage == null || stage == "sync") {
                coroutineScope { repeat(3) { launch(Dispatchers.IO) { InventorySync(db, transport).flush() } } }
                assertEquals(InventorySyncResult.Complete, InventorySync(db, transport).flush())
                assertEquals("ACKNOWLEDGED", repo.dao.outbox(b).single().state)
                assertEquals(10000L, repo.workspace(b).stocks.sumOf { it.grams }) // no optimistic mutation
                repo.refresh(b, transport)
                assertEquals(9000L, repo.workspace(b).stocks.sumOf { it.grams })
                assertEquals(2000L, repo.workspace(b).stocks.single { it.gradeId == source }.grams)
            }
            if (stage == null || stage == "shrink") {
                repo.closeDraft(b, repo.dao.draft(b)!!.operationId)
                val d = repo.beginDraft(b, "SHRINKAGE")
                repo.editDraft(d.copy(commodityId = commodity, sourceGradeId = output, inputKg = "0,123", reason = "Test disposable shrinkage"))
                repo.reviewDraft(b, d.operationId); repo.confirmDraft(repo.dao.draft(b)!!)
                assertEquals(InventorySyncResult.Complete, InventorySync(db, transport).flush())
                repo.refresh(b, transport)
                assertEquals(8877L, repo.workspace(b).stocks.sumOf { it.grams })
                assertEquals(6877L, repo.workspace(b).stocks.single { it.gradeId == output }.grams)
                assertEquals(2, repo.dao.operations(b).size)
                assertTrue(repo.dao.outbox(b).all { it.state == "ACKNOWLEDGED" })
                if (input != null) assertEquals(4, repo.workspace(b).history.size)
            }
            if (input != null) File(context.filesDir, "inventory-acceptance-result.json").writeText(buildJsonObject {
                put("operations", buildJsonArray { repo.dao.operations(b).forEach { op -> add(buildJsonObject {
                    put("id", op.operationId); put("payload", op.payload); put("receipt", repo.dao.receipt(b, op.operationId)?.payload ?: "")
                }) } })
            }.toString())
        } finally { db.close(); if (input == null) context.deleteDatabase(name) }
    }
}

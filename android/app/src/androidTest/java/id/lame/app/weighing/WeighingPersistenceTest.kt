package id.lame.app.weighing

import id.lame.app.inventory.data.*
import id.lame.app.sales.data.*
import android.content.Context
import id.lame.app.finance.data.*
import androidx.room.Room
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import id.lame.app.core.local.AppDatabase
import id.lame.app.weighing.data.*
import id.lame.app.weighing.domain.*
import id.lame.app.weighing.sync.*
import id.lame.app.purchase.data.PURCHASE_MIGRATION_2_3
import kotlinx.coroutines.*
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import retrofit2.HttpException
import retrofit2.Response
import java.io.IOException

@RunWith(AndroidJUnit4::class)
class WeighingPersistenceTest {
    private val context get() = ApplicationProvider.getApplicationContext<Context>()
    private fun open(name: String) = Room.databaseBuilder(context, AppDatabase::class.java, name)
        .addMigrations(WEIGHING_MIGRATION_1_2, PURCHASE_MIGRATION_2_3, FINANCE_MIGRATION_3_4, FINANCE_UI_MIGRATION_4_5, INVENTORY_MIGRATION_5_6, SALES_MIGRATION_6_7, id.lame.app.owner.OWNER_MIGRATION_7_8).addCallback(FINANCE_CALLBACK).addCallback(FINANCE_UI_CALLBACK).addCallback(INVENTORY_CALLBACK).addCallback(SALES_CALLBACK).addCallback(WEIGHING_CALLBACK).build()
    private suspend fun fixture(db: AppDatabase): Pair<WeighingRepository, String> {
        val repo = WeighingRepository(db)
        repo.enroll(Workspace(newId(), newId(), newId()))
        val supplier = repo.saveCatalog("SUPPLIER", "Pak Amir")
        val commodity = repo.saveCatalog("COMMODITY", "Wortel")
        val grade = repo.saveCatalog("GRADE", "Besar", commodity)
        val preset = repo.saveCatalog("PRESET", "Keranjang", tare = 2200)
        return repo to repo.createSession(supplier, commodity, grade, preset, 23)
    }
    private suspend fun rejects(block: suspend () -> Unit) {
        try { block(); fail("Expected rejection") } catch (_: IllegalArgumentException) { }
    }
    @Test fun offlineSessionSurvivesReopenWithAuditAndNoDoubleTap() = runBlocking<Unit> {
        val name = "weighing-${newId()}.db"
        var db = open(name)
        try {
            val (repo, id) = fixture(db); val w = repo.workspace(); val dao = repo.dao
            assertEquals("DRAFT", dao.session(w.businessId, id)!!.state)
            val operation = newId()
            coroutineScope { repeat(8) { launch(Dispatchers.IO) { repo.addEntry(id, "51,4", operation) } } }
            repo.addEntry(id, "51,4", newId()) // Equal weights are two real packages.
            assertEquals(2, dao.entries(w.businessId, id).size)
            rejects { repo.addEntry(id, "52", operation) }
            val before = dao.outbox(w.businessId).size
            rejects { repo.addEntry(id, "1", newId()) } // Tare greater than gross rolls back.
            assertEquals(before, dao.outbox(w.businessId).size)
            val old = dao.session(w.businessId, id)!!
            val small = repo.saveCatalog("GRADE", "Kecil", old.selectedCommodityId)
            repo.selectContext(id, old.selectedCommodityId!!, small, old.selectedPresetId)
            repo.addEntry(id, "20", newId())
            val originals = dao.entries(w.businessId, id)
            repo.correctEntry(id, originals.last().id, 20000, 2200, "Urungkan", true)
            var effective = effectiveEntries(originals, dao.corrections(w.businessId, id))
            assertEquals(WeighingTotals(2, 102800, 4400, 98400), totals(effective))
            assertEquals(1, reviewGroups(effective).size)
            repo.addEntry(id, "21", newId())
            assertEquals(listOf(1, 2, 3, 4), dao.entries(w.businessId, id).map { it.sequenceNumber })
            repo.saveCatalog("PRESET", "Keranjang", tare = 3000, existingId = old.selectedPresetId)
            assertEquals(2200L, dao.entries(w.businessId, id).first().tareWeightGrams)
            db.close(); db = open(name)
            val reopened = WeighingRepository(db)
            assertEquals(small, reopened.dao.session(w.businessId, id)!!.selectedGradeId)
            assertEquals(4, reopened.dao.entries(w.businessId, id).size)
            assertEquals(1, reopened.dao.corrections(w.businessId, id).size)
            assertTrue(reopened.dao.entries(newId(), id).isEmpty())
            reopened.changeState(id, "session.review"); reopened.changeState(id, "session.finalize")
            val finalized = reopened.dao.session(w.businessId, id)!!
            rejects { reopened.addEntry(id, "30", newId()) }
            reopened.correctEntry(id, originals.first().id, 52000, 2200, "Salah baca", false)
            assertEquals(finalized.finalizedAt, reopened.dao.session(w.businessId, id)!!.finalizedAt)
            assertEquals("FINALIZED", reopened.dao.session(w.businessId, id)!!.state)
            assertEquals(51400L, reopened.dao.entries(w.businessId, id).first().grossWeightGrams)
            effective = effectiveEntries(reopened.dao.entries(w.businessId, id), reopened.dao.corrections(w.businessId, id))
            assertEquals(2, reviewGroups(effective).size)
            assertEquals(117800L, totals(effective).net)
            assertTrue(reopened.dao.outbox(w.businessId).all { it.state == "PENDING" })
            withContext(Dispatchers.IO) {
                assertThrows(android.database.sqlite.SQLiteConstraintException::class.java) {
                    db.openHelper.writableDatabase.execSQL("UPDATE weighing_entries SET grossWeightGrams=1")
                }
            }
        } finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun versionOneMigrationPreservesInstallation() = runBlocking {
        val name = "migration-${newId()}.db"
        try {
            // Exact v1 schema, including its exported Room identity hash.
            context.openOrCreateDatabase(name, Context.MODE_PRIVATE, null).use { old ->
                old.execSQL("CREATE TABLE installation (singletonId INTEGER NOT NULL,deviceId TEXT NOT NULL,PRIMARY KEY(singletonId))")
                old.execSQL("INSERT INTO installation VALUES(1,'preserved-device')")
                old.execSQL("CREATE TABLE room_master_table (id INTEGER PRIMARY KEY,identity_hash TEXT)")
                old.execSQL("INSERT INTO room_master_table VALUES(42,'12f6c55a221dfe8375904471f5fa47d8')")
                old.version = 1
            }
            val db = open(name)
            try {
                // Opening validates every migrated table/index against the generated v2 schema.
                val (repo, id) = fixture(db)
                repo.addEntry(id, "10", newId())
                withContext(Dispatchers.IO) {
                    db.openHelper.readableDatabase.query("SELECT deviceId FROM installation").use {
                        assertTrue(it.moveToFirst()); assertEquals("preserved-device", it.getString(0))
                    }
                }
            } finally { db.close() }
        } finally { context.deleteDatabase(name) }
    }
    @Test fun lostResponseAndConcurrentExecutionsKeepOneAcceptedCopy() = runBlocking {
        val name = "sync-${newId()}.db"; val db = open(name)
        try {
            val (repo, id) = fixture(db); val w = repo.workspace()
            repo.addEntry(id, "51,4", newId())
            val accepted = mutableMapOf<String, OperationReceipt>(); var loseResponse = true
            val transport = object : WeighingTransport {
                override suspend fun send(operation: WeighingOperation): OperationReceipt = synchronized(accepted) {
                    val receipt = accepted.getOrPut(operation.operationId) { OperationReceipt(operation.operationId, operation.entityId, operation.baseRevision + 1, "ACCEPTED") }
                    if (loseResponse) { loseResponse = false; throw IOException("response lost after commit") }
                    receipt
                }
                override suspend fun catalog(after: String?) = emptyList<CatalogItem>()
            }
            assertEquals(SyncResult.Retry, SyncEngine(db, transport).flush())
            assertEquals(1, accepted.size)
            assertTrue(repo.dao.outbox(w.businessId).all { it.state == "PENDING" })
            // Independent instances model duplicate WorkManager execution, not merely a shared mutex.
            coroutineScope { repeat(3) { launch(Dispatchers.IO) { assertEquals(SyncResult.Complete, SyncEngine(db, transport).flush()) } } }
            assertEquals(repo.dao.outbox(w.businessId).size, accepted.size)
            assertTrue(repo.dao.outbox(w.businessId).all { it.state == "ACKNOWLEDGED" })
            assertEquals(1, repo.dao.entries(w.businessId, id).size)
        } finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun staleRevisionBlocksAggregateWithoutDiscardingLocalData() = runBlocking {
        val name = "conflict-${newId()}.db"; val db = open(name)
        try {
            val (repo, id) = fixture(db); val w = repo.workspace()
            repo.addEntry(id, "51", newId()); repo.addEntry(id, "52", newId())
            val unrelated = repo.saveCatalog("SUPPLIER", "Tetap terkirim")
            val sent = mutableListOf<WeighingOperation>()
            val transport = object : WeighingTransport {
                override suspend fun send(operation: WeighingOperation): OperationReceipt {
                    sent.add(operation)
                    if (operation.kind == "entry.add") throw HttpException(Response.error<Unit>(409, "conflict".toResponseBody()))
                    return OperationReceipt(operation.operationId, operation.entityId, operation.baseRevision + 1, "ACCEPTED")
                }
                override suspend fun catalog(after: String?) = emptyList<CatalogItem>()
            }
            SyncEngine(db, transport).flush(); SyncEngine(db, transport).flush()
            assertEquals(1, sent.count { it.kind == "entry.add" })
            assertTrue(sent.any { it.entityId == unrelated })
            assertEquals(2, repo.dao.entries(w.businessId, id).size)
            assertEquals(1, repo.dao.outbox(w.businessId).count { it.state == "CONFLICT" })
            assertEquals(1, repo.dao.outbox(w.businessId).count { it.state == "PENDING" })
        } finally { db.close(); context.deleteDatabase(name) }
    }
}

package id.lame.app.purchase

import id.lame.app.inventory.data.*
import id.lame.app.sales.data.*
import android.content.Context
import id.lame.app.finance.data.*
import androidx.room.Room
import androidx.room.withTransaction
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.core.local.AppDatabase
import id.lame.app.purchase.data.*
import id.lame.app.purchase.sync.*
import id.lame.app.weighing.data.*
import id.lame.app.weighing.domain.newId
import id.lame.app.weighing.domain.now
import id.lame.app.weighing.sync.*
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
import java.util.Date
import java.util.Locale
import java.util.TimeZone

internal val purchaseCommands = listOf("create", "segment.create", "entries.assign", "price.set", "source.refresh", "review", "finalize", "cancel", "reopen",
    "adjustment.create", "adjustment.segment.create", "adjustment.entries.assign", "adjustment.price.set", "adjustment.review", "adjustment.apply", "adjustment.cancel").map { "purchase.$it" }
internal fun date(value: Long) = SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss.SSS'Z'", Locale.US).apply { timeZone = TimeZone.getTimeZone("UTC") }.format(Date(value))
internal fun openPurchaseDatabase(context: Context, name: String) = Room.databaseBuilder(context, AppDatabase::class.java, name)
    .addMigrations(WEIGHING_MIGRATION_1_2, PURCHASE_MIGRATION_2_3, FINANCE_MIGRATION_3_4, FINANCE_UI_MIGRATION_4_5, INVENTORY_MIGRATION_5_6, SALES_MIGRATION_6_7, id.lame.app.owner.OWNER_MIGRATION_7_8).addCallback(FINANCE_CALLBACK).addCallback(FINANCE_UI_CALLBACK).addCallback(INVENTORY_CALLBACK).addCallback(SALES_CALLBACK).addCallback(WEIGHING_CALLBACK).addCallback(PURCHASE_CALLBACK).build()
internal fun capabilities(business: String, device: String = newId(), user: String = newId()) = PurchaseCapabilities(business, user, device, "OWNER",
    purchaseCommands, "purchase-pilot-v1", date(System.currentTimeMillis() + 3600000), now(), true)
internal fun manifest(business: String, count: Int = 2): SourceManifest {
    val commodity = newId(); val grade = newId(); val session = newId(); val supplier = newId()
    val entries = (1..count).map { PurchaseEntry(newId(), null, it.toLong(), commodity, grade, null,
        if (it == count) 1000 else 51400, if (it == count) 0 else 2200, if (it == count) 1000 else 49200, "ACTIVE") }
    val source = PurchaseSource(business, session, supplier, 7, true, count, entries)
    return SourceManifest(business, session, supplier, 7, count, source.hash, "weighing-source-v1", entries)
}
internal class FixtureTransport(private val db: AppDatabase, var capability: PurchaseCapabilities, var manifest: SourceManifest) : PurchaseTransport {
    val accepted = mutableMapOf<String, PurchaseReceipt>()
    val sent = mutableListOf<String>()
    var loseResponse = false
    var error: Int? = null
    var mismatch = false
    var interruptSource = false
    override suspend fun capabilities(business: String): PurchaseCapabilities {
        if (error == 401 || error == 403) throw HttpException(Response.error<Unit>(error!!, "{}".toResponseBody()))
        return capability.copy(fetchedAt = now())
    }
    override suspend fun source(business: String, session: String): SourceManifest {
        if (interruptSource) throw IOException("Download interrupted")
        return manifest
    }
    override suspend fun send(business: String, exactBody: String): PurchaseReceipt {
        val operation = purchaseJson.decodeFromString<PurchaseOperation>(exactBody)
        error?.let { throw HttpException(Response.error<Unit>(it, """{"error":{"code":"STALE_REVISION"}}""".toResponseBody())) }
        val stored = db.purchaseDao().operation(business, operation.operationId)!!
        assertEquals(stored.requestHash, sha256(exactBody))
        return synchronized(accepted) {
            sent.add(exactBody)
            val receipt = accepted.getOrPut(operation.operationId) { purchaseJson.decodeFromString<PurchaseReceipt>(stored.expectedReceipt).copy(acceptedAt = now()) }
            if (loseResponse) { loseResponse = false; throw IOException("committed response lost") }
            if (mismatch && receipt.reviewDigest.isNotEmpty()) receipt.copy(grandTotalRupiah = receipt.grandTotalRupiah!! + 1) else receipt
        }
    }
}

@RunWith(AndroidJUnit4::class)
class PurchasePersistenceTest {
    private val context get() = ApplicationProvider.getApplicationContext<Context>()
    private suspend fun rejected(code: String, action: suspend () -> Unit) {
        try { action(); fail("Expected $code") } catch (e: PurchaseFault) { assertEquals(code, e.code) }
    }
    private suspend fun fixture(db: AppDatabase, count: Int = 2): Triple<PurchaseRepository, SourceRow, FixtureTransport> {
        val repo = PurchaseRepository(db); val cap = capabilities(newId()); repo.access.cache(cap)
        val transport = FixtureTransport(db, cap, manifest(cap.businessId, count))
        val source = repo.sources.download(cap.businessId, transport.manifest.sessionId, transport)
        return Triple(repo, source, transport)
    }
    private suspend fun priced(repo: PurchaseRepository, source: SourceRow, rate: Long = 1000): PurchaseReceipt {
        val business = source.businessId; var r = repo.createPurchase(business, source.id, newId())
        val entries = repo.dao.sourceEntries(business, source.id)
        r = repo.createSegment(business, r.purchaseId, r.revision, newId(), entries[0].commodityId, entries[0].gradeId)
        val segment = r.entityId
        r = repo.assignPackages(business, r.purchaseId, r.revision, newId(), segment, entries.map { it.entryId })
        return repo.setPrice(business, r.purchaseId, r.revision, newId(), segment, "FINAL", rate)
    }
    @Test fun migrationTwoToThreePreservesWeighingQueueIdentityAndCredential() = runBlocking<Unit> {
        val name = "purchase-migration-${newId()}.db"; val business = newId(); val user = newId(); val device = newId()
        val operation = newId(); val supplier = newId(); val session = newId()
        val commodity = newId(); val grade = newId(); val entry = newId(); val correction = newId()
        val payload = weighingJson.encodeToString(WeighingOperation(operation, business, device, session, kind = "session.create", occurredAt = now(), payload = OperationPayload(supplierId = supplier)))
        val schema = purchaseJson.parseToJsonElement(InstrumentationRegistry.getInstrumentation().context.assets.open("id.lame.app.core.local.AppDatabase/2.json").bufferedReader().readText()).jsonObject.getValue("database").jsonObject
        DeviceCredentials(context).save("synthetic-migration-credential")
        try {
            context.openOrCreateDatabase(name, Context.MODE_PRIVATE, null).use { old ->
                schema.getValue("entities").jsonArray.forEach { value ->
                    val entity = value.jsonObject; val table = entity.getValue("tableName").jsonPrimitive.content
                    old.execSQL(entity.getValue("createSql").jsonPrimitive.content.replace("\${TABLE_NAME}", table))
                    entity["indices"]?.jsonArray?.forEach { old.execSQL(it.jsonObject.getValue("createSql").jsonPrimitive.content.replace("\${TABLE_NAME}", table)) }
                }
                old.execSQL("INSERT INTO installation VALUES(1,?)", arrayOf(device))
                old.execSQL("INSERT INTO weighing_workspace VALUES(?,?,?)", arrayOf(business, user, device))
                old.execSQL("INSERT INTO weighing_catalog VALUES(?,?, 'SUPPLIER','Preserved',NULL,'','','','',1,0,0,1,?,?)", arrayOf(business, supplier, now(), now()))
                old.execSQL("INSERT INTO weighing_sessions VALUES(?,?,?,?,?,NULL,'DRAFT','',1,?,NULL,NULL,NULL,NULL)", arrayOf(business, session, supplier, user, device, now()))
                old.execSQL("INSERT INTO weighing_outbox VALUES(1,?,?,?,?, 'PENDING','')", arrayOf(business, operation, session, payload))
                old.execSQL("INSERT INTO weighing_catalog VALUES(?,?,'COMMODITY','Commodity',NULL,'','','','',1,0,0,1,?,?)", arrayOf(business, commodity, now(), now()))
                old.execSQL("INSERT INTO weighing_catalog VALUES(?,?,'GRADE','Grade',?,'','','','',1,0,0,1,?,?)", arrayOf(business, grade, commodity, now(), now()))
                old.execSQL("INSERT INTO weighing_entries VALUES(?,?,?,1,?,?,NULL,51400,2200,49200,?,?,?,2)", arrayOf(business, entry, session, commodity, grade, user, device, now()))
                old.execSQL("INSERT INTO weighing_corrections VALUES(?,?,?,?,?,?,NULL,52000,2200,49800,'ACTIVE','Audited correction',?,?,?,3)", arrayOf(business, correction, session, entry, commodity, grade, user, device, now()))
                old.execSQL("CREATE TABLE room_master_table (id INTEGER PRIMARY KEY,identity_hash TEXT)")
                old.execSQL("INSERT INTO room_master_table VALUES(42,?)", arrayOf(schema.getValue("identityHash").jsonPrimitive.content))
                old.version = 2
            }
            val db = openPurchaseDatabase(context, name)
            try {
                assertEquals(device, db.weighingDao().workspace()!!.deviceId)
                assertEquals(payload, db.weighingDao().operation(business, operation)!!.payload)
                assertEquals("PENDING", db.weighingDao().operation(business, operation)!!.state)
                assertEquals(session, db.weighingDao().session(business, session)!!.id)
                assertEquals(49200L, db.weighingDao().entries(business, session).single().netWeightGrams)
                assertEquals(correction, db.weighingDao().corrections(business, session).single().id)
                assertEquals(49800L, db.weighingDao().corrections(business, session).single().netWeightGrams)
                withContext(Dispatchers.IO) { db.openHelper.readableDatabase.query("SELECT deviceId FROM installation").use { c -> assertTrue(c.moveToFirst()); assertEquals(device, c.getString(0)) } }
                assertEquals("synthetic-migration-credential", DeviceCredentials(context).read())
                assertTrue(db.purchaseDao().contexts().isEmpty())
            } finally { db.close() }
        } finally {
            context.deleteDatabase(name)
            context.getSharedPreferences("weighing_credentials", Context.MODE_PRIVATE).edit().clear().commit()
        }
    }
    @Test fun offlineSaveReviewFinalizeReopenAndConcurrentRetries() = runBlocking<Unit> {
        val name = "purchase-offline-${newId()}.db"; var db = openPurchaseDatabase(context, name)
        try {
            var (repo, source, transport) = fixture(db)
            val operation = newId()
            coroutineScope { repeat(5) { launch(Dispatchers.IO) { repo.createPurchase(source.businessId, source.id, operation) } } }
            assertEquals(1, repo.dao.outbox(source.businessId).size)
            var r = repo.createPurchase(source.businessId, source.id, operation)
            rejected("ASSIGNMENT_INCOMPLETE") { repo.review(source.businessId, r.purchaseId, r.revision, newId()) }
            val entries = repo.dao.sourceEntries(source.businessId, source.id)
            r = repo.createSegment(source.businessId, r.purchaseId, r.revision, newId(), entries[0].commodityId, entries[0].gradeId)
            val segment = r.entityId
            r = repo.assignPackages(source.businessId, r.purchaseId, r.revision, newId(), segment, entries.map { it.entryId })
            r = repo.setPrice(source.businessId, r.purchaseId, r.revision, newId(), segment, "PROVISIONAL", null)
            rejected("PRICE_INCOMPLETE") { repo.review(source.businessId, r.purchaseId, r.revision, newId()) }
            r = repo.setPrice(source.businessId, r.purchaseId, r.revision, newId(), segment, "PROVISIONAL", 1000, "estimated")
            r = repo.review(source.businessId, r.purchaseId, r.revision, newId())
            assertEquals(50200L, r.grandTotalRupiah)
            rejected("INVALID_STATE") { repo.finalizePurchase(source.businessId, r.purchaseId, r.revision, newId(), r.reviewDigest) }
            r = repo.setPrice(source.businessId, r.purchaseId, r.revision, newId(), segment, "FINAL", 1000, "agreed")
            r = repo.review(source.businessId, r.purchaseId, r.revision, newId())
            val finalOperation = newId(); val reviewed = r
            r = repo.finalizePurchase(source.businessId, r.purchaseId, r.revision, finalOperation, r.reviewDigest)
            assertEquals("PENDING", repo.dao.purchase(source.businessId, r.purchaseId)!!.syncState)
            val wire = repo.dao.operation(source.businessId, finalOperation)!!.payload
            val revisedEntries = transport.manifest.entries.mapIndexed { i, e -> if (i == 0) e.copy(correctionId = newId()) else e }
            val revised = PurchaseSource(source.businessId, source.sessionId, source.supplierId, 8, true, revisedEntries.size, revisedEntries)
            transport.manifest = transport.manifest.copy(revision = 8, entries = revisedEntries, sourceHash = revised.hash)
            val newSource = repo.sources.download(source.businessId, source.sessionId, transport)
            db.close(); db = openPurchaseDatabase(context, name); repo = PurchaseRepository(db)
            assertEquals(r, repo.finalizePurchase(source.businessId, r.purchaseId, reviewed.revision, finalOperation, reviewed.reviewDigest))
            assertEquals(wire, repo.dao.operation(source.businessId, finalOperation)!!.payload)
            rejected("OPERATION_REUSED") { repo.finalizePurchase(source.businessId, r.purchaseId, reviewed.revision, finalOperation, "wrong") }
            assertEquals(1, repo.history(source.businessId, r.purchaseId).size)
            assertEquals(3, repo.dao.priceHistory(source.businessId, segment).size)
            assertNull(db.weighingDao().workspace())
            withContext(Dispatchers.IO) {
                assertThrows(android.database.sqlite.SQLiteConstraintException::class.java) { db.openHelper.writableDatabase.execSQL("UPDATE purchase_versions SET total=1") }
                assertThrows(android.database.sqlite.SQLiteConstraintException::class.java) { db.openHelper.writableDatabase.execSQL("UPDATE purchase_outbox SET payload='{}'") }
                assertThrows(android.database.sqlite.SQLiteConstraintException::class.java) {
                    db.openHelper.writableDatabase.execSQL("UPDATE purchase_headers SET sourceId=? WHERE businessId=? AND id=?", arrayOf(newSource.id, source.businessId, r.purchaseId))
                }
            }
        } finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun lostServerResponseAndDuplicateWorkersAcknowledgeOneChain() = runBlocking<Unit> {
        val name = "purchase-sync-${newId()}.db"; val db = openPurchaseDatabase(context, name)
        try {
            val (repo, source, transport) = fixture(db)
            var r = priced(repo, source); r = repo.review(source.businessId, r.purchaseId, r.revision, newId())
            r = repo.finalizePurchase(source.businessId, r.purchaseId, r.revision, newId(), r.reviewDigest)
            transport.loseResponse = true
            assertEquals(PurchaseSyncResult.Retry, PurchaseSync(db, transport).flush())
            assertEquals(1, transport.accepted.size)
            coroutineScope { repeat(4) { launch(Dispatchers.IO) { PurchaseSync(db, transport).flush() } } }
            assertEquals(PurchaseSyncResult.Complete, PurchaseSync(db, transport).flush())
            assertEquals(repo.dao.outbox(source.businessId).size, transport.accepted.size)
            assertTrue(repo.dao.outbox(source.businessId).all { it.state == "ACKNOWLEDGED" })
            assertEquals("SYNCED", repo.dao.purchase(source.businessId, r.purchaseId)!!.syncState)
            assertEquals(r.revision, repo.dao.purchase(source.businessId, r.purchaseId)!!.acceptedRevision)
        } finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun incompleteStaleSourcesAndAccessRevocationRetainWork() = runBlocking<Unit> {
        val name = "purchase-source-${newId()}.db"; val db = openPurchaseDatabase(context, name)
        try {
            val (repo, source, transport) = fixture(db)
            var r = priced(repo, source)
            assertTrue(repo.sources.available(source.businessId, newId()) is SourceAvailability.Missing)
            val complete = transport.manifest
            transport.interruptSource = true
            try { repo.sources.download(source.businessId, source.sessionId, transport); fail("Interrupted import") } catch (_: IOException) { }
            transport.interruptSource = false
            transport.manifest = complete.copy(sourceHash = "0".repeat(64))
            rejected("INCOMPLETE_SOURCE") { repo.sources.download(source.businessId, source.sessionId, transport) }
            transport.manifest = complete
            transport.manifest = transport.manifest.copy(entries = transport.manifest.entries.take(1))
            rejected("INVALID_SOURCE") { repo.sources.download(source.businessId, source.sessionId, transport) }
            assertEquals(source.id, repo.dao.sourceHead(source.businessId, source.sessionId)!!.sourceId)
            val old = repo.dao.sourceEntries(source.businessId, source.id)
            val entries = old.map { PurchaseEntry(it.entryId, newId(), it.sequence, it.commodityId, it.gradeId, it.presetId, it.gross+1000, it.tare, it.net+1000, "ACTIVE") }
            val updated = PurchaseSource(source.businessId, source.sessionId, source.supplierId, 8, true, 2, entries)
            transport.manifest = SourceManifest(source.businessId, source.sessionId, source.supplierId, 8, 2, updated.hash, "weighing-source-v1", entries)
            val fresh = repo.sources.download(source.businessId, source.sessionId, transport)
            rejected("SOURCE_CHANGED") { repo.review(source.businessId, r.purchaseId, r.revision, newId()) }
            r = repo.refreshSource(source.businessId, r.purchaseId, r.revision, newId(), fresh.id, true)
            assertTrue(repo.dao.assignments(source.businessId, r.purchaseId).isEmpty())
            val queued = repo.dao.outbox(source.businessId)
            transport.error = 403
            assertEquals(PurchaseSyncResult.AccessRequired, PurchaseSync(db, transport).flush())
            rejected("ACCESS_REQUIRED") { repo.review(source.businessId, r.purchaseId, r.revision, newId()) }
            assertEquals(queued.map { it.payload }, repo.dao.outbox(source.businessId).map { it.payload })
            assertTrue(repo.dao.outbox(source.businessId).all { it.state == "ACCESS_REQUIRED" })
            val expired = PurchaseAccessStore(db) { System.currentTimeMillis() + 7200000 }
            rejected("ACCESS_REQUIRED") { expired.require(source.businessId) }
        } finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun adjustmentsKeepImmutableVersionsAndSignedDeltas() = runBlocking<Unit> {
        val name = "purchase-adjustments-${newId()}.db"; val db = openPurchaseDatabase(context, name)
        try {
            val (repo, source, _) = fixture(db); val b = source.businessId
            var r = priced(repo, source); r = repo.review(b, r.purchaseId, r.revision, newId())
            r = repo.finalizePurchase(b, r.purchaseId, r.revision, newId(), r.reviewDigest)
            val original = repo.history(b, r.purchaseId).single()
            val segment = repo.dao.selections(b, r.purchaseId).single().segmentId
            for ((rate, delta) in listOf(2000L to 50200L, 1000L to -50200L, 1000L to 0L)) {
                r = repo.createAdjustment(b, r.purchaseId, r.revision, newId(), source.id, "PRICE", "Agreed correction")
                val adjustment = r.entityId
                r = repo.setPrice(b, r.purchaseId, r.revision, newId(), segment, "FINAL", rate, "Agreed correction", adjustment = adjustment)
                r = repo.review(b, r.purchaseId, r.revision, newId(), adjustment)
                r = repo.applyAdjustment(b, r.purchaseId, r.revision, newId(), adjustment, r.reviewDigest)
                assertEquals(delta, r.deltaRupiah)
                assertEquals(original, repo.history(b, r.purchaseId).first())
                rejected("INVALID_STATE") { repo.cancelAdjustment(b, r.purchaseId, r.revision, newId(), adjustment, "Not allowed") }
            }
            assertEquals(4, repo.history(b, r.purchaseId).size)
            withContext(Dispatchers.IO) {
                assertThrows(android.database.sqlite.SQLiteConstraintException::class.java) {
                    db.openHelper.writableDatabase.execSQL("UPDATE purchase_adjustments SET state='DRAFT'")
                }
            }
        } finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun dependencyWaitsForSpecificWeighingCorrectionReceipt() = runBlocking<Unit> {
        val name = "purchase-dependency-${newId()}.db"; val db = openPurchaseDatabase(context, name)
        try {
            val repo = PurchaseRepository(db); val cap = capabilities(newId()); val b = cap.businessId
            repo.access.cache(cap)
            val weighing = WeighingRepository(db)
            weighing.enroll(Workspace(b, newId(), newId()))
            val supplier = weighing.saveCatalog("SUPPLIER", "Supplier")
            val commodity = weighing.saveCatalog("COMMODITY", "Commodity")
            val grade = weighing.saveCatalog("GRADE", "Grade", commodity)
            val session = weighing.createSession(supplier, commodity, grade, null, 1)
            weighing.addEntry(session, "1", newId())
            weighing.changeState(session, "session.review"); weighing.changeState(session, "session.finalize")
            val finalOp = db.weighingDao().outbox(b).last().operationId
            val correctionOp = newId(); val entry = db.weighingDao().entries(b, session).single()
            weighing.correctEntry(session, entry.id, 2000, 0, "Correct weight", false, correctionOp)
            rejected("DEPENDENCY_CONFLICT") { repo.sources.copyLocalWeighing(b, session, finalOp) }
            val source = repo.sources.copyLocalWeighing(b, session, correctionOp)
            repo.createPurchase(b, source.id, newId())
            val transport = FixtureTransport(db, cap, manifest(b))
            db.weighingDao().markOperation(b, finalOp, "ACKNOWLEDGED")
            assertEquals(PurchaseSyncResult.Retry, PurchaseSync(db, transport).flush())
            assertTrue(transport.sent.isEmpty())
            db.weighingDao().markOperation(b, correctionOp, "ACKNOWLEDGED")
            assertEquals(PurchaseSyncResult.Complete, PurchaseSync(db, transport).flush())
            assertEquals(1, transport.sent.size)
            assertEquals(1000L, db.weighingDao().entries(b, session).single().netWeightGrams)
            assertEquals(2000L, repo.dao.sourceEntries(b, source.id).single().net)
        } finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun zeroPriceOverflowAndExpiredCapabilityFailWithoutPartialWrites() = runBlocking<Unit> {
        val name = "purchase-overflow-${newId()}.db"; val db = openPurchaseDatabase(context, name)
        try {
            val (repo, source, transport) = fixture(db); val b = source.businessId
            var r = priced(repo, source); val segment = repo.dao.selections(b, r.purchaseId).single().segmentId
            val size = repo.dao.outbox(b).size
            rejected("INVALID_STATE") { repo.setPrice(b, r.purchaseId, r.revision, newId(), segment, "FINAL", 0, "Free") }
            assertEquals(size, repo.dao.outbox(b).size)
            r = repo.setPrice(b, r.purchaseId, r.revision, newId(), segment, "FINAL", Long.MAX_VALUE, "Overflow test")
            rejected("AMOUNT_OVERFLOW") { repo.review(b, r.purchaseId, r.revision, newId()) }
            assertEquals(r.revision, repo.dao.purchase(b, r.purchaseId)!!.revision)
            r = repo.setPrice(b, r.purchaseId, r.revision, newId(), segment, "FINAL", 0, "Free confirmed", true)
            r = repo.review(b, r.purchaseId, r.revision, newId())
            assertEquals(0L, r.grandTotalRupiah)
            withContext(Dispatchers.IO) {
                // SQLite INTEGER affinity alone accepts REAL values; purchase guards must reject them.
                assertThrows(android.database.sqlite.SQLiteConstraintException::class.java) {
                    db.openHelper.writableDatabase.execSQL("INSERT INTO purchase_prices VALUES(?,?,?,NULL,'FINAL',1.5,'Fractional SQL',0)", arrayOf(b, newId(), segment))
                }
            }
            rejected("ACCESS_REQUIRED") { PurchaseAccessStore(db) { System.currentTimeMillis() + 7200000 }.require(b) }
            rejected("ACCESS_REQUIRED") { repo.access.cache(transport.capability.copy(role = "FIELD_WORKER")) }
            rejected("ACCESS_REQUIRED") { repo.access.require(b) }
        } finally { db.close(); context.deleteDatabase(name) }
    }
    @Test fun conflictAndReviewReceiptMismatchBlockDependentFinalization() = runBlocking<Unit> {
        for (mismatch in listOf(false, true)) {
            val name = "purchase-conflict-${newId()}.db"; val db = openPurchaseDatabase(context, name)
            try {
                val (repo, source, transport) = fixture(db)
                var r = priced(repo, source); r = repo.review(source.businessId, r.purchaseId, r.revision, newId())
                repo.finalizePurchase(source.businessId, r.purchaseId, r.revision, newId(), r.reviewDigest)
                if (mismatch) transport.mismatch = true else transport.error = 409
                assertEquals(PurchaseSyncResult.Examination, PurchaseSync(db, transport).flush())
                PurchaseSync(db, transport).flush()
                assertFalse(transport.sent.any { purchaseJson.decodeFromString<PurchaseOperation>(it).kind == "purchase.finalize" })
                assertEquals("CONFLICT", repo.dao.purchase(source.businessId, r.purchaseId)!!.syncState)
                assertEquals(1, repo.dao.conflicts(source.businessId, r.purchaseId).size)
                assertEquals(1, repo.history(source.businessId, r.purchaseId).size)
            } finally { db.close(); context.deleteDatabase(name) }
        }
    }
    @Test fun blockedLargeChainDoesNotStarveUnrelatedPurchase() = runBlocking<Unit> {
        val name = "purchase-fairness-${newId()}.db"; val db = openPurchaseDatabase(context, name)
        try {
            val (repo, source, transport) = fixture(db); val b = source.businessId
            var r = repo.createPurchase(b, source.id, newId())
            val entry = repo.dao.sourceEntries(b, source.id).first()
            repeat(201) { r = repo.createSegment(b, r.purchaseId, r.revision, newId(), entry.commodityId, entry.gradeId) }
            transport.error = 409
            assertEquals(PurchaseSyncResult.Examination, PurchaseSync(db, transport).flush())
            transport.error = null; transport.manifest = manifest(b)
            val otherSource = repo.sources.download(b, transport.manifest.sessionId, transport)
            val other = repo.createPurchase(b, otherSource.id, newId())
            PurchaseSync(db, transport).flush()
            assertEquals("SYNCED", repo.dao.purchase(b, other.purchaseId)!!.syncState)
            assertEquals("CONFLICT", repo.dao.purchase(b, r.purchaseId)!!.syncState)
            assertEquals(1, transport.accepted.size)
        } finally { db.close(); context.deleteDatabase(name) }
    }
}


package id.lame.app.purchase

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import id.lame.app.purchase.data.*
import id.lame.app.purchase.sync.SourceName
import id.lame.app.weighing.domain.newId
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Test

class PurchaseWorkspaceTest {
    @Test fun readModelPinsHistoryAndBlocksChangedSourcesWithoutChangingOriginal() = runBlocking {
        val context = ApplicationProvider.getApplicationContext<Context>()
        val name = "purchase-view-${newId()}.db"; val db = openPurchaseDatabase(context, name)
        try {
            val b = newId(); val repo = PurchaseRepository(db); val reader = PurchaseWorkspaceReader(db, repo)
            val original = manifest(b, 23)
            val source = original.copy(names = listOf(SourceName(original.entries[0].gradeId, "Grade semula")))
            val transport = FixtureTransport(db, capabilities(b), source)
            val row = repo.sources.download(b, source.sessionId, transport)
            var r = repo.createPurchase(b, row.id, newId())
            assertEquals("ASSIGNMENT_INCOMPLETE", reader.read(b, r.purchaseId).blocker)
            r = repo.createSegment(b, r.purchaseId, r.revision, newId(), source.entries[0].commodityId, source.entries[0].gradeId)
            val segment = r.entityId
            r = repo.assignPackages(b, r.purchaseId, r.revision, newId(), segment, source.entries.map { it.entryId })
            assertEquals("PRICE_INCOMPLETE", reader.read(b, r.purchaseId).blocker)
            r = repo.setPrice(b, r.purchaseId, r.revision, newId(), segment, "PROVISIONAL", 8000)
            assertEquals("PROVISIONAL_PRICE", reader.read(b, r.purchaseId).blocker)
            r = repo.setPrice(b, r.purchaseId, r.revision, newId(), segment, "FINAL", 8000, "Disepakati")
            assertNull(reader.read(b, r.purchaseId).blocker)
            r = repo.review(b, r.purchaseId, r.revision, newId())
            assertTrue(reader.read(b, r.purchaseId).reviewed)
            r = repo.finalizePurchase(b, r.purchaseId, r.revision, newId(), r.reviewDigest)
            val first = reader.read(b, r.purchaseId)
            val entries = source.entries.mapIndexed { index, e -> if (index == 0) e.copy(correctionId = newId(), gross = e.gross + 1000, tare = e.tare + 1000) else e }
            val corrected = PurchaseSource(b, source.sessionId, source.supplierId, source.revision + 1, true, entries.size, entries)
            transport.manifest = source.copy(revision = corrected.revision, entries = entries, sourceHash = corrected.hash, names = listOf(SourceName(entries[0].gradeId, "Grade baru")))
            repo.sources.download(b, source.sessionId, transport)
            val changed = reader.read(b, r.purchaseId)
            assertEquals("SOURCE_CHANGED", changed.blocker)
            assertEquals(1, changed.changes.size)
            assertEquals(first.versions, changed.versions)
            assertEquals(first.total, changed.total)
            assertEquals("Grade semula", changed.versionNames.getValue(row.id)[entries[0].gradeId])
            assertEquals("Grade baru", changed.headNames[entries[0].gradeId])
            r = repo.createAdjustment(b, r.purchaseId, r.revision, newId(), changed.head.id, "WEIGHING", "Tara dikoreksi, bersih tetap")
            val adjustment = r.entityId
            val proposed = reader.read(b, r.purchaseId)
            assertEquals(0L, proposed.delta)
            assertNull(proposed.blocker)
            r = repo.review(b, r.purchaseId, r.revision, newId(), adjustment)
            repo.applyAdjustment(b, r.purchaseId, r.revision, newId(), adjustment, r.reviewDigest)
            val applied = reader.read(b, r.purchaseId)
            assertEquals(2, applied.versions.size)
            assertEquals(first.versions.single(), applied.versions.first())
            assertEquals("Grade semula", applied.versionNames.getValue(row.id)[entries[0].gradeId])
            repo.dao.blockAccess(b)
            try { reader.read(b, r.purchaseId); fail("blocked access read") } catch (e: PurchaseFault) { assertEquals("ACCESS_REQUIRED", e.code) }
        } finally { db.close(); context.deleteDatabase(name) }
    }
}

package id.lame.app.purchase

import android.content.Context
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.purchase.data.*
import id.lame.app.purchase.sync.*
import id.lame.app.weighing.domain.newId
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import java.io.File

/** Normal device suite uses the same 23-package commands locally. The Go harness
 * selects stages, supplies disposable credentials over adb stdin, and force-stops
 * the app between stages. No production database, credential store or UI is used. */
@RunWith(AndroidJUnit4::class)
class PurchaseAcceptanceTest {
    @Test fun twentyThreePackages() = runBlocking<Unit> {
        val context = ApplicationProvider.getApplicationContext<Context>()
        val stage = InstrumentationRegistry.getArguments().getString("purchaseStage")
        val fixtureFile = File(context.filesDir, "purchase-acceptance-input.json")
        val input = if (stage == null) null else purchaseJson.parseToJsonElement(fixtureFile.readText()).jsonObject
        val name = input?.getValue("database")?.jsonPrimitive?.content ?: "purchase-acceptance-${newId()}.db"
        val db = openPurchaseDatabase(context, name)
        try {
            val repo = PurchaseRepository(db)
            val b = input?.getValue("business")?.jsonPrimitive?.content ?: newId()
            val localManifest = manifest(b, 23)
            val session = input?.getValue("session")?.jsonPrimitive?.content ?: localManifest.sessionId
            val transport: PurchaseTransport = if (input == null) FixtureTransport(db, capabilities(b), localManifest)
                else HttpPurchaseTransport(purchaseApi(input.getValue("url").jsonPrimitive.content)) { "Bearer " + input.getValue("token").jsonPrimitive.content }
            if (stage == "import") {
                assertEquals(23, repo.sources.download(b, session, transport).entryCount)
                assertTrue(repo.dao.outbox(b).isEmpty())
                return@runBlocking
            }
            if (stage == null || stage == "prepare") {
                val source = if (stage == null) repo.sources.download(b, session, transport)
                    else (repo.sources.available(b, session) as SourceAvailability.Complete).source
                assertEquals(23, source.entryCount)
                assertNull(db.weighingDao().workspace())
                // The real harness removes adb forwarding after import. These commands
                // execute with no API connection and no enqueue callback.
                var r = repo.createPurchase(b, source.id, newId())
                val entries = repo.dao.sourceEntries(b, source.id)
                for ((members, rate) in listOf(entries.take(22) to 8000L, entries.takeLast(1) to 500L)) {
                    r = repo.createSegment(b, r.purchaseId, r.revision, newId(), members[0].commodityId, members[0].gradeId, "Grade <A> & Lame")
                    val segment = r.entityId
                    r = repo.assignPackages(b, r.purchaseId, r.revision, newId(), segment, members.map { it.entryId })
                    r = repo.setPrice(b, r.purchaseId, r.revision, newId(), segment, "PROVISIONAL", rate)
                    r = repo.setPrice(b, r.purchaseId, r.revision, newId(), segment, "FINAL", rate, "Agreed <price> & weight")
                }
                r = repo.review(b, r.purchaseId, r.revision, newId())
                assertEquals(8659700L, r.grandTotalRupiah)
                r = repo.finalizePurchase(b, r.purchaseId, r.revision, newId(), r.reviewDigest)
                assertEquals("PENDING", repo.dao.purchase(b, r.purchaseId)!!.syncState)
                assertTrue(repo.dao.outbox(b).all { it.state == "PENDING" })
            }
            if (stage == "adjust") {
                var p = repo.dao.forSession(b, session)!!
                val segment = repo.dao.assignments(b, p.id).groupBy { it.segmentId }.entries.single { it.value.size == 22 }.key
                for ((rate, delta) in listOf(9000L to 1082400L, 8000L to -1082400L, 8000L to 0L)) {
                    var r = repo.createAdjustment(b, p.id, p.revision, newId(), p.sourceId, "PRICE", "Acceptance correction")
                    val adjustment = r.entityId
                    r = repo.setPrice(b, p.id, r.revision, newId(), segment, "FINAL", rate, "Agreed correction", adjustment = adjustment)
                    r = repo.review(b, p.id, r.revision, newId(), adjustment)
                    r = repo.applyAdjustment(b, p.id, r.revision, newId(), adjustment, r.reviewDigest)
                    assertEquals(delta, r.deltaRupiah)
                    p = repo.dao.purchase(b, p.id)!!
                }
            }
            if (stage == null || stage == "sync" || stage == "adjust") {
                val result = PurchaseSync(db, transport).flush()
                val p = repo.dao.forSession(b, session)!!
                assertEquals(repo.dao.conflicts(b, p.id).toString(), PurchaseSyncResult.Complete, result)
                assertEquals("SYNCED", repo.dao.purchase(b, p.id)!!.syncState)
                assertEquals(8659700L, repo.history(b, p.id).first().total)
                assertEquals(8659700L, repo.history(b, p.id).last().total)
                assertTrue(repo.dao.outbox(b).all { it.state == "ACKNOWLEDGED" && repo.dao.receipt(b, it.operationId) != null })
                assertEquals(PurchaseSyncResult.Complete, PurchaseSync(db, transport).flush())
            }
            val p = repo.dao.forSession(b, session)!!
            val report = buildJsonObject {
                put("purchase", p.id); put("revision", p.revision); put("state", p.syncState)
                put("operations", buildJsonArray { repo.dao.outbox(b).forEach { op -> add(buildJsonObject {
                    put("id", op.operationId); put("hash", op.requestHash)
                }) } })
            }
            if (stage != null) File(context.filesDir, "purchase-acceptance-result.json").writeText(report.toString())
        } finally {
            db.close()
            if (stage == null) context.deleteDatabase(name)
        }
    }
}

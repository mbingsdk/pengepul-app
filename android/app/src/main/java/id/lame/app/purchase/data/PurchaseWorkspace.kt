package id.lame.app.purchase.data

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.purchase.*
import id.lame.app.purchase.sync.*
import kotlinx.serialization.json.*

data class PurchaseLineView(val segment: SegmentRow, val price: PriceRow?, val entries: List<PurchaseEntry>,
    val grams: Long, val amount: Long?, val history: List<PriceRow>)
data class SourceChange(val sequence: Long, val before: PurchaseEntry?, val after: PurchaseEntry?)
data class PurchaseWorkspace(val purchase: PurchaseRow, val source: SourceRow, val entries: List<PurchaseEntry>,
    val names: Map<String, String>, val net: Long, val lines: List<PurchaseLineView>, val unassigned: Int,
    val total: Long?, val blocker: String?, val adjustment: AdjustmentRow?, val versions: List<VersionRow>,
    val adjustmentHistory: Map<String, AdjustmentRow>, val delta: Long?, val head: SourceRow,
    val changes: List<SourceChange>, val conflicts: List<String>, val writable: Boolean,
    val versionNames: Map<String, Map<String, String>>, val headNames: Map<String, String>) {
    fun name(id: String) = names[id] ?: "Nama belum tersedia"
    val supplier get() = name(source.supplierId)
    val context get() = adjustment?.id.orEmpty()
    val reviewed get() = (adjustment?.state ?: purchase.state) == "REVIEW"
    val finalized get() = purchase.state == "FINALIZED" && adjustment == null
}

/** One consistent Room snapshot. UI never calculates money or treats partial sources as zero. */
class PurchaseWorkspaceReader(private val database: AppDatabase, private val repository: PurchaseRepository) {
    private val dao = database.purchaseDao()
    suspend fun read(business: String, id: String): PurchaseWorkspace = database.withTransaction {
        val actor = repository.access.require(business)
        val p = dao.purchase(business, id) ?: throw PurchaseFault("NOT_FOUND")
        val adjustment = dao.pendingAdjustment(business, id)
        val row = dao.source(business, adjustment?.sourceId ?: p.sourceId) ?: throw PurchaseFault("INCOMPLETE_SOURCE")
        val source = repository.sources.domain(row)
        val entries = source.entries()
        val versions = dao.history(business, id)
        val latest = versions.lastOrNull()
        val context = adjustment?.id ?: id
        var selections = dao.selections(business, context)
        var assignments = dao.assignments(business, context)
        if (p.state == "FINALIZED" && adjustment == null && latest != null) {
            val tuples = purchaseJson.parseToJsonElement(latest.canonical).jsonObject.getValue("segments").jsonArray
            selections = tuples.map { val a = it.jsonArray; SelectionRow(business, id, id, a[0].jsonPrimitive.content, a[3].jsonPrimitive.content) }
            assignments = tuples.flatMap { val a = it.jsonArray; a[6].jsonArray.map { e -> AssignmentRow(business, id, e.jsonPrimitive.content, row.id, a[0].jsonPrimitive.content) } }
        }
        var blocker: String? = null
        val entryById = entries.associateBy { it.entryId }
        val assignmentsBySegment = assignments.groupBy { it.segmentId }
        val lines = selections.map { selection ->
            val s = dao.segment(business, selection.segmentId) ?: throw PurchaseFault("INVALID_SOURCE")
            val price = selection.priceId?.let { dao.price(business, it) }
            val selected = assignmentsBySegment[s.id].orEmpty().mapNotNull { entryById[it.entryId] }
                .filter { it.status == "ACTIVE" }.sortedBy { it.sequence }
            val amount = try { price?.rupiahPerKg?.let { PurchaseMoney.line(selected.map { e -> e.net }, it).rupiah } }
                catch (e: PurchaseFault) { blocker = e.code; null }
            val all = dao.priceHistory(business, s.id)
            // UUID ordering is not chronology. Follow immutable predecessor links newest-first.
            val ordered = mutableListOf<PriceRow>()
            var cursor = price
            while (cursor != null && ordered.none { it.id == cursor?.id }) {
                ordered.add(cursor); val predecessor = cursor.predecessorId; cursor = all.find { it.id == predecessor }
            }
            PurchaseLineView(s, price, selected, PurchaseMoney.sum(selected.map { it.net }), amount, ordered)
        }.sortedWith(compareBy({ it.segment.commodityId }, { it.segment.gradeId }, { it.segment.label }, { it.segment.id }))
        val active = entries.filter { it.status == "ACTIVE" }
        val assignedIds = assignments.map { it.entryId }.toSet()
        val unassigned = active.count { it.entryId !in assignedIds }
        val head = dao.sourceHead(business, p.sessionId)?.let { dao.source(business, it.sourceId) } ?: throw PurchaseFault("INCOMPLETE_SOURCE")
        val changed = head.id != row.id
        val relevant = lines.filter { it.entries.isNotEmpty() }
        if (unassigned > 0) blocker = "ASSIGNMENT_INCOMPLETE"
        else if (relevant.any { it.price?.rupiahPerKg == null }) blocker = "PRICE_INCOMPLETE"
        else if (relevant.any { it.price?.status != "FINAL" }) blocker = "PROVISIONAL_PRICE"
        var total: Long? = null
        if (unassigned == 0 && relevant.all { it.amount != null }) {
            try { total = PurchaseMoney.sum(relevant.map { it.amount!! }) } catch (e: PurchaseFault) { blocker = e.code }
        }
        val reviewed = (adjustment?.state ?: p.state) == "REVIEW"
        if (reviewed && blocker == null) {
            val review = PurchaseReview(business, id, p.revision, source, if (adjustment == null) "BASE_FINAL" else "ADJUSTMENT",
                adjustment?.id, adjustment?.baseVersionId, relevant.map { l ->
                    val price = l.price!!
                    PurchaseSegment(l.segment.id, l.segment.commodityId, l.segment.gradeId,
                        PurchasePrice(price.id, price.status, price.rupiahPerKg, price.reason, price.zeroConfirmed), l.entries.map { it.entryId })
                })
            if (review.digest != (adjustment?.reviewDigest ?: p.reviewDigest)) blocker = "REVIEW_CHANGED"
        }
        if (changed) blocker = "SOURCE_CHANGED"
        if (p.syncState in setOf("CONFLICT", "ACCESS_REQUIRED")) blocker = "RECONCILIATION_REQUIRED"
        if (p.deviceId != actor.deviceId) blocker = "DEVICE_NOT_OWNER"
        val newer = if (changed) repository.sources.domain(head).entries().associateBy { it.entryId } else emptyMap()
        val old = entries.associateBy { it.entryId }
        val changes = if (changed) (old.keys + newer.keys).mapNotNull { key ->
            if (old[key] == newer[key]) null else SourceChange((newer[key] ?: old.getValue(key)).sequence, old[key], newer[key])
        }.sortedBy { it.sequence } else emptyList()
        PurchaseWorkspace(p, row, entries, purchaseJson.decodeFromString<List<SourceName>>(row.names).associate { it.id to it.name },
            source.net, lines, unassigned, total, blocker, adjustment, versions,
            versions.mapNotNull { it.adjustmentId?.let { a -> dao.adjustment(business, a) } }.associateBy { it.id },
            if (adjustment != null && total != null && latest != null) PurchaseMoney.delta(latest.total, total) else null,
            head, changes, dao.conflicts(business, id).map { it.code }, p.deviceId == actor.deviceId && p.syncState !in setOf("CONFLICT", "ACCESS_REQUIRED"),
            versions.map { it.sourceId }.distinct().associateWith { sourceId ->
                val historical = dao.source(business, sourceId) ?: throw PurchaseFault("INCOMPLETE_SOURCE")
                purchaseJson.decodeFromString<List<SourceName>>(historical.names).associate { it.id to it.name }
            }, purchaseJson.decodeFromString<List<SourceName>>(head.names).associate { it.id to it.name })
    }
}

package id.lame.app.purchase.data

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.purchase.*
import id.lame.app.purchase.sync.*
import id.lame.app.weighing.domain.now
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.*
import kotlinx.coroutines.flow.map
import java.util.UUID

/** No network IO in commands. Caller retains the operation UUID until its Save intent completes. */
class PurchaseRepository(private val database: AppDatabase, private val enqueue: () -> Unit = {},
    val access: PurchaseAccessStore = PurchaseAccessStore(database)) {
    val dao = database.purchaseDao()
    val sources = PurchaseSources(database, access)
    private fun identity(operation: String, purpose: String) = UUID.nameUUIDFromBytes("purchase:$operation:$purpose".toByteArray()).toString()
    private fun input() = PurchasePayload(sourceVersionId = "", expectedSourceRevision = 0)
    suspend fun createPurchase(business: String, sourceId: String, operation: String): PurchaseReceipt =
        execute(business, identity(operation, "purchase"), 0, operation, "purchase.create", input().copy(sourceVersionId = sourceId))
    suspend fun createSegment(business: String, purchase: String, revision: Long, operation: String,
        commodity: String, grade: String, label: String = "", adjustment: String = "") =
        execute(business, purchase, revision, operation, kind("segment.create", adjustment), input().copy(
            segmentId = identity(operation, "segment"), commodityId = commodity, gradeId = grade, label = label, adjustmentId = adjustment))
    suspend fun assignPackages(business: String, purchase: String, revision: Long, operation: String,
        segment: String, entries: List<String>, adjustment: String = "") =
        execute(business, purchase, revision, operation, kind("entries.assign", adjustment), input().copy(
            segmentId = segment, entryIds = entries.sorted(), adjustmentId = adjustment))
    suspend fun setPrice(business: String, purchase: String, revision: Long, operation: String, segment: String,
        status: String, rupiahPerKg: Long?, reason: String = "", zeroConfirmed: Boolean = false, adjustment: String = "") =
        execute(business, purchase, revision, operation, kind("price.set", adjustment), input().copy(
            segmentId = segment, priceVersionId = identity(operation, "price"), status = status,
            unitPriceRupiahPerKg = rupiahPerKg?.let(::JsonPrimitive) ?: JsonNull, reason = reason,
            zeroPriceConfirmed = zeroConfirmed, adjustmentId = adjustment))
    suspend fun review(business: String, purchase: String, revision: Long, operation: String, adjustment: String = "") =
        execute(business, purchase, revision, operation, kind("review", adjustment), input().copy(adjustmentId = adjustment))
    suspend fun finalizePurchase(business: String, purchase: String, revision: Long, operation: String, digest: String) =
        execute(business, purchase, revision, operation, "purchase.finalize", input().copy(reviewDigest = digest,
            roundingPolicyVersion = PurchaseMoney.POLICY, commercialVersionId = identity(operation, "version")))
    suspend fun cancel(business: String, purchase: String, revision: Long, operation: String, reason: String) =
        execute(business, purchase, revision, operation, "purchase.cancel", input().copy(reason = reason))
    suspend fun reopen(business: String, purchase: String, revision: Long, operation: String, reason: String) =
        execute(business, purchase, revision, operation, "purchase.reopen", input().copy(reason = reason))
    suspend fun refreshSource(business: String, purchase: String, revision: Long, operation: String, source: String, acknowledgeDiff: Boolean) =
        execute(business, purchase, revision, operation, "purchase.source.refresh", input().copy(sourceVersionId = source, diffAcknowledged = acknowledgeDiff))
    suspend fun createAdjustment(business: String, purchase: String, revision: Long, operation: String, source: String, type: String, reason: String) =
        execute(business, purchase, revision, operation, "purchase.adjustment.create", input().copy(sourceVersionId = source,
            adjustmentId = identity(operation, "adjustment"), adjustmentKind = type, reason = reason))
    suspend fun applyAdjustment(business: String, purchase: String, revision: Long, operation: String, adjustment: String, digest: String) =
        execute(business, purchase, revision, operation, "purchase.adjustment.apply", input().copy(adjustmentId = adjustment,
            reviewDigest = digest, roundingPolicyVersion = PurchaseMoney.POLICY, commercialVersionId = identity(operation, "version")))
    suspend fun cancelAdjustment(business: String, purchase: String, revision: Long, operation: String, adjustment: String, reason: String) =
        execute(business, purchase, revision, operation, "purchase.adjustment.cancel", input().copy(adjustmentId = adjustment, reason = reason))
    fun summaries(business: String) = dao.summaries(business).map { rows ->
        access.require(business)
        rows
    }
    suspend fun history(business: String, purchase: String): List<VersionRow> { access.require(business); return dao.history(business, purchase) }
    private fun kind(action: String, adjustment: String) = "purchase." + (if (adjustment.isEmpty()) "" else "adjustment.") + action
    private fun requireState(condition: Boolean, code: String = "INVALID_STATE") { if (!condition) throw PurchaseFault(code) }
    private fun reason(value: String) = requireState(value.isNotBlank() && value.length <= 500)

    private suspend fun execute(business: String, purchaseId: String, expected: Long, operationId: String,
        command: String, requested: PurchasePayload): PurchaseReceipt {
        val result = database.withTransaction {
            val actor = access.require(business, command)
            requireState(UUID.fromString(operationId).toString() == operationId, "INVALID_SOURCE")
            val intent = sha256(buildJsonObject {
                put("purchase", purchaseId); put("revision", expected); put("kind", command)
                put("payload", purchaseJson.encodeToJsonElement(requested))
            }.toString())
            val prior = dao.operation(business, operationId)
            if (prior != null) {
                requireState(prior.intentHash == intent, "OPERATION_REUSED")
                return@withTransaction purchaseJson.decodeFromString<PurchaseReceipt>(prior.expectedReceipt)
            }
            var purchase = dao.purchase(business, purchaseId)
            val creating = command == "purchase.create"
            requireState(if (creating) purchase == null && expected == 0L else purchase != null && purchase.revision == expected, "STALE_REVISION")
            if (purchase != null) {
                requireState(purchase.deviceId == actor.deviceId, "DEVICE_NOT_OWNER")
                requireState(purchase.syncState !in setOf("CONFLICT", "ACCESS_REQUIRED"), "RECONCILIATION_REQUIRED")
            }
            val adjustmentCommand = command.startsWith("purchase.adjustment.")
            var adjustment = if (adjustmentCommand && command != "purchase.adjustment.create") dao.adjustment(business, requested.adjustmentId) else null
            if (adjustmentCommand && command != "purchase.adjustment.create") requireState(adjustment != null && adjustment.purchaseId == purchaseId && adjustment.state in setOf("DRAFT", "REVIEW"))
            val sourceId = requested.sourceVersionId.ifEmpty { adjustment?.sourceId ?: purchase?.sourceId ?: "" }
            val row = dao.source(business, sourceId) ?: throw PurchaseFault("INCOMPLETE_SOURCE")
            val source = sources.domain(row)
            val head = dao.sourceHead(business, source.sessionId) ?: throw PurchaseFault("INCOMPLETE_SOURCE")
            val abandoning = command in setOf("purchase.cancel", "purchase.reopen", "purchase.adjustment.cancel")
            requireState(abandoning || head.sourceId == row.id, "SOURCE_CHANGED")
            if (purchase != null) requireState(purchase.sessionId == source.sessionId, "INVALID_SOURCE")
            var payload = requested.copy(sourceVersionId = row.id, expectedSourceRevision = head.revision)
            val importing = creating || command in setOf("purchase.source.refresh", "purchase.adjustment.create")
            if (importing) payload = payload.copy(sourceHash = row.hash, sourceHashVersion = "weighing-source-v1", dependsOnWeighingOperationId = row.dependencyId)
            val next = if (creating) 1 else PurchaseMoney.nextRevision(expected)
            var entity = if (adjustmentCommand) requested.adjustmentId else purchaseId
            var total: Long? = null; var digest = ""; var versionId = ""; var delta: Long? = null
            if (creating) {
                requireState(source.net > 0, "INVALID_SOURCE")
                requireState(dao.forSession(business, row.sessionId) == null, "PURCHASE_ALREADY_EXISTS")
                payload = payload.copy(weighingSessionId = row.sessionId)
                purchase = PurchaseRow(business, purchaseId, row.sessionId, actor.deviceId, row.id)
                dao.insertPurchase(purchase)
            } else {
                var p = purchase!!
                val context = if (adjustmentCommand) requested.adjustmentId else purchaseId
                when (command) {
                    "purchase.segment.create", "purchase.entries.assign", "purchase.price.set",
                    "purchase.adjustment.segment.create", "purchase.adjustment.entries.assign", "purchase.adjustment.price.set" -> {
                        requireState(if (adjustmentCommand) p.state == "FINALIZED" else p.state in setOf("DRAFT", "REVIEW"))
                        if (command.endsWith("segment.create")) {
                            requireState(payload.label.length <= 160)
                            UUID.fromString(payload.commodityId); UUID.fromString(payload.gradeId)
                            dao.insertSegment(SegmentRow(business, purchaseId, payload.segmentId, payload.commodityId, payload.gradeId, payload.label))
                            dao.saveSelection(SelectionRow(business, purchaseId, context, payload.segmentId, null))
                        } else {
                            val segment = dao.segment(business, payload.segmentId) ?: throw PurchaseFault("INVALID_SOURCE")
                            requireState(segment.purchaseId == purchaseId, "INVALID_SOURCE")
                            val selection = dao.selections(business, context).singleOrNull { it.segmentId == payload.segmentId } ?: throw PurchaseFault("INVALID_SOURCE")
                            if (command.endsWith("entries.assign")) {
                                requireState(payload.entryIds.size in 1..100 && payload.entryIds.distinct().size == payload.entryIds.size, "ASSIGNMENT_INCOMPLETE")
                                val entries = source.entries().associateBy { it.entryId }
                                payload.entryIds.forEach { id ->
                                    val e = entries[id] ?: throw PurchaseFault("ASSIGNMENT_INCOMPLETE")
                                    requireState(e.status == "ACTIVE" && e.commodityId == segment.commodityId && e.gradeId == segment.gradeId, "ASSIGNMENT_INCOMPLETE")
                                    dao.saveAssignment(AssignmentRow(business, context, id, row.id, segment.id))
                                }
                            } else {
                                val amount = if (payload.unitPriceRupiahPerKg == JsonNull) null else PurchaseMoney.parse(payload.unitPriceRupiahPerKg.toString())
                                PurchasePrice(payload.priceVersionId, payload.status, amount, payload.reason, payload.zeroPriceConfirmed)
                                if (selection.priceId != null) reason(payload.reason)
                                payload = payload.copy(predecessorPriceVersionId = selection.priceId)
                                dao.insertPrice(PriceRow(business, payload.priceVersionId, segment.id, selection.priceId, payload.status, amount, payload.reason, payload.zeroPriceConfirmed))
                                dao.saveSelection(selection.copy(priceId = payload.priceVersionId))
                            }
                        }
                        entity = payload.segmentId
                        if (adjustment != null) {
                            adjustment = adjustment.copy(state = "DRAFT", reviewDigest = null, reviewRevision = null, reviewTotal = null)
                            dao.updateAdjustment(adjustment)
                        } else p = p.copy(state = "DRAFT", reviewDigest = null, reviewRevision = null, reviewTotal = null)
                    }
                    "purchase.source.refresh" -> {
                        requireState(p.state in setOf("DRAFT", "REVIEW") && payload.diffAcknowledged && p.sourceId != row.id)
                        requireState(row.revision > dao.source(business, p.sourceId)!!.revision, "SOURCE_CHANGED")
                        dao.clearAssignments(business, purchaseId)
                        p = p.copy(sourceId = row.id, state = "DRAFT", reviewDigest = null, reviewRevision = null, reviewTotal = null)
                    }
                    "purchase.review", "purchase.adjustment.review" -> {
                        requireState(if (adjustment != null) adjustment.state == "DRAFT" else p.state == "DRAFT")
                        val review = calculate(p, row, context, next, adjustment)
                        total = review.total; digest = review.digest
                        if (adjustment != null) {
                            payload = payload.copy(baseCommercialVersionId = adjustment.baseVersionId)
                            adjustment = adjustment.copy(state = "REVIEW", reviewDigest = digest, reviewRevision = next, reviewTotal = total)
                            dao.updateAdjustment(adjustment)
                        } else p = p.copy(state = "REVIEW", reviewDigest = digest, reviewRevision = next, reviewTotal = total)
                    }
                    "purchase.finalize", "purchase.adjustment.apply" -> {
                        requireState(if (adjustment != null) adjustment.state == "REVIEW" else p.state == "REVIEW")
                        val reviewedRevision = adjustment?.reviewRevision ?: p.reviewRevision ?: throw PurchaseFault("REVIEW_CHANGED")
                        val review = calculate(p, row, context, reviewedRevision, adjustment)
                        review.requireFinalization(expected, head.revision, payload.reviewDigest)
                        requireState(review.digest == (adjustment?.reviewDigest ?: p.reviewDigest), "REVIEW_CHANGED")
                        val previous = p.latestVersionId?.let { dao.version(business, it) }
                        if (adjustment != null) {
                            requireState(previous?.id == adjustment.baseVersionId, "STALE_REVISION")
                            payload = payload.copy(baseCommercialVersionId = adjustment.baseVersionId)
                            delta = PurchaseMoney.delta(previous!!.total, review.total)
                        }
                        versionId = payload.commercialVersionId; total = review.total
                        dao.insertVersion(VersionRow(business, purchaseId, versionId, row.id, next, previous?.id,
                            adjustment?.id, review.canonical, review.digest, review.total, delta ?: 0, operationId))
                        if (adjustment != null) { adjustment = adjustment.copy(state = "APPLIED"); dao.updateAdjustment(adjustment) }
                        p = p.copy(state = "FINALIZED", sourceId = row.id, latestVersionId = versionId)
                    }
                    "purchase.cancel", "purchase.reopen" -> {
                        reason(payload.reason)
                        requireState(p.latestVersionId == null && if (command == "purchase.cancel") p.state in setOf("DRAFT", "REVIEW") else p.state == "CANCELED")
                        p = p.copy(state = if (command == "purchase.cancel") "CANCELED" else "DRAFT", reviewDigest = null, reviewRevision = null, reviewTotal = null)
                    }
                    "purchase.adjustment.create" -> {
                        reason(payload.reason)
                        requireState(p.state == "FINALIZED" && dao.pendingAdjustment(business, purchaseId) == null && payload.adjustmentKind in setOf("PRICE", "WEIGHING"))
                        if (payload.adjustmentKind == "PRICE") requireState(p.sourceId == row.id, "SOURCE_CHANGED")
                        val previous = dao.version(business, p.latestVersionId!!)!!
                        payload = payload.copy(baseCommercialVersionId = previous.id)
                        adjustment = AdjustmentRow(business, purchaseId, payload.adjustmentId, row.id, previous.id, payload.adjustmentKind, payload.reason)
                        dao.insertAdjustment(adjustment)
                        val active = source.entries().filter { it.status == "ACTIVE" }.associateBy { it.entryId }
                        val lines = purchaseJson.parseToJsonElement(previous.canonical).jsonObject.getValue("segments").jsonArray
                        lines.forEach { line ->
                            val values = line.jsonArray; val segment = values[0].jsonPrimitive.content
                            dao.saveSelection(SelectionRow(business, purchaseId, context, segment, values[3].jsonPrimitive.content))
                            values[6].jsonArray.forEach { selected ->
                                val e = active[selected.jsonPrimitive.content]
                                if (e != null && e.commodityId == values[1].jsonPrimitive.content && e.gradeId == values[2].jsonPrimitive.content)
                                    dao.saveAssignment(AssignmentRow(business, context, e.entryId, row.id, segment))
                            }
                        }
                    }
                    "purchase.adjustment.cancel" -> {
                        reason(payload.reason)
                        dao.updateAdjustment(adjustment!!.copy(state = "CANCELED", reviewDigest = null, reviewRevision = null, reviewTotal = null))
                    }
                    else -> throw PurchaseFault("INVALID_STATE")
                }
                purchase = p.copy(revision = next, syncState = "PENDING")
                dao.updatePurchase(purchase)
            }
            val receiptSource = if (adjustmentCommand && command != "purchase.adjustment.cancel") row.revision else dao.source(business, purchase!!.sourceId)!!.revision
            val receipt = PurchaseReceipt(operationId, purchaseId, entity, next, purchase!!.state,
                sourceRevision = receiptSource, commercialVersionId = versionId, reviewDigest = digest,
                subtotalRupiah = total, grandTotalRupiah = total, deltaRupiah = delta)
            val occurred = now().replace(Regex("\\.(\\d*?[1-9])0+Z$"), ".$1Z").replace(".000Z", "Z")
            val operation = PurchaseOperation(operationId, business, actor.deviceId, purchaseId, expected, command, occurred, payload)
            val wire = operation.wire()
            requireState(wire.toByteArray().size <= 32 * 1024, "INVALID_SOURCE")
            dao.insertOperation(PurchaseOutbox(businessId = business, purchaseId = purchaseId, operationId = operationId,
                revision = next, payload = wire, requestHash = sha256(wire), intentHash = intent,
                expectedReceipt = purchaseJson.encodeToString(receipt), dependencyId = payload.dependsOnWeighingOperationId))
            receipt
        }
        enqueue()
        return result
    }
    private suspend fun calculate(p: PurchaseRow, row: SourceRow, context: String, revision: Long, adjustment: AdjustmentRow?): PurchaseReview {
        val assignments = dao.assignments(p.businessId, context).groupBy { it.segmentId }
        val segments = dao.selections(p.businessId, context).filter { !assignments[it.segmentId].isNullOrEmpty() }.map { selection ->
            val segment = dao.segment(p.businessId, selection.segmentId)!!
            val price = selection.priceId?.let { dao.price(p.businessId, it) } ?: throw PurchaseFault("PRICE_INCOMPLETE")
            PurchaseSegment(segment.id, segment.commodityId, segment.gradeId,
                PurchasePrice(price.id, price.status, price.rupiahPerKg, price.reason, price.zeroConfirmed), assignments.getValue(segment.id).map { it.entryId })
        }
        return PurchaseReview(p.businessId, p.id, revision, sources.domain(row), if (adjustment == null) "BASE_FINAL" else "ADJUSTMENT", adjustment?.id, adjustment?.baseVersionId, segments)
    }
}

data class PurchaseSummary(@androidx.room.Embedded val purchase: PurchaseRow, val sourceChanged: Boolean)

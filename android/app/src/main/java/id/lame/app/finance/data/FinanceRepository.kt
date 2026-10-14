package id.lame.app.finance.data

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.finance.*
import id.lame.app.finance.sync.FinanceTransport
import kotlinx.serialization.encodeToString
import retrofit2.HttpException

class FinanceRepository(private val database: AppDatabase, private val enqueue: () -> Unit = {}) {
    val dao = database.financeDao()
    val access = FinanceAccessStore(database)
    suspend fun blockAccess(b: String) = dao.block(b)
    suspend fun businesses(): List<String> = dao.contexts().map { it.businessId }
    suspend fun workspace(b: String, supplier: String? = null): FinanceWorkspace = database.withTransaction {
        val a = access.require(b)
        val scopes = financeJson.decodeFromString<List<String>>(a.scopes).toSet()
        val read = "finance.read" in scopes && a.cutover == "ACTIVE"
        val issues = dao.issues(b)
        val operations = dao.outbox(b).mapNotNull { q ->
            val intent = dao.operation(b, q.operationId) ?: return@mapNotNull null
            if (!read && (intent.actorId != a.userId || intent.deviceId != a.deviceId || financeScope(intent.kind) !in scopes)) return@mapNotNull null
            FinanceOperationStatus(intent, q, dao.receipt(b, intent.operationId)?.let { financeJson.decodeFromString<FinanceReceipt>(it.payload) }, issues.filter { it.operationId == intent.operationId })
        }
        val suppliers = dao.suppliers(b)
        val detail = suppliers.find { it.id == supplier }?.let { s ->
            val history = if (read) dao.history(b, s.id).map { financeJson.decodeFromString<FinanceEffect>(it.payload) }.sortedByDescending { financeTime(it.postedAt) } else emptyList()
            FinanceSupplierDetail(s, if (read) dao.position(b, s.id) else null, history,
                history.filter { it.kind in setOf("OPENING", "ADVANCE") }.mapNotNull { dao.advance(b, it.kind, it.sourceId) })
        }
        FinanceWorkspace(a, scopes, suppliers, if (read) dao.positions(b) else emptyList(), operations, dao.draft(b), detail)
    }
    suspend fun refreshSuppliers(b: String, transport: FinanceTransport) {
        verify(b, transport); access.require(b)
        val rows = transport.suppliers(b)
        database.withTransaction {
            access.require(b)
            for (row in rows) {
                if (row.businessId != b || financeId(row.id) != row.id) throw FinanceFault("TENANT_MISMATCH")
                dao.saveSupplier(row)
            }
        }
    }
    suspend fun beginDraft(b: String, supplier: String, kind: String): FinanceDraft = database.withTransaction {
        access.require(b, financeScope(kind), true)
        if (dao.suppliers(b).none { it.id == supplier }) throw FinanceFault("SOURCE_REQUIRED")
        dao.draft(b)?.let { return@withTransaction it }
        FinanceDraft(b, java.util.UUID.randomUUID().toString(), java.util.UUID.randomUUID().toString(), supplier, kind).also { dao.saveDraft(it) }
    }
    suspend fun editDraft(value: FinanceDraft) = database.withTransaction {
        access.require(value.businessId, financeScope(value.kind), true)
        val old = dao.draft(value.businessId) ?: throw FinanceFault("DRAFT_CHANGED")
        if (old.operationId != value.operationId || old.sourceId != value.sourceId || old.supplierId != value.supplierId || old.kind != value.kind || old.stage == "SAVED") throw FinanceFault("DRAFT_CHANGED")
        dao.saveDraft(value.copy(stage = "EDIT", creditConfirmed = false))
    }
    private suspend fun validateDraft(d: FinanceDraft) {
        access.require(d.businessId, financeScope(d.kind), true)
        val amount = financeAmount(d.amount)
        if (d.reason.isBlank() || d.reason.toByteArray(Charsets.UTF_8).size > 500 || '\u0000' in d.reason) throw FinanceFault("INVALID_REASON")
        val position = dao.position(d.businessId, d.supplierId)
        if (position != null) FinancePosition.apply(FinancePosition(position.payable, position.advance, position.net), d.kind, amount)
        if (d.kind == "ADVANCE_APPLICATION") {
            access.require(d.businessId, "finance.read", true)
            val source = dao.historySource(d.businessId, d.advanceKind, d.advanceSource)
            val remainder = dao.advance(d.businessId, d.advanceKind, d.advanceSource)
            if (source?.supplierId != d.supplierId || remainder == null || position == null) throw FinanceFault("SOURCE_REQUIRED")
            if (amount > remainder.remaining) throw FinanceFault("INSUFFICIENT_ADVANCE_OR_PAYABLE")
        }
    }
    suspend fun reviewDraft(b: String, id: String) = database.withTransaction {
        val d = dao.draft(b)?.takeIf { it.operationId == id && it.stage != "SAVED" } ?: throw FinanceFault("DRAFT_CHANGED")
        validateDraft(d); dao.saveDraft(d.copy(stage = "REVIEW", creditConfirmed = false))
    }
    suspend fun confirmDraft(reviewed: FinanceDraft, creditConfirmed: Boolean): FinanceIntent = database.withTransaction {
        val b = reviewed.businessId; val id = reviewed.operationId
        val d = dao.draft(b)?.takeIf { it.operationId == id } ?: throw FinanceFault("DRAFT_CHANGED")
        access.require(b, financeScope(d.kind), true)
        if (reviewed.stage != "REVIEW" || d.copy(stage = "REVIEW", creditConfirmed = false) != reviewed.copy(creditConfirmed = false)) throw FinanceFault("DRAFT_CHANGED")
        dao.operation(b, id)?.let { return@withTransaction it }
        if (d.stage != "REVIEW") throw FinanceFault("REVIEW_REQUIRED")
        validateDraft(d)
        val read = "finance.read" in financeJson.decodeFromString<List<String>>(access.require(b).scopes)
        val pending = dao.outbox(b).any { it.state != "ACKNOWLEDGED" && dao.operation(b, it.operationId)?.supplierId == d.supplierId }
        if (paymentNeedsCreditConfirmation(d, if (read) dao.position(b, d.supplierId) else null, pending) && !creditConfirmed) throw FinanceFault("CREDIT_CONFIRMATION_REQUIRED")
        val result = queue(b, d.operationId, d.sourceId, d.supplierId, d.kind, financeAmount(d.amount), d.reason, d.advanceKind, d.advanceSource)
        dao.saveDraft(d.copy(stage = "SAVED", creditConfirmed = creditConfirmed)); result
    }
    suspend fun closeDraft(b: String, id: String) = database.withTransaction { access.require(b); dao.removeDraft(b, id) }
    fun retry() = enqueue()
    suspend fun verify(business: String, transport: FinanceTransport) {
        try {
            val c = transport.capabilities(business)
            if (c.capabilities.access.businessId != business) throw FinanceFault("IDENTITY_CHANGED")
            access.cache(c)
        } catch (e: HttpException) { if (e.code() in setOf(401, 403)) dao.block(business); throw e }
        catch (e: FinanceFault) { dao.block(business); throw e }
    }
    suspend fun position(b: String, supplier: String): FinancePositionCache? { access.require(b, "finance.read"); return dao.position(b, supplier) }
    suspend fun history(b: String, supplier: String): List<FinanceHistoryRow> { access.require(b, "finance.read"); return dao.history(b, supplier) }
    suspend fun operations(b: String): List<FinanceIntent> { access.require(b); return dao.operations(b) }
    suspend fun refresh(b: String, supplier: String, transport: FinanceTransport) {
        financeId(supplier); verify(b, transport); access.require(b, "finance.read", true)
        try {
            val observed = System.currentTimeMillis()
            val response = transport.position(b, supplier)
            if (response.businessId != b || response.supplierId != supplier) throw FinanceFault("TENANT_MISMATCH")
            response.position.validate()
            val effects = linkedMapOf<Pair<String, String>, FinanceEffect>(); val cursors = mutableSetOf<String>(); var cursor: String? = null
            do {
                val page = transport.history(b, supplier, cursor)
                if (page.businessId != b || page.supplierId != supplier) throw FinanceFault("TENANT_MISMATCH")
                for (e in page.items) {
                    e.validate(); if (e.businessId != b || e.supplierId != supplier) throw FinanceFault("TENANT_MISMATCH")
                    if (effects.put(e.kind to e.sourceId, e) != null) throw FinanceFault("DUPLICATE_HISTORY")
                }
                cursor = page.nextCursor.takeIf { it.isNotEmpty() }
                if (cursor != null && !cursors.add(cursor)) throw FinanceFault("INVALID_HISTORY_CURSOR")
                if (effects.size > 100000) throw FinanceFault("HISTORY_LIMIT")
            } while (cursor != null)
            database.withTransaction {
                access.require(b, "finance.read", true)
                for (e in effects.values) {
                    val row = FinanceHistoryRow(b, e.kind, e.sourceId, supplier, e.payableDelta, e.advanceDelta, e.immutable())
                    val old = dao.historySource(b, e.kind, e.sourceId)
                    if (old != null && old != row) throw FinanceFault("HISTORY_CHANGED")
                    if (old == null) dao.insertHistory(row)
                    e.remaining()?.let { remaining ->
                        val previous = dao.advance(b, e.kind, e.sourceId)
                        if (previous == null || observed >= previous.fetchedAt) dao.saveAdvance(FinanceAdvanceCache(b, e.kind, e.sourceId, remaining, observed))
                    }
                }
                val previous = dao.position(b, supplier)
                if (previous == null || observed >= previous.fetchedAt) dao.savePosition(FinancePositionCache(b, supplier,
                    response.position.payableRupiah, response.position.availableAdvanceRupiah, response.position.netPositionRupiah, observed))
            }
        } catch (e: HttpException) { if (e.code() in setOf(401, 403)) dao.block(b); throw e }
    }
    suspend fun recordPayment(b: String, operationId: String, sourceId: String, supplier: String, amount: Long, reason: String) = queue(b, operationId, sourceId, supplier, "PAYMENT", amount, reason)
    suspend fun recordAdvance(b: String, operationId: String, sourceId: String, supplier: String, amount: Long, reason: String) = queue(b, operationId, sourceId, supplier, "ADVANCE", amount, reason)
    suspend fun applyAdvance(b: String, operationId: String, sourceId: String, supplier: String, amount: Long, reason: String, advanceKind: String, advanceSource: String) = queue(b, operationId, sourceId, supplier, "ADVANCE_APPLICATION", amount, reason, advanceKind, advanceSource)
    private suspend fun queue(b: String, operationId: String, sourceId: String, supplier: String, kind: String, amount: Long, reason: String, advanceKind: String = "", advanceSource: String = ""): FinanceIntent {
        listOf(b, operationId, sourceId, supplier).forEach { if (financeId(it) != it) throw FinanceFault("INVALID_ID") }
        if (amount <= 0 || reason.isBlank() || reason.toByteArray(Charsets.UTF_8).size > 500 || '\u0000' in reason) throw FinanceFault("INVALID_AMOUNT_OR_REASON")
        val result = database.withTransaction {
            val a = access.require(b, financeScope(kind), true)
            val old = dao.operation(b, operationId)
            val op = FinanceOperation(b, a.deviceId, operationId, sourceId, supplier, kind, amount, advanceKind, advanceSource, reason,
                old?.let { financeJson.decodeFromString<FinanceOperation>(it.payload).occurredAt } ?: financeNow())
            if (old != null) { if (old.payload != op.wire() || old.actorId != a.userId) throw FinanceFault("OPERATION_REUSED"); return@withTransaction old }
            if (dao.operations(b).any { it.kind == kind && it.sourceId == sourceId }) throw FinanceFault("SOURCE_ALREADY_RECORDED")
            val cached = dao.position(b, supplier)
            // This is a conservative local check, not a claim of current server balance.
            if (cached != null) FinancePosition.apply(FinancePosition(cached.payable, cached.advance, cached.net), kind, amount)
            if (kind == "ADVANCE_APPLICATION") {
                if (advanceKind !in setOf("ADVANCE", "OPENING")) throw FinanceFault("INVALID_ADVANCE")
                financeId(advanceSource)
                val history = dao.historySource(b, advanceKind, advanceSource)
                val advance = dao.advance(b, advanceKind, advanceSource)
                if (cached == null || history?.supplierId != supplier || advance == null) throw FinanceFault("SOURCE_REQUIRED")
                val reserved = dao.outbox(b).filter { it.state != "CONFLICT" }.mapNotNull { q -> dao.operation(b, q.operationId)?.let { financeJson.decodeFromString<FinanceOperation>(it.payload) } }
                    .filter { it.kind == "ADVANCE_APPLICATION" && it.advanceKind == advanceKind && it.advanceSourceId == advanceSource }
                    .filter { dao.historySource(b, "ADVANCE_APPLICATION", it.sourceId) == null }
                    .fold(java.math.BigInteger.ZERO) { sum, pending -> sum + java.math.BigInteger.valueOf(pending.amountRupiah) }
                // Keep reservations until an immutable downloaded effect proves posting.
                if (reserved + java.math.BigInteger.valueOf(amount) > java.math.BigInteger.valueOf(advance.remaining)) throw FinanceFault("INSUFFICIENT_ADVANCE_OR_PAYABLE")
            }
            val row = FinanceIntent(b, operationId, sourceId, supplier, a.deviceId, a.userId, kind, amount, op.wire(), financeHash(op.wire()))
            dao.insertIntent(row); dao.enqueue(FinanceOutbox(businessId = b, operationId = operationId)); dao.stale(b, supplier); row
        }
        enqueue(); return result
    }
}

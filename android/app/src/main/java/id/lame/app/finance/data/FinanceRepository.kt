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

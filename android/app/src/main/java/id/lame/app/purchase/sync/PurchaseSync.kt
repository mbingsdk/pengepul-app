package id.lame.app.purchase.sync

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.purchase.PurchaseFault
import id.lame.app.purchase.data.*
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.SerializationException
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import retrofit2.HttpException
import java.io.IOException

enum class PurchaseSyncResult { Complete, Retry, AccessRequired, Examination }

class PurchaseSync(private val database: AppDatabase, private val transport: PurchaseTransport) {
    private val dao = database.purchaseDao()
    private val access = PurchaseAccessStore(database)
    suspend fun flush(): PurchaseSyncResult {
        var result = PurchaseSyncResult.Complete
        for (context in dao.contexts()) {
            val business = context.businessId
            try {
                val capabilities = transport.capabilities(business)
                if (capabilities.businessId != business || capabilities.deviceId != context.deviceId || capabilities.userId != context.userId)
                    throw PurchaseFault("ACCESS_REQUIRED")
                access.cache(capabilities)
            } catch (e: CancellationException) { throw e
            } catch (e: HttpException) {
                if (e.code() == 401 || e.code() == 403) { blockAccess(business); result = PurchaseSyncResult.AccessRequired; continue }
                return PurchaseSyncResult.Retry
            } catch (_: PurchaseFault) { blockAccess(business); result = PurchaseSyncResult.AccessRequired; continue
            } catch (_: IOException) { return PurchaseSyncResult.Retry
            } catch (_: SerializationException) { return PurchaseSyncResult.Retry }

            // Bound one execution. Recovery work picks up any remaining durable queue.
            val waiting = dao.outbox(business).filter { it.state != "ACKNOWLEDGED" }
            val blocked = waiting.groupBy { it.purchaseId }.filterValues { it.first().state == "CONFLICT" }.keys
            for (candidate in waiting.filter { it.purchaseId !in blocked }.take(200)) {
                val queued = database.withTransaction {
                    val first = dao.outbox(business).firstOrNull { it.purchaseId == candidate.purchaseId && it.state != "ACKNOWLEDGED" }
                    if (first?.operationId == candidate.operationId && first.state in setOf("PENDING", "ACCESS_REQUIRED")) first else null
                } ?: continue
                val dependency = queued.dependencyId?.let { database.weighingDao().operation(business, it) }
                if (queued.dependencyId != null && dependency?.state != "ACKNOWLEDGED") {
                    if (dependency?.state == "CONFLICT") {
                        conflict(queued, "DEPENDENCY_CONFLICT", ""); result = PurchaseSyncResult.Examination
                    } else result = PurchaseSyncResult.Retry
                    continue
                }
                try {
                    if (sha256(queued.payload) != queued.requestHash) {
                        conflict(queued, "LOCAL_PAYLOAD_CHANGED", ""); result = PurchaseSyncResult.Examination; continue
                    }
                    val receipt = transport.send(business, queued.payload)
                    val expected = purchaseJson.decodeFromString<PurchaseReceipt>(queued.expectedReceipt)
                    if (!receipt.agrees(expected) || receipt.acceptedAt.isBlank()) {
                        conflict(queued, "RECEIPT_MISMATCH", purchaseJson.encodeToString(receipt))
                        result = PurchaseSyncResult.Examination; continue
                    }
                    database.withTransaction {
                        val existing = dao.receipt(business, queued.operationId)
                        if (existing != null && purchaseJson.decodeFromString<PurchaseReceipt>(existing.receipt) != receipt)
                            throw PurchaseFault("RECEIPT_MISMATCH")
                        dao.insertReceipt(ReceiptRow(business, queued.operationId, queued.purchaseId, purchaseJson.encodeToString(receipt)))
                        dao.mark(business, queued.operationId, "ACKNOWLEDGED")
                        val header = dao.purchase(business, queued.purchaseId)!!
                        val accepted = maxOf(header.acceptedRevision, receipt.revision)
                        dao.updatePurchase(header.copy(acceptedRevision = accepted,
                            syncState = if (header.syncState == "CONFLICT") "CONFLICT" else if (accepted == header.revision) "SYNCED" else "PENDING"))
                    }
                } catch (e: CancellationException) { throw e
                } catch (e: HttpException) {
                    val code = errorCode(e)
                    when {
                        e.code() == 401 || e.code() == 403 -> { blockAccess(business); return PurchaseSyncResult.AccessRequired }
                        e.code() == 408 || e.code() == 429 || e.code() >= 500 || code == "DEPENDENCY_PENDING" -> return PurchaseSyncResult.Retry
                        else -> { conflict(queued, code, ""); result = PurchaseSyncResult.Examination }
                    }
                } catch (_: IOException) { return PurchaseSyncResult.Retry
                } catch (e: PurchaseFault) { conflict(queued, e.code, ""); result = PurchaseSyncResult.Examination
                } catch (_: SerializationException) { conflict(queued, "INVALID_RECEIPT", ""); result = PurchaseSyncResult.Examination }
            }
            if (dao.outbox(business).any { it.state == "CONFLICT" }) result = PurchaseSyncResult.Examination
            if (dao.outbox(business).any { it.state in setOf("PENDING", "ACCESS_REQUIRED") }) {
                // Only unblocked queues warrant retry; conflicts require explicit examination.
                val pending = dao.outbox(business).groupBy { it.purchaseId }.values.any { chain ->
                    chain.firstOrNull { it.state != "ACKNOWLEDGED" }?.state in setOf("PENDING", "ACCESS_REQUIRED")
                }
                if (pending) result = PurchaseSyncResult.Retry
            }
        }
        return result
    }
    private suspend fun blockAccess(business: String) = database.withTransaction {
        dao.blockAccess(business)
        for (operation in dao.outbox(business).filter { it.state in setOf("PENDING", "ACCESS_REQUIRED") }) {
            dao.mark(business, operation.operationId, "ACCESS_REQUIRED", "ACCESS_REQUIRED")
            val header = dao.purchase(business, operation.purchaseId)!!
            if (header.syncState != "CONFLICT") dao.updatePurchase(header.copy(syncState = "ACCESS_REQUIRED"))
        }
    }
    private suspend fun conflict(operation: PurchaseOutbox, code: String, response: String) = database.withTransaction {
        if (dao.operation(operation.businessId, operation.operationId)?.state == "ACKNOWLEDGED") return@withTransaction
        dao.mark(operation.businessId, operation.operationId, "CONFLICT", code)
        dao.insertConflict(ConflictRow(operation.businessId, operation.operationId, operation.purchaseId, code, response))
        val header = dao.purchase(operation.businessId, operation.purchaseId)!!
        dao.updatePurchase(header.copy(syncState = "CONFLICT"))
    }
    private fun errorCode(error: HttpException): String = try {
        val body = error.response()?.errorBody()?.string().orEmpty()
        purchaseJson.parseToJsonElement(body).jsonObject.getValue("error").jsonObject.getValue("code").jsonPrimitive.content
    } catch (_: Exception) { "NEEDS_REVIEW" }
}

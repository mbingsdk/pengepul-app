package id.lame.app.inventory.sync

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.inventory.*
import id.lame.app.inventory.data.*
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.*
import kotlinx.serialization.json.*
import retrofit2.HttpException
import java.io.IOException

enum class InventorySyncResult { Complete, Retry, AccessRequired, Examination }
class InventorySync(private val database: AppDatabase, private val transport: InventoryTransport) {
    private val dao = database.inventoryDao()
    private val repo = InventoryRepository(database)
    suspend fun flush(): InventorySyncResult {
        var result = InventorySyncResult.Complete
        fun report(next: InventorySyncResult) {
            // A retryable tenant must not be stranded by another tenant's conflict.
            val priority = listOf(InventorySyncResult.Complete, InventorySyncResult.Examination, InventorySyncResult.AccessRequired, InventorySyncResult.Retry)
            if (priority.indexOf(next) > priority.indexOf(result)) result = next
        }
        for (a in dao.contexts()) {
            val b = a.businessId
            try { repo.verify(b, transport); repo.access.require(b, active = true) }
            catch (e: CancellationException) { throw e }
            catch (e: HttpException) { if (e.code() in setOf(401, 403)) { block(b); report(InventorySyncResult.AccessRequired); continue }; report(InventorySyncResult.Retry); continue }
            catch (_: IOException) { report(InventorySyncResult.Retry); continue }
            catch (_: SerializationException) { block(b); report(InventorySyncResult.AccessRequired); continue }
            catch (e: InventoryFault) { block(b, e.code); report(InventorySyncResult.AccessRequired); continue }
            var processed = 0
            for (candidate in dao.outbox(b).filter { it.state != "ACKNOWLEDGED" }) {
                val intent = dao.operation(b, candidate.operationId) ?: throw InventoryFault("MISSING_INTENT")
                val head = dao.outbox(b).firstOrNull { it.state != "ACKNOWLEDGED" }
                if (head?.operationId != candidate.operationId) continue
                if (head.state == "CONFLICT") { report(InventorySyncResult.Examination); continue }
                if (processed++ >= 200) { report(InventorySyncResult.Retry); break }
                try {
                    val current = repo.access.require(b, inventoryScope(intent.kind), true)
                    if (current.deviceId != intent.deviceId || current.userId != intent.actorId) throw InventoryFault("IDENTITY_CHANGED")
                    if (inventoryHash(intent.payload) != intent.requestHash) throw InventoryFault("LOCAL_PAYLOAD_CHANGED")
                    val op = inventoryJson.decodeFromString<InventoryOperation>(intent.payload)
                    // Lookup before every retry also recovers a process killed before
                    // it could persist the previous network outcome.
                    val receipt = try { transport.receipt(b, intent.operationId) }
                        catch (e: HttpException) { if (e.code() != 404) throw e
                            database.withTransaction { dao.mark(b, intent.operationId, "UNKNOWN") }
                            transport.send(b, intent.payload)
                        }
                    receipt.validate(op, intent.actorId)
                    database.withTransaction {
                        val old = dao.receipt(b, intent.operationId)
                        if (old != null && inventoryJson.decodeFromString<InventoryReceipt>(old.payload) != receipt) throw InventoryFault("RECEIPT_MISMATCH")
                        if (old == null) dao.insertReceipt(InventoryReceiptRow(b, intent.operationId, inventoryJson.encodeToString(receipt)))
                        dao.mark(b, intent.operationId, "ACKNOWLEDGED")
                    }
                } catch (e: CancellationException) { throw e }
                catch (e: HttpException) {
                    val code = errorCode(e)
                    when {
                        e.code() in setOf(401, 403) -> { block(b); report(InventorySyncResult.AccessRequired); break }
                        e.code() in setOf(408, 429) || e.code() >= 500 || code == "RETRY_REQUIRED" -> { report(InventorySyncResult.Retry); break }
                        code == "INVENTORY_INACTIVE" -> { block(b, code); report(InventorySyncResult.AccessRequired); break }
                        else -> { conflict(intent, code); report(InventorySyncResult.Examination) }
                    }
                } catch (_: IOException) { report(InventorySyncResult.Retry); break }
                catch (e: InventoryFault) {
                    if (e.code in setOf("ACCESS_REQUIRED", "FORBIDDEN", "IDENTITY_CHANGED")) { block(b, e.code); report(InventorySyncResult.AccessRequired); break }
                    conflict(intent, e.code); report(InventorySyncResult.Examination)
                } catch (_: SerializationException) { conflict(intent, "INVALID_RECEIPT"); report(InventorySyncResult.Examination) }
            }
        }
        return result
    }
    private suspend fun block(b: String, code: String = "ACCESS_REQUIRED") = database.withTransaction {
        if (code == "INVENTORY_INACTIVE") dao.inactive(b) else dao.block(b)
        for (q in dao.outbox(b).filter { it.state !in setOf("ACKNOWLEDGED", "CONFLICT") }) {
            dao.mark(b, q.operationId, "ACCESS_REQUIRED", code); dao.issue(InventoryIssue(b, q.operationId, code, System.currentTimeMillis()))
        }
    }
    private suspend fun conflict(intent: InventoryIntent, code: String) = database.withTransaction {
        if (dao.receipt(intent.businessId, intent.operationId) != null) return@withTransaction
        dao.mark(intent.businessId, intent.operationId, "CONFLICT", code)
        dao.issue(InventoryIssue(intent.businessId, intent.operationId, code, System.currentTimeMillis()))
    }
    private fun errorCode(e: HttpException): String = try { inventoryJson.parseToJsonElement(e.response()?.errorBody()?.string().orEmpty()).jsonObject.getValue("error").jsonObject.getValue("code").jsonPrimitive.content } catch (_: Exception) { "NEEDS_REVIEW" }
}

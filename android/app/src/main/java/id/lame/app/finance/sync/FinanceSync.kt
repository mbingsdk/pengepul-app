package id.lame.app.finance.sync

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.finance.*
import id.lame.app.finance.data.*
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.*
import kotlinx.serialization.json.*
import retrofit2.HttpException
import java.io.IOException

enum class FinanceSyncResult { Complete, Retry, AccessRequired, Examination }
class FinanceSync(private val database: AppDatabase, private val transport: FinanceTransport) {
    private val dao = database.financeDao()
    private val repo = FinanceRepository(database)
    suspend fun flush(): FinanceSyncResult {
        var result = FinanceSyncResult.Complete
        fun report(next: FinanceSyncResult) {
            // A retryable tenant must not be stranded by another tenant's conflict.
            val priority = listOf(FinanceSyncResult.Complete, FinanceSyncResult.Examination, FinanceSyncResult.AccessRequired, FinanceSyncResult.Retry)
            if (priority.indexOf(next) > priority.indexOf(result)) result = next
        }
        for (a in dao.contexts()) {
            val b = a.businessId
            try { repo.verify(b, transport); repo.access.require(b, active = true) }
            catch (e: CancellationException) { throw e }
            catch (e: HttpException) { if (e.code() in setOf(401, 403)) { block(b); report(FinanceSyncResult.AccessRequired); continue }; report(FinanceSyncResult.Retry); continue }
            catch (_: IOException) { report(FinanceSyncResult.Retry); continue }
            catch (_: SerializationException) { block(b); report(FinanceSyncResult.AccessRequired); continue }
            catch (e: FinanceFault) { block(b, e.code); report(FinanceSyncResult.AccessRequired); continue }
            var processed = 0
            for (candidate in dao.outbox(b).filter { it.state != "ACKNOWLEDGED" }) {
                val intent = dao.operation(b, candidate.operationId) ?: throw FinanceFault("MISSING_INTENT")
                val head = dao.outbox(b).firstOrNull { it.state != "ACKNOWLEDGED" && dao.operation(b, it.operationId)?.supplierId == intent.supplierId }
                if (head?.operationId != candidate.operationId) continue
                if (head.state == "CONFLICT") { report(FinanceSyncResult.Examination); continue }
                if (processed++ >= 200) { report(FinanceSyncResult.Retry); break }
                try {
                    val current = repo.access.require(b, financeScope(intent.kind), true)
                    if (current.deviceId != intent.deviceId || current.userId != intent.actorId) throw FinanceFault("IDENTITY_CHANGED")
                    if (financeHash(intent.payload) != intent.requestHash) throw FinanceFault("LOCAL_PAYLOAD_CHANGED")
                    val op = financeJson.decodeFromString<FinanceOperation>(intent.payload)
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
                        if (old != null && financeJson.decodeFromString<FinanceReceipt>(old.payload) != receipt) throw FinanceFault("RECEIPT_MISMATCH")
                        if (old == null) dao.insertReceipt(FinanceReceiptRow(b, intent.operationId, financeJson.encodeToString(receipt)))
                        dao.mark(b, intent.operationId, "ACKNOWLEDGED"); dao.stale(b, intent.supplierId)
                    }
                } catch (e: CancellationException) { throw e }
                catch (e: HttpException) {
                    val code = errorCode(e)
                    when {
                        e.code() in setOf(401, 403) -> { block(b); report(FinanceSyncResult.AccessRequired); break }
                        e.code() in setOf(408, 429) || e.code() >= 500 || code == "RETRY_REQUIRED" -> { report(FinanceSyncResult.Retry); break }
                        code == "FINANCE_INACTIVE" -> { block(b, code); report(FinanceSyncResult.AccessRequired); break }
                        else -> { conflict(intent, code); report(FinanceSyncResult.Examination) }
                    }
                } catch (_: IOException) { report(FinanceSyncResult.Retry); break }
                catch (e: FinanceFault) {
                    if (e.code in setOf("ACCESS_REQUIRED", "FORBIDDEN", "IDENTITY_CHANGED")) { block(b, e.code); report(FinanceSyncResult.AccessRequired); break }
                    conflict(intent, e.code); report(FinanceSyncResult.Examination)
                } catch (_: SerializationException) { conflict(intent, "INVALID_RECEIPT"); report(FinanceSyncResult.Examination) }
            }
        }
        return result
    }
    private suspend fun block(b: String, code: String = "ACCESS_REQUIRED") = database.withTransaction {
        dao.block(b)
        for (q in dao.outbox(b).filter { it.state !in setOf("ACKNOWLEDGED", "CONFLICT") }) {
            dao.mark(b, q.operationId, "ACCESS_REQUIRED", code); dao.issue(FinanceIssue(b, q.operationId, code, System.currentTimeMillis()))
        }
    }
    private suspend fun conflict(intent: FinanceIntent, code: String) = database.withTransaction {
        if (dao.receipt(intent.businessId, intent.operationId) != null) return@withTransaction
        dao.mark(intent.businessId, intent.operationId, "CONFLICT", code)
        dao.issue(FinanceIssue(intent.businessId, intent.operationId, code, System.currentTimeMillis()))
    }
    private fun errorCode(e: HttpException): String = try { financeJson.parseToJsonElement(e.response()?.errorBody()?.string().orEmpty()).jsonObject.getValue("error").jsonObject.getValue("code").jsonPrimitive.content } catch (_: Exception) { "NEEDS_REVIEW" }
}

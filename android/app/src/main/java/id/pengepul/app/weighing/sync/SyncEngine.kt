package id.pengepul.app.weighing.sync

import androidx.room.withTransaction
import id.pengepul.app.core.local.AppDatabase
import id.pengepul.app.weighing.data.CatalogItem
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import retrofit2.HttpException
import java.io.IOException

interface WeighingTransport {
    suspend fun send(operation: WeighingOperation): OperationReceipt
    suspend fun catalog(after: String?): List<CatalogItem>
}
enum class SyncResult { Complete, Retry, AccessRequired }
class DeviceAccessRequired : IOException("Device enrollment required")

class SyncEngine(private val database: AppDatabase, private val transport: WeighingTransport) {
    private val mutex = Mutex()
    suspend fun flush(): SyncResult = mutex.withLock {
        val dao = database.weighingDao(); val workspace = dao.workspace() ?: return@withLock SyncResult.Complete
        val blocked = dao.outbox(workspace.businessId).filter { it.state == "CONFLICT" }.map { it.aggregateId }.toMutableSet()
        for (queued in dao.outbox(workspace.businessId).filter { it.state == "PENDING" || it.state == "ACCESS_REQUIRED" }) {
            if (queued.aggregateId in blocked) continue
            try {
                val operation = weighingJson.decodeFromString<WeighingOperation>(queued.payload)
                val receipt = transport.send(operation)
                if (receipt.operationId != operation.operationId || receipt.entityId != operation.entityId || receipt.revision != operation.baseRevision + 1) return@withLock SyncResult.Retry
                dao.markOperation(workspace.businessId, queued.operationId, "ACKNOWLEDGED")
            } catch (e: CancellationException) { throw e
            } catch (e: HttpException) {
                when {
                    e.code() == 401 || e.code() == 403 -> {
                        dao.markOperation(workspace.businessId, queued.operationId, "ACCESS_REQUIRED", "ACCESS_REQUIRED")
                        return@withLock SyncResult.AccessRequired
                    }
                    e.code() == 408 || e.code() == 429 || e.code() >= 500 -> return@withLock SyncResult.Retry
                    else -> {
                        dao.markOperation(workspace.businessId, queued.operationId, "CONFLICT", "NEEDS_REVIEW")
                        blocked.add(queued.aggregateId)
                    }
                }
            } catch (_: DeviceAccessRequired) {
                dao.markOperation(workspace.businessId, queued.operationId, "ACCESS_REQUIRED", "ACCESS_REQUIRED")
                return@withLock SyncResult.AccessRequired
            } catch (_: IOException) { return@withLock SyncResult.Retry }
        }
        try {
            // Fetch all pages before merging: UUID order need not put commodities before grades.
            val incoming = mutableListOf<CatalogItem>(); var cursor: String? = null
            do {
                val page = transport.catalog(cursor)
                incoming.addAll(page)
                cursor = if (page.size == 200) page.last().id else null
            } while (cursor != null)
            database.withTransaction {
                val pending = dao.outbox(workspace.businessId).filter { it.state != "ACKNOWLEDGED" }.map { it.aggregateId }.toSet()
                for (item in incoming.sortedBy { if (it.kind == "GRADE") 1 else 0 }) {
                    if (item.businessId != workspace.businessId || item.id in pending) continue
                    val current = dao.catalogItem(workspace.businessId, item.id)
                    if (current == null || current.revision < item.revision) dao.saveCatalog(item)
                }
            }
        } catch (e: CancellationException) { throw e
        } catch (e: HttpException) { return@withLock if (e.code() == 401 || e.code() == 403) SyncResult.AccessRequired else SyncResult.Retry
        } catch (_: DeviceAccessRequired) { return@withLock SyncResult.AccessRequired
        } catch (_: IOException) { return@withLock SyncResult.Retry }
        SyncResult.Complete
    }
}

package id.lame.app.finance.data

import androidx.room.*

@Entity(tableName = "finance_access")
data class FinanceAccess(@PrimaryKey val businessId: String, val userId: String, val deviceId: String, val role: String,
    val scopes: String, val expiresAt: Long, val serverTime: Long, val fetchedAt: Long, val cutover: String, val blocked: Boolean = false)

@Entity(tableName = "finance_positions", primaryKeys = ["businessId", "supplierId"], foreignKeys = [ForeignKey(entity = FinanceAccess::class, parentColumns = ["businessId"], childColumns = ["businessId"])])
data class FinancePositionCache(val businessId: String, val supplierId: String, val payable: Long, val advance: Long, val net: Long,
    val fetchedAt: Long, val stale: Boolean = true, val knowledge: String = "LAST_KNOWN")

@Entity(tableName = "finance_history", primaryKeys = ["businessId", "kind", "sourceId"], foreignKeys = [ForeignKey(entity = FinanceAccess::class, parentColumns = ["businessId"], childColumns = ["businessId"])], indices = [Index(value = ["businessId", "supplierId"])])
data class FinanceHistoryRow(val businessId: String, val kind: String, val sourceId: String, val supplierId: String,
    val payableDelta: Long, val advanceDelta: Long, val payload: String)

@Entity(tableName = "finance_advances", primaryKeys = ["businessId", "kind", "sourceId"], foreignKeys = [ForeignKey(entity = FinanceHistoryRow::class, parentColumns = ["businessId", "kind", "sourceId"], childColumns = ["businessId", "kind", "sourceId"])])
data class FinanceAdvanceCache(val businessId: String, val kind: String, val sourceId: String, val remaining: Long, val fetchedAt: Long)

@Entity(tableName = "finance_operations", primaryKeys = ["businessId", "operationId"], foreignKeys = [ForeignKey(entity = FinanceAccess::class, parentColumns = ["businessId"], childColumns = ["businessId"])], indices = [Index(value = ["businessId", "kind", "sourceId"], unique = true)])
data class FinanceIntent(val businessId: String, val operationId: String, val sourceId: String, val supplierId: String,
    val deviceId: String, val actorId: String, val kind: String, val amount: Long, val payload: String, val requestHash: String)

@Entity(tableName = "finance_outbox", foreignKeys = [ForeignKey(entity = FinanceIntent::class, parentColumns = ["businessId", "operationId"], childColumns = ["businessId", "operationId"])], indices = [Index(value = ["businessId", "operationId"], unique = true)])
data class FinanceOutbox(@PrimaryKey(autoGenerate = true) val queueId: Long = 0, val businessId: String, val operationId: String, val state: String = "PENDING", val errorCode: String = "")

@Entity(tableName = "finance_receipts", primaryKeys = ["businessId", "operationId"], foreignKeys = [ForeignKey(entity = FinanceIntent::class, parentColumns = ["businessId", "operationId"], childColumns = ["businessId", "operationId"])])
data class FinanceReceiptRow(val businessId: String, val operationId: String, val payload: String)

@Entity(tableName = "finance_issues", primaryKeys = ["businessId", "operationId", "code"], foreignKeys = [ForeignKey(entity = FinanceIntent::class, parentColumns = ["businessId", "operationId"], childColumns = ["businessId", "operationId"])])
data class FinanceIssue(val businessId: String, val operationId: String, val code: String, val recordedAt: Long)

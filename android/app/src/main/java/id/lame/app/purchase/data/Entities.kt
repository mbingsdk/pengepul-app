package id.lame.app.purchase.data

import androidx.room.*

@Entity(tableName = "purchase_access")
data class PurchaseAccess(@PrimaryKey val businessId: String, val userId: String, val deviceId: String,
    val role: String, val expiresAt: Long, val serverTime: Long, val fetchedAt: Long,
    val actions: String, val blocked: Boolean = false)

@Entity(tableName = "purchase_sources", primaryKeys = ["businessId", "id"],
    foreignKeys = [ForeignKey(entity = PurchaseAccess::class, parentColumns = ["businessId"], childColumns = ["businessId"])],
    indices = [Index(value = ["businessId", "sessionId", "revision"], unique = true)])
data class SourceRow(val businessId: String, val id: String, val sessionId: String, val supplierId: String,
    val revision: Long, val entryCount: Int, val hash: String, val canonical: String, val names: String,
    val origin: String, val dependencyId: String?, val sealed: Boolean = false)

@Entity(tableName = "purchase_source_entries", primaryKeys = ["businessId", "sourceId", "entryId"],
    foreignKeys = [ForeignKey(entity = SourceRow::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "sourceId"])],
    indices = [Index(value = ["businessId", "sourceId", "sequence"], unique = true)])
data class SourceEntryRow(val businessId: String, val sourceId: String, val entryId: String,
    val correctionId: String?, val sequence: Long, val commodityId: String, val gradeId: String,
    val presetId: String?, val gross: Long, val tare: Long, val net: Long, val status: String)

@Entity(tableName = "purchase_source_heads", primaryKeys = ["businessId", "sessionId"],
    foreignKeys = [ForeignKey(entity = SourceRow::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "sourceId"])],
    indices = [Index(value = ["businessId", "sourceId"])])
data class SourceHead(val businessId: String, val sessionId: String, val sourceId: String, val revision: Long)

@Entity(tableName = "purchase_headers", primaryKeys = ["businessId", "id"],
    foreignKeys = [ForeignKey(entity = SourceRow::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "sourceId"])],
    indices = [Index(value = ["businessId", "sessionId"], unique = true), Index(value = ["businessId", "sourceId"])])
data class PurchaseRow(val businessId: String, val id: String, val sessionId: String, val deviceId: String,
    val sourceId: String, val state: String = "DRAFT", val revision: Long = 1,
    val acceptedRevision: Long = 0, val syncState: String = "PENDING", val reviewDigest: String? = null,
    val reviewRevision: Long? = null, val reviewTotal: Long? = null, val latestVersionId: String? = null)

@Entity(tableName = "purchase_segments", primaryKeys = ["businessId", "id"],
    foreignKeys = [ForeignKey(entity = PurchaseRow::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "purchaseId"])],
    indices = [Index(value = ["businessId", "purchaseId"])])
data class SegmentRow(val businessId: String, val purchaseId: String, val id: String,
    val commodityId: String, val gradeId: String, val label: String)

@Entity(tableName = "purchase_prices", primaryKeys = ["businessId", "id"],
    foreignKeys = [ForeignKey(entity = SegmentRow::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "segmentId"])],
    indices = [Index(value = ["businessId", "segmentId"])])
data class PriceRow(val businessId: String, val id: String, val segmentId: String, val predecessorId: String?,
    val status: String, val rupiahPerKg: Long?, val reason: String, val zeroConfirmed: Boolean)

@Entity(tableName = "purchase_selections", primaryKeys = ["businessId", "contextId", "segmentId"],
    foreignKeys = [ForeignKey(entity = SegmentRow::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "segmentId"]),
        ForeignKey(entity = PriceRow::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "priceId"])],
    indices = [Index(value = ["businessId", "segmentId"]), Index(value = ["businessId", "priceId"])])
data class SelectionRow(val businessId: String, val purchaseId: String, val contextId: String, val segmentId: String, val priceId: String?)

@Entity(tableName = "purchase_assignments", primaryKeys = ["businessId", "contextId", "entryId"],
    foreignKeys = [ForeignKey(entity = SelectionRow::class, parentColumns = ["businessId", "contextId", "segmentId"], childColumns = ["businessId", "contextId", "segmentId"]),
        ForeignKey(entity = SourceEntryRow::class, parentColumns = ["businessId", "sourceId", "entryId"], childColumns = ["businessId", "sourceId", "entryId"])],
    indices = [Index(value = ["businessId", "contextId", "segmentId"]), Index(value = ["businessId", "sourceId", "entryId"])])
data class AssignmentRow(val businessId: String, val contextId: String, val entryId: String, val sourceId: String, val segmentId: String)

@Entity(tableName = "purchase_versions", primaryKeys = ["businessId", "id"],
    foreignKeys = [ForeignKey(entity = PurchaseRow::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "purchaseId"]),
        ForeignKey(entity = SourceRow::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "sourceId"])],
    indices = [Index(value = ["businessId", "purchaseId", "revision"], unique = true), Index(value = ["businessId", "sourceId"])])
data class VersionRow(val businessId: String, val purchaseId: String, val id: String, val sourceId: String,
    val revision: Long, val priorId: String?, val adjustmentId: String?, val canonical: String,
    val digest: String, val total: Long, val delta: Long, val operationId: String)

@Entity(tableName = "purchase_adjustments", primaryKeys = ["businessId", "id"],
    foreignKeys = [ForeignKey(entity = PurchaseRow::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "purchaseId"]),
        ForeignKey(entity = SourceRow::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "sourceId"]),
        ForeignKey(entity = VersionRow::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "baseVersionId"])],
    indices = [Index(value = ["businessId", "purchaseId"]), Index(value = ["businessId", "sourceId"]), Index(value = ["businessId", "baseVersionId"])])
data class AdjustmentRow(val businessId: String, val purchaseId: String, val id: String, val sourceId: String,
    val baseVersionId: String, val kind: String, val reason: String, val state: String = "DRAFT",
    val reviewDigest: String? = null, val reviewRevision: Long? = null, val reviewTotal: Long? = null)

@Entity(tableName = "purchase_outbox", foreignKeys = [ForeignKey(entity = PurchaseRow::class,
    parentColumns = ["businessId", "id"], childColumns = ["businessId", "purchaseId"])],
    indices = [Index(value = ["businessId", "operationId"], unique = true), Index(value = ["businessId", "purchaseId", "revision"], unique = true)])
data class PurchaseOutbox(@PrimaryKey(autoGenerate = true) val queueId: Long = 0, val businessId: String,
    val purchaseId: String, val operationId: String, val revision: Long, val payload: String, val requestHash: String,
    val intentHash: String, val expectedReceipt: String, val dependencyId: String?, val state: String = "PENDING", val errorCode: String = "")

@Entity(tableName = "purchase_receipts", primaryKeys = ["businessId", "operationId"],
    foreignKeys = [ForeignKey(entity = PurchaseRow::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "purchaseId"])],
    indices = [Index(value = ["businessId", "purchaseId"])])
data class ReceiptRow(val businessId: String, val operationId: String, val purchaseId: String, val receipt: String)

@Entity(tableName = "purchase_conflicts", primaryKeys = ["businessId", "operationId"],
    foreignKeys = [ForeignKey(entity = PurchaseRow::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "purchaseId"])],
    indices = [Index(value = ["businessId", "purchaseId"])])
data class ConflictRow(val businessId: String, val operationId: String, val purchaseId: String, val code: String, val response: String)

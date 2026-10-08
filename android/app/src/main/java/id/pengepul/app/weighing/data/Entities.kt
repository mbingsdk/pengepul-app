package id.pengepul.app.weighing.data

import androidx.room.Entity
import androidx.room.ForeignKey
import androidx.room.Index
import androidx.room.PrimaryKey
import kotlinx.serialization.Serializable

@Serializable
@Entity(tableName = "weighing_workspace")
data class Workspace(@PrimaryKey val businessId: String, val userId: String, val deviceId: String)

@Serializable
@Entity(tableName = "weighing_catalog", primaryKeys = ["businessId", "id"],
    foreignKeys = [ForeignKey(entity = Workspace::class, parentColumns = ["businessId"], childColumns = ["businessId"]),
        ForeignKey(entity = CatalogItem::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "parentId"])],
    indices = [Index(value = ["businessId", "parentId"]), Index(value = ["businessId", "kind", "active"])])
data class CatalogItem(
    val businessId: String, val id: String, val kind: String, val name: String,
    val parentId: String? = null, val code: String = "", val phone: String = "",
    val address: String = "", val note: String = "", val active: Boolean = true,
    val sortOrder: Int = 0, val tareWeightGrams: Long = 0, val revision: Long = 1,
    val createdAt: String, val updatedAt: String,
)

@Serializable
@Entity(tableName = "weighing_sessions", primaryKeys = ["businessId", "id"],
    foreignKeys = [ForeignKey(entity = CatalogItem::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "supplierId"])],
    indices = [Index(value = ["businessId", "supplierId"])])
data class WeighingSession(
    val businessId: String, val id: String, val supplierId: String, val userId: String, val deviceId: String,
    val expectedCount: Int? = null, val state: String = "DRAFT", val notes: String = "", val revision: Long = 1,
    val startedAt: String, val finalizedAt: String? = null,
    val selectedCommodityId: String? = null, val selectedGradeId: String? = null, val selectedPresetId: String? = null,
)

@Serializable
@Entity(tableName = "weighing_entries", primaryKeys = ["businessId", "id"],
    foreignKeys = [ForeignKey(entity = WeighingSession::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "sessionId"]),
        ForeignKey(entity = CatalogItem::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "gradeId"]),
        ForeignKey(entity = CatalogItem::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "presetId"])],
    indices = [Index(value = ["businessId", "sessionId", "sequenceNumber"], unique = true), Index(value = ["businessId", "gradeId"]), Index(value = ["businessId", "presetId"])])
data class WeighingEntry(
    val businessId: String, val id: String, val sessionId: String, val sequenceNumber: Int,
    val commodityId: String, val gradeId: String, val presetId: String? = null,
    val grossWeightGrams: Long, val tareWeightGrams: Long, val netWeightGrams: Long,
    val userId: String, val deviceId: String, val capturedAt: String, val revision: Long,
)

@Serializable
@Entity(tableName = "weighing_corrections", primaryKeys = ["businessId", "id"],
    foreignKeys = [ForeignKey(entity = WeighingEntry::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "entryId"]),
        ForeignKey(entity = WeighingSession::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "sessionId"]),
        ForeignKey(entity = CatalogItem::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "gradeId"])],
    indices = [Index(value = ["businessId", "entryId"]), Index(value = ["businessId", "sessionId", "revision"], unique = true), Index(value = ["businessId", "gradeId"])])
data class WeighingCorrection(
    val businessId: String, val id: String, val sessionId: String, val entryId: String,
    val commodityId: String, val gradeId: String, val presetId: String? = null,
    val grossWeightGrams: Long, val tareWeightGrams: Long, val netWeightGrams: Long,
    val status: String, val reason: String, val userId: String, val deviceId: String,
    val capturedAt: String, val revision: Long,
)

@Entity(tableName = "weighing_outbox", indices = [Index(value = ["businessId", "operationId"], unique = true), Index(value = ["businessId", "aggregateId"])])
data class OutboxOperation(
    @PrimaryKey(autoGenerate = true) val queueId: Long = 0,
    val businessId: String, val operationId: String, val aggregateId: String,
    val payload: String, val state: String = "PENDING", val errorCode: String = "",
)

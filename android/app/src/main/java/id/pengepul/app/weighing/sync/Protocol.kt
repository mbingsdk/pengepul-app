package id.pengepul.app.weighing.sync

import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonNamingStrategy

@OptIn(ExperimentalSerializationApi::class)
val weighingJson = Json { ignoreUnknownKeys = true; encodeDefaults = true; namingStrategy = JsonNamingStrategy.SnakeCase }

@Serializable
data class WeighingOperation(
    val operationId: String, val businessId: String, val deviceId: String, val entityId: String,
    val sessionId: String = "", val baseRevision: Long = 0, val kind: String,
    val occurredAt: String, val payload: OperationPayload = OperationPayload(),
)
@Serializable
data class OperationPayload(
    val kind: String = "", val parentId: String? = null, val name: String = "", val code: String = "",
    val phone: String = "", val address: String = "", val note: String = "", val active: Boolean = true,
    val sortOrder: Int = 0, val supplierId: String = "", val expectedCount: Int? = null, val notes: String = "",
    val sequenceNumber: Int = 0, val commodityId: String = "", val gradeId: String = "", val presetId: String? = null,
    val grossWeightGrams: Long = 0, val tareWeightGrams: Long = 0, val netWeightGrams: Long = 0,
    val entryId: String = "", val status: String = "", val reason: String = "",
)
@Serializable
data class OperationReceipt(val operationId: String, val entityId: String, val revision: Long, val state: String)

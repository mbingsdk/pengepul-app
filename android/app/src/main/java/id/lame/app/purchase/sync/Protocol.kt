package id.lame.app.purchase.sync

import id.lame.app.purchase.PurchaseEntry
import id.lame.app.purchase.PurchaseFault
import kotlinx.serialization.ExperimentalSerializationApi
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.*
import java.security.MessageDigest
import java.text.SimpleDateFormat
import java.util.Locale
import java.util.TimeZone

@OptIn(ExperimentalSerializationApi::class)
val purchaseJson = Json { ignoreUnknownKeys = true; namingStrategy = JsonNamingStrategy.SnakeCase }

fun sha256(value: String): String = MessageDigest.getInstance("SHA-256").digest(value.toByteArray(Charsets.UTF_8))
    .joinToString("") { "%02x".format(it.toInt() and 255) }

fun timestampMillis(value: String): Long {
    val match = Regex("^(\\d{4}-\\d{2}-\\d{2}T\\d{2}:\\d{2}:\\d{2})(?:\\.(\\d{1,9}))?(Z|[+-]\\d{2}:\\d{2})$").matchEntire(value)
        ?: throw PurchaseFault("INVALID_TIMESTAMP")
    val zone = match.groupValues[3].let { if (it == "Z") "+0000" else it.replace(":", "") }
    val normalized = match.groupValues[1] + "." + match.groupValues[2].padEnd(3, '0').take(3) + zone
    return try { SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss.SSSZ", Locale.US).apply {
        timeZone = TimeZone.getTimeZone("UTC"); isLenient = false
    }.parse(normalized)?.time ?: throw PurchaseFault("INVALID_TIMESTAMP")
    } catch (_: java.text.ParseException) { throw PurchaseFault("INVALID_TIMESTAMP") }
}

@Serializable
data class PurchaseOperation(val operationId: String, val businessId: String, val deviceId: String,
    val purchaseId: String, val baseRevision: Long, val kind: String, val occurredAt: String, val payload: PurchasePayload) {
    // Same typed field order/omitempty rules and HTML escaping as Go encoding/json.
    fun wire(): String = purchaseJson.encodeToString(this).replace("<", "\\u003c").replace(">", "\\u003e")
        .replace("&", "\\u0026").replace("\u2028", "\\u2028").replace("\u2029", "\\u2029")
}
@Serializable
data class PurchasePayload(
    val weighingSessionId: String = "", val sourceVersionId: String, val expectedSourceRevision: Long,
    val sourceHash: String = "", val sourceHashVersion: String = "", val dependsOnWeighingOperationId: String? = null,
    val segmentId: String = "", val commodityId: String = "", val gradeId: String = "", val label: String = "",
    val entryIds: List<String> = emptyList(), val priceVersionId: String = "", val status: String = "",
    val unitPriceRupiahPerKg: JsonElement? = null, val predecessorPriceVersionId: String? = null,
    val reason: String = "", val zeroPriceConfirmed: Boolean = false, val diffAcknowledged: Boolean = false,
    val reviewDigest: String = "", val roundingPolicyVersion: String = "", val commercialVersionId: String = "",
    val adjustmentId: String = "", val baseCommercialVersionId: String = "", val adjustmentKind: String = "",
)
@Serializable
data class PurchaseReceipt(val operationId: String, val purchaseId: String, val entityId: String,
    val revision: Long, val state: String, val acceptedAt: String = "", val sourceRevision: Long,
    val commercialVersionId: String = "", val reviewDigest: String = "", val subtotalRupiah: Long? = null,
    val grandTotalRupiah: Long? = null, val deltaRupiah: Long? = null) {
    fun agrees(expected: PurchaseReceipt) = copy(acceptedAt = "") == expected.copy(acceptedAt = "")
}
@Serializable
data class PurchaseCapabilities(val businessId: String, val userId: String, val deviceId: String,
    val role: String, val allowedActions: List<String>, val rolePolicyVersion: String,
    val grantExpiresAt: String, val fetchedAt: String, val singleWriter: Boolean)
@Serializable data class SourceName(val id: String, val name: String)
@Serializable
data class SourceManifest(val businessId: String, val sessionId: String, val supplierId: String,
    val revision: Long, val entryCount: Int, val sourceHash: String, val hashVersion: String,
    val entries: List<PurchaseEntry>, val names: List<SourceName> = emptyList())

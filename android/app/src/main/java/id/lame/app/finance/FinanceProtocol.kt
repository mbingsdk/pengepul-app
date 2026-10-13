package id.lame.app.finance

import kotlinx.serialization.*
import kotlinx.serialization.descriptors.*
import kotlinx.serialization.encoding.*
import kotlinx.serialization.json.*
import java.math.BigInteger
import java.security.MessageDigest
import java.text.SimpleDateFormat
import java.util.*

class FinanceFault(val code: String) : IllegalStateException(code)
@OptIn(ExperimentalSerializationApi::class)
val financeJson = Json { ignoreUnknownKeys = true; namingStrategy = JsonNamingStrategy.SnakeCase }
object Rupiah : KSerializer<Long> {
    override val descriptor = PrimitiveSerialDescriptor("IntegerRupiah", PrimitiveKind.LONG)
    override fun serialize(encoder: Encoder, value: Long) = encoder.encodeLong(value)
    override fun deserialize(decoder: Decoder): Long {
        val p = (decoder as JsonDecoder).decodeJsonElement() as? JsonPrimitive ?: throw SerializationException("Integer Rupiah required")
        if (p.isString || !Regex("-?(0|[1-9][0-9]*)").matches(p.content)) throw SerializationException("Integer Rupiah required")
        return p.content.toLongOrNull() ?: throw SerializationException("Rupiah overflow")
    }
}
fun financeId(value: String): String {
    if (!Regex("[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}").matches(value) || UUID.fromString(value) == UUID(0, 0)) throw FinanceFault("INVALID_ID")
    return value.lowercase(Locale.US)
}
fun financeTime(value: String): Long = try { id.lame.app.purchase.sync.timestampMillis(value) } catch (_: Exception) { throw FinanceFault("INVALID_TIMESTAMP") }
fun financeNow(): String = SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss.SSS", Locale.US).apply { timeZone = TimeZone.getTimeZone("UTC") }
    .format(Date()).trimEnd('0').trimEnd('.') + "Z"
fun financeHash(value: String) = MessageDigest.getInstance("SHA-256").digest(value.toByteArray(Charsets.UTF_8)).joinToString("") { "%02x".format(it.toInt() and 255) }
fun financeScope(kind: String) = when (kind) { "PAYMENT" -> "payment.record"; "ADVANCE" -> "advance.record"; "ADVANCE_APPLICATION" -> "advance.apply"; else -> throw FinanceFault("INVALID_KIND") }
val financeScopes = setOf("finance.read", "payment.record", "advance.record", "advance.apply")

@Serializable data class FinancePosition(
    @Serializable(with = Rupiah::class) val payableRupiah: Long,
    @Serializable(with = Rupiah::class) val availableAdvanceRupiah: Long,
    @Serializable(with = Rupiah::class) val netPositionRupiah: Long,
) {
    fun validate() { if (availableAdvanceRupiah < 0 || exact(BigInteger.valueOf(payableRupiah) - BigInteger.valueOf(availableAdvanceRupiah)) != netPositionRupiah) throw FinanceFault("INVALID_POSITION") }
    companion object {
        fun exact(value: BigInteger): Long { if (value < BigInteger.valueOf(Long.MIN_VALUE) || value > BigInteger.valueOf(Long.MAX_VALUE)) throw FinanceFault("AMOUNT_OVERFLOW"); return value.toLong() }
        fun apply(p: FinancePosition, kind: String, amount: Long): FinancePosition {
            p.validate(); if (amount <= 0) throw FinanceFault("INVALID_AMOUNT")
            val delta = BigInteger.valueOf(amount); val payable = BigInteger.valueOf(p.payableRupiah); val advance = BigInteger.valueOf(p.availableAdvanceRupiah)
            val nextP = if (kind == "ADVANCE") payable else payable - delta
            val nextA = when (kind) { "ADVANCE" -> advance + delta; "PAYMENT" -> advance; "ADVANCE_APPLICATION" -> {
                if (amount > p.payableRupiah || amount > p.availableAdvanceRupiah) throw FinanceFault("INSUFFICIENT_ADVANCE_OR_PAYABLE"); advance - delta
            }; else -> throw FinanceFault("INVALID_KIND") }
            return FinancePosition(exact(nextP), exact(nextA), exact(nextP - nextA))
        }
    }
}
@Serializable data class FinanceOperation(val businessId: String, val deviceId: String, val operationId: String, val sourceId: String,
    val supplierId: String, val kind: String, @Serializable(with = Rupiah::class) val amountRupiah: Long,
    val advanceKind: String = "", val advanceSourceId: String = "", val reason: String, val occurredAt: String) {
    fun wire() = financeJson.encodeToString(this).replace("<", "\\u003c").replace(">", "\\u003e").replace("&", "\\u0026").replace("\u2028", "\\u2028").replace("\u2029", "\\u2029")
    fun same(other: FinanceOperation) = copy(occurredAt = "") == other.copy(occurredAt = "") && financeTime(occurredAt) == financeTime(other.occurredAt)
}
@Serializable data class FinanceReceipt(val operation: FinanceOperation, val actorId: String, val acceptedAt: String, val positionAfter: FinancePosition) {
    fun validate(expected: FinanceOperation, actor: String) {
        if (!operation.same(expected) || actorId != actor) throw FinanceFault("RECEIPT_MISMATCH")
        financeTime(acceptedAt); positionAfter.validate()
    }
}
@Serializable data class FinanceGrant(val businessId: String, val userId: String, val deviceId: String, val role: String, val capabilities: List<String>, val grantExpiresAt: String)
@Serializable data class FinanceCapabilities(val access: FinanceGrant, val cutoverState: String, val policyVersion: String)
data class VerifiedFinanceAccess(val capabilities: FinanceCapabilities, val serverTime: Long)
@Serializable data class FinancePositionResponse(val businessId: String, val supplierId: String, val position: FinancePosition)
@Serializable data class FinanceEffect(val businessId: String, val kind: String, val sourceId: String, val operationId: String, val supplierId: String,
    val purchaseVersionId: String? = null, val advanceKind: String? = null, val advanceSourceId: String? = null,
    @Serializable(with = Rupiah::class) val payableDelta: Long, @Serializable(with = Rupiah::class) val advanceDelta: Long,
    val actorId: String, val reason: String, val postedAt: String, val occurredAt: String? = null, val deviceId: String? = null,
    val availableFromSourceRupiah: JsonElement? = null) {
    fun immutable() = financeJson.encodeToString(copy(availableFromSourceRupiah = null))
    fun remaining(): Long? = availableFromSourceRupiah?.takeUnless { it is JsonNull }?.let { financeJson.decodeFromJsonElement(Rupiah, it) }
    fun validate() {
        listOf(businessId, sourceId, operationId, supplierId, actorId).forEach { if (financeId(it) != it) throw FinanceFault("INVALID_HISTORY") }
        financeTime(postedAt)
        val valid = when (kind) {
            "PURCHASE_BASE" -> payableDelta >= 0 && advanceDelta == 0L && purchaseVersionId == sourceId
            "PURCHASE_ADJUSTMENT" -> advanceDelta == 0L && purchaseVersionId == sourceId
            "PAYMENT" -> payableDelta < 0 && advanceDelta == 0L
            "ADVANCE" -> payableDelta == 0L && advanceDelta > 0
            "ADVANCE_APPLICATION" -> payableDelta < 0 && payableDelta == advanceDelta && advanceKind in setOf("ADVANCE", "OPENING") && advanceSourceId != null
            "OPENING" -> advanceDelta >= 0
            else -> false
        }
        if (!valid || (remaining()?.let { it < 0 || it > advanceDelta } == true)) throw FinanceFault("INVALID_HISTORY")
    }
}
@Serializable data class FinanceHistoryPage(val businessId: String, val supplierId: String, val items: List<FinanceEffect>, val nextCursor: String)

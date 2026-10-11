package id.lame.app.purchase

import java.math.BigInteger
import java.security.MessageDigest
import java.util.Locale
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

class PurchaseFault(val code: String) : IllegalArgumentException(code)
private fun reject(code: String): Nothing = throw PurchaseFault(code)
private val uuidPattern = Regex("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-8][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$")
private fun id(value: String): String {
    if (!uuidPattern.matches(value)) reject("INVALID_SOURCE")
    return value.lowercase(Locale.ROOT)
}
private fun nullableId(value: String?): JsonElement = value?.let { JsonPrimitive(id(it)) } ?: JsonNull
private fun hash(value: String): String = MessageDigest.getInstance("SHA-256")
    .digest(value.toByteArray(Charsets.UTF_8)).joinToString("") { "%02x".format(it.toInt() and 255) }

object PurchaseMoney {
    const val POLICY = "IDR_PER_SEGMENT_HALF_UP_V1"
    private val maximum = BigInteger.valueOf(Long.MAX_VALUE)
    fun parse(token: String): Long {
        if (!Regex("^(0|[1-9][0-9]*)$").matches(token)) reject("INVALID_AMOUNT")
        return checked(BigInteger(token))
    }
    private fun checked(value: BigInteger): Long {
        if (value.signum() < 0) reject("INVALID_AMOUNT")
        if (value > maximum) reject("AMOUNT_OVERFLOW")
        return value.toLong()
    }
    fun sum(values: List<Long>): Long = checked(values.fold(BigInteger.ZERO) { total, value ->
        if (value < 0) reject("INVALID_AMOUNT")
        total + BigInteger.valueOf(value)
    })
    data class Line(val grams: Long, val remainder: Long, val rupiah: Long)
    fun line(weights: List<Long>, price: Long): Line {
        if (price < 0) reject("INVALID_AMOUNT")
        val weight = sum(weights)
        val parts = (BigInteger.valueOf(weight) * BigInteger.valueOf(price)).divideAndRemainder(BigInteger.valueOf(1000))
        val rounded = parts[0] + if (parts[1] >= BigInteger.valueOf(500)) BigInteger.ONE else BigInteger.ZERO
        return Line(weight, parts[1].toLong(), checked(rounded))
    }
    fun delta(previous: Long, replacement: Long): Long {
        if (previous < 0 || replacement < 0) reject("INVALID_AMOUNT")
        return replacement - previous
    }
    fun nextRevision(revision: Long): Long {
        if (revision < 1) reject("STALE_REVISION")
        if (revision == Long.MAX_VALUE) reject("AMOUNT_OVERFLOW")
        return revision + 1
    }
}

@kotlinx.serialization.Serializable
data class PurchaseEntry(
    val entryId: String, val correctionId: String?, val sequence: Long,
    val commodityId: String, val gradeId: String, val presetId: String?,
    val gross: Long, val tare: Long, val net: Long, val status: String,
)

/** A defensive immutable manifest; a partial download must never call this complete. */
class PurchaseSource(
    businessId: String, sessionId: String, supplierId: String, val revision: Long,
    finalized: Boolean, expectedEntries: Int, entries: List<PurchaseEntry>,
) {
    val businessId = id(businessId)
    val sessionId = id(sessionId)
    val supplierId = id(supplierId)
    private val manifest = entries.map { e -> e.copy(entryId = id(e.entryId),
        correctionId = e.correctionId?.let(::id), commodityId = id(e.commodityId),
        gradeId = id(e.gradeId), presetId = e.presetId?.let(::id)) }.sortedBy { it.sequence }
    val canonical: String
    val hash: String
    val net: Long
    fun entries(): List<PurchaseEntry> = manifest.toList()
    init {
        if (!finalized || revision < 1 || manifest.isEmpty() || manifest.size > 10000 || manifest.size != expectedEntries) reject("INVALID_SOURCE")
        if (manifest.map { it.entryId }.distinct().size != manifest.size || manifest.map { it.sequence }.distinct().size != manifest.size) reject("INVALID_SOURCE")
        manifest.forEach { e ->
            if (e.sequence !in 1..10000 || e.gross < 0 || e.tare < 0 || e.tare > e.gross || e.net != e.gross - e.tare || e.status !in setOf("ACTIVE", "CANCELED") || (e.status == "CANCELED" && e.correctionId == null)) reject("INVALID_SOURCE")
        }
        net = PurchaseMoney.sum(manifest.filter { it.status == "ACTIVE" }.map { it.net })
        canonical = buildJsonObject {
            put("version", "weighing-source-v1"); put("business_id", this@PurchaseSource.businessId)
            put("session_id", this@PurchaseSource.sessionId); put("session_revision", revision)
            put("supplier_id", this@PurchaseSource.supplierId)
            put("entries", JsonArray(manifest.map { e -> JsonArray(listOf(
                JsonPrimitive(e.entryId), nullableId(e.correctionId), JsonPrimitive(e.sequence),
                JsonPrimitive(e.commodityId), JsonPrimitive(e.gradeId), nullableId(e.presetId),
                JsonPrimitive(e.gross), JsonPrimitive(e.tare), JsonPrimitive(e.net), JsonPrimitive(e.status),
            )) }))
        }.toString()
        hash = hash(canonical)
    }
}

class PurchasePrice(versionId: String, val status: String, val rupiahPerKg: Long?, val reason: String = "", val zeroConfirmed: Boolean = false) {
    val versionId = id(versionId)
    init {
        if (status !in setOf("PROVISIONAL", "FINAL")) reject("INVALID_STATE")
        if (status == "FINAL" && rupiahPerKg == null) reject("PRICE_INCOMPLETE")
        if (rupiahPerKg != null && rupiahPerKg < 0) reject("INVALID_AMOUNT")
        if (rupiahPerKg == 0L && (!zeroConfirmed || reason.isBlank())) reject("INVALID_STATE")
    }
}
data class PurchaseSegment(val segmentId: String, val commodityId: String, val gradeId: String, val price: PurchasePrice, val entryIds: List<String>)

class PurchaseReview(
    businessId: String, purchaseId: String, val revision: Long, source: PurchaseSource,
    kind: String, adjustmentId: String?, baseVersionId: String?, segments: List<PurchaseSegment>,
) {
    private val sourceRevision = source.revision
    val canonical: String
    val digest: String
    val total: Long
    val canFinalize: Boolean
    init {
        if (id(businessId) != source.businessId || revision < 1) reject("INVALID_SOURCE")
        if (kind == "BASE_FINAL") {
            if (adjustmentId != null || baseVersionId != null || source.net <= 0) reject("INVALID_STATE")
        } else if (kind == "ADJUSTMENT") {
            if (adjustmentId == null || baseVersionId == null) reject("INVALID_STATE")
            id(adjustmentId); id(baseVersionId)
        } else reject("INVALID_STATE")
        val normalized = segments.map { s -> s.copy(segmentId = id(s.segmentId), commodityId = id(s.commodityId), gradeId = id(s.gradeId), entryIds = s.entryIds.map(::id).sorted()) }.sortedBy { it.segmentId }
        if (normalized.map { it.segmentId }.distinct().size != normalized.size) reject("ASSIGNMENT_INCOMPLETE")
        val entries = source.entries().filter { it.status == "ACTIVE" }.associateBy { it.entryId }
        val used = mutableSetOf<String>()
        val amounts = mutableListOf<Long>()
        val tuples = normalized.map { s ->
            if (s.entryIds.isEmpty()) reject("ASSIGNMENT_INCOMPLETE")
            val price = s.price.rupiahPerKg ?: reject("PRICE_INCOMPLETE")
            val weights = s.entryIds.map { entryId ->
                val e = entries[entryId] ?: reject("ASSIGNMENT_INCOMPLETE")
                if (!used.add(entryId) || e.commodityId != s.commodityId || e.gradeId != s.gradeId) reject("ASSIGNMENT_INCOMPLETE")
                e.net
            }
            val amount = PurchaseMoney.line(weights, price)
            amounts.add(amount.rupiah)
            JsonArray(listOf(JsonPrimitive(s.segmentId), JsonPrimitive(s.commodityId), JsonPrimitive(s.gradeId),
                JsonPrimitive(s.price.versionId), JsonPrimitive(s.price.status), JsonPrimitive(price),
                JsonArray(s.entryIds.map(::JsonPrimitive)), JsonPrimitive(amount.grams), JsonPrimitive(amount.rupiah)))
        }
        if (used.size != entries.size) reject("ASSIGNMENT_INCOMPLETE")
        total = PurchaseMoney.sum(amounts)
        canFinalize = normalized.all { it.price.status == "FINAL" }
        canonical = buildJsonObject {
            put("version", "purchase-review-v1"); put("business_id", id(businessId)); put("purchase_id", id(purchaseId))
            put("reviewed_revision", revision); put("source_hash", source.hash); put("rounding_policy_version", PurchaseMoney.POLICY)
            put("review_kind", kind); put("adjustment_id", nullableId(adjustmentId)); put("base_commercial_version_id", nullableId(baseVersionId))
            put("segments", JsonArray(tuples)); put("subtotal_rupiah", total); put("grand_total_rupiah", total)
        }.toString()
        digest = hash(canonical)
    }
    fun requireFinalization(currentRevision: Long, currentSourceRevision: Long, expectedDigest: String) {
        if (currentRevision != revision) reject("STALE_REVISION")
        if (currentSourceRevision != sourceRevision) reject("SOURCE_CHANGED")
        if (!canFinalize) reject("INVALID_STATE")
        if (digest != expectedDigest) reject("REVIEW_CHANGED")
    }
}

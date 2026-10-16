package id.lame.app.inventory

import kotlinx.serialization.*
import kotlinx.serialization.descriptors.*
import kotlinx.serialization.encoding.*
import kotlinx.serialization.json.*
import java.math.BigInteger
import java.util.UUID

class InventoryFault(val code: String) : IllegalStateException(code)
@OptIn(ExperimentalSerializationApi::class)
val inventoryJson = Json { ignoreUnknownKeys = true; encodeDefaults = true; namingStrategy = JsonNamingStrategy.SnakeCase }
object Grams : KSerializer<Long> {
    override val descriptor = PrimitiveSerialDescriptor("IntegerGrams", PrimitiveKind.LONG)
    override fun serialize(encoder: Encoder, value: Long) = encoder.encodeLong(value)
    override fun deserialize(decoder: Decoder): Long {
        val p = (decoder as JsonDecoder).decodeJsonElement() as? JsonPrimitive ?: throw SerializationException("Integer grams required")
        if (p.isString || !Regex("-?(0|[1-9][0-9]*)").matches(p.content)) throw SerializationException("Integer grams required")
        return p.content.toLongOrNull() ?: throw SerializationException("Gram overflow")
    }
}
fun inventoryId(value: String): String {
    if (!Regex("[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}").matches(value) || UUID.fromString(value) == UUID(0,0)) throw InventoryFault("INVALID_ID")
    return value
}
fun inventoryTime(value: String): Long = try { id.lame.app.purchase.sync.timestampMillis(value) } catch (_: Exception) { throw InventoryFault("INVALID_TIMESTAMP") }
fun inventoryHash(value: String) = java.security.MessageDigest.getInstance("SHA-256").digest(value.toByteArray(Charsets.UTF_8)).joinToString("") { "%02x".format(it.toInt() and 255) }
fun inventoryScope(kind: String) = when(kind) { "SORT" -> "inventory.sort"; "SHRINKAGE" -> "inventory.shrinkage"; else -> throw InventoryFault("INVALID_KIND") }
val inventoryScopes = setOf("inventory.read", "inventory.sort", "inventory.shrinkage")
fun exactGrams(n: BigInteger): Long { if (n < BigInteger.valueOf(Long.MIN_VALUE) || n > BigInteger.valueOf(Long.MAX_VALUE)) throw InventoryFault("QUANTITY_OVERFLOW"); return n.toLong() }
// Indonesian kg entry, no thousands separators/exponents and at most three decimals.
fun parseKg(text: String, zero: Boolean = false): Long {
    val t = text.trim()
    if (!Regex("[0-9]+([,.][0-9]{1,3})?").matches(t) || t.length > 24) throw InventoryFault("INVALID_QUANTITY")
    val parts = t.replace(',', '.').split('.')
    val n = exactGrams(BigInteger(parts[0]) * BigInteger.valueOf(1000) + BigInteger(parts.getOrElse(1) { "" }.padEnd(3,'0')))
    if (n < 0 || (!zero && n == 0L)) throw InventoryFault("INVALID_QUANTITY")
    return n
}
fun inventoryKg(grams: Long): String {
    val n = BigInteger.valueOf(grams); val a = n.abs(); val fraction = (a % BigInteger.valueOf(1000)).toString().padStart(3,'0').trimEnd('0')
    return (if(n.signum()<0) "-" else "") + (a / BigInteger.valueOf(1000)).toString() + (if(fraction.isEmpty()) "" else ",$fraction") + " kg"
}
@Serializable data class InventoryOutput(val gradeId: String, @Serializable(with=Grams::class) val quantityGrams: Long)
@Serializable data class InventoryOperation(val businessId: String, val deviceId: String, val operationId: String, val sourceId: String,
    val kind: String, val commodityId: String, val sourceGradeId: String, @Serializable(with=Grams::class) val inputGrams: Long,
    @Serializable(with=Grams::class) val shrinkageGrams: Long, val outputs: List<InventoryOutput>, val reason: String) {
    fun validate() {
        listOf(businessId,deviceId,operationId,sourceId,commodityId,sourceGradeId).forEach(::inventoryId)
        inventoryScope(kind)
        if(inputGrams<=0 || shrinkageGrams<0 || reason.isBlank() || reason.toByteArray(Charsets.UTF_8).size>500 || '\u0000' in reason) throw InventoryFault("INVALID_QUANTITY_OR_REASON")
        if(kind=="SHRINKAGE") { if(outputs.isNotEmpty() || inputGrams!=shrinkageGrams) throw InventoryFault("MASS_BALANCE"); return }
        if(outputs.size !in 1..100 || outputs.map { it.gradeId }.distinct().size!=outputs.size) throw InventoryFault("INVALID_OUTPUTS")
        val total=outputs.fold(BigInteger.valueOf(shrinkageGrams)) { sum,o -> inventoryId(o.gradeId); if(o.quantityGrams<=0) throw InventoryFault("INVALID_QUANTITY"); sum+BigInteger.valueOf(o.quantityGrams) }
        if(exactGrams(total)!=inputGrams) throw InventoryFault("MASS_BALANCE")
    }
    fun canonical() = copy(outputs=outputs.sortedBy { it.gradeId })
    fun wire() = inventoryJson.encodeToString(canonical())
}
@Serializable data class InventoryReceipt(val operation: InventoryOperation,val actorId: String,val acceptedAt: String) {
    fun validate(expected: InventoryOperation, actor: String) { operation.validate(); inventoryTime(acceptedAt); if(operation.canonical()!=expected.canonical() || actorId!=actor) throw InventoryFault("RECEIPT_MISMATCH") }
}
@Serializable data class InventoryGrant(val businessId: String,val userId: String,val deviceId: String,val role: String,val capabilities: List<String>,val grantExpiresAt: String)
@Serializable data class InventoryCapabilities(val access: InventoryGrant,val cutoverState: String,val policyVersion: String)
data class VerifiedInventoryAccess(val capabilities: InventoryCapabilities,val serverTime: Long)
@Serializable data class InventoryStock(val commodityId: String,val gradeId: String,@Serializable(with=Grams::class) val quantityGrams: Long)
@Serializable data class InventoryStocks(val businessId: String,val observedAt: String,val items: List<InventoryStock>)
@Serializable data class InventoryMovement(val commodityId: String,val gradeId: String,@Serializable(with=Grams::class) val quantityGrams: Long,
    val sourceId: String,val kind: String,val purchaseVersionId: String?=null,val actorId: String,val reason: String,val postedAt: String) {
    fun validate() {
        listOf(commodityId,gradeId,sourceId,actorId).forEach(::inventoryId); purchaseVersionId?.let(::inventoryId); inventoryTime(postedAt)
        if(quantityGrams==0L || kind !in setOf("OPENING","PURCHASE_IN","PURCHASE_ADJUSTMENT","SORT","SHRINKAGE","SALE_OUT") ||
            (kind in setOf("OPENING","PURCHASE_IN") && quantityGrams<0) || (kind in setOf("SHRINKAGE","SALE_OUT") && quantityGrams>0)) throw InventoryFault("INVALID_HISTORY")
    }
}
@Serializable data class InventoryHistoryPage(val businessId: String,val observedAt: String,val items: List<InventoryMovement>,val nextCursor: String)
@Serializable data class InventoryDraftOutput(val gradeId: String="",val kilograms: String="")

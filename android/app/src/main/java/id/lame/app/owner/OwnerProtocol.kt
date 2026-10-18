package id.lame.app.owner

import id.lame.app.purchase.sync.timestampMillis
import kotlinx.serialization.json.*
import java.util.UUID

class OwnerFault(val code: String) : Exception(code)
val ownerJson = Json { ignoreUnknownKeys = false }
val ownerSections = listOf("weighing", "purchases", "sales", "supplier_finance", "inventory", "customer_receivables")
val ownerCodes = mapOf("PURCHASE_SOURCE_CHANGED" to "Timbangan sumber berubah", "PURCHASE_UNFINALIZED" to "Pembelian belum final", "SALE_REVIEW_STALE" to "Review penjualan sudah berubah", "SALE_UNFINALIZED" to "Penjualan belum final")
data class OwnerIdentity(val business: String, val actor: String)
data class OwnerRow(val id: String, val kind: String, val source: String?, val version: String?, val operation: String?,
    val state: String? = null, val numbers: Map<String, Long> = emptyMap(), val grade: String? = null,
    val code: String? = null, val priority: Long = 0, val recorded: String? = null)
data class OwnerSection(val status: String, val rows: List<OwnerRow>? = null)
data class OwnerOverview(val business: String, val snapshot: String, val observed: String,
    val sections: Map<String, OwnerSection>, val attention: List<OwnerRow>) {
    fun attention(source: String?, code: String?) = attention.filter { (source == null || it.kind == source) && (code == null || it.code == code) }
}
private fun requireOwner(ok: Boolean) { if (!ok) throw OwnerFault("INVALID_RESPONSE") }
private fun JsonObject.text(k: String): String { val v = get(k) as? JsonPrimitive; requireOwner(v != null && v.isString); return v!!.content }
private fun JsonObject.number(k: String): Long { val v = get(k) as? JsonPrimitive; requireOwner(v != null && !v.isString && Regex("-?(0|[1-9][0-9]*)").matches(v.content)); return v!!.content.toLongOrNull() ?: throw OwnerFault("INVALID_RESPONSE") }
private fun id(s: String): String { requireOwner(runCatching { UUID.fromString(s).toString() == s }.getOrDefault(false)); return s }
private fun JsonObject.optionalId(k: String) = if (containsKey(k)) id(text(k)) else null
private fun JsonObject.keysExactly(required: Set<String>, optional: Set<String> = emptySet()) { requireOwner(keys.containsAll(required) && (keys - required - optional).isEmpty()) }
fun decodeOwner(raw: String, business: String): OwnerOverview = try {
    val o = ownerJson.parseToJsonElement(raw).jsonObject
    o.keysExactly((ownerSections + listOf("business_id", "snapshot_id", "observed_at", "needs_attention")).toSet())
    requireOwner(id(o.text("business_id")) == business)
    val snapshot = o.text("snapshot_id"); requireOwner(Regex("[0-9]+:[0-9]+:(?:[0-9]+(?:,[0-9]+)*)?").matches(snapshot))
    val observed = o.text("observed_at"); timestampMillis(observed)
    val reference = setOf("business_id", "kind", "id")
    val optional = setOf("source_id", "version_id", "operation_id")
    fun row(v: JsonElement, section: String): OwnerRow {
        val r = v.jsonObject
        requireOwner(id(r.text("business_id")) == business)
        val kind = r.text("kind")
        val numbers = when(section) {
            "weighing", "purchases", "sales" -> setOf("revision", "source_revision", "current_source_revision")
            "supplier_finance" -> setOf("payable_rupiah", "advance_rupiah", "net_rupiah")
            "inventory" -> setOf("grams")
            "customer_receivables" -> setOf("rupiah")
            else -> setOf("priority")
        }
        val activity = section in setOf("weighing", "purchases", "sales")
        val extra = if(activity) setOf("state", "source_changed", "review_stale", "recorded_at") else when(section) { "inventory" -> setOf("grade_id"); "attention" -> setOf("code", "recorded_at"); else -> emptySet() }
        r.keysExactly(reference + numbers + extra, optional + if(activity) setOf("final_rupiah", "accepted_version_id") else emptySet())
        val expected = mapOf("weighing" to "WEIGHING", "purchases" to "PURCHASE", "sales" to "SALE", "supplier_finance" to "SUPPLIER_LEDGER", "inventory" to "INVENTORY_MOVEMENTS", "customer_receivables" to "CUSTOMER_RECEIVABLE_ENTRIES")
        requireOwner(if(section == "attention") kind in setOf("PURCHASE", "SALE") else kind == expected[section])
        val n = numbers.associateWith { r.number(it) }.toMutableMap()
        if(activity) {
            requireOwner(r.text("state") in setOf("DRAFT", "IN_PROGRESS", "REVIEW", "FINALIZED", "CANCELED"))
            listOf("source_changed", "review_stale").forEach { requireOwner(r[it] == JsonPrimitive(true) || r[it] == JsonPrimitive(false)) }
            requireOwner(n.values.all { it >= 0 })
            r["final_rupiah"]?.let { n["final_rupiah"] = r.number("final_rupiah") }
            r.optionalId("accepted_version_id")
        }
        val time = if("recorded_at" in r) r.text("recorded_at").also { timestampMillis(it) } else null
        val code = if(section == "attention") r.text("code").also { requireOwner(it in ownerCodes && it.startsWith(kind + "_") && n["priority"] == if(it in setOf("PURCHASE_SOURCE_CHANGED", "SALE_REVIEW_STALE")) 1L else 2L) } else null
        return OwnerRow(id(r.text("id")), kind, r.optionalId("source_id"), r.optionalId("version_id"), r.optionalId("operation_id"),
            if(activity) r.text("state") else null, n, r.optionalId("grade_id"), code, n["priority"] ?: 0, time)
    }
    val sections = ownerSections.associateWith { key ->
        val s = o.getValue(key).jsonObject; s.keysExactly(setOf("status", "observed_at", "data"))
        val status = s.text("status"); requireOwner(status in setOf("AVAILABLE", "INACTIVE", "ACCESS_REQUIRED"))
        requireOwner(if(status == "ACCESS_REQUIRED") s["observed_at"] == JsonNull else s.text("observed_at") == observed)
        if(status == "AVAILABLE") {
            val rows = s.getValue("data").jsonArray.map { row(it, key) }; requireOwner(rows.size <= 10000)
            requireOwner(rows.distinctBy { it.id to it.grade }.size == rows.size)
            OwnerSection(status, rows)
        } else { requireOwner(s["data"] == JsonNull); OwnerSection(status) }
    }
    val attention = o.getValue("needs_attention").jsonArray.map { row(it, "attention") }
    requireOwner(attention.size <= 20000 && attention.distinctBy { it.kind to it.id }.size == attention.size)
    val references = listOf("purchases", "sales").associateWith { key -> sections.getValue(key).rows.orEmpty().associateBy { it.id } }
    attention.forEach { a ->
        val source = references.getValue(if(a.kind == "PURCHASE") "purchases" else "sales")[a.id]
        requireOwner(source != null && source.source == a.source && source.version == a.version && source.operation == a.operation && source.recorded == a.recorded)
    }
    // Preserve server ordering (including sub-millisecond timestamp precision).
    fun instant(value: String): java.math.BigInteger {
        val fraction = Regex("\\.(\\d+)").find(value)?.groupValues?.get(1).orEmpty().padEnd(9, '0')
        return java.math.BigInteger.valueOf(timestampMillis(value)).multiply(java.math.BigInteger.valueOf(1000000)) + java.math.BigInteger(fraction.takeLast(6))
    }
    val order = compareBy<OwnerRow> { it.priority }.thenBy { instant(it.recorded!!) }.thenBy { it.kind }.thenBy { it.id }.thenBy { it.code }
    requireOwner(attention.zipWithNext().all { (a,b) -> order.compare(a,b) <= 0 })
    OwnerOverview(business, snapshot, observed, sections, attention)
} catch(e: OwnerFault) { throw e } catch(_: Exception) { throw OwnerFault("INVALID_RESPONSE") }

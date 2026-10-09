package id.lame.app.purchase

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

class PurchaseDomainTest {
    private val fixture = Json.parseToJsonElement(checkNotNull(javaClass.classLoader?.getResourceAsStream("golden.json")) { "Shared purchase fixtures missing" }.bufferedReader().use { it.readText() }).jsonObject
    private fun JsonElement.text() = jsonPrimitive.content
    private fun JsonElement.nullableText() = if (this == JsonNull) null else text()
    private fun fault(code: String, block: () -> Unit) {
        try { block(); fail("Expected $code") } catch (e: PurchaseFault) { assertEquals(code, e.code) }
    }
    @Test fun sharedMoneyAndOverflowVectors() {
        fixture.getValue("money").jsonArray.forEach { raw ->
            val v = raw.jsonObject
            val calculate = {
                PurchaseMoney.sum(v.getValue("segments").jsonArray.map { rawSegment ->
                    val s = rawSegment.jsonObject
                    PurchaseMoney.line(s.getValue("grams").jsonArray.map { PurchaseMoney.parse(it.text()) }, PurchaseMoney.parse(s.getValue("price").text())).rupiah
                })
            }
            if ("error" in v) fault(v.getValue("error").text()) { calculate() }
            else assertEquals(v.getValue("id").text(), v.getValue("total").text().toLong(), calculate())
        }
        fixture.getValue("deltas").jsonArray.forEach { raw ->
            val v = raw.jsonObject
            assertEquals(v.getValue("id").text(), v.getValue("delta").text().toLong(), PurchaseMoney.delta(v.getValue("previous").text().toLong(), v.getValue("replacement").text().toLong()))
        }
        fixture.getValue("invalid_tokens").jsonArray.forEach { fault("INVALID_AMOUNT") { PurchaseMoney.parse(it.text()) } }
        fault("AMOUNT_OVERFLOW") { PurchaseMoney.nextRevision(Long.MAX_VALUE) }
        fault("INVALID_AMOUNT") { PurchaseMoney.delta(-1, 0) }
    }
    private fun source(canonical: String): PurchaseSource {
        val v = Json.parseToJsonElement(canonical).jsonObject
        val entries = v.getValue("entries").jsonArray.map { raw ->
            val e = raw.jsonArray
            PurchaseEntry(e[0].text(), e[1].nullableText(), e[2].jsonPrimitive.long, e[3].text(), e[4].text(), e[5].nullableText(), e[6].jsonPrimitive.long, e[7].jsonPrimitive.long, e[8].jsonPrimitive.long, e[9].text())
        }.reversed()
        return PurchaseSource(v.getValue("business_id").text(), v.getValue("session_id").text(), v.getValue("supplier_id").text(), v.getValue("session_revision").jsonPrimitive.long, true, entries.size, entries)
    }
    private fun segments(raw: JsonArray): List<PurchaseSegment> = raw.map { element ->
        val s = element.jsonArray
        PurchaseSegment(s[0].text(), s[1].text(), s[2].text(), PurchasePrice(s[3].text(), s[4].text(), s[5].jsonPrimitive.long, "fixture", true), s[6].jsonArray.map { it.text() })
    }.reversed()
    private fun review(canonical: String, sources: Map<String, PurchaseSource>): PurchaseReview {
        val v = Json.parseToJsonElement(canonical).jsonObject
        return PurchaseReview(v.getValue("business_id").text(), v.getValue("purchase_id").text(), v.getValue("reviewed_revision").jsonPrimitive.long,
            sources.getValue(v.getValue("source_hash").text()), v.getValue("review_kind").text(), v.getValue("adjustment_id").nullableText(), v.getValue("base_commercial_version_id").nullableText(), segments(v.getValue("segments").jsonArray))
    }
    @Test fun sharedCanonicalBytesAndDigests() {
        val sources = mutableMapOf<String, PurchaseSource>()
        fixture.getValue("hashes").jsonArray.forEach { raw ->
            val v = raw.jsonObject; val canonical = v.getValue("canonical").text(); val expectedHash = v.getValue("sha256").text()
            if (v.getValue("id").text().startsWith("S")) {
                val s = source(canonical); assertEquals(canonical, s.canonical); assertEquals(expectedHash, s.hash); sources[s.hash] = s
            } else {
                val r = review(canonical, sources); assertEquals(canonical, r.canonical); assertEquals(expectedHash, r.digest)
                if (v.getValue("id").text() == "R2") {
                    assertFalse(r.canFinalize); fault("INVALID_STATE") { r.requireFinalization(11, 7, r.digest) }
                } else assertTrue(r.canFinalize)
            }
        }
    }
    @Test fun sharedPriceStateVectors() {
        val hashes = fixture.getValue("hashes").jsonArray
        val original = source(hashes[0].jsonObject.getValue("canonical").text())
        val source = PurchaseSource(original.businessId, original.sessionId, original.supplierId, 7, true, 1,
            listOf(original.entries()[0].copy(gross = 1000, tare = 0, net = 1000)))
        val template = segments(Json.parseToJsonElement(hashes[2].jsonObject.getValue("canonical").text()).jsonObject.getValue("segments").jsonArray).last()
        fixture.getValue("price_cases").jsonArray.forEach { raw ->
            val v = raw.jsonObject
            val createPrice = { PurchasePrice(template.price.versionId, v.getValue("status").text(), v.getValue("price").nullableText()?.toLong(), v.getValue("reason").text(), v.getValue("confirmed").text() == "true") }
            if ("price_error" in v) fault(v.getValue("price_error").text()) { createPrice() }
            else {
                val price = createPrice()
                val createReview = { PurchaseReview(source.businessId, "00000000-0000-4000-8000-000000000009", 9, source, "BASE_FINAL", null, null, listOf(template.copy(price = price))) }
                if ("review_error" in v) fault(v.getValue("review_error").text()) { createReview() }
                else {
                    val review = createReview()
                    assertEquals(v.getValue("total").text().toLong(), review.total)
                    if ("finalize_error" in v) fault(v.getValue("finalize_error").text()) { review.requireFinalization(9, 7, review.digest) }
                    else review.requireFinalization(9, 7, review.digest)
                }
            }
        }
        assertEquals(0L, PurchaseMoney.delta(PurchaseMoney.line(listOf(100), 6).rupiah, PurchaseMoney.line(listOf(200), 6).rupiah))
    }
    @Test fun rejectPartialSourceAndInvalidPrices() {
        val s = source(fixture.getValue("hashes").jsonArray.first().jsonObject.getValue("canonical").text())
        fault("INVALID_SOURCE") { PurchaseSource(s.businessId, s.sessionId, s.supplierId, s.revision, true, 2, s.entries().take(1)) }
        fault("INVALID_SOURCE") { PurchaseSource(s.businessId, s.sessionId, s.supplierId, s.revision, true, 2, listOf(s.entries()[0], s.entries()[0])) }
        val id = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
        fault("INVALID_STATE") { PurchasePrice(id, "FINAL", 0) }
        fault("PRICE_INCOMPLETE") { PurchasePrice(id, "FINAL", null) }
        val p = PurchasePrice(id.uppercase(), "FINAL", 0, "free", true)
        assertEquals(id, p.versionId)
    }
    @Test fun rejectMissingMembershipWrongTenantAndStaleReview() {
        val hashes = fixture.getValue("hashes").jsonArray
        val s = source(hashes[0].jsonObject.getValue("canonical").text())
        val canonical = hashes[2].jsonObject.getValue("canonical").text()
        val r = review(canonical, mapOf(s.hash to s))
        fault("STALE_REVISION") { r.requireFinalization(10, 7, r.digest) }
        fault("SOURCE_CHANGED") { r.requireFinalization(9, 8, r.digest) }
        fault("REVIEW_CHANGED") { r.requireFinalization(9, 7, "wrong") }
        r.requireFinalization(9, 7, r.digest)
        val v = Json.parseToJsonElement(canonical).jsonObject
        fault("ASSIGNMENT_INCOMPLETE") { PurchaseReview(s.businessId, v.getValue("purchase_id").text(), 9, s, "BASE_FINAL", null, null, segments(v.getValue("segments").jsonArray).take(1)) }
        fault("INVALID_SOURCE") { PurchaseReview("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", v.getValue("purchase_id").text(), 9, s, "BASE_FINAL", null, null, segments(v.getValue("segments").jsonArray)) }
    }
}

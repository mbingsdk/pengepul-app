package id.lame.app.purchase

import id.lame.app.purchase.sync.*
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test

class PurchaseProtocolTest {
    @Test fun wirePreservesLargeIntegersNullAndGoEscaping() {
        val payload = PurchasePayload(sourceVersionId = "source", expectedSourceRevision = 7,
            unitPriceRupiahPerKg = JsonPrimitive(Long.MAX_VALUE), reason = "<Lame> & \u2028\u2029")
        val op = PurchaseOperation("op", "business", "device", "purchase", 2, "purchase.price.set", "2026-10-11T01:02:03Z", payload)
        val wire = op.wire()
        assertTrue(wire.contains("\"unit_price_rupiah_per_kg\":9223372036854775807"))
        assertTrue(wire.contains("\\u003cLame\\u003e \\u0026 \\u2028\\u2029"))
        assertFalse(wire.contains("predecessor_price_version_id"))
        assertFalse(wire.contains("zero_price_confirmed"))
        assertTrue(op.copy(payload = payload.copy(unitPriceRupiahPerKg = JsonNull)).wire().contains("\"unit_price_rupiah_per_kg\":null"))
        assertEquals(op, purchaseJson.decodeFromString<PurchaseOperation>(wire))
    }
    @Test fun parsesServerNanosecondsWithoutLosingGrantBoundary() {
        assertEquals(timestampMillis("2026-10-11T01:02:03.123Z"), timestampMillis("2026-10-11T09:02:03.123+08:00"))
        assertEquals(timestampMillis("2026-10-11T01:02:03.123Z"), timestampMillis("2026-10-11T01:02:03.123999999Z"))
        assertEquals(123L, timestampMillis("2026-10-11T01:02:03.123Z") - timestampMillis("2026-10-11T01:02:03Z"))
    }
}

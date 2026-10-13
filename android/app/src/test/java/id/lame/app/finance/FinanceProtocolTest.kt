package id.lame.app.finance

import kotlinx.serialization.SerializationException
import org.junit.Assert.*
import org.junit.Test

class FinanceProtocolTest {
    @Test fun signedPositionsAndExactArithmetic() {
        val p = FinancePosition(8659700, 0, 8659700)
        val paid = FinancePosition.apply(p, "PAYMENT", 2000000)
        val advance = FinancePosition.apply(paid, "ADVANCE", 1000000)
        assertEquals(FinancePosition(6059700, 400000, 5659700), FinancePosition.apply(advance, "ADVANCE_APPLICATION", 600000))
        assertEquals(FinancePosition(-1, 0, -1), FinancePosition.apply(FinancePosition(0, 0, 0), "PAYMENT", 1))
        assertEquals(FinancePosition(Long.MIN_VALUE, 0, Long.MIN_VALUE), FinancePosition.apply(FinancePosition(-Long.MAX_VALUE, 0, -Long.MAX_VALUE), "PAYMENT", 1))
    }
    @Test fun overflowAndInsufficientAdvanceReject() {
        for ((p, kind, amount) in listOf(Triple(FinancePosition(Long.MIN_VALUE, 0, Long.MIN_VALUE), "PAYMENT", 1L), Triple(FinancePosition(0, Long.MAX_VALUE, -Long.MAX_VALUE), "ADVANCE", 1L), Triple(FinancePosition(100, 20, 80), "ADVANCE_APPLICATION", 21L))) {
            try { FinancePosition.apply(p, kind, amount); fail("Expected rejection") } catch (_: FinanceFault) { }
        }
    }
    @Test fun wireMoneyNeverCoercesFractionsQuotesOrOverflow() {
        assertEquals(9007199254740993L, financeJson.decodeFromString(Rupiah, "9007199254740993"))
        assertEquals(Long.MAX_VALUE, financeJson.decodeFromString(Rupiah, Long.MAX_VALUE.toString()))
        assertEquals(Long.MIN_VALUE, financeJson.decodeFromString(Rupiah, Long.MIN_VALUE.toString()))
        for (s in listOf("1.0", "1e3", "\"100\"", "null", "9223372036854775808")) {
            try { financeJson.decodeFromString(Rupiah, s); fail("Accepted $s") } catch (_: SerializationException) { }
        }
    }
    @Test fun receiptMatchesIntentNotOldBalancePrediction() {
        val id = "11111111-1111-4111-8111-111111111111"
        val op = FinanceOperation(id, id, id, id, id, "PAYMENT", 20, reason = "Paid", occurredAt = "2026-10-13T00:00:00.000Z")
        FinanceReceipt(op.copy(occurredAt = "2026-10-13T00:00:00Z"), id, "2026-10-13T00:00:01Z", FinancePosition(-100, 20, -120)).validate(op, id)
        try { FinanceReceipt(op.copy(amountRupiah = 21), id, "2026-10-13T00:00:01Z", FinancePosition(0, 0, 0)).validate(op, id); fail("Mismatch") } catch (_: FinanceFault) { }
    }
}

package id.lame.app.finance

import id.lame.app.finance.data.*
import id.lame.app.finance.ui.*
import org.junit.Assert.*
import org.junit.Test

class FinancePresentationTest {
    @Test fun integerInputRejectsOverflowAndFraction() {
        assertEquals(Long.MAX_VALUE, financeAmount("9223372036854775807"))
        assertEquals(9007199254740993L, financeAmount("9007199254740993"))
        for (bad in listOf("", "0", "-1", "1.5", "1,5", "1e3", "9223372036854775808")) {
            try { financeAmount(bad); fail(bad) } catch (_: FinanceFault) { }
        }
    }
    @Test fun creditNeedsExplicitConfirmationIncludingUnknownAndPending() {
        val d = FinanceDraft("b", "o", "s", "supplier", "PAYMENT", "200")
        val p = FinancePositionCache("b", "supplier", 1000, 0, 1000, 1)
        assertFalse(paymentNeedsCreditConfirmation(d, p, false))
        assertTrue(paymentNeedsCreditConfirmation(d, p.copy(payable = -1), false))
        assertTrue(paymentNeedsCreditConfirmation(d.copy(amount = "1001"), p, false))
        assertTrue(paymentNeedsCreditConfirmation(d, null, false))
        assertTrue(paymentNeedsCreditConfirmation(d, p, true))
        assertEquals("Menunggu kepastian server", financeStatus("UNKNOWN"))
        assertEquals("Penyesuaian pembelian", financeKind("PURCHASE_ADJUSTMENT"))
    }
}

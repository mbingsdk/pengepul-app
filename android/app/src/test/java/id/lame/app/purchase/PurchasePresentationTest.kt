package id.lame.app.purchase

import id.lame.app.purchase.ui.packageRange
import id.lame.app.purchase.ui.purchaseProblem
import id.lame.app.purchase.ui.purchaseStatus
import org.junit.Assert.*
import org.junit.Test

class PurchasePresentationTest {
    @Test fun rangesAreBoundedDeduplicatedAndNeverCrossCategory() {
        val eligible = mapOf(1L to "a", 2L to "b", 3L to "c", 5L to "e")
        assertEquals(listOf("a", "b", "c", "e"), packageRange("1-3,2,5", eligible))
        for (input in listOf("", "0", "1-5", "3-1", "1-10001", "1-2-3", "1.5", "9223372036854775807")) {
            try { packageRange(input, eligible); fail(input) } catch (e: PurchaseFault) { assertEquals("INVALID_RANGE", e.code) }
        }
    }
    @Test fun statusesDoNotCallLocalFinalizationServerAcceptance() {
        assertTrue(purchaseStatus("FINALIZED", "PENDING").contains("belum terkirim"))
        assertTrue(purchaseStatus("FINALIZED", "SYNCED").contains("diterima server"))
        assertEquals("Perlu diperiksa", purchaseStatus("FINALIZED", "CONFLICT"))
        assertEquals("Akses perlu diperbarui", purchaseStatus("FINALIZED", "ACCESS_REQUIRED"))
        assertTrue(purchaseProblem("INCOMPLETE_SOURCE").contains("Unduh saat online"))
        assertTrue(purchaseProblem("SOURCE_CHANGED").contains("perbedaannya"))
    }
}

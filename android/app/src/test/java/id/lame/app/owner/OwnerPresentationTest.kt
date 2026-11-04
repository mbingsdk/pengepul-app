package id.lame.app.owner

import org.junit.Assert.*
import org.junit.Test

class OwnerPresentationTest {
    private fun row(amount: Long, state: String = "FINALIZED") = OwnerRow("id", "PURCHASE", null, null, null,
        state = state, numbers = mapOf("final_rupiah" to amount))

    @Test fun totalsAreExactAndPendingNeverBecomesFinal() {
        val section = OwnerSection("AVAILABLE", listOf(row(1005), row(-7), row(999, "REVIEW")))
        assertEquals(998L, ownerSnapshotTotal(section, "final_rupiah", true))
        assertEquals(0L, ownerSnapshotTotal(OwnerSection("AVAILABLE", emptyList()), "final_rupiah"))
    }

    @Test fun missingUnauthorizedAndOverflowNeverBecomeZero() {
        for (status in listOf("ACCESS_REQUIRED", "INACTIVE", "UNKNOWN"))
            assertNull(ownerSnapshotTotal(OwnerSection(status, listOf(row(500))), "final_rupiah"))
        assertNull(ownerSnapshotTotal(OwnerSection("AVAILABLE", listOf(row(1))), "missing"))
        assertNull(ownerSnapshotTotal(OwnerSection("AVAILABLE", listOf(row(Long.MAX_VALUE), row(1))), "final_rupiah"))
        assertNull(ownerSnapshotTotal(OwnerSection("AVAILABLE", listOf(row(Long.MIN_VALUE), row(-1))), "final_rupiah"))
    }
}

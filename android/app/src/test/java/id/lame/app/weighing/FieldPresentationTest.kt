package id.lame.app.weighing

import id.lame.app.weighing.data.OutboxOperation
import id.lame.app.weighing.ui.FieldState
import id.lame.app.weighing.ui.fieldSyncLabel
import id.lame.app.ui.designsystem.LameColors
import androidx.compose.ui.graphics.Color
import org.junit.Assert.*
import org.junit.Test
import kotlin.math.pow

class FieldPresentationTest {
    @Test fun pendingUnknownAndOfflineNeverClaimServerAcceptance() {
        fun state(value: String) = FieldState(outbox = listOf(OutboxOperation(businessId = "b", operationId = "op", aggregateId = "session", payload = "{}", state = value)))
        assertEquals("Data tersinkron", fieldSyncLabel(state("ACKNOWLEDGED"), false))
        assertEquals("Offline · siap mencatat di HP", fieldSyncLabel(state("ACKNOWLEDGED"), true))
        for (value in listOf("PENDING", "UNKNOWN", "SENDING")) {
            assertTrue(fieldSyncLabel(state(value), true).contains("Offline"))
            assertTrue(fieldSyncLabel(state(value), true).contains("menunggu"))
        }
        assertEquals("Akses perlu dihubungkan ulang", fieldSyncLabel(state("ACCESS_REQUIRED"), true))
        assertTrue(fieldSyncLabel(state("CONFLICT"), false).contains("perlu diperiksa"))
    }
    @Test fun primaryAndCriticalStatusRemainReadableWithoutDepth() {
        fun luminance(c: Color): Double {
            fun linear(n: Float): Double = if (n <= .04045f) n / 12.92 else ((n + .055) / 1.055).pow(2.4)
            return .2126 * linear(c.red) + .7152 * linear(c.green) + .0722 * linear(c.blue)
        }
        for ((fg, bg) in listOf(LameColors.onBrand to LameColors.brand, LameColors.warningText to LameColors.warningSoft, LameColors.textPrimary to LameColors.canvas)) {
            val a = luminance(fg); val b = luminance(bg)
            assertTrue((maxOf(a, b) + .05) / (minOf(a, b) + .05) >= 4.5)
        }
    }
}

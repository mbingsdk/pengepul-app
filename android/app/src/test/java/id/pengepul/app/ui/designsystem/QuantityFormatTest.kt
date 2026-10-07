package id.pengepul.app.ui.designsystem

import org.junit.Assert.assertEquals
import org.junit.Test
import java.util.Locale

class QuantityFormatTest {
    @Test fun `rupiah retains every integer digit including long boundaries`() {
        assertEquals("Rp 2.170.200", formatMoney(2170200))
        assertEquals("Rp 0", formatMoney(0))
        assertEquals("Rp -9.223.372.036.854.775.808", formatMoney(Long.MIN_VALUE))
        assertEquals("Rp 9.223.372.036.854.775.807", formatMoney(Long.MAX_VALUE))
    }
    @Test fun `grams use exact kilograms with no rounding or lost precision`() {
        assertEquals("51,4 kg", formatWeight(51400))
        assertEquals("0,001 kg", formatWeight(1))
        assertEquals("-0,001 kg", formatWeight(-1))
        assertEquals("0 kg", formatWeight(0))
        assertEquals("-9.223.372.036.854.775,808 kg", formatWeight(Long.MIN_VALUE))
        assertEquals("9.223.372.036.854.775,807 kg", formatWeight(Long.MAX_VALUE))
    }
    @Test fun `Indonesian formatting is independent from device locale`() {
        val previous = Locale.getDefault()
        try {
            Locale.setDefault(Locale.US)
            assertEquals("Rp 1.234", formatMoney(1234))
            assertEquals("1,234 kg", formatWeight(1234))
        } finally { Locale.setDefault(previous) }
    }
}

package id.pengepul.app.ui.designsystem

import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import java.math.BigDecimal
import java.text.DecimalFormat
import java.text.DecimalFormatSymbols
import java.util.Locale

private fun numberFormat(pattern: String) = DecimalFormat(pattern, DecimalFormatSymbols(Locale.forLanguageTag("id-ID")))

// Presentation only. Decimal conversion is exact even at Long.MIN_VALUE / MAX_VALUE.
fun formatMoney(rupiah: Long): String = "Rp " + numberFormat("#,##0").format(rupiah)
fun formatWeight(grams: Long): String = numberFormat("#,##0.###").format(BigDecimal.valueOf(grams, 3)) + " kg"

@Composable
fun MoneyText(rupiah: Long, modifier: Modifier = Modifier) {
    Text(formatMoney(rupiah), modifier, style = LameTypography.numericTable)
}

@Composable
fun WeightText(grams: Long, modifier: Modifier = Modifier) {
    Text(formatWeight(grams), modifier, style = LameTypography.numericTable)
}

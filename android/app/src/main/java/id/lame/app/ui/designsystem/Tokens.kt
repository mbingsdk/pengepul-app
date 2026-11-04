package id.lame.app.ui.designsystem

import androidx.compose.material3.Typography
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

object LameColors {
    val canvas = Color(0xFFF4F6F8)
    val surface = Color(0xFFFFFFFF)
    val surfaceSoft = Color(0xFFEEF1F5)
    val textPrimary = Color(0xFF2C2C2C)
    val textSecondary = Color(0xFF5F6670)
    val textMuted = Color(0xFF7C8591) // Decorative only; not small text.
    val border = Color(0xFFDDE3EA)
    val controlBorder = textSecondary
    val shadowSoft = Color(0xFFD1D9E6)
    val highlight = surface
    val brand = Color(0xFFBF3D3D)
    val accent = Color(0xFFEB5757)
    val brandPressed = Color(0xFFAD3535)
    val brandSoft = Color(0xFFF9E6E6)
    val onBrand = Color.White
    val success = Color(0xFF2E7D5B)
    val successText = Color(0xFF246447)
    val successSoft = Color(0xFFE8F5EF)
    val warning = Color(0xFF9A6700)
    val warningText = Color(0xFF805500)
    val warningSoft = Color(0xFFFFF4D6)
    val danger = Color(0xFFB42318)
    val dangerSoft = Color(0xFFFDECEA)
    val info = Color(0xFF315E9E)
    val infoSoft = Color(0xFFEAF1FB)
}

object LameSpacing {
    val xs = 4.dp
    val small = 8.dp
    val compact = 12.dp
    val medium = 16.dp
    val comfortable = 20.dp
    val large = 24.dp
    val xl = 32.dp
    val xxl = 40.dp
    val section = 48.dp
}

object LameRadius {
    const val pillPercent = 50
    val key = 12.dp
    val small = 16.dp
    val medium = 20.dp
    val large = 24.dp
}

object LameMotion {
    const val fast = 120
    const val normal = 180
    const val slow = 220
}

object LameElevation {
    val none = 0.dp
    val low = 1.dp
    val soft = 2.dp
    val overlay = 6.dp
    val blur = 8.dp
    val offset = 3.dp
}

object LameSize {
    val selectorIcon = 16.dp
    val touch = 48.dp
    val primaryTouch = 56.dp
    val icon = 24.dp
    val stroke = 1.dp
    val focusStroke = 2.dp
    val indicator = 3.dp
    val wordmark = 220.dp
    val headerBrand = 104.dp
    val navigationItem = 104.dp // Minimum labeled width in scrollable large-font navigation.
    val content = 560.dp
}

object LameTypography {
    private fun style(size: Int, height: Int, weight: FontWeight = FontWeight.Normal) =
        TextStyle(fontFamily = FontFamily.SansSerif, fontSize = size.sp, lineHeight = height.sp, fontWeight = weight)
    val titleLarge = style(28, 36, FontWeight.Bold)
    val titleMedium = style(20, 28, FontWeight.Medium)
    val workspaceTitle = style(23, 30, FontWeight.SemiBold)
    val amount = style(32, 40, FontWeight.SemiBold).copy(fontFeatureSettings = "tnum")
    val body = style(16, 24)
    val label = style(14, 20, FontWeight.Medium)
    val caption = style(12, 18)
    val numericHero = style(48, 56, FontWeight.SemiBold).copy(fontFeatureSettings = "tnum")
    val weighingDisplay = style(66, 74, FontWeight.SemiBold).copy(fontFeatureSettings = "tnum")
    val numericTable = body.copy(fontFeatureSettings = "tnum")
    val monoMeta = caption.copy(fontFamily = FontFamily.Monospace)
    val material = Typography(
        headlineLarge = titleLarge, headlineMedium = titleLarge, headlineSmall = titleMedium,
        titleLarge = titleLarge, titleMedium = titleMedium, titleSmall = label,
        bodyLarge = body, bodyMedium = body, bodySmall = caption,
        labelLarge = label, labelMedium = label, labelSmall = caption,
    )
}

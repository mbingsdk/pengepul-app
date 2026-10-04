package id.pengepul.app.ui

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp

object Spacing {
    val small = 8.dp
    val medium = 16.dp
    val large = 24.dp
}

private val Colors = lightColorScheme(
    primary = Color(0xFF245C44),
    onPrimary = Color.White,
    background = Color(0xFFFAFBF9),
    surface = Color(0xFFFAFBF9),
    onSurface = Color(0xFF202722),
    onBackground = Color(0xFF202722),
)

@Composable
fun PengepulTheme(content: @Composable () -> Unit) {
    MaterialTheme(colorScheme = Colors, content = content)
}

package id.pengepul.app.ui.designsystem

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable

private val colors = lightColorScheme(
    primary = LameColors.brand, onPrimary = LameColors.onBrand,
    primaryContainer = LameColors.brandSoft, onPrimaryContainer = LameColors.textPrimary,
    secondary = LameColors.textSecondary, onSecondary = LameColors.surface,
    secondaryContainer = LameColors.surfaceSoft, onSecondaryContainer = LameColors.textPrimary,
    tertiary = LameColors.info, onTertiary = LameColors.surface,
    background = LameColors.canvas, onBackground = LameColors.textPrimary,
    surface = LameColors.surface, onSurface = LameColors.textPrimary,
    surfaceVariant = LameColors.surfaceSoft, onSurfaceVariant = LameColors.textSecondary,
    surfaceTint = LameColors.surface, outline = LameColors.controlBorder, outlineVariant = LameColors.border,
    error = LameColors.danger, onError = LameColors.surface,
    errorContainer = LameColors.dangerSoft, onErrorContainer = LameColors.danger,
)

@Composable
fun LameTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = colors,
        typography = LameTypography.material,
        shapes = Shapes(
            extraSmall = RoundedCornerShape(LameRadius.small),
            small = RoundedCornerShape(LameRadius.small),
            medium = RoundedCornerShape(LameRadius.medium),
            large = RoundedCornerShape(LameRadius.large),
            extraLarge = RoundedCornerShape(LameRadius.large),
        ),
        content = content,
    )
}

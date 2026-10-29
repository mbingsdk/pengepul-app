package id.lame.app.ui.designsystem

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.dropShadow
import androidx.compose.ui.draw.innerShadow
import androidx.compose.ui.graphics.shadow.Shadow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.DpOffset

// Restrained Lame v2 depth. Borders and contrast remain readable without shadows.
fun Modifier.lameRaised(radius: Dp = LameRadius.medium): Modifier {
    val shape = RoundedCornerShape(radius)
    return dropShadow(shape, Shadow(radius = LameElevation.blur, color = LameColors.shadowSoft.copy(alpha = .6f), offset = DpOffset(LameElevation.offset, LameElevation.offset)))
        .dropShadow(shape, Shadow(radius = LameElevation.blur, color = LameColors.highlight.copy(alpha = .45f), offset = DpOffset(-LameElevation.offset, -LameElevation.offset)))
}

fun Modifier.lameInset(radius: Dp = LameRadius.small): Modifier {
    val shape = RoundedCornerShape(radius)
    return innerShadow(shape, Shadow(radius = LameElevation.soft, color = LameColors.shadowSoft.copy(alpha = .65f), offset = DpOffset(LameElevation.soft, LameElevation.soft)))
        .innerShadow(shape, Shadow(radius = LameElevation.soft, color = LameColors.highlight, offset = DpOffset(-LameElevation.soft, -LameElevation.soft)))
}

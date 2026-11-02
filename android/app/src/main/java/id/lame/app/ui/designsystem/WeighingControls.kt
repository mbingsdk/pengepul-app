package id.lame.app.ui.designsystem

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign

/** Text entry only. The existing weighing domain remains responsible for parsing grams. */
@Composable
fun LameWeightDisplay(
    value: String,
    onValueChange: (String) -> Unit,
    enabled: Boolean,
    systemKeyboard: Boolean,
    modifier: Modifier = Modifier,
) {
    Column(modifier, horizontalAlignment = Alignment.CenterHorizontally) {
        Text("Berat bruto (kg)", style = LameTypography.caption, color = LameColors.textSecondary)
        BasicTextField(
            value, onValueChange,
            Modifier.fillMaxWidth().heightIn(min = LameSize.primaryTouch)
                .semantics { contentDescription = "Berat bruto (kg)" },
            enabled = enabled, singleLine = true,
            textStyle = LameTypography.weighingDisplay.copy(color = LameColors.textPrimary, textAlign = TextAlign.Center),
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal, showKeyboardOnFocus = systemKeyboard),
            cursorBrush = SolidColor(LameColors.brand),
            decorationBox = { input ->
                Box(contentAlignment = Alignment.Center) {
                    if (value.isEmpty()) Text("0,000", style = LameTypography.weighingDisplay, color = LameColors.textSecondary)
                    input()
                }
            },
        )
    }
}

/** A native, stable 3-column keypad; hardware and accessibility text editing remain available. */
@Composable
fun LameWeightKeypad(onKey: (String) -> Unit, enabled: Boolean, modifier: Modifier = Modifier) {
    Column(modifier, verticalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
        listOf(listOf("1", "2", "3"), listOf("4", "5", "6"), listOf("7", "8", "9"), listOf(",", "0", "Hapus")).forEach { keys ->
            Row(horizontalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
                keys.forEach { key ->
                    Surface(
                        onClick = { onKey(key) }, enabled = enabled,
                        modifier = Modifier.weight(1f).heightIn(min = LameSize.touch).lameRaised(LameRadius.small),
                        color = LameColors.canvas, shape = RoundedCornerShape(LameRadius.small),
                        border = BorderStroke(LameSize.stroke, LameColors.highlight),
                    ) {
                        Box(Modifier.padding(LameSpacing.small), contentAlignment = Alignment.Center) {
                            Text(key, style = if (key == "Hapus") LameTypography.label else LameTypography.titleMedium)
                        }
                    }
                }
            }
        }
    }
}

@Composable
fun LameInsetSelector(label: String, value: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true) {
    Column(modifier, verticalArrangement = Arrangement.spacedBy(LameSpacing.xs)) {
        Text(label, style = LameTypography.caption, color = LameColors.textSecondary)
        Surface(onClick = onClick, enabled = enabled,
            modifier = Modifier.fillMaxWidth().lameInset(), color = LameColors.canvas,
            shape = RoundedCornerShape(LameRadius.small), border = BorderStroke(LameSize.stroke, LameColors.border)) {
            Row(Modifier.heightIn(min = LameSize.touch).padding(LameSpacing.compact),
                verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
                Text(value, Modifier.weight(1f), style = LameTypography.label)
                Icon(LameIcons.next, null, Modifier.size(LameSize.selectorIcon), tint = LameColors.textSecondary)
            }
        }
    }
}

package id.lame.app.ui.designsystem

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics

/** A compact destination, with a full touch target and a label outside its raised plate. */
@Composable
fun LameQuickAction(label: String, icon: ImageVector, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true) {
    Column(modifier, horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
        Surface(onClick, enabled = enabled, modifier = Modifier.size(LameSize.primaryTouch).lameRaised(LameRadius.small),
            shape = RoundedCornerShape(LameRadius.small), color = LameColors.canvas,
            border = BorderStroke(LameSize.stroke, LameColors.highlight)) {
            Box(contentAlignment = Alignment.Center) {
                Icon(icon, label, Modifier.size(LameSize.icon), tint = if (enabled) LameColors.brand else LameColors.textMuted)
            }
        }
        Text(label, style = LameTypography.caption, textAlign = TextAlign.Center,
            color = if (enabled) LameColors.textPrimary else LameColors.textSecondary)
    }
}

/** A single focal panel. Its figures and meaning must come from the caller's authorized source. */
@Composable
fun LameSummaryPanel(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    Surface(modifier, shape = RoundedCornerShape(LameRadius.medium), color = LameColors.brand, contentColor = LameColors.onBrand) {
        Column(Modifier.padding(LameSpacing.comfortable), verticalArrangement = Arrangement.spacedBy(LameSpacing.medium), content = content)
    }
}

/** A separate sheet avoids nested scrolling under an open form keyboard. */
@Composable
fun LameCatalogChoice(label: String, options: List<Pair<String, String>>, selected: String,
    enabled: Boolean, onSelect: (String) -> Unit, modifier: Modifier = Modifier) {
    var expanded by rememberSaveable(label) { mutableStateOf(false) }
    val keyboard = LocalSoftwareKeyboardController.current
    val focus = LocalFocusManager.current
    LameInsetSelector(label, options.find { it.first == selected }?.second ?: "Pilih $label",
        { focus.clearFocus(); keyboard?.hide(); expanded = true }, modifier, enabled)
    if (expanded && enabled) {
        LameSheet("Pilih $label", { expanded = false }) {
            if (options.isEmpty()) Text("Belum ada pilihan tersedia", style = LameTypography.caption)
            options.forEach { (id, name) ->
                LameActionRow(name, { expanded = false; onSelect(id) }, detail = if (id == selected) "Terpilih" else null)
            }
        }
    }
}

/** Underlined sections keep navigation separate from transactional actions. */
@Composable
fun LameSectionTabs(items: List<Pair<String, String>>, selected: String, onSelect: (String) -> Unit, modifier: Modifier = Modifier) {
    FlowRow(modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
        items.forEach { (id, label) ->
            Column {
                TextButton({ onSelect(id) }, modifier = Modifier.semantics { role = Role.Tab; this.selected = id == selected }, colors = ButtonDefaults.textButtonColors(
                    contentColor = if (id == selected) LameColors.brand else LameColors.textSecondary)) { Text(label) }
                if (id == selected) HorizontalDivider(Modifier.width(LameSize.touch), color = LameColors.brand, thickness = LameSize.indicator)
            }
        }
    }
}

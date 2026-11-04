package id.lame.app.ui.designsystem

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics

/** Flat, structured navigation for dense operational lists; depth belongs to summaries. */
@Composable
fun LameActionRow(title: String, onClick: () -> Unit, modifier: Modifier = Modifier,
    detail: String? = null, enabled: Boolean = true, icon: ImageVector? = null, value: String? = null) {
    Column(modifier.fillMaxWidth()) {
        Row(Modifier.fillMaxWidth().heightIn(min = LameSize.touch)
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .padding(vertical = LameSpacing.compact), verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(LameSpacing.compact)) {
            icon?.let { Icon(it, null, Modifier.size(LameSize.icon), tint = LameColors.brand) }
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(LameSpacing.xs)) {
                Text(title, style = LameTypography.label,
                    color = if (enabled) LameColors.textPrimary else LameColors.textSecondary)
                value?.let { Text(it, style = LameTypography.titleMedium.copy(fontFeatureSettings = "tnum")) }
                detail?.let { Text(it, style = LameTypography.caption, color = LameColors.textSecondary) }
            }
            Icon(LameIcons.next, null, Modifier.size(LameSize.icon), tint = LameColors.textSecondary)
        }
        HorizontalDivider(color = LameColors.border)
    }
}

/** Values stack instead of squeezing long signed Rupiah amounts beside labels. */
@Composable
fun LameValue(label: String, value: String, modifier: Modifier = Modifier) {
    Column(modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(LameSpacing.xs)) {
        Text(label, style = LameTypography.label, color = LameColors.textSecondary)
        Text(value, style = LameTypography.titleLarge.copy(fontFeatureSettings = "tnum"))
    }
}

@Composable
fun LameSectionHeading(title: String, modifier: Modifier = Modifier) {
    Text(title, modifier.padding(top = LameSpacing.small).semantics { heading() }, style = LameTypography.titleMedium)
}

@Composable
fun LameModuleBar(title: String, back: () -> Unit, access: (() -> Unit)? = null) {
    Surface(color = LameColors.canvas) {
        Column {
        Row(Modifier.fillMaxWidth().statusBarsPadding().padding(horizontal = LameSpacing.comfortable, vertical = LameSpacing.small),
            verticalAlignment = Alignment.CenterVertically) {
            IconButton(back, Modifier.lameRaised(LameRadius.key)) { Icon(LameIcons.back, "Kembali", Modifier.size(LameSize.icon)) }
            Text(title, Modifier.weight(1f).padding(horizontal = LameSpacing.compact), style = LameTypography.label)
            access?.let { TextButton(it) { Text("Akses") } }
        }
        HorizontalDivider(color = LameColors.border)
        }
    }
}

/** One operational sheet: fixed heading/actions, bounded body, IME-safe scroll. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LameSheet(title: String, dismiss: () -> Unit, modifier: Modifier = Modifier,
    actions: @Composable ColumnScope.() -> Unit = {}, content: @Composable ColumnScope.() -> Unit) {
    ModalBottomSheet(onDismissRequest = dismiss,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        containerColor = LameColors.canvas, sheetMaxWidth = LameSize.content,
        shape = RoundedCornerShape(topStart = LameRadius.large, topEnd = LameRadius.large)) {
        BoxWithConstraints(modifier.fillMaxWidth().imePadding()) {
            Column(Modifier.fillMaxWidth().heightIn(max = maxHeight).padding(horizontal = LameSpacing.comfortable)) {
                Row(Modifier.fillMaxWidth().padding(bottom = LameSpacing.compact), verticalAlignment = Alignment.CenterVertically) {
                    Text(title, Modifier.weight(1f).semantics { heading() }, style = LameTypography.titleMedium)
                    IconButton(dismiss) { Icon(LameIcons.close, "Tutup") }
                }
                HorizontalDivider(color = LameColors.border)
                Column(Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState()).padding(vertical = LameSpacing.medium),
                    verticalArrangement = Arrangement.spacedBy(LameSpacing.medium), content = content)
                Column(Modifier.fillMaxWidth().padding(bottom = LameSpacing.medium), verticalArrangement = Arrangement.spacedBy(LameSpacing.small), content = actions)
            }
        }
    }
}

@Composable
fun LameInfoDialog(title: String, dismiss: () -> Unit, content: @Composable ColumnScope.() -> Unit) =
    LameSheet(title, dismiss, actions = { LameSecondaryButton("Tutup", dismiss, Modifier.fillMaxWidth()) }, content = content)

/** Compact receipt-style line; long/large values wrap without hiding their sign. */
@Composable
fun LameFact(label: String, value: String, modifier: Modifier = Modifier) {
    androidx.compose.foundation.layout.FlowRow(modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween,
        verticalArrangement = Arrangement.spacedBy(LameSpacing.xs)) {
        Text(label, style = LameTypography.caption, color = LameColors.textSecondary)
        Text(value, style = LameTypography.label.copy(fontFeatureSettings = "tnum"))
    }
}

@Composable
fun LameAuditDetails(content: @Composable ColumnScope.() -> Unit) {
    var expanded by androidx.compose.runtime.remember { androidx.compose.runtime.mutableStateOf(false) }
    TextButton({ expanded = !expanded }) { Text(if (expanded) "Tutup rincian audit" else "Rincian audit", style = LameTypography.caption) }
    if (expanded) Column(verticalArrangement = Arrangement.spacedBy(LameSpacing.small), content = content)
}

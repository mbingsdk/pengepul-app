package id.lame.app.ui.designsystem

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.TextStyle
import id.lame.app.R

@Composable
fun LameMark(modifier: Modifier = Modifier) {
    Image(painterResource(R.drawable.lame_mark), stringResource(R.string.app_name), modifier.size(LameSize.touch))
}

@Composable
fun LameWordmark(modifier: Modifier = Modifier) {
    Image(painterResource(R.drawable.lame_wordmark), stringResource(R.string.app_name),
        modifier.width(LameSize.wordmark).aspectRatio(1138f / 396f))
}

@Composable
fun LameButton(label: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true) {
    Button(onClick, modifier.heightIn(min = LameSize.primaryTouch).lameRaised(LameRadius.small), enabled = enabled,
        shape = RoundedCornerShape(LameRadius.small),
        colors = ButtonDefaults.buttonColors(containerColor = LameColors.brand, contentColor = LameColors.onBrand),
    ) { Text(label) }
}

@Composable
fun LameOnBrandButton(label: String, onClick: () -> Unit, modifier: Modifier = Modifier) {
    Button(onClick, modifier.heightIn(min = LameSize.touch), shape = RoundedCornerShape(LameRadius.small),
        colors = ButtonDefaults.buttonColors(containerColor = LameColors.surface, contentColor = LameColors.brand)) {
        Text(label, style = LameTypography.label)
    }
}

@Composable
fun LameSecondaryButton(label: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true) {
    OutlinedButton(onClick, modifier.heightIn(min = LameSize.touch).lameRaised(LameRadius.small), enabled = enabled,
        shape = RoundedCornerShape(LameRadius.small), border = BorderStroke(LameSize.stroke, LameColors.border),
        colors = ButtonDefaults.outlinedButtonColors(containerColor = LameColors.canvas, contentColor = LameColors.textPrimary),
    ) { Text(label) }
}

@Composable
fun LameDangerButton(label: String, onClick: () -> Unit, modifier: Modifier = Modifier, enabled: Boolean = true) {
    Button(onClick, modifier.heightIn(min = LameSize.touch), enabled = enabled,
        shape = RoundedCornerShape(LameRadius.small),
        colors = ButtonDefaults.buttonColors(containerColor = LameColors.danger, contentColor = LameColors.surface),
    ) {
        Icon(LameIcons.warning, null, Modifier.size(LameSize.icon))
        Spacer(Modifier.width(LameSpacing.small))
        Text(label)
    }
}

@Composable
fun LameCard(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    Surface(modifier.lameRaised(), shape = RoundedCornerShape(LameRadius.medium), color = LameColors.canvas,
        border = BorderStroke(LameSize.stroke, LameColors.highlight)) {
        Column(Modifier.padding(LameSpacing.large), verticalArrangement = Arrangement.spacedBy(LameSpacing.medium), content = content)
    }
}

@Composable
fun LameTextField(
    value: String, onValueChange: (String) -> Unit, label: String, modifier: Modifier = Modifier,
    error: String? = null, enabled: Boolean = true, keyboardOptions: KeyboardOptions = KeyboardOptions.Default,
    textStyle: TextStyle = LameTypography.body,
    inputModifier: Modifier = Modifier,
    visualTransformation: androidx.compose.ui.text.input.VisualTransformation = androidx.compose.ui.text.input.VisualTransformation.None,
    placeholder: String = label,
) {
    Column(modifier, verticalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
        Text(label, style = LameTypography.label)
        OutlinedTextField(value, onValueChange, inputModifier.fillMaxWidth().heightIn(min = LameSize.touch).lameInset().semantics { contentDescription = label },
            enabled = enabled, singleLine = true, isError = error != null, keyboardOptions = keyboardOptions, textStyle = textStyle, visualTransformation = visualTransformation,
            shape = RoundedCornerShape(LameRadius.small),
            // The visible label stays above the boundary; semantics name the editable node.
            placeholder = { Text(placeholder) },
            supportingText = error?.let { message -> { Text(message, color = LameColors.danger) } },
            colors = OutlinedTextFieldDefaults.colors(
                focusedBorderColor = LameColors.brand, unfocusedBorderColor = LameColors.border,
                focusedContainerColor = LameColors.canvas, unfocusedContainerColor = LameColors.canvas,
                cursorColor = LameColors.textPrimary,
            ),
        )
    }
}

@Composable
fun LameNumericInput(
    value: String, onValueChange: (String) -> Unit, label: String,
    modifier: Modifier = Modifier, error: String? = null,
    inputModifier: Modifier = Modifier, enabled: Boolean = true,
) {
    // Text only: parsing, validation, units and persistence belong to future use cases.
    LameTextField(value, onValueChange, label, modifier, error, enabled,
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), textStyle = LameTypography.numericHero, inputModifier = inputModifier, placeholder = "0,000")
}

@Composable
fun LameListRow(title: String, detail: String, modifier: Modifier = Modifier) {
    Column(modifier.fillMaxWidth().padding(vertical = LameSpacing.medium),
        verticalArrangement = Arrangement.spacedBy(LameSpacing.xs)) {
        Text(title, style = LameTypography.label)
        Text(detail, color = LameColors.textSecondary)
    }
    HorizontalDivider(color = LameColors.border)
}

enum class LameStatus(val foreground: Color, val background: Color) {
    Info(LameColors.info, LameColors.infoSoft), Success(LameColors.successText, LameColors.successSoft),
    Warning(LameColors.warningText, LameColors.warningSoft), Danger(LameColors.danger, LameColors.dangerSoft),
}

@Composable
fun LameStatusChip(label: String, modifier: Modifier = Modifier, status: LameStatus = LameStatus.Info) {
    Surface(modifier, color = status.background, contentColor = status.foreground, shape = RoundedCornerShape(LameRadius.pillPercent)) {
        Text(label, Modifier.padding(horizontal = LameSpacing.compact, vertical = LameSpacing.xs), style = LameTypography.label)
    }
}

@Composable
fun LameTopBar(onAbout: () -> Unit) {
    Surface(color = LameColors.canvas) {
        Column {
            Row(Modifier.fillMaxWidth().statusBarsPadding().padding(horizontal = LameSpacing.comfortable, vertical = LameSpacing.small),
                verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(LameSpacing.compact)) {
                LameMark()
                Column(Modifier.weight(1f)) {
                    Text("LAME", style = LameTypography.label)
                    Text("Pemilik / Admin", style = LameTypography.caption, color = LameColors.textSecondary)
                }
                IconButton(onAbout, Modifier.size(LameSize.touch).lameRaised(LameRadius.small)) {
                    Icon(LameIcons.info, stringResource(R.string.about_short), tint = LameColors.brand)
                }
            }
            HorizontalDivider(color = LameColors.border)
        }
    }
}

data class LameNavigationItem(val route: String, val label: String, val icon: ImageVector)

@Composable
fun LameBottomNavigation(items: List<LameNavigationItem>, selected: String?, scrollable: Boolean = false, onSelect: (String) -> Unit) {
    Surface(color = LameColors.canvas) {
        Column {
            HorizontalDivider(color = LameColors.border)
            Row(Modifier.fillMaxWidth().navigationBarsPadding().selectableGroup()
                .then(if (scrollable) Modifier.horizontalScroll(rememberScrollState()) else Modifier)) {
                items.forEach { item ->
                    val active = selected == item.route
                    Column(
                        Modifier.then(if (scrollable) Modifier.widthIn(min = LameSize.navigationItem) else Modifier.weight(1f)).heightIn(min = LameSize.touch)
                            .selectable(active, onClick = { onSelect(item.route) }, role = Role.Tab)
                            .padding(horizontal = LameSpacing.xs, vertical = LameSpacing.small),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(LameSpacing.xs),
                    ) {
                        Box(Modifier.then(if (active) Modifier.lameInset() else Modifier)
                            .padding(horizontal = LameSpacing.large, vertical = LameSpacing.small)) {
                            Icon(item.icon, null, Modifier.size(LameSize.icon), tint = if (active) LameColors.brand else LameColors.textSecondary)
                        }
                        Text(item.label, style = LameTypography.label, softWrap = !scrollable,
                            color = if (active) LameColors.brand else LameColors.textSecondary)
                    }
                }
            }
        }
    }
}

@Composable
fun LameEmptyState(title: String, description: String, icon: ImageVector, modifier: Modifier = Modifier) {
    Column(modifier, verticalArrangement = Arrangement.spacedBy(LameSpacing.medium)) {
        Icon(icon, null, Modifier.size(LameSize.icon), tint = LameColors.textSecondary)
        Text(title, Modifier.semantics { heading() }, style = LameTypography.titleMedium)
        Text(description, color = LameColors.textSecondary)
    }
}

@Composable
fun LameOfflineIndicator(offline: Boolean, modifier: Modifier = Modifier, message: String? = null) {
    if (offline) {
        Surface(modifier, color = LameColors.warningSoft, contentColor = LameColors.warningText) {
            Row(Modifier.fillMaxWidth().padding(LameSpacing.medium), verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
                Icon(LameIcons.offline, null, Modifier.size(LameSize.icon))
                Text(message ?: stringResource(R.string.offline), style = LameTypography.label)
            }
        }
    }
}

package id.lame.app.weighing.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import id.lame.app.ui.designsystem.*
import id.lame.app.weighing.data.*
import id.lame.app.weighing.domain.*

@Composable
fun FieldBrandBar(onAbout: () -> Unit) {
    Column {
        Row(Modifier.fillMaxWidth().statusBarsPadding().padding(horizontal = LameSpacing.comfortable, vertical = LameSpacing.small),
            verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(LameSpacing.compact)) {
            LameMark()
            Column(Modifier.weight(1f)) {
                Text("LAME", style = LameTypography.label)
                Text("Petugas timbang", style = LameTypography.caption, color = LameColors.textSecondary)
            }
            IconButton(onAbout, Modifier.size(LameSize.touch).lameRaised(LameRadius.small)) {
                Icon(LameIcons.info, "Tentang Lame", tint = LameColors.brand)
            }
        }
        HorizontalDivider(color = LameColors.border)
    }
}

@Composable
fun FieldPage(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    Box(modifier.fillMaxSize(), contentAlignment = Alignment.TopCenter) {
        Column(Modifier.widthIn(max = LameSize.content).fillMaxWidth()
            .verticalScroll(rememberScrollState()).padding(LameSpacing.comfortable),
            verticalArrangement = Arrangement.spacedBy(LameSpacing.medium), content = content)
    }
}

@Composable
fun FieldHeading(title: String, modifier: Modifier = Modifier, back: (() -> Unit)? = null) {
    Row(modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
        if (back != null) IconButton(back, Modifier.size(LameSize.touch).lameRaised(LameRadius.small)) {
            Icon(LameIcons.back, "Kembali")
        }
        Text(title, Modifier.weight(1f).semantics { heading() }, style = LameTypography.titleLarge)
    }
}

fun fieldSyncLabel(state: FieldState, offline: Boolean): String {
    val pending = state.outbox.count { it.state != "ACKNOWLEDGED" }
    return when {
        state.accessRequired -> "Akses perlu dihubungkan ulang"
        state.conflicts > 0 -> "${state.conflicts} sesi perlu diperiksa"
        pending > 0 -> "${if (offline) "Offline · " else ""}$pending data menunggu sinkronisasi"
        offline -> "Offline · siap mencatat di HP"
        else -> "Data tersinkron"
    }
}

@Composable
fun FieldSyncStatus(state: FieldState, offline: Boolean, modifier: Modifier = Modifier, retry: (() -> Unit)? = null) {
    val pending = state.outbox.count { it.state != "ACKNOWLEDGED" }
    Column(modifier, verticalArrangement = Arrangement.spacedBy(LameSpacing.xs)) {
        LameStatusChip(fieldSyncLabel(state, offline), status = if (pending > 0 || offline || state.accessRequired || state.conflicts > 0) LameStatus.Warning else LameStatus.Success)
        if (retry != null && pending > 0) TextButton(retry) { Text("Coba kirim ulang") }
    }
}

@Composable
fun FieldSessionRow(state: FieldState, session: WeighingSession, open: () -> Unit, modifier: Modifier = Modifier) {
    val total = totals(state.entries(session.id))
    Surface(onClick = open, modifier = modifier.fillMaxWidth(), color = LameColors.canvas,
        shape = RoundedCornerShape(LameRadius.small)) {
        Row(Modifier.padding(vertical = LameSpacing.medium), verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(LameSpacing.compact)) {
            Icon(LameIcons.weigh, null, Modifier.size(LameSize.icon), tint = LameColors.brand)
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(LameSpacing.xs)) {
                Text(state.name(session.supplierId), style = LameTypography.label)
                Text("${fieldSessionLabel(session.state)} · ${session.startedAt.take(10)}", style = LameTypography.caption, color = LameColors.textSecondary)
                Text("${total.count} kemasan · ${formatWeight(total.net)}", style = LameTypography.numericTable)
            }
            Icon(LameIcons.next, "Buka sesi", Modifier.size(LameSize.icon))
        }
    }
    HorizontalDivider(color = LameColors.border)
}

fun fieldSessionLabel(value: String) = when (value) {
    "DRAFT" -> "Belum ada kemasan"; "IN_PROGRESS" -> "Sedang ditimbang"
    "REVIEW" -> "Periksa kembali"; "FINALIZED" -> "Selesai"; else -> "Dibatalkan"
}

@Composable
fun FieldHome(state: FieldState, offline: Boolean, onStart: () -> Unit, onOpen: (WeighingSession) -> Unit, onCatalog: () -> Unit, onHistory: () -> Unit) {
    val ongoing = state.sessions.filter { it.state !in listOf("FINALIZED", "CANCELED") }
    FieldPage {
        Text("Ringkasan", style = LameTypography.label, color = LameColors.textSecondary)
        FieldHeading("Selamat bekerja")
        Text(fieldSyncLabel(state, offline), style = LameTypography.caption, color = LameColors.textSecondary)
        Surface(Modifier.fillMaxWidth(), color = LameColors.brand, contentColor = LameColors.onBrand, shape = RoundedCornerShape(LameRadius.medium)) {
            Column(Modifier.padding(LameSpacing.comfortable), verticalArrangement = Arrangement.spacedBy(LameSpacing.compact)) {
                Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                    Text("SESI TIMBANG", style = LameTypography.caption)
                    Icon(LameIcons.weigh, null, Modifier.size(LameSize.icon))
                }
                Text(if (ongoing.isEmpty()) "Mulai timbang" else "Lanjutkan timbang", style = LameTypography.titleLarge)
                Text(if (ongoing.isEmpty()) "Catat hasil panen, satu kemasan setiap kali." else "Lanjutkan dari kemasan berikutnya.", style = LameTypography.body)
                LameOnBrandButton(if (ongoing.isEmpty()) "Mulai sesi baru" else "Lanjutkan sesi terakhir",
                    { if (ongoing.isEmpty()) onStart() else onOpen(ongoing.first()) }, Modifier.fillMaxWidth())
            }
        }
        Text("Catatan di HP", style = LameTypography.titleMedium)
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(LameSpacing.compact)) {
            FieldLocalMetric("Sesi di HP", state.sessions.size.toString(), Modifier.weight(1f))
            FieldLocalMetric("Selesai", state.sessions.count { it.state == "FINALIZED" }.toString(), Modifier.weight(1f))
        }
        if (ongoing.isNotEmpty()) {
            Text("Sedang dikerjakan", style = LameTypography.titleMedium)
            ongoing.forEach { FieldSessionRow(state, it, { onOpen(it) }) }
            LameSecondaryButton("Mulai sesi baru", onStart, Modifier.fillMaxWidth())
        }
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.SpaceBetween) {
            Text("Riwayat terakhir", style = LameTypography.titleMedium)
            TextButton(onHistory) { Text("Lihat semua", style = LameTypography.caption) }
        }
        if (state.sessions.isEmpty()) LameCard(Modifier.fillMaxWidth()) {
            Text("Belum ada catatan timbang. Mulai dari memilih pemasok.", style = LameTypography.label, color = LameColors.textSecondary)
        }
        else state.sessions.take(3).forEach { FieldSessionRow(state, it, { onOpen(it) }) }
        TextButton(onCatalog) { Text("Data komoditas dan wadah") }
    }
}

@Composable
fun FieldSupplierPicker(state: FieldState, select: (String) -> Unit, create: () -> Unit, back: () -> Unit) {
    var search by rememberSaveable { mutableStateOf("") }
    FieldPage {
        FieldHeading("Pilih pemasok", back = back)
        Text("Pemasok tetap untuk seluruh sesi.", color = LameColors.textSecondary)
        LameTextField(search, { search = it }, "Cari nama pemasok", Modifier.fillMaxWidth())
        val matches = state.options("SUPPLIER").filter { it.name.contains(search, true) }
        if (matches.isEmpty()) LameEmptyState("Pemasok belum ditemukan", "Tambahkan nama pemasok untuk mulai mencatat.", LameIcons.supplier)
        Column { matches.take(30).forEach { item -> LameActionRow(item.name, { select(item.id) }, icon = LameIcons.supplier) } }
        if (matches.size > 30) Text("Ketik nama untuk mempersempit pencarian.")
        LameSecondaryButton("Tambah pemasok", create, Modifier.fillMaxWidth())
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun FieldChoice(label: String, options: List<CatalogItem>, selected: String?, choose: (String?) -> Unit, modifier: Modifier = Modifier, optional: Boolean = false) {
    var open by remember { mutableStateOf(false) }
    LameInsetSelector(label, options.find { it.id == selected }?.name ?: if (optional) "Tanpa wadah / tara" else "Pilih $label", { open = true }, modifier)
    if (open) ModalBottomSheet(onDismissRequest = { open = false }, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true), containerColor = LameColors.canvas) {
        Column(Modifier.fillMaxWidth().imePadding().heightIn(max = LameSize.content)
            .padding(horizontal = LameSpacing.comfortable).padding(bottom = LameSpacing.large), verticalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
            Text("Pilih $label", style = LameTypography.titleMedium)
            Column(Modifier.weight(1f, fill = false).verticalScroll(rememberScrollState())) {
                if (optional) LameSecondaryButton("Tanpa wadah / tara", { choose(null); open = false }, Modifier.fillMaxWidth())
                options.forEach { item ->
                    TextButton({ choose(item.id); open = false }, Modifier.fillMaxWidth().heightIn(min = LameSize.touch)) {
                        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                            Text(item.name, Modifier.weight(1f), color = LameColors.textPrimary)
                            if (item.id == selected) Text("Dipilih", style = LameTypography.caption)
                        }
                    }
                    HorizontalDivider(color = LameColors.border)
                }
                if (options.isEmpty()) Text("Belum ada pilihan. Tambahkan di data timbang.")
            }
            LameSecondaryButton("Tutup pilihan", { open = false }, Modifier.fillMaxWidth())
        }
    }
}

@Composable
fun FieldSupplierLock(name: String, modifier: Modifier = Modifier) {
    Surface(modifier.fillMaxWidth().lameRaised(LameRadius.small), color = LameColors.canvas,
        shape = RoundedCornerShape(LameRadius.small), border = BorderStroke(LameSize.stroke, LameColors.highlight)) {
    Row(Modifier.padding(LameSpacing.compact), verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(LameSpacing.compact)) {
        Box(Modifier.lameRaised(LameRadius.key).padding(LameSpacing.small), contentAlignment = Alignment.Center) {
            Icon(LameIcons.lock, null, Modifier.size(LameSize.selectorIcon), tint = LameColors.brand)
        }
        Column(Modifier.weight(1f)) {
            Text("Pemasok sesi ini · tetap", style = LameTypography.caption, color = LameColors.textSecondary)
            Text(name, style = LameTypography.label)
        }
    }
    }
}

@Composable
fun FieldSetup(state: FieldState, supplier: String, busy: Boolean, onStart: (String, String, String?, String) -> Unit, catalog: () -> Unit, back: () -> Unit) {
    var commodity by rememberSaveable(supplier) { mutableStateOf<String?>(null) }
    var grade by rememberSaveable(supplier) { mutableStateOf<String?>(null) }
    var preset by rememberSaveable(supplier) { mutableStateOf<String?>(null) }
    var expected by rememberSaveable(supplier) { mutableStateOf("") }
    FieldPage {
        FieldHeading("Siapkan sesi", back = back)
        FieldSupplierLock(state.name(supplier))
        if (LocalDensity.current.fontScale > 1.3f) {
            FieldChoice("Komoditas", state.options("COMMODITY"), commodity, { commodity = it; grade = null })
            FieldChoice("Grade", state.options("GRADE", commodity), grade, { grade = it })
        } else Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
            FieldChoice("Komoditas", state.options("COMMODITY"), commodity, { commodity = it; grade = null }, modifier = Modifier.weight(1.4f))
            FieldChoice("Grade", state.options("GRADE", commodity), grade, { grade = it }, modifier = Modifier.weight(1f))
        }
        FieldChoice("Wadah", state.options("PRESET"), preset, { preset = it }, optional = true)
        LameTextField(expected, { expected = it }, "Perkiraan jumlah kemasan (opsional)", keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = androidx.compose.ui.text.input.KeyboardType.Number))
        LameButton("Mulai timbang", { onStart(commodity!!, grade!!, preset, expected) }, Modifier.fillMaxWidth(), !busy && commodity != null && grade != null)
        TextButton(catalog) { Text("Tambah pilihan timbang") }
    }
}

@Composable
fun ActiveWeighingScreen(state: FieldState, id: String, busy: Boolean, savedVersion: Int, message: String?, offline: Boolean,
    onSave: (String, String) -> Unit, onUndo: () -> Unit, onReview: () -> Unit, onContext: () -> Unit, onHome: () -> Unit,
    modifier: Modifier = Modifier) {
    val session = state.sessions.find { it.id == id } ?: return
    val entries = state.entries(id); val total = totals(entries)
    val tare = state.catalog.find { it.id == session.selectedPresetId }?.tareWeightGrams ?: 0L
    var weight by rememberSaveable(id) { mutableStateOf("") }
    var operation by rememberSaveable(id) { mutableStateOf(newId()) }
    var lastSaved by rememberSaveable(id) { mutableIntStateOf(savedVersion) }
    var systemKeyboard by rememberSaveable(id) { mutableStateOf(false) }
    val keyboard = LocalSoftwareKeyboardController.current
    val focusManager = LocalFocusManager.current
    LaunchedEffect(savedVersion, busy) {
        if (!busy && savedVersion != lastSaved) { weight = ""; operation = newId(); lastSaved = savedVersion }
    }
    val updateWeight: (String) -> Unit = { weight = it; operation = newId() }
    Column(modifier.fillMaxSize().padding(horizontal = LameSpacing.comfortable)) {
        BoxWithConstraints(Modifier.weight(1f)) {
            Column(Modifier.verticalScroll(rememberScrollState()).heightIn(min = maxHeight), verticalArrangement = Arrangement.SpaceBetween) {
                Column(verticalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        IconButton({ focusManager.clearFocus(); onHome() }, Modifier.size(LameSize.touch).lameRaised(LameRadius.key)) {
                            Icon(LameIcons.back, "Kembali")
                        }
                        Spacer(Modifier.width(LameSpacing.medium))
                        Text(fieldSyncLabel(state, offline), Modifier.weight(1f), style = LameTypography.caption,
                            color = if (state.accessRequired || state.conflicts > 0) LameColors.danger else LameColors.textSecondary)
                    }
                    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                        Text("Timbang", Modifier.weight(1f), style = LameTypography.workspaceTitle)
                        IconButton({
                            systemKeyboard = !systemKeyboard
                            focusManager.clearFocus()
                            if (!systemKeyboard) keyboard?.hide()
                        }) { Icon(LameIcons.keyboard, if (systemKeyboard) "Gunakan keypad timbang" else "Gunakan keyboard HP", Modifier.size(LameSize.selectorIcon), tint = LameColors.textSecondary) }
                    }
                    FieldSupplierLock(state.name(session.supplierId))
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
                        LameInsetSelector("Komoditas", state.name(session.selectedCommodityId),
                            { focusManager.clearFocus(); onContext() }, Modifier.weight(1.4f), !busy)
                        LameInsetSelector("Grade", state.name(session.selectedGradeId),
                            { focusManager.clearFocus(); onContext() }, Modifier.weight(1f), !busy)
                    }
                    Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                        Text("Harga acuan / kg", style = LameTypography.caption, color = LameColors.textSecondary)
                        Text("Belum tersedia", style = LameTypography.caption, color = LameColors.textSecondary)
                    }
                }
                Column(Modifier.fillMaxWidth().padding(vertical = LameSpacing.small), horizontalAlignment = Alignment.CenterHorizontally) {
                    Text("Kemasan #${(entries.maxOfOrNull { it.original.sequenceNumber } ?: 0) + 1}", style = LameTypography.caption, color = LameColors.textSecondary)
                    LameWeightDisplay(weight, updateWeight, !busy, systemKeyboard, Modifier.fillMaxWidth())
                    Text("${state.name(session.selectedPresetId)} · Tara ${formatWeight(tare)}", style = LameTypography.caption, color = LameColors.textSecondary)
                }
                Column(verticalArrangement = Arrangement.spacedBy(LameSpacing.xs)) {
                    val parsed = runCatching { parseKilograms(weight) }.getOrNull()
                    if (parsed != null && parsed <= tare) Text("Bruto harus lebih besar dari tara ${formatWeight(tare)}.", color = LameColors.danger, style = LameTypography.caption)
                    if (parsed != null && unusualWeight(parsed)) Text("Periksa kembali angka berat.", color = LameColors.warningText)
                    if (parsed != null && entries.lastOrNull { !it.canceled }?.gross == parsed) Text("Sama seperti kemasan sebelumnya.", style = LameTypography.caption)
                    entries.lastOrNull { !it.canceled }?.let { last ->
                        LameFact("Terakhir · #${last.original.sequenceNumber}", "${formatWeight(last.net)} bersih")
                    }
                    Surface(Modifier.fillMaxWidth().lameRaised(), shape = RoundedCornerShape(LameRadius.small), color = LameColors.canvas) {
                        Column(Modifier.padding(horizontal = LameSpacing.compact, vertical = LameSpacing.xs)) {
                            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                Column(Modifier.weight(1f).align(Alignment.CenterVertically)) {
                                    Text("${total.count}${session.expectedCount?.let { " / $it" } ?: ""} kemasan", style = LameTypography.caption, color = LameColors.textSecondary)
                                    Text(formatWeight(total.net), style = LameTypography.label)
                                }
                                TextButton(onUndo, enabled = !busy && total.count > 0) { Text("Undo") }
                                TextButton({ focusManager.clearFocus(); onReview() }, enabled = !busy && total.count > 0) { Text("Review") }
                            }
                        }
                    }
                    if (!systemKeyboard) LameWeightKeypad({ key ->
                        updateWeight(when (key) {
                            "Hapus" -> weight.dropLast(1)
                            "," -> if (weight.contains(',') || weight.contains('.')) weight else weight.ifEmpty { "0" } + ","
                            else -> weight + key
                        })
                    }, !busy, Modifier.fillMaxWidth())
                }
            }
        }
        Column(Modifier.fillMaxWidth().padding(vertical = LameSpacing.small), verticalArrangement = Arrangement.spacedBy(LameSpacing.xs)) {
            LameButton(if (busy) "Menyimpan…" else "Simpan", { onSave(weight, operation) }, Modifier.fillMaxWidth(), !busy && weight.isNotBlank())
            if (message != null) Text(message, style = LameTypography.caption, color = LameColors.textSecondary)
        }
    }
}

@Composable
fun FieldHistory(state: FieldState, offline: Boolean, open: (WeighingSession) -> Unit) {
    FieldPage {
        FieldHeading("Riwayat timbang")
        FieldSyncStatus(state, offline)
        if (state.sessions.isEmpty()) LameEmptyState("Belum ada sesi", "Catatan timbang di HP akan tampil di sini.", LameIcons.history)
        state.sessions.forEach { FieldSessionRow(state, it, { open(it) }) }
    }
}

@Composable
private fun FieldLocalMetric(label: String, value: String, modifier: Modifier = Modifier) {
    Surface(modifier.lameRaised(), shape = RoundedCornerShape(LameRadius.medium), color = LameColors.canvas) {
        Column(Modifier.padding(LameSpacing.medium), verticalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
            Text(label, style = LameTypography.caption, color = LameColors.textSecondary)
            Text(value, style = LameTypography.titleLarge)
        }
    }
}

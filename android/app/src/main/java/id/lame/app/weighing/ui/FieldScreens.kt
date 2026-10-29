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
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import id.lame.app.ui.designsystem.*
import id.lame.app.weighing.data.*
import id.lame.app.weighing.domain.*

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
        Text("PETUGAS LAPANGAN", style = LameTypography.caption, color = LameColors.textSecondary)
        FieldHeading("Selamat bekerja")
        FieldSyncStatus(state, offline)
        Surface(Modifier.fillMaxWidth().lameRaised(), color = LameColors.brand, contentColor = LameColors.onBrand, shape = RoundedCornerShape(LameRadius.medium)) {
            Column(Modifier.padding(LameSpacing.comfortable), verticalArrangement = Arrangement.spacedBy(LameSpacing.medium)) {
                Icon(LameIcons.weigh, null, Modifier.size(LameSize.icon))
                Text(if (ongoing.isEmpty()) "Mulai timbang" else "Lanjutkan timbang", style = LameTypography.titleLarge)
                Text("Satu pemasok, satu sesi. Catat setiap kemasan di HP.", style = LameTypography.body)
                LameSecondaryButton(if (ongoing.isEmpty()) "Mulai sesi baru" else "Lanjutkan sesi terakhir",
                    { if (ongoing.isEmpty()) onStart() else onOpen(ongoing.first()) }, Modifier.fillMaxWidth())
            }
        }
        Text("${state.sessions.size} sesi tersimpan · ${state.options("SUPPLIER").size} pemasok", style = LameTypography.label)
        if (ongoing.isNotEmpty()) {
            Text("Sedang dikerjakan", style = LameTypography.titleMedium)
            ongoing.forEach { FieldSessionRow(state, it, { onOpen(it) }) }
            LameSecondaryButton("Mulai sesi baru", onStart, Modifier.fillMaxWidth())
        }
        Text("Riwayat terakhir", style = LameTypography.titleMedium)
        if (state.sessions.isEmpty()) LameEmptyState("Belum ada catatan timbang", "Mulai dari memilih pemasok.", LameIcons.history)
        else state.sessions.take(3).forEach { FieldSessionRow(state, it, { onOpen(it) }) }
        TextButton(onHistory) { Text("Lihat semua riwayat") }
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
        matches.take(30).forEach { item ->
            Surface(onClick = { select(item.id) }, modifier = Modifier.fillMaxWidth().lameRaised(LameRadius.small),
                shape = RoundedCornerShape(LameRadius.small), color = LameColors.canvas) {
                Row(Modifier.padding(LameSpacing.medium).heightIn(min = LameSize.touch), verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(LameSpacing.compact)) {
                    Icon(LameIcons.supplier, null, tint = LameColors.brand)
                    Text(item.name, Modifier.weight(1f), style = LameTypography.label)
                    Icon(LameIcons.next, null)
                }
            }
        }
        if (matches.size > 30) Text("Ketik nama untuk mempersempit pencarian.")
        LameSecondaryButton("Tambah pemasok", create, Modifier.fillMaxWidth())
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun FieldChoice(label: String, options: List<CatalogItem>, selected: String?, choose: (String?) -> Unit, optional: Boolean = false) {
    var open by remember { mutableStateOf(false) }
    Column(verticalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
        Text(label, style = LameTypography.label)
        LameSecondaryButton(options.find { it.id == selected }?.name ?: if (optional) "Tanpa wadah / tara" else "Pilih $label", { open = true }, Modifier.fillMaxWidth())
    }
    if (open) ModalBottomSheet(onDismissRequest = { open = false }, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true), containerColor = LameColors.canvas) {
        Column(Modifier.fillMaxWidth().imePadding().heightIn(max = LameSize.content).verticalScroll(rememberScrollState())
            .padding(horizontal = LameSpacing.comfortable).padding(bottom = LameSpacing.large), verticalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
            Text("Pilih $label", style = LameTypography.titleMedium)
            if (optional) LameSecondaryButton("Tanpa wadah / tara", { choose(null); open = false }, Modifier.fillMaxWidth())
            options.forEach { item -> LameSecondaryButton(item.name, { choose(item.id); open = false }, Modifier.fillMaxWidth()) }
            if (options.isEmpty()) Text("Belum ada pilihan. Tambahkan di data timbang.")
            LameSecondaryButton("Tutup pilihan", { open = false }, Modifier.fillMaxWidth())
        }
    }
}

@Composable
fun FieldSupplierLock(name: String, modifier: Modifier = Modifier) {
    Row(modifier.fillMaxWidth().padding(vertical = LameSpacing.small), verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(LameSpacing.compact)) {
        Icon(LameIcons.lock, null, tint = LameColors.brand)
        Column(Modifier.weight(1f)) {
            Text("Pemasok sesi ini · tetap", style = LameTypography.caption, color = LameColors.textSecondary)
            Text(name, style = LameTypography.titleMedium)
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
        FieldChoice("Komoditas", state.options("COMMODITY"), commodity, { commodity = it; grade = null })
        FieldChoice("Grade", state.options("GRADE", commodity), grade, { grade = it })
        FieldChoice("Wadah", state.options("PRESET"), preset, { preset = it }, true)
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
    var weight by rememberSaveable(id) { mutableStateOf("") }
    var operation by rememberSaveable(id) { mutableStateOf(newId()) }
    var lastSaved by rememberSaveable(id) { mutableIntStateOf(savedVersion) }
    val focus = remember { FocusRequester() }; val keyboard = LocalSoftwareKeyboardController.current
    val focusManager = LocalFocusManager.current
    LaunchedEffect(savedVersion, busy) {
        if (!busy) {
            if (savedVersion != lastSaved) { weight = ""; operation = newId(); lastSaved = savedVersion }
            focus.requestFocus(); keyboard?.show()
        }
    }
    Column(modifier.fillMaxSize().padding(horizontal = LameSpacing.comfortable)) {
        Column(Modifier.weight(1f).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
            FieldHeading("Timbang", back = { focusManager.clearFocus(); onHome() })
            FieldSyncStatus(state, offline)
            FieldSupplierLock(state.name(session.supplierId))
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(LameSpacing.medium)) {
                Column(Modifier.weight(1f)) { Text("Komoditas", style = LameTypography.caption); Text(state.name(session.selectedCommodityId), style = LameTypography.label) }
                Column(Modifier.weight(1f)) { Text("Grade", style = LameTypography.caption); Text(state.name(session.selectedGradeId), style = LameTypography.label) }
            }
            TextButton({ focusManager.clearFocus(); onContext() }, enabled = !busy) { Text("Ubah pilihan kemasan berikutnya") }
            Text("Kemasan #${(entries.maxOfOrNull { it.original.sequenceNumber } ?: 0) + 1}", style = LameTypography.label, color = LameColors.brand)
            LameNumericInput(weight, { weight = it; operation = newId() }, "Berat bruto (kg)", inputModifier = Modifier.focusRequester(focus), enabled = !busy)
            val tare = state.catalog.find { it.id == session.selectedPresetId }?.tareWeightGrams ?: 0L
            Text("${state.name(session.selectedPresetId)} · Tara ${formatWeight(tare)}", style = LameTypography.caption, color = LameColors.textSecondary)
            val parsed = runCatching { parseKilograms(weight) }.getOrNull()
            if (parsed != null && unusualWeight(parsed)) Text("Periksa kembali angka berat.", color = LameColors.warningText)
            if (parsed != null && entries.lastOrNull { !it.canceled }?.gross == parsed) Text("Sama seperti kemasan sebelumnya.", style = LameTypography.caption)
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
                LameSecondaryButton("Undo", onUndo, Modifier.weight(1f), !busy && total.count > 0)
                LameSecondaryButton("Review", { focusManager.clearFocus(); onReview() }, Modifier.weight(1f), !busy && total.count > 0)
            }
        }
        Column(Modifier.fillMaxWidth().padding(vertical = LameSpacing.small), verticalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
            Text("${total.count}${session.expectedCount?.let { " / $it" } ?: ""} kemasan · ${formatWeight(total.net)} bersih", style = LameTypography.label)
            LameButton(if (busy) "Menyimpan…" else "Simpan", { onSave(weight, operation) }, Modifier.fillMaxWidth(), !busy && weight.isNotBlank())
            Text(message ?: "Tersimpan di HP, dikirim saat terhubung.", style = LameTypography.caption, color = LameColors.textSecondary)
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

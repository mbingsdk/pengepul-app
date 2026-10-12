package id.lame.app.weighing.ui

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.compose.*
import id.lame.app.R
import id.lame.app.core.AppContainer
import id.lame.app.ui.designsystem.*
import id.lame.app.weighing.data.*
import id.lame.app.weighing.domain.*

@Composable
fun FieldApp(container: AppContainer, connectOwner: () -> Unit = {}) {
    val model: WeighingViewModel = viewModel(factory = viewModelFactory { initializer { WeighingViewModel(container) } })
    val state by model.state.collectAsStateWithLifecycle()
    val busy by model.busy.collectAsStateWithLifecycle()
    val error by model.error.collectAsStateWithLifecycle()
    val nav = rememberNavController()
    val current by nav.currentBackStackEntryAsState()
    val route = current?.destination?.route
    val items = listOf(LameNavigationItem("home", "Beranda", LameIcons.home), LameNavigationItem("weigh", "Timbang", LameIcons.weigh), LameNavigationItem("history", "Riwayat", LameIcons.history))
    if (!state.ready) { Page { Text("Menyiapkan data di HP…") }; return }
    Scaffold(containerColor = LameColors.canvas, topBar = { LameTopBar { nav.navigate("about") { launchSingleTop = true } } },
        bottomBar = { if (state.workspace != null && route in listOf("home", "weigh", "history")) LameBottomNavigation(items, route) { nav.navigate(it) { popUpTo("home"); launchSingleTop = true } } },
    ) { insets ->
        Column(Modifier.padding(insets).consumeWindowInsets(insets).imePadding()) {
            if (error != null) {
                Surface(color = LameColors.dangerSoft, contentColor = LameColors.danger) {
                    Column(Modifier.fillMaxWidth().padding(LameSpacing.medium)) {
                        Text(error!!)
                        LameSecondaryButton("Tutup pesan", { model.error.value = null })
                    }
                }
            }
            NavHost(nav, startDestination = if (state.workspace == null) "enroll" else "home") {
                composable("enroll") { Enrollment(model, busy) { nav.navigate("home") { popUpTo("enroll") { inclusive = true } } } }
                composable("home") {
                    Page {
                        Title("Beranda")
                        SyncStatus(state, model)
                        val ongoing = state.sessions.filter { it.state !in listOf("FINALIZED", "CANCELED") }
                        if (ongoing.isEmpty()) Text("Mulai sesi untuk mencatat kemasan dari pemasok.")
                        ongoing.forEach { session ->
                            LameListRow(state.name(session.supplierId), "${totals(state.entries(session.id)).count} kemasan · ${statusLabel(session.state)}")
                            LameSecondaryButton("Lanjutkan ${state.name(session.supplierId)}", { nav.navigate(if (session.state == "REVIEW") "review/${session.id}" else "session/${session.id}") })
                        }
                        LameButton("Mulai sesi baru", { nav.navigate("supplier") }, Modifier.fillMaxWidth())
                        LameSecondaryButton("Atur komoditas dan wadah", { nav.navigate("catalog") }, Modifier.fillMaxWidth())
                    }
                }
                composable("weigh") {
                    Page {
                        Title("Timbang")
                        state.sessions.filter { it.state !in listOf("FINALIZED", "CANCELED") }.forEach { session ->
                            LameSecondaryButton("Lanjutkan ${state.name(session.supplierId)}", { nav.navigate(if (session.state == "REVIEW") "review/${session.id}" else "session/${session.id}") }, Modifier.fillMaxWidth())
                        }
                        LameButton("Mulai sesi baru", { nav.navigate("supplier") }, Modifier.fillMaxWidth())
                    }
                }
                composable("supplier") { SupplierPicker(state, { nav.navigate("setup/$it") }, { nav.navigate("catalog/SUPPLIER") }, { nav.popBackStack() }) }
                composable("setup/{supplier}") { entry ->
                    Setup(state, model, busy, entry.arguments!!.getString("supplier")!!, { nav.navigate("catalog") }, { nav.popBackStack() }) { id -> nav.navigate("session/$id") { popUpTo("home") } }
                }
                composable("catalog") { CatalogScreen(state, { nav.navigate("catalog/$it") }, { nav.popBackStack() }) }
                composable("catalog/{kind}") { entry -> CatalogForm(state, model, busy, entry.arguments!!.getString("kind")!!) { nav.popBackStack() } }
                composable("session/{id}") { entry ->
                    ActiveSession(state, model, busy, entry.arguments!!.getString("id")!!, { id -> nav.navigate("review/$id") { popUpTo("session/$id") { inclusive = true } } }, { nav.navigate("context/$it") }, { nav.navigate("home") { popUpTo("home") { inclusive = true } } })
                }
                composable("context/{id}") { entry -> ContextScreen(state, model, busy, entry.arguments!!.getString("id")!!) { nav.popBackStack() } }
                composable("review/{id}") { entry ->
                    Review(state, model, busy, entry.arguments!!.getString("id")!!, { id -> nav.navigate("session/$id") { popUpTo("home") } }, { id, e -> nav.navigate("correct/$id/$e") }, { nav.navigate("home") { popUpTo("home") { inclusive = true } } })
                }
                composable("correct/{id}/{entry}") { entry -> Correction(state, model, busy, entry.arguments!!.getString("id")!!, entry.arguments!!.getString("entry")!!) { nav.popBackStack() } }
                composable("history") {
                    Page {
                        Title("Riwayat timbang"); SyncStatus(state, model)
                        if (state.sessions.isEmpty()) LameEmptyState("Belum ada sesi", "Sesi yang Anda catat akan tampil di sini.", LameIcons.history)
                        state.sessions.forEach { session ->
                            val total = totals(state.entries(session.id))
                            LameListRow(state.name(session.supplierId), "${statusLabel(session.state)} · ${total.count} kemasan · ${formatWeight(total.net)}")
                            LameSecondaryButton("Lihat sesi ${session.startedAt.take(10)}", { nav.navigate("review/${session.id}") }, Modifier.fillMaxWidth())
                        }
                    }
                }
                composable("about") {
                    Page {
                        LameWordmark(); Title(stringResource(R.string.about)); Text(stringResource(R.string.product_description))
                        LameListRow(stringResource(R.string.brand_origin), stringResource(R.string.brand_meaning))
                        Text("Pencatatan timbang disimpan di HP, lalu dikirim saat ada jaringan. Akses pemilik/admin memerlukan kredensial terpisah dari pengelola.")
                        LameSecondaryButton("Hubungkan perangkat", { nav.navigate("enroll") })
                        LameSecondaryButton("Hubungkan pemilik/admin", connectOwner)
                        LameSecondaryButton("Kembali", { nav.popBackStack() })
                    }
                }
            }
        }
    }
}

@Composable
private fun Page(content: @Composable ColumnScope.() -> Unit) {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.TopCenter) {
        Column(Modifier.widthIn(max = LameSize.content).fillMaxWidth().verticalScroll(rememberScrollState()).padding(LameSpacing.medium),
            verticalArrangement = Arrangement.spacedBy(LameSpacing.medium), content = content)
    }
}
@Composable private fun Title(text: String) { Text(text, style = LameTypography.titleLarge) }
private fun statusLabel(state: String) = when (state) { "DRAFT" -> "Belum ada kemasan"; "IN_PROGRESS" -> "Sedang ditimbang"; "REVIEW" -> "Periksa kembali"; "FINALIZED" -> "Selesai"; else -> "Dibatalkan" }

@Composable
private fun SyncStatus(state: FieldState, model: WeighingViewModel) {
    val label = when { state.accessRequired -> "Akses perlu dihubungkan ulang. Data tetap aman di HP."
        state.conflicts > 0 -> "${state.conflicts} transaksi perlu diperiksa"
        state.pending > 0 -> "Data sudah aman di HP · ${state.pending} data belum terkirim"
        else -> "Semua data sudah tersinkron" }
    Text(label, style = LameTypography.label, color = if (state.conflicts > 0 || state.accessRequired) LameColors.warningText else LameColors.textSecondary)
    if (state.conflicts > 0) Text("Perubahan yang bertentangan tidak ditimpa. Minta pengelola memeriksa data; pencatatan sesi lain tetap dapat dilakukan.")
    LameSecondaryButton("Kirim saat ada jaringan", model::retrySync)
}

@Composable
private fun Enrollment(model: WeighingViewModel, busy: Boolean, done: () -> Unit) {
    // Never use rememberSaveable for credentials: no token in saved-instance state.
    var token by remember { mutableStateOf("") }
    Page {
        LameWordmark(); Title("Hubungkan perangkat")
        Text("Pengelola memberikan kode perangkat untuk usaha Anda. Sambungan pertama memerlukan jaringan. Setelah itu penimbangan dapat dilakukan tanpa internet.")
        LameTextField(token, { token = it }, "Kode perangkat", Modifier.fillMaxWidth(), enabled = !busy,
            visualTransformation = PasswordVisualTransformation(), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password))
        LameButton(if (busy) "Menghubungkan…" else "Hubungkan", { model.enroll(token) { token = ""; done() } }, Modifier.fillMaxWidth(), !busy && token.isNotBlank())
    }
}

@Composable
private fun SupplierPicker(state: FieldState, select: (String) -> Unit, create: () -> Unit, back: () -> Unit) {
    var search by rememberSaveable { mutableStateOf("") }
    Page {
        Title("Pilih pemasok")
        LameTextField(search, { search = it }, "Cari nama pemasok")
        val matches = state.options("SUPPLIER").filter { it.name.contains(search, ignoreCase = true) }
        if (matches.isEmpty()) Text("Belum ada pemasok yang cocok. Cukup isi nama untuk menambahkan.")
        matches.take(30).forEach { LameSecondaryButton(it.name, { select(it.id) }, Modifier.fillMaxWidth()) }
        if (matches.size > 30) Text("Ketik nama untuk mempersempit pencarian.")
        LameButton("Tambah pemasok", create, Modifier.fillMaxWidth())
        LameSecondaryButton("Kembali", back)
    }
}

@Composable
private fun Choice(label: String, options: List<CatalogItem>, selected: String?, choose: (String?) -> Unit, optional: Boolean = false) {
    var open by remember { mutableStateOf(false) }
    Column {
        Text(label, style = LameTypography.label)
        Box {
            LameSecondaryButton(options.find { it.id == selected }?.name ?: if (optional) "Tanpa wadah / tara" else "Pilih $label", { open = true }, Modifier.fillMaxWidth())
            DropdownMenu(open, { open = false }, Modifier.heightIn(max = LameSize.content)) {
                if (optional) DropdownMenuItem(text = { Text("Tanpa wadah / tara") }, onClick = { choose(null); open = false })
                options.forEach { item -> DropdownMenuItem(text = { Text(item.name) }, onClick = { choose(item.id); open = false }, modifier = Modifier.heightIn(min = LameSize.touch)) }
            }
        }
    }
}

@Composable
private fun Setup(state: FieldState, model: WeighingViewModel, busy: Boolean, supplier: String, catalog: () -> Unit, back: () -> Unit, done: (String) -> Unit) {
    var commodity by rememberSaveable { mutableStateOf<String?>(null) }
    var grade by rememberSaveable { mutableStateOf<String?>(null) }
    var preset by rememberSaveable { mutableStateOf<String?>(null) }
    var expected by rememberSaveable { mutableStateOf("") }
    Page {
        Title(state.name(supplier))
        Choice("Komoditas", state.options("COMMODITY"), commodity, { commodity = it; grade = null })
        Choice("Kategori", state.options("GRADE", commodity), grade, { grade = it })
        Choice("Wadah", state.options("PRESET"), preset, { preset = it }, true)
        LameTextField(expected, { expected = it }, "Perkiraan jumlah kemasan (opsional)", keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number))
        LameButton("Mulai timbang", { model.start(supplier, commodity!!, grade!!, preset, expected, done) }, Modifier.fillMaxWidth(), !busy && commodity != null && grade != null)
        LameSecondaryButton("Tambah komoditas, kategori, atau wadah", catalog, Modifier.fillMaxWidth())
        LameSecondaryButton("Kembali", back)
    }
}

@Composable
private fun CatalogScreen(state: FieldState, add: (String) -> Unit, back: () -> Unit) {
    Page {
        Title("Data pilihan timbang")
        for ((kind, label) in listOf("COMMODITY" to "Komoditas", "GRADE" to "Kategori", "PRESET" to "Wadah")) {
            Text(label, style = LameTypography.titleMedium)
            state.catalog.filter { it.kind == kind }.forEach { item -> LameListRow(item.name,
                when (kind) { "GRADE" -> state.name(item.parentId); "PRESET" -> "Tara ${formatWeight(item.tareWeightGrams)}"; else -> if (item.active) "Aktif" else "Tidak aktif" }) }
            LameSecondaryButton("Tambah ${label.lowercase()}", { add(kind) }, Modifier.fillMaxWidth())
        }
        LameSecondaryButton("Kembali", back)
    }
}

@Composable
private fun CatalogForm(state: FieldState, model: WeighingViewModel, busy: Boolean, kind: String, back: () -> Unit) {
    var name by rememberSaveable { mutableStateOf("") }; var parent by rememberSaveable { mutableStateOf<String?>(null) }
    var tare by rememberSaveable { mutableStateOf("") }; var phone by rememberSaveable { mutableStateOf("") }
    var address by rememberSaveable { mutableStateOf("") }; var note by rememberSaveable { mutableStateOf("") }
    val label = when (kind) { "SUPPLIER" -> "pemasok"; "COMMODITY" -> "komoditas"; "GRADE" -> "kategori"; else -> "wadah" }
    Page {
        Title("Tambah $label")
        LameTextField(name, { name = it }, "Nama $label")
        if (kind == "GRADE") Choice("Komoditas", state.options("COMMODITY"), parent, { parent = it })
        if (kind == "PRESET") LameNumericInput(tare, { tare = it }, "Tara kg (opsional)")
        if (kind == "SUPPLIER") {
            LameTextField(phone, { phone = it }, "Telepon (opsional)", keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone))
            LameTextField(address, { address = it }, "Lokasi (opsional)")
            LameTextField(note, { note = it }, "Catatan (opsional)")
        }
        LameButton("Simpan $label", { model.catalog(kind, name, parent, tare, phone, address, note, back) }, Modifier.fillMaxWidth(), !busy && name.isNotBlank() && (kind != "GRADE" || parent != null))
        LameSecondaryButton("Kembali", back)
    }
}

@Composable
private fun ActiveSession(state: FieldState, model: WeighingViewModel, busy: Boolean, id: String, review: (String) -> Unit, context: (String) -> Unit, home: () -> Unit) {
    val session = state.sessions.find { it.id == id } ?: return
    val entries = state.entries(id); val total = totals(entries)
    var weight by rememberSaveable(id) { mutableStateOf("") }; var operation by rememberSaveable(id) { mutableStateOf(newId()) }
    val saved by model.savedVersion.collectAsStateWithLifecycle(); val message by model.message.collectAsStateWithLifecycle()
    val focus = remember { FocusRequester() }; val keyboard = LocalSoftwareKeyboardController.current; val focusManager = LocalFocusManager.current
    var lastSaved by rememberSaveable(id) { mutableIntStateOf(saved) }
    LaunchedEffect(saved, busy) {
        if (!busy) {
            if (saved != lastSaved) { weight = ""; operation = newId(); lastSaved = saved }
            focus.requestFocus(); keyboard?.show()
        }
    }
    Column(Modifier.fillMaxSize().padding(horizontal = LameSpacing.medium)) {
        Column(Modifier.weight(1f).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
            Text(state.name(session.supplierId), style = LameTypography.titleMedium)
            LameSecondaryButton("${state.name(session.selectedCommodityId)} · ${state.name(session.selectedGradeId)} · Ganti", { focusManager.clearFocus(); context(id) }, Modifier.fillMaxWidth(), !busy)
            LameNumericInput(weight, { weight = it; operation = newId() }, "Kemasan #${(entries.maxOfOrNull { it.original.sequenceNumber } ?: 0) + 1} · Bruto (kg)", inputModifier = Modifier.focusRequester(focus), enabled = !busy)
            val tare = state.catalog.find { it.id == session.selectedPresetId }?.tareWeightGrams ?: 0L
            Text("${state.name(session.selectedPresetId)} · Tara ${formatWeight(tare)}", style = LameTypography.caption)
            val parsed = runCatching { parseKilograms(weight) }.getOrNull()
            if (parsed != null && unusualWeight(parsed)) Text("Berat di luar kisaran umum. Periksa angkanya.", color = LameColors.warningText, style = LameTypography.caption)
            if (parsed != null && entries.lastOrNull { !it.canceled }?.gross == parsed) Text("Berat sama dengan sebelumnya. Tetap boleh disimpan.", style = LameTypography.caption)
            LameSecondaryButton("Urungkan terakhir", { model.undo(id) }, Modifier.fillMaxWidth(), !busy && total.count > 0)
            LameSecondaryButton("Periksa sesi", { focusManager.clearFocus(); model.changeState(id, "session.review") { review(id) } }, Modifier.fillMaxWidth(), !busy && total.count > 0)
            LameSecondaryButton("Simpan sesi dan kembali", { focusManager.clearFocus(); home() }, Modifier.fillMaxWidth(), !busy)
        }
        // The routine action and totals remain reachable above the numeric keyboard.
        Column(Modifier.fillMaxWidth().padding(vertical = LameSpacing.small), verticalArrangement = Arrangement.spacedBy(LameSpacing.xs)) {
            Text("${total.count}${session.expectedCount?.let { " / $it" } ?: ""} kemasan · ${formatWeight(total.net)}", style = LameTypography.titleMedium)
            LameButton(if (busy) "Menyimpan…" else "SIMPAN", { model.save(id, weight, operation) }, Modifier.fillMaxWidth(), !busy && weight.isNotBlank())
            Text(message ?: "Data disimpan di HP terlebih dahulu", style = LameTypography.caption, color = LameColors.textSecondary)
        }
    }
}

@Composable
private fun ContextScreen(state: FieldState, model: WeighingViewModel, busy: Boolean, id: String, back: () -> Unit) {
    val session = state.sessions.find { it.id == id } ?: return
    var commodity by rememberSaveable { mutableStateOf(session.selectedCommodityId) }; var grade by rememberSaveable { mutableStateOf(session.selectedGradeId) }
    var preset by rememberSaveable { mutableStateOf(session.selectedPresetId) }
    Page {
        Title("Pilihan berikutnya")
        Choice("Komoditas", state.options("COMMODITY"), commodity, { commodity = it; grade = null })
        Choice("Kategori", state.options("GRADE", commodity), grade, { grade = it })
        Choice("Wadah", state.options("PRESET"), preset, { preset = it }, true)
        LameButton("Gunakan pilihan", { model.context(id, commodity!!, grade!!, preset, back) }, Modifier.fillMaxWidth(), !busy && commodity != null && grade != null)
        Text("Kemasan yang sudah disimpan tetap memakai pilihan dan tara sebelumnya.")
        LameSecondaryButton("Kembali", back)
    }
}

@Composable
private fun Review(state: FieldState, model: WeighingViewModel, busy: Boolean, id: String, resume: (String) -> Unit, correct: (String, String) -> Unit, home: () -> Unit) {
    val session = state.sessions.find { it.id == id } ?: return
    val entries = state.entries(id); val total = totals(entries)
    var confirm by remember { mutableStateOf(false) }
    Page {
        Title("Periksa timbang"); Text(state.name(session.supplierId)); LameStatusChip(statusLabel(session.state))
        reviewGroups(entries).entries.groupBy { it.key.first }.forEach { (commodity, groups) ->
            Text(state.name(commodity), style = LameTypography.titleMedium)
            groups.forEach { (group, groupTotal) -> LameListRow(state.name(group.second), "${groupTotal.count} kemasan · ${formatWeight(groupTotal.net)}") }
        }
        Text("${total.count} kemasan", style = LameTypography.titleMedium)
        Text("Bruto ${formatWeight(total.gross)}\nTara ${formatWeight(total.tare)}\nBersih ${formatWeight(total.net)}", style = LameTypography.numericTable)
        if (session.expectedCount != null && session.expectedCount != total.count) Text("Perkiraan ${session.expectedCount} kemasan, tercatat ${total.count}. Periksa selisih sebelum menyelesaikan.", color = LameColors.warningText)
        if (session.state !in listOf("FINALIZED", "CANCELED")) {
            LameButton("Selesaikan timbang", { confirm = true }, Modifier.fillMaxWidth(), !busy && session.state == "REVIEW" && total.count > 0)
            LameSecondaryButton("Lanjutkan timbang", { if (session.state == "REVIEW") model.changeState(id, "session.resume") { resume(id) } else resume(id) }, Modifier.fillMaxWidth(), !busy)
        }
        Text("Rincian kemasan", style = LameTypography.titleMedium)
        entries.forEach { entry ->
            LameListRow("#${entry.original.sequenceNumber} · ${state.name(entry.commodityId)} · ${state.name(entry.gradeId)}",
                "${formatWeight(entry.net)}${if (entry.canceled) " · Dibatalkan" else ""}")
            if (entry.correction != null) Text("Awal ${formatWeight(entry.original.netWeightGrams)} · ${entry.correction.reason}", style = LameTypography.caption)
            state.corrections.filter { it.entryId == entry.original.id }.forEach { c ->
                Text("${c.capturedAt} · ${c.reason} · ${formatWeight(c.netWeightGrams)} · ${if (c.userId == state.workspace?.userId) "Anda" else c.userId}", style = LameTypography.caption)
            }
            if (session.state != "CANCELED") LameSecondaryButton(if (session.state == "FINALIZED") "Buat koreksi #${entry.original.sequenceNumber}" else "Koreksi #${entry.original.sequenceNumber}", { correct(id, entry.original.id) }, Modifier.fillMaxWidth(), !busy)
        }
        SyncStatus(state, model)
        LameSecondaryButton("Kembali ke beranda", home, Modifier.fillMaxWidth())
    }
    if (confirm) AlertDialog(onDismissRequest = { confirm = false }, title = { Text("Selesaikan sesi?") },
        text = { Text("${total.count} kemasan · ${formatWeight(total.net)}. Setelah selesai, perubahan dicatat sebagai koreksi terpisah.") },
        confirmButton = { LameButton("Ya, selesai", { confirm = false; model.changeState(id, "session.finalize") }, enabled = !busy) },
        dismissButton = { LameSecondaryButton("Periksa lagi", { confirm = false }) })
}

@Composable
private fun Correction(state: FieldState, model: WeighingViewModel, busy: Boolean, id: String, entryId: String, back: () -> Unit) {
    val entry = state.entries(id).find { it.original.id == entryId } ?: return
    var commodity by rememberSaveable { mutableStateOf<String?>(entry.commodityId) }
    var grade by rememberSaveable { mutableStateOf<String?>(entry.gradeId) }
    var preset by rememberSaveable { mutableStateOf(entry.presetId) }
    var gross by rememberSaveable { mutableStateOf(kilogramsInput(entry.gross)) }; var tare by rememberSaveable { mutableStateOf(kilogramsInput(entry.tare)) }
    var reason by rememberSaveable { mutableStateOf("") }; var cancel by rememberSaveable { mutableStateOf(false) }; var confirmCancel by remember { mutableStateOf(false) }
    Page {
        Title("Koreksi #${entry.original.sequenceNumber}")
        Text("Semula ${formatWeight(entry.net)} bersih. Catatan asli tetap disimpan.")
        LameNumericInput(gross, { gross = it }, "Bruto baru (kg)")
        LameTextField(tare, { tare = it }, "Tara baru (kg)", keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal))
        LameTextField(reason, { reason = it }, "Alasan koreksi")
        Choice("Komoditas", state.options("COMMODITY"), commodity, { commodity = it; grade = null })
        Choice("Kategori", state.options("GRADE", commodity), grade, { grade = it })
        Choice("Wadah", state.options("PRESET"), preset, { preset = it }, true)
        Text("Tara di atas adalah nilai koreksi; mengganti wadah tidak mengubahnya otomatis.", style = LameTypography.caption)
        LameButton("Simpan koreksi", { model.correct(id, entryId, gross, tare, reason, false, back, commodity, grade, preset) }, Modifier.fillMaxWidth(), !busy && reason.isNotBlank() && commodity != null && grade != null)
        LameDangerButton("Batalkan kemasan", { cancel = true; confirmCancel = true }, Modifier.fillMaxWidth(), !busy && reason.isNotBlank())
        LameSecondaryButton("Kembali", back)
    }
    if (confirmCancel) AlertDialog(onDismissRequest = { confirmCancel = false }, title = { Text("Batalkan kemasan ini?") },
        text = { Text("Kemasan tidak dihitung dalam total. Nilai asli dan alasan tetap tersimpan.") },
        confirmButton = { LameDangerButton("Ya, batalkan", { confirmCancel = false; model.correct(id, entryId, kilogramsInput(entry.gross), kilogramsInput(entry.tare), reason, cancel, back) }, enabled = !busy) },
        dismissButton = { LameSecondaryButton("Kembali", { confirmCancel = false }) })
}

package id.lame.app.purchase.ui

import id.lame.app.documents.DocumentButton
import id.lame.app.documents.DocumentKind

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import id.lame.app.core.AppContainer
import id.lame.app.purchase.data.*
import id.lame.app.ui.designsystem.*
import kotlinx.serialization.json.*
import java.util.UUID

@Composable
fun PurchaseApp(container: AppContainer, onFinance: () -> Unit = {}, onInventory: () -> Unit = {}, onSales: () -> Unit = {}, initialBusiness: String? = null, onField: () -> Unit) {
    val model: PurchaseViewModel = viewModel(key = "purchase-$initialBusiness", factory = viewModelFactory { initializer { PurchaseViewModel(container) } })
    val state by model.state.collectAsStateWithLifecycle()
    LaunchedEffect(initialBusiness) { initialBusiness?.let(model::selectBusiness) }
    if (initialBusiness != null && (state.business != initialBusiness || !state.ready)) { Text("Menyiapkan usaha..."); return }
    var route by rememberSaveable { mutableStateOf("home") }
    var purchaseId by rememberSaveable { mutableStateOf("") }
    var segmentId by rememberSaveable { mutableStateOf("") }
    var reconnect by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(purchaseId) {
        if (purchaseId.isNotEmpty() && state.workspace?.purchase?.id != purchaseId) model.open(purchaseId)
    }
    LaunchedEffect(state.workspace?.purchase?.id) {
        state.workspace?.let { if (purchaseId != it.purchase.id) { purchaseId = it.purchase.id; route = "workspace" } }
    }
    fun home() { route = "home"; purchaseId = ""; model.home() }
    fun back() { if (route in setOf("price", "assign", "review", "history", "adjust", "source", "cancel")) route = "workspace" else home() }
    BackHandler { if (route == "home") onField() else back() }
    Scaffold(containerColor = LameColors.canvas, topBar = { LameModuleBar("Pembelian", { if(route == "home") onField() else back() }, { route = "about" }) }) { insets ->
        Column(Modifier.padding(insets).consumeWindowInsets(insets).imePadding()) {
            key(route, purchaseId) {
            PurchasePage {
                if (state.busy) { Text("Menyimpan atau memuat…", style = LameTypography.label) }
                state.error?.let { Text(it, color = LameColors.danger, modifier = Modifier.testTag("purchase-error")); LameSecondaryButton("Tutup pesan", model::dismiss) }
                state.message?.let { Text(it, color = LameColors.info); LameSecondaryButton("Tutup pemberitahuan", model::dismiss) }
                if (!state.ready) { Text("Menyiapkan data di HP…"); return@PurchasePage }
                if (route == "home") LameActionRow("Penjualan dan Piutang", onSales, enabled = !state.busy, icon = LameIcons.receipt)
                if (route == "home") LameActionRow("Stok", onInventory, enabled = !state.busy, icon = LameIcons.stock)
                if (route == "home") LameActionRow("Keuangan pemasok", onFinance, enabled = !state.busy, icon = LameIcons.wallet)
                if (state.business == null || state.accessRequired || reconnect) {
                    OwnerEnrollment(state.busy, state.accessRequired, { token -> model.enroll(token); reconnect = false }, onField)
                    return@PurchasePage
                }
                if (route == "about") {
                    PurchaseTitle("Akses pemilik/admin")
                    Text("Pilot satu HP penulis per pembelian. Pemindahan HP atau antrean bermasalah harus ditangani bersama pengelola. Riwayat asli tetap disimpan.")
                    LameSecondaryButton("Perbarui akses pemilik/admin", { reconnect = true })
                    LameSecondaryButton("Buka pencatatan timbang", onField)
                    LameSecondaryButton("Kembali ke pembelian", { home() })
                    return@PurchasePage
                }
                if (route == "remote") {
                    RemotePurchase(state)
                    LameSecondaryButton("Kembali ke pembelian", { home() })
                    return@PurchasePage
                }
                if (route == "home") {
                    PurchaseHome(state, model, { purchaseId = it; route = "workspace" }, { model.remote(it); route = "remote" })
                    return@PurchasePage
                }
                val w = state.workspace
                if (w == null || w.purchase.id != purchaseId) {
                    Text("Rincian belum tersedia. Tidak ada tindakan pembelian yang dapat dilakukan tanpa snapshot lengkap.")
                    LameSecondaryButton("Kembali ke pembelian", { home() }); return@PurchasePage
                }
                PurchaseScreenIntent(w, route, segmentId) { operation ->
                    when (route) {
                        "workspace" -> Workspace(w, state.busy, model,
                            { segmentId = it; route = "price" }, { segmentId = it; route = "assign" }, { route = it }, operation)
                        "price" -> LameSheet("Harga pembelian", { route = "workspace" }) {
                            state.error?.let { Text(it, color = LameColors.danger) }
                            state.message?.let { Text(it, color = LameColors.info) }
                            PriceEditor(w, segmentId, state.busy) { amount, final, reason, zero ->
                                model.price(segmentId, amount, final, reason, zero, operation)
                            }
                        }
                        "assign" -> AssignmentEditor(w, segmentId, state.busy) { model.assign(segmentId, it, operation) }
                        "review" -> LameSheet("Review pembelian", { route = "workspace" }) {
                            state.error?.let { Text(it, color = LameColors.danger) }
                            state.message?.let { Text(it, color = LameColors.info) }
                            PurchaseReviewScreen(w, state.busy, { model.review(operation) }, {
                                model.finalize(operation, w.purchase.revision, (w.adjustment?.reviewDigest ?: w.purchase.reviewDigest).orEmpty())
                            })
                        }
                        "history" -> PurchaseHistory(w)
                        "adjust" -> AdjustmentEditor(w, state.busy) { model.adjustment(it, operation); route = "workspace" }
                        "source" -> SourceReview(w, state.busy, { model.download(w.purchase.sessionId) }, { model.refresh(operation); route = "workspace" })
                        "cancel" -> ReasonAction(if (w.adjustment != null) "Batalkan usulan penyesuaian" else if (w.purchase.state == "CANCELED") "Buka kembali draf" else "Batalkan draf", state.busy) { model.cancel(it, operation); route = "workspace" }
                    }
                }
                if (route != "workspace") LameSecondaryButton("Kembali ke rincian", { route = "workspace" }, Modifier.fillMaxWidth())
                LameSecondaryButton("Daftar pembelian", { home() }, Modifier.fillMaxWidth())
            }
            }
        }
    }
}

/** Late Room revisions must not erase typed form text. A new command intent and
 * the review screen's confirmation still bind to the latest displayed revision. */
@Composable
internal fun PurchaseScreenIntent(w: PurchaseWorkspace, route: String, segment: String, content: @Composable (String) -> Unit) {
    key(w.purchase.id, route, segment) {
        val operation = rememberSaveable(w.purchase.revision) { UUID.randomUUID().toString() }
        content(operation)
    }
}

@Composable
internal fun PurchasePage(content: @Composable ColumnScope.() -> Unit) {
    Box(Modifier.fillMaxSize(), contentAlignment = Alignment.TopCenter) {
        Column(Modifier.widthIn(max = LameSize.content).fillMaxWidth().verticalScroll(rememberScrollState()).padding(LameSpacing.medium),
            verticalArrangement = Arrangement.spacedBy(LameSpacing.medium), content = content)
    }
}
@Composable private fun PurchaseTitle(title: String) { Text(title, style = LameTypography.workspaceTitle) }
@Composable
internal fun OwnerEnrollment(busy: Boolean, expired: Boolean, enroll: (String) -> Unit, back: () -> Unit) {
    var token by remember { mutableStateOf("") } // Never saved in instance state, Room, or logs.
    PurchaseTitle("Hubungkan pemilik/admin")
    Text(if (expired) "Akses perlu diperbarui. Data pembelian tetap tersimpan di HP." else "Gunakan kredensial pembelian pilot dari pengelola. Kredensial petugas timbang tidak memberi akses pembelian.")
    LameTextField(token, { token = it }, "Kredensial pembelian", visualTransformation = PasswordVisualTransformation(), enabled = !busy)
    LameButton("Hubungkan akses pembelian", { val value = token; token = ""; enroll(value) }, Modifier.fillMaxWidth(), enabled = !busy && token.isNotBlank())
    LameSecondaryButton("Kembali ke pencatatan timbang", back)
}

internal fun purchaseStatus(state: String, sync: String): String = when {
    sync == "CONFLICT" -> "Perlu diperiksa"
    sync == "ACCESS_REQUIRED" -> "Akses perlu diperbarui"
    state == "FINALIZED" && sync != "SYNCED" -> "Pembelian final di HP — belum terkirim"
    state == "FINALIZED" -> "Pembelian diterima server"
    state == "CANCELED" -> "Draf dibatalkan"
    state == "REVIEW" -> "Menunggu konfirmasi"
    else -> "Draf di HP"
}

@Composable
private fun PurchaseHome(state: PurchaseUiState, model: PurchaseViewModel, open: (String) -> Unit, remote: (String) -> Unit) {
    var search by rememberSaveable { mutableStateOf("") }
    var finalOnly by rememberSaveable { mutableStateOf(false) }
    PurchaseTitle("Pembelian")
    Text("Pilih timbangan selesai, lalu buat pembelian secara terpisah.")
    LameTextField(search, { search = it }, "Cari pemasok atau ID pembelian")
    FlowRow(horizontalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
        FilterChip(!finalOnly, { finalOnly = false }, { Text("Semua status") })
        FilterChip(finalOnly, { finalOnly = true }, { Text("Final") })
    }
    LameSecondaryButton("Perbarui daftar dari server", model::discover, Modifier.fillMaxWidth(), !state.busy)
    LameSecondaryButton("Kirim ulang antrean", model::retry, Modifier.fillMaxWidth(), !state.busy)
    if (state.purchases.isEmpty()) LameEmptyState("Belum ada pembelian di HP", "Unduh rincian timbangan selesai untuk mulai bekerja, termasuk saat offline.", LameIcons.history)
    state.purchases.filter { (it.supplier.contains(search, true) || it.id.contains(search, true)) && (!finalOnly || it.state == "FINALIZED") }.forEach { row ->
        LameActionRow("Buka pembelian ${row.supplier}", { open(row.id) }, detail = purchaseStatus(row.state, row.sync), enabled = !state.busy)
        if (row.sourceChanged) Text("Timbangan sumber berubah", color = LameColors.warningText)
    }
    state.remote.filter { remote -> state.purchases.none { it.id == remote.text("id") } }.forEach { row ->
        LameListRow("Pembelian server ${row.text("id").take(8)}", "${row.text("state")} · hanya lihat saat online")
        LameSecondaryButton("Lihat pembelian server ${row.text("id").take(8)}", { remote(row.text("id")) }, Modifier.fillMaxWidth(), !state.busy)
    }
    Text("Timbangan selesai", style = LameTypography.titleMedium)
    if (state.sources.isEmpty()) Text("Belum ada sumber lengkap yang siap dipilih. Perbarui daftar saat online; tidak ada pembelian yang dibuat otomatis.")
    state.sources.forEach { choice -> key(choice.id) {
        val operation = rememberSaveable { UUID.randomUUID().toString() }
        LameListRow(choice.supplier, "Sesi ${choice.id.take(8)} · revisi ${choice.revision}")
        if (choice.cached == null) {
            Text("Rincian belum lengkap di HP. Unduh saat online sebelum membuat pembelian.")
            if (choice.localDependency != null) LameSecondaryButton("Salin rincian timbang dari HP ini", { model.copyLocal(choice) }, Modifier.fillMaxWidth(), !state.busy)
            LameButton("Unduh rincian ${choice.supplier}", { model.download(choice.id) }, Modifier.fillMaxWidth().testTag("download-${choice.id}"), !state.busy)
        } else {
            Text("${choice.cached.entryCount} kemasan · rincian lengkap tersimpan")
            LameButton("Buat pembelian ${choice.supplier}", { model.create(choice.cached, operation) }, Modifier.fillMaxWidth().testTag("create-${choice.id}"), !state.busy)
        }
    } }
}

@Composable
internal fun PurchaseSummary(w: PurchaseWorkspace) {
    PurchaseTitle(if (w.adjustment != null) "Usulan penyesuaian" else "Rincian pembelian")
    Text(w.supplier, style = LameTypography.titleMedium)
    LameStatusChip(purchaseStatus(w.purchase.state, w.purchase.syncState), status = when(w.purchase.syncState) { "SYNCED" -> LameStatus.Success; "CONFLICT", "ACCESS_REQUIRED" -> LameStatus.Danger; else -> LameStatus.Warning })
    w.total?.let { LameSummaryPanel(Modifier.fillMaxWidth()) {
        Text(if (w.finalized) "Total pembelian saat ini" else "Subtotal / total usulan", style = LameTypography.label)
        Text(formatMoney(it), style = LameTypography.amount)
        Text("${w.entries.size} kemasan · ${formatWeight(w.net)} bersih", style = LameTypography.caption)
    } }
    LameFact("Kemasan", w.entries.size.toString())
    LameFact("Berat bersih", formatWeight(w.net))
    if (w.purchase.syncState != "SYNCED") Text("Tersimpan di HP. Penerimaan server masih memerlukan pemeriksaan akses dan sumber.", style = LameTypography.caption)
}

@Composable
internal fun PurchaseLine(w: PurchaseWorkspace, line: PurchaseLineView) {
    HorizontalDivider(color = LameColors.border)
    Text(line.segment.label.ifBlank { "Segmen harga" }, style = LameTypography.titleMedium)
    Text("${w.name(line.segment.commodityId)} · ${w.name(line.segment.gradeId)}", style = LameTypography.label)
    LameFact("${line.entries.size} kemasan", formatWeight(line.grams))
    LameFact(if (line.price?.status == "FINAL") "Harga final / kg" else "Harga sementara / kg",
        line.price?.rupiahPerKg?.let(::formatMoney) ?: "Belum ditentukan")
    LameFact("Subtotal", line.amount?.let(::formatMoney) ?: "Belum diketahui")
}

@Composable
private fun Workspace(w: PurchaseWorkspace, busy: Boolean, model: PurchaseViewModel, price: (String) -> Unit,
    assign: (String) -> Unit, navigate: (String) -> Unit, operation: String) {
    PurchaseSummary(w)
    TextButton(model::retry, enabled = !busy) { Text("Kirim ulang antrean") }
    w.blocker?.let { Text(purchaseProblem(it), color = LameColors.warningText) }
    if (w.conflicts.isNotEmpty()) Text("Kode pemeriksaan: ${w.conflicts.joinToString()}. Hubungi pengelola; jangan hapus data aplikasi.")
    LameActionRow("Periksa timbangan sumber", { navigate("source") }, enabled = !busy)
    if (w.adjustment != null) Text("Alasan: ${w.adjustment.reason}")
    val editable = w.writable && !w.finalized && w.purchase.state != "CANCELED" && w.head.id == w.source.id
    if (w.unassigned > 0) {
        Text("${w.unassigned} kemasan belum masuk segmen harga", color = LameColors.warningText)
        LameButton("Kelompokkan kemasan menurut komoditas dan grade", { model.groups(operation) }, Modifier.fillMaxWidth(), !busy && editable)
    }
    w.lines.forEach { line ->
        PurchaseLine(w, line)
        if (editable) {
            LameSecondaryButton("Atur harga ${line.segment.label}", { price(line.segment.id) }, Modifier.fillMaxWidth(), !busy)
            LameSecondaryButton("Pilih kemasan ${line.segment.label}", { assign(line.segment.id) }, Modifier.fillMaxWidth(), !busy)
        }
    }
    if (editable) {
        Text("Tambah segmen harga", style = LameTypography.titleMedium)
        Text("Pisahkan kesepakatan harga tanpa mengubah hasil timbang. Pilih kelompok, lalu beri nama segmen.")
        var label by rememberSaveable { mutableStateOf("") }
        LameTextField(label, { label = it }, "Nama segmen baru")
        w.entries.filter { it.status == "ACTIVE" }.map { it.commodityId to it.gradeId }.distinct().forEach { group ->
            LameSecondaryButton("Tambah segmen ${w.name(group.first)} / ${w.name(group.second)}", { model.segment(group.first, group.second, label, operation) }, Modifier.fillMaxWidth(), !busy && label.isNotBlank())
        }
        LameButton("Tinjau pembelian", { navigate("review") }, Modifier.fillMaxWidth(), !busy)
    }
    LameActionRow("Riwayat pembelian", { navigate("history") }, enabled = !busy)
    if (w.finalized) LameButton("Buat penyesuaian", { navigate("adjust") }, Modifier.fillMaxWidth(), !busy && w.writable)
    if ((!w.finalized || w.adjustment != null) && w.writable) LameSecondaryButton(if (w.purchase.state == "CANCELED") "Buka kembali draf" else "Batalkan draf atau usulan", { navigate("cancel") }, Modifier.fillMaxWidth(), !busy)
}

@Composable
internal fun PriceEditor(w: PurchaseWorkspace, segment: String, busy: Boolean, save: (String, Boolean, String, Boolean) -> Unit) {
    val line = w.lines.single { it.segment.id == segment }
    var amount by rememberSaveable { mutableStateOf(line.price?.rupiahPerKg?.toString().orEmpty()) }
    var final by rememberSaveable { mutableStateOf(line.price?.status == "FINAL") }
    var reason by rememberSaveable { mutableStateOf("") }
    var zero by rememberSaveable { mutableStateOf(false) }
    PurchaseTitle("Harga segmen")
    Text("${line.segment.label} · ${w.name(line.segment.commodityId)} / ${w.name(line.segment.gradeId)}")
    Text("${line.entries.size} kemasan"); WeightText(line.grams)
    LameTextField(amount, { amount = it; zero = false }, "Harga Rupiah per kg", keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number))
    Text("Masukkan bilangan bulat tanpa pemisah. Kosong berarti belum ditentukan dan tidak dapat difinalkan.")
    LameSecondaryButton(if (final) "Harga final dipilih — ubah ke sementara" else "Harga sementara dipilih — ubah ke final", { final = !final }, Modifier.fillMaxWidth(), !busy)
    LameTextField(reason, { reason = it }, "Alasan harga / perubahan")
    if (amount == "0") ConfirmChoice("Saya menyetujui harga nol untuk segmen ini", zero, { zero = it }, !busy)
    LameButton("Simpan harga", { save(amount, final, reason, zero) }, Modifier.fillMaxWidth(), !busy && w.writable)
    Text("Riwayat harga segmen", style = LameTypography.titleMedium)
    if (line.history.isEmpty()) Text("Belum ada harga tersimpan.")
    line.history.forEach { p -> LameListRow(if (p.rupiahPerKg == null) "Belum ditentukan" else "${formatMoney(p.rupiahPerKg)}/kg", "${if (p.status == "FINAL") "Final" else "Sementara"} · ${p.reason.ifBlank { "Harga awal" }}") }
}

@Composable
private fun AssignmentEditor(w: PurchaseWorkspace, segment: String, busy: Boolean, save: (String) -> Unit) {
    val line = w.lines.single { it.segment.id == segment }
    var range by rememberSaveable { mutableStateOf("") }
    PurchaseTitle("Pilih kemasan")
    Text(line.segment.label, style = LameTypography.titleMedium)
    Text("Pilih rentang atau beberapa nomor, misalnya 1-10,12. Kemasan dipindahkan ke segmen ini; berat aslinya tetap.")
    LameTextField(range, { range = it }, "Nomor kemasan", keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Text))
    LameButton("Simpan pilihan kemasan", { save(range) }, Modifier.fillMaxWidth(), !busy && range.isNotBlank() && w.writable)
    val eligible = w.entries.filter { it.status == "ACTIVE" && it.commodityId == line.segment.commodityId && it.gradeId == line.segment.gradeId }
    LameSecondaryButton("Pilih semua kemasan kelompok ini", { range = eligible.joinToString(",") { it.sequence.toString() } }, Modifier.fillMaxWidth(), !busy)
    var page by rememberSaveable { mutableIntStateOf(0) }
    Text("Rincian kemasan halaman ${page + 1}. Pemilihan rentang berlaku untuk seluruh kelompok.")
    if (page > 0) LameSecondaryButton("Kemasan sebelumnya", { page-- })
    if ((page + 1) * 100 < eligible.size) LameSecondaryButton("Kemasan berikutnya", { page++ })
    eligible.drop(page * 100).take(100).forEach { e ->
        val selected = line.entries.any { it.entryId == e.entryId }
        val assigned = w.lines.find { l -> l.entries.any { it.entryId == e.entryId } }?.segment?.label ?: "Belum dipilih"
        LameListRow("Kemasan ${e.sequence} · ${formatWeight(e.net)}", if (selected) "Di segmen ini" else assigned)
    }
}

@Composable
internal fun PurchaseReviewScreen(w: PurchaseWorkspace, busy: Boolean, review: () -> Unit, finalize: () -> Unit) {
    var confirm by rememberSaveable(w.purchase.revision) { mutableStateOf(false) }
    PurchaseTitle(if (w.adjustment == null) "Tinjau pembelian" else "Tinjau penyesuaian")
    Text(w.supplier, style = LameTypography.titleMedium)
    Text("${w.entries.size} kemasan · revisi sumber ${w.source.revision}"); WeightText(w.net)
    w.lines.filter { it.entries.isNotEmpty() }.forEach { line ->
        LameListRow("${w.name(line.segment.commodityId)} / ${w.name(line.segment.gradeId)} · ${line.segment.label}",
            "${line.entries.size} kemasan · ${formatWeight(line.grams)} · ${line.price?.rupiahPerKg?.let { "${formatMoney(it)}/kg" } ?: "Belum ada harga"}")
        Text(if (line.price?.status == "FINAL") "Harga final" else "Harga sementara / belum ditentukan")
        line.amount?.let { MoneyText(it) }
    }
    Text("Subtotal = total pembelian; belum ada biaya atau potongan.")
    w.total?.let { MoneyText(it, Modifier.testTag("purchase-total")) }
    if (w.adjustment != null) {
        w.versions.lastOrNull()?.let { Text("Total sebelumnya"); MoneyText(it.total) }
        w.delta?.let { Text("Perubahan nilai pembelian: ${if (it > 0) "+" else ""}${formatMoney(it)}") }
        Text("Alasan: ${w.adjustment.reason}")
    }
    Text("Sumber adalah snapshot lengkap terakhir yang tersimpan. Saat offline, server memeriksa kembali perubahan sumber ketika dikirim.")
    w.blocker?.let { Text(purchaseProblem(it), color = LameColors.warningText) }
    if (w.finalized) { Text("Pembelian sudah final di HP. Lihat status pengirimannya di rincian."); return }
    if (!w.reviewed) LameButton("Periksa dan simpan tinjauan", review, Modifier.fillMaxWidth(), !busy && w.blocker == null && w.writable)
    else {
        ConfirmChoice("Saya menyetujui pembelian ${w.supplier} sebesar ${w.total?.let(::formatMoney) ?: "—"}", confirm, { confirm = it }, !busy && w.blocker == null)
        LameButton(if (w.adjustment == null) "Finalkan pembelian" else "Terapkan penyesuaian", finalize, Modifier.fillMaxWidth(), !busy && confirm && w.blocker == null && w.writable)
    }
}

@Composable
private fun ConfirmChoice(label: String, checked: Boolean, onChange: (Boolean) -> Unit, enabled: Boolean) {
    // A full-width named action remains reachable with large fonts; no tiny checkbox target.
    LameSecondaryButton(if (checked) "Disetujui: $label" else label, { onChange(!checked) }, Modifier.fillMaxWidth().heightIn(min = LameSize.touch), enabled)
}

@Composable
private fun PurchaseHistory(w: PurchaseWorkspace) {
    PurchaseTitle("Riwayat pembelian")
    Text(w.supplier)
    if (w.versions.isEmpty()) Text("Belum ada versi final. Harga dan usulan masih berupa draf.")
    w.versions.forEachIndexed { index, v ->
        Text(if (index == 0) "Pembelian asli" else "Penyesuaian ${index}", style = LameTypography.titleMedium)
        MoneyText(v.total)
        if (index > 0) {
            Text("Nilai sebelumnya"); MoneyText(w.versions[index - 1].total)
            Text("Perubahan nilai pembelian: ${if (v.delta > 0) "+" else ""}${formatMoney(v.delta)}")
            Text("Alasan: ${w.adjustmentHistory[v.adjustmentId]?.reason.orEmpty()}")
        }
        Text("Revisi pembelian ${v.revision} · ${if (v.revision <= w.purchase.acceptedRevision) "Diterima server" else "Final di HP, belum terkirim"}")
        if (v.revision <= w.purchase.acceptedRevision) DocumentButton(DocumentKind.PURCHASE_FINAL, w.purchase.businessId, w.purchase.id, v.id)
        val lines = Json.parseToJsonElement(v.canonical).jsonObject.getValue("segments").jsonArray
        val names = w.versionNames[v.sourceId].orEmpty()
        lines.forEach { line -> val a = line.jsonArray
            LameListRow("${names[a[1].jsonPrimitive.content] ?: "Nama belum tersedia"} / ${names[a[2].jsonPrimitive.content] ?: "Nama belum tersedia"}",
                "${a[6].jsonArray.size} kemasan · ${formatWeight(a[7].jsonPrimitive.long)} · ${formatMoney(a[5].jsonPrimitive.long)}/kg")
            MoneyText(a[8].jsonPrimitive.long)
        }
        HorizontalDivider(color = LameColors.border)
    }
    Text("Riwayat ini menunjukkan nilai pembelian, bukan pembayaran atau saldo utang.")
}

@Composable
private fun AdjustmentEditor(w: PurchaseWorkspace, busy: Boolean, create: (String) -> Unit) {
    PurchaseTitle("Penyesuaian pembelian")
    Text("Versi final asli tetap utuh. Usulan baru harus ditinjau dan disetujui sebelum berlaku.")
    w.versions.firstOrNull()?.let { Text("Nilai pembelian asli"); MoneyText(it.total) }
    w.versions.lastOrNull()?.let { Text("Nilai pembelian saat ini"); MoneyText(it.total) }
    if (w.head.id != w.source.id) { Text("Usulan memakai koreksi timbang berikut:"); SourceChanges(w) }
    ReasonAction("Mulai usulan penyesuaian", busy || !w.writable, create)
}

@Composable
private fun ReasonAction(label: String, busy: Boolean, action: (String) -> Unit) {
    var reason by rememberSaveable { mutableStateOf("") }
    LameTextField(reason, { reason = it }, "Alasan")
    LameButton(label, { action(reason) }, Modifier.fillMaxWidth(), !busy && reason.isNotBlank() && reason.length <= 500)
}

@Composable
private fun SourceReview(w: PurchaseWorkspace, busy: Boolean, download: () -> Unit, refresh: () -> Unit) {
    var acknowledge by rememberSaveable(w.head.id) { mutableStateOf(false) }
    PurchaseTitle("Timbangan sumber")
    Text("Snapshot pembelian revisi ${w.source.revision}. Snapshot terbaru di HP revisi ${w.head.revision}.")
    LameSecondaryButton("Unduh sumber terbaru", download, Modifier.fillMaxWidth(), !busy)
    if (w.changes.isEmpty()) Text("Belum ada perbedaan dalam snapshot yang tersimpan. Periksa server saat online.") else {
        SourceChanges(w)
        if (w.finalized) Text("Pembelian final tetap utuh. Gunakan Buat penyesuaian untuk meninjau dampak koreksi ini.")
        else if (w.adjustment != null) Text("Batalkan usulan lama, kemudian buat usulan baru dari sumber terbaru.")
        else {
            ConfirmChoice("Saya telah memeriksa koreksi; pilihan kemasan perlu diatur ulang", acknowledge, { acknowledge = it }, !busy)
            LameButton("Gunakan sumber terbaru pada draf", refresh, Modifier.fillMaxWidth(), acknowledge && !busy && w.writable)
        }
    }
}
@Composable private fun SourceChanges(w: PurchaseWorkspace) {
    var page by rememberSaveable(w.head.id) { mutableIntStateOf(0) }
    Text("${w.changes.size} kemasan berubah · halaman ${page + 1}")
    if (page > 0) LameSecondaryButton("Koreksi sebelumnya", { page-- })
    if ((page + 1) * 100 < w.changes.size) LameSecondaryButton("Koreksi berikutnya", { page++ })
    w.changes.drop(page * 100).take(100).forEach { c ->
        LameListRow("Kemasan ${c.sequence}", "Sebelum: ${c.before?.let { sourceDescription(it, w.names) } ?: "Belum ada"}\nSesudah: ${c.after?.let { sourceDescription(it, w.headNames) } ?: "Tidak ada"}")
    }
}
private fun sourceDescription(entry: id.lame.app.purchase.PurchaseEntry, names: Map<String, String>) =
    "${names[entry.commodityId] ?: "Komoditas"} / ${names[entry.gradeId] ?: "Grade"} · bruto ${formatWeight(entry.gross)} · tara ${formatWeight(entry.tare)} · bersih ${formatWeight(entry.net)} · ${if (entry.status == "ACTIVE") "Aktif" else "Dibatalkan"}"
@Composable private fun RemotePurchase(state: PurchaseUiState) {
    PurchaseTitle("Pembelian dari server")
    Text("Hanya lihat saat online. Pengeditan tetap di HP penulis asal; pemulihan harus didampingi pengelola.")
    state.remoteDetail?.let { d ->
        Text(d.text("supplier_name"), style = LameTypography.titleMedium)
        Text("${d.text("state")} · revisi sumber ${d.text("source_revision")}")
        if (d["source_changed"]?.jsonPrimitive?.booleanOrNull == true) Text("Timbangan sumber berubah", color = LameColors.warningText)
        if (state.remoteVersions.isEmpty()) {
            Text("Draf di server; total belum difinalkan.")
            val segments = d["segments"]?.jsonArray.orEmpty().map { it.jsonObject }.associateBy { it.text("id") }
            val prices = d["price_history"]?.jsonArray.orEmpty().map { it.jsonObject }.associateBy { it.text("id") }
            d["draft_lines"]?.jsonArray?.forEach { raw -> val line = raw.jsonObject
                val price = prices[line.text("price_version_id")]
                val amount = price?.get("unit_price_rupiah_per_kg")?.jsonPrimitive?.longOrNull
                LameListRow(segments[line.text("segment_id")]?.text("label").orEmpty().ifBlank { "Segmen harga" },
                    "${amount?.let { "${formatMoney(it)}/kg" } ?: "Harga belum ditentukan"} · ${if (price?.text("status") == "FINAL") "Final" else "Sementara"}")
            }
        }
    }
    state.remoteVersions.forEachIndexed { index, v ->
        Text(if (index == 0) "Pembelian asli" else "Penyesuaian $index", style = LameTypography.titleMedium)
        v["grand_total_rupiah"]?.jsonPrimitive?.longOrNull?.let { MoneyText(it) }
        val source = state.remoteDetail?.text("id").orEmpty()
        if (state.business != null && source.isNotEmpty() && v.text("id").isNotEmpty()) DocumentButton(DocumentKind.PURCHASE_FINAL, state.business, source, v.text("id"))
        if (index > 0) {
            v["delta_rupiah"]?.jsonPrimitive?.longOrNull?.let { Text("Perubahan nilai pembelian: ${if (it > 0) "+" else ""}${formatMoney(it)}") }
            Text("Alasan: ${v.text("reason")}")
        }
        v["lines"]?.jsonArray?.forEach { line -> val l = line.jsonObject
            LameListRow(l.text("segment_id").take(8), "${l.text("commodity_name")} / ${l.text("grade_name")}")
            l["net_grams"]?.jsonPrimitive?.longOrNull?.let { WeightText(it) }
            l["subtotal_rupiah"]?.jsonPrimitive?.longOrNull?.let { MoneyText(it) }
        }
    }
}

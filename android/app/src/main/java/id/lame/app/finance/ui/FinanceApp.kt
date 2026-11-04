package id.lame.app.finance.ui

import id.lame.app.documents.DocumentButton
import id.lame.app.documents.DocumentKind

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import id.lame.app.core.AppContainer
import id.lame.app.core.network.ConnectivityObserver
import id.lame.app.finance.*
import id.lame.app.finance.data.*
import id.lame.app.ui.designsystem.*
import java.text.DateFormat
import java.util.Date

@Composable
fun FinanceApp(container: AppContainer, initialBusiness: String? = null, onExit: () -> Unit) {
    val model: FinanceViewModel = viewModel(key = "finance-$initialBusiness", factory = viewModelFactory { initializer {
        FinanceViewModel(container.financeRepository, container.financeTransport, container::enrollFinance)
    } })
    val entry by model.state.collectAsStateWithLifecycle()
    LaunchedEffect(initialBusiness) { initialBusiness?.let(model::selectBusiness) }
    if (initialBusiness != null && (entry.business != initialBusiness || !entry.ready)) { Text("Menyiapkan usaha..."); return }
    val context = LocalContext.current
    val connectivity = remember(context) { ConnectivityObserver(context) }
    val offline by connectivity.offline.collectAsStateWithLifecycle(false)
    FinanceScreen(model, offline, onExit)
}

@Composable
fun FinanceScreen(model: FinanceViewModel, offline: Boolean, onExit: () -> Unit) {
    val s by model.state.collectAsStateWithLifecycle()
    val keyboard = LocalSoftwareKeyboardController.current
    BackHandler { keyboard?.hide(); if (s.route == "home") onExit() else model.navigate("home") }
    Scaffold(containerColor = LameColors.canvas, topBar = { LameModuleBar("Saldo & kasbon", { keyboard?.hide(); if(s.route == "home") onExit() else model.navigate("home") }, { model.navigate("access") }) }) { insets ->
        Column(Modifier.padding(insets).consumeWindowInsets(insets).imePadding()) {
            LameOfflineIndicator(offline, message = "Offline. Catatan tersimpan di HP; pengiriman menunggu jaringan.")
            key(s.route, s.supplier, s.form?.operationId) {
                Column(Modifier.fillMaxWidth().weight(1f).verticalScroll(rememberScrollState()).padding(LameSpacing.medium), horizontalAlignment = Alignment.CenterHorizontally) {
                    Column(Modifier.widthIn(max = LameSize.content).fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(LameSpacing.medium)) {
                        if (s.route != "form") Text(if (s.route == "home") "Keuangan pemasok" else "Rincian pemasok", style = LameTypography.workspaceTitle)
                        if (s.busy) Text("Menyimpan atau memuat…", style = LameTypography.label)
                        s.error?.let { Text(it, color = LameColors.danger, modifier = Modifier.testTag("finance-error")) }
                        s.message?.let { Text(it, color = LameColors.info) }
                        val w = s.workspace
                        when {
                            !s.ready -> Text("Menyiapkan data di perangkat…")
                            w == null || s.route == "access" -> FinanceEnrollment(s, model)
                            else -> {
                                if (w.access.cutover != "ACTIVE") Text(financeProblem("FINANCE_INACTIVE"), color = LameColors.warningText)
                                if ("finance.read" !in w.scopes) Text("Izin membaca saldo dan riwayat belum tersedia. Izin mencatat tidak memberikan akses baca keuangan.")
                                when (s.route) {
                                    "detail" -> FinanceDetail(s, model)
                                    "form" -> LameSheet("Catatan keuangan", { keyboard?.hide(); model.navigate("home") }) {
                                        s.error?.let { Text(it, color = LameColors.danger) }
                                        s.message?.let { Text(it, color = LameColors.info) }
                                        FinanceForm(s, model)
                                    }
                                    "operations" -> {
                                        Text("Catatan di perangkat", style = LameTypography.titleMedium)
                                        Text("Jangan catat ulang transaksi yang belum pasti hasilnya. Kirim ulang selalu memakai antrean asli.")
                                        LameSecondaryButton("Kirim ulang antrean asli", model::retry, Modifier.fillMaxWidth(), !s.busy)
                                        if (w.operations.isEmpty()) Text("Belum ada operasi tersimpan.")
                                        w.operations.asReversed().forEach { FinanceOperationRow(it, w.suppliers.find { supplier -> supplier.id == it.intent.supplierId }?.name) }
                                    }
                                    else -> {
                                        if (s.businesses.size > 1) s.businesses.forEach { b -> LameSecondaryButton("Usaha ${b.takeLast(8)}${if (b == s.business) " · aktif" else ""}", { model.selectBusiness(b) }, Modifier.fillMaxWidth(), !s.busy) }
                                        Text("Saldo terakhir diketahui", style = LameTypography.label)
                                        Text("Belum termasuk catatan yang menunggu server.", style = LameTypography.caption, color = LameColors.textSecondary)
                                        TextButton(model::refresh, enabled = !s.busy) { Text("Perbarui pemasok dan saldo") }
                                        if (w.suppliers.isEmpty()) Text("Daftar pemasok belum diunduh. Hubungkan jaringan untuk memperbarui; tidak ada saldo yang dianggap nol.")
                                        w.suppliers.forEach { supplier ->
                                            LameActionRow(supplier.name, { model.open(supplier.id) },
                                                value = w.positions.find { it.supplierId == supplier.id }?.let { "Posisi bersih ${formatMoney(it.net)}" }, detail =
                                                w.positions.find { it.supplierId == supplier.id }?.let { p ->
                                                    "Utang ${formatMoney(p.payable)} · Kasbon ${formatMoney(p.advance)}\nDiperbarui ${financeDateLabel(p.fetchedAt)}"
                                                } ?: if ("finance.read" in w.scopes) "Saldo belum diunduh" else "Saldo tidak tersedia untuk izin ini")
                                            if (!supplier.active) Text("Pemasok nonaktif · kewajiban lama tetap dapat dicatat", style = LameTypography.caption)

                                        }
                                    }
                                }
                                if (w.draft != null && s.route != "form") LameSecondaryButton("Lanjutkan catatan tersimpan", model::resume, Modifier.fillMaxWidth(), !s.busy)
                                if (s.route != "operations") LameActionRow("Status operasi", { model.navigate("operations") }, enabled = !s.busy)
                            }
                        }
                        if (s.route != "home") TextButton({ keyboard?.hide(); model.navigate("home") }, enabled = !s.busy) { Text("Daftar pemasok") }
                    }
                }
            }
        }
    }
}

@Composable private fun FinanceEnrollment(s: FinanceUiState, model: FinanceViewModel) {
    // Never save bearer in saved-instance state, Room, or ViewModel.
    var token by remember { mutableStateOf("") }
    Text("Akses keuangan terpisah", style = LameTypography.titleMedium)
    if (s.workspace == null) LameStatusChip(if (s.business == null) "Akses belum tersedia" else "Akses diperlukan", status = LameStatus.Warning)
    Text("Hanya pemilik/admin dengan izin keuangan dari pengelola. Akses pembelian dan petugas timbang tidak memberikan izin keuangan.")
    LameTextField(token, { token = it }, "Kredensial keuangan", enabled = !s.busy,
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password), visualTransformation = PasswordVisualTransformation())
    LameButton("Hubungkan akses keuangan", { val value = token; token = ""; model.enroll(value) }, Modifier.fillMaxWidth(), !s.busy && token.isNotBlank())
    if (s.business != null) LameSecondaryButton("Periksa akses tersimpan", model::refresh, Modifier.fillMaxWidth(), !s.busy)
    Text("Aktivasi usaha dan pemulihan perangkat dilakukan bersama pengelola. Tidak ada aktivasi otomatis di aplikasi.", color = LameColors.textSecondary)
}

fun financeDateLabel(time: Long): String = DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.SHORT, java.util.Locale.forLanguageTag("id-ID")).format(Date(time))

@Composable private fun FinanceDetail(s: FinanceUiState, model: FinanceViewModel) {
    val w = s.workspace ?: return
    val d = w.detail ?: return
    Text(d.supplier.name, style = LameTypography.titleMedium)
    d.position?.let { p ->
        LameSummaryPanel(Modifier.fillMaxWidth()) {
            Text("Utang pemasok", style = LameTypography.label)
            Text(formatMoney(p.payable), style = LameTypography.amount)
            Text("Saldo terakhir diketahui", style = LameTypography.caption)
        }
        LameFact("Kasbon tersedia", formatMoney(p.advance))
        LameValue("Posisi bersih", formatMoney(p.net))
        if (p.payable < 0 || p.net < 0) Text("Posisi negatif menunjukkan kredit/kelebihan, bukan utang baru. Angka tetap ditampilkan dengan tanda minus.", color = LameColors.info)
        Text("Diperbarui ${financeDateLabel(p.fetchedAt)}. Belum tentu saldo server saat ini.", style = LameTypography.caption)
    } ?: Text("Saldo tidak tersedia. Tidak dianggap nol.")
    TextButton(model::refresh, enabled = !s.busy) { Text("Perbarui rincian") }
    val active = !s.busy && w.access.cutover == "ACTIVE"
    if ("payment.record" in w.scopes) LameButton("Catat pembayaran", { model.begin("PAYMENT") }, Modifier.fillMaxWidth(), active)
    if ("advance.record" in w.scopes) LameSecondaryButton("Catat kasbon", { model.begin("ADVANCE") }, Modifier.fillMaxWidth(), active)
    if ("advance.apply" in w.scopes && "finance.read" in w.scopes) LameSecondaryButton("Gunakan kasbon", { model.begin("ADVANCE_APPLICATION") }, Modifier.fillMaxWidth(), active && d.position != null && d.advances.any { it.remaining > 0 } && d.position.payable > 0)
    if ("finance.read" in w.scopes && w.access.cutover == "ACTIVE") {
        LameSectionHeading("Sumber kasbon")
        if (d.advances.isEmpty()) Text("Belum ada sumber kasbon yang diunduh.")
        d.advances.forEach { LameListRow("${financeKind(it.kind)} · ${it.sourceId.takeLast(8)}", "Sisa terakhir diketahui ${formatMoney(it.remaining)}") }
        LameSectionHeading("Riwayat keuangan")
        if (d.history.isEmpty()) Text("Belum ada riwayat yang diunduh.")
        d.history.forEach { e ->
            Text(financeKind(e.kind), style = LameTypography.label)
            Text("Perubahan utang ${formatMoney(e.payableDelta)} · kasbon ${formatMoney(e.advanceDelta)}", style = LameTypography.numericTable)
            Text(e.reason)
            Text("${financeDateLabel(financeTime(e.postedAt))} · ${e.sourceId}", style = LameTypography.caption)
            if (e.kind == "PAYMENT") DocumentButton(DocumentKind.SUPPLIER_PAYMENT, w.access.businessId, e.sourceId, actor = w.access.userId)
            HorizontalDivider(color = LameColors.border)
        }
    }
}

@Composable private fun FinanceForm(s: FinanceUiState, model: FinanceViewModel) {
    val w = s.workspace ?: return
    val d = s.form ?: return
    val keyboard = LocalSoftwareKeyboardController.current
    val supplier = w.suppliers.find { it.id == d.supplierId }
    Text("${financeKind(d.kind)} · ${supplier?.name.orEmpty()}", style = LameTypography.titleMedium)
    if (d.stage == "SAVED") {
        Text("Tersimpan di perangkat", style = LameTypography.label)
        w.operations.find { it.intent.operationId == d.operationId }?.let { FinanceOperationRow(it, supplier?.name) }
        LameSecondaryButton("Kirim ulang antrean asli", model::retry, Modifier.fillMaxWidth(), !s.busy)
        LameButton("Selesai melihat catatan", model::closeDraft, Modifier.fillMaxWidth(), !s.busy)
        return
    }
    val active = !s.busy && w.access.cutover == "ACTIVE" && financeScope(d.kind) in w.scopes
    Text(if (d.kind == "ADVANCE_APPLICATION") "Penggunaan kasbon akan mengurangi utang dan kasbon setelah diterima server." else "Aplikasi hanya mencatat uang yang benar-benar sudah diserahkan. Aplikasi tidak menjalankan transfer bank.")
    if (d.stage == "REVIEW") {
        Text("Periksa sebelum menyimpan", style = LameTypography.titleMedium)
        LameCard(Modifier.fillMaxWidth()) { LameValue(financeKind(d.kind), formatMoney(financeAmount(d.amount))) }
        Text("Alasan: ${d.reason}")
        if (d.kind == "ADVANCE_APPLICATION") Text("Sumber kasbon: ${d.advanceSource}")
        val pending = w.operations.any { it.intent.supplierId == d.supplierId && it.outbox.state != "ACKNOWLEDGED" }
        val credit = paymentNeedsCreditConfirmation(d, w.positions.find { it.supplierId == d.supplierId }, pending)
        var confirmed by rememberSaveable(d.operationId, d.amount, d.reason) { mutableStateOf(false) }
        if (credit) {
            Text("Pembayaran ini dapat menghasilkan posisi kredit/kelebihan. Saldo terakhir diketahui bukan jaminan saldo server saat ini.", color = LameColors.warningText)
            Row(Modifier.fillMaxWidth().clickable(enabled = active, role = Role.Checkbox) { confirmed = !confirmed }, verticalAlignment = Alignment.CenterVertically) {
                Checkbox(confirmed, { confirmed = it }, enabled = active)
                Text("Saya memahami dan menyetujui potensi kelebihan pembayaran", Modifier.weight(1f))
            }
        }
        Text("Konfirmasi menyimpan satu catatan di HP. Saldo tidak berubah sampai hasil server diunduh.")
        LameButton("Konfirmasi dan simpan", { keyboard?.hide(); model.confirm(confirmed) }, Modifier.fillMaxWidth(), active && (!credit || confirmed))
        LameSecondaryButton("Ubah draf", { model.edit(d) }, Modifier.fillMaxWidth(), active)
    } else {
        LameTextField(d.amount, { model.edit(d.copy(amount = it)) }, "Nominal Rupiah", enabled = active,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), textStyle = LameTypography.titleLarge.copy(fontFeatureSettings = "tnum"), placeholder = "Contoh: 250000")
        Text("Rupiah bulat, tanpa titik atau koma.", style = LameTypography.caption)
        if (d.kind == "PAYMENT") w.positions.find { it.supplierId == d.supplierId }?.takeIf { it.payable > 0 }?.let { p ->
            LameSecondaryButton("Isi sebesar utang terakhir", { model.edit(d.copy(amount = p.payable.toString())) }, Modifier.fillMaxWidth(), active)
        }
        if (d.kind == "ADVANCE_APPLICATION") {
            Text("Pilih sumber kasbon", style = LameTypography.label)
            w.detail?.advances?.filter { it.remaining > 0 }?.forEach { source ->
                LameSecondaryButton("${if (d.advanceSource == source.sourceId) "Terpilih · " else ""}${financeKind(source.kind)} ${source.sourceId.takeLast(8)} · ${formatMoney(source.remaining)}",
                    { model.edit(d.copy(advanceKind = source.kind, advanceSource = source.sourceId)) }, Modifier.fillMaxWidth(), active)
            }
        }
        LameTextField(d.reason, { model.edit(d.copy(reason = it)) }, "Alasan pencatatan", enabled = active)
        LameButton("Review catatan", { keyboard?.hide(); model.review() }, Modifier.fillMaxWidth(), active && d.amount.isNotBlank() && d.reason.isNotBlank())
        LameDangerButton("Hapus draf belum dikonfirmasi", model::closeDraft, Modifier.fillMaxWidth(), !s.busy)
    }
    LameAuditDetails { Text("ID catatan ${d.operationId}", style = LameTypography.caption) }
}

@Composable private fun FinanceOperationRow(row: FinanceOperationStatus, supplier: String?) {
    Text("${financeKind(row.intent.kind)} · ${supplier ?: row.intent.supplierId}", style = LameTypography.label)
    MoneyText(row.intent.amount)
    LameStatusChip(financeStatus(row.outbox.state), status = when (row.outbox.state) { "ACKNOWLEDGED" -> LameStatus.Success; "CONFLICT", "ACCESS_REQUIRED" -> LameStatus.Danger; else -> LameStatus.Warning })
    if (row.outbox.state != "ACKNOWLEDGED") Text("Data aman di perangkat. Hasil server belum dipastikan; jangan mencatat ulang transaksi yang sama.")
    if (row.outbox.errorCode.isNotEmpty()) Text(financeProblem(row.outbox.errorCode), color = LameColors.danger)
    Text("Operasi ${row.intent.operationId}\nSumber ${row.intent.sourceId}", style = LameTypography.caption)
    row.receipt?.let { r ->
        Text("Receipt diterima ${financeDateLabel(financeTime(r.acceptedAt))}", style = LameTypography.label)
        Text("Posisi saat penerimaan: utang ${formatMoney(r.positionAfter.payableRupiah)}, kasbon ${formatMoney(r.positionAfter.availableAdvanceRupiah)}, bersih ${formatMoney(r.positionAfter.netPositionRupiah)}. Ini bukan saldo terkini.")
        Text("Dicatat oleh ${r.actorId}\n${r.operation.reason}", style = LameTypography.caption)
    }
    row.issues.forEach { Text("Pemeriksaan ${it.code}: ${financeProblem(it.code)}", style = LameTypography.caption) }
    HorizontalDivider(color = LameColors.border)
}

package id.lame.app.owner

import androidx.activity.compose.BackHandler
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import id.lame.app.inventory.inventoryKg
import id.lame.app.ui.designsystem.*
import java.text.DateFormat
import java.text.NumberFormat
import java.util.Date
import java.util.Locale
import id.lame.app.purchase.sync.timestampMillis

val ownerTitles = linkedMapOf("weighing" to "Timbang", "purchases" to "Pembelian", "sales" to "Penjualan", "supplier_finance" to "Keuangan Pemasok", "inventory" to "Stok", "customer_receivables" to "Piutang Pelanggan")
internal fun money(n: Long) = "Rp " + NumberFormat.getIntegerInstance(Locale.forLanguageTag("id-ID")).format(n)
private fun observed(s: String) = DateFormat.getDateTimeInstance(DateFormat.MEDIUM,DateFormat.SHORT,Locale.forLanguageTag("id-ID")).format(Date(timestampMillis(s)))
fun ownerProblem(code: String?) = when(code) {
    "OFFLINE" -> "Belum terhubung. Data tersimpan hanya tersedia selama akses lokal masih berlaku."
    "INVALID_RESPONSE" -> "Ringkasan belum dapat diverifikasi. Coba perbarui kembali."
    else -> "Ringkasan belum tersedia. Coba perbarui kembali."
}
@Composable fun OwnerScreen(s: OwnerUiState, refresh: ()->Unit, filter: (String?,String?)->Unit,
    select: (OwnerIdentity)->Unit, report: (() -> Unit)? = null, account: (() -> Unit)? = null, open: (String,OwnerRow?)->Unit) {
    var about by remember { mutableStateOf(false) }
    var filters by remember(s.identity) { mutableStateOf(false) }
    var notices by remember(s.identity) { mutableStateOf(false) }
    var search by rememberSaveable(s.identity?.business, s.identity?.actor) { mutableStateOf("") }
    var finalOnly by rememberSaveable(s.identity?.business, s.identity?.actor) { mutableStateOf(false) }
    var tab by rememberSaveable(s.identity?.business, s.identity?.actor) { mutableStateOf("home") }
    var transactionSource by rememberSaveable(s.identity?.business, s.identity?.actor) { mutableStateOf("purchases") }
    var balanceSource by rememberSaveable(s.identity?.business, s.identity?.actor) { mutableStateOf("supplier_finance") }
    val listState = rememberLazyListState()
    LaunchedEffect(tab, s.identity) { listState.scrollToItem(0) }
    BackHandler(tab != "home") { tab = "home" }
    if (notices) LameInfoDialog("Notifikasi", { notices = false }) {
        Text("Perhatian dari ringkasan terakhir", style = LameTypography.label)
        val attention = s.view.overview?.attention
        if (attention == null) Text("Belum diketahui. Perbarui ringkasan dengan akses yang berlaku.")
        else if (attention.isEmpty()) Text("Tidak ada perhatian pada sumber yang dapat diakses.")
        else attention.forEach { row ->
            LameActionRow(ownerCodes.getValue(row.code!!), {
                notices = false; open(if (row.kind == "PURCHASE") "purchases" else "sales", row)
            }, detail = "${if (row.kind == "PURCHASE") "Pembelian" else "Penjualan"} ${row.id.takeLast(8)}")
        }
        Text("Antrean offline HP lain belum tercakup.", style = LameTypography.caption)
    }
    if (about) LameInfoDialog("Tentang ringkasan", { about = false }) {
        account?.let { LameSecondaryButton("Akun & usaha", { about=false;it() }) }
        Text("Catatan server sesuai akses modul. Data terakhir diketahui bukan posisi real-time.")
        Text("Operasi yang belum terkirim, termasuk dari HP lain, belum tercakup.")
        Text("Usaha ${s.identity?.business.orEmpty()}\nPengguna ${s.identity?.actor.orEmpty()}", style = LameTypography.caption)
    }
    if(filters && s.view.overview != null) LameInfoDialog("Filter pemeriksaan", { filters=false }) {
        LameActionRow("Semua sumber yang diizinkan",{filter(null,null);filters=false})
        ownerCodes.filterKeys { code -> s.view.overview.attention.any { it.code==code } }.forEach { (code,label) ->
            LameActionRow(label,{filter(null,code);filters=false})
        }
    }
    Scaffold(containerColor=LameColors.canvas,topBar={LameTopBar { about=true }}, bottomBar = {
        LameBottomNavigation(listOf(
            LameNavigationItem("home", "Beranda", LameIcons.home),
            LameNavigationItem("transactions", "Transaksi", LameIcons.receipt),
            LameNavigationItem("balances", "Saldo", LameIcons.wallet),
            LameNavigationItem("stock", "Stok", LameIcons.stock),
            LameNavigationItem("reports", "Laporan", LameIcons.report),
        ), tab, scrollable=LocalDensity.current.fontScale > 1.3f) { tab = it }
    }) { insets ->
        LazyColumn(Modifier.fillMaxSize().padding(insets).consumeWindowInsets(insets).imePadding(),
            state=listState,contentPadding=PaddingValues(LameSpacing.comfortable),verticalArrangement=Arrangement.spacedBy(LameSpacing.medium)) {
            item {
                Row(Modifier.fillMaxWidth(), verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
                    Text(when(tab) { "transactions" -> "Transaksi"; "balances" -> "Saldo & kasbon"; "stock" -> "Stok"; "reports" -> "Laporan"; else -> "Beranda Pemilik" },Modifier.weight(1f),style=LameTypography.workspaceTitle)
                    if (tab == "home") IconButton({ notices = true }) { Icon(LameIcons.bell, "Notifikasi") }
                }
                s.identity?.let { Text("Usaha ${it.business.takeLast(8)}",style=LameTypography.caption,color=LameColors.textSecondary) }
            }
            if(s.identities.size > 1) items(s.identities) { i -> LameSecondaryButton("Usaha ${i.business.takeLast(8)} · Pengguna ${i.actor.takeLast(8)}",{select(i)},Modifier.fillMaxWidth(),!s.busy) }
            if(tab == "reports") {
                item { LameCard(Modifier.fillMaxWidth()) {
                    LameSectionHeading("Aktivitas harian")
                    Text("Pembelian, penjualan, pembayaran dan stok dari kejadian server.")
                    if(report != null) LameButton("Laporan Harian", report, Modifier.fillMaxWidth(), s.identity != null)
                    Text("Memerlukan koneksi. Pemeriksaan akhir hari bukan penutupan kas.", style = LameTypography.caption)
                } }
            } else {
            item {
                Row(Modifier.fillMaxWidth(), verticalAlignment = androidx.compose.ui.Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        s.view.overview?.let { o ->
                            Text(if(s.view.knowledge=="LAST_KNOWN") "Data terakhir diketahui" else "Catatan server", style=LameTypography.caption, color=LameColors.textSecondary)
                            Text(observed(o.observed), style=LameTypography.caption, color=LameColors.textSecondary)
                        }
                        if(!s.ready || s.busy) Text("Memuat ringkasan...", style=LameTypography.caption)
                    }
                    TextButton(refresh, enabled = !s.busy && s.identity != null) { Text("Perbarui ringkasan") }
                }
                s.view.problem?.let { Text(ownerProblem(it),color=LameColors.warningText,style=LameTypography.caption) }
            }
            val o=s.view.overview
            if(o==null) item { Text(if(s.view.knowledge=="ACCESS_REQUIRED" || s.ready && s.identity==null) "Akses diperlukan" else "Ringkasan belum tersedia",style=LameTypography.titleMedium)
                Text("Gunakan akses modul pemilik/admin yang masih berlaku. Beranda tidak memberikan izin tambahan.") }
            else {
                if(tab == "home") {
                item { Column(verticalArrangement = Arrangement.spacedBy(LameSpacing.medium)) {
                    OwnerDashboard(o, { tab = it }, open)
                } }
                val recent = listOf("purchases", "sales").flatMap { key ->
                    o.sections.getValue(key).let { section ->
                        if (section.status == "AVAILABLE") section.rows.orEmpty().map { key to it } else emptyList()
                    }
                }.sortedWith(compareByDescending<Pair<String, OwnerRow>> { it.second.recorded }.thenBy { it.second.id }).take(3)
                if (recent.isNotEmpty()) item {
                    LameSectionHeading("Aktivitas terakhir")
                    recent.forEach { (key, row) -> LameActionRow("${ownerTitles.getValue(key)} ${row.id.takeLast(8)}", { open(key, row) },
                        value = row.numbers["final_rupiah"]?.let(::money), detail = ownerStateLabel(row.state)) }
                }
                item { LameSectionHeading("Perlu Diperiksa") }
                item { FlowRow(horizontalArrangement=Arrangement.spacedBy(LameSpacing.small)) {
                    FilterChip(s.source == null && s.code == null,{filter(null,null)},{Text("Semua")})
                    if(o.sections.getValue("purchases").status=="AVAILABLE") FilterChip(s.source == "PURCHASE",{filter("PURCHASE",null)},{Text("Pembelian")},modifier=Modifier.semantics { contentDescription="Periksa Pembelian" })
                    if(o.sections.getValue("sales").status=="AVAILABLE") FilterChip(s.source == "SALE",{filter("SALE",null)},{Text("Penjualan")},modifier=Modifier.semantics { contentDescription="Periksa Penjualan" })
                    TextButton({filters=true}) { Text("Filter") }
                } }
                val attention=o.attention(s.source,s.code)
                if(attention.isEmpty()) item { Text("Tidak ada item pada sumber yang dapat diakses.", style = LameTypography.caption) }
                items(attention,key={"attention-${it.kind}-${it.id}"}) { a ->
                    Column(verticalArrangement=Arrangement.spacedBy(LameSpacing.small)) {
                        Text(ownerCodes.getValue(a.code!!),style=LameTypography.label,color=LameColors.warningText)
                        Text("${if(a.kind=="PURCHASE") "Pembelian" else "Penjualan"} ${a.id.takeLast(8)}",style=LameTypography.label)
                        a.source?.let { Text("${if(a.kind=="PURCHASE") "Sesi timbang" else "Pelanggan"}: ${it.takeLast(8)}",style=LameTypography.caption) }
                        Text(observed(a.recorded!!),style=LameTypography.caption)
                        LameActionRow("Buka transaksi",{open(if(a.kind=="PURCHASE") "purchases" else "sales",a)})
                        HorizontalDivider(color=LameColors.border)
                    }
                }
                item { Text("Ringkasan Operasional",style=LameTypography.titleMedium) }
                }
                if (tab == "transactions") item {
                    LameSectionTabs(listOf("weighing" to "Timbang", "purchases" to "Pembelian", "sales" to "Penjualan"), transactionSource, { transactionSource = it })
                    LameTextField(search, { search = it }, "Cari ID transaksi")
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(LameSpacing.small)) {
                        FilterChip(!finalOnly, { finalOnly = false }, { Text("Semua status") })
                        FilterChip(finalOnly, { finalOnly = true }, { Text("Final") })
                    }
                }
                if (tab == "balances") item {
                    LameSectionTabs(listOf("supplier_finance" to "Utang & kasbon", "customer_receivables" to "Piutang"), balanceSource, { balanceSource = it })
                }
                ownerTitles.filterKeys { key -> when(tab) {
                    "transactions" -> key == transactionSource
                    "balances" -> key == balanceSource
                    "stock" -> key == "inventory"
                    else -> true
                } }.forEach { (key,title) ->
                    val section=o.sections.getValue(key)
                    item {
                    val content: @Composable ColumnScope.() -> Unit = {
                        LameSectionHeading(title)
                        if(section.status != "AVAILABLE") LameStatusChip(
                            if(section.status == "INACTIVE") "Belum diaktifkan" else "Akses diperlukan", status=LameStatus.Warning)
                        else {
                            val rows=section.rows!!.filter { row -> tab != "transactions" ||
                                (row.id.contains(search, true) && (!finalOnly || row.state == "FINALIZED")) }
                            if(rows.isEmpty()) Text("Belum ada catatan pada snapshot ini.", style=LameTypography.caption)
                            if (tab != "home") rows.take(20).forEach { row ->
                                if (tab == "transactions") LameActionRow(row.id.takeLast(8), { open(key, row) },
                                    detail = ownerStateLabel(row.state), value = row.numbers["final_rupiah"]?.let(::money))
                                else OwnerPreview(key,row)
                            }
                            if (tab != "home" && rows.size > 20) Text("20 dari ${rows.size} catatan. Buka modul untuk rincian.", style = LameTypography.caption)
                            LameActionRow("Lihat detail $title",{open(key,null)})
                        }
                    }
                    if(tab != "home" && key in setOf("supplier_finance","customer_receivables")) LameCard(Modifier.fillMaxWidth(),content)
                    else Column(Modifier.fillMaxWidth(),verticalArrangement=Arrangement.spacedBy(LameSpacing.medium),content=content)
                    }
                }
            }
            }
        }
    }
}

private fun ownerStateLabel(state: String?) = when (state) {
    "FINALIZED" -> "Final"; "REVIEW" -> "Dalam review"; "CANCELED" -> "Dibatalkan"; else -> "Belum final"
}

@Composable private fun OwnerPreview(key: String, row: OwnerRow) {
    Column(verticalArrangement=Arrangement.spacedBy(LameSpacing.small)) {
        when(key) {
            "supplier_finance" -> {
                Text("Pemasok ${row.id.takeLast(8)}",style=LameTypography.label)
                LameValue("Utang pemasok",money(row.numbers.getValue("payable_rupiah")))
                LameListRow("Kasbon tersedia",money(row.numbers.getValue("advance_rupiah")))
                LameValue("Posisi bersih pemasok",money(row.numbers.getValue("net_rupiah")))
            }
            "inventory" -> {
                Text("Komoditas ${row.id.takeLast(8)} · Grade ${row.grade?.takeLast(8)}",style=LameTypography.label)
                LameValue("Stok terakhir diketahui","${inventoryKg(row.numbers.getValue("grams"))}")
            }
            "customer_receivables" -> LameValue("Pelanggan ${row.id.takeLast(8)}",money(row.numbers.getValue("rupiah")))
            else -> {
                Text(row.id.takeLast(8),style=LameTypography.label)
                Text(when(row.state) { "FINALIZED" -> "Final"; "REVIEW" -> "Dalam review"; "CANCELED" -> "Dibatalkan"; else -> "Belum final" },style=LameTypography.caption)
                row.numbers["final_rupiah"]?.let { LameValue("Nilai final diterima",money(it)) }
            }
        }
    }
}

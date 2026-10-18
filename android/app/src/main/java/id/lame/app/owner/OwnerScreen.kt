package id.lame.app.owner

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import id.lame.app.inventory.inventoryKg
import id.lame.app.ui.designsystem.*
import java.text.DateFormat
import java.text.NumberFormat
import java.util.Date
import java.util.Locale
import id.lame.app.purchase.sync.timestampMillis

val ownerTitles = linkedMapOf("weighing" to "Timbang", "purchases" to "Pembelian", "sales" to "Penjualan", "supplier_finance" to "Keuangan Pemasok", "inventory" to "Stok", "customer_receivables" to "Piutang Pelanggan")
private fun money(n: Long) = "Rp " + NumberFormat.getIntegerInstance(Locale.forLanguageTag("id-ID")).format(n)
private fun observed(s: String) = DateFormat.getDateTimeInstance().format(Date(timestampMillis(s)))
fun ownerProblem(code: String?) = when(code) {
    "OFFLINE" -> "Belum terhubung. Data tersimpan hanya tersedia selama akses lokal masih berlaku."
    "INVALID_RESPONSE" -> "Ringkasan belum dapat diverifikasi. Coba perbarui kembali."
    else -> "Ringkasan belum tersedia. Coba perbarui kembali."
}
@Composable fun OwnerScreen(s: OwnerUiState, refresh: ()->Unit, filter: (String?,String?)->Unit,
    select: (OwnerIdentity)->Unit, open: (String,OwnerRow?)->Unit) {
    var about by remember { mutableStateOf(false) }
    if(about) AlertDialog(onDismissRequest={about=false},title={Text("Lame")},
        text={Text("Beranda menampilkan catatan server sesuai akses modul. Data terakhir diketahui bukan posisi real-time.")},
        confirmButton={TextButton({about=false}){Text("Tutup")}})
    Scaffold(containerColor=LameColors.canvas,topBar={LameTopBar { about=true }}) { insets ->
        LazyColumn(Modifier.fillMaxSize().padding(insets).consumeWindowInsets(insets).imePadding(),
            contentPadding=PaddingValues(LameSpacing.medium),verticalArrangement=Arrangement.spacedBy(LameSpacing.medium)) {
            item { Text("Beranda Pemilik",style=LameTypography.titleLarge)
                s.identity?.let { Text("Usaha ${it.business.takeLast(8)} · Pengguna ${it.actor.takeLast(8)}",style=LameTypography.caption) }
            }
            if(s.identities.size > 1) items(s.identities) { i -> LameSecondaryButton("Usaha ${i.business.takeLast(8)} · Pengguna ${i.actor.takeLast(8)}",{select(i)},Modifier.fillMaxWidth(),!s.busy) }
            item { LameButton("Perbarui ringkasan",refresh,Modifier.fillMaxWidth(),!s.busy && s.identity != null)
                if(!s.ready || s.busy) Text("Memuat ringkasan...")
                s.view.problem?.let { Text(ownerProblem(it),color=LameColors.warningText) }
            }
            val o=s.view.overview
            if(o==null) item { Text(if(s.view.knowledge=="ACCESS_REQUIRED" || s.ready && s.identity==null) "Akses diperlukan" else "Ringkasan belum tersedia",style=LameTypography.titleMedium)
                Text("Gunakan akses modul pemilik/admin yang masih berlaku. Beranda tidak memberikan izin tambahan.") }
            else {
                item { Text(if(s.view.knowledge=="LAST_KNOWN") "Data terakhir diperbarui: ${observed(o.observed)}" else "Diamati: ${observed(o.observed)}",style=LameTypography.caption)
                    Text("Angka adalah hasil pengamatan server, bukan posisi real-time. Operasi yang belum terkirim tidak termasuk.",style=LameTypography.caption)
                    Text("Perlu Diperiksa",style=LameTypography.titleMedium)
                }
                item { Column(verticalArrangement=Arrangement.spacedBy(LameSpacing.small)) {
                    LameSecondaryButton("Semua sumber yang diizinkan",{filter(null,null)},Modifier.fillMaxWidth())
                    if(o.sections.getValue("purchases").status=="AVAILABLE") LameSecondaryButton("Periksa Pembelian",{filter("PURCHASE",null)},Modifier.fillMaxWidth())
                    if(o.sections.getValue("sales").status=="AVAILABLE") LameSecondaryButton("Periksa Penjualan",{filter("SALE",null)},Modifier.fillMaxWidth())
                    ownerCodes.filterKeys { code -> o.attention.any { it.code==code } }.forEach { (code,label) ->
                        LameSecondaryButton(label,{filter(null,code)},Modifier.fillMaxWidth())
                    }
                } }
                val attention=o.attention(s.source,s.code)
                if(attention.isEmpty()) item { Text("Tidak ada item pada filter dan sumber yang dapat diakses. Sumber tersembunyi dan pekerjaan di perangkat lain belum tercakup.") }
                items(attention,key={"attention-${it.kind}-${it.id}"}) { a ->
                    Column(verticalArrangement=Arrangement.spacedBy(LameSpacing.small)) {
                        Text(ownerCodes.getValue(a.code!!),style=LameTypography.label,color=LameColors.warningText)
                        Text("${if(a.kind=="PURCHASE") "Pembelian" else "Penjualan"} ${a.id}",style=LameTypography.body)
                        a.source?.let { Text("${if(a.kind=="PURCHASE") "Sesi timbang" else "Pelanggan"}: $it",style=LameTypography.caption) }
                        Text(observed(a.recorded!!),style=LameTypography.caption)
                        LameSecondaryButton("Buka transaksi",{open(if(a.kind=="PURCHASE") "purchases" else "sales",a)},Modifier.fillMaxWidth())
                        HorizontalDivider(color=LameColors.border)
                    }
                }
                item { Text("Ringkasan Operasional",style=LameTypography.titleMedium) }
                ownerTitles.forEach { (key,title) ->
                    val section=o.sections.getValue(key)
                    item { HorizontalDivider(color=LameColors.border); Text(title,style=LameTypography.titleMedium)
                        Text(when(section.status) { "INACTIVE" -> "Belum diaktifkan"; "ACCESS_REQUIRED" -> "Akses diperlukan"; else -> if(s.view.knowledge=="LAST_KNOWN") "Data terakhir diketahui" else "Tersedia pada waktu observasi" })
                    }
                    if(section.status=="AVAILABLE") {
                        val rows=section.rows!!
                        if(rows.isEmpty()) item { Text("Belum ada catatan pada snapshot ini.") }
                        // Compact preview; the full validated snapshot stays in Room.
                        items(rows.take(3),key={"$key-${it.id}-${it.grade}"}) { row ->
                            Text(when(key) {
                                "supplier_finance" -> "Pemasok ${row.id.takeLast(8)}\nUtang ${money(row.numbers.getValue("payable_rupiah"))} · Kasbon ${money(row.numbers.getValue("advance_rupiah"))}\nPosisi bersih ${money(row.numbers.getValue("net_rupiah"))}"
                                "inventory" -> "Komoditas ${row.id.takeLast(8)} · Grade ${row.grade?.takeLast(8)}\n${inventoryKg(row.numbers.getValue("grams"))}"
                                "customer_receivables" -> "Pelanggan ${row.id.takeLast(8)} · ${money(row.numbers.getValue("rupiah"))}"
                                else -> "${row.id.takeLast(8)} · ${when(row.state) { "FINALIZED" -> "Final"; "REVIEW" -> "Dalam review"; "CANCELED" -> "Dibatalkan"; else -> "Belum final" }}"
                            },style=LameTypography.body)
                        }
                        item { if(rows.size>3) Text("Menampilkan 3 dari ${rows.size} catatan yang dapat diakses.",style=LameTypography.caption)
                            LameSecondaryButton("Lihat detail $title",{open(key,null)},Modifier.fillMaxWidth()) }
                    }
                }
            }
        }
    }
}

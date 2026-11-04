package id.lame.app.owner

import android.app.DatePickerDialog
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import id.lame.app.inventory.inventoryKg
import id.lame.app.ui.designsystem.*
import java.text.NumberFormat
import java.util.Calendar
import java.util.Locale

private fun dailyMoney(n:Long)="Rp "+NumberFormat.getIntegerInstance(Locale.forLanguageTag("id-ID")).format(n)
private fun eventTitle(kind:String)=when(kind){
    "BASE_FINAL"->"Pembelian final diterima";"FINAL"->"Penjualan final diterima"
    "PAYMENT"->"Pembayaran tercatat";"ADVANCE"->"Kasbon tercatat";"ADVANCE_APPLICATION"->"Penerapan kasbon"
    "ADJUSTMENT_PRICE"->"Penyesuaian harga (delta)";"ADJUSTMENT_WEIGHING"->"Penyesuaian timbangan (delta)"
    "OPENING"->"Stok awal";"PURCHASE_IN"->"Stok dari pembelian";"PURCHASE_ADJUSTMENT"->"Delta stok pembelian"
    "SALE_OUT"->"Stok keluar penjualan";"SORT"->"Delta stok sortir";"SHRINKAGE"->"Susut"
    "ENTRY"->"Entri timbang diterima";"CORRECTION"->"Koreksi timbang diterima"
    "SESSION_DRAFT"->"Sesi timbang dibuat";"SESSION_IN_PROGRESS"->"Sesi timbang berjalan";"SESSION_REVIEW"->"Review timbang";"SESSION_FINALIZED"->"Sesi timbang final";"SESSION_CANCELED"->"Sesi timbang dibatalkan"
    "purchase.create"->"Pembelian dibuat";"purchase.segment.create"->"Segmen harga dibuat";"purchase.entries.assign"->"Kemasan dikelompokkan";"purchase.price.set"->"Harga dicatat"
    "purchase.source.refresh"->"Sumber timbang diperbarui";"purchase.review"->"Pembelian direview";"purchase.finalize"->"Aktivitas finalisasi pembelian";"purchase.cancel"->"Pembelian dibatalkan";"purchase.reopen"->"Draft pembelian dibuka ulang"
    "purchase.adjustment.create"->"Penyesuaian dibuat";"purchase.adjustment.segment.create"->"Segmen penyesuaian dibuat";"purchase.adjustment.entries.assign"->"Kemasan penyesuaian dikelompokkan";"purchase.adjustment.price.set"->"Harga penyesuaian dicatat";"purchase.adjustment.review"->"Penyesuaian direview";"purchase.adjustment.apply"->"Aktivitas penerimaan penyesuaian";"purchase.adjustment.cancel"->"Penyesuaian dibatalkan"
    else->"Kejadian operasional"
}
@Composable fun DailyScreen(s:DailyUiState,date:(String)->Unit,refresh:()->Unit,closing:()->Unit,back:()->Unit,open:(String,OwnerRow)->Unit){
    val context=LocalContext.current;val keyboard=LocalSoftwareKeyboardController.current
    var expanded by remember(s.view.report?.snapshot,s.date){mutableStateOf<String?>(null)}
    Scaffold(containerColor=LameColors.canvas,topBar={LameModuleBar("Laporan Harian",back)}){insets ->
        LazyColumn(Modifier.fillMaxSize().padding(insets).consumeWindowInsets(insets).imePadding(),contentPadding=PaddingValues(LameSpacing.medium),verticalArrangement=Arrangement.spacedBy(LameSpacing.medium)){
            item {Text(if(s.closing)"Pemeriksaan Akhir Hari" else "Laporan Harian",style=LameTypography.workspaceTitle)}
            item {LameTextField(s.date,date,"Tanggal (YYYY-MM-DD)",Modifier.fillMaxWidth(),error=if(validDailyDate(s.date))null else "Tanggal tidak valid")
                FlowRow(Modifier.fillMaxWidth(), horizontalArrangement=Arrangement.spacedBy(LameSpacing.small)) {
                LameSecondaryButton("Pilih tanggal",{
                    keyboard?.hide();val cal=Calendar.getInstance();val parts=s.date.split("-")
                    if(validDailyDate(s.date)){cal.set(parts[0].toInt(),parts[1].toInt()-1,parts[2].toInt())}
                    DatePickerDialog(context,{_,y,m,d->date(String.format(Locale.ROOT,"%04d-%02d-%02d",y,m+1,d))},cal.get(Calendar.YEAR),cal.get(Calendar.MONTH),cal.get(Calendar.DAY_OF_MONTH)).show()
                })
                LameButton("Muat laporan",{keyboard?.hide();refresh()},enabled=!s.busy && validDailyDate(s.date))
                }
                Text("Tanggal memakai zona waktu usaha pada laporan. Pilihan awal mengikuti tanggal HP.",style=LameTypography.caption)
                if(s.busy){Text("Memuat laporan...")}
                s.view.problem?.let {Text(when(it){"ACCESS_REQUIRED"->"Akses diperlukan. Periksa izin modul.";"INVALID_DATE"->"Tanggal tidak valid";"OFFLINE"->"Laporan memerlukan koneksi. Tidak ada laporan lama yang ditampilkan.";else->"Laporan belum dapat diverifikasi. Coba muat kembali."},color=LameColors.warningText)}
            }
            val report=s.view.report
            if(report!=null){
                item {LameStatusChip("Laporan berhasil dimuat",status=LameStatus.Success)
                    Text("${report.date} | ${report.timezone}");Text("Diamati: ${report.observed}",style=LameTypography.caption)
                    Text("Rekonstruksi kejadian server, bukan saldo historis akhir hari. Hari belum ditutup.",style=LameTypography.label)
                    Text("Antrean offline dari HP lain mungkin belum tercatat server.",color=LameColors.warningText,style=LameTypography.caption)
                    LameAuditDetails { Text("Bukan laba rugi, arus kas resmi, atau saldo kas fisik. Kasbon dan penerapannya ditampilkan terpisah.",style=LameTypography.caption) }
                    LameSecondaryButton(if(s.closing)"Kembali ke laporan" else "Pemeriksaan Akhir Hari",closing,Modifier.fillMaxWidth())
                }
                ownerTitles.forEach { (key,title)->
                    val section=report.sections.getValue(key)
                    item {HorizontalDivider(color=LameColors.border);LameSectionHeading(title)
                        Text(when(section.status){"AVAILABLE"->"Akses tersedia pada pengamatan";"INACTIVE"->"Belum diaktifkan";else->"Akses diperlukan"})}
                    if(section.status=="AVAILABLE"){
                        if(section.events.isEmpty()) item {Text("Tidak ada kejadian server pada tanggal ini.")}
                        items(section.totals){ t ->
                            Column {Text(eventTitle(t.event),style=LameTypography.label)
                                LameFact("${if(key=="inventory")"Perubahan stok" else "Kejadian"}", t.count.toString())
                                t.rupiah?.let{Text(dailyMoney(it),style=LameTypography.titleLarge.copy(fontFeatureSettings="tnum"))}
                                t.grams?.let{Text(inventoryKg(it),style=LameTypography.titleLarge.copy(fontFeatureSettings="tnum"))}
                                t.commodity?.let{Text("Komoditas ${it.takeLast(8)} · Grade ${t.grade?.takeLast(8)}",style=LameTypography.caption)}
                            }
                        }
                        if(section.events.isNotEmpty())item {LameSecondaryButton(if(expanded==key)"Sembunyikan rincian $title" else "Rincian $title",{expanded=if(expanded==key)null else key},Modifier.fillMaxWidth())}
                        if(expanded==key)items(section.events){e ->
                            Column(verticalArrangement=Arrangement.spacedBy(LameSpacing.small)){
                                Text(eventTitle(e.event));Text("Diterima/posting: ${e.posted}",style=LameTypography.caption)
                                e.rupiah?.let{Text(dailyMoney(it))};e.grams?.let{Text("${inventoryKg(it)}")}
                                Text("Transaksi: ${e.reference.id}",style=LameTypography.caption)
                                Text("Aktor: ${e.actor}",style=LameTypography.caption)
                                Text("Sumber: ${e.reference.source.orEmpty()}",style=LameTypography.caption)
                                e.reference.version?.let{Text("Versi: $it",style=LameTypography.caption)}
                                e.reference.operation?.let{Text("Operasi: $it",style=LameTypography.caption)}
                                LameSecondaryButton("Buka rujukan",{open(key,e.reference)},Modifier.fillMaxWidth())
                            }
                        }
                    }
                }
                item {Text("Perlu diperiksa saat diamati",style=LameTypography.titleMedium)}
                if(report.attention.isEmpty())item {Text("Tidak ada item dari sumber yang dapat diakses. Ini bukan persetujuan penutupan hari.")}
                items(report.attention){a->Column{Text(ownerCodes.getValue(a.code!!),color=LameColors.warningText);Text(a.id,style=LameTypography.caption);LameSecondaryButton("Periksa rujukan",{open(if(a.kind=="PURCHASE")"purchases" else "sales",a)},Modifier.fillMaxWidth())}}
            }else if(!s.busy && s.view.problem==null)item{Text("Pilih tanggal lalu muat laporan. Tidak ada penutupan atau penguncian transaksi.")}
        }
    }
}

package id.lame.app.sales.ui

import id.lame.app.documents.DocumentButton
import id.lame.app.documents.DocumentKind

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import id.lame.app.core.AppContainer
import id.lame.app.core.network.ConnectivityObserver
import id.lame.app.sales.*
import id.lame.app.sales.data.*
import id.lame.app.inventory.inventoryKg
import id.lame.app.ui.designsystem.*
import java.text.DateFormat
import java.util.Date

@Composable fun SalesApp(container:AppContainer,initialBusiness:String?=null,onExit:()->Unit){
 val model:SalesViewModel=viewModel(key="sales-$initialBusiness",factory=viewModelFactory{initializer{SalesViewModel(container.salesRepository,container.salesTransport,container::enrollSales)}})
 val entry by model.state.collectAsStateWithLifecycle()
 LaunchedEffect(initialBusiness) { initialBusiness?.let(model::selectBusiness) }
 if(initialBusiness!=null && (entry.business!=initialBusiness || !entry.ready)){Text("Menyiapkan usaha...");return}
 val context=LocalContext.current;val connectivity=remember(context){ConnectivityObserver(context)};val offline by connectivity.offline.collectAsStateWithLifecycle(false)
 SalesScreen(model,offline,onExit)
}
@Composable fun SalesScreen(model:SalesViewModel,offline:Boolean,onExit:()->Unit){
 val s by model.state.collectAsStateWithLifecycle();val keyboard=LocalSoftwareKeyboardController.current
 BackHandler{keyboard?.hide();if(s.route=="home")onExit()else model.navigate("home")}
 Scaffold(containerColor=LameColors.canvas,topBar={LameModuleBar("Penjualan & piutang",{keyboard?.hide();if(s.route=="home")onExit()else model.navigate("home")},{model.navigate("access")})}){insets->
  Column(Modifier.padding(insets).consumeWindowInsets(insets).imePadding()){
   LameOfflineIndicator(offline,message="Offline. Draf dan antrean tersimpan di perangkat.")
   key(s.route,s.selected,s.form?.operationId){Column(Modifier.weight(1f).fillMaxWidth().verticalScroll(rememberScrollState()).padding(LameSpacing.medium),verticalArrangement=Arrangement.spacedBy(LameSpacing.medium)){
    Text("Penjualan dan Piutang",style=LameTypography.titleLarge)
    s.error?.let{Text(it,color=LameColors.danger)};s.message?.let{Text(it,color=LameColors.info)}
    if(s.busy){Text("Menyimpan atau memuat…")}
    val w=s.workspace
    when{
     !s.ready->Text("Menyiapkan data di perangkat…")
     w==null||s.route=="access"->{
      var token by remember{mutableStateOf("")};Text("Akses penjualan terpisah",style=LameTypography.titleMedium)
      Text("Hanya pemilik/admin dengan grant Penjualan. Izin Pembelian, Keuangan pemasok dan Stok tidak memberikan akses ini.")
      LameTextField(token,{token=it},"Kredensial penjualan",enabled=!s.busy,keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.Password),visualTransformation=PasswordVisualTransformation())
      LameButton("Hubungkan akses penjualan",{val t=token;token="";model.enroll(t)},Modifier.fillMaxWidth(),!s.busy&&token.isNotBlank())
      if(s.business!=null)LameSecondaryButton("Periksa akses tersimpan",model::refresh,Modifier.fillMaxWidth(),!s.busy)
     }
     else->{
      if(w.access.receivableState!="ACTIVE")Text(salesProblem("CUSTOMER_RECEIVABLE_INACTIVE"),color=LameColors.warningText)
      if(w.access.inventoryState!="ACTIVE")Text(salesProblem("INVENTORY_INACTIVE"),color=LameColors.warningText)
      if("sales.read" !in w.scopes)Text("Tanpa sales.read, daftar pelanggan dan detail penjualan tidak ditampilkan. Gunakan identitas pelanggan yang sudah diverifikasi pengelola.")
      if("receivable.read" !in w.scopes)Text("Izin mencatat pembayaran tidak memberikan akses saldo atau histori piutang.")
      when(s.route){
       "form"->LameSheet("Penjualan & pembayaran",{keyboard?.hide();model.navigate("home")}) {
        s.error?.let { Text(it,color=LameColors.danger) }
        s.message?.let { Text(it,color=LameColors.info) }
        SalesFormContent(s,model)
       }
       "operations"->{LameSecondaryButton("Kirim ulang antrean asli",model::retry,Modifier.fillMaxWidth(),!s.busy);w.operations.asReversed().forEach{SalesOperation(it)}}
       "sale"->SalesDetailContent(s,model)
       "receivable"->{
        val id=s.selected.orEmpty();Text(w.customers.find{it.id==id}?.name?:"Pelanggan $id",style=LameTypography.titleMedium)
        if("receivable.read" in w.scopes){val p=w.positions.find{it.customerId==id};Text("Saldo terakhir diketahui")
         p?.let{LameCard(Modifier.fillMaxWidth()){LameValue("Piutang pelanggan",formatMoney(it.rupiah));Text("Diperbarui ${DateFormat.getDateTimeInstance().format(Date(it.fetchedAt))}",style=LameTypography.caption)}}?:Text("Belum ada snapshot saldo.")
         Text("Pembayaran pending tidak mengubah saldo. Histori dan saldo diambil pada waktu terpisah.")
         LameSecondaryButton("Perbarui piutang",{model.loadReceivable(id)},Modifier.fillMaxWidth(),!s.busy)
         if("customer.payment" in w.scopes)LameButton("Catat pembayaran",{model.payment(id)},Modifier.fillMaxWidth(),!s.busy&&w.access.receivableState=="ACTIVE")
         s.history.forEach{e->Text(when(e.kind){"OPENING"->"Saldo awal";"SALE"->"Penjualan final";else->"Pembayaran diterima"},style=LameTypography.label);MoneyText(e.amountRupiah);Text(e.reason);Text(e.postedAt,style=LameTypography.caption);Text("Sumber ${e.sourceId}",style=LameTypography.caption);if(e.kind=="PAYMENT")DocumentButton(DocumentKind.CUSTOMER_PAYMENT,w.access.businessId,e.sourceId,actor=w.access.userId);HorizontalDivider(color=LameColors.border)}
        }
       }
       else->SalesHome(s,model)
      }
      if(s.route!="home")LameSecondaryButton("Kembali ke Penjualan",{keyboard?.hide();model.navigate("home")},Modifier.fillMaxWidth(),!s.busy)
     }
    }
   }}
  }
 }
}
@Composable private fun SalesHome(s:SalesUiState,m:SalesViewModel){val w=s.workspace?:return
 if(s.businesses.size>1)s.businesses.forEach{b->LameSecondaryButton("Usaha ${b.takeLast(8)}",{m.selectBusiness(b)},Modifier.fillMaxWidth(),!s.busy)}
 LameSecondaryButton("Perbarui pelanggan dan saldo",m::refresh,Modifier.fillMaxWidth(),!s.busy)
 if("customer.write" in w.scopes)LameSecondaryButton("Tambah pelanggan",{m.customer()},Modifier.fillMaxWidth(),!s.busy)
 if("sales.write" in w.scopes)LameButton("Buat draf penjualan",{m.sale()},Modifier.fillMaxWidth(),!s.busy)
 if("customer.payment" in w.scopes)LameSecondaryButton("Catat pembayaran pelanggan",{m.payment()},Modifier.fillMaxWidth(),!s.busy&&w.access.receivableState=="ACTIVE")
 if(w.form!=null)LameSecondaryButton("Lanjutkan formulir tersimpan",m::resume,Modifier.fillMaxWidth(),!s.busy)
 LameSecondaryButton("Status operasi dan receipt",{m.navigate("operations")},Modifier.fillMaxWidth(),!s.busy)
 if("sales.read" in w.scopes){
  var search by remember{mutableStateOf("")};LameTextField(search,{search=it},"Cari pelanggan")
  pendingSalesCustomers(w).filter{it.name.contains(search,true)}.forEach{c->
   Text(c.name,style=LameTypography.titleMedium);Text("Tersimpan di perangkat; revisi pelanggan belum dimuat dari server.")
   if("sales.write" in w.scopes&&c.active)LameSecondaryButton("Siapkan penjualan ${c.name}",{m.sale(c.id)},Modifier.fillMaxWidth(),!s.busy)
  }
  w.customers.filter{it.name.contains(search,true)}.forEach{c->Text(c.name,style=LameTypography.titleMedium);Text(if(c.active)"Aktif · revisi ${c.revision}" else "Tidak aktif")
   if("customer.write" in w.scopes)LameSecondaryButton("Ubah ${c.name}",{m.customer(c)},Modifier.fillMaxWidth(),!s.busy)
   if("sales.write" in w.scopes&&c.active)LameSecondaryButton("Jual ke ${c.name}",{m.sale(c.id)},Modifier.fillMaxWidth(),!s.busy)
   if("receivable.read" in w.scopes){w.positions.find{it.customerId==c.id}?.let{Text("Saldo terakhir diketahui");MoneyText(it.rupiah)};LameSecondaryButton("Piutang ${c.name}",{m.openReceivable(c.id)},Modifier.fillMaxWidth(),!s.busy&&w.access.receivableState=="ACTIVE")}
   HorizontalDivider(color=LameColors.border)
  }
  LameSectionHeading("Penjualan di perangkat")
  val ids=(w.details.map{it.draft.id}+w.operations.filter{it.intent.kind in setOf("DRAFT","REVIEW","FINALIZE")}.map{it.intent.entityId}).distinct()
  ids.forEach{id->LameActionRow("Penjualan ${id.takeLast(8)}",{m.openSale(id)},enabled=!s.busy)}
  var saleId by remember{mutableStateOf("")};LameTextField(saleId,{saleId=it},"ID penjualan dari pengelola")
  LameSecondaryButton("Muat penjualan",{m.loadSale(saleId)},Modifier.fillMaxWidth(),!s.busy&&saleId.isNotBlank())
 }
 if("receivable.read" in w.scopes){
  w.positions.filter{p->w.customers.none{it.id==p.customerId}}.forEach{p->Text("Pelanggan ${p.customerId}");Text("Saldo terakhir diketahui");MoneyText(p.rupiah);LameSecondaryButton("Lihat piutang ${p.customerId.takeLast(8)}",{m.openReceivable(p.customerId)},Modifier.fillMaxWidth(),!s.busy)}
  var customerId by remember{mutableStateOf("")};LameTextField(customerId,{customerId=it},"ID pelanggan untuk piutang")
  LameSecondaryButton("Muat piutang pelanggan",{m.loadReceivable(customerId)},Modifier.fillMaxWidth(),!s.busy&&customerId.isNotBlank()&&w.access.receivableState=="ACTIVE")
 }
}
@Composable private fun SalesDetailContent(s:SalesUiState,m:SalesViewModel){val w=s.workspace?:return;if("sales.read" !in w.scopes)return
 val d=s.detail;Text("Penjualan ${s.selected}",style=LameTypography.titleMedium)
 LameSecondaryButton("Perbarui penjualan",{m.loadSale(s.selected.orEmpty())},Modifier.fillMaxWidth(),!s.busy)
 if(d==null){Text("Snapshot lengkap belum tersedia. Sinkronkan draf lalu muat penjualan sebelum review.");return}
 Text("${d.state} · revisi ${d.draft.revision}");SaleLines(d.draft,w)
 d.final?.let{Text("Receipt final ${it.receipt.operationId}");Text("Diterima ${it.receipt.acceptedAt}");Text("Snapshot final tidak berubah saat data pelanggan diperbarui.");if(it.receipt.status=="FINALIZED" && it.receipt.sourceId==d.draft.id) DocumentButton(DocumentKind.SALE_FINAL,w.access.businessId,d.draft.id,actor=w.access.userId)}
 if(d.state!="FINALIZED"&&"sales.write" in w.scopes){
  LameSecondaryButton("Ubah draf penjualan",m::editSale,Modifier.fillMaxWidth(),!s.busy)
  LameButton("Siapkan review server",m::prepareReview,Modifier.fillMaxWidth(),!s.busy)
  LameButton("Siapkan finalisasi",m::prepareFinal,Modifier.fillMaxWidth(),!s.busy&&w.access.inventoryState=="ACTIVE"&&w.access.receivableState=="ACTIVE")
  Text("Finalisasi memerlukan review server yang lengkap dan masih berlaku, oleh pembuat review yang sama. Finalisasi selalu merupakan tindakan terpisah.")
 }
}
@Composable private fun SaleLines(d:SalesDraft,w:SalesWorkspace){
 d.segments.forEach{l->Text("${w.catalog.find{it.id==l.commodityId}?.name?:l.commodityId} · ${w.catalog.find{it.id==l.gradeId}?.name?:l.gradeId}")
  Text("${inventoryKg(l.grams)} × ${l.rupiahPerKg?.let(::formatMoney)?:"Belum berharga"}/kg")
  runCatching{l.subtotal()}.getOrNull()?.let{MoneyText(it)};if(l.rupiahPerKg==0L)Text("Harga nol dikonfirmasi: ${l.zeroReason}")}
 runCatching{d.total()}.getOrNull()?.let{Text("Total penjualan",style=LameTypography.label);MoneyText(it)}
}
@Composable private fun SalesFormContent(s:SalesUiState,m:SalesViewModel){
 val f=s.form?:return;val e=s.editor?:return;val w=s.workspace?:return;val keyboard=LocalSoftwareKeyboardController.current
 val enabled=!s.busy&&salesScope(f.kind) in w.scopes&&(f.kind !in setOf("PAYMENT","FINALIZE")||w.access.receivableState=="ACTIVE")&&(f.kind!="FINALIZE"||w.access.inventoryState=="ACTIVE")
 Text(salesKind(f.kind),style=LameTypography.titleMedium)
 if(f.stage=="SAVED"){Text("Tersimpan di perangkat");w.operations.find{it.intent.kind==f.kind&&it.intent.operationId==f.operationId}?.let{SalesOperation(it)};LameButton("Selesai melihat catatan",m::closeForm,Modifier.fillMaxWidth(),!s.busy);return}
 if(f.stage=="REVIEW"){
  Text("Periksa sebelum menyimpan",style=LameTypography.titleMedium)
  when(f.kind){
   "CUSTOMER"->{Text(e.name);Text(e.phone);Text(e.address);Text(e.notes);Text(if(e.active)"Aktif"else"Tidak aktif")}
   "DRAFT"->{Text("Pelanggan ${w.customers.find{it.id==e.customerId}?.name?:e.customerId}");SaleLines(SalesDraft(e.entityId,e.revision,e.customerId,e.lines.map{it.segment()}),w)}
   "PAYMENT"->{Text("Pelanggan ${w.customers.find{it.id==e.customerId}?.name?:e.customerId}");MoneyText(salesAmount(e.amount));Text("Uang sudah diterima. Ini pencatatan, bukan transfer. Saldo terakhir diketahui dapat berubah; server bisa menolak nominal.")}
   else->{w.details.find{it.draft.id==e.entityId}?.let{SaleLines(it.draft,w)};Text("Review ${e.review?.reviewId}",style=LameTypography.caption);Text("Hash ${e.review?.reviewHash}",style=LameTypography.caption)}
  }
  Text(e.reason);Text("Saldo dan stok tidak berubah optimistis. Penerimaan dibuktikan oleh receipt yang cocok.")
  LameButton("Konfirmasi dan simpan",{keyboard?.hide();m.confirm()},Modifier.fillMaxWidth(),enabled)
  LameSecondaryButton("Ubah formulir",{m.edit(e)},Modifier.fillMaxWidth(),enabled);return
 }
 if(f.kind=="CUSTOMER"){
  LameTextField(e.name,{m.edit(e.copy(name=it))},"Nama pelanggan",enabled=enabled)
  LameTextField(e.phone,{m.edit(e.copy(phone=it))},"Telepon (opsional)",enabled=enabled,keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.Phone))
  LameTextField(e.address,{m.edit(e.copy(address=it))},"Alamat",enabled=enabled)
  LameTextField(e.notes,{m.edit(e.copy(notes=it))},"Catatan",enabled=enabled)
  Text("Pelanggan aktif");Switch(e.active,{m.edit(e.copy(active=it))},enabled=enabled)
 }
 if(f.kind in setOf("DRAFT","PAYMENT")){
  Text("Pilih pelanggan",style=LameTypography.label)
  if("sales.read" in w.scopes){var query by remember{mutableStateOf("")};LameTextField(query,{query=it},"Cari pilihan pelanggan",enabled=enabled)
  (w.customers+if(f.kind=="DRAFT")pendingSalesCustomers(w)else emptyList()).filter{(f.kind=="PAYMENT"||it.active)&&it.name.contains(query,true)}.forEach{c->LameSecondaryButton("${if(c.id==e.customerId)"Terpilih: "else""}${c.name}",{m.edit(e.copy(customerId=c.id))},Modifier.fillMaxWidth(),enabled)}
  }
  LameTextField(e.customerId,{m.edit(e.copy(customerId=it))},"ID pelanggan terverifikasi",enabled=enabled)
 }
 if(f.kind=="DRAFT"){
  e.lines.forEachIndexed{i,l->key(l.id){
   Text("Segmen ${i+1}",style=LameTypography.titleMedium)
   fun edit(line:SalesLineInput)=m.edit(e.copy(lines=e.lines.mapIndexed{j,old->if(i==j)line else old}))
   w.catalog.filter{it.kind=="COMMODITY"&&it.active}.forEach{c->LameSecondaryButton("${if(c.id==l.commodityId)"Terpilih: "else""}${c.name}",{edit(l.copy(commodityId=c.id,gradeId=""))},Modifier.fillMaxWidth(),enabled)}
   w.catalog.filter{it.kind=="GRADE"&&it.parentId==l.commodityId&&it.active}.forEach{g->LameSecondaryButton("${if(g.id==l.gradeId)"Terpilih: "else""}${g.name}",{edit(l.copy(gradeId=g.id))},Modifier.fillMaxWidth(),enabled)}
   LameTextField(l.kilograms,{edit(l.copy(kilograms=it))},"Berat segmen ${i+1} (kg)",enabled=enabled,keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.Decimal))
   LameTextField(l.price,{edit(l.copy(price=it,zeroConfirmed=false,zeroReason=""))},"Harga segmen ${i+1} (Rp/kg)",enabled=enabled,keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.Number))
   if(l.price.toLongOrNull()==0L){Text("Konfirmasi harga nol");Checkbox(l.zeroConfirmed,{edit(l.copy(zeroConfirmed=it))},enabled=enabled);LameTextField(l.zeroReason,{edit(l.copy(zeroReason=it))},"Alasan harga nol",enabled=enabled)}
   runCatching{l.segment().subtotal()}.getOrNull()?.let{Text("Subtotal ${formatMoney(it)}")}
   LameSecondaryButton("Hapus segmen ${i+1}",{m.edit(e.copy(lines=e.lines.filterIndexed{j,_->i!=j}))},Modifier.fillMaxWidth(),enabled)
  }}
  LameSecondaryButton("Tambah segmen",{m.edit(e.copy(lines=e.lines+SalesLineInput()))},Modifier.fillMaxWidth(),enabled&&e.lines.size<1000)
  runCatching{SalesDraft(e.entityId,e.revision,e.customerId,e.lines.map{it.segment()}).total()}.getOrNull()?.let{Text("Total ${formatMoney(it)}")}
 }
 if(f.kind=="PAYMENT"){
  Text("Catat hanya uang yang benar-benar sudah diterima. Aplikasi tidak menjalankan transfer bank.")
  val p=w.positions.find{it.customerId==e.customerId};if(p!=null){Text("Saldo terakhir diketahui ${formatMoney(p.rupiah)}");Text(DateFormat.getDateTimeInstance().format(Date(p.fetchedAt)));if(p.rupiah>0)LameSecondaryButton("Gunakan nominal pelunasan terakhir",{m.edit(e.copy(amount=p.rupiah.toString(),moneyReceived=false))},Modifier.fillMaxWidth(),enabled)}else Text("Saldo tidak tersedia. Nominal tetap diverifikasi server.")
  LameTextField(e.amount,{m.edit(e.copy(amount=it,moneyReceived=false))},"Nominal pembayaran (Rp)",enabled=enabled,keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.Number))
  Text("Uang sudah diterima; saya memahami saldo dapat berubah sebelum sinkronisasi.");Checkbox(e.moneyReceived,{m.edit(e.copy(moneyReceived=it))},enabled=enabled)
 }
 if(f.kind in setOf("REVIEW","FINALIZE")){w.details.find{it.draft.id==e.entityId}?.let{SaleLines(it.draft,w)};Text("Review lengkap ${e.review?.reviewId}");Text("Finalisasi tidak akan dijalankan oleh sinkronisasi draf.")}
 LameTextField(e.reason,{m.edit(e.copy(reason=it))},"Alasan",enabled=enabled)
 LameButton("Review catatan",{keyboard?.hide();m.reviewForm()},Modifier.fillMaxWidth(),enabled)
}
@Composable private fun SalesOperation(o:SalesStatus){
 Text(salesKind(o.intent.kind),style=LameTypography.label);Text(salesStatus(o.queue.state));Text("Operasi ${o.intent.operationId}",style=LameTypography.caption)
 if(o.queue.errorCode.isNotEmpty())Text(salesProblem(o.queue.errorCode),color=LameColors.warningText)
 o.receipt?.let{r->Text("Receipt ${r.status}");r.acceptedAt?.let{Text(it)};r.amountRupiah?.let{MoneyText(it)};r.grandTotalRupiah?.let{MoneyText(it)};r.reason?.let{Text(it)};r.revision?.let{Text("Revisi diterima $it")};Text("Receipt membuktikan operasi, bukan saldo terkini.")}
 HorizontalDivider(color=LameColors.border)
}

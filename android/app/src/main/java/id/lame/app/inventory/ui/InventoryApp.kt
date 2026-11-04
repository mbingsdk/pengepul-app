package id.lame.app.inventory.ui

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import id.lame.app.core.AppContainer
import id.lame.app.core.network.ConnectivityObserver
import id.lame.app.inventory.*
import id.lame.app.inventory.data.*
import id.lame.app.ui.designsystem.*
import kotlinx.serialization.encodeToString
import java.text.DateFormat
import java.util.Date

@Composable fun InventoryApp(container:AppContainer,initialBusiness:String?=null,onExit:()->Unit){
 val model:InventoryViewModel=viewModel(key="inventory-$initialBusiness",factory=viewModelFactory{initializer{InventoryViewModel(container.inventoryRepository,container.inventoryTransport,container::enrollInventory)}})
 val entry by model.state.collectAsStateWithLifecycle()
 LaunchedEffect(initialBusiness) { initialBusiness?.let(model::selectBusiness) }
 if(initialBusiness!=null && (entry.business!=initialBusiness || !entry.ready)){Text("Menyiapkan usaha...");return}
 val context=LocalContext.current;val connectivity=remember(context){ConnectivityObserver(context)};val offline by connectivity.offline.collectAsStateWithLifecycle(false)
 InventoryScreen(model,offline,onExit)
}
@Composable fun InventoryScreen(model:InventoryViewModel,offline:Boolean,onExit:()->Unit){
 val s by model.state.collectAsStateWithLifecycle();val keyboard=LocalSoftwareKeyboardController.current
 BackHandler{keyboard?.hide();if(s.route=="home")onExit() else model.navigate("home")}
 Scaffold(containerColor=LameColors.canvas,topBar={LameModuleBar("Stok", {keyboard?.hide();if(s.route=="home")onExit()else model.navigate("home")},{model.navigate("access")})}){insets ->
  Column(Modifier.padding(insets).consumeWindowInsets(insets).imePadding()){
   LameOfflineIndicator(offline,message="Offline. Draf dan antrean tersimpan di perangkat.")
   key(s.route,s.grade,s.form?.operationId){Column(Modifier.weight(1f).fillMaxWidth().verticalScroll(rememberScrollState()).padding(LameSpacing.medium),verticalArrangement=Arrangement.spacedBy(LameSpacing.medium)){
    if(s.route!="form")Text("Stok",style=LameTypography.workspaceTitle)
    s.error?.let{Text(it,color=LameColors.danger)};s.message?.let{Text(it,color=LameColors.info)}
    if(s.busy)Text("Menyimpan atau memuat…")
    val w=s.workspace
    when{
     !s.ready->Text("Menyiapkan data di perangkat…")
     w==null || s.route=="access"->{
      var token by remember{mutableStateOf("")}
      Text("Akses stok terpisah",style=LameTypography.titleMedium)
      Text("Akses belum tersedia tanpa izin pemilik/admin khusus stok. Akses Timbang, Pembelian dan Keuangan tidak memberikan izin stok.")
      LameTextField(token,{token=it},"Kredensial stok",enabled=!s.busy,keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.Password),visualTransformation=PasswordVisualTransformation())
      LameButton("Hubungkan akses stok",{val value=token;token="";model.enroll(value)},Modifier.fillMaxWidth(),!s.busy && token.isNotBlank())
      if(s.business!=null)LameSecondaryButton("Periksa akses tersimpan",model::refresh,Modifier.fillMaxWidth(),!s.busy)
     }
     else->{
      if(w.access.cutover!="ACTIVE")Text(inventoryProblem("INVENTORY_INACTIVE"),color=LameColors.warningText)
      if("inventory.read" !in w.scopes)Text("Izin mencatat tidak memberikan akses stok atau riwayat. Jumlah stok tidak ditampilkan.")
      when(s.route){
       "form"->LameSheet("Catatan stok",{keyboard?.hide();model.navigate("home")}) {
        s.error?.let { Text(it,color=LameColors.danger) }
        s.message?.let { Text(it,color=LameColors.info) }
        InventoryForm(s,model)
       }
       "operations"->{Text("Status operasi",style=LameTypography.titleMedium);LameSecondaryButton("Kirim ulang antrean asli",model::retry,Modifier.fillMaxWidth(),!s.busy);w.operations.asReversed().forEach{InventoryOperationRow(it)}}
       else->{
        if(s.businesses.size>1)s.businesses.forEach{b->LameSecondaryButton("Usaha ${b.takeLast(8)}",{model.selectBusiness(b)},Modifier.fillMaxWidth(),!s.busy)}
        TextButton(model::refresh,enabled=!s.busy){Text("Perbarui stok dan katalog")}
        if("inventory.read" in w.scopes){
         Text("Stok terakhir diketahui",style=LameTypography.label)
         Text("Belum termasuk antrean yang menunggu server.",style=LameTypography.caption)
         w.snapshot?.let{Text("Diperbarui ${DateFormat.getDateTimeInstance().format(Date(it.fetchedAt))}",style=LameTypography.caption)} ?: Text("Stok belum diunduh; tidak dianggap nol.")
         val grades=w.catalog.filter{it.kind=="GRADE" && (s.route!="detail" || it.id==s.grade)}
         for(g in grades){
          val name=w.catalog.find{it.id==g.parentId}?.name.orEmpty()
          val stock=w.stocks.find{it.gradeId==g.id && it.commodityId==g.parentId}
          val quantity=if(w.snapshot==null)"Belum diketahui" else inventoryKg(stock?.grams ?: 0)
          if(s.route=="detail")LameSummaryPanel(Modifier.fillMaxWidth()) {
           Text("$name · ${g.name}",style=LameTypography.label)
           Text(quantity,style=LameTypography.amount)
           Text("Stok terakhir diketahui",style=LameTypography.caption)
          } else LameActionRow("$name · ${g.name}",{model.open(g.id)},value=quantity)
         }
         if(s.route=="detail"){LameSectionHeading("Riwayat perubahan stok");w.history.filter{it.gradeId==s.grade}.forEach{m->
          LameFact(inventoryMovementLabel(m.kind),inventoryKg(m.quantityGrams))
          Text(m.reason,style=LameTypography.label)
          Text(m.postedAt,style=LameTypography.caption)
          LameAuditDetails { Text(m.sourceId,style=LameTypography.monoMeta) }
          HorizontalDivider(color=LameColors.border)}}
        }
        val active=!s.busy && w.access.cutover=="ACTIVE"
        if("inventory.sort" in w.scopes)LameButton("Catat sortir",{model.begin("SORT")},Modifier.fillMaxWidth(),active)
        if("inventory.shrinkage" in w.scopes)LameSecondaryButton("Catat susut",{model.begin("SHRINKAGE")},Modifier.fillMaxWidth(),active)
       }
      }
      if(w.draft!=null && s.route!="form")LameSecondaryButton("Lanjutkan draf tersimpan",model::resume,Modifier.fillMaxWidth(),!s.busy)
      if(s.route!="operations")LameActionRow("Status operasi",{model.navigate("operations")},enabled=!s.busy)
     }
    }
    if(s.route!="home")LameSecondaryButton("Daftar stok",{keyboard?.hide();model.navigate("home")},Modifier.fillMaxWidth(),!s.busy)
   }}
  }
 }
}
@Composable private fun InventoryChoice(label:String,items:List<InventoryCatalog>,selected:String,enabled:Boolean,onSelect:(String)->Unit){
 LameCatalogChoice(label,items.map{it.id to it.name},selected,enabled,onSelect)
}
@Composable private fun InventoryForm(s:InventoryUiState,model:InventoryViewModel){
 val d=s.form ?: return;val w=s.workspace ?: return;val keyboard=LocalSoftwareKeyboardController.current
 Text(if(d.kind=="SORT")"Sortir / regrading" else "Susut stok",style=LameTypography.titleMedium)
 if(d.stage=="SAVED"){
  Text("Tersimpan di perangkat");w.operations.find{it.intent.operationId==d.operationId}?.let{InventoryOperationRow(it)}
  LameButton("Selesai melihat catatan",model::closeDraft,Modifier.fillMaxWidth(),!s.busy);return
 }
 val enabled=!s.busy && w.access.cutover=="ACTIVE" && inventoryScope(d.kind) in w.scopes
 val outputs=inventoryJson.decodeFromString<List<InventoryDraftOutput>>(d.outputs)
 if(d.stage=="REVIEW"){
  Text("Periksa sebelum menyimpan",style=LameTypography.titleMedium)
  Text("${w.catalog.find{it.id==d.commodityId}?.name} · ${w.catalog.find{it.id==d.sourceGradeId}?.name}")
  Text("Masuk / hilang: ${inventoryKg(parseKg(d.inputKg))}")
  outputs.forEach{Text("${w.catalog.find{g->g.id==it.gradeId}?.name}: ${inventoryKg(parseKg(it.kilograms))}")}
  if(d.kind=="SORT")Text("Susut proses: ${inventoryKg(parseKg(d.lossKg,true))}")
  Text(d.reason);Text("Stok tetap terakhir diketahui sampai diperbarui dari server.",style=LameTypography.caption)
  LameButton("Konfirmasi dan simpan",{keyboard?.hide();model.confirm()},Modifier.fillMaxWidth(),enabled)
  LameSecondaryButton("Ubah draf",{model.edit(d.copy(stage="EDIT"))},Modifier.fillMaxWidth(),enabled)
 }else{
  InventoryChoice("Komoditas",w.catalog.filter{it.kind=="COMMODITY"},d.commodityId,enabled){model.edit(d.copy(commodityId=it,sourceGradeId="",outputs="[]"))}
  val grades=w.catalog.filter{it.kind=="GRADE" && it.parentId==d.commodityId}
  InventoryChoice("Grade sumber",grades,d.sourceGradeId,enabled){model.edit(d.copy(sourceGradeId=it))}
  LameTextField(d.inputKg,{model.edit(d.copy(inputKg=it))},if(d.kind=="SORT")"Berat masuk (kg)" else "Berat hilang (kg)",enabled=enabled,keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.Decimal))
  if(d.kind=="SORT"){
   outputs.forEachIndexed{i,o->
    InventoryChoice("Grade hasil ${i+1}",grades,o.gradeId,enabled){g->model.edit(d.copy(outputs=inventoryJson.encodeToString(outputs.mapIndexed{j,v->if(i==j)v.copy(gradeId=g)else v})))}
    LameTextField(o.kilograms,{v->model.edit(d.copy(outputs=inventoryJson.encodeToString(outputs.mapIndexed{j,x->if(i==j)x.copy(kilograms=v)else x})))},"Hasil ${i+1} (kg)",enabled=enabled,keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.Decimal))
    LameSecondaryButton("Hapus hasil ${i+1}",{model.edit(d.copy(outputs=inventoryJson.encodeToString(outputs.filterIndexed{j,_->i!=j})))},Modifier.fillMaxWidth(),enabled)
   }
   LameSecondaryButton("Tambah grade hasil",{model.edit(d.copy(outputs=inventoryJson.encodeToString(outputs+InventoryDraftOutput())))},Modifier.fillMaxWidth(),enabled && outputs.size<100)
   LameTextField(d.lossKg,{model.edit(d.copy(lossKg=it))},"Susut proses (kg)",enabled=enabled,keyboardOptions=KeyboardOptions(keyboardType=KeyboardType.Decimal))
   Text("Masuk = total hasil + susut. Masukkan 0 secara eksplisit jika tanpa susut.")
  }
  LameTextField(d.reason,{model.edit(d.copy(reason=it))},"Alasan",enabled=enabled)
  LameButton("Review catatan",{keyboard?.hide();model.review()},Modifier.fillMaxWidth(),enabled)
 }
}
@Composable private fun InventoryOperationRow(s:InventoryStatus){
 Text("${if(s.intent.kind=="SORT")"Sortir" else "Susut"} · ${inventoryKg(s.intent.inputGrams)}",style=LameTypography.label)
 LameStatusChip(inventoryStatus(s.outbox.state),status=when(s.outbox.state){"ACKNOWLEDGED"->LameStatus.Success;"CONFLICT","ACCESS_REQUIRED"->LameStatus.Danger;else->LameStatus.Warning});if(s.outbox.errorCode.isNotEmpty())Text(inventoryProblem(s.outbox.errorCode),color=LameColors.warningText)
 Text("Operasi ${s.intent.operationId}",style=LameTypography.caption)
 s.receipt?.let{Text("Receipt ${it.acceptedAt}");Text("Sumber ${it.operation.sourceId} · pelaku ${it.actorId}",style=LameTypography.caption);Text(it.operation.reason)
  Text("Susut ${inventoryKg(it.operation.shrinkageGrams)}");it.operation.outputs.forEach{o->Text("${o.gradeId}: ${inventoryKg(o.quantityGrams)}")}}
 HorizontalDivider(color=LameColors.border)
}

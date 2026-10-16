package id.lame.app.inventory.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import id.lame.app.inventory.*
import id.lame.app.inventory.data.*
import id.lame.app.inventory.sync.InventoryTransport
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import retrofit2.HttpException
import java.util.concurrent.atomic.AtomicBoolean

data class InventoryUiState(val ready:Boolean=false,val busy:Boolean=false,val business:String?=null,val businesses:List<String> = emptyList(),
 val workspace:InventoryWorkspace?=null,val form:InventoryDraft?=null,val route:String="home",val grade:String?=null,val error:String?=null,val message:String?=null)
fun inventoryProblem(code:String)=when(code){
 "ACCESS_REQUIRED","FORBIDDEN","IDENTITY_CHANGED" -> "Akses stok diperlukan. Hubungi pengelola; catatan di perangkat tetap disimpan."
 "INVENTORY_INACTIVE" -> "Stok usaha belum aktif melalui prosedur yang disetujui. Sortir dan susut belum tersedia."
 "MASS_BALANCE" -> "Berat masuk harus sama dengan total hasil ditambah susut. Isi susut 0 jika tidak ada."
 "INSUFFICIENT_STOCK" -> "Stok sumber tidak cukup. Perbarui stok dan periksa catatan; jangan membuat operasi pengganti."
 "INVALID_QUANTITY","QUANTITY_OVERFLOW","INVALID_QUANTITY_OR_REASON" -> "Periksa berat kg (maksimal 3 desimal) dan alasan wajib, maksimal 500 byte."
 "INVALID_OUTPUTS","SOURCE_REQUIRED" -> "Pilih komoditas, grade sumber dan hasil yang sesuai; grade hasil tidak boleh berulang."
 "DRAFT_CHANGED","REVIEW_REQUIRED" -> "Draf berubah. Buka kembali dan review catatan yang sama."
 else -> "Catatan perlu diperiksa. Pertahankan ID operasi; jangan mencatat ulang hasil yang belum pasti."
}
fun inventoryStatus(s:String)=when(s){"PENDING"->"Menunggu pengiriman";"UNKNOWN"->"Menunggu kepastian server";"ACKNOWLEDGED"->"Diterima server";"CONFLICT"->"Perlu pemeriksaan";"ACCESS_REQUIRED"->"Akses diperlukan";else->"Tersimpan di perangkat"}
fun inventoryMovementLabel(kind:String)=when(kind){"OPENING"->"Stok awal";"PURCHASE_IN"->"Pembelian diterima";"PURCHASE_ADJUSTMENT"->"Penyesuaian pembelian";"SORT"->"Sortir";"SHRINKAGE"->"Susut";"SALE_OUT"->"Penjualan final";else->"Perubahan stok"}
class InventoryViewModel(private val repo:InventoryRepository,private val transport:InventoryTransport,private val enrollToken:suspend(String)->String):ViewModel(){
 private val mutable=MutableStateFlow(InventoryUiState());val state=mutable.asStateFlow();private val mutex=Mutex();private val acting=AtomicBoolean(false)
 init {viewModelScope.launch {while(isActive){mutex.withLock {reload()};delay(1000)}}}
 private suspend fun reload(){
  val businesses=repo.businesses();val b=mutable.value.business ?: businesses.firstOrNull()
  if(b==null){mutable.update {it.copy(ready=true,businesses=businesses)};return}
  try {val w=repo.workspace(b);mutable.update {it.copy(ready=true,business=b,businesses=businesses,workspace=w,form=if(it.form?.operationId==w.draft?.operationId)it.form else w.draft)}}
  catch(e:InventoryFault){mutable.update {it.copy(ready=true,business=b,businesses=businesses,workspace=null,form=null,error=inventoryProblem(e.code))}}
 }
 private fun action(block:suspend()->Unit){
  if(!acting.compareAndSet(false,true))return;mutable.update {it.copy(busy=true,error=null,message=null)}
  viewModelScope.launch {try {mutex.withLock {block();reload()}}
   catch(e:CancellationException){throw e}
   catch(e:InventoryFault){mutable.update {it.copy(error=inventoryProblem(e.code))};mutex.withLock {reload()}}
   catch(e:HttpException){if(e.code() in setOf(401,403)){mutable.value.business?.let {repo.blockAccess(it)};mutex.withLock {reload()}}else mutable.update {it.copy(error="Permintaan belum selesai. Periksa catatan tersimpan.")}}
   catch(_:java.io.IOException){mutable.update {it.copy(error="Belum terhubung. Stok terakhir diketahui tetap tersimpan; pengiriman menunggu jaringan.")}}
   catch(_:Exception){mutable.update {it.copy(error="Belum selesai. Periksa catatan yang sama sebelum mencoba lagi.")}}
   finally{acting.set(false);mutable.update {it.copy(busy=false)}}
  }
 }
 fun enroll(token:String)=action{val b=enrollToken(token.trim());mutable.value=InventoryUiState(business=b,busy=true)}
 fun selectBusiness(b:String)=action{mutable.value=InventoryUiState(business=b,busy=true)}
 fun navigate(route:String){if(!mutable.value.busy)mutable.update {it.copy(route=route,error=null,message=null)}}
 fun open(grade:String){mutable.update {it.copy(route="detail",grade=grade)}}
 fun refresh()=action{repo.refresh(mutable.value.business ?: throw InventoryFault("ACCESS_REQUIRED"),transport);mutable.update {it.copy(message="Pembaruan selesai. Angka tetap stok terakhir diketahui.")}}
 fun begin(kind:String)=action{val d=repo.beginDraft(mutable.value.business ?: throw InventoryFault("ACCESS_REQUIRED"),kind);mutable.update {it.copy(form=d,route="form")}}
 fun resume()=action{mutable.update {it.copy(form=repo.workspace(it.business!!).draft,route="form")}}
 fun edit(d:InventoryDraft){if(mutable.value.busy || d.stage=="SAVED")return;val next=d.copy(stage="EDIT");mutable.update {it.copy(form=next,error=null)}
  viewModelScope.launch {mutex.withLock {try{repo.editDraft(next)}catch(e:InventoryFault){mutable.update {it.copy(error=inventoryProblem(e.code))}}}}
 }
 fun review()=action{val d=mutable.value.form ?: throw InventoryFault("DRAFT_CHANGED");repo.editDraft(d);repo.reviewDraft(d.businessId,d.operationId);mutable.update {it.copy(form=d.copy(stage="REVIEW"))}}
 fun confirm()=action{val d=mutable.value.form ?: throw InventoryFault("DRAFT_CHANGED");repo.confirmDraft(d);mutable.update {it.copy(form=d.copy(stage="SAVED"),message="Tersimpan di perangkat. Menunggu receipt yang cocok dari server.")}}
 fun closeDraft()=action{mutable.value.form?.let {repo.closeDraft(it.businessId,it.operationId)};mutable.update {it.copy(form=null,route="home")}}
 fun retry(){repo.retry();mutable.update {it.copy(message="Antrean asli dijadwalkan ulang dengan ID yang sama.")}}
}

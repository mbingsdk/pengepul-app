package id.lame.app.sales.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import id.lame.app.sales.*
import id.lame.app.sales.data.*
import id.lame.app.sales.sync.SalesTransport
import id.lame.app.inventory.inventoryKg
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.encodeToString
import retrofit2.HttpException
import java.util.concurrent.atomic.AtomicBoolean

data class SalesUiState(val ready:Boolean=false,val busy:Boolean=false,val business:String?=null,val businesses:List<String> = emptyList(),val workspace:SalesWorkspace?=null,val form:SalesForm?=null,val editor:SalesEditor?=null,
 val route:String="home",val selected:String?=null,val detail:SalesDetail?=null,val history:List<ReceivableEffect> = emptyList(),val error:String?=null,val message:String?=null)
fun salesProblem(code:String)=when(code){
 "ACCESS_REQUIRED","FORBIDDEN","IDENTITY_CHANGED"->"Akses penjualan/piutang diperlukan. Hubungi pengelola. Catatan di perangkat tetap disimpan."
 "CUSTOMER_RECEIVABLE_INACTIVE"->"Piutang usaha belum aktif melalui prosedur yang disetujui. Finalisasi dan pembayaran belum tersedia."
 "INVENTORY_INACTIVE"->"Stok usaha belum aktif. Penjualan belum dapat difinalisasi."
 "STALE_REVIEW","REVIEW_MISMATCH","ACCEPTED_REVIEW_REQUIRED","INCOMPLETE_SOURCE","DEPENDENCY_PENDING"->"Review belum lengkap atau sudah berubah. Sinkronkan, muat penjualan, lalu review ulang secara eksplisit dengan aktor yang akan finalisasi."
 "INSUFFICIENT_STOCK"->"Stok tidak cukup. Periksa stok dan review ulang penjualan; jangan mengganti ID operasi yang belum pasti."
 "INSUFFICIENT_OUTSTANDING"->"Nominal melebihi piutang positif terakhir diketahui. Perbarui dan periksa pembayaran yang sudah diterima."
 "PAYMENT_CONFIRMATION_REQUIRED"->"Konfirmasikan bahwa uang pembayaran benar-benar sudah diterima."
 "ZERO_CONFIRMATION_REQUIRED"->"Harga nol memerlukan alasan dan konfirmasi eksplisit."
 "INVALID_AMOUNT","AMOUNT_OVERFLOW","INVALID_REQUEST","SALE_UNPRICED"->"Periksa nominal Rupiah integer, berat kg maksimal 3 desimal, harga dan alasan wajib. Nilai harus dalam batas yang didukung."
 "DRAFT_CHANGED","OPERATION_REUSED"->"Formulir berubah atau sudah tersimpan. Buka catatan yang sama; jangan membuat ID pengganti."
 else->"Catatan perlu diperiksa ($code). Hasil yang belum pasti tetap disimpan dengan identitas asli."
}
fun salesStatus(s:String)=when(s){"ACKNOWLEDGED"->"Diterima server";"UNKNOWN"->"Menunggu kepastian server";"PENDING"->"Menunggu pengiriman";"CONFLICT"->"Perlu pemeriksaan";"ACCESS_REQUIRED"->"Akses diperlukan";else->"Tersimpan di perangkat"}
fun salesKind(k:String)=when(k){"CUSTOMER"->"Pelanggan";"DRAFT"->"Draf penjualan";"REVIEW"->"Review penjualan";"FINALIZE"->"Finalisasi penjualan";"PAYMENT"->"Pembayaran pelanggan";else->k}
fun pendingSalesCustomers(w:SalesWorkspace):List<SalesCustomer> = if("sales.read" !in w.scopes)emptyList()else w.operations
 .filter{it.intent.kind=="CUSTOMER"&&it.queue.state in setOf("PENDING","UNKNOWN","ACKNOWLEDGED")}
 .mapNotNull{salesJson.decodeFromString<SalesCommand>(it.intent.payload).customer}
 .filter{c->w.customers.none{it.id==c.id}}.distinctBy{it.id}
class SalesViewModel(private val repo:SalesRepository,private val transport:SalesTransport,private val enrollToken:suspend(String)->String):ViewModel(){
 private val mutable=MutableStateFlow(SalesUiState());val state=mutable.asStateFlow();private val mutex=Mutex();private val acting=AtomicBoolean(false)
 init{viewModelScope.launch{while(isActive){mutex.withLock{reload()};delay(1000)}}}
 private suspend fun reload(){val bs=repo.businesses();val b=mutable.value.business?:bs.firstOrNull();if(b==null){mutable.update{it.copy(ready=true,businesses=bs)};return}
  try{val w=repo.workspace(b);mutable.update{s->val f=if(s.form?.operationId==w.form?.operationId)s.form else w.form
   s.copy(ready=true,business=b,businesses=bs,workspace=w,form=f,editor=if(f?.operationId==s.form?.operationId)s.editor else f?.let{salesJson.decodeFromString<SalesEditor>(it.payload)},
    detail=if("sales.read" in w.scopes)s.detail else null,history=if("receivable.read" in w.scopes)s.history else emptyList())}}
  catch(e:SalesFault){mutable.update{it.copy(ready=true,business=b,businesses=bs,workspace=null,form=null,editor=null,detail=null,history=emptyList(),error=salesProblem(e.code))}}
 }
 private fun action(block:suspend()->Unit){if(!acting.compareAndSet(false,true))return;mutable.update{it.copy(busy=true,error=null,message=null)}
  viewModelScope.launch{try{mutex.withLock{block();reload()}}catch(e:CancellationException){throw e}catch(e:SalesFault){mutable.update{it.copy(error=salesProblem(e.code))};mutex.withLock{reload()}}
   catch(e:HttpException){if(e.code() in setOf(401,403)){mutable.value.business?.let{repo.dao.block(it)};mutex.withLock{reload()}}else mutable.update{it.copy(error="Server belum menerima permintaan. Periksa catatan tersimpan.")}}
   catch(_:java.io.IOException){mutable.update{it.copy(error="Offline. Draf dan antrean tetap tersimpan. Saldo terakhir diketahui belum diperbarui.")}}
   catch(_:Exception){mutable.update{it.copy(error="Belum selesai. Periksa isian dan catatan yang sama sebelum mencoba lagi.")}}
   finally{acting.set(false);mutable.update{it.copy(busy=false)}}}
 }
 private fun business()=mutable.value.business?:throw SalesFault("ACCESS_REQUIRED")
 fun navigate(route:String){if(!mutable.value.busy)mutable.update{it.copy(route=route,error=null,message=null)}}
 fun enroll(token:String)=action{mutable.value=SalesUiState(business=enrollToken(token.trim()),busy=true)}
 fun selectBusiness(b:String)=action{mutable.value=SalesUiState(business=b,busy=true)}
 fun refresh()=action{repo.refresh(business(),transport);mutable.update{it.copy(message="Pembaruan selesai. Saldo tetap terakhir diketahui.")}}
 fun retry(){repo.retry();mutable.update{it.copy(message="Antrean asli dijadwalkan. Tidak ada ID operasi baru.")}}
 private suspend fun begin(kind:String,e:SalesEditor){val f=repo.beginForm(business(),kind,salesJson.encodeToString(e));mutable.update{it.copy(form=f,editor=salesJson.decodeFromString(f.payload),route="form")}}
 fun customer(c:SalesCustomer?=null)=action{begin("CUSTOMER",if(c==null)SalesEditor()else SalesEditor(entityId=c.id,revision=c.revision,name=c.name,phone=c.phone.orEmpty(),address=c.address,notes=c.notes,active=c.active))}
 fun sale(customer:String="")=action{begin("DRAFT",SalesEditor(customerId=customer,lines=listOf(SalesLineInput())))}
 fun payment(customer:String="")=action{begin("PAYMENT",SalesEditor(customerId=customer))}
 fun resume()=action{val f=repo.dao.form(business())?:throw SalesFault("DRAFT_CHANGED");mutable.update{it.copy(form=f,editor=salesJson.decodeFromString(f.payload),route="form")}}
 fun edit(e:SalesEditor){val s=mutable.value;val f=s.form?:return;if(s.busy||f.stage=="SAVED")return
  val next=f.copy(payload=salesJson.encodeToString(e),stage="EDIT");mutable.update{it.copy(form=next,editor=e,error=null)}
  viewModelScope.launch{mutex.withLock{try{repo.editForm(next)}catch(_:Exception){mutable.update{it.copy(error=salesProblem("DRAFT_CHANGED"))}}}}
 }
 fun reviewForm()=action{val f=mutable.value.form?:throw SalesFault("DRAFT_CHANGED");val e=mutable.value.editor!!;val a=repo.access.require(business(),salesScope(f.kind));e.command(business(),a.deviceId,f.operationId,f.kind)
  repo.reviewForm(f);mutable.update{it.copy(form=f.copy(stage="REVIEW"))}}
 fun confirm()=action{val f=mutable.value.form?:throw SalesFault("DRAFT_CHANGED");val e=mutable.value.editor!!;val a=repo.access.require(business(),salesScope(f.kind));repo.confirmForm(f,e.command(business(),a.deviceId,f.operationId,f.kind),e.moneyReceived)
  mutable.update{it.copy(form=f.copy(stage="SAVED"),message="Tersimpan di perangkat. Menunggu receipt server yang cocok.")}}
 fun closeForm()=action{mutable.value.form?.let{repo.closeForm(it.businessId,it.operationId)};mutable.update{it.copy(form=null,editor=null,route="home")}}
 fun openSale(id:String)=action{repo.access.require(business(),"sales.read");val d=repo.dao.cache(business(),"DETAIL",id)?.let{salesJson.decodeFromString<SalesDetail>(it.payload)}
  mutable.update{it.copy(selected=id,detail=d,route="sale")}}
 fun loadSale(id:String)=action{val d=repo.refreshDetail(business(),id,transport);mutable.update{it.copy(selected=id,detail=d,route="sale")}}
 fun editSale()=action{val d=mutable.value.detail?:throw SalesFault("INCOMPLETE_SOURCE");if(d.state=="FINALIZED")throw SalesFault("INVALID_STATE")
  begin("DRAFT",SalesEditor(entityId=d.draft.id,revision=d.draft.revision,customerId=d.draft.customerId,lines=d.draft.segments.map{SalesLineInput(it.id,it.commodityId,it.gradeId,inventoryKg(it.grams).removeSuffix(" kg"),it.rupiahPerKg?.toString().orEmpty(),it.zeroConfirmed,it.zeroReason)}))}
 fun prepareReview()=action{val id=mutable.value.selected?:throw SalesFault("INCOMPLETE_SOURCE");val d=repo.refreshDetail(business(),id,transport);val c=d.reviewCandidate?:throw SalesFault("SALE_UNPRICED")
  begin("REVIEW",SalesEditor(entityId=id,customerId=d.draft.customerId,review=SalesReviewCommand(id,salesId(),d.draft.revision,c.reviewHash),reason="Review penjualan"));mutable.update{it.copy(detail=d)}}
 fun prepareFinal()=action{val b=business();val id=mutable.value.selected?:throw SalesFault("INCOMPLETE_SOURCE")
  val status=repo.workspace(b).operations.lastOrNull{it.intent.kind=="REVIEW"&&it.intent.entityId==id&&it.queue.state=="ACKNOWLEDGED"}?:throw SalesFault("ACCEPTED_REVIEW_REQUIRED")
  val r=salesJson.decodeFromString<SalesCommand>(status.intent.payload).review!!
  val snap=repo.dao.snapshot(b,"REVIEW",r.reviewId)?.let{salesJson.decodeFromString<SalesReview>(it.payload)}?:throw SalesFault("ACCEPTED_REVIEW_REQUIRED")
  repo.finalReview(b,SalesFinalizeCommand(id,r.reviewId,r.draftRevision,r.reviewHash,snap.customerId,id))
  begin("FINALIZE",SalesEditor(entityId=id,customerId=snap.customerId,review=r,reason="Finalisasi penjualan"))}
 fun openReceivable(id:String)=action{repo.access.require(business(),"receivable.read");mutable.update{it.copy(selected=id,route="receivable",history=repo.history(business(),id))}}
 fun loadReceivable(id:String)=action{repo.refreshPosition(business(),id,transport);mutable.update{it.copy(selected=id,route="receivable",history=repo.history(business(),id))}}
}

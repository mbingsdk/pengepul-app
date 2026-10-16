package id.lame.app.sales.data

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.sales.*
import id.lame.app.sales.sync.SalesTransport
import id.lame.app.weighing.data.CatalogItem
import id.lame.app.inventory.inventoryId
import kotlinx.serialization.*
import kotlinx.serialization.json.*
import retrofit2.HttpException

@Serializable data class SalesDependency(val kind:String,val operationId:String)
private fun definitiveRejection(q:SalesOutbox)=q.state=="CONFLICT"&&q.kind!="PAYMENT"&&q.errorCode in setOf("STALE_REVIEW","INVALID_STATE","INSUFFICIENT_STOCK")
data class SalesStatus(val intent:SalesIntent,val queue:SalesOutbox,val receipt:SalesReceipt?)
data class SalesWorkspace(val access:SalesAccess,val scopes:Set<String>,val customers:List<SalesCustomer>,val catalog:List<CatalogItem>,val details:List<SalesDetail>,val positions:List<SalesPosition>,val operations:List<SalesStatus>,val form:SalesForm?)
class SalesRepository(val database:AppDatabase,private val enqueue:()->Unit={}){
 val dao=database.salesDao();val access=SalesAccessStore(database)
 fun retry()=enqueue()
 suspend fun businesses()=dao.contexts().map{it.businessId}
 suspend fun workspace(b:String):SalesWorkspace=database.withTransaction {
  val a=access.require(b);val scopes=salesJson.decodeFromString<List<String>>(a.scopes).toSet()
  val operations=dao.outbox(b).mapNotNull{q->val i=dao.operation(b,q.kind,q.operationId)?:return@mapNotNull null
   val read=if(i.kind=="PAYMENT")"receivable.read" else "sales.read"
   if(read !in scopes&&(salesScope(i.kind) !in scopes||i.actorId!=a.userId||i.deviceId!=a.deviceId))return@mapNotNull null
   SalesStatus(i,q,dao.receipt(b,q.kind,q.operationId)?.let{salesJson.decodeFromString<SalesReceipt>(it.payload)})}
  SalesWorkspace(a,scopes,if("sales.read" in scopes)dao.caches(b,"CUSTOMER").map{salesJson.decodeFromString<SalesCustomer>(it.payload)}else emptyList(),
   dao.caches(b,"CATALOG").map{salesJson.decodeFromString<CatalogItem>(it.payload)},
   if("sales.read" in scopes)dao.caches(b,"DETAIL").map{salesJson.decodeFromString<SalesDetail>(it.payload)}else emptyList(),
   if("receivable.read" in scopes&&a.receivableState=="ACTIVE")dao.positions(b)else emptyList(),operations,dao.form(b)?.takeIf{salesScope(it.kind) in scopes})
 }
 suspend fun verify(b:String,t:SalesTransport){try{val v=t.capabilities(b);if(v.capabilities.access.businessId!=b)throw SalesFault("TENANT_MISMATCH");access.cache(v)}catch(e:HttpException){if(e.code() in setOf(401,403))dao.block(b);throw e}catch(e:SalesFault){dao.block(b);throw e}}
 private suspend fun <T> authorizedRead(b:String,body:suspend()->T):T {try{return body()}catch(e:HttpException){
  if(e.code() in setOf(401,403)){dao.block(b);throw e}
  val code=runCatching{salesJson.parseToJsonElement(e.response()?.errorBody()?.string().orEmpty()).jsonObject.getValue("error").jsonObject.getValue("code").jsonPrimitive.content}.getOrNull()
  if(code=="INVENTORY_INACTIVE")dao.inventoryInactive(b)
  if(code=="CUSTOMER_RECEIVABLE_INACTIVE")dao.receivableInactive(b)
  if(code!=null&&e.code() in setOf(404,409,422))throw SalesFault(code)
  throw e
 }}
 suspend fun refresh(b:String,t:SalesTransport)=authorizedRead(b){
  verify(b,t);val a=access.require(b);val scopes=salesJson.decodeFromString<List<String>>(a.scopes);val at=System.currentTimeMillis()
  val catalog=t.catalog(b);catalog.forEach{if(it.businessId!=b||it.kind !in setOf("COMMODITY","GRADE"))throw SalesFault("TENANT_MISMATCH")}
  val customers=mutableListOf<SalesCustomer>()
  if("sales.read" in scopes){var cursor:String?=null;val cursors=mutableSetOf<String>();val ids=mutableSetOf<String>()
   do{val p=t.customers(b,cursor);p.items.forEach{it.validate();if(it.revision<1||!ids.add(it.id))throw SalesFault("INVALID_CUSTOMERS");customers.add(it)};cursor=p.nextCursor.takeIf{it.isNotEmpty()};if(cursor!=null&&!cursors.add(cursor))throw SalesFault("INVALID_CURSOR");if(customers.size>100000)throw SalesFault("CACHE_LIMIT")}while(cursor!=null)}
  database.withTransaction{access.require(b);catalog.forEach{saveCache(SalesCache(b,"CATALOG",it.id,salesJson.encodeToString(it),at))};if("sales.read" in scopes){access.require(b,"sales.read");customers.forEach{saveCustomer(b,it,at)}}}
  if("receivable.read" in scopes&&a.receivableState=="ACTIVE")for(id in (customers.map{it.id}+dao.positions(b).map{it.customerId}).distinct())refreshPosition(b,id,t)
 }
 private suspend fun saveCache(c:SalesCache){val old=dao.cache(c.businessId,c.kind,c.id);if(old==null||old.fetchedAt<=c.fetchedAt)dao.saveCache(c)}
 private suspend fun saveCustomer(b:String,c:SalesCustomer,at:Long){val old=dao.cache(b,"CUSTOMER",c.id)?.let{salesJson.decodeFromString<SalesCustomer>(it.payload)}
  if(old!=null&&old.revision==c.revision&&old!=c)throw SalesFault("CUSTOMER_CHANGED");if(old==null||old.revision<=c.revision)saveCache(SalesCache(b,"CUSTOMER",c.id,salesJson.encodeToString(c),at))}
 suspend fun refreshPosition(b:String,id:String,t:SalesTransport)=authorizedRead(b){
  access.require(b,"receivable.read");inventoryId(id);val at=System.currentTimeMillis();val p=t.position(b,id)
  if(p.businessId!=b||p.customerId!=id)throw SalesFault("TENANT_MISMATCH")
  val effects=linkedMapOf<Pair<String,String>,ReceivableEffect>();var cursor:String?=null;val cursors=mutableSetOf<String>()
  do{val page=t.history(b,id,cursor);if(page.businessId!=b||page.customerId!=id)throw SalesFault("TENANT_MISMATCH")
   page.items.forEach{e->listOf(e.sourceId,e.actorId).forEach(::inventoryId);salesTime(e.postedAt);e.operationId?.let(::inventoryId)
    if(e.customerId!=id||e.kind !in setOf("OPENING","SALE","PAYMENT")||effects.put(e.kind to e.sourceId,e)!=null)throw SalesFault("INVALID_HISTORY")}
   cursor=page.nextCursor.takeIf{it.isNotEmpty()};if(cursor!=null&&!cursors.add(cursor))throw SalesFault("INVALID_CURSOR");if(effects.size>100000)throw SalesFault("CACHE_LIMIT")
  }while(cursor!=null)
  database.withTransaction{access.require(b,"receivable.read");effects.values.forEach{e->val row=SalesHistoryRow(b,e.kind,e.sourceId,id,e.amountRupiah,salesJson.encodeToString(e));val old=dao.effect(b,e.kind,e.sourceId);if(old!=null&&old!=row)throw SalesFault("HISTORY_CHANGED");if(old==null)dao.insertHistory(row)}
   if(at>=(dao.position(b,id)?.fetchedAt?:Long.MIN_VALUE))dao.savePosition(SalesPosition(b,id,p.receivableRupiah,at))}
 }
 suspend fun history(b:String,id:String):List<ReceivableEffect>{access.require(b,"receivable.read");return dao.history(b,id).map{salesJson.decodeFromString<ReceivableEffect>(it.payload)}.sortedBy{salesTime(it.postedAt)}}
 suspend fun refreshDetail(b:String,id:String,t:SalesTransport):SalesDetail=authorizedRead(b){
  access.require(b,"sales.read");inventoryId(id);val at=System.currentTimeMillis();val d=t.detail(b,id);d.draft.validate()
  if(d.draft.id!=id||d.draft.revision<1||d.state !in setOf("DRAFT","REVIEW","FINALIZED"))throw SalesFault("INVALID_SNAPSHOT")
  val customer=if(d.state!="FINALIZED")t.customer(b,d.draft.customerId)else null
  d.reviewCandidate?.let{if(customer==null||salesCandidate(b,d.draft,customer)!=it)throw SalesFault("REVIEW_MISMATCH")}
  if(d.state=="FINALIZED"){
   val f=d.final?:throw SalesFault("INVALID_SNAPSHOT");val r=f.receipt
   if(r.businessId!=b||r.saleId!=id||r.sourceId!=id||r.status!="FINALIZED"||r.customerId!=d.draft.customerId||r.draftRevision!=d.draft.revision||r.reviewHash!=salesHash(f.canonical)||!f.canonical.startsWith("sales-review-v1\n$b\n$id\n"))throw SalesFault("RECEIPT_MISMATCH")
  }
  database.withTransaction{access.require(b,"sales.read");customer?.let{saveCustomer(b,it,at)};val old=dao.cache(b,"DETAIL",id)?.let{salesJson.decodeFromString<SalesDetail>(it.payload)}
   if(old?.state=="FINALIZED"&&old!=d)throw SalesFault("FINAL_CHANGED")
   if(old==null||old.draft.revision<=d.draft.revision)saveCache(SalesCache(b,"DETAIL",id,salesJson.encodeToString(d),at))
   d.final?.let{snapshot(SalesSnapshot(b,"FINAL",id,salesJson.encodeToString(it)))}
  };d
 }
 suspend fun refreshReview(b:String,reviewId:String,t:SalesTransport):SalesReview=authorizedRead(b){
  access.require(b,"sales.read");val r=t.review(b,reviewId);val detail=refreshDetail(b,r.saleId,t)
  val c=detail.reviewCandidate?:throw SalesFault("STALE_REVIEW")
  if(r.reviewId!=reviewId||r.draftRevision!=detail.draft.revision||r.customerId!=detail.draft.customerId||r.canonical!=c.canonical||r.reviewHash!=c.reviewHash||r.grandTotalRupiah!=c.grandTotalRupiah)throw SalesFault("REVIEW_MISMATCH")
  val customer=dao.cache(b,"CUSTOMER",r.customerId)?.let{salesJson.decodeFromString<SalesCustomer>(it.payload)}?:throw SalesFault("INCOMPLETE_SOURCE")
  if(r.customerRevision!=customer.revision)throw SalesFault("STALE_REVIEW");inventoryId(r.actorId);salesTime(r.createdAt)
  database.withTransaction{access.require(b,"sales.read");snapshot(SalesSnapshot(b,"REVIEW",r.reviewId,salesJson.encodeToString(r)))};r
 }
 private suspend fun snapshot(s:SalesSnapshot){val old=dao.snapshot(s.businessId,s.kind,s.id);if(old!=null&&old!=s)throw SalesFault("SNAPSHOT_CHANGED");if(old==null)dao.insertSnapshot(s)}
 suspend fun finalReview(b:String,f:SalesFinalizeCommand):SalesReview {
  val a=access.require(b,"sales.write","FINALIZE");access.require(b,"sales.read")
  val review=dao.snapshot(b,"REVIEW",f.reviewId)?.let{salesJson.decodeFromString<SalesReview>(it.payload)}?:throw SalesFault("ACCEPTED_REVIEW_REQUIRED")
  val detail=dao.cache(b,"DETAIL",f.saleId)?.let{salesJson.decodeFromString<SalesDetail>(it.payload)}?:throw SalesFault("INCOMPLETE_SOURCE")
  val customer=dao.cache(b,"CUSTOMER",f.customerId)?.let{salesJson.decodeFromString<SalesCustomer>(it.payload)}?:throw SalesFault("INCOMPLETE_SOURCE")
  val c=salesCandidate(b,detail.draft,customer)
  if(detail.state!="REVIEW"||review.actorId!=a.userId||review.saleId!=f.saleId||review.customerId!=f.customerId||review.customerRevision!=customer.revision||review.draftRevision!=f.draftRevision||detail.draft.revision!=f.draftRevision||review.reviewHash!=f.reviewHash||review.canonical!=c.canonical||review.grandTotalRupiah!=c.grandTotalRupiah)throw SalesFault("STALE_REVIEW")
  val pending=dao.outbox(b).filter{it.state!="ACKNOWLEDGED"&&!definitiveRejection(it)}.mapNotNull{dao.operation(b,it.kind,it.operationId)}
  if(pending.any{(it.entityId==f.saleId&&it.kind in setOf("DRAFT","REVIEW"))||(it.entityId==f.customerId&&it.kind=="CUSTOMER")})throw SalesFault("DEPENDENCY_PENDING")
  val localReviews=dao.operations(b).filter{it.kind=="REVIEW"&&it.entityId==f.saleId}
  val latest=dao.outbox(b).lastOrNull{q->q.kind=="REVIEW"&&localReviews.any{it.operationId==q.operationId}}
  if(latest!=null){val op=salesJson.decodeFromString<SalesCommand>(dao.operation(b,"REVIEW",latest.operationId)!!.payload);if(op.review!!.reviewId!=f.reviewId||latest.state!="ACKNOWLEDGED")throw SalesFault("STALE_REVIEW")}
  return review
 }
 // Store exact bytes and dependencies atomically. An already saved command is returned unchanged.
 suspend fun queue(c:SalesCommand,moneyReceived:Boolean=false):SalesIntent {
  val result=database.withTransaction{val a=access.require(c.businessId,salesScope(c.kind()));c.validate();val raw=c.wire()
   if(c.deviceId!=a.deviceId)throw SalesFault("IDENTITY_CHANGED")
   dao.operation(c.businessId,c.kind(),c.operationId)?.let{if(it.payload!=raw||it.actorId!=a.userId)throw SalesFault("OPERATION_REUSED");return@withTransaction it}
   access.require(c.businessId,salesScope(c.kind()),c.kind())
   c.finalize?.let{finalReview(c.businessId,it)}
   c.review?.let{r->access.require(c.businessId,"sales.read");val d=dao.cache(c.businessId,"DETAIL",r.saleId)?.let{salesJson.decodeFromString<SalesDetail>(it.payload)}?:throw SalesFault("INCOMPLETE_SOURCE")
    val customer=dao.cache(c.businessId,"CUSTOMER",d.draft.customerId)?.let{salesJson.decodeFromString<SalesCustomer>(it.payload)}?:throw SalesFault("INCOMPLETE_SOURCE")
    if(d.state=="FINALIZED"||d.draft.revision!=r.draftRevision||d.reviewCandidate!=salesCandidate(c.businessId,d.draft,customer)||d.reviewCandidate?.reviewHash!=r.reviewHash)throw SalesFault("STALE_REVIEW")}
   if(c.payment!=null){if(!moneyReceived)throw SalesFault("PAYMENT_CONFIRMATION_REQUIRED")
    if("receivable.read" in salesJson.decodeFromString<List<String>>(a.scopes)){val p=dao.position(c.businessId,c.payment.customerId);if(p!=null&&(p.rupiah<=0||c.payment.amountRupiah>p.rupiah))throw SalesFault("INSUFFICIENT_OUTSTANDING")}}
   val existing=dao.operations(c.businessId);val queue=dao.outbox(c.businessId)
   // Only explicit server rejections that guarantee no posting may be followed
   // by an explicit correction/re-review. UNKNOWN, mismatches and revoked access
   // never authorize replacement operations. Original rejected records remain.
   val rejected=queue.filter(::definitiveRejection).map{it.kind to it.operationId}.toSet()
   if(c.finalize!=null&&existing.any{it.kind=="FINALIZE"&&it.entityId==c.entity()&&(it.kind to it.operationId) !in rejected})throw SalesFault("OUTCOME_REQUIRES_RECONCILIATION")
   if(c.finalize!=null&&existing.any{it.kind=="FINALIZE"&&it.entityId==c.entity()&&salesJson.decodeFromString<SalesCommand>(it.payload).finalize!!.reviewId==c.finalize.reviewId})throw SalesFault("STALE_REVIEW")
   val deps=existing.filter{i->((i.entityId==c.entity()&&i.kind!="PAYMENT")||(c.draft!=null&&i.kind=="CUSTOMER"&&i.entityId==c.draft.customerId))&&(i.kind to i.operationId) !in rejected}.map{SalesDependency(it.kind,it.operationId)}
   val row=SalesIntent(c.businessId,c.kind(),c.operationId,c.entity(),c.payment?.sourceId,a.deviceId,a.userId,raw,salesHash(raw),salesJson.encodeToString(deps))
   dao.insertIntent(row);dao.enqueue(SalesOutbox(businessId=c.businessId,kind=c.kind(),operationId=c.operationId));row
  };enqueue();return result
 }
 suspend fun beginForm(b:String,kind:String,payload:String,operationId:String=salesId()):SalesForm=database.withTransaction {
  access.require(b,salesScope(kind),kind);dao.form(b)?.let{return@withTransaction it};SalesForm(b,operationId,kind,payload).also{dao.saveForm(it)}
 }
 suspend fun editForm(f:SalesForm)=database.withTransaction {access.require(f.businessId,salesScope(f.kind));val old=dao.form(f.businessId)?:throw SalesFault("DRAFT_CHANGED");if(old.operationId!=f.operationId||old.kind!=f.kind||old.stage=="SAVED")throw SalesFault("DRAFT_CHANGED");dao.saveForm(f.copy(stage="EDIT"))}
 suspend fun reviewForm(f:SalesForm)=database.withTransaction{editForm(f);dao.saveForm(f.copy(stage="REVIEW"))}
 suspend fun confirmForm(f:SalesForm,c:SalesCommand,moneyReceived:Boolean=false):SalesIntent=database.withTransaction {
  val old=dao.form(f.businessId)?:throw SalesFault("DRAFT_CHANGED")
  if(f.stage!="REVIEW"||old.copy(stage="REVIEW")!=f||c.businessId!=f.businessId||c.operationId!=f.operationId||c.kind()!=f.kind)throw SalesFault("DRAFT_CHANGED")
  val editor=salesJson.decodeFromString<SalesEditor>(f.payload)
  if(editor.command(f.businessId,c.deviceId,f.operationId,f.kind)!=c || editor.moneyReceived!=moneyReceived)throw SalesFault("DRAFT_CHANGED")
  val row=queue(c,moneyReceived);if(old.stage!="SAVED")dao.saveForm(old.copy(stage="SAVED"));row
 }
 suspend fun closeForm(b:String,id:String)=database.withTransaction {access.require(b);val f=dao.form(b)?:return@withTransaction
  if(f.operationId!=id)throw SalesFault("DRAFT_CHANGED");dao.removeForm(b,id)}
}

package id.lame.app.inventory.data

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.inventory.*
import id.lame.app.inventory.sync.InventoryTransport
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.*
import retrofit2.HttpException
import java.util.UUID

data class InventoryStatus(val intent:InventoryIntent,val outbox:InventoryOutbox,val receipt:InventoryReceipt?)
data class InventoryWorkspace(val access:InventoryAccess,val scopes:Set<String>,val catalog:List<InventoryCatalog>,val snapshot:InventorySnapshot?,
 val stocks:List<InventoryStockRow>,val history:List<InventoryMovement>,val operations:List<InventoryStatus>,val draft:InventoryDraft?)
class InventoryRepository(private val database:AppDatabase,private val enqueue:()->Unit={}) {
 val dao=database.inventoryDao();val access=InventoryAccessStore(database)
 suspend fun businesses()=dao.contexts().map { it.businessId }
 suspend fun blockAccess(b:String)=dao.block(b)
 fun retry()=enqueue()
 suspend fun workspace(b:String):InventoryWorkspace=database.withTransaction {
  val a=access.require(b);val scopes=inventoryJson.decodeFromString<List<String>>(a.scopes).toSet();val read="inventory.read" in scopes && a.cutover=="ACTIVE"
  val ops=dao.outbox(b).mapNotNull { q -> val intent=dao.operation(b,q.operationId) ?: return@mapNotNull null
   if(!read && (intent.deviceId!=a.deviceId || intent.actorId!=a.userId || inventoryScope(intent.kind) !in scopes))return@mapNotNull null
   InventoryStatus(intent,q,dao.receipt(b,q.operationId)?.let { inventoryJson.decodeFromString<InventoryReceipt>(it.payload) })
  }
  InventoryWorkspace(a,scopes,dao.catalog(b),if(read)dao.snapshot(b) else null,if(read)dao.stocks(b) else emptyList(),
   if(read)dao.history(b).map { inventoryJson.decodeFromString<InventoryMovement>(it.payload) }.sortedByDescending { inventoryTime(it.postedAt) } else emptyList(),ops,dao.draft(b))
 }
 suspend fun verify(b:String,t:InventoryTransport) {
  try {val v=t.capabilities(b);if(v.capabilities.access.businessId!=b)throw InventoryFault("IDENTITY_CHANGED");access.cache(v)}
  catch(e:HttpException){if(e.code() in setOf(401,403))dao.block(b);throw e}
  catch(e:InventoryFault){dao.block(b);throw e}
 }
 suspend fun refresh(b:String,t:InventoryTransport) {
  verify(b,t);val a=access.require(b)
  try {
   val catalog=t.catalog(b)
   database.withTransaction {access.require(b);for(c in catalog){if(c.businessId!=b)throw InventoryFault("TENANT_MISMATCH");inventoryId(c.id);dao.saveCatalog(c)}}
   if(a.cutover!="ACTIVE" || "inventory.read" !in inventoryJson.decodeFromString<List<String>>(a.scopes))return
   val started=System.currentTimeMillis();val stocks=t.stocks(b);inventoryTime(stocks.observedAt)
   if(stocks.businessId!=b || stocks.items.map { it.commodityId to it.gradeId }.distinct().size!=stocks.items.size)throw InventoryFault("INVALID_SNAPSHOT")
   stocks.items.forEach {inventoryId(it.commodityId);inventoryId(it.gradeId);if(it.quantityGrams<0)throw InventoryFault("INVALID_SNAPSHOT")}
   val history=linkedMapOf<Triple<String,String,String>,InventoryMovement>();val cursors=mutableSetOf<String>();var cursor:String?=null
   do {val page=t.history(b,cursor);if(page.businessId!=b)throw InventoryFault("TENANT_MISMATCH");inventoryTime(page.observedAt)
    for(m in page.items){m.validate();if(history.put(Triple(m.sourceId,m.commodityId,m.gradeId),m)!=null)throw InventoryFault("DUPLICATE_HISTORY")}
    cursor=page.nextCursor.takeIf { it.isNotEmpty() };if(cursor!=null && !cursors.add(cursor))throw InventoryFault("INVALID_HISTORY_CURSOR")
    if(history.size>100000)throw InventoryFault("HISTORY_LIMIT")
   }while(cursor!=null)
   database.withTransaction {
    access.require(b,"inventory.read",true)
    for(m in history.values){val row=InventoryHistoryRow(b,m.sourceId,m.commodityId,m.gradeId,m.quantityGrams,inventoryJson.encodeToString(m));val old=dao.historyRow(b,m.sourceId,m.commodityId,m.gradeId)
     if(old!=null && old!=row)throw InventoryFault("HISTORY_CHANGED");if(old==null)dao.insertHistory(row)
    }
    // Pages and stocks are separate observations; never reconcile by summing pages.
    if(started >= (dao.snapshot(b)?.fetchedAt ?: Long.MIN_VALUE)) {
     dao.clearStocks(b);stocks.items.forEach {dao.insertStock(InventoryStockRow(b,it.commodityId,it.gradeId,it.quantityGrams))};dao.saveSnapshot(InventorySnapshot(b,stocks.observedAt,started))
    }
   }
  }catch(e:HttpException){
   if(e.code() in setOf(401,403))dao.block(b)
   if(e.code()==409){
    val code=runCatching { inventoryJson.parseToJsonElement(e.response()?.errorBody()?.string().orEmpty()).jsonObject["error"]?.jsonObject?.get("code")?.jsonPrimitive?.content }.getOrNull()
    if(code=="INVENTORY_INACTIVE")dao.inactive(b)
   }
   throw e
  }
 }
 suspend fun beginDraft(b:String,kind:String):InventoryDraft=database.withTransaction {
  access.require(b,inventoryScope(kind),true);dao.draft(b)?.let{return@withTransaction it}
  InventoryDraft(b,UUID.randomUUID().toString(),UUID.randomUUID().toString(),kind).also {dao.saveDraft(it)}
 }
 suspend fun editDraft(d:InventoryDraft)=database.withTransaction {
  access.require(d.businessId,inventoryScope(d.kind),true);val old=dao.draft(d.businessId) ?: throw InventoryFault("DRAFT_CHANGED")
  if(old.operationId!=d.operationId || old.sourceId!=d.sourceId || old.kind!=d.kind || old.stage=="SAVED")throw InventoryFault("DRAFT_CHANGED")
  dao.saveDraft(d.copy(stage="EDIT"))
 }
 private suspend fun operation(d:InventoryDraft):InventoryOperation {
  val a=access.require(d.businessId,inventoryScope(d.kind),true)
  val outputs=inventoryJson.decodeFromString<List<InventoryDraftOutput>>(d.outputs).map {InventoryOutput(it.gradeId,parseKg(it.kilograms))}
  val input=parseKg(d.inputKg)
  val op=InventoryOperation(d.businessId,a.deviceId,d.operationId,d.sourceId,d.kind,d.commodityId,d.sourceGradeId,input,
   if(d.kind=="SHRINKAGE")input else parseKg(d.lossKg,true),outputs,d.reason).canonical();op.validate()
  val catalog=dao.catalog(d.businessId)
  if(catalog.none {it.id==d.commodityId && it.kind=="COMMODITY"} || (outputs.map {it.gradeId}+d.sourceGradeId).any {g -> catalog.none {it.id==g && it.kind=="GRADE" && it.parentId==d.commodityId}})throw InventoryFault("SOURCE_REQUIRED")
  // Never consult hidden cache for write-only users: it could disclose stock by errors.
  if("inventory.read" in inventoryJson.decodeFromString<List<String>>(a.scopes) && dao.snapshot(d.businessId)!=null){
   val grams=dao.stocks(d.businessId).find {it.commodityId==d.commodityId && it.gradeId==d.sourceGradeId}?.grams ?: 0
   if(input>grams)throw InventoryFault("INSUFFICIENT_STOCK")
  }
  return op
 }
 suspend fun reviewDraft(b:String,id:String)=database.withTransaction {val d=dao.draft(b)?.takeIf {it.operationId==id && it.stage!="SAVED"} ?: throw InventoryFault("DRAFT_CHANGED");operation(d);dao.saveDraft(d.copy(stage="REVIEW"))}
 suspend fun confirmDraft(reviewed:InventoryDraft):InventoryIntent {
  val result=database.withTransaction {
   val d=dao.draft(reviewed.businessId) ?: throw InventoryFault("DRAFT_CHANGED");val a=access.require(d.businessId,inventoryScope(d.kind),true)
   if(reviewed.stage!="REVIEW" || d.copy(stage="REVIEW")!=reviewed)throw InventoryFault("DRAFT_CHANGED")
   dao.operation(d.businessId,d.operationId)?.let{return@withTransaction it}
   if(d.stage!="REVIEW")throw InventoryFault("REVIEW_REQUIRED")
   val op=operation(d);val raw=op.wire()
   val row=InventoryIntent(d.businessId,d.operationId,d.sourceId,a.deviceId,a.userId,d.kind,d.commodityId,d.sourceGradeId,op.inputGrams,op.shrinkageGrams,raw,inventoryHash(raw))
   dao.insertIntent(row);dao.enqueue(InventoryOutbox(businessId=d.businessId,operationId=d.operationId));dao.saveDraft(d.copy(stage="SAVED"));row
  };enqueue();return result
 }
 suspend fun closeDraft(b:String,id:String)=database.withTransaction {access.require(b);dao.removeDraft(b,id)}
}

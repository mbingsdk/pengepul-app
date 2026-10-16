package id.lame.app.sales.sync
import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.sales.*
import id.lame.app.sales.data.*
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.*
import kotlinx.serialization.json.*
import retrofit2.HttpException
import java.io.IOException

enum class SalesSyncResult { Complete, Examination, AccessRequired, Retry }
class SalesSync(private val db:AppDatabase,private val transport:SalesTransport){
 private val dao=db.salesDao();private val repo=SalesRepository(db)
 suspend fun flush():SalesSyncResult {
  var result=SalesSyncResult.Complete
  fun report(r:SalesSyncResult){if(r.ordinal>result.ordinal)result=r}
  for(context in dao.contexts()){
   val b=context.businessId
   try{repo.verify(b,transport)}catch(e:CancellationException){throw e}catch(e:Exception){report(handle(b,null,e));continue}
   var count=0
   for(q in dao.outbox(b)){
    if(q.state=="ACKNOWLEDGED"||q.state=="CONFLICT")continue
    if(count++>=200){report(SalesSyncResult.Retry);break}
    val i=dao.operation(b,q.kind,q.operationId)?:throw SalesFault("MISSING_INTENT")
    val deps=salesJson.decodeFromString<List<SalesDependency>>(i.dependencies)
    if(deps.any{dao.receipt(b,it.kind,it.operationId)==null}){report(SalesSyncResult.Examination);continue}
    try{
     val a=repo.access.require(b,salesScope(i.kind));if(a.deviceId!=i.deviceId||a.userId!=i.actorId)throw SalesFault("IDENTITY_CHANGED")
     if(salesHash(i.payload)!=i.requestHash)throw SalesFault("LOCAL_PAYLOAD_CHANGED")
     val c=salesJson.decodeFromString<SalesCommand>(i.payload);c.validate()
     val receipt=try{transport.receipt(b,i.kind,i.operationId)}catch(e:HttpException){if(e.code()!=404)throw e
      // Receipt lookup precedes replay eligibility: a previously accepted final is
      // recoverable even when a subsequent local snapshot is stale.
      repo.access.require(b,salesScope(i.kind),i.kind)
      db.withTransaction{dao.mark(b,i.kind,i.operationId,"UNKNOWN")}
      transport.send(b,i.kind,i.payload)
     }
     receipt.validate(c,i.actorId)
     if(c.finalize!=null){val review=dao.snapshot(b,"REVIEW",c.finalize.reviewId)?.let{salesJson.decodeFromString<SalesReview>(it.payload)}?:throw SalesFault("INCOMPLETE_SOURCE")
      if(receipt.grandTotalRupiah!=review.grandTotalRupiah||receipt.customerRevision!=review.customerRevision)throw SalesFault("RECEIPT_MISMATCH")}
     db.withTransaction{
      val old=dao.receipt(b,i.kind,i.operationId);val raw=salesJson.encodeToString(receipt)
      if(old!=null&&old.payload!=raw)throw SalesFault("RECEIPT_MISMATCH")
      if(old==null)dao.insertReceipt(SalesReceiptRow(b,i.kind,i.operationId,raw));dao.mark(b,i.kind,i.operationId,"ACKNOWLEDGED")
     }
    }catch(e:CancellationException){throw e}catch(e:Exception){val r=handle(b,i,e);report(r);if(r in setOf(SalesSyncResult.AccessRequired,SalesSyncResult.Retry))break}
   }
   // Hydrate accepted snapshots separately. Receipt acceptance is never undone by
   // a failed read; retry can finish hydration after process death.
   try{
    val a=repo.access.require(b);if("sales.read" in salesJson.decodeFromString<List<String>>(a.scopes)){
     for(q in dao.outbox(b).filter{it.state=="ACKNOWLEDGED"&&it.kind=="REVIEW"}){
      val c=salesJson.decodeFromString<SalesCommand>(dao.operation(b,q.kind,q.operationId)!!.payload)
      if(dao.snapshot(b,"REVIEW",c.review!!.reviewId)==null)repo.refreshReview(b,c.review.reviewId,transport)
     }
    }
   }catch(e:CancellationException){throw e}catch(e:Exception){report(handle(b,null,e))}
  };return result
 }
 private suspend fun handle(b:String,i:SalesIntent?,e:Exception):SalesSyncResult {
  val code=when(e){is HttpException->runCatching{salesJson.parseToJsonElement(e.response()?.errorBody()?.string().orEmpty()).jsonObject.getValue("error").jsonObject.getValue("code").jsonPrimitive.content}.getOrDefault("NEEDS_REVIEW");is SalesFault->e.code;is SerializationException->"INVALID_RESPONSE";else->"UNAVAILABLE"}
  if(e is IOException||(e is HttpException&&(e.code() in setOf(408,429)||e.code()>=500||code=="RETRY_REQUIRED")))return SalesSyncResult.Retry
  val access=(e is HttpException&&e.code() in setOf(401,403))||code in setOf("ACCESS_REQUIRED","FORBIDDEN","IDENTITY_CHANGED")
  val inactive=code in setOf("INVENTORY_INACTIVE","CUSTOMER_RECEIVABLE_INACTIVE")
  db.withTransaction{
   if(access)dao.block(b)
   if(code=="INVENTORY_INACTIVE")dao.inventoryInactive(b)
   if(code=="CUSTOMER_RECEIVABLE_INACTIVE")dao.receivableInactive(b)
   val targets=if(access)dao.outbox(b).filter{it.state !in setOf("ACKNOWLEDGED","CONFLICT")}else if(i!=null)dao.outbox(b).filter{it.kind==i.kind&&it.operationId==i.operationId&&it.state!="ACKNOWLEDGED"}else emptyList()
   targets.forEach{q->dao.mark(b,q.kind,q.operationId,if(access||inactive)"ACCESS_REQUIRED" else "CONFLICT",code);dao.issue(SalesIssue(b,q.kind,q.operationId,code,System.currentTimeMillis()))}
  }
  return if(access||inactive)SalesSyncResult.AccessRequired else SalesSyncResult.Examination
 }
}

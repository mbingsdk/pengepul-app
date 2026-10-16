package id.lame.app.sales
import android.content.Context
import androidx.test.core.app.ApplicationProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.finance.openFinanceDb
import id.lame.app.sales.data.*
import id.lame.app.sales.sync.*
import kotlinx.coroutines.*
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test
import java.io.File

class SalesAcceptanceTest {
 @Test fun durableSalesLifecycle()=runBlocking<Unit>{
  val context=ApplicationProvider.getApplicationContext<Context>();val stage=InstrumentationRegistry.getArguments().getString("salesStage")
  // Ordinary regression runs a local lifecycle; the explicit harness supplies
  // private credentials and a fresh PostgreSQL fixture for staged real HTTP.
  val input=stage?.let{salesJson.parseToJsonElement(File(context.filesDir,"sales-acceptance-input.json").readText()).jsonObject}
  fun value(k:String)=input!!.getValue(k).jsonPrimitive.content
  val f=SalesFixture();val b=if(input==null)f.b else value("business");val customer=if(input==null)f.customer.id else value("customer")
  val sale=if(input==null)salesId()else value("sale");val name=if(input==null)"sales-acceptance-${salesId()}.db"else value("database")
  val credentials=SalesCredentials(context);val transport:SalesTransport=if(input==null)f else HttpSalesTransport(salesApi(value("url")),credentials::authorization)
  val db=openFinanceDb(context,name);val repo=SalesRepository(db)
  try{
   if(stage==null||stage=="import"){
    if(input!=null)credentials.save(b,value("token"))else f.balance=700
    repo.refresh(b,transport);assertEquals(700L,repo.workspace(b).positions.single().rupiah);assertNull(db.financeDao().access(b));assertNull(db.inventoryDao().access(b));assertNull(db.purchaseDao().access(b))
   }
   if(stage==null||stage=="draftReview"){
    val a=repo.access.require(b);val c1=if(input==null)f.commodity else value("commodity");val g1=if(input==null)f.grade else value("grade");val c2=if(input==null)f.commodity else value("commodity2");val g2=if(input==null)f.grade else value("grade2")
    val command=SalesCommand(b,a.deviceId,salesId(),"Test disposable sale",draft=SalesDraft(sale,0,customer,listOf(SalesSegment(salesId(),c1,g1,1,500),SalesSegment(salesId(),c1,g1,1,1500),SalesSegment(salesId(),c2,g2,1001,1001))))
    repo.queue(command);assertEquals(SalesSyncResult.Complete,SalesSync(db,transport).flush())
    val detail=repo.refreshDetail(b,sale,transport);assertEquals(1005L,detail.reviewCandidate!!.grandTotalRupiah)
    val review=SalesCommand(b,a.deviceId,salesId(),"Reviewed disposable sale",review=SalesReviewCommand(sale,salesId(),1,detail.reviewCandidate.reviewHash));repo.queue(review)
    assertEquals(SalesSyncResult.Complete,SalesSync(db,transport).flush());assertNotNull(repo.dao.snapshot(b,"REVIEW",review.review!!.reviewId))
    assertEquals(2,repo.dao.operations(b).size);assertTrue(repo.dao.operations(b).none{it.kind=="FINALIZE"})
   }
   if(stage==null||stage=="prepare"){
    val review=repo.dao.operations(b).single{it.kind=="REVIEW"}.let{salesJson.decodeFromString<SalesCommand>(it.payload).review!!}
    val editor=SalesEditor(entityId=sale,customerId=customer,review=review,reason="Explicit disposable finalization")
    val form=repo.beginForm(b,"FINALIZE",salesJson.encodeToString(editor));repo.reviewForm(form);val cmd=editor.command(b,repo.access.require(b).deviceId,form.operationId,"FINALIZE")
    assertEquals(repo.confirmForm(form.copy(stage="REVIEW"),cmd),repo.confirmForm(form.copy(stage="REVIEW"),cmd));assertEquals(700L,repo.workspace(b).positions.single().rupiah)
   }
   if(stage=="lost"){assertEquals(SalesSyncResult.Retry,SalesSync(db,transport).flush());assertEquals("UNKNOWN",repo.dao.outbox(b).last().state)}
   if(stage==null||stage=="recover"){
    coroutineScope{repeat(3){launch(Dispatchers.IO){SalesSync(db,transport).flush()}}}
    assertTrue(repo.dao.outbox(b).all{it.state=="ACKNOWLEDGED"});assertEquals(700L,repo.workspace(b).positions.single().rupiah)
    repo.refreshPosition(b,customer,transport);assertEquals(1705L,repo.workspace(b).positions.single().rupiah)
    if(input!=null){val detail=repo.refreshDetail(b,sale,transport);assertEquals("FINALIZED",detail.state);assertEquals(1005L,detail.final!!.receipt.grandTotalRupiah)}
   }
   if(stage==null||stage=="payments"){
    for(amount in listOf(705L,1000L)){
     val c=SalesCommand(b,repo.access.require(b).deviceId,salesId(),"Payment already received",payment=SalesPayment(salesId(),customer,amount,salesNow()))
     repo.queue(c,true);assertEquals(repo.queue(c,true),repo.dao.operation(b,"PAYMENT",c.operationId))
     assertEquals(SalesSyncResult.Complete,SalesSync(db,transport).flush());repo.refreshPosition(b,customer,transport)
    };assertEquals(0L,repo.workspace(b).positions.single().rupiah);assertEquals(5,repo.dao.operations(b).size)
   }
   if(input!=null)File(context.filesDir,"sales-acceptance-result.json").writeText(buildJsonObject{put("operations",buildJsonArray{repo.dao.operations(b).forEach{op->add(buildJsonObject{put("id",op.operationId);put("kind",op.kind);put("payload",op.payload);put("receipt",repo.dao.receipt(b,op.kind,op.operationId)?.payload?:"")})}})}.toString())
  }finally{db.close();if(input==null)context.deleteDatabase(name)}
 }
}

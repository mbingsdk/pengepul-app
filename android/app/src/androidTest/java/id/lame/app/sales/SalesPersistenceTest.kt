package id.lame.app.sales

import android.content.Context
import androidx.room.withTransaction
import androidx.test.core.app.ApplicationProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.finance.openFinanceDb
import id.lame.app.finance.financeDate
import id.lame.app.finance.financeHttpError
import id.lame.app.sales.data.*
import id.lame.app.sales.sync.*
import id.lame.app.weighing.data.CatalogItem
import kotlinx.coroutines.*
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test
import java.io.IOException

internal class SalesFixture:SalesTransport {
 val b=salesId();val actor=salesId();val device=salesId();val commodity=salesId();val grade=salesId();val customer=SalesCustomer(salesId(),1,"Pelanggan uji")
 var cap=SalesCapabilities(SalesGrant(b,actor,device,"OWNER",salesScopes.toList(),financeDate(System.currentTimeMillis()+3600000)),"ACTIVE","ACTIVE")
 var revoked=false;var lose=false;var reject:String?=null;var malformed=false;var balance=1705L
 val receipts=linkedMapOf<Pair<String,String>,SalesReceipt>();val sends=mutableListOf<String>();val lookups=mutableListOf<Pair<String,String>>()
 val customers=linkedMapOf(customer.id to customer);val drafts=linkedMapOf<String,SalesDraft>();val reviews=linkedMapOf<String,SalesReview>();val effects=mutableListOf<ReceivableEffect>()
 override suspend fun capabilities(b:String):VerifiedSalesAccess {if(revoked)financeHttpError(403,"FORBIDDEN");return VerifiedSalesAccess(cap,System.currentTimeMillis())}
 override suspend fun catalog(b:String)=listOf(CatalogItem(b,commodity,"COMMODITY","Wortel",createdAt=salesNow(),updatedAt=salesNow()),CatalogItem(b,grade,"GRADE","Grade uji",parentId=commodity,createdAt=salesNow(),updatedAt=salesNow()))
 override suspend fun customers(b:String,after:String?)=SalesCustomers(customers.values.toList(),"")
 override suspend fun customer(b:String,id:String)=customers[id]?:financeHttpError(404,"NOT_FOUND")
 override suspend fun detail(b:String,id:String):SalesDetail {val d=drafts[id]?:financeHttpError(404,"NOT_FOUND");return SalesDetail(d,if(reviews.values.any{it.saleId==id})"REVIEW"else"DRAFT",salesCandidate(b,d,customer(b,d.customerId)))}
 override suspend fun review(b:String,id:String)=reviews[id]?:financeHttpError(404,"NOT_FOUND")
 override suspend fun position(b:String,id:String)=ReceivablePosition(b,id,balance)
 override suspend fun history(b:String,id:String,after:String?)=ReceivableHistory(b,id,effects.toList(),"")
 override suspend fun receipt(b:String,kind:String,id:String):SalesReceipt=synchronized(this){lookups.add(kind to id);receipts[kind to id]?:financeHttpError(404,"NOT_FOUND")}
 override suspend fun send(b:String,kind:String,body:String):SalesReceipt=synchronized(this){
  reject?.let{financeHttpError(409,it)};val c=salesJson.decodeFromString<SalesCommand>(body);sends.add(body)
  val r=receipts.getOrPut(kind to c.operationId){when(kind){
   "CUSTOMER"->{val p=c.customer!!.copy(revision=c.customer.revision+1);customers[p.id]=p;SalesReceipt(b,c.operationId,"ACCEPTED",entityId=p.id,revision=p.revision)}
   "DRAFT"->{val d=c.draft!!.copy(revision=c.draft.revision+1);drafts[d.id]=d;SalesReceipt(b,c.operationId,"ACCEPTED",entityId=d.id,revision=d.revision)}
   "REVIEW"->{val v=c.review!!;val d=drafts.getValue(v.saleId);val customer=customers.getValue(d.customerId);val candidate=salesCandidate(b,d,customer)
    reviews[v.reviewId]=SalesReview(v.reviewId,v.saleId,v.draftRevision,customer.id,customer.revision,actor,candidate.canonical,candidate.reviewHash,candidate.grandTotalRupiah,salesNow());SalesReceipt(b,c.operationId,"REVIEWED",saleId=v.saleId,reviewId=v.reviewId,draftRevision=v.draftRevision,reviewHash=v.reviewHash)}
   "FINALIZE"->{val f=c.finalize!!;val r=reviews.getValue(f.reviewId);balance=Math.addExact(balance,r.grandTotalRupiah);SalesReceipt(b,c.operationId,"FINALIZED",saleId=f.saleId,reviewId=f.reviewId,draftRevision=f.draftRevision,reviewHash=f.reviewHash,customerId=f.customerId,sourceId=f.sourceId,customerRevision=r.customerRevision,actorId=actor,reason=c.reason,grandTotalRupiah=r.grandTotalRupiah,acceptedAt=salesNow())}
   else->{val p=c.payment!!;if(p.amountRupiah>balance)financeHttpError(409,"INSUFFICIENT_OUTSTANDING");balance-=p.amountRupiah;effects.add(ReceivableEffect("PAYMENT",p.sourceId,p.customerId,-p.amountRupiah,actor,c.reason,salesNow(),c.operationId));SalesReceipt(b,c.operationId,"ACCEPTED",sourceId=p.sourceId,customerId=p.customerId,deviceId=device,actorId=actor,amountRupiah=p.amountRupiah,reason=c.reason,occurredAt=p.occurredAt,acceptedAt=salesNow())}
  }}
  if(lose){lose=false;throw IOException("committed response lost")};if(malformed)r.copy(operationId=salesId())else r
 }
 fun payment(amount:Long)=SalesCommand(b,device,salesId(),"Uang diterima",payment=SalesPayment(salesId(),customer.id,amount,salesNow()))
}
class SalesPersistenceTest {
 private val context get()=ApplicationProvider.getApplicationContext<Context>()
 @Test fun offlineRestartDoubleTapResponseLossConcurrentRecoveryAndImmutableRecords()=runBlocking<Unit>{
  val name="sales-${salesId()}.db";var db=openFinanceDb(context,name);val f=SalesFixture()
  try{var repo=SalesRepository(db);repo.refresh(f.b,f);val e=SalesEditor(customerId=f.customer.id,amount="705",reason="Uang diterima",moneyReceived=true)
   val form=repo.beginForm(f.b,"PAYMENT",salesJson.encodeToString(e));repo.reviewForm(form);val reviewed=form.copy(stage="REVIEW");val c=e.command(f.b,f.device,form.operationId,"PAYMENT")
   db.close();db=openFinanceDb(context,name);repo=SalesRepository(db);assertEquals(reviewed,repo.dao.form(f.b))
   val first=repo.confirmForm(reviewed,c,true);assertEquals(first,repo.confirmForm(reviewed,c,true));assertEquals(1,repo.dao.operations(f.b).size);assertEquals(1705L,repo.workspace(f.b).positions.single().rupiah)
   f.lose=true;assertEquals(SalesSyncResult.Retry,SalesSync(db,f).flush());assertEquals("UNKNOWN",repo.dao.outbox(f.b).single().state)
   db.close();db=openFinanceDb(context,name);repo=SalesRepository(db)
   // Force both workers into receipt recovery before either can acknowledge.
   // Without this barrier the second worker may correctly see ACKNOWLEDGED and
   // skip its lookup; scheduler timing is not a posting invariant.
   val entered=java.util.concurrent.atomic.AtomicInteger();val both=CompletableDeferred<Unit>()
   val recovery=object:SalesTransport by f {override suspend fun receipt(b:String,kind:String,id:String):SalesReceipt {
    val receipt=f.receipt(b,kind,id);if(id==c.operationId){if(entered.incrementAndGet()==2)both.complete(Unit);both.await()};return receipt
   }}
   withTimeout(10000){coroutineScope{awaitAll(async{SalesSync(db,recovery).flush()},async{SalesSync(db,recovery).flush()})}}
   assertEquals(1,f.receipts.size);assertEquals(1000L,f.balance);assertEquals("ACKNOWLEDGED",repo.dao.outbox(f.b).single().state);assertEquals(first.payload,repo.dao.operations(f.b).single().payload)
   assertEquals(1705L,repo.workspace(f.b).positions.single().rupiah);repo.refreshPosition(f.b,f.customer.id,f);assertEquals(1000L,repo.workspace(f.b).positions.single().rupiah)
   repo.queue(f.payment(1000),true);assertEquals(SalesSyncResult.Complete,SalesSync(db,f).flush());repo.refreshPosition(f.b,f.customer.id,f);assertEquals(0L,repo.workspace(f.b).positions.single().rupiah)
   assertEquals(2,repo.history(f.b,f.customer.id).size);assertTrue(f.lookups.size>=4)
   withContext(Dispatchers.IO){for(table in listOf("sales_operations","sales_receipts","sales_history")){try{db.openHelper.writableDatabase.execSQL("DELETE FROM $table");fail(table)}catch(_:android.database.sqlite.SQLiteConstraintException){}}
    try{db.openHelper.writableDatabase.execSQL("UPDATE sales_positions SET rupiah=1.5");fail()}catch(_:android.database.sqlite.SQLiteConstraintException){}}
  }finally{db.close();context.deleteDatabase(name)}
 }
 @Test fun dependenciesReviewActorAndStaleSnapshots()=runBlocking<Unit>{
  val name="sales-deps-${salesId()}.db";val db=openFinanceDb(context,name);val f=SalesFixture();val r=SalesRepository(db)
  try{r.verify(f.b,f);val customer=f.customer.copy(id=salesId(),revision=0);val cust=SalesCommand(f.b,f.device,salesId(),"Tambah",customer=customer)
   val d=SalesDraft(salesId(),0,customer.id,listOf(SalesSegment(salesId(),f.commodity,f.grade,1003,1000)))
   val draft=SalesCommand(f.b,f.device,salesId(),"Jual",draft=d);r.queue(cust);val pending=r.queue(draft)
   assertEquals(listOf(SalesDependency("CUSTOMER",cust.operationId)),salesJson.decodeFromString<List<SalesDependency>>(pending.dependencies));f.reject="INVALID_STATE"
   SalesSync(db,f).flush();assertTrue(f.sends.isEmpty());assertEquals("PENDING",r.dao.outbox(f.b).last().state)
   // Separate unaffected sale verifies review/final binding without bypassing the conflict.
   f.reject=null;val sale=SalesDraft(salesId(),0,f.customer.id,d.segments);r.queue(SalesCommand(f.b,f.device,salesId(),"Jual",draft=sale));SalesSync(db,f).flush()
   val detail=r.refreshDetail(f.b,sale.id,f);val review=SalesReviewCommand(sale.id,salesId(),1,detail.reviewCandidate!!.reviewHash)
   r.queue(SalesCommand(f.b,f.device,salesId(),"Review",review=review));SalesSync(db,f).flush()
   val final=SalesFinalizeCommand(sale.id,review.reviewId,1,review.reviewHash,f.customer.id,sale.id);r.finalReview(f.b,final)
   val snapshot=r.dao.snapshot(f.b,"REVIEW",review.reviewId)!!;assertEquals(f.actor,salesJson.decodeFromString<SalesReview>(snapshot.payload).actorId)
   val other=f.reviews.getValue(review.reviewId).copy(reviewId=salesId(),actorId=salesId());r.dao.insertSnapshot(SalesSnapshot(f.b,"REVIEW",other.reviewId,salesJson.encodeToString(other)))
   try{r.finalReview(f.b,final.copy(reviewId=other.reviewId));fail()}catch(e:SalesFault){assertEquals("STALE_REVIEW",e.code)}
   f.customers[f.customer.id]=f.customer.copy(revision=2,name="Updated");r.refreshDetail(f.b,sale.id,f)
   try{r.finalReview(f.b,final);fail()}catch(e:SalesFault){assertEquals("STALE_REVIEW",e.code)}
   assertEquals(snapshot,r.dao.snapshot(f.b,"REVIEW",review.reviewId))
  }finally{db.close();context.deleteDatabase(name)}
 }
 @Test fun scopeIsolationRevocationExpiryInactiveAndAtomicRollback()=runBlocking<Unit>{
  val name="sales-access-${salesId()}.db";val db=openFinanceDb(context,name);val f=SalesFixture();val r=SalesRepository(db)
  try{r.refresh(f.b,f);val other=SalesFixture();r.refresh(other.b,other);assertEquals(other.b,r.workspace(other.b).positions.single().businessId)
   f.cap=f.cap.copy(access=f.cap.access.copy(capabilities=listOf("customer.payment")));r.verify(f.b,f)
   assertTrue(r.workspace(f.b).customers.isEmpty());assertTrue(r.workspace(f.b).positions.isEmpty());assertTrue(r.workspace(f.b).details.isEmpty())
   try{r.history(f.b,f.customer.id);fail()}catch(e:SalesFault){assertEquals("FORBIDDEN",e.code)}
   val a=r.dao.access(f.b)!!;for(time in listOf(a.fetchedAt-1,a.fetchedAt+a.expiresAt-a.serverTime))try{SalesAccessStore(db){time}.require(f.b);fail()}catch(_:SalesFault){}
   val c=f.payment(705);withContext(Dispatchers.IO){db.openHelper.writableDatabase.execSQL("CREATE TRIGGER test_queue_failure BEFORE INSERT ON sales_outbox BEGIN SELECT RAISE(ABORT,'test'); END")}
   try{r.queue(c,true);fail()}catch(_:android.database.sqlite.SQLiteConstraintException){};assertTrue(r.dao.operations(f.b).isEmpty())
   withContext(Dispatchers.IO){db.openHelper.writableDatabase.execSQL("DROP TRIGGER test_queue_failure")};r.queue(c,true)
   f.reject="INSUFFICIENT_OUTSTANDING";assertEquals(SalesSyncResult.Examination,SalesSync(db,f).flush());assertEquals("CONFLICT",r.dao.outbox(f.b).single().state)
   f.revoked=true;assertEquals(SalesSyncResult.AccessRequired,SalesSync(db,f).flush());try{r.workspace(f.b);fail()}catch(_:SalesFault){}
   f.revoked=false;f.cap=f.cap.copy(receivableState="DISABLED");r.verify(f.b,f);try{r.queue(f.payment(1),true);fail()}catch(e:SalesFault){assertEquals("CUSTOMER_RECEIVABLE_INACTIVE",e.code)}
   f.cap=f.cap.copy(access=f.cap.access.copy(role="FIELD_WORKER"));try{r.verify(f.b,f);fail()}catch(_:SalesFault){};assertEquals(1,r.dao.operations(f.b).size)
  }finally{db.close();context.deleteDatabase(name)}
 }
 @Test fun migrationSixToSevenPreservesInventoryFinanceAndInstallation()=runBlocking<Unit>{
  val name="sales-v6-${salesId()}.db";val f=SalesFixture();val schema=salesJson.parseToJsonElement(InstrumentationRegistry.getInstrumentation().context.assets.open("id.lame.app.core.local.AppDatabase/6.json").bufferedReader().readText()).jsonObject.getValue("database").jsonObject
  try{context.openOrCreateDatabase(name,Context.MODE_PRIVATE,null).use{old->
   schema.getValue("entities").jsonArray.forEach{v->val e=v.jsonObject;val table=e.getValue("tableName").jsonPrimitive.content;old.execSQL(e.getValue("createSql").jsonPrimitive.content.replace("\${TABLE_NAME}",table));e["indices"]?.jsonArray?.forEach{old.execSQL(it.jsonObject.getValue("createSql").jsonPrimitive.content.replace("\${TABLE_NAME}",table))}}
   old.execSQL("INSERT INTO installation VALUES(1,'retained-legacy-installation')")
   old.execSQL("INSERT INTO finance_access VALUES(?,?,?,'OWNER',?,9999999999999,1,1,'ACTIVE',0)",arrayOf(f.b,f.actor,f.device,"[\"finance.read\"]"))
   old.execSQL("INSERT INTO finance_operations VALUES(?,?,?,?,?,?,'PAYMENT',100,'immutable-finance',?)",arrayOf(f.b,"pending","source",f.customer.id,f.device,f.actor,"0".repeat(64)))
   old.execSQL("INSERT INTO finance_outbox VALUES(1,?,'pending','UNKNOWN','')",arrayOf(f.b))
   old.execSQL("INSERT INTO inventory_access VALUES(?,?,?,'OWNER',?,9999999999999,1,1,'ACTIVE',0)",arrayOf(f.b,f.actor,f.device,"[\"inventory.read\"]"))
   old.execSQL("INSERT INTO inventory_operations VALUES(?,?,?,?,?,'SHRINKAGE',?,?,123,123,'immutable-inventory',?)",arrayOf(f.b,"pending","source",f.device,f.actor,f.commodity,f.grade,"0".repeat(64)))
   old.execSQL("INSERT INTO inventory_outbox VALUES(1,?,'pending','UNKNOWN','')",arrayOf(f.b))
   old.execSQL("CREATE TABLE room_master_table(id INTEGER PRIMARY KEY,identity_hash TEXT)");old.execSQL("INSERT INTO room_master_table VALUES(42,?)",arrayOf(schema.getValue("identityHash").jsonPrimitive.content));old.version=6
  }
  val db=openFinanceDb(context,name);try{assertEquals("immutable-finance",db.financeDao().operation(f.b,"pending")!!.payload);assertEquals("UNKNOWN",db.financeDao().outbox(f.b).single().state)
   assertEquals("immutable-inventory",db.inventoryDao().operation(f.b,"pending")!!.payload);assertEquals("UNKNOWN",db.inventoryDao().outbox(f.b).single().state);assertTrue(db.salesDao().contexts().isEmpty())
   withContext(Dispatchers.IO){db.openHelper.readableDatabase.query("SELECT deviceId FROM installation").use{assertTrue(it.moveToFirst());assertEquals("retained-legacy-installation",it.getString(0))}}
  }finally{db.close()}
  }finally{context.deleteDatabase(name)}
 }
 @Test fun separateKeystoreAndReceiptMismatchRetainsIntent()=runBlocking<Unit>{
  val name="sales-key-${salesId()}.db";val db=openFinanceDb(context,name);val f=SalesFixture();val r=SalesRepository(db)
  try{id.lame.app.inventory.sync.InventoryCredentials(context).save(f.b,"synthetic-inventory");id.lame.app.finance.sync.FinanceCredentials(context).save(f.b,"synthetic-finance")
   try{SalesCredentials(context).authorization(f.b);fail()}catch(_:SalesFault){};SalesCredentials(context).save(f.b,"synthetic-sales");assertEquals("Bearer synthetic-sales",SalesCredentials(context).authorization(f.b));assertEquals("Bearer synthetic-inventory",id.lame.app.inventory.sync.InventoryCredentials(context).authorization(f.b))
   r.verify(f.b,f);val c=f.payment(705);r.queue(c,true);f.malformed=true;SalesSync(db,f).flush();assertNull(r.dao.receipt(f.b,"PAYMENT",c.operationId));assertEquals("CONFLICT",r.dao.outbox(f.b).single().state)
   assertEquals(c.wire(),r.dao.operation(f.b,"PAYMENT",c.operationId)!!.payload)
   try{r.queue(c.copy(operationId=salesId()),true);fail()}catch(_:android.database.sqlite.SQLiteConstraintException){}
  }finally{db.close();context.deleteDatabase(name);for(file in listOf("sales_credentials","finance_credentials","inventory_credentials"))context.getSharedPreferences(file,Context.MODE_PRIVATE).edit().remove("${f.b}.ciphertext").remove("${f.b}.iv").commit()}
 }
 @Test fun definitiveRejectionRequiresExplicitNewReviewButUnknownCannotBeReplaced()=runBlocking<Unit>{
  val name="sales-rejection-${salesId()}.db";val db=openFinanceDb(context,name);val f=SalesFixture();val r=SalesRepository(db)
  try{r.refresh(f.b,f)
   val draft=SalesDraft(salesId(),0,f.customer.id,listOf(SalesSegment(salesId(),f.commodity,f.grade,1003,1000)))
   r.queue(SalesCommand(f.b,f.device,salesId(),"Sale",draft=draft));SalesSync(db,f).flush();val detail=r.refreshDetail(f.b,draft.id,f)
   val review=SalesReviewCommand(draft.id,salesId(),1,detail.reviewCandidate!!.reviewHash)
   r.queue(SalesCommand(f.b,f.device,salesId(),"Review",review=review));SalesSync(db,f).flush()
   fun final(r:SalesReviewCommand)=SalesCommand(f.b,f.device,salesId(),"Explicit final",finalize=SalesFinalizeCommand(draft.id,r.reviewId,1,r.reviewHash,f.customer.id,draft.id))
   val rejected=final(review);r.queue(rejected);f.reject="INSUFFICIENT_STOCK";SalesSync(db,f).flush();assertEquals("CONFLICT",r.dao.outbox(f.b).last().state)
   try{r.queue(final(review));fail("rejected final needs an explicit new review")}catch(e:SalesFault){assertEquals("STALE_REVIEW",e.code)}
   f.reject=null;r.refreshDetail(f.b,draft.id,f);val fresh=review.copy(reviewId=salesId());r.queue(SalesCommand(f.b,f.device,salesId(),"Explicit re-review",review=fresh));SalesSync(db,f).flush()
   val retry=final(fresh);r.queue(retry);f.lose=true;assertEquals(SalesSyncResult.Retry,SalesSync(db,f).flush())
   try{r.queue(final(fresh));fail("unknown final replaced")}catch(e:SalesFault){assertEquals("OUTCOME_REQUIRES_RECONCILIATION",e.code)}
   SalesSync(db,f).flush();assertNotNull(r.dao.receipt(f.b,"FINALIZE",retry.operationId));assertEquals("CONFLICT",r.dao.outbox(f.b).single{it.operationId==rejected.operationId}.state)
   assertEquals(1,f.receipts.keys.count{it.first=="FINALIZE"})
  }finally{db.close();context.deleteDatabase(name)}
 }
}

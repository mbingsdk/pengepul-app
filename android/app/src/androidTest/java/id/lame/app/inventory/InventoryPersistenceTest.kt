package id.lame.app.inventory

import android.content.Context
import androidx.room.withTransaction
import androidx.test.core.app.ApplicationProvider
import androidx.test.platform.app.InstrumentationRegistry
import id.lame.app.core.local.AppDatabase
import id.lame.app.finance.openFinanceDb
import id.lame.app.finance.financeDate
import id.lame.app.finance.financeHttpError
import id.lame.app.inventory.data.*
import id.lame.app.inventory.sync.*
import id.lame.app.weighing.domain.newId
import kotlinx.coroutines.*
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Test
import java.io.IOException

internal class InventoryFixture:InventoryTransport {
 val b=newId();val actor=newId();val device=newId();val commodity=newId();val source=newId();val output=newId()
 var cap=InventoryCapabilities(InventoryGrant(b,actor,device,"OWNER",inventoryScopes.toList(),financeDate(System.currentTimeMillis()+3600000)),"ACTIVE","inventory-read-pilot-v1")
 var revoked=false;var lose=false;var conflict=false;var foreign=false;var interrupted=false;var malformed=false
 val receipts=mutableMapOf<String,InventoryReceipt>();val sends=mutableListOf<String>();val amounts=mutableMapOf(source to 10000L)
 val movements=mutableListOf(InventoryMovement(commodity,source,10000,newId(),"OPENING",actorId=actor,reason="test opening",postedAt=financeDate(System.currentTimeMillis())))
 override suspend fun capabilities(business:String):VerifiedInventoryAccess{if(revoked)financeHttpError(403,"FORBIDDEN");return VerifiedInventoryAccess(cap,System.currentTimeMillis())}
 override suspend fun catalog(business:String)=listOf(InventoryCatalog(b,commodity,"COMMODITY",null,"Wortel",true),InventoryCatalog(b,source,"GRADE",commodity,"Campur",true),InventoryCatalog(b,output,"GRADE",commodity,"Pilihan",true))
 override suspend fun stocks(business:String)=InventoryStocks(if(foreign)newId()else b,financeDate(System.currentTimeMillis()),synchronized(this){amounts.map{InventoryStock(commodity,it.key,it.value)}})
 override suspend fun history(business:String,after:String?):InventoryHistoryPage{if(interrupted)throw IOException("page interrupted");return InventoryHistoryPage(b,financeDate(System.currentTimeMillis()),synchronized(this){movements.toList()},"")}
 override suspend fun receipt(business:String,id:String):InventoryReceipt=synchronized(this){receipts[id] ?: financeHttpError(404,"NOT_FOUND")}
 override suspend fun send(business:String,body:String):InventoryReceipt=synchronized(this){
  if(conflict)financeHttpError(409,"INSUFFICIENT_STOCK");val op=inventoryJson.decodeFromString<InventoryOperation>(body);op.validate();sends.add(body)
  val r=receipts.getOrPut(op.operationId){
   if(op.inputGrams>(amounts[op.sourceGradeId] ?: 0))financeHttpError(409,"INSUFFICIENT_STOCK")
   amounts[op.sourceGradeId]=amounts.getValue(op.sourceGradeId)-op.inputGrams
   for(o in op.outputs)amounts[o.gradeId]=(amounts[o.gradeId] ?: 0)+o.quantityGrams
   InventoryReceipt(op,actor,financeDate(System.currentTimeMillis()))
  };if(lose){lose=false;throw IOException("response lost")};if(malformed)r.copy(actorId=newId())else r
 }
}
internal suspend fun prepareInventory(repo:InventoryRepository,f:InventoryFixture,kind:String="SORT"):InventoryDraft {
 val d=repo.beginDraft(f.b,kind);repo.editDraft(d.copy(commodityId=f.commodity,sourceGradeId=f.source,inputKg="10",lossKg="1",outputs=if(kind=="SORT")inventoryJson.encodeToString(listOf(InventoryDraftOutput(f.output,"9")))else "[]",reason="Diperiksa"));repo.reviewDraft(f.b,d.operationId)
 return repo.dao.draft(f.b)!!
}
class InventoryPersistenceTest {
 private val context get()=ApplicationProvider.getApplicationContext<Context>()
 @Test fun draftRestartDoubleConfirmResponseRecoveryAndConcurrentWorkers()=runBlocking<Unit>{
  val name="inventory-${newId()}.db";var db=openFinanceDb(context,name);val f=InventoryFixture()
  try{
   var repo=InventoryRepository(db);repo.refresh(f.b,f);val d=prepareInventory(repo,f)
   db.close();db=openFinanceDb(context,name);repo=InventoryRepository(db);assertEquals(d,repo.dao.draft(f.b))
   val saved=repo.confirmDraft(d);assertEquals(saved,repo.confirmDraft(d));assertEquals(1,repo.dao.operations(f.b).size)
   assertEquals(10000L,repo.workspace(f.b).stocks.single().grams)
   f.lose=true;assertEquals(InventorySyncResult.Retry,InventorySync(db,f).flush());assertEquals("UNKNOWN",repo.dao.outbox(f.b).single().state)
   db.close();db=openFinanceDb(context,name);repo=InventoryRepository(db)
   coroutineScope{awaitAll(async{InventorySync(db,f).flush()},async{InventorySync(db,f).flush()})}
   assertEquals(1,f.receipts.size);assertEquals("ACKNOWLEDGED",repo.dao.outbox(f.b).single().state);assertEquals(saved.payload,repo.dao.operation(f.b,saved.operationId)!!.payload)
   assertEquals(10000L,repo.workspace(f.b).stocks.single().grams)
   withContext(Dispatchers.IO){for(table in listOf("inventory_operations","inventory_receipts","inventory_history"))try{db.openHelper.writableDatabase.execSQL("DELETE FROM $table");fail(table)}catch(_:android.database.sqlite.SQLiteConstraintException){}
    try{db.openHelper.writableDatabase.execSQL("UPDATE inventory_stocks SET grams=1.25");fail()}catch(_:android.database.sqlite.SQLiteConstraintException){}}
  }finally{db.close();context.deleteDatabase(name)}
 }
 @Test fun accessIsolationInactiveConflictAndInterruptedRefresh()=runBlocking<Unit>{
  val name="inventory-access-${newId()}.db";val db=openFinanceDb(context,name);val f=InventoryFixture();val repo=InventoryRepository(db)
  try{
   repo.refresh(f.b,f);val first=repo.workspace(f.b).snapshot
   f.foreign=true;try{repo.refresh(f.b,f);fail()}catch(e:InventoryFault){assertEquals("INVALID_SNAPSHOT",e.code)};f.foreign=false
   f.interrupted=true;try{repo.refresh(f.b,f);fail()}catch(_:IOException){};f.interrupted=false;assertEquals(first,repo.workspace(f.b).snapshot)
   f.cap=f.cap.copy(access=f.cap.access.copy(role="FIELD_WORKER"));try{repo.verify(f.b,f);fail()}catch(_:InventoryFault){}
   f.cap=f.cap.copy(access=f.cap.access.copy(role="ADMIN",capabilities=listOf("inventory.shrinkage")));repo.verify(f.b,f)
   assertTrue(repo.workspace(f.b).stocks.isEmpty());assertTrue(repo.workspace(f.b).history.isEmpty())
   val d=prepareInventory(repo,f,"SHRINKAGE");repo.confirmDraft(d);f.conflict=true
   assertEquals(InventorySyncResult.Examination,InventorySync(db,f).flush());assertEquals("INSUFFICIENT_STOCK",repo.dao.issues(f.b).single().code)
   f.revoked=true;assertEquals(InventorySyncResult.AccessRequired,InventorySync(db,f).flush());try{repo.workspace(f.b);fail()}catch(_:InventoryFault){}
   f.revoked=false;f.cap=f.cap.copy(cutoverState="DISABLED");repo.verify(f.b,f)
   try{repo.beginDraft(f.b,"SHRINKAGE");fail()}catch(e:InventoryFault){assertEquals("INVENTORY_INACTIVE",e.code)}
   assertEquals(1,repo.dao.operations(f.b).size)
  }finally{db.close();context.deleteDatabase(name)}
 }
 @Test fun atomicQueueRollbackAndMismatchedReceipt()=runBlocking<Unit>{
  val name="inventory-atomic-${newId()}.db";val db=openFinanceDb(context,name);val f=InventoryFixture();val repo=InventoryRepository(db)
  try{repo.refresh(f.b,f);val d=prepareInventory(repo,f)
   withContext(Dispatchers.IO){db.openHelper.writableDatabase.execSQL("CREATE TRIGGER fail_inventory_queue BEFORE INSERT ON inventory_outbox BEGIN SELECT RAISE(ABORT,'test failure'); END")}
   try{repo.confirmDraft(d);fail()}catch(_:android.database.sqlite.SQLiteConstraintException){}
   assertTrue(repo.dao.operations(f.b).isEmpty());assertEquals("REVIEW",repo.dao.draft(f.b)!!.stage)
   withContext(Dispatchers.IO){db.openHelper.writableDatabase.execSQL("DROP TRIGGER fail_inventory_queue")}
   repo.confirmDraft(d);f.malformed=true;assertEquals(InventorySyncResult.Examination,InventorySync(db,f).flush());assertNull(repo.dao.receipt(f.b,d.operationId))
  }finally{db.close();context.deleteDatabase(name)}
 }
 @Test fun migrationFiveToSixRetainsPendingFinanceAndIdentity()=runBlocking<Unit>{
  val name="inventory-v5-${newId()}.db";val f=InventoryFixture()
  val schema=inventoryJson.parseToJsonElement(InstrumentationRegistry.getInstrumentation().context.assets.open("id.lame.app.core.local.AppDatabase/5.json").bufferedReader().readText()).jsonObject.getValue("database").jsonObject
  try{
   context.openOrCreateDatabase(name,Context.MODE_PRIVATE,null).use{old->
    schema.getValue("entities").jsonArray.forEach{v->val e=v.jsonObject;val table=e.getValue("tableName").jsonPrimitive.content;old.execSQL(e.getValue("createSql").jsonPrimitive.content.replace("\${TABLE_NAME}",table));e["indices"]?.jsonArray?.forEach{old.execSQL(it.jsonObject.getValue("createSql").jsonPrimitive.content.replace("\${TABLE_NAME}",table))}}
    old.execSQL("INSERT INTO installation VALUES(1,'retained-installation')")
    old.execSQL("INSERT INTO finance_access VALUES(?,?,?,'OWNER',?,9999999999999,1,1,'ACTIVE',0)",arrayOf(f.b,f.actor,f.device,"[\"finance.read\"]"))
    old.execSQL("INSERT INTO finance_operations VALUES(?,?,?,?,?,?,'PAYMENT',100,'immutable-intent',?)",arrayOf(f.b,"pending","source",f.source,f.device,f.actor,"0".repeat(64)))
    old.execSQL("INSERT INTO finance_outbox VALUES(1,?,'pending','UNKNOWN','')",arrayOf(f.b))
    old.execSQL("CREATE TABLE room_master_table(id INTEGER PRIMARY KEY,identity_hash TEXT)");old.execSQL("INSERT INTO room_master_table VALUES(42,?)",arrayOf(schema.getValue("identityHash").jsonPrimitive.content));old.version=5
   }
   val db=openFinanceDb(context,name);try{assertEquals("immutable-intent",db.financeDao().operation(f.b,"pending")!!.payload);assertEquals("UNKNOWN",db.financeDao().outbox(f.b).single().state);assertTrue(db.inventoryDao().contexts().isEmpty())
    withContext(Dispatchers.IO){db.openHelper.readableDatabase.query("SELECT deviceId FROM installation").use{assertTrue(it.moveToFirst());assertEquals("retained-installation",it.getString(0))}}
   }finally{db.close()}
  }finally{context.deleteDatabase(name)}
 }
 @Test fun fullPaginationImmutableHistoryAndIndependentTenants()=runBlocking<Unit>{
  val name="inventory-pages-${newId()}.db";val db=openFinanceDb(context,name);val repo=InventoryRepository(db);val f=InventoryFixture();val other=InventoryFixture()
  val starts=mutableListOf<String?>();var changed=false;var retry=false
  val pages=object:InventoryTransport by f {
   override suspend fun stocks(business:String):InventoryStocks {if(retry)financeHttpError(409,"RETRY_REQUIRED");return f.stocks(business)}
   override suspend fun history(business:String,after:String?):InventoryHistoryPage {
    starts.add(after)
    val m=f.movements.single()
    return InventoryHistoryPage(f.b,financeDate(System.currentTimeMillis()),if(after==null)listOf(if(changed)m.copy(reason="tampered")else m)else listOf(m.copy(gradeId=f.output,quantityGrams=-1,kind="SORT")),if(after==null)"opaque-next"else "")
   }
  }
  try{
   repo.refresh(f.b,pages);repo.refresh(other.b,other);assertEquals(2,repo.workspace(f.b).history.size);assertEquals(1,repo.workspace(other.b).history.size)
   val snapshot=repo.workspace(f.b).snapshot;changed=true
   try{repo.refresh(f.b,pages);fail()}catch(e:InventoryFault){assertEquals("HISTORY_CHANGED",e.code)}
   assertEquals(snapshot,repo.workspace(f.b).snapshot);assertEquals(listOf(null,"opaque-next",null,"opaque-next"),starts)
   assertEquals(-1L,repo.workspace(f.b).history.single{it.gradeId==f.output}.quantityGrams)
   assertTrue(repo.workspace(other.b).stocks.none{it.businessId==f.b})
   retry=true;try{repo.refresh(f.b,pages);fail()}catch(_:retrofit2.HttpException){}
   assertEquals("ACTIVE",repo.dao.access(f.b)!!.cutover)
   assertEquals(snapshot,repo.workspace(f.b).snapshot)
  }finally{db.close();context.deleteDatabase(name)}
 }
 @Test fun credentialsScopesAndClockFailClosed()=runBlocking<Unit>{
  val name="inventory-credentials-${newId()}.db";val db=openFinanceDb(context,name);val f=InventoryFixture();val repo=InventoryRepository(db)
  try{
   id.lame.app.purchase.sync.PurchaseCredentials(context).save(f.b,"synthetic-purchase")
   id.lame.app.finance.sync.FinanceCredentials(context).save(f.b,"synthetic-finance")
   try{InventoryCredentials(context).authorization(f.b);fail()}catch(_:InventoryFault){}
   InventoryCredentials(context).save(f.b,"synthetic-inventory")
   assertEquals("Bearer synthetic-inventory",InventoryCredentials(context).authorization(f.b))
   assertEquals("Bearer synthetic-finance",id.lame.app.finance.sync.FinanceCredentials(context).authorization(f.b))
   assertEquals("Bearer synthetic-purchase",id.lame.app.purchase.sync.PurchaseCredentials(context).authorization(f.b))
   try{InventoryCredentials(context).authorization(newId());fail()}catch(_:InventoryFault){}
   f.cap=f.cap.copy(access=f.cap.access.copy(capabilities=listOf("purchase.create")))
   try{repo.verify(f.b,f);fail()}catch(_:InventoryFault){}
   assertNull(repo.dao.access(f.b))
   f.cap=f.cap.copy(access=f.cap.access.copy(capabilities=listOf("inventory.read")))
   repo.verify(f.b,f)
   try{repo.beginDraft(f.b,"SORT");fail()}catch(e:InventoryFault){assertEquals("FORBIDDEN",e.code)}
   val a=repo.dao.access(f.b)!!
   for(time in listOf(a.fetchedAt-1,a.fetchedAt+a.expiresAt-a.serverTime)) {
    try{InventoryAccessStore(db){time}.require(f.b);fail()}catch(e:InventoryFault){assertEquals("ACCESS_REQUIRED",e.code)}
   }
  }finally{
   for(file in listOf("inventory_credentials","finance_credentials","purchase_credentials"))context.getSharedPreferences(file,Context.MODE_PRIVATE).edit().remove("${f.b}.ciphertext").remove("${f.b}.iv").commit()
   db.close();context.deleteDatabase(name)
  }
 }
}

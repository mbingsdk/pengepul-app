package id.lame.app.sales.data
import androidx.room.*
@Dao interface SalesDao {
 @Query("SELECT * FROM sales_access") suspend fun contexts():List<SalesAccess>
 @Query("SELECT * FROM sales_access WHERE businessId=:b") suspend fun access(b:String):SalesAccess?
 @Upsert suspend fun saveAccess(a:SalesAccess)
 @Query("UPDATE sales_access SET blocked=1 WHERE businessId=:b") suspend fun block(b:String)
 @Query("UPDATE sales_access SET inventoryState='DISABLED' WHERE businessId=:b") suspend fun inventoryInactive(b:String)
 @Query("UPDATE sales_access SET receivableState='DISABLED' WHERE businessId=:b") suspend fun receivableInactive(b:String)
 @Query("SELECT * FROM sales_cache WHERE businessId=:b AND kind=:kind ORDER BY id") suspend fun caches(b:String,kind:String):List<SalesCache>
 @Query("SELECT * FROM sales_cache WHERE businessId=:b AND kind=:kind AND id=:id") suspend fun cache(b:String,kind:String,id:String):SalesCache?
 @Upsert suspend fun saveCache(c:SalesCache)
 @Query("SELECT * FROM sales_snapshots WHERE businessId=:b AND kind=:kind AND id=:id") suspend fun snapshot(b:String,kind:String,id:String):SalesSnapshot?
 @Insert suspend fun insertSnapshot(s:SalesSnapshot)
 @Query("SELECT * FROM sales_positions WHERE businessId=:b ORDER BY customerId") suspend fun positions(b:String):List<SalesPosition>
 @Query("SELECT * FROM sales_positions WHERE businessId=:b AND customerId=:id") suspend fun position(b:String,id:String):SalesPosition?
 @Upsert suspend fun savePosition(p:SalesPosition)
 @Query("SELECT * FROM sales_history WHERE businessId=:b AND customerId=:id") suspend fun history(b:String,id:String):List<SalesHistoryRow>
 @Query("SELECT * FROM sales_history WHERE businessId=:b AND kind=:kind AND sourceId=:id") suspend fun effect(b:String,kind:String,id:String):SalesHistoryRow?
 @Insert suspend fun insertHistory(h:SalesHistoryRow)
 @Query("SELECT * FROM sales_operations WHERE businessId=:b AND kind=:kind AND operationId=:id") suspend fun operation(b:String,kind:String,id:String):SalesIntent?
 @Query("SELECT * FROM sales_operations WHERE businessId=:b") suspend fun operations(b:String):List<SalesIntent>
 @Insert suspend fun insertIntent(i:SalesIntent)
 @Insert suspend fun enqueue(q:SalesOutbox)
 @Query("SELECT * FROM sales_outbox WHERE businessId=:b ORDER BY queueId") suspend fun outbox(b:String):List<SalesOutbox>
 @Query("UPDATE sales_outbox SET state=:state,errorCode=:code WHERE businessId=:b AND kind=:kind AND operationId=:id AND state<>'ACKNOWLEDGED'") suspend fun mark(b:String,kind:String,id:String,state:String,code:String="")
 @Query("SELECT * FROM sales_receipts WHERE businessId=:b AND kind=:kind AND operationId=:id") suspend fun receipt(b:String,kind:String,id:String):SalesReceiptRow?
 @Insert suspend fun insertReceipt(r:SalesReceiptRow)
 @Insert(onConflict=OnConflictStrategy.IGNORE) suspend fun issue(i:SalesIssue)
 @Query("SELECT * FROM sales_forms WHERE businessId=:b") suspend fun form(b:String):SalesForm?
 @Upsert suspend fun saveForm(f:SalesForm)
 @Query("DELETE FROM sales_forms WHERE businessId=:b AND operationId=:id") suspend fun removeForm(b:String,id:String)
}

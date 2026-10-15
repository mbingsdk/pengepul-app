package id.lame.app.inventory.data
import androidx.room.*

@Dao interface InventoryDao {
 @Query("SELECT * FROM inventory_access WHERE businessId=:b") suspend fun access(b:String):InventoryAccess?
 @Query("SELECT * FROM inventory_access") suspend fun contexts():List<InventoryAccess>
 @Upsert suspend fun saveAccess(row:InventoryAccess)
 @Query("UPDATE inventory_access SET blocked=1 WHERE businessId=:b") suspend fun block(b:String)
 @Query("UPDATE inventory_access SET cutover='DISABLED' WHERE businessId=:b") suspend fun inactive(b:String)
 @Query("SELECT * FROM inventory_catalog WHERE businessId=:b ORDER BY name,id") suspend fun catalog(b:String):List<InventoryCatalog>
 @Upsert suspend fun saveCatalog(row:InventoryCatalog)
 @Query("SELECT * FROM inventory_snapshot WHERE businessId=:b") suspend fun snapshot(b:String):InventorySnapshot?
 @Upsert suspend fun saveSnapshot(row:InventorySnapshot)
 @Query("SELECT * FROM inventory_stocks WHERE businessId=:b ORDER BY commodityId,gradeId") suspend fun stocks(b:String):List<InventoryStockRow>
 @Query("DELETE FROM inventory_stocks WHERE businessId=:b") suspend fun clearStocks(b:String)
 @Insert suspend fun insertStock(row:InventoryStockRow)
 @Query("SELECT * FROM inventory_history WHERE businessId=:b") suspend fun history(b:String):List<InventoryHistoryRow>
 @Query("SELECT * FROM inventory_history WHERE businessId=:b AND sourceId=:s AND commodityId=:c AND gradeId=:g") suspend fun historyRow(b:String,s:String,c:String,g:String):InventoryHistoryRow?
 @Insert suspend fun insertHistory(row:InventoryHistoryRow)
 @Query("SELECT * FROM inventory_operations WHERE businessId=:b AND operationId=:id") suspend fun operation(b:String,id:String):InventoryIntent?
 @Query("SELECT * FROM inventory_operations WHERE businessId=:b") suspend fun operations(b:String):List<InventoryIntent>
 @Insert suspend fun insertIntent(row:InventoryIntent)
 @Insert suspend fun enqueue(row:InventoryOutbox)
 @Query("SELECT * FROM inventory_outbox WHERE businessId=:b ORDER BY queueId") suspend fun outbox(b:String):List<InventoryOutbox>
 @Query("UPDATE inventory_outbox SET state=:state,errorCode=:code WHERE businessId=:b AND operationId=:id AND state<>'ACKNOWLEDGED'") suspend fun mark(b:String,id:String,state:String,code:String="")
 @Query("SELECT * FROM inventory_receipts WHERE businessId=:b AND operationId=:id") suspend fun receipt(b:String,id:String):InventoryReceiptRow?
 @Insert suspend fun insertReceipt(row:InventoryReceiptRow)
 @Insert(onConflict=OnConflictStrategy.IGNORE) suspend fun issue(row:InventoryIssue)
 @Query("SELECT * FROM inventory_issues WHERE businessId=:b ORDER BY recordedAt") suspend fun issues(b:String):List<InventoryIssue>
 @Query("SELECT * FROM inventory_drafts WHERE businessId=:b") suspend fun draft(b:String):InventoryDraft?
 @Upsert suspend fun saveDraft(row:InventoryDraft)
 @Query("DELETE FROM inventory_drafts WHERE businessId=:b AND operationId=:id") suspend fun removeDraft(b:String,id:String)
}

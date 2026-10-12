package id.lame.app.purchase.data

import androidx.room.*
import kotlinx.coroutines.flow.Flow

@Dao
interface PurchaseDao {
    @Query("SELECT * FROM purchase_access") fun observeAccess(): Flow<List<PurchaseAccess>>
    @Query("SELECT s.* FROM purchase_sources s JOIN purchase_source_heads h ON h.businessId=s.businessId AND h.sourceId=s.id WHERE s.businessId=:business AND s.sealed=1 ORDER BY s.sessionId") suspend fun availableSources(business: String): List<SourceRow>
    @Query("SELECT * FROM purchase_headers WHERE businessId=:business ORDER BY id") suspend fun purchases(business: String): List<PurchaseRow>
    @Query("SELECT * FROM purchase_access") suspend fun contexts(): List<PurchaseAccess>
    @Query("SELECT * FROM purchase_access WHERE businessId=:business") suspend fun access(business: String): PurchaseAccess?
    @Upsert suspend fun saveAccess(value: PurchaseAccess)
    @Query("UPDATE purchase_access SET blocked=1 WHERE businessId=:business") suspend fun blockAccess(business: String)
    @Insert suspend fun insertSource(value: SourceRow)
    @Insert suspend fun insertEntries(values: List<SourceEntryRow>)
    @Query("UPDATE purchase_sources SET sealed=1 WHERE businessId=:business AND id=:id") suspend fun sealSource(business: String, id: String)
    @Query("SELECT * FROM purchase_sources WHERE businessId=:business AND id=:id AND sealed=1") suspend fun source(business: String, id: String): SourceRow?
    @Query("SELECT * FROM purchase_sources WHERE businessId=:business AND sessionId=:session AND revision=:revision AND sealed=1") suspend fun sourceRevision(business: String, session: String, revision: Long): SourceRow?
    @Query("SELECT * FROM purchase_source_entries WHERE businessId=:business AND sourceId=:source ORDER BY sequence") suspend fun sourceEntries(business: String, source: String): List<SourceEntryRow>
    @Query("SELECT * FROM purchase_source_heads WHERE businessId=:business AND sessionId=:session") suspend fun sourceHead(business: String, session: String): SourceHead?
    @Upsert suspend fun saveSourceHead(value: SourceHead)
    @Query("SELECT p.*, (h.sourceId IS NULL OR h.sourceId!=p.sourceId) AS sourceChanged FROM purchase_headers p LEFT JOIN purchase_source_heads h ON h.businessId=p.businessId AND h.sessionId=p.sessionId JOIN purchase_access a ON a.businessId=p.businessId WHERE p.businessId=:business ORDER BY p.id") fun summaries(business: String): Flow<List<PurchaseSummary>>
    @Query("SELECT * FROM purchase_headers WHERE businessId=:business AND id=:id") suspend fun purchase(business: String, id: String): PurchaseRow?
    @Query("SELECT * FROM purchase_headers WHERE businessId=:business AND sessionId=:session") suspend fun forSession(business: String, session: String): PurchaseRow?
    @Insert suspend fun insertPurchase(value: PurchaseRow)
    @Update suspend fun updatePurchase(value: PurchaseRow)
    @Insert suspend fun insertSegment(value: SegmentRow)
    @Query("SELECT * FROM purchase_segments WHERE businessId=:business AND id=:id") suspend fun segment(business: String, id: String): SegmentRow?
    @Insert suspend fun insertPrice(value: PriceRow)
    @Query("SELECT * FROM purchase_prices WHERE businessId=:business AND id=:id") suspend fun price(business: String, id: String): PriceRow?
    @Query("SELECT * FROM purchase_prices WHERE businessId=:business AND segmentId=:segment ORDER BY id") suspend fun priceHistory(business: String, segment: String): List<PriceRow>
    @Upsert suspend fun saveSelection(value: SelectionRow)
    @Query("SELECT * FROM purchase_selections WHERE businessId=:business AND contextId=:context ORDER BY segmentId") suspend fun selections(business: String, context: String): List<SelectionRow>
    @Upsert suspend fun saveAssignment(value: AssignmentRow)
    @Query("SELECT * FROM purchase_assignments WHERE businessId=:business AND contextId=:context ORDER BY entryId") suspend fun assignments(business: String, context: String): List<AssignmentRow>
    @Query("DELETE FROM purchase_assignments WHERE businessId=:business AND contextId=:context") suspend fun clearAssignments(business: String, context: String)
    @Insert suspend fun insertVersion(value: VersionRow)
    @Query("SELECT * FROM purchase_versions WHERE businessId=:business AND id=:id") suspend fun version(business: String, id: String): VersionRow?
    @Query("SELECT * FROM purchase_versions WHERE businessId=:business AND purchaseId=:purchase ORDER BY revision") suspend fun history(business: String, purchase: String): List<VersionRow>
    @Insert suspend fun insertAdjustment(value: AdjustmentRow)
    @Update suspend fun updateAdjustment(value: AdjustmentRow)
    @Query("SELECT * FROM purchase_adjustments WHERE businessId=:business AND id=:id") suspend fun adjustment(business: String, id: String): AdjustmentRow?
    @Query("SELECT * FROM purchase_adjustments WHERE businessId=:business AND purchaseId=:purchase AND state IN ('DRAFT','REVIEW')") suspend fun pendingAdjustment(business: String, purchase: String): AdjustmentRow?
    @Insert suspend fun insertOperation(value: PurchaseOutbox)
    @Query("SELECT * FROM purchase_outbox WHERE businessId=:business AND operationId=:operation") suspend fun operation(business: String, operation: String): PurchaseOutbox?
    @Query("SELECT * FROM purchase_outbox WHERE businessId=:business ORDER BY queueId") suspend fun outbox(business: String): List<PurchaseOutbox>
    @Query("UPDATE purchase_outbox SET state=:state,errorCode=:code WHERE businessId=:business AND operationId=:operation AND state!='ACKNOWLEDGED'") suspend fun mark(business: String, operation: String, state: String, code: String = "")
    @Insert(onConflict = OnConflictStrategy.IGNORE) suspend fun insertReceipt(value: ReceiptRow)
    @Query("SELECT * FROM purchase_receipts WHERE businessId=:business AND operationId=:operation") suspend fun receipt(business: String, operation: String): ReceiptRow?
    @Insert(onConflict = OnConflictStrategy.IGNORE) suspend fun insertConflict(value: ConflictRow)
    @Query("SELECT * FROM purchase_conflicts WHERE businessId=:business AND purchaseId=:purchase") suspend fun conflicts(business: String, purchase: String): List<ConflictRow>
}

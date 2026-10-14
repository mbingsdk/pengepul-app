package id.lame.app.finance.data

import androidx.room.*

@Dao interface FinanceDao {
    @Query("SELECT * FROM finance_suppliers WHERE businessId=:b ORDER BY name,id") suspend fun suppliers(b: String): List<FinanceSupplier>
    @Upsert suspend fun saveSupplier(row: FinanceSupplier)
    @Query("SELECT * FROM finance_drafts WHERE businessId=:b") suspend fun draft(b: String): FinanceDraft?
    @Upsert suspend fun saveDraft(row: FinanceDraft)
    @Query("DELETE FROM finance_drafts WHERE businessId=:b AND operationId=:id") suspend fun removeDraft(b: String, id: String)
    @Query("SELECT * FROM finance_positions WHERE businessId=:b") suspend fun positions(b: String): List<FinancePositionCache>
    @Query("SELECT * FROM finance_access WHERE businessId=:b") suspend fun access(b: String): FinanceAccess?
    @Query("SELECT * FROM finance_access") suspend fun contexts(): List<FinanceAccess>
    @Upsert suspend fun saveAccess(row: FinanceAccess)
    @Query("UPDATE finance_access SET blocked=1 WHERE businessId=:b") suspend fun block(b: String)
    @Query("SELECT * FROM finance_positions WHERE businessId=:b AND supplierId=:s") suspend fun position(b: String, s: String): FinancePositionCache?
    @Upsert suspend fun savePosition(row: FinancePositionCache)
    @Query("UPDATE finance_positions SET stale=1 WHERE businessId=:b AND supplierId=:s") suspend fun stale(b: String, s: String)
    @Query("SELECT * FROM finance_history WHERE businessId=:b AND supplierId=:s ORDER BY kind,sourceId") suspend fun history(b: String, s: String): List<FinanceHistoryRow>
    @Query("SELECT * FROM finance_history WHERE businessId=:b AND kind=:k AND sourceId=:id") suspend fun historySource(b: String, k: String, id: String): FinanceHistoryRow?
    @Insert suspend fun insertHistory(row: FinanceHistoryRow)
    @Upsert suspend fun saveAdvance(row: FinanceAdvanceCache)
    @Query("SELECT * FROM finance_advances WHERE businessId=:b AND kind=:k AND sourceId=:id") suspend fun advance(b: String, k: String, id: String): FinanceAdvanceCache?
    @Query("SELECT * FROM finance_operations WHERE businessId=:b AND operationId=:id") suspend fun operation(b: String, id: String): FinanceIntent?
    @Query("SELECT * FROM finance_operations WHERE businessId=:b ORDER BY operationId") suspend fun operations(b: String): List<FinanceIntent>
    @Insert suspend fun insertIntent(row: FinanceIntent)
    @Insert suspend fun enqueue(row: FinanceOutbox)
    @Query("SELECT * FROM finance_outbox WHERE businessId=:b ORDER BY queueId") suspend fun outbox(b: String): List<FinanceOutbox>
    @Query("UPDATE finance_outbox SET state=:state,errorCode=:code WHERE businessId=:b AND operationId=:id AND state<>'ACKNOWLEDGED'") suspend fun mark(b: String, id: String, state: String, code: String = "")
    @Query("SELECT * FROM finance_receipts WHERE businessId=:b AND operationId=:id") suspend fun receipt(b: String, id: String): FinanceReceiptRow?
    @Insert suspend fun insertReceipt(row: FinanceReceiptRow)
    @Insert(onConflict = OnConflictStrategy.IGNORE) suspend fun issue(row: FinanceIssue)
    @Query("SELECT * FROM finance_issues WHERE businessId=:b ORDER BY recordedAt") suspend fun issues(b: String): List<FinanceIssue>
}

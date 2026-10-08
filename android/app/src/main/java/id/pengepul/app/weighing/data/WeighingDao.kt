package id.pengepul.app.weighing.data

import androidx.room.*
import kotlinx.coroutines.flow.Flow

@Dao
interface WeighingDao {
    @Query("SELECT * FROM weighing_workspace LIMIT 1") fun workspaceFlow(): Flow<Workspace?>
    @Query("SELECT * FROM weighing_workspace LIMIT 1") suspend fun workspace(): Workspace?
    @Insert suspend fun insertWorkspace(value: Workspace)
    @Query("SELECT * FROM weighing_catalog WHERE businessId=:business ORDER BY sortOrder,name") fun catalogFlow(business: String): Flow<List<CatalogItem>>
    @Query("SELECT * FROM weighing_catalog WHERE businessId=:business ORDER BY sortOrder,name") suspend fun catalog(business: String): List<CatalogItem>
    @Query("SELECT * FROM weighing_catalog WHERE businessId=:business AND id=:id") suspend fun catalogItem(business: String, id: String): CatalogItem?
    @Upsert suspend fun saveCatalog(value: CatalogItem)
    @Query("SELECT * FROM weighing_sessions WHERE businessId=:business ORDER BY startedAt DESC") fun sessionsFlow(business: String): Flow<List<WeighingSession>>
    @Query("SELECT * FROM weighing_sessions WHERE businessId=:business AND id=:id") suspend fun session(business: String, id: String): WeighingSession?
    @Insert suspend fun insertSession(value: WeighingSession)
    @Update suspend fun updateSession(value: WeighingSession)
    @Query("SELECT * FROM weighing_entries WHERE businessId=:business ORDER BY sequenceNumber") fun entriesFlow(business: String): Flow<List<WeighingEntry>>
    @Query("SELECT * FROM weighing_entries WHERE businessId=:business AND sessionId=:session ORDER BY sequenceNumber") suspend fun entries(business: String, session: String): List<WeighingEntry>
    @Insert suspend fun insertEntry(value: WeighingEntry)
    @Query("SELECT * FROM weighing_corrections WHERE businessId=:business ORDER BY revision") fun correctionsFlow(business: String): Flow<List<WeighingCorrection>>
    @Query("SELECT * FROM weighing_corrections WHERE businessId=:business AND sessionId=:session ORDER BY revision") suspend fun corrections(business: String, session: String): List<WeighingCorrection>
    @Insert suspend fun insertCorrection(value: WeighingCorrection)
    @Query("SELECT * FROM weighing_outbox WHERE businessId=:business ORDER BY queueId") fun outboxFlow(business: String): Flow<List<OutboxOperation>>
    @Query("SELECT * FROM weighing_outbox WHERE businessId=:business ORDER BY queueId") suspend fun outbox(business: String): List<OutboxOperation>
    @Query("SELECT * FROM weighing_outbox WHERE businessId=:business AND operationId=:operation") suspend fun operation(business: String, operation: String): OutboxOperation?
    @Insert suspend fun insertOperation(value: OutboxOperation)
    @Query("UPDATE weighing_outbox SET state=:state,errorCode=:error WHERE businessId=:business AND operationId=:operation")
    suspend fun markOperation(business: String, operation: String, state: String, error: String = "")
}

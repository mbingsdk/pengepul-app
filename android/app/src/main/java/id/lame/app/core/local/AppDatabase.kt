package id.lame.app.core.local

import id.lame.app.owner.*
import androidx.room.Dao
import androidx.room.Database
import androidx.room.Entity
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.PrimaryKey
import androidx.room.Query
import androidx.room.RoomDatabase
import kotlinx.coroutines.flow.Flow
import id.lame.app.weighing.data.*
import id.lame.app.purchase.data.*
import id.lame.app.finance.data.*
import id.lame.app.inventory.data.*
import id.lame.app.sales.data.*

// Device-local metadata, independent of the provisioned business scope.
@Entity(tableName = "installation")
data class Installation(
    @PrimaryKey val singletonId: Int = 1,
    val deviceId: String,
)

@Dao
interface InstallationDao {
    @Query("SELECT * FROM installation WHERE singletonId = 1")
    fun observe(): Flow<Installation?>

    @Insert(onConflict = OnConflictStrategy.IGNORE)
    suspend fun initialize(installation: Installation)
}

@Database(entities = [Installation::class, Workspace::class, CatalogItem::class, WeighingSession::class, WeighingEntry::class, WeighingCorrection::class, OutboxOperation::class,
    PurchaseAccess::class, SourceRow::class, SourceEntryRow::class, SourceHead::class, PurchaseRow::class,
    SegmentRow::class, PriceRow::class, SelectionRow::class, AssignmentRow::class, VersionRow::class,
    AdjustmentRow::class, PurchaseOutbox::class, ReceiptRow::class, ConflictRow::class,
    FinanceAccess::class, FinancePositionCache::class, FinanceHistoryRow::class, FinanceAdvanceCache::class,
    FinanceIntent::class, FinanceOutbox::class, FinanceReceiptRow::class, FinanceIssue::class,
    FinanceSupplier::class, FinanceDraft::class, InventoryAccess::class, InventorySnapshot::class, InventoryStockRow::class, InventoryHistoryRow::class, InventoryCatalog::class, InventoryIntent::class, InventoryOutbox::class, InventoryReceiptRow::class, InventoryIssue::class, InventoryDraft::class, SalesAccess::class, SalesCache::class, SalesSnapshot::class, SalesPosition::class, SalesHistoryRow::class, SalesIntent::class, SalesOutbox::class, SalesReceiptRow::class, SalesIssue::class, SalesForm::class, OwnerCache::class], version = 8, exportSchema = true)
abstract class AppDatabase : RoomDatabase() {
    abstract fun ownerDao(): OwnerDao
    abstract fun installationDao(): InstallationDao
    abstract fun weighingDao(): WeighingDao
    abstract fun purchaseDao(): PurchaseDao
    abstract fun salesDao(): SalesDao
    abstract fun inventoryDao(): InventoryDao
    abstract fun financeDao(): FinanceDao
}

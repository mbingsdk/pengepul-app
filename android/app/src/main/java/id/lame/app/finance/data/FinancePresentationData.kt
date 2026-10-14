package id.lame.app.finance.data

import androidx.room.*
import androidx.room.migration.Migration
import androidx.sqlite.db.SupportSQLiteDatabase

@Entity(tableName = "finance_suppliers", primaryKeys = ["businessId", "id"], foreignKeys = [ForeignKey(entity = FinanceAccess::class, parentColumns = ["businessId"], childColumns = ["businessId"])])
data class FinanceSupplier(val businessId: String, val id: String, val name: String, val active: Boolean)

// Presentation draft, never a financial posting. Confirm uses the existing M3 transaction.
@Entity(tableName = "finance_drafts", foreignKeys = [ForeignKey(entity = FinanceAccess::class, parentColumns = ["businessId"], childColumns = ["businessId"]),
    ForeignKey(entity = FinanceSupplier::class, parentColumns = ["businessId", "id"], childColumns = ["businessId", "supplierId"])], indices = [Index(value = ["businessId", "supplierId"])])
data class FinanceDraft(@PrimaryKey val businessId: String, val operationId: String, val sourceId: String,
    val supplierId: String, val kind: String, val amount: String = "", val reason: String = "",
    val advanceKind: String = "", val advanceSource: String = "", val stage: String = "EDIT", val creditConfirmed: Boolean = false)

val FINANCE_UI_MIGRATION_4_5 = object : Migration(4, 5) {
    override fun migrate(db: SupportSQLiteDatabase) {
        db.execSQL("CREATE TABLE finance_suppliers(businessId TEXT NOT NULL,id TEXT NOT NULL,name TEXT NOT NULL,active INTEGER NOT NULL,PRIMARY KEY(businessId,id),FOREIGN KEY(businessId) REFERENCES finance_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
        db.execSQL("CREATE TABLE finance_drafts(businessId TEXT NOT NULL PRIMARY KEY,operationId TEXT NOT NULL,sourceId TEXT NOT NULL,supplierId TEXT NOT NULL,kind TEXT NOT NULL,amount TEXT NOT NULL,reason TEXT NOT NULL,advanceKind TEXT NOT NULL,advanceSource TEXT NOT NULL,stage TEXT NOT NULL,creditConfirmed INTEGER NOT NULL,FOREIGN KEY(businessId) REFERENCES finance_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION,FOREIGN KEY(businessId,supplierId) REFERENCES finance_suppliers(businessId,id) ON UPDATE NO ACTION ON DELETE NO ACTION)")
        db.execSQL("CREATE INDEX index_finance_drafts_businessId_supplierId ON finance_drafts(businessId,supplierId)")
        installFinanceUiConstraints(db)
    }
}
val FINANCE_UI_CALLBACK = object : RoomDatabase.Callback() {
    override fun onCreate(db: SupportSQLiteDatabase) = installFinanceUiConstraints(db)
    override fun onOpen(db: SupportSQLiteDatabase) = installFinanceUiConstraints(db)
}
private fun installFinanceUiConstraints(db: SupportSQLiteDatabase) {
    db.execSQL("CREATE TRIGGER IF NOT EXISTS finance_draft_identity BEFORE UPDATE ON finance_drafts WHEN NEW.businessId<>OLD.businessId OR NEW.operationId<>OLD.operationId OR NEW.sourceId<>OLD.sourceId OR NEW.supplierId<>OLD.supplierId OR NEW.kind<>OLD.kind OR OLD.stage='SAVED' BEGIN SELECT RAISE(ABORT,'draft identity sealed'); END")
    for (action in listOf("INSERT", "UPDATE")) db.execSQL("CREATE TRIGGER IF NOT EXISTS finance_draft_validate_$action BEFORE $action ON finance_drafts WHEN NEW.kind NOT IN ('PAYMENT','ADVANCE','ADVANCE_APPLICATION') OR NEW.stage NOT IN ('EDIT','REVIEW','SAVED') OR (NEW.stage='SAVED' AND NOT EXISTS(SELECT 1 FROM finance_operations o WHERE o.businessId=NEW.businessId AND o.operationId=NEW.operationId AND o.sourceId=NEW.sourceId)) BEGIN SELECT RAISE(ABORT,'invalid finance draft'); END")
}

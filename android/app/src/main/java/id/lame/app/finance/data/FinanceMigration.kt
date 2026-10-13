package id.lame.app.finance.data

import androidx.room.RoomDatabase
import androidx.room.migration.Migration
import androidx.sqlite.db.SupportSQLiteDatabase

val FINANCE_MIGRATION_3_4 = object : Migration(3, 4) {
    override fun migrate(db: SupportSQLiteDatabase) {
        val accessFk = "FOREIGN KEY(businessId) REFERENCES finance_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION"
        val intentFk = "FOREIGN KEY(businessId,operationId) REFERENCES finance_operations(businessId,operationId) ON UPDATE NO ACTION ON DELETE NO ACTION"
        db.execSQL("CREATE TABLE finance_access(businessId TEXT NOT NULL PRIMARY KEY,userId TEXT NOT NULL,deviceId TEXT NOT NULL,role TEXT NOT NULL,scopes TEXT NOT NULL,expiresAt INTEGER NOT NULL,serverTime INTEGER NOT NULL,fetchedAt INTEGER NOT NULL,cutover TEXT NOT NULL,blocked INTEGER NOT NULL)")
        db.execSQL("CREATE TABLE finance_positions(businessId TEXT NOT NULL,supplierId TEXT NOT NULL,payable INTEGER NOT NULL,advance INTEGER NOT NULL,net INTEGER NOT NULL,fetchedAt INTEGER NOT NULL,stale INTEGER NOT NULL,knowledge TEXT NOT NULL,PRIMARY KEY(businessId,supplierId),$accessFk)")
        db.execSQL("CREATE TABLE finance_history(businessId TEXT NOT NULL,kind TEXT NOT NULL,sourceId TEXT NOT NULL,supplierId TEXT NOT NULL,payableDelta INTEGER NOT NULL,advanceDelta INTEGER NOT NULL,payload TEXT NOT NULL,PRIMARY KEY(businessId,kind,sourceId),$accessFk)")
        db.execSQL("CREATE INDEX index_finance_history_businessId_supplierId ON finance_history(businessId,supplierId)")
        db.execSQL("CREATE TABLE finance_advances(businessId TEXT NOT NULL,kind TEXT NOT NULL,sourceId TEXT NOT NULL,remaining INTEGER NOT NULL,fetchedAt INTEGER NOT NULL,PRIMARY KEY(businessId,kind,sourceId),FOREIGN KEY(businessId,kind,sourceId) REFERENCES finance_history(businessId,kind,sourceId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
        db.execSQL("CREATE TABLE finance_operations(businessId TEXT NOT NULL,operationId TEXT NOT NULL,sourceId TEXT NOT NULL,supplierId TEXT NOT NULL,deviceId TEXT NOT NULL,actorId TEXT NOT NULL,kind TEXT NOT NULL,amount INTEGER NOT NULL,payload TEXT NOT NULL,requestHash TEXT NOT NULL,PRIMARY KEY(businessId,operationId),$accessFk)")
        db.execSQL("CREATE UNIQUE INDEX index_finance_operations_businessId_kind_sourceId ON finance_operations(businessId,kind,sourceId)")
        db.execSQL("CREATE TABLE finance_outbox(queueId INTEGER PRIMARY KEY AUTOINCREMENT NOT NULL,businessId TEXT NOT NULL,operationId TEXT NOT NULL,state TEXT NOT NULL,errorCode TEXT NOT NULL,$intentFk)")
        db.execSQL("CREATE UNIQUE INDEX index_finance_outbox_businessId_operationId ON finance_outbox(businessId,operationId)")
        db.execSQL("CREATE TABLE finance_receipts(businessId TEXT NOT NULL,operationId TEXT NOT NULL,payload TEXT NOT NULL,PRIMARY KEY(businessId,operationId),$intentFk)")
        db.execSQL("CREATE TABLE finance_issues(businessId TEXT NOT NULL,operationId TEXT NOT NULL,code TEXT NOT NULL,recordedAt INTEGER NOT NULL,PRIMARY KEY(businessId,operationId,code),$intentFk)")
        installFinanceConstraints(db)
    }
}
val FINANCE_CALLBACK = object : RoomDatabase.Callback() {
    override fun onCreate(db: SupportSQLiteDatabase) = installFinanceConstraints(db)
    override fun onOpen(db: SupportSQLiteDatabase) = installFinanceConstraints(db)
}
fun installFinanceConstraints(db: SupportSQLiteDatabase) {
    val immutable = listOf("finance_history", "finance_operations", "finance_receipts", "finance_issues")
    for (table in immutable) for (action in listOf("UPDATE", "DELETE")) db.execSQL("CREATE TRIGGER IF NOT EXISTS ${table}_immutable_$action BEFORE $action ON $table BEGIN SELECT RAISE(ABORT,'immutable finance history'); END")
    for (table in listOf("finance_access", "finance_positions", "finance_advances", "finance_outbox")) {
        db.execSQL("CREATE TRIGGER IF NOT EXISTS ${table}_no_delete BEFORE DELETE ON $table BEGIN SELECT RAISE(ABORT,'retain finance state'); END")
    }
    val checks = mapOf(
        "finance_access" to "NEW.role NOT IN ('OWNER','ADMIN') OR NEW.cutover NOT IN ('ACTIVE','DISABLED') OR typeof(NEW.expiresAt)<>'integer' OR typeof(NEW.serverTime)<>'integer' OR typeof(NEW.fetchedAt)<>'integer'",
        "finance_positions" to "typeof(NEW.payable)<>'integer' OR typeof(NEW.advance)<>'integer' OR typeof(NEW.net)<>'integer' OR NEW.advance<0 OR NEW.knowledge<>'LAST_KNOWN' OR typeof(NEW.payable-NEW.advance)<>'integer' OR NEW.net<>NEW.payable-NEW.advance",
        "finance_history" to "typeof(NEW.payableDelta)<>'integer' OR typeof(NEW.advanceDelta)<>'integer' OR NOT ((NEW.kind='PURCHASE_BASE' AND NEW.payableDelta>=0 AND NEW.advanceDelta=0) OR (NEW.kind='PURCHASE_ADJUSTMENT' AND NEW.advanceDelta=0) OR (NEW.kind='PAYMENT' AND NEW.payableDelta<0 AND NEW.advanceDelta=0) OR (NEW.kind='ADVANCE' AND NEW.payableDelta=0 AND NEW.advanceDelta>0) OR (NEW.kind='ADVANCE_APPLICATION' AND NEW.payableDelta<0 AND NEW.payableDelta=NEW.advanceDelta) OR (NEW.kind='OPENING' AND NEW.advanceDelta>=0))",
        "finance_advances" to "typeof(NEW.remaining)<>'integer' OR NEW.remaining<0 OR NEW.kind NOT IN ('ADVANCE','OPENING') OR NEW.remaining>(SELECT advanceDelta FROM finance_history WHERE businessId=NEW.businessId AND kind=NEW.kind AND sourceId=NEW.sourceId)",
        "finance_operations" to "typeof(NEW.amount)<>'integer' OR NEW.amount<=0 OR length(NEW.requestHash)<>64 OR NEW.kind NOT IN ('PAYMENT','ADVANCE','ADVANCE_APPLICATION') OR NOT EXISTS(SELECT 1 FROM finance_access a WHERE a.businessId=NEW.businessId AND a.deviceId=NEW.deviceId AND a.userId=NEW.actorId AND a.cutover='ACTIVE' AND a.blocked=0)",
        "finance_outbox" to "NEW.state NOT IN ('PENDING','UNKNOWN','ACKNOWLEDGED','ACCESS_REQUIRED','CONFLICT') OR (NEW.state='ACKNOWLEDGED' AND NOT EXISTS(SELECT 1 FROM finance_receipts r WHERE r.businessId=NEW.businessId AND r.operationId=NEW.operationId))",
    )
    for ((table, condition) in checks) for (action in listOf("INSERT", "UPDATE")) db.execSQL("CREATE TRIGGER IF NOT EXISTS ${table}_validate_$action BEFORE $action ON $table WHEN $condition BEGIN SELECT RAISE(ABORT,'invalid finance row'); END")
    db.execSQL("CREATE TRIGGER IF NOT EXISTS finance_access_identity BEFORE UPDATE ON finance_access WHEN NEW.businessId<>OLD.businessId OR NEW.userId<>OLD.userId OR NEW.deviceId<>OLD.deviceId BEGIN SELECT RAISE(ABORT,'finance identity cannot transfer'); END")
    db.execSQL("CREATE TRIGGER IF NOT EXISTS finance_outbox_identity BEFORE UPDATE ON finance_outbox WHEN NEW.queueId<>OLD.queueId OR NEW.businessId<>OLD.businessId OR NEW.operationId<>OLD.operationId OR OLD.state='ACKNOWLEDGED' BEGIN SELECT RAISE(ABORT,'finance queue identity sealed'); END")
    db.execSQL("CREATE TRIGGER IF NOT EXISTS finance_positions_identity BEFORE UPDATE ON finance_positions WHEN NEW.businessId<>OLD.businessId OR NEW.supplierId<>OLD.supplierId BEGIN SELECT RAISE(ABORT,'finance cache scope immutable'); END")
    db.execSQL("CREATE TRIGGER IF NOT EXISTS finance_advances_identity BEFORE UPDATE ON finance_advances WHEN NEW.businessId<>OLD.businessId OR NEW.kind<>OLD.kind OR NEW.sourceId<>OLD.sourceId BEGIN SELECT RAISE(ABORT,'finance advance scope immutable'); END")
}

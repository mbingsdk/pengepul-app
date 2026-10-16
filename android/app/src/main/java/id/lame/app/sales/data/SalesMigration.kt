package id.lame.app.sales.data
import androidx.room.RoomDatabase
import androidx.room.migration.Migration
import androidx.sqlite.db.SupportSQLiteDatabase

val SALES_MIGRATION_6_7=object:Migration(6,7){override fun migrate(db:SupportSQLiteDatabase){
 db.execSQL("CREATE TABLE sales_access(businessId TEXT NOT NULL,userId TEXT NOT NULL,deviceId TEXT NOT NULL,role TEXT NOT NULL,scopes TEXT NOT NULL,expiresAt INTEGER NOT NULL,serverTime INTEGER NOT NULL,fetchedAt INTEGER NOT NULL,inventoryState TEXT NOT NULL,receivableState TEXT NOT NULL,blocked INTEGER NOT NULL,PRIMARY KEY(businessId))")
 db.execSQL("CREATE TABLE sales_cache(businessId TEXT NOT NULL,kind TEXT NOT NULL,id TEXT NOT NULL,payload TEXT NOT NULL,fetchedAt INTEGER NOT NULL,PRIMARY KEY(businessId,kind,id),FOREIGN KEY(businessId) REFERENCES sales_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
 db.execSQL("CREATE TABLE sales_snapshots(businessId TEXT NOT NULL,kind TEXT NOT NULL,id TEXT NOT NULL,payload TEXT NOT NULL,PRIMARY KEY(businessId,kind,id),FOREIGN KEY(businessId) REFERENCES sales_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
 db.execSQL("CREATE TABLE sales_positions(businessId TEXT NOT NULL,customerId TEXT NOT NULL,rupiah INTEGER NOT NULL,fetchedAt INTEGER NOT NULL,knowledge TEXT NOT NULL,PRIMARY KEY(businessId,customerId),FOREIGN KEY(businessId) REFERENCES sales_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
 db.execSQL("CREATE TABLE sales_history(businessId TEXT NOT NULL,kind TEXT NOT NULL,sourceId TEXT NOT NULL,customerId TEXT NOT NULL,rupiah INTEGER NOT NULL,payload TEXT NOT NULL,PRIMARY KEY(businessId,kind,sourceId),FOREIGN KEY(businessId) REFERENCES sales_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
 db.execSQL("CREATE TABLE sales_operations(businessId TEXT NOT NULL,kind TEXT NOT NULL,operationId TEXT NOT NULL,entityId TEXT NOT NULL,sourceId TEXT,deviceId TEXT NOT NULL,actorId TEXT NOT NULL,payload TEXT NOT NULL,requestHash TEXT NOT NULL,dependencies TEXT NOT NULL,PRIMARY KEY(businessId,kind,operationId),FOREIGN KEY(businessId) REFERENCES sales_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
 db.execSQL("CREATE TABLE sales_outbox(queueId INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,businessId TEXT NOT NULL,kind TEXT NOT NULL,operationId TEXT NOT NULL,state TEXT NOT NULL,errorCode TEXT NOT NULL,FOREIGN KEY(businessId,kind,operationId) REFERENCES sales_operations(businessId,kind,operationId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
 db.execSQL("CREATE TABLE sales_receipts(businessId TEXT NOT NULL,kind TEXT NOT NULL,operationId TEXT NOT NULL,payload TEXT NOT NULL,PRIMARY KEY(businessId,kind,operationId),FOREIGN KEY(businessId,kind,operationId) REFERENCES sales_operations(businessId,kind,operationId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
 db.execSQL("CREATE TABLE sales_issues(businessId TEXT NOT NULL,kind TEXT NOT NULL,operationId TEXT NOT NULL,code TEXT NOT NULL,recordedAt INTEGER NOT NULL,PRIMARY KEY(businessId,kind,operationId,code),FOREIGN KEY(businessId,kind,operationId) REFERENCES sales_operations(businessId,kind,operationId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
 db.execSQL("CREATE TABLE sales_forms(businessId TEXT NOT NULL,operationId TEXT NOT NULL,kind TEXT NOT NULL,payload TEXT NOT NULL,stage TEXT NOT NULL,PRIMARY KEY(businessId),FOREIGN KEY(businessId) REFERENCES sales_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
 db.execSQL("CREATE UNIQUE INDEX index_sales_operations_businessId_kind_sourceId ON sales_operations(businessId,kind,sourceId)")
 db.execSQL("CREATE UNIQUE INDEX index_sales_outbox_businessId_kind_operationId ON sales_outbox(businessId,kind,operationId)")
 installSalesConstraints(db)
}}
val SALES_CALLBACK=object:RoomDatabase.Callback(){
 override fun onCreate(db:SupportSQLiteDatabase)=installSalesConstraints(db)
 override fun onOpen(db:SupportSQLiteDatabase)=installSalesConstraints(db)
}
fun installSalesConstraints(db:SupportSQLiteDatabase){
 for(table in listOf("sales_snapshots","sales_history","sales_operations","sales_receipts","sales_issues"))for(action in listOf("UPDATE","DELETE"))
  db.execSQL("CREATE TRIGGER IF NOT EXISTS "+table+"_immutable_"+action+" BEFORE "+action+" ON "+table+" BEGIN SELECT RAISE(ABORT,'immutable sales record'); END")
 val checks=mapOf(
  "sales_access" to "NEW.role NOT IN ('OWNER','ADMIN') OR NEW.inventoryState NOT IN ('ACTIVE','DISABLED') OR NEW.receivableState NOT IN ('ACTIVE','DISABLED')",
  "sales_positions" to "typeof(NEW.rupiah)<>'integer' OR NEW.knowledge<>'LAST_KNOWN'",
  "sales_history" to "typeof(NEW.rupiah)<>'integer' OR NEW.kind NOT IN ('OPENING','SALE','PAYMENT')",
  "sales_cache" to "NEW.kind NOT IN ('CUSTOMER','DETAIL','CATALOG')",
  "sales_snapshots" to "NEW.kind NOT IN ('REVIEW','FINAL')",
  "sales_operations" to "NEW.kind NOT IN ('CUSTOMER','DRAFT','REVIEW','FINALIZE','PAYMENT') OR length(NEW.requestHash)<>64 OR NOT EXISTS(SELECT 1 FROM sales_access a WHERE a.businessId=NEW.businessId AND a.deviceId=NEW.deviceId AND a.userId=NEW.actorId AND a.blocked=0)",
  "sales_outbox" to "NEW.state NOT IN ('PENDING','UNKNOWN','ACKNOWLEDGED','ACCESS_REQUIRED','CONFLICT') OR (NEW.state='ACKNOWLEDGED' AND NOT EXISTS(SELECT 1 FROM sales_receipts r WHERE r.businessId=NEW.businessId AND r.kind=NEW.kind AND r.operationId=NEW.operationId))",
  "sales_forms" to "NEW.stage NOT IN ('EDIT','REVIEW','SAVED') OR NEW.kind NOT IN ('CUSTOMER','DRAFT','REVIEW','FINALIZE','PAYMENT')"
 )
 for((table,condition) in checks)for(action in listOf("INSERT","UPDATE"))db.execSQL("CREATE TRIGGER IF NOT EXISTS "+table+"_validate_"+action+" BEFORE "+action+" ON "+table+" WHEN "+condition+" BEGIN SELECT RAISE(ABORT,'invalid sales row'); END")
 for(table in listOf("sales_access","sales_outbox"))db.execSQL("CREATE TRIGGER IF NOT EXISTS "+table+"_retain BEFORE DELETE ON "+table+" BEGIN SELECT RAISE(ABORT,'retain sales state'); END")
 db.execSQL("CREATE TRIGGER IF NOT EXISTS sales_access_identity BEFORE UPDATE ON sales_access WHEN NEW.businessId<>OLD.businessId OR NEW.userId<>OLD.userId OR NEW.deviceId<>OLD.deviceId BEGIN SELECT RAISE(ABORT,'sales identity sealed'); END")
 db.execSQL("CREATE TRIGGER IF NOT EXISTS sales_queue_identity BEFORE UPDATE ON sales_outbox WHEN NEW.businessId<>OLD.businessId OR NEW.kind<>OLD.kind OR NEW.operationId<>OLD.operationId OR NEW.queueId<>OLD.queueId OR OLD.state='ACKNOWLEDGED' BEGIN SELECT RAISE(ABORT,'sales queue sealed'); END")
 db.execSQL("CREATE TRIGGER IF NOT EXISTS sales_form_identity BEFORE UPDATE ON sales_forms WHEN NEW.businessId<>OLD.businessId OR NEW.operationId<>OLD.operationId OR NEW.kind<>OLD.kind OR OLD.stage='SAVED' BEGIN SELECT RAISE(ABORT,'sales form sealed'); END")
}

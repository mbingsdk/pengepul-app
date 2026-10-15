package id.lame.app.inventory.data
import androidx.room.RoomDatabase
import androidx.room.migration.Migration
import androidx.sqlite.db.SupportSQLiteDatabase
val INVENTORY_MIGRATION_5_6=object:Migration(5,6){override fun migrate(db:SupportSQLiteDatabase){
    db.execSQL("CREATE TABLE inventory_access(businessId TEXT NOT NULL,userId TEXT NOT NULL,deviceId TEXT NOT NULL,role TEXT NOT NULL,scopes TEXT NOT NULL,expiresAt INTEGER NOT NULL,serverTime INTEGER NOT NULL,fetchedAt INTEGER NOT NULL,cutover TEXT NOT NULL,blocked INTEGER NOT NULL,PRIMARY KEY(businessId))")
    db.execSQL("CREATE TABLE inventory_snapshot(businessId TEXT NOT NULL,observedAt TEXT NOT NULL,fetchedAt INTEGER NOT NULL,knowledge TEXT NOT NULL,PRIMARY KEY(businessId),FOREIGN KEY(businessId) REFERENCES inventory_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
    db.execSQL("CREATE TABLE inventory_stocks(businessId TEXT NOT NULL,commodityId TEXT NOT NULL,gradeId TEXT NOT NULL,grams INTEGER NOT NULL,PRIMARY KEY(businessId,commodityId,gradeId),FOREIGN KEY(businessId) REFERENCES inventory_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
    db.execSQL("CREATE TABLE inventory_history(businessId TEXT NOT NULL,sourceId TEXT NOT NULL,commodityId TEXT NOT NULL,gradeId TEXT NOT NULL,grams INTEGER NOT NULL,payload TEXT NOT NULL,PRIMARY KEY(businessId,sourceId,commodityId,gradeId),FOREIGN KEY(businessId) REFERENCES inventory_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
    db.execSQL("CREATE TABLE inventory_catalog(businessId TEXT NOT NULL,id TEXT NOT NULL,kind TEXT NOT NULL,parentId TEXT,name TEXT NOT NULL,active INTEGER NOT NULL,PRIMARY KEY(businessId,id),FOREIGN KEY(businessId) REFERENCES inventory_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
    db.execSQL("CREATE TABLE inventory_operations(businessId TEXT NOT NULL,operationId TEXT NOT NULL,sourceId TEXT NOT NULL,deviceId TEXT NOT NULL,actorId TEXT NOT NULL,kind TEXT NOT NULL,commodityId TEXT NOT NULL,sourceGradeId TEXT NOT NULL,inputGrams INTEGER NOT NULL,lossGrams INTEGER NOT NULL,payload TEXT NOT NULL,requestHash TEXT NOT NULL,PRIMARY KEY(businessId,operationId),FOREIGN KEY(businessId) REFERENCES inventory_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
    db.execSQL("CREATE UNIQUE INDEX index_inventory_operations_businessId_sourceId ON inventory_operations(businessId,sourceId)")
    db.execSQL("CREATE TABLE inventory_outbox(queueId INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,businessId TEXT NOT NULL,operationId TEXT NOT NULL,state TEXT NOT NULL,errorCode TEXT NOT NULL,FOREIGN KEY(businessId,operationId) REFERENCES inventory_operations(businessId,operationId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
    db.execSQL("CREATE UNIQUE INDEX index_inventory_outbox_businessId_operationId ON inventory_outbox(businessId,operationId)")
    db.execSQL("CREATE TABLE inventory_receipts(businessId TEXT NOT NULL,operationId TEXT NOT NULL,payload TEXT NOT NULL,PRIMARY KEY(businessId,operationId),FOREIGN KEY(businessId,operationId) REFERENCES inventory_operations(businessId,operationId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
    db.execSQL("CREATE TABLE inventory_issues(businessId TEXT NOT NULL,operationId TEXT NOT NULL,code TEXT NOT NULL,recordedAt INTEGER NOT NULL,PRIMARY KEY(businessId,operationId,code),FOREIGN KEY(businessId,operationId) REFERENCES inventory_operations(businessId,operationId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
    db.execSQL("CREATE TABLE inventory_drafts(businessId TEXT NOT NULL,operationId TEXT NOT NULL,sourceId TEXT NOT NULL,kind TEXT NOT NULL,commodityId TEXT NOT NULL,sourceGradeId TEXT NOT NULL,inputKg TEXT NOT NULL,lossKg TEXT NOT NULL,outputs TEXT NOT NULL,reason TEXT NOT NULL,stage TEXT NOT NULL,PRIMARY KEY(businessId),FOREIGN KEY(businessId) REFERENCES inventory_access(businessId) ON UPDATE NO ACTION ON DELETE NO ACTION)")
    installInventoryConstraints(db)
}}
val INVENTORY_CALLBACK=object:RoomDatabase.Callback(){
 override fun onCreate(db:SupportSQLiteDatabase)=installInventoryConstraints(db)
 override fun onOpen(db:SupportSQLiteDatabase)=installInventoryConstraints(db)
}
fun installInventoryConstraints(db:SupportSQLiteDatabase){
 for(table in listOf("inventory_history","inventory_operations","inventory_receipts","inventory_issues")) for(action in listOf("UPDATE","DELETE"))
  db.execSQL("CREATE TRIGGER IF NOT EXISTS "+table+"_immutable_"+action+" BEFORE "+action+" ON "+table+" BEGIN SELECT RAISE(ABORT,'immutable inventory history'); END")
 val checks=mapOf(
  "inventory_access" to "NEW.role NOT IN ('OWNER','ADMIN') OR NEW.cutover NOT IN ('ACTIVE','DISABLED')",
  "inventory_stocks" to "typeof(NEW.grams)<>'integer' OR NEW.grams<0",
  "inventory_snapshot" to "NEW.knowledge<>'LAST_KNOWN' OR typeof(NEW.fetchedAt)<>'integer'",
  "inventory_history" to "typeof(NEW.grams)<>'integer' OR NEW.grams=0",
  "inventory_operations" to "typeof(NEW.inputGrams)<>'integer' OR typeof(NEW.lossGrams)<>'integer' OR NEW.inputGrams<=0 OR NEW.lossGrams<0 OR NEW.kind NOT IN ('SORT','SHRINKAGE') OR length(NEW.requestHash)<>64 OR NOT EXISTS(SELECT 1 FROM inventory_access a WHERE a.businessId=NEW.businessId AND a.deviceId=NEW.deviceId AND a.userId=NEW.actorId AND a.cutover='ACTIVE' AND a.blocked=0)",
  "inventory_outbox" to "NEW.state NOT IN ('PENDING','UNKNOWN','ACKNOWLEDGED','ACCESS_REQUIRED','CONFLICT') OR (NEW.state='ACKNOWLEDGED' AND NOT EXISTS(SELECT 1 FROM inventory_receipts r WHERE r.businessId=NEW.businessId AND r.operationId=NEW.operationId))",
  "inventory_drafts" to "NEW.kind NOT IN ('SORT','SHRINKAGE') OR NEW.stage NOT IN ('EDIT','REVIEW','SAVED')"
 )
 for((table,condition) in checks) for(action in listOf("INSERT","UPDATE")) db.execSQL("CREATE TRIGGER IF NOT EXISTS "+table+"_validate_"+action+" BEFORE "+action+" ON "+table+" WHEN "+condition+" BEGIN SELECT RAISE(ABORT,'invalid inventory row'); END")
 for(table in listOf("inventory_access","inventory_outbox")) db.execSQL("CREATE TRIGGER IF NOT EXISTS "+table+"_retain BEFORE DELETE ON "+table+" BEGIN SELECT RAISE(ABORT,'retain inventory state'); END")
 db.execSQL("CREATE TRIGGER IF NOT EXISTS inventory_access_identity BEFORE UPDATE ON inventory_access WHEN NEW.businessId<>OLD.businessId OR NEW.userId<>OLD.userId OR NEW.deviceId<>OLD.deviceId BEGIN SELECT RAISE(ABORT,'inventory identity sealed'); END")
 db.execSQL("CREATE TRIGGER IF NOT EXISTS inventory_outbox_identity BEFORE UPDATE ON inventory_outbox WHEN NEW.queueId<>OLD.queueId OR NEW.businessId<>OLD.businessId OR NEW.operationId<>OLD.operationId OR OLD.state='ACKNOWLEDGED' BEGIN SELECT RAISE(ABORT,'inventory queue sealed'); END")
 db.execSQL("CREATE TRIGGER IF NOT EXISTS inventory_draft_identity BEFORE UPDATE ON inventory_drafts WHEN NEW.businessId<>OLD.businessId OR NEW.operationId<>OLD.operationId OR NEW.sourceId<>OLD.sourceId OR NEW.kind<>OLD.kind OR OLD.stage='SAVED' BEGIN SELECT RAISE(ABORT,'inventory draft sealed'); END")
}

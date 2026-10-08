package id.pengepul.app.weighing.data

import androidx.room.RoomDatabase
import androidx.sqlite.db.SupportSQLiteDatabase

val WEIGHING_CALLBACK = object : RoomDatabase.Callback() {
    override fun onCreate(db: SupportSQLiteDatabase) = installWeighingConstraints(db)
    override fun onOpen(db: SupportSQLiteDatabase) = installWeighingConstraints(db)
}

fun installWeighingConstraints(db: SupportSQLiteDatabase) {
    for (table in listOf("weighing_entries", "weighing_corrections")) {
        db.execSQL("""CREATE TRIGGER IF NOT EXISTS ${table}_weights BEFORE INSERT ON $table
            WHEN NEW.grossWeightGrams < 0 OR NEW.tareWeightGrams < 0 OR NEW.tareWeightGrams > NEW.grossWeightGrams
                OR NEW.netWeightGrams != NEW.grossWeightGrams - NEW.tareWeightGrams
                OR NOT EXISTS(SELECT 1 FROM weighing_catalog WHERE businessId=NEW.businessId AND id=NEW.gradeId AND kind='GRADE' AND parentId=NEW.commodityId)
            BEGIN SELECT RAISE(ABORT,'Invalid weight or category'); END""")
        for (action in listOf("UPDATE", "DELETE")) {
            db.execSQL("""CREATE TRIGGER IF NOT EXISTS ${table}_${action.lowercase()} BEFORE $action ON $table
                BEGIN SELECT RAISE(ABORT,'Weighing history is immutable'); END""")
        }
    }
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS weighing_entry_sequence BEFORE INSERT ON weighing_entries
        WHEN NEW.sequenceNumber < 1 OR NEW.sequenceNumber > 10000 OR
          NOT EXISTS(SELECT 1 FROM weighing_sessions WHERE businessId=NEW.businessId AND id=NEW.sessionId AND state IN ('DRAFT','IN_PROGRESS'))
        BEGIN SELECT RAISE(ABORT,'Invalid sequence or closed session'); END""")
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS weighing_correction_scope BEFORE INSERT ON weighing_corrections
        WHEN NEW.status NOT IN ('ACTIVE','CANCELED') OR length(trim(NEW.reason))=0 OR
          NOT EXISTS(SELECT 1 FROM weighing_entries WHERE businessId=NEW.businessId AND id=NEW.entryId AND sessionId=NEW.sessionId) OR
          EXISTS(SELECT 1 FROM weighing_sessions WHERE businessId=NEW.businessId AND id=NEW.sessionId AND state='CANCELED')
        BEGIN SELECT RAISE(ABORT,'Invalid correction'); END""")
    for (action in listOf("INSERT", "UPDATE")) {
        db.execSQL("""CREATE TRIGGER IF NOT EXISTS weighing_catalog_${action.lowercase()} BEFORE $action ON weighing_catalog
            WHEN NEW.kind NOT IN ('SUPPLIER','COMMODITY','GRADE','PRESET') OR length(trim(NEW.name))=0 OR
              NEW.tareWeightGrams<0 OR (NEW.kind!='PRESET' AND NEW.tareWeightGrams!=0) OR
              (NEW.kind='GRADE' AND NOT EXISTS(SELECT 1 FROM weighing_catalog WHERE businessId=NEW.businessId AND id=NEW.parentId AND kind='COMMODITY')) OR
              (NEW.kind!='GRADE' AND NEW.parentId IS NOT NULL)
            BEGIN SELECT RAISE(ABORT,'Invalid catalog'); END""")
    }
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS weighing_finalized_guard BEFORE UPDATE ON weighing_sessions
        WHEN OLD.state IN ('FINALIZED','CANCELED') AND (NEW.state!=OLD.state OR NEW.supplierId!=OLD.supplierId OR
            NEW.notes!=OLD.notes OR NEW.startedAt!=OLD.startedAt OR NEW.finalizedAt IS NOT OLD.finalizedAt OR NEW.expectedCount IS NOT OLD.expectedCount)
        BEGIN SELECT RAISE(ABORT,'Closed session is immutable'); END""")
}

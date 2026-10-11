package id.lame.app.purchase.data

import androidx.room.RoomDatabase
import androidx.sqlite.db.SupportSQLiteDatabase

val PURCHASE_CALLBACK = object : RoomDatabase.Callback() {
    override fun onCreate(db: SupportSQLiteDatabase) = installPurchaseConstraints(db)
    override fun onOpen(db: SupportSQLiteDatabase) = installPurchaseConstraints(db)
}

fun installPurchaseConstraints(db: SupportSQLiteDatabase) {
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_source_header BEFORE INSERT ON purchase_sources
        WHEN NEW.sealed!=0 OR typeof(NEW.revision)!='integer' OR typeof(NEW.entryCount)!='integer'
          OR NEW.revision<1 OR NEW.entryCount<1 OR NEW.entryCount>10000 OR length(NEW.hash)!=64
        BEGIN SELECT RAISE(ABORT,'Invalid source manifest'); END""")
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_version_insert BEFORE INSERT ON purchase_versions
        WHEN typeof(NEW.total)!='integer' OR typeof(NEW.delta)!='integer' OR typeof(NEW.revision)!='integer'
          OR NEW.total<0 OR length(NEW.digest)!=64 OR NOT EXISTS(
          SELECT 1 FROM purchase_headers p WHERE p.businessId=NEW.businessId AND p.id=NEW.purchaseId AND NEW.revision=p.revision+1 AND (
            (NEW.priorId IS NULL AND NEW.adjustmentId IS NULL AND p.state='REVIEW' AND p.latestVersionId IS NULL AND NEW.delta=0
              AND NEW.sourceId=p.sourceId AND NEW.digest=p.reviewDigest AND NEW.total=p.reviewTotal AND p.reviewRevision=p.revision)
            OR (p.state='FINALIZED' AND p.latestVersionId=NEW.priorId AND EXISTS(
              SELECT 1 FROM purchase_adjustments a WHERE a.businessId=p.businessId AND a.purchaseId=p.id AND a.id=NEW.adjustmentId
                AND a.state='REVIEW' AND a.sourceId=NEW.sourceId AND a.baseVersionId=NEW.priorId AND a.reviewDigest=NEW.digest
                AND a.reviewTotal=NEW.total AND a.reviewRevision=p.revision))))
          OR (NEW.priorId IS NOT NULL AND NOT EXISTS(SELECT 1 FROM purchase_versions v WHERE v.businessId=NEW.businessId
            AND v.purchaseId=NEW.purchaseId AND v.id=NEW.priorId AND NEW.delta=NEW.total-v.total))
        BEGIN SELECT RAISE(ABORT,'Invalid commercial version'); END""")
    for (table in listOf("purchase_source_entries", "purchase_segments", "purchase_prices", "purchase_versions", "purchase_receipts", "purchase_conflicts")) {
        for (action in listOf("UPDATE", "DELETE")) db.execSQL("""CREATE TRIGGER IF NOT EXISTS ${table}_${action.lowercase()}
            BEFORE $action ON $table BEGIN SELECT RAISE(ABORT,'Purchase history immutable'); END""")
    }
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_source_insert BEFORE INSERT ON purchase_source_entries
        WHEN NOT EXISTS(SELECT 1 FROM purchase_sources WHERE businessId=NEW.businessId AND id=NEW.sourceId AND sealed=0)
          OR typeof(NEW.gross)!='integer' OR typeof(NEW.tare)!='integer' OR typeof(NEW.net)!='integer' OR typeof(NEW.sequence)!='integer'
          OR NEW.gross<0 OR NEW.tare<0 OR NEW.tare>NEW.gross OR NEW.net!=NEW.gross-NEW.tare
          OR NEW.sequence<1 OR NEW.sequence>10000 OR NEW.status NOT IN ('ACTIVE','CANCELED')
          OR (NEW.status='CANCELED' AND NEW.correctionId IS NULL)
        BEGIN SELECT RAISE(ABORT,'Invalid source entry'); END""")
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_source_seal BEFORE UPDATE ON purchase_sources
        WHEN OLD.sealed=1 OR NEW.sealed!=1 OR NEW.businessId!=OLD.businessId OR NEW.id!=OLD.id
          OR NEW.sessionId!=OLD.sessionId OR NEW.supplierId!=OLD.supplierId OR NEW.revision!=OLD.revision
          OR NEW.entryCount!=OLD.entryCount OR NEW.hash!=OLD.hash OR NEW.canonical!=OLD.canonical
          OR NEW.names!=OLD.names OR NEW.origin!=OLD.origin OR NEW.dependencyId IS NOT OLD.dependencyId
          OR NEW.entryCount!=(SELECT count(*) FROM purchase_source_entries WHERE businessId=NEW.businessId AND sourceId=NEW.id)
        BEGIN SELECT RAISE(ABORT,'Incomplete or immutable source'); END""")
    for (table in listOf("purchase_sources", "purchase_headers", "purchase_adjustments", "purchase_outbox")) db.execSQL("""CREATE TRIGGER IF NOT EXISTS ${table}_delete
        BEFORE DELETE ON $table BEGIN SELECT RAISE(ABORT,'Retain purchase audit'); END""")
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_price_guard BEFORE INSERT ON purchase_prices
        WHEN NEW.status NOT IN ('PROVISIONAL','FINAL') OR (NEW.rupiahPerKg IS NOT NULL AND typeof(NEW.rupiahPerKg)!='integer')
          OR NEW.rupiahPerKg<0 OR (NEW.status='FINAL' AND NEW.rupiahPerKg IS NULL)
          OR (NEW.rupiahPerKg=0 AND (NEW.zeroConfirmed=0 OR length(trim(NEW.reason))=0))
          OR (NEW.predecessorId IS NOT NULL AND (length(trim(NEW.reason))=0 OR NOT EXISTS(
            SELECT 1 FROM purchase_prices WHERE businessId=NEW.businessId AND id=NEW.predecessorId AND segmentId=NEW.segmentId)))
        BEGIN SELECT RAISE(ABORT,'Invalid price history'); END""")
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_header_guard BEFORE UPDATE ON purchase_headers
        WHEN NEW.businessId!=OLD.businessId OR NEW.id!=OLD.id OR NEW.sessionId!=OLD.sessionId OR NEW.deviceId!=OLD.deviceId
          OR NEW.revision<OLD.revision OR NEW.revision>OLD.revision+1 OR NEW.acceptedRevision<OLD.acceptedRevision
          OR NEW.acceptedRevision>NEW.revision OR (OLD.state='FINALIZED' AND NEW.state!='FINALIZED')
          OR (OLD.state='FINALIZED' AND NEW.sourceId!=OLD.sourceId AND NEW.latestVersionId IS OLD.latestVersionId)
          OR (OLD.state='FINALIZED' AND (NEW.reviewDigest IS NOT OLD.reviewDigest OR NEW.reviewRevision IS NOT OLD.reviewRevision OR NEW.reviewTotal IS NOT OLD.reviewTotal))
        BEGIN SELECT RAISE(ABORT,'Invalid purchase transition'); END""")
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_header_initial BEFORE INSERT ON purchase_headers
        WHEN NEW.state!='DRAFT' OR NEW.revision!=1 OR NEW.acceptedRevision!=0 OR NEW.latestVersionId IS NOT NULL
        BEGIN SELECT RAISE(ABORT,'Purchase must start as draft'); END""")
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_header_version BEFORE UPDATE ON purchase_headers
        WHEN NEW.latestVersionId IS NOT OLD.latestVersionId AND NOT EXISTS(SELECT 1 FROM purchase_versions v
          WHERE v.businessId=NEW.businessId AND v.purchaseId=NEW.id AND v.id=NEW.latestVersionId
            AND v.sourceId=NEW.sourceId AND v.revision=NEW.revision AND v.priorId IS OLD.latestVersionId)
        BEGIN SELECT RAISE(ABORT,'Commercial version required'); END""")
    for (action in listOf("INSERT", "UPDATE")) {
        db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_header_${action.lowercase()} BEFORE $action ON purchase_headers
            WHEN NEW.state NOT IN ('DRAFT','REVIEW','FINALIZED','CANCELED') OR NEW.revision<1 OR NEW.acceptedRevision<0
              OR typeof(NEW.revision)!='integer' OR typeof(NEW.acceptedRevision)!='integer'
              OR (NEW.reviewTotal IS NOT NULL AND (typeof(NEW.reviewTotal)!='integer' OR NEW.reviewTotal<0))
              OR NOT EXISTS(SELECT 1 FROM purchase_sources WHERE businessId=NEW.businessId AND id=NEW.sourceId AND sessionId=NEW.sessionId AND sealed=1)
            BEGIN SELECT RAISE(ABORT,'Invalid purchase source'); END""")
        db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_head_${action.lowercase()} BEFORE $action ON purchase_source_heads
            WHEN NOT EXISTS(SELECT 1 FROM purchase_sources WHERE businessId=NEW.businessId AND id=NEW.sourceId AND sessionId=NEW.sessionId AND revision=NEW.revision AND sealed=1)
            BEGIN SELECT RAISE(ABORT,'Invalid source publication'); END""")
    }
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_head_revision BEFORE UPDATE ON purchase_source_heads
        WHEN NEW.revision<OLD.revision BEGIN SELECT RAISE(ABORT,'Stale source publication'); END""")
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_adjustment_insert BEFORE INSERT ON purchase_adjustments
        WHEN NEW.state!='DRAFT' OR NEW.kind NOT IN ('PRICE','WEIGHING') OR length(trim(NEW.reason))=0
          OR NOT EXISTS(SELECT 1 FROM purchase_headers WHERE businessId=NEW.businessId AND id=NEW.purchaseId AND state='FINALIZED' AND latestVersionId=NEW.baseVersionId)
          OR EXISTS(SELECT 1 FROM purchase_adjustments WHERE businessId=NEW.businessId AND purchaseId=NEW.purchaseId AND state IN ('DRAFT','REVIEW'))
        BEGIN SELECT RAISE(ABORT,'Invalid adjustment'); END""")
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_adjustment_update BEFORE UPDATE ON purchase_adjustments
        WHEN OLD.state IN ('APPLIED','CANCELED') OR NEW.businessId!=OLD.businessId OR NEW.id!=OLD.id OR NEW.purchaseId!=OLD.purchaseId
          OR NEW.sourceId!=OLD.sourceId OR NEW.baseVersionId!=OLD.baseVersionId OR NEW.kind!=OLD.kind OR NEW.reason!=OLD.reason
          OR NEW.state NOT IN ('DRAFT','REVIEW','APPLIED','CANCELED') OR (NEW.state='APPLIED' AND OLD.state!='REVIEW')
        BEGIN SELECT RAISE(ABORT,'Immutable adjustment'); END""")
    for (table in listOf("purchase_selections", "purchase_assignments")) {
        db.execSQL("""CREATE TRIGGER IF NOT EXISTS ${table}_identity BEFORE UPDATE ON $table
            WHEN NEW.businessId!=OLD.businessId OR NEW.contextId!=OLD.contextId
            BEGIN SELECT RAISE(ABORT,'Immutable selection identity'); END""")
        for (action in listOf("INSERT", "UPDATE", "DELETE")) {
            val row = if (action == "DELETE") "OLD" else "NEW"
            db.execSQL("""CREATE TRIGGER IF NOT EXISTS ${table}_guard_${action.lowercase()} BEFORE $action ON $table
                WHEN NOT EXISTS(SELECT 1 FROM purchase_headers WHERE businessId=$row.businessId AND id=$row.contextId AND state IN ('DRAFT','REVIEW'))
                  AND NOT EXISTS(SELECT 1 FROM purchase_adjustments WHERE businessId=$row.businessId AND id=$row.contextId AND state IN ('DRAFT','REVIEW'))
                BEGIN SELECT RAISE(ABORT,'Sealed purchase selection'); END""")
        }
    }
    for (action in listOf("INSERT", "UPDATE")) {
        db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_selection_scope_${action.lowercase()} BEFORE $action ON purchase_selections
            WHEN NOT EXISTS(SELECT 1 FROM purchase_segments WHERE businessId=NEW.businessId AND id=NEW.segmentId AND purchaseId=NEW.purchaseId)
              OR NOT (NEW.contextId=NEW.purchaseId OR EXISTS(SELECT 1 FROM purchase_adjustments WHERE businessId=NEW.businessId AND id=NEW.contextId AND purchaseId=NEW.purchaseId))
              OR (NEW.priceId IS NOT NULL AND NOT EXISTS(SELECT 1 FROM purchase_prices WHERE businessId=NEW.businessId AND id=NEW.priceId AND segmentId=NEW.segmentId))
            BEGIN SELECT RAISE(ABORT,'Invalid selection scope'); END""")
        db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_assignment_scope_${action.lowercase()} BEFORE $action ON purchase_assignments
            WHEN NOT EXISTS(SELECT 1 FROM purchase_selections WHERE businessId=NEW.businessId AND contextId=NEW.contextId AND segmentId=NEW.segmentId)
              OR NOT EXISTS(SELECT 1 FROM purchase_source_entries e JOIN purchase_segments s ON s.businessId=e.businessId
              WHERE e.businessId=NEW.businessId AND e.sourceId=NEW.sourceId AND e.entryId=NEW.entryId AND e.status='ACTIVE'
                AND s.id=NEW.segmentId AND s.commodityId=e.commodityId AND s.gradeId=e.gradeId)
              OR NOT (EXISTS(SELECT 1 FROM purchase_headers WHERE businessId=NEW.businessId AND id=NEW.contextId AND sourceId=NEW.sourceId)
                OR EXISTS(SELECT 1 FROM purchase_adjustments WHERE businessId=NEW.businessId AND id=NEW.contextId AND sourceId=NEW.sourceId))
            BEGIN SELECT RAISE(ABORT,'Invalid assignment'); END""")
    }
    db.execSQL("""CREATE TRIGGER IF NOT EXISTS purchase_outbox_immutable BEFORE UPDATE ON purchase_outbox
        WHEN NEW.queueId!=OLD.queueId OR NEW.businessId!=OLD.businessId OR NEW.purchaseId!=OLD.purchaseId OR NEW.operationId!=OLD.operationId
          OR NEW.revision!=OLD.revision OR NEW.payload!=OLD.payload OR NEW.requestHash!=OLD.requestHash OR NEW.intentHash!=OLD.intentHash
          OR NEW.expectedReceipt!=OLD.expectedReceipt OR NEW.dependencyId IS NOT OLD.dependencyId OR OLD.state='ACKNOWLEDGED'
        BEGIN SELECT RAISE(ABORT,'Queued intent immutable'); END""")
}

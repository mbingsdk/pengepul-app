package id.lame.app.purchase.data

import androidx.room.withTransaction
import id.lame.app.core.local.AppDatabase
import id.lame.app.purchase.*
import id.lame.app.purchase.sync.*
import id.lame.app.weighing.domain.newId
import id.lame.app.weighing.sync.WeighingOperation
import id.lame.app.weighing.sync.weighingJson
import kotlinx.serialization.encodeToString
import retrofit2.HttpException

sealed interface SourceAvailability {
    data class Complete(val source: SourceRow) : SourceAvailability
    data class Missing(val message: String = "Rincian timbangan belum tersimpan lengkap di HP ini. Unduh saat online.") : SourceAvailability
}

class PurchaseSources(private val database: AppDatabase, private val access: PurchaseAccessStore) {
    private val dao = database.purchaseDao()
    suspend fun available(business: String, session: String): SourceAvailability {
        access.require(business)
        val head = dao.sourceHead(business, session) ?: return SourceAvailability.Missing()
        return dao.source(business, head.sourceId)?.let { SourceAvailability.Complete(it) } ?: SourceAvailability.Missing()
    }
    suspend fun download(business: String, session: String, transport: PurchaseTransport): SourceRow {
        val manifest = try {
            access.cache(transport.capabilities(business).also { if (it.businessId != business) throw PurchaseFault("FORBIDDEN") })
            transport.source(business, session)
        } catch (e: HttpException) {
            if (e.code() == 401 || e.code() == 403) dao.blockAccess(business)
            throw e
        }
        if (manifest.businessId != business || manifest.sessionId != session) throw PurchaseFault("INVALID_SOURCE")
        // Network IO completes before the transaction; failed/truncated downloads publish nothing.
        return database.withTransaction { publish(manifest, "REMOTE", null) }
    }
    internal suspend fun publish(manifest: SourceManifest, origin: String, dependency: String?): SourceRow {
        access.require(manifest.businessId)
        if (manifest.hashVersion != "weighing-source-v1") throw PurchaseFault("INVALID_SOURCE")
        val source = PurchaseSource(manifest.businessId, manifest.sessionId, manifest.supplierId, manifest.revision,
            true, manifest.entryCount, manifest.entries)
        if (source.hash != manifest.sourceHash) throw PurchaseFault("INCOMPLETE_SOURCE")
        val existing = dao.sourceRevision(manifest.businessId, manifest.sessionId, manifest.revision)
        val row = if (existing != null) {
            if (existing.hash != source.hash) throw PurchaseFault("SOURCE_CHANGED")
            existing
        } else {
            val fresh = SourceRow(manifest.businessId, newId(), manifest.sessionId, manifest.supplierId,
                source.revision, manifest.entryCount, source.hash, source.canonical,
                purchaseJson.encodeToString(manifest.names), origin, dependency)
            dao.insertSource(fresh)
            dao.insertEntries(source.entries().map { e -> SourceEntryRow(fresh.businessId, fresh.id, e.entryId,
                e.correctionId, e.sequence, e.commodityId, e.gradeId, e.presetId, e.gross, e.tare, e.net, e.status) })
            dao.sealSource(fresh.businessId, fresh.id)
            fresh.copy(sealed = true)
        }
        val head = dao.sourceHead(row.businessId, row.sessionId)
        if (head == null || head.revision <= row.revision) dao.saveSourceHead(SourceHead(row.businessId, row.sessionId, row.id, row.revision))
        return row
    }
    suspend fun copyLocalWeighing(business: String, session: String, dependencyId: String): SourceRow = database.withTransaction {
        access.require(business)
        val weighing = database.weighingDao()
        val workspace = weighing.workspace() ?: throw PurchaseFault("INCOMPLETE_SOURCE")
        val header = weighing.session(business, session) ?: throw PurchaseFault("INCOMPLETE_SOURCE")
        if (workspace.businessId != business || workspace.deviceId != header.deviceId || header.state != "FINALIZED") throw PurchaseFault("INVALID_SOURCE")
        val dependency = weighing.operation(business, dependencyId) ?: throw PurchaseFault("DEPENDENCY_PENDING")
        val operation = weighingJson.decodeFromString<WeighingOperation>(dependency.payload)
        if (dependency.aggregateId != session || operation.sessionId != session || operation.baseRevision + 1 != header.revision ||
            operation.kind !in setOf("session.finalize", "entry.correct") || dependency.state == "CONFLICT") throw PurchaseFault("DEPENDENCY_CONFLICT")
        val originals = weighing.entries(business, session)
        val corrections = weighing.corrections(business, session).groupBy { it.entryId }.mapValues { it.value.maxBy { c -> c.revision } }
        val entries = originals.map { original ->
            val c = corrections[original.id]
            PurchaseEntry(original.id, c?.id, original.sequenceNumber.toLong(), c?.commodityId ?: original.commodityId,
                c?.gradeId ?: original.gradeId, if (c == null) original.presetId else c.presetId,
                c?.grossWeightGrams ?: original.grossWeightGrams, c?.tareWeightGrams ?: original.tareWeightGrams,
                c?.netWeightGrams ?: original.netWeightGrams, c?.status ?: "ACTIVE")
        }
        val source = PurchaseSource(business, session, header.supplierId, header.revision, true, entries.size, entries)
        publish(SourceManifest(business, session, header.supplierId, header.revision, entries.size, source.hash,
            "weighing-source-v1", entries, weighing.catalog(business).map { SourceName(it.id, it.name) }), "LOCAL", dependencyId)
    }
    internal suspend fun domain(row: SourceRow): PurchaseSource {
        if (!row.sealed) throw PurchaseFault("INCOMPLETE_SOURCE")
        val entries = dao.sourceEntries(row.businessId, row.id).map { e -> PurchaseEntry(e.entryId, e.correctionId,
            e.sequence, e.commodityId, e.gradeId, e.presetId, e.gross, e.tare, e.net, e.status) }
        val source = PurchaseSource(row.businessId, row.sessionId, row.supplierId, row.revision, true, row.entryCount, entries)
        if (source.hash != row.hash || source.canonical != row.canonical) throw PurchaseFault("INCOMPLETE_SOURCE")
        return source
    }
}

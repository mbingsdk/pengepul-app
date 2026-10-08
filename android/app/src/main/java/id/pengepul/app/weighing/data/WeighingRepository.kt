package id.pengepul.app.weighing.data

import androidx.room.withTransaction
import id.pengepul.app.core.local.AppDatabase
import id.pengepul.app.weighing.domain.*
import id.pengepul.app.weighing.sync.*
import kotlinx.serialization.encodeToString

class WeighingRepository(private val database: AppDatabase, private val schedule: () -> Unit = {}) {
    val dao = database.weighingDao()
    suspend fun workspace(): Workspace = dao.workspace() ?: throw WeighingProblem("Hubungkan perangkat terlebih dahulu.")
    suspend fun enroll(value: Workspace) = database.withTransaction {
        val current = dao.workspace()
        if (current == null) dao.insertWorkspace(value)
        else if (current != value) throw WeighingProblem("Perangkat sudah terhubung ke usaha lain. Data lokal tetap disimpan.")
    }
    private suspend fun queue(workspace: Workspace, kind: String, entity: String, revision: Long, payload: OperationPayload,
                              session: String = "", operation: String = newId(), at: String = now()) {
        val command = WeighingOperation(operation, workspace.businessId, workspace.deviceId, entity, session, revision, kind, at, payload)
        dao.insertOperation(OutboxOperation(businessId = workspace.businessId, operationId = operation,
            aggregateId = session.ifEmpty { entity }, payload = weighingJson.encodeToString(command)))
    }
    suspend fun saveCatalog(kind: String, name: String, parentId: String? = null, tare: Long = 0,
                            phone: String = "", address: String = "", note: String = "", existingId: String? = null,
                            active: Boolean = true, code: String = "", sortOrder: Int = 0): String {
        val id = database.withTransaction {
            val w = workspace(); val prior = existingId?.let { dao.catalogItem(w.businessId, it) }
            if (existingId != null && prior == null) throw WeighingProblem("Data pilihan tidak ditemukan.")
            if (name.isBlank() || name.length > 160 || phone.length > 40 || address.length > 500 || note.length > 1000 || code.length > 40)
                throw WeighingProblem("Isi nama singkat. Periksa panjang isian tambahan.")
            if (kind !in listOf("SUPPLIER", "COMMODITY", "GRADE", "PRESET") || tare < 0 || (kind != "PRESET" && tare != 0L)) throw WeighingProblem("Jenis data atau tara tidak valid.")
            if (kind == "GRADE") requireCatalog(w.businessId, parentId, "COMMODITY")
            else if (parentId != null) throw WeighingProblem("Induk kategori tidak valid.")
            if (prior != null && (prior.kind != kind || prior.parentId != parentId)) throw WeighingProblem("Jenis data tidak dapat diganti.")
            val id = prior?.id ?: newId(); val at = now()
            val item = CatalogItem(w.businessId, id, kind, name.trim(), parentId, code, phone, address, note, active, sortOrder, tare,
                (prior?.revision ?: 0) + 1, prior?.createdAt ?: at, at)
            dao.saveCatalog(item)
            queue(w, "catalog.save", id, prior?.revision ?: 0, OperationPayload(kind = kind, parentId = parentId, name = item.name,
                code = code, phone = phone, address = address, note = note, active = active, sortOrder = sortOrder, tareWeightGrams = tare), at = at)
            id
        }
        schedule(); return id
    }
    private suspend fun requireCatalog(business: String, id: String?, kind: String): CatalogItem {
        val item = id?.let { dao.catalogItem(business, it) }
        val label = when (kind) { "SUPPLIER" -> "pemasok"; "COMMODITY" -> "komoditas"; "GRADE" -> "kategori"; else -> "wadah" }
        if (item == null || !item.active || item.kind != kind) throw WeighingProblem("Pilih $label yang masih aktif.")
        return item
    }
    private suspend fun validateContext(business: String, commodity: String?, grade: String?, preset: String?): Long {
        requireCatalog(business, commodity, "COMMODITY")
        val category = requireCatalog(business, grade, "GRADE")
        if (category.parentId != commodity) throw WeighingProblem("Kategori tidak sesuai komoditas.")
        return if (preset == null) 0 else requireCatalog(business, preset, "PRESET").tareWeightGrams
    }
    suspend fun createSession(supplier: String, commodity: String, grade: String, preset: String?, expected: Int?, notes: String = ""): String {
        val id = database.withTransaction {
            val w = workspace(); requireCatalog(w.businessId, supplier, "SUPPLIER")
            validateContext(w.businessId, commodity, grade, preset)
            if (expected != null && expected !in 1..MAX_ENTRIES) throw WeighingProblem("Jumlah kemasan harus 1 sampai $MAX_ENTRIES.")
            if (notes.length > 1000) throw WeighingProblem("Catatan terlalu panjang.")
            val id = newId(); val at = now()
            dao.insertSession(WeighingSession(w.businessId, id, supplier, w.userId, w.deviceId, expected,
                startedAt = at, notes = notes, selectedCommodityId = commodity, selectedGradeId = grade, selectedPresetId = preset))
            queue(w, "session.create", id, 0, OperationPayload(supplierId = supplier, expectedCount = expected, notes = notes), at = at)
            id
        }
        schedule(); return id
    }
    private suspend fun session(w: Workspace, id: String): WeighingSession {
        val s = dao.session(w.businessId, id) ?: throw WeighingProblem("Sesi tidak ditemukan.")
        if (s.deviceId != w.deviceId) throw WeighingProblem("Sesi dikerjakan perangkat lain.")
        return s
    }
    suspend fun selectContext(id: String, commodity: String, grade: String, preset: String?) = database.withTransaction {
        val w = workspace(); val s = session(w, id)
        if (s.state !in listOf("DRAFT", "IN_PROGRESS")) throw WeighingProblem("Buka kembali sesi sebelum mengganti pilihan.")
        validateContext(w.businessId, commodity, grade, preset)
        dao.updateSession(s.copy(selectedCommodityId = commodity, selectedGradeId = grade, selectedPresetId = preset))
    }
    suspend fun addEntry(id: String, kilograms: String, operationId: String) {
        val gross = parseKilograms(kilograms)
        database.withTransaction {
            val w = workspace()
            val prior = dao.operation(w.businessId, operationId)
            if (prior != null) {
                val request = weighingJson.decodeFromString<WeighingOperation>(prior.payload)
                if (request.kind != "entry.add" || request.sessionId != id || request.payload.grossWeightGrams != gross) throw WeighingProblem("Permintaan simpan berbeda. Periksa data.")
                return@withTransaction
            }
            val s = session(w, id)
            val existing = dao.entries(w.businessId, id)
            val corrections = dao.corrections(w.businessId, id)
            val state = transition(s.state, "entry.add", totals(effectiveEntries(existing, corrections)).count)
            if (existing.size >= MAX_ENTRIES) throw WeighingProblem("Sesi mencapai batas $MAX_ENTRIES kemasan.")
            val tare = validateContext(w.businessId, s.selectedCommodityId, s.selectedGradeId, s.selectedPresetId)
            val net = netWeight(gross, tare); val at = now()
            val entry = WeighingEntry(w.businessId, newId(), id, (existing.maxOfOrNull { it.sequenceNumber } ?: 0) + 1,
                s.selectedCommodityId!!, s.selectedGradeId!!, s.selectedPresetId, gross, tare, net, w.userId, w.deviceId, at, s.revision + 1)
            totals(effectiveEntries(existing + entry, corrections))
            dao.insertEntry(entry); dao.updateSession(s.copy(state = state, revision = s.revision + 1))
            queue(w, "entry.add", entry.id, s.revision, OperationPayload(sequenceNumber = entry.sequenceNumber,
                commodityId = entry.commodityId, gradeId = entry.gradeId, presetId = entry.presetId,
                grossWeightGrams = gross, tareWeightGrams = tare, netWeightGrams = net), id, operationId, at)
        }
        schedule()
    }
    suspend fun correctEntry(id: String, entryId: String, gross: Long, tare: Long, reason: String, canceled: Boolean,
                             operationId: String = newId(), commodity: String? = null, grade: String? = null, preset: String? = null) {
        database.withTransaction {
            val w = workspace()
            val prior = dao.operation(w.businessId, operationId)
            if (prior != null) {
                val request = weighingJson.decodeFromString<WeighingOperation>(prior.payload)
                val p = request.payload
                if (request.kind != "entry.correct" || request.sessionId != id || p.entryId != entryId ||
                    p.grossWeightGrams != gross || p.tareWeightGrams != tare || p.reason != reason.trim() ||
                    p.status != (if (canceled) "CANCELED" else "ACTIVE") ||
                    (commodity != null && (p.commodityId != commodity || p.gradeId != grade || p.presetId != preset)))
                    throw WeighingProblem("Permintaan koreksi berbeda. Periksa data.")
                return@withTransaction
            }
            val s = session(w, id); val entries = dao.entries(w.businessId, id); val corrections = dao.corrections(w.businessId, id)
            val effective = effectiveEntries(entries, corrections)
            val original = effective.find { it.original.id == entryId } ?: throw WeighingProblem("Kemasan tidak ditemukan.")
            if (reason.isBlank() || reason.length > 500) throw WeighingProblem("Isi alasan koreksi singkat.")
            val state = transition(s.state, "entry.correct", totals(effective).count)
            val commodityId = commodity ?: original.commodityId; val gradeId = grade ?: original.gradeId
            val presetId = if (commodity == null) original.presetId else preset
            validateContext(w.businessId, commodityId, gradeId, presetId)
            val net = netWeight(gross, tare); val at = now()
            val correction = WeighingCorrection(w.businessId, newId(), id, entryId, commodityId, gradeId, presetId,
                gross, tare, net, if (canceled) "CANCELED" else "ACTIVE", reason.trim(), w.userId, w.deviceId, at, s.revision + 1)
            totals(effectiveEntries(entries, corrections + correction))
            dao.insertCorrection(correction); dao.updateSession(s.copy(state = state, revision = s.revision + 1))
            queue(w, "entry.correct", correction.id, s.revision, OperationPayload(entryId = entryId, commodityId = commodityId,
                gradeId = gradeId, presetId = presetId, grossWeightGrams = gross, tareWeightGrams = tare, netWeightGrams = net,
                status = correction.status, reason = correction.reason), id, operationId, at)
        }
        schedule()
    }
    suspend fun changeState(id: String, command: String) {
        database.withTransaction {
            val w = workspace(); val s = session(w, id)
            val count = totals(effectiveEntries(dao.entries(w.businessId, id), dao.corrections(w.businessId, id))).count
            val state = transition(s.state, command, count); val at = now()
            dao.updateSession(s.copy(state = state, revision = s.revision + 1, finalizedAt = if (state == "FINALIZED") at else s.finalizedAt))
            queue(w, command, id, s.revision, OperationPayload(), id, at = at)
        }
        schedule()
    }
}

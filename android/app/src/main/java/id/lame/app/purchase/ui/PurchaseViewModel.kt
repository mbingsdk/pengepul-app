package id.lame.app.purchase.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.room.withTransaction
import id.lame.app.core.AppContainer
import id.lame.app.purchase.PurchaseFault
import id.lame.app.purchase.PurchaseMoney
import id.lame.app.purchase.data.*
import id.lame.app.purchase.sync.*
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.json.*
import retrofit2.HttpException
import java.util.UUID
import java.util.concurrent.atomic.AtomicBoolean

data class PurchaseHomeRow(val id: String, val supplier: String, val state: String, val sync: String, val sourceChanged: Boolean)
data class PurchaseSessionChoice(val id: String, val supplier: String, val revision: Long, val cached: SourceRow? = null, val localDependency: String? = null)
data class PurchaseUiState(val ready: Boolean = false, val business: String? = null, val accessRequired: Boolean = false,
    val purchases: List<PurchaseHomeRow> = emptyList(), val sources: List<PurchaseSessionChoice> = emptyList(),
    val remote: List<JsonObject> = emptyList(), val workspace: PurchaseWorkspace? = null,
    val remoteDetail: JsonObject? = null, val remoteVersions: List<JsonObject> = emptyList(),
    val message: String? = null, val error: String? = null, val busy: Boolean = false)

fun purchaseProblem(code: String): String = when (code) {
    "ACCESS_REQUIRED", "FORBIDDEN", "UNAUTHORIZED" -> "Akses pembelian perlu dihubungkan ulang oleh pemilik/admin. Pekerjaan di HP tetap tersimpan."
    "DEVICE_NOT_OWNER" -> "Pembelian ini dikelola HP lain. Hubungi pengelola untuk pemulihan terawasi; jangan membuat salinan."
    "INCOMPLETE_SOURCE", "INVALID_SOURCE" -> "Rincian timbangan belum tersimpan lengkap. Unduh saat online sebelum membuat pembelian."
    "SOURCE_CHANGED" -> "Timbangan sumber berubah. Unduh dan periksa perbedaannya sebelum melanjutkan."
    "ASSIGNMENT_INCOMPLETE" -> "Masih ada kemasan yang belum masuk segmen harga."
    "PRICE_INCOMPLETE" -> "Lengkapi harga setiap segmen yang berisi kemasan."
    "PROVISIONAL_PRICE" -> "Harga sementara harus disepakati menjadi harga final terlebih dahulu."
    "REVIEW_CHANGED", "STALE_REVISION" -> "Rincian telah berubah. Buka kembali dan periksa ulang sebelum konfirmasi."
    "RECONCILIATION_REQUIRED" -> "Perlu diperiksa bersama pengelola. Data dan antrean asli tetap tersimpan; jangan membuat pembelian pengganti."
    "PURCHASE_ALREADY_EXISTS" -> "Sesi ini sudah memiliki pembelian. Buka pembelian yang ada."
    "AMOUNT_OVERFLOW" -> "Angka melebihi batas yang dapat disimpan. Periksa berat dan harga."
    "INVALID_AMOUNT" -> "Masukkan Rupiah bulat tanpa titik, koma, atau tanda minus."
    "INVALID_RANGE" -> "Pilih nomor kemasan yang tersedia, misalnya 1-10,12."
    "PRICE_REASON" -> "Tuliskan alasan perubahan harga. Harga nol juga memerlukan konfirmasi khusus."
    else -> "Perubahan belum disimpan. Periksa isian dan keadaan pembelian."
}

class PurchaseViewModel(private val container: AppContainer) : ViewModel() {
    private val repository = container.purchaseRepository
    private val dao = repository.dao
    private val reader = PurchaseWorkspaceReader(container.database, repository)
    private val mutable = MutableStateFlow(PurchaseUiState())
    val state = mutable.asStateFlow()
    private val saving = AtomicBoolean(false)
    private val reading = Mutex()
    private var selected: String? = null
    private var discovered = emptyList<PurchaseSessionChoice>()
    init {
        viewModelScope.launch {
            container.database.invalidationTracker.createFlow("purchase_access", "purchase_headers", "purchase_source_heads", "purchase_outbox", "purchase_conflicts", "weighing_sessions", "weighing_outbox")
                .collect { reload() }
        }
        viewModelScope.launch { while (isActive) { delay(30_000); reload() } }
    }
    private suspend fun reload() = reading.withLock {
        val contexts = dao.contexts()
        val b = mutable.value.business ?: container.purchaseCredentials.selectedBusiness()?.takeIf { business -> contexts.any { it.businessId == business } } ?: contexts.firstOrNull()?.businessId
        if (b == null) { mutable.update { it.copy(ready = true) }; return@withLock }
        try {
            repository.access.require(b)
            val sources = dao.availableSources(b)
            val purchases = dao.purchases(b)
            val weighing = container.database.weighingDao()
            val localWorkspace = weighing.workspace()
            val local = if (localWorkspace?.businessId != b) emptyList() else {
                val names = weighing.catalog(b).associate { it.id to it.name }
                val outbox = weighing.outbox(b)
                weighing.sessionsFlow(b).first().filter { it.state == "FINALIZED" && it.deviceId == localWorkspace.deviceId }.mapNotNull { s ->
                    val dependency = outbox.lastOrNull { op ->
                        if (op.aggregateId != s.id || op.state == "CONFLICT") false else {
                            val command = id.lame.app.weighing.sync.weighingJson.decodeFromString<id.lame.app.weighing.sync.WeighingOperation>(op.payload)
                            command.baseRevision + 1 == s.revision && command.kind in setOf("session.finalize", "entry.correct")
                        }
                    }
                    dependency?.let { PurchaseSessionChoice(s.id, names[s.supplierId] ?: "Pemasok", s.revision, localDependency = it.operationId) }
                }
            }
            val rows = purchases.map { p ->
                val source = dao.source(b, p.sourceId)!!
                val names = purchaseJson.decodeFromString<List<SourceName>>(source.names)
                PurchaseHomeRow(p.id, names.find { it.id == source.supplierId }?.name ?: "Pemasok", p.state, p.syncState,
                    dao.sourceHead(b, p.sessionId)?.sourceId != source.id)
            }
            val candidates = (local + discovered + sources.map { s ->
                val names = purchaseJson.decodeFromString<List<SourceName>>(s.names)
                PurchaseSessionChoice(s.sessionId, names.find { it.id == s.supplierId }?.name ?: "Pemasok", s.revision, s)
            }).groupBy { it.id }.values.map { group ->
                val newest = group.maxBy { it.revision }
                newest.copy(cached = sources.find { it.sessionId == newest.id && it.revision == newest.revision }, localDependency = group.find { it.revision == newest.revision && it.localDependency != null }?.localDependency)
            }.filter { choice -> purchases.none { it.sessionId == choice.id } && mutable.value.remote.none { it.text("weighing_session_id") == choice.id } }
            val workspace = selected?.let { reader.read(b, it) }
            mutable.update { it.copy(ready = true, business = b, accessRequired = false, purchases = rows, sources = candidates, workspace = workspace) }
        } catch (e: PurchaseFault) {
            mutable.update { it.copy(ready = true, business = b, accessRequired = e.code in setOf("ACCESS_REQUIRED", "FORBIDDEN"),
                workspace = null, purchases = emptyList(), sources = emptyList(), remote = emptyList(), remoteDetail = null, remoteVersions = emptyList(), error = purchaseProblem(e.code)) }
        }
    }
    private fun action(block: suspend () -> Unit) {
        if (!saving.compareAndSet(false, true)) return
        mutable.update { it.copy(busy = true, error = null, message = null) }
        viewModelScope.launch {
            try { block(); reload() }
            catch (e: CancellationException) { throw e }
            catch (e: PurchaseFault) { mutable.update { it.copy(error = purchaseProblem(e.code)) }; reload() }
            catch (e: HttpException) {
                if (e.code() in listOf(401, 403)) mutable.value.business?.let { dao.blockAccess(it) }
                mutable.update { it.copy(error = if (e.code() in listOf(401, 403)) purchaseProblem("ACCESS_REQUIRED") else "Server belum menerima permintaan. Data di HP tetap tersimpan.") }
                reload()
            }
            catch (_: java.io.IOException) { mutable.update { it.copy(error = "Belum terhubung ke server. Data lengkap yang sudah diunduh tetap bisa digunakan; pengiriman akan dicoba kembali.") } }
            catch (_: Exception) { mutable.update { it.copy(error = "Permintaan belum selesai. Data yang sudah disimpan tetap ada. Buka kembali rincian sebelum mencoba lagi.") } }
            finally { saving.set(false); mutable.update { it.copy(busy = false) } }
        }
    }
    fun dismiss() { mutable.update { it.copy(error = null, message = null) } }
    fun enroll(token: String) = action {
        val business = container.enrollPurchase(token.trim())
        selected = null; discovered = emptyList()
        mutable.update { PurchaseUiState(ready = true, business = business, busy = it.busy) }
    }
    fun selectBusiness(b: String) = action {
        repository.access.require(b)
        selected = null; discovered = emptyList()
        mutable.value = PurchaseUiState(business = b, busy = true)
    }
    fun open(id: String) = action { selected = id; reload() }
    fun home() { selected = null; mutable.update { it.copy(workspace = null, remoteDetail = null, remoteVersions = emptyList()) } }
    fun retry() { container.purchaseWork.enqueue(); mutable.update { it.copy(message = "Pengiriman antrean asli dijadwalkan saat ada jaringan.") } }
    fun discover() = action {
        val b = requireBusiness()
        repository.access.cache(container.purchaseTransport.capabilities(b))
        val auth = container.purchaseCredentials.authorization(b)
        val catalog = mutableMapOf<String, String>()
        var after: String? = null
        do {
            val page = container.weighingApi.catalog(auth, after)
            page.forEach { catalog[it.id] = it.name }
            after = if (page.size == 100) page.last().id else null
        } while (after != null)
        val sessions = mutableListOf<PurchaseSessionChoice>()
        after = null
        do {
            val raw = container.purchaseApi.sessions(auth, after)
            val page = if (raw is JsonArray) raw else JsonArray(emptyList())
            page.map { it.jsonObject }.filter { it.text("state") == "FINALIZED" }.forEach { s ->
                sessions.add(PurchaseSessionChoice(s.text("id"), catalog[s.text("supplier_id")] ?: "Pemasok", s.getValue("revision").jsonPrimitive.long))
            }
            after = if (page.size == 100) page.last().jsonObject.text("id") else null
        } while (after != null)
        val remote = mutableListOf<JsonObject>()
        after = null
        do {
            val raw = container.purchaseApi.list(auth, after)
            val page = if (raw is JsonArray) raw else JsonArray(emptyList())
            remote.addAll(page.map { it.jsonObject })
            after = if (page.size == 100) page.last().jsonObject.text("id") else null
        } while (after != null)
        discovered = sessions.filter { s -> remote.none { it.text("weighing_session_id") == s.id } }
        mutable.update { it.copy(remote = remote, message = "Daftar dari server diperbarui. Unduh rincian sesi sebelum membuat pembelian.") }
    }
    fun download(session: String) = action {
        val b = requireBusiness(); repository.sources.download(b, session, container.purchaseTransport)
        mutable.update { it.copy(message = "Rincian lengkap tersimpan di HP. Pembuatan pembelian tetap memerlukan tindakan Anda.") }
    }
    fun copyLocal(choice: PurchaseSessionChoice) = action {
        repository.sources.copyLocalWeighing(requireBusiness(), choice.id, choice.localDependency ?: throw PurchaseFault("INCOMPLETE_SOURCE"))
        mutable.update { it.copy(message = "Snapshot lengkap disalin. Pengiriman pembelian menunggu operasi timbang sumber diterima.") }
    }
    fun remote(id: String) = action {
        val b = requireBusiness(); repository.access.cache(container.purchaseTransport.capabilities(b))
        val auth = container.purchaseCredentials.authorization(b)
        val detail = container.purchaseApi.detail(auth, id).jsonObject
        var versionId = detail["latest_version_id"]?.jsonPrimitive?.contentOrNull
        val versions = mutableListOf<JsonObject>()
        val seen = mutableSetOf<String>()
        while (versionId != null) {
            if (!seen.add(versionId)) throw PurchaseFault("INVALID_SOURCE")
            val version = container.purchaseApi.version(auth, id, versionId).jsonObject
            versions.add(version)
            versionId = version["prior_version_id"]?.jsonPrimitive?.contentOrNull
        }
        mutable.update { it.copy(remoteDetail = detail, remoteVersions = versions.asReversed()) }
    }
    fun create(source: SourceRow, operation: String) = action {
        val result = repository.createPurchase(requireBusiness(), source.id, operation); selected = result.purchaseId
    }
    private suspend fun requireBusiness(): String = (mutable.value.business ?: throw PurchaseFault("ACCESS_REQUIRED")).also { repository.access.require(it) }
    private fun workspace() = mutable.value.workspace ?: throw PurchaseFault("INCOMPLETE_SOURCE")
    fun groups(operation: String) = action {
        val w = workspace(); val b = requireBusiness()
        // All groups and bounded assignments commit together, even for 10,000 packages.
        container.database.withTransaction {
            var revision = w.purchase.revision
            val assigned = w.lines.flatMap { it.entries }.map { it.entryId }.toSet()
            w.entries.filter { it.status == "ACTIVE" && it.entryId !in assigned }.groupBy { it.commodityId to it.gradeId }.entries.forEachIndexed { index, group ->
                val op = childOperation(operation, "group-$index")
                val result = repository.createSegment(b, w.purchase.id, revision, op, group.key.first, group.key.second, "Kelompok ${w.name(group.key.second)}", w.context)
                revision = result.revision
                group.value.chunked(100).forEachIndexed { batch, entries ->
                    revision = repository.assignPackages(b, w.purchase.id, revision, childOperation(operation, "group-$index-$batch"), result.entityId, entries.map { it.entryId }, w.context).revision
                }
            }
        }
    }
    fun segment(commodity: String, grade: String, label: String, operation: String) = action {
        val w = workspace(); repository.createSegment(requireBusiness(), w.purchase.id, w.purchase.revision, operation, commodity, grade, label.trim(), w.context)
    }
    fun assign(segment: String, range: String, operation: String) = action {
        val w = workspace(); val b = requireBusiness()
        val line = w.lines.single { it.segment.id == segment }
        val ids = packageRange(range, w.entries.filter { it.status == "ACTIVE" && it.commodityId == line.segment.commodityId && it.gradeId == line.segment.gradeId }.associate { it.sequence to it.entryId })
        container.database.withTransaction {
            var revision = w.purchase.revision
            ids.chunked(100).forEachIndexed { index, batch -> revision = repository.assignPackages(b, w.purchase.id, revision, childOperation(operation, "assign-$index"), segment, batch, w.context).revision }
        }
    }
    fun price(segment: String, amount: String, final: Boolean, reason: String, zero: Boolean, operation: String) = action {
        val w = workspace(); val line = w.lines.single { it.segment.id == segment }
        val value = if (amount.isBlank()) null else PurchaseMoney.parse(amount)
        if ((line.price != null && reason.isBlank()) || (value == 0L && (!zero || reason.isBlank()))) throw PurchaseFault("PRICE_REASON")
        repository.setPrice(requireBusiness(), w.purchase.id, w.purchase.revision, operation, segment, if (final) "FINAL" else "PROVISIONAL", value, reason.trim(), zero, w.context)
    }
    fun review(operation: String) = action {
        val w = workspace(); if (w.blocker != null) throw PurchaseFault(w.blocker)
        if (!w.reviewed) repository.review(requireBusiness(), w.purchase.id, w.purchase.revision, operation, w.context)
    }
    fun finalize(operation: String, displayedRevision: Long, displayedDigest: String) = action {
        val w = workspace(); if (w.blocker != null) throw PurchaseFault(w.blocker)
        if (w.purchase.revision != displayedRevision || displayedDigest.isBlank() ||
            (w.adjustment?.reviewDigest ?: w.purchase.reviewDigest) != displayedDigest) throw PurchaseFault("REVIEW_CHANGED")
        val b = requireBusiness()
        if (w.adjustment == null) repository.finalizePurchase(b, w.purchase.id, w.purchase.revision, operation, w.purchase.reviewDigest ?: throw PurchaseFault("REVIEW_CHANGED"))
        else repository.applyAdjustment(b, w.purchase.id, w.purchase.revision, operation, w.adjustment.id, w.adjustment.reviewDigest ?: throw PurchaseFault("REVIEW_CHANGED"))
    }
    fun refresh(operation: String) = action {
        val w = workspace(); repository.refreshSource(requireBusiness(), w.purchase.id, w.purchase.revision, operation, w.head.id, true)
    }
    fun adjustment(reason: String, operation: String) = action {
        val w = workspace(); repository.createAdjustment(requireBusiness(), w.purchase.id, w.purchase.revision, operation, w.head.id,
            if (w.head.id == w.source.id) "PRICE" else "WEIGHING", reason.trim())
    }
    fun cancel(reason: String, operation: String) = action {
        val w = workspace(); val b = requireBusiness()
        if (w.adjustment != null) repository.cancelAdjustment(b, w.purchase.id, w.purchase.revision, operation, w.adjustment.id, reason.trim())
        else if (w.purchase.state == "CANCELED") repository.reopen(b, w.purchase.id, w.purchase.revision, operation, reason.trim())
        else repository.cancel(b, w.purchase.id, w.purchase.revision, operation, reason.trim())
    }
}

internal fun childOperation(operation: String, purpose: String) = UUID.nameUUIDFromBytes("$operation:$purpose".toByteArray()).toString()
internal fun JsonObject.text(key: String) = get(key)?.jsonPrimitive?.contentOrNull.orEmpty()

/** Bounded selection parser; a range never silently includes a different grade or canceled package. */
fun packageRange(input: String, eligible: Map<Long, String>): List<String> {
    if (input.length > 50_000) throw PurchaseFault("INVALID_RANGE")
    val selected = sortedSetOf<Long>()
    input.split(',').forEach { token ->
        val parts = token.trim().split('-')
        val first = parts.firstOrNull()?.toLongOrNull() ?: throw PurchaseFault("INVALID_RANGE")
        val last = if (parts.size == 1) first else parts.getOrNull(1)?.toLongOrNull() ?: throw PurchaseFault("INVALID_RANGE")
        if (parts.size > 2 || first < 1 || last < first || last > 10_000) throw PurchaseFault("INVALID_RANGE")
        for (number in first..last) { if (number !in eligible) throw PurchaseFault("INVALID_RANGE"); selected.add(number) }
    }
    if (selected.isEmpty()) throw PurchaseFault("INVALID_RANGE")
    return selected.map { eligible.getValue(it) }
}

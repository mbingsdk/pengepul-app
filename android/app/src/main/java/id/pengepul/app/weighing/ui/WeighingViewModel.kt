package id.pengepul.app.weighing.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import id.pengepul.app.core.AppContainer
import id.pengepul.app.weighing.data.*
import id.pengepul.app.weighing.domain.*
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*
import java.util.concurrent.atomic.AtomicBoolean

data class FieldState(
    val ready: Boolean = false, val workspace: Workspace? = null, val catalog: List<CatalogItem> = emptyList(),
    val sessions: List<WeighingSession> = emptyList(), val entries: List<WeighingEntry> = emptyList(),
    val corrections: List<WeighingCorrection> = emptyList(), val outbox: List<OutboxOperation> = emptyList(),
) {
    fun entries(id: String) = effectiveEntries(entries.filter { it.sessionId == id }, corrections.filter { it.sessionId == id })
    fun name(id: String?) = catalog.find { it.id == id }?.name ?: "Tanpa wadah"
    val pending get() = outbox.count { it.state == "PENDING" }
    val conflicts get() = outbox.filter { it.state == "CONFLICT" }.map { it.aggregateId }.distinct().size
    val accessRequired get() = outbox.any { it.state == "ACCESS_REQUIRED" }
    fun options(kind: String, parent: String? = null): List<CatalogItem> = catalog.filter { it.active && it.kind == kind && (kind != "GRADE" || it.parentId == parent) }
        .sortedWith(compareByDescending<CatalogItem> { item ->
            when (kind) { "SUPPLIER" -> sessions.indexOfFirst { it.supplierId == item.id }.let { if (it < 0) Int.MIN_VALUE else -it }
                "GRADE" -> entries.count { it.gradeId == item.id }; else -> 0 }
        }.thenBy { it.sortOrder }.thenBy { it.name })
}

@OptIn(ExperimentalCoroutinesApi::class)
class WeighingViewModel(private val container: AppContainer) : ViewModel() {
    private val repository = container.weighingRepository
    val state = repository.dao.workspaceFlow().flatMapLatest { workspace ->
        if (workspace == null) flowOf(FieldState(ready = true))
        else combine(repository.dao.catalogFlow(workspace.businessId), repository.dao.sessionsFlow(workspace.businessId),
            repository.dao.entriesFlow(workspace.businessId), repository.dao.correctionsFlow(workspace.businessId), repository.dao.outboxFlow(workspace.businessId)) {
                catalog, sessions, entries, corrections, outbox -> FieldState(true, workspace, catalog, sessions, entries, corrections, outbox)
        }
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5000), FieldState())
    private val gate = AtomicBoolean(false)
    val busy = MutableStateFlow(false)
    val message = MutableStateFlow<String?>(null)
    val error = MutableStateFlow<String?>(null)
    val savedVersion = MutableStateFlow(0)

    private fun action(block: suspend () -> Unit) {
        if (!gate.compareAndSet(false, true)) return
        busy.value = true; error.value = null
        viewModelScope.launch {
            try { block() }
            catch (e: CancellationException) { throw e }
            catch (e: WeighingProblem) { error.value = e.message }
            catch (_: Exception) { error.value = "Belum berhasil. Data yang sudah tersimpan tetap aman. Silakan coba lagi." }
            finally { busy.value = false; gate.set(false) }
        }
    }
    fun enroll(token: String, done: () -> Unit) = action {
        withContext(Dispatchers.IO) {
            val workspace = container.weighingApi.bootstrap("Bearer " + token.trim())
            repository.enroll(workspace)
            container.deviceCredentials.save(token.trim())
        }
        container.weighingWork.enqueue(); done()
    }
    fun catalog(kind: String, name: String, parent: String?, tareText: String, phone: String, address: String, note: String, done: () -> Unit) = action {
        repository.saveCatalog(kind, name, parent, if (kind == "PRESET" && tareText.isNotBlank()) parseKilograms(tareText) else 0, phone, address, note)
        done()
    }
    fun start(supplier: String, commodity: String, grade: String, preset: String?, expected: String, done: (String) -> Unit) = action {
        val count = if (expected.isBlank()) null else expected.toIntOrNull() ?: throw WeighingProblem("Jumlah kemasan harus angka bulat.")
        done(repository.createSession(supplier, commodity, grade, preset, count))
    }
    fun context(id: String, commodity: String, grade: String, preset: String?, done: () -> Unit) = action {
        repository.selectContext(id, commodity, grade, preset); done()
    }
    fun save(id: String, input: String, operation: String) = action {
        repository.addEntry(id, input, operation)
        message.value = "Data sudah aman di HP"; savedVersion.value++
    }
    fun changeState(id: String, command: String, done: () -> Unit = {}) = action {
        repository.changeState(id, command); done()
    }
    fun undo(id: String) = action {
        val latest = state.value.entries(id).lastOrNull { !it.canceled } ?: throw WeighingProblem("Belum ada kemasan untuk dibatalkan.")
        repository.correctEntry(id, latest.original.id, latest.gross, latest.tare, "Urungkan simpan terakhir", true)
        message.value = "Kemasan terakhir dibatalkan. Riwayat tetap disimpan."
    }
    fun correct(id: String, entry: String, gross: String, tare: String, reason: String, cancel: Boolean, done: () -> Unit,
                commodity: String? = null, grade: String? = null, preset: String? = null) = action {
        repository.correctEntry(id, entry, parseKilograms(gross), parseKilograms(tare), reason, cancel,
            commodity = commodity, grade = grade, preset = preset)
        done()
    }
    fun retrySync() { container.weighingWork.enqueue(); message.value = "Pengiriman dijadwalkan saat ada jaringan." }
}

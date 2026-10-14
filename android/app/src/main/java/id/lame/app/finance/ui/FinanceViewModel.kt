package id.lame.app.finance.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import id.lame.app.finance.*
import id.lame.app.finance.data.*
import id.lame.app.finance.sync.FinanceTransport
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import retrofit2.HttpException
import java.util.concurrent.atomic.AtomicBoolean

data class FinanceUiState(val ready: Boolean = false, val busy: Boolean = false, val business: String? = null,
    val businesses: List<String> = emptyList(), val workspace: FinanceWorkspace? = null, val form: FinanceDraft? = null,
    val route: String = "home", val supplier: String? = null, val error: String? = null, val message: String? = null)

fun financeProblem(code: String): String = when (code) {
    "ACCESS_REQUIRED", "FORBIDDEN", "IDENTITY_CHANGED" -> "Akses keuangan belum tersedia atau sudah berakhir. Hubungi pengelola untuk pemeriksaan; data tersimpan tidak dihapus."
    "FINANCE_INACTIVE" -> "Keuangan usaha belum diaktifkan melalui prosedur yang disetujui. Pencatatan pembayaran dan kasbon belum tersedia."
    "INVALID_AMOUNT", "AMOUNT_OVERFLOW" -> "Masukkan Rupiah bulat positif yang dapat ditampung, tanpa titik atau koma."
    "INVALID_REASON", "INVALID_AMOUNT_OR_REASON" -> "Isi alasan singkat, maksimal 500 byte teks."
    "SOURCE_REQUIRED" -> "Unduh rincian pemasok dan pilih sumber kasbon yang tersedia terlebih dahulu."
    "INSUFFICIENT_ADVANCE_OR_PAYABLE" -> "Nominal melebihi utang atau sisa kasbon yang tersedia. Perbarui rincian dan periksa operasinya."
    "CREDIT_CONFIRMATION_REQUIRED" -> "Konfirmasikan potensi kelebihan pembayaran sebelum menyimpan."
    "DRAFT_CHANGED", "REVIEW_REQUIRED", "OPERATION_REUSED" -> "Draf berubah. Buka kembali catatan yang sama dan periksa sebelum mengonfirmasi."
    else -> "Catatan perlu diperiksa bersama pengelola. Jangan catat ulang transaksi yang sama dengan ID baru."
}
fun financeKind(kind: String) = when (kind) {
    "PAYMENT" -> "Pembayaran"; "ADVANCE" -> "Kasbon baru"; "ADVANCE_APPLICATION" -> "Penggunaan kasbon"
    "PURCHASE_BASE" -> "Pembelian"; "PURCHASE_ADJUSTMENT" -> "Penyesuaian pembelian"; "OPENING" -> "Posisi awal"; else -> kind
}
fun financeStatus(state: String) = when (state) {
    "PENDING" -> "Menunggu pengiriman"; "UNKNOWN" -> "Menunggu kepastian server"
    "ACKNOWLEDGED" -> "Diterima server"; "CONFLICT" -> "Perlu pemeriksaan"; "ACCESS_REQUIRED" -> "Akses diperlukan"; else -> "Tersimpan di perangkat"
}

class FinanceViewModel(private val repository: FinanceRepository, private val transport: FinanceTransport,
    private val enrollToken: suspend (String) -> String) : ViewModel() {
    private val mutable = MutableStateFlow(FinanceUiState())
    val state = mutable.asStateFlow()
    private val mutex = Mutex()
    private val acting = AtomicBoolean(false)
    init { viewModelScope.launch { while (isActive) { mutex.withLock { reload() }; delay(1000) } } }
    private suspend fun reload() {
        val businesses = repository.businesses()
        val b = mutable.value.business ?: businesses.firstOrNull()
        if (b == null) { mutable.update { it.copy(ready = true, businesses = businesses) }; return }
        try {
            val w = repository.workspace(b, mutable.value.supplier)
            mutable.update { it.copy(ready = true, business = b, businesses = businesses, workspace = w,
                form = if (it.form?.operationId == w.draft?.operationId) it.form else w.draft) }
        } catch (e: FinanceFault) {
            mutable.update { it.copy(ready = true, business = b, businesses = businesses, workspace = null, form = null, error = financeProblem(e.code)) }
        }
    }
    private fun action(block: suspend () -> Unit) {
        if (!acting.compareAndSet(false, true)) return
        mutable.update { it.copy(busy = true, error = null, message = null) }
        viewModelScope.launch {
            try { mutex.withLock { block(); reload() } }
            catch (e: CancellationException) { throw e }
            catch (e: FinanceFault) { mutable.update { it.copy(error = financeProblem(e.code)) }; mutex.withLock { reload() } }
            catch (e: HttpException) {
                if (e.code() in setOf(401, 403)) {
                    mutable.update { it.copy(error = financeProblem("ACCESS_REQUIRED")) }
                    mutable.value.business?.let { repository.blockAccess(it) }; mutex.withLock { reload() }
                }
                else mutable.update { it.copy(error = "Permintaan belum selesai. Periksa catatan tersimpan sebelum mencoba lagi.") }
            }
            catch (_: java.io.IOException) { mutable.update { it.copy(error = "Belum terhubung. Saldo terakhir diketahui tetap ditampilkan; catatan tersimpan akan dikirim saat ada jaringan.") } }
            catch (_: Exception) { mutable.update { it.copy(error = "Belum selesai. Buka kembali catatan tersimpan; jangan mengulang transaksi dengan ID baru.") } }
            finally { acting.set(false); mutable.update { it.copy(busy = false) } }
        }
    }
    fun enroll(token: String) = action { val b = enrollToken(token.trim()); mutable.update { FinanceUiState(business = b, busy = true) } }
    fun selectBusiness(b: String) = action { mutable.update { FinanceUiState(business = b, busy = true) } }
    fun navigate(route: String) { if (!mutable.value.busy) mutable.update { it.copy(route = route, supplier = if (route == "home") null else it.supplier, error = null, message = null) } }
    fun open(supplier: String) = action { mutable.update { it.copy(supplier = supplier, route = "detail") } }
    fun refresh() = action {
        val b = mutable.value.business ?: throw FinanceFault("ACCESS_REQUIRED")
        repository.refreshSuppliers(b, transport)
        val w = repository.workspace(b)
        if (w.access.cutover == "ACTIVE" && "finance.read" in w.scopes) {
            val ids = mutable.value.supplier?.let { listOf(it) } ?: w.suppliers.map { it.id }
            for (id in ids) repository.refresh(b, id, transport)
        }
        mutable.update { it.copy(message = "Pembaruan selesai. Saldo tetap merupakan informasi terakhir yang diunduh.") }
    }
    fun begin(kind: String) = action {
        val s = mutable.value
        val d = repository.beginDraft(s.business ?: throw FinanceFault("ACCESS_REQUIRED"), s.supplier ?: throw FinanceFault("SOURCE_REQUIRED"), kind)
        mutable.update { it.copy(form = d, route = "form", supplier = d.supplierId) }
    }
    fun resume() = action { val d = repository.workspace(mutable.value.business!!).draft ?: return@action; mutable.update { it.copy(form = d, supplier = d.supplierId, route = "form") } }
    fun edit(value: FinanceDraft) {
        if (mutable.value.busy || value.stage == "SAVED") return
        val next = value.copy(stage = "EDIT", creditConfirmed = false)
        mutable.update { it.copy(form = next, error = null) }
        viewModelScope.launch { mutex.withLock { try { repository.editDraft(next) } catch (e: FinanceFault) { mutable.update { it.copy(error = financeProblem(e.code)) } } } }
    }
    fun review() = action {
        val d = mutable.value.form ?: throw FinanceFault("DRAFT_CHANGED")
        repository.editDraft(d); repository.reviewDraft(d.businessId, d.operationId)
        mutable.update { it.copy(form = d.copy(stage = "REVIEW", creditConfirmed = false)) }
    }
    fun confirm(creditConfirmed: Boolean) = action {
        val d = mutable.value.form ?: throw FinanceFault("DRAFT_CHANGED")
        repository.confirmDraft(d, creditConfirmed)
        mutable.update { it.copy(form = d.copy(stage = "SAVED"), message = "Tersimpan di perangkat. Penerimaan server ditentukan oleh receipt yang cocok.") }
    }
    fun closeDraft() = action {
        mutable.value.form?.let { repository.closeDraft(it.businessId, it.operationId) }
        mutable.update { it.copy(form = null, route = "detail") }
    }
    fun retry() { repository.retry(); mutable.update { it.copy(message = "Antrean asli dijadwalkan ulang. ID operasi tetap sama.") } }
}

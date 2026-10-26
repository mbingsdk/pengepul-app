package id.lame.app.documents

import android.graphics.Bitmap
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*

data class DocumentState(val busy: Boolean = false, val bitmap: Bitmap? = null, val page: Int = 0,
    val pages: Int = 0, val digest: String? = null, val error: String? = null, val message: String? = null,
    val printing: Boolean = false)

class DocumentViewModel(val ref: DocumentRef, private val repository: DocumentRepository,
    private val saved: SavedStateHandle) : ViewModel() {
    private val mutable = MutableStateFlow(DocumentState(page = saved["page"] ?: 0))
    val state = mutable.asStateFlow()
    private var document: AuthorizedDocument? = null
    private var task: Job? = null
    private var display: Job? = null
    private var access: DocumentGrant? = null
    private var exporting = false
    private var watching: Job? = null
    private fun watchAccess() {
        if (watching != null) return
        watching = viewModelScope.launch {
            repository.access.watch(ref).collect { current ->
                if (current == null || access != null && access != current) {
                    task?.cancel(); display?.cancel(); discard()
                    mutable.value = DocumentState(page = mutable.value.page, error = "ACCESS_REQUIRED")
                }
                access = current
            }
        }
    }
    fun reload() {
        watchAccess()
        if (mutable.value.busy || exporting) return
        task?.cancel(); display?.cancel(); discard()
        mutable.update { it.copy(busy = true, error = null) }
        task = viewModelScope.launch {
            try {
                val d = repository.fetch(ref)
                document = d
                showPage(mutable.value.page)
            } catch (e: CancellationException) { throw e }
            catch (e: Exception) { fail(e) }
            finally { if (!exporting) mutable.update { it.copy(busy = false) } }
        }
    }
    private suspend fun showPage(n: Int) {
        val d = document ?: return
        repository.validate(d)
        val (bitmap, pages) = renderDocumentPage(d.file, n)
        try { repository.validate(d) } catch (e: Exception) { bitmap.recycle(); throw e }
        val page = n.coerceIn(0, pages - 1)
        saved["page"] = page
        mutable.update { it.copy(busy = false, bitmap = bitmap, page = page, pages = pages, digest = d.digest, error = null) }
    }
    fun page(n: Int) {
        if (mutable.value.busy || n !in 0 until mutable.value.pages) return
        display?.cancel()
        mutable.update { it.copy(busy = true) }
        display = viewModelScope.launch {
            try { showPage(n) } catch (e: CancellationException) { throw e }
            catch (e: Exception) { fail(e) } finally { if (!exporting) mutable.update { it.copy(busy = false) } }
        }
    }
    fun export(handoff: DocumentHandoff = DocumentHandoff.EXTERNAL, action: suspend (AuthorizedDocument) -> Unit) {
        watchAccess()
        // A SAF result can arrive while ON_RESUME starts a refresh. The explicit
        // export wins; never silently discard the user's chosen destination.
        if (exporting || handoff == DocumentHandoff.PRINT && mutable.value.printing) return
        exporting = true
        task?.cancel(); display?.cancel()
        mutable.update { it.copy(busy = true, error = null, message = null) }
        task = viewModelScope.launch {
            var fresh: AuthorizedDocument? = null
            try {
                fresh = repository.fetch(ref)
                repository.validate(fresh)
                action(fresh)
                mutable.update { it.copy(message = handoff.message) }
            } catch (e: CancellationException) { throw e }
            catch (e: Exception) { fail(e) }
            finally { fresh?.file?.delete(); exporting = false; mutable.update { it.copy(busy = false) } }
        }
    }
    fun printStarted() { mutable.update { it.copy(printing = true) } }
    fun printEnded(error: String?) { mutable.update { it.copy(printing = false, error = error, message = if (error == null) it.message else null) } }
    fun background() {
        // A chooser/export may still be active; it is bound to a fresh grant.
        if (!exporting) task?.cancel()
        display?.cancel()
        discard()
        mutable.update { it.copy(bitmap = null, digest = null, pages = 0, busy = exporting) }
    }
    private fun discard() { document?.file?.delete(); document = null }
    private fun fail(e: Exception) {
        discard()
        mutable.update { it.copy(bitmap = null, pages = 0, digest = null, error = (e as? DocumentFault)?.code ?: "INVALID_RESPONSE") }
    }
    override fun onCleared() { discard() }
}

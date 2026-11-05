package id.lame.app.owner

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.*

data class OwnerUiState(val ready: Boolean = false, val busy: Boolean = false, val identities: List<OwnerIdentity> = emptyList(),
    val identity: OwnerIdentity? = null, val view: OwnerView = OwnerView(), val source: String? = null, val code: String? = null,
    val permittedSections: Set<String> = emptySet())
class OwnerViewModel(private val repo: OwnerRepository, private val boundIdentity: OwnerIdentity? = null): ViewModel() {
    private val mutable = MutableStateFlow(OwnerUiState())
    val state = mutable.asStateFlow()
    private var watching: Job? = null
    private var refreshing: Job? = null
    private var generation = 0
    init { viewModelScope.launch {
        val ids = repo.identities().filter { boundIdentity == null || it == boundIdentity }
        mutable.value = OwnerUiState(ready=true,identities=ids)
        ids.firstOrNull()?.let(::select)
    } }
    fun select(i: OwnerIdentity) {
        if(i !in mutable.value.identities) return
        generation++; watching?.cancel(); refreshing?.cancel()
        mutable.update { it.copy(identity=i,view=OwnerView(),source=null,code=null,busy=false,permittedSections=emptySet()) }
        val selectedGeneration = generation
        watching = viewModelScope.launch { repo.watch(i).collect { v ->
            // Invalidation can only display Room's complete snapshot, never merge sections.
            val permitted = repo.permittedSections(i)
            if(selectedGeneration == generation) mutable.update { it.copy(view=v,permittedSections=permitted) }
        } }
        refresh()
    }
    fun resume() { mutable.value.identity?.let(::select) }
    fun refresh() {
        if(refreshing?.isActive == true) return
        val i = mutable.value.identity ?: return; val g = generation
        mutable.update { it.copy(busy=true) }
        refreshing = viewModelScope.launch {
            try { val v = repo.refresh(i); if(g == generation) mutable.update { it.copy(view=v) } }
            finally { if(g == generation) mutable.update { it.copy(busy=false) } }
        }
    }
    fun filter(source: String? = null, code: String? = null) {
        if(source != null && source !in setOf("PURCHASE","SALE") || code != null && code !in ownerCodes) return
        mutable.update { it.copy(source=source,code=code) }
    }
    // An already-open module owns its own data/access checks. Refreshing a
    // capability invalidates the overview snapshot, not a still-valid grant.
    fun canRemain(section: String, identity: OwnerIdentity): Boolean =
        identity == mutable.value.identity && section in mutable.value.permittedSections
    fun canOpen(section: String, row: OwnerRow? = null, identity: OwnerIdentity? = mutable.value.identity): Boolean {
        if(identity == null || identity != mutable.value.identity) return false
        val s = mutable.value.view.overview?.sections?.get(section) ?: return false
        return s.status == "AVAILABLE" && (row == null || s.rows?.any { it.id == row.id && it.kind == row.kind } == true)
    }
}

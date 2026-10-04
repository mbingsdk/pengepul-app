package id.pengepul.app.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import id.pengepul.app.core.InstallationRepository
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

data class FoundationState(val initialized: Boolean = false)

class FoundationViewModel(repository: InstallationRepository) : ViewModel() {
    val state = repository.installation.map { FoundationState(initialized = it != null) }
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), FoundationState())

    init { viewModelScope.launch { repository.initialize() } }
}

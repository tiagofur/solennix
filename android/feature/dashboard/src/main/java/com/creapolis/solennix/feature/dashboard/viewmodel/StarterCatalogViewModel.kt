package com.creapolis.solennix.feature.dashboard.viewmodel

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.creapolis.solennix.core.data.repository.OnboardingRepository
import com.creapolis.solennix.core.data.repository.ProductRepository
import com.creapolis.solennix.core.model.StarterCatalogsResponse
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

data class StarterCatalogUiState(
    val response: StarterCatalogsResponse? = null,
    val selected: String? = null,
    val isApplying: Boolean = false,
    val loadFailed: Boolean = false
)

enum class StarterCatalogResult { APPLIED, FAILED }

/**
 * Drives the "¿A qué te dedicas?" picker and the quick-quote step of the
 * onboarding checklist (parity with web `StarterCatalogPicker` / iOS
 * `StarterCatalogPickerView`).
 */
@HiltViewModel
class StarterCatalogViewModel @Inject constructor(
    private val onboardingRepository: OnboardingRepository,
    private val productRepository: ProductRepository
) : ViewModel() {

    private val _uiState = MutableStateFlow(StarterCatalogUiState())
    val uiState: StateFlow<StarterCatalogUiState> = _uiState.asStateFlow()

    private val _results = MutableSharedFlow<StarterCatalogResult>(extraBufferCapacity = 1)
    val results: SharedFlow<StarterCatalogResult> = _results.asSharedFlow()

    val quickQuoteDone: StateFlow<Boolean> = onboardingRepository.quickQuoteDone
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), false)

    fun load() {
        if (_uiState.value.response != null) return
        viewModelScope.launch {
            runCatching { onboardingRepository.getStarterCatalogs() }
                .onSuccess { response -> _uiState.update { it.copy(response = response, loadFailed = false) } }
                // Optional helper: on failure the checklist still offers the manual product step.
                .onFailure { _uiState.update { it.copy(loadFailed = true) } }
        }
    }

    fun select(vertical: String) {
        _uiState.update { it.copy(selected = vertical) }
    }

    fun apply() {
        val vertical = _uiState.value.selected ?: return
        if (_uiState.value.isApplying) return
        _uiState.update { it.copy(isApplying = true) }
        viewModelScope.launch {
            val result = runCatching { onboardingRepository.applyStarterCatalog(vertical) }
            if (result.isSuccess) {
                // Pull the new products into Room so `hasProducts` flips and the
                // picker disappears. Best effort: the catalog already exists server-side.
                runCatching { productRepository.syncProducts() }
            }
            _uiState.update { it.copy(isApplying = false) }
            _results.emit(if (result.isSuccess) StarterCatalogResult.APPLIED else StarterCatalogResult.FAILED)
        }
    }
}

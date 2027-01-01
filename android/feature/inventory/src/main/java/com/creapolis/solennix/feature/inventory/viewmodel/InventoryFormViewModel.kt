package com.creapolis.solennix.feature.inventory.viewmodel

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.creapolis.solennix.core.data.plan.LimitCheckResult
import com.creapolis.solennix.core.data.plan.PlanLimitsManager
import com.creapolis.solennix.core.data.repository.InventoryRepository
import com.creapolis.solennix.core.model.InventoryItem
import com.creapolis.solennix.core.model.InventoryType
import com.creapolis.solennix.core.model.Plan
import com.creapolis.solennix.core.model.extensions.DecimalInput
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.feature.inventory.InventoryStrings
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import java.util.UUID
import javax.inject.Inject

@HiltViewModel
class InventoryFormViewModel @Inject constructor(
    private val inventoryRepository: InventoryRepository,
    private val planLimitsManager: PlanLimitsManager,
    private val authManager: AuthManager,
    savedStateHandle: SavedStateHandle
) : ViewModel() {

    private val itemId: String? = savedStateHandle["itemId"]

    /** The same in every attempt to save this form, so a repeated one does not create another record. */
    private val newItemId = UUID.randomUUID().toString()

    private val originalState = mutableStateOf<InventoryItem?>(null)

    var ingredientName by mutableStateOf("")
    var currentStock by mutableStateOf("")
    var minimumStock by mutableStateOf("")
    var unit by mutableStateOf("")
    var unitCost by mutableStateOf("")
    var type by mutableStateOf(InventoryType.INGREDIENT)

    var isLoading by mutableStateOf(false)
    var isSaving by mutableStateOf(false)
    var saveSuccess by mutableStateOf(false)
    var errorMessage by mutableStateOf<String?>(null)

    var limitCheckResult by mutableStateOf<LimitCheckResult?>(null)
        private set

    val isLimitReached: Boolean
        get() = limitCheckResult is LimitCheckResult.LimitReached

    /**
     * True while the plan-limit check is in flight OR failed. Save is blocked until we
     * know for sure the user is under their cap — fail-closed, not fail-open (issue #849).
     */
    val isLimitCheckBlocked: Boolean
        get() = limitCheckResult == null || limitCheckResult is LimitCheckResult.Error

    val isFormValid: Boolean
        get() = ingredientName.isNotBlank() && DecimalInput.parse(currentStock) != null && DecimalInput.parse(minimumStock) != null && unit.isNotBlank()

    val isDirty: Boolean
        get() = originalState.value?.let { original ->
            original.ingredientName != ingredientName ||
            original.currentStock != DecimalInput.parse(currentStock) ||
            original.minimumStock != DecimalInput.parse(minimumStock) ||
            original.unit != unit ||
            original.unitCost != DecimalInput.parse(unitCost) ||
            original.type != type
        } ?: (ingredientName.isNotBlank() || currentStock.isNotBlank() || minimumStock.isNotBlank() || unit.isNotBlank() || unitCost.isNotBlank())

    init {
        if (itemId != null) {
            loadItem(itemId)
        } else {
            checkPlanLimit()
        }
    }

    private fun checkPlanLimit() {
        viewModelScope.launch {
            try {
                val plan = authManager.currentUser.value?.plan ?: Plan.BASIC
                val limits = planLimitsManager.getLimits(plan)
                val inventoryCount = inventoryRepository.getInventoryItems().first().size
                limitCheckResult = when {
                    inventoryCount >= limits.totalInventory -> LimitCheckResult.LimitReached(
                        feature = "inventory",
                        current = inventoryCount,
                        limit = limits.totalInventory,
                        message = InventoryStrings.limitReached(limits.totalInventory)
                    )
                    inventoryCount >= limits.totalInventory - 3 -> LimitCheckResult.NearLimit(
                        feature = "inventory",
                        current = inventoryCount,
                        limit = limits.totalInventory,
                        remaining = limits.totalInventory - inventoryCount
                    )
                    else -> LimitCheckResult.Allowed
                }
            } catch (_: Exception) {
                // Fail-closed: block save until the check succeeds. Previously this was
                // fail-open (limitCheckResult stayed null → save enabled), letting free-tier
                // users bypass the cap on network/DB errors (#849).
                limitCheckResult = LimitCheckResult.Error
            }
        }
    }

    private fun loadItem(id: String) {
        viewModelScope.launch {
            isLoading = true
            try {
                try {
                    inventoryRepository.syncInventory()
                } catch (_: Exception) {}

                val item = inventoryRepository.getInventoryItem(id)
                if (item != null) {
                    ingredientName = item.ingredientName
                    currentStock = DecimalInput.text(item.currentStock, maxFractionDigits = 6).ifEmpty { "0" }
                    minimumStock = DecimalInput.text(item.minimumStock, maxFractionDigits = 6).ifEmpty { "0" }
                    unit = item.unit
                    unitCost = item.unitCost?.let { cost -> DecimalInput.text(cost, maxFractionDigits = 6).ifEmpty { "0" } } ?: ""
                    type = item.type
                    originalState.value = item.copy()
                }
            } catch (e: Exception) {
                errorMessage = InventoryStrings.loadItemError(e.message)
            } finally {
                isLoading = false
            }
        }
    }

    fun saveItem() {
        if (!isFormValid) return

        viewModelScope.launch {
            isSaving = true
            errorMessage = null
            try {
                val item = InventoryItem(
                    id = itemId ?: newItemId,
                    userId = "", // Managed by backend
                    ingredientName = ingredientName,
                    currentStock = DecimalInput.parse(currentStock) ?: return@launch,
                    minimumStock = DecimalInput.parse(minimumStock) ?: return@launch,
                    unit = unit,
                    unitCost = DecimalInput.parse(unitCost),
                    lastUpdated = "", // Handled by backend
                    type = type
                )

                if (itemId != null) {
                    inventoryRepository.updateInventoryItem(item)
                } else {
                    inventoryRepository.createInventoryItem(item)
                }
                saveSuccess = true
            } catch (e: Exception) {
                errorMessage = InventoryStrings.saveItemError(e.message)
            } finally {
                isSaving = false
            }
        }
    }
}

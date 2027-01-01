package com.creapolis.solennix.feature.products.viewmodel

import android.content.Context
import android.net.Uri
import android.provider.OpenableColumns
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.creapolis.solennix.core.data.plan.LimitCheckResult
import com.creapolis.solennix.core.data.plan.PlanLimitsManager
import com.creapolis.solennix.core.data.repository.InventoryRepository
import com.creapolis.solennix.core.data.repository.ProductRepository
import com.creapolis.solennix.core.data.repository.StaffTeamRepository
import com.creapolis.solennix.core.model.InventoryItem
import com.creapolis.solennix.core.model.InventoryType
import com.creapolis.solennix.core.model.Plan
import com.creapolis.solennix.core.model.Product
import com.creapolis.solennix.core.model.ProductIngredient
import com.creapolis.solennix.core.model.StaffTeam
import com.creapolis.solennix.core.model.extensions.DecimalInput
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.SolennixException
import com.creapolis.solennix.core.network.get
import com.creapolis.solennix.core.network.post
import com.creapolis.solennix.core.network.put
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.Endpoints
import com.creapolis.solennix.core.data.util.ImageCompressor
import com.creapolis.solennix.feature.products.ProductStrings
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.util.UUID
import javax.inject.Inject

data class RecipeItem(
    val id: String = UUID.randomUUID().toString(),
    var inventoryId: String = "",
    var quantityRequired: Double = 1.0,
    var inventoryName: String? = null,
    var unit: String? = null,
    var unitCost: Double? = null,
    /** Not editable here, but the save replaces the whole list, so both must be sent back. */
    val capacity: Double? = null,
    val bringToEvent: Boolean? = null,
    val type: InventoryType = InventoryType.INGREDIENT
)

@HiltViewModel
class ProductFormViewModel @Inject constructor(
    private val productRepository: ProductRepository,
    private val inventoryRepository: InventoryRepository,
    private val staffTeamRepository: StaffTeamRepository,
    private val apiService: ApiService,
    private val planLimitsManager: PlanLimitsManager,
    private val authManager: AuthManager,
    savedStateHandle: SavedStateHandle
) : ViewModel() {

    private val productId: String? = savedStateHandle["productId"]

    /** The same in every attempt to save this form, so a repeated one does not create another record. */
    private val newProductId = UUID.randomUUID().toString()

    /** Set once the product is created, in case its recipe has to be saved again. */
    private var createdProductId: String? = null

    // Plan limit check
    var limitCheckResult by mutableStateOf<LimitCheckResult?>(null)
        private set
    val isLimitReached: Boolean
        get() = limitCheckResult is LimitCheckResult.LimitReached

    var name by mutableStateOf("")
    var category by mutableStateOf("")
    var basePrice by mutableStateOf("")
    var imageUrl by mutableStateOf("")
    var isActive by mutableStateOf(true)
    /** Show this product on the organizer public profile. New products default
     *  to visible; no plan cap applies. */
    var showOnPublicProfile by mutableStateOf(true)
    /** Highlight this service (sorts first on the public profile). Orthogonal to
     *  showOnPublicProfile (visibility vs. hierarchy). No plan cap. */
    var isFeatured by mutableStateOf(false)

    // Ola 3 — equipo opcional. Al agregar el producto a un evento, el cliente
    // expande los miembros en asignaciones de staff.
    var staffTeamId by mutableStateOf<String?>(null)
    var availableTeams by mutableStateOf<List<StaffTeam>>(emptyList())
        private set

    // Recipe items
    val ingredients = mutableStateListOf<RecipeItem>()
    val equipment = mutableStateListOf<RecipeItem>()
    val supplies = mutableStateListOf<RecipeItem>()

    /** The save replaces the whole stored recipe, so an edit may only send it once it has loaded. */
    var isRecipeLoaded by mutableStateOf(productId == null)
        private set
    var isRecipeLoading by mutableStateOf(false)
        private set
    private var isProductLoaded = false

    // Inventory items for pickers
    var allInventoryItems by mutableStateOf<List<InventoryItem>>(emptyList())
        private set
    val ingredientInventoryItems: List<InventoryItem>
        get() = allInventoryItems.filter { it.type == InventoryType.INGREDIENT }
    val equipmentInventoryItems: List<InventoryItem>
        get() = allInventoryItems.filter { it.type == InventoryType.EQUIPMENT }
    val supplyInventoryItems: List<InventoryItem>
        get() = allInventoryItems.filter { it.type == InventoryType.SUPPLY }

    // Categories
    var existingCategories by mutableStateOf<List<String>>(emptyList())
        private set

    var isLoading by mutableStateOf(false)
    var isSaving by mutableStateOf(false)
    var isUploadingImage by mutableStateOf(false)
    var saveSuccess by mutableStateOf(false)
    var errorMessage by mutableStateOf<String?>(null)
    var planLimitMessage by mutableStateOf<String?>(null)

    val isFormValid: Boolean
        get() = name.isNotBlank() && category.isNotBlank() && DecimalInput.parse(basePrice) != null

    init {
        loadData()
    }

    private fun loadData() {
        viewModelScope.launch {
            isLoading = true
            try {
                // Sync inventory from network (non-blocking: use cache if sync fails)
                try {
                    inventoryRepository.syncInventory()
                } catch (_: Exception) {
                    // Sync failed (e.g. expired token), fall back to cached data
                }
                allInventoryItems = inventoryRepository.getInventoryItems().first()

                // Prefer network-synced products for Free public-profile cap accuracy.
                try {
                    productRepository.syncProducts()
                } catch (_: Exception) { }

                // Load existing categories from products
                val products = productRepository.getProducts().first()
                existingCategories = products.map { it.category }.distinct().sorted()

                // Load staff teams for the optional "Equipo asociado" dropdown.
                // Non-blocking: si falla, el dropdown queda vacío y la feature
                // se degrada a "Sin equipo" sin romper el form.
                try {
                    availableTeams = staffTeamRepository.listTeams()
                        .sortedBy { it.name.lowercase() }
                } catch (_: Exception) {
                    availableTeams = emptyList()
                }

                if (productId != null) {
                    loadProduct(productId)
                } else {
                    val plan = authManager.currentUser.value?.plan ?: Plan.BASIC
                    limitCheckResult = planLimitsManager.canCreateProduct(plan)
                }
            } catch (e: Exception) {
                errorMessage = ProductStrings.loadDataError(e.message)
            } finally {
                isLoading = false
            }
        }
    }

    private suspend fun loadProduct(id: String) {
        try {
            // Sync from network first so the form is never pre-filled from stale cache.
            // If the sync fails (e.g. offline), fall back to the local cache silently.
            try {
                productRepository.syncProducts()
            } catch (_: Exception) { }

            val product = productRepository.getProduct(id)
            if (product != null) {
                name = product.name
                category = product.category
                basePrice = DecimalInput.text(product.basePrice).ifEmpty { "0" }
                imageUrl = product.imageUrl ?: ""
                isActive = product.isActive
                showOnPublicProfile = product.showOnPublicProfile
                isFeatured = product.isFeatured
                staffTeamId = product.staffTeamId
                isProductLoaded = true
            }
        } catch (e: Exception) {
            errorMessage = ProductStrings.loadProductError(e.message)
            return
        }
        loadRecipe(id)
    }

    /** Retries what failed to load without touching fields the user may have edited meanwhile. */
    fun retryRecipeLoad() {
        val id = productId ?: return
        if (isRecipeLoaded || isRecipeLoading) return
        errorMessage = null
        isRecipeLoading = true
        viewModelScope.launch {
            try {
                if (isProductLoaded) loadRecipe(id) else loadProduct(id)
            } finally {
                isRecipeLoading = false
            }
        }
    }

    private suspend fun loadRecipe(id: String) {
        try {
            val productIngredients = productRepository.getProductIngredients(id)
            ingredients.clear()
            equipment.clear()
            supplies.clear()

            for (pi in productIngredients) {
                val item = RecipeItem(
                    id = pi.id ?: UUID.randomUUID().toString(),
                    inventoryId = pi.inventoryId,
                    quantityRequired = pi.quantityRequired,
                    inventoryName = pi.ingredientName,
                    unit = pi.unit,
                    unitCost = pi.unitCost,
                    capacity = pi.capacity,
                    bringToEvent = pi.bringToEvent,
                    type = pi.type ?: InventoryType.INGREDIENT
                )
                when (item.type) {
                    InventoryType.INGREDIENT -> ingredients.add(item)
                    InventoryType.EQUIPMENT -> equipment.add(item)
                    InventoryType.SUPPLY -> supplies.add(item)
                }
            }
            isRecipeLoaded = true
        } catch (_: Exception) {
            // isRecipeLoaded stays false: the form offers a retry and the save skips the recipe.
        }
    }

    // Recipe management
    fun addIngredient() { ingredients.add(RecipeItem(type = InventoryType.INGREDIENT)) }
    fun addEquipment() { equipment.add(RecipeItem(type = InventoryType.EQUIPMENT)) }
    fun addSupply() { supplies.add(RecipeItem(type = InventoryType.SUPPLY)) }

    fun removeIngredient(index: Int) { if (index in ingredients.indices) ingredients.removeAt(index) }
    fun removeEquipment(index: Int) { if (index in equipment.indices) equipment.removeAt(index) }
    fun removeSupply(index: Int) { if (index in supplies.indices) supplies.removeAt(index) }

    fun updateRecipeInventory(list: MutableList<RecipeItem>, index: Int, inventoryId: String) {
        if (index !in list.indices) return
        val inv = allInventoryItems.find { it.id == inventoryId }
        list[index] = list[index].copy(
            inventoryId = inventoryId,
            inventoryName = inv?.ingredientName,
            unit = inv?.unit,
            unitCost = inv?.unitCost
        )
    }

    fun updateRecipeQuantity(list: MutableList<RecipeItem>, index: Int, quantity: Double) {
        if (index !in list.indices) return
        list[index] = list[index].copy(quantityRequired = quantity)
    }

    fun saveProduct() {
        if (!isFormValid) return

        viewModelScope.launch {
            isSaving = true
            errorMessage = null
            try {
                val savedId = productId ?: createdProductId
                val product = Product(
                    id = savedId ?: newProductId,
                    userId = null,
                    name = name,
                    category = category,
                    basePrice = DecimalInput.parse(basePrice) ?: 0.0,
                    recipe = null,
                    imageUrl = imageUrl.takeIf { it.isNotBlank() },
                    isActive = isActive,
                    showOnPublicProfile = showOnPublicProfile,
                    isFeatured = isFeatured,
                    staffTeamId = staffTeamId,
                    createdAt = null,
                    updatedAt = null
                )

                val savedProduct = if (savedId != null) {
                    productRepository.updateProduct(product)
                } else {
                    productRepository.createProduct(product).also { createdProductId = it.id }
                }

                // Save ingredients
                val allRecipeItems = ingredients + equipment + supplies
                val validItems = allRecipeItems.filter { it.inventoryId.isNotBlank() }

                if (isRecipeLoaded && (validItems.isNotEmpty() || savedId != null)) {
                    val ingredientBodies = validItems.map { item ->
                        ProductIngredient(
                            id = null,
                            productId = savedProduct.id,
                            inventoryId = item.inventoryId,
                            quantityRequired = item.quantityRequired,
                            capacity = item.capacity,
                            bringToEvent = item.bringToEvent,
                            createdAt = null
                        )
                    }
                    productRepository.updateProductIngredients(savedProduct.id, ingredientBodies)
                }

                saveSuccess = true
            } catch (e: SolennixException.PlanLimitExceeded) {
                planLimitMessage = e.message
            } catch (e: Exception) {
                errorMessage = ProductStrings.saveProductError(e.message)
            } finally {
                isSaving = false
            }
        }
    }

    fun uploadImage(context: Context, uri: Uri) {
        viewModelScope.launch {
            isUploadingImage = true
            errorMessage = null
            try {
                val contentResolver = context.contentResolver
                val mimeType = contentResolver.getType(uri) ?: "image/jpeg"
                val fileName = getFileName(context, uri) ?: "product_image.jpg"
                val inputStream = contentResolver.openInputStream(uri)
                val bytes = inputStream?.readBytes()
                inputStream?.close()

                if (bytes != null) {
                    // Compress image in a background thread
                    val compressedBytes = withContext(Dispatchers.Default) {
                        ImageCompressor.compress(bytes)
                    }

                    val response = apiService.upload(
                        Endpoints.UPLOAD_IMAGE,
                        compressedBytes,
                        fileName,
                        mimeType
                    )
                    imageUrl = response.url
                } else {
                    errorMessage = ProductStrings.imageReadError
                }
            } catch (e: Exception) {
                errorMessage = ProductStrings.imageUploadError(e.message)
            } finally {
                isUploadingImage = false
            }
        }
    }

    private fun getFileName(context: Context, uri: Uri): String? {
        var name: String? = null
        val cursor = context.contentResolver.query(uri, null, null, null, null)
        cursor?.use {
            if (it.moveToFirst()) {
                val index = it.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                if (index >= 0) {
                    name = it.getString(index)
                }
            }
        }
        return name
    }

    val isDirty: Boolean
        get() = name.isNotBlank() ||
                category.isNotBlank() ||
                basePrice.isNotBlank() ||
                imageUrl.isNotBlank() ||
                ingredients.isNotEmpty() ||
                equipment.isNotEmpty() ||
                supplies.isNotEmpty() ||
                staffTeamId != null
}

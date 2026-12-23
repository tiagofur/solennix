package com.creapolis.solennix.feature.products.viewmodel

import androidx.lifecycle.SavedStateHandle
import com.creapolis.solennix.core.data.repository.InventoryRepository
import com.creapolis.solennix.core.data.repository.ProductRepository
import com.creapolis.solennix.core.data.repository.StaffTeamRepository
import com.creapolis.solennix.core.model.InventoryType
import com.creapolis.solennix.core.model.Product
import com.creapolis.solennix.core.model.ProductIngredient
import io.mockk.coEvery
import io.mockk.coVerify
import io.mockk.every
import io.mockk.mockk
import io.mockk.slot
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

@OptIn(ExperimentalCoroutinesApi::class)
class ProductFormViewModelTest {

    private val product = Product(id = "p1", name = "Taco Bar", category = "Buffet", basePrice = 120.0)

    private val storedIngredients = listOf(
        ingredient("flour", InventoryType.INGREDIENT, quantity = 2.5, bringToEvent = true),
        ingredient("salt", InventoryType.INGREDIENT, quantity = 1.0, bringToEvent = false),
        ingredient("grill", InventoryType.EQUIPMENT, quantity = 1.0, capacity = 50.0, bringToEvent = false),
        ingredient("napkins", InventoryType.SUPPLY, quantity = 3.0, bringToEvent = true)
    )

    private val productRepository = mockk<ProductRepository>()

    @BeforeEach
    fun setUp() {
        Dispatchers.setMain(StandardTestDispatcher())
        every { productRepository.getProducts() } returns flowOf(listOf(product))
        coEvery { productRepository.syncProducts() } returns Unit
        coEvery { productRepository.getProduct("p1") } returns product
        coEvery { productRepository.getProductIngredients("p1") } returns storedIngredients
        coEvery { productRepository.updateProduct(any()) } returns product
        coEvery { productRepository.updateProductIngredients(any(), any()) } returns Unit
    }

    @AfterEach
    fun tearDown() {
        Dispatchers.resetMain()
    }

    @Test
    fun `saving an unchanged product keeps capacity and bring to event`() = runTest {
        val vm = editViewModel()
        advanceUntilIdle()

        vm.saveProduct()
        advanceUntilIdle()

        assertTrue(vm.saveSuccess)
        assertEquals(
            storedIngredients.map { it.savedFields() },
            savedIngredients().map { it.savedFields() }
        )
    }

    @Test
    fun `changing a quantity keeps capacity and bring to event`() = runTest {
        val vm = editViewModel()
        advanceUntilIdle()

        vm.updateRecipeQuantity(vm.equipment, 0, 2.0)
        vm.updateRecipeQuantity(vm.supplies, 0, 5.0)
        vm.saveProduct()
        advanceUntilIdle()

        val saved = savedIngredients().associateBy { it.inventoryId }
        assertEquals(listOf("grill", 2.0, 50.0, false), saved.getValue("grill").savedFields())
        assertEquals(listOf("napkins", 5.0, null, true), saved.getValue("napkins").savedFields())
    }

    private fun savedIngredients(): List<ProductIngredient> {
        val saved = slot<List<ProductIngredient>>()
        coVerify(exactly = 1) { productRepository.updateProductIngredients("p1", capture(saved)) }
        return saved.captured
    }

    private fun ProductIngredient.savedFields(): List<Any?> =
        listOf(inventoryId, quantityRequired, capacity, bringToEvent)

    private fun ingredient(
        inventoryId: String,
        type: InventoryType,
        quantity: Double,
        capacity: Double? = null,
        bringToEvent: Boolean
    ) = ProductIngredient(
        id = "pi-$inventoryId",
        productId = "p1",
        inventoryId = inventoryId,
        quantityRequired = quantity,
        capacity = capacity,
        bringToEvent = bringToEvent,
        type = type
    )

    private fun editViewModel(): ProductFormViewModel {
        val inventoryRepository = mockk<InventoryRepository>()
        coEvery { inventoryRepository.syncInventory() } returns Unit
        every { inventoryRepository.getInventoryItems() } returns flowOf(emptyList())
        val staffTeamRepository = mockk<StaffTeamRepository>()
        coEvery { staffTeamRepository.listTeams() } returns emptyList()

        return ProductFormViewModel(
            productRepository = productRepository,
            inventoryRepository = inventoryRepository,
            staffTeamRepository = staffTeamRepository,
            apiService = mockk(relaxed = true),
            planLimitsManager = mockk(relaxed = true),
            authManager = mockk(relaxed = true),
            savedStateHandle = SavedStateHandle(mapOf("productId" to "p1"))
        )
    }
}

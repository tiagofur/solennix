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
import java.io.IOException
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
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

/** The ingredients update replaces the whole recipe, so it must never run on a recipe that did not load. */
@OptIn(ExperimentalCoroutinesApi::class)
class ProductFormRecipeLoadTest {

    private val product = Product(id = "p1", name = "Taco Bar", category = "Buffet", basePrice = 120.0)
    private val flour = ProductIngredient(
        id = "pi-flour",
        productId = "p1",
        inventoryId = "flour",
        quantityRequired = 2.5,
        type = InventoryType.INGREDIENT
    )

    private val productRepository = mockk<ProductRepository>()

    @BeforeEach
    fun setUp() {
        Dispatchers.setMain(StandardTestDispatcher())
        every { productRepository.getProducts() } returns flowOf(listOf(product))
        coEvery { productRepository.syncProducts() } returns Unit
        coEvery { productRepository.getProduct("p1") } returns product
        coEvery { productRepository.getProductIngredients("p1") } returns listOf(flour)
        coEvery { productRepository.updateProduct(any()) } returns product
        coEvery { productRepository.updateProductIngredients(any(), any()) } returns Unit
    }

    @AfterEach
    fun tearDown() {
        Dispatchers.resetMain()
    }

    @Test
    fun `saving after a failed ingredients load keeps the stored recipe`() = runTest {
        coEvery { productRepository.getProductIngredients("p1") } throws IOException("offline")
        val vm = editViewModel()
        advanceUntilIdle()

        vm.basePrice = "150"
        vm.saveProduct()
        advanceUntilIdle()

        assertTrue(vm.saveSuccess)
        coVerify(exactly = 1) { productRepository.updateProduct(match { it.basePrice == 150.0 }) }
        coVerify(exactly = 0) { productRepository.updateProductIngredients(any(), any()) }
    }

    @Test
    fun `retry loads the recipe and keeps the edited fields`() = runTest {
        coEvery { productRepository.getProductIngredients("p1") } throws IOException("offline") andThen listOf(flour)
        val vm = editViewModel()
        advanceUntilIdle()
        assertFalse(vm.isRecipeLoaded)

        vm.basePrice = "150"
        vm.retryRecipeLoad()
        advanceUntilIdle()

        assertTrue(vm.isRecipeLoaded)
        assertFalse(vm.isRecipeLoading)
        assertEquals("150", vm.basePrice)

        vm.saveProduct()
        advanceUntilIdle()
        coVerify(exactly = 1) {
            productRepository.updateProductIngredients("p1", match { it.single().inventoryId == "flour" })
        }
    }

    @Test
    fun `a failed retry still keeps the stored recipe`() = runTest {
        coEvery { productRepository.getProductIngredients("p1") } throws IOException("offline")
        val vm = editViewModel()
        advanceUntilIdle()

        vm.retryRecipeLoad()
        advanceUntilIdle()
        assertFalse(vm.isRecipeLoaded)
        assertFalse(vm.isRecipeLoading)

        vm.saveProduct()
        advanceUntilIdle()
        coVerify(exactly = 0) { productRepository.updateProductIngredients(any(), any()) }
    }

    @Test
    fun `removing every ingredient still saves an empty recipe`() = runTest {
        val vm = editViewModel()
        advanceUntilIdle()

        vm.removeIngredient(0)
        vm.saveProduct()
        advanceUntilIdle()

        assertTrue(vm.saveSuccess)
        coVerify(exactly = 1) { productRepository.updateProductIngredients("p1", emptyList()) }
    }

    @Test
    fun `saving again after the recipe failed updates the product already created`() = runTest {
        coEvery { productRepository.createProduct(any()) } returns product
        coEvery { productRepository.updateProductIngredients(any(), any()) } throws IOException("offline") andThen Unit
        val vm = editViewModel(productId = null)
        advanceUntilIdle()
        vm.name = "Taco Bar"
        vm.category = "Buffet"
        vm.basePrice = "120"
        vm.ingredients.add(RecipeItem(inventoryId = "flour", quantityRequired = 1.0))

        vm.saveProduct()
        advanceUntilIdle()
        assertFalse(vm.saveSuccess)
        vm.saveProduct()
        advanceUntilIdle()

        assertTrue(vm.saveSuccess)
        coVerify(exactly = 1) { productRepository.createProduct(any()) }
        coVerify(exactly = 1) { productRepository.updateProduct(match { it.id == "p1" }) }
    }

    private fun editViewModel(productId: String? = "p1"): ProductFormViewModel {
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
            savedStateHandle = SavedStateHandle(mapOf("productId" to productId))
        )
    }
}

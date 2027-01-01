package com.creapolis.solennix.feature.inventory.viewmodel

import org.junit.jupiter.api.Assertions.assertTrue
import java.io.IOException
import androidx.lifecycle.SavedStateHandle
import com.creapolis.solennix.core.data.repository.InventoryRepository
import com.creapolis.solennix.core.model.InventoryItem
import com.creapolis.solennix.core.model.InventoryType
import io.mockk.coEvery
import io.mockk.mockk
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

@OptIn(ExperimentalCoroutinesApi::class)
class InventoryFormViewModelTest {

    @BeforeEach
    fun setUp() = Dispatchers.setMain(StandardTestDispatcher())

    @AfterEach
    fun tearDown() = Dispatchers.resetMain()

    @Test
    fun `opening an item does not round its stock`() = runTest {
        val repository = mockk<InventoryRepository>(relaxed = true)
        coEvery { repository.getInventoryItem("saffron") } returns InventoryItem(
            id = "saffron", userId = "u1", ingredientName = "Azafrán", currentStock = 0.125,
            minimumStock = 0.0, unit = "kg", unitCost = 1500.5, lastUpdated = "", type = InventoryType.INGREDIENT
        )

        val vm = InventoryFormViewModel(
            repository, mockk(relaxed = true), mockk(relaxed = true),
            SavedStateHandle(mapOf("itemId" to "saffron"))
        )
        advanceUntilIdle()

        assertEquals("0.125", vm.currentStock)
        assertEquals("0", vm.minimumStock)
        assertEquals("1500.5", vm.unitCost)
        assertFalse(vm.isDirty)
    }

    @Test
    fun `saving again after a failure is the same record`() = runTest {
        val repository = mockk<InventoryRepository>(relaxed = true)
        val sent = mutableListOf<InventoryItem>()
        coEvery { repository.createInventoryItem(capture(sent)) } throws IOException("lost")
        val vm = InventoryFormViewModel(repository, mockk(relaxed = true), mockk(relaxed = true), SavedStateHandle())
        vm.ingredientName = "Sal"
        vm.currentStock = "1"
        vm.minimumStock = "1"
        vm.unit = "kg"

        repeat(2) { vm.saveItem(); advanceUntilIdle() }

        assertEquals(2, sent.size)
        assertEquals(1, sent.map { it.id }.toSet().size)
        assertTrue(sent.first().id.isNotBlank())
    }
}

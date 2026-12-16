package com.creapolis.solennix.feature.dashboard.viewmodel

import app.cash.turbine.test
import com.creapolis.solennix.core.data.repository.OnboardingRepository
import com.creapolis.solennix.core.data.repository.ProductRepository
import com.creapolis.solennix.core.model.AppliedStarterCatalog
import com.creapolis.solennix.core.model.StarterCatalog
import com.creapolis.solennix.core.model.StarterCatalogsResponse
import io.mockk.coEvery
import io.mockk.coVerify
import io.mockk.every
import io.mockk.mockk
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

@OptIn(ExperimentalCoroutinesApi::class)
class StarterCatalogViewModelTest {

    private val onboardingRepository = mockk<OnboardingRepository>(relaxed = true)
    private val productRepository = mockk<ProductRepository>(relaxed = true)
    private val dispatcher = StandardTestDispatcher()

    private val catalogs = StarterCatalogsResponse(
        currency = "MXN",
        pricesIncluded = true,
        catalogs = listOf(StarterCatalog("catering", "Banquetes", "Menús", emptyList()))
    )

    @BeforeEach
    fun setUp() {
        Dispatchers.setMain(dispatcher)
        every { onboardingRepository.quickQuoteDone } returns flowOf(false)
    }

    @AfterEach
    fun tearDown() {
        Dispatchers.resetMain()
    }

    private fun vm() = StarterCatalogViewModel(onboardingRepository, productRepository)

    @Test
    fun `load fills catalogs and only fetches once`() = runTest(dispatcher) {
        coEvery { onboardingRepository.getStarterCatalogs() } returns catalogs
        val vm = vm()
        vm.load(); advanceUntilIdle()
        vm.load(); advanceUntilIdle()

        assertEquals(catalogs, vm.uiState.value.response)
        coVerify(exactly = 1) { onboardingRepository.getStarterCatalogs() }
    }

    @Test
    fun `load failure is flagged without crashing`() = runTest(dispatcher) {
        coEvery { onboardingRepository.getStarterCatalogs() } throws RuntimeException("offline")
        val vm = vm()
        vm.load(); advanceUntilIdle()

        assertTrue(vm.uiState.value.loadFailed)
    }

    @Test
    fun `apply without selection does nothing`() = runTest(dispatcher) {
        val vm = vm()
        vm.apply(); advanceUntilIdle()

        coVerify(exactly = 0) { onboardingRepository.applyStarterCatalog(any()) }
    }

    @Test
    fun `apply creates catalog, syncs products and reports success`() = runTest(dispatcher) {
        coEvery { onboardingRepository.applyStarterCatalog("catering") } returns AppliedStarterCatalog("catering")
        val vm = vm()
        vm.select("catering")

        vm.results.test {
            vm.apply()
            assertEquals(StarterCatalogResult.APPLIED, awaitItem())
        }
        advanceUntilIdle()
        coVerify { productRepository.syncProducts() }
        assertFalse(vm.uiState.value.isApplying)
    }

    @Test
    fun `apply failure reports error and skips sync`() = runTest(dispatcher) {
        coEvery { onboardingRepository.applyStarterCatalog(any()) } throws RuntimeException("409")
        val vm = vm()
        vm.select("general")

        vm.results.test {
            vm.apply()
            assertEquals(StarterCatalogResult.FAILED, awaitItem())
        }
        coVerify(exactly = 0) { productRepository.syncProducts() }
    }
}

package com.creapolis.solennix.core.data.repository

import com.creapolis.solennix.core.model.ProductEvent
import com.creapolis.solennix.core.model.ProductEventRequest
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.Endpoints
import io.mockk.coEvery
import io.mockk.coVerify
import io.mockk.mockk
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

@OptIn(ExperimentalCoroutinesApi::class)
class ProductEventRepositoryTest {

    private val apiService = mockk<ApiService>()

    @Test
    fun `track posts the backend wire name`() = runTest {
        coEvery { apiService.postBytes(any(), any()) } returns ByteArray(0)
        val scope = TestScope(StandardTestDispatcher(testScheduler))

        ProductEventRepository(apiService, scope).track(ProductEvent.PORTAL_LINK_SHARED)
        scope.advanceUntilIdle()

        coVerify { apiService.postBytes(Endpoints.ANALYTICS_EVENTS, ProductEventRequest("portal_link_shared")) }
    }

    @Test
    fun `track swallows network failures`() = runTest {
        coEvery { apiService.postBytes(any(), any()) } throws IllegalStateException("offline")
        val scope = TestScope(StandardTestDispatcher(testScheduler))

        ProductEventRepository(apiService, scope).track(ProductEvent.QUICK_QUOTE_EXPORTED)
        scope.advanceUntilIdle()

        coVerify(exactly = 1) { apiService.postBytes(any(), any()) }
    }

    @Test
    fun `wire names match the backend allowlist`() {
        assertEquals(
            listOf("quick_quote_exported", "quote_shared", "portal_link_shared"),
            ProductEvent.entries.map { it.wireName },
        )
    }
}

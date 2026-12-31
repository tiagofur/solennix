package com.creapolis.solennix.feature.settings.viewmodel

import android.content.Context
import com.creapolis.solennix.core.model.User
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.get
import com.creapolis.solennix.core.network.put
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
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

@OptIn(ExperimentalCoroutinesApi::class)
class BusinessSettingsViewModelTest {

    private val apiService = mockk<ApiService>()
    private val account = User(id = "u1", email = "ana@example.com", name = "Ana", preferredLanguage = "en")

    @BeforeEach
    fun setUp() = Dispatchers.setMain(StandardTestDispatcher())

    @AfterEach
    fun tearDown() = Dispatchers.resetMain()

    @Test
    fun `document language follows the account until chosen`() {
        assertEquals("en", account.documentLanguageCode)
        assertEquals("es", account.copy(preferredLanguage = "fr").documentLanguageCode)
        assertEquals("es", account.copy(preferredLanguage = null).documentLanguageCode)
        assertEquals("es", account.copy(documentLanguage = "es").documentLanguageCode)
        assertEquals("en", account.copy(preferredLanguage = "es", documentLanguage = "en").documentLanguageCode)
    }

    @Test
    fun `document language is sent only when it changes`() = runTest {
        val sent = mutableListOf<Any>()
        coEvery { apiService.get<User>(any()) } returns account
        coEvery { apiService.put<User>(any(), capture(sent)) } answers {
            account.copy(documentLanguage = (sent.last() as BusinessSettingsPayload).documentLanguage)
        }
        val viewModel = BusinessSettingsViewModel(mockk<Context>(relaxed = true), mockk<AuthManager>(relaxed = true), apiService)
        advanceUntilIdle()
        assertEquals("en", viewModel.documentLanguage)

        viewModel.saveBusinessSettings()
        advanceUntilIdle()
        assertNull((sent.last() as BusinessSettingsPayload).documentLanguage)

        viewModel.documentLanguage = "es"
        viewModel.saveBusinessSettings()
        advanceUntilIdle()
        assertEquals("es", (sent.last() as BusinessSettingsPayload).documentLanguage)
    }
}

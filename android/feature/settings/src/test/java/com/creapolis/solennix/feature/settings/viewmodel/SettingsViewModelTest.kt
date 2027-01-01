package com.creapolis.solennix.feature.settings.viewmodel

import android.content.Context
import androidx.lifecycle.ViewModelStore
import com.creapolis.solennix.core.data.repository.SettingsRepository
import com.creapolis.solennix.core.model.ThemeConfig
import com.creapolis.solennix.core.model.User
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.Endpoints
import com.creapolis.solennix.feature.settings.billing.BillingManager
import io.mockk.coEvery
import io.mockk.coVerify
import io.mockk.every
import io.mockk.mockk
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

@OptIn(ExperimentalCoroutinesApi::class)
class SettingsViewModelTest {

    private val dispatcher = StandardTestDispatcher()
    private val authManager = mockk<AuthManager>(relaxed = true)
    private val billingManager = mockk<BillingManager>(relaxed = true)
    private val settingsRepository = mockk<SettingsRepository>(relaxed = true)
    private val apiService = mockk<ApiService>()
    private val context = mockk<Context>(relaxed = true)

    @BeforeEach
    fun setUp() {
        Dispatchers.setMain(dispatcher)
        every { settingsRepository.themeConfig } returns MutableStateFlow(ThemeConfig.SYSTEM_DEFAULT)
        every { authManager.currentUser } returns MutableStateFlow(
            User(
                id = "u1",
                email = "ana@example.com",
                name = "Ana",
                preferredLanguage = "es"
            )
        )
    }

    @AfterEach
    fun tearDown() {
        Dispatchers.resetMain()
    }

    private fun createViewModel() = SettingsViewModel(
        authManager = authManager,
        billingManager = billingManager,
        settingsRepository = settingsRepository,
        apiService = apiService,
        context = context
    )

    @Test
    fun `update theme persists configuration`() = runTest {
        createViewModel().updateTheme(ThemeConfig.DARK)
        advanceUntilIdle()

        coVerify(exactly = 1) { settingsRepository.setThemeConfig(ThemeConfig.DARK) }
    }

    @Test
    fun `logout signs out`() = runTest {
        createViewModel().logout()
        advanceUntilIdle()

        coVerify(exactly = 1) { authManager.logout() }
    }

    @Test
    fun `leaving the screen after deleting the account still signs out`() = runTest {
        coEvery { apiService.delete(Endpoints.DELETE_ACCOUNT) } returns mockk()
        val viewModel = createViewModel()
        val screen = ViewModelStore().apply { put("settings", viewModel) }
        viewModel.confirmDeletionConsent.value = true

        viewModel.deleteOwnAccount()
        runCurrent()
        coVerify(exactly = 0) { authManager.logout(any()) }
        screen.clear()
        advanceUntilIdle()

        coVerify(exactly = 1) { authManager.logout(accountDeleted = true) }
    }
}

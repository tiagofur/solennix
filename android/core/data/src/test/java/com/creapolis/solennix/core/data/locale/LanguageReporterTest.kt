package com.creapolis.solennix.core.data.locale

import com.creapolis.solennix.core.model.User
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.put
import android.util.Log
import io.mockk.CapturingSlot
import io.mockk.coEvery
import io.mockk.coVerify
import io.mockk.every
import io.mockk.mockk
import io.mockk.mockkStatic
import io.mockk.slot
import io.mockk.unmockkStatic
import io.mockk.verify
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test
import java.time.Instant

class LanguageReporterTest {

    private val mockStore = mockk<LanguageReportStoring>(relaxed = true)
    private val mockAuthManager = mockk<AuthManager>(relaxed = true)
    private val mockApiService = mockk<ApiService>(relaxed = true)

    private lateinit var reporter: LanguageReporter

    @BeforeEach
    fun setUp() {
        mockkStatic(Log::class)
        every { Log.e(any(), any(), any()) } returns 0
        every { Log.e(any(), any()) } returns 0

        reporter = LanguageReporter(
            store = mockStore,
            authManager = mockAuthManager,
            apiService = mockApiService
        )
    }

    @AfterEach
    fun tearDown() {
        unmockkStatic(Log::class)
    }

    private fun user(createdAt: String, currency: String = "MXN") = User(
        id = "1", email = "test@example.com", name = "Test",
        createdAt = createdAt, defaultCurrency = currency
    )

    private fun given(language: String, lastLanguage: String?, currency: String, user: User) {
        reporter.nowProvider = { Instant.parse("2026-12-22T18:00:00Z") }
        reporter.currentLanguageProvider = { language }
        reporter.currentCurrencyProvider = { currency }
        every { mockStore.getLastReportedLanguage() } returns lastLanguage
        every { mockStore.getCurrencySuggestedUserId() } returns null
        every { mockAuthManager.currentUser } returns MutableStateFlow(user)
    }

    private fun captureBody(): CapturingSlot<Any> {
        val body = slot<Any>()
        coEvery { mockApiService.put<User>(any(), capture(body)) } returns oldAccount
        return body
    }

    private val oldAccount = user("2025-01-10T12:00:00Z")
    private val newAccount = user("2026-12-22T17:58:00.123456Z")

    @Test
    fun `does nothing when the language was already reported`() = runTest {
        given("en", lastLanguage = "en", currency = "USD", user = oldAccount)

        assertFalse(reporter.reportIfNeeded())

        coVerify(exactly = 0) { mockApiService.put<User>(any(), any()) }
    }

    @Test
    fun `changing the phone language never changes the account currency`() = runTest {
        given("en", lastLanguage = "es", currency = "USD", user = oldAccount)
        val body = captureBody()

        assertTrue(reporter.reportIfNeeded())

        assertFalse(body.captured.toString().contains("USD"), body.captured.toString())
        verify(exactly = 1) { mockStore.setLastReportedLanguage("en") }
        verify(exactly = 0) { mockStore.setCurrencySuggestedUserId(any()) }
    }

    @Test
    fun `suggests the phone currency once for a new account`() = runTest {
        given("es", lastLanguage = "es", currency = "COP", user = newAccount)
        val body = captureBody()

        assertTrue(reporter.reportIfNeeded())
        assertTrue(body.captured.toString().contains("COP"), body.captured.toString())
        verify(exactly = 1) { mockStore.setCurrencySuggestedUserId("1") }

        every { mockStore.getCurrencySuggestedUserId() } returns "1"
        assertFalse(reporter.reportIfNeeded())
    }

    @Test
    fun `keeps the currency a new account already chose`() = runTest {
        given("es", lastLanguage = "es", currency = "USD", user = newAccount.copy(defaultCurrency = "COP"))

        assertFalse(reporter.reportIfNeeded())
    }

    @Test
    fun `a failed report is retried next time`() = runTest {
        given("en", lastLanguage = "es", currency = "USD", user = oldAccount)
        coEvery { mockApiService.put<User>(any(), any()) } throws RuntimeException("Network Error")

        assertFalse(reporter.reportIfNeeded())

        coVerify(exactly = 0) { mockAuthManager.storeUser(any()) }
        verify(exactly = 0) { mockStore.setLastReportedLanguage(any()) }
    }
}

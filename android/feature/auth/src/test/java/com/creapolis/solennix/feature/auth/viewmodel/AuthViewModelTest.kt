package com.creapolis.solennix.feature.auth.viewmodel

import android.content.Context
import com.creapolis.solennix.core.model.ApiError
import com.creapolis.solennix.core.model.AuthResponse
import com.creapolis.solennix.core.model.Plan
import com.creapolis.solennix.core.model.TokenPair
import com.creapolis.solennix.core.model.User
import com.creapolis.solennix.core.model.extensions.isValidEmail
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.Endpoints
import com.creapolis.solennix.core.network.SolennixException
import com.creapolis.solennix.feature.auth.R
import io.mockk.coEvery
import io.mockk.coVerify
import io.mockk.every
import io.mockk.mockk
import io.mockk.mockkStatic
import io.mockk.unmockkAll
import io.mockk.verify
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNotNull
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

/**
 * Flow tests for [AuthViewModel] — covers the critical auth paths that
 * [AuthViewModelValidationTest] does not: login/register success and failure,
 * error mapping for each ApiError variant, and the 403 verification branch.
 */
class AuthViewModelTest {

    private data class Fixture(
        val viewModel: AuthViewModel,
        val apiService: ApiService,
        val authManager: AuthManager,
        val appContext: Context
    )

    private val dispatcher = StandardTestDispatcher()

    private val fakeUser = User(
        id = "user-1",
        email = "tiago@example.com",
        name = "Tiago",
        plan = Plan.BASIC
    )

    private val fakeAuthResponse = AuthResponse(
        user = fakeUser,
        tokens = TokenPair(accessToken = "access-abc", refreshToken = "refresh-xyz")
    )

    @BeforeEach
    fun setUp() {
        Dispatchers.setMain(dispatcher)
        // isValidEmail is mocked so the form validators accept test inputs
        // without matching the real regex.
        mockkStatic("com.creapolis.solennix.core.model.extensions.StringValidationKt")
        every { any<String>().isValidEmail() } answers { firstArg<String>().contains("@") }
        // Stub android.util.Log so JVM unit tests don't crash on the unmocked SDK.
        mockkStatic(android.util.Log::class)
        every { android.util.Log.w(any(), any<String>()) } returns 0
        every { android.util.Log.w(any(), any<String>(), any()) } returns 0
        every { android.util.Log.d(any(), any<String>()) } returns 0
        every { android.util.Log.e(any(), any<String>()) } returns 0
        every { android.util.Log.e(any(), any<String>(), any()) } returns 0
    }

    @AfterEach
    fun tearDown() {
        Dispatchers.resetMain()
        unmockkAll()
    }

    private fun createFixture(): Fixture {
        val appContext = mockk<Context>(relaxed = true)
        val authManager = mockk<AuthManager>(relaxed = true)
        val apiService = mockk<ApiService>(relaxed = true)

        every { authManager.authState } returns MutableStateFlow(AuthManager.AuthState.Unknown)
        // Return the resource id as a string so assertions can match specific messages.
        every { appContext.getString(any()) } answers {
            "res:${firstArg<Int>()}"
        }
        every { appContext.getString(any(), *anyVararg()) } answers {
            "res:${firstArg<Int>()}"
        }

        val viewModel = AuthViewModel(
            appContext = appContext,
            authManager = authManager,
            apiService = apiService
        )
        viewModel.loginEmail = "tiago@example.com"
        viewModel.loginPassword = "Secret123!"

        return Fixture(viewModel, apiService, authManager, appContext)
    }

    @Test
    fun `login success stores tokens user and emits loginSuccess`() = runTest(dispatcher) {
        val fixture = createFixture()
        coEvery {
            fixture.apiService.post<AuthResponse>(eq(Endpoints.LOGIN), any(), any())
        } returns fakeAuthResponse

        fixture.viewModel.login()
        advanceUntilIdle()

        coVerify { fixture.authManager.startSession("access-abc", "refresh-xyz", fakeUser) }
        assertFalse(fixture.viewModel.isLoading)
        assertNull(fixture.viewModel.errorMessage)
    }

    @Test
    fun `login with an unverified email explains it and offers a new link`() = runTest(dispatcher) {
        val fixture = createFixture()
        coEvery {
            fixture.apiService.post<AuthResponse>(eq(Endpoints.LOGIN), any(), any())
        } throws SolennixException.Server(403, "Verify your email first")

        fixture.viewModel.login()
        advanceUntilIdle()

        assertEquals("Verify your email first", fixture.viewModel.verificationNotice)
        assertEquals("tiago@example.com", fixture.viewModel.verificationEmail)
        assertNull(fixture.viewModel.errorMessage)
        assertFalse(fixture.viewModel.isLoading)
    }

    @Test
    fun `passwords are forgotten once the session opens`() = runTest(dispatcher) {
        val fixture = createFixture()
        fixture.viewModel.registerPassword = "Secret123!"
        fixture.viewModel.registerConfirmPassword = "Secret123!"
        coEvery {
            fixture.apiService.post<AuthResponse>(eq(Endpoints.LOGIN), any(), any())
        } returns fakeAuthResponse

        fixture.viewModel.login()
        advanceUntilIdle()

        assertEquals("", fixture.viewModel.loginPassword)
        assertEquals("", fixture.viewModel.registerPassword)
        assertEquals("", fixture.viewModel.registerConfirmPassword)
    }

    @Test
    fun `google sign-in clears the notice and password of an earlier attempt`() = runTest(dispatcher) {
        val fixture = createFixture()
        coEvery {
            fixture.apiService.post<AuthResponse>(eq(Endpoints.LOGIN), any(), any())
        } throws SolennixException.Server(403, "Verify your email first")
        coEvery {
            fixture.apiService.post<AuthResponse>(eq(Endpoints.GOOGLE_AUTH), any(), any())
        } returns fakeAuthResponse

        fixture.viewModel.login()
        advanceUntilIdle()
        fixture.viewModel.loginWithGoogle("id-token", null)
        advanceUntilIdle()

        assertNull(fixture.viewModel.verificationNotice)
        assertEquals("", fixture.viewModel.loginPassword)
    }

    @Test
    fun `accepting a team invite forgets its password`() = runTest(dispatcher) {
        val fixture = createFixture()
        fixture.viewModel.teamInvitePassword = "Secret123!"
        fixture.viewModel.teamInviteConfirmPassword = "Secret123!"

        fixture.viewModel.acceptTeamInvite("invite-token")
        advanceUntilIdle()

        assertTrue(fixture.viewModel.teamInviteSuccess)
        assertEquals("", fixture.viewModel.teamInvitePassword)
        assertEquals("", fixture.viewModel.teamInviteConfirmPassword)
    }

    @Test
    fun `login keeps the message of each error the api service throws`() = runTest(dispatcher) {
        listOf(
            SolennixException.Network("offline", java.io.IOException()) to R.string.auth_error_network,
            SolennixException.RateLimited(null, "slow down") to R.string.auth_error_rate_limited,
            SolennixException.AccountBlocked("blocked") to R.string.auth_error_account_blocked
        ).forEach { (thrown, message) ->
            val fixture = createFixture()
            coEvery {
                fixture.apiService.post<AuthResponse>(eq(Endpoints.LOGIN), any(), any())
            } throws thrown

            fixture.viewModel.login()
            advanceUntilIdle()

            assertEquals("res:$message", fixture.viewModel.errorMessage, "$thrown")
            assertNull(fixture.viewModel.verificationNotice)
        }
    }

    @Test
    fun `a failed login keeps the password so it can be corrected`() = runTest(dispatcher) {
        val fixture = createFixture()
        coEvery {
            fixture.apiService.post<AuthResponse>(eq(Endpoints.LOGIN), any(), any())
        } throws SolennixException.Auth("no")

        fixture.viewModel.login()
        advanceUntilIdle()

        assertEquals("Secret123!", fixture.viewModel.loginPassword)
        assertEquals("res:${R.string.auth_error_invalid_credentials}", fixture.viewModel.errorMessage)
    }

    @Test
    fun `login 401 unauthorized maps to invalid credentials message`() = runTest(dispatcher) {
        val fixture = createFixture()
        coEvery {
            fixture.apiService.post<AuthResponse>(eq(Endpoints.LOGIN), any(), any())
        } throws ApiError.Unauthorized

        fixture.viewModel.login()
        advanceUntilIdle()

        assertFalse(fixture.viewModel.isLoading)
        assertEquals("res:${R.string.auth_error_invalid_credentials}", fixture.viewModel.errorMessage)
        verify { fixture.appContext.getString(R.string.auth_error_invalid_credentials) }
    }

    @Test
    fun `login network error maps to network message`() = runTest(dispatcher) {
        val fixture = createFixture()
        coEvery {
            fixture.apiService.post<AuthResponse>(eq(Endpoints.LOGIN), any(), any())
        } throws ApiError.NetworkError(java.io.IOException("no connection"))

        fixture.viewModel.login()
        advanceUntilIdle()

        assertEquals("res:${R.string.auth_error_network}", fixture.viewModel.errorMessage)
        verify { fixture.appContext.getString(R.string.auth_error_network) }
    }

    @Test
    fun `login account blocked maps to blocked message`() = runTest(dispatcher) {
        val fixture = createFixture()
        coEvery {
            fixture.apiService.post<AuthResponse>(eq(Endpoints.LOGIN), any(), any())
        } throws ApiError.AccountBlocked()

        fixture.viewModel.login()
        advanceUntilIdle()

        assertEquals("res:${R.string.auth_error_account_blocked}", fixture.viewModel.errorMessage)
        verify { fixture.appContext.getString(R.string.auth_error_account_blocked) }
    }

    // --- Unlock request for a blocked account (#367) ---

    private val validReason = "Uso Solennix para mi negocio de banquetes, no envié spam."

    private suspend fun blockedFixture(): Fixture {
        val fixture = createFixture()
        coEvery {
            fixture.apiService.post<AuthResponse>(eq(Endpoints.LOGIN), any(), any())
        } throws ApiError.AccountBlocked(unlockRequestToken = "unlock-tok")
        return fixture
    }

    @Test
    fun `login account blocked with token opens the review form instead of an error`() = runTest(dispatcher) {
        val fixture = blockedFixture()

        fixture.viewModel.login()
        advanceUntilIdle()

        assertEquals("unlock-tok", fixture.viewModel.unlockRequestToken)
        assertNull(fixture.viewModel.errorMessage)
        assertNull(fixture.viewModel.unlockOutcome)
    }

    @Test
    fun `google sign-in of a blocked account also opens the review form`() = runTest(dispatcher) {
        val fixture = createFixture()
        coEvery {
            fixture.apiService.post<AuthResponse>(eq(Endpoints.GOOGLE_AUTH), any(), any())
        } throws ApiError.AccountBlocked(unlockRequestToken = "google-tok")

        fixture.viewModel.loginWithGoogle("id-token", null)
        advanceUntilIdle()

        assertEquals("google-tok", fixture.viewModel.unlockRequestToken)
        assertNull(fixture.viewModel.errorMessage)
    }

    @Test
    fun `unlock request sends trimmed reason with the token`() = runTest(dispatcher) {
        val fixture = blockedFixture()
        val body = io.mockk.slot<Any>()
        coEvery {
            fixture.apiService.post<Any>(eq(Endpoints.UNLOCK_REQUEST), capture(body), any())
        } returns Unit
        fixture.viewModel.login()
        advanceUntilIdle()

        fixture.viewModel.unlockReason = "  $validReason  "
        fixture.viewModel.submitUnlockRequest()
        advanceUntilIdle()

        assertEquals(mapOf("token" to "unlock-tok", "reason" to validReason), body.captured)
        assertEquals(UnlockOutcome.SENT, fixture.viewModel.unlockOutcome)
    }

    @Test
    fun `unlock request is not sent with a reason under 20 characters`() = runTest(dispatcher) {
        val fixture = blockedFixture()
        fixture.viewModel.login()
        advanceUntilIdle()

        fixture.viewModel.unlockReason = "muy corto"
        assertFalse(fixture.viewModel.isUnlockReasonValid)
        fixture.viewModel.submitUnlockRequest()
        advanceUntilIdle()

        coVerify(exactly = 0) { fixture.apiService.post<Any>(eq(Endpoints.UNLOCK_REQUEST), any(), any()) }
    }

    @Test
    fun `unlock request maps backend codes to final states`() = runTest(dispatcher) {
        val cases = listOf(
            com.creapolis.solennix.core.network.SolennixException.Server(409, "x", "already_pending") to UnlockOutcome.ALREADY_PENDING,
            com.creapolis.solennix.core.network.SolennixException.Server(409, "x", "account_not_blocked") to UnlockOutcome.NOT_BLOCKED,
            com.creapolis.solennix.core.network.SolennixException.Auth("expired") to UnlockOutcome.EXPIRED,
        )
        for ((error, expected) in cases) {
            val fixture = blockedFixture()
            coEvery {
                fixture.apiService.post<Any>(eq(Endpoints.UNLOCK_REQUEST), any(), any())
            } throws error
            fixture.viewModel.login()
            advanceUntilIdle()

            fixture.viewModel.unlockReason = validReason
            fixture.viewModel.submitUnlockRequest()
            advanceUntilIdle()

            assertEquals(expected, fixture.viewModel.unlockOutcome, error.message)
        }
    }

    @Test
    fun `unlock request rate limit shows an inline error and keeps the form`() = runTest(dispatcher) {
        val fixture = blockedFixture()
        coEvery {
            fixture.apiService.post<Any>(eq(Endpoints.UNLOCK_REQUEST), any(), any())
        } throws com.creapolis.solennix.core.network.SolennixException.RateLimited(60, "slow down")
        fixture.viewModel.login()
        advanceUntilIdle()

        fixture.viewModel.unlockReason = validReason
        fixture.viewModel.submitUnlockRequest()
        advanceUntilIdle()

        assertNull(fixture.viewModel.unlockOutcome)
        assertEquals("res:${R.string.auth_error_rate_limited}", fixture.viewModel.unlockError)
        assertFalse(fixture.viewModel.isSubmittingUnlock)
    }

    @Test
    fun `register 409 conflict maps to email taken message`() = runTest(dispatcher) {
        val fixture = createFixture()
        fixture.viewModel.registerName = "Nuevo Usuario"
        fixture.viewModel.registerEmail = "taken@example.com"
        fixture.viewModel.registerPassword = "Secret123!"
        fixture.viewModel.registerConfirmPassword = "Secret123!"

        coEvery {
            fixture.apiService.post<Any>(eq(Endpoints.REGISTER), any(), any())
        } throws ApiError.Conflict

        fixture.viewModel.register()
        advanceUntilIdle()

        assertEquals("res:${R.string.auth_error_email_taken}", fixture.viewModel.errorMessage)
        verify { fixture.appContext.getString(R.string.auth_error_email_taken) }
    }

    @Test
    fun `email, Google and Apple sign-up send the language of the app`() = runTest(dispatcher) {
        val originalLocale = java.util.Locale.getDefault()
        try {
            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("en-US"))
            val fixture = createFixture()
            fixture.viewModel.registerName = "Ana"
            fixture.viewModel.registerEmail = "ana@example.com"
            fixture.viewModel.registerPassword = "Secret123!"
            fixture.viewModel.registerConfirmPassword = "Secret123!"

            fixture.viewModel.register()
            fixture.viewModel.loginWithGoogle(idToken = "google-token", fullName = null)
            fixture.viewModel.loginWithApple(identityToken = "apple-token", fullName = null)
            advanceUntilIdle()

            listOf(Endpoints.REGISTER, Endpoints.GOOGLE_AUTH, Endpoints.APPLE_AUTH).forEach { endpoint ->
                coVerify {
                    fixture.apiService.post<Any>(
                        eq(endpoint),
                        match<Map<String, String?>> { body -> body.getValue("preferred_language") == "en" },
                        any()
                    )
                }
            }
        } finally {
            java.util.Locale.setDefault(originalLocale)
        }
    }

    @Test
    fun `resetPassword sends the field the backend expects`() = runTest(dispatcher) {
        val fixture = createFixture()
        fixture.viewModel.resetToken = "reset-token"
        fixture.viewModel.newPassword = "Secret123!"
        fixture.viewModel.confirmNewPassword = "Secret123!"

        fixture.viewModel.resetPassword()
        advanceUntilIdle()

        coVerify {
            fixture.apiService.post<Any>(
                eq(Endpoints.RESET_PASSWORD),
                eq(mapOf("token" to "reset-token", "new_password" to "Secret123!")),
                any()
            )
        }
    }

    @Test
    fun `loginWithGoogle success stores tokens and emits loginSuccess`() = runTest(dispatcher) {
        val fixture = createFixture()
        coEvery {
            fixture.apiService.post<AuthResponse>(eq(Endpoints.GOOGLE_AUTH), any(), any())
        } returns fakeAuthResponse

        fixture.viewModel.loginWithGoogle(idToken = "google-id-token", fullName = null)
        advanceUntilIdle()

        coVerify { fixture.authManager.startSession("access-abc", "refresh-xyz", fakeUser) }
        assertFalse(fixture.viewModel.isLoading)
        assertNull(fixture.viewModel.errorMessage)
    }
}

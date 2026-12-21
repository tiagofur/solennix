package com.creapolis.solennix.feature.auth.viewmodel

import android.content.Context
import com.creapolis.solennix.core.model.extensions.isValidEmail
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.Endpoints
import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.plugins.contentnegotiation.ContentNegotiation
import io.ktor.client.request.post
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import io.ktor.serialization.kotlinx.json.json
import io.ktor.util.reflect.TypeInfo
import io.mockk.coEvery
import io.mockk.every
import io.mockk.mockk
import io.mockk.mockkStatic
import io.mockk.unmockkAll
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import kotlinx.serialization.json.Json
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

/**
 * Decodes a real `POST /auth/register` 201 body through the same Ktor
 * ContentNegotiation + kotlinx-serialization path the app uses, into the
 * module-private `RegisterResponse` type the view model asks for.
 *
 * Mocking `ApiService.post` with a ready-made object (as [AuthViewModelTest]
 * does) hides a missing generated serializer; this test does not, so it fails
 * if `feature/auth` stops applying the kotlinx-serialization compiler plugin.
 */
class AuthViewModelRegisterDecodingTest {

    private val dispatcher = StandardTestDispatcher()

    private val registerBody = """
        {
          "user": {
            "id": "4f9c2d1e-0000-4000-8000-000000000001",
            "email": "nuevo@example.com",
            "name": "Nuevo Usuario",
            "plan": "basic",
            "email_verified": false,
            "created_at": "2026-12-21T10:00:00Z",
            "updated_at": "2026-12-21T10:00:00Z"
          },
          "message": "Te enviamos un correo para verificar tu cuenta."
        }
    """.trimIndent()

    // Same JSON configuration as core/network KtorClient.
    private val mockClient = HttpClient(MockEngine) {
        engine {
            addHandler {
                respond(
                    content = registerBody,
                    status = HttpStatusCode.Created,
                    headers = headersOf(HttpHeaders.ContentType, "application/json")
                )
            }
        }
        install(ContentNegotiation) {
            json(Json {
                ignoreUnknownKeys = true
                isLenient = true
                encodeDefaults = false
                coerceInputValues = true
            })
        }
    }

    @BeforeEach
    fun setUp() {
        Dispatchers.setMain(dispatcher)
        mockkStatic("com.creapolis.solennix.core.model.extensions.StringValidationKt")
        every { any<String>().isValidEmail() } answers { firstArg<String>().contains("@") }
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
        mockClient.close()
    }

    @Test
    fun `register decodes the 201 body and shows the backend verification notice`() = runTest(dispatcher) {
        val appContext = mockk<Context>(relaxed = true)
        every { appContext.getString(any()) } answers { "res:${firstArg<Int>()}" }
        every { appContext.getString(any(), *anyVararg()) } answers { "res:${firstArg<Int>()}" }
        val authManager = mockk<AuthManager>(relaxed = true)
        every { authManager.authState } returns MutableStateFlow(AuthManager.AuthState.Unknown)
        val apiService = mockk<ApiService>(relaxed = true)

        // Let the real Ktor/kotlinx pipeline decode into whatever type the view model requests.
        coEvery {
            apiService.post<Any>(eq(Endpoints.REGISTER), any(), any())
        } answers {
            // MockEngine runs on a real dispatcher; block so the virtual-time test sees the result.
            val typeInfo = thirdArg<TypeInfo>()
            runBlocking { mockClient.post("https://api.test/auth/register").body<Any>(typeInfo) }
        }

        val viewModel = AuthViewModel(
            appContext = appContext,
            authManager = authManager,
            apiService = apiService
        )
        viewModel.registerName = "Nuevo Usuario"
        viewModel.registerEmail = "Nuevo@Example.com"
        viewModel.registerPassword = "Secret123!"
        viewModel.registerConfirmPassword = "Secret123!"

        viewModel.register()
        advanceUntilIdle()

        assertNull(viewModel.errorMessage)
        assertEquals("Te enviamos un correo para verificar tu cuenta.", viewModel.verificationNotice)
        assertEquals("nuevo@example.com", viewModel.loginEmail)
    }
}

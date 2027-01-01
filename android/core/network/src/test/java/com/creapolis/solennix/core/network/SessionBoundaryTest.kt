package com.creapolis.solennix.core.network

import android.content.SharedPreferences
import android.util.Log
import io.ktor.client.HttpClient
import io.ktor.client.request.HttpSendPipeline
import io.ktor.client.request.get
import io.ktor.http.HttpHeaders
import io.ktor.http.encodedPath
import io.mockk.every
import io.mockk.mockk
import io.mockk.mockkStatic
import io.mockk.unmockkAll
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

/** What must happen between one session and the next. No request leaves the test. */
class SessionBoundaryTest {

    private val saved = mutableMapOf<String, String>()
    private val prefs = mockk<SharedPreferences> {
        every { getString(any(), any()) } answers { saved[firstArg()] ?: secondArg() }
        every { edit() } returns mockk(relaxed = true) {
            every { putString(any(), any()) } answers { saved[firstArg()] = secondArg(); self as SharedPreferences.Editor }
            every { remove(any()) } answers { saved.remove(firstArg<String>()); self as SharedPreferences.Editor }
        }
    }
    private val authManager = AuthManager(prefs, mockk(relaxed = true))

    @BeforeEach
    fun setUp() {
        mockkStatic(Log::class)
        every { Log.w(any(), any<String>()) } returns 0
    }

    @AfterEach
    fun tearDown() = unmockkAll()

    private fun HttpClient.recordRequests(log: MutableList<String>) =
        sendPipeline.intercept(HttpSendPipeline.Before) {
            log += "${context.url.encodedPath} ${context.headers[HttpHeaders.Authorization]}"
            error("stop before the network")
        }

    @Test
    fun `requests after another sign-in use the new session`() = runTest {
        val log = mutableListOf<String>()
        val client = KtorClient(authManager).httpClient.also { it.recordRequests(log) }

        authManager.storeTokens("access-a", "refresh-a")
        runCatching { client.get("devices") }
        authManager.clearTokens()
        authManager.storeTokens("access-b", "refresh-b")
        runCatching { client.get("devices") }

        assertEquals(listOf("/api/devices Bearer access-a", "/api/devices Bearer access-b"), log)
    }

    @Test
    fun `logout runs the sign-out work before ending the session`() = runTest {
        val log = mutableListOf<String>()
        sessionClient().recordRequests(log)
        authManager.storeTokens("access-a", "refresh-a")
        authManager.beforeSignOut = { log += "sign-out work ${authManager.getBearerTokens()?.accessToken}" }

        authManager.logout()

        assertEquals(listOf("sign-out work access-a", "/api/auth/logout Bearer access-a"), log)
        assertNull(authManager.getBearerTokens())
    }

    @Test
    fun `logout ends the session even if the sign-out work fails`() = runTest {
        val log = mutableListOf<String>()
        sessionClient().recordRequests(log)
        authManager.storeTokens("access-a", "refresh-a")
        authManager.beforeSignOut = { error("offline") }

        authManager.logout()

        assertEquals(listOf("/api/auth/logout Bearer access-a"), log)
        assertEquals(AuthManager.AuthState.Unauthenticated, authManager.authState.value)
    }

    private fun sessionClient(): HttpClient =
        AuthManager::class.java.getDeclaredField("refreshHttpClient")
            .apply { isAccessible = true }
            .get(authManager) as HttpClient
}

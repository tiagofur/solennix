package com.creapolis.solennix.core.network

import android.content.SharedPreferences
import android.util.Log
import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.request.HttpSendPipeline
import io.ktor.client.request.get
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.URLProtocol
import io.ktor.http.encodedPath
import io.mockk.every
import io.mockk.mockk
import io.mockk.mockkStatic
import io.mockk.unmockkAll
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withTimeout
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CountDownLatch
import java.util.concurrent.atomic.AtomicInteger
import kotlin.system.measureTimeMillis

/** What must happen between one session and the next. No request leaves this computer. */
class SessionBoundaryTest {

    private val saved = ConcurrentHashMap<String, String>()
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
        every { Log.w(any(), any<String>(), any()) } returns 0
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
        val client = KtorClient(authManager, MockEngine { respond("{}") }).httpClient
            .also { it.recordRequests(log) }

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

    /** Sends the requests to [backend] instead of the real one. */
    private fun HttpClient.sendTo(backend: FakeBackend) =
        sendPipeline.intercept(HttpSendPipeline.Before) {
            context.url.protocol = URLProtocol.HTTP
            context.url.host = "127.0.0.1"
            context.url.port = backend.port
        }

    private fun withBackend(
        answer: (path: String, authorization: String?) -> Pair<Int, String>,
        block: suspend CoroutineScope.(FakeBackend) -> Unit
    ) = FakeBackend(answer).use { backend ->
        sessionClient().sendTo(backend)
        runBlocking { withTimeout(20_000) { block(backend) } }
    }

    private val renewed = 200 to """{"access_token":"access-a2","refresh_token":"refresh-a2"}"""

    /** Starts refreshing A's session, runs [meanwhile], and only then lets the backend answer. */
    private fun refreshAcross(answer: Pair<Int, String>, meanwhile: () -> Unit) {
        val started = CompletableDeferred<Unit>()
        val release = CountDownLatch(1)
        withBackend({ _, _ -> started.complete(Unit); release.await(); answer }) {
            authManager.storeTokens("access-a", "refresh-a")
            val refresh = async(Dispatchers.IO) { authManager.refreshAndGetTokens() }
            started.await()
            meanwhile()
            release.countDown()
            assertNull(refresh.await())
        }
    }

    private fun switchToB() {
        authManager.clearTokens()
        authManager.storeTokens("access-b", "refresh-b")
    }

    @Test
    fun `a refresh that ends after another sign-in does not replace the new session`() {
        refreshAcross(renewed) { switchToB() }

        assertEquals("access-b", authManager.getBearerTokens()?.accessToken)
    }

    @Test
    fun `a refresh rejected after another sign-in does not end the new session`() {
        refreshAcross(401 to "{}") { switchToB() }

        assertEquals("access-b", authManager.getBearerTokens()?.accessToken)
        assertEquals(AuthManager.AuthState.Authenticated, authManager.authState.value)
    }

    @Test
    fun `a refresh that ends after signing out does not bring the session back`() {
        refreshAcross(renewed) { authManager.clearTokens() }

        assertNull(authManager.getBearerTokens())
    }

    @Test
    fun `a refresh renews the tokens without opening the session`() = withBackend({ _, _ -> renewed }) {
        authManager.storeTokens("access-a", "refresh-a")
        authManager.failedBiometric()

        authManager.refreshAndGetTokens()

        assertEquals("access-a2", authManager.getBearerTokens()?.accessToken)
        assertEquals(AuthManager.AuthState.Unauthenticated, authManager.authState.value)
    }

    @Test
    fun `requests rejected together refresh the session once and are sent again`() {
        val refreshes = AtomicInteger()
        val rejected = CountDownLatch(2)
        val engine = MockEngine { request ->
            if (request.headers[HttpHeaders.Authorization] == "Bearer access-a2") {
                respond("{}")
            } else {
                rejected.countDown()
                rejected.await()
                respond("{}", HttpStatusCode.Unauthorized)
            }
        }
        withBackend({ _, _ -> renewed.also { refreshes.incrementAndGet() } }) {
            authManager.storeTokens("access-a", "refresh-a")
            val client = KtorClient(authManager, engine).httpClient

            val statuses = List(2) { async(Dispatchers.IO) { client.get("devices").status.value } }.awaitAll()

            assertEquals(listOf(200, 200), statuses)
            assertEquals(1, refreshes.get())
        }
    }

    @Test
    fun `a server that does not answer cannot keep the session open`() {
        val release = CountDownLatch(1)
        withBackend({ _, _ -> release.await(); 200 to "{}" }) {
            authManager.storeTokens("access-a", "refresh-a")

            val elapsed = measureTimeMillis { authManager.logout() }
            release.countDown()

            assertTrue(elapsed < 5_000, "took $elapsed ms")
            assertNull(authManager.getBearerTokens())
            assertEquals(AuthManager.AuthState.Unauthenticated, authManager.authState.value)
        }
    }

    private fun sessionClient(): HttpClient =
        AuthManager::class.java.getDeclaredField("refreshHttpClient")
            .apply { isAccessible = true }
            .get(authManager) as HttpClient
}

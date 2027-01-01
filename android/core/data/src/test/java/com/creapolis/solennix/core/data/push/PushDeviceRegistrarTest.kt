package com.creapolis.solennix.core.data.push

import android.util.Log
import com.creapolis.solennix.core.model.Plan
import com.creapolis.solennix.core.model.User
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.AuthManager.AuthState
import com.creapolis.solennix.core.network.SolennixException
import io.ktor.client.plugins.auth.providers.BearerTokens
import io.ktor.util.reflect.TypeInfo
import io.mockk.coEvery
import io.mockk.every
import io.mockk.mockk
import io.mockk.mockkStatic
import io.mockk.slot
import io.mockk.unmockkAll
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.currentTime
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

@OptIn(ExperimentalCoroutinesApi::class)
class PushDeviceRegistrarTest {

    private val authState = MutableStateFlow<AuthState>(AuthState.Unknown)
    private val currentUser = MutableStateFlow<User?>(null)
    private var sessionTokens: BearerTokens? = null
    private val beforeSignOut = slot<suspend () -> Unit>()
    private val authManager = mockk<AuthManager> {
        every { authState } returns this@PushDeviceRegistrarTest.authState
        every { currentUser } returns this@PushDeviceRegistrarTest.currentUser
        every { getBearerTokens() } answers { sessionTokens }
        every { this@mockk.beforeSignOut = capture(this@PushDeviceRegistrarTest.beforeSignOut) } returns Unit
    }

    /** What happened, in order: backend calls and discarded tokens. */
    private val log = mutableListOf<String>()
    private var onRequest: suspend () -> Unit = {}
    private val apiService = mockk<ApiService> {
        coEvery { post<Unit>(any(), any(), any<TypeInfo>()) } coAnswers {
            log += "${firstArg<String>()} ${secondArg<Map<String, String>>()}"
            onRequest()
        }
    }

    private val tokens = FakeTokenSource()
    private val store = FakeStore()

    private inner class FakeTokenSource : PushTokenSource {
        var generation = 1
        var offline = false
        override suspend fun currentToken() = "token-$generation"
        override suspend fun discardToken() {
            if (offline) throw java.io.IOException("offline")
            log += "discard token-$generation"
            generation++
        }
    }

    private class FakeStore : PushRegistrationStore {
        var saved: PushRegistration? = null
        override fun load() = saved
        override fun save(registration: PushRegistration) { saved = registration }
        override fun clear() { saved = null }
    }

    @BeforeEach
    fun setUp() {
        mockkStatic(Log::class)
        every { Log.w(any(), any<String>(), any()) } returns 0
    }

    @AfterEach
    fun tearDown() = unmockkAll()

    private fun TestScope.startRegistrar() =
        PushDeviceRegistrar(authManager, apiService, tokens, store)
            .also { it.start(TestScope(UnconfinedTestDispatcher(testScheduler))) }

    /** Same order as AuthViewModel: the state changes before the user is stored. */
    private fun signIn(userId: String) {
        sessionTokens = BearerTokens("access-$userId", "refresh-$userId")
        authState.value = AuthState.Authenticated
        currentUser.value = User(id = userId, email = "$userId@test.dev", name = userId, plan = Plan.BASIC)
    }

    /** Same order as AuthManager.clearTokens. */
    private fun endSession() {
        sessionTokens = null
        currentUser.value = null
        authState.value = AuthState.Unauthenticated
    }

    private fun registered(token: String) = "devices/register {token=$token, platform=android}"
    private fun unregistered(token: String) = "devices/unregister {token=$token}"

    @Test
    fun `signing in registers the device with its platform`() = runTest {
        startRegistrar()
        authState.value = AuthState.Unauthenticated
        assertEquals(emptyList<String>(), log)

        signIn("u1")

        assertEquals(listOf(registered("token-1")), log)
        assertEquals(PushRegistration("u1", "token-1"), store.saved)
    }

    @Test
    fun `it counts as registered only while the backend accepts the session`() = runTest {
        val registrar = startRegistrar()
        onRequest = { throw SolennixException.Auth("expired") }
        signIn("u1")
        assertFalse(registrar.isRegistered.value)
        endSession()

        onRequest = {}
        signIn("u1")
        assertTrue(registrar.isRegistered.value)
        endSession()
        assertFalse(registrar.isRegistered.value)
    }

    @Test
    fun `a failed registration is retried when the app comes back, and only then`() = runTest {
        val registrar = startRegistrar()
        onRequest = { throw SolennixException.Network("offline", java.io.IOException()) }
        signIn("u1")
        onRequest = {}

        registrar.onAppForegrounded()
        assertTrue(registrar.isRegistered.value)
        registrar.onAppForegrounded()

        assertEquals(listOf(registered("token-1"), registered("token-1")), log)
    }

    @Test
    fun `a token replaced during the session is registered`() = runTest {
        val registrar = startRegistrar()
        signIn("u1")
        tokens.generation = 2

        registrar.onTokenRotated()

        assertEquals(listOf(registered("token-1"), registered("token-2")), log)
    }

    @Test
    fun `a replaced token that could not be registered is retried when the app comes back`() = runTest {
        val registrar = startRegistrar()
        signIn("u1")
        tokens.generation = 2
        onRequest = { throw SolennixException.Network("offline", java.io.IOException()) }
        registrar.onTokenRotated()
        onRequest = {}

        registrar.onAppForegrounded()

        assertEquals(List(2) { registered("token-2") }, log.drop(1))
        assertTrue(registrar.isRegistered.value)
    }

    @Test
    fun `a token replaced without a session is not registered`() = runTest {
        val registrar = startRegistrar()
        registrar.onTokenRotated()
        endSession()
        registrar.onTokenRotated()

        assertEquals(emptyList<String>(), log)
    }

    @Test
    fun `signing out unregisters the device and keeps the token`() = runTest {
        startRegistrar()
        signIn("u1")

        beforeSignOut.captured()
        endSession()

        assertEquals(listOf(registered("token-1"), unregistered("token-1")), log)
        assertNull(store.saved)
    }

    @Test
    fun `signing out without a connection discards the token`() = runTest {
        startRegistrar()
        signIn("u1")
        onRequest = { throw SolennixException.Network("offline", java.io.IOException()) }

        beforeSignOut.captured()
        endSession()

        assertEquals("discard token-1", log.last())
        assertNull(store.saved)
    }

    @Test
    fun `a server that does not answer delays signing out two seconds at most`() = runTest {
        startRegistrar()
        signIn("u1")
        onRequest = { awaitCancellation() }

        beforeSignOut.captured()
        assertEquals(2_000, currentTime)
        endSession()

        assertEquals("discard token-1", log.last())
    }

    @Test
    fun `an expired session discards the token`() = runTest {
        startRegistrar()
        signIn("u1")

        endSession()

        assertEquals(listOf(registered("token-1"), "discard token-1"), log)
        assertNull(store.saved)
    }

    @Test
    fun `a failed discard is retried on the next launch`() = runTest {
        store.saved = PushRegistration("u1", "token-1")
        tokens.offline = true
        startRegistrar()
        endSession()
        assertEquals(PushRegistration("u1", "token-1"), store.saved)

        tokens.offline = false
        authState.value = AuthState.Unknown
        startRegistrar()
        endSession()

        assertEquals(listOf("discard token-1"), log)
        assertNull(store.saved)
    }

    @Test
    fun `cancelling the biometric prompt keeps the device registered`() = runTest {
        store.saved = PushRegistration("u1", "token-1")
        sessionTokens = BearerTokens("access-u1", "refresh-u1")
        startRegistrar()

        authState.value = AuthState.BiometricLocked
        authState.value = AuthState.Unauthenticated

        assertEquals(emptyList<String>(), log)
        assertEquals(PushRegistration("u1", "token-1"), store.saved)
    }

    @Test
    fun `another account signing in gets a new token`() = runTest {
        store.saved = PushRegistration("u1", "token-1")
        startRegistrar()

        signIn("u2")

        assertEquals(listOf("discard token-1", registered("token-2")), log)
        assertEquals(PushRegistration("u2", "token-2"), store.saved)
    }

    @Test
    fun `another account is not registered with a token it would share`() = runTest {
        store.saved = PushRegistration("u1", "token-1")
        tokens.offline = true
        startRegistrar()

        signIn("u2")
        beforeSignOut.captured()

        assertTrue(log.isEmpty())
        assertEquals(PushRegistration("u1", "token-1"), store.saved)
    }
}

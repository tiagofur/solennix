package com.creapolis.solennix.core.network

import android.util.Log
import io.mockk.every
import io.mockk.mockk
import io.mockk.mockkStatic
import io.mockk.unmockkAll
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CopyOnWriteArrayList

/** What happens to an account's local data when its session ends. No request leaves this computer. */
class SignOutCleanupTest {

    /** Runs right after a cleanup is recorded as done, before the next session opens. */
    private var onCleanupRecorded: () -> Unit = {}
    private val saved = object : ConcurrentHashMap<String, Any>() {
        override fun remove(key: String): Any? =
            super.remove(key).also { if (key == "local_data_owner") onCleanupRecorded() }
    }
    private val log = CopyOnWriteArrayList<String>()
    private var onClear: suspend () -> Unit = {}
    private var onHide: () -> Unit = {}
    private var onSendUnsent: suspend () -> Unit = {}
    private var onRestore: () -> Unit = {}
    /** Access token open when the unsent changes were sent. */
    private var sentWith: String? = null
    private val restored = CopyOnWriteArrayList<String>()
    private val cleared = CopyOnWriteArrayList<Pair<String?, Boolean>>()
    private fun openToken(): String? = authManager.getBearerTokens()?.accessToken
    private val data = object : LocalAccountData {
        override suspend fun sendUnsent() {
            onSendUnsent()
            sentWith = openToken()
        }

        override suspend fun restoreUnsent(accountId: String) {
            onRestore()
            restored += accountId
        }

        override suspend fun clear(accountId: String?, keepUnsent: Boolean) {
            currentCoroutineContext().ensureActive() // Like Room, which does nothing once cancelled.
            onClear()
            cleared += accountId to keepUnsent
            log += "clear"
        }

        override suspend fun hide() {
            onHide()
            log += "hide"
        }
    }
    private val authManager: AuthManager = newProcess()

    /** Same phone, app started again. */
    private fun newProcess() = AuthManager(fakePrefs(saved), mockk(relaxed = true)).also {
        it.sessionClient().recordRequests(mutableListOf())
        it.localData = data
    }

    @BeforeEach
    fun setUp() {
        mockkStatic(Log::class)
        every { Log.w(any(), any<String>()) } returns 0
    }

    @AfterEach
    fun tearDown() = unmockkAll()

    private fun test(block: suspend CoroutineScope.() -> Unit) = runBlocking(Dispatchers.Default) {
        withTimeout(10_000) { block() }
    }

    private suspend fun waitUntil(condition: () -> Boolean) {
        while (!condition()) delay(5)
    }

    /** Signs [id] in with an empty phone, leaving the log clean. */
    private suspend fun openFirstSession(id: String) {
        authManager.signIn(id)
        log.clear()
    }

    /** Starts signing out and returns once the work before closing the session is waiting for [release]. */
    private suspend fun CoroutineScope.startSlowSignOut(release: Job): Job {
        val waiting = CompletableDeferred<Unit>()
        authManager.beforeSignOut = { waiting.complete(Unit); release.join() }
        return launch { authManager.logout() }.also { waiting.await() }
    }

    @Test
    fun `signing out clears the data even if the screen goes away`() = test {
        openFirstSession("a")
        val release = Job()
        val screen = startSlowSignOut(release)

        screen.cancel()
        release.complete()
        waitUntil { log.isNotEmpty() }

        assertEquals(listOf("clear"), log)
        assertNull(authManager.getBearerTokens())
    }

    @Test
    fun `a cleanup that failed is retried when the app starts again`() = test {
        openFirstSession("a")
        onClear = { error("disk") }
        authManager.logout()
        assertTrue(log.isEmpty())

        onClear = {}
        newProcess().restoreSession()
        waitUntil { log.isNotEmpty() }

        assertEquals(listOf("clear"), log)
    }

    @Test
    fun `no session opens until the previous data is deleted`() = test {
        openFirstSession("a")
        onClear = { error("disk") }
        authManager.logout()

        assertTrue(runCatching { authManager.signIn("b") }.isFailure)
        assertEquals(AuthManager.AuthState.Unauthenticated, authManager.authState.value)

        onClear = {}
        authManager.signIn("b")
        assertEquals(listOf("clear"), log)
        assertEquals("b", authManager.currentUser.value?.id)
    }

    @Test
    fun `signing in waits for the running cleanup and nothing is deleted afterwards`() = test {
        openFirstSession("a")
        val release = Job()
        val cleaning = CompletableDeferred<Unit>()
        onClear = { if (cleaning.complete(Unit)) release.join() }
        val signOut = launch { authManager.logout() }
        cleaning.await()

        val signIn = launch(start = CoroutineStart.UNDISPATCHED) { authManager.signIn("b") }
        delay(50)
        assertFalse(signIn.isCompleted)
        assertNull(authManager.getBearerTokens())

        release.complete()
        signIn.join()
        log += "b is in"
        signOut.join()
        delay(50)
        assertEquals("b is in", log.last())
    }

    @Test
    fun `the same account also starts clean if its sign-out could not finish`() = test {
        openFirstSession("a")
        onClear = { error("disk") }
        authManager.logout()

        onClear = {}
        authManager.signIn("a")

        assertEquals(listOf("clear"), log)
    }

    @Test
    fun `a cleanup that waited for a sign-in leaves the new session alone`() = test {
        openFirstSession("a")
        authManager.failedBiometric()
        val release = Job()
        val opening = CompletableDeferred<Unit>()
        onClear = { opening.complete(Unit); release.join() }
        val signIn = launch { authManager.signIn("b") }
        opening.await()

        authManager.clearTokens() // The session of "a" turns out to be expired.
        delay(50)
        release.complete()
        signIn.join()
        delay(50)

        assertEquals(listOf("clear"), log)
        assertEquals("access-b", authManager.getBearerTokens()?.accessToken)
    }

    @Test
    fun `an expired session keeps its records for the same account`() = test {
        openFirstSession("a")
        authManager.clearTokens()
        waitUntil { log.isNotEmpty() }
        authManager.signIn("a")

        assertEquals(listOf("hide"), log)
    }

    @Test
    fun `another account signing in after an expired session finds nothing`() = test {
        openFirstSession("a")
        authManager.clearTokens()
        waitUntil { log.isNotEmpty() }
        authManager.signIn("b")

        assertEquals(listOf("hide", "clear"), log)
    }

    @Test
    fun `another account signing in after cancelling biometrics finds nothing`() = test {
        openFirstSession("a")
        authManager.failedBiometric()
        authManager.signIn("b")

        assertEquals(listOf("clear"), log)
    }

    @Test
    fun `hiding an expired session that failed is retried when the app starts again`() = test {
        openFirstSession("a")
        val failed = CompletableDeferred<Unit>()
        onHide = { failed.complete(Unit); error("launcher") }
        authManager.clearTokens()
        failed.await()

        onHide = {}
        newProcess().restoreSession()
        waitUntil { log.isNotEmpty() }

        assertEquals(listOf("hide"), log)
    }

    @Test
    fun `a sign-out that ends while another account signs in does not mark its data for deletion`() = test {
        openFirstSession("a")
        authManager.clearTokens()
        waitUntil { log.isNotEmpty() }
        // What a late sign-out of "a" saves when it finds no session open.
        onCleanupRecorded = { saved["local_data_cleanup_pending"] = true }
        authManager.signIn("b")
        onCleanupRecorded = {}
        log.clear()

        authManager.clearTokens()
        waitUntil { log.isNotEmpty() }

        assertEquals(listOf("hide"), log)
    }

    @Test
    fun `a session opened by an earlier version belongs to its user`() = test {
        openFirstSession("a")
        saved.remove("local_data_owner")
        authManager.failedBiometric()
        authManager.signIn("a")

        assertTrue(log.isEmpty())
    }

    @Test
    fun `a sign-out that ends late does not close the next session`() = test {
        openFirstSession("a")
        val release = Job()
        val signOut = startSlowSignOut(release)
        authManager.clearTokens()
        authManager.signIn("b")
        waitUntil { "clear" in log }
        log.clear()

        release.complete()
        signOut.join()

        assertEquals("access-b", authManager.getBearerTokens()?.accessToken)
        assertEquals(AuthManager.AuthState.Authenticated, authManager.authState.value)
        assertFalse("clear" in log)
    }

    @Test
    fun `signing out clears the data even if the session expires meanwhile`() = test {
        openFirstSession("a")
        val release = Job()
        val signOut = startSlowSignOut(release)
        authManager.clearTokens()

        release.complete()
        signOut.join()

        assertTrue("clear" in log)
    }

    @Test
    fun `signing out sends the unsent changes with the session open and keeps the rest for its account`() = test {
        openFirstSession("a")
        cleared.clear()

        authManager.logout()

        assertEquals("access-a", sentWith)
        assertEquals(listOf<Pair<String?, Boolean>>("a" to true), cleared)
    }

    @Test
    fun `signing out does not wait forever for the unsent changes`() = test {
        openFirstSession("a")
        onSendUnsent = { awaitCancellation() }

        authManager.logout()

        assertEquals(listOf("clear"), log)
    }

    @Test
    fun `signing in brings back the unsent changes of that account after the cleanup`() = test {
        openFirstSession("a")
        restored.clear()
        onRestore = { assertTrue("clear" in log) }

        authManager.signIn("b")

        assertEquals(listOf("b"), restored)
    }

    @Test
    fun `changes that cannot be brought back do not prevent signing in`() = test {
        onRestore = { error("disk") }

        authManager.signIn("a")

        assertEquals("access-a", openToken())
    }

    @Test
    fun `deleting the account discards its unsent changes even if the cleanup is retried`() = test {
        openFirstSession("a")
        cleared.clear()
        onClear = { error("disk") }
        authManager.logout(accountDeleted = true)
        assertNull(sentWith)

        onClear = {}
        newProcess().restoreSession()
        waitUntil { log.isNotEmpty() }
        authManager.signIn("b")
        authManager.logout()

        assertEquals(listOf<Pair<String?, Boolean>>("a" to false), cleared.take(1))
        assertEquals("b" to true, cleared.last())
    }
}

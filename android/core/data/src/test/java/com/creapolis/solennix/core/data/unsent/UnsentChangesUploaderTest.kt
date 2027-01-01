package com.creapolis.solennix.core.data.unsent

import android.util.Log
import com.creapolis.solennix.core.data.repository.ClientRepository
import com.creapolis.solennix.core.data.repository.EventRepository
import com.creapolis.solennix.core.data.repository.PendingAction
import com.creapolis.solennix.core.data.repository.PendingEvent
import com.creapolis.solennix.core.data.repository.StaffRepository
import com.creapolis.solennix.core.model.Client
import com.creapolis.solennix.core.model.Event
import com.creapolis.solennix.core.model.EventStatus
import com.creapolis.solennix.core.model.Staff
import com.creapolis.solennix.core.model.User
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.AuthManager.AuthState
import com.creapolis.solennix.core.network.SolennixException
import io.mockk.coEvery
import io.mockk.every
import io.mockk.mockk
import io.mockk.mockkStatic
import io.mockk.unmockkAll
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

@OptIn(ExperimentalCoroutinesApi::class)
class UnsentChangesUploaderTest {

    private val authState = MutableStateFlow<AuthState>(AuthState.Authenticated)
    private val currentUser = MutableStateFlow<User?>(user("a"))
    private val authManager = mockk<AuthManager> {
        every { authState } returns this@UnsentChangesUploaderTest.authState
        every { currentUser } returns this@UnsentChangesUploaderTest.currentUser
    }

    private var events = listOf(event("e1", "a"), event("e2", ""))
    private val sent = mutableListOf<String>()
    private var onSend: suspend (String) -> Unit = {}
    private suspend fun send(id: String) {
        onSend(id)
        sent += id
    }

    private val eventRepository = mockk<EventRepository> {
        coEvery { getPendingEvents() } answers { events.map { PendingEvent(it, PendingAction.UPDATE) } }
        coEvery { sendPending(any()) } coAnswers { send(firstArg<PendingEvent>().event.id) }
    }
    private val clientRepository = mockk<ClientRepository> {
        coEvery { getPendingDeletions() } returns listOf(Client(id = "c1", userId = "a", name = "Ana", phone = "1"))
        coEvery { sendDeletion(any()) } coAnswers { send(firstArg()) }
    }
    private val staffRepository = mockk<StaffRepository> {
        coEvery { getPendingDeletions() } returns listOf(Staff(id = "s1", userId = "a", name = "Luis"))
        coEvery { sendDeletion(any()) } coAnswers { send(firstArg()) }
    }
    private val uploader = UnsentChangesUploader(authManager, eventRepository, clientRepository, staffRepository)

    @BeforeEach
    fun setUp() {
        mockkStatic(Log::class)
        every { Log.w(any(), any<String>()) } returns 0
        every { Log.w(any(), any<String>(), any()) } returns 0
    }

    @AfterEach
    fun tearDown() = unmockkAll()

    @Test
    fun `sends events and deletions of the open account`() = runTest {
        uploader.upload()

        assertEquals(listOf("e1", "e2", "c1", "s1"), sent)
    }

    @Test
    fun `a change of another account is not sent`() = runTest {
        events = listOf(event("other", "b"), event("e1", "a"))

        uploader.upload()

        assertEquals(listOf("e1", "c1", "s1"), sent)
    }

    @Test
    fun `nothing is sent while the session is locked`() = runTest {
        authState.value = AuthState.BiometricLocked

        uploader.upload()

        assertTrue(sent.isEmpty())
    }

    @Test
    fun `one that is refused does not block the others`() = runTest {
        onSend = { if (it == "e1") throw SolennixException.Server(400, "no") }

        uploader.upload()

        assertEquals(listOf("e2", "c1", "s1"), sent)
    }

    @Test
    fun `without connection it stops trying`() = runTest {
        val tried = mutableListOf<String>()
        onSend = { tried += it; throw SolennixException.Network("offline", RuntimeException()) }

        uploader.upload()

        assertEquals(listOf("e1"), tried)
    }

    @Test
    fun `if the account changes halfway the rest is not sent`() = runTest {
        onSend = { currentUser.value = user("b") }

        uploader.upload()

        assertEquals(listOf("e1"), sent)
    }

    @Test
    fun `sends when a session opens and when the app returns`() = runTest {
        authState.value = AuthState.Unauthenticated
        currentUser.value = null
        events = listOf(event("e1", "a"))
        uploader.start(backgroundScope)
        runCurrent()
        assertTrue(sent.isEmpty())

        currentUser.value = user("a")
        authState.value = AuthState.Authenticated
        runCurrent()
        assertEquals(listOf("e1", "c1", "s1"), sent)

        uploader.onAppForegrounded()
        runCurrent()
        assertEquals(6, sent.size)
    }

    @Test
    fun `ending the session cancels what was being sent`() = runTest {
        // ApiService turns a cancelled request into an Unknown error.
        onSend = { try { awaitCancellation() } catch (e: Exception) { throw SolennixException.Unknown("x", e) } }
        uploader.start(backgroundScope)
        runCurrent()
        val idle = launch { uploader.awaitIdle() }
        runCurrent()
        assertFalse(idle.isCompleted)

        authState.value = AuthState.Unauthenticated
        currentUser.value = null
        runCurrent()

        assertTrue(idle.isCompleted)
        assertTrue(sent.isEmpty())
    }

    @Test
    fun `an upload that ran out of time sends nothing else`() = runTest {
        onSend = {
            if (it == "e1") {
                try { awaitCancellation() } catch (e: Exception) { throw SolennixException.Unknown("x", e) }
            }
        }
        val upload = launch { uploader.upload() }
        runCurrent()

        upload.cancel()
        runCurrent()

        assertTrue(sent.isEmpty())
    }

    private fun user(id: String) = User(id = id, email = "$id@test.dev", name = id)

    private fun event(id: String, userId: String) = Event(
        id = id, userId = userId, clientId = "c1", eventDate = "2027-03-10",
        serviceType = "Boda", numPeople = 80, status = EventStatus.QUOTED
    )
}

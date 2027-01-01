package com.creapolis.solennix.core.data.repository

import android.util.Log
import com.creapolis.solennix.core.data.creation.KEY_LIFETIME_MS
import com.creapolis.solennix.core.data.unsent.FakeDatabase
import com.creapolis.solennix.core.data.unsent.UnsentChangesStore
import com.creapolis.solennix.core.database.entity.SyncStatus
import com.creapolis.solennix.core.database.entity.asEntity
import com.creapolis.solennix.core.model.Event
import com.creapolis.solennix.core.model.EventStatus
import com.creapolis.solennix.core.network.SolennixException
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import io.mockk.every
import io.mockk.mockk
import io.mockk.mockkStatic
import io.mockk.unmockkAll
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNotNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.assertThrows
import java.util.UUID

/** Each event is created once, whatever happens between the phone and the server. */
class EventCreationKeyTest {

    private val db = FakeDatabase()
    private val server = FakeServer()
    private var events = openApp()

    /** A new instance remembers nothing but what is in the database. */
    private fun openApp() = OfflineFirstEventRepository(db.eventDao, mockk(relaxed = true), server.api)

    private suspend fun sendAll() = events.getPendingEvents().forEach { events.sendPending(it) }

    private fun people() = server.records.values.map { it.getValue("num_people").jsonPrimitive.content }

    private fun assertOneSyncedEvent() =
        assertEquals(server.records.keys.toList() to listOf(SyncStatus.SYNCED), db.events.keys.toList() to db.events.values.map { it.syncStatus })

    @AfterEach
    fun tearDown() = unmockkAll()

    @Test
    fun `an online creation is stored with its key before it is sent`() = runTest {
        server.onAnswer = {
            val row = db.events.getValue("local")
            assertEquals(SyncStatus.PENDING_INSERT, row.syncStatus)
            assertEquals(server.creations.single().key, row.idempotencyKey)
            assertEquals(server.creations.single().body, Json.parseToJsonElement(row.sentAs!!))
        }

        events.createEvent(event())

        assertNotNull(UUID.fromString(server.creations.single().key))
        assertOneSyncedEvent()
    }

    @Test
    fun `after a lost answer and a restart the same creation is sent again`() = runTest {
        server.loseAnswers = true
        events.createEvent(event())
        server.loseAnswers = false
        events = openApp()

        sendAll()

        assertEquals(2, server.creations.size)
        assertEquals(1, server.creations.toSet().size)
        assertEquals(1, server.records.size)
        assertOneSyncedEvent()
    }

    @Test
    fun `it is recognised although the event was changed on the server`() = runTest {
        server.loseAnswers = true
        events.createEvent(event())
        server.loseAnswers = false
        server.records["server-1"] = JsonObject(server.records.getValue("server-1") + ("notes" to JsonPrimitive("from the web")))

        sendAll()

        assertEquals(1, server.records.size)
        assertEquals("from the web", db.events.values.single().notes)
    }

    @Test
    fun `an identical event of someone else is not taken for it`() = runTest {
        server.offline = true
        events.createEvent(event())
        server.offline = false
        server.records["web"] = Json.encodeToJsonElement(Event.serializer(), event().copy(id = "web")).jsonObject

        sendAll()

        assertEquals(2, server.records.size)
    }

    @Test
    fun `an edit after an unknown result goes after the original data`() = runTest {
        server.loseAnswers = true
        events.createEvent(event())
        server.offline = true
        events.updateEvent(event().copy(numPeople = 90))
        server.offline = false
        server.loseAnswers = false
        events = openApp()

        sendAll()

        assertEquals(1, server.creations.toSet().size)
        assertEquals("90", server.updates.single().getValue("num_people").jsonPrimitive.content)
        assertEquals(listOf("90"), people())
        assertOneSyncedEvent()
    }

    @Test
    fun `an edit that could not follow the creation is sent later as an update`() = runTest {
        server.loseAnswers = true
        events.createEvent(event())
        server.offline = true
        events.updateEvent(event().copy(numPeople = 90))
        server.offline = false
        server.loseAnswers = false
        server.refuse = { method, _ -> method == HttpMethod.Put }
        assertThrows<SolennixException.Server> { sendAll() }
        assertEquals(listOf("server-1" to SyncStatus.PENDING_UPDATE), db.events.values.map { it.id to it.syncStatus })
        server.refuse = { _, _ -> false }
        events = openApp()

        sendAll()

        assertEquals(listOf("90"), people())
        assertOneSyncedEvent()
    }

    @Test
    fun `if the original data is refused the edited event is created`() = runTest {
        server.offline = true
        events.createEvent(event())
        events.updateEvent(event().copy(numPeople = 90))
        server.offline = false
        server.refuse = { _, body -> body?.get("num_people")?.jsonPrimitive?.content == "80" }

        sendAll()

        assertEquals(listOf("90"), people())
        assertTrue(server.updates.isEmpty())
        assertOneSyncedEvent()
    }

    @Test
    fun `a server failure is shown and the event stays queued with its key`() = runTest {
        server.failCreations = HttpStatusCode.ServiceUnavailable
        assertThrows<SolennixException.Server> { events.createEvent(event()) }
        assertThrows<SolennixException.Server> { sendAll() }
        server.failCreations = null

        sendAll()

        assertEquals(3, server.creations.size)
        assertEquals(1, server.creations.toSet().size)
        assertOneSyncedEvent()
    }

    @Test
    fun `a proxy timeout keeps the event with its key`() = runTest {
        server.failCreations = HttpStatusCode.RequestTimeout
        assertThrows<SolennixException.Server> { events.createEvent(event()) }

        assertNotNull(db.events.getValue("local").idempotencyKey)
    }

    @Test
    fun `an event is not created again because its detail could not be read`() = runTest {
        server.loseAnswers = true
        events.createEvent(event())
        server.loseAnswers = false
        server.detailFails = true

        sendAll()

        assertEquals(1, server.creations.toSet().size)
        assertEquals(1, server.records.size)
        assertOneSyncedEvent()
    }

    @Test
    fun `an event refused after a server failure is not kept`() = runTest {
        server.failCreations = HttpStatusCode.ServiceUnavailable
        assertThrows<SolennixException.Server> { events.createEvent(event()) }
        server.failCreations = null
        server.refuse = { _, _ -> true }

        assertThrows<SolennixException.Server> { events.createEvent(event().copy(numPeople = 90)) }

        assertTrue(db.events.isEmpty())
    }

    @Test
    fun `an event saved offline is kept although the server refuses it later`() = runTest {
        server.failCreations = HttpStatusCode.ServiceUnavailable
        assertThrows<SolennixException.Server> { events.createEvent(event()) }
        server.failCreations = null
        server.offline = true
        events.createEvent(event())
        server.offline = false
        server.refuse = { _, _ -> true }

        assertThrows<SolennixException.Server> { events.createEvent(event()) }

        assertEquals(listOf("local"), db.events.keys.toList())
    }

    @Test
    fun `an edited event whose original was deleted and is now refused is created with the new key`() = runTest {
        server.loseAnswers = true
        events.createEvent(event())
        server.offline = true
        events.updateEvent(event().copy(clientId = "client-2"))
        server.offline = false
        server.loseAnswers = false
        server.records.clear()
        server.refuse = { _, body -> body?.get("client_id")?.jsonPrimitive?.content == "client-1" }

        sendAll()

        assertEquals(listOf("client-2"), server.records.values.map { it.getValue("client_id").jsonPrimitive.content })
        assertEquals(2, server.creations.map { it.key }.toSet().size)
        assertOneSyncedEvent()
    }

    @Test
    fun `a new event the server refuses is not kept`() = runTest {
        for (status in listOf(HttpStatusCode.BadRequest, HttpStatusCode.Forbidden, HttpStatusCode.TooManyRequests)) {
            server.failCreations = status
            assertThrows<SolennixException> { events.createEvent(event()) }
            assertTrue(db.events.isEmpty(), "$status")
        }
    }

    @Test
    fun `an event deleted while it was still queued is created again`() = runTest {
        server.loseAnswers = true
        events.createEvent(event())
        server.loseAnswers = false
        events.syncEvents()
        // It is listed twice, and the user deletes one.
        events.deleteEvent("server-1")

        sendAll()

        assertEquals(1, server.records.size)
        assertEquals(2, server.creations.map { it.key }.toSet().size)
        assertOneSyncedEvent()
    }

    @Test
    fun `an event queued by an earlier version is looked up by content and then gets a key`() = runTest {
        // The server rounds the total, and escapes and trims the texts.
        val tried = event().copy(totalAmount = 1159.9884, notes = "Ana & \"Luis\" <3", location = "Salón d'Or ")
        db.events["local"] = tried.copy(numPeople = 90).asEntity(SyncStatus.PENDING_INSERT)
            .copy(sentAs = Json.encodeToString(tried))
        db.events["other"] = event().copy(id = "other", numPeople = 30).asEntity(SyncStatus.PENDING_INSERT)
        server.records["web"] = Json.encodeToJsonElement(
            Event.serializer(),
            tried.copy(
                id = "web", totalAmount = 1159.99, notes = "Ana &amp; &#34;Luis&#34; &lt;3", location = "Salón d&#39;Or"
            )
        ).jsonObject

        sendAll()

        assertEquals(listOf("90", "30"), people())
        assertNotNull(server.creations.single().key)
    }

    @Test
    fun `an earlier version's event keeps its key from the first send on`() = runTest {
        db.events["local"] = event().asEntity(SyncStatus.PENDING_INSERT)
        server.loseAnswers = true
        // The list of events arrives, the answer to the creation does not.
        server.onAnswer = { server.loseAnswers = server.creations.isNotEmpty() }
        server.loseAnswers = false
        assertThrows<SolennixException.Network> { sendAll() }
        server.onAnswer = {}
        server.loseAnswers = false
        events = openApp()

        sendAll()

        assertEquals(1, server.creations.toSet().size)
        assertEquals(1, server.records.size)
    }

    @Test
    fun `when the server may have forgotten the key the event is looked up by content`() = runTest {
        server.loseAnswers = true
        events.createEvent(event())
        server.loseAnswers = false
        server.forgetKeys()
        db.events.computeIfPresent("local") { _, row -> row.copy(idempotencyKeyAt = row.idempotencyKeyAt!! - KEY_LIFETIME_MS) }
        events = openApp()

        sendAll()

        assertEquals(1, server.creations.size)
        assertOneSyncedEvent()
    }

    @Test
    fun `the key survives while the account is away`() = runTest {
        mockkStatic(Log::class)
        every { Log.w(any(), any<String>(), any()) } returns 0
        val store = UnsentChangesStore(db.eventDao, db.clientDao, db.staffDao, db.unsentChangeDao)
        server.loseAnswers = true
        events.createEvent(event())
        server.loseAnswers = false
        store.hold("a")
        db.clearCache()
        store.restore("a")
        events = openApp()

        sendAll()

        assertEquals(1, server.creations.toSet().size)
        assertEquals(1, server.records.size)
    }

    private fun event() = Event(
        id = "local", clientId = "client-1", eventDate = "2027-03-10", startTime = "18:00", serviceType = "Boda",
        numPeople = 80, status = EventStatus.QUOTED, totalAmount = 500.0
    )
}

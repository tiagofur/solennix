package com.creapolis.solennix.core.data.repository

import android.content.Context
import com.creapolis.solennix.core.data.unsent.FakeDatabase
import com.creapolis.solennix.core.database.entity.SyncStatus
import com.creapolis.solennix.core.database.entity.asEntity
import com.creapolis.solennix.core.model.Client
import com.creapolis.solennix.core.model.Event
import com.creapolis.solennix.core.model.EventStatus
import com.creapolis.solennix.core.model.Staff
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.KtorClient
import com.creapolis.solennix.core.network.SolennixException
import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.plugins.contentnegotiation.ContentNegotiation
import io.ktor.client.plugins.defaultRequest
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import io.ktor.http.content.OutgoingContent
import io.ktor.http.contentType
import io.ktor.http.encodedPath
import io.ktor.http.headersOf
import io.ktor.serialization.kotlinx.json.json
import io.mockk.every
import io.mockk.mockk
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.delay
import kotlinx.coroutines.joinAll
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.assertThrows
import java.io.IOException

/** Changes made without a connection, sent later to a server that assigns its own ids. */
class OfflineChangesTest {

    private val json = Json { ignoreUnknownKeys = true; coerceInputValues = true }
    private val db = FakeDatabase()

    private val onServer = linkedMapOf<String, JsonObject>()
    private var offline = false
    private var loseAnswers = false
    private var roundsTotals = false
    private var refuse: (HttpMethod, JsonObject?) -> Boolean = { _, _ -> false }
    private var onAnswer: suspend () -> Unit = {}

    private val engine = MockEngine { request ->
        if (offline) throw IOException("offline")
        val id = request.url.encodedPath.substringAfterLast('/')
        var body = (request.body as? OutgoingContent.ByteArrayContent)?.bytes()?.decodeToString()
            ?.takeIf { it.isNotBlank() }?.let { json.parseToJsonElement(it).jsonObject }
        fun answer(text: String, status: HttpStatusCode = HttpStatusCode.OK) =
            respond(text, status, headersOf(HttpHeaders.ContentType, "application/json"))
        if (refuse(request.method, body)) {
            return@MockEngine answer("""{"error":"refused"}""", HttpStatusCode.BadRequest)
        }
        val result = when (request.method) {
            HttpMethod.Post -> {
                if (roundsTotals) body = JsonObject(body!! + ("total_amount" to JsonPrimitive(1159.99)))
                val newId = "server-${onServer.size + 1}"
                // Postgres returns the times with seconds.
                val times = listOf("start_time", "end_time").mapNotNull { key ->
                    (body!![key] as? JsonPrimitive)?.takeIf { it.isString }?.let { key to JsonPrimitive(it.content + ":00") }
                }
                JsonObject(body!! + times + ("id" to JsonPrimitive(newId))).also { onServer[newId] = it }.toString()
            }
            HttpMethod.Put -> {
                val stored = onServer[id] ?: return@MockEngine answer("""{"error":"x"}""", HttpStatusCode.NotFound)
                JsonObject(stored + body!! + ("id" to JsonPrimitive(id))).also { onServer[id] = it }.toString()
            }
            HttpMethod.Delete -> {
                onServer.remove(id) ?: return@MockEngine answer("""{"error":"x"}""", HttpStatusCode.NotFound)
                "{}"
            }
            else -> onServer.values.toString()
        }
        onAnswer()
        if (loseAnswers) throw IOException("lost")
        answer(result)
    }
    private val api = ApiService(
        mockk<KtorClient> {
            every { httpClient } returns HttpClient(engine) {
                expectSuccess = true
                install(ContentNegotiation) { json(json) }
                defaultRequest {
                    url("https://api.test/")
                    contentType(ContentType.Application.Json)
                }
            }
        },
        mockk<Context>(relaxed = true)
    )
    private val events = OfflineFirstEventRepository(db.eventDao, mockk(relaxed = true), api)
    private val clients = OfflineFirstClientRepository(db.clientDao, db.eventDao, api)
    private val staff = OfflineFirstStaffRepository(db.staffDao, api)

    private suspend fun sendAll() = events.getPendingEvents().forEach { events.sendPending(it) }

    private fun pending() = db.events.values.associate { it.id to it.syncStatus }.filterValues { it != SyncStatus.SYNCED }

    @Test
    fun `an event created offline is sent once and takes the server id`() = runTest {
        offline = true
        events.createEvent(event("local"))
        offline = false

        sendAll()
        sendAll()

        assertEquals(listOf("server-1"), onServer.keys.toList())
        assertEquals(mapOf("server-1" to SyncStatus.SYNCED), db.events.mapValues { it.value.syncStatus })
    }

    @Test
    fun `a creation whose answer was lost is not repeated`() = runTest {
        loseAnswers = true
        events.createEvent(event("local"))
        loseAnswers = false

        sendAll()

        assertEquals(listOf("server-1"), onServer.keys.toList())
        assertEquals(setOf("server-1"), db.events.keys.toSet())
    }

    @Test
    fun `retrying the form after a lost answer updates the event the server has`() = runTest {
        loseAnswers = true
        events.createEvent(event("local"))
        loseAnswers = false

        events.createEvent(event("local").copy(numPeople = 90))

        assertEquals("90", onServer.values.single().getValue("num_people").jsonPrimitive.content)
        assertTrue(pending().isEmpty())
    }

    @Test
    fun `a lost creation is recognised although the server rounds the total`() = runTest {
        loseAnswers = true
        roundsTotals = true
        events.createEvent(event("local").copy(totalAmount = 1159.9884))
        loseAnswers = false

        sendAll()

        assertEquals(1, onServer.size)
    }

    @Test
    fun `editing after a lost creation updates the event the server has`() = runTest {
        loseAnswers = true
        events.createEvent(event("local"))
        loseAnswers = false
        offline = true
        runCatching {
            events.updateEventWithItems(
                event("local").copy(numPeople = 90, depositPercent = 30.0), null, null
            )
        }
        offline = false

        sendAll()

        val saved = onServer.values.single()
        assertEquals("90", saved.getValue("num_people").jsonPrimitive.content)
        assertEquals("30.0", saved.getValue("deposit_percent").jsonPrimitive.content)
        assertTrue(pending().isEmpty())
    }

    @Test
    fun `retrying the form with changes before the queue was sent keeps the new version`() = runTest {
        offline = true
        events.createEvent(event("local"))
        offline = false

        events.createEvent(event("local").copy(numPeople = 90))
        sendAll()

        assertEquals("90", onServer.values.single().getValue("num_people").jsonPrimitive.content)
        assertEquals(90, db.events.values.single().numPeople)
        assertTrue(pending().isEmpty())
    }

    @Test
    fun `the form and the queue sending at once create one event`() = runTest {
        offline = true
        events.createEvent(event("local"))
        offline = false
        onAnswer = { delay(50) }

        listOf(launch { sendAll() }, launch { events.createEvent(event("local")) }).joinAll()

        assertEquals(1, onServer.size)
    }

    @Test
    fun `editing a queued event once online creates it with the edit`() = runTest {
        offline = true
        events.createEvent(event("local"))
        offline = false

        events.updateEvent(event("local").copy(numPeople = 90))

        assertEquals("90", onServer.values.single().getValue("num_people").jsonPrimitive.content)
        assertTrue(pending().isEmpty())
    }

    @Test
    fun `deleting a queued event never deletes an identical one from the server`() = runTest {
        offline = true
        events.createEvent(event("local"))
        offline = false
        // Created from the web and not downloaded yet.
        onServer["web"] = json.encodeToJsonElement(Event.serializer(), event("web")).jsonObject

        events.deleteEvent("local")
        sendAll()

        assertEquals(setOf("web"), onServer.keys.toSet())
        assertTrue(db.events.isEmpty())
    }

    @Test
    fun `a queued event is deleted here without connection`() = runTest {
        offline = true
        events.createEvent(event("local"))
        events.deleteEvent("local")
        assertTrue(db.events.isEmpty())
        offline = false

        sendAll()

        assertTrue(onServer.isEmpty() && db.events.isEmpty())
    }

    @Test
    fun `a lost creation is recognised although the server rewrites its texts`() = runTest {
        loseAnswers = true
        events.createEvent(event("local").copy(notes = "Ana & \"Luis\" <3", location = "Salón d'Or "))
        loseAnswers = false
        val stored = onServer.getValue("server-1")
        onServer["server-1"] = JsonObject(
            stored + ("notes" to JsonPrimitive("Ana &amp; &#34;Luis&#34; &lt;3")) +
                ("location" to JsonPrimitive("Salón d&#39;Or"))
        )

        sendAll()

        assertEquals(1, onServer.size)
    }

    @Test
    fun `two identical events created offline are both sent`() = runTest {
        offline = true
        events.createEvent(event("one"))
        events.createEvent(event("two"))
        offline = false

        sendAll()

        assertEquals(2, onServer.size)
    }

    @Test
    fun `an edit of the downloaded copy survives when the lost creation is recognised`() = runTest {
        loseAnswers = true
        events.createEvent(event("local"))
        loseAnswers = false
        events.syncEvents()
        offline = true
        events.updateEvent(event("server-1").copy(notes = "mine"))
        offline = false

        events.sendPending(events.getPendingEvents().single { it.event.id == "local" })

        assertEquals("mine", db.events.getValue("server-1").notes)
        assertEquals(mapOf("server-1" to SyncStatus.PENDING_UPDATE), pending())
    }

    @Test
    fun `deleting the downloaded duplicate of a lost creation keeps one event`() = runTest {
        loseAnswers = true
        events.createEvent(event("local"))
        loseAnswers = false
        events.syncEvents()
        offline = true
        events.deleteEvent("server-1")
        offline = false

        sendAll()

        assertEquals(setOf("server-1"), onServer.keys.toSet())
        assertEquals(mapOf("server-1" to SyncStatus.SYNCED), db.events.mapValues { it.value.syncStatus })
    }

    @Test
    fun `a queued event the server refuses can be corrected online`() = runTest {
        offline = true
        events.createEvent(event("local"))
        offline = false
        refuse = { _, body -> body?.get("num_people")?.jsonPrimitive?.content == "80" }

        events.updateEvent(event("local").copy(numPeople = 90))

        assertEquals("90", onServer.values.single().getValue("num_people").jsonPrimitive.content)
    }

    @Test
    fun `a screen that holds the local id still finds the event`() = runTest {
        offline = true
        events.createEvent(event("local"))
        offline = false
        sendAll()

        assertEquals("server-1", events.getEvent("local")?.id)
    }

    @Test
    fun `deleting an event while it is being created deletes it on the server`() = runTest {
        offline = true
        events.createEvent(event("local"))
        offline = false
        val sending = CompletableDeferred<Unit>()
        onAnswer = { if (onServer.isNotEmpty()) sending.complete(Unit); delay(50) }
        val upload = launch { sendAll() }
        sending.await()

        events.deleteEvent("local")
        upload.join()

        assertTrue(onServer.isEmpty() && db.events.isEmpty())
    }

    @Test
    fun `a creation that cannot be sent is reported to the uploader`() = runTest {
        offline = true
        events.createEvent(event("local"))

        assertThrows<SolennixException.Network> { sendAll() }
    }

    @Test
    fun `an edit of unknown currency keeps the one on the server`() = runTest {
        stored("e1")
        onServer["e1"] = JsonObject(onServer.getValue("e1") + ("currency" to JsonPrimitive("USD")))
        db.events["e1"] = event("e1").copy(notes = "new").asEntity(SyncStatus.PENDING_UPDATE).copy(currency = null)

        sendAll()

        assertEquals("USD", onServer.getValue("e1").getValue("currency").jsonPrimitive.content)
    }

    @Test
    fun `retrying the form after the queue was sent updates the same event`() = runTest {
        offline = true
        events.createEvent(event("local"))
        offline = false
        sendAll()

        events.createEvent(event("local").copy(numPeople = 90))

        assertEquals("90", onServer.values.single().getValue("num_people").jsonPrimitive.content)
    }

    @Test
    fun `an event created and edited offline is sent as one creation`() = runTest {
        offline = true
        events.createEvent(event("local"))
        runCatching { events.updateEventWithItems(event("local").copy(numPeople = 90), null, null) }
        offline = false

        sendAll()

        assertEquals("90", onServer.values.single().getValue("num_people").jsonPrimitive.content)
        assertTrue(pending().isEmpty())
    }

    @Test
    fun `an edit made offline reaches the server with its status and total`() = runTest {
        stored("e1")
        offline = true
        events.updateEvent(event("e1").copy(notes = "new", status = EventStatus.CONFIRMED, totalAmount = 700.0))
        offline = false

        sendAll()

        val saved = onServer.getValue("e1")
        assertEquals(
            listOf("new", "confirmed", "700.0"),
            listOf("notes", "status", "total_amount").map { saved.getValue(it).jsonPrimitive.content }
        )
        assertTrue(pending().isEmpty())
    }

    @Test
    fun `a refused edit stays queued and changes nothing on the server`() = runTest {
        stored("e1")
        offline = true
        val edited = event("e1").copy(notes = "new", status = EventStatus.COMPLETED)
        events.updateEvent(edited)
        offline = false
        refuse = { _, body -> body?.containsKey("status") == true }

        assertThrows<SolennixException.Server> { sendAll() }

        // Nothing was applied, so retrying does not overwrite what others change there.
        assertEquals(event("e1"), json.decodeFromJsonElement(Event.serializer(), onServer.getValue("e1")))
        assertEquals(edited.asEntity(SyncStatus.PENDING_UPDATE), db.events["e1"])
    }

    @Test
    fun `an edit made while the creation is being sent is kept under the server id`() = runTest {
        offline = true
        events.createEvent(event("local"))
        offline = false
        onAnswer = { db.events.computeIfPresent("local") { _, row -> row.copy(notes = "later") } }

        sendAll()

        assertEquals(mapOf("server-1" to SyncStatus.PENDING_UPDATE), pending())
        assertEquals("later", db.events.getValue("server-1").notes)
        assertNull(db.events["local"])
    }

    @Test
    fun `a deletion made while an edit is being sent is kept`() = runTest {
        stored("e1")
        offline = true
        events.updateEvent(event("e1").copy(notes = "new"))
        offline = false
        onAnswer = { db.eventDao.updateSyncStatus("e1", SyncStatus.PENDING_DELETE) }

        sendAll()

        assertEquals(mapOf("e1" to SyncStatus.PENDING_DELETE), pending())
    }

    @Test
    fun `deletions are queued offline and sent later`() = runTest {
        stored("e1")
        onServer["c1"] = JsonObject(emptyMap())
        onServer["s1"] = JsonObject(emptyMap())
        db.clients["c1"] = client.asEntity()
        db.staff["s1"] = member.asEntity()
        offline = true
        events.deleteEvent("e1")
        clients.deleteClient("c1")
        staff.deleteStaff("s1")
        offline = false
        assertEquals(3, onServer.size)

        sendAll()
        clients.getPendingDeletions().forEach { clients.sendDeletion(it.id) }
        staff.getPendingDeletions().forEach { staff.sendDeletion(it.id) }

        assertTrue(onServer.isEmpty())
        assertTrue(db.events.isEmpty() && db.clients.isEmpty() && db.staff.isEmpty())
    }

    @Test
    fun `a deletion the server refuses is reported and not queued`() = runTest {
        stored("e1")
        db.clients["c1"] = client.asEntity()
        db.staff["s1"] = member.asEntity()
        refuse = { method, _ -> method == HttpMethod.Delete }

        assertThrows<SolennixException.Server> { events.deleteEvent("e1") }
        assertThrows<SolennixException.Server> { clients.deleteClient("c1") }
        assertThrows<SolennixException.Server> { staff.deleteStaff("s1") }

        assertTrue(pending().isEmpty())
        assertEquals(SyncStatus.SYNCED, db.clients.getValue("c1").syncStatus)
        assertEquals(SyncStatus.SYNCED, db.staff.getValue("s1").syncStatus)
    }

    @Test
    fun `deleting what the server no longer has removes it here`() = runTest {
        db.events["e1"] = event("e1").asEntity()

        events.deleteEvent("e1")

        assertTrue(db.events.isEmpty())
    }

    @Test
    fun `a download keeps the changes that were not sent`() = runTest {
        stored("e1")
        db.events["e1"] = event("e1").copy(notes = "mine").asEntity(SyncStatus.PENDING_UPDATE)
        db.clients["c1"] = client.asEntity(SyncStatus.PENDING_DELETE)
        db.staff["s1"] = member.asEntity(SyncStatus.PENDING_DELETE)

        events.syncEvents()
        db.clientDao.syncClients(listOf(client.asEntity()))
        db.staffDao.saveFromServer(listOf(member.asEntity()))

        assertEquals("mine", db.events.getValue("e1").notes)
        assertEquals(SyncStatus.PENDING_DELETE, db.clients.getValue("c1").syncStatus)
        assertEquals(SyncStatus.PENDING_DELETE, db.staff.getValue("s1").syncStatus)
    }

    /** An event that both the server and the phone have. */
    private fun stored(id: String) {
        onServer[id] = json.encodeToJsonElement(Event.serializer(), event(id)).jsonObject
        db.events[id] = event(id).asEntity()
    }

    private val client = Client(id = "c1", userId = "a", name = "Ana", phone = "1")
    private val member = Staff(id = "s1", userId = "a", name = "Luis")

    private fun event(id: String) = Event(
        id = id, clientId = "client-1", eventDate = "2027-03-10", startTime = "18:00", serviceType = "Boda",
        numPeople = 80, status = EventStatus.QUOTED, totalAmount = 500.0
    )
}

package com.creapolis.solennix.core.data.repository

import io.mockk.coEvery
import android.content.Context
import com.creapolis.solennix.core.database.dao.EventDao
import com.creapolis.solennix.core.database.dao.EventItemDao
import com.creapolis.solennix.core.database.entity.SyncStatus
import com.creapolis.solennix.core.model.Event
import com.creapolis.solennix.core.model.EventProduct
import com.creapolis.solennix.core.model.EventStatus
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
import io.ktor.http.headersOf
import io.ktor.serialization.kotlinx.json.json
import io.mockk.coVerify
import io.mockk.every
import io.mockk.mockk
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.double
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.assertThrows
import java.io.IOException
import kotlin.math.abs

/**
 * Edits an event through the real [ApiService] encoding against a fake server that
 * applies the backend's UpdateEvent rule: a total_amount that does not match the
 * lines stored at that moment is rejected with 400.
 */
class EventRepositoryUpdateTotalsTest {

    private val json = Json { ignoreUnknownKeys = true; isLenient = true; encodeDefaults = false; coerceInputValues = true }
    private val jsonHeaders = headersOf(HttpHeaders.ContentType, "application/json")

    private var storedEvent = json.encodeToJsonElement(Event.serializer(), event(total = 1000.0)).jsonObject
    private var storedProducts = JsonArray(listOf(json.parseToJsonElement("""{"quantity":1,"unit_price":1000}""")))
    private val eventBodies = mutableListOf<JsonObject>()
    private val calls = mutableListOf<String>()
    private var itemsBody: JsonObject? = null
    private var offlineAfterItems = false
    private var paid = Double.MAX_VALUE
    private val eventDao = mockk<EventDao>(relaxed = true) {
        coEvery { replace(any(), any()) } answers { callOriginal() }
    }

    private val engine = MockEngine { request ->
        val path = request.url.encodedPath
        if (offlineAfterItems && "items" in calls) throw IOException("offline")
        if (request.method != HttpMethod.Put) return@MockEngine respond("[]", HttpStatusCode.OK, jsonHeaders)
        val body = json.parseToJsonElement(
            (request.body as OutgoingContent.ByteArrayContent).bytes().decodeToString()
        ).jsonObject
        if (path.endsWith("/items")) {
            calls += "items"
            itemsBody = body
            storedProducts = body.getValue("products").jsonArray
            return@MockEngine respond("""{"status":"ok"}""", HttpStatusCode.OK, jsonHeaders)
        }
        calls += "event"
        eventBodies += body
        val merged = JsonObject(storedEvent + body)
        val linesTotal = storedProducts.sumOf {
            it.jsonObject.number("quantity") * it.jsonObject.number("unit_price")
        } * (1 - merged.number("discount") / 100)
        val sentTotal = body["total_amount"]?.jsonPrimitive?.double
        if (sentTotal != null && storedProducts.isNotEmpty() && abs(sentTotal - linesTotal) > 0.01) {
            return@MockEngine respond(
                """{"error":"total_amount mismatch: client sent $sentTotal but server computed $linesTotal from line items"}""",
                HttpStatusCode.BadRequest, jsonHeaders
            )
        }
        if (body["status"]?.jsonPrimitive?.content == "completed" && paid < merged.number("total_amount")) {
            return@MockEngine respond("{\"error\":\"pending balance\"}", HttpStatusCode.BadRequest, jsonHeaders)
        }
        storedEvent = merged
        respond(merged.toString(), HttpStatusCode.OK, jsonHeaders)
    }

    private val repository = OfflineFirstEventRepository(
        eventDao,
        mockk<EventItemDao>(relaxed = true),
        ApiService(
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
    )

    @Test
    fun `changing the products of an event is accepted by the server`() = runTest {
        save(event(total = 2000.0), listOf(product(quantity = 2.0)))

        assertEquals(2000.0, storedEvent.number("total_amount"))
    }

    @Test
    fun `event data goes first and status and totals go last`() = runTest {
        save(event(total = 2000.0), listOf(product(quantity = 2.0)))

        assertEquals(listOf("event", "items", "event"), calls)
        assertEquals("2027-03-10", eventBodies.first().getValue("event_date").jsonPrimitive.content)
        assertTrue(eventBodies.first().keys.none { it in TOTALS_KEYS })
        assertEquals(TOTALS_KEYS, eventBodies.last().keys)
    }

    @Test
    fun `a refused status still saves the new total`() = runTest {
        paid = 1000.0

        assertThrows<SolennixException> {
            save(event(total = 2000.0).copy(status = EventStatus.COMPLETED), listOf(product(quantity = 2.0)))
        }

        // The lines are already stored: with the old total the event would look paid.
        assertEquals(2000.0, storedEvent.number("total_amount"))
        assertTrue("status" !in eventBodies.last())
        coVerify {
            eventDao.insertEvents(match {
                it.single().syncStatus == SyncStatus.SYNCED && it.single().totalAmount == 2000.0
            })
        }
    }

    @Test
    fun `removing every line sends an explicit zero total`() = runTest {
        save(event(total = 0.0), emptyList())

        assertEquals(0.0, storedEvent.number("total_amount"))
    }

    @Test
    fun `clearing the discount reaches the server along with the new total`() = runTest {
        storedEvent = JsonObject(storedEvent + ("discount" to JsonPrimitive(10.0)) + ("total_amount" to JsonPrimitive(900.0)))

        save(event(total = 2000.0), listOf(product(quantity = 2.0)))

        assertEquals(0.0, storedEvent.number("discount"))
        assertEquals(2000.0, storedEvent.number("total_amount"))
    }

    @Test
    fun `losing the connection before the totals queues them for the next sync`() = runTest {
        offlineAfterItems = true

        assertThrows<SolennixException.Network> {
            save(event(total = 2000.0), listOf(product(quantity = 2.0)))
        }

        coVerify {
            eventDao.insertEvents(match {
                it.single().syncStatus == SyncStatus.PENDING_UPDATE && it.single().totalAmount == 2000.0
            })
        }
    }

    @Test
    fun `lists that were not loaded are left out and empty ones are sent`() = runTest {
        repository.updateEventWithItems(
            event(total = 1000.0), listOf(product(quantity = 1.0)), emptyList(),
            equipment = null, supplies = emptyList(), staff = emptyList()
        )

        assertEquals(setOf("products", "extras", "supplies", "staff"), itemsBody?.keys)
    }

    @Test
    fun `without the stored lines no list is sent`() = runTest {
        repository.updateEventWithItems(event(total = 1000.0), null, null, staff = emptyList())

        assertEquals(listOf("event", "event"), calls)
    }

    private suspend fun save(event: Event, products: List<EventProduct>) {
        repository.updateEventWithItems(event, products, emptyList())
    }

    private fun JsonObject.number(key: String) = this[key]?.jsonPrimitive?.double ?: 0.0

    private fun product(quantity: Double) = EventProduct(
        id = "line-1", eventId = "event-1", productId = "p1", quantity = quantity,
        unitPrice = 1000.0, discount = 0.0, totalPrice = quantity * 1000.0, createdAt = ""
    )

    private fun event(total: Double) = Event(
        id = "event-1", clientId = "client-1", eventDate = "2027-03-10", serviceType = "Boda",
        numPeople = 100, status = EventStatus.QUOTED, totalAmount = total
    )

    private companion object {
        val TOTALS_KEYS = setOf("status", "tax_amount", "total_amount")
    }
}

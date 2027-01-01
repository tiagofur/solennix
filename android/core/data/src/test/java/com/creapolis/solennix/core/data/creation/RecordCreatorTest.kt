package com.creapolis.solennix.core.data.creation

import com.creapolis.solennix.core.data.repository.DefaultStaffTeamRepository
import com.creapolis.solennix.core.data.repository.FakeServer
import com.creapolis.solennix.core.data.repository.OfflineFirstClientRepository
import com.creapolis.solennix.core.data.repository.OfflineFirstInventoryRepository
import com.creapolis.solennix.core.data.repository.OfflineFirstPaymentRepository
import com.creapolis.solennix.core.data.repository.OfflineFirstProductRepository
import com.creapolis.solennix.core.data.repository.OfflineFirstStaffRepository
import com.creapolis.solennix.core.data.unsent.FakeDatabase
import com.creapolis.solennix.core.model.Client
import com.creapolis.solennix.core.model.InventoryItem
import com.creapolis.solennix.core.model.InventoryType
import com.creapolis.solennix.core.model.Payment
import com.creapolis.solennix.core.model.Product
import com.creapolis.solennix.core.model.Staff
import com.creapolis.solennix.core.model.StaffTeam
import com.creapolis.solennix.core.network.SolennixException
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import io.mockk.mockk
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.jsonPrimitive
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNotNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.assertThrows
import java.util.UUID

/** The records that are not queued offline: saving again after a failure creates only one. */
class RecordCreatorTest {

    private val db = FakeDatabase()
    private val server = FakeServer()
    private val api = server.api
    private val creator = RecordCreator(db.creationAttemptDao, api)
    private val clients = OfflineFirstClientRepository(db.clientDao, db.eventDao, api, creator)
    private val staff = OfflineFirstStaffRepository(mockk(relaxed = true), api, creator)
    private val payments = OfflineFirstPaymentRepository(mockk(relaxed = true), api, creator)

    private val client = Client(id = "form", name = "Ana", phone = "5512345678")

    private suspend fun loseAnswer(create: suspend () -> Unit) {
        server.loseAnswers = true
        assertThrows<SolennixException.Network> { create() }
        server.loseAnswers = false
    }

    @Test
    fun `every kind of record is created once after a lost answer`() = runTest {
        val products = OfflineFirstProductRepository(mockk(relaxed = true), api, creator)
        val inventory = OfflineFirstInventoryRepository(mockk(relaxed = true), api, creator)
        val teams = DefaultStaffTeamRepository(api, creator)
        val kinds = mapOf<String, suspend () -> Unit>(
            "/clients" to { clients.createClient(client) },
            "/products" to { products.createProduct(Product(id = "form", name = "Menú", category = "x", basePrice = 1.0)) },
            "/inventory" to {
                inventory.createInventoryItem(
                    InventoryItem(
                        id = "form", ingredientName = "Sal", currentStock = 1.0, minimumStock = 1.0, unit = "kg",
                        type = InventoryType.INGREDIENT
                    )
                )
            },
            "/payments" to { payments.createPayment(payment(500.0)) },
            "/staff" to { staff.createStaff(Staff(id = "form", name = "Luis")) },
            "/staff/teams" to { teams.createTeam(StaffTeam(id = "form", name = "Meseros")) },
            "/unavailable-dates" to { staff.createMyUnavailableDate("2027-03-10", "2027-03-10") }
        )
        for ((path, create) in kinds) {
            server.records.clear()
            server.creations.clear()

            server.detailFails = false
            loseAnswer(create)
            val stored = db.attempts.values.single()
            server.detailFails = true
            create()

            assertEquals(listOf(path, path), server.creations.map { it.path })
            assertEquals(setOf(stored.idempotencyKey), server.creations.map { it.key }.toSet(), path)
            assertNotNull(UUID.fromString(stored.idempotencyKey))
            assertEquals(1, server.records.size, path)
            assertTrue(db.attempts.isEmpty(), path)
        }
    }

    @Test
    fun `the key and the data are stored before sending`() = runTest {
        var wasStored = false
        server.onAnswer = { wasStored = db.attempts.values.single().idempotencyKey == server.creations.single().key }

        clients.createClient(client)

        assertTrue(wasStored)
    }

    @Test
    fun `correcting the form after an unknown result updates the same record`() = runTest {
        loseAnswer { clients.createClient(client) }

        val saved = clients.createClient(client.copy(phone = "5500000000"))

        assertEquals(1, server.creations.toSet().size)
        assertEquals("5500000000", server.records.values.single().getValue("phone").jsonPrimitive.content)
        assertEquals("server-1" to "5500000000", saved.id to saved.phone)
        assertTrue(db.attempts.isEmpty())
    }

    @Test
    fun `if the correction fails the next attempt still updates the same record`() = runTest {
        loseAnswer { clients.createClient(client) }
        server.refuse = { method, _ -> method == HttpMethod.Put }
        assertThrows<SolennixException.Server> { clients.createClient(client.copy(phone = "1")) }
        server.refuse = { _, _ -> false }

        clients.createClient(client.copy(phone = "2"))

        assertEquals("2", server.records.values.single().getValue("phone").jsonPrimitive.content)
    }

    @Test
    fun `if the first data was never accepted the corrected record is created`() = runTest {
        server.offline = true
        assertThrows<SolennixException.Network> { clients.createClient(client.copy(phone = "bad")) }
        server.offline = false
        server.refuse = { _, body -> body?.get("phone")?.jsonPrimitive?.content == "bad" }

        clients.createClient(client)

        assertEquals("5512345678", server.records.values.single().getValue("phone").jsonPrimitive.content)
        assertTrue(server.updates.isEmpty() && db.attempts.isEmpty())
    }

    @Test
    fun `refused data is forgotten`() = runTest {
        server.refuse = { _, _ -> true }

        assertThrows<SolennixException.Server> { clients.createClient(client) }

        assertTrue(db.attempts.isEmpty())
    }

    @Test
    fun `a failure that says nothing about the earlier attempt keeps its key`() = runTest {
        loseAnswer { clients.createClient(client) }
        for (status in listOf(503, 429, 403, 401)) {
            server.failCreations = HttpStatusCode.fromValue(status)
            assertThrows<SolennixException> { clients.createClient(client) }
        }
        server.failCreations = null

        clients.createClient(client)

        assertEquals(1, server.creations.toSet().size)
        assertEquals(1, server.records.size)
    }

    @Test
    fun `typing the same client again in a new form does not duplicate it`() = runTest {
        loseAnswer { clients.createClient(client) }

        clients.createClient(client.copy(id = "another form"))

        assertEquals(1, server.records.size)
        assertTrue(db.attempts.isEmpty())
    }

    @Test
    fun `two equal payments that were both confirmed are two payments`() = runTest {
        payments.createPayment(payment(500.0))
        payments.createPayment(payment(500.0))

        assertEquals(2, server.records.size)
    }

    @Test
    fun `correcting a payment in the form that stayed open updates it`() = runTest {
        loseAnswer { payments.createPayment(payment(500.0).copy(id = "form")) }

        val saved = payments.createPayment(payment(300.0).copy(id = "form", paymentMethod = "transfer"))

        assertEquals(listOf("300.0"), server.records.values.map { it.getValue("amount").jsonPrimitive.content })
        assertEquals("server-1" to "transfer", saved.id to saved.paymentMethod)
    }

    @Test
    fun `another payment after a lost answer never changes the first one`() = runTest {
        loseAnswer { payments.createPayment(payment(500.0)) }

        payments.createPayment(payment(300.0))

        assertEquals(listOf("500.0", "300.0"), server.records.values.map { it.getValue("amount").jsonPrimitive.content })
    }

    @Test
    fun `a record deleted after the lost answer is created again with a new key`() = runTest {
        loseAnswer { payments.createPayment(payment(500.0)) }
        server.records.clear()
        db.attempts.replaceAll { _, attempt -> attempt.copy(createdAt = attempt.createdAt - 1000) }
        val before = db.attempts.values.single()
        var stored = before
        server.onAnswer = { stored = db.attempts.values.single() }

        payments.createPayment(payment(500.0))

        assertEquals(1, server.records.size)
        assertEquals(2, server.creations.map { it.key }.toSet().size)
        assertTrue(stored.idempotencyKey != before.idempotencyKey && stored.createdAt > before.createdAt)
    }

    @Test
    fun `a corrected record whose original was deleted is created with the current data`() = runTest {
        loseAnswer { clients.createClient(client.copy(phone = "bad")) }
        server.records.clear()
        server.refuse = { _, body -> body?.get("phone")?.jsonPrimitive?.content == "bad" }

        clients.createClient(client)

        assertEquals("5512345678", server.records.values.single().getValue("phone").jsonPrimitive.content)
        assertTrue(server.updates.isEmpty() && db.attempts.isEmpty())
    }

    @Test
    fun `attempts older than the keys of the server are deleted`() = runTest {
        loseAnswer { clients.createClient(client) }
        db.attempts.replaceAll { _, attempt -> attempt.copy(createdAt = attempt.createdAt - KEY_LIFETIME_MS - 1000) }

        clients.createClient(client.copy(id = "x", name = "Luis"))

        assertTrue(db.attempts.isEmpty())
    }

    private fun payment(amount: Double) =
        Payment(eventId = "e1", amount = amount, paymentDate = "2027-03-10", paymentMethod = "cash")
}

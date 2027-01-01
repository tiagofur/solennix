package com.creapolis.solennix.core.data.unsent

import android.util.Log
import com.creapolis.solennix.core.database.entity.SyncStatus
import com.creapolis.solennix.core.database.entity.UnsentChange
import com.creapolis.solennix.core.database.entity.UnsentChangeType
import com.creapolis.solennix.core.database.entity.asEntity
import com.creapolis.solennix.core.model.Client
import com.creapolis.solennix.core.model.Event
import com.creapolis.solennix.core.model.EventStatus
import com.creapolis.solennix.core.model.Staff
import io.mockk.every
import io.mockk.mockkStatic
import io.mockk.unmockkAll
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

class UnsentChangesStoreTest {

    private val db = FakeDatabase()
    private val store = UnsentChangesStore(db.eventDao, db.clientDao, db.staffDao, db.unsentChangeDao)

    private val created = event("new", userId = "").asEntity(SyncStatus.PENDING_INSERT)
        .copy(sentAs = "{}", idempotencyKey = "k", idempotencyKeyAt = 7)
    private val edited = event("edited", userId = "a").asEntity(SyncStatus.PENDING_UPDATE)
    private val client = Client(id = "c1", userId = "a", name = "Ana", phone = "1").asEntity(SyncStatus.PENDING_DELETE)
    private val member = Staff(id = "s1", userId = "a", name = "Luis").asEntity(SyncStatus.PENDING_DELETE)

    @BeforeEach
    fun setUp() {
        mockkStatic(Log::class)
        every { Log.w(any(), any<String>(), any()) } returns 0
        listOf(created, edited, event("synced", userId = "a").asEntity()).forEach { db.events[it.id] = it }
        db.clients["c1"] = client
        db.staff["s1"] = member
    }

    @AfterEach
    fun tearDown() = unmockkAll()

    @Test
    fun `unsent changes come back unchanged for their account and only once`() = runTest {
        store.hold("a")
        db.clearCache()

        store.restore("a")

        assertEquals(mapOf("new" to created.copy(userId = "a"), "edited" to edited), db.events.toMap())
        assertEquals(listOf(client), db.clients.values.toList())
        assertEquals(listOf(member), db.staff.values.toList())
        assertTrue(db.held.isEmpty())
    }

    @Test
    fun `another account gets nothing and they stay held`() = runTest {
        store.hold("a")
        db.clearCache()

        store.restore("b")

        assertTrue(db.events.isEmpty() && db.clients.isEmpty() && db.staff.isEmpty())
        assertEquals(4, db.held.size)
    }

    @Test
    fun `a change that names its user is never held for someone else`() = runTest {
        store.hold("b")

        assertEquals("a", db.held.single { it.entityId == "edited" }.accountId)
    }

    @Test
    fun `without a saved account the cached data tells whose they are`() = runTest {
        store.hold(null)

        assertEquals("a", db.held.single { it.entityId == "new" }.accountId)
    }

    @Test
    fun `changes brought back can be held again if the sign-in is interrupted`() = runTest {
        store.hold("a")
        db.clearCache()
        store.restore("a")
        db.clients.clear()

        store.hold(null)

        assertEquals(setOf("new", "edited", "s1"), db.held.map { it.entityId }.toSet())
    }

    @Test
    fun `discarding removes the changes of that account only`() = runTest {
        store.hold("a")
        db.held += UnsentChange("b", UnsentChangeType.EVENT, "x", SyncStatus.PENDING_DELETE, "{}")

        store.discard("a")

        assertEquals(listOf("b"), db.held.map { it.accountId })
    }

    @Test
    fun `one that cannot be read does not block the others and is not deleted`() = runTest {
        store.hold("a")
        db.held += UnsentChange("a", UnsentChangeType.EVENT, "broken", SyncStatus.PENDING_UPDATE, "{")
        db.clearCache()

        store.restore("a")

        assertEquals(setOf("new", "edited"), db.events.keys.toSet())
        assertEquals(listOf("broken"), db.held.map { it.entityId })
    }

    private fun event(id: String, userId: String) = Event(
        id = id, userId = userId, clientId = "c1", eventDate = "2027-03-10", startTime = "18:00",
        serviceType = "Boda", numPeople = 80, status = EventStatus.QUOTED, totalAmount = 500.5,
        notes = "sin gluten", currency = "USD"
    )
}

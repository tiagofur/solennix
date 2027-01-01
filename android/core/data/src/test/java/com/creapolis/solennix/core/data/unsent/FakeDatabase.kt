package com.creapolis.solennix.core.data.unsent

import com.creapolis.solennix.core.database.dao.ClientDao
import com.creapolis.solennix.core.database.dao.CreationAttemptDao
import com.creapolis.solennix.core.database.dao.EventDao
import com.creapolis.solennix.core.database.dao.StaffDao
import com.creapolis.solennix.core.database.dao.UnsentChangeDao
import com.creapolis.solennix.core.database.entity.CachedClient
import com.creapolis.solennix.core.database.entity.CachedEvent
import com.creapolis.solennix.core.database.entity.CachedStaff
import com.creapolis.solennix.core.database.entity.CreationAttempt
import com.creapolis.solennix.core.database.entity.SyncStatus
import com.creapolis.solennix.core.database.entity.UnsentChange
import io.mockk.mockk

/** Tables in memory. The rules written in the DAOs themselves run for real. */
class FakeDatabase {
    val events = linkedMapOf<String, CachedEvent>()
    val clients = linkedMapOf<String, CachedClient>()
    val staff = linkedMapOf<String, CachedStaff>()
    val held = mutableListOf<UnsentChange>()
    val attempts = linkedMapOf<String, CreationAttempt>()

    fun clearCache() {
        events.clear()
        clients.clear()
        staff.clear()
    }

    val eventDao: EventDao = object : EventDao by mockk<EventDao>(relaxed = true) {
        override suspend fun getEvent(id: String) = events[id]
        override suspend fun getPendingEvents() = events.values.filter { it.syncStatus != SyncStatus.SYNCED }
        override suspend fun insertEvents(events: List<CachedEvent>) = events.forEach { this@FakeDatabase.events[it.id] = it }
        override suspend fun deleteEvent(event: CachedEvent) { events.remove(event.id) }
        override suspend fun updateSyncStatus(id: String, status: SyncStatus) {
            events.computeIfPresent(id) { _, row -> row.copy(syncStatus = status) }
        }
        override suspend fun updateCreation(id: String, sentAs: String?, idempotencyKey: String?, idempotencyKeyAt: Long?) {
            events.computeIfPresent(id) { _, row ->
                row.copy(sentAs = sentAs, idempotencyKey = idempotencyKey, idempotencyKeyAt = idempotencyKeyAt)
            }
        }
        override suspend fun deleteSyncedOrphans(keepIds: List<String>) {
            events.values.removeIf { it.syncStatus == SyncStatus.SYNCED && it.id !in keepIds }
        }
        override suspend fun deleteAllSynced() = deleteSyncedOrphans(emptyList())
        override suspend fun deleteEventsByClientId(clientId: String) { events.values.removeIf { it.clientId == clientId } }
        override suspend fun syncEvents(events: List<CachedEvent>) = super<EventDao>.syncEvents(events)
        override suspend fun replace(id: String, change: (CachedEvent?) -> CachedEvent) = super<EventDao>.replace(id, change)
        override suspend fun saveSent(sent: CachedEvent, server: CachedEvent) = super<EventDao>.saveSent(sent, server)
    }

    val clientDao: ClientDao = object : ClientDao by mockk<ClientDao>(relaxed = true) {
        override suspend fun getClient(id: String) = clients[id]
        override suspend fun getPendingClients() = clients.values.filter { it.syncStatus != SyncStatus.SYNCED }
        override suspend fun insertClients(clients: List<CachedClient>) = clients.forEach { this@FakeDatabase.clients[it.id] = it }
        override suspend fun deleteClient(client: CachedClient) { clients.remove(client.id) }
        override suspend fun updateSyncStatus(id: String, status: SyncStatus) {
            clients.computeIfPresent(id) { _, row -> row.copy(syncStatus = status) }
        }
        override suspend fun deleteSyncedOrphans(keepIds: List<String>) {
            clients.values.removeIf { it.syncStatus == SyncStatus.SYNCED && it.id !in keepIds }
        }
        override suspend fun deleteAllSynced() = deleteSyncedOrphans(emptyList())
        override suspend fun syncClients(clients: List<CachedClient>) = super<ClientDao>.syncClients(clients)
    }

    val staffDao: StaffDao = object : StaffDao by mockk<StaffDao>(relaxed = true) {
        override suspend fun getStaffMember(id: String) = staff[id]
        override suspend fun getPendingStaff() = staff.values.filter { it.syncStatus != SyncStatus.SYNCED }
        override suspend fun insertStaff(staff: List<CachedStaff>) = staff.forEach { this@FakeDatabase.staff[it.id] = it }
        override suspend fun deleteStaff(staff: CachedStaff) { this@FakeDatabase.staff.remove(staff.id) }
        override suspend fun updateSyncStatus(id: String, status: SyncStatus) {
            staff.computeIfPresent(id) { _, row -> row.copy(syncStatus = status) }
        }
        override suspend fun saveFromServer(staff: List<CachedStaff>) = super<StaffDao>.saveFromServer(staff)
    }

    val creationAttemptDao: CreationAttemptDao = object : CreationAttemptDao {
        override suspend fun save(attempt: CreationAttempt) { attempts[attempt.recordId] = attempt }
        override suspend fun get(recordId: String) = attempts[recordId]
        override suspend fun findIdentical(endpoint: String, body: String) =
            attempts.values.firstOrNull { it.endpoint == endpoint && it.body == body }
        override suspend fun delete(recordId: String) { attempts.remove(recordId) }
        override suspend fun deleteOlderThan(time: Long) { attempts.values.removeIf { it.createdAt < time } }
        override suspend fun deleteAll() = attempts.clear()
    }

    val unsentChangeDao: UnsentChangeDao = object : UnsentChangeDao {
        override suspend fun hold(changes: List<UnsentChange>) {
            changes.forEach { new ->
                held.removeIf { it.accountId == new.accountId && it.type == new.type && it.entityId == new.entityId }
                held += new
            }
        }
        override suspend fun getHeld(accountId: String) = held.filter { it.accountId == accountId }
        override suspend fun discard(accountId: String) { held.removeIf { it.accountId == accountId } }
        override suspend fun findCachedAccount() = clients.values.firstOrNull { it.userId != "" }?.userId
        override suspend fun deleteHeld(changes: List<UnsentChange>) { held.removeAll(changes) }
        override suspend fun insertEvents(events: List<CachedEvent>) = eventDao.insertEvents(events)
        override suspend fun insertClients(clients: List<CachedClient>) = clientDao.insertClients(clients)
        override suspend fun insertStaff(staff: List<CachedStaff>) = staffDao.insertStaff(staff)
    }
}

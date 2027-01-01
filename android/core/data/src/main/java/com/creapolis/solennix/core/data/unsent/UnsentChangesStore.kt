package com.creapolis.solennix.core.data.unsent

import android.util.Log
import com.creapolis.solennix.core.database.dao.ClientDao
import com.creapolis.solennix.core.database.dao.EventDao
import com.creapolis.solennix.core.database.dao.StaffDao
import com.creapolis.solennix.core.database.dao.UnsentChangeDao
import com.creapolis.solennix.core.database.entity.SyncStatus
import com.creapolis.solennix.core.database.entity.UnsentChange
import com.creapolis.solennix.core.database.entity.UnsentChangeType
import com.creapolis.solennix.core.database.entity.asEntity
import com.creapolis.solennix.core.database.entity.asExternalModel
import com.creapolis.solennix.core.model.Client
import com.creapolis.solennix.core.model.Event
import com.creapolis.solennix.core.model.Staff
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import javax.inject.Inject
import javax.inject.Singleton

/** Keeps the changes an account could not send while it is away from the phone. */
@Singleton
class UnsentChangesStore @Inject constructor(
    private val eventDao: EventDao,
    private val clientDao: ClientDao,
    private val staffDao: StaffDao,
    private val dao: UnsentChangeDao
) {
    private val json = Json { ignoreUnknownKeys = true }

    /** Copies the pending rows before the cache is deleted. Repeating it is harmless. */
    suspend fun hold(accountId: String?) {
        val account = accountId ?: dao.findCachedAccount()
        // Rows created on the phone have no user yet: they belong to the account that was open.
        fun change(userId: String, type: UnsentChangeType, id: String, status: SyncStatus, payload: String) =
            (userId.ifBlank { null } ?: account)?.let { UnsentChange(it, type, id, status, payload) }

        val changes = eventDao.getPendingEvents().mapNotNull {
            change(it.userId, UnsentChangeType.EVENT, it.id, it.syncStatus, json.encodeToString(it.asExternalModel()))
                ?.copy(sentAs = it.sentAs, idempotencyKey = it.idempotencyKey, idempotencyKeyAt = it.idempotencyKeyAt)
        } + clientDao.getPendingClients().mapNotNull {
            change(it.userId, UnsentChangeType.CLIENT, it.id, it.syncStatus, json.encodeToString(it.asExternalModel()))
        } + staffDao.getPendingStaff().mapNotNull {
            change(it.userId, UnsentChangeType.STAFF, it.id, it.syncStatus, json.encodeToString(it.asExternalModel()))
        }
        if (changes.isNotEmpty()) dao.hold(changes)
    }

    suspend fun discard(accountId: String) = dao.discard(accountId)

    /** Puts the changes of [accountId] back where the app reads and sends them. */
    suspend fun restore(accountId: String) {
        val held = dao.getHeld(accountId)
        if (held.isEmpty()) return
        val events = held.decode<Event>(UnsentChangeType.EVENT)
        val clients = held.decode<Client>(UnsentChangeType.CLIENT)
        val staff = held.decode<Staff>(UnsentChangeType.STAFF)
        dao.restore(
            // One that cannot be read stays held instead of being lost.
            held = (events + clients + staff).map { it.first },
            // With their account written down, they can be held again even if this sign-in is interrupted.
            events = events.map { (change, event) ->
                event.copy(userId = event.userId.ifBlank { accountId }).asEntity(change.status).copy(
                    sentAs = change.sentAs,
                    idempotencyKey = change.idempotencyKey,
                    idempotencyKeyAt = change.idempotencyKeyAt
                )
            },
            clients = clients.map { (change, client) -> client.asEntity(change.status) },
            staff = staff.map { (change, member) -> member.asEntity(change.status) }
        )
    }

    private inline fun <reified T> List<UnsentChange>.decode(type: UnsentChangeType): List<Pair<UnsentChange, T>> =
        filter { it.type == type }.mapNotNull { change ->
            try {
                change to json.decodeFromString<T>(change.payload)
            } catch (e: SerializationException) {
                Log.w("UnsentChangesStore", "Unreadable ${change.type} ${change.entityId}", e)
                null
            }
        }
}

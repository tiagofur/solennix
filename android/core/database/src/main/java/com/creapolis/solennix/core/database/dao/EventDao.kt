package com.creapolis.solennix.core.database.dao

import androidx.room.*
import com.creapolis.solennix.core.database.entity.CachedEvent
import com.creapolis.solennix.core.database.entity.SyncStatus
import kotlinx.coroutines.flow.Flow

@Dao
interface EventDao {
    @Query("SELECT * FROM events WHERE user_id = :userId ORDER BY event_date DESC")
    fun getEvents(userId: String): Flow<List<CachedEvent>>

    @Query("SELECT * FROM events ORDER BY event_date DESC")
    fun getEvents(): Flow<List<CachedEvent>>

    @Query("SELECT * FROM events WHERE id = :id")
    suspend fun getEvent(id: String): CachedEvent?

    /**
     * Observes a single event by id. Use this instead of `getEvents()` + `.find { }`
     * when a screen only cares about one event — avoids re-scanning the full events
     * table on every unrelated mutation.
     */
    @Query("SELECT * FROM events WHERE id = :id")
    fun observeEvent(id: String): Flow<CachedEvent?>

    @Query("SELECT * FROM events WHERE sync_status != 'SYNCED'")
    suspend fun getPendingEvents(): List<CachedEvent>

    @Query("UPDATE events SET sync_status = :status WHERE id = :id")
    suspend fun updateSyncStatus(id: String, status: com.creapolis.solennix.core.database.entity.SyncStatus)

    @Query("SELECT * FROM events WHERE event_date >= :today AND status = 'CONFIRMED' AND user_id = :userId ORDER BY event_date ASC LIMIT :limit")
    fun getUpcomingEvents(userId: String, today: String, limit: Int): Flow<List<CachedEvent>>

    @Query("SELECT * FROM events WHERE event_date >= :today AND status = 'CONFIRMED' ORDER BY event_date ASC LIMIT :limit")
    fun getUpcomingEvents(today: String, limit: Int): Flow<List<CachedEvent>>

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insertEvents(events: List<CachedEvent>)

    @Delete
    suspend fun deleteEvent(event: CachedEvent)

    @Query("DELETE FROM events WHERE client_id = :clientId")
    suspend fun deleteEventsByClientId(clientId: String)

    @Query("DELETE FROM events")
    suspend fun deleteAll()

    /**
     * Deletes locally-cached SYNCED events whose id is not in [keepIds] — i.e. events that
     * were deleted on the server and are therefore stale orphans locally.
     *
     * PENDING_* rows are explicitly preserved: they represent offline mutations that have
     * not yet been uploaded, so they will not appear in the API response yet.
     */
    @Query("DELETE FROM events WHERE id NOT IN (:keepIds) AND sync_status = 'SYNCED'")
    suspend fun deleteSyncedOrphans(keepIds: List<String>)

    /** Deletes every SYNCED event — used when a sync response is empty (everything deleted). */
    @Query("DELETE FROM events WHERE sync_status = 'SYNCED'")
    suspend fun deleteAllSynced()

    /**
     * Atomically reconciles the cached events table with a fresh server response: upserts
     * [events], then deletes SYNCED rows whose id is absent from the batch.
     *
     * Wrapped in `@Transaction` so Flow collectors don't briefly emit a stale/partial list
     * between the upsert and the orphan cleanup. PENDING_* rows are preserved by
     * [deleteSyncedOrphans] / [deleteAllSynced] (offline mutations not yet uploaded), and
     * the server copy does not replace them.
     */
    @Transaction
    suspend fun syncEvents(events: List<CachedEvent>) {
        val pending = getPendingEvents().map { it.id }.toSet()
        insertEvents(events.filter { it.id !in pending })
        if (events.isEmpty()) {
            deleteAllSynced()
        } else {
            deleteSyncedOrphans(events.map { it.id })
        }
    }

    /** In one transaction, so that a creation being sent cannot change the row in between. */
    @Transaction
    suspend fun replace(id: String, change: (CachedEvent?) -> CachedEvent) {
        insertEvents(listOf(change(getEvent(id))))
    }

    /** Only these columns: the event may have been edited since it was read. */
    @Query(
        "UPDATE events SET sent_as = :sentAs, idempotency_key = :idempotencyKey, " +
            "idempotency_key_at = :idempotencyKeyAt WHERE id = :id"
    )
    suspend fun updateCreation(id: String, sentAs: String?, idempotencyKey: String?, idempotencyKeyAt: Long?)

    /**
     * Replaces [sent] with the [server] copy once it was sent. If it was edited or deleted
     * while it was being sent, that newer change stays queued under the server id.
     * An edit queued on a downloaded copy of the same event is kept too. A deletion is not: the user
     * saw the event twice and deleted one, so the other has to remain.
     */
    @Transaction
    suspend fun saveSent(sent: CachedEvent, server: CachedEvent) {
        val current = getEvent(sent.id)
        // The backend assigns its own id to an event created here.
        if (current != null && server.id != sent.id) deleteEvent(current)
        val saved = when {
            current == null || current == sent -> server
            current.syncStatus == SyncStatus.PENDING_DELETE -> current.withoutCreation().copy(id = server.id)
            else -> current.withoutCreation().copy(id = server.id, syncStatus = SyncStatus.PENDING_UPDATE)
        }
        val other = if (server.id != sent.id) getEvent(server.id) else null
        if (saved.syncStatus == SyncStatus.SYNCED && other?.syncStatus == SyncStatus.PENDING_UPDATE) return
        insertEvents(listOf(saved))
    }

    @Query("SELECT COUNT(*) FROM events WHERE user_id = :userId AND event_date >= :monthStart AND event_date < :monthEnd")
    fun getEventCountForMonth(userId: String, monthStart: String, monthEnd: String): Flow<Int>
}

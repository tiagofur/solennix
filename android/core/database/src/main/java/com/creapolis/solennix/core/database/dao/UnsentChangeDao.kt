package com.creapolis.solennix.core.database.dao

import androidx.room.Dao
import androidx.room.Delete
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.Query
import androidx.room.Transaction
import com.creapolis.solennix.core.database.entity.CachedClient
import com.creapolis.solennix.core.database.entity.CachedEvent
import com.creapolis.solennix.core.database.entity.CachedStaff
import com.creapolis.solennix.core.database.entity.UnsentChange

@Dao
interface UnsentChangeDao {
    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun hold(changes: List<UnsentChange>)

    @Query("SELECT * FROM unsent_changes WHERE account_id = :accountId")
    suspend fun getHeld(accountId: String): List<UnsentChange>

    @Query("DELETE FROM unsent_changes WHERE account_id = :accountId")
    suspend fun discard(accountId: String)

    /** Account whose data is cached, for phones that had not saved it. */
    @Query("SELECT user_id FROM clients WHERE user_id != '' LIMIT 1")
    suspend fun findCachedAccount(): String?

    @Delete
    suspend fun deleteHeld(changes: List<UnsentChange>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insertEvents(events: List<CachedEvent>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insertClients(clients: List<CachedClient>)

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun insertStaff(staff: List<CachedStaff>)

    /** One transaction: a change restored twice could be sent twice. */
    @Transaction
    suspend fun restore(
        held: List<UnsentChange>,
        events: List<CachedEvent>,
        clients: List<CachedClient>,
        staff: List<CachedStaff>
    ) {
        insertEvents(events)
        insertClients(clients)
        insertStaff(staff)
        deleteHeld(held)
    }
}

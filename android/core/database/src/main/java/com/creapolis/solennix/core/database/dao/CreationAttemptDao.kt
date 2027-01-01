package com.creapolis.solennix.core.database.dao

import androidx.room.Dao
import androidx.room.Insert
import androidx.room.OnConflictStrategy
import androidx.room.Query
import androidx.room.Transaction
import com.creapolis.solennix.core.database.entity.CreationAttempt

@Dao
interface CreationAttemptDao {
    /**
     * Returns the attempt already stored for the same record, or stores [new] and returns it.
     * Without one for that record, an identical one counts: it was typed again after the form closed.
     */
    @Transaction
    suspend fun start(new: CreationAttempt): CreationAttempt {
        get(new.recordId)?.let { return it }
        val identical = findIdentical(new.endpoint, new.body)
        if (identical != null) delete(identical.recordId)
        val attempt = identical?.copy(recordId = new.recordId) ?: new
        save(attempt)
        return attempt
    }

    @Insert(onConflict = OnConflictStrategy.REPLACE)
    suspend fun save(attempt: CreationAttempt)

    @Query("SELECT * FROM creation_attempts WHERE record_id = :recordId")
    suspend fun get(recordId: String): CreationAttempt?

    @Query("SELECT * FROM creation_attempts WHERE endpoint = :endpoint AND body = :body LIMIT 1")
    suspend fun findIdentical(endpoint: String, body: String): CreationAttempt?

    @Query("DELETE FROM creation_attempts WHERE record_id = :recordId")
    suspend fun delete(recordId: String)

    @Query("DELETE FROM creation_attempts WHERE created_at < :time")
    suspend fun deleteOlderThan(time: Long)

    @Query("DELETE FROM creation_attempts")
    suspend fun deleteAll()
}

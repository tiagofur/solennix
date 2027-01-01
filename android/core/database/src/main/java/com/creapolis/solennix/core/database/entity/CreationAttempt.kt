package com.creapolis.solennix.core.database.entity

import androidx.room.ColumnInfo
import androidx.room.Entity
import androidx.room.PrimaryKey

/**
 * A record being created whose result is not known yet. Events are not here: their row in
 * [CachedEvent] carries the same data, because they can be queued.
 */
@Entity(tableName = "creation_attempts")
data class CreationAttempt(
    /** Names the record in the form that creates it. The server never sees it. */
    @PrimaryKey @ColumnInfo(name = "record_id") val recordId: String,
    val endpoint: String,
    /** The exact JSON sent. */
    val body: String,
    @ColumnInfo(name = "idempotency_key") val idempotencyKey: String,
    @ColumnInfo(name = "created_at") val createdAt: Long
)

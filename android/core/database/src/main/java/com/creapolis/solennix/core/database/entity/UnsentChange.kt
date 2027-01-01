package com.creapolis.solennix.core.database.entity

import androidx.room.ColumnInfo
import androidx.room.Entity

enum class UnsentChangeType { EVENT, CLIENT, STAFF }

/**
 * A change that could not be sent before its account left the phone. It lives outside the
 * tables the app reads, so no other account can see or send it.
 */
@Entity(tableName = "unsent_changes", primaryKeys = ["account_id", "type", "entity_id"])
data class UnsentChange(
    @ColumnInfo(name = "account_id") val accountId: String,
    val type: UnsentChangeType,
    @ColumnInfo(name = "entity_id") val entityId: String,
    val status: SyncStatus,
    /** The event, client or staff member as JSON. */
    val payload: String,
    /** See [CachedEvent.sentAs]. */
    @ColumnInfo(name = "sent_as") val sentAs: String? = null,
    /** See [CachedEvent.idempotencyKey]. */
    @ColumnInfo(name = "idempotency_key") val idempotencyKey: String? = null,
    @ColumnInfo(name = "idempotency_key_at") val idempotencyKeyAt: Long? = null
)

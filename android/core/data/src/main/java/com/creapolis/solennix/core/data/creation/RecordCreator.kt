package com.creapolis.solennix.core.data.creation

import com.creapolis.solennix.core.database.dao.CreationAttemptDao
import com.creapolis.solennix.core.database.entity.CreationAttempt
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.Created
import com.creapolis.solennix.core.network.SolennixException
import com.creapolis.solennix.core.network.isDataRefused
import io.ktor.util.reflect.TypeInfo
import io.ktor.util.reflect.typeInfo
import kotlinx.serialization.json.Json
import java.util.UUID
import javax.inject.Inject
import javax.inject.Singleton

/**
 * Creates the records that are not queued offline, so that saving again after a failure does not
 * duplicate them. Events have their own path in EventRepository.
 */
@Singleton
class RecordCreator @Inject constructor(
    private val dao: CreationAttemptDao,
    private val apiService: ApiService
) {
    /**
     * @param recordId the same in every attempt to save one form. Null when each attempt comes from
     *   a new dialog: then only one with identical data is the same record.
     * @param find the record as the server has it now, or null if it was deleted.
     * @param edit applies the current data to a record that was created with earlier data.
     */
    suspend fun <T> create(
        endpoint: String,
        recordId: String?,
        body: String,
        type: TypeInfo,
        find: suspend (T) -> T?,
        edit: suspend (T) -> T
    ): T {
        val now = System.currentTimeMillis()
        dao.deleteOlderThan(now - KEY_LIFETIME_MS)
        val id = recordId ?: UUID.randomUUID().toString()
        // Stored first: the app may be closed before the answer arrives.
        var attempt = dao.start(CreationAttempt(id, endpoint, body, newIdempotencyKey(), now))

        var isEdited = attempt.body != body
        val answer: Created<T> = try {
            send(attempt, type)
        } catch (e: SolennixException) {
            if (!e.isDataRefused) throw e
            if (!isEdited) {
                dao.delete(id)
                throw e
            }
            // Nothing was created with the earlier data, so the key is still free.
            isEdited = false
            attempt = attempt.copy(body = body)
            dao.save(attempt)
            send(attempt, type)
        }
        val current = if (answer.isRepeated) find(answer.record) else answer.record
        val created = current ?: run {
            // Deleted after that attempt, which the user was told had failed. The earlier data no longer matters.
            isEdited = false
            attempt = attempt.copy(body = body, idempotencyKey = newIdempotencyKey(), createdAt = now)
            dao.save(attempt)
            send<T>(attempt, type).record
        }
        val saved = if (isEdited) edit(created) else created
        dao.delete(id)
        return saved
    }

    private suspend fun <T> send(attempt: CreationAttempt, type: TypeInfo): Created<T> =
        apiService.create(attempt.endpoint, attempt.body, attempt.idempotencyKey, type)
}

/** Like the HTTP client, leaves out the properties that have their default value. */
internal val creationJson = Json

internal suspend inline fun <reified B, reified T> RecordCreator.create(
    endpoint: String,
    recordId: String?,
    body: B,
    noinline find: suspend (T) -> T?,
    noinline edit: suspend (T) -> T = { it }
): T = create(endpoint, recordId, creationJson.encodeToString(body), typeInfo<T>(), find, edit)

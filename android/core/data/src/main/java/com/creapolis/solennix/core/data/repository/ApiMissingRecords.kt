package com.creapolis.solennix.core.data.repository

import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.SolennixException
import com.creapolis.solennix.core.network.get

/** Deletes something on the server. If it no longer exists there, the deletion is already done. */
internal suspend fun ApiService.deleteIfPresent(endpoint: String) {
    try {
        delete(endpoint)
    } catch (e: SolennixException.Server) {
        if (e.code != 404) throw e
    }
}

/**
 * The record as it is now, or null if it was deleted. The backend also answers 404 to [endpoint] when
 * its database fails, so only a [list] without the record proves that it was deleted.
 */
internal suspend inline fun <reified T : Any> ApiService.findCreated(
    endpoint: String,
    list: String,
    params: Map<String, String> = emptyMap(),
    isIt: (T) -> Boolean
): T? =
    try {
        get<T>(endpoint)
    } catch (e: SolennixException.Server) {
        if (e.code != 404) throw e
        get<List<T>>(list, params).firstOrNull(isIt)
    }

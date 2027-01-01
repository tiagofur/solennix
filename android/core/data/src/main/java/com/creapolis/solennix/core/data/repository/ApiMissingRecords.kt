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

/** Null if the server does not have it. */
internal suspend inline fun <reified T> ApiService.getIfPresent(endpoint: String): T? =
    try {
        get<T>(endpoint)
    } catch (e: SolennixException.Server) {
        if (e.code != 404) throw e
        null
    }

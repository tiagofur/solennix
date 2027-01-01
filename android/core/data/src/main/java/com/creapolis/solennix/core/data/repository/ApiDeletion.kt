package com.creapolis.solennix.core.data.repository

import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.SolennixException

/** Deletes something on the server. If it no longer exists there, the deletion is already done. */
internal suspend fun ApiService.deleteIfPresent(endpoint: String) {
    try {
        delete(endpoint)
    } catch (e: SolennixException.Server) {
        if (e.code != 404) throw e
    }
}

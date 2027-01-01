package com.creapolis.solennix.core.network

/** What the phone keeps about an account besides its session. [AuthManager] decides when it goes away. */
interface LocalAccountData {
    /** Deletes everything. Throws if something could not be deleted, so it is tried again. */
    suspend fun clear()

    /** Removes it from device search and widgets, but keeps the records: some may not have been sent yet. */
    suspend fun hide()
}

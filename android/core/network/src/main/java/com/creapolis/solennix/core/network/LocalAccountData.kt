package com.creapolis.solennix.core.network

/** What the phone keeps about an account besides its session. [AuthManager] decides when it goes away. */
interface LocalAccountData {
    /** Sends what was saved offline, while the session is still open. */
    suspend fun sendUnsent()

    /**
     * Deletes the data of [accountId] (null if unknown). Changes that were not sent are set aside
     * for when it returns, unless [keepUnsent] is false.
     * Throws if something could not be deleted, so it is tried again.
     */
    suspend fun clear(accountId: String?, keepUnsent: Boolean)

    /** Brings back the changes set aside for [accountId]. */
    suspend fun restoreUnsent(accountId: String)

    /** Removes it from device search and widgets, but keeps the records for when the account returns. */
    suspend fun hide()
}

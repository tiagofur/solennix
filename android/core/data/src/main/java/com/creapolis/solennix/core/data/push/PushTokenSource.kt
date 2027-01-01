package com.creapolis.solennix.core.data.push

/** Firebase Cloud Messaging token of this installation. Implemented in `:app`. */
interface PushTokenSource {
    suspend fun currentToken(): String

    /** Invalidates the token, so nothing sent to it reaches this phone anymore. */
    suspend fun discardToken()
}

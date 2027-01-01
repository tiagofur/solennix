package com.creapolis.solennix.core.data.push

import android.util.Log
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.AuthManager.AuthState
import com.creapolis.solennix.core.network.Endpoints
import com.creapolis.solennix.core.network.post
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
import javax.inject.Inject
import javax.inject.Singleton

/**
 * Keeps this phone registered for push notifications for the signed-in account only.
 *
 * Observing the session covers every way it starts (email, Google, Apple, team invite,
 * restored session, biometric unlock). Signing out unregisters the device while the
 * session is still valid. When that is not possible (expired session, no connection) or
 * another account signs in, the Firebase token is discarded instead: the backend row of
 * the previous account then points to a dead token and its notifications stop arriving.
 */
@Singleton
class PushDeviceRegistrar @Inject constructor(
    private val authManager: AuthManager,
    private val apiService: ApiService,
    private val tokenSource: PushTokenSource,
    private val store: PushRegistrationStore
) {
    private val mutex = Mutex()
    /** Increased to run again what the current session needs. */
    private val runs = MutableStateFlow(0)

    private val _isRegistered = MutableStateFlow(false)

    /** True once the backend accepted this phone for the open session, which also proves the session is valid. */
    val isRegistered: StateFlow<Boolean> = _isRegistered.asStateFlow()

    fun start(scope: CoroutineScope): Job {
        authManager.beforeSignOut = ::unregister
        val userIds = authManager.currentUser.map { it?.id }.distinctUntilChanged()
        return scope.launch {
            combine(authManager.authState, userIds, runs, ::Triple)
                .distinctUntilChanged()
                .collect { (state, userId, _) ->
                    when (state) {
                        // Authenticated can be announced just before the user is stored.
                        AuthState.Authenticated -> if (userId != null) register(userId)
                        AuthState.Unauthenticated -> {
                            _isRegistered.value = false
                            discardAbandonedToken()
                        }
                        AuthState.BiometricLocked, AuthState.Unknown -> Unit
                    }
                }
        }
    }

    /** Firebase replaced the token: register the new one if a session is open. */
    fun onTokenRotated() = runs.update { it + 1 }

    /** Retries what failed earlier, such as registering without a connection. */
    fun onAppForegrounded() {
        if (!_isRegistered.value) runs.update { it + 1 }
    }

    private suspend fun register(userId: String): Unit = mutex.withLock {
        attempt("register device") {
            _isRegistered.value = false
            val previous = store.load()
            if (previous != null && previous.userId != userId) discardToken()

            val token = tokenSource.currentToken()
            // Saved before the request: if the answer is lost, the row may exist anyway.
            store.save(PushRegistration(userId, token))
            apiService.post<Unit>(
                Endpoints.REGISTER_DEVICE,
                mapOf("token" to token, "platform" to PLATFORM)
            )
            _isRegistered.value = true
        }
    }

    private suspend fun unregister() {
        withTimeoutOrNull(SIGN_OUT_TIMEOUT_MS) {
            mutex.withLock {
                attempt("unregister device") {
                    val registration = store.load()
                    if (registration != null && registration.userId == authManager.currentUser.value?.id) {
                        apiService.post<Unit>(
                            Endpoints.UNREGISTER_DEVICE,
                            mapOf("token" to registration.token)
                        )
                        store.clear()
                    }
                }
            }
        }
    }

    /** The session ended without unregistering. What is left is retried when the app is opened again. */
    private suspend fun discardAbandonedToken(): Unit = mutex.withLock {
        // Cancelling the biometric prompt also shows the sign-in screen, but keeps the session.
        if (store.load() == null || authManager.getBearerTokens() != null) return@withLock
        attempt("discard push token") { discardToken() }
    }

    private suspend fun discardToken() {
        tokenSource.discardToken()
        store.clear()
    }

    private suspend fun attempt(action: String, block: suspend () -> Unit) {
        try {
            block()
        } catch (e: Exception) {
            currentCoroutineContext().ensureActive()
            Log.w(TAG, "Failed to $action", e)
        }
    }

    private companion object {
        const val TAG = "PushDeviceRegistrar"
        const val PLATFORM = "android"
        const val SIGN_OUT_TIMEOUT_MS = 2_000L
    }
}

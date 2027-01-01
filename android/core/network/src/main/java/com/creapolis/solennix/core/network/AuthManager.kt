package com.creapolis.solennix.core.network

import android.content.Context
import android.content.SharedPreferences
import android.util.Log
import androidx.biometric.BiometricManager
import androidx.biometric.BiometricManager.Authenticators.BIOMETRIC_STRONG
import com.creapolis.solennix.core.model.TokenPair
import com.creapolis.solennix.core.model.User
import dagger.hilt.android.qualifiers.ApplicationContext
import io.ktor.client.*
import io.ktor.client.call.*
import io.ktor.client.plugins.*
import io.ktor.client.plugins.auth.providers.*
import io.ktor.client.plugins.contentnegotiation.*
import io.ktor.client.request.*
import io.ktor.http.*
import io.ktor.serialization.kotlinx.json.*
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.json.Json
import kotlinx.serialization.Serializable
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class AuthManager @Inject constructor(
    private val encryptedPrefs: SharedPreferences,
    @ApplicationContext private val context: Context
) {

    @Serializable
    private data class TeamInviteAcceptRequest(
        val token: String,
        val password: String
    )

    @Serializable
    private data class AuthEnvelope(
        val user: User,
        val tokens: TokenPair
    )
    private val _authState = MutableStateFlow<AuthState>(AuthState.Unknown)
    val authState: StateFlow<AuthState> = _authState.asStateFlow()

    private val _currentUser = MutableStateFlow<User?>(null)
    val currentUser: StateFlow<User?> = _currentUser.asStateFlow()

    private val refreshMutex = Mutex()

    /** Work that needs the session still open, such as unregistering the device. Mirrors iOS `signOutDelegate`. */
    @Volatile
    var beforeSignOut: (suspend () -> Unit)? = null

    /** Guards the stored tokens, so a refresh that ends late cannot touch the next session. */
    private val sessionLock = Any()

    /** Changes when a session starts or ends, so a slow sign-out cannot end the next one. Guarded by [sessionLock]. */
    private var sessionNumber = 0

    @Volatile
    var localData: LocalAccountData? = null

    /** Held while deleting local data and while opening a session, so the two never overlap. */
    private val localDataMutex = Mutex()

    /** Outlives the screens: ending a session must not depend on the one that started it. */
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    private val json = Json { ignoreUnknownKeys = true }

    // Dedicated refresh client to avoid circular dependency.
    //
    // `expectSuccess = true` is REQUIRED here. Without it, the server returning 401 with
    // `{"error":"Invalid or expired token"}` (when the refresh token was rotated, reused,
    // or the family got revoked) flows silently into `.body()` which then throws a
    // `MissingFieldException` while trying to deserialize the error shape as `TokenPair`.
    // The catch below would then treat it as a transient error and leave the user in a
    // zombie session — valid-looking tokens in storage, but every subsequent request
    // fails with 401.
    //
    // With expectSuccess, Ktor throws `ClientRequestException` as soon as the 4xx arrives,
    // which falls into the specific catch that calls `clearTokens()` and kicks the user
    // back to the login screen.
    internal val refreshHttpClient = HttpClient {
        install(ContentNegotiation) {
            json(json)
        }
        defaultRequest {
            header(HttpHeaders.AcceptLanguage, appLanguage())
        }
        expectSuccess = true
    }

    private companion object {
        const val KEY_ACCESS_TOKEN = "access_token"
        const val KEY_REFRESH_TOKEN = "refresh_token"
        const val KEY_USER_JSON = "current_user"
        const val KEY_BIOMETRIC_ENABLED = "biometric_enabled"
        /** Account whose data is on the phone. Kept after its session expires. */
        const val KEY_LOCAL_DATA_OWNER = "local_data_owner"
        /** Saved with the sign-out and removed after the cleanup, so an interrupted one is retried. */
        const val KEY_CLEANUP_PENDING = "local_data_cleanup_pending"
        /** The account was deleted, so its unsent changes have nowhere to go. */
        const val KEY_DISCARD_UNSENT = "local_data_discard_unsent"
        const val SEND_UNSENT_TIMEOUT_MS = 5_000L
        const val LOGOUT_TIMEOUT_MS = 3_000L
    }

    sealed class AuthState {
        data object Unknown : AuthState()
        data object Authenticated : AuthState()
        data object Unauthenticated : AuthState()
        data object BiometricLocked : AuthState()
    }

    suspend fun restoreSession() {
        if (_authState.value == AuthState.Authenticated) return

        val accessToken = encryptedPrefs.getString(KEY_ACCESS_TOKEN, null)
        val refreshToken = encryptedPrefs.getString(KEY_REFRESH_TOKEN, null)

        if (accessToken == null || refreshToken == null) {
            _authState.value = AuthState.Unauthenticated
            // Finishes what a previous run could not, whether the session was closed or expired.
            scope.launch { cleanUpEndedSession() }
            return
        }

        val biometricEnabled = encryptedPrefs.getBoolean(KEY_BIOMETRIC_ENABLED, false)
        if (biometricEnabled && isBiometricAvailable()) {
            _authState.value = AuthState.BiometricLocked
            return
        }

        _authState.value = AuthState.Authenticated
        loadCachedUser()
        if (_currentUser.value == null) {
            // Cached user missing or unreadable (e.g. User schema change after
            // an app upgrade): re-sync from the server or fail closed to login.
            // Composing the organizer app with a null user would be fail-open
            // (#1365).
            if (!reSyncCurrentUser()) {
                clearTokens()
                _authState.value = AuthState.Unauthenticated
            }
        }
    }

    /**
     * Fetches the fresh user profile from GET auth/me and stores it.
     * Returns false on any failure (network, 401, parse) without changing
     * the auth state — callers decide how to degrade.
     */
    private suspend fun reSyncCurrentUser(): Boolean {
        val accessToken = encryptedPrefs.getString(KEY_ACCESS_TOKEN, null) ?: return false
        return try {
            val freshUser: User = refreshHttpClient.get(BuildConfig.API_BASE_URL + Endpoints.ME) {
                bearerAuth(accessToken)
            }.body()
            storeUser(freshUser)
            true
        } catch (e: Exception) {
            Log.w("AuthManager", "current-user re-sync failed: ${e.message}")
            false
        }
    }

    /**
     * Opens the session of [user] after signing in. Data left by another account is deleted first;
     * if that fails, it throws and the session stays closed.
     */
    suspend fun startSession(accessToken: String, refreshToken: String, user: User) = localDataMutex.withLock {
        if (isCleanupPending() || localDataOwner() != user.id) clearLocalData()
        try {
            localData?.restoreUnsent(user.id)
        } catch (e: Exception) {
            currentCoroutineContext().ensureActive()
            // They stay set aside and are tried again on the next sign-in.
            Log.w("AuthManager", "Unsent changes not restored: ${e.message}")
        }
        synchronized(sessionLock) {
            sessionNumber++
            // One commit: if the process dies here, the owner must still match the session.
            encryptedPrefs.edit()
                .putString(KEY_ACCESS_TOKEN, accessToken)
                .putString(KEY_REFRESH_TOKEN, refreshToken)
                .putString(KEY_USER_JSON, json.encodeToString(User.serializer(), user))
                .putString(KEY_LOCAL_DATA_OWNER, user.id)
                // A late sign-out may have set it just now, but what is left already belongs to this user.
                .remove(KEY_CLEANUP_PENDING)
                .remove(KEY_DISCARD_UNSENT)
                .commit()
            _currentUser.value = user
            _authState.value = AuthState.Authenticated
        }
    }

    private fun isCleanupPending() = encryptedPrefs.getBoolean(KEY_CLEANUP_PENDING, false)

    /** Sessions opened by earlier versions have no saved owner, only the user. */
    private fun localDataOwner(): String? =
        encryptedPrefs.getString(KEY_LOCAL_DATA_OWNER, null) ?: readStoredUser()?.id

    private suspend fun clearLocalData() {
        val data = localData ?: return
        data.clear(localDataOwner(), keepUnsent = !encryptedPrefs.getBoolean(KEY_DISCARD_UNSENT, false))
        encryptedPrefs.edit()
            .remove(KEY_CLEANUP_PENDING)
            .remove(KEY_DISCARD_UNSENT)
            .remove(KEY_LOCAL_DATA_OWNER)
            .commit()
    }

    private suspend fun cleanUpEndedSession(): Unit = localDataMutex.withLock {
        val data = localData ?: return
        // Another session may have opened while waiting. It already deleted what it had to.
        if (getBearerTokens() != null) return
        try {
            if (isCleanupPending()) clearLocalData() else data.hide()
        } catch (e: Exception) {
            Log.w("AuthManager", "Local data cleanup failed: ${e.message}")
        }
    }

    /** Runs [change] only if the session that started the refresh is still the stored one. */
    private fun <T> ifSessionIs(refreshToken: String, change: () -> T): T? = synchronized(sessionLock) {
        if (encryptedPrefs.getString(KEY_REFRESH_TOKEN, null) == refreshToken) change() else null
    }

    private fun saveTokens(accessToken: String, refreshToken: String) {
        encryptedPrefs.edit()
            .putString(KEY_ACCESS_TOKEN, accessToken)
            .putString(KEY_REFRESH_TOKEN, refreshToken)
            .commit()
    }

    fun storeUser(user: User) {
        val userJson = json.encodeToString(User.serializer(), user)
        encryptedPrefs.edit().putString(KEY_USER_JSON, userJson).commit()
        _currentUser.value = user
    }

    private fun loadCachedUser() {
        _currentUser.value = readStoredUser()
    }

    private fun readStoredUser(): User? = try {
        encryptedPrefs.getString(KEY_USER_JSON, null)?.let { json.decodeFromString(User.serializer(), it) }
    } catch (e: Exception) {
        null
    }

    fun getBearerTokens(): BearerTokens? {
        val accessToken = encryptedPrefs.getString(KEY_ACCESS_TOKEN, null)
        val refreshToken = encryptedPrefs.getString(KEY_REFRESH_TOKEN, null)
        return if (accessToken != null && refreshToken != null) {
            BearerTokens(accessToken, refreshToken)
        } else null
    }

    suspend fun refreshAndGetTokens(): BearerTokens? {
        return refreshMutex.withLock {
            // Single-flight coalescing: if another coroutine already refreshed while we were
            // waiting on the mutex, the stored tokens will differ from the ones that triggered
            // the refresh. Re-check here before consuming the single-use refresh token again.
            val currentAccess = encryptedPrefs.getString(KEY_ACCESS_TOKEN, null)
            val currentRefresh = encryptedPrefs.getString(KEY_REFRESH_TOKEN, null)
                ?: return@withLock null

            try {
                val response: TokenPair = refreshHttpClient.post(BuildConfig.API_BASE_URL + Endpoints.REFRESH) {
                    contentType(ContentType.Application.Json)
                    setBody(mapOf("refresh_token" to currentRefresh))
                }.body()

                ifSessionIs(currentRefresh) {
                    saveTokens(response.accessToken, response.refreshToken)
                    BearerTokens(response.accessToken, response.refreshToken)
                }
            } catch (e: ClientRequestException) {
                when (e.response.status) {
                    HttpStatusCode.TooManyRequests -> {
                        // 429 is transient — the refresh token is still valid. Do NOT clear session.
                        val retryAfter = e.response.headers["Retry-After"]
                        Log.w(
                            "AuthManager",
                            "Token refresh rate-limited (429). Retry-After: $retryAfter seconds. " +
                                "Keeping tokens.",
                            e
                        )
                        null
                    }
                    else -> {
                        // 401/403 (and any other 4xx) = refresh token definitively rejected → clear session.
                        Log.w("AuthManager", "Token refresh rejected by server: ${e.response.status}", e)
                        ifSessionIs(currentRefresh) { clearTokens() }
                        null
                    }
                }
            } catch (e: Exception) {
                // Network/timeout/other transient error → keep tokens, just return null
                Log.w("AuthManager", "Token refresh failed (transient): ${e.message}", e)
                null
            }
        }
    }

    suspend fun acceptTeamInvite(token: String, password: String): User {
        val response: AuthEnvelope = refreshHttpClient.post(BuildConfig.API_BASE_URL + Endpoints.TEAM_INVITE_ACCEPT) {
            contentType(ContentType.Application.Json)
            setBody(TeamInviteAcceptRequest(token = token, password = password))
        }.body()

        startSession(response.tokens.accessToken, response.tokens.refreshToken, response.user)
        return response.user
    }

    /**
     * Signs out and deletes the account's local data. It gets to the end even if the caller is cancelled.
     * Changes made offline are sent first or set aside, unless the account itself was deleted.
     */
    suspend fun logout(accountDeleted: Boolean = false) {
        val closing = synchronized(sessionLock) { sessionNumber }
        scope.launch { closeSession(closing, accountDeleted) }.join()
    }

    private suspend fun closeSession(closing: Int, accountDeleted: Boolean) {
        if (!accountDeleted) {
            try {
                withTimeoutOrNull(SEND_UNSENT_TIMEOUT_MS) { localData?.sendUnsent() }
            } catch (e: Exception) {
                Log.w("AuthManager", "Unsent changes not sent: ${e.message}")
            }
        }
        try {
            beforeSignOut?.invoke()
        } catch (e: Exception) {
            Log.w("AuthManager", "Sign-out work failed: ${e.message}")
        }
        val tokens = synchronized(sessionLock) { if (sessionNumber == closing) getBearerTokens() else null }
        if (tokens != null) {
            try {
                withTimeoutOrNull(LOGOUT_TIMEOUT_MS) {
                    refreshHttpClient.post(BuildConfig.API_BASE_URL + Endpoints.LOGOUT) {
                        bearerAuth(tokens.accessToken)
                    }
                }
            } catch (e: Exception) {
                // Ignore logout failure
            }
        }
        synchronized(sessionLock) {
            // Without tokens, the session expired meanwhile: the user still asked to sign out.
            if (sessionNumber == closing || getBearerTokens() == null) endSession(signedOut = true, accountDeleted)
        }
        cleanUpEndedSession()
    }

    /** Ends a session that is no longer valid. To sign out, use [logout]. */
    fun clearTokens() {
        endSession(signedOut = false)
        scope.launch { cleanUpEndedSession() }
    }

    private fun endSession(signedOut: Boolean, accountDeleted: Boolean = false) = synchronized(sessionLock) {
        sessionNumber++
        val owner = localDataOwner()
        val changes = encryptedPrefs.edit()
            .remove(KEY_ACCESS_TOKEN)
            .remove(KEY_REFRESH_TOKEN)
            .remove(KEY_USER_JSON)
        if (owner != null) changes.putString(KEY_LOCAL_DATA_OWNER, owner)
        if (signedOut) changes.putBoolean(KEY_CLEANUP_PENDING, true)
        if (accountDeleted) changes.putBoolean(KEY_DISCARD_UNSENT, true)
        changes.commit()
        _currentUser.value = null
        _authState.value = AuthState.Unauthenticated
    }

    fun isBiometricAvailable(): Boolean {
        val biometricManager = BiometricManager.from(context)
        return biometricManager.canAuthenticate(BIOMETRIC_STRONG) == BiometricManager.BIOMETRIC_SUCCESS
    }

    fun unlockWithBiometric() {
        _authState.value = AuthState.Authenticated
        loadCachedUser()
        if (_currentUser.value == null) {
            // Fail-closed (#1365): unreadable user cache at biometric unlock
            // must not compose the organizer app. Tokens are preserved (see
            // failedBiometric) so the user can sign back in.
            _authState.value = AuthState.Unauthenticated
        }
    }

    /**
     * Called when the user cancels or fails biometric authentication. Previously this
     * wiped refresh tokens via [clearTokens], forcing a full re-login even though the
     * session was still valid — a poor UX for an accidental cancel (issue #845).
     *
     * Now transitions to [AuthState.Unauthenticated] **without** clearing tokens: the
     * refresh token is preserved so the user can sign back in with email/password.
     * [clearTokens] is only called on explicit logout or when the server rejects the
     * refresh token (401).
     */
    fun failedBiometric() {
        _authState.value = AuthState.Unauthenticated
    }

    fun setBiometricEnabled(enabled: Boolean) {
        encryptedPrefs.edit().putBoolean(KEY_BIOMETRIC_ENABLED, enabled).commit()
    }
}

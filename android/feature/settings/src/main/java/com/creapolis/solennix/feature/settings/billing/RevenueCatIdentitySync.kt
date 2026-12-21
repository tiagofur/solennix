package com.creapolis.solennix.feature.settings.billing

import com.creapolis.solennix.core.network.AuthManager
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import javax.inject.Inject
import javax.inject.Singleton

/**
 * Keeps the RevenueCat app user id equal to the backend user id (#1303).
 *
 * Without this, a Play Store purchase stays attached to an anonymous
 * `$RCAnonymousID` and backend webhooks cannot attribute the plan. Observing
 * [AuthManager.currentUser] covers every way a session starts or ends — email,
 * Google, Apple, team-invite accept, cold-start restore, biometric unlock,
 * logout from Settings or the staff portals, and a rejected refresh token —
 * from one place. Mirrors iOS `AuthManager.onSessionStart` (#1305).
 */
@Singleton
class RevenueCatIdentitySync @Inject constructor(
    private val authManager: AuthManager,
    private val billingManager: BillingManager,
) {

    fun start(scope: CoroutineScope): Job = scope.launch {
        var previousUserId: String? = null
        authManager.currentUser
            .map { it?.id }
            .distinctUntilChanged()
            .collect { userId ->
                when (
                    val action = decideRevenueCatIdentityAction(
                        previousUserId = previousUserId,
                        currentUserId = userId,
                        revenueCatAppUserId = billingManager.currentAppUserId(),
                        revenueCatIsAnonymous = billingManager.isAnonymous(),
                    )
                ) {
                    is RevenueCatIdentityAction.LogIn -> billingManager.login(action.userId)
                    RevenueCatIdentityAction.LogOut -> billingManager.logout()
                    RevenueCatIdentityAction.None -> Unit
                }
                previousUserId = userId
            }
    }
}

sealed interface RevenueCatIdentityAction {
    data class LogIn(val userId: String) : RevenueCatIdentityAction
    data object LogOut : RevenueCatIdentityAction
    data object None : RevenueCatIdentityAction
}

/**
 * Pure decision for [RevenueCatIdentitySync].
 *
 * - A signed-in user whose id RevenueCat does not have yet → log in. This also
 *   retries a `logIn` that failed earlier (e.g. offline) on the next cold start.
 * - A user that was signed in and is now gone → log out, unless RevenueCat is
 *   already anonymous (`logOut` on an anonymous user is an SDK error).
 * - `null` with no previous user (cold start before restore, biometric lock)
 *   → nothing, so app launch never churns a fresh anonymous id.
 * - SDK not configured (`revenueCatAppUserId == null`, debug builds) → nothing.
 */
fun decideRevenueCatIdentityAction(
    previousUserId: String?,
    currentUserId: String?,
    revenueCatAppUserId: String?,
    revenueCatIsAnonymous: Boolean,
): RevenueCatIdentityAction = when {
    revenueCatAppUserId == null -> RevenueCatIdentityAction.None
    currentUserId != null && currentUserId != revenueCatAppUserId ->
        RevenueCatIdentityAction.LogIn(currentUserId)
    currentUserId == null && previousUserId != null && !revenueCatIsAnonymous ->
        RevenueCatIdentityAction.LogOut
    else -> RevenueCatIdentityAction.None
}

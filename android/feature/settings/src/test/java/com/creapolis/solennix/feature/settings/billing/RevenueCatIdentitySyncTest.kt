package com.creapolis.solennix.feature.settings.billing

import com.creapolis.solennix.core.model.Plan
import com.creapolis.solennix.core.model.User
import com.creapolis.solennix.core.network.AuthManager
import io.mockk.every
import io.mockk.mockk
import io.mockk.verify
import io.mockk.verifyOrder
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

class RevenueCatIdentitySyncTest {

    // --- Pure decision ---

    @Test
    fun `signed-in user unknown to RevenueCat logs in`() {
        assertEquals(
            RevenueCatIdentityAction.LogIn("u1"),
            decideRevenueCatIdentityAction(null, "u1", "\$RCAnonymousID:abc", true),
        )
    }

    @Test
    fun `switching users logs in the new one`() {
        assertEquals(
            RevenueCatIdentityAction.LogIn("u2"),
            decideRevenueCatIdentityAction("u1", "u2", "u1", false),
        )
    }

    @Test
    fun `already identified user does nothing`() {
        assertEquals(
            RevenueCatIdentityAction.None,
            decideRevenueCatIdentityAction(null, "u1", "u1", false),
        )
    }

    @Test
    fun `user signing out logs out of RevenueCat`() {
        assertEquals(
            RevenueCatIdentityAction.LogOut,
            decideRevenueCatIdentityAction("u1", null, "u1", false),
        )
    }

    @Test
    fun `sign-out while already anonymous does nothing`() {
        assertEquals(
            RevenueCatIdentityAction.None,
            decideRevenueCatIdentityAction("u1", null, "\$RCAnonymousID:abc", true),
        )
    }

    @Test
    fun `cold start with no user never logs out`() {
        assertEquals(
            RevenueCatIdentityAction.None,
            decideRevenueCatIdentityAction(null, null, "u1", false),
        )
    }

    @Test
    fun `unconfigured SDK does nothing`() {
        assertEquals(
            RevenueCatIdentityAction.None,
            decideRevenueCatIdentityAction(null, "u1", null, false),
        )
    }

    // --- Observer wiring ---

    private fun user(id: String) = User(id = id, email = "$id@example.com", name = id, plan = Plan.BASIC)

    @OptIn(ExperimentalCoroutinesApi::class)
    @Test
    fun `follows the current user through sign-in, switch and sign-out`() = runTest {
        val currentUser = MutableStateFlow<User?>(null)
        val authManager = mockk<AuthManager> { every { this@mockk.currentUser } returns currentUser }
        var rcId = "\$RCAnonymousID:abc"
        var rcAnonymous = true
        val billing = mockk<BillingManager>(relaxed = true) {
            every { currentAppUserId() } answers { rcId }
            every { isAnonymous() } answers { rcAnonymous }
            every { login(any()) } answers { rcId = firstArg(); rcAnonymous = false }
            every { logout() } answers { rcId = "\$RCAnonymousID:new"; rcAnonymous = true }
        }
        val scope = TestScope(UnconfinedTestDispatcher(testScheduler))
        val job = RevenueCatIdentitySync(authManager, billing).start(scope)

        currentUser.value = user("u1")      // sign-in
        currentUser.value = user("u1")      // same user re-emitted (profile refresh)
        currentUser.value = user("u2")      // team-invite accept as another account
        currentUser.value = null            // logout / rejected refresh token

        verifyOrder {
            billing.login("u1")
            billing.login("u2")
            billing.logout()
        }
        verify(exactly = 2) { billing.login(any()) }
        verify(exactly = 1) { billing.logout() }
        job.cancel()
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    @Test
    fun `cold start null does not log out an identified RevenueCat user`() = runTest {
        val currentUser = MutableStateFlow<User?>(null)
        val authManager = mockk<AuthManager> { every { this@mockk.currentUser } returns currentUser }
        val billing = mockk<BillingManager>(relaxed = true) {
            every { currentAppUserId() } returns "u1"
            every { isAnonymous() } returns false
        }
        val scope = TestScope(UnconfinedTestDispatcher(testScheduler))
        val job = RevenueCatIdentitySync(authManager, billing).start(scope)

        currentUser.value = user("u1")      // restoreSession loads cached user

        verify(exactly = 0) { billing.logout() }
        verify(exactly = 0) { billing.login(any()) }
        job.cancel()
    }
}

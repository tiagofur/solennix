package com.creapolis.solennix.push

import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class NotificationPermissionRequestTest {

    @Test
    fun `asks once from Android 13 when notifications are not allowed yet`() {
        assertTrue(shouldRequestNotificationPermission(sdkInt = 33, granted = false, alreadyRequested = false))
    }

    @Test
    fun `does not ask again, when already allowed or before Android 13`() {
        assertFalse(shouldRequestNotificationPermission(sdkInt = 33, granted = false, alreadyRequested = true))
        assertFalse(shouldRequestNotificationPermission(sdkInt = 33, granted = true, alreadyRequested = false))
        assertFalse(shouldRequestNotificationPermission(sdkInt = 32, granted = false, alreadyRequested = false))
    }
}

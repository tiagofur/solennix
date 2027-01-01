package com.creapolis.solennix.push

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts.RequestPermission
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.platform.LocalContext
import androidx.core.content.ContextCompat

private const val PREFS = "push_permission_prefs"
private const val KEY_REQUESTED = "notification_permission_requested"

/**
 * Asks for the notification permission the first time an organizer reaches the home screen,
 * as iOS does after signing in. Show it only once the device is registered: a saved session
 * that turns out to be expired must not ask over the sign-in screen. Registration does not
 * depend on the answer, so allowing notifications later in the phone settings is enough.
 */
@Composable
fun NotificationPermissionRequest() {
    val context = LocalContext.current
    val launcher = rememberLauncherForActivityResult(RequestPermission()) { }

    LaunchedEffect(Unit) {
        val prefs = context.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val shouldRequest = shouldRequestNotificationPermission(
            sdkInt = Build.VERSION.SDK_INT,
            granted = ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) ==
                PackageManager.PERMISSION_GRANTED,
            alreadyRequested = prefs.getBoolean(KEY_REQUESTED, false)
        )
        if (shouldRequest) {
            prefs.edit().putBoolean(KEY_REQUESTED, true).apply()
            launcher.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }
}

/** Before Android 13 notifications are allowed by default and there is nothing to request. */
internal fun shouldRequestNotificationPermission(
    sdkInt: Int,
    granted: Boolean,
    alreadyRequested: Boolean
): Boolean = sdkInt >= Build.VERSION_CODES.TIRAMISU && !granted && !alreadyRequested

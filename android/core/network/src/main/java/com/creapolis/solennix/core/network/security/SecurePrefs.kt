package com.creapolis.solennix.core.network.security

import android.content.Context
import android.content.SharedPreferences

/**
 * Single factory for the app's encrypted [SharedPreferences] (#742, #854).
 *
 * Lives in `:core:network` so both [com.creapolis.solennix.core.network.di.NetworkModule]
 * (auth tokens) and `:core:data`'s `SecurePrefsProvider` (widget, checklist) share one
 * cached instance per file — `:core:network` cannot depend on `:core:data`.
 * Opening the Tink keysets is expensive, so each file is opened once per process.
 */
object SecurePrefs {

    /** Shared auth/user prefs — written by AuthManager, read by the widget. */
    const val FILE_AUTH = "solennix_secure_prefs"

    /** Per-event checklist tick state. */
    const val FILE_CHECKLIST = "checklist_prefs_encrypted"

    private val cache = mutableMapOf<String, SharedPreferences>()

    @Synchronized
    fun get(context: Context, fileName: String = FILE_AUTH): SharedPreferences =
        cache.getOrPut(fileName) { TinkEncryptedPrefs.create(context, fileName) }
}

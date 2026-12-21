package com.creapolis.solennix.core.data.security

import android.content.Context
import android.content.SharedPreferences
import com.creapolis.solennix.core.network.security.SecurePrefs

/**
 * Entry point for encrypted prefs outside Hilt (the widget module has no Hilt
 * plugin) and for feature code that already depends on `:core:data`.
 *
 * Delegates to [SecurePrefs] in `:core:network`, which owns the Tink-based
 * implementation (#742) and caches one instance per file, shared with the
 * auth `SharedPreferences` that NetworkModule provides (#854).
 */
object SecurePrefsProvider {

    /** Shared auth/user prefs — written by AuthManager, read by the widget. */
    const val FILE_AUTH = SecurePrefs.FILE_AUTH

    /** Per-event checklist tick state. */
    const val FILE_CHECKLIST = SecurePrefs.FILE_CHECKLIST

    fun get(context: Context, fileName: String = FILE_AUTH): SharedPreferences =
        SecurePrefs.get(context, fileName)
}

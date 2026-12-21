package com.creapolis.solennix.core.network.security

import android.content.Context
import android.content.SharedPreferences
import androidx.security.crypto.EncryptedSharedPreferences
import androidx.security.crypto.MasterKey
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Proves [TinkEncryptedPrefs] reads and writes the exact on-disk format of the
 * deprecated `EncryptedSharedPreferences` (#742), so upgrading the app keeps
 * auth tokens, the cached user and checklist state — nobody is signed out.
 * Runs against the real Android Keystore.
 */
@RunWith(AndroidJUnit4::class)
@Suppress("DEPRECATION")
class TinkEncryptedPrefsCompatTest {

    private val context: Context = ApplicationProvider.getApplicationContext()
    private val fileName = "tink_compat_test_prefs"

    private fun legacy(): SharedPreferences = EncryptedSharedPreferences.create(
        context,
        fileName,
        MasterKey.Builder(context).setKeyScheme(MasterKey.KeyScheme.AES256_GCM).build(),
        EncryptedSharedPreferences.PrefKeyEncryptionScheme.AES256_SIV,
        EncryptedSharedPreferences.PrefValueEncryptionScheme.AES256_GCM,
    )

    private fun tink(): SharedPreferences = TinkEncryptedPrefs.create(context, fileName)

    @Before
    @After
    fun wipe() {
        context.deleteSharedPreferences(fileName)
    }

    @Test
    fun readsEverythingTheLegacyLibraryWrote() {
        legacy().edit()
            .putString("access_token", "eyJhbGciOi.payload.sig")
            .putString("user_json", """{"id":"u-1","name":"Tíago Ñandú 🎉"}""")
            .putString("empty", "")
            .putBoolean("biometric_enabled", true)
            .putInt("count", -42)
            .putLong("ts", 1_766_000_000_000L)
            .putFloat("ratio", 0.75f)
            .putStringSet("ticks", setOf("a", "bb", "ñ"))
            .putString("nulled", null)
            .commit()

        val prefs = tink()
        assertEquals("eyJhbGciOi.payload.sig", prefs.getString("access_token", null))
        assertEquals("""{"id":"u-1","name":"Tíago Ñandú 🎉"}""", prefs.getString("user_json", null))
        assertEquals("", prefs.getString("empty", "default"))
        assertTrue(prefs.getBoolean("biometric_enabled", false))
        assertEquals(-42, prefs.getInt("count", 0))
        assertEquals(1_766_000_000_000L, prefs.getLong("ts", 0))
        assertEquals(0.75f, prefs.getFloat("ratio", 0f))
        assertEquals(setOf("a", "bb", "ñ"), prefs.getStringSet("ticks", null))
        assertNull(prefs.getString("nulled", null))
        assertTrue(prefs.contains("access_token"))
        assertFalse(prefs.contains("missing"))
        assertEquals(
            setOf("access_token", "user_json", "empty", "biometric_enabled", "count", "ts", "ratio", "ticks", "nulled"),
            prefs.all.keys,
        )
    }

    @Test
    fun legacyLibraryReadsWhatTinkWrote() {
        tink().edit()
            .putString("refresh_token", "r-123")
            .putBoolean("flag", false)
            .putStringSet("set", setOf("x"))
            .commit()

        val prefs = legacy()
        assertEquals("r-123", prefs.getString("refresh_token", null))
        assertFalse(prefs.getBoolean("flag", true))
        assertEquals(setOf("x"), prefs.getStringSet("set", null))
    }

    @Test
    fun removeAndClearKeepTheKeysetsUsable() {
        legacy().edit().putString("a", "1").putString("b", "2").commit()

        val prefs = tink()
        prefs.edit().remove("a").commit()
        assertNull(prefs.getString("a", null))
        assertEquals("2", prefs.getString("b", null))

        prefs.edit().clear().putString("c", "3").commit()
        assertNull(prefs.getString("b", null))
        assertEquals("3", prefs.getString("c", null))

        // Keysets survived clear(): a fresh instance still decrypts.
        assertEquals("3", tink().getString("c", null))
        assertEquals("3", legacy().getString("c", null))
    }

    @Test
    fun freshInstallCreatesKeysAndRoundTrips() {
        val prefs = tink()
        prefs.edit().putString("k", "v").commit()
        assertEquals("v", tink().getString("k", null))
    }
}

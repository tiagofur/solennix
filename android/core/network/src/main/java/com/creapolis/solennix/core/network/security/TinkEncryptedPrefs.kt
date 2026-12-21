package com.creapolis.solennix.core.network.security

import android.content.Context
import android.content.SharedPreferences
import com.google.crypto.tink.Aead
import com.google.crypto.tink.DeterministicAead
import com.google.crypto.tink.KeyTemplates
import com.google.crypto.tink.RegistryConfiguration
import com.google.crypto.tink.aead.AeadConfig
import com.google.crypto.tink.daead.DeterministicAeadConfig
import com.google.crypto.tink.integration.android.AndroidKeysetManager
import com.google.crypto.tink.subtle.Base64
import java.nio.ByteBuffer
import java.security.GeneralSecurityException
import java.util.concurrent.CopyOnWriteArrayList

/**
 * Encrypted [SharedPreferences] built directly on Tink (#742).
 *
 * Replaces the deprecated `androidx.security:security-crypto`
 * `EncryptedSharedPreferences` **with the same on-disk format**, so files written
 * by the old library (auth tokens, cached user, widget KPIs, checklist ticks) are
 * read as-is: no data migration and nobody is signed out on upgrade.
 *
 * Format (kept byte-compatible, covered by `TinkEncryptedPrefsCompatTest`):
 * - Two Tink keysets stored in the same prefs file under [KEY_KEYSET_ALIAS]
 *   (AES256-SIV, deterministic, for pref names) and [VALUE_KEYSET_ALIAS]
 *   (AES256-GCM, for values), both wrapped by the Android Keystore master key
 *   [MASTER_KEY_ALIAS].
 * - Pref name → `Base64(DAEAD(name, associatedData = fileName))`.
 * - Value → `Base64(AEAD(typeId:int32 ‖ payload, associatedData = encryptedName))`,
 *   with the type ids of [EncryptedType]. `null` keys and string values map to
 *   [NULL_VALUE].
 */
class TinkEncryptedPrefs private constructor(
    private val fileName: String,
    private val prefs: SharedPreferences,
    private val keyDaead: DeterministicAead,
    private val valueAead: Aead,
) : SharedPreferences {

    private val listeners = CopyOnWriteArrayList<SharedPreferences.OnSharedPreferenceChangeListener>()

    companion object {
        internal const val KEY_KEYSET_ALIAS = "__androidx_security_crypto_encrypted_prefs_key_keyset__"
        internal const val VALUE_KEYSET_ALIAS = "__androidx_security_crypto_encrypted_prefs_value_keyset__"
        internal const val MASTER_KEY_ALIAS = "_androidx_security_master_key_"
        private const val MASTER_KEY_URI = "android-keystore://$MASTER_KEY_ALIAS"
        private const val NULL_VALUE = "__NULL__"

        /** Opens (or creates) the encrypted prefs [fileName]. Expensive: cache the result. */
        @Throws(GeneralSecurityException::class, java.io.IOException::class)
        fun create(context: Context, fileName: String): SharedPreferences {
            DeterministicAeadConfig.register()
            AeadConfig.register()
            val appContext = context.applicationContext
            val daead = AndroidKeysetManager.Builder()
                .withKeyTemplate(KeyTemplates.get("AES256_SIV"))
                .withSharedPref(appContext, KEY_KEYSET_ALIAS, fileName)
                .withMasterKeyUri(MASTER_KEY_URI)
                .build()
                .keysetHandle
                .getPrimitive(RegistryConfiguration.get(), DeterministicAead::class.java)
            val aead = AndroidKeysetManager.Builder()
                .withKeyTemplate(KeyTemplates.get("AES256_GCM"))
                .withSharedPref(appContext, VALUE_KEYSET_ALIAS, fileName)
                .withMasterKeyUri(MASTER_KEY_URI)
                .build()
                .keysetHandle
                .getPrimitive(RegistryConfiguration.get(), Aead::class.java)
            return TinkEncryptedPrefs(
                fileName = fileName,
                prefs = appContext.getSharedPreferences(fileName, Context.MODE_PRIVATE),
                keyDaead = daead,
                valueAead = aead,
            )
        }
    }

    private enum class EncryptedType(val id: Int) {
        STRING(0), STRING_SET(1), INT(2), LONG(3), FLOAT(4), BOOLEAN(5);

        companion object {
            fun fromId(id: Int): EncryptedType? = entries.firstOrNull { it.id == id }
        }
    }

    private fun isReservedKey(key: String?): Boolean = key == KEY_KEYSET_ALIAS || key == VALUE_KEYSET_ALIAS

    private fun requireNotReserved(key: String?) {
        if (isReservedKey(key)) throw SecurityException("$key is a reserved key for the encryption keyset.")
    }

    internal fun encryptKey(key: String?): String = try {
        Base64.encode(keyDaead.encryptDeterministically((key ?: NULL_VALUE).toByteArray(Charsets.UTF_8), fileName.toByteArray(Charsets.UTF_8)))
    } catch (e: GeneralSecurityException) {
        throw SecurityException("Could not encrypt key. ${e.message}", e)
    }

    private fun decryptKey(encryptedKey: String): String? = try {
        val clear = String(keyDaead.decryptDeterministically(Base64.decode(encryptedKey, Base64.DEFAULT), fileName.toByteArray(Charsets.UTF_8)), Charsets.UTF_8)
        if (clear == NULL_VALUE) null else clear
    } catch (e: GeneralSecurityException) {
        throw SecurityException("Could not decrypt key. ${e.message}", e)
    }

    private fun encryptValue(encryptedKey: String, plain: ByteArray): String = try {
        Base64.encode(valueAead.encrypt(plain, encryptedKey.toByteArray(Charsets.UTF_8)))
    } catch (e: GeneralSecurityException) {
        throw SecurityException("Could not encrypt data: ${e.message}", e)
    }

    private fun getDecryptedObject(key: String?): Any? {
        requireNotReserved(key)
        val encryptedKey = encryptKey(key)
        val encryptedValue = prefs.getString(encryptedKey, null) ?: return null
        val plain = try {
            valueAead.decrypt(Base64.decode(encryptedValue, Base64.DEFAULT), encryptedKey.toByteArray(Charsets.UTF_8))
        } catch (e: GeneralSecurityException) {
            throw SecurityException("Could not decrypt value. ${e.message}", e)
        }
        val buffer = ByteBuffer.wrap(plain)
        val typeId = buffer.int
        return when (EncryptedType.fromId(typeId)) {
            EncryptedType.STRING -> {
                val length = buffer.int
                val value = String(plain, buffer.position(), length, Charsets.UTF_8)
                if (value == NULL_VALUE) null else value
            }
            EncryptedType.INT -> buffer.int
            EncryptedType.LONG -> buffer.long
            EncryptedType.FLOAT -> buffer.float
            EncryptedType.BOOLEAN -> buffer.get() != 0.toByte()
            EncryptedType.STRING_SET -> {
                val set = LinkedHashSet<String>()
                while (buffer.hasRemaining()) {
                    val length = buffer.int
                    set.add(String(plain, buffer.position(), length, Charsets.UTF_8))
                    buffer.position(buffer.position() + length)
                }
                if (set.size == 1 && set.first() == NULL_VALUE) null else set
            }
            null -> throw SecurityException("Unknown type ID for encrypted pref value: $typeId")
        }
    }

    // --- SharedPreferences reads ---

    override fun getAll(): Map<String, *> = buildMap {
        for (encryptedKey in prefs.all.keys) {
            if (isReservedKey(encryptedKey)) continue
            val key = decryptKey(encryptedKey)
            put(key ?: NULL_VALUE, getDecryptedObject(key))
        }
    }

    override fun getString(key: String?, defValue: String?): String? =
        getDecryptedObject(key) as? String ?: defValue

    @Suppress("UNCHECKED_CAST")
    override fun getStringSet(key: String?, defValues: MutableSet<String>?): MutableSet<String>? =
        (getDecryptedObject(key) as? Set<String>)?.toMutableSet() ?: defValues

    override fun getInt(key: String?, defValue: Int): Int = getDecryptedObject(key) as? Int ?: defValue
    override fun getLong(key: String?, defValue: Long): Long = getDecryptedObject(key) as? Long ?: defValue
    override fun getFloat(key: String?, defValue: Float): Float = getDecryptedObject(key) as? Float ?: defValue
    override fun getBoolean(key: String?, defValue: Boolean): Boolean = getDecryptedObject(key) as? Boolean ?: defValue

    override fun contains(key: String?): Boolean {
        requireNotReserved(key)
        return prefs.contains(encryptKey(key))
    }

    override fun edit(): SharedPreferences.Editor = Editor()

    override fun registerOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener) {
        listeners.add(listener)
    }

    override fun unregisterOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener) {
        listeners.remove(listener)
    }

    // --- Editor ---

    private inner class Editor : SharedPreferences.Editor {
        private val editor = prefs.edit()
        private val changedKeys = mutableListOf<String?>()
        private var clearRequested = false

        private fun putEncrypted(key: String?, type: EncryptedType, payloadSize: Int, write: ByteBuffer.() -> Unit): Editor {
            requireNotReserved(key)
            changedKeys.add(key)
            val buffer = ByteBuffer.allocate(Int.SIZE_BYTES + payloadSize)
            buffer.putInt(type.id)
            buffer.write()
            val encryptedKey = encryptKey(key)
            editor.putString(encryptedKey, encryptValue(encryptedKey, buffer.array()))
            return this
        }

        override fun putString(key: String?, value: String?): SharedPreferences.Editor {
            val bytes = (value ?: NULL_VALUE).toByteArray(Charsets.UTF_8)
            return putEncrypted(key, EncryptedType.STRING, Int.SIZE_BYTES + bytes.size) {
                putInt(bytes.size); put(bytes)
            }
        }

        override fun putStringSet(key: String?, values: MutableSet<String>?): SharedPreferences.Editor {
            val items = (values ?: setOf(NULL_VALUE)).map { it.toByteArray(Charsets.UTF_8) }
            return putEncrypted(key, EncryptedType.STRING_SET, items.sumOf { Int.SIZE_BYTES + it.size }) {
                items.forEach { putInt(it.size); put(it) }
            }
        }

        override fun putInt(key: String?, value: Int) = putEncrypted(key, EncryptedType.INT, Int.SIZE_BYTES) { putInt(value) }
        override fun putLong(key: String?, value: Long) = putEncrypted(key, EncryptedType.LONG, Long.SIZE_BYTES) { putLong(value) }
        override fun putFloat(key: String?, value: Float) = putEncrypted(key, EncryptedType.FLOAT, Float.SIZE_BYTES) { putFloat(value) }
        override fun putBoolean(key: String?, value: Boolean) =
            putEncrypted(key, EncryptedType.BOOLEAN, Byte.SIZE_BYTES) { put(if (value) 1 else 0) }

        override fun remove(key: String?): SharedPreferences.Editor {
            requireNotReserved(key)
            editor.remove(encryptKey(key))
            changedKeys.add(key)
            return this
        }

        // The underlying clear() would also wipe the keysets, so remove entries one by one.
        override fun clear(): SharedPreferences.Editor {
            clearRequested = true
            return this
        }

        private fun clearKeysIfNeeded() {
            if (!clearRequested) return
            clearRequested = false
            for (key in getAll().keys) {
                if (key !in changedKeys && !isReservedKey(key)) editor.remove(encryptKey(key))
            }
        }

        override fun commit(): Boolean {
            clearKeysIfNeeded()
            return try {
                editor.commit()
            } finally {
                notifyListeners()
            }
        }

        override fun apply() {
            clearKeysIfNeeded()
            editor.apply()
            notifyListeners()
        }

        private fun notifyListeners() {
            for (listener in listeners) {
                for (key in changedKeys) listener.onSharedPreferenceChanged(this@TinkEncryptedPrefs, key)
            }
            changedKeys.clear()
        }
    }
}

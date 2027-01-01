package com.creapolis.solennix.core.data.push

import android.content.SharedPreferences
import javax.inject.Inject
import javax.inject.Singleton

/** The account this phone's push token was last sent to the backend for. */
data class PushRegistration(val userId: String, val token: String)

interface PushRegistrationStore {
    fun load(): PushRegistration?
    fun save(registration: PushRegistration)
    fun clear()
}

@Singleton
class SharedPreferencesPushRegistrationStore @Inject constructor(
    private val encryptedPrefs: SharedPreferences
) : PushRegistrationStore {

    override fun load(): PushRegistration? {
        val userId = encryptedPrefs.getString(KEY_USER_ID, null) ?: return null
        val token = encryptedPrefs.getString(KEY_TOKEN, null) ?: return null
        return PushRegistration(userId, token)
    }

    override fun save(registration: PushRegistration) {
        encryptedPrefs.edit()
            .putString(KEY_USER_ID, registration.userId)
            .putString(KEY_TOKEN, registration.token)
            .commit()
    }

    override fun clear() {
        encryptedPrefs.edit().remove(KEY_USER_ID).remove(KEY_TOKEN).commit()
    }

    private companion object {
        const val KEY_USER_ID = "push_registration_user_id"
        const val KEY_TOKEN = "push_registration_token"
    }
}

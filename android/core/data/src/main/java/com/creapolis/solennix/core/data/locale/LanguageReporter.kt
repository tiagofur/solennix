package com.creapolis.solennix.core.data.locale

import android.content.Context
import android.content.SharedPreferences
import android.util.Log
import com.creapolis.solennix.core.model.User
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.Endpoints
import com.creapolis.solennix.core.network.put
import dagger.hilt.android.qualifiers.ApplicationContext
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import java.time.Duration
import java.time.Instant
import java.time.OffsetDateTime
import java.util.Locale
import javax.inject.Inject
import javax.inject.Singleton

@Serializable
private data class ProfileUpdatePayload(
    @SerialName("preferred_language") val preferredLanguage: String,
    @SerialName("default_currency") val defaultCurrency: String? = null
)

interface LanguageReportStoring {
    fun getLastReportedLanguage(): String?
    fun setLastReportedLanguage(language: String?)
    fun getCurrencySuggestedUserId(): String?
    fun setCurrencySuggestedUserId(userId: String?)
}

@Singleton
class SharedPreferencesLanguageStore @Inject constructor(
    @ApplicationContext context: Context
) : LanguageReportStoring {
    private val prefs: SharedPreferences = context.getSharedPreferences("language_report_prefs", Context.MODE_PRIVATE)

    override fun getLastReportedLanguage(): String? {
        return prefs.getString("lastReportedLanguage", null)
    }

    override fun setLastReportedLanguage(language: String?) {
        prefs.edit().putString("lastReportedLanguage", language).apply()
    }

    override fun getCurrencySuggestedUserId(): String? {
        return prefs.getString("currencySuggestedUserId", null)
    }

    override fun setCurrencySuggestedUserId(userId: String?) {
        prefs.edit().putString("currencySuggestedUserId", userId).apply()
    }
}

/**
 * Reports the phone's language to the account.
 *
 * The phone's currency is only a suggestion for an account created moments ago. After
 * that the currency belongs to the account: quotes and events are priced in it, so
 * switching the phone's language must never change it.
 */
@Singleton
class LanguageReporter @Inject constructor(
    private val store: LanguageReportStoring,
    private val authManager: AuthManager,
    private val apiService: ApiService
) {
    // Allows injecting custom providers for tests, similar to Swift's testable init
    var currentLanguageProvider: () -> String = {
        Locale.getDefault().language.takeIf { it == "es" || it == "en" } ?: "es"
    }

    var currentCurrencyProvider: () -> String = {
        try {
            java.util.Currency.getInstance(Locale.getDefault()).currencyCode
        } catch (e: Exception) {
            "MXN"
        }
    }

    var nowProvider: () -> Instant = Instant::now

    suspend fun reportIfNeeded(): Boolean = withContext(Dispatchers.IO) {
        val currentLang = currentLanguageProvider()
        // Authenticated can be announced just before the user is stored.
        val user = withTimeoutOrNull(USER_WAIT_MS) { authManager.currentUser.filterNotNull().first() }
        val suggestedCurrency = user?.let(::currencyToSuggest)

        if (currentLang == store.getLastReportedLanguage() && suggestedCurrency == null) {
            return@withContext false
        }

        try {
            val updatedUser: User = apiService.put(
                Endpoints.UPDATE_PROFILE,
                ProfileUpdatePayload(preferredLanguage = currentLang, defaultCurrency = suggestedCurrency)
            )
            authManager.storeUser(updatedUser)
            store.setLastReportedLanguage(currentLang)
            if (suggestedCurrency != null) store.setCurrencySuggestedUserId(user.id)
            true
        } catch (e: Exception) {
            Log.e("LanguageReporter", "Failed to report preferred language: $currentLang", e)
            false
        }
    }

    private fun currencyToSuggest(user: User): String? {
        val createdAt = runCatching { OffsetDateTime.parse(user.createdAt).toInstant() }.getOrNull() ?: return null
        val isNewAccount = Duration.between(createdAt, nowProvider()).abs() < NEW_ACCOUNT_WINDOW
        return currentCurrencyProvider().takeIf {
            isNewAccount &&
                user.defaultCurrencyCode == DEFAULT_CURRENCY &&
                it != DEFAULT_CURRENCY &&
                store.getCurrencySuggestedUserId() != user.id
        }
    }

    private companion object {
        const val DEFAULT_CURRENCY = "MXN"
        const val USER_WAIT_MS = 5_000L
        val NEW_ACCOUNT_WINDOW: Duration = Duration.ofHours(1)
    }
}

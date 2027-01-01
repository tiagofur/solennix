package com.creapolis.solennix.core.data.repository

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import com.creapolis.solennix.core.data.locale.AppLocaleManager
import com.creapolis.solennix.core.model.ThemeConfig
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class SettingsRepositoryImpl @Inject constructor(
    private val dataStore: DataStore<Preferences>,
    @dagger.hilt.android.qualifiers.ApplicationContext private val context: android.content.Context
) : SettingsRepository {

    private val THEME_CONFIG_KEY = stringPreferencesKey("theme_config")
    private val APP_LANGUAGE_KEY = stringPreferencesKey("app_language")

    init {
        CoroutineScope(Dispatchers.IO).launch {
            dataStore.edit { preferences ->
                if (preferences.contains(APP_LANGUAGE_KEY)) {
                    preferences.remove(APP_LANGUAGE_KEY)
                }
            }
        }
    }

    override val themeConfig: Flow<ThemeConfig> = dataStore.data.map { preferences ->
        val themeString = preferences[THEME_CONFIG_KEY] ?: ThemeConfig.SYSTEM_DEFAULT.name
        try {
            ThemeConfig.valueOf(themeString)
        } catch (e: IllegalArgumentException) {
            ThemeConfig.SYSTEM_DEFAULT
        }
    }

    override suspend fun setThemeConfig(config: ThemeConfig) {
        dataStore.edit { preferences ->
            preferences[THEME_CONFIG_KEY] = config.name
        }
    }
}

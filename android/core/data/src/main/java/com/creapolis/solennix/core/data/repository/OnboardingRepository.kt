package com.creapolis.solennix.core.data.repository

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import com.creapolis.solennix.core.model.AppliedStarterCatalog
import com.creapolis.solennix.core.model.ApplyStarterCatalogRequest
import com.creapolis.solennix.core.model.StarterCatalogsResponse
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.Endpoints
import com.creapolis.solennix.core.network.get
import com.creapolis.solennix.core.network.post
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map
import javax.inject.Inject
import javax.inject.Singleton

/**
 * Onboarding starter catalog (issue #1431, parity with web/iOS) plus the
 * device-local "first quick quote done" flag the backend does not track.
 */
@Singleton
class OnboardingRepository @Inject constructor(
    private val apiService: ApiService,
    private val dataStore: DataStore<Preferences>
) {
    private val quickQuoteDoneKey = booleanPreferencesKey("onboarding_quick_quote_done")

    val quickQuoteDone: Flow<Boolean> = dataStore.data.map { it[quickQuoteDoneKey] ?: false }

    suspend fun markQuickQuoteDone() {
        dataStore.edit { it[quickQuoteDoneKey] = true }
    }

    suspend fun getStarterCatalogs(): StarterCatalogsResponse =
        apiService.get(Endpoints.ONBOARDING_STARTER_CATALOGS)

    /** Creates the vertical's example products. Throws on 409 when the catalog has items. */
    suspend fun applyStarterCatalog(vertical: String): AppliedStarterCatalog =
        apiService.post(Endpoints.ONBOARDING_STARTER_CATALOG, ApplyStarterCatalogRequest(vertical))
}

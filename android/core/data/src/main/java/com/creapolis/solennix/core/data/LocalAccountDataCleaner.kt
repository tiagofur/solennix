package com.creapolis.solennix.core.data

import com.creapolis.solennix.core.data.repository.RecentSearchRepository
import com.creapolis.solennix.core.data.search.AppSearchIndexer
import com.creapolis.solennix.core.data.widget.WidgetSyncTrigger
import com.creapolis.solennix.core.network.LocalAccountData
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class LocalAccountDataCleaner @Inject constructor(
    private val localCacheManager: LocalCacheManager,
    private val recentSearchRepository: RecentSearchRepository,
    private val appSearchIndexer: AppSearchIndexer,
    private val widgetSyncTrigger: WidgetSyncTrigger
) : LocalAccountData {

    override suspend fun clear() {
        try {
            localCacheManager.clearAll()
            recentSearchRepository.clearQueries()
        } finally {
            hide()
        }
    }

    override suspend fun hide() {
        try {
            // Device search must not show this account's clients, events and products (#835).
            appSearchIndexer.removeAll()
        } finally {
            widgetSyncTrigger.clearKpiSnapshot()
            // Unconditional: the session is already closed, so widgets draw their signed-out state.
            widgetSyncTrigger.refreshAllUnconditional()
        }
    }
}

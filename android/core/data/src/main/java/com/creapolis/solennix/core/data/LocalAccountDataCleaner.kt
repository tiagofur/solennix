package com.creapolis.solennix.core.data

import com.creapolis.solennix.core.data.repository.RecentSearchRepository
import com.creapolis.solennix.core.data.search.AppSearchIndexer
import com.creapolis.solennix.core.data.unsent.UnsentChangesStore
import com.creapolis.solennix.core.data.unsent.UnsentChangesUploader
import com.creapolis.solennix.core.data.widget.WidgetSyncTrigger
import com.creapolis.solennix.core.network.LocalAccountData
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class LocalAccountDataCleaner @Inject constructor(
    private val unsentChangesUploader: UnsentChangesUploader,
    private val unsentChangesStore: UnsentChangesStore,
    private val localCacheManager: LocalCacheManager,
    private val recentSearchRepository: RecentSearchRepository,
    private val appSearchIndexer: AppSearchIndexer,
    private val widgetSyncTrigger: WidgetSyncTrigger
) : LocalAccountData {

    override suspend fun sendUnsent() = unsentChangesUploader.upload()

    override suspend fun restoreUnsent(accountId: String) = unsentChangesStore.restore(accountId)

    override suspend fun clear(accountId: String?, keepUnsent: Boolean) {
        try {
            // An answer that arrives later would write into the next account's data.
            unsentChangesUploader.awaitIdle()
            if (keepUnsent) {
                unsentChangesStore.hold(accountId)
            } else if (accountId != null) {
                unsentChangesStore.discard(accountId)
            }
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

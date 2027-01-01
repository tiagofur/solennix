package com.creapolis.solennix.core.data

import com.creapolis.solennix.core.data.repository.RecentSearchRepository
import com.creapolis.solennix.core.data.search.AppSearchIndexer
import com.creapolis.solennix.core.data.widget.WidgetSyncTrigger
import io.mockk.coEvery
import io.mockk.coVerify
import io.mockk.coVerifyOrder
import io.mockk.mockk
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class LocalAccountDataCleanerTest {

    private val cache = mockk<LocalCacheManager>(relaxed = true)
    private val searches = mockk<RecentSearchRepository>(relaxed = true)
    private val index = mockk<AppSearchIndexer>(relaxed = true)
    private val widgets = mockk<WidgetSyncTrigger>(relaxed = true)
    private val cleaner = LocalAccountDataCleaner(cache, searches, index, widgets)

    @Test
    fun `clear deletes everything and then redraws the widgets`() = runTest {
        cleaner.clear()

        coVerifyOrder {
            cache.clearAll()
            searches.clearQueries()
            index.removeAll()
            widgets.clearKpiSnapshot()
            widgets.refreshAllUnconditional()
        }
    }

    @Test
    fun `hide keeps the records`() = runTest {
        cleaner.hide()

        coVerify { index.removeAll() }
        coVerify { widgets.clearKpiSnapshot() }
        coVerify(exactly = 0) { cache.clearAll() }
    }

    @Test
    fun `a cache that cannot be deleted is reported but search and widgets are still cleared`() = runTest {
        coEvery { cache.clearAll() } throws IllegalStateException("disk")

        assertTrue(runCatching { cleaner.clear() }.isFailure)

        coVerify { index.removeAll() }
        coVerify { widgets.refreshAllUnconditional() }
    }
}

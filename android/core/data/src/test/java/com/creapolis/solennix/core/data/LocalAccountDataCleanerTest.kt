package com.creapolis.solennix.core.data

import com.creapolis.solennix.core.data.repository.RecentSearchRepository
import com.creapolis.solennix.core.data.search.AppSearchIndexer
import com.creapolis.solennix.core.data.unsent.UnsentChangesStore
import com.creapolis.solennix.core.data.unsent.UnsentChangesUploader
import com.creapolis.solennix.core.data.widget.WidgetSyncTrigger
import io.mockk.coEvery
import io.mockk.coVerify
import io.mockk.coVerifyOrder
import io.mockk.mockk
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class LocalAccountDataCleanerTest {

    private val uploader = mockk<UnsentChangesUploader>(relaxed = true)
    private val store = mockk<UnsentChangesStore>(relaxed = true)
    private val cache = mockk<LocalCacheManager>(relaxed = true)
    private val searches = mockk<RecentSearchRepository>(relaxed = true)
    private val index = mockk<AppSearchIndexer>(relaxed = true)
    private val widgets = mockk<WidgetSyncTrigger>(relaxed = true)
    private val cleaner = LocalAccountDataCleaner(uploader, store, cache, searches, index, widgets)

    @Test
    fun `clear sets the unsent changes aside, deletes everything and then redraws the widgets`() = runTest {
        cleaner.clear("a", keepUnsent = true)

        coVerifyOrder {
            uploader.awaitIdle()
            store.hold("a")
            cache.clearAll()
            searches.clearQueries()
            index.removeAll()
            widgets.clearKpiSnapshot()
            widgets.refreshAllUnconditional()
        }
    }

    @Test
    fun `nothing is deleted if the unsent changes could not be set aside`() = runTest {
        coEvery { store.hold(any()) } throws IllegalStateException("disk")

        assertTrue(runCatching { cleaner.clear("a", keepUnsent = true) }.isFailure)

        coVerify(exactly = 0) { cache.clearAll() }
    }

    @Test
    fun `a deleted account leaves no unsent changes`() = runTest {
        cleaner.clear("a", keepUnsent = false)

        coVerify { store.discard("a") }
        coVerify(exactly = 0) { store.hold(any()) }
        coVerify { cache.clearAll() }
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

        assertTrue(runCatching { cleaner.clear("a", keepUnsent = true) }.isFailure)

        coVerify { index.removeAll() }
        coVerify { widgets.refreshAllUnconditional() }
    }
}

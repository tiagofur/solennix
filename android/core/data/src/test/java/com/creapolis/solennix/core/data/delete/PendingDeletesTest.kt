package com.creapolis.solennix.core.data.delete

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

@OptIn(ExperimentalCoroutinesApi::class)
class PendingDeletesTest {

    private val deleted = mutableListOf<String>()

    private fun PendingDeletes.scheduleRecording(id: String) =
        schedule(id, onFailure = { throw it }) { deleted += id }

    @Test
    fun `hides the item at once and deletes it when the window closes`() = runTest {
        val pending = PendingDeletes(this)
        pending.scheduleRecording("a")

        assertEquals(setOf("a"), pending.ids.value)
        advanceTimeBy(PendingDeletes.UNDO_WINDOW_MS - 1)
        assertEquals(emptyList<String>(), deleted)

        advanceUntilIdle()
        assertEquals(listOf("a"), deleted)
        assertEquals(emptySet<String>(), pending.ids.value)
    }

    @Test
    fun `a second delete does not cancel the first`() = runTest {
        val pending = PendingDeletes(this)
        pending.scheduleRecording("a")
        advanceTimeBy(2_000)
        pending.scheduleRecording("b")

        advanceUntilIdle()

        assertEquals(listOf("a", "b"), deleted)
    }

    @Test
    fun `undo only brings back that item`() = runTest {
        val pending = PendingDeletes(this)
        pending.scheduleRecording("a")
        pending.scheduleRecording("b")
        pending.undo("a")

        assertEquals(setOf("b"), pending.ids.value)
        advanceUntilIdle()
        assertEquals(listOf("b"), deleted)
    }

    @Test
    fun `flush deletes now and only once`() = runTest {
        val pending = PendingDeletes(this)
        pending.scheduleRecording("a")
        pending.scheduleRecording("b")
        pending.flush()
        runCurrent()

        assertEquals(listOf("a", "b"), deleted.sorted())
        advanceUntilIdle()
        assertEquals(2, deleted.size)
    }

    @Test
    fun `a failed delete shows the item again and reports it`() = runTest {
        val pending = PendingDeletes(this)
        var failure: Exception? = null
        pending.schedule("a", onFailure = { failure = it }) { throw IllegalStateException("offline") }

        advanceUntilIdle()

        assertEquals("offline", failure?.message)
        assertEquals(emptySet<String>(), pending.ids.value)
    }
}

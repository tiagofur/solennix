package com.creapolis.solennix.core.data.delete

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.util.concurrent.ConcurrentHashMap
import javax.inject.Inject
import javax.inject.Singleton

/**
 * Deletes the person can still undo.
 *
 * Belongs to the app and not to a screen: once "deleted" is on screen the delete must
 * happen even if the person leaves that screen or deletes something else meanwhile.
 * Lists hide everything in [ids].
 */
@Singleton
class PendingDeletes(private val scope: CoroutineScope) {

    @Inject
    constructor() : this(CoroutineScope(SupervisorJob() + Dispatchers.Default))

    private class Entry(val commit: () -> Unit) {
        @Volatile var timer: Job? = null
    }

    private val entries = ConcurrentHashMap<String, Entry>()

    private val _ids = MutableStateFlow<Set<String>>(emptySet())
    val ids: StateFlow<Set<String>> = _ids.asStateFlow()

    /** Hides [id] now and runs [delete] when the undo window closes. */
    fun schedule(id: String, onFailure: (Exception) -> Unit, delete: suspend () -> Unit) {
        val entry = Entry(
            commit = {
                scope.launch {
                    try {
                        delete()
                    } catch (e: Exception) {
                        onFailure(e)
                    } finally {
                        _ids.update { it - id }
                    }
                }
            }
        )
        if (entries.putIfAbsent(id, entry) != null) return
        _ids.update { it + id }
        entry.timer = scope.launch {
            delay(UNDO_WINDOW_MS)
            commit(id)
        }
    }

    /** Brings [id] back. Does nothing if the delete already started. */
    fun undo(id: String) {
        val entry = entries.remove(id) ?: return
        entry.timer?.cancel()
        _ids.update { it - id }
    }

    /** Runs every pending delete now, for when the app may be closed before the window ends. */
    fun flush() {
        entries.keys.toList().forEach(::commit)
    }

    /** Removing the entry first makes sure undo, the timer and [flush] never act on it twice. */
    private fun commit(id: String) {
        val entry = entries.remove(id) ?: return
        entry.commit()
        entry.timer?.cancel()
    }

    companion object {
        /** Slightly longer than a long snackbar (10 s), so its undo button always works. */
        const val UNDO_WINDOW_MS = 10_500L
    }
}

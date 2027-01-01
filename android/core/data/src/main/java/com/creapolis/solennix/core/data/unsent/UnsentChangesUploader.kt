package com.creapolis.solennix.core.data.unsent

import android.util.Log
import com.creapolis.solennix.core.data.repository.ClientRepository
import com.creapolis.solennix.core.data.repository.EventRepository
import com.creapolis.solennix.core.data.repository.StaffRepository
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.AuthManager.AuthState
import com.creapolis.solennix.core.network.SolennixException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import javax.inject.Inject
import javax.inject.Singleton

/** Sends the changes saved without a connection, always under the account that made them. */
@Singleton
class UnsentChangesUploader @Inject constructor(
    private val authManager: AuthManager,
    private val eventRepository: EventRepository,
    private val clientRepository: ClientRepository,
    private val staffRepository: StaffRepository
) {
    private val mutex = Mutex()
    private val runs = MutableStateFlow(0)

    /** Sends when a session opens. When it ends, whatever was being sent is cancelled. */
    fun start(scope: CoroutineScope): Job = scope.launch {
        combine(authManager.authState, authManager.currentUser.map { it?.id }, runs, ::Triple)
            .distinctUntilChanged()
            .collectLatest { upload() }
    }

    fun onAppForegrounded() = runs.update { it + 1 }

    /** Returns once nothing is being sent. After the session ends, nothing else starts. */
    suspend fun awaitIdle() = mutex.withLock { }

    suspend fun upload(): Unit = mutex.withLock {
        val userId = openAccount() ?: return
        try {
            eventRepository.getPendingEvents().forEach { pending ->
                send(userId, pending.event.userId) { eventRepository.sendPending(pending) }
            }
            clientRepository.getPendingDeletions().forEach { client ->
                send(userId, client.userId) { clientRepository.sendDeletion(client.id) }
            }
            staffRepository.getPendingDeletions().forEach { member ->
                send(userId, member.userId) { staffRepository.sendDeletion(member.id) }
            }
        } catch (e: SolennixException.Network) {
            Log.w(TAG, "No connection: the remaining changes stay queued")
        }
    }

    private suspend fun send(userId: String, ownerId: String, block: suspend () -> Unit) {
        // Rows created on the phone have no owner yet. Others may come from an older version's leftovers.
        if (ownerId.isNotBlank() && ownerId != userId) return
        if (openAccount() != userId) return
        try {
            block()
        } catch (e: Exception) {
            // ApiService reports a cancelled request as an error of its own.
            currentCoroutineContext().ensureActive()
            if (e is SolennixException.Network) throw e
            Log.w(TAG, "A change was not accepted and stays queued", e)
        }
    }

    private fun openAccount(): String? =
        authManager.currentUser.value?.id?.takeIf { authManager.authState.value == AuthState.Authenticated }

    private companion object {
        const val TAG = "UnsentChangesUploader"
    }
}

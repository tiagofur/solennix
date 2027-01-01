package com.creapolis.solennix.push

import com.creapolis.solennix.core.data.push.PushTokenSource
import com.google.android.gms.tasks.Task
import com.google.firebase.messaging.FirebaseMessaging
import dagger.Binds
import dagger.Module
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import kotlinx.coroutines.suspendCancellableCoroutine
import javax.inject.Inject
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

class FirebasePushTokenSource @Inject constructor() : PushTokenSource {

    override suspend fun currentToken(): String = FirebaseMessaging.getInstance().token.await()

    override suspend fun discardToken() {
        FirebaseMessaging.getInstance().deleteToken().await()
    }

    private suspend fun <T> Task<T>.await(): T = suspendCancellableCoroutine { continuation ->
        addOnCompleteListener { task ->
            val error = task.exception
            when {
                task.isCanceled -> continuation.cancel()
                error != null -> continuation.resumeWithException(error)
                else -> continuation.resume(task.result)
            }
        }
    }
}

@Module
@InstallIn(SingletonComponent::class)
interface PushModule {
    @Binds
    fun bindsPushTokenSource(source: FirebasePushTokenSource): PushTokenSource
}

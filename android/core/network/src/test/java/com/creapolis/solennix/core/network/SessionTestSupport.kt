package com.creapolis.solennix.core.network

import android.content.SharedPreferences
import com.creapolis.solennix.core.model.User
import io.ktor.client.HttpClient
import io.ktor.client.request.HttpSendPipeline
import io.ktor.http.HttpHeaders
import io.ktor.http.encodedPath
import io.mockk.every
import io.mockk.mockk

/** Preferences that really save, in [saved]. */
fun fakePrefs(saved: MutableMap<String, Any>) = mockk<SharedPreferences> {
    every { getString(any(), any()) } answers { saved[firstArg()] as String? ?: secondArg() }
    every { getBoolean(any(), any()) } answers { saved[firstArg()] as Boolean? ?: secondArg() }
    every { edit() } returns mockk(relaxed = true) {
        every { putString(any(), any()) } answers { saved[firstArg()] = secondArg<String>(); self as SharedPreferences.Editor }
        every { putBoolean(any(), any()) } answers { saved[firstArg()] = secondArg<Boolean>(); self as SharedPreferences.Editor }
        every { remove(any()) } answers { saved.remove(firstArg<String>()); self as SharedPreferences.Editor }
    }
}

/** Opens a session with tokens access-[id] and refresh-[id]. */
suspend fun AuthManager.signIn(id: String) =
    startSession("access-$id", "refresh-$id", User(id = id, email = "$id@test.dev", name = id))

fun AuthManager.sessionClient(): HttpClient =
    AuthManager::class.java.getDeclaredField("refreshHttpClient")
        .apply { isAccessible = true }
        .get(this) as HttpClient

/** Logs each request and stops it before the network. */
fun HttpClient.recordRequests(log: MutableList<String>) =
    sendPipeline.intercept(HttpSendPipeline.Before) {
        log += "${context.url.encodedPath} ${context.headers[HttpHeaders.Authorization]}"
        error("stop before the network")
    }

package com.creapolis.solennix.core.network

import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.request.post
import io.ktor.client.request.put
import io.ktor.http.HttpStatusCode
import io.mockk.mockk
import kotlinx.coroutines.runBlocking
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test
import java.io.IOException

/** The real client against a server that fails once. */
class EventCreationRetryTest {

    private var requests = 0
    private var fail: () -> HttpStatusCode = { throw IOException("answer lost") }
    private val client = KtorClient(
        mockk<AuthManager>(relaxed = true),
        MockEngine { respond("{}", if (++requests == 1) fail() else HttpStatusCode.OK) }
    ).httpClient

    @Test
    fun `creating an event is never repeated`() = runBlocking {
        runCatching { client.post(Endpoints.EVENTS) }
        assertEquals(1, requests)

        requests = 0
        fail = { HttpStatusCode.BadGateway }
        runCatching { client.post(Endpoints.EVENTS) }
        assertEquals(1, requests)
    }

    @Test
    fun `other requests are still repeated`() = runBlocking {
        client.put(Endpoints.event("e1"))

        assertEquals(2, requests)
    }
}

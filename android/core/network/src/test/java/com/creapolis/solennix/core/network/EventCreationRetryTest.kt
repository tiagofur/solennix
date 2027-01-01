package com.creapolis.solennix.core.network

import android.util.Log
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.request.get
import io.ktor.client.request.post
import io.ktor.client.request.put
import io.ktor.client.request.setBody
import io.ktor.http.HttpStatusCode
import io.mockk.every
import io.mockk.mockk
import io.mockk.mockkStatic
import io.mockk.unmockkAll
import kotlinx.coroutines.runBlocking
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test
import java.io.IOException
import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.concurrent.atomic.AtomicInteger
import kotlin.concurrent.thread

/** The real client against servers that fail. None of them is outside this computer. */
class EventCreationRetryTest {

    private var requests = 0
    private var fail: () -> HttpStatusCode = { throw IOException("answer lost") }
    private val client = KtorClient(
        mockk<AuthManager>(relaxed = true),
        MockEngine { respond("{}", if (++requests == 1) fail() else HttpStatusCode.OK) }
    ).httpClient

    @AfterEach
    fun tearDown() = unmockkAll()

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
    fun `creating an event is not repeated when a reused connection drops`() {
        mockkStatic(Log::class)
        every { Log.i(any(), any<String>()) } returns 0
        every { Log.w(any(), any<String>()) } returns 0
        val creations = AtomicInteger()
        ServerSocket(0, 50, InetAddress.getLoopbackAddress()).use { server ->
            thread(isDaemon = true) {
                while (!server.isClosed) {
                    val socket = try { server.accept() } catch (e: IOException) { break }
                    thread(isDaemon = true) { socket.use { it.answerUntilACreation(creations) } }
                }
            }
            val real = KtorClient(mockk<AuthManager>(relaxed = true)).httpClient
            val url = "http://127.0.0.1:${server.localPort}/api/events"

            runBlocking {
                real.get(url)
                assertTrue(runCatching { real.post(url) { setBody("{}") } }.isFailure)
            }
        }

        assertEquals(1, creations.get())
    }

    /** Answers GET requests and closes the connection after reading a whole POST. */
    private fun Socket.answerUntilACreation(creations: AtomicInteger) {
        val input = getInputStream().bufferedReader()
        while (true) {
            val method = (input.readLine() ?: return).substringBefore(' ')
            var length = 0
            while (true) {
                val line = input.readLine()
                if (line.isNullOrEmpty()) break
                if (line.startsWith("Content-Length:", ignoreCase = true)) length = line.substringAfter(':').trim().toInt()
            }
            repeat(length) { input.read() }
            if (method == "POST") {
                creations.incrementAndGet()
                return
            }
            getOutputStream().write("HTTP/1.1 200 OK\r\nContent-Length: 2\r\n\r\n{}".toByteArray())
        }
    }

    @Test
    fun `other requests are still repeated`() = runBlocking {
        client.put(Endpoints.event("e1"))

        assertEquals(2, requests)
    }
}

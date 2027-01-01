package com.creapolis.solennix.core.network

import java.net.InetAddress
import java.net.ServerSocket
import java.net.Socket
import java.util.concurrent.Executors

/** Minimal HTTP server on this computer. [answer] may block to simulate a slow backend. */
class FakeBackend(
    private val answer: (path: String, authorization: String?) -> Pair<Int, String>
) : AutoCloseable {
    private val socket = ServerSocket(0, 50, InetAddress.getByName("127.0.0.1"))
    private val threads = Executors.newCachedThreadPool()
    val port: Int = socket.localPort

    init {
        threads.execute {
            while (!socket.isClosed) {
                val connection = runCatching { socket.accept() }.getOrNull() ?: break
                threads.execute { runCatching { connection.use(::serve) } }
            }
        }
    }

    private fun serve(connection: Socket) {
        val input = connection.getInputStream().buffered()
        fun line() = buildString {
            while (true) {
                val c = input.read()
                if (c < 0 || c == '\n'.code) break
                if (c != '\r'.code) append(c.toChar())
            }
        }
        val path = line().split(" ")[1]
        val headers = generateSequence { line().takeIf { it.isNotEmpty() } }
            .associate { it.substringBefore(":").lowercase() to it.substringAfter(":").trim() }
        repeat(headers["content-length"]?.toInt() ?: 0) { input.read() }

        val (status, body) = answer(path, headers["authorization"])
        connection.getOutputStream().write(
            ("HTTP/1.1 $status Test\r\nContent-Type: application/json\r\n" +
                "Content-Length: ${body.length}\r\nConnection: close\r\n\r\n$body").toByteArray()
        )
    }

    override fun close() {
        socket.close()
        threads.shutdownNow()
    }
}

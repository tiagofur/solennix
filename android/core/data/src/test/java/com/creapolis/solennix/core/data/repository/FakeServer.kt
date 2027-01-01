package com.creapolis.solennix.core.data.repository

import android.content.Context
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.KtorClient
import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.plugins.contentnegotiation.ContentNegotiation
import io.ktor.client.plugins.defaultRequest
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import io.ktor.http.content.OutgoingContent
import io.ktor.http.contentType
import io.ktor.http.headersOf
import io.ktor.serialization.kotlinx.json.json
import io.mockk.every
import io.mockk.mockk
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonObject
import java.io.IOException

/** Assigns its own ids and follows the rules of X-Idempotency-Key (`middleware/idempotency.go`). */
class FakeServer {
    data class Creation(val path: String, val key: String?, val body: JsonObject)

    val records = linkedMapOf<String, JsonObject>()
    /** Every creation received, also the repeated and refused ones. */
    val creations = mutableListOf<Creation>()
    val updates = mutableListOf<JsonObject>()
    var offline = false
    var loseAnswers = false
    /** The backend also answers 404 to the detail of a record when its database fails. */
    var detailFails = false
    /** Status answered to creations without looking at them. */
    var failCreations: HttpStatusCode? = null
    var refuse: (HttpMethod, JsonObject?) -> Boolean = { _, _ -> false }
    var onAnswer: suspend () -> Unit = {}

    private val answers = mutableMapOf<String, Pair<Creation, String>>()
    private val json = Json { ignoreUnknownKeys = true; coerceInputValues = true }

    fun forgetKeys() = answers.clear()

    private val engine = MockEngine { request ->
        if (offline) throw IOException("offline")
        val path = request.url.encodedPath
        val id = path.substringAfterLast('/')
        val body = (request.body as? OutgoingContent.ByteArrayContent)?.bytes()?.decodeToString()
            ?.takeIf { it.isNotBlank() }?.let { json.parseToJsonElement(it).jsonObject }
        fun answer(text: String, status: HttpStatusCode = HttpStatusCode.OK, isRepeated: Boolean = false) = respond(
            text, status,
            if (isRepeated) {
                headersOf(HttpHeaders.ContentType to listOf("application/json"), "Idempotency-Replayed" to listOf("true"))
            } else {
                headersOf(HttpHeaders.ContentType, "application/json")
            }
        )
        val missing = { answer("""{"error":"x"}""", HttpStatusCode.NotFound) }

        val creation = if (request.method == HttpMethod.Post) Creation(path, request.headers["X-Idempotency-Key"], body!!) else null
        if (creation != null) {
            creations += creation
            failCreations?.let { return@MockEngine answer("""{"error":"x"}""", it) }
            answers[creation.key]?.let { (first, text) ->
                if (first != creation) return@MockEngine answer("""{"error":"reused"}""", HttpStatusCode.UnprocessableEntity)
                if (loseAnswers) throw IOException("lost")
                return@MockEngine answer(text, HttpStatusCode.Created, isRepeated = true)
            }
        }
        if (refuse(request.method, body)) return@MockEngine answer("""{"error":"refused"}""", HttpStatusCode.BadRequest)
        val result = when (request.method) {
            HttpMethod.Post -> {
                val newId = "server-${creations.size}"
                // Postgres returns the times with seconds.
                val times = listOf("start_time", "end_time").mapNotNull { key ->
                    (body!![key] as? JsonPrimitive)?.takeIf { it.isString }?.let { key to JsonPrimitive(it.content + ":00") }
                }
                JsonObject(body!! + times + ("id" to JsonPrimitive(newId))).also { records[newId] = it }.toString()
                    .also { text -> creation!!.key?.let { answers[it] = creation to text } }
            }
            HttpMethod.Put -> {
                val stored = records[id] ?: return@MockEngine missing()
                updates += body!!
                JsonObject(stored + body + ("id" to JsonPrimitive(id))).also { records[id] = it }.toString()
            }
            HttpMethod.Delete -> {
                records.remove(id) ?: return@MockEngine missing()
                "{}"
            }
            else -> if (path.count { it == '/' } > 1 && path != "/staff/teams") {
                records[id]?.takeIf { !detailFails }?.toString() ?: return@MockEngine missing()
            } else {
                records.values.toString()
            }
        }
        onAnswer()
        if (loseAnswers) throw IOException("lost")
        answer(result)
    }

    val api = ApiService(
        mockk<KtorClient> {
            every { httpClient } returns HttpClient(engine) {
                expectSuccess = true
                install(ContentNegotiation) { json(json) }
                defaultRequest {
                    url("https://api.test/")
                    contentType(ContentType.Application.Json)
                }
            }
        },
        mockk<Context>(relaxed = true)
    )
}

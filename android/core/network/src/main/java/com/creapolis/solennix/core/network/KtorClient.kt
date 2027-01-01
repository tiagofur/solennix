package com.creapolis.solennix.core.network

import android.util.Log
import io.ktor.client.*
import io.ktor.client.engine.HttpClientEngine
import io.ktor.client.engine.okhttp.*
import io.ktor.client.plugins.*
import io.ktor.client.plugins.auth.*
import io.ktor.client.plugins.auth.providers.*
import io.ktor.client.plugins.contentnegotiation.*
import io.ktor.client.plugins.logging.*
import io.ktor.client.request.*
import io.ktor.client.statement.request
import io.ktor.http.*
import io.ktor.serialization.kotlinx.json.*
import kotlinx.serialization.json.Json
import okhttp3.CertificatePinner
import okhttp3.RequestBody
import okio.BufferedSink
import java.util.concurrent.TimeUnit
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class KtorClient internal constructor(
    private val authManager: AuthManager,
    engine: HttpClientEngine
) {
    @Inject
    constructor(authManager: AuthManager) : this(authManager, createEngine())

    val httpClient = HttpClient(engine) {
        install(ContentNegotiation) {
            json(Json {
                ignoreUnknownKeys = true
                isLenient = true
                encodeDefaults = false
                coerceInputValues = true
            })
        }
        
        install(HttpRequestRetry) {
            maxRetries = 3
            retryIf { request, response ->
                !isEventCreation(request.method, request.url.encodedPath) && !response.status.isSuccess() && response.status.value >= 500
            }
            retryOnExceptionIf { request, cause ->
                !isEventCreation(request.method, request.url.encodedPath) && cause is java.io.IOException
            }
            exponentialDelay()
        }

        install(Auth) {
            bearer {
                // AuthManager owns the session. A copy kept here would outlive it, and requests
                // after signing in as someone else would still go out as the previous account.
                cacheTokens = false
                loadTokens {
                    authManager.getBearerTokens()
                }
                refreshTokens {
                    // Another request may have refreshed already: compare with the token this one sent.
                    val sent = response.request.headers[HttpHeaders.Authorization]
                    val freshTokens = authManager.getBearerTokens()
                    if (freshTokens != null && sent != "Bearer ${freshTokens.accessToken}") {
                        freshTokens
                    } else {
                        authManager.refreshAndGetTokens()
                    }
                }
                sendWithoutRequest { request ->
                    request.url.host == BuildConfig.API_HOST
                }
            }
        }

        if (BuildConfig.DEBUG) {
            install(Logging) {
                level = LogLevel.HEADERS
                logger = Logger.DEFAULT
                sanitizeHeader { header -> header == HttpHeaders.Authorization }
            }
        }

        defaultRequest {
            url(BuildConfig.API_BASE_URL)
            contentType(ContentType.Application.Json)
            header("X-Client-Platform", "android")
            // Runs on every request, so a language change applies without a restart.
            header(HttpHeaders.AcceptLanguage, appLanguage())
        }

        expectSuccess = true
    }
}

/**
 * EventRepository keeps the event queued and sends it again later. Repeating it here as well would
 * duplicate it on a server that does not know X-Idempotency-Key yet.
 */
private fun isEventCreation(method: HttpMethod, path: String) =
    method == HttpMethod.Post && path.endsWith("/${Endpoints.EVENTS}")

/** OkHttp repeats by itself a request whose connection drops, unless its body can be sent only once. */
private class SingleUseBody(private val body: RequestBody) : RequestBody() {
    override fun contentType() = body.contentType()
    override fun contentLength() = body.contentLength()
    override fun writeTo(sink: BufferedSink) = body.writeTo(sink)
    override fun isOneShot() = true
}

private fun createEngine(): HttpClientEngine = OkHttp.create {
    addInterceptor { chain ->
        val request = chain.request()
        val body = request.body
        if (body != null && isEventCreation(HttpMethod.parse(request.method), request.url.encodedPath)) {
            chain.proceed(request.newBuilder().method(request.method, SingleUseBody(body)).build())
        } else {
            chain.proceed(request)
        }
    }
    config {
        connectTimeout(30, TimeUnit.SECONDS)
        readTimeout(30, TimeUnit.SECONDS)
        writeTimeout(30, TimeUnit.SECONDS)

        buildCertificatePinner()?.let { certificatePinner(it) }
    }
}

private const val TAG = "KtorClient"

/**
 * Builds a [CertificatePinner] from `BuildConfig.SSL_PINS`, or returns null if no pins are
 * configured (debug/development against localhost).
 *
 * Pins must be supplied as a comma-separated list of `sha256/<base64>=` entries via the
 * `SOLENNIX_SSL_PINS` env var or gradle property. At least two pins (current + backup) are
 * required for release builds — enforced in `app/build.gradle.kts`.
 *
 * See `obsidian/Solennix/Android/Firma y Secretos de Release.md` for the openssl commands
 * used to compute pins.
 */
private fun buildCertificatePinner(): CertificatePinner? {
    val pins = BuildConfig.SSL_PINS
        .split(",")
        .map { it.trim() }
        .filter { it.isNotBlank() }

    if (pins.isEmpty()) {
        Log.w(
            TAG,
            "SSL pinning DISABLED: BuildConfig.SSL_PINS is empty. This is only safe for " +
                "debug builds against localhost/staging. Release builds must define " +
                "SOLENNIX_SSL_PINS — see Firma y Secretos de Release.md"
        )
        return null
    }

    return CertificatePinner.Builder().apply {
        pins.forEach { pin -> add(BuildConfig.API_HOST, pin) }
    }.build()
}

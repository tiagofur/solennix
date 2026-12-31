package com.creapolis.solennix.core.network

import android.util.Log
import io.ktor.client.HttpClient
import io.ktor.client.plugins.HttpSend
import io.ktor.client.plugins.plugin
import io.ktor.client.request.get
import io.ktor.http.HttpHeaders
import io.mockk.every
import io.mockk.mockk
import io.mockk.mockkStatic
import io.mockk.unmockkAll
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test
import java.util.Locale

class AppLanguageTest {

    private val originalLocale = Locale.getDefault()

    @BeforeEach
    fun setUp() {
        mockkStatic(Log::class)
        every { Log.w(any(), any<String>()) } returns 0
    }

    @AfterEach
    fun tearDown() {
        Locale.setDefault(originalLocale)
        unmockkAll()
    }

    @Test
    fun `appLanguage is English only for English phones and Spanish otherwise`() {
        val expected = mapOf("es-MX" to "es", "en-US" to "en", "en-GB" to "en", "pt-BR" to "es")

        expected.forEach { (tag, language) ->
            Locale.setDefault(Locale.forLanguageTag(tag))
            assertEquals(language, appLanguage(), tag)
        }
    }

    @Test
    fun `every request tells the backend the current language`() = runTest {
        assertSendsCurrentLanguage(KtorClient(mockk<AuthManager>(relaxed = true)).httpClient)
    }

    @Test
    fun `refresh, logout and team invites tell the backend the current language`() = runTest {
        assertSendsCurrentLanguage(AuthManager(mockk(relaxed = true), mockk(relaxed = true)).refreshHttpClient)
    }

    private suspend fun assertSendsCurrentLanguage(client: HttpClient) {
        val sent = mutableListOf<List<String>?>()
        client.plugin(HttpSend).intercept { request ->
            sent += request.headers.getAll(HttpHeaders.AcceptLanguage)
            error("stop before the network")
        }

        Locale.setDefault(Locale.forLanguageTag("es-MX"))
        runCatching { client.get("https://api.test/any") }
        Locale.setDefault(Locale.forLanguageTag("en-US"))
        runCatching { client.get("https://api.test/any") }

        assertEquals(listOf(listOf("es"), listOf("en")), sent)
        client.close()
    }
}

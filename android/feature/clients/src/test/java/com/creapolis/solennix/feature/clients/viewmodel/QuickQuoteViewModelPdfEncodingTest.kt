package com.creapolis.solennix.feature.clients.viewmodel

import android.content.Context
import com.creapolis.solennix.core.data.repository.ClientRepository
import com.creapolis.solennix.core.data.repository.ProductRepository
import com.creapolis.solennix.core.model.Product
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.Endpoints
import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.plugins.contentnegotiation.ContentNegotiation
import io.ktor.client.request.post
import io.ktor.client.request.setBody
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.content.OutgoingContent
import io.ktor.http.contentType
import io.ktor.http.headersOf
import io.ktor.serialization.kotlinx.json.json
import io.mockk.coEvery
import io.mockk.every
import io.mockk.mockk
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.double
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNotNull
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.io.TempDir
import java.io.File

/**
 * Encodes the module-private quick-quote PDF payload through the same Ktor
 * ContentNegotiation + kotlinx-serialization path `ApiService.postBytes` uses.
 *
 * Mocking `ApiService.postBytes` with a canned ByteArray hides a missing
 * generated serializer; this test does not, so it fails if `feature/clients`
 * stops applying the kotlinx-serialization compiler plugin.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class QuickQuoteViewModelPdfEncodingTest {

    private val dispatcher = StandardTestDispatcher()
    private val pdfBytes = "%PDF-1.4 test".toByteArray()
    private var sentBody: String? = null

    // Same JSON configuration as core/network KtorClient.
    private val mockClient = HttpClient(MockEngine) {
        engine {
            addHandler { request ->
                sentBody = (request.body as OutgoingContent.ByteArrayContent).bytes().decodeToString()
                respond(
                    content = pdfBytes,
                    status = HttpStatusCode.OK,
                    headers = headersOf(HttpHeaders.ContentType, "application/pdf")
                )
            }
        }
        install(ContentNegotiation) {
            json(Json {
                ignoreUnknownKeys = true
                isLenient = true
                encodeDefaults = false
                coerceInputValues = true
            })
        }
    }

    @BeforeEach
    fun setUp() {
        Dispatchers.setMain(dispatcher)
    }

    @AfterEach
    fun tearDown() {
        Dispatchers.resetMain()
        mockClient.close()
    }

    @Test
    fun `generatePdf sends the payload as JSON and stores the returned PDF`(@TempDir cacheDir: File) = runTest(dispatcher) {
        val productRepository = mockk<ProductRepository>()
        every { productRepository.getProducts() } returns MutableStateFlow(
            listOf(Product(id = "p1", name = "Torta", category = "Postres", basePrice = 100.0, isActive = true))
        )
        coEvery { productRepository.syncProducts() } returns Unit
        val authManager = mockk<AuthManager>()
        every { authManager.currentUser } returns MutableStateFlow(null)
        val appContext = mockk<Context>(relaxed = true)
        every { appContext.getString(any(), *anyVararg()) } answers { "res:${firstArg<Int>()} ${(args[1] as Array<*>).joinToString()}" }
        val apiService = mockk<ApiService>(relaxed = true)

        // Same request ApiService.postBytes builds: setBody(body: Any) through ContentNegotiation.
        coEvery { apiService.postBytes(eq(Endpoints.QUICK_QUOTES_PDF), any()) } answers {
            val body = secondArg<Any>()
            // MockEngine runs on a real dispatcher; block so the virtual-time test sees the result.
            runBlocking {
                mockClient.post("https://api.test/${Endpoints.QUICK_QUOTES_PDF}") {
                    contentType(ContentType.Application.Json)
                    setBody(body)
                }.body<ByteArray>()
            }
        }

        val vm = QuickQuoteViewModel(
            productRepository = productRepository,
            clientRepository = mockk<ClientRepository>(),
            apiService = apiService,
            authManager = authManager,
            onboardingRepository = mockk(relaxed = true),
            productEventRepository = mockk(relaxed = true),
            appContext = appContext,
            savedStateHandle = androidx.lifecycle.SavedStateHandle()
        )
        val collector = backgroundScope.launch { vm.uiState.collect { } }
        advanceUntilIdle()

        val itemId = vm.uiState.value.selectedItems.first().id
        vm.updateItemProduct(itemId, vm.uiState.value.products.first())
        vm.updateItemQuantity(itemId, "2")
        vm.addExtra()
        val extraId = vm.uiState.value.extras.first().id
        vm.updateExtraDescription(extraId, "Flete")
        vm.updateExtraCost(extraId, "250")
        vm.updateExtraExcludeUtility(extraId, true)
        vm.updateNumPeople("40")
        vm.updateClientName("Ana")
        vm.updateClientPhone("5551234567")

        val context = mockk<Context>()
        every { context.cacheDir } returns cacheDir
        vm.generatePdf(context)
        advanceUntilIdle()

        val state = vm.uiState.value
        assertNull(state.errorMessage)
        assertFalse(state.isGeneratingPdf)
        assertNotNull(state.generatedPdfFile)
        assertEquals("%PDF-1.4 test", state.generatedPdfFile!!.readText())

        val json = Json.parseToJsonElement(sentBody!!).jsonObject
        assertEquals(40, json.getValue("num_people").jsonPrimitive.int)
        assertEquals("percent", json.getValue("discount_type").jsonPrimitive.content)
        assertEquals("Ana", json.getValue("client").jsonObject.getValue("name").jsonPrimitive.content)
        val product = json.getValue("products").jsonArray.single().jsonObject
        assertEquals("p1", product.getValue("product_id").jsonPrimitive.content)
        assertEquals(2.0, product.getValue("quantity").jsonPrimitive.double)
        assertEquals(100.0, product.getValue("unit_price").jsonPrimitive.double)
        val extra = json.getValue("extras").jsonArray.single().jsonObject
        assertEquals("Flete", extra.getValue("description").jsonPrimitive.content)
        assertEquals(true, extra.getValue("exclude_utility").jsonPrimitive.boolean)
        assertEquals(250.0, extra.getValue("price").jsonPrimitive.double)

        collector.cancel()
    }
}

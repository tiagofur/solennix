package com.creapolis.solennix.feature.dashboard.viewmodel

import android.content.Context
import android.util.Log
import com.creapolis.solennix.core.data.repository.ClientRepository
import com.creapolis.solennix.core.data.repository.EventRepository
import com.creapolis.solennix.core.data.repository.InventoryRepository
import com.creapolis.solennix.core.data.repository.PaymentRepository
import com.creapolis.solennix.core.data.repository.ProductRepository
import com.creapolis.solennix.core.model.Event
import com.creapolis.solennix.core.model.EventStatus
import com.creapolis.solennix.core.model.Payment
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.feature.dashboard.R
import io.mockk.coEvery
import io.mockk.coVerify
import io.mockk.every
import io.mockk.mockk
import io.mockk.mockkStatic
import io.mockk.unmockkStatic
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

/** One opening of the home payment form records one payment at most. */
@OptIn(ExperimentalCoroutinesApi::class)
class DashboardPaymentFormTest {

    private val appContext = mockk<Context>(relaxed = true)
    private val eventRepository = mockk<EventRepository>(relaxed = true)
    private val inventoryRepository = mockk<InventoryRepository>(relaxed = true)
    private val clientRepository = mockk<ClientRepository>(relaxed = true)
    private val paymentRepository = mockk<PaymentRepository>(relaxed = true)
    private val productRepository = mockk<ProductRepository>(relaxed = true)
    private val authManager = mockk<AuthManager>(relaxed = true)

    private val overdue = pendingEvent("overdue")

    @BeforeEach
    fun setUp() {
        Dispatchers.setMain(StandardTestDispatcher())
        mockkStatic(Log::class)
        every { Log.e(any(), any(), any()) } returns 0
        every { Log.w(any(), any<String>(), any()) } returns 0
        every { appContext.getString(any(), *anyVararg()) } answers { "string ${firstArg<Int>()}" }
        every { eventRepository.getUpcomingEvents(any()) } returns flowOf(emptyList())
        every { eventRepository.getEvents() } returns flowOf(emptyList())
        every { inventoryRepository.getLowStockItems() } returns flowOf(emptyList())
        every { clientRepository.getClients() } returns flowOf(emptyList())
        every { paymentRepository.getPayments() } returns flowOf(emptyList())
        every { productRepository.getProducts() } returns flowOf(emptyList())
        every { authManager.currentUser } returns MutableStateFlow(null)
        coEvery { eventRepository.getEvent("overdue") } returns overdue.event
        coEvery { paymentRepository.createPayment(any()) } answers { firstArg() }
    }

    @AfterEach
    fun tearDown() {
        unmockkStatic(Log::class)
        Dispatchers.resetMain()
    }

    @Test
    fun `a second tap while the payment is being sent does not record another`() = runTest {
        val answer = CompletableDeferred<Payment>()
        coEvery { paymentRepository.createPayment(any()) } coAnswers { answer.await() }
        val viewModel = openForm()

        viewModel.pay()
        viewModel.pay()
        advanceUntilIdle()
        viewModel.pay()
        viewModel.pay(amount = 0.0)
        viewModel.pay()
        advanceUntilIdle()

        coVerify(exactly = 1) { paymentRepository.createPayment(any()) }
        assertTrue(viewModel.paymentForm.isSaving)
    }

    @Test
    fun `a tap while the event is being completed does not record another payment`() = runTest {
        val completed = CompletableDeferred<Event>()
        coEvery { eventRepository.updateEvent(any()) } coAnswers { completed.await() }
        val viewModel = openForm()

        viewModel.pay()
        advanceUntilIdle()
        assertNull(viewModel._paymentModalEvent.value)
        viewModel.pay()
        advanceUntilIdle()
        completed.complete(overdue.event)
        advanceUntilIdle()

        coVerify(exactly = 1) { paymentRepository.createPayment(any()) }
        coVerify(exactly = 1) { eventRepository.updateEvent(any()) }
    }

    @Test
    fun `a form opened while the previous event is being completed stays open`() = runTest {
        val completed = CompletableDeferred<Event>()
        coEvery { eventRepository.updateEvent(any()) } coAnswers { completed.await() }
        val viewModel = openForm()
        viewModel.pay()
        advanceUntilIdle()

        val other = pendingEvent("other")
        viewModel.openPaymentModal(other)
        completed.complete(overdue.event)
        advanceUntilIdle()

        assertEquals(other, viewModel._paymentModalEvent.value)
    }

    @Test
    fun `the form cannot be closed or replaced while the payment is being sent`() = runTest {
        val answer = CompletableDeferred<Payment>()
        coEvery { paymentRepository.createPayment(any()) } coAnswers { answer.await() }
        val viewModel = openForm()
        viewModel.pay()
        advanceUntilIdle()

        viewModel.dismissPaymentModal()
        viewModel.openPaymentModal(pendingEvent("other"))

        assertEquals(overdue, viewModel._paymentModalEvent.value)
    }

    @Test
    fun `a failed payment leaves the form open with the error and can be sent again`() = runTest {
        val sent = mutableListOf<Payment>()
        coEvery { paymentRepository.createPayment(capture(sent)) } throws java.io.IOException("lost")
        val viewModel = openForm()
        viewModel.pay()
        advanceUntilIdle()

        assertEquals(overdue, viewModel._paymentModalEvent.value)
        assertEquals("string ${R.string.dashboard_error_payment_failed}", viewModel.paymentForm.error)
        assertFalse(viewModel.paymentForm.isSaving)

        coEvery { paymentRepository.createPayment(capture(sent)) } answers { firstArg() }
        viewModel.pay()
        advanceUntilIdle()

        assertEquals(2, sent.size)
        assertEquals(sent[0].id, sent[1].id)
        assertNull(viewModel._paymentModalEvent.value)
    }

    @Test
    fun `a payment is not offered again when completing the event fails`() = runTest {
        coEvery { eventRepository.updateEvent(any()) } throws java.io.IOException("lost")
        val viewModel = openForm()

        viewModel.pay()
        advanceUntilIdle()

        assertNull(viewModel._paymentModalEvent.value)
        assertEquals(
            "string ${R.string.dashboard_message_payment_complete_manual}", viewModel._transientMessage.value
        )
    }

    private fun openForm() = DashboardViewModel(
        appContext, eventRepository, inventoryRepository, clientRepository, paymentRepository, productRepository,
        mockk(relaxed = true), authManager, mockk(relaxed = true), mockk(relaxed = true)
    ).apply { openPaymentModal(overdue) }

    private fun DashboardViewModel.pay(amount: Double = 600.0) = registerPayment(
        overdue, amount, method = "cash", notes = null, date = "2027-01-01", autoComplete = true
    )

    private fun pendingEvent(id: String) = PendingEvent(
        event = Event(
            id = id, userId = "user-1", clientId = "client-1", eventDate = "2026-12-30", serviceType = "Boda",
            numPeople = 100, status = EventStatus.CONFIRMED, totalAmount = 1000.0, taxRate = 0.16
        ),
        reason = PendingEventReason.OVERDUE_EVENT,
        reasonLabel = "Evento vencido",
        pendingAmount = 600.0
    )
}

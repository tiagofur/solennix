package com.creapolis.solennix.feature.events.viewmodel

import android.content.Context
import androidx.lifecycle.SavedStateHandle
import com.creapolis.solennix.core.data.repository.ClientRepository
import com.creapolis.solennix.core.data.repository.EventRepository
import com.creapolis.solennix.core.data.repository.StaffRepository
import com.creapolis.solennix.core.model.Client
import com.creapolis.solennix.core.model.Event
import com.creapolis.solennix.core.model.EventProduct
import com.creapolis.solennix.core.model.EventStatus
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.feature.events.R
import io.mockk.coEvery
import io.mockk.coVerify
import io.mockk.every
import io.mockk.mockk
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test

/** Totals sent when saving an event that already exists. */
@OptIn(ExperimentalCoroutinesApi::class)
class EventFormViewModelSaveTotalsTest {

    private val appContext = mockk<Context>(relaxed = true)
    private val eventRepository = mockk<EventRepository>(relaxed = true)
    private val clientRepository = mockk<ClientRepository>(relaxed = true)
    private val staffRepository = mockk<StaffRepository>(relaxed = true)
    private val authManager = mockk<AuthManager>(relaxed = true)

    private val storedEvent = Event(
        id = "event-1", clientId = "client-1", eventDate = "2027-03-10", serviceType = "Boda",
        numPeople = 100, status = EventStatus.QUOTED, requiresInvoice = true, taxRate = 16.0,
        taxAmount = 800.0, totalAmount = 5800.0
    )

    @BeforeEach
    fun setUp() {
        Dispatchers.setMain(StandardTestDispatcher())
        every { appContext.getString(any(), *anyVararg()) } answers { "res:${firstArg<Int>()}" }
        every { authManager.currentUser } returns MutableStateFlow(null)
        coEvery { eventRepository.getEvent("event-1") } returns storedEvent
        coEvery { clientRepository.getClient("client-1") } returns
            Client(id = "client-1", userId = "user-1", name = "Ana", phone = "5550000000", createdAt = "", updatedAt = "")
        givenLines(emptyList())
    }

    @AfterEach
    fun tearDown() {
        Dispatchers.resetMain()
    }

    @Test
    fun `an event without lines keeps its stored totals`() = runTest {
        val vm = loadedForm()

        assertEquals(5800.0, vm.total)
        saveAndVerify(vm) { it.totalAmount == 5800.0 && it.taxAmount == 800.0 }
    }

    @Test
    fun `adding a line replaces the stored totals with computed ones`() = runTest {
        val vm = loadedForm()
        vm.addExtra("Flete", cost = 0.0, price = 1000.0, excludeUtility = false)

        saveAndVerify(vm) { it.totalAmount == 1160.0 && it.taxAmount == 160.0 }
    }

    @Test
    fun `removing every line sets the total to zero`() = runTest {
        givenLines(listOf(product()))
        val vm = loadedForm()
        vm.removeProduct("p1")

        saveAndVerify(vm) { it.totalAmount == 0.0 && it.taxAmount == 0.0 }
    }

    @Test
    fun `a priced extra without description is rejected before sending anything`() = runTest {
        val vm = loadedForm()
        vm.addBlankExtra()
        vm.updateExtraFields(vm.eventExtras.single().id, price = 300.0)

        vm.saveEvent()
        advanceUntilIdle()

        assertEquals("res:${R.string.events_form_validation_extra_description}", vm.saveError)
        coVerify(exactly = 0) { eventRepository.updateEventWithItems(any(), any(), any(), any(), any(), any()) }
    }

    @Test
    fun `lines that failed to load are not sent and keep the stored total`() = runTest {
        coEvery { eventRepository.syncEventItems("event-1") } throws IllegalStateException("500")
        val vm = loadedForm()
        vm.notes = "Entrada por el jardín"

        vm.saveEvent()
        advanceUntilIdle()

        assertEquals(null, vm.saveError)
        coVerify(exactly = 1) {
            eventRepository.updateEventWithItems(match { it.totalAmount == 5800.0 }, null, null, any(), any(), any())
        }
    }

    @Test
    fun `changing any list when the lines failed to load is rejected`() = runTest {
        coEvery { eventRepository.syncEventItems("event-1") } throws IllegalStateException("500")
        val vm = loadedForm()
        vm.addExtra("Flete", cost = 0.0, price = 1000.0, excludeUtility = false)

        assertSaveRejectedAsNotLoaded(vm)
    }

    @Test
    fun `staff that failed to load is left out of the save`() = runTest {
        coEvery { staffRepository.syncEventStaff("event-1") } throws IllegalStateException("500")
        val vm = loadedForm()

        vm.saveEvent()
        advanceUntilIdle()

        coVerify(exactly = 1) {
            eventRepository.updateEventWithItems(any(), isNull(inverse = true), isNull(inverse = true), any(), any(), null)
        }
    }

    @Test
    fun `adding staff when the stored staff failed to load is rejected`() = runTest {
        coEvery { staffRepository.syncEventStaff("event-1") } throws IllegalStateException("500")
        val vm = loadedForm()
        vm.selectedStaff.add(
            SelectedStaffAssignment(
                staffId = "7b0f3c1e-3f43-4c1b-9a55-0d4a3c1b2a10", feeAmount = null, roleOverride = "",
                notes = "", staffName = "Luis", staffRoleLabel = null
            )
        )

        assertSaveRejectedAsNotLoaded(vm)
    }

    private fun TestScope.assertSaveRejectedAsNotLoaded(vm: EventFormViewModel) {
        vm.saveEvent()
        advanceUntilIdle()

        assertEquals("res:${R.string.events_form_error_not_fully_loaded}", vm.saveError)
        coVerify(exactly = 0) { eventRepository.updateEventWithItems(any(), any(), any(), any(), any(), any()) }
    }

    private fun givenLines(products: List<EventProduct>) {
        every { eventRepository.getEventProducts("event-1") } returns flowOf(products)
        every { eventRepository.getEventExtras("event-1") } returns flowOf(emptyList())
    }

    private fun TestScope.loadedForm(): EventFormViewModel {
        val vm = EventFormViewModel(
            appContext, eventRepository, clientRepository, mockk(relaxed = true), mockk(relaxed = true),
            staffRepository, mockk(relaxed = true), mockk(relaxed = true), mockk(relaxed = true),
            authManager, mockk(relaxed = true), SavedStateHandle(mapOf("eventId" to "event-1"))
        )
        advanceUntilIdle()
        return vm
    }

    private fun TestScope.saveAndVerify(vm: EventFormViewModel, matches: (Event) -> Boolean) {
        vm.saveEvent()
        advanceUntilIdle()

        assertEquals(null, vm.saveError)
        coVerify(exactly = 1) {
            eventRepository.updateEventWithItems(match { matches(it) }, any(), any(), any(), any(), any())
        }
    }

    private fun product() = EventProduct(
        id = "line-1", eventId = "event-1", productId = "p1", quantity = 1.0,
        unitPrice = 5000.0, discount = 0.0, totalPrice = 5000.0, createdAt = ""
    )
}

package com.creapolis.solennix.feature.events.viewmodel

import com.creapolis.solennix.core.data.repository.StaffRepository
import android.content.Context
import androidx.compose.material3.SnackbarHostState
import androidx.lifecycle.viewModelScope
import com.creapolis.solennix.core.data.delete.PendingDeletes
import com.creapolis.solennix.core.data.plan.LimitCheckResult
import com.creapolis.solennix.core.data.plan.PlanLimitsManager
import com.creapolis.solennix.core.data.repository.ClientRepository
import com.creapolis.solennix.core.data.repository.EventRepository
import com.creapolis.solennix.core.model.Event
import com.creapolis.solennix.core.model.EventStatus
import com.creapolis.solennix.core.model.Plan
import com.creapolis.solennix.core.model.User
import com.creapolis.solennix.core.network.ApiService
import com.creapolis.solennix.core.network.AuthManager
import com.creapolis.solennix.core.network.log.SolennixLogger
import com.creapolis.solennix.core.designsystem.R as DesignSystemR
import io.mockk.coEvery
import io.mockk.coVerify
import io.mockk.every
import io.mockk.mockk
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNotNull
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test
import java.time.LocalDate

/**
 * Covers the plan-limit gating surface added in #830: the list VM exposes
 * `limitCheckResult` / `nearLimitMessage` / `limitReachedMessage` so the
 * EventsScreen can show a proactive UpgradeBanner before the hard block
 * fires in the FAB/quick-action.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class EventListViewModelTest {

    private val appContext = mockk<Context>(relaxed = true)
    private val eventRepository = mockk<EventRepository>(relaxed = true)
    private val clientRepository = mockk<ClientRepository>(relaxed = true)
    private val apiService = mockk<ApiService>(relaxed = true)
    private val logger = mockk<SolennixLogger>(relaxed = true)
    private val planLimitsManager = mockk<PlanLimitsManager>(relaxed = true)
    private val authManager = mockk<AuthManager>(relaxed = true)
    private val widgetSyncTrigger = mockk<com.creapolis.solennix.core.data.widget.WidgetSyncTrigger>(relaxed = true)

    private val dispatcher = StandardTestDispatcher()

    @BeforeEach
    fun setUp() {
        Dispatchers.setMain(dispatcher)
        every { appContext.getString(any()) } returns ""
        every { appContext.getString(any(), *anyVararg()) } answers {
            val resId = firstArg<Int>()
            val args = secondArg<Array<out Any>>()
            when (resId) {
                DesignSystemR.string.plan_limit_events_near ->
                    "Te quedan ${args[0]} eventos disponibles este mes."
                DesignSystemR.string.plan_limit_events_reached ->
                    "Has alcanzado el límite de ${args[0]} eventos este mes."
                else -> ""
            }
        }
        every { eventRepository.getEvents() } returns flowOf(emptyList())
        every { clientRepository.getClients() } returns flowOf(emptyList())
        every { authManager.currentUser } returns MutableStateFlow(
            User(id = "user-1", email = "a@b.com", name = "Juan", plan = Plan.BASIC)
        )
        coEvery { eventRepository.syncEvents() } returns Unit
        coEvery { clientRepository.syncClients() } returns Unit
        // loadUnavailableDatesForCurrentMonth is called from refresh(); stub the API call.
        coEvery {
            apiService.get<List<com.creapolis.solennix.core.model.UnavailableDate>>(
                any(), any(), any()
            )
        } returns emptyList()
    }

    @AfterEach
    fun tearDown() {
        Dispatchers.resetMain()
    }

    @Test
    fun `nearLimitMessage is populated when plan limit is NearLimit`() = runTest {
        coEvery { planLimitsManager.canCreateEvent(Plan.BASIC) } returns LimitCheckResult.NearLimit(
            feature = "events", current = 3, limit = 4, remaining = 1
        )

        val vm = EventListViewModel(
            appContext, eventRepository, clientRepository, apiService, mockk(relaxed = true), logger,
            widgetSyncTrigger, planLimitsManager, authManager, PendingDeletes()
        )
        advanceUntilIdle()

        assertTrue(vm.limitCheckResult is LimitCheckResult.NearLimit)
        assertNotNull(vm.nearLimitMessage)
        assertEquals(1, (vm.limitCheckResult as LimitCheckResult.NearLimit).remaining)
    }

    @Test
    fun `limitReachedMessage is populated and isLimitReached is true at cap`() = runTest {
        coEvery { planLimitsManager.canCreateEvent(Plan.BASIC) } returns LimitCheckResult.LimitReached(
            feature = "events", current = 4, limit = 4,
            message = "Has alcanzado el límite de 4 eventos este mes."
        )

        val vm = EventListViewModel(
            appContext, eventRepository, clientRepository, apiService, mockk(relaxed = true), logger,
            widgetSyncTrigger, planLimitsManager, authManager, PendingDeletes()
        )
        advanceUntilIdle()

        assertTrue(vm.isLimitReached)
        assertNotNull(vm.limitReachedMessage)
    }

    @Test
    fun `blocking dates goes through the repository that does not repeat them`() = runTest {
        val staffRepository = mockk<StaffRepository>(relaxed = true)
        val vm = EventListViewModel(
            appContext, eventRepository, clientRepository, apiService, staffRepository, logger,
            widgetSyncTrigger, planLimitsManager, authManager, PendingDeletes()
        )
        val day = LocalDate.of(2027, 3, 10)

        vm.toggleDateBlock(day, null)
        vm.blockDateRange(day, day.plusDays(1), "Viaje")
        advanceUntilIdle()

        coVerify(exactly = 1) { staffRepository.createMyUnavailableDate("2027-03-10", "2027-03-10", null, null, null) }
        coVerify(exactly = 1) { staffRepository.createMyUnavailableDate("2027-03-10", "2027-03-11", null, null, "Viaje") }
    }

    @Test
    fun `no banner when plan limit is Allowed`() = runTest {
        coEvery { planLimitsManager.canCreateEvent(Plan.BASIC) } returns LimitCheckResult.Allowed

        val vm = EventListViewModel(
            appContext, eventRepository, clientRepository, apiService, mockk(relaxed = true), logger,
            widgetSyncTrigger, planLimitsManager, authManager, PendingDeletes()
        )
        advanceUntilIdle()

        assertNull(vm.nearLimitMessage)
        assertNull(vm.limitReachedMessage)
        assertEquals(false, vm.isLimitReached)
    }

    @Test
    fun `refresh re-evaluates the plan limit after sync`() = runTest {
        // First emission: near limit
        coEvery { planLimitsManager.canCreateEvent(Plan.BASIC) } returns LimitCheckResult.NearLimit(
            feature = "events", current = 3, limit = 4, remaining = 1
        )

        val vm = EventListViewModel(
            appContext, eventRepository, clientRepository, apiService, mockk(relaxed = true), logger,
            widgetSyncTrigger, planLimitsManager, authManager, PendingDeletes()
        )
        advanceUntilIdle()
        assertTrue(vm.limitCheckResult is LimitCheckResult.NearLimit)

        // After a refresh (event deleted), the limit lifts
        coEvery { planLimitsManager.canCreateEvent(Plan.BASIC) } returns LimitCheckResult.Allowed
        vm.refresh()
        advanceUntilIdle()

        assertNull(vm.nearLimitMessage)
        assertEquals(false, vm.isLimitReached)
    }

    private fun event(id: String, date: String = "2026-12-30", startTime: String? = null) = Event(
        id = id, userId = "user-1", clientId = "client-1", eventDate = date, startTime = startTime,
        serviceType = "Boda", numPeople = 10, status = EventStatus.CONFIRMED
    )

    @Test
    fun `upcomingFirst lists today and future soonest first, then past most recent first`() {
        val sorted = listOf(
            event("last-month", "2026-11-22"),
            event("next-year", "2027-01-05"),
            event("yesterday", "2026-12-21T00:00:00Z"),
            event("tomorrow", "2026-12-23"),
            event("today", "2026-12-22"),
        ).sortedWith(upcomingFirst(LocalDate.of(2026, 12, 22)))

        assertEquals(listOf("today", "tomorrow", "next-year", "yesterday", "last-month"), sorted.map { it.id })
    }

    @Test
    fun `upcomingFirst orders a day by start time with untimed events last`() {
        val sorted = listOf(
            event("past-untimed", "2026-12-01"),
            event("past-noon", "2026-12-01", "12:00:00"),
            event("untimed", "2026-12-22"),
            event("evening", "2026-12-22", "19:00:00"),
            event("morning", "2026-12-22", "09:00:00"),
        ).sortedWith(upcomingFirst(LocalDate.of(2026, 12, 22)))

        assertEquals(listOf("morning", "evening", "untimed", "past-noon", "past-untimed"), sorted.map { it.id })
    }

    @Test
    fun `upcoming first is the default and has no direction to toggle`() = runTest {
        val today = LocalDate.now()
        every { eventRepository.getEvents() } returns flowOf(
            listOf(
                event("yesterday", today.minusDays(1).toString()),
                event("next-week", today.plusDays(7).toString()),
                event("today", today.toString()),
            )
        )
        val vm = EventListViewModel(
            appContext, eventRepository, clientRepository, apiService, mockk(relaxed = true), logger,
            widgetSyncTrigger, planLimitsManager, authManager, PendingDeletes()
        )
        backgroundScope.launch { vm.uiState.collect {} }
        advanceUntilIdle()

        val upcoming = listOf("today", "next-week", "yesterday")
        assertEquals(EventSortField.UPCOMING, vm.uiState.value.sortField)
        assertEquals(upcoming, vm.uiState.value.sortedEvents.map { it.id })

        vm.applySort(EventSortField.UPCOMING)
        advanceUntilIdle()
        assertEquals(upcoming, vm.uiState.value.sortedEvents.map { it.id })

        vm.applySort(EventSortField.EVENT_DATE)
        advanceUntilIdle()
        assertEquals(listOf("next-week", "today", "yesterday"), vm.uiState.value.sortedEvents.map { it.id })

        vm.applySort(EventSortField.UPCOMING)
        advanceUntilIdle()
        assertEquals(upcoming, vm.uiState.value.sortedEvents.map { it.id })
    }

    @Test
    fun `a deleted event is hidden and deleted even after leaving the screen`() = runTest {
        val events = listOf(event("e1"), event("e2"), event("e3"))
        every { eventRepository.getEvents() } returns flowOf(events)
        val pendingDeletes = PendingDeletes(this)
        val snackbar = mockk<SnackbarHostState>()
        coEvery { snackbar.showSnackbar(any(), any(), any(), any()) } coAnswers { awaitCancellation() }
        val vm = EventListViewModel(
            appContext, eventRepository, clientRepository, apiService, mockk(relaxed = true), logger,
            widgetSyncTrigger, planLimitsManager, authManager, pendingDeletes
        )
        val collector = backgroundScope.launch { vm.uiState.collect { } }
        runCurrent()

        vm.deleteEvent(events[0], snackbar)
        vm.deleteEvent(events[1], snackbar)
        runCurrent()
        assertEquals(listOf("e3"), vm.uiState.value.events.map { it.id })

        collector.cancel()
        vm.viewModelScope.cancel()
        advanceUntilIdle()

        coVerify(exactly = 1) { eventRepository.deleteEvent("e1") }
        coVerify(exactly = 1) { eventRepository.deleteEvent("e2") }
    }
}

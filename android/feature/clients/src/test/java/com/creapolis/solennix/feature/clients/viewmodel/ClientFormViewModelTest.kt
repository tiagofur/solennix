package com.creapolis.solennix.feature.clients.viewmodel

import androidx.lifecycle.SavedStateHandle
import com.creapolis.solennix.core.data.repository.ClientRepository
import com.creapolis.solennix.core.model.Client
import io.mockk.coEvery
import io.mockk.every
import io.mockk.mockk
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test
import java.io.IOException

@OptIn(ExperimentalCoroutinesApi::class)
class ClientFormViewModelTest {

    @BeforeEach
    fun setUp() = Dispatchers.setMain(StandardTestDispatcher())

    @AfterEach
    fun tearDown() = Dispatchers.resetMain()

    @Test
    fun `saving again after a failure is the same record`() = runTest {
        val repository = mockk<ClientRepository>()
        val sent = mutableListOf<Client>()
        coEvery { repository.createClient(capture(sent)) } throws IOException("lost")
        val vm = ClientFormViewModel(
            repository, mockk(relaxed = true), mockk(relaxed = true),
            mockk { every { currentUser } returns MutableStateFlow(null) },
            mockk(relaxed = true), SavedStateHandle()
        )
        vm.name = "Ana"
        vm.phone = "5512345678"

        repeat(2) { vm.saveClient(); advanceUntilIdle() }

        assertEquals(2, sent.size)
        assertEquals(1, sent.map { it.id }.toSet().size)
        assertTrue(sent.first().id.isNotBlank())
    }
}

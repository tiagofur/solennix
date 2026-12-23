package com.creapolis.solennix.core.designsystem.component

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

class OverpaymentTest {
    @Test
    fun `returns how much the payment exceeds the balance`() {
        assertEquals(250.5, overpaymentExcess(1250.5, 1000.0))
        assertEquals(0.01, overpaymentExcess(1000.01, 1000.0))
    }

    @Test
    fun `settling the exact balance is not an overpayment`() {
        assertEquals(0.0, overpaymentExcess(1000.0, 1000.0))
        // Float residue below the cent on either side.
        assertEquals(0.0, overpaymentExcess(300.10, 1000.1 - 700))
        assertEquals(0.0, overpaymentExcess(300.104, 300.10))
        assertEquals(0.0, overpaymentExcess(200.0, 1000.0))
    }

    @Test
    fun `an overpaid event has no balance left`() {
        assertEquals(10.0, overpaymentExcess(10.0, -50.0))
    }
}

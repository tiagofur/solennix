package com.creapolis.solennix.feature.dashboard.ui

import android.os.ParcelFileDescriptor
import androidx.activity.ComponentActivity
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeDown
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import com.creapolis.solennix.core.designsystem.R
import com.creapolis.solennix.core.designsystem.component.PaymentModal
import com.creapolis.solennix.core.designsystem.theme.SolennixTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class PaymentModalTest {
    @get:Rule
    val composeRule = createAndroidComposeRule<ComponentActivity>()

    private var isSaving by mutableStateOf(false)
    private var error by mutableStateOf<String?>(null)
    private var payments = 0
    private var dismissals = 0

    @Test
    fun formStaysOpenWhileSendingAndKeepsItsDataAfterAFailure() {
        composeRule.setContent {
            SolennixTheme {
                PaymentModal(
                    remaining = 600.0,
                    formatAmount = { it.toString() },
                    title = "Pago",
                    confirmLabel = "Guardar",
                    isSaving = isSaving,
                    errorMessage = error,
                    onDismiss = { dismissals++ },
                    onConfirm = { _, _, _, _ ->
                        payments++
                        isSaving = true
                    }
                )
            }
        }
        val card = composeRule.activity.getString(R.string.payment_method_card)
        composeRule.onNodeWithText(card).performScrollTo().performClick()
        composeRule.onNodeWithText("Guardar").performScrollTo().performClick()
        composeRule.waitForIdle()

        pressBack()
        swipeDown()
        assertEquals(1, payments)
        assertEquals(0, dismissals)
        composeRule.onNodeWithText("Pago").assertIsDisplayed()

        composeRule.runOnIdle {
            isSaving = false
            error = "No se pudo"
        }
        composeRule.onNodeWithText("No se pudo").performScrollTo().assertIsDisplayed()
        composeRule.onNodeWithText(card).assertIsSelected()

        pressBack()
        composeRule.waitUntil(5_000) { dismissals == 1 }
    }

    private fun swipeDown() {
        composeRule.onNodeWithText("Pago").performScrollTo().performTouchInput { swipeDown(endY = bottom + 2000f) }
        composeRule.waitForIdle()
    }

    /** A system key press: Espresso only looks for the window of the activity, and the form has its own. */
    private fun pressBack() {
        val output = InstrumentationRegistry.getInstrumentation().uiAutomation
            .executeShellCommand("input keyevent KEYCODE_BACK")
        // Reading to the end waits for the command.
        ParcelFileDescriptor.AutoCloseInputStream(output).use { it.readBytes() }
        composeRule.waitForIdle()
    }
}

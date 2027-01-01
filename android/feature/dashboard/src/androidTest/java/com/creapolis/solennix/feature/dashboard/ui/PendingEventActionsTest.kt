package com.creapolis.solennix.feature.dashboard.ui

import androidx.activity.ComponentActivity
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.width
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.height
import androidx.compose.ui.unit.width
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.creapolis.solennix.core.designsystem.theme.SolennixTheme
import com.creapolis.solennix.feature.dashboard.R
import com.creapolis.solennix.feature.dashboard.viewmodel.PendingEventReason
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class PendingEventActionsTest {

    @get:Rule
    val composeRule = createAndroidComposeRule<ComponentActivity>()

    @Test
    fun overdueEventWithBalance_keepsEveryButtonReadableOnANarrowCard() {
        composeRule.setContent {
            SolennixTheme {
                Box(Modifier.width(280.dp)) {
                    PendingEventActions(
                        reason = PendingEventReason.OVERDUE_EVENT,
                        hasPending = true,
                        isUpdating = false,
                        onComplete = {},
                        onCancel = {},
                        onRegisterPayment = {},
                        onViewDetail = {}
                    )
                }
            }
        }

        listOf(
            R.string.dashboard_attention_pay_and_complete,
            R.string.dashboard_action_cancel,
            R.string.dashboard_attention_complete_only
        ).forEach { id ->
            val label = composeRule.activity.getString(id)
            val bounds = composeRule.onNodeWithText(label).getUnclippedBoundsInRoot()
            assertTrue("$label is squeezed: $bounds", bounds.width > bounds.height)
            assertTrue("$label leaves the card: $bounds", bounds.right <= 280.dp)
        }
    }
}

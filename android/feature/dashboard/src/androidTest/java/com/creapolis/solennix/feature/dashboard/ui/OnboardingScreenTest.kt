package com.creapolis.solennix.feature.dashboard.ui

import androidx.activity.ComponentActivity
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.requiredSize
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.creapolis.solennix.core.designsystem.theme.LocalIsWideScreen
import com.creapolis.solennix.core.designsystem.theme.SolennixTheme
import com.creapolis.solennix.feature.dashboard.R
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class OnboardingScreenTest {

    @get:Rule
    val composeRule = createAndroidComposeRule<ComponentActivity>()

    private var createAccount: Boolean? = null

    private fun show(fontScale: Float = 1f, wide: Boolean = false) {
        composeRule.setContent {
            CompositionLocalProvider(
                LocalDensity provides Density(LocalDensity.current.density, fontScale),
                LocalIsWideScreen provides wide
            ) {
                SolennixTheme {
                    Box(Modifier.requiredSize(width = 360.dp, height = 640.dp)) {
                        OnboardingScreen(onComplete = { createAccount = it })
                    }
                }
            }
        }
    }

    private fun button(id: Int) = composeRule.onNodeWithText(composeRule.activity.getString(id))

    private fun openLastPage() {
        button(R.string.onboarding_button_next).performClick()
        composeRule.waitForIdle()
    }

    @Test
    fun createAccount_onSmallScreen_asksForSignUp() {
        show()
        openLastPage()
        button(R.string.onboarding_button_sign_in).assertIsDisplayed()
        button(R.string.onboarding_button_create_account).assertIsDisplayed().performClick()
        assertEquals(true, createAccount)
    }

    @Test
    fun signIn_withDoubleTextSize_staysReachable() {
        show(fontScale = 2f)
        openLastPage()
        button(R.string.onboarding_button_create_account).assertIsDisplayed()
        button(R.string.onboarding_button_sign_in).assertIsDisplayed().assertHeightIsAtLeast(48.dp).performClick()
        assertEquals(false, createAccount)
    }

    @Test
    fun skip_onWideLayout_isNotCoveredByThePage() {
        show(wide = true)
        button(R.string.onboarding_button_skip).assertIsDisplayed().performClick()
        assertEquals(false, createAccount)
    }
}

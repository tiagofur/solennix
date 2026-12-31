package com.creapolis.solennix.feature.events.ui

import java.util.concurrent.TimeUnit
import org.junit.jupiter.api.Assertions.assertFalse
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test

class StoreReviewHelperTest {
    private val now = TimeUnit.DAYS.toMillis(20_000)
    private fun daysAgo(days: Long) = now - TimeUnit.DAYS.toMillis(days)

    @Test
    fun `asks at the third event and not before`() {
        assertFalse(StoreReviewHelper.shouldRequestReview(1, 0, now))
        assertFalse(StoreReviewHelper.shouldRequestReview(2, 0, now))
        assertTrue(StoreReviewHelper.shouldRequestReview(3, 0, now))
        assertFalse(StoreReviewHelper.shouldRequestReview(4, 0, now))
    }

    @Test
    fun `asks again every ten events only after thirty days`() {
        assertTrue(StoreReviewHelper.shouldRequestReview(10, daysAgo(31), now))
        assertFalse(StoreReviewHelper.shouldRequestReview(10, daysAgo(30), now))
        assertFalse(StoreReviewHelper.shouldRequestReview(11, daysAgo(90), now))
    }
}

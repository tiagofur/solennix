package com.creapolis.solennix.feature.events.ui

import android.app.Activity
import android.content.Context
import com.google.android.play.core.review.ReviewManagerFactory
import java.util.concurrent.TimeUnit

/**
 * Asks for a Google Play review after the organizer has got real use out of the app.
 * Same rule as iOS `StoreReviewHelper`: at 3 events created, then every 10 with more
 * than 30 days between requests. Google Play decides whether the card is shown.
 */
internal object StoreReviewHelper {
    private const val PREFS = "solennix_store_review"
    private const val KEY_EVENTS_CREATED = "events_created_count"
    private const val KEY_LAST_REQUEST = "last_review_request"

    fun recordEventCreated(activity: Activity) {
        val prefs = activity.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        val count = prefs.getInt(KEY_EVENTS_CREATED, 0) + 1
        prefs.edit().putInt(KEY_EVENTS_CREATED, count).apply()

        val now = System.currentTimeMillis()
        if (!shouldRequestReview(count, prefs.getLong(KEY_LAST_REQUEST, 0L), now)) return

        val manager = ReviewManagerFactory.create(activity)
        manager.requestReviewFlow().addOnSuccessListener { info ->
            if (activity.isFinishing || activity.isDestroyed) return@addOnSuccessListener
            manager.launchReviewFlow(activity, info)
            prefs.edit().putLong(KEY_LAST_REQUEST, now).apply()
        }
    }

    fun shouldRequestReview(eventsCreated: Int, lastRequestMillis: Long, nowMillis: Long): Boolean = when {
        eventsCreated == 3 -> true
        eventsCreated > 3 && eventsCreated % 10 == 0 ->
            TimeUnit.MILLISECONDS.toDays(nowMillis - lastRequestMillis) > 30
        else -> false
    }
}

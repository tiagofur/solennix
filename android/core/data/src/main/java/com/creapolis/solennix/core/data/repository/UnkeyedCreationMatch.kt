package com.creapolis.solennix.core.data.repository

import com.creapolis.solennix.core.model.Event
import kotlin.math.abs

private const val DATE_LENGTH = 10 // yyyy-MM-dd
private const val TIME_LENGTH = 5 // HH:mm
private const val CENT = 0.01

/**
 * Whether this event of the server may be the one sent as [tried]. Only for creations without a
 * current key: two different events can look the same.
 */
internal fun Event.looksLike(tried: Event): Boolean =
    clientId == tried.clientId &&
        eventDate.take(DATE_LENGTH) == tried.eventDate.take(DATE_LENGTH) &&
        startTime.orEmpty().take(TIME_LENGTH) == tried.startTime.orEmpty().take(TIME_LENGTH) &&
        endTime.orEmpty().take(TIME_LENGTH) == tried.endTime.orEmpty().take(TIME_LENGTH) &&
        serviceType == asStored(tried.serviceType) &&
        numPeople == tried.numPeople &&
        status == tried.status &&
        // The server rounds to cents.
        abs(totalAmount - tried.totalAmount) < CENT &&
        location.orEmpty() == asStored(tried.location) &&
        city.orEmpty() == tried.city.orEmpty() &&
        notes.orEmpty() == asStored(tried.notes)

/** The backend escapes and trims these texts before saving them (`sanitizeString` in validation.go). */
private fun asStored(text: String?): String = text.orEmpty()
    .replace("&", "&amp;")
    .replace("<", "&lt;")
    .replace(">", "&gt;")
    .replace("\"", "&#34;")
    .replace("'", "&#39;")
    .trim()

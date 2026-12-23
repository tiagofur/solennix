package com.creapolis.solennix.feature.requests.ui

import androidx.annotation.StringRes
import androidx.compose.runtime.Composable
import androidx.compose.ui.res.stringResource
import com.creapolis.solennix.feature.requests.R

/** Label resource for a key sent by the public request form, or null when [eventType] is free text. */
@StringRes
internal fun eventTypeLabelRes(eventType: String): Int? = when (eventType) {
    "wedding" -> R.string.requests_links_preset_wedding
    "xv_years" -> R.string.requests_links_preset_xv_years
    "corporate" -> R.string.requests_links_preset_corporate
    "birthday" -> R.string.requests_links_preset_birthday
    "graduation" -> R.string.requests_links_preset_graduation
    "other" -> R.string.requests_event_type_other
    else -> null
}

/** Translated label for [eventType]; free text is shown as is. */
@Composable
internal fun eventTypeLabel(eventType: String): String =
    eventTypeLabelRes(eventType)?.let { stringResource(it) } ?: eventType

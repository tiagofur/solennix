package com.creapolis.solennix.feature.requests.ui

import com.creapolis.solennix.feature.requests.R
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Test

class EventTypeLabelTest {

    @Test
    fun `every key sent by the public form has a label`() {
        val expected = mapOf(
            "wedding" to R.string.requests_links_preset_wedding,
            "birthday" to R.string.requests_links_preset_birthday,
            "xv_years" to R.string.requests_links_preset_xv_years,
            "corporate" to R.string.requests_links_preset_corporate,
            "graduation" to R.string.requests_links_preset_graduation,
            "other" to R.string.requests_event_type_other
        )

        assertEquals(expected, expected.keys.associateWith { eventTypeLabelRes(it) })
    }

    @Test
    fun `free text has no label resource`() {
        listOf("boda", "Boda en la playa", "Wedding", "").forEach {
            assertNull(eventTypeLabelRes(it), it)
        }
    }
}

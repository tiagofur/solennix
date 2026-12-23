package com.creapolis.solennix.core.data.repository

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test

class ExtraItemPayloadTest {

    /** Same setting as `KtorClient`: values equal to their default are left out of the JSON. */
    private val json = Json { encodeDefaults = false }

    @Test
    fun `the checklist flag is always sent, the server reads a missing one as off`() {
        listOf(true, false).forEach { include ->
            val payload = ExtraItemPayload("Transporte", 100.0, 200.0, excludeUtility = false, includeInChecklist = include)

            val body = json.encodeToJsonElement(ExtraItemPayload.serializer(), payload).jsonObject

            assertEquals(include, body["include_in_checklist"]?.jsonPrimitive?.boolean)
        }
    }
}

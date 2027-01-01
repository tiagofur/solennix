package com.creapolis.solennix.core.database

import android.util.Log
import androidx.sqlite.db.SupportSQLiteDatabase
import io.mockk.every
import io.mockk.justRun
import io.mockk.mockk
import io.mockk.mockkStatic
import io.mockk.unmockkAll
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Test
import java.io.File

/** Room refuses to open the database if a migration does not leave exactly the exported schema. */
class UnsentChangesMigrationTest {

    @AfterEach
    fun tearDown() = unmockkAll()

    @Test
    fun `the migration to 14 leaves the exported schema`() {
        mockkStatic(Log::class)
        every { Log.d(any(), any()) } returns 0
        val statements = mutableListOf<String>()
        val db = mockk<SupportSQLiteDatabase> { justRun { execSQL(capture(statements)) } }

        SolennixDatabase.MIGRATION_13_14.migrate(db)

        val before = tables(13)
        val after = tables(14)
        val createUnsent = after.getValue("unsent_changes").getValue("createSql").jsonPrimitive.content
            .replace("\${TABLE_NAME}", "unsent_changes")
        assertEquals(
            listOf(
                createUnsent,
                "ALTER TABLE events ADD COLUMN currency TEXT",
                "ALTER TABLE events ADD COLUMN sent_as TEXT"
            ),
            statements
        )
        assertEquals(columns(before, "events") + "currency TEXT null" + "sent_as TEXT null", columns(after, "events"))
        assertEquals(before - "events", after - "events" - "unsent_changes")
    }

    private fun tables(version: Int): Map<String, JsonObject> =
        Json.parseToJsonElement(File("schemas/${SolennixDatabase::class.qualifiedName}/$version.json").readText())
            .jsonObject.getValue("database").jsonObject.getValue("entities").jsonArray
            .associate { it.jsonObject.getValue("tableName").jsonPrimitive.content to it.jsonObject }

    private fun columns(tables: Map<String, JsonObject>, table: String): Set<String> =
        tables.getValue(table).getValue("fields").jsonArray.map {
            val field = it.jsonObject
            val required = field["notNull"]?.jsonPrimitive?.content == "true"
            "${field.getValue("columnName").jsonPrimitive.content} ${field.getValue("affinity").jsonPrimitive.content} " +
                if (required) "not null" else "null"
        }.toSet()
}

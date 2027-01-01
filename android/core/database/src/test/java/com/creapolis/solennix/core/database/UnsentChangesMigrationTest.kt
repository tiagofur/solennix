package com.creapolis.solennix.core.database

import android.util.Log
import androidx.room.migration.Migration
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
import org.junit.jupiter.api.Assertions.assertTrue
import org.junit.jupiter.api.Test
import java.io.File

/** Room refuses to open the database if a migration does not leave exactly the exported schema. */
class UnsentChangesMigrationTest {

    @AfterEach
    fun tearDown() = unmockkAll()

    @Test
    fun `the migration to 14 leaves the exported schema`() {
        val statements = statements(SolennixDatabase.MIGRATION_13_14)

        val before = tables(13)
        val after = tables(14)
        val createUnsent = createSql(after, "unsent_changes")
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

    @Test
    fun `the migration to 15 leaves the exported schema`() {
        val statements = statements(SolennixDatabase.MIGRATION_14_15)

        val before = tables(14)
        val after = tables(15)
        val changed = listOf("events", "unsent_changes")
        assertEquals(
            changed.flatMap {
                listOf("ALTER TABLE $it ADD COLUMN idempotency_key TEXT", "ALTER TABLE $it ADD COLUMN idempotency_key_at INTEGER")
            } + createSql(after, "creation_attempts"),
            statements
        )
        for (table in changed) {
            assertEquals(
                columns(before, table) + "idempotency_key TEXT null" + "idempotency_key_at INTEGER null",
                columns(after, table)
            )
        }
        assertEquals(before - changed, after - changed - "creation_attempts")
        assertTrue(SolennixDatabase.MIGRATION_14_15 in SolennixDatabase.ALL_MIGRATIONS)
    }

    private fun statements(migration: Migration): List<String> {
        mockkStatic(Log::class)
        every { Log.d(any(), any()) } returns 0
        val statements = mutableListOf<String>()
        migration.migrate(mockk<SupportSQLiteDatabase> { justRun { execSQL(capture(statements)) } })
        return statements
    }

    private fun createSql(tables: Map<String, JsonObject>, table: String): String =
        tables.getValue(table).getValue("createSql").jsonPrimitive.content.replace("\${TABLE_NAME}", table)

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

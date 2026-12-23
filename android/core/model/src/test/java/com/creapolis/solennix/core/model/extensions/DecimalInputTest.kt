package com.creapolis.solennix.core.model.extensions

import org.junit.jupiter.api.Assertions.assertEquals
import org.junit.jupiter.api.Assertions.assertNull
import org.junit.jupiter.api.Test
import java.util.Locale

class DecimalInputTest {

    private val mexico = Locale.forLanguageTag("es-MX")
    private val spain = Locale.forLanguageTag("es-ES")

    @Test
    fun `a thousands separator is not a decimal`() {
        assertEquals(1500.0, DecimalInput.parse("1,500", mexico))
        assertEquals(65000.0, DecimalInput.parse("65,000", mexico))
        assertEquals(1500.5, DecimalInput.parse("1,500.50", mexico))
        assertEquals(12500.75, DecimalInput.parse("$ 12,500.75", mexico))
        assertEquals(1_234_567.0, DecimalInput.parse("1,234,567", mexico))
        assertEquals(-1500.5, DecimalInput.parse("-1,500.50", mexico))
        assertEquals(1500.0, DecimalInput.parse("1.500", spain))
        assertEquals(1500.5, DecimalInput.parse("1.500,50", spain))
        assertEquals(1500.5, DecimalInput.parse("1.500,50", mexico))
    }

    @Test
    fun `the app language does not change how an amount is read`() {
        val original = Locale.getDefault()
        try {
            listOf("es", "en", "es-ES").forEach { tag ->
                Locale.setDefault(Locale.forLanguageTag(tag))
                assertEquals(1500.0, DecimalInput.parse("1,500"), tag)
                assertEquals("33.333", DecimalInput.text(33.333, maxFractionDigits = 6), tag)
                assertEquals(33.333, DecimalInput.parse("33.333"), tag)
            }
        } finally {
            Locale.setDefault(original)
        }
    }

    @Test
    fun `decimals keep working in both conventions`() {
        assertEquals(12.5, DecimalInput.parse("12.5", mexico))
        assertEquals(12.5, DecimalInput.parse("12,5", mexico))
        assertEquals(12.5, DecimalInput.parse("12,50", mexico))
        assertEquals(1.5, DecimalInput.parse("1.500", mexico))
        assertEquals(1.5, DecimalInput.parse("1,500", spain))
        assertEquals(0.125, DecimalInput.parse("0,125", mexico))
        assertEquals(2.0, DecimalInput.parse("2.", mexico))
        assertEquals(0.5, DecimalInput.parse(".5", mexico))
        assertEquals(3500.0, DecimalInput.parse("3500", mexico))
    }

    @Test
    fun `rejects text that is not an amount`() {
        listOf("", ".", "$", "abc", "12a", "1.2,3.4", "1e5", "1-2", "1.5.0", "1,5,0", "12.5.0", "1,50.5", "1,2345.6", ",500.5").forEach {
            assertNull(DecimalInput.parse(it, mexico), it)
        }
    }

    @Test
    fun `zero is an empty field`() {
        assertEquals("", DecimalInput.text(0.0, locale = mexico))
        assertEquals("", DecimalInput.text(null, locale = mexico))
        assertEquals("7", DecimalInput.text(7.0, locale = mexico))
    }

    @Test
    fun `editable text round trips`() {
        listOf(mexico, spain).forEach { locale ->
            listOf(3500.0, 12345.67, 1_250_000.0, 0.5, 1.125).forEach { value ->
                val text = DecimalInput.text(value, maxFractionDigits = 3, locale = locale)
                assertEquals(value, DecimalInput.parse(text, locale), "$locale $text")
            }
        }
    }
}

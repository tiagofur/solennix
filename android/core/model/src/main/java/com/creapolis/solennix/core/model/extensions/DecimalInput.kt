package com.creapolis.solennix.core.model.extensions

import java.math.BigDecimal
import java.math.RoundingMode
import java.text.DecimalFormatSymbols
import java.util.Locale

/**
 * Reads and writes the amounts people type or paste into a text field.
 * Same rules as iOS `DecimalInput` — keep both in step.
 */
object DecimalInput {

    /**
     * The format the app shows money in (see `asCurrency`), so people can type what they see.
     * Not the phone's locale: with the app in Spanish that is plain "es", which reads "1,500" as 1.5.
     */
    private val APP_FORMAT: Locale = Locale.forLanguageTag("es-MX")

    /**
     * Parses an amount written with either separator convention.
     *
     * "1,500", "1,500.50" and "1.500,50" are thousands; "12,5" is a decimal. A lone
     * separator followed by exactly three digits is ambiguous, so the format decides:
     * "1,500" is 1500 in Mexico and 1.5 where the comma is the decimal separator.
     * Returns null when the text is not a number.
     */
    fun parse(text: String, locale: Locale = APP_FORMAT): Double? {
        val cleaned = text.filterNot { it.isWhitespace() || it == '$' }
        if (cleaned.none { it in '0'..'9' } || !cleaned.all { it in '0'..'9' || it in ".,-" }) return null

        val last = cleaned.lastOrNull { it == ',' || it == '.' } ?: return cleaned.toDoubleOrNull()
        val other = if (last == ',') '.' else ','
        val isGrouping = when {
            other in cleaned -> false
            cleaned.count { it == last } > 1 -> true
            else -> {
                val whole = cleaned.substringBefore(last).trimStart('-')
                last != DecimalFormatSymbols.getInstance(locale).decimalSeparator &&
                    cleaned.substringAfter(last).length == 3 &&
                    whole.length in 1..3 &&
                    whole.first() != '0'
            }
        }

        val normalized = cleaned.filterNot { it == other }
        if (isGrouping) return normalized.filterNot { it == last }.toDoubleOrNull()
        if (normalized.count { it == last } != 1) return null
        return normalized.replace(last, '.').toDoubleOrNull()
    }

    /**
     * Text for an editable field: no thousands separators, and empty for zero so that
     * typing never appends to a leftover "0".
     */
    fun text(value: Double?, maxFractionDigits: Int = 2, locale: Locale = APP_FORMAT): String {
        if (value == null || value == 0.0) return ""
        val rounded = BigDecimal.valueOf(value).setScale(maxFractionDigits, RoundingMode.HALF_UP)
        if (rounded.signum() == 0) return ""
        return rounded.stripTrailingZeros().toPlainString()
            .replace('.', DecimalFormatSymbols.getInstance(locale).decimalSeparator)
    }
}

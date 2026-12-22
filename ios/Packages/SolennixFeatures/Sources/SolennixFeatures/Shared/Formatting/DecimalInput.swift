import Foundation

/// Reads and writes the amounts people type or paste into a text field.
enum DecimalInput {

    /// Parses an amount written with either separator convention.
    ///
    /// "1,500", "1,500.50" and "1.500,50" are thousands; "12,5" is a decimal.
    /// A lone separator followed by exactly three digits is ambiguous, so the
    /// locale decides: "1,500" is 1500 in Mexico and 1.5 where the comma is the
    /// decimal separator. Returns `nil` when the text is not a number.
    static func parse(_ text: String, locale: Locale = .current) -> Double? {
        let cleaned = text.filter { !$0.isWhitespace && $0 != "$" }
        guard cleaned.contains(where: \.isNumber),
              cleaned.allSatisfy({ $0.isASCII && ($0.isNumber || ".,-".contains($0)) })
        else { return nil }

        guard let last = cleaned.last(where: { $0 == "," || $0 == "." }) else {
            return Double(cleaned)
        }
        let other: Character = last == "," ? "." : ","
        let isGrouping: Bool
        if cleaned.contains(other) {
            isGrouping = false
        } else if cleaned.filter({ $0 == last }).count > 1 {
            isGrouping = true
        } else {
            let parts = cleaned.split(separator: last, omittingEmptySubsequences: false)
            let whole = parts[0].drop { $0 == "-" }
            isGrouping = String(last) != (locale.decimalSeparator ?? ".")
                && parts[1].count == 3
                && (1...3).contains(whole.count)
                && whole.first != "0"
        }

        var normalized = cleaned.filter { $0 != other }
        if isGrouping {
            normalized.removeAll { $0 == last }
        } else {
            guard normalized.filter({ $0 == last }).count == 1 else { return nil }
            normalized = normalized.replacingOccurrences(of: String(last), with: ".")
        }
        return Double(normalized)
    }

    /// Text for an editable field: no thousands separators, and empty for zero
    /// so that typing never appends to a leftover "0".
    static func text(_ value: Double, maxFractionDigits: Int = 2, locale: Locale = .current) -> String {
        guard value != 0 else { return "" }
        return value.formatted(
            .number.grouping(.never).precision(.fractionLength(0...maxFractionDigits)).locale(locale)
        )
    }
}

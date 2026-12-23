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

        if isGrouping {
            return hasThousandsGroups(cleaned, separator: last) ? Double(cleaned.filter { $0 != last }) : nil
        }
        let whole = cleaned.prefix { $0 != last }
        guard cleaned.filter({ $0 == last }).count == 1,
              !whole.contains(other) || hasThousandsGroups(String(whole), separator: other)
        else { return nil }
        return Double(
            cleaned.filter { $0 != other }.replacingOccurrences(of: String(last), with: ".")
        )
    }

    /// Thousands must come in groups of three, so a slip such as "1.5.0" is rejected.
    private static func hasThousandsGroups(_ text: String, separator: Character) -> Bool {
        let digits = text.hasPrefix("-") ? text.dropFirst() : Substring(text)
        let groups = digits.split(separator: separator, omittingEmptySubsequences: false)
        return (1...3).contains(groups[0].count) && groups.dropFirst().allSatisfy { $0.count == 3 }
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

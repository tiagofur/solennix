import Foundation
import SolennixCore

// MARK: - Common Formatting

enum CommonFormatting {
    static func currencyMXN(_ amount: Double, fractionDigits: Int = 2, locale: Locale = Locale(identifier: "es_MX")) -> String {
        let formatter = NumberFormatter()
        formatter.numberStyle = .currency
        formatter.currencyCode = "MXN"
        formatter.locale = locale
        formatter.maximumFractionDigits = fractionDigits
        formatter.minimumFractionDigits = fractionDigits
        return formatter.string(from: NSNumber(value: amount)) ?? "$\(amount)"
    }

    /// Amount with thousands separators and two decimals, without a currency symbol.
    static func amount(_ value: Double) -> String {
        value.formatted(.number.precision(.fractionLength(2)).locale(Locale(identifier: "es_MX")))
    }

    /// Stock or recipe quantity: "2.5", "1,500". Whole numbers show no decimals.
    static func quantity(_ value: Double) -> String {
        value.formatted(.number.precision(.fractionLength(0...2)).locale(Locale(identifier: "es_MX")))
    }

    /// Drops the seconds the API sends in event times: "17:00:00" becomes "17:00".
    static func shortTime(_ time: String) -> String {
        String(time.prefix(5))
    }

    /// "2026-06-15" as "15 jun 2026" in the system language; returns the input when it is not a date.
    static func serverDay(_ day: String) -> String {
        Date.fromServerDay(day)?.formattedServerDayTemplate("dMMMyyyy", locale: FeatureL10n.locale) ?? day
    }

    static func dateTimeFromISO(_ isoString: String, locale: Locale = FeatureL10n.locale) -> String {
        let isoFormatterFull = ISO8601DateFormatter()
        isoFormatterFull.formatOptions = [.withInternetDateTime, .withFractionalSeconds]

        let isoFormatterBasic = ISO8601DateFormatter()
        isoFormatterBasic.formatOptions = [.withInternetDateTime]

        let date = isoFormatterFull.date(from: isoString) ?? isoFormatterBasic.date(from: isoString)
        guard let date else { return isoString }

        let formatter = DateFormatter()
        formatter.dateStyle = .medium
        formatter.timeStyle = .short
        formatter.locale = locale
        return formatter.string(from: date)
    }
}

extension Double {
    /// Catalog, inventory and cost amounts: "$1,234.50". These carry no currency of their own, so
    /// the text names none; the system style would write "MX$" on a phone that is not in Mexico.
    var asMoney: String { CommonFormatting.currencyMXN(self) }
}

import Foundation

// MARK: - Money Text

/// Amounts written the same way on every device: Mexican separators, and a plain "$" for pesos
/// and dollars. The system style follows the phone and would write "MX$" or even "€".
public enum MoneyText {
    public static func string(
        from amount: NSNumber,
        code: String = "MXN",
        fractionDigits: ClosedRange<Int> = 2...2
    ) -> String {
        let formatter = NumberFormatter()
        formatter.numberStyle = .currency
        formatter.locale = Locale(identifier: "es_MX")
        formatter.currencyCode = code
        if code == "MXN" || code == "USD" {
            formatter.currencySymbol = "$"
        }
        formatter.minimumFractionDigits = fractionDigits.lowerBound
        formatter.maximumFractionDigits = fractionDigits.upperBound
        return formatter.string(from: amount) ?? "$\(amount)"
    }

    /// "$1,234.50" for pesos; other currencies add their code: "$1,234.50 USD".
    static func stringNamingForeignCode(from amount: NSNumber, code: String?) -> String {
        let code = code ?? "MXN"
        let text = string(from: amount, code: code)
        return code == "MXN" ? text : "\(text) \(code)"
    }
}

// MARK: - Double Currency Formatting

extension Double {

    private static let mxnFormatter: NumberFormatter = {
        let formatter = NumberFormatter()
        formatter.numberStyle = .currency
        formatter.locale = Locale(identifier: "es_MX")
        formatter.currencyCode = "MXN"
        formatter.currencySymbol = "$"
        formatter.maximumFractionDigits = 2
        formatter.minimumFractionDigits = 2
        return formatter
    }()

    /// Formats as MXN currency: "$1,234.56 MXN"
    public var asMXN: String {
        let formatted = Self.mxnFormatter.string(from: NSNumber(value: self)) ?? "$0.00"
        return "\(formatted) MXN"
    }

    /// Formats with dynamic currency code using locale-specific rules.
    public func formattedCurrency(code: String?) -> String {
        MoneyText.stringNamingForeignCode(from: NSNumber(value: self), code: code)
    }
}

// MARK: - Decimal Currency Formatting

extension Decimal {

    private static let mxnFormatter: NumberFormatter = {
        let formatter = NumberFormatter()
        formatter.numberStyle = .currency
        formatter.locale = Locale(identifier: "es_MX")
        formatter.currencyCode = "MXN"
        formatter.currencySymbol = "$"
        formatter.maximumFractionDigits = 2
        formatter.minimumFractionDigits = 2
        return formatter
    }()

    /// Formats as MXN currency: "$1,234.56 MXN"
    public var asMXN: String {
        let formatted = Self.mxnFormatter.string(from: self as NSDecimalNumber) ?? "$0.00"
        return "\(formatted) MXN"
    }

    /// Formats with dynamic currency code using locale-specific rules.
    public func formattedCurrency(code: String?) -> String {
        MoneyText.stringNamingForeignCode(from: self as NSDecimalNumber, code: code)
    }
}

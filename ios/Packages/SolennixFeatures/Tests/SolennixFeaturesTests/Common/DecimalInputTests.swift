import XCTest
@testable import SolennixFeatures

final class DecimalInputTests: XCTestCase {

    private let mexico = Locale(identifier: "es_MX")
    private let spain = Locale(identifier: "es_ES")

    func testThousandsSeparatorIsNotADecimal() {
        XCTAssertEqual(DecimalInput.parse("1,500", locale: mexico), 1500)
        XCTAssertEqual(DecimalInput.parse("$ 12,500.75", locale: mexico), 12500.75)
        XCTAssertEqual(DecimalInput.parse("1,234,567", locale: mexico), 1_234_567)
        XCTAssertEqual(DecimalInput.parse("-1,500.50", locale: mexico), -1500.5)
        XCTAssertEqual(DecimalInput.parse("1.500", locale: spain), 1500)
        XCTAssertEqual(DecimalInput.parse("1.500,50", locale: spain), 1500.5)
        XCTAssertEqual(DecimalInput.parse("1.500,50", locale: mexico), 1500.5)
    }

    func testDecimalsKeepWorkingInBothConventions() {
        XCTAssertEqual(DecimalInput.parse("12.5", locale: mexico), 12.5)
        XCTAssertEqual(DecimalInput.parse("12,5", locale: mexico), 12.5)
        XCTAssertEqual(DecimalInput.parse("12,50", locale: mexico), 12.5)
        XCTAssertEqual(DecimalInput.parse("1.500", locale: mexico), 1.5)
        XCTAssertEqual(DecimalInput.parse("1,500", locale: spain), 1.5)
        XCTAssertEqual(DecimalInput.parse("0,125", locale: mexico), 0.125)
        XCTAssertEqual(DecimalInput.parse("2.", locale: mexico), 2)
        XCTAssertEqual(DecimalInput.parse(".5", locale: mexico), 0.5)
        XCTAssertEqual(DecimalInput.parse("3500", locale: mexico), 3500)
    }

    func testRejectsTextThatIsNotAnAmount() {
        for text in ["", ".", "$", "abc", "12a", "1.2,3.4", "1e5", "1.5.0", "1,5,0", "12.5.0", "1,50.5", "1,2345.6", ",500.5"] {
            XCTAssertNil(DecimalInput.parse(text, locale: mexico), text)
        }
    }

    func testZeroIsAnEmptyField() {
        XCTAssertEqual(DecimalInput.text(0, locale: mexico), "")
    }

    func testEditableTextRoundTrips() {
        for locale in [mexico, spain] {
            for value in [3500, 12345.67, 1_250_000, 0.5, 1.125] {
                let text = DecimalInput.text(value, maxFractionDigits: 3, locale: locale)
                XCTAssertEqual(DecimalInput.parse(text, locale: locale), value, "\(locale.identifier) \(text)")
            }
        }
    }
}

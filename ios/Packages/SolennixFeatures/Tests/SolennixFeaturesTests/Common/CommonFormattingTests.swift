import XCTest
@testable import SolennixFeatures

final class CommonFormattingTests: XCTestCase {

    func testShortTimeDropsSeconds() {
        XCTAssertEqual(CommonFormatting.shortTime("17:00:00"), "17:00")
        XCTAssertEqual(CommonFormatting.shortTime("17:00"), "17:00")
    }

    func testAmountsUseThousandsSeparators() {
        XCTAssertEqual(CommonFormatting.amount(85000), "85,000.00")
        XCTAssertEqual(CommonFormatting.currencyMXN(85000), "$85,000.00")
        XCTAssertEqual(CommonFormatting.currencyMXN(-1500.5), "-$1,500.50")
    }

    func testServerDayKeepsTheCalendarDay() {
        let text = CommonFormatting.serverDay("2026-06-15")
        XCTAssertTrue(text.contains("15"), text)
        XCTAssertTrue(text.contains("2026"), text)
        XCTAssertNotEqual(text, "2026-06-15")
        XCTAssertEqual(CommonFormatting.serverDay("por definir"), "por definir")
    }
}

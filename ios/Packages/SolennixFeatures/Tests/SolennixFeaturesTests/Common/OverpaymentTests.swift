import XCTest
@testable import SolennixFeatures

final class OverpaymentTests: XCTestCase {

    func testAmountWithinBalance_HasNoExcess() {
        XCTAssertNil(Overpayment.excess(amount: "100", balance: 250))
        XCTAssertNil(Overpayment.excess(amount: "250.00", balance: 250))
    }

    func testAmountOverBalance_ReturnsTheDifference() {
        XCTAssertEqual(Overpayment.excess(amount: "250.01", balance: 250) ?? 0, 0.01, accuracy: 0.0001)
        XCTAssertEqual(Overpayment.excess(amount: "300", balance: 0), 300)
    }

    func testSettlingABalanceWithFloatDrift_HasNoExcess() {
        // The "settle" button fills in the balance with two decimals.
        let balance = 100.10 - 33.366666
        XCTAssertNil(Overpayment.excess(amount: String(format: "%.2f", balance), balance: balance))
    }

    func testInvalidAmount_HasNoExcess() {
        XCTAssertNil(Overpayment.excess(amount: "", balance: 0))
        XCTAssertNil(Overpayment.excess(amount: "abc", balance: 0))
    }
}

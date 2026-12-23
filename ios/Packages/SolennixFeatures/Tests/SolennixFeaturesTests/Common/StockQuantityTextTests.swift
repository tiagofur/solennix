import XCTest
@testable import SolennixFeatures

/// Stock is stored with two decimals. Cutting them off showed 0.5 kg as "0 kg"
/// and a shortage of half a kilo as "0 missing".
final class StockQuantityTextTests: XCTestCase {

    func testQuantity_keepsDecimalsOnlyWhenPresent() {
        XCTAssertEqual(CommonFormatting.quantity(0.5), "0.5")
        XCTAssertEqual(CommonFormatting.quantity(2.25), "2.25")
        XCTAssertEqual(CommonFormatting.quantity(12), "12")
        XCTAssertEqual(CommonFormatting.quantity(1500), "1,500")
    }

    func testStockTexts_keepDecimals() {
        XCTAssertEqual(InventoryStrings.quantityWithUnit(2.5, unit: "kg"), "2.5 kg")
        XCTAssertEqual(ProductStrings.stockWithUnit(0.5, unit: "kg"), "Stock: 0.5 kg")
        XCTAssertTrue(
            InventoryStrings.shortageMessage(demand: 3, stock: 2.5, missing: 0.5, unit: "kg").contains("0.5 kg")
        )
    }
}

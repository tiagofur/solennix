import XCTest
@testable import SolennixFeatures

/// The batch-ingredients endpoint returns inventory data flattened (no nested
/// `inventory`), so stock must be read from the flat `current_stock`.
final class EventShoppingListAggregationTests: XCTestCase {

    private func decode(_ json: String) throws -> [BatchIngredient] {
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        return try decoder.decode([BatchIngredient].self, from: Data(json.utf8))
    }

    @MainActor
    func testUsesFlatCurrentStockFromBackend() throws {
        let batch = try decode("""
        [
          {"product_id":"p1","inventory_id":"champagne","ingredient_name":"Champaña","unit":"botella",
           "quantity_required":2,"unit_cost":650,"type":"ingredient","current_stock":36},
          {"product_id":"p2","inventory_id":"champagne","ingredient_name":"Champaña","unit":"botella",
           "quantity_required":1,"unit_cost":650,"type":"ingredient","current_stock":36},
          {"product_id":"p1","inventory_id":"flowers","ingredient_name":"Flores","unit":"bouquet",
           "quantity_required":12,"unit_cost":350,"type":"ingredient","current_stock":0},
          {"product_id":"p1","inventory_id":"chair","ingredient_name":"Silla","unit":"pza",
           "quantity_required":100,"unit_cost":0,"type":"equipment","current_stock":10}
        ]
        """)

        let result = EventShoppingListView.aggregate(batch, productQuantities: ["p1": 5, "p2": 2])

        XCTAssertEqual(result.map(\.id), ["flowers", "champagne"], "Items to buy go first; equipment is excluded")
        let champagne = try XCTUnwrap(result.first { $0.id == "champagne" })
        XCTAssertEqual(champagne.quantityRequired, 12)
        XCTAssertEqual(champagne.currentStock, 36)
        XCTAssertFalse(champagne.needsToBuy)
        XCTAssertEqual(result.first?.toBuyQuantity, 60)
    }
}

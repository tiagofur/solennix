import XCTest
import SolennixCore
import SolennixNetwork
@testable import SolennixFeatures

final class EventFormUsageTests: XCTestCase {

    @MainActor
    private func makeForm() -> EventFormViewModel {
        EventFormViewModel(apiClient: APIClient())
    }

    func testServerTimeIsReadAsALocalHour() throws {
        for value in ["17:05:00", "17:05"] {
            let date = try XCTUnwrap(EventFormViewModel.time(fromServer: value))
            let parts = Calendar.current.dateComponents([.hour, .minute], from: date)
            XCTAssertEqual(parts.hour, 17)
            XCTAssertEqual(parts.minute, 5)
        }
        XCTAssertNil(EventFormViewModel.time(fromServer: nil))
        XCTAssertNil(EventFormViewModel.time(fromServer: ""))
    }

    @MainActor
    func testProductDiscountIsCappedAtItsPrice() {
        let form = makeForm()
        form.selectedProducts = [SelectedProduct(productId: "p1", quantity: 1, unitPrice: 500)]

        form.updateProductDiscount(at: 0, discount: 5_999)
        XCTAssertEqual(form.selectedProducts[0].discount, 500)

        form.updateProductDiscount(at: 0, discount: -10)
        XCTAssertEqual(form.selectedProducts[0].discount, 0)
    }

    @MainActor
    func testStepOneSaysWhatIsMissing() {
        let form = makeForm()
        form.numPeople = 10
        XCTAssertEqual(form.step1MissingMessage, "Elige un cliente para continuar.")
        form.clientId = "c1"
        XCTAssertEqual(form.step1MissingMessage, "Escribe el tipo de evento para continuar.")
        form.serviceType = "Boda"
        XCTAssertNil(form.step1MissingMessage)
        XCTAssertTrue(form.isStep1Valid)
    }

    @MainActor
    func testEstimatedCostIncludesSuppliesBoughtForTheEvent() throws {
        let flour = AggregatedIngredient(id: "i1", name: "Harina", unit: "kg", quantityRequired: 10, unitCost: 20, currentStock: 4)
        let supplies = try JSONDecoder().decode([EventSupply].self, from: Data("""
        [{"id":"s1","eventId":"e1","inventoryId":"candles","quantity":300,"unitCost":30,"source":"purchase","excludeCost":false,"createdAt":""},
         {"id":"s2","eventId":"e1","inventoryId":"napkins","quantity":100,"unitCost":5,"source":"stock","excludeCost":false,"createdAt":""}]
        """.utf8))

        let cost = EventShoppingListView.estimatedCost(ingredients: [flour], supplies: supplies)

        XCTAssertEqual(cost, 6 * 20 + 9_000)
    }
}

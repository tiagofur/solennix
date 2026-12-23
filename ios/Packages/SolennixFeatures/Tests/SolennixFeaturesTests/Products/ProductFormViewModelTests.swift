import XCTest
import SolennixCore
import SolennixNetwork
@testable import SolennixFeatures

/// `ProductFormViewModel` edit round trip. Saving replaces the whole recipe on
/// the server, so fields this form does not show must still be sent back.
///
/// Strategy: real `APIClient` whose `URLSession` is intercepted by
/// `MockURLProtocol` (same seam as `InventoryFormViewModelTests`).
final class ProductFormViewModelTests: XCTestCase {

    private var viewModel: ProductFormViewModel!
    private var savedRecipeBody: Data?

    override func setUp() async throws {
        try await super.setUp()

        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [MockURLProtocol.self]
        let apiClient = APIClient(session: URLSession(configuration: configuration))
        await apiClient.setAuthManager(AuthManager())
        viewModel = ProductFormViewModel(apiClient: apiClient, productId: "p1")

        MockURLProtocol.requestHandler = { [weak self] request in
            let path = request.url!.path
            let json: String
            if path.hasSuffix("/products/p1/ingredients") {
                if request.httpMethod == "PUT" {
                    self?.savedRecipeBody = Self.body(of: request)
                    json = #"{"status":"updated"}"#
                } else {
                    json = Self.ingredientsJSON
                }
            } else if path.hasSuffix("/products/p1") {
                json = Self.productJSON
            } else {
                json = "[]"
            }
            let response = HTTPURLResponse(
                url: request.url!,
                statusCode: 200,
                httpVersion: nil,
                headerFields: ["Content-Type": "application/json"]
            )!
            return (response, Data(json.utf8))
        }
    }

    override func tearDown() async throws {
        MockURLProtocol.requestHandler = nil
        viewModel = nil
        savedRecipeBody = nil
        try await super.tearDown()
    }

    @MainActor
    func testSaveUnchangedProduct_KeepsCapacityAndBringToEvent() async throws {
        await viewModel.loadData()
        XCTAssertNil(viewModel.errorMessage)

        let saved = await viewModel.save()

        XCTAssertTrue(saved)
        XCTAssertEqual(try savedRecipe(), [
            SavedIngredient(inventoryId: "flour", quantityRequired: 2.5, capacity: nil, bringToEvent: true),
            SavedIngredient(inventoryId: "grill", quantityRequired: 1, capacity: 50, bringToEvent: false),
            SavedIngredient(inventoryId: "napkins", quantityRequired: 3, capacity: nil, bringToEvent: true)
        ])
    }

    @MainActor
    func testSaveAfterQuantityChange_KeepsCapacityAndBringToEvent() async throws {
        await viewModel.loadData()
        viewModel.equipment[0].quantityRequired = 2

        let saved = await viewModel.save()

        XCTAssertTrue(saved)
        XCTAssertEqual(
            try savedRecipe().first { $0.inventoryId == "grill" },
            SavedIngredient(inventoryId: "grill", quantityRequired: 2, capacity: 50, bringToEvent: false)
        )
    }

    // MARK: - Helpers

    private struct SavedRecipe: Decodable {
        let ingredients: [SavedIngredient]
    }

    private struct SavedIngredient: Decodable, Equatable {
        let inventoryId: String
        let quantityRequired: Double
        let capacity: Double?
        let bringToEvent: Bool?
    }

    private func savedRecipe() throws -> [SavedIngredient] {
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        return try decoder.decode(SavedRecipe.self, from: XCTUnwrap(savedRecipeBody)).ingredients
    }

    /// `URLSession` hands the body to a `URLProtocol` as a stream.
    private static func body(of request: URLRequest) -> Data? {
        if let body = request.httpBody { return body }
        guard let stream = request.httpBodyStream else { return nil }
        stream.open()
        defer { stream.close() }
        var data = Data()
        var buffer = [UInt8](repeating: 0, count: 4096)
        while true {
            let count = stream.read(&buffer, maxLength: buffer.count)
            guard count > 0 else { return data }
            data.append(buffer, count: count)
        }
    }

    private static let productJSON = """
    {"id":"p1","user_id":"u1","name":"Taco Bar","category":"Buffet","base_price":120,
     "is_active":true,"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}
    """

    private static let ingredientsJSON = """
    [{"id":"i1","product_id":"p1","inventory_id":"flour","quantity_required":2.5,
      "bring_to_event":true,"type":"ingredient","created_at":"2026-01-01T00:00:00Z"},
     {"id":"i2","product_id":"p1","inventory_id":"grill","quantity_required":1,"capacity":50,
      "bring_to_event":false,"type":"equipment","created_at":"2026-01-01T00:00:00Z"},
     {"id":"i3","product_id":"p1","inventory_id":"napkins","quantity_required":3,
      "bring_to_event":true,"type":"supply","created_at":"2026-01-01T00:00:00Z"}]
    """
}

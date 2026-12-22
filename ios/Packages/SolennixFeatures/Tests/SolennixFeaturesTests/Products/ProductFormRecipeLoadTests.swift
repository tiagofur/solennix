import XCTest
import SolennixCore
import SolennixNetwork
@testable import SolennixFeatures

/// The ingredients update replaces the whole recipe, so it must never run on a
/// recipe that did not load.
final class ProductFormRecipeLoadTests: XCTestCase {

    private static let ingredientsPath = "/api/products/p1/ingredients"
    private static let loadedRecipe = """
    [{"id":"pi1","product_id":"p1","inventory_id":"flour","quantity_required":2.5,"created_at":"2026-01-01T00:00:00Z","type":"ingredient"}]
    """
    private static let product = """
    {"id":"p1","user_id":"u1","name":"Taco Bar","category":"Buffet","base_price":120,"is_active":true,"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}
    """

    private var viewModel: ProductFormViewModel!

    override func setUp() async throws {
        try await super.setUp()
        ProductStubURLProtocol.reset()
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [ProductStubURLProtocol.self]
        let apiClient = APIClient(keychainHelper: MockKeychain(), session: URLSession(configuration: configuration))
        viewModel = ProductFormViewModel(apiClient: apiClient, productId: "p1")
    }

    override func tearDown() async throws {
        ProductStubURLProtocol.reset()
        viewModel = nil
        try await super.tearDown()
    }

    @MainActor
    func testSaveAfterFailedIngredientsLoadKeepsTheStoredRecipe() async {
        stub(recipe: nil)
        await viewModel.loadData()
        XCTAssertEqual(viewModel.name, "Taco Bar")
        XCTAssertFalse(viewModel.isRecipeLoaded)

        viewModel.basePrice = 150
        let saved = await viewModel.save()

        XCTAssertTrue(saved)
        XCTAssertEqual(ProductStubURLProtocol.puts.map(\.path), ["/api/products/p1"])
    }

    @MainActor
    func testRetryLoadsTheRecipeAndKeepsTheEditedFields() async {
        stub(recipe: nil)
        await viewModel.loadData()
        viewModel.basePrice = 150

        stub(recipe: Self.loadedRecipe)
        await viewModel.retryRecipeLoad()

        XCTAssertTrue(viewModel.isRecipeLoaded)
        XCTAssertFalse(viewModel.isRecipeLoading)
        XCTAssertEqual(viewModel.basePrice, 150)
        XCTAssertEqual(viewModel.ingredients.map(\.inventoryId), ["flour"])

        let saved = await viewModel.save()
        XCTAssertTrue(saved)
        XCTAssertEqual(savedRecipe()?.compactMap { $0["inventory_id"] as? String }, ["flour"])
    }

    @MainActor
    func testRetryLoadsTheProductWhenItDidNotLoadEither() async {
        ProductStubURLProtocol.respond = { _, _ in (500, "{}") }
        await viewModel.loadData()
        XCTAssertFalse(viewModel.isRecipeLoaded)

        stub(recipe: Self.loadedRecipe)
        await viewModel.retryRecipeLoad()

        XCTAssertTrue(viewModel.isRecipeLoaded)
        XCTAssertEqual(viewModel.name, "Taco Bar")
    }

    @MainActor
    func testRemovingEveryIngredientStillSavesAnEmptyRecipe() async {
        stub(recipe: Self.loadedRecipe)
        await viewModel.loadData()

        viewModel.removeIngredient(at: 0)
        let saved = await viewModel.save()

        XCTAssertTrue(saved)
        XCTAssertEqual(savedRecipe()?.count, 0)
    }

    // MARK: - Helpers

    /// `nil` makes the ingredients request fail.
    private func stub(recipe: String?) {
        ProductStubURLProtocol.respond = { method, path in
            switch (method, path) {
            case ("PUT", Self.ingredientsPath): return (200, #"{"status":"ok"}"#)
            case (_, Self.ingredientsPath): return recipe.map { (200, $0) } ?? (500, "{}")
            case (_, "/api/products/p1"): return (200, Self.product)
            default: return (200, "[]")
            }
        }
    }

    private func savedRecipe() -> [[String: Any]]? {
        guard let body = ProductStubURLProtocol.puts.last(where: { $0.path == Self.ingredientsPath })?.body,
              let json = try? JSONSerialization.jsonObject(with: body) as? [String: Any]
        else { return nil }
        return json["ingredients"] as? [[String: Any]]
    }
}

private final class ProductStubURLProtocol: URLProtocol, @unchecked Sendable {
    nonisolated(unsafe) static var respond: ((String, String) -> (Int, String))?
    nonisolated(unsafe) static var puts: [(path: String, body: Data)] = []

    static func reset() {
        respond = nil
        puts = []
    }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        guard let url = request.url, let method = request.httpMethod,
              let (status, body) = Self.respond?(method, url.path),
              let response = HTTPURLResponse(url: url, statusCode: status, httpVersion: nil, headerFields: ["Content-Type": "application/json"])
        else {
            client?.urlProtocol(self, didFailWithError: URLError(.badServerResponse))
            return
        }
        if method == "PUT" {
            Self.puts.append((url.path, Self.body(of: request)))
        }
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(body.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }

    /// URLSession hands the body to a URLProtocol as a stream.
    private static func body(of request: URLRequest) -> Data {
        if let body = request.httpBody { return body }
        guard let stream = request.httpBodyStream else { return Data() }
        stream.open()
        defer { stream.close() }
        var data = Data()
        var buffer = [UInt8](repeating: 0, count: 4096)
        while case let count = stream.read(&buffer, maxLength: buffer.count), count > 0 {
            data.append(buffer, count: count)
        }
        return data
    }
}

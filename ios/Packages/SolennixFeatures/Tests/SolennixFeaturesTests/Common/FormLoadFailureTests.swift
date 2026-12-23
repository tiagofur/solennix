import SwiftData
import XCTest
import SolennixCore
import SolennixNetwork
@testable import SolennixFeatures

/// An edit form whose record did not load holds blank values. Saving it would
/// overwrite the stored record, or create a duplicate, so nothing may be sent.
final class FormLoadFailureTests: XCTestCase {

    private var apiClient: APIClient!

    override func setUp() async throws {
        try await super.setUp()
        FormStubURLProtocol.reset()
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [FormStubURLProtocol.self]
        apiClient = APIClient(keychainHelper: MockKeychain(), session: URLSession(configuration: configuration))
    }

    override func tearDown() async throws {
        FormStubURLProtocol.reset()
        apiClient = nil
        try await super.tearDown()
    }

    @MainActor
    func testInventoryItemThatDidNotLoadCannotBeSaved() async {
        let form = InventoryFormViewModel(apiClient: apiClient, itemId: "i1")
        await form.loadData()
        form.ingredientName = "Agua"

        let saved = await form.save()

        XCTAssertNotNil(form.loadError)
        XCTAssertFalse(form.isValid)
        XCTAssertFalse(saved)
        XCTAssertEqual(FormStubURLProtocol.writes, [])
    }

    @MainActor
    func testProductThatDidNotLoadCannotBeSaved() async {
        let form = ProductFormViewModel(apiClient: apiClient, productId: "p1")
        await form.loadData()
        form.name = "Barra"
        form.category = "Bebidas"

        let saved = await form.save()

        XCTAssertNotNil(form.loadError)
        XCTAssertFalse(form.isValid)
        XCTAssertFalse(saved)
        XCTAssertEqual(FormStubURLProtocol.writes, [])
    }

    @MainActor
    func testClientThatDidNotLoadIsNotDuplicated() async {
        let form = ClientFormViewModel(apiClient: apiClient)
        await form.loadClient(id: "c1")
        form.name = "Ana Ruiz"
        form.phone = "5512345678"
        form.email = "ana@example.com"

        let saved = await form.validateAndSave()

        XCTAssertNotNil(form.loadError)
        XCTAssertFalse(form.isFormValid)
        XCTAssertNil(saved)
        XCTAssertEqual(FormStubURLProtocol.writes, [])
    }

    @MainActor
    func testStaffMemberThatDidNotLoadIsNotDuplicated() async {
        let form = StaffFormViewModel(apiClient: apiClient)
        await form.loadStaff(id: "s1")
        form.name = "Jorge"

        let saved = await form.validateAndSave()

        XCTAssertNotNil(form.loadError)
        XCTAssertFalse(form.isFormValid)
        XCTAssertNil(saved)
        XCTAssertEqual(FormStubURLProtocol.writes, [])
    }

    @MainActor
    func testRetryLoadsTheRecordAndAllowsSaving() async {
        let form = InventoryFormViewModel(apiClient: apiClient, itemId: "i1")
        await form.loadData()

        FormStubURLProtocol.body = """
        {"id":"i1","user_id":"u1","ingredient_name":"Agua","current_stock":360,"minimum_stock":150,"unit":"botella","unit_cost":10,"type":"ingredient","last_updated":"2026-01-01T00:00:00Z"}
        """
        await form.loadData()

        XCTAssertNil(form.loadError)
        XCTAssertEqual(form.currentStock, 360)
        XCTAssertTrue(form.isValid)
        let saved = await form.save()
        XCTAssertTrue(saved)
        XCTAssertEqual(FormStubURLProtocol.writes, ["PUT /api/inventory/i1"])
    }

    /// Without signal, data saved hours ago (and marked as such) beats an error.
    @MainActor
    func testOldSavedClientsAreShownWhenLoadingFails() async throws {
        let suite = "FormLoadFailureTests-\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        let schema = Schema([CachedClient.self, CachedEvent.self, CachedProduct.self, CachedInventoryItem.self, CachedPayment.self])
        let container = try ModelContainer(for: schema, configurations: [ModelConfiguration(suite, schema: schema, isStoredInMemoryOnly: true)])
        let cache = CacheManager(modelContext: container.mainContext, userDefaults: defaults)
        try cache.cacheClients([
            Client(id: "c1", userId: "u1", name: "Ana", phone: "1", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z")
        ])
        defaults.set(Date(timeIntervalSince1970: 0), forKey: "solennix.cache.updatedAt.clients")
        let list = ClientListViewModel(apiClient: apiClient)
        list.setCacheManager(cache)

        await list.loadClients()

        XCTAssertEqual(list.clients.map(\.name), ["Ana"])
        XCTAssertTrue(list.isShowingCachedData)
        XCTAssertNil(list.errorMessage)
    }

    /// The client list loads one page; saving it must not erase the names that
    /// the events list shows without signal.
    @MainActor
    func testLoadingOnePageOfClientsKeepsTheOtherSavedNames() async throws {
        let suite = "FormLoadFailureTests-\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        let schema = Schema([CachedClient.self, CachedEvent.self, CachedProduct.self, CachedInventoryItem.self, CachedPayment.self])
        let container = try ModelContainer(for: schema, configurations: [ModelConfiguration(suite, schema: schema, isStoredInMemoryOnly: true)])
        let cache = CacheManager(modelContext: container.mainContext, userDefaults: defaults)
        try cache.cacheClients([client("c1", "Ana"), client("c2", "Beto")])
        let list = ClientListViewModel(apiClient: apiClient)
        list.setCacheManager(cache)
        func page(total: Int) -> String {
            """
            {"data":[{"id":"c1","user_id":"u1","name":"Ana Ruiz","phone":"1","total_events":0,"total_spent":0,"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}],
             "page":1,"limit":20,"total":\(total)}
            """
        }

        FormStubURLProtocol.body = page(total: 21)
        await list.loadClients()
        XCTAssertEqual(try cache.getCachedClients().map(\.name), ["Ana Ruiz", "Beto"])

        FormStubURLProtocol.body = page(total: 1)
        await list.loadClients()
        XCTAssertEqual(try cache.getCachedClients().map(\.name), ["Ana Ruiz"])
    }

    private func client(_ id: String, _ name: String) -> Client {
        Client(id: id, userId: "u1", name: name, phone: "1", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z")
    }

    func testRequestEventTypeKeysAreTranslated() {
        for key in ["wedding", "birthday", "xv_years", "corporate", "graduation", "other"] {
            XCTAssertNotEqual(RequestsStrings.eventTypeLabel(key), key)
        }
        XCTAssertEqual(RequestsStrings.eventTypeLabel("Boda en playa"), "Boda en playa")
        XCTAssertEqual(RequestsStrings.eventTypeLabel(""), RequestsStrings.noEventType)
        XCTAssertEqual(RequestsStrings.eventTypeLabel(nil), RequestsStrings.noEventType)
    }
}

/// Fails every request until `body` is set, and records the ones that write.
private final class FormStubURLProtocol: URLProtocol, @unchecked Sendable {
    nonisolated(unsafe) static var body: String?
    nonisolated(unsafe) static var writes: [String] = []

    static func reset() {
        body = nil
        writes = []
    }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        guard let url = request.url, let method = request.httpMethod,
              let response = HTTPURLResponse(url: url, statusCode: Self.body == nil ? 500 : 200, httpVersion: nil, headerFields: ["Content-Type": "application/json"])
        else { return }
        if method != "GET" { Self.writes.append("\(method) \(url.path)") }
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data((Self.body ?? "{}").utf8))
        client?.urlProtocolDidFinishLoading(self)
    }
}

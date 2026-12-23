import XCTest
import SolennixCore
import SolennixNetwork
@testable import SolennixFeatures

/// A reload and an infinite-scroll page used to run together and append the
/// same rows twice.
final class ListPaginationTests: XCTestCase {

    private var apiClient: APIClient!

    override func setUp() async throws {
        try await super.setUp()
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [MockURLProtocol.self]
        apiClient = APIClient(session: URLSession(configuration: configuration))
        await apiClient.setAuthManager(AuthManager())
    }

    override func tearDown() async throws {
        MockURLProtocol.requestHandler = nil
        apiClient = nil
        try await super.tearDown()
    }

    /// 45 rows served in pages of 20.
    private func serve(_ row: @escaping (Int) -> [String: Any]) {
        MockURLProtocol.requestHandler = { request in
            let query = URLComponents(url: request.url!, resolvingAgainstBaseURL: false)?.queryItems ?? []
            let page = Int(query.first { $0.name == "page" }?.value ?? "1") ?? 1
            let ids = ((page - 1) * 20)..<min(page * 20, 45)
            let body: [String: Any] = [
                "data": ids.map(row), "total": 45, "page": page, "limit": 20, "total_pages": 3,
            ]
            return (
                HTTPURLResponse(url: request.url!, statusCode: 200, httpVersion: nil,
                                headerFields: ["Content-Type": "application/json"])!,
                try JSONSerialization.data(withJSONObject: body)
            )
        }
    }

    private func inventoryRow(_ index: Int) -> [String: Any] {
        [
            "id": "i\(index)", "user_id": "u1", "ingredient_name": "Item \(index)",
            "current_stock": 1.0, "minimum_stock": 0.0, "unit": "pza",
            "last_updated": "2026-12-22T10:00:00Z", "type": "equipment",
        ]
    }

    private func clientRow(_ index: Int) -> [String: Any] {
        [
            "id": "c\(index)", "user_id": "u1", "name": "Cliente \(index)", "phone": "555",
            "total_events": 0, "total_spent": 0.0,
            "created_at": "2026-12-22T10:00:00Z", "updated_at": "2026-12-22T10:00:00Z",
        ]
    }

    @MainActor
    func testInventory_ReloadTogetherWithNextPage_HasNoRepeatedRows() async {
        serve(inventoryRow)
        let viewModel = InventoryListViewModel(apiClient: apiClient)
        await viewModel.loadItems()
        await viewModel.loadNextPage()
        XCTAssertEqual(viewModel.items.count, 40)

        // Returning to the list: `.task` reloads while the last row asks for more.
        let reload = Task { await viewModel.loadItems() }
        let more = Task { await viewModel.loadNextPage() }
        _ = await (reload.value, more.value)
        XCTAssertEqual(Set(viewModel.items.map(\.id)).count, viewModel.items.count)

        let moreFirst = Task { await viewModel.loadNextPage() }
        let reloadAfter = Task { await viewModel.loadItems() }
        _ = await (moreFirst.value, reloadAfter.value)
        XCTAssertEqual(Set(viewModel.items.map(\.id)).count, viewModel.items.count)
        XCTAssertFalse(viewModel.isLoading)
        XCTAssertFalse(viewModel.isLoadingMore)
    }

    @MainActor
    func testInventory_AfterReload_KeepsPagingToTheEnd() async {
        serve(inventoryRow)
        let viewModel = InventoryListViewModel(apiClient: apiClient)
        await viewModel.loadItems()
        await viewModel.loadNextPage()
        let revision = viewModel.listRevision

        await viewModel.loadItems()
        XCTAssertEqual(viewModel.items.count, 20)
        XCTAssertNotEqual(viewModel.listRevision, revision)

        await viewModel.loadNextPage()
        await viewModel.loadNextPage()
        XCTAssertEqual(viewModel.items.map(\.id), (0..<45).map { "i\($0)" })
        XCTAssertFalse(viewModel.hasMorePages)
    }

    @MainActor
    func testClients_RefreshAfterPaging_StartsOver() async {
        serve(clientRow)
        let viewModel = ClientListViewModel(apiClient: apiClient)
        await viewModel.loadClients()
        await viewModel.loadMore()
        XCTAssertEqual(viewModel.clients.count, 40)

        await viewModel.loadClients()
        XCTAssertEqual(viewModel.clients.count, 20)
        XCTAssertEqual(Set(viewModel.clients.map(\.id)).count, 20)
    }
}

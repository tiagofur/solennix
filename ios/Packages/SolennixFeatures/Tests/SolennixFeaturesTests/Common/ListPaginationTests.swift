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

    /// Serves rows like the API does: honours `page` and `limit` (100 at most).
    private func serve(total: Int = 45, _ row: @escaping (Int) -> [String: Any]) {
        MockURLProtocol.requestHandler = { request in
            let query = URLComponents(url: request.url!, resolvingAgainstBaseURL: false)?.queryItems ?? []
            let value = { (name: String) in query.first { $0.name == name }?.value.flatMap { Int($0) } }
            let page = value("page") ?? 1
            let limit = min(value("limit") ?? 20, 100)
            let start = min((page - 1) * limit, total)
            let body: [String: Any] = [
                "data": (start..<min(start + limit, total)).map(row), "total": total, "page": page,
                "limit": limit, "total_pages": (total + limit - 1) / limit,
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

    @MainActor
    func testInventory_ReturningFromDetail_KeepsLoadedRowsAndPagesToTheEnd() async {
        serve(inventoryRow)
        let viewModel = InventoryListViewModel(apiClient: apiClient)
        await viewModel.loadItems(keepingPages: true)
        XCTAssertEqual(viewModel.items.count, 20)
        await viewModel.loadNextPage()

        await viewModel.loadItems(keepingPages: true)
        XCTAssertEqual(viewModel.items.map(\.id), (0..<40).map { "i\($0)" })
        XCTAssertTrue(viewModel.hasMorePages)

        await viewModel.loadNextPage()
        XCTAssertEqual(viewModel.items.map(\.id), (0..<45).map { "i\($0)" })
        XCTAssertFalse(viewModel.hasMorePages)
    }

    @MainActor
    func testClients_ReturningFromDetail_KeepsLoadedRows() async {
        serve(clientRow)
        let viewModel = ClientListViewModel(apiClient: apiClient)
        await viewModel.loadClients()
        await viewModel.loadMore()

        await viewModel.loadClients(keepingPages: true)
        XCTAssertEqual(viewModel.clients.count, 40)
        await viewModel.loadMore()
        XCTAssertEqual(viewModel.clients.map(\.id), (0..<45).map { "c\($0)" })
    }

    /// More rows than one request may return: they are asked for in blocks.
    func testLoadedPages_OverTheApiLimit_AreFetchedInBlocks() async throws {
        serve(total: 250, clientRow)
        let result: PaginatedResponse<Client> = try await apiClient.getLoadedPages(
            Endpoint.clients, params: [:], pageSize: 20, pages: 7
        )
        XCTAssertEqual(result.data.map(\.id), (0..<200).map { "c\($0)" })
        XCTAssertEqual(result.page, 10)
        XCTAssertEqual(result.totalPages, 13)
    }

    /// Rows deleted meanwhile: the last loaded page is the last one that exists.
    func testLoadedPages_WhenTheListShrank_StopsAtTheLastPage() async throws {
        serve(total: 25, clientRow)
        let result: PaginatedResponse<Client> = try await apiClient.getLoadedPages(
            Endpoint.clients, params: [:], pageSize: 20, pages: 3
        )
        XCTAssertEqual(result.data.count, 25)
        XCTAssertEqual(result.page, 2)
        XCTAssertEqual(result.totalPages, 2)
    }
}

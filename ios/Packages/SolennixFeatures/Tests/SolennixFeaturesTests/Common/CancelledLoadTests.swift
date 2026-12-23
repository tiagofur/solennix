import XCTest
import SolennixCore
import SolennixNetwork
@testable import SolennixFeatures

/// Leaving a screen cancels its load. Those cancelled requests are not failures
/// and must not leave "Error al cargar" over data that is fine.
@MainActor
final class CancelledLoadTests: XCTestCase {

    private func makeClient() async -> APIClient {
        MockURLProtocol.requestHandler = { request in
            (HTTPURLResponse(url: request.url!, statusCode: 200, httpVersion: nil,
                             headerFields: ["Content-Type": "application/json"])!, Data("[]".utf8))
        }
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [MockURLProtocol.self]
        let client = APIClient(session: URLSession(configuration: configuration))
        await client.setAuthManager(AuthManager())
        return client
    }

    override func tearDown() async throws {
        MockURLProtocol.requestHandler = nil
        try await super.tearDown()
    }

    private func runCancelled(_ load: @escaping @MainActor () async -> Void) async {
        let task = Task { await load() }
        task.cancel()
        await task.value
    }

    func testDashboardCancelledLoadShowsNoError() async {
        let vm = DashboardViewModel(apiClient: await makeClient(), isBasicPlan: true)
        await runCancelled { await vm.loadDashboard() }

        XCTAssertNil(vm.errorMessage)
        XCTAssertFalse(vm.isLoading)
        XCTAssertFalse(vm.hasLoadedOnce, "Nothing was loaded, so the screen must still load")
    }

    func testEventListCancelledLoadShowsNoError() async {
        let vm = EventListViewModel(apiClient: await makeClient())
        await runCancelled { await vm.loadEvents() }
        await runCancelled { await vm.loadUnavailableDates() }

        XCTAssertNil(vm.errorMessage)
        XCTAssertNil(vm.calendarError)
        XCTAssertFalse(vm.isLoading)
    }

    func testListsCancelledLoadShowsNoError() async {
        let client = await makeClient()
        let clients = ClientListViewModel(apiClient: client)
        let products = ProductListViewModel(apiClient: client)
        let staff = StaffListViewModel(apiClient: client)
        let inventory = InventoryListViewModel(apiClient: client)
        await runCancelled { await clients.loadClients() }
        await runCancelled { await products.loadProducts() }
        await runCancelled { await staff.loadStaff() }
        await runCancelled { await inventory.loadItems() }

        XCTAssertNil(clients.errorMessage)
        XCTAssertNil(products.errorMessage)
        XCTAssertNil(staff.errorMessage)
        XCTAssertNil(inventory.errorMessage)
        XCTAssertFalse(clients.isLoading || products.isLoading || staff.isLoading || inventory.isLoading)
    }
}

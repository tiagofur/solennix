import XCTest
import SolennixCore
import SolennixNetwork
@testable import SolennixFeatures

/// Regressions found by using the app by hand: each one lost or corrupted data
/// while the screen looked fine.
final class EventDataLossTests: XCTestCase {

    private var apiClient: APIClient!

    override func setUp() async throws {
        try await super.setUp()
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [EventStubURLProtocol.self]
        apiClient = APIClient(keychainHelper: MockKeychain(), session: URLSession(configuration: configuration))
    }

    override func tearDown() async throws {
        EventStubURLProtocol.respond = nil
        apiClient = nil
        try await super.tearDown()
    }

    // MARK: - Events list

    @MainActor
    func testReloadWithAMonthSelectedKeepsTheOtherMonths() async {
        EventStubURLProtocol.respond = { path in
            switch path {
            case "/api/events": return (200, "[\(Self.eventJSON(id: "dec", day: "2026-12-27")),\(Self.eventJSON(id: "jan", day: "2027-01-09"))]")
            case "/api/events/search": return (200, "[\(Self.eventJSON(id: "dec", day: "2026-12-27"))]")
            default: return (200, "[]")
            }
        }
        let vm = EventListViewModel(apiClient: apiClient)
        vm.currentMonth = Calendar.current.date(from: DateComponents(year: 2026, month: 12, day: 1))!
        vm.clearFiltersForViewMode(.calendario)

        await vm.loadEvents()
        XCTAssertEqual(vm.filteredEvents.map(\.id), ["dec"])

        vm.goToNextMonth()
        XCTAssertEqual(vm.filteredEvents.map(\.id), ["jan"])
    }

    // MARK: - Blocked date

    @MainActor
    func testMovingAnEventToABlockedDayThrowsAndSendsNothing() async throws {
        let api = ScriptedEventAPI(event: Self.event())
        let vm = makeForm(api)
        vm.isEdit = true
        vm.editId = "e1"
        vm.originalEventDay = "2020-01-01"
        block(vm)

        await assertThrows { try await vm.save() }
        let calls = await api.calls
        XCTAssertEqual(calls, [])
    }

    @MainActor
    func testEventKeepsItsOwnDayAfterItIsBlocked() async throws {
        let api = ScriptedEventAPI(event: Self.event())
        let vm = makeForm(api)
        vm.isEdit = true
        vm.editId = "e1"
        vm.originalEventDay = Date.utcDayFormatter.string(from: vm.eventDate)
        block(vm)

        try await vm.save()
        let calls = await api.calls
        XCTAssertFalse(calls.isEmpty)
    }

    // MARK: - Duplicates

    @MainActor
    func testFailedItemsRollBackTheNewEvent() async throws {
        let api = ScriptedEventAPI(event: Self.event(), failing: ["PUT /events/e1/items"])
        let vm = makeForm(api)

        await assertThrows { try await vm.save() }

        let calls = await api.calls
        XCTAssertEqual(calls, ["POST /events", "PUT /events/e1/items", "DELETE /events/e1"])
        XCTAssertNil(vm.createdEventId)
    }

    @MainActor
    func testRetryReusesTheEventWhenItCouldNotBeRolledBack() async throws {
        let api = ScriptedEventAPI(event: Self.event(), failing: ["PUT /events/e1/items", "DELETE /events/e1"])
        let vm = makeForm(api)

        await assertThrows { try await vm.save() }
        XCTAssertEqual(vm.createdEventId, "e1")

        await api.setFailing([])
        try await vm.save()

        let calls = await api.calls
        XCTAssertEqual(calls.filter { $0 == "POST /events" }.count, 1, "a retry must not create a second event")
        XCTAssertNil(vm.createdEventId)
    }

    @MainActor
    func testEventIsKeptWhenItsItemsAreQueuedOffline() async throws {
        let api = ScriptedEventAPI(event: Self.event(), failing: ["PUT /events/e1/items"], error: APIError.queuedOffline)
        let vm = makeForm(api)

        await assertThrows { try await vm.save() }

        let calls = await api.calls
        XCTAssertFalse(calls.contains("DELETE /events/e1"), "the queued items still need the event")
        XCTAssertEqual(vm.createdEventId, "e1")
    }

    @MainActor
    func testPricedExtraWithoutDescriptionIsRejectedBeforeSending() async throws {
        let api = ScriptedEventAPI(event: Self.event())
        let vm = makeForm(api)
        vm.extras = [SelectedExtra(description: "  ", price: 500)]

        await assertThrows { try await vm.save() }
        let calls = await api.calls
        XCTAssertEqual(calls, [])
    }

    @MainActor
    func testEmptyExtraIsDropped() async throws {
        let api = ScriptedEventAPI(event: Self.event())
        let vm = makeForm(api)
        vm.extras = [SelectedExtra(), SelectedExtra(description: "Flete", price: 500)]

        try await vm.save()
        let items = await api.body(of: "PUT /events/e1/items")
        XCTAssertEqual((items?["extras"] as? [[String: Any]])?.compactMap { $0["description"] as? String }, ["Flete"])
    }

    // MARK: - Editing

    @MainActor
    func testTotalIsSentAfterTheNewLines() async throws {
        let api = ScriptedEventAPI(event: Self.event())
        let vm = makeForm(api)
        vm.isEdit = true
        vm.editId = "e1"
        vm.selectedProducts = [SelectedProduct(productId: "p1", quantity: 2, unitPrice: 1000)]

        try await vm.save()

        let calls = await api.calls
        XCTAssertEqual(calls, ["PUT /events/e1", "PUT /events/e1/items", "PUT /events/e1"])
        let bodies = await api.bodies(of: "PUT /events/e1")
        XCTAssertNil(bodies.first?["total_amount"], "the server would compare it with the old lines")
        XCTAssertEqual(bodies.last?["total_amount"] as? Double, 2000)
        XCTAssertNil(bodies.first?["status"], "completing would be checked against the old total")
        XCTAssertNotNil(bodies.last?["status"])
    }

    @MainActor
    func testRefusedStatusStillSavesTheNewTotal() async throws {
        let api = ScriptedEventAPI(
            event: Self.event(),
            error: APIError.eventCompletionBlocked(message: "pendiente", remaining: 1000, currency: "MXN"),
            refusingStatus: true
        )
        let vm = makeForm(api)
        vm.isEdit = true
        vm.editId = "e1"
        vm.status = .completed
        vm.selectedProducts = [SelectedProduct(productId: "p1", quantity: 2, unitPrice: 1000)]

        await assertThrows { try await vm.save() }

        let last = await api.body(of: "PUT /events/e1")
        XCTAssertEqual(last?["total_amount"] as? Double, 2000, "the new lines are stored: the total must match them")
        XCTAssertNil(last?["status"])
    }

    @MainActor
    func testOfflineEditQueuesTheItemsAndThenTheWholeEvent() async throws {
        let api = ScriptedEventAPI(
            event: Self.event(),
            failing: ["PUT /events/e1", "PUT /events/e1/items"],
            error: APIError.queuedOffline
        )
        let vm = makeForm(api)
        vm.isEdit = true
        vm.editId = "e1"
        vm.selectedProducts = [SelectedProduct(productId: "p1", quantity: 2, unitPrice: 1000)]

        await assertThrows { try await vm.save() }

        let calls = await api.calls
        XCTAssertEqual(calls, ["PUT /events/e1", "PUT /events/e1/items", "PUT /events/e1"])
        let queued = await api.body(of: "PUT /events/e1")
        XCTAssertEqual(queued?["total_amount"] as? Double, 2000)
        XCTAssertNotNil(queued?["status"])
        XCTAssertNotNil(queued?["event_date"], "the queue keeps only the last body per path")
    }

    @MainActor
    func testEditingAnEventWithoutLinesKeepsItsTotal() async throws {
        let vm = try await loadForEditing(products: (200, "[]"))
        XCTAssertEqual(vm.total, 45000)
        vm.numPeople += 1

        try await vm.save()
        let bodies = await editAPI.bodies(of: "PUT /events/e1")
        XCTAssertEqual(bodies.last?["total_amount"] as? Double, 45000)

        vm.selectedProducts = [SelectedProduct(productId: "p1", quantity: 1, unitPrice: 1000)]
        XCTAssertEqual(vm.total, 1000, "real lines take over")
    }

    @MainActor
    func testRemovingTheLoadedLinesStillBringsTheTotalToZero() async throws {
        let line = #"{"id":"l1","event_id":"e1","product_id":"p1","quantity":1,"unit_price":45000,"discount":0,"created_at":"2026-06-24T00:00:00Z"}"#
        let vm = try await loadForEditing(products: (200, "[\(line)]"))
        XCTAssertEqual(vm.selectedProducts.count, 1)
        vm.selectedProducts = []
        XCTAssertEqual(vm.total, 0)
    }

    @MainActor
    func testEventWhoseProductsFailedToLoadCannotBeSaved() async throws {
        let vm = try await loadForEditing(products: (400, #"{"error":"x"}"#))
        XCTAssertNotNil(vm.errorMessage)

        await assertThrows { try await vm.save() }
        let calls = await editAPI.calls
        XCTAssertEqual(calls, [], "saving would erase the products and the total")
    }

    @MainActor
    func testLinesThatFailedToLoadAreLeftOutOfTheSave() async throws {
        let vm = try await loadForEditing(products: (200, "[]"), staff: (400, #"{"error":"x"}"#))
        try await vm.save()
        let items = await editAPI.body(of: "PUT /events/e1/items")
        XCTAssertNil(items?["staff"])
        XCTAssertNotNil(items?["equipment"])
    }

    // MARK: - Helpers

    private let editAPI = ScriptedEventAPI(event: EventDataLossTests.event())

    @MainActor
    private func loadForEditing(products: (Int, String), staff: (Int, String) = (200, "[]")) async throws -> EventFormViewModel {
        EventStubURLProtocol.respond = { path in
            switch path {
            case "/api/events/e1": return (200, Self.eventJSON(id: "e1", day: "2026-12-27", total: 45000))
            case "/api/events/e1/products": return products
            case "/api/events/e1/staff": return staff
            default: return (200, "[]")
            }
        }
        let vm = makeForm(editAPI)
        await vm.loadEventForEditing(id: "e1")
        return vm
    }

    @MainActor
    private func makeForm(_ api: ScriptedEventAPI) -> EventFormViewModel {
        let repo = DefaultEventRepository(
            eventAPI: api,
            syncService: MockSystemCalendarSyncing(),
            identityStore: InMemoryCalendarSyncIdentityStore()
        )
        let vm = EventFormViewModel(apiClient: apiClient, eventRepository: repo)
        vm.clientId = "c1"
        vm.serviceType = "Boda"
        return vm
    }

    @MainActor
    private func block(_ vm: EventFormViewModel) {
        let day = Date.utcDayFormatter.string(from: vm.eventDate)
        vm.unavailableDates = [UnavailableDate(id: "u", userId: "u", startDate: day, endDate: day, reason: nil)]
    }

    @MainActor
    private func assertThrows(_ work: () async throws -> Void, line: UInt = #line) async {
        do {
            try await work()
            XCTFail("expected an error so the form stays open", line: line)
        } catch {}
    }

    private static func event() -> Event {
        Event(
            id: "e1", userId: "u", clientId: "c1", eventDate: "2026-12-27",
            serviceType: "Boda", numPeople: 50, status: .quoted, discount: 0, discountType: .percent,
            requiresInvoice: false, taxRate: 16, taxAmount: 0, totalAmount: 0,
            createdAt: "2026-06-24T00:00:00Z", updatedAt: "2026-06-24T00:00:00Z"
        )
    }

    private static func eventJSON(id: String, day: String, total: Double = 0) -> String {
        """
        {"id":"\(id)","user_id":"u","client_id":"c1","event_date":"\(day)","service_type":"Boda","num_people":50,\
        "status":"quoted","discount":0,"discount_type":"percent","requires_invoice":false,"tax_rate":16,\
        "tax_amount":0,"total_amount":\(total),"created_at":"2026-06-24T00:00:00Z","updated_at":"2026-06-24T00:00:00Z"}
        """
    }
}

/// `EventAPI` double that fails only the calls it is told to.
private actor ScriptedEventAPI: EventAPI {
    private struct Failure: Error {}

    private let event: Event
    private let error: any Error
    private let refusingStatus: Bool
    private var failing: Set<String>
    private var recorded: [(call: String, body: Data?)] = []

    init(event: Event, failing: Set<String> = [], error: (any Error)? = nil, refusingStatus: Bool = false) {
        self.event = event
        self.refusingStatus = refusingStatus
        self.error = error ?? Failure()
        self.failing = failing
    }

    var calls: [String] { recorded.map(\.call) }

    func setFailing(_ calls: Set<String>) { failing = calls }

    func bodies(of call: String) -> [[String: Any]] {
        recorded.filter { $0.call == call }.compactMap { entry in
            entry.body.flatMap { try? JSONSerialization.jsonObject(with: $0) as? [String: Any] }
        }
    }

    func body(of call: String) -> [String: Any]? { bodies(of: call).last }

    private func record(_ call: String, _ body: Data? = nil) throws {
        recorded.append((call, body))
        if failing.contains(call) { throw error }
        if refusingStatus, self.body(of: call)?["status"] != nil { throw error }
    }

    func get<T: Decodable>(_ endpoint: String, params: [String: String]?) async throws -> T {
        try record("GET \(endpoint)")
        return try respond()
    }

    func post<T: Decodable>(_ endpoint: String, body: some Encodable) async throws -> T {
        try record("POST \(endpoint)", JSONEncoder().encode(body))
        return try respond()
    }

    func put<T: Decodable>(_ endpoint: String, body: some Encodable) async throws -> T {
        try record("PUT \(endpoint)", JSONEncoder().encode(body))
        return try respond()
    }

    func delete(_ endpoint: String) async throws {
        try record("DELETE \(endpoint)")
    }

    private func respond<T: Decodable>() throws -> T {
        try JSONDecoder().decode(T.self, from: JSONEncoder().encode(event))
    }
}

private final class EventStubURLProtocol: URLProtocol, @unchecked Sendable {
    nonisolated(unsafe) static var respond: ((String) -> (Int, String))?

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        guard let url = request.url, let (status, body) = Self.respond?(url.path),
              let response = HTTPURLResponse(url: url, statusCode: status, httpVersion: nil, headerFields: ["Content-Type": "application/json"])
        else {
            client?.urlProtocol(self, didFailWithError: URLError(.badServerResponse))
            return
        }
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(body.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }
}

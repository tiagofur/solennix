import XCTest
import SolennixCore
import SolennixNetwork
@testable import SolennixFeatures

final class RequestLinksViewModelTests: XCTestCase {

    private var viewModel: RequestLinksViewModel!

    override func setUp() async throws {
        try await super.setUp()
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [MockURLProtocol.self]
        let apiClient = APIClient(session: URLSession(configuration: configuration))
        await apiClient.setAuthManager(AuthManager())
        viewModel = RequestLinksViewModel(apiClient: apiClient)
    }

    override func tearDown() async throws {
        MockURLProtocol.requestHandler = nil
        viewModel = nil
        try await super.tearDown()
    }

    private func respond(status: Int, body: String) {
        MockURLProtocol.requestHandler = { request in
            (
                HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: nil,
                                headerFields: ["Content-Type": "application/json"])!,
                Data(body.utf8)
            )
        }
    }

    @MainActor
    func testGenerateLink_DecodesDataEnvelope() async {
        respond(status: 201, body: """
        {"data":{"id":"l1","organizer_user_id":"u1","token":"tok","label":"Boda","status":"active",
        "submit_mode":"auto_event","use_count":0,"url":"https://example.com/r/tok",
        "created_at":"2026-12-22T10:00:00Z","updated_at":"2026-12-22T10:00:00Z"}}
        """)

        let created = await viewModel.generateLink(label: "Boda", ttlDays: 7, maxUses: nil)

        XCTAssertTrue(created)
        XCTAssertEqual(viewModel.links.map(\.id), ["l1"])
        XCTAssertNil(viewModel.generateErrorMessage)
        XCTAssertFalse(viewModel.isGenerating)
    }

    @MainActor
    func testGenerateLink_ServerFailure_ReportsInSheetOnly() async {
        respond(status: 400, body: #"{"error":"bad"}"#)

        let created = await viewModel.generateLink(label: nil, ttlDays: 7, maxUses: nil)

        XCTAssertFalse(created)
        XCTAssertNotNil(viewModel.generateErrorMessage)
        XCTAssertNil(viewModel.errorMessage)
    }
}

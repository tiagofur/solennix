import XCTest
import SolennixCore
import SolennixNetwork
@testable import SolennixFeatures

final class BusinessSettingsViewModelTests: XCTestCase {

    private func makeUser(plan: Plan) -> User {
        User(
            id: "user-1",
            email: "test@example.com",
            name: "Test User",
            role: "owner",
            preferredLanguage: "es",
            businessName: "Test Business",
            logoUrl: nil,
            brandColor: "#C4A265",
            showBusinessNameInPdf: true,
            defaultDepositPercent: 50,
            defaultCancellationDays: 7,
            defaultRefundPercent: 50,
            contractTemplate: "Template content",
            emailPaymentReceipt: true,
            emailEventReminder: true,
            emailSubscriptionUpdates: true,
            emailWeeklySummary: true,
            emailMarketing: false,
            pushEnabled: true,
            pushEventReminder: true,
            pushPaymentReceived: true,
            plan: plan,
            planExpiresAt: nil,
            accountStatus: "active",
            createdAt: "2026-06-24T00:00:00Z",
            updatedAt: "2026-06-24T00:00:00Z"
        )
    }

    func testBrandingCustomizationGatesBasedOnPlan() {
        let apiClient = APIClient()
        let vm = BusinessSettingsViewModel(apiClient: apiClient)

        // 1. Nil user defaults to false
        vm.user = nil
        XCTAssertFalse(vm.canCustomizeBranding)

        // 2. Basic plan user cannot customize branding
        vm.user = makeUser(plan: .basic)
        XCTAssertFalse(vm.canCustomizeBranding)

        // 3. Pro plan user can customize branding
        vm.user = makeUser(plan: .pro)
        XCTAssertTrue(vm.canCustomizeBranding)

        // 4. Business plan user can customize branding
        vm.user = makeUser(plan: .business)
        XCTAssertTrue(vm.canCustomizeBranding)

        // 5. Premium plan user can customize branding
        vm.user = makeUser(plan: .premium)
        XCTAssertTrue(vm.canCustomizeBranding)
    }

    func testContractTemplateCustomizationGatesBasedOnPlan() {
        let apiClient = APIClient()
        let vm = BusinessSettingsViewModel(apiClient: apiClient)

        // 1. Nil user defaults to false
        vm.user = nil
        XCTAssertFalse(vm.canCustomizeContractTemplate)

        // 2. Basic plan user cannot customize contract template
        vm.user = makeUser(plan: .basic)
        XCTAssertFalse(vm.canCustomizeContractTemplate)

        // 3. Pro plan user can customize contract template
        vm.user = makeUser(plan: .pro)
        XCTAssertTrue(vm.canCustomizeContractTemplate)

        // 4. Business plan user can customize contract template
        vm.user = makeUser(plan: .business)
        XCTAssertTrue(vm.canCustomizeContractTemplate)

        // 5. Premium plan user can customize contract template
        vm.user = makeUser(plan: .premium)
        XCTAssertTrue(vm.canCustomizeContractTemplate)
    }

    // MARK: - Document language

    func testDocumentLanguageFollowsTheAccountUntilChosen() {
        func user(_ preferred: String?, _ document: String?) -> User {
            var user = makeUser(plan: .basic)
            user.preferredLanguage = preferred
            user.documentLanguage = document
            return user
        }
        XCTAssertEqual(user("en", nil).documentLanguageCode, "en")
        XCTAssertEqual(user("fr", nil).documentLanguageCode, "es")
        XCTAssertEqual(user(nil, nil).documentLanguageCode, "es")
        XCTAssertEqual(user("en", "es").documentLanguageCode, "es")
        XCTAssertEqual(user("es", "en").documentLanguageCode, "en")
    }

    @MainActor
    func testDocumentLanguageIsSentOnlyWhenItChanges() async throws {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [SettingsStubURLProtocol.self]
        SettingsStubURLProtocol.lastBody = nil
        SettingsStubURLProtocol.failsToLoad = false
        let vm = BusinessSettingsViewModel(apiClient: APIClient(keychainHelper: MockKeychain(), session: URLSession(configuration: configuration)))
        await vm.loadUser()
        XCTAssertEqual(vm.documentLanguage, "en")

        let savedUnchanged = await vm.saveBusinessSettings()
        XCTAssertTrue(savedUnchanged)
        XCTAssertNil(try sentBody()["document_language"])

        vm.documentLanguage = "es"
        let savedChange = await vm.saveBusinessSettings()
        XCTAssertTrue(savedChange)
        XCTAssertEqual(try sentBody()["document_language"] as? String, "es")
    }

    @MainActor
    func testDocumentLanguageIsNotSentWhenTheProfileDidNotLoad() async throws {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [SettingsStubURLProtocol.self]
        SettingsStubURLProtocol.lastBody = nil
        SettingsStubURLProtocol.failsToLoad = true
        defer { SettingsStubURLProtocol.failsToLoad = false }
        let vm = BusinessSettingsViewModel(apiClient: APIClient(keychainHelper: MockKeychain(), session: URLSession(configuration: configuration)))
        await vm.loadUser()
        XCTAssertNil(vm.user)

        vm.businessName = "Acme"
        let saved = await vm.saveBusinessSettings()
        XCTAssertTrue(saved)
        XCTAssertNil(try sentBody()["document_language"])
        XCTAssertEqual(vm.documentLanguage, "en")

        let savedAgain = await vm.saveBusinessSettings()
        XCTAssertTrue(savedAgain)
        XCTAssertNil(try sentBody()["document_language"])
    }

    private func sentBody() throws -> [String: Any] {
        let data = try XCTUnwrap(SettingsStubURLProtocol.lastBody)
        return try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
    }
}

/// Answers with an account in English that has not chosen a document language.
private final class SettingsStubURLProtocol: URLProtocol, @unchecked Sendable {
    nonisolated(unsafe) static var lastBody: Data?
    nonisolated(unsafe) static var failsToLoad = false

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        if let stream = request.httpBodyStream {
            var data = Data()
            var buffer = [UInt8](repeating: 0, count: 4096)
            stream.open()
            while case let count = stream.read(&buffer, maxLength: buffer.count), count > 0 {
                data.append(contentsOf: buffer[0..<count])
            }
            stream.close()
            Self.lastBody = data
        }
        let status = Self.failsToLoad && request.httpMethod == "GET" ? 404 : 200
        guard let url = request.url,
              let response = HTTPURLResponse(url: url, statusCode: status, httpVersion: nil, headerFields: ["Content-Type": "application/json"])
        else { return }
        let user = """
        {"id":"u1","email":"a@test.dev","name":"Ana","plan":"basic","preferred_language":"en","document_language":null,
         "created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}
        """
        client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
        client?.urlProtocol(self, didLoad: Data(user.utf8))
        client?.urlProtocolDidFinishLoading(self)
    }
}

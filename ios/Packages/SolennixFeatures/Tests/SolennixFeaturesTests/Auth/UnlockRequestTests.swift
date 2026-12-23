import AuthenticationServices
import XCTest
import SolennixNetwork
@testable import SolennixFeatures

/// A blocked account can ask for a review from the sign-in screen (#367).
@MainActor
final class UnlockRequestTests: XCTestCase {

    private static let reason = "Uso Solennix para mi banquetera y no sé qué pasó."
    private static let blockedWithToken =
        #"{"error":"Cuenta bloqueada","code":"account_blocked","unlock_request_token":"review-token"}"#

    private var requests: [(path: String, body: [String: String])] = []
    private var toasts: [String] = []

    override func tearDown() async throws {
        MockURLProtocol.requestHandler = nil
        try await super.tearDown()
    }

    // MARK: - Blocked sign-in

    func testBlockedSignIn_OpensTheReviewFormWithoutOtherErrors() async throws {
        let viewModel = await makeAuthViewModel(status: 403, body: Self.blockedWithToken)

        await viewModel.signIn()

        XCTAssertNotNil(viewModel.unlockRequest)
        XCTAssertNil(viewModel.errorMessage)
        XCTAssertNil(viewModel.verificationNotice)
        await Task.yield()
        XCTAssertEqual(toasts, [])
    }

    func testBlockedGoogleSignIn_OpensTheReviewForm() async {
        let viewModel = await makeAuthViewModel(status: 403, body: Self.blockedWithToken)

        await viewModel.signInWithGoogle(idToken: "google", fullName: nil)

        XCTAssertNotNil(viewModel.unlockRequest)
        XCTAssertNil(viewModel.errorMessage)
    }

    func testBlockedSignInWithoutToken_ShowsAPlainError() async {
        let viewModel = await makeAuthViewModel(status: 403, body: #"{"error":"x","code":"account_blocked"}"#)

        await viewModel.signIn()

        XCTAssertNil(viewModel.unlockRequest)
        XCTAssertNil(viewModel.verificationNotice)
        XCTAssertEqual(viewModel.errorMessage, AuthStrings.unlockBlockedTitle)
    }

    func testUnverifiedEmail_KeepsTheVerificationNotice() async {
        let viewModel = await makeAuthViewModel(status: 403, body: #"{"error":"Verify your email"}"#)

        await viewModel.signIn()

        XCTAssertNil(viewModel.unlockRequest)
        XCTAssertEqual(viewModel.verificationNotice, AuthStrings.loginVerificationRequiredNotice)
    }

    func testSigningInAgain_DiscardsThePreviousForm() async {
        let viewModel = await makeAuthViewModel(status: 403, body: Self.blockedWithToken)
        await viewModel.signIn()
        respond(status: 401, body: #"{"error":"x"}"#)

        await viewModel.signIn()

        XCTAssertNil(viewModel.unlockRequest)
        XCTAssertEqual(viewModel.errorMessage, AuthStrings.errorInvalidCredentials)
    }

    func testCancellingAppleSignIn_KeepsTheForm() async {
        let viewModel = await makeAuthViewModel(status: 403, body: Self.blockedWithToken)
        await viewModel.signIn()

        await viewModel.handleAppleSignInResult(.failure(ASAuthorizationError(.canceled)))

        XCTAssertNotNil(viewModel.unlockRequest)
    }

    // MARK: - Sending the request

    func testSubmit_SendsTokenAndTrimmedReason() async {
        let form = await makeForm(status: 201, body: #"{"id":"1","status":"pending_review","created_at":"2026-12-23T00:00:00Z"}"#)
        form.reason = "  \(Self.reason)\n"

        await form.submit()

        XCTAssertEqual(form.outcome, .sent)
        XCTAssertNil(form.errorMessage)
        XCTAssertEqual(requests.count, 1)
        XCTAssertEqual(requests.first?.path, "/api/auth/unlock-request")
        XCTAssertEqual(requests.first?.body, ["token": "review-token", "reason": Self.reason])
    }

    func testReasonLimits() async {
        let form = await makeForm(status: 201, body: "{}")
        for (count, valid) in [(0, false), (19, false), (20, true), (2000, true), (2001, false)] {
            form.reason = " " + String(repeating: "a", count: count) + " "
            XCTAssertEqual(form.isReasonValid, valid, "\(count)")
        }
        form.reason = "corto"
        await form.submit()
        XCTAssertTrue(requests.isEmpty)
        XCTAssertNil(form.outcome)
    }

    func testFinalRejections_ReplaceTheForm() async {
        let cases: [(Int, String, UnlockRequestViewModel.Outcome)] = [
            (409, "already_pending", .alreadyPending),
            (409, "account_not_blocked", .notBlocked),
            (401, "invalid_token", .expired)
        ]
        for (status, code, outcome) in cases {
            let form = await makeForm(status: status, body: #"{"error":"x","code":"\#(code)"}"#)
            form.reason = Self.reason
            await form.submit()
            XCTAssertEqual(form.outcome, outcome, code)
            XCTAssertNil(form.errorMessage, code)
            // An expired review token must not trigger a session refresh.
            XCTAssertEqual(requests.map(\.path), ["/api/auth/unlock-request"], code)
        }
        await Task.yield()
        XCTAssertEqual(toasts, [])
    }

    func testRetryableFailures_KeepTheFormWithAClearMessage() async {
        let cases: [(Int, String, String)] = [
            (400, "invalid_reason", AuthStrings.unlockReasonHint(min: 20, max: 2000)),
            (429, "too_many_requests", AuthStrings.unlockLimitReached),
            (429, "", AuthStrings.errorTooManyAttempts),
            (500, "internal_error", AuthStrings.unlockError)
        ]
        for (status, code, message) in cases {
            let form = await makeForm(status: status, body: #"{"error":"x","code":"\#(code)"}"#)
            form.reason = Self.reason
            await form.submit()
            XCTAssertEqual(form.errorMessage, message, "\(status) \(code)")
            XCTAssertNil(form.outcome)
            XCTAssertFalse(form.isSubmitting)
            XCTAssertEqual(form.reason, Self.reason)
        }
    }

    func testOffline_ShowsTheErrorAndCanBeRetried() async {
        let form = await makeForm(status: 201, body: "{}")
        form.reason = Self.reason
        MockURLProtocol.requestHandler = { _ in throw URLError(.notConnectedToInternet) }

        await form.submit()
        XCTAssertEqual(form.errorMessage, AuthStrings.errorNetwork)
        XCTAssertNil(form.outcome)

        respond(status: 201, body: "{}")
        await form.submit()
        XCTAssertEqual(form.outcome, .sent)
        XCTAssertNil(form.errorMessage)
    }

    // MARK: - Helpers

    private func makeAuthManager() async -> AuthManager {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [MockURLProtocol.self]
        let authManager = AuthManager()
        let apiClient = APIClient(session: URLSession(configuration: configuration))
        await apiClient.setAuthManager(authManager)
        await apiClient.setErrorHandler { [weak self] in self?.toasts.append($0) }
        authManager.apiClient = apiClient
        return authManager
    }

    private func makeAuthViewModel(status: Int, body: String) async -> AuthViewModel {
        let viewModel = AuthViewModel(authManager: await makeAuthManager())
        viewModel.email = "ana@correo.mx"
        viewModel.password = "Secret123!"
        respond(status: status, body: body)
        return viewModel
    }

    private func makeForm(status: Int, body: String) async -> UnlockRequestViewModel {
        requests = []
        let form = UnlockRequestViewModel(token: "review-token", authManager: await makeAuthManager())
        respond(status: status, body: body)
        return form
    }

    private func respond(status: Int, body: String) {
        MockURLProtocol.requestHandler = { [weak self] request in
            let sent = try? JSONSerialization.jsonObject(with: ResetPasswordTests.body(of: request)) as? [String: String]
            let path = request.url?.path ?? ""
            DispatchQueue.main.sync { self?.requests.append((path, sent ?? [:])) }
            return (
                HTTPURLResponse(url: request.url!, statusCode: status, httpVersion: nil,
                                headerFields: ["Content-Type": "application/json"])!,
                Data(body.utf8)
            )
        }
    }
}

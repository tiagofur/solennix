import XCTest
import SolennixNetwork
@testable import SolennixFeatures

final class ResetPasswordTests: XCTestCase {

    override func tearDown() async throws {
        MockURLProtocol.requestHandler = nil
        try await super.tearDown()
    }

    @MainActor
    func testForgotPassword_NeedsACompleteEmail() {
        let viewModel = AuthViewModel(authManager: AuthManager())
        for (email, valid) in [("", false), ("ana", false), ("ana@", false), ("ana@correo", false), (" ana@correo.mx ", true)] {
            viewModel.email = email
            XCTAssertEqual(viewModel.isForgotValid, valid, email)
        }
    }

    @MainActor
    func testPasswordHint_ExplainsWhatToCorrect() {
        let viewModel = AuthViewModel(authManager: AuthManager())
        viewModel.password = "corta"
        XCTAssertEqual(viewModel.passwordHint, AuthStrings.validationPasswordMin8)
        viewModel.password = "Secret123!"
        XCTAssertNil(viewModel.passwordHint)
        viewModel.confirmPassword = "Secret"
        XCTAssertEqual(viewModel.passwordHint, AuthStrings.validationPasswordMismatch)
        viewModel.confirmPassword = "Secret123!"
        XCTAssertNil(viewModel.passwordHint)
    }

    /// The backend reads `new_password`; any other key is rejected with a 400.
    @MainActor
    func testResetPassword_SendsTokenAndNewPassword() async throws {
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [MockURLProtocol.self]
        let authManager = AuthManager()
        let apiClient = APIClient(session: URLSession(configuration: configuration))
        await apiClient.setAuthManager(authManager)
        authManager.apiClient = apiClient

        var sent: [String: String]?
        MockURLProtocol.requestHandler = { request in
            sent = try JSONSerialization.jsonObject(with: Self.body(of: request)) as? [String: String]
            return (
                HTTPURLResponse(url: request.url!, statusCode: 200, httpVersion: nil,
                                headerFields: ["Content-Type": "application/json"])!,
                Data(#"{"message":"ok"}"#.utf8)
            )
        }
        let viewModel = AuthViewModel(authManager: authManager)
        viewModel.password = "Secret123!"
        viewModel.confirmPassword = "Secret123!"

        await viewModel.resetPassword(token: "reset-token")

        XCTAssertEqual(sent, ["token": "reset-token", "new_password": "Secret123!"])
        XCTAssertTrue(viewModel.showSuccess)
        XCTAssertNil(viewModel.errorMessage)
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
